namespace Nome;

// VT1: A SCENE IS A DOCUMENT AND A TIMELINE (SPEC-VT; docs/research/
// vt-design-2026-12.md §6). The state at time t is the base document with
// every cue at or before t applied (`nome.morph`); a frame is page 1 of that
// state on the frame medium. Everything the timeline means is kin's: this
// file keeps arenas, copies them and hands them to the ordinary pipeline.

/// <summary>An exact time (VT-4): a rational number of seconds, held as its
/// canonical text (<c>2.5s</c>, <c>1001/24000s</c>), so an editor never
/// round-trips through floats.</summary>
public readonly struct Time {
    internal readonly string text;
    private Time(string text) { this.text = text; }

    /// <summary>Reads a plain time: <c>2.5s</c>, <c>250ms</c>, or the exact <c>N/Ds</c>.</summary>
    public static Time Parse(string s) => NomeException.Guard(() => {
        var o = Nome.Port.NewBytes();
        if (Nome.Morph.VtTimeText(System.Text.Encoding.UTF8.GetBytes(s), o) != 1)
            throw Scene.Refuse(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o)));
        return new Time(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o)));
    });

    /// <summary>Frame <paramref name="index"/>'s start time at rate <paramref name="fps"/>
    /// (<c>24</c>, <c>24000/1001</c>, <c>29.97</c>), exactly: index * D / N seconds.</summary>
    public static Time Frames(int index, string fps) => NomeException.Guard(() => {
        var o = Nome.Port.NewBytes();
        if (Nome.Morph.VtFrameText(index, System.Text.Encoding.UTF8.GetBytes(fps), o) != 1)
            throw Scene.Refuse("vt-fps: frame " + index + " at `" + fps + "` is not a time nome can say");
        return new Time(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o)));
    });

    /// <summary>The canonical text, which <see cref="Parse"/> reads back to the same Time.</summary>
    public override string ToString() => text ?? "";
}

/// <summary>One timeline diagnostic (SPEC-VT 7): its name (<c>vt-...</c>),
/// severity (<c>error</c>, <c>warning</c>, <c>info</c>), message, the cue's id,
/// an RFC 6901 pointer into the timeline, and a 1-based line and column (code
/// points; 0 when it has no place).</summary>
public sealed class Diagnostic {
    public string Name { get; internal set; } = "";
    public string Severity { get; internal set; } = "";
    public string Message { get; internal set; } = "";
    public string Cue { get; internal set; } = "";
    public string Pointer { get; internal set; } = "";
    public int Line { get; internal set; }
    public int Col { get; internal set; }
}

/// <summary>A document and its timeline, read once. It is safe for concurrent
/// use; batches run one at a time.</summary>
public sealed class Scene {
    // How many event groups apart a scene keeps checkpoints (design §6.1).
    const int Every = 16;

    internal static System.Exception Refuse(string message) => new System.ArgumentException(message);

    static byte[] U(string s) => System.Text.Encoding.UTF8.GetBytes(s);
    static string S(Nome.Port.Bytes b) => System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b));

    sealed class State {
        internal int count;
        internal Nome.Port.Cells nodes, attrs, text, org;

        internal State Clone() {
            var c = new State { count = count, nodes = Nome.Port.NewCells(), attrs = Nome.Port.NewCells(),
                text = Nome.Port.NewCells(), org = Nome.Port.NewCells() };
            Nome.Morph.VtCopy(nodes, c.nodes);
            Nome.Morph.VtCopy(attrs, c.attrs);
            Nome.Morph.VtCopy(text, c.text);
            Nome.Morph.VtCopy(org, c.org);
            return c;
        }
    }

    sealed class FrameEngine {
        internal Engine e;
        internal Nome.Medium m;
    }

    readonly Engine e;
    readonly int doc;
    readonly bool quirks, prepended;
    readonly int strict;
    bool has;
    int width, height;
    readonly Nome.Port.Bytes body = Nome.Port.NewBytes();
    readonly Nome.Port.Cells t = Nome.Port.NewCells(), hd = Nome.Port.NewCells(), cue = Nome.Port.NewCells();
    readonly Nome.Port.Cells order = Nome.Port.NewCells(), marks = Nome.Port.NewCells();
    System.Collections.Generic.List<Diagnostic> diags = new();
    string refusal = "";
    readonly object mu = new();
    // Checkpoints, by event count, the first the base (count 0); work is the
    // walk's live state, kept across batches (VT-27).
    readonly System.Collections.Generic.List<State> checkpoints = new();
    State work;
    readonly System.Collections.Generic.Dictionary<string, FrameEngine> engines = new();

    internal Scene(Engine e, string source, string timeline) {
        this.e = e;
        string rc = e.RegistryComment();
        var tb = TreeBuilder.CompileHtml(U(rc + source));
        doc = tb.doc;
        quirks = tb.quirks;
        prepended = rc != "";
        var cfg = e.Cfg;
        if (cfg.VtStrict) strict = 1;
        byte[] explicitTl = System.Array.Empty<byte>();
        int hasExplicit = 0;
        if (timeline != null) { explicitTl = U(timeline); hasExplicit = 1; }
        else if (cfg.VtTimeline != null) { explicitTl = U(cfg.VtTimeline); hasExplicit = 1; }
        var diag = Nome.Port.NewBytes();
        var refuse = Nome.Port.NewBytes();
        var facts = Nome.Port.NewCells();
        int r = Nome.Morph.VtPrepare(tb.nodes, tb.attrs, tb.text, tb.doc, U(source), explicitTl, hasExplicit,
            diag, refuse, facts, body, t, hd, marks, cue, order);
        var bs = new State { nodes = tb.nodes, attrs = tb.attrs, text = tb.text, org = Nome.Port.NewCells() };
        checkpoints.Add(bs);
        if (r == 0) {
            has = true;
            width = Nome.Port.CellsAt(facts, Nome.Morph.MfWidth());
            height = Nome.Port.CellsAt(facts, Nome.Morph.MfHeight());
            // THE SCENE'S WARNINGS ARE EVERY EVENT'S (VT-29), so the creation walk
            // applies them all, and keeps a checkpoint every Every groups.
            var w = bs.Clone();
            var groups = Nome.Port.NewCells();
            Nome.Morph.VtGroupEnds(cue, order, groups);
            for (int g = 0; g < Nome.Port.CellsLen(groups); g++) {
                int to = Nome.Port.CellsAt(groups, g);
                if (Nome.Morph.VtApply(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
                        w.count, to, w.org, diag, strict, refuse) < 0) {
                    r = -1;
                    break;
                }
                w.count = to;
                if ((g + 1) % Every == 0) checkpoints.Add(w.Clone());
            }
        }
        if (r < 0) refusal = S(refuse);
        diags = ParseDiagnostics(S(diag));
        if (width <= 0 || height <= 0) { width = cfg.VtWidth; height = cfg.VtHeight; }
        if (width <= 0 || height <= 0) { width = 1920; height = 1080; }
    }

    static System.Collections.Generic.List<Diagnostic> ParseDiagnostics(string b) {
        var o = new System.Collections.Generic.List<Diagnostic>();
        foreach (var line in b.Split('\n')) {
            var f = line.Split('\t', 7);
            if (f.Length < 7) continue;
            int.TryParse(f[4], System.Globalization.NumberStyles.AllowLeadingSign, System.Globalization.CultureInfo.InvariantCulture, out int l);
            int.TryParse(f[5], System.Globalization.NumberStyles.AllowLeadingSign, System.Globalization.CultureInfo.InvariantCulture, out int c);
            o.Add(new Diagnostic { Severity = f[0], Name = f[1], Cue = f[2], Pointer = f[3], Line = l, Col = c, Message = f[6] });
        }
        return o;
    }

    /// <summary>Every timeline diagnostic, errors first in file order.</summary>
    public System.Collections.Generic.IReadOnlyList<Diagnostic> Diagnostics() => diags.ToArray();

    /// <summary>The scene's authored size in CSS px: the timeline's <c>size</c>,
    /// the <c>frame-size</c> setting, or 1920x1080.</summary>
    public (int Width, int Height) Size() => (width, height);

    void Refused() {
        if (refusal != "") throw Refuse(refusal);
    }

    /// <summary>The timeline in canonical form (design §6.6), which <c>nome
    /// timeline fmt</c> writes; it refuses a timeline with errors.</summary>
    public string Canonical() => NomeException.Guard(() => {
        Refused();
        if (!has) throw Refuse("vt-json: the scene has no timeline");
        var b = Nome.Port.NewBytes();
        var rf = Nome.Port.NewBytes();
        if (Nome.Morph.VtCanonical(Nome.Port.BytesBlob(body), b, rf) != 1) throw Refuse(S(rf));
        return S(b);
    });

    // Moves the walk to count events and answers a copy of the tree.
    TreeBuilder StateAtCount(int count) {
        var w = work;
        // THE NEAREST CHECKPOINT AT OR BEFORE THE TARGET, unless the live state
        // is already nearer (VT-27).
        State cp = null;
        foreach (var c in checkpoints) if (c.count <= count) cp = c;
        if (w == null || w.count > count || w.count < cp.count) w = cp.Clone();
        if (w.count < count) {
            var diag = Nome.Port.NewBytes();
            var rf = Nome.Port.NewBytes();
            if (Nome.Morph.VtApply(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
                    w.count, count, w.org, diag, strict, rf) < 0)
                throw Refuse(S(rf));
            w.count = count;
        }
        work = w;
        var k = w.Clone();
        return TreeBuilder.Over(k.nodes, k.attrs, k.text, doc, quirks);
    }

    int Due(Time at) => Nome.Morph.VtDue(cue, order, U(at.text));

    // The frame engine for one batch's settings (VT-26): the scene's engine
    // with those settings, the scene medium (`sk-scene`), the frame's page and
    // the output scale.
    FrameEngine EngineFor(System.Collections.Generic.IReadOnlyDictionary<string, string> set, bool format) {
        var names = new System.Collections.Generic.List<string>();
        if (set != null) foreach (var kv in set) names.Add(kv.Key);
        names.Sort(System.StringComparer.Ordinal);
        string key = format ? "True" : "False";
        foreach (var n in names) key += "\0" + n + "\0" + set[n];
        if (engines.TryGetValue(key, out var have)) return have;
        var c = e.Cfg.Copy();
        if (format) c.Settings[Nome.Settings.SkOutputFormat()] = 1;
        foreach (var n in names) c.SettingUnguarded(n, set[n]);
        // A FRAME'S TREE IS MORPHED BY THE SCENE, never again by `time`.
        c.VtTime = "";
        if (c.VtScale != "") {
            var rf = Nome.Port.NewBytes();
            int dpi = Nome.Morph.VtOutputDpi(U(c.VtScale), width, height, rf);
            if (dpi < 0) throw Refuse(S(rf));
            c.Settings[Nome.Settings.SkRasterDpi()] = dpi;
        }
        c.Settings[Nome.Settings.SkScene()] = 1;
        c.Sheet("@page{size:" + width + "px " + height + "px;margin:0}", 0);
        var se = new FrameEngine { e = new Engine(c),
            m = new Nome.Medium(width * 64, height * 64, height * 64, Nome.Wm.WmHorizontalTb(), Nome.Wm.WmLtr()) };
        engines[key] = se;
        return se;
    }

    /// <summary>The morphed document at <paramref name="at"/>, expanded and resolved under the
    /// scene medium: for inspection, or Project and Emit for a PDF of frame t.</summary>
    public Document StateAt(Time at) => NomeException.Guard(() => {
        lock (mu) {
            Refused();
            var se = EngineFor(null, false);
            var tb = StateAtCount(Due(at));
            using var scope = se.e.Scope();
            var d = se.e.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            d.Resolve(se.e);
            return d;
        }
    });

    /// <summary>Frame <paramref name="at"/>: page 1 of the state at t on the frame medium.
    /// <paramref name="settings"/> are ordinary setting names and values
    /// (<c>output-format</c> png, the default, svg or pdf; <c>output-scale</c>;
    /// <c>raster-dpi</c>; ...), the same names <c>Config.Setting</c> takes.</summary>
    public byte[] RenderFrame(Time at, System.Collections.Generic.IReadOnlyDictionary<string, string> settings) {
        byte[] frame = null;
        RenderFrames(new[] { at }, settings, (_, f) => { frame = f; return false; });
        return frame;
    }

    /// <summary>Renders every time in <paramref name="times"/> (any order, repeats allowed)
    /// with one settings record, and gives each frame to <paramref name="each"/> as it
    /// finishes, with its index in times; <paramref name="each"/> answering true cancels the
    /// rest. The first time requested is rendered first, then the rest in time order, walking
    /// the scene forward once; times with the same state share one frame. The scene keeps its
    /// checkpoints and its live state for the next batch (VT-27).</summary>
    public void RenderFrames(System.Collections.Generic.IReadOnlyList<Time> times,
            System.Collections.Generic.IReadOnlyDictionary<string, string> settings,
            System.Func<int, byte[], bool> each) => NomeException.Guard<int>(() => {
        lock (mu) {
            Refused();
            if (times.Count == 0) return 0;
            var se = EngineFor(settings, true);
            var byCount = new System.Collections.Generic.Dictionary<int, System.Collections.Generic.List<int>>();
            var counts = new System.Collections.Generic.List<int>();
            for (int i = 0; i < times.Count; i++) {
                if (times[i].text == null)
                    throw Refuse("vt-time: a zero Time is not a time; make one with Time.Parse");
                int c = Due(times[i]);
                if (!byCount.TryGetValue(c, out var l)) { byCount[c] = l = new(); counts.Add(c); }
                l.Add(i);
            }
            int first = counts[0];
            var rest = counts.GetRange(1, counts.Count - 1);
            rest.Sort();
            rest.Insert(0, first);
            foreach (int c in rest) {
                var frame = Frame(se, c);
                foreach (int i in byCount[c]) if (each(i, frame)) return 0;
            }
            return 0;
        }
    });

    byte[] Frame(FrameEngine se, int count) {
        var tb = StateAtCount(count);
        var fe = se.e;
        using var scope = fe.Scope();
        var d = fe.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
        d.RenderOwned = true;
        d.Resolve(fe);
        var p = fe.Project(d, se.m);
        var o = fe.Emit(p, d);
        var one = new byte[Nome.Morph.VtPageOne(o)];
        System.Array.Copy(o, one, one.Length);
        return one;
    }
}

public sealed partial class Engine {
    internal Config Cfg => cfg;

    /// <summary>Reads <paramref name="source"/> and its timeline: <paramref name="timeline"/>,
    /// when not null, or the <c>&lt;script type="application/nome-timeline+json"&gt;</c> the
    /// document carries (SPEC-VT 2). A timeline with errors still makes a Scene:
    /// <see cref="Scene.Diagnostics"/> says what is wrong, and every render refuses with the
    /// first error (VT-28).</summary>
    public Nome.Scene Scene(string source, string timeline = null) =>
        NomeException.Guard(() => { using var scope = Scope(); return new Nome.Scene(this, source, timeline); });
}

public sealed partial class Engine {
    public sealed partial class Config {
        // The scene settings (VT1); false for any other name. Every value is
        // checked by kin's reader, and a refusal is the config's error like
        // any setting's.
        internal bool SceneSetting(string name, string value) {
            switch (name) {
            case "time": {
                var o = Nome.Port.NewBytes();
                if (Nome.Morph.VtTimeText(System.Text.Encoding.UTF8.GetBytes(value), o) != 1)
                    throw Nome.Scene.Refuse(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o)));
                VtTime = System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o));
                Settings[Nome.Settings.SkScene()] = 1;
                break;
            }
            case "strict-timeline":
                if (value != "on" && value != "off")
                    throw Nome.Scene.Refuse("`" + value + "` is not a strict-timeline setting nome knows. Say one of: on, off.");
                VtStrict = value == "on";
                break;
            case "frame-size": {
                int x = value.IndexOf('x');
                bool ok = x >= 0;
                int wn = 0, hn = 0;
                var st = System.Globalization.NumberStyles.AllowLeadingSign;
                var inv = System.Globalization.CultureInfo.InvariantCulture;
                if (!ok || !int.TryParse(value.Substring(0, x), st, inv, out wn) || !int.TryParse(value.Substring(x + 1), st, inv, out hn)
                        || wn < 1 || hn < 1 || wn > 16384 || hn > 16384)
                    throw Nome.Scene.Refuse("`" + value + "` is not a frame-size nome takes: say WxH in CSS px, each 1 to 16384.");
                VtWidth = wn;
                VtHeight = hn;
                break;
            }
            case "output-scale": {
                var rf = Nome.Port.NewBytes();
                // CHECKED HERE AGAINST NO SCENE (a 96 by 96 one) for its form; the
                // aspect is checked when a scene renders with it.
                if (Nome.Morph.VtOutputDpi(System.Text.Encoding.UTF8.GetBytes(value), 96, 96, rf) < 0 && !value.Contains('x'))
                    throw Nome.Scene.Refuse(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
                VtScale = value;
                break;
            }
            default:
                return false;
            }
            return true;
        }

        // Applies the `time` setting's morph to a built tree (VT-22): the
        // document's own timeline at VtTime, before stage 0. A tree with no
        // timeline is left alone; a refusal throws with its `name: message`.
        internal void MorphFor(TreeBuilder tb) {
            if (VtTime == "") return;
            byte[] explicitTl = System.Array.Empty<byte>();
            int has = 0;
            if (VtTimeline != null) { explicitTl = System.Text.Encoding.UTF8.GetBytes(VtTimeline); has = 1; }
            var diag = Nome.Port.NewBytes();
            var rf = Nome.Port.NewBytes();
            var facts = Nome.Port.NewCells();
            var org = Nome.Port.NewCells();
            if (Nome.Morph.VtMorph(tb.nodes, tb.attrs, tb.text, tb.doc, tb.src ?? System.Array.Empty<byte>(), explicitTl, has,
                    System.Text.Encoding.UTF8.GetBytes(VtTime), VtStrict ? 1 : 0, diag, rf, facts, org) < 0)
                throw Nome.Scene.Refuse(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
        }
    }
}
