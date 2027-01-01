package com._3sln.nome;

/**
 * VT5: a frame sequence -- {@code range} {@code A..B} (times, {@code f} frames or
 * marks; either end may be left out; empty is the whole scene) and {@code fps}
 * ({@code 30}, {@code 24000/1001}, {@code 29.97}; empty is the timeline's, else 30).
 */
public final class Sequence {
    public final String range, fps;
    public Sequence(String range, String fps) { this.range = range == null ? "" : range; this.fps = fps == null ? "" : fps; }
}
