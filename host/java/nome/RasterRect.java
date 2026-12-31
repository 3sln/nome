package com._3sln.nome;

/** A device-pixel rectangle: {@code x0} and {@code y0} inside, {@code x1} and {@code y1} past. */
public final class RasterRect {
    public final int x0, y0, x1, y1;

    public RasterRect(int x0, int y0, int x1, int y1) {
        this.x0 = x0; this.y0 = y0; this.x1 = x1; this.y1 = y1;
    }
}
