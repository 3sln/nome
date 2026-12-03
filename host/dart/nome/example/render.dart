// Render an HTML file to PDF: dart run example/render.dart invoice.html out.pdf
import 'dart:io';

import 'package:nome/nome.dart';

void main(List<String> args) {
  if (args.length != 2) {
    stderr.writeln('usage: dart run example/render.dart IN.html OUT.pdf');
    exit(2);
  }
  try {
    final pdf = renderPdf(File(args[0]).readAsStringSync(), config: const NomeConfig(settings: {'pdf-ua': 'yes'}));
    File(args[1]).writeAsBytesSync(pdf);
  } on NomeException catch (e) {
    stderr.writeln(e.message);
    exit(1);
  }
}
