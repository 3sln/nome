// The Rust half of nome's host ports.
//
// @kin:link:ns: nome.port
//
// THE MARKER IS BESIDE THE FUNCTION IT DESCRIBES, which is the whole reason
// kin reads annotations rather than a table. A table saying "this kin name
// calls that function, spelled thus per target" sits far from the code and
// drifts silently -- an entry declaring the wrong arity is only exercised
// once some source happens to call it, which may be many commits later.

// @kin:link:form:utf8-len: {:template "crate::port::utf8_len({0})" :arity 1}
pub fn utf8_len(s: &str) -> i32 {
    s.len() as i32
}

// ---------------------------------------------------------------- the Blob
//
// EVERY SFNT TABLE IS BIG-ENDIAN, and has been since 1991. So the readers
// name the order rather than taking the machine's: `u16` here always means
// "two bytes, most significant first", on every target, whatever the host
// CPU does.

// @kin:link:form:blob-len: {:template "crate::port::blob_len({0})" :arity 1}
pub fn blob_len(b: &[u8]) -> i32 {
    b.len() as i32
}

// @kin:link:form:blob-slice: {:template "crate::port::blob_slice({0}, {1}, {2})" :arity 3}
pub fn blob_slice(b: &[u8], from: i32, to: i32) -> &[u8] {
    &b[from as usize..to as usize]
}

// @kin:link:form:blob-u8: {:template "crate::port::blob_u8({0}, {1})" :arity 2}
pub fn blob_u8(b: &[u8], i: i32) -> i32 {
    b[i as usize] as i32
}

// @kin:link:form:blob-u16: {:template "crate::port::blob_u16({0}, {1})" :arity 2}
pub fn blob_u16(b: &[u8], i: i32) -> i32 {
    let i = i as usize;
    ((b[i] as i32) << 8) | (b[i + 1] as i32)
}

// @kin:link:form:blob-i16: {:template "crate::port::blob_i16({0}, {1})" :arity 2}
//
// SIGNED, because a GPOS delta is. Sign-extending is the one place the
// readers differ from each other rather than from the machine.
pub fn blob_i16(b: &[u8], i: i32) -> i32 {
    (blob_u16(b, i) as i16) as i32
}

// ------------------------------------------------------------------ the Sink
//
// ONE FUNCTION, deliberately. The IR's format is the ORDER kin emits in, not
// anything decided here -- so all a host owes is a decimal and a separator,
// and four hosts cannot drift from each other about that.

// ---------------------------------------------------------------- the Cells
//
// THE THIRD THING, after `Blob` and `Sink`. A blob is read and never written,
// a sink is written and never read, and tree construction needs the one that
// is both: a stack of open elements is pushed, popped, and INDEXED INTO --
// "has an element in scope" walks it, and the adoption agency algorithm
// reaches into the middle of it.
//
// One primitive serves the node arena, the stack and the list of active
// formatting elements, because all three are a growable run of integers and
// SPEC 4 already says the DOM is arenas of indices rather than pointers.
//
// A READ NESTED INSIDE A WRITE DOES NOT COMPILE, which is Rust holding the
// line for the other three: `cells_set(c, i, cells_at(c, j))` borrows `c`
// mutably and then immutably while that borrow lives. Bind the read to a
// `let` first. The generated Rust is compiled by the identity gate, so this
// is caught at the gate rather than in somebody's build.
// THE WINDOWS' ARENAS ARE PAGES OF THEIR OWN (D1895). A windowed render (EW2's
// eager windows, BG2b-4's generator windows) builds every window as a fresh
// small document and drops it: some two thousand arenas a window grow past
// 32 KiB, through 16 MiB -- macOS malloc's MEDIUM range, whose blocks come
// from a magazine per CPU core. The render thread moves between cores on a
// loaded machine, so window n+1 allocates from a magazine whose regions
// window n's frees did not reach (those went back to their regions' own
// magazines, marked reusable and still counted resident): the process kept
// 0.19 MiB of RSS a page while its live heap stayed flat (D1894: 2,025 MiB
// RSS for 162 MiB live at 10,724 pages; `MallocMaxMediumMagazines=1` alone
// held 1,977 pages to 1.3x live, D1895). While a windowed render runs
// (`MappedArenas`), an arena that grows to 32 KiB or more takes its storage
// straight from the system (`mmap`) and gives it back whole when it is
// dropped or grows again (`munmap`): no allocator holds it between windows.
// NOT LOGIC: no cell changes, only where the cells are stored (the output is
// the same bytes; `bb limits`' `window-rss` row holds the RSS to the live
// heap). Off a windowed render, and where there is no `mmap` (Windows,
// wasm), an arena is the heap's `Vec` storage it always was. Go, Java and C#
// grow through a collector whose heap the next window reuses (Go stayed
// within 1.4x its live heap in D1894).
const MAP_MIN_BYTES: usize = 32 << 10;
const MAP_GRAIN: usize = 16 << 10;

#[cfg(unix)]
mod pages {
    extern "C" {
        fn mmap(addr: *mut u8, len: usize, prot: i32, flags: i32, fd: i32, off: i64) -> *mut u8;
        fn munmap(addr: *mut u8, len: usize) -> i32;
    }
    #[cfg(any(target_os = "macos", target_os = "ios", target_os = "freebsd", target_os = "openbsd", target_os = "netbsd"))]
    const MAP_ANON: i32 = 0x1000;
    #[cfg(not(any(target_os = "macos", target_os = "ios", target_os = "freebsd", target_os = "openbsd", target_os = "netbsd")))]
    const MAP_ANON: i32 = 0x20;
    /// `bytes` of fresh zeroed pages (PROT_READ | PROT_WRITE, MAP_PRIVATE |
    /// MAP_ANON), or None: the caller takes the heap instead.
    pub(crate) fn map(bytes: usize) -> Option<*mut i32> {
        let p = unsafe { mmap(std::ptr::null_mut(), bytes, 1 | 2, 2 | MAP_ANON, -1, 0) };
        if p.is_null() || p as isize == -1 { None } else { Some(p as *mut i32) }
    }
    pub(crate) fn unmap(p: *mut i32, bytes: usize) {
        unsafe { munmap(p as *mut u8, bytes); }
    }
}
#[cfg(not(unix))]
mod pages {
    pub(crate) fn map(_bytes: usize) -> Option<*mut i32> { None }
    pub(crate) fn unmap(_p: *mut i32, _bytes: usize) {}
}

thread_local! {
    static MAPPING: std::cell::Cell<u32> = const { std::cell::Cell::new(0) };
}
static MAPPED_LIVE: std::sync::atomic::AtomicUsize = std::sync::atomic::AtomicUsize::new(0);
static MAPPED_PEAK: std::sync::atomic::AtomicUsize = std::sync::atomic::AtomicUsize::new(0);

/// The bytes of arena storage mapped now, and the most since the last
/// `mapped_reset`: what a heap counter does not see of a windowed render.
pub(crate) fn mapped_bytes() -> (usize, usize) {
    use std::sync::atomic::Ordering::Relaxed;
    (MAPPED_LIVE.load(Relaxed), MAPPED_PEAK.load(Relaxed))
}

pub(crate) fn mapped_reset() {
    use std::sync::atomic::Ordering::Relaxed;
    MAPPED_PEAK.store(MAPPED_LIVE.load(Relaxed), Relaxed);
}

fn mapping() -> bool {
    MAPPING.try_with(|m| m.get() > 0).unwrap_or(false)
}

/// While held, the thread's arenas of 32 KiB or more are mapped pages of
/// their own (see `MAP_MIN_BYTES`); nested holds are one.
pub(crate) struct MappedArenas(());

pub(crate) fn mapped_arenas() -> MappedArenas {
    let _ = MAPPING.try_with(|m| m.set(m.get() + 1));
    MappedArenas(())
}

impl Drop for MappedArenas {
    fn drop(&mut self) {
        let _ = MAPPING.try_with(|m| m.set(m.get().saturating_sub(1)));
    }
}

/// An arena's storage: a heap `Vec<i32>`'s parts, or mapped pages
/// (`mapped`). Storage changes only in `grow_to`, `shrink_to_fit` and
/// `release`.
pub(crate) struct Buf {
    ptr: std::ptr::NonNull<i32>,
    len: usize,
    cap: usize,
    mapped: bool,
}

// SAFETY: a Buf owns its storage as a Vec<i32> does.
unsafe impl Send for Buf {}
unsafe impl Sync for Buf {}

impl Default for Buf {
    fn default() -> Buf {
        Buf { ptr: std::ptr::NonNull::dangling(), len: 0, cap: 0, mapped: false }
    }
}

impl Buf {
    fn from_vec(v: Vec<i32>) -> Buf {
        let mut v = std::mem::ManuallyDrop::new(v);
        let (len, cap) = (v.len(), v.capacity());
        Buf { ptr: std::ptr::NonNull::new(v.as_mut_ptr()).unwrap(), len, cap, mapped: false }
    }

    /// The heap-held storage as the Vec it is; whoever takes it gives the
    /// parts back through `set`.
    unsafe fn as_vec(&self) -> std::mem::ManuallyDrop<Vec<i32>> {
        std::mem::ManuallyDrop::new(Vec::from_raw_parts(self.ptr.as_ptr(), self.len, self.cap))
    }

    // These parts, the old ones neither freed nor dropped.
    fn set(&mut self, b: Buf) {
        let b = std::mem::ManuallyDrop::new(b);
        self.ptr = b.ptr;
        self.len = b.len;
        self.cap = b.cap;
        self.mapped = b.mapped;
    }

    // The storage given back; the Buf is empty.
    fn release(&mut self) {
        if self.mapped {
            pages::unmap(self.ptr.as_ptr(), self.cap * 4);
            MAPPED_LIVE.fetch_sub(self.cap * 4, std::sync::atomic::Ordering::Relaxed);
        } else if self.cap > 0 {
            unsafe { drop(std::mem::ManuallyDrop::into_inner(self.as_vec())); }
        }
        self.set(Buf::default());
    }

    /// A header over the same storage, for a `ManuallyDrop` view only.
    unsafe fn alias(&self) -> Buf {
        Buf { ptr: self.ptr, len: self.len, cap: self.cap, mapped: self.mapped }
    }

    pub(crate) fn len(&self) -> usize { self.len }
    pub(crate) fn capacity(&self) -> usize { self.cap }
    pub(crate) fn as_ptr(&self) -> *const i32 { self.ptr.as_ptr() }
    pub(crate) fn as_mut_ptr(&mut self) -> *mut i32 { self.ptr.as_ptr() }
    pub(crate) unsafe fn set_len(&mut self, n: usize) { self.len = n; }
    pub(crate) fn clear(&mut self) { self.len = 0; }
    pub(crate) fn truncate(&mut self, n: usize) { if n < self.len { self.len = n; } }

    // Empty storage for `cap` cells: pages while the thread holds
    // `MappedArenas` and the room is MAP_MIN_BYTES or more, else the heap.
    fn fresh(cap: usize) -> Buf {
        if cap * 4 >= MAP_MIN_BYTES && mapping() {
            let bytes = (cap * 4 + MAP_GRAIN - 1) / MAP_GRAIN * MAP_GRAIN;
            if let Some(p) = pages::map(bytes) {
                use std::sync::atomic::Ordering::Relaxed;
                let now = MAPPED_LIVE.fetch_add(bytes, Relaxed) + bytes;
                MAPPED_PEAK.fetch_max(now, Relaxed);
                return Buf { ptr: std::ptr::NonNull::new(p).unwrap(), len: 0, cap: bytes / 4, mapped: true };
            }
        }
        Buf::from_vec(Vec::with_capacity(cap))
    }

    // Room for `cap` cells in all, the cells kept.
    fn grow_to(&mut self, cap: usize) {
        if cap <= self.cap { return; }
        if !self.mapped && !(cap * 4 >= MAP_MIN_BYTES && mapping()) {
            // The heap's own `realloc`, as before D1895.
            let mut v = unsafe { self.as_vec() };
            let len = v.len();
            v.reserve_exact(cap - len);
            self.set(Buf::from_vec(std::mem::ManuallyDrop::into_inner(v)));
            return;
        }
        let mut b = Buf::fresh(cap);
        unsafe { std::ptr::copy_nonoverlapping(self.ptr.as_ptr(), b.ptr.as_ptr(), self.len); }
        b.len = self.len;
        self.release();
        self.set(b);
    }

    pub(crate) fn reserve_exact(&mut self, n: usize) {
        if self.len + n > self.cap { self.grow_to(self.len + n); }
    }

    // `Vec`'s own amortised growth, for the pushes that do not ask first.
    fn reserve(&mut self, n: usize) {
        if self.len + n > self.cap { self.grow_to((self.len + n).max(self.cap * 2).max(8)); }
    }

    pub(crate) fn push(&mut self, v: i32) {
        if self.len == self.cap { self.reserve(1); }
        unsafe { self.ptr.as_ptr().add(self.len).write(v); }
        self.len += 1;
    }

    pub(crate) fn extend_from_slice(&mut self, s: &[i32]) {
        self.reserve(s.len());
        unsafe { std::ptr::copy_nonoverlapping(s.as_ptr(), self.ptr.as_ptr().add(self.len), s.len()); }
        self.len += s.len();
    }

    pub(crate) fn resize(&mut self, n: usize, v: i32) {
        if n > self.len {
            self.reserve(n - self.len);
            for i in self.len..n { unsafe { self.ptr.as_ptr().add(i).write(v); } }
        }
        self.len = n;
    }

    pub(crate) fn shrink_to_fit(&mut self) {
        if self.cap == self.len { return; }
        if !self.mapped {
            let mut v = unsafe { self.as_vec() };
            v.shrink_to_fit();
            self.set(Buf::from_vec(std::mem::ManuallyDrop::into_inner(v)));
            return;
        }
        let mut b = Buf::fresh(self.len);
        if b.cap >= self.cap { return; }
        unsafe { std::ptr::copy_nonoverlapping(self.ptr.as_ptr(), b.ptr.as_ptr(), self.len); }
        b.len = self.len;
        self.release();
        self.set(b);
    }
}

impl Extend<i32> for Buf {
    fn extend<I: IntoIterator<Item = i32>>(&mut self, it: I) {
        for v in it { self.push(v); }
    }
}

impl Drop for Buf {
    fn drop(&mut self) { self.release(); }
}

impl Clone for Buf {
    fn clone(&self) -> Buf {
        let mut b = Buf::fresh(self.len);
        b.extend_from_slice(self);
        b
    }
}

impl std::ops::Deref for Buf {
    type Target = [i32];
    fn deref(&self) -> &[i32] { unsafe { std::slice::from_raw_parts(self.ptr.as_ptr(), self.len) } }
}

impl std::ops::DerefMut for Buf {
    fn deref_mut(&mut self) -> &mut [i32] { unsafe { std::slice::from_raw_parts_mut(self.ptr.as_ptr(), self.len) } }
}

/// CLONEABLE, which Rust needs and the other three get for nothing: SPEC
/// §5.3 rule 7 puts one parsed stylesheet in two positions of the cascade,
/// and a host that cannot alias the arenas has to copy them. What is saved
/// is the WORK -- nothing is tokenized, built, pruned or marked twice --
/// which is what the rule is about.
#[derive(Clone)]
pub struct Cells {
    v: Buf,
}

// A SCRATCH POOL (`path-to-10x.md` K4, track CP S-A). The engine makes a
// fresh arena wherever kin writes `new-cells` -- some forty a paragraph in the
// text pass alone -- and each one grows from nothing, a `realloc` a doubling.
// A dropped arena's buffer goes back to a small per-thread pool, emptied, and
// the next `new` takes it: the same allocations, made once. NOT LOGIC: what
// an arena holds is unchanged (a `new` arena is EMPTY, whichever buffer it
// got -- `celltest.kin` is the law), so the output is the same bytes; only
// the allocator's work moves. BOUNDED both ways, so a long run cannot keep
// a large buffer or many of them: at most 256 buffers of at most 4096 cells,
// 4 MiB a thread. Go, Java and C# allocate through a collector and keep
// `Vec::new`'s plain shape.
const POOL_MAX: usize = 256;
const POOL_CELLS: usize = 1 << 12;

thread_local! {
    static POOL: std::cell::RefCell<Vec<Buf>> =
        const { std::cell::RefCell::new(Vec::new()) };
}

impl Cells {
    pub fn new() -> Cells {
        let v = POOL.with(|p| p.borrow_mut().pop()).unwrap_or_default();
        Cells { v }
    }
}

impl Drop for Cells {
    fn drop(&mut self) {
        let cap = self.v.capacity();
        if cap == 0 || cap > POOL_CELLS {
            return;
        }
        let mut v = std::mem::take(&mut self.v);
        v.clear();
        // `try_with`, because a thread being torn down may drop an arena
        // after its pool is gone; that buffer is simply freed.
        let _ = POOL.try_with(|p| {
            if let Ok(mut p) = p.try_borrow_mut() {
                if p.len() < POOL_MAX {
                    p.push(v);
                }
            }
        });
    }
}

impl Default for Cells {
    fn default() -> Cells {
        Cells::new()
    }
}

// @kin:link:form:cells-len: {:template "crate::port::cells_len({0})" :arity 1}
pub fn cells_len(c: &Cells) -> i32 {
    c.v.len() as i32
}

// @kin:link:form:cells-at: {:template "crate::port::cells_at({0}, {1})" :arity 2}
pub fn cells_at(c: &Cells, i: i32) -> i32 {
    c.v[i as usize]
}

// @kin:link:form:cells-set: {:template "crate::port::cells_set({0}, {1}, {2})" :arity 3}
pub fn cells_set(c: &mut Cells, i: i32, v: i32) {
    c.v[i as usize] = v;
}

// @kin:link:form:cells-push: {:template "crate::port::cells_push({0}, {1})" :arity 2}
//
// Answers the index it wrote, because everything that pushes wants it: a node
// IS its index, and an arena that made the caller ask for the length again
// would be an arena with a race in every language that has one.
pub fn cells_push(c: &mut Cells, v: i32) -> i32 {
    let len = c.v.len();
    if len == c.v.capacity() {
        buf_reserve(&mut c.v, 1);
    }
    // D1691: `Vec::push` less its own capacity check, which the line above
    // has made (and grown through `arena_reserve`, so the ceiling holds):
    // one compare a push, as before the guard.
    unsafe {
        c.v.as_mut_ptr().add(len).write(v);
        c.v.set_len(len + 1);
    }
    len as i32
}

// @kin:link:form:cells-drop: {:template "crate::port::cells_drop({0}, {1})" :arity 2}
//
// Truncates TO a length rather than removing a count, so popping three and
// popping to three are different calls and neither is spelled like the other.
pub fn cells_drop(c: &mut Cells, n: i32) {
    c.v.truncate(n as usize);
}

// @kin:link:form:cells-release: {:template "crate::port::cells_release({0})" :arity 1}
//
// D1633: empty AND its buffer freed (see the Go half); `truncate` keeps the
// capacity. The buffer is not offered to the scratch pool: the arenas this
// is for are far past its bound.
pub fn cells_release(c: &mut Cells) {
    c.v = Buf::default();
}

// @kin:link:form:cells-swap: {:template "crate::port::cells_swap({0}, {1})" :arity 2}
//
// D1654: two arenas' contents exchanged, nothing copied (see the Go half).
pub fn cells_swap(a: &mut Cells, b: &mut Cells) {
    std::mem::swap(&mut a.v, &mut b.v);
}

// @kin:link:form:cells-fill: {:template "crate::port::cells_fill({0}, {1}, {2})" :arity 3}
//
// `n` copies of `v` pushed at once, answering the new length (see the Go
// half). No `n` above zero, no change.
pub fn cells_fill(c: &mut Cells, n: i32, v: i32) -> i32 {
    if n > 0 {
        let len = c.v.len() + n as usize;
        if len > c.v.capacity() {
            buf_reserve(&mut c.v, n as usize);
        }
        c.v.resize(len, v);
    }
    c.v.len() as i32
}

// @kin:link:form:cells-append: {:template "crate::port::cells_append({0}, {1}, {2}, {3})" :arity 4}
//
// `from`'s cells `at`..`at+n` pushed onto `c` at once, answering the new
// length; out of range panics as the loop's `cells_at` did.
pub fn cells_append(c: &mut Cells, from: &Cells, at: i32, n: i32) -> i32 {
    if n > 0 {
        if c.v.len() + n as usize > c.v.capacity() {
            buf_reserve(&mut c.v, n as usize);
        }
        c.v.extend_from_slice(&from.v[at as usize..(at as usize + n as usize)]);
    }
    c.v.len() as i32
}

// THE MOST CELLS ONE ARENA HOLDS (D1691): kin's `lk-arena-ceiling`, the same
// number in all four hosts (see the Go half): C#'s `Array.MaxLength`, the
// smallest array the four can make. A Cells or Bytes that would grow past it
// is refused by name where it grows, never a length that wraps in `as i32`.
pub const ARENA_CEILING: usize = 2147483591;

// @kin:link:form:arena-refused: {:template "crate::port::arena_refused({0})" :arity 1}
#[cold]
#[inline(never)]
pub fn arena_refused(cells: i64) -> i32 {
    panic!(
        "arena-ceiling: this document needs {} cells in one arena, past the {} \
         one arena holds in every host -- render it as smaller documents.",
        cells, ARENA_CEILING
    )
}

// Room for `n` more cells, refused past the ceiling, and a capacity that
// never passes it either (doubled, at least eight, at most the ceiling; D1758:
// a quarter more, not doubled, once an arena holds `ARENA_GROW_SLOW` cells --
// Go's own `append` past 256 elements -- so a large arena carries at most a
// quarter of its length unused, not as much again; see `cells_reserve`): a
// `Vec` grown its own way could hold more than the ceiling, which a push then
// filled unasked -- the arena would differ from C#'s and Java's at the edge.
// A push asks only when it is about to grow (the check `Vec::push` makes
// anyway), a fill or an append only when it will; the parallel stages'
// merges append a worker's output whole. Cold and out of line, so the push
// every kin call site inlines stays a compare.
#[cold]
#[inline(never)]
pub fn arena_reserve<T>(v: &mut Vec<T>, n: usize) {
    let (len, cap) = (v.len(), v.capacity());
    if len + n > ARENA_CEILING {
        arena_refused((len + n) as i64);
    }
    if len + n > cap {
        let step = if cap >= ARENA_GROW_SLOW { cap + cap / 4 } else { cap.saturating_mul(2) };
        let want = (len + n).max(step).max(8).min(ARENA_CEILING);
        v.reserve_exact(want - len);
    }
}

// `arena_reserve` for a Cells' storage (D1895): the same ceiling and rule.
#[cold]
#[inline(never)]
fn buf_reserve(v: &mut Buf, n: usize) {
    let (len, cap) = (v.len(), v.capacity());
    if len + n > ARENA_CEILING {
        arena_refused((len + n) as i64);
    }
    if len + n > cap {
        let step = if cap >= ARENA_GROW_SLOW { cap + cap / 4 } else { cap.saturating_mul(2) };
        let want = (len + n).max(step).max(8).min(ARENA_CEILING);
        v.reserve_exact(want - len);
    }
}


// D1758: where an arena's growth turns from doubling to a quarter more (in
// cells or bytes): 1,048,576, 4 MiB of cells. The four hosts' one number.
const ARENA_GROW_SLOW: usize = 1 << 20;

// `nome.lang`'s `cells-reserve` (D1758; Go's alone before): room for `want`
// cells in all, held at once, where kin knows the size an arena reaches (the
// layout model, the paint rows); no cell changes. Past the ceiling, refused.
pub fn cells_reserve(c: &mut Cells, want: i32) {
    let want = want.max(0) as usize;
    if want > ARENA_CEILING {
        arena_refused(want as i64);
    }
    if want > c.v.capacity() {
        let len = c.v.len();
        c.v.reserve_exact(want - len);
    }
}

// `nome.lang`'s `cells-trim` (D1758): the storage cut to the length, for an
// arena whose growth is over; no cell changes, and it grows again as before.
pub fn cells_trim(c: &mut Cells) {
    c.v.shrink_to_fit();
}

// ---------------------------------------------------------------- the Bytes
//
// HK.0's `Bytes` (`nome.lang`): an owned, growable byte run kin writes and
// reads -- a `Vec<u8>`, viewed as a `Blob` by slicing. Push keeps the low
// eight bits, as every other target's does.
pub fn bytes_push(b: &mut Vec<u8>, v: i32) -> i32 {
    let len = b.len();
    if len == b.capacity() {
        arena_reserve(b, 1);
    }
    // As `cells_push`: the capacity is checked once, here.
    unsafe {
        b.as_mut_ptr().add(len).write(v as u8);
        b.set_len(len + 1);
    }
    len as i32
}

pub fn bytes_drop(b: &mut Vec<u8>, n: i32) -> i32 {
    b.truncate(n as usize);
    n
}

// @kin:link:form:sink-i32: {:template "crate::port::sink_i32({0}, {1})" :arity 2}
pub fn sink_i32(s: &mut String, v: i32) {
    // DIGITS ON THE STACK, not a `String` per cell: a bundle is millions of
    // cells (every bundled face travels in one, ~20 MB), and `to_string`'s
    // allocation and free were most of `marshal` (D1315). Same text.
    let mut buf = [0u8; 12];
    let mut at = buf.len();
    let mut u = (v as i64).unsigned_abs();
    loop {
        at -= 1;
        buf[at] = b'0' + (u % 10) as u8;
        u /= 10;
        if u == 0 {
            break;
        }
    }
    if v < 0 {
        at -= 1;
        buf[at] = b'-';
    }
    s.push_str(std::str::from_utf8(&buf[at..]).unwrap_or(""));
    s.push(' ');
}

// -------------------------------------------------------------- the Resource
//
// SCHEME-DISPATCHED, per SPEC 5.3. Every URL in a document reaches here --
// `src`, `href`, `url()`, `@import`, `@font-face src` -- and what resolves it
// is chosen by scheme.
//
// THE PORT ORIGINATES THE ERROR, and it does so the way each language does:
// a returned failure in Rust and Go, an exception in Java and C#. That is
// what `:throws true` in the annotation says, and kin generates the
// propagation from it -- `?` here, a hoist and an error check in Go, nothing
// in the two that unwind.
//
// It used to PANIC here and in Go, because a host-linked form registers a
// TEMPLATE and a template describes a spelling: there was nowhere to say a
// port can fail. kin `8a4a0cb` gave it somewhere.
//
// SO KIN NEVER CONSTRUCTS A FAILURE and does not need a way to. Every failure
// in nome originates at a port -- a resource that will not load, a font that
// will not parse, a limit exceeded -- and kin only ever PROPAGATES one, which
// it already did. That is the fourth answer ROADMAP P0.2e was holding open,
// and this is the first case that tests it.
//
// An unregistered scheme is a NAMED failure and not an empty blob either way:
// a missing resource that reports nothing is the failure mode every document
// pipeline has and nobody wants.
//
// NO NETWORK SCHEME IS REGISTERED. Fetching by default makes a document a
// request forgery and makes rendering non-reproducible; an embedder that wants
// it says so.

// @kin:link:form:resource-get: {:template "crate::port::resource_get({0})" :arity 1 :throws true}
pub fn resource_get(url: &str) -> Result<Vec<u8>, String> {
    if let Some(path) = url.strip_prefix("file:") {
        return std::fs::read(path).map_err(|e| format!("file: {}: {}", path, e));
    }
    if let Some(body) = url.strip_prefix("test:") {
        return Ok(body.as_bytes().to_vec());
    }
    let scheme = url.split(':').next().unwrap_or("");
    Err(format!(
        "no resolver is registered for the `{}:` scheme in `{}` -- register one, \
         or correct the URL. A scheme nome does not know is an error rather than \
         an empty resource.",
        scheme, url
    ))
}

// THE CLOCK AND THE ENTROPY ARE NOT PORTS ANY MORE (D1415). Nothing in kin
// reads a clock -- the writer takes its dates from the document -- and the
// random bytes encryption needs reach kin in the emission job, read by the
// host layer (`Config::entropy`, `crate::nome`) from the engine's own config
// rather than from a process-wide `NOME_FIXED_ENTROPY`.

// ---------------------------------------------------------------- the Limits
//
// EVERY BOUND IS CONFIGURABLE AND EVERY BREACH IS NAMED (SPEC 5.5). The point
// is not the bound -- it is that hitting one produces a sentence saying which
// limit, what the bound was and what was reached, instead of a truncated
// document that looks finished.
//
// A BREACH NEVER RETURNS, which is what lets kin write
// `(if (> n (limit-of K)) (limit-breach K n))` and carry on afterwards
// without the vocabulary needing a way to construct a failure. The port
// originates it, as the resource resolver does.

// @kin:link:form:limit-of: {:template "crate::port::limit_of({0})" :arity 1}
pub fn limit_of(kind: i32) -> i32 {
    if let Some(v) = INSTALLED_LIMITS.with(|m| m.borrow().get(&kind).copied()) {
        return v;
    }
    let (name, default) = limit_spec(kind);
    match std::env::var(format!("NOME_LIMIT_{}", name)) {
        Ok(v) => v.parse().unwrap_or(default),
        Err(_) => default,
    }
}

// @kin:link:form:limit-breach: {:template "crate::port::limit_breach({0}, {1})" :arity 2}
pub fn limit_breach(kind:i32,actual:i32)->i32 {limit_breach_at(kind,actual,limit_of(kind))}
// @kin:link:form:limit-breach-at: {:template "crate::port::limit_breach_at({0}, {1}, {2})" :arity 3}
pub fn limit_breach_at(kind: i32, actual: i32, bound:i32) -> i32 {
    let (name, _) = limit_spec(kind);
    panic!(
        "the {} limit is {} and this document reached {}. Raise it with \
         NOME_LIMIT_{}, or find out why the document needs that much -- a \
         limit is a bound on nome, not a statement about the document.",
        name.to_lowercase().replace('_', " "),
        bound, actual, name
    )
}

// A SETTING IS A CHOICE AND NOT A BOUND, which is why it is a second pair of
// forms and not a seventh limit. `nome.settings` says which settings exist and
// what values each one may have; this says what each is called and what it is
// when nobody said.

// @kin:link:form:setting-of: {:template "crate::port::setting_of({0})" :arity 1}
pub fn setting_of(kind: i32) -> i32 {
    // WHAT A HOST INSTALLED, FIRST. SPEC §5.5: a setting is read through the port
    // by a call that takes only its own name, so a host cannot HAND one over -- it
    // installs it where the port can see it, which is process state per thread. An
    // embedder's config wins over the environment because the environment is the
    // POKE a gate uses from outside and not the surface.
    if let Some(v) = INSTALLED.with(|m| m.borrow().get(&kind).copied()) {
        return v;
    }
    let (name, default) = setting_spec(kind);
    match std::env::var(format!("NOME_SETTING_{}", name)) {
        Ok(v) => v.parse().unwrap_or(default),
        Err(_) => default,
    }
}

thread_local! {
    static INSTALLED_LIMITS: std::cell::RefCell<std::collections::HashMap<i32, i32>> =
        std::cell::RefCell::new(std::collections::HashMap::new());
    /// The settings a host has installed -- see `setting_of`. PER THREAD, because
    /// §6 makes the core single-threaded and "the values in force" is only well
    /// defined there; two configurations used alternately on one thread are two
    /// answers from one table and nome cannot notice.
    static INSTALLED: std::cell::RefCell<std::collections::HashMap<i32, i32>> =
        std::cell::RefCell::new(std::collections::HashMap::new());
}

// ------------------------------------------- registered hyphenation (B15)
//
// AN ENGINE'S REGISTERED DICTIONARIES are one blob `nome.hyphenreg` packed,
// a job input the text pass reads through the port as it reads a setting,
// installed per thread like the settings are. `'static` because a Blob kin
// binds is a borrowed slice: each distinct blob is leaked ONCE and shared by
// every engine that registers the same dictionaries, so the memory is
// bounded by what distinct dictionaries a process registers.

thread_local! {
    static HYPHENATION: std::cell::Cell<&'static [u8]> = const { std::cell::Cell::new(&[]) };
    // The registry the text pass reads: the installed one followed by the
    // bundled dictionaries, merged when a paragraph first asks (B15).
    static HYPHENATION_BLOB: std::cell::Cell<Option<&'static [u8]>> = const { std::cell::Cell::new(None) };
}
static HYPHENATION_PACKS: std::sync::Mutex<Vec<&'static [u8]>> = std::sync::Mutex::new(Vec::new());
static HYPHENATION_MERGED: std::sync::Mutex<Vec<(usize, usize, &'static [u8])>> = std::sync::Mutex::new(Vec::new());

/// The one shared copy of a packed registry, for `install_hyphenation`.
pub fn intern_hyphenation(pack: &[u8]) -> &'static [u8] {
    if pack.is_empty() { return &[]; }
    let mut packs = HYPHENATION_PACKS.lock().unwrap_or_else(|p| p.into_inner());
    if let Some(found) = packs.iter().find(|p| **p == pack) { return found; }
    let leaked: &'static [u8] = Box::leak(pack.to_vec().into_boxed_slice());
    packs.push(leaked);
    leaked
}

/// Puts an engine's registered dictionaries in force on this thread.
pub fn install_hyphenation(pack: &'static [u8]) {
    HYPHENATION.with(|h| h.set(pack));
    HYPHENATION_BLOB.with(|h| h.set(None));
}

// THE BUNDLED DICTIONARIES (B15, SPEC "Bundled dictionaries"): Danish, Dutch,
// French, German, Hungarian, Italian, Portuguese, Spanish, Swedish and
// Turkish, precompiled into `nome.hyphdefaults` and answered as though every
// engine had registered them before its own. Built once, when a paragraph
// first hyphenates. A slim build (the `slim` feature) leaves the module out;
// WebAssembly is slim and is SUPPLIED the same blob when a page first asks
// (`supply_bundled_hyphenation`).
static HYPHENATION_BUNDLED: std::sync::OnceLock<&'static [u8]> = std::sync::OnceLock::new();

/// The engine layer's builders (the port reaches no generated module): the
/// bundled registry (`hd-pack`; none in a slim build) and `hr-merge`.
pub struct HyphenationHooks {
    pub bundled: Option<fn() -> Vec<u8>>,
    pub merge: fn(&[u8], &[u8]) -> Vec<u8>,
}
static HYPHENATION_HOOKS: std::sync::OnceLock<HyphenationHooks> = std::sync::OnceLock::new();

pub fn set_hyphenation_hooks(hooks: HyphenationHooks) {
    let _ = HYPHENATION_HOOKS.set(hooks);
}

fn build_bundled_hyphenation() -> Option<&'static [u8]> {
    let build = HYPHENATION_HOOKS.get()?.bundled?;
    Some(Box::leak(build().into_boxed_slice()))
}

/// The bundled dictionaries' registry blob, empty in a slim build that was
/// supplied none.
pub fn bundled_hyphenation() -> &'static [u8] {
    if let Some(b) = HYPHENATION_BUNDLED.get() { return b; }
    match build_bundled_hyphenation() {
        Some(b) => HYPHENATION_BUNDLED.get_or_init(|| b),
        None => &[],
    }
}

/// A slim build's bundled dictionaries, supplied at run time (the
/// WebAssembly pattern pack, checked by the caller); false if some were
/// already in force.
pub fn supply_bundled_hyphenation(blob: &[u8]) -> bool {
    if HYPHENATION_BUNDLED.get().is_some() { return false; }
    let leaked: &'static [u8] = Box::leak(blob.to_vec().into_boxed_slice());
    HYPHENATION_BUNDLED.set(leaked).is_ok()
}

// @kin:link:form:hyphenation-pack: {:template "crate::port::hyphenation_pack()" :arity 0}
pub fn hyphenation_pack() -> &'static [u8] {
    if let Some(blob) = HYPHENATION_BLOB.with(|h| h.get()) { return blob; }
    let user = HYPHENATION.with(|h| h.get());
    let bundled = bundled_hyphenation();
    let blob: &'static [u8] = if bundled.is_empty() {
        user
    } else if user.is_empty() {
        bundled
    } else {
        let key = (user.as_ptr() as usize, bundled.as_ptr() as usize);
        let mut merged = HYPHENATION_MERGED.lock().unwrap_or_else(|p| p.into_inner());
        match merged.iter().find(|m| (m.0, m.1) == key) {
            Some(m) => m.2,
            None => {
                let merge = HYPHENATION_HOOKS.get().map(|h| h.merge).expect("hyphenation hooks");
                let leaked: &'static [u8] = Box::leak(merge(user, bundled).into_boxed_slice());
                merged.push((key.0, key.1, leaked));
                leaked
            }
        }
    };
    HYPHENATION_BLOB.with(|h| h.set(Some(blob)));
    blob
}

static HYPHENATION_WANTED: std::sync::atomic::AtomicBool = std::sync::atomic::AtomicBool::new(false);

/// A projection without the bundled dictionaries met a language they answer.
pub fn want_bundled_hyphenation() {
    HYPHENATION_WANTED.store(true, std::sync::atomic::Ordering::Relaxed);
}

/// Whether one did since the last `clear_bundled_hyphenation_want`.
pub fn bundled_hyphenation_wanted() -> bool {
    HYPHENATION_WANTED.load(std::sync::atomic::Ordering::Relaxed)
}

pub fn clear_bundled_hyphenation_want() {
    HYPHENATION_WANTED.store(false, std::sync::atomic::Ordering::Relaxed);
}

/// The installed registry as `install_hyphenation` took it, for a task
/// carried to another thread.
pub fn installed_hyphenation() -> &'static [u8] {
    HYPHENATION.with(|h| h.get())
}

// ---------------------------------------------------------------- the Task port
//
// SPEC §6: STRUCTURED FORK/JOIN and not a dependency-graph scheduler. Submit work
// within a scope, join before the scope closes, and let the caller's own structure
// express dependencies -- layout's parallelism is tree-shaped, so a DAG scheduler
// would be machinery built and then only ever used as fork/join.
//
// AND IT IS THE HOST'S AND NOT KIN'S. The core never spawns and holds no closures, so
// there is nothing for kin to submit; what kin does is make the independent units
// NAMEABLE -- how many faces, how many pages, how many images. The host submits them.
//
// THREE RULES, AND THE THIRD IS THE ONE THAT NEEDS ENFORCING HERE:
//
//   1. A task is a pure function of immutable inputs to owned output.
//   2. No task reads another task's data. Results are returned, never shared.
//   3. Results are merged IN SUBMISSION ORDER, not completion order.
//
// Rules 1 and 2 are what a caller writes; rule 3 is what this signature makes
// unavoidable. `task_run` answers a `Vec` indexed by SUBMISSION, so a caller cannot
// see completion order even if it wanted to -- which is what makes the output
// independent of scheduling, and is the whole reason `--serial` and `--parallel` can
// be required to produce the same bytes.

// THE EXECUTOR (PP0, D1472; docs/research/parallel-pages.md §2). WHERE a unit
// runs is the embedder's, through the config: a fixed parallel-for that calls
// `job(i)` exactly once for every i in [0, n), on any threads, and returns when
// all have returned. None is the serial default, the byte reference.
// `par_for` wraps the job before handing it over, so an executor never sees
// settings, failures or results: on a thread other than the caller's the
// wrapper installs the caller's settings, limits and hyphenation for the unit
// and restores the thread's own after it (H5), it catches the unit's panic into
// the unit's own slot, and it counts the unit. After the executor returns, a
// unit that ran zero or two times, or had not finished, is a broken executor
// (`executor-contract`); otherwise the LOWEST-INDEX panic is resumed, the one
// the serial loop would have reached first. The thread count never reaches
// kin: the units are a function of the document, and every merge reads the
// slots in index order.

/// Where a render's independent units run (PP0, D1472): `run` calls `job(i)`
/// exactly once for every `i` in `0..n`, on any threads and in any order, and
/// returns when every call has returned. nome catches each unit's panic before
/// the executor sees it, so `job` never unwinds.
///
/// Adapting a pool is a few lines in the embedder's code, e.g. rayon:
/// `pool.install(|| (0..n).into_par_iter().for_each(|i| job(i)))`. nome
/// depends on no pool crate.
pub trait Executor: Send + Sync {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync));
}

/// The default: every unit in index order on the calling thread.
pub struct SerialExecutor;

impl Executor for SerialExecutor {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)) {
        for i in 0..n { job(i); }
    }
}

/// The stock executor: `threads` workers, the calling thread among them, pull
/// unit indices from one `AtomicUsize` inside `std::thread::scope`, so no
/// worker outlives the run. NO CRATE. Fewer than two threads is the serial
/// loop, and so is `wasm32-unknown-unknown`, whose `std::thread::spawn` panics
/// (H7): the serial module runs every unit on its one thread. A unit's
/// panic is caught, every other unit still runs, and the lowest-index panic is
/// resumed after the join.
pub struct ThreadsExecutor {
    pub threads: usize,
}

impl ThreadsExecutor {
    pub fn new(threads: usize) -> ThreadsExecutor { ThreadsExecutor { threads } }
}

/// Whether this target can start a thread at all.
pub const THREADS_AVAILABLE: bool = !cfg!(all(target_arch = "wasm32", target_os = "unknown"));

impl Executor for ThreadsExecutor {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)) {
        let workers = self.threads.min(n);
        if workers < 2 || !THREADS_AVAILABLE {
            let mut first = None;
            for i in 0..n {
                if let Err(e) = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| job(i))) {
                    if first.is_none() { first = Some(e); }
                }
            }
            if let Some(e) = first { std::panic::resume_unwind(e); }
            return;
        }
        let next = std::sync::atomic::AtomicUsize::new(0);
        let failures: Vec<std::sync::Mutex<Option<Box<dyn std::any::Any + Send>>>> =
            (0..n).map(|_| std::sync::Mutex::new(None)).collect();
        let pull = || loop {
            let i = next.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
            if i >= n { return; }
            if let Err(e) = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| job(i))) {
                *failures[i].lock().unwrap_or_else(|p| p.into_inner()) = Some(e);
            }
        };
        std::thread::scope(|scope| {
            for _ in 1..workers {
                // A thread the system refuses is one worker fewer; the caller's
                // own thread still drains the counter.
                let _ = std::thread::Builder::new().spawn_scoped(scope, &pull);
            }
            pull();
        });
        for slot in failures {
            if let Some(e) = slot.into_inner().unwrap_or_else(|p| p.into_inner()) {
                std::panic::resume_unwind(e);
            }
        }
    }
}

thread_local! {
    /// The running engine's executor, installed by its stages (`install_executor`).
    static EXECUTOR: std::cell::RefCell<Option<std::sync::Arc<dyn Executor>>> =
        const { std::cell::RefCell::new(None) };
}

/// Puts an engine's executor in force on this thread; `None` is serial.
/// Answers the one it replaced, for a scope to restore.
pub fn install_executor(e: Option<std::sync::Arc<dyn Executor>>) -> Option<std::sync::Arc<dyn Executor>> {
    EXECUTOR.with(|x| std::mem::replace(&mut *x.borrow_mut(), e))
}

/// Whether `NOME_TASKS=parallel` asks for the stock workers where no executor
/// is installed: `bb repeat`'s and `bb tasks`'s poke from outside. SERIAL IS THE
/// DEFAULT AND STAYS THE DEFAULT until a benchmark on a real document says
/// otherwise (SPEC §6). Never on `wasm32-unknown-unknown` (H7).
pub fn tasks_parallel() -> bool {
    THREADS_AVAILABLE && matches!(std::env::var("NOME_TASKS").as_deref(), Ok("parallel"))
}


/// The batch `NOME_CASCADE_BATCH` asks the cascade for (EW10, D1912): the
/// gates' poke from outside, as `NOME_TASKS` is. 0 (unset, or not a positive
/// number) is kin's default (`cw-batch-default`); the Go half has why.
pub fn cascade_batch() -> i32 {
    match std::env::var("NOME_CASCADE_BATCH").ok().and_then(|v| v.parse::<i64>().ok()) {
        Some(n) if n > 0 && n <= 1 << 30 => n as i32,
        _ => 0,
    }
}

// ------------------------------------- an engine's installs, per call (D1495)
//
// A CONFIG'S LIMITS, SETTINGS, DICTIONARIES AND EXECUTOR BELONG TO THE CALLS OF
// ITS ENGINE, not to the thread its constructor ran on: `Engine::new` installed
// them and nothing took them back, so a second engine on the thread (a default
// one after a tight `nodes` limit) answered under the first's. An entry point
// now holds an `EngineInstall` for its duration; the guard puts back whatever
// the thread had, by return or by unwind. Nested entry points of the one engine
// (a render calling parse, project, emit) find it installed and do nothing.

thread_local! {
    static ENGINE_ID: std::cell::Cell<u64> = const { std::cell::Cell::new(0) };
}

static ENGINE_IDS: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(1);

/// A fresh identity for an engine (never 0, which is "none installed").
pub(crate) fn next_engine_id() -> u64 { ENGINE_IDS.fetch_add(1, std::sync::atomic::Ordering::Relaxed) }

pub(crate) struct EngineInstall(Option<(u64, Seed, Option<std::sync::Arc<dyn Executor>>, Option<std::sync::Arc<RasterRun>>,
                                       Option<std::sync::Arc<RasterRun>>)>);

impl EngineInstall {
    /// Puts this engine's installs in force on the thread unless they are.
    pub(crate) fn enter(id: u64, settings: &[(i32, i32)], limits: &[(i32, i32)], hyphenation: &'static [u8],
                 executor: &Option<std::sync::Arc<dyn Executor>>, raster: &Option<RasterInstall>) -> EngineInstall {
        Self::enter_kept(id, settings, limits, hyphenation, executor, raster, None)
    }

    /// `enter`, with the render's run of the backend `kept` by the caller when
    /// it is given (VT-172: a scene's sequence keeps one session across its
    /// frames, VT-104's hook), which the guard installs and does not close.
    pub(crate) fn enter_kept(id: u64, settings: &[(i32, i32)], limits: &[(i32, i32)], hyphenation: &'static [u8],
                 executor: &Option<std::sync::Arc<dyn Executor>>, raster: &Option<RasterInstall>,
                 kept: Option<&std::sync::Arc<RasterRun>>) -> EngineInstall {
        if ENGINE_ID.with(|c| c.get()) == id { return EngineInstall(None); }
        let was_id = ENGINE_ID.with(|c| c.replace(id));
        let settings: std::collections::HashMap<i32, i32> = settings.iter().copied().collect();
        let limits: std::collections::HashMap<i32, i32> = limits.iter().copied().collect();
        let was = Seed {
            settings: INSTALLED.with(|m| std::mem::replace(&mut *m.borrow_mut(), settings)),
            limits: INSTALLED_LIMITS.with(|m| std::mem::replace(&mut *m.borrow_mut(), limits)),
            hyphenation: installed_hyphenation(),
            quiet: 0,
            raster: None,
        };
        install_hyphenation(hyphenation);
        let was_exec = install_executor(executor.clone());
        // VT-104: the render's own run of the backend -- the config's, or the
        // gates' poke -- whose session ends with it.
        let (run, closes) = match kept {
            Some(k) => (Some(k.clone()), None),
            None => {
                let run = raster_run(raster);
                (run.clone(), run)
            }
        };
        let was_raster = install_raster(run);
        EngineInstall(Some((was_id, was, was_exec, was_raster, closes)))
    }
}

impl Drop for EngineInstall {
    fn drop(&mut self) {
        if let Some((id, was, exec, raster, run)) = self.0.take() {
            if let Some(run) = run { run.close(); }
            let Seed { settings, limits, hyphenation, .. } = was;
            INSTALLED.with(|m| *m.borrow_mut() = settings);
            INSTALLED_LIMITS.with(|m| *m.borrow_mut() = limits);
            install_hyphenation(hyphenation);
            install_executor(exec);
            install_raster(raster);
            ENGINE_ID.with(|c| c.set(id));
        }
    }
}

// ----------------------------------------------- quiet panics (D1484)
//
// A REFUSAL IS THE CALLER'S TO REPORT. The SDK's entry points catch a stage's
// panic and answer an error (`crate::nome::Error`); without this, Rust's
// default hook would still print `thread 'main' panicked at ...` for every
// refused document. While a thread is inside an entry point (`Quiet`), nome's
// hook records where the panic was raised -- an internal error's backtrace --
// and prints nothing; outside one it hands the panic to the hook it replaced.
// A worker thread running a unit inherits its caller's quiet through `Seed`.
// Under `panic = "abort"` nothing unwinds, so nothing is installed and the
// process's own hook reports the abort.

thread_local! {
    static QUIET: std::cell::Cell<u32> = const { std::cell::Cell::new(0) };
    static QUIET_PLACE: std::cell::RefCell<Option<String>> = const { std::cell::RefCell::new(None) };
}

/// A thread inside an SDK entry point, for as long as it lives.
pub struct Quiet(());
impl Quiet {
    pub fn enter() -> Quiet {
        QUIET.with(|q| q.set(q.get() + 1));
        Quiet(())
    }
}
impl Drop for Quiet {
    fn drop(&mut self) { QUIET.with(|q| q.set(q.get().saturating_sub(1))); }
}

fn quiet_depth() -> u32 { QUIET.with(|q| q.get()) }
fn set_quiet_depth(d: u32) { QUIET.with(|q| q.set(d)); }

/// Where the last panic caught on this thread was raised, once.
pub fn quiet_take() -> Option<String> { QUIET_PLACE.with(|p| p.borrow_mut().take()) }

static QUIET_HOOK: std::sync::Once = std::sync::Once::new();

/// Installs nome's panic hook once, in front of whatever hook was there.
pub fn install_quiet_hook() {
    #[cfg(panic = "unwind")]
    QUIET_HOOK.call_once(|| {
        let prev = std::panic::take_hook();
        std::panic::set_hook(Box::new(move |info| {
            if quiet_depth() > 0 {
                let place = match info.location() {
                    Some(l) => format!("at {}:{}:{}", l.file(), l.line(), l.column()),
                    None => "at an unknown location".to_string(),
                };
                let trace = std::backtrace::Backtrace::capture();
                let text = if trace.status() == std::backtrace::BacktraceStatus::Captured {
                    format!("{}\n{}", place, trace)
                } else {
                    format!("{} (RUST_BACKTRACE=1 for a backtrace)", place)
                };
                QUIET_PLACE.with(|p| *p.borrow_mut() = Some(text));
            } else {
                prev(info);
            }
        }));
    });
    #[cfg(not(panic = "unwind"))]
    let _ = &QUIET_HOOK;
}

/// One thread's installs: what a unit on another thread runs under.
struct Seed {
    settings: std::collections::HashMap<i32, i32>,
    limits: std::collections::HashMap<i32, i32>,
    hyphenation: &'static [u8],
    quiet: u32,
    raster: Option<std::sync::Arc<RasterRun>>,
}

impl Seed {
    fn take() -> Seed {
        Seed {
            settings: INSTALLED.with(|m| m.borrow().clone()),
            limits: INSTALLED_LIMITS.with(|m| m.borrow().clone()),
            hyphenation: installed_hyphenation(),
            quiet: quiet_depth(),
            raster: RASTER.with(|x| x.borrow().clone()),
        }
    }
    /// Installs this seed on the current thread and answers what was there.
    fn swap_in(&self) -> Seed {
        let settings = INSTALLED.with(|m| std::mem::replace(&mut *m.borrow_mut(), self.settings.clone()));
        let limits = INSTALLED_LIMITS.with(|m| std::mem::replace(&mut *m.borrow_mut(), self.limits.clone()));
        let hyphenation = installed_hyphenation();
        install_hyphenation(self.hyphenation);
        let quiet = quiet_depth();
        set_quiet_depth(self.quiet);
        let raster = install_raster(self.raster.clone());
        Seed { settings, limits, hyphenation, quiet, raster }
    }
    fn restore(self) {
        let Seed { settings, limits, hyphenation, quiet, raster } = self;
        INSTALLED.with(|m| *m.borrow_mut() = settings);
        INSTALLED_LIMITS.with(|m| *m.borrow_mut() = limits);
        install_hyphenation(hyphenation);
        set_quiet_depth(quiet);
        install_raster(raster);
    }
}

/// Restores a thread's installs when a unit ends, by return or by panic.
struct Unseed(Option<Seed>, Option<std::sync::Arc<dyn Executor>>);
impl Drop for Unseed {
    fn drop(&mut self) {
        if let Some(s) = self.0.take() { s.restore(); }
        install_executor(self.1.take());
    }
}

/// Runs `job(i)` for every `i` in `0..n` through this thread's executor: the
/// installed one; else, under `NOME_TASKS=parallel`, the stock workers at the
/// machine's parallelism; else serially. A unit sees the caller's settings,
/// limits and hyphenation on whatever thread runs it, and runs any nested
/// `par_for` serially (no nested parallelism).
pub fn par_for(n: usize, job: &(dyn Fn(usize) + Sync)) {
    if n == 0 { return; }
    let installed = EXECUTOR.with(|x| x.borrow().clone());
    let executor: std::sync::Arc<dyn Executor> = match installed {
        // ONE UNIT IS NOT WORTH A THREAD, and saying so here rather than at
        // every call site is the point of having one runner.
        _ if n == 1 => std::sync::Arc::new(SerialExecutor),
        Some(e) => e,
        None if tasks_parallel() => std::sync::Arc::new(ThreadsExecutor::new(
            std::thread::available_parallelism().map(|p| p.get()).unwrap_or(1))),
        None => std::sync::Arc::new(SerialExecutor),
    };
    let seed = Seed::take();
    let caller = std::thread::current().id();
    let failures: Vec<std::sync::Mutex<Option<Box<dyn std::any::Any + Send>>>> =
        (0..n).map(|_| std::sync::Mutex::new(None)).collect();
    let ran: Vec<std::sync::atomic::AtomicU32> = (0..n).map(|_| std::sync::atomic::AtomicU32::new(0)).collect();
    // The caller's own units run its nested loops serially as well.
    let _serial_inside = Unseed(None, install_executor(None));
    let wrapped = |i: usize| {
        if i >= n { panic!("executor-contract: the executor asked for unit {} of {}", i, n); }
        let got = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
            if std::thread::current().id() == caller {
                job(i);
            } else {
                let _restore = Unseed(Some(seed.swap_in()), install_executor(None));
                job(i);
            }
        }));
        if let Err(e) = got {
            *failures[i].lock().unwrap_or_else(|p| p.into_inner()) = Some(e);
        }
        ran[i].fetch_add(1, std::sync::atomic::Ordering::SeqCst);
    };
    executor.run(n, &wrapped);
    for (i, count) in ran.iter().enumerate() {
        let got = count.load(std::sync::atomic::Ordering::SeqCst);
        if got != 1 {
            panic!("executor-contract: unit {} of {} had run {} times when the executor returned; an executor runs every unit exactly once and returns after all have finished", i, n, got);
        }
    }
    for slot in failures {
        if let Some(e) = slot.into_inner().unwrap_or_else(|p| p.into_inner()) {
            std::panic::resume_unwind(e);
        }
    }
}

/// `nome.deflate`'s `dz-zlib` (PP1, D1479), registered by the engine layer:
/// the port reaches no generated module. Unset, `zlib_each` answers 0 and
/// kin deflates the window itself.
pub type ZlibFn = fn(&mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells) -> i32;
static ZLIB: std::sync::OnceLock<ZlibFn> = std::sync::OnceLock::new();

pub fn set_zlib(f: ZlibFn) {
    let _ = ZLIB.set(f);
}

thread_local! {
    /// One worker's deflate arenas, reused unit after unit (D1465 H8/H9):
    /// `dz-zlib` resets every one it writes.
    static ZLIB_SCRATCH: std::cell::RefCell<Vec<Cells>> =
        std::cell::RefCell::new((0..8).map(|_| Cells::new()).collect());
}

// @kin:link:form:zlib-each: {:template "crate::port::zlib_each({0}, {1}, {2}, {3})" :arity 4}
//
// PP1's job form (D1479): the (start, length) spans of `raw`, each deflated by
// `dz-zlib` as an independent unit through the running executor (`par_for`),
// appended to `streams` IN SPAN ORDER with each stream's length pushed to
// `lens`. Answers 1, or 0 when no deflater is registered.
pub fn zlib_each(raw: &Cells, spans: &Cells, streams: &mut Cells, lens: &mut Cells) -> i32 {
    let Some(zlib) = ZLIB.get().copied() else { return 0 };
    let n = spans.v.len() / 2;
    let outs: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let (at, len) = (spans.v[2 * i] as usize, spans.v[2 * i + 1] as usize);
        let out = ZLIB_SCRATCH.with(|s| {
            let mut s = s.borrow_mut();
            let [src, out, tmp, st, head, prev, best, toks] = &mut s[..] else { unreachable!() };
            src.v.clear();
            src.v.extend_from_slice(&raw.v[at..at + len]);
            zlib(src, out, tmp, st, head, prev, best, toks);
            out.v.clone()
        });
        *outs[i].lock().unwrap_or_else(|p| p.into_inner()) = out;
    });
    for o in outs {
        let o = o.into_inner().unwrap_or_else(|p| p.into_inner());
        lens.v.push(o.len() as i32);
        buf_reserve(&mut streams.v, o.len());
        streams.v.extend_from_slice(&o);
    }
    1
}

/// `nome.emitloop`'s `ep-tagged-page-tape` (PP2, D1480), registered by the
/// engine layer. Unset, `tape_each` answers 0 and kin builds the tapes.
pub type TapeFn = fn(&mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, i32, i32, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells) -> i32;
static TAPE: std::sync::OnceLock<TapeFn> = std::sync::OnceLock::new();

pub fn set_tape(f: TapeFn) {
    let _ = TAPE.set(f);
}

thread_local! {
    /// One worker's tape arenas (path, quad, tape), reused unit after unit.
    static TAPE_SCRATCH: std::cell::RefCell<Vec<Cells>> =
        std::cell::RefCell::new((0..3).map(|_| Cells::new()).collect());
}

/// A READ-ONLY VIEW of an arena for one unit, as an owned `Cells` the
/// generated job can take by `&mut` -- generated Rust passes every `Cells`
/// as `&mut`, a job's read-only inputs included, so each unit gets its own
/// header over the SHARED buffer and nothing frees or grows it. Sound only
/// because kin never writes a parameter not marked `^:mut` (the job's inputs
/// are not), which Go's race detector checks on the same jobs
/// (`TestPageTapeJobsGiveKinsBytes`). K-PAR (parallel-pages.md §7) would let
/// the generated job take `&Cells` and retire this.
fn shared_view(c: &Cells) -> std::mem::ManuallyDrop<Cells> {
    std::mem::ManuallyDrop::new(Cells { v: unsafe { c.v.alias() } })
}

thread_local! {
    /// `tape_inputs`' hand-over to the next `tape_each` on this thread.
    static TAPE_INPUTS: std::cell::RefCell<Vec<*const Cells>> = const { std::cell::RefCell::new(Vec::new()) };
}

// @kin:link:form:tape-inputs: {:template "crate::port::tape_inputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
//
// Hands `tape_each` its first ten read-only inputs (a form takes at most ten
// arguments), for the call that follows on this thread, inside the same kin
// function, while every one of them is still borrowed there.
#[allow(clippy::too_many_arguments)]
pub fn tape_inputs(steps: &Cells, placed: &Cells, windows: &Cells, frags: &Cells, colours: &Cells, borders: &Cells,
                   radii: &Cells, texts: &Cells, runs: &Cells, images: &Cells) -> i32 {
    TAPE_INPUTS.with(|t| *t.borrow_mut() = vec![steps as *const Cells, placed, windows, frags, colours, borders, radii, texts, runs, images]);
    0
}

// @kin:link:form:tape-each: {:template "crate::port::tape_each({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8})" :arity 9}
//
// PP2's job form (D1480): pages `first` to `end`, each one's display list built
// by `ep-tagged-page-tape` as an independent unit through the running executor
// (`par_for`), appended to `tapes` IN PAGE ORDER with each tape's (start,
// length) pushed to `spans`. The first ten inputs came from `tape_inputs`.
// Answers 1, or 0 when no tape builder is registered or nothing was handed over.
#[allow(clippy::too_many_arguments)]
pub fn tape_each(lattice: &Cells, first: i32, end: i32, mode: i32, index: &Cells, geo: &Cells, tags: &Cells,
                 tapes: &mut Cells, spans: &mut Cells) -> i32 {
    let inputs = TAPE_INPUTS.with(|t| std::mem::take(&mut *t.borrow_mut()));
    let Some(tape) = TAPE.get().copied() else { return 0 };
    if inputs.len() != 10 { return 0; }
    // SAFETY: `tape_inputs` took these from the same kin function's live
    // borrows, immediately before this call; nothing writes them.
    let inp: Vec<&Cells> = inputs.iter().map(|p| unsafe { &**p }).collect();
    let n = (end - first).max(0) as usize;
    let outs: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let mut v: Vec<std::mem::ManuallyDrop<Cells>> = inp.iter().map(|c| shared_view(c)).collect();
        let (mut la, mut ix, mut ge, mut ta) = (shared_view(lattice), shared_view(index), shared_view(geo), shared_view(tags));
        let out = TAPE_SCRATCH.with(|s| {
            let mut s = s.borrow_mut();
            let [path, quad, one] = &mut s[..] else { unreachable!() };
            one.v.clear();
            let [st, pl, wi, fr, co, bo, ra, te, ru, im] = &mut v[..] else { unreachable!() };
            tape(st, pl, wi, fr, co, bo, ra, te, ru, im, &mut la,
                 first + i as i32, mode, path, quad, one, &mut ix, &mut ge, &mut ta);
            one.v.clone()
        });
        *outs[i].lock().unwrap_or_else(|p| p.into_inner()) = out;
    });
    for o in outs {
        let o = o.into_inner().unwrap_or_else(|p| p.into_inner());
        spans.v.push(tapes.v.len() as i32);
        spans.v.push(o.len() as i32);
        buf_reserve(&mut tapes.v, o.len());
        tapes.v.extend_from_slice(&o);
    }
    1
}

/// `nome.emitloop`'s `ep-font-job` (PP3, D1481), registered by the engine
/// layer. Unset, `font_each` answers 0 and kin prepares the faces.
pub type FontJobFn = fn(&[&[u8]], &mut Cells, &mut Cells, &mut Cells, i32, i32, &mut Cells,
                        &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells) -> i32;
static FONT_JOB: std::sync::OnceLock<FontJobFn> = std::sync::OnceLock::new();

pub fn set_font_job(f: FontJobFn) {
    let _ = FONT_JOB.set(f);
}

// @kin:link:form:font-each: {:template "crate::port::font_each({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
//
// PP3's job form (D1481): every face's `ep-font-job` record (its checks,
// subset and compressed streams) made as an independent unit through the
// running executor (`par_for`), appended to `recs` IN FACE ORDER with each
// record's (start, length) pushed to `rspans`. The inputs are shared and only
// read (`shared_view`, D1480); a unit's record is its own. Answers 1, or 0
// when no font job is registered.
#[allow(clippy::too_many_arguments)]
pub fn font_each(faces: &[&[u8]], keeps: &Cells, kspan: &Cells, uni: &Cells, flate: i32,
                 recs: &mut Cells, rspans: &mut Cells) -> i32 {
    let Some(job) = FONT_JOB.get().copied() else { return 0 };
    let n = faces.len();
    let outs: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let (mut ke, mut ks, mut un) = (shared_view(keeps), shared_view(kspan), shared_view(uni));
        let mut rec = Cells::new();
        ZLIB_SCRATCH.with(|s| {
            let mut s = s.borrow_mut();
            let [_, out, tmp, st, head, prev, best, toks] = &mut s[..] else { unreachable!() };
            job(faces, &mut ke, &mut ks, &mut un, flate, i as i32, &mut rec,
                out, tmp, st, head, prev, best, toks);
        });
        *outs[i].lock().unwrap_or_else(|p| p.into_inner()) = std::mem::take(&mut rec.v);
    });
    // D1758: `recs` held at every unit's rows summed, at once, not grown a
    // unit at a time past them.
    let outs: Vec<Buf> = outs.into_iter().map(|o| o.into_inner().unwrap_or_else(|p| p.into_inner())).collect();
    buf_reserve(&mut recs.v, outs.iter().map(|o| o.len()).sum());
    for o in outs {
        rspans.v.push(recs.v.len() as i32);
        rspans.v.push(o.len() as i32);
        recs.v.extend_from_slice(&o);
    }
    1
}

/// `nome.emitfile`'s `ef-raster-job` (D1714), registered by the engine layer.
/// Unset, `raster_each` answers 0 and kin rasterises the pages.
pub type RasterJobFn = fn(&mut Cells, &mut Cells, &[&[u8]], &mut Cells, &mut Cells, i32, i32, i32, &mut Cells) -> i32;
static RASTER_JOB: std::sync::OnceLock<RasterJobFn> = std::sync::OnceLock::new();

pub fn set_raster_job(f: RasterJobFn) {
    let _ = RASTER_JOB.set(f);
}

// @kin:link:form:raster-each: {:template "crate::port::raster_each({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
//
// D1714's job form: pages 0 to n of a window, each one's `ef-raster-job` (its
// rasterisation under a budget of its own and its PNG datastream) made as an
// independent unit through the running executor (`par_for`), appended to
// `outs` IN PAGE ORDER with each stream's (start, length) pushed to `ospans`.
// The inputs are shared and only read (`shared_view`, D1480). Answers 1, or 0
// when no raster job is registered.
#[allow(clippy::too_many_arguments)]
pub fn raster_each(tapes: &Cells, spans: &Cells, faces: &[&[u8]], data: &Cells, rows: &Cells, bgbase: i32,
                   dpi: i32, n: i32, outs: &mut Cells, ospans: &mut Cells) -> i32 {
    let Some(job) = RASTER_JOB.get().copied() else { return 0 };
    let n = n.max(0) as usize;
    let res: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let (mut ta, mut sp, mut da, mut ro) = (shared_view(tapes), shared_view(spans), shared_view(data), shared_view(rows));
        let mut out = Cells::new();
        job(&mut ta, &mut sp, faces, &mut da, &mut ro, bgbase, dpi, i as i32, &mut out);
        *res[i].lock().unwrap_or_else(|p| p.into_inner()) = std::mem::take(&mut out.v);
    });
    for o in res {
        let o = o.into_inner().unwrap_or_else(|p| p.into_inner());
        ospans.v.push(outs.v.len() as i32);
        ospans.v.push(o.len() as i32);
        buf_reserve(&mut outs.v, o.len());
        outs.v.extend_from_slice(&o);
    }
    1
}

// ------------------------------------------------- the raster port (seam v3)
//
// B27 RQ8, VT-100..VT-106: an embedder-supplied raster backend draws the
// raster units (PNG pages; PDF/SVG raster islands; filter primitives) that
// `nome.rasterroute` routes to it -- by the `quality` setting's tier, the
// capabilities and frame formats it declares -- from the unit lowered to
// raster tape v3 (`nome.rastertape`, docs/raster-backend.md). The resources a
// unit names are defined on the backend's session once, by content id. Thin
// plumbing: words out as little-endian bytes, samples back in, a failure
// raised by name.

/// The pixel format a unit is drawn and answered in (VT-102,
/// `nome.frameformat`): sample `u8` | `u16` | `f16`; alpha `premultiplied` |
/// `straight`; primaries `srgb` | `display-p3` | `rec2020`; transfer `srgb` |
/// `bt709` | `pq` | `hlg` | `linear`; reference white in nits; compositing
/// `srgb` | `linear`.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct RasterFrameFormat {
    pub sample: String,
    pub alpha: String,
    pub primaries: String,
    pub transfer: String,
    pub reference_white: u32,
    pub compositing: String,
}

/// A device-pixel rectangle: x0, y0 inside; x1, y1 past.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct RasterRect { pub x0: i32, pub y0: i32, pub x1: i32, pub y1: i32 }

/// A frame's changed-region hint (VT-105): `previous` was the last frame
/// drawn on this unit's surface, and every pixel outside `regions` is the
/// same in this one.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct RasterDamage { pub previous: u64, pub regions: Vec<RasterRect> }

/// One unit to draw. `kind` is `png-page`, `filter-island`,
/// `backdrop-island`, `svg-filter-island`, `conic-island` or
/// `filter-primitive`; `index` the page (or -1); `surface` and `frame`
/// identify a frame of a sequence (0 outside one); `tape` the raster tape v3
/// stream.
#[derive(Clone, Debug)]
pub struct RasterUnit {
    pub kind: String,
    pub index: i32,
    pub width: u32,
    pub height: u32,
    pub dpi: u32,
    pub format: RasterFrameFormat,
    pub surface: u64,
    pub frame: u64,
    pub damage: Option<RasterDamage>,
    pub tape: Vec<u8>,
}

/// A resource a unit names by id (VT-103): `font` (data the font file),
/// `image` (straight RGBA8, width x height, red first; flags 1 smooth),
/// `picture` or `gradient` (data its raster tape words, little-endian), or
/// `empty` (an image of nothing, width x height).
#[derive(Clone, Debug)]
pub struct RasterResource {
    pub id: u64,
    pub kind: String,
    pub width: u32,
    pub height: u32,
    pub flags: u32,
    pub data: Vec<u8>,
}

/// Whether a session's calls may overlap.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum RasterConcurrency {
    /// `render` and `notice` may run on several threads at once; `open`,
    /// `define` and `close` never overlap each other.
    Concurrent,
    /// One session call at a time, in the order made. A backend bound to one
    /// thread (a GPU context) owns that thread and forwards to it.
    Serial,
}

/// A raster backend: makes the sessions that draw raster units.
pub trait RasterBackend: Send + Sync {
    /// The backend's own name, for diagnostics.
    fn name(&self) -> &str;
    /// The raster tape words (drawing and frame format) it supports; a word
    /// nome does not know is ignored.
    fn capabilities(&self) -> Vec<String>;
    /// Whether its sessions' calls may overlap.
    fn concurrency(&self) -> RasterConcurrency { RasterConcurrency::Concurrent }
    /// Starts a session: one render, or one scene.
    fn open(&self) -> std::result::Result<Box<dyn RasterSession>, String>;
}

/// A backend's state for one render or scene.
pub trait RasterSession: Send + Sync {
    /// Gives the session a resource; each id is defined once.
    fn define(&self, resource: &RasterResource) -> std::result::Result<(), String>;
    /// Draws the unit into `dst`, width x height x 4 samples in its format.
    /// With a damage hint `dst` holds the previous frame's pixels and only
    /// the regions need drawing; otherwise it is zeroed.
    fn render(&self, unit: &RasterUnit, dst: &mut [u8]) -> std::result::Result<(), String>;
    /// One sentence a unit: which rasteriser drew it and why. Ignored by default.
    fn notice(&self, _note: &str) {}
    /// Releases the session; nothing is called on it after.
    fn close(&self) {}
}

/// A backend with its capability bits (kin's `rt-cap-of` of each word).
#[derive(Clone)]
pub struct RasterInstall {
    pub backend: std::sync::Arc<dyn RasterBackend>,
    pub caps: i64,
}

#[derive(Default)]
struct RasterRunState {
    session: Option<std::sync::Arc<dyn RasterSession>>,
    opened: bool,
    failed: Option<String>,
    defined: std::collections::HashSet<u64>,
}

/// A render's run of the backend: the config's, or the gates' poke (VT-104).
pub(crate) fn raster_run(raster: &Option<RasterInstall>) -> Option<std::sync::Arc<RasterRun>> {
    raster.clone().or_else(env_raster_install).map(|i| std::sync::Arc::new(RasterRun::new(i)))
}

/// A render's use of a backend (VT-104): the session, opened at its first
/// unit and closed when the render ends, and the ids it holds.
pub struct RasterRun {
    install: RasterInstall,
    state: std::sync::Mutex<RasterRunState>,
    serial: std::sync::Mutex<()>,
}

impl RasterRun {
    pub fn new(install: RasterInstall) -> RasterRun {
        RasterRun { install, state: std::sync::Mutex::new(RasterRunState::default()), serial: std::sync::Mutex::new(()) }
    }
    fn state(&self) -> std::sync::MutexGuard<'_, RasterRunState> { self.state.lock().unwrap_or_else(|p| p.into_inner()) }
    fn one(&self) -> Option<std::sync::MutexGuard<'_, ()>> {
        if self.install.backend.concurrency() == RasterConcurrency::Serial {
            Some(self.serial.lock().unwrap_or_else(|p| p.into_inner()))
        } else { None }
    }
    fn open(&self, w: i32, h: i32) -> std::sync::Arc<dyn RasterSession> {
        let _one = self.one();
        let mut st = self.state();
        if !st.opened {
            st.opened = true;
            match guarded(|| self.install.backend.open()) {
                Ok(s) => st.session = Some(std::sync::Arc::from(s)),
                Err(e) => st.failed = Some(e),
            }
        }
        if let Some(e) = st.failed.clone() { drop(st); raster_backend_failed(self.install.backend.name(), w, h, &e) }
        st.session.clone().expect("an opened raster session")
    }
    fn define(&self, r: RasterResource) {
        let s = self.open(r.width as i32, r.height as i32);
        let _one = self.one();
        let mut st = self.state();
        if st.defined.contains(&r.id) { return; }
        match guarded(|| s.define(&r)) {
            Ok(()) => { st.defined.insert(r.id); }
            Err(e) => {
                drop(st);
                raster_backend_failed(self.install.backend.name(), r.width as i32, r.height as i32,
                                      &format!("defining a {}: {}", r.kind, e))
            }
        }
    }
    /// Ends the session, when one was opened.
    pub fn close(&self) {
        let _one = self.one();
        let mut st = self.state();
        if let Some(s) = st.session.take() { let _ = guarded(|| { s.close(); Ok(()) }); }
    }
}

fn guarded<T>(f: impl FnOnce() -> std::result::Result<T, String>) -> std::result::Result<T, String> {
    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(f)) {
        Ok(r) => r,
        Err(p) => {
            let why = p.downcast_ref::<String>().cloned()
                .or_else(|| p.downcast_ref::<&str>().map(|s| s.to_string()))
                .unwrap_or_else(|| "a panic".to_string());
            Err(format!("it panicked: {}", why))
        }
    }
}

thread_local! {
    /// The running render's raster run (VT-104), installed by its stages.
    static RASTER: std::cell::RefCell<Option<std::sync::Arc<RasterRun>>> = const { std::cell::RefCell::new(None) };
}

/// Puts a render's raster run in force on this thread; `None` is the
/// built-in. Answers the one it replaced.
pub fn install_raster(r: Option<std::sync::Arc<RasterRun>>) -> Option<std::sync::Arc<RasterRun>> {
    RASTER.with(|x| std::mem::replace(&mut *x.borrow_mut(), r))
}

/// The backend `NOME_RASTER_BACKEND` names when no config installed one --
/// the gates' poke from outside, as NOME_SETTING_* is; set by the engine
/// layer, which owns the built-in's kin (`builtin-tape`).
pub type EnvRasterFn = fn(&str) -> Option<RasterInstall>;
static ENV_RASTER_FN: std::sync::OnceLock<EnvRasterFn> = std::sync::OnceLock::new();
static ENV_RASTER: std::sync::OnceLock<Option<RasterInstall>> = std::sync::OnceLock::new();

pub fn set_env_raster(f: EnvRasterFn) {
    let _ = ENV_RASTER_FN.set(f);
}

/// The engine layer's `rr-unit-word` (field -1) and `ff-word` (0..5).
pub type RasterWordFn = fn(i32, i32) -> String;
static RASTER_WORD: std::sync::OnceLock<RasterWordFn> = std::sync::OnceLock::new();

pub fn set_raster_word(f: RasterWordFn) {
    let _ = RASTER_WORD.set(f);
}

fn raster_word(field: i32, code: i32) -> String {
    RASTER_WORD.get().map(|f| f(field, code)).unwrap_or_default()
}

/// The install a render without a configured backend uses: the gates' poke.
pub fn env_raster_install() -> Option<RasterInstall> {
    ENV_RASTER.get_or_init(|| {
        #[cfg(target_arch = "wasm32")]
        { None }
        #[cfg(not(target_arch = "wasm32"))]
        {
            let name = std::env::var("NOME_RASTER_BACKEND").unwrap_or_default();
            if name.is_empty() { return None; }
            ENV_RASTER_FN.get().and_then(|f| f(&name))
        }
    }).clone()
}

fn current_raster() -> Option<std::sync::Arc<RasterRun>> {
    RASTER.with(|x| x.borrow().clone())
}

// @kin:link:form:raster-backend-caps: {:template "crate::port::raster_backend_caps()" :arity 0}
/// The installed backend's capability bits, or -1 when none is installed.
pub fn raster_backend_caps() -> i64 {
    match current_raster() { Some(r) => r.install.caps, None => -1 }
}

/// Raises `raster-backend-failed`; the SDK boundary answers it as an error.
pub fn raster_backend_failed(name: &str, w: i32, h: i32, why: &str) -> ! {
    panic!("raster-backend-failed: the raster backend {:?} failed on a {}x{} unit: {}", name, w, h, why)
}

fn raster_id(hi: i32, lo: i32) -> u64 { ((hi as u32 as u64) << 32) | (lo as u32 as u64) }

// @kin:link:form:raster-backend-has: {:template "crate::port::raster_backend_has({0}, {1})" :arity 2}
/// 1 when the session holds resource (hi, lo).
pub fn raster_backend_has(hi: i32, lo: i32) -> i32 {
    match current_raster() { Some(r) if r.state().defined.contains(&raster_id(hi, lo)) => 1, _ => 0 }
}

const RASTER_KINDS: [&str; 5] = ["empty", "font", "image", "picture", "gradient"];

// @kin:link:form:raster-backend-define: {:template "crate::port::raster_backend_define({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
/// Defines an image, picture, gradient or empty resource: an image's words
/// are straight RGBA, red in the low byte; any other's cross as they are.
pub fn raster_backend_define(kind: i32, hi: i32, lo: i32, w: i32, h: i32, flags: i32, words: &Cells) -> i32 {
    let Some(r) = current_raster() else { raster_backend_failed("", w, h, "no raster backend is installed") };
    if kind < 0 || kind as usize >= RASTER_KINDS.len() { raster_backend_failed(r.install.backend.name(), w, h, "an unknown resource kind") }
    let mut data = Vec::with_capacity(words.v.len() * 4);
    for &v in words.v.iter() { data.extend_from_slice(&(v as u32).to_le_bytes()); }
    r.define(RasterResource { id: raster_id(hi, lo), kind: RASTER_KINDS[kind as usize].to_string(),
                              width: w.max(0) as u32, height: h.max(0) as u32, flags: flags.max(0) as u32, data });
    0
}

// @kin:link:form:raster-backend-define-font: {:template "crate::port::raster_backend_define_font({0}, {1}, {2})" :arity 3}
/// Defines a font resource: the face's file bytes.
pub fn raster_backend_define_font(hi: i32, lo: i32, face: &[u8]) -> i32 {
    let Some(r) = current_raster() else { raster_backend_failed("", 0, 0, "no raster backend is installed") };
    r.define(RasterResource { id: raster_id(hi, lo), kind: "font".to_string(), width: 0, height: 0, flags: 0, data: face.to_vec() });
    0
}

/// `nome.rasterroute`'s unit header (words 0..17, the regions) and stream;
/// with the bytes a sample takes.
fn raster_unit_of(c: &[i32]) -> Option<(RasterUnit, usize)> {
    if c.len() < 18 { return None; }
    let mut unit = RasterUnit {
        kind: raster_word(-1, c[0]), index: c[1], width: c[2].max(0) as u32, height: c[3].max(0) as u32,
        dpi: c[4].max(0) as u32,
        format: RasterFrameFormat { sample: raster_word(0, c[5]), alpha: raster_word(1, c[6]), primaries: raster_word(2, c[7]),
                              transfer: raster_word(3, c[8]), reference_white: c[9].max(0) as u32,
                              compositing: raster_word(5, c[10]) },
        surface: raster_id(c[11], c[12]), frame: raster_id(c[13], c[14]), damage: None, tape: Vec::new(),
    };
    let mut at = 18;
    if c[17] >= 0 {
        let n = c[17] as usize;
        if 18 + 4 * n > c.len() { return None; }
        let regions = (0..n).map(|i| { let r = &c[18 + 4 * i..]; RasterRect { x0: r[0], y0: r[1], x1: r[2], y1: r[3] } }).collect();
        unit.damage = Some(RasterDamage { previous: raster_id(c[15], c[16]), regions });
        at = 18 + 4 * n;
    }
    let mut tape = Vec::with_capacity((c.len() - at) * 4);
    for &v in &c[at..] { tape.extend_from_slice(&(v as u32).to_le_bytes()); }
    unit.tape = tape;
    Some((unit, if c[5] == 0 { 1 } else { 2 }))
}

// @kin:link:form:raster-backend-draw: {:template "crate::port::raster_backend_draw({0}, {1})" :arity 2}
/// Hands the session a unit (`nome.rasterroute`'s words) and leaves its w x h
/// x 4 samples in `out`, one cell each (a u16 or f16 sample its 16 bits);
/// `out` arrives holding the previous frame's samples when the unit carries
/// regions. Answers 0; any failure is `raster-backend-failed`.
pub fn raster_backend_draw(unit: &Cells, out: &mut Cells) -> i32 {
    let parsed = raster_unit_of(&unit.v);
    let (w, h) = parsed.as_ref().map(|(u, _)| (u.width as i32, u.height as i32)).unwrap_or((0, 0));
    let Some(r) = current_raster() else { raster_backend_failed("", w, h, "no raster backend is installed") };
    let Some((u, sample)) = parsed else { raster_backend_failed(r.install.backend.name(), w, h, "the unit is malformed") };
    let s = r.open(w, h);
    let n = (u.width as usize) * (u.height as usize) * 4;
    let mut dst = vec![0u8; n * sample];
    if u.damage.is_some() && out.v.len() == n {
        for (i, &v) in out.v.iter().enumerate() {
            if sample == 1 { dst[i] = v as u8 } else { dst[2 * i] = v as u8; dst[2 * i + 1] = (v >> 8) as u8; }
        }
    }
    let got = { let _one = r.one(); guarded(|| s.render(&u, &mut dst)) };
    if let Err(e) = got { raster_backend_failed(r.install.backend.name(), w, h, &e) }
    out.v.clear();
    buf_reserve(&mut out.v, n);
    // VT-172: premultiplied 8-bit samples as `su-set` would make them (each
    // at most 255, each colour at most its alpha), which `rr-answer` takes as
    // the surface's samples.
    let mut px: Vec<i32> = Vec::with_capacity(n);
    if sample == 1 {
        for p in dst.chunks_exact(4) {
            let a = p[3] as i32;
            px.extend_from_slice(&[(p[0] as i32).min(a), (p[1] as i32).min(a), (p[2] as i32).min(a), a]);
        }
    } else {
        let s = |p: &[u8]| ((p[0] as i32) | ((p[1] as i32) << 8)).min(255);
        for p in dst.chunks_exact(8) {
            let a = s(&p[6..8]);
            px.extend_from_slice(&[s(&p[0..2]).min(a), s(&p[2..4]).min(a), s(&p[4..6]).min(a), a]);
        }
    }
    out.v.extend_from_slice(&px);
    0
}

// @kin:link:form:raster-backend-note: {:template "crate::port::raster_backend_note({0})" :arity 1}
/// Gives the session a unit's sentence.
pub fn raster_backend_note(line: &[u8]) -> i32 {
    if let Some(r) = current_raster() {
        let s = r.open(0, 0);
        let _one = r.one();
        let text = String::from_utf8_lossy(line);
        let _ = guarded(|| { s.notice(&text); Ok(()) });
    }
    0
}

/// `nome.textpass`'s `tp-lift-job` (PP4, D1496), registered by the engine
/// layer. Unset, `text_each` answers 0 and the walk breaks every paragraph.
pub type TextJobFn = fn(&mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &[u8], &mut Cells, &mut Cells,
                        &mut Cells, &[&[u8]], &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells,
                        &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells,
                        &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells,
                        &mut Cells, i32, i32, i32, &mut Cells, &mut Cells, &mut Cells, &mut Cells) -> i32;
static TEXT_JOB: std::sync::OnceLock<TextJobFn> = std::sync::OnceLock::new();

pub fn set_text_job(f: TextJobFn) {
    let _ = TEXT_JOB.set(f);
}

/// Every `text_each` call's number, so a worker's caches are its own for one
/// call: a thread that finds another call's number in its scratch empties it.
static TEXT_CALL: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(1);

thread_local! {
    /// `text_inputs`' hand-over to the next `text_each` on this thread.
    static TEXT_INPUTS: std::cell::RefCell<Vec<*mut Cells>> = const { std::cell::RefCell::new(Vec::new()) };
    /// One worker's caches (memo copy, positioning digests, word shapes) for
    /// the call whose number is the first field.
    static TEXT_SCRATCH: std::cell::RefCell<(u64, Vec<Cells>)> =
        std::cell::RefCell::new((0, (0..3).map(|_| Cells::new()).collect()));
}

// @kin:link:form:text-inputs: {:template "crate::port::text_inputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
//
// Hands `text_each` ten more of its thirty arenas, in order (a form takes at
// most ten arguments), for the call that follows on this thread, inside the
// same kin function, while every one of them is still borrowed there.
#[allow(clippy::too_many_arguments)]
pub fn text_inputs(a0: &mut Cells, a1: &mut Cells, a2: &mut Cells, a3: &mut Cells, a4: &mut Cells, a5: &mut Cells,
                   a6: &mut Cells, a7: &mut Cells, a8: &mut Cells, a9: &mut Cells) -> i32 {
    TEXT_INPUTS.with(|t| {
        let mut t = t.borrow_mut();
        if t.len() >= 30 { t.clear(); }
        t.extend_from_slice(&[a0 as *mut Cells, a1, a2, a3, a4, a5, a6, a7, a8, a9]);
    });
    0
}

/// Whether this thread's execution has a parallel executor: the installed
/// one, or `NOME_TASKS=parallel`'s. A job form whose merge costs something at
/// one thread (PP4) runs its jobs only then.
pub fn parallel_configured() -> bool {
    EXECUTOR.with(|x| x.borrow().is_some()) || tasks_parallel()
}

/// A VIEW of an arena a unit both reads and WRITES (PP4): `shared_view`'s
/// header over the shared buffer, which nothing frees or grows. Sound only
/// because each unit writes cells no other unit reads or writes -- its own
/// paragraphs' rows, which every pass sizes before the walk -- and never grows
/// a shared arena; Go's race detector checks both on the same jobs
/// (`TestTextJobsGiveKinsBytes`). K-PAR (§7) would retire it.
fn shared_view_mut(c: *mut Cells) -> std::mem::ManuallyDrop<Cells> {
    // SAFETY: `c` came from a live `&mut Cells` in the kin function that
    // called `text_inputs` and then `text_each`, which is still running.
    let c = unsafe { &*c };
    std::mem::ManuallyDrop::new(Cells { v: unsafe { c.v.alias() } })
}

// @kin:link:form:text-each: {:template "crate::port::text_each({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7})" :arity 8}
//
// PP4's job form (D1496): `units` runs of the text pass's lifted paragraphs,
// each broken by `tp-lift-job` as an independent unit through the running
// executor (`par_for`), the records appended to `outs` IN UNIT ORDER with each
// unit's (start, length) pushed to `ospans`. The first thirty arenas came from
// three `text_inputs`. Answers 1, or 0 when no job is registered, nothing was
// handed over or the executor is serial: the walk then breaks every
// paragraph itself, which is the byte reference.
#[allow(clippy::too_many_arguments)]
pub fn text_each(lifted: &Cells, t: &[u8], faces: &[&[u8]], root: i32, rmode: i32, units: i32,
                 outs: &mut Cells, ospans: &mut Cells) -> i32 {
    // A negative `units` only asks whether jobs would run, keeping the inputs.
    if units < 0 { return (TEXT_JOB.get().is_some() && parallel_configured()) as i32; }
    let inputs = TEXT_INPUTS.with(|t| std::mem::take(&mut *t.borrow_mut()));
    let Some(job) = TEXT_JOB.get().copied() else { return 0 };
    if inputs.len() != 30 || !parallel_configured() { return 0; }
    let call = TEXT_CALL.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
    struct Ptrs(Vec<*mut Cells>);
    // SAFETY: the pointers are only turned into per-unit views (above).
    unsafe impl Sync for Ptrs {}
    impl Ptrs { fn all(&self) -> &[*mut Cells] { &self.0 } }
    let ptrs = Ptrs(inputs);
    let n = units.max(0) as usize;
    let res: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let mut v: Vec<std::mem::ManuallyDrop<Cells>> = ptrs.all().iter().map(|&c| shared_view_mut(c)).collect();
        let mut li = shared_view(lifted);
        let out = TEXT_SCRATCH.with(|s| {
            let mut s = s.borrow_mut();
            let (gen, cells) = &mut *s;
            if *gen != call {
                for c in cells.iter_mut() { c.v.clear(); }
                *gen = call;
            }
            let [wmemo, wpd, wwc] = &mut cells[..] else { unreachable!() };
            let mut out = Cells::new();
            let [boxes, kids, nodes, attrs, text, rows, sizes, lens, ff, fnm,
                 ftx, cover, ranges, memo, facts, model, lns, texts, intr, bands,
                 auto, widths, lmetrics, last_base, up, bparents, ubidi, bface, seen, owidths] = &mut v[..] else { unreachable!() };
            job(boxes, kids, nodes, attrs, text, t, rows, sizes, lens, faces, ff, fnm, ftx, cover, ranges, memo,
                facts, model, lns, texts, intr, bands, auto, widths, lmetrics, last_base, up, bparents, ubidi,
                bface, seen, owidths, &mut li, root, rmode, i as i32, wmemo, wpd, wwc, &mut out);
            std::mem::take(&mut out.v)
        });
        *res[i].lock().unwrap_or_else(|p| p.into_inner()) = out;
    });
    for o in res {
        let o = o.into_inner().unwrap_or_else(|p| p.into_inner());
        ospans.v.push(outs.v.len() as i32);
        ospans.v.push(o.len() as i32);
        buf_reserve(&mut outs.v, o.len());
        outs.v.extend_from_slice(&o);
    }
    1
}

/// `nome.paintfill`'s `pf-rows-job` (PP3, D1487), registered by the engine
/// layer. Unset, `rows_each` answers 0 and kin runs the units itself.
pub type RowsJobFn = fn(&mut Cells, &mut Cells, &[u8], &mut Cells, &mut Cells, &mut Cells, &mut Cells, i32, &mut Cells) -> i32;
static ROWS_JOB: std::sync::OnceLock<RowsJobFn> = std::sync::OnceLock::new();

pub fn set_rows_job(f: RowsJobFn) {
    let _ = ROWS_JOB.set(f);
}

// @kin:link:form:rows-each: {:template "crate::port::rows_each({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
//
// PP3's paint-row job form (D1487): `units` runs of boxes, each one's
// background, border and radii rows made by `pf-rows-job` as an independent
// unit through the running executor (`par_for`), appended to `recs` IN UNIT
// ORDER with each record's (start, length) pushed to `rspans`. The inputs are
// shared and only read (`shared_view`, D1480); a unit's record is its own.
// Answers 1, or 0 when no row job is registered.
#[allow(clippy::too_many_arguments)]
pub fn rows_each(boxes: &Cells, nodes: &Cells, t: &[u8], rows: &Cells, sizes: &Cells, lens: &Cells, dims: &Cells,
                 units: i32, recs: &mut Cells, rspans: &mut Cells) -> i32 {
    let Some(job) = ROWS_JOB.get().copied() else { return 0 };
    let n = units.max(0) as usize;
    let outs: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let (mut bo, mut no, mut ro) = (shared_view(boxes), shared_view(nodes), shared_view(rows));
        let (mut si, mut le, mut di) = (shared_view(sizes), shared_view(lens), shared_view(dims));
        let mut rec = Cells::new();
        job(&mut bo, &mut no, t, &mut ro, &mut si, &mut le, &mut di, i as i32, &mut rec);
        *outs[i].lock().unwrap_or_else(|p| p.into_inner()) = std::mem::take(&mut rec.v);
    });
    // D1758: `recs` held at every unit's rows summed, at once, not grown a
    // unit at a time past them.
    let outs: Vec<Buf> = outs.into_iter().map(|o| o.into_inner().unwrap_or_else(|p| p.into_inner())).collect();
    buf_reserve(&mut recs.v, outs.iter().map(|o| o.len()).sum());
    for o in outs {
        rspans.v.push(recs.v.len() as i32);
        rspans.v.push(o.len() as i32);
        recs.v.extend_from_slice(&o);
    }
    1
}

/// `nome.layoutfill`'s `lo-facts-job` (PP5, D1501), registered by the engine
/// layer. Unset, `facts_each` answers 0 and kin runs the units itself (or,
/// asked first, its loop).
pub type FactsJobFn = fn(&mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells, &mut Cells,
                         &mut Cells, &mut Cells, &mut Cells, &mut Cells, &[u8], &mut Cells, i32, &mut Cells) -> i32;
static FACTS_JOB: std::sync::OnceLock<FactsJobFn> = std::sync::OnceLock::new();

pub fn set_facts_job(f: FactsJobFn) {
    let _ = FACTS_JOB.set(f);
}

thread_local! {
    /// `facts_inputs`' hand-over to the next `facts_each` on this thread.
    static FACTS_INPUTS: std::cell::RefCell<Vec<*const Cells>> = const { std::cell::RefCell::new(Vec::new()) };
}

// @kin:link:form:facts-inputs: {:template "crate::port::facts_inputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
//
// Hands `facts_each` its first ten read-only inputs (a form takes at most ten
// arguments), for the call that follows on this thread, inside the same kin
// function, while every one of them is still borrowed there.
#[allow(clippy::too_many_arguments)]
pub fn facts_inputs(boxes: &Cells, kids: &Cells, nodes: &Cells, source: &Cells, rows: &Cells, sizes: &Cells,
                    lens: &Cells, imgs: &Cells, wmd: &Cells, present: &Cells) -> i32 {
    FACTS_INPUTS.with(|t| *t.borrow_mut() = vec![boxes as *const Cells, kids, nodes, source, rows, sizes, lens, imgs, wmd, present]);
    0
}

// @kin:link:form:facts-each: {:template "crate::port::facts_each({0}, {1}, {2}, {3}, {4}, {5})" :arity 6}
//
// PP5's job form (D1501): `units` runs of boxes, each one's layout facts and
// box-model rows made by `lo-facts-job` as an independent unit through the
// running executor (`par_for`), appended to `recs` IN UNIT ORDER with each
// record's (start, length) pushed to `rspans`. The first ten inputs came from
// `facts_inputs`; every input is shared and only read (`shared_view`, D1480);
// a unit's record is its own. Answers 1, or 0 when no job is registered,
// nothing was handed over or the executor is serial. A negative `units` only
// asks whether it would run jobs, keeping nothing.
pub fn facts_each(parents: &Cells, t: &[u8], dims: &Cells, units: i32, recs: &mut Cells, rspans: &mut Cells) -> i32 {
    if units < 0 {
        return if FACTS_JOB.get().is_some() && parallel_configured() { 1 } else { 0 };
    }
    let inputs = FACTS_INPUTS.with(|t| std::mem::take(&mut *t.borrow_mut()));
    let Some(job) = FACTS_JOB.get().copied() else { return 0 };
    if inputs.len() != 10 || !parallel_configured() { return 0; }
    // SAFETY: `facts_inputs` took these from the same kin function's live
    // borrows, immediately before this call; nothing writes them.
    let inp: Vec<&Cells> = inputs.iter().map(|p| unsafe { &**p }).collect();
    let n = units.max(0) as usize;
    let outs: Vec<std::sync::Mutex<Buf>> = (0..n).map(|_| std::sync::Mutex::new(Buf::default())).collect();
    par_for(n, &|i| {
        let mut v: Vec<std::mem::ManuallyDrop<Cells>> = inp.iter().map(|c| shared_view(c)).collect();
        let (mut pa, mut di) = (shared_view(parents), shared_view(dims));
        let [bo, ki, no, so, ro, si, le, im, wm, pr] = &mut v[..] else { unreachable!() };
        let mut rec = Cells::new();
        job(bo, ki, no, so, ro, si, le, im, wm, pr, &mut pa, t, &mut di, i as i32, &mut rec);
        *outs[i].lock().unwrap_or_else(|p| p.into_inner()) = std::mem::take(&mut rec.v);
    });
    // D1758: `recs` held at every unit's rows summed, at once, not grown a
    // unit at a time past them.
    let outs: Vec<Buf> = outs.into_iter().map(|o| o.into_inner().unwrap_or_else(|p| p.into_inner())).collect();
    buf_reserve(&mut recs.v, outs.iter().map(|o| o.len()).sum());
    for o in outs {
        rspans.v.push(recs.v.len() as i32);
        rspans.v.push(o.len() as i32);
        recs.v.extend_from_slice(&o);
    }
    1
}

/// Runs `n` independent units through `par_for` and answers their results IN
/// SUBMISSION ORDER.
///
/// `f` MUST BE A PURE FUNCTION OF `i`, which the type says as far as Rust can: it is
/// `Fn` and `Sync`, so it cannot mutate what it captures and the compiler checks that
/// two threads may read it at once. Rules 1 and 2 are not fully expressible -- a
/// caller can still capture an `AtomicUsize` -- so they remain the caller's, and rule
/// 3 is this function's: each unit writes its own slot.
pub fn task_run<T, F>(n: usize, f: F) -> Vec<T>
where
    T: Send,
    F: Fn(usize) -> T + Sync,
{
    let out: Vec<std::sync::Mutex<Option<T>>> = (0..n).map(|_| std::sync::Mutex::new(None)).collect();
    par_for(n, &|i| {
        let value = f(i);
        *out[i].lock().unwrap_or_else(|p| p.into_inner()) = Some(value);
    });
    out.into_iter().map(|x| x.into_inner().unwrap_or_else(|p| p.into_inner()).expect("every task answered")).collect()
}

/// Installs a configured bound for this thread, or clears it with `None`.
/// Configured values take precedence over the environment (SPEC §5.5).
pub fn install_limit(kind: i32, value: Option<i32>) {
    INSTALLED_LIMITS.with(|m| {
        let mut m = m.borrow_mut();
        match value {
            None => { m.remove(&kind); }
            Some(v) => { m.insert(kind, v); }
        }
    });
}

/// Installs a setting for this thread, or clears it with `None`.
pub fn install_setting(kind: i32, value: Option<i32>) {
    INSTALLED.with(|m| {
        let mut m = m.borrow_mut();
        match value {
            None => {
                m.remove(&kind);
            }
            Some(v) => {
                m.insert(kind, v);
            }
        }
    });
}

// AND THE ONE WAY A SETTING CAN FAIL IS A VALUE THAT IS NOT ONE OF ITS VALUES.
// Like a breach, this never returns.
//
// @kin:link:form:setting-refused: {:template "crate::port::setting_refused({0}, {1})" :arity 2}
pub fn setting_refused(kind: i32, actual: i32) -> i32 {
    let (name, _) = setting_spec(kind);
    panic!(
        "{} is not a value of the {} setting. Set NOME_SETTING_{} to one of \
         its own values -- a setting nome does not recognise is an error \
         rather than a default, because the alternative is a document that \
         looks finished.",
        actual,
        name.to_lowercase().replace('_', " "),
        name
    )
}

fn setting_spec(kind: i32) -> (&'static str, i32) {
    match kind {
        0 => ("EXTENSIONS", 0),
        1 => ("PROFILE_PART", 0),
        2 => ("PROFILE_LEVEL", 0),
        3 => ("PROFILE_UA", 0),
        4 => ("IMPOSE_MODE", 0),
        5 => ("IMPOSE_UP", 1),
        6 => ("DUPLEX", 0),
        7 => ("FONT_SOURCES", 0),
        8 => ("FORMS", 0),
        9 => ("OUTPUT_FORMAT", 0),
        10 => ("RASTER_DPI", 96),
        11 => ("SVG_TEXT", 0),
        12 => ("PRINCE_COMPAT", 0),
        13 => ("FILTER_DPI", 300),
        14 => ("EAGER_WINDOW_PAGES", 128),
        15 => ("SCENE", 0),
        16 => ("QUALITY", 0),
        _ => ("UNKNOWN", 0),
    }
}

fn limit_spec(kind: i32) -> (&'static str, i32) {
    match kind {
        0 => ("ROUNDS", 8),
        1 => ("DEPTH", 64),
        2 => ("NODES", 100000000),
        3 => ("BYTES", 67108864),
        4 => ("PAGES", 100000),
        5 => ("RESOURCE", 33554432),
        6 => ("EXPANSIONS", 100000),
        7 => ("PIXELS", 67108864),
        8 => ("PIXELS_TOTAL", 268435456),
        9 => ("FETCHES", 1024),
        10 => ("TREE_DEPTH", 128),
        11 => ("IMPORT_DEPTH", 32),
        12 => ("STAGE_MS", 300000),
        13 => ("ENTITIES", 1048576),
        14 => ("WORK", 8),
        15 => ("GENERATED_BYTES", 1073741824),
        16 => ("FRAMES", 1000000),
        17 => ("FRAME_WINDOW_BYTES", 1073741824),
        18 => ("MEDIA_BYTES", 1073741824),
        _ => ("UNKNOWN", 0),
    }
}

// ---------------------------------------------------------------- the laws
//
// The assertions `nome.test` calls. The Go half's comment is the argument for
// their being here rather than in each framework's own vocabulary arm, and
// for their carrying no host-linkage annotation.
//
// RUST PANICS AND DOES NOT COLLECT, which is `cargo test`'s model: a panic is
// one failed test, and a `deftest` is one test, so a law suite that groups a
// dozen assertions under one name reports the FIRST failure in that group and
// runs the other groups. The Go arm reports all of them. That difference is
// the frameworks' and not nome's, and it is worth saying out loud rather than
// flattening: both find a broken law, and one of them says more about it.

pub fn assert_eq(got: i32, want: i32, name: &str) -> i32 {
    if got != want {
        panic!("{}\n      want {}\n      got  {}", name, want, got);
    }
    0
}

/// kin has no `Bool` in its arithmetic — every predicate in this engine
/// answers 0 or 1 — so this asks about the integer rather than inventing a
/// conversion at the boundary.
pub fn assert_true(v: i32, name: &str) -> i32 {
    if v != 1 {
        panic!("{}\n      want 1 (true)\n      got  {}", name, v);
    }
    0
}

/// The `bool` half: `kin.lang`'s comparisons produce one, a kin predicate
/// produces 0 or 1, and the two are different types in all three languages.
pub fn assert_that(v: bool, name: &str) -> i32 {
    if !v {
        panic!("{}\n      does not hold", name);
    }
    0
}

/// A string as an arena of CODE POINTS. The Go half's comment is the argument;
/// this one returns by value and the vocabulary's template borrows it, because
/// the `Cells` tag is `&mut crate::port::Cells`.
/// A SINK A LAW CAN WRITE TO, and the way to read back what it wrote. The Go
/// half's comment is the argument: `nome.bundle` writes through a `Sink`
/// because SPEC §5 says kin may not allocate, and a law about the bundle
/// format has no host to be given one by.
pub fn new_sink() -> String {
    String::new()
}

/// A sink's text as the arena `bn_ok` and `bn_load` read. A field that is not
/// an integer answers an EMPTY arena, which makes that a failed law rather
/// than a panicked one.
pub fn sink_cells(s: &mut String) -> Cells {
    let mut c = Cells::new();
    for f in s.split_whitespace() {
        match f.parse::<i32>() {
            // `cells_push` ANSWERS AN i32 and this arm is a statement, so
            // the semicolon is load-bearing rather than punctuation.
            Ok(v) => {
                cells_push(&mut c, v);
            }
            Err(_) => return Cells::new(),
        }
    }
    c
}

/// A string as a `Blob` -- UTF-8 BYTES. The Go half's comment is the argument;
/// this one returns an owned `Vec` and the vocabulary's template SLICES it,
/// because the `Blob` tag is `&[u8]`. A temporary borrowed as an argument
/// lives to the end of the statement, which is exactly as long as the call.
pub fn text_blob(s: &str) -> Vec<u8> {
    s.as_bytes().to_vec()
}

/// Runs `f` and fails unless it PANICS. The Go half's comment is the
/// argument: kin has no lambda, so the law writes the CALL and the template
/// wraps it.
///
/// THE PANIC HOOK IS SILENCED AND RESTORED, because a caught panic still
/// prints its message by default and a law that PASSES should not look like a
/// crash in the log.
pub fn assert_throws<F: FnOnce()>(name: &str, f: F) {
    let prev = std::panic::take_hook();
    std::panic::set_hook(Box::new(|_| {}));
    let r = std::panic::catch_unwind(std::panic::AssertUnwindSafe(f));
    std::panic::set_hook(prev);
    if r.is_ok() {
        panic!("{}\n      expected a breach and none came", name);
    }
}

/// The other half: a limit that fires when it should not is as wrong as one
/// that does not fire.
pub fn assert_no_throw<F: FnOnce()>(name: &str, f: F) {
    let prev = std::panic::take_hook();
    std::panic::set_hook(Box::new(|_| {}));
    let r = std::panic::catch_unwind(std::panic::AssertUnwindSafe(f));
    std::panic::set_hook(prev);
    if r.is_err() {
        panic!("{}\n      unexpected breach", name);
    }
}

/// `n` cells of `c` from `at`, a byte each (the low eight bits).
pub fn cells_bytes(c: &Cells, at: usize, n: usize) -> Vec<u8> {
    c.v[at..at + n].iter().map(|&v| v as u8).collect()
}

/// A `Cells` of BYTE VALUES as a `Blob`. The Go half's comment is the
/// argument: a law that asks a module to FIND a name it read out a byte at a
/// time needs the bytes back as the type the lookup takes.
pub fn cells_blob(c: &Cells) -> Vec<u8> {
    c.v.iter().map(|v| *v as u8).collect()
}

pub fn text_cells(s: &str) -> Cells {
    let mut c = Cells::new();
    for ch in s.chars() {
        cells_push(&mut c, ch as i32);
    }
    c
}

/// Which row of a sweep an assertion was about: `" [3]"`, `" [3 7]"`,
/// `" [3 7 0]"`, or nothing. The Go half's comment says why these are indices
/// and not values.
fn at_suffix(i: i32, j: i32, k: i32) -> String {
    if i < 0 {
        return String::new();
    }
    let mut s = format!(" [{}", i);
    if j >= 0 {
        s.push_str(&format!(" {}", j));
        if k >= 0 {
            s.push_str(&format!(" {}", k));
        }
    }
    s.push(']');
    s
}

/// `assert_eq` for a law over a sweep: the same assertion, plus which row.
pub fn assert_eq_at(got: i32, want: i32, name: &str, i: i32, j: i32, k: i32) -> i32 {
    if got != want {
        panic!("{}{}\n      want {}\n      got  {}",
               name, at_suffix(i, j, k), want, got);
    }
    0
}

/// `assert_that` for a law over a sweep. It exists because `kin.lang`'s `if`
/// is a STATEMENT, so a law inside a loop cannot turn a comparison into a 0
/// or a 1.
pub fn assert_that_at(v: bool, name: &str, i: i32, j: i32, k: i32) -> i32 {
    if !v {
        panic!("{}{}\n      does not hold", name, at_suffix(i, j, k));
    }
    0
}

// @kin:link:form:font-scan: {:template "crate::port::font_scan({0}, {1})" :arity 2}
pub fn font_scan(paths: &mut Vec<u8>, stamp: &mut Vec<u8>) -> i32 {
 #[cfg(target_arch="wasm32")] {let _=(paths,stamp);return 0;}
 #[cfg(not(target_arch="wasm32"))] {
  use std::{path::PathBuf,fs};
  let roots:Vec<PathBuf>=if let Some(v)=std::env::var_os("NOME_FONT_PATH") {if v.is_empty(){vec![]}else{std::env::split_paths(&v).collect()}} else {
   let home=PathBuf::from(std::env::var_os("HOME").or_else(||std::env::var_os("USERPROFILE")).unwrap_or_default());
   if cfg!(target_os="macos"){vec!["/System/Library/Fonts".into(),"/Library/Fonts".into(),home.join("Library/Fonts")]}
   else if cfg!(target_os="windows"){vec![PathBuf::from(std::env::var_os("WINDIR").unwrap_or_default()).join("Fonts"),PathBuf::from(std::env::var_os("LOCALAPPDATA").unwrap_or_default()).join("Microsoft/Windows/Fonts")]}
   else {vec!["/usr/share/fonts".into(),"/usr/local/share/fonts".into(),home.join(".local/share/fonts"),home.join(".fonts")]}
  };
  let mut facts=Vec::new();let mut files=Vec::new();
  fn visit(path:PathBuf,facts:&mut Vec<String>,files:&mut Vec<String>){
   if let Ok(m)=fs::metadata(&path){if let Some(p)=path.to_str(){facts.push(format!("{}\0{}:{}\0",p,m.modified().ok().and_then(|v|v.duration_since(std::time::UNIX_EPOCH).ok()).map(|v|v.as_nanos()).unwrap_or(0),m.len()));
    if m.is_dir(){if let Ok(entries)=fs::read_dir(&path){for e in entries.flatten(){if e.file_type().map(|v|!v.is_symlink()).unwrap_or(false)||e.path().metadata().map(|v|v.is_file()).unwrap_or(false){visit(e.path(),facts,files);}}}}
    else {files.push(p.to_string());}
   }}
  }
  for r in roots {facts.push(format!("{}\0",r.display()));visit(r,&mut facts,&mut files);}
  facts.sort();files.sort();for f in facts {stamp.extend_from_slice(f.as_bytes());}for f in &files {paths.extend_from_slice(f.as_bytes());paths.push(0);}files.len() as i32
 }
}
// @kin:link:form:font-read: {:template "crate::port::font_read({0}, {1}, {2})" :arity 3}
pub fn font_read(path:&[u8],most:i32,out:&mut Vec<u8>)->i32 {
 #[cfg(target_arch="wasm32")] {let _=(path,most,out);return 0;}
 #[cfg(not(target_arch="wasm32"))] {
  use std::io::Read;
  if let Ok(p)=std::str::from_utf8(path){if let Ok(f)=std::fs::File::open(p){let mut b=Vec::new();if f.take(most as u64+1).read_to_end(&mut b).is_ok()&&b.len()<=most as usize {out.extend(b);return 1;}}}0
 }
}

// R1 (D1286): A FACE THE RESOLVE STAGE LEFT PENDING was asked for. The Go
// half's comment is the argument: kin's face selection calls this where it
// would have needed a bundled face no used `font-family` list reached, and the
// host fills every pending face and runs the stage again when the count moved.
// Process-wide: another document's want can only cost a spurious refill.
static FACE_WANTS: std::sync::atomic::AtomicI64 = std::sync::atomic::AtomicI64::new(0);
// FACE WANTS BY INDEX (B21; the Go half's comment): the count at which each
// face index was last asked for, so the host fills only the faces asked for;
// the last slot is an index past the table, a want of every face.
const FACE_WANT_SLOTS: usize = 4096;
#[allow(clippy::declare_interior_mutable_const)]
const FACE_WANT_ZERO: std::sync::atomic::AtomicI64 = std::sync::atomic::AtomicI64::new(0);
static FACE_WANT_AT: [std::sync::atomic::AtomicI64; FACE_WANT_SLOTS + 1] = [FACE_WANT_ZERO; FACE_WANT_SLOTS + 1];
// @kin:link:form:face-pending: {:template "crate::port::face_pending({0})" :arity 1}
pub fn face_pending(face: i32) -> i32 {
    let n = FACE_WANTS.fetch_add(1, std::sync::atomic::Ordering::SeqCst) + 1;
    let slot = if face >= 0 && (face as usize) < FACE_WANT_SLOTS { face as usize } else { FACE_WANT_SLOTS };
    FACE_WANT_AT[slot].fetch_max(n, std::sync::atomic::Ordering::SeqCst);
    0
}
/// How many times kin has asked for a pending face so far.
pub fn face_wants() -> i64 { FACE_WANTS.load(std::sync::atomic::Ordering::SeqCst) }
/// Whether face index `face` was asked for after the count was `since` (or
/// an index past the table was, which wants them all).
pub(crate) fn face_wanted_since(face: usize, since: i64) -> bool {
    FACE_WANT_AT[FACE_WANT_SLOTS].load(std::sync::atomic::Ordering::SeqCst) > since
        || (face < FACE_WANT_SLOTS && FACE_WANT_AT[face].load(std::sync::atomic::Ordering::SeqCst) > since)
}

// ------------------------------------------------- BG1a: sink and spill (D1623)
//
// An emission writes its file to the host's SINK as it goes (`sink-put`, from
// kin's `pw-flush`) and parks each 64-page window's deflated streams in a
// SPILL (`spill-put`) until the fonts are written, reading them back in page
// order (`spill-get`). Both are this thread's for one emission
// (`with_emission`); outside one `sink_put` answers 0 and `spill_put` -1, and
// kin keeps the bytes in its arenas exactly as before.

/// The spill a host installs: appended to, read back at the offsets earlier
/// writes started at.
pub trait SpillStore {
    fn write(&mut self, bytes: &[u8]) -> std::io::Result<()>;
    fn read_at(&mut self, at: u64, buf: &mut [u8]) -> std::io::Result<()>;
}

/// One emission's sink and spill, and, in a windowed render, the render's
/// held pages (D1914).
pub struct Emission<'a> {
    sink: &'a mut dyn FnMut(&[u8]) -> std::io::Result<()>,
    spill: &'a mut dyn SpillStore,
    held: Option<std::rc::Rc<std::cell::RefCell<HeldStore>>>,
    written: u64,
    spilled: u64,
    buf: Vec<u8>,
}

impl<'a> Emission<'a> {
    pub fn new(sink: &'a mut dyn FnMut(&[u8]) -> std::io::Result<()>, spill: &'a mut dyn SpillStore) -> Emission<'a> {
        Emission { sink, spill, held: None, written: 0, spilled: 0, buf: Vec::new() }
    }
    /// The emission with a windowed render's held store (D1914).
    pub fn with_held(mut self, held: Option<std::rc::Rc<std::cell::RefCell<HeldStore>>>) -> Emission<'a> {
        self.held = held;
        self
    }
    fn bytes_of(&mut self, c: &Cells, from: i32, n: i32) {
        self.buf.clear();
        self.buf.extend(c.v[from as usize..(from + n) as usize].iter().map(|&v| v as u8));
    }
}

thread_local! {
    static EMISSION: std::cell::Cell<*mut Emission<'static>> = const { std::cell::Cell::new(std::ptr::null_mut()) };
}

/// `e` as this thread's emission until the scope drops, an unwind included,
/// when the emission before it is restored. A guard and not a closure so the
/// call inside borrows a document's fields one by one under every edition.
pub struct EmissionScope<'a> {
    prev: *mut Emission<'static>,
    e: Box<Emission<'a>>,
}

impl<'a> EmissionScope<'a> {
    pub fn enter(e: Emission<'a>) -> EmissionScope<'a> {
        let mut e = Box::new(e);
        // SAFETY: the pointer is restored when the scope drops, before the
        // box and the borrows it holds go; nothing else reads it.
        let p: *mut Emission<'static> = unsafe { std::mem::transmute::<*mut Emission<'_>, *mut Emission<'static>>(&mut *e) };
        let prev = EMISSION.with(|c| c.replace(p));
        EmissionScope { prev, e }
    }
    /// The bytes the sink has taken.
    pub fn written(&self) -> u64 { self.e.written }
}

impl Drop for EmissionScope<'_> {
    fn drop(&mut self) { EMISSION.with(|c| c.set(self.prev)); }
}

fn emission_mut<R>(f: impl FnOnce(Option<&mut Emission<'static>>) -> R) -> R {
    let p = EMISSION.with(|c| c.get());
    // SAFETY: set only by `with_emission`, which outlives every call here.
    if p.is_null() { f(None) } else { f(Some(unsafe { &mut *p })) }
}

// @kin:link:form:sink-put: {:template "crate::port::sink_put({0})" :arity 1}
//
// Every cell of `out`, a byte each, to the installed sink. Answers 1, or 0
// with no sink (the caller keeps the bytes); a sink that fails stops the
// render with `sink-failed`.
pub fn sink_put(out: &Cells) -> i32 {
    emission_mut(|e| {
        let Some(e) = e else { return 0 };
        e.bytes_of(out, 0, out.v.len() as i32);
        if let Err(err) = (e.sink)(&e.buf) {
            panic!("sink-failed: the output writer refused the file's bytes after {} of them: {}", e.written, err);
        }
        e.written += e.buf.len() as u64;
        1
    })
}

// @kin:link:form:spill-put: {:template "crate::port::spill_put({0}, {1}, {2})" :arity 3}
//
// `src`'s cells from..from+n, a byte each, appended to the installed spill;
// answers the spill offset they start at, or -1 with no spill (the caller
// keeps them). A spill that fails, or would pass 2 GiB (offsets are cells),
// stops the render with `spill-failed`.
pub fn spill_put(src: &Cells, from: i32, n: i32) -> i32 {
    emission_mut(|e| {
        let Some(e) = e else { return -1 };
        let at = e.spilled;
        if at + n as u64 > i32::MAX as u64 {
            panic!("spill-failed: the spill would pass 2 GiB of deflated page streams");
        }
        e.bytes_of(src, from, n);
        if let Err(err) = e.spill.write(&e.buf) {
            panic!("spill-failed: the spill refused {} bytes: {}", n, err);
        }
        e.spilled += n as u64;
        at as i32
    })
}

// @kin:link:form:spill-get: {:template "crate::port::spill_get({0}, {1}, {2})" :arity 3}
//
// The spill's bytes at..at+n appended to `dst`, a cell each; answers n. A
// spill that fails stops the render with `spill-failed`.
pub fn spill_get(at: i32, n: i32, dst: &mut Cells) -> i32 {
    emission_mut(|e| {
        let Some(e) = e else { panic!("spill-failed: a page stream was spilled and no spill is installed") };
        e.buf.clear();
        e.buf.resize(n as usize, 0);
        if let Err(err) = e.spill.read_at(at as u64, &mut e.buf) {
            panic!("spill-failed: the spill could not read back {} bytes at {}: {}", n, at, err);
        }
        dst.v.extend(e.buf.iter().map(|&b| b as i32));
        n
    })
}

// THE HELD PAGES' STORE (D1914, D1915). A windowed render that holds its
// pages for `counter(pages)` (D1902) keeps each page's record, which kin
// builds (`ep-held-store`), until its last window finishes them: one store a
// render, on the window loop's state, put on each window's emission. In
// memory (the default) the records go into pieces of HELD_PIECE cells that
// are never moved or copied (mapped pages while a windowed render maps its
// arenas, D1895), so the store grows by its records alone: kin's one arena
// grew by a quarter a step, the old and the new storage both live at the
// step, about twice the records at the peak (D1910). NOT LOGIC: no cell
// changes, only where the records are kept. Given an opener (the embedder's
// `Config::spill`, D1915), the records go to one spill it opens for the
// render at the first record, four little-endian bytes a cell, and only
// their offsets stay in memory.
pub type HeldOpener = Box<dyn Fn() -> std::io::Result<Box<dyn SpillStore>>>;

pub struct HeldStore {
    open: Option<HeldOpener>,
    spill: Option<Box<dyn SpillStore>>,
    pieces: Vec<Buf>,
    at: Vec<(u64, u32)>,
    end: u64,
    cells: u64,
    buf: Vec<u8>,
}

const HELD_PIECE: usize = 1 << 20;

impl HeldStore {
    /// A render's held store: in memory with no opener, else on the spill
    /// the opener answers at the first record.
    pub fn new(open: Option<HeldOpener>) -> HeldStore {
        HeldStore { open, spill: None, pieces: Vec::new(), at: Vec::new(), end: 0, cells: 0, buf: Vec::new() }
    }
    /// The cells the records hold.
    pub fn cells(&self) -> u64 { self.cells }

    fn put(&mut self, src: &[i32]) -> i32 {
        let n = src.len();
        if self.spill.is_none() {
            if let Some(open) = &self.open {
                match open() {
                    Ok(s) => self.spill = Some(s),
                    Err(e) => panic!("spill-failed: the held pages' spill could not be opened: {}", e),
                }
            }
        }
        if let Some(spill) = self.spill.as_mut() {
            self.buf.clear();
            for &v in src { self.buf.extend_from_slice(&v.to_le_bytes()); }
            if let Err(e) = spill.write(&self.buf) {
                panic!("spill-failed: the spill refused a held page of {} bytes: {}", self.buf.len(), e);
            }
            self.at.push((self.end, n as u32));
            self.end += 4 * n as u64;
        } else {
            let fits = self.pieces.last().map(|p| p.capacity() - p.len() >= n).unwrap_or(false);
            if !fits {
                self.pieces.push(Buf::fresh(n.max(HELD_PIECE)));
            }
            let k = self.pieces.len() - 1;
            let piece = &mut self.pieces[k];
            self.at.push(((k as u64) << 32 | piece.len() as u64, n as u32));
            // Within the room `fresh` gave: the piece never grows or moves.
            piece.extend_from_slice(src);
        }
        self.cells += n as u64;
        (self.at.len() - 1) as i32
    }

    fn get(&mut self, k: usize, dst: &mut Cells) -> i32 {
        let (at, n) = self.at[k];
        let n = n as usize;
        match self.spill.as_mut() {
            None => {
                let piece = &self.pieces[(at >> 32) as usize];
                let off = (at & 0xffff_ffff) as usize;
                dst.v.extend_from_slice(&piece[off..off + n]);
            }
            Some(spill) => {
                self.buf.clear();
                self.buf.resize(4 * n, 0);
                if let Err(e) = spill.read_at(at, &mut self.buf) {
                    panic!("spill-failed: the spill could not read back a held page of {} bytes at {}: {}", 4 * n, at, e);
                }
                for c in self.buf.chunks_exact(4) { dst.v.push(i32::from_le_bytes([c[0], c[1], c[2], c[3]])); }
            }
        }
        n as i32
    }
}

// @kin:link:form:held-put: {:template "crate::port::held_put({0}, {1}, {2})" :arity 3}
//
// `src`'s cells from..from+n kept as the render's next held record; answers
// its number, or -1 with no held store installed (the caller refuses the
// held pages). A spill that fails stops the render with `spill-failed`.
pub fn held_put(src: &Cells, from: i32, n: i32) -> i32 {
    emission_mut(|e| {
        let Some(h) = e.and_then(|e| e.held.clone()) else { return -1 };
        let id = h.borrow_mut().put(&src.v[from as usize..(from + n) as usize]);
        id
    })
}

// @kin:link:form:held-get: {:template "crate::port::held_get({0}, {1})" :arity 2}
//
// Held record k's cells appended to `dst`; answers their count, 0 with no
// held store or no such record.
pub fn held_get(k: i32, dst: &mut Cells) -> i32 {
    emission_mut(|e| {
        let Some(h) = e.and_then(|e| e.held.clone()) else { return 0 };
        let mut h = h.borrow_mut();
        if k < 0 || k as usize >= h.at.len() { return 0; }
        h.get(k as usize, dst)
    })
}

// ------------------------------------------- a scene's frame chain (VT5)
//
// VT-164 (VT-105): one chain of a scene's frames -- the surface and frame
// ids the next frame is drawn as, and the history the frame before it left
// (its item keys and pixels), which the next frame redraws from only where
// the two differ. Installed on the thread for one frame's emission.

/// One chain of a scene's frames; `frame` is the id of the next one. A chain
/// that DEFERS (VT-172) takes the lowered frame (`job`) instead of having it
/// drawn in the emission: the host draws it later, on any thread, with
/// `ef-frame-draw`, and the history stays in `cells` meanwhile.
pub struct FrameHistory {
    pub surface: u64,
    pub frame: u64,
    pub cells: Cells,
    pub defer: bool,
    pub job: Option<FrameJob>,
}

/// A lowered sequence frame (`ef-frame-page`'s `frame-job-keep`): [w h pages
/// dpi bgbase], the page's tape, its image data and rows, its budget.
#[derive(Default)]
pub struct FrameJob {
    pub head: Cells,
    pub tape: Cells,
    pub data: Cells,
    pub rows: Cells,
    pub budget: Cells,
}

impl FrameHistory {
    pub fn new(surface: u64) -> FrameHistory { FrameHistory { surface, frame: 0, cells: Cells::new(), defer: false, job: None } }
    /// [surface hi, lo, frame hi, lo], what `frame-history-take` answers.
    pub fn ids(&self) -> Cells {
        let mut ids = Cells::new();
        for v in [(self.surface >> 32) as u32, self.surface as u32, (self.frame >> 32) as u32, self.frame as u32] {
            cells_push(&mut ids, v as i32);
        }
        ids
    }
}

thread_local! {
    static HISTORY: std::cell::Cell<*mut FrameHistory> = const { std::cell::Cell::new(std::ptr::null_mut()) };
}

/// `h` as this thread's frame chain until the scope drops.
pub struct HistoryScope { prev: *mut FrameHistory }

impl HistoryScope {
    pub fn enter(h: &mut FrameHistory) -> HistoryScope {
        HistoryScope { prev: HISTORY.with(|c| c.replace(h as *mut FrameHistory)) }
    }
}

impl Drop for HistoryScope {
    fn drop(&mut self) { HISTORY.with(|c| c.set(self.prev)); }
}

fn history_mut<R>(f: impl FnOnce(Option<&mut FrameHistory>) -> R) -> R {
    let p = HISTORY.with(|c| c.get());
    // SAFETY: set only by `HistoryScope::enter`, whose borrow outlives the scope.
    if p.is_null() { f(None) } else { f(Some(unsafe { &mut *p })) }
}

// @kin:link:form:frame-history-take: {:template "crate::port::frame_history_take({0}, {1})" :arity 2}
/// The installed chain's [surface hi, lo, frame hi, lo] into `ids`, and the
/// previous frame's history moved into `before`. 1, or 0 with no chain.
/// A chain that defers answers 2 and keeps its history: the frame is only
/// lowered, and handed over with `frame-job-keep`.
pub fn frame_history_take(ids: &mut Cells, before: &mut Cells) -> i32 {
    cells_drop(ids, 0);
    history_mut(|h| {
        let Some(h) = h else { return 0 };
        *ids = h.ids();
        if h.defer { return 2; }
        std::mem::swap(&mut before.v, &mut h.cells.v);
        cells_drop(&mut h.cells, 0);
        1
    })
}

// @kin:link:form:frame-job-keep: {:template "crate::port::frame_job_keep({0}, {1}, {2}, {3}, {4})" :arity 5}
/// A deferring chain's lowered frame moved into it (VT-172). 1, or 0 when
/// the installed chain does not defer.
pub fn frame_job_keep(head: &mut Cells, tape: &mut Cells, data: &mut Cells, rows: &mut Cells, budget: &mut Cells) -> i32 {
    history_mut(|h| {
        let Some(h) = h else { return 0 };
        if !h.defer { return 0; }
        h.job = Some(FrameJob { head: std::mem::take(head), tape: std::mem::take(tape), data: std::mem::take(data),
                                rows: std::mem::take(rows), budget: std::mem::take(budget) });
        1
    })
}

// @kin:link:form:frame-history-keep: {:template "crate::port::frame_history_keep({0})" :arity 1}
/// The history a frame left moved into the installed chain. 1, or 0.
pub fn frame_history_keep(after: &mut Cells) -> i32 {
    history_mut(|h| {
        let Some(h) = h else { return 0 };
        std::mem::swap(&mut after.v, &mut h.cells.v);
        cells_drop(after, 0);
        1
    })
}
