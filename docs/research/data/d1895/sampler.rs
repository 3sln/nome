// D1895 probe: a sampler thread printing live (counting allocator), RSS,
// footprint, malloc zone allocated/in-use every SAMPLE_MS.
mod memsample {
    #[repr(C)] #[derive(Default)] pub struct MStats { pub blocks: u32, pub in_use: usize, pub max_in_use: usize, pub allocated: usize }
    extern "C" {
        fn mach_task_self() -> u32;
        fn task_info(t: u32, flavor: i32, out: *mut u64, cnt: *mut u32) -> i32;
        fn malloc_zone_statistics(z: *mut u8, s: *mut MStats);
        fn malloc_zone_pressure_relief(z: *mut u8, goal: usize) -> usize;
    }
    pub fn vm() -> (u64, u64, u64) {
        let mut b = [0u64; 64]; let mut n: u32 = 128;
        unsafe { task_info(mach_task_self(), 22, b.as_mut_ptr(), &mut n); }
        (b[2], b[18], b[10]) // resident, phys_footprint, reusable
    }
    pub fn zones() -> (usize, usize) {
        let mut s = MStats::default();
        unsafe { malloc_zone_statistics(std::ptr::null_mut(), &mut s); }
        (s.allocated, s.in_use)
    }
    pub fn line(tag: &str) {
        if tag == "win" && std::env::var("RELIEF").is_ok() { let t = std::time::Instant::now(); let n = unsafe { malloc_zone_pressure_relief(std::ptr::null_mut(), 0) }; eprintln!("relief {:.1}MiB {:.2}ms", n as f64/1048576.0, t.elapsed().as_secs_f64()*1000.0); }
        let (r, f, re) = vm(); let (za, zu) = zones();
        let live = crate::peak_alloc::LIVE.load(std::sync::atomic::Ordering::Relaxed);
        let m = |x: u64| x as f64 / 1048576.0;
        eprintln!("sample {} live={:.1} rss={:.1} fp={:.1} reusable={:.1} zalloc={:.1} zinuse={:.1}", tag, m(live as u64), m(r), m(f), m(re), m(za as u64), m(zu as u64));
    }
    pub fn start() {
        let ms: u64 = std::env::var("SAMPLE_MS").ok().and_then(|s| s.parse().ok()).unwrap_or(500);
        std::thread::spawn(move || { let t0 = std::time::Instant::now(); loop { std::thread::sleep(std::time::Duration::from_millis(ms)); line(&format!("{:.1}", t0.elapsed().as_secs_f64())); } });
    }
}
