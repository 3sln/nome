// nome as a WebAssembly module -- P7.4's first slice.
//
// A C ABI AND NOT A BINDING GENERATOR, which is the one design decision here.
// `wasm-bindgen` would be a dependency the Rust host does not have and a build
// step the gates do not run: every other arm in this repository is compiled by
// `rustc`, `javac` or `dotnet` directly, and a WASM arm that needed Cargo would be
// the only one that did. What crosses the boundary instead is what a wasm module
// can carry natively -- i32s and the linear memory -- so the SDK reads bytes out of
// `memory` at an offset the module hands it.
//
// AND THE RESULT IS A SCRATCH BUFFER rather than a returned pair, because a wasm
// export answers ONE i32. Every call that answers text writes into `RESULT` and
// returns its LENGTH; the SDK then reads `nome_result_ptr()` for that many bytes.
// One buffer and not one per call: the SDK copies before the next call, which is
// the contract a single-threaded module can keep.
//
// AND A DOCUMENT IS A HANDLE, because a `Document` cannot cross the boundary and an
// embedder needs more than one alive: the module keeps them in a table and answers
// an index. A handle that was dropped answers as an absent one rather than
// trapping, because a trap takes the whole instance with it.

mod hyphenation;
// The threaded module's pool (D1498): `wasm32-wasip1-threads` only; the
// serial module has no threads and never compiles it.
#[cfg(target_os = "wasi")]
mod threads;

/// The executor a config this module makes runs its units on: the threaded
/// module's pool once the SDK has started it, else none (serial).
fn module_executor() -> Option<std::sync::Arc<dyn crate::port::Executor>> {
    #[cfg(target_os = "wasi")]
    { threads::executor() }
    #[cfg(not(target_os = "wasi"))]
    { None }
}

use std::cell::RefCell;

thread_local! {
    static DOCS: RefCell<Vec<Option<nome_api::Document>>> = RefCell::new(Vec::new());
    static ENGINES: RefCell<Vec<nome_api::Engine>> = RefCell::new(Vec::new());
    static CONFIGS: RefCell<Vec<nome_api::Config>> = RefCell::new(Vec::new());
    static DRIVERS: RefCell<Vec<Option<nome_api::Driver>>> = RefCell::new(Vec::new());
    /// THE EMBEDDER'S RANDOM SOURCE where the platform has none (B22, D1415):
    /// a fixed seed, or a pool of random bytes the embedder supplied, read
    /// eight bytes at a time. Every config this module makes reads it as its
    /// Entropy port (`Config::entropy`), so it is per module instance -- the
    /// SDK's `load` -- and never reached by kin except as the job's bytes.
    static ENTROPY: RefCell<(Option<i64>, Vec<u8>)> = RefCell::new((None, Vec::new()));
    /// WHAT THE SDK HAS ALREADY FETCHED, by resolved URL. A deferring resolver
    /// answers out of this, so the module never fetches anything itself.
    /// `Some(bytes)` is what was fetched and `None` is "I looked and there is
    /// nothing there" -- SPEC §5.3's `Absent`, which is FINAL. A MISSING KEY IS THE
    /// THIRD STATE and the only one that means "not yet": three states and not two,
    /// because an empty `Vec` would be an EMPTY STYLESHEET, which is a document with
    /// a rule-less sheet in its cascade rather than a document missing one.
    ///
    /// AND IT IS KEYED BY DOCUMENT AND NOT BY URL ALONE. SPEC §5.3 rule 4 caches
    /// "for the run", and a run is one document: an embedder that resolves two
    /// documents in one module -- which the corpus arm does 93 times -- would
    /// otherwise have the first document's bytes answer the second document's
    /// question about the same URL. That is not a cache, it is a leak, and it showed
    /// up as a document whose `@import` was never seen because an earlier case had
    /// supplied different bytes for the same name.
    static SUPPLIED: RefCell<std::collections::HashMap<(i32, String),
                                                      resources::Outcome>> =
        RefCell::new(std::collections::HashMap::new());
    /// Immutable pinned assets may outlive a document. Admission is kin's length
    /// and CRC check; external resources remain strictly document-scoped above.
    static BUNDLED: RefCell<std::collections::HashMap<i32, Vec<u8>>> =
        RefCell::new(std::collections::HashMap::new());
    /// AND WHAT IT WAS ASKED FOR AND DID NOT HAVE, per document, in the order asked.
    /// This is the list the SDK reads between rounds: it is exactly what the resolve
    /// phase wanted, so nothing has to guess in advance what a document will need.
    static WANTED: RefCell<std::collections::HashMap<i32, Vec<String>>> =
        RefCell::new(std::collections::HashMap::new());
    /// WHICH DOCUMENT IS RESOLVING. A resolver is registered on the CONFIG and knows
    /// nothing about documents, so `nome_resolve` says who is asking before it runs
    /// and the resolver reads it. One document at a time, which is what a
    /// single-threaded module can promise -- and the resolve phase never reenters.
    static RESOLVING: std::cell::Cell<i32> = std::cell::Cell::new(-1);
    /// THE THINGS THE SDK HAS ACQUIRED, by the handle it knows them as. The VALUES
    /// live in JavaScript; what lives here is the `Rc` whose pointer identity SPEC
    /// §2.0.2's release rule is decided by, so that the same handle always maps to
    /// the same `Rc` and `release` can find it.
    static THINGS: RefCell<std::collections::HashMap<i32, nome_api::Thing>> =
        RefCell::new(std::collections::HashMap::new());
    /// WHAT THE SDK IS ABOUT TO HAND OVER. `Provider::acquire` must answer
    /// synchronously and the SDK's provider may await, so the SDK awaits FIRST, puts
    /// the handle here, and then calls `nome_acquire` -- which runs the ordinary
    /// `Document::acquire` path, so the lifecycle list is built by the same code a
    /// blocking host uses. -1 means the SDK has nothing to give, which is how "no
    /// provider answered" crosses the boundary.
    static INCOMING: std::cell::Cell<i32> = std::cell::Cell::new(-1);
    /// AND WHAT THE MODULE WANTS GIVEN BACK, in the order it decided -- newest first
    /// at the end of a run. The SDK reads this and calls its provider for each.
    static RELEASED: RefCell<Vec<i32>> = RefCell::new(Vec::new());
    static MEDIA: RefCell<Vec<Option<nome_api::Medium>>> = RefCell::new(Vec::new());
    static PROJECTIONS: RefCell<Vec<Option<(i32,i32,nome_api::Projection)>>> = RefCell::new(Vec::new());
    static RESULT: RefCell<Vec<u8>> = RefCell::new(Vec::new());
}

// --- how a named error reaches the embedder ----------------------------------
//
// SPEC §5.5 says every bound is "reported as a named error rather than a hang", and
// SPEC §2.0.1 says a document carrying two registry comments is REFUSED. Both are a
// `panic!` in the Rust host, which is right for a host that can unwind -- and in
// `wasm32-unknown-unknown` a panic is an ABORT: the module traps, the call stack is
// gone, and the message that named the error goes nowhere. An embedder would see
// `RuntimeError: unreachable`, which is precisely the hang-shaped failure §5.5 exists
// to prevent.
//
// SO THE MESSAGE IS WRITTEN INTO LINEAR MEMORY BEFORE THE TRAP, by a panic hook, at a
// FIXED address the SDK asks for ONCE while the module is still healthy. A trap ends
// the call but does not invalidate the `Memory` object, so the SDK reads the bytes
// afterwards and throws a real error with nome's own wording in it.
//
// AND THE INSTANCE IS FINISHED EITHER WAY. This does not make the error recoverable --
// a trapped module cannot be called again -- it makes it LEGIBLE. The SDK says so by
// marking the error fatal, and an embedder that wants to carry on loads the module
// again.

const PANIC_CAP: usize = 1024;
static mut PANIC_MSG: [u8; PANIC_CAP] = [0; PANIC_CAP];
/// The length is in memory too, because the SDK cannot CALL anything after the trap.
static mut PANIC_LEN: i32 = 0;

#[no_mangle]
pub extern "C" fn nome_panic_ptr() -> *const u8 {
    unsafe { PANIC_MSG.as_ptr() }
}

#[no_mangle]
pub extern "C" fn nome_panic_len_ptr() -> *const i32 {
    unsafe { std::ptr::addr_of!(PANIC_LEN) }
}

// D1533: THE ERROR'S KIND AND NAME (D1484's six words), written beside the message
// before the trap as `KIND NAME` (NAME may be empty), so the JS SDK's error carries
// `kind` and `name` as every other SDK's does. An engine `Err` raised by `ok` keeps
// its own kind; any other panic is classified by kin's `nome.diag`, as the native
// hosts classify a caught panic.
const INFO_CAP: usize = 160;
static mut PANIC_INFO: [u8; INFO_CAP] = [0; INFO_CAP];
static mut PANIC_INFO_LEN: i32 = 0;
thread_local! {
    static PENDING_KIND: RefCell<Option<(&'static str, String)>> = RefCell::new(None);
}

#[no_mangle]
pub extern "C" fn nome_panic_info_ptr() -> *const u8 {
    unsafe { std::ptr::addr_of!(PANIC_INFO) as *const u8 }
}

#[no_mangle]
pub extern "C" fn nome_panic_info_len_ptr() -> *const i32 {
    unsafe { std::ptr::addr_of!(PANIC_INFO_LEN) }
}

// D1535: `KIND NAME` for a sentence the module answered without trapping (a
// registration's refusal, a tree's) or the SDK words itself, by kin's
// `nome.diag` as the panic hook classifies one, so every JS error carries the
// kind and name the native SDKs give it.
#[no_mangle]
pub unsafe extern "C" fn nome_diag(p: *const u8, n: i32) -> i32 {
    let e = nome_api::Error::diagnosed(&text(p, n));
    said(format!("{} {}", e.kind().as_str(), e.name()))
}

/// Installs the hook. IDEMPOTENT and called by the SDK at load, because a hook
/// installed after the panic it was meant to catch is no hook at all.
#[no_mangle]
pub extern "C" fn nome_install_panic_hook() {
    std::panic::set_hook(Box::new(|info| {
        // THE PAYLOAD AND NOT THE WHOLE HOOK MESSAGE, which would prefix nome's
        // sentence with `panicked at nome_api.rs:1295:9:`. The file and line are
        // this host's internals and mean nothing to an embedder; what §5.5 promises
        // is a NAMED error, and the name is in the payload.
        let msg = match info.payload().downcast_ref::<&str>() {
            Some(s) => (*s).to_string(),
            None => match info.payload().downcast_ref::<String>() {
                Some(s) => s.clone(),
                None => info.to_string(),
            },
        };
        // A UNIT'S PANIC IN THE THREADED MODULE (D1498): the pool records it,
        // and the message raised is the lowest-index unit's.
        #[cfg(target_os = "wasi")]
        let msg = match threads::unit_panicked(&msg) { Some(m) => m, None => msg };
        let b = msg.as_bytes();
        let n = b.len().min(PANIC_CAP);
        unsafe {
            std::ptr::copy_nonoverlapping(b.as_ptr(), PANIC_MSG.as_mut_ptr(), n);
            PANIC_LEN = n as i32;
        }
        let (kind, name) = PENDING_KIND.with(|p| p.borrow_mut().take()).unwrap_or_else(|| {
            let e = nome_api::Error::diagnosed(&msg);
            (e.kind().as_str(), e.name().to_string())
        });
        let info = format!("{} {}", kind, name);
        let i = info.as_bytes();
        let n = i.len().min(INFO_CAP);
        unsafe {
            std::ptr::copy_nonoverlapping(i.as_ptr(), std::ptr::addr_of_mut!(PANIC_INFO) as *mut u8, n);
            PANIC_INFO_LEN = n as i32;
        }
    }));
}

// --- memory ------------------------------------------------------------------
//
// THE SDK OWNS THE INPUT AND THE MODULE OWNS THE OUTPUT, which is what keeps the
// ownership rule sayable in one sentence: the SDK asks for a buffer, writes the
// source into it, and hands back the pointer; the module never frees what it did
// not allocate.

#[no_mangle]
pub extern "C" fn nome_alloc(len: i32) -> *mut u8 {
    let mut v: Vec<u8> = Vec::with_capacity(len.max(0) as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[no_mangle]
pub unsafe extern "C" fn nome_dealloc(p: *mut u8, len: i32) {
    if !p.is_null() && len > 0 {
        drop(Vec::from_raw_parts(p, 0, len as usize));
    }
}

#[no_mangle]
pub extern "C" fn nome_result_ptr() -> *const u8 {
    RESULT.with(|r| r.borrow().as_ptr())
}

/// An engine `Result` in this binding (D1484): the value, or the error's
/// sentence raised as it always was -- `wasm32-unknown-unknown` cannot unwind,
/// so the library's `Err` is this module's trap, its words written by the panic
/// hook for the SDK to throw. (A native build of the library returns it.)
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    match r {
        Ok(v) => v,
        Err(e) => {
            PENDING_KIND.with(|p| *p.borrow_mut() = Some((e.kind().as_str(), e.name().to_string())));
            panic!("{}", e.message())
        }
    }
}

fn said(s: String) -> i32 {
    let b = s.into_bytes();
    let n = b.len() as i32;
    RESULT.with(|r| *r.borrow_mut() = b);
    n
}

fn said_i32s(v: Vec<i32>) -> i32 {
    let mut b = Vec::with_capacity(v.len() * 4);
    for x in &v {
        b.extend_from_slice(&x.to_le_bytes());
    }
    let n = v.len() as i32;
    RESULT.with(|r| *r.borrow_mut() = b);
    n
}

// AND AN ANSWER'S PARTS ARE BYTES AND NOT A STRING, because an EMPTY part is a part
// the expander DECLINED (SPEC §2.0.1: a declined shadow root is not a failure) and
// `Driver::apply` reads exactly that. A round trip through `String` would say the
// same thing, and saying it in bytes is saying it once.
unsafe fn bytes(p: *const u8, len: i32) -> Vec<u8> {
    if p.is_null() || len <= 0 {
        return Vec::new();
    }
    std::slice::from_raw_parts(p, len as usize).to_vec()
}

unsafe fn text(p: *const u8, len: i32) -> String {
    if p.is_null() || len <= 0 {
        return String::new();
    }
    String::from_utf8_lossy(std::slice::from_raw_parts(p, len as usize))
        .into_owned()
}

// --- the config ---------------------------------------------------------------
//
// A CONFIG IS A HANDLE TOO, and for the reason the document is one: the other four
// hosts spell configuration as a chain of calls on a value, and a wasm export
// answers an i32. So the module keeps the value and the SDK holds the index.
//
// The SDK retains callback functions and drives their suspended protocols. Settings
// and limits are ordinary config values installed when the engine is built.

#[no_mangle]
pub extern "C" fn nome_config() -> i32 {
    CONFIGS.with(|c| {
        let mut c = c.borrow_mut();
        let mut cfg=nome_api::Config::new();
        cfg.resolver("nome-font",deferred_resource);
        cfg.entropy(embedder_entropy);
        cfg.executor(module_executor());
        c.push(cfg);
        (c.len() - 1) as i32
    })
}

// The raster port (seam v3, docs/raster-backend.md#hosts): the JavaScript SDK's
// backend is reached through five imports of module `nome_raster`, by a session
// id the SDK allocates (`open` writes it). Headers cross as JSON text (the unit
// and the resource; 64-bit ids as decimal strings), bytes as pointer + length.
// Each call answers 0, or nonzero for a failure: a length > 0 is the reason's
// bytes written to `error`, -1 a failure with no reason.
#[link(wasm_import_module = "nome_raster")]
extern "C" {
    #[link_name = "open"]
    fn raster_open(session: *mut i32, error: *mut u8, error_cap: usize) -> i32;
    #[link_name = "define"]
    fn raster_define(session: i32, resource: *const u8, resource_len: usize, data: *const u8, data_len: usize,
        error: *mut u8, error_cap: usize) -> i32;
    #[link_name = "draw"]
    fn raster_draw(session: i32, unit: *const u8, unit_len: usize, tape: *const u8, tape_len: usize,
        dst: *mut u8, dst_len: usize, error: *mut u8, error_cap: usize) -> i32;
    #[link_name = "notice"]
    fn raster_notice(session: i32, text: *const u8, len: usize);
    #[link_name = "close"]
    fn raster_close(session: i32);
}

thread_local! {
    static RASTER_ERROR: RefCell<Option<String>> = const { RefCell::new(None) };
}

struct WasmRaster {
    name: String,
    caps: Vec<String>,
}

struct WasmRasterSession {
    id: i32,
    name: String,
}

fn raster_json(s: &str) -> String {
    let mut o = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o.push('"');
    o
}

fn raster_latch(name: &str, w: u32, h: u32, n: i32, error: &[u8]) {
    let why = if n > 0 {
        String::from_utf8_lossy(&error[..(n as usize).min(error.len())]).into_owned()
    } else {
        "the callback failed".into()
    };
    RASTER_ERROR.with(|slot| {
        let mut slot = slot.borrow_mut();
        if slot.is_none() {
            *slot = Some(format!("raster-backend-failed: the raster backend {:?} failed on a {}x{} unit: {}", name, w, h, why));
        }
    });
}

fn raster_latched() -> bool {
    RASTER_ERROR.with(|slot| slot.borrow().is_some())
}

// The serial Wasm target cannot unwind: a failing call latches its message
// and every later call answers a placeholder; the export boundary
// (`raster_result`) turns the latch into the error.
impl nome_api::RasterBackend for WasmRaster {
    fn name(&self) -> &str { &self.name }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }

    fn open(&self) -> Result<Box<dyn nome_api::RasterSession>, String> {
        let mut id = 0i32;
        let mut error = [0u8; 1024];
        let n = unsafe { raster_open(&mut id, error.as_mut_ptr(), error.len()) };
        if n != 0 {
            raster_latch(&self.name, 0, 0, n, &error);
            id = -1;
        }
        Ok(Box::new(WasmRasterSession { id, name: self.name.clone() }))
    }
}

impl nome_api::RasterSession for WasmRasterSession {
    fn define(&self, r: &nome_api::RasterResource) -> Result<(), String> {
        if self.id < 0 || raster_latched() { return Ok(()); }
        let head = format!("{{\"id\":\"{}\",\"kind\":{},\"width\":{},\"height\":{},\"flags\":{}}}",
                           r.id, raster_json(&r.kind), r.width, r.height, r.flags);
        let mut error = [0u8; 1024];
        let n = unsafe { raster_define(self.id, head.as_ptr(), head.len(), r.data.as_ptr(), r.data.len(),
                                error.as_mut_ptr(), error.len()) };
        if n != 0 { raster_latch(&self.name, r.width, r.height, n, &error); }
        Ok(())
    }

    fn render(&self, u: &nome_api::RasterUnit, dst: &mut [u8]) -> Result<(), String> {
        if self.id < 0 || raster_latched() { return Ok(()); }
        let damage = match &u.damage {
            None => "null".to_string(),
            Some(d) => format!("{{\"previous\":\"{}\",\"regions\":[{}]}}", d.previous,
                d.regions.iter().map(|r| format!("[{},{},{},{}]", r.x0, r.y0, r.x1, r.y1)).collect::<Vec<_>>().join(",")),
        };
        let f = &u.format;
        let head = format!(
            "{{\"kind\":{},\"index\":{},\"width\":{},\"height\":{},\"dpi\":{},\"format\":{{\"sample\":{},\"alpha\":{},\"primaries\":{},\"transfer\":{},\"referenceWhite\":{},\"compositing\":{}}},\"surface\":\"{}\",\"frame\":\"{}\",\"damage\":{}}}",
            raster_json(&u.kind), u.index, u.width, u.height, u.dpi, raster_json(&f.sample), raster_json(&f.alpha),
            raster_json(&f.primaries), raster_json(&f.transfer), f.reference_white, raster_json(&f.compositing),
            u.surface, u.frame, damage);
        let mut error = [0u8; 1024];
        let n = unsafe { raster_draw(self.id, head.as_ptr(), head.len(), u.tape.as_ptr(), u.tape.len(),
                              dst.as_mut_ptr(), dst.len(), error.as_mut_ptr(), error.len()) };
        if n != 0 { raster_latch(&self.name, u.width, u.height, n, &error); }
        Ok(())
    }

    fn notice(&self, line: &str) {
        if self.id >= 0 && !raster_latched() {
            unsafe { raster_notice(self.id, line.as_ptr(), line.len()) }
        }
    }

    fn close(&self) {
        if self.id >= 0 { unsafe { raster_close(self.id) } }
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_raster_backend(cfg: i32, id: i32,
    name: *const u8, name_len: i32, caps: *const u8, caps_len: i32) -> i32 {
    CONFIGS.with(|configs| {
        let mut configs = configs.borrow_mut();
        let Some(config) = configs.get_mut(cfg as usize) else { return -1 };
        if id < 0 {
            config.raster_backend(None);
            config.executor(module_executor());
        } else {
            let name = text(name, name_len);
            let caps = text(caps, caps_len).split_whitespace().map(str::to_owned).collect();
            config.raster_backend(Some(std::sync::Arc::new(WasmRaster { name, caps })));
            // The functions belong to the leader's JavaScript realm.
            config.executor(None);
        }
        0
    })
}

fn raster_result(render: impl FnOnce() -> Result<Vec<u8>, nome_api::Error>) -> i32 {
    RASTER_ERROR.with(|slot| slot.borrow_mut().take());
    let result = render();
    if let Some(message) = RASTER_ERROR.with(|slot| slot.borrow_mut().take()) {
        return -2 - said(message);
    }
    let bytes = ok(result);
    let len = bytes.len() as i32;
    RESULT.with(|r| *r.borrow_mut() = bytes);
    len
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_setting(cfg: i32, np: *const u8, nn: i32,
                                             vp: *const u8, vn: i32) {
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            ok(k.setting(&text(np, nn), &text(vp, vn)));
        }
    });
}

/// The press's ICC profile (B13): PDF/X's output intent and the CMYK sRGB converts to.
#[no_mangle]
pub unsafe extern "C" fn nome_config_output_intent(cfg: i32, dp: *const u8, dn: i32) {
    let data = bytes(dp, dn);
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            ok(k.output_intent(&data));
        }
    });
}

/// A file the PDF carries (D1300).
#[no_mangle]
pub unsafe extern "C" fn nome_config_attach(cfg: i32, np: *const u8, nn: i32, dp: *const u8, dn: i32,
                                            mp: *const u8, mn: i32, rp: *const u8, rn: i32,
                                            sp: *const u8, sn: i32, op: *const u8, on: i32) {
    let data = bytes(dp, dn);
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            ok(k.attach(&text(np, nn), &data, &text(mp, mn), &text(rp, rn), &text(sp, sn), &text(op, on)));
        }
    });
}

// THE RANDOM SOURCE THIS TARGET LACKS (B22; SPEC 7.2's encryption): the
// embedder's CSPRNG bytes, eight a seed, replacing what was left. The JS SDK
// supplies `crypto.getRandomValues` bytes before every emission.
#[no_mangle]
pub unsafe extern "C" fn nome_entropy(p: *const u8, n: i32) {
    let supplied = bytes(p, n);
    ENTROPY.with(|e| { let mut e = e.borrow_mut(); e.1.clear(); e.1.extend_from_slice(&supplied); });
}

// A fixed seed for tests, as `Config::fixed_entropy` is natively (`on` 0 lifts
// it): the seed is `hi << 32 | lo`, its eight bytes repeated.
#[no_mangle]
pub extern "C" fn nome_entropy_fixed(lo: i32, hi: i32, on: i32) {
    let seed = ((hi as i64) << 32) | (lo as u32 as i64);
    ENTROPY.with(|e| e.borrow_mut().0 = if on != 0 { Some(seed) } else { None });
}

// A hyphenation dictionary for a language tag (B15; SPEC 5.3), from its bytes in
// `format` (`tex`, `pat` or `dic`). Parsed and packed by kin here: answers the
// length of the refusal's words in the result buffer, or 0 when registered.
#[no_mangle]
pub unsafe extern "C" fn nome_config_hyphenation(cfg: i32, tp: *const u8, tn: i32, fp: *const u8, fln: i32,
                                                 dp: *const u8, dn: i32) -> i32 {
    let data = bytes(dp, dn);
    let outcome = CONFIGS.with(|c| match c.borrow_mut().get_mut(cfg as usize) {
        Some(k) => k.hyphenation(&text(tp, tn), &text(fp, fln), &data),
        None => Err(nome_api::Error::config("nome: no such config")),
    });
    match outcome {
        Ok(()) => 0,
        Err(words) => said(words.message().to_string()),
    }
}

// A segmentation dictionary for a language tag (B14/B15; SPEC 5.3): ICU's word
// list (`format` `icu`) for Thai, Lao, Khmer or Myanmar. Packed by kin here:
// answers the length of the refusal's words in the result buffer, or 0 when
// registered.
#[no_mangle]
pub unsafe extern "C" fn nome_config_segmentation(cfg: i32, tp: *const u8, tn: i32, fp: *const u8, fln: i32,
                                                  dp: *const u8, dn: i32) -> i32 {
    let data = bytes(dp, dn);
    let outcome = CONFIGS.with(|c| match c.borrow_mut().get_mut(cfg as usize) {
        Some(k) => k.segmentation(&text(tp, tn), &text(fp, fln), &data),
        None => Err(nome_api::Error::config("nome: no such config")),
    });
    match outcome {
        Ok(()) => 0,
        Err(words) => said(words.message().to_string()),
    }
}

// A resource pack (B15; SPEC 5.3 "Resource packs"): its dictionaries are
// registered here, all or nothing. Answers, in the result buffer, the pack's
// fonts as `name start end` lines (byte ranges of the pack, each face already
// checked) for the SDK to keep as `fontPack` keeps one, and their length; or
// minus the length of the refusal's words.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack(cfg: i32, dp: *const u8, dn: i32) -> i32 {
    let data = bytes(dp, dn);
    let outcome = CONFIGS.with(|c| match c.borrow_mut().get_mut(cfg as usize) {
        Some(k) => k.pack_dictionaries(&data),
        None => Err(nome_api::Error::config("nome: no such config")),
    });
    match outcome {
        Ok(fonts) => said(fonts.iter().map(|(n, a, b)| format!("{n} {a} {b}\n")).collect()),
        Err(words) => -said(words.message().to_string()),
    }
}

// The missing-dictionary warning of a projection (B15): the `lang` tags that
// asked `hyphens: auto` and no dictionary answered, as `pl, cy`; its length
// in the result buffer.
#[no_mangle]
pub extern "C" fn nome_projection_missing_hyphenation(projection: i32) -> i32 {
    let words = PROJECTIONS.with(|ps| match ps.borrow().get(projection as usize) {
        Some(Some((_, _, p))) => p.missing_hyphenation(),
        _ => String::new(),
    });
    said(words)
}

// The missing-word-list warning of a projection (B14/B15): the languages whose
// script the text has a run of and no segmentation dictionary answered, as
// `lo, km`; its length in the result buffer.
#[no_mangle]
pub extern "C" fn nome_projection_missing_segmentation(projection: i32) -> i32 {
    let words = PROJECTIONS.with(|ps| match ps.borrow().get(projection as usize) {
        Some(Some((_, _, p))) => p.missing_segmentation(),
        _ => String::new(),
    });
    said(words)
}

// The Prince compatibility warning of a projection (B26): with the
// `prince-compat` setting on, the Prince names its sheets use that nome does
// not map exactly, a line each; its length in the result buffer.
#[no_mangle]
pub extern "C" fn nome_projection_prince_compat(projection: i32) -> i32 {
    let words = PROJECTIONS.with(|ps| match ps.borrow().get(projection as usize) {
        Some(Some((_, _, p))) => p.prince_compat(),
        _ => String::new(),
    });
    said(words)
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_limit(cfg: i32, np: *const u8, nn: i32, value: i32) {
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            ok(k.limit(&text(np, nn), value));
        }
    });
}

#[no_mangle]
pub extern "C" fn nome_medium(inline: i32, first_room: i32, next_room: i32,
                               mode: i32, dir: i32) -> i32 {
    MEDIA.with(|ms| {
        let mut ms = ms.borrow_mut();
        let value = Some(nome_api::Medium { inline, first_room, next_room, mode, dir });
        if let Some(i) = ms.iter().position(Option::is_none) {
            ms[i] = value;
            return i as i32;
        }
        ms.push(value);
        (ms.len() - 1) as i32
    })
}

#[no_mangle]
pub extern "C" fn nome_medium_drop(h: i32) {
    MEDIA.with(|ms| {
        if let Some(slot) = ms.borrow_mut().get_mut(h as usize) { *slot = None; }
    });
}

/// Synchronous source path. Async clients expand/resolve, then call nome_emit.
#[no_mangle]
pub unsafe extern "C" fn nome_render(eng: i32, p: *const u8, n: i32, medium: i32) -> i32 {
    ENGINES.with(|es| MEDIA.with(|ms| {
        match (es.borrow().get(eng as usize), ms.borrow().get(medium as usize)) {
            (Some(e), Some(Some(m))) => {
                raster_result(|| e.render(&text(p, n), *m))
            }
            _ => -1,
        }
    }))
}

#[no_mangle]
pub extern "C" fn nome_emit(eng: i32, h: i32, medium: i32) -> i32 {
    ENGINES.with(|es| MEDIA.with(|ms| {
        match (es.borrow().get(eng as usize), ms.borrow().get(medium as usize)) {
            (Some(e), Some(Some(m))) => with(h, -1, |d| {
                let mut projection = ok(e.project(d, *m));
                raster_result(|| e.emit(&mut projection, d))
            }),
            _ => -1,
        }
    }))
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_sheet(cfg: i32, p: *const u8, len: i32,
                                           origin: i32) {
    let css = text(p, len);
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            k.sheet(&css, origin);
        }
    });
}

// AN EXPANDER'S TAG IS REGISTERED HERE AND ITS FUNCTION IS NOT, which is the one
// asymmetry this binding has and it is not optional. `xd-next` decides what is
// PENDING from the registry, and the document's own `nome:expanded` record is written
// from it too (SPEC §2.0.1) -- so the module has to know the tag and the version
// token even though the code that answers lives on the other side of the boundary.
// What it registers against the tag is a function that answers nothing, and nothing
// ever calls it: the wasm path never runs `run_fixpoint`, it steps `Driver` instead.
//
// `has_token` IS SEPARATE FROM AN EMPTY TOKEN because SPEC §2.0.1 says no token is
// itself a token value -- `expander(name, f)` and `expander(name, f, "")` are
// different registrations and a document recorded under one is stale under the other.
#[no_mangle]
pub unsafe extern "C" fn nome_config_expander(cfg: i32, np: *const u8, nn: i32,
                                              tp: *const u8, tn: i32,
                                              has_token: i32) {
    let name = text(np, nn);
    let token = text(tp, tn);
    // ANSWERS NOTHING AND IS NEVER CALLED: the wasm path steps `Driver` from the
    // other side and never runs `run_fixpoint`, so what is registered against the
    // tag only has to exist. The registry is what the module needs the tag FOR.
    fn answers_nothing(_: &mut nome_api::Context) -> nome_api::Answer {
        nome_api::Answer::default()
    }
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            k.expander(&name, answers_nothing,
                       if has_token == 1 { Some(&token) } else { None });
        }
    });
}

// THE EXPANSION PROVIDER, SPLIT THE WAY THE EXPANDERS ARE -- SPEC §2.0.2.
//
// THE LIFECYCLE IS THE MODULE'S AND THE VALUES ARE JAVASCRIPT'S, and that division is
// the specification's rather than a convenience: §2.0.2 says the ENGINE releases every
// acquisition when the run ends, newest first, including when the run ends in an error
// -- so the list and its order cannot live on the embedder's side, or an embedder that
// forgot would leak and one that threw would leak differently. What JavaScript keeps is
// the things themselves, because they are JavaScript values and because acquiring one
// may AWAIT (§2.0.3).
//
// SO `acquire` IS TWO CALLS AND ONE PATH. The SDK awaits its provider, stashes the
// value under a handle, sets `INCOMING`, and calls `nome_acquire` -- which runs the
// ordinary `Document::acquire`, so the list is built by exactly the code a blocking
// host uses. `Provider::acquire` here does not fetch anything; it hands back the `Rc`
// for the handle the SDK already has.
struct SdkProvider;

impl nome_api::Provider for SdkProvider {
    fn acquire(&self, _key: &str, _options: Option<nome_api::Thing>)
               -> Option<nome_api::Thing> {
        let h = INCOMING.with(|c| c.replace(-1));
        if h < 0 {
            return None;
        }
        Some(THINGS.with(|t| {
            t.borrow_mut()
                .entry(h)
                .or_insert_with(|| std::rc::Rc::new(h) as nome_api::Thing)
                .clone()
        }))
    }

    // AND RELEASE RECORDS RATHER THAN ACTS, for the same reason: giving a thing back
    // is the embedder's code, and the SDK runs it after this returns.
    fn release(&self, thing: nome_api::Thing) {
        if let Some(h) = thing.downcast_ref::<i32>() {
            RELEASED.with(|r| r.borrow_mut().push(*h));
            THINGS.with(|t| {
                t.borrow_mut().remove(h);
            });
        }
    }
}

#[no_mangle]
pub extern "C" fn nome_config_provider(cfg: i32) {
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            k.provider(std::rc::Rc::new(SdkProvider));
        }
    });
}

// `ctx.acquire`'s second half: the SDK has the value, this records the acquisition.
// Answers 1 when the document took it and 0 when no provider is registered.
#[no_mangle]
pub unsafe extern "C" fn nome_acquire(h: i32, handle: i32, p: *const u8,
                                      len: i32) -> i32 {
    let key = text(p, len);
    INCOMING.with(|c| c.set(handle));
    let got = with(h, false, |d| d.acquire(&key, None).is_some());
    INCOMING.with(|c| c.set(-1));
    if got { 1 } else { 0 }
}

// `ctx.release`: give one back early. A SECOND RELEASE IS A NO-OP (SPEC §2.0.2), so an
// expander that releases and is then swept at the end of the run does not see its
// provider called twice -- which is why this answers nothing and the SDK reads
// `nome_released` to learn what actually happened.
#[no_mangle]
pub extern "C" fn nome_release(h: i32, handle: i32) {
    let thing = THINGS.with(|t| t.borrow().get(&handle).cloned());
    if let Some(t) = thing {
        with(h, (), |d| d.release(&t));
    }
}

// Everything still outstanding, released -- SPEC §2.0.2's end-of-run sweep.
#[no_mangle]
pub extern "C" fn nome_release_all(h: i32) {
    with(h, (), |d| d.release_all());
}

// The handles the module has decided to give back since this was last asked, IN THE
// ORDER IT DECIDED -- newest first for the end-of-run sweep. Cleared by reading, so a
// caller cannot release one twice.
#[no_mangle]
pub extern "C" fn nome_released() -> i32 {
    let v = RELEASED.with(|r| std::mem::take(&mut *r.borrow_mut()));
    said_i32s(v)
}

#[no_mangle]
pub extern "C" fn nome_outstanding(h: i32) -> i32 {
    with(h, 0, |d| d.outstanding())
}

// A DEFERRING RESOLVER FOR A SCHEME -- SPEC §5.3's `config.resolver(scheme, ...)`
// for a host that cannot block.
//
// THE MODULE NEVER FETCHES. What it registers answers out of `SUPPLIED` and, on a
// miss, records the URL in `WANTED` and answers `Deferred` -- SPEC §5.3 rule 8, the
// one outcome that may be asked again and the one the cache does not keep. The SDK
// then reads `WANTED`, fetches (awaiting, which is the whole point), supplies the
// bytes and resolves again. The loop ends when nothing more is wanted.
//
// AND THIS IS WHY RULE 8 HAD TO EXIST rather than the resolver simply answering
// `Absent`: absence is final, and a position marked loaded-but-empty is a position
// no later round can fill. "Not yet" is the only answer that leaves the walk able to
// come back.
// An optional font pack's face joins the config's `nome-font:` catalogue (B9).
// ONLY THE CATALOGUE ENTRY: the bytes arrive through the SDK's deferred
// resolver when a document's font-family list reaches the face, and the
// module checks them against the pinned length and CRC-32 as they come in.
// Answers the catalogue face id, or -1 for a name that is not a pack.
#[no_mangle]
pub unsafe extern "C" fn nome_config_font_pack(cfg: i32, p: *const u8, len: i32) -> i32 {
    let pack = text(p, len);
    CONFIGS.with(|c| match c.borrow_mut().get_mut(cfg as usize) {
        Some(k) => k.font_pack_face(&pack),
        None => -1,
    })
}

// The catalogue face id a `nome-font:` URL names, or -1.
#[no_mangle]
pub unsafe extern "C" fn nome_font_id(p: *const u8, len: i32) -> i32 {
    nome::bundledfonts::bf_id(text(p, len).as_bytes())
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_resolver(cfg: i32, p: *const u8, len: i32) {
    let scheme = text(p, len);
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            k.resolver(&scheme, deferred_resource);
        }
    });
}

fn deferred_resource(u: &str) -> resources::Outcome {
    let font = nome::bundledfonts::bf_id(u.as_bytes());
    if font >= 0 {
        if let Some(bytes) = BUNDLED.with(|b| b.borrow().get(&font).cloned()) {
            return resources::Outcome::Found(bytes);
        }
    }
    let h = RESOLVING.with(|c| c.get());
    let key = (h, u.to_string());
    let have = SUPPLIED.with(|s| s.borrow().get(&key).cloned());
    if font >= 0 {
        if let Some(resources::Outcome::Found(ref bytes)) = have {
            if nome::bundledfonts::bf_check(font, bytes) != 1 {
                panic!("bundled-font-integrity");
            }
            BUNDLED.with(|b| b.borrow_mut().insert(font, bytes.clone()));
        } else if h == -1 {
            // A synchronous call cannot fetch an asset; callers must resolve first.
            panic!("bundled-fonts-require-resolve");
        }
    }
    match have {
        Some(outcome) => outcome,
        // VT6: A MEDIA SOURCE WHILE A PLAN OPENS THEM. Only the media setup
        // fetches while a batch or a sequence is planned, and what it fetches
        // goes to the shim decoder, which reads the SDK's answer by URL and
        // never the bytes: so the bytes never enter this memory, a load the
        // SDK found failing answers as it did, and one not yet tried answers
        // found-and-empty, for the shim to ask the SDK about (`media_open`).
        None if MEDIA_PLANNING.with(|c| c.get()) =>
            MEDIA_TABLES.with(|t| t.borrow().get(&h).and_then(|m| m.failed.get(u).cloned()))
                .unwrap_or(resources::Outcome::Found(Vec::new())),
        // Missing is final; deferred URLs are requested again next round.
        None => {
            WANTED.with(|w| {
                let mut w = w.borrow_mut();
                let v = w.entry(h).or_insert_with(Vec::new);
                if !v.iter().any(|x| x == u) {
                    v.push(u.to_string());
                }
            });
            resources::Outcome::Deferred
        }
    }
}

// The URLs the last round wanted and could not have, newline-separated, AND THE LIST
// IS CLEARED: a round's wants are that round's, and a caller that saw them twice
// would fetch them twice.
#[no_mangle]
pub extern "C" fn nome_wanted(h: i32) -> i32 {
    let urls = WANTED.with(|w| w.borrow_mut().remove(&h).unwrap_or_default());
    said(urls.join("\n"))
}

// Bytes for a URL. The SDK owns the fetch and the module owns the copy.
#[no_mangle]
pub unsafe extern "C" fn nome_supply(h: i32, up: *const u8, ulen: i32,
                                     bp: *const u8, blen: i32) {
    let url = text(up, ulen);
    let b = bytes(bp, blen);
    SUPPLIED.with(|s| {
        s.borrow_mut().insert((h, url), resources::Outcome::Found(b));
    });
}

// AND A URL THAT IS NOT THERE, said so explicitly. Without this a resolver the SDK
// knows cannot answer would be asked for ever -- the round would want it, the fetch
// would fail, nothing would be supplied, and the next round would want it again. An
// empty supply is what makes "I looked and there is nothing" expressible, and it is
// what SPEC §5.3's `Absent` means: final.
#[no_mangle]
pub unsafe extern "C" fn nome_supply_absent(h: i32, up: *const u8, ulen: i32) {
    let url = text(up, ulen);
    SUPPLIED.with(|s| {
        s.borrow_mut().insert((h, url), resources::Outcome::Absent);
    });
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_base(cfg: i32, p: *const u8, len: i32) {
    let url = text(p, len);
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
            k.base_url = url;
        }
    });
}

// --- the engine and the document ---------------------------------------------

// The module's Entropy port (D1415): the fixed seed's bytes, or the next bytes of
// the pool; short of either, `entropy-unavailable`.
fn embedder_entropy(b: &mut [u8]) -> Result<(), String> {
    ENTROPY.with(|e| {
        let mut e = e.borrow_mut();
        if let Some(seed) = e.0 {
            let w = seed.to_le_bytes();
            for (i, x) in b.iter_mut().enumerate() { *x = w[i % 8]; }
            return Ok(());
        }
        if e.1.len() < b.len() {
            return Err("this module was given no random bytes; the JavaScript SDK supplies crypto.getRandomValues, a raw embedder calls nome_entropy before emitting".to_string());
        }
        b.copy_from_slice(&e.1[..b.len()]);
        e.1.drain(..b.len());
        Ok(())
    })
}

// An engine with the default config, which is the one an embedder gets before it
// configures anything.
#[no_mangle]
pub extern "C" fn nome_engine() -> i32 {
    let mut cfg = nome_api::Config::new();
    cfg.resolver("nome-font",deferred_resource);
    cfg.entropy(embedder_entropy);
    cfg.executor(module_executor());
    ENGINES.with(|e| {
        let mut e = e.borrow_mut();
        e.push(nome_api::Engine::new(&cfg));
        (e.len() - 1) as i32
    })
}

// AND AN ENGINE IS BUILT FROM A CONFIG ONCE, which is the other four hosts' rule:
// `Engine::new` reads the config, and a later change to that config does not reach
// an engine already built from it.
#[no_mangle]
pub extern "C" fn nome_engine_from(cfg: i32) -> i32 {
    let made = CONFIGS.with(|c| {
        c.borrow().get(cfg as usize).map(nome_api::Engine::new)
    });
    match made {
        None => -1,
        Some(engine) => ENGINES.with(|e| {
            let mut e = e.borrow_mut();
            e.push(engine);
            (e.len() - 1) as i32
        }),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_expand(eng: i32, p: *const u8, len: i32) -> i32 {
    let src = text(p, len);
    let d = ENGINES.with(|e| {
        let e = e.borrow();
        match e.get(eng as usize) {
            None => None,
            Some(engine) => Some(ok(engine.expand(&src))),
        }
    });
    match d {
        None => -1,
        Some(doc) => DOCS.with(|ds| {
            let mut ds = ds.borrow_mut();
            ds.push(Some(doc));
            (ds.len() - 1) as i32
        }),
    }
}

// --- the expansion loop ------------------------------------------------------
//
// SPEC §2.0.3's WHOLE POINT, and the reason this binding exists at all: `acquire`
// fetches and `ctx.resource` reads a file, both asynchronous in every language an
// embedder is likely to use, and the kin core is pure and synchronous. On Rust, Go,
// Java and C# the host blocks on its own future and the core never knows. JavaScript
// CANNOT BLOCK ON A PROMISE, so the loop has to belong to the caller.
//
// SO THE MODULE IS STEPPED AND NOT CALLED BACK INTO. The alternative -- a wasm
// IMPORT the SDK supplies, which the module calls when it wants an expansion -- puts
// kin on the stack while JavaScript needs to await, which is exactly the thing that
// cannot be done. `nome_parse`, then `nome_driver_next` / `nome_driver_apply` until
// it answers a negative number, then `nome_settle`: kin owns the ORDER, the cycle
// check and the two counters, and the SDK owns the stack. What it awaits between the
// two calls is its own business and the module is not running while it does.
//
// AND IT IS THE SAME MACHINE `Engine::expand` RUNS, not a second copy: `Driver` is
// the Rust host's own type and `run_fixpoint` steps it too. A wasm path with its own
// loop would be a second ordering to get wrong.

#[no_mangle]
pub unsafe extern "C" fn nome_parse(eng: i32, p: *const u8, len: i32) -> i32 {
    let src = text(p, len);
    let d = ENGINES.with(|e| {
        e.borrow().get(eng as usize).map(|engine| ok(engine.parse(&src)))
    });
    match d {
        None => -1,
        Some(doc) => DOCS.with(|ds| {
            let mut ds = ds.borrow_mut();
            ds.push(Some(doc));
            (ds.len() - 1) as i32
        }),
    }
}

// --- the built DOM, the document input (D1467) --------------------------------
//
// A tree is a handle like everything else here. A REFUSAL IS NOT A PANIC: a panic
// in this target is an abort that leaves the module unusable, and a duplicate
// attribute is an embedder's ordinary mistake. So a refusing call answers -1 and
// keeps the builder's sentence for `nome_tree_error`, which the SDK throws.
// `nome_parse_tree` is `nome_parse` for a built tree: the SDK runs the expansion
// loop and `nome_settle` after it.

thread_local! {
    static TREES: RefCell<Vec<Option<nome_api::TreeBuilder>>> = RefCell::new(Vec::new());
    static TREE_ERROR: RefCell<String> = RefCell::new(String::new());
}

fn tree_refused(why: String) -> i32 {
    TREE_ERROR.with(|e| *e.borrow_mut() = why);
    -1
}

fn with_tree(t: i32, f: impl FnOnce(&mut nome_api::TreeBuilder) -> i32) -> i32 {
    let r = TREES.with(|ts| {
        let mut ts = ts.borrow_mut();
        ts.get_mut(t as usize).and_then(|x| x.as_mut()).map(f)
    });
    match r {
        Some(v) => v,
        None => tree_refused("nome: this tree has been expanded; build another".to_string()),
    }
}

fn refused<T>(r: Result<T, nome_api::TreeError>, ok: impl FnOnce(T) -> i32) -> i32 {
    match r {
        Ok(v) => ok(v),
        Err(e) => tree_refused(e.to_string()),
    }
}

// The last refusal's sentence, into the result buffer.
#[no_mangle]
pub extern "C" fn nome_tree_error() -> i32 {
    said(TREE_ERROR.with(|e| e.borrow().clone()))
}

#[no_mangle]
pub extern "C" fn nome_tree_new(xml: i32) -> i32 {
    TREES.with(|ts| {
        let mut ts = ts.borrow_mut();
        ts.push(Some(nome_api::TreeBuilder::new(xml != 0)));
        (ts.len() - 1) as i32
    })
}

#[no_mangle]
pub extern "C" fn nome_tree_drop(t: i32) {
    TREES.with(|ts| if let Some(x) = ts.borrow_mut().get_mut(t as usize) { *x = None; });
}

#[no_mangle]
pub extern "C" fn nome_tree_document(t: i32) -> i32 { with_tree(t, |tree| tree.document()) }

#[no_mangle]
pub unsafe extern "C" fn nome_tree_element(t: i32, nsp: *const u8, nsn: i32, np: *const u8, nn: i32) -> i32 {
    let (ns, name) = (text(nsp, nsn), text(np, nn));
    with_tree(t, |tree| refused(tree.element(&ns, &name), |n| n))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_attr(t: i32, el: i32, nsp: *const u8, nsn: i32, np: *const u8, nn: i32,
                                        vp: *const u8, vn: i32) -> i32 {
    let (ns, name, value) = (text(nsp, nsn), text(np, nn), text(vp, vn));
    with_tree(t, |tree| refused(tree.attr(el, &ns, &name, &value), |_| 0))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_text(t: i32, p: *const u8, n: i32) -> i32 {
    let data = text(p, n);
    with_tree(t, |tree| tree.text(&data))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_comment(t: i32, p: *const u8, n: i32) -> i32 {
    let data = text(p, n);
    with_tree(t, |tree| tree.comment(&data))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_pi(t: i32, tp: *const u8, tn: i32, dp: *const u8, dn: i32) -> i32 {
    let (target, data) = (text(tp, tn), text(dp, dn));
    with_tree(t, |tree| refused(tree.processing_instruction(&target, &data), |n| n))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_doctype(t: i32, np: *const u8, nn: i32, pp: *const u8, pn: i32,
                                           sp: *const u8, sn: i32) -> i32 {
    let (name, public_id, system_id) = (text(np, nn), text(pp, pn), text(sp, sn));
    with_tree(t, |tree| tree.doctype(&name, &public_id, &system_id))
}

#[no_mangle]
pub extern "C" fn nome_tree_append(t: i32, parent: i32, child: i32) -> i32 {
    with_tree(t, |tree| refused(tree.append(parent, child), |_| 0))
}

// THE XHTML COMPILER (D1468): the document's bytes into a tree handle, or -1
// with the line, column and reason for `nome_tree_error`. Absent from a module
// built with `--cfg feature="noxhtml"`; the SDK then says so. D1534: compiled
// for engine `eng` (`Engine::compile`, D1499), so its config's `entities` limit
// and every other bound a compile reaches are in force; -1 with no such engine.
#[cfg(not(feature = "noxhtml"))]
#[no_mangle]
pub unsafe extern "C" fn nome_compile_xhtml(eng: i32, p: *const u8, n: i32) -> i32 {
    let bytes: &[u8] = if p.is_null() || n <= 0 { &[] } else { std::slice::from_raw_parts(p, n as usize) };
    let compiled = ENGINES.with(|e| e.borrow().get(eng as usize).map(|engine| engine.compile(&nome_api::XhtmlCompiler, bytes)));
    let Some(compiled) = compiled else { return tree_refused("nome: no such engine".to_string()) };
    match compiled {
        Ok(t) => TREES.with(|ts| {
            let mut ts = ts.borrow_mut();
            ts.push(Some(t));
            (ts.len() - 1) as i32
        }),
        Err(e) if e.kind() == nome_api::ErrorKind::Tree => tree_refused(e.to_string()),
        Err(e) => ok(Err(e)),
    }
}

#[no_mangle]
pub extern "C" fn nome_parse_tree(eng: i32, t: i32) -> i32 {
    let tree = TREES.with(|ts| ts.borrow_mut().get_mut(t as usize).and_then(|x| x.take()));
    let Some(tree) = tree else { return -1 };
    let d = ENGINES.with(|e| e.borrow().get(eng as usize).map(|engine| ok(engine.parse_tree(tree))));
    match d {
        None => -1,
        Some(doc) => DOCS.with(|ds| {
            let mut ds = ds.borrow_mut();
            ds.push(Some(doc));
            (ds.len() - 1) as i32
        }),
    }
}

#[no_mangle]
pub extern "C" fn nome_driver(eng: i32, h: i32) -> i32 {
    let dr = ENGINES.with(|e| {
        let e = e.borrow();
        match e.get(eng as usize) {
            None => None,
            Some(engine) => with(h, None, |d| Some(engine.driver(d))),
        }
    });
    match dr {
        None => -1,
        Some(driver) => DRIVERS.with(|ds| {
            let mut ds = ds.borrow_mut();
            ds.push(Some(driver));
            (ds.len() - 1) as i32
        }),
    }
}

// The element to expand, or a negative number: -1 for a fixpoint reached and
// `xd-cycle`'s -2 for a cycle. The SDK tells them apart because SPEC §2.0.1 makes a
// cycle a REFUSAL and a fixpoint a success, and an SDK that returned a document for
// both would hide the one error expansion has.
#[no_mangle]
pub extern "C" fn nome_driver_next(dr: i32, h: i32) -> i32 {
    with_driver(dr, -1, |driver| with(h, -1, |d| driver.next(d)))
}

#[no_mangle]
pub unsafe extern "C" fn nome_driver_apply(dr: i32, h: i32, el: i32,
                                           shp: *const u8, shn: i32,
                                           kdp: *const u8, kdn: i32,
                                           stp: *const u8, stn: i32) {
    let sh = bytes(shp, shn);
    let kd = bytes(kdp, kdn);
    let st = bytes(stp, stn);
    with_driver(dr, (), |driver| {
        with(h, (), |d| driver.apply(d, el, &sh, &kd, &st))
    });
}

// GENERATORS (BG3b, SPEC §2.0.5). The SDK owns the loop and the row source --
// a JavaScript iterator, sync or async -- and the module assembles the answer
// and charges it: `nome_gen_open` takes the frame and `nome_gen_chunk` each
// chunk, each answering the `want` hint (kin's `gr-want`) and charging the
// document's account under the engine's limits (a breach traps, as every
// limit here does, with its name); `nome_gen_apply` applies the answer;
// `nome_gen_failed` writes the `generator-failed` sentence (kin's words) for
// the SDK to throw, without trapping. The tag is registered as an expander's.
// The asynchronous client owns the iterator. Each call returns
// before the client awaits another batch or reopens the source.
#[no_mangle]
pub unsafe extern "C" fn nome_window_open(eng: i32, h: i32, el: i32, medium: i32,
    p: *const u8, n: i32, hp: *const u8, hn: i32, tp: *const u8, tn: i32, sp: *const u8, sn: i32) -> i32 {
    let frame = nome_api::Frame { head: text(hp, hn), tail: text(tp, tn), state: text(sp, sn) };
    let source = text(p, n);
    ENGINES.with(|es| MEDIA.with(|ms| {
        match (es.borrow().get(eng as usize), ms.borrow().get(medium as usize)) {
            (Some(e), Some(Some(m))) => with(h, -1, |d| d.window_open(e, el, source, *m, frame)),
            _ => -1,
        }
    }))
}

#[no_mangle]
pub unsafe extern "C" fn nome_window_feed(eng: i32, h: i32, p: *const u8, n: i32) -> i32 {
    let chunk = if n >= 0 { Some(text(p, n)) } else { None };
    ENGINES.with(|es| match es.borrow().get(eng as usize) {
        Some(e) => with(h, -1, |d| {
            RESOLVING.with(|c| c.set(h));
            let result = d.window_feed(e, chunk, n == -2);
            RESOLVING.with(|c| c.set(-1));
            result
        }),
        None => -1,
    })
}

/// After `nome_window_feed` answered -4 (the rows differ from an earlier
/// pass's, B38): the `generator-failed` sentence for the SDK to throw,
/// without trapping.
#[no_mangle]
pub extern "C" fn nome_window_failed(h: i32) -> i32 {
    let message = with(h, None, |d| d.window_failure()).map(|e| e.message().to_string()).unwrap_or_default();
    said(message)
}

#[no_mangle]
pub extern "C" fn nome_window_take(h: i32) -> i32 {
    with(h, -1, |d| {
        let file = d.window_take();
        let n = file.len() as i32;
        RESULT.with(|r| *r.borrow_mut() = file);
        n
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_gen_open(eng: i32, h: i32, el: i32, hp: *const u8, hn: i32,
                                       tp: *const u8, tn: i32, sp: *const u8, sn: i32) -> i32 {
    let (head, tail, state) = (text(hp, hn), text(tp, tn), text(sp, sn));
    ENGINES.with(|e| match e.borrow().get(eng as usize) {
        Some(engine) => with(h, -1, |d| d.generator_open(engine, el, &head, &tail, &state) as i32),
        None => -1,
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_gen_chunk(eng: i32, h: i32, el: i32, p: *const u8, n: i32) -> i32 {
    let chunk = text(p, n);
    ENGINES.with(|e| match e.borrow().get(eng as usize) {
        Some(engine) => with(h, -1, |d| d.generator_chunk(engine, el, &chunk) as i32),
        None => -1,
    })
}

#[no_mangle]
pub extern "C" fn nome_gen_apply(dr: i32, h: i32, el: i32) {
    with_driver(dr, (), |driver| {
        with(h, (), |d| {
            let (sh, st) = d.generator_answer(el).unwrap_or_default();
            let (sh, st) = if d.live(el) == 1 { (sh, st) } else { (String::new(), String::new()) };
            driver.apply(d, el, sh.as_bytes(), b"", st.as_bytes())
        })
    });
}

/// `at`: a chunk index, -1 opening, -2 closing (kin's `gr-at-open`/`gr-at-close`).
#[no_mangle]
pub unsafe extern "C" fn nome_gen_failed(h: i32, el: i32, at: i32, cp: *const u8, cn: i32) -> i32 {
    let cause = text(cp, cn);
    let tag = with(h, String::new(), |d| { d.generator_drop(el); d.tag_name(el) });
    said(nome_api::generator_failed(&tag, at, &cause).message().to_string())
}

// `ctx.expand(node)`'s one step. The SDK loops it, because `xd-force` names ONE
// element -- the outermost still waiting -- and every step it names may be an
// expander that awaits.
#[no_mangle]
pub extern "C" fn nome_driver_force(dr: i32, h: i32, node: i32) -> i32 {
    with_driver(dr, -1, |driver| with(h, -1, |d| driver.force(d, node)))
}

#[no_mangle]
pub extern "C" fn nome_driver_pending(dr: i32, h: i32, node: i32) -> i32 {
    with_driver(dr, 0, |driver| with(h, 0, |d| driver.pending(d, node)))
}

#[no_mangle]
pub extern "C" fn nome_driver_has_expander(dr: i32, h: i32, node: i32) -> i32 {
    with_driver(dr, 0, |driver| with(h, 0, |d| driver.has_expander(d, node)))
}

// The chain currently being expanded, outermost first -- what a cycle REPORT is
// made of.
#[no_mangle]
pub extern "C" fn nome_driver_path(dr: i32) -> i32 {
    with_driver(dr, 0, |driver| said_i32s(driver.path()))
}

#[no_mangle]
pub extern "C" fn nome_is_custom(h: i32, node: i32) -> i32 {
    with(h, 0, |d| d.is_custom(node))
}

#[no_mangle]
pub extern "C" fn nome_is_live(h: i32, el: i32) -> i32 {
    with(h, 0, |d| d.live(el))
}

#[no_mangle]
pub extern "C" fn nome_driver_depth(dr: i32) -> i32 {
    with_driver(dr, -1, |driver| driver.depth())
}

#[no_mangle]
pub extern "C" fn nome_driver_drop(dr: i32) {
    DRIVERS.with(|ds| {
        let mut ds = ds.borrow_mut();
        if let Some(slot) = ds.get_mut(dr as usize) {
            *slot = None;
        }
    });
}

// AND STAGE 1'S REMAINDER IS ITS OWN CALL, because the document is not cascaded until
// the fixpoint is reached: an SDK that asked a question before this would read the
// sheets the document did not have yet.
#[no_mangle]
pub extern "C" fn nome_settle(eng: i32, h: i32) {
    ENGINES.with(|e| {
        let e = e.borrow();
        if let Some(engine) = e.get(eng as usize) {
            with(h, (), |d| ok(engine.settle(d)));
        }
    });
}

fn with_driver<T>(dr: i32, absent: T,
                  f: impl FnOnce(&mut nome_api::Driver) -> T) -> T {
    DRIVERS.with(|ds| {
        let mut ds = ds.borrow_mut();
        match ds.get_mut(dr as usize) {
            Some(Some(x)) => f(x),
            _ => absent,
        }
    })
}

#[no_mangle]
pub extern "C" fn nome_drop(h: i32) {
    DOCS.with(|ds| {
        let mut ds = ds.borrow_mut();
        if let Some(slot) = ds.get_mut(h as usize) {
            *slot = None;
        }
    });
    // AND WHAT IT WAS SUPPLIED GOES WITH IT, because rule 4's cache is for the RUN
    // and the run is this document. A module that answered 93 corpus cases without
    // this would hold 93 documents' resources for as long as it lived.
    SUPPLIED.with(|s| s.borrow_mut().retain(|(k, _), _| *k != h));
    WANTED.with(|w| {
        w.borrow_mut().remove(&h);
    });
}

// A document asked one question, with the handle checked once: a handle that was
// dropped answers as an absent one and does not trap, because a trap would take the
// instance down and an embedder cannot recover from that.
fn with<T>(h: i32, absent: T, f: impl FnOnce(&mut nome_api::Document) -> T) -> T {
    DOCS.with(|ds| {
        let mut ds = ds.borrow_mut();
        match ds.get_mut(h as usize) {
            Some(Some(d)) => f(d),
            _ => absent,
        }
    })
}

// --- the resolve phase -------------------------------------------------------
//
// STAGE 2, AND A ROUND OF IT RATHER THAN THE WHOLE THING. `resolve` answers how many
// positions it FILLED; `nome_deferred` answers how many it left because the host had
// not finished. A caller loops while the second is more than nought.

#[no_mangle]
pub extern "C" fn nome_resolve(eng: i32, h: i32) -> i32 {
    // WHO IS ASKING, set before the phase runs and cleared after: a resolver is the
    // config's and knows nothing about documents, and two documents sharing one
    // supply table would answer each other's questions.
    RESOLVING.with(|c| c.set(h));
    let n = ENGINES.with(|e| {
        let e = e.borrow();
        match e.get(eng as usize) {
            None => -1,
            Some(engine) => with(h, -1, |d| ok(d.resolve(engine))),
        }
    });
    RESOLVING.with(|c| c.set(-1));
    n
}

// `ctx.resource(ref)` -- SPEC §2.0.2's fourth point, which is a correctness rule and
// not a convenience: anything an expander needs comes through the CONTEXT, "so that
// caching and determinism hold". A JavaScript expander CAN reach for `fetch` on its
// own, which is exactly why this has to exist -- an expander that did would be outside
// the cache, outside the deterministic replay and outside the acquisition lifecycle.
//
// ANSWERS A LENGTH, with two negatives: -2 is NOT YET, which means the SDK should
// fetch what the module now says it wants and ask again, and -1 is anything final --
// absent, denied, failed, no resolver, bad URL. One retry is enough because a supply
// turns "not yet" into one of the others.
#[no_mangle]
pub unsafe extern "C" fn nome_ctx_resource(eng: i32, h: i32, p: *const u8,
                                          len: i32) -> i32 {
    let reference = text(p, len);
    RESOLVING.with(|c| c.set(h));
    // THE ENGINE IS STILL CHECKED even though `resource` no longer takes one: an
    // `eng` the SDK made up should answer nothing rather than reach the document.
    let ok = ENGINES.with(|e| e.borrow().get(eng as usize).is_some());
    let out = if ok {
        with(h, None, |d| Some(d.resource(&reference)))
    } else {
        None
    };
    RESOLVING.with(|c| c.set(-1));
    match out {
        Some(resources::Outcome::Found(b)) => {
            let n = b.len() as i32;
            RESULT.with(|r| *r.borrow_mut() = b);
            n
        }
        Some(resources::Outcome::Deferred) => -2,
        _ => -1,
    }
}

// The document's running total of resource bytes. AN i32 BECAUSE THAT IS WHAT A WASM
// EXPORT ANSWERS, and the total is bounded by SPEC §5.5 well below two billion -- a
// document that had charged more than that would have breached long before.
#[no_mangle]
pub extern "C" fn nome_resource_bytes(h: i32) -> i32 {
    with(h, 0, |d| d.resource_bytes().min(i32::MAX as i64) as i32)
}

#[no_mangle]
pub extern "C" fn nome_deferred(h: i32) -> i32 {
    with(h, 0, |d| d.deferred())
}

#[no_mangle]
pub extern "C" fn nome_elements(h: i32) -> i32 {
    with(h, 0, |d| said_i32s(d.elements()))
}

#[no_mangle]
pub extern "C" fn nome_document_element(h: i32) -> i32 {
    with(h, -1, |d| d.document_element())
}

#[no_mangle]
pub extern "C" fn nome_quirks(h: i32) -> i32 {
    with(h, 0, |d| if d.quirks() { 1 } else { 0 })
}

#[no_mangle]
pub extern "C" fn nome_tag_name(h: i32, el: i32) -> i32 {
    with(h, 0, |d| said(d.tag_name(el)))
}

#[no_mangle]
pub extern "C" fn nome_child_text(h: i32, el: i32) -> i32 {
    with(h, 0, |d| said(d.child_text(el)))
}

#[no_mangle]
pub extern "C" fn nome_shadow_root(h: i32, el: i32) -> i32 {
    with(h, -1, |d| d.shadow_root(el))
}

#[no_mangle]
pub extern "C" fn nome_shadow_text(h: i32, el: i32) -> i32 {
    with(h, 0, |d| said(d.shadow_text(el)))
}

#[no_mangle]
pub extern "C" fn nome_expanded(h: i32, el: i32) -> i32 {
    with(h, 0, |d| d.expanded(el))
}

#[no_mangle]
pub extern "C" fn nome_expanded_state(h: i32, el: i32) -> i32 {
    with(h, 0, |d| said(d.expanded_state(el)))
}

// The lazy-expansion diagnostic (BG2a, D1642): a line per shadow host the engine
// expanded -- tag, node number, `lazy` or `eager` and the reason. Asked after
// `nome_resolve`.
#[no_mangle]
pub extern "C" fn nome_lazy_eligibility(eng: i32, h: i32) -> i32 {
    ENGINES.with(|e| {
        let e = e.borrow();
        match e.get(eng as usize) {
            None => 0,
            Some(engine) => with(h, 0, |d| said(d.lazy_eligibility(engine))),
        }
    })
}

// `ctx.expand`/`ctx.state` from `requester` naming `target` (BG2a, D1642): the SDK
// owns those two, so it says so, and the hosts whose shadow tree the target is in
// and the requester is not are recorded as reached into.
#[no_mangle]
pub extern "C" fn nome_note_reach(h: i32, requester: i32, target: i32) {
    with(h, (), |d| d.note_reach(requester, target))
}

#[no_mangle]
pub extern "C" fn nome_registry_comment(h: i32) -> i32 {
    with(h, 0, |d| said(d.registry_comment()))
}

#[no_mangle]
pub unsafe extern "C" fn nome_attr(h: i32, el: i32, p: *const u8,
                                   len: i32) -> i32 {
    let name = text(p, len);
    with(h, 0, |d| said(d.attr(el, &name)))
}

#[no_mangle]
pub unsafe extern "C" fn nome_value(h: i32, el: i32, p: *const u8,
                                    len: i32) -> i32 {
    let prop = text(p, len);
    with(h, 0, |d| said(d.value(el, &prop)))
}

// Stock policy arenas live across awaited SDK I/O; the SDK releases every handle.
thread_local! {
    static STOCK: RefCell<Vec<Option<crate::port::Cells>>> = RefCell::new(Vec::new());
}
#[no_mangle]
pub unsafe extern "C" fn nome_stock_init(up:*const u8,un:i32,rp:*const u8,rn:i32,ap:*const u8,an:i32,ep:*const u8,en:i32,max:i32,timeout:i32,redirects:i32,deny:i32,files:i32)->i32 {
    let mut state=crate::port::Cells::new();
    crate::nome::resolverpolicy::sp_init(&mut state,&bytes(up,un),&bytes(rp,rn),&bytes(ap,an),&bytes(ep,en),max,timeout,redirects,deny,files);
    STOCK.with(|s| {let mut s=s.borrow_mut();if let Some(h)=s.iter().position(Option::is_none) {s[h]=Some(state);h as i32}else{s.push(Some(state));(s.len()-1) as i32}})
}
#[no_mangle]
pub extern "C" fn nome_stock_cell(h:i32,slot:i32)->i32 {STOCK.with(|s| crate::port::cells_at(s.borrow()[h as usize].as_ref().unwrap(),slot))}
#[no_mangle]
pub extern "C" fn nome_stock_text(h:i32,slot:i32)->i32 {
    let mut out=Vec::new();STOCK.with(|s| crate::nome::resolverpolicy::sp_text(s.borrow_mut()[h as usize].as_mut().unwrap(),slot,&mut out));
    let n=out.len() as i32;RESULT.with(|r|*r.borrow_mut()=out);n
}
#[no_mangle]
pub unsafe extern "C" fn nome_stock_apply(h:i32,status:i32,p:*const u8,n:i32,size:i32,http:i32) {
    let reply=bytes(p,n);STOCK.with(|s| {let mut s=s.borrow_mut();let state=s[h as usize].as_mut().unwrap();
        if http==1 {crate::nome::resolverpolicy::sp_http(state,status,&reply,size);}else{crate::nome::resolverpolicy::sp_apply(state,status,&reply,size);}});
}
#[no_mangle]
pub extern "C" fn nome_stock_message(h:i32)->i32 {
    let reason=nome_stock_cell(h,2);let mut out=Vec::new();crate::nome::resolverpolicy::sp_message(reason,&mut out);
    let n=out.len() as i32;RESULT.with(|r|*r.borrow_mut()=out);n
}
#[no_mangle]
pub extern "C" fn nome_stock_drop(h:i32) {STOCK.with(|s|s.borrow_mut()[h as usize]=None);}
#[no_mangle]
pub extern "C" fn nome_stock_default(kind:i32)->i32 {crate::nome::resolverpolicy::sp_default(kind)}
#[no_mangle]
pub unsafe extern "C" fn nome_supply_outcome(h:i32,up:*const u8,un:i32,kind:i32,mp:*const u8,mn:i32) {
    let outcome=if kind==2 {resources::Outcome::Denied(text(mp,mn))}else{resources::Outcome::Failed(text(mp,mn))};
    SUPPLIED.with(|s|s.borrow_mut().insert((h,text(up,un)),outcome));
}

/// Host monotonic time at a completed public stage boundary, in nanoseconds.
#[no_mangle]
pub extern "C" fn nome_stage_check(eng:i32,elapsed:i64) {
    // D1499: the stage-ms limit is the ENGINE's, in force for its calls (D1495), not whatever the thread holds.
    ENGINES.with(|es| if let Some(e)=es.borrow().get(eng as usize) {e.check_stage(elapsed);});
}

/// Split stages let a Wasm embedder check its own clock between
/// projection and emission. Existing fused convenience calls remain available.
#[no_mangle]
pub extern "C" fn nome_project(eng:i32,doc:i32,medium:i32)->i32 {
 ENGINES.with(|es| MEDIA.with(|ms| {
  match (es.borrow().get(eng as usize),ms.borrow().get(medium as usize)) {
   (Some(e),Some(Some(m)))=>with(doc,-1,|d|{
    // R1: a pending bundled face layout asks for is WANTED by this document,
    // as in a resolve round; the SDK supplies it and projects again.
    RESOLVING.with(|c| c.set(doc));
    let projection=ok(e.project(d,*m));
    RESOLVING.with(|c| c.set(-1));
    PROJECTIONS.with(|ps|{let mut ps=ps.borrow_mut();let value=Some((eng,doc,projection));
     if let Some(i)=ps.iter().position(Option::is_none){ps[i]=value;i as i32}else{ps.push(value);(ps.len()-1) as i32}})
   }),_=>-1,
  }
 }))
}
#[no_mangle]
pub extern "C" fn nome_emit_projected(eng:i32,doc:i32,projection:i32)->i32 {
 ENGINES.with(|es|PROJECTIONS.with(|ps|{
  match (es.borrow().get(eng as usize),ps.borrow_mut().get_mut(projection as usize)) {
   (Some(e),Some(Some((owner,source,p)))) if *owner==eng && *source==doc =>with(doc,-1,|d|{
    RESOLVING.with(|c| c.set(doc));
    let n = raster_result(|| e.emit(p,d));
    RESOLVING.with(|c| c.set(-1));
    n
   }),_=>-1,
  }
 }))
}
#[no_mangle]
pub extern "C" fn nome_projection_drop(projection:i32) {
 PROJECTIONS.with(|ps|{if let Some(p)=ps.borrow_mut().get_mut(projection as usize){*p=None;}});
}

// --- pack requests (B15, D1462) ------------------------------------------------
//
// THE SDK'S `Packs` IS JAVASCRIPT -- the hook, the fetcher and the cache are
// asynchronous I/O -- and what it decides with is kin's, reached here: the
// requests a projection's warnings come to, the action a hook's answer comes
// to, which URLs a fetcher may use, the integrity verdict and the notes.

// A copy of a config, to register what a render's packs obtained on.
#[no_mangle]
pub extern "C" fn nome_config_clone(cfg: i32) -> i32 {
    CONFIGS.with(|c| {
        let mut c = c.borrow_mut();
        match c.get(cfg as usize).cloned() {
            Some(k) => { c.push(k); (c.len() - 1) as i32 }
            None => -1,
        }
    })
}

// The requests a projection's warnings come to (`pq-requests`), one a line;
// `have` the ids already registered, `cat` a catalogue (empty: nome's).
#[no_mangle]
pub unsafe extern "C" fn nome_pack_requests(projection: i32, hp: *const u8, hn: i32, cp: *const u8, cn: i32,
                                            mp: *const u8, mn: i32, replace: i32) -> i32 {
    let (hyph, seg, glyphs) = PROJECTIONS.with(|ps| match ps.borrow().get(projection as usize) {
        Some(Some((_, _, p))) => (p.missing_hyphenation(), p.missing_segmentation(), p.missing_glyph_wants()),
        _ => (String::new(), String::new(), String::new()),
    });
    let mut cat = bytes(cp, cn);
    if cat.is_empty() { nome::packreq::pq_builtin(&mut cat); }
    let mut out = Vec::new();
    nome::packreq::pq_requests(hyph.as_bytes(), seg.as_bytes(), glyphs.as_bytes(), &bytes(hp, hn), &cat,
                               &bytes(mp, mn), replace, &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

// D1473: a required `Packs`'s error from the failed requests' notes, one a
// line (`pq-required`); "" when there are none.
#[no_mangle]
pub unsafe extern "C" fn nome_pack_required(np: *const u8, nn: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_required(&bytes(np, nn), &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

#[no_mangle]
pub extern "C" fn nome_pack_action(present: i32, mode: i32, hooked: i32, answer: i32, fetcher: i32) -> i32 {
    nome::packreq::pq_action(present, mode, hooked, answer, fetcher)
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_url_ok(p: *const u8, n: i32) -> i32 {
    nome::packreq::pq_url_ok(&bytes(p, n))
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_verify(dp: *const u8, dn: i32, size: i32, sp: *const u8, sn: i32) -> i32 {
    nome::packreq::pq_verify(&bytes(dp, dn), size, &bytes(sp, sn))
}

/// D1478: the cache's memo (`pq-memo`), whether one vouches for a file of this
/// size and time (`pq-memo-trusted`), and which files a cache over its limit
/// evicts (`pq-evict`); the JS SDK's `Packs` does the cache's I/O.
#[no_mangle]
pub extern "C" fn nome_pack_memo(size: i64, mtime: i64) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_memo(size, mtime, &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_memo_trusted(mp: *const u8, mn: i32, size: i64, mtime: i64, pinned: i32) -> i32 {
    nome::packreq::pq_memo_trusted(&bytes(mp, mn), size, mtime, pinned)
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_evict(lp: *const u8, ln: i32, limit: i64, kp: *const u8, kn: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_evict(&bytes(lp, ln), limit, &bytes(kp, kn), &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

/// D1483: the status table (`pq-status-record`, `pq-status-report`); the JS
/// SDK's `Packs` holds the text.
#[no_mangle]
pub unsafe extern "C" fn nome_pack_status_record(tp: *const u8, tn: i32, pp: *const u8, pn: i32, state: i32, done: i64, total: i64,
                                                 mp: *const u8, mn: i32, rp: *const u8, rn: i32, sp: *const u8, sn: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_status_record(&bytes(tp, tn), &bytes(pp, pn), state, done, total, &bytes(mp, mn), &bytes(rp, rn), &bytes(sp, sn), &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_report(tp: *const u8, tn: i32, json: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_status_report(&bytes(tp, tn), json, &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

/// D1488: the press profile request a config's job makes (`pq-press-requests`;
/// an empty catalogue is nome's), and registering what a `Packs` got for it on
/// a config (`jb-intent-pack`).
#[no_mangle]
pub unsafe extern "C" fn nome_pack_press_requests(cfg: i32, cp: *const u8, cn: i32, mp: *const u8, mn: i32, replace: i32) -> i32 {
    let (cat, mirrors) = (bytes(cp, cn), bytes(mp, mn));
    let out = CONFIGS.with(|c| c.borrow().get(cfg as usize).map(|k| k.pack_press_requests(&cat, &mirrors, replace == 1)).unwrap_or_default());
    said(String::from_utf8_lossy(&out).into_owned())
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_intent_pack(cfg: i32, dp: *const u8, dn: i32, tp: *const u8, tn: i32, ip: *const u8, in_: i32) {
    let (data, cond, info) = (bytes(dp, dn), text(tp, tn), text(ip, in_));
    CONFIGS.with(|c| {
        if let Some(k) = c.borrow_mut().get_mut(cfg as usize) { k.output_intent_pack(&data, &cond, &info); }
    });
}

/// D1488: what a source gave, as a pack's bytes (`pq-unpack`): -CODE for a
/// refusal; else the entry's length, the entry in the result buffer (0: the
/// bytes themselves are the pack's).
#[no_mangle]
pub unsafe extern "C" fn nome_pack_unpack(dp: *const u8, dn: i32, cp: *const u8, cn: i32, pp: *const u8, pn: i32,
                                          up: *const u8, un: i32, size: i32, sp: *const u8, sn: i32) -> i32 {
    let mut cat = bytes(cp, cn);
    if cat.is_empty() { nome::packreq::pq_builtin(&mut cat); }
    let mut out = Vec::new();
    let code = nome::packreq::pq_unpack(&bytes(dp, dn), &cat, &bytes(pp, pn), &bytes(up, un), size, &bytes(sp, sn), &mut out);
    if code != 0 { return -code; }
    let n = out.len() as i32;
    RESULT.with(|r| *r.borrow_mut() = out);
    n
}

#[no_mangle]
pub extern "C" fn nome_pack_unpack_why(code: i32, limit: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_unpack_why(code, limit, &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_url_max(cp: *const u8, cn: i32, pp: *const u8, pn: i32, up: *const u8, un: i32, size: i32) -> i32 {
    let mut cat = bytes(cp, cn);
    if cat.is_empty() { nome::packreq::pq_builtin(&mut cat); }
    nome::packreq::pq_url_max(&cat, &bytes(pp, pn), &bytes(up, un), size)
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_source_max(cp: *const u8, cn: i32, pp: *const u8, pn: i32, size: i32) -> i32 {
    let mut cat = bytes(cp, cn);
    if cat.is_empty() { nome::packreq::pq_builtin(&mut cat); }
    nome::packreq::pq_source_max(&cat, &bytes(pp, pn), size)
}

#[no_mangle]
pub unsafe extern "C" fn nome_pack_note(what: i32, ip: *const u8, in_: i32, dp: *const u8, dn: i32,
                                        fp: *const u8, fln: i32) -> i32 {
    let mut out = Vec::new();
    nome::packreq::pq_note(what, &bytes(ip, in_), &bytes(dp, dn), &bytes(fp, fln), &mut out);
    said(String::from_utf8_lossy(&out).into_owned())
}

// --- scenes: a document and its timeline (VT1) ---------------------------------
//
// A SCENE IS A HANDLE, and a BATCH OF FRAMES IS ONE TOO, because this module is
// stepped and never calls back into JavaScript: `renderFrames`'s callback lives in
// the SDK, which asks `nome_scene_batch` to plan the times, then `nome_scene_batch_next`
// for one frame at a time and drops the batch to cancel -- the same order, the same
// shared frames and the same kept walk state as the native `render_frames`.
//
// TIMES ARE THEIR CANONICAL TEXT (`2.5s`, `1001/24000s`), one a line; SETTINGS ARE
// `name=value` LINES. A scene's error is an answer and not a trap (VT2,
// `nome_scene_error` below), so a refused timeline or a bad time leaves the
// instance usable.

thread_local! {
    // A scene and its load key: what its frames fetch is supplied under it.
    static SCENES: RefCell<Vec<Option<(nome_api::Scene, i32)>>> = RefCell::new(Vec::new());
    static BATCHES: RefCell<Vec<Option<(i32, nome_api::FrameBatch, Vec<usize>)>>> = RefCell::new(Vec::new());
}

fn slot<T>(v: &mut Vec<Option<T>>, value: T) -> i32 {
    if let Some(i) = v.iter().position(Option::is_none) {
        v[i] = Some(value);
        return i as i32;
    }
    v.push(Some(value));
    (v.len() - 1) as i32
}

fn with_scene<R>(h: i32, f: impl FnOnce(&nome_api::Scene) -> R) -> Option<R> {
    SCENES.with(|ss| ss.borrow().get(h as usize).and_then(|s| s.as_ref()).map(|(s, _)| f(s)))
}

fn scene_load(h: i32) -> i32 {
    SCENES.with(|ss| ss.borrow().get(h as usize).and_then(|s| s.as_ref()).map(|s| s.1).unwrap_or(-1))
}

fn json_str(s: &str, out: &mut String) {
    out.push('"');
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 => out.push_str(&format!("\\u{:04x}", c as u32)),
            c => out.push(c),
        }
    }
    out.push('"');
}

/// A time's canonical text; it traps on text that is not a time.
#[no_mangle]
pub unsafe extern "C" fn nome_time_parse(p: *const u8, n: i32) -> i32 {
    answer(nome_api::Time::parse(&text(p, n)).map(|t| t.to_string()))
}

/// A SCENE'S ERRORS ARE ANSWERS, NOT TRAPS (VT2): a time that does not parse,
/// a refused timeline or a bad frame setting is an embedder's everyday input,
/// and a trap would finish the instance. So the scene calls answer -2 and
/// leave `kind\tname\tmessage` for `nome_scene_error`, which the SDK throws
/// as an ordinary error with the kind and code every SDK gives one (D1535).
thread_local! {
    static SCENE_ERROR: std::cell::RefCell<String> = std::cell::RefCell::new(String::new());
}

fn scene_refused(e: nome_api::Error) -> i32 {
    SCENE_ERROR.with(|s| *s.borrow_mut() = format!("{}\t{}\t{}", e.kind().as_str(), e.name(), e.message()));
    -2
}

fn answer(r: Result<String, nome_api::Error>) -> i32 {
    match r { Ok(v) => said(v), Err(e) => scene_refused(e) }
}

/// The last scene call's error as `kind\tname\tmessage`.
#[no_mangle]
pub extern "C" fn nome_scene_error() -> i32 {
    said(SCENE_ERROR.with(|s| s.borrow().clone()))
}

/// Frame `index`'s start time at the rate `fps` says, as canonical text.
#[no_mangle]
pub unsafe extern "C" fn nome_time_frames(index: i32, p: *const u8, n: i32) -> i32 {
    answer(nome_api::Time::frames(index, &text(p, n)).map(|t| t.to_string()))
}

/// A LOAD IS WHAT A SCENE FETCHES BEFORE IT EXISTS (VT2): its timeline
/// script's `src` and the documents its `template: "url#id"` cues name. They
/// go through the config's deferring resolvers like a document's resources,
/// keyed by a load rather than a document: the SDK makes a load, asks for the
/// scene, reads `nome_wanted(load)`, supplies with `nome_supply(load, ...)`
/// and asks for the scene again until nothing more is wanted, then forgets
/// what it supplied. The scene keeps the key for its frames
/// (`nome_scene_batch_next`'s -4), and the SDK drops it again with the scene. A load's key is below -1, so it never meets a document
/// handle or the synchronous calls' -1.
static NEXT_LOAD: std::sync::atomic::AtomicI32 = std::sync::atomic::AtomicI32::new(-2);

#[no_mangle]
pub extern "C" fn nome_scene_load() -> i32 {
    NEXT_LOAD.fetch_sub(1, std::sync::atomic::Ordering::Relaxed)
}

/// Forgets what a load was supplied and wanted: after its scene is made, or
/// with the scene (which fetches its frames' resources under it).
#[no_mangle]
pub extern "C" fn nome_scene_load_drop(load: i32) {
    if load >= -1 { return; }
    SUPPLIED.with(|s| s.borrow_mut().retain(|(k, _), _| *k != load));
    WANTED.with(|w| { w.borrow_mut().remove(&load); });
}

/// A scene from `src` and its timeline (`has_timeline` 1: `tp`'s text; 0: the
/// document's own), its loads answered from what `load` was supplied (-1: no
/// load); a handle, -1 for an engine that is not, or -2 (`nome_scene_error`).
#[no_mangle]
pub unsafe extern "C" fn nome_scene(eng: i32, p: *const u8, n: i32, tp: *const u8, tn: i32,
                                    has_timeline: i32, load: i32) -> i32 {
    let (src, tl) = (text(p, n), text(tp, tn));
    let was = RESOLVING.with(|c| c.replace(load));
    let made = ENGINES.with(|es| es.borrow().get(eng as usize)
        .map(|e| e.scene(&src, if has_timeline == 1 { Some(&tl) } else { None })));
    RESOLVING.with(|c| c.set(was));
    match made {
        None => -1,
        Some(Err(e)) => scene_refused(e),
        Some(Ok(s)) => SCENES.with(|ss| slot(&mut ss.borrow_mut(), (s, load))),
    }
}

#[no_mangle]
pub extern "C" fn nome_scene_drop(h: i32) {
    let load = scene_load(h);
    SCENES.with(|ss| if let Some(s) = ss.borrow_mut().get_mut(h as usize) { *s = None; });
    MEDIA_TABLES.with(|t| { t.borrow_mut().remove(&load); });
}

/// The diagnostics as a JSON array of `{name, severity, message, cue, pointer,
/// line, col}`.
#[no_mangle]
pub extern "C" fn nome_scene_diagnostics(h: i32) -> i32 {
    match with_scene(h, |s| s.diagnostics()) {
        None => -1,
        Some(ds) => {
            let mut out = String::from("[");
            for (i, d) in ds.iter().enumerate() {
                if i > 0 { out.push(','); }
                out.push_str("{\"name\":"); json_str(&d.name, &mut out);
                out.push_str(",\"severity\":"); json_str(&d.severity, &mut out);
                out.push_str(",\"message\":"); json_str(&d.message, &mut out);
                out.push_str(",\"cue\":"); json_str(&d.cue, &mut out);
                out.push_str(",\"pointer\":"); json_str(&d.pointer, &mut out);
                out.push_str(&format!(",\"line\":{},\"col\":{}}}", d.line, d.col));
            }
            out.push(']');
            said(out)
        }
    }
}

#[no_mangle]
pub extern "C" fn nome_scene_canonical(h: i32) -> i32 {
    with_scene(h, |s| answer(s.canonical())).unwrap_or(-1)
}

/// The authored size, as two little-endian i32s (width, height) in the result
/// buffer; answers 2.
#[no_mangle]
pub extern "C" fn nome_scene_size(h: i32) -> i32 {
    match with_scene(h, |s| s.size()) {
        None => -1,
        Some((w, ht)) => said_i32s(vec![w, ht]),
    }
}

/// Plans a batch: `times` one canonical time a line, `settings` one
/// `name=value` a line. A batch handle, or -1 for a scene that is not, -2 an
/// error, -4 when the scene's media must be opened first (VT6,
/// `nome_media_wanted`: answer and plan again).
#[no_mangle]
pub unsafe extern "C" fn nome_scene_batch(h: i32, tp: *const u8, tn: i32, sp: *const u8, sn: i32) -> i32 {
    let (times, set) = (text(tp, tn), text(sp, sn));
    let times: Result<Vec<nome_api::Time>, nome_api::Error> = times.lines().filter(|l| !l.is_empty())
        .map(nome_api::Time::parse).collect();
    let times = match times { Ok(t) => t, Err(e) => return scene_refused(e) };
    let mut settings = std::collections::HashMap::new();
    for l in set.lines() {
        if let Some((k, v)) = l.split_once('=') { settings.insert(k.to_string(), v.to_string()); }
    }
    let made = media_planning(h, |s| s.batch(&times, &settings));
    match made {
        None => -1,
        Some(Err(e)) => scene_refused(e),
        Some(Ok(_)) if media_wanted(h) => -4,
        Some(Ok(b)) => BATCHES.with(|bs| slot(&mut bs.borrow_mut(), (h, b, Vec::new()))),
    }
}

/// Renders the batch's next frame into the result buffer and answers its
/// length; -3 when the batch is done, -4 when the frame wanted resources
/// (`nome_wanted` of the scene's load: supply them and ask again), -2 for an
/// error (`nome_scene_error`),
/// -1 for a handle that is not one. The
/// request indices that share the frame are `nome_scene_batch_indices`.
#[no_mangle]
pub extern "C" fn nome_scene_batch_next(batch: i32) -> i32 {
    let entry = BATCHES.with(|bs| bs.borrow_mut().get_mut(batch as usize).and_then(|b| b.take()));
    let Some((h, mut b, _)) = entry else { return -1 };
    // THE FRAME FETCHES UNDER THE SCENE'S LOAD, and a frame that wanted
    // something (a bundled face, an image the SDK's resolvers answer) is made
    // again once the SDK has supplied it: -4, and nothing advances.
    let load = scene_load(h);
    let was = RESOLVING.with(|c| c.replace(load));
    let step = with_scene(h, |s| s.next_frame(&mut b));
    RESOLVING.with(|c| c.set(was));
    let wanted = WANTED.with(|w| w.borrow().get(&load).map_or(false, |v| !v.is_empty()))
        || media_wanted(h);
    if wanted && matches!(step, Some(Ok(Some(_)))) {
        b.again();
        BATCHES.with(|bs| bs.borrow_mut()[batch as usize] = Some((h, b, Vec::new())));
        return -4;
    }
    match step {
        Some(Err(e)) => {
            BATCHES.with(|bs| bs.borrow_mut()[batch as usize] = Some((h, b, Vec::new())));
            media_forget_wants(h);
            scene_refused(e)
        }
        Some(Ok(Some((indices, frame)))) => {
            let n = frame.len() as i32;
            RESULT.with(|r| *r.borrow_mut() = frame);
            BATCHES.with(|bs| bs.borrow_mut()[batch as usize] = Some((h, b, indices)));
            n
        }
        Some(Ok(None)) => {
            BATCHES.with(|bs| bs.borrow_mut()[batch as usize] = Some((h, b, Vec::new())));
            -3
        }
        None => -1,
    }
}

/// The indices, in the batch's times, the last frame answers, as i32s.
#[no_mangle]
pub extern "C" fn nome_scene_batch_indices(batch: i32) -> i32 {
    let v = BATCHES.with(|bs| bs.borrow().get(batch as usize).and_then(|b| b.as_ref())
        .map(|(_, _, i)| i.iter().map(|&x| x as i32).collect::<Vec<i32>>()));
    match v { None => -1, Some(v) => said_i32s(v) }
}

/// Drops a batch, which cancels what it had not yet rendered.
#[no_mangle]
pub extern "C" fn nome_scene_batch_drop(batch: i32) {
    BATCHES.with(|bs| if let Some(b) = bs.borrow_mut().get_mut(batch as usize) { *b = None; });
}

// --- VT6: the MediaDecoder port ----------------------------------------------
//
// A JAVASCRIPT DECODER AWAITS (WebCodecs, a worker, a fetch) and the Rust
// host's port is called synchronously, in the middle of a plan or a frame. So
// the decoder the module's config holds is a SHIM that answers out of a table
// the SDK fills, one table a scene (keyed by its load), and says what it did
// not have -- the module's "wants resources" retry (VT2, VT-170) again:
//
//   - PLANNING (`nome_scene_batch`, `nome_scene_sequence`) is where the Rust
//     host opens every source (`SceneMedia::setup`). The module plans with
//     `MEDIA_PLANNING` set, so the source's fetch answers found-and-empty
//     (`deferred_resource`) unless the SDK already said it failed, and the
//     shim's `open` answers the info the SDK supplied for the URL -- or, not
//     yet opened, records the URL and answers a placeholder. A plan that
//     recorded anything is thrown away and its sources closed
//     (`Scene::close`, which also forgets the placeholders), and the call
//     answers -4. The placeholder's duration is known, so the thrown-away
//     setup writes no diagnostic the real one would not.
//   - A FRAME (`nome_scene_batch_next`, `nome_scene_sequence_next`) asks a
//     session for the picture at (source, media time, w x h); a frame the SDK
//     has not supplied is recorded and answered absent (the poster), and the
//     step answers -4 and is made again once the SDK has supplied it. A frame
//     is TAKEN when the session reads it: the Rust host's `media-bytes` memo
//     keeps the picture, so the module keeps no pixels it was given.
//
// `nome_media_wanted` says what is pending (`open\tURL`, `frame\tURL\tTIME\tW\tH`
// lines) and clears it; `nome_media_opened` / `nome_media_failed` answer an
// open, `nome_media_frame` a frame. What the JavaScript decoder says wrongly
// (an error, a bad format, time or size) is refused HERE or in the SDK with
// the Rust host's own `media-decoder-failed` sentences, never a trap.

#[derive(Default)]
struct MediaTable {
    /// What the SDK's decoder said of each source it opened, by URL.
    opened: std::collections::HashMap<String, nome_api::MediaInfo>,
    /// The sources whose bytes the SDK could not load, as the Resource outcome.
    failed: std::collections::HashMap<String, resources::Outcome>,
    /// Supplied frames not yet read, by (URL, media time, w, h).
    frames: std::collections::HashMap<(String, String, u32, u32), nome_api::MediaFrame>,
    want_open: Vec<String>,
    want_frame: Vec<(String, String, u32, u32)>,
}

thread_local! {
    static MEDIA_TABLES: RefCell<std::collections::HashMap<i32, MediaTable>> =
        RefCell::new(std::collections::HashMap::new());
    static MEDIA_PLANNING: std::cell::Cell<bool> = std::cell::Cell::new(false);
}

fn media_table<R>(load: i32, f: impl FnOnce(&mut MediaTable) -> R) -> R {
    MEDIA_TABLES.with(|t| f(t.borrow_mut().entry(load).or_default()))
}

/// Does scene `h` want an open or a frame the SDK has not supplied?
fn media_wanted(h: i32) -> bool {
    let load = scene_load(h);
    MEDIA_TABLES.with(|t| t.borrow().get(&load).map_or(false, |m| !m.want_open.is_empty() || !m.want_frame.is_empty()))
}

fn media_forget_wants(h: i32) {
    let load = scene_load(h);
    MEDIA_TABLES.with(|t| if let Some(m) = t.borrow_mut().get_mut(&load) { m.want_open.clear(); m.want_frame.clear(); });
}

/// Runs a plan with the scene's load resolving and `MEDIA_PLANNING` set; a
/// plan that wanted an open is answered and its sources closed, so the next
/// plan opens them again with what the SDK supplied.
fn media_planning<R>(h: i32, f: impl FnOnce(&nome_api::Scene) -> R) -> Option<R> {
    let load = scene_load(h);
    let was = RESOLVING.with(|c| c.replace(load));
    let planning = MEDIA_PLANNING.with(|c| c.replace(true));
    let made = with_scene(h, f);
    MEDIA_PLANNING.with(|c| c.set(planning));
    RESOLVING.with(|c| c.set(was));
    if made.is_some() && media_wanted(h) {
        let _ = with_scene(h, |s| s.close());
    }
    made
}

struct ShimDecoder { name: String, caps: Vec<String> }

impl nome_api::MediaDecoder for ShimDecoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }
    fn open(&self, _blob: &[u8], url: &str) -> Result<Box<dyn nome_api::MediaSession>, String> {
        let load = RESOLVING.with(|c| c.get());
        let info = media_table(load, |m| {
            let info = m.opened.get(url).cloned();
            if info.is_none() && !m.want_open.iter().any(|u| u == url) { m.want_open.push(url.to_string()); }
            info
        });
        // THE PLACEHOLDER: a known duration, so the setup it is part of (thrown
        // away) notes no source without one.
        let info = info.unwrap_or_else(|| nome_api::MediaInfo {
            duration: nome_api::Time::parse("1s").ok(), ..Default::default() });
        Ok(Box::new(ShimSession { load, url: url.to_string(), info }))
    }
}

struct ShimSession { load: i32, url: String, info: nome_api::MediaInfo }

impl nome_api::MediaSession for ShimSession {
    fn info(&self) -> nome_api::MediaInfo { self.info.clone() }
    fn frame(&mut self, req: &nome_api::MediaRequest) -> Result<nome_api::MediaFrame, String> {
        let key = (self.url.clone(), req.time.as_str().to_string(), req.width, req.height);
        let have = media_table(self.load, |m| {
            let f = m.frames.remove(&key);
            if f.is_none() && !m.want_frame.contains(&key) { m.want_frame.push(key.clone()); }
            f
        });
        // NOT YET: absent, so this frame shows the poster and is made again.
        Ok(have.unwrap_or_else(|| nome_api::MediaFrame { time: req.time.clone(), width: req.width,
            height: req.height, format: String::new(), pixels: None }))
    }
}

/// The config's MediaDecoder: `on` 1 installs the shim named `name` with
/// `caps` (words, space-separated), 0 removes it. 0, or -1 for no config.
#[no_mangle]
pub unsafe extern "C" fn nome_config_media_decoder(cfg: i32, on: i32, np: *const u8, nn: i32, cp: *const u8, cn: i32) -> i32 {
    let (name, caps) = (text(np, nn), text(cp, cn));
    CONFIGS.with(|c| match c.borrow_mut().get_mut(cfg as usize) {
        None => -1,
        Some(k) => {
            k.media_decoder(if on == 1 {
                Some(std::sync::Arc::new(ShimDecoder { name, caps: caps.split_whitespace().map(str::to_owned).collect() }))
            } else { None });
            0
        }
    })
}

/// What scene `h`'s last plan or step wanted and the SDK has not supplied,
/// one request a line (`open\tURL`, `frame\tURL\tTIME\tW\tH`), and the list is
/// cleared. -1 for a scene that is not.
#[no_mangle]
pub extern "C" fn nome_media_wanted(h: i32) -> i32 {
    let load = scene_load(h);
    if load == -1 { return -1; }
    let mut out = String::new();
    media_table(load, |m| {
        for u in m.want_open.drain(..) { out.push_str(&format!("open\t{}\n", u)); }
        for (u, t, w, ht) in m.want_frame.drain(..) { out.push_str(&format!("frame\t{}\t{}\t{}\t{}\n", u, t, w, ht)); }
    });
    if out.ends_with('\n') { out.pop(); }
    said(out)
}

/// The SDK's decoder opened `url`: `info` is `duration\twidth\theight\tfps\t
/// audio\tprimaries\ttransfer` (duration "" when unknown, audio 0 or 1).
/// 0, or -2 for a duration that is not a time (`nome_scene_error`).
#[no_mangle]
pub unsafe extern "C" fn nome_media_opened(h: i32, np: *const u8, nn: i32, up: *const u8, un: i32, ip: *const u8, inn: i32) -> i32 {
    let (name, url, info) = (text(np, nn), text(up, un), text(ip, inn));
    let f: Vec<&str> = info.split('\t').collect();
    let at = |i: usize| f.get(i).copied().unwrap_or("");
    let duration = if at(0).is_empty() { None } else {
        match nome_api::Time::parse(at(0)) {
            Ok(t) => Some(t),
            Err(_) => return scene_refused(nome_api::Error::diagnosed(&format!(
                "media-decoder-failed: the `{}` decoder gave {} the duration `{}`, which is not a time", name, url, at(0)))),
        }
    };
    let mi = nome_api::MediaInfo { duration, width: at(1).parse().unwrap_or(0), height: at(2).parse().unwrap_or(0),
        fps: at(3).to_string(), has_audio: at(4) == "1", primaries: at(5).to_string(), transfer: at(6).to_string() };
    let load = scene_load(h);
    media_table(load, |m| { m.failed.remove(&url); m.opened.insert(url, mi); });
    0
}

/// VT7: a `data:` URL's bytes, into the result buffer, answering their length
/// (-1 when it is not a readable one). The module decodes a `data:` source
/// itself, as the Rust host does; the SDK asks for the bytes it hands an
/// encoder, as it has no resolver for the scheme.
#[no_mangle]
pub unsafe extern "C" fn nome_data_url(up: *const u8, un: i32) -> i32 {
    match resources::Resources::new("").get(&text(up, un)) {
        resources::Outcome::Found(b) => { let n = b.len() as i32; RESULT.with(|r| *r.borrow_mut() = b); n }
        _ => -1,
    }
}

/// The SDK could not load `url`'s bytes: `kind` 1 absent, 2 denied, 3 failed
/// (`message` its reason), as `nome_supply_outcome`'s.
#[no_mangle]
pub unsafe extern "C" fn nome_media_failed(h: i32, up: *const u8, un: i32, kind: i32, mp: *const u8, mn: i32) {
    let (url, msg) = (text(up, un), text(mp, mn));
    let o = match kind { 2 => resources::Outcome::Denied(msg), 3 => resources::Outcome::Failed(msg), _ => resources::Outcome::Absent };
    let load = scene_load(h);
    media_table(load, |m| { m.opened.remove(&url); m.failed.insert(url, o); });
}

/// The SDK's decoder answered the frame asked at (`url`, `time`, `w` x `h`):
/// `has` 0 an absent frame, else `fw` x `fh` pixels in `format` at the
/// presentation time `pts`. 0, or -2 (`nome_scene_error`) for a time or a
/// size the Rust host would refuse, in its words.
#[no_mangle]
pub unsafe extern "C" fn nome_media_frame(h: i32, np: *const u8, nn: i32, up: *const u8, un: i32, tp: *const u8, tn: i32,
                                          w: i32, ht: i32, has: i32, pp: *const u8, pn: i32, fw: i32, fh: i32,
                                          fp: *const u8, fln: i32, xp: *const u8, xn: i32) -> i32 {
    let (name, url, at, pts, format) = (text(np, nn), text(up, un), text(tp, tn), text(pp, pn), text(fp, fln));
    let Ok(asked) = nome_api::Time::parse(&at) else { return -1 };
    let refuse = |m: String| scene_refused(nome_api::Error::diagnosed(&format!("media-decoder-failed: the `{}` decoder {}", name, m)));
    let frame = if has == 0 {
        nome_api::MediaFrame { time: asked, width: w.max(0) as u32, height: ht.max(0) as u32, format: String::new(), pixels: None }
    } else {
        let mut cells = port::Cells::new();
        if pts.is_empty() || nome::vtmedia::vm_parse_time(pts.as_bytes(), &mut cells, 0) != 1 {
            return refuse(format!("answered {} at {} with the presentation time `{}`, which is not a time", url, at, pts));
        }
        let Ok(time) = nome_api::Time::parse(&pts) else {
            return refuse(format!("answered {} at {} with the presentation time `{}`, which is not a time", url, at, pts));
        };
        let px = bytes(xp, xn);
        if fw <= 0 || fh <= 0 || px.len() as i64 != fw as i64 * fh as i64 * 4 {
            return refuse(format!("answered {} at {} with {} bytes for {}x{} pixels", url, at, px.len(), fw, fh));
        }
        nome_api::MediaFrame { time, width: fw as u32, height: fh as u32, format, pixels: Some(px) }
    };
    let load = scene_load(h);
    media_table(load, |m| { m.frames.insert((url, at, w.max(0) as u32, ht.max(0) as u32), frame); });
    0
}

/// Closes scene `h`'s media sessions and forgets what the SDK answered, so
/// the next render opens every source again. 0, or -1 for no scene.
#[no_mangle]
pub extern "C" fn nome_scene_close(h: i32) -> i32 {
    let load = scene_load(h);
    match with_scene(h, |s| s.close()) {
        None => -1,
        Some(_) => { MEDIA_TABLES.with(|t| { t.borrow_mut().remove(&load); }); 0 }
    }
}

// --- sequences and the built-in encoders (VT5) -------------------------------
//
// A SEQUENCE IS A HANDLE, stepped as a batch is: `nome_scene_sequence` plans it
// (its stream information is `nome_scene_sequence_info`, JSON), then
// `nome_scene_sequence_next` draws one picture into the result buffer and
// `nome_scene_sequence_picture` says which it was. The Encoder itself lives in
// the SDK (a JavaScript object), so nothing here calls back; the built-in
// encoders are handles too (`nome_encoder_*`), each call's bytes in the result
// buffer for the SDK to write.

thread_local! {
    static SEQUENCES: RefCell<Vec<Option<(i32, nome_api::SequencePlan, String)>>> = RefCell::new(Vec::new());
    static ENCODERS: RefCell<Vec<Option<Box<dyn nome_api::EncoderSession>>>> = RefCell::new(Vec::new());
}

/// Plans a sequence: `range` and `fps` as text, settings `name=value` lines,
/// the encoder's frame formats one a line. `audio` (VT7): 0 no encoder
/// (`frames`), 1 an encoder that takes audio, 2 one that does not (a scene
/// with sound then says `vt-audio-dropped`, once). The module loads no audio
/// bytes: the plan's sources answer found-and-empty (or failed, as the SDK
/// said through `nome_media_failed`) and the SDK fetches them, as a media
/// source's. A handle, -1 or -2, or -4 (VT6: the scene's media must be opened
/// first, as `nome_scene_batch`'s).
#[no_mangle]
pub unsafe extern "C" fn nome_scene_sequence(h: i32, rp: *const u8, rn: i32, fp: *const u8, fln: i32,
                                             sp: *const u8, sn: i32, xp: *const u8, xn: i32, audio: i32) -> i32 {
    let seq = nome_api::Sequence { range: text(rp, rn), fps: text(fp, fln) };
    let mut settings = std::collections::HashMap::new();
    for l in text(sp, sn).lines() {
        if let Some((k, v)) = l.split_once('=') { settings.insert(k.to_string(), v.to_string()); }
    }
    let formats: Vec<String> = text(xp, xn).lines().filter(|l| !l.is_empty()).map(String::from).collect();
    let made = media_planning(h, |s| s.sequence(&seq, &settings, &formats,
        match audio { 1 => Some(true), 2 => Some(false), _ => None }));
    match made {
        None => -1,
        Some(Err(e)) => scene_refused(e),
        Some(Ok(_)) if media_wanted(h) => -4,
        Some(Ok(p)) => SEQUENCES.with(|ss| slot(&mut ss.borrow_mut(), (h, p, String::new()))),
    }
}

/// The plan's stream information as JSON.
#[no_mangle]
pub extern "C" fn nome_scene_sequence_info(seq: i32) -> i32 {
    SEQUENCES.with(|ss| ss.borrow().get(seq as usize).and_then(|s| s.as_ref()).map(|(_, p, _)| {
        let i = p.info();
        let f = &i.format;
        let mut out = format!("{{\"width\":{},\"height\":{},\"fps\":", i.width, i.height);
        json_str(&i.fps, &mut out);
        out.push_str(",\"start\":"); json_str(&i.start.to_string(), &mut out);
        out.push_str(",\"duration\":"); json_str(&i.duration.to_string(), &mut out);
        out.push_str(&format!(",\"frames\":{},\"pictures\":{},\"dpi\":{},\"format\":{{\"name\":", i.frames, i.pictures, i.dpi));
        json_str(&f.name, &mut out);
        for (k, v) in [("layout", &f.layout), ("sample", &f.sample), ("alpha", &f.alpha), ("primaries", &f.primaries), ("transfer", &f.transfer)] {
            out.push_str(&format!(",\"{k}\":")); json_str(v, &mut out);
        }
        out.push_str(&format!(",\"depth\":{},\"referenceWhite\":{},\"peak\":{}}},\"audio\":", f.depth, f.reference_white, f.peak));
        // VT7: the plan's canonical JSON, as text (its sources carry no bytes:
        // the SDK fetches them, and parses the text).
        json_str(&i.audio.json, &mut out);
        out.push('}');
        said(out)
    })).unwrap_or(-1)
}

/// Draws the plan's next picture into the result buffer (premultiplied
/// RGBA8) and answers its length; -3 done, -4 resources wanted (supply and
/// ask again), -2 an error, -1 no such plan.
#[no_mangle]
pub extern "C" fn nome_scene_sequence_next(seq: i32) -> i32 {
    let entry = SEQUENCES.with(|ss| ss.borrow_mut().get_mut(seq as usize).and_then(|s| s.take()));
    let Some((h, mut p, _)) = entry else { return -1 };
    let load = scene_load(h);
    let was = RESOLVING.with(|c| c.replace(load));
    let step = with_scene(h, |s| s.next_picture(&mut p));
    RESOLVING.with(|c| c.set(was));
    let wanted = WANTED.with(|w| w.borrow().get(&load).map_or(false, |v| !v.is_empty()))
        || media_wanted(h);
    let put = |p: nome_api::SequencePlan, meta: String| SEQUENCES.with(|ss| ss.borrow_mut()[seq as usize] = Some((h, p, meta)));
    if wanted && matches!(step, Some(Ok(Some(_)))) {
        p.again();
        put(p, String::new());
        return -4;
    }
    match step {
        None => -1,
        Some(Err(e)) => { put(p, String::new()); media_forget_wants(h); scene_refused(e) }
        Some(Ok(None)) => { put(p, String::new()); -3 }
        Some(Ok(Some((index, span, time, pixels, damage)))) => {
            let mut meta = format!("{{\"index\":{index},\"span\":{span},\"time\":");
            json_str(&time.to_string(), &mut meta);
            meta.push_str(",\"damage\":");
            match damage {
                None => meta.push_str("null"),
                Some(d) => {
                    meta.push('[');
                    for (k, r) in d.iter().enumerate() {
                        if k > 0 { meta.push(','); }
                        meta.push_str(&format!("[{},{},{},{}]", r.x0, r.y0, r.x1, r.y1));
                    }
                    meta.push(']');
                }
            }
            meta.push('}');
            let n = pixels.len() as i32;
            RESULT.with(|r| *r.borrow_mut() = pixels);
            put(p, meta);
            n
        }
    }
}

/// The last picture's `{index, span, time, damage}` as JSON.
#[no_mangle]
pub extern "C" fn nome_scene_sequence_picture(seq: i32) -> i32 {
    SEQUENCES.with(|ss| ss.borrow().get(seq as usize).and_then(|s| s.as_ref()).map(|(_, _, m)| said(m.clone()))).unwrap_or(-1)
}

#[no_mangle]
pub extern "C" fn nome_scene_sequence_drop(seq: i32) {
    SEQUENCES.with(|ss| if let Some(s) = ss.borrow_mut().get_mut(seq as usize) { *s = None; });
}

/// The scene's `vt-alpha-dropped` note (once a scene) when `p` has
/// transparency: the SDK's `encode` calls it for an encoder without alpha.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_alpha_dropped(h: i32, p: *const u8, n: i32) {
    let px = bytes(p, n);
    with_scene(h, |s| s.alpha_dropped(&px));
}

/// Premultiplied RGBA8 as straight (the `rgba8-straight` frame format), into
/// the result buffer.
#[no_mangle]
pub unsafe extern "C" fn nome_unpremultiply(p: *const u8, n: i32) -> i32 {
    let mut out = Vec::with_capacity(n.max(0) as usize);
    nome::vtenc::ve_unpremultiply(&bytes(p, n), &mut out);
    let len = out.len() as i32;
    RESULT.with(|r| *r.borrow_mut() = out);
    len
}

/// A built-in encoder's stream: `name` (gif, apng, png), the stream's size,
/// rate, picture count and dpi. A handle whose first bytes are in the result
/// buffer (`nome_encoder_bytes`), or -2 (`nome_scene_error`).
#[no_mangle]
pub unsafe extern "C" fn nome_encoder_open(np: *const u8, nn: i32, w: i32, h: i32, fps_n: i32, fps_d: i32,
                                           pictures: i32, dpi: i32) -> i32 {
    let enc = match nome_api::BuiltinEncoder::new(&text(np, nn)) { Ok(e) => e, Err(e) => return scene_refused(e) };
    let info = nome_api::StreamInfo { width: w as u32, height: h as u32, fps: format!("{fps_n}/{fps_d}"),
        start: nome_api::Time::parse("0s").expect("a time"), duration: nome_api::Time::parse("0s").expect("a time"),
        frames: pictures as usize, pictures: pictures as usize, dpi, format: nome_api::FrameFormat::default(), audio: Default::default() };
    let mut out = Vec::new();
    use nome_api::Encoder;
    match enc.open(&info, &mut out) {
        Err(m) => scene_refused(nome_api::Error::diagnosed(&m)),
        Ok(s) => {
            RESULT.with(|r| *r.borrow_mut() = out);
            ENCODERS.with(|es| slot(&mut es.borrow_mut(), s))
        }
    }
}

/// One picture: its bytes in the result buffer, answering their length, or
/// -2. `dp`/`dn` are the damage as i32s [count, x0 y0 x1 y1 ...] (count -1:
/// unknown).
#[no_mangle]
pub unsafe extern "C" fn nome_encoder_frame(e: i32, index: i32, span: i32, pp: *const u8, pn: i32,
                                            dp: *const u8, dn: i32) -> i32 {
    let px = bytes(pp, pn);
    let d = bytes(dp, dn);
    let words: Vec<i32> = d.chunks_exact(4).map(|c| i32::from_le_bytes([c[0], c[1], c[2], c[3]])).collect();
    let rects: Option<Vec<nome_api::RasterRect>> = if words.first().map_or(true, |&c| c < 0) { None } else {
        Some(words[1..].chunks_exact(4).map(|r| nome_api::RasterRect { x0: r[0], y0: r[1], x1: r[2], y1: r[3] }).collect())
    };
    let s = ENCODERS.with(|es| es.borrow_mut().get_mut(e as usize).and_then(|s| s.take()));
    let Some(mut s) = s else { return -1 };
    let mut out = Vec::new();
    let pic = nome_api::Picture { index: index as usize, span: span as usize, time: nome_api::Time::parse("0s").expect("a time"),
        width: 0, height: 0, pixels: &px, damage: rects.as_deref() };
    let r = s.frame(&pic, &mut out);
    ENCODERS.with(|es| es.borrow_mut()[e as usize] = Some(s));
    match r {
        Err(m) => scene_refused(nome_api::Error::diagnosed(&m)),
        Ok(()) => { let n = out.len() as i32; RESULT.with(|r| *r.borrow_mut() = out); n }
    }
}

/// The stream's last bytes in the result buffer; the handle is dropped.
#[no_mangle]
pub extern "C" fn nome_encoder_finish(e: i32) -> i32 {
    let s = ENCODERS.with(|es| es.borrow_mut().get_mut(e as usize).and_then(|s| s.take()));
    let Some(mut s) = s else { return -1 };
    let mut out = Vec::new();
    match s.finish(&mut out) {
        Err(m) => scene_refused(nome_api::Error::diagnosed(&m)),
        Ok(_) => { let n = out.len() as i32; RESULT.with(|r| *r.borrow_mut() = out); n }
    }
}

/// The result buffer's length after `nome_encoder_open`.
#[no_mangle]
pub extern "C" fn nome_result_len() -> i32 { RESULT.with(|r| r.borrow().len() as i32) }

#[no_mangle]
pub extern "C" fn nome_encoder_drop(e: i32) {
    ENCODERS.with(|es| if let Some(s) = es.borrow_mut().get_mut(e as usize) { *s = None; });
}
