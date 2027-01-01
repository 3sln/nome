## 0.0.0-dev

- First release: render HTML to PDF bytes over the nome C library (`renderPdf`, `Nome`), settings, limits, style sheets, a file root and resource packs; refusals are `NomeException`s. Desktop targets: Linux x86_64 and arm64, macOS arm64 and x86_64, Windows x86_64.
- Scenes and frame sequences (VT5): `Nome.scene`, `Scene.diagnostics`, `Scene.size`, `Scene.frames` and `Scene.encode` through an `Encoder` (your own, or `Encoder.builtin('gif' | 'apng' | 'png')`); an encoder failure is the `NomeException` `encoder-failed`. `NomeConfig.threads` sets the stock pool's worker count.
- The MediaDecoder port (VT6): `NomeConfig.mediaDecoder` with your own `MediaDecoder`/`MediaSession` (`MediaInfo`, `MediaRequest`, `MediaFrame`); a throw is the `NomeException` `media-decoder-failed`, and `Scene.close` closes the scene's media sessions.
- The audio plan (VT7): `StreamInfo.audio` (an `AudioPlan`: the plan's canonical JSON and each source's bytes) reaches an `Encoder` whose `EncoderCapabilities.audio` is true, `Scene.audio(Sequence)` answers the same plan, and an encoder without audio gets `vt-audio-dropped` once a scene when the sequence has sound.
