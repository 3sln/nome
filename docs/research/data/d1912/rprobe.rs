// D1912 probe (D1895's rprobe + D1897's loop switch): render_to, or with
// NOME_PROBE_LOOP=1 EW5's window loop; D1758's counting allocator with phase
// marks around the first cascade (patch.py), D1895's joint heap + mapped sampler.
#![allow(dead_code, unused_mut, unused_variables, unused_parens)]
mod nome;
mod nome_api;
mod port;
mod resources;

fn main() {
    peak_alloc::install(); memsample::start();
    let args: Vec<String> = std::env::args().collect();
    let src = std::fs::read_to_string(&args[1]).unwrap();
    let cfg = nome_api::Config::new();
    let eng = nome_api::Engine::new(&cfg);
    let file = std::fs::File::create(&args[2]).unwrap();
    let mut w = std::io::BufWriter::with_capacity(1 << 20, file);
    let m = nome_api::Medium {
        inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64,
        mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
    };
    let ok = if std::env::var("NOME_PROBE_LOOP").as_deref() == Ok("1") {
        let r = eng.ew_loop_render_to(&mut w, &src, m, 0);
        eprintln!("windows={:?}", r.as_ref().ok());
        r.is_ok()
    } else {
        eng.render_to(&mut w, &src, m).is_ok()
    };
    std::io::Write::flush(&mut w).unwrap();
    eprintln!("ok={}", ok);
}
