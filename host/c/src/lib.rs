// nome's C ABI -- the implementation behind `host/c/nome.h`.
//
// THREE RULES AND THE CODE IS A CONSEQUENCE OF THEM.
//
// 1. A PANIC MAY NOT CROSS THIS BOUNDARY. An `extern "C"` function that unwinds is
//    aborted by Rust, so nome's named errors -- a breached limit (SPEC §5.5), a
//    refused document (SPEC §2.0.1), a refused cycle (SPEC §2.0.2) -- would become
//    a process death with no message. Every entry point is wrapped: the call
//    answers NULL or -1, and `nome_last_error` has the sentence. `guard` is where.
//
// 2. WHAT WE HAND OUT IS OWNED AND WHAT WE TAKE IN IS BORROWED. A `nome_str` is a
//    leaked Rust allocation the caller frees; a `const char*` argument is copied if
//    nome keeps it. There is no third case, so there is nothing to remember.
//
// 3. A HANDLE IS A POINTER. Not an index into a table -- that is a wasm workaround
//    (a pointer cannot cross linear memory) and C has no such limit. So the
//    compiler catches passing an engine where a document belongs, and freeing is
//    `Box::from_raw` rather than a slot that has to be invalidated.
//
// AND CALLBACKS ARE CALLED INLINE, because C can block. SPEC §2.0.3's state machine
// exists for the one target that cannot; here an expander is a function pointer on
// nome's own stack, exactly as in the Go, Java and C# bindings.

use std::cell::RefCell;
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::rc::Rc;

thread_local! {
    static LAST_ERROR: RefCell<String> = RefCell::new(String::new());
    static LAST_KIND: RefCell<String> = RefCell::new(String::new());
    /// WHAT AN EXPANDER SAID WENT WRONG, if it did -- see `nome_ctx_fail`.
    static FAILED: RefCell<Option<String>> = RefCell::new(None);
}

#[repr(C)]
pub struct NomeStr {
    ptr: *const u8,
    len: i32,
}

impl NomeStr {
    /// NUL-TERMINATED AND LENGTH-CARRYING AT ONCE. The NUL is for convenience --
    /// `printf("%s")` works -- and the length is authoritative, because a
    /// document's text may contain a NUL and a C string cannot say so.
    fn new(s: String) -> NomeStr {
        let mut b = s.into_bytes();
        let len = b.len() as i32;
        b.push(0);
        let mut b = b.into_boxed_slice();
        let ptr = b.as_mut_ptr();
        std::mem::forget(b);
        NomeStr { ptr, len }
    }

    fn empty() -> NomeStr {
        NomeStr::new(String::new())
    }
}

/// Package version; never consulted by PDF generation.
#[no_mangle]
pub extern "C" fn nome_version() -> *const std::os::raw::c_char {
    static VERSION: &[u8] = b"0.0.0-dev\0";
    VERSION.as_ptr() as *const std::os::raw::c_char
}

#[no_mangle]
pub unsafe extern "C" fn nome_str_free(s: NomeStr) {
    if !s.ptr.is_null() {
        drop(Vec::from_raw_parts(s.ptr as *mut u8, s.len as usize + 1,
                                 s.len as usize + 1));
    }
}

#[no_mangle]
pub extern "C" fn nome_last_error() -> NomeStr {
    NomeStr::new(LAST_ERROR.with(|e| e.borrow().clone()))
}

/// The last error's kind (D1484): `limit`, `refused`, `tree`, `config`,
/// `executor` or `internal`, the words every SDK uses; empty when the last
/// call succeeded.
#[no_mangle]
pub extern "C" fn nome_last_error_kind() -> NomeStr {
    NomeStr::new(LAST_KIND.with(|e| e.borrow().clone()))
}

/// Records an engine `Error` as the last error, its sentence and its kind.
fn failed(e: &nome_api::Error) {
    LAST_ERROR.with(|x| *x.borrow_mut() = e.message().to_string());
    LAST_KIND.with(|x| *x.borrow_mut() = e.kind().as_str().to_string());
}

/// An entry point's `Result` as the C API answers it: the value, or `absent`
/// with the error recorded (D1484: the library answers errors; nothing here
/// catches a refusal any more).
fn answered<T>(absent: T, r: std::result::Result<T, nome_api::Error>) -> T {
    match r {
        Ok(v) => v,
        Err(e) => { failed(&e); absent }
    }
}

/// Runs `f`, clearing the last error first. The library's entry points answer
/// `Result`s (D1484), which `answered` records; what is still caught here is a
/// panic of this binding's own or an embedder callback's (an expander, a
/// resolver), which must not cross the C ABI: it is an `internal` error.
fn guard<T>(absent: T, f: impl FnOnce() -> T) -> T {
    LAST_ERROR.with(|e| e.borrow_mut().clear());
    LAST_KIND.with(|e| e.borrow_mut().clear());
    match catch_unwind(AssertUnwindSafe(f)) {
        Ok(v) => v,
        Err(p) => {
            let msg = match p.downcast_ref::<&str>() {
                Some(s) => (*s).to_string(),
                None => match p.downcast_ref::<String>() {
                    Some(s) => s.clone(),
                    None => "nome stopped and said nothing".to_string(),
                },
            };
            failed(&nome_api::Error::diagnosed(&msg));
            absent
        }
    }
}

unsafe fn text(p: *const u8, len: i32) -> String {
    if p.is_null() || len <= 0 {
        return String::new();
    }
    String::from_utf8_lossy(std::slice::from_raw_parts(p, len as usize)).into_owned()
}

// --- the config --------------------------------------------------------------

#[no_mangle]
pub extern "C" fn nome_config_new() -> *mut nome_api::Config {
    Box::into_raw(Box::new(nome_api::Config::new()))
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_free(cfg: *mut nome_api::Config) {
    if !cfg.is_null() {
        drop(Box::from_raw(cfg));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_sheet(cfg: *mut nome_api::Config,
                                           css: *const u8, len: i32,
                                           origin: i32) {
    if let Some(k) = cfg.as_mut() {
        let s = text(css, len);
        k.sheet(&s, origin);
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_base_url(cfg: *mut nome_api::Config,
                                              url: *const u8, len: i32) {
    if let Some(k) = cfg.as_mut() {
        k.base_url = text(url, len);
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_viewport(cfg: *mut nome_api::Config,
                                              w: i32, h: i32) {
    if let Some(k) = cfg.as_mut() {
        k.viewport_width = w;
        k.viewport_height = h;
    }
}

#[repr(C)]
pub struct NomeAnswer {
    shadow: *const u8,
    shadow_len: i32,
    children: *const u8,
    children_len: i32,
    state: *const u8,
    state_len: i32,
}

pub type ExpanderFn = extern "C" fn(*mut nome_api::Context, *mut NomeAnswer,
                                    *mut std::ffi::c_void);

/// A `void *` CARRIED THROUGH A CLOSURE, which is the whole reason Rust's
/// `Expander` stopped being a bare `fn` pointer: there was nowhere to put this.
///
/// AND IT IS `Send`-UNSAFE BY CONSTRUCTION AND THAT IS FINE. The core is
/// single-threaded (SPEC §6) and this pointer never leaves the thread that
/// registered it.
struct UserPtr(*mut std::ffi::c_void);

#[no_mangle]
pub unsafe extern "C" fn nome_config_expander(cfg: *mut nome_api::Config,
                                              tag: *const u8, tag_len: i32,
                                              f: ExpanderFn,
                                              user: *mut std::ffi::c_void,
                                              token: *const u8,
                                              token_len: i32) {
    let Some(k) = cfg.as_mut() else { return };
    let name = text(tag, tag_len);
    let u = UserPtr(user);
    let call: nome_api::Expander = Rc::new(move |ctx: &mut nome_api::Context| {
        let mut out = NomeAnswer {
            shadow: std::ptr::null(), shadow_len: 0,
            children: std::ptr::null(), children_len: 0,
            state: std::ptr::null(), state_len: 0,
        };
        f(ctx as *mut nome_api::Context, &mut out, u.0);
        // AND IF THE EXPANDER SAID IT COULD NOT GO ON, THIS IS WHERE THE RUN STOPS.
        //
        // AFTER THE C FRAME HAS RETURNED, which is the whole reason `nome_ctx_fail`
        // sets a flag rather than raising: unwinding Rust through a C frame is
        // undefined, so the expander says so, returns, and nome raises here. What
        // follows is SPEC §2.0.2's error path -- `ReleaseGuard` sweeps the
        // acquisitions and `nome_expand` answers NULL with the message.
        if let Some(why) = FAILED.with(|f| f.borrow_mut().take()) {
            panic!("{}", why);
        }
        nome_api::Answer {
            shadow: text(out.shadow, out.shadow_len),
            children: text(out.children, out.children_len),
            state: text(out.state, out.state_len),
        }
    });
    // A NULL TOKEN IS NOT AN EMPTY ONE (SPEC §2.0.1): no token is itself a token
    // value, so a document recorded under one is stale under the other.
    if token.is_null() {
        k.expander_rc(&name, call, None);
    } else {
        let t = text(token, token_len);
        k.expander_rc(&name, call, Some(&t));
    }
}

// --- generators (BG3b, SPEC §2.0.5) -----------------------------------------
//
// A C generator is three function pointers and a `void *user`, answering STATUS
// CODES, because a C callback cannot raise (unwinding Rust through a C frame is
// undefined): `open` answers 0 and fills the frame and its row source, `next` 1
// with a chunk or 0 at the end, `close` 0; any of them answers -1 for an error,
// its words given first with `nome_gen_fail` (or, in `open`, `nome_ctx_fail`).
// The Rust host does the rest -- the memo, the hint, the charges, close exactly
// once, the `generator-failed` sentence (kin's) -- as for every other host.

#[repr(C)]
pub struct NomeFrame {
    head: *const u8,
    head_len: i32,
    tail: *const u8,
    tail_len: i32,
    state: *const u8,
    state_len: i32,
}

pub type GenOpenFn = extern "C" fn(*mut nome_api::Context, *mut NomeFrame,
                                   *mut *mut std::ffi::c_void, *mut std::ffi::c_void) -> i32;
pub type GenNextFn = extern "C" fn(*mut std::ffi::c_void, i32, *mut *const u8, *mut i32,
                                   *mut std::ffi::c_void) -> i32;
pub type GenCloseFn = Option<extern "C" fn(*mut std::ffi::c_void, *mut std::ffi::c_void) -> i32>;

/// The words of a callback that answered -1: what `nome_gen_fail` (or
/// `nome_ctx_fail`) left, else a sentence saying it said nothing.
fn gen_cause(what: &str) -> nome_api::GenError {
    let why = FAILED.with(|f| f.borrow_mut().take());
    why.unwrap_or_else(|| format!("its {} answered an error and said nothing", what)).into()
}

/// One C row source: the `rows` pointer `open` answered and the callbacks.
struct CRows {
    rows: *mut std::ffi::c_void,
    next: GenNextFn,
    close: GenCloseFn,
    user: *mut std::ffi::c_void,
}

impl nome_api::Generator for CRows {
    fn next(&mut self, want: usize) -> std::result::Result<Option<String>, nome_api::GenError> {
        FAILED.with(|f| f.borrow_mut().take());
        let mut ptr: *const u8 = std::ptr::null();
        let mut len: i32 = 0;
        let want = want.min(i32::MAX as usize) as i32;
        match (self.next)(self.rows, want, &mut ptr, &mut len, self.user) {
            1 => Ok(Some(unsafe { text(ptr, len) })),
            0 => Ok(None),
            _ => Err(gen_cause("next")),
        }
    }
    fn close(&mut self) -> std::result::Result<(), nome_api::GenError> {
        let Some(close) = self.close else { return Ok(()) };
        FAILED.with(|f| f.borrow_mut().take());
        if close(self.rows, self.user) < 0 { Err(gen_cause("close")) } else { Ok(()) }
    }
}

/// Words for a generator callback's -1 (BG3b): kept as the cause in the
/// `generator-failed` sentence the render then answers.
#[no_mangle]
pub unsafe extern "C" fn nome_gen_fail(why: *const u8, len: i32) {
    let msg = text(why, len);
    FAILED.with(|f| *f.borrow_mut() = Some(msg));
}

/// Registers a generator for a tag (BG3b, SPEC §2.0.5). `close` may be NULL.
/// `token` NULL is no token (not an empty one, as `nome_config_expander`);
/// `replayable` non-zero opens the source again for every pass of a render
/// instead of memoising its chunks. Answers 0, or -1 for a NULL config or
/// callback.
#[no_mangle]
pub unsafe extern "C" fn nome_config_generator(cfg: *mut nome_api::Config,
                                               tag: *const u8, tag_len: i32,
                                               open: Option<GenOpenFn>,
                                               next: Option<GenNextFn>,
                                               close: GenCloseFn,
                                               user: *mut std::ffi::c_void,
                                               token: *const u8, token_len: i32,
                                               replayable: i32) -> i32 {
    guard(-1, || {
        let (Some(k), Some(open), Some(next)) = (cfg.as_mut(), open, next) else {
            failed(&nome_api::Error::diagnosed("nome: config: a generator needs a config, an open and a next function"));
            return -1;
        };
        let name = text(tag, tag_len);
        let u = UserPtr(user);
        let opts = nome_api::GenOptions {
            token: if token.is_null() { None } else { Some(text(token, token_len)) },
            replayable: replayable != 0,
        };
        k.generator(&name, move |ctx: &mut nome_api::Context| {
            FAILED.with(|f| f.borrow_mut().take());
            let mut frame = NomeFrame {
                head: std::ptr::null(), head_len: 0,
                tail: std::ptr::null(), tail_len: 0,
                state: std::ptr::null(), state_len: 0,
            };
            let mut rows: *mut std::ffi::c_void = std::ptr::null_mut();
            let rc = open(ctx as *mut nome_api::Context, &mut frame, &mut rows, u.0);
            if rc < 0 {
                return Err(gen_cause("open"));
            }
            // `nome_ctx_fail` inside an `open` that answered 0 fails the open too;
            // the source it answered is still closed (its error dropped), so
            // nothing an open allocated is lost.
            if FAILED.with(|f| f.borrow().is_some()) {
                let cause = gen_cause("open");
                if let Some(c) = close { let _ = c(rows, u.0); }
                FAILED.with(|f| f.borrow_mut().take());
                return Err(cause);
            }
            let f = nome_api::Frame {
                head: text(frame.head, frame.head_len),
                tail: text(frame.tail, frame.tail_len),
                state: text(frame.state, frame.state_len),
            };
            Ok((f, Box::new(CRows { rows, next, close, user: u.0 }) as Box<dyn nome_api::Generator>))
        }, opts);
        0
    })
}

pub type ResolverFn = extern "C" fn(*const u8, i32, *mut i32,
                                    *mut std::ffi::c_void) -> *const u8;

#[no_mangle]
pub unsafe extern "C" fn nome_config_files(cfg:*mut nome_api::Config,root:*const u8,rn:i32,extensions:*const u8,en:i32)->i32 {
    guard(-1, || {let Some(k)=cfg.as_mut() else{return -1};
        let root=text(root,rn);let ext=text(extensions,en);let extensions:Vec<_>=ext.lines().collect();
        let resolver=resources::files(&root,&extensions);k.resolver("file",move |u|resolver(u));0})
}
#[no_mangle]
pub unsafe extern "C" fn nome_config_http(cfg:*mut nome_api::Config,hosts:*const u8,hn:i32,max:i32,timeout:i32,redirects:i32,deny:i32)->i32 {
    guard(-1, || {let Some(k)=cfg.as_mut() else{return -1};let mut options=resources::HttpOptions::default();
        options.allow_hosts=text(hosts,hn).lines().map(str::to_owned).collect();
        if max!=0 {options.max_bytes=max;}if timeout!=0 {options.timeout=timeout;}if redirects>=0 {options.max_redirects=redirects;}options.deny_private_addrs=deny!=0;
        let resolver:Rc<dyn Fn(&str)->resources::Outcome>=Rc::from(resources::http(options));
        for scheme in ["http","https"] {let r=resolver.clone();k.resolver(scheme,move |u|r(u));}0})
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_resolver(cfg: *mut nome_api::Config,
                                              scheme: *const u8, len: i32,
                                              f: ResolverFn,
                                              user: *mut std::ffi::c_void) {
    let Some(k) = cfg.as_mut() else { return };
    let s = text(scheme, len);
    let u = UserPtr(user);
    k.resolver(&s, move |url: &str| {
        let mut n: i32 = 0;
        let p = f(url.as_ptr(), url.len() as i32, &mut n, u.0);
        if p.is_null() {
            // ABSENT AND NOT DEFERRED. "Not yet" is SPEC §5.3 rule 8 and exists
            // for a host that cannot block; this one can, so a resolver that has
            // nothing says so finally.
            return resources::Outcome::Absent;
        }
        resources::Outcome::Found(
            std::slice::from_raw_parts(p, n.max(0) as usize).to_vec())
    });
}

pub type AcquireFn = extern "C" fn(*const u8, i32, *mut std::ffi::c_void)
                                   -> *mut std::ffi::c_void;
pub type ReleaseFn = extern "C" fn(*mut std::ffi::c_void,
                                   *mut std::ffi::c_void);

/// The provider, as the pair SPEC §2.0.2 asks for.
///
/// A THING IS AN `Rc<*mut c_void>` here, so that the identity the release rule is
/// decided by is the ACQUISITION and not the pointer: a provider that answers the
/// same pointer twice has made two acquisitions, and releasing once must give back
/// one of them. Wrapping each answer is what keeps those distinguishable.
struct CProvider {
    acquire: AcquireFn,
    release: ReleaseFn,
    user: UserPtr,
}

impl nome_api::Provider for CProvider {
    fn acquire(&self, key: &str, _options: Option<nome_api::Thing>)
               -> Option<nome_api::Thing> {
        let p = (self.acquire)(key.as_ptr(), key.len() as i32, self.user.0);
        // AND A NULL ANSWER IS STILL AN ACQUISITION (SPEC §2.0.2): every acquire
        // CALL is paired with a release, so a provider can count its own calls.
        let t: nome_api::Thing = Rc::new(PtrThing(p));
        ACQUIRED.with(|a| a.borrow_mut().push((p as usize, t.clone())));
        Some(t)
    }

    fn release(&self, thing: nome_api::Thing) {
        if let Some(p) = thing.downcast_ref::<PtrThing>() {
            (self.release)(p.0, self.user.0);
        }
    }
}

struct PtrThing(*mut std::ffi::c_void);

thread_local! {
    /// THE `Rc` FOR EVERY ACQUISITION, kept so that `nome_ctx_release` can find the
    /// one the document's list holds. A C caller has a `void *` and the release rule
    /// is decided on the `Rc`'s identity, so something has to bridge the two -- and
    /// it is here rather than in the Rust host, because a host whose things are
    /// pointers is this binding and not that one.
    static ACQUIRED: RefCell<Vec<(usize, nome_api::Thing)>> =
        RefCell::new(Vec::new());
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_provider(cfg: *mut nome_api::Config,
                                              acquire: AcquireFn,
                                              release: ReleaseFn,
                                              user: *mut std::ffi::c_void) {
    if let Some(k) = cfg.as_mut() {
        k.provider(Rc::new(CProvider { acquire, release, user: UserPtr(user) }));
    }
}

/// Page-area geometry in LayoutUnits (1/64 CSS px), passed by value.
#[repr(C)]
#[derive(Clone, Copy)]
pub struct NomeMedium {
    inline: i32,
    first_room: i32,
    next_room: i32,
    mode: i32,
    dir: i32,
}

#[no_mangle]
pub extern "C" fn nome_medium_new(inline: i32, first_room: i32, next_room: i32,
                                   mode: i32, dir: i32) -> NomeMedium {
    NomeMedium { inline, first_room, next_room, mode, dir }
}

#[no_mangle]
pub unsafe extern "C" fn nome_render(eng: *const nome_api::Engine,
                                      src: *const u8, len: i32,
                                      m: NomeMedium, out_len: *mut i32) -> *const u8 {
    if !out_len.is_null() { *out_len = 0; }
    let Some(e) = eng.as_ref() else { return std::ptr::null() };
    let s = text(src, len);
    guard(std::ptr::null(), || {
        let rendered = e.render(&s, nome_api::Medium {
            inline: m.inline, first_room: m.first_room, next_room: m.next_room,
            mode: m.mode, dir: m.dir,
        });
        let Some(bytes) = answered(None, rendered.map(Some)) else { return std::ptr::null() };
        let bytes = bytes.into_boxed_slice();
        if !out_len.is_null() { *out_len = bytes.len() as i32; }
        Box::into_raw(bytes) as *const u8
    })
}

/// The writer `nome_render_to` hands the file to (BG1a, D1623): 0 took the
/// bytes, anything else failed and stops the render with `sink-failed`.
pub type NomeWriteFn = unsafe extern "C" fn(user: *mut std::ffi::c_void, bytes: *const u8, len: i32) -> i32;

struct CallbackWriter { write: NomeWriteFn, user: *mut std::ffi::c_void }

impl std::io::Write for CallbackWriter {
    fn write(&mut self, buf: &[u8]) -> std::io::Result<usize> {
        let mut done = 0;
        while done < buf.len() {
            let n = (buf.len() - done).min(i32::MAX as usize);
            let rc = unsafe { (self.write)(self.user, buf[done..].as_ptr(), n as i32) };
            if rc != 0 {
                return Err(std::io::Error::other(format!("the write callback answered {}", rc)));
            }
            done += n;
        }
        Ok(buf.len())
    }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}

/// `nome_render` with the file handed to `write` as it is made; see nome.h.
#[no_mangle]
pub unsafe extern "C" fn nome_render_to(eng: *const nome_api::Engine,
                                        src: *const u8, len: i32, m: NomeMedium,
                                        write: Option<NomeWriteFn>, user: *mut std::ffi::c_void) -> i32 {
    let Some(e) = eng.as_ref() else { return -1 };
    let Some(write) = write else { return -1 };
    let s = text(src, len);
    guard(-1, || {
        let mut w = CallbackWriter { write, user };
        let rendered = e.render_to(&mut w, &s, nome_api::Medium {
            inline: m.inline, first_room: m.first_room, next_room: m.next_room,
            mode: m.mode, dir: m.dir,
        });
        answered(-1, rendered.map(|_| 0))
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_setting(cfg: *mut nome_api::Config,
    name: *const u8, name_len: i32, value: *const u8, value_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    guard(-1, || answered(-1, k.setting(&text(name, name_len), &text(value, value_len)).map(|_| 0)))
}

/// The press's ICC profile (B13); see `nome_config_output_intent` in nome.h.
#[no_mangle]
pub unsafe extern "C" fn nome_config_output_intent(cfg: *mut nome_api::Config,
    profile: *const u8, profile_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let bytes = if profile.is_null() || profile_len <= 0 { Vec::new() }
                else { std::slice::from_raw_parts(profile, profile_len as usize).to_vec() };
    guard(-1, || answered(-1, k.output_intent(&bytes).map(|_| 0)))
}

/// A file the PDF carries (D1300); see `nome_config_attach` in nome.h.
#[no_mangle]
pub unsafe extern "C" fn nome_config_attach(cfg: *mut nome_api::Config,
    name: *const u8, name_len: i32, data: *const u8, data_len: i32,
    mime: *const u8, mime_len: i32, relationship: *const u8, rel_len: i32,
    description: *const u8, desc_len: i32, modified: *const u8, mod_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let bytes = if data.is_null() || data_len <= 0 { Vec::new() }
                else { std::slice::from_raw_parts(data, data_len as usize).to_vec() };
    guard(-1, || answered(-1, k.attach(&text(name, name_len), &bytes, &text(mime, mime_len), &text(relationship, rel_len),
                 &text(description, desc_len), &text(modified, mod_len)).map(|_| 0)))
}

/// A registration's outcome as the C API answers one (B22): 0, or -1 with
/// kin's reason in `nome_last_error` and the config unchanged.
fn registered(outcome: std::result::Result<(), nome_api::Error>) -> i32 {
    answered(-1, outcome.map(|_| 0))
}

unsafe fn owned(p: *const u8, len: i32) -> Vec<u8> {
    if p.is_null() || len <= 0 { Vec::new() } else { std::slice::from_raw_parts(p, len as usize).to_vec() }
}

/// A hyphenation dictionary (B15, D1364; B22); see `nome_config_hyphenation`.
#[no_mangle]
pub unsafe extern "C" fn nome_config_hyphenation(cfg: *mut nome_api::Config,
    tag: *const u8, tag_len: i32, format: *const u8, format_len: i32,
    data: *const u8, data_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let bytes = owned(data, data_len);
    let (t, f) = (text(tag, tag_len), text(format, format_len));
    guard(-1, || registered(k.hyphenation(&t, &f, &bytes)))
}

/// A segmentation word list (B14/B15, D1373; B22); see `nome_config_segmentation`.
#[no_mangle]
pub unsafe extern "C" fn nome_config_segmentation(cfg: *mut nome_api::Config,
    tag: *const u8, tag_len: i32, format: *const u8, format_len: i32,
    data: *const u8, data_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let bytes = owned(data, data_len);
    let (t, f) = (text(tag, tag_len), text(format, format_len));
    guard(-1, || registered(k.segmentation(&t, &f, &bytes)))
}

/// A resource pack (B15, D1370; B22); see `nome_config_pack`.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack(cfg: *mut nome_api::Config,
    data: *const u8, data_len: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let bytes = owned(data, data_len);
    guard(-1, || registered(k.pack(&bytes)))
}

#[no_mangle]
pub unsafe extern "C" fn nome_config_limit(cfg: *mut nome_api::Config,
    name: *const u8, name_len: i32, value: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    guard(-1, || answered(-1, k.limit(&text(name, name_len), value).map(|_| 0)))
}

// THE ENTROPY PORT FIXED, FOR TESTS (D1415): an encrypting emit then reads
// `seed`'s eight bytes, little-endian, repeated, instead of the platform's
// CSPRNG -- on this config alone. Never in production.
#[no_mangle]
pub unsafe extern "C" fn nome_config_fixed_entropy(cfg: *mut nome_api::Config, seed: i64) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    guard(-1, || { k.fixed_entropy(seed); 0 })
}

// THE EXECUTOR (PP0, D1472): where a render's independent units run. The
// embedder's pool calls `job(job_ctx, i)` once for every i in [0, n), on any
// threads, and returns when all have returned. A RUST PANIC NEVER REACHES THE
// EMBEDDER'S FRAMES: each unit's panic is caught inside `job` (rule 1), kept
// in the unit's slot, and resumed on the rendering thread after the join, where
// the entry point's own guard turns it into an error. NULL is the serial default.
pub type NomeJob = unsafe extern "C" fn(*mut std::ffi::c_void, i32);
pub type NomeExecutorFn = Option<unsafe extern "C" fn(*mut std::ffi::c_void, i32, NomeJob, *mut std::ffi::c_void)>;

/// A C executor and its `user` pointer. SEND AND SYNC BY THE EMBEDDER'S
/// PROMISE, which `nome.h` states: the function may be called from any
/// thread that renders, and `user` is its to make safe.
struct CExecutor(unsafe extern "C" fn(*mut std::ffi::c_void, i32, NomeJob, *mut std::ffi::c_void), *mut std::ffi::c_void);
unsafe impl Send for CExecutor {}
unsafe impl Sync for CExecutor {}

unsafe extern "C" fn nome_job_trampoline(ctx: *mut std::ffi::c_void, i: i32) {
    if ctx.is_null() || i < 0 { return; }
    let job = &*(ctx as *const &(dyn Fn(usize) + Sync));
    // `par_for` already catches a unit's panic; this is the backstop for the
    // one it raises itself (an index past `n`), which the count then reports.
    let _ = catch_unwind(AssertUnwindSafe(|| job(i as usize)));
}

impl nome_api::Executor for CExecutor {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)) {
        let at: &(dyn Fn(usize) + Sync) = job;
        let ctx = &at as *const &(dyn Fn(usize) + Sync) as *mut std::ffi::c_void;
        unsafe { (self.0)(self.1, n as i32, nome_job_trampoline, ctx) }
    }
}

/// Sets the config's executor; `f` NULL restores the serial default.
#[no_mangle]
pub unsafe extern "C" fn nome_config_executor(cfg: *mut nome_api::Config, f: NomeExecutorFn,
    user: *mut std::ffi::c_void) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    guard(-1, || {
        k.executor(f.map(|f| std::sync::Arc::new(CExecutor(f, user)) as std::sync::Arc<dyn nome_api::Executor>));
        0
    })
}

/// The stock executor at `threads` workers (Rust's `ThreadsExecutor`); 0 or 1
/// is the serial default. Negative is refused.
#[no_mangle]
pub unsafe extern "C" fn nome_config_threads(cfg: *mut nome_api::Config, threads: i32) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    if threads < 0 {
        failed(&nome_api::Error::config("threads is 0 (serial) or more"));
        return -1;
    }
    guard(-1, || { k.threads(threads as usize); 0 })
}

// --- the raster port (seam v3) ---------------------------------------------------
//
// docs/raster-backend.md: a C raster backend is a `nome_raster_backend` table of
// callbacks. `open` makes a session handle (a pointer C keeps); `define` gives
// it a resource, `render` fills `dst` for a unit, `notice` hears a sentence a
// unit, `close` ends it. Each answers 0, or nonzero with a NUL-terminated
// reason in `error`; the failure is `raster-backend-failed`.
use std::os::raw::c_char;
use std::ffi::c_void;

#[repr(C)]
pub struct NomeRasterFrameFormat {
    pub sample: *const c_char, pub alpha: *const c_char, pub primaries: *const c_char,
    pub transfer: *const c_char, pub compositing: *const c_char, pub reference_white: u32,
}
#[repr(C)]
pub struct NomeRasterRect { pub x0: i32, pub y0: i32, pub x1: i32, pub y1: i32 }
#[repr(C)]
pub struct NomeRasterUnit {
    pub kind: *const c_char, pub index: i32, pub width: u32, pub height: u32, pub dpi: u32,
    pub format: NomeRasterFrameFormat, pub surface: u64, pub frame: u64, pub previous: u64,
    pub damage: *const NomeRasterRect, pub damage_count: i32, pub tape: *const u8, pub tape_len: usize,
}
#[repr(C)]
pub struct NomeRasterResource {
    pub id: u64, pub kind: *const c_char, pub width: u32, pub height: u32, pub flags: u32,
    pub data: *const u8, pub data_len: usize,
}
type ROpen = unsafe extern "C" fn(*mut c_void, *mut *mut c_void, *mut c_char, i32) -> i32;
type RDefine = unsafe extern "C" fn(*mut c_void, *const NomeRasterResource, *mut c_char, i32) -> i32;
type RRender = unsafe extern "C" fn(*mut c_void, *const NomeRasterUnit, *mut u8, usize, *mut c_char, i32) -> i32;
type RNotice = unsafe extern "C" fn(*mut c_void, *const c_char, i32);
type RClose = unsafe extern "C" fn(*mut c_void);
#[repr(C)]
pub struct NomeRasterBackend {
    pub user: *mut c_void, pub name: *const c_char, pub capabilities: *const c_char, pub serial: i32,
    pub open: Option<ROpen>, pub define: Option<RDefine>, pub render: Option<RRender>,
    pub notice: Option<RNotice>, pub close: Option<RClose>,
}

#[derive(Clone, Copy)]
struct CRasterFns {
    user: *mut c_void, open: ROpen, define: RDefine, render: RRender, notice: Option<RNotice>, close: Option<RClose>,
}
struct CRaster { name: String, caps: Vec<String>, serial: bool, fns: CRasterFns }
unsafe impl Send for CRaster {}
unsafe impl Sync for CRaster {}
struct CRasterSession { handle: *mut c_void, fns: CRasterFns }
unsafe impl Send for CRasterSession {}
unsafe impl Sync for CRasterSession {}

fn reason(why: &[u8], rc: i32) -> String {
    let end = why.iter().position(|&b| b == 0).unwrap_or(why.len());
    let text = String::from_utf8_lossy(&why[..end]).into_owned();
    if text.is_empty() { format!("it answered {}", rc) } else { text }
}
fn cstr(s: &str) -> std::ffi::CString {
    std::ffi::CString::new(s.replace('\0', "")).unwrap_or_default()
}

impl nome_api::RasterBackend for CRaster {
    fn name(&self) -> &str { &self.name }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }
    fn concurrency(&self) -> nome_api::RasterConcurrency {
        if self.serial { nome_api::RasterConcurrency::Serial } else { nome_api::RasterConcurrency::Concurrent }
    }
    fn open(&self) -> Result<Box<dyn nome_api::RasterSession>, String> {
        let mut why = vec![0u8; 512];
        let mut handle: *mut c_void = std::ptr::null_mut();
        let rc = unsafe { (self.fns.open)(self.fns.user, &mut handle, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        Ok(Box::new(CRasterSession { handle, fns: self.fns }))
    }
}

impl nome_api::RasterSession for CRasterSession {
    fn define(&self, r: &nome_api::RasterResource) -> Result<(), String> {
        let kind = cstr(&r.kind);
        let res = NomeRasterResource { id: r.id, kind: kind.as_ptr(), width: r.width, height: r.height, flags: r.flags,
                                       data: r.data.as_ptr(), data_len: r.data.len() };
        let mut why = vec![0u8; 512];
        let rc = unsafe { (self.fns.define)(self.handle, &res, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        Ok(())
    }
    fn render(&self, u: &nome_api::RasterUnit, dst: &mut [u8]) -> Result<(), String> {
        let (kind, sample, alpha, primaries, transfer, compositing) =
            (cstr(&u.kind), cstr(&u.format.sample), cstr(&u.format.alpha), cstr(&u.format.primaries),
             cstr(&u.format.transfer), cstr(&u.format.compositing));
        let rects: Vec<NomeRasterRect> = u.damage.as_ref().map(|d| d.regions.iter()
            .map(|r| NomeRasterRect { x0: r.x0, y0: r.y0, x1: r.x1, y1: r.y1 }).collect()).unwrap_or_default();
        let unit = NomeRasterUnit {
            kind: kind.as_ptr(), index: u.index, width: u.width, height: u.height, dpi: u.dpi,
            format: NomeRasterFrameFormat { sample: sample.as_ptr(), alpha: alpha.as_ptr(), primaries: primaries.as_ptr(),
                                       transfer: transfer.as_ptr(), compositing: compositing.as_ptr(),
                                       reference_white: u.format.reference_white },
            surface: u.surface, frame: u.frame,
            previous: u.damage.as_ref().map(|d| d.previous).unwrap_or(0),
            damage: if u.damage.is_some() { rects.as_ptr() } else { std::ptr::null() },
            damage_count: if u.damage.is_some() { rects.len() as i32 } else { -1 },
            tape: u.tape.as_ptr(), tape_len: u.tape.len(),
        };
        let mut why = vec![0u8; 512];
        let rc = unsafe { (self.fns.render)(self.handle, &unit, dst.as_mut_ptr(), dst.len(), why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        Ok(())
    }
    fn notice(&self, note: &str) {
        if let Some(f) = self.fns.notice { unsafe { f(self.handle, note.as_ptr() as *const c_char, note.len() as i32) } }
    }
    fn close(&self) {
        if let Some(f) = self.fns.close { unsafe { f(self.handle) } }
    }
}

unsafe fn c_text(p: *const c_char) -> String {
    if p.is_null() { String::new() } else { std::ffi::CStr::from_ptr(p).to_string_lossy().into_owned() }
}

/// Sets the config's raster backend from a table of callbacks (copied; its
/// name and capabilities are NUL-terminated, the capabilities raster tape
/// words separated by spaces or commas). NULL restores the built-in.
/// `open`, `define` and `render` are required.
#[no_mangle]
pub unsafe extern "C" fn nome_config_raster_backend(cfg: *mut nome_api::Config, backend: *const NomeRasterBackend) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let Some(b) = backend.as_ref() else {
        return guard(-1, || { k.raster_backend(None); 0 });
    };
    let (Some(open), Some(define), Some(render)) = (b.open, b.define, b.render) else {
        failed(&nome_api::Error::config("a raster backend needs open, define and render"));
        return -1;
    };
    let name = c_text(b.name);
    let words: Vec<String> = c_text(b.capabilities)
        .split(|c: char| c == ',' || c.is_whitespace()).filter(|w| !w.is_empty()).map(|w| w.to_string()).collect();
    let r = CRaster { name, caps: words, serial: b.serial != 0,
                      fns: CRasterFns { user: b.user, open, define, render, notice: b.notice, close: b.close } };
    guard(-1, || { k.raster_backend(Some(std::sync::Arc::new(r))); 0 })
}

/// The built-in rasteriser behind the port (`builtin-tape`), the reference.
#[no_mangle]
pub unsafe extern "C" fn nome_config_raster_builtin_tape(cfg: *mut nome_api::Config) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    guard(-1, || { k.raster_backend(Some(std::sync::Arc::new(nome_api::TapeBackend))); 0 })
}

// --- the engine and the document ---------------------------------------------

#[no_mangle]
pub unsafe extern "C" fn nome_engine_new(cfg: *const nome_api::Config)
                                         -> *mut nome_api::Engine {
    match cfg.as_ref() {
        None => std::ptr::null_mut(),
        Some(k) => Box::into_raw(Box::new(nome_api::Engine::new(k))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_engine_free(eng: *mut nome_api::Engine) {
    if !eng.is_null() {
        drop(Box::from_raw(eng));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_expand(eng: *const nome_api::Engine,
                                     src: *const u8, len: i32)
                                     -> *mut nome_api::Document {
    let Some(e) = eng.as_ref() else { return std::ptr::null_mut() };
    let s = text(src, len);
    guard(std::ptr::null_mut(), || match e.expand(&s) {
        Ok(d) => Box::into_raw(Box::new(d)),
        Err(x) => { failed(&x); std::ptr::null_mut() }
    })
}

// --- the built DOM, the document input (D1467) --------------------------------
//
// A front end -- nome's HTML parser (`nome_expand`), its XHTML reader, or a
// parser the embedder brings -- builds a tree and `nome_expand_tree` expands it.
// Every id is an int32 node; -1 is a refusal with the sentence in
// `nome_last_error`.

fn tree_fail(why: String) -> i32 {
    LAST_ERROR.with(|e| *e.borrow_mut() = why);
    LAST_KIND.with(|e| *e.borrow_mut() = "tree".to_string());
    -1
}

#[no_mangle]
pub extern "C" fn nome_tree_new(xml: i32) -> *mut nome_api::TreeBuilder {
    Box::into_raw(Box::new(nome_api::TreeBuilder::new(xml != 0)))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_free(t: *mut nome_api::TreeBuilder) {
    if !t.is_null() {
        drop(Box::from_raw(t));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_document(t: *const nome_api::TreeBuilder) -> i32 {
    match t.as_ref() { Some(t) => t.document(), None => -1 }
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_element(t: *mut nome_api::TreeBuilder, ns: *const u8, ns_len: i32,
                                           name: *const u8, name_len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let (ns, name) = (text(ns, ns_len), text(name, name_len));
    guard(-1, || match t.element(&ns, &name) { Ok(n) => n, Err(e) => tree_fail(e.to_string()) })
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_attr(t: *mut nome_api::TreeBuilder, el: i32, ns: *const u8, ns_len: i32,
                                        name: *const u8, name_len: i32,
                                        value: *const u8, value_len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let (ns, name, value) = (text(ns, ns_len), text(name, name_len), text(value, value_len));
    guard(-1, || match t.attr(el, &ns, &name, &value) { Ok(()) => 0, Err(e) => tree_fail(e.to_string()) })
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_text(t: *mut nome_api::TreeBuilder, data: *const u8, len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let data = text(data, len);
    guard(-1, || t.text(&data))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_comment(t: *mut nome_api::TreeBuilder, data: *const u8, len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let data = text(data, len);
    guard(-1, || t.comment(&data))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_pi(t: *mut nome_api::TreeBuilder, target: *const u8, target_len: i32,
                                      data: *const u8, data_len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let (target, data) = (text(target, target_len), text(data, data_len));
    guard(-1, || match t.processing_instruction(&target, &data) { Ok(n) => n, Err(e) => tree_fail(e.to_string()) })
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_doctype(t: *mut nome_api::TreeBuilder, name: *const u8, name_len: i32,
                                           public_id: *const u8, public_len: i32,
                                           system_id: *const u8, system_len: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    let (name, p, s) = (text(name, name_len), text(public_id, public_len), text(system_id, system_len));
    guard(-1, || t.doctype(&name, &p, &s))
}

#[no_mangle]
pub unsafe extern "C" fn nome_tree_append(t: *mut nome_api::TreeBuilder, parent: i32, child: i32) -> i32 {
    let Some(t) = t.as_mut() else { return -1 };
    guard(-1, || match t.append(parent, child) { Ok(()) => 0, Err(e) => tree_fail(e.to_string()) })
}

/// THE XHTML COMPILER (D1468): the document's BYTES (UTF-8 or BOM-marked
/// UTF-16, so not a C string) into an XML tree, or NULL with the line, column
/// and reason in `nome_last_error`. Absent from a library built with the
/// `noxhtml` feature, and `nome.h` hides it under `NOME_NO_XHTML`.
///
/// D1534: COMPILED FOR AN ENGINE (`Engine::compile`, D1499), so the config's
/// `entities` limit and every other bound a compile reaches are the engine's.
/// Nothing is installed on the thread between calls (D1495): a compile with no
/// engine could only read the defaults.
#[cfg(not(feature = "noxhtml"))]
#[no_mangle]
pub unsafe extern "C" fn nome_compile_xhtml(eng: *const nome_api::Engine, src: *const u8,
                                            len: i32) -> *mut nome_api::TreeBuilder {
    let Some(e) = eng.as_ref() else { return std::ptr::null_mut() };
    let bytes: &[u8] = if src.is_null() || len <= 0 { &[] } else { std::slice::from_raw_parts(src, len as usize) };
    guard(std::ptr::null_mut(), || {
        match e.compile(&nome_api::XhtmlCompiler, bytes) {
            Ok(t) => Box::into_raw(Box::new(t)),
            Err(e) => { failed(&e); std::ptr::null_mut() }
        }
    })
}

/// Stage 0 and stage 1 on a built tree. CONSUMES the tree, which is freed
/// whether or not a document comes back.
#[no_mangle]
pub unsafe extern "C" fn nome_expand_tree(eng: *const nome_api::Engine,
                                          t: *mut nome_api::TreeBuilder) -> *mut nome_api::Document {
    if t.is_null() { return std::ptr::null_mut() }
    let tree = *Box::from_raw(t);
    let Some(e) = eng.as_ref() else { return std::ptr::null_mut() };
    guard(std::ptr::null_mut(), || match e.expand_tree(tree) {
        Ok(d) => Box::into_raw(Box::new(d)),
        Err(x) => { failed(&x); std::ptr::null_mut() }
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_document_free(doc: *mut nome_api::Document) {
    if !doc.is_null() {
        drop(Box::from_raw(doc));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_resolve(doc: *mut nome_api::Document,
                                      eng: *const nome_api::Engine) -> i32 {
    let (Some(d), Some(e)) = (doc.as_mut(), eng.as_ref()) else { return -1 };
    guard(-1, || answered(-1, d.resolve(e)))
}

// --- what a document answers -------------------------------------------------


#[no_mangle]
pub unsafe extern "C" fn nome_elements(doc: *mut nome_api::Document,
                                       out_len: *mut i32) -> *mut i32 {
    let Some(d) = doc.as_mut() else { return std::ptr::null_mut() };
    let v = guard(Vec::new(), || d.elements());
    let n = v.len() as i32;
    if !out_len.is_null() {
        *out_len = n;
    }
    let mut b = v.into_boxed_slice();
    let p = b.as_mut_ptr();
    std::mem::forget(b);
    p
}

#[no_mangle]
pub unsafe extern "C" fn nome_i32s_free(p: *mut i32, len: i32) {
    if !p.is_null() {
        drop(Vec::from_raw_parts(p, len as usize, len as usize));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_document_element(doc: *mut nome_api::Document)
                                               -> i32 {
    match doc.as_mut() {
        None => -1,
        Some(d) => guard(-1, || d.document_element()),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_quirks(doc: *mut nome_api::Document) -> i32 {
    match doc.as_mut() {
        None => 0,
        Some(d) => if d.quirks() { 1 } else { 0 },
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_tag_name(doc: *mut nome_api::Document, el: i32)
                                       -> NomeStr {
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.tag_name(el))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_attr(doc: *mut nome_api::Document, el: i32,
                                   name: *const u8, len: i32) -> NomeStr {
    let n = text(name, len);
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.attr(el, &n))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_child_text(doc: *mut nome_api::Document, el: i32)
                                         -> NomeStr {
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.child_text(el))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_shadow_text(doc: *mut nome_api::Document, el: i32)
                                          -> NomeStr {
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.shadow_text(el))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_shadow_root(doc: *mut nome_api::Document, el: i32)
                                          -> i32 {
    match doc.as_mut() {
        None => -1,
        Some(d) => guard(-1, || d.shadow_root(el)),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_value(doc: *mut nome_api::Document, el: i32,
                                    prop: *const u8, len: i32) -> NomeStr {
    let p = text(prop, len);
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.value(el, &p))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_registry_comment(doc: *mut nome_api::Document)
                                               -> NomeStr {
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(), || NomeStr::new(d.registry_comment())),
    }
}

/// The lazy-expansion diagnostic (BG2a, D1642; SPEC 2.0.4), after `nome_resolve`.
#[no_mangle]
pub unsafe extern "C" fn nome_lazy_eligibility(doc: *mut nome_api::Document,
                                               eng: *const nome_api::Engine) -> NomeStr {
    let (Some(d), Some(e)) = (doc.as_mut(), eng.as_ref()) else { return NomeStr::empty() };
    guard(NomeStr::empty(), || NomeStr::new(d.lazy_eligibility(e)))
}

#[no_mangle]
pub unsafe extern "C" fn nome_expanded(doc: *mut nome_api::Document, el: i32)
                                       -> i32 {
    match doc.as_mut() {
        None => 0,
        Some(d) => guard(0, || d.expanded(el)),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_expanded_state(doc: *mut nome_api::Document,
                                             el: i32) -> NomeStr {
    match doc.as_mut() {
        None => NomeStr::empty(),
        Some(d) => guard(NomeStr::empty(),
                         || NomeStr::new(d.expanded_state(el))),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_outstanding(doc: *mut nome_api::Document) -> i32 {
    match doc.as_mut() {
        None => 0,
        Some(d) => d.outstanding(),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_resource_bytes(doc: *mut nome_api::Document)
                                             -> i64 {
    match doc.as_mut() {
        None => 0,
        Some(d) => d.resource_bytes(),
    }
}

// --- what an expander may ask ------------------------------------------------

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_element(ctx: *mut nome_api::Context) -> i32 {
    match ctx.as_ref() {
        None => -1,
        Some(c) => c.element(),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_tag_name(ctx: *mut nome_api::Context)
                                           -> NomeStr {
    match ctx.as_mut() {
        None => NomeStr::empty(),
        Some(c) => NomeStr::new(c.tag_name()),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_attr(ctx: *mut nome_api::Context,
                                       name: *const u8, len: i32) -> NomeStr {
    let n = text(name, len);
    match ctx.as_mut() {
        None => NomeStr::empty(),
        Some(c) => NomeStr::new(c.attr(&n)),
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_live(ctx: *mut nome_api::Context) -> i32 {
    match ctx.as_mut() {
        None => 0,
        Some(c) => if c.live() { 1 } else { 0 },
    }
}

/// BORROWED AND NOT OWNED, which is this one function's exception to rule 2 -- and
/// it is the caller's own document rather than a new one, so there is nothing to
/// free. Valid until the expander returns.
#[no_mangle]
pub unsafe extern "C" fn nome_ctx_document(ctx: *mut nome_api::Context)
                                           -> *mut nome_api::Document {
    match ctx.as_mut() {
        None => std::ptr::null_mut(),
        Some(c) => c.document() as *mut nome_api::Document,
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_state(ctx: *mut nome_api::Context, node: i32,
                                        out_has: *mut i32) -> NomeStr {
    let Some(c) = ctx.as_mut() else { return NomeStr::empty() };
    let (st, has) = c.state(node);
    if !out_has.is_null() {
        *out_has = if has { 1 } else { 0 };
    }
    NomeStr::new(st)
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_resource(ctx: *mut nome_api::Context,
                                           reference: *const u8, len: i32,
                                           out_len: *mut i32) -> *const u8 {
    let Some(c) = ctx.as_mut() else { return std::ptr::null() };
    let r = text(reference, len);
    let got = guard(None, || c.resource(&r));
    match got {
        None => std::ptr::null(),
        Some(b) => {
            if !out_len.is_null() {
                *out_len = b.len() as i32;
            }
            let mut boxed = b.into_boxed_slice();
            let p = boxed.as_mut_ptr();
            std::mem::forget(boxed);
            p
        }
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_bytes_free(p: *const u8, len: i32) {
    if !p.is_null() {
        drop(Vec::from_raw_parts(p as *mut u8, len as usize, len as usize));
    }
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_acquire(ctx: *mut nome_api::Context,
                                          key: *const u8, len: i32)
                                          -> *mut std::ffi::c_void {
    let Some(c) = ctx.as_mut() else { return std::ptr::null_mut() };
    let k = text(key, len);
    let thing = guard(None, || c.acquire(&k, None));
    // THE THING THE PROVIDER ANSWERED, unwrapped back to its pointer. The `Rc`
    // that wraps it stays in the document's list, which is what the release rule
    // is decided on.
    match thing.as_ref().and_then(|t| t.downcast_ref::<PtrThing>()) {
        Some(p) => p.0,
        None => std::ptr::null_mut(),
    }
}

/// A SECOND RELEASE IS A NO-OP (SPEC §2.0.2), and this is where that is decided:
/// the document holds the acquisitions and answers whether this one was still out.
#[no_mangle]
pub unsafe extern "C" fn nome_ctx_release(ctx: *mut nome_api::Context,
                                          thing: *mut std::ffi::c_void) {
    let Some(c) = ctx.as_mut() else { return };
    // THE LAST MATCHING ACQUISITION, not the first: acquiring one key twice and
    // releasing once gives back the later one, so what stays outstanding is the one
    // held longest.
    //
    // AND THE DIRECTION CANNOT BE OBSERVED, for the reason D804 gives one layer up:
    // two rows only collide when the provider answered the SAME POINTER twice, and a
    // provider that does has made the two indistinguishable itself. A mutation that
    // scans forward survives `bb capi`, correctly.
    let found = ACQUIRED.with(|a| {
        let mut a = a.borrow_mut();
        let at = a.iter().rposition(|(p, _)| *p == thing as usize);
        match at {
            None => None,
            Some(i) => Some(a.remove(i).1),
        }
    });
    if let Some(t) = found {
        c.release(&t);
    }
}

/// An expander saying it cannot go on -- SPEC §2.0.2's "including when the run ends
/// in an error", from the embedder's side.
///
/// WHY THE C API NEEDS THIS AND THE OTHERS DO NOT: an expander in Go, Java, C# or
/// Rust fails by raising, and its own language carries that out through nome's frames
/// to the sweep. A C callback cannot -- unwinding Rust through a C frame is
/// undefined -- so without this, a C embedder whose data source was down had no way
/// to stop a run, and the one half of the lifecycle that says "even in an error" had
/// no trigger on this side at all.
///
/// RECORDED AND NOT RAISED: the expander returns first, and nome raises once the C
/// frame is gone. What it answers is discarded.
#[no_mangle]
pub unsafe extern "C" fn nome_ctx_fail(_ctx: *mut nome_api::Context,
                                       why: *const u8, len: i32) {
    let msg = text(why, len);
    FAILED.with(|f| {
        *f.borrow_mut() = Some(if msg.is_empty() {
            "an expander stopped the run and said nothing".to_string()
        } else {
            msg
        })
    });
}

#[no_mangle]
pub unsafe extern "C" fn nome_ctx_expand(ctx: *mut nome_api::Context,
                                         node: i32, out_state: *mut NomeStr,
                                         out_has: *mut i32,
                                         out_live: *mut i32) -> i32 {
    let Some(c) = ctx.as_mut() else { return -1 };
    // A CYCLE IS A REFUSAL AND IT RAISES, so this is the one context call that has
    // to catch: -1 and a message, rather than an outcome an embedder could mistake
    // for an answer.
    let r = guard(None, || Some(e_expand(c, node)));
    match r {
        None => -1,
        Some((code, st, has, live)) => {
            if !out_state.is_null() {
                *out_state = NomeStr::new(st);
            }
            if !out_has.is_null() {
                *out_has = if has { 1 } else { 0 };
            }
            if !out_live.is_null() {
                *out_live = if live { 1 } else { 0 };
            }
            code
        }
    }
}

fn e_expand(c: &mut nome_api::Context, node: i32)
            -> (i32, String, bool, bool) {
    let r = c.expand(node);
    let code = match r.outcome {
        nome_api::Outcome::Expanded => 0,
        nome_api::Outcome::AlreadyExpanded => 1,
        nome_api::Outcome::NoExpander => 2,
        nome_api::Outcome::NotCustom => 3,
    };
    (code, r.state, r.has_state, r.live)
}

// --- pack requests (B15, D1462) ------------------------------------------------
//
// emon's C pack hook, for nome: the library's `packs::Packs` (Rust) with the
// curl fetcher, the content-addressed cache, and three C callbacks called
// inline on the rendering thread. Every string in a struct handed to a
// callback is NUL-terminated and borrowed for the call.

#[repr(C)]
pub struct NomePackRequest {
    reason: *const std::ffi::c_char, want: *const std::ffi::c_char, kind: *const std::ffi::c_char,
    pack: *const std::ffi::c_char, tag: *const std::ffi::c_char, format: *const std::ffi::c_char,
    sha256: *const std::ffi::c_char, licence: *const std::ffi::c_char, version: *const std::ffi::c_char,
    fallback: *const std::ffi::c_char, bytes: i64, redistributable: i32,
    urls: *const *const std::ffi::c_char, url_count: i32,
}

/// D1488: `size`, `read_at` and `source` after the three fields a hook has
/// always filled: a source read by offset instead of bytes. nome zeroes them
/// before the hook, so a hook built before never sets them.
#[repr(C)]
pub struct NomePackDecision {
    action: i32, data: *const u8, len: i32,
    size: i64, read_at: Option<extern "C" fn(*mut std::ffi::c_void, i64, *mut u8, i64) -> i64>, source: *mut std::ffi::c_void,
}

/// A C hook's source (D1488): its size and its `read_at`, which answers how
/// many bytes it read, 0 at the end, or -1 for an error.
struct CPackSource { size: i64, read_at: extern "C" fn(*mut std::ffi::c_void, i64, *mut u8, i64) -> i64, source: UserPtr }
impl nome_api::packs::PackSource for CPackSource {
    fn size(&self) -> u64 { self.size.max(0) as u64 }
    fn read_at(&self, offset: u64, buf: &mut [u8]) -> std::io::Result<usize> {
        let n = (self.read_at)(self.source.0, offset as i64, buf.as_mut_ptr(), buf.len() as i64);
        if n < 0 || n as usize > buf.len() { return Err(std::io::Error::new(std::io::ErrorKind::Other, "the source read_at failed")); }
        Ok(n as usize)
    }
}

#[repr(C)]
pub struct NomePackStatus {
    pack: *const std::ffi::c_char, state: i32, done: i64, total: i64,
    mirror: *const std::ffi::c_char, reason: *const std::ffi::c_char, source: *const std::ffi::c_char,
}

#[repr(C)]
pub struct NomePackEvent {
    kind: i32, pack: *const std::ffi::c_char, done: i64, total: i64,
    mirror: *const std::ffi::c_char, message: *const std::ffi::c_char,
}

pub type PackNeededFn = Option<extern "C" fn(*mut std::ffi::c_void, *const NomePackRequest, *mut NomePackDecision)>;
pub type PackStatusFn = Option<extern "C" fn(*mut std::ffi::c_void, *const NomePackStatus)>;
pub type PackEventFn = Option<extern "C" fn(*mut std::ffi::c_void, *const NomePackEvent) -> i32>;

fn cs(s: &str) -> std::ffi::CString { std::ffi::CString::new(s.replace('\0', "")).unwrap_or_default() }

/// Who answers a config's pack requests; see `nome_config_packs`.
#[no_mangle]
pub unsafe extern "C" fn nome_config_packs(cfg: *mut nome_api::Config, mode: i32,
    cache_dir: *const u8, cache_len: i32, mirrors: *const u8, mirrors_len: i32, replace: i32,
    hook: PackNeededFn, status: PackStatusFn, event: PackEventFn, user: *mut std::ffi::c_void) -> i32 {
    use nome_api::packs::*;
    let Some(k) = cfg.as_mut() else { return -1 };
    let (dir, list) = (text(cache_dir, cache_len), text(mirrors, mirrors_len));
    let default_dir = cache_dir.is_null();
    guard(-1, || {
        // D1473: NOME_PACKS_REQUIRED (16) or'd in makes a failed request fail the render.
        let required = mode & 16 != 0;
        let mode = match mode & !16 { 1 => Mode::Never, 2 => Mode::Cache, 3 => Mode::Auto,
            _ => { failed(&nome_api::Error::config("mode is 1 (never), 2 (cache) or 3 (auto), with 16 (required) or'd in or not")); return -1; } };
        let mut p = Packs::new().mode(mode).required(required).fetcher(http_fetcher());
        if !default_dir { p = p.cache_dir(if dir.is_empty() { None } else { Some(dir.into()) }); }
        let names: Vec<&str> = list.lines().filter(|l| !l.is_empty()).collect();
        if !names.is_empty() { p = p.mirrors(&names, replace != 0); }
        if let Some(f) = hook {
            let u = UserPtr(user);
            p = p.on_pack_needed(move |r: &PackRequest| {
                let f8 = [&r.reason, &r.want, &r.kind, &r.pack, &r.tag, &r.format, &r.sha256, &r.licence, &r.version, &r.fallback].map(|s| cs(s));
                let urls: Vec<std::ffi::CString> = r.urls.iter().map(|s| cs(s)).collect();
                let ptrs: Vec<*const std::ffi::c_char> = urls.iter().map(|s| s.as_ptr()).collect();
                let req = NomePackRequest { reason: f8[0].as_ptr(), want: f8[1].as_ptr(), kind: f8[2].as_ptr(), pack: f8[3].as_ptr(),
                    tag: f8[4].as_ptr(), format: f8[5].as_ptr(), sha256: f8[6].as_ptr(), licence: f8[7].as_ptr(),
                    version: f8[8].as_ptr(), fallback: f8[9].as_ptr(), bytes: r.bytes as i64, redistributable: r.redistributable as i32,
                    urls: ptrs.as_ptr(), url_count: ptrs.len() as i32 };
                let mut out = NomePackDecision { action: 0, data: std::ptr::null(), len: 0, size: 0, read_at: None, source: std::ptr::null_mut() };
                f(u.0, &req, &mut out);
                match out.action {
                    1 => PackDecision::Fetch,
                    2 if out.data.is_null() && out.read_at.is_some() =>
                        PackDecision::ProvideSource(Box::new(CPackSource { size: out.size, read_at: out.read_at.unwrap(), source: UserPtr(out.source) })),
                    2 => PackDecision::Provide(owned(out.data, out.len)),
                    3 => PackDecision::Decline,
                    _ => PackDecision::Defer,
                }
            });
        }
        if let Some(f) = status {
            let u = UserPtr(user);
            p = p.on_pack_status(move |s: &PackStatus| {
                let t = [&s.pack, &s.mirror, &s.reason, &s.source].map(|x| cs(x));
                f(u.0, &NomePackStatus { pack: t[0].as_ptr(), state: s.state as i32, done: s.done as i64, total: s.total as i64,
                                         mirror: t[1].as_ptr(), reason: t[2].as_ptr(), source: t[3].as_ptr() });
            });
        }
        if let Some(f) = event {
            let u = UserPtr(user);
            p = p.on_pack_event(move |e: &PackEvent| {
                let t = [&e.pack, &e.mirror, &e.message].map(|x| cs(x));
                f(u.0, &NomePackEvent { kind: e.kind as i32, pack: t[0].as_ptr(), done: e.done as i64, total: e.total as i64,
                                        mirror: t[1].as_ptr(), message: t[2].as_ptr() }) != 0
            });
        }
        k.packs(Some(Rc::new(p)));
        0
    })
}

/// The notes a config's pack requests left, one a line, drained.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack_notes(cfg: *const nome_api::Config) -> NomeStr {
    match cfg.as_ref().and_then(|k| k.packs_of()) {
        Some(p) => NomeStr::new(p.take_notes().join("\n")),
        None => NomeStr::empty(),
    }
}

/// D1483: caps the cache of the `Packs` `nome_config_packs` installed at
/// `bytes`: after a file is written the least recently used others are deleted
/// until the cache fits (never the file just written); 0 is no cap. Answers 0,
/// or -1 (`nome_last_error`) for a negative cap or a config with no Packs.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack_cache_limit(cfg: *const nome_api::Config, bytes: i64) -> i32 {
    // D1533: a config error with its kind, not the message alone beside a stale kind.
    let fail = |m: &str| { failed(&nome_api::Error::config(m)); -1 };
    let Some(k) = cfg.as_ref() else { return -1 };
    if bytes < 0 { return fail("the cache limit is a number of bytes, 0 or more"); }
    match k.packs_of() {
        Some(p) => { p.set_cache_limit(bytes as u64); 0 }
        None => fail("the config has no Packs: call nome_config_packs first"),
    }
}

/// D1483: one line over every pack the config's Packs has answered, by its
/// last status (`packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed,
/// 0 unanswered`); empty with no Packs.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack_summary(cfg: *const nome_api::Config) -> NomeStr {
    match cfg.as_ref().and_then(|k| k.packs_of()) {
        Some(p) => NomeStr::new(p.summary()),
        None => NomeStr::empty(),
    }
}

/// D1483: the same table as a JSON snapshot: the counts and, in order of first
/// sight, each pack's state name, source, bytes done and total, mirror and
/// reason; empty with no Packs.
#[no_mangle]
pub unsafe extern "C" fn nome_config_pack_status_json(cfg: *const nome_api::Config) -> NomeStr {
    match cfg.as_ref().and_then(|k| k.packs_of()) {
        Some(p) => NomeStr::new(p.status_json()),
        None => NomeStr::empty(),
    }
}

// --- scenes and frame sequences (VT5; VT-160's Encoder port in C) -------------
//
// THE SAME SHAPE AS THE FOUR BLOCKING HOSTS, because C can block: a picture
// callback for `frames`, and an encoder as a table of callbacks called inline
// (`open`, `frame`, `finish`, optional `notice` and `close`), as a raster
// backend is. A built-in encoder is such a table too (`nome_encoder_builtin`),
// so a C program can call it, wrap it, or hand it to `nome_scene_encode`. Every
// encoder failure is `encoder-failed`, returned (D1484): the Rust host names it,
// and nothing here can unwind across the boundary.

/// One timeline diagnostic; every string owned, freed by `nome_diagnostics_free`.
#[repr(C)]
pub struct NomeDiagnostic {
    name: NomeStr, severity: NomeStr, message: NomeStr, cue: NomeStr, pointer: NomeStr, line: i32, col: i32,
}

#[repr(C)]
pub struct NomeStreamInfo {
    width: u32, height: u32,
    fps: *const c_char, start: *const c_char, duration: *const c_char, format: *const c_char,
    frames: i32, pictures: i32, dpi: i32,
    /// VT7: the audio plan's canonical JSON (`""` for a silent sequence) and,
    /// per plan source, its bytes (`bytes` NULL when the encoder takes no audio).
    audio: *const c_char, audio_sources: i32, audio_blobs: *const NomeAudioBlob,
}

/// One audio source's bytes, borrowed for the call.
#[repr(C)]
#[derive(Clone, Copy)]
pub struct NomeAudioBlob { bytes: *const u8, len: usize }

#[repr(C)]
pub struct NomePicture {
    index: i32, span: i32, time: *const c_char, width: u32, height: u32,
    pixels: *const u8, pixels_len: usize, damage: *const NomeRasterRect, damage_count: i32,
}

type EOpen = unsafe extern "C" fn(*mut c_void, *const NomeStreamInfo, NomeWriteFn, *mut c_void,
                                  *mut *mut c_void, *mut c_char, i32) -> i32;
type EFrame = unsafe extern "C" fn(*mut c_void, *const NomePicture, NomeWriteFn, *mut c_void, *mut c_char, i32) -> i32;
type EFinish = unsafe extern "C" fn(*mut c_void, NomeWriteFn, *mut c_void, *mut i64, *mut c_char, i32) -> i32;
type ENotice = unsafe extern "C" fn(*mut c_void, *const c_char, i32);
type EClose = unsafe extern "C" fn(*mut c_void);

#[repr(C)]
pub struct NomeEncoder {
    pub user: *mut c_void, pub name: *const c_char, pub formats: *const c_char, pub alpha: i32, pub audio: i32,
    pub open: Option<EOpen>, pub frame: Option<EFrame>, pub finish: Option<EFinish>,
    pub notice: Option<ENotice>, pub close: Option<EClose>,
}

type PictureFn = unsafe extern "C" fn(*mut c_void, *const NomePicture) -> i32;

/// The writer nome hands a C encoder: `user` is a `*mut &mut dyn Write`.
unsafe extern "C" fn encoder_write(user: *mut c_void, bytes: *const u8, len: i32) -> i32 {
    if user.is_null() || len < 0 || (bytes.is_null() && len > 0) { return 1; }
    let w = &mut *(user as *mut &mut dyn std::io::Write);
    let b: &[u8] = if len == 0 { &[] } else { std::slice::from_raw_parts(bytes, len as usize) };
    match catch_unwind(AssertUnwindSafe(|| w.write_all(b))) { Ok(Ok(())) => 0, _ => 1 }
}

struct CEncoder { name: String, formats: Vec<String>, alpha: bool, audio: bool, user: *mut c_void,
                  open: EOpen, frame: EFrame, finish: EFinish, notice: Option<ENotice>, close: Option<EClose> }
struct CEncoderSession { handle: *mut c_void, frame: EFrame, finish: EFinish, notice: Option<ENotice>, close: Option<EClose> }

impl nome_api::Encoder for CEncoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> nome_api::EncoderCapabilities {
        nome_api::EncoderCapabilities { formats: self.formats.clone(), alpha: self.alpha, audio: self.audio }
    }
    fn open(&self, info: &nome_api::StreamInfo, out: &mut dyn std::io::Write)
        -> Result<Box<dyn nome_api::EncoderSession>, String> {
        let (fps, start, duration, format) = (cstr(&info.fps), cstr(info.start.as_str()), cstr(info.duration.as_str()),
                                              cstr(&info.format.name));
        let audio = cstr(&info.audio.json);
        let blobs: Vec<NomeAudioBlob> = info.audio.sources.iter().map(|s| match &s.blob {
            Some(b) => NomeAudioBlob { bytes: b.as_ptr(), len: b.len() },
            None => NomeAudioBlob { bytes: std::ptr::null(), len: 0 } }).collect();
        let ni = NomeStreamInfo { width: info.width, height: info.height, fps: fps.as_ptr(), start: start.as_ptr(),
            duration: duration.as_ptr(), format: format.as_ptr(), frames: info.frames as i32,
            pictures: info.pictures as i32, dpi: info.dpi, audio: audio.as_ptr(),
            audio_sources: blobs.len() as i32, audio_blobs: blobs.as_ptr() };
        let mut why = vec![0u8; 512];
        let mut handle: *mut c_void = std::ptr::null_mut();
        let mut w: &mut dyn std::io::Write = out;
        let rc = unsafe { (self.open)(self.user, &ni, encoder_write, &mut w as *mut &mut dyn std::io::Write as *mut c_void,
                                      &mut handle, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        Ok(Box::new(CEncoderSession { handle, frame: self.frame, finish: self.finish, notice: self.notice, close: self.close }))
    }
}

impl nome_api::EncoderSession for CEncoderSession {
    fn frame(&mut self, f: &nome_api::Picture<'_>, out: &mut dyn std::io::Write) -> Result<(), String> {
        let time = cstr(f.time.as_str());
        let rects: Vec<NomeRasterRect> = f.damage.map(|d| d.iter()
            .map(|r| NomeRasterRect { x0: r.x0, y0: r.y0, x1: r.x1, y1: r.y1 }).collect()).unwrap_or_default();
        let p = NomePicture { index: f.index as i32, span: f.span as i32, time: time.as_ptr(), width: f.width, height: f.height,
            pixels: f.pixels.as_ptr(), pixels_len: f.pixels.len(),
            damage: if f.damage.is_some() { rects.as_ptr() } else { std::ptr::null() },
            damage_count: if f.damage.is_some() { rects.len() as i32 } else { -1 } };
        let mut why = vec![0u8; 512];
        let mut w: &mut dyn std::io::Write = out;
        let rc = unsafe { (self.frame)(self.handle, &p, encoder_write, &mut w as *mut &mut dyn std::io::Write as *mut c_void,
                                       why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        Ok(())
    }
    fn finish(&mut self, out: &mut dyn std::io::Write) -> Result<u64, String> {
        let mut why = vec![0u8; 512];
        let mut written: i64 = 0;
        let mut w: &mut dyn std::io::Write = out;
        let rc = unsafe { (self.finish)(self.handle, encoder_write, &mut w as *mut &mut dyn std::io::Write as *mut c_void,
                                        &mut written, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        if written < 0 { return Err(format!("finish answered {} bytes written", written)); }
        Ok(written as u64)
    }
    fn notice(&mut self, sentence: &str) {
        if let Some(f) = self.notice { unsafe { f(self.handle, sentence.as_ptr() as *const c_char, sentence.len() as i32) } }
    }
}

impl Drop for CEncoderSession {
    fn drop(&mut self) {
        if let Some(f) = self.close { unsafe { f(self.handle) } }
    }
}

/// A built-in encoder as a C table: the table first, so the table's address is
/// the allocation's.
#[repr(C)]
struct BuiltinTable { table: NomeEncoder, enc: nome_api::BuiltinEncoder, name: std::ffi::CString, formats: std::ffi::CString }

unsafe fn put_reason(error: *mut c_char, cap: i32, why: &str) {
    if error.is_null() || cap <= 0 { return; }
    let b = why.as_bytes();
    let n = b.len().min(cap as usize - 1);
    std::ptr::copy_nonoverlapping(b.as_ptr(), error as *mut u8, n);
    *error.add(n) = 0;
}

/// A built-in trampoline's body: its error, or its panic, as the reason.
unsafe fn builtin_call(error: *mut c_char, cap: i32, f: impl FnOnce() -> Result<(), String>) -> i32 {
    let why = match catch_unwind(AssertUnwindSafe(f)) {
        Ok(Ok(())) => return 0,
        Ok(Err(e)) => e,
        Err(_) => "the built-in encoder stopped".to_string(),
    };
    put_reason(error, cap, &why);
    1
}

fn builtin_time(s: &str) -> nome_api::Time {
    nome_api::Time::parse(s).unwrap_or_else(|_| nome_api::Time::parse("0s").expect("0s is a time"))
}

unsafe extern "C" fn builtin_open(user: *mut c_void, info: *const NomeStreamInfo, write: NomeWriteFn, wuser: *mut c_void,
                                  session: *mut *mut c_void, error: *mut c_char, cap: i32) -> i32 {
    builtin_call(error, cap, || {
        let t = (user as *const BuiltinTable).as_ref().ok_or("no built-in encoder")?;
        let i = info.as_ref().ok_or("no stream information")?;
        if session.is_null() { return Err("no session pointer".into()); }
        let si = nome_api::StreamInfo { width: i.width, height: i.height, fps: c_text(i.fps),
            start: builtin_time(&c_text(i.start)), duration: builtin_time(&c_text(i.duration)),
            frames: i.frames.max(0) as usize, pictures: i.pictures.max(0) as usize, dpi: i.dpi,
            format: nome_api::FrameFormat { name: c_text(i.format), ..Default::default() }, audio: Default::default() };
        let mut w = CallbackWriter { write, user: wuser };
        let s = nome_api::Encoder::open(&t.enc, &si, &mut w)?;
        *session = Box::into_raw(Box::new(s)) as *mut c_void;
        Ok(())
    })
}

unsafe extern "C" fn builtin_frame(session: *mut c_void, picture: *const NomePicture, write: NomeWriteFn, wuser: *mut c_void,
                                   error: *mut c_char, cap: i32) -> i32 {
    builtin_call(error, cap, || {
        let s = (session as *mut Box<dyn nome_api::EncoderSession>).as_mut().ok_or("no session")?;
        let p = picture.as_ref().ok_or("no picture")?;
        if p.pixels.is_null() && p.pixels_len > 0 { return Err("no pixels".into()); }
        let pixels: &[u8] = if p.pixels_len == 0 { &[] } else { std::slice::from_raw_parts(p.pixels, p.pixels_len) };
        let rects: Vec<nome_api::RasterRect> = if p.damage_count > 0 && !p.damage.is_null() {
            std::slice::from_raw_parts(p.damage, p.damage_count as usize).iter()
                .map(|r| nome_api::RasterRect { x0: r.x0, y0: r.y0, x1: r.x1, y1: r.y1 }).collect()
        } else { Vec::new() };
        let pic = nome_api::Picture { index: p.index.max(0) as usize, span: p.span.max(1) as usize,
            time: builtin_time(&c_text(p.time)), width: p.width, height: p.height, pixels,
            damage: if p.damage_count >= 0 { Some(&rects) } else { None } };
        let mut w = CallbackWriter { write, user: wuser };
        s.frame(&pic, &mut w)
    })
}

unsafe extern "C" fn builtin_finish(session: *mut c_void, write: NomeWriteFn, wuser: *mut c_void, written: *mut i64,
                                    error: *mut c_char, cap: i32) -> i32 {
    builtin_call(error, cap, || {
        let s = (session as *mut Box<dyn nome_api::EncoderSession>).as_mut().ok_or("no session")?;
        let mut w = CallbackWriter { write, user: wuser };
        let n = s.finish(&mut w)?;
        if !written.is_null() { *written = n as i64; }
        Ok(())
    })
}

unsafe extern "C" fn builtin_close(session: *mut c_void) {
    if !session.is_null() {
        let _ = catch_unwind(AssertUnwindSafe(|| drop(Box::from_raw(session as *mut Box<dyn nome_api::EncoderSession>))));
    }
}

/// One of nome's kin encoders (`gif`, `apng`, `png`) as an encoder table; NULL
/// with a config error for a name nome does not know. Free with `nome_encoder_free`.
#[no_mangle]
pub unsafe extern "C" fn nome_encoder_builtin(name: *const u8, len: i32) -> *mut NomeEncoder {
    let n = text(name, len);
    guard(std::ptr::null_mut(), || {
        let Some(enc) = answered(None, nome_api::BuiltinEncoder::new(&n).map(Some)) else { return std::ptr::null_mut() };
        let caps = nome_api::Encoder::capabilities(&enc);
        let mut t = Box::new(BuiltinTable {
            table: NomeEncoder { user: std::ptr::null_mut(), name: std::ptr::null(), formats: std::ptr::null(),
                alpha: caps.alpha as i32, audio: caps.audio as i32, open: Some(builtin_open), frame: Some(builtin_frame), finish: Some(builtin_finish),
                notice: None, close: Some(builtin_close) },
            enc, name: cstr(&n), formats: cstr(&caps.formats.join(" ")) });
        t.table.name = t.name.as_ptr();
        t.table.formats = t.formats.as_ptr();
        let raw = Box::into_raw(t);
        (*raw).table.user = raw as *mut c_void;
        raw as *mut NomeEncoder
    })
}

/// Frees what `nome_encoder_builtin` answered; any other table is the caller's
/// and is left alone.
#[no_mangle]
pub unsafe extern "C" fn nome_encoder_free(enc: *mut NomeEncoder) {
    let Some(t) = enc.as_ref() else { return };
    if t.open == Some(builtin_open as EOpen) && t.user == enc as *mut c_void {
        drop(Box::from_raw(enc as *mut BuiltinTable));
    }
}

/// A scene from `src` and its timeline: `timeline`'s text, or, when it is
/// NULL, the document's own. NULL with the error recorded when nome refuses.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_new(eng: *const nome_api::Engine, src: *const u8, len: i32,
                                        timeline: *const u8, timeline_len: i32) -> *mut nome_api::Scene {
    let Some(e) = eng.as_ref() else { return std::ptr::null_mut() };
    let s = text(src, len);
    let tl = if timeline.is_null() { None } else { Some(text(timeline, timeline_len)) };
    guard(std::ptr::null_mut(), || match e.scene(&s, tl.as_deref()) {
        Ok(sc) => Box::into_raw(Box::new(sc)),
        Err(x) => { failed(&x); std::ptr::null_mut() }
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_scene_free(scene: *mut nome_api::Scene) {
    if !scene.is_null() { drop(Box::from_raw(scene)); }
}

/// The scene's diagnostics, `*out_len` of them; free with `nome_diagnostics_free`.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_diagnostics(scene: *const nome_api::Scene, out_len: *mut i32) -> *mut NomeDiagnostic {
    if !out_len.is_null() { *out_len = 0; }
    let Some(sc) = scene.as_ref() else { return std::ptr::null_mut() };
    guard(std::ptr::null_mut(), || {
        let ds: Vec<NomeDiagnostic> = sc.diagnostics().into_iter().map(|d| NomeDiagnostic {
            name: NomeStr::new(d.name), severity: NomeStr::new(d.severity), message: NomeStr::new(d.message),
            cue: NomeStr::new(d.cue), pointer: NomeStr::new(d.pointer), line: d.line, col: d.col }).collect();
        if !out_len.is_null() { *out_len = ds.len() as i32; }
        if ds.is_empty() { return std::ptr::null_mut(); }
        Box::into_raw(ds.into_boxed_slice()) as *mut NomeDiagnostic
    })
}

#[no_mangle]
pub unsafe extern "C" fn nome_diagnostics_free(d: *mut NomeDiagnostic, len: i32) {
    if d.is_null() || len <= 0 { return; }
    let ds = Box::from_raw(std::ptr::slice_from_raw_parts_mut(d, len as usize));
    for x in ds.into_vec() {
        for s in [x.name, x.severity, x.message, x.cue, x.pointer] { nome_str_free(s); }
    }
}

/// The scene's authored size in CSS px; 0, or -1 for no scene.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_size(scene: *const nome_api::Scene, width: *mut i32, height: *mut i32) -> i32 {
    let Some(sc) = scene.as_ref() else { return -1 };
    let (w, h) = sc.size();
    if !width.is_null() { *width = w; }
    if !height.is_null() { *height = h; }
    0
}

/// `name=value` a line.
fn setting_lines(s: &str) -> std::result::Result<std::collections::HashMap<String, String>, nome_api::Error> {
    let mut out = std::collections::HashMap::new();
    for line in s.split('\n') {
        let line = line.trim_end_matches('\r');
        if line.trim().is_empty() { continue; }
        match line.split_once('=') {
            Some((k, v)) => { out.insert(k.trim().to_string(), v.trim().to_string()); }
            None => return Err(nome_api::Error::config(&format!("a sequence setting is a `name=value` line, not `{}`", line))),
        }
    }
    Ok(out)
}

/// Gives each picture of the sequence to `each`, in order; see nome.h.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_frames(scene: *const nome_api::Scene, range: *const u8, range_len: i32,
                                           fps: *const u8, fps_len: i32, settings: *const u8, settings_len: i32,
                                           each: Option<PictureFn>, user: *mut c_void) -> i32 {
    let Some(sc) = scene.as_ref() else { return -1 };
    let Some(each) = each else { return -1 };
    let seq = nome_api::Sequence { range: text(range, range_len), fps: text(fps, fps_len) };
    let set = text(settings, settings_len);
    let stopped = std::cell::Cell::new(0);
    let rc = guard(-1, || {
        let set = match setting_lines(&set) { Ok(s) => s, Err(e) => { failed(&e); return -1 } };
        let r = sc.frames(&seq, &set, |f| {
            let time = cstr(f.time.as_str());
            let rects: Vec<NomeRasterRect> = f.damage.map(|d| d.iter()
                .map(|r| NomeRasterRect { x0: r.x0, y0: r.y0, x1: r.x1, y1: r.y1 }).collect()).unwrap_or_default();
            let p = NomePicture { index: f.index as i32, span: f.span as i32, time: time.as_ptr(), width: f.width, height: f.height,
                pixels: f.pixels.as_ptr(), pixels_len: f.pixels.len(),
                damage: if f.damage.is_some() { rects.as_ptr() } else { std::ptr::null() },
                damage_count: if f.damage.is_some() { rects.len() as i32 } else { -1 } };
            let answer = each(user, &p);
            if answer != 0 {
                stopped.set(answer);
                return Err(nome_api::Error::config("the picture callback stopped the sequence"));
            }
            Ok(())
        });
        answered(-1, r.map(|_| 0))
    });
    if stopped.get() != 0 {
        LAST_ERROR.with(|e| e.borrow_mut().clear());
        LAST_KIND.with(|e| e.borrow_mut().clear());
        return stopped.get();
    }
    rc
}

/// Encodes the sequence through `encoder` into `write`; the bytes the encoder
/// says it wrote, or -1.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_encode(scene: *const nome_api::Scene, range: *const u8, range_len: i32,
                                           fps: *const u8, fps_len: i32, settings: *const u8, settings_len: i32,
                                           encoder: *const NomeEncoder, write: Option<NomeWriteFn>, user: *mut c_void) -> i64 {
    let Some(sc) = scene.as_ref() else { return -1 };
    let seq = nome_api::Sequence { range: text(range, range_len), fps: text(fps, fps_len) };
    let set = text(settings, settings_len);
    let enc = encoder.as_ref();
    guard(-1, || {
        let Some(enc) = enc else {
            failed(&nome_api::Error::diagnosed("vt-encoder-required: a sequence needs an encoder; a library never picks one (nome_encoder_builtin names nome's)"));
            return -1;
        };
        let (Some(open), Some(frame), Some(finish)) = (enc.open, enc.frame, enc.finish) else {
            failed(&nome_api::Error::config("an encoder needs open, frame and finish"));
            return -1;
        };
        let Some(write) = write else {
            failed(&nome_api::Error::config("nome_scene_encode needs a write callback"));
            return -1;
        };
        let set = match setting_lines(&set) { Ok(s) => s, Err(e) => { failed(&e); return -1 } };
        let formats: Vec<String> = c_text(enc.formats).split(|c: char| c == ',' || c.is_whitespace())
            .filter(|w| !w.is_empty()).map(|w| w.to_string()).collect();
        let ce = CEncoder { name: c_text(enc.name), formats, alpha: enc.alpha != 0, audio: enc.audio != 0, user: enc.user,
                            open, frame, finish, notice: enc.notice, close: enc.close };
        let mut w = CallbackWriter { write, user };
        answered(-1, sc.encode(&seq, &set, &ce, &mut w).map(|n| n as i64))
    })
}

/// The sequence's audio plan (VT7): its canonical JSON, the same bytes on
/// every host; `*blobs` (when not NULL) gets an array of `*blob_count` strings,
/// one per plan source in `sources` order, each source's bytes as the resource
/// port loaded them. Free the array with `nome_audio_blobs_free`.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_audio(scene: *const nome_api::Scene, range: *const u8, range_len: i32,
                                          fps: *const u8, fps_len: i32, blobs: *mut *mut NomeStr,
                                          blob_count: *mut i32) -> NomeStr {
    if !blobs.is_null() { *blobs = std::ptr::null_mut(); }
    if !blob_count.is_null() { *blob_count = 0; }
    let Some(sc) = scene.as_ref() else { return NomeStr::empty() };
    let seq = nome_api::Sequence { range: text(range, range_len), fps: text(fps, fps_len) };
    guard(NomeStr::empty(), || {
        let Some(plan) = answered(None, sc.audio(&seq).map(Some)) else { return NomeStr::empty() };
        if !blobs.is_null() && !plan.sources.is_empty() {
            let v: Vec<NomeStr> = plan.sources.iter().map(|s| {
                let b = s.blob.clone().unwrap_or_default();
                let len = b.len() as i32;
                let mut b = b;
                b.push(0);
                let mut b = b.into_boxed_slice();
                let ptr = b.as_mut_ptr();
                std::mem::forget(b);
                NomeStr { ptr, len }
            }).collect();
            if !blob_count.is_null() { *blob_count = v.len() as i32; }
            *blobs = Box::into_raw(v.into_boxed_slice()) as *mut NomeStr;
        }
        NomeStr::new(plan.json)
    })
}

/// Frees what `nome_scene_audio` stored in `*blobs`.
#[no_mangle]
pub unsafe extern "C" fn nome_audio_blobs_free(blobs: *mut NomeStr, count: i32) {
    if blobs.is_null() || count <= 0 { return; }
    let v = Box::from_raw(std::ptr::slice_from_raw_parts_mut(blobs, count as usize));
    for s in v.into_vec() { nome_str_free(s); }
}

// --- the MediaDecoder port (VT6; SPEC-VT 4) -----------------------------------
//
// THE ENCODER'S SHAPE: a table of callbacks called inline (C can block), read
// when `nome_config_media_decoder` is called and copied. nome decodes no media;
// a decoder is given the bytes the resource port loaded for an element's `src`
// and answers info and pictures. Every failure is `media-decoder-failed`,
// returned: a callback answers nonzero with a reason, and nothing here unwinds
// across the boundary.

#[repr(C)]
pub struct NomeMediaInfo {
    duration: *const c_char, width: u32, height: u32, fps: *const c_char,
    primaries: *const c_char, transfer: *const c_char, has_audio: i32,
}

#[repr(C)]
pub struct NomeMediaRequest { time: *const c_char, width: u32, height: u32, format: *const c_char }

#[repr(C)]
pub struct NomeMediaFrame { time: *const c_char, width: u32, height: u32, format: *const c_char,
                            pixels: *const u8, pixels_len: usize }

type MOpen = unsafe extern "C" fn(*mut c_void, *const u8, usize, *const c_char, i32, *mut NomeMediaInfo,
                                  *mut *mut c_void, *mut c_char, i32) -> i32;
type MFrame = unsafe extern "C" fn(*mut c_void, *const NomeMediaRequest, *mut NomeMediaFrame, *mut c_char, i32) -> i32;
type MNotice = unsafe extern "C" fn(*mut c_void, *const c_char, i32);
type MClose = unsafe extern "C" fn(*mut c_void, *mut c_char, i32) -> i32;

#[repr(C)]
pub struct NomeMediaDecoder {
    pub user: *mut c_void, pub name: *const c_char, pub capabilities: *const c_char,
    pub open: Option<MOpen>, pub frame: Option<MFrame>, pub notice: Option<MNotice>, pub close: Option<MClose>,
}

struct CMediaDecoder { name: String, caps: Vec<String>, user: *mut c_void,
                       open: MOpen, frame: MFrame, notice: Option<MNotice>, close: Option<MClose> }
unsafe impl Send for CMediaDecoder {}
unsafe impl Sync for CMediaDecoder {}

struct CMediaSession { handle: *mut c_void, info: nome_api::MediaInfo, frame: MFrame,
                       notice: Option<MNotice>, close: Option<MClose>, closed: bool }
unsafe impl Send for CMediaSession {}

impl nome_api::MediaDecoder for CMediaDecoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }
    fn open(&self, blob: &[u8], url: &str) -> Result<Box<dyn nome_api::MediaSession>, String> {
        let u = cstr(url);
        let mut why = vec![0u8; 512];
        let mut info = NomeMediaInfo { duration: std::ptr::null(), width: 0, height: 0, fps: std::ptr::null(),
                                       primaries: std::ptr::null(), transfer: std::ptr::null(), has_audio: 0 };
        let mut handle: *mut c_void = std::ptr::null_mut();
        let rc = unsafe { (self.open)(self.user, blob.as_ptr(), blob.len(), u.as_ptr(), url.len() as i32, &mut info,
                                      &mut handle, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        // From here the session is the caller's to close, even when its info is refused.
        let mut s = CMediaSession { handle, info: nome_api::MediaInfo::default(), frame: self.frame,
                                    notice: self.notice, close: self.close, closed: false };
        let d = unsafe { c_text(info.duration) };
        let duration = if d.is_empty() { None } else {
            match nome_api::Time::parse(&d) { Ok(t) => Some(t), Err(_) => return Err(format!("its duration `{}` is not a time", d)) }
        };
        s.info = nome_api::MediaInfo { duration, width: info.width, height: info.height, fps: unsafe { c_text(info.fps) },
            has_audio: info.has_audio != 0, primaries: unsafe { c_text(info.primaries) }, transfer: unsafe { c_text(info.transfer) } };
        Ok(Box::new(s))
    }
}

impl nome_api::MediaSession for CMediaSession {
    fn info(&self) -> nome_api::MediaInfo { self.info.clone() }
    fn frame(&mut self, req: &nome_api::MediaRequest) -> Result<nome_api::MediaFrame, String> {
        let (time, format) = (cstr(req.time.as_str()), cstr(&req.format.name));
        let r = NomeMediaRequest { time: time.as_ptr(), width: req.width, height: req.height, format: format.as_ptr() };
        let mut out = NomeMediaFrame { time: std::ptr::null(), width: 0, height: 0, format: std::ptr::null(),
                                       pixels: std::ptr::null(), pixels_len: 0 };
        let mut why = vec![0u8; 512];
        let rc = unsafe { (self.frame)(self.handle, &r, &mut out, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { return Err(reason(&why, rc)); }
        let t = unsafe { c_text(out.time) };
        let time = nome_api::Time::parse(&t).map_err(|_| format!("its presentation time `{}` is not a time", t))?;
        let pixels = if out.pixels.is_null() { None } else if out.pixels_len == 0 { Some(Vec::new()) }
            else { Some(unsafe { std::slice::from_raw_parts(out.pixels, out.pixels_len) }.to_vec()) };
        Ok(nome_api::MediaFrame { time, width: out.width, height: out.height, format: unsafe { c_text(out.format) }, pixels })
    }
    fn close(&mut self) -> Result<(), String> {
        if self.closed { return Ok(()); }
        self.closed = true;
        let Some(f) = self.close else { return Ok(()) };
        let mut why = vec![0u8; 512];
        let rc = unsafe { f(self.handle, why.as_mut_ptr() as *mut c_char, why.len() as i32) };
        if rc != 0 { Err(reason(&why, rc)) } else { Ok(()) }
    }
    fn notice(&mut self, sentence: &str) {
        if let Some(f) = self.notice { unsafe { f(self.handle, sentence.as_ptr() as *const c_char, sentence.len() as i32) } }
    }
}

impl Drop for CMediaSession {
    fn drop(&mut self) { let _ = nome_api::MediaSession::close(self); }
}

/// Sets the config's media decoder from a table of callbacks (copied; its name
/// and capabilities are NUL-terminated, the capabilities words separated by
/// spaces or commas). NULL is no decoder: posters only.
#[no_mangle]
pub unsafe extern "C" fn nome_config_media_decoder(cfg: *mut nome_api::Config, decoder: *const NomeMediaDecoder) -> i32 {
    let Some(k) = cfg.as_mut() else { return -1 };
    let Some(d) = decoder.as_ref() else {
        return guard(-1, || { k.media_decoder(None); 0 });
    };
    let (Some(open), Some(frame)) = (d.open, d.frame) else {
        failed(&nome_api::Error::config("a media decoder needs open and frame"));
        return -1;
    };
    let caps: Vec<String> = c_text(d.capabilities).split(|c: char| c == ',' || c.is_whitespace())
        .filter(|w| !w.is_empty()).map(|w| w.to_string()).collect();
    let c = CMediaDecoder { name: c_text(d.name), caps, user: d.user, open, frame, notice: d.notice, close: d.close };
    guard(-1, || { k.media_decoder(Some(std::sync::Arc::new(c))); 0 })
}

/// Closes the scene's media sessions; the scene renders again after it. 0, or -1
/// with `media-decoder-failed` recorded when a session's close failed.
#[no_mangle]
pub unsafe extern "C" fn nome_scene_close(scene: *const nome_api::Scene) -> i32 {
    let Some(sc) = scene.as_ref() else { return -1 };
    guard(-1, || answered(-1, sc.close().map(|_| 0)))
}
