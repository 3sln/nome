// The Dart package against the C bundle of `bb package --host c` (D1486): the examples' PDFs are the other bindings' bytes,
// refusals are NomeExceptions with nome's sentence, and the library is the version.edn release.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:nome/nome.dart';
import 'package:test/test.dart';

final _repo = Directory.current.uri.resolve('../../../');

String _read(String path) => File.fromUri(_repo.resolve(path)).readAsStringSync();

void main() {
  // VT5: a scene's sequence through the C library's picture callback and Encoder port: test/vt/seq-hold's pictures and
  // the built-in encoders' files are the bytes every host's driver prints (the fixture's `picture` and `encode` lines).
  test('a scene\'s pictures and the built-in gif, apng and png files are seq-hold\'s (VT5)', () {
    final expect_ = _read('test/vt/seq-hold/expect.txt').split('\n');
    final nome = Nome();
    addTearDown(nome.close);
    final scene = nome.scene(_read('test/vt/seq-hold/base.html'), timeline: _read('test/vt/seq-hold/timeline.json'));
    addTearDown(scene.close);
    expect(scene.size, (width: 160, height: 90));
    final pictures = <String>[];
    scene.frames(const Sequence(range: '0s..2.5s'), (p) => pictures.add('picture ${p.index} ${p.span} ${p.time} ${_fnv(p.pixels)}'));
    expect(pictures, expect_.where((l) => l.startsWith('picture ')).toList());
    final files = <String>[];
    for (final kind in ['gif', 'apng', 'png']) {
      final out = BytesBuilder();
      final n = scene.encode(const Sequence(range: '0s..2.5s'), Encoder.builtin(kind), out.add);
      final b = out.takeBytes();
      expect(n, b.length);
      files.add('encode $kind ${b.length} ${_fnv(b)}');
    }
    expect(files, expect_.where((l) => l.startsWith('encode ')).toList());
    final forwarded = BytesBuilder();
    scene.encode(const Sequence(range: '0s..2.5s'), _Forward('apng'), forwarded.add);
    final f = forwarded.takeBytes();
    expect('encode apng ${f.length} ${_fnv(f)}', files[1], reason: 'a Dart encoder forwarding to the built-in writes its bytes');
    final boom = StateError('enough');
    var seen = 0;
    expect(() => scene.frames(const Sequence(), (p) {
          seen++;
          if (p.index >= 7) throw boom;
        }), throwsA(same(boom)));
    expect(seen, 2);
    expect(() => scene.encode(const Sequence(), Encoder.builtin('gif'), (_) => throw StateError('disk full')),
        throwsA(isA<NomeException>().having((e) => e.message, 'message', startsWith('encoder-failed:')).having((e) => e.kind, 'kind', 'refused')));
    expect(() => Encoder.builtin('mp4'), throwsA(isA<NomeException>().having((e) => e.kind, 'kind', 'config')));
  });

  test('scene diagnostics are the fixtures\', and a refused timeline\'s sequence is refused by name (VT5)', () {
    final nome = Nome();
    addTearDown(nome.close);
    for (final fx in ['missing', 'refused']) {
      final scene = nome.scene(_read('test/vt/$fx/base.html'), timeline: _read('test/vt/$fx/timeline.json'));
      addTearDown(scene.close);
      expect([for (final d in scene.diagnostics) 'diag ${d.severity} ${d.name} ${d.cue} ${d.pointer} ${d.line} ${d.col} ${d.message}'],
          _read('test/vt/$fx/expect.txt').split('\n').where((l) => l.startsWith('diag ')).toList());
    }
    final refused = nome.scene(_read('test/vt/refused/base.html'), timeline: _read('test/vt/refused/timeline.json'));
    addTearDown(refused.close);
    expect(() => refused.encode(const Sequence(range: '0s..1s'), Encoder.builtin('gif'), (_) {}),
        throwsA(isA<NomeException>().having((e) => e.message, 'message', startsWith('${RegExp(r'^refused (vt-[a-z-]+):', multiLine: true).firstMatch(_read('test/vt/refused/expect.txt'))![1]}:'))));
  });

  // The `encoder` scenario of `bb limits`, word for word: its agree line is read from kin/scripts/limits.
  test('the encoder scenario: encoder-failed, the frames limit, serial pictures, a reusable scene (VT5)', () {
    final want = RegExp(r'^ *"(refused:encoder-failed[^"]*)"$', multiLine: true).firstMatch(_read('kin/scripts/limits'))![1];
    expect(_encoderScenario(), want);
  });

  // VT6: the MediaDecoder port through the C library's decoder table: the test-pattern decoder (kin/scripts/driver.go's
  // testDecoder, in integers) draws test/vt/media-seq's pictures and the built-in files -- the fixture's `picture` and
  // `encode` lines -- and a session whose close throws is media-decoder-failed from Scene.close.
  test('a MediaDecoder draws media-seq\'s pictures and files (VT6)', () {
    final want = _read('test/vt/media-seq/expect.txt').split('\n').where((l) => l.startsWith('picture ') || l.startsWith('encode ')).toList();
    final decoder = _TestDecoder();
    final root = Directory.fromUri(_repo.resolve('test/vt/media-seq')).path;
    final nome = Nome(NomeConfig(baseUrl: 'file://$root/', fileRoot: root, mediaDecoder: decoder));
    addTearDown(nome.close);
    final scene = nome.scene(_read('test/vt/media-seq/base.html'), timeline: _read('test/vt/media-seq/timeline.json'));
    final got = <String>[];
    scene.frames(const Sequence(range: '0s..1.2s'), (p) => got.add('picture ${p.index} ${p.span} ${p.time} ${_fnv(p.pixels)}'));
    for (final kind in ['gif', 'apng', 'png']) {
      final out = BytesBuilder();
      scene.encode(const Sequence(range: '0s..1.2s'), Encoder.builtin(kind), out.add);
      final b = out.takeBytes();
      got.add('encode $kind ${b.length} ${_fnv(b)}');
    }
    expect(got, want);
    expect(decoder.opened, 1, reason: 'one session a source');
    expect(decoder.closed, 0);
    scene.close();
    expect(decoder.closed, 1, reason: 'closing the scene closes its sessions');
    final again = nome.scene(_read('test/vt/media-seq/base.html'), timeline: _read('test/vt/media-seq/timeline.json'));
    again.frames(const Sequence(range: '0s..0.1s'), (_) {});
    decoder.failClose = true;
    expect(again.close, throwsA(isA<NomeException>()
        .having((e) => e.kind, 'kind', 'refused')
        .having((e) => e.message, 'message', startsWith('media-decoder-failed:'))
        .having((e) => e.message, 'message', contains('cannot be closed'))));
  });

  // The `decoder` scenario of `bb limits`, word for word: its agree line is read from kin/scripts/limits.
  test('the decoder scenario: media-decoder-failed, a reusable scene, media-bytes bounds (VT6)', () {
    final want = RegExp(r'^ *"(refused:media-decoder-failed[^"]*)"$', multiLine: true).firstMatch(_read('kin/scripts/limits'))![1];
    expect(_decoderScenario(), want);
  });

  test('the library is the version.edn release (stamped, not the placeholder)', () {
    final want = RegExp(r'\{:version "([^"]+)"\}').firstMatch(_read('version.edn'))![1];
    expect(Nome.version, want);
  });

  test('a partial raster backend draws flat paint and falls back for gradients', () {
    const flat = '<style>@page{size:24px 24px;margin:0}body{margin:0}</style><div style="height:24px;background:red"></div>';
    final gradient = flat.replaceFirst('background:red', 'background:linear-gradient(red,blue)');
    const settings = {'output-format': 'png'};
    final reference = Nome(const NomeConfig(settings: settings));
    addTearDown(reference.close);
    final backend = _Partial();
    final nome = Nome(NomeConfig(settings: settings, rasterBackend: backend));
    addTearDown(nome.close);
    expect(nome.render(flat), isNot(reference.render(flat)));
    expect(nome.render(gradient), reference.render(gradient));
    expect(backend.calls, 1);
    expect(backend.opened, 2);
    expect(backend.closed, 2, reason: 'a session is opened and closed once a render');
    expect(backend.notices, hasLength(2));
    expect(backend.notices.first, contains('drawn by the raster backend'));
    expect(backend.notices.last, contains('lacks gradient-linear'));
    backend.failDraw = true;
    expect(() => nome.render(flat), throwsA(isA<NomeException>()
        .having((e) => e.kind, 'kind', 'refused')
        .having((e) => e.message, 'message', startsWith('raster-backend-failed:'))
        .having((e) => e.cause, 'cause', same(backend.failure))));
    expect(backend.closed, backend.opened, reason: 'a session whose render failed is closed');
    backend.failDraw = false;
    backend.failOpen = true;
    expect(() => nome.render(flat), throwsA(isA<NomeException>()
        .having((e) => e.message, 'message', startsWith('raster-backend-failed:'))
        .having((e) => e.message, 'message', contains('cannot open'))));
    backend.failOpen = false;
    expect(nome.render(flat), isNot(reference.render(flat)));
  });

  test('a raster backend is given an image before the unit that draws it', () {
    const image = '<style>@page{size:40px 40px;margin:0}body{margin:0}img{display:block;width:40px;height:40px}</style>'
        '<img src="data:image/svg+xml,%3Csvg xmlns=\'http://www.w3.org/2000/svg\' width=\'4\' height=\'4\'%3E%3Crect width=\'4\' height=\'2\' fill=\'%2300f\'/%3E%3C/svg%3E">';
    final backend = _Partial(['fill', 'transform', 'clip', 'image', 'picture']);
    final nome = Nome(NomeConfig(settings: const {'output-format': 'png'}, rasterBackend: backend));
    addTearDown(nome.close);
    nome.render(image);
    expect(backend.defined, isNotEmpty);
    expect(backend.definedBeforeRender, isTrue);
  });

  test('a breached limit is a NomeException naming the limit', () {
    final nome = Nome(const NomeConfig(limits: {'nodes': 1}));
    expect(
      () => nome.render(_read('examples/invoice/index.html')),
      throwsA(isA<NomeException>().having((e) => e.message, 'message', contains('nodes')).having((e) => e.kind, 'kind', 'limit')),
    );
    nome.close();
  });

  for (final example in ['invoice', 'report']) {
    test('$example: the same bytes as examples/$example/output.pdf (every binding renders these)', () {
      final pdf = renderPdf(_read('examples/$example/index.html'));
      expect(pdf, File.fromUri(_repo.resolve('examples/$example/output.pdf')).readAsBytesSync());
    });
  }

  test('renderTo hands over render\'s bytes; a writer that throws is sink-failed (BG1a)', () {
    final nome = Nome();
    final html = _read('examples/report/index.html');
    final want = nome.render(html);
    final got = BytesBuilder();
    var chunks = 0;
    nome.renderTo(html, (chunk) {
      chunks++;
      got.add(chunk);
    });
    expect(got.takeBytes(), want);
    expect(chunks, greaterThan(0));
    expect(
      () => nome.renderTo(html, (_) => throw const FileSystemException('disk full')),
      throwsA(isA<NomeException>().having((e) => e.message, 'message', startsWith('sink-failed:')).having((e) => e.kind, 'kind', 'refused')),
    );
    expect(nome.render(html), want);
    nome.close();
  });

  test('one engine renders twice, the same bytes; a closed one refuses', () {
    final nome = Nome();
    final html = _read('examples/invoice/index.html');
    final a = nome.render(html);
    expect(nome.render(html), a);
    nome.close();
    nome.close();
    expect(() => nome.render(html), throwsStateError);
  });

  test('a setting changes the bytes: pdf-ua=yes tags the document', () {
    final html = _read('examples/invoice/index.html');
    final tagged = renderPdf(html, config: const NomeConfig(settings: {'pdf-ua': 'yes'}));
    expect(String.fromCharCodes(tagged).contains('/StructTreeRoot'), isTrue);
    expect(String.fromCharCodes(renderPdf(html, config: const NomeConfig(settings: {'pdf-ua': 'no'}))).contains('/StructTreeRoot'), isFalse);
  });

  test('a stylesheet is applied: the page is not the default one', () {
    final html = _read('examples/invoice/index.html');
    final plain = renderPdf(html);
    final styled = renderPdf(html, config: const NomeConfig(stylesheets: [Stylesheet('html { background: rgb(200, 0, 0) !important }', origin: SheetOrigin.user)]));
    expect(styled, isNot(plain));
  });

  test('an unknown setting is a NomeException naming it', () {
    expect(
      () => Nome(const NomeConfig(settings: {'no-such-setting': 'x'})),
      throwsA(isA<NomeException>().having((e) => e.message, 'message', contains('no-such-setting')).having((e) => e.kind, 'kind', 'config')),
    );
  });

  test('a refused document is kind refused', () {
    final nome = Nome(const NomeConfig(settings: {'pdf-ua': 'yes'}));
    expect(
      () => nome.render('<!doctype html><html><body><p>no title</p></body></html>'),
      throwsA(isA<NomeException>().having((e) => e.kind, 'kind', 'refused').having((e) => e.message, 'message', contains('pdf-profile-lang'))),
    );
    nome.close();
  });

  // D1488: the pack handler (D1462's, which this package lacked) and the press profile pack. No network and no cache:
  // the handler declines or provides, and nome's own catalogue pins the real FOGRA51 profile, which no test bytes match.
  const pdfx = '<!doctype html><meta name="dcterms.created" content="2026-12-03T10:00:00Z">'
      '<meta name="dcterms.modified" content="2026-12-03T10:00:00Z"><p style="color: red">x</p>';
  test('a PDF/X job with no output intent asks for the FOGRA51 pack; declined, the refusal names it', () {
    final asked = <String>[];
    final states = <int>[];
    final nome = Nome(NomeConfig(settings: const {'pdf-x': 'PDF/X-4'}, packHandler: PackHandler(mode: PacksMode.cache, cacheDir: '',
        onPackNeeded: (r) {
          asked.add('${r.pack} ${r.kind} ${r.tag} ${r.redistributable} ${r.urls.length}');
          return const PackDecision.decline();
        }, onPackStatus: (s) => states.add(s.state))));
    expect(() => nome.render(pdfx),
        throwsA(isA<NomeException>().having((e) => e.message, 'message', allOf(contains('pdfx-needs-output-intent'), contains('(icc/fogra51)')))));
    expect(asked, ['icc/fogra51 icc FOGRA51 false 2']);
    expect(states, [6]);
    expect(nome.takePackNotes().single, startsWith('pack-declined:icc/fogra51; fallback: no output intent'));
    expect(nome.packSummary(), 'packs: 1 requested, 0 served (0 cached), 1 declined, 0 failed, 0 unanswered');
    nome.close();
  });

  test('a source is read by offset and checked against the pins; one too large is refused before a byte is read', () {
    var reads = 0;
    final wrong = _Source(Uint8List(1000), () => reads++);
    final nome = Nome(NomeConfig(settings: const {'pdf-x': 'PDF/X-4'}, packHandler: PackHandler(mode: PacksMode.cache, cacheDir: '',
        onPackNeeded: (r) => PackDecision.provideSource(wrong))));
    expect(() => nome.render(pdfx), throwsA(isA<NomeException>()));
    expect(reads, greaterThan(0));
    expect(nome.takePackNotes().single, startsWith('pack-provide-failed:icc/fogra51: size mismatch'));
    nome.close();
    reads = 0;
    final huge = _Source(Uint8List(8), () => reads++, size: 1 << 40);
    final big = Nome(NomeConfig(settings: const {'pdf-x': 'PDF/X-4'}, packHandler: PackHandler(mode: PacksMode.cache, cacheDir: '',
        onPackNeeded: (r) => PackDecision.provideSource(huge))));
    expect(() => big.render(pdfx), throwsA(isA<NomeException>()));
    expect(reads, 0);
    expect(big.takePackNotes().single, contains('source-too-large'));
    big.close();
  });

  test('the embedder\'s output intent: nothing is asked', () {
    var asked = 0;
    final profile = File.fromUri(_repo.resolve('test/icc/cmyk-lut16.icc')).readAsBytesSync();
    final pdf = renderPdf(pdfx, config: NomeConfig(settings: const {'pdf-x': 'PDF/X-4'}, outputIntent: profile,
        packHandler: PackHandler(mode: PacksMode.cache, cacheDir: '', onPackNeeded: (r) {
          asked++;
          return const PackDecision.decline();
        })));
    expect(asked, 0);
    expect(String.fromCharCodes(pdf).contains('/GTS_PDFX'), isTrue);
  });

  // BG3b (D1706): expanders and generators over the C API, in the words of the other hosts' generator checks.
  const head = '<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style>'
      '<table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>';
  const tail = '</tbody></table>';
  String row(int i) => '<tr><td>Account $i</td><td class="n">${i * 37 % 1000}</td></tr>';
  String doc(String body) => '<!doctype html><html lang="en"><head><title>Ledger</title></head><body><h1>Report</h1>$body<p>End.</p></body></html>';
  const medium = Medium(inlineSize: 19200, firstRoom: 12800, nextRoom: 16000);
  final dsd = doc('<x-ledger><template shadowrootmode="open">$head${List.generate(300, row).join()}$tail</template></x-ledger>');
  const plain = NomeConfig(settings: {'pdf-ua': 'no'});

  test('an expander\'s shadow root is the declarative shadow root\'s bytes; one that throws is its cause', () {
    final want = renderPdf(dsd, config: plain, medium: medium);
    final cfg = NomeConfig(settings: const {'pdf-ua': 'no'}, expanders: {
      'x-ledger': (ctx) => ExpanderAnswer(shadow: '$head${List.generate(300, row).join()}$tail', state: ctx.tagName),
    });
    expect(renderPdf(doc('<x-ledger></x-ledger>'), config: cfg, medium: medium), want);
    final boom = StateError('no table');
    final failing = NomeConfig(expanders: {'x-ledger': (_) => throw boom});
    expect(() => renderPdf(doc('<x-ledger></x-ledger>'), config: failing, medium: medium),
        throwsA(isA<NomeException>().having((e) => e.message, 'message', contains('no table')).having((e) => e.cause, 'cause', same(boom))));
  });

  test('a generator is its rows as declarative shadow DOM; failures and limits by name, close once (BG3b)', () {
    final want = renderPdf(dsd, config: plain, medium: medium);
    final log = _Log();
    NomeConfig cfg(_Plan plan, [Map<String, int> limits = const {}]) => NomeConfig(settings: const {'pdf-ua': 'no'}, limits: limits, generators: {
          'x-ledger': Generator((ctx) {
            log.opens++;
            if (plan.failOpen) throw const _Said('no connection');
            return GeneratorFrame(head: head, tail: tail, rows: _Ledger(plan, log, row));
          }, token: 'ledger@1'),
        });
    final nome = Nome(cfg(_Plan(300)));
    final got = nome.render(doc('<x-ledger></x-ledger>'), medium: medium);
    final streamed = BytesBuilder();
    nome.renderTo(doc('<x-ledger></x-ledger>'), streamed.add, medium: medium);
    expect(got, want);
    expect(streamed.takeBytes(), want);
    expect((log.nexts, log.closes), (16, 2));
    String word(String label, String? place, String? cause, _Plan plan, int wantCloses, [Map<String, int> limits = const {}]) {
      log.closes = 0;
      final n = Nome(cfg(plan, limits));
      var w = label;
      try {
        n.render(doc('<x-ledger></x-ledger>'), medium: medium);
        w += ':no-error:';
      } on NomeException catch (e) {
        final lim = RegExp(r'^the (.*?) limit is ').firstMatch(e.message);
        w += ':${e.kind}:${lim != null ? lim[1]!.replaceAll(' ', '-') : e.message.split(':').first}';
        if (place != null && e.message.contains(place)) w += ':named';
        if (cause != null && e.cause is _Said && (e.cause as _Said).what == cause) w += ':cause';
      } finally {
        n.close();
      }
      return '$w:closes=${log.closes}${log.closes == wantCloses ? '' : '(wrong)'}';
    }

    final words = [
      word('next', 'the generator for <x-ledger> failed at chunk 2: cursor lost', 'cursor lost', _Plan(300, failAt: 2), 1),
      word('open', 'the generator for <x-ledger> failed opening: no connection', 'no connection', _Plan(300, failOpen: true), 0),
      word('close', 'the generator for <x-ledger> failed closing: close refused', 'close refused', _Plan(300, failClose: true), 1),
      word('bytes', null, null, _Plan(300), 1, const {'generated-bytes': 2000}),
      word('gas', null, null, _Plan(0, endless: true), 1, const {'work': 1}),
    ];
    expect(words.join(' '),
        'next:refused:generator-failed:named:cause:closes=1 open:refused:generator-failed:named:cause:closes=0 close:refused:generator-failed:named:cause:closes=1 '
        'bytes:limit:generated-bytes:closes=1 gas:limit:work:closes=1');
    expect(nome.render(doc('<x-ledger></x-ledger>'), medium: medium), want);
    nome.close();
  });
}

class _Log {
  int opens = 0, nexts = 0, closes = 0;
}

class _Plan {
  _Plan(this.n, {this.failAt = -1, this.endless = false, this.failClose = false, this.failOpen = false});

  final int n, failAt;
  final bool endless, failClose, failOpen;
}

/// An error whose words are exactly its text.
class _Said implements Exception {
  const _Said(this.what);

  final String what;

  @override
  String toString() => what;
}

class _Ledger implements GeneratorRows {
  _Ledger(this.plan, this.log, this.row);

  final _Plan plan;
  final _Log log;
  final String Function(int) row;
  int at = 0, calls = 0;

  @override
  String? next(int want) {
    log.nexts++;
    if (calls++ == plan.failAt) throw const _Said('cursor lost');
    if (plan.endless) return '';
    if (at >= plan.n) return null;
    final b = StringBuffer();
    for (var k = 0; k < want && at < plan.n; k++) {
      b.write(row(at++));
    }
    return b.toString();
  }

  @override
  void close() {
    log.closes++;
    if (plan.failClose) throw const _Said('close refused');
  }
}

/// A [PackSource] over bytes that counts its reads; [size] may claim more than it holds.
class _Source implements PackSource {
  _Source(this.bytes, this.counted, {int? size}) : size = size ?? bytes.length;

  final Uint8List bytes;
  final void Function() counted;
  @override
  final int size;

  @override
  int readAt(int offset, Uint8List buffer) {
    counted();
    if (offset >= bytes.length) return 0;
    final n = buffer.length < bytes.length - offset ? buffer.length : bytes.length - offset;
    buffer.setRange(0, n, bytes, offset);
    return n;
  }
}

class _Partial extends RasterBackend {
  _Partial([this.capabilities = const ['fill', 'transform']]);

  @override
  final List<String> capabilities;
  @override
  String get name => 'partial';
  final failure = StateError('the fake rasterizer stopped');
  final notices = <String>[];
  final defined = <int>[];
  var calls = 0, opened = 0, closed = 0;
  var failDraw = false, failOpen = false;
  var definedBeforeRender = true;

  @override
  RasterSession open() {
    if (failOpen) throw StateError('the fake backend cannot open');
    opened++;
    return _PartialSession(this);
  }
}

class _PartialSession extends RasterSession {
  _PartialSession(this.b);

  final _Partial b;
  @override
  void define(RasterResource resource) {
    b.defined.add(resource.id);
  }

  @override
  void render(RasterUnit unit, Uint8List dst) {
    b.calls++;
    if (b.failDraw) throw b.failure;
    final header = ByteData.sublistView(unit.tape);
    expect(header.getInt32(4, Endian.little), 3);
    expect(header.getInt32(12, Endian.little), unit.width);
    expect(header.getInt32(16, Endian.little), unit.height);
    expect(header.getInt32(20, Endian.little), unit.dpi);
    expect(unit.format.sample, 'u8');
    expect(unit.damage, isNull);
    expect(dst.length, unit.width * unit.height * 4);
    for (var i = 0; i < dst.length; i += 4) {
      dst[i + 1] = 255;
      dst[i + 3] = 255;
    }
    if (b.defined.isEmpty && b.capabilities.contains('image')) b.definedBeforeRender = false;
  }

  @override
  void notice(String sentence) => b.notices.add(sentence);

  @override
  void close() => b.closed++;
}

String _fnv(List<int> b) {
  var h = 0xcbf29ce484222325;
  for (final c in b) {
    h ^= c;
    h *= 0x100000001b3;
  }
  return (h >>> 32).toRadixString(16).padLeft(8, '0') + (h & 0xffffffff).toRadixString(16).padLeft(8, '0');
}

const _encoderDoc = '<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"duration":"2s","cues":['
    '{"id":"a","at":"0.5s","op":"class","target":"#b","add":"on"},'
    '{"id":"t","at":"1.2s","op":"text","target":"#b","text":"two"}]}</script>'
    '<style>body{margin:0}p{margin:0;font-size:12px}.on{color:red}</style></head><body><p id="b">one</p></body></html>';

/// `kind:name`: the name the sentence's first word, or a limit's (`the NAME limit is`).
String _word(NomeException e) {
  final m = e.message;
  final name = m.startsWith('the ') && m.contains(' limit is ') ? m.substring(4, m.indexOf(' ', 4)) : m.split(RegExp('[: ]')).first;
  return '${e.kind}:$name';
}

String _encoderScenario() {
  final nome = Nome(), limitedNome = Nome(const NomeConfig(limits: {'frames': 5})), wideNome = Nome(const NomeConfig(threads: 4));
  try {
    final sc = nome.scene(_encoderDoc), limited = limitedNome.scene(_encoderDoc), wide = wideNome.scene(_encoderDoc);
    Uint8List gif(Scene s) {
      final out = BytesBuilder();
      s.encode(const Sequence(), Encoder.builtin('gif'), out.add);
      return out.takeBytes();
    }

    String attempt(Scene s, Encoder e) {
      try {
        s.encode(const Sequence(), e, (_) {});
        return 'no-error';
      } on NomeException catch (x) {
        return _word(x);
      }
    }

    final first = gif(sc);
    final words = <String>[attempt(sc, _Probe(failOpen: true)), attempt(sc, _Probe(failAt: 7))];
    final l = _Probe();
    final r = attempt(limited, l);
    words.add(l.next == 0 ? r : 'framed-past-the-limit(${l.next})');
    final w = _Probe();
    final rw = attempt(wide, w);
    words.add(rw == 'no-error' && w.order && w.next == w.frames && w.frames == 20 && w.finished == 1 && w.closed == 1
        ? 'serial'
        : 'not-serial($rw order=${w.order} next=${w.next} frames=${w.frames} finished=${w.finished} closed=${w.closed})');
    bool same(Uint8List a, Uint8List b) => a.length == b.length && [for (var i = 0; i < a.length; i++) a[i] == b[i]].every((x) => x);
    words.add(first.length > 100 && same(gif(sc), first) && same(gif(wide), first) ? 'reused' : 'not-reused');
    // VT-175: a callback may call its own scene -- a nested one-picture sequence and the diagnostics -- and gets what the
    // same call gets outside.
    Uint8List one() {
      final out = BytesBuilder();
      sc.frames(const Sequence(range: '0.5s..0.6s'), (p) => out.add(p.pixels));
      return out.takeBytes();
    }

    final want = one(), ok = 'ok ${sc.diagnostics.length}';
    var calls = 0;
    var inner = 'not-called';
    try {
      sc.frames(const Sequence(), (_) {
        if (++calls != 1) return;
        try {
          inner = same(one(), want) ? 'ok ${sc.diagnostics.length}' : 'another-frame';
        } on NomeException catch (x) {
          inner = _word(x);
        }
      });
      words.add(want.isNotEmpty && calls > 1 && inner == ok ? 'reentrant' : 'not-reentrant($inner $calls)');
    } on NomeException catch (x) {
      words.add('not-reentrant(${_word(x)})');
    }
    words.addAll(_audioArms(nome));
    for (final s in [sc, limited, wide]) {
      s.close();
    }
    return words.join(' ');
  } finally {
    nome.close();
    limitedNome.close();
    wideNome.close();
  }
}

String _audioDoc(String src) => '<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"16x16","fps":10,"duration":"1s","cues":['
    '{"id":"p","at":"0.5s","op":"pause","target":"#a"}]}</script></head><body><audio id="a" src="$src" autoplay></audio></body></html>';

int _count(String hay, String needle) => needle.allMatches(hay).length;

/// VT7's audio arms of the `encoder` scenario: `audio`, `dropped-once`, `unloaded` (kin/scripts/limits.go's audioArms).
List<String> _audioArms(Nome nome) {
  int dropped(Scene s, String name) => s.diagnostics.where((d) => d.name == name).length;
  final words = <String>[];
  final sc = nome.scene(_audioDoc('data:,tone'));
  final want = sc.audio(const Sequence());
  final p = _AudioProbe();
  sc.encode(const Sequence(), p, (_) {});
  final g = p.plan!;
  words.add(g.json == want.json &&
          g.blobs.length == 1 &&
          g.blobs[0] != null &&
          utf8.decode(g.blobs[0]!) == 'tone' &&
          want.blobs.length == 1 &&
          utf8.decode(want.blobs[0]!) == 'tone' &&
          _count(g.json, '"element":') == 1 &&
          g.json.contains('"samples": 48000') &&
          g.json.contains('"length": 24000') &&
          g.json.contains('"muted": false')
      ? 'audio'
      : 'not-audio(${g.blobs.length} ${g.json.length})');
  final quiet = nome.scene(_audioDoc('data:,tone'));
  for (var i = 0; i < 2; i++) {
    quiet.encode(const Sequence(), Encoder.builtin('gif'), (_) {});
  }
  words.add(dropped(quiet, 'vt-audio-dropped') == 1 && dropped(sc, 'vt-audio-dropped') == 0
      ? 'dropped-once'
      : 'not-dropped-once(${dropped(quiet, 'vt-audio-dropped')} ${dropped(sc, 'vt-audio-dropped')})');
  final gone = nome.scene(_audioDoc('https://nowhere.test/a.wav'));
  final q = _AudioProbe();
  gone.encode(const Sequence(), q, (_) {});
  final qp = q.plan!;
  words.add(qp.blobs.isEmpty && _count(qp.json, '"element":') == 0 && dropped(gone, 'vt-media-load') == 1 && qp.json.contains('"samples": 48000')
      ? 'unloaded'
      : 'not-unloaded(${qp.blobs.length} ${dropped(gone, 'vt-media-load')})');
  for (final s in [sc, quiet, gone]) {
    s.close();
  }
  return words;
}

/// An encoder that takes audio and keeps the plan it is opened with.
class _AudioProbe extends Encoder {
  AudioPlan? plan;

  @override
  String get name => 'audio-probe';

  @override
  EncoderCapabilities get capabilities => const EncoderCapabilities(audio: true);

  @override
  EncoderSession open(StreamInfo info, EncoderOutput out) {
    plan = info.audio;
    return _ProbeSession(_Probe());
  }
}

/// kin/scripts/limits.rs's probe encoder: fails to open, or at frame [failAt]; checks the pictures arrive in order.
class _Probe extends Encoder {
  _Probe({this.failOpen = false, this.failAt});

  final bool failOpen;
  final int? failAt;
  var next = 0, frames = 0, finished = 0, closed = 0;
  var order = false;

  @override
  String get name => 'probe';

  @override
  EncoderCapabilities get capabilities => const EncoderCapabilities();

  @override
  EncoderSession open(StreamInfo info, EncoderOutput out) {
    if (failOpen) throw StateError('no codec');
    frames = info.frames;
    order = true;
    return _ProbeSession(this);
  }
}

class _ProbeSession extends EncoderSession {
  _ProbeSession(this.p);

  final _Probe p;

  @override
  void frame(Picture f) {
    if (f.index != p.next || f.span < 1 || f.pixels.length != f.width * f.height * 4) p.order = false;
    p.next = f.index + f.span;
    if (p.failAt != null && f.index >= p.failAt!) throw StateError('disk full');
  }

  @override
  int finish() {
    p.finished++;
    return 0;
  }

  @override
  void close() => p.closed++;
}

/// A Dart encoder of its own over a built-in one: the trampolines both ways.
class _Forward extends Encoder {
  _Forward(String kind) : _in = Encoder.builtin(kind);

  final Encoder _in;

  @override
  String get name => 'forward';

  @override
  EncoderCapabilities get capabilities => _in.capabilities;

  @override
  EncoderSession open(StreamInfo info, EncoderOutput out) => _in.open(info, out);
}

/// The test-pattern decoder (the spec is the comment above `testDecoder` in kin/scripts/driver.go), in integers.
class _TestDecoder extends MediaDecoder {
  var opened = 0, closed = 0;
  var failClose = false;

  @override
  String get name => 'test';

  @override
  List<String> get capabilities => const ['video'];

  @override
  MediaSession open(Uint8List blob, String url) {
    final lines = String.fromCharCodes(blob).split('\n');
    if (lines.isEmpty || lines.first.trim() != 'nome-test-media 1') throw StateError('$url is not test media');
    final m = _TestMedia(this);
    for (final l in lines.skip(1)) {
      final f = l.trim().split(RegExp(r'\s+'));
      if (f.length < 2) continue;
      switch (f[0]) {
        case 'size':
          final wh = f[1].split('x');
          m.w = int.parse(wh[0]);
          m.h = int.parse(wh[1]);
        case 'fps':
          final nd = f[1].split('/');
          m.fpsN = int.parse(nd[0]);
          m.fpsD = nd.length > 1 ? int.parse(nd[1]) : 1;
        case 'frames':
          m.frames = int.parse(f[1]);
        case 'audio':
          m.audio = f[1] == '1';
        case 'fail':
          if (f[1] == 'open') throw StateError('the test media says it cannot be opened');
          if (f[1] == 'frame' && f.length > 2) m.failFrame = int.parse(f[2]);
      }
    }
    if (m.w <= 0 || m.h <= 0 || m.fpsN <= 0 || m.fpsD <= 0 || m.frames <= 0) throw StateError('$url lacks a size, fps or frames');
    opened++;
    return m;
  }
}

class _TestMedia extends MediaSession {
  _TestMedia(this.d);

  final _TestDecoder d;
  var w = 0, h = 0, fpsN = 10, fpsD = 1, frames = 0, failFrame = -1;
  var audio = false;

  @override
  MediaInfo get info => MediaInfo(
      duration: '${frames * fpsD}/${fpsN}s', width: w, height: h, fps: '$fpsN/$fpsD', hasAudio: audio);

  /// An exact `N/Ds` or decimal `2.5s` time as num/den.
  static (int, int) _ratio(String t) {
    t = t.endsWith('s') ? t.substring(0, t.length - 1) : t;
    if (t.contains('/')) {
      final p = t.split('/');
      return (int.parse(p[0]), int.parse(p[1]));
    }
    final p = t.split('.');
    final frac = p.length > 1 ? p[1] : '';
    var den = 1;
    for (var i = 0; i < frac.length; i++) {
      den *= 10;
    }
    return (int.parse(p[0] + frac), den);
  }

  @override
  MediaFrame frame(MediaRequest req) {
    final (tn, td) = _ratio(req.time);
    var n = tn * fpsN ~/ (td * fpsD);
    if (n < 0) n = 0;
    if (n >= frames) n = frames - 1;
    if (failFrame >= 0 && n >= failFrame) throw StateError('the test media says frame $n cannot be decoded');
    var fw = req.width, fh = req.height;
    if (fw <= 0 || fh <= 0) {
      fw = w;
      fh = h;
    }
    final px = Uint8List(fw * fh * 4);
    final bar = n * w ~/ frames, bw = w ~/ 16 > 1 ? w ~/ 16 : 1;
    final dw = w - 1 > 1 ? w - 1 : 1, dh = h - 1 > 1 ? h - 1 : 1;
    for (var y = 0; y < fh; y++) {
      for (var x = 0; x < fw; x++) {
        final xx = x * w ~/ fw, yy = y * h ~/ fh, i = (y * fw + x) * 4;
        var r = n * 37 % 256, g = xx * 255 ~/ dw, b = yy * 255 ~/ dh;
        if (xx >= bar && xx < bar + bw) r = g = b = 255;
        px[i] = r;
        px[i + 1] = g;
        px[i + 2] = b;
        px[i + 3] = 255;
      }
    }
    return MediaFrame('${n * fpsD}/${fpsN}s', fw, fh, px);
  }

  @override
  void close() {
    d.closed++;
    if (d.failClose) throw StateError('the test media cannot be closed');
  }
}

/// kin/scripts/limits.go's probe decoder: fails to open, at the media time [failAt], or answers a byte too many.
class _ProbeDecoder extends MediaDecoder {
  _ProbeDecoder({this.failOpen = false, this.badSize = false, this.failAt});

  final bool failOpen, badSize;
  final String? failAt;

  @override
  String get name => 'probe';

  @override
  List<String> get capabilities => const ['video'];

  @override
  MediaSession open(Uint8List blob, String url) {
    if (failOpen) throw StateError('no codec');
    return _ProbeMedia(this);
  }
}

class _ProbeMedia extends MediaSession {
  _ProbeMedia(this.p);

  final _ProbeDecoder p;

  @override
  MediaInfo get info => const MediaInfo(duration: '4s', width: 16, height: 12);

  @override
  MediaFrame frame(MediaRequest req) {
    if (p.failAt != null && req.time == p.failAt) throw StateError('corrupt frame');
    final px = Uint8List(req.width * req.height * 4 + (p.badSize ? 1 : 0));
    for (var i = 0; i < px.length; i++) {
      px[i] = i * 7 & 255;
    }
    for (var i = 3; i < px.length; i += 4) {
      px[i] = 255;
    }
    return MediaFrame(req.time, req.width, req.height, px);
  }
}

const _decoderDoc = '<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"cues":['
    '{"id":"gone","at":"1s","op":"remove","target":"#v"}]}</script>'
    '<style>body{margin:0}video{width:32px;height:24px}</style></head><body><video id="v" src="data:,media" autoplay></video></body></html>';

String _decoderScenario() {
  final engines = <Nome>[], scenes = <Scene>[];
  Scene sceneOf(MediaDecoder d, [Map<String, int> limits = const {}]) {
    final nome = Nome(NomeConfig(mediaDecoder: d, limits: limits));
    engines.add(nome);
    final scene = nome.scene(_decoderDoc);
    scenes.add(scene);
    return scene;
  }

  // One frame at `range`, its pixels; the error word when nome refused it.
  String attempt(Scene s, String range, [BytesBuilder? into]) {
    try {
      s.frames(Sequence(range: range), (p) => into?.add(p.pixels));
      return 'ok';
    } on NomeException catch (x) {
      return _word(x);
    }
  }

  String refused(String r) => r == 'ok' ? 'no-error' : r;
  try {
    final words = <String>[refused(attempt(sceneOf(_ProbeDecoder(failOpen: true)), '0s..0.1s'))];
    final sc = sceneOf(_ProbeDecoder(failAt: '0.7s'));
    final first = BytesBuilder();
    words.add(attempt(sc, '0s..0.1s', first));
    words.add(refused(attempt(sc, '0.7s..0.8s')));
    final again = BytesBuilder();
    final a = first.toBytes(), b = (attempt(sc, '0s..0.1s', again), again.toBytes()).$2;
    words.add(a.isNotEmpty && a.length == b.length && [for (var i = 0; i < a.length; i++) a[i] == b[i]].every((x) => x) ? 'reused' : 'not-reused');
    words.add(refused(attempt(sceneOf(_ProbeDecoder(badSize: true)), '0s..0.1s')));
    final full = sceneOf(_ProbeDecoder()), tight = sceneOf(_ProbeDecoder(), const {'media-bytes': 1});
    var same = true;
    for (final t in ['0s..0.1s', '0.7s..0.8s', '0s..0.1s', '0.3s..0.4s', '0.7s..0.8s']) {
      final x = BytesBuilder(), y = BytesBuilder();
      if (attempt(full, t, x) != 'ok' || attempt(tight, t, y) != 'ok') same = false;
      final p = x.toBytes(), q = y.toBytes();
      if (p.length != q.length || [for (var i = 0; i < p.length; i++) p[i] == q[i]].any((e) => !e)) same = false;
    }
    words.add(same ? 'bounded' : 'not-bounded');
    return words.join(' ');
  } finally {
    for (final s in scenes) {
      s.close();
    }
    for (final e in engines) {
      e.close();
    }
  }
}
