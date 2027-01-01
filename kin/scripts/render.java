// `render-java`, the Java arm of `--stage=render` (D953): the document
// expanded, resolved through a filesystem root, projected on one fixed medium
// and emitted, printed as the PDF's length and bytes -- the question
// `driver.go`, `driver.rs` and `driver.cs` answer, asked of the fourth host.
// It answers `--stage=bundle` as well (D954) and nothing else, which is why
// it is not `driver-java`: `bb
// driverrows` would ask a `driver-java` for `--stage=rows`.
package com._3sln.nome;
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
    static Engine stressEngine(String base, String root, int threads, String up) {
        Engine.Config cfg = Engine.newConfig();
        cfg.baseURL = base;
        cfg.setting("imposition", "cut").setting("n-up", up);
        int colon = base.indexOf(':');
        cfg.resolver(colon < 0 ? "" : base.substring(0, colon), u -> {
            if (!u.startsWith(base)) return Resources.Outcome.absent();
            String rel = u.substring(base.length());
            if (rel.isEmpty() || rel.contains("..")) return Resources.Outcome.absent();
            Path p = Path.of(root, rel.split("/"));
            try {
                return Files.isRegularFile(p) ? Resources.Outcome.found(Files.readAllBytes(p)) : Resources.Outcome.absent();
            } catch (java.io.IOException e) {
                return Resources.Outcome.absent();
            }
        });
        if (threads > 1) cfg.executor(Executor.workers(threads));
        return new Engine(cfg);
    }

    static void stress(String html, String base, String root) throws Exception {
        Medium medium = new Medium(40800, 52800, 52800, Wm.wmHorizontalTb(), Wm.wmLtr());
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
                    Engine e = stressEngine(base, root, threads, up);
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
        String base = "", root = "", file = "", stage = "", timelinePath = "", at = "", sequence = "", audio = "", decoder = "";
        java.util.Map<String, String> frameSet = new java.util.LinkedHashMap<>();
        for (String a : argv) {
            if (a.startsWith("--stage=")) stage = a.substring(8);
            else if (a.startsWith("--timeline=")) timelinePath = a.substring(11);
            else if (a.startsWith("--at=")) at = a.substring(5);
            else if (a.startsWith("--sequence=")) sequence = a.substring(11);
            else if (a.startsWith("--audio=")) audio = a.substring(8);
            else if (a.startsWith("--decoder=")) decoder = a.substring(10);
            else if (a.startsWith("--frame-setting=")) {
                String rest = a.substring(16);
                int eq = rest.indexOf('=');
                if (eq < 0) { System.err.println("render: --frame-setting wants <name>=<value>"); System.exit(2); }
                frameSet.put(rest.substring(0, eq), rest.substring(eq + 1));
            }
            else if (a.startsWith("--base=")) base = a.substring(7);
            else if (a.startsWith("--root=")) root = a.substring(7);
            else if (!a.startsWith("--")) file = a;
            else { System.err.println("render: unknown argument " + a); System.exit(2); }
        }
        if (stage.equals("vector")) {
            Port.Cells output = Port.newCells();
            if (Vectorref.vrPdf(Files.readAllBytes(Path.of(file)), output) != 1) throw new IllegalArgumentException("vector fixture refused");
            StringBuilder text = new StringBuilder();
            text.append(Port.cellsLen(output));
            for (int i=0; i<Port.cellsLen(output); i++) text.append(' ').append(Port.cellsAt(output,i));
            System.out.print(text);
            return;
        }
        if (stage.equals("stress")) {
            stress(source(file), base, root);
            return;
        }
        if (!stage.equals("render") && !stage.equals("bundle") && !stage.equals("scene")) {
            System.err.println("render: this arm has only --stage=render, --stage=bundle, --stage=scene and --stage=stress");
            System.exit(2);
        }
        final String b = base, r = root;
        Engine.Config cfg = Engine.newConfig();
        cfg.baseURL = base;
        // NOME_THREADS=N (PP0, D1472): see the Go driver.
        String threads = System.getenv("NOME_THREADS");
        if (threads != null && threads.matches("[0-9]+") && Integer.parseInt(threads) > 1)
            cfg.executor(Executor.workers(Integer.parseInt(threads)));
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
        Packs packs = packsFromEnv(packLog);
        if (packs != null) cfg.packs(packs);
        // NOME_EXPANDERS and NOME_RENDER_LAZY (BG2b, D1660): see the Go driver.
        // This arm's render is `Engine.render` already; with expanders and
        // without NOME_RENDER_LAZY it is the staged one, the eager form.
        String expanderPath = System.getenv("NOME_EXPANDERS");
        boolean staged = expanderPath != null && !expanderPath.isEmpty()
                         && !"1".equals(System.getenv("NOME_RENDER_LAZY"));
        if (expanderPath != null && !expanderPath.isEmpty()) withExpanders(cfg, expanderPath);
        int colon = base.indexOf(':');
        cfg.resolver(colon < 0 ? "" : base.substring(0, colon), u -> {
            if (!u.startsWith(b)) return Resources.Outcome.absent();
            String rel = u.substring(b.length());
            if (rel.isEmpty() || rel.contains("..")) return Resources.Outcome.absent();
            if ("1".equals(System.getenv("NOME_SVG_HTTP"))) {
                try {
                    Process reply=new ProcessBuilder("curl","--silent","--fail","--max-time","10","--",u).redirectError(ProcessBuilder.Redirect.INHERIT).start();
                    byte[] body=reply.getInputStream().readAllBytes();
                    return reply.waitFor()==0?Resources.Outcome.found(body):Resources.Outcome.absent();
                } catch (Exception ex) {return Resources.Outcome.absent();}
            }
            Path p = Path.of(r, rel.split("/"));
            if (!Files.isRegularFile(p)) return Resources.Outcome.absent();
            try {
                return Resources.Outcome.found(Files.readAllBytes(p));
            } catch (java.io.IOException e) {
                return Resources.Outcome.absent();
            }
        });
        if (decoder.equals("test")) cfg.mediaDecoder(new TestDecoder());
        else if (!decoder.isEmpty()) { System.err.println("render: --decoder takes test"); System.exit(2); }
        Engine eng = new Engine(cfg);
        if (stage.equals("scene")) {
            sceneStage(eng, source(file), timelinePath, at, frameSet, sequence, audio);
            return;
        }
        // AND THE BUNDLE (D954): the resolved `Document` marshalled, which is
        // `driver.go`'s `--stage=bundle` asked of the Java host.
        if (stage.equals("bundle")) {
            Document d = "1".equals(System.getenv("NOME_DRIVER_TREE")) ? eng.expandTree(replayTree(source(file))) : eng.expand(source(file));
            if (!root.isEmpty()) d.resolve(eng);
            System.out.print(d.marshal());
            return;
        }
        String html=source(file);
        Medium medium=new Medium(40800,52800,52800,Wm.wmHorizontalTb(),Wm.wmLtr());
        byte[] pdf;
        // NOME_DRIVER_HISTORY=<file> (D1506): that document rendered first on
        // this engine and the input resolved twice; driver.go has the rest.
        String history = System.getenv("NOME_DRIVER_HISTORY");
        if (history != null && !history.isEmpty()) {
            eng.render(source(history), medium);
            Document hd = eng.expand(html);
            hd.resolve(eng);
            hd.resolve(eng);
            pdf = eng.emit(eng.project(hd, medium), hd);
        } else if (staged) {
            Document sd = eng.expand(html);
            sd.resolve(eng);
            pdf = eng.emit(eng.project(sd, medium), sd);
        } else if ("1".equals(System.getenv("NOME_DRIVER_TREE"))) {
            Document td = eng.expandTree(replayTree(html));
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

    /** FNV-1a over b: the frame fingerprint `bb vt` compares, the same four lines in every driver. */
    static String fnv64(byte[] b) {
        long h = 0xcbf29ce484222325L;
        for (byte c : b) {
            h ^= (c & 0xffL);
            h *= 0x100000001b3L;
        }
        return String.format("%016x", h);
    }

    /**
     * VT1's `--stage=scene` (`bb vt`): the scene's diagnostics, its canonical
     * timeline's fingerprint, and each `--at` time's frame as
     * `frame <time> <length> <fnv64>` -- rendered as ONE batch and then one by
     * one, and the driver dies if any frame differs between the two.
     */
    static void sceneStage(Engine eng, String src, String timelinePath, String at, java.util.Map<String, String> set, String sequence, String audio) throws Exception {
        String tl = timelinePath.isEmpty() ? null : new String(Files.readAllBytes(Path.of(timelinePath)), java.nio.charset.StandardCharsets.UTF_8);
        Scene sc = eng.scene(src, tl);
        int[] said = {0};
        Runnable diags = () -> {
            java.util.List<Diagnostic> ds = sc.diagnostics();
            for (Diagnostic d : ds.subList(said[0], ds.size()))
                System.out.println("diag " + d.severity + " " + d.name + " " + d.cue + " " + d.pointer + " " + d.line + " " + d.col + " " + d.message);
            said[0] = ds.size();
        };
        diags.run();
        try {
            String c = sc.canonical();
            byte[] cb = c.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            System.out.println("canonical " + cb.length + " " + fnv64(cb));
        } catch (NomeException e) {
            System.out.println("refused " + e.getMessage());
            return;
        }
        java.util.List<Time> times = new java.util.ArrayList<>();
        for (String a : at.split(",")) if (!a.isEmpty()) times.add(Time.parse(a));
        byte[][] frames = new byte[times.size()][];
        try {
            sc.renderFrames(times, set, (i, f) -> { frames[i] = f; return false; });
        } catch (NomeException e) {
            System.out.println("refused " + e.getMessage());
            return;
        }
        for (int i = 0; i < times.size(); i++) {
            byte[] one = sc.renderFrame(times.get(i), set);
            if (!java.util.Arrays.equals(one, frames[i]))
                throw new IllegalStateException("the batch's frame at " + times.get(i) + " is not render_frame's");
            System.out.println("frame " + times.get(i) + " " + one.length + " " + fnv64(one));
        }
        if (!audio.isEmpty()) audioStage(sc, audio);
        if (!sequence.isEmpty()) sequenceStage(sc, set, sequence);
        // AND THE ONES A FRAME ADDS (`vt-frame-overflow`), after the frames.
        diags.run();
    }

    /**
     * VT6: THE TEST-PATTERN DECODER, a MediaDecoder with no codec, so `bb vt`
     * checks media pictures byte for byte on every host (see driver.go's
     * testDecoder for the spec). Every number is an integer.
     */
    static final class TestDecoder implements MediaDecoder {
        public String name() { return "test"; }
        public java.util.List<String> capabilities() { return java.util.List.of("video"); }
        public Session open(byte[] blob, String url) throws Exception {
            String[] lines = new String(blob, java.nio.charset.StandardCharsets.UTF_8).split("\n", -1);
            if (!lines[0].trim().equals("nome-test-media 1")) throw new IllegalArgumentException(url + " is not test media");
            TestMedia m = new TestMedia();
            for (int i = 1; i < lines.length; i++) {
                String[] f = lines[i].trim().split("\\s+");
                if (f.length < 2) continue;
                switch (f[0]) {
                    case "size": {
                        int x = f[1].indexOf('x');
                        m.w = x < 0 ? num(f[1]) : num(f[1].substring(0, x));
                        m.h = x < 0 ? 0 : num(f[1].substring(x + 1));
                        break;
                    }
                    case "fps": {
                        int x = f[1].indexOf('/');
                        m.fpsN = num(x < 0 ? f[1] : f[1].substring(0, x));
                        m.fpsD = x < 0 ? 1 : num(f[1].substring(x + 1));
                        break;
                    }
                    case "frames": m.frames = num(f[1]); break;
                    case "audio": m.audio = f[1].equals("1"); break;
                    case "fail":
                        if (f[1].equals("open")) throw new IllegalStateException("the test media says it cannot be opened");
                        if (f[1].equals("frame") && f.length > 2) m.failFrame = num(f[2]);
                        break;
                    default: break;
                }
            }
            if (m.w <= 0 || m.h <= 0 || m.fpsN <= 0 || m.fpsD <= 0 || m.frames <= 0) throw new IllegalArgumentException(url + " lacks a size, fps or frames");
            return m;
        }
        static long num(String s) { try { return Long.parseLong(s); } catch (NumberFormatException x) { return 0; } }
    }

    static final class TestMedia implements MediaDecoder.Session {
        long w, h, fpsN = 10, fpsD = 1, frames, failFrame = -1;
        boolean audio;
        public MediaDecoder.Info info() {
            return new MediaDecoder.Info(Time.parse(frames * fpsD + "/" + fpsN + "s"), (int) w, (int) h, fpsN + "/" + fpsD, audio);
        }
        /** An exact `N/Ds` or decimal `2.5s` time as num/den. */
        static long[] ratio(String t) {
            if (t.endsWith("s")) t = t.substring(0, t.length() - 1);
            int slash = t.indexOf('/');
            if (slash >= 0) return new long[] {TestDecoder.num(t.substring(0, slash)), TestDecoder.num(t.substring(slash + 1))};
            int dot = t.indexOf('.');
            String whole = dot < 0 ? t : t.substring(0, dot), frac = dot < 0 ? "" : t.substring(dot + 1);
            long den = 1;
            for (int i = 0; i < frac.length(); i++) den *= 10;
            return new long[] {TestDecoder.num(whole + frac), den};
        }
        public MediaDecoder.Frame frame(MediaDecoder.Request req) {
            long[] r = ratio(req.time.toString());
            long n = r[0] * fpsN / (r[1] * fpsD);
            if (n < 0) n = 0;
            if (n >= frames) n = frames - 1;
            if (failFrame >= 0 && n >= failFrame) throw new IllegalStateException("the test media says frame " + n + " cannot be decoded");
            long fw = req.width, fh = req.height;
            if (fw <= 0 || fh <= 0) { fw = w; fh = h; }
            byte[] px = new byte[(int) (fw * fh * 4)];
            long bar = n * w / frames;
            for (long y = 0; y < fh; y++) {
                for (long x = 0; x < fw; x++) {
                    long X = x * w / fw, Y = y * h / fh;
                    int i = (int) ((y * fw + x) * 4);
                    long rr = n * 37 % 256, g = X * 255 / Math.max(w - 1, 1), b = Y * 255 / Math.max(h - 1, 1);
                    if (X >= bar && X < bar + Math.max(w / 16, 1)) { rr = 255; g = 255; b = 255; }
                    px[i] = (byte) rr; px[i + 1] = (byte) g; px[i + 2] = (byte) b; px[i + 3] = (byte) 255;
                }
            }
            return new MediaDecoder.Frame(Time.parse(n * fpsD + "/" + fpsN + "s"), (int) fw, (int) fh, "rgba8", px);
        }
        public void close() {}
    }

    /** VT7's part of `--stage=scene`: see driver.go's audioStage. */
    static void audioStage(Scene sc, String spec) {
        int at = spec.indexOf('@');
        Sequence seq = new Sequence(at < 0 ? spec : spec.substring(0, at), at < 0 ? "" : spec.substring(at + 1));
        Encoder.AudioPlan plan;
        try { plan = sc.audio(seq); }
        catch (NomeException e) { System.out.println("refused " + e.getMessage()); return; }
        String json = plan.json.endsWith("\n") ? plan.json.substring(0, plan.json.length() - 1) : plan.json;
        for (String l : json.split("\n", -1)) System.out.println("audio " + l);
        for (int i = 0; i < plan.sources.size(); i++) {
            byte[] blob = plan.sources.get(i).blob;
            if (blob == null) blob = new byte[0];
            System.out.println("audio-source " + i + " " + blob.length + " " + fnv64(blob));
        }
        String[] got = {null};
        int[] sources = {0};
        Encoder rec = new Encoder() {
            public String name() { return "audio-recorder"; }
            public Capabilities capabilities() { return new Capabilities(java.util.List.of("rgba8"), true, true); }
            public Session open(StreamInfo info, java.io.OutputStream out) {
                got[0] = info.audio.json;
                sources[0] = 0;
                for (Encoder.AudioSource s : info.audio.sources) if (s.blob != null) sources[0]++;
                return new Session() {
                    public void frame(Picture p) {}
                    public long finish() { return 0; }
                };
            }
        };
        try { sc.encode(seq, null, rec, java.io.OutputStream.nullOutputStream()); }
        catch (NomeException e) { throw new IllegalStateException("the audio recorder's encode failed: " + e.getMessage()); }
        if (!plan.json.equals(got[0]) || sources[0] != plan.sources.size())
            throw new IllegalStateException("the encoder was opened with another audio plan than Scene.Audio's");
    }

    /** VT5's part of `--stage=scene`: see driver.go's sequenceStage. */
    static void sequenceStage(Scene sc, java.util.Map<String, String> set, String sequence) {
        int at = sequence.indexOf('@');
        Sequence seq = new Sequence(at < 0 ? sequence : sequence.substring(0, at), at < 0 ? "" : sequence.substring(at + 1));
        java.util.List<String> lines = new java.util.ArrayList<>();
        try {
            sc.frames(seq, set, p -> lines.add("picture " + p.index + " " + p.span + " " + p.time + " " + fnv64(p.pixels)));
        } catch (NomeException e) {
            System.out.println("refused " + e.getMessage());
            return;
        }
        for (String l : lines) System.out.println(l);
        for (String kind : new String[] {"gif", "apng", "png"}) {
            java.io.ByteArrayOutputStream bo = new java.io.ByteArrayOutputStream();
            long n;
            try { n = sc.encode(seq, set, Encoder.builtin(kind), bo); }
            catch (NomeException e) { System.out.println("refused " + e.getMessage()); return; }
            byte[] b = bo.toByteArray();
            if (n != b.length) throw new IllegalStateException("the " + kind + " encoder says it wrote " + n + " bytes, the writer got " + b.length);
            System.out.println("encode " + kind + " " + b.length + " " + fnv64(b));
        }
    }

    /** D1462's knobs (see the Go driver), or null. */
    static Packs packsFromEnv(java.util.List<String> log) throws Exception {
        String m = System.getenv("NOME_PACK_MODE");
        int mode = "never".equals(m) ? Packs.NEVER : "cache".equals(m) ? Packs.CACHE : "auto".equals(m) ? Packs.AUTO : 0;
        if (mode == 0) return null;
        String cache = System.getenv("NOME_PACK_CACHE");
        Packs p = new Packs().mode(mode).fetcher(Packs.httpFetcher())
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
                if (hook.equals("fetch")) return Packs.PackDecision.fetch();
                if (hook.equals("decline")) return Packs.PackDecision.decline();
                if (hook.startsWith("provide:")) {
                    try { return Packs.PackDecision.provide(Files.readAllBytes(Path.of(hook.substring(8), r.sha256))); }
                    catch (java.io.IOException e) { return Packs.PackDecision.provide(new byte[0]); }
                }
                if (hook.startsWith("source:")) {
                    // D1488: the same file as a PackSource over a channel.
                    try { return Packs.PackDecision.provide(Packs.PackSource.of(Files.newByteChannel(Path.of(hook.substring(7), r.sha256)))); }
                    catch (java.io.IOException e) { return Packs.PackDecision.provide(Packs.PackSource.of(new byte[0])); }
                }
                return Packs.PackDecision.defer();
            });
        }
        p.onPackStatus(s -> log.add("status " + s.pack + " " + Packs.stateName(s.state) + " " + s.source));
        p.onPackEvent(e -> {
            if (e.kind != Packs.PROGRESS) log.add("event " + e.kind + " " + e.pack + " " + e.mirror);
            return false;
        });
        return p;
    }

    // A THIRD-PARTY FRONT END (D1467): driver.go's `replayTree` has the rest.
    static TreeBuilder replayTree(String html) {
        Port.Cells nodes = Port.newCells(), attrs = Port.newCells(), text = Port.newCells();
        int doc = Tree.build(html.getBytes(java.nio.charset.StandardCharsets.UTF_8), nodes, attrs, text,
                                  Port.newCells(), Port.newCells(), Port.newCells(), Port.newCells());
        TreeBuilder t = new TreeBuilder(false);
        replayWalk(nodes, attrs, text, t, doc, t.document());
        return t;
    }

    static String str(Port.Cells text, int at, int n) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < n; i++) sb.appendCodePoint(Port.cellsAt(text, at + i));
        return sb.toString();
    }

    static final String[] EL_NS = {TreeBuilder.NAMESPACE_HTML, TreeBuilder.NAMESPACE_MATHML, TreeBuilder.NAMESPACE_SVG, ""};
    static final String[] ATTR_NS = {"", TreeBuilder.NAMESPACE_XLINK, TreeBuilder.NAMESPACE_XML, TreeBuilder.NAMESPACE_XMLNS};

    static void replayWalk(Port.Cells nodes, Port.Cells attrs, Port.Cells text, TreeBuilder t, int from, int to) {
        for (int c = Dom.firstChild(nodes, from); c >= 0; c = Dom.nodeAt(nodes, c, Dom.nfNext())) {
            int at = Dom.nodeAt(nodes, c, Dom.nfStart()), n = Dom.nodeAt(nodes, c, Dom.nfSpan());
            int kind = Dom.nodeAt(nodes, c, Dom.nfKind());
            int made = -1;
            if (kind == Dom.nkElement()) {
                made = t.element(EL_NS[Dom.nodeAt(nodes, c, Dom.nfNs())], str(text, at, n));
                for (int a = Dom.nodeAt(nodes, c, Dom.nfAttrs()); a >= 0; a = Dom.attrAt(attrs, a, Dom.afNext()))
                    t.attr(made, ATTR_NS[Dom.attrAt(attrs, a, Dom.afNs())],
                           str(text, Dom.attrAt(attrs, a, Dom.afName()), Dom.attrAt(attrs, a, Dom.afNameSpan())),
                           str(text, Dom.attrAt(attrs, a, Dom.afValue()), Dom.attrAt(attrs, a, Dom.afValueSpan())));
            } else if (kind == Dom.nkText()) {
                made = t.text(str(text, at, n));
            } else if (kind == Dom.nkComment()) {
                made = t.comment(str(text, at, n));
            } else if (kind == Dom.nkPi()) {
                made = t.processingInstruction(str(text, at, n),
                    str(text, Dom.nodeAt(nodes, c, Dom.nfData()), Dom.nodeAt(nodes, c, Dom.nfDataSpan())));
            } else if (kind == Dom.nkDoctype()) {
                int ps = Dom.nodeAt(nodes, c, Dom.nfPublicSpan()), ss = Dom.nodeAt(nodes, c, Dom.nfSystemSpan());
                made = t.doctype(str(text, at, n),
                    ps > 0 ? str(text, Dom.nodeAt(nodes, c, Dom.nfPublic()), ps) : "",
                    ss > 0 ? str(text, Dom.nodeAt(nodes, c, Dom.nfSystem()), ss) : "");
            }
            if (made < 0) continue;
            t.append(to, made);
            if (kind == Dom.nkElement()) {
                int frag = Dom.nodeAt(nodes, c, Dom.nfShadow());
                if (frag >= 0 && Dom.nodeAt(nodes, frag, Dom.nfKind()) == Dom.nkFragment())
                    replayWalk(nodes, attrs, text, t, frag, made);
                replayWalk(nodes, attrs, text, t, c, made);
            }
        }
    }

    /// NOME_EXPANDERS' lines registered (BG2b, D1660), the Go driver's
    /// `withExpanders`: per tag, in the order the file first names it, a shadow
    /// root, a children replacement, or an `ask` (`ctx.expand` of the first
    /// element with a tag).
    static void withExpanders(Engine.Config cfg, String path) throws java.io.IOException {
        java.util.LinkedHashMap<String, java.util.List<String[]>> parts = new java.util.LinkedHashMap<>();
        for (String line : Files.readString(Path.of(path)).split("\n")) {
            String[] f = line.trim().split(" ", 3);
            if (f.length < 2) continue;
            parts.computeIfAbsent(f[0], k -> new java.util.ArrayList<>())
                 .add(new String[] {f[1], f.length > 2 ? f[2] : ""});
        }
        for (java.util.Map.Entry<String, java.util.List<String[]>> en : parts.entrySet()) {
            final java.util.List<String[]> ps = en.getValue();
            cfg.expander(en.getKey(), (Context ctx) -> {
                Answer a = new Answer();
                for (String[] p : ps) {
                    if (p[0].equals("shadow")) a = a.withShadow(p[1]);
                    else if (p[0].equals("children")) a = a.withChildren(p[1]);
                    else if (p[0].equals("ask")) {
                        Document d = ctx.document();
                        for (int el : d.elements()) {
                            if (d.tagName(el).equals(p[1])) {
                                ctx.expand(el);
                                break;
                            }
                        }
                    }
                }
                return a;
            });
        }
    }
}
