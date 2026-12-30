// The EW4 oracle's Rust arm (BG2b-4b, D1890): `bb eagerwin --slice` runs
// kin/scripts/ewslice.go first, which writes the inputs it admitted and each
// one's unit count; this checks the same windows on the Rust host. One
// window over every unit renders `Engine::render`'s PDF byte for byte; every
// window of the same partition (three for a tracked input, a window's weight
// of units for a ledger or a book, and the first and the last unit alone)
// has every per-node row equal to the resident one (`Document::ew_diff`) and
// the resident tree with the other units taken out (`ew_diff_tree`).
//
// The census's element features are read here only as far as the units
// need them (whether an element is out of flow: `position` absolute or
// fixed, a float); the unit count is checked against the Go arm's, so a
// feature the units read and this misses is a FAIL, not a quiet difference.
mod nome;
mod port;
mod resources;
mod nome_api;

use nome::{dom, eagerwin};
use nome_api::{Config, Engine, Medium};

const BASE: &str = "https://example.org/d/";

fn medium() -> Medium {
    Medium { inline: 40800, first_room: 52800, next_room: 52800, mode: 0, dir: 0 }
}

fn group(name: &str) -> &'static str {
    if name.starts_with("ledger/") { return "ledger"; }
    if name.starts_with("book/") || name.starts_with("realistic/") { return "book"; }
    if name.starts_with("small/") { return "small"; }
    "tracked"
}

fn windows_of(name: &str, units: &port::Cells) -> Vec<(i32, i32)> {
    let s = eagerwin::ew_unit_stride();
    let n = port::cells_len(units) / s;
    if n == 0 { return vec![(0, 0)]; }
    let mut out = Vec::new();
    let g = group(name);
    if g == "ledger" || g == "book" {
        let (mut a, mut w) = (0, 0);
        for u in 0..n {
            w += port::cells_at(units, u * s + 3);
            if w >= eagerwin::ew_window_weight() || u == n - 1 {
                out.push((a, u + 1));
                a = u + 1;
                w = 0;
            }
        }
    } else {
        let step = (n + 2) / 3;
        let mut a = 0;
        while a < n {
            out.push((a, (a + step).min(n)));
            a += step;
        }
    }
    out.push((0, 1));
    if n > 1 { out.push((n - 1, n)); }
    out
}

fn bits(d: &mut nome_api::Document, el: i32) -> i32 {
    let mut b = 0;
    match d.value(el, "position").as_str() {
        "absolute" => b |= eagerwin::eb_abs(),
        "fixed" => b |= eagerwin::eb_fixed(),
        _ => {}
    }
    match d.value(el, "float").as_str() {
        "" | "none" => {}
        "left" | "right" | "inline-start" | "inline-end" => b |= eagerwin::eb_float(),
        "footnote" => b |= eagerwin::eb_footnote(),
        _ => b |= eagerwin::eb_page_float(),
    }
    let r = d.value(el, "float-reference");
    if r == "page" || r == "column" { b |= eagerwin::eb_page_float(); }
    b
}

struct Out {
    units: i32,
    windows: i32,
    kept_max: i32,
    nodes: i32,
    bytes_ok: bool,
    diffs: Vec<(&'static str, i32)>,
    skipped: String,
    err: String,
}

fn add(diffs: &mut Vec<(&'static str, i32)>, k: &'static str, v: i32) {
    match diffs.iter_mut().find(|(n, _)| *n == k) {
        Some(e) => e.1 += v,
        None => diffs.push((k, v)),
    }
}

fn one(name: &str, path: &str, root: &str, want_units: i32) -> Out {
    let mut out = Out { units: 0, windows: 0, kept_max: 0, nodes: 0, bytes_ok: false, diffs: Vec::new(),
                        skipped: String::new(), err: String::new() };
    let src = match std::fs::read_to_string(path) {
        Ok(s) => s,
        Err(e) => { out.err = e.to_string(); return out; }
    };
    let mut cfg = Config::new();
    cfg.base_url = BASE.to_string();
    let root = root.to_string();
    cfg.resolver("https", move |u: &str| {
        let rel = match u.strip_prefix(BASE) { Some(r) => r, None => return resources::Outcome::Absent };
        if rel.is_empty() || rel.contains("..") { return resources::Outcome::Absent; }
        match std::fs::read(std::path::Path::new(&root).join(rel)) {
            Ok(b) => resources::Outcome::Found(b),
            Err(_) => resources::Outcome::Absent,
        }
    });
    let e = Engine::new(&cfg);
    let mut d = match e.ew_prepare(&src, medium()) {
        Ok(d) => d,
        Err(x) => { out.err = format!("{:?}", x); return out; }
    };
    let mut disp = d.display(&e);
    let els = d.elements();
    let n = els.iter().map(|&x| x + 1).max().unwrap_or(0);
    let mut feats = port::Cells::new();
    for _ in 0..n { port::cells_push(&mut feats, 0); }
    for &el in &els {
        let b = bits(&mut d, el);
        port::cells_set(&mut feats, el, b);
    }
    let (mut tree, mut ids, mut sums, mut units, mut skel) =
        (port::Cells::new(), port::Cells::new(), port::Cells::new(), port::Cells::new(), port::Cells::new());
    let de = d.document_element();
    eagerwin::ew_tree_ids(&mut d.nodes, &mut d.slot_of, &mut disp, &mut feats, de, &mut tree, &mut ids);
    eagerwin::ew_sums(&mut tree, &mut sums);
    let spine = eagerwin::ew_spine(&mut tree, &mut sums);
    eagerwin::ew_units(&mut tree, &mut sums, spine, &mut units, &mut skel);
    let ww = eagerwin::ew_window_weight();
    eagerwin::ew_reasons(&mut tree, &mut sums, spine, &mut units, &mut skel, 0, ww, 2, &mut port::Cells::new());
    out.units = port::cells_len(&units) / eagerwin::ew_unit_stride();
    if out.units != want_units {
        out.err = format!("{} units, the Go arm's census {}", out.units, want_units);
        return out;
    }
    let mut idx = d.ew_groups(&mut ids, &mut units);
    let whole = match e.render(&src, medium()) {
        Ok(b) => b,
        Err(x) => { out.err = format!("render: {:?}", x); return out; }
    };
    let (mut w, _) = match d.ew_window(&e, &mut idx, 0, out.units) {
        Ok(x) => x,
        Err(x) => { out.skipped = format!("{:?}", x); return out; }
    };
    let pdf = e.ew_render(&mut w, medium());
    d.ew_restore(w);
    match pdf {
        Ok(b) => out.bytes_ok = b == whole,
        Err(x) => { out.err = format!("one window: {:?}", x); return out; }
    }
    for (a, b) in windows_of(name, &units) {
        let (mut w, mut kept) = match d.ew_window(&e, &mut idx, a, b) {
            Ok(x) => x,
            Err(x) => { out.err = format!("window [{}, {}): {:?}", a, b, x); return out; }
        };
        out.windows += 1;
        out.kept_max = out.kept_max.max(port::cells_len(&kept));
        let diff = d.ew_diff(&e, &mut w, &mut kept);
        let t = d.ew_diff_tree(&mut w, &mut kept, &mut tree, &mut ids, &mut units, spine, a, b);
        d.ew_restore(w);
        match diff {
            Ok(v) => for (k, x) in v { add(&mut out.diffs, k, x); },
            Err(x) => { out.err = format!("diff [{}, {}): {:?}", a, b, x); return out; }
        }
        add(&mut out.diffs, "tree", t);
    }
    out.nodes = port::cells_len(&d.nodes) / dom::node_stride();
    out
}

fn main() {
    let list = std::env::args().nth(1).expect("usage: prog <admitted.tsv>");
    let text = std::fs::read_to_string(&list).expect("the admitted list");
    let mut bad = 0;
    let mut tally: Vec<(&'static str, i32, i32, i32, i32)> =
        ["tracked", "small", "ledger", "book"].iter().map(|g| (*g, 0, 0, 0, 0)).collect();
    for line in text.lines() {
        let f: Vec<&str> = line.split('\t').collect();
        if f.len() != 4 { continue; }
        let want: i32 = f[3].parse().unwrap_or(-1);
        let name = f[0];
        let o = match std::panic::catch_unwind(|| one(name, f[1], f[2], want)) {
            Ok(o) => o,
            Err(_) => Out { units: 0, windows: 0, kept_max: 0, nodes: 0, bytes_ok: false, diffs: Vec::new(),
                            skipped: String::new(), err: "panic".to_string() },
        };
        let mut dk: Vec<String> = o.diffs.iter().map(|(k, v)| format!("{}={}", k, v)).collect();
        dk.sort();
        println!("slice-rust\t{}\tnodes={}\tunits={}\twindows={}\tkeptmax={}\tbytes={}\tdiffs={}\tskipped={}\t{}",
                 name, o.nodes, o.units, o.windows, o.kept_max, o.bytes_ok, dk.join(","), o.skipped, o.err);
        let t = tally.iter_mut().find(|t| t.0 == group(name)).unwrap();
        t.1 += 1;
        if !o.skipped.is_empty() { continue; }
        if !o.err.is_empty() {
            println!("FAIL rust {}: {}", name, o.err);
            bad += 1;
            continue;
        }
        if o.bytes_ok { t.2 += 1; } else {
            println!("FAIL rust {}: one window over every unit is not Render's PDF", name);
            bad += 1;
        }
        t.3 += o.windows;
        if o.diffs.iter().all(|(_, v)| *v == 0) { t.4 += o.windows; } else {
            println!("FAIL rust {}: per-node rows differ: {}", name, dk.join(","));
            bad += 1;
        }
    }
    println!();
    println!("summary (Rust): inputs, one-window PDFs equal to Render's, windows, windows whose every per-node row is the resident one");
    for t in &tally {
        println!("  {:<8} inputs {}, one window = Render {}, windows {}, rows equal in {}", t.0, t.1, t.2, t.3, t.4);
    }
    if bad > 0 { std::process::exit(1); }
}
