// D1895 probe: a sampler thread every SAMPLE_MS (default 5) tracks the most of
// heap live (counting allocator) + mapped arena bytes (port::mapped_bytes) at
// once; per-window lines print live, mapped, RSS and footprint.
mod memsample {
    use std::sync::atomic::{AtomicUsize, Ordering};
    pub static BOTH: AtomicUsize = AtomicUsize::new(0);
    extern "C" {
        fn mach_task_self() -> u32;
        fn task_info(t: u32, flavor: i32, out: *mut u64, cnt: *mut u32) -> i32;
        fn atexit(cb: extern "C" fn()) -> i32;
    }
    pub fn vm() -> (u64, u64) {
        let mut b = [0u64; 64]; let mut n: u32 = 128;
        unsafe { task_info(mach_task_self(), 22, b.as_mut_ptr(), &mut n); }
        (b[2], b[18])
    }
    fn mapped() -> usize { crate::port::mapped_bytes().0 }
    fn both() -> usize { crate::peak_alloc::LIVE.load(Ordering::Relaxed) + mapped() }
    pub fn line(tag: &str) {
        let (r, f) = vm();
        let m = |x: usize| x as f64 / 1048576.0;
        eprintln!("sample {} live={:.1} mapped={:.1} rss={:.1} fp={:.1}", tag, m(crate::peak_alloc::LIVE.load(Ordering::Relaxed)), m(mapped()), m(r as usize), m(f as usize));
    }
    extern "C" fn report() {
        eprintln!("mapped_peak_mb {:.1}", crate::port::mapped_bytes().1 as f64 / 1048576.0);
        eprintln!("both_peak_mb {:.1}", BOTH.load(Ordering::Relaxed) as f64 / 1048576.0);
    }
    pub fn start() {
        unsafe { atexit(report); }
        let ms: u64 = std::env::var("SAMPLE_MS").ok().and_then(|s| s.parse().ok()).unwrap_or(5);
        std::thread::spawn(move || loop { std::thread::sleep(std::time::Duration::from_millis(ms)); BOTH.fetch_max(both(), Ordering::Relaxed); });
    }
}
