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
        ];
        let mut out = String::new();
        for (name, value) in SAID {
            let mut cfg = nome_api::Config::new();
            cfg.setting(name, value);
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
        cfg.setting("conformance", "PDF/A-3u");
        cfg.setting("pdf-ua", "yes");
        let _eng = nome_api::Engine::new(&cfg);
        println!("{}", settings::sk_claim());
    } else if let Some(rest) = arg.strip_prefix("bad-spelling-") {
        // AND AN UNKNOWN SPELLING IS A NAMED ERROR, for the reason
        // `setting-refused` gives: a host that passed a word nome does not know has
        // a bug, and a default would hide it behind a document that looks finished.
        let (name, value) = rest.split_once('=').unwrap_or(("", ""));
        let (name, value) = (name.to_string(), value.to_string());
        println!("{}", caught(move || {
            let mut cfg = nome_api::Config::new();
            cfg.setting(&name, &value);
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
