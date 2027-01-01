/* nome's C API -- SPEC §8's host layer, for a host that can block.
 *
 * WHY THIS IS NOT THE WASM FACADE WITH A HEADER, which is the question P7.5 was
 * raised to answer. `host/wasm/src/lib.rs` is already a C ABI over the same Rust
 * host, so reusing it would have been a morning's work -- and it would have
 * imposed wasm's limits on a language that does not have them:
 *
 *   - A wasm export answers ONE i32, so every string comes back as a LENGTH and
 *     the bytes live in a scratch buffer that the next call overwrites. That is a
 *     contract a C programmer can keep, but it is a nasty one to hand out when
 *     `nome_str` with an explicit free is available.
 *   - A wasm module cannot be called back into while it is running, so the WASM
 *     binding turns expansion and resolution into STATE MACHINES the caller steps
 *     (SPEC §2.0.3). C CAN BLOCK. So an expander here is a function pointer
 *     called inline, exactly as in the Rust, Go, Java and C# bindings, and none of
 *     the driver or round machinery is needed or offered.
 *   - A wasm handle is an index into a table, because a pointer cannot cross. Here
 *     a handle IS a pointer, which is what C expects and what lets the compiler
 *     catch passing an engine where a document belongs.
 *
 * So the shape below is the four blocking bindings' shape in C's spelling, and
 * §2.0.3's continuation path is absent on purpose: it exists for the one target
 * that cannot block.
 *
 * MEMORY. Every `nome_str` this library returns is OWNED BY THE CALLER and freed
 * with `nome_str_free`. Every string the caller passes in is BORROWED for the
 * length of the call and copied if nome keeps it. There is no third rule for
 * calls; CALLBACKS have two (D1494), and they are exactly what the library does:
 *   - What nome hands a callback (url, key, tag, strings in a request, status or
 *     event struct, a job) is BORROWED for that one call and is not valid after
 *     the callback returns: copy what you keep. The strings of a pack callback
 *     are NUL-terminated; a resolver's `url` and a provider's `key` are not,
 *     their length is authoritative.
 *   - What a callback ANSWERS BY POINTER (an expander's `nome_answer` strings, a
 *     resolver's bytes, a pack decision's `data`) is read by nome AFTER the
 *     callback has returned and copied then, before nome calls anything of
 *     yours again. So it must still be valid when the callback has returned: not
 *     a pointer into the callback's own stack frame, and not storage the
 *     callback frees before returning. Keep it in a heap block or a buffer the
 *     callback owns and release or reuse it at the callback's NEXT call (or when
 *     the engine is freed). A buffer shared by calls that nest (expanders do,
 *     through `nome_ctx_expand`) is written by the inner call before the outer
 *     one returns, so write the answer into it as the last step, or keep one per
 *     call. A callback's answer is never read again once nome has copied it.
 *   - `user` pointers must stay valid until the engine made from the config is
 *     freed, and every callback may run on the thread that renders.
 *
 * ERRORS. nome reports a breached limit (SPEC §5.5) and a refused document (SPEC
 * §2.0.1) by name. The library answers every failure as an error, never a panic
 * (D1484): the call answers NULL or -1, `nome_last_error` has the sentence and
 * `nome_last_error_kind` its kind -- `limit`, `refused`, `tree`, `config`,
 * `executor` or `internal` (a bug in nome), the words every SDK uses. An
 * embedder callback's panic is caught too and never crosses this boundary.
 * An embedder that ignores the return value gets no crash and no silence -- it
 * gets a document that is not there.
 */

#ifndef NOME_H
#define NOME_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* A string nome answered. `ptr` is NUL-terminated for convenience AND `len` is
 * authoritative, because a document's text may contain a NUL and a C string
 * cannot. Free with `nome_str_free`. */
typedef struct {
    const char *ptr;
    int32_t len;
} nome_str;

void nome_str_free(nome_str s);

const char *nome_version(void); /* borrowed static UTF-8, never free */

/* What the last failing call said, or a zero-length string. Owned by the caller. */
nome_str nome_last_error(void);
/* The last failing call's kind (D1484): limit, refused, tree, config, executor
 * or internal; a zero-length string after a success. Owned by the caller. */
nome_str nome_last_error_kind(void);

typedef struct nome_config nome_config;
typedef struct nome_engine nome_engine;
typedef struct nome_document nome_document;
typedef struct nome_context nome_context;

/* --- the config ---------------------------------------------------------- */

nome_config *nome_config_new(void);
void nome_config_free(nome_config *cfg);

/* An extra sheet at an origin: 0 user-agent, 1 user, 2 author (SPEC §3.1). */
void nome_config_sheet(nome_config *cfg, const char *css, int32_t len,
                       int32_t origin);
/* What a relative reference resolves against (SPEC §5.3 rule 3). */
void nome_config_base_url(nome_config *cfg, const char *url, int32_t len);
void nome_config_viewport(nome_config *cfg, int32_t width, int32_t height);

/* Configuration errors return -1 and set nome_last_error; success returns 0.
 * Bound names: rounds, depth, nodes, bytes, pages, resource, expansions,
 * pixels, pixels-total, fetches, tree-depth, import-depth, stage-ms,
 * entities (the XHTML compiler's; it runs before any engine, so it reads
 * NOME_LIMIT_ENTITIES or what an engine already installed on this thread),
 * work (D1620: the layout work budget, fragments per box a pagination pass),
 * generated-bytes (D1698: the markup a document's generators answer),
 * frames and frame-window-bytes (VT5: a sequence's frame count and the
 * bytes of frames in flight), media-bytes (VT6: decoded media pictures a
 * scene keeps).
 * Engines install configured values with settings, ahead of NOME_LIMIT_*. */
int32_t nome_config_setting(nome_config *cfg, const char *name, int32_t name_len,
                            const char *value, int32_t value_len);
int32_t nome_config_limit(nome_config *cfg, const char *name, int32_t name_len,
                          int32_t value);
/* The random source an encrypting emit reads is the platform's CSPRNG by
 * default (SPEC 8's Entropy port). This fixes it, on this config alone, to
 * seed's eight bytes little-endian, repeated -- FOR TESTS: a file encrypted
 * from a known seed opens without its password (D1415). */
int32_t nome_config_fixed_entropy(nome_config *cfg, int64_t seed);
/* WHERE A RENDER'S INDEPENDENT UNITS RUN (PP0, D1472; SPEC 6). An executor
 * calls job(job_ctx, i) exactly once for every i in [0, n), on any threads and
 * in any order, and returns only when every call has returned. nome catches a
 * unit's failure inside job (no Rust panic reaches the executor's frames),
 * re-raises the lowest-index one on the rendering thread after the join, and
 * refuses an executor that skips, repeats or abandons a unit
 * (`executor-contract`). The function and user must be safe to call from any
 * thread that renders. THE THREAD COUNT NEVER CHANGES A BYTE; NULL is the
 * serial default, the byte reference. nome_config_threads is the stock pool
 * (threads 0 or 1: serial). Each returns 0, or -1 with nome_last_error. */
typedef void (*nome_job)(void *job_ctx, int32_t i);
typedef void (*nome_executor)(void *user, int32_t n, nome_job job, void *job_ctx);
int32_t nome_config_executor(nome_config *cfg, nome_executor fn, void *user);
int32_t nome_config_threads(nome_config *cfg, int32_t threads);
/* A RASTER BACKEND (docs/raster-backend.md, seam v3). A backend makes SESSIONS;
 * a session is opened at a render's first raster unit and closed when the
 * render ends (a scene keeps one across its frames). nome gives the session each
 * resource a unit names once (define), then hands it units to draw (render).
 * A unit is drawn by the backend only at a fast quality preset (thumbnail,
 * draft, preview) when `capabilities` (raster tape words, separated by spaces
 * or commas; an unknown word is ignored) covers everything it uses, its frame
 * format included; any other unit is drawn by the built-in.
 *
 * Every callback but notice and close returns 0, or nonzero with a
 * NUL-terminated reason in `error` (error_cap bytes): the render then fails with
 * `raster-backend-failed`, no retry. open stores the new session's handle (any
 * pointer; it is passed back) in *session. define gives the session one
 * resource. render draws a unit into dst: width * height * 4 samples in the
 * unit's frame format (one byte each for u8, two little-endian bytes for u16
 * and f16; dst_len is the byte count), rows top to bottom; dst is zeroed, or, when unit->damage_count >= 0, already holds the
 * previous frame (only the damage rectangles need drawing; ignoring the hint
 * and redrawing everything is fine). notice (may be NULL) hears one sentence a
 * unit: which rasteriser drew it, and why. close (may be NULL) releases the
 * session; nothing is called on it afterwards. Strings are NUL-terminated and
 * every pointer is valid only during the call. Words in tape, and in the data of a
 * picture or gradient resource, are little-endian 32-bit.
 *
 * serial = 0: render and notice may be called on several threads at once;
 * open, define and close never overlap each other. serial != 0: one session
 * call at a time, in the order made. name and capabilities are copied by
 * nome_config_raster_backend; the backend struct need not outlive the call, but
 * user and the callbacks must outlive every engine built from the config.
 * nome_config_raster_backend(cfg, NULL) restores the built-in rasteriser;
 * nome_config_raster_builtin_tape installs the built-in behind the port (the
 * reference: the built-in's bytes). Each returns 0, or -1 with nome_last_error. */
typedef struct nome_raster_frame_format {
    const char *sample;        /* "u8" | "u16" | "f16" */
    const char *alpha;         /* "premultiplied" | "straight" */
    const char *primaries;     /* "srgb" | "display-p3" | "rec2020" */
    const char *transfer;      /* "srgb" | "bt709" | "pq" | "hlg" | "linear" */
    const char *compositing;   /* "srgb" | "linear" */
    uint32_t reference_white;  /* nits where CSS white sits (203) */
} nome_raster_frame_format;
typedef struct nome_raster_rect {
    int32_t x0, y0, x1, y1;    /* x0, y0 inside; x1, y1 past */
} nome_raster_rect;
typedef struct nome_raster_unit {
    const char *kind;          /* "png-page" | "filter-island" | "backdrop-island" |
                                  "svg-filter-island" | "conic-island" | "filter-primitive" */
    int32_t index;             /* the page, or -1 */
    uint32_t width, height, dpi;
    nome_raster_frame_format format;
    uint64_t surface, frame;   /* ids of a frame of a sequence; 0 outside one */
    uint64_t previous;         /* with a hint: the previous frame's id on the surface */
    const nome_raster_rect *damage; /* with a hint: the changed regions */
    int32_t damage_count;      /* -1: no hint (damage is NULL); else 0..8 regions */
    const uint8_t *tape;       /* the raster tape v3 stream */
    size_t tape_len;
} nome_raster_unit;
typedef struct nome_raster_resource {
    uint64_t id;               /* a content hash */
    const char *kind;          /* "font" | "image" | "picture" | "gradient" | "empty" */
    uint32_t width, height, flags;
    const uint8_t *data;
    size_t data_len;
} nome_raster_resource;
typedef int32_t (*nome_raster_open)(void *user, void **session, char *error, int32_t error_cap);
typedef int32_t (*nome_raster_define)(void *session, const nome_raster_resource *resource,
                                      char *error, int32_t error_cap);
typedef int32_t (*nome_raster_render)(void *session, const nome_raster_unit *unit,
                                      uint8_t *dst, size_t dst_len, char *error, int32_t error_cap);
typedef void (*nome_raster_notice)(void *session, const char *text, int32_t text_len);
typedef void (*nome_raster_close)(void *session);
typedef struct nome_raster_backend {
    void *user;
    const char *name;
    const char *capabilities;
    int32_t serial;
    nome_raster_open open;
    nome_raster_define define;
    nome_raster_render render;
    nome_raster_notice notice; /* may be NULL */
    nome_raster_close close;   /* may be NULL */
} nome_raster_backend;
int32_t nome_config_raster_backend(nome_config *cfg, const nome_raster_backend *backend);
int32_t nome_config_raster_builtin_tape(nome_config *cfg);
/* A file the PDF embeds (D1300). mime "" is application/octet-stream;
 * relationship "" is Unspecified (else Source, Data, Alternative, Supplement,
 * EncryptedPayload, FormData, Schema); modified is "" or YYYY-MM-DDTHH:MM:SSZ.
 * With setting factur-x under PDF/A-3, factur-x.xml makes a Factur-X invoice.
 * Returns -1 and sets nome_last_error on a refused value. */
int32_t nome_config_attach(nome_config *cfg, const char *name, int32_t name_len,
                           const uint8_t *data, int32_t data_len,
                           const char *mime, int32_t mime_len,
                           const char *relationship, int32_t relationship_len,
                           const char *description, int32_t description_len,
                           const char *modified, int32_t modified_len);
/* The press's ICC profile (B13): a CMYK output profile the PDF embeds as its
 * PDF/X output intent and converts sRGB colour to, with setting pdf-x or
 * color-conversion cmyk. nome ships no press profile. */
int32_t nome_config_output_intent(nome_config *cfg, const uint8_t *profile, int32_t profile_len);

/* Registered dictionaries and resource packs (SPEC 5.3, B15; B22). Each
 * returns 0, or -1 with kin's reason in nome_last_error and the config
 * unchanged. Nothing is fetched.
 *
 * A hyphenation dictionary for a BCP 47 tag and every tag it prefixes, in
 * format "tex" (hyph-utf8 hyph-xx.tex), "pat" (hyph-xx.pat.txt) or "dic"
 * (LibreOffice hyph_xx_YY.dic); it outranks the built-in dictionary. */
int32_t nome_config_hyphenation(nome_config *cfg, const char *tag, int32_t tag_len,
                                const char *format, int32_t format_len,
                                const uint8_t *data, int32_t data_len);
/* A segmentation word list for Thai, Lao, Khmer or Myanmar, in format "icu"
 * (ICU's brkitr laodict.txt etc., one word a line). */
int32_t nome_config_segmentation(nome_config *cfg, const char *tag, int32_t tag_len,
                                 const char *format, int32_t format_len,
                                 const uint8_t *data, int32_t data_len);
/* A resource pack (nome-pack-NAME.nomepack): its dictionaries, word lists and
 * pack fonts, checked whole before anything is registered. */
int32_t nome_config_pack(nome_config *cfg, const uint8_t *data, int32_t data_len);

/* PACK REQUESTS (B15, D1462): emon's pack hook, for nome. A render whose
 * warnings name a missing hyphenation dictionary, word list or font asks for
 * it from nome's pinned catalogue; the hook answers each request with
 * NOME_PACK_FETCH (the curl fetcher, under NOME_PACKS_AUTO), NOME_PACK_PROVIDE
 * (data/len, which must stay valid after the hook returns; copied then),
 * NOME_PACK_DECLINE or NOME_PACK_DEFER (left missing for
 * this render). Every byte is checked against the request's size and SHA-256
 * before it is cached or registered; what is obtained is registered on a copy
 * of the config and the document rendered again, and what is not falls back
 * (no hyphenation, UAX #14 breaking, the configured fonts) with a note, never
 * an error. A config without the call, or in NOME_PACKS_NEVER with no hook,
 * asks nothing. cache_dir NULL is the `nome` command's cache, "" none; mirrors
 * newline-separated (a base, asked as BASE/sha256/HEX, or a template with
 * {sha}, {id}, {name}), after the catalogue's URLs or with replace=1 instead.
 * The callbacks run inline on the rendering thread; any may be NULL; every
 * string they see is NUL-terminated and borrowed for the call only. An event
 * callback answering nonzero cancels the download. */
/* D1473: NOME_PACKS_REQUIRED or'd into the mode makes a request that ends
 * without its bytes fail the render (its error `pack-required: NOTE | NOTE`)
 * instead of falling back; with NOME_PACKS_NEVER, any render that needs a pack. */
enum { NOME_PACKS_NEVER = 1, NOME_PACKS_CACHE = 2, NOME_PACKS_AUTO = 3, NOME_PACKS_REQUIRED = 16 };
enum { NOME_PACK_DEFER = 0, NOME_PACK_FETCH = 1, NOME_PACK_PROVIDE = 2, NOME_PACK_DECLINE = 3 };
enum { NOME_PACK_MISSING = 0, NOME_PACK_QUEUED = 1, NOME_PACK_DOWNLOADING = 2, NOME_PACK_VERIFYING = 3,
       NOME_PACK_READY = 4, NOME_PACK_FAILED = 5, NOME_PACK_DECLINED = 6 };
enum { NOME_PACK_START = 1, NOME_PACK_PROGRESS = 2, NOME_PACK_DONE = 3, NOME_PACK_FAIL = 4, NOME_PACK_CANCELLED = 5 };
typedef struct {
    const char *reason, *want, *kind, *pack, *tag, *format, *sha256, *licence, *version, *fallback;
    int64_t bytes;
    int32_t redistributable; /* 0: copyleft-only, nome never ships it -- the user's choice */
    const char *const *urls;
    int32_t url_count;
} nome_pack_request;
/* D1488: a hook may PROVIDE a source instead of bytes -- `size`, and
 * `read_at(source, offset, buf, len)` answering how many bytes it read (0 at
 * the end, -1 an error) -- with `data` NULL: nome checks `size` against the
 * most a pack's file may be before reading a byte, reads it whole before the
 * render returns, and never needs a path. It may hold the file or a ZIP of it
 * (`.icc`, `.icm`, `.zip`). The three fields after `len` are new; nome zeroes
 * them before the hook, so a hook built before ignores them. */
typedef struct {
    int32_t action; const uint8_t *data; int32_t len;
    int64_t size;
    int64_t (*read_at)(void *source, int64_t offset, uint8_t *buf, int64_t len);
    void *source;
} nome_pack_decision;
typedef struct {
    const char *pack; int32_t state; int64_t done, total;
    const char *mirror, *reason, *source; /* source on READY: memory, cache, provided, download */
} nome_pack_status;
typedef struct { int32_t kind; const char *pack; int64_t done, total; const char *mirror, *message; } nome_pack_event;
typedef void (*nome_pack_needed_fn)(void *user, const nome_pack_request *req, nome_pack_decision *out);
typedef void (*nome_pack_status_fn)(void *user, const nome_pack_status *status);
typedef int32_t (*nome_pack_event_fn)(void *user, const nome_pack_event *event);
int32_t nome_config_packs(nome_config *cfg, int32_t mode, const char *cache_dir, int32_t cache_len,
                          const char *mirrors, int32_t mirrors_len, int32_t replace,
                          nome_pack_needed_fn hook, nome_pack_status_fn status,
                          nome_pack_event_fn event, void *user);
/* The notes pack requests left (`pack-WHAT:ID[: DETAIL]; fallback: ...`), one
 * a line, drained; free with nome_str_free. */
nome_str nome_config_pack_notes(const nome_config *cfg);
/* D1483: caps the cache of the Packs nome_config_packs installed: after a file
 * is written the least recently used others are deleted (and their memos)
 * until the cache fits in `bytes`, never the file just written; 0 is no cap,
 * the default. Takes effect from the next write. Returns 0, or -1 for a
 * negative cap or a config with no Packs (nome_last_error). */
int32_t nome_config_pack_cache_limit(nome_config *cfg, int64_t bytes);
/* D1483: one line over every pack the config's Packs has answered, by its last
 * status: "packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0
 * unanswered" (served is ready, cached a served one that came from memory or
 * the cache, unanswered anything not yet ready, declined or failed). Not
 * drained; free with nome_str_free. Empty with no Packs. */
nome_str nome_config_pack_summary(const nome_config *cfg);
/* D1483: the same table as a JSON snapshot: {"requested":N,"served":N,
 * "cached":N,"declined":N,"failed":N,"unanswered":N,"packs":[{"pack":ID,
 * "state":NAME,"source":S,"done":N,"total":N,"mirror":URL,"reason":TEXT},...]},
 * packs in order of first sight; free with nome_str_free. Empty with no Packs. */
nome_str nome_config_pack_status_json(const nome_config *cfg);

/* Opt-in stock resolvers. Lists are newline-separated canonical names.
 * HTTP: max_bytes/timeout_ms=0 and max_redirects=-1 choose kin defaults;
 * deny_private_addrs=1 is the secure default. Registers http and https. */
int32_t nome_config_files(nome_config *cfg, const char *root, int32_t root_len,
                          const char *extensions, int32_t extensions_len);
int32_t nome_config_http(nome_config *cfg, const char *allow_hosts, int32_t hosts_len,
                         int32_t max_bytes, int32_t timeout_ms, int32_t max_redirects,
                         int32_t deny_private_addrs);

/* Page-area geometry in LayoutUnits (1/64 CSS px). Mode/dir are kin writing-mode
 * codes: horizontal-tb=0, ltr=0. First/next room are block-axis space. */
typedef struct {
    int32_t inline_size, first_room, next_room, mode, dir;
} nome_medium;
nome_medium nome_medium_new(int32_t inline_size, int32_t first_room,
                             int32_t next_room, int32_t mode, int32_t dir);
/* Owned PDF bytes or complete page PNGs in order.
 * Free the result with nome_bytes_free(ptr, *out_len).
 * On error returns NULL, clears *out_len and sets nome_last_error. */
const uint8_t *nome_render(const nome_engine *eng, const char *source, int32_t len,
                            nome_medium medium, int32_t *out_len);
/* BG1a (D1623): nome_render with the file handed to `write` as it is made, in
 * order, instead of returned -- the same bytes. `write` runs on the rendering
 * thread and answers 0 for bytes taken; anything else stops the render with
 * the error `sink-failed` (kind refused), and the callback may then have
 * received a prefix of the file. A file nome refuses after its first bytes went
 * out is `emit-incomplete`. Returns 0, or -1 with nome_last_error. */
typedef int32_t (*nome_write_fn)(void *user, const uint8_t *bytes, int32_t len);
int32_t nome_render_to(const nome_engine *eng, const char *source, int32_t len,
                       nome_medium medium, nome_write_fn write, void *user);

/* What an expander answers. EVERY PART IS OPTIONAL and an empty part is a part
 * DECLINED (SPEC §2.0.1): a declined shadow root is not a failure, and the
 * element is still recorded as expanded. The pointers are the expander's and
 * are read, and copied, right after it returns (not before): they must be valid
 * then -- see MEMORY above. */
typedef struct {
    const char *shadow;
    int32_t shadow_len;
    const char *children;
    int32_t children_len;
    const char *state;
    int32_t state_len;
} nome_answer;

/* CALLED INLINE, ON NOME'S STACK. Fill `*out` and return.
 *
 * AND RE-ENTRANTLY, if it calls `nome_ctx_expand`: that runs the chain above the
 * element it asks for, which means OTHER EXPANDERS RUN ON THIS SAME STACK before
 * this call returns. So scratch storage an expander writes its answer into must be
 * per-call and not `static` -- a shared buffer is written by the callee and read by
 * the caller, and the symptom is one element answering another's shadow root. The
 * `out` pointers must stay valid AFTER this returns: nome copies them then, before
 * it runs anything else of yours. A pointer into this function's own stack frame
 * is invalid by then. Keep the strings in a heap block or a buffer the expander
 * owns, freed or reused at its next call. */
typedef void (*nome_expander_fn)(nome_context *ctx, nome_answer *out,
                                 void *user);

/* Registers an expander for a tag. `token` may be NULL, AND THAT IS NOT THE SAME
 * AS AN EMPTY TOKEN: SPEC §2.0.1 makes no token a token VALUE, so a document
 * recorded under one is stale under the other. */
void nome_config_expander(nome_config *cfg, const char *tag, int32_t tag_len,
                          nome_expander_fn f, void *user,
                          const char *token, int32_t token_len);

/* --- generators (BG3b, SPEC §2.0.5) ----------------------------------------
 *
 * A GENERATOR is a data-driven expander: `open` is called with the element's
 * context and answers its FRAME -- the `head` and `tail` of the element's
 * shadow root, e.g. `<style>…</style><table><tbody>` and `</tbody></table>`,
 * and the state recorded in its annotation -- and a row source `*rows` (any
 * pointer of yours); `next` is then pulled for CHUNKS of complete rows until it
 * says they have ended, and `close` is called EXACTLY ONCE for every source
 * `open` answered: after the end, after an error, after a refusal alike. The
 * element's shadow root is `head + chunks + tail`, so the PDF is byte for byte
 * the same rows written as a declarative shadow root.
 *
 * STATUS CODES, because a C callback cannot raise: `open` answers 0 (or -1),
 * `next` NOME_GEN_CHUNK with `*chunk`/`*chunk_len` set, NOME_GEN_END, or
 * NOME_GEN_ERROR, `close` 0 (or -1). Before answering -1 a callback says why
 * with `nome_gen_fail` (in `open`, `nome_ctx_fail` works too, and fails the
 * open even when it answers 0 -- the source it answered is then closed, its
 * error dropped, so nothing it allocated is lost); the render then fails with
 * `generator-failed: the generator for <TAG> failed at chunk N: WHY` (or
 * `opening`, `closing`), kind `refused`. `want` is a hint: about one and a half
 * pages of rows.
 *
 * MEMORY, as an expander's answer: the frame's strings and a chunk are read
 * right after the callback returns and copied before nome calls anything of
 * yours again, so keep them in storage the row source owns (not the callback's
 * stack) and reuse it at the next call. By default each chunk is read once a
 * render (memoised: the render a pack request runs again replays it);
 * `replayable` non-zero opens the source again for every pass instead. Every
 * byte counts against the `generated-bytes` limit and every chunk against the
 * `work` gas (docs/limits.md). */
typedef struct {
    const char *head;
    int32_t head_len;
    const char *tail;
    int32_t tail_len;
    const char *state;
    int32_t state_len;
} nome_frame;

enum nome_gen_status {
    NOME_GEN_ERROR = -1,
    NOME_GEN_END = 0,
    NOME_GEN_CHUNK = 1
};

typedef int32_t (*nome_gen_open_fn)(nome_context *ctx, nome_frame *frame,
                                    void **rows, void *user);
typedef int32_t (*nome_gen_next_fn)(void *rows, int32_t want,
                                    const char **chunk, int32_t *chunk_len,
                                    void *user);
typedef int32_t (*nome_gen_close_fn)(void *rows, void *user);

/* Registers a generator for a tag; `close` may be NULL (nothing to close).
 * `token` NULL is no token, as for `nome_config_expander`. Answers 0, or -1
 * (`nome_last_error`) for a NULL config, `open` or `next`. */
int32_t nome_config_generator(nome_config *cfg, const char *tag, int32_t tag_len,
                              nome_gen_open_fn open, nome_gen_next_fn next,
                              nome_gen_close_fn close, void *user,
                              const char *token, int32_t token_len,
                              int32_t replayable);

/* A generator callback's words for the -1 it is about to answer: the cause in
 * the render's `generator-failed` sentence. */
void nome_gen_fail(const char *why, int32_t len);

/* A resolver for a scheme (SPEC §5.3). Answers the bytes, or NULL with
 * `*out_len` 0 for "there is nothing there" -- which is FINAL. `url` is borrowed
 * for the call and is NOT NUL-terminated (`url_len` is). The returned bytes are
 * copied after the resolver returns, so they must still be valid then (a heap
 * block or a buffer freed or reused at the resolver's next call, never its own
 * stack); nome never frees them. */
typedef const uint8_t *(*nome_resolver_fn)(const char *url, int32_t url_len,
                                           int32_t *out_len, void *user);
void nome_config_resolver(nome_config *cfg, const char *scheme, int32_t len,
                          nome_resolver_fn f, void *user);

/* The expansion provider (SPEC §2.0.2). `acquire` answers an opaque pointer, or
 * NULL for a key it does not have -- WHICH IS STILL AN ACQUISITION and is still
 * released. The engine releases everything when the run ends, newest first,
 * including when the run ends in an error. */
typedef void *(*nome_acquire_fn)(const char *key, int32_t key_len, void *user);
typedef void (*nome_release_fn)(void *thing, void *user);
void nome_config_provider(nome_config *cfg, nome_acquire_fn acquire,
                          nome_release_fn release, void *user);

/* --- the engine and the document ----------------------------------------- */

/* Reads the config ONCE; a later change to it does not reach this engine. */
nome_engine *nome_engine_new(const nome_config *cfg);
void nome_engine_free(nome_engine *eng);

/* SPEC §8's stage 0 and stage 1. NULL on a refusal -- see `nome_last_error`. */
nome_document *nome_expand(const nome_engine *eng, const char *src,
                           int32_t len);
void nome_document_free(nome_document *doc);

/* THE BUILT DOM IS THE DOCUMENT INPUT (D1467). A front end -- nome's HTML
 * parser (`nome_expand`), its XHTML reader, or a parser you bring -- builds a
 * tree; `nome_expand_tree` expands it. Nodes are int32 ids, made detached and
 * attached once with `nome_tree_append`. Namespaces are URIs (empty: none).
 * `xml` non-zero makes an XML document: element and attribute names compare
 * exactly in selectors, and it is never in quirks mode. Every call answers -1
 * on a refusal, with the sentence in `nome_last_error`. */
typedef struct nome_tree nome_tree;
nome_tree *nome_tree_new(int32_t xml);
void nome_tree_free(nome_tree *t);
int32_t nome_tree_document(const nome_tree *t);
int32_t nome_tree_element(nome_tree *t, const char *ns, int32_t ns_len,
                          const char *name, int32_t name_len);
int32_t nome_tree_attr(nome_tree *t, int32_t el, const char *ns, int32_t ns_len,
                       const char *name, int32_t name_len,
                       const char *value, int32_t value_len);
int32_t nome_tree_text(nome_tree *t, const char *data, int32_t len);
int32_t nome_tree_comment(nome_tree *t, const char *data, int32_t len);
int32_t nome_tree_pi(nome_tree *t, const char *target, int32_t target_len,
                     const char *data, int32_t data_len);
int32_t nome_tree_doctype(nome_tree *t, const char *name, int32_t name_len,
                          const char *public_id, int32_t public_len,
                          const char *system_id, int32_t system_len);
int32_t nome_tree_append(nome_tree *t, int32_t parent, int32_t child);
/* THE XHTML COMPILER (D1468): the document's bytes (UTF-8 or BOM-marked UTF-16)
 * into an XML tree, or NULL with line, column and reason in `nome_last_error`.
 * Compiled for `eng` (D1534): its config's `entities` limit, and every other
 * limit a compile reaches, is in force for the compile (a breach is kind
 * `limit`). Absent from a library built without it; define NOME_NO_XHTML to
 * match. */
#ifndef NOME_NO_XHTML
nome_tree *nome_compile_xhtml(const nome_engine *eng, const char *src, int32_t len);
#endif
/* Stage 0 and stage 1 on a built tree. CONSUMES `t` (freed either way). */
nome_document *nome_expand_tree(const nome_engine *eng, nome_tree *t);

/* Stage 2: the positions a `<link>` or an `@import` reserved, filled. Answers
 * how many, or -1 on a breached limit. */
int32_t nome_resolve(nome_document *doc, const nome_engine *eng);

/* --- what a document answers --------------------------------------------- */

/* Every element in document order, shadow trees included. `*out_len` is how
 * many; the array is owned by the caller and freed with `nome_i32s_free`. */
int32_t *nome_elements(nome_document *doc, int32_t *out_len);
void nome_i32s_free(int32_t *p, int32_t len);

int32_t nome_document_element(nome_document *doc);
int32_t nome_quirks(nome_document *doc);
nome_str nome_tag_name(nome_document *doc, int32_t el);
nome_str nome_attr(nome_document *doc, int32_t el, const char *name,
                   int32_t len);
/* The text of an element's light children, flattened. */
nome_str nome_child_text(nome_document *doc, int32_t el);
/* Its shadow root's text, or "" for an element with none -- which
 * `nome_shadow_root` tells apart, because an EMPTY shadow root and no shadow
 * root are different documents. */
nome_str nome_shadow_text(nome_document *doc, int32_t el);
int32_t nome_shadow_root(nome_document *doc, int32_t el);
/* A property's computed value as CSS text, or its initial value. */
nome_str nome_value(nome_document *doc, int32_t el, const char *prop,
                    int32_t len);
nome_str nome_registry_comment(nome_document *doc);
/* The lazy-expansion diagnostic (BG2a, SPEC §2.0.4), asked after nome_resolve:
 * a line per shadow host the engine expanded -- its tag name, its node number
 * and `lazy`, or `eager` and the first reason it could not be laid out as it
 * is reached (`replaces-children`, `queried`, `not-block-level`,
 * `not-block-container`, `out-of-flow`, `parent-not-in-order`,
 * `intrinsic-ancestor`, `undeclared-resources`). "" when none. */
nome_str nome_lazy_eligibility(nome_document *doc, const nome_engine *eng);
/* 0 no annotation, 1 annotated with no payload, 2 annotated with one -- three
 * and not two, because SPEC §2.0.1 makes recording nothing and recording the
 * empty string different facts. */
int32_t nome_expanded(nome_document *doc, int32_t el);
nome_str nome_expanded_state(nome_document *doc, int32_t el);
int32_t nome_outstanding(nome_document *doc);
int64_t nome_resource_bytes(nome_document *doc);

/* --- what an expander may ask -------------------------------------------- */

int32_t nome_ctx_element(nome_context *ctx);
nome_str nome_ctx_tag_name(nome_context *ctx);
nome_str nome_ctx_attr(nome_context *ctx, const char *name, int32_t len);
/* Whether the CALLER is still in the tree. 0 means stop: anything computed now
 * is discarded (SPEC §2.0.2). */
int32_t nome_ctx_live(nome_context *ctx);
/* The document being expanded -- available MID-EXPANSION, which is the point:
 * `nome_expand` has not returned, and `nome_ctx_expand` needs a node. */
nome_document *nome_ctx_document(nome_context *ctx);
/* Another element's recorded state; `*out_has` distinguishes absent from empty. */
nome_str nome_ctx_state(nome_context *ctx, int32_t node, int32_t *out_has);
/* A resource, through the registry so that caching and determinism hold (SPEC
 * §2.0.2). NULL when it does not resolve. */
const uint8_t *nome_ctx_resource(nome_context *ctx, const char *ref,
                                 int32_t len, int32_t *out_len);
void nome_bytes_free(const uint8_t *p, int32_t len);
void *nome_ctx_acquire(nome_context *ctx, const char *key, int32_t len);
void nome_ctx_release(nome_context *ctx, void *thing);

/* `ctx.expand(node)`: another element expanded to COMPLETION before this one
 * resumes (SPEC §2.0.2). Answers one of `nome_outcome`, or -1 when the expansion
 * was refused because it would cycle -- `nome_last_error` says which chain. */
enum nome_outcome {
    NOME_EXPANDED = 0,
    NOME_ALREADY_EXPANDED = 1,
    NOME_NO_EXPANDER = 2,
    NOME_NOT_CUSTOM = 3
};
/* An expander saying it cannot go on -- SPEC §2.0.2's "including when the run
 * ends in an error", from the embedder's side.
 *
 * WHY THE C API HAS THIS AND THE OTHER BINDINGS DO NOT: an expander in Go, Java,
 * C# or Rust fails by raising, and its own language carries that through nome's
 * frames to the end-of-run sweep. A C callback cannot -- unwinding Rust through a
 * C frame is undefined. So without this, a C embedder whose data source was down
 * had no way to stop a run.
 *
 * RECORDED AND NOT RAISED. Return from the expander as usual; what it answered is
 * discarded, every acquisition is released, and `nome_expand` answers NULL with
 * this message in `nome_last_error`. */
void nome_ctx_fail(nome_context *ctx, const char *why, int32_t len);

int32_t nome_ctx_expand(nome_context *ctx, int32_t node,
                        nome_str *out_state, int32_t *out_has,
                        int32_t *out_live);

/* --- scenes and frame sequences (VT5, SPEC-VT 5 and 6) ---------------------
 *
 * A SCENE is a document and its timeline, read once; a SEQUENCE of it is exact
 * frame times (`range` "A..B", either end optional, "" the whole scene; `fps`
 * "30", "24000/1001", "" the timeline's, else 30), drawn as PICTURES: a
 * picture is a run of `span` identical consecutive frames, starting at frame
 * `index`, at `time` (canonical text, "0.7s", "1001/24000s"). `settings` is
 * `name=value` a line (a quality preset, output-scale, raster-dpi, ...), ""
 * none. Pixels are width * height * 4 bytes of RGBA8, premultiplied unless the
 * stream's format is "rgba8-straight"; `damage`, when damage_count >= 0, lists
 * the regions outside which a picture is the previous one's (0 regions: the
 * same pictures), -1 is unknown. Everything nome hands a callback is borrowed
 * for that call. Every call answers -1 (NULL) on a failure, with
 * nome_last_error and its kind: a sequence past the `frames` limit is kind
 * `limit`, refused before any picture is drawn. */
typedef struct nome_scene nome_scene;
/* `timeline` NULL reads the document's own <script
 * type="application/nome-timeline+json">; a timeline with errors still makes a
 * scene whose diagnostics say what is wrong, and whose sequences refuse. */
nome_scene *nome_scene_new(const nome_engine *eng, const char *src, int32_t len,
                           const char *timeline, int32_t timeline_len);
void nome_scene_free(nome_scene *scene);
/* One timeline diagnostic (SPEC-VT 7): name (`vt-...`), severity (error,
 * warning, info), message, the cue's id, an RFC 6901 pointer, a 1-based line
 * and column (0: no place). */
typedef struct {
    nome_str name, severity, message, cue, pointer;
    int32_t line, col;
} nome_diagnostic;
/* Every diagnostic, `*out_len` of them (NULL when none); free the array and its
 * strings with nome_diagnostics_free. */
nome_diagnostic *nome_scene_diagnostics(const nome_scene *scene, int32_t *out_len);
void nome_diagnostics_free(nome_diagnostic *diagnostics, int32_t len);
/* The authored size in CSS px (the timeline's size, else 1920x1080); 0, or -1. */
int32_t nome_scene_size(const nome_scene *scene, int32_t *width, int32_t *height);

typedef struct nome_picture {
    int32_t index, span;
    const char *time;
    uint32_t width, height;
    const uint8_t *pixels;
    size_t pixels_len;
    const nome_raster_rect *damage;
    int32_t damage_count;
} nome_picture;
/* Each picture, in index order, one call at a time. Answer 0 to go on; a
 * positive answer stops the sequence, and nome_scene_frames answers it with no
 * error recorded. Pixels are premultiplied RGBA8. Returns 0 when every picture
 * was given, the callback's answer when it stopped, or -1. */
typedef int32_t (*nome_picture_fn)(void *user, const nome_picture *picture);
int32_t nome_scene_frames(const nome_scene *scene, const char *range, int32_t range_len,
                          const char *fps, int32_t fps_len, const char *settings, int32_t settings_len,
                          nome_picture_fn each, void *user);

/* THE ENCODER PORT (VT-160): what makes a file of a sequence. `formats` are
 * frame format names, best first, separated by spaces or commas ("rgba8"
 * premultiplied, "rgba8-straight"); `alpha` 0 says the encoder keeps no alpha
 * (a frame with transparency then adds the warning vt-alpha-dropped); `audio` 0
 * says it takes no audio (VT7). open
 * gets the stream and stores its session handle (any pointer) in *session;
 * frame gets each picture in index order; finish flushes and stores the bytes
 * it wrote in *written; notice (may be NULL) hears one sentence about the
 * stream; close (may be NULL) is called once for every session open made,
 * after finish or a failure. Each writes its bytes through `write(write_user,
 * ...)`, which answers 0, or nonzero when the caller's writer refused them.
 * open, frame and finish answer 0, or nonzero with a NUL-terminated reason in
 * `error` (error_cap bytes): the encode then fails with `encoder-failed: the
 * `NAME` encoder failed: REASON`, kind refused, and no retry. */
typedef struct nome_audio_blob {
    const uint8_t *bytes;
    size_t len;
} nome_audio_blob;
typedef struct nome_stream_info {
    uint32_t width, height;
    const char *fps;        /* the rate, an exact "N/D" */
    const char *start, *duration;
    const char *format;     /* the frame format chosen from `formats` */
    int32_t frames, pictures, dpi;
    /* VT7: the sequence's audio plan. `audio` is its canonical JSON ("" for a
     * silent sequence; rate, channels, layout, start, duration, samples,
     * sources [{source,url,file}], segments [...]), the same bytes on every
     * host. audio_blobs[i] is plan source i's bytes (borrowed for the call);
     * `bytes` is NULL when the encoder's `audio` is 0. */
    const char *audio;
    int32_t audio_sources;
    const nome_audio_blob *audio_blobs;
} nome_stream_info;
typedef int32_t (*nome_encoder_open_fn)(void *user, const nome_stream_info *info, nome_write_fn write,
                                        void *write_user, void **session, char *error, int32_t error_cap);
typedef int32_t (*nome_encoder_frame_fn)(void *session, const nome_picture *picture, nome_write_fn write,
                                         void *write_user, char *error, int32_t error_cap);
typedef int32_t (*nome_encoder_finish_fn)(void *session, nome_write_fn write, void *write_user,
                                          int64_t *written, char *error, int32_t error_cap);
typedef void (*nome_encoder_notice_fn)(void *session, const char *text, int32_t text_len);
typedef void (*nome_encoder_close_fn)(void *session);
typedef struct nome_encoder {
    void *user;
    const char *name;
    const char *formats;
    int32_t alpha;
    int32_t audio;                 /* 0: takes no audio (a scene with sound adds vt-audio-dropped, once) */
    nome_encoder_open_fn open;
    nome_encoder_frame_fn frame;
    nome_encoder_finish_fn finish;
    nome_encoder_notice_fn notice; /* may be NULL */
    nome_encoder_close_fn close;   /* may be NULL */
} nome_encoder;
/* One of nome's built-in encoders -- "gif", "apng", or "png" (a PNG datastream
 * a frame) -- as an encoder table a program may call, wrap, or pass to
 * nome_scene_encode; NULL and kind config for a name nome does not know. Free
 * with nome_encoder_free, which frees only what nome_encoder_builtin answered. */
nome_encoder *nome_encoder_builtin(const char *name, int32_t len);
void nome_encoder_free(nome_encoder *encoder);
/* Renders the sequence through `encoder` (read during the call; NULL is
 * `vt-encoder-required`: a library never picks one), its bytes handed to
 * `write` as they are made. Returns what the encoder says it wrote, or -1. */
int64_t nome_scene_encode(const nome_scene *scene, const char *range, int32_t range_len,
                          const char *fps, int32_t fps_len, const char *settings, int32_t settings_len,
                          const nome_encoder *encoder, nome_write_fn write, void *user);

/* The sequence's audio plan (VT7): its canonical JSON, and, when `blobs` is not
 * NULL, *blob_count strings in *blobs, one per plan source in `sources` order,
 * each the bytes the resource port loaded for it. Free *blobs with
 * nome_audio_blobs_free. Renders no frame. An empty string is an error (the
 * plan is always a JSON object): see nome_last_error. */
nome_str nome_scene_audio(const nome_scene *scene, const char *range, int32_t range_len,
                          const char *fps, int32_t fps_len, nome_str **blobs, int32_t *blob_count);
void nome_audio_blobs_free(nome_str *blobs, int32_t count);

/* THE MEDIADECODER PORT (VT6, SPEC-VT 4): what a `<video>` or `<audio>` shows.
 * nome decodes no media. A decoder is a table of callbacks called inline,
 * copied by nome_config_media_decoder (NULL: none -- posters only, and media
 * with no duration); `name` and `capabilities` (words, `video`, `audio-probe`,
 * separated by spaces or commas) are NUL-terminated. open is given the bytes
 * the resource port loaded for an element's `src` (borrowed for the call) and
 * its URL; it fills `*info` (strings borrowed until it returns; `duration` an
 * exact time text such as "4s" or "1001/24000s", "" when unknown; `fps` "N/D"
 * or ""; `primaries`/`transfer` "" for sRGB), stores its session handle (any
 * pointer) in *session, and answers 0. frame is asked for the picture at media
 * time `time` (the decoder's frame with the greatest presentation time <= it)
 * at about width x height, in `format` ("rgba8"); both are hints. It fills
 * `*frame`: the frame's presentation time, its size, its format ("" or "rgba8"
 * premultiplied, "rgba8-straight") and `pixels` (width * height * 4 bytes, rows
 * top to bottom, owned by the session until its next call; NULL is an absent
 * frame: the element shows its poster) and answers 0. close (may be NULL) is
 * called once for every session open made, and nothing is called after; a
 * nonzero answer is reported by nome_scene_close. notice (may be NULL) hears
 * one sentence about the source. open, frame and close answer 0, or nonzero
 * with a NUL-terminated reason in `error` (error_cap bytes): the render then
 * fails with `media-decoder-failed: the `NAME` decoder ...: REASON`, kind
 * refused, and the scene renders again later. nome serialises one session's
 * calls. */
typedef struct nome_media_info {
    const char *duration;
    uint32_t width, height;
    const char *fps;
    const char *primaries, *transfer;
    int32_t has_audio;
} nome_media_info;
typedef struct nome_media_request {
    const char *time;
    uint32_t width, height;
    const char *format;
} nome_media_request;
typedef struct nome_media_frame {
    const char *time;
    uint32_t width, height;
    const char *format;
    const uint8_t *pixels;
    size_t pixels_len;
} nome_media_frame;
typedef int32_t (*nome_media_open_fn)(void *user, const uint8_t *blob, size_t blob_len, const char *url,
                                      int32_t url_len, nome_media_info *info, void **session,
                                      char *error, int32_t error_cap);
typedef int32_t (*nome_media_frame_fn)(void *session, const nome_media_request *request,
                                       nome_media_frame *frame, char *error, int32_t error_cap);
typedef void (*nome_media_notice_fn)(void *session, const char *text, int32_t text_len);
typedef int32_t (*nome_media_close_fn)(void *session, char *error, int32_t error_cap);
typedef struct nome_media_decoder {
    void *user;
    const char *name;
    const char *capabilities;
    nome_media_open_fn open;
    nome_media_frame_fn frame;
    nome_media_notice_fn notice; /* may be NULL */
    nome_media_close_fn close;   /* may be NULL */
} nome_media_decoder;
int32_t nome_config_media_decoder(nome_config *cfg, const nome_media_decoder *decoder);
/* Closes the scene's media sessions (a scene made with a decoder holds one a
 * source); it renders again after, reopening them. nome_scene_free closes them
 * too, its errors unheard. 0, or -1 with `media-decoder-failed`. */
int32_t nome_scene_close(const nome_scene *scene);

#ifdef __cplusplus
}
#endif

#endif /* NOME_H */
