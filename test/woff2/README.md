# WOFF 2.0 conformance inputs

`kin/scripts/woff2font.py` generates these fixtures from the bundled OFL fonts
in `test/fonts` and `test/cff`. Requires Google `woff2_compress` 1.0.2 and
fontTools (4.60.2 or later) with Brotli. `sources.json` records source SHA-256s,
encoder and transforms. `collection-sources.json` pins the two TTC inputs.
The two derived `.ttf` inputs adjust only hmtx sidebearings to force transform
flags 1 and 3; recipes and parent hashes are in `sources.json`.

The corpus includes normal and vertical TrueType, Arabic, STIX Math, CFF,
null transforms, hmtx with transformed and raw glyf, all three legal hmtx
flag combinations, metadata/private blocks, and a two-member collection.
Google's encoder receives a TTCollection saved by fontTools for the TTC case.
Its tables can be shared in WOFF2; reconstructed TTC data need not share storage.

`bb woff2` uses a separate sfnt reader in its test harness. It compares all
non-transformed tables byte for byte, including raw glyf/loca. `head` excludes
the checksumAdjustment and allows the encoder's required flags bit 11. DSIG
is removed by encoders. Transformed glyphs compare endpoints, absolute points,
on/off-curve and overlap flags, instructions, component records and bounds.
Table checksums and the whole single-font checksum are checked independently.

`woff2.html` is the W3C Recommendation of 8 August 2024; its copyright and
permissive document license are linked within the document.
