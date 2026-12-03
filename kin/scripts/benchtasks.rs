// `bb bench-tasks` -- THE NUMBER THAT DECIDES THE DEFAULT (SPEC §6, P8.6, P8.7).
//
// SPEC §6 says a parallel runner becomes a target's DEFAULT "only when a benchmark
// shows a win on a real document, and the win is recorded in ROADMAP.md with the
// number." This is that benchmark for the port's first caller, `resolveImages`.
//
// IT IS BUILT TO BE FAIR TO THE PARALLEL RUNNER, which is the only way a benchmark
// means anything:
//
//   * THE IMAGES ARE BIG. Each is a real PNG with a real IHDR and a megabyte of IDAT
//     behind it, because a decode over a two-byte fixture would measure nothing but
//     thread creation. The bytes are also DISTINCT per image, so the URL cache cannot
//     collapse the work and every unit is a real unit.
//   * THE RESOLVER IS AS CHEAP AS POSSIBLE -- a table lookup and a clone. Step 1 is
//     serial by construction, so anything expensive there is Amdahl's serial
//     fraction and would bury the part being measured.
//   * BOTH RUNNERS RUN IN THE SAME PROCESS, alternating, so a warm allocator or a
//     busy machine hits both.
//   * AND THE MEDIAN IS REPORTED, not the mean: one descheduled thread would move a
//     mean and should not move a verdict.
//
// WHAT IT MEASURES IS THE WHOLE `resolve`, which is what SPEC asks for -- "a win on a
// real document" is a win the document sees, not a win a phase sees.
use std::collections::HashMap;

fn be32(v: u32) -> [u8; 4] { [(v >> 24) as u8, (v >> 16) as u8, (v >> 8) as u8, v as u8] }

fn crc32(data: &[u8]) -> u32 {
    let mut c: u32 = 0xFFFF_FFFF;
    for &b in data {
        c ^= b as u32;
        for _ in 0..8 {
            c = if c & 1 != 0 { (c >> 1) ^ 0xEDB8_8320 } else { c >> 1 };
        }
    }
    !c
}

fn chunk(tag: &[u8; 4], body: &[u8]) -> Vec<u8> {
    let mut out = Vec::new();
    out.extend_from_slice(&be32(body.len() as u32));
    out.extend_from_slice(tag);
    out.extend_from_slice(body);
    let mut crcd = tag.to_vec();
    crcd.extend_from_slice(body);
    out.extend_from_slice(&be32(crc32(&crcd)));
    out
}

/// A PNG of the given size and the given dimensions, with `seed` woven into its IDAT
/// so no two images in a run are the same bytes.
fn png(w: u32, h: u32, pad: usize, seed: u32) -> Vec<u8> {
    let mut out: Vec<u8> = vec![0x89, b'P', b'N', b'G', 0x0D, 0x0A, 0x1A, 0x0A];
    let mut ihdr = Vec::new();
    ihdr.extend_from_slice(&be32(w));
    ihdr.extend_from_slice(&be32(h));
    ihdr.extend_from_slice(&[8, 0, 0, 0, 0]);
    out.extend_from_slice(&chunk(b"IHDR", &ihdr));
    let mut idat = vec![0u8; pad];
    let mut x = seed.wrapping_mul(2_654_435_761).wrapping_add(1);
    for b in idat.iter_mut() {
        x = x.wrapping_mul(1_103_515_245).wrapping_add(12_345);
        *b = (x >> 16) as u8;
    }
    out.extend_from_slice(&chunk(b"IDAT", &idat));
    out.extend_from_slice(&chunk(b"IEND", &[]));
    out
}

fn median(mut v: Vec<f64>) -> f64 {
    v.sort_by(|a, b| a.partial_cmp(b).unwrap());
    v[v.len() / 2]
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    // MANY UNITS RATHER THAN BIG ONES, and this is the benchmark's own finding
    // written into its defaults: `pr_find` reaches IHDR on the FIRST chunk, so the
    // work per unit is O(1) in the file's size. Big images therefore do not enlarge
    // the parallel part -- they enlarge the SERIAL part, because the resolver clones
    // the bytes. The fair reading is the one that maximises unit count, and the
    // arguments are there so the other readings can be asked too.
    let n: usize = args.get(1).and_then(|s| s.parse().ok()).unwrap_or(4096);
    let kb: usize = args.get(2).and_then(|s| s.parse().ok()).unwrap_or(4);
    let reps: usize = args.get(3).and_then(|s| s.parse().ok()).unwrap_or(9);

    // THE DOCUMENT: `n` distinct images, each its own URL and its own bytes.
    let mut html = String::from("<style>img { width: auto }</style>");
    let mut table: HashMap<String, Vec<u8>> = HashMap::new();
    for i in 0..n {
        html.push_str(&format!("<img src=i{}.png>", i));
        table.insert(format!("https://example.org/d/i{}.png", i),
                     png(7 + i as u32, 11 + i as u32, kb * 1024, i as u32));
    }
    let bytes: usize = table.values().map(|b| b.len()).sum();

    let run = || -> (f64, i32) {
        let mut cfg = nome_api::Config::new();
        cfg.base_url = "https://example.org/d/".to_string();
        let t = table.clone();
        cfg.resolver("https", move |u: &str| match t.get(u) {
            Some(b) => resources::Outcome::Found(b.clone()),
            None => resources::Outcome::Absent,
        });
        let eng = nome_api::Engine::new(&cfg);
        let mut doc = ok(eng.expand(&html));
        let at = std::time::Instant::now();
        let got = ok(doc.resolve(&eng));
        (at.elapsed().as_secs_f64() * 1000.0, got)
    };

    // ONE UNTIMED PASS FIRST, so the allocator and the page cache are warm for both.
    let (_, first) = run();

    let mut ser = Vec::new();
    let mut par = Vec::new();
    for _ in 0..reps {
        // ALTERNATING, so a busy machine hits both runners and not one.
        std::env::remove_var("NOME_TASKS");
        ser.push(run().0);
        std::env::set_var("NOME_TASKS", "parallel");
        par.push(run().0);
    }
    std::env::remove_var("NOME_TASKS");

    let s = median(ser);
    let p = median(par);
    println!("images {} at {} KiB -- {} bytes resolved, {} images", n, kb, bytes, first);
    println!("serial   {:.2} ms (median of {})", s, reps);
    println!("parallel {:.2} ms (median of {})", p, reps);
    let ratio = s / p;
    println!("ratio    {:.3}x", ratio);
    // A WIN IS A WIN BY A MARGIN, because a benchmark that calls 1.01x a win would
    // change nome's default on noise. Ten per cent is the margin, stated so the
    // verdict is not a judgement call made after seeing the number.
    if ratio >= 1.10 {
        println!("verdict  PARALLEL WINS by {:.0}% -- record it and change the default", (ratio - 1.0) * 100.0);
    } else if ratio <= 0.90 {
        println!("verdict  SERIAL WINS by {:.0}% -- serial stays the default", (1.0 / ratio - 1.0) * 100.0);
    } else {
        println!("verdict  NO WIN EITHER WAY -- serial stays the default (SPEC §6)");
    }
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
