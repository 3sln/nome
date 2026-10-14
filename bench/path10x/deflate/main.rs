#![allow(unused_mut, dead_code, unused_parens, unused_variables)]
mod port; mod nome; mod hand;
use std::time::Instant;
extern "C" { fn clock_gettime(clk: i32, tp: *mut [i64;2]) -> i32; }
fn cpu() -> f64 { let mut t=[0i64;2]; unsafe{ clock_gettime(16, &mut t);} t[0] as f64 + t[1] as f64*1e-9 }
fn load(p:&str)->Vec<Vec<u8>> { let f=std::fs::read(p).unwrap(); let mut i=0; let mut v=Vec::new(); while i<f.len() { let n=u32::from_le_bytes(f[i..i+4].try_into().unwrap()) as usize; v.push(f[i+4..i+4+n].to_vec()); i+=4+n; } v }
fn main() {
  let a:Vec<String>=std::env::args().collect(); let ds=load(&a[1]); let reps:usize=a.get(2).map(|s|s.parse().unwrap()).unwrap_or(3);
  let raw:usize=ds.iter().map(|d|d.len()).sum();
  // generated, as pdfdl calls it: the stream as i32 cells, all scratch cells reused
  let (mut src,mut out,mut tmp,mut st,mut h,mut p,mut b,mut t)=(port::Cells::new(),port::Cells::new(),port::Cells::new(),port::Cells::new(),port::Cells::new(),port::Cells::new(),port::Cells::new(),port::Cells::new());
  let mut hd=hand::Hand::new();
  // identity check
  for d in ds.iter().take(40) { src.v=d.iter().map(|&x|x as i32).collect(); nome::deflate::dz_zlib(&mut src,&mut out,&mut tmp,&mut st,&mut h,&mut p,&mut b,&mut t);
    let g:Vec<u8>=out.v.iter().map(|&x|x as u8).collect(); let hz=hd.zlib(d); assert_eq!(g,hz,"hand differs from generated"); }
  eprintln!("identical output on 40 streams");
  for r in 0..reps {
    let c0=cpu(); let mut gb=0; for d in &ds { src.v.clear(); src.v.extend(d.iter().map(|&x|x as i32)); nome::deflate::dz_zlib(&mut src,&mut out,&mut tmp,&mut st,&mut h,&mut p,&mut b,&mut t); gb+=out.v.len(); }
    let c1=cpu(); let mut hb=0; for d in ds.iter() { hb+=hd.zlib(d).len(); }
    let c2=cpu(); let mut m1=0; for d in &ds { m1+=miniz_oxide::deflate::compress_to_vec_zlib(d,1).len(); }
    let c3=cpu(); let mut m6=0; for d in &ds { m6+=miniz_oxide::deflate::compress_to_vec_zlib(d,6).len(); }
    let c4=cpu(); let mut fd=0; for d in &ds { fd+=fdeflate::compress_to_vec(d).len(); }
    let c5=cpu(); let mut cp=0; for d in &ds { let v=d.clone(); cp+=v.len(); }
    let c6=cpu();
    let mb=raw as f64/1e6;
    println!("rep {} raw {:.1}MB | kin-gen {:.3}s {:.0}MB/s out {} | hand-same-alg {:.3}s {:.0}MB/s out {} | miniz-1 {:.3}s {:.0}MB/s out {} | miniz-6 {:.3}s {:.0}MB/s out {} | fdeflate {:.3}s {:.0}MB/s out {} | copy {:.4}s",
      r, mb, c1-c0, mb/(c1-c0), gb, c2-c1, mb/(c2-c1), hb, c3-c2, mb/(c3-c2), m1, c4-c3, mb/(c4-c3), m6, c5-c4, mb/(c5-c4), fd, c6-c5);
  }
}
