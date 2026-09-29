// The Rust arm of the resource-registry scenario. See `kin/scripts/resources`.
mod nome;
mod port;
mod resources;

use resources::{Outcome, Resources};

/// The answer line is a pair per step -- the outcome's kind and the length of
/// what it found -- and then how many times a resolver was actually called,
/// which is how the cache is seen working rather than taken on trust.
fn step(acc: &mut Vec<String>, r: &mut Resources, reference: &str) {
    let o = r.get(reference);
    acc.push(format!("{}:{}", o.kind(), o.len()));
}

fn table(url: &str) -> Outcome {
    match url {
        "org://docs/a/b/d.txt" => Outcome::Found(b"delta".to_vec()),
        "org://docs/a/e.txt" => Outcome::Found(b"eps".to_vec()),
        "test:denied" => Outcome::Denied("policy".to_string()),
        "test:gone" => Outcome::Absent,
        "test:boom" => Outcome::Failed("boom".to_string()),
        _ => Outcome::Absent,
    }
}

fn main() {
    let fixture = std::env::args().nth(1).expect("usage: prog <fixture>");
    let mut r = Resources::new("org://docs/a/b/c");
    let mut acc: Vec<String> = Vec::new();

    // 1. an unregistered scheme, before anything is registered
    step(&mut acc, &mut r, "d.txt");

    // 3. a relative reference against the base, and 4. the cache
    r.resolver("org", Box::new(table));
    step(&mut acc, &mut r, "d.txt");
    step(&mut acc, &mut r, "../e.txt");
    step(&mut acc, &mut r, "d.txt");

    // 5. denied is not absent, and both are remembered
    r.resolver("test", Box::new(table));
    step(&mut acc, &mut r, "test:denied");
    step(&mut acc, &mut r, "test:gone");
    step(&mut acc, &mut r, "test:boom");
    step(&mut acc, &mut r, "test:denied");

    // `data:` has no resolver at all
    step(&mut acc, &mut r, "data:,X");
    // A `#` would start a FRAGMENT and never reach the decoder, so the bad
    // base64 has to be bad by LENGTH: one character leaves a unit over.
    step(&mut acc, &mut r, "data:;base64,W");

    // 2. no network resolver by default
    step(&mut acc, &mut r, "https://example.com/");

    // a reference that is not a URL and does not resolve into one
    step(&mut acc, &mut r, "http://[bad");

    // and one resource really on disk
    r.resolver("file", Box::new(|url: &str| {
        let path = url.strip_prefix("file://").unwrap_or(url);
        let path = path.strip_prefix("file:").unwrap_or(path);
        match std::fs::read(path) {
            Ok(b) => Outcome::Found(b),
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => Outcome::Absent,
            Err(e) => Outcome::Failed(e.to_string()),
        }
    }));
    step(&mut acc, &mut r, &format!("file://{}", fixture));

    // AND A RESOLVER THAT SAYS NOT YET (rule 8), which is the one outcome that may
    // be asked again -- so this one defers the FIRST ask and answers the second.
    // Three asks: deferred, found, and found from the cache. If `Deferred` were
    // cached the second would be deferred too and the call count would be one
    // instead of two, so the count is what says the rule holds and not just that
    // the variant exists.
    let defer_once = std::cell::Cell::new(0);
    r.resolver("defer", Box::new(move |_u: &str| {
        defer_once.set(defer_once.get() + 1);
        if defer_once.get() == 1 {
            return Outcome::Deferred;
        }
        Outcome::Found(b"late".to_vec())
    }));
    step(&mut acc, &mut r, "defer:x");
    step(&mut acc, &mut r, "defer:x");
    step(&mut acc, &mut r, "defer:x");

    acc.push(format!("calls:{}", r.calls));
    println!("{}", acc.join(" "));
}
