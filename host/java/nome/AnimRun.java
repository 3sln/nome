package com._3sln.nome;

/**
 * A document's CSS animations at one render time (VT3, VT-127): the time as
 * an exact rational, the timeline tree's node count (the keys), the previous
 * event group's ledger (null: the empty one) and this group's start time.
 * The cascade answers in it: the ledger it folded, or {@code missing} when
 * {@code prev} was wanted and absent. A {@code facts} run folds and animates
 * nothing. The Go half's {@code animate.go} has the long comments.
 */
final class AnimRun {
    /** A ledger and its names ({@code am-fold}). */
    static final class Ledger {
        final Port.Cells cells = Port.newCells();
        final Port.Bytes b = Port.newBytes();
    }

    long tn, td, gn, gd = 1;
    int fixed;
    Ledger prev, folded;
    boolean want, facts, missing;

    /** A plain time (a Time's text) as an exact rational. */
    static long[] rational(String text) {
        byte[] b = text.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        Port.Cells c = Port.newCells();
        if (Vtime.vtParse(b, 0, b.length, 0, 1, c, 0) != Vtime.vrOk())
            throw new IllegalArgumentException("vt-time: `" + text + "` is not a time");
        return new long[] {Vtime.vtNum(c, 0), Vtime.vtDen(c, 0)};
    }

    /** The run of a document with no timeline at {@code at}: every animation started at 0 (SPEC-VT 3.5). */
    static AnimRun base(String at) {
        AnimRun r = new AnimRun();
        long[] t = rational(at);
        r.tn = t[0];
        r.td = t[1];
        return r;
    }

    /** Does the text say {@code keyframes} in any case? */
    static boolean mentionsKeyframes(byte[] b) {
        if (b == null) return false;
        return new String(b, java.nio.charset.StandardCharsets.ISO_8859_1)
            .toLowerCase(java.util.Locale.ROOT).contains("keyframes");
    }

    /** The fingerprint of a ledger's animations at {@code at} ({@code am-print}). */
    static Port.Cells print(Ledger l, Time at) {
        long[] t = rational(at.text);
        Port.Cells out = Port.newCells();
        Animate.amPrint(l.cells, t[0], t[1], out);
        return out;
    }
}
