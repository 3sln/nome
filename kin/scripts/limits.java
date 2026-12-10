// The JVM arm of the limits scenario. See `kin/scripts/limits`.
import nome.Resources;
import nome.Resources.Outcome;

public class Main {
    interface Body { void run(); }

    interface Call { Object run() throws Exception; }

    static void say(java.util.List<String> out, Call c) throws Exception {
        try {
            c.run();
            out.add("no-error");
        } catch (nome.NomeException x) {
            String w = x.kind() + ":" + x.name();
            if (x.kind().equals("internal") && x.getCause() != null) w += "+stack";
            out.add(w);
        }
    }

    /** One failure of each kind through the public API, then renders again
     *  on the engines that failed (D1484). */
    static String errors(String root) {
      try { return errorsThrowing(root); } catch (java.io.IOException x) { return "io: " + x; } catch (Exception x) { if (x instanceof RuntimeException r) throw r; return "checked: " + x; }
    }

    static String errorsThrowing(String root) throws Exception {
        var m = new nome.Medium(19200, 12800, 16000, 0, 0);
        var out = new java.util.ArrayList<String>();
        String doc = "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>";
        var e = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no").expander("x-bug", ctx -> {
            int[] none = new int[0];
            return new nome.Answer().withShadow("" + none[root.length()]);
        }));
        byte[] first = e.render(doc, m);
        var lim = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no").limit("nodes", 30));
        say(out, () -> lim.render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m));
        say(out, () -> new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "yes")).render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m));
        var t = new nome.TreeBuilder(true);
        int el = t.element("", "a");
        t.attr(el, "", "x", "1");
        say(out, () -> { t.attr(el, "", "x", "2"); return null; });
        say(out, () -> nome.Engine.newConfig().setting("duplex", "sideways"));
        var skip = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no").executor((n, job) -> { for (int i = 1; i < n; i++) job.accept(i); }));
        String images = java.nio.file.Files.readString(java.nio.file.Path.of(root, "errors-images.html"));
        say(out, () -> skip.render(images, m));
        say(out, () -> e.render("<x-bug></x-bug>", m));
        // D1494: the staged API without Resolve leaves an svg unprepared; emit says so by name.
        java.util.function.Function<Boolean, byte[]> staged = resolve -> {
            var d = e.expand("<!doctype html><html lang=\"en\"><title>Staged</title><svg width=\"8\" height=\"8\"><title>Box</title><rect width=\"8\" height=\"8\"/></svg></html>");
            if (resolve) d.resolve(e);
            return e.emit(e.project(d, m), d);
        };
        say(out, () -> staged.apply(false));
        // D1565: and a document whose only picture is a video poster.
        say(out, () -> { var d = e.expand("<!doctype html><html lang=\"en\"><title>Staged</title><video poster=\"p.png\"></video></html>"); return e.emit(e.project(d, m), d); });
        try { staged.apply(true); out.add("resolved"); } catch (nome.NomeException x) { out.add("not-resolved(" + x.getMessage() + ")"); }
        byte[] again = e.render(doc, m);
        lim.render("<p>a", m);
        out.add(java.util.Arrays.equals(first, again) ? "reused" : "not-reused");
        return String.join(" ", out);
    }

    /** D1495: engines on one thread each answer under their own limits and settings. */
    static String isolated() {
        var m = new nome.Medium(19200, 12800, 16000, 0, 0);
        String big = "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a";
        String untitled = "<!doctype html><html lang=\"en\"><p>untitled</p></html>";
        var out = new java.util.ArrayList<String>();
        int seenLimit = nome.Port.limitOf(nome.Limits.lkNodes()), seenSetting = nome.Port.settingOf(nome.Settings.skProfileUa());
        var first = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no"));
        var tight = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no").limit("nodes", 30));
        var after = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no"));
        out.add("first:" + word(() -> first.render(big, m)));
        out.add("tight:" + word(() -> tight.render(big, m)));
        out.add("after:" + word(() -> after.render(big, m)));
        out.add("before:" + word(() -> first.render(big, m)));
        out.add("tight2:" + word(() -> tight.render(big, m)));
        var ua = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "yes"));
        var no = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "no"));
        out.add("ua:" + word(() -> ua.render(untitled, m)));
        out.add("plain:" + word(() -> no.render(untitled, m)));
        var both = new nome.Engine(nome.Engine.newConfig().setting("pdf-ua", "yes").limit("nodes", 30));
        out.add("both:" + word(() -> both.render(untitled, m)));
        out.add(nome.Port.limitOf(nome.Limits.lkNodes()) == seenLimit && nome.Port.settingOf(nome.Settings.skProfileUa()) == seenSetting ? "thread:clean" : "thread:stale");
        return String.join(" ", out);
    }

    static String word(java.util.concurrent.Callable<Object> f) {
        try { f.call(); return "ok"; }
        catch (nome.NomeException x) { return x.kind() + ":" + x.name(); }
        catch (Exception x) { return "other(" + x + ")"; }
    }

    static String caught(Body b) {
        try {
            b.run();
            return "no breach";
        } catch (RuntimeException e) {
            return e.getMessage();
        }
    }

    /// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break`
    /// takes box-indexed arenas, and building a tree to reach them would drag
    /// `bt-build` into a bound that is about pages.
    static void pageDoc(nome.Port.Cells boxes, nome.Port.Cells kids,
                        nome.Port.Cells facts, nome.Port.Cells model) {
        for (int i = 0; i < 4; i++) {
            int count = i == 0 ? 3 : 0;
            int auto = i == 0 ? 1 : 0;
            int root = i == 0 ? 1 : 0;
            int size = i == 0 ? nome.Lu.luNone() : 3200;
            nome.Port.cellsPush(boxes, 0);
            nome.Port.cellsPush(boxes, 0);
            nome.Port.cellsPush(boxes, 0);
            nome.Port.cellsPush(boxes, 0);
            nome.Port.cellsPush(boxes, 0);
            nome.Port.cellsPush(boxes, count);
            nome.Port.cellsPush(boxes, -1);
            nome.Adjoin.afPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
            nome.Blocklayout.bmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
                nome.Lu.luNone());
        }
        nome.Port.cellsPush(kids, 1);
        nome.Port.cellsPush(kids, 2);
        nome.Port.cellsPush(kids, 3);
    }

    static nome.Port.Cells xNodes, xText, xState, xReg;
    static int xEl;

    /// The two-sibling document, both tags registered, the driver started and
    /// stepped once -- so the scenario has the first element with it already
    /// on the path.
    static void setup() {
        byte[] b = "<x-a></x-a><x-b></x-b>".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        xNodes = nome.Port.newCells();
        xText = nome.Port.newCells();
        int root = nome.Tree.build(b, xNodes, nome.Port.newCells(), xText,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells());
        xReg = nome.Port.newCells();
        byte[] a = "x-a".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        byte[] c = "x-b".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Registry.register(xReg, xText, a, 0, 3, 0, -1);
        nome.Registry.register(xReg, xText, c, 0, 3, 0, -1);
        xState = nome.Port.newCells();
        nome.Expand.xdInit(xState, root);
        xEl = nome.Expand.xdNext(xState, xReg, nome.Port.newCells(), xNodes, xText);
    }

    /// One expansion applied, declining every part -- a decline still counts.
    static void applyOne(int el) {
        nome.Expand.xdApply(xState, xNodes, nome.Port.newCells(), xText,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), el, 0,
            new byte[0], new byte[0], new byte[0]);
    }

    public static void main(String[] args) {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String msg;
        switch (args[0]) {
            case "catalog":
                msg=caught(()->{for(int k=0;k<nome.Limits.lkCount();k++)if(nome.Port.limitOf(k)!=nome.Limits.lkDefault(k))throw new RuntimeException("default mismatch "+k);});break;
            case "rounds":
                msg = caught(() -> nome.Fixpoint.settle(100));
                break;
            case "nodes":
                msg = caught(() -> {
                    nome.Port.Cells c = nome.Port.newCells();
                    for (int i = 0; i < 50; i++) nome.Dom.newNode(c, 1, 0, 0);
                });
                break;
            // AND THE PAGE LOOP IS WHAT COUNTS PAGES: `rd-break` asks for
            // another page while the token says the document is not finished.
            // It drove `pagespike` until D691 -- the P1.1 spike, which is not
            // the engine and never was.
            case "pages":
                msg = caught(() -> {
                    nome.Port.Cells boxes = nome.Port.newCells();
                    nome.Port.Cells kids = nome.Port.newCells();
                    nome.Port.Cells facts = nome.Port.newCells();
                    nome.Port.Cells model = nome.Port.newCells();
                    pageDoc(boxes, kids, facts, model);
                    nome.Round.rdBreak(nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), boxes, kids, facts, model,
                        nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), nome.Port.newCells(),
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
                msg = caught(() -> {
                    long carried = 0;
                    for (int i = 0; i < 2; i++) {
                        Resources r = new Resources("");
                        r.chargeFrom(carried);
                        r.resolver("test", u -> Outcome.found(new byte[6]));
                        r.get("test:" + i);
                        carried = r.charged();
                    }
                });
                break;
            case "bytes":
            case "resource":
                msg = caught(() -> {
                    Resources r = new Resources("");
                    r.resolver("test", u -> Outcome.found(new byte[100]));
                    r.get("test:big");
                });
                break;
            // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path
            // needs an expander that forces something OUTSIDE its own
            // subtree -- forcing inside it finds the ancestor already on the
            // path and answers a cycle.
            case "depth":
                msg = caught(() -> {
                    setup();
                    int sib = nome.Dom.nodeAt(xNodes, xEl, nome.Dom.nfNext());
                    nome.Expand.xdForce(xState, xReg, nome.Port.newCells(),
                        xNodes, xText, sib);
                });
                break;
            // D1478: the XHTML compiler's entity budget, a limit.
            case "entities":
                msg = caught(() -> nome.Engine.compilerFor("application/xhtml+xml")
                    .compile("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>".getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                break;
            case "expansions":
                msg = caught(() -> {
                    setup();
                    applyOne(xEl);
                    applyOne(nome.Expand.xdNext(xState, xReg,
                        nome.Port.newCells(), xNodes, xText));
                });
                break;
            // D1484: every kind of failure is a NomeException; nothing else
            // is caught here, so any other exception would end the program.
            case "isolated":
                msg = isolated();
                break;
            case "errors":
                msg = errors(args[1]);
                break;
            default:
                msg=caught(()->{
                 String src;try {src=java.nio.file.Files.readString(java.nio.file.Path.of(args[1],args[0]+".html"));}catch(java.io.IOException err){throw new RuntimeException(err);}
                 var c=nome.Engine.newConfig().setting("pdf-ua","no");c.resolver("file",nome.Resources.files(args[1],new String[]{}));
                 new nome.Engine(c).render(src,new nome.Medium(19200,12800,16000,0,0));
                });
        }
        System.out.println(msg);
    }
}
