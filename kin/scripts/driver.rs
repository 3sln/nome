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
    /// A PSEUDO-ELEMENT's name, which makes `--stage=winner` answer what the
    /// cascade decided for it rather than for the element. D773, and the Go
    /// arm's comment is the argument.
    pseudo: String,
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
    kind: String,
    /// VT1 `--stage=scene`: `--timeline=<path>` (else the document's own),
    /// `--at=<t>,<t>,...` the batch's times, `--frame-setting=<name>=<value>`
    /// the batch's settings.
    timeline: String,
    at: String,
    frame: Vec<(String, String)>,
    /// VT5: `--sequence=<range>@<fps>` (see driver.go's sequenceStage).
    sequence: String,
    /// VT7: `--audio=<range>@<fps>` (see driver.go's audioStage).
    audio: String,
    /// VT6: `--decoder=test` installs the test-pattern MediaDecoder
    /// (TestDecoder), the same in every driver and the JavaScript SDK's.
    decoder: String,
}

fn die(msg: &str) -> ! {
    eprintln!("driver: {}", msg);
    std::process::exit(2);
}

fn parse_args() -> Opts {
    let mut o = Opts {
        stage: "bundle".to_string(),
        sequence: String::new(),
        audio: String::new(),
        decoder: String::new(),
        pseudo: String::new(),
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
        kind: String::new(),
        timeline: String::new(),
        at: String::new(),
        frame: Vec::new(),
    };
    for a in std::env::args().skip(1) {
        if let Some(v) = a.strip_prefix("--pseudo=") {
            o.pseudo = v.to_string();
            continue;
        }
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
        } else if let Some(v) = a.strip_prefix("--kind=") {
            o.kind = v.to_string();
        } else if let Some(v) = a.strip_prefix("--timeline=") {
            o.timeline = v.to_string();
        } else if let Some(v) = a.strip_prefix("--at=") {
            o.at = v.to_string();
        } else if let Some(v) = a.strip_prefix("--decoder=") {
            o.decoder = v.to_string();
        } else if let Some(v) = a.strip_prefix("--audio=") {
            o.audio = v.to_string();
        } else if let Some(v) = a.strip_prefix("--sequence=") {
            o.sequence = v.to_string();
        } else if let Some(v) = a.strip_prefix("--frame-setting=") {
            match v.find('=') {
                Some(i) => o.frame.push((v[..i].to_string(), v[i + 1..].to_string())),
                None => die("--frame-setting wants <name>=<value>"),
            }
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
    // `--stage=rows` READS ITS CORPUS FROM STDIN and has no document, which
    // is the one stage that is not about a `Document` at all.
    // `--stage=consume` reads a serialized `Document` from stdin, which is
    // the one stage that has a document and no HTML — SPEC §9.1's own shape.
    if o.input.is_empty() && o.stage != "rows" && o.stage != "consume" {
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

// THE EXECUTOR UNDER STRESS (PP0, D1472): `--stage=stress` renders the
// document twelve times AT ONCE, each on an engine of its own with one of four
// executors (serial, the stock pool at 2, 3 and 8 workers) and one of two n-up
// settings, twice each, and every PDF must be its settings' serial bytes. The
// two references must differ, or a crossed setting would not show.
fn stress(src: &str, o: &Opts) {
    let medium = nome_api::Medium {
        inline: 40800, first_room: 52800, next_room: 52800,
        mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
    };
    let build = |threads: usize, up: &str| {
        let mut cfg = nome_api::Config::new();
        cfg.viewport_width = o.vw;
        cfg.viewport_height = o.vh;
        cfg.base_url = o.base.clone();
        ok(cfg.setting("imposition", "cut"));
        ok(cfg.setting("n-up", up));
        if !o.root.is_empty() {
            let (base, root) = (o.base.clone(), o.root.clone());
            cfg.resolver(&scheme_of(&o.base), move |u: &str| {
                match u.strip_prefix(base.as_str()) {
                    Some(r) if !r.is_empty() && !r.contains("..") => match std::fs::read(std::path::Path::new(&root).join(r)) {
                        Ok(b) => Outcome::Found(b),
                        Err(_) => Outcome::Absent,
                    },
                    _ => Outcome::Absent,
                }
            });
        }
        cfg.threads(threads);
        nome_api::Engine::new(&cfg)
    };
    let one = ok(build(0, "1").render(src, medium));
    let two = ok(build(0, "2").render(src, medium));
    if one == two { die("stress: n-up 1 and 2 print the same bytes, so a crossed setting would not show"); }
    const RENDERS: usize = 12;
    let fails: Vec<String> = std::thread::scope(|scope| {
        let handles: Vec<_> = (0..RENDERS).map(|j| {
            let (build, one, two) = (&build, &one, &two);
            scope.spawn(move || {
                let (threads, up) = ([0, 2, 3, 8][j % 4], ["1", "2"][j / 4 % 2]);
                let want = if up == "1" { one } else { two };
                let e = build(threads, up);
                for _ in 0..2 {
                    if &ok(e.render(src, medium)) != want {
                        return format!("render {} (threads {}, n-up {}) changed bytes", j, threads, up);
                    }
                }
                String::new()
            })
        }).collect();
        handles.into_iter().map(|h| h.join().unwrap_or_else(|_| "a render panicked".to_string())).collect()
    });
    for f in fails { if !f.is_empty() { die(&format!("stress: {}", f)); } }
    println!("stress ok: {} renders at once, serial and 2/3/8 workers, n-up 1 and 2, each its settings' serial bytes", RENDERS);
}

/// FNV-1a over `b`: the frame fingerprint `bb vt` compares, the same four
/// lines in every driver.
fn fnv64(b: &[u8]) -> String {
    let mut h: u64 = 14695981039346656037;
    for &c in b {
        h ^= c as u64;
        h = h.wrapping_mul(1099511628211);
    }
    format!("{:016x}", h)
}

/// VT1's `--stage=scene` (`bb vt`): the scene's diagnostics, its canonical
/// timeline's fingerprint, and each `--at` time's frame as
/// `frame <time> <length> <fnv64>` -- rendered as ONE batch and then one by
/// one, and the driver dies if any frame differs between the two.
fn scene_stage(eng: &nome_api::Engine, src: &str, o: &Opts) {
    let tl: Option<String> = if o.timeline.is_empty() { None } else {
        match std::fs::read(&o.timeline) {
            Ok(b) => Some(String::from_utf8_lossy(&b).into_owned()),
            Err(e) => die(&e.to_string()),
        }
    };
    let sc = eng.scene(src, tl.as_deref()).unwrap_or_else(|e| die(&e.to_string()));
    let said = std::cell::Cell::new(0usize);
    let diags = || {
        let ds = sc.diagnostics();
        for d in &ds[said.get()..] {
            println!("diag {} {} {} {} {} {} {}", d.severity, d.name, d.cue, d.pointer, d.line, d.col, d.message);
        }
        said.set(ds.len());
    };
    diags();
    match sc.canonical() {
        Ok(c) => println!("canonical {} {}", c.len(), fnv64(c.as_bytes())),
        Err(e) => {
            println!("refused {}", e);
            return;
        }
    }
    let set: std::collections::HashMap<String, String> = o.frame.iter().cloned().collect();
    let mut times = Vec::new();
    for a in o.at.split(',') {
        if a.is_empty() { continue; }
        times.push(nome_api::Time::parse(a).unwrap_or_else(|e| die(&e.to_string())));
    }
    let mut frames: Vec<Vec<u8>> = vec![Vec::new(); times.len()];
    if let Err(e) = sc.render_frames(&times, &set, |i, f| { frames[i] = f.to_vec(); false }) {
        println!("refused {}", e);
        return;
    }
    for (i, t) in times.iter().enumerate() {
        let one = sc.render_frame(t, &set).unwrap_or_else(|e| die(&e.to_string()));
        if one != frames[i] {
            die(&format!("the batch's frame at {} is not render_frame's", t));
        }
        println!("frame {} {} {}", t, one.len(), fnv64(&one));
    }
    if !o.audio.is_empty() { audio_stage(&sc, &o.audio); }
    if !o.sequence.is_empty() { sequence_stage(&sc, &set, o); }
    // AND THE ONES A FRAME ADDS (`vt-frame-overflow`), after the frames.
    diags();
}

/// VT5's part of `--stage=scene` (driver.go's sequenceStage): each picture
/// and each built-in encoder's file, as lines every host must print alike.
fn sequence_stage(sc: &nome_api::Scene, set: &std::collections::HashMap<String, String>, o: &Opts) {
    let (range, fps) = o.sequence.split_once('@').unwrap_or((o.sequence.as_str(), ""));
    let seq = nome_api::Sequence { range: range.to_string(), fps: fps.to_string() };
    let mut lines = Vec::new();
    if let Err(e) = sc.frames(&seq, set, |p| {
        lines.push(format!("picture {} {} {} {}", p.index, p.span, p.time, fnv64(p.pixels)));
        Ok(())
    }) {
        println!("refused {}", e);
        return;
    }
    for l in lines { println!("{l}"); }
    for kind in ["gif", "apng", "png"] {
        let enc = nome_api::BuiltinEncoder::new(kind).unwrap_or_else(|e| die(&e.to_string()));
        let mut buf: Vec<u8> = Vec::new();
        match sc.encode(&seq, set, &enc, &mut buf) {
            Ok(n) => {
                if n != buf.len() as u64 { die(&format!("the {kind} encoder says it wrote {n} bytes, the writer got {}", buf.len())); }
                println!("encode {} {} {}", kind, buf.len(), fnv64(&buf));
            }
            Err(e) => { println!("refused {}", e); return; }
        }
    }
}

/// VT7's part of `--stage=scene` (driver.go's audioStage): the audio plan's
/// JSON a line at a time, each source's bytes, and a check that an encoder
/// that takes audio is opened with the same plan.
fn audio_stage(sc: &nome_api::Scene, spec: &str) {
    let (range, fps) = spec.split_once('@').unwrap_or((spec, ""));
    let seq = nome_api::Sequence { range: range.to_string(), fps: fps.to_string() };
    let plan = match sc.audio(&seq) {
        Ok(p) => p,
        Err(e) => { println!("refused {}", e); return; }
    };
    for l in plan.json.trim_end_matches('\n').split('\n') { println!("audio {l}"); }
    for (i, s) in plan.sources.iter().enumerate() {
        let b = s.blob.as_deref().unwrap_or(&[]);
        println!("audio-source {} {} {}", i, b.len(), fnv64(b));
    }
    let rec = AudioRecorder { got: std::cell::RefCell::new((String::new(), 0)) };
    if let Err(e) = sc.encode(&seq, &std::collections::HashMap::new(), &rec, &mut std::io::sink()) {
        die(&format!("the audio recorder's encode failed: {e}"));
    }
    let got = rec.got.borrow();
    if got.0 != plan.json || got.1 != plan.sources.len() {
        die("the encoder was opened with another audio plan than Scene::audio's");
    }
}

/// An Encoder that takes audio and keeps the plan it is opened with.
struct AudioRecorder { got: std::cell::RefCell<(String, usize)> }
struct NoSession;
impl nome_api::EncoderSession for NoSession {
    fn frame(&mut self, _: &nome_api::Picture<'_>, _: &mut dyn std::io::Write) -> Result<(), String> { Ok(()) }
    fn finish(&mut self, _: &mut dyn std::io::Write) -> Result<u64, String> { Ok(0) }
}
impl nome_api::Encoder for AudioRecorder {
    fn name(&self) -> String { "audio-recorder".into() }
    fn capabilities(&self) -> nome_api::EncoderCapabilities {
        nome_api::EncoderCapabilities { formats: vec!["rgba8".into()], alpha: true, audio: true }
    }
    fn open(&self, info: &nome_api::StreamInfo, _: &mut dyn std::io::Write) -> Result<Box<dyn nome_api::EncoderSession>, String> {
        *self.got.borrow_mut() = (info.audio.json.clone(), info.audio.sources.iter().filter(|s| s.blob.is_some()).count());
        Ok(Box::new(NoSession))
    }
}

// ------------------------------------------------------------------ main

fn main() {
    let o = parse_args();
    if o.stage == "rows" {
        rows(&o.kind);
        return;
    }
    // THE CORPUS §9.1 ACTUALLY NAMES — the Go half's comment is the argument.
    // D596.
    if o.stage == "consume" {
        use std::io::Read;
        let mut text = String::new();
        if std::io::stdin().read_to_string(&mut text).is_err() {
            die("stdin is not text");
        }
        match nome_api::unmarshal(&text) {
            Some(mut d) => {
                print!("{}", d.marshal());
                return;
            }
            None => die("stdin is not a bundle this build can read"),
        }
    }
    // A FILE'S BYTES AS UTF-8, a leading byte order mark kept for kin's
    // `bom-skip` and an invalid byte U+FFFD, as every driver reads it (B22).
    let src = match std::fs::read(&o.input).map(|b| String::from_utf8_lossy(&b).into_owned()) {
        Ok(s) => s,
        Err(e) => die(&format!("{}", e)),
    };

    if o.stage == "stress" {
        stress(&src, &o);
        return;
    }

    if o.stage == "vector" {
        let mut out = port::Cells::new();
        if nome::vectorref::vr_pdf(src.as_bytes(), &mut out) != 1 { die("vector fixture refused"); }
        print!("{}", port::cells_len(&out));
        for i in 0..port::cells_len(&out) { print!(" {}", port::cells_at(&out, i)); }
        return;
    }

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
    // NOME_THREADS=N (PP0, D1472): see the Go driver.
    if let Ok(v) = std::env::var("NOME_THREADS") {
        cfg.threads(v.parse::<usize>().unwrap_or(0));
    }
    // NOME_FIXED_ENTROPY=seed (D1415): see the Go driver.
    if let Ok(v) = std::env::var("NOME_FIXED_ENTROPY") {
        cfg.fixed_entropy(v.parse::<i64>().unwrap_or(0));
    }
    // NOME_JOB_SETTINGS=name=value;... and NOME_OUTPUT_INTENT=path (D1377).
    if let Ok(specs) = std::env::var("NOME_JOB_SETTINGS") {
        for spec in specs.split(';') {
            if let Some(i) = spec.find('=') {
                if i > 0 {
                    ok(cfg.setting(&spec[..i], &spec[i + 1..]));
                }
            }
        }
    }
    if let Ok(path) = std::env::var("NOME_OUTPUT_INTENT") {
        match std::fs::read(&path) {
            Ok(b) => ok(cfg.output_intent(&b)),
            Err(e) => die(&format!("{}", e)),
        }
    }
    // NOME_FONT_PACKS=name=path;name=path registers optional font packs (B9).
    if let Ok(specs) = std::env::var("NOME_FONT_PACKS") {
        for spec in specs.split(';') {
            if let Some(i) = spec.find('=') {
                match std::fs::read(&spec[i + 1..]) {
                    Ok(b) => ok(cfg.font_pack(&spec[..i], b)),
                    Err(e) => die(&format!("{}", e)),
                }
            }
        }
    }
    // NOME_PACKS=path;... registers resource packs (B15).
    if let Ok(paths) = std::env::var("NOME_PACKS") {
        for path in paths.split(';').filter(|p| !p.is_empty()) {
            match std::fs::read(path) {
                Ok(b) => {
                    if let Err(e) = cfg.pack(&b) {
                        die(e.message());
                    }
                }
                Err(e) => die(&format!("{}", e)),
            }
        }
    }
    // NOME_HYPHENATION=tag=format:path;... registers hyphenation dictionaries (B15).
    if let Ok(specs) = std::env::var("NOME_HYPHENATION") {
        for spec in specs.split(';') {
            if let (Some(i), Some(j)) = (spec.find('='), spec.find(':')) {
                if j > i {
                    match std::fs::read(&spec[j + 1..]) {
                        Ok(b) => {
                            if let Err(e) = cfg.hyphenation(&spec[..i], &spec[i + 1..j], &b) {
                                die(e.message());
                            }
                        }
                        Err(e) => die(&format!("{}", e)),
                    }
                }
            }
        }
    }
    // NOME_PACK_* (D1462): pack requests, the Go driver's knobs.
    let pack_log: std::rc::Rc<std::cell::RefCell<Vec<String>>> = Default::default();
    let packs = packs_from_env(pack_log.clone());
    if packs.is_some() { cfg.packs(packs.clone()); }
    // NOME_EXPANDERS and NOME_RENDER_LAZY (BG2b, D1660): the Go driver's.
    let expanders = std::env::var("NOME_EXPANDERS").map(|v| !v.is_empty()).unwrap_or(false);
    if expanders { with_expanders(&mut cfg, &std::env::var("NOME_EXPANDERS").unwrap()); }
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
            if std::env::var("NOME_SVG_HTTP").as_deref()==Ok("1") {
                return match std::process::Command::new("curl").args(["--silent","--fail","--max-time","10","--",u]).output() {
                    Ok(reply) if reply.status.success()=>Outcome::Found(reply.stdout),_=>Outcome::Absent,
                };
            }
            match std::fs::read(std::path::Path::new(&root).join(rel)) {
                Ok(b) => Outcome::Found(b),
                Err(_) => Outcome::Absent,
            }
        });
    }

    if o.decoder == "test" {
        cfg.media_decoder(Some(std::sync::Arc::new(TestDecoder)));
    } else if !o.decoder.is_empty() {
        die("--decoder takes test");
    }
    let eng = nome_api::Engine::new(&cfg);
    if o.stage == "scene" {
        scene_stage(&eng, &src, &o);
        return;
    }
    if o.stage == "render" && std::env::var("NOME_RENDER_LAZY").as_deref() == Ok("1") {
        write_pdf(&ok(eng.render(&src, nome_api::Medium {
            inline: 40800, first_room: 52800, next_room: 52800,
            mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
        })));
        return;
    }
    // NOME_DRIVER_HISTORY=<file> (D1506): that document rendered first on this
    // engine and the input resolved twice; the Go half's comment has the rest.
    let history = std::env::var("NOME_DRIVER_HISTORY").unwrap_or_default();
    if !history.is_empty() {
        let prior = std::fs::read(&history).map(|b| String::from_utf8_lossy(&b).into_owned())
            .unwrap_or_else(|e| die(&format!("{}", e)));
        ok(eng.render(&prior, nome_api::Medium {
            inline: 40800, first_room: 52800, next_room: 52800,
            mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
        }));
    }
    let mut d = if std::env::var("NOME_DRIVER_TREE").map(|v| v == "1").unwrap_or(false) {
        ok(eng.expand_tree(replay_tree(&src)))
    } else {
        ok(eng.expand(&src))
    };
    let mut resolved = 0;
    if o.root.is_empty() && expanders {
        // The staged render resolves as `Engine::render` does (BG2b).
        ok(d.resolve(&eng));
    }
    if !o.root.is_empty() {
        resolved = ok(d.resolve(&eng));
        if !history.is_empty() { ok(d.resolve(&eng)); }
    }
    // THE WHOLE PIPELINE, LAST (D952); the Go half's comment has the rest.
    if o.stage == "render" {
        let medium = nome_api::Medium {
            inline: 40800, first_room: 52800, next_room: 52800,
            mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
        };
        let mut p = ok(eng.project(&mut d, medium));
        let pdf = match &packs {
            Some(ps) => {
                // D1488: a refused render still leaves its pack log.
                let done = eng.render(&src, medium);
                for n in ps.take_notes() { pack_log.borrow_mut().push(format!("note {n}")); }
                // D1483: what the render's requests came to (`bb packs` reads these two).
                pack_log.borrow_mut().push(format!("summary {}", ps.summary()));
                pack_log.borrow_mut().push(format!("json {}", ps.status_json()));
                if let Ok(path) = std::env::var("NOME_PACK_LOG") {
                    let mut text = pack_log.borrow().join("\n");
                    text.push('\n');
                    std::fs::write(path, text).unwrap_or_else(|e| die(&format!("{}", e)));
                }
                ok(done)
            }
            None => ok(eng.emit(&mut p, &mut d)),
        };
        if std::env::var("NOME_SVG_CACHE_TEST").as_deref()==Ok("1") {
            let render=|html:&str|ok(eng.render(html,nome_api::Medium {inline:40800,first_room:52800,next_room:52800,mode:nome::wm::wm_horizontal_tb(),dir:nome::wm::wm_ltr()}));
            assert_eq!(pdf,render(&src),"warm SVG cache changed PDF");
            render(&format!("{}{}",src,r#"<svg width="8" height="8"><rect width="8" height="8" fill="red"/></svg>"#));
            assert_eq!(pdf,render(&src),"reordered SVG documents changed PDF");
        }
        drop(p);
        drop(d);
        write_pdf(&pdf);
        return;
    }
    let text = d.marshal();

    if o.stage == "bundle" && !o.calls {
        print!("{}", text);
        return;
    }
    // THE BUNDLE READ BACK AND WRITTEN OUT AGAIN — the Go half's comment is
    // the argument. SPEC §9.1 wants the corpus to be serialized `Document`s,
    // so the format has to be READABLE and not merely writable.
    if o.stage == "roundtrip" {
        match nome_api::unmarshal(&text) {
            Some(mut back) => {
                print!("{}", back.marshal());
                return;
            }
            None => die("the bundle this arm just wrote is one it cannot read"),
        }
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
        "values" => {
            // EVERY ELEMENT'S TAG AND ONE PROPERTY'S VALUE — the Go half's
            // comment is the argument. D597.
            if o.props.len() != 1 {
                die("--stage=values wants exactly one --prop");
            }
            let els = d.elements();
            nome::bundle::bn_begin(&mut sb, els.len() as i32);
            for el in els {
                let mut out = port::Cells::new();
                let tag = d.tag_name(el);
                push_text(&mut out, &tag);
                let v = d.value(el, &o.props[0]);
                push_text(&mut out, &v);
                nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(),
                                         &mut out);
            }
        }
        "faces" => {
            // THE FONT SET, one section per face. The Go half's comment is
            // the argument: the bytes are COUNTED and not sent, because what
            // is under test is which source won.
            let n = d.face_count();
            nome::bundle::bn_begin(&mut sb, n as i32);
            for i in 0..n {
                let (fam, upem, kind) = d.face_at(i);
                let len = d.face_bytes(i).len() as i32;
                let mut out = port::Cells::new();
                push_text(&mut out, &fam);
                port::cells_push(&mut out, upem);
                push_text(&mut out, &kind);
                port::cells_push(&mut out, len);
                nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(),
                                         &mut out);
            }
        }
        "images" => {
            // EVERY ELEMENT'S IMAGE. The Go half's comment is the argument:
            // two questions in one section, and the FOUND flag tells "no
            // image" from "an image nothing could measure".
            let els = d.elements();
            nome::bundle::bn_begin(&mut sb, els.len() as i32);
            for el in els {
                let mut out = port::Cells::new();
                let (iw, ih, iok) = d.image_of(el);
                port::cells_push(&mut out, iw);
                port::cells_push(&mut out, ih);
                port::cells_push(&mut out, bool_cell(iok));
                for p in &o.props {
                    let (cw, ch, cok) = d.image_in(el, p, 0);
                    port::cells_push(&mut out, cw);
                    port::cells_push(&mut out, ch);
                    port::cells_push(&mut out, bool_cell(cok));
                }
                nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(),
                                         &mut out);
            }
        }
        "boxtree" => {
            // CSS Display 3's BOX TREE, as a pre-order stream — the Go half
            // documents the record and why the codes are this stage's
            // contract and not `display`'s enum. D602.
            // THE DISPLAY ARENA IS THE HOST'S NOW (D777), as the Go arm says
            // at more length: it had been forty lines here, forty in
            // `bb boxtree`'s harness, and one comparison of the two.
            let mut disp = d.display(&eng);
            let els = d.elements();
            let mut max = 0;
            for el in els.iter() {
                if *el > max {
                    max = *el;
                }
            }
            let mut boxes = port::Cells::new();
            let mut kids = port::Cells::new();
            // THE GENERATED CONTENT IS THE HOST'S NOW (D775), as the Go arm
            // says at more length: `generated` resolves every `content`
            // declaration the cascade won into the arena `bt-build` takes.
            let mut pgen = d.generated(&eng);
            for el in &els {
                let at = el * nome::display::dp_size() + nome::display::dp_marker();
                if port::cells_at(&mut disp, at) != 1 {
                    continue;
                }
                // AND §3.2's LAST TWO CONDITIONS ARE STILL THE DRIVER'S: the
                // counter style is a computed value nothing has parsed. THE
                // IMAGE IS NO LONGER ONE OF THEM (D778) -- `generated` says
                // `mk-image` and makes both of the box's children. THE HOST'S
                // ANSWER WINS WHERE IT HAS ONE, and an empty cell is the only
                // thing that means the host did not say.
                let mat = el * nome::boxtree::pg_stride()
                    + nome::boxtree::pg_marker() * nome::boxtree::pg_size();
                if port::cells_at(&mut pgen, mat) != 0 {
                    continue;
                }
                let v = d.value(*el, "list-style-type");
                let t = v.trim();
                let kind = if t == "none" {
                    nome::marker::lt_none()
                } else if t.starts_with('"') || t.starts_with('\'') {
                    nome::marker::lt_string()
                } else {
                    nome::marker::lt_style()
                };
                let fill = nome::marker::mk_fill(1, 0, 0, kind) + 1;
                port::cells_set(&mut pgen, mat, fill);
            }
            let de = d.document_element();
            let root = {
                // DESTRUCTURED INTO DISJOINT FIELD BORROWS, for the reason
                // `cascade` gives: `bt-build` wants three of a `Document`'s
                // arenas at once and kin emits every one as `&mut`, so
                // indexing three times would be three overlapping borrows.
                let nome_api::Document { nodes, slot_of, text, .. } = &mut d;
                nome::boxtree::bt_build(&mut boxes, &mut kids,
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(),
                                        nodes, slot_of, text, &mut disp,
                                        &mut pgen, de)
            };
            let mut body = port::Cells::new();
            let n = box_record(&mut d, &mut boxes, &mut kids, root, &mut body);
            let mut out = port::Cells::new();
            let o = nome::boxtree::bx_at(&mut boxes, root, nome::boxtree::bf_outer());
            let i = nome::boxtree::bx_at(&mut boxes, root, nome::boxtree::bf_inner());
            port::cells_push(&mut out, outer_code(o));
            port::cells_push(&mut out, inner_code(i));
            port::cells_push(&mut out, n);
            for k in 0..port::cells_len(&mut body) {
                let v = port::cells_at(&mut body, k);
                port::cells_push(&mut out, v);
            }
            nome::bundle::bn_begin(&mut sb, 1);
            nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(), &mut out);
        }
        "resolved" => {
            // ONE ELEMENT AND MANY PROPERTIES, RESOLVED — the Go half's
            // comment is the argument. D598.
            if o.on.is_empty() {
                die("--stage=resolved wants --on=<id>");
            }
            let mut nodes = load_section(&mut bn, nome::bundle::sc_nodes(), 0);
            let mut attrs = load_section(&mut bn, nome::bundle::sc_attrs(), 0);
            let mut txt = load_section(&mut bn, nome::bundle::sc_text(), 0);
            let el = by_id(&mut nodes, &mut attrs, &mut txt, &o.on);
            nome::bundle::bn_begin(&mut sb, o.props.len() as i32);
            for p in o.props.iter() {
                // THE BYTES AND NOT A LENGTH-PREFIXED STRING — the Go half's
                // comment is the argument. D598.
                let mut out = port::Cells::new();
                if el >= 0 {
                    // AND A PSEUDO-ELEMENT'S COMPUTED VALUE WHERE THE CASE
                    // NAMES ONE (D776), as the Go arm says: the `winner` stage
                    // answers what the cascade decided and this one answers
                    // what the box renders with.
                    let v = if o.pseudo.is_empty() {
                        d.value(el, p)
                    } else {
                        d.pseudo_value(&eng, el, &o.pseudo, p)
                    };
                    for by in v.as_bytes() {
                        port::cells_push(&mut out, *by as i32);
                    }
                }
                nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(),
                                         &mut out);
            }
        }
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
                // A PSEUDO-ELEMENT'S WINNER COMES FROM THE HOST AND NOT FROM
                // THE BUNDLE, which is the one place this stage asks the engine
                // rather than the serialized document: there is no pseudo
                // section in a bundle, and the alternative is a format change
                // for a question `--stage=resolved` already asks the host.
                // D773.
                if !o.pseudo.is_empty() {
                    if el >= 0 {
                        for by in d.pseudo_winner(&eng, el, &o.pseudo, p)
                            .into_bytes()
                        {
                            port::cells_push(&mut out, by as i32);
                        }
                    }
                    nome::bundle::bn_section(&mut sb, nome::bundle::sc_style(),
                                             &mut out);
                    continue;
                }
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

// ----------------------------------------------------------------- the rows
//
// A ROW CORPUS IS NOT A DOCUMENT, and that is why it gets its own stage. The
// Go half's comment is the argument; this is the same code with Rust's
// spelling, and the stream walker under both is `nome.bundle`, which is kin.

/// The `nth` field of a case section as its cells: `nfields` then `len cells…`
/// per field. `None` for a field the row does not have, which is a real
/// answer — a URL row with no base has one field and not two.
///
/// CELLS AND NOT BYTES, because which one a field holds is the kind's
/// business: a URL row's are UTF-8 bytes and a grapheme row's are CODE POINTS.
fn case_cells(c: &mut port::Cells, nth: i32) -> Option<Vec<i32>> {
    let n = port::cells_at(c, 0);
    if nth >= n {
        return None;
    }
    let mut i = 1;
    for f in 0..n {
        let span = port::cells_at(c, i);
        if f == nth {
            let mut out: Vec<i32> = Vec::new();
            for j in 0..span {
                out.push(port::cells_at(c, i + 1 + j));
            }
            return Some(out);
        }
        i += 1 + span;
    }
    None
}

/// The same field read as text, for the corpora whose fields are UTF-8 bytes.
fn case_field(c: &mut port::Cells, nth: i32) -> Option<String> {
    let n = port::cells_at(c, 0);
    if nth >= n {
        return None;
    }
    let mut i = 1;
    for f in 0..n {
        let span = port::cells_at(c, i);
        if f == nth {
            let mut b: Vec<u8> = Vec::new();
            for j in 0..span {
                b.push(port::cells_at(c, i + 1 + j) as u8);
            }
            return Some(String::from_utf8_lossy(&b).to_string());
        }
        i += 1 + span;
    }
    None
}

/// A registry arena from the fixture encoding D606 settled: one
/// `name<TAB>token` per line, an EMPTY token meaning none. The Go half's
/// comment is the argument -- shared because two kinds decode it.
fn build_registry(reg: &mut port::Cells, text: &mut port::Cells, spec: &str) {
    for line in spec.split('\n') {
        if line.is_empty() {
            continue;
        }
        let (name, token) = match line.find('\t') {
            Some(i) => (&line[..i], &line[i + 1..]),
            None => (line, ""),
        };
        let nb = name.as_bytes();
        let mut tb = nb.to_vec();
        let (mut tat, mut tlen) = (0, -1);
        if !token.is_empty() {
            tat = nb.len() as i32;
            tlen = token.len() as i32;
            tb.extend_from_slice(token.as_bytes());
        }
        nome::registry::register(reg, text, &tb, 0, nb.len() as i32, tat, tlen);
    }
}

/// `test/annot`'s `registries` section. The Go half's comment is the argument.
fn annot_registry_row(out: &mut port::Cells, c: &mut port::Cells) {
    let spec = case_field(c, 0).unwrap_or_default();
    let mut text = port::Cells::new();
    let mut reg = port::Cells::new();
    build_registry(&mut reg, &mut text, &spec);
    let mut w = port::Cells::new();
    nome::annot::write_registry(&mut w, &mut reg, &mut text);
    port::cells_push(out, 1);
    let wlen = port::cells_len(&mut w);
    let s = rune_text(&mut w, 0, wlen);
    push_text(out, &s);
}

/// `test/annot`'s `readBack` section. The Go half's comment is the argument.
fn annot_read_back_row(out: &mut port::Cells, c: &mut port::Cells) {
    let comment = case_field(c, 0).unwrap_or_default();
    let mut text = port::Cells::new();
    let mut reg = port::Cells::new();
    let mut tmp = port::Cells::new();
    let at = port::cells_len(&mut text);
    for ch in comment.chars() {
        port::cells_push(&mut text, ch as i32);
    }
    let span = port::cells_len(&mut text) - at;
    let pat = nome::annot::payload_at(&mut text, at, span);
    let plen = nome::annot::payload_len(span);
    nome::annot::read_registry(&mut reg, &mut tmp, &mut text, pat, plen);
    let mut w = port::Cells::new();
    nome::annot::write_registry(&mut w, &mut reg, &mut text);
    port::cells_push(out, 1);
    let wlen = port::cells_len(&mut w);
    let s = rune_text(&mut w, 0, wlen);
    push_text(out, &s);
}

/// SPEC §2.0.1's four cases by their own names. The Go half's comment is the
/// argument: the host spells the keyword and kin owns the code.
fn decision_name(v: i32) -> &'static str {
    if v == nome::annot::xd_untouched() {
        "untouched"
    } else if v == nome::annot::xd_run() {
        "run"
    } else if v == nome::annot::xd_stale() {
        "stale"
    } else if v == nome::annot::xd_skip() {
        "skip"
    } else {
        "?"
    }
}

/// How a fixture NAMES an element: by its `id`, and "" for one that has none
/// or for no element at all.
fn annot_id_of(nodes: &mut port::Cells, attrs: &mut port::Cells,
                text: &mut port::Cells, el: i32) -> String {
    if el < 0 {
        return String::new();
    }
    let (at, span, ok) = attr_of(nodes, attrs, text, el, "id");
    if !ok {
        return String::new();
    }
    rune_text(text, at, span)
}

/// Everything `decisions`, `walks` and their siblings need before their own
/// question. The Go half's comment is the argument.
fn annot_setup(html: &str, spec: &str)
    -> (port::Cells, port::Cells, port::Cells, port::Cells, port::Cells, i32) {
    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let root = nome::tree::build(
        html.as_bytes(), &mut nodes, &mut attrs, &mut text,
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
    );
    let mut reg = port::Cells::new();
    build_registry(&mut reg, &mut text, spec);
    let mut was = port::Cells::new();
    let rc = nome::annot::first_registry(&mut nodes, &mut text, root);
    if rc >= 0 {
        let at = nome::annot::comment_at(&mut nodes, rc);
        let span = nome::annot::comment_len(&mut nodes, rc);
        let pat = nome::annot::payload_at(&mut text, at, span);
        let plen = nome::annot::payload_len(span);
        nome::annot::read_registry(&mut was, &mut port::Cells::new(),
                                   &mut text, pat, plen);
    }
    (nodes, attrs, text, reg, was, root)
}

/// `test/annot`'s `walks`, the rows that answer ONE ELEMENT. The Go half's
/// comment is the argument: two questions, one report, one kind.
fn annot_pending_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let spec = case_field(c, 1).unwrap_or_default();
    let from = case_field(c, 2).unwrap_or_default();
    let (mut nodes, mut attrs, mut text, mut reg, mut was, root) =
        annot_setup(&html, &spec);
    if from.is_empty() {
        let n = nome::expand::next_pending(&mut reg, &mut was, &mut nodes,
                                           &mut text, root);
        let id = annot_id_of(&mut nodes, &mut attrs, &mut text, n);
        port::cells_push(out, 1);
        port::cells_push(out, 1);
        push_text(out, &id);
        return;
    }
    let el = by_id(&mut nodes, &mut attrs, &mut text, &from);
    if el < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 1);
        push_text(out, "");
        return;
    }
    let n = nome::expand::outermost_pending(&mut reg, &mut was, &mut nodes,
                                             &mut text, el);
    let id = annot_id_of(&mut nodes, &mut attrs, &mut text, n);
    port::cells_push(out, 1);
    port::cells_push(out, 1);
    push_text(out, &id);
}

/// `test/annot`'s `walks`, the rows that answer A LIST.
fn annot_batch_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let spec = case_field(c, 1).unwrap_or_default();
    let (mut nodes, mut attrs, mut text, mut reg, mut was, root) =
        annot_setup(&html, &spec);
    let mut batch = port::Cells::new();
    nome::expand::xd_batch(&mut batch, &mut reg, &mut was, &mut nodes,
                            &mut text, root);
    let n = port::cells_len(&mut batch);
    port::cells_push(out, 1);
    port::cells_push(out, n);
    for i in 0..n {
        let e = port::cells_at(&mut batch, i);
        let id = annot_id_of(&mut nodes, &mut attrs, &mut text, e);
        push_text(out, &id);
    }
}

/// `test/annot`'s `decisions` section. The Go half's comment is the argument.
fn annot_decide_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let spec = case_field(c, 1).unwrap_or_default();
    let id = case_field(c, 2).unwrap_or_default();
    let (mut nodes, mut attrs, mut text, mut reg, mut was, _root) =
        annot_setup(&html, &spec);
    let el = by_id(&mut nodes, &mut attrs, &mut text, &id);
    if el < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 1);
        push_text(out, "");
        return;
    }
    let v = nome::annot::decide(&mut reg, &mut was, &mut nodes, &mut text, el);
    port::cells_push(out, 1);
    port::cells_push(out, 1);
    push_text(out, decision_name(v));
}

/// `test/annot`'s `payloads` section. The Go half's comment is the argument:
/// three answers and not one, and the read is given the arena run the write
/// went into rather than a fresh arena, which is what every real caller does.
fn annot_payload_row(out: &mut port::Cells, c: &mut port::Cells) {
    let input = case_field(c, 0).unwrap_or_default();
    let mut text = port::Cells::new();
    let at = port::cells_len(&mut text);
    for ch in input.chars() {
        port::cells_push(&mut text, ch as i32);
    }
    let span = port::cells_len(&mut text) - at;
    let mut w = port::Cells::new();
    let enc = nome::annot::write_payload(&mut w, &mut text, at, span, 0);
    let wlen = port::cells_len(&mut w);
    let written = rune_text(&mut w, 0, wlen);

    let wat = port::cells_len(&mut text);
    for ch in written.chars() {
        port::cells_push(&mut text, ch as i32);
    }
    let wspan = port::cells_len(&mut text) - wat;
    let mut back = port::Cells::new();
    let ok = nome::annot::read_payload(&mut back, &mut text, wat, wspan);

    port::cells_push(out, enc);
    port::cells_push(out, ok);
    // The count of texts, then the texts -- see the Go half.
    port::cells_push(out, 2);
    push_text(out, &written);
    if ok == 1 {
        let blen = port::cells_len(&mut back);
        let s = rune_text(&mut back, 0, blen);
        push_text(out, &s);
    } else {
        push_text(out, "");
    }
}

/// An arena run as text -- CODE POINTS, which is what every arena here holds.
fn rune_text(c: &mut port::Cells, at: i32, span: i32) -> String {
    let mut s = String::new();
    for i in at..at + span {
        if let Some(ch) = char::from_u32(port::cells_at(c, i) as u32) {
            s.push(ch);
        }
    }
    s
}

/// The one place a bool becomes a cell, so a disagreement is never about the
/// driver.
fn bool_cell(b: bool) -> i32 {
    if b { 1 } else { 0 }
}

fn push_text(c: &mut port::Cells, s: &str) {
    let b = s.as_bytes();
    port::cells_push(c, b.len() as i32);
    for by in b {
        port::cells_push(c, *by as i32);
    }
}

fn rows(kind: &str) {
    use std::io::Read;
    let mut text = String::new();
    if std::io::stdin().read_to_string(&mut text).is_err() {
        die("stdin is not text");
    }
    let mut sb = String::new();
    let mut r#in = cells_of(&text);
    let n = nome::bundle::bn_count(&mut r#in, nome::bundle::sc_case());
    if n < 0 {
        die("stdin is not a bundle");
    }
    nome::bundle::bn_begin(&mut sb, n);
    // A CURSOR AND NOT AN ORDINAL — the Go half's comment is the argument, and
    // the measurement is 33 seconds an arm against 0.4. D584.
    let mut c = port::Cells::new();
    let mut at = nome::bundle::bn_cursor(&mut r#in);
    while at >= 0 {
        if nome::bundle::bn_kind_at(&mut r#in, at) != nome::bundle::sc_case() {
            at = nome::bundle::bn_step(&mut r#in, at);
            continue;
        }
        nome::bundle::bn_load_at(&mut c, &mut r#in, at);
        let mut out = port::Cells::new();
        match kind {
            "urls" => url_row(&mut out, &mut c),
            "graphemes" => boundary_row(
                &mut out, &mut c,
                nome::graphemes::gr_break_between,
                Some(nome::graphemes::gr_count),
            ),
            "words" => boundary_row(
                &mut out, &mut c,
                nome::words::wb_break_between,
                Some(nome::words::wb_count),
            ),
            "linebreak" => boundary_row(
                &mut out, &mut c,
                nome::linebreak::lb_break_between,
                None,
            ),
            "normalize" => normalize_row(&mut out, &mut c),
            "bidiclasses" => bidi_row(&mut out, &mut c, false),
            "bidichars" => bidi_row(&mut out, &mut c, true),
            "wm" => wm_row(&mut out, &mut c),
            "docurl" => docurl_row(&mut out, &mut c),
            "treeconf" => tree_row(&mut out, &mut c),
            "conformance" => token_row(&mut out, &mut c),
            "selectors" => selector_row(&mut out, &mut c),
            "selscoped" => scoped_row(&mut out, &mut c),
            "specificity" => spec_row(&mut out, &mut c),
            "selexpand" => expand_row(&mut out, &mut c),
            "annotpayload" => annot_payload_row(&mut out, &mut c),
            "annotregistry" => annot_registry_row(&mut out, &mut c),
            "annotreadback" => annot_read_back_row(&mut out, &mut c),
            "annotdecide" => annot_decide_row(&mut out, &mut c),
            "annotpending" => annot_pending_row(&mut out, &mut c),
            "annotbatch" => annot_batch_row(&mut out, &mut c),
            "annotapply" => annot_apply_row(&mut out, &mut c),
            "annotrun" => annot_run_row(&mut out, &mut c),
            "annotcycle" => annot_cycle_row(&mut out, &mut c),
            "annotdoc" => annot_doc_row(&mut out, &mut c),
            "logical" => logical_row(&mut out, &mut c),
            _ => die(&format!("unknown --kind {}", kind)),
        }
        nome::bundle::bn_section(&mut sb, nome::bundle::sc_answer(), &mut out);
        at = nome::bundle::bn_step(&mut r#in, at);
    }
    print!("{}", sb);
}

/// One row of WPT's `urltestdata.json`. The Go half documents the layout:
///
///     valid idna port n (len bytes…)×n
///
/// with `n` 8 on success and 0 otherwise, and `valid` -1 for a base that did
/// not parse. Every derived spelling — the colon after a protocol, the
/// `:port`, the `?`, the `#` — is the script's.
/// One parse's working state: the text every component points into, the
/// records, and the scratch the host parsers use — including the five UTS #46
/// arenas `domain to ASCII` needs and kin cannot allocate for itself.
struct UrlArena {
    o: port::Cells,
    recs: port::Cells,
    tmp: port::Cells,
    inp: port::Cells,
    i1: port::Cells,
    i2: port::Cells,
    i3: port::Cells,
    i4: port::Cells,
    i5: port::Cells,
}

impl UrlArena {
    fn new() -> UrlArena {
        UrlArena {
            o: port::Cells::new(), recs: port::Cells::new(),
            tmp: port::Cells::new(), inp: port::Cells::new(),
            i1: port::Cells::new(), i2: port::Cells::new(),
            i3: port::Cells::new(), i4: port::Cells::new(),
            i5: port::Cells::new(),
        }
    }

    fn parse(&mut self, src: &str, base: i32) -> i32 {
        let at = port::cells_len(&mut self.inp);
        let b = src.as_bytes();
        let k = nome::url::clean(&mut self.inp, b, 0, b.len() as i32);
        nome::url::parse(&mut self.o, &mut self.recs, &mut self.tmp,
                         &mut self.inp, at, at + k, base,
                         &mut self.i1, &mut self.i2, &mut self.i3,
                         &mut self.i4, &mut self.i5)
    }

    fn field(&mut self, r: i32, f: i32) -> i32 {
        nome::url::field(&mut self.recs, r, f)
    }

    fn text(&mut self, r: i32, at_f: i32, span_f: i32) -> String {
        let at = self.field(r, at_f);
        let span = self.field(r, span_f);
        if span <= 0 {
            return String::new();
        }
        let mut b: Vec<u8> = Vec::new();
        for i in at..at + span {
            b.push(port::cells_at(&mut self.o, i) as u8);
        }
        String::from_utf8_lossy(&b).to_string()
    }
}

fn url_row(out: &mut port::Cells, c: &mut port::Cells) {
    let mut a = UrlArena::new();
    let u = &mut a;
    let input = case_field(c, 0).unwrap_or_default();
    let base = match case_field(c, 1) {
        Some(s) => {
            let b = u.parse(&s, -1);
            if u.field(b, nome::url::uf_valid()) == 0 {
                // A BASE THAT DOES NOT PARSE MAKES THE ROW UNTESTABLE, and
                // the corpus has none. Its own state rather than folded into
                // "invalid", so the day one appears the script names the row.
                port::cells_push(out, -1);
                port::cells_push(out, 0);
                port::cells_push(out, -1);
                port::cells_push(out, 0);
                return;
            }
            b
        }
        None => -1,
    };
    let got = u.parse(&input, base);
    if u.field(got, nome::url::uf_valid()) != 1 {
        port::cells_push(out, 0);
        let idna = u.field(got, nome::url::uf_reason()) == nome::url::rs_idna();
        port::cells_push(out, if idna { 1 } else { 0 });
        port::cells_push(out, -1);
        port::cells_push(out, 0);
        return;
    }
    let mut sink = port::Cells::new();
    nome::url::serialize(&mut sink, &mut u.o, &mut u.recs, got);
    let mut href: Vec<u8> = Vec::new();
    for i in 0..port::cells_len(&mut sink) {
        href.push(port::cells_at(&mut sink, i) as u8);
    }
    port::cells_push(out, 1);
    port::cells_push(out, 0);
    port::cells_push(out, u.field(got, nome::url::uf_port()));
    port::cells_push(out, 8);
    let parts = [
        (nome::url::uf_scheme_at(), nome::url::uf_scheme_span()),
        (nome::url::uf_user_at(), nome::url::uf_user_span()),
        (nome::url::uf_pass_at(), nome::url::uf_pass_span()),
        (nome::url::uf_host_at(), nome::url::uf_host_span()),
        (nome::url::uf_path_at(), nome::url::uf_path_span()),
        (nome::url::uf_query_at(), nome::url::uf_query_span()),
        (nome::url::uf_frag_at(), nome::url::uf_frag_span()),
    ];
    for (a, b) in parts {
        let t = u.text(got, a, b);
        push_text(out, &t);
    }
    push_text(out, &String::from_utf8_lossy(&href));
}

/// One line of a Unicode break-test file. The Go half documents the layout:
///
///     count nbounds b0 b1 … b(n)
///
/// with `nbounds` one more than the number of code points — GB1 and GB2, which
/// the walk answers as `at = -1` and `at = len-1` — and `count` -1 for a
/// corpus that asks no count question.
fn boundary_row(
    out: &mut port::Cells,
    c: &mut port::Cells,
    between: fn(&mut port::Cells, i32) -> i32,
    count: Option<fn(&mut port::Cells) -> i32>,
) {
    let cps = case_cells(c, 0).unwrap_or_default();
    let mut text = port::Cells::new();
    for cp in cps.iter() {
        port::cells_push(&mut text, *cp);
    }
    let n = match count {
        Some(f) => f(&mut text),
        None => -1,
    };
    port::cells_push(out, n);
    port::cells_push(out, cps.len() as i32 + 1);
    for i in -1..cps.len() as i32 {
        port::cells_push(out, between(&mut text, i));
    }
}

/// One line of Unicode's `NormalizationTest.txt`. The Go half documents the
/// layout: the five columns in, all four normal forms of each out — twenty
/// sequences, column-major, as `n (len cells…)×n` with n = 20.
fn normalize_row(out: &mut port::Cells, c: &mut port::Cells) {
    let mut r#in = port::Cells::new();
    let mut buf = port::Cells::new();
    let mut tmp = port::Cells::new();
    port::cells_push(out, 20);
    for col in 0..5 {
        let cps = case_cells(c, col).unwrap_or_default();
        for form in 0..4 {
            port::cells_drop(&mut r#in, 0);
            for cp in cps.iter() {
                port::cells_push(&mut r#in, *cp);
            }
            match form {
                0 => nome::normalize::nz_nfc(&mut r#in, &mut buf, &mut tmp),
                1 => nome::normalize::nz_nfd(&mut r#in, &mut buf, &mut tmp),
                2 => nome::normalize::nz_nfkc(&mut r#in, &mut buf, &mut tmp),
                _ => nome::normalize::nz_nfkd(&mut r#in, &mut buf, &mut tmp),
            };
            let n = port::cells_len(&mut buf);
            port::cells_push(out, n);
            for i in 0..n {
                let v = port::cells_at(&mut buf, i);
                port::cells_push(out, v);
            }
        }
    }
}

/// One of `BidiTest.txt`'s short class names, as kin's code. The host spells
/// the name and kin owns the code — D518's division, D563's again.
fn bidi_class(name: &str) -> i32 {
    use nome::bidi as b;
    match name {
        "L" => b::bc_l(),
        "R" => b::bc_r(),
        "AL" => b::bc_al(),
        "EN" => b::bc_en(),
        "ES" => b::bc_es(),
        "ET" => b::bc_et(),
        "AN" => b::bc_an(),
        "CS" => b::bc_cs(),
        "NSM" => b::bc_nsm(),
        "BN" => b::bc_bn(),
        "B" => b::bc_b(),
        "S" => b::bc_s(),
        "WS" => b::bc_ws(),
        "ON" => b::bc_on(),
        "LRE" => b::bc_lre(),
        "LRO" => b::bc_lro(),
        "RLE" => b::bc_rle(),
        "RLO" => b::bc_rlo(),
        "PDF" => b::bc_pdf(),
        "LRI" => b::bc_lri(),
        "RLI" => b::bc_rli(),
        "FSI" => b::bc_fsi(),
        "PDI" => b::bc_pdi(),
        _ => die(&format!("unknown bidi class {}", name)),
    }
}

/// One case of UAX #9's two conformance files. The Go half documents the
/// layout: the case is `text level` with -1 for "derive it", and the answer is
/// `para nlevels l… nord o…` with a level of -1 for a character X9 removed.
fn bidi_row(out: &mut port::Cells, c: &mut port::Cells, chars: bool) {
    let mut classes: Vec<i32> = Vec::new();
    let mut cps = port::Cells::new();
    if chars {
        for cp in case_cells(c, 0).unwrap_or_default() {
            port::cells_push(&mut cps, cp);
            classes.push(nome::bidi::bc_class(cp));
        }
    } else {
        let names = case_field(c, 0).unwrap_or_default();
        for w in names.split_whitespace() {
            classes.push(bidi_class(w));
        }
    }
    let n = classes.len() as i32;
    let mut types = port::Cells::new();
    for t in classes.iter() {
        port::cells_push(&mut types, *t);
    }
    let mut para = case_cells(c, 1).unwrap_or_default()[0];
    if para < 0 {
        para = nome::bidi::bd_paragraph_level(&mut types, 0, n);
    }
    let mut levels = port::Cells::new();
    for _ in 0..n {
        port::cells_push(&mut levels, para);
    }
    nome::bidi::bd_resolve(
        &mut types, &mut levels,
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut cps, para,
    );
    let mut vis: Vec<i32> = Vec::new();
    let mut sub_levels = port::Cells::new();
    port::cells_push(out, para);
    port::cells_push(out, n);
    for i in 0..n {
        if nome::bidi::bc_removed_by_x9(classes[i as usize]) == 1 {
            port::cells_push(out, -1);
            continue;
        }
        let v = port::cells_at(&mut levels, i);
        port::cells_push(out, v);
        port::cells_push(&mut sub_levels, v);
        vis.push(i);
    }
    let mut order = port::Cells::new();
    let cnt = nome::bidi::bd_reorder(&mut sub_levels, &mut order, 0, vis.len() as i32);
    port::cells_push(out, cnt);
    for i in 0..cnt {
        let k = port::cells_at(&mut order, i);
        port::cells_push(out, vis[k as usize]);
    }
}

/// CSS Writing Modes 4's own spellings, as kin's codes. The host spells the
/// name and kin owns the code — D518, fourth instance.
fn wm_term(name: &str) -> i32 {
    use nome::wm as w;
    match name {
        "block-size" => w::lg_block_size(),
        "inline-size" => w::lg_inline_size(),
        "block-start" => w::lg_block_start(),
        "block-end" => w::lg_block_end(),
        "inline-start" => w::lg_inline_start(),
        "inline-end" => w::lg_inline_end(),
        "over" => w::lg_over(),
        "under" => w::lg_under(),
        "line-left" => w::lg_line_left(),
        "line-right" => w::lg_line_right(),
        _ => die(&format!("unknown writing-mode term {}", name)),
    }
}

fn wm_mode(name: &str) -> i32 {
    use nome::wm as w;
    match name {
        "horizontal-tb" => w::wm_horizontal_tb(),
        "vertical-rl" => w::wm_vertical_rl(),
        "sideways-rl" => w::wm_sideways_rl(),
        "vertical-lr" => w::wm_vertical_lr(),
        "sideways-lr" => w::wm_sideways_lr(),
        _ => die(&format!("unknown writing mode {}", name)),
    }
}

fn wm_dir(name: &str) -> i32 {
    if name == "rtl" { nome::wm::wm_rtl() } else { nome::wm::wm_ltr() }
}

/// One cell of CSS Writing Modes 4 §6.4's table. The Go half documents the
/// layout: the case is `term mode dir` and the answer is
/// `code roundtrip vertical`, with `roundtrip` -1 for a `*-size` term.
fn wm_row(out: &mut port::Cells, c: &mut port::Cells) {
    let term = case_field(c, 0).unwrap_or_default();
    let mode = case_field(c, 1).unwrap_or_default();
    let dir = case_field(c, 2).unwrap_or_default();
    let (t, m, d) = (wm_term(&term), wm_mode(&mode), wm_dir(&dir));
    let code = nome::wm::wm_physical(t, m, d);
    port::cells_push(out, code);
    if t < nome::wm::lg_block_start() {
        port::cells_push(out, -1);
    } else {
        let lines = if t >= nome::wm::lg_over() { 1 } else { 0 };
        let back = nome::wm::wm_logical(code, m, d, lines);
        port::cells_push(out, if back == t { 1 } else { 0 });
    }
    let v = nome::wm::wm_vertical(m);
    port::cells_push(out, v);
}

/// One of CSS Logical Properties 1's worked cases. The Go half documents the
/// layout: the case is `prop mode dir` and the answer is `found n (len bytes…)`,
/// the one string being the physical property's NAME.
fn logical_row(out: &mut port::Cells, c: &mut port::Cells) {
    let prop = case_field(c, 0).unwrap_or_default();
    let mode = case_field(c, 1).unwrap_or_default();
    let dir = case_field(c, 2).unwrap_or_default();
    let pb = prop.as_bytes();
    let row = nome::logical::lg_find(pb, 0, pb.len() as i32);
    if row < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let (m, d) = (wm_mode(&mode), wm_dir(&dir));
    let at = nome::logical::lg_physical_name(row, m, d);
    let n = nome::logical::lg_physical_len(row, m, d);
    port::cells_push(out, 1);
    port::cells_push(out, 1);
    port::cells_push(out, n);
    for i in 0..n {
        let b = nome::logical::lg_name_byte(at + i);
        port::cells_push(out, b);
    }
}

/// One row of `test/docurl`: what a document's BASE URL is, given its HTML and
/// the URL the config supplied. The Go half documents the layout and why this
/// is a ROW and not a document.
fn docurl_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let cfg = case_field(c, 1).unwrap_or_default();
    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let root = nome::tree::build(
        html.as_bytes(), &mut nodes, &mut attrs, &mut text,
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
    );
    let mut o = port::Cells::new();
    let mut recs = port::Cells::new();
    let mut tmp = port::Cells::new();
    let mut r#in = port::Cells::new();
    let mut i1 = port::Cells::new();
    let mut i2 = port::Cells::new();
    let mut i3 = port::Cells::new();
    let mut i4 = port::Cells::new();
    let mut i5 = port::Cells::new();
    let cb = cfg.as_bytes();
    let n = nome::url::clean(&mut r#in, cb, 0, cb.len() as i32);
    let config = nome::url::parse(&mut o, &mut recs, &mut tmp, &mut r#in, 0, n,
                                  -1, &mut i1, &mut i2, &mut i3, &mut i4,
                                  &mut i5);
    if nome::url::field(&mut recs, config, nome::url::uf_valid()) != 1 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let r = nome::docurl::document_base(&mut o, &mut recs, &mut tmp, &mut r#in,
                                        &mut nodes, &mut attrs, &mut text,
                                        root, config, &mut i1, &mut i2,
                                        &mut i3, &mut i4, &mut i5);
    let mut sink = port::Cells::new();
    nome::url::serialize(&mut sink, &mut o, &mut recs, r);
    let mut b: Vec<u8> = Vec::new();
    for i in 0..port::cells_len(&mut sink) {
        b.push(port::cells_at(&mut sink, i) as u8);
    }
    port::cells_push(out, 1);
    port::cells_push(out, 1);
    push_text(out, &String::from_utf8_lossy(&b));
}

// ---------------------------------------------------------- the tree walk
//
// `test/treeconf` is a ROW corpus by D599's test, and the Go half documents
// the record layout and why the classes are this stage's contract rather than
// `dom`'s enum. This is the same walk with Rust's spelling.

struct TWalk {
    nodes: port::Cells,
    attrs: port::Cells,
    text: port::Cells,
    slotof: port::Cells,
    out: port::Cells,
    n: i32,
}

impl TWalk {
    fn field(&mut self, n: i32, f: i32) -> i32 {
        nome::dom::node_at(&mut self.nodes, n, f)
    }

    fn str(&mut self, at: i32, span: i32) -> String {
        if span <= 0 {
            return String::new();
        }
        let mut s = String::new();
        for i in at..at + span {
            let c = port::cells_at(&mut self.text, i) as u32;
            s.push(char::from_u32(c).unwrap_or('\u{FFFD}'));
        }
        s
    }

    fn marker(&mut self, depth: i32) {
        port::cells_push(&mut self.out, depth);
        port::cells_push(&mut self.out, 7);
        for _ in 0..4 {
            port::cells_push(&mut self.out, 0);
        }
        for _ in 0..4 {
            push_text(&mut self.out, "");
        }
        port::cells_push(&mut self.out, -1);
        port::cells_push(&mut self.out, -1);
        self.n += 1;
    }

    fn selfr(&mut self, n: i32, depth: i32) {
        let kind = self.field(n, nome::dom::nf_kind());
        if kind == nome::dom::nk_document() {
            return;
        }
        let cls = tree_class(kind);
        if cls < 0 {
            return;
        }
        let mut as_: Vec<(i32, String, String)> = Vec::new();
        if cls == 0 {
            let mut a = self.field(n, nome::dom::nf_attrs());
            while a >= 0 {
                let ans = tree_attr_ns(nome::dom::attr_at(&mut self.attrs, a,
                                                          nome::dom::af_ns()));
                let na = nome::dom::attr_at(&mut self.attrs, a, nome::dom::af_name());
                let ns = nome::dom::attr_at(&mut self.attrs, a, nome::dom::af_name_span());
                let va = nome::dom::attr_at(&mut self.attrs, a, nome::dom::af_value());
                let vs = nome::dom::attr_at(&mut self.attrs, a, nome::dom::af_value_span());
                let nm = self.str(na, ns);
                let vv = self.str(va, vs);
                as_.push((ans, nm, vv));
                a = nome::dom::attr_at(&mut self.attrs, a, nome::dom::af_next());
            }
        }
        let mut mode = 0;
        let mut flags = 0;
        if cls == 6 {
            if self.field(n, nome::dom::nf_shadow_mode()) == nome::dom::sr_closed() {
                mode = 1;
            }
            let raw = self.field(n, nome::dom::nf_shadow_flags());
            let bits = [nome::dom::sr_delegates_focus(), nome::dom::sr_serializable(),
                        nome::dom::sr_clonable(), nome::dom::sr_manual_slots(),
                        nome::dom::sr_scoped_registry()];
            for (i, bit) in bits.iter().enumerate() {
                if raw & bit != 0 {
                    flags |= 1 << i;
                }
            }
        }
        let ns_code = tree_ns(self.field(n, nome::dom::nf_ns()));
        let start = self.field(n, nome::dom::nf_start());
        let span = self.field(n, nome::dom::nf_span());
        let name = self.str(start, span);
        // THE DOCTYPE AND PI FIELDS ARE READ ONLY WHERE THEY EXIST — the Go
        // half's comment is the argument.
        let mut pub_s = String::new();
        let mut sys_s = String::new();
        let mut data = String::new();
        let mut pub_span = -1;
        let mut sys_span = -1;
        if cls == 3 {
            pub_span = self.field(n, nome::dom::nf_public_span());
            sys_span = self.field(n, nome::dom::nf_system_span());
            let pa = self.field(n, nome::dom::nf_public());
            let sa = self.field(n, nome::dom::nf_system());
            pub_s = self.str(pa, pub_span);
            sys_s = self.str(sa, sys_span);
        }
        if cls == 4 {
            let da = self.field(n, nome::dom::nf_data());
            let ds = self.field(n, nome::dom::nf_data_span());
            data = self.str(da, ds);
        }
        port::cells_push(&mut self.out, depth);
        port::cells_push(&mut self.out, cls);
        port::cells_push(&mut self.out, ns_code);
        port::cells_push(&mut self.out, as_.len() as i32);
        port::cells_push(&mut self.out, mode);
        port::cells_push(&mut self.out, flags);
        push_text(&mut self.out, &name);
        push_text(&mut self.out, &pub_s);
        push_text(&mut self.out, &sys_s);
        push_text(&mut self.out, &data);
        port::cells_push(&mut self.out, pub_span);
        port::cells_push(&mut self.out, sys_span);
        for (ans, nm, vv) in as_ {
            port::cells_push(&mut self.out, ans);
            push_text(&mut self.out, &nm);
            push_text(&mut self.out, &vv);
        }
        self.n += 1;
    }

    fn assigned_to(&mut self, slot: i32) -> Vec<i32> {
        let mut out: Vec<i32> = Vec::new();
        if nome::slots::slot_of(&mut self.slotof, slot) != -1 {
            return out;
        }
        let mut root = slot;
        while root >= 0 && self.field(root, nome::dom::nf_kind()) != nome::dom::nk_shadow() {
            root = self.field(root, nome::dom::nf_parent());
        }
        if root < 0 {
            return out;
        }
        let host = self.field(root, nome::dom::nf_parent());
        if host < 0 {
            return out;
        }
        let mut c = nome::dom::first_child(&mut self.nodes, host);
        while c >= 0 {
            if nome::slots::slot_of(&mut self.slotof, c) == slot {
                out.push(c);
            }
            c = self.field(c, nome::dom::nf_next());
        }
        out
    }

    fn walk(&mut self, n: i32, depth: i32) {
        self.selfr(n, depth);
        if self.field(n, nome::dom::nf_kind()) == nome::dom::nk_element() {
            let kids = self.assigned_to(n);
            if !kids.is_empty() {
                self.marker(depth + 1);
                for k in kids {
                    self.walk(k, depth + 2);
                }
            }
        }
        let mut next = depth;
        if self.field(n, nome::dom::nf_kind()) != nome::dom::nk_document() {
            next += 1;
        }
        let sh = self.field(n, nome::dom::nf_shadow());
        if sh >= 0 {
            self.walk(sh, next);
        }
        let mut c = nome::dom::first_child(&mut self.nodes, n);
        while c >= 0 {
            self.walk(c, next);
            c = self.field(c, nome::dom::nf_next());
        }
    }

    fn flat_walk(&mut self, n: i32, depth: i32) {
        let mut depth = depth;
        if self.field(n, nome::dom::nf_kind()) != nome::dom::nk_document() {
            self.selfr(n, depth);
            depth += 1;
        }
        let mut kids = port::Cells::new();
        let mut stack = port::Cells::new();
        let got = nome::flat::flat_children(&mut kids, &mut stack,
                                            &mut self.nodes, &mut self.slotof, n);
        for i in 0..got {
            let k = port::cells_at(&mut kids, i);
            self.flat_walk(k, depth);
        }
    }
}

fn tree_ns(ns: i32) -> i32 {
    if ns == nome::dom::ns_mathml() { 1 }
    else if ns == nome::dom::ns_svg() { 2 }
    else { 0 }
}

fn tree_attr_ns(ns: i32) -> i32 {
    if ns == nome::dom::an_xlink() { 1 }
    else if ns == nome::dom::an_xml() { 2 }
    else if ns == nome::dom::an_xmlns() { 3 }
    else { 0 }
}

fn tree_class(kind: i32) -> i32 {
    if kind == nome::dom::nk_element() { 0 }
    else if kind == nome::dom::nk_text() { 1 }
    else if kind == nome::dom::nk_comment() { 2 }
    else if kind == nome::dom::nk_doctype() { 3 }
    else if kind == nome::dom::nk_pi() { 4 }
    else if kind == nome::dom::nk_fragment() { 5 }
    else if kind == nome::dom::nk_shadow() { 6 }
    else { -1 }
}

fn tree_context(spec: &str) -> (i32, i32) {
    let mut space = nome::dom::ns_html();
    let mut name = spec;
    if let Some(i) = spec.find(' ') {
        let (a, b) = spec.split_at(i);
        name = &b[1..];
        if a == "svg" { space = nome::dom::ns_svg(); }
        else if a == "math" { space = nome::dom::ns_mathml(); }
    }
    let nb = name.as_bytes();
    (nome::tags::tag_id_blob(nb, 0, nb.len() as i32), space)
}

fn tree_mode(tag: i32, space: i32) -> i32 {
    use nome::tags as t;
    if space != nome::dom::ns_html() {
        return 0;
    }
    if tag == t::tag_title() || tag == t::tag_textarea() { return 1; }
    if tag == t::tag_style() || tag == t::tag_xmp() || tag == t::tag_iframe()
        || tag == t::tag_noembed() || tag == t::tag_noframes() { return 2; }
    if tag == t::tag_script() { return 3; }
    if tag == t::tag_plaintext() { return 4; }
    0
}

/// `test/annot`'s `documents`. The Go half's comment is the argument: no
/// registry is built, and `present` and `ok` are separate answers from the
/// state text.
fn annot_doc_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let on = case_field(c, 1).unwrap_or_default();
    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let mut stack = port::Cells::new();
    let mut st = port::Cells::new();
    let mut afe = port::Cells::new();
    let mut toks = port::Cells::new();
    let root = nome::tree::build(html.as_bytes(), &mut nodes, &mut attrs,
                                 &mut text, &mut stack, &mut st, &mut afe,
                                 &mut toks);
    let n = nome::annot::count_registry(&mut nodes, &mut text, root);
    port::cells_push(out, n);
    let blank = |out: &mut port::Cells, found: i32| {
        port::cells_push(out, found);
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        port::cells_push(out, 1);
    };
    if on.is_empty() {
        blank(out, 1);
        push_text(out, "");
        return;
    }
    let el = by_id(&mut nodes, &mut attrs, &mut text, &on);
    if el < 0 {
        blank(out, 0);
        push_text(out, "");
        return;
    }
    let ann = nome::annot::expanded_at(&mut nodes, &mut text, el);
    if ann < 0 {
        blank(out, 1);
        push_text(out, "");
        return;
    }
    let at = nome::annot::comment_at(&mut nodes, ann);
    let span = nome::annot::comment_len(&mut nodes, ann);
    let mut w = port::Cells::new();
    let pat = nome::annot::payload_at(&mut text, at, span);
    let plen = nome::annot::payload_len(span);
    let ok = nome::annot::read_payload(&mut w, &mut text, pat, plen);
    port::cells_push(out, 1);
    port::cells_push(out, 1);
    port::cells_push(out, ok);
    port::cells_push(out, 1);
    let wn = port::cells_len(&w);
    let s = rune_text(&mut w, 0, wn);
    push_text(out, &s);
}

/// Plays the EMBEDDER for `test/annot`'s `runs`. The Go half's comment is the
/// argument: the fixture writes the expander's answer onto the element.
fn expander_answer(nodes: &mut port::Cells, attrs: &mut port::Cells,
                   text: &mut port::Cells, el: i32)
                   -> (i32, String, String, String) {
    let mut flags = 0;
    let (mut sh, mut kd, mut stt) =
        (String::new(), String::new(), String::new());
    let (at, span, ok) = attr_of(nodes, attrs, text, el, "data-shadow");
    if ok {
        flags |= nome::expand::xa_shadow();
        sh = rune_text(text, at, span);
    }
    let (at, span, ok) = attr_of(nodes, attrs, text, el, "data-children");
    if ok {
        flags |= nome::expand::xa_children();
        kd = rune_text(text, at, span);
    }
    let (at, span, ok) = attr_of(nodes, attrs, text, el, "data-state");
    if ok {
        flags |= nome::expand::xa_state();
        stt = rune_text(text, at, span);
    }
    (flags, sh, kd, stt)
}

/// The document element: the document node has no name to print.
fn doc_element(nodes: &mut port::Cells, root: i32) -> i32 {
    let mut c = nome::dom::first_child(nodes, root);
    while c >= 0 {
        if nome::dom::node_at(nodes, c, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            return c;
        }
        c = nome::dom::node_at(nodes, c, nome::dom::nf_next());
    }
    root
}

/// `test/annot`'s `runs`, the rows that drive the whole fixpoint. The Go
/// half's comment is the argument: two answers, and the loop is bounded.
fn annot_run_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let spec = case_field(c, 1).unwrap_or_default();
    let (mut nodes, mut attrs, mut text, mut reg, mut was, root) =
        annot_setup(&html, &spec);
    let mut state = port::Cells::new();
    nome::expand::xd_init(&mut state, root);
    let mut stack = port::Cells::new();
    let mut st = port::Cells::new();
    let mut afe = port::Cells::new();
    let mut toks = port::Cells::new();
    let mut runs = 0;
    while runs < 64 {
        let el = nome::expand::xd_next(&mut state, &mut reg, &mut was,
                                       &mut nodes, &mut text);
        if el < 0 {
            break;
        }
        runs += 1;
        let (flags, sh, kd, stt) =
            expander_answer(&mut nodes, &mut attrs, &mut text, el);
        nome::expand::xd_apply(&mut state, &mut nodes, &mut attrs, &mut text,
                               &mut stack, &mut st, &mut afe, &mut toks,
                               &mut port::Cells::new(), el, flags,
                               sh.as_bytes(), kd.as_bytes(), stt.as_bytes());
    }
    let start = doc_element(&mut nodes, root);
    let mut w = TWalk {
        nodes, attrs, text, slotof: port::Cells::new(),
        out: port::Cells::new(), n: 0,
    };
    w.walk(start, 0);
    let n = w.n;
    let body = std::mem::replace(&mut w.out, port::Cells::new());
    port::cells_push(out, runs);
    port::cells_push(out, n);
    for i in 0..port::cells_len(&body) {
        port::cells_push(out, port::cells_at(&body, i));
    }
}

/// The one row in `runs` that asks whether a CYCLE is refused. The Go half's
/// comment is the argument: a kind with one row, because a kind is a report.
fn annot_cycle_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let spec = case_field(c, 1).unwrap_or_default();
    let force = case_field(c, 2).unwrap_or_default();
    let (mut nodes, mut attrs, mut text, mut reg, mut was, root) =
        annot_setup(&html, &spec);
    let el = by_id(&mut nodes, &mut attrs, &mut text, &force);
    if el < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let mut state = port::Cells::new();
    nome::expand::xd_init(&mut state, root);
    nome::expand::xd_next(&mut state, &mut reg, &mut was, &mut nodes,
                          &mut text);
    let got = nome::expand::xd_force(&mut state, &mut reg, &mut was,
                                     &mut nodes, &mut text, el);
    let refused = if got == nome::expand::xd_cycle() { 1 } else { 0 };
    let n = nome::expand::xd_depth(&mut state);
    port::cells_push(out, 1);
    port::cells_push(out, refused);
    port::cells_push(out, n);
    for i in 0..n {
        let e = nome::expand::xd_at(&mut state, i);
        let id = annot_id_of(&mut nodes, &mut attrs, &mut text, e);
        push_text(out, &id);
    }
}

/// `test/annot`'s `applies`. The Go half's comment is the argument: the driver
/// hands over the tree and the script writes the notation, the slot
/// assignment is not run, and the part flags are the script's numbering.
fn annot_apply_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let on = case_field(c, 1).unwrap_or_default();
    let parts = case_cells(c, 2).unwrap_or_default()[0];
    let shadow = case_field(c, 3).unwrap_or_default();
    let kids = case_field(c, 4).unwrap_or_default();
    let state = case_field(c, 5).unwrap_or_default();

    let mut w = TWalk {
        nodes: port::Cells::new(), attrs: port::Cells::new(),
        text: port::Cells::new(), slotof: port::Cells::new(),
        out: port::Cells::new(), n: 0,
    };
    let mut stack = port::Cells::new();
    let mut st = port::Cells::new();
    let mut afe = port::Cells::new();
    let mut toks = port::Cells::new();
    nome::tree::build(html.as_bytes(), &mut w.nodes, &mut w.attrs, &mut w.text,
                      &mut stack, &mut st, &mut afe, &mut toks);
    let el = by_id(&mut w.nodes, &mut w.attrs, &mut w.text, &on);
    if el < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let mut flags = 0;
    let mut sh: &[u8] = b"";
    let mut kd: &[u8] = b"";
    let mut stt: &[u8] = b"";
    if parts & 1 != 0 {
        flags |= nome::expand::xa_shadow();
        sh = shadow.as_bytes();
    }
    if parts & 2 != 0 {
        flags |= nome::expand::xa_children();
        kd = kids.as_bytes();
    }
    if parts & 4 != 0 {
        flags |= nome::expand::xa_state();
        stt = state.as_bytes();
    }
    nome::expand::apply_answer(&mut w.nodes, &mut w.attrs, &mut w.text,
                               &mut port::Cells::new(), &mut port::Cells::new(),
                               &mut port::Cells::new(), &mut port::Cells::new(),
                               &mut port::Cells::new(), el, flags, sh, kd, stt);

    w.out = port::Cells::new();
    w.n = 0;
    w.walk(el, 0);
    let n = w.n;
    let body = std::mem::replace(&mut w.out, port::Cells::new());
    port::cells_push(out, 1);
    port::cells_push(out, n);
    for i in 0..port::cells_len(&body) {
        port::cells_push(out, port::cells_at(&body, i));
    }
}

fn tree_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let ctx = case_field(c, 1).unwrap_or_default();
    let mut w = TWalk {
        nodes: port::Cells::new(), attrs: port::Cells::new(),
        text: port::Cells::new(), slotof: port::Cells::new(),
        out: port::Cells::new(), n: 0,
    };
    let b = html.as_bytes();
    let mut stack = port::Cells::new();
    let mut st = port::Cells::new();
    let mut afe = port::Cells::new();
    let mut toks = port::Cells::new();
    let root = if ctx.is_empty() {
        nome::tree::build(b, &mut w.nodes, &mut w.attrs, &mut w.text,
                          &mut stack, &mut st, &mut afe, &mut toks)
    } else {
        let (tag, space) = tree_context(&ctx);
        nome::tree::build_fragment(b, &mut w.nodes, &mut w.attrs, &mut w.text,
                                   &mut stack, &mut st, &mut afe, &mut toks,
                                   tag, space, tree_mode(tag, space), 0)
    };
    let TWalk { nodes, attrs, text, slotof, .. } = &mut w;
    nome::slots::assign(slotof, nodes, attrs, text);

    w.out = port::Cells::new();
    w.n = 0;
    if ctx.is_empty() {
        w.walk(root, 0);
    } else {
        let mut k = nome::dom::first_child(&mut w.nodes, root);
        while k >= 0 {
            w.walk(k, 0);
            k = w.field(k, nome::dom::nf_next());
        }
    }
    let ntree = w.n;
    let body = std::mem::replace(&mut w.out, port::Cells::new());
    w.n = 0;
    w.flat_walk(root, 0);
    let nflat = w.n;
    let flat_body = std::mem::replace(&mut w.out, port::Cells::new());

    let mut body = body;
    let mut flat_body = flat_body;
    port::cells_push(out, ntree);
    for i in 0..port::cells_len(&mut body) {
        let v = port::cells_at(&mut body, i);
        port::cells_push(out, v);
    }
    port::cells_push(out, nflat);
    for i in 0..port::cells_len(&mut flat_body) {
        let v = port::cells_at(&mut flat_body, i);
        port::cells_push(out, v);
    }
}

/// One html5lib TOKENIZER case: the raw token stream as `kind start span`
/// triples. The Go half documents why this is the smallest kind in the file.
fn token_row(out: &mut port::Cells, c: &mut port::Cells) {
    let src = case_field(c, 0).unwrap_or_default();
    let mode = case_cells(c, 1).unwrap_or_default()[0];
    let tag = case_field(c, 2).unwrap_or_default();
    let mut s = port::Cells::new();
    nome::tokens::tokenize_in(&mut s, src.as_bytes(), mode, tag.as_bytes());
    let n = port::cells_len(&mut s);
    port::cells_push(out, n);
    for i in 0..n {
        let v = port::cells_at(&mut s, i);
        port::cells_push(out, v);
    }
}

/// `nome.display`'s enums onto THIS STAGE'S OWN CONTRACT — the Go half's
/// comment is the argument, and it is the argument because the first draft
/// wrote the enum into the bb script and got it wrong. D602.
fn outer_code(o: i32) -> i32 {
    use nome::display as dp;
    if o == dp::ot_block() { 0 }
    else if o == dp::ot_inline() { 1 }
    else if o == dp::ot_contents() { 2 }
    else if o == dp::ot_none() { 3 }
    else { -1 }
}

fn inner_code(i: i32) -> i32 {
    use nome::display as dp;
    if i == dp::it_flow() { 0 }
    else if i == dp::it_flow_root() { 1 }
    else if i == dp::it_none() { 2 }
    else if i == dp::it_table() { 3 }
    else if i == dp::it_flex() { 4 }
    else if i == dp::it_grid() { 5 }
    else { -1 }
}

fn anon_code(inner: i32) -> i32 {
    use nome::display as dp;
    if inner == dp::it_table() { 1 }
    else if inner == dp::it_table_row() { 2 }
    else if inner == dp::it_table_cell() { 3 }
    else if inner == dp::it_flow_root() { 4 }
    else { 0 }
}

/// One box and its subtree in pre-order. The Go half documents the record.
/// Whether this box is a CONTINUATION fragment -- one of several the same box
/// was broken into, and not the first.
fn split_on(boxes: &mut port::Cells, b: i32) -> bool {
    let sp = nome::boxtree::bx_at(boxes, b, nome::boxtree::bf_split());
    sp >= 0 && sp != b
}

fn box_record(d: &mut nome_api::Document, boxes: &mut port::Cells, kids: &mut port::Cells,
              b: i32, out: &mut port::Cells) -> i32 {
    if b < 0 {
        return 0;
    }
    // A PSEUDO-ELEMENT'S OWN NODE (D1235) reads as its sentinel, as the Go arm says.
    let raw = nome::boxtree::bx_at(boxes, b, nome::boxtree::bf_el());
    let el = nome::boxtree::bx_generated_el(&mut d.nodes, &mut d.text, raw);
    let inner = nome::boxtree::bx_at(boxes, b, nome::boxtree::bf_inner());
    let n = nome::boxtree::bx_at(boxes, b, nome::boxtree::bf_count());
    let mut cls = 2;
    let mut name = String::new();
    if el == nome::boxtree::bx_marker() {
        cls = 3;
    // A GENERATED BOX IS ITS OWN CLASS, two of them (D775), as the Go arm says
    // at more length: `anon[…]` where `before[…]` belongs reads as the grouping
    // pass's work rather than as the cascade's.
    // AND A CONTINUATION OF ONE IS TWO MORE (D781): a generated box may be
    // split, because an inline `::before` holding the element's descendants is
    // broken around a block like any other inline box.
    } else if el == nome::boxtree::bx_before() {
        cls = 5;
        if split_on(boxes, b) {
            cls = 7;
        }
    } else if el == nome::boxtree::bx_after() {
        cls = 6;
        if split_on(boxes, b) {
            cls = 8;
        }
    } else if el >= 0
        && nome::dom::node_at(&mut d.nodes, el, nome::dom::nf_kind())
            == nome::dom::nk_text()
    {
        cls = 1;
        name = d.child_text_of(el).split_whitespace().collect::<Vec<_>>().join("");
        // AND A TEXT BOX OF NOTHING BUT SPACE IS STILL A BOX (D749), as the Go
        // arm says: one space says so where the collapsed name cannot.
        if name.is_empty() && !d.child_text_of(el).is_empty() {
            name = " ".to_string();
        }
    } else if el >= 0 {
        cls = 0;
        name = d.tag_name(el);
        if split_on(boxes, b) {
            cls = 4;
        }
    }
    port::cells_push(out, cls);
    port::cells_push(out, anon_code(inner));
    port::cells_push(out, n);
    push_text(out, &name);
    let mut wrote = 1;
    for k in 0..n {
        let kid = nome::boxtree::bx_kid(boxes, kids, b, k);
        wrote += box_record(d, boxes, kids, kid, out);
    }
    wrote
}

/// One row of WPT's `dom/nodes/selectors.js`. The Go half documents the
/// layout and why this is a ROW and not a document.
fn selector_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let sel = case_field(c, 1).unwrap_or_default();
    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let mut slotof = port::Cells::new();
    let root = nome::tree::build(html.as_bytes(), &mut nodes, &mut attrs,
                                 &mut text, &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new());
    nome::slots::assign(&mut slotof, &mut nodes, &mut attrs, &mut text);

    let sb = sel.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    nome::csstokens::css_tokenize(&mut toks, &sb);
    let mut prog = port::Cells::new();
    if nome::selectors::parse_selector(&mut prog, &sb, &mut toks) < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    // THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
    // element child rather than the first — the Go half says why.
    let mut doc_el = -1;
    let mut k = nome::dom::first_child(&mut nodes, root);
    while k >= 0 {
        if nome::dom::node_at(&mut nodes, k, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            doc_el = k;
        }
        k = nome::dom::node_at(&mut nodes, k, nome::dom::nf_next());
    }
    let mut bounds = port::Cells::new();
    let mut reg = port::Cells::new();
    let mut ids: Vec<String> = Vec::new();
    let mut stack: Vec<i32> = vec![root];
    // AN EXPLICIT STACK AND NOT RECURSION, because a closure that calls
    // itself and borrows five arenas is a fight with the borrow checker that
    // says nothing about selectors. Pre-order is `push the children in
    // reverse`, which is the same order the Go half's recursion visits.
    while let Some(n) = stack.pop() {
        if nome::dom::node_at(&mut nodes, n, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            let m = nome::selectors::matches(&mut nodes, &mut attrs, &mut text,
                                             &sb, &mut toks, &mut prog,
                                             &mut bounds, n, doc_el,
                                             &mut slotof, &mut reg, -1);
            if m == 1 {
                let mut id = String::new();
                let mut a = nome::dom::node_at(&mut nodes, n, nome::dom::nf_attrs());
                while a >= 0 {
                    let na = nome::dom::attr_at(&mut attrs, a, nome::dom::af_name());
                    let ns = nome::dom::attr_at(&mut attrs, a, nome::dom::af_name_span());
                    let mut nm = String::new();
                    for i in na..na + ns {
                        if let Some(ch) = char::from_u32(port::cells_at(&mut text, i) as u32) {
                            nm.push(ch);
                        }
                    }
                    if nm == "id" {
                        let va = nome::dom::attr_at(&mut attrs, a, nome::dom::af_value());
                        let vs = nome::dom::attr_at(&mut attrs, a, nome::dom::af_value_span());
                        for i in va..va + vs {
                            if let Some(ch) = char::from_u32(port::cells_at(&mut text, i) as u32) {
                                id.push(ch);
                            }
                        }
                        break;
                    }
                    a = nome::dom::attr_at(&mut attrs, a, nome::dom::af_next());
                }
                if !id.is_empty() {
                    ids.push(id);
                }
            }
        }
        let mut kids: Vec<i32> = Vec::new();
        let mut ch = nome::dom::first_child(&mut nodes, n);
        while ch >= 0 {
            kids.push(ch);
            ch = nome::dom::node_at(&mut nodes, ch, nome::dom::nf_next());
        }
        for ch in kids.into_iter().rev() {
            stack.push(ch);
        }
    }
    port::cells_push(out, 1);
    port::cells_push(out, ids.len() as i32);
    for id in ids {
        push_text(out, &id);
    }
}

/// One of CSS Selectors 4 §17's worked examples: what a selector COUNTS. The
/// packing is undone here and not in the script — the Go half says why.
fn spec_row(out: &mut port::Cells, c: &mut port::Cells) {
    let sel = case_field(c, 0).unwrap_or_default();
    let sb = sel.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    nome::csstokens::css_tokenize(&mut toks, &sb);
    let mut prog = port::Cells::new();
    if nome::selectors::parse_selector(&mut prog, &sb, &mut toks) < 0 {
        for _ in 0..4 {
            port::cells_push(out, 0);
        }
        return;
    }
    let sp = nome::selectors::specificity(&mut prog, 0);
    port::cells_push(out, 1);
    port::cells_push(out, sp / 1048576);
    port::cells_push(out, (sp / 1024) % 1024);
    port::cells_push(out, sp % 1024);
}

/// One row of nome's OWN selector fixtures: a scoping root, a registry and a
/// detached subtree, which WPT's corpus cannot express. The Go half documents
/// the case layout and why the walk descends into shadow roots.
fn scoped_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let sel = case_field(c, 1).unwrap_or_default();
    let scope_id = case_field(c, 2).unwrap_or_default();
    let reg_spec = case_field(c, 3).unwrap_or_default();
    let detach_id = case_field(c, 4).unwrap_or_default();

    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let mut slotof = port::Cells::new();
    let root = nome::tree::build(html.as_bytes(), &mut nodes, &mut attrs,
                                 &mut text, &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new());
    nome::slots::assign(&mut slotof, &mut nodes, &mut attrs, &mut text);

    // EVERY ELEMENT ONCE, SHADOW ROOTS INCLUDED, gathered before anything is
    // asked: the walk and the matching both borrow the arenas, and gathering
    // first is what keeps them apart. The order is the Go half's recursion.
    let mut all: Vec<i32> = Vec::new();
    let mut stack: Vec<i32> = vec![root];
    while let Some(n) = stack.pop() {
        if nome::dom::node_at(&mut nodes, n, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            all.push(n);
        }
        let mut kids: Vec<i32> = Vec::new();
        let mut ch = nome::dom::first_child(&mut nodes, n);
        while ch >= 0 {
            kids.push(ch);
            ch = nome::dom::node_at(&mut nodes, ch, nome::dom::nf_next());
        }
        for k in kids.into_iter().rev() {
            stack.push(k);
        }
        let sh = nome::dom::node_at(&mut nodes, n, nome::dom::nf_shadow());
        if sh >= 0 {
            stack.push(sh);
        }
    }

    let mut ids_of: Vec<(i32, String)> = Vec::new();
    for n in all.iter() {
        let mut id = String::new();
        let mut a = nome::dom::node_at(&mut nodes, *n, nome::dom::nf_attrs());
        while a >= 0 {
            let na = nome::dom::attr_at(&mut attrs, a, nome::dom::af_name());
            let ns = nome::dom::attr_at(&mut attrs, a, nome::dom::af_name_span());
            let mut nm = String::new();
            for i in na..na + ns {
                if let Some(ch) = char::from_u32(port::cells_at(&mut text, i) as u32) {
                    nm.push(ch);
                }
            }
            if nm == "id" {
                let va = nome::dom::attr_at(&mut attrs, a, nome::dom::af_value());
                let vs = nome::dom::attr_at(&mut attrs, a, nome::dom::af_value_span());
                for i in va..va + vs {
                    if let Some(ch) = char::from_u32(port::cells_at(&mut text, i) as u32) {
                        id.push(ch);
                    }
                }
                break;
            }
            a = nome::dom::attr_at(&mut attrs, a, nome::dom::af_next());
        }
        ids_of.push((*n, id));
    }
    let by_id = |want: &str| -> i32 {
        for (n, id) in ids_of.iter() {
            if id == want {
                return *n;
            }
        }
        -1
    };

    let mut reg = port::Cells::new();
    build_registry(&mut reg, &mut text, &reg_spec);
    if !detach_id.is_empty() {
        let n = by_id(&detach_id);
        if n >= 0 {
            nome::dom::detach(&mut nodes, n);
        }
    }

    let sb = sel.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    nome::csstokens::css_tokenize(&mut toks, &sb);
    let mut prog = port::Cells::new();
    if nome::selectors::parse_selector(&mut prog, &sb, &mut toks) < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let mut scope = -1;
    if !scope_id.is_empty() {
        let host = by_id(&scope_id);
        if host >= 0 {
            scope = nome::dom::node_at(&mut nodes, host, nome::dom::nf_shadow());
        }
    }
    let mut doc_el = -1;
    let mut k = nome::dom::first_child(&mut nodes, root);
    while k >= 0 {
        if nome::dom::node_at(&mut nodes, k, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            doc_el = k;
        }
        k = nome::dom::node_at(&mut nodes, k, nome::dom::nf_next());
    }
    let mut bounds = port::Cells::new();
    let mut ids: Vec<String> = Vec::new();
    for (n, id) in ids_of.iter() {
        let m = nome::selectors::matches(&mut nodes, &mut attrs, &mut text,
                                         &sb, &mut toks, &mut prog,
                                         &mut bounds, *n, doc_el, &mut slotof,
                                         &mut reg, scope);
        if m == 1 && !id.is_empty() {
            ids.push(id.clone());
        }
    }
    port::cells_push(out, 1);
    port::cells_push(out, ids.len() as i32);
    for id in ids {
        push_text(out, &id);
    }
}

/// One row of `test/selectors/expand.json`: what the EXPANSION CONTEXT
/// (SPEC §2.0.2) answers about the document. The Go half documents the case
/// layout, why a root is NAMED, and why the id map is built before the detach.
fn expand_row(out: &mut port::Cells, c: &mut port::Cells) {
    let html = case_field(c, 0).unwrap_or_default();
    let kind = case_field(c, 1).unwrap_or_default();
    let from_id = case_field(c, 2).unwrap_or_default();
    let sel = case_field(c, 3).unwrap_or_default();
    let detach_id = case_field(c, 4).unwrap_or_default();

    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let mut slotof = port::Cells::new();
    let root = nome::tree::build(html.as_bytes(), &mut nodes, &mut attrs,
                                 &mut text, &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new());
    nome::slots::assign(&mut slotof, &mut nodes, &mut attrs, &mut text);

    // Every element once, shadow roots included, gathered BEFORE the detach.
    let mut all: Vec<i32> = Vec::new();
    let mut stack: Vec<i32> = vec![root];
    while let Some(n) = stack.pop() {
        if nome::dom::node_at(&mut nodes, n, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            all.push(n);
        }
        let mut kids: Vec<i32> = Vec::new();
        let mut ch = nome::dom::first_child(&mut nodes, n);
        while ch >= 0 {
            kids.push(ch);
            ch = nome::dom::node_at(&mut nodes, ch, nome::dom::nf_next());
        }
        for k in kids.into_iter().rev() {
            stack.push(k);
        }
        let sh = nome::dom::node_at(&mut nodes, n, nome::dom::nf_shadow());
        if sh >= 0 {
            stack.push(sh);
        }
    }
    let read_id = |nodes: &mut port::Cells, attrs: &mut port::Cells,
                   text: &mut port::Cells, n: i32| -> String {
        if n < 0 {
            return String::new();
        }
        let mut a = nome::dom::node_at(nodes, n, nome::dom::nf_attrs());
        while a >= 0 {
            let na = nome::dom::attr_at(attrs, a, nome::dom::af_name());
            let ns = nome::dom::attr_at(attrs, a, nome::dom::af_name_span());
            let mut nm = String::new();
            for i in na..na + ns {
                if let Some(ch) = char::from_u32(port::cells_at(text, i) as u32) {
                    nm.push(ch);
                }
            }
            if nm == "id" {
                let va = nome::dom::attr_at(attrs, a, nome::dom::af_value());
                let vs = nome::dom::attr_at(attrs, a, nome::dom::af_value_span());
                let mut id = String::new();
                for i in va..va + vs {
                    if let Some(ch) = char::from_u32(port::cells_at(text, i) as u32) {
                        id.push(ch);
                    }
                }
                return id;
            }
            a = nome::dom::attr_at(attrs, a, nome::dom::af_next());
        }
        String::new()
    };
    let mut by_id: Vec<(String, i32)> = Vec::new();
    for n in all.iter() {
        let id = read_id(&mut nodes, &mut attrs, &mut text, *n);
        if !id.is_empty() && !by_id.iter().any(|(k, _)| k == &id) {
            by_id.push((id, *n));
        }
    }
    let find = |want: &str| -> i32 {
        for (k, n) in by_id.iter() {
            if k == want {
                return *n;
            }
        }
        -1
    };
    if !detach_id.is_empty() {
        let n = find(&detach_id);
        if n >= 0 {
            nome::dom::detach(&mut nodes, n);
        }
    }
    let el = find(&from_id);
    if el < 0 {
        port::cells_push(out, 0);
        port::cells_push(out, 0);
        return;
    }
    let mut doc_el = -1;
    let mut k = nome::dom::first_child(&mut nodes, root);
    while k >= 0 {
        if nome::dom::node_at(&mut nodes, k, nome::dom::nf_kind())
            == nome::dom::nk_element() {
            doc_el = k;
        }
        k = nome::dom::node_at(&mut nodes, k, nome::dom::nf_next());
    }
    let mut reg = port::Cells::new();
    let mut list = port::Cells::new();
    let mut named: Option<Vec<String>> = None;
    match kind.as_str() {
        "children" => { nome::expand::children(&mut list, &mut nodes, el); }
        "ancestors" => { nome::expand::ancestors(&mut list, &mut nodes, el); }
        "root" => {
            let n = nome::expand::root_of(&mut nodes, el);
            let k = nome::dom::node_at(&mut nodes, n, nome::dom::nf_kind());
            if k == nome::dom::nk_document() {
                named = Some(vec!["document".to_string()]);
            } else if k == nome::dom::nk_shadow() {
                let host = nome::dom::node_at(&mut nodes, n, nome::dom::nf_parent());
                let id = read_id(&mut nodes, &mut attrs, &mut text, host);
                named = Some(vec![format!("shadow:{}", id)]);
            } else {
                let id = read_id(&mut nodes, &mut attrs, &mut text, n);
                named = Some(if id.is_empty() { vec![] } else { vec![id] });
            }
        }
        "live" => {
            let ok = nome::expand::live(&mut nodes, el, root) == 1;
            named = Some(if ok { vec![from_id.clone()] } else { vec![] });
        }
        "closest" | "query" => {
            let sb = sel.as_bytes().to_vec();
            let mut toks = port::Cells::new();
            nome::csstokens::css_tokenize(&mut toks, &sb);
            let mut prog = port::Cells::new();
            if nome::selectors::parse_selector(&mut prog, &sb, &mut toks) < 0 {
                port::cells_push(out, 0);
                port::cells_push(out, 0);
                return;
            }
            let mut bounds = port::Cells::new();
            if kind == "closest" {
                let n = nome::expand::closest(&mut nodes, &mut attrs, &mut text,
                                              &sb, &mut toks, &mut prog,
                                              &mut bounds, el, doc_el,
                                              &mut slotof, &mut reg, -1);
                let id = read_id(&mut nodes, &mut attrs, &mut text, n);
                named = Some(if n < 0 || id.is_empty() { vec![] } else { vec![id] });
            } else {
                nome::expand::query(&mut list, &mut nodes, &mut attrs, &mut text,
                                    &sb, &mut toks, &mut prog, &mut bounds, el,
                                    doc_el, &mut slotof, &mut reg, -1);
            }
        }
        _ => {
            port::cells_push(out, 0);
            port::cells_push(out, 0);
            return;
        }
    }
    let ids = match named {
        Some(v) => v,
        None => {
            let mut v: Vec<String> = Vec::new();
            for i in 0..port::cells_len(&mut list) {
                let n = port::cells_at(&mut list, i);
                let id = read_id(&mut nodes, &mut attrs, &mut text, n);
                if !id.is_empty() {
                    v.push(id);
                }
            }
            v
        }
    };
    port::cells_push(out, 1);
    port::cells_push(out, ids.len() as i32);
    for id in ids {
        push_text(out, &id);
    }
}

/// D1462's knobs (see the Go driver), or `None`.
fn packs_from_env(log: std::rc::Rc<std::cell::RefCell<Vec<String>>>) -> Option<std::rc::Rc<nome_api::packs::Packs>> {
    use nome_api::packs::*;
    let mode = match std::env::var("NOME_PACK_MODE").as_deref() {
        Ok("never") => Mode::Never, Ok("cache") => Mode::Cache, Ok("auto") => Mode::Auto, _ => return None,
    };
    let cache = std::env::var("NOME_PACK_CACHE").ok().filter(|c| !c.is_empty()).map(std::path::PathBuf::from);
    let mut p = Packs::new().mode(mode).fetcher(http_fetcher()).cache_dir(cache)
        .required(std::env::var("NOME_PACK_REQUIRED").as_deref() == Ok("1"))
        .cache_limit(std::env::var("NOME_PACK_CACHE_LIMIT").ok().and_then(|l| l.parse().ok()).unwrap_or(0));
    if let Ok(m) = std::env::var("NOME_PACK_MIRRORS") {
        if !m.is_empty() { let list: Vec<&str> = m.split(',').collect(); p = p.mirrors(&list, true); }
    }
    if let Ok(c) = std::env::var("NOME_PACK_CATALOGUE") {
        if !c.is_empty() { p = p.catalogue(std::fs::read(&c).unwrap_or_else(|e| die(&format!("{}", e)))); }
    }
    let hook = std::env::var("NOME_PACK_HOOK").unwrap_or_default();
    if !hook.is_empty() && hook != "none" {
        let l = log.clone();
        p = p.on_pack_needed(move |r: &PackRequest| {
            l.borrow_mut().push(format!("hook {} {} {} {} {} {} {} {}", r.pack, r.kind, r.tag, r.want, r.bytes, r.licence, r.redistributable, r.urls.len()));
            match hook.as_str() {
                "fetch" => PackDecision::Fetch,
                "decline" => PackDecision::Decline,
                h if h.starts_with("provide:") => PackDecision::Provide(std::fs::read(format!("{}/{}", &h[8..], r.sha256)).unwrap_or_default()),
                // D1488: the same file as a PackSource: a size and reads by offset.
                h if h.starts_with("source:") => {
                    struct FileSource(std::fs::File, u64);
                    impl PackSource for FileSource {
                        fn size(&self) -> u64 { self.1 }
                        fn read_at(&self, offset: u64, buf: &mut [u8]) -> std::io::Result<usize> {
                            use std::os::unix::fs::FileExt;
                            self.0.read_at(buf, offset)
                        }
                    }
                    match std::fs::File::open(format!("{}/{}", &h[7..], r.sha256)) {
                        Ok(f) => { let n = f.metadata().map(|m| m.len()).unwrap_or(0); PackDecision::ProvideSource(Box::new(FileSource(f, n))) }
                        Err(_) => PackDecision::ProvideSource(Box::new(Vec::new())),
                    }
                }
                _ => PackDecision::Defer,
            }
        });
    }
    let l = log.clone();
    p = p.on_pack_status(move |s: &PackStatus| l.borrow_mut().push(format!("status {} {} {}", s.pack, s.state.name(), s.source)));
    let l = log.clone();
    p = p.on_pack_event(move |e: &PackEvent| {
        if e.kind != PackEventKind::Progress { l.borrow_mut().push(format!("event {} {} {}", e.kind as i32, e.pack, e.mirror)); }
        false
    });
    Some(std::rc::Rc::new(p))
}

// A THIRD-PARTY FRONT END (D1467): the Go half's `replayTree` has the rest.
fn replay_tree(src: &str) -> nome_api::TreeBuilder {
    use nome::dom as d;
    let mut nodes = port::Cells::new();
    let mut attrs = port::Cells::new();
    let mut text = port::Cells::new();
    let doc = nome::tree::build(src.as_bytes(), &mut nodes, &mut attrs, &mut text,
                                &mut port::Cells::new(), &mut port::Cells::new(),
                                &mut port::Cells::new(), &mut port::Cells::new());
    let el_ns = [nome_api::NAMESPACE_HTML, nome_api::NAMESPACE_MATHML, nome_api::NAMESPACE_SVG, ""];
    let attr_ns = ["", nome_api::NAMESPACE_XLINK, nome_api::NAMESPACE_XML, nome_api::NAMESPACE_XMLNS];
    let mut t = nome_api::TreeBuilder::new(false);
    fn s(text: &port::Cells, at: i32, n: i32) -> String {
        (0..n).map(|i| char::from_u32(port::cells_at(text, at + i) as u32).unwrap_or('\u{fffd}')).collect()
    }
    fn walk(nodes: &mut port::Cells, attrs: &mut port::Cells, text: &port::Cells, t: &mut nome_api::TreeBuilder,
            el_ns: &[&str; 4], attr_ns: &[&str; 4], from: i32, to: i32) {
        let mut c = nome::dom::first_child(nodes, from);
        while c >= 0 {
            let at = nome::dom::node_at(nodes, c, nome::dom::nf_start());
            let n = nome::dom::node_at(nodes, c, nome::dom::nf_span());
            let kind = nome::dom::node_at(nodes, c, nome::dom::nf_kind());
            let made = if kind == nome::dom::nk_element() {
                let ns = nome::dom::node_at(nodes, c, nome::dom::nf_ns()) as usize;
                let el = t.element(el_ns[ns], &s(text, at, n)).unwrap_or_else(|e| die(&e.to_string()));
                let mut a = nome::dom::node_at(nodes, c, nome::dom::nf_attrs());
                while a >= 0 {
                    let ans = nome::dom::attr_at(attrs, a, nome::dom::af_ns()) as usize;
                    let name = s(text, nome::dom::attr_at(attrs, a, nome::dom::af_name()), nome::dom::attr_at(attrs, a, nome::dom::af_name_span()));
                    let value = s(text, nome::dom::attr_at(attrs, a, nome::dom::af_value()), nome::dom::attr_at(attrs, a, nome::dom::af_value_span()));
                    t.attr(el, attr_ns[ans], &name, &value).unwrap_or_else(|e| die(&e.to_string()));
                    a = nome::dom::attr_at(attrs, a, nome::dom::af_next());
                }
                el
            } else if kind == nome::dom::nk_text() {
                t.text(&s(text, at, n))
            } else if kind == nome::dom::nk_comment() {
                t.comment(&s(text, at, n))
            } else if kind == nome::dom::nk_pi() {
                let data = s(text, nome::dom::node_at(nodes, c, nome::dom::nf_data()), nome::dom::node_at(nodes, c, nome::dom::nf_data_span()));
                t.processing_instruction(&s(text, at, n), &data).unwrap_or_else(|e| die(&e.to_string()))
            } else if kind == nome::dom::nk_doctype() {
                let ps = nome::dom::node_at(nodes, c, nome::dom::nf_public_span());
                let ss = nome::dom::node_at(nodes, c, nome::dom::nf_system_span());
                let p = if ps > 0 { s(text, nome::dom::node_at(nodes, c, nome::dom::nf_public()), ps) } else { String::new() };
                let y = if ss > 0 { s(text, nome::dom::node_at(nodes, c, nome::dom::nf_system()), ss) } else { String::new() };
                t.doctype(&s(text, at, n), &p, &y)
            } else {
                -1
            };
            if made >= 0 {
                t.append(to, made).unwrap_or_else(|e| die(&e.to_string()));
                if kind == nome::dom::nk_element() {
                    let frag = nome::dom::node_at(nodes, c, nome::dom::nf_shadow());
                    if frag >= 0 && nome::dom::node_at(nodes, frag, nome::dom::nf_kind()) == nome::dom::nk_fragment() {
                        walk(nodes, attrs, text, t, el_ns, attr_ns, frag, made);
                    }
                    walk(nodes, attrs, text, t, el_ns, attr_ns, c, made);
                }
            }
            c = nome::dom::node_at(nodes, c, nome::dom::nf_next());
        }
    }
    let _ = d::nk_document;
    let root = t.document();
    walk(&mut nodes, &mut attrs, &text, &mut t, &el_ns, &attr_ns, doc, root);
    t
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}

/// A render's file as its length and then its bytes. STREAMED (D1230), as the
/// Go half says.
fn write_pdf(pdf: &[u8]) {
    use std::io::Write;
    let stdout = std::io::stdout();
    let mut w = std::io::BufWriter::with_capacity(1 << 16, stdout.lock());
    write!(w, "{}", pdf.len()).unwrap();
    for c in pdf {
        write!(w, " {}", c).unwrap();
    }
    w.flush().unwrap();
}

/// NOME_EXPANDERS' lines registered (BG2b, D1660), the Go driver's
/// `withExpanders`: per tag, in the order the file first names it, a shadow
/// root, a children replacement, or an `ask` (`ctx.expand` of the first
/// element with a tag).
fn with_expanders(cfg: &mut nome_api::Config, path: &str) {
    let text = std::fs::read_to_string(path).unwrap_or_else(|e| die(&format!("{}", e)));
    let mut tags: Vec<String> = Vec::new();
    let mut parts: std::collections::HashMap<String, Vec<(String, String)>> = Default::default();
    for line in text.split('\n') {
        let f: Vec<&str> = line.trim().splitn(3, ' ').collect();
        if f.len() < 2 { continue; }
        if !parts.contains_key(f[0]) { tags.push(f[0].to_string()); }
        let body = if f.len() > 2 { f[2].to_string() } else { String::new() };
        parts.entry(f[0].to_string()).or_default().push((f[1].to_string(), body));
    }
    for tag in tags {
        let ps = parts.remove(&tag).unwrap();
        cfg.expander(&tag, move |ctx: &mut nome_api::Context| {
            let mut a = nome_api::Answer::default();
            for (kind, body) in ps.iter() {
                match kind.as_str() {
                    "shadow" => a.shadow = body.clone(),
                    "children" => a.children = body.clone(),
                    "ask" => {
                        let els = ctx.document().elements();
                        for el in els {
                            if ctx.document().tag_name(el) == *body {
                                ctx.expand(el);
                                break;
                            }
                        }
                    }
                    _ => {}
                }
            }
            a
        }, None);
    }
}

// VT6: THE TEST-PATTERN DECODER, driver.go's testDecoder byte for byte (its
// comment has the format): a MediaDecoder with no codec, so `bb vt` checks
// media pictures byte for byte on every host. Every number is an integer.
struct TestDecoder;

struct TestMedia { w: i64, h: i64, fps_n: i64, fps_d: i64, frames: i64, audio: bool, fail_frame: i64 }

impl nome_api::MediaDecoder for TestDecoder {
    fn name(&self) -> String { "test".into() }
    fn capabilities(&self) -> Vec<String> { vec!["video".into()] }
    fn open(&self, blob: &[u8], url: &str) -> Result<Box<dyn nome_api::MediaSession>, String> {
        let text = String::from_utf8_lossy(blob);
        let lines: Vec<&str> = text.split('\n').collect();
        if lines.is_empty() || lines[0].trim() != "nome-test-media 1" {
            return Err(format!("{} is not test media", url));
        }
        let mut m = TestMedia { w: 0, h: 0, fps_n: 10, fps_d: 1, frames: 0, audio: false, fail_frame: -1 };
        let int = |s: &str| s.parse::<i64>().unwrap_or(0);
        for l in &lines[1..] {
            let f: Vec<&str> = l.split_whitespace().collect();
            if f.len() < 2 { continue; }
            match f[0] {
                "size" => {
                    let (w, h) = f[1].split_once('x').unwrap_or((f[1], ""));
                    m.w = int(w);
                    m.h = int(h);
                }
                "fps" => {
                    let (n, d) = match f[1].split_once('/') { Some((n, d)) => (n, Some(d)), None => (f[1], None) };
                    m.fps_n = int(n);
                    m.fps_d = d.map_or(1, int);
                }
                "frames" => m.frames = int(f[1]),
                "audio" => m.audio = f[1] == "1",
                "fail" => {
                    if f[1] == "open" { return Err("the test media says it cannot be opened".into()); }
                    if f[1] == "frame" && f.len() > 2 { m.fail_frame = int(f[2]); }
                }
                _ => {}
            }
        }
        if m.w <= 0 || m.h <= 0 || m.fps_n <= 0 || m.fps_d <= 0 || m.frames <= 0 {
            return Err(format!("{} lacks a size, fps or frames", url));
        }
        Ok(Box::new(m))
    }
}

/// An exact `N/Ds` or decimal `2.5s` time as num/den.
fn test_ratio(t: &str) -> (i64, i64) {
    let t = t.strip_suffix('s').unwrap_or(t);
    if let Some((n, d)) = t.split_once('/') {
        return (n.parse().unwrap_or(0), d.parse().unwrap_or(0));
    }
    let (whole, frac) = t.split_once('.').unwrap_or((t, ""));
    let mut den = 1i64;
    for _ in frac.chars() { den *= 10; }
    (format!("{}{}", whole, frac).parse().unwrap_or(0), den)
}

impl nome_api::MediaSession for TestMedia {
    fn info(&self) -> nome_api::MediaInfo {
        let d = nome_api::Time::parse(&format!("{}/{}s", self.frames * self.fps_d, self.fps_n)).unwrap_or_else(|e| die(&e.to_string()));
        nome_api::MediaInfo { duration: Some(d), width: self.w as u32, height: self.h as u32,
            fps: format!("{}/{}", self.fps_n, self.fps_d), has_audio: self.audio, ..Default::default() }
    }
    fn frame(&mut self, req: &nome_api::MediaRequest) -> Result<nome_api::MediaFrame, String> {
        let (tn, td) = test_ratio(req.time.as_str());
        let mut n = tn * self.fps_n / (td * self.fps_d);
        if n < 0 { n = 0; }
        if n >= self.frames { n = self.frames - 1; }
        if self.fail_frame >= 0 && n >= self.fail_frame {
            return Err(format!("the test media says frame {} cannot be decoded", n));
        }
        let (mut w, mut h) = (req.width as i64, req.height as i64);
        if w <= 0 || h <= 0 { w = self.w; h = self.h; }
        let mut px = vec![0u8; (w * h * 4) as usize];
        let bar = n * self.w / self.frames;
        for y in 0..h {
            for x in 0..w {
                let (xx, yy) = (x * self.w / w, y * self.h / h);
                let i = ((y * w + x) * 4) as usize;
                let (mut r, mut g, mut b) = ((n * 37 % 256) as u8, (xx * 255 / (self.w - 1).max(1)) as u8, (yy * 255 / (self.h - 1).max(1)) as u8);
                if xx >= bar && xx < bar + (self.w / 16).max(1) { r = 255; g = 255; b = 255; }
                px[i] = r; px[i + 1] = g; px[i + 2] = b; px[i + 3] = 255;
            }
        }
        let pts = nome_api::Time::parse(&format!("{}/{}s", n * self.fps_d, self.fps_n)).unwrap_or_else(|e| die(&e.to_string()));
        Ok(nome_api::MediaFrame { time: pts, width: w as u32, height: h as u32, format: "rgba8".into(), pixels: Some(px) })
    }
}
