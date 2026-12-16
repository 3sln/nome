#include "nome.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { const char *head, *tail; } frame;
typedef struct { FILE *file; char chunk[32 * (256 * 9 + 19)]; } ledger;

static int32_t fail(const char *message) {
    nome_gen_fail(message, (int32_t)strlen(message));
    return NOME_GEN_ERROR;
}

static int32_t ledger_open(nome_context *ctx, nome_frame *answer, void **source, void *user) {
    (void)ctx;
    const frame *parts = user;
    ledger *rows = malloc(sizeof *rows);
    if (!rows) return fail("cannot allocate the row cursor");
    rows->file = fopen("ledger.tsv", "r");
    if (!rows->file || !fgets(rows->chunk, sizeof rows->chunk, rows->file)) {
        if (rows->file) fclose(rows->file);
        free(rows);
        return fail("cannot read the ledger header");
    }
    answer->head = parts->head;
    answer->head_len = (int32_t)strlen(parts->head);
    answer->tail = parts->tail;
    answer->tail_len = (int32_t)strlen(parts->tail);
    *source = rows;
    return 0;
}

static int32_t ledger_next(void *source, int32_t want, const char **chunk, int32_t *len, void *user) {
    (void)user;
    ledger *rows = source;
    char line[256];  /* The example TSV has short records with no quoted fields. */
    char *out = rows->chunk;
    int32_t count = want < 1 ? 1 : want > 32 ? 32 : want;
    for (int32_t i = 0; i < count && fgets(line, sizeof line, rows->file); i++) {
        if (!strchr(line, '\n')) return fail("incomplete ledger record");
        memcpy(out, "<tr><td>", 8);
        out += 8;
        for (char *p = line; *p != '\n'; p++) {
            const char *text = NULL;
            switch (*p) {
                case '\t': text = "</td><td>"; break;
                case '&': text = "&amp;"; break;
                case '<': text = "&lt;"; break;
                case '>': text = "&gt;"; break;
                default: *out++ = *p; break;
            }
            if (text) {
                size_t size = strlen(text);
                memcpy(out, text, size);
                out += size;
            }
        }
        memcpy(out, "</td></tr>\n", 11);
        out += 11;
    }
    if (ferror(rows->file)) return fail("cannot read the next ledger record");
    *chunk = rows->chunk;
    *len = (int32_t)(out - rows->chunk);
    return *len ? NOME_GEN_CHUNK : NOME_GEN_END;
}

static int32_t ledger_close(void *source, void *user) {
    (void)user;
    ledger *rows = source;
    int rc = fclose(rows->file);
    free(rows);
    return rc == 0 ? 0 : fail("cannot close the ledger");
}

static int read_file(const char *path, char *text, size_t size) {
    FILE *file = fopen(path, "rb");
    if (!file) return 0;
    size_t n = fread(text, 1, size - 1, file);
    int ok = feof(file) && !ferror(file);
    fclose(file);
    text[n] = '\0';
    return ok;
}

int main(void) {
    char html[4096], markup[4096];
    const char marker[] = "<!--rows-->";
    if (!read_file("index.html", html, sizeof html) || !read_file("frame.html", markup, sizeof markup))
        return EXIT_FAILURE;
    char *slot = strstr(markup, marker);
    if (!slot) return EXIT_FAILURE;
    *slot = '\0';
    frame parts = { markup, slot + sizeof marker - 1 };
    nome_config *config = nome_config_new();
    if (nome_config_generator(config, "x-ledger", 8, ledger_open, ledger_next, ledger_close,
                              &parts, NULL, 0, 0) != 0) {
        nome_config_free(config);
        return EXIT_FAILURE;
    }
    nome_engine *engine = nome_engine_new(config);
    int32_t len = 0;
    const uint8_t *pdf = nome_render(engine, html, (int32_t)strlen(html),
                                      nome_medium_new(794 * 64, 1123 * 64, 1123 * 64, 0, 0), &len);
    int rc = EXIT_FAILURE;
    if (pdf) {
        FILE *out = fopen("out.pdf", "wb");
        if (out) {
            size_t n = fwrite(pdf, 1, len, out);
            if (fclose(out) == 0 && n == (size_t)len) rc = EXIT_SUCCESS;
        }
        nome_bytes_free(pdf, len);
    } else {
        nome_str message = nome_last_error();
        fprintf(stderr, "%.*s\n", message.len, message.ptr);
        nome_str_free(message);
    }
    nome_engine_free(engine);
    nome_config_free(config);
    return rc;
}
