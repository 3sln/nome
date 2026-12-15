//! `--generator TAG=SOURCE` (BG3b, D1706; SPEC 2.0.5): a custom element's
//! shadow root made from rows -- a file, standard input or a program's
//! standard output -- read as CSV (RFC 4180), JSON lines or an Arrow IPC
//! stream, each row written through a template (`{column}` placeholders,
//! HTML-escaped) or the default table row, and handed to the library's
//! `Config::generator` a chunk at a time.
//!
//! WHY THIS IS HOST CODE AND NOT KIN: it is I/O and process control (files,
//! pipes, a child's exit status and stderr) and three wire formats the
//! library itself never reads; the generator contract it feeds -- the hint,
//! the memo, the charges, close once, the `generator-failed` sentence -- is
//! the library's and kin's. No crate: the CLI depends on nome alone, so the
//! CSV, JSON and Arrow readers are written out here (Arrow's flatbuffer
//! metadata is read by hand; the `arrow-ipc` crate would bring arrow-array,
//! arrow-buffer, arrow-schema, arrow-data, flatbuffers, half and num).

use std::cell::RefCell;
use std::io::{BufRead, BufReader, Read};
use std::path::PathBuf;
use std::rc::Rc;

/// Where a generator's rows come from.
#[derive(Clone, Debug)]
pub enum Source {
    File(PathBuf),
    Stdin,
    /// A program and its arguments, run with no shell.
    Exec(Vec<String>),
}

/// The wire format of a source's rows.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Format { Csv, Jsonl, Arrow }

/// One `--generator`: its tag, its source and how its rows are written.
#[derive(Clone, Debug)]
pub struct Spec {
    pub tag: String,
    pub source: Source,
    pub format: Option<Format>,
    pub template: Option<String>,
    pub frame: Option<(String, String)>,
}

/// `TAG=SOURCE`: `file:PATH`, `-` or `stdin:`, `exec:["PROGRAM","ARG",...]`
/// (a JSON array of strings: argv, no shell) or `exec:PROGRAM`.
pub fn parse_spec(value: &str) -> Result<Spec, String> {
    let (tag, source) = value.split_once('=')
        .ok_or_else(|| format!("--generator {value}: TAG=SOURCE, SOURCE being file:PATH, - (standard input) or exec:[\"PROGRAM\",\"ARG\",...]"))?;
    if !tag.contains('-') || tag.starts_with('-') {
        return Err(format!("--generator {value}: {tag} is not a custom element name (it needs a hyphen)"));
    }
    let source = if source == "-" || source == "stdin:" {
        Source::Stdin
    } else if let Some(p) = source.strip_prefix("file:") {
        if p.is_empty() { return Err(format!("--generator {value}: file: needs a path")); }
        Source::File(PathBuf::from(p))
    } else if let Some(cmd) = source.strip_prefix("exec:") {
        let argv = if cmd.trim_start().starts_with('[') {
            match Json::parse(cmd) {
                Ok(Json::Arr(items)) => items.into_iter().map(|j| match j { Json::Str(s) => Ok(s), _ => Err(()) })
                    .collect::<Result<Vec<_>, _>>()
                    .map_err(|_| format!("--generator {value}: exec:[...] is a JSON array of strings"))?,
                _ => return Err(format!("--generator {value}: exec:[...] is a JSON array of strings")),
            }
        } else {
            vec![cmd.to_string()]
        };
        if argv.is_empty() || argv[0].is_empty() { return Err(format!("--generator {value}: exec: needs a program")); }
        Source::Exec(argv)
    } else {
        return Err(format!("--generator {value}: SOURCE is file:PATH, - (standard input) or exec:[\"PROGRAM\",\"ARG\",...]"));
    };
    Ok(Spec { tag: tag.to_string(), source, format: None, template: None, frame: None })
}

pub fn parse_format(v: &str) -> Result<Format, String> {
    match v {
        "csv" => Ok(Format::Csv),
        "jsonl" | "ndjson" => Ok(Format::Jsonl),
        "arrow" => Ok(Format::Arrow),
        _ => Err(format!("--rows-format {v}: csv, jsonl or arrow")),
    }
}

/// A frame file: the markup before the rows, `<!--rows-->`, the markup after.
pub fn parse_frame(path: &str) -> Result<(String, String), String> {
    let text = std::fs::read_to_string(path).map_err(|e| format!("--frame {path}: {e}"))?;
    let (head, tail) = text.split_once("<!--rows-->")
        .ok_or_else(|| format!("--frame {path}: the file needs a <!--rows--> marker where the rows go"))?;
    Ok((head.to_string(), tail.to_string()))
}

impl Spec {
    fn format(&self) -> Format {
        if let Some(f) = self.format { return f; }
        if let Source::File(p) = &self.source {
            match p.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase()).as_deref() {
                Some("jsonl") | Some("ndjson") => return Format::Jsonl,
                Some("arrow") | Some("arrows") | Some("ipc") | Some("feather") => return Format::Arrow,
                _ => {}
            }
        }
        Format::Csv
    }
}

/// Registers every `--generator` on the config. A file is read again for
/// each pass of the CLI's render (registered `replayable`); standard input
/// and a program's output are read once, the rows they gave kept for a
/// second pass (a pack request's), so a query runs once and stdin is never
/// asked twice.
pub fn register(cfg: &mut nome::Config, specs: &[Spec]) {
    for spec in specs {
        let spec = spec.clone();
        let kept: Rc<RefCell<Option<(nome::Frame, Vec<String>)>>> = Rc::new(RefCell::new(None));
        let tee = !matches!(spec.source, Source::File(_));
        let tag = spec.tag.clone();
        cfg.generator(&tag, move |_ctx: &mut nome::Context| {
            if let Some((frame, chunks)) = kept.borrow().as_ref() {
                return Ok((frame.clone(), Box::new(Replay { chunks: chunks.clone().into_iter() }) as Box<dyn nome::Generator>));
            }
            let (frame, rows) = open(&spec).map_err(|e| -> nome::GenError { e.into() })?;
            let keep = if tee { Some(kept.clone()) } else { None };
            Ok((frame.clone(), Box::new(RowGen { rows, template: None, spec: spec.clone(), frame, keep, chunks: Vec::new(), ended: false })
                as Box<dyn nome::Generator>))
        }, nome::GenOptions { token: None, replayable: true });
    }
}

struct Replay { chunks: std::vec::IntoIter<String> }

impl nome::Generator for Replay {
    fn next(&mut self, _want: usize) -> Result<Option<String>, nome::GenError> { Ok(self.chunks.next()) }
}

/// A template compiled: literal text and column indices, alternately.
enum Piece { Text(String), Col(usize) }

fn compile_template(t: &str, columns: &[String]) -> Result<Vec<Piece>, String> {
    let mut out = Vec::new();
    let mut lit = String::new();
    let mut it = t.char_indices().peekable();
    while let Some((i, c)) = it.next() {
        match c {
            '{' if t[i + 1..].starts_with('{') => { it.next(); lit.push('{'); }
            '}' if t[i + 1..].starts_with('}') => { it.next(); lit.push('}'); }
            '{' => {
                let rest = &t[i + 1..];
                let end = rest.find('}').ok_or_else(|| format!("--row-template: an unclosed {{ at byte {i}"))?;
                let name = &rest[..end];
                let col = columns.iter().position(|c| c == name).ok_or_else(|| {
                    format!("--row-template names {{{name}}}, which the source has no column for (it has {})", columns.join(", "))
                })?;
                if !lit.is_empty() { out.push(Piece::Text(std::mem::take(&mut lit))); }
                out.push(Piece::Col(col));
                for _ in 0..name.chars().count() + 1 { it.next(); }
            }
            _ => lit.push(c),
        }
    }
    if !lit.is_empty() { out.push(Piece::Text(lit)); }
    Ok(out)
}

/// `&`, `<`, `>`, `"` and `'` as character references: a value is text, never markup.
pub fn escape(s: &str, out: &mut String) {
    for c in s.chars() {
        match c {
            '&' => out.push_str("&amp;"),
            '<' => out.push_str("&lt;"),
            '>' => out.push_str("&gt;"),
            '"' => out.push_str("&quot;"),
            '\'' => out.push_str("&#39;"),
            _ => out.push(c),
        }
    }
}

/// The default frame: a table whose header row names the columns, its parts
/// named so an outer sheet can style it (`x-ledger::part(row)`).
fn default_frame(columns: &[String]) -> (String, String) {
    let mut head = String::from("<table part=\"table\"><thead><tr part=\"header\">");
    for c in columns { head.push_str("<th>"); escape(c, &mut head); head.push_str("</th>"); }
    head.push_str("</tr></thead><tbody>");
    (head, "</tbody></table>".to_string())
}

fn default_template(columns: &[String]) -> Vec<Piece> {
    let mut p = vec![Piece::Text("<tr part=\"row\">".to_string())];
    for i in 0..columns.len() { p.push(Piece::Text("<td>".to_string())); p.push(Piece::Col(i)); p.push(Piece::Text("</td>".to_string())); }
    p.push(Piece::Text("</tr>".to_string()));
    p
}

/// What reads a source's rows: the columns, then a row at a time.
trait Rows {
    fn columns(&self) -> &[String];
    fn row(&mut self) -> Result<Option<Vec<String>>, String>;
    /// Called once the rows ended or the render stopped: a program is waited
    /// for (or killed, when it had not finished), its failure an error.
    fn finish(&mut self, early: bool) -> Result<(), String>;
}

struct RowGen {
    rows: Box<dyn Rows>,
    template: Option<Vec<Piece>>,
    spec: Spec,
    frame: nome::Frame,
    keep: Option<Rc<RefCell<Option<(nome::Frame, Vec<String>)>>>>,
    chunks: Vec<String>,
    ended: bool,
}

impl RowGen {
    /// The end of the rows: what a tee'd source gave is kept for a later pass.
    fn end(&mut self) -> Option<String> {
        if let Some(k) = self.keep.take() { *k.borrow_mut() = Some((self.frame.clone(), std::mem::take(&mut self.chunks))); }
        None
    }
}

impl nome::Generator for RowGen {
    fn next(&mut self, want: usize) -> Result<Option<String>, nome::GenError> {
        if self.ended { return Ok(self.end()); }
        if self.template.is_none() {
            let t = match &self.spec.template {
                Some(t) => compile_template(t, self.rows.columns())?,
                None => default_template(self.rows.columns()),
            };
            self.template = Some(t);
        }
        let mut chunk = String::new();
        let mut n = 0;
        while n < want.max(1) {
            match self.rows.row()? {
                None => {
                    self.ended = true;
                    self.rows.finish(false)?;
                    break;
                }
                Some(values) => {
                    for p in self.template.as_ref().unwrap() {
                        match p {
                            Piece::Text(t) => chunk.push_str(t),
                            Piece::Col(i) => escape(values.get(*i).map(String::as_str).unwrap_or(""), &mut chunk),
                        }
                    }
                    n += 1;
                }
            }
        }
        if n == 0 && self.ended { return Ok(self.end()); }
        if self.keep.is_some() { self.chunks.push(chunk.clone()); }
        Ok(Some(chunk))
    }
    fn close(&mut self) -> Result<(), nome::GenError> {
        if !self.ended { self.ended = true; self.rows.finish(true)?; }
        Ok(())
    }
}

fn open(spec: &Spec) -> Result<(nome::Frame, Box<dyn Rows>), String> {
    let (input, child): (Box<dyn Read>, Option<Child>) = match &spec.source {
        Source::File(p) => (Box::new(std::fs::File::open(p).map_err(|e| format!("{}: {e}", p.display()))?), None),
        Source::Stdin => (Box::new(std::io::stdin()), None),
        Source::Exec(argv) => {
            let mut c = Child::spawn(argv)?;
            let out = c.stdout()?;
            (out, Some(c))
        }
    };
    let input = BufReader::with_capacity(1 << 16, input);
    let format = spec.format();
    let reader: Result<Box<dyn Rows>, String> = match format {
        Format::Csv => Csv::open(input, child).map(|r| Box::new(r) as Box<dyn Rows>),
        Format::Jsonl => Jsonl::open(input, child).map(|r| Box::new(r) as Box<dyn Rows>),
        Format::Arrow => Arrow::open(input, child).map(|r| Box::new(r) as Box<dyn Rows>),
    };
    let rows = reader?;
    if let Some(t) = &spec.template { compile_template(t, rows.columns())?; }
    let (head, tail) = match &spec.frame { Some(f) => f.clone(), None => default_frame(rows.columns()) };
    Ok((nome::Frame { head, tail, state: String::new() }, rows))
}

// ------------------------------------------------------------- a program

/// A running `exec:` source: its stdout is the rows; its stderr is drained
/// on a thread, the last 2 KiB kept for the error a failure becomes.
struct Child {
    argv0: String,
    proc: std::process::Child,
    stderr: Option<std::thread::JoinHandle<Vec<u8>>>,
}

impl Child {
    fn spawn(argv: &[String]) -> Result<Child, String> {
        use std::process::{Command, Stdio};
        let mut proc = Command::new(&argv[0]).args(&argv[1..])
            .stdin(Stdio::null()).stdout(Stdio::piped()).stderr(Stdio::piped())
            .spawn().map_err(|e| format!("cannot run {}: {e}", argv[0]))?;
        let mut err = proc.stderr.take().expect("piped");
        let stderr = std::thread::spawn(move || {
            let mut tail: Vec<u8> = Vec::new();
            let mut buf = [0u8; 8192];
            loop {
                match err.read(&mut buf) {
                    Ok(0) | Err(_) => break,
                    Ok(n) => {
                        tail.extend_from_slice(&buf[..n]);
                        if tail.len() > 4096 { tail.drain(..tail.len() - 2048); }
                    }
                }
            }
            if tail.len() > 2048 { tail.drain(..tail.len() - 2048); }
            tail
        });
        Ok(Child { argv0: argv[0].clone(), proc, stderr: Some(stderr) })
    }

    /// The program's standard output, taken once.
    fn stdout(&mut self) -> Result<Box<dyn Read>, String> {
        let out = self.proc.stdout.take().ok_or_else(|| format!("{}: no standard output", self.argv0))?;
        Ok(Box::new(out))
    }

    /// Waits (after killing it, when the rows stopped early); a non-zero
    /// exit is an error naming the program, its status and its stderr's tail.
    fn finish(&mut self, early: bool) -> Result<(), String> {
        if early { let _ = self.proc.kill(); }
        let status = self.proc.wait().map_err(|e| format!("{}: {e}", self.argv0))?;
        let tail = self.stderr.take().and_then(|h| h.join().ok()).unwrap_or_default();
        if early || status.success() { return Ok(()); }
        let said = String::from_utf8_lossy(&tail).trim().to_string();
        let how = match status.code() { Some(c) => format!("exited with status {c}"), None => "was killed by a signal".to_string() };
        Err(if said.is_empty() { format!("{} {how}", self.argv0) } else { format!("{} {how}: {said}", self.argv0) })
    }
}

impl Drop for Child {
    fn drop(&mut self) {
        if let Ok(None) = self.proc.try_wait() { let _ = self.proc.kill(); let _ = self.proc.wait(); }
    }
}

fn finish_child(child: &mut Option<Child>, early: bool) -> Result<(), String> {
    match child.as_mut() { Some(c) => c.finish(early), None => Ok(()) }
}

// ------------------------------------------------------------- CSV (RFC 4180)

struct Csv { input: BufReader<Box<dyn Read>>, columns: Vec<String>, child: Option<Child>, line: usize }

impl Csv {
    fn open(input: BufReader<Box<dyn Read>>, child: Option<Child>) -> Result<Csv, String> {
        let mut c = Csv { input, columns: Vec::new(), child, line: 1 };
        match c.record()? {
            Some(mut h) => {
                if let Some(first) = h.first_mut() { if let Some(s) = first.strip_prefix('\u{feff}') { *first = s.to_string(); } }
                c.columns = h;
            }
            None => {
                // No header: an empty source, or a program that failed before writing one.
                finish_child(&mut c.child, false)?;
            }
        }
        Ok(c)
    }

    /// One record: fields separated by `,`, records by CRLF or LF; a field in
    /// double quotes may hold commas, line breaks and `""` (a quote).
    fn record(&mut self) -> Result<Option<Vec<String>>, String> {
        let mut fields = Vec::new();
        let mut field: Vec<u8> = Vec::new();
        let mut quoted = false;
        let mut in_quotes = false;
        let mut any = false;
        let start = self.line;
        loop {
            let buf = self.input.fill_buf().map_err(|e| e.to_string())?;
            if buf.is_empty() {
                if in_quotes { return Err(format!("CSV record at line {start}: a quoted field is not closed")); }
                if !any { return Ok(None); }
                fields.push(utf8(field, start)?);
                return Ok(Some(fields));
            }
            let b = buf[0];
            self.input.consume(1);
            any = true;
            if in_quotes {
                if b == b'"' {
                    if self.input.fill_buf().map_err(|e| e.to_string())?.first() == Some(&b'"') {
                        self.input.consume(1);
                        field.push(b'"');
                    } else {
                        in_quotes = false;
                    }
                } else {
                    if b == b'\n' { self.line += 1; }
                    field.push(b);
                }
                continue;
            }
            match b {
                b'"' if field.is_empty() && !quoted => { quoted = true; in_quotes = true; }
                b',' => { fields.push(utf8(std::mem::take(&mut field), start)?); quoted = false; }
                b'\r' => {}
                b'\n' => {
                    self.line += 1;
                    fields.push(utf8(field, start)?);
                    return Ok(Some(fields));
                }
                b'"' => return Err(format!("CSV record at line {start}: a quote inside an unquoted field")),
                _ => {
                    if quoted { return Err(format!("CSV record at line {start}: text after a closing quote")); }
                    field.push(b);
                }
            }
        }
    }
}

fn utf8(b: Vec<u8>, line: usize) -> Result<String, String> {
    String::from_utf8(b).map_err(|_| format!("CSV record at line {line}: not UTF-8"))
}

impl Rows for Csv {
    fn columns(&self) -> &[String] { &self.columns }
    fn row(&mut self) -> Result<Option<Vec<String>>, String> {
        loop {
            let line = self.line;
            match self.record()? {
                None => return Ok(None),
                // A blank line is no record.
                Some(r) if r.len() == 1 && r[0].is_empty() => continue,
                Some(r) => {
                    if r.len() > self.columns.len() {
                        return Err(format!("CSV record at line {line} has {} fields; the header has {}", r.len(), self.columns.len()));
                    }
                    return Ok(Some(r));
                }
            }
        }
    }
    fn finish(&mut self, early: bool) -> Result<(), String> { finish_child(&mut self.child, early) }
}

// ------------------------------------------------------------- JSON lines

#[derive(Debug, Clone)]
enum Json { Null, Bool(bool), Num(String), Str(String), Arr(Vec<Json>), Obj(Vec<(String, Json)>) }

impl Json {
    fn parse(s: &str) -> Result<Json, String> {
        let b = s.as_bytes();
        let mut i = 0;
        let v = json_value(b, &mut i)?;
        skip_ws(b, &mut i);
        if i != b.len() { return Err(format!("text after the value at byte {i}")); }
        Ok(v)
    }

    /// A value as a cell's text: a string as itself, a number as written,
    /// `true`/`false`, null as nothing, an array or object as compact JSON.
    fn cell(&self) -> String {
        match self {
            Json::Null => String::new(),
            Json::Str(s) => s.clone(),
            _ => { let mut o = String::new(); self.write(&mut o); o }
        }
    }

    fn write(&self, o: &mut String) {
        match self {
            Json::Null => o.push_str("null"),
            Json::Bool(b) => o.push_str(if *b { "true" } else { "false" }),
            Json::Num(n) => o.push_str(n),
            Json::Str(s) => {
                o.push('"');
                for c in s.chars() {
                    match c {
                        '"' => o.push_str("\\\""),
                        '\\' => o.push_str("\\\\"),
                        '\n' => o.push_str("\\n"),
                        '\r' => o.push_str("\\r"),
                        '\t' => o.push_str("\\t"),
                        c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
                        c => o.push(c),
                    }
                }
                o.push('"');
            }
            Json::Arr(v) => {
                o.push('[');
                for (k, x) in v.iter().enumerate() { if k > 0 { o.push(','); } x.write(o); }
                o.push(']');
            }
            Json::Obj(v) => {
                o.push('{');
                for (k, (n, x)) in v.iter().enumerate() {
                    if k > 0 { o.push(','); }
                    Json::Str(n.clone()).write(o);
                    o.push(':');
                    x.write(o);
                }
                o.push('}');
            }
        }
    }
}

fn skip_ws(b: &[u8], i: &mut usize) { while *i < b.len() && matches!(b[*i], b' ' | b'\t' | b'\n' | b'\r') { *i += 1; } }

fn json_value(b: &[u8], i: &mut usize) -> Result<Json, String> {
    skip_ws(b, i);
    let Some(&c) = b.get(*i) else { return Err("a value was expected".to_string()) };
    let lit = |i: &mut usize, w: &str, v: Json| -> Result<Json, String> {
        if b[*i..].starts_with(w.as_bytes()) { *i += w.len(); Ok(v) } else { Err(format!("an unknown word at byte {}", *i)) }
    };
    match c {
        b'n' => lit(i, "null", Json::Null),
        b't' => lit(i, "true", Json::Bool(true)),
        b'f' => lit(i, "false", Json::Bool(false)),
        b'"' => json_string(b, i).map(Json::Str),
        b'[' => {
            *i += 1;
            let mut v = Vec::new();
            skip_ws(b, i);
            if b.get(*i) == Some(&b']') { *i += 1; return Ok(Json::Arr(v)); }
            loop {
                v.push(json_value(b, i)?);
                skip_ws(b, i);
                match b.get(*i) {
                    Some(b',') => *i += 1,
                    Some(b']') => { *i += 1; return Ok(Json::Arr(v)); }
                    _ => return Err(format!("`,` or `]` expected at byte {}", *i)),
                }
            }
        }
        b'{' => {
            *i += 1;
            let mut v = Vec::new();
            skip_ws(b, i);
            if b.get(*i) == Some(&b'}') { *i += 1; return Ok(Json::Obj(v)); }
            loop {
                skip_ws(b, i);
                if b.get(*i) != Some(&b'"') { return Err(format!("a member name expected at byte {}", *i)); }
                let k = json_string(b, i)?;
                skip_ws(b, i);
                if b.get(*i) != Some(&b':') { return Err(format!("`:` expected at byte {}", *i)); }
                *i += 1;
                v.push((k, json_value(b, i)?));
                skip_ws(b, i);
                match b.get(*i) {
                    Some(b',') => *i += 1,
                    Some(b'}') => { *i += 1; return Ok(Json::Obj(v)); }
                    _ => return Err(format!("`,` or `}}` expected at byte {}", *i)),
                }
            }
        }
        b'-' | b'0'..=b'9' => {
            let s = *i;
            if b[*i] == b'-' { *i += 1; }
            let digits = |i: &mut usize| { let s = *i; while *i < b.len() && b[*i].is_ascii_digit() { *i += 1; } *i > s };
            if !digits(i) { return Err(format!("a number expected at byte {s}")); }
            if b.get(*i) == Some(&b'.') { *i += 1; if !digits(i) { return Err(format!("a fraction expected at byte {}", *i)); } }
            if matches!(b.get(*i), Some(b'e') | Some(b'E')) {
                *i += 1;
                if matches!(b.get(*i), Some(b'+') | Some(b'-')) { *i += 1; }
                if !digits(i) { return Err(format!("an exponent expected at byte {}", *i)); }
            }
            Ok(Json::Num(String::from_utf8_lossy(&b[s..*i]).into_owned()))
        }
        _ => Err(format!("a value expected at byte {}", *i)),
    }
}

fn json_string(b: &[u8], i: &mut usize) -> Result<String, String> {
    *i += 1;
    let mut out: Vec<u8> = Vec::new();
    loop {
        let Some(&c) = b.get(*i) else { return Err("a string is not closed".to_string()) };
        *i += 1;
        match c {
            b'"' => return String::from_utf8(out).map_err(|_| "a string is not UTF-8".to_string()),
            b'\\' => {
                let Some(&e) = b.get(*i) else { return Err("a string is not closed".to_string()) };
                *i += 1;
                match e {
                    b'"' => out.push(b'"'), b'\\' => out.push(b'\\'), b'/' => out.push(b'/'),
                    b'b' => out.push(8), b'f' => out.push(12), b'n' => out.push(b'\n'), b'r' => out.push(b'\r'), b't' => out.push(b'\t'),
                    b'u' => {
                        let hex = |i: &mut usize| -> Result<u32, String> {
                            let h = b.get(*i..*i + 4).ok_or("a \\u escape needs four hex digits")?;
                            *i += 4;
                            u32::from_str_radix(std::str::from_utf8(h).map_err(|_| "bad \\u escape")?, 16).map_err(|_| "bad \\u escape".to_string())
                        };
                        let mut cp = hex(i)?;
                        if (0xD800..0xDC00).contains(&cp) && b.get(*i..*i + 2) == Some(b"\\u") {
                            *i += 2;
                            let lo = hex(i)?;
                            if (0xDC00..0xE000).contains(&lo) { cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00); }
                        }
                        let ch = char::from_u32(cp).unwrap_or('\u{fffd}');
                        let mut tmp = [0u8; 4];
                        out.extend_from_slice(ch.encode_utf8(&mut tmp).as_bytes());
                    }
                    _ => return Err(format!("an unknown escape \\{}", e as char)),
                }
            }
            c if c < 0x20 => return Err("a control character in a string".to_string()),
            c => out.push(c),
        }
    }
}

/// JSON lines: one object a line. The columns are the first object's
/// member names, in order; a later object's members are read by name, one
/// it lacks is empty and one the first lacked is not shown.
struct Jsonl { input: BufReader<Box<dyn Read>>, columns: Vec<String>, first: Option<Vec<(String, Json)>>, child: Option<Child>, line: usize }

impl Jsonl {
    fn open(input: BufReader<Box<dyn Read>>, child: Option<Child>) -> Result<Jsonl, String> {
        let mut j = Jsonl { input, columns: Vec::new(), first: None, child, line: 0 };
        match j.object()? {
            Some(o) => { j.columns = o.iter().map(|(k, _)| k.clone()).collect(); j.first = Some(o); }
            None => finish_child(&mut j.child, false)?,
        }
        Ok(j)
    }

    fn object(&mut self) -> Result<Option<Vec<(String, Json)>>, String> {
        loop {
            let mut line = String::new();
            let n = self.input.read_line(&mut line).map_err(|e| format!("JSON lines: {e}"))?;
            if n == 0 { return Ok(None); }
            self.line += 1;
            let t = line.trim_start_matches('\u{feff}').trim();
            if t.is_empty() { continue; }
            return match Json::parse(t) {
                Ok(Json::Obj(o)) => Ok(Some(o)),
                Ok(_) => Err(format!("JSON lines, line {}: not an object", self.line)),
                Err(e) => Err(format!("JSON lines, line {}: {e}", self.line)),
            };
        }
    }
}

impl Rows for Jsonl {
    fn columns(&self) -> &[String] { &self.columns }
    fn row(&mut self) -> Result<Option<Vec<String>>, String> {
        let o = match self.first.take() { Some(o) => o, None => match self.object()? { Some(o) => o, None => return Ok(None) } };
        Ok(Some(self.columns.iter().map(|c| o.iter().find(|(k, _)| k == c).map(|(_, v)| v.cell()).unwrap_or_default()).collect()))
    }
    fn finish(&mut self, early: bool) -> Result<(), String> { finish_child(&mut self.child, early) }
}

// ------------------------------------------------------------- Arrow IPC stream
//
// The streaming format (https://arrow.apache.org/docs/format/Columnar.html#ipc-streaming-format):
// messages, each a 0xFFFFFFFF continuation (absent before 0.15), an int32
// metadata length, a flatbuffer `Message` padded to 8 bytes and its body;
// a Schema first, then DictionaryBatches and RecordBatches, ending at a
// zero length. A file (`ARROW1` magic) is the same stream after its magic.
// Little-endian, uncompressed; flat columns of the types below, plain or
// dictionary-encoded. Values keep their types as text: integers and
// decimals exactly, floats shortest round-trip, dates and times ISO 8601
// (a timestamp with a zone is a UTC instant, written with `Z`), booleans
// `true`/`false`, binary as hex, null as nothing.

/// A flatbuffer table: its buffer and position.
#[derive(Clone, Copy)]
struct Fb<'a> { b: &'a [u8], pos: usize }

fn rd_u32(b: &[u8], at: usize) -> Result<u32, String> {
    b.get(at..at + 4).map(|s| u32::from_le_bytes([s[0], s[1], s[2], s[3]])).ok_or_else(|| "Arrow: metadata ends early".to_string())
}

impl<'a> Fb<'a> {
    fn root(b: &'a [u8]) -> Result<Fb<'a>, String> { Ok(Fb { b, pos: rd_u32(b, 0)? as usize }) }
    fn field(&self, i: usize) -> Result<Option<usize>, String> {
        let soff = rd_u32(self.b, self.pos)? as i32;
        let vt = (self.pos as i64 - soff as i64) as usize;
        let vlen = self.b.get(vt..vt + 2).map(|s| u16::from_le_bytes([s[0], s[1]])).ok_or("Arrow: bad vtable")? as usize;
        if 4 + 2 * i + 2 > vlen { return Ok(None); }
        let o = self.b.get(vt + 4 + 2 * i..vt + 6 + 2 * i).map(|s| u16::from_le_bytes([s[0], s[1]])).ok_or("Arrow: bad vtable")? as usize;
        Ok(if o == 0 { None } else { Some(self.pos + o) })
    }
    fn int(&self, i: usize, size: usize, default: i64) -> Result<i64, String> {
        match self.field(i)? {
            None => Ok(default),
            Some(at) => {
                let s = self.b.get(at..at + size).ok_or("Arrow: metadata ends early")?;
                Ok(match size { 1 => s[0] as i8 as i64, 2 => i16::from_le_bytes([s[0], s[1]]) as i64,
                    4 => i32::from_le_bytes([s[0], s[1], s[2], s[3]]) as i64,
                    _ => i64::from_le_bytes([s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7]]) })
            }
        }
    }
    fn ubyte(&self, i: usize) -> Result<u8, String> {
        Ok(match self.field(i)? { None => 0, Some(at) => *self.b.get(at).ok_or("Arrow: metadata ends early")? })
    }
    fn deref(&self, at: usize) -> Result<usize, String> { Ok(at + rd_u32(self.b, at)? as usize) }
    fn table(&self, i: usize) -> Result<Option<Fb<'a>>, String> {
        match self.field(i)? { None => Ok(None), Some(at) => Ok(Some(Fb { b: self.b, pos: self.deref(at)? })) }
    }
    fn string(&self, i: usize) -> Result<String, String> {
        match self.field(i)? {
            None => Ok(String::new()),
            Some(at) => {
                let s = self.deref(at)?;
                let n = rd_u32(self.b, s)? as usize;
                let bytes = self.b.get(s + 4..s + 4 + n).ok_or("Arrow: metadata ends early")?;
                Ok(String::from_utf8_lossy(bytes).into_owned())
            }
        }
    }
    /// A vector: its element count and where the elements start.
    fn vector(&self, i: usize) -> Result<(usize, usize), String> {
        match self.field(i)? {
            None => Ok((0, 0)),
            Some(at) => { let s = self.deref(at)?; Ok((rd_u32(self.b, s)? as usize, s + 4)) }
        }
    }
    fn tables(&self, i: usize) -> Result<Vec<Fb<'a>>, String> {
        let (n, start) = self.vector(i)?;
        (0..n).map(|k| { let at = start + 4 * k; Ok(Fb { b: self.b, pos: self.deref(at)? }) }).collect()
    }
    /// A vector of structs of two int64s (FieldNode, Buffer).
    fn pairs(&self, i: usize) -> Result<Vec<(i64, i64)>, String> {
        let (n, start) = self.vector(i)?;
        (0..n).map(|k| {
            let s = self.b.get(start + 16 * k..start + 16 * k + 16).ok_or("Arrow: metadata ends early")?;
            Ok((i64::from_le_bytes(s[0..8].try_into().unwrap()), i64::from_le_bytes(s[8..16].try_into().unwrap())))
        }).collect()
    }
}

#[derive(Clone, Debug)]
enum Ty {
    Null,
    Int { bits: u32, signed: bool },
    Float { precision: i64 },
    Binary { large: bool },
    Utf8 { large: bool },
    Bool,
    Decimal { scale: i64, bits: u32 },
    Date { ms: bool },
    Time { unit: i64, bits: u32 },
    Timestamp { unit: i64, zoned: bool },
    Duration { unit: i64 },
    FixedBinary { width: usize },
}

#[derive(Clone, Debug)]
struct Col { name: String, ty: Ty, dict: Option<(i64, Ty)> }

const TYPE_NAMES: [&str; 27] = ["NONE", "Null", "Int", "FloatingPoint", "Binary", "Utf8", "Bool", "Decimal", "Date", "Time", "Timestamp",
    "Interval", "List", "Struct", "Union", "FixedSizeBinary", "FixedSizeList", "Map", "Duration", "LargeBinary", "LargeUtf8",
    "LargeList", "RunEndEncoded", "BinaryView", "Utf8View", "ListView", "LargeListView"];

fn arrow_type(name: &str, tt: u8, t: Option<Fb>) -> Result<Ty, String> {
    let t = t.map(Ok).unwrap_or_else(|| Err(format!("Arrow column {name}: a type with no table")));
    Ok(match tt {
        1 => Ty::Null,
        2 => { let t = t?; Ty::Int { bits: t.int(0, 4, 0)? as u32, signed: t.ubyte(1)? != 0 } }
        3 => Ty::Float { precision: t?.int(0, 2, 0)? },
        4 => Ty::Binary { large: false },
        5 => Ty::Utf8 { large: false },
        6 => Ty::Bool,
        7 => { let t = t?; Ty::Decimal { scale: t.int(1, 4, 0)?, bits: t.int(2, 4, 128)? as u32 } }
        8 => Ty::Date { ms: t?.int(0, 2, 1)? == 1 },
        9 => { let t = t?; Ty::Time { unit: t.int(0, 2, 1)?, bits: t.int(1, 4, 32)? as u32 } }
        10 => { let t = t?; Ty::Timestamp { unit: t.int(0, 2, 0)?, zoned: !t.string(1)?.is_empty() } }
        15 => Ty::FixedBinary { width: t?.int(0, 4, 0)? as usize },
        18 => Ty::Duration { unit: t?.int(0, 2, 1)? },
        19 => Ty::Binary { large: true },
        20 => Ty::Utf8 { large: true },
        _ => return Err(format!("Arrow column {name} has type {}, which nome's reader does not take (flat columns only: integers, floats, decimals, strings, binary, booleans, dates, times, timestamps, durations)",
            TYPE_NAMES.get(tt as usize).copied().unwrap_or("unknown"))),
    })
}

fn buffers_of(ty: &Ty) -> usize {
    match ty { Ty::Null => 0, Ty::Binary { .. } | Ty::Utf8 { .. } => 3, _ => 2 }
}

/// One decoded batch: the body and, a column, its node and buffers.
struct Batch { body: Vec<u8>, length: usize, cols: Vec<((i64, i64), Vec<(i64, i64)>)> }

impl Batch {
    fn parse(rb: Fb, body: Vec<u8>, types: &[&Ty]) -> Result<Batch, String> {
        if rb.table(3)?.is_some() { return Err("Arrow: a compressed record batch (LZ4/ZSTD), which nome's reader does not take; write it uncompressed".to_string()); }
        let length = rb.int(0, 8, 0)? as usize;
        let nodes = rb.pairs(1)?;
        let bufs = rb.pairs(2)?;
        let (mut n, mut b) = (0, 0);
        let mut cols = Vec::new();
        for t in types {
            let k = buffers_of(t);
            let node = *nodes.get(n).ok_or("Arrow: a record batch with too few field nodes")?;
            let these = bufs.get(b..b + k).ok_or("Arrow: a record batch with too few buffers")?.to_vec();
            for (off, len) in &these {
                if *off < 0 || *len < 0 || (*off + *len) as usize > body.len() { return Err("Arrow: a buffer outside the message body".to_string()); }
            }
            cols.push((node, these));
            n += 1;
            b += k;
        }
        Ok(Batch { body, length, cols })
    }

    fn buf(&self, c: usize, k: usize) -> &[u8] {
        let (off, len) = self.cols[c].1[k];
        &self.body[off as usize..(off + len) as usize]
    }

    fn valid(&self, c: usize, row: usize) -> bool {
        let ((_, nulls), bufs) = &self.cols[c];
        if *nulls == 0 || bufs.is_empty() || bufs[0].1 == 0 { return true; }
        let v = self.buf(c, 0);
        v.get(row >> 3).map(|x| (x >> (row & 7)) & 1 == 1).unwrap_or(true)
    }

    fn fixed(&self, c: usize, row: usize, width: usize) -> Result<&[u8], String> {
        self.buf(c, 1).get(row * width..row * width + width).ok_or_else(|| "Arrow: a value outside its buffer".to_string())
    }

    fn int(&self, c: usize, row: usize, bits: u32, signed: bool) -> Result<i128, String> {
        let s = self.fixed(c, row, (bits / 8) as usize)?;
        Ok(match (bits, signed) {
            (8, true) => s[0] as i8 as i128, (8, false) => s[0] as i128,
            (16, true) => i16::from_le_bytes([s[0], s[1]]) as i128, (16, false) => u16::from_le_bytes([s[0], s[1]]) as i128,
            (32, true) => i32::from_le_bytes(s.try_into().unwrap()) as i128, (32, false) => u32::from_le_bytes(s.try_into().unwrap()) as i128,
            (64, true) => i64::from_le_bytes(s.try_into().unwrap()) as i128, (64, false) => u64::from_le_bytes(s.try_into().unwrap()) as i128,
            _ => return Err(format!("Arrow: an integer of {bits} bits")),
        })
    }

    /// Row `row` of column `c` as its cell's text.
    fn cell(&self, c: usize, row: usize, ty: &Ty) -> Result<String, String> {
        if matches!(ty, Ty::Null) || !self.valid(c, row) { return Ok(String::new()); }
        Ok(match ty {
            Ty::Null => String::new(),
            Ty::Int { bits, signed } => self.int(c, row, *bits, *signed)?.to_string(),
            Ty::Float { precision } => match precision {
                0 => float_text(half(u16::from_le_bytes(self.fixed(c, row, 2)?.try_into().unwrap())) as f64),
                1 => float32_text(f32::from_le_bytes(self.fixed(c, row, 4)?.try_into().unwrap())),
                _ => float_text(f64::from_le_bytes(self.fixed(c, row, 8)?.try_into().unwrap())),
            },
            Ty::Bool => {
                let v = self.buf(c, 1);
                if v.get(row >> 3).map(|x| (x >> (row & 7)) & 1 == 1).ok_or("Arrow: a value outside its buffer")? { "true" } else { "false" }.to_string()
            }
            Ty::Binary { large } | Ty::Utf8 { large } => {
                let w = if *large { 8 } else { 4 };
                let offs = self.buf(c, 1);
                let at = |k: usize| -> Result<usize, String> {
                    let s = offs.get(k * w..k * w + w).ok_or("Arrow: an offset outside its buffer")?;
                    Ok(if *large { i64::from_le_bytes(s.try_into().unwrap()) as usize } else { i32::from_le_bytes(s.try_into().unwrap()) as usize })
                };
                let (a, b) = (at(row)?, at(row + 1)?);
                let data = self.buf(c, 2).get(a..b).ok_or("Arrow: a value outside its buffer")?;
                if matches!(ty, Ty::Utf8 { .. }) { String::from_utf8_lossy(data).into_owned() } else { hex(data) }
            }
            Ty::FixedBinary { width } => hex(self.fixed(c, row, *width)?),
            Ty::Decimal { scale, bits } => decimal_text(self.fixed(c, row, (*bits / 8) as usize)?, *scale),
            Ty::Date { ms } => {
                let days = if *ms { (self.int(c, row, 64, true)? as i64).div_euclid(86_400_000) } else { self.int(c, row, 32, true)? as i64 };
                date_text(days)
            }
            Ty::Time { unit, bits } => {
                let v = self.int(c, row, *bits, true)? as i64;
                let (secs, frac, digits) = split_unit(v, *unit);
                let s = secs.rem_euclid(86_400);
                format!("{:02}:{:02}:{:02}{}", s / 3600, s / 60 % 60, s % 60, fraction(frac, digits))
            }
            Ty::Timestamp { unit, zoned } => {
                let v = self.int(c, row, 64, true)? as i64;
                let (secs, frac, digits) = split_unit(v, *unit);
                let day = secs.div_euclid(86_400);
                let s = secs.rem_euclid(86_400);
                format!("{}T{:02}:{:02}:{:02}{}{}", date_text(day), s / 3600, s / 60 % 60, s % 60, fraction(frac, digits), if *zoned { "Z" } else { "" })
            }
            Ty::Duration { unit } => {
                let v = self.int(c, row, 64, true)? as i64;
                let neg = v < 0;
                let (secs, frac, digits) = split_unit(v.unsigned_abs() as i64, *unit);
                format!("{}PT{}{}S", if neg { "-" } else { "" }, secs, fraction(frac, digits))
            }
        })
    }
}

/// A float's shortest round-trip text (`f32` by its own precision, not its
/// widened `f64`'s), with an exponent only far from 1.
fn float_text(v: f64) -> String {
    if v.is_nan() { return "NaN".to_string(); }
    if v.is_infinite() { return if v > 0.0 { "Infinity".to_string() } else { "-Infinity".to_string() }; }
    let a = v.abs();
    if a != 0.0 && (a >= 1e21 || a < 1e-7) { format!("{:e}", v) } else { format!("{}", v) }
}

fn float32_text(v: f32) -> String {
    if v.is_nan() { return "NaN".to_string(); }
    if v.is_infinite() { return if v > 0.0 { "Infinity".to_string() } else { "-Infinity".to_string() }; }
    let a = v.abs();
    if a != 0.0 && (a >= 1e21 || a < 1e-7) { format!("{:e}", v) } else { format!("{}", v) }
}

fn half(h: u16) -> f32 {
    let s = if h & 0x8000 != 0 { -1.0 } else { 1.0 };
    let e = ((h >> 10) & 0x1f) as i32;
    let m = (h & 0x3ff) as f32;
    s * match e { 0 => m * 2f32.powi(-24), 31 => if m == 0.0 { f32::INFINITY } else { f32::NAN }, _ => (1.0 + m / 1024.0) * 2f32.powi(e - 15) }
}

fn hex(b: &[u8]) -> String { b.iter().map(|x| format!("{x:02x}")).collect() }

/// (whole seconds, the fraction in the unit, the unit's digits).
fn split_unit(v: i64, unit: i64) -> (i64, i64, usize) {
    match unit {
        0 => (v, 0, 0),
        1 => (v.div_euclid(1_000), v.rem_euclid(1_000), 3),
        2 => (v.div_euclid(1_000_000), v.rem_euclid(1_000_000), 6),
        _ => (v.div_euclid(1_000_000_000), v.rem_euclid(1_000_000_000), 9),
    }
}

fn fraction(frac: i64, digits: usize) -> String {
    if frac == 0 || digits == 0 { return String::new(); }
    let s = format!("{:0w$}", frac, w = digits);
    format!(".{}", s.trim_end_matches('0'))
}

/// Days since 1970-01-01 as `YYYY-MM-DD` (proleptic Gregorian; H. Hinnant's civil_from_days).
fn date_text(days: i64) -> String {
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = z.rem_euclid(146_097);
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let y = yoe + era * 400 + if m <= 2 { 1 } else { 0 };
    if (0..=9999).contains(&y) { format!("{y:04}-{m:02}-{d:02}") } else { format!("{}{:04}-{m:02}-{d:02}", if y < 0 { "-" } else { "+" }, y.abs()) }
}

/// A little-endian two's-complement integer of any width, scaled: exactly.
fn decimal_text(le: &[u8], scale: i64) -> String {
    let neg = le.last().map(|b| b & 0x80 != 0).unwrap_or(false);
    // Magnitude as little-endian u32 limbs.
    let mut bytes = le.to_vec();
    if neg {
        let mut carry = 1u16;
        for b in bytes.iter_mut() { let v = (!*b) as u16 + carry; *b = v as u8; carry = v >> 8; }
    }
    let mut limbs: Vec<u32> = bytes.chunks(4).map(|c| { let mut a = [0u8; 4]; a[..c.len()].copy_from_slice(c); u32::from_le_bytes(a) }).collect();
    let mut digits = Vec::new();
    while limbs.iter().any(|&l| l != 0) {
        let mut rem: u64 = 0;
        for l in limbs.iter_mut().rev() { let cur = (rem << 32) | *l as u64; *l = (cur / 10) as u32; rem = cur % 10; }
        digits.push(b'0' + rem as u8);
    }
    if digits.is_empty() { digits.push(b'0'); }
    digits.reverse();
    let mut s = String::from_utf8(digits).unwrap();
    if scale > 0 {
        let sc = scale as usize;
        if s.len() <= sc { s = format!("{}{}", "0".repeat(sc - s.len() + 1), s); }
        s.insert(s.len() - sc, '.');
    } else if scale < 0 && s != "0" {
        s.push_str(&"0".repeat((-scale) as usize));
    }
    if neg && s.bytes().any(|b| b != b'0' && b != b'.') { s.insert(0, '-'); }
    s
}

struct Arrow {
    input: BufReader<Box<dyn Read>>,
    child: Option<Child>,
    cols: Vec<Col>,
    columns: Vec<String>,
    dicts: std::collections::HashMap<i64, Vec<String>>,
    batch: Option<Batch>,
    row: usize,
    ended: bool,
}

impl Arrow {
    fn open(input: BufReader<Box<dyn Read>>, child: Option<Child>) -> Result<Arrow, String> {
        let mut a = Arrow { input, child, cols: Vec::new(), columns: Vec::new(), dicts: Default::default(), batch: None, row: 0, ended: false };
        // A file: its magic (and padding) before the stream.
        if a.input.fill_buf().map_err(|e| format!("Arrow: {e}"))?.starts_with(b"ARROW1") { a.input.consume(8); }
        match a.message()? {
            None => { finish_child(&mut a.child, false)?; return Err("Arrow: the stream is empty (no schema)".to_string()); }
            Some((meta, _)) => {
                let m = Fb::root(&meta)?;
                if m.ubyte(1)? != 1 { return Err("Arrow: the stream does not start with a schema".to_string()); }
                let schema = m.table(2)?.ok_or("Arrow: a schema message with no schema")?;
                if schema.int(0, 2, 0)? != 0 { return Err("Arrow: a big-endian stream".to_string()); }
                for f in schema.tables(1)? {
                    let name = f.string(0)?;
                    let ty = arrow_type(&name, f.ubyte(2)?, f.table(3)?)?;
                    let dict = match f.table(4)? {
                        None => None,
                        Some(d) => {
                            let (bits, signed) = match d.table(1)? { Some(it) => (it.int(0, 4, 32)? as u32, it.ubyte(1)? != 0), None => (32, true) };
                            Some((d.int(0, 8, 0)?, Ty::Int { bits, signed }))
                        }
                    };
                    a.columns.push(name.clone());
                    a.cols.push(Col { name, ty, dict });
                }
            }
        }
        Ok(a)
    }

    /// The next message's metadata and body, or none at the end of the stream.
    fn message(&mut self) -> Result<Option<(Vec<u8>, Vec<u8>)>, String> {
        let mut four = [0u8; 4];
        if !read_full(&mut self.input, &mut four)? { return Ok(None); }
        let mut len = u32::from_le_bytes(four);
        if len == 0xFFFF_FFFF {
            if !read_full(&mut self.input, &mut four)? { return Err("Arrow: the stream ends inside a message".to_string()); }
            len = u32::from_le_bytes(four);
        }
        if len == 0 { return Ok(None); }
        let mut meta = vec![0u8; len as usize];
        if !read_full(&mut self.input, &mut meta)? { return Err("Arrow: the stream ends inside a message".to_string()); }
        let m = Fb::root(&meta)?;
        let body_len = m.int(3, 8, 0)?;
        if !(0..=(1i64 << 40)).contains(&body_len) { return Err("Arrow: a message body of an impossible length".to_string()); }
        let mut body = vec![0u8; body_len as usize];
        if !read_full(&mut self.input, &mut body)? { return Err("Arrow: the stream ends inside a message body".to_string()); }
        Ok(Some((meta, body)))
    }

    /// The next record batch, its dictionaries read on the way; false at the end.
    fn next_batch(&mut self) -> Result<bool, String> {
        loop {
            let Some((meta, body)) = self.message()? else { return Ok(false) };
            let m = Fb::root(&meta)?;
            match m.ubyte(1)? {
                3 => {
                    let rb = m.table(2)?.ok_or("Arrow: a record batch message with no batch")?;
                    let types: Vec<&Ty> = self.cols.iter().map(|c| c.dict.as_ref().map(|d| &d.1).unwrap_or(&c.ty)).collect();
                    self.batch = Some(Batch::parse(rb, body, &types)?);
                    self.row = 0;
                    return Ok(true);
                }
                2 => {
                    let db = m.table(2)?.ok_or("Arrow: a dictionary message with no batch")?;
                    let id = db.int(0, 8, 0)?;
                    let delta = db.ubyte(2)? != 0;
                    let ty = self.cols.iter().find(|c| c.dict.as_ref().map(|d| d.0) == Some(id)).map(|c| c.ty.clone())
                        .ok_or_else(|| format!("Arrow: a dictionary {id} no column uses"))?;
                    let rb = db.table(1)?.ok_or("Arrow: a dictionary batch with no data")?;
                    let batch = Batch::parse(rb, body, &[&ty])?;
                    let values = (0..batch.length).map(|r| batch.cell(0, r, &ty)).collect::<Result<Vec<_>, _>>()?;
                    if delta { self.dicts.entry(id).or_default().extend(values); } else { self.dicts.insert(id, values); }
                }
                _ => {}
            }
        }
    }
}

fn read_full(r: &mut impl Read, buf: &mut [u8]) -> Result<bool, String> {
    let mut got = 0;
    while got < buf.len() {
        match r.read(&mut buf[got..]) {
            Ok(0) => if got == 0 { return Ok(false) } else { return Err("Arrow: the stream ends inside a message".to_string()) },
            Ok(n) => got += n,
            Err(e) if e.kind() == std::io::ErrorKind::Interrupted => {}
            Err(e) => return Err(format!("Arrow: {e}")),
        }
    }
    Ok(true)
}

impl Rows for Arrow {
    fn columns(&self) -> &[String] { &self.columns }
    fn row(&mut self) -> Result<Option<Vec<String>>, String> {
        while !self.ended && self.batch.as_ref().map(|b| self.row >= b.length).unwrap_or(true) {
            if !self.next_batch()? { self.ended = true; }
        }
        if self.ended { return Ok(None); }
        let b = self.batch.as_ref().unwrap();
        let mut out = Vec::with_capacity(self.cols.len());
        for (k, c) in self.cols.iter().enumerate() {
            match &c.dict {
                None => out.push(b.cell(k, self.row, &c.ty)?),
                Some((id, Ty::Int { bits, signed })) => {
                    if !b.valid(k, self.row) { out.push(String::new()); continue; }
                    let i = b.int(k, self.row, *bits, *signed)?;
                    let d = self.dicts.get(id).ok_or_else(|| format!("Arrow column {}: its dictionary {id} has not arrived", c.name))?;
                    out.push(d.get(i as usize).cloned().ok_or_else(|| format!("Arrow column {}: index {i} outside its dictionary", c.name))?);
                }
                Some(_) => return Err(format!("Arrow column {}: a dictionary index that is not an integer", c.name)),
            }
        }
        self.row += 1;
        Ok(Some(out))
    }
    fn finish(&mut self, early: bool) -> Result<(), String> { finish_child(&mut self.child, early) }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn reader(s: &str) -> BufReader<Box<dyn Read>> { BufReader::new(Box::new(std::io::Cursor::new(s.as_bytes().to_vec()))) }

    fn all(r: &mut dyn Rows) -> Vec<Vec<String>> {
        let mut out = Vec::new();
        while let Some(x) = r.row().unwrap() { out.push(x); }
        out
    }

    #[test]
    fn csv_is_rfc_4180() {
        // A BOM, CRLF and LF, a quoted comma, a doubled quote, an embedded
        // CRLF and LF, an empty field, a blank line, a short record, unicode.
        let src = "\u{feff}a,b,c\r\n1,\"x, y\",\"say \"\"hi\"\"\"\r\n2,\"two\r\nlines\nhere\",\n\n3,東京\n\"\",,\"\"";
        let mut c = Csv::open(reader(src), None).unwrap();
        assert_eq!(c.columns(), ["a", "b", "c"]);
        assert_eq!(all(&mut c), vec![
            vec!["1", "x, y", "say \"hi\""],
            vec!["2", "two\r\nlines\nhere", ""],
            vec!["3", "東京"],
            vec!["", "", ""],
        ].into_iter().map(|r| r.into_iter().map(String::from).collect::<Vec<_>>()).collect::<Vec<_>>());
    }

    #[test]
    fn csv_refuses_what_rfc_4180_does_not_allow() {
        for (src, says) in [("a\n\"open", "not closed"), ("a\nx\"y", "a quote inside"), ("a\n\"x\"y", "after a closing quote"), ("a\n1,2", "has 2 fields")] {
            let mut c = Csv::open(reader(src), None).unwrap();
            let e = loop { match c.row() { Err(e) => break e, Ok(None) => panic!("{src:?} was read"), Ok(Some(_)) => {} } };
            assert!(e.contains(says), "{src:?}: {e}");
        }
    }

    #[test]
    fn json_lines_keep_values_as_written() {
        let src = "{\"n\":12345678901234567890.125,\"s\":\"a\\u00e9\\ud83d\\ude00\\n\",\"z\":null,\"t\":true,\"o\":{\"k\":[1,\"x\"]}}\n\n{\"s\":\"only\"}\n";
        let mut j = Jsonl::open(reader(src), None).unwrap();
        assert_eq!(j.columns(), ["n", "s", "z", "t", "o"]);
        let rows = all(&mut j);
        assert_eq!(rows[0], ["12345678901234567890.125", "a\u{e9}\u{1f600}\n", "", "true", "{\"k\":[1,\"x\"]}"]);
        assert_eq!(rows[1], ["", "only", "", "", ""]);
        assert!(Jsonl::open(reader("[1]\n"), None).err().unwrap().contains("not an object"));
    }

    #[test]
    fn decimals_dates_and_times_are_exact() {
        // 2^127 - 1 with scale 4, -2^127, and small values.
        assert_eq!(decimal_text(&i128::MAX.to_le_bytes(), 4), "17014118346046923173168730371588410.5727");
        assert_eq!(decimal_text(&i128::MIN.to_le_bytes(), 0), "-170141183460469231731687303715884105728");
        assert_eq!(decimal_text(&(-5i128).to_le_bytes(), 2), "-0.05");
        assert_eq!(decimal_text(&0i128.to_le_bytes(), 2), "0.00");
        assert_eq!(decimal_text(&12i32.to_le_bytes(), -3), "12000");
        // Days from 1970-01-01, by the proleptic Gregorian calendar.
        for (days, text) in [(0, "1970-01-01"), (-1, "1969-12-31"), (-719_162, "0001-01-01"), (2_932_896, "9999-12-31"), (11_016, "2000-02-29")] {
            assert_eq!(date_text(days), text);
        }
        assert_eq!(fraction(123_000, 6), ".123");
        assert_eq!(fraction(0, 9), "");
        assert_eq!(float32_text(0.1), "0.1");
        assert_eq!(float_text(-0.1), "-0.1");
    }

    #[test]
    fn templates_escape_and_name_columns() {
        let cols: Vec<String> = ["a", "b"].iter().map(|s| s.to_string()).collect();
        let t = compile_template("<td>{b}</td>{{{a}}}", &cols).unwrap();
        let mut out = String::new();
        for p in &t { match p { Piece::Text(s) => out.push_str(s), Piece::Col(i) => escape(["<&>", "'\""][*i], &mut out) } }
        assert_eq!(out, "<td>&#39;&quot;</td>{&lt;&amp;&gt;}");
        assert!(compile_template("{c}", &cols).err().unwrap().contains("no column"));
    }

    /// The Arrow fixtures pyarrow wrote (test/generators/make-arrow.py): a
    /// stream and a file, two batches, every type nome reads, and the cells
    /// pyarrow's values give by the documented rules. `bb cli` names the
    /// directory (NOME_GENERATOR_FIXTURES) and fails without this test's line.
    #[test]
    fn arrow_reads_what_pyarrow_wrote() {
        let Ok(dir) = std::env::var("NOME_GENERATOR_FIXTURES") else { return };
        let want = std::fs::read_to_string(format!("{dir}/cells.expected.json")).unwrap();
        let Json::Obj(want) = Json::parse(&want).unwrap() else { panic!() };
        let cols: Vec<String> = match &want[0].1 { Json::Arr(v) => v.iter().map(Json::cell).collect(), _ => panic!() };
        let rows: Vec<Vec<String>> = match &want[1].1 {
            Json::Arr(v) => v.iter().map(|r| match r { Json::Arr(c) => c.iter().map(Json::cell).collect(), _ => panic!() }).collect(),
            _ => panic!(),
        };
        for f in ["cells.arrows", "cells.arrow"] {
            let bytes = std::fs::read(format!("{dir}/{f}")).unwrap();
            let mut a = Arrow::open(BufReader::new(Box::new(std::io::Cursor::new(bytes))), None).unwrap();
            assert_eq!(a.columns(), &cols[..], "{f}");
            let got = all(&mut a);
            assert_eq!(got.len(), rows.len(), "{f}");
            for (g, w) in got.iter().zip(rows.iter()) {
                for (k, (x, y)) in g.iter().zip(w.iter()).enumerate() { assert_eq!(x, y, "{f}: column {}", cols[k]); }
            }
        }
        println!("arrow fixtures read: {} rows x {} columns, stream and file", rows.len(), cols.len());
    }
}
