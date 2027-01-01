// The Rust arm of the limits scenario. See `kin/scripts/limits`.
mod nome;
mod port;
mod resources;
mod nome_api;

use resources::{Outcome, Resources};
use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::atomic::{AtomicUsize, Ordering};

/// D1633: THE HEAP THIS HARNESS HAS LIVE, and the most it has had since the
/// last `peak_reset` -- the `memory-peak` scenario's measure. Counting only,
/// so every other scenario runs as before.
struct Counting;
static LIVE: AtomicUsize = AtomicUsize::new(0);
static PEAK: AtomicUsize = AtomicUsize::new(0);
unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        let p = System.alloc(l);
        if !p.is_null() { live_add(l.size()); }
        p
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        LIVE.fetch_sub(l.size(), Ordering::Relaxed);
        System.dealloc(p, l)
    }
    unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
        let q = System.realloc(p, l, n);
        if !q.is_null() {
            LIVE.fetch_sub(l.size(), Ordering::Relaxed);
            live_add(n);
        }
        q
    }
}
fn live_add(n: usize) {
    let now = LIVE.fetch_add(n, Ordering::Relaxed) + n;
    PEAK.fetch_max(now, Ordering::Relaxed);
}
fn peak_reset() -> usize {
    let now = LIVE.load(Ordering::Relaxed);
    PEAK.store(now, Ordering::Relaxed);
    now
}
#[global_allocator]
static COUNTING: Counting = Counting;

/// Run `f` and answer the breach sentence, or `no breach`.
///
/// A BREACH NEVER RETURNS (SPEC 5.5), so every target has to catch it to
/// report it -- a panic here, an exception on the JVM and the CLR, and a
/// panic in Go. That the four then print the SAME SENTENCE is what this gate
/// is for.
fn caught<F: FnOnce() + std::panic::UnwindSafe>(f: F) -> String {
    let prev = std::panic::take_hook();
    std::panic::set_hook(Box::new(|_| {}));
    let r = std::panic::catch_unwind(f);
    std::panic::set_hook(prev);
    match r {
        Ok(_) => "no breach".to_string(),
        Err(e) => {
            if let Some(s) = e.downcast_ref::<String>() {
                s.clone()
            } else if let Some(s) = e.downcast_ref::<&str>() {
                s.to_string()
            } else {
                "unknown panic".to_string()
            }
        }
    }
}

/// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break` takes
/// box-indexed arenas, and building a tree to reach them would drag
/// `bt-build` into a bound that is about pages.
fn page_doc(boxes: &mut port::Cells, kids: &mut port::Cells,
            facts: &mut port::Cells, model: &mut port::Cells) {
    for i in 0..4 {
        let count = if i == 0 { 3 } else { 0 };
        let auto = if i == 0 { 1 } else { 0 };
        let root = if i == 0 { 1 } else { 0 };
        let size = if i == 0 { nome::lu::lu_none() } else { 3200 };
        port::cells_push(boxes, 0);
        port::cells_push(boxes, 0);
        port::cells_push(boxes, 0);
        port::cells_push(boxes, 0);
        port::cells_push(boxes, 0);
        port::cells_push(boxes, count);
        port::cells_push(boxes, -1);
        port::cells_push(boxes, 0);
        port::cells_push(boxes, 0);
        nome::adjoin::af_push(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
        nome::blocklayout::bm_push(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
                                  nome::lu::lu_none());
    }
    port::cells_push(kids, 1);
    port::cells_push(kids, 2);
    port::cells_push(kids, 3);
}

fn big(_url: &str) -> Outcome {
    Outcome::Found(vec![b'x'; 100])
}

/// The two-sibling document, both tags registered, the driver started and
/// stepped once -- so the caller has the first element with it already on the
/// path.
fn expand_setup() -> (port::Cells, port::Cells, port::Cells, port::Cells, i32) {
    let b: &[u8] = b"<x-a></x-a><x-b></x-b>";
    let (mut nodes, mut attrs, mut text) =
        (port::Cells::new(), port::Cells::new(), port::Cells::new());
    let root = nome::tree::build(b, &mut nodes, &mut attrs, &mut text,
                                 &mut port::Cells::new(), &mut port::Cells::new(),
                                 &mut port::Cells::new(), &mut port::Cells::new());
    let mut reg = port::Cells::new();
    nome::registry::register(&mut reg, &mut text, b"x-a", 0, 3, 0, -1);
    nome::registry::register(&mut reg, &mut text, b"x-b", 0, 3, 0, -1);
    let mut state = port::Cells::new();
    nome::expand::xd_init(&mut state, root);
    let el = nome::expand::xd_next(&mut state, &mut reg, &mut port::Cells::new(),
                                   &mut nodes, &mut text);
    (nodes, text, state, reg, el)
}

/// One expansion applied, declining every part -- a decline still counts,
/// which is SPEC 2.0's point about the optional shadow root.
fn apply_one(state: &mut port::Cells, nodes: &mut port::Cells,
             text: &mut port::Cells, el: i32) {
    nome::expand::xd_apply(state, nodes, &mut port::Cells::new(), text,
                           &mut port::Cells::new(), &mut port::Cells::new(),
                           &mut port::Cells::new(), &mut port::Cells::new(),
                           &mut port::Cells::new(), el, 0, &[], &[], &[]);
}

fn main() {
    let which = std::env::args().nth(1).expect("usage: prog <scenario>");
    let msg = match which.as_str() {
        // The projection fixpoint, which has used the bound since P2.5's
        // first half.
        "catalog"=>caught(||{for k in 0..nome::limits::lk_count(){assert_eq!(port::limit_of(k),nome::limits::lk_default(k),"default kind {}",k);}}),
        "rounds" => caught(|| {
            nome::fixpoint::settle(100);
        }),
        // Every node in every tree comes through `new-node`.
        "nodes" => caught(|| {
            let mut c = port::Cells::new();
            for _ in 0..50 {
                nome::dom::new_node(&mut c, 1, 0, 0);
            }
        }),
        // A page ends in exactly one place, and the page LOOP is what counts
        // them: `rd-break` asks for another page while the token says the
        // document is not finished. It drove `pagespike` until D691 -- the
        // P1.1 spike, which is not the engine and never was.
        "pages" => caught(|| {
            let mut boxes = port::Cells::new();
            let mut kids = port::Cells::new();
            let mut facts = port::Cells::new();
            let mut model = port::Cells::new();
            page_doc(&mut boxes, &mut kids, &mut facts, &mut model);
            nome::round::rd_break(&mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut boxes, &mut kids, &mut facts,
                                  &mut model, &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  &mut port::Cells::new(),
                                  0, 12800, 3200, 0, 0);
        }),
        // The registry, which is where every byte enters.
        // TWO REGISTRIES AND ONE BUDGET, which is SPEC 5.5's "total resource bytes
        // is total FOR THE DOCUMENT". Each fetch is 6 bytes and the bound is set to
        // 10, so neither registry breaches alone and the pair does -- and only if
        // the total is CARRIED between them.
        // 
        // WHY THIS CASE EXISTS: the resolve phase may run in ROUNDS (SPEC 2.0.3) and
        // `ctx.resource` builds a registry of its own, so a total living on the
        // registry hands the document a fresh budget every time. A bound that resets
        // is not a bound.
        "carried" => caught(|| {
            let mut carried = 0i64;
            for i in 0..2 {
                let mut r = Resources::new("");
                r.charge_from(carried);
                r.resolver("test", Box::new(|_: &str| {
                    Outcome::Found(vec![0u8; 6])
                }));
                r.get(&format!("test:{}", i));
                carried = r.charged();
            }
        }),
        "bytes" | "resource" => caught(|| {
            let mut r = Resources::new("");
            r.resolver("test", Box::new(big));
            r.get("test:big");
        }),
        // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path
        // needs an expander that forces something OUTSIDE its own subtree --
        // forcing inside it finds the ancestor already on the path and
        // answers a cycle, which is the ordering rule working rather than a
        // way to get deep.
        "depth" => caught(|| {
            let (mut nodes, mut text, mut state, mut reg, el) = expand_setup();
            let sib = nome::dom::node_at(&mut nodes, el, nome::dom::nf_next());
            nome::expand::xd_force(&mut state, &mut reg, &mut port::Cells::new(),
                                   &mut nodes, &mut text, sib);
        }),
        // D1478: the XHTML compiler's entity budget, a limit.
        "entities" => caught(|| {
            let _ = ok(nome_api::compiler_for("application/xhtml+xml").unwrap().compile(b"<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>"));
        }),
        "expansions" => caught(|| {
            let (mut nodes, mut text, mut state, mut reg, el) = expand_setup();
            apply_one(&mut state, &mut nodes, &mut text, el);
            let next = nome::expand::xd_next(&mut state, &mut reg,
                                             &mut port::Cells::new(),
                                             &mut nodes, &mut text);
            apply_one(&mut state, &mut nodes, &mut text, next);
        }),
        // D1484: every kind of failure is an Err the SDK returns; nothing
        // here catches a panic, so one that escaped would end the program.
        "isolated" => isolated_scenario(),
        "memory-peak" => memory_peak_scenario(),
        "memory-arenas" => memory_arenas_scenario(),
        "errors" => errors_scenario(&std::env::args().nth(2).unwrap()),
        "sink" => sink_scenario(),
        "encoder" => encoder_scenario(),
        "decoder" => decoder_scenario(),
        "frames" => {
            let sc = nome_api::Engine::new(&nome_api::Config::new()).scene(ENCODER_DOC, None).unwrap();
            let none = std::collections::HashMap::new();
            match sc.frames(&nome_api::Sequence { range: String::new(), fps: String::new() }, &none, |_| Ok(())) {
                Ok(()) => "no breach".to_string(),
                Err(e) => e.message().to_string(),
            }
        }
        "raster" => raster_scenario(),
        "generators" => generators_scenario(&std::env::args().nth(2).unwrap()),
        "replay" => replay_scenario(false),
        "replay-cli" => replay_scenario(true),
        "window-rss" => window_rss_scenario(&std::env::args().nth(2).unwrap()),
        "held-spill" => held_spill_scenario(&std::env::args().nth(2).unwrap()),
        "held-growth" => held_growth_scenario(),
        "widths" => widths_scenario(),
        "generated-bytes" => generated_bytes_scenario(),
        _ => caught(|| {
          let root=std::env::args().nth(2).unwrap();let which=std::env::args().nth(1).unwrap();
          let src=std::fs::read_to_string(format!("{root}/{which}.html")).unwrap();
          let mut c=nome_api::Config::new();ok(c.setting("pdf-ua","no"));c.resolver("file",resources::files(&root,&[]));let e=nome_api::Engine::new(&c);
          ok(e.render(&src,nome_api::Medium{inline:19200,first_room:12800,next_room:16000,mode:0,dir:0}));
        }),
    };
    println!("{}", msg);
}

struct Skip;
impl nome_api::Executor for Skip {
    fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)) { for i in 1..n { job(i); } }
}

/// D1495: engines on one thread each answer under their own limits and
/// settings -- a default engine created before and after a tight one, a
/// breach recovered from, and a pdf-ua engine beside one that says no.
fn isolated_scenario() -> String {
    use nome_api::{Config, Engine, Medium};
    let m = || Medium { inline: 19200, first_room: 12800, next_room: 16000, mode: 0, dir: 0 };
    let big = "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a";
    let untitled = "<!doctype html><html lang=\"en\"><p>untitled</p></html>";
    fn word<T>(r: Result<T, nome_api::Error>) -> String {
        match r { Ok(_) => "ok".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let plain = || { let mut c = Config::new(); c.setting("pdf-ua", "no").unwrap(); c };
    let seen = || (port::limit_of(nome::limits::lk_nodes()), port::setting_of(nome::settings::sk_profile_ua()));
    let at_start = seen();
    let first = Engine::new(&plain());
    let mut tc = plain(); tc.limit("nodes", 30).unwrap();
    let tight = Engine::new(&tc);
    let after = Engine::new(&plain());
    let mut out = Vec::new();
    out.push(format!("first:{}", word(first.render(big, m()))));
    out.push(format!("tight:{}", word(tight.render(big, m()))));
    out.push(format!("after:{}", word(after.render(big, m()))));
    out.push(format!("before:{}", word(first.render(big, m()))));
    out.push(format!("tight2:{}", word(tight.render(big, m()))));
    let mut uc = Config::new(); uc.setting("pdf-ua", "yes").unwrap();
    let ua = Engine::new(&uc);
    let no = Engine::new(&plain());
    out.push(format!("ua:{}", word(ua.render(untitled, m()))));
    out.push(format!("plain:{}", word(no.render(untitled, m()))));
    let mut bc = Config::new(); bc.setting("pdf-ua", "yes").unwrap(); bc.limit("nodes", 30).unwrap();
    out.push(format!("both:{}", word(Engine::new(&bc).render(untitled, m()))));
    out.push(if seen() == at_start { "thread:clean".to_string() } else { format!("thread:stale{:?}", seen()) });
    out.join(" ")
}

/// One failure of each kind through the public API, `kind:name` each, then
/// renders again on the engines that failed (D1484).
fn errors_scenario(root: &str) -> String {
    use nome_api::{Config, Engine, Medium, ErrorKind, TreeBuilder};
    let m = || Medium { inline: 19200, first_room: 12800, next_room: 16000, mode: 0, dir: 0 };
    let mut out: Vec<String> = Vec::new();
    fn say<T>(out: &mut Vec<String>, r: Result<T, nome_api::Error>) {
        match r {
            Ok(_) => out.push("no-error".to_string()),
            Err(e) => {
                let mut w = format!("{}:{}", e.kind().as_str(), e.name());
                if e.kind() == ErrorKind::Internal && e.backtrace().is_some() { w.push_str("+stack"); }
                out.push(w);
            }
        }
    }
    let doc = "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>";
    let mut bug = Config::new();
    bug.setting("pdf-ua", "no").unwrap();
    let n = root.len();
    bug.expander("x-bug", move |_c: &mut nome_api::Context| {
        let none: Vec<i32> = Vec::new();
        nome_api::Answer { shadow: none[n].to_string(), ..Default::default() }
    }, None);
    let e = Engine::new(&bug);
    let first = match e.render(doc, m()) { Ok(b) => b, Err(x) => return format!("first: {}", x) };
    let mut lc = Config::new(); lc.setting("pdf-ua", "no").unwrap(); lc.limit("nodes", 30).unwrap();
    let lim = Engine::new(&lc);
    say(&mut out, lim.render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m()));
    let mut uc = Config::new(); uc.setting("pdf-ua", "yes").unwrap();
    say(&mut out, Engine::new(&uc).render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m()));
    let mut t = TreeBuilder::new(true);
    let el = t.element("", "a").unwrap();
    t.attr(el, "", "x", "1").unwrap();
    say(&mut out, t.attr(el, "", "x", "2").map_err(nome_api::Error::from));
    say(&mut out, Config::new().setting("duplex", "sideways"));
    let mut sc = Config::new(); sc.setting("pdf-ua", "no").unwrap();
    sc.executor(Some(std::sync::Arc::new(Skip)));
    let images = std::fs::read_to_string(format!("{root}/errors-images.html")).unwrap();
    say(&mut out, Engine::new(&sc).render(&images, m()));
    say(&mut out, e.render("<x-bug></x-bug>", m()));
    // D1494: the staged API without Resolve leaves an svg unprepared; emit says so by name.
    let staged = |resolve: bool| -> Result<Vec<u8>, nome_api::Error> {
        let mut d = e.expand("<!doctype html><html lang=\"en\"><title>Staged</title><svg width=\"8\" height=\"8\"><title>Box</title><rect width=\"8\" height=\"8\"/></svg></html>")?;
        if resolve { d.resolve(&e)?; }
        let mut p = e.project(&mut d, m())?;
        e.emit(&mut p, &mut d)
    };
    say(&mut out, staged(false));
    // D1565: and a document whose only picture is a video poster.
    let poster = || -> Result<Vec<u8>, nome_api::Error> {
        let mut d = e.expand("<!doctype html><html lang=\"en\"><title>Staged</title><video poster=\"p.png\"></video></html>")?;
        let mut p = e.project(&mut d, m())?;
        e.emit(&mut p, &mut d)
    };
    say(&mut out, poster());
    match staged(true) { Ok(_) => out.push("resolved".to_string()), Err(x) => out.push(format!("not-resolved({})", x)) }
    let again = e.render(doc, m());
    let small = lim.render("<p>a", m());
    match (again, small) {
        (Ok(a), Ok(_)) if a == first => out.push("reused".to_string()),
        (a, s) => out.push(format!("not-reused({:?} {:?})", a.err(), s.err())),
    }
    out.join(" ")
}

/// D1633: THE PROJECTION'S PEAK, NOT ONLY WHAT IT KEEPS. The Go `memory`
/// scenario weighs the heap a projection keeps; what it holds WHILE it runs
/// is Rust's to weigh, because Go frees a dead local wherever it stops being
/// read and Rust drops it at the end of its function (a kin `let` is no
/// block). A named page takes the flow path, as the owner's report does.
fn memory_peak_scenario() -> String {
    let doc = |rows: usize| -> String {
        let mut b = String::from(concat!(
            "<!doctype html><html lang=\"en\"><head><title>t</title><style>\n",
            ".cover { page: cover; break-after: page }\n",
            "table { border-collapse: collapse; width: 100%; font-variant-numeric: tabular-nums }\n",
            "th, td { padding: 1px 4px; border-bottom: 0.25pt solid #ccc; white-space: nowrap }\n",
            "td.n { text-align: right } tr:nth-child(even) td { background: #f6f6f6 }\n",
            "</style></head><body><div class=\"cover\">Annual report</div>"));
        for r in 0..rows {
            if r % 40 == 0 {
                if r > 0 { b.push_str("</tbody></table>"); }
                b.push_str(&format!("<h3>Ledger {}</h3><table><thead><tr><th>Account<th>Q1<th>Q2<th>Q3<th>Q4<th>Total</thead><tbody>", r / 40));
            }
            b.push_str(&format!("<tr><td>Account {}", r));
            for c in 0..5 {
                b.push_str(&format!("<td class=\"n\">{},{:03}.{:02}", (r * 7 + c) % 97, (r * 131 + c * 17) % 1000, (r + c) % 100));
            }
        }
        b.push_str("</tbody></table></body></html>");
        b
    };
    let run = |rows: usize| -> (i64, i64, i64) {
        let mut c = nome_api::Config::new();
        ok(c.setting("pdf-ua", "no"));
        let e = nome_api::Engine::new(&c);
        let mut d = ok(e.expand(&doc(rows)));
        ok(d.resolve(&e));
        let before = peak_reset();
        let p = ok(e.project(&mut d, nome_api::Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 }));
        let peak = PEAK.load(Ordering::Relaxed) - before;
        let kept = LIVE.load(Ordering::Relaxed) - before;
        let boxes = p.boxes() as i64;
        drop(p);
        (peak as i64 - kept as i64, kept as i64, boxes)
    };
    let (ts, _, bs) = run(200);
    let (tl, _, bl) = run(800);
    if bl <= bs || tl <= ts { return format!("no growth: {} boxes {} bytes, then {} boxes {} bytes", bs, ts, bl, tl); }
    // THE BUDGET, in the layout's own unit: the model is a row a box
    // (`bm-stride` cells), and the flow holds one more whole copy of it at
    // its peak (the frame's model, `fg-restore`) -- two rows; `fg-bands`'
    // base copy is gone (D1703). Everything else the rounds hold beyond
    // what the projection keeps (the text cache's records, per-box scratch)
    // gets one row more. Main before D1633 held 4.4 rows (the named-page raw
    // copy to the end, the tainted records beside their replacements);
    // D1633 held 3.3, D1703 2.8. D1854: the row is the WIDEST dense row a box
    // has, the unit the node clamp is in -- the model's 24 cells now, the
    // text cache's 26 -- because its records are the third row and they
    // did not shrink with the model (313 bytes at 28 model cells, 297 at 24).
    let row = std::cmp::max(nome::blocklayout::bm_stride(), nome::textpass::tc_stride()) as i64 * 4;
    let per = (tl - ts) / (bl - bs);
    if per >= row * 3 {
        return format!("heavy: the projection's peak holds {} bytes a box added beyond what it keeps, 3 widest dense rows are {}", per, row * 3);
    }
    // D1702: AND `render` GIVES THE CASCADE'S WORKING ARENAS BACK once the
    // box tree is built (`cw-release-working`: the element list, the
    // matches, their order and the kept matches). The same staged pipeline
    // twice, once with the document marked as `render` marks its own
    // (`own_as_render`), differs in nothing else, so the difference of the
    // two peaks a table row added is what the release takes off the peak.
    // The bound is derived from the arenas' layout: every element of a row
    // (a `tr` and six cells) matches at least one rule -- the UA sheet's
    // display -- so the matches are at least `cw-match-stride` cells an
    // element and the kept matches as many again; the element list holds a
    // cell a node (13 a row: seven elements, six texts) and five key cells
    // an element. Half of that a row must be gone. Rust's allocation is
    // deterministic, so the difference is exact.
    let medium = || nome_api::Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 };
    let staged = |rows: usize, owned: bool| -> i64 {
        let mut c = nome_api::Config::new();
        ok(c.setting("pdf-ua", "no"));
        let e = nome_api::Engine::new(&c);
        let src = doc(rows);
        let before = peak_reset();
        let mut d = ok(e.expand(&src));
        ok(d.resolve(&e));
        if owned { d.own_as_render(); }
        let mut p = ok(e.project(&mut d, medium()));
        ok(e.emit(&mut p, &mut d));
        (PEAK.load(Ordering::Relaxed) - before) as i64
    };
    // What a run leaves warm (the port's scratch pool, the engine's caches)
    // lowers the next run's peak, so the two are measured in both orders and
    // the smaller difference is taken: an order effect cannot pass for a
    // release, it shows in one order and against it in the other.
    // D1912: BOTH DOCUMENTS UNDER ONE CASCADE BATCH (4,096 elements; 500
    // rows are about 3,650), where the whole list's working arenas are the
    // document's and so are the release's to give back. Above a batch they
    // are a batch's (`memory-arenas` holds them there) and only the element
    // list is left to give back, 192 bytes a row, under what the owned
    // projection's own path holds beyond the caller's.
    staged(100, false);
    let held = staged(500, false) - staged(100, false);
    let owned = staged(500, true) - staged(100, true);
    let owned2 = staged(500, true) - staged(100, true);
    let held2 = staged(500, false) - staged(100, false);
    let gone = ((held - owned) / 400).min((held2 - owned2) / 400);
    let bound = (13 + 7 * 5 + 2 * 7 * nome::cascadeloop::cw_match_stride() as i64) * 4 / 2;
    if gone < bound {
        return format!("held: render's peak holds {} bytes a table row fewer than a caller's document's, the cascade's working arenas are over {} a row (halved)", gone, bound);
    }
    format!("lean: the projection's peak holds {} bytes a box added beyond what it keeps, under 3 widest dense rows ({}); render's peak {} bytes a table row under a caller's document's, the cascade's working arenas given back (over {})", per, row * 3, gone, bound)
}

/// D1888, D1889 (EW3): the Go `memory` scenario's class-arena bounds, on the
/// Rust host's own arenas: between the 200- and 800-row table documents (the
/// same classes) the style arena grows by under three cells a node added (a
/// start and a block an element, not two cells a row), its index past its
/// chain heads by under one (no starts of its own), and the computed-text
/// table by under three (a block and a parent a node; the sparse rows, five
/// cells a node by node, kept a block's); and (D1912, D1913) between the
/// 1,200- and 3,600-row documents, resolved, the cascade runs at least twice
/// the batches, one batch's working arenas grow by at most a quarter, and the
/// pseudo-elements' matches kept by under a cell a node added.
fn memory_arenas_scenario() -> String {
    let doc = |rows: usize| -> String {
        let mut b = String::from(concat!(
            "<!doctype html><html lang=\"en\"><head><title>t</title><style>\n",
            "table { border-collapse: collapse; width: 100%; font-variant-numeric: tabular-nums }\n",
            "th, td { padding: 1px 4px; border-bottom: 0.25pt solid #ccc; white-space: nowrap }\n",
            "td.n { text-align: right } tr:nth-child(even) td { background: #f6f6f6 }\n",
            "</style></head><body>"));
        for r in 0..rows {
            if r % 40 == 0 {
                if r > 0 { b.push_str("</tbody></table>"); }
                b.push_str(&format!("<h3>Ledger {}</h3><table><thead><tr><th>Account<th>Q1<th>Q2<th>Q3<th>Q4<th>Total</thead><tbody>", r / 40));
            }
            b.push_str(&format!("<tr><td>Account {}", r));
            for c in 0..5 {
                b.push_str(&format!("<td class=\"n\">{},{:03}.{:02}", (r * 7 + c) % 97, (r * 131 + c * 17) % 1000, (r + c) % 100));
            }
        }
        b.push_str("</tbody></table></body></html>");
        b
    };
    let run = |rows: usize| -> std::collections::HashMap<&'static str, i64> {
        let mut c = nome_api::Config::new();
        ok(c.setting("pdf-ua", "no"));
        let e = nome_api::Engine::new(&c);
        let mut d = ok(e.expand(&doc(rows)));
        ok(d.resolve(&e));
        let p = ok(e.project(&mut d, nome_api::Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 }));
        drop(p);
        d.cascade_arenas().into_iter().collect()
    };
    let (a, b) = (run(200), run(800));
    let dn = b["nodes"] - a["nodes"];
    if dn <= 0 || b["style-rows"] <= a["style-rows"] {
        return format!("no growth: {} nodes {} rows, then {} nodes {} rows", a["nodes"], a["style-rows"], b["nodes"], b["style-rows"]);
    }
    let ds = b["style"] - a["style"];
    if ds >= 3 * dn {
        return format!("style rows by row: {} cells over {} nodes added, a directory cell pair a row", ds, dn);
    }
    let dh = (b["style-index"] - a["style-index"]) - (b["style-index-buckets"] - a["style-index-buckets"]);
    if dh >= dn {
        return format!("style index starts of its own: {} cells past its chain heads over {} nodes added", dh, dn);
    }
    let dt = b["rows"] - a["rows"];
    if dt >= 3 * dn {
        return format!("sparse rows by node: the computed-text table {} cells over {} nodes added", dt, dn);
    }
    // D1912, D1913: the Go arm's `batchNote` -- one batch's working arenas
    // the same on a document three times as long, and the pseudo-elements'
    // matches kept by pseudo-element an element has.
    let resolved = |rows: usize| -> std::collections::HashMap<&'static str, i64> {
        let mut c = nome_api::Config::new();
        ok(c.setting("pdf-ua", "no"));
        let e = nome_api::Engine::new(&c);
        let mut d = ok(e.expand(&doc(rows)));
        ok(d.resolve(&e));
        d.cascade_arenas().into_iter().collect()
    };
    let (s, l) = (resolved(1200), resolved(3600));
    if s["batches"] < 2 || l["batches"] < 2 * s["batches"] {
        return format!("the cascade ran whole: {} batches over {} nodes, {} over {}", s["batches"], s["nodes"], l["batches"], l["nodes"]);
    }
    if l["batch-peak"] > s["batch-peak"] + s["batch-peak"] / 4 {
        return format!("working arenas by the document: one batch held {} cells over {} nodes, {} over {}", s["batch-peak"], s["nodes"], l["batch-peak"], l["nodes"]);
    }
    let dp = l["pseudo-matches"] - s["pseudo-matches"];
    if dp >= l["nodes"] - s["nodes"] {
        return format!("pseudo-element matches by element: {} cells kept over {} nodes added", dp, l["nodes"] - s["nodes"]);
    }
    format!("lean: over {} nodes added the style arena {} cells, its index past its heads {}, the computed-text table {}; cascade batches {} and {}, one batch's working arenas {} and {} cells, pseudo-element matches {} cells added",
        dn, ds, dh, dt, s["batches"], l["batches"], s["batch-peak"], l["batch-peak"], dp)
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}

// BG1a (D1623): see the Go arm's `sinkScenario`.
fn sink_doc(title: bool) -> String {
    let mut b = String::from("<!doctype html><html lang=\"en\">");
    if title { b.push_str("<title>Sink</title>"); }
    for i in 0..80 {
        b.push_str(&format!("<h1 id=\"p{}\" style=\"break-before: page\">Page {}</h1><p><a href=\"#p{}\">next</a> ", i, i, (i + 1) % 80));
        for j in 0..40 { b.push_str(&format!("word{}-{} ", i, j)); }
        b.push_str("</p>");
    }
    b.push_str("</html>");
    b
}

struct Chunks { b: Vec<u8>, n: usize }
impl std::io::Write for Chunks {
    fn write(&mut self, p: &[u8]) -> std::io::Result<usize> { self.n += 1; self.b.extend_from_slice(p); Ok(p.len()) }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}

struct FailingWriter { left: usize }
impl std::io::Write for FailingWriter {
    fn write(&mut self, p: &[u8]) -> std::io::Result<usize> {
        if p.len() > self.left { return Err(std::io::Error::other("disk full")); }
        self.left -= p.len();
        Ok(p.len())
    }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}

#[derive(Default)]
struct CountingSpill { b: Vec<u8>, fail: bool, counts: std::rc::Rc<std::cell::Cell<(usize, usize)>> }
impl nome_api::Spill for CountingSpill {
    fn write(&mut self, p: &[u8]) -> std::io::Result<()> {
        if self.fail { return Err(std::io::Error::other("spill device gone")); }
        let (w, r) = self.counts.get(); self.counts.set((w + 1, r));
        self.b.extend_from_slice(p);
        Ok(())
    }
    fn read_at(&mut self, at: u64, buf: &mut [u8]) -> std::io::Result<()> {
        let (w, r) = self.counts.get(); self.counts.set((w, r + 1));
        buf.copy_from_slice(&self.b[at as usize..at as usize + buf.len()]);
        Ok(())
    }
}

// D1914: THE HELD STORE GROWS BY ITS RECORDS ALONE. 4,096 records of 4,096
// cells (16 KB, a ledger page's) into a render's held store through the
// port's own forms, under the windowed render's mapped arenas, then every
// one read back: the mapped peak less what stays mapped must be under one
// piece, and each record its own cells.
fn held_growth_scenario() -> String {
    let _mapped = port::mapped_arenas();
    let mut sink = |_: &[u8]| -> std::io::Result<()> { Ok(()) };
    let mut spill = nome_api::MemorySpill::default();
    let store = std::rc::Rc::new(std::cell::RefCell::new(port::HeldStore::new(None)));
    let before = port::mapped_bytes().0;
    port::mapped_reset();
    let scope = port::EmissionScope::enter(port::Emission::new(&mut sink, &mut spill).with_held(Some(store.clone())));
    let (records, cells) = (4096i32, 4096i32);
    let mut rec = port::Cells::new();
    for k in 0..records {
        port::cells_drop(&mut rec, 0);
        for i in 0..cells { port::cells_push(&mut rec, k.wrapping_mul(7919) ^ i); }
        if port::held_put(&rec, 0, cells) != k { return format!("record {} was not numbered {}", k, k); }
    }
    let (live, peak) = port::mapped_bytes();
    let mut back = port::Cells::new();
    for k in 0..records {
        port::cells_drop(&mut back, 0);
        if port::held_get(k, &mut back) != cells { return format!("record {} did not come back whole", k); }
        for i in [0, cells / 2, cells - 1] {
            if port::cells_at(&back, i) != k.wrapping_mul(7919) ^ i { return format!("record {} came back changed at {}", k, i); }
        }
    }
    drop(scope);
    let m = |x: usize| x as f64 / 1048576.0;
    let (kept, over) = (live - before, peak.saturating_sub(live));
    let msg = format!("{} MiB of records, {:.1} MiB mapped for them, the peak {:.1} MiB over that (under 4)",
        records as usize * cells as usize * 4 >> 20, m(kept), m(over));
    if kept < (records as usize * cells as usize * 4) { return format!("the records are not in mapped pieces: {}", msg); }
    if over >= 4 << 20 { return format!("the held store copies as it grows: {}", msg); }
    format!("ok {}", msg)
}

// D1915: A WINDOWED RENDER'S HELD PAGES ON THE EMBEDDER'S SPILL, as the Go
// arm's `heldSpillScenario` (same words). A ledger forced windowed holds its
// pages for `counter(pages)` (D1902); in memory by default, and with a spill
// opener every held page goes to one spill opened for the render and is read
// back once at the last window, the whole render's bytes either way; a spill
// that fails is `spill-failed`, an error and not a panic.
fn held_spill_scenario(cases: &str) -> String {
    use nome_api::{Config, Engine, Medium};
    let src = std::fs::read_to_string(format!("{}/held-ledger.html", cases)).unwrap();
    let m = || Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 };
    let mut out: Vec<String> = Vec::new();
    let windowed = |pages: &str| { let mut c = Config::new(); c.setting("eager-window-pages", pages).unwrap(); c };
    let whole = Engine::new(&windowed("1000000")).render(&src, m()).unwrap_or_default();
    match Engine::new(&windowed("0")).render(&src, m()) {
        Ok(b) if b == whole && !b.is_empty() => out.push("held-same".to_string()),
        r => out.push(format!("held-differs({:?})", r.map(|b| b.len()).map_err(|e| e.to_string()))),
    }
    let counts = std::rc::Rc::new(std::cell::Cell::new((0usize, 0usize)));
    let opens = std::rc::Rc::new(std::cell::Cell::new(0usize));
    let mut sc = windowed("0");
    let (c2, o2) = (counts.clone(), opens.clone());
    sc.spill(move || { o2.set(o2.get() + 1); Ok(Box::new(CountingSpill { counts: c2.clone(), ..Default::default() }) as Box<dyn nome_api::Spill>) });
    match Engine::new(&sc).render(&src, m()) {
        Ok(got) if got == whole && counts.get().0 > 0 && counts.get().1 == counts.get().0 => out.push("held-spilled".to_string()),
        r => out.push(format!("held-not-spilled({:?} {:?})", r.err().map(|e| e.to_string()), counts.get())),
    }
    let mut fc = windowed("0");
    fc.spill(|| Ok(Box::new(CountingSpill { fail: true, ..Default::default() }) as Box<dyn nome_api::Spill>));
    match Engine::new(&fc).render(&src, m()) {
        Ok(_) => out.push("no-error".to_string()),
        Err(e) => out.push(format!("{}:{}", e.kind().as_str(), e.name())),
    }
    out.join(" ")
}

// VT5: the Encoder port's contract (limits.go's encoderScenario).
const ENCODER_DOC: &str = r##"<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"duration":"2s","cues":[
 {"id":"a","at":"0.5s","op":"class","target":"#b","add":"on"},
 {"id":"t","at":"1.2s","op":"text","target":"#b","text":"two"}]}</script>
 <style>body{margin:0}p{margin:0;font-size:12px}.on{color:red}</style></head><body><p id="b">one</p></body></html>"##;

#[derive(Default)]
struct ProbeState { next: usize, frames: usize, order: bool, finished: usize }
struct ProbeEncoder { fail_open: bool, fail_at: Option<usize>, st: std::rc::Rc<std::cell::RefCell<ProbeState>> }
struct ProbeSession { fail_at: Option<usize>, st: std::rc::Rc<std::cell::RefCell<ProbeState>> }
impl nome_api::Encoder for ProbeEncoder {
    fn name(&self) -> String { "probe".into() }
    fn capabilities(&self) -> nome_api::EncoderCapabilities {
        nome_api::EncoderCapabilities { formats: vec!["rgba8".into()], alpha: true, audio: false }
    }
    fn open(&self, info: &nome_api::StreamInfo, _out: &mut dyn std::io::Write)
        -> Result<Box<dyn nome_api::EncoderSession>, String> {
        if self.fail_open { return Err("no codec".into()); }
        { let mut s = self.st.borrow_mut(); s.frames = info.frames; s.order = true; }
        Ok(Box::new(ProbeSession { fail_at: self.fail_at, st: self.st.clone() }))
    }
}
impl nome_api::EncoderSession for ProbeSession {
    fn frame(&mut self, f: &nome_api::Picture<'_>, _out: &mut dyn std::io::Write) -> Result<(), String> {
        let mut s = self.st.borrow_mut();
        if f.index != s.next || f.span < 1 || f.pixels.len() != (f.width * f.height * 4) as usize { s.order = false; }
        s.next = f.index + f.span;
        if let Some(k) = self.fail_at { if f.index >= k { return Err("disk full".into()); } }
        Ok(())
    }
    fn finish(&mut self, _out: &mut dyn std::io::Write) -> Result<u64, String> { self.st.borrow_mut().finished += 1; Ok(0) }
}

fn encoder_scenario() -> String {
    use nome_api::{Config, Engine, Sequence, BuiltinEncoder};
    use std::collections::HashMap;
    let mut out: Vec<String> = Vec::new();
    fn word<T>(r: Result<T, nome_api::Error>) -> String {
        match r { Ok(_) => "no-error".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let seq = Sequence { range: String::new(), fps: String::new() };
    let none = HashMap::new();
    let gif = |sc: &nome_api::Scene| -> Vec<u8> {
        let enc = BuiltinEncoder::new("gif").unwrap();
        let mut b = Vec::new();
        match sc.encode(&seq, &none, &enc, &mut b) { Ok(_) => b, Err(e) => e.to_string().into_bytes() }
    };
    let probe = |fail_open: bool, fail_at: Option<usize>| {
        let st = std::rc::Rc::new(std::cell::RefCell::new(ProbeState::default()));
        (ProbeEncoder { fail_open, fail_at, st: st.clone() }, st)
    };
    let sc = Engine::new(&Config::new()).scene(ENCODER_DOC, None).unwrap();
    let first = gif(&sc);
    let (p, _) = probe(true, None);
    out.push(word(sc.encode(&seq, &none, &p, &mut std::io::sink())));
    let (p, _) = probe(false, Some(7));
    out.push(word(sc.encode(&seq, &none, &p, &mut std::io::sink())));
    let mut lc = Config::new(); lc.limit("frames", 5).unwrap();
    let limited = Engine::new(&lc).scene(ENCODER_DOC, None).unwrap();
    let (p, st) = probe(false, None);
    let r = limited.encode(&seq, &none, &p, &mut std::io::sink());
    if st.borrow().next == 0 { out.push(word(r)); } else { out.push(format!("framed-past-the-limit({})", st.borrow().next)); }
    let mut wc = Config::new(); wc.threads(4);
    let wide = Engine::new(&wc).scene(ENCODER_DOC, None).unwrap();
    let (p, st) = probe(false, None);
    let r = wide.encode(&seq, &none, &p, &mut std::io::sink());
    let q = st.borrow();
    if r.is_ok() && q.order && q.next == q.frames && q.frames == 20 && q.finished == 1 { out.push("serial".into()); }
    else { out.push(format!("not-serial({:?} order={} next={} frames={} finished={})", r.err().map(|e| e.to_string()), q.order, q.next, q.frames, q.finished)); }
    if gif(&sc) == first && gif(&wide) == first && first.len() > 100 { out.push("reused".into()); } else { out.push("not-reused".into()); }
    // VT-175: a callback may call its own scene -- a frame and the
    // diagnostics from inside frames -- and the sequence goes on.
    let at = nome_api::Time::parse("0.5s").unwrap();
    let want = sc.render_frame(&at, &none).unwrap_or_default();
    let said = format!("ok {}", sc.diagnostics().len());
    let (mut calls, mut inner) = (0, String::new());
    let r = sc.frames(&seq, &none, |_| {
        calls += 1;
        if calls == 1 {
            inner = match sc.render_frame(&at, &none) {
                Ok(f) if f == want => format!("ok {}", sc.diagnostics().len()),
                Ok(_) => "another-frame".into(),
                Err(e) => e.to_string(),
            };
        }
        Ok(())
    });
    if r.is_ok() && inner == said && calls > 1 && !want.is_empty() { out.push("reentrant".into()); }
    else { out.push(format!("not-reentrant({:?} {:?} {})", r.err().map(|e| e.to_string()), inner, calls)); }
    out.extend(audio_arms());
    out.join(" ")
}

// VT7: the audio plan at the encoder port (limits.go's audioArms).
const AUDIO_DOC: &str = r##"<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"16x16","fps":10,"duration":"1s","cues":[
 {"id":"p","at":"0.5s","op":"pause","target":"#a"}]}</script></head><body><audio id="a" src="%s" autoplay></audio></body></html>"##;

#[derive(Default)]
struct AudioProbe { plan: std::rc::Rc<std::cell::RefCell<Option<nome_api::AudioPlan>>> }
impl nome_api::Encoder for AudioProbe {
    fn name(&self) -> String { "audio-probe".into() }
    fn capabilities(&self) -> nome_api::EncoderCapabilities {
        nome_api::EncoderCapabilities { formats: vec!["rgba8".into()], alpha: true, audio: true }
    }
    fn open(&self, info: &nome_api::StreamInfo, _out: &mut dyn std::io::Write)
        -> Result<Box<dyn nome_api::EncoderSession>, String> {
        *self.plan.borrow_mut() = Some(info.audio.clone());
        Ok(Box::new(ProbeSession { fail_at: None, st: Default::default() }))
    }
}

fn audio_arms() -> Vec<String> {
    use nome_api::{Config, Engine, Sequence, BuiltinEncoder};
    use std::collections::HashMap;
    let mut out: Vec<String> = Vec::new();
    let seq = Sequence { range: String::new(), fps: String::new() };
    let none = HashMap::new();
    let doc = |src: &str| AUDIO_DOC.replace("%s", src);
    let sc = Engine::new(&Config::new()).scene(&doc("data:,tone"), None).unwrap();
    let want = sc.audio(&seq);
    let p = AudioProbe::default();
    let r2 = sc.encode(&seq, &none, &p, &mut std::io::sink());
    let g = p.plan.borrow().clone().unwrap_or_default();
    match (&want, &r2) {
        (Ok(w), Ok(_)) if g.segments.len() == 1 && g.sources.len() == 1 && g.sources[0].blob.as_deref() == Some(&b"tone"[..])
            && g.json == w.json && g.samples == 48000 && g.segments[0].length == 24000 && !g.segments[0].muted => out.push("audio".into()),
        _ => out.push(format!("not-audio({:?} {:?} {} {} {})", want.as_ref().err().map(|e| e.to_string()),
            r2.as_ref().err().map(|e| e.to_string()), g.segments.len(), g.sources.len(), g.samples)),
    }
    let dropped = |sc: &nome_api::Scene| sc.diagnostics().iter().filter(|d| d.name == "vt-audio-dropped").count();
    let gif = BuiltinEncoder::new("gif").unwrap();
    let quiet = Engine::new(&Config::new()).scene(&doc("data:,tone"), None).unwrap();
    let e1 = quiet.encode(&seq, &none, &gif, &mut std::io::sink());
    let e2 = quiet.encode(&seq, &none, &gif, &mut std::io::sink());
    if e1.is_ok() && e2.is_ok() && dropped(&quiet) == 1 && dropped(&sc) == 0 { out.push("dropped-once".into()); }
    else { out.push(format!("not-dropped-once({:?} {:?} {} {})", e1.err().map(|e| e.to_string()), e2.err().map(|e| e.to_string()), dropped(&quiet), dropped(&sc))); }
    let gone = Engine::new(&Config::new()).scene(&doc("https://nowhere.test/a.wav"), None).unwrap();
    let q = AudioProbe::default();
    let e3 = gone.encode(&seq, &none, &q, &mut std::io::sink());
    let loads = gone.diagnostics().iter().filter(|d| d.name == "vt-media-load").count();
    let g = q.plan.borrow().clone().unwrap_or_default();
    if e3.is_ok() && g.segments.is_empty() && g.sources.is_empty() && loads == 1 && g.samples == 48000 { out.push("unloaded".into()); }
    else { out.push(format!("not-unloaded({:?} {} {} {})", e3.err().map(|e| e.to_string()), g.segments.len(), g.sources.len(), loads)); }
    out
}

// VT6: the MediaDecoder port's contract (limits.go's decoderScenario). A
// decoder whose open fails, whose frame fails, or whose answer is not its
// size's pixels is `media-decoder-failed`, a returned error, and the scene
// renders the same bytes after; a `media-bytes` limit of one byte evicts
// every picture and changes none.
const DECODER_DOC: &str = r##"<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"cues":[
 {"id":"gone","at":"1s","op":"remove","target":"#v"}]}</script>
 <style>body{margin:0}video{width:32px;height:24px}</style></head><body><video id="v" src="data:,media" autoplay></video></body></html>"##;

#[derive(Clone, Default)]
struct ProbeDecoder { fail_open: bool, bad_size: bool, fail_at: String }
struct ProbeMedia { p: ProbeDecoder }
impl nome_api::MediaDecoder for ProbeDecoder {
    fn name(&self) -> String { "probe".into() }
    fn capabilities(&self) -> Vec<String> { vec!["video".into()] }
    fn open(&self, _blob: &[u8], _url: &str) -> Result<Box<dyn nome_api::MediaSession>, String> {
        if self.fail_open { return Err("no codec".into()); }
        Ok(Box::new(ProbeMedia { p: self.clone() }))
    }
}
impl nome_api::MediaSession for ProbeMedia {
    fn info(&self) -> nome_api::MediaInfo {
        nome_api::MediaInfo { duration: Some(nome_api::Time::parse("4s").unwrap()), width: 16, height: 12, ..Default::default() }
    }
    fn frame(&mut self, req: &nome_api::MediaRequest) -> Result<nome_api::MediaFrame, String> {
        if !self.p.fail_at.is_empty() && req.time.as_str() == self.p.fail_at { return Err("corrupt frame".into()); }
        let mut n = (req.width * req.height * 4) as usize;
        if self.p.bad_size { n += 1; }
        let mut px: Vec<u8> = (0..n).map(|i| (i * 7) as u8).collect();
        for i in (3..px.len()).step_by(4) { px[i] = 255; }
        Ok(nome_api::MediaFrame { time: req.time.clone(), width: req.width, height: req.height, format: "rgba8".into(), pixels: Some(px) })
    }
}

fn decoder_scenario() -> String {
    use nome_api::{Config, Engine, Time};
    use std::collections::HashMap;
    let mut out: Vec<String> = Vec::new();
    fn word<T>(r: Result<T, nome_api::Error>) -> String {
        match r { Ok(_) => "no-error".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let none = HashMap::new();
    let scene = |mut cfg: Config, d: ProbeDecoder| {
        cfg.media_decoder(Some(std::sync::Arc::new(d)));
        Engine::new(&cfg).scene(DECODER_DOC, None).unwrap()
    };
    let (t0, t7) = (Time::parse("0s").unwrap(), Time::parse("0.7s").unwrap());
    out.push(word(scene(Config::new(), ProbeDecoder { fail_open: true, ..Default::default() }).render_frame(&t0, &none)));
    let sc = scene(Config::new(), ProbeDecoder { fail_at: "0.7s".into(), ..Default::default() });
    let first = sc.render_frame(&t0, &none);
    out.push(match &first { Ok(_) => "ok".to_string(), Err(_) => word(first.clone()) });
    out.push(word(sc.render_frame(&t7, &none)));
    match (sc.render_frame(&t0, &none), &first) {
        (Ok(again), Ok(f)) if again == *f => out.push("reused".into()),
        (r, _) => out.push(format!("not-reused({:?})", r.err().map(|e| e.to_string()))),
    }
    out.push(word(scene(Config::new(), ProbeDecoder { bad_size: true, ..Default::default() }).render_frame(&t0, &none)));
    let full = scene(Config::new(), ProbeDecoder::default());
    let mut lc = Config::new();
    lc.limit("media-bytes", 1).unwrap();
    let tight = scene(lc, ProbeDecoder::default());
    let mut same = true;
    for t in [&t0, &t7, &t0, &Time::parse("0.3s").unwrap(), &t7] {
        match (full.render_frame(t, &none), tight.render_frame(t, &none)) {
            (Ok(a), Ok(b)) if a == b => {}
            _ => same = false,
        }
    }
    out.push(if same { "bounded" } else { "not-bounded" }.into());
    out.join(" ")
}

fn sink_scenario() -> String {
    use nome_api::{Config, Engine, Medium};
    let m = || Medium { inline: 19200, first_room: 12800, next_room: 16000, mode: 0, dir: 0 };
    let mut out: Vec<String> = Vec::new();
    fn word(r: Result<(), nome_api::Error>) -> String {
        match r { Ok(_) => "no-error".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let same = |out: &mut Vec<String>, label: &str, e: &Engine, src: &str| -> Vec<u8> {
        let want = match e.render(src, m()) { Ok(b) => b, Err(x) => { out.push(format!("{}-failed({})", label, x)); return Vec::new(); } };
        let mut got = Chunks { b: Vec::new(), n: 0 };
        if let Err(x) = e.render_to(&mut got, src, m()) { out.push(format!("{}-failed({})", label, x)); return Vec::new(); }
        if want == got.b && want.len() > 65536 && (got.n > 1) == (label == "same") { out.push(label.to_string()); }
        else { out.push(format!("{}-differs({} {} {})", label, want.len(), got.b.len(), got.n)); }
        want
    };
    let mut pc = Config::new(); pc.setting("pdf-ua", "no").unwrap();
    let plain = Engine::new(&pc);
    let first = same(&mut out, "same", &plain, &sink_doc(false));
    let mut uc = Config::new(); uc.setting("pdf-ua", "yes").unwrap();
    same(&mut out, "same-held", &Engine::new(&uc), &sink_doc(true));
    out.push(word(plain.render_to(&mut FailingWriter { left: 1000 }, &sink_doc(false), m())));
    // D1630: only an imposed job's page streams wait in the spill.
    let mut tc = Config::new(); tc.setting("pdf-ua", "no").unwrap(); tc.setting("n-up", "2").unwrap();
    let two_up_first = Engine::new(&tc).render(&sink_doc(false), m()).unwrap_or_default();
    let mut fc = Config::new(); fc.setting("pdf-ua", "no").unwrap(); fc.setting("n-up", "2").unwrap();
    fc.spill(|| Ok(Box::new(CountingSpill { fail: true, ..Default::default() }) as Box<dyn nome_api::Spill>));
    out.push(word(Engine::new(&fc).render(&sink_doc(false), m()).map(|_| ())));
    let counts = std::rc::Rc::new(std::cell::Cell::new((0usize, 0usize)));
    let mut sc = Config::new(); sc.setting("pdf-ua", "no").unwrap(); sc.setting("n-up", "2").unwrap();
    let c2 = counts.clone();
    sc.spill(move || Ok(Box::new(CountingSpill { counts: c2.clone(), ..Default::default() }) as Box<dyn nome_api::Spill>));
    match Engine::new(&sc).render(&sink_doc(false), m()) {
        Ok(got) if got == two_up_first && counts.get().0 >= 2 && counts.get().1 >= 80 => out.push("spilled".to_string()),
        r => out.push(format!("not-spilled({:?} {:?})", r.err().map(|e| e.to_string()), counts.get())),
    }
    match plain.render(&sink_doc(false), m()) {
        Ok(again) if again == first => out.push("reused".to_string()),
        _ => out.push("not-reused".to_string()),
    }
    out.join(" ")
}

// ---------------------------------------------------------- D1698 (BG3a)
// GENERATORS, as the Go arm's `generatorsScenario` (same words).

const GEN_HEAD: &str = "<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style><table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>";
const GEN_TAIL: &str = "</tbody></table>";

fn gen_row(i: usize) -> String { format!("<tr><td>Account {}</td><td class=\"n\">{}</td></tr>", i, i * 37 % 1000) }
fn gen_doc(body: &str) -> String {
    format!("<!doctype html><html lang=\"en\"><head><title>Ledger</title></head><body><h1>Report</h1>{}<p>End.</p></body></html>", body)
}

#[derive(Default)]
struct GenLog { opens: usize, nexts: usize, closes: usize }

#[derive(Debug)]
struct Msg(&'static str);
impl std::fmt::Display for Msg { fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { f.write_str(self.0) } }
impl std::error::Error for Msg {}

struct Ledger { n: usize, at: usize, fail_at: i64, calls: i64, endless: bool, fail_close: bool, log: std::rc::Rc<std::cell::RefCell<GenLog>> }

impl nome_api::Generator for Ledger {
    fn next(&mut self, want: usize) -> Result<Option<String>, nome_api::GenError> {
        self.log.borrow_mut().nexts += 1;
        let call = self.calls;
        self.calls += 1;
        if call == self.fail_at { return Err(Box::new(Msg("cursor lost"))); }
        if self.endless { return Ok(Some(String::new())); }
        if self.at >= self.n { return Ok(None); }
        let mut b = String::new();
        let mut k = 0;
        while k < want && self.at < self.n { b.push_str(&gen_row(self.at)); self.at += 1; k += 1; }
        Ok(Some(b))
    }
    fn close(&mut self) -> Result<(), nome_api::GenError> {
        self.log.borrow_mut().closes += 1;
        if self.fail_close { return Err(Box::new(Msg("close refused"))); }
        Ok(())
    }
}

fn gen_config(log: &std::rc::Rc<std::cell::RefCell<GenLog>>, n: usize, fail_at: i64, endless: bool, fail_close: bool, fail_open: bool, replayable: bool) -> nome_api::Config {
    let mut c = nome_api::Config::new();
    c.setting("pdf-ua", "no").unwrap();
    let log = log.clone();
    c.generator("x-ledger", move |_ctx: &mut nome_api::Context| {
        log.borrow_mut().opens += 1;
        if fail_open { return Err(Box::new(Msg("no connection")) as nome_api::GenError); }
        Ok((nome_api::Frame { head: GEN_HEAD.to_string(), tail: GEN_TAIL.to_string(), state: String::new() },
            Box::new(Ledger { n, at: 0, fail_at, calls: 0, endless, fail_close, log: log.clone() }) as Box<dyn nome_api::Generator>))
    }, nome_api::GenOptions { token: Some("ledger@1".to_string()), replayable });
    c
}

fn generators_scenario(root: &str) -> String {
    use nome_api::{Config, Engine, Medium};
    use std::rc::Rc;
    use std::cell::RefCell;
    let m = || Medium { inline: 19200, first_room: 12800, next_room: 16000, mode: 0, dir: 0 };
    let mut out: Vec<String> = Vec::new();
    fn word<T>(r: &Result<T, nome_api::Error>) -> String {
        match r { Ok(_) => "no-error".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let log = || Rc::new(RefCell::new(GenLog::default()));
    // (a) the rows as a generator == the rows as a declarative shadow root.
    let rows: String = (0..300).map(gen_row).collect();
    let dsd = gen_doc(&format!("<x-ledger><template shadowrootmode=\"open\">{}{}{}</template></x-ledger>", GEN_HEAD, rows, GEN_TAIL));
    let mut pc = Config::new(); pc.setting("pdf-ua", "no").unwrap();
    let want = Engine::new(&pc).render(&dsd, m()).unwrap_or_default();
    let l = log();
    let gen_engine = Engine::new(&gen_config(&l, 300, -1, false, false, false, false));
    let got = gen_engine.render(&gen_doc("<x-ledger></x-ledger>"), m());
    let mut sink: Vec<u8> = Vec::new();
    let got2 = gen_engine.render_to(&mut sink, &gen_doc("<x-ledger></x-ledger>"), m());
    match (&got, &got2) {
        (Ok(b), Ok(())) if *b == want && sink == want && l.borrow().closes == 2 => out.push(format!("same(nexts={})", l.borrow().nexts)),
        _ => out.push(format!("differs({} {} {})", word(&got), word(&got2), l.borrow().closes)),
    }
    // (b) a failing next, open and close.
    let fail = |out: &mut Vec<String>, label: &str, place: &str, cause: &str, want_closes: usize, cfg: Config, l: &Rc<RefCell<GenLog>>| {
        let r = Engine::new(&cfg).render(&gen_doc("<x-ledger></x-ledger>"), m());
        let mut w = format!("{}:{}", label, word(&r));
        if let Err(e) = &r {
            if e.message().contains(&format!("the generator for <x-ledger> failed {}: {}", place, cause)) { w.push_str(":named"); }
            if let Some(src) = std::error::Error::source(e) {
                if src.downcast_ref::<Msg>().map(|m| m.0 == cause).unwrap_or(false) { w.push_str(":cause"); }
            }
        }
        w.push_str(&format!(":closes={}", l.borrow().closes));
        if l.borrow().closes != want_closes { w.push_str("(wrong)"); }
        out.push(w);
    };
    let l1 = log(); fail(&mut out, "next", "at chunk 2", "cursor lost", 1, gen_config(&l1, 300, 2, false, false, false, false), &l1);
    let l2 = log(); fail(&mut out, "open", "opening", "no connection", 0, gen_config(&l2, 300, -1, false, false, true, false), &l2);
    let l3 = log(); fail(&mut out, "close", "closing", "close refused", 1, gen_config(&l3, 300, -1, false, true, false, false), &l3);
    // (c) memoised and replayable, through a render its Packs runs twice.
    let cat = std::fs::read(format!("{}/gen-catalogue.tsv", root)).unwrap_or_default();
    let dict = std::fs::read(format!("{}/gen-hyph.tex", root)).unwrap_or_default();
    let packed = gen_doc("<p lang=\"pl\" style=\"hyphens:auto;width:9em\">Konstantynopolita&#324;czykowianeczka nied&#378;wiedziowatych przeciwdzia&#322;aj&#261;cych</p><x-ledger></x-ledger>");
    let mut pdfs: Vec<Vec<u8>> = Vec::new();
    for (i, replayable) in [false, true].iter().enumerate() {
        let l = log();
        let d2 = dict.clone();
        let p = nome_api::packs::Packs::new().mode(nome_api::packs::Mode::Cache)
            .cache_dir(Some(std::path::PathBuf::from(format!("{}/gen-cache-rust-{}", root, i))))
            .catalogue(cat.clone())
            .on_pack_needed(move |_r| nome_api::packs::PackDecision::Provide(d2.clone()));
        let mut c = gen_config(&l, 100, -1, false, false, false, *replayable);
        c.packs(Some(Rc::new(p)));
        let label = if *replayable { "replay" } else { "memo" };
        match Engine::new(&c).render(&packed, m()) {
            Ok(b) => {
                pdfs.push(b);
                let g = l.borrow();
                out.push(format!("{}:opens={}:nexts={}:closes={}", label, g.opens, g.nexts, g.closes));
            }
            Err(e) => out.push(format!("{}:{}:{}", label, e.kind().as_str(), e.name())),
        }
    }
    out.push(if pdfs.len() == 2 && pdfs[0] == pdfs[1] { "equal".to_string() } else { "unequal".to_string() });
    // (d) the limits, by name, and close ran.
    let limit = |out: &mut Vec<String>, label: &str, cfg: Config, l: &Rc<RefCell<GenLog>>| {
        let r = Engine::new(&cfg).render(&gen_doc("<x-ledger></x-ledger>"), m());
        out.push(format!("{}:{}:closes={}", label, word(&r), l.borrow().closes));
    };
    let l4 = log(); let mut c4 = gen_config(&l4, 300, -1, false, false, false, false); c4.limit("generated-bytes", 2000).unwrap();
    limit(&mut out, "bytes", c4, &l4);
    let l5 = log(); let mut c5 = gen_config(&l5, 0, -1, true, false, false, false); c5.limit("work", 1).unwrap();
    limit(&mut out, "gas", c5, &l5);
    let l6 = log(); limit(&mut out, "endless", gen_config(&l6, 0, -1, true, false, false, false), &l6);
    out.push(format!("endless-nexts={}", l6.borrow().nexts));
    match gen_engine.render(&gen_doc("<x-ledger></x-ledger>"), m()) {
        Ok(again) if again == want => out.push("reused".to_string()),
        _ => out.push("not-reused".to_string()),
    }
    out.join(" ")
}

// D1827 (B37): a replayable source that changes on reopen; see limits.go.
const REPLAY_SRC: &str = "<!doctype html><style>@page{size:440px 450px;margin:30px;@bottom-right{content:counter(page) \"/\" counter(pages)}}body{page:ledger;margin:0}x-rows{display:block}</style><x-rows></x-rows>";
const REPLAY_HEAD: &str = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
const REPLAY_ROWS: usize = 2600;

fn replay_row(i: usize, open: i64, change: i64, how: &str) -> String {
    let mut cell = "<td>";
    let mut name = format!("Entry {}", i);
    if how == "wide" && i == 2500 {
        name = "W".repeat(60);
    } else if open == change && i == 2500 {
        if how == "decline" { cell = "<td data-a=\"1\">"; } else { name = "Changed ".repeat(200); }
    }
    format!("<tr><td>{}</td>{}{}</td></tr>\n", i, cell, name)
}

struct ReplayLedger { at: usize, open: i64, change: i64, how: &'static str, log: std::rc::Rc<std::cell::RefCell<GenLog>> }

impl nome_api::Generator for ReplayLedger {
    fn next(&mut self, want: usize) -> Result<Option<String>, nome_api::GenError> {
        self.log.borrow_mut().nexts += 1;
        if self.at >= REPLAY_ROWS { return Ok(None); }
        let mut b = String::new();
        let mut k = 0;
        while k < want.min(37) && self.at < REPLAY_ROWS { b.push_str(&replay_row(self.at, self.open, self.change, self.how)); self.at += 1; k += 1; }
        Ok(Some(b))
    }
    fn close(&mut self) -> Result<(), nome_api::GenError> { self.log.borrow_mut().closes += 1; Ok(()) }
}

fn pdf_count(b: &[u8]) -> usize { b.windows(5).filter(|w| *w == b"%PDF-").count() }

// `cli`: the staged CLI's entry point (`try_render_windows`), whose writer is
// a part file it deletes on a miss, so a late layout decline is a miss, not an
// error; a changed source is the error there too (D1839).
fn replay_scenario(cli: bool) -> String {
    let mut out: Vec<String> = Vec::new();
    {
        let mut run = replay_runner(REPLAY_HEAD, cli, &mut out);
        run("stable", -1, "", true, true);
        run("count", 2, "text", true, true);
        run("count-decline", 2, "decline", true, true);
        run("write", 3, "text", true, true);
        run("late", 3, "decline", true, true);
        run("bytes", 3, "decline", false, true);
        run("render-count", 2, "text", false, true);
        run("render-write", 3, "text", false, true);
    }
    out.join(" ")
}

// ---------------------------------------------------------- D1832 (BG3b 4a)
// KNOWN COLUMN WIDTHS SKIP THE MEASURE PASS, as the Go arm's
// `widthsScenario` (same words).

const WIDTHS_FIXED_HEAD: &str = "<style>table{table-layout:fixed;width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th style=\"width:120px\">ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
const WIDTHS_DECLARED_HEAD: &str = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}th,td{width:150px}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";

fn widths_scenario() -> String {
    let mut out: Vec<String> = Vec::new();
    {
        let mut fixed = replay_runner(WIDTHS_FIXED_HEAD, false, &mut out);
        fixed("fixed", -1, "", true, true);
        fixed("fixed-count", 1, "text", true, true);
        fixed("fixed-write", 2, "text", true, true);
        fixed("fixed-bytes", 2, "decline", false, true);
        fixed("fixed-render", 2, "text", false, true);
        fixed("fixed-once", -1, "", true, false);
    }
    {
        let mut declared = replay_runner(WIDTHS_DECLARED_HEAD, false, &mut out);
        declared("declared", -1, "", true, true);
        declared("declared-wide", -1, "wide", true, true);
    }
    out.join(" ")
}

fn replay_runner<'a>(head: &'static str, cli: bool, out: &'a mut Vec<String>) -> impl FnMut(&str, i64, &'static str, bool, bool) + 'a {
    use nome_api::{Config, Engine, Medium};
    use std::rc::Rc;
    use std::cell::RefCell;
    let m = || Medium { inline: 440 * 64, first_room: 450 * 64, next_room: 450 * 64, mode: 0, dir: 0 };
    let literal = move |how: &str| {
        let rows: String = (0..REPLAY_ROWS).map(|i| replay_row(i, 0, -1, how)).collect();
        let doc = REPLAY_SRC.replacen("</x-rows>", &format!("<template shadowrootmode=\"open\">{}{}</tbody></table></template></x-rows>", head, rows), 1);
        Engine::new(&Config::new()).render(&doc, m()).unwrap()
    };
    let plain = literal("");
    move |label: &str, change: i64, how: &'static str, streamed: bool, replayable: bool| {
        let want = if how == "wide" { literal(how) } else { plain.clone() };
        let l = Rc::new(RefCell::new(GenLog::default()));
        let mut c = Config::new();
        let log = l.clone();
        c.generator("x-rows", move |_ctx: &mut nome_api::Context| {
            log.borrow_mut().opens += 1;
            let open = log.borrow().opens as i64;
            Ok((nome_api::Frame { head: head.to_string(), tail: "</tbody></table>".to_string(), state: String::new() },
                Box::new(ReplayLedger { at: 0, open, change, how, log: log.clone() }) as Box<dyn nome_api::Generator>))
        }, nome_api::GenOptions { token: None, replayable });
        let e = Engine::new(&c);
        let mut got: Vec<u8> = Vec::new();
        let mut w = format!("{}:", label);
        let r = if cli {
            match e.try_render_windows(&mut got, REPLAY_SRC, m()) {
                Ok(true) => Ok(()),
                Ok(false) => { w.push_str("miss:"); got = e.render(REPLAY_SRC, m()).unwrap_or_default(); Ok(()) }
                Err(x) => Err(x),
            }
        } else if streamed {
            e.render_to(&mut got, REPLAY_SRC, m())
        } else {
            e.render(REPLAY_SRC, m()).map(|b| { got = b; })
        };
        match r {
            Ok(()) if got == want => w.push_str("same"),
            Ok(()) => w.push_str(&format!("differs({})", pdf_count(&got))),
            Err(x) => {
                w.push_str(&format!("{}:{}", x.kind().as_str(), x.name()));
                if x.message().contains("the generator for <x-rows> failed at chunk ") && x.message().ends_with(": generator content changed on replay") { w.push_str(":changed"); }
                w.push_str(&format!(":files={}", pdf_count(&got)));
            }
        }
        w.push_str(&format!(":opens={}", l.borrow().opens));
        if l.borrow().closes != l.borrow().opens { w.push_str(&format!("(closes={})", l.borrow().closes)); }
        out.push(w);
    }
}

fn generated_bytes_scenario() -> String {
    caught(|| {
        let l = std::rc::Rc::new(std::cell::RefCell::new(GenLog::default()));
        let e = nome_api::Engine::new(&gen_config(&l, 3, -1, false, false, false, false));
        if let Err(x) = e.render(&gen_doc("<x-ledger></x-ledger>"), nome_api::Medium { inline: 19200, first_room: 12800, next_room: 16000, mode: 0, dir: 0 }) {
            panic!("{}", x.message());
        }
    })
}

// ---------------------------------------------------------- D1728 (B27 RQ8)
// THE RASTER PORT (seam v3), as the Go arm's `rasterScenario` (same words).

const RASTER_DOC: &str = "<style>@page{size:120px 60px;margin:0}body{margin:0}div{height:60px}.a{background:#08f}.b{background:linear-gradient(red,blue)}</style><div class=a></div><div class=b style=\"break-before:page\"></div>";
const RASTER_TEXT: &str = "<style>@page{size:120px 60px;margin:5px 3px}body{margin:4px;font:15px sans-serif}p{transform:rotate(-7deg) translate(2px,1px)}</style><p>Hg&eacute; 12</p>";
const RASTER_ISLAND: &str = "<style>@page{size:120px 60px;margin:0}body{margin:0}</style><div style=\"margin:10px;width:30px;height:30px;background:#f00;filter:blur(2px)\"></div>";
// Four PNG pages each drawing the same image: its id is defined on the
// session once.
const RASTER_IMAGE: &str = "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">";

/// What a fake backend saw: its sessions, definitions, sentences, and the
/// most calls it saw at once.
#[derive(Default)]
struct FakeSeen { notes: Vec<String>, drawn: usize, opened: usize, closed: usize,
                  defined: std::collections::HashMap<u64, usize>, inside: usize, most: usize }

/// Draws every unit it is handed as opaque magenta and declares every
/// capability but `lacks`.
#[derive(Default)]
struct FakeRaster { lacks: &'static str, fail: &'static str, serial: bool, seen: std::sync::Arc<std::sync::Mutex<FakeSeen>> }

impl FakeRaster {
    fn seen(&self) -> std::sync::MutexGuard<'_, FakeSeen> { self.seen.lock().unwrap_or_else(|p| p.into_inner()) }
}

impl nome_api::RasterBackend for FakeRaster {
    fn name(&self) -> &str { "fake" }
    fn capabilities(&self) -> Vec<String> {
        let mut out: Vec<String> = nome_api::raster_capabilities().into_iter().filter(|w| w != self.lacks).collect();
        out.push("a-word-nome-does-not-know".to_string());
        out
    }
    fn concurrency(&self) -> nome_api::RasterConcurrency {
        if self.serial { nome_api::RasterConcurrency::Serial } else { nome_api::RasterConcurrency::Concurrent }
    }
    fn open(&self) -> Result<Box<dyn nome_api::RasterSession>, String> {
        self.seen().opened += 1;
        Ok(Box::new(FakeSession { fail: self.fail, seen: self.seen.clone() }))
    }
}

struct FakeSession { fail: &'static str, seen: std::sync::Arc<std::sync::Mutex<FakeSeen>> }

impl FakeSession {
    fn seen(&self) -> std::sync::MutexGuard<'_, FakeSeen> { self.seen.lock().unwrap_or_else(|p| p.into_inner()) }
    /// Counts the call in flight for 2 ms; the guard counts it out.
    fn enter(&self) -> FakeCall<'_> {
        { let mut s = self.seen(); s.inside += 1; if s.inside > s.most { s.most = s.inside; } }
        std::thread::sleep(std::time::Duration::from_millis(2));
        FakeCall(self)
    }
}

struct FakeCall<'a>(&'a FakeSession);
impl Drop for FakeCall<'_> {
    fn drop(&mut self) { self.0.seen().inside -= 1; }
}

impl nome_api::RasterSession for FakeSession {
    fn define(&self, r: &nome_api::RasterResource) -> Result<(), String> {
        let _in = self.enter();
        *self.seen().defined.entry(r.id).or_insert(0) += 1;
        Ok(())
    }
    fn render(&self, u: &nome_api::RasterUnit, dst: &mut [u8]) -> Result<(), String> {
        let _in = self.enter();
        if self.fail == "error" { return Err("the fake backend refuses".into()); }
        if self.fail == "panic" { panic!("the fake backend panics"); }
        if u.tape.len() < 72 || &u.tape[..4] != b"NRT3" || u.format.sample != "u8" || u.format.alpha != "premultiplied"
            || dst.len() != u.width as usize * u.height as usize * 4
        {
            return Err("not a tape v3 unit in the display format".into());
        }
        self.seen().drawn += 1;
        for p in dst.chunks_exact_mut(4) { p.copy_from_slice(&[255, 0, 255, 255]); }
        Ok(())
    }
    fn notice(&self, note: &str) { self.seen().notes.push(note.to_string()); }
    fn close(&self) { self.seen().closed += 1; }
}

/// The built-in behind the port declaring every capability but `glyph-font`,
/// so glyph runs reach it as outlines (command 64).
#[derive(Default)]
struct OutlineTape { renders: std::sync::Arc<std::sync::atomic::AtomicUsize> }
impl nome_api::RasterBackend for OutlineTape {
    fn name(&self) -> &str { "outline-tape" }
    fn capabilities(&self) -> Vec<String> {
        nome_api::RasterBackend::capabilities(&nome_api::TapeBackend).into_iter().filter(|w| w != "glyph-font").collect()
    }
    fn concurrency(&self) -> nome_api::RasterConcurrency { nome_api::RasterConcurrency::Serial }
    fn open(&self) -> Result<Box<dyn nome_api::RasterSession>, String> {
        Ok(Box::new(OutlineSession { inner: nome_api::RasterBackend::open(&nome_api::TapeBackend)?, renders: self.renders.clone() }))
    }
}

struct OutlineSession { inner: Box<dyn nome_api::RasterSession>, renders: std::sync::Arc<std::sync::atomic::AtomicUsize> }
impl nome_api::RasterSession for OutlineSession {
    fn define(&self, r: &nome_api::RasterResource) -> Result<(), String> { self.inner.define(r) }
    fn render(&self, u: &nome_api::RasterUnit, dst: &mut [u8]) -> Result<(), String> {
        self.renders.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
        self.inner.render(u, dst)
    }
    fn notice(&self, note: &str) { self.inner.notice(note) }
    fn close(&self) { self.inner.close() }
}

/// A backend's sentences summed: how many units each rasteriser drew and,
/// for the fallbacks, what the backend lacked.
fn raster_words(notes: &[String]) -> String {
    let (mut backend, mut builtin, mut reference) = (0, 0, 0);
    let mut lacked: Vec<String> = Vec::new();
    for n in notes {
        if n.ends_with(": drawn by the raster backend") { backend += 1; }
        else if let Some(i) = n.find("the raster backend lacks ") {
            builtin += 1;
            let w = n[i + "the raster backend lacks ".len()..].to_string();
            if !lacked.contains(&w) { lacked.push(w); }
        } else if n.ends_with("the quality preset uses the reference") { reference += 1; }
    }
    lacked.sort();
    if reference > 0 { return format!("backend={} builtin={} reference={}:{}", backend, builtin, reference, lacked.join(",")); }
    format!("backend={} builtin={}:{}", backend, builtin, lacked.join(","))
}

fn png_pages(b: &[u8]) -> Vec<Vec<u8>> {
    let sig = b"\x89PNG\r\n\x1a\n";
    let mut starts: Vec<usize> = (0..b.len().saturating_sub(7)).filter(|&i| &b[i..i + 8] == sig).collect();
    starts.push(b.len());
    starts.windows(2).map(|w| b[w[0]..w[1]].to_vec()).collect()
}

fn raster_scenario() -> String {
    use nome_api::{Config, Engine, Medium};
    use std::sync::Arc;
    let m = || Medium { inline: 7680, first_room: 3840, next_room: 3840, mode: 0, dir: 0 };
    let mut out: Vec<String> = Vec::new();
    fn word(r: Result<Vec<u8>, nome_api::Error>) -> String {
        match r { Ok(_) => "no-error".to_string(), Err(e) => format!("{}:{}", e.kind().as_str(), e.name()) }
    }
    let engine = |format: &str, quality: &str, threads: usize, b: Option<Arc<dyn nome_api::RasterBackend>>| {
        let mut c = Config::new(); c.setting("pdf-ua", "no").unwrap();
        if !format.is_empty() { c.setting("output-format", format).unwrap(); }
        if !quality.is_empty() { c.setting("quality", quality).unwrap(); }
        if threads > 1 { c.threads(threads); }
        c.raster_backend(b); Engine::new(&c)
    };
    let png = |b: Option<Arc<dyn nome_api::RasterBackend>>| engine("png", "", 1, b);
    let base = png(None);
    let want = base.render(RASTER_DOC, m()).unwrap_or_default();
    match png(Some(Arc::new(nome_api::TapeBackend))).render(RASTER_DOC, m()) {
        Ok(got) if got == want => out.push("tape:same".into()),
        r => out.push(format!("tape:differs({:?})", r.err().map(|e| e.to_string()))),
    }
    let twant = base.render(RASTER_TEXT, m()).unwrap_or_default();
    let outline = Arc::new(OutlineTape::default());
    let renders = outline.renders.clone();
    match png(Some(outline)).render(RASTER_TEXT, m()) {
        Ok(got) if got == twant && renders.load(std::sync::atomic::Ordering::SeqCst) == 1 => out.push("outline:same".into()),
        r => out.push(format!("outline:differs({:?} {})", r.err().map(|e| e.to_string()), renders.load(std::sync::atomic::Ordering::SeqCst))),
    }
    let fake = Arc::new(FakeRaster { lacks: "gradient-linear", ..Default::default() });
    let got = png(Some(fake.clone())).render(RASTER_DOC, m());
    let (wp, gp) = (png_pages(&want), png_pages(got.as_deref().unwrap_or(&[])));
    if got.is_ok() && wp.len() == 2 && gp.len() == 2 && wp[0] != gp[0] && wp[1] == gp[1] {
        out.push("fake:page1-drawn,page2-builtin".into());
    } else {
        out.push(format!("fake:wrong({:?} {} {})", got.as_ref().err().map(|e| e.to_string()), wp.len(), gp.len()));
    }
    out.push(raster_words(&fake.seen().notes));
    { let s = fake.seen(); out.push(format!("sessions:{}/{}", s.opened, s.closed)); }
    // VT-101: at a reference preset the backend draws nothing.
    let master = Arc::new(FakeRaster::default());
    match engine("png", "master", 1, Some(master.clone())).render(RASTER_DOC, m()) {
        Ok(got) if got == want && master.seen().drawn == 0 => out.push(format!("master:{}", raster_words(&master.seen().notes))),
        r => out.push(format!("master:wrong({:?} {})", r.err().map(|e| e.to_string()), master.seen().drawn)),
    }
    // VT-103: one image on four pages is defined once; VT-106: a serial
    // backend is never called twice at once, even from four workers.
    let images = Arc::new(FakeRaster { serial: true, ..Default::default() });
    let doc = format!("<style>@page{{size:40px 40px;margin:0}}body{{margin:0}}img{{display:block;width:40px;height:40px;break-after:page}}</style>{}",
                      RASTER_IMAGE.repeat(4));
    match engine("png", "", 4, Some(images.clone())).render(&doc, m()) {
        Ok(_) => {
            let s = images.seen();
            let most = s.defined.values().copied().max().unwrap_or(0);
            out.push(format!("defined:{}-at-most-{} serial:{} drawn:{}", s.defined.len(), most, s.most, s.drawn));
        }
        Err(e) => out.push(format!("images:wrong({})", e)),
    }
    let pdf = |b: Option<Arc<dyn nome_api::RasterBackend>>| engine("", "", 1, b);
    let pwant = pdf(None).render(RASTER_ISLAND, m()).unwrap_or_default();
    let island = Arc::new(FakeRaster { lacks: "filter-blur", ..Default::default() });
    let pgot = pdf(Some(island.clone())).render(RASTER_ISLAND, m());
    let notes = island.seen().notes.iter()
        .filter(|n| n.starts_with("filter island (") && n.ends_with(": drawn by the raster backend")).count();
    let drawn = island.seen().drawn;
    let words = raster_words(&island.seen().notes);
    match &pgot {
        Ok(p) if *p != pwant && notes == 1 && drawn == notes && words == "backend=1 builtin=1:filter-blur" => out.push("island:drawn".into()),
        r => out.push(format!("island:wrong({:?} {} {})", r.as_ref().err().map(|e| e.to_string()), notes, drawn)),
    }
    let native = Arc::new(FakeRaster::default());
    let ngot = pdf(Some(native.clone())).render(RASTER_ISLAND, m());
    let (ndrawn, nwords) = { let s = native.seen(); (s.drawn, raster_words(&s.notes)) };
    if ngot.is_ok() && ngot.as_ref().ok() != pgot.as_ref().ok() && ndrawn == 2 && nwords == "backend=2 builtin=0:" {
        out.push("primitive:drawn".into());
    } else {
        out.push(format!("primitive:wrong({:?} {})", ngot.err().map(|e| e.to_string()), ndrawn));
    }
    out.push(word(png(Some(Arc::new(FakeRaster { fail: "error", ..Default::default() }))).render(RASTER_DOC, m())));
    out.push(word(png(Some(Arc::new(FakeRaster { fail: "panic", ..Default::default() }))).render(RASTER_DOC, m())));
    match base.render(RASTER_DOC, m()) {
        Ok(again) if again == want => out.push("reused".into()),
        _ => out.push("not-reused".into()),
    }
    out.join(" ")
}

/// D1896: ONE WINDOWED RENDER'S MEMORY, for `limits`' `window-rss` row: the
/// document at `path` (a `financial.py` ledger, windowed by the default
/// eager route) rendered to a sink, then the most the heap held (the
/// counting allocator), the most the windows' arenas held in mapped pages
/// (`port::mapped_bytes`, D1895) and the process's maximum resident set, in
/// bytes (getrusage: bytes on Darwin, KiB elsewhere). The shell compares two
/// sizes in fresh processes: what the process keeps must not grow with the
/// windows while what it holds live does not.
fn window_rss_scenario(path: &str) -> String {
    #[repr(C)]
    struct Rusage { times: [i64; 4], maxrss: i64, rest: [i64; 13] }
    extern "C" { fn getrusage(who: i32, r: *mut Rusage) -> i32; }
    let src = std::fs::read_to_string(path).unwrap();
    let e = nome_api::Engine::new(&nome_api::Config::new());
    let before = peak_reset();
    port::mapped_reset();
    let mut out = CountingSink(0);
    if let Err(x) = e.render_to(&mut out, &src, nome_api::Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 }) {
        return format!("render-failed({})", x);
    }
    let heap = PEAK.load(Ordering::Relaxed) - before;
    let mapped = port::mapped_bytes().1;
    let mut r = Rusage { times: [0; 4], maxrss: 0, rest: [0; 13] };
    unsafe { getrusage(0, &mut r); }
    let rss = if cfg!(target_os = "macos") { r.maxrss } else { r.maxrss * 1024 };
    format!("bytes={} heap={} mapped={} rss={} src={}", out.0, heap, mapped, rss, src.len())
}

struct CountingSink(usize);
impl std::io::Write for CountingSink {
    fn write(&mut self, b: &[u8]) -> std::io::Result<usize> { self.0 += b.len(); Ok(b.len()) }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}
