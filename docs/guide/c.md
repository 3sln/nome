# C quickstart

C11 compiler and the native archive matching your platform.


Packages are **not published yet**. The instructions here consume local `bb package`
artifacts at the version `version.edn` names (`<version>` below); no registry install is implied.
See [the install table](../../README.md#install) for planned registry coordinates.
Package assembly requires the corresponding toolchain; [releasing](../releasing.md)
lists the complete maintainer setup.

Copy [the invoice HTML](../../examples/invoice/index.html) into your working
directory as `invoice.html`. The program renders it using bundled fonts and writes
`out.pdf` (C++ uses `out-cpp.pdf`). Try [the report](../../examples/report/index.html)
by copying it to the same input name. No file or HTTP resolver is needed because
both documents contain their styles and use bundled fonts.

Run `bb package --host c`. Extract the native archive from `dist/c`. Save `consumer.c`; compile with `cc -std=c11 -I/path/to/archive consumer.c /path/to/archive/libnome.a -o consumer` (Linux also needs `-ldl -lpthread -lm`). Run `./consumer`. Windows library/linker spelling follows the target archive.

```c snippet=c.c
#include "nome.h"
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>

int main(void) {
    FILE *input = fopen("invoice.html", "rb");
    if (!input) return 1;
    if (fseek(input, 0, SEEK_END)) { fclose(input); return 1; }
    long size = ftell(input);
    if (size < 0 || size > INT32_MAX) { fclose(input); return 1; }
    rewind(input);
    char *source = malloc((size_t)size + 1);
    if (!source) { fclose(input); return 1; }
    size_t count = fread(source, 1, (size_t)size, input);
    fclose(input);
    if (count != (size_t)size) { free(source); return 1; }
    nome_config *config = nome_config_new();
    nome_engine *engine = nome_engine_new(config);
    int32_t length = 0;
    nome_medium medium = nome_medium_new(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
    const uint8_t *pdf = nome_render(engine, source, (int32_t)size, medium, &length);
    free(source);
    int ok = 0;
    if (pdf) {
        FILE *output = fopen("out.pdf", "wb");
        if (output) {
            ok = fwrite(pdf, 1, (size_t)length, output) == (size_t)length;
            if (fclose(output)) ok = 0;
        }
        nome_bytes_free(pdf, length);
    } else {
        nome_str error = nome_last_error();
        fprintf(stderr, "%.*s\n", error.len, error.ptr ? error.ptr : "");
        nome_str_free(error);
    }
    nome_engine_free(engine);
    nome_config_free(config);
    return ok ? 0 : 1;
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

Check NULL/-1 and read nome_last_error; nome_last_error_kind is its kind, the word every SDK uses (`limit`, `refused`, `tree`, `config`, `executor` or `internal`; D1484). Free returned strings with nome_str_free, PDFs with nome_bytes_free, and handles with their matching free function. Input strings are borrowed only for the call. The engine copies its configuration; callback user data must stay valid for
any engine calls that use it.

Callbacks have two lifetime rules (nome.h, MEMORY). What nome hands a callback (a url, a key, the strings of a pack request) is borrowed for that call only. What a callback answers by pointer (an expander's answer strings, a resolver's bytes, a pack decision's `data`) is read by nome after the callback returns and copied then, so it must still be valid after the return: never a pointer into the callback's own stack frame; keep it in a heap block or a buffer the callback frees or reuses at its next call.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`nome_config_attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the platform's CSPRNG; `nome_config_fixed_entropy(cfg, seed)`
fixes the source for tests only ([encryption](../settings.md#encryption)).
`nome_config_hyphenation`, `nome_config_segmentation` and `nome_config_pack`
register a hyphenation dictionary, a word list and a resource pack, as every
binding does; a refusal returns -1 with kin's reason in `nome_last_error`.
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.

## Threads

A long document's independent units run on the config's executor (PP0, D1472):

```c unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
nome_config_threads(cfg, 8);
/* or your pool: void run(void *user, int32_t n, nome_job job, void *job_ctx)
   calls job(job_ctx, i) for every i and returns after all have returned */
nome_config_executor(cfg, run, pool);
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

A [raster backend](../raster-backend.md) (seam v3) is a table of callbacks that makes **sessions**: one is opened at a render's first raster unit and closed when the render ends. nome gives it each resource a unit names once (`define`), then the units to draw (`render`).

```c unverified: a fragment of a config; bb capi's raster check runs this shape
static int32_t my_open(void *user, void **session, char *error, int32_t cap) { *session = calloc(1, 64); return 0; }
static int32_t my_define(void *s, const nome_raster_resource *r, char *error, int32_t cap) { /* font, image, ... by r->id */ return 0; }
static int32_t my_render(void *s, const nome_raster_unit *u, uint8_t *dst, size_t len, char *error, int32_t cap) {
    /* u->tape (raster tape v3) -> dst: width * height * 4 samples in u->format; a failure writes its reason to error */
    return 0;
}
static void my_close(void *s) { free(s); }

nome_raster_backend b = { .user = NULL, .name = "mine", .capabilities = "fill clip glyph-outline", .serial = 0,
                          .open = my_open, .define = my_define, .render = my_render, .notice = NULL, .close = my_close };
nome_config_raster_backend(cfg, &b);   /* the table is copied */
nome_config_raster_builtin_tape(cfg);  /* the built-in behind the port */
nome_config_raster_backend(cfg, NULL); /* restores the built-in rasteriser */
```

A unit the backend declares every capability for (and the frame format of) -- a PNG page, a raster island of a PDF or SVG page, or a filter primitive -- is lowered to a raster tape stream and drawn by it at a fast `quality` preset; any other is drawn by the built-in rasteriser, and the session's `notice` (may be `NULL`) hears one sentence a unit saying which and why. `nome_raster_unit` carries the kind, page index, size, dpi, `nome_raster_frame_format`, the surface and frame ids, the changed-region hint (`damage_count` of `-1` is no hint; otherwise `damage` points at that many `nome_raster_rect`s and `dst` already holds the previous frame, which `previous` names) and the `tape`; `nome_raster_resource` carries an id, its kind (`font`, `image`, `picture`, `gradient`, `empty`) and its bytes. Strings are NUL-terminated and every pointer is valid for the call only. With `serial` zero, `render` and `notice` may run on several threads at once; `open`, `define` and `close` never overlap. With it nonzero, one session call runs at a time. Each callback returns 0, or nonzero with a reason in `error`: the render then fails with the named error `raster-backend-failed`, with no retry on the built-in. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`builtin-tape`) gives exactly them.

## Writing to a stream

`nome_render_to` hands the PDF to a write callback as it is made (BG1a, D1623):
the same bytes as `nome_render`, without the whole file in memory.

```c unverified: bb capi's sink check runs this shape
static int32_t put(void *user, const uint8_t *bytes, int32_t len) {
    return fwrite(bytes, 1, (size_t) len, (FILE *) user) == (size_t) len ? 0 : 1;
}
/* ... */
FILE *f = fopen("out.pdf", "wb");
if (nome_render_to(eng, html, len, medium, put, f) != 0) { /* nome_last_error(): sink-failed: ... */ }
```

A callback that answers non-zero stops the render with `sink-failed` (kind
`refused`); it may then have received a prefix of the file.

## Pack requests

A render whose warnings name a missing hyphenation dictionary, word list or
font can ask for it from nome's pinned catalogue (D1462; emon's pack SDK in
nome's names). The default asks nothing; give the config a `Packs` to answer:
the hook fetches, provides bytes, declines or defers each request; every byte
is checked against the request's size and SHA-256; what is obtained is
cached (the `nome` command's cache) and the document rendered again, and what
is not falls back with a note. A request whose `redistributable` is false is
copyleft-only and the end user's choice: show its licence and URL. See
[settings](../settings.md#pack-requests).

To fail instead of falling back (D1473), make the handler required with
`NOME_PACKS_AUTO | NOME_PACKS_REQUIRED` as the mode: a render with a request that ended without its bytes fails (the error is `nome_last_error`'s) with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```c unverified: a sketch of the calls; bb packs drives them in every binding
static void on_pack(void *user, const nome_pack_request *r, nome_pack_decision *out) {
    out->action = r->redistributable ? NOME_PACK_FETCH : NOME_PACK_DECLINE; /* show r->licence */
}
/* ... */
nome_config_packs(cfg, NOME_PACKS_AUTO, NULL, 0, NULL, 0, 0, on_pack, NULL, NULL, NULL);
/* render, then: */
nome_str notes = nome_config_pack_notes(cfg); /* one a line */
nome_config_pack_cache_limit(cfg, 200000000);  /* D1483: cap the cache; LRU files go after a write */
nome_str sum = nome_config_pack_summary(cfg);  /* "packs: 3 requested, 2 served (1 cached), ..." */
nome_str js = nome_config_pack_status_json(cfg); /* the counts and each pack's state, as JSON */
nome_str_free(notes);
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `nome_version()` (version.edn's, as the archive was packaged).

## Generators

A **generator** is a data-driven expander (BG3b, D1706; [SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
`nome_config_generator(cfg, tag, tag_len, open, next, close, user, token, token_len, replayable)`.
`open(ctx, &frame, &rows, user)` is called with the element's context and
fills a `nome_frame` -- the `head` and `tail` of the element's shadow root and
its `state` -- and `*rows`, a pointer of yours; `next(rows, want, &chunk, &len, user)`
answers `NOME_GEN_CHUNK` with a chunk of complete rows, `NOME_GEN_END` once
they have ended, or `NOME_GEN_ERROR`; `close(rows, user)` (may be NULL) runs
exactly once for every source `open` answered -- after the end, an error or a
refusal. A C callback cannot raise, so every one answers a status code: -1
after `nome_gen_fail(why, len)` (in `open`, `nome_ctx_fail` too) fails the
render with `generator-failed: the generator for <TAG> failed at chunk N: WHY`
(or `opening`, `closing`), kind `refused`. The frame's strings and a chunk are
read after the callback returns, so keep them in storage the row source owns.
The rows go into the shadow root between the head and the tail: the PDF is the
same rows written as a declarative shadow root, byte for byte (`bb capi`).
Chunks are memoised a render unless `replayable` is non-zero; every byte counts
against `generated-bytes` and every chunk against `work` ([limits](../limits.md)).

```c unverified: a sketch; bb capi's generator program (kin/scripts/capi, D1706) runs this shape
typedef struct { sqlite3_stmt *q; char *buf; size_t cap; } rows;
static int32_t ledger_open(nome_context *ctx, nome_frame *f, void **out, void *user) {
    rows *r = calloc(1, sizeof *r);
    if (!(r->q = prepare(user))) { free(r); nome_gen_fail("no connection", 13); return -1; }
    f->head = HEAD; f->head_len = (int32_t) strlen(HEAD);
    f->tail = "</tbody></table>"; f->tail_len = 16;
    *out = r; return 0;
}
static int32_t ledger_next(void *rp, int32_t want, const char **chunk, int32_t *len, void *user) {
    rows *r = rp;
    int32_t n = write_rows(r, want);            /* want rows into r->buf, -1 on a database error */
    if (n < 0) { nome_gen_fail("cursor lost", 11); return NOME_GEN_ERROR; }
    if (n == 0) return NOME_GEN_END;
    *chunk = r->buf; *len = n; return NOME_GEN_CHUNK;
}
static int32_t ledger_close(void *rp, void *user) { rows *r = rp; finalize(r->q); free(r->buf); free(r); return 0; }

nome_config_generator(cfg, "x-ledger", 8, ledger_open, ledger_next, ledger_close, db, "ledger@1", 8, 0);
```

## Lazy expansion

After the resolve phase, `nome_lazy_eligibility(doc, eng)` (a `nome_str`, freed with `nome_str_free`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Every `nome_*` function `nome.h` declares and this guide names is the API; the archive's library exports nothing else meant to be called.
