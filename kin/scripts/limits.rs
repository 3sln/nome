// The Rust arm of the limits scenario. See `kin/scripts/limits`.
mod nome;
mod port;
mod resources;

use resources::{Outcome, Resources};

/// Run `f` and answer the breach sentence, or `no breach`.
///
/// A BREACH NEVER RETURNS (SPEC 5.5), so every target has to catch it to
/// report it -- a panic here, an exception on the JVM and the CLR, and a
/// panic in Go. That the four then print the SAME SENTENCE is what this gate
/// is for.
fn caught<F: FnOnce() + std::panic::UnwindSafe>(f: F) -> String {
    let prev = std::panic::take_hook();
    std::panic::set_hook(Box::new(|_| {}));
    let r = std::panic::catch_unwind(f);
    std::panic::set_hook(prev);
    match r {
        Ok(_) => "no breach".to_string(),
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

fn big(_url: &str) -> Outcome {
    Outcome::Found(vec![b'x'; 100])
}

fn main() {
    let which = std::env::args().nth(1).expect("usage: prog <scenario>");
    let msg = match which.as_str() {
        // The projection fixpoint, which has used the bound since P2.5's
        // first half.
        "rounds" => caught(|| {
            nome::fixpoint::settle(100);
        }),
        // Every node in every tree comes through `new-node`.
        "nodes" => caught(|| {
            let mut c = port::Cells::new();
            for _ in 0..50 {
                nome::dom::new_node(&mut c, 1, 0, 0);
            }
        }),
        // A page ends in exactly one place.
        "pages" => caught(|| {
            nome::fragment::paginate(1);
        }),
        // The registry, which is where every byte enters.
        "bytes" | "resource" => caught(|| {
            let mut r = Resources::new("");
            r.resolver("test", Box::new(big));
            r.get("test:big");
        }),
        _ => "unknown scenario".to_string(),
    };
    println!("{}", msg);
}
