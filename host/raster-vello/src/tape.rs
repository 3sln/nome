//! Raster tape v3 (docs/raster-backend.md) walked onto a Vello canvas. Both
//! engines record the same scene through [`Canvas`]: vello_cpu's
//! `RenderContext` and vello_gpu's `Scene` share vello_common's paints,
//! paths and layer model, so what one draws the other draws the same way.
//!
//! A malformed stream or resource is an `Err`, never a panic.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};

use skrifa::MetadataProvider;
use vello_cpu::color::{AlphaColor, DynamicColor, Srgb};
use vello_cpu::kurbo::{self, Affine, BezPath, Cap, Join, PathEl, Rect, Shape, Stroke, StrokeOpts};
use vello_cpu::peniko::{self, BlendMode, ColorStop, Extend, Fill, Gradient, ImageQuality, ImageSampler, Mix};
use vello_cpu::{Image, ImageSource, PaintType, Pixmap};

/// How far a flattened curve may stray from the true one, in device pixels.
/// Vello flattens at 0.25 px, which shows on circles and small glyphs (the
/// conformance kit's edge-coverage suite); so every curve -- path, stroke
/// outline, glyph -- is flattened here first and Vello is handed lines.
pub const TOLERANCE_PX: f64 = 0.005;

pub type R<T> = Result<T, String>;

/// What both engines' scene recorders offer, in vello_common's terms.
pub trait Canvas {
    fn set_transform(&mut self, t: Affine);
    fn set_paint_transform(&mut self, t: Affine);
    fn set_paint(&mut self, p: PaintType);
    fn set_fill_rule(&mut self, f: Fill);
    fn fill_path(&mut self, p: &BezPath);
    fn fill_rect(&mut self, r: &Rect);
    fn push_layer(&mut self, clip: Option<&BezPath>, blend: Option<BlendMode>, opacity: Option<f32>);
    fn pop_layer(&mut self);
    /// The source an image paint samples: the pixmap itself (vello-cpu), or
    /// the engine's own copy of resource `id` (vello-gpu, which samples
    /// textures only).
    fn image(&mut self, _id: u64, pix: &Arc<Pixmap>) -> R<ImageSource> { Ok(ImageSource::Pixmap(pix.clone())) }
}

/// A font the session holds: its bytes, units per em, and the outlines
/// drawn so far, by glyph id, in font units (y up), unhinted -- the
/// built-in's outlines.
pub struct Font {
    data: Arc<Vec<u8>>,
    upem: f64,
    outlines: Mutex<HashMap<u32, Option<Arc<BezPath>>>>,
}

struct Pen(BezPath);

impl skrifa::outline::OutlinePen for Pen {
    fn move_to(&mut self, x: f32, y: f32) { self.0.move_to((x as f64, y as f64)) }
    fn line_to(&mut self, x: f32, y: f32) { self.0.line_to((x as f64, y as f64)) }
    fn quad_to(&mut self, cx: f32, cy: f32, x: f32, y: f32) { self.0.quad_to((cx as f64, cy as f64), (x as f64, y as f64)) }
    fn curve_to(&mut self, a: f32, b: f32, c: f32, d: f32, x: f32, y: f32) {
        self.0.curve_to((a as f64, b as f64), (c as f64, d as f64), (x as f64, y as f64))
    }
    fn close(&mut self) { self.0.close_path() }
}

impl Font {
    fn new(data: Vec<u8>) -> Font {
        let data = Arc::new(data);
        let upem = skrifa::FontRef::new(&data).ok().and_then(|f| {
            use skrifa::raw::TableProvider;
            f.head().ok().map(|h| h.units_per_em() as f64)
        }).filter(|u| *u > 0.0).unwrap_or(1000.0);
        Font { data, upem, outlines: Mutex::new(HashMap::new()) }
    }

    /// Glyph `gid`'s outline in font units; None for a glyph the font cannot
    /// outline (which, as in the built-in, draws nothing).
    fn outline(&self, gid: u32) -> Option<Arc<BezPath>> {
        if let Some(o) = self.outlines.lock().unwrap_or_else(|p| p.into_inner()).get(&gid) { return o.clone(); }
        let o = (|| {
            let font = skrifa::FontRef::new(&self.data).ok()?;
            let glyph = font.outline_glyphs().get(skrifa::GlyphId::new(gid))?;
            let mut pen = Pen(BezPath::new());
            let settings = skrifa::outline::DrawSettings::unhinted(skrifa::instance::Size::unscaled(), skrifa::instance::LocationRef::default());
            glyph.draw(settings, &mut pen).ok()?;
            Some(Arc::new(pen.0))
        })();
        self.outlines.lock().unwrap_or_else(|p| p.into_inner()).insert(gid, o.clone());
        o
    }
}

/// An upper bound on how much `t` stretches a length.
fn stretch(t: Affine) -> f64 {
    let [a, b, c, d, _, _] = t.as_coeffs();
    (a * a + b * b + c * c + d * d).sqrt().max(1e-12)
}

/// `p` with its curves flattened to lines fine enough under `ctm`
/// ([`TOLERANCE_PX`]); a path of lines alone is returned as it is.
fn fine(p: BezPath, ctm: Affine) -> BezPath {
    if !p.elements().iter().any(|e| matches!(e, PathEl::QuadTo(..) | PathEl::CurveTo(..))) { return p; }
    let mut out = BezPath::new();
    kurbo::flatten(p.elements().iter().copied(), TOLERANCE_PX / stretch(ctm), |e| out.push(e));
    out
}

/// A stroke's outline, to fill nonzero: kurbo's stroker (Vello's own) at
/// [`TOLERANCE_PX`], then flattened.
fn outline_of(p: &BezPath, s: &Stroke, ctm: Affine) -> BezPath {
    let tol = TOLERANCE_PX / stretch(ctm);
    fine(kurbo::stroke(p.elements().iter().copied(), s, &StrokeOpts::default(), tol), ctm)
}

/// A resource the session holds.
pub enum Res {
    /// A pixel image, premultiplied once when defined; `smooth` its hint.
    /// `id` is the resource's: how an engine that keeps images of its own
    /// (vello-gpu's textures) finds them.
    Image { id: u64, pix: Arc<Pixmap>, smooth: bool },
    /// A nested command list: its table then its commands (from
    /// `commands`); `w` x `h` its size in layout units.
    Picture { words: Vec<i32>, ids: Vec<u64>, commands: usize, w: i32, h: i32 },
    /// Command 17's record.
    Gradient(Vec<i32>),
    /// An image of nothing.
    Empty,
    Font(Font),
}

pub fn words_of(b: &[u8]) -> R<Vec<i32>> {
    if b.len() % 4 != 0 { return Err("data that is not whole words".into()); }
    Ok(b.chunks_exact(4).map(|w| i32::from_le_bytes([w[0], w[1], w[2], w[3]])).collect())
}

/// A command list's words, bounds-checked.
#[derive(Clone, Copy)]
pub struct Words<'a>(pub &'a [i32]);

impl Words<'_> {
    pub fn at(&self, i: usize) -> R<i32> { self.0.get(i).copied().ok_or_else(|| format!("word {} is past the list", i)) }
    pub fn idx(&self, i: usize) -> R<usize> {
        let v = self.at(i)?;
        if v < 0 { return Err(format!("word {} is negative where a count or offset is", i)); }
        Ok(v as usize)
    }
}

/// The resource table at `at` of a list: the ids in index order, and where
/// the table ends.
pub fn table(s: Words, at: usize) -> R<(Vec<u64>, usize)> {
    let n = s.idx(at)?;
    if at + 1 + 3 * n > s.0.len() { return Err("a resource table runs past its list".into()); }
    let mut ids = Vec::with_capacity(n);
    for i in 0..n {
        let e = at + 1 + 3 * i;
        ids.push(((s.at(e + 1)? as u32 as u64) << 32) | s.at(e + 2)? as u32 as u64);
    }
    Ok((ids, at + 1 + 3 * n))
}

fn mix_of(k: i32) -> Mix {
    use Mix::*;
    match k {
        1 => Multiply, 2 => Screen, 3 => Overlay, 4 => Darken, 5 => Lighten, 6 => ColorDodge, 7 => ColorBurn,
        8 => HardLight, 9 => SoftLight, 10 => Difference, 11 => Exclusion, 12 => Hue, 13 => Saturation,
        14 => Color, 15 => Luminosity, _ => Normal,
    }
}

fn colour(word: i32, alpha: i32) -> AlphaColor<Srgb> {
    let u = word as u32;
    let a = ((u >> 24) & 255) * alpha.clamp(0, 255) as u32 / 255;
    AlphaColor::from_rgba8(((u >> 16) & 255) as u8, ((u >> 8) & 255) as u8, (u & 255) as u8, a as u8)
}

fn rule(r: i32) -> Fill { if r == 1 { Fill::EvenOdd } else { Fill::NonZero } }

/// A vectorpath (`[op, count, args]`: 1 move, 2 line, 3 cubic, 4 close) in
/// 1/1024 px from word `from` to `end`.
fn vector_path(s: Words, from: usize, end: usize) -> R<BezPath> {
    let mut b = BezPath::new();
    let mut p = from;
    let mut open = false;
    while p < end {
        let op = s.at(p)?;
        let n = s.idx(p + 1)?;
        if p + 2 + n > end { return Err("a path verb runs past its command".into()); }
        let f = |k: usize| -> R<f64> { Ok(s.at(p + 2 + k)? as f64) };
        match op {
            1 if n >= 2 => { b.move_to((f(0)?, f(1)?)); open = true; }
            2 if n >= 2 && open => b.line_to((f(0)?, f(1)?)),
            3 if n >= 6 && open => b.curve_to((f(0)?, f(1)?), (f(2)?, f(3)?), (f(4)?, f(5)?)),
            4 if open => b.close_path(),
            _ => {}
        }
        p += 2 + n;
    }
    Ok(b)
}

/// Rings of points in layout units (1/64 px), each ring closed: the polygon
/// form of commands 1 and 4, in 1/1024 px.
fn ring_path(s: Words, from: usize, end: usize) -> R<BezPath> {
    let mut b = BezPath::new();
    let rings = s.idx(from)?;
    let mut p = from + 1;
    for _ in 0..rings {
        let n = s.idx(p)?;
        if p + 1 + 2 * n > end { return Err("a ring runs past its command".into()); }
        for k in 0..n {
            let (x, y) = (s.at(p + 1 + 2 * k)? as f64 * 16.0, s.at(p + 2 + 2 * k)? as f64 * 16.0);
            if k == 0 { b.move_to((x, y)) } else { b.line_to((x, y)) }
        }
        if n > 0 { b.close_path(); }
        p += 1 + 2 * n;
    }
    Ok(b)
}

/// Command 11's stroke operands from `at` (width, cap, join, Q16 miter, dash
/// offset, dash count, dashes; lengths 1/1024 px), and where they end.
fn stroke_of(s: Words, at: usize) -> R<(Stroke, usize)> {
    let width = s.at(at)? as f64;
    let cap = match s.at(at + 1)? { 1 => Cap::Round, 2 => Cap::Square, _ => Cap::Butt };
    let join = match s.at(at + 2)? { 1 => Join::Round, 2 => Join::Bevel, _ => Join::Miter };
    let miter = s.at(at + 3)? as f64 / 65536.0;
    let offset = s.at(at + 4)? as f64;
    let n = s.idx(at + 5)?;
    let mut dashes = Vec::with_capacity(n);
    for k in 0..n { dashes.push(s.at(at + 6 + k)? as f64); }
    let mut st = Stroke::new(width).with_caps(cap).with_join(join).with_miter_limit(miter.max(1.0));
    // An odd list repeats itself (SVG); an all-zero one draws a solid line.
    if n > 0 && dashes.iter().all(|d| *d >= 0.0) && dashes.iter().any(|d| *d > 0.0) {
        if n % 2 == 1 { let d = dashes.clone(); dashes.extend(d); }
        st = st.with_dashes(offset, dashes);
    }
    Ok((st, at + 6 + n))
}

/// A gradient record (kind, spread, six coordinates, a matrix, stops) and
/// its gradient-to-user matrix; None for a kind this backend does not draw.
fn gradient(g: Words, alpha: i32) -> R<Option<(Gradient, Affine)>> {
    let kind = g.at(0)?;
    let extend = match g.at(1)? { 1 => Extend::Repeat, 2 => Extend::Reflect, _ => Extend::Pad };
    let c = |k: usize| -> R<f64> { Ok(g.at(2 + k)? as f64) };
    let m = |k: usize| -> R<f64> { Ok(g.at(8 + k)? as f64) };
    let local = Affine::new([m(0)? / 65536.0, m(1)? / 65536.0, m(2)? / 65536.0, m(3)? / 65536.0, m(4)?, m(5)?]);
    let count = g.idx(14)?;
    let mut stops: Vec<ColorStop> = Vec::with_capacity(count.max(2));
    for k in 0..count {
        let at = 15 + 3 * k;
        let word = g.at(at + 1)? as u32;
        let a = (g.at(at + 2)?.clamp(0, 65536) as f32 / 65536.0) * alpha.clamp(0, 255) as f32 / 255.0;
        let col = AlphaColor::<Srgb>::new([((word >> 16) & 255) as f32 / 255.0, ((word >> 8) & 255) as f32 / 255.0,
                                           (word & 255) as f32 / 255.0, a]);
        stops.push(ColorStop { offset: (g.at(at)? as f32 / 65536.0).clamp(0.0, 1.0), color: DynamicColor::from_alpha_color(col) });
    }
    if stops.is_empty() { return Ok(None); }
    if stops.len() == 1 { let s = stops[0]; stops.push(ColorStop { offset: 1.0, ..s }); }
    let gr = match kind {
        2 => Gradient::new_linear((c(0)?, c(1)?), (c(2)?, c(3)?)),
        3 => Gradient::new_two_point_radial((c(0)?, c(1)?), c(2)? as f32, (c(3)?, c(4)?), c(5)? as f32),
        _ => return Ok(None),
    };
    Ok(Some((gr.with_extend(extend).with_stops(stops.as_slice()), local)))
}

/// The end of the scope opened just before `at` by `open`, closed by `close`.
fn matching(s: Words, mut at: usize, end: usize, open: i32, close: i32) -> R<usize> {
    let mut depth = 1;
    while at < end {
        let op = s.at(at)?;
        if op == open { depth += 1; }
        if op == close { depth -= 1; if depth == 0 { return Ok(at); } }
        at += 2 + s.idx(at + 1)?;
    }
    Err("a scope is not closed".into())
}

fn first_last(area: f64, extent: f64, origin: f64, tile: f64, step: f64) -> (i64, i64) {
    if step <= 0.0 { return (0, 0); }
    (((area - origin - tile) / step).floor() as i64 + 1, ((area + extent - origin - 1.0) / step).floor() as i64)
}

/// One command list: its words and its resource table's ids.
pub struct List<'a> { pub s: Words<'a>, pub ids: &'a [u64] }

/// The scope state a walk starts afresh (a group's content starts unclipped,
/// opaque, normal).
struct State { alpha: i32, mode: i32, sampling: i32, text_mode: i32 }

/// A unit being recorded against the session's resources. `cull`, when
/// given, is the device rectangles that will be rasterised: a draw whose
/// device box misses all of them is not recorded (a damage hint's regions).
pub struct Walk<'a> {
    pub store: &'a HashMap<u64, Res>,
    pub cull: Option<&'a [Rect]>,
}

impl<'a> Walk<'a> {
    fn resource(&self, list: &List, r: i32) -> R<&'a Res> {
        let id = usize::try_from(r).ok().and_then(|i| list.ids.get(i)).ok_or("a reference past the resource table")?;
        self.store.get(id).ok_or_else(|| format!("resource {:016x} was never defined", id))
    }

    /// Whether a draw whose user-space box is `b` under `ctm`, grown by
    /// `pad` user units, can touch a pixel that will be rasterised.
    fn visible(&self, b: Rect, ctm: Affine, pad: f64) -> bool {
        let Some(regions) = self.cull else { return true };
        if !b.is_finite() { return true; }
        let d = ctm.transform_rect_bbox(b.inflate(pad, pad)).inflate(2.0, 2.0);
        regions.iter().any(|r| r.overlaps(d))
    }

    /// Records one draw under the scope's alpha and blend. A non-normal blend
    /// is an isolated layer holding just the draw (the same result as a
    /// non-isolated per-paint blend, and the GPU engine has no non-isolated
    /// path for every mode); `layer_alpha` folds the scope alpha into the
    /// layer for paints that cannot carry it.
    fn draw<C: Canvas>(c: &mut C, st: &State, layer_alpha: bool, f: impl FnOnce(&mut C) -> R<()>) -> R<()> {
        let blend = (st.mode != 0).then(|| BlendMode::from(mix_of(st.mode)));
        let opacity = (layer_alpha && st.alpha < 255).then(|| st.alpha.clamp(0, 255) as f32 / 255.0);
        let layered = blend.is_some() || opacity.is_some();
        if layered { c.push_layer(None, blend, opacity); }
        let r = f(c);
        if layered { c.pop_layer(); }
        r
    }

    /// Commands `from..end` of `list`, under `base`.
    pub fn walk<C: Canvas>(&self, c: &mut C, list: &List, from: usize, end: usize, base: Affine, depth: usize) -> R<()> {
        let mut st = State { alpha: 255, mode: 0, sampling: 0, text_mode: 0 };
        self.walk_in(c, list, from, end, base, depth, &mut st)
    }

    #[allow(clippy::too_many_arguments)]
    fn walk_in<C: Canvas>(&self, c: &mut C, list: &List, from: usize, end: usize, base: Affine, depth: usize, st: &mut State) -> R<()> {
        if depth > 16 { return Err("pictures nest more than 16 deep".into()); }
        let s = list.s;
        let mut matrices = vec![base];
        let (mut alphas, mut blends, mut samplings, mut texts) = (Vec::new(), Vec::new(), Vec::new(), Vec::new());
        let mut clips = 0usize;
        let mut at = from;
        let result = (|| -> R<()> {
            while at < end {
                let op = s.at(at)?;
                let n = s.idx(at + 1)?;
                let mut next = at + 2 + n;
                if next > end { return Err(format!("command {} at word {} runs past its range", op, at)); }
                let arg = |k: usize| s.at(at + 2 + k);
                let lu = |k: usize| -> R<f64> { Ok(s.at(at + 2 + k)? as f64 * 16.0) };
                let ctm = *matrices.last().ok_or("transform stack is empty")?;
                match op {
                    13 => {
                        let l = Affine::new([arg(0)? as f64 / 65536.0, arg(1)? as f64 / 65536.0, arg(2)? as f64 / 65536.0,
                                             arg(3)? as f64 / 65536.0, arg(4)? as f64, arg(5)? as f64]);
                        matrices.push(ctm * l);
                    }
                    14 => { if matrices.len() < 2 { return Err("an untransform without its transform".into()); } matrices.pop(); }
                    18 => { alphas.push(st.alpha); st.alpha = arg(0)?; }
                    19 => { st.alpha = alphas.pop().ok_or("an alpha pop without its push")?; }
                    43 => { blends.push(st.mode); st.mode = arg(0)?; }
                    44 => { st.mode = blends.pop().ok_or("a blend pop without its push")?; }
                    45 => { samplings.push(st.sampling); st.sampling = arg(0)?; }
                    46 => { st.sampling = samplings.pop().ok_or("a sampling pop without its push")?; }
                    25 => { texts.push(st.text_mode); st.text_mode = arg(0)?; }
                    26 => { st.text_mode = texts.pop().unwrap_or(0); }
                    7 => {
                        let a = arg(0)?;
                        let stop = matching(s, next, end, 7, 8)?;
                        c.push_layer(None, Some(BlendMode::from(mix_of((a / 256) % 16))), Some((a % 256) as f32 / 255.0));
                        let mut inner = State { alpha: 255, mode: 0, sampling: st.sampling, text_mode: st.text_mode };
                        let r = self.walk_in(c, list, next, stop, ctm, depth, &mut inner);
                        c.pop_layer();
                        r?;
                        next = stop + 2 + s.idx(stop + 1)?;
                    }
                    4 | 12 => {
                        let path = if op == 4 { ring_path(s, at + 3, next)? } else { fine(vector_path(s, at + 3, next)?, ctm) };
                        c.set_transform(ctm);
                        c.set_fill_rule(rule(arg(0)?));
                        c.push_layer(Some(&path), None, None);
                        clips += 1;
                    }
                    5 => {
                        if clips == 0 { return Err("an unclip without its clip".into()); }
                        c.pop_layer();
                        clips -= 1;
                    }
                    1 | 10 => {
                        let path = if op == 1 { ring_path(s, at + 5, next)? } else { vector_path(s, at + 5, next)? };
                        if self.visible(path.bounding_box(), ctm, 0.0) {
                            let path = fine(path, ctm);
                            let col = colour(arg(2)?, st.alpha);
                            let r = rule(arg(0)?);
                            Self::draw(c, st, false, |c| {
                                c.set_transform(ctm);
                                c.set_paint(PaintType::Solid(col));
                                c.set_fill_rule(r);
                                c.fill_path(&path);
                                Ok(())
                            })?;
                        }
                    }
                    11 => {
                        let (stroke, from) = stroke_of(s, at + 4)?;
                        let path = vector_path(s, from, next)?;
                        if self.visible(path.bounding_box(), ctm, stroke_pad(&stroke)) {
                            let col = colour(arg(1)?, st.alpha);
                            let outline = outline_of(&path, &stroke, ctm);
                            Self::draw(c, st, false, |c| {
                                c.set_transform(ctm);
                                c.set_paint(PaintType::Solid(col));
                                c.set_fill_rule(Fill::NonZero);
                                c.fill_path(&outline);
                                Ok(())
                            })?;
                        }
                    }
                    17 => {
                        let r = arg(0)?;
                        let gref = at + 4 + s.idx(at + 3)?;
                        if gref >= next { return Err("a gradient command without its reference".into()); }
                        let path = vector_path(s, at + 4, gref)?;
                        let Res::Gradient(g) = self.resource(list, s.at(gref)?)? else { return Err("a gradient reference to another kind".into()) };
                        let stroke = if r == 2 { Some(stroke_of(s, gref + 1)?.0) } else { None };
                        let pad = stroke.as_ref().map(stroke_pad).unwrap_or(0.0);
                        if let Some((gr, local)) = gradient(Words(g), st.alpha)? {
                            if self.visible(path.bounding_box(), ctm, pad) && local.determinant() != 0.0 {
                                let (shape, fr) = match &stroke {
                                    Some(sk) => (outline_of(&path, sk, ctm), Fill::NonZero),
                                    None => (fine(path, ctm), rule(r)),
                                };
                                Self::draw(c, st, false, |c| {
                                    c.set_transform(ctm);
                                    c.set_paint_transform(local);
                                    c.set_paint(PaintType::Gradient(gr));
                                    c.set_fill_rule(fr);
                                    c.fill_path(&shape);
                                    c.set_paint_transform(Affine::IDENTITY);
                                    Ok(())
                                })?;
                            }
                        }
                    }
                    64 => {
                        if st.text_mode != 3 {
                            let edges = s.idx(at + 4)?;
                            if 3 + 4 * edges > n { return Err("an outline's edge count runs past its length".into()); }
                            let mut b = BezPath::new();
                            let mut last: Option<(i32, i32)> = None;
                            for k in 0..edges {
                                let e = at + 5 + 4 * k;
                                let (x0, y0, x1, y1) = (s.at(e)?, s.at(e + 1)?, s.at(e + 2)?, s.at(e + 3)?);
                                if last != Some((x0, y0)) {
                                    if last.is_some() { b.close_path(); }
                                    b.move_to((x0 as f64, y0 as f64));
                                }
                                b.line_to((x1 as f64, y1 as f64));
                                last = Some((x1, y1));
                            }
                            if last.is_some() { b.close_path(); }
                            if self.visible(b.bounding_box(), ctm, 0.0) {
                                let col = colour(arg(1)?, st.alpha);
                                let r = rule(arg(0)?);
                                Self::draw(c, st, false, |c| {
                                    c.set_transform(ctm);
                                    c.set_paint(PaintType::Solid(col));
                                    c.set_fill_rule(r);
                                    c.fill_path(&b);
                                    Ok(())
                                })?;
                            }
                        }
                    }
                    2 | 29 => {
                        if st.text_mode != 3 {
                            let Res::Font(font) = self.resource(list, arg(0)?)? else { return Err("a glyph run whose font is another kind".into()) };
                            // the size word is layout units (1/64 px) an em
                            let size = arg(1)? as f64 / 64.0;
                            let count = if op == 29 { let k = arg(2)?; if k <= -2 { (-k) as usize } else { 1 } } else { (n.saturating_sub(4)) / 3 };
                            if 4 + 3 * count > n { return Err("a glyph run's count runs past its length".into()); }
                            // the run in user space (1/1024 px), y down: each outline placed and scaled
                            let k = size * 1024.0 / font.upem;
                            let mut run = BezPath::new();
                            for g in 0..count {
                                let id = arg(4 + 3 * g)?;
                                let (x, y) = (arg(5 + 3 * g)? as f64 * 16.0, arg(6 + 3 * g)? as f64 * 16.0);
                                if id < 0 || size <= 0.0 { continue; }
                                let Some(o) = font.outline(id as u32) else { continue };
                                let place = Affine::new([k, 0.0, 0.0, -k, x, y]);
                                run.extend(o.elements().iter().map(|e| place * *e));
                            }
                            if !run.elements().is_empty() && self.visible(run.control_box(), ctm, 0.0) {
                                let run = fine(run, ctm);
                                let col = colour(arg(3)?, st.alpha);
                                Self::draw(c, st, false, |c| {
                                    c.set_transform(ctm);
                                    c.set_paint(PaintType::Solid(col));
                                    c.set_fill_rule(Fill::NonZero);
                                    c.fill_path(&run);
                                    Ok(())
                                })?;
                            }
                        }
                    }
                    3 => {
                        let res = self.resource(list, arg(0)?)?;
                        let (dx, dy, dw, dh) = (lu(1)?, lu(2)?, lu(3)?, lu(4)?);
                        self.image(c, st, res, ctm, [dx, dy, dw, dh], [dw, dh], [0.0, 0.0], [dx, dy], None, depth)?;
                    }
                    6 | 32 => {
                        let res = self.resource(list, arg(0)?)?;
                        let area = [lu(1)?, lu(2)?, lu(3)?, lu(4)?];
                        let (tile, step, origin) = ([lu(5)?, lu(6)?], [lu(7)?, lu(8)?], [lu(9)?, lu(10)?]);
                        let crop = if op == 32 {
                            Some([arg(11)? as f64, arg(12)? as f64, arg(13)? as f64, arg(14)? as f64, arg(15)? as f64, arg(16)? as f64])
                        } else { None };
                        self.image(c, st, res, ctm, area, tile, step, origin, crop, depth)?;
                    }
                    _ => {}
                }
                at = next;
            }
            if matrices.len() != 1 { return Err("a transform is not closed".into()); }
            Ok(())
        })();
        // whatever happened, leave the canvas's layers balanced
        for _ in 0..clips { c.pop_layer(); }
        result
    }

    /// Resource `res` (a pixel image, a picture or an empty image) into the
    /// lattice of cells (tile-sized at the origin plus multiples of the step)
    /// inside the area, all in user units; command 3 is one cell, the area
    /// itself.
    #[allow(clippy::too_many_arguments)]
    fn image<C: Canvas>(&self, c: &mut C, st: &State, res: &Res, ctm: Affine, area: [f64; 4], tile: [f64; 2], step: [f64; 2],
                        origin: [f64; 2], crop: Option<[f64; 6]>, depth: usize) -> R<()> {
        let [dx, dy, dw, dh] = area;
        let [tw, th] = tile;
        let (iw, ih) = match res {
            Res::Image { pix, .. } => (pix.width() as f64, pix.height() as f64),
            Res::Picture { w, h, .. } => (*w as f64, *h as f64),
            _ => return Ok(()),
        };
        if iw <= 0.0 || ih <= 0.0 || dw <= 0.0 || dh <= 0.0 || tw <= 0.0 || th <= 0.0 { return Ok(()); }
        let bounds = Rect::new(dx, dy, dx + dw, dy + dh);
        if !self.visible(bounds, ctm, 0.0) { return Ok(()); }
        let (fx, lx) = first_last(dx, dw, origin[0], tw, step[0]);
        let (fy, ly) = first_last(dy, dh, origin[1], th, step[1]);
        let cells = (lx - fx + 1).max(0) * (ly - fy + 1).max(0);
        if cells == 0 { return Ok(()); }
        if cells > 1 << 22 { return Err("a lattice of more than 4M cells".into()); }
        match res {
            Res::Picture { words, ids, commands, .. } => {
                let blend = (st.mode != 0).then(|| BlendMode::from(mix_of(st.mode)));
                let opacity = (st.alpha < 255).then(|| st.alpha.clamp(0, 255) as f32 / 255.0);
                // a picture is drawn under its cell's clip: its commands may reach outside it
                c.set_transform(ctm);
                c.set_fill_rule(Fill::NonZero);
                let layered = blend.is_some() || opacity.is_some();
                if layered { c.push_layer(None, blend, opacity); }
                let list = List { s: Words(words), ids };
                let mut r = Ok(());
                'cells: for j in fy..=ly {
                    for i in fx..=lx {
                        let (cx, cy) = (origin[0] + i as f64 * step[0], origin[1] + j as f64 * step[1]);
                        if !self.visible(Rect::new(cx, cy, cx + tw, cy + th), ctm, 0.0) { continue; }
                        let local = Affine::new([tw / (iw * 16.0), 0.0, 0.0, th / (ih * 16.0), cx, cy]);
                        // one clip, the cell cut to the area: two would multiply their edges' coverage
                        let cell = Rect::new(cx, cy, cx + tw, cy + th).intersect(bounds).to_path(0.1);
                        c.set_transform(ctm);
                        c.push_layer(Some(&cell), None, None);
                        r = self.walk(c, &list, *commands, words.len(), ctm * local, depth + 1);
                        c.pop_layer();
                        if r.is_err() { break 'cells; }
                    }
                }
                if layered { c.pop_layer(); }
                r
            }
            Res::Image { id, pix, smooth } => {
                let smooth = st.sampling == 2 || (st.sampling != 1 && *smooth);
                let quality = if smooth { ImageQuality::Medium } else { ImageQuality::Low };
                let alpha = st.alpha.clamp(0, 255) as f32 / 255.0;
                let (sx, sy, sw, sh) = match crop {
                    Some([vw, vh, x, y, w, h]) if vw > 0.0 && vh > 0.0 => (x * iw / vw, y * ih / vh, w * iw / vw, h * ih / vh),
                    _ => (0.0, 0.0, iw, ih),
                };
                if sw <= 0.0 || sh <= 0.0 { return Ok(()); }
                let full = sx == 0.0 && sy == 0.0 && sw == iw && sh == ih;
                // A gapless lattice of whole images is one fill with a repeating image.
                let gapless = full && (step[0] == tw || lx == fx) && (step[1] == th || ly == fy);
                let source = c.image(*id, pix)?;
                Self::draw(c, st, false, |c| {
                    c.set_transform(ctm);
                    c.set_fill_rule(Fill::NonZero);
                    let img = |extend: Extend| PaintType::Image(Image {
                        image: source.clone(),
                        sampler: ImageSampler { x_extend: extend, y_extend: extend, quality, alpha },
                    });
                    if gapless {
                        let (cx, cy) = (origin[0] + fx as f64 * step[0], origin[1] + fy as f64 * step[1]);
                        c.set_paint_transform(Affine::new([tw / iw, 0.0, 0.0, th / ih, cx, cy]));
                        c.set_paint(img(if cells == 1 { Extend::Pad } else { Extend::Repeat }));
                        let ex = if lx == fx { tw } else { (lx - fx + 1) as f64 * tw };
                        let ey = if ly == fy { th } else { (ly - fy + 1) as f64 * th };
                        c.fill_rect(&Rect::new(cx, cy, cx + ex, cy + ey).intersect(bounds));
                    } else {
                        for j in fy..=ly {
                            for i in fx..=lx {
                                let (cx, cy) = (origin[0] + i as f64 * step[0], origin[1] + j as f64 * step[1]);
                                // the cell cut to the area: a rectangle, not a clip (whose edges
                                // would multiply the fill's coverage)
                                let cell = Rect::new(cx, cy, cx + tw, cy + th).intersect(bounds);
                                if cell.width() <= 0.0 || cell.height() <= 0.0 || !self.visible(cell, ctm, 0.0) { continue; }
                                c.set_paint_transform(Affine::new([tw / sw, 0.0, 0.0, th / sh, cx - sx * tw / sw, cy - sy * th / sh]));
                                c.set_paint(img(Extend::Pad));
                                c.fill_rect(&cell);
                            }
                        }
                    }
                    c.set_paint_transform(Affine::IDENTITY);
                    Ok(())
                })
            }
            _ => Ok(()),
        }
    }
}

/// How far a stroke reaches past its path, in user units: half the width,
/// times the miter limit for miter joins, times sqrt 2 for square caps.
fn stroke_pad(s: &Stroke) -> f64 {
    let mut k: f64 = 1.0;
    if s.join == Join::Miter { k = k.max(s.miter_limit); }
    if s.start_cap == Cap::Square || s.end_cap == Cap::Square { k = k.max(std::f64::consts::SQRT_2); }
    s.width * 0.5 * k + 1.0
}

/// A flood primitive unit (one command 65 of kind 1, its sRGB paint word and
/// Q16 opacity, no inputs): its premultiplied colour. nome clips it to the
/// primitive subregion.
pub fn flood(s: Words) -> R<[u8; 4]> {
    if s.idx(12)? != 18 || s.idx(13)? != 11 || s.at(18)? != 65 || s.at(19)? != 9
        || s.at(20)? != 1 || s.at(25)? != 2 || s.at(26)? != 0 {
        return Err("a filter primitive other than an sRGB flood".into());
    }
    let word = s.at(27)? as u32;
    let opacity = s.at(28)?.clamp(0, 65536) as u32;
    let a = ((word >> 24) * opacity + 32768) >> 16;
    let pre = |c: u32| ((c * a + 127) / 255) as u8;
    Ok([pre((word >> 16) & 255), pre((word >> 8) & 255), pre(word & 255), a as u8])
}

/// A parsed unit header: what the engines need to set up the canvas.
pub struct Header { pub base: Affine, pub commands: (usize, usize), pub table: usize }

pub fn header(s: Words, width: u32, height: u32) -> R<Header> {
    if s.0.len() < 18 || s.at(0)? != 0x3354524E || s.at(1)? != 3 || s.at(2)? != 18 {
        return Err("not a raster tape v3 stream".into());
    }
    if s.at(3)? as u32 != width || s.at(4)? as u32 != height { return Err("a stream whose size is not the unit's".into()); }
    if s.at(6)? != 0 { return Err("a linear working space".into()); }
    let (dpi, ox, oy) = (s.at(5)?, s.at(7)?, s.at(8)?);
    let (c0, cn) = (s.idx(12)?, s.idx(13)?);
    if c0 + cn > s.0.len() { return Err("the commands run past the stream".into()); }
    let scale = (dpi as f64 * 65536.0 / 96.0).round() / 65536.0;
    let base = Affine::new([scale / 1024.0, 0.0, 0.0, scale / 1024.0, -(ox as f64), -(oy as f64)]);
    Ok(Header { base, commands: (c0, c0 + cn), table: s.idx(14)? })
}

/// Defines a resource into the store's form.
pub fn resource(r: &nome::RasterResource) -> R<Res> {
    Ok(match r.kind.as_str() {
        "image" => {
            let n = r.width as usize * r.height as usize;
            if r.data.len() != 4 * n { return Err("an image's data is not its size".into()); }
            let (w, h) = (u16::try_from(r.width).map_err(|_| "an image wider than 65535")?,
                          u16::try_from(r.height).map_err(|_| "an image taller than 65535")?);
            if w == 0 || h == 0 { return Ok(Res::Empty); }
            // straight RGBA8, red first, premultiplied once here
            let mut data = Vec::with_capacity(r.data.len());
            let mut opaque = true;
            for p in r.data.chunks_exact(4) {
                let a = p[3] as u32;
                opaque &= a == 255;
                let pre = |c: u8| ((c as u32 * a + 127) / 255) as u8;
                data.extend_from_slice(&[pre(p[0]), pre(p[1]), pre(p[2]), p[3]]);
            }
            let meta = vello_cpu::PixelMetadata::new(peniko::ImageAlphaType::AlphaPremultiplied, !opaque);
            Res::Image { id: r.id, pix: Arc::new(Pixmap::from_parts(data, w, h, meta)), smooth: r.flags & 1 == 1 }
        }
        "picture" => {
            let words = words_of(&r.data)?;
            let (ids, commands) = table(Words(&words), 0)?;
            Res::Picture { words, ids, commands, w: r.width as i32, h: r.height as i32 }
        }
        "gradient" => Res::Gradient(words_of(&r.data)?),
        "empty" => Res::Empty,
        "font" => {
            Res::Font(Font::new(r.data.clone()))
        }
        other => return Err(format!("a resource of kind {:?}", other)),
    })
}
