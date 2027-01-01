//! VT-107: NOME'S VELLO RASTER BACKENDS -- raster tape v3 (seam v3,
//! docs/raster-backend.md) drawn by Linebender's Vello, pure Rust.
//!
//! - [`VelloCpu`] (`vello-cpu`): vello_cpu's sparse-strip rasteriser, SIMD,
//!   on `threads` worker threads of its own (0: the calling thread).
//!   `concurrent`.
//! - [`VelloGpu`] (`vello-gpu`, the `gpu` feature): vello_gpu, the same
//!   architecture with rasterising and compositing on the GPU through wgpu.
//!   One device and queue for the process; `serial`.
//! - [`Auto`] (`auto`): the GPU when a hardware adapter answers within a
//!   short timeout, else the CPU; chosen at the first raster unit, once.
//!
//! Both engines record the same scene (`tape.rs` over vello_common's model)
//! and declare the same words: fills (both rules), strokes and dashes,
//! clips, transforms, isolated groups with opacity and the sixteen blend
//! modes, alpha and blend scopes, axial and radial gradients, images, tile
//! lattices, pictures, glyphs from font resources (`glyph-font`), glyph
//! outlines and the sRGB flood primitive; the display format premultiplied
//! or straight. Patterns, masks, mesh gradients and the other filter
//! primitives are left to the built-in by not declaring them. Vello writes
//! 8-bit premultiplied samples only (vello_gpu's targets are `Rgba8Unorm`),
//! so neither declares a deep sample.
//!
//! A session keeps what it is given by content id: images premultiplied
//! once, fonts parsed once, pictures with their tables read, gradients.
//! A damage hint is honoured: only the regions are rasterised (the scene
//! leaves out draws whose device box misses every region), each region's
//! pixels are the full redraw's, and nothing outside them is written.

mod tape;
mod cpu;
#[cfg(feature = "gpu")]
mod gpu;

pub use cpu::{default_threads, VelloCpu};
#[cfg(feature = "gpu")]
pub use gpu::{GpuInfo, Report, VelloGpu};

use tape::R;

/// The words both engines declare.
pub const CAPS: &[&str] = &["fill", "fill-evenodd", "stroke", "clip", "transform", "group", "opacity", "blend",
                            "gradient-linear", "gradient-radial", "image", "image-tile", "picture",
                            "glyph-font", "glyph-outline", "filter-flood", "alpha-straight"];

fn caps() -> Vec<String> { CAPS.iter().map(|w| w.to_string()).collect() }

/// Whether the unit's format is one both engines answer in: the display
/// format, premultiplied or straight. Answers whether it is straight.
fn format_ok(f: &nome::RasterFrameFormat) -> R<bool> {
    if f.sample != "u8" || f.primaries != "srgb" || f.transfer != "srgb" || f.compositing != "srgb" {
        return Err(format!("a frame format this backend does not draw ({} {} {} {})", f.sample, f.primaries, f.transfer, f.compositing));
    }
    match f.alpha.as_str() { "premultiplied" => Ok(false), "straight" => Ok(true), a => Err(format!("alpha {:?}", a)) }
}

/// The device rectangles a unit asks to be drawn: the damage hint's regions
/// cut to the surface, or the whole surface.
fn regions(u: &nome::RasterUnit) -> Vec<nome::RasterRect> {
    let whole = nome::RasterRect { x0: 0, y0: 0, x1: u.width as i32, y1: u.height as i32 };
    match &u.damage {
        None => vec![whole],
        Some(d) => d.regions.iter().map(|r| nome::RasterRect {
            x0: r.x0.clamp(0, whole.x1), y0: r.y0.clamp(0, whole.y1), x1: r.x1.clamp(0, whole.x1), y1: r.y1.clamp(0, whole.y1),
        }).filter(|r| r.x1 > r.x0 && r.y1 > r.y0).collect(),
    }
}

/// Straight alpha from premultiplied, in place, over the rectangles.
fn unpremultiply(dst: &mut [u8], width: u32, rects: &[nome::RasterRect]) {
    for r in rects {
        for y in r.y0..r.y1 {
            let row = (y as usize * width as usize + r.x0 as usize) * 4..(y as usize * width as usize + r.x1 as usize) * 4;
            for p in dst[row].chunks_exact_mut(4) {
                let a = p[3] as u32;
                if a != 0 && a != 255 {
                    for c in &mut p[..3] { *c = ((*c as u32 * 255 + a / 2) / a).min(255) as u8; }
                }
            }
        }
    }
}

/// A flood unit's colour over the rectangles.
fn flood_into(dst: &mut [u8], width: u32, rects: &[nome::RasterRect], px: [u8; 4]) {
    for r in rects {
        for y in r.y0..r.y1 {
            let row = (y as usize * width as usize + r.x0 as usize) * 4..(y as usize * width as usize + r.x1 as usize) * 4;
            for p in dst[row].chunks_exact_mut(4) { p.copy_from_slice(&px); }
        }
    }
}

/// What `auto` chose, and why.
#[derive(Clone)]
enum Choice {
    Cpu(std::sync::Arc<VelloCpu>, String),
    #[cfg(feature = "gpu")]
    Gpu(std::sync::Arc<VelloGpu>, String),
}

/// `auto`: vello-gpu when a hardware adapter answers, else vello-cpu. The
/// choice is made once, when nome first asks the backend about a unit (its
/// concurrency or a session), so a render with no raster unit never touches
/// the GPU. `probe` finds the GPU (see [`Auto::new`]); `on_choice` hears the
/// choice once (the CLI's `--raster-report`).
pub struct Auto {
    threads: u16,
    probe: fn() -> Result<Option<Probed>, String>,
    on_choice: Option<std::sync::Arc<dyn Fn(&str) + Send + Sync>>,
    choice: std::sync::OnceLock<Choice>,
}

/// A GPU the probe found: the engine on it and whether it is hardware.
#[cfg(feature = "gpu")]
pub struct Probed { pub gpu: VelloGpu, pub hardware: bool }
#[cfg(not(feature = "gpu"))]
pub enum Probed {}

/// Whether `auto` takes a probed GPU: only a hardware adapter, as a software
/// one (llvmpipe, lavapipe, WARP) is slower than vello-cpu.
pub fn auto_takes(p: &Probed) -> bool {
    #[cfg(feature = "gpu")]
    { p.hardware }
    #[cfg(not(feature = "gpu"))]
    { match *p {} }
}

/// The default probe: `VelloGpu::probe` with a 2 s timeout (no panic, no
/// hang on a headless machine); none without the `gpu` feature, or when
/// `NOME_RASTER_GPU=off`.
pub fn default_probe() -> Result<Option<Probed>, String> {
    if std::env::var("NOME_RASTER_GPU").map(|v| v == "off").unwrap_or(false) { return Ok(None); }
    #[cfg(feature = "gpu")]
    { VelloGpu::probe(std::time::Duration::from_secs(2)).map(|o| o.map(|(gpu, hardware)| Probed { gpu, hardware })) }
    #[cfg(not(feature = "gpu"))]
    { Ok(None) }
}

impl Auto {
    /// `threads` for vello-cpu when it is chosen; `probe` is usually
    /// [`default_probe`].
    pub fn new(threads: u16, probe: fn() -> Result<Option<Probed>, String>, on_choice: Option<Box<dyn Fn(&str) + Send + Sync>>) -> Auto {
        Auto { threads, probe, on_choice: on_choice.map(std::sync::Arc::from), choice: std::sync::OnceLock::new() }
    }

    fn choice(&self) -> &Choice {
        self.choice.get_or_init(|| {
            let cpu = |why: String| Choice::Cpu(std::sync::Arc::new(VelloCpu::new(self.threads)), why);
            let c = match std::panic::catch_unwind(self.probe) {
                Err(_) => cpu("the GPU probe panicked".into()),
                Ok(Err(e)) => cpu(format!("no GPU: {}", e)),
                Ok(Ok(None)) => cpu("no GPU adapter".into()),
                #[allow(unreachable_patterns)]
                Ok(Ok(Some(p))) => {
                    if auto_takes(&p) {
                        #[cfg(feature = "gpu")]
                        {
                            // VT-174: the GPU's fallback units are heard where the choice is.
                            let why = p.gpu.info().describe();
                            Choice::Gpu(std::sync::Arc::new(p.gpu.reporting(self.on_choice.clone()).cpu_threads(self.threads)), why)
                        }
                        #[cfg(not(feature = "gpu"))]
                        { unreachable!() }
                    } else {
                        #[cfg(feature = "gpu")]
                        { cpu(format!("only a software adapter ({})", p.gpu.info().describe())) }
                        #[cfg(not(feature = "gpu"))]
                        { unreachable!() }
                    }
                }
            };
            if let Some(f) = &self.on_choice { f(&self.describe_choice(&c)); }
            c
        })
    }

    fn describe_choice(&self, c: &Choice) -> String {
        match c {
            Choice::Cpu(b, why) => format!("auto chose vello-cpu ({} threads; {})", b.threads(), why),
            #[cfg(feature = "gpu")]
            Choice::Gpu(_, why) => format!("auto chose vello-gpu ({})", why),
        }
    }

    /// The engine chosen: `vello-cpu` or `vello-gpu`. Makes the choice.
    pub fn chosen(&self) -> &'static str {
        match self.choice() { Choice::Cpu(..) => "vello-cpu", #[cfg(feature = "gpu")] Choice::Gpu(..) => "vello-gpu" }
    }

    fn inner(&self) -> &dyn nome::RasterBackend {
        match self.choice() { Choice::Cpu(b, _) => &**b, #[cfg(feature = "gpu")] Choice::Gpu(b, _) => &**b }
    }
}

impl nome::RasterBackend for Auto {
    fn name(&self) -> &str { match self.choice.get() { Some(_) => self.inner().name(), None => "auto" } }
    fn capabilities(&self) -> Vec<String> { caps() }
    fn concurrency(&self) -> nome::RasterConcurrency { self.inner().concurrency() }
    fn open(&self) -> R<Box<dyn nome::RasterSession>> { self.inner().open() }
}

#[cfg(test)]
mod tests;
