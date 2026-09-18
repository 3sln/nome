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

/// The two-sibling document, both tags registered, the driver started and
/// stepped once -- so the caller has the first element with it already on the
/// path.
fn expand_setup() -> (port::Cells, port::Cells, port::Cells, port::Cells, i32) {
    let b: &[u8] = b"<x-a></x-a><x-b></x-b>";
    let (mut nodes, mut attrs, mut text) =
        (port::Cells::new(), port::Cells::new(), port::Cells::new());
    let root = nome::tree::build(b, &mut nodes, &mut attrs, &mut text,
                                 &mut port::Cells::new(), &mut port::Cells::new(),
                                 &mut port::Cells::new(), &mut port::Cells::new());
    let mut reg = port::Cells::new();
    nome::registry::register(&mut reg, &mut text, b"x-a", 0, 3, 0, -1);
    nome::registry::register(&mut reg, &mut text, b"x-b", 0, 3, 0, -1);
    let mut state = port::Cells::new();
    nome::expand::xd_init(&mut state, root);
    let el = nome::expand::xd_next(&mut state, &mut reg, &mut port::Cells::new(),
                                   &mut nodes, &mut text);
    (nodes, text, state, reg, el)
}

/// One expansion applied, declining every part -- a decline still counts,
/// which is SPEC 2.0's point about the optional shadow root.
fn apply_one(state: &mut port::Cells, nodes: &mut port::Cells,
             text: &mut port::Cells, el: i32) {
    nome::expand::xd_apply(state, nodes, &mut port::Cells::new(), text,
                           &mut port::Cells::new(), &mut port::Cells::new(),
                           &mut port::Cells::new(), &mut port::Cells::new(),
                           &mut port::Cells::new(), el, 0, &[], &[], &[]);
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
            nome::pagespike::paginate(1);
        }),
        // The registry, which is where every byte enters.
        "bytes" | "resource" => caught(|| {
            let mut r = Resources::new("");
            r.resolver("test", Box::new(big));
            r.get("test:big");
        }),
        // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path
        // needs an expander that forces something OUTSIDE its own subtree --
        // forcing inside it finds the ancestor already on the path and
        // answers a cycle, which is the ordering rule working rather than a
        // way to get deep.
        "depth" => caught(|| {
            let (mut nodes, mut text, mut state, mut reg, el) = expand_setup();
            let sib = nome::dom::node_at(&mut nodes, el, nome::dom::nf_next());
            nome::expand::xd_force(&mut state, &mut reg, &mut port::Cells::new(),
                                   &mut nodes, &mut text, sib);
        }),
        "expansions" => caught(|| {
            let (mut nodes, mut text, mut state, mut reg, el) = expand_setup();
            apply_one(&mut state, &mut nodes, &mut text, el);
            let next = nome::expand::xd_next(&mut state, &mut reg,
                                             &mut port::Cells::new(),
                                             &mut nodes, &mut text);
            apply_one(&mut state, &mut nodes, &mut text, next);
        }),
        _ => "unknown scenario".to_string(),
    };
    println!("{}", msg);
}
