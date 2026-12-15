// The JVM arm of the limits scenario. See `kin/scripts/limits`.
package com._3sln.nome;
import com._3sln.nome.Resources;
import com._3sln.nome.Resources.Outcome;

public class Main {
    interface Body { void run(); }

    interface Call { Object run() throws Exception; }

    static void say(java.util.List<String> out, Call c) throws Exception {
        try {
            c.run();
            out.add("no-error");
        } catch (NomeException x) {
            String w = x.kind() + ":" + x.name();
            if (x.kind().equals("internal") && x.getCause() != null) w += "+stack";
            out.add(w);
        }
    }

    /** BG1a (D1623): see the Go arm's `sinkDoc`. */
    static String sinkDoc(boolean title) {
        StringBuilder b = new StringBuilder("<!doctype html><html lang=\"en\">");
        if (title) b.append("<title>Sink</title>");
        for (int i = 0; i < 80; i++) {
            b.append("<h1 id=\"p").append(i).append("\" style=\"break-before: page\">Page ").append(i)
             .append("</h1><p><a href=\"#p").append((i + 1) % 80).append("\">next</a> ");
            for (int j = 0; j < 40; j++) b.append("word").append(i).append('-').append(j).append(' ');
            b.append("</p>");
        }
        return b.append("</html>").toString();
    }

    static final class CountingSpill implements Spill {
        final java.io.ByteArrayOutputStream b = new java.io.ByteArrayOutputStream();
        final boolean fail; int writes, reads;
        CountingSpill(boolean fail) { this.fail = fail; }
        public void write(byte[] x, int off, int len) throws java.io.IOException {
            if (fail) throw new java.io.IOException("spill device gone");
            writes++; b.write(x, off, len);
        }
        public void readAt(long at, byte[] x, int off, int len) {
            reads++; System.arraycopy(b.toByteArray(), (int) at, x, off, len);
        }
    }

    static String sinkWord(Body body) {
        try { body.run(); return "no-error"; } catch (NomeException x) { return x.kind() + ":" + x.name(); }
    }

    /** BG1a (D1623): see the Go arm's `sinkScenario`; the same words. */
    static String sink() {
        var m = new Medium(19200, 12800, 16000, 0, 0);
        var out = new java.util.ArrayList<String>();
        var plain = new Engine(Engine.newConfig().setting("pdf-ua", "no"));
        java.util.function.BiFunction<String, Engine, byte[]> same = (label, e) -> {
            String src = sinkDoc(label.equals("same-held"));
            byte[] want = e.render(src, m);
            var got = new java.io.ByteArrayOutputStream();
            int[] n = {0};
            e.renderTo(src, m, new java.io.OutputStream() {
                @Override public void write(int x) { n[0]++; got.write(x); }
                @Override public void write(byte[] x, int off, int len) { n[0]++; got.write(x, off, len); }
            });
            if (java.util.Arrays.equals(want, got.toByteArray()) && want.length > 65536 && (n[0] > 1) == label.equals("same")) out.add(label);
            else out.add(label + "-differs(" + want.length + " " + got.size() + " " + n[0] + ")");
            return want;
        };
        byte[] first = same.apply("same", plain);
        same.apply("same-held", new Engine(Engine.newConfig().setting("pdf-ua", "yes")));
        out.add(sinkWord(() -> plain.renderTo(sinkDoc(false), m, new java.io.OutputStream() {
            int left = 1000;
            @Override public void write(int x) throws java.io.IOException { write(new byte[] {(byte) x}, 0, 1); }
            @Override public void write(byte[] x, int off, int len) throws java.io.IOException {
                if (len > left) throw new java.io.IOException("disk full");
                left -= len;
            }
        })));
        // D1630: only an imposed job's page streams wait in the spill.
        byte[] twoUpFirst = new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("n-up", "2")).render(sinkDoc(false), m);
        var failing = new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("n-up", "2").spill(() -> new CountingSpill(true)));
        out.add(sinkWord(() -> failing.render(sinkDoc(false), m)));
        var mine = new CountingSpill(false);
        var spilled = new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("n-up", "2").spill(() -> mine));
        byte[] got = spilled.render(sinkDoc(false), m);
        out.add(java.util.Arrays.equals(got, twoUpFirst) && mine.writes >= 2 && mine.reads >= 80 ? "spilled"
                : "not-spilled(" + mine.writes + " " + mine.reads + ")");
        out.add(java.util.Arrays.equals(plain.render(sinkDoc(false), m), first) ? "reused" : "not-reused");
        return String.join(" ", out);
    }

    /** One failure of each kind through the public API, then renders again
     *  on the engines that failed (D1484). */
    static String errors(String root) {
      try { return errorsThrowing(root); } catch (java.io.IOException x) { return "io: " + x; } catch (Exception x) { if (x instanceof RuntimeException r) throw r; return "checked: " + x; }
    }

    static String errorsThrowing(String root) throws Exception {
        var m = new Medium(19200, 12800, 16000, 0, 0);
        var out = new java.util.ArrayList<String>();
        String doc = "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>";
        var e = new Engine(Engine.newConfig().setting("pdf-ua", "no").expander("x-bug", ctx -> {
            int[] none = new int[0];
            return new Answer().withShadow("" + none[root.length()]);
        }));
        byte[] first = e.render(doc, m);
        var lim = new Engine(Engine.newConfig().setting("pdf-ua", "no").limit("nodes", 30));
        say(out, () -> lim.render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m));
        say(out, () -> new Engine(Engine.newConfig().setting("pdf-ua", "yes")).render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m));
        var t = new TreeBuilder(true);
        int el = t.element("", "a");
        t.attr(el, "", "x", "1");
        say(out, () -> { t.attr(el, "", "x", "2"); return null; });
        say(out, () -> Engine.newConfig().setting("duplex", "sideways"));
        var skip = new Engine(Engine.newConfig().setting("pdf-ua", "no").executor((n, job) -> { for (int i = 1; i < n; i++) job.accept(i); }));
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
        try { staged.apply(true); out.add("resolved"); } catch (NomeException x) { out.add("not-resolved(" + x.getMessage() + ")"); }
        byte[] again = e.render(doc, m);
        lim.render("<p>a", m);
        out.add(java.util.Arrays.equals(first, again) ? "reused" : "not-reused");
        return String.join(" ", out);
    }

    /** D1495: engines on one thread each answer under their own limits and settings. */
    static String isolated() {
        var m = new Medium(19200, 12800, 16000, 0, 0);
        String big = "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a";
        String untitled = "<!doctype html><html lang=\"en\"><p>untitled</p></html>";
        var out = new java.util.ArrayList<String>();
        int seenLimit = Port.limitOf(Limits.lkNodes()), seenSetting = Port.settingOf(Settings.skProfileUa());
        var first = new Engine(Engine.newConfig().setting("pdf-ua", "no"));
        var tight = new Engine(Engine.newConfig().setting("pdf-ua", "no").limit("nodes", 30));
        var after = new Engine(Engine.newConfig().setting("pdf-ua", "no"));
        out.add("first:" + word(() -> first.render(big, m)));
        out.add("tight:" + word(() -> tight.render(big, m)));
        out.add("after:" + word(() -> after.render(big, m)));
        out.add("before:" + word(() -> first.render(big, m)));
        out.add("tight2:" + word(() -> tight.render(big, m)));
        var ua = new Engine(Engine.newConfig().setting("pdf-ua", "yes"));
        var no = new Engine(Engine.newConfig().setting("pdf-ua", "no"));
        out.add("ua:" + word(() -> ua.render(untitled, m)));
        out.add("plain:" + word(() -> no.render(untitled, m)));
        var both = new Engine(Engine.newConfig().setting("pdf-ua", "yes").limit("nodes", 30));
        out.add("both:" + word(() -> both.render(untitled, m)));
        out.add(Port.limitOf(Limits.lkNodes()) == seenLimit && Port.settingOf(Settings.skProfileUa()) == seenSetting ? "thread:clean" : "thread:stale");
        return String.join(" ", out);
    }

    static String word(java.util.concurrent.Callable<Object> f) {
        try { f.call(); return "ok"; }
        catch (NomeException x) { return x.kind() + ":" + x.name(); }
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
    static void pageDoc(Port.Cells boxes, Port.Cells kids,
                        Port.Cells facts, Port.Cells model) {
        for (int i = 0; i < 4; i++) {
            int count = i == 0 ? 3 : 0;
            int auto = i == 0 ? 1 : 0;
            int root = i == 0 ? 1 : 0;
            int size = i == 0 ? Lu.luNone() : 3200;
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, count);
            Port.cellsPush(boxes, -1);
            Port.cellsPush(boxes, 0);
            Port.cellsPush(boxes, 0);
            Adjoin.afPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
            Blocklayout.bmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
                Lu.luNone());
        }
        Port.cellsPush(kids, 1);
        Port.cellsPush(kids, 2);
        Port.cellsPush(kids, 3);
    }

    static Port.Cells xNodes, xText, xState, xReg;
    static int xEl;

    /// The two-sibling document, both tags registered, the driver started and
    /// stepped once -- so the scenario has the first element with it already
    /// on the path.
    static void setup() {
        byte[] b = "<x-a></x-a><x-b></x-b>".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        xNodes = Port.newCells();
        xText = Port.newCells();
        int root = Tree.build(b, xNodes, Port.newCells(), xText,
            Port.newCells(), Port.newCells(), Port.newCells(),
            Port.newCells());
        xReg = Port.newCells();
        byte[] a = "x-a".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        byte[] c = "x-b".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        Registry.register(xReg, xText, a, 0, 3, 0, -1);
        Registry.register(xReg, xText, c, 0, 3, 0, -1);
        xState = Port.newCells();
        Expand.xdInit(xState, root);
        xEl = Expand.xdNext(xState, xReg, Port.newCells(), xNodes, xText);
    }

    /// One expansion applied, declining every part -- a decline still counts.
    static void applyOne(int el) {
        Expand.xdApply(xState, xNodes, Port.newCells(), xText,
            Port.newCells(), Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells(), el, 0,
            new byte[0], new byte[0], new byte[0]);
    }

    public static void main(String[] args) {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String msg;
        switch (args[0]) {
            case "catalog":
                msg=caught(()->{for(int k=0;k<Limits.lkCount();k++)if(Port.limitOf(k)!=Limits.lkDefault(k))throw new RuntimeException("default mismatch "+k);});break;
            case "rounds":
                msg = caught(() -> Fixpoint.settle(100));
                break;
            case "nodes":
                msg = caught(() -> {
                    Port.Cells c = Port.newCells();
                    for (int i = 0; i < 50; i++) Dom.newNode(c, 1, 0, 0);
                });
                break;
            // AND THE PAGE LOOP IS WHAT COUNTS PAGES: `rd-break` asks for
            // another page while the token says the document is not finished.
            // It drove `pagespike` until D691 -- the P1.1 spike, which is not
            // the engine and never was.
            case "pages":
                msg = caught(() -> {
                    Port.Cells boxes = Port.newCells();
                    Port.Cells kids = Port.newCells();
                    Port.Cells facts = Port.newCells();
                    Port.Cells model = Port.newCells();
                    pageDoc(boxes, kids, facts, model);
                    Round.rdBreak(Port.newCells(),
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), boxes, kids, facts, model,
                        Port.newCells(), Port.newCells(),
                        Port.newCells(), Port.newCells(),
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
                    int sib = Dom.nodeAt(xNodes, xEl, Dom.nfNext());
                    Expand.xdForce(xState, xReg, Port.newCells(),
                        xNodes, xText, sib);
                });
                break;
            // D1478: the XHTML compiler's entity budget, a limit.
            case "entities":
                msg = caught(() -> Engine.compilerFor("application/xhtml+xml")
                    .compile("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>".getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                break;
            case "expansions":
                msg = caught(() -> {
                    setup();
                    applyOne(xEl);
                    applyOne(Expand.xdNext(xState, xReg,
                        Port.newCells(), xNodes, xText));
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
            case "sink":
                msg = sink();
                break;
            default:
                msg=caught(()->{
                 String src;try {src=java.nio.file.Files.readString(java.nio.file.Path.of(args[1],args[0]+".html"));}catch(java.io.IOException err){throw new RuntimeException(err);}
                 var c=Engine.newConfig().setting("pdf-ua","no");c.resolver("file",Resources.files(args[1],new String[]{}));
                 new Engine(c).render(src,new Medium(19200,12800,16000,0,0));
                });
        }
        System.out.println(msg);
    }
}
