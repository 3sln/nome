# Determinism

Given identical HTML text at the engine boundary, expansion answers, resource outcomes (including
failed/denied/absent results), font programs, configuration and medium, the same
nome engine version produces **byte-identical PDF bytes** in Rust, Go, Java and
C#. The Rust bindings (C/C++, pod and wasm/JS) share that implementation and
compare their public output with native Rust in the binding gates. Native
agreement covers repeated runs, reordered documents, separate processes,
locales, and serial/parallel task execution. It is an exact byte comparison,
without PDF normalization, timestamp removal or geometry tolerance.

File decoding is part of the input contract. For example, .NET's
`File.ReadAllText` removes a UTF-8 BOM while Rust/Go file-to-string readers
preserve it. Those produce different engine input strings from the same file.
Use the same decoding policy before comparing SDKs; the provided invoice and
report use UTF-8 without a BOM. The canonical WPT transport uniformly consumes
an initial BOM before supplying the HTML text, without editing vendored files.

Kin owns parsing, style, shaping, layout, pagination, paint and PDF serialization.
Hosts supply I/O, storage and scheduling. Layout uses integer LayoutUnits
(1/64 CSS pixel); deterministic fixed-point algorithms implement paint math.
Task completion order cannot reorder merged results. Package versions and host
clock dates are not inputs to generated PDF metadata. The one random input is an
encrypted file's keys, read from the config's entropy source, which a test fixes
per engine ([encryption](settings.md#encryption)).

Use the default [bundled fonts](fonts.md). Explicit system-font modes depend on
the installed inventory and its updates; they are different inputs. Authored
fonts and resources must be pinned too. File or HTTP resolution is opt-in and
can change when its files, DNS, responses or failures change. Expansion callbacks
are supplied by the application and must return reproducible answers if the
application needs reproducible PDFs. Cache the complete source/resource/config
bundle alongside the PDF when archiving a job.

[Limits](limits.md) do not change successful output while the job stays within
them. Stage budgets use elapsed monotonic time checked at stage completion;
a slower run can refuse where a faster run succeeds. Refusal messages normalize
the reported actual to the threshold plus one; this is not a promise that the
two runs always have the same success outcome. Stage checks do not interrupt
an in-progress stage. Fonts, resource policy and environmental settings should
be fixed before starting concurrent work.

During 0.x, minor releases may change API and PDF bytes. Patch releases preserve
both against the preceding tag, checked by API comparison and the complete
four-host PDF regression inventory. There is no promise that all engine versions
render the same bytes. See [the release policy](releasing.md).

`bb identity`, `bb driver` and `bb repeat` check native agreements; repeat needs
`kin/scripts/cap 1800` (D1204). `bb docs --check` compiles the displayed SDK/CLI
quickstarts against freshly built `bb package` artifacts, validates the example
PDFs in all four hosts, and checks exact example bytes. [Conformance](conformance.md)
separately measures resemblance to browser print; cross-host agreement alone
cannot establish CSS correctness.
