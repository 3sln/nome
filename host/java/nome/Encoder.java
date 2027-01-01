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

    /**
     * The frame format names an encoder takes, best first, whether it keeps alpha
     * (false: a frame with transparency adds {@code vt-alpha-dropped}, once) and
     * whether it takes audio (false: a scene with sound adds
     * {@code vt-audio-dropped}, once, and the plan's sources carry no bytes).
     */
    final class Capabilities {
        public final List<String> formats;
        public final boolean alpha, audio;
        public Capabilities(List<String> formats, boolean alpha, boolean audio) { this.formats = List.copyOf(formats); this.alpha = alpha; this.audio = audio; }
    }

    /**
     * A sequence's sound (SPEC-VT 4, design 4.5, VT-200..): nome mixes nothing, so
     * this is what the encoder mixes. Segments are maximal stretches of one media
     * element playing one source at one rate, volume and muted state, clipped to
     * the sequence. Times are exact; {@code at}, {@code length}, {@code from} and
     * {@code to} are sample indices at {@code rate} by one absolute mapping,
     * s(t) = floor(t*rate + 1/2), so segments tile exactly. {@code samples} is the
     * output's length. {@code json} is the plan as {@code nome.vtaudio} writes it,
     * the same bytes on every host.
     */
    final class AudioPlan {
        public final int rate, channels;
        public final String layout;
        public final Time start, duration;
        public final long samples;
        public final List<AudioSource> sources;
        public final List<AudioSegment> segments;
        public final String json;
        AudioPlan(int rate, int channels, String layout, Time start, Time duration, long samples,
                  List<AudioSource> sources, List<AudioSegment> segments, String json) {
            this.rate = rate; this.channels = channels; this.layout = layout; this.start = start; this.duration = duration;
            this.samples = samples; this.sources = List.copyOf(sources); this.segments = List.copyOf(segments); this.json = json;
        }
    }

    /** One source the segments play: its URL (no fragment), the file name the plan gives it ({@code source-0.wav}), and its bytes as the Resource port loaded them (null unless the encoder takes audio). */
    final class AudioSource {
        public final String url, file;
        public final byte[] blob;
        AudioSource(String url, String file, byte[] blob) { this.url = url; this.file = file; this.blob = blob; }
    }

    /**
     * One stretch of sound: media element {@code element} (the scene's media
     * elements numbered first seen first; {@code tag} {@code video} or
     * {@code audio}, {@code id} its id attribute) plays {@code sources[source]}
     * from media time {@code in} to {@code out} while the timeline runs from
     * {@code start} to {@code end}, at {@code rate} (exact decimal) and
     * {@code gain} (the volume, 0 to 1). A {@code muted} segment is silent: it is
     * in the plan for editors, and a mixer plays none of it. {@code at} and
     * {@code length} place it in the output, {@code from} and {@code to} its
     * media, in samples at the plan's rate.
     */
    final class AudioSegment {
        public final int element, source;
        public final String tag, id, rate, gain;
        public final boolean muted;
        public final Time start, end, in, out;
        public final long at, length, from, to;
        AudioSegment(int element, String tag, String id, int source, boolean muted, Time start, Time end, Time in, Time out,
                     String rate, String gain, long at, long length, long from, long to) {
            this.element = element; this.tag = tag; this.id = id; this.source = source; this.muted = muted;
            this.start = start; this.end = end; this.in = in; this.out = out; this.rate = rate; this.gain = gain;
            this.at = at; this.length = length; this.from = from; this.to = to;
        }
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

    /** What an encoder is opened with. */
    final class StreamInfo {
        public final int width, height, frames, pictures, dpi;
        public final String fps;
        public final Time start, duration;
        public final FrameFormat format;
        public final AudioPlan audio;
        StreamInfo(int width, int height, String fps, Time start, Time duration, int frames, int pictures, int dpi, FrameFormat format, AudioPlan audio) {
            this.width = width; this.height = height; this.fps = fps; this.start = start; this.duration = duration;
            this.frames = frames; this.pictures = pictures; this.dpi = dpi; this.format = format; this.audio = audio;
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
            public Capabilities capabilities() { return new Capabilities(List.of("rgba8"), kind != Vtenc.veGif(), false); }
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
