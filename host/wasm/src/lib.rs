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

use std::cell::RefCell;

thread_local! {
    static DOCS: RefCell<Vec<Option<nome_api::Document>>> = RefCell::new(Vec::new());
    static ENGINES: RefCell<Vec<nome_api::Engine>> = RefCell::new(Vec::new());
    static CONFIGS: RefCell<Vec<nome_api::Config>> = RefCell::new(Vec::new());
    static RESULT: RefCell<Vec<u8>> = RefCell::new(Vec::new());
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
// AND WHAT THIS BUILDER CAN CARRY IS WHAT NEEDS NO CALL BACK INTO THE EMBEDDER --
// extra sheets and the base URL. A resolver, an expander and a provider are all
// CALLBACKS, and a callback across this seam is an IMPORT the module declares and
// the SDK supplies: a different design decision, and the one thing P7.4 leaves for
// its second slice. The corpus arm says exactly where that boundary falls rather
// than working around it.

#[no_mangle]
pub extern "C" fn nome_config() -> i32 {
    CONFIGS.with(|c| {
        let mut c = c.borrow_mut();
        c.push(nome_api::Config::new());
        (c.len() - 1) as i32
    })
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

// An engine with the default config, which is the one an embedder gets before it
// configures anything.
#[no_mangle]
pub extern "C" fn nome_engine() -> i32 {
    let cfg = nome_api::Config::new();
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
            Some(engine) => Some(engine.expand(&src)),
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

#[no_mangle]
pub extern "C" fn nome_drop(h: i32) {
    DOCS.with(|ds| {
        let mut ds = ds.borrow_mut();
        if let Some(slot) = ds.get_mut(h as usize) {
            *slot = None;
        }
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
pub extern "C" fn nome_shadow_text(h: i32, el: i32) -> i32 {
    with(h, 0, |d| said(d.shadow_text(el)))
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
