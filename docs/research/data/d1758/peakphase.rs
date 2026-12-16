
// D1751 harness (scratch only): the Rust driver with a counting global
// allocator (D1744's), plus phase marks: at each mark, the most bytes live
// since the mark before, and the bytes live now, on stderr.
mod peak_alloc {
    use std::alloc::{GlobalAlloc, Layout, System};
    use std::sync::atomic::{AtomicUsize, Ordering};
    pub static LIVE: AtomicUsize = AtomicUsize::new(0);
    pub static PEAK: AtomicUsize = AtomicUsize::new(0);
    pub static PPEAK: AtomicUsize = AtomicUsize::new(0);
    pub struct Counting;
    pub static BIG: AtomicUsize = AtomicUsize::new(usize::MAX);
    extern "C" { fn write(fd: i32, b: *const u8, n: usize) -> isize; }
    struct Buf { b: [u8; 160], n: usize }
    impl core::fmt::Write for Buf {
        fn write_str(&mut self, s: &str) -> core::fmt::Result {
            let k = s.len().min(160 - self.n);
            self.b[self.n..self.n + k].copy_from_slice(&s.as_bytes()[..k]); self.n += k; Ok(())
        }
    }
    fn big(kind: &str, old: usize, new: usize) {
        let t = BIG.load(Ordering::Relaxed);
        if old.max(new) < t { return; }
        let mut b = Buf { b: [0; 160], n: 0 };
        let _ = core::fmt::write(&mut b, format_args!("big {} {:.1} -> {:.1} live {:.1}\n", kind,
            old as f64 / 1048576.0, new as f64 / 1048576.0, LIVE.load(Ordering::Relaxed) as f64 / 1048576.0));
        unsafe { write(2, b.b.as_ptr(), b.n); }
    }
    fn up(n: usize) {
        let v = LIVE.fetch_add(n, Ordering::Relaxed) + n;
        if v > PPEAK.load(Ordering::Relaxed) { PPEAK.store(v, Ordering::Relaxed); }
        let mut p = PEAK.load(Ordering::Relaxed);
        while v > p {
            match PEAK.compare_exchange_weak(p, v, Ordering::Relaxed, Ordering::Relaxed) {
                Ok(_) => break,
                Err(q) => p = q,
            }
        }
    }
    unsafe impl GlobalAlloc for Counting {
        unsafe fn alloc(&self, l: Layout) -> *mut u8 {
            let r = System.alloc(l);
            if !r.is_null() { up(l.size()); big("alloc", 0, l.size()); }
            r
        }
        unsafe fn alloc_zeroed(&self, l: Layout) -> *mut u8 {
            let r = System.alloc_zeroed(l);
            if !r.is_null() { up(l.size()); }
            r
        }
        unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
            System.dealloc(p, l);
            LIVE.fetch_sub(l.size(), Ordering::Relaxed);
            big("free", l.size(), 0);
        }
        unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
            let r = System.realloc(p, l, n);
            if !r.is_null() {
                if n > l.size() { up(n - l.size()); } else { LIVE.fetch_sub(l.size() - n, Ordering::Relaxed); }
                big("realloc", l.size(), n);
            }
            r
        }
    }
    #[global_allocator]
    static A: Counting = Counting;
    extern "C" { fn atexit(cb: extern "C" fn()) -> i32; }
    pub fn mark(name: &str) {
        let live = LIVE.load(Ordering::Relaxed);
        let p = PPEAK.swap(live, Ordering::Relaxed);
        eprintln!("mark {} phase_peak_before {:.1} live {:.1}", name, p as f64 / 1048576.0, live as f64 / 1048576.0);
    }
    extern "C" fn report() {
        mark("exit");
        eprintln!("peak_heap_mb {:.1}", PEAK.load(Ordering::Relaxed) as f64 / 1048576.0);
    }
    pub fn install() {
        unsafe { atexit(report); }
        if let Ok(v) = std::env::var("NOME_BIGLOG") { if let Ok(m) = v.parse::<usize>() { BIG.store(m << 20, Ordering::Relaxed); } }
    }
}
