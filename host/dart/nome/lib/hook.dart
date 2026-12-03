/// For the build hook (`hook/build.dart`): find or fetch the prebuilt nome C library for the target, verify it, and declare it as a
/// code asset. This is emon's emon_core hook (emon DEVLOG D884, D886) with nome's single library (D1486).
///
/// WHERE THE LIBRARY COMES FROM, in order:
///  1. a local directory (development, CI, offline): the hook user-define `native_dir` of the package (pubspec `hooks: user_defines:
///     nome: native_dir:`), or the environment variable `NOME_NATIVE_DIR`. It is the directory that holds the archives
///     `bb package --host c` writes (`nome-c-<version>-<triple>.tar.gz`), or one such archive, or an unpacked archive (it has `nome.h`).
///  2. the release: `https://github.com/3sln/nome/releases/download/v<version>/nome-c-<version>-<triple>.tar.gz`, verified against the
///     SHA-256 table generated into the package at release time ([kNativeAssets]); an archive that does not match is never used. A table
///     with no entry for the target (a checkout, or a target the release does not ship) is an error that says so.
library;

import 'dart:io';
import 'dart:typed_data';

import 'package:archive/archive.dart';
import 'package:code_assets/code_assets.dart';
import 'package:crypto/crypto.dart';
import 'package:hooks/hooks.dart';
import 'package:path/path.dart' as p;

import 'src/native_assets.g.dart';

export 'src/native_assets.dart' show NativeArchive, NativeAssetTable;

/// The target triple of a code config (the names of the release's C bundles). nome ships the five desktop targets.
String targetTriple(CodeConfig code) {
  final arch = code.targetArchitecture;
  Never bad() => throw UnsupportedError('nome has no prebuilt library for ${code.targetOS} on $arch');
  switch (code.targetOS) {
    case OS.macOS:
      return switch (arch) {
        Architecture.arm64 => 'aarch64-apple-darwin',
        Architecture.x64 => 'x86_64-apple-darwin',
        _ => bad(),
      };
    case OS.linux:
      return switch (arch) {
        Architecture.x64 => 'x86_64-unknown-linux-gnu',
        Architecture.arm64 => 'aarch64-unknown-linux-gnu',
        _ => bad(),
      };
    case OS.windows:
      return switch (arch) {
        Architecture.x64 => 'x86_64-pc-windows-gnu',
        _ => bad(),
      };
    default:
      bad();
  }
}

/// The shared library's file name in a C bundle.
String libraryFileName(OS os) => switch (os) {
      OS.windows => 'nome.dll',
      OS.macOS => 'libnome.dylib',
      _ => 'libnome.so',
    };

/// Fetch (or find) the C library for the target of [input], and declare it as the code asset `package:nome/src/bindings.dart`.
Future<void> addNativeAssets(BuildInput input, BuildOutputBuilder output) async {
  if (!input.config.buildCodeAssets) return;
  final code = input.config.code;
  final triple = targetTriple(code);
  final root = await resolveNativeSource(input, output, triple);
  final name = libraryFileName(code.targetOS);
  final found = [p.join(root, name), p.join(root, 'lib', name), p.join(root, 'bin', name)].map(File.new).where((f) => f.existsSync());
  if (found.isEmpty) throw StateError('the C bundle for $triple has no $name (looked in $root)');
  output.assets.code.add(CodeAsset(
    package: input.packageName,
    name: 'src/bindings.dart',
    linkMode: DynamicLoadingBundled(),
    file: found.first.uri,
  ));
  output.dependencies.add(found.first.uri);
}

/// The root of an unpacked C bundle for [triple]: a local directory (see the library comment), else the release's, downloaded and verified.
Future<String> resolveNativeSource(BuildInput input, BuildOutputBuilder output, String triple) async {
  final local = input.userDefines.path('native_dir')?.toFilePath() ?? _nonEmpty(Platform.environment['NOME_NATIVE_DIR']);
  final shared = Directory.fromUri(input.outputDirectoryShared.resolve('nome-native/'))..createSync(recursive: true);
  if (local != null) {
    final source = _localSource(local, triple);
    if (source.isDir) {
      output.dependencies.add(Directory(source.path).uri);
      return source.path;
    }
    output.dependencies.add(File(source.path).uri); // a rebuilt archive runs the hook again
    return _unpack(File(source.path), shared, 'local-$triple');
  }
  final entry = kNativeAssets.archives[triple];
  if (entry == null) {
    throw StateError(
      'nome has no verified prebuilt library for $triple in this package (version ${kNativeAssets.version}): a build from a checkout names a '
      'local directory: hooks: user_defines: nome: native_dir: <dir with nome-c-*-$triple.tar.gz> in pubspec.yaml, or NOME_NATIVE_DIR.',
    );
  }
  final archive = File(p.join(shared.path, entry.file));
  if (!archive.existsSync() || _sha256(archive) != entry.sha256) {
    final url = kNativeAssets.urlFor(entry.file);
    final bytes = await _download(url);
    final got = sha256.convert(bytes).toString();
    if (got != entry.sha256) {
      throw StateError('${entry.file} downloaded from $url does not match the SHA-256 this package pins ($got, not ${entry.sha256}): refusing to use it');
    }
    archive.writeAsBytesSync(bytes);
  }
  return _unpack(archive, shared, entry.sha256.substring(0, 16));
}

String? _nonEmpty(String? s) => s == null || s.isEmpty ? null : s;

({bool isDir, String path}) _localSource(String local, String triple) {
  final type = FileSystemEntity.typeSync(local);
  if (type == FileSystemEntityType.file) return (isDir: false, path: local);
  if (type != FileSystemEntityType.directory) throw StateError('native_dir / NOME_NATIVE_DIR is not a file or directory: $local');
  if (File(p.join(local, 'nome.h')).existsSync()) return (isDir: true, path: local);
  // a directory of archives: the newest one for the triple
  final archives = Directory(local)
      .listSync()
      .whereType<File>()
      .where((f) => RegExp('^nome-c-.*-${RegExp.escape(triple)}\\.tar\\.gz\$').hasMatch(p.basename(f.path)))
      .toList()
    ..sort((a, b) => a.lastModifiedSync().compareTo(b.lastModifiedSync()));
  if (archives.isEmpty) throw StateError('no nome-c-*-$triple.tar.gz in $local (build one with `bb package --host c`)');
  return (isDir: false, path: archives.last.path);
}

String _sha256(File f) => sha256.convert(f.readAsBytesSync()).toString();

Future<List<int>> _download(Uri url) async {
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 30);
  try {
    final req = await client.getUrl(url);
    final res = await req.close();
    if (res.statusCode != 200) throw StateError('$url answered ${res.statusCode}');
    final out = BytesBuilder(copy: false);
    await for (final c in res) {
      out.add(c);
    }
    return out.takeBytes();
  } finally {
    client.close(force: true);
  }
}

// Unpack the archive once per content into `<shared>/unpacked-<key>/`; the root is its single top-level directory.
String _unpack(File archive, Directory shared, String key) {
  final stamp = '${archive.lengthSync()}-${archive.lastModifiedSync().millisecondsSinceEpoch}';
  final dest = Directory(p.join(shared.path, 'unpacked-$key'));
  final marker = File(p.join(dest.path, '.unpacked'));
  if (!(marker.existsSync() && marker.readAsStringSync() == stamp)) {
    if (dest.existsSync()) dest.deleteSync(recursive: true);
    dest.createSync(recursive: true);
    final tar = TarDecoder().decodeBytes(GZipDecoder().decodeBytes(archive.readAsBytesSync()));
    for (final f in tar) {
      final path = p.joinAll(f.name.split('/').where((s) => s.isNotEmpty));
      if (path.isEmpty || p.isAbsolute(path) || p.split(path).contains('..')) continue;
      final out = p.join(dest.path, path);
      if (f.isFile) {
        File(out)
          ..createSync(recursive: true)
          ..writeAsBytesSync(f.content as List<int>);
      } else {
        Directory(out).createSync(recursive: true);
      }
    }
    marker.writeAsStringSync(stamp);
  }
  final entries = dest.listSync().where((e) => !p.basename(e.path).startsWith('.')).toList();
  return entries.length == 1 && entries.single is Directory ? entries.single.path : dest.path;
}
