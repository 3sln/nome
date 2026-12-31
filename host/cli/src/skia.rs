//! D1729 (B27 RQ8), VT-100..VT-108: THE REFERENCE RASTER PLUGIN -- raster
//! tape v3 drawn by tiny-skia, behind the CLI's optional `tiny-skia` feature
//! (`nome --raster-backend tiny-skia`). Not a default dependency: the
//! built-in rasteriser stays the default and every gate's reference.
//!
//! It is written ONLY against docs/raster-backend.md -- the session and its
//! resources, the stream, its commands and its capability words -- so it is
//! what a third-party backend looks like, and `bb raster-plugin --backend
//! tiny-skia` measures it. It declares what tiny-skia draws natively: fills
//! (both rules), strokes, clips, transforms, isolated groups with opacity and
//! the sixteen blend modes, alpha and blend scopes, axial and radial
//! gradients, images, tile lattices, pictures (nested command lists) and
//! glyph outlines (command 64), and the sRGB flood primitive. Patterns, masks,
//! mesh gradients, font bytes and every other filter primitive it leaves to
//! the built-in by not declaring them, and it declares the display frame
//! format only. A malformed stream or resource is an `Err`, never a panic.
//!
//! Its session keeps the images (premultiplied once, when defined), pictures,
//! gradients and empty images it is given, by id. It IGNORES THE DAMAGE HINT
//! and redraws every unit whole, which the spec allows ("a backend may ignore
//! the hint and redraw everything"): the pixels `dst` arrives with are
//! overwritten.

use std::collections::HashMap;
use std::sync::RwLock;
use tiny_skia as ts;

/// The plugin.
pub struct Skia;

const CAPS: &[&str] = &["fill", "fill-evenodd", "stroke", "clip", "transform", "group", "opacity", "blend",
                         "gradient-linear", "gradient-radial", "image", "image-tile", "picture", "glyph-outline", "filter-flood"];

type R<T> = Result<T, String>;

/// A command list's words, bounds-checked.
#[derive(Clone, Copy)]
struct Words<'a>(&'a [i32]);

impl Words<'_> {
    fn at(&self, i: usize) -> R<i32> { self.0.get(i).copied().ok_or_else(|| format!("word {} is past the list", i)) }
    fn idx(&self, i: usize) -> R<usize> {
        let v = self.at(i)?;
        if v < 0 { return Err(format!("word {} is negative where a count or offset is", i)); }
        Ok(v as usize)
    }
}

fn words_of(b: &[u8]) -> R<Vec<i32>> {
    if b.len() % 4 != 0 { return Err("data that is not whole words".into()); }
    Ok(b.chunks_exact(4).map(|w| i32::from_le_bytes([w[0], w[1], w[2], w[3]])).collect())
}

/// A resource the session holds.
enum Res {
    /// A pixel image, premultiplied; flags bit 0 the smooth hint.
    Image { pix: ts::Pixmap, flags: u32 },
    /// A nested command list: `words` its table then its commands (from
    /// `commands`); `w` x `h` its size in layout units.
    Picture { words: Vec<i32>, commands: usize, w: i32, h: i32 },
    /// Command 17's record.
    Gradient(Vec<i32>),
    /// An image of nothing.
    Empty,
    /// A font: never drawn, as `glyph-font` is not declared.
    Font,
}

/// The resource table at `at` of a list: the ids, in index order.
fn table(s: Words, at: usize) -> R<(Vec<u64>, usize)> {
    let n = s.idx(at)?;
    let mut ids = Vec::with_capacity(n);
    for i in 0..n {
        let e = at + 1 + 3 * i;
        ids.push(((s.at(e + 1)? as u32 as u64) << 32) | s.at(e + 2)? as u32 as u64);
    }
    Ok((ids, at + 1 + 3 * n))
}

fn blend_of(k: i32) -> ts::BlendMode {
    use ts::BlendMode::*;
    match k {
        1 => Multiply, 2 => Screen, 3 => Overlay, 4 => Darken, 5 => Lighten, 6 => ColorDodge, 7 => ColorBurn,
        8 => HardLight, 9 => SoftLight, 10 => Difference, 11 => Exclusion, 12 => Hue, 13 => Saturation,
        14 => Color, 15 => Luminosity, _ => SourceOver,
    }
}

fn colour(word: i32, alpha: i32) -> ts::Color {
    let u = word as u32;
    let a = ((u >> 24) & 255) * alpha.clamp(0, 255) as u32 / 255;
    ts::Color::from_rgba8(((u >> 16) & 255) as u8, ((u >> 8) & 255) as u8, (u & 255) as u8, a as u8)
}

fn rule(r: i32) -> ts::FillRule { if r == 1 { ts::FillRule::EvenOdd } else { ts::FillRule::Winding } }

/// A vectorpath (`[op, count, args]`: 1 move, 2 line, 3 cubic, 4 close) in
/// 1/1024 px from word `from` to `end`.
fn vector_path(s: Words, from: usize, end: usize) -> R<Option<ts::Path>> {
    let mut b = ts::PathBuilder::new();
    let mut p = from;
    while p < end {
        let op = s.at(p)?;
        let n = s.idx(p + 1)?;
        if p + 2 + n > end { return Err("a path verb runs past its command".into()); }
        let f = |k: usize| -> R<f32> { Ok(s.at(p + 2 + k)? as f32) };
        match op {
            1 if n >= 2 => b.move_to(f(0)?, f(1)?),
            2 if n >= 2 => b.line_to(f(0)?, f(1)?),
            3 if n >= 6 => b.cubic_to(f(0)?, f(1)?, f(2)?, f(3)?, f(4)?, f(5)?),
            4 => b.close(),
            _ => {}
        }
        p += 2 + n;
    }
    Ok(b.finish())
}

/// Rings of points in layout units (1/64 px), each ring closed: the polygon
/// form of commands 1 and 4, in 1/1024 px.
fn ring_path(s: Words, from: usize, end: usize) -> R<Option<ts::Path>> {
    let mut b = ts::PathBuilder::new();
    let rings = s.idx(from)?;
    let mut p = from + 1;
    for _ in 0..rings {
        let n = s.idx(p)?;
        if p + 1 + 2 * n > end { return Err("a ring runs past its command".into()); }
        for k in 0..n {
            let (x, y) = (s.at(p + 1 + 2 * k)? as f32 * 16.0, s.at(p + 2 + 2 * k)? as f32 * 16.0);
            if k == 0 { b.move_to(x, y) } else { b.line_to(x, y) }
        }
        if n > 0 { b.close(); }
        p += 1 + 2 * n;
    }
    Ok(b.finish())
}

/// Command 11's stroke operands from `at` (width, cap, join, Q16 miter, dash
/// offset, dash count, dashes, all lengths 1/1024 px), and where they end.
fn stroke_of(s: Words, at: usize) -> R<(ts::Stroke, usize)> {
    let width = s.at(at)? as f32;
    let cap = match s.at(at + 1)? { 1 => ts::LineCap::Round, 2 => ts::LineCap::Square, _ => ts::LineCap::Butt };
    let join = match s.at(at + 2)? { 1 => ts::LineJoin::Round, 2 => ts::LineJoin::Bevel, _ => ts::LineJoin::Miter };
    let miter = s.at(at + 3)? as f32 / 65536.0;
    let offset = s.at(at + 4)? as f32;
    let n = s.idx(at + 5)?;
    let mut dashes = Vec::with_capacity(n);
    for k in 0..n { dashes.push(s.at(at + 6 + k)? as f32); }
    let dash = if n >= 2 && n % 2 == 0 { ts::StrokeDash::new(dashes, offset) } else { None };
    Ok((ts::Stroke { width, miter_limit: miter.max(1.0), line_cap: cap, line_join: join, dash }, at + 6 + n))
}

/// A gradient record (kind, spread, six coordinates, a matrix, stops) as a
/// shader in user space; None for one tiny-skia cannot draw.
fn gradient(g: Words, alpha: i32) -> R<Option<ts::Shader<'static>>> {
    let kind = g.at(0)?;
    let mode = match g.at(1)? { 1 => ts::SpreadMode::Repeat, 2 => ts::SpreadMode::Reflect, _ => ts::SpreadMode::Pad };
    let c = |k: usize| -> R<f32> { Ok(g.at(2 + k)? as f32) };
    let m = |k: usize| -> R<f32> { Ok(g.at(8 + k)? as f32) };
    let local = ts::Transform::from_row(m(0)? / 65536.0, m(1)? / 65536.0, m(2)? / 65536.0, m(3)? / 65536.0, m(4)?, m(5)?);
    let count = g.idx(14)?;
    let mut stops = Vec::with_capacity(count);
    for k in 0..count {
        let at = 15 + 3 * k;
        let word = g.at(at + 1)? as u32;
        let a = (g.at(at + 2)?.clamp(0, 65536) as f32 / 65536.0) * alpha.clamp(0, 255) as f32 / 255.0;
        let col = ts::Color::from_rgba(((word >> 16) & 255) as f32 / 255.0, ((word >> 8) & 255) as f32 / 255.0,
                                       (word & 255) as f32 / 255.0, a).unwrap_or(ts::Color::TRANSPARENT);
        stops.push(ts::GradientStop::new(g.at(at)? as f32 / 65536.0, col));
    }
    if stops.is_empty() { return Ok(None); }
    if stops.len() == 1 { stops.push(stops[0]); }
    Ok(match kind {
        2 => ts::LinearGradient::new(ts::Point::from_xy(c(0)?, c(1)?), ts::Point::from_xy(c(2)?, c(3)?), stops, mode, local),
        3 => ts::RadialGradient::new(ts::Point::from_xy(c(0)?, c(1)?), ts::Point::from_xy(c(3)?, c(4)?), c(5)?, stops, mode, local),
        _ => None,
    })
}

/// Where a walk draws: a surface and its clip stack, and the scopes a walk
/// starts afresh (a group's content starts unclipped, opaque, normal).
struct Frame {
    pix: ts::Pixmap,
    clips: Vec<Option<ts::Mask>>,
    alpha: i32,
    mode: i32,
    sampling: i32,
}

impl Frame {
    fn new(w: u32, h: u32) -> R<Frame> {
        Ok(Frame { pix: ts::Pixmap::new(w, h).ok_or("no surface of that size")?, clips: vec![None], alpha: 255, mode: 0, sampling: 0 })
    }
}

/// One command list: its words and its resource table's ids.
struct List<'a> { s: Words<'a>, ids: Vec<u64> }

/// A unit being drawn against the session's resources.
struct Unit<'a> { w: u32, h: u32, store: &'a HashMap<u64, Res> }

/// The end of the scope opened at `next` by `open`, closed by `close`.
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

fn first_last(area: f32, extent: f32, origin: f32, tile: f32, step: f32) -> (i64, i64) {
    if step <= 0.0 { return (0, 0); }
    (((area - origin - tile) / step).floor() as i64 + 1, ((area + extent - origin - 1.0) / step).floor() as i64)
}

impl<'a> Unit<'a> {
    /// The resource a list's reference operand names.
    fn resource(&self, list: &List, r: i32) -> R<&'a Res> {
        let id = usize::try_from(r).ok().and_then(|i| list.ids.get(i)).ok_or("a reference past the resource table")?;
        self.store.get(id).ok_or_else(|| format!("resource {:016x} was never defined", id))
    }

    /// Draws a group's surface onto `f` at `opacity` with `blend`, under f's clip.
    fn join(f: &mut Frame, layer: &Frame, opacity: f32, blend: ts::BlendMode) {
        let paint = ts::PixmapPaint { opacity, blend_mode: blend, quality: ts::FilterQuality::Nearest };
        let mask = f.clips.last().and_then(|m| m.as_ref());
        f.pix.draw_pixmap(0, 0, layer.pix.as_ref(), &paint, ts::Transform::identity(), mask);
    }

    fn clip_push(&self, f: &mut Frame, path: Option<ts::Path>, r: i32, ctm: ts::Transform) -> R<()> {
        let mut m = match f.clips.last().and_then(|m| m.as_ref()) {
            Some(m) => m.clone(),
            None => { let mut m = ts::Mask::new(self.w, self.h).ok_or("no mask of that size")?; m.data_mut().fill(255); m }
        };
        match path { Some(p) => m.intersect_path(&p, rule(r), true, ctm), None => m.data_mut().fill(0) }
        f.clips.push(Some(m));
        Ok(())
    }

    /// Resource `res` (a pixel image, a picture or an empty image) into the
    /// lattice of cells (tw x th at the origin plus multiples of the step)
    /// inside the area, all in user units; command 3 is one cell, the area
    /// itself.
    #[allow(clippy::too_many_arguments)]
    fn picture(&self, f: &mut Frame, res: &Res, ctm: ts::Transform, area: [f32; 4], tile: [f32; 2], step: [f32; 2],
               origin: [f32; 2], crop: Option<[f32; 6]>, depth: usize) -> R<()> {
        let [dx, dy, dw, dh] = area;
        let [tw, th] = tile;
        let (iw, ih) = match res {
            Res::Image { pix, .. } => (pix.width() as f32, pix.height() as f32),
            Res::Picture { w, h, .. } => (*w as f32, *h as f32),
            _ => return Ok(()),
        };
        if iw <= 0.0 || ih <= 0.0 || dw <= 0.0 || dh <= 0.0 || tw <= 0.0 || th <= 0.0 { return Ok(()); }
        let (fx, lx) = first_last(dx, dw, origin[0], tw, step[0]);
        let (fy, ly) = first_last(dy, dh, origin[1], th, step[1]);
        if (lx - fx + 1) * (ly - fy + 1) > 4096 { return Err("a lattice of more than 4096 cells".into()); }
        let mut layer = Frame::new(self.w, self.h)?;
        let border = ts::Rect::from_xywh(dx, dy, dw, dh).map(ts::PathBuilder::from_rect);
        self.clip_push(&mut layer, border, 0, ctm)?;
        let inner = match res {
            Res::Picture { words, commands, .. } => {
                let s = Words(words);
                Some((List { s, ids: table(s, 0)?.0 }, *commands))
            }
            _ => None,
        };
        for j in fy..=ly {
            for i in fx..=lx {
                let (cx, cy) = (origin[0] + i as f32 * step[0], origin[1] + j as f32 * step[1]);
                match res {
                    Res::Picture { .. } => {
                        // its commands in its own LU-sized space, scaled to the cell
                        let (list, from) = inner.as_ref().ok_or("a picture without its list")?;
                        let local = ts::Transform::from_row(tw / (iw * 16.0), 0.0, 0.0, th / (ih * 16.0), cx, cy);
                        self.walk(list, &mut layer, *from, list.s.0.len(), ctm.pre_concat(local), depth + 1)?;
                    }
                    Res::Image { pix, flags } => {
                        let smooth = f.sampling == 2 || (f.sampling != 1 && flags & 1 == 1);
                        let q = if smooth { ts::FilterQuality::Bilinear } else { ts::FilterQuality::Nearest };
                        let (sx, sy, sw, sh) = match crop {
                            Some([vw, vh, x, y, w, h]) if vw > 0.0 && vh > 0.0 => (x * iw / vw, y * ih / vh, w * iw / vw, h * ih / vh),
                            _ => (0.0, 0.0, iw, ih),
                        };
                        if sw <= 0.0 || sh <= 0.0 { continue; }
                        let to_user = ts::Transform::from_row(tw / sw, 0.0, 0.0, th / sh, cx - sx * tw / sw, cy - sy * th / sh);
                        let shader = ts::Pattern::new(pix.as_ref(), ts::SpreadMode::Pad, q, 1.0, to_user);
                        let paint = ts::Paint { shader, anti_alias: true, ..Default::default() };
                        let mask = layer.clips.last().and_then(|m| m.as_ref());
                        if let Some(rect) = ts::Rect::from_xywh(cx, cy, tw, th) { layer.pix.fill_rect(rect, &paint, ctm, mask); }
                    }
                    _ => {}
                }
            }
        }
        Self::join(f, &layer, f.alpha as f32 / 255.0, blend_of(f.mode));
        Ok(())
    }

    fn walk(&self, list: &List, f: &mut Frame, from: usize, end: usize, base: ts::Transform, depth: usize) -> R<()> {
        if depth > 16 { return Err("pictures nest more than 16 deep".into()); }
        let s = list.s;
        let mut matrices = vec![base];
        let (mut alphas, mut blends, mut samplings) = (Vec::new(), Vec::new(), Vec::new());
        let floor = f.clips.len();
        let mut at = from;
        while at < end {
            let op = s.at(at)?;
            let n = s.idx(at + 1)?;
            let mut next = at + 2 + n;
            if next > end { return Err(format!("command {} at word {} runs past its range", op, at)); }
            let arg = |k: usize| s.at(at + 2 + k);
            let lu = |k: usize| -> R<f32> { Ok(s.at(at + 2 + k)? as f32 * 16.0) };
            let ctm = *matrices.last().ok_or("transform stack is empty")?;
            let mut paint = ts::Paint { blend_mode: blend_of(f.mode), anti_alias: true, ..Default::default() };
            match op {
                13 => {
                    let l = ts::Transform::from_row(arg(0)? as f32 / 65536.0, arg(1)? as f32 / 65536.0, arg(2)? as f32 / 65536.0,
                                                    arg(3)? as f32 / 65536.0, arg(4)? as f32, arg(5)? as f32);
                    matrices.push(ctm.pre_concat(l));
                }
                14 => { if matrices.len() < 2 { return Err("an untransform without its transform".into()); } matrices.pop(); }
                18 => { alphas.push(f.alpha); f.alpha = arg(0)?; }
                19 => { f.alpha = alphas.pop().ok_or("an alpha pop without its push")?; }
                43 => { blends.push(f.mode); f.mode = arg(0)?; }
                44 => { f.mode = blends.pop().ok_or("a blend pop without its push")?; }
                45 => { samplings.push(f.sampling); f.sampling = arg(0)?; }
                46 => { f.sampling = samplings.pop().ok_or("a sampling pop without its push")?; }
                7 => {
                    let a = arg(0)?;
                    let stop = matching(s, next, end, 7, 8)?;
                    let mut layer = Frame::new(self.w, self.h)?;
                    self.walk(list, &mut layer, next, stop, ctm, depth)?;
                    Self::join(f, &layer, (a % 256) as f32 / 255.0, blend_of((a / 256) % 16));
                    next = stop + 2 + s.idx(stop + 1)?;
                }
                4 | 12 => {
                    let path = if op == 4 { ring_path(s, at + 3, next)? } else { vector_path(s, at + 3, next)? };
                    self.clip_push(f, path, arg(0)?, ctm)?;
                }
                5 => { if f.clips.len() <= floor { return Err("an unclip without its clip".into()); } f.clips.pop(); }
                1 | 10 => {
                    // rule, space, colour, then rings or a path
                    let path = if op == 1 { ring_path(s, at + 5, next)? } else { vector_path(s, at + 5, next)? };
                    paint.set_color(colour(arg(2)?, f.alpha));
                    let mask = f.clips.last().and_then(|m| m.as_ref());
                    if let Some(p) = path { f.pix.fill_path(&p, &paint, rule(arg(0)?), ctm, mask); }
                }
                11 => {
                    // space, colour, the stroke, then the path
                    let (stroke, from) = stroke_of(s, at + 4)?;
                    let path = vector_path(s, from, next)?;
                    paint.set_color(colour(arg(1)?, f.alpha));
                    let mask = f.clips.last().and_then(|m| m.as_ref());
                    if let Some(p) = path { f.pix.stroke_path(&p, &paint, &stroke, ctm, mask); }
                }
                17 => {
                    // rule, path length, the path, the gradient reference, (a stroke) the stroke
                    let r = arg(0)?;
                    let gref = at + 4 + s.idx(at + 3)?;
                    if gref >= next { return Err("a gradient command without its reference".into()); }
                    let path = vector_path(s, at + 4, gref)?;
                    let Res::Gradient(g) = self.resource(list, s.at(gref)?)? else { return Err("a gradient reference to another kind".into()) };
                    if let (Some(shader), Some(p)) = (gradient(Words(g), f.alpha)?, path) {
                        paint.shader = shader;
                        let mask = f.clips.last().and_then(|m| m.as_ref());
                        if r == 2 {
                            let (stroke, _) = stroke_of(s, gref + 1)?;
                            f.pix.stroke_path(&p, &paint, &stroke, ctm, mask);
                        } else {
                            f.pix.fill_path(&p, &paint, rule(r), ctm, mask);
                        }
                    }
                }
                64 => {
                    // rule, colour, edge count, the edges, an optional space word
                    let edges = s.idx(at + 4)?;
                    if 3 + 4 * edges > n { return Err("an outline's edge count runs past its length".into()); }
                    let mut b = ts::PathBuilder::new();
                    let mut last: Option<(i32, i32)> = None;
                    for k in 0..edges {
                        let e = at + 5 + 4 * k;
                        let (x0, y0, x1, y1) = (s.at(e)?, s.at(e + 1)?, s.at(e + 2)?, s.at(e + 3)?);
                        if last != Some((x0, y0)) { b.move_to(x0 as f32, y0 as f32); }
                        b.line_to(x1 as f32, y1 as f32);
                        last = Some((x1, y1));
                    }
                    paint.set_color(colour(arg(1)?, f.alpha));
                    let mask = f.clips.last().and_then(|m| m.as_ref());
                    if let Some(p) = b.finish() { f.pix.fill_path(&p, &paint, rule(arg(0)?), ctm, mask); }
                }
                3 => {
                    let res = self.resource(list, arg(0)?)?;
                    let (dx, dy, dw, dh) = (lu(1)?, lu(2)?, lu(3)?, lu(4)?);
                    self.picture(f, res, ctm, [dx, dy, dw, dh], [dw, dh], [0.0, 0.0], [dx, dy], None, depth)?;
                }
                6 | 32 => {
                    let res = self.resource(list, arg(0)?)?;
                    let area = [lu(1)?, lu(2)?, lu(3)?, lu(4)?];
                    let (tile, step, origin) = ([lu(5)?, lu(6)?], [lu(7)?, lu(8)?], [lu(9)?, lu(10)?]);
                    let crop = if op == 32 {
                        Some([arg(11)? as f32, arg(12)? as f32, arg(13)? as f32, arg(14)? as f32, arg(15)? as f32, arg(16)? as f32])
                    } else { None };
                    self.picture(f, res, ctm, area, tile, step, origin, crop, depth)?;
                }
                _ => {}
            }
            at = next;
        }
        if matrices.len() != 1 { return Err("a transform is not closed".into()); }
        f.clips.truncate(floor);
        Ok(())
    }
}

/// A flood primitive unit (one command 65 of kind 1, its sRGB paint word and
/// Q16 opacity, no inputs) over the whole surface; nome clips it to the
/// primitive subregion.
fn flood(s: Words, width: u32, height: u32) -> R<ts::Pixmap> {
    if s.idx(12)? != 18 || s.idx(13)? != 11 || s.at(18)? != 65 || s.at(19)? != 9
        || s.at(20)? != 1 || s.at(25)? != 2 || s.at(26)? != 0 {
        return Err("a filter primitive other than an sRGB flood".into());
    }
    let word = s.at(27)? as u32;
    let opacity = s.at(28)?.clamp(0, 65536) as u32;
    let a = (((word >> 24) * opacity + 32768) >> 16) as u8;
    let mut pix = ts::Pixmap::new(width, height).ok_or("no surface of that size")?;
    pix.fill(ts::Color::from_rgba8((word >> 16) as u8, (word >> 8) as u8, word as u8, a));
    Ok(pix)
}

impl nome::RasterBackend for Skia {
    fn name(&self) -> &str { "tiny-skia" }
    fn capabilities(&self) -> Vec<String> { CAPS.iter().map(|w| w.to_string()).collect() }
    fn open(&self) -> R<Box<dyn nome::RasterSession>> { Ok(Box::new(Session(RwLock::new(HashMap::new())))) }
}

/// A session: the resources it was given, by id.
struct Session(RwLock<HashMap<u64, Res>>);

impl nome::RasterSession for Session {
    fn define(&self, r: &nome::RasterResource) -> R<()> {
        let res = match r.kind.as_str() {
            "image" => {
                // straight RGBA8, red first, premultiplied once here
                let n = r.width as usize * r.height as usize;
                if r.data.len() != 4 * n { return Err("an image's data is not its size".into()); }
                let mut pix = ts::Pixmap::new(r.width, r.height).ok_or("no image surface of that size")?;
                for (d, p) in pix.data_mut().chunks_exact_mut(4).zip(r.data.chunks_exact(4)) {
                    let a = p[3] as u32;
                    let pre = |c: u8| ((c as u32 * a + 127) / 255) as u8;
                    d.copy_from_slice(&[pre(p[0]), pre(p[1]), pre(p[2]), p[3]]);
                }
                Res::Image { pix, flags: r.flags }
            }
            "picture" => {
                let words = words_of(&r.data)?;
                let (_, commands) = table(Words(&words), 0)?;
                if commands > words.len() { return Err("a picture's table runs past its words".into()); }
                Res::Picture { words, commands, w: r.width as i32, h: r.height as i32 }
            }
            "gradient" => Res::Gradient(words_of(&r.data)?),
            "empty" => Res::Empty,
            "font" => Res::Font,
            other => return Err(format!("a resource of kind {:?}", other)),
        };
        self.0.write().unwrap_or_else(|p| p.into_inner()).insert(r.id, res);
        Ok(())
    }

    fn render(&self, u: &nome::RasterUnit, dst: &mut [u8]) -> R<()> {
        let f = &u.format;
        if f.sample != "u8" || f.alpha != "premultiplied" || f.primaries != "srgb" || f.transfer != "srgb" || f.compositing != "srgb" {
            return Err("a frame format other than the display format".into());
        }
        if dst.len() != u.width as usize * u.height as usize * 4 { return Err("a destination that is not the unit's size".into()); }
        let words = words_of(&u.tape)?;
        let s = Words(&words);
        if words.len() < 18 || s.at(0)? != 0x3354524E || s.at(1)? != 3 || s.at(2)? != 18 {
            return Err("not a raster tape v3 stream".into());
        }
        if s.at(3)? as u32 != u.width || s.at(4)? as u32 != u.height { return Err("a stream whose size is not the unit's".into()); }
        if s.at(6)? != 0 { return Err("a linear working space".into()); }
        let pix = if s.at(18).ok() == Some(65) {
            flood(s, u.width, u.height)?
        } else {
            let (dpi, ox, oy) = (s.at(5)?, s.at(7)?, s.at(8)?);
            let (c0, cn) = (s.idx(12)?, s.idx(13)?);
            if c0 + cn > words.len() { return Err("the commands run past the stream".into()); }
            let list = List { s, ids: table(s, s.idx(14)?)?.0 };
            let scale = (dpi as f32 * 65536.0 / 96.0).round() / 65536.0;
            let ctm = ts::Transform::from_row(scale / 1024.0, 0.0, 0.0, scale / 1024.0, -(ox as f32), -(oy as f32));
            let store = self.0.read().unwrap_or_else(|p| p.into_inner());
            let unit = Unit { w: u.width, h: u.height, store: &store };
            let mut frame = Frame::new(u.width, u.height)?;
            unit.walk(&list, &mut frame, c0, c0 + cn, ctm, 0)?;
            frame.pix
        };
        // the whole unit, premultiplied RGBA8, over whatever dst held (the hint is ignored)
        dst.copy_from_slice(pix.data());
        Ok(())
    }
}
