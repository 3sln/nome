//! `vello-cpu`: vello_cpu's RenderContext.

use std::collections::HashMap;
use std::sync::{Arc, Mutex, RwLock};

use vello_cpu::kurbo::{Affine, BezPath, Rect};
use vello_cpu::peniko::{BlendMode, Fill};
use vello_cpu::{PaintType, PixmapMut, RasterizerSettings, RenderContext, RenderSettings, Resources, TargetInit};

use crate::tape::{self, Canvas, List, Res, Walk, Words, R};

/// The CPU engine. `threads` 0 rasterises on the calling thread; N > 0 on N
/// workers of each render context (vello_cpu's own pool).
pub struct VelloCpu { threads: u16 }

impl VelloCpu {
    pub fn new(threads: u16) -> VelloCpu { VelloCpu { threads } }
    pub fn threads(&self) -> u16 { self.threads }
}

/// vello_cpu's default: the machine's parallelism less one, at most 8.
pub fn default_threads() -> u16 {
    (std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1).saturating_sub(1) as u16).min(8)
}

impl nome::RasterBackend for VelloCpu {
    fn name(&self) -> &str { "vello-cpu" }
    fn capabilities(&self) -> Vec<String> { crate::caps() }
    fn concurrency(&self) -> nome::RasterConcurrency { nome::RasterConcurrency::Concurrent }
    fn open(&self) -> R<Box<dyn nome::RasterSession>> {
        Ok(Box::new(Session::sharing(self.threads, Arc::new(RwLock::new(HashMap::new())))))
    }
}

/// A render context and its resources, kept for the next unit of its size.
struct Ctx { ctx: RenderContext, res: Resources }

pub(crate) struct Session {
    threads: u16,
    store: Arc<RwLock<HashMap<u64, Res>>>,
    pool: Mutex<Vec<Ctx>>,
}

pub(crate) struct CpuCanvas<'a> { pub ctx: &'a mut RenderContext }

impl Canvas for CpuCanvas<'_> {
    fn set_transform(&mut self, t: Affine) { self.ctx.set_transform(t) }
    fn set_paint_transform(&mut self, t: Affine) { self.ctx.set_paint_transform(t) }
    fn set_paint(&mut self, p: PaintType) { self.ctx.set_paint(p) }
    fn set_fill_rule(&mut self, f: Fill) { self.ctx.set_fill_rule(f) }
    fn fill_path(&mut self, p: &BezPath) { self.ctx.fill_path(p) }
    fn fill_rect(&mut self, r: &Rect) { self.ctx.fill_rect(r) }
    fn push_layer(&mut self, clip: Option<&BezPath>, blend: Option<BlendMode>, opacity: Option<f32>) {
        self.ctx.push_layer(clip, blend, opacity, None, None)
    }
    fn pop_layer(&mut self) { self.ctx.pop_layer() }
}

/// Records unit `u`'s tape onto `c`, culled to `rects` when it has a hint.
pub(crate) fn record<C: Canvas>(c: &mut C, store: &HashMap<u64, Res>, words: &[i32], h: &tape::Header, cull: Option<&[Rect]>) -> R<()> {
    let s = Words(words);
    let (ids, _) = tape::table(s, h.table)?;
    let list = List { s, ids: &ids };
    Walk { store, cull }.walk(c, &list, h.commands.0, h.commands.1, h.base, 0)
}

pub(crate) fn cull_rects(u: &nome::RasterUnit, rects: &[nome::RasterRect]) -> Option<Vec<Rect>> {
    u.damage.as_ref().map(|_| rects.iter().map(|r| Rect::new(r.x0 as f64, r.y0 as f64, r.x1 as f64, r.y1 as f64)).collect())
}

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
            let mut cx = self.take(w, h);
            cx.ctx.reset();
            let cull = cull_rects(u, &rects);
            let r = {
                let store = self.store.read().unwrap_or_else(|p| p.into_inner());
                let mut c = CpuCanvas { ctx: &mut cx.ctx };
                record(&mut c, &store, &words, &head, cull.as_deref())
            };
            if let Err(e) = r { cx.ctx.reset(); self.give(cx); return Err(e); }
            cx.ctx.flush();
            let clear = RasterizerSettings { target_init: TargetInit::Clear(vello_cpu::color::AlphaColor::TRANSPARENT), ..Default::default() };
            if u.damage.is_none() {
                let target = PixmapMut::new(w, h, dst).ok_or("a destination that is not the unit's size")?;
                cx.ctx.render_with(target, &mut cx.res, clear);
            } else {
                // each region rasterised alone, the scene's origin offset onto it: the
                // same strips as the whole frame's, so the same pixels
                for r in &rects {
                    let (rw, rh) = ((r.x1 - r.x0) as u16, (r.y1 - r.y0) as u16);
                    let mut buf = vec![0u8; rw as usize * rh as usize * 4];
                    let target = PixmapMut::new(rw, rh, &mut buf).ok_or("a region buffer")?;
                    cx.ctx.render_with(target, &mut cx.res, RasterizerSettings { offset: (-r.x0, -r.y0), ..clear });
                    for y in 0..rh as usize {
                        let at = ((r.y0 as usize + y) * u.width as usize + r.x0 as usize) * 4;
                        dst[at..at + rw as usize * 4].copy_from_slice(&buf[y * rw as usize * 4..(y + 1) * rw as usize * 4]);
                    }
                }
            }
            cx.ctx.reset();
            self.give(cx);
        }
        if straight { crate::unpremultiply(dst, u.width, &rects); }
        Ok(())
    }
}

impl Session {
    /// A session over `store`, which another session may define into: the
    /// GPU session's fallback for a unit the device cannot take (VT-174).
    pub(crate) fn sharing(threads: u16, store: Arc<RwLock<HashMap<u64, Res>>>) -> Session {
        Session { threads, store, pool: Mutex::new(Vec::new()) }
    }

    /// A pooled context of this size, or a new one.
    fn take(&self, w: u16, h: u16) -> Ctx {
        let mut pool = self.pool.lock().unwrap_or_else(|p| p.into_inner());
        if let Some(i) = pool.iter().position(|c| c.ctx.width() == w && c.ctx.height() == h) { return pool.swap_remove(i); }
        drop(pool);
        let settings = RenderSettings { num_threads: self.threads, ..RenderSettings::default() };
        Ctx { ctx: RenderContext::new_with(w, h, settings), res: Resources::new() }
    }
    fn give(&self, c: Ctx) {
        let mut pool = self.pool.lock().unwrap_or_else(|p| p.into_inner());
        if pool.len() < 8 { pool.push(c); }
    }
}
