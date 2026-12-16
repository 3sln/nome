package com._3sln.nome;

/**
 * A raster backend (B27 RQ8, D1728; docs/raster-backend.md): draws raster
 * units -- PNG pages, and the raster islands of PDF and SVG pages -- from
 * their raster tape streams. nome hands a unit to the backend when the backend
 * declares every capability the unit uses, and draws it with the built-in
 * rasteriser otherwise; {@link #notice} hears which, a sentence a unit.
 *
 * <p>{@link #render} answers {@code width * height * 4} bytes of
 * premultiplied RGBA8 in the requested colour space, rows top to bottom. It may be called from
 * several threads at once (PNG pages are executor units). Anything it throws,
 * or a wrong number of bytes, fails the render with a {@link NomeException}
 * named {@code raster-backend-failed}; there is no retry on the built-in.
 * Output identity is per backend: the built-in's bytes are the reference.
 */
public interface RasterBackend {
    /** The backend's own name, for diagnostics. */
    String name();

    /** Tape v1's capability words the backend draws; a word nome does not know is ignored. */
    java.util.List<String> capabilities();

    /** Draws one unit; {@code colorSpace} is {@code "srgb"}. */
    byte[] render(byte[] stream, int width, int height, int dpi, String colorSpace) throws Exception;

    /** One sentence a unit: whether this backend drew it or why the built-in did. */
    default void notice(String note) {}

    /** Every capability word raster tape defines. */
    static java.util.List<String> allCapabilities() {
        java.util.List<String> out = new java.util.ArrayList<>();
        for (int k = 0; k < Rastertape.rtCaps(); k++) {
            if (k == 18) continue;
            Port.Bytes b = Port.newBytes();
            Rastertape.rtCapName(k, b);
            out.add(new String(Port.bytesBlob(b), java.nio.charset.StandardCharsets.US_ASCII));
        }
        return out;
    }

    /**
     * {@code builtin-tape}: the built-in rasteriser behind the port, drawing
     * the stream it is handed. Every capability; the built-in's bytes. The
     * reference backend a conformance kit compares against.
     */
    static RasterBackend builtinTape() {
        return new RasterBackend() {
            public String name() { return "builtin-tape"; }
            public java.util.List<String> capabilities() { return allCapabilities(); }
            public byte[] render(byte[] stream, int width, int height, int dpi, String colorSpace) {
                Port.Cells s = new Port.Cells();
                for (int i = 0; i + 3 < stream.length; i += 4)
                    Port.cellsPush(s, (stream[i] & 255) | (stream[i + 1] & 255) << 8 | (stream[i + 2] & 255) << 16 | (stream[i + 3] & 255) << 24);
                if (stream.length % 4 != 0 || Rastertape.rtValid(s) == 0 ||
                    width != Rastertape.rtField(s, 3) || height != Rastertape.rtField(s, 4))
                    throw new IllegalArgumentException("invalid raster tape or mismatched surface dimensions");
                int n = Rastertape.rtFontCount(s);
                byte[][] faces = new byte[n][];
                for (int f = 0; f < n; f++) {
                    int len = Rastertape.rtFontAt(s, f, 0), at = Rastertape.rtFontAt(s, f, 1);
                    faces[f] = len > 0 ? java.util.Arrays.copyOfRange(stream, at, at + len) : new byte[0];
                }
                Port.Cells pixels = new Port.Cells();
                int status = Rastertape.rtFilterUnit(s) != 0
                    ? Filtergraph.fqTapeRender(s, pixels, new Port.Cells())
                    : Rastertape.rtRender(s, faces, pixels, new Port.Cells());
                if (status < 0)
                    throw new IllegalStateException("the built-in did not draw the unit");
                byte[] out = new byte[width * height * 4];
                for (int i = 0; i < out.length; i++) out[i] = (byte) Port.cellsAt(pixels, i + 2);
                return out;
            }
        };
    }
}
