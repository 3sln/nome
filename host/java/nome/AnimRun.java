package com._3sln.nome;

/**
 * A document's CSS animations and transitions at one render time (VT3,
 * VT-127; VT4, VT-133): the time as an exact rational, the timeline tree's
 * node count (the keys), what the facts fold with -- the previous event
 * group's ledger (null: the empty one) and the previous state's document at
 * this group's time ({@code snap}) -- and this group's start time. The
 * cascade answers in it: the ledger it folded, or {@code missing} when
 * {@code prev} ({@code want}) or the snapshot ({@code needSnap}) was wanted
 * and absent. A {@code facts} run folds and animates nothing; a run with
 * {@code use} folds nothing and animates that ledger. The Go half's
 * {@code animate.go} has the long comments.
 */
final class AnimRun {
    /** A ledger and its names ({@code am-fold}), and the running transitions and their texts ({@code tr-fold}). */
    static final class Ledger {
        final Port.Cells cells = Port.newCells();
        final Port.Bytes b = Port.newBytes();
        final Port.Cells tx = Port.newCells();
        final Port.Bytes txb = Port.newBytes();
    }

    long tn, td, gn, gd = 1;
    int fixed;
    Ledger prev, folded, use;
    Document snap;
    boolean want, facts, missing, needSnap;
    /** How many of the previous state's animations and transitions were running on an element this state no longer has ({@code tr-cuts}). */
    int cuts;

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

    /** The fingerprint of a ledger's animations and transitions at {@code at} ({@code tr-print}). */
    static Port.Cells print(Ledger l, Time at) {
        long[] t = rational(at.text);
        Port.Cells out = Port.newCells();
        Transit.trPrint(l.cells, l.tx, t[0], t[1], out);
        return out;
    }
}
