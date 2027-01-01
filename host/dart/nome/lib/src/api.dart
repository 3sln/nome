// The Dart API over nome's C library (D1486): a config, an engine, render HTML to PDF bytes; every refusal is a NomeException.
import 'dart:convert';
import 'dart:ffi';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';

import 'bindings.dart' as c;

/// What nome refused, by name: a breached limit (SPEC 5.5), a refused document (SPEC 2.0.1), an unknown setting or a bad value.
/// [message] is nome's own sentence, the one every binding reports.
class NomeException implements Exception {
  NomeException(this.message, {this.kind = 'internal', this.cause});

  final String message;

  /// What kind of failure it is (D1484), the words every SDK uses: `limit`, `refused`, `tree`, `config`, `executor` or
  /// `internal` (a bug in nome), read from the C API's `nome_last_error_kind`. A kind the library did not give is `internal`.
  final String kind;

  /// What the embedder's code threw, for a failure it caused (BG3b: a generator's `generator-failed`, an expander's error).
  final Object? cause;

  @override
  String toString() => 'NomeException: $message';
}

/// The origin of an extra style sheet (SPEC 3.1).
enum SheetOrigin {
  userAgent(0),
  user(1),
  author(2);

  const SheetOrigin(this.code);

  final int code;
}

/// An extra style sheet at an origin.
class Stylesheet {
  const Stylesheet(this.css, {this.origin = SheetOrigin.author});

  final String css;
  final SheetOrigin origin;
}

/// The fallback page geometry, in LayoutUnits (1/64 CSS pixel). Author `@page` rules can replace it.
class Medium {
  const Medium({required this.inlineSize, required this.firstRoom, required this.nextRoom, this.mode = 0, this.dir = 0});

  /// A page [width] by [height] CSS pixels, horizontal and left to right.
  const Medium.css(int width, int height) : this(inlineSize: width * 64, firstRoom: height * 64, nextRoom: height * 64);

  /// A4 at 96 dpi (794 x 1123 CSS pixels), what every quickstart uses.
  static const Medium a4 = Medium.css(794, 1123);

  final int inlineSize;
  final int firstRoom;
  final int nextRoom;

  /// 0 horizontal; the writing modes of `nome_medium_new`.
  final int mode;

  /// 0 left to right, 1 right to left.
  final int dir;
}

/// What an engine is configured with. Every name and value is the same as in the other bindings (docs/settings.md, docs/limits.md).
class NomeConfig {
  const NomeConfig({
    this.settings = const {},
    this.limits = const {},
    this.stylesheets = const [],
    this.baseUrl,
    this.viewportWidth,
    this.viewportHeight,
    this.fileRoot,
    this.fileExtensions = const [],
    this.packs = const [],
    this.outputIntent,
    this.packHandler,
    this.expanders = const {},
    this.generators = const {},
    this.rasterBackend,
    this.threads,
    this.mediaDecoder,
  });

  /// The MediaDecoder port (VT6, SPEC-VT 4): what `<video>` and `<audio>` elements are opened with, on the isolate that
  /// renders. Null, the default, is none: posters only, and media with no duration.
  final MediaDecoder? mediaDecoder;

  /// The stock pool's worker count (PP0; 0 or 1: serial, the default). The thread count never changes a byte.
  final int? threads;

  /// Expanders by custom element name (SPEC 2.0.2; D1706): each called with the element's [ExpandContext] during the
  /// render, synchronously on this isolate, answering its shadow root, children and state. An exception stops the render
  /// with a [NomeException] carrying it as [NomeException.cause].
  final Map<String, Expander> expanders;

  /// Generators by custom element name (BG3b, SPEC 2.0.5): data-driven expanders whose rows are pulled a chunk at a time.
  final Map<String, Generator> generators;

  /// Receives eligible raster units synchronously on the rendering isolate.
  final RasterBackend? rasterBackend;

  /// Settings by name, such as `{'pdf-ua': 'yes', 'pdf-a': 'PDF/A-2b'}`.
  final Map<String, String> settings;

  /// Limits by name, such as `{'pages': 200}`.
  final Map<String, int> limits;

  /// Extra style sheets.
  final List<Stylesheet> stylesheets;

  /// What a relative reference resolves against (SPEC 5.3 rule 3).
  final String? baseUrl;

  final int? viewportWidth;
  final int? viewportHeight;

  /// The stock file resolver: `file:` references are read below this directory only. Null: no file is read.
  final String? fileRoot;

  /// With [fileRoot]: the extensions it may read (empty: the resolver's defaults).
  final List<String> fileExtensions;

  /// Resource packs (`nome-pack-NAME-V.nomepack` bytes), each checked whole before anything is registered.
  final List<Uint8List> packs;

  /// The press's CMYK ICC profile (B13): PDF/X's output intent, and what sRGB converts to with `pdf-x` or
  /// `color-conversion: cmyk`. Without one, such a job asks [packHandler] for its condition's press profile pack (D1488).
  final Uint8List? outputIntent;

  /// Who answers what a render needs and nobody registered (D1462): dictionaries, word lists, font packs and, for a CMYK
  /// job with no [outputIntent], the press profile (D1488). Null: nothing is asked.
  final PackHandler? packHandler;
}

/// A pack handler's mode (emon's): never asks and fetches nothing; cache asks the hook and uses what is present, never the
/// network; auto fetches.
enum PacksMode {
  never(1),
  cache(2),
  auto(3);

  const PacksMode(this.code);

  final int code;
}

/// One resource a render needs (kin's request line): `kind` hyphenation, segmentation, font or icc (a press profile).
class PackRequest {
  PackRequest._(this.reason, this.want, this.kind, this.pack, this.tag, this.format, this.bytes, this.sha256, this.licence,
      this.redistributable, this.version, this.urls, this.fallback);

  final String reason, want, kind, pack, tag, format, sha256, licence, version, fallback;
  final int bytes;

  /// False: nome never ships it (copyleft-only, or a press profile): the user's choice.
  final bool redistributable;
  final List<String> urls;
}

/// What a hook may provide instead of bytes (D1488): a size and reads by offset, so nome needs no path or file handle.
/// nome checks [size] against the most a pack's file may be before reading a byte, then reads it whole: the file as its
/// publisher serves it (`.icc`, `.icm`) or a ZIP holding it.
abstract interface class PackSource {
  int get size;

  /// Up to `buffer.length` bytes from [offset] into [buffer]; how many it read (0 at the end).
  int readAt(int offset, Uint8List buffer);
}

/// A hook's answer.
class PackDecision {
  const PackDecision._(this._action, [this._data, this._source]);

  /// Leave it missing for this render; asked again next time.
  const PackDecision.defer() : this._(0);

  /// Fetch it (under [PacksMode.auto]) from its URLs with the library's fetcher.
  const PackDecision.fetch() : this._(1);

  /// Refuse it.
  const PackDecision.decline() : this._(3);

  /// The bytes themselves (or a ZIP of them), checked against the pins.
  const PackDecision.provide(Uint8List data) : this._(2, data);

  /// A source read by offset (D1488).
  const PackDecision.provideSource(PackSource source) : this._(2, null, source);

  final int _action;
  final Uint8List? _data;
  final PackSource? _source;
}

/// One status change (`state` 0 missing .. 6 declined); `source`, on ready: memory, cache, provided or download.
class PackStatus {
  PackStatus._(this.pack, this.state, this.done, this.total, this.mirror, this.reason, this.source);

  final String pack, mirror, reason, source;
  final int state, done, total;
}

/// Who answers a render's pack requests (D1462, docs/research/pack-requests.md): the hook is asked synchronously, during
/// [Nome.render]. [cacheDir] null is the `nome` command's cache, '' none.
class PackHandler {
  const PackHandler({this.mode = PacksMode.never, this.required = false, this.cacheDir, this.mirrors = const [], this.replaceMirrors = false,
      this.onPackNeeded, this.onPackStatus});

  final PacksMode mode;

  /// A request that ends without its bytes fails the render instead of falling back (D1473).
  final bool required;
  final String? cacheDir;
  final List<String> mirrors;
  final bool replaceMirrors;
  final PackDecision Function(PackRequest request)? onPackNeeded;
  final void Function(PackStatus status)? onPackStatus;
}

/// What an expander may ask about the element it is expanding. Valid for the call only.
class ExpandContext {
  ExpandContext._(this._ctx);

  final Pointer<c.nome_context> _ctx;

  /// The element's node number.
  int get element => c.nome_ctx_element(_ctx);

  /// The element's tag name.
  String get tagName => _str(c.nome_ctx_tag_name(_ctx));

  /// An attribute's value, or '' when it has none.
  String attr(String name) => using((arena) {
        final (p, n) = _utf8(name, arena);
        return _str(c.nome_ctx_attr(_ctx, p, n));
      });

  /// Whether the element is still in the tree; false means what is answered now is discarded (SPEC 2.0.2).
  bool get live => c.nome_ctx_live(_ctx) != 0;
}

/// What an expander answers. An empty part is a part declined (SPEC 2.0.1).
class ExpanderAnswer {
  const ExpanderAnswer({this.shadow = '', this.children = '', this.state = ''});

  final String shadow;
  final String children;
  final String state;
}

/// An expander: called with the element's context, answering its shadow root, children and state.
typedef Expander = ExpanderAnswer Function(ExpandContext ctx);

/// One generator element's row source (BG3b). [next] answers a chunk of complete rows -- markup -- or null once they have
/// ended; `want` is a hint, about one and a half pages of rows. [close] is called exactly once for every source a
/// generator's open answered: after the end, an error or a refusal alike. Either may throw: the render then fails with the
/// [NomeException] `generator-failed` naming the tag and the place, the thrown object as its [NomeException.cause].
abstract interface class GeneratorRows {
  String? next(int want);
  void close();
}

/// What a generator's open answers: the markup before the rows ([head], e.g. `<style>…</style><table><tbody>`), after them
/// ([tail]), the state recorded in the element's annotation, and the [rows].
class GeneratorFrame {
  const GeneratorFrame({this.head = '', this.tail = '', this.state = '', required this.rows});

  final String head;
  final String tail;
  final String state;
  final GeneratorRows rows;
}

/// A generator (BG3b, SPEC 2.0.5): a data-driven expander. [open] is called with the element's context during the render;
/// its rows go into the element's shadow root between the head and the tail, so the PDF is the same rows written as a
/// declarative shadow root byte for byte. Each chunk is read once a render (memoised) unless [replayable]; [token] is the
/// version token, as an expander's. Every byte counts against the `generated-bytes` limit and every chunk against `work`.
class Generator {
  const Generator(this.open, {this.token, this.replayable = false});

  final GeneratorFrame Function(ExpandContext ctx) open;
  final String? token;
  final bool replayable;
}

/// The pixel format a raster unit is drawn and answered in ([RasterBackend], docs/raster-backend.md).
class RasterFrameFormat {
  const RasterFrameFormat(this.sample, this.alpha, this.primaries, this.transfer, this.referenceWhite, this.compositing);

  /// `u8`, `u16` or `f16` (16-bit samples little-endian).
  final String sample;

  /// `premultiplied` or `straight`.
  final String alpha;

  /// `srgb`, `display-p3` or `rec2020`.
  final String primaries;

  /// `srgb`, `bt709`, `pq`, `hlg` or `linear`.
  final String transfer;

  /// Nits where CSS white sits (203).
  final int referenceWhite;

  /// `srgb` or `linear`: the space blends and filters work in.
  final String compositing;
}

/// A device-pixel rectangle: [x0], [y0] inside; [x1], [y1] past.
class RasterRect {
  const RasterRect(this.x0, this.y0, this.x1, this.y1);

  final int x0, y0, x1, y1;
}

/// A frame's changed-region hint: every pixel outside [regions] is frame [previous]'s, which `dst` already holds.
class RasterDamage {
  const RasterDamage(this.previous, this.regions);

  final int previous;
  final List<RasterRect> regions;
}

/// One raster unit to draw. [kind] is `png-page`, `filter-island`, `backdrop-island`, `svg-filter-island`,
/// `conic-island` or `filter-primitive`; [index] the page, or -1; [surface] and [frame] identify a frame of a sequence
/// (0 outside one). [tape] is the raster tape v3 stream, a view valid for the call (copy it to keep it).
class RasterUnit {
  const RasterUnit(this.kind, this.index, this.width, this.height, this.dpi, this.format, this.surface, this.frame,
      this.damage, this.tape);

  final String kind;
  final int index;
  final int width, height, dpi;
  final RasterFrameFormat format;
  final int surface, frame;
  final RasterDamage? damage;
  final Uint8List tape;
}

/// A resource a unit names by [id] (a content hash): [kind] is `font`, `image`, `picture`, `gradient` or `empty`.
/// [data] is a view valid for the call.
class RasterResource {
  const RasterResource(this.id, this.kind, this.width, this.height, this.flags, this.data);

  final int id;
  final String kind;
  final int width, height, flags;
  final Uint8List data;
}

/// A raster backend (docs/raster-backend.md, seam v3): makes the [RasterSession]s that draw raster units, on the
/// isolate that renders. A call that throws fails the render with `raster-backend-failed`, the thrown object its
/// [NomeException.cause].
abstract class RasterBackend {
  const RasterBackend();

  /// The backend's own name, for diagnostics.
  String get name;

  /// The raster tape words it supports; a word nome does not know is ignored.
  List<String> get capabilities;

  /// Starts a session: one render, or one scene.
  RasterSession open();
}

/// A backend's state for one render, opened at its first raster unit and closed when it ends.
abstract class RasterSession {
  /// Gives the session a resource; each id is defined once, before the first unit that names it.
  void define(RasterResource resource);

  /// Draws [unit] into [dst], width x height x 4 samples in the unit's format (a view valid for the call). With a
  /// damage hint [dst] holds the previous frame; otherwise it is zeroed.
  void render(RasterUnit unit, Uint8List dst);

  /// One sentence a unit: which rasteriser drew it, and why.
  void notice(String sentence) {}

  /// Releases the session; nothing is called on it afterwards.
  void close() {}
}

class _RasterCallbacks {
  _RasterCallbacks(this.backend);

  final RasterBackend backend;
  Object? thrown;
  // A session handle crossing the C ABI is its key here.
  final _sessions = <int, RasterSession>{};
  var _next = 1;
  late final _open = NativeCallable<c.NomeRasterOpen>.isolateLocal(_openSession, exceptionalReturn: -1);
  late final _define = NativeCallable<c.NomeRasterDefine>.isolateLocal(_defineResource, exceptionalReturn: -1);
  late final _render = NativeCallable<c.NomeRasterRender>.isolateLocal(_draw, exceptionalReturn: -1);
  late final _note = NativeCallable<c.NomeRasterNotice>.isolateLocal(_notice);
  late final _close = NativeCallable<c.NomeRasterClose>.isolateLocal(_closeSession);

  void install(Pointer<c.nome_config> cfg) {
    for (final f in [_open, _define, _render, _note, _close]) {
      f.keepIsolateAlive = false;
    }
    using((arena) {
      final (name, _) = _utf8(backend.name, arena);
      final (caps, _) = _utf8(backend.capabilities.join(' '), arena);
      final table = arena<c.nome_raster_backend>();
      table.ref
        ..user = nullptr
        ..name = name
        ..capabilities = caps
        ..serial = 1 // the callbacks are isolate-local: one call at a time
        ..open = _open.nativeFunction
        ..define = _define.nativeFunction
        ..render = _render.nativeFunction
        ..notice = _note.nativeFunction
        ..close = _close.nativeFunction;
      if (c.nome_config_raster_backend(cfg, table) != 0) throw _failure('raster backend refused');
    });
  }

  int _fail(Object e, Pointer<Uint8> error, int errorCap) {
    thrown = e;
    final reason = utf8.encode(e.toString());
    final len = reason.length < errorCap - 1 ? reason.length : errorCap - 1;
    error.asTypedList(errorCap).setRange(0, len, reason);
    error[len] = 0;
    return -1;
  }

  String _text(Pointer<Uint8> p) => p.cast<Utf8>().toDartString();

  int _openSession(Pointer<Void> user, Pointer<Pointer<Void>> session, Pointer<Uint8> error, int errorCap) {
    try {
      final id = _next++;
      _sessions[id] = backend.open();
      session.value = Pointer<Void>.fromAddress(id);
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  int _defineResource(Pointer<Void> session, Pointer<c.nome_raster_resource> resource, Pointer<Uint8> error, int errorCap) {
    try {
      final r = resource.ref;
      _sessions[session.address]!.define(RasterResource(
          r.id, _text(r.kind), r.width, r.height, r.flags, r.dataLen == 0 ? Uint8List(0) : r.data.asTypedList(r.dataLen)));
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  int _draw(Pointer<Void> session, Pointer<c.nome_raster_unit> unit, Pointer<Uint8> dst, int dstLen, Pointer<Uint8> error,
      int errorCap) {
    try {
      final u = unit.ref;
      final f = u.format;
      final damage = u.damageCount < 0
          ? null
          : RasterDamage(u.previous, [
              for (var i = 0; i < u.damageCount; i++)
                RasterRect(u.damage[i].x0, u.damage[i].y0, u.damage[i].x1, u.damage[i].y1),
            ]);
      _sessions[session.address]!.render(
          RasterUnit(
              _text(u.kind),
              u.index,
              u.width,
              u.height,
              u.dpi,
              RasterFrameFormat(_text(f.sample), _text(f.alpha), _text(f.primaries), _text(f.transfer), f.referenceWhite,
                  _text(f.compositing)),
              u.surface,
              u.frame,
              damage,
              u.tapeLen == 0 ? Uint8List(0) : u.tape.asTypedList(u.tapeLen)),
          dst.asTypedList(dstLen));
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  void _notice(Pointer<Void> session, Pointer<Uint8> text, int length) {
    try {
      _sessions[session.address]?.notice(utf8.decode(text.asTypedList(length)));
    } catch (_) {
      // Diagnostics are observational, as on the Rust host.
    }
  }

  void _closeSession(Pointer<Void> session) {
    try {
      _sessions.remove(session.address)?.close();
    } catch (_) {
      // Nothing is called on the session afterwards.
    }
  }

  void close() {
    for (final f in [_open, _define, _render, _note, _close]) {
      f.close();
    }
  }
}

/// The expanders' and generators' callbacks (isolate-local: the C library calls them on this thread, during a render), the
/// strings nome reads after a callback returns, and the last thing an embedder's callback threw.
class _Callbacks {
  _Callbacks(Pointer<c.nome_config> cfg, NomeConfig config) {
    expand.keepIsolateAlive = false;
    open.keepIsolateAlive = false;
    next.keepIsolateAlive = false;
    closeRows.keepIsolateAlive = false;
    using((arena) {
      for (final e in config.expanders.entries) {
        expanders.add(e.value);
        final (tp, tn) = _utf8(e.key, arena);
        c.nome_config_expander(cfg, tp, tn, expand.nativeFunction, Pointer.fromAddress(expanders.length - 1), nullptr, 0);
      }
      for (final g in config.generators.entries) {
        generators.add(g.value);
        final (tp, tn) = _utf8(g.key, arena);
        final token = g.value.token;
        final (kp, kn) = token == null ? (nullptr.cast<Uint8>(), 0) : _utf8(token, arena);
        if (c.nome_config_generator(cfg, tp, tn, open.nativeFunction, next.nativeFunction, closeRows.nativeFunction,
                Pointer.fromAddress(generators.length - 1), kp, kn, g.value.replayable ? 1 : 0) !=
            0) {
          throw _failure('generator ${g.key} refused');
        }
      }
    });
  }

  final List<Expander> expanders = [];
  final List<Generator> generators = [];
  final Map<int, _OpenRows> opened = {};
  int _nextRows = 1;
  Pointer<Uint8> _answer = nullptr;
  Object? thrown;

  late final expand = NativeCallable<Void Function(Pointer<c.nome_context>, Pointer<c.nome_answer>, Pointer<Void>)>.isolateLocal(_expand);
  late final open = NativeCallable<Int32 Function(Pointer<c.nome_context>, Pointer<c.nome_frame>, Pointer<Pointer<Void>>, Pointer<Void>)>.isolateLocal(
      _open,
      exceptionalReturn: -1);
  late final next = NativeCallable<Int32 Function(Pointer<Void>, Int32, Pointer<Pointer<Uint8>>, Pointer<Int32>, Pointer<Void>)>.isolateLocal(_next,
      exceptionalReturn: -1);
  late final closeRows = NativeCallable<Int32 Function(Pointer<Void>, Pointer<Void>)>.isolateLocal(_close, exceptionalReturn: -1);

  /// [strings] UTF-8 into one malloc block: each part's pointer and length.
  static (Pointer<Uint8>, List<(Pointer<Uint8>, int)>) _block(List<String> strings) {
    final parts = [for (final s in strings) utf8.encode(s)];
    final total = parts.fold<int>(0, (n, p) => n + p.length);
    final block = malloc<Uint8>(total == 0 ? 1 : total);
    final out = <(Pointer<Uint8>, int)>[];
    var at = 0;
    for (final p in parts) {
      block.asTypedList(total == 0 ? 1 : total).setRange(at, at + p.length, p);
      out.add((block + at, p.length));
      at += p.length;
    }
    return (block, out);
  }

  static void _say(String why) {
    final bytes = utf8.encode(why);
    final p = malloc<Uint8>(bytes.isEmpty ? 1 : bytes.length);
    p.asTypedList(bytes.length).setAll(0, bytes);
    c.nome_gen_fail(p, bytes.length);
    malloc.free(p);
  }

  int _failed(Object e) {
    thrown = e;
    _say(e.toString());
    return -1;
  }

  void _expand(Pointer<c.nome_context> ctx, Pointer<c.nome_answer> out, Pointer<Void> user) {
    // THE ANSWER LIVES UNTIL THE NEXT EXPANDER CALL: nome copies it once this returns.
    if (_answer != nullptr) malloc.free(_answer);
    _answer = nullptr;
    try {
      final a = expanders[user.address](ExpandContext._(ctx));
      final (block, parts) = _block([a.shadow, a.children, a.state]);
      _answer = block;
      out.ref
        ..shadow = parts[0].$1
        ..shadow_len = parts[0].$2
        ..children = parts[1].$1
        ..children_len = parts[1].$2
        ..state = parts[2].$1
        ..state_len = parts[2].$2;
    } catch (e) {
      thrown = e;
      using((arena) {
        final (p, n) = _utf8(e.toString(), arena);
        c.nome_ctx_fail(ctx, p, n);
      });
    }
  }

  int _open(Pointer<c.nome_context> ctx, Pointer<c.nome_frame> frame, Pointer<Pointer<Void>> rows, Pointer<Void> user) {
    try {
      final f = generators[user.address].open(ExpandContext._(ctx));
      final (block, parts) = _block([f.head, f.tail, f.state]);
      final id = _nextRows++;
      opened[id] = _OpenRows(f.rows, block);
      frame.ref
        ..head = parts[0].$1
        ..head_len = parts[0].$2
        ..tail = parts[1].$1
        ..tail_len = parts[1].$2
        ..state = parts[2].$1
        ..state_len = parts[2].$2;
      rows.value = Pointer.fromAddress(id);
      return 0;
    } catch (e) {
      return _failed(e);
    }
  }

  int _next(Pointer<Void> rows, int want, Pointer<Pointer<Uint8>> chunk, Pointer<Int32> len, Pointer<Void> user) {
    final o = opened[rows.address];
    if (o == null) return _failed(StateError('no such row source'));
    try {
      final s = o.rows.next(want);
      o.freeChunk();
      if (s == null) return 0;
      final (block, parts) = _block([s]);
      o.chunk = block;
      chunk.value = parts[0].$1;
      len.value = parts[0].$2;
      return 1;
    } catch (e) {
      return _failed(e);
    }
  }

  int _close(Pointer<Void> rows, Pointer<Void> user) {
    final o = opened.remove(rows.address);
    if (o == null) return 0;
    try {
      o.rows.close();
      return 0;
    } catch (e) {
      return _failed(e);
    } finally {
      o.free();
    }
  }

  void close() {
    expand.close();
    open.close();
    next.close();
    closeRows.close();
    if (_answer != nullptr) malloc.free(_answer);
    _answer = nullptr;
    for (final o in opened.values) {
      o.free();
    }
    opened.clear();
  }
}

/// One opened row source and the strings nome reads after a callback returns.
class _OpenRows {
  _OpenRows(this.rows, this.frame);

  final GeneratorRows rows;
  final Pointer<Uint8> frame;
  Pointer<Uint8> chunk = nullptr;

  void freeChunk() {
    if (chunk != nullptr) malloc.free(chunk);
    chunk = nullptr;
  }

  void free() {
    freeChunk();
    malloc.free(frame);
  }
}

/// An engine: configured once, then renders any number of documents. Call [close] when done (a finalizer frees it otherwise).
class Nome implements Finalizable {
  Nome._(this._engine);

  /// An engine for [config]. Throws [NomeException] when nome refuses a setting, limit, file root or pack.
  factory Nome([NomeConfig config = const NomeConfig()]) {
    final cfg = c.nome_config_new();
    _Packs? packs;
    _Callbacks? callbacks;
    _RasterCallbacks? raster;
    _MediaCallbacks? media;
    try {
      _configure(cfg, config);
      if (config.expanders.isNotEmpty || config.generators.isNotEmpty) callbacks = _Callbacks(cfg, config);
      final backend = config.rasterBackend;
      if (backend != null) {
        raster = _RasterCallbacks(backend);
        raster.install(cfg);
      }
      final decoder = config.mediaDecoder;
      if (decoder != null) {
        media = _MediaCallbacks(decoder);
        media.install(cfg);
      }
      if (config.packHandler != null) packs = _Packs(cfg, config.packHandler!);
      final eng = c.nome_engine_new(cfg);
      if (eng == nullptr) throw _failure('the engine was not made');
      final nome = Nome._(eng);
      nome._packs = packs;
      nome._callbacks = callbacks;
      nome._raster = raster;
      nome._media = media;
      _finalizer.attach(nome, eng.cast(), detach: nome);
      return nome;
    } catch (_) {
      packs?.close();
      packs = null;
      callbacks?.close();
      raster?.close();
      media?.dispose();
      rethrow;
    } finally {
      // With a pack handler the config lives on: its notes are read through it, and [close] frees it.
      if (packs == null) c.nome_config_free(cfg);
    }
  }

  _Packs? _packs;
  _Callbacks? _callbacks;
  _RasterCallbacks? _raster;
  _MediaCallbacks? _media;

  /// The failure of a render, with what an embedder's callback threw during it as its cause.
  NomeException _renderFailure(String fallback) {
    final e = _failure(fallback);
    final thrown = _raster?.thrown ?? _callbacks?.thrown ?? _media?.thrown;
    _raster?.thrown = null;
    _media?.thrown = null;
    _callbacks?.thrown = null;
    return thrown == null ? e : NomeException(e.message, kind: e.kind, cause: thrown);
  }

  /// The notes pack requests left (`pack-WHAT:ID[: DETAIL]; fallback: ...`), drained; empty with no [PackHandler].
  List<String> takePackNotes() =>
      _packs == null ? const [] : _str(c.nome_config_pack_notes(_packs!.cfg)).split('\n').where((l) => l.isNotEmpty).toList();

  /// One line over every pack the handler answered, by its last status (D1483).
  String packSummary() => _packs == null ? '' : _str(c.nome_config_pack_summary(_packs!.cfg));

  /// A JSON snapshot of the same (D1483).
  String packStatusJson() => _packs == null ? '' : _str(c.nome_config_pack_status_json(_packs!.cfg));

  static final _finalizer = NativeFinalizer(Native.addressOf<NativeFunction<Void Function(Pointer<c.nome_engine>)>>(c.nome_engine_free).cast());

  Pointer<c.nome_engine> _engine;

  /// The package version of the loaded C library.
  static String get version => c.nome_version().cast<Utf8>().toDartString();

  /// Render [html] to PDF bytes. Throws [NomeException] with nome's sentence when the document is refused or a limit is breached.
  Uint8List render(String html, {Medium medium = Medium.a4}) {
    if (_engine == nullptr) throw StateError('this Nome is closed');
    return using((arena) {
      final (src, len) = _utf8(html, arena);
      final outLen = arena<Int32>();
      final m = c.nome_medium_new(medium.inlineSize, medium.firstRoom, medium.nextRoom, medium.mode, medium.dir);
      _callbacks?.thrown = null;
      _raster?.thrown = null;
      _media?.thrown = null;
      final pdf = c.nome_render(_engine, src, len, m, outLen);
      if (pdf == nullptr) throw _renderFailure('the render produced no PDF');
      try {
        return Uint8List.fromList(pdf.asTypedList(outLen.value));
      } finally {
        c.nome_bytes_free(pdf, outLen.value);
      }
    });
  }

  /// BG1a (D1623): [render], the PDF handed to [write] as it is made, in order -- the same bytes, never held whole.
  /// [write] runs synchronously on this isolate during the render; a [write] that throws stops it with the
  /// [NomeException] `sink-failed`, after which [write] may have received a prefix of the file.
  void renderTo(String html, void Function(Uint8List chunk) write, {Medium medium = Medium.a4}) {
    if (_engine == nullptr) throw StateError('this Nome is closed');
    final callback = NativeCallable<Int32 Function(Pointer<Void>, Pointer<Uint8>, Int32)>.isolateLocal(
        (Pointer<Void> _, Pointer<Uint8> bytes, int len) {
      try {
        write(Uint8List.fromList(bytes.asTypedList(len)));
        return 0;
      } catch (_) {
        return 1;
      }
    }, exceptionalReturn: 1);
    try {
      using((arena) {
        final (src, len) = _utf8(html, arena);
        final m = c.nome_medium_new(medium.inlineSize, medium.firstRoom, medium.nextRoom, medium.mode, medium.dir);
        _callbacks?.thrown = null;
        _raster?.thrown = null;
        _media?.thrown = null;
        if (c.nome_render_to(_engine, src, len, m, callback.nativeFunction, nullptr) != 0) {
          throw _renderFailure('the render wrote no PDF');
        }
      });
    } finally {
      callback.close();
    }
  }

  /// A scene (VT5): [html] and its timeline -- [timeline], or, when it is null, the document's own
  /// `<script type="application/nome-timeline+json">`. A timeline with errors still makes a scene: [Scene.diagnostics] says
  /// what is wrong, and its sequences throw. Close the scene before this [Nome].
  Scene scene(String html, {String? timeline}) {
    if (_engine == nullptr) throw StateError('this Nome is closed');
    return using((arena) {
      final (src, len) = _utf8(html, arena);
      final (tl, tn) = timeline == null ? (nullptr.cast<Uint8>(), 0) : _utf8(timeline, arena);
      final raw = c.nome_scene_new(_engine, src, len, tl, tn);
      if (raw == nullptr) throw _failure('the scene was not made');
      return Scene._(raw, this);
    });
  }

  /// Free the engine. A closed engine refuses [render].
  void close() {
    if (_engine == nullptr) return;
    _finalizer.detach(this);
    c.nome_engine_free(_engine);
    _engine = nullptr;
    _packs?.close();
    _packs = null;
    _callbacks?.close();
    _callbacks = null;
    _raster?.close();
    _raster = null;
    _media?.dispose();
    _media = null;
  }
}

/// The callbacks a [PackHandler] runs through -- isolate-local: the C library calls them on this thread, during a render --
/// what they last provided, and the config they were installed on.
class _Packs {
  _Packs(this.cfg, this.handler) {
    using((arena) {
      final dir = handler.cacheDir;
      final (dp, dn) = dir == null ? (nullptr.cast<Uint8>(), 0) : _utf8(dir, arena);
      final (mp, mn) = _utf8(handler.mirrors.join('\n'), arena);
      final mode = handler.mode.code | (handler.required ? 16 : 0);
      if (c.nome_config_packs(cfg, mode, dp, dn, mp, mn, handler.replaceMirrors ? 1 : 0, handler.onPackNeeded == null ? nullptr : hook.nativeFunction,
              handler.onPackStatus == null ? nullptr : status.nativeFunction, nullptr, nullptr) !=
          0) {
        final why = _lastError('the pack handler was refused');
        _closeCallbacks();
        throw NomeException(why);
      }
    });
  }

  final Pointer<c.nome_config> cfg;
  final PackHandler handler;
  late final hook = NativeCallable<Void Function(Pointer<Void>, Pointer<c.nome_pack_request>, Pointer<c.nome_pack_decision>)>.isolateLocal(_hook);
  late final status = NativeCallable<Void Function(Pointer<Void>, Pointer<c.nome_pack_status>)>.isolateLocal(_status);
  late final readAt = NativeCallable<Int64 Function(Pointer<Void>, Int64, Pointer<Uint8>, Int64)>.isolateLocal(_readAt, exceptionalReturn: -1);
  Pointer<Uint8> provided = nullptr;
  PackSource? source;
  bool closed = false;

  static String _s(Pointer<Uint8> p) => p == nullptr ? '' : p.cast<Utf8>().toDartString();

  void _hook(Pointer<Void> user, Pointer<c.nome_pack_request> rp, Pointer<c.nome_pack_decision> out) {
    final r = rp.ref;
    final urls = [for (var i = 0; i < r.url_count; i++) _s(r.urls[i])];
    final req = PackRequest._(_s(r.reason), _s(r.want), _s(r.kind), _s(r.pack), _s(r.tag), _s(r.format), r.bytes, _s(r.sha256), _s(r.licence),
        r.redistributable != 0, _s(r.version), urls, _s(r.fallback));
    PackDecision d;
    try {
      d = handler.onPackNeeded!(req);
    } catch (_) {
      d = const PackDecision.decline(); // a hook that throws declines, as in every binding
    }
    if (provided != nullptr) malloc.free(provided);
    provided = nullptr;
    source = d._source;
    out.ref.action = d._action;
    final data = d._data;
    if (data != null) {
      provided = malloc<Uint8>(data.isEmpty ? 1 : data.length);
      provided.asTypedList(data.length).setAll(0, data);
      out.ref.data = provided;
      out.ref.len = data.length;
    } else if (source != null) {
      out.ref.size = source!.size;
      out.ref.read_at = readAt.nativeFunction;
    }
  }

  int _readAt(Pointer<Void> s, int offset, Pointer<Uint8> buf, int len) {
    final src = source;
    if (src == null) return -1;
    return src.readAt(offset, buf.asTypedList(len));
  }

  void _status(Pointer<Void> user, Pointer<c.nome_pack_status> sp) {
    final s = sp.ref;
    handler.onPackStatus!(PackStatus._(_s(s.pack), s.state, s.done, s.total, _s(s.mirror), _s(s.reason), _s(s.source)));
  }

  void _closeCallbacks() {
    hook.close();
    status.close();
    readAt.close();
    if (provided != nullptr) malloc.free(provided);
    provided = nullptr;
  }

  void close() {
    if (closed) return;
    closed = true;
    _closeCallbacks();
    c.nome_config_free(cfg);
  }
}

String _str(c.nome_str s) {
  try {
    if (s.ptr == nullptr || s.len <= 0) return '';
    return utf8.decode(s.ptr.asTypedList(s.len), allowMalformed: true);
  } finally {
    c.nome_str_free(s);
  }
}

/// Render [html] to PDF bytes with a fresh engine for [config].
Uint8List renderPdf(String html, {NomeConfig config = const NomeConfig(), Medium medium = Medium.a4}) {
  final nome = Nome(config);
  try {
    return nome.render(html, medium: medium);
  } finally {
    nome.close();
  }
}

void _configure(Pointer<c.nome_config> cfg, NomeConfig config) {
  using((arena) {
    for (final sheet in config.stylesheets) {
      final (p, n) = _utf8(sheet.css, arena);
      c.nome_config_sheet(cfg, p, n, sheet.origin.code);
    }
    if (config.baseUrl != null) {
      final (p, n) = _utf8(config.baseUrl!, arena);
      c.nome_config_base_url(cfg, p, n);
    }
    if (config.viewportWidth != null || config.viewportHeight != null) {
      c.nome_config_viewport(cfg, config.viewportWidth ?? 0, config.viewportHeight ?? 0);
    }
    for (final e in config.settings.entries) {
      final (np, nn) = _utf8(e.key, arena);
      final (vp, vn) = _utf8(e.value, arena);
      if (c.nome_config_setting(cfg, np, nn, vp, vn) != 0) throw _failure('setting ${e.key} refused');
    }
    for (final e in config.limits.entries) {
      final (np, nn) = _utf8(e.key, arena);
      if (c.nome_config_limit(cfg, np, nn, e.value) != 0) throw _failure('limit ${e.key} refused');
    }
    if (config.threads != null && c.nome_config_threads(cfg, config.threads!) != 0) throw _failure('threads refused');
    if (config.fileRoot != null) {
      final (rp, rn) = _utf8(config.fileRoot!, arena);
      final (ep, en) = _utf8(config.fileExtensions.join('\n'), arena);
      if (c.nome_config_files(cfg, rp, rn, ep, en) != 0) throw _failure('file root refused');
    }
    for (final pack in config.packs) {
      final p = arena<Uint8>(pack.isEmpty ? 1 : pack.length);
      p.asTypedList(pack.length).setAll(0, pack);
      if (c.nome_config_pack(cfg, p, pack.length) != 0) throw _failure('pack refused');
    }
    final intent = config.outputIntent;
    if (intent != null) {
      final p = arena<Uint8>(intent.isEmpty ? 1 : intent.length);
      p.asTypedList(intent.length).setAll(0, intent);
      if (c.nome_config_output_intent(cfg, p, intent.length) != 0) throw NomeException(_lastError('output intent refused'));
    }
  });
}

(Pointer<Uint8>, int) _utf8(String s, Arena arena) {
  final bytes = utf8.encode(s);
  final p = arena<Uint8>(bytes.isEmpty ? 1 : bytes.length);
  p.asTypedList(bytes.length).setAll(0, bytes);
  return (p, bytes.length);
}

NomeException _failure(String fallback) {
  final message = _lastError(fallback);
  final k = c.nome_last_error_kind();
  try {
    final kind = k.ptr == nullptr || k.len <= 0 ? '' : utf8.decode(k.ptr.asTypedList(k.len), allowMalformed: true);
    return NomeException(message, kind: kind.isEmpty ? 'internal' : kind);
  } finally {
    c.nome_str_free(k);
  }
}

String _lastError(String fallback) {
  final e = c.nome_last_error();
  try {
    if (e.ptr == nullptr || e.len <= 0) return fallback;
    return utf8.decode(e.ptr.asTypedList(e.len), allowMalformed: true);
  } finally {
    c.nome_str_free(e);
  }
}

// ---------------------------------------------------------------------------------------------------- VT6: the MediaDecoder port
//
// nome decodes no media (SPEC-VT 4): a `<video>`'s picture at media time m is the decoder's. A [MediaDecoder] is given the
// bytes the resource port loaded for an element's `src`, never a URL to fetch. Its callbacks run synchronously on this
// isolate, during a render or a sequence. What any of them throws fails that render with the [NomeException]
// `media-decoder-failed` (kind refused), the thrown object its cause; the scene stays usable and asks again next time.

/// What a decoder knows of a source: [duration] an exact time text (`4s`, `1001/24000s`; empty: unknown, the medium never ends
/// or wraps), its natural picture size ([width] x [height], 0 without video), [fps] as `N/D` (empty: unknown), [primaries]
/// and [transfer] colour tags (empty: sRGB).
class MediaInfo {
  const MediaInfo({this.duration = '', this.width = 0, this.height = 0, this.fps = '', this.hasAudio = false, this.primaries = '', this.transfer = ''});
  final String duration;
  final int width;
  final int height;
  final String fps;
  final bool hasAudio;
  final String primaries;
  final String transfer;
}

/// The picture at media [time] (the frame with the greatest presentation time <= it), at about [width] x [height] in
/// [format] (`rgba8`); both are hints, and nome scales and converts whatever arrives.
class MediaRequest {
  const MediaRequest(this.time, this.width, this.height, this.format);
  final String time;
  final int width;
  final int height;
  final String format;
}

/// A decoder's answer: [width] x [height] RGBA8 [pixels] in [format] (empty or `rgba8`: premultiplied; `rgba8-straight`), rows
/// top to bottom, shown at its presentation [time] (an exact time text). Null [pixels] is an absent frame: the element shows
/// its poster.
class MediaFrame {
  const MediaFrame(this.time, this.width, this.height, this.pixels, {this.format = 'rgba8'});
  final String time;
  final int width;
  final int height;
  final String format;
  final Uint8List? pixels;
}

/// One open source.
abstract class MediaSession {
  MediaInfo get info;

  /// The frame for [request]. The bytes are copied when this returns.
  MediaFrame frame(MediaRequest request);

  /// One sentence about the source.
  void notice(String sentence) {}

  /// Releases the source; nothing is called on it afterwards. What it throws is [Scene.close]'s `media-decoder-failed`.
  void close() {}
}

/// Opens media sources.
abstract class MediaDecoder {
  const MediaDecoder();

  String get name;

  /// Words (`video`, `audio-probe`); unknown ones are ignored.
  List<String> get capabilities;

  /// Opens [blob], the bytes loaded for [url].
  MediaSession open(Uint8List blob, String url);
}

/// One open session, with the native strings and pixels its last answer pointed nome at.
class _MediaHeld {
  _MediaHeld(this.session);
  final MediaSession session;
  final _owned = <Pointer<Uint8>>[];
  Pointer<Uint8> _pixels = nullptr;
  var _pixelsCap = 0;
  final _answer = <Pointer<Uint8>>[];

  Pointer<Uint8> keep(String s) {
    final bytes = utf8.encode(s);
    final p = malloc<Uint8>(bytes.length + 1);
    p.asTypedList(bytes.length + 1)
      ..setAll(0, bytes)
      ..[bytes.length] = 0;
    return p;
  }

  void free() {
    for (final p in [..._owned, ..._answer, _pixels]) {
      if (p != nullptr) malloc.free(p);
    }
    _owned.clear();
    _answer.clear();
    _pixels = nullptr;
  }
}

class _MediaCallbacks {
  _MediaCallbacks(this.decoder);

  final MediaDecoder decoder;
  Object? thrown;
  // A session handle crossing the C ABI is its key here.
  final _sessions = <int, _MediaHeld>{};
  var _next = 1;
  late final _open = NativeCallable<c.NomeMediaOpen>.isolateLocal(_openSession, exceptionalReturn: -1);
  late final _frame = NativeCallable<c.NomeMediaFrame>.isolateLocal(_frameOf, exceptionalReturn: -1);
  late final _note = NativeCallable<c.NomeMediaNotice>.isolateLocal(_notice);
  late final _close = NativeCallable<c.NomeMediaClose>.isolateLocal(_closeSession, exceptionalReturn: -1);

  void install(Pointer<c.nome_config> cfg) {
    for (final f in [_open, _frame, _note, _close]) {
      f.keepIsolateAlive = false;
    }
    using((arena) {
      final table = arena<c.nome_media_decoder>();
      table.ref
        ..user = nullptr
        ..name = decoder.name.toNativeUtf8(allocator: arena).cast<Uint8>()
        ..capabilities = decoder.capabilities.join(' ').toNativeUtf8(allocator: arena).cast<Uint8>()
        ..open = _open.nativeFunction
        ..frame = _frame.nativeFunction
        ..notice = _note.nativeFunction
        ..close = _close.nativeFunction;
      if (c.nome_config_media_decoder(cfg, table) != 0) throw _failure('media decoder refused');
    });
  }

  int _fail(Object e, Pointer<Uint8> error, int errorCap) {
    thrown = e;
    final reason = utf8.encode(e is StateError ? e.message : e.toString());
    final len = reason.length < errorCap - 1 ? reason.length : errorCap - 1;
    error.asTypedList(errorCap).setRange(0, len, reason);
    error[len] = 0;
    return -1;
  }

  String _text(Pointer<Uint8> p) => p == nullptr ? '' : p.cast<Utf8>().toDartString();

  int _openSession(Pointer<Void> user, Pointer<Uint8> blob, int blobLen, Pointer<Uint8> url, int urlLen, Pointer<c.nome_media_info> info,
      Pointer<Pointer<Void>> session, Pointer<Uint8> error, int errorCap) {
    try {
      final bytes = Uint8List.fromList(blobLen == 0 ? Uint8List(0) : blob.asTypedList(blobLen));
      final held = _MediaHeld(decoder.open(bytes, utf8.decode(url.asTypedList(urlLen), allowMalformed: true)));
      final i = held.session.info;
      // The strings stay until the session closes: nome reads them as open returns.
      info.ref
        ..duration = held.keep(i.duration)
        ..width = i.width
        ..height = i.height
        ..fps = held.keep(i.fps)
        ..primaries = held.keep(i.primaries)
        ..transfer = held.keep(i.transfer)
        ..hasAudio = i.hasAudio ? 1 : 0;
      held._owned.addAll([info.ref.duration, info.ref.fps, info.ref.primaries, info.ref.transfer]);
      final id = _next++;
      _sessions[id] = held;
      session.value = Pointer<Void>.fromAddress(id);
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  int _frameOf(Pointer<Void> session, Pointer<c.nome_media_request> request, Pointer<c.nome_media_frame> out, Pointer<Uint8> error,
      int errorCap) {
    try {
      final held = _sessions[session.address]!;
      final r = request.ref;
      final f = held.session.frame(MediaRequest(_text(r.time), r.width, r.height, _text(r.format)));
      for (final p in held._answer) {
        malloc.free(p);
      }
      held._answer.clear();
      final px = f.pixels;
      if (px != null) {
        if (px.length + 1 > held._pixelsCap) {
          if (held._pixels != nullptr) malloc.free(held._pixels);
          held._pixels = malloc<Uint8>(px.length + 1);
          held._pixelsCap = px.length + 1;
        }
        if (px.isNotEmpty) held._pixels.asTypedList(px.length).setAll(0, px);
      }
      final time = held.keep(f.time), format = held.keep(f.format);
      held._answer.addAll([time, format]);
      out.ref
        ..time = time
        ..width = f.width
        ..height = f.height
        ..format = format
        ..pixels = px == null ? nullptr : held._pixels
        ..pixelsLen = px?.length ?? 0;
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  void _notice(Pointer<Void> session, Pointer<Uint8> text, int length) {
    try {
      _sessions[session.address]?.session.notice(utf8.decode(text.asTypedList(length), allowMalformed: true));
    } catch (_) {
      // A notice is observational.
    }
  }

  int _closeSession(Pointer<Void> session, Pointer<Uint8> error, int errorCap) {
    final held = _sessions.remove(session.address);
    if (held == null) return 0;
    try {
      held.session.close();
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    } finally {
      held.free();
    }
  }

  void dispose() {
    for (final f in [_open, _frame, _note, _close]) {
      f.close();
    }
  }
}

// ---------------------------------------------------------------------------------------------------- VT5: scenes and sequences
//
// THE FOUR BLOCKING HOSTS' SHAPE (VT-160): a [Scene], its [Scene.diagnostics] and [Scene.size], [Scene.frames] with a
// callback and [Scene.encode] through an [Encoder] -- a class of the program's, or nome's own by name
// ([Encoder.builtin]). Every callback runs synchronously on this isolate, during the call. What an encoder throws is the
// encode's [NomeException] `encoder-failed` (kind refused), the thrown object its cause; what a [Scene.frames] callback
// throws stops the sequence and is rethrown as it was.

/// One timeline diagnostic (SPEC-VT 7): [name] (`vt-...`), [severity] (`error`, `warning`, `info`), [message], the [cue]'s
/// id, an RFC 6901 [pointer], and a 1-based [line] and [col] (0: no place).
class Diagnostic {
  const Diagnostic(this.name, this.severity, this.message, this.cue, this.pointer, this.line, this.col);

  final String name, severity, message, cue, pointer;
  final int line, col;
}

/// A frame sequence: [range] `A..B` (times, frames or marks; either end optional; empty is the whole scene) and [fps]
/// (`30`, `24000/1001`; empty is the timeline's, else 30).
class Sequence {
  const Sequence({this.range = '', this.fps = ''});

  final String range, fps;
}

/// What an encoder is opened with: the raster size, the exact rate `N/D`, the first frame's time and the duration, frame
/// and picture counts, the raster dpi, and the frame format chosen from the encoder's.
class StreamInfo {
  const StreamInfo(this.width, this.height, this.fps, this.start, this.duration, this.frames, this.pictures, this.dpi, this.format,
      {this.audio = const AudioPlan('', [])});

  final int width, height;
  final String fps, start, duration;
  final int frames, pictures, dpi;
  final String format;

  /// The sequence's sound (VT7); nome mixes none of it.
  final AudioPlan audio;
}

/// A sequence's audio plan (SPEC-VT 4): [json] is the plan's canonical JSON -- `rate`, `channels`, `layout`, `start`,
/// `duration`, `samples`, `sources` (`{source, url, file}`) and `segments` -- the same bytes on every host; [blobs] holds
/// plan source `i`'s bytes at `i`, `null` when the encoder's [EncoderCapabilities.audio] is false.
class AudioPlan {
  const AudioPlan(this.json, this.blobs);

  final String json;
  final List<Uint8List?> blobs;
}

/// One picture: sequence frames [index] to `index + span - 1`, the first at [time]; [pixels] is width x height x 4 bytes
/// of RGBA8 (premultiplied unless the stream's format is `rgba8-straight`), a view valid for the call; [damage], when
/// set, the regions outside which it is the previous picture.
class Picture {
  const Picture(this.index, this.span, this.time, this.width, this.height, this.pixels, this.damage);

  final int index, span;
  final String time;
  final int width, height;
  final Uint8List pixels;
  final List<RasterRect>? damage;
}

/// What an encoder takes: frame format names, best first (`rgba8` premultiplied, `rgba8-straight`), and whether it keeps
/// alpha (without it a frame with transparency adds the warning `vt-alpha-dropped`).
class EncoderCapabilities {
  const EncoderCapabilities({this.formats = const ['rgba8'], this.alpha = true, this.audio = false});

  final List<String> formats;
  final bool alpha;

  /// Whether it takes audio (VT7): without it a scene with sound adds `vt-audio-dropped`, once, and [AudioPlan.blobs]
  /// are null.
  final bool audio;
}

/// Where an encoder's bytes go: the encode's writer, during the encoder's open, frame and finish calls.
class EncoderOutput {
  EncoderOutput._();

  c.nome_write_fn? _fn;
  Pointer<Void> _user = nullptr;

  /// Writes [bytes]; throws when the caller's writer refused them, or outside an encoder call.
  void write(List<int> bytes) {
    final fn = _fn;
    if (fn == null) throw StateError('an encoder writes during its open, frame and finish calls');
    if (bytes.isEmpty) return;
    using((arena) {
      final p = arena<Uint8>(bytes.length);
      p.asTypedList(bytes.length).setAll(0, bytes);
      if (fn.asFunction<int Function(Pointer<Void>, Pointer<Uint8>, int)>()(_user, p, bytes.length) != 0) {
        throw StateError('the writer refused the bytes');
      }
    });
  }

  T _during<T>(c.nome_write_fn fn, Pointer<Void> user, T Function() f) {
    final (was, wasUser) = (_fn, _user);
    _fn = fn;
    _user = user;
    try {
      return f();
    } finally {
      _fn = was;
      _user = wasUser;
    }
  }
}

/// One stream: [frame] once a picture, in index order, then [finish] once, answering the bytes written; [close] after.
abstract class EncoderSession {
  void frame(Picture picture);

  int finish();

  /// One sentence about the stream.
  void notice(String sentence) {}

  /// Releases the session; nothing is called on it afterwards.
  void close() {}
}

/// Makes a file of a frame sequence (VT-160's Encoder port).
abstract class Encoder {
  const Encoder();

  /// One of nome's kin encoders: `gif`, `apng` or `png` (a PNG datastream a frame). Throws [NomeException] kind config
  /// for a name nome does not know.
  factory Encoder.builtin(String name) = _BuiltinEncoder;

  String get name;

  EncoderCapabilities get capabilities;

  /// Opens a stream; the session writes through [out].
  EncoderSession open(StreamInfo info, EncoderOutput out);
}

class _BuiltinEncoder extends Encoder implements Finalizable {
  _BuiltinEncoder(String name) : _raw = _make(name) {
    _finalizer.attach(this, _raw.cast());
  }

  static Pointer<c.nome_encoder> _make(String name) => using((arena) {
        final (p, n) = _utf8(name, arena);
        final raw = c.nome_encoder_builtin(p, n);
        if (raw == nullptr) throw _failure('no such encoder');
        return raw;
      });

  static final _finalizer =
      NativeFinalizer(Native.addressOf<NativeFunction<Void Function(Pointer<c.nome_encoder>)>>(c.nome_encoder_free).cast());

  final Pointer<c.nome_encoder> _raw;

  @override
  String get name => _raw.ref.name.cast<Utf8>().toDartString();

  @override
  EncoderCapabilities get capabilities => EncoderCapabilities(
      formats: _raw.ref.formats.cast<Utf8>().toDartString().split(RegExp(r'[\s,]+')).where((w) => w.isNotEmpty).toList(),
      alpha: _raw.ref.alpha != 0,
      audio: _raw.ref.audio != 0);

  @override
  EncoderSession open(StreamInfo info, EncoderOutput out) => using((arena) {
        final i = arena<c.nome_stream_info>();
        i.ref
          ..width = info.width
          ..height = info.height
          ..fps = _utf8(info.fps, arena).$1
          ..start = _utf8(info.start, arena).$1
          ..duration = _utf8(info.duration, arena).$1
          ..format = _utf8(info.format, arena).$1
          ..frames = info.frames
          ..pictures = info.pictures
          ..dpi = info.dpi
          ..audio = _utf8(info.audio.json, arena).$1
          ..audioSources = info.audio.blobs.length;
        final blobs = arena<c.nome_audio_blob>(info.audio.blobs.isEmpty ? 1 : info.audio.blobs.length);
        for (var k = 0; k < info.audio.blobs.length; k++) {
          final b = info.audio.blobs[k];
          if (b == null) {
            blobs[k].bytes = nullptr;
            blobs[k].len = 0;
          } else {
            final mem = arena<Uint8>(b.isEmpty ? 1 : b.length);
            mem.asTypedList(b.length).setAll(0, b);
            blobs[k].bytes = mem;
            blobs[k].len = b.length;
          }
        }
        i.ref.audioBlobs = blobs;
        final session = arena<Pointer<Void>>();
        final why = arena<Uint8>(512);
        final fn = out._fn;
        if (fn == null) throw StateError('an encoder opens during an encode');
        final open = _raw.ref.open.asFunction<
            int Function(Pointer<Void>, Pointer<c.nome_stream_info>, c.nome_write_fn, Pointer<Void>, Pointer<Pointer<Void>>, Pointer<Uint8>, int)>();
        if (open(_raw.ref.user, i, fn, out._user, session, why, 512) != 0) throw StateError(why.cast<Utf8>().toDartString());
        return _BuiltinSession(this, session.value, out);
      });
}

class _BuiltinSession extends EncoderSession {
  _BuiltinSession(this._enc, this._handle, this._out);

  final _BuiltinEncoder _enc; // keeps the table alive
  final Pointer<Void> _handle;
  final EncoderOutput _out;

  @override
  void frame(Picture picture) => using((arena) {
        final px = arena<Uint8>(picture.pixels.isEmpty ? 1 : picture.pixels.length);
        px.asTypedList(picture.pixels.length).setAll(0, picture.pixels);
        final d = picture.damage;
        final rects = arena<c.nome_raster_rect>(d == null || d.isEmpty ? 1 : d.length);
        for (var k = 0; k < (d?.length ?? 0); k++) {
          rects[k]
            ..x0 = d![k].x0
            ..y0 = d[k].y0
            ..x1 = d[k].x1
            ..y1 = d[k].y1;
        }
        final p = arena<c.nome_picture>();
        p.ref
          ..index = picture.index
          ..span = picture.span
          ..time = _utf8(picture.time, arena).$1
          ..width = picture.width
          ..height = picture.height
          ..pixels = px
          ..pixelsLen = picture.pixels.length
          ..damage = d == null ? nullptr : rects
          ..damageCount = d == null ? -1 : d.length;
        final why = arena<Uint8>(512);
        final fn = _out._fn;
        if (fn == null) throw StateError('an encoder draws during an encode');
        final frame = _enc._raw.ref.frame.asFunction<
            int Function(Pointer<Void>, Pointer<c.nome_picture>, c.nome_write_fn, Pointer<Void>, Pointer<Uint8>, int)>();
        if (frame(_handle, p, fn, _out._user, why, 512) != 0) throw StateError(why.cast<Utf8>().toDartString());
      });

  @override
  int finish() => using((arena) {
        final written = arena<Int64>();
        final why = arena<Uint8>(512);
        final fn = _out._fn;
        if (fn == null) throw StateError('an encoder finishes during an encode');
        final finish = _enc._raw.ref.finish
            .asFunction<int Function(Pointer<Void>, c.nome_write_fn, Pointer<Void>, Pointer<Int64>, Pointer<Uint8>, int)>();
        if (finish(_handle, fn, _out._user, written, why, 512) != 0) throw StateError(why.cast<Utf8>().toDartString());
        return written.value;
      });

  @override
  void close() {
    final close = _enc._raw.ref.close;
    if (close != nullptr) close.asFunction<void Function(Pointer<Void>)>()(_handle);
  }
}

Picture _picture(c.nome_picture p) => Picture(
    p.index,
    p.span,
    p.time.cast<Utf8>().toDartString(),
    p.width,
    p.height,
    p.pixelsLen == 0 ? Uint8List(0) : p.pixels.asTypedList(p.pixelsLen),
    p.damageCount < 0
        ? null
        : [for (var i = 0; i < p.damageCount; i++) RasterRect(p.damage[i].x0, p.damage[i].y0, p.damage[i].x1, p.damage[i].y1)]);

/// A Dart encoder's callbacks (isolate-local), its sessions by handle, and the last thing it threw.
class _EncoderCallbacks {
  _EncoderCallbacks(this.encoder);

  final Encoder encoder;
  final out = EncoderOutput._();
  Object? thrown;
  final _sessions = <int, EncoderSession>{};
  var _next = 1;
  late final open = NativeCallable<c.NomeEncoderOpen>.isolateLocal(_open, exceptionalReturn: -1);
  late final frame = NativeCallable<c.NomeEncoderFrame>.isolateLocal(_frame, exceptionalReturn: -1);
  late final finish = NativeCallable<c.NomeEncoderFinish>.isolateLocal(_finish, exceptionalReturn: -1);
  late final notice = NativeCallable<c.NomeEncoderNotice>.isolateLocal(_notice);
  late final closeSession = NativeCallable<c.NomeEncoderClose>.isolateLocal(_close);

  int _fail(Object e, Pointer<Uint8> error, int errorCap) {
    thrown = e;
    final reason = utf8.encode(e is StateError ? e.message : e.toString());
    final len = reason.length < errorCap - 1 ? reason.length : errorCap - 1;
    error.asTypedList(errorCap).setRange(0, len, reason);
    error[len] = 0;
    return -1;
  }

  String _text(Pointer<Uint8> p) => p.cast<Utf8>().toDartString();

  int _open(Pointer<Void> user, Pointer<c.nome_stream_info> info, c.nome_write_fn write, Pointer<Void> writeUser,
      Pointer<Pointer<Void>> session, Pointer<Uint8> error, int errorCap) {
    try {
      final i = info.ref;
      final blobs = <Uint8List?>[
        for (var k = 0; k < i.audioSources; k++)
          i.audioBlobs[k].bytes == nullptr
              ? null
              : Uint8List.fromList(i.audioBlobs[k].bytes.asTypedList(i.audioBlobs[k].len)),
      ];
      final s = out._during(write, writeUser, () => encoder.open(
          StreamInfo(i.width, i.height, _text(i.fps), _text(i.start), _text(i.duration), i.frames, i.pictures, i.dpi, _text(i.format),
              audio: AudioPlan(i.audio == nullptr ? '' : _text(i.audio), blobs)),
          out));
      final id = _next++;
      _sessions[id] = s;
      session.value = Pointer<Void>.fromAddress(id);
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  int _frame(Pointer<Void> session, Pointer<c.nome_picture> picture, c.nome_write_fn write, Pointer<Void> writeUser,
      Pointer<Uint8> error, int errorCap) {
    try {
      out._during(write, writeUser, () => _sessions[session.address]!.frame(_picture(picture.ref)));
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  int _finish(Pointer<Void> session, c.nome_write_fn write, Pointer<Void> writeUser, Pointer<Int64> written, Pointer<Uint8> error,
      int errorCap) {
    try {
      written.value = out._during(write, writeUser, () => _sessions[session.address]!.finish());
      return 0;
    } catch (e) {
      return _fail(e, error, errorCap);
    }
  }

  void _notice(Pointer<Void> session, Pointer<Uint8> text, int length) {
    try {
      _sessions[session.address]?.notice(utf8.decode(text.asTypedList(length)));
    } catch (_) {
      // A notice is observational.
    }
  }

  void _close(Pointer<Void> session) {
    try {
      _sessions.remove(session.address)?.close();
    } catch (_) {
      // Nothing is called on the session afterwards.
    }
  }

  void dispose() {
    for (final f in [open, frame, finish, notice, closeSession]) {
      f.close();
    }
  }
}

/// A document and its timeline, read once ([Nome.scene]).
class Scene implements Finalizable {
  Scene._(this._raw, this._owner) {
    _finalizer.attach(this, _raw.cast(), detach: this);
  }

  static final _finalizer =
      NativeFinalizer(Native.addressOf<NativeFunction<Void Function(Pointer<c.nome_scene>)>>(c.nome_scene_free).cast());

  Pointer<c.nome_scene> _raw;
  final Nome _owner; // the engine's callbacks live there

  Pointer<c.nome_scene> get _live {
    if (_raw == nullptr || _owner._engine == nullptr) throw StateError('this Scene is closed');
    return _raw;
  }

  /// Every timeline diagnostic, errors first in file order.
  List<Diagnostic> get diagnostics => using((arena) {
        final n = arena<Int32>();
        final d = c.nome_scene_diagnostics(_live, n);
        try {
          String s(c.nome_str x) => x.ptr == nullptr || x.len <= 0 ? '' : utf8.decode(x.ptr.asTypedList(x.len), allowMalformed: true);
          return [
            for (var i = 0; i < n.value; i++)
              Diagnostic(s(d[i].name), s(d[i].severity), s(d[i].message), s(d[i].cue), s(d[i].pointer), d[i].line, d[i].col),
          ];
        } finally {
          c.nome_diagnostics_free(d, n.value);
        }
      });

  /// The authored size in CSS px (the timeline's size, else 1920x1080).
  ({int width, int height}) get size => using((arena) {
        final w = arena<Int32>(), h = arena<Int32>();
        c.nome_scene_size(_live, w, h);
        return (width: w.value, height: h.value);
      });

  static String _settings(Map<String, String> s) => s.entries.map((e) => '${e.key}=${e.value}\n').join();

  /// Renders [seq] and gives each picture to [each], in index order (premultiplied RGBA8). What [each] throws stops the
  /// sequence and is rethrown; a refusal or a breached limit (`frames`) is a [NomeException].
  void frames(Sequence seq, void Function(Picture picture) each, {Map<String, String> settings = const {}}) {
    Object? thrown;
    StackTrace? trace;
    _owner._media?.thrown = null;
    final callback = NativeCallable<c.NomePicture>.isolateLocal((Pointer<Void> _, Pointer<c.nome_picture> p) {
      try {
        each(_picture(p.ref));
        return 0;
      } catch (e, st) {
        thrown = e;
        trace = st;
        return 1;
      }
    }, exceptionalReturn: 1);
    try {
      final rc = using((arena) {
        final (rp, rn) = _utf8(seq.range, arena);
        final (fp, fn) = _utf8(seq.fps, arena);
        final (sp, sn) = _utf8(_settings(settings), arena);
        return c.nome_scene_frames(_live, rp, rn, fp, fn, sp, sn, callback.nativeFunction, nullptr);
      });
      if (thrown != null) Error.throwWithStackTrace(thrown!, trace!);
      if (rc < 0) throw _owner._renderFailure('the sequence was refused');
    } finally {
      callback.close();
    }
  }

  /// Renders [seq] through [encoder], its bytes handed to [write] as they are made; answers what the encoder says it
  /// wrote. Any encoder failure -- a throw in its open, frame or finish, or a [write] that throws -- is the
  /// [NomeException] `encoder-failed`, what was thrown its cause.
  int encode(Sequence seq, Encoder encoder, void Function(Uint8List chunk) write, {Map<String, String> settings = const {}}) {
    Object? writeThrown;
    final writer = NativeCallable<c.NomeWrite>.isolateLocal((Pointer<Void> _, Pointer<Uint8> bytes, int len) {
      try {
        write(Uint8List.fromList(bytes.asTypedList(len)));
        return 0;
      } catch (e) {
        writeThrown = e;
        return 1;
      }
    }, exceptionalReturn: 1);
    final callbacks = encoder is _BuiltinEncoder ? null : _EncoderCallbacks(encoder);
    _owner._media?.thrown = null;
    try {
      final n = using((arena) {
        final (rp, rn) = _utf8(seq.range, arena);
        final (fp, fn) = _utf8(seq.fps, arena);
        final (sp, sn) = _utf8(_settings(settings), arena);
        Pointer<c.nome_encoder> table;
        if (encoder is _BuiltinEncoder) {
          table = encoder._raw;
        } else {
          final caps = encoder.capabilities;
          table = arena<c.nome_encoder>();
          table.ref
            ..user = nullptr
            ..name = _utf8(encoder.name, arena).$1
            ..formats = _utf8(caps.formats.join(' '), arena).$1
            ..alpha = caps.alpha ? 1 : 0
            ..audio = caps.audio ? 1 : 0
            ..open = callbacks!.open.nativeFunction
            ..frame = callbacks.frame.nativeFunction
            ..finish = callbacks.finish.nativeFunction
            ..notice = callbacks.notice.nativeFunction
            ..close = callbacks.closeSession.nativeFunction;
        }
        return c.nome_scene_encode(_live, rp, rn, fp, fn, sp, sn, table, writer.nativeFunction, nullptr);
      });
      if (n < 0) {
        final e = _owner._renderFailure('the sequence was not encoded');
        final cause = callbacks?.thrown ?? writeThrown ?? e.cause;
        throw cause == null ? e : NomeException(e.message, kind: e.kind, cause: cause);
      }
      return n;
    } finally {
      writer.close();
      callbacks?.dispose();
    }
  }

  /// The audio plan of [seq] with every source's bytes (VT7): what an encoder that takes audio is opened with. Renders
  /// no frame. A refusal is a [NomeException].
  AudioPlan audio(Sequence seq) => using((arena) {
        final (rp, rn) = _utf8(seq.range, arena);
        final (fp, fn) = _utf8(seq.fps, arena);
        final blobs = arena<Pointer<c.nome_str>>();
        final count = arena<Int32>();
        _owner._media?.thrown = null;
        final j = c.nome_scene_audio(_live, rp, rn, fp, fn, blobs, count);
        if (j.ptr == nullptr || j.len <= 0) {
          c.nome_str_free(j);
          throw _owner._renderFailure('the audio plan was refused');
        }
        try {
          return AudioPlan(utf8.decode(j.ptr.asTypedList(j.len), allowMalformed: true), [
            for (var k = 0; k < count.value; k++) Uint8List.fromList(blobs.value[k].ptr.asTypedList(blobs.value[k].len)),
          ]);
        } finally {
          c.nome_str_free(j);
          c.nome_audio_blobs_free(blobs.value, count.value);
        }
      });

  /// Closes the scene's media sessions (a scene made with a [MediaDecoder] holds one a source) and frees the scene. A
  /// session whose `close` threw is the [NomeException] `media-decoder-failed`, thrown after the scene is freed.
  void close() {
    if (_raw == nullptr) return;
    _finalizer.detach(this);
    NomeException? failure;
    if (_owner._engine != nullptr) {
      _owner._media?.thrown = null;
      if (c.nome_scene_close(_raw) < 0) failure = _owner._renderFailure('a media session did not close');
    }
    c.nome_scene_free(_raw);
    _raw = nullptr;
    if (failure != null) throw failure;
  }
}
