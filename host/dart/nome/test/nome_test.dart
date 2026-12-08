// The Dart package against the C bundle of `bb package --host c` (D1486): the examples' PDFs are the other bindings' bytes,
// refusals are NomeExceptions with nome's sentence, and the library is the version.edn release.
import 'dart:io';

import 'package:nome/nome.dart';
import 'package:test/test.dart';

final _repo = Directory.current.uri.resolve('../../../');

String _read(String path) => File.fromUri(_repo.resolve(path)).readAsStringSync();

void main() {
  test('the library is the version.edn release (stamped, not the placeholder)', () {
    final want = RegExp(r'\{:version "([^"]+)"\}').firstMatch(_read('version.edn'))![1];
    expect(Nome.version, want);
  });

  for (final example in ['invoice', 'report']) {
    test('$example: the same bytes as examples/$example/output.pdf (every binding renders these)', () {
      final pdf = renderPdf(_read('examples/$example/index.html'));
      expect(pdf, File.fromUri(_repo.resolve('examples/$example/output.pdf')).readAsBytesSync());
    });
  }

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

  // Last: an engine's limits stay installed on its thread (host/rust Engine::new), so an engine made after this one would inherit them.
  test('a breached limit is a NomeException naming the limit', () {
    final nome = Nome(const NomeConfig(limits: {'nodes': 1}));
    expect(
      () => nome.render(_read('examples/invoice/index.html')),
      throwsA(isA<NomeException>().having((e) => e.message, 'message', contains('nodes')).having((e) => e.kind, 'kind', 'limit')),
    );
    nome.close();
  });
}
