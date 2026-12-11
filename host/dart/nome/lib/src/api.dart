// The Dart API over nome's C library (D1486): a config, an engine, render HTML to PDF bytes; every refusal is a NomeException.
import 'dart:convert';
import 'dart:ffi';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';

import 'bindings.dart' as c;

/// What nome refused, by name: a breached limit (SPEC 5.5), a refused document (SPEC 2.0.1), an unknown setting or a bad value.
/// [message] is nome's own sentence, the one every binding reports.
class NomeException implements Exception {
  NomeException(this.message, {this.kind = 'internal'});

  final String message;

  /// What kind of failure it is (D1484), the words every SDK uses: `limit`, `refused`, `tree`, `config`, `executor` or
  /// `internal` (a bug in nome), read from the C API's `nome_last_error_kind`. A kind the library did not give is `internal`.
  final String kind;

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
  });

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

/// An engine: configured once, then renders any number of documents. Call [close] when done (a finalizer frees it otherwise).
class Nome implements Finalizable {
  Nome._(this._engine);

  /// An engine for [config]. Throws [NomeException] when nome refuses a setting, limit, file root or pack.
  factory Nome([NomeConfig config = const NomeConfig()]) {
    final cfg = c.nome_config_new();
    _Packs? packs;
    try {
      _configure(cfg, config);
      if (config.packHandler != null) packs = _Packs(cfg, config.packHandler!);
      final eng = c.nome_engine_new(cfg);
      if (eng == nullptr) throw _failure('the engine was not made');
      final nome = Nome._(eng);
      nome._packs = packs;
      _finalizer.attach(nome, eng.cast(), detach: nome);
      return nome;
    } catch (_) {
      packs?.close();
      packs = null;
      rethrow;
    } finally {
      // With a pack handler the config lives on: its notes are read through it, and [close] frees it.
      if (packs == null) c.nome_config_free(cfg);
    }
  }

  _Packs? _packs;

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
      final pdf = c.nome_render(_engine, src, len, m, outLen);
      if (pdf == nullptr) throw _failure('the render produced no PDF');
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
        if (c.nome_render_to(_engine, src, len, m, callback.nativeFunction, nullptr) != 0) {
          throw _failure('the render wrote no PDF');
        }
      });
    } finally {
      callback.close();
    }
  }

  /// Free the engine. A closed engine refuses [render].
  void close() {
    if (_engine == nullptr) return;
    _finalizer.detach(this);
    c.nome_engine_free(_engine);
    _engine = nullptr;
    _packs?.close();
    _packs = null;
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
