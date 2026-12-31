package com._3sln.nome;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/**
 * A raster backend (B27 RQ8, seam v3; docs/raster-backend.md): makes the
 * {@link RasterSession}s that draw raster units -- PNG pages, and the raster
 * islands of PDF and SVG pages -- from their raster tape v3 streams. nome
 * hands a unit to the backend when the {@code quality} setting is a fast
 * preset and the backend declares every capability the unit uses and every
 * word of its frame format; it draws the unit with the built-in rasteriser
 * otherwise, and always at {@code review} and {@code master}.
 *
 * <p>A failure (an exception, or a session that cannot open) fails the render
 * with a {@link NomeException} named {@code raster-backend-failed}; there is
 * no retry on the built-in. Output identity is per backend: the built-in's
 * bytes are the reference.
 */
public interface RasterBackend {
    /** Whether a session's calls may overlap. */
    enum Concurrency {
        /** {@code render} and {@code notice} may run on several threads at once; {@code open}, {@code define} and {@code close} never overlap. */
        CONCURRENT,
        /** One session call at a time, in the order made. */
        SERIAL
    }

    /** The backend's own name, for diagnostics. */
    String name();

    /** The raster tape words (drawing and frame format) it supports; a word nome does not know is ignored. */
    List<String> capabilities();

    /** {@link Concurrency#CONCURRENT}, the default, or {@link Concurrency#SERIAL}. */
    default Concurrency concurrency() { return Concurrency.CONCURRENT; }

    /** Starts a session: one top-level render, or one scene. */
    RasterSession open() throws Exception;

    /** Every capability word raster tape defines, in bit order. */
    static List<String> allCapabilities() {
        List<String> out = new ArrayList<>();
        for (int k = 0; k < Rastertape.rtCaps(); k++) {
            if (k == 18) continue;
            out.add(capName(k));
        }
        return out;
    }

    private static String capName(int k) {
        Port.Bytes b = Port.newBytes();
        Rastertape.rtCapName(k, b);
        return new String(Port.bytesBlob(b), StandardCharsets.US_ASCII);
    }

    /**
     * {@code builtin-tape}: the built-in rasteriser behind the port, drawing
     * the units it is handed from the resources its session was given. It
     * gives the built-in's bytes and honours a changed-region hint. The
     * reference backend a conformance kit compares against.
     */
    static RasterBackend builtinTape() { return new TapeBackend(); }

    /** The {@code builtin-tape} backend. */
    final class TapeBackend implements RasterBackend {
        private TapeBackend() {}
        public String name() { return "builtin-tape"; }
        public List<String> capabilities() {
            List<String> out = new ArrayList<>();
            for (int k = 0; k < Rastertape.rtCaps(); k++)
                if (k != 18 && (k < 37 || k == 45)) out.add(capName(k));
            return out;
        }
        public RasterSession open() { return new TapeSession(); }
    }

    /** {@code builtin-tape}'s session: the store, the faces, and a read/write lock over them. */
    final class TapeSession implements RasterSession {
        private final java.util.concurrent.locks.ReentrantReadWriteLock lock = new java.util.concurrent.locks.ReentrantReadWriteLock();
        private final Port.Cells store = new Port.Cells();
        private final List<byte[]> faces = new ArrayList<>();
        private byte[][] faceArray = new byte[0][];

        private static Port.Cells wordsOf(byte[] b) {
            Port.Cells c = new Port.Cells();
            for (int i = 0; i + 3 < b.length; i += 4)
                Port.cellsPush(c, (b[i] & 255) | (b[i + 1] & 255) << 8 | (b[i + 2] & 255) << 16 | (b[i + 3] & 255) << 24);
            return c;
        }

        public void define(RasterResource r) {
            int kind = switch (r.kind) {
                case "empty" -> 0; case "font" -> 1; case "image" -> 2; case "picture" -> 3; case "gradient" -> 4;
                default -> -1;
            };
            if (kind < 0 || (r.data.length % 4 != 0 && !r.kind.equals("font")))
                throw new IllegalArgumentException("not a raster resource");
            int hi = (int) (r.id >>> 32), lo = (int) r.id;
            lock.writeLock().lock();
            try {
                if (r.kind.equals("font")) {
                    faces.add(r.data);
                    faceArray = faces.toArray(new byte[0][]);
                    Rastertape.rtStorePut(store, kind, hi, lo, faces.size() - 1, 0, 0, new Port.Cells());
                } else {
                    Rastertape.rtStorePut(store, kind, hi, lo, r.width, r.height, r.flags, wordsOf(r.data));
                }
            } finally { lock.writeLock().unlock(); }
        }

        public void render(RasterUnit u, byte[] dst) {
            Port.Cells t = wordsOf(u.tape);
            if (u.tape.length % 4 != 0 || Rastertape.rtValid(t) == 0 || u.width != t.v[3] || u.height != t.v[4]
                || dst.length != u.width * u.height * 4)
                throw new IllegalArgumentException("not a raster tape stream in a format builtin-tape answers");
            lock.readLock().lock();
            try {
                Port.Cells pixels = new Port.Cells();
                int status;
                if (Rastertape.rtFilterUnit(t) != 0) {
                    status = Filtergraph.fqTapeRender(t, pixels, new Port.Cells());
                } else if (u.damage != null) {
                    Port.cellsPush(pixels, u.width);
                    Port.cellsPush(pixels, u.height);
                    for (byte b : dst) Port.cellsPush(pixels, b & 255);
                    Port.Cells regions = new Port.Cells();
                    for (RasterRect r : u.damage.regions) {
                        Port.cellsPush(regions, r.x0); Port.cellsPush(regions, r.y0);
                        Port.cellsPush(regions, r.x1); Port.cellsPush(regions, r.y1);
                    }
                    status = Rastertape.rtRenderRegions(t, store, faceArray, regions, pixels, new Port.Cells());
                } else {
                    status = Rastertape.rtRender(t, store, faceArray, pixels, new Port.Cells());
                }
                if (status < 0 || Port.cellsLen(pixels) != dst.length + 2)
                    throw new IllegalStateException("the built-in did not draw the unit");
                for (int i = 0; i < dst.length; i++) dst[i] = (byte) Port.cellsAt(pixels, i + 2);
            } finally { lock.readLock().unlock(); }
        }
    }
}
