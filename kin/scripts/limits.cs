// The CLR arm of the limits scenario. See `kin/scripts/limits`.
using Nome;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
static void Say(System.Collections.Generic.List<string> output, System.Func<object> f) {
    try {
        f();
        output.Add("no-error");
    } catch (Nome.NomeException x) {
        string w = x.Kind + ":" + x.Name;
        if (x.Kind == "internal" && x.InnerException != null) w += "+stack";
        output.Add(w);
    }
}

// One failure of each kind through the public API, then renders again on the
// engines that failed (D1484).
static string Errors(string root) {
    var m = new Nome.Medium(19200, 12800, 16000, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    string doc = "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>";
    var e = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Expander("x-bug", ctx => {
        var none = new int[0];
        return new Nome.Answer().WithShadow("" + none[root.Length]);
    }));
    byte[] first = e.Render(doc, m);
    var lim = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Limit("nodes", 30));
    Say(output, () => lim.Render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m));
    Say(output, () => new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "yes")).Render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m));
    var t = new Nome.TreeBuilder(true);
    int el = t.Element("", "a");
    t.Attr(el, "", "x", "1");
    Say(output, () => { t.Attr(el, "", "x", "2"); return null; });
    Say(output, () => Nome.Engine.NewConfig().Setting("duplex", "sideways"));
    var skip = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Executor((n, job) => { for (int i = 1; i < n; i++) job(i); }));
    string images = System.IO.File.ReadAllText(System.IO.Path.Combine(root, "errors-images.html"));
    Say(output, () => skip.Render(images, m));
    Say(output, () => e.Render("<x-bug></x-bug>", m));
    // D1494: the staged API without Resolve leaves an svg unprepared; Emit says so by name.
    System.Func<bool, object> staged = resolve => {
        var d = e.Expand("<!doctype html><html lang=\"en\"><title>Staged</title><svg width=\"8\" height=\"8\"><title>Box</title><rect width=\"8\" height=\"8\"/></svg></html>");
        if (resolve) d.Resolve(e);
        return e.Emit(e.Project(d, m), d);
    };
    Say(output, () => staged(false));
    // D1565: and a document whose only picture is a video poster.
    Say(output, () => { var d = e.Expand("<!doctype html><html lang=\"en\"><title>Staged</title><video poster=\"p.png\"></video></html>"); return e.Emit(e.Project(d, m), d); });
    try { staged(true); output.Add("resolved"); } catch (Nome.NomeException x) { output.Add("not-resolved(" + x.Message + ")"); }
    byte[] again = e.Render(doc, m);
    lim.Render("<p>a", m);
    output.Add(System.Linq.Enumerable.SequenceEqual(first, again) ? "reused" : "not-reused");
    return string.Join(" ", output);
}

// D1495: engines on one thread each answer under their own limits and settings.
// BG1a (D1623): see the Go arm's `sinkDoc` and `sinkScenario`; the same words.
static string SinkDoc(bool title) {
    var b = new System.Text.StringBuilder("<!doctype html><html lang=\"en\">");
    if (title) b.Append("<title>Sink</title>");
    for (int i = 0; i < 80; i++) {
        b.Append("<h1 id=\"p").Append(i).Append("\" style=\"break-before: page\">Page ").Append(i)
         .Append("</h1><p><a href=\"#p").Append((i + 1) % 80).Append("\">next</a> ");
        for (int j = 0; j < 40; j++) b.Append("word").Append(i).Append('-').Append(j).Append(' ');
        b.Append("</p>");
    }
    return b.Append("</html>").ToString();
}

// VT5: the Encoder port's contract (limits.go's encoderScenario).
static string EncoderScenario() {
    const string doc = VtDocs.Encoder;
    var output = new System.Collections.Generic.List<string>();
    string word(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    }
    var seq = new Nome.Sequence();
    byte[] gif(Nome.Scene sc) {
        var b = new System.IO.MemoryStream();
        try { sc.Encode(seq, null, Nome.Encoders.Builtin("gif"), b); }
        catch (Nome.NomeException x) { return System.Text.Encoding.UTF8.GetBytes(x.Message); }
        return b.ToArray();
    }
    var sc = new Nome.Engine(Nome.Engine.NewConfig()).Scene(doc);
    var first = gif(sc);
    output.Add(word(() => sc.Encode(seq, null, new ProbeEncoder(true, -1), System.IO.Stream.Null)));
    output.Add(word(() => sc.Encode(seq, null, new ProbeEncoder(false, 7), System.IO.Stream.Null)));
    var limited = new Nome.Engine(Nome.Engine.NewConfig().Limit("frames", 5)).Scene(doc);
    var p = new ProbeEncoder(false, -1);
    var w = word(() => limited.Encode(seq, null, p, System.IO.Stream.Null));
    output.Add(p.Next == 0 ? w : $"framed-past-the-limit({p.Next})");
    var wide = new Nome.Engine(Nome.Engine.NewConfig().Threads(4)).Scene(doc);
    var q = new ProbeEncoder(false, -1);
    var qw = word(() => wide.Encode(seq, null, q, System.IO.Stream.Null));
    if (qw == "no-error" && q.Order && q.Next == q.Frames && q.Frames == 20 && q.Finished == 1) output.Add("serial");
    else output.Add($"not-serial({qw} order={q.Order} next={q.Next} frames={q.Frames} finished={q.Finished})");
    output.Add(System.Linq.Enumerable.SequenceEqual(gif(sc), first) && System.Linq.Enumerable.SequenceEqual(gif(wide), first) && first.Length > 100 ? "reused" : "not-reused");
    // VT-175: a callback may call its own scene -- a frame and the
    // diagnostics from inside Frames -- and the sequence goes on.
    var at = Nome.Time.Parse("0.5s");
    var want = sc.RenderFrame(at, null);
    var said = "ok " + sc.Diagnostics().Count;
    int calls = 0;
    string inner = "";
    var rw = word(() => sc.Frames(seq, null, pic => {
        if (++calls == 1) {
            var f = sc.RenderFrame(at, null);
            inner = (System.Linq.Enumerable.SequenceEqual(f, want) ? "ok " : "another-frame ") + sc.Diagnostics().Count;
        }
    }));
    output.Add(rw == "no-error" && inner == said && calls > 1 && want.Length > 0 ? "reentrant" : $"not-reentrant({rw} {inner} {calls})");
    output.AddRange(AudioArms());
    return string.Join(" ", output);
}

// VT7: the audio plan at the encoder port (limits.go's audioArms).
const string AudioDoc = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"16x16\",\"fps\":10,\"duration\":\"1s\",\"cues\":[\n"
    + " {\"id\":\"p\",\"at\":\"0.5s\",\"op\":\"pause\",\"target\":\"#a\"}]}</script></head><body><audio id=\"a\" src=\"{0}\" autoplay></audio></body></html>";

static System.Collections.Generic.List<string> AudioArms() {
    var output = new System.Collections.Generic.List<string>();
    string audioDoc(string src) => AudioDoc.Replace("{0}", src);
    string run(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Message; }
    }
    var seq = new Nome.Sequence();
    var sc = new Nome.Engine(Nome.Engine.NewConfig()).Scene(audioDoc("data:,tone"));
    Nome.AudioPlan want = null;
    var err = run(() => want = sc.Audio(seq));
    var p = new AudioProbe();
    var err2 = run(() => sc.Encode(seq, null, p, System.IO.Stream.Null));
    var g = p.Plan;
    if (err == "no-error" && err2 == "no-error" && g != null && g.Segments.Count == 1 && g.Sources.Count == 1 && g.Sources[0].Blob != null
            && System.Text.Encoding.UTF8.GetString(g.Sources[0].Blob) == "tone" && g.Json == want.Json && g.Samples == 48000
            && g.Segments[0].Length == 24000 && !g.Segments[0].Muted)
        output.Add("audio");
    else output.Add($"not-audio({err} {err2} {g?.Segments.Count ?? 0} {g?.Sources.Count ?? 0} {g?.Samples ?? 0})");
    int dropped(Nome.Scene s) {
        int n = 0;
        foreach (var d in s.Diagnostics()) if (d.Name == "vt-audio-dropped") n++;
        return n;
    }
    var gif = Nome.Encoders.Builtin("gif");
    var quiet = new Nome.Engine(Nome.Engine.NewConfig()).Scene(audioDoc("data:,tone"));
    var e1 = run(() => quiet.Encode(seq, null, gif, System.IO.Stream.Null));
    var e2 = run(() => quiet.Encode(seq, null, gif, System.IO.Stream.Null));
    if (e1 == "no-error" && e2 == "no-error" && dropped(quiet) == 1 && dropped(sc) == 0) output.Add("dropped-once");
    else output.Add($"not-dropped-once({e1} {e2} {dropped(quiet)} {dropped(sc)})");
    var gone = new Nome.Engine(Nome.Engine.NewConfig()).Scene(audioDoc("https://nowhere.test/a.wav"));
    var q = new AudioProbe();
    var e3 = run(() => gone.Encode(seq, null, q, System.IO.Stream.Null));
    int loads = 0;
    foreach (var d in gone.Diagnostics()) if (d.Name == "vt-media-load") loads++;
    if (e3 == "no-error" && q.Plan != null && q.Plan.Segments.Count == 0 && q.Plan.Sources.Count == 0 && loads == 1 && q.Plan.Samples == 48000) output.Add("unloaded");
    else output.Add($"not-unloaded({e3} {q.Plan?.Segments.Count ?? 0} {q.Plan?.Sources.Count ?? 0} {loads})");
    return output;
}

// VT6: the MediaDecoder port's contract (limits.go's decoderScenario).
static string DecoderScenario() {
    var output = new System.Collections.Generic.List<string>();
    string word(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    }
    Nome.Scene scene(Nome.Engine.Config cfg, ProbeDecoder d) => new Nome.Engine(cfg.MediaDecoder(d)).Scene(VtDocs.Decoder);
    var t0 = Nome.Time.Parse("0s"); var t7 = Nome.Time.Parse("0.7s");
    output.Add(word(() => scene(Nome.Engine.NewConfig(), new ProbeDecoder { failOpen = true }).RenderFrame(t0, null)));
    var sc = scene(Nome.Engine.NewConfig(), new ProbeDecoder { failAt = "0.7s" });
    byte[] first = null;
    var w1 = word(() => first = sc.RenderFrame(t0, null));
    output.Add(w1 == "no-error" ? "ok" : w1);
    output.Add(word(() => sc.RenderFrame(t7, null)));
    try {
        var again = sc.RenderFrame(t0, null);
        output.Add(first != null && System.Linq.Enumerable.SequenceEqual(again, first) ? "reused" : "not-reused");
    } catch (Nome.NomeException x) { output.Add("not-reused(" + x.Message + ")"); }
    output.Add(word(() => scene(Nome.Engine.NewConfig(), new ProbeDecoder { badSize = true }).RenderFrame(t0, null)));
    var full = scene(Nome.Engine.NewConfig(), new ProbeDecoder());
    var tight = scene(Nome.Engine.NewConfig().Limit("media-bytes", 1), new ProbeDecoder());
    var times = new[] { t0, t7, t0, Nome.Time.Parse("0.3s"), t7 };
    bool same = true;
    foreach (var t in times) {
        try {
            if (!System.Linq.Enumerable.SequenceEqual(full.RenderFrame(t, null), tight.RenderFrame(t, null))) same = false;
        } catch (Nome.NomeException) { same = false; }
    }
    output.Add(same ? "bounded" : "not-bounded");
    return string.Join(" ", output);
}

static string Sink() {
    var m = new Nome.Medium(19200, 12800, 16000, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    string word(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    }
    var plain = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    byte[] same(string label, Nome.Engine e) {
        string src = SinkDoc(label == "same-held");
        byte[] want = e.Render(src, m);
        var got = new CountingStream();
        e.RenderTo(src, m, got);
        if (System.Linq.Enumerable.SequenceEqual(want, got.ToArray()) && want.Length > 65536 && (got.Writes > 1) == (label == "same")) output.Add(label);
        else output.Add(label + "-differs(" + want.Length + " " + got.Length + " " + got.Writes + ")");
        return want;
    }
    byte[] first = same("same", plain);
    same("same-held", new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "yes")));
    output.Add(word(() => plain.RenderTo(SinkDoc(false), m, new FailingStream(1000))));
    // D1630: only an imposed job's page streams wait in the spill.
    byte[] twoUpFirst = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2")).Render(SinkDoc(false), m);
    var failing = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2").Spill(() => new CountingSpill(true)));
    output.Add(word(() => failing.Render(SinkDoc(false), m)));
    var mine = new CountingSpill(false);
    var spilled = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2").Spill(() => mine));
    byte[] got2 = spilled.Render(SinkDoc(false), m);
    output.Add(System.Linq.Enumerable.SequenceEqual(got2, twoUpFirst) && mine.Writes >= 2 && mine.Reads >= 80 ? "spilled"
               : "not-spilled(" + mine.Writes + " " + mine.Reads + ")");
    output.Add(System.Linq.Enumerable.SequenceEqual(plain.Render(SinkDoc(false), m), first) ? "reused" : "not-reused");
    return string.Join(" ", output);
}

// D1915: a windowed render's held pages on the embedder's spill, as the Go
// arm's `heldSpillScenario` (same words).
static string HeldSpill(string cases) {
    string src = System.IO.File.ReadAllText(System.IO.Path.Combine(cases, "held-ledger.html"));
    var m = new Nome.Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    string word(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    }
    byte[] whole = new Nome.Engine(Nome.Engine.NewConfig().Setting("eager-window-pages", "1000000")).Render(src, m);
    byte[] held = new Nome.Engine(Nome.Engine.NewConfig().Setting("eager-window-pages", "0")).Render(src, m);
    output.Add(held.Length > 0 && System.Linq.Enumerable.SequenceEqual(held, whole) ? "held-same" : "held-differs(" + held.Length + " " + whole.Length + ")");
    var opened = new System.Collections.Generic.List<CountingSpill>();
    var spilled = new Nome.Engine(Nome.Engine.NewConfig().Setting("eager-window-pages", "0").Spill(() => {
        var s = new CountingSpill(false);
        opened.Add(s);
        return s;
    }));
    byte[] got = null;
    string failed = "";
    try { got = spilled.Render(src, m); } catch (Nome.NomeException x) { failed = x.Kind + ":" + x.Name + " "; }
    int writes = 0, reads = 0;
    foreach (var s in opened) { writes += s.Writes; reads += s.Reads; }
    output.Add(got != null && System.Linq.Enumerable.SequenceEqual(got, whole) && writes > 0 && reads == writes ? "held-spilled"
               : "held-not-spilled(" + failed + "writes=" + writes + " reads=" + reads + ")");
    var failing = new Nome.Engine(Nome.Engine.NewConfig().Setting("eager-window-pages", "0").Spill(() => new CountingSpill(true)));
    output.Add(word(() => failing.Render(src, m)));
    return string.Join(" ", output);
}

// D1728 (B27 RQ8): THE RASTER PORT, as the Go arm's `rasterScenario` (same words).
static string Raster() {
    const string doc = "<style>@page{size:120px 60px;margin:0}body{margin:0}div{height:60px}.a{background:#08f}.b{background:linear-gradient(red,blue)}</style><div class=a></div><div class=b style=\"break-before:page\"></div>";
    const string text = "<style>@page{size:120px 60px;margin:5px 3px}body{margin:4px;font:15px sans-serif}p{transform:rotate(-7deg) translate(2px,1px)}</style><p>Hg&eacute; 12</p>";
    const string isle = "<style>@page{size:120px 60px;margin:0}body{margin:0}</style><div style=\"margin:10px;width:30px;height:30px;background:#f00;filter:blur(2px)\"></div>";
    var m = new Nome.Medium(7680, 3840, 3840, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    string word(System.Action a) {
        try { a(); return "no-error"; } catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    }
    const string images = "<style>@page{size:40px 40px;margin:0}body{margin:0}img{display:block;width:40px;height:40px;break-after:page}</style>"
        + "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">"
        + "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">"
        + "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">"
        + "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">";
    Nome.Engine png(Nome.IRasterBackend b) => new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("output-format", "png").RasterBackend(b));
    Nome.Engine pdf(Nome.IRasterBackend b) => new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").RasterBackend(b));
    bool eq(byte[] a, byte[] b) => System.Linq.Enumerable.SequenceEqual(a, b);
    System.Collections.Generic.List<byte[]> pages(byte[] b) {
        byte[] sig = { 0x89, (byte)'P', (byte)'N', (byte)'G', (byte)'\r', (byte)'\n', 0x1a, (byte)'\n' };
        var starts = new System.Collections.Generic.List<int>();
        for (int i = 0; i + 8 <= b.Length; i++) {
            bool at = true;
            for (int k = 0; k < 8 && at; k++) at = b[i + k] == sig[k];
            if (at) starts.Add(i);
        }
        starts.Add(b.Length);
        var outs = new System.Collections.Generic.List<byte[]>();
        for (int i = 0; i + 1 < starts.Count; i++) outs.Add(b[starts[i]..starts[i + 1]]);
        return outs;
    }
    var baseEngine = png(null);
    byte[] want = baseEngine.Render(doc, m);
    try { output.Add(eq(png(Nome.RasterBackends.BuiltinTape()).Render(doc, m), want) ? "tape:same" : "tape:differs"); }
    catch (Nome.NomeException x) { output.Add("tape:differs(" + x.Message + ")"); }
    byte[] twant = baseEngine.Render(text, m);
    var outline = new OutlineTape();
    try { output.Add(eq(png(outline).Render(text, m), twant) && outline.Renders == 1 ? "outline:same" : "outline:differs(" + outline.Renders + ")"); }
    catch (Nome.NomeException x) { output.Add("outline:differs(" + x.Message + ")"); }
    var fake = new FakeRaster("gradient-linear", "");
    try {
        byte[] got = png(fake).Render(doc, m);
        var wp = pages(want); var gp = pages(got);
        output.Add(wp.Count == 2 && gp.Count == 2 && !eq(wp[0], gp[0]) && eq(wp[1], gp[1]) ? "fake:page1-drawn,page2-builtin" : "fake:wrong(" + wp.Count + " " + gp.Count + ")");
    } catch (Nome.NomeException x) { output.Add("fake:wrong(" + x.Message + ")"); }
    output.Add(fake.Words());
    output.Add("sessions:" + fake.opened + "/" + fake.closed);
    // VT-101: at a reference preset the backend draws nothing.
    var master = new FakeRaster("", "");
    try {
        byte[] got = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("output-format", "png").Setting("quality", "master").RasterBackend(master)).Render(doc, m);
        output.Add(eq(got, want) && master.Drawn == 0 ? "master:" + master.Words() : "master:wrong(" + master.Drawn + ")");
    } catch (Nome.NomeException x) { output.Add("master:wrong(" + x.Message + ")"); }
    // VT-103: one image on four pages is defined once; VT-106: a serial backend is never called twice at once, even from four workers.
    var serialImages = new FakeRaster("", "", true);
    try {
        new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Setting("output-format", "png").Threads(4).RasterBackend(serialImages)).Render(images, m);
        int most = 0;
        foreach (var n in serialImages.defined.Values) most = System.Math.Max(most, n);
        output.Add("defined:" + serialImages.defined.Count + "-at-most-" + most + " serial:" + serialImages.most + " drawn:" + serialImages.Drawn);
    } catch (Nome.NomeException x) { output.Add("images:wrong(" + x.Message + ")"); }
    byte[] pwant = pdf(null).Render(isle, m);
    var island = new FakeRaster("filter-blur", "");
    try {
        byte[] pgot = pdf(island).Render(isle, m);
        int notes = island.Count(n => n.StartsWith("filter island (") && n.EndsWith(": drawn by the raster backend"));
        output.Add(!eq(pgot, pwant) && notes == 1 && island.Drawn == notes && island.Words() == "backend=1 builtin=1:filter-blur" ? "island:drawn" : "island:wrong(" + notes + " " + island.Drawn + ")");
    } catch (Nome.NomeException x) { output.Add("island:wrong(" + x.Message + ")"); }
    var nativeFilter = new FakeRaster("", "");
    try {
        byte[] pixels = pdf(nativeFilter).Render(isle, m);
        output.Add(!eq(pixels, pwant) && nativeFilter.Drawn == 2 && nativeFilter.Words() == "backend=2 builtin=0:"
            ? "primitive:drawn" : "primitive:wrong");
    } catch (Nome.NomeException x) { output.Add("primitive:wrong(" + x.Message + ")"); }
    output.Add(word(() => png(new FakeRaster("", "error")).Render(doc, m)));
    output.Add(word(() => png(new FakeRaster("", "panic")).Render(doc, m)));
    output.Add(eq(baseEngine.Render(doc, m), want) ? "reused" : "not-reused");
    return string.Join(" ", output);
}

static string Isolated() {
    var m = new Nome.Medium(19200, 12800, 16000, 0, 0);
    string big = "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a";
    string untitled = "<!doctype html><html lang=\"en\"><p>untitled</p></html>";
    var output = new System.Collections.Generic.List<string>();
    System.Func<System.Func<object>, string> word = f => {
        try { f(); return "ok"; }
        catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
    };
    int seenLimit = Nome.Port.LimitOf(Nome.Limits.LkNodes()), seenSetting = Nome.Port.SettingOf(Nome.Settings.SkProfileUa());
    var first = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    var tight = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no").Limit("nodes", 30));
    var after = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    output.Add("first:" + word(() => first.Render(big, m)));
    output.Add("tight:" + word(() => tight.Render(big, m)));
    output.Add("after:" + word(() => after.Render(big, m)));
    output.Add("before:" + word(() => first.Render(big, m)));
    output.Add("tight2:" + word(() => tight.Render(big, m)));
    var ua = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "yes"));
    var no = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    output.Add("ua:" + word(() => ua.Render(untitled, m)));
    output.Add("plain:" + word(() => no.Render(untitled, m)));
    var both = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "yes").Limit("nodes", 30));
    output.Add("both:" + word(() => both.Render(untitled, m)));
    output.Add(Nome.Port.LimitOf(Nome.Limits.LkNodes()) == seenLimit && Nome.Port.SettingOf(Nome.Settings.SkProfileUa()) == seenSetting ? "thread:clean" : "thread:stale");
    return string.Join(" ", output);
}

static string Caught(System.Action f) {
    try {
        f();
        return "no breach";
    } catch (System.Exception e) {
        return e.Message;
    }
}

// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break` takes
// box-indexed arenas, and building a tree to reach them would drag `bt-build`
// into a bound that is about pages.
void PageDoc(Nome.Port.Cells boxes, Nome.Port.Cells kids,
             Nome.Port.Cells facts, Nome.Port.Cells model) {
    for (int i = 0; i < 4; i++) {
        int count = i == 0 ? 3 : 0;
        int auto = i == 0 ? 1 : 0;
        int root = i == 0 ? 1 : 0;
        int size = i == 0 ? Nome.Lu.LuNone() : 3200;
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, count);
        Nome.Port.CellsPush(boxes, -1);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Port.CellsPush(boxes, 0);
        Nome.Adjoin.AfPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
        Nome.Blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
            Nome.Lu.LuNone());
    }
    Nome.Port.CellsPush(kids, 1);
    Nome.Port.CellsPush(kids, 2);
    Nome.Port.CellsPush(kids, 3);
}

Nome.Port.Cells xNodes = null, xText = null, xState = null, xReg = null;
int xEl = 0;

// The two-sibling document, both tags registered, the driver started and
// stepped once -- so the scenario has the first element with it already on
// the path.
void Setup() {
    byte[] b = System.Text.Encoding.UTF8.GetBytes("<x-a></x-a><x-b></x-b>");
    xNodes = Nome.Port.NewCells();
    xText = Nome.Port.NewCells();
    int root = Nome.Tree.Build(b, xNodes, Nome.Port.NewCells(), xText,
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells());
    xReg = Nome.Port.NewCells();
    Nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-a"), 0, 3, 0, -1);
    Nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-b"), 0, 3, 0, -1);
    xState = Nome.Port.NewCells();
    Nome.Expand.XdInit(xState, root);
    xEl = Nome.Expand.XdNext(xState, xReg, Nome.Port.NewCells(), xNodes, xText);
}

// One expansion applied, declining every part -- a decline still counts.
void ApplyOne(int el) {
    Nome.Expand.XdApply(xState, xNodes, Nome.Port.NewCells(), xText,
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), el, 0,
        new byte[0], new byte[0], new byte[0]);
}

var which = System.Environment.GetCommandLineArgs()[1];
string msg;
switch (which) {
    case "catalog":
        msg=Caught(()=>{for(int k=0;k<Nome.Limits.LkCount();k++)if(Nome.Port.LimitOf(k)!=Nome.Limits.LkDefault(k))throw new System.Exception("default mismatch "+k);});break;
    case "rounds":
        msg = Caught(() => Nome.Fixpoint.Settle(100));
        break;
    case "nodes":
        msg = Caught(() => {
            var c = Nome.Port.NewCells();
            for (int i = 0; i < 50; i++) Nome.Dom.NewNode(c, 1, 0, 0);
        });
        break;
    // AND THE PAGE LOOP IS WHAT COUNTS PAGES: `rd-break` asks for another
    // page while the token says the document is not finished. It drove
    // `pagespike` until D691 -- the P1.1 spike, which is not the engine and
    // never was.
    case "pages":
        msg = Caught(() => {
            Nome.Port.Cells boxes = Nome.Port.NewCells();
            Nome.Port.Cells kids = Nome.Port.NewCells();
            Nome.Port.Cells facts = Nome.Port.NewCells();
            Nome.Port.Cells model = Nome.Port.NewCells();
            PageDoc(boxes, kids, facts, model);
            Nome.Round.RdBreak(Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                boxes, kids, facts, model, Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(),
                Nome.Port.NewCells(),
                0, 12800, 3200, 0, 0);
        });
        break;
    // TWO REGISTRIES AND ONE BUDGET, which is SPEC 5.5's "total resource bytes
    // is total FOR THE DOCUMENT". Each fetch is 6 bytes and the bound is set to
    // 10, so neither registry breaches alone and the pair does -- and only if
    // the total is CARRIED between them.
    // 
    // WHY THIS CASE EXISTS: the resolve phase may run in ROUNDS (SPEC 2.0.3) and
    // `ctx.resource` builds a registry of its own, so a total living on the
    // registry hands the document a fresh budget every time. A bound that resets
    // is not a bound.
    case "carried":
        msg = Caught(() => {
            long carried = 0;
            for (int i = 0; i < 2; i++) {
                var r = new Resources("");
                r.ChargeFrom(carried);
                r.Resolver("test", u => Resources.Outcome.Found(new byte[6]));
                r.Get("test:" + i);
                carried = r.Charged();
            }
        });
        break;
    case "bytes":
    case "resource":
        msg = Caught(() => {
            var r = new Resources("");
            r.Resolver("test", u => Resources.Outcome.Found(new byte[100]));
            r.Get("test:big");
        });
        break;
    // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path needs an
    // expander that forces something OUTSIDE its own subtree -- forcing
    // inside it finds the ancestor already on the path and answers a cycle.
    case "depth":
        msg = Caught(() => {
            Setup();
            int sib = Nome.Dom.NodeAt(xNodes, xEl, Nome.Dom.NfNext());
            Nome.Expand.XdForce(xState, xReg, Nome.Port.NewCells(), xNodes,
                xText, sib);
        });
        break;
    // D1478: the XHTML compiler's entity budget, a limit.
    case "entities":
        msg = Caught(() => { Nome.Engine.CompilerFor("application/xhtml+xml")
            .Compile(System.Text.Encoding.UTF8.GetBytes("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>")); });
        break;
    case "expansions":
        msg = Caught(() => {
            Setup();
            ApplyOne(xEl);
            ApplyOne(Nome.Expand.XdNext(xState, xReg, Nome.Port.NewCells(),
                xNodes, xText));
        });
        break;
    // D1484: every kind of failure is a NomeException; nothing else is
    // caught here, so any other exception would end the program.
    case "isolated":
        msg = Isolated();
        break;
    case "errors":
        msg = Errors(System.Environment.GetCommandLineArgs()[2]);
        break;
    case "sink":
        msg = Sink();
        break;
    case "encoder":
        msg = EncoderScenario();
        break;
    case "decoder":
        msg = DecoderScenario();
        break;
    case "frames":
        try {
            new Nome.Engine(Nome.Engine.NewConfig()).Scene(VtDocs.Encoder).Frames(new Nome.Sequence(), null, p => { });
            msg = "no breach";
        } catch (Nome.NomeException x) { msg = x.Message; }
        break;
    case "held-spill":
        msg = HeldSpill(System.Environment.GetCommandLineArgs()[2]);
        break;
    case "raster":
        msg = Raster();
        break;
    case "generators":
        msg = Generators(System.Environment.GetCommandLineArgs()[2]);
        break;
    case "replay":
        msg = Replay();
        break;
    case "widths":
        msg = Widths();
        break;
    case "generated-bytes":
        msg = Caught(() => new Nome.Engine(GenConfig(new GenLog(), 3, -1, false, false, false, false)).Render(GenDoc("<x-ledger></x-ledger>"), new Nome.Medium(19200, 12800, 16000, 0, 0)));
        break;
    default:
        msg=Caught(()=>{
         string root=System.Environment.GetCommandLineArgs()[2];string src=System.IO.File.ReadAllText(System.IO.Path.Combine(root,which+".html"));
         var c=Nome.Engine.NewConfig().Setting("pdf-ua","no");c.Resolver("file",Nome.Resources.Files(root,new string[]{}));
         new Nome.Engine(c).Render(src,new Nome.Medium(19200,12800,16000,0,0));
        });
        break;
}
System.Console.WriteLine(msg);

// ---------------------------------------------------------- D1698 (BG3a)
// GENERATORS, as the Go arm's `generatorsScenario` (same words).

static string GenRow(int i) => "<tr><td>Account " + i + "</td><td class=\"n\">" + (i * 37 % 1000) + "</td></tr>";
static string GenDoc(string body) => "<!doctype html><html lang=\"en\"><head><title>Ledger</title></head><body><h1>Report</h1>" + body + "<p>End.</p></body></html>";

static Nome.Engine.Config GenConfig(GenLog log, int n, int failAt, bool endless, bool failClose, bool failOpen, bool replayable) =>
    Nome.Engine.NewConfig().Setting("pdf-ua", "no").Generator("x-ledger", ctx => {
        log.Opens++;
        if (failOpen) throw new GenFailure("no connection");
        return new Nome.Frame(Ledger.Head, Ledger.Tail, new Ledger(n, failAt, endless, failClose, log));
    }, new Nome.GenOptions { Token = "ledger@1", Replayable = replayable });

static string GenWord(System.Action f) {
    try { f(); return "no-error"; }
    catch (Nome.NomeException x) { return x.Kind + ":" + x.Name; }
}

// ---------------------------------------------------------- D1827 (B37)
// A REPLAYABLE SOURCE THAT CHANGES ON REOPEN, as the Go arm's
// `replayScenario` (same words).

static int PdfCount(byte[] b) {
    int n = 0;
    for (int i = 0; i + 5 <= b.Length; i++) if (b[i] == '%' && b[i + 1] == 'P' && b[i + 2] == 'D' && b[i + 3] == 'F' && b[i + 4] == '-') n++;
    return n;
}

static string Replay() =>
    ReplayRuns(ReplayLedger.Head, new (string, int, string, bool, bool)[] { ("stable", -1, "", true, true), ("count", 2, "text", true, true), ("count-decline", 2, "decline", true, true), ("write", 3, "text", true, true), ("late", 3, "decline", true, true), ("bytes", 3, "decline", false, true), ("render-count", 2, "text", false, true), ("render-write", 3, "text", false, true) });

// ---------------------------------------------------------- D1832 (BG3b 4a)
// KNOWN COLUMN WIDTHS SKIP THE MEASURE PASS, as the Go arm's
// `widthsScenario` (same words).

const string WidthsFixedHead = "<style>table{table-layout:fixed;width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th style=\"width:120px\">ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
const string WidthsDeclaredHead = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}th,td{width:150px}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";

static string Widths() =>
    ReplayRuns(WidthsFixedHead, new (string, int, string, bool, bool)[] { ("fixed", -1, "", true, true), ("fixed-count", 1, "text", true, true), ("fixed-write", 2, "text", true, true), ("fixed-bytes", 2, "decline", false, true), ("fixed-render", 2, "text", false, true), ("fixed-once", -1, "", true, false) })
    + " " + ReplayRuns(WidthsDeclaredHead, new (string, int, string, bool, bool)[] { ("declared", -1, "", true, true), ("declared-wide", -1, "wide", true, true) });

static byte[] ReplayLiteral(string head, string how, Nome.Medium m) {
    var rows = new System.Text.StringBuilder();
    for (int i = 0; i < ReplayLedger.Rows; i++) rows.Append(ReplayLedger.Row(i, 0, -1, how));
    string literal = ReplayLedger.Src.Replace("</x-rows>", "<template shadowrootmode=\"open\">" + head + rows + "</tbody></table></template></x-rows>");
    return new Nome.Engine(Nome.Engine.NewConfig()).Render(literal, m);
}

static string ReplayRuns(string head, (string label, int change, string how, bool streamed, bool replayable)[] runs) {
    var m = new Nome.Medium(440 * 64, 450 * 64, 450 * 64, 0, 0);
    byte[] plain = ReplayLiteral(head, "", m);
    var output = new System.Collections.Generic.List<string>();
    foreach (var r in runs) {
        byte[] want = r.how == "wide" ? ReplayLiteral(head, r.how, m) : plain;
        var l = new GenLog();
        var e = new Nome.Engine(Nome.Engine.NewConfig().Generator("x-rows", ctx => {
            l.Opens++;
            return new Nome.Frame(head, "</tbody></table>", new ReplayLedger(l.Opens, r.change, r.how, l));
        }, new Nome.GenOptions { Replayable = r.replayable }));
        string w = r.label + ":";
        var sink = new System.IO.MemoryStream();
        try {
            byte[] got;
            if (r.streamed) { e.RenderTo(ReplayLedger.Src, m, sink); got = sink.ToArray(); }
            else got = e.Render(ReplayLedger.Src, m);
            w += System.Linq.Enumerable.SequenceEqual(got, want) ? "same" : "differs(" + PdfCount(got) + ")";
        } catch (Nome.NomeException x) {
            w += x.Kind + ":" + x.Name;
            if (x.Message.Contains("the generator for <x-rows> failed at chunk ") && x.Message.EndsWith(": generator content changed on replay")) w += ":changed";
            w += ":files=" + PdfCount(sink.ToArray());
        }
        w += ":opens=" + l.Opens;
        if (l.Closes != l.Opens) w += "(closes=" + l.Closes + ")";
        output.Add(w);
    }
    return string.Join(" ", output);
}

static string Generators(string root) {
    var m = new Nome.Medium(19200, 12800, 16000, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    var rows = new System.Text.StringBuilder();
    for (int i = 0; i < 300; i++) rows.Append(GenRow(i));
    string dsd = GenDoc("<x-ledger><template shadowrootmode=\"open\">" + Ledger.Head + rows + Ledger.Tail + "</template></x-ledger>");
    byte[] want = new Nome.Engine(Nome.Engine.NewConfig().Setting("pdf-ua", "no")).Render(dsd, m);
    var log = new GenLog();
    var gen = new Nome.Engine(GenConfig(log, 300, -1, false, false, false, false));
    byte[] got = gen.Render(GenDoc("<x-ledger></x-ledger>"), m);
    var sink = new System.IO.MemoryStream();
    gen.RenderTo(GenDoc("<x-ledger></x-ledger>"), m, sink);
    if (System.Linq.Enumerable.SequenceEqual(got, want) && System.Linq.Enumerable.SequenceEqual(sink.ToArray(), want) && log.Closes == 2) output.Add("same(nexts=" + log.Nexts + ")");
    else output.Add("differs(" + got.Length + " " + want.Length + " " + log.Closes + ")");
    // (b)
    string[][] fails = { new[] { "next", "at chunk 2", "cursor lost", "1" }, new[] { "open", "opening", "no connection", "0" }, new[] { "close", "closing", "close refused", "1" } };
    foreach (var f in fails) {
        var l = new GenLog();
        var c = GenConfig(l, 300, f[0] == "next" ? 2 : -1, false, f[0] == "close", f[0] == "open", false);
        string w = f[0] + ":";
        try {
            new Nome.Engine(c).Render(GenDoc("<x-ledger></x-ledger>"), m);
            w += "no-error";
        } catch (Nome.NomeException x) {
            w += x.Kind + ":" + x.Name;
            if (x.Message.Contains("the generator for <x-ledger> failed " + f[1] + ": " + f[2])) w += ":named";
            if (x.InnerException is GenFailure g && g.Message == f[2]) w += ":cause";
        }
        w += ":closes=" + l.Closes;
        if (l.Closes != int.Parse(f[3])) w += "(wrong)";
        output.Add(w);
    }
    // (c)
    byte[] cat = System.IO.File.ReadAllBytes(System.IO.Path.Combine(root, "gen-catalogue.tsv"));
    byte[] dict = System.IO.File.ReadAllBytes(System.IO.Path.Combine(root, "gen-hyph.tex"));
    string packed = GenDoc("<p lang=\"pl\" style=\"hyphens:auto;width:9em\">Konstantynopolita&#324;czykowianeczka nied&#378;wiedziowatych przeciwdzia&#322;aj&#261;cych</p><x-ledger></x-ledger>");
    var pdfs = new System.Collections.Generic.List<byte[]>();
    for (int i = 0; i < 2; i++) {
        bool replayable = i == 1;
        var l = new GenLog();
        var p = new Nome.Packs().Mode(Nome.Packs.Cache).CacheDir(System.IO.Path.Combine(root, "gen-cache-csharp-" + i)).Catalogue(cat)
            .OnPackNeeded(r => Nome.Packs.PackDecision.Provide(dict));
        string label = replayable ? "replay" : "memo";
        try {
            pdfs.Add(new Nome.Engine(GenConfig(l, 100, -1, false, false, false, replayable).Packs(p)).Render(packed, m));
            output.Add(label + ":opens=" + l.Opens + ":nexts=" + l.Nexts + ":closes=" + l.Closes);
        } catch (Nome.NomeException x) {
            output.Add(label + ":" + x.Kind + ":" + x.Name);
        }
    }
    output.Add(pdfs.Count == 2 && System.Linq.Enumerable.SequenceEqual(pdfs[0], pdfs[1]) ? "equal" : "unequal");
    // (d)
    var l4 = new GenLog();
    var c4 = GenConfig(l4, 300, -1, false, false, false, false).Limit("generated-bytes", 2000);
    output.Add("bytes:" + GenWord(() => new Nome.Engine(c4).Render(GenDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l4.Closes);
    var l5 = new GenLog();
    var c5 = GenConfig(l5, 0, -1, true, false, false, false).Limit("work", 1);
    output.Add("gas:" + GenWord(() => new Nome.Engine(c5).Render(GenDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l5.Closes);
    var l6 = new GenLog();
    var c6 = GenConfig(l6, 0, -1, true, false, false, false);
    output.Add("endless:" + GenWord(() => new Nome.Engine(c6).Render(GenDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l6.Closes);
    output.Add("endless-nexts=" + l6.Nexts);
    output.Add(System.Linq.Enumerable.SequenceEqual(gen.Render(GenDoc("<x-ledger></x-ledger>"), m), want) ? "reused" : "not-reused");
    return string.Join(" ", output);
}

// BG1a (D1623): a memory stream that counts the writes it took.
static class VtDocs {
    public const string Decoder = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"64x48\",\"fps\":10,\"cues\":[\n"
        + " {\"id\":\"gone\",\"at\":\"1s\",\"op\":\"remove\",\"target\":\"#v\"}]}</script>\n"
        + " <style>body{margin:0}video{width:32px;height:24px}</style></head><body><video id=\"v\" src=\"data:,media\" autoplay></video></body></html>";
    public const string Encoder = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"64x48\",\"fps\":10,\"duration\":\"2s\",\"cues\":[\n"
        + " {\"id\":\"a\",\"at\":\"0.5s\",\"op\":\"class\",\"target\":\"#b\",\"add\":\"on\"},\n"
        + " {\"id\":\"t\",\"at\":\"1.2s\",\"op\":\"text\",\"target\":\"#b\",\"text\":\"two\"}]}</script>\n"
        + " <style>body{margin:0}p{margin:0;font-size:12px}.on{color:red}</style></head><body><p id=\"b\">one</p></body></html>";
}

sealed class ProbeDecoder : Nome.IMediaDecoder, Nome.IMediaSession {
    public bool failOpen, badSize;
    public string failAt = "";
    public string Name => "probe";
    public System.Collections.Generic.IReadOnlyList<string> Capabilities => new[] { "video" };
    public Nome.IMediaSession Open(byte[] blob, string url) {
        if (failOpen) throw new System.IO.IOException("no codec");
        return this;
    }
    public Nome.MediaInfo Info() => new(Nome.Time.Parse("4s"), 16, 12);
    public Nome.MediaFrame Frame(Nome.MediaRequest req) {
        if (failAt != "" && req.Time.ToString() == failAt) throw new System.IO.IOException("corrupt frame");
        int n = req.Width * req.Height * 4;
        if (badSize) n++;
        var px = new byte[n];
        for (int i = 0; i < px.Length; i++) px[i] = (byte)(i * 7);
        for (int i = 3; i < px.Length; i += 4) px[i] = 255;
        return new Nome.MediaFrame(req.Time, req.Width, req.Height, "rgba8", px);
    }
    public void Close() { }
}

sealed class ProbeEncoder : Nome.IEncoder, Nome.IEncoderSession {
    readonly bool failOpen; readonly int failAt;
    public int Next, Frames, Finished; public bool Order;
    public ProbeEncoder(bool failOpen, int failAt) { this.failOpen = failOpen; this.failAt = failAt; }
    public string Name => "probe";
    public Nome.EncoderCapabilities Capabilities => new(new[] { "rgba8" }, true, false);
    public Nome.IEncoderSession Open(Nome.StreamInfo info, System.IO.Stream output) {
        if (failOpen) throw new System.IO.IOException("no codec");
        Frames = info.Frames; Order = true; return this;
    }
    public void Frame(Nome.Picture p) {
        if (p.Index != Next || p.Span < 1 || p.Pixels.Length != p.Width * p.Height * 4) Order = false;
        Next = p.Index + p.Span;
        if (failAt >= 0 && p.Index >= failAt) throw new System.IO.IOException("disk full");
    }
    public long Finish() { Finished++; return 0; }
}

sealed class AudioProbe : Nome.IEncoder, Nome.IEncoderSession {
    public Nome.AudioPlan Plan;
    public string Name => "audio-probe";
    public Nome.EncoderCapabilities Capabilities => new(new[] { "rgba8" }, true, true);
    public Nome.IEncoderSession Open(Nome.StreamInfo info, System.IO.Stream output) { Plan = info.Audio; return this; }
    public void Frame(Nome.Picture p) { }
    public long Finish() => 0;
}

sealed class CountingStream : System.IO.MemoryStream {
    public int Writes;
    public override void Write(byte[] buffer, int offset, int count) { Writes++; base.Write(buffer, offset, count); }
}

// BG1a (D1623): a stream that takes `left` bytes and then throws.
sealed class FailingStream : System.IO.Stream {
    private int left;
    public FailingStream(int left) { this.left = left; }
    public override bool CanRead => false;
    public override bool CanSeek => false;
    public override bool CanWrite => true;
    public override long Length => throw new System.NotSupportedException();
    public override long Position { get => throw new System.NotSupportedException(); set => throw new System.NotSupportedException(); }
    public override void Flush() { }
    public override int Read(byte[] buffer, int offset, int count) => throw new System.NotSupportedException();
    public override long Seek(long offset, System.IO.SeekOrigin origin) => throw new System.NotSupportedException();
    public override void SetLength(long value) => throw new System.NotSupportedException();
    public override void Write(byte[] buffer, int offset, int count) {
        if (count > left) throw new System.IO.IOException("disk full");
        left -= count;
    }
}

// BG1a (D1623): an embedder's spill in memory that counts its calls.
sealed class CountingSpill : Nome.ISpill {
    private readonly System.IO.MemoryStream b = new();
    private readonly bool fail;
    public int Writes, Reads;
    public CountingSpill(bool fail) { this.fail = fail; }
    public void Write(System.ReadOnlySpan<byte> bytes) {
        if (fail) throw new System.IO.IOException("spill device gone");
        Writes++; b.Write(bytes);
    }
    public void ReadAt(long at, System.Span<byte> into) {
        Reads++; new System.ReadOnlySpan<byte>(b.GetBuffer(), (int) at, into.Length).CopyTo(into);
    }
    public void Dispose() { }
}

// D1698 (BG3a): the generator scenario's row cursor and its log.
sealed class GenLog { public int Opens, Nexts, Closes; }
sealed class GenFailure : System.Exception { public GenFailure(string m) : base(m) { } }
sealed class Ledger : Nome.IGenerator {
    public const string Head = "<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style><table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>";
    public const string Tail = "</tbody></table>";
    readonly int n, failAt; readonly bool endless, failClose; readonly GenLog log; int at, calls;
    public Ledger(int n, int failAt, bool endless, bool failClose, GenLog log) { this.n = n; this.failAt = failAt; this.endless = endless; this.failClose = failClose; this.log = log; }
    public string Next(int want) {
        log.Nexts++;
        int call = calls++;
        if (call == failAt) throw new GenFailure("cursor lost");
        if (endless) return "";
        if (at >= n) return null;
        var b = new System.Text.StringBuilder();
        for (int k = 0; k < want && at < n; k++) { b.Append("<tr><td>Account " + at + "</td><td class=\"n\">" + (at * 37 % 1000) + "</td></tr>"); at++; }
        return b.ToString();
    }
    public void Dispose() {
        log.Closes++;
        if (failClose) throw new GenFailure("close refused");
    }
}

sealed class ReplayLedger : Nome.IGenerator {
    public const string Src = "<!doctype html><style>@page{size:440px 450px;margin:30px;@bottom-right{content:counter(page) \"/\" counter(pages)}}body{page:ledger;margin:0}x-rows{display:block}</style><x-rows></x-rows>";
    public const string Head = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
    public const int Rows = 2600;
    readonly int open, change; readonly string how; readonly GenLog log; int at;
    public ReplayLedger(int open, int change, string how, GenLog log) { this.open = open; this.change = change; this.how = how; this.log = log; }
    public static string Row(int i, int open, int change, string how) {
        string cell = "<td>", name = "Entry " + i;
        if (how == "wide" && i == 2500) name = new string('W', 60);
        else if (open == change && i == 2500) {
            if (how == "decline") cell = "<td data-a=\"1\">"; else name = string.Concat(System.Linq.Enumerable.Repeat("Changed ", 200));
        }
        return "<tr><td>" + i + "</td>" + cell + name + "</td></tr>\n";
    }
    public string Next(int want) {
        log.Nexts++;
        if (at >= Rows) return null;
        var b = new System.Text.StringBuilder();
        for (int k = 0; k < System.Math.Min(want, 37) && at < Rows; k++) b.Append(Row(at++, open, change, how));
        return b.ToString();
    }
    public void Dispose() { log.Closes++; }
}

// Draws every unit as opaque magenta; declares every capability but `lacks`; records its sessions,
// definitions, sentences and the most calls it saw at once.
sealed class FakeRaster : Nome.IRasterBackend {
    readonly string lacks, fail;
    readonly bool serial;
    readonly System.Collections.Generic.List<string> notes = new();
    internal int drawn, opened, closed, inside, most;
    internal readonly System.Collections.Concurrent.ConcurrentDictionary<ulong, int> defined = new();
    public FakeRaster(string lacks, string fail, bool serial = false) { this.lacks = lacks; this.fail = fail; this.serial = serial; }
    public int Drawn => System.Threading.Volatile.Read(ref drawn);
    public string Name => "fake";
    public System.Collections.Generic.IReadOnlyList<string> Capabilities {
        get {
            var outs = new System.Collections.Generic.List<string>();
            foreach (var w in Nome.RasterBackends.AllCapabilities()) if (w != lacks) outs.Add(w);
            outs.Add("a-word-nome-does-not-know");
            return outs;
        }
    }
    public Nome.RasterConcurrency Concurrency => serial ? Nome.RasterConcurrency.Serial : Nome.RasterConcurrency.Concurrent;
    public Nome.IRasterSession Open() {
        System.Threading.Interlocked.Increment(ref opened);
        return new Session(this);
    }
    sealed class Session : Nome.IRasterSession {
        readonly FakeRaster f;
        public Session(FakeRaster f) { this.f = f; }
        void Enter() {
            int now = System.Threading.Interlocked.Increment(ref f.inside);
            int seen;
            while (now > (seen = System.Threading.Volatile.Read(ref f.most)) && System.Threading.Interlocked.CompareExchange(ref f.most, now, seen) != seen) { }
            System.Threading.Thread.Sleep(2);
        }
        void Leave() { System.Threading.Interlocked.Decrement(ref f.inside); }
        public void Define(Nome.RasterResource r) {
            try { Enter(); f.defined.AddOrUpdate(r.Id, 1, (_, n) => n + 1); } finally { Leave(); }
        }
        public void Render(Nome.RasterUnit u, byte[] dst) {
            try {
                Enter();
                if (f.fail == "error") throw new System.Exception("the fake backend refuses");
                if (f.fail == "panic") throw new System.InvalidOperationException("the fake backend panics");
                if (u.Tape.Length < 72 || u.Tape[0] != 'N' || u.Tape[1] != 'R' || u.Tape[2] != 'T' || u.Tape[3] != '3'
                    || u.Format.Sample != "u8" || u.Format.Alpha != "premultiplied" || dst.Length != u.Width * u.Height * 4)
                    throw new System.Exception("not a tape v3 unit in the display format");
                System.Threading.Interlocked.Increment(ref f.drawn);
                for (int i = 0; i < dst.Length; i += 4) { dst[i] = 255; dst[i + 1] = 0; dst[i + 2] = 255; dst[i + 3] = 255; }
            } finally { Leave(); }
        }
        public void Notice(string note) { lock (f.notes) f.notes.Add(note); }
        public void Dispose() { System.Threading.Interlocked.Increment(ref f.closed); }
    }
    public int Count(System.Func<string, bool> f) { lock (notes) return System.Linq.Enumerable.Count(notes, f); }
    public string Words() {
        int backend = 0, builtin = 0, reference = 0;
        var lacked = new System.Collections.Generic.SortedSet<string>(System.StringComparer.Ordinal);
        const string key = "the raster backend lacks ";
        lock (notes) foreach (var n in notes) {
            if (n.EndsWith(": drawn by the raster backend")) backend++;
            else if (n.Contains(key)) { builtin++; lacked.Add(n.Substring(n.IndexOf(key) + key.Length)); }
            else if (n.EndsWith("the quality preset uses the reference")) reference++;
        }
        if (reference > 0) return "backend=" + backend + " builtin=" + builtin + " reference=" + reference + ":" + string.Join(",", lacked);
        return "backend=" + backend + " builtin=" + builtin + ":" + string.Join(",", lacked);
    }
}

// The built-in behind the port declaring every capability but `glyph-font`, so glyph runs reach it as outlines.
sealed class OutlineTape : Nome.IRasterBackend {
    int renders;
    public int Renders => System.Threading.Volatile.Read(ref renders);
    public string Name => "outline-tape";
    public System.Collections.Generic.IReadOnlyList<string> Capabilities {
        get {
            var outs = new System.Collections.Generic.List<string>();
            foreach (var w in Nome.RasterBackends.BuiltinTape().Capabilities) if (w != "glyph-font") outs.Add(w);
            return outs;
        }
    }
    public Nome.RasterConcurrency Concurrency => Nome.RasterConcurrency.Serial;
    public Nome.IRasterSession Open() => new Session(this, Nome.RasterBackends.BuiltinTape().Open());
    sealed class Session : Nome.IRasterSession {
        readonly OutlineTape o; readonly Nome.IRasterSession inner;
        public Session(OutlineTape o, Nome.IRasterSession inner) { this.o = o; this.inner = inner; }
        public void Define(Nome.RasterResource r) => inner.Define(r);
        public void Render(Nome.RasterUnit u, byte[] dst) { System.Threading.Interlocked.Increment(ref o.renders); inner.Render(u, dst); }
        public void Dispose() => inner.Dispose();
    }
}
