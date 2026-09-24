// The Rust arm of the driver. See `kin/scripts/driver` and `driver.go`.
//
// THE SAME SUBCOMMANDS AND THE SAME BYTES. Every line below has a counterpart
// in the Go arm, and the gate is `cmp`: the two are handed the same arguments
// and their stdout must not differ by a byte. Nothing here formats a number,
// a percentage or a string -- the whole output is SPEC §9.1's integer stream,
// which is the reason two languages can be compared at all.
#![allow(dead_code, unused_mut, unused_variables, unused_parens)]
mod nome;
mod nome_api;
mod port;
mod resources;

use resources::Outcome;

struct Opts {
    stage: String,
    base: String,
    root: String,
    ua: bool,
    vw: i32,
    vh: i32,
    on: String,
    props: Vec<String>,
    sheets: Vec<(String, String)>,
    calls: bool,
    input: String,
}

fn die(msg: &str) -> ! {
    eprintln!("driver: {}", msg);
    std::process::exit(2);
}

fn parse_args() -> Opts {
    let mut o = Opts {
        stage: "bundle".to_string(),
        base: String::new(),
        root: String::new(),
        ua: true,
        vw: 800 * 64,
        vh: 600 * 64,
        on: String::new(),
        props: Vec::new(),
        sheets: Vec::new(),
        calls: false,
        input: String::new(),
    };
    for a in std::env::args().skip(1) {
        if let Some(v) = a.strip_prefix("--stage=") {
            o.stage = v.to_string();
        } else if let Some(v) = a.strip_prefix("--base=") {
            o.base = v.to_string();
        } else if let Some(v) = a.strip_prefix("--root=") {
            o.root = v.to_string();
        } else if a == "--no-ua" {
            o.ua = false;
        } else if a == "--calls" {
            o.calls = true;
        } else if let Some(v) = a.strip_prefix("--vw=") {
            o.vw = atoi(v);
        } else if let Some(v) = a.strip_prefix("--vh=") {
            o.vh = atoi(v);
        } else if let Some(v) = a.strip_prefix("--on=") {
            o.on = v.to_string();
        } else if let Some(v) = a.strip_prefix("--prop=") {
            o.props.push(v.to_string());
        } else if let Some(v) = a.strip_prefix("--sheet=") {
            match v.find('=') {
                Some(i) => o.sheets.push((v[..i].to_string(), v[i + 1..].to_string())),
                None => die("--sheet wants <origin>=<path>"),
            }
        } else if a.starts_with("--") {
            die(&format!("unknown flag {}", a));
        } else {
            o.input = a;
        }
    }
    if o.input.is_empty() {
        die("no input document");
    }
    o
}

fn atoi(s: &str) -> i32 {
    match s.parse::<i32>() {
        Ok(n) => n,
        Err(_) => die(&format!("not a number: {}", s)),
    }
}

fn origin_of(name: &str) -> i32 {
    match name {
        "ua" => nome::cascade::or_ua(),
        "user" => nome::cascade::or_user(),
        "author" => nome::cascade::or_author(),
        _ => die(&format!("unknown origin {}", name)),
    }
}

fn scheme_of(u: &str) -> String {
    match u.find(':') {
        Some(i) => u[..i].to_string(),
        None => String::new(),
    }
}

/// The bundle's text back into the arena `nome.bundle` reads. The bundle's own
/// header says this is the host's: splitting on whitespace is trivial in every
/// target and knowing what the integers MEAN is not.
fn cells_of(text: &str) -> port::Cells {
    let mut c = port::Cells::new();
    for f in text.split_whitespace() {
        match f.parse::<i32>() {
            Ok(n) => {
                port::cells_push(&mut c, n);
            }
            Err(_) => die(&format!("the bundle held something that is not an integer: {}", f)),
        }
    }
    c
}

fn load_section(bn: &mut port::Cells, kind: i32, nth: i32) -> port::Cells {
    let mut c = port::Cells::new();
    nome::bundle::bn_load(&mut c, bn, kind, nth);
    c
}

fn copy_section(sb: &mut String, bn: &mut port::Cells, kind: i32, nth: i32) {
    let mut c = load_section(bn, kind, nth);
    nome::bundle::bn_section(sb, kind, &mut c);
}

// ---------------------------------------------------------------- the DOM

fn text_eq(text: &mut port::Cells, at: i32, span: i32, want: &str) -> bool {
    let w = want.as_bytes();
    if span != w.len() as i32 {
        return false;
    }
    for i in 0..span {
        if port::cells_at(text, at + i) != w[i as usize] as i32 {
            return false;
        }
    }
    true
}

fn attr_of(
    nodes: &mut port::Cells,
    attrs: &mut port::Cells,
    text: &mut port::Cells,
    el: i32,
    want: &str,
) -> (i32, i32, bool) {
    let mut a = nome::dom::node_at(nodes, el, nome::dom::nf_attrs());
    while a >= 0 {
        let at = nome::dom::attr_at(attrs, a, nome::dom::af_name());
        let span = nome::dom::attr_at(attrs, a, nome::dom::af_name_span());
        if text_eq(text, at, span, want) {
            return (
                nome::dom::attr_at(attrs, a, nome::dom::af_value()),
                nome::dom::attr_at(attrs, a, nome::dom::af_value_span()),
                true,
            );
        }
        a = nome::dom::attr_at(attrs, a, nome::dom::af_next());
    }
    (0, 0, false)
}

/// The node arena walked directly rather than the tree, because the arena IS
/// document order and a walk over `first`/`next` would have to know about
/// shadow roots to see into them.
fn by_id(
    nodes: &mut port::Cells,
    attrs: &mut port::Cells,
    text: &mut port::Cells,
    want: &str,
) -> i32 {
    let n = port::cells_len(nodes) / nome::dom::node_stride();
    for el in 0..n {
        if nome::dom::node_at(nodes, el, nome::dom::nf_kind()) != nome::dom::nk_element() {
            continue;
        }
        let (at, span, ok) = attr_of(nodes, attrs, text, el, "id");
        if ok && text_eq(text, at, span, want) {
            return el;
        }
    }
    -1
}

// ------------------------------------------------------------- the winner

/// The winning declaration's value as it was WRITTEN -- a walk over the
/// tokens rather than one byte span, because a shorthand may leave a value
/// whose tokens are COPIES appended to the end of the arena and so are not
/// adjacent in the source. A space is written at exactly that seam.
fn decl_value(
    out: &mut port::Cells,
    decls: &mut port::Cells,
    toks: &mut port::Cells,
    src: &mut port::Cells,
    d: i32,
) {
    let from = nome::sheet::decl_at(decls, d, nome::sheet::df_value());
    let to = nome::sheet::decl_at(decls, d, nome::sheet::df_value_end());
    if from >= to {
        return;
    }
    let mut prev_end: i32 = -1;
    let mut i = from;
    while i < to {
        if port::cells_at(toks, i) >= 25 {
            i += 3;
            continue;
        }
        let at = port::cells_at(toks, i + 1);
        let span = port::cells_at(toks, i + 2);
        if prev_end >= 0 && at != prev_end {
            port::cells_push(out, b' ' as i32);
        }
        for j in at..at + span {
            let v = port::cells_at(src, j);
            port::cells_push(out, v);
        }
        prev_end = at + span;
        i += 3;
    }
    trim(out);
}

fn is_space(v: i32) -> bool {
    v == 32 || v == 9 || v == 10 || v == 13 || v == 12
}

fn trim(c: &mut port::Cells) {
    let mut n = port::cells_len(c);
    while n > 0 && is_space(port::cells_at(c, n - 1)) {
        n -= 1;
    }
    port::cells_drop(c, n);
    let mut lead = 0;
    while lead < n && is_space(port::cells_at(c, lead)) {
        lead += 1;
    }
    if lead == 0 {
        return;
    }
    for i in lead..n {
        let v = port::cells_at(c, i);
        port::cells_set(c, i - lead, v);
    }
    port::cells_drop(c, n - lead);
}

/// The OVERALL winner's (sheet, decl), or (-1, -1). `vf-overall` is 1 for the
/// overall winner, 0 for an origin's own and 2 for a layer's, and only the
/// first is the cascade's answer.
fn winner(style: &mut port::Cells, el: i32, row: i32) -> (i32, i32) {
    let n = nome::computed::sv_count(style);
    for r in 0..n {
        if nome::computed::sv_at(style, r, nome::computed::vf_el()) != el
            || nome::computed::sv_at(style, r, nome::computed::vf_prop()) != row
            || nome::computed::sv_at(style, r, nome::computed::vf_overall()) != 1
        {
            continue;
        }
        return (
            nome::computed::sv_at(style, r, nome::computed::vf_sheet()),
            nome::computed::sv_at(style, r, nome::computed::vf_decl()),
        );
    }
    (-1, -1)
}

/// A bundle's three header integers as they were written, so the rest of the
/// text can follow a replacement header.
fn header_of(text: &str) -> usize {
    let b = text.as_bytes();
    let (mut n, mut seen) = (0usize, 0);
    for (i, c) in b.iter().enumerate() {
        if *c == b' ' {
            seen += 1;
            n = i + 1;
            if seen == 3 {
                break;
            }
        }
    }
    n
}

// ------------------------------------------------------------------ main

fn main() {
    let o = parse_args();
    let src = match std::fs::read_to_string(&o.input) {
        Ok(s) => s,
        Err(e) => die(&format!("{}", e)),
    };

    // `Config::default()` IS HOW AN EMBEDDER GETS NO USER-AGENT SHEET, which
    // the Rust half says in as many words; the Go half spells the same thing
    // as a composite literal.
    let mut cfg = if o.ua {
        nome_api::Config::new()
    } else {
        nome_api::Config::default()
    };
    cfg.viewport_width = o.vw;
    cfg.viewport_height = o.vh;
    cfg.base_url = o.base.clone();
    for (origin, path) in o.sheets.iter() {
        let css = match std::fs::read_to_string(path) {
            Ok(s) => s,
            Err(e) => die(&format!("{}", e)),
        };
        cfg.sheet(&css, origin_of(origin));
    }
    if !o.root.is_empty() {
        if o.base.is_empty() {
            die("--root needs --base");
        }
        let base = o.base.clone();
        let root = o.root.clone();
        cfg.resolver(&scheme_of(&o.base), move |u: &str| {
            let rel = match u.strip_prefix(base.as_str()) {
                Some(r) if !r.is_empty() && !r.contains("..") => r,
                _ => return Outcome::Absent,
            };
            match std::fs::read(std::path::Path::new(&root).join(rel)) {
                Ok(b) => Outcome::Found(b),
                Err(_) => Outcome::Absent,
            }
        });
    }

    let eng = nome_api::Engine::new(&cfg);
    let mut d = eng.expand(&src);
    let mut resolved = 0;
    if !o.root.is_empty() {
        resolved = d.resolve(&eng);
    }
    let text = d.marshal();

    if o.stage == "bundle" && !o.calls {
        print!("{}", text);
        return;
    }
    let mut bn = cells_of(&text);
    let mut sb = String::new();

    match o.stage.as_str() {
        "bundle" => {
            let n = nome::bundle::bn_sections(&mut bn);
            nome::bundle::bn_begin(&mut sb, n + 1);
            let mut calls = port::Cells::new();
            port::cells_push(&mut calls, resolved);
            nome::bundle::bn_section(&mut sb, nome::bundle::sc_metrics(), &mut calls);
            sb.push_str(&text[header_of(&text)..]);
        }
        "parse" => {
            nome::bundle::bn_begin(&mut sb, 3);
            copy_section(&mut sb, &mut bn, nome::bundle::sc_nodes(), 0);
            copy_section(&mut sb, &mut bn, nome::bundle::sc_attrs(), 0);
            copy_section(&mut sb, &mut bn, nome::bundle::sc_text(), 0);
        }
        "cascade" => {
            let ns = nome::bundle::bn_count(&mut bn, nome::bundle::sc_source());
            nome::bundle::bn_begin(&mut sb, 1 + 5 * ns);
            copy_section(&mut sb, &mut bn, nome::bundle::sc_style(), 0);
            for i in 0..ns {
                copy_section(&mut sb, &mut bn, nome::bundle::sc_source(), i);
                copy_section(&mut sb, &mut bn, nome::bundle::sc_toks(), i);
                copy_section(&mut sb, &mut bn, nome::bundle::sc_rules(), i);
                copy_section(&mut sb, &mut bn, nome::bundle::sc_decls(), i);
                copy_section(&mut sb, &mut bn, nome::bundle::sc_sels(), i);
            }
        }
        // A CUSTOM PROPERTY ALWAYS ANSWERS EMPTY here, for the reason the Go
        // arm states beside the same block: its key is the DOCUMENT's, from
        // `custom/cp-register`, and `propname/property-row` does not know it.
        "winner" => {
            if o.on.is_empty() {
                die("--stage=winner wants --on=<id>");
            }
            let mut nodes = load_section(&mut bn, nome::bundle::sc_nodes(), 0);
            let mut attrs = load_section(&mut bn, nome::bundle::sc_attrs(), 0);
            let mut txt = load_section(&mut bn, nome::bundle::sc_text(), 0);
            let mut style = load_section(&mut bn, nome::bundle::sc_style(), 0);
            let el = by_id(&mut nodes, &mut attrs, &mut txt, &o.on);
            nome::bundle::bn_begin(&mut sb, o.props.len() as i32);
            for p in o.props.iter() {
                let mut out = port::Cells::new();
                let pb = p.as_bytes();
                let row = nome::propname::property_row(pb, 0, pb.len() as i32);
                if el >= 0 {
                    let (which, decl) = winner(&mut style, el, row);
                    if which >= 0 {
                        let mut decls = load_section(&mut bn, nome::bundle::sc_decls(), which);
                        let mut toks = load_section(&mut bn, nome::bundle::sc_toks(), which);
                        let mut source = load_section(&mut bn, nome::bundle::sc_source(), which);
                        decl_value(&mut out, &mut decls, &mut toks, &mut source, decl);
                    }
                }
                nome::bundle::bn_section(&mut sb, nome::bundle::sc_style(), &mut out);
            }
        }
        _ => die(&format!("unknown stage {}", o.stage)),
    }
    print!("{}", sb);
}
