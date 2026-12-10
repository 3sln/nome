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

/// Claims and runs units until none are left.
fn pull(job: Job, n: usize) {
    loop {
        let i = NEXT.fetch_add(1, SeqCst);
        if i >= n { return; }
        UNIT.with(|u| u.set(Some(i)));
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

fn worker_loop() {
    WORKER.with(|w| w.set(true));
    let mut seen = 0u32;
    loop {
        let (job, n) = {
            let mut s = state();
            loop {
                match s.job {
                    Some((job, n)) if s.gen != seen => {
                        seen = s.gen;
                        s.inside += 1;
                        break (job, n);
                    }
                    _ => s = WAKE.wait(s).unwrap_or_else(|p| p.into_inner()),
                }
            }
        };
        pull(job, n);
        let mut s = state();
        s.inside -= 1;
        SIGNAL.notify_all();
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

/// Waits until every unit of an `n`-unit run has ended and no worker holds it.
fn settle(n: usize) {
    let mut s = state();
    while STOPPED.load(SeqCst) == 0 && (DONE.load(SeqCst) < n || s.inside > 0) {
        s = SIGNAL.wait(s).unwrap_or_else(|p| p.into_inner());
    }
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
        // (every unit ended and `inside` is 0), and it is unpublished before
        // this returns.
        let job: Job = unsafe { std::mem::transmute::<&(dyn Fn(usize) + Sync), Job>(job) };
        FAILURES.lock().unwrap_or_else(|p| p.into_inner()).clear();
        DONE.store(0, SeqCst);
        NEXT.store(0, SeqCst);
        {
            let mut s = state();
            s.gen = s.gen.wrapping_add(1);
            s.job = Some((job, n));
            WAKE.notify_all();
        }
        pull(job, n);
        settle(n);
        // Unpublished under the lock, so a worker waking late finds nothing.
        state().job = None;
        if let Some(msg) = lowest_failure() { panic!("{}", msg); }
    }
}

/// The pool's executor once `nome_threads_start` has run, else none.
pub fn executor() -> Option<std::sync::Arc<dyn crate::port::Executor>> {
    if STARTED.load(SeqCst) > 0 { Some(std::sync::Arc::new(PoolExecutor)) } else { None }
}

// A CHECK OF THE POOL ON ITS OWN (`bb wasm`'s pool arm): `n` units through
// `par_for` and this executor, units `fail_a` and `fail_b` (negative: none)
// panicking with their index in the message; unit `nested` (negative: none)
// runs a nested 4-unit loop. Answers how many distinct threads ran a unit, so
// the gate sees the work spread; a skipped or repeated unit is `par_for`'s
// `executor-contract`.
#[cfg(nome_threads_test)]
#[no_mangle]
pub extern "C" fn nome_threads_check(n: i32, fail_a: i32, fail_b: i32, nested: i32) -> i32 {
    let n = n.max(0) as usize;
    let ran: Vec<AtomicU32> = (0..n).map(|_| AtomicU32::new(0)).collect();
    let threads = Mutex::new(Vec::<std::thread::ThreadId>::new());
    let was = crate::port::install_executor(executor());
    crate::port::par_for(n, &|i| {
        let id = std::thread::current().id();
        { let mut t = threads.lock().unwrap(); if !t.contains(&id) { t.push(id); } }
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
