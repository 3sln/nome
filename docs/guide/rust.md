# Rust quickstart

Rust 2021 toolchain; Cargo.


Packages are **not published yet**. The instructions here consume local `bb package`
artifacts at the repository's current 0.1.0 version; no registry install is implied.
See [the install table](../../README.md#install) for planned registry coordinates.
Package assembly requires the corresponding toolchain; [releasing](../releasing.md)
lists the complete maintainer setup.

Copy [the invoice HTML](../../examples/invoice/index.html) into your working
directory as `invoice.html`. The program renders it using bundled fonts and writes
`out.pdf` (C++ uses `out-cpp.pdf`). Try [the report](../../examples/report/index.html)
by copying it to the same input name. No file or HTTP resolver is needed because
both documents contain their styles and use bundled fonts.

Run `bb package --host rust`. Unpack `dist/rust/nome-0.1.0.crate` and add a Cargo path dependency on its `nome-0.1.0` directory. Save the program as `src/main.rs`, then run `cargo run --release`.

```rust snippet=rust.rs
use nome::{Config, Engine, Medium};

fn main() -> std::io::Result<()> {
    let source = std::fs::read_to_string("invoice.html")?;
    let config = Config::new();
    let engine = Engine::new(&config);
    let medium = Medium {
        inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64,
        mode: 0, dir: 0,
    };
    std::fs::write("out.pdf", engine.render(&source, medium))
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

Engine failures use Rust panics with named diagnostics; file I/O errors in this
example propagate through Result. Engine owns a cloned configuration; configure
it before construction. Native settings/limits installation still follows the
execution-thread lifetime described in [settings](../settings.md).

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config::attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the config's entropy source, the platform's CSPRNG unless
`cfg.entropy(|buf| ...)` replaces it; `cfg.fixed_entropy(seed)` fixes it for tests
only ([encryption](../settings.md#encryption)).
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.
