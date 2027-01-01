// bb rasteraa's vello-cpu context (D1680, VT-107): fill the gate's outlines,
// anti-aliased, black, nonzero, onto a transparent pixmap.
//
//   rasteraa-vello JOB.txt OUT.png
//
// JOB.txt: `width height scale` on the first line, then one polygon a line,
// `x y x y ...` in CSS px (scaled by `scale` to device px).
use vello_cpu::color::palette::css::BLACK;
use vello_cpu::kurbo::{Affine, BezPath};
use vello_cpu::peniko::Fill;
use vello_cpu::{Pixmap, RenderContext, Resources};

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let job = std::fs::read_to_string(&args[1]).expect("job");
    let mut lines = job.lines();
    let head: Vec<f64> = lines.next().expect("head").split_whitespace().map(|v| v.parse().expect("number")).collect();
    let (w, h) = (head[0] as u16, head[1] as u16);
    let mut path = BezPath::new();
    for line in lines {
        let v: Vec<f64> = line.split_whitespace().map(|v| v.parse().expect("number")).collect();
        if v.len() < 6 {
            continue;
        }
        path.move_to((v[0], v[1]));
        let mut i = 2;
        while i + 1 < v.len() {
            path.line_to((v[i], v[i + 1]));
            i += 2;
        }
        path.close_path();
    }
    let mut ctx = RenderContext::new(w, h);
    ctx.set_transform(Affine::scale(head[2]));
    ctx.set_fill_rule(Fill::NonZero);
    ctx.set_paint(BLACK);
    ctx.fill_path(&path);
    ctx.flush();
    let mut pixmap = Pixmap::new(w, h);
    ctx.render(&mut pixmap, &mut Resources::new());
    std::fs::write(&args[2], pixmap.into_png().expect("png")).expect("write");
}
