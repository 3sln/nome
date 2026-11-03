# Executable adopter snippets

The nine source files here are the exact fenced quickstarts in the language
and CLI guides (the CLI also appears in the root README). `bb docs --check`
first checks every non-research Markdown document under docs plus the root
README: each fence must name its snippet, or say unverified with a reason.
Historical research notes are excluded; their commands record past experiments.
Maintainer commands and illustrative CSS are explicitly marked unverified.

After checking generated tables, displayed source and local links, the full
check rebuilds all local artifacts with `bb package`. Clean temporary consumers
compile and execute each snippet against the crate, Go proxy zip, jar/POM,
NuGet feed, npm tarballs, native library/headers, pod or CLI archive. There is
no fallback compilation against gen/ or host/ for those consumers. Every snippet
renders the invoice and must equal its checked-in PDF. The C artifact compiles
both C and C++; one JS run consumes both npm artifacts. Pod and shell sources
are executed by their runtimes. Temporary consumer directories are removed on
normal exit and exceptions. Existing package tooling handles staged artifacts
under ignored dist/.

`bb docs` regenerates the CSS support and limits tables and renders both example
PDFs through all four native drivers. `bb docs --check` renders again without
writing tracked files, compares bytes, checks qpdf, page counts and extracted
content. The two examples are self-contained HTML with bundled fonts and no
external resolver. The native driver path is used only for these example proofs.

`bb docs --lint` is the fast text/table check, without compiling or rendering.
It never certifies a snippet's runtime behavior. `--output PATH` records hashes
for a full run. Registry commands in prose describe future installation or
local package consumption; registry publication is not part of any docs task.
