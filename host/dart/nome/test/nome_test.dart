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
