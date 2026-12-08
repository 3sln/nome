// `render-java`, the Java arm of `--stage=render` (D953): the document
// expanded, resolved through a filesystem root, projected on one fixed medium
// and emitted, printed as the PDF's length and bytes -- the question
// `driver.go`, `driver.rs` and `driver.cs` answer, asked of the fourth host.
// It answers `--stage=bundle` as well (D954) and nothing else, which is why
// it is not `driver-java`: `bb
// driverrows` would ask a `driver-java` for `--stage=rows`.
import java.nio.file.Files;
import java.nio.file.Path;

public class Render {
    // A FILE'S BYTES AS UTF-8, a leading byte order mark kept for kin's
    // `bom-skip` and an invalid byte U+FFFD, as every driver reads it (B22):
    // `Files.readString` refused bytes that are not UTF-8.
    static String source(String file) throws java.io.IOException {
        return new String(Files.readAllBytes(Path.of(file)), java.nio.charset.StandardCharsets.UTF_8);
    }
    // THE EXECUTOR UNDER STRESS (PP0, D1472): `--stage=stress` renders the
    // document twelve times AT ONCE, each on an engine of its own with one of four
    // executors (serial, the stock pool at 2, 3 and 8 workers) and one of two n-up
    // settings, twice each, and every PDF must be its settings' serial bytes. The
    // two references must differ, or a crossed setting would not show.
    static nome.Engine stressEngine(String base, String root, int threads, String up) {
        nome.Engine.Config cfg = nome.Engine.newConfig();
        cfg.baseURL = base;
        cfg.setting("imposition", "cut").setting("n-up", up);
        int colon = base.indexOf(':');
        cfg.resolver(colon < 0 ? "" : base.substring(0, colon), u -> {
            if (!u.startsWith(base)) return nome.Resources.Outcome.absent();
            String rel = u.substring(base.length());
            if (rel.isEmpty() || rel.contains("..")) return nome.Resources.Outcome.absent();
            Path p = Path.of(root, rel.split("/"));
            try {
                return Files.isRegularFile(p) ? nome.Resources.Outcome.found(Files.readAllBytes(p)) : nome.Resources.Outcome.absent();
            } catch (java.io.IOException e) {
                return nome.Resources.Outcome.absent();
            }
        });
        if (threads > 1) cfg.executor(nome.Executor.workers(threads));
        return new nome.Engine(cfg);
    }

    static void stress(String html, String base, String root) throws Exception {
        nome.Medium medium = new nome.Medium(40800, 52800, 52800, nome.Wm.wmHorizontalTb(), nome.Wm.wmLtr());
        byte[] one = stressEngine(base, root, 0, "1").render(html, medium);
        byte[] two = stressEngine(base, root, 0, "2").render(html, medium);
        if (java.util.Arrays.equals(one, two)) throw new IllegalStateException("stress: n-up 1 and 2 print the same bytes, so a crossed setting would not show");
        final int renders = 12;
        String[] fails = new String[renders];
        Thread[] ts = new Thread[renders];
        for (int j = 0; j < renders; j++) {
            final int k = j;
            ts[j] = new Thread(() -> {
                int threads = new int[]{0, 2, 3, 8}[k % 4];
                String up = new String[]{"1", "2"}[k / 4 % 2];
                try {
                    nome.Engine e = stressEngine(base, root, threads, up);
                    for (int r = 0; r < 2; r++)
                        if (!java.util.Arrays.equals(e.render(html, medium), up.equals("1") ? one : two)) {
                            fails[k] = "render " + k + " (threads " + threads + ", n-up " + up + ") changed bytes";
                            return;
                        }
                } catch (Throwable err) {
                    fails[k] = "render " + k + " (threads " + threads + ", n-up " + up + "): " + err;
                }
            });
            ts[j].start();
        }
        for (Thread t : ts) t.join();
        for (String f : fails) if (f != null) throw new IllegalStateException("stress: " + f);
        System.out.println("stress ok: " + renders + " renders at once, serial and 2/3/8 workers, n-up 1 and 2, each its settings' serial bytes");
    }

    public static void main(String[] argv) throws Exception {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String base = "", root = "", file = "", stage = "";
        for (String a : argv) {
            if (a.startsWith("--stage=")) stage = a.substring(8);
            else if (a.startsWith("--base=")) base = a.substring(7);
            else if (a.startsWith("--root=")) root = a.substring(7);
            else if (!a.startsWith("--")) file = a;
            else { System.err.println("render: unknown argument " + a); System.exit(2); }
        }
        if (stage.equals("vector")) {
            nome.Port.Cells output = nome.Port.newCells();
            if (nome.Vectorref.vrPdf(Files.readAllBytes(Path.of(file)), output) != 1) throw new IllegalArgumentException("vector fixture refused");
            StringBuilder text = new StringBuilder();
            text.append(nome.Port.cellsLen(output));
            for (int i=0; i<nome.Port.cellsLen(output); i++) text.append(' ').append(nome.Port.cellsAt(output,i));
            System.out.print(text);
            return;
        }
        if (stage.equals("stress")) {
            stress(source(file), base, root);
            return;
        }
        if (!stage.equals("render") && !stage.equals("bundle")) {
            System.err.println("render: this arm has only --stage=render, --stage=bundle and --stage=stress");
            System.exit(2);
        }
        final String b = base, r = root;
        nome.Engine.Config cfg = nome.Engine.newConfig();
        cfg.baseURL = base;
        // NOME_THREADS=N (PP0, D1472): see the Go driver.
        String threads = System.getenv("NOME_THREADS");
        if (threads != null && threads.matches("[0-9]+") && Integer.parseInt(threads) > 1)
            cfg.executor(nome.Executor.workers(Integer.parseInt(threads)));
        // NOME_FIXED_ENTROPY=seed (D1415): see the Go driver.
        String fixedSeed = System.getenv("NOME_FIXED_ENTROPY");
        if (fixedSeed != null) cfg.fixedEntropy(Long.parseLong(fixedSeed));
        // NOME_JOB_SETTINGS=name=value;... and NOME_OUTPUT_INTENT=path (D1377).
        String jobSettings = System.getenv("NOME_JOB_SETTINGS");
        if (jobSettings != null) {
            for (String spec : jobSettings.split(";")) {
                int eq = spec.indexOf('=');
                if (eq > 0) cfg.setting(spec.substring(0, eq), spec.substring(eq + 1));
            }
        }
        String intentPath = System.getenv("NOME_OUTPUT_INTENT");
        if (intentPath != null && !intentPath.isEmpty()) cfg.outputIntent(Files.readAllBytes(Path.of(intentPath)));
        // NOME_FONT_PACKS=name=path;name=path registers optional font packs (B9).
        String specs = System.getenv("NOME_FONT_PACKS");
        if (specs != null) {
            for (String spec : specs.split(";")) {
                int eq = spec.indexOf('=');
                if (eq > 0) cfg.fontPack(spec.substring(0, eq), Files.readAllBytes(Path.of(spec.substring(eq + 1))));
            }
        }
        // NOME_PACKS=path;... registers resource packs (B15).
        String packPaths = System.getenv("NOME_PACKS");
        if (packPaths != null) {
            for (String path : packPaths.split(";")) {
                if (!path.isEmpty()) cfg.pack(Files.readAllBytes(Path.of(path)));
            }
        }
        // NOME_HYPHENATION=tag=format:path;... registers hyphenation dictionaries (B15).
        String dictionaries = System.getenv("NOME_HYPHENATION");
        if (dictionaries != null) {
            for (String spec : dictionaries.split(";")) {
                int eq = spec.indexOf('='), colon = spec.indexOf(':');
                if (eq > 0 && colon > eq) cfg.hyphenation(spec.substring(0, eq), spec.substring(eq + 1, colon),
                    Files.readAllBytes(Path.of(spec.substring(colon + 1))));
            }
        }
        // NOME_PACK_* (D1462): pack requests, the Go driver's knobs.
        java.util.List<String> packLog = new java.util.ArrayList<>();
        nome.Packs packs = packsFromEnv(packLog);
        if (packs != null) cfg.packs(packs);
        int colon = base.indexOf(':');
        cfg.resolver(colon < 0 ? "" : base.substring(0, colon), u -> {
            if (!u.startsWith(b)) return nome.Resources.Outcome.absent();
            String rel = u.substring(b.length());
            if (rel.isEmpty() || rel.contains("..")) return nome.Resources.Outcome.absent();
            if ("1".equals(System.getenv("NOME_SVG_HTTP"))) {
                try {
                    Process reply=new ProcessBuilder("curl","--silent","--fail","--max-time","10","--",u).redirectError(ProcessBuilder.Redirect.INHERIT).start();
                    byte[] body=reply.getInputStream().readAllBytes();
                    return reply.waitFor()==0?nome.Resources.Outcome.found(body):nome.Resources.Outcome.absent();
                } catch (Exception ex) {return nome.Resources.Outcome.absent();}
            }
            Path p = Path.of(r, rel.split("/"));
            if (!Files.isRegularFile(p)) return nome.Resources.Outcome.absent();
            try {
                return nome.Resources.Outcome.found(Files.readAllBytes(p));
            } catch (java.io.IOException e) {
                return nome.Resources.Outcome.absent();
            }
        });
        nome.Engine eng = new nome.Engine(cfg);
        // AND THE BUNDLE (D954): the resolved `Document` marshalled, which is
        // `driver.go`'s `--stage=bundle` asked of the Java host.
        if (stage.equals("bundle")) {
            nome.Document d = "1".equals(System.getenv("NOME_DRIVER_TREE")) ? eng.expandTree(replayTree(source(file))) : eng.expand(source(file));
            if (!root.isEmpty()) d.resolve(eng);
            System.out.print(d.marshal());
            return;
        }
        String html=source(file);
        nome.Medium medium=new nome.Medium(40800,52800,52800,nome.Wm.wmHorizontalTb(),nome.Wm.wmLtr());
        byte[] pdf;
        // NOME_DRIVER_HISTORY=<file> (D1506): that document rendered first on
        // this engine and the input resolved twice; driver.go has the rest.
        String history = System.getenv("NOME_DRIVER_HISTORY");
        if (history != null && !history.isEmpty()) {
            eng.render(source(history), medium);
            nome.Document hd = eng.expand(html);
            hd.resolve(eng);
            hd.resolve(eng);
            pdf = eng.emit(eng.project(hd, medium), hd);
        } else if ("1".equals(System.getenv("NOME_DRIVER_TREE"))) {
            nome.Document td = eng.expandTree(replayTree(html));
            td.resolve(eng);
            pdf = eng.emit(eng.project(td, medium), td);
        } else {
            try {
                pdf=eng.render(html,medium);
            } catch (RuntimeException e) {
                // D1488: a refused render still leaves its pack log.
                if (packs != null) {
                    for (String n : packs.takeNotes()) packLog.add("note " + n);
                    packLog.add("summary " + packs.summary());
                    packLog.add("json " + packs.statusJson());
                    String logPath = System.getenv("NOME_PACK_LOG");
                    if (logPath != null && !logPath.isEmpty())
                        Files.write(Path.of(logPath), (String.join("\n", packLog) + "\n").getBytes(java.nio.charset.StandardCharsets.UTF_8));
                }
                throw e;
            }
        }
        if (packs != null) {
            for (String n : packs.takeNotes()) packLog.add("note " + n);
            // D1483: what the render's requests came to (`bb packs` reads these two).
            packLog.add("summary " + packs.summary());
            packLog.add("json " + packs.statusJson());
            String logPath = System.getenv("NOME_PACK_LOG");
            if (logPath != null && !logPath.isEmpty())
                Files.write(Path.of(logPath), (String.join("\n", packLog) + "\n").getBytes(java.nio.charset.StandardCharsets.UTF_8));
        }
        if ("1".equals(System.getenv("NOME_SVG_CACHE_TEST"))) {
            if (!java.util.Arrays.equals(pdf,eng.render(html,medium))) throw new IllegalStateException("warm SVG cache changed PDF");
            eng.render(html+"<svg width='8' height='8'><rect width='8' height='8' fill='red'/></svg>",medium);
            if (!java.util.Arrays.equals(pdf,eng.render(html,medium))) throw new IllegalStateException("reordered SVG documents changed PDF");
        }
        // STREAMED (D1230): the decimal text of a 44 MB PDF is 153 MB, and
        // a StringBuilder, its String and the PrintStream's encoding of it
        // were three copies at the end of a long render.
        java.io.OutputStream o = new java.io.BufferedOutputStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), 1 << 16);
        o.write(Integer.toString(pdf.length).getBytes(java.nio.charset.StandardCharsets.US_ASCII));
        for (byte c : pdf) {
            int v = c & 0xff;
            o.write(' ');
            if (v >= 100) o.write('0' + v / 100);
            if (v >= 10) o.write('0' + v / 10 % 10);
            o.write('0' + v % 10);
        }
        o.flush();
    }

    /** D1462's knobs (see the Go driver), or null. */
    static nome.Packs packsFromEnv(java.util.List<String> log) throws Exception {
        String m = System.getenv("NOME_PACK_MODE");
        int mode = "never".equals(m) ? nome.Packs.NEVER : "cache".equals(m) ? nome.Packs.CACHE : "auto".equals(m) ? nome.Packs.AUTO : 0;
        if (mode == 0) return null;
        String cache = System.getenv("NOME_PACK_CACHE");
        nome.Packs p = new nome.Packs().mode(mode).fetcher(nome.Packs.httpFetcher())
            .cacheDir(cache == null || cache.isEmpty() ? null : Path.of(cache))
            .required("1".equals(System.getenv("NOME_PACK_REQUIRED")));
        String limit = System.getenv("NOME_PACK_CACHE_LIMIT");
        if (limit != null && !limit.isEmpty()) p.cacheLimit(Long.parseLong(limit));
        String mirrors = System.getenv("NOME_PACK_MIRRORS");
        if (mirrors != null && !mirrors.isEmpty()) p.mirrors(java.util.Arrays.asList(mirrors.split(",")), true);
        String cat = System.getenv("NOME_PACK_CATALOGUE");
        if (cat != null && !cat.isEmpty()) p.catalogue(Files.readAllBytes(Path.of(cat)));
        String hook = System.getenv("NOME_PACK_HOOK");
        if (hook != null && !hook.isEmpty() && !hook.equals("none")) {
            p.onPackNeeded(r -> {
                log.add("hook " + r.pack + " " + r.kind + " " + r.tag + " " + r.want + " " + r.bytes + " " + r.licence + " " + r.redistributable + " " + r.urls.size());
                if (hook.equals("fetch")) return nome.Packs.PackDecision.fetch();
                if (hook.equals("decline")) return nome.Packs.PackDecision.decline();
                if (hook.startsWith("provide:")) {
                    try { return nome.Packs.PackDecision.provide(Files.readAllBytes(Path.of(hook.substring(8), r.sha256))); }
                    catch (java.io.IOException e) { return nome.Packs.PackDecision.provide(new byte[0]); }
                }
                if (hook.startsWith("source:")) {
                    // D1488: the same file as a PackSource over a channel.
                    try { return nome.Packs.PackDecision.provide(nome.Packs.PackSource.of(Files.newByteChannel(Path.of(hook.substring(7), r.sha256)))); }
                    catch (java.io.IOException e) { return nome.Packs.PackDecision.provide(nome.Packs.PackSource.of(new byte[0])); }
                }
                return nome.Packs.PackDecision.defer();
            });
        }
        p.onPackStatus(s -> log.add("status " + s.pack + " " + nome.Packs.stateName(s.state) + " " + s.source));
        p.onPackEvent(e -> {
            if (e.kind != nome.Packs.PROGRESS) log.add("event " + e.kind + " " + e.pack + " " + e.mirror);
            return false;
        });
        return p;
    }

    // A THIRD-PARTY FRONT END (D1467): driver.go's `replayTree` has the rest.
    static nome.TreeBuilder replayTree(String html) {
        nome.Port.Cells nodes = nome.Port.newCells(), attrs = nome.Port.newCells(), text = nome.Port.newCells();
        int doc = nome.Tree.build(html.getBytes(java.nio.charset.StandardCharsets.UTF_8), nodes, attrs, text,
                                  nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells());
        nome.TreeBuilder t = new nome.TreeBuilder(false);
        replayWalk(nodes, attrs, text, t, doc, t.document());
        return t;
    }

    static String str(nome.Port.Cells text, int at, int n) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < n; i++) sb.appendCodePoint(nome.Port.cellsAt(text, at + i));
        return sb.toString();
    }

    static final String[] EL_NS = {nome.TreeBuilder.NAMESPACE_HTML, nome.TreeBuilder.NAMESPACE_MATHML, nome.TreeBuilder.NAMESPACE_SVG, ""};
    static final String[] ATTR_NS = {"", nome.TreeBuilder.NAMESPACE_XLINK, nome.TreeBuilder.NAMESPACE_XML, nome.TreeBuilder.NAMESPACE_XMLNS};

    static void replayWalk(nome.Port.Cells nodes, nome.Port.Cells attrs, nome.Port.Cells text, nome.TreeBuilder t, int from, int to) {
        for (int c = nome.Dom.firstChild(nodes, from); c >= 0; c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            int at = nome.Dom.nodeAt(nodes, c, nome.Dom.nfStart()), n = nome.Dom.nodeAt(nodes, c, nome.Dom.nfSpan());
            int kind = nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind());
            int made = -1;
            if (kind == nome.Dom.nkElement()) {
                made = t.element(EL_NS[nome.Dom.nodeAt(nodes, c, nome.Dom.nfNs())], str(text, at, n));
                for (int a = nome.Dom.nodeAt(nodes, c, nome.Dom.nfAttrs()); a >= 0; a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext()))
                    t.attr(made, ATTR_NS[nome.Dom.attrAt(attrs, a, nome.Dom.afNs())],
                           str(text, nome.Dom.attrAt(attrs, a, nome.Dom.afName()), nome.Dom.attrAt(attrs, a, nome.Dom.afNameSpan())),
                           str(text, nome.Dom.attrAt(attrs, a, nome.Dom.afValue()), nome.Dom.attrAt(attrs, a, nome.Dom.afValueSpan())));
            } else if (kind == nome.Dom.nkText()) {
                made = t.text(str(text, at, n));
            } else if (kind == nome.Dom.nkComment()) {
                made = t.comment(str(text, at, n));
            } else if (kind == nome.Dom.nkPi()) {
                made = t.processingInstruction(str(text, at, n),
                    str(text, nome.Dom.nodeAt(nodes, c, nome.Dom.nfData()), nome.Dom.nodeAt(nodes, c, nome.Dom.nfDataSpan())));
            } else if (kind == nome.Dom.nkDoctype()) {
                int ps = nome.Dom.nodeAt(nodes, c, nome.Dom.nfPublicSpan()), ss = nome.Dom.nodeAt(nodes, c, nome.Dom.nfSystemSpan());
                made = t.doctype(str(text, at, n),
                    ps > 0 ? str(text, nome.Dom.nodeAt(nodes, c, nome.Dom.nfPublic()), ps) : "",
                    ss > 0 ? str(text, nome.Dom.nodeAt(nodes, c, nome.Dom.nfSystem()), ss) : "");
            }
            if (made < 0) continue;
            t.append(to, made);
            if (kind == nome.Dom.nkElement()) {
                int frag = nome.Dom.nodeAt(nodes, c, nome.Dom.nfShadow());
                if (frag >= 0 && nome.Dom.nodeAt(nodes, frag, nome.Dom.nfKind()) == nome.Dom.nkFragment())
                    replayWalk(nodes, attrs, text, t, frag, made);
                replayWalk(nodes, attrs, text, t, c, made);
            }
        }
    }
}
