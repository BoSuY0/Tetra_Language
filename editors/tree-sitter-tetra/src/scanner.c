#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <tree_sitter/parser.h>

enum token { NEWLINE, INDENT, DEDENT };

typedef struct {
    // Store columns as bytes so a scanner state fits the serialization buffer.
    uint8_t columns[128];
    uint8_t depth;
    bool emitted_eof_line;
} Scanner;

void *tree_sitter_tetra_external_scanner_create(void) {
    return calloc(1, sizeof(Scanner));
}

void tree_sitter_tetra_external_scanner_destroy(void *p) { free(p); }

unsigned tree_sitter_tetra_external_scanner_serialize(void *p, char *out) {
    Scanner *s = p;
    out[0] = s->emitted_eof_line;
    for (unsigned i = 1; i <= s->depth; i++) out[i] = (char)s->columns[i];
    return s->depth + 1;
}

void tree_sitter_tetra_external_scanner_deserialize(void *p, const char *in, unsigned length) {
    Scanner *s = p;
    *s = (Scanner){0};
    if (length < 1 || length > sizeof(s->columns)) return;
    s->emitted_eof_line = in[0] != 0;
    s->depth = length - 1;
    for (unsigned i = 1; i <= s->depth; i++) s->columns[i] = (uint8_t)in[i];
}

bool tree_sitter_tetra_external_scanner_scan(void *p, TSLexer *lexer, const bool *valid) {
    Scanner *s = p;
    if (valid[NEWLINE] && (lexer->lookahead == '\n' || lexer->lookahead == '\r')) {
        if (lexer->lookahead == '\r') lexer->advance(lexer, false);
        if (lexer->lookahead == '\n') lexer->advance(lexer, false);
        lexer->mark_end(lexer);
        lexer->result_symbol = NEWLINE;
        return true;
    }
    if (lexer->eof(lexer)) {
        if (valid[NEWLINE] && lexer->get_column(lexer) > 0 && !s->emitted_eof_line) {
            s->emitted_eof_line = true;
            lexer->result_symbol = NEWLINE;
            return true;
        }
        if (valid[DEDENT] && s->depth) {
            s->depth--;
            lexer->result_symbol = DEDENT;
            return true;
        }
        return false;
    }
    if ((!valid[INDENT] && !valid[DEDENT]) || lexer->get_column(lexer) != 0) return false;
    lexer->mark_end(lexer);
    unsigned col = 0;
    while (lexer->lookahead == ' ' || lexer->lookahead == '\t') {
        col += lexer->lookahead == '\t' ? 4 : 1;
        lexer->advance(lexer, false);
    }
    if (lexer->lookahead == '/' || lexer->lookahead == '#' || lexer->lookahead == '\n' ||
        lexer->lookahead == '\r' || lexer->eof(lexer)) return false;
    if (col < s->columns[s->depth] && s->depth && valid[DEDENT]) {
        s->depth--;
        lexer->result_symbol = DEDENT;
        return true;
    }
    if (col > s->columns[s->depth] && col <= 255 && s->depth < 127 && valid[INDENT]) {
        s->columns[++s->depth] = (uint8_t)col;
        lexer->mark_end(lexer);
        lexer->result_symbol = INDENT;
        return true;
    }
    return false;
}
