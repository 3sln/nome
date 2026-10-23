# Brotli corpus

Official google/brotli `tests/testdata`, commit `2e2bcf17ae7115d84ef6588d9a3651cc987d73e7` (MIT, see LICENSE).
All compressed streams and their expected outputs; unpaired encoder inputs are omitted.
The `.compressed.NN` variants decode to the same file as `.compressed`.
SHA256SUMS pins the vendored bytes. RFC 7932 defines the format but supplies no
standalone compressed test vectors; its empty/uncompressed encodings and all
121 dictionary transforms are exercised separately by the gate.
