//! VT5: a scene's frame sequence as a file (SPEC-VT 5, design §7.5).
//!
//! `-o out.gif|out.apng` uses nome's kin encoders; `-o frames/%05d.png` (or
//! any `.png` with a sequence option) writes a PNG a frame; a video
//! container (`.mp4`, `.webm`, `.mov`, `.mkv`) needs `--encoder exec:[...]`,
//! because nome ships no video codec. The exec contract (design §7.6): the
//! program is run with no shell, its argv's `{width}`, `{height}`, `{fps}`,
//! `{frames}` and `{output}` replaced; its standard input is every sequence
//! frame in order, straight (un-premultiplied) 8-bit RGBA rows top to
//! bottom, `width * height * 4` bytes a frame and nothing else -- ffmpeg's
//! `-f rawvideo -pix_fmt rgba -s {width}x{height} -r {fps} -i -`. A picture
//! spanning k frames is written k times, so the stream's frame count is
//! `{frames}` exactly. With `{output}` in its argv the program writes the
//! file itself; without, its standard output is the file.

use std::collections::HashMap;
use std::io::Write;
use std::path::{Path, PathBuf};

use nome::{BuiltinEncoder, Encoder, EncoderCapabilities, EncoderSession, Picture, Scene, Sequence, StreamInfo};

use crate::exec;

/// The sequence options.
pub struct Options {
    pub fps: Option<String>,
    pub range: Option<String>,
    pub encoder: Option<Vec<String>>,
    pub settings: HashMap<String, String>,
}

/// `--encoder exec:[...]`'s argv.
pub fn parse_encoder(value: &str) -> Result<Vec<String>, String> {
    let Some(cmd) = value.strip_prefix("exec:") else {
        return Err(format!("--encoder {value}: say exec:[\"PROGRAM\",\"ARG\",...] (the built-in gif, apng and png encoders are chosen by the -o extension)"));
    };
    exec::parse_argv("--encoder", value, cmd)
}

/// Whether the -o path names a video container nome has no encoder for.
pub fn is_video(output: &Path) -> bool {
    matches!(ext(output).as_deref(), Some("mp4" | "webm" | "mov" | "mkv" | "m4v" | "avi"))
}

fn ext(output: &Path) -> Option<String> {
    output.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase())
}

/// Whether the -o path asks for a sequence by itself.
pub fn wants_sequence(output: &Path) -> bool {
    is_video(output) || matches!(ext(output).as_deref(), Some("gif" | "apng")) || output.to_string_lossy().contains('%')
}

pub fn run(scene: &Scene, opts: Options, output: &Path) -> Result<(), String> {
    // A FAILED SEQUENCE LEAVES NO FILE: what was written so far is in
    // `<output>.part`, which goes with the error (a half GIF is not a GIF).
    let r = write(scene, opts, output);
    if r.is_err() {
        let _ = std::fs::remove_file(part(output));
    }
    r
}

fn write(scene: &Scene, opts: Options, output: &Path) -> Result<(), String> {
    let seq = Sequence { range: opts.range.unwrap_or_default(), fps: opts.fps.unwrap_or_default() };
    let said = |e: nome::Error| e.message().to_string();
    let written = if let Some(argv) = opts.encoder {
        let enc = ExecEncoder { argv, output: output.to_path_buf() };
        let n = scene.encode(&seq, &opts.settings, &enc, &mut std::io::sink()).map_err(said)?;
        if !enc.writes_output() {
            std::fs::rename(part(output), output).map_err(|e| format!("{}: {e}", output.display()))?;
        }
        n
    } else {
        match ext(output).as_deref() {
            Some("gif") | Some("apng") => {
                let name = ext(output).unwrap();
                let enc = BuiltinEncoder::new(&name).map_err(said)?;
                let mut file = open(output)?;
                let n = scene.encode(&seq, &opts.settings, &enc, &mut file).map_err(said)?;
                finish(file, output)?;
                n
            }
            Some("png") => {
                let enc = BuiltinEncoder::new("png").map_err(said)?;
                let mut split = PngSplit::new(output);
                let n = scene.encode(&seq, &opts.settings, &enc, &mut split).map_err(said)?;
                split.close()?;
                n
            }
            _ if is_video(output) => return Err(format!(
                "vt-encoder-required: nome ships no {} encoder; say --encoder exec:[\"ffmpeg\",...] (see `nome --help`, SPEC-VT 6), or -o out.gif, out.apng or frames/%05d.png",
                ext(output).unwrap_or_default())),
            _ => return Err(format!("{}: a sequence is written as .gif, .apng, a .png a frame, or through --encoder", output.display())),
        }
    };
    let _ = written;
    Ok(())
}

fn part(output: &Path) -> PathBuf {
    let mut p = output.as_os_str().to_owned();
    p.push(".part");
    PathBuf::from(p)
}

fn open(output: &Path) -> Result<std::io::BufWriter<std::fs::File>, String> {
    let f = std::fs::File::create(part(output)).map_err(|e| format!("{}: {e}", output.display()))?;
    Ok(std::io::BufWriter::new(f))
}

fn finish(mut file: std::io::BufWriter<std::fs::File>, output: &Path) -> Result<(), String> {
    file.flush().map_err(|e| format!("{}: {e}", output.display()))?;
    drop(file);
    std::fs::rename(part(output), output).map_err(|e| format!("{}: {e}", output.display()))
}

/// The PNG sequence's writer: the `png` encoder's datastreams, one after
/// another, cut at each IEND into a file a frame -- `%0Nd` in the path
/// replaced by the frame's number (from 1), else `name-N.png` as a
/// multi-page PNG render names pages.
struct PngSplit {
    pattern: PathBuf,
    buf: Vec<u8>,
    n: usize,
    failed: Option<String>,
}

impl PngSplit {
    fn new(pattern: &Path) -> PngSplit { PngSplit { pattern: pattern.to_path_buf(), buf: Vec::new(), n: 0, failed: None } }

    fn name(&self, n: usize) -> PathBuf {
        let s = self.pattern.to_string_lossy().into_owned();
        if let Some(at) = s.find('%') {
            let rest = &s[at + 1..];
            let digits: String = rest.chars().take_while(|c| c.is_ascii_digit()).collect();
            if rest[digits.len()..].starts_with('d') {
                let width: usize = digits.trim_start_matches('0').parse().unwrap_or(0);
                let num = if digits.starts_with('0') { format!("{n:0width$}") } else { format!("{n:width$}") };
                return PathBuf::from(format!("{}{}{}", &s[..at], num, &rest[digits.len() + 1..]));
            }
        }
        let stem = self.pattern.with_extension("");
        PathBuf::from(format!("{}-{n}.png", stem.display()))
    }

    /// Writes every complete datastream in the buffer.
    fn cut(&mut self) -> std::io::Result<()> {
        loop {
            let mut at = 8;
            let mut end = None;
            while at + 12 <= self.buf.len() {
                let len = u32::from_be_bytes([self.buf[at], self.buf[at + 1], self.buf[at + 2], self.buf[at + 3]]) as usize;
                let next = at + 12 + len;
                if next > self.buf.len() { break; }
                if &self.buf[at + 4..at + 8] == b"IEND" { end = Some(next); break; }
                at = next;
            }
            let Some(end) = end else { return Ok(()) };
            self.n += 1;
            let name = self.name(self.n);
            if let Some(dir) = name.parent() { if !dir.as_os_str().is_empty() { std::fs::create_dir_all(dir)?; } }
            std::fs::write(&name, &self.buf[..end])?;
            self.buf.drain(..end);
        }
    }

    fn close(self) -> Result<(), String> {
        if let Some(e) = self.failed { return Err(e); }
        if !self.buf.is_empty() { return Err("internal: the PNG sequence ended inside a frame".into()); }
        Ok(())
    }
}

impl Write for PngSplit {
    fn write(&mut self, b: &[u8]) -> std::io::Result<usize> {
        self.buf.extend_from_slice(b);
        if let Err(e) = self.cut() {
            self.failed = Some(format!("{}: {e}", self.pattern.display()));
            return Err(e);
        }
        Ok(b.len())
    }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}

/// `--encoder exec:[...]`: a program fed raw straight RGBA frames.
struct ExecEncoder { argv: Vec<String>, output: PathBuf }

impl ExecEncoder {
    fn writes_output(&self) -> bool { self.argv.iter().any(|a| a.contains("{output}")) }
}

struct ExecSession {
    child: exec::Child,
    stdin: Option<std::process::ChildStdin>,
    copier: Option<std::thread::JoinHandle<std::io::Result<u64>>>,
}

impl Encoder for ExecEncoder {
    fn name(&self) -> String { format!("exec:{}", self.argv[0]) }
    fn capabilities(&self) -> EncoderCapabilities {
        EncoderCapabilities { formats: vec!["rgba8-straight".into()], alpha: true }
    }
    fn open(&self, info: &StreamInfo, _out: &mut dyn Write) -> Result<Box<dyn EncoderSession>, String> {
        let argv: Vec<String> = self.argv.iter().map(|a| a
            .replace("{width}", &info.width.to_string()).replace("{height}", &info.height.to_string())
            .replace("{fps}", &info.fps).replace("{frames}", &info.frames.to_string())
            .replace("{output}", &self.output.to_string_lossy())).collect();
        let mut child = exec::Child::spawn(&argv, true)?;
        let stdin = child.stdin()?;
        let mut stdout = child.stdout()?;
        // ITS STANDARD OUTPUT IS COPIED ON A THREAD, into the file (or
        // nowhere, when it writes `{output}` itself), so a program that writes
        // while it reads never blocks on a full pipe.
        let sink = if self.writes_output() { None } else { Some(part(&self.output)) };
        let copier = std::thread::spawn(move || match sink {
            Some(p) => {
                let mut f = std::io::BufWriter::new(std::fs::File::create(p)?);
                let n = std::io::copy(&mut stdout, &mut f)?;
                f.flush()?;
                Ok(n)
            }
            None => std::io::copy(&mut stdout, &mut std::io::sink()),
        });
        Ok(Box::new(ExecSession { child, stdin: Some(stdin), copier: Some(copier) }))
    }
}

impl EncoderSession for ExecSession {
    fn frame(&mut self, f: &Picture<'_>, _out: &mut dyn Write) -> Result<(), String> {
        let stdin = self.stdin.as_mut().ok_or("the program's input is closed")?;
        for _ in 0..f.span {
            if let Err(e) = stdin.write_all(f.pixels) {
                self.stdin = None;
                let why = self.child.finish(false).err().unwrap_or_else(|| e.to_string());
                return Err(why);
            }
        }
        Ok(())
    }
    fn finish(&mut self, _out: &mut dyn Write) -> Result<u64, String> {
        drop(self.stdin.take());
        let n = match self.copier.take() {
            Some(h) => h.join().map_err(|_| "the output reader failed".to_string())?.map_err(|e| e.to_string())?,
            None => 0,
        };
        self.child.finish(false)?;
        Ok(n)
    }
}
