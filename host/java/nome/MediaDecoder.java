package com._3sln.nome;

import java.util.List;

/**
 * VT6: THE MEDIADECODER PORT (SPEC-VT 4, design 4.4). nome decodes no media:
 * a {@code <video>}'s picture at media time m is the decoder's. The port has
 * the raster and encoder ports' shape -- a name, capabilities, and
 * {@link #open}, which starts a {@link Session}, one a source -- and it is
 * given the bytes the Resource port loaded for the element's {@code src},
 * never a URL to fetch. An exception from any call fails the render that
 * needed it with {@code media-decoder-failed} (thrown as a NomeException, kind
 * refused); the scene stays usable and asks again next time.
 */
public interface MediaDecoder {
    String name();
    /** Words ({@code video}, {@code audio-probe}); unknown ones are ignored. */
    List<String> capabilities();
    Session open(byte[] blob, String url) throws Exception;

    /** One open source. {@code frame} is called one at a time (nome serialises a session's calls). */
    interface Session {
        Info info();
        Frame frame(Request req) throws Exception;
        void close() throws Exception;
        /** One sentence about the source. Ignored by default. */
        default void notice(String sentence) {}
    }

    /**
     * What a decoder knows of a source once it is open. {@code duration} is
     * exact (null when unknown: the medium never ends or wraps); width and
     * height its natural picture size (0 when it has no video); {@code fps} its
     * rate as {@code N/D}, "" when unknown; the colour tags "" for sRGB, the
     * only ones nome reads.
     */
    final class Info {
        public final Time duration;
        public final int width, height;
        public final String fps, primaries, transfer;
        public final boolean hasAudio;
        public Info(Time duration, int width, int height, String fps, boolean hasAudio, String primaries, String transfer) {
            this.duration = duration; this.width = width; this.height = height; this.fps = fps == null ? "" : fps;
            this.hasAudio = hasAudio; this.primaries = primaries == null ? "" : primaries; this.transfer = transfer == null ? "" : transfer;
        }
        public Info(Time duration, int width, int height, String fps, boolean hasAudio) {
            this(duration, width, height, fps, hasAudio, "", "");
        }
    }

    /**
     * The picture at media time {@code time}: the decoder's frame with the
     * greatest presentation time at or before it. Width and height are the
     * size nome would draw it at, and format the pixel record it would like;
     * both are hints -- nome scales and converts whatever arrives.
     */
    final class Request {
        public final Time time;
        public final int width, height;
        public final Encoder.FrameFormat format;
        Request(Time time, int width, int height, Encoder.FrameFormat format) {
            this.time = time; this.width = width; this.height = height; this.format = format;
        }
    }

    /**
     * A decoder's answer: width x height pixels in {@code format} ({@code rgba8},
     * premultiplied, or {@code rgba8-straight}), rows top to bottom, and the
     * frame's presentation time. A frame with null pixels is absent: the
     * element shows its poster, or nothing.
     */
    final class Frame {
        public final Time time;
        public final int width, height;
        public final String format;
        public final byte[] pixels;
        public Frame(Time time, int width, int height, String format, byte[] pixels) {
            this.time = time; this.width = width; this.height = height; this.format = format; this.pixels = pixels;
        }
    }
}
