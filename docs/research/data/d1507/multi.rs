#![allow(dead_code, unused_mut, unused_variables, unused_parens, unused_imports, non_snake_case)]
// smalldocs <dir> <root> <n> -- ONE PROCESS, N DISTINCT SMALL DOCUMENTS
// (`smalldoc.py`'s invoices/letters, `<dir>/doc0.html`..`doc{n-1}.html`),
// each rendered exactly once through the public API (Expand/Resolve/
// Project/Emit), accumulating total THREAD CPU across all of them --
// `docs/research/path-to-10x.md`'s "many small documents" workload,
// measured the same way `stages.rs` measures one book's stages. Research
// harness; not a gate.
mod nome;
mod nome_api;
mod port;
mod resources;
use resources::Outcome;

extern "C" { fn clock_gettime(clk: i32, tp: *mut [i64;2]) -> i32; }
#[repr(C)] struct Rusage { utime: [i64; 2], stime: [i64; 2], rest: [i64; 14] }
extern "C" { fn getrusage(who: i32, r: *mut Rusage) -> i32; }
fn cpu() -> f64 { let mut r = Rusage { utime: [0; 2], stime: [0; 2], rest: [0; 14] }; unsafe { getrusage(0, &mut r); } (r.utime[0] + r.stime[0]) as f64 + ((r.utime[1] & 0xffff_ffff) + (r.stime[1] & 0xffff_ffff)) as f64 * 1e-6 }

fn main() {
    let a: Vec<String> = std::env::args().collect();
    let dir = &a[1]; let root = a[2].clone();
    let n: usize = a[3].parse().unwrap();
    let base = "https://example.org/d/".to_string();
    let mut total_pages: i64 = 0;
    let mut total_bytes: i64 = 0;
    let t0 = cpu(); let w0 = std::time::Instant::now();
    for i in 0..n {
        let path = format!("{}/doc{}.html", dir, i);
        let src = std::fs::read_to_string(&path).unwrap();
        let mut cfg = nome_api::Config::new();
        if let Ok(t) = std::env::var("NOME_THREADS") { cfg.threads(t.parse().unwrap()); }
        cfg.viewport_width = 800; cfg.viewport_height = 600; cfg.base_url = base.clone();
        let b2 = base.clone(); let r2 = root.clone();
        cfg.resolver("https", move |u: &str| {
            let rel = match u.strip_prefix(b2.as_str()) { Some(r) if !r.is_empty() => r, _ => return Outcome::Absent };
            match std::fs::read(std::path::Path::new(&r2).join(rel)) { Ok(b) => Outcome::Found(b), Err(_) => Outcome::Absent }
        });
        let eng = nome_api::Engine::new(&cfg);
        let mut d = ok(eng.expand(&src));
        ok(d.resolve(&eng));
        let mut p = ok(eng.project(&mut d, nome_api::Medium { inline: 40800, first_room: 52800, next_room: 52800, mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr() }));
        let pdf = ok(eng.emit(&mut p, &mut d));
        total_pages += p.pages() as i64;
        total_bytes += pdf.len() as i64;
    }
    let t1 = cpu();
    let elapsed = t1 - t0;
    eprintln!("rust-oneprocess wall {:.4}"  , w0.elapsed().as_secs_f64());
    eprintln!("rust-oneprocess docs {} pages {} bytes {} cpu-s {:.4} docs/cpu-s {:.1} pages/cpu-s {:.1}",
      n, total_pages, total_bytes, elapsed, n as f64/elapsed, total_pages as f64/elapsed);
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
