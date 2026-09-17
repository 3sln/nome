// The bench crate: the generated code, its host port, and the hand-written
// comparator, compiled together as a LIBRARY.
//
// A LIBRARY AND NOT A BINARY, which SPEC 10 asks for in those words. Built as
// an rlib and linked by `driver.rs` as a separate crate, so the driver's call
// sites cannot be specialised against: Rust does not inline a non-generic
// function across a crate boundary without `#[inline]` or LTO, and neither is
// used here. A single crate with a `main` in it would measure how well rustc
// folds a constant, which is not the question.
pub mod hand;
pub mod nome;
pub mod port;
