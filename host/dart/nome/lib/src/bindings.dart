// The part of nome's C API (host/c/nome.h) the Dart package calls, as @Native declarations bound to the code asset the build hook
// bundles (D1486). Written by hand: `bb dart --check` compares every declaration here with the header.
// ignore_for_file: non_constant_identifier_names, camel_case_types
@ffi.DefaultAsset('package:nome/src/bindings.dart')
library;

import 'dart:ffi' as ffi;

final class nome_config extends ffi.Opaque {}

final class nome_engine extends ffi.Opaque {}

/// `nome_str`: owned by the caller, freed with [nome_str_free].
final class nome_str extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> ptr;

  @ffi.Int32()
  external int len;
}

/// `nome_medium`: sizes in LayoutUnits (1/64 CSS pixel).
final class nome_medium extends ffi.Struct {
  @ffi.Int32()
  external int inline_size;
  @ffi.Int32()
  external int first_room;
  @ffi.Int32()
  external int next_room;
  @ffi.Int32()
  external int mode;
  @ffi.Int32()
  external int dir;
}

@ffi.Native<ffi.Pointer<ffi.Uint8> Function()>()
external ffi.Pointer<ffi.Uint8> nome_version();

@ffi.Native<nome_str Function()>()
external nome_str nome_last_error();

@ffi.Native<nome_str Function()>()
external nome_str nome_last_error_kind();

@ffi.Native<ffi.Void Function(nome_str)>()
external void nome_str_free(nome_str s);

@ffi.Native<ffi.Pointer<nome_config> Function()>()
external ffi.Pointer<nome_config> nome_config_new();

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_config>)>()
external void nome_config_free(ffi.Pointer<nome_config> cfg);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int32)>()
external void nome_config_sheet(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> css, int len, int origin);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external void nome_config_base_url(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> url, int len);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_config>, ffi.Int32, ffi.Int32)>()
external void nome_config_viewport(ffi.Pointer<nome_config> cfg, int width, int height);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external int nome_config_setting(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> name, int nameLen, ffi.Pointer<ffi.Uint8> value, int valueLen);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int32)>()
external int nome_config_limit(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> name, int nameLen, int value);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external int nome_config_files(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> root, int rootLen, ffi.Pointer<ffi.Uint8> extensions, int extensionsLen);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external int nome_config_pack(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> data, int len);

// The raster port (seam v3): nome.h's structs and callbacks, field for field.
final class nome_raster_frame_format extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> sample;
  external ffi.Pointer<ffi.Uint8> alpha;
  external ffi.Pointer<ffi.Uint8> primaries;
  external ffi.Pointer<ffi.Uint8> transfer;
  external ffi.Pointer<ffi.Uint8> compositing;
  @ffi.Uint32()
  external int referenceWhite;
}

final class nome_raster_rect extends ffi.Struct {
  @ffi.Int32()
  external int x0;
  @ffi.Int32()
  external int y0;
  @ffi.Int32()
  external int x1;
  @ffi.Int32()
  external int y1;
}

final class nome_raster_unit extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> kind;
  @ffi.Int32()
  external int index;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  @ffi.Uint32()
  external int dpi;
  external nome_raster_frame_format format;
  @ffi.Uint64()
  external int surface;
  @ffi.Uint64()
  external int frame;
  @ffi.Uint64()
  external int previous;
  external ffi.Pointer<nome_raster_rect> damage;
  @ffi.Int32()
  external int damageCount;
  external ffi.Pointer<ffi.Uint8> tape;
  @ffi.Size()
  external int tapeLen;
}

final class nome_raster_resource extends ffi.Struct {
  @ffi.Uint64()
  external int id;
  external ffi.Pointer<ffi.Uint8> kind;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  @ffi.Uint32()
  external int flags;
  external ffi.Pointer<ffi.Uint8> data;
  @ffi.Size()
  external int dataLen;
}

typedef NomeRasterOpen = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Pointer<ffi.Void>>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeRasterDefine = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_raster_resource>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeRasterRender = ffi.Int32 Function(
    ffi.Pointer<ffi.Void>, ffi.Pointer<nome_raster_unit>, ffi.Pointer<ffi.Uint8>, ffi.Size, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeRasterNotice = ffi.Void Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeRasterClose = ffi.Void Function(ffi.Pointer<ffi.Void>);

final class nome_raster_backend extends ffi.Struct {
  external ffi.Pointer<ffi.Void> user;
  external ffi.Pointer<ffi.Uint8> name;
  external ffi.Pointer<ffi.Uint8> capabilities;
  @ffi.Int32()
  external int serial;
  external ffi.Pointer<ffi.NativeFunction<NomeRasterOpen>> open;
  external ffi.Pointer<ffi.NativeFunction<NomeRasterDefine>> define;
  external ffi.Pointer<ffi.NativeFunction<NomeRasterRender>> render;
  external ffi.Pointer<ffi.NativeFunction<NomeRasterNotice>> notice;
  external ffi.Pointer<ffi.NativeFunction<NomeRasterClose>> close;
}

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<nome_raster_backend>)>()
external int nome_config_raster_backend(ffi.Pointer<nome_config> cfg, ffi.Pointer<nome_raster_backend> backend);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>)>()
external int nome_config_raster_builtin_tape(ffi.Pointer<nome_config> cfg);

@ffi.Native<ffi.Pointer<nome_engine> Function(ffi.Pointer<nome_config>)>()
external ffi.Pointer<nome_engine> nome_engine_new(ffi.Pointer<nome_config> cfg);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_engine>)>()
external void nome_engine_free(ffi.Pointer<nome_engine> eng);

@ffi.Native<nome_medium Function(ffi.Int32, ffi.Int32, ffi.Int32, ffi.Int32, ffi.Int32)>()
external nome_medium nome_medium_new(int inlineSize, int firstRoom, int nextRoom, int mode, int dir);

@ffi.Native<ffi.Pointer<ffi.Uint8> Function(ffi.Pointer<nome_engine>, ffi.Pointer<ffi.Uint8>, ffi.Int32, nome_medium, ffi.Pointer<ffi.Int32>)>()
external ffi.Pointer<ffi.Uint8> nome_render(ffi.Pointer<nome_engine> eng, ffi.Pointer<ffi.Uint8> source, int len, nome_medium medium, ffi.Pointer<ffi.Int32> outLen);

typedef nome_write_fn = ffi.Pointer<ffi.NativeFunction<ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>>;

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_engine>, ffi.Pointer<ffi.Uint8>, ffi.Int32, nome_medium, nome_write_fn, ffi.Pointer<ffi.Void>)>()
external int nome_render_to(ffi.Pointer<nome_engine> eng, ffi.Pointer<ffi.Uint8> source, int len, nome_medium medium, nome_write_fn write, ffi.Pointer<ffi.Void> user);

@ffi.Native<ffi.Void Function(ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external void nome_bytes_free(ffi.Pointer<ffi.Uint8> p, int len);

// EXPANDERS AND GENERATORS (BG3b, D1706): an expander's answer and a generator's frame, read by nome after the callback
// returns; the context an expander or a generator's open is called with.

final class nome_context extends ffi.Opaque {}

/// `nome_answer`: what an expander fills.
final class nome_answer extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> shadow;
  @ffi.Int32()
  external int shadow_len;
  external ffi.Pointer<ffi.Uint8> children;
  @ffi.Int32()
  external int children_len;
  external ffi.Pointer<ffi.Uint8> state;
  @ffi.Int32()
  external int state_len;
}

/// `nome_frame`: what a generator's open fills.
final class nome_frame extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> head;
  @ffi.Int32()
  external int head_len;
  external ffi.Pointer<ffi.Uint8> tail;
  @ffi.Int32()
  external int tail_len;
  external ffi.Pointer<ffi.Uint8> state;
  @ffi.Int32()
  external int state_len;
}

typedef nome_expander_fn = ffi.Pointer<ffi.NativeFunction<ffi.Void Function(ffi.Pointer<nome_context>, ffi.Pointer<nome_answer>, ffi.Pointer<ffi.Void>)>>;
typedef nome_gen_open_fn = ffi.Pointer<
    ffi.NativeFunction<ffi.Int32 Function(ffi.Pointer<nome_context>, ffi.Pointer<nome_frame>, ffi.Pointer<ffi.Pointer<ffi.Void>>, ffi.Pointer<ffi.Void>)>>;
typedef nome_gen_next_fn = ffi.Pointer<
    ffi.NativeFunction<ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Int32, ffi.Pointer<ffi.Pointer<ffi.Uint8>>, ffi.Pointer<ffi.Int32>, ffi.Pointer<ffi.Void>)>>;
typedef nome_gen_close_fn = ffi.Pointer<ffi.NativeFunction<ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Void>)>>;

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, nome_expander_fn, ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external void nome_config_expander(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> tag, int tagLen, nome_expander_fn f, ffi.Pointer<ffi.Void> user,
    ffi.Pointer<ffi.Uint8> token, int tokenLen);

@ffi.Native<
    ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32, nome_gen_open_fn, nome_gen_next_fn, nome_gen_close_fn, ffi.Pointer<ffi.Void>,
        ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int32)>()
external int nome_config_generator(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> tag, int tagLen, nome_gen_open_fn open, nome_gen_next_fn next,
    nome_gen_close_fn close, ffi.Pointer<ffi.Void> user, ffi.Pointer<ffi.Uint8> token, int tokenLen, int replayable);

@ffi.Native<ffi.Void Function(ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external void nome_gen_fail(ffi.Pointer<ffi.Uint8> why, int len);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_context>)>()
external int nome_ctx_element(ffi.Pointer<nome_context> ctx);

@ffi.Native<nome_str Function(ffi.Pointer<nome_context>)>()
external nome_str nome_ctx_tag_name(ffi.Pointer<nome_context> ctx);

@ffi.Native<nome_str Function(ffi.Pointer<nome_context>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external nome_str nome_ctx_attr(ffi.Pointer<nome_context> ctx, ffi.Pointer<ffi.Uint8> name, int len);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_context>)>()
external int nome_ctx_live(ffi.Pointer<nome_context> ctx);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_context>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external void nome_ctx_fail(ffi.Pointer<nome_context> ctx, ffi.Pointer<ffi.Uint8> why, int len);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external int nome_config_output_intent(ffi.Pointer<nome_config> cfg, ffi.Pointer<ffi.Uint8> profile, int len);

// PACK REQUESTS (D1462; the Dart package's since D1488): the hook, a status callback and the notes, summary and snapshot.

/// `nome_pack_request`: borrowed for the hook's call.
final class nome_pack_request extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> reason;
  external ffi.Pointer<ffi.Uint8> want;
  external ffi.Pointer<ffi.Uint8> kind;
  external ffi.Pointer<ffi.Uint8> pack;
  external ffi.Pointer<ffi.Uint8> tag;
  external ffi.Pointer<ffi.Uint8> format;
  external ffi.Pointer<ffi.Uint8> sha256;
  external ffi.Pointer<ffi.Uint8> licence;
  external ffi.Pointer<ffi.Uint8> version;
  external ffi.Pointer<ffi.Uint8> fallback;
  @ffi.Int64()
  external int bytes;
  @ffi.Int32()
  external int redistributable;
  external ffi.Pointer<ffi.Pointer<ffi.Uint8>> urls;
  @ffi.Int32()
  external int url_count;
}

/// `nome_pack_decision`: what the hook fills; `size`, `read_at` and `source` are D1488's byte source.
final class nome_pack_decision extends ffi.Struct {
  @ffi.Int32()
  external int action;
  external ffi.Pointer<ffi.Uint8> data;
  @ffi.Int32()
  external int len;
  @ffi.Int64()
  external int size;
  external ffi.Pointer<ffi.NativeFunction<ffi.Int64 Function(ffi.Pointer<ffi.Void>, ffi.Int64, ffi.Pointer<ffi.Uint8>, ffi.Int64)>> read_at;
  external ffi.Pointer<ffi.Void> source;
}

/// `nome_pack_status`: borrowed for the callback's call.
final class nome_pack_status extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> pack;
  @ffi.Int32()
  external int state;
  @ffi.Int64()
  external int done;
  @ffi.Int64()
  external int total;
  external ffi.Pointer<ffi.Uint8> mirror;
  external ffi.Pointer<ffi.Uint8> reason;
  external ffi.Pointer<ffi.Uint8> source;
}

final class nome_pack_event extends ffi.Opaque {}

typedef nome_pack_needed_fn = ffi.Pointer<ffi.NativeFunction<ffi.Void Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_pack_request>, ffi.Pointer<nome_pack_decision>)>>;
typedef nome_pack_status_fn = ffi.Pointer<ffi.NativeFunction<ffi.Void Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_pack_status>)>>;
typedef nome_pack_event_fn = ffi.Pointer<ffi.NativeFunction<ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_pack_event>)>>;

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int32, nome_pack_needed_fn, nome_pack_status_fn, nome_pack_event_fn, ffi.Pointer<ffi.Void>)>()
external int nome_config_packs(ffi.Pointer<nome_config> cfg, int mode, ffi.Pointer<ffi.Uint8> cacheDir, int cacheLen, ffi.Pointer<ffi.Uint8> mirrors, int mirrorsLen, int replace,
    nome_pack_needed_fn hook, nome_pack_status_fn status, nome_pack_event_fn event, ffi.Pointer<ffi.Void> user);

@ffi.Native<nome_str Function(ffi.Pointer<nome_config>)>()
external nome_str nome_config_pack_notes(ffi.Pointer<nome_config> cfg);

@ffi.Native<nome_str Function(ffi.Pointer<nome_config>)>()
external nome_str nome_config_pack_summary(ffi.Pointer<nome_config> cfg);

@ffi.Native<nome_str Function(ffi.Pointer<nome_config>)>()
external nome_str nome_config_pack_status_json(ffi.Pointer<nome_config> cfg);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Int32)>()
external int nome_config_threads(ffi.Pointer<nome_config> cfg, int threads);

// SCENES AND FRAME SEQUENCES (VT5): nome.h's scene, diagnostic, picture and encoder structs and callbacks, field for field.

final class nome_scene extends ffi.Opaque {}

final class nome_diagnostic extends ffi.Struct {
  external nome_str name;
  external nome_str severity;
  external nome_str message;
  external nome_str cue;
  external nome_str pointer;
  @ffi.Int32()
  external int line;
  @ffi.Int32()
  external int col;
}

final class nome_picture extends ffi.Struct {
  @ffi.Int32()
  external int index;
  @ffi.Int32()
  external int span;
  external ffi.Pointer<ffi.Uint8> time;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  external ffi.Pointer<ffi.Uint8> pixels;
  @ffi.Size()
  external int pixelsLen;
  external ffi.Pointer<nome_raster_rect> damage;
  @ffi.Int32()
  external int damageCount;
}

final class nome_stream_info extends ffi.Struct {
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  external ffi.Pointer<ffi.Uint8> fps;
  external ffi.Pointer<ffi.Uint8> start;
  external ffi.Pointer<ffi.Uint8> duration;
  external ffi.Pointer<ffi.Uint8> format;
  @ffi.Int32()
  external int frames;
  @ffi.Int32()
  external int pictures;
  @ffi.Int32()
  external int dpi;
  // VT7: the audio plan's canonical JSON, and per plan source its bytes (NULL `bytes`: the encoder takes no audio).
  external ffi.Pointer<ffi.Uint8> audio;
  @ffi.Int32()
  external int audioSources;
  external ffi.Pointer<nome_audio_blob> audioBlobs;
}

final class nome_audio_blob extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> bytes;
  @ffi.Size()
  external int len;
}

typedef NomeWrite = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomePicture = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_picture>);
typedef nome_picture_fn = ffi.Pointer<ffi.NativeFunction<NomePicture>>;
typedef NomeEncoderOpen = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<nome_stream_info>, nome_write_fn, ffi.Pointer<ffi.Void>,
    ffi.Pointer<ffi.Pointer<ffi.Void>>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeEncoderFrame = ffi.Int32 Function(
    ffi.Pointer<ffi.Void>, ffi.Pointer<nome_picture>, nome_write_fn, ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeEncoderFinish = ffi.Int32 Function(
    ffi.Pointer<ffi.Void>, nome_write_fn, ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Int64>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeEncoderNotice = ffi.Void Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeEncoderClose = ffi.Void Function(ffi.Pointer<ffi.Void>);

final class nome_encoder extends ffi.Struct {
  external ffi.Pointer<ffi.Void> user;
  external ffi.Pointer<ffi.Uint8> name;
  external ffi.Pointer<ffi.Uint8> formats;
  @ffi.Int32()
  external int alpha;
  @ffi.Int32()
  external int audio;
  external ffi.Pointer<ffi.NativeFunction<NomeEncoderOpen>> open;
  external ffi.Pointer<ffi.NativeFunction<NomeEncoderFrame>> frame;
  external ffi.Pointer<ffi.NativeFunction<NomeEncoderFinish>> finish;
  external ffi.Pointer<ffi.NativeFunction<NomeEncoderNotice>> notice;
  external ffi.Pointer<ffi.NativeFunction<NomeEncoderClose>> close;
}

@ffi.Native<ffi.Pointer<nome_scene> Function(ffi.Pointer<nome_engine>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external ffi.Pointer<nome_scene> nome_scene_new(
    ffi.Pointer<nome_engine> eng, ffi.Pointer<ffi.Uint8> src, int len, ffi.Pointer<ffi.Uint8> timeline, int timelineLen);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_scene>)>()
external void nome_scene_free(ffi.Pointer<nome_scene> scene);

@ffi.Native<ffi.Pointer<nome_diagnostic> Function(ffi.Pointer<nome_scene>, ffi.Pointer<ffi.Int32>)>()
external ffi.Pointer<nome_diagnostic> nome_scene_diagnostics(ffi.Pointer<nome_scene> scene, ffi.Pointer<ffi.Int32> outLen);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_diagnostic>, ffi.Int32)>()
external void nome_diagnostics_free(ffi.Pointer<nome_diagnostic> diagnostics, int len);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_scene>, ffi.Pointer<ffi.Int32>, ffi.Pointer<ffi.Int32>)>()
external int nome_scene_size(ffi.Pointer<nome_scene> scene, ffi.Pointer<ffi.Int32> width, ffi.Pointer<ffi.Int32> height);

@ffi.Native<
    ffi.Int32 Function(ffi.Pointer<nome_scene>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>,
        ffi.Int32, nome_picture_fn, ffi.Pointer<ffi.Void>)>()
external int nome_scene_frames(ffi.Pointer<nome_scene> scene, ffi.Pointer<ffi.Uint8> range, int rangeLen, ffi.Pointer<ffi.Uint8> fps, int fpsLen,
    ffi.Pointer<ffi.Uint8> settings, int settingsLen, nome_picture_fn each, ffi.Pointer<ffi.Void> user);

@ffi.Native<ffi.Pointer<nome_encoder> Function(ffi.Pointer<ffi.Uint8>, ffi.Int32)>()
external ffi.Pointer<nome_encoder> nome_encoder_builtin(ffi.Pointer<ffi.Uint8> name, int len);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_encoder>)>()
external void nome_encoder_free(ffi.Pointer<nome_encoder> encoder);

@ffi.Native<
    ffi.Int64 Function(ffi.Pointer<nome_scene>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>,
        ffi.Int32, ffi.Pointer<nome_encoder>, nome_write_fn, ffi.Pointer<ffi.Void>)>()
external int nome_scene_encode(ffi.Pointer<nome_scene> scene, ffi.Pointer<ffi.Uint8> range, int rangeLen, ffi.Pointer<ffi.Uint8> fps,
    int fpsLen, ffi.Pointer<ffi.Uint8> settings, int settingsLen, ffi.Pointer<nome_encoder> encoder, nome_write_fn write,
    ffi.Pointer<ffi.Void> user);

@ffi.Native<
    nome_str Function(ffi.Pointer<nome_scene>, ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Pointer<ffi.Uint8>, ffi.Int32,
        ffi.Pointer<ffi.Pointer<nome_str>>, ffi.Pointer<ffi.Int32>)>()
external nome_str nome_scene_audio(ffi.Pointer<nome_scene> scene, ffi.Pointer<ffi.Uint8> range, int rangeLen, ffi.Pointer<ffi.Uint8> fps,
    int fpsLen, ffi.Pointer<ffi.Pointer<nome_str>> blobs, ffi.Pointer<ffi.Int32> blobCount);

@ffi.Native<ffi.Void Function(ffi.Pointer<nome_str>, ffi.Int32)>()
external void nome_audio_blobs_free(ffi.Pointer<nome_str> blobs, int count);

// THE MEDIADECODER PORT (VT6): nome.h's media structs and callbacks, field for field.

final class nome_media_info extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> duration;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  external ffi.Pointer<ffi.Uint8> fps;
  external ffi.Pointer<ffi.Uint8> primaries;
  external ffi.Pointer<ffi.Uint8> transfer;
  @ffi.Int32()
  external int hasAudio;
}

final class nome_media_request extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> time;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  external ffi.Pointer<ffi.Uint8> format;
}

final class nome_media_frame extends ffi.Struct {
  external ffi.Pointer<ffi.Uint8> time;
  @ffi.Uint32()
  external int width;
  @ffi.Uint32()
  external int height;
  external ffi.Pointer<ffi.Uint8> format;
  external ffi.Pointer<ffi.Uint8> pixels;
  @ffi.Size()
  external int pixelsLen;
}

typedef NomeMediaOpen = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Size, ffi.Pointer<ffi.Uint8>, ffi.Int32,
    ffi.Pointer<nome_media_info>, ffi.Pointer<ffi.Pointer<ffi.Void>>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeMediaFrame = ffi.Int32 Function(
    ffi.Pointer<ffi.Void>, ffi.Pointer<nome_media_request>, ffi.Pointer<nome_media_frame>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeMediaNotice = ffi.Void Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);
typedef NomeMediaClose = ffi.Int32 Function(ffi.Pointer<ffi.Void>, ffi.Pointer<ffi.Uint8>, ffi.Int32);

final class nome_media_decoder extends ffi.Struct {
  external ffi.Pointer<ffi.Void> user;
  external ffi.Pointer<ffi.Uint8> name;
  external ffi.Pointer<ffi.Uint8> capabilities;
  external ffi.Pointer<ffi.NativeFunction<NomeMediaOpen>> open;
  external ffi.Pointer<ffi.NativeFunction<NomeMediaFrame>> frame;
  external ffi.Pointer<ffi.NativeFunction<NomeMediaNotice>> notice;
  external ffi.Pointer<ffi.NativeFunction<NomeMediaClose>> close;
}

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_config>, ffi.Pointer<nome_media_decoder>)>()
external int nome_config_media_decoder(ffi.Pointer<nome_config> cfg, ffi.Pointer<nome_media_decoder> decoder);

@ffi.Native<ffi.Int32 Function(ffi.Pointer<nome_scene>)>()
external int nome_scene_close(ffi.Pointer<nome_scene> scene);
