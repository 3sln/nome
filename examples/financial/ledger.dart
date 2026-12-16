import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:nome/nome.dart';

class Ledger implements GeneratorRows {
  Ledger(this.file) {
    try {
      if (readLine() == null)
        throw const FormatException('missing ledger header');
    } catch (_) {
      file.closeSync();
      rethrow;
    }
  }

  final RandomAccessFile file;
  List<int> buffer = [];
  int position = 0;

  String? readLine() {
    final line = <int>[];
    while (true) {
      if (position == buffer.length) {
        buffer = file.readSync(4096);
        position = 0;
        if (buffer.isEmpty) return line.isEmpty ? null : utf8.decode(line);
      }
      final byte = buffer[position++];
      if (byte == 10) return utf8.decode(line);
      line.add(byte);
    }
  }

  @override
  String? next(int want) {
    final chunk = StringBuffer();
    for (var i = 0; i < max(want, 1); i++) {
      final line = readLine();
      if (line == null) break;
      chunk.write('<tr>');
      for (final field in line.split('\t')) {
        chunk.write('<td>${const HtmlEscape().convert(field)}</td>');
      }
      chunk.writeln('</tr>');
    }
    return chunk.isEmpty ? null : chunk.toString();
  }

  @override
  void close() => file.closeSync();
}

void main(List<String> args) {
  final fixture = Directory(args[0]);
  File input(String name) => File('${fixture.path}/$name');
  final frame = input('frame.html').readAsStringSync().split('<!--rows-->');
  final engine = Nome(
    NomeConfig(
      generators: {
        'x-ledger': Generator(
          (_) => GeneratorFrame(
            head: frame[0],
            tail: frame[1],
            rows: Ledger(input('ledger.tsv').openSync()),
          ),
        ),
      },
    ),
  );
  try {
    File(
      args[1],
    ).writeAsBytesSync(engine.render(input('index.html').readAsStringSync()));
  } finally {
    engine.close();
  }
}
