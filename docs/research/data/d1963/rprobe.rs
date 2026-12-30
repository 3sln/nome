// D1876 scratch: render_to a file with D1758's counting allocator.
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
    let r = eng.render_to(&mut w, &src, nome_api::Medium {
        inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64,
        mode: nome::wm::wm_horizontal_tb(), dir: nome::wm::wm_ltr(),
    });
    std::io::Write::flush(&mut w).unwrap();
    eprintln!("ok={}", r.is_ok());
    let (dr, dd) = nome_api::ew_take_decline();
    eprintln!("decline={} detail={}", dr, dd);
}

// + docs/research/data/d1758/peakphase.rs appended (the counting allocator).
