
// D1744 harness (scratch only): the Rust driver with a counting global
// allocator; at exit, the most heap bytes ever live, on stderr.
mod peak_alloc {
    use std::alloc::{GlobalAlloc, Layout, System};
    use std::sync::atomic::{AtomicUsize, Ordering};
    pub static LIVE: AtomicUsize = AtomicUsize::new(0);
    pub static PEAK: AtomicUsize = AtomicUsize::new(0);
    pub struct Counting;
    fn up(n: usize) {
        let v = LIVE.fetch_add(n, Ordering::Relaxed) + n;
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
            if !r.is_null() { up(l.size()); }
            if l.size() >= (64 << 20) { log(0, l.size(), false); }
            r
        }
        unsafe fn alloc_zeroed(&self, l: Layout) -> *mut u8 {
            let r = System.alloc_zeroed(l);
            if !r.is_null() { up(l.size()); }
            if l.size() >= (64 << 20) { log(0, l.size(), false); }
            r
        }
        unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
            System.dealloc(p, l);
            LIVE.fetch_sub(l.size(), Ordering::Relaxed);
            if l.size() >= (64 << 20) { log(l.size(), 0, false); }
        }
        unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
            let r = System.realloc(p, l, n);
            if n >= (64 << 20) { log(l.size(), n, r != p); }
            if !r.is_null() {
                if n > l.size() { up(n - l.size()); } else { LIVE.fetch_sub(l.size() - n, Ordering::Relaxed); }
            }
            r
        }
    }
    #[global_allocator]
    static A: Counting = Counting;
    extern "C" { fn atexit(cb: extern "C" fn()) -> i32; fn write(fd: i32, b: *const u8, n: usize) -> isize; }
    fn put(buf: &mut [u8; 160], at: &mut usize, mut v: usize) {
        let mut d = [0u8; 24]; let mut k = 0;
        if v == 0 { d[0] = b'0'; k = 1; }
        while v > 0 { d[k] = b'0' + (v % 10) as u8; v /= 10; k += 1; }
        while k > 0 { k -= 1; buf[*at] = d[k]; *at += 1; }
        buf[*at] = b' '; *at += 1;
    }
    unsafe fn log(old: usize, new: usize, moved: bool) {
        let mut buf = [0u8; 160]; let mut at = 0;
        for c in b"realloc_mb " { buf[at] = *c; at += 1; }
        put(&mut buf, &mut at, old >> 20); put(&mut buf, &mut at, new >> 20);
        put(&mut buf, &mut at, moved as usize); put(&mut buf, &mut at, LIVE.load(Ordering::Relaxed) >> 20);
        buf[at] = b'\n'; at += 1;
        write(2, buf.as_ptr(), at);
    }
    extern "C" fn report() {
        eprintln!("peak_heap_mb {:.1}", PEAK.load(Ordering::Relaxed) as f64 / 1048576.0);
    }
    pub fn install() { unsafe { atexit(report); } }
}
