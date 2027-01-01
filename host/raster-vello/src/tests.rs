//! The engines against hand-made raster tape v3 units: a damage hint's
//! regions are the full redraw's pixels and nothing outside them is written;
//! resources are found by their id; the CPU engine is deterministic; `auto`
//! falls back to the CPU without an adapter.

use nome::{RasterBackend, RasterDamage, RasterFrameFormat, RasterRect, RasterResource, RasterUnit};

const W: u32 = 96;
const H: u32 = 64;

fn format(alpha: &str) -> RasterFrameFormat {
    RasterFrameFormat { sample: "u8".into(), alpha: alpha.into(), primaries: "srgb".into(), transfer: "srgb".into(),
                        reference_white: 203, compositing: "srgb".into() }
}

/// A unit's stream: the header, the resource table (kind, id) and the commands.
fn tape(table: &[(i32, u64)], commands: &[i32]) -> Vec<u8> {
    let mut t = vec![table.len() as i32];
    for (k, id) in table { t.extend([*k, (id >> 32) as u32 as i32, *id as u32 as i32]); }
    let at = 18 + t.len() as i32;
    let mut w = vec![0x3354524E, 3, 18, W as i32, H as i32, 96, 0, 0, 0, 0, 0, 0, at, commands.len() as i32, 18, 0, 0, 0];
    w.extend(t);
    w.extend_from_slice(commands);
    w.iter().flat_map(|x| x.to_le_bytes()).collect()
}

/// px to user units (1/1024 px).
fn u(px: f64) -> i32 { (px * 1024.0) as i32 }

/// Command 10: a filled polygon of px points.
fn fill(colour: u32, pts: &[(f64, f64)]) -> Vec<i32> {
    let mut vp = Vec::new();
    for (i, (x, y)) in pts.iter().enumerate() { vp.extend([if i == 0 { 1 } else { 2 }, 2, u(*x), u(*y)]); }
    vp.extend([4, 0]);
    let mut c = vec![10, 3 + vp.len() as i32, 0, 0, colour as i32];
    c.extend(vp);
    c
}

/// Command 11: a stroked polyline.
fn stroke(colour: u32, width: f64, pts: &[(f64, f64)]) -> Vec<i32> {
    let mut vp = Vec::new();
    for (i, (x, y)) in pts.iter().enumerate() { vp.extend([if i == 0 { 1 } else { 2 }, 2, u(*x), u(*y)]); }
    let mut c = vec![11, 0, 0, colour as i32, u(width), 1, 1, 4 << 16, 0, 0];
    c.extend(vp);
    c[1] = c.len() as i32 - 2;
    c
}

fn scene() -> Vec<i32> {
    let mut c = Vec::new();
    c.extend(fill(0xff3366cc, &[(4.3, 3.7), (90.2, 10.1), (60.5, 58.9), (8.0, 50.0)]));
    c.extend(stroke(0xc0ff8800, 3.5, &[(2.0, 60.0), (48.0, 2.0), (94.0, 60.0)]));
    // a group at half opacity, multiply, under a clip
    c.extend([12, 0]); let at = c.len();
    c.extend([0, 1, 2, u(20.0), u(20.0), 2, 2, u(80.0), u(20.0), 2, 2, u(80.0), u(44.0), 2, 2, u(20.0), u(44.0), 4, 0]);
    c[at - 1] = (c.len() - at) as i32;
    c.extend([7, 1, 128 + 256]);
    c.extend(fill(0xff00cc44, &[(10.0, 10.0), (70.0, 30.0), (30.0, 62.0)]));
    c.extend([8, 0, 5, 0]);
    c
}

fn unit(tape: Vec<u8>, damage: Option<RasterDamage>, alpha: &str) -> RasterUnit {
    RasterUnit { kind: "png-page".into(), index: 0, width: W, height: H, dpi: 96, format: format(alpha),
                 surface: 1, frame: 2, damage, tape }
}

fn draw(b: &dyn RasterBackend, u: &RasterUnit, defs: &[RasterResource], start: u8) -> Vec<u8> {
    let s = b.open().unwrap();
    for d in defs { s.define(d).unwrap(); }
    let mut dst = vec![start; (W * H * 4) as usize];
    s.render(u, &mut dst).unwrap();
    s.close();
    dst
}

fn inside(rs: &[RasterRect], x: i32, y: i32) -> bool { rs.iter().any(|r| x >= r.x0 && x < r.x1 && y >= r.y0 && y < r.y1) }

/// Inside every region the full redraw's bytes, outside them what `dst` held.
fn damage_law(b: &dyn RasterBackend) {
    let full = draw(b, &unit(tape(&[], &scene()), None, "premultiplied"), &[], 0);
    assert!(full.iter().any(|&v| v != 0), "the scene draws something");
    for regions in [vec![RasterRect { x0: 13, y0: 9, x1: 41, y1: 33 }],
                    vec![RasterRect { x0: 0, y0: 0, x1: 7, y1: 64 }, RasterRect { x0: 50, y0: 30, x1: 96, y1: 47 }],
                    vec![RasterRect { x0: 70, y0: 40, x1: 200, y1: 99 }]] {
        let hint = RasterDamage { previous: 1, regions: regions.clone() };
        let got = draw(b, &unit(tape(&[], &scene()), Some(hint), "premultiplied"), &[], 0x5a);
        for y in 0..H as i32 {
            for x in 0..W as i32 {
                let i = ((y * W as i32 + x) * 4) as usize;
                if inside(&regions, x, y) {
                    assert_eq!(&got[i..i + 4], &full[i..i + 4], "{}: inside a region the full redraw's pixel at {},{}", b.name(), x, y);
                } else {
                    assert_eq!(&got[i..i + 4], &[0x5a; 4], "{}: outside every region the previous pixel at {},{}", b.name(), x, y);
                }
            }
        }
    }
    // a hint with no regions: the frame is unchanged, nothing is written
    let hint = RasterDamage { previous: 1, regions: vec![] };
    assert!(draw(b, &unit(tape(&[], &scene()), Some(hint), "premultiplied"), &[], 0x5a).iter().all(|&v| v == 0x5a));
}

#[test]
fn cpu_honours_damage() {
    damage_law(&crate::VelloCpu::new(0));
    damage_law(&crate::VelloCpu::new(3));
}

/// Two images of one size; the unit names the second. A session that keyed
/// its images by anything but the id draws the wrong one.
#[test]
fn resources_by_id() {
    let cpu = crate::VelloCpu::new(0);
    images_by_id(&cpu);
}

/// The unit's image is the resource it names; an undefined name is an error.
fn images_by_id(b: &dyn RasterBackend) {
    let img = |id: u64, rgba: [u8; 4]| RasterResource { id, kind: "image".into(), width: 4, height: 4, flags: 0, data: rgba.repeat(16) };
    let defs = [img(0x1111_0000_0000_0001, [255, 0, 0, 255]), img(0x2222_0000_0000_0002, [0, 0, 255, 255])];
    // command 3: the table's entry 0 (the second image), 0,0 to 64,64 LU-scaled px
    let cmd = [3, 5, 0, 0, 0, 32 * 64, 32 * 64];
    let t = tape(&[(2, 0x2222_0000_0000_0002)], &cmd);
    {
        let got = draw(b, &unit(t.clone(), None, "premultiplied"), &defs, 0);
        let i = ((10 * W + 10) * 4) as usize;
        assert_eq!(&got[i..i + 4], &[0, 0, 255, 255], "{}: the image the unit names", b.name());
        let j = ((40 * W + 40) * 4) as usize;
        assert_eq!(&got[j..j + 4], &[0, 0, 0, 0], "{}: nothing past the image's rectangle", b.name());
    }
    // a name never defined is an error, not someone else's pixels
    let s = b.open().unwrap();
    s.define(&defs[0]).unwrap();
    let mut dst = vec![0; (W * H * 4) as usize];
    assert!(s.render(&unit(t, None, "premultiplied"), &mut dst).is_err());
}

/// vello-cpu's bytes do not change from run to run, single- or multi-threaded.
#[test]
fn cpu_deterministic() {
    let u = unit(tape(&[], &scene()), None, "premultiplied");
    let one = draw(&crate::VelloCpu::new(0), &u, &[], 0);
    for threads in [0, 2, 7] {
        for _ in 0..4 { assert_eq!(draw(&crate::VelloCpu::new(threads), &u, &[], 0), one, "{} threads", threads); }
    }
}

#[test]
fn straight_alpha() {
    let c = fill(0x80ff0000, &[(0.0, 0.0), (96.0, 0.0), (96.0, 64.0), (0.0, 64.0)]);
    let pre = draw(&crate::VelloCpu::new(0), &unit(tape(&[], &c), None, "premultiplied"), &[], 0);
    let st = draw(&crate::VelloCpu::new(0), &unit(tape(&[], &c), None, "straight"), &[], 0);
    assert_eq!(&pre[400..404], &[128, 0, 0, 128]);
    assert_eq!(&st[400..404], &[255, 0, 0, 128]);
}

fn no_adapter() -> Result<Option<crate::Probed>, String> { Ok(None) }
fn broken_probe() -> Result<Option<crate::Probed>, String> { Err("no driver".into()) }

/// Without an adapter (or with a probe that fails) `auto` is vello-cpu, and
/// it decides only when asked about a unit.
#[test]
fn auto_without_gpu() {
    for probe in [no_adapter as fn() -> _, broken_probe] {
        let said = std::sync::Arc::new(std::sync::Mutex::new(Vec::<String>::new()));
        let s2 = said.clone();
        let a = crate::Auto::new(2, probe, Some(Box::new(move |c: &str| s2.lock().unwrap().push(c.to_string()))));
        assert_eq!(a.name(), "auto", "nothing chosen before a unit");
        assert!(said.lock().unwrap().is_empty());
        assert_eq!(a.concurrency(), nome::RasterConcurrency::Concurrent);
        assert_eq!(a.chosen(), "vello-cpu");
        assert_eq!(a.name(), "vello-cpu");
        let u = unit(tape(&[], &scene()), None, "premultiplied");
        assert_eq!(draw(&a, &u, &[], 0), draw(&crate::VelloCpu::new(0), &u, &[], 0));
        let said = said.lock().unwrap();
        assert_eq!(said.len(), 1, "the choice is told once");
        assert!(said[0].starts_with("auto chose vello-cpu"), "{}", said[0]);
    }
}

/// With a hardware adapter on this machine, `auto` takes it, and vello-gpu
/// honours the damage hint the same way. Skipped where there is none.
#[cfg(feature = "gpu")]
#[test]
fn gpu_when_present() {
    let Ok(Some((gpu, hardware))) = crate::VelloGpu::probe(std::time::Duration::from_secs(10)) else {
        eprintln!("gpu_when_present: no GPU adapter here; skipped");
        return;
    };
    damage_law(&gpu);
    images_by_id(&gpu);
    if hardware {
        let a = crate::Auto::new(0, crate::default_probe, None);
        assert_eq!(a.chosen(), "vello-gpu");
        assert_eq!(a.concurrency(), nome::RasterConcurrency::Serial);
    }
}

/// `auto` takes hardware adapters only.
#[cfg(feature = "gpu")]
#[test]
fn auto_takes_hardware_only() {
    use wgpu::DeviceType::*;
    assert!(crate::gpu::hardware(IntegratedGpu) && crate::gpu::hardware(DiscreteGpu) && crate::gpu::hardware(VirtualGpu));
    assert!(!crate::gpu::hardware(Cpu), "a software adapter is slower than vello-cpu");
    assert!(!crate::gpu::hardware(Other));
}

/// VT-174: an image wider than the device's textures makes vello-gpu draw the
/// unit with vello-cpu over the same resources -- vello-cpu's bytes for it,
/// told to the report once a unit -- and a unit whose images fit is still
/// the GPU's. The device's side is narrowed to 8 px so a 16x4 image is
/// beyond it. Skipped where there is no adapter.
#[cfg(feature = "gpu")]
#[test]
fn gpu_oversize_image_falls_back() {
    let Ok(Some((gpu, _))) = crate::VelloGpu::probe(std::time::Duration::from_secs(10)) else {
        eprintln!("gpu_oversize_image_falls_back: no GPU adapter here; skipped");
        return;
    };
    let said = std::sync::Arc::new(std::sync::Mutex::new(Vec::<String>::new()));
    let (s2, s3) = (said.clone(), said.clone());
    let gpu = gpu.reporting(Some(std::sync::Arc::new(move |c: &str| s2.lock().unwrap().push(c.to_string()))));
    gpu.limit_texture(8);
    let img = |id: u64, w: u32, rgba: [u8; 4]| RasterResource { id, kind: "image".into(), width: w, height: 4, flags: 0,
                                                                data: rgba.repeat((w * 4) as usize) };
    let wide = [img(0x3333_0000_0000_0003, 16, [0, 200, 0, 255])];
    let cmd = [3, 5, 0, 0, 0, 32 * 64, 32 * 64];
    let t = tape(&[(2, 0x3333_0000_0000_0003)], &cmd);
    let u = unit(t, None, "premultiplied");
    let got = draw(&gpu, &u, &wide, 0);
    assert_eq!(got, draw(&crate::VelloCpu::new(0), &u, &wide, 0), "the unit is vello-cpu's bytes");
    let said = said.lock().unwrap().clone();
    assert_eq!(said.len(), 1, "the fallback is told once for the unit: {:?}", said);
    assert!(said[0].contains("16x4 image is beyond the device's 8 px textures"), "{}", said[0]);
    // an image that fits is not a fallback
    let small = [img(0x4444_0000_0000_0004, 4, [0, 0, 200, 255])];
    let t = tape(&[(2, 0x4444_0000_0000_0004)], &cmd);
    let _ = draw(&gpu, &unit(t, None, "premultiplied"), &small, 0);
    assert_eq!(s3.lock().unwrap().len(), 1, "an image the device takes is drawn on it, unreported");
}
