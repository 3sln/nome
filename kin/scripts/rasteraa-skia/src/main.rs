// bb rasteraa's tiny-skia context (D1680): fill the gate's outlines,
// anti-aliased, black, nonzero, onto a transparent pixmap.
//
//   rasteraa-skia JOB.txt OUT.png
//
// JOB.txt: `width height scale` on the first line, then one polygon a line,
// `x y x y ...` in CSS px (scaled by `scale` to device px).
use tiny_skia::{FillRule, Paint, PathBuilder, Pixmap, Transform};

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let job = std::fs::read_to_string(&args[1]).expect("job");
    let mut lines = job.lines();
    let head: Vec<f32> = lines.next().expect("head").split_whitespace().map(|v| v.parse().expect("number")).collect();
    let mut pixmap = Pixmap::new(head[0] as u32, head[1] as u32).expect("pixmap");
    let mut builder = PathBuilder::new();
    for line in lines {
        let v: Vec<f32> = line.split_whitespace().map(|v| v.parse().expect("number")).collect();
        if v.len() < 6 {
            continue;
        }
        builder.move_to(v[0], v[1]);
        let mut i = 2;
        while i + 1 < v.len() {
            builder.line_to(v[i], v[i + 1]);
            i += 2;
        }
        builder.close();
    }
    let path = builder.finish().expect("path");
    let mut paint = Paint::default();
    paint.set_color_rgba8(0, 0, 0, 255);
    paint.anti_alias = true;
    pixmap.fill_path(&path, &paint, FillRule::Winding, Transform::from_scale(head[2], head[2]), None);
    pixmap.save_png(&args[2]).expect("png");
}
