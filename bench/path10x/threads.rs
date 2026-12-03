#![allow(dead_code, unused_mut, unused_variables, unused_parens, unused_imports, non_snake_case)]
// PP1+ (D1479): a render at several executor thread counts, INTERLEAVED, so a
// loaded machine's drift hits every count alike. Per round and count: the
// emit stage's and the whole render's WALL time and PROCESS CPU time (every
// worker's, getrusage), and the PDF's hash, which must be one value across all
// counts. Built from a `kin/scripts/driver build` tree by threads.sh; a
// research harness, not a gate.
mod nome;
mod nome_api;
mod port;
mod resources;
use resources::Outcome;
use std::time::Instant;

#[repr(C)]
struct Rusage { utime: [i64; 2], stime: [i64; 2], rest: [i64; 14] }
extern "C" { fn getrusage(who: i32, r: *mut Rusage) -> i32; }
fn cpu() -> f64 {
    let mut r = Rusage { utime: [0; 2], stime: [0; 2], rest: [0; 14] };
    unsafe { getrusage(0, &mut r); }
    (r.utime[0] + r.stime[0]) as f64 + ((r.utime[1] & 0xffff_ffff) + (r.stime[1] & 0xffff_ffff)) as f64 * 1e-6
}

fn main() {
    let a: Vec<String> = std::env::args().collect();
    let path = &a[1];
    let root = a[2].clone();
    let rounds: usize = a[3].parse().unwrap();
    let counts: Vec<usize> = a[4].split(',').map(|s| s.parse().unwrap()).collect();
    let src = std::fs::read_to_string(path).unwrap();
    let base = "https://example.org/d/".to_string();
    let medium = nome_api::Medium { inline: 40800, first_room: 52800, next_room: 52800, mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr() };
    for round in 0..rounds {
        for &k in &counts {
            let mut cfg = nome_api::Config::new();
            cfg.base_url = base.clone();
            let (b2, r2) = (base.clone(), root.clone());
            cfg.resolver("https", move |u: &str| {
                let rel = match u.strip_prefix(b2.as_str()) { Some(r) if !r.is_empty() => r, _ => return Outcome::Absent };
                match std::fs::read(std::path::Path::new(&r2).join(rel)) { Ok(b) => Outcome::Found(b), Err(_) => Outcome::Absent }
            });
            cfg.threads(k);
            let (w0, c0) = (Instant::now(), cpu());
            let eng = nome_api::Engine::new(&cfg);
            let mut d = ok(eng.expand(&src));
            ok(d.resolve(&eng));
            let mut p = ok(eng.project(&mut d, medium));
            let (w1, c1) = (Instant::now(), cpu());
            let pdf = ok(eng.emit(&mut p, &mut d));
            let (w2, c2) = (Instant::now(), cpu());
            let mut h: u64 = 1469598103934665603;
            for b in &pdf { h = (h ^ *b as u64).wrapping_mul(1099511628211); }
            println!("round {} threads {} pages {} emit-wall {:.3} emit-cpu {:.3} total-wall {:.3} total-cpu {:.3} hash {:016x}",
                round, k, p.pages(), (w2 - w1).as_secs_f64(), c2 - c1, (w2 - w0).as_secs_f64(), c2 - c0, h);
        }
    }
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
