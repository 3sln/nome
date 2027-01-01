//! VT6: `--decoder`, the CLI's MediaDecoder (SPEC-VT 4). nome decodes no
//! media; a scene's `<video>` pictures come from a program.
//!
//! `--decoder exec:["PROGRAM","ARG",...]` -- THE EXEC CONTRACT, version 1:
//!
//! * One persistent process a media source, started when the scene opens the
//!   source, with the argv run with no shell and its placeholders replaced:
//!   `{input}` is the path of a temporary file holding the source's bytes
//!   (what the Resource port loaded for the element's `src`; the decoder is
//!   never handed a URL to fetch) and `{url}` the source's URL. The file is
//!   removed when the source is closed.
//! * The process first writes one line to its standard output:
//!   `nome-media 1 duration=<D> width=<W> height=<H> fps=<F> audio=<0|1>`,
//!   D an exact time (`4s`, `2.5s`, `1001/24000s`) or `-` (unknown: the
//!   medium never ends), F `N/D`, `N` or `-`. Keys may come in any order;
//!   unknown keys are ignored; a missing key is unknown (duration, fps) or 0.
//! * For each picture nome writes one line to its standard input:
//!   `frame <T> <w> <h>`, T the media time in nome's exact canonical text
//!   (`0.5s`, `1001/24000s`) and w x h the size nome would draw it at (a
//!   hint: the answer may be any size, nome scales it). The process answers
//!   with one line, then (for `ok`) the pixels:
//!   - `ok <PTS> <w'> <h'>` and exactly w' * h' * 4 bytes of straight
//!     (un-premultiplied) RGBA8, rows top to bottom: the frame with the
//!     greatest presentation time <= T, and PTS that time, exact;
//!   - `none`: no picture at T (the element shows its poster, or nothing);
//!   - `error <message>`: the render fails with `media-decoder-failed`.
//! * When the scene is closed nome closes the process's standard input and
//!   waits for it. A non-zero exit, a malformed line, an early end of output
//!   or an `error` answer is `media-decoder-failed`, with what the program
//!   said (its message, or the tail of its standard error).
//!
//! `--decoder ffmpeg` (or `exec:ffmpeg`, a bare program named ffmpeg, no
//! arguments) is the stock recipe, in this file rather than a script: see
//! [`Ffmpeg`].

use std::io::{BufRead, BufReader, Read, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::Arc;

use nome::{MediaDecoder, MediaFrame, MediaInfo, MediaRequest, MediaSession, Time};

use crate::exec;
use crate::json::Json;

/// What `--decoder VALUE` names.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Spec {
    /// The stock ffmpeg recipe, with the ffmpeg program to run (ffprobe is
    /// looked for beside it).
    Ffmpeg(String),
    /// A program speaking the exec contract.
    Exec(Vec<String>),
}

/// `--decoder NAME|exec:[...]`: the argv rule `--encoder` and
/// `--generator` have; `ffmpeg` and a bare `exec:` program named ffmpeg are
/// the stock recipe.
pub fn parse(value: &str) -> Result<Spec, String> {
    if value == "ffmpeg" { return Ok(Spec::Ffmpeg("ffmpeg".into())); }
    let Some(cmd) = value.strip_prefix("exec:") else {
        return Err(format!("--decoder {value}: say ffmpeg or exec:[\"PROGRAM\",\"ARG\",...] (nome decodes no media itself)"));
    };
    let argv = exec::parse_argv("--decoder", value, cmd)?;
    let bare = !cmd.trim_start().starts_with('[');
    if bare && argv.len() == 1 && Path::new(&argv[0]).file_name().map_or(false, |n| n == "ffmpeg" || n == "ffmpeg.exe") {
        return Ok(Spec::Ffmpeg(argv[0].clone()));
    }
    Ok(Spec::Exec(argv))
}

/// The decoder a spec makes.
pub fn make(spec: &Spec) -> Arc<dyn MediaDecoder> {
    match spec {
        Spec::Ffmpeg(p) => Arc::new(Ffmpeg { ffmpeg: p.clone() }),
        Spec::Exec(argv) => Arc::new(ExecDecoder { argv: argv.clone() }),
    }
}

// ------------------------------------------------------------ the source's bytes on disk

/// The temporary file a source's bytes are in, removed when dropped.
struct TempInput(PathBuf);

impl TempInput {
    fn write(blob: &[u8], url: &str) -> Result<TempInput, String> {
        static N: AtomicUsize = AtomicUsize::new(0);
        // THE URL'S EXTENSION IS KEPT, which some demuxers' probing reads.
        let tail = url.split(['?', '#']).next().unwrap_or("").rsplit('/').next().unwrap_or("");
        let ext = tail.rsplit_once('.').map(|(_, e)| e).filter(|e| !e.is_empty() && e.len() <= 8 && e.chars().all(|c| c.is_ascii_alphanumeric()));
        let name = format!("nome-media-{}-{}{}", std::process::id(), N.fetch_add(1, Ordering::Relaxed),
                           ext.map(|e| format!(".{e}")).unwrap_or_default());
        let path = std::env::temp_dir().join(name);
        std::fs::write(&path, blob).map_err(|e| format!("{}: {e}", path.display()))?;
        Ok(TempInput(path))
    }
    fn path(&self) -> String { self.0.to_string_lossy().into_owned() }
}

impl Drop for TempInput {
    fn drop(&mut self) { let _ = std::fs::remove_file(&self.0); }
}

/// `N/D` in lowest terms as nome's exact time text `N/Ds` (`Ns` when D is 1).
fn exact_time(n: i128, d: i128) -> Result<Time, String> {
    if d == 0 { return Err("a time over zero".into()); }
    let (mut n, mut d) = if d < 0 { (-n, -d) } else { (n, d) };
    let g = gcd(n.abs(), d);
    if g > 1 { n /= g; d /= g; }
    let text = if d == 1 { format!("{n}s") } else { format!("{n}/{d}s") };
    Time::parse(&text).map_err(|e| e.to_string())
}

fn gcd(mut a: i128, mut b: i128) -> i128 {
    while b != 0 { (a, b) = (b, a % b); }
    a.max(1)
}

/// A time's text (`2.5s`, `1001/24000s`, `250ms`) as an exact N/D of seconds.
fn ratio(t: &str) -> Option<(i128, i128)> {
    let (t, scale) = if let Some(v) = t.strip_suffix("ms") { (v, 1000) } else { (t.strip_suffix('s').unwrap_or(t), 1) };
    if let Some((n, d)) = t.split_once('/') {
        return Some((n.trim().parse().ok()?, d.trim().parse::<i128>().ok()? * scale));
    }
    let neg = t.starts_with('-');
    let t = t.trim_start_matches(['-', '+']);
    let (whole, frac) = t.split_once('.').unwrap_or((t, ""));
    let mut den: i128 = scale;
    for _ in frac.chars() { den *= 10; }
    let n: i128 = format!("{}{}", if whole.is_empty() { "0" } else { whole }, frac).parse().ok()?;
    Some((if neg { -n } else { n }, den))
}

// ------------------------------------------------------------ exec:[...]

/// `--decoder exec:[...]`: a program speaking the contract above.
pub struct ExecDecoder { argv: Vec<String> }

struct ExecSession {
    child: exec::Child,
    stdin: Option<std::process::ChildStdin>,
    out: BufReader<Box<dyn Read + Send>>,
    info: MediaInfo,
    _input: TempInput,
    /// The first failure; every later call answers it.
    failed: Option<String>,
}

impl MediaDecoder for ExecDecoder {
    fn name(&self) -> String { format!("exec:{}", self.argv[0]) }
    fn capabilities(&self) -> Vec<String> { vec!["video".into()] }
    fn open(&self, blob: &[u8], url: &str) -> Result<Box<dyn MediaSession>, String> {
        let input = TempInput::write(blob, url)?;
        let argv: Vec<String> = self.argv.iter().map(|a| a.replace("{input}", &input.path()).replace("{url}", url)).collect();
        let mut child = exec::Child::spawn(&argv, true)?;
        let stdin = child.stdin()?;
        let out = BufReader::new(child.stdout()?);
        let mut s = ExecSession { child, stdin: Some(stdin), out, info: MediaInfo::default(), _input: input, failed: None };
        let line = s.line()?;
        match parse_header(&line) {
            Ok(info) => s.info = info,
            Err(e) => return Err(s.fail(e)),
        }
        Ok(Box::new(s))
    }
}

/// The contract's first line.
fn parse_header(line: &str) -> Result<MediaInfo, String> {
    let mut words = line.split_whitespace();
    if words.next() != Some("nome-media") || words.next() != Some("1") {
        return Err(format!("its first line is not `nome-media 1 ...`: {line:?}"));
    }
    let mut info = MediaInfo::default();
    for w in words {
        let Some((k, v)) = w.split_once('=') else { continue };
        let num = |v: &str| v.parse::<u32>().map_err(|_| format!("{k}={v} is not a whole number"));
        match k {
            "duration" if v != "-" => info.duration = Some(Time::parse(v).map_err(|e| format!("duration={v}: {e}"))?),
            "width" => info.width = num(v)?,
            "height" => info.height = num(v)?,
            "fps" if v != "-" => info.fps = if v.contains('/') { v.to_string() } else { format!("{v}/1") },
            "audio" => info.has_audio = v == "1",
            _ => {}
        }
    }
    Ok(info)
}

impl ExecSession {
    /// Ends the program on a failure and words it with what it said.
    fn fail(&mut self, why: String) -> String {
        if let Some(f) = &self.failed { return f.clone(); }
        drop(self.stdin.take());
        let said = self.child.finish(false).err();
        let f = match said { Some(s) => format!("{why} ({s})"), None => why };
        self.failed = Some(f.clone());
        f
    }

    /// One line of the program's output; its end is a failure.
    fn line(&mut self) -> Result<String, String> {
        let mut b = Vec::new();
        match self.out.read_until(b'\n', &mut b) {
            Ok(0) => Err(self.fail("it ended its output early".into())),
            Ok(_) if b.last() != Some(&b'\n') => Err(self.fail("it ended its output inside a line".into())),
            Ok(_) => { b.pop(); if b.last() == Some(&b'\r') { b.pop(); } Ok(String::from_utf8_lossy(&b).into_owned()) }
            Err(e) => Err(self.fail(format!("reading its output: {e}"))),
        }
    }
}

impl MediaSession for ExecSession {
    fn info(&self) -> MediaInfo { self.info.clone() }

    fn frame(&mut self, req: &MediaRequest) -> Result<MediaFrame, String> {
        if let Some(f) = &self.failed { return Err(f.clone()); }
        let ask = format!("frame {} {} {}\n", req.time, req.width, req.height);
        let wrote = match self.stdin.as_mut() {
            Some(w) => w.write_all(ask.as_bytes()).and_then(|_| w.flush()),
            None => return Err("its input is closed".into()),
        };
        if let Err(e) = wrote { return Err(self.fail(format!("writing its input: {e}"))); }
        let line = self.line()?;
        let mut w = line.splitn(2, ' ');
        match (w.next().unwrap_or(""), w.next().unwrap_or("")) {
            ("none", "") => Ok(MediaFrame { time: req.time.clone(), width: 0, height: 0, format: "rgba8-straight".into(), pixels: None }),
            ("error", msg) => Err(self.fail(if msg.is_empty() { "it answered error".into() } else { msg.to_string() })),
            ("ok", rest) => {
                let f: Vec<&str> = rest.split_whitespace().collect();
                let (pts, fw, fh) = match f.as_slice() {
                    [p, w, h] => match (Time::parse(p), w.parse::<u32>(), h.parse::<u32>()) {
                        (Ok(p), Ok(w), Ok(h)) => (p, w, h),
                        _ => return Err(self.fail(format!("a malformed answer: {line:?}"))),
                    },
                    _ => return Err(self.fail(format!("a malformed answer: {line:?}"))),
                };
                let n = fw as usize * fh as usize * 4;
                let mut px = vec![0u8; n];
                if let Err(e) = self.out.read_exact(&mut px) {
                    return Err(self.fail(format!("it ended inside a frame's {n} bytes: {e}")));
                }
                Ok(MediaFrame { time: pts, width: fw, height: fh, format: "rgba8-straight".into(), pixels: Some(px) })
            }
            _ => Err(self.fail(format!("a malformed answer: {line:?}"))),
        }
    }

    fn close(&mut self) -> Result<(), String> {
        if let Some(f) = self.failed.take() { return Err(f); }
        drop(self.stdin.take());
        self.child.finish(false)
    }
}

// ------------------------------------------------------------ the stock ffmpeg recipe

/// `--decoder ffmpeg`: ffprobe for what the source is, ffmpeg for each
/// picture, selected by exact presentation time.
///
/// AT OPEN, `ffprobe -show_streams -show_format` (JSON) gives the first
/// video stream's size, `r_frame_rate`, `time_base` and the audio streams;
/// the duration is exact, `duration_ts * time_base` as a rational (else the
/// format's decimal duration, else unknown). `ffprobe -show_entries
/// packet=pts` lists every video packet's presentation time, in the
/// stream's integer time base, without decoding: sorted, they are the
/// frames' presentation times, exactly, and a frame's index is its place
/// in that list.
///
/// A PICTURE AT MEDIA TIME T is frame i, the one with the greatest
/// presentation time <= T (times from the first frame's, which is media
/// time 0; T rounded to the stream's time base, the finest time the
/// container can say), compared as integers -- so a 24000/1001 clip asked
/// for i * 1001/24000 gets frame i, never the off-by-one a float `-ss` can
/// land on, in a 1/24000 time base and in a millisecond one alike. It is
/// extracted by one ffmpeg run: `-ss` (input seeking) to a second
/// before it, `-copyts`, then `select` of the first frame whose time is
/// past the midpoint between frame i-1 and frame i -- half a frame from
/// either, so no rounding can pick a neighbour -- `scale` to the asked
/// size, one frame of `-f rawvideo -pix_fmt rgba` (straight). ONE PROCESS
/// A PICTURE, not a pipe: each costs ffmpeg's start (tens of ms) and a
/// decode from the keyframe before the seek point; nome asks once a
/// (source, frame, size) and keeps the picture, and the session answers the
/// same frame at the same size again from its last picture.
pub struct Ffmpeg { ffmpeg: String }

struct FfmpegSession {
    ffmpeg: String,
    input: TempInput,
    info: MediaInfo,
    /// The time base as N/D seconds a tick, and each frame's pts in ticks,
    /// ascending.
    tb: (i128, i128),
    pts: Vec<i64>,
    last: Option<(usize, u32, u32, Vec<u8>)>,
}

impl Ffmpeg {
    fn ffprobe(&self) -> String {
        let p = Path::new(&self.ffmpeg);
        match p.parent().filter(|d| !d.as_os_str().is_empty()) {
            Some(d) => d.join(if self.ffmpeg.ends_with(".exe") { "ffprobe.exe" } else { "ffprobe" }).to_string_lossy().into_owned(),
            None => "ffprobe".into(),
        }
    }
}

/// Runs a program to its end and answers its standard output.
fn run(argv: &[String]) -> Result<Vec<u8>, String> {
    let out = std::process::Command::new(&argv[0]).args(&argv[1..]).stdin(std::process::Stdio::null())
        .output().map_err(|e| format!("cannot run {}: {e}", argv[0]))?;
    if !out.status.success() {
        let said = String::from_utf8_lossy(&out.stderr);
        let said = said.trim();
        let tail = &said[said.len().saturating_sub(1500)..];
        return Err(format!("{} failed ({}): {}", argv[0], out.status, tail));
    }
    Ok(out.stdout)
}

fn field<'a>(o: &'a Json, k: &str) -> Option<&'a Json> {
    match o { Json::Obj(kv) => kv.iter().find(|(n, _)| n == k).map(|(_, v)| v), _ => None }
}

fn text(o: &Json, k: &str) -> Option<String> {
    match field(o, k)? { Json::Str(s) => Some(s.clone()), Json::Num(n) => Some(n.clone()), _ => None }
}

impl MediaDecoder for Ffmpeg {
    fn name(&self) -> String { "ffmpeg".into() }
    fn capabilities(&self) -> Vec<String> { vec!["video".into(), "audio-probe".into()] }
    fn open(&self, blob: &[u8], url: &str) -> Result<Box<dyn MediaSession>, String> {
        let input = TempInput::write(blob, url)?;
        let s = |v: &[&str]| v.iter().map(|a| a.to_string()).collect::<Vec<_>>();
        let probe = run(&[s(&[&self.ffprobe(), "-v", "error", "-print_format", "json", "-show_streams", "-show_format"]), vec![input.path()]].concat())?;
        let j = Json::parse(&String::from_utf8_lossy(&probe)).map_err(|e| format!("ffprobe's JSON: {e}"))?;
        let streams = match field(&j, "streams") { Some(Json::Arr(a)) => a.as_slice(), _ => &[] };
        let video = streams.iter().find(|st| text(st, "codec_type").as_deref() == Some("video")
            && !matches!(field(st, "disposition").and_then(|d| text(d, "attached_pic")).as_deref(), Some("1")));
        let mut info = MediaInfo { has_audio: streams.iter().any(|st| text(st, "codec_type").as_deref() == Some("audio")), ..Default::default() };
        let mut tb = (1, 1);
        let mut pts = Vec::new();
        if let Some(v) = video {
            info.width = text(v, "width").and_then(|w| w.parse().ok()).unwrap_or(0);
            info.height = text(v, "height").and_then(|h| h.parse().ok()).unwrap_or(0);
            info.fps = text(v, "r_frame_rate").filter(|r| r.split_once('/').map_or(false, |(n, d)| n != "0" && d != "0")).unwrap_or_default();
            tb = text(v, "time_base").and_then(|t| ratio(&t)).filter(|t| t.0 > 0 && t.1 > 0).unwrap_or((1, 1));
            let index = text(v, "index").unwrap_or_else(|| "0".into());
            let list = run(&[s(&[&self.ffprobe(), "-v", "error", "-select_streams", &index, "-show_entries", "packet=pts", "-of", "csv=p=0"]), vec![input.path()]].concat())?;
            pts = String::from_utf8_lossy(&list).lines().filter_map(|l| l.trim().trim_end_matches(',').parse::<i64>().ok()).collect();
            pts.sort();
            pts.dedup();
            if let Some(d) = text(v, "duration_ts").and_then(|d| d.parse::<i128>().ok()).filter(|d| *d > 0) {
                info.duration = Some(exact_time(d * tb.0, tb.1)?);
            }
        }
        if info.duration.is_none() {
            if let Some((n, d)) = field(&j, "format").and_then(|f| text(f, "duration")).and_then(|d| ratio(&d)).filter(|r| r.0 > 0) {
                info.duration = Some(exact_time(n, d)?);
            }
        }
        Ok(Box::new(FfmpegSession { ffmpeg: self.ffmpeg.clone(), input, info, tb, pts, last: None }))
    }
}

impl FfmpegSession {
    /// The frame shown at media time n/d: the greatest pts <= the first
    /// frame's + n/d, n/d rounded to the stream's time base (a container
    /// that counts milliseconds rounds a 24000/1001 frame's time up by as
    /// much as half a tick), compared exactly: (pts - first) * tb <= n/d +
    /// tb/2  <=>  2 * (pts - first) * tbn * d <= 2 * n * tbd + tbn * d.
    fn index_at(&self, n: i128, d: i128) -> usize {
        let first = self.pts[0] as i128;
        let (tbn, tbd) = self.tb;
        let within = |p: i64| 2 * (p as i128 - first) * tbn * d <= 2 * n * tbd + tbn * d;
        // THE PARTITION POINT of an ascending list: how many are within.
        let k = self.pts.partition_point(|&p| within(p));
        k.saturating_sub(1)
    }

    fn seconds(&self, ticks: f64) -> f64 { ticks * self.tb.0 as f64 / self.tb.1 as f64 }
}

impl MediaSession for FfmpegSession {
    fn info(&self) -> MediaInfo { self.info.clone() }

    fn frame(&mut self, req: &MediaRequest) -> Result<MediaFrame, String> {
        if self.pts.is_empty() {
            return Ok(MediaFrame { time: req.time.clone(), width: 0, height: 0, format: "rgba8-straight".into(), pixels: None });
        }
        let (n, d) = ratio(req.time.as_str()).ok_or_else(|| format!("{} is not a time the recipe reads", req.time))?;
        let i = self.index_at(n, d);
        let (w, h) = if req.width == 0 || req.height == 0 { (self.info.width, self.info.height) } else { (req.width, req.height) };
        let first = self.pts[0] as i128;
        let pts = exact_time((self.pts[i] as i128 - first) * self.tb.0, self.tb.1)?;
        if let Some((li, lw, lh, px)) = &self.last {
            if (*li, *lw, *lh) == (i, w, h) {
                return Ok(MediaFrame { time: pts, width: w, height: h, format: "rgba8-straight".into(), pixels: Some(px.clone()) });
            }
        }
        // HALF A FRAME BEFORE frame i's time (raw, as -copyts keeps it, for
        // `select`); the seek a second before that, from the first frame's
        // time (`-ss` counts from the file's start, which is no later).
        let at = self.pts[i] as f64;
        let mid_ticks = if i == 0 { None } else { Some((self.pts[i - 1] as f64 + at) / 2.0) };
        let mid = mid_ticks.map_or(f64::NEG_INFINITY, |m| self.seconds(m));
        let mut argv: Vec<String> = vec![self.ffmpeg.clone(), "-v".into(), "error".into(), "-nostdin".into()];
        if let Some(m) = mid_ticks {
            let seek = self.seconds(m - self.pts[0] as f64) - 1.0;
            if seek > 0.0 { argv.extend(["-ss".into(), format!("{seek:.6}")]); }
        }
        argv.extend(["-copyts".into(), "-i".into(), self.input.path(), "-map".into(), "0:v:0".into(), "-vf".into()]);
        let select = if mid.is_finite() { format!("select=gte(t\\,{mid:.9}),") } else { String::new() };
        argv.push(format!("{select}scale={w}:{h}:flags=bicubic"));
        argv.extend(["-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgba", "-"].iter().map(|s| s.to_string()));
        let px = run(&argv)?;
        let want = w as usize * h as usize * 4;
        if px.len() != want {
            return Err(format!("ffmpeg gave {} bytes for frame {i} at {w}x{h}, not {want}", px.len()));
        }
        self.last = Some((i, w, h, px.clone()));
        Ok(MediaFrame { time: pts, width: w, height: h, format: "rgba8-straight".into(), pixels: Some(px) })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_specs() {
        assert_eq!(parse("ffmpeg").unwrap(), Spec::Ffmpeg("ffmpeg".into()));
        assert_eq!(parse("exec:ffmpeg").unwrap(), Spec::Ffmpeg("ffmpeg".into()));
        assert_eq!(parse("exec:/opt/x/ffmpeg").unwrap(), Spec::Ffmpeg("/opt/x/ffmpeg".into()));
        assert_eq!(parse("exec:[\"ffmpeg\"]").unwrap(), Spec::Exec(vec!["ffmpeg".into()]));
        assert_eq!(parse("exec:[\"py\",\"{input}\"]").unwrap(), Spec::Exec(vec!["py".into(), "{input}".into()]));
        assert!(parse("gstreamer").is_err());
        assert!(parse("exec:[1]").is_err());
    }

    #[test]
    fn reads_headers() {
        let i = parse_header("nome-media 1 duration=1001/24000s width=64 height=48 fps=24000/1001 audio=1 future=x").unwrap();
        assert_eq!((i.duration.unwrap().as_str(), i.width, i.height, i.fps.as_str(), i.has_audio), ("1001/24000s", 64, 48, "24000/1001", true));
        let i = parse_header("nome-media 1 duration=- fps=-").unwrap();
        assert!(i.duration.is_none() && i.fps.is_empty());
        assert!(parse_header("nome-media 2").is_err());
        assert!(parse_header("nome-media 1 width=x").is_err());
    }

    #[test]
    fn selects_frames_exactly() {
        // 24000/1001 in a 1/24000 time base: frame i at i*1001 ticks.
        let s = FfmpegSession { ffmpeg: String::new(), input: TempInput(PathBuf::from("/nonexistent")), info: MediaInfo::default(),
                                tb: (1, 24000), pts: (0..48).map(|i| i * 1001).collect(), last: None };
        for i in 0..48i128 {
            assert_eq!(s.index_at(i * 1001, 24000), i as usize);
            if i > 0 { assert_eq!(s.index_at(i * 1001 - 1, 24000), i as usize - 1); }
        }
        assert_eq!(s.index_at(100, 1), 47);
        assert_eq!(ratio("1001/24000s"), Some((1001, 24000)));
        assert_eq!(ratio("2.5s"), Some((25, 10)));
        assert_eq!(ratio("250ms"), Some((250, 1000)));
    }
}
