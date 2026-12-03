mod port;mod resources;mod nome;
#[path="nome_api.rs"] mod nome_api;
use nome::{fuzzprobe,limits};
fn limit_name(k:i32)->String {let mut c=Vec::new();limits::lk_name(k,&mut c);String::from_utf8(c).unwrap()}
fn named_limit(s:&str)->bool {(0..limits::lk_count()).any(|k|s.starts_with(&format!("the {} limit is ",limit_name(k).replace('-'," "))) && s.contains(". Raise it with NOME_LIMIT_"))}
fn run(kind:i32,b:&[u8])->String {
 for k in 0..limits::lk_count(){port::install_limit(k,Some(fuzzprobe::fz_limit(k)));}
 if fuzzprobe::fz_renders(kind)==1 {
  let mut doc=Vec::new();fuzzprobe::fz_document(kind,b,&mut doc);
  let mut cfg=nome_api::Config::new();for k in 0..limits::lk_count(){ok(cfg.limit(&limit_name(k),fuzzprobe::fz_limit(k)));}
  let eng=nome_api::Engine::new(&cfg);
  let pdf=ok(eng.render(std::str::from_utf8(&doc).unwrap(),nome_api::Medium{inline:15360,first_room:15360,next_room:15360,mode:0,dir:0}));
  let mut s=format!("PDF {}",pdf.len());use std::fmt::Write;for v in pdf {write!(&mut s," {}",v).unwrap();}return s;
 }
 fuzzprobe::fz_probe(kind,b).to_string()
}
fn main(){let a:Vec<String>=std::env::args().collect();let kind=a[1].parse().unwrap();let b=std::fs::read(&a[2]).unwrap();
 match std::panic::catch_unwind(||run(kind,&b)) {
  Ok(s)=>print!("{}",s),Err(p)=>{let msg=p.downcast_ref::<String>().map(|s|s.as_str()).or_else(||p.downcast_ref::<&str>().copied());
   if let Some(s)=msg {if named_limit(s){print!("LIMIT {}",s);return;}} std::panic::resume_unwind(p);
  }
 }
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
