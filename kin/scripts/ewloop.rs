// The EW5 oracle's Rust arm (BG2b-4b, D1897): `bb eagerwin --loop` runs
// kin/scripts/ewslice.go's loopMain first, which writes every input, whether
// the census admitted it and the windows the Go loop wrote at one and two
// pages; this checks the same on the Rust host. For an admitted input the
// window loop (`Engine::ew_loop_render`, the byte route and the size
// threshold set aside) with windows of one and of two pages writes the
// windows Go's did and, where it took the document, `Engine::render`'s PDF
// byte for byte; for every input `render` at `eager-window-pages` 0 (every
// admitted document windowed in production windows, every refused one
// projected from the document the route prepared) is `render` with the
// threshold out of reach. D1970: and each loop's and the production render's
// last decline (`ew_take_decline`, D1962) is the one Go's reported, and the
// whole render is Go's byte for byte (the list's last column, its PDF).
mod nome;
mod port;
mod resources;
mod nome_api;

use nome_api::{Config, Engine, Medium};

const BASE: &str = "https://example.org/d/";

fn medium() -> Medium {
    Medium { inline: 40800, first_room: 52800, next_room: 52800, mode: 0, dir: 0 }
}

fn group(name: &str) -> &'static str {
    if name.starts_with("ledger/") { return "ledger"; }
    if name.starts_with("book/") || name.starts_with("realistic/") { return "book"; }
    if name.starts_with("small/") { return "small"; }
    if name.starts_with("block/") { return "block"; }
    "tracked"
}

fn engine(root: &str, pages: Option<&str>) -> Engine {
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
    if let Some(p) = pages { cfg.setting("eager-window-pages", p).expect("eager-window-pages"); }
    Engine::new(&cfg)
}

#[derive(Default)]
struct Out {
    windows: [i32; 2],
    equal: [bool; 2],
    routed_equal: bool,
    err: String,
    // The last decline each loop and the routed render reported, "reason:detail".
    declines: [String; 3],
    whole: Vec<u8>,
}

fn take() -> String {
    let (r, d) = nome_api::ew_take_decline();
    format!("{}:{}", r, d)
}

fn one(path: &str, root: &str, admitted: bool) -> Out {
    let mut out = Out::default();
    out.declines = ["0:0".to_string(), "0:0".to_string(), "0:0".to_string()];
    let src = match std::fs::read_to_string(path) {
        Ok(s) => s,
        Err(e) => { out.err = e.to_string(); return out; }
    };
    let whole = match engine(root, Some("1000000")).render(&src, medium()) {
        Ok(b) => b,
        Err(x) => { out.err = format!("render: {:?}", x); return out; }
    };
    if admitted {
        let e = engine(root, None);
        for (i, pages) in [1, 2].iter().enumerate() {
            take();
            let got = e.ew_loop_render(&src, medium(), *pages);
            out.declines[i] = take();
            match got {
                Ok(Some((pdf, n))) => { out.windows[i] = n; out.equal[i] = pdf == whole; }
                Ok(None) => { out.windows[i] = 0; out.equal[i] = true; }
                Err(x) => { out.err = format!("loop {}: {:?}", pages, x); return out; }
            }
        }
    }
    take();
    let routed = engine(root, Some("0")).render(&src, medium());
    out.declines[2] = take();
    out.whole = whole.clone();
    match routed {
        Ok(b) => out.routed_equal = b == whole,
        Err(x) => { out.err = format!("routed: {:?}", x); return out; }
    }
    out
}

fn main() {
    let list = std::env::args().nth(1).expect("usage: prog <loop list>");
    let text = std::fs::read_to_string(&list).expect("the loop list");
    let mut bad = 0;
    // group, inputs, admitted, windowed (1, 2), equal (1, 2), routed equal
    let mut tally: Vec<(&'static str, i32, i32, [i32; 2], [i32; 2], i32)> =
        ["tracked", "small", "ledger", "book", "block"].iter().map(|g| (*g, 0, 0, [0, 0], [0, 0], 0)).collect();
    for line in text.lines() {
        let f: Vec<&str> = line.split('\t').collect();
        // ewslice.go's list has 10 fields; ewfuzz.py's (D1948) the first 6,
        // without Go's declines and whole render, which it judges itself.
        if f.len() != 10 && f.len() != 6 { continue; }
        let name = f[0];
        let admitted = f[3] == "1";
        let go_windows = [f[4].parse::<i32>().unwrap_or(-1), f[5].parse::<i32>().unwrap_or(-1)];
        let o = match std::panic::catch_unwind(|| one(f[1], f[2], admitted)) {
            Ok(o) => o,
            Err(_) => Out { err: "panic".to_string(), ..Default::default() },
        };
        println!("loop-rust\t{}\tadmitted={}\twindows1={}\twindows2={}\tequal={},{}\trouted={}\t{}",
                 name, admitted, o.windows[0], o.windows[1], o.equal[0], o.equal[1], o.routed_equal, o.err);
        let t = tally.iter_mut().find(|t| t.0 == group(name)).unwrap();
        t.1 += 1;
        if !o.err.is_empty() {
            println!("FAIL rust {}: {}", name, o.err);
            bad += 1;
            continue;
        }
        if admitted { t.2 += 1; }
        // D1970: the declines Go reported, and Go's whole render.
        if f.len() == 10 {
            for (i, what) in ["1-page loop", "2-page loop", "routed render"].iter().enumerate() {
                if o.declines[i] != f[6 + i] {
                    println!("FAIL rust {}: the {} declined {}, Go's {}", name, what, o.declines[i], f[6 + i]);
                    bad += 1;
                }
            }
            match std::fs::read(f[9]) {
                Ok(b) if b == o.whole => {}
                _ => { println!("FAIL rust {}: the whole render is not Go's", name); bad += 1; }
            }
        }
        for i in 0..2 {
            if o.windows[i] != go_windows[i] {
                println!("FAIL rust {}: the {}-page loop wrote {} windows, Go's {}", name, i + 1, o.windows[i], go_windows[i]);
                bad += 1;
            }
            if o.windows[i] > 0 {
                t.3[i] += 1;
                if o.equal[i] { t.4[i] += 1; } else {
                    println!("FAIL rust {}: the {}-page windows' PDF is not render's", name, i + 1);
                    bad += 1;
                }
            }
        }
        if o.routed_equal { t.5 += 1; } else {
            println!("FAIL rust {}: render at eager-window-pages 0 is not the whole render", name);
            bad += 1;
        }
    }
    println!();
    println!("summary (Rust): inputs, admitted, windowed (1-page / 2-page windows), PDFs equal; production route (threshold 0) equal to whole");
    for t in &tally {
        println!("  {:<8} inputs {}, admitted {}, windowed {} / {}, equal {} / {}, routed equal {}",
                 t.0, t.1, t.2, t.3[0], t.3[1], t.4[0], t.4[1], t.5);
    }
    if bad > 0 { std::process::exit(1); }
}
