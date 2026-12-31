package com._3sln.nome;

/**
 * One timeline diagnostic (SPEC-VT 7): its name ({@code vt-...}), severity
 * ({@code error}, {@code warning}, {@code info}), message, the cue's id, an
 * RFC 6901 pointer into the timeline, and a 1-based line and column (code
 * points; 0 when it has no place).
 */
public final class Diagnostic {
    public final String name, severity, message, cue, pointer;
    public final int line, col;

    Diagnostic(String name, String severity, String message, String cue, String pointer, int line, int col) {
        this.name = name; this.severity = severity; this.message = message;
        this.cue = cue; this.pointer = pointer; this.line = line; this.col = col;
    }
}
