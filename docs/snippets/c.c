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
