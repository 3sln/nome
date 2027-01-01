//! Command-line I/O over the stock engine and resolvers. All document and
//! admission policy remains in Kin; this adapter only maps argv to Config,
//! and manages the pinned language resources the library itself never
//! fetches (`store`, B15).
mod store;
mod rows;
mod exec;
mod expander;
mod json;
mod sequence;
mod decoder;
mod encoder;
use nome::{Config, Engine, Medium, resources, migrate_prince, packs, compiler_for, ErrorKind};

/// An engine error as the CLI prints it: its sentence (D1484; `main` adds `nome: `).
fn said(e: nome::Error) -> String { e.message().to_string() }
use std::{env, fs, path::PathBuf};
use store::{Kind, Store};
const VERSION: &str = "0.0.0-dev";
const USAGE: &str = "nome input.html|input.xhtml -o out.pdf|out.png|out.svg [--format pdf|png|svg] [--input-format html|xhtml] [--setting NAME=VALUE] [--impose booklet|nup=N|none] [--limit NAME=INTEGER] [--root DIR] [--allow-host HOST] [--attach FILE[,RELATIONSHIP[,MIME[,DESCRIPTION]]]] [--output-intent PROFILE.icc] [--press-profile PROFILE.icc|.zip] [--hyphenation TAG=PATH[:FORMAT]] [--segmentation TAG=PATH] [--font-pack NAME[=PATH]] [--pack NAME|PATH] [--offline] [--accept-licences] [--fetch-fonts] [--require-packs] [--cache-limit BYTES] [--mirror URL] [--lockfile PATH] [--catalogue PATH] [--prince-compat] [--threads N] [--raster-backend auto|vello-cpu|vello-gpu|builtin|builtin-tape] [--raster-threads N] [--raster-report] [--lazy-report] [--generator TAG=file:PATH|-|exec:[\"PROGRAM\",\"ARG\",...] [--rows-format csv|jsonl|arrow] [--row-template FILE] [--frame FILE]]... [--expander TAG=exec:[\"PROGRAM\",\"ARG\",...]]...\n       nome resources list|fetch|verify|pin|prune [ID|TAG...] [--all] [--offline] [--mirror URL] [--lockfile PATH] [--catalogue PATH]\n       nome input.html --timeline T.json --at TIME [--size WxH] -o frame.png|frame.svg|frame.pdf\n       nome input.html --timeline T.json -o out.gif|out.apng|frames/%05d.png|out.mp4 [--fps RATE] [--range A..B] [--size WxH|--output-scale S] [--quality thumbnail|draft|preview|review|master] [--encoder ffmpeg|exec:[\"PROGRAM\",\"ARG\",...,\"{audio}\",...]] [--decoder ffmpeg|exec:[\"PROGRAM\",\"{input}\",...]]\n       nome timeline check T.json [--html DOC.html [--root DIR] [--decoder ...] [--json]] | fmt T.json [-w]\n       nome migrate --from prince input.css [-o output.css]";
const RESOURCES_USAGE: &str = "nome resources list                 the catalogue, what is cached and what is locked
nome resources fetch ID|TAG|PACK... download into the cache (a pack: its members; none named: the lockfile's; --all: every entry)
nome resources verify [ID|TAG...]   re-check cached files' size and SHA-256, and that locked ones are cached
nome resources pin ID|TAG|PACK...   lock exactly these resources (a pack: its members) in ./nome-resources.lock (or --lockfile)
nome resources prune [--all]        delete cached files no catalogue entry or lock names (--all: not locked), and their memos
nome resources prune --max-bytes N  instead delete the least recently used files until the cache fits in N bytes (the runtime's --cache-limit choice), whatever names them
options: --offline (never use the network), --mirror URL (after the catalogue's URLs; a base, asked as BASE/sha256/HEX, or a template with {sha}, {id}, {name}), --lockfile PATH, --catalogue PATH
cache: NOME_CACHE_DIR, else $XDG_CACHE_HOME/nome, ~/Library/Caches/nome (macOS), %LOCALAPPDATA%\\nome\\cache (Windows), ~/.cache/nome";

/// `--hyphenation TAG=PATH[:FORMAT]`; the format defaults to the file's
/// extension (`.tex`, `.pat`/`.pat.txt`, `.dic`).
fn hyphenation_arg(value: &str) -> Result<(String, PathBuf, String), String> {
    let (tag, rest) = value.split_once('=').ok_or("--hyphenation requires TAG=PATH[:FORMAT]")?;
    let (path, format) = match rest.rsplit_once(':') {
        Some((p, f)) if ["tex", "pat", "dic"].contains(&f) => (p.to_string(), f.to_string()),
        _ => {
            let lower = rest.to_ascii_lowercase();
            let f = if lower.ends_with(".tex") { "tex" } else if lower.ends_with(".dic") { "dic" }
                else if lower.ends_with(".pat") || lower.ends_with(".pat.txt") { "pat" }
                else { return Err(format!("--hyphenation {value}: name the format, TAG=PATH:tex|pat|dic")); };
            (rest.to_string(), f.to_string())
        }
    };
    Ok((tag.to_string(), PathBuf::from(path), format))
}

/// Registers one catalogued resource's bytes for its tags (B15).
fn register(cfg: &mut Config, kind: &Kind, id: &str, tags: &[String], format: &str, data: &[u8]) -> Result<(), String> {
    for tag in tags {
        match kind {
            Kind::Hyphenation => cfg.hyphenation(tag, format, data).map_err(|e| format!("{id}: {e}"))?,
            Kind::Segmentation => cfg.segmentation(tag, format, data).map_err(|e| format!("{id}: {e}"))?,
            Kind::Font => cfg.font_pack(tag, data.to_vec()).map_err(|e| format!("{id}: {e}"))?,
            Kind::Pack => return Err(format!("{id}: a pack is registered by its members")),
        }
    }
    Ok(())
}

/// Engine::render's three stages, so the projection's warnings can be read:
/// the bytes, the missing-glyph warning and the missing-dictionary tags --
/// hyphenation's, then segmentation's -- and the Prince compatibility
/// warning (B26), a line per name.
/// With `packs` (D1462), what the projection's warnings need is answered
/// and registered on `cfg` first; the count says whether to render again.
/// THE INPUT AND ITS COMPILER (D1467, D1468): HTML text through `expand` (the
/// HTML compiler and `expand_tree`), or XHTML bytes through the XHTML
/// compiler and `expand_tree`. An XHTML input was compiled once before the
/// first render to report its errors, so compiling it again cannot fail.
enum Input { Html(String), Xhtml(Vec<u8>) }

type Rendered = (bool, Option<String>, (String, String), String, usize, String);

/// Where the file is written while it is made (BG1a, D1623): beside the
/// output, renamed onto it once the render has succeeded, so a failed render
/// leaves no partial file where the output belongs.
fn part_path(output: &std::path::Path) -> PathBuf {
    let mut name = output.file_name().map(|n| n.to_os_string()).unwrap_or_default();
    name.push(".part");
    output.with_file_name(name)
}

/// Renders once; the file, when one is emitted, goes straight to `part`
/// through `Engine::emit_to` (BG1a) and is never held whole in memory.
fn render_once(cfg: &mut Config, source: &Input, packs: Option<&packs::Packs>, part: &std::path::Path, window: bool, eager: bool) -> Result<Rendered, String> {
    let engine = Engine::new(cfg);
    if let Input::Html(s) = source {
        // EW2 (D1885): an eager ledger above `eager-window-pages` renders a
        // page window at a time, as `Engine::render` does (D1876), with the
        // staged path's missing-glyph warning joined over its windows. Where
        // the windows cannot answer as the whole render would -- or the
        // document is not windowed -- the part file is discarded and the
        // staged render below is the one the CLI always made.
        if eager {
            let file = fs::File::create(part).map_err(|e| format!("{}: {e}", part.display()))?;
            let mut w = std::io::BufWriter::with_capacity(1 << 20, file);
            let medium = Medium { inline: 794*64, first_room: 1123*64, next_room: 1123*64, mode: 0, dir: 0 };
            match engine.try_render_eager(&mut w, s, medium, packs.is_some()).map_err(said) {
                Ok(Some((count, words))) => {
                    std::io::Write::flush(&mut w).map_err(|e| format!("{}: {e}", part.display()))?;
                    let glyphs = if count > 0 {
                        Some(format!("nome: warning: missing-glyphs: {} character(s) no font has: {}", count, words))
                    } else { None };
                    return Ok((true, glyphs, Default::default(), String::new(), 0, String::new()));
                }
                result => { drop(w); let _ = fs::remove_file(part); result?; }
            }
        }
        if window {
            let file = fs::File::create(part).map_err(|e| format!("{}: {e}", part.display()))?;
            let mut w = std::io::BufWriter::with_capacity(1 << 20, file);
            let medium = Medium { inline: 794*64, first_room: 1123*64, next_room: 1123*64, mode: 0, dir: 0 };
            match engine.try_render_windows(&mut w, s, medium).map_err(said) {
                Ok(true) => {
                    std::io::Write::flush(&mut w).map_err(|e| format!("{}: {e}", part.display()))?;
                    return Ok((true, None, Default::default(), String::new(), 0, String::new()));
                }
                result => { drop(w); let _ = fs::remove_file(part); result?; }
            }
        }
    }
    let mut doc = match source {
        Input::Html(s) => engine.expand(s),
        Input::Xhtml(b) => engine.expand_tree(engine.compile(&*compiler_for("application/xhtml+xml")
            .expect("checked before the first render"), b).map_err(said)?),
    }.map_err(said)?;
    doc.resolve(&engine).map_err(said)?;
    // D1911: the CLI reads nothing of the document after its emission, so it
    // is `render`'s own (`own_as_render`): the cascade's working arenas go
    // back once the box tree is built and the projection writes its pages in
    // batches, as `render_to`'s do. The staged stages stay for what only
    // they answer here: the warnings and `--lazy-report` read before the
    // emit, and a pack answer that renders again instead of emitting.
    doc.own_as_render();
    // BG2a (D1642): which expanded shadow hosts could be laid out lazily, and why
    // each other one goes eager -- printed with `--lazy-report`.
    let lazy = doc.lazy_eligibility(&engine);
    let mut projection = engine.project(&mut doc, Medium {
        inline: 794*64, first_room: 1123*64, next_room: 1123*64, mode: 0, dir: 0,
    }).map_err(said)?;
    let glyphs = if projection.missing_glyphs() > 0 {
        Some(format!("nome: warning: missing-glyphs: {} character(s) no font has: {}",
            projection.missing_glyphs(), projection.missing_glyph_text()))
    } else { None };
    let missing = (projection.missing_hyphenation(), projection.missing_segmentation());
    let prince = projection.prince_compat();
    let answered = match packs { Some(p) => p.answer(cfg, &projection).map_err(said)?, None => 0 };
    // D1488: a render something was registered for is rendered again, so
    // this one is not emitted -- an emit could refuse what the registration
    // answered (a press profile for a CMYK job).
    if answered > 0 { return Ok((false, glyphs, missing, prince, answered, lazy)); }
    let file = fs::File::create(part).map_err(|e| format!("{}: {e}", part.display()))?;
    let mut w = std::io::BufWriter::with_capacity(1 << 20, file);
    let emitted = engine.emit_to(&mut w, &mut projection, &mut doc).map_err(said)
        .and_then(|_| std::io::Write::flush(&mut w).map_err(|e| format!("{}: {e}", part.display())));
    if let Err(e) = emitted {
        drop(w);
        let _ = fs::remove_file(part);
        return Err(e);
    }
    Ok((true, glyphs, missing, prince, answered, lazy))
}

/// The CLI's pack policy (D1462, B15): what nome may redistribute is
/// fetched; a copyleft-only resource (`fetch-only`: GPL, LGPL) is the
/// user's choice -- fetched with `--accept-licences`, asked about on a
/// terminal, declined otherwise -- and its licence and URL are shown either
/// way. Font packs are fetched only with `--fetch-fonts` (a cached one is
/// used). Downloads and cache repairs are reported on standard error.
fn cli_packs(offline: bool, accept: bool, fonts: bool, catalogue: Option<Vec<u8>>, root: PathBuf, mirrors: &[String], limit: u64,
             press: Option<Vec<u8>>) -> packs::Packs {
    use packs::*;
    use std::cell::RefCell;
    let mut p = Packs::new().mode(if offline { Mode::Cache } else { Mode::Auto }).fetcher(http_fetcher()).cache_dir(Some(root))
        .cache_limit(limit);
    if !mirrors.is_empty() { p = p.mirrors(&mirrors.iter().map(String::as_str).collect::<Vec<_>>(), false); }
    if let Some(c) = catalogue { p = p.catalogue(c); }
    p = p.on_pack_needed(move |r: &PackRequest| {
        if r.kind == "font" && !fonts { return PackDecision::Decline; }
        // D1488: `--press-profile FILE`, the profile the user downloaded (a
        // plain `.icc`/`.icm` or the publisher's `.zip`), checked by the
        // library against the pack's pins like any other bytes.
        if r.kind == "icc" { if let Some(b) = &press { return PackDecision::Provide(b.clone()); } }
        if r.redistributable || accept { return PackDecision::Fetch; }
        let url = r.urls.first().cloned().unwrap_or_default();
        eprintln!("nome: {} ({} {}, {} bytes) is {}, which nome does not redistribute: {}", r.pack, r.kind, r.tag, r.bytes, r.licence, url);
        use std::io::IsTerminal;
        if std::io::stdin().is_terminal() && std::io::stderr().is_terminal() {
            eprint!("nome: fetch it into your cache under that licence? [y/N] ");
            let mut answer = String::new();
            let _ = std::io::stdin().read_line(&mut answer);
            if matches!(answer.trim(), "y" | "Y" | "yes" | "Yes") { return PackDecision::Fetch; }
        }
        PackDecision::Decline
    });
    let checking: RefCell<Option<String>> = RefCell::new(None);
    p = p.on_pack_status(move |s: &PackStatus| {
        let mut c = checking.borrow_mut();
        if let Some(pack) = c.take() {
            if pack == s.pack && !(s.state == PackState::Ready && s.source == "cache") {
                eprintln!("nome: warning: removed corrupt cache file for {pack}");
            }
        }
        if s.state == PackState::Verifying && s.source == "cache" { *c = Some(s.pack.clone()); }
    });
    p.on_pack_event(|e: &PackEvent| {
        match e.kind {
            PackEventKind::Done => eprintln!("nome: fetched {} ({} bytes) from {}", e.pack, e.done, e.mirror),
            PackEventKind::Failed => eprintln!("nome: warning: {}: {}", e.pack, e.message),
            _ => {}
        }
        false
    })
}

/// `nome migrate --from prince input.css [-o output.css]` (B26, SPEC 12.4):
/// the `prince-compat` rewrite as a file. The rewrite is kin's
/// (`nome.prince`, through `nome::migrate_prince`); this only reads, writes
/// and reports. The sheet goes to `-o` or standard output; what was not
/// mapped and the job settings to use go to standard error.
const MIGRATE_USAGE: &str = "nome migrate --from prince input.css [-o output.css]";
/// One frame of a scene (VT1): `--at TIME` of the timeline `--timeline`
/// names, else of the document's own; `--size WxH` the frame's pixels (the
/// `output-scale` setting: layout stays at the scene's size). The -o
/// extension names the format (D2007): .png, .svg, else PDF.
fn render_frame(cfg: &Config, source: &Input, timeline: Option<PathBuf>, at: Option<String>,
                size: Option<String>, output: &std::path::Path) -> Result<(), String> {
    let at = at.ok_or("a scene frame needs --at TIME")?;
    let Input::Html(html) = source else { return Err("--at renders an HTML document's frame".into()) };
    let text = match &timeline {
        Some(p) => Some(fs::read_to_string(p).map_err(|e| format!("{}: {e}", p.display()))?),
        None => None,
    };
    let engine = Engine::new(cfg);
    let scene = engine.scene(html, text.as_deref()).map_err(said)?;
    for d in scene.diagnostics() {
        if d.severity != "error" { eprintln!("nome: {}: {}: {}", d.severity, d.name, d.message); }
    }
    let t = nome::Time::parse(&at).map_err(said)?;
    let ext = output.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase());
    let format = match ext.as_deref() { Some("png") => "png", Some("svg") => "svg", _ => "pdf" };
    let mut set = std::collections::HashMap::new();
    set.insert("output-format".to_string(), format.to_string());
    if let Some(s) = size { set.insert("output-scale".to_string(), s); }
    let frame = scene.render_frame(&t, &set).map_err(said);
    // THE DECODER'S PROCESSES END WITH THE SCENE, and how they ended is
    // the render's too (a non-zero exit is `media-decoder-failed`).
    let closed = scene.close().map_err(said);
    let frame = frame?;
    closed?;
    fs::write(output, frame).map_err(|e| format!("{}: {e}", output.display()))
}

/// A sequence's settings: `--size`/`--output-scale` and `--quality`.
fn scene_settings(size: Option<String>, quality: Option<String>) -> std::collections::HashMap<String, String> {
    let mut set = std::collections::HashMap::new();
    if let Some(s) = size { set.insert("output-scale".to_string(), s); }
    if let Some(q) = quality { set.insert("quality".to_string(), q); }
    set
}

/// A scene's frame sequence (VT5): `sequence::run` over the scene the
/// timeline (else the document's own script) makes.
fn render_sequence(cfg: &Config, source: &Input, timeline: Option<PathBuf>, opts: sequence::Options,
                   output: &std::path::Path) -> Result<(), String> {
    let Input::Html(html) = source else { return Err("a sequence renders an HTML document's scene".into()) };
    if sequence::is_video(output) && opts.encoder.is_none() {
        return Err(format!("vt-encoder-required: nome ships no video encoder, so -o {} needs --encoder ffmpeg (the stock recipe) or --encoder exec:[\"PROGRAM\",...] (ffmpeg reads the frames as -f rawvideo -pix_fmt rgba -s {{width}}x{{height}} -framerate {{fps}} -i -); or write .gif, .apng or frames/%05d.png",
            output.display()));
    }
    let text = match &timeline {
        Some(p) => Some(fs::read_to_string(p).map_err(|e| format!("{}: {e}", p.display()))?),
        None => None,
    };
    let engine = Engine::new(cfg);
    let scene = engine.scene(html, text.as_deref()).map_err(said)?;
    let mut result = sequence::run(&scene, opts, output);
    if let Err(e) = scene.close() {
        if result.is_ok() { let _ = fs::remove_file(output); result = Err(said(e)); }
    }
    for d in scene.diagnostics() {
        if d.severity != "error" { eprintln!("nome: {}: {}: {}", d.severity, d.name, d.message); }
    }
    result
}

const TIMELINE_USAGE: &str = "nome timeline check TIMELINE.json [--html DOC.html] [--strict]   the timeline's diagnostics (FILE:LINE:COL: severity: name: message); exit 1 on an error
nome timeline check TIMELINE.json --html DOC.html --json [--root DIR] [--decoder ffmpeg|exec:[...]] [--range A..B] [--fps RATE]
                                                                   the same as JSON, with the scene's audio plan (the encoder's `{audio}`)
nome timeline fmt TIMELINE.json [-w]                               the canonical form, to stdout or (-w) back into the file";

/// `nome timeline check|fmt` (VT1): a timeline read alone, or against the
/// document it is for. Without `--html` a target cannot be looked for, so
/// what only a document can say (`vt-target-*`, `vt-template-missing`) is
/// not said.
fn timeline_command(argv: &[String]) -> Result<(), String> {
    let mut args = argv.iter();
    let sub = args.next().map(String::as_str).unwrap_or("--help");
    if ["--help", "-h", "help"].contains(&sub) { println!("{TIMELINE_USAGE}"); return Ok(()); }
    let (mut file, mut html, mut strict, mut write) = (None, None, false, false);
    let (mut json_out, mut root, mut dec, mut range, mut fps): (bool, Option<PathBuf>, Option<decoder::Spec>, String, String) =
        (false, None, None, String::new(), String::new());
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--html" if sub == "check" => html = Some(PathBuf::from(args.next().ok_or("--html requires a value")?)),
            "--strict" if sub == "check" => strict = true,
            "--json" if sub == "check" => json_out = true,
            "--root" if sub == "check" => root = Some(PathBuf::from(args.next().ok_or("--root requires a value")?)),
            "--decoder" if sub == "check" => dec = Some(decoder::parse(args.next().ok_or("--decoder requires a value")?)?),
            "--range" if sub == "check" => range = args.next().ok_or("--range requires a value")?.clone(),
            "--fps" if sub == "check" => fps = args.next().ok_or("--fps requires a value")?.clone(),
            "-w" if sub == "fmt" => write = true,
            a if a.starts_with('-') => return Err(format!("unknown option {a}\n{TIMELINE_USAGE}")),
            a => { if file.replace(PathBuf::from(a)).is_some() { return Err("one timeline is required".into()); } }
        }
    }
    let file = file.ok_or(TIMELINE_USAGE)?;
    let text = fs::read_to_string(&file).map_err(|e| format!("{}: {e}", file.display()))?;
    let doc = match &html { Some(p) => fs::read_to_string(p).map_err(|e| format!("{}: {e}", p.display()))?, None => String::new() };
    let mut cfg = Config::new();
    if strict { cfg.setting("strict-timeline", "on").map_err(said)?; }
    // VT7: WITH THE DOCUMENT, its media resolve against its own URL (and
    // `--root`'s files), and `--decoder` says what they are, so the audio
    // plan is the one an encode would get.
    if let Some(p) = &html {
        let abs = fs::canonicalize(p).map_err(|e| format!("{}: {e}", p.display()))?;
        let path = abs.to_str().ok_or("the document's path must be UTF-8")?.replace('\\', "/");
        let mut url = if path.starts_with('/') { "file://".to_owned() } else { "file:///".to_owned() };
        for b in path.bytes() {
            if b.is_ascii_alphanumeric() || b"/-._~:".contains(&b) { url.push(b as char); } else { url.push_str(&format!("%{b:02X}")); }
        }
        cfg.base_url = url;
        let dir = root.clone().unwrap_or_else(|| abs.parent().map(PathBuf::from).unwrap_or_default());
        let resolver = resources::files(dir.to_str().ok_or("--root must be UTF-8")?, &[]);
        cfg.resolver("file", move |u| resolver(u));
    }
    if let Some(d) = &dec { cfg.media_decoder(Some(decoder::make(d))); }
    if json_out && html.is_none() { return Err("--json needs --html: the audio plan is the document's".into()); }
    let engine = Engine::new(&cfg);
    let scene = engine.scene(&doc, Some(&text)).map_err(said)?;
    // WITH THE DOCUMENT, every event group is walked (VT4, VT-142): what a
    // `remove` cuts short (`vt-exit-cut`) is known only once the animations
    // and transitions running at its time are.
    if sub == "check" && html.is_some() && !scene.diagnostics().iter().any(|d| d.severity == "error") {
        if let Ok(end) = nome::Time::parse("1000000000s") { let _ = scene.state_at(&end); }
    }
    let shown: Vec<_> = scene.diagnostics().into_iter()
        .filter(|d| html.is_some() || !(d.name.starts_with("vt-target-") || d.name == "vt-template-missing"))
        .collect();
    let errors = shown.iter().filter(|d| d.severity == "error").count();
    match sub {
        "check" if json_out => {
            let audio = scene.audio(&nome::Sequence { range, fps });
            let closed = scene.close();
            let shown: Vec<_> = scene.diagnostics().into_iter().collect();
            let q = |v: &str| json::Json::quote(v);
            let mut out = String::from("{\n  \"diagnostics\": [");
            for (i, d) in shown.iter().enumerate() {
                out.push_str(if i == 0 { "\n    " } else { ",\n    " });
                out.push_str(&format!("{{\"severity\": {}, \"name\": {}, \"message\": {}, \"cue\": {}, \"pointer\": {}, \"line\": {}, \"col\": {}}}",
                    q(&d.severity), q(&d.name), q(&d.message), q(&d.cue), q(&d.pointer), d.line, d.col));
            }
            out.push_str(if shown.is_empty() { "],\n" } else { "\n  ],\n" });
            match &audio {
                // THE PLAN IS kin's JSON AS IT IS, indented under its key.
                Ok(p) => { out.push_str("  \"audio\": "); out.push_str(&p.json.trim_end().replace('\n', "\n  ")); out.push('\n'); }
                Err(e) => out.push_str(&format!("  \"audio\": null,\n  \"audio-refused\": {}\n", q(&e.to_string()))),
            }
            out.push_str("}\n");
            print!("{out}");
            closed.map_err(said)?;
            let errors = shown.iter().filter(|d| d.severity == "error").count();
            if errors > 0 { return Err(format!("{}: {errors} error(s)", file.display())); }
            Ok(())
        }
        "check" => {
            for d in &shown {
                println!("{}:{}:{}: {}: {}: {}", file.display(), d.line, d.col, d.severity, d.name, d.message);
            }
            if errors > 0 { return Err(format!("{}: {errors} error(s)", file.display())); }
            Ok(())
        }
        "fmt" => {
            for d in shown.iter().filter(|d| d.severity == "error") {
                eprintln!("{}:{}:{}: {}: {}: {}", file.display(), d.line, d.col, d.severity, d.name, d.message);
            }
            let canonical = scene.canonical().map_err(said)?;
            if write { fs::write(&file, canonical).map_err(|e| format!("{}: {e}", file.display())) }
            else { print!("{canonical}"); Ok(()) }
        }
        other => Err(format!("unknown timeline command {other}\n{TIMELINE_USAGE}")),
    }
}

fn migrate_command(argv: &[String]) -> Result<(), String> {
    let (mut from, mut input, mut output) = (None, None, None);
    let mut args = argv.iter();
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--help" | "-h" => { println!("{MIGRATE_USAGE}"); return Ok(()); }
            "--from" => from = Some(args.next().ok_or("--from requires a value")?.clone()),
            "-o" | "--output" => output = Some(PathBuf::from(args.next().ok_or_else(|| format!("{arg} requires a value"))?)),
            _ if arg.starts_with('-') && arg != "-" => return Err(format!("unknown option {arg}\n{MIGRATE_USAGE}")),
            _ => { if input.replace(PathBuf::from(arg)).is_some() { return Err(format!("one input is required\n{MIGRATE_USAGE}")); } }
        }
    }
    match from.as_deref() {
        Some("prince") => {}
        Some(other) => return Err(format!("--from {other}: nome migrates from prince only")),
        None => return Err(MIGRATE_USAGE.into()),
    }
    let input = input.ok_or(MIGRATE_USAGE)?;
    let css = if input.as_os_str() == "-" {
        let mut v = Vec::new();
        std::io::Read::read_to_end(&mut std::io::stdin(), &mut v).map_err(|e| e.to_string())?;
        v
    } else {
        fs::read(&input).map_err(|e| format!("{}: {e}", input.display()))?
    };
    let m = migrate_prince(&css);
    match &output {
        Some(path) => fs::write(path, &m.css).map_err(|e| format!("{}: {e}", path.display()))?,
        None => std::io::Write::write_all(&mut std::io::stdout(), &m.css).map_err(|e| e.to_string())?,
    }
    for line in m.unmapped.lines() { eprintln!("nome: not mapped: {line}"); }
    for line in m.settings.lines() {
        match line.split_once('=') {
            Some(("output-intent", file)) => eprintln!("nome: job setting: --output-intent {file}"),
            _ => eprintln!("nome: job setting: --setting {line}"),
        }
    }
    Ok(())
}

fn run() -> Result<(), String> {
    let argv: Vec<String> = env::args().skip(1).collect();
    if argv.first().map(String::as_str) == Some("resources") { return resources_command(&argv[1..]); }
    if argv.first().map(String::as_str) == Some("migrate") { return migrate_command(&argv[1..]); }
    if argv.first().map(String::as_str) == Some("timeline") { return timeline_command(&argv[1..]); }
    let mut args = argv.into_iter();
    let mut cfg = Config::new();
    // A FIXED RANDOM SOURCE FOR TESTS (D1415): `NOME_FIXED_ENTROPY` sets this
    // config's entropy, the one place outside a test driver that reads it; the
    // library reads no environment variable for it. Never in production -- a
    // file encrypted from a known seed opens without its password.
    if let Ok(v) = env::var("NOME_FIXED_ENTROPY") {
        let seed: i64 = v.trim().parse().map_err(|_| format!("NOME_FIXED_ENTROPY={v}: not a 64-bit integer"))?;
        cfg.fixed_entropy(seed);
    }
    let (mut input, mut output, mut root) = (None, None, None);
    let mut hosts = Vec::new();
    let (mut hyphenation, mut packs, mut resource_packs) = (Vec::new(), Vec::new(), Vec::new());
    let mut segmentation: Vec<(String, PathBuf)> = Vec::new();
    let (mut offline, mut lockfile, mut catalogue) = (false, None, None);
    let (mut accept_licences, mut fetch_fonts, mut require_packs) = (false, false, false);
    let mut press_profile: Option<Vec<u8>> = None;
    let mut mirrors: Vec<String> = Vec::new();
    let mut cache_limit: u64 = 0;
    let mut input_format: Option<String> = None;
    let mut format_chosen = false;
    let mut lazy_report = false;
    let mut generators: Vec<rows::Spec> = Vec::new();
    let mut expanders: Vec<expander::Spec> = Vec::new();
    let (mut raster_backend, mut raster_report): (Option<String>, bool) = (None, false);
    let mut raster_threads: Option<u16> = None;
    // VT1: `--timeline FILE --at TIME [--size WxH]` renders frame TIME of
    // the scene (the timeline given, else the document's own script).
    let (mut timeline, mut scene_at, mut scene_size): (Option<PathBuf>, Option<String>, Option<String>) = (None, None, None);
    // VT5: a frame sequence (`-o out.gif|out.apng|frames/%05d.png`, or a
    // video container through `--encoder exec:[...]`).
    let (mut seq_fps, mut seq_range, mut seq_quality, mut seq_encoder): (Option<String>, Option<String>, Option<String>, Option<encoder::Spec>) = (None, None, None, None);
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--timeline" => timeline = Some(PathBuf::from(args.next().ok_or_else(|| format!("{arg} requires a value"))?)),
            "--at" => scene_at = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            "--size" | "--output-scale" => scene_size = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            "--fps" => seq_fps = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            "--range" => seq_range = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            "--quality" => seq_quality = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            "--encoder" => seq_encoder = Some(encoder::parse(&args.next().ok_or_else(|| format!("{arg} requires a value"))?)?),
            // VT6: where a scene's `<video>` pictures come from (decoder.rs
            // has the exec contract and the stock ffmpeg recipe).
            "--decoder" => { let d = decoder::parse(&args.next().ok_or_else(|| format!("{arg} requires a value"))?)?; cfg.media_decoder(Some(decoder::make(&d))); }
            "--version" => { println!("nome {VERSION}"); return Ok(()); }
            // BG3b (D1706): a custom element's shadow root from rows (SPEC
            // 2.0.5); --rows-format, --row-template and --frame modify the
            // --generator before them.
            "--generator" | "--rows-format" | "--row-template" | "--frame" => {
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                if arg == "--generator" { generators.push(rows::parse_spec(&value)?); continue; }
                let g = generators.last_mut().ok_or_else(|| format!("{arg} modifies a --generator, which must come before it"))?;
                match arg.as_str() {
                    "--rows-format" => g.format = Some(rows::parse_format(&value)?),
                    "--row-template" => g.template = Some(fs::read_to_string(&value).map_err(|e| format!("--row-template {value}: {e}"))?),
                    _ => g.frame = Some(rows::parse_frame(&value)?),
                }
            }
            // D2062: a custom element expanded by a program, over JSON lines
            // (SPEC 2.0; docs/guide/cli.md "Expanders").
            "--expander" => {
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                expanders.push(expander::parse_spec(&value)?);
            }
            // BG2a (D1642): a line per expanded shadow host on standard error,
            // `lazy` or `eager` and the reason (SPEC 2.0.4).
            "--lazy-report" => lazy_report = true,
            // D1728/D1729 (B27 RQ8): the raster backend PNG pages and raster
            // islands go to (docs/raster-backend.md), and a line per raster
            // unit on standard error saying which rasteriser drew it.
            "--raster-backend" => raster_backend = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?.clone()),
            "--raster-report" => raster_report = true,
            // VT-107: vello-cpu's worker threads (0: the rendering thread itself).
            "--raster-threads" => {
                let v = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                raster_threads = Some(v.parse().map_err(|_| format!("--raster-threads {v}: a thread count, 0 to 65535"))?);
            }
            // D1473: a request that ends without its bytes fails the render.
            "--require-packs" => require_packs = true,
            // D1478: the cache's size cap; after a download the least
            // recently used files go until it fits.
            "--cache-limit" => {
                let v = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                cache_limit = v.parse().map_err(|_| format!("--cache-limit {v}: a number of bytes"))?;
            }
            "--mirror" => mirrors.push(args.next().ok_or_else(|| format!("{arg} requires a value"))?.clone()),
            // D1462: copyleft-only resources are fetched only with consent.
            "--accept-licences" => accept_licences = true,
            "--fetch-fonts" => fetch_fonts = true,
            "--help" | "-h" => { println!("{USAGE}"); return Ok(()); }
            "--offline" => offline = true,
            // D1468: which compiler reads the input; the file's extension
            // decides otherwise (`.xhtml` and `.xht` are XHTML).
            "--input-format" => input_format = Some(args.next().ok_or_else(|| format!("{arg} requires a value"))?),
            // B26: Prince's names through the compatibility bridge.
            "--prince-compat" => { cfg.setting("prince-compat", "on").map_err(said)?; }
            "--press-profile" => {
                // D1488: the press profile pack's bytes, by the file the user
                // downloaded (.icc, .icm or the publisher's .zip).
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                press_profile = Some(fs::read(&value).map_err(|e| format!("--press-profile {value}: {e}"))?);
            }
            "--output-intent" => {
                // The press's ICC profile (B13), by its file.
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                let data = fs::read(&value).map_err(|e| format!("--output-intent {value}: {e}"))?;
                cfg.output_intent(&data).map_err(said)?;
            }
            "--attach" => {
                // A file the PDF carries (D1300), named as its file is.
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                let mut parts = value.splitn(4, ',');
                let path = PathBuf::from(parts.next().unwrap_or(""));
                let rel = parts.next().unwrap_or("");
                let mime = parts.next().unwrap_or("");
                let desc = parts.next().unwrap_or("");
                let data = fs::read(&path).map_err(|e| format!("--attach {}: {e}", path.display()))?;
                let name = path.file_name().and_then(|n| n.to_str()).ok_or("--attach needs a file name")?;
                cfg.attach(name, &data, mime, rel, desc, "").map_err(said)?;
            }
            "-o" | "--output" | "--format" | "--impose" | "--root" | "--setting" | "--limit" | "--allow-host" | "--hyphenation" | "--segmentation" | "--font-pack" | "--pack" | "--lockfile" | "--catalogue" | "--threads" => {
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                match arg.as_str() {
                    "-o" | "--output" => output = Some(PathBuf::from(value)),
                    // The output format by its setting's own words (P5.15).
                    "--format" => { format_chosen = true; cfg.setting("output-format", &value).map_err(said)?; }
                    // P6.6: imposition by its job settings' own words. A
                    // booklet is the saddle-stitched folio printed duplex
                    // about the short edge; `nup=N` is N page boxes a side.
                    // Later `--setting`s (signature, creep, sheet-size,
                    // duplex) refine it.
                    "--impose" => match value.as_str() {
                        "booklet" => { cfg.setting("imposition", "fold").map_err(said)?; cfg.setting("n-up", "2").map_err(said)?; cfg.setting("duplex", "flip-short-edge").map_err(said)?; }
                        "none" => { cfg.setting("imposition", "cut").map_err(said)?; cfg.setting("n-up", "1").map_err(said)?; }
                        v => match v.strip_prefix("nup=") {
                            Some(n) => { cfg.setting("imposition", "cut").map_err(said)?; cfg.setting("n-up", n).map_err(said)?; }
                            None => return Err(format!("--impose {v}: booklet, nup=N or none")),
                        },
                    },
                    "--root" => root = Some(value),
                    "--allow-host" => hosts.push(value),
                    "--hyphenation" => hyphenation.push(hyphenation_arg(&value)?),
                    "--segmentation" => {
                        let (tag, path) = value.split_once('=').ok_or("--segmentation requires TAG=PATH (an ICU word list)")?;
                        let path = path.strip_suffix(":icu").unwrap_or(path);
                        segmentation.push((tag.to_string(), PathBuf::from(path)));
                    }
                    "--font-pack" => packs.push(match value.split_once('=') {
                        Some((name, path)) => (name.to_string(), Some(PathBuf::from(path))),
                        None => (value, None),
                    }),
                    "--pack" => resource_packs.push(value),
                    "--lockfile" => lockfile = Some(PathBuf::from(value)),
                    "--catalogue" => catalogue = Some(PathBuf::from(value)),
                    // PP0 (D1472): the stock pool at N workers for the render's
                    // independent units; 0 (the default) and 1 are serial. The
                    // bytes are the same at any N.
                    "--threads" => cfg.threads(value.parse().map_err(|_| format!("--threads {value}: a worker count, 0 or more"))?),
                    _ => {
                        let (name, val) = value.split_once('=').ok_or_else(|| format!("{arg} requires NAME=VALUE"))?;
                        if arg == "--setting" { format_chosen |= name == "output-format"; cfg.setting(name, val).map_err(said)?; }
                        else { cfg.limit(name, val.parse().map_err(|_| "--limit requires an i32 integer")?).map_err(said)?; }
                    }
                }
            }
            _ if arg.starts_with('-') => return Err(format!("unknown option {arg}")),
            _ => { if input.replace(PathBuf::from(arg)).is_some() { return Err("one input is required".into()); } }
        }
    }
    let input = input.ok_or(USAGE)?.canonicalize().map_err(|e| e.to_string())?;
    let output = output.ok_or(USAGE)?;
    // D2007: with neither `--format` nor `--setting output-format=`, the -o
    // extension names the format (.png, .svg; .pdf and anything else stay PDF).
    if !format_chosen {
        let ext = output.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase());
        if let Some(f) = ext.as_deref().filter(|e| matches!(*e, "png" | "svg")) { cfg.setting("output-format", f).map_err(said)?; }
    }
    // VT-107: `auto` unless named; only the fast presets reach it (VT-101).
    // The gates' `NOME_RASTER_BACKEND` poke still wins over the default.
    let poked = std::env::var("NOME_RASTER_BACKEND").map(|v| !v.is_empty()).unwrap_or(false);
    if raster_backend.is_some() || !poked {
        cfg.raster_backend(raster_backend_named(raster_backend.as_deref().unwrap_or("auto"), raster_threads.unwrap_or_else(default_raster_threads), raster_report)?);
    }
    // A native path is transported as a file URL. Encode reserved bytes before
    // handing it to Kin's URL parser, including literal '%' and '#'.
    let path = input.to_str().ok_or("input path must be UTF-8")?.replace('\\', "/");
    let mut url = if path.starts_with('/') { "file://".to_owned() } else { "file:///".to_owned() };
    for b in path.bytes() {
        if b.is_ascii_alphanumeric() || b"/-._~:".contains(&b) { url.push(b as char); }
        else { url.push_str(&format!("%{b:02X}")); }
    }
    cfg.base_url = url;
    if let Some(root) = root {
        let resolver = resources::files(&root, &[]);
        cfg.resolver("file", move |u| resolver(u));
    }
    if !hosts.is_empty() {
        let resolver = std::rc::Rc::new(resources::http(resources::HttpOptions { allow_hosts: hosts, ..Default::default() }));
        let copy = resolver.clone();
        cfg.resolver("http", move |u| copy(u));
        cfg.resolver("https", move |u| resolver(u));
    }
    let xhtml = match input_format.as_deref() {
        Some("xhtml") => true,
        Some("html") => false,
        Some(other) => return Err(format!("--input-format {other}: html or xhtml")),
        None => matches!(input.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase()).as_deref(), Some("xhtml") | Some("xht")),
    };
    let source = if xhtml {
        let bytes = fs::read(&input).map_err(|e| e.to_string())?;
        let compiler = compiler_for("application/xhtml+xml")
            .ok_or("this nome was built without the XHTML compiler (the `noxhtml` feature); use --input-format html to read the file as HTML")?;
        // D1478, D1499: under the configured limits (`--limit entities=N`),
        // through an engine built from them.
        Engine::new(&cfg).compile(&*compiler, &bytes).map_err(|e| if e.kind() == ErrorKind::Tree { format!("{}: {e}", input.display()) } else { said(e) })?;
        Input::Xhtml(bytes)
    } else {
        Input::Html(fs::read_to_string(&input).map_err(|e| e.to_string())?)
    };
    // RESOURCES (B15). A lockfile's resources are registered first, all of
    // them, so the render is a function of the lock; then --font-pack and
    // --hyphenation, whose later registration for a tag replaces the lock's.
    let store = Store::open(&catalogue, &lockfile, offline, false)?;
    if let Some((path, lock)) = &store.lock {
        for l in &lock.entries {
            let data = store.get_locked(l).map_err(|e| format!("{}: {e}", path.display()))?;
            register(&mut cfg, &l.kind, &l.id, &l.tags, &l.format, &data)?;
        }
    }
    // --pack: a pack file (kin checks and registers it whole), or a
    // catalogued pack's members, from the cache or fetched -- with a
    // lockfile, every member must be locked (and is registered already).
    for value in &resource_packs {
        let file = PathBuf::from(value);
        if value.contains('/') || value.contains('\\') || value.ends_with(".nomepack") || file.is_file() {
            let data = fs::read(&file).map_err(|e| format!("--pack {}: {e}", file.display()))?;
            cfg.pack(&data).map_err(|e| format!("--pack {}: {e}", file.display()))?;
            continue;
        }
        let entry = store.catalogue.pack(value)
            .ok_or_else(|| format!("--pack {value}: no resource pack of that name in the catalogue (see `nome resources list`)"))?;
        for (m, tags) in store.catalogue.expand(entry, entry.tags.clone()) {
            if let Some((path, lock)) = &store.lock {
                if !lock.entries.iter().any(|l| l.id == m.id && l.sha256 == m.sha256) {
                    return Err(format!("--pack {value}: {} is not locked in {} (`nome resources pin {value}` adds the pack)", m.id, path.display()));
                }
                continue;
            }
            let data = store.get(m).map_err(|e| format!("--pack {value}: {e}"))?;
            register(&mut cfg, &m.kind, &m.id, &tags, &m.format, &data)?;
        }
    }
    for (name, path) in packs {
        match path {
            Some(p) => cfg.font_pack(&name, fs::read(&p).map_err(|e| format!("--font-pack {}: {e}", p.display()))?).map_err(said)?,
            None => {
                if let Some((path, lock)) = &store.lock {
                    if !lock.entries.iter().any(|l| l.kind == Kind::Font && l.tags.contains(&name)) {
                        return Err(format!("--font-pack {name}: not locked in {} (`nome resources pin {name}` adds it)", path.display()));
                    }
                    continue;
                }
                let entry = store.catalogue.entries.iter().find(|e| e.kind == Kind::Font && e.tags.contains(&name))
                    .ok_or_else(|| format!("--font-pack {name}: no font pack of that name in the catalogue"))?;
                cfg.font_pack(&name, store.get(entry).map_err(|e| format!("--font-pack {name}: {e}"))?).map_err(said)?;
            }
        }
    }
    for (tag, path, format) in &hyphenation {
        let data = fs::read(path).map_err(|e| format!("--hyphenation {}: {e}", path.display()))?;
        cfg.hyphenation(tag, format, &data).map_err(|e| format!("--hyphenation {tag}: {e}"))?;
    }
    for (tag, path) in &segmentation {
        let data = fs::read(path).map_err(|e| format!("--segmentation {}: {e}", path.display()))?;
        cfg.segmentation(tag, "icu", &data).map_err(|e| format!("--segmentation {tag}: {e}"))?;
    }
    // PACK REQUESTS (D1462): a language no dictionary answered -- a
    // hyphenation dictionary for a `hyphens: auto` language, a word list for
    // a Lao, Khmer or Myanmar run (B14/B15) -- or a script no font draws is
    // answered by the library's `Packs` from the catalogue (`--catalogue`'s
    // or nome's): from the cache, else fetched (not offline), under the
    // CLI's licence policy (`cli_packs`) -- never with a lockfile, which
    // already says what this render may use -- and the render again.
    let packs = if store.lock.is_none() {
        let text = match &catalogue { Some(p) => Some(fs::read(p).map_err(|e| format!("{}: {e}", p.display()))?), None => None };
        Some(cli_packs(offline, accept_licences, fetch_fonts, text, store::cache_root()?, &mirrors, cache_limit, press_profile.clone()))
    } else { None };
    // A tag has one source of its shadow root: two would leave the last word
    // to registration order, which no option says.
    let mut tags: Vec<(&str, &str)> = Vec::new();
    for (tag, flag) in generators.iter().map(|g| (g.tag.as_str(), "--generator")).chain(expanders.iter().map(|x| (x.tag.as_str(), "--expander"))) {
        if let Some((_, first)) = tags.iter().find(|(t, _)| *t == tag) {
            return Err(format!("{flag} {tag}: <{tag}> already has a {first}; a tag has one"));
        }
        tags.push((tag, flag));
    }
    rows::register(&mut cfg, &generators);
    expander::register(&mut cfg, &expanders);
    let sequence_asked = seq_fps.is_some() || seq_range.is_some() || seq_encoder.is_some() || sequence::wants_sequence(&output);
    if sequence_asked && scene_at.is_none() {
        return render_sequence(&cfg, &source, timeline, sequence::Options { fps: seq_fps, range: seq_range,
            encoder: seq_encoder, settings: scene_settings(scene_size, seq_quality) }, &output);
    }
    if let Some(q) = &seq_quality { cfg.setting("quality", q).map_err(said)?; }
    if timeline.is_some() || scene_at.is_some() || scene_size.is_some() {
        return render_frame(&cfg, &source, timeline, scene_at, scene_size, &output);
    }
    let part = part_path(&output);
    let window = !lazy_report && generators.len() == 1 && matches!(generators[0].source, rows::Source::File(_));
    let eager = !lazy_report && generators.is_empty();
    let (mut emitted, mut glyphs, mut missing, prince, answered, mut lazy) = render_once(&mut cfg, &source, packs.as_ref(), &part, window, eager)?;
    if answered > 0 {
        (emitted, glyphs, missing, _, _, lazy) = render_once(&mut cfg, &source, None, &part, false, false)?;
    }
    if lazy_report {
        for line in lazy.lines() {
            eprintln!("nome: lazy-expansion: {line}");
        }
    }
    let _ = emitted;
    let mut hints: Vec<String> = Vec::new();
    let mut hint_seg: Vec<String> = Vec::new();
    let notes = packs.as_ref().map(|p| p.take_notes()).unwrap_or_default();
    for (kind, list) in [(Kind::Hyphenation, missing.0.clone()), (Kind::Segmentation, missing.1.clone())] {
        let hints = if kind == Kind::Hyphenation { &mut hints } else { &mut hint_seg };
        let flag = if kind == Kind::Hyphenation { "--hyphenation" } else { "--segmentation" };
        for tag in list.split(", ").filter(|t| !t.is_empty() && !t.contains(';')).map(str::to_string).collect::<Vec<_>>() {
            if let Some((path, _)) = &store.lock {
                hints.push(format!("{tag} is not locked in {}; `nome resources pin {tag}` adds it", path.display()));
                continue;
            }
            let found = if kind == Kind::Hyphenation { store.catalogue.hyphenation_for(&tag) } else { store.catalogue.segmentation_for(&tag) };
            let Some((entry, _)) = found else {
                hints.push(format!("nome's catalogue has no {} dictionary for {tag}; register a file with {flag} {tag}=PATH", kind.name()));
                continue;
            };
            let why = notes.iter().find(|n| n.contains(&format!(":{}", entry.id))).cloned().unwrap_or_default();
            if entry.fetch_only && why.starts_with("pack-declined:") {
                hints.push(format!("{} is {}, which nome does not redistribute; `--accept-licences` (or `nome resources fetch {tag}`) fetches it from {}", entry.id, entry.licence, entry.url));
            } else if why.starts_with("pack-fetch-unavailable:") {
                hints.push(format!("{} is not cached and the network is off; `nome resources fetch {tag}` downloads {}", entry.id, entry.id));
            } else {
                hints.push(format!("{why}; `nome resources fetch {tag}` downloads {}", entry.id));
            }
        }
    }
    for n in notes.iter().filter(|n| n.contains(":font/")) {
        let name = n.split(":font/").nth(1).and_then(|r| r.split(|c| c == ':' || c == ';').next()).unwrap_or("");
        eprintln!("nome: hint: `--font-pack {name}` (or `--fetch-fonts`) draws what {n} names");
    }
    if let Some(g) = glyphs { eprintln!("{g}"); }
    for line in prince.lines() { eprintln!("nome: warning: prince-compat: {line}"); }
    if !missing.0.is_empty() {
        eprintln!("nome: warning: missing-hyphenation: no dictionary for {} (hyphens: auto breaks only at &shy;)", missing.0);
        for hint in &hints { eprintln!("nome: hint: {hint}"); }
    }
    if !missing.1.is_empty() {
        eprintln!("nome: warning: missing-segmentation: no word list for {} (those runs break only where UAX #14 or overflow-wrap lets them)", missing.1);
        for hint in &hint_seg { eprintln!("nome: hint: {hint}"); }
    }
    // D1473: with --require-packs a request that ended without its bytes is
    // an error and nothing is written (the library's `required`, worded by
    // kin's `pq-required`; the CLI answers itself so its hints still print).
    if require_packs && !notes.is_empty() {
        let _ = fs::remove_file(&part);
        let mut out = Vec::new();
        nome::nome::packreq::pq_required(notes.join("\n").as_bytes(), &mut out);
        return Err(String::from_utf8_lossy(&out).into_owned());
    }
    // A PDF is already on disk: it becomes the output. Page PNGs and SVGs
    // are split into one file a page, so those are read back.
    let mut head = [0u8; 8];
    let got = {
        use std::io::Read;
        let mut f = fs::File::open(&part).map_err(|e| format!("{}: {e}", part.display()))?;
        f.read(&mut head).map_err(|e| format!("{}: {e}", part.display()))?
    };
    let head = &head[..got];
    if !(head.starts_with(PNG_SIGNATURE) || head.starts_with(SVG_START)) {
        return fs::rename(&part, &output).map_err(|e| format!("{}: {e}", output.display()));
    }
    let bytes = fs::read(&part).map_err(|e| format!("{}: {e}", part.display()))?;
    let _ = fs::remove_file(&part);
    let (pages, extension) = if bytes.starts_with(PNG_SIGNATURE) {
        (png_pages(&bytes)?, "png")
    } else if bytes.starts_with(SVG_START) {
        (svg_pages(&bytes), "svg")
    } else {
        return fs::write(output, bytes).map_err(|e| e.to_string());
    };
    if pages.len() == 1 {
        return fs::write(output, pages[0]).map_err(|e| e.to_string());
    }
    let stem = output.file_stem().and_then(|name| name.to_str()).ok_or("output needs a UTF-8 filename")?;
    for (index, page) in pages.iter().enumerate() {
        let path = output.with_file_name(format!("{stem}-{}.{extension}", index + 1));
        fs::write(&path, page).map_err(|e| format!("{}: {e}", path.display()))?;
    }
    Ok(())
}
/// Each SVG page document begins with its XML declaration, which escaped
/// content and base64 data never contain (SPEC "SVG output").
const SVG_START: &[u8] = b"<?xml ";
fn svg_pages(input: &[u8]) -> Vec<&[u8]> {
    let mut starts: Vec<usize> = input.windows(SVG_START.len()).enumerate()
        .filter(|(_, w)| *w == SVG_START).map(|(i, _)| i).collect();
    starts.push(input.len());
    starts.windows(2).map(|w| &input[w[0]..w[1]]).collect()
}

/// `nome resources ...` (B15): the catalogue, the cache and the lockfile.
fn resources_command(argv: &[String]) -> Result<(), String> {
    let mut args = argv.iter();
    let sub = args.next().map(String::as_str).unwrap_or("--help");
    if ["--help", "-h", "help"].contains(&sub) { println!("{RESOURCES_USAGE}"); return Ok(()); }
    let (mut offline, mut all, mut lockfile, mut catalogue, mut queries) = (false, false, None, None, Vec::new());
    let mut mirrors: Vec<String> = Vec::new();
    let mut max_bytes: Option<u64> = None;
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--offline" => offline = true,
            "--mirror" => mirrors.push(args.next().ok_or_else(|| format!("{arg} requires a value"))?.clone()),
            "--all" => all = true,
            // D1483: prune down to a size instead of by what names a file.
            "--max-bytes" => {
                let v = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                max_bytes = Some(v.parse().map_err(|_| format!("--max-bytes {v}: a number of bytes"))?);
            }
            "--lockfile" | "--catalogue" => {
                let value = PathBuf::from(args.next().ok_or_else(|| format!("{arg} requires a value"))?);
                if arg == "--lockfile" { lockfile = Some(value) } else { catalogue = Some(value) }
            }
            _ if arg.starts_with('-') => return Err(format!("unknown option {arg}")),
            _ => queries.push(arg.clone()),
        }
    }
    let mut store = Store::open(&catalogue, &lockfile, offline, sub == "pin")?;
    store.mirrors = mirrors;
    let locked = |id: &str| store.lock.as_ref().map_or(false, |(_, l)| l.entries.iter().any(|e| e.id == id));
    let row = |id: &str, kind: &str, tags: &str, format: &str, bytes: String, licence: &str, use_: &str, state: &str| {
        println!("{id:<28} {kind:<11} {tags:<22} {format:<6} {bytes:>9}  {licence:<40} {use_:<10} {state}");
    };
    match sub {
        "list" => {
            row("ID", "KIND", "TAGS", "FORMAT", "BYTES".into(), "LICENCE", "USE", "STATE");
            for e in &store.catalogue.entries {
                let cached = if e.kind == Kind::Pack {
                    store.catalogue.expand(e, Vec::new()).iter().all(|(m, _)| store.cache.has(&m.sha256))
                } else { store.cache.has(&e.sha256) };
                let mut state = if cached { "cached".to_string() } else { "-".to_string() };
                if locked(&e.id) { state += ",locked"; }
                row(&e.id, e.kind.name(), &e.tags.join(","), &e.format, e.bytes.to_string(), &e.licence,
                    if e.fetch_only { "fetch-only" } else { "ship" }, &state);
            }
            if let Some((path, lock)) = &store.lock {
                for l in lock.entries.iter().filter(|l| store.catalogue.by_id(&l.id).map_or(true, |e| e.sha256 != l.sha256)) {
                    let state = format!("{},locked,not-this-catalogue", if store.cache.has(&l.sha256) { "cached" } else { "-" });
                    row(&l.id, l.kind.name(), &l.tags.join(","), &l.format, l.bytes.to_string(), "?", "?", &state);
                }
                println!("lockfile: {}", path.display());
            }
            println!("cache: {}", store.cache.dir.display());
            Ok(())
        }
        "fetch" => {
            if queries.is_empty() && !all {
                let Some((path, lock)) = &store.lock else {
                    return Err("fetch needs an ID or TAG (or --all, or a lockfile to restore)".into());
                };
                for l in &lock.entries {
                    store.get_locked(l).map_err(|e| format!("{}: {e}", path.display()))?;
                    println!("ok {} {}", l.id, store.cache.path(&l.sha256).display());
                }
                return Ok(());
            }
            let entries: Vec<&store::Entry> = if all { store.catalogue.entries.iter().collect() }
                else { queries.iter().map(|q| store.catalogue.find(q).map(|(e, _)| e)).collect::<Result<_, _>>()? };
            let mut done: Vec<&str> = Vec::new();
            for e in entries {
                for (m, _) in store.catalogue.expand(e, e.tags.clone()) {
                    if done.contains(&m.id.as_str()) { continue; }
                    store.get(m)?;
                    done.push(&m.id);
                    println!("ok {} {}", m.id, store.cache.path(&m.sha256).display());
                }
            }
            Ok(())
        }
        "verify" => {
            // Every cached file is named by its digest, so each is checked
            // against its own name; the catalogue or the lock adds the size.
            let mut bad = 0;
            let mut wanted: Vec<String> = Vec::new();
            for q in &queries {
                let (e, tags) = store.catalogue.find(q)?;
                wanted.extend(store.catalogue.expand(e, tags).into_iter().map(|(m, _)| m.sha256.clone()));
            }
            for (sha, path) in store.cache.files() {
                if !wanted.is_empty() && !wanted.contains(&sha) { continue; }
                let size = store.catalogue.entries.iter().find(|e| e.sha256 == sha).map(|e| e.bytes)
                    .or_else(|| store.lock.as_ref().and_then(|(_, l)| l.entries.iter().find(|e| e.sha256 == sha).map(|e| e.bytes)));
                let data = fs::read(&path).map_err(|e| format!("{}: {e}", path.display()))?;
                match store::verify(&data, size.unwrap_or(data.len() as u64), &sha) {
                    Ok(()) => println!("ok {}", path.display()),
                    Err(e) => { bad += 1; let _ = fs::remove_file(&path); println!("CORRUPT {} ({e}); removed", path.display()); }
                }
            }
            for sha in &wanted { if !store.cache.has(sha) { bad += 1; println!("MISSING {sha}"); } }
            if let Some((path, lock)) = &store.lock {
                for l in &lock.entries {
                    if !store.cache.has(&l.sha256) { bad += 1; println!("MISSING {} (locked in {}; `nome resources fetch` restores it)", l.id, path.display()); }
                }
            }
            if bad > 0 { return Err(format!("{bad} resource(s) failed verification")); }
            Ok(())
        }
        "pin" => {
            if queries.is_empty() { return Err("pin needs an ID or TAG".into()); }
            let (path, mut lock) = store.lock.as_ref().map(|(p, l)| (p.clone(), store::Lock { entries: l.entries.clone() }))
                .unwrap_or_else(|| (PathBuf::from(store::LOCK_NAME), store::Lock::default()));
            for q in &queries {
                let (top, top_tags) = store.catalogue.find(q)?;
                // A pack is locked as its members, each by its own digest.
                for (e, tags) in store.catalogue.expand(top, top_tags) {
                    let data = store.get(e)?;
                    // What is locked must register: kin reads it now, not at
                    // the first render.
                    let mut probe = Config::new();
                    register(&mut probe, &e.kind, &e.id, &tags, &e.format, &data)?;
                    lock.pin(e, tags.clone());
                    println!("pinned {} for {} ({})", e.id, tags.join(","), e.sha256);
                }
            }
            store::write_atomic(&path, lock.render().as_bytes())?;
            println!("lockfile: {}", path.display());
            Ok(())
        }
        "prune" if max_bytes.is_some() => {
            // D1483: the runtime cap's own function (kin's `pq-evict`: the least
            // recently used first, a use being the memo's time), run once, with
            // nothing to keep: a cap is a size, not a judgement of what is wanted
            // (`fetch` restores a locked file).
            let limit = max_bytes.unwrap();
            if limit == 0 { return Err("--max-bytes 0: a cap of 0 is no cap; `prune --all` removes what nothing locks".into()); }
            if all || !queries.is_empty() { return Err("--max-bytes takes no --all and no names".into()); }
            let root = store.cache.dir.parent().map(PathBuf::from).unwrap_or_default();
            let removed = packs::evict_cache(&root, limit, "");
            for entry in fs::read_dir(store.cache.dir.join("tmp")).into_iter().flatten().flatten() { let _ = fs::remove_file(entry.path()); }
            for entry in fs::read_dir(store.cache.dir.join("memo")).into_iter().flatten().flatten() {
                if !store.cache.dir.join("sha256").join(entry.file_name()).is_file() { let _ = fs::remove_file(entry.path()); }
            }
            println!("evicted {removed} file(s) from {} to fit {limit} bytes", store.cache.dir.display());
            Ok(())
        }
        "prune" => {
            let keep: Vec<&str> = store.lock.iter().flat_map(|(_, l)| l.entries.iter().map(|e| e.sha256.as_str()))
                .chain(store.catalogue.entries.iter().filter(|_| !all).map(|e| e.sha256.as_str())).collect();
            let mut removed = 0;
            for (sha, path) in store.cache.files() {
                if !keep.contains(&sha.as_str()) {
                    fs::remove_file(&path).map_err(|e| format!("{}: {e}", path.display()))?;
                    removed += 1;
                }
            }
            for entry in fs::read_dir(store.cache.dir.join("tmp")).into_iter().flatten().flatten() {
                if fs::remove_file(entry.path()).is_ok() { removed += 1; }
            }
            // D1478: a memo whose file is gone vouches for nothing.
            for entry in fs::read_dir(store.cache.dir.join("memo")).into_iter().flatten().flatten() {
                if !store.cache.dir.join("sha256").join(entry.file_name()).is_file() { let _ = fs::remove_file(entry.path()); }
            }
            println!("removed {removed} file(s) from {}", store.cache.dir.display());
            Ok(())
        }
        _ => Err(format!("unknown resources command {sub}\n{RESOURCES_USAGE}")),
    }
}
const PNG_SIGNATURE: &[u8] = b"\x89PNG\r\n\x1a\n";
fn png_pages(mut input: &[u8]) -> Result<Vec<&[u8]>, String> {
    let mut pages = Vec::new();
    while !input.is_empty() {
        if !input.starts_with(PNG_SIGNATURE) { return Err("missing PNG page signature".into()); }
        let mut offset = PNG_SIGNATURE.len();
        loop {
            let header = input.get(offset..offset + 8).ok_or("incomplete PNG chunk")?;
            let size = u32::from_be_bytes(header[..4].try_into().unwrap()) as usize;
            let end = offset.checked_add(size).and_then(|n| n.checked_add(12))
                .filter(|&n| n <= input.len()).ok_or("incomplete PNG chunk")?;
            if &header[4..8] == b"IEND" {
                pages.push(&input[..end]);
                input = &input[end..];
                break;
            }
            offset = end;
        }
    }
    Ok(pages)
}

fn main() {
    std::panic::set_hook(Box::new(|_| {}));
    let result = std::panic::catch_unwind(run).unwrap_or_else(|e| {
        Err(e.downcast_ref::<String>().cloned().or_else(|| e.downcast_ref::<&str>().map(|s| s.to_string())).unwrap_or_else(|| "render failed".into()))
    });
    if let Err(e) = result { eprintln!("nome: {e}"); std::process::exit(1); }
}

/// `--raster-report`: a backend whose sessions print each unit's sentence to
/// standard error (`raster: NAME: SENTENCE`) and pass it on to the wrapped
/// backend's session; everything else is the wrapped backend's.
struct Reported(std::sync::Arc<dyn nome::RasterBackend>, bool);

impl nome::RasterBackend for Reported {
    fn name(&self) -> &str { self.0.name() }
    fn capabilities(&self) -> Vec<String> { self.0.capabilities() }
    fn concurrency(&self) -> nome::RasterConcurrency { self.0.concurrency() }
    fn open(&self) -> Result<Box<dyn nome::RasterSession>, String> {
        Ok(Box::new(ReportedSession { inner: self.0.open()?, name: self.0.name().to_string(), report: self.1 }))
    }
}

struct ReportedSession { inner: Box<dyn nome::RasterSession>, name: String, report: bool }

impl nome::RasterSession for ReportedSession {
    fn define(&self, r: &nome::RasterResource) -> Result<(), String> { self.inner.define(r) }
    fn render(&self, u: &nome::RasterUnit, dst: &mut [u8]) -> Result<(), String> { self.inner.render(u, dst) }
    fn notice(&self, note: &str) {
        if self.report { eprintln!("raster: {}: {}", self.name, note); }
        self.inner.notice(note)
    }
    fn close(&self) { self.inner.close() }
}

/// How `--raster-backend` makes one of its choices.
enum RasterMake {
    /// No backend: the built-in rasteriser draws every unit directly.
    Builtin,
    /// A backend behind the raster port, given `--raster-threads` and
    /// whether `--raster-report` is on.
    Backend(fn(u16, bool) -> Result<std::sync::Arc<dyn nome::RasterBackend>, String>),
    /// A backend this build left out, and the cargo feature that builds it.
    Unbuilt(&'static str),
}

fn tape_backend(_: u16, _: bool) -> Result<std::sync::Arc<dyn nome::RasterBackend>, String> { Ok(std::sync::Arc::new(nome::TapeBackend)) }
#[cfg(feature = "vello")]
fn vello_cpu_backend(threads: u16, _: bool) -> Result<std::sync::Arc<dyn nome::RasterBackend>, String> {
    Ok(std::sync::Arc::new(nome_raster_vello::VelloCpu::new(threads)))
}
/// VT-107: forced, any adapter will do (a software one included); none is an error.
#[cfg(feature = "vello-gpu")]
fn vello_gpu_backend(threads: u16, report: bool) -> Result<std::sync::Arc<dyn nome::RasterBackend>, String> {
    match nome_raster_vello::VelloGpu::probe(std::time::Duration::from_secs(10)) {
        Ok(Some((gpu, _))) => {
            if report { eprintln!("raster: vello-gpu: {}", gpu.info().describe()); }
            // VT-174: a unit whose image the device cannot take is vello-cpu's
            // (`--raster-threads` workers), and `--raster-report` says so.
            let say: Option<nome_raster_vello::Report> = if report { Some(std::sync::Arc::new(|c: &str| eprintln!("raster: {c}"))) } else { None };
            Ok(std::sync::Arc::new(gpu.reporting(say).cpu_threads(threads)))
        }
        Ok(None) => Err("--raster-backend vello-gpu: no GPU adapter (use auto or vello-cpu)".into()),
        Err(e) => Err(format!("--raster-backend vello-gpu: {e}")),
    }
}
/// VT-107: the GPU when a hardware adapter answers, else vello-cpu, chosen at
/// the first raster unit; `--raster-report` names the choice once.
#[cfg(feature = "vello")]
fn auto_backend(threads: u16, report: bool) -> Result<std::sync::Arc<dyn nome::RasterBackend>, String> {
    let say: Option<Box<dyn Fn(&str) + Send + Sync>> = if report { Some(Box::new(|c: &str| eprintln!("raster: {c}"))) } else { None };
    Ok(std::sync::Arc::new(nome_raster_vello::Auto::new(threads, nome_raster_vello::default_probe, say)))
}

/// `--raster-backend`'s choices, in the order its usage names them. A backend
/// behind a build feature is one entry per `cfg`.
const RASTER_BACKENDS: &[(&str, RasterMake)] = &[
    #[cfg(feature = "vello")]
    ("auto", RasterMake::Backend(auto_backend)),
    #[cfg(not(feature = "vello"))]
    ("auto", RasterMake::Builtin),
    #[cfg(feature = "vello")]
    ("vello-cpu", RasterMake::Backend(vello_cpu_backend)),
    #[cfg(not(feature = "vello"))]
    ("vello-cpu", RasterMake::Unbuilt("vello")),
    #[cfg(feature = "vello-gpu")]
    ("vello-gpu", RasterMake::Backend(vello_gpu_backend)),
    #[cfg(not(feature = "vello-gpu"))]
    ("vello-gpu", RasterMake::Unbuilt("vello-gpu")),
    ("builtin", RasterMake::Builtin),
    ("builtin-tape", RasterMake::Backend(tape_backend)),
];

/// The backend `--raster-backend` names, wrapped for `--raster-report`:
/// `auto` (the default) is vello-gpu or vello-cpu, or the built-in in a CLI
/// built without the `vello` feature; `builtin` installs none, so
/// `--raster-report` with it reports nothing; `builtin-tape` is the built-in
/// behind the port, the reference. The `quality` presets `review` and
/// `master` draw with the built-in whatever is named (VT-101).
fn raster_backend_named(name: &str, threads: u16, report: bool) -> Result<Option<std::sync::Arc<dyn nome::RasterBackend>>, String> {
    let Some((_, make)) = RASTER_BACKENDS.iter().find(|(n, _)| *n == name) else {
        let names: Vec<&str> = RASTER_BACKENDS.iter().map(|(n, _)| *n).collect();
        return Err(format!("--raster-backend {name}: {}", names.join(", ")));
    };
    match make {
        RasterMake::Builtin => Ok(None),
        RasterMake::Backend(f) => Ok(Some(std::sync::Arc::new(Reported(f(threads, report)?, report)))),
        RasterMake::Unbuilt(feature) => Err(format!("--raster-backend {name}: this nome was built without the `{feature}` feature")),
    }
}

/// `--raster-threads`' default: vello-cpu's own (the machine's parallelism
/// less one, at most 8).
fn default_raster_threads() -> u16 {
    #[cfg(feature = "vello")]
    { nome_raster_vello::default_threads() }
    #[cfg(not(feature = "vello"))]
    { 0 }
}

/// D1911: THE CLI'S WHOLE RENDER HOLDS WHAT `render_to` HOLDS. A document the
/// windows do not take goes through `render_once`'s staged stages; they must
/// peak where `Engine::render_to` peaks on the same document, the document
/// `render`'s own (`own_as_render`: the cascade's working arenas given back,
/// the pages written in batches). Main before D1911 held about 1.5x (5,976
/// MiB RSS against 3,923 at 10,724 ledger pages, D1901). The heap is counted
/// by a global allocator, so this runs alone: `kin/scripts/cli` runs it by
/// name with `--ignored --test-threads=1` on a ledger it writes
/// (`NOME_CLI_PEAK_DOC`, `bench/stress/financial.py`).
#[cfg(test)]
mod peak {
    use std::alloc::{GlobalAlloc, Layout, System};
    use std::sync::atomic::{AtomicUsize, Ordering};
    static LIVE: AtomicUsize = AtomicUsize::new(0);
    static PEAK: AtomicUsize = AtomicUsize::new(0);
    struct Counting;
    fn up(n: usize) { let v = LIVE.fetch_add(n, Ordering::Relaxed) + n; PEAK.fetch_max(v, Ordering::Relaxed); }
    unsafe impl GlobalAlloc for Counting {
        unsafe fn alloc(&self, l: Layout) -> *mut u8 { let p = System.alloc(l); if !p.is_null() { up(l.size()); } p }
        unsafe fn alloc_zeroed(&self, l: Layout) -> *mut u8 { let p = System.alloc_zeroed(l); if !p.is_null() { up(l.size()); } p }
        unsafe fn dealloc(&self, p: *mut u8, l: Layout) { System.dealloc(p, l); LIVE.fetch_sub(l.size(), Ordering::Relaxed); }
        unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
            let q = System.realloc(p, l, n);
            if !q.is_null() { if n > l.size() { up(n - l.size()); } else { LIVE.fetch_sub(l.size() - n, Ordering::Relaxed); } }
            q
        }
    }
    #[global_allocator]
    static A: Counting = Counting;
    /// The file's FNV-1a hash and length, written as it is made.
    struct Fnv(u64, usize);
    impl std::io::Write for Fnv {
        fn write(&mut self, b: &[u8]) -> std::io::Result<usize> {
            for &x in b { self.0 = (self.0 ^ x as u64).wrapping_mul(0x100000001b3); }
            self.1 += b.len(); Ok(b.len())
        }
        fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
    }
    fn reset() -> usize { let now = LIVE.load(Ordering::Relaxed); PEAK.store(now, Ordering::Relaxed); now }

    #[test]
    #[ignore]
    fn staged_whole_render_peaks_as_render_to() {
        let path = std::env::var("NOME_CLI_PEAK_DOC").expect("NOME_CLI_PEAK_DOC: a ledger kin/scripts/cli writes");
        let src = std::fs::read_to_string(&path).unwrap();
        let mut cfg = nome::Config::new();
        // The whole path: no window takes the ledger.
        cfg.setting("eager-window-pages", "1000000").unwrap();
        let part = std::env::temp_dir().join(format!("nome-cli-peak-{}.pdf", std::process::id()));
        let medium = nome::Medium { inline: 794*64, first_room: 1123*64, next_room: 1123*64, mode: 0, dir: 0 };
        let input = super::Input::Html(src.clone());
        let mut runs: Vec<(bool, usize, (u64, usize))> = Vec::new();
        // Both orders, so what a first run leaves warm favours neither.
        for staged in [true, false, false, true] {
            let before = reset();
            let mut sink = Fnv(0xcbf29ce484222325, 0);
            if staged {
                let r = super::render_once(&mut cfg, &input, None, &part, false, false).unwrap();
                assert!(r.0, "the staged render emitted");
            } else {
                nome::Engine::new(&cfg).render_to(&mut sink, &src, medium).unwrap();
            }
            let peak = PEAK.load(Ordering::Relaxed) - before;
            if staged {
                std::io::Write::write_all(&mut sink, &std::fs::read(&part).unwrap()).unwrap();
                let _ = std::fs::remove_file(&part);
            }
            runs.push((staged, peak, (sink.0, sink.1)));
        }
        let m = |x: usize| x as f64 / 1048576.0;
        let (s, r): (Vec<&(bool, usize, (u64, usize))>, Vec<_>) = runs.iter().partition(|x| x.0);
        assert!(runs.iter().all(|x| x.2 == runs[0].2), "the staged file is render_to's");
        let (staged, whole) = (s.iter().map(|x| x.1).min().unwrap(), r.iter().map(|x| x.1).min().unwrap());
        eprintln!("cli-peak: staged {:.1} MiB, render_to {:.1} MiB, a {}-byte file", m(staged), m(whole), runs[0].2.1);
        assert!(whole > 4 * src.len(), "render_to's peak ({:.1} MiB) is a whole render's", m(whole));
        assert!(staged * 10 <= whole * 11, "the staged whole render peaks at {:.1} MiB, over 1.1x render_to's {:.1}", m(staged), m(whole));
    }
}
