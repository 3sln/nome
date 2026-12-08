p = 'w4/rust/port.rs'
s = open(p).read()
s = s.replace('fn prof_now() -> u64 {', 'fn prof_now_old() -> u64 {')
s += '''
static PROF_START: std::sync::OnceLock<std::time::Instant> = std::sync::OnceLock::new();
thread_local! { static PROF_MAIN: std::cell::Cell<bool> = std::cell::Cell::new(false); static PAR_DEPTH: std::cell::Cell<u32> = std::cell::Cell::new(0); }
pub static PAR_NS: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
pub static PAR_N: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
pub fn prof_main() { PROF_START.get_or_init(std::time::Instant::now); PROF_MAIN.with(|m| m.set(true)); }
fn prof_now() -> u64 { PROF_START.get_or_init(std::time::Instant::now).elapsed().as_nanos() as u64 }
pub fn par_dump() -> String { let ns = PAR_NS.swap(0, std::sync::atomic::Ordering::Relaxed); let c = PAR_N.swap(0, std::sync::atomic::Ordering::Relaxed); format!("  {:<32} {:>8.3} s {:>9} calls\\n", "PAR_FOR", ns as f64 * 1e-9, c) }
'''
assert 'pub fn prof_enter(i: usize) -> u64 {' in s
s = s.replace('pub fn prof_enter(i: usize) -> u64 {', 'pub fn prof_enter(i: usize) -> u64 { if !PROF_MAIN.with(|m| m.get()) { return 0; } prof_enter_i(i) }\npub fn prof_enter_i(i: usize) -> u64 {')
s = s.replace('pub fn prof_exit(i: usize, t0: u64) {', 'pub fn prof_exit(i: usize, t0: u64) { if !PROF_MAIN.with(|m| m.get()) { return; } prof_exit_i(i, t0) }\npub fn prof_exit_i(i: usize, t0: u64) {')
old = '    executor.run(n, &wrapped);'
assert old in s
s = s.replace(old, '''    let __main = PROF_MAIN.with(|m| m.get()); let __d = PAR_DEPTH.with(|d| { let v = d.get(); d.set(v + 1); v });
    let __t = if __main && __d == 0 { prof_now() } else { 0 };
    executor.run(n, &wrapped);
    PAR_DEPTH.with(|d| d.set(d.get() - 1));
    if __main && __d == 0 { PAR_NS.fetch_add(prof_now() - __t, std::sync::atomic::Ordering::Relaxed); PAR_N.fetch_add(1, std::sync::atomic::Ordering::Relaxed); }''', 1)
open(p, 'w').write(s)
t = open('../../bench/path10x/threads.rs').read()
t = t.replace('fn main() {', 'fn main() { port::prof_main();', 1)
t = t.replace('            println!("round {}', '            print!("{}{}", port::prof_dump(), port::par_dump());\n            println!("round {}', 1)
open('w4/rust/main.rs', 'w').write(t)
