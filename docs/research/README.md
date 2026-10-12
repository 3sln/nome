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
