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

use nome::{BuiltinEncoder, Scene, Sequence};

use crate::encoder::{self, part, ExecEncoder};

/// The sequence options.
pub struct Options {
    pub fps: Option<String>,
    pub range: Option<String>,
    pub encoder: Option<encoder::Spec>,
    pub settings: HashMap<String, String>,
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
    let written = if let Some(spec) = opts.encoder {
        let quality = opts.settings.get("quality").cloned().unwrap_or_default();
        let enc = ExecEncoder::new(spec, output, &quality);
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
