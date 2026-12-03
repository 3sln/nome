#![allow(dead_code, unused_mut, unused_variables, unused_parens, unused_imports, non_snake_case)]
mod nome;
mod nome_api;
mod port;
mod resources;
use resources::Outcome;
use std::time::Instant;

extern "C" { fn clock_gettime(clk: i32, tp: *mut [i64;2]) -> i32; }
fn cpu() -> f64 { let mut t=[0i64;2]; unsafe{ clock_gettime(16 /*CLOCK_THREAD_CPUTIME_ID on macOS*/, &mut t);} t[0] as f64 + t[1] as f64*1e-9 }

fn main() {
    let a: Vec<String> = std::env::args().collect();
    let path = &a[1]; let root = a[2].clone(); let reps: usize = a.get(3).map(|s| s.parse().unwrap()).unwrap_or(1);
    let src = std::fs::read_to_string(path).unwrap();
    let base = "https://example.org/d/".to_string();
    for rep in 0..reps {
        let t0 = cpu();
        let mut cfg = nome_api::Config::new();
        cfg.viewport_width = 800; cfg.viewport_height = 600; cfg.base_url = base.clone();
        let b2 = base.clone(); let r2 = root.clone();
        cfg.resolver("https", move |u: &str| {
            let rel = match u.strip_prefix(b2.as_str()) { Some(r) if !r.is_empty() => r, _ => return Outcome::Absent };
            match std::fs::read(std::path::Path::new(&r2).join(rel)) { Ok(b) => Outcome::Found(b), Err(_) => Outcome::Absent }
        });
        let eng = nome_api::Engine::new(&cfg);
        let t1 = cpu();
        let mut d = ok(eng.expand(&src));
        let t2 = cpu();
        ok(d.resolve(&eng));
        let t3 = cpu();
        let mut p = ok(eng.project(&mut d, nome_api::Medium { inline: 40800, first_room: 52800, next_room: 52800, mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr() }));
        let t4 = cpu();
        let pdf = ok(eng.emit(&mut p, &mut d));
        let t5 = cpu();
        eprintln!("rep {} pages {} rounds {} bytes {} | engine {:.3} expand {:.3} resolve {:.3} project {:.3} emit {:.3} total {:.3} cpu-s  pages/cpu-s {:.1}",
          rep, p.pages(), p.rounds(), pdf.len(), t1-t0, t2-t1, t3-t2, t4-t3, t5-t4, t5-t0, p.pages() as f64/(t5-t0));
        if rep == reps-1 { if let Some(o) = a.get(4) { std::fs::write(o, &pdf).unwrap(); } }
    }
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
