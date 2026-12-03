// Bundles libnome (the C library) for the target as a code asset (D1486, emon D884). See lib/hook.dart for where it comes from.
import 'package:hooks/hooks.dart';
import 'package:nome/hook.dart';

Future<void> main(List<String> args) async {
  await build(args, (input, output) async {
    await addNativeAssets(input, output);
  });
}
