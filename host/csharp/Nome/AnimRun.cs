namespace Nome;

// A document's CSS animations and transitions at one render time (VT3,
// VT-127; VT4, VT-133): the time as an exact rational, the timeline tree's
// node count (the keys), what the facts fold with -- the previous event
// group's ledger (null: the empty one) and the previous state's document at
// this group's time (`snap`) -- and this group's start time. The cascade
// answers in it: the ledger it folded, or `missing` when `prev` (`want`) or
// the snapshot (`needSnap`) was wanted and absent. A `facts` run folds and
// animates nothing; a run with `use` folds nothing and animates that ledger.
// The Go half's `animate.go` has the long comments.
sealed class AnimRun {
    // A ledger and its names (`am-fold`), and the running transitions and
    // their texts (`tr-fold`).
    internal sealed class Ledger {
        internal readonly Nome.Port.Cells cells = Nome.Port.NewCells();
        internal readonly Nome.Port.Bytes b = Nome.Port.NewBytes();
        internal readonly Nome.Port.Cells tx = Nome.Port.NewCells();
        internal readonly Nome.Port.Bytes txb = Nome.Port.NewBytes();
    }

    internal long tn, td, gn, gd = 1;
    internal int fixedNodes;
    internal Ledger prev, folded, use;
    internal Nome.Document snap;
    internal bool want, facts, missing, needSnap;
    // How many of the previous state's animations and transitions were
    // running on an element this state no longer has (`tr-cuts`).
    internal int cuts;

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

    // The fingerprint of a ledger's animations and transitions at `at`
    // (`tr-print`).
    internal static Nome.Port.Cells Print(Ledger l, Time at) {
        var (n, d) = Rational(at.text);
        var o = Nome.Port.NewCells();
        Nome.Transit.TrPrint(l.cells, l.tx, n, d, o);
        return o;
    }
}
