//! Command-line I/O over the stock engine and resolvers. All document and
//! admission policy remains in Kin; this adapter only maps argv to Config.
use nome::{Config, Engine, Medium, resources};
use std::{env, fs, path::PathBuf};
const VERSION: &str = "0.1.0";
const USAGE: &str = "nome input.html -o out.pdf|out.png [--setting NAME=VALUE] [--limit NAME=INTEGER] [--root DIR] [--allow-host HOST] [--attach FILE[,RELATIONSHIP[,MIME[,DESCRIPTION]]]]";
fn run() -> Result<(), String> {
    let mut args = env::args().skip(1);
    let mut cfg = Config::new();
    let (mut input, mut output, mut root) = (None, None, None);
    let mut hosts = Vec::new();
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--version" => { println!("nome {VERSION}"); return Ok(()); }
            "--help" | "-h" => { println!("{USAGE}"); return Ok(()); }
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
                cfg.attach(name, &data, mime, rel, desc, "");
            }
            "-o" | "--output" | "--root" | "--setting" | "--limit" | "--allow-host" => {
                let value = args.next().ok_or_else(|| format!("{arg} requires a value"))?;
                match arg.as_str() {
                    "-o" | "--output" => output = Some(PathBuf::from(value)),
                    "--root" => root = Some(value),
                    "--allow-host" => hosts.push(value),
                    _ => {
                        let (name, val) = value.split_once('=').ok_or_else(|| format!("{arg} requires NAME=VALUE"))?;
                        if arg == "--setting" { cfg.setting(name, val); }
                        else { cfg.limit(name, val.parse().map_err(|_| "--limit requires an i32 integer")?); }
                    }
                }
            }
            _ if arg.starts_with('-') => return Err(format!("unknown option {arg}")),
            _ => { if input.replace(PathBuf::from(arg)).is_some() { return Err("one input is required".into()); } }
        }
    }
    let input = input.ok_or(USAGE)?.canonicalize().map_err(|e| e.to_string())?;
    let output = output.ok_or(USAGE)?;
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
    let source = fs::read_to_string(input).map_err(|e| e.to_string())?;
    // Engine::render's three stages, so the projection's warnings can be read.
    let engine = Engine::new(&cfg);
    let mut doc = engine.expand(&source);
    doc.resolve(&engine);
    let mut projection = engine.project(&mut doc, Medium {
        inline: 794*64, first_room: 1123*64, next_room: 1123*64, mode: 0, dir: 0,
    });
    if projection.missing_glyphs() > 0 {
        eprintln!("nome: warning: missing-glyphs: {} character(s) no font has: {}",
            projection.missing_glyphs(), projection.missing_glyph_text());
    }
    if !projection.missing_hyphenation().is_empty() {
        eprintln!("nome: warning: missing-hyphenation: no dictionary for {} (hyphens: auto breaks only at &shy;)",
            projection.missing_hyphenation());
    }
    let bytes = engine.emit(&mut projection, &mut doc);
    if !bytes.starts_with(PNG_SIGNATURE) {
        return fs::write(output, bytes).map_err(|e| e.to_string());
    }
    let pages = png_pages(&bytes)?;
    if pages.len() == 1 {
        return fs::write(output, pages[0]).map_err(|e| e.to_string());
    }
    let stem = output.file_stem().and_then(|name| name.to_str()).ok_or("output needs a UTF-8 filename")?;
    for (index, page) in pages.iter().enumerate() {
        let path = output.with_file_name(format!("{stem}-{}.png", index + 1));
        fs::write(&path, page).map_err(|e| format!("{}: {e}", path.display()))?;
    }
    Ok(())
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
