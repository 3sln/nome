package com._3sln.nome;

/**
 * An exact time (VT-4): a rational number of seconds, held as its canonical
 * text ({@code 2.5s}, {@code 1001/24000s}), so an editor never round-trips
 * through floats.
 */
public final class Time {
    final String text;

    Time(String text) { this.text = text; }

    private static final java.nio.charset.Charset U = java.nio.charset.StandardCharsets.UTF_8;

    /** Reads a plain time: {@code 2.5s}, {@code 250ms}, or the exact {@code N/Ds}. */
    public static Time parse(String s) {
        return NomeException.guard(() -> {
            Port.Bytes out = Port.newBytes();
            if (Morph.vtTimeText(s.getBytes(U), out) != 1)
                throw new IllegalArgumentException(new String(Port.bytesBlob(out), U));
            return new Time(new String(Port.bytesBlob(out), U));
        });
    }

    /** Frame {@code index}'s start time at rate {@code fps} ({@code 24}, {@code 24000/1001}, {@code 29.97}), exactly: index * D / N seconds. */
    public static Time frames(int index, String fps) {
        return NomeException.guard(() -> {
            Port.Bytes out = Port.newBytes();
            if (Morph.vtFrameText(index, fps.getBytes(U), out) != 1)
                throw new IllegalArgumentException("vt-fps: frame " + index + " at `" + fps + "` is not a time nome can say");
            return new Time(new String(Port.bytesBlob(out), U));
        });
    }

    /** The canonical text, which {@link #parse} reads back to the same Time. */
    @Override public String toString() { return text; }

    @Override public boolean equals(Object o) { return o instanceof Time t && t.text.equals(text); }

    @Override public int hashCode() { return text.hashCode(); }
}
