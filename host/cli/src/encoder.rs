//! VT5, VT7: `--encoder`, the CLI's video encoders (SPEC-VT 5 and 6). nome
//! ships no video or audio codec; a container (`.mp4`, `.mov`, `.webm`,
//! `.mkv`) is made by a program.
//!
//! `--encoder exec:["PROGRAM","ARG",...]` -- THE EXEC CONTRACT (VT-167,
//! VT-207): the program is run with no shell, its argv's placeholders
//! replaced: `{width}`, `{height}`, `{fps}` (exact `N/D`), `{frames}`,
//! `{output}` and `{audio}`. Its standard input is every sequence frame in
//! order, straight (un-premultiplied) 8-bit RGBA rows top to bottom, `width *
//! height * 4` bytes a frame and nothing else -- ffmpeg's `-f rawvideo
//! -pix_fmt rgba -s {width}x{height} -framerate {fps} -i -`. A picture
//! spanning k frames is written k times, so the stream's frame count is
//! `{frames}` exactly. With `{output}` in its argv the program writes the
//! file itself; without, its standard output is the file, written as
//! `OUTPUT.part` and renamed when the program exits 0.
//!
//! `{audio}` is the path of the sequence's AUDIO PLAN, `plan.json` (the
//! canonical JSON `nome.vtaudio` writes, the same bytes on every host; see
//! SPEC-VT 5), in a temporary directory that also holds every source the
//! plan names, as the file the plan's `sources[i].file` gives
//! (`source-0.wav`), so a program opens `dirname({audio})/FILE`. The
//! directory is removed when the program has exited. An argv without
//! `{audio}` takes no audio: a scene with sound then says
//! `vt-audio-dropped`, once.
//!
//! `--encoder ffmpeg` (or `exec:ffmpeg`, a bare program named ffmpeg, no
//! arguments) is the stock recipe: [`ffmpeg_argv`].

use std::io::Write;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};

use nome::{AudioPlan, Encoder, EncoderCapabilities, EncoderSession, Picture, StreamInfo};

use crate::exec;

/// What `--encoder VALUE` names.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Spec {
    /// The stock ffmpeg recipe, with the ffmpeg program to run.
    Ffmpeg(String),
    /// A program speaking the exec contract.
    Exec(Vec<String>),
}

/// `--encoder ffmpeg|exec:[...]`: the argv rule `--decoder` has.
pub fn parse(value: &str) -> Result<Spec, String> {
    if value == "ffmpeg" { return Ok(Spec::Ffmpeg("ffmpeg".into())); }
    let Some(cmd) = value.strip_prefix("exec:") else {
        return Err(format!("--encoder {value}: say ffmpeg or exec:[\"PROGRAM\",\"ARG\",...] (the built-in gif, apng and png encoders are chosen by the -o extension)"));
    };
    let argv = exec::parse_argv("--encoder", value, cmd)?;
    let bare = !cmd.trim_start().starts_with('[');
    if bare && argv.len() == 1 && Path::new(&argv[0]).file_name().map_or(false, |n| n == "ffmpeg" || n == "ffmpeg.exe") {
        return Ok(Spec::Ffmpeg(argv[0].clone()));
    }
    Ok(Spec::Exec(argv))
}

/// `OUTPUT.part`.
pub fn part(output: &Path) -> PathBuf {
    let mut p = output.as_os_str().to_owned();
    p.push(".part");
    PathBuf::from(p)
}

fn ext(output: &Path) -> String {
    output.extension().and_then(|e| e.to_str()).map(|e| e.to_ascii_lowercase()).unwrap_or_default()
}

/// A spec's encoder for `output` at quality preset `quality` (empty:
/// `preview`).
pub struct ExecEncoder { spec: Spec, output: PathBuf, quality: String }

impl ExecEncoder {
    pub fn new(spec: Spec, output: &Path, quality: &str) -> ExecEncoder {
        ExecEncoder { spec, output: output.to_path_buf(), quality: quality.to_string() }
    }

    /// Whether the program writes `-o`'s path itself (`{output}`); else the
    /// file is `OUTPUT.part`, renamed when the encode succeeds.
    pub fn writes_output(&self) -> bool {
        match &self.spec { Spec::Exec(argv) => argv.iter().any(|a| a.contains("{output}")), Spec::Ffmpeg(_) => false }
    }

    fn takes_audio(&self) -> bool {
        match &self.spec { Spec::Exec(argv) => argv.iter().any(|a| a.contains("{audio}")), Spec::Ffmpeg(_) => true }
    }
}

struct ExecSession {
    child: exec::Child,
    stdin: Option<std::process::ChildStdin>,
    copier: Option<std::thread::JoinHandle<std::io::Result<u64>>>,
    /// The audio plan's directory, removed after the program has exited.
    audio: Option<AudioDir>,
}

impl Encoder for ExecEncoder {
    fn name(&self) -> String {
        match &self.spec { Spec::Exec(argv) => format!("exec:{}", argv[0]), Spec::Ffmpeg(_) => "ffmpeg".into() }
    }
    fn capabilities(&self) -> EncoderCapabilities {
        // THE STOCK RECIPE KEEPS ALPHA where the codec does (ProRes 4444,
        // VP9's yuva420p); H.264 and HEVC in .mp4/.mkv drop it, which a
        // transparent frame then says (`vt-alpha-dropped`).
        let alpha = match &self.spec { Spec::Exec(_) => true, Spec::Ffmpeg(_) => matches!(ext(&self.output).as_str(), "mov" | "webm") };
        EncoderCapabilities { formats: vec!["rgba8-straight".into()], alpha, audio: self.takes_audio() }
    }
    fn open(&self, info: &StreamInfo, _out: &mut dyn Write) -> Result<Box<dyn EncoderSession>, String> {
        let audio = if self.takes_audio() { Some(AudioDir::write(&info.audio)?) } else { None };
        let plan = audio.as_ref().map(|a| a.plan.to_string_lossy().into_owned()).unwrap_or_default();
        let (argv, stdout_is_file) = match &self.spec {
            Spec::Exec(argv) => (argv.iter().map(|a| a
                .replace("{width}", &info.width.to_string()).replace("{height}", &info.height.to_string())
                .replace("{fps}", &info.fps).replace("{frames}", &info.frames.to_string())
                .replace("{output}", &self.output.to_string_lossy()).replace("{audio}", &plan)).collect(), !self.writes_output()),
            Spec::Ffmpeg(program) => {
                let have = ffmpeg_encoders(program)?;
                let mono: Vec<bool> = match &audio {
                    Some(a) => info.audio.sources.iter().map(|s| channels(program, &a.dir.join(&s.file)) == Some(1)).collect(),
                    None => Vec::new(),
                };
                (ffmpeg_argv(program, info, &ext(&self.output), &self.quality, audio.as_ref().map(|a| a.dir.as_path()),
                             &part(&self.output), &|e| have.iter().any(|h| h == e), &mono)?, false)
            }
        };
        let mut child = exec::Child::spawn(&argv, true)?;
        let stdin = child.stdin()?;
        let mut stdout = child.stdout()?;
        // ITS STANDARD OUTPUT IS COPIED ON A THREAD, into the file (or
        // nowhere, when it writes the file itself), so a program that writes
        // while it reads never blocks on a full pipe.
        let sink = if stdout_is_file { Some(part(&self.output)) } else { None };
        let copier = std::thread::spawn(move || match sink {
            Some(p) => {
                let mut f = std::io::BufWriter::new(std::fs::File::create(p)?);
                let n = std::io::copy(&mut stdout, &mut f)?;
                f.flush()?;
                Ok(n)
            }
            None => std::io::copy(&mut stdout, &mut std::io::sink()),
        });
        Ok(Box::new(ExecSession { child, stdin: Some(stdin), copier: Some(copier), audio }))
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
        let done = self.child.finish(false);
        drop(self.audio.take());
        done?;
        Ok(n)
    }
}

// ------------------------------------------------------------ the audio plan on disk

/// A temporary directory holding `plan.json` and every source the plan
/// names, removed when dropped.
pub struct AudioDir { pub dir: PathBuf, pub plan: PathBuf }

impl AudioDir {
    pub fn write(plan: &AudioPlan) -> Result<AudioDir, String> {
        static N: AtomicUsize = AtomicUsize::new(0);
        let dir = std::env::temp_dir().join(format!("nome-audio-{}-{}", std::process::id(), N.fetch_add(1, Ordering::Relaxed)));
        std::fs::create_dir_all(&dir).map_err(|e| format!("{}: {e}", dir.display()))?;
        let made = AudioDir { plan: dir.join("plan.json"), dir };
        std::fs::write(&made.plan, &plan.json).map_err(|e| format!("{}: {e}", made.plan.display()))?;
        for s in &plan.sources {
            let p = made.dir.join(&s.file);
            std::fs::write(&p, s.blob.as_deref().unwrap_or(&[])).map_err(|e| format!("{}: {e}", p.display()))?;
        }
        Ok(made)
    }
}

impl Drop for AudioDir {
    fn drop(&mut self) { let _ = std::fs::remove_dir_all(&self.dir); }
}

// ------------------------------------------------------------ the stock ffmpeg recipe

/// The encoders the local ffmpeg has (`ffmpeg -encoders`' names).
fn ffmpeg_encoders(program: &str) -> Result<Vec<String>, String> {
    let out = std::process::Command::new(program).args(["-hide_banner", "-encoders"]).stdin(std::process::Stdio::null())
        .output().map_err(|e| format!("cannot run {program}: {e}"))?;
    Ok(String::from_utf8_lossy(&out.stdout).lines().filter_map(|l| {
        let mut w = l.split_whitespace();
        let flags = w.next()?;
        (flags.len() == 6 && (flags.starts_with('V') || flags.starts_with('A'))).then(|| w.next().map(str::to_string)).flatten()
    }).collect())
}

/// A source's first audio stream's channel count, by the ffprobe beside
/// `ffmpeg` (None when it cannot say).
fn channels(ffmpeg: &str, file: &Path) -> Option<u32> {
    let probe = match Path::new(ffmpeg).parent().filter(|d| !d.as_os_str().is_empty()) {
        Some(d) => d.join(if ffmpeg.ends_with(".exe") { "ffprobe.exe" } else { "ffprobe" }).to_string_lossy().into_owned(),
        None => "ffprobe".into(),
    };
    let out = std::process::Command::new(probe).args(["-v", "error", "-select_streams", "a:0", "-show_entries", "stream=channels", "-of", "csv=p=0"])
        .arg(file).stdin(std::process::Stdio::null()).output().ok()?;
    String::from_utf8_lossy(&out.stdout).trim().parse().ok()
}

/// The quality presets' rank: thumbnail 0, draft 1, preview 2 (the
/// default), review 3, master 4.
fn rank(quality: &str) -> usize {
    match quality { "thumbnail" => 0, "draft" => 1, "review" => 3, "master" => 4, _ => 2 }
}

/// THE STOCK RECIPE (VT-208..VT-210): ffmpeg's argv for a stream of `info`
/// into `out` (the `.part` file: the container is named with `-f`, not
/// guessed from the extension), by the -o extension and the quality preset:
///
/// | ext | codec | pixels | quality (thumbnail .. master) | audio |
/// | --- | --- | --- | --- | --- |
/// | `.mp4` `.m4v` | libx264 High (master: libx265, `hvc1`, when the local ffmpeg has it) | yuv420p | crf 30 26 20 16 12 (x265 14), preset veryfast .. slow | AAC 96k .. 320k |
/// | `.mkv` | libx264 as `.mp4` | yuv420p | as `.mp4` | AAC as `.mp4` |
/// | `.mov` | prores_ks 4444 (master: 4444 XQ), `-vendor apl0`, 16-bit alpha | yuva444p10le | the profile | PCM s24le |
/// | `.webm` | libvpx-vp9, constant quality | yuva420p | crf 40 36 31 24 18, realtime for thumbnail/draft | Opus 64k .. 256k |
///
/// Every YUV stream is converted from nome's sRGB RGBA by swscale with the
/// BT.709 matrix into limited (tv) range and tagged BT.709 primaries,
/// transfer and matrix (VT-61: sRGB code values tagged BT.709, the web's and
/// YouTube's practice; `setparams` puts the tags on the frames, which a
/// current ffmpeg's encoders take over the output options). The rate is the exact `N/D` on both sides. The
/// audio, when the plan has a segment that is not muted, is a filter graph
/// in SAMPLES at the plan's rate (VT-81): each segment's source resampled
/// to the plan's rate and stereo (a mono source to both channels at full
/// level, as a browser plays it -- Web Audio's up-mix -- not swresample's
/// -3 dB centre; more channels down-mixed as swresample does, Web Audio's
/// coefficients), trimmed to its `from`..`to`, sped by
/// `atempo` (chained within 0.5..2), scaled by its gain, padded and cut to
/// exactly `length`, delayed by `at`; mixed without normalisation over a
/// silence of exactly `samples`. A missing encoder is an error naming it.
pub fn ffmpeg_argv(ffmpeg: &str, info: &StreamInfo, ext: &str, quality: &str, audio_dir: Option<&Path>, out: &Path,
                   have: &dyn Fn(&str) -> bool, mono: &[bool]) -> Result<Vec<String>, String> {
    let q = rank(quality);
    let need = |e: &str| if have(e) { Ok(()) } else {
        Err(format!("the local ffmpeg ({ffmpeg}) has no `{e}` encoder, which the stock recipe uses for .{ext}; install an ffmpeg that has it, or say --encoder exec:[...]"))
    };
    let mut a: Vec<String> = vec![ffmpeg.into(), "-hide_banner".into(), "-loglevel".into(), "error".into(), "-nostdin".into(), "-y".into(),
        "-f".into(), "rawvideo".into(), "-pix_fmt".into(), "rgba".into(), "-s".into(), format!("{}x{}", info.width, info.height),
        "-framerate".into(), info.fps.clone(), "-i".into(), "-".into()];
    let s = |v: &[&str]| v.iter().map(|x| x.to_string()).collect::<Vec<String>>();
    let (format, pix, video, acodec): (&str, &str, Vec<String>, Vec<String>) = match ext {
        "mp4" | "m4v" | "mkv" => {
            let rate = ["96k", "128k", "192k", "320k", "320k"][q];
            let aac = s(&["-c:a", "aac", "-b:a", rate]);
            let format = if ext == "mkv" { "matroska" } else { "mp4" };
            if q == 4 && ext != "mkv" && have("libx265") {
                (format, "yuv420p", s(&["-c:v", "libx265", "-preset", "slow", "-crf", "14", "-tag:v", "hvc1", "-x265-params", "log-level=error"]), aac)
            } else {
                need("libx264")?;
                let crf = ["30", "26", "20", "16", "12"][q];
                let preset = ["veryfast", "veryfast", "medium", "slow", "slow"][q];
                (format, "yuv420p", s(&["-c:v", "libx264", "-profile:v", "high", "-preset", preset, "-crf", crf]), aac)
            }
        }
        "mov" => {
            need("prores_ks")?;
            let profile = if q == 4 { "5" } else { "4" };
            ("mov", "yuva444p10le", s(&["-c:v", "prores_ks", "-profile:v", profile, "-vendor", "apl0", "-alpha_bits", "16"]),
             s(&["-c:a", "pcm_s24le"]))
        }
        "webm" => {
            need("libvpx-vp9")?;
            let crf = ["40", "36", "31", "24", "18"][q];
            let speed: &[&str] = if q <= 1 { &["-deadline", "realtime", "-cpu-used", "8"] } else if q == 4 { &["-deadline", "good", "-cpu-used", "1"] } else { &["-deadline", "good", "-cpu-used", "2"] };
            let mut v = s(&["-c:v", "libvpx-vp9", "-b:v", "0", "-crf", crf, "-row-mt", "1"]);
            v.extend(s(speed));
            let rate = ["64k", "96k", "128k", "192k", "256k"][q];
            ("webm", "yuva420p", v, s(&["-c:a", "libopus", "-b:a", rate]))
        }
        other => return Err(format!("the stock ffmpeg recipe writes .mp4, .m4v, .mkv, .mov and .webm, not .{other}; say --encoder exec:[...]")),
    };
    let graph = audio_dir.and_then(|d| audio_graph(&info.audio, d, mono));
    if let Some((inputs, _)) = &graph {
        a.extend(inputs.iter().cloned());
        need(&acodec[1])?;
    }
    a.extend(s(&["-vf", &format!("scale=out_color_matrix=bt709:out_range=tv:flags=accurate_rnd+full_chroma_int,format={pix},setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv")]));
    a.extend(s(&["-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv"]));
    a.extend(video);
    a.extend(s(&["-pix_fmt", pix, "-r", &info.fps, "-map", "0:v"]));
    if let Some((_, g)) = graph {
        a.extend(s(&["-filter_complex", &g, "-map", "[aout]"]));
        a.extend(acodec);
        a.extend(s(&["-ar", &info.audio.rate.to_string(), "-ac", &info.audio.channels.to_string()]));
    }
    if format == "mp4" { a.extend(s(&["-movflags", "+faststart"])); }
    a.extend(s(&["-f", format]));
    a.push(out.to_string_lossy().into_owned());
    Ok(a)
}

/// `rate` (an exact decimal, 0 .. 16) as `atempo` factors, each in
/// ffmpeg's 0.5 .. 2 (older ffmpegs' bound), whose product is `rate`.
fn tempo_chain(rate: &str) -> Vec<String> {
    let mut r: f64 = rate.parse().unwrap_or(1.0);
    let mut out = Vec::new();
    if (r - 1.0).abs() < 1e-12 { return out; }
    while r > 2.0 { out.push("2".to_string()); r /= 2.0; }
    while r < 0.5 { out.push("0.5".to_string()); r /= 0.5; }
    if (r - 1.0).abs() > 1e-12 { out.push(format!("{r:.9}").trim_end_matches('0').trim_end_matches('.').to_string()); }
    out
}

/// The recipe's audio: the `-i` of each source a heard segment uses (input
/// 1 on; input 0 is the frames) and the filter graph, ending in `[aout]`;
/// None when no segment is heard.
pub fn audio_graph(plan: &AudioPlan, dir: &Path, mono: &[bool]) -> Option<(Vec<String>, String)> {
    let heard: Vec<_> = plan.segments.iter().filter(|g| !g.muted && g.length > 0).collect();
    if heard.is_empty() { return None; }
    let mut used: Vec<usize> = Vec::new();
    for g in &heard { if !used.contains(&g.source) { used.push(g.source); } }
    let mut inputs = Vec::new();
    for &k in &used {
        inputs.push("-i".to_string());
        inputs.push(dir.join(&plan.sources[k].file).to_string_lossy().into_owned());
    }
    let (rate, samples) = (plan.rate, plan.samples);
    let mut parts = Vec::new();
    for (n, &k) in used.iter().enumerate() {
        let times = heard.iter().filter(|g| g.source == k).count();
        let pads: String = (0..times).map(|j| format!("[s{k}_{j}]")).collect();
        let up = if mono.get(k).copied().unwrap_or(false) { "pan=stereo|c0=c0|c1=c0," } else { "" };
        parts.push(format!("[{}:a:0]{up}aresample={rate},aformat=sample_fmts=fltp:sample_rates={rate}:channel_layouts=stereo,asplit={times}{pads}", n + 1));
    }
    let mut mix = vec!["[base]".to_string()];
    parts.push(format!("anullsrc=r={rate}:cl=stereo,atrim=end_sample={samples}[base]"));
    let mut next = vec![0usize; plan.sources.len()];
    for (i, g) in heard.iter().enumerate() {
        let j = next[g.source];
        next[g.source] += 1;
        let mut chain = vec![format!("atrim=start_sample={}:end_sample={}", g.from, g.to.max(g.from + 1)), "asetpts=N/SR/TB".to_string()];
        for t in tempo_chain(&g.rate) { chain.push(format!("atempo={t}")); }
        if g.gain != "1" { chain.push(format!("volume={}", g.gain)); }
        chain.push(format!("apad=whole_len={}", g.length));
        chain.push(format!("atrim=end_sample={}", g.length));
        if g.at > 0 { chain.push(format!("adelay=delays={}S:all=1", g.at)); }
        parts.push(format!("[s{}_{j}]{}[m{i}]", g.source, chain.join(",")));
        mix.push(format!("[m{i}]"));
    }
    parts.push(format!("{}amix=inputs={}:duration=first:dropout_transition=0:normalize=0,atrim=end_sample={samples}[aout]", mix.join(""), mix.len()));
    Some((inputs, parts.join(";")))
}

#[cfg(test)]
mod tests {
    use super::*;
    use nome::{AudioSegment, AudioSource, Time};

    #[test]
    fn parses_specs() {
        assert_eq!(parse("ffmpeg").unwrap(), Spec::Ffmpeg("ffmpeg".into()));
        assert_eq!(parse("exec:/opt/bin/ffmpeg").unwrap(), Spec::Ffmpeg("/opt/bin/ffmpeg".into()));
        assert_eq!(parse("exec:[\"ffmpeg\",\"-i\",\"-\"]").unwrap(), Spec::Exec(vec!["ffmpeg".into(), "-i".into(), "-".into()]));
        assert!(parse("gstreamer").is_err());
    }

    #[test]
    fn tempo_chains_stay_in_range() {
        assert!(tempo_chain("1").is_empty());
        assert_eq!(tempo_chain("2"), vec!["2"]);
        assert_eq!(tempo_chain("0.25"), vec!["0.5", "0.5"]);
        assert_eq!(tempo_chain("3"), vec!["2", "1.5"]);
        assert_eq!(tempo_chain("0.3"), vec!["0.5", "0.6"]);
    }

    fn seg(source: usize, muted: bool, at: i64, length: i64, from: i64, to: i64, rate: &str, gain: &str) -> AudioSegment {
        AudioSegment { source, muted, at, length, from, to, rate: rate.into(), gain: gain.into(), tag: "audio".into(), ..Default::default() }
    }

    #[test]
    fn graphs_work_in_samples() {
        let plan = AudioPlan { rate: 48000, channels: 2, samples: 96000, start: Time::default(), duration: Time::default(),
            sources: vec![AudioSource { url: "a".into(), file: "source-0.wav".into(), blob: None },
                          AudioSource { url: "b".into(), file: "source-1.wav".into(), blob: None }],
            segments: vec![seg(1, false, 0, 48000, 0, 48000, "1", "1"), seg(0, true, 0, 10, 0, 10, "1", "1"),
                           seg(1, false, 48000, 24000, 48000, 96000, "2", "0.5")],
            ..Default::default() };
        let (inputs, g) = audio_graph(&plan, Path::new("/d"), &[false, true]).unwrap();
        assert_eq!(inputs, vec!["-i", "/d/source-1.wav"], "only the heard source is an input");
        assert!(g.contains("[1:a:0]pan=stereo|c0=c0|c1=c0,aresample=48000,aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asplit=2[s1_0][s1_1]"), "{g}");
        assert!(g.contains("[s1_1]atrim=start_sample=48000:end_sample=96000,asetpts=N/SR/TB,atempo=2,volume=0.5,apad=whole_len=24000,atrim=end_sample=24000,adelay=delays=48000S:all=1[m1]"), "{g}");
        assert!(g.contains("anullsrc=r=48000:cl=stereo,atrim=end_sample=96000[base]"), "{g}");
        assert!(g.ends_with("[base][m0][m1]amix=inputs=3:duration=first:dropout_transition=0:normalize=0,atrim=end_sample=96000[aout]"), "{g}");
        let silent = AudioPlan { segments: vec![seg(0, true, 0, 10, 0, 10, "1", "1")], ..plan.clone() };
        assert!(audio_graph(&silent, Path::new("/d"), &[]).is_none(), "a muted plan has no audio track");
    }

    #[test]
    fn recipes_follow_the_extension_and_the_preset() {
        let info = StreamInfo { width: 64, height: 48, fps: "30000/1001".into(), start: Time::default(), duration: Time::default(),
            frames: 3, pictures: 1, dpi: 96, format: Default::default(), audio: AudioPlan::default() };
        let all = |_: &str| true;
        let a = ffmpeg_argv("ffmpeg", &info, "mov", "master", None, Path::new("o.mov.part"), &all, &[]).unwrap().join(" ");
        assert!(a.contains("-c:v prores_ks -profile:v 5") && a.contains("-pix_fmt yuva444p10le") && a.contains("-framerate 30000/1001") && a.contains("-r 30000/1001"), "{a}");
        assert!(a.contains("-color_primaries bt709 -color_trc bt709 -colorspace bt709 -color_range tv") && a.ends_with("-f mov o.mov.part"), "{a}");
        let a = ffmpeg_argv("ffmpeg", &info, "mp4", "", None, Path::new("o.part"), &all, &[]).unwrap().join(" ");
        assert!(a.contains("-c:v libx264 -profile:v high -preset medium -crf 20") && a.contains("-movflags +faststart -f mp4"), "{a}");
        let a = ffmpeg_argv("ffmpeg", &info, "mp4", "master", None, Path::new("o.part"), &|e| e != "libx265", &[]).unwrap().join(" ");
        assert!(a.contains("-c:v libx264") && a.contains("-crf 12"), "master without libx265 falls back to x264: {a}");
        let a = ffmpeg_argv("ffmpeg", &info, "webm", "draft", None, Path::new("o.part"), &all, &[]).unwrap().join(" ");
        assert!(a.contains("libvpx-vp9") && a.contains("-deadline realtime") && a.contains("yuva420p"), "{a}");
        let e = ffmpeg_argv("ffmpeg", &info, "mov", "", None, Path::new("o.part"), &|e| e != "prores_ks", &[]).unwrap_err();
        assert!(e.contains("no `prores_ks` encoder"), "{e}");
        assert!(ffmpeg_argv("ffmpeg", &info, "avi", "", None, Path::new("o.part"), &all, &[]).is_err());
    }
}
