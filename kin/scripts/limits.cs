// The CLR arm of the limits scenario. See `kin/scripts/limits`.
using nome;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
static void Say(System.Collections.Generic.List<string> output, System.Func<object> f) {
    try {
        f();
        output.Add("no-error");
    } catch (nome.NomeException x) {
        string w = x.Kind + ":" + x.Name;
        if (x.Kind == "internal" && x.InnerException != null) w += "+stack";
        output.Add(w);
    }
}

// One failure of each kind through the public API, then renders again on the
// engines that failed (D1484).
static string Errors(string root) {
    var m = new nome.Medium(19200, 12800, 16000, 0, 0);
    var output = new System.Collections.Generic.List<string>();
    string doc = "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>";
    var e = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no").Expander("x-bug", ctx => {
        var none = new int[0];
        return new nome.Answer().WithShadow("" + none[root.Length]);
    }));
    byte[] first = e.Render(doc, m);
    var lim = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no").Limit("nodes", 30));
    Say(output, () => lim.Render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m));
    Say(output, () => new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "yes")).Render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m));
    var t = new nome.TreeBuilder(true);
    int el = t.Element("", "a");
    t.Attr(el, "", "x", "1");
    Say(output, () => { t.Attr(el, "", "x", "2"); return null; });
    Say(output, () => nome.Engine.NewConfig().Setting("duplex", "sideways"));
    var skip = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no").Executor((n, job) => { for (int i = 1; i < n; i++) job(i); }));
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
    try { staged(true); output.Add("resolved"); } catch (nome.NomeException x) { output.Add("not-resolved(" + x.Message + ")"); }
    byte[] again = e.Render(doc, m);
    lim.Render("<p>a", m);
    output.Add(System.Linq.Enumerable.SequenceEqual(first, again) ? "reused" : "not-reused");
    return string.Join(" ", output);
}

// D1495: engines on one thread each answer under their own limits and settings.
static string Isolated() {
    var m = new nome.Medium(19200, 12800, 16000, 0, 0);
    string big = "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a";
    string untitled = "<!doctype html><html lang=\"en\"><p>untitled</p></html>";
    var output = new System.Collections.Generic.List<string>();
    System.Func<System.Func<object>, string> word = f => {
        try { f(); return "ok"; }
        catch (nome.NomeException x) { return x.Kind + ":" + x.Name; }
    };
    int seenLimit = nome.Port.LimitOf(nome.Limits.LkNodes()), seenSetting = nome.Port.SettingOf(nome.Settings.SkProfileUa());
    var first = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    var tight = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no").Limit("nodes", 30));
    var after = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    output.Add("first:" + word(() => first.Render(big, m)));
    output.Add("tight:" + word(() => tight.Render(big, m)));
    output.Add("after:" + word(() => after.Render(big, m)));
    output.Add("before:" + word(() => first.Render(big, m)));
    output.Add("tight2:" + word(() => tight.Render(big, m)));
    var ua = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "yes"));
    var no = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "no"));
    output.Add("ua:" + word(() => ua.Render(untitled, m)));
    output.Add("plain:" + word(() => no.Render(untitled, m)));
    var both = new nome.Engine(nome.Engine.NewConfig().Setting("pdf-ua", "yes").Limit("nodes", 30));
    output.Add("both:" + word(() => both.Render(untitled, m)));
    output.Add(nome.Port.LimitOf(nome.Limits.LkNodes()) == seenLimit && nome.Port.SettingOf(nome.Settings.SkProfileUa()) == seenSetting ? "thread:clean" : "thread:stale");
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
void PageDoc(nome.Port.Cells boxes, nome.Port.Cells kids,
             nome.Port.Cells facts, nome.Port.Cells model) {
    for (int i = 0; i < 4; i++) {
        int count = i == 0 ? 3 : 0;
        int auto = i == 0 ? 1 : 0;
        int root = i == 0 ? 1 : 0;
        int size = i == 0 ? nome.Lu.LuNone() : 3200;
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, count);
        nome.Port.CellsPush(boxes, -1);
        nome.Adjoin.AfPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
        nome.Blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
            nome.Lu.LuNone());
    }
    nome.Port.CellsPush(kids, 1);
    nome.Port.CellsPush(kids, 2);
    nome.Port.CellsPush(kids, 3);
}

nome.Port.Cells xNodes = null, xText = null, xState = null, xReg = null;
int xEl = 0;

// The two-sibling document, both tags registered, the driver started and
// stepped once -- so the scenario has the first element with it already on
// the path.
void Setup() {
    byte[] b = System.Text.Encoding.UTF8.GetBytes("<x-a></x-a><x-b></x-b>");
    xNodes = nome.Port.NewCells();
    xText = nome.Port.NewCells();
    int root = nome.Tree.Build(b, xNodes, nome.Port.NewCells(), xText,
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells());
    xReg = nome.Port.NewCells();
    nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-a"), 0, 3, 0, -1);
    nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-b"), 0, 3, 0, -1);
    xState = nome.Port.NewCells();
    nome.Expand.XdInit(xState, root);
    xEl = nome.Expand.XdNext(xState, xReg, nome.Port.NewCells(), xNodes, xText);
}

// One expansion applied, declining every part -- a decline still counts.
void ApplyOne(int el) {
    nome.Expand.XdApply(xState, xNodes, nome.Port.NewCells(), xText,
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), el, 0,
        new byte[0], new byte[0], new byte[0]);
}

var which = System.Environment.GetCommandLineArgs()[1];
string msg;
switch (which) {
    case "catalog":
        msg=Caught(()=>{for(int k=0;k<nome.Limits.LkCount();k++)if(nome.Port.LimitOf(k)!=nome.Limits.LkDefault(k))throw new System.Exception("default mismatch "+k);});break;
    case "rounds":
        msg = Caught(() => nome.Fixpoint.Settle(100));
        break;
    case "nodes":
        msg = Caught(() => {
            var c = nome.Port.NewCells();
            for (int i = 0; i < 50; i++) nome.Dom.NewNode(c, 1, 0, 0);
        });
        break;
    // AND THE PAGE LOOP IS WHAT COUNTS PAGES: `rd-break` asks for another
    // page while the token says the document is not finished. It drove
    // `pagespike` until D691 -- the P1.1 spike, which is not the engine and
    // never was.
    case "pages":
        msg = Caught(() => {
            nome.Port.Cells boxes = nome.Port.NewCells();
            nome.Port.Cells kids = nome.Port.NewCells();
            nome.Port.Cells facts = nome.Port.NewCells();
            nome.Port.Cells model = nome.Port.NewCells();
            PageDoc(boxes, kids, facts, model);
            nome.Round.RdBreak(nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                boxes, kids, facts, model, nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(),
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
            int sib = nome.Dom.NodeAt(xNodes, xEl, nome.Dom.NfNext());
            nome.Expand.XdForce(xState, xReg, nome.Port.NewCells(), xNodes,
                xText, sib);
        });
        break;
    // D1478: the XHTML compiler's entity budget, a limit.
    case "entities":
        msg = Caught(() => { nome.Engine.CompilerFor("application/xhtml+xml")
            .Compile(System.Text.Encoding.UTF8.GetBytes("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>")); });
        break;
    case "expansions":
        msg = Caught(() => {
            Setup();
            ApplyOne(xEl);
            ApplyOne(nome.Expand.XdNext(xState, xReg, nome.Port.NewCells(),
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
    default:
        msg=Caught(()=>{
         string root=System.Environment.GetCommandLineArgs()[2];string src=System.IO.File.ReadAllText(System.IO.Path.Combine(root,which+".html"));
         var c=nome.Engine.NewConfig().Setting("pdf-ua","no");c.Resolver("file",nome.Resources.Files(root,new string[]{}));
         new nome.Engine(c).Render(src,new nome.Medium(19200,12800,16000,0,0));
        });
        break;
}
System.Console.WriteLine(msg);
