package com._3sln.nome;

/**
 * A resource a raster unit names by id (VT-103). {@code kind} is
 * {@code "font"} ({@code data} the face's file bytes), {@code "image"}
 * ({@code data} straight-alpha RGBA8, {@code width} x {@code height}, red
 * first; {@code flags} bit 0 the smooth sampling hint), {@code "picture"} or
 * {@code "gradient"} ({@code data} the resource's raster tape words,
 * little-endian) or {@code "empty"} (an image of nothing).
 */
public final class RasterResource {
    public final long id;
    public final String kind;
    public final int width, height, flags;
    public final byte[] data;

    public RasterResource(long id, String kind, int width, int height, int flags, byte[] data) {
        this.id = id; this.kind = kind; this.width = width; this.height = height; this.flags = flags; this.data = data;
    }
}
