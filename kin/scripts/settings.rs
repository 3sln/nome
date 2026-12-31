// The Rust arm of the settings scenario. See `kin/scripts/settings`.
mod nome;
mod nome_api;
mod port;
mod resources;

use nome::settings;

/// Run `f` and answer the refusal sentence, or `no refusal`.
fn caught<F: FnOnce() + std::panic::UnwindSafe>(f: F) -> String {
    let prev = std::panic::take_hook();
    std::panic::set_hook(Box::new(|_| {}));
    let r = std::panic::catch_unwind(f);
    std::panic::set_hook(prev);
    match r {
        Ok(_) => "no refusal".to_string(),
        Err(e) => {
            if let Some(s) = e.downcast_ref::<String>() {
                s.clone()
            } else if let Some(s) = e.downcast_ref::<&str>() {
                s.to_string()
            } else {
                "unknown panic".to_string()
            }
        }
    }
}

fn kind_of(s: &str) -> i32 {
    match s {
        "extensions" => settings::sk_extensions(),
        "profile-part" => settings::sk_profile_part(),
        "profile-level" => settings::sk_profile_level(),
        "profile-ua" => settings::sk_profile_ua(),
        "impose-mode" => settings::sk_mode(),
        "impose-up" => settings::sk_up(),
        "duplex" => settings::sk_duplex(),
        "font-sources" => settings::sk_font_sources(),
        "forms" => settings::sk_forms(),
        "output-format" => settings::sk_output_format(),
        "raster-dpi" => settings::sk_raster_dpi(),
        "filter-dpi" => settings::sk_filter_dpi(),
        "eager-window-pages" => settings::sk_eager_window_pages(),
        "scene" => settings::sk_scene(),
        "quality" => settings::sk_quality(),
        "svg-text" => settings::sk_svg_text(),
        "prince-compat" => settings::sk_prince_compat(),
        _ => -1,
    }
}

fn main() {
    let arg = std::env::args().nth(1).unwrap_or_default();
    if arg == "extensions-on" {
        println!("{}", settings::sk_extensions_on());
    } else if arg == "claim" {
        println!("{}", settings::sk_claim());
    } else if arg == "spellings" {
        // THE EMBEDDER'S SPELLINGS, AS NUMBERS. `PDF/A-2a` is a part and a level,
        // `flip-long-edge` is one number, and WHICH numbers is `nome.conform`'s and
        // `nome.extension`'s business -- so four languages printing the same list
        // is four languages agreeing about a table none of them owns.
        const SAID: &[(&str, &str)] = &[
        ("conformance", "PDF/A-1a"),
        ("conformance", "PDF/A-2a"),
        ("conformance", "PDF/A-3u"),
        ("conformance", "none"),
        ("pdf-ua", "yes"),
        ("pdf-ua", "no"),
        ("duplex", "simplex"),
        ("duplex", "flip-short-edge"),
        ("duplex", "flip-long-edge"),
        ("imposition", "cut"),
        ("imposition", "fold"),
        ("extensions", "on"),
        ("extensions", "off"),
        ("n-up", "1"),
        ("n-up", "4"),
        ("n-up", "64"),
        ("font-sources", "bundled"),
        ("forms", "static"),
        ("forms", "interactive"),
        ("output-format", "png"),
        ("output-format", "svg"),
        ("raster-dpi", "192"),
        ("filter-dpi", "150"),
        ("svg-text", "outline"),
        ("prince-compat", "on"),
        ("eager-window-pages", "0"),
        ("time", "2.5s"),
        ("quality", "master"),
        ("quality", "thumbnail"),
        ];
        let mut out = String::new();
        for (name, value) in SAID {
            let mut cfg = nome_api::Config::new();
            ok(cfg.setting(name, value));
            if !out.is_empty() {
                out.push(' ');
            }
            // EVERY KIND AND NOT JUST THE ONE SET, because a spelling that wrote
            // the right number into the WRONG kind would otherwise read correctly.
            let mut parts = Vec::new();
            for k in 0..settings::sk_kinds() {
                parts.push(cfg.setting_of(k).to_string());
            }
            out.push_str(&format!("{}={}", value, parts.join(",")));
        }
        println!("{}", out);
    } else if arg == "installed" {
        // AN EMBEDDER'S SPELLING, READ THE WAY KIN READS IT. This is what P7.7 is
        // for: `sk-claim` goes through the port, so building an engine from a
        // config must put the config's settings where the port can see them --
        // and the answer must be the SAME NUMBER the environment poke produces.
        //
        // A SEPARATE SCENARIO BECAUSE `spellings` ASKS THE CONFIG and this asks the
        // PORT. A mutation that removed the port's lookup survived the first,
        // correctly: a config answering its own settings proves nothing about
        // whether kin can see them.
        let mut cfg = nome_api::Config::new();
        ok(cfg.setting("conformance", "PDF/A-3u"));
        ok(cfg.setting("pdf-ua", "yes"));
        // D1499: THROUGH AN ENGINE CALL, which is where an engine's settings
        // are in force (D1495 stopped installing them at construction): the
        // PDF's metadata carries PDF/A-3u and PDF/UA-1.
        let pdf = ok(nome_api::Engine::new(&cfg).render("<!doctype html><html lang=en><head><title>Claim</title></head><body><p>x</p></body></html>", nome_api::Medium { inline: 51200, first_room: 64000, next_room: 64000, mode: 0, dir: 0 }));
        let has = |n: &str| pdf.windows(n.len()).any(|w| w == n.as_bytes());
        println!("{}", if has("pdfaid:part>3<") && has("pdfaid:conformance>U<") && has("pdfuaid:part>1<") { "claim:3U+UA1" } else { "claim:missing" });
    } else if arg == "job-pdf" {
        // D1300: see the Go arm.
        let src = "<!doctype html><html lang=en><head><title>Job</title><meta name=\"dcterms.modified\" content=\"2025-01-31T09:30:00Z\"><style>@page{size:300px 200px;margin:20px}body{font:12px sans-serif}</style></head><body><p>Invoice total 100 EUR</p></body></html>";
        let m = || nome_api::Medium { inline: 51200, first_room: 64000, next_room: 64000, mode: 0, dir: 0 };
        let fnv = |b: &[u8]| -> String {
            let mut h: u32 = 2166136261;
            for c in b { h ^= *c as u32; h = h.wrapping_mul(16777619); }
            format!("{}:{}", b.len(), h)
        };
        let mut enc = nome_api::Config::new();
        ok(enc.setting("encryption", "aes-256")); ok(enc.setting("user-password", "u"));
        ok(enc.setting("owner-password", "o")); ok(enc.setting("permissions", "print,copy"));
        ok(enc.setting("object-streams", "on"));
        ok(enc.attach("data.csv", b"a,b\n1,2\n", "text/csv", "Data", "Export", ""));
        let mut fx = nome_api::Config::new();
        ok(fx.setting("conformance", "PDF/A-3b")); ok(fx.setting("factur-x", "EN 16931"));
        ok(fx.attach("factur-x.xml", b"<x/>", "text/xml", "Alternative", "Invoice", "2025-01-31T09:30:00Z"));
        if let Ok(v) = std::env::var("NOME_FIXED_ENTROPY") {
            let seed: i64 = v.parse().unwrap_or(0);
            enc.fixed_entropy(seed);
            fx.fixed_entropy(seed);
        }
        let a = fnv(&ok(nome_api::Engine::new(&enc).render(src, m())));
        let b = fnv(&ok(nome_api::Engine::new(&fx).render(src, m())));
        println!("{} {}", a, b);
    } else if arg == "two-engines" {
        // D1415: see the Go arm.
        let src = "<!doctype html><html><head><style>@page{size:300px 200px;margin:20px}</style></head><body><p>Secret</p></body></html>";
        let m = || nome_api::Medium { inline: 51200, first_room: 64000, next_room: 64000, mode: 0, dir: 0 };
        let fnv = |b: &[u8]| -> String {
            let mut h: u32 = 2166136261;
            for c in b { h ^= *c as u32; h = h.wrapping_mul(16777619); }
            format!("{}:{}", b.len(), h)
        };
        let enc = |seed: Option<i64>| {
            let mut c = nome_api::Config::new();
            ok(c.setting("encryption", "aes-256")); ok(c.setting("user-password", "u"));
            if let Some(s) = seed { c.fixed_entropy(s); }
            nome_api::Engine::new(&c)
        };
        let (a, b) = (enc(Some(1)), enc(Some(2)));
        let (a1, b1, a2) = (ok(a.render(src, m())), ok(b.render(src, m())), ok(a.render(src, m())));
        let (r1, r2) = (ok(enc(None).render(src, m())), ok(enc(None).render(src, m())));
        println!("{} {} {} {} {}", fnv(&a1), fnv(&b1), a1 == a2, a1 != b1, r1 != r2);
    } else if arg == "bad-attach" {
        println!("{}", caught(|| {
            let mut cfg = nome_api::Config::new();
            ok(cfg.attach("a.txt", b"", "", "Other", "", ""));
        }));
    } else if let Some(rest) = arg.strip_prefix("bad-spelling-") {
        // AND AN UNKNOWN SPELLING IS A NAMED ERROR, for the reason
        // `setting-refused` gives: a host that passed a word nome does not know has
        // a bug, and a default would hide it behind a document that looks finished.
        let (name, value) = rest.split_once('=').unwrap_or(("", ""));
        let (name, value) = (name.to_string(), value.to_string());
        println!("{}", caught(move || {
            let mut cfg = nome_api::Config::new();
            ok(cfg.setting(&name, &value));
        }));
    } else if arg == "ranges" {
        let mut out = String::new();
        for k in 0..settings::sk_kinds() {
            if k > 0 {
                out.push(' ');
            }
            out.push_str(&format!("{}..{}", settings::sk_least(k),
                                  settings::sk_most(k)));
        }
        println!("{}", out);
    } else if let Some(rest) = arg.strip_prefix("bad-") {
        let k = kind_of(rest);
        println!("{}", caught(move || {
            settings::sk_of(k);
        }));
    } else {
        println!("{}", settings::sk_of(kind_of(&arg)));
    }
}

/// nome's entry points answer `Result`s (D1484); a harness raises the error as
/// the panic it used to be, with the same sentence.
#[allow(dead_code)]
fn ok<T>(r: Result<T, nome_api::Error>) -> T {
    r.unwrap_or_else(|e| panic!("{}", e))
}
