# Third-party notices

The bundled fonts are unmodified upstream files. Exact versions, source commits,
download URLs, SHA-256, lengths and CRC32 are pinned in [release/fonts.edn](release/fonts.edn).

- **Croscore archive release 1.23: Arimo/Tinos 1.23, Cousine 1.21**, regular, bold, italic and bold italic.
  Copyright 2010 Google Inc. All Rights Reserved. Apache-2.0.
  [Licence](release/licenses/Croscore-LICENSE.txt), [notice](release/licenses/Croscore-NOTICE.txt).
- **Noto Sans Symbols 2 2.003**, regular. Copyright 2017 Google Inc.
  OFL-1.1. [Licence](release/licenses/NotoSansSymbols2-OFL.txt),
  [notice](release/licenses/NotoSansSymbols2-NOTICE.txt).
- **STIX Two Math 2.13**, regular, release v2.13b171. OFL-1.1.
  [Licence](release/licenses/STIXTwoMath-OFL.txt),
  [authors](release/licenses/STIXTwoMath-AUTHORS.txt),
  [trademarks](release/licenses/STIXTwoMath-TRADEMARKS.txt).

The built-in Thai line-breaking dictionary (`kin/segthai.kin`, generated from
test/segment/thaidict.txt) is ICU's `thaidict.txt` (release-76-1, unmodified
word list): Copyright (C) 2016 and later Unicode, Inc. and others; Copyright
(c) 2006-2015 International Business Machines Corporation, Apple Inc., and
others. Unicode License V3. [Licence](release/licenses/ICU-LICENSE.txt).
No package carries ICU's Lao, Khmer or Burmese word lists (test/segment/); the
resource packs that do (`segmentation-lo`, `segmentation-km`,
`segmentation-my`, `southeast-asia`) carry ICU's LICENSE as their notice entry:
the Unicode License V3, with the BSD-2-Clause terms of the Lao list (Brian
Eugene Wilson, Robert Martin Campbell) and the BSD-3-Clause terms of the
Burmese list (LeRoy Benjamin Sharon), which each file's header repeats.

Data compiled into every engine (D1533 listed what had been missing here):

- **sRGB2014.icc**, International Color Consortium, unmodified (the sRGB output
  intent, `kin/profilewords.kin`); it may be copied, distributed and embedded
  without restriction (an altered version must not carry its identification).
  [Terms](release/licenses/sRGB2014-ICC.txt).
- **Brotli static dictionary** (RFC 7932, `kin/brotlidict*.kin`, for WOFF2
  fonts): Copyright (c) 2009, 2010, 2013-2016 by the Brotli Authors. MIT.
  [Licence](release/licenses/Brotli-LICENSE.txt).
- **MathML Core operator dictionary** (`kin/mathoperators.kin`): Copyright ©
  2025 World Wide Web Consortium. W3C Document License (2023).
  [Licence](release/licenses/MathML-Core-W3C-LICENSE.txt).
- **Unicode Character Database and UTS #46 data** (line breaking, bidi classes,
  scripts, normalization, IDNA mapping tables generated into `kin/`):
  Copyright © Unicode, Inc. Unicode License V3, the text in
  [ICU-LICENSE.txt](release/licenses/ICU-LICENSE.txt).
- Tables generated from specifications: HTML's named character references and
  its rendering-section user-agent style sheet (WHATWG HTML Living Standard,
  © WHATWG, CC BY 4.0), the CSS Writing Modes mapping table and the media
  feature list from w3c/webref (W3C), and property data from mdn/data (CC0).

Linked into the nome CLI by its default `vello` and `vello-gpu` features
(VT-107, the Vello raster backends, `--raster-backend auto|vello-cpu|vello-gpu`;
host/raster-vello; not in the library, the SDKs or the Wasm build; a CLI
built with `--no-default-features` has none of them):

- **vello_cpu, vello_gpu, vello_gpu_shaders and vello_common 0.5.0**, **peniko
  0.6.1**, **kurbo 0.13.2**, **color 0.3.3**, **fearless_simd 1.4.0**: the
  Linebender developers. Apache-2.0 OR MIT.
- **skrifa 0.50.0**, **read-fonts 0.47.0**, **font-types 0.12.7**: the Fontations
  developers (Google). Apache-2.0 OR MIT.
- **wgpu, wgpu-core, wgpu-hal, wgpu-types and naga 30.0.2**: the gfx-rs developers.
  Apache-2.0 OR MIT.
- Their dependencies, by the crates' own licence fields: most MIT OR Apache-2.0
  (ash, gpu-allocator, rayon, crossbeam, hashbrown, smallvec, parking_lot,
  half, the windows and wasm-bindgen crates and others); MIT (objc2,
  block2, libm, ordered-float, derive_more and others); Apache-2.0
  (codespan-reporting, spirv, gl_generator, khronos_api); Zlib OR Apache-2.0
  OR MIT (bytemuck, the objc2 framework crates); Zlib (foldhash, slotmap);
  ISC (libloading); Unicode-3.0 (yoke, zerofrom); Unlicense OR MIT (memchr,
  aho-corasick). `cargo metadata` in the staged CLI lists each one.

These notices cover the production font bundle; historical test-fixture licences
and provenance remain alongside their fixtures under test/.

<!-- release-font-inventory -->

Production font inventory (unmodified; source pins in release/fonts.edn):

| File | Version | Licence | SHA-256 |
|---|---|---|---|
| Tinos-Regular.ttf | Version 1.23 | Apache-2.0 | `5b8031323becc9b8392735e58cd308655001e986c51bd54f7a05299315a370a8` |
| Tinos-Bold.ttf | Version 1.23 | Apache-2.0 | `4d5f48f1ef28dc7286ee95d1f31861bf181b3f8d68a9da14f30ae5247b033724` |
| Tinos-Italic.ttf | Version 1.23 | Apache-2.0 | `cb139a09623cf4a532338bb04ff32d1c051d1a0e4cd57ad1a15d1d53d3e1c5eb` |
| Tinos-BoldItalic.ttf | Version 1.23 | Apache-2.0 | `b585e0b298a9b3eb74b917faba3bcaed274c6d279644d62185b5244677332437` |
| Arimo-Regular.ttf | Version 1.23 | Apache-2.0 | `bdec4d03fe0aa500b72471a8eaaba4358d2de6a1deae7db5951c7029e3388fb1` |
| Arimo-Bold.ttf | Version 1.23 | Apache-2.0 | `ebc656920c570fe760a1154e1837ce19d153557ea078f1b29fd6ae2844f6d9b6` |
| Arimo-Italic.ttf | Version 1.23 | Apache-2.0 | `6d50108fdd6329478c803578ba525b1be85a693c7bbbd8bd24e927502f1a4345` |
| Arimo-BoldItalic.ttf | Version 1.23 | Apache-2.0 | `5a9fcdd8d635bee2c3d59dd90647068caa4db37bfb55e75bef52c69e2b9d699a` |
| Cousine-Regular.ttf | Version 1.21 | Apache-2.0 | `d7cdc18821d634f72e9a7d0532fa8c5899b320e9e48aef580075b1d18b24e231` |
| Cousine-Bold.ttf | Version 1.21 | Apache-2.0 | `7d5136d58858a72b2453b4012d1ad0417407011d73edf5df949807ca06ec78ef` |
| Cousine-Italic.ttf | Version 1.21 | Apache-2.0 | `a19997a9149e011acca36db46cbc57663533f8f42aa45d187ae1f3aef4f0120b` |
| Cousine-BoldItalic.ttf | Version 1.21 | Apache-2.0 | `b86bdfe280eedd59ab3623bf29be906a400120a66ba435dd29adb4dfb44869cb` |
| STIXTwoMath-Regular.ttf | Version 2.13 b171 | OFL-1.1 | `49b22767985171bce579307b21d98f4d35012fa39e316acc4ffcab8644dfb69b` |
| NotoSansSymbols2-Regular.ttf | Version 2.003 | OFL-1.1 | `630846d528dbe4c4981370a4d0a9475a1fd1491a129bb411f8e157cdb5de13c6` |
