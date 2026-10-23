# WebP decoder vectors

The format references were checked on 2026-10-23:

* [WebP RIFF container](https://developers.google.com/speed/webp/docs/riff_container)
* [WebP lossless bitstream](https://developers.google.com/speed/webp/docs/webp_lossless_bitstream_specification)
* [RFC 6386](https://www.rfc-editor.org/rfc/rfc6386)

`generate.py --go-image /path/to/golang.org/x/image@v0.18.0` explicitly
regenerates the corpus using **libwebp 1.6.0**. A gate never regenerates a vector.
The 69 encoded images and four independent animation canvases have SHA-256s
in `sha256.json`. Explicit regeneration reproduced all 73 byte for byte.

Original synthetic pixels exercise one-pixel images, odd dimensions, two/four/
sixteen/256-color palettes, transparent RGB, gradients, repeating regions, cache
references and encoder methods 0 and 6. Lossy quality settings are 0, 80 and 100.
Eight independently assembled ALPH containers cross all four filters with raw
and VP8L compression; the green plane supplies the compressed alpha residuals.

The `*-ref-*` images come unmodified from Go's `golang.org/x/image v0.18.0`
BSD corpus. They include the four palette widths, photographs, and distinct
VP8 simple/normal/disabled loop filters. `LICENSE.go-image` covers the derived
Go Authors algorithms and corpus; `LICENSE.libwebp` covers the reference
library and its YUV conversion formula. The kin decoder is a source port,
not a call to either native library. No new native host code is used.

`bb webp` compares **every straight RGBA sample**, including invisible RGB.
Lossless and ALPH are exact. VP8 is also exact against libwebp's explicitly
selected **`dwebp -nofancy`** mode: nearest 4:2:0 chroma samples and the reference
six-fractional-bit BT.601 conversion. This is a deliberate reconstruction
policy; the default fancy chroma upsampler gives different RGB samples near
chroma edges. No numerical tolerance or transparent-color exclusion is used.

Four animation canvases are produced by libwebp's independent
`WebPAnimDecoderGetNext`, in straight `MODE_RGBA`. They cross full/offset first
frames and blend flags with a nontrivial ANIM background hint. Following the
reference decoder, nome initially clears the canvas to transparent and copies
the first frame at its doubled ANMF offset. The background hint is recorded in
metadata but does not alter those samples. Later frames, duration, looping and
disposal do not affect printed output. The corpus's first frames last 60 seconds
so Chrome print capture observes the same frame.

Additional controls reject truncated containers and excessive canvases, accept
unknown padded chunks, and ignore reserved VP8X/ALPH fields as the specification
requires. `bb webp-proof` renders every image into a single atlas in all four
hosts, compares PDF bytes, runs qpdf, and compares decoded RGB/SMask planes
against the same independent reference samples. `bb webp --measure` records
11 rotated wall/CPU samples after a warmup.
