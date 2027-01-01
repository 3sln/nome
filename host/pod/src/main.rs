// nome as a BABASHKA POD -- SPEC §8's host layer for a Clojure client.
//
// A POD IS A SUBPROCESS THAT SPEAKS BENCODE over stdin and stdout: the client sends
// `describe`, then `invoke` messages naming a var and carrying its arguments as JSON,
// and the pod answers with a JSON value. That is the whole protocol.
//
// Clients drive expansion and resolution with ordinary requests. A raster
// callback also uses ordinary requests: the engine thread pauses a render,
// and the transport returns the unit to the client as the invoke's reply.

// NO CARGO, SO NO CRATES. Bencode and JSON are written out below, which is a page
// each and less than the cost of being the one arm in this repository that needs a
// dependency resolver. Every other arm is one `rustc`, `cc`, `go`, `javac` or
// `dotnet` call.

use std::cell::RefCell;
use std::collections::HashMap;
use std::io::{Read, Write};
use std::rc::Rc;
use std::sync::{mpsc, Arc};
use std::time::Duration;

// --- bencode ------------------------------------------------------------------
//
// FOUR FORMS AND NO MORE: `i42e`, `5:bytes`, `l...e`, `d...e`. A pod never sees
// anything else, and a decoder that accepted more would be accepting what a client
// cannot send.

#[derive(Debug, Clone)]
enum Ben {
    Int(i64),
    Str(Vec<u8>),
    List(Vec<Ben>),
    Dict(Vec<(Vec<u8>, Ben)>),
}

impl Ben {
    fn get(&self, key: &str) -> Option<&Ben> {
        match self {
            Ben::Dict(kv) => kv.iter().find(|(k, _)| k == key.as_bytes())
                               .map(|(_, v)| v),
            _ => None,
        }
    }

    fn as_str(&self) -> String {
        match self {
            Ben::Str(b) => String::from_utf8_lossy(b).into_owned(),
            _ => String::new(),
        }
    }

    fn write(&self, out: &mut Vec<u8>) {
        match self {
            Ben::Int(n) => {
                out.push(b'i');
                out.extend_from_slice(n.to_string().as_bytes());
                out.push(b'e');
            }
            Ben::Str(b) => {
                out.extend_from_slice(b.len().to_string().as_bytes());
                out.push(b':');
                out.extend_from_slice(b);
            }
            Ben::List(v) => {
                out.push(b'l');
                for x in v {
                    x.write(out);
                }
                out.push(b'e');
            }
            Ben::Dict(kv) => {
                // KEYS SORTED, which bencode requires: a dict is a CANONICAL
                // encoding, so two encoders that disagree about order produce two
                // different byte strings for one value.
                //
                // AND NO CLIENT CAN TELL, which a mutation established: babashka's
                // reader parses a dict without checking the order, so removing the
                // sort changes nothing observable here. It stays because canonical
                // is what the format means -- the moment anything hashes or signs a
                // message, two orders are two messages -- and because a reader that
                // DOES check is a reader this pod would then fail against for a
                // reason nothing here could see.
                let mut kv = kv.clone();
                kv.sort_by(|a, b| a.0.cmp(&b.0));
                out.push(b'd');
                for (k, v) in kv {
                    Ben::Str(k).write(out);
                    v.write(out);
                }
                out.push(b'e');
            }
        }
    }
}

fn bstr(s: &str) -> Ben {
    Ben::Str(s.as_bytes().to_vec())
}

/// Reads one bencoded value from `r`, or `None` at end of input.
///
/// ONE BYTE AT A TIME AND NO BUFFERING OF ITS OWN, because a pod must not read past
/// the message it is answering: the client writes the next one when it is ready, and
/// a reader that grabbed more would block holding bytes it was not asked for.
fn read_ben(r: &mut impl Read) -> Option<Ben> {
    let mut b = [0u8; 1];
    if r.read(&mut b).ok()? == 0 {
        return None;
    }
    read_ben_from(r, b[0])
}

fn read_ben_from(r: &mut impl Read, lead: u8) -> Option<Ben> {
    match lead {
        b'i' => {
            let mut s = String::new();
            loop {
                let c = one(r)?;
                if c == b'e' {
                    break;
                }
                s.push(c as char);
            }
            s.parse().ok().map(Ben::Int)
        }
        b'l' => {
            let mut v = Vec::new();
            loop {
                let c = one(r)?;
                if c == b'e' {
                    break;
                }
                v.push(read_ben_from(r, c)?);
            }
            Some(Ben::List(v))
        }
        b'd' => {
            let mut kv = Vec::new();
            loop {
                let c = one(r)?;
                if c == b'e' {
                    break;
                }
                let k = match read_ben_from(r, c)? {
                    Ben::Str(b) => b,
                    _ => return None,
                };
                let c2 = one(r)?;
                kv.push((k, read_ben_from(r, c2)?));
            }
            Some(Ben::Dict(kv))
        }
        d if d.is_ascii_digit() => {
            let mut n = (d - b'0') as usize;
            loop {
                let c = one(r)?;
                if c == b':' {
                    break;
                }
                if !c.is_ascii_digit() {
                    return None;
                }
                n = n * 10 + (c - b'0') as usize;
            }
            let mut buf = vec![0u8; n];
            let mut read = 0;
            while read < n {
                match r.read(&mut buf[read..]) {
                    Ok(0) => return None,
                    Ok(k) => read += k,
                    Err(_) => return None,
                }
            }
            Some(Ben::Str(buf))
        }
        _ => None,
    }
}

fn one(r: &mut impl Read) -> Option<u8> {
    let mut b = [0u8; 1];
    match r.read(&mut b) {
        Ok(1) => Some(b[0]),
        _ => None,
    }
}

// --- JSON ---------------------------------------------------------------------
//
// THE POD'S `format` IS JSON, so arguments arrive as a JSON array in a bencoded
// string and answers go back the same way. What a client can send is what Clojure
// data becomes: numbers, strings, booleans, null, vectors, maps. Written out here
// because there is no crate to reach for.

#[derive(Debug, Clone)]
enum Json {
    Null,
    Bool(bool),
    Num(f64),
    Str(String),
    Arr(Vec<Json>),
    Obj(Vec<(String, Json)>),
}

impl Json {
    fn i32(&self) -> i32 {
        match self {
            Json::Num(n) => *n as i32,
            _ => 0,
        }
    }
    fn i64(&self) -> i64 {
        match self {
            Json::Num(n) => *n as i64,
            _ => 0,
        }
    }
    fn text(&self) -> String {
        match self {
            Json::Str(s) => s.clone(),
            _ => String::new(),
        }
    }

    fn write(&self, out: &mut String) {
        match self {
            Json::Null => out.push_str("null"),
            Json::Bool(b) => out.push_str(if *b { "true" } else { "false" }),
            Json::Num(n) => {
                // AN INTEGER WITHOUT A POINT, because a Clojure client reading `3.0`
                // gets a DOUBLE where it asked about an element index -- and prints
                // it as `3.0`, which is a different answer from `3`.
                //
                // `{:?}` AND NOT `{}` IS WHAT WOULD BREAK IT, which took two goes to
                // mutate: Rust's `Display` for `2.0` already prints `2`, so a guard
                // that fell through to `{}` was indistinguishable from the guard
                // working. The formatting is the claim, not the branch.
                if n.fract() == 0.0 && n.abs() < 9e15 {
                    out.push_str(&format!("{}", *n as i64));
                } else {
                    out.push_str(&format!("{:?}", n));
                }
            }
            Json::Str(s) => {
                out.push('"');
                for c in s.chars() {
                    match c {
                        '"' => out.push_str("\\\""),
                        '\\' => out.push_str("\\\\"),
                        '\n' => out.push_str("\\n"),
                        '\r' => out.push_str("\\r"),
                        '\t' => out.push_str("\\t"),
                        c if (c as u32) < 0x20 => {
                            out.push_str(&format!("\\u{:04x}", c as u32));
                        }
                        c => out.push(c),
                    }
                }
                out.push('"');
            }
            Json::Obj(v) => {
                out.push('{');
                for (i, (k, x)) in v.iter().enumerate() {
                    if i > 0 { out.push(','); }
                    Json::Str(k.clone()).write(out); out.push(':'); x.write(out);
                }
                out.push('}');
            }
            Json::Arr(v) => {
                out.push('[');
                for (i, x) in v.iter().enumerate() {
                    if i > 0 {
                        out.push(',');
                    }
                    x.write(out);
                }
                out.push(']');
            }
        }
    }
}

fn json_text(j: &Json) -> String {
    let mut s = String::new();
    j.write(&mut s);
    s
}

/// Parses a JSON value. A SUBSET AND IT SAYS SO: what a Clojure client's
/// arguments become. Objects were read and discarded until VT5's scene vars took
/// one (a sequence, settings, an encoder's description); `bb pod` reads them.
fn parse_json(s: &str) -> Json {
    let b: Vec<char> = s.chars().collect();
    let mut i = 0usize;
    let v = pj(&b, &mut i);
    v
}

fn pj(b: &[char], i: &mut usize) -> Json {
    skip_ws(b, i);
    if *i >= b.len() {
        return Json::Null;
    }
    match b[*i] {
        'n' => {
            *i += 4;
            Json::Null
        }
        't' => {
            *i += 4;
            Json::Bool(true)
        }
        'f' => {
            *i += 5;
            Json::Bool(false)
        }
        '"' => {
            *i += 1;
            let mut out = String::new();
            while *i < b.len() && b[*i] != '"' {
                if b[*i] == '\\' && *i + 1 < b.len() {
                    *i += 1;
                    match b[*i] {
                        'n' => out.push('\n'),
                        'r' => out.push('\r'),
                        't' => out.push('\t'),
                        'u' => {
                            let h: String = b[*i + 1..*i + 5].iter().collect();
                            if let Ok(n) = u32::from_str_radix(&h, 16) {
                                if let Some(c) = char::from_u32(n) {
                                    out.push(c);
                                }
                            }
                            *i += 4;
                        }
                        c => out.push(c),
                    }
                } else {
                    out.push(b[*i]);
                }
                *i += 1;
            }
            *i += 1;
            Json::Str(out)
        }
        '[' => {
            *i += 1;
            let mut v = Vec::new();
            loop {
                skip_ws(b, i);
                if *i >= b.len() || b[*i] == ']' {
                    *i += 1;
                    break;
                }
                v.push(pj(b, i));
                skip_ws(b, i);
                if *i < b.len() && b[*i] == ',' {
                    *i += 1;
                }
            }
            Json::Arr(v)
        }
        '{' => {
            // VT5's sequence, settings and encoder arguments are objects.
            *i += 1;
            let mut kv = Vec::new();
            loop {
                skip_ws(b, i);
                if *i >= b.len() || b[*i] == '}' {
                    *i += 1;
                    break;
                }
                let k = pj(b, i).text();
                skip_ws(b, i);
                if *i < b.len() && b[*i] == ':' {
                    *i += 1;
                }
                kv.push((k, pj(b, i)));
                skip_ws(b, i);
                if *i < b.len() && b[*i] == ',' {
                    *i += 1;
                }
            }
            Json::Obj(kv)
        }
        _ => {
            let start = *i;
            while *i < b.len()
                && (b[*i].is_ascii_digit() || b[*i] == '-' || b[*i] == '+'
                    || b[*i] == '.' || b[*i] == 'e' || b[*i] == 'E')
            {
                *i += 1;
            }
            let t: String = b[start..*i].iter().collect();
            Json::Num(t.parse().unwrap_or(0.0))
        }
    }
}

fn skip_ws(b: &[char], i: &mut usize) {
    while *i < b.len() && (b[*i] == ' ' || b[*i] == '\n' || b[*i] == '\t'
                           || b[*i] == '\r' || b[*i] == ',') {
        *i += 1;
    }
}

// --- hex ----------------------------------------------------------------------
//
// BYTES TRAVEL AS HEX, because JSON has no byte string and a resource may be a PNG.
// Hex and not base64 for the reason the corpus uses hex: it is four lines and a
// reader can check it by eye.

fn unhex(s: &str) -> Vec<u8> {
    let b: Vec<u8> = s.bytes().collect();
    let mut out = Vec::with_capacity(b.len() / 2);
    let mut i = 0;
    while i + 1 < b.len() {
        let hi = (b[i] as char).to_digit(16).unwrap_or(0) as u8;
        let lo = (b[i + 1] as char).to_digit(16).unwrap_or(0) as u8;
        out.push(hi * 16 + lo);
        i += 2;
    }
    out
}

// --- what the pod holds -------------------------------------------------------
//
// HANDLES, for the reason the WASM binding has them: a JSON value cannot be a
// `Document`. Indices into tables the pod owns, and a handle that was dropped answers
// as an absent one rather than failing -- a client that reused one gets nothing back,
// not a dead pod.

thread_local! {
    static MEDIA: RefCell<Vec<nome_api::Medium>> = RefCell::new(Vec::new());
    static CONFIGS: RefCell<Vec<nome_api::Config>> = RefCell::new(Vec::new());
    /// D1462: each config's pack log (statuses, events, hook calls).
    static PACK_LOGS: RefCell<std::collections::HashMap<i32, Rc<RefCell<Vec<String>>>>> = RefCell::new(Default::default());
    static ENGINES: RefCell<Vec<nome_api::Engine>> = RefCell::new(Vec::new());
    static DOCS: RefCell<Vec<Option<nome_api::Document>>> = RefCell::new(Vec::new());
    /// D1534: the staged API's projections, by handle (`project`, `emit`,
    /// `projection-drop`).
    static PROJECTIONS: RefCell<Vec<Option<nome_api::Projection>>> = RefCell::new(Vec::new());
    static DRIVERS: RefCell<Vec<Option<nome_api::Driver>>> = RefCell::new(Vec::new());
    /// WHAT THE CLIENT HAS ALREADY FETCHED, per document -- SPEC §5.3 rule 4's cache
    /// is for the RUN, and a run is one document.
    static SUPPLIED: RefCell<HashMap<(i32, String), Option<Vec<u8>>>> =
        RefCell::new(HashMap::new());
    /// AND WHAT THE RESOLVE PHASE WANTED AND COULD NOT HAVE.
    static WANTED: RefCell<HashMap<i32, Vec<String>>> = RefCell::new(HashMap::new());
    static RESOLVING: std::cell::Cell<i32> = std::cell::Cell::new(-1);
    /// THE THINGS THE CLIENT ACQUIRED, by the handle it knows them as -- the values
    /// live in Clojure and the LIFECYCLE lives here, which is SPEC §2.0.2's division.
    static THINGS: RefCell<HashMap<i32, nome_api::Thing>> = RefCell::new(HashMap::new());
    static INCOMING: std::cell::Cell<i32> = std::cell::Cell::new(-1);
    static RELEASED: RefCell<Vec<i32>> = RefCell::new(Vec::new());
}

type RasterAnswer = Result<Vec<u8>, String>;
type Invocation = (String, Vec<Json>);
type PodResult = Result<Json, nome_api::Error>;

enum Reply {
    Done(PodResult),
    Raster(Json, mpsc::Sender<RasterAnswer>),
}

struct RasterSession {
    replies: mpsc::Sender<Reply>,
    notices: Vec<Json>,
    /// A request was handed to the client during this call.
    used: bool,
}

thread_local! {
    static RASTER_SESSION: RefCell<Option<RasterSession>> = const { RefCell::new(None) };
    static RASTER_CONFIGS: RefCell<std::collections::HashSet<i32>> = RefCell::new(Default::default());
}

struct PodRaster {
    name: String,
    caps: Vec<String>,
}

/// The client's raster session: opened at a render's first unit, closed when
/// the render ends, both implied -- the client sees `raster-define` and
/// `raster` requests, tagged with the session's number.
struct PodRasterSession {
    name: String,
    number: u32,
}

thread_local! {
    static RASTER_SESSIONS: std::cell::Cell<u32> = const { std::cell::Cell::new(0) };
}

fn hex(bytes: &[u8]) -> String { bytes.iter().map(|b| format!("{b:02x}")).collect() }
fn num(n: impl Into<f64>) -> Json { Json::Num(n.into()) }
fn text_json(s: &str) -> Json { Json::Str(s.into()) }

/// Sends the client one request (the render's reply) and waits for its
/// `raster-answer`.
fn raster_request(kind: &str, value: Json) -> RasterAnswer {
    let (tx, rx) = mpsc::channel();
    // `try_with`: a scene dropped as the thread ends closes its media sessions
    // after this slot is gone, and that is an error, not a panic.
    RASTER_SESSION.try_with(|slot| {
        let mut slot = slot.borrow_mut();
        let session = slot.as_mut().ok_or("use raster-start for a render with callbacks")?;
        session.used = true;
        let event = raster_event(kind, value, std::mem::take(&mut session.notices));
        session.replies.send(Reply::Raster(event, tx)).map_err(|_| "the raster client disconnected")
    }).map_err(|_| "the raster client is gone")??;
    rx.recv_timeout(Duration::from_secs(300)).map_err(|_| "the raster client did not answer")?
}

impl nome_api::RasterBackend for PodRaster {
    fn name(&self) -> &str { &self.name }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }
    // The client owns the message loop: one call at a time.
    fn concurrency(&self) -> nome_api::RasterConcurrency { nome_api::RasterConcurrency::Serial }

    fn open(&self) -> Result<Box<dyn nome_api::RasterSession>, String> {
        if RASTER_SESSION.with(|slot| slot.borrow().is_none()) { return Err("use raster-start for a render with callbacks".into()); }
        let number = RASTER_SESSIONS.with(|n| { n.set(n.get() + 1); n.get() });
        Ok(Box::new(PodRasterSession { name: self.name.clone(), number }))
    }
}

impl nome_api::RasterSession for PodRasterSession {
    fn define(&self, r: &nome_api::RasterResource) -> Result<(), String> {
        let resource = Json::Obj(vec![
            ("backend".into(), text_json(&self.name)),
            ("session".into(), num(self.number)),
            ("id".into(), Json::Str(r.id.to_string())),
            ("kind".into(), text_json(&r.kind)),
            ("width".into(), num(r.width)),
            ("height".into(), num(r.height)),
            ("flags".into(), num(r.flags)),
            ("data".into(), Json::Str(hex(&r.data))),
        ]);
        raster_request("raster-define", resource).map(|_| ())
    }

    fn render(&self, u: &nome_api::RasterUnit, dst: &mut [u8]) -> Result<(), String> {
        let f = &u.format;
        let damage = match &u.damage {
            None => Json::Null,
            Some(d) => Json::Obj(vec![
                ("previous".into(), Json::Str(d.previous.to_string())),
                ("regions".into(), Json::Arr(d.regions.iter().map(|r| Json::Arr(vec![num(r.x0), num(r.y0), num(r.x1), num(r.y1)])).collect())),
            ]),
        };
        let mut fields = vec![
            ("backend".into(), text_json(&self.name)),
            ("session".into(), num(self.number)),
            ("kind".into(), text_json(&u.kind)),
            ("index".into(), num(u.index)),
            ("width".into(), num(u.width)),
            ("height".into(), num(u.height)),
            ("dpi".into(), num(u.dpi)),
            ("format".into(), Json::Obj(vec![
                ("sample".into(), text_json(&f.sample)),
                ("alpha".into(), text_json(&f.alpha)),
                ("primaries".into(), text_json(&f.primaries)),
                ("transfer".into(), text_json(&f.transfer)),
                ("referenceWhite".into(), num(f.reference_white)),
                ("compositing".into(), text_json(&f.compositing)),
            ])),
            ("surface".into(), Json::Str(u.surface.to_string())),
            ("frame".into(), Json::Str(u.frame.to_string())),
            ("damage".into(), damage),
            ("size".into(), num(dst.len() as f64)),
            ("tape".into(), Json::Str(hex(&u.tape))),
        ];
        // With a damage hint the pixels are the previous frame's.
        if u.damage.is_some() { fields.push(("pixels".into(), Json::Str(hex(dst)))); }
        let drawn = raster_request("raster", Json::Obj(fields))?;
        if drawn.len() != dst.len() {
            return Err(format!("the raster answer was {} bytes, not the {} bytes of the unit", drawn.len(), dst.len()));
        }
        dst.copy_from_slice(&drawn);
        Ok(())
    }

    fn notice(&self, line: &str) {
        RASTER_SESSION.with(|slot| {
            if let Some(session) = slot.borrow_mut().as_mut() {
                session.notices.push(Json::Str(line.into()));
            }
        });
    }
}

fn raster_event(kind: &str, value: Json, notices: Vec<Json>) -> Json {
    Json::Obj(vec![
        ("kind".into(), Json::Str(kind.into())),
        (kind.into(), value),
        ("notices".into(), Json::Arr(notices)),
    ])
}

fn raster_answer(args: &[Json]) -> RasterAnswer {
    if let Some(Json::Str(why)) = args.get(1) {
        return Err(why.clone());
    }
    match args.first() {
        Some(Json::Str(hex)) if hex.len() % 2 == 0 && hex.bytes().all(|b| b.is_ascii_hexdigit()) => Ok(unhex(hex)),
        // An acknowledgement: all a `raster-define` needs.
        None | Some(Json::Null) => Ok(Vec::new()),
        _ => Err("the raster response must be a hex pixel string, nil or an error".into()),
    }
}

// --- scenes and the Encoder port (VT5, VT-160) ----------------------------------
//
// A SCENE IS A HANDLE, as a document is. `scene-encode` runs a built-in encoder
// and answers the file's bytes as hex, as `render` does. A CLIENT'S OWN encoder
// (`encode-start`) and a client's picture callback (`frames-start`) use the
// raster requests' machinery: the engine thread pauses the sequence, the
// transport hands the request (`encoder-open`, `encoder-frame`,
// `encoder-finish`, or `picture`) back as the invoke's reply, and the client's
// `encoder-answer` resumes it. Bytes an answer carries are the encoder's
// output; the `done` reply carries the whole file as hex, so both encodes
// answer alike. Every encoder failure is `encoder-failed` (the host names it).

thread_local! {
    static SCENES: RefCell<Vec<Option<nome_api::Scene>>> = RefCell::new(Vec::new());
}

fn field<'a>(j: &'a Json, key: &str) -> &'a Json {
    match j {
        Json::Obj(kv) => kv.iter().find(|(k, _)| k == key).map(|(_, v)| v).unwrap_or(&Json::Null),
        _ => &Json::Null,
    }
}

fn sequence_of(j: &Json) -> nome_api::Sequence {
    nome_api::Sequence { range: field(j, "range").text(), fps: field(j, "fps").text() }
}

fn settings_of(j: &Json) -> HashMap<String, String> {
    match j {
        Json::Obj(kv) => kv.iter().map(|(k, v)| (k.clone(), match v {
            Json::Str(s) => s.clone(),
            other => json_text(other),
        })).collect(),
        _ => HashMap::new(),
    }
}

fn with_scene<T>(h: i32, f: impl FnOnce(&nome_api::Scene) -> T) -> T {
    SCENES.with(|ss| {
        let ss = ss.borrow();
        match ss.get(h as usize) {
            Some(Some(s)) => f(s),
            _ => ok(Err(nome_api::Error::config("no such pod scene"))),
        }
    })
}

fn picture_json(p: &nome_api::Picture<'_>) -> Json {
    Json::Obj(vec![
        ("index".into(), num(p.index as f64)),
        ("span".into(), num(p.span as f64)),
        ("time".into(), text_json(p.time.as_str())),
        ("width".into(), num(p.width)),
        ("height".into(), num(p.height)),
        ("pixels".into(), Json::Str(hex(p.pixels))),
        ("damage".into(), match p.damage {
            None => Json::Null,
            Some(d) => Json::Arr(d.iter().map(|r| Json::Arr(vec![num(r.x0), num(r.y0), num(r.x1), num(r.y1)])).collect()),
        }),
    ])
}

fn audio_blobs_json(a: &nome_api::AudioPlan) -> Json {
    Json::Arr(a.sources.iter().map(|s| match &s.blob { Some(b) => Json::Str(hex(b)), None => Json::Null }).collect())
}

struct PodEncoder { name: String, formats: Vec<String>, alpha: bool, audio: bool }
struct PodEncoderSession { written: u64 }

fn encoder_request(kind: &str, value: Json, out: &mut dyn std::io::Write) -> Result<u64, String> {
    let bytes = raster_request(kind, value)?;
    out.write_all(&bytes).map_err(|e| e.to_string())?;
    Ok(bytes.len() as u64)
}

impl nome_api::Encoder for PodEncoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> nome_api::EncoderCapabilities {
        nome_api::EncoderCapabilities { formats: self.formats.clone(), alpha: self.alpha, audio: self.audio }
    }
    fn open(&self, info: &nome_api::StreamInfo, out: &mut dyn std::io::Write)
        -> Result<Box<dyn nome_api::EncoderSession>, String> {
        let value = Json::Obj(vec![
            ("name".into(), text_json(&self.name)),
            ("width".into(), num(info.width)),
            ("height".into(), num(info.height)),
            ("fps".into(), text_json(&info.fps)),
            ("start".into(), text_json(info.start.as_str())),
            ("duration".into(), text_json(info.duration.as_str())),
            ("frames".into(), num(info.frames as f64)),
            ("pictures".into(), num(info.pictures as f64)),
            ("dpi".into(), num(info.dpi)),
            ("format".into(), text_json(&info.format.name)),
            // VT7: the plan's canonical JSON as text, and per plan source its
            // bytes as hex (null when the encoder takes no audio).
            ("audio".into(), text_json(&info.audio.json)),
            ("audio-blobs".into(), audio_blobs_json(&info.audio)),
        ]);
        let written = encoder_request("encoder-open", value, out)?;
        Ok(Box::new(PodEncoderSession { written }))
    }
}

impl nome_api::EncoderSession for PodEncoderSession {
    fn frame(&mut self, f: &nome_api::Picture<'_>, out: &mut dyn std::io::Write) -> Result<(), String> {
        self.written += encoder_request("encoder-frame", picture_json(f), out)?;
        Ok(())
    }
    fn finish(&mut self, out: &mut dyn std::io::Write) -> Result<u64, String> {
        self.written += encoder_request("encoder-finish", Json::Obj(Vec::new()), out)?;
        Ok(self.written)
    }
    fn notice(&mut self, sentence: &str) {
        RASTER_SESSION.with(|slot| {
            if let Some(session) = slot.borrow_mut().as_mut() { session.notices.push(Json::Str(sentence.into())); }
        });
    }
}


// --- the MediaDecoder port (VT6, VT-180) -----------------------------------------
//
// A client's own decoder (`config-media-decoder`) is asked through the same
// machinery as an encoder: the scene's media opens at its first frame, so the
// vars that render (`scene-frames`, `scene-close`, and `scene-encode`'s siblings
// `encode-start`/`frames-start`) pause the engine thread, hand the request back
// as the invoke's reply, and resume on the client's `decoder-answer`:
//   decoder-open  {name, session, url, blob (hex)}  -> answer {duration (text or
//                  nil), width, height, fps, hasAudio, primaries, transfer}
//   decoder-frame {session, time, width, height, format}
//                  -> answer {time, width, height, format, pixels (hex or nil)},
//                  or nil for an absent frame
//   decoder-close {session}                          -> answer nil
// An error answer (the second argument, a sentence) is the decoder's failure:
// `media-decoder-failed`, returned, never a crash. The one worker thread is
// inside the render, so these run serially (`config-threads` above 1 is refused).

thread_local! {
    static DECODER_CONFIGS: RefCell<std::collections::HashSet<i32>> = RefCell::new(Default::default());
    static DECODER_SESSIONS: std::cell::Cell<u32> = const { std::cell::Cell::new(0) };
}

struct PodDecoder { name: String, caps: Vec<String> }
struct PodMediaSession { number: u32, info: nome_api::MediaInfo }

/// What a `decoder-answer` carried: its JSON, as bytes (nil is none).
fn decoder_request(kind: &str, value: Json) -> Result<Json, String> {
    let bytes = raster_request(kind, value)?;
    if bytes.is_empty() { return Ok(Json::Null); }
    Ok(parse_json(&String::from_utf8_lossy(&bytes)))
}

impl nome_api::MediaDecoder for PodDecoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> Vec<String> { self.caps.clone() }
    fn open(&self, blob: &[u8], url: &str) -> Result<Box<dyn nome_api::MediaSession>, String> {
        let number = DECODER_SESSIONS.with(|n| { n.set(n.get() + 1); n.get() });
        let a = decoder_request("decoder-open", Json::Obj(vec![
            ("name".into(), text_json(&self.name)),
            ("session".into(), num(number)),
            ("url".into(), text_json(url)),
            ("blob".into(), Json::Str(hex(blob))),
        ]))?;
        let duration = match field(&a, "duration") {
            Json::Str(t) if !t.is_empty() => Some(nome_api::Time::parse(t).map_err(|e| e.to_string())?),
            _ => None,
        };
        let info = nome_api::MediaInfo {
            duration,
            width: field(&a, "width").i32().max(0) as u32,
            height: field(&a, "height").i32().max(0) as u32,
            fps: field(&a, "fps").text(),
            has_audio: matches!(field(&a, "hasAudio"), Json::Bool(true)),
            primaries: field(&a, "primaries").text(),
            transfer: field(&a, "transfer").text(),
        };
        Ok(Box::new(PodMediaSession { number, info }))
    }
}

impl nome_api::MediaSession for PodMediaSession {
    fn info(&self) -> nome_api::MediaInfo { self.info.clone() }
    fn frame(&mut self, req: &nome_api::MediaRequest) -> Result<nome_api::MediaFrame, String> {
        let a = decoder_request("decoder-frame", Json::Obj(vec![
            ("session".into(), num(self.number)),
            ("time".into(), text_json(req.time.as_str())),
            ("width".into(), num(req.width)),
            ("height".into(), num(req.height)),
            ("format".into(), text_json(&req.format.name)),
        ]))?;
        let pixels = match field(&a, "pixels") {
            Json::Str(h) if h.len() % 2 == 0 && h.bytes().all(|b| b.is_ascii_hexdigit()) => Some(unhex(h)),
            Json::Str(_) => return Err("the frame's pixels are not a hex string".into()),
            _ => None,
        };
        let time = match field(&a, "time") {
            Json::Str(t) => nome_api::Time::parse(t).map_err(|e| e.to_string())?,
            _ => req.time.clone(),
        };
        Ok(nome_api::MediaFrame {
            time,
            width: field(&a, "width").i32().max(0) as u32,
            height: field(&a, "height").i32().max(0) as u32,
            format: field(&a, "format").text(),
            pixels,
        })
    }
    fn close(&mut self) -> Result<(), String> {
        decoder_request("decoder-close", Json::Obj(vec![("session".into(), num(self.number))])).map(|_| ())
    }
    fn notice(&mut self, sentence: &str) {
        RASTER_SESSION.with(|slot| {
            if let Some(session) = slot.borrow_mut().as_mut() { session.notices.push(Json::Str(sentence.into())); }
        });
    }
}

/// A `decoder-answer`: its value as JSON bytes (nil is none), or the sentence
/// of the error the client answered with.
fn decoder_answer(args: &[Json]) -> RasterAnswer {
    if let Some(Json::Str(why)) = args.get(1) { return Err(why.clone()); }
    match args.first() {
        None | Some(Json::Null) => Ok(Vec::new()),
        Some(v) => Ok(json_text(v).into_bytes()),
    }
}

struct PodProvider;

impl nome_api::Provider for PodProvider {
    fn acquire(&self, _key: &str, _options: Option<nome_api::Thing>)
               -> Option<nome_api::Thing> {
        let h = INCOMING.with(|c| c.replace(-1));
        if h < 0 {
            return None;
        }
        Some(THINGS.with(|t| {
            t.borrow_mut().entry(h).or_insert_with(|| Rc::new(h) as nome_api::Thing)
                .clone()
        }))
    }

    fn release(&self, thing: nome_api::Thing) {
        if let Some(h) = thing.downcast_ref::<i32>() {
            RELEASED.with(|r| r.borrow_mut().push(*h));
            THINGS.with(|t| {
                t.borrow_mut().remove(h);
            });
        }
    }
}

fn with_doc<T>(h: i32, absent: T,
               f: impl FnOnce(&mut nome_api::Document) -> T) -> T {
    DOCS.with(|ds| {
        let mut ds = ds.borrow_mut();
        match ds.get_mut(h as usize) {
            Some(Some(d)) => f(d),
            _ => absent,
        }
    })
}

fn with_driver<T>(h: i32, absent: T,
                  f: impl FnOnce(&mut nome_api::Driver) -> T) -> T {
    DRIVERS.with(|ds| {
        let mut ds = ds.borrow_mut();
        match ds.get_mut(h as usize) {
            Some(Some(x)) => f(x),
            _ => absent,
        }
    })
}

// --- the vars -----------------------------------------------------------------

/// Every var the pod offers, in one place, so `describe` and `invoke` cannot disagree
/// about what exists -- which is the same argument `host/api-differences.txt` makes
/// about two halves of one surface.
const VARS: &[&str] = &[
    "capabilities", "config", "config-sheet", "config-base-url", "config-viewport",
    "config-expander", "config-resolver", "config-provider",
    "engine", "expand", "parse", "settle", "resolve",
    "config-setting", "config-limit", "config-attach", "config-output-intent", "config-files", "config-http", "medium", "render", "project", "emit", "projection-drop",
    "config-hyphenation", "config-segmentation", "config-pack", "config-fixed-entropy", "config-threads",
    "config-packs", "config-pack-log", "config-pack-status",
    "driver", "driver-next", "driver-apply", "driver-drop",
    "config-raster-backend", "raster-start", "raster-answer",
    "scene", "scene-diagnostics", "scene-size", "scene-drop", "scene-encode", "scene-audio",
    "encode-start", "frames-start", "encoder-answer",
    "config-media-decoder", "scene-frames", "scene-close", "decoder-answer",
    "generator-window-open", "generator-window-feed", "generator-window-take",
    "config-generator", "generator-open", "generator-chunk", "generator-apply", "generator-failed",
    "driver-force", "driver-pending", "driver-has-expander", "driver-path",
    "is-custom", "live", "resource",
    "deferred", "wanted", "supply", "supply-absent",
    "acquire", "release", "release-all", "released", "outstanding",
    "elements", "document-element", "quirks", "tag-name", "attr",
    "child-text", "shadow-text", "shadow-root", "value",
    "registry-comment", "expanded", "expanded-state", "resource-bytes",
    "lazy-eligibility", "note-reach",
    "drop",
];

fn describe() -> Ben {
    Ben::Dict(vec![
        (b"format".to_vec(), bstr("json")),
        (b"namespaces".to_vec(), Ben::List(vec![Ben::Dict(vec![
            (b"name".to_vec(), bstr("pod.nome")),
            (b"vars".to_vec(), Ben::List(
                VARS.iter()
                    .map(|v| Ben::Dict(vec![(b"name".to_vec(), bstr(v))]))
                    .collect())),
        ])])),
        (b"ops".to_vec(), Ben::Dict(vec![
            (b"shutdown".to_vec(), Ben::Dict(vec![])),
        ])),
    ])
}

/// An engine `Result` in the pod: the value, or the error carried to the
/// reply (D1484) -- `ex-message` its sentence, `ex-data` its kind and name.
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| std::panic::resume_unwind(Box::new(e)))
}

fn invoke(var: &str, a: &[Json]) -> Json {
    let arg = |i: usize| -> &Json { a.get(i).unwrap_or(&Json::Null) };
    match var {
        "capabilities" => Json::Obj(vec![("version".into(), Json::Str("0.0.0-dev".into()))]),
        "config" => CONFIGS.with(|c| {
            let mut c = c.borrow_mut();
            c.push(nome_api::Config::new());
            Json::Num((c.len() - 1) as f64)
        }),
        "config-setting" | "config-limit" => {
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(arg(0).i32() as usize) {
                    if var == "config-setting" { ok(k.setting(&arg(1).text(), &arg(2).text())); }
                    else { ok(k.limit(&arg(1).text(), arg(2).i32())); }
                }
            });
            Json::Null
        }
        // THE ENTROPY PORT FIXED, FOR TESTS (D1415): config, seed as a decimal
        // string (a JSON number cannot carry 64 bits). An encrypting emit then
        // reads the seed's eight bytes, little-endian, repeated.
        "config-raster-backend" => {
            let id = arg(0).i32();
            let name = arg(1).text();
            let caps = match arg(2) {
                Json::Arr(words) => words.iter().map(Json::text).collect(),
                _ => Vec::new(),
            };
            CONFIGS.with(|c| {
                let mut configs = c.borrow_mut();
                let Some(config) = configs.get_mut(id as usize) else {
                    return ok(Err(nome_api::Error::config("no such pod config")));
                };
                if name.is_empty() {
                    config.raster_backend(None);
                    RASTER_CONFIGS.with(|ids| ids.borrow_mut().remove(&id));
                } else {
                    config.raster_backend(Some(Arc::new(PodRaster { name, caps })));
                    config.executor(None);
                    RASTER_CONFIGS.with(|ids| ids.borrow_mut().insert(id));
                }
                Json::Null
            })
        }
        "raster-start" => {
            let name = arg(0).text();
            match arg(1) {
                Json::Arr(args) if name == "render" || name == "emit" => invoke(&name, args),
                _ => ok(Err(nome_api::Error::config("raster-start expects render or emit and its argument vector"))),
            }
        }
        "raster-answer" => ok(Err(nome_api::Error::config("no raster request is pending"))),
        // VT5: a scene (engine source timeline-or-nil), a handle.
        "scene" => {
            let (eng, src) = (arg(0).i32(), arg(1).text());
            let tl = match arg(2) { Json::Str(t) => Some(t.clone()), _ => None };
            let made = ENGINES.with(|e| e.borrow().get(eng as usize).map(|e| e.scene(&src, tl.as_deref())));
            match made {
                None => ok(Err(nome_api::Error::config("no such pod engine"))),
                Some(r) => {
                    let sc = ok(r);
                    SCENES.with(|ss| {
                        let mut ss = ss.borrow_mut();
                        ss.push(Some(sc));
                        Json::Num((ss.len() - 1) as f64)
                    })
                }
            }
        }
        "scene-diagnostics" => with_scene(arg(0).i32(), |sc| Json::Arr(sc.diagnostics().into_iter().map(|d| Json::Obj(vec![
            ("name".into(), Json::Str(d.name)), ("severity".into(), Json::Str(d.severity)),
            ("message".into(), Json::Str(d.message)), ("cue".into(), Json::Str(d.cue)),
            ("pointer".into(), Json::Str(d.pointer)), ("line".into(), num(d.line)), ("col".into(), num(d.col)),
        ])).collect())),
        "scene-size" => with_scene(arg(0).i32(), |sc| { let (w, h) = sc.size(); Json::Arr(vec![num(w), num(h)]) }),
        "scene-drop" => {
            SCENES.with(|ss| { if let Some(slot) = ss.borrow_mut().get_mut(arg(0).i32() as usize) { *slot = None; } });
            Json::Null
        }
        // (scene-encode scene seq settings name): a built-in encoder's file, hex.
        "scene-encode" => {
            let (seq, set) = (sequence_of(arg(1)), settings_of(arg(2)));
            let enc = ok(nome_api::BuiltinEncoder::new(&arg(3).text()));
            with_scene(arg(0).i32(), |sc| {
                let mut b = Vec::new();
                ok(sc.encode(&seq, &set, &enc, &mut b));
                Json::Str(hex(&b))
            })
        }
        // VT7: (scene-audio scene seq): {json blobs}, the plan's canonical JSON
        // text and each source's bytes as hex.
        "scene-audio" => {
            let seq = sequence_of(arg(1));
            with_scene(arg(0).i32(), |sc| {
                let plan = ok(sc.audio(&seq));
                Json::Obj(vec![("json".into(), text_json(&plan.json)), ("blobs".into(), audio_blobs_json(&plan))])
            })
        }
        // (encode-start scene seq settings {name formats alpha audio}): the client's
        // encoder, through `encoder-open`/`-frame`/`-finish` requests.
        "encode-start" => {
            let (seq, set, e) = (sequence_of(arg(1)), settings_of(arg(2)), arg(3));
            let formats = match field(e, "formats") {
                Json::Arr(v) if !v.is_empty() => v.iter().map(Json::text).collect(),
                _ => vec!["rgba8".to_string()],
            };
            let alpha = !matches!(field(e, "alpha"), Json::Bool(false));
            let audio = matches!(field(e, "audio"), Json::Bool(true));
            let name = match field(e, "name") { Json::Str(n) => n.clone(), _ => "client".to_string() };
            let enc = PodEncoder { name, formats, alpha, audio };
            with_scene(arg(0).i32(), |sc| {
                let mut b = Vec::new();
                ok(sc.encode(&seq, &set, &enc, &mut b));
                Json::Str(hex(&b))
            })
        }
        // (frames-start scene seq settings): a `picture` request a picture,
        // answered nil to go on; an error answer stops the sequence.
        "frames-start" => {
            let (seq, set) = (sequence_of(arg(1)), settings_of(arg(2)));
            with_scene(arg(0).i32(), |sc| {
                ok(sc.frames(&seq, &set, |p| match raster_request("picture", picture_json(p)) {
                    Ok(_) => Ok(()),
                    // The client's sentence is the error: a nome sentence keeps
                    // its name and kind; any other is kind config (the caller's),
                    // never internal, which means a bug in nome.
                    Err(why) => {
                        let e = nome_api::Error::diagnosed(&why);
                        Err(if e.kind() == nome_api::ErrorKind::Internal { nome_api::Error::config(&why) } else { e })
                    }
                }));
                Json::Null
            })
        }
        "encoder-answer" => ok(Err(nome_api::Error::config("no encoder or picture request is pending"))),
        // VT6: (config-media-decoder config name [capabilities]) installs a client
        // decoder (a blank name removes it); see the port's comment above.
        "config-media-decoder" => {
            let id = arg(0).i32();
            let name = arg(1).text();
            let caps = match arg(2) {
                Json::Arr(words) => words.iter().map(Json::text).collect(),
                _ => Vec::new(),
            };
            CONFIGS.with(|c| {
                let mut configs = c.borrow_mut();
                let Some(config) = configs.get_mut(id as usize) else {
                    return ok(Err(nome_api::Error::config("no such pod config")));
                };
                if name.is_empty() {
                    config.media_decoder(None);
                    DECODER_CONFIGS.with(|ids| ids.borrow_mut().remove(&id));
                } else {
                    config.media_decoder(Some(Arc::new(PodDecoder { name, caps })));
                    DECODER_CONFIGS.with(|ids| ids.borrow_mut().insert(id));
                }
                Json::Null
            })
        }
        // VT6: (scene-frames scene [times] settings): the frames' bytes, each hex,
        // the decoder's requests handed back on the way.
        "scene-frames" => {
            let set = settings_of(arg(2));
            let times: Vec<nome_api::Time> = match arg(1) {
                Json::Arr(ts) => ts.iter().map(|t| ok(nome_api::Time::parse(&t.text()))).collect(),
                _ => Vec::new(),
            };
            with_scene(arg(0).i32(), |sc| {
                let mut frames = vec![Json::Null; times.len()];
                ok(sc.render_frames(&times, &set, |i, f| { frames[i] = Json::Str(hex(f)); false }));
                Json::Arr(frames)
            })
        }
        // VT6: (scene-close scene) closes the scene's media sessions: a
        // `decoder-close` request each, an error answer `media-decoder-failed`.
        "scene-close" => with_scene(arg(0).i32(), |sc| { ok(sc.close()); Json::Null }),
        "decoder-answer" => ok(Err(nome_api::Error::config("no decoder request is pending"))),
        "config-fixed-entropy" => {
            let seed = arg(1).text();
            let seed: i64 = match seed.trim().parse() {
                Ok(s) => s,
                Err(_) => panic!("config-fixed-entropy: `{seed}` is not a 64-bit integer"),
            };
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(arg(0).i32() as usize) { k.fixed_entropy(seed); }
            });
            Json::Null
        }
        // WHERE A RENDER'S INDEPENDENT UNITS RUN (PP0, D1472): config, a
        // worker count for the stock pool; 0 or 1 is the serial default. The
        // bytes are the same at any count.
        "config-threads" => {
            let k = arg(1).i32();
            if k < 0 { panic!("config-threads: {k} is not 0 (serial) or more"); }
            let id = arg(0).i32();
            if k > 1 && RASTER_CONFIGS.with(|ids| ids.borrow().contains(&id)) {
                ok::<()>(Err(nome_api::Error::config("a pod raster backend requires serial execution")));
            }
            if k > 1 && DECODER_CONFIGS.with(|ids| ids.borrow().contains(&id)) {
                ok::<()>(Err(nome_api::Error::config("a pod media decoder requires serial execution")));
            }
            CONFIGS.with(|c| {
                if let Some(cfg) = c.borrow_mut().get_mut(id as usize) { cfg.threads(k as usize); }
            });
            Json::Null
        }
        // The press's ICC profile (B13): config, profile (text of its bytes).
        "config-output-intent" => {
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(arg(0).i32() as usize) {
                    ok(k.output_intent(arg(1).text().as_bytes()));
                }
            });
            Json::Null
        }
        // A file the PDF carries (D1300): config, name, data (text), mime,
        // relationship, description, modified.
        "config-attach" => {
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(arg(0).i32() as usize) {
                    ok(k.attach(&arg(1).text(), arg(2).text().as_bytes(), &arg(3).text(), &arg(4).text(),
                             &arg(5).text(), &arg(6).text()));
                }
            });
            Json::Null
        }
        // Registered dictionaries and resource packs (SPEC 5.3, B15; B22):
        // config, tag, format, hex bytes -- or config, hex bytes for a pack.
        // Hex as `supply`'s resources are, because a pack is binary. A
        // refusal is an error carrying kin's reason; the config is unchanged.
        "config-hyphenation" | "config-segmentation" | "config-pack" => {
            let outcome = CONFIGS.with(|c| match c.borrow_mut().get_mut(arg(0).i32() as usize) {
                Some(k) => match var {
                    "config-hyphenation" => k.hyphenation(&arg(1).text(), &arg(2).text(), &unhex(&arg(3).text())),
                    "config-segmentation" => k.segmentation(&arg(1).text(), &arg(2).text(), &unhex(&arg(3).text())),
                    _ => k.pack(&unhex(&arg(1).text())),
                },
                None => Err(nome_api::Error::config("nome: no such config")),
            });
            ok(outcome);
            Json::Null
        }
        // PACK REQUESTS (B15, D1462): config, mode ("never", "cache",
        // "auto"), policy -- the hook's answer to every request: "fetch",
        // "decline", "defer", or "ship" (fetch what nome may redistribute,
        // decline the rest: the CLI's policy without a prompt) -- cache
        // directory (null: the `nome` command's, "": none), mirrors (a list)
        // and replace, then (D1473) required: true makes a request that ends
        // without its bytes fail the render (`pack-required: ...`), then
        // (D1478) the cache's size cap in bytes. A pod
        // cannot call back, so the hook is a policy and the statuses, events
        // and notes are a log (`config-pack-log`).
        "config-packs" => {
            use nome_api::packs::*;
            let mode = match arg(1).text().as_str() { "never" => Mode::Never, "cache" => Mode::Cache, "auto" => Mode::Auto,
                m => panic!("nome: pack mode `{m}`: never, cache or auto") };
            let policy = arg(2).text();
            if !["fetch", "decline", "defer", "ship"].contains(&policy.as_str()) {
                panic!("nome: pack policy `{policy}`: fetch, decline, defer or ship");
            }
            let mut p = Packs::new().mode(mode).required(matches!(arg(6), Json::Bool(true))).fetcher(http_fetcher());
            // D1478: the cache's size cap in bytes (absent, null or 0: none).
            if let Json::Num(n) = arg(7) { if *n > 0.0 { p = p.cache_limit(*n as u64); } }
            if let Json::Str(d) = arg(3) { p = p.cache_dir(if d.is_empty() { None } else { Some(d.into()) }); }
            if let Json::Arr(list) = arg(4) {
                let names: Vec<String> = list.iter().map(|m| m.text()).collect();
                let refs: Vec<&str> = names.iter().map(String::as_str).collect();
                if !refs.is_empty() { p = p.mirrors(&refs, matches!(arg(5), Json::Bool(true))); }
            }
            let cfg = arg(0).i32();
            let log: Rc<RefCell<Vec<String>>> = Default::default();
            let l = log.clone();
            p = p.on_pack_needed(move |r: &PackRequest| {
                l.borrow_mut().push(format!("hook {} {} {} {}", r.pack, r.kind, r.tag, r.licence));
                match policy.as_str() {
                    "fetch" => PackDecision::Fetch,
                    "ship" if r.redistributable => PackDecision::Fetch,
                    "defer" => PackDecision::Defer,
                    _ => PackDecision::Decline,
                }
            });
            let l = log.clone();
            p = p.on_pack_status(move |st: &PackStatus| l.borrow_mut().push(format!("status {} {} {}", st.pack, st.state.name(), st.source)));
            let l = log.clone();
            p = p.on_pack_event(move |e: &PackEvent| {
                if e.kind != PackEventKind::Progress { l.borrow_mut().push(format!("event {} {} {}", e.kind as i32, e.pack, e.mirror)); }
                false
            });
            PACK_LOGS.with(|logs| logs.borrow_mut().insert(cfg, log));
            CONFIGS.with(|c| if let Some(k) = c.borrow_mut().get_mut(cfg as usize) { k.packs(Some(Rc::new(p))); });
            Json::Null
        }
        // The log a config's pack requests left since the last call, drained:
        // {"log": [...], "notes": [...]}.
        "config-pack-log" => {
            let cfg = arg(0).i32();
            let log = PACK_LOGS.with(|logs| logs.borrow().get(&cfg).map(|l| std::mem::take(&mut *l.borrow_mut()))).unwrap_or_default();
            let notes = CONFIGS.with(|c| c.borrow().get(cfg as usize).and_then(|k| k.packs_of()).map(|p| p.take_notes())).unwrap_or_default();
            Json::Obj(vec![("log".into(), Json::Arr(log.into_iter().map(Json::Str).collect())),
                           ("notes".into(), Json::Arr(notes.into_iter().map(Json::Str).collect()))])
        }
        // D1483: what a config's pack requests came to, not drained: {"summary":
        // "packs: 3 requested, ...", "status": "<the JSON snapshot>"} (kin's
        // `pq-status-report`); both empty with no Packs.
        "config-pack-status" => {
            let cfg = arg(0).i32();
            let (summary, status) = CONFIGS.with(|c| c.borrow().get(cfg as usize).and_then(|k| k.packs_of())
                .map(|p| (p.summary(), p.status_json()))).unwrap_or_default();
            Json::Obj(vec![("summary".into(), Json::Str(summary)), ("status".into(), Json::Str(status))])
        }
        "medium" => MEDIA.with(|ms| {
            let mut ms = ms.borrow_mut();
            ms.push(nome_api::Medium { inline: arg(0).i32(), first_room: arg(1).i32(),
                next_room: arg(2).i32(), mode: arg(3).i32(), dir: arg(4).i32() });
            Json::Num((ms.len() - 1) as f64)
        }),
        // Emitted bytes use the same hex transport as supplied resources.
        "render" => ENGINES.with(|es| MEDIA.with(|ms| {
            match (es.borrow().get(arg(0).i32() as usize),
                   ms.borrow().get(arg(2).i32() as usize)) {
                (Some(e), Some(m)) => {
                    let bytes = ok(e.render(&arg(1).text(), *m));
                    Json::Str(bytes.iter().map(|b| format!("{:02x}", b)).collect())
                }
                _ => Json::Null,
            }
        })),
        // D1534: THE STAGED API'S TWO STEPS, as every other SDK spells them:
        // (project engine doc medium) answers a projection's handle, and
        // (emit engine projection doc) its bytes (hex). Until D1534 `emit` took
        // (engine doc medium) and did both, so a client could not read a
        // projection's warnings before emitting, nor emit one projection again.
        "project" => ENGINES.with(|es| MEDIA.with(|ms| {
            match (es.borrow().get(arg(0).i32() as usize),
                   ms.borrow().get(arg(2).i32() as usize)) {
                (Some(e), Some(m)) => match with_doc(arg(1).i32(), None, |d| Some(ok(e.project(d, *m)))) {
                    Some(p) => PROJECTIONS.with(|ps| {
                        let mut ps = ps.borrow_mut();
                        ps.push(Some(p));
                        Json::Num((ps.len() - 1) as f64)
                    }),
                    None => Json::Num(-1.0),
                },
                _ => Json::Num(-1.0),
            }
        })),
        "emit" => ENGINES.with(|es| {
            let es = es.borrow();
            let Some(e) = es.get(arg(0).i32() as usize) else { return Json::Null };
            PROJECTIONS.with(|ps| {
                let mut ps = ps.borrow_mut();
                let Some(Some(p)) = ps.get_mut(arg(1).i32() as usize) else { return Json::Null };
                match with_doc(arg(2).i32(), None, |d| Some(ok(e.emit(p, d)))) {
                    Some(b) => Json::Str(b.iter().map(|b| format!("{:02x}", b)).collect()),
                    None => Json::Null,
                }
            })
        }),
        "projection-drop" => {
            PROJECTIONS.with(|ps| { if let Some(slot) = ps.borrow_mut().get_mut(arg(0).i32() as usize) { *slot = None; } });
            Json::Null
        }
        "config-sheet" => {
            let (cfg, css, origin) = (arg(0).i32(), arg(1).text(), arg(2).i32());
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.sheet(&css, origin);
                }
            });
            Json::Null
        }
        "config-base-url" => {
            let (cfg, url) = (arg(0).i32(), arg(1).text());
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.base_url = url;
                }
            });
            Json::Null
        }
        "config-files" => {
            let (cfg,root)=(arg(0).i32(),arg(1).text());
            let extensions=match arg(2) {Json::Arr(values)=>{let items:Vec<_>=values.iter().map(Json::text).collect();let joined=items.join("\n");if !items.is_empty()&&joined.is_empty(){"\n".to_owned()}else{joined}},value=>value.text()};
            CONFIGS.with(|c| {if let Some(k)=c.borrow_mut().get_mut(cfg as usize) {
                let ext:Vec<_>=extensions.lines().collect();let resolver=resources::files(&root,&ext);
                k.resolver("file",move |u|resolver(u));}});
            Json::Null
        }
        "config-http" => {
            let cfg=arg(0).i32();let mut options=resources::HttpOptions::default();
            options.allow_hosts=match arg(1) {Json::Arr(values)=>values.iter().map(Json::text).collect(),value=>value.text().lines().map(str::to_owned).collect()};
            if arg(2).i32()!=0 {options.max_bytes=arg(2).i32();}if arg(3).i32()!=0 {options.timeout=arg(3).i32();}
            if let Json::Num(n)=arg(4) {if *n>=0.0 {options.max_redirects=*n as i32;}}
            options.deny_private_addrs=match arg(5) {Json::Bool(b)=>*b,Json::Num(n)=>*n!=0.0,_=>true};
            CONFIGS.with(|c| {if let Some(k)=c.borrow_mut().get_mut(cfg as usize) {
                let resolver:std::rc::Rc<dyn Fn(&str)->resources::Outcome>=std::rc::Rc::from(resources::http(options));
                for scheme in ["http","https"] {let r=resolver.clone();k.resolver(scheme,move |u|r(u));}}});
            Json::Null
        }
        "config-viewport" => {
            let (cfg, w, h) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.viewport_width = w;
                    k.viewport_height = h;
                }
            });
            Json::Null
        }
        // THE TAG AND NOT THE FUNCTION, which is the WASM binding's asymmetry for the
        // same reason: `xd-next` decides what is PENDING from the registry and the
        // document's own record is written from it, so the pod must know the tag and
        // the version token even though the code that answers lives in Clojure.
        "config-expander" => {
            let (cfg, tag) = (arg(0).i32(), arg(1).text());
            let tok = match arg(2) {
                Json::Str(s) => Some(s.clone()),
                _ => None,
            };
            fn answers_nothing(_: &mut nome_api::Context) -> nome_api::Answer {
                nome_api::Answer::default()
            }
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.expander(&tag, answers_nothing, tok.as_deref());
                }
            });
            Json::Null
        }
        // A DEFERRING RESOLVER, because a pod cannot ask the client a question while
        // answering one: it says NOT YET (SPEC §5.3 rule 8), the client fetches
        // between rounds and supplies, and `resolve` is called again.
        "config-resolver" => {
            let (cfg, scheme) = (arg(0).i32(), arg(1).text());
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.resolver(&scheme, |u: &str| {
                        let h = RESOLVING.with(|c| c.get());
                        let key = (h, u.to_string());
                        let have = SUPPLIED.with(|s| s.borrow().get(&key).cloned());
                        match have {
                            Some(Some(b)) => resources::Outcome::Found(b),
                            Some(None) => resources::Outcome::Absent,
                            None => {
                                WANTED.with(|w| {
                                    let mut w = w.borrow_mut();
                                    let v = w.entry(h).or_insert_with(Vec::new);
                                    if !v.iter().any(|x| x == u) {
                                        v.push(u.to_string());
                                    }
                                });
                                resources::Outcome::Deferred
                            }
                        }
                    });
                }
            });
            Json::Null
        }
        "config-provider" => {
            let cfg = arg(0).i32();
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.provider(Rc::new(PodProvider));
                }
            });
            Json::Null
        }
        "engine" => {
            let cfg = arg(0).i32();
            let made = CONFIGS.with(|c| {
                c.borrow().get(cfg as usize).map(nome_api::Engine::new)
            });
            match made {
                None => Json::Num(-1.0),
                Some(e) => ENGINES.with(|es| {
                    let mut es = es.borrow_mut();
                    es.push(e);
                    Json::Num((es.len() - 1) as f64)
                }),
            }
        }
        "expand" | "parse" => {
            let (eng, src) = (arg(0).i32(), arg(1).text());
            let d = ENGINES.with(|e| {
                let e = e.borrow();
                e.get(eng as usize).map(|engine| {
                    if var == "expand" { ok(engine.expand(&src)) }
                    else { ok(engine.parse(&src)) }
                })
            });
            match d {
                None => Json::Num(-1.0),
                Some(doc) => DOCS.with(|ds| {
                    let mut ds = ds.borrow_mut();
                    ds.push(Some(doc));
                    Json::Num((ds.len() - 1) as f64)
                }),
            }
        }
        "settle" => {
            let (eng, h) = (arg(0).i32(), arg(1).i32());
            ENGINES.with(|e| {
                if let Some(engine) = e.borrow().get(eng as usize) {
                    with_doc(h, (), |d| ok(engine.settle(d)));
                }
            });
            Json::Null
        }
        "resolve" => {
            let (eng, h) = (arg(0).i32(), arg(1).i32());
            RESOLVING.with(|c| c.set(h));
            let n = ENGINES.with(|e| {
                let e = e.borrow();
                match e.get(eng as usize) {
                    None => -1,
                    Some(engine) => with_doc(h, -1, |d| ok(d.resolve(engine))),
                }
            });
            RESOLVING.with(|c| c.set(-1));
            Json::Num(n as f64)
        }
        "driver" => {
            let (eng, h) = (arg(0).i32(), arg(1).i32());
            let dr = ENGINES.with(|e| {
                let e = e.borrow();
                match e.get(eng as usize) {
                    None => None,
                    Some(engine) => with_doc(h, None, |d| Some(engine.driver(d))),
                }
            });
            match dr {
                None => Json::Num(-1.0),
                Some(x) => DRIVERS.with(|ds| {
                    let mut ds = ds.borrow_mut();
                    ds.push(Some(x));
                    Json::Num((ds.len() - 1) as f64)
                }),
            }
        }
        "driver-next" => {
            let (dr, h) = (arg(0).i32(), arg(1).i32());
            Json::Num(with_driver(dr, -1, |x| with_doc(h, -1, |d| x.next(d))) as f64)
        }
        "driver-apply" => {
            let (dr, h, el) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            let (sh, kd, st) = (arg(3).text(), arg(4).text(), arg(5).text());
            with_driver(dr, (), |x| {
                with_doc(h, (), |d| {
                    x.apply(d, el, sh.as_bytes(), kd.as_bytes(), st.as_bytes())
                })
            });
            Json::Null
        }
        // GENERATORS (BG3b, SPEC §2.0.5), for a client that owns the loop: the
        // client's row source answers, the pod assembles and charges. The tag is
        // registered as an expander's is (the registry, the token, `driver-next`
        // pending it). When `driver-next` names a generator's element, the client
        // opens its source and calls `generator-open` with the frame (answering
        // `want`, the rows nome would like next), `generator-chunk` with each
        // chunk (answering the next `want`; a `generated-bytes` or `work` breach
        // is the call's error), closes its source and calls `generator-apply`;
        // when its source fails it closes it and calls `generator-failed`, whose
        // error is the `generator-failed` refusal in kin's words. Close is the
        // client's, on every path (`finally`).
        "config-generator" => {
            let (cfg, tag) = (arg(0).i32(), arg(1).text());
            let tok = match arg(2) {
                Json::Str(s) => Some(s.clone()),
                _ => None,
            };
            fn answers_nothing(_: &mut nome_api::Context) -> nome_api::Answer {
                nome_api::Answer::default()
            }
            CONFIGS.with(|c| {
                if let Some(k) = c.borrow_mut().get_mut(cfg as usize) {
                    k.expander(&tag, answers_nothing, tok.as_deref());
                }
            });
            Json::Null
        }
        // (generator-open engine doc el head tail state) and (generator-chunk
        // engine doc el chunk): charged under the engine's limits.
        "generator-window-open" => {
            let (eng, h, el) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            let frame = nome_api::Frame { head: arg(5).text(), tail: arg(6).text(), state: arg(7).text() };
            Json::Num(ENGINES.with(|es| MEDIA.with(|ms| {
                match (es.borrow().get(eng as usize), ms.borrow().get(arg(3).i32() as usize)) {
                    (Some(e), Some(m)) => with_doc(h, -1, |d| d.window_open(e, el, arg(4).text(), *m, frame)),
                    _ => -1,
                }
            })) as f64)
        }
        "generator-window-feed" => {
            let (eng, h) = (arg(0).i32(), arg(1).i32());
            let chunk = if matches!(arg(2), Json::Null) { None } else { Some(arg(2).text()) };
            // -4, rows that differ from an earlier pass's (B38), is never
            // an answer: its error is the refusal, `generator-failed`.
            let status = ENGINES.with(|es| match es.borrow().get(eng as usize) {
                Some(e) => with_doc(h, -1, |d| d.window_feed(e, chunk, false)),
                None => -1,
            });
            if status == -4 {
                if let Some(err) = with_doc(h, None, |d| d.window_failure()) { std::panic::panic_any(err) }
            }
            Json::Num(status as f64)
        }
        "generator-window-take" => with_doc(arg(0).i32(), Json::Null, |d| {
            Json::Str(d.window_take().iter().map(|b| format!("{:02x}", b)).collect())
        }),
        "generator-open" => {
            let (eng, h, el) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            let (head, tail, state) = (arg(3).text(), arg(4).text(), arg(5).text());
            Json::Num(ENGINES.with(|es| match es.borrow().get(eng as usize) {
                Some(e) => with_doc(h, -1, |d| d.generator_open(e, el, &head, &tail, &state) as i64),
                None => -1,
            }) as f64)
        }
        "generator-chunk" => {
            let (eng, h, el, chunk) = (arg(0).i32(), arg(1).i32(), arg(2).i32(), arg(3).text());
            Json::Num(ENGINES.with(|es| match es.borrow().get(eng as usize) {
                Some(e) => with_doc(h, -1, |d| d.generator_chunk(e, el, &chunk)),
                None => -1,
            }) as f64)
        }
        "generator-apply" => {
            let (dr, h, el) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            with_driver(dr, (), |x| {
                with_doc(h, (), |d| {
                    let (sh, st) = d.generator_answer(el).unwrap_or_default();
                    let (sh, st) = if d.live(el) == 1 { (sh, st) } else { (String::new(), String::new()) };
                    x.apply(d, el, sh.as_bytes(), b"", st.as_bytes())
                })
            });
            Json::Null
        }
        // (generator-failed doc el at cause): `at` a chunk index, or "opening" /
        // "closing"; never answers -- its error is the refusal.
        "generator-failed" => {
            let (h, el) = (arg(0).i32(), arg(1).i32());
            let at = match arg(2) {
                Json::Str(s) if s == "opening" => crate::nome::bulkgen::gr_at_open(),
                Json::Str(s) if s == "closing" => crate::nome::bulkgen::gr_at_close(),
                v => v.i32(),
            };
            let cause = arg(3).text();
            let tag = with_doc(h, String::new(), |d| { d.generator_drop(el); d.tag_name(el) });
            std::panic::panic_any(nome_api::generator_failed(&tag, at, &cause))
        }
        // `ctx.expand`'s ONE STEP, for a client that owns the loop: which element to
        // run now in order to satisfy a request for another. OUTERMOST FIRST (SPEC
        // §2.0.2), so a client loops -- and a cycle answers `xd-cycle`'s -2, which
        // is a REFUSAL and not an outcome.
        "driver-force" => {
            let (dr, h, node) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            Json::Num(with_driver(dr, -1,
                |x| with_doc(h, -1, |d| x.force(d, node))) as f64)
        }
        "driver-pending" => {
            let (dr, h, node) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            Json::Bool(with_driver(dr, 0,
                |x| with_doc(h, 0, |d| x.pending(d, node))) == 1)
        }
        "driver-has-expander" => {
            let (dr, h, node) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            Json::Bool(with_driver(dr, 0,
                |x| with_doc(h, 0, |d| x.has_expander(d, node))) == 1)
        }
        "driver-path" => {
            let v = with_driver(arg(0).i32(), Vec::new(), |x| x.path());
            Json::Arr(v.into_iter().map(|e| Json::Num(e as f64)).collect())
        }
        "is-custom" => {
            let node = arg(1).i32();
            Json::Bool(with_doc(arg(0).i32(), 0, |d| d.is_custom(node)) == 1)
        }
        "live" => {
            let el = arg(1).i32();
            Json::Bool(with_doc(arg(0).i32(), 0, |d| d.live(el)) == 1)
        }
        // A RESOURCE, AS HEX OR NULL -- SPEC §2.0.2's fourth point. `-1` is not an
        // answer here: the deferring resolver may say NOT YET, and a client that got
        // a number back could not tell that from empty bytes. So a want that has not
        // been supplied answers `null` after recording itself in `wanted`, and the
        // client supplies and asks again.
        "resource" => {
            let (eng, h, r) = (arg(0).i32(), arg(1).i32(), arg(2).text());
            RESOLVING.with(|c| c.set(h));
            let ok = ENGINES.with(|e| e.borrow().get(eng as usize).is_some());
            let out = if ok {
                with_doc(h, None, |d| Some(d.resource(&r)))
            } else {
                None
            };
            RESOLVING.with(|c| c.set(-1));
            match out {
                Some(resources::Outcome::Found(b)) => {
                    // TWO DIGITS PER BYTE, ALWAYS. The zero padding is what makes
                    // the string decodable in pairs -- and NO FIXTURE CAN SEE IT,
                    // because every resource in `test/engine/expanders.txt` is text
                    // and no byte of it is below 0x10. A resource with a tab or a
                    // newline in it would; there is not one, and this says so rather
                    // than leaving a mutation to find out.
                    let mut hex = String::with_capacity(b.len() * 2);
                    for x in &b {
                        hex.push_str(&format!("{:02x}", x));
                    }
                    Json::Str(hex)
                }
                _ => Json::Null,
            }
        }
        "driver-drop" => {
            let dr = arg(0).i32();
            DRIVERS.with(|ds| {
                if let Some(slot) = ds.borrow_mut().get_mut(dr as usize) {
                    *slot = None;
                }
            });
            Json::Null
        }
        "deferred" => Json::Num(with_doc(arg(0).i32(), 0, |d| d.deferred()) as f64),
        "wanted" => {
            let h = arg(0).i32();
            let urls = WANTED.with(|w| w.borrow_mut().remove(&h).unwrap_or_default());
            Json::Arr(urls.into_iter().map(Json::Str).collect())
        }
        "supply" => {
            let (h, url, hex) = (arg(0).i32(), arg(1).text(), arg(2).text());
            SUPPLIED.with(|s| {
                s.borrow_mut().insert((h, url), Some(unhex(&hex)));
            });
            Json::Null
        }
        "supply-absent" => {
            let (h, url) = (arg(0).i32(), arg(1).text());
            SUPPLIED.with(|s| {
                s.borrow_mut().insert((h, url), None);
            });
            Json::Null
        }
        "acquire" => {
            let (h, handle, key) = (arg(0).i32(), arg(1).i32(), arg(2).text());
            INCOMING.with(|c| c.set(handle));
            let got = with_doc(h, false, |d| d.acquire(&key, None).is_some());
            INCOMING.with(|c| c.set(-1));
            Json::Bool(got)
        }
        "release" => {
            let (h, handle) = (arg(0).i32(), arg(1).i32());
            let thing = THINGS.with(|t| t.borrow().get(&handle).cloned());
            if let Some(t) = thing {
                with_doc(h, (), |d| d.release(&t));
            }
            Json::Null
        }
        "release-all" => {
            with_doc(arg(0).i32(), (), |d| d.release_all());
            Json::Null
        }
        "released" => {
            let v = RELEASED.with(|r| std::mem::take(&mut *r.borrow_mut()));
            Json::Arr(v.into_iter().map(|h| Json::Num(h as f64)).collect())
        }
        "outstanding" => {
            Json::Num(with_doc(arg(0).i32(), 0, |d| d.outstanding()) as f64)
        }
        "elements" => {
            let v = with_doc(arg(0).i32(), Vec::new(), |d| d.elements());
            Json::Arr(v.into_iter().map(|e| Json::Num(e as f64)).collect())
        }
        "document-element" => {
            Json::Num(with_doc(arg(0).i32(), -1, |d| d.document_element()) as f64)
        }
        "quirks" => Json::Bool(with_doc(arg(0).i32(), false, |d| d.quirks())),
        "tag-name" => {
            let el = arg(1).i32();
            Json::Str(with_doc(arg(0).i32(), String::new(), |d| d.tag_name(el)))
        }
        "attr" => {
            let (el, name) = (arg(1).i32(), arg(2).text());
            Json::Str(with_doc(arg(0).i32(), String::new(),
                               |d| d.attr(el, &name)))
        }
        "child-text" => {
            let el = arg(1).i32();
            Json::Str(with_doc(arg(0).i32(), String::new(), |d| d.child_text(el)))
        }
        "shadow-text" => {
            let el = arg(1).i32();
            Json::Str(with_doc(arg(0).i32(), String::new(), |d| d.shadow_text(el)))
        }
        "shadow-root" => {
            let el = arg(1).i32();
            Json::Num(with_doc(arg(0).i32(), -1, |d| d.shadow_root(el)) as f64)
        }
        "value" => {
            let (el, prop) = (arg(1).i32(), arg(2).text());
            Json::Str(with_doc(arg(0).i32(), String::new(),
                               |d| d.value(el, &prop)))
        }
        "registry-comment" => {
            Json::Str(with_doc(arg(0).i32(), String::new(),
                               |d| d.registry_comment()))
        }
        "expanded" => {
            let el = arg(1).i32();
            Json::Num(with_doc(arg(0).i32(), 0, |d| d.expanded(el)) as f64)
        }
        "expanded-state" => {
            let el = arg(1).i32();
            Json::Str(with_doc(arg(0).i32(), String::new(),
                               |d| d.expanded_state(el)))
        }
        "resource-bytes" => {
            Json::Num(with_doc(arg(0).i32(), 0i64, |d| d.resource_bytes()) as f64)
        }
        // The lazy-expansion diagnostic (BG2a, D1642; SPEC 2.0.4), after `resolve`.
        "lazy-eligibility" => {
            let (eng, h) = (arg(0).i32(), arg(1).i32());
            Json::Str(ENGINES.with(|e| {
                let e = e.borrow();
                match e.get(eng as usize) {
                    None => String::new(),
                    Some(engine) => with_doc(h, String::new(), |d| d.lazy_eligibility(engine)),
                }
            }))
        }
        // `ctx.expand`/`ctx.state` from a requester naming a target: the client
        // owns those two, so it says so (BG2a, D1642).
        "note-reach" => {
            let (h, requester, target) = (arg(0).i32(), arg(1).i32(), arg(2).i32());
            with_doc(h, (), |d| d.note_reach(requester, target));
            Json::Null
        }
        "drop" => {
            let h = arg(0).i32();
            DOCS.with(|ds| {
                if let Some(slot) = ds.borrow_mut().get_mut(h as usize) {
                    *slot = None;
                }
            });
            SUPPLIED.with(|s| s.borrow_mut().retain(|(k, _), _| *k != h));
            WANTED.with(|w| {
                w.borrow_mut().remove(&h);
            });
            Json::Null
        }
        _ => Json::Null,
    }
}

fn caught_invoke(name: &str, args: &[Json]) -> PodResult {
    std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| invoke(name, args)))
        .map_err(|p| {
            if let Some(e) = p.downcast_ref::<nome_api::Error>() {
                return e.clone();
            }
            let message = p.downcast_ref::<String>().map(String::as_str)
                .or_else(|| p.downcast_ref::<&str>().copied())
                .unwrap_or("nome stopped and said nothing");
            nome_api::Error::diagnosed(message)
        })
}

fn dispatch(calls: mpsc::Receiver<Invocation>, replies: mpsc::Sender<Reply>) {
    while let Ok((name, args)) = calls.recv() {
        let raster = name == "raster-start" || name == "encode-start" || name == "frames-start"
            || name == "scene-frames" || name == "scene-close";
        // `scene-encode` answers the file's hex as it always did; only when a
        // client decoder was asked during it (VT6) does it answer as `done`.
        let maybe = name == "scene-encode";
        if raster || maybe {
            RASTER_SESSION.with(|slot| *slot.borrow_mut() = Some(RasterSession {
                replies: replies.clone(), notices: Vec::new(), used: false,
            }));
        }
        let mut result = caught_invoke(&name, &args);
        if raster || maybe {
            let session = RASTER_SESSION.with(|slot| slot.borrow_mut().take());
            let used = session.as_ref().map_or(false, |s| s.used);
            let notices = session.map(|session| session.notices).unwrap_or_default();
            if raster || used {
                result = result.map(|value| raster_event("done", value, notices));
            }
        }
        if replies.send(Reply::Done(result)).is_err() { break }
    }
}

fn invoke_reply(id: &str, result: PodResult) -> Ben {
    let mut fields = vec![(b"id".to_vec(), bstr(id))];
    let mut status = vec![bstr("done")];
    match result {
        Ok(value) => fields.push((b"value".to_vec(), bstr(&json_text(&value)))),
        Err(err) => {
            let data = json_text(&Json::Obj(vec![
                ("kind".into(), Json::Str(err.kind().as_str().into())),
                ("name".into(), Json::Str(err.name().into())),
            ]));
            fields.push((b"ex-message".to_vec(), bstr(err.message())));
            fields.push((b"ex-data".to_vec(), bstr(&data)));
            status.push(bstr("error"));
        }
    }
    fields.push((b"status".to_vec(), Ben::List(status)));
    Ben::Dict(fields)
}

fn main() {
    let mut stdin = std::io::stdin().lock();
    let mut stdout = std::io::stdout().lock();
    let (calls, requests) = mpsc::channel();
    let (answers, replies) = mpsc::channel();
    let worker = std::thread::spawn(move || dispatch(requests, answers));
    let mut pending: Option<mpsc::Sender<RasterAnswer>> = None;
    while let Some(msg) = read_ben(&mut stdin) {
        let op = msg.get("op").map(Ben::as_str).unwrap_or_default();
        let reply = match op.as_str() {
            "describe" => describe(),
            "invoke" => {
                let id = msg.get("id").map(Ben::as_str).unwrap_or_default();
                let var = msg.get("var").map(Ben::as_str).unwrap_or_default();
                let name = var.rsplit('/').next().unwrap_or("").to_string();
                let args = msg.get("args").map(Ben::as_str).unwrap_or_default();
                let args = match parse_json(&args) {
                    Json::Arr(v) => v,
                    other => vec![other],
                };
                let result = if (name == "raster-answer" || name == "encoder-answer" || name == "decoder-answer") && pending.is_some() {
                    if let Some(tx) = pending.take() {
                        let _ = tx.send(if name == "decoder-answer" { decoder_answer(&args) } else { raster_answer(&args) });
                    }
                    replies.recv()
                } else if pending.is_some() {
                    Ok(Reply::Done(Err(nome_api::Error::config("answer the pending raster request before invoking another var"))))
                } else {
                    if calls.send((name, args)).is_err() { break }
                    replies.recv()
                };
                match result {
                    Ok(Reply::Done(value)) => invoke_reply(&id, value),
                    Ok(Reply::Raster(unit, answer)) => {
                        pending = Some(answer);
                        invoke_reply(&id, Ok(unit))
                    }
                    Err(_) => break,
                }
            }
            _ => break,
        };
        let mut out = Vec::new();
        reply.write(&mut out);
        if stdout.write_all(&out).and_then(|_| stdout.flush()).is_err() { break }
    }
    drop(pending);
    drop(calls);
    drop(replies);
    let _ = worker.join();
}
