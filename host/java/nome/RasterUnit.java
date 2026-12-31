package com._3sln.nome;

/**
 * One unit a {@link RasterSession} draws. {@code kind} is {@code "png-page"},
 * {@code "filter-island"}, {@code "backdrop-island"},
 * {@code "svg-filter-island"}, {@code "conic-island"} or
 * {@code "filter-primitive"}; {@code index} the page, or -1. {@code surface}
 * and {@code frame} identify a frame of a sequence (0 outside one);
 * {@code damage} is the changed-region hint, or null; {@code tape} is the
 * raster tape v3 stream (little-endian words).
 */
public final class RasterUnit {
    public final String kind;
    public final int index, width, height, dpi;
    public final RasterFrameFormat format;
    public final long surface, frame;
    public final RasterDamage damage;
    public final byte[] tape;

    public RasterUnit(String kind, int index, int width, int height, int dpi, RasterFrameFormat format,
                      long surface, long frame, RasterDamage damage, byte[] tape) {
        this.kind = kind; this.index = index; this.width = width; this.height = height; this.dpi = dpi;
        this.format = format; this.surface = surface; this.frame = frame; this.damage = damage; this.tape = tape;
    }
}
