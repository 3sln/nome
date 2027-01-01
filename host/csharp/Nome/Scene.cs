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
    internal Time(string text) { this.text = text; }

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
public sealed partial class Scene {
    // How many event groups apart a scene keeps checkpoints (design §6.1).
    const int Every = 16;
    // What a frame engine emits: the config's output, a PNG, or a sequence's raw frames (VT5).
    const int FrameNone = 0, FramePng = 1, FrameRaw = 2;

    internal static System.Exception Refuse(string message) => new System.ArgumentException(message);

    static byte[] U(string s) => System.Text.Encoding.UTF8.GetBytes(s);
    static string S(Nome.Port.Bytes b) => System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b));

    // The walk's tree: the arenas, the origin table (VT-6) and the undo log
    // the spans' ends read (VT-8), all copied together.
    sealed class State {
        internal int count;
        internal Nome.Port.Cells nodes, attrs, text, org, undo;

        internal State Clone() {
            var c = new State { count = count, nodes = Nome.Port.NewCells(), attrs = Nome.Port.NewCells(),
                text = Nome.Port.NewCells(), org = Nome.Port.NewCells(), undo = Nome.Port.NewCells() };
            Nome.Morph.VtCopy(nodes, c.nodes);
            Nome.Morph.VtCopy(attrs, c.attrs);
            Nome.Morph.VtCopy(text, c.text);
            Nome.Morph.VtCopy(org, c.org);
            Nome.Morph.VtCopy(undo, c.undo);
            return c;
        }
    }

    bool Apply(State w, int to, Nome.Port.Bytes diag, Nome.Port.Bytes rf) =>
        Nome.Morph.VtApply(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
            w.count, to, w.org, w.undo, diag, strict, rf) >= 0;

    sealed class FrameEngine {
        internal Engine e;
        internal Nome.Medium m;
        // The animation ledger after each event count (VT3), folded as frames
        // and facts documents cascade.
        internal readonly System.Collections.Generic.Dictionary<int, AnimRun.Ledger> ledgers = new();
        // The previous state's document at each count's group time, the
        // transitions' before-change style (VT4, VT-133), until its count's
        // ledger is kept.
        internal readonly System.Collections.Generic.Dictionary<int, Nome.Document> snaps = new();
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
    // A frame's content has run past its first page, which Diagnostics then
    // says once (`vt-frame-overflow`, VT-35).
    bool overflowed;
    // The event counts whose `vt-exit-cut` notes are said (VT4).
    readonly System.Collections.Generic.HashSet<int> cutSaid = new();
    readonly object mu = new();
    // Checkpoints, by event count, the first the base (count 0); work is the
    // walk's live state, kept across batches (VT-27).
    readonly System.Collections.Generic.List<State> checkpoints = new();
    State work;
    readonly System.Collections.Generic.Dictionary<string, FrameEngine> engines = new();
    // Each event group's count (`vt-group-ends`), ascending (VT3).
    readonly System.Collections.Generic.List<int> ends = new();

    internal Scene(Engine e, string source, string timeline)
        : this(e, TreeBuilder.CompileHtml(U(e.RegistryComment() + source)), U(source), timeline,
               e.RegistryComment() != "") { }

    // A scene of a built, unmorphed tree: the public one's, or the `time`
    // setting's own (VT3).
    internal Scene(Engine e, TreeBuilder tb, byte[] source, string timeline, bool prepended) {
        this.e = e;
        doc = tb.doc;
        quirks = tb.quirks;
        this.prepended = prepended;
        var cfg = e.Cfg;
        if (cfg.VtStrict) strict = 1;
        byte[] explicitTl = System.Array.Empty<byte>();
        int hasExplicit = 0;
        if (timeline != null) { explicitTl = U(timeline); hasExplicit = 1; }
        else if (cfg.VtTimeline != null) { explicitTl = U(cfg.VtTimeline); hasExplicit = 1; }
        var diag = Nome.Port.NewBytes();
        var refuse = Nome.Port.NewBytes();
        var facts = Nome.Port.NewCells();
        var (pool, loads) = cfg.SceneLoads(tb, explicitTl, hasExplicit);
        int r = Nome.Morph.VtPrepare(tb.nodes, tb.attrs, tb.text, tb.doc, source, explicitTl, hasExplicit,
            pool, loads, diag, refuse, facts, body, t, hd, marks, cue, order);
        var bs = new State { nodes = tb.nodes, attrs = tb.attrs, text = tb.text, org = Nome.Port.NewCells(),
            undo = Nome.Port.NewCells() };
        if (r == 0 || r == 1) MediaBegin(tb, cfg);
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
                ends.Add(to);
                if (!Record(w, to, diag, refuse)) {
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

    /// <summary>Every timeline diagnostic, errors first in file order, and after the
    /// first frame whose content ran past its page, <c>vt-frame-overflow</c>.</summary>
    public System.Collections.Generic.IReadOnlyList<Diagnostic> Diagnostics() {
        lock (mu) return diags.ToArray();
    }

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
            if (!Apply(w, count, diag, rf)) throw Refuse(S(rf));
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
    FrameEngine EngineFor(System.Collections.Generic.IReadOnlyDictionary<string, string> set, int format) {
        // A QUALITY PRESET'S OUTPUT SCALE (VT-72) under the explicit settings:
        // thumbnail and draft pick a raster dpi unless output-scale or raster-dpi is set.
        if (set != null && set.TryGetValue("quality", out var q) && !set.ContainsKey("output-scale") && !set.ContainsKey("raster-dpi")) {
            int code = Nome.Settings.SkQualityOf(U(q));
            if (code >= 0) {
                var s2 = new System.Collections.Generic.Dictionary<string, string>();
                foreach (var kv in set) s2[kv.Key] = kv.Value;
                s2["raster-dpi"] = Nome.Vtseq.VsPresetDpi(code, width).ToString();
                set = s2;
            }
        }
        var names = new System.Collections.Generic.List<string>();
        if (set != null) foreach (var kv in set) names.Add(kv.Key);
        names.Sort(System.StringComparer.Ordinal);
        string key = format.ToString();
        foreach (var n in names) key += "\0" + n + "\0" + set[n];
        if (engines.TryGetValue(key, out var have)) return have;
        var c = e.Cfg.Copy();
        if (format == FramePng) c.Settings[Nome.Settings.SkOutputFormat()] = 1;
        foreach (var n in names) c.SettingUnguarded(n, set[n]);
        // A SEQUENCE'S FRAMES ARE RAW PIXELS (VT-164), whatever output-format says.
        if (format == FrameRaw) c.Settings[Nome.Settings.SkOutputFormat()] = Nome.Emitfile.EfFrameFormat();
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
            var se = EngineFor(null, FrameNone);
            int count = Due(at);
            using var scope = se.e.Scope();
            while (true) {
                var tb = StateAtCount(count);
                var r = Run(se, count, at, Nome.Dom.NodeCount(tb.nodes), false);
                tb.anim = r;
                var d = se.e.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
                if (r.missing) {
                    Satisfy(se, count, r);
                    continue;
                }
                Keep(se, count, r);
                NoteCuts(count, r);
                d.Resolve(se.e);
                MediaSetup(se);
                AttachMedia(d, MediaRows(at, FrameDpi(se)));
                return d;
            }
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
            var se = EngineFor(settings, FramePng);
            var byCount = new System.Collections.Generic.Dictionary<int, System.Collections.Generic.List<int>>();
            var counts = new System.Collections.Generic.List<int>();
            for (int i = 0; i < times.Count; i++) {
                if (times[i].text == null)
                    throw Refuse("vt-time: a zero Time is not a time; make one with Time.Parse");
                int c = Due(times[i]);
                if (!byCount.TryGetValue(c, out var l)) { byCount[c] = l = new(); counts.Add(c); }
                l.Add(i);
            }
            MediaSetup(se);
            int dpi = FrameDpi(se);
            int first = counts[0];
            var rest = counts.GetRange(1, counts.Count - 1);
            rest.Sort();
            rest.Insert(0, first);
            foreach (int c in rest) {
                // TWO TIMES SHARE A FRAME when their states are the same and
                // so is every animation's phase, iteration and progress (VT3,
                // VT-128): the fingerprint, read off the count's ledger once a
                // frame has folded it. AND EVERY PICTURE'S: the media rows
                // (VT6) end the print, so two times of one group share a frame
                // only when each video shows the same picture.
                var done = new System.Collections.Generic.List<(Nome.Port.Cells print, byte[] frame)>();
                foreach (int i in byCount[c]) {
                    byte[] frame = null;
                    var rows = MediaRows(times[i], dpi);
                    Nome.Port.Cells print = null;
                    if (se.ledgers.TryGetValue(c, out var l)) {
                        print = AnimRun.Print(l, times[i]);
                        Nome.Port.CellsAppend(print, rows, 0, Nome.Port.CellsLen(rows));
                        foreach (var f in done)
                            if (Nome.Animate.AmSame(f.print, print) == 1) { frame = f.frame; break; }
                    } else {
                        foreach (var f in done)
                            if (f.print != null && Nome.Animate.AmSame(f.print, rows) == 1) { frame = f.frame; break; }
                    }
                    if (frame == null) {
                        frame = Frame(se, c, times[i], rows);
                        if (se.ledgers.TryGetValue(c, out l)) {
                            print = AnimRun.Print(l, times[i]);
                            Nome.Port.CellsAppend(print, rows, 0, Nome.Port.CellsLen(rows));
                        } else print = rows;
                        done.Add((print, frame));
                    }
                    if (each(i, frame)) return 0;
                }
            }
            return 0;
        }
    });

    // The event count of the group before `count`'s: -1 for the base document
    // (count 0), 0 for the first group.
    int PrevCount(int count) {
        if (count <= 0) return -1;
        int prev = 0;
        foreach (int c in ends) if (c < count) prev = c;
        return prev;
    }

    // The animation run of the state at `count` rendered at `at` (VT3).
    AnimRun Run(FrameEngine se, int count, Time at, int fixedNodes, bool facts) {
        var (tn, td) = AnimRun.Rational(at.text);
        var gt = Nome.Port.NewCells();
        Nome.Morph.VtGroupTime(cue, order, count, gt);
        var r = new AnimRun { tn = tn, td = td, fixedNodes = fixedNodes, gn = Nome.Vtime.VtNum(gt, 0),
            gd = Nome.Vtime.VtDen(gt, 0), facts = facts };
        if (!facts) se.ledgers.TryGetValue(count, out r.use);
        if (r.use == null) {
            int prev = PrevCount(count);
            if (prev >= 0) {
                se.ledgers.TryGetValue(prev, out r.prev);
                r.want = r.prev == null;
            }
            se.snaps.TryGetValue(count, out r.snap);
        }
        return r;
    }

    static void Keep(FrameEngine se, int count, AnimRun r) {
        if (r.folded != null) {
            se.ledgers[count] = r.folded;
            se.snaps.Remove(count);
        }
    }

    // Says, once a count, the group's `remove` cues that ended a running
    // animation or transition (`vt-exit-cut`, VT-142).
    void NoteCuts(int count, AnimRun r) {
        if (r.cuts == 0 || !cutSaid.Add(count)) return;
        var line = Nome.Port.NewBytes();
        Nome.Morph.VtExitCut(body, t, hd, cue, order, PrevCount(count), count, line);
        diags.AddRange(ParseDiagnostics(S(line)));
    }

    // Makes what a run found missing (VT4): the previous group's ledger, or
    // the previous state's document at the group's time.
    void Satisfy(FrameEngine se, int count, AnimRun r) {
        if (r.want) LedgersTo(se, PrevCount(count));
        if (r.needSnap) Snapshot(se, count);
    }

    // The previous state's document at `count`'s group time, its animations
    // and transitions evaluated there: the before-change style of `count`'s
    // transitions (css-transitions-1 3).
    void Snapshot(FrameEngine se, int count) {
        int prev = PrevCount(count);
        LedgersTo(se, prev);
        var gt = Nome.Port.NewCells();
        Nome.Morph.VtGroupTime(cue, order, count, gt);
        var tb = StateAtCount(prev);
        var r = new AnimRun { tn = Nome.Vtime.VtNum(gt, 0), td = Nome.Vtime.VtDen(gt, 0),
            fixedNodes = Nome.Dom.NodeCount(tb.nodes) };
        se.ledgers.TryGetValue(prev, out r.use);
        tb.anim = r;
        using (se.e.Scope()) {
            se.snaps[count] = se.e.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
        }
    }

    // Folds every group's ledger up to `count` that no frame has: each state
    // cascaded for its facts alone, in event order.
    void LedgersTo(FrameEngine se, int count) {
        var chain = new System.Collections.Generic.List<int>();
        for (int c = count; c >= 0 && !se.ledgers.ContainsKey(c); c = PrevCount(c)) chain.Add(c);
        for (int k = chain.Count - 1; k >= 0; k--) {
            int c = chain[k];
            var tb = StateAtCount(c);
            var r = Run(se, c, new Time("0s"), Nome.Dom.NodeCount(tb.nodes), true);
            tb.anim = r;
            using (se.e.Scope()) {
                se.e.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            }
            Keep(se, c, r);
            if (r.needSnap) {
                // THE TRANSITIONS' BEFORE-CHANGE STYLE, then the fold again.
                Snapshot(se, c);
                k++;
                continue;
            }
            NoteCuts(c, r);
            // A STATE THAT NEITHER ANIMATES NOR TRANSITIONS folds nothing:
            // its ledger is empty.
            se.ledgers.TryAdd(c, new AnimRun.Ledger());
        }
    }

    // The `time` setting's run of this scene's document at `at`, or null when
    // it has no timeline to start animations.
    internal AnimRun TimeRun(Time at) {
        if (!has || refusal != "") return null;
        lock (mu) {
            var se = EngineFor(null, FrameNone);
            int count = Due(at);
            LedgersTo(se, count);
            return Run(se, count, at, 0, false);
        }
    }

    byte[] Frame(FrameEngine se, int count, Time at, Nome.Port.Cells rows) {
        var fe = se.e;
        using var scope = fe.Scope();
        Document d;
        while (true) {
            var tb = StateAtCount(count);
            var r = Run(se, count, at, Nome.Dom.NodeCount(tb.nodes), false);
            tb.anim = r;
            d = fe.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            if (!r.missing) {
                Keep(se, count, r);
                NoteCuts(count, r);
                break;
            }
            Satisfy(se, count, r);
        }
        d.RenderOwned = true;
        d.Resolve(fe);
        AttachMedia(d, rows);
        var p = fe.Project(d, se.m);
        var o = fe.Emit(p, d);
        var one = new byte[Nome.Morph.VtPageOne(o)];
        System.Array.Copy(o, one, one.Length);
        if (one.Length < o.Length && !overflowed) {
            overflowed = true;
            var line = Nome.Port.NewBytes();
            Nome.Morph.VtOverflow(U(at.text), line);
            diags.AddRange(ParseDiagnostics(S(line)));
        }
        return one;
    }

    // ------------------------------------------------------------ VT5: sequences

    bool alphaNoted;
    // `vt-audio-dropped` has been said (VT7).
    bool audioNoted;

    // What a sequence does with its audio plan (VT7): hand it over without
    // bytes (Frames), load every source's bytes (an encoder that takes audio),
    // or say `vt-audio-dropped` when it has sound (one that does not).
    enum AudioMode { None, Taken, Dropped }

    /// <summary>Renders <paramref name="seq"/> and gives each picture to <paramref name="each"/>,
    /// in order: premultiplied RGBA8, with its span and damage.</summary>
    public void Frames(Sequence seq, System.Collections.Generic.IReadOnlyDictionary<string, string> settings,
            System.Action<Picture> each) => NomeException.Guard<int>(() => {
        Sequenced(seq, settings, new[] { "rgba8" }, AudioMode.None, _ => { }, each);
        return 0;
    });

    /// <summary>Renders <paramref name="seq"/> through <paramref name="enc"/> into
    /// <paramref name="output"/>; answers what the encoder wrote.</summary>
    public long Encode(Sequence seq, System.Collections.Generic.IReadOnlyDictionary<string, string> settings,
            IEncoder enc, System.IO.Stream output) => NomeException.Guard(() => {
        if (enc == null) throw Refuse("vt-encoder-required: a sequence needs an encoder; a library never picks one (Encoders.Builtin names nome's)");
        var name = enc.Name;
        var caps = enc.Capabilities;
        IEncoderSession session = null;
        bool straight = false;
        System.Exception Failed(System.Exception x) => new System.InvalidOperationException(
            "encoder-failed: the `" + name + "` encoder failed: " + x.Message);
        Sequenced(seq, settings, caps.Formats, caps.Audio ? AudioMode.Taken : AudioMode.Dropped, info => {
            straight = Nome.Vtenc.VeStraight(U(info.Format.Name)) == 1;
            try { session = enc.Open(info, output); } catch (System.Exception x) { throw Failed(x); }
            if (session == null) throw Failed(new System.InvalidOperationException("Open answered no session"));
            session.Notice(info.Width + "x" + info.Height + " at " + info.Fps + " fps, " + info.Frames + " frames in " + info.Pictures + " pictures");
        }, p => {
            if (!caps.Alpha) AlphaDropped(p.Pixels);
            var q = p;
            if (straight) {
                var s = Nome.Port.NewBytes();
                Nome.Vtenc.VeUnpremultiply(p.Pixels, s);
                q = p with { Pixels = Nome.Port.BytesBlob(s) };
            }
            try { session.Frame(q); } catch (System.Exception x) { throw Failed(x); }
        });
        try { return session.Finish(); } catch (System.Exception x) { throw Failed(x); }
    });

    /// <summary>Seq's audio plan with every source's bytes: what an encoder that takes audio is
    /// opened with. It renders no frame (VT7).</summary>
    public AudioPlan Audio(Sequence seq) => NomeException.Guard(() => {
        lock (mu) {
            Refused();
            var se = EngineFor(new System.Collections.Generic.Dictionary<string, string>(), FrameRaw);
            MediaSetup(se);
            using (se.e.Scope()) {
                var plan = Nome.Port.NewCells();
                var rf = Nome.Port.NewBytes();
                if (Nome.Vtseq.VsPlan(U(seq.Range ?? ""), U(seq.Fps ?? ""), Nome.Port.BytesBlob(body), t, hd, marks, cue, order, plan, rf) < 0)
                    throw Refuse(S(rf));
                return MakeAudioPlan(plan, true, out _);
            }
        }
    });

    // The audio plan of a sequence plan; with blobs, each source's bytes
    // loaded (a source that no longer loads is marked failed, its
    // `vt-media-load` said, and the plan made again without it). `kept` is
    // kin's plan. Call under the scene's lock and an engine scope.
    AudioPlan MakeAudioPlan(Nome.Port.Cells seq, bool blobs, out Nome.Port.Cells kept) {
        var m = media;
        while (true) {
            var plan = Nome.Port.NewCells(); var srcs = Nome.Port.NewCells();
            Nome.Vtaudio.VaPlan(m.ml, m.msrc, seq, Nome.Vtaudio.VaDefaultRate(), plan, srcs);
            var text = Nome.Port.NewBytes();
            Nome.Vtaudio.VaSpanText(plan, 0, text);
            var start = new Time(S(text));
            Nome.Vtaudio.VaSpanText(plan, 1, text);
            var duration = new Time(S(text));
            var sources = new System.Collections.Generic.List<AudioSource>();
            Nome.Resources res = null;
            bool failed = false;
            for (int i = 0; i < Nome.Port.CellsLen(srcs); i++) {
                var url = Nome.Port.NewBytes(); var file = Nome.Port.NewBytes();
                Nome.Vtaudio.VaSourceUrl(srcs, m.mn, i, url);
                Nome.Vtaudio.VaSourceFile(srcs, m.mn, i, file);
                string u = S(url);
                byte[] blob = null;
                if (blobs) {
                    if (res == null) {
                        res = new Nome.Resources(m.@base);
                        for (int k = 0; k < e.Cfg.ResolverScheme.Count; k++) res.Resolver(e.Cfg.ResolverScheme[k], e.Cfg.ResolverFn[k]);
                    }
                    var o = res.Get(u);
                    if (o.Kind != Nome.Resources.FOUND) {
                        Nome.Vtmedia.VmSourcePut(m.msrc, Nome.Port.CellsAt(srcs, i), Nome.Vtmedia.VsFailed(), o.Kind, System.Array.Empty<byte>(), 0, 0, 0);
                        failed = true;
                        continue;
                    }
                    blob = o.Bytes;
                }
                sources.Add(new AudioSource(u, S(file), blob));
            }
            if (failed) {
                MediaNotesAgain();
                continue;
            }
            var segments = new System.Collections.Generic.List<AudioSegment>();
            for (int r = 0; r < Nome.Vtaudio.VaCount(plan); r++) {
                string tag = Nome.Vtaudio.VaAt(plan, r, Nome.Vtaudio.VafKind()) == 1 ? "video" : "audio";
                Nome.Vtaudio.VaIdText(plan, m.mn, r, text);
                string id = S(text);
                var times = new Time[4];
                for (int k = 0; k < 4; k++) {
                    Nome.Vtaudio.VaTimeText(plan, r, k, text);
                    times[k] = new Time(S(text));
                }
                Nome.Vtaudio.VaValueText(plan, r, 0, text);
                string rate = S(text);
                Nome.Vtaudio.VaValueText(plan, r, 1, text);
                string gain = S(text);
                segments.Add(new AudioSegment(Nome.Vtaudio.VaAt(plan, r, Nome.Vtaudio.VafElement()), tag, id,
                    Nome.Vtaudio.VaAt(plan, r, Nome.Vtaudio.VafSource()), Nome.Vtaudio.VaAt(plan, r, Nome.Vtaudio.VafMuted()) == 1,
                    times[0], times[1], times[2], times[3], rate, gain,
                    Nome.Vtaudio.VaSample(plan, r, 0), Nome.Vtaudio.VaSample(plan, r, 1),
                    Nome.Vtaudio.VaSample(plan, r, 2), Nome.Vtaudio.VaSample(plan, r, 3)));
            }
            var js = Nome.Port.NewBytes();
            Nome.Vtaudio.VaJson(plan, srcs, m.mn, js);
            kept = plan;
            return new AudioPlan(Nome.Vtaudio.VaRate(plan), Nome.Vtaudio.VaChannels(), "stereo", start, duration,
                Nome.Vtaudio.VaSamples(plan), sources, segments, S(js));
        }
    }

    // Adds the media warnings not yet said (a source the audio plan could not
    // load after the setup had).
    void MediaNotesAgain() {
        var notes = Nome.Port.NewBytes();
        Nome.Vtmedia.VmNotes(media.ml, media.msrc, media.mn, notes);
        foreach (var d in ParseDiagnostics(S(notes))) {
            bool seen = false;
            foreach (var x in diags) if (x.Name == d.Name && x.Message == d.Message) { seen = true; break; }
            if (!seen) diags.Add(d);
        }
    }

    // Says, once a scene, that an encoder that takes no audio was given a
    // sequence with sound (`vt-audio-dropped`, kin's words).
    void AudioDropped(Nome.Port.Cells plan) {
        if (audioNoted || plan == null) return;
        var line = Nome.Port.NewBytes();
        if (Nome.Vtaudio.VaDropped(plan, line) == 1) {
            audioNoted = true;
            diags.AddRange(ParseDiagnostics(S(line)));
        }
    }

    void AlphaDropped(byte[] px) {
        if (alphaNoted) return;
        for (int i = 3; i < px.Length; i += 4) {
            if (px[i] != 255) {
                alphaNoted = true;
                diags.Add(new Diagnostic { Name = "vt-alpha-dropped", Severity = "warning",
                    Message = "the encoder keeps no alpha, and a frame has transparency; it is composited as the encoder does" });
                return;
            }
        }
    }

    void Sequenced(Sequence seq, System.Collections.Generic.IReadOnlyDictionary<string, string> set,
            System.Collections.Generic.IReadOnlyList<string> formats, AudioMode audio, System.Action<StreamInfo> open, System.Action<Picture> each) {
        lock (mu) {
            Refused();
            // THE ENGINE FIRST: its limits (`frames`) are in force only in its scope.
            var se = EngineFor(set, FrameRaw);
            var plan = Nome.Port.NewCells();
            var rf = Nome.Port.NewBytes();
            int count;
            using (se.e.Scope()) {
                count = Nome.Vtseq.VsPlan(U(seq.Range ?? ""), U(seq.Fps ?? ""), Nome.Port.BytesBlob(body), t, hd, marks, cue, order, plan, rf);
            }
            if (count < 0) throw Refuse(S(rf));
            FrameFormat format = null;
            foreach (var f in formats) if ((format = FrameFormat.Of(f)) != null) break;
            if (format == null) throw Refuse("encoder-format: the encoder takes none of the frame formats nome makes (" + string.Join(", ", formats) + "); nome makes rgba8 and rgba8-straight");
            int dpi = se.e.Cfg.Settings.TryGetValue(Nome.Settings.SkRasterDpi(), out var dv) ? dv : 96;
            int w = Nome.Vtseq.VsRasterSize(width, dpi), h = Nome.Vtseq.VsRasterSize(height, dpi);
            MediaSetup(se);
            var pics = new System.Collections.Generic.List<(int index, int span, int count, Time time, Nome.Port.Cells media)>();
            Nome.Port.Cells last = null;
            for (int i = 0; i < count; i++) {
                var text = Nome.Port.NewBytes();
                if (Nome.Vtseq.VsTime(plan, i, text) != 1) throw Refuse("vt-range: a frame of the range is past the times nome holds exactly");
                var at = new Time(S(text));
                int c = Due(at);
                if (!se.ledgers.ContainsKey(c)) LedgersTo(se, c);
                var print = AnimRun.Print(se.ledgers[c], at);
                var rows = MediaRows(at, dpi);
                Nome.Port.CellsAppend(print, rows, 0, Nome.Port.CellsLen(rows));
                if (pics.Count > 0 && pics[^1].count == c && Nome.Animate.AmSame(last, print) == 1) {
                    var p = pics[^1];
                    pics[^1] = (p.index, p.span + 1, p.count, p.time, p.media);
                    continue;
                }
                pics.Add((i, 1, c, at, rows));
                last = print;
            }
            AudioPlan sound;
            using (se.e.Scope()) {
                sound = MakeAudioPlan(plan, audio == AudioMode.Taken, out var kept);
                if (audio == AudioMode.Dropped) AudioDropped(kept);
            }
            var rate = Nome.Port.NewBytes(); var start = Nome.Port.NewBytes(); var length = Nome.Port.NewBytes();
            Nome.Vtseq.VsRateText(plan, rate);
            Nome.Vtseq.VsStartText(plan, start);
            Nome.Vtseq.VsDurationText(plan, length);
            open(new StreamInfo(w, h, S(rate), new Time(S(start)), new Time(S(length)), count, pics.Count, dpi, format, sound));
            var history = new Nome.Port.FrameHistory(1);
            for (int k = 0; k < pics.Count; k++) {
                var p = pics[k];
                var raw = SeqFrame(se, p.count, p.time, p.media, history);
                int I(int at) => System.BitConverter.ToInt32(raw, at);
                if (raw.Length < 20 || I(0) != Nome.Emitfile.EfFrameMagic()) throw new System.InvalidOperationException("internal: a sequence frame is not a raw frame");
                if (I(4) != w || I(8) != h) throw new System.InvalidOperationException("internal: a sequence frame is not the planned size");
                int regions = I(16), pos = 20;
                RasterRect[] damage = null;
                if (regions >= 0) {
                    damage = new RasterRect[regions];
                    for (int r = 0; r < regions; r++, pos += 16) damage[r] = new RasterRect(I(pos), I(pos + 4), I(pos + 8), I(pos + 12));
                }
                if (k == 0) damage = null;
                var px = new byte[w * h * 4];
                System.Array.Copy(raw, pos, px, 0, px.Length);
                each(new Picture(p.index, p.span, p.time, w, h, px, damage));
            }
        }
    }

    // One picture drawn as the next frame of chain `history`: the raw frame.
    byte[] SeqFrame(FrameEngine se, int count, Time at, Nome.Port.Cells rows, Nome.Port.FrameHistory history) {
        var fe = se.e;
        using var scope = fe.Scope();
        history.Frame++;
        var was = Nome.Port.InstallFrameHistory(history);
        try {
            var tb = StateAtCount(count);
            var r = Run(se, count, at, Nome.Dom.NodeCount(tb.nodes), false);
            tb.anim = r;
            var d = fe.ExpandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            if (r.missing) throw new System.InvalidOperationException("internal: a sequence frame's animation ledger was not planned");
            d.RenderOwned = true;
            d.Resolve(fe);
            AttachMedia(d, rows);
            var p = fe.Project(d, se.m);
            var o = fe.Emit(p, d);
            if (o.Length >= 16 && System.BitConverter.ToInt32(o, 12) > 1 && !overflowed) {
                overflowed = true;
                var line = Nome.Port.NewBytes();
                Nome.Morph.VtOverflow(U(at.text), line);
                diags.AddRange(ParseDiagnostics(S(line)));
            }
            return o;
        } finally {
            Nome.Port.InstallFrameHistory(was);
        }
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

        // What a scene's timeline needs (VT2): the timeline script's `src` and
        // every document a `template: "url#id"` names, fetched through the
        // config's resolvers against the document's base (the `Resource` port,
        // SPEC 5.3), kin asked again until it wants nothing more.
        internal (Nome.Port.Bytes, Nome.Port.Cells) SceneLoads(TreeBuilder tb, byte[] explicitTl, int has) {
            var pool = Nome.Port.NewBytes();
            var loads = Nome.Port.NewCells();
            var b = Nome.Port.NewBytes();
            var want = Nome.Port.NewBytes();
            Nome.Morph.VtBaseUrl(tb.nodes, tb.attrs, tb.text, tb.doc, System.Text.Encoding.UTF8.GetBytes(BaseURL ?? ""), b);
            var res = new Nome.Resources(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b)));
            for (int i = 0; i < ResolverScheme.Count; i++) res.Resolver(ResolverScheme[i], ResolverFn[i]);
            while (Nome.Morph.VtWants(tb.nodes, tb.attrs, tb.text, tb.doc, explicitTl, has, pool, loads, want) > 0) {
                int got = 0;
                foreach (var r in System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(want)).Split('\n')) {
                    if (r == "") continue;
                    var o = res.Get(r);
                    if (o.Kind == Nome.Resources.DEFERRED) continue;
                    Nome.Morph.VtLoadPut(pool, loads, System.Text.Encoding.UTF8.GetBytes(r), o.Kind,
                        o.Kind == Nome.Resources.FOUND ? o.Bytes : System.Array.Empty<byte>());
                    got++;
                }
                if (got == 0) break;
            }
            return (pool, loads);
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
            var (pool, loads) = SceneLoads(tb, explicitTl, has);
            if (Nome.Morph.VtMorph(tb.nodes, tb.attrs, tb.text, tb.doc, tb.src ?? System.Array.Empty<byte>(), explicitTl, has,
                    pool, loads, System.Text.Encoding.UTF8.GetBytes(VtTime), VtStrict ? 1 : 0, diag, rf, facts, org) < 0)
                throw Nome.Scene.Refuse(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
        }
    }
}
