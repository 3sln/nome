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
}

/// An engine: configured once, then renders any number of documents. Call [close] when done (a finalizer frees it otherwise).
class Nome implements Finalizable {
  Nome._(this._engine);

  /// An engine for [config]. Throws [NomeException] when nome refuses a setting, limit, file root or pack.
  factory Nome([NomeConfig config = const NomeConfig()]) {
    final cfg = c.nome_config_new();
    try {
      _configure(cfg, config);
      final eng = c.nome_engine_new(cfg);
      if (eng == nullptr) throw _failure('the engine was not made');
      final nome = Nome._(eng);
      _finalizer.attach(nome, eng.cast(), detach: nome);
      return nome;
    } finally {
      c.nome_config_free(cfg);
    }
  }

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

  /// Free the engine. A closed engine refuses [render].
  void close() {
    if (_engine == nullptr) return;
    _finalizer.detach(this);
    c.nome_engine_free(_engine);
    _engine = nullptr;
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
