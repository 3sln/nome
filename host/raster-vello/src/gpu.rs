//! `vello-gpu`: vello_gpu's Scene, rasterised and composited by wgpu. One
//! device, queue and renderer for the engine, behind a lock: `serial`.

use std::collections::HashMap;
use std::sync::{Arc, Mutex, RwLock};

use vello_cpu::kurbo::{Affine, BezPath, Rect};
use vello_cpu::peniko::{BlendMode, Fill};
use vello_cpu::PaintType;

use crate::tape::{self, Canvas, Res, Words, R};

/// The adapter an engine runs on.
#[derive(Clone, Debug)]
pub struct GpuInfo { pub name: String, pub backend: String, pub device_type: String, pub driver: String }

impl GpuInfo {
    pub fn describe(&self) -> String {
        let driver = if self.driver.is_empty() { String::new() } else { format!(", {}", self.driver) };
        format!("{}, {}, {}{}", self.name, self.backend, self.device_type, driver)
    }
}

struct Gpu {
    device: wgpu::Device,
    queue: wgpu::Queue,
    renderer: vello_gpu::Renderer,
    resources: vello_gpu::Resources,
    /// An error wgpu reported outside a call (validation, out of memory).
    error: Arc<Mutex<Option<String>>>,
    max: u32,
}

/// The GPU engine.
pub struct VelloGpu { gpu: Arc<Mutex<Gpu>>, info: GpuInfo }

impl VelloGpu {
    /// Asks wgpu for an adapter (Vulkan, Metal or DX12; not GL) and makes the
    /// device and renderer, on a thread of its own so a driver that hangs
    /// costs `timeout` and no more. `Ok(None)`: no adapter. The flag is
    /// whether the adapter is hardware (not a CPU implementation).
    pub fn probe(timeout: std::time::Duration) -> R<Option<(VelloGpu, bool)>> {
        let (tx, rx) = std::sync::mpsc::channel();
        std::thread::Builder::new().name("nome-vello-gpu-probe".into()).spawn(move || {
            let r = std::panic::catch_unwind(make).unwrap_or_else(|_| Err("the wgpu probe panicked".into()));
            let _ = tx.send(r);
        }).map_err(|e| format!("no probe thread: {}", e))?;
        match rx.recv_timeout(timeout) {
            Ok(r) => r,
            Err(_) => Err(format!("no adapter answered in {} ms", timeout.as_millis())),
        }
    }

    pub fn info(&self) -> &GpuInfo { &self.info }
}

/// Whether an adapter is a GPU `auto` takes: not a CPU implementation
/// (llvmpipe, lavapipe, WARP), which vello-cpu outruns. An unknown type is
/// not taken either.
pub fn hardware(t: wgpu::DeviceType) -> bool {
    matches!(t, wgpu::DeviceType::IntegratedGpu | wgpu::DeviceType::DiscreteGpu | wgpu::DeviceType::VirtualGpu)
}

fn make() -> R<Option<(VelloGpu, bool)>> {
    let instance = wgpu::Instance::new(wgpu::InstanceDescriptor { backends: wgpu::Backends::PRIMARY, ..wgpu::InstanceDescriptor::new_without_display_handle() });
    let adapter = match pollster::block_on(instance.request_adapter(&wgpu::RequestAdapterOptions {
        power_preference: wgpu::PowerPreference::HighPerformance,
        force_fallback_adapter: false,
        compatible_surface: None,
        ..Default::default()
    })) {
        Ok(a) => a,
        Err(_) => return Ok(None),
    };
    let i = adapter.get_info();
    let hardware = hardware(i.device_type);
    let info = GpuInfo { name: i.name.clone(), backend: format!("{:?}", i.backend), device_type: format!("{:?}", i.device_type), driver: i.driver.clone() };
    let limits = adapter.limits();
    let (device, queue) = pollster::block_on(adapter.request_device(&wgpu::DeviceDescriptor {
        label: Some("nome vello-gpu"),
        required_features: wgpu::Features::empty(),
        required_limits: limits.clone(),
        ..Default::default()
    })).map_err(|e| format!("no device: {}", e))?;
    let error = Arc::new(Mutex::new(None));
    let sink = error.clone();
    device.on_uncaptured_error(Arc::new(move |e: wgpu::Error| {
        let mut s = sink.lock().unwrap_or_else(|p| p.into_inner());
        if s.is_none() { *s = Some(e.to_string()); }
    }));
    let (renderer, resources) = vello_gpu::Renderer::new(&device, &queue, &vello_gpu::RenderTargetConfig {
        format: wgpu::TextureFormat::Rgba8Unorm, width: 256, height: 256,
    });
    let max = limits.max_texture_dimension_2d.min(8192);
    Ok(Some((VelloGpu { gpu: Arc::new(Mutex::new(Gpu { device, queue, renderer, resources, error, max })), info }, hardware)))
}

impl nome::RasterBackend for VelloGpu {
    fn name(&self) -> &str { "vello-gpu" }
    fn capabilities(&self) -> Vec<String> { crate::caps() }
    fn concurrency(&self) -> nome::RasterConcurrency { nome::RasterConcurrency::Serial }
    fn open(&self) -> R<Box<dyn nome::RasterSession>> {
        Ok(Box::new(Session { gpu: self.gpu.clone(), store: RwLock::new(HashMap::new()), textures: Mutex::new(HashMap::new()) }))
    }
}

/// `textures` are the session's images on the device, by resource id,
/// uploaded when a unit first paints one.
struct Session { gpu: Arc<Mutex<Gpu>>, store: RwLock<HashMap<u64, Res>>, textures: Mutex<HashMap<u64, wgpu::TextureView>> }

struct GpuCanvas<'a> {
    scene: &'a mut vello_gpu::Scene,
    device: &'a wgpu::Device,
    queue: &'a wgpu::Queue,
    max: u32,
    textures: &'a mut HashMap<u64, wgpu::TextureView>,
    bindings: &'a mut vello_gpu::TextureBindings,
}

impl Canvas for GpuCanvas<'_> {
    fn set_transform(&mut self, t: Affine) { self.scene.set_transform(t) }
    fn set_paint_transform(&mut self, t: Affine) { self.scene.set_paint_transform(t) }
    fn set_paint(&mut self, p: PaintType) { self.scene.set_paint(p) }
    fn set_fill_rule(&mut self, f: Fill) { self.scene.set_fill_rule(f) }
    fn fill_path(&mut self, p: &BezPath) { self.scene.fill_path(p) }
    fn fill_rect(&mut self, r: &Rect) { self.scene.fill_rect(r) }
    fn push_layer(&mut self, clip: Option<&BezPath>, blend: Option<BlendMode>, opacity: Option<f32>) {
        self.scene.push_layer(clip, blend, opacity, None, None)
    }
    fn pop_layer(&mut self) { self.scene.pop_layer() }
    fn image(&mut self, id: u64, pix: &Arc<vello_cpu::Pixmap>) -> R<vello_cpu::ImageSource> {
        let (w, h) = (pix.width() as u32, pix.height() as u32);
        if w == 0 || h == 0 || w > self.max || h > self.max {
            return Err(format!("a {}x{} image, beyond the device's {} px textures", w, h, self.max));
        }
        let view = match self.textures.get(&id) {
            Some(v) => v.clone(),
            None => {
                let texture = self.device.create_texture(&wgpu::TextureDescriptor {
                    label: Some("nome vello-gpu image"),
                    size: wgpu::Extent3d { width: w, height: h, depth_or_array_layers: 1 },
                    mip_level_count: 1,
                    sample_count: 1,
                    dimension: wgpu::TextureDimension::D2,
                    format: wgpu::TextureFormat::Rgba8Unorm,
                    usage: wgpu::TextureUsages::TEXTURE_BINDING | wgpu::TextureUsages::COPY_DST,
                    view_formats: &[],
                });
                self.queue.write_texture(
                    wgpu::TexelCopyTextureInfo { texture: &texture, mip_level: 0, origin: wgpu::Origin3d::ZERO, aspect: wgpu::TextureAspect::All },
                    pix.data_as_u8_slice(),
                    wgpu::TexelCopyBufferLayout { offset: 0, bytes_per_row: Some(w * 4), rows_per_image: Some(h) },
                    wgpu::Extent3d { width: w, height: h, depth_or_array_layers: 1 },
                );
                let v = texture.create_view(&wgpu::TextureViewDescriptor::default());
                self.textures.insert(id, v.clone());
                v
            }
        };
        let tid = vello_gpu::TextureId(id);
        self.bindings.insert(tid, view);
        Ok(vello_cpu::ImageSource::external_texture(tid, vello_common_region(), pix.may_have_transparency()))
    }
}

fn vello_common_region() -> vello_cpu::TextureRegion { vello_gpu::TextureRegion::Full }

impl nome::RasterSession for Session {
    fn define(&self, r: &nome::RasterResource) -> R<()> {
        let res = tape::resource(r)?;
        self.store.write().unwrap_or_else(|p| p.into_inner()).insert(r.id, res);
        Ok(())
    }

    fn render(&self, u: &nome::RasterUnit, dst: &mut [u8]) -> R<()> {
        let straight = crate::format_ok(&u.format)?;
        if dst.len() != u.width as usize * u.height as usize * 4 { return Err("a destination that is not the unit's size".into()); }
        let (w, h) = (u16::try_from(u.width).map_err(|_| "a unit wider than 65535")?, u16::try_from(u.height).map_err(|_| "a unit taller than 65535")?);
        let words = tape::words_of(&u.tape)?;
        let s = Words(&words);
        let head = tape::header(s, u.width, u.height)?;
        let rects = crate::regions(u);
        if rects.is_empty() || w == 0 || h == 0 { return Ok(()); }
        if s.at(18).ok() == Some(65) {
            crate::flood_into(dst, u.width, &rects, tape::flood(s)?);
        } else {
            let mut g = self.gpu.lock().unwrap_or_else(|p| p.into_inner());
            let g = &mut *g;
            let mut scene = vello_gpu::Scene::new(w, h);
            let cull = crate::cpu::cull_rects(u, &rects);
            let mut bindings = vello_gpu::TextureBindings::new();
            {
                let store = self.store.read().unwrap_or_else(|p| p.into_inner());
                let mut textures = self.textures.lock().unwrap_or_else(|p| p.into_inner());
                let mut c = GpuCanvas { scene: &mut scene, device: &g.device, queue: &g.queue, max: g.max, textures: &mut textures, bindings: &mut bindings };
                crate::cpu::record(&mut c, &store, &words, &head, cull.as_deref())?;
            }
            // what is drawn: the regions' bounding box, in tiles the device takes
            let bx = rects.iter().fold((i32::MAX, i32::MAX, 0, 0), |b, r| (b.0.min(r.x0), b.1.min(r.y0), b.2.max(r.x1), b.3.max(r.y1)));
            let step = g.max as i32;
            let mut ty = bx.1;
            while ty < bx.3 {
                let mut tx = bx.0;
                let th = step.min(bx.3 - ty);
                while tx < bx.2 {
                    let tw = step.min(bx.2 - tx);
                    let tile = nome::RasterRect { x0: tx, y0: ty, x1: tx + tw, y1: ty + th };
                    let pix = draw(g, &scene, &bindings, tile)?;
                    // copy back only what lies in a region
                    for r in &rects {
                        let (x0, y0, x1, y1) = (r.x0.max(tile.x0), r.y0.max(tile.y0), r.x1.min(tile.x1), r.y1.min(tile.y1));
                        if x1 <= x0 || y1 <= y0 { continue; }
                        for y in y0..y1 {
                            let from = (((y - tile.y0) * tw + (x0 - tile.x0)) * 4) as usize;
                            let at = ((y as usize * u.width as usize) + x0 as usize) * 4;
                            let n = (x1 - x0) as usize * 4;
                            dst[at..at + n].copy_from_slice(&pix[from..from + n]);
                        }
                    }
                    tx += tw;
                }
                ty += th;
            }
        }
        if straight { crate::unpremultiply(dst, u.width, &rects); }
        Ok(())
    }
}

/// Rasterises `scene` over the device rectangle `t` and reads it back:
/// premultiplied RGBA8, `t`'s rows.
fn draw(g: &mut Gpu, scene: &vello_gpu::Scene, bindings: &vello_gpu::TextureBindings, t: nome::RasterRect) -> R<Vec<u8>> {
    let (tw, th) = ((t.x1 - t.x0) as u32, (t.y1 - t.y0) as u32);
    let texture = g.device.create_texture(&wgpu::TextureDescriptor {
        label: Some("nome vello-gpu target"),
        size: wgpu::Extent3d { width: tw, height: th, depth_or_array_layers: 1 },
        mip_level_count: 1,
        sample_count: 1,
        dimension: wgpu::TextureDimension::D2,
        format: wgpu::TextureFormat::Rgba8Unorm,
        usage: wgpu::TextureUsages::RENDER_ATTACHMENT | wgpu::TextureUsages::COPY_SRC,
        view_formats: &[],
    });
    let view = texture.create_view(&wgpu::TextureViewDescriptor::default());
    let mut encoder = g.device.create_command_encoder(&wgpu::CommandEncoderDescriptor { label: Some("nome vello-gpu") });
    let mut options = vello_gpu::RenderOptions::default();
    options.offset = (-t.x0, -t.y0);
    g.renderer.render(scene, &mut g.resources, &mut encoder, vello_gpu::RenderTarget { view: &view, depth_view: None },
                      bindings, options).map_err(|e| format!("vello_gpu: {}", e))?;
    let row = (tw * 4).next_multiple_of(256);
    let buffer = g.device.create_buffer(&wgpu::BufferDescriptor {
        label: Some("nome vello-gpu readback"),
        size: row as u64 * th as u64,
        usage: wgpu::BufferUsages::COPY_DST | wgpu::BufferUsages::MAP_READ,
        mapped_at_creation: false,
    });
    encoder.copy_texture_to_buffer(
        wgpu::TexelCopyTextureInfo { texture: &texture, mip_level: 0, origin: wgpu::Origin3d::ZERO, aspect: wgpu::TextureAspect::All },
        wgpu::TexelCopyBufferInfo { buffer: &buffer, layout: wgpu::TexelCopyBufferLayout { offset: 0, bytes_per_row: Some(row), rows_per_image: None } },
        wgpu::Extent3d { width: tw, height: th, depth_or_array_layers: 1 },
    );
    g.queue.submit([encoder.finish()]);
    let (tx, rx) = std::sync::mpsc::channel();
    buffer.slice(..).map_async(wgpu::MapMode::Read, move |r| { let _ = tx.send(r); });
    g.device.poll(wgpu::PollType::wait_indefinitely()).map_err(|e| format!("wgpu poll: {}", e))?;
    rx.recv().map_err(|_| "the readback never mapped")?.map_err(|e| format!("wgpu readback: {}", e))?;
    if let Some(e) = g.error.lock().unwrap_or_else(|p| p.into_inner()).take() { return Err(format!("wgpu: {}", e)); }
    let mut out = Vec::with_capacity(tw as usize * th as usize * 4);
    {
        let mapped = buffer.slice(..).get_mapped_range().map_err(|e| format!("wgpu readback: {}", e))?;
        for r in mapped.chunks_exact(row as usize) { out.extend_from_slice(&r[..tw as usize * 4]); }
    }
    buffer.unmap();
    Ok(out)
}
