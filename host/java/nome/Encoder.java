package com._3sln.nome;

import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.List;

/**
 * VT5: THE ENCODER PORT (SPEC-VT 5, design section 7.2). A scene's frame
 * sequence goes to an encoder, which writes a file to the caller's stream: a
 * name, capabilities, and {@link #open}, which starts a session taking the
 * pictures in order. nome ships three in kin -- {@code gif}, {@code apng} and
 * {@code png} ({@link #builtin}) -- byte-identical on every host; anything
 * else is the embedder's. An exception from any call fails the encode with
 * {@code encoder-failed}; nome never retries.
 */
public interface Encoder {
    String name();
    Capabilities capabilities();
    Session open(StreamInfo info, OutputStream out) throws Exception;

    /** One stream: {@code frame} once a picture, in order, then {@code finish} once (the bytes written). */
    interface Session {
        void frame(Picture p) throws Exception;
        long finish() throws Exception;
        /** One sentence about the stream. Ignored by default. */
        default void notice(String sentence) {}
    }

    /** The frame format names an encoder takes, best first, and whether it keeps alpha. */
    final class Capabilities {
        public final List<String> formats;
        public final boolean alpha;
        public Capabilities(List<String> formats, boolean alpha) { this.formats = List.copyOf(formats); this.alpha = alpha; }
    }

    /** A frame format record (VT-55): {@code rgba8} (premultiplied) or {@code rgba8-straight}. */
    final class FrameFormat {
        public final String name, layout, sample, alpha, primaries, transfer;
        public final int depth, referenceWhite, peak;
        FrameFormat(String name, String[] w) {
            this.name = name; layout = w[0]; sample = w[1]; depth = Integer.parseInt(w[2]); alpha = w[3];
            primaries = w[4]; transfer = w[5]; referenceWhite = Integer.parseInt(w[6]); peak = Integer.parseInt(w[7]);
        }
        static FrameFormat of(String name) {
            Port.Bytes out = Port.newBytes();
            if (Vtenc.veFormat(name.getBytes(StandardCharsets.UTF_8), out) != 1) return null;
            return new FrameFormat(name, new String(Port.bytesBlob(out), StandardCharsets.UTF_8).split(" "));
        }
    }

    /** What an encoder is opened with (audio: VT7; always empty in VT5). */
    final class StreamInfo {
        public final int width, height, frames, pictures, dpi;
        public final String fps;
        public final Time start, duration;
        public final FrameFormat format;
        public final List<Object> audio = List.of();
        StreamInfo(int width, int height, String fps, Time start, Time duration, int frames, int pictures, int dpi, FrameFormat format) {
            this.width = width; this.height = height; this.fps = fps; this.start = start; this.duration = duration;
            this.frames = frames; this.pictures = pictures; this.dpi = dpi; this.format = format;
        }
    }

    /**
     * One picture: sequence frames {@code index} to {@code index + span - 1}, the
     * first at {@code time}; {@code damage}, when not null, the regions outside
     * which the pixels are the previous picture's (a hint, VT-105).
     */
    final class Picture {
        public final int index, span, width, height;
        public final Time time;
        public final byte[] pixels;
        public final RasterRect[] damage;
        Picture(int index, int span, Time time, int width, int height, byte[] pixels, RasterRect[] damage) {
            this.index = index; this.span = span; this.time = time; this.width = width; this.height = height;
            this.pixels = pixels; this.damage = damage;
        }
    }

    /** One of nome's kin encoders: {@code gif}, {@code apng} or {@code png} (a PNG datastream a sequence frame). */
    static Encoder builtin(String name) {
        int kind = Vtenc.veKind(name.getBytes(StandardCharsets.UTF_8));
        if (kind < 0) throw NomeException.of(new IllegalArgumentException("`" + name + "` is not a built-in encoder nome knows. Say one of: gif, apng, png."));
        return new Encoder() {
            public String name() { return name; }
            public Capabilities capabilities() { return new Capabilities(List.of("rgba8"), kind != Vtenc.veGif()); }
            public Session open(StreamInfo info, OutputStream os) throws Exception {
                Port.Cells st = Port.newCells(), out = Port.newCells();
                String[] r = info.fps.split("/");
                Port.Bytes ref = Port.newBytes();
                if (Vtenc.veOpen(kind, st, info.width, info.height, Integer.parseInt(r[0]), Integer.parseInt(r[1]),
                        info.pictures, info.dpi, out, ref) != 0)
                    throw new IllegalStateException(new String(Port.bytesBlob(ref), StandardCharsets.UTF_8));
                long[] written = {0};
                Runnable flush = () -> {
                    int n = Port.cellsLen(out);
                    byte[] b = new byte[n];
                    for (int i = 0; i < n; i++) b[i] = (byte) Port.cellsAt(out, i);
                    try { os.write(b); } catch (IOException x) { throw new java.io.UncheckedIOException(x); }
                    written[0] += n;
                };
                flush.run();
                return new Session() {
                    public void frame(Picture p) {
                        Port.Cells d = Port.newCells();
                        if (p.damage == null) Port.cellsPush(d, -1);
                        else {
                            Port.cellsPush(d, p.damage.length);
                            for (RasterRect q : p.damage) { Port.cellsPush(d, q.x0); Port.cellsPush(d, q.y0); Port.cellsPush(d, q.x1); Port.cellsPush(d, q.y1); }
                        }
                        Port.Bytes ref = Port.newBytes();
                        if (Vtenc.veFrame(kind, st, p.index, p.span, p.pixels, d, out, ref) != 0)
                            throw new IllegalStateException(new String(Port.bytesBlob(ref), StandardCharsets.UTF_8));
                        flush.run();
                    }
                    public long finish() {
                        Port.Bytes ref = Port.newBytes();
                        if (Vtenc.veFinish(kind, st, out, ref) != 0)
                            throw new IllegalStateException(new String(Port.bytesBlob(ref), StandardCharsets.UTF_8));
                        flush.run();
                        return written[0];
                    }
                };
            }
        };
    }
}
