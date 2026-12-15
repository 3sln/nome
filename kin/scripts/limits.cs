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
    default:
        msg=Caught(()=>{
         string root=System.Environment.GetCommandLineArgs()[2];string src=System.IO.File.ReadAllText(System.IO.Path.Combine(root,which+".html"));
         var c=Nome.Engine.NewConfig().Setting("pdf-ua","no");c.Resolver("file",Nome.Resources.Files(root,new string[]{}));
         new Nome.Engine(c).Render(src,new Nome.Medium(19200,12800,16000,0,0));
        });
        break;
}
System.Console.WriteLine(msg);

// BG1a (D1623): a memory stream that counts the writes it took.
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
