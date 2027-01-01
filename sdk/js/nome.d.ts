// nome's TypeScript surface -- P7.4.
//
// A DECLARATION FILE AND NOT A SECOND IMPLEMENTATION, which is the only way to have
// a typed SDK here without a build step: `sdk/js/nome.mjs` is the module a browser
// and node both load unchanged, and this says what its shapes are. A `.ts` source
// compiled to `.js` would make the shipped artifact a BUILD OUTPUT, and every other
// arm in this repository ships the file a human wrote.
//
// AND THE NAMES ARE SPEC §8.1's, in TypeScript's spelling -- the same correspondence
// the Java and C# ports made, one language further out.

/** The package's version, `version.edn`'s as the package was stamped (D1536). */
export const version: string;

/** Load the module and answer a handle to it. */
export function load(wasmPath: string, options?: LoadOptions): Promise<Nome>;

/**
 * `fixedEntropy` fixes the random source an encrypted PDF's key, salts and IVs
 * come from, as a native config's fixed entropy does -- for tests only. Without it
 * the SDK supplies `crypto.getRandomValues` bytes before each emission.
 *
 * `threads` (PP0 D1472, D1498) is how many threads a render's independent
 * units run on, the calling thread among them. Above 1 it loads THE THREADED
 * MODULE (`wasm32-wasip1-threads`): one shared memory, a pool Worker a thread,
 * started once by `load` and parked between renders. `threadsModule` is its
 * bytes or a compiled module (`load` reads `nome-threads.wasm` beside
 * `nome.wasm`). It needs SharedArrayBuffer -- in a browser, a cross-origin
 * isolated page (`Cross-Origin-Opener-Policy: same-origin`,
 * `Cross-Origin-Embedder-Policy: require-corp`) and a Worker to load nome in,
 * because the main thread may not block. Where it cannot run, the serial
 * module is loaded and `Nome.threadsFallback` says why. The bytes are the same
 * at any thread count.
 */
export interface LoadOptions {
  fixedEntropy?: bigint | number | string;
  threads?: number;
  threadsModule?: BufferSource | WebAssembly.Module;
}

/** Opt-in stock resolvers, registered with Config.resolver. Timeouts are ms. */
export interface StockResolver { readonly stock: "files" | "http"; }
export function files(root: string, options?: {extensions?: string[]}): StockResolver;
export function http(options?: {
  allowHosts?: string[]; maxBytes?: number; timeout?: number;
  maxRedirects?: number; denyPrivateAddrs?: boolean;
}): StockResolver;
export interface Resolution { kind: 0 | 1 | 2 | 3; bytes?: Uint8Array; message?: string; }


/** The module from bytes already in hand -- a browser fetches its own. */
export function loadFrom(bytes: BufferSource, options?: LoadOptions): Promise<Nome>;

/**
 * An error carrying nome's own wording for a named failure -- a breached limit (SPEC
 * §5.5) or a refused document (SPEC §2.0.1).
 *
 * `fatal` means the module instance TRAPPED and cannot be called again. That is the
 * truth of this build rather than a limitation the SDK papers over: a panic in
 * `wasm32-unknown-unknown` is an abort. An embedder that wants to carry on loads
 * another module.
 */
export interface NomeError extends Error {
  fatal?: boolean;
  /**
   * One of the six words every SDK uses (D1484): `limit`, `refused`, `tree`,
   * `config`, `executor` or `internal` (a bug in nome). Set on every error the
   * SDK throws (D1535): a module's trap, a refusal the module answers (a
   * registration, a tree), and the SDK's own checks of an argument or a
   * handle, which are `config` as the native SDKs' setters' are.
   */
  kind?: "limit" | "refused" | "tree" | "config" | "executor" | "internal";
  /**
   * The diagnostic's name (`pixels-total`, `pdf-ua-title`), or "" for one with
   * none -- what the other SDKs call the error's name; JavaScript's `name` is the
   * constructor's.
   */
  code?: string;
  /**
   * On a threaded instance's `threads-stopped` (kind `refused`, fatal): what
   * the pool Worker that trapped outside a unit said -- its trap and stack,
   * its thread and the memory's size (D1773). Absent on every other error.
   */
  workerTrap?: string;
}

/** An instantiated module. One instance holds many configs, engines and documents. */
export declare class Nome {
  /** Whether this module has trapped. A trapped instance cannot be called again. */
  readonly dead: boolean;
  /** How many threads a render's units run on: 1 is the serial module (D1498). */
  readonly threads: number;
  /** Why a request for threads loaded the serial module, or null. */
  readonly threadsFallback: string | null;
  /** Ends a threaded instance's pool Workers; the instance is then finished. Nothing on the serial module. */
  terminate(): void;
  /** An engine with the defaults, including the user-agent sheet. */
  engine(): Engine;
  /** A config to configure, then `build()`. */
  config(): Config;
  /** A document's DOM to build node by node (D1467); `xml` makes an XML document. */
  tree(xml?: boolean): TreeBuilder;
  /** An exact scene time from its text (`2.5s`, `1001/24000s`, `00:01:02.5`); a bad one throws `vt-time`. */
  time(text: string): Time;
  /** Frame `index`'s start time at the rate `fps` (`30`, `30000/1001`). */
  frameTime(index: number, fps: string | number): Time;
  /** One of nome's kin encoders (VT5): `gif`, `apng` or `png` (a PNG a sequence frame). */
  builtinEncoder(name: "gif" | "apng" | "png"): Encoder;
}

/** A frame sequence (VT5): `range` `A..B` (either end optional; empty is the whole scene), `fps` (empty: the timeline's, else 30). */
export interface Sequence {
  range?: string;
  fps?: string | number;
}

/** A frame format record (VT-55): `rgba8` (premultiplied) or `rgba8-straight`. */
export interface FrameFormat {
  name: string; layout: string; sample: string; depth: number; alpha: string;
  primaries: string; transfer: string; referenceWhite: number; peak: number;
}

/**
 * A sequence's sound (VT7, SPEC-VT 4); nome mixes none of it. The plan's
 * canonical JSON, parsed (the same on every host). Times are exact text
 * (`"1.5s"`); `at`, `length`, `from` and `to` are sample indices at `rate`.
 * A `muted` segment is silent: in the plan for editors, played by no mixer.
 */
export interface AudioPlan {
  /** The plan's canonical JSON text, as `plan.json` on every host (not enumerable). */
  readonly json: string;
  "nome-audio": number;
  rate: number; channels: number; layout: string;
  start: string; duration: string; samples: number;
  /** Each source the segments play; `blob` is its bytes when the encoder takes audio (`capabilities.audio`), else absent. */
  sources: { source: number; url: string; file: string; blob?: Uint8Array }[];
  segments: {
    element: number; tag: "video" | "audio"; id: string; source: number; muted: boolean;
    start: string; end: string; in: string; out: string; rate: string; gain: string;
    at: number; length: number; from: number; to: number;
  }[];
}

/** What an encoder is opened with. `audio` is the sequence's audio plan (VT7). */
export interface StreamInfo {
  width: number; height: number; fps: string; start: Time; duration: Time;
  frames: number; pictures: number; dpi: number; format: FrameFormat; audio: AudioPlan;
}

/** One picture of a sequence: frames `index` .. `index + span - 1`; `damage` the regions changed since the previous picture ([x0, y0, x1, y1] each), or null when unknown. */
export interface Picture {
  index: number; span: number; time: Time; width: number; height: number;
  pixels: Uint8Array; damage: [number, number, number, number][] | null;
}

/** One encoding stream. */
export interface EncoderSession {
  frame(p: Picture): void | Promise<void>;
  finish(): number | Promise<number>;
  notice?(sentence: string): void | Promise<void>;
}

/** The Encoder port (VT5): makes a file of a frame sequence. */
export interface Encoder {
  name: string;
  /** `audio`: whether it takes audio (false: a scene with sound adds `vt-audio-dropped`, once, and `info.audio.sources` carry no `blob`). */
  capabilities: { formats: string[]; alpha: boolean; audio?: boolean };
  open(info: StreamInfo, write: (bytes: Uint8Array) => void | Promise<void>): EncoderSession | Promise<EncoderSession>;
}

/** An exact scene time (VT-21), kept as its canonical text. */
export declare class Time {
  readonly text: string;
  toString(): string;
  toJSON(): string;
}

/** A scene time: a Time, or its text. */
export type TimeLike = Time | string;

/**
 * VT6: what a decoder knows of a source once it is open. `duration` exact
 * (null or absent when unknown); `width` x `height` its natural size (0 with
 * no video); `fps` `N/D` or ""; `primaries` and `transfer` "" for sRGB.
 */
export interface MediaInfo {
  duration?: TimeLike | null;
  width: number;
  height: number;
  fps?: string;
  hasAudio?: boolean;
  primaries?: string;
  transfer?: string;
}

/** VT6: the picture at media time `time`, drawn at about `width` x `height`; `format` is a hint. */
export interface MediaRequest {
  time: Time;
  width: number;
  height: number;
  format: "rgba8";
}

/**
 * VT6: a decoder's answer: `width` x `height` pixels in `format` (`rgba8`,
 * premultiplied, the default, or `rgba8-straight`), rows top to bottom, at
 * presentation time `time`. `pixels` null is an absent frame (the poster).
 */
export interface MediaFrame {
  time: TimeLike;
  width: number;
  height: number;
  format?: "" | "rgba8" | "rgba8-straight";
  pixels: Uint8Array | Uint8ClampedArray | ArrayBuffer | null;
}

/** VT6: one open source; nome serialises a session's calls. */
export interface MediaSession {
  info: MediaInfo | (() => MediaInfo | Promise<MediaInfo>);
  frame(req: MediaRequest): MediaFrame | Promise<MediaFrame>;
  close?(): void | Promise<void>;
}

/**
 * VT6: the MediaDecoder port. `open` is given the bytes the engine's
 * resolvers loaded for the element's `src`. An error from any call is
 * `media-decoder-failed` (kind refused); the scene stays usable.
 */
export interface MediaDecoder {
  name: string;
  /** Words (`video`, `audio-probe`); unknown ones are ignored. */
  capabilities: string[];
  open(blob: Uint8Array, url: string): MediaSession | Promise<MediaSession>;
}

/** One timeline diagnostic (SPEC-VT). */
export interface SceneDiagnostic {
  name: string;
  severity: "error" | "warning" | "info";
  message: string;
  /** The cue's `id`, or "" when the diagnostic is not a cue's. */
  cue: string;
  /** A JSON pointer into the timeline (`/cues/2/template`), or "". */
  pointer: string;
  line: number;
  col: number;
}

/** A frame of a batch, and the indices in the requested times it answers. */
export interface SceneFrame {
  frame: Uint8Array;
  indices: number[];
}

/**
 * A document and its timeline (SPEC-VT). Errors throw with `kind` and `code`
 * and leave the instance usable. One batch renders at a time.
 */
export declare class Scene {
  /** Every timeline diagnostic, errors first in file order; after a frame overflows its page, `vt-frame-overflow`. */
  diagnostics(): SceneDiagnostic[];
  /** The authored size in CSS px. */
  size(): { width: number; height: number };
  /** The timeline in canonical form; refuses a timeline with errors. */
  canonical(): string;
  /**
   * The frames at `times` (any order, repeats allowed) under one settings
   * record (`output-format`, `output-scale`, `raster-dpi`, ...): each distinct
   * frame once, the first time first and the rest in time order. Leaving the
   * loop or aborting `signal` cancels the rest; the scene keeps its live state
   * for the next batch.
   */
  frames(times: Iterable<TimeLike>, settings?: Record<string, string | number>,
         options?: { signal?: AbortSignal }): AsyncGenerator<SceneFrame, void, undefined>;
  /** `frames` as a callback per requested index; answering true cancels the rest. */
  renderFrames(times: Iterable<TimeLike>, settings: Record<string, string | number> | undefined,
               each: (index: number, frame: Uint8Array) => boolean | void | Promise<boolean | void>,
               options?: { signal?: AbortSignal }): Promise<void>;
  /** Frame `at`: page 1 of the state at `at` on the frame medium. */
  renderFrame(at: TimeLike, settings?: Record<string, string | number>): Promise<Uint8Array>;
  /** The frame sequence `seq` as pictures, each drawn as the next frame of one chain (VT5). */
  sequence(seq?: Sequence, settings?: Record<string, string | number>,
           options?: { signal?: AbortSignal; formats?: string[] }): AsyncGenerator<Picture, void, undefined>;
  /**
   * VT7: the audio plan of `seq` with every source's bytes fetched through the
   * engine's resolvers (`sources[i].blob`); what an encoder that takes audio
   * is opened with. A source that does not load is left out, with `vt-media-load`.
   */
  audio(seq?: Sequence, settings?: Record<string, string | number>): Promise<AudioPlan>;
  /** Renders `seq` through `encoder` into `write`; resolves to the bytes written. */
  encode(seq: Sequence, settings: Record<string, string | number> | undefined, encoder: Encoder,
         write: (bytes: Uint8Array) => void | Promise<void>, options?: { signal?: AbortSignal }): Promise<number>;
  /**
   * VT6: closes the scene's media sessions; the scene renders again after it,
   * opening them anew. A failing session close is `media-decoder-failed`.
   */
  close(): Promise<void>;
  /** Releases the scene's handle (closing its media sessions); the scene cannot be used afterwards. */
  drop(): void;
}

/**
 * What an engine is built with: its settings and limits are in force for its own
 * calls only (D1495). Callback functions stay in the SDK, which drives the
 * asynchronous expansion and resource protocols.
 */
/** Page-area geometry in LayoutUnits (1/64 CSS px). */
/**
 * One document's DOM, built node by node (D1467). Nodes are numbers, made
 * detached and attached once with `append`; namespaces are URIs ("" is none).
 * An XML document compares names exactly in selectors and is never in quirks
 * mode. A refusal throws.
 */
export declare class TreeBuilder {
  static readonly HTML: string;
  static readonly SVG: string;
  static readonly MATHML: string;
  static readonly XLINK: string;
  static readonly XML: string;
  static readonly XMLNS: string;
  readonly xml: boolean;
  readonly document: number;
  element(namespace: string, name: string): number;
  attr(el: number, namespace: string, name: string, value: string): void;
  text(data: string): number;
  comment(data: string): number;
  processingInstruction(target: string, data: string): number;
  doctype(name: string, publicId?: string, systemId?: string): number;
  append(parent: number, child: number): void;
}

export declare class Medium {
  constructor(inline: number, firstRoom: number, nextRoom: number, mode?: number, dir?: number);
  readonly inline: number;
  readonly firstRoom: number;
  readonly nextRoom: number;
  readonly mode: number;
  readonly dir: number;
}

/** The pixel format a raster unit is drawn in. */
export interface RasterFrameFormat {
  sample: "u8" | "u16" | "f16";
  alpha: "premultiplied" | "straight";
  primaries: "srgb" | "display-p3" | "rec2020";
  transfer: "srgb" | "bt709" | "pq" | "hlg" | "linear";
  /** Nits where CSS white sits (203). */
  referenceWhite: number;
  compositing: "srgb" | "linear";
}

/** A device-pixel rectangle: x0, y0 inside; x1, y1 past. */
export interface RasterRect { x0: number; y0: number; x1: number; y1: number; }

/** One unit to draw (docs/raster-backend.md). */
export interface RasterUnit {
  kind: "png-page" | "filter-island" | "backdrop-island" | "svg-filter-island" | "conic-island" | "filter-primitive";
  /** The page, or -1. */
  index: number;
  width: number;
  height: number;
  dpi: number;
  format: RasterFrameFormat;
  /** Ids of a frame of a sequence; 0n outside one. */
  surface: bigint;
  frame: bigint;
  /** With a hint, `dst` already holds frame `previous`; only `regions` need drawing. */
  damage: { previous: bigint; regions: RasterRect[] } | null;
  /** The raster tape v3 stream. */
  tape: Uint8Array;
}

/** A resource a unit names by id. */
export interface RasterResource {
  id: bigint;
  kind: "font" | "image" | "picture" | "gradient" | "empty";
  width: number;
  height: number;
  flags: number;
  data: Uint8Array;
}

/** A backend's state for one render or scene; every call is synchronous. */
export interface RasterSession {
  /** Gives the session a resource; each id is defined once. */
  define(resource: RasterResource): void;
  /** Draws `unit` into `dst` (width * height * 4 samples in its format; a view into nome's memory, valid for the call). */
  render(unit: RasterUnit, dst: Uint8Array): void;
  /** One sentence a unit: which rasteriser drew it, and why. */
  notice?(sentence: string): void;
  close?(): void;
}

/** A raster backend: makes the sessions that draw raster units. */
export interface RasterBackend {
  name: string;
  /** Raster tape words; an unknown word is ignored. */
  capabilities: readonly string[];
  /** Calls all run on the instantiating thread, so this only has to be a valid word. */
  concurrency?: "concurrent" | "serial";
  open(): RasterSession;
}

export declare class Config {
  /** Installs a renderer on the calling JS realm; null restores the built-in. */
  rasterBackend(backend: RasterBackend | null): this;
  /** VT6: the decoder scenes' `<video>` and `<audio>` are opened with; null (the default) is none. */
  mediaDecoder(decoder: MediaDecoder | null): this;
  setting(name: string, value: string): this;
  /** The press's ICC profile (B13): PDF/X's output intent and the CMYK sRGB converts to. */
  outputIntent(profile: Uint8Array): this;
  /** A file the PDF carries (D1300); see docs/settings.md. */
  attach(name: string, data: Uint8Array | string, options?: { mime?: string; relationship?: string; description?: string; modified?: string }): this;
  /** Bound names: rounds, depth, nodes, bytes, pages, resource, expansions,
   * pixels, pixels-total, fetches, tree-depth, import-depth, stage-ms,
   * entities, work (D1620: the layout work budget), generated-bytes (D1698:
   * what generators answer), frames and frame-window-bytes (VT5: a
   * sequence's frame count and the bytes of frames in flight). */
  limit(name: string, value: number): this;
  /** An extra sheet at an origin: 0 user-agent, 1 user, 2 author (SPEC §3.1). */
  sheet(css: string, origin: number): this;
  /**
   * An expander for a tag. THE FUNCTION MAY BE `async` -- which is why this binding
   * exists: SPEC §2.0.3's context operations are asynchronous in every language an
   * embedder is likely to use, and JavaScript cannot block on a promise.
   *
   * The token is a version (SPEC §2.0.1) and its ABSENCE is not an empty one: a
   * document recorded under `expander(t, f)` is stale under `expander(t, f, "")`.
   */
  expander(tag: string,
           f: (ctx: ExpandContext) => Answer | Promise<Answer>,
           token?: string): this;
  /**
   * A GENERATOR for a tag (BG3b, SPEC §2.0.5): a data-driven expander. `open`
   * (may be async) answers the element's frame -- the `head` and `tail` of its
   * shadow root -- and its `rows`, an iterator or async iterator whose
   * `next(want)` answers chunks of complete rows (`want` a hint: about one and
   * a half pages of rows). Its `close()` (else `return()`) runs exactly once,
   * on every path. An error from `open`, `next` or close is `generator-failed`
   * (kind refused) naming the tag and the place, the error as its `cause`.
   */
  generator(tag: string,
            open: (ctx: ExpandContext) => GeneratorFrame | Promise<GeneratorFrame>,
            options?: GeneratorOptions): this;
  /** What a relative URL in a sheet resolves against. */
  baseURL(url: string): this;
  /**
   * A resolver for a scheme (SPEC §5.3). THE FUNCTION MAY BE `async`, and here that
   * is not a convenience: a resolver is called synchronously from inside the resolve
   * phase, so this binding cannot have one in the ordinary sense. What the module
   * gets is a resolver that answers out of what this side has fetched and says NOT
   * YET otherwise (SPEC §5.3 rule 8); `Engine.resolve` is the loop between rounds.
   *
   * Handed a resolved absolute URL; answers the bytes, or `null` for "there is
   * nothing there" -- which is FINAL, where "not yet" is not.
   */
  resolver(scheme: string,
           f: StockResolver | ((url: string) => Uint8Array | null | Resolution
              | Promise<Uint8Array | null | Resolution>)): this;
  /**
   * The expansion provider (SPEC §2.0.2) -- where an expander gets something it does
   * not own. `acquire` MAY be `async`. One per config; a second call replaces the
   * first.
   *
   * WHAT NOME KEEPS IS THE LIFECYCLE AND NOT THE THINGS: the engine releases every
   * acquisition when the run ends, newest first, including when the run ends in an
   * error, so the order lives in the module and the values stay on this side.
   */
  provider(p: Provider): this;
  /**
   * An optional font pack (SPEC 5.3): `arabic`, `hebrew`, `devanagari`, `bengali`,
   * `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc`. Its family joins the
   * `nome-font:` catalogue now and its bytes load once per process when a
   * `font-family` list first reaches it, from `source` or by default from the
   * `@3sln/nome-fonts-<pack>` package. Absent bytes leave text falling back as
   * without the call; bytes that are not the pinned face are refused.
   */
  fontPack(pack: "arabic" | "hebrew" | "devanagari" | "bengali" | "thai" | "cjk-jp" | "cjk-kr" | "cjk-sc" | "cjk-tc",
           source?: Uint8Array | URL | string | (() => Uint8Array | URL | string | Promise<Uint8Array | URL | string>)): this;
  /**
   * A hyphenation dictionary for a BCP 47 language tag (B15; SPEC 5.3), from its
   * bytes in an open format: `tex` (hyph-utf8 `.tex`), `pat` (hyph-utf8
   * `.pat.txt`; words without digits are exceptions) or `dic`
   * (LibreOffice/Hunspell `.dic`). It answers for its tag and every tag it is a
   * prefix of, the longest registered match winning, and outranks the built-in
   * dictionary. Throws, with the reason, for what nome's trie cannot hold; the
   * config is then unchanged. Nothing is fetched.
   */
  hyphenation(tag: string, format: "tex" | "pat" | "dic", dictionary: Uint8Array | string): this;
  /**
   * A segmentation dictionary for a BCP 47 language tag (B14/B15; SPEC 5.3):
   * ICU's word list (`icu`: `laodict.txt`, `khmerdict.txt`, `burmesedict.txt`,
   * `thaidict.txt`, one word a line) a run of Thai, Lao, Khmer or Myanmar is
   * split by; the last one registered for a script answers it, a Thai one
   * before the built-in one. Throws, with the reason, for what it cannot hold;
   * the config is then unchanged. Nothing is fetched.
   */
  segmentation(tag: string, format: "icu", words: Uint8Array | string): this;
  /**
   * A resource pack (B15; SPEC 5.3 "Resource packs"): a `.nomepack` file's bytes
   * carrying a language's or a region's hyphenation and segmentation dictionaries, its pack fonts
   * and their licence notices, registered all or nothing. Throws, with the
   * reason, for a pack the module refuses; the config is then unchanged.
   * Nothing is fetched.
   */
  pack(bytes: Uint8Array): this;
  /**
   * Who answers this config's pack requests (D1462): a render whose warnings
   * name a missing dictionary, word list or font pack asks for it from nome's
   * catalogue; what is obtained is registered on a copy and the document
   * rendered again. Null (the default) asks nothing.
   */
  packs(p: Packs | null): this;
  /** An engine reads the config ONCE; a later change does not reach it. */
  build(): Engine;
}

/**
 * Where an expander gets something it does not own (SPEC §2.0.2). `key` is a string
 * and `options` and the thing are OPAQUE TO NOME, which carries them and never looks
 * inside.
 */
export interface Provider {
  acquire(key: string, options?: unknown): unknown | Promise<unknown>;
  release(thing: unknown): void;
}

/** A generator's rows: what `next(want)` reads; `close` (else `return`) ends it. */
export type GeneratorRows =
  (Iterator<string, unknown, number> | AsyncIterator<string, unknown, number>) & { close?(): unknown };

/** What a generator's `open` answers (BG3b). */
export interface GeneratorFrame {
  head?: string;
  tail?: string;
  state?: string;
  rows: GeneratorRows;
}

/**
 * A generator registration's options: the version token (as an expander's), and
 * `replayable` -- the source answers the same chunks every time it is opened, so
 * nome keeps nothing and opens it again for a render's second pass instead of
 * memoising.
 */
export interface GeneratorOptions {
  token?: string;
  replayable?: boolean;
}

/** What an expander answers. Any part omitted is a part declined (SPEC §2.0.1). */
export interface Answer {
  shadow?: string;
  children?: string;
  state?: string;
}

export declare class Engine {
  /**
   * A scene: `source` and `timeline`'s JSON text, or the document's own
   * timeline script when omitted. Its script's `src` and its cues'
   * `template: "url#id"` documents are fetched through this engine's resolvers.
   */
  scene(source: string, timeline?: string): Promise<Scene>;
  /** Expand, resolve and project, then return owned PDF bytes or a sequence of complete page PNGs. */
  render(source: string, medium: Medium): Promise<Uint8Array>;
  /**
   * BG1a: `render`, the file handed to `sink` in order, 64 KiB at a time: a
   * function of a chunk (awaited when it answers a promise) or a
   * WritableStream (each write awaited; the stream is not closed). The bytes
   * are `render`'s. A sink that throws or rejects is the error `sink-failed`.
   */
  renderTo(source: string, medium: Medium,
           sink: ((chunk: Uint8Array) => void | Promise<void>) | WritableStream<Uint8Array>): Promise<void>;
  /**
   * The last render's missing-dictionary warning (B15): the `lang` tags that
   * asked `hyphens: auto` and no dictionary answered, as `pl, cy`; empty when
   * none. A language a bundled dictionary answers is fetched with the optional
   * `@3sln/nome-hyphenation` pack first, and named only when that is absent.
   */
  missingHyphenation?: string;
  /**
   * The last render's missing-word-list warning (B14/B15): the languages whose
   * script the text has a run of and no segmentation dictionary answered --
   * `lo`, `km`, `my` -- as `lo, km`; empty when none. Thai's is built in.
   */
  missingSegmentation?: string;
  /**
   * The last render's Prince compatibility warning (B26): with the
   * `prince-compat` setting on, each Prince name its sheets use that nome
   * does not map exactly, a line each (name, class, nome's nearest name, the
   * mapping table's note); empty when none.
   */
  princeCompat?: string;
  /**
   * Parse, expand to the fixpoint, and cascade.
   *
   * THE LOOP IS ON THIS SIDE (SPEC §2.0.3): the module is stepped -- named an
   * element, awaited, given the answer -- so kin is not on the stack while an
   * expander awaits. Rejects when the expansion does not terminate.
   */
  expand(source: string): Promise<Document>;
  /**
   * SPEC §8's stage 2: the positions a `<link>` or an `@import` reserved, filled.
   * Awaited, in rounds -- resolve as far as it can, fetch what it wanted, go again.
   * Answers how many positions were filled.
   */
  resolve(doc: Document): Promise<number>;
  /**
   * The lazy-expansion diagnostic (BG2a, SPEC §2.0.4): a line per shadow host this
   * engine expanded in `doc` -- its tag name, its node number and `lazy`, or `eager`
   * and the first reason it could not be laid out as it is reached. "" when none.
   * Asked after `resolve`; every render is still eager.
   */
  lazyEligibility(doc: Document): string;
  /** The one-call path, for an engine with no expanders. */
  expandSync(source: string): Document;
  /**
   * Expand a built tree (D1467): the document input every front end feeds, of
   * which `expand(source)` is nome's HTML compiler. The tree is used up.
   */
  expandTree(tree: TreeBuilder): Promise<Document>;
  /**
   * nome's XHTML compiler (D1468) for this engine (D1534; the native SDKs'
   * `Engine.compile`): bytes or text into an XML tree for `expandTree`, under
   * this engine's limits, its config's `entities` among them. Throws kind
   * `tree` with line, column and reason on a document that is not well-formed
   * XML, kind `limit` past a limit (the module traps), kind `config` when the
   * module was built without the compiler.
   */
  compileXhtml(source: Uint8Array | string): TreeBuilder;
}

/**
 * What an expander may ask about the element it is expanding.
 *
 * A NARROW WINDOW BY DESIGN: SPEC §7 needs expansion to be a pure function of what
 * it was given, and a context that could reach anything could depend on anything.
 */
/** What another element's expansion left behind. Absent is not empty. */
export interface RecordedState {
  has: boolean;
  state: string;
}

/** What `ctx.expand` answers. */
export interface ExpandResult {
  /**
   * `expanded` -- it was waiting and has now run; `already-expanded` -- it had run
   * before this call; `no-expander` -- a custom element name with nothing registered;
   * `not-custom` -- not a custom element name at all (HTML's `PCENChar`).
   */
  outcome: "expanded" | "already-expanded" | "no-expander" | "not-custom";
  state: string;
  has: boolean;
  /** Whether the CALLER is still in the tree. False means stop (SPEC §2.0.2). */
  live: boolean;
}

export declare class ExpandContext {
  /**
   * The document being expanded. Available MID-EXPANSION, which is the point:
   * `expand` has not returned yet, and `ctx.expand(node)` needs a node from somewhere.
   */
  document(): Document;
  element(): number;
  tagName(): string;
  attr(name: string): string;
  /** Whether the caller is still in the tree. False means stop (SPEC §2.0.2). */
  live(): boolean;
  /** Another element's recorded state; `has` distinguishes absent from empty. */
  state(node: number): RecordedState;
  /**
   * Read a resource (SPEC §2.0.2's fourth point). The reference is resolved against
   * the document's base by the registry (SPEC §5.3 rule 3), so an expander writes the
   * same relative reference the markup around it would.
   *
   * THIS IS THE RULE AND NOT A CONVENIENCE: an expander could call `fetch` itself, and
   * one that did would be outside the cache, outside the deterministic replay, and
   * outside the acquisition lifecycle the engine owns. Answers the bytes, or null.
   */
  resource(ref: string): Promise<Uint8Array | null>;
  /**
   * Obtain something from the provider (SPEC §2.0.2). Awaited, which is why §2.0.3
   * makes it continuation-passing: a data source is asynchronous in every language an
   * embedder is likely to use.
   *
   * Recorded with the engine before it is handed back, so an expander that forgets to
   * release does not leak. `undefined` when no provider is registered, which is not an
   * error.
   */
  acquire(key: string, options?: unknown): Promise<unknown>;
  /**
   * Give one back early. A second release is a no-op (SPEC §2.0.2), so an expander
   * that releases and is then swept at the end of the run does not see its provider
   * called twice.
   */
  release(thing: unknown): void;
  /**
   * Expand another element to COMPLETION before this one resumes (SPEC §2.0.2), so
   * that what this expander then reads is finished rather than half-built.
   *
   * Re-entrant: the chain above the target runs an element at a time, each through
   * the same step the fixpoint loop uses, and each may itself await. Rejects when the
   * target is already being expanded -- a cycle is refused, not broken, because
   * breaking one would make the output depend on traversal order (SPEC §7).
   */
  expand(node: number): Promise<ExpandResult>;
}

/**
 * A cascaded document.
 *
 * EVERY ELEMENT IS AN `i32` and not an object, because that is what the core
 * numbers them as and what crosses the boundary. The handles are stable for the
 * document's life.
 */
export declare class Document {
  /** Every element in document order, shadow trees included. */
  elements(): number[];
  /** The root element -- the first element child of the document node. */
  documentElement(): number;
  /** Whether the parser put the document in quirks mode. */
  quirks(): boolean;
  /** An element's tag name, lowercased as the parser wrote it. */
  tagName(el: number): string;
  /** The text under an element's light children, flattened. */
  childText(el: number): string;
  /**
   * The element's shadow root node, or -1 for an element with none. NOT the same
   * question as `shadowText`, which answers "" for both an absent shadow root and an
   * empty one -- and SPEC §2.0.1 makes those different documents.
   */
  shadowRoot(el: number): number;
  /** The text under an element's shadow root, or "" when it has none. */
  shadowText(el: number): string;
  /**
   * What the document records about this element's expansion: 0 for no annotation,
   * 1 for annotated with no payload, 2 for annotated with one. THREE AND NOT TWO,
   * because SPEC §2.0.1 makes recording nothing and recording the empty string
   * different facts and a length cannot carry the difference.
   */
  expanded(el: number): number;
  /** The payload the annotation carries; `expanded` distinguishes none from empty. */
  expandedState(el: number): string;
  /**
   * How many resource bytes this document has charged against SPEC §5.5's total --
   * which is the DOCUMENT'S and not any one registry's, because the resolve phase
   * runs in rounds and `ctx.resource` has a registry of its own.
   */
  resourceBytes(): number;
  /**
   * How many acquisitions are still outstanding (SPEC §2.0.2). Nought once a run has
   * ended, which is the claim the lifecycle makes and the only way to check it.
   */
  outstanding(): number;
  /** What the document records it was expanded under (SPEC §2.0.1). */
  registryComment(): string;
  /** An attribute's value, matched by its whole name, or "" when absent. */
  attr(el: number, name: string): string;
  /** A property's computed value as CSS text, or its initial value. */
  value(el: number, property: string): string;
  /**
   * Release the document.
   *
   * EXPLICIT, because a wasm module has no finalizer a JavaScript object can reach:
   * the handle table on the other side keeps the document alive until this says
   * otherwise.
   */
  drop(): void;
}

/** One resource a render needs (D1462). `redistributable` false: copyleft-only, the end user's choice. */
export interface PackRequest {
  reason: "missing-hyphenation" | "missing-segmentation" | "missing-glyphs";
  want: string; kind: "hyphenation" | "segmentation" | "font"; pack: string; tag: string; format: string;
  bytes: number; sha256: string; licence: string; redistributable: boolean; version: string;
  urls: string[]; fallback: string;
}
/** D1488: `data` may be a Blob (its size is checked before it is read) or a ReadableStream (read to the cap), holding the file or a ZIP of it. */
export interface PackDecision { action: "fetch" | "provide" | "decline" | "defer"; data?: Uint8Array | ArrayBuffer | Blob | ReadableStream<Uint8Array>; }
/** state: 0 missing, 1 queued, 2 downloading, 3 verifying, 4 ready, 5 failed, 6 declined. */
export interface PackStatus { pack: string; state: number; done: number; total: number; mirror: string; reason: string; source: string; }
/** kind: 1 start, 2 progress, 3 done, 4 failed, 5 cancelled. */
export interface PackEvent { kind: number; pack: string; done: number; total: number; mirror: string; message: string; }
export type PackFetcher = (url: string, max: number, progress?: (done: number) => boolean) => Promise<Uint8Array>;
export interface PackCache {
  get(sha256: string): Promise<Uint8Array | null>;
  put(sha256: string, bytes: Uint8Array): Promise<void>;
  delete?(sha256: string): Promise<void>;
  /** D1478: the file's size and modification time in microseconds; with `memo` and `setMemo`, an unchanged file is not hashed again. */
  stat?(sha256: string): Promise<{ size: number; mtime: bigint } | null>;
  memo?(sha256: string): Promise<Uint8Array | null>;
  setMemo?(sha256: string, bytes: Uint8Array): Promise<void>;
  /** D1478: every cached file and its last use (microseconds), for `Packs.cacheLimit`. */
  list?(): Promise<{ sha: string; size: number; used: bigint }[]>;
}
/** emon's pack SDK, for nome (D1462; docs/settings.md "Pack requests"). */
export declare class Packs {
  static readonly NEVER: 1;
  static readonly CACHE: 2;
  static readonly AUTO: 3;
  /** Mode `never`, the platform's cache, no fetcher. */
  constructor();
  /** `auto`, `Packs.httpFetcher()` and the platform's cache. */
  static defaults(): Packs;
  /** The default fetcher: a GET of a URL nome allows (HTTPS, or HTTP to a loopback host), no redirect, refused past `max` bytes (D1534: Java's and C#'s name). */
  static httpFetcher(): PackFetcher;
  static stateName(state: number): string;
  mode(m: 1 | 2 | 3 | "never" | "cache" | "auto"): this;
  onPackNeeded(f: (r: PackRequest) => PackDecision | Promise<PackDecision>): this;
  /** D1473: a request that ends without its bytes fails the render (`pack-required: NOTE | NOTE`) instead of falling back. Off by default. */
  required(on?: boolean): this;
  fetcher(f: PackFetcher | null): this;
  cache(c: PackCache | null): this;
  /** D1478: caps a cache that can `list` at `bytes`, least recently used first; 0 (the default) is no cap. */
  cacheLimit(bytes: number): this;
  mirrors(list: string[], replace?: boolean): this;
  catalogue(tsv: Uint8Array | string | null): this;
  /** Answers an unsubscribe; an event callback answering true cancels the download. */
  onPackEvent(f: (e: PackEvent) => boolean | void): () => void;
  onPackStatus(f: (s: PackStatus) => void): () => void;
  /** Drains the notes: `pack-WHAT:ID[: DETAIL]; fallback: ...`. */
  takeNotes(): string[];
  /** One line over every pack answered, by its last status: `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0 unanswered`. Empty before `config.packs(this)`. */
  summary(): string;
  /** The same table as JSON text: the counts and each pack's state name, source, bytes done and total, mirror and reason, in order of first sight. Empty before `config.packs(this)`. */
  statusJson(): string;
}
export declare class PackCancelled extends Error {}
export function nodePackCache(root: string): PackCache;
export function cacheStoragePackCache(name?: string): PackCache;
export function indexedDBPackCache(name?: string): PackCache;
export function detectPackCache(): Promise<PackCache | null>;
export function defaultNodePackCacheDir(): Promise<string | null>;
