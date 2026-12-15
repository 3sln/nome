// The threaded module's executor (B21 PP, D1498): a pool of Wasm threads
// started ONCE, parked between runs, running whatever units reach the engine's
// executor.
//
// ONLY IN THE `wasm32-wasip1-threads` BUILD. The import-free module
// (`wasm32-unknown-unknown`) has no threads and never compiles this file; it
// stays the default and the fallback (docs/research/parallel-pages.md §3.3).
//
// THE SHAPE. One shared linear memory; every thread is a Worker running its own
// instance of the one compiled module against it (sdk/js/nome.mjs). The
// leader -- the thread the SDK calls -- asks for `k` threads once
// (`nome_threads_start`), each a `std::thread` whose spawn the SDK answers
// with a Worker (`wasi:thread-spawn`). A worker then waits on a `Condvar` (a
// futex in linear memory) for a new generation. `run(n, job)` publishes the
// job, bumps the generation, wakes the workers and pulls units itself: every
// thread claims
// an index with one `fetch_add`, so each `i` in `0..n` is claimed exactly
// once. The leader returns when every unit has finished and no worker still
// holds the job. A Worker per render would cost a module instantiation per
// parallel-for, and a render makes dozens (PP1-PP3's windows), so the
// threads live as long as the instance.
//
// THE CONTRACT IS THE HOST'S, NOT THIS FILE'S: `port::par_for` wraps every
// job (the caller's settings on the worker, every unit counted, nested loops
// serial) and refuses an executor that skips or repeats a unit
// (`executor-contract`). This file only has to run each index once and return
// after all have returned -- and to survive the one thing a native executor
// never sees:
//
// A PANIC IS AN ABORT HERE. Wasm cannot unwind, so `par_for`'s
// `catch_unwind` catches nothing and a unit's panic would trap its Worker and
// leave the leader waiting forever. So the module's panic hook asks
// `unit_panicked` first: a unit's panic on a worker is recorded with its index
// and message, the unit counted finished, and the worker parks for good (the
// instance is about to be finished anyway). A unit's panic on the leader waits
// for the other units to end. Either way the LOWEST-INDEX failure is the one
// raised -- the message the serial module's first failing unit would have
// trapped with, so the embedder sees the same fatal error at any thread
// count. A worker that traps some other way (out of memory, a stack overflow)
// is reported by the SDK through `nome_threads_stopped`, and the leader
// raises `threads-stopped` rather than wait for a unit that will never end.

use std::cell::Cell;
use std::sync::atomic::{AtomicU32, AtomicUsize, Ordering::SeqCst};
use std::sync::{Condvar, Mutex, MutexGuard};

type Job = &'static (dyn Fn(usize) + Sync);

/// What the leader published, read by a worker under `STATE`'s lock.
struct State {
    /// The current job's generation; a worker joins a generation once.
    gen: u32,
    /// The job and its unit count, while it is live.
    job: Option<(Job, usize)>,
    /// Workers holding the job (they may still claim units).
    inside: u32,
}

static STATE: Mutex<State> = Mutex::new(State { gen: 0, job: None, inside: 0 });
/// What a worker waits on: a new generation.
static WAKE: Condvar = Condvar::new();
/// What the leader waits on: a unit ended, a worker left, or a worker stopped.
static SIGNAL: Condvar = Condvar::new();
/// The next unit index to claim.
static NEXT: AtomicUsize = AtomicUsize::new(0);
/// Units finished in the current run.
static DONE: AtomicUsize = AtomicUsize::new(0);
/// Nonzero once a worker has trapped (the SDK's `nome_threads_stopped`).
static STOPPED: AtomicU32 = AtomicU32::new(0);
/// One run at a time: a nested or concurrent run is serial.
static BUSY: Mutex<()> = Mutex::new(());
/// The workers started, for `Executor::run` to know there is a pool.
static STARTED: AtomicUsize = AtomicUsize::new(0);
/// The failures of the current run, by unit index.
static FAILURES: Mutex<Vec<(usize, String)>> = Mutex::new(Vec::new());

thread_local! {
    /// The unit this thread is running, if any (read by the panic hook).
    static UNIT: Cell<Option<usize>> = const { Cell::new(None) };
    /// Whether this thread is a pool worker rather than the leader.
    static WORKER: Cell<bool> = const { Cell::new(false) };
}

fn state() -> MutexGuard<'static, State> {
    STATE.lock().unwrap_or_else(|p| p.into_inner())
}

/// Wakes the leader; under the lock, so a wake between its test and its wait
/// is never lost.
fn signal() {
    let _s = state();
    SIGNAL.notify_all();
}

/// The generation of the run that is live, 0 between runs: what `pull`
/// checks each claim against (D1685).
static LIVE: AtomicU32 = AtomicU32::new(0);

/// Claims and runs units of generation `gen`'s run until none are left.
///
/// A claim made while another run is live is that run's unit taken with this
/// job -- a closure whose run has ended -- and is refused rather than run: the
/// D1685 race, made a named failure of the unit it took instead of a write
/// through a dead stack frame. `settle` keeps it from happening; this says so
/// if it ever does.
fn pull(job: Job, n: usize, gen: u32) {
    loop {
        let i = NEXT.fetch_add(1, SeqCst);
        if i >= n { return; }
        UNIT.with(|u| u.set(Some(i)));
        if LIVE.load(SeqCst) != gen {
            panic!("executor-contract: a pool thread claimed unit {} for the job of a run that had ended (D1685)", i);
        }
        job(i);
        UNIT.with(|u| u.set(None));
        if WORKER.with(|w| w.get()) { WORKER_UNITS.fetch_add(1, SeqCst); }
        // The leader waits for the last unit only.
        if DONE.fetch_add(1, SeqCst) + 1 >= n { signal(); }
    }
}

/// Units the pool's workers (not the leader) have run since the start: the
/// gate's evidence that a render's units reached the pool.
static WORKER_UNITS: AtomicUsize = AtomicUsize::new(0);

// D1571: THE GATE'S HOOKS ARE NOT IN THE PRODUCTION MODULE. `bb wasm` builds
// its threaded module with `--cfg nome_threads_test`; the packaged one has
// neither export (tools/package.py checks).
#[cfg(nome_threads_test)]
#[no_mangle]
pub extern "C" fn nome_threads_units() -> i32 {
    WORKER_UNITS.load(SeqCst).min(i32::MAX as usize) as i32
}

// THE RACE PROBE (D1685, gate builds only): `nome_threads_probe(k)` makes a
// worker spin after leaving a run (so it misses the next one's start) and
// between taking a job and claiming its first unit (so the leader can start
// another run meanwhile), each a pseudo-random 0 to `4k` steps so every
// alignment of the two comes up, and the leader spin `k` after a run settles,
// before it returns. Those are the three timings of the D1685 race -- a
// worker taking a job the leader has finished with -- which took one CI run
// in many without them. 0, the default, spins nothing.
#[cfg(nome_threads_test)]
static PROBE: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);

#[cfg(nome_threads_test)]
#[no_mangle]
pub extern "C" fn nome_threads_probe(k: i32) {
    PROBE.store(k.max(0) as u64, SeqCst);
}

#[cfg(nome_threads_test)]
thread_local! {
    /// The probe's xorshift state, per thread.
    static PROBE_RNG: Cell<u64> = const { Cell::new(0) };
}

/// The probe's spin: `k` steps, or with `random` a pseudo-random 0 to `4k`.
#[inline]
fn probe_pause(random: bool) {
    #[cfg(nome_threads_test)]
    {
        let k = PROBE.load(SeqCst);
        if k == 0 { return; }
        let steps = if random {
            PROBE_RNG.with(|r| {
                let mut x = r.get();
                if x == 0 { x = (r as *const Cell<u64> as u64) | 1; }
                x ^= x << 13; x ^= x >> 7; x ^= x << 17;
                r.set(x);
                x % (4 * k)
            })
        } else { k };
        let mut x = 0u64;
        for s in 0..steps { x = std::hint::black_box(x.wrapping_add(s)); }
    }
    #[cfg(not(nome_threads_test))]
    let _ = random;
}

fn worker_loop() {
    WORKER.with(|w| w.set(true));
    let mut seen = 0u32;
    loop {
        let (job, n, gen) = {
            let mut s = state();
            loop {
                match s.job {
                    Some((job, n)) if s.gen != seen => {
                        seen = s.gen;
                        s.inside += 1;
                        break (job, n, seen);
                    }
                    _ => s = WAKE.wait(s).unwrap_or_else(|p| p.into_inner()),
                }
            }
        };
        probe_pause(true);
        pull(job, n, gen);
        {
            let mut s = state();
            s.inside -= 1;
            SIGNAL.notify_all();
        }
        probe_pause(true);
    }
}

/// Starts `k` pool threads, once per instance; answers how many started (a
/// spawn the SDK refuses is one worker fewer -- the leader still drains every
/// run). A second call answers the first call's count.
#[no_mangle]
pub extern "C" fn nome_threads_start(k: i32) -> i32 {
    if STARTED.load(SeqCst) > 0 { return STARTED.load(SeqCst) as i32; }
    let mut started = 0;
    for _ in 0..k.max(0) {
        // A unit's stack: deep enough for anything the leader's 1 MiB runs.
        match std::thread::Builder::new().stack_size(4 << 20).spawn(worker_loop) {
            Ok(_) => started += 1,
            Err(_) => break,
        }
    }
    STARTED.store(started, SeqCst);
    started as i32
}

/// The SDK's report that a pool Worker trapped outside a unit's panic (out of
/// memory, a stack overflow): the leader stops waiting and raises
/// `threads-stopped`. Called on the trapped Worker's own instance, which
/// touches only these words.
#[no_mangle]
pub extern "C" fn nome_threads_stopped() {
    STOPPED.store(1, SeqCst);
    signal();
}

/// The panic hook's question (lib.rs): `Some(message)` to report instead of
/// this panic's own, `None` when this panic is not a unit's. A worker's unit
/// never returns from here.
pub fn unit_panicked(msg: &str) -> Option<String> {
    let i = UNIT.with(|u| u.take())?;
    FAILURES.lock().unwrap_or_else(|p| p.into_inner()).push((i, msg.to_string()));
    DONE.fetch_add(1, SeqCst);
    if WORKER.with(|w| w.get()) {
        {
            let mut s = state();
            s.inside -= 1;
            SIGNAL.notify_all();
        }
        loop { std::thread::park(); }
    }
    // The leader: every other unit ends (or parks) first, so the failure
    // raised is the lowest-index one, as the serial module's would be.
    let n = state().job.map(|(_, n)| n).unwrap_or(0);
    while NEXT.fetch_add(0, SeqCst) < n {
        // Claim what is left so no unit is waited on that nobody runs.
        let j = NEXT.fetch_add(1, SeqCst);
        if j < n { DONE.fetch_add(1, SeqCst); }
    }
    settle(n);
    lowest_failure()
}

/// Waits until every unit of an `n`-unit run has ended and no worker holds it,
/// and UNPUBLISHES THE JOB UNDER THE SAME LOCK (D1685).
///
/// It used to be unpublished after this returned, under a second lock, and
/// between the two a worker that woke late could still take the finished job:
/// `inside` was 0 so nobody waited for it, the leader returned and the job's
/// closure -- on the leader's stack -- was gone, and once the next run had set
/// `NEXT` back to 0 the worker claimed that run's unit with the OLD closure.
/// It wrote through dangling references into the stack frame the leader was
/// now running: CI run 49467468503 trapped `memory access out of bounds` in
/// `lo-facts-job` on the leader (book48), and the stale worker's unit of the
/// new run never ran. Here the last moment a worker can take the job is the
/// moment `inside` is 0 under this lock, and from then on it finds `None`.
fn settle(n: usize) {
    let mut s = state();
    while STOPPED.load(SeqCst) == 0 && (DONE.load(SeqCst) < n || s.inside > 0) {
        s = SIGNAL.wait(s).unwrap_or_else(|p| p.into_inner());
    }
    s.job = None;
    LIVE.store(0, SeqCst);
}

fn lowest_failure() -> Option<String> {
    if STOPPED.load(SeqCst) != 0 {
        return Some("threads-stopped: a worker thread of the threaded module stopped (out of memory or stack); the instance is finished".to_string());
    }
    FAILURES.lock().unwrap_or_else(|p| p.into_inner()).iter().min_by_key(|(i, _)| *i).map(|(_, m)| m.clone())
}

/// The engine's executor while the pool is up: the stock threads, the leader
/// among them.
pub struct PoolExecutor;

impl crate::port::Executor for PoolExecutor {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)) {
        let busy = if STARTED.load(SeqCst) > 0 && n > 1 { BUSY.try_lock().ok() } else { None };
        let Some(_busy) = busy else {
            for i in 0..n { job(i); }
            return;
        };
        if STOPPED.load(SeqCst) != 0 { panic!("{}", lowest_failure().unwrap_or_default()); }
        // SAFETY: the job outlives the run: no worker holds it after `settle`
        // (every unit ended and `inside` is 0) and `settle` unpublished it in
        // the same critical section, so none can take it after.
        let job: Job = unsafe { std::mem::transmute::<&(dyn Fn(usize) + Sync), Job>(job) };
        FAILURES.lock().unwrap_or_else(|p| p.into_inner()).clear();
        DONE.store(0, SeqCst);
        NEXT.store(0, SeqCst);
        let gen = {
            let mut s = state();
            // Never 0, which `LIVE` reads as no run.
            s.gen = s.gen.wrapping_add(1).max(1);
            s.job = Some((job, n));
            LIVE.store(s.gen, SeqCst);
            WAKE.notify_all();
            s.gen
        };
        pull(job, n, gen);
        // Unpublished by `settle`, under the lock it waited with, so a worker
        // waking late finds nothing (D1685).
        settle(n);
        probe_pause(false);
        if let Some(msg) = lowest_failure() { panic!("{}", msg); }
    }
}

/// The pool's executor once `nome_threads_start` has run, else none.
pub fn executor() -> Option<std::sync::Arc<dyn crate::port::Executor>> {
    if STARTED.load(SeqCst) > 0 { Some(std::sync::Arc::new(PoolExecutor)) } else { None }
}

// RUNS BACK TO BACK (D1685, `bb wasm`'s pool arm, under the race probe):
// `runs` loops of `n` units through `par_for` one after another, each unit
// `work` steps long (so workers take units, not only the leader), each loop's
// counters in its own frame -- every other loop one frame deeper, below a pad,
// so a closure whose run has ended finds no live frame of its own shape where
// its captures were. A worker that takes a finished run's job claims the next
// run's unit with it: `pull` refuses it (`executor-contract`), and without
// that check the old closure reads and writes the deeper or shallower frame
// now there, and the new run's unit never runs -- `par_for`'s own
// `executor-contract`, a wrong count here, or a trap. Answers the units the
// pool's workers ran.
#[cfg(nome_threads_test)]
fn churn_run(r: usize, n: usize, work: u64) {
    let ran: Vec<AtomicU32> = (0..n).map(|_| AtomicU32::new(0)).collect();
    crate::port::par_for(n, &|i| {
        let mut x = i as u64;
        for k in 0..work { x = std::hint::black_box(x.wrapping_add(k)); }
        ran[i].fetch_add(1, SeqCst);
    });
    if let Some(i) = ran.iter().position(|c| c.load(SeqCst) != 1) {
        panic!("threads-churn: unit {} of run {} ran {} times", i, r, ran[i].load(SeqCst));
    }
}

#[cfg(nome_threads_test)]
#[inline(never)]
fn churn_deeper(r: usize, n: usize, work: u64) {
    let pad = std::hint::black_box([r as u64; 96]);
    churn_run(r, n, work);
    std::hint::black_box(&pad);
}

#[cfg(nome_threads_test)]
#[no_mangle]
pub extern "C" fn nome_threads_churn(runs: i32, n: i32, work: i32) -> i32 {
    let (n, work) = (n.max(0) as usize, work.max(0) as u64);
    let before = WORKER_UNITS.load(SeqCst);
    let was = crate::port::install_executor(executor());
    for r in 0..runs.max(0) as usize {
        if r % 2 == 0 { churn_run(r, n, work) } else { churn_deeper(r, n, work) }
    }
    crate::port::install_executor(was);
    (WORKER_UNITS.load(SeqCst) - before).min(i32::MAX as usize) as i32
}

// A CHECK OF THE POOL ON ITS OWN (`bb wasm`'s pool arm): `n` units through
// `par_for` and this executor, units `fail_a` and `fail_b` (negative: none)
// panicking with their index in the message; unit `nested` (negative: none)
// runs a nested 4-unit loop. Answers how many distinct threads ran a unit, so
// the gate sees the work spread; a skipped or repeated unit is `par_for`'s
// `executor-contract`.
//
// NO UNIT ENDS UNTIL A SECOND THREAD HAS BEGUN ONE (D1718), or `SPREAD_WAIT`
// has passed since the check began. Without it the spread was a race against
// the scheduler: 64 units are about 13 ms of work, and on a loaded machine the
// leader ran all of them before any pool Worker got a core, so the check
// answered 1 thread and `bb wasm` (and `bb settings`, which runs it) failed
// "the pool's contract: ... spread=1" -- 11 of 160 loops under 20 spinning
// processes at load 50 to 90. Now a pool whose workers run at all spreads at
// any load, and one whose workers never take a unit still answers 1, after
// the bound.
#[cfg(nome_threads_test)]
const SPREAD_WAIT: std::time::Duration = std::time::Duration::from_secs(30);

#[cfg(nome_threads_test)]
#[no_mangle]
pub extern "C" fn nome_threads_check(n: i32, fail_a: i32, fail_b: i32, nested: i32) -> i32 {
    let n = n.max(0) as usize;
    let ran: Vec<AtomicU32> = (0..n).map(|_| AtomicU32::new(0)).collect();
    let threads = Mutex::new(Vec::<std::thread::ThreadId>::new());
    let distinct = AtomicUsize::new(0);
    let deadline = std::time::Instant::now() + SPREAD_WAIT;
    let was = crate::port::install_executor(executor());
    crate::port::par_for(n, &|i| {
        let id = std::thread::current().id();
        {
            let mut t = threads.lock().unwrap();
            if !t.contains(&id) { t.push(id); distinct.store(t.len(), SeqCst); }
        }
        // One deadline for the whole check, so a pool that never spreads
        // costs `SPREAD_WAIT` once and not once a unit.
        while n > 1 && distinct.load(SeqCst) < 2 && std::time::Instant::now() < deadline {
            std::thread::yield_now();
        }
        // Enough work that every thread gets a unit; `fail_a` twenty times
        // more, so a higher failing unit (`fail_b`) fails FIRST and only the
        // lowest-index rule raises `fail_a`'s.
        let mut x = i as u64;
        let work = if i as i32 == fail_a { 4_000_000u64 } else { 200_000 };
        for k in 0..work { x = x.wrapping_mul(6364136223846793005).wrapping_add(k); }
        std::hint::black_box(x);
        if i as i32 == nested {
            let inner: Vec<AtomicU32> = (0..4).map(|_| AtomicU32::new(0)).collect();
            crate::port::par_for(4, &|j| { inner[j].fetch_add(1, SeqCst); });
            if inner.iter().any(|c| c.load(SeqCst) != 1) { panic!("threads-check: a nested unit did not run once"); }
        }
        if i as i32 == fail_a || i as i32 == fail_b { panic!("threads-check: unit {} failed", i); }
        ran[i].fetch_add(1, SeqCst);
    });
    crate::port::install_executor(was);
    if ran.iter().any(|c| c.load(SeqCst) != 1) { panic!("threads-check: a unit did not run exactly once"); }
    let spread = threads.lock().unwrap().len();
    spread as i32
}
