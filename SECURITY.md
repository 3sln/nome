# Security policy

nome renders untrusted HTML and CSS into PDF. A document that makes nome read a
file or address the embedder did not allow, exceed a configured limit without a
`limit` error, crash or hang a host instead of returning an error, or write a PDF
that claims a conformance it does not meet is a security bug.

## Reporting a vulnerability

Report it privately through GitHub: **Security > Report a vulnerability** on
[3sln/nome](https://github.com/3sln/nome/security/advisories/new). Please include
the input (HTML, CSS, fonts or resources), the SDK and version, the configuration
(settings, limits, resolvers) and what happened. Do not open a public issue for
a vulnerability.

## Supported versions

During 0.x only the latest release receives fixes; a fix ships as the next patch
release.

## What nome does by default

No file or network resolver is registered unless the embedder registers one;
fonts are the bundled set unless system fonts are opted into; every resource a
document can consume is bounded by a limit; no document script runs. The
details, and what remains the embedder's responsibility (wall-clock deadlines,
custom resolvers), are in [docs/security.md](docs/security.md) and
[docs/limits.md](docs/limits.md).
