# Fonts

Bundled, not resolved from the system, and TESTING.md says why: Chromium
resolves fonts through the platform and nome through its own font set closure,
so if the two pick different faces **every glyph differs and the diff is
meaningless** — in a way that looks like a real failure. The same argument
applies to the four-language identity gate: four targets can only be compared
on one answer if they are reading one font.

## LiberationSansBold.ttf

SIL Open Font License 1.1, which permits redistribution — which is the whole
reason it is here rather than one of the system faces, all of which are
proprietary.

Chosen because it carries what the shaping spike needs and little else:

* a `cmap` format 4 for codepoint → glyph (`A`=36, `V`=57, `f`=73, `i`=76);
* real `GPOS` kerning — `AV` advances 1479 unkerned and 1327 kerned, so a
  parser that silently reads no pairs is caught by 152 units rather than by
  looking right;
* `GSUB`, though **not** an `fi` ligature — `f i` stays two glyphs with `liga`
  on. P1.3c needs either another font or another feature, and finding that out
  now is cheaper than assuming it.

`hb-shape` (14.3.1 here) is the oracle for all of the above.
