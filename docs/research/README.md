# Research notes

Durable write-ups of read-only spikes: what was found, what was decided and
why. The ROADMAP holds the live plan and the decisions log; these notes hold
the reasoning and the sources a decision row has no room for.

- [host-to-kin.md](host-to-kin.md) — the host-layer survey behind track HK
  (D1033): four ~42k-line hand copies, what can move into kin, the enablers,
  progress.
- [stylo-cascade.md](stylo-cascade.md) — should nome adopt Stylo's parallel
  style system? No, not yet: single-threaded matching wins first. The plan
  behind track CP, and its measurement (D1056): the cascade is 1-7% of a
  book's time, so CP stopped after S0.
- [scaling.md](scaling.md) — how nome's time grows with the document (track
  CP from D1057): each super-linear stage, its fix and the curve after it.
- [fixpoint.md](fixpoint.md) — why the projection loop's rounds grow with a
  book and why some documents never settle (D1066): chapters were one flow
  (break propagation unwired), and a paragraph's bands can depend on its own
  page break. The rule that ends a band cycle, and the steps after it.
- [path-to-10x.md](path-to-10x.md) — is ~10x Chrome per CPU-second
  reachable? Not on books (NO-GO): kin's codegen costs ~1.2x, the rest is work
  (a `Tm` per glyph, a 116-slot text table with 57 distinct answers, 4 cascade
  passes); a lean nome is ~2x Chrome on books, and is already ~10x on short
  documents. Also the two quadratic loops behind the 192-chapter slowdown.

- [Variables in shorthands](variables-shorthands.md): pending longhands, computed-time validation and Chrome observations (D1167).

- [Modern colors](modern-colors.md): fixed-point sRGB paint conversion, local-MINDE gamut mapping and independent numeric/Chrome references (D1168).

- [HTML shadows](css-shadows.md): outer/inset geometry, native sharp paths, bounded Gaussian SMask lowering, Chrome observations and four-host validation (D1174).

- [HTML text shadows](css-text-shadows.md): native glyph copies, bounded shared blur, original Chrome text/ink observations and D1175 validation.

- [HTML outlines](css-outlines.md) — D1176 native phase, snapping, shorthand and browser policies.

- [Percentage layout math](css-layout-math.md) — D1179 actual layout bases, cyclic flex gaps, closed percentage programs and Chrome observations.

- [Named counter styles](css-counter-rules.md) — D1180 production registry, descriptor inheritance, scoped names, cycles and original Chrome observations.
