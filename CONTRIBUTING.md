# Contributing to nome

nome's logic is written once, in [Kin](https://github.com/3sln/kin), under
`kin/*.kin`, and generated into Rust, Go, Java and C# (`gen/`, committed). The
hosts around it (`host/`) are small and hand-written, and the bindings (`sdk/`,
`host/c`, `host/wasm`, `host/dart`, `host/pod`, `host/cli`) sit on the Rust
host. The same input must give the same PDF bytes on every host.

- [SPEC.md](SPEC.md) says what nome is and where the line between Kin and a
  host falls (section 5); [ROADMAP.md](ROADMAP.md) is the tracker, and its
  decisions log records why each change was made.
- [TESTING.md](TESTING.md) and [docs/testing-architecture.md](docs/testing-architecture.md)
  describe the gates. Each gate is a `bb` task (`bb tasks` lists them); a gate is
  green when it exits 0 and prints no `FAIL`.
- Behaviour belongs in Kin where it can cleanly go; platform code stays in the
  host. After changing a `.kin` file, regenerate `gen/` and commit it with the
  source.
- A change to a public API is recorded with `bb api-diff --write` and described
  in the docs; a generated file is changed only through its generator.
- [docs/releasing.md](docs/releasing.md) is the release runbook.

Report security problems privately, as [SECURITY.md](SECURITY.md) says.
