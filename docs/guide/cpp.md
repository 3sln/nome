# C++ quickstart

C++17 compiler; the same native archive as C.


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

Run `bb package --host c` and extract the archive. Save `consumer.cpp`; compile with `c++ -std=c++17 -I/path/to/archive consumer.cpp /path/to/archive/libnome.a -o consumer` (Linux also needs `-ldl -lpthread -lm`). Run `./consumer`.

```cpp snippet=cpp.cpp
#include "nome.hpp"
#include <fstream>
#include <iterator>

int main() {
    std::ifstream input("invoice.html");
    if (!input) return 1;
    std::string source((std::istreambuf_iterator<char>(input)), {});
    nome::Config config;
    nome::Engine engine(config);
    auto pdf = engine.render(source, nome::Medium(794 * 64, 1123 * 64, 1123 * 64));
    std::ofstream output("out-cpp.pdf", std::ios::binary);
    output.write(reinterpret_cast<const char*>(pdf.data()), pdf.size());
    return output ? 0 : 1;
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The header-only wrapper uses move-only RAII handles, owned PDF vectors and nome::Error exceptions. Keep Config alive for Engine callbacks. This snippet writes out-cpp.pdf; its bytes must match the other quickstarts.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config::attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the platform's CSPRNG; `Config::fixed_entropy(seed)` fixes
the source for tests only ([encryption](../settings.md#encryption)).
`Config::hyphenation(tag, format, bytes)`, `Config::segmentation(tag, "icu",
bytes)` and `Config::pack(bytes)` register a hyphenation dictionary, a word list
and a resource pack, as every binding does; a refusal throws `nome::Error`.
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.
