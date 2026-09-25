// The Rust arm of the settings scenario. See `kin/scripts/settings`.
mod nome;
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
        _ => -1,
    }
}

fn main() {
    let arg = std::env::args().nth(1).unwrap_or_default();
    if arg == "extensions-on" {
        println!("{}", settings::sk_extensions_on());
    } else if arg == "claim" {
        println!("{}", settings::sk_claim());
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
