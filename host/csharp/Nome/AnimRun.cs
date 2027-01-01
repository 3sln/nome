namespace Nome;

// A document's CSS animations at one render time (VT3, VT-127): the time as an
// exact rational, the timeline tree's node count (the keys), the previous
// event group's ledger (null: the empty one) and this group's start time. The
// cascade answers in it: the ledger it folded, or `missing` when `prev` was
// wanted and absent. A `facts` run folds and animates nothing. The Go half's
// `animate.go` has the long comments.
sealed class AnimRun {
    // A ledger and its names (`am-fold`).
    internal sealed class Ledger {
        internal readonly Nome.Port.Cells cells = Nome.Port.NewCells();
        internal readonly Nome.Port.Bytes b = Nome.Port.NewBytes();
    }

    internal long tn, td, gn, gd = 1;
    internal int fixedNodes;
    internal Ledger prev, folded;
    internal bool want, facts, missing;

    // A plain time (a Time's text) as an exact rational.
    internal static (long, long) Rational(string text) {
        var b = System.Text.Encoding.UTF8.GetBytes(text);
        var c = Nome.Port.NewCells();
        if (Nome.Vtime.VtParse(b, 0, b.Length, 0, 1, c, 0) != Nome.Vtime.VrOk())
            throw Nome.Scene.Refuse("vt-time: `" + text + "` is not a time");
        return (Nome.Vtime.VtNum(c, 0), Nome.Vtime.VtDen(c, 0));
    }

    // The run of a document with no timeline at `at`: every animation started
    // at 0 (SPEC-VT 3.5).
    internal static AnimRun Base(string at) {
        var (n, d) = Rational(at);
        return new AnimRun { tn = n, td = d };
    }

    // Does the text say `keyframes` in any case?
    internal static bool MentionsKeyframes(byte[] b) =>
        b != null && System.Text.Encoding.Latin1.GetString(b).Contains("keyframes", System.StringComparison.OrdinalIgnoreCase);

    // The fingerprint of a ledger's animations at `at` (`am-print`).
    internal static Nome.Port.Cells Print(Ledger l, Time at) {
        var (n, d) = Rational(at.text);
        var o = Nome.Port.NewCells();
        Nome.Animate.AmPrint(l.cells, n, d, o);
        return o;
    }
}
