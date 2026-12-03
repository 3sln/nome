// The Rust arm of `bb repeat`. See `kin/scripts/repeat` and `repeat.go` -- the Go
// arm's header carries the argument for all three passes.

use std::collections::HashMap;

struct Kase {
    name: String,
    html: String,
    extra: Vec<(i32, String)>,
    res: HashMap<String, Vec<u8>>,
}

const CORPUS_BASE: &str = "https://example.org/d/";

fn unhex(h: &str) -> Vec<u8> {
    let b: Vec<u8> = h.bytes().collect();
    let mut out = Vec::new();
    let mut i = 0;
    while i + 1 < b.len() {
        let hi = (b[i] as char).to_digit(16).unwrap_or(0) as u8;
        let lo = (b[i + 1] as char).to_digit(16).unwrap_or(0) as u8;
        out.push(hi * 16 + lo);
        i += 2;
    }
    out
}

fn read(path: &str) -> (Vec<String>, Vec<Kase>) {
    let text = std::fs::read_to_string(path).expect("corpus");
    let dir = std::path::Path::new(path).parent().unwrap().to_path_buf();
    let mut props = Vec::new();
    let mut out = Vec::new();
    let mut extra: Vec<(i32, String)> = Vec::new();
    let mut res: HashMap<String, Vec<u8>> = HashMap::new();
    let mut name = String::new();
    for raw in text.lines() {
        let t = raw.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        if let Some(rest) = t.strip_prefix("props ") {
            props = rest.split_whitespace().map(|s| s.to_string()).collect();
            continue;
        }
        if let Some(rest) = t.strip_prefix("case ") {
            name = rest.trim().to_string();
            continue;
        }
        if let Some(rest) = t.strip_prefix("config ") {
            if let Some((o, css)) = rest.trim().split_once(' ') {
                extra.push((o.parse().unwrap_or(0), css.to_string()));
            }
            continue;
        }
        if let Some(rest) = t.strip_prefix("resource-bytes ") {
            if let Some((u, hex)) = rest.trim().split_once(' ') {
                res.insert(u.to_string(), unhex(hex));
            }
            continue;
        }
        if let Some(rest) = t.strip_prefix("resource-file ") {
            if let Some((u, f)) = rest.trim().split_once(' ') {
                res.insert(u.to_string(), std::fs::read(dir.join(f)).expect("file"));
            }
            continue;
        }
        if let Some(rest) = t.strip_prefix("resource ") {
            if let Some((u, body)) = rest.trim().split_once(' ') {
                res.insert(u.to_string(), body.as_bytes().to_vec());
            }
            continue;
        }
        // AND A CALLBACK LINE IS SKIPPED WITH ITS CASE -- see the Go arm: an
        // expander is the HARNESS's state and this gate asks about the ENGINE's.
        if t.starts_with("expander ") || t.starts_with("provider ") {
            continue;
        }
        out.push(Kase {
            name: name.clone(),
            html: t.to_string(),
            extra: std::mem::take(&mut extra),
            res: std::mem::take(&mut res),
        });
    }
    (props, out)
}

fn hash(s: &str) -> i32 {
    let mut h: i32 = 17;
    for c in s.as_bytes() {
        h = h.wrapping_mul(31).wrapping_add(*c as i32);
    }
    h
}

// A CELL NOTHING READS, IN THE ARM AND NOT IN THE HOST.
//
// `bb repeat` exists to catch state that outlives a document, and a gate for a bug
// class needs a way to be GIVEN one -- there is none in the code to find, which is
// the point. So the demonstration lives HERE, in the harness, where a mutation can
// make `answer` remember something between cases and the gate can be seen to fail.
//
// IN THE ARM BECAUSE THAT IS WHERE TEST SEAMS BELONG. The first version put it in
// `host/rust/src/nome.rs`, which is a line of production code whose only purpose is
// to be mutated -- and D807 removed exactly that kind of prop from the C++ header for
// exactly that reason. A harness may carry scaffolding; a host may not. D810.
thread_local! {
    static LEAK: std::cell::Cell<i64> = std::cell::Cell::new(0);
}

fn answer(props: &[String], k: &Kase) -> String {
    let mut cfg = nome_api::Config::new();
    cfg.base_url = CORPUS_BASE.to_string();
    for (o, css) in k.extra.iter() {
        cfg.sheet(css, *o);
    }
    let mut schemes: Vec<String> = Vec::new();
    for u in k.res.keys() {
        if let Some(i) = u.find(':') {
            let s = u[..i].to_string();
            if !schemes.contains(&s) {
                schemes.push(s);
            }
        }
    }
    schemes.sort();
    for sch in schemes {
        let table = k.res.clone();
        cfg.resolver(&sch, move |u: &str| match table.get(u) {
            Some(b) => resources::Outcome::Found(b.clone()),
            None => resources::Outcome::Absent,
        });
    }
    let eng = nome_api::Engine::new(&cfg);
    let mut out = String::new();
    let d = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        ok(eng.expand(&k.html))
    }));
    let mut doc = match d {
        Err(_) => return "  expand refused\n".to_string(),
        Ok(doc) => doc,
    };
    out.push_str(&format!("  resolved {}\n", ok(doc.resolve(&eng))));
    out.push_str(&format!("  quirks {}\n", doc.quirks()));
    out.push_str(&format!("  doc-element {}\n", doc.document_element()));
    out.push_str(&format!("  registry-comment {:?}\n", doc.registry_comment()));
    out.push_str(&format!("  resource-bytes {}\n", doc.resource_bytes()));
    // AND THE BUNDLE, WHICH IS BYTES -- see the Go arm: a cascade answers values and
    // a bundle answers an ORDER as well.
    let bundle = doc.marshal();
    out.push_str(&format!("  bundle {}\n", bundle.len()));
    out.push_str(&format!("  bundle-hash {}\n", hash(&bundle)));
    for (i, el) in doc.elements().into_iter().enumerate() {
        out.push_str(&format!("  {} {}\n", i, doc.tag_name(el)));
        out.push_str(&format!("    text = {:?}\n", doc.child_text(el)));
        out.push_str(&format!("    shadow = {:?}\n", doc.shadow_text(el)));
        for p in props {
            out.push_str(&format!("    {} = {:?}\n", p, doc.value(el, p)));
        }
    }
    out
}

fn main() {
    // THE PANIC HOOK IS SILENCED, because a refused document is an ANSWER here and
    // not a failure: what the gate compares is that it is refused every time.
    std::panic::set_hook(Box::new(|_| {}));
    let path = std::env::args().nth(1).expect("corpus path");
    let (props, cases) = read(&path);
    // AND A DUMP MODE, which `bb fuzz` uses -- see the Go arm's note.
    if std::env::args().nth(2).as_deref() == Some("dump") {
        for k in cases.iter() {
            print!("case {}\n{}", k.name, answer(&props, k));
        }
        println!("ran {}", cases.len());
        return;
    }
    let mut forward: HashMap<String, String> = HashMap::new();
    for k in cases.iter() {
        forward.insert(k.name.clone(), answer(&props, k));
    }
    // AND A ONCE MODE for the gate's second process -- see the Go arm's note.
    let once = std::env::args().nth(2).as_deref() == Some("once");
    let mut bad = 0;
    // PASS 2: the same order, the same process.
    for k in cases.iter().take(if once { 0 } else { cases.len() }) {
        if answer(&props, k) != forward[&k.name] {
            println!("  FAIL {} differs on a second pass", k.name);
            bad += 1;
            if bad > 3 {
                break;
            }
        }
    }
    // PASS 3: reversed.
    for k in cases.iter().rev().take(if once { 0 } else { cases.len() }) {
        if answer(&props, k) != forward[&k.name] {
            println!("  FAIL {} differs when the corpus runs backwards", k.name);
            bad += 1;
            if bad > 6 {
                break;
            }
        }
    }
    if bad > 0 {
        std::process::exit(1);
    }
    // AND A HASH OF THE WHOLE FORWARD DUMP, which the gate compares across TWO
    // PROCESSES -- see the Go arm's note. A map's iteration order is seeded once per
    // PROCESS here, so a bundle written in map order is stable within a run and
    // differs between runs, and three passes in one process would call that
    // deterministic.
    let mut names: Vec<&String> = forward.keys().collect();
    names.sort();
    let mut all = String::new();
    for n in names {
        all.push_str(n);
        all.push_str(&forward[n]);
    }
    println!("dump {}", hash(&all));
    println!("ran {}", cases.len());
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
