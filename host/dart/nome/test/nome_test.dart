// The Dart package against the C bundle of `bb package --host c` (D1486): the examples' PDFs are the other bindings' bytes,
// refusals are NomeExceptions with nome's sentence, and the library is the version.edn release.
import 'dart:io';
import 'dart:typed_data';

import 'package:nome/nome.dart';
import 'package:test/test.dart';

final _repo = Directory.current.uri.resolve('../../../');

String _read(String path) => File.fromUri(_repo.resolve(path)).readAsStringSync();

void main() {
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
