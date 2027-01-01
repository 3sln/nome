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

    // VT5: the Encoder port's contract (limits.go's encoderScenario).
    static final String ENCODER_DOC = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"64x48\",\"fps\":10,\"duration\":\"2s\",\"cues\":[\n"
        + " {\"id\":\"a\",\"at\":\"0.5s\",\"op\":\"class\",\"target\":\"#b\",\"add\":\"on\"},\n"
        + " {\"id\":\"t\",\"at\":\"1.2s\",\"op\":\"text\",\"target\":\"#b\",\"text\":\"two\"}]}</script>\n"
        + " <style>body{margin:0}p{margin:0;font-size:12px}.on{color:red}</style></head><body><p id=\"b\">one</p></body></html>";

    static final class ProbeEncoder implements Encoder, Encoder.Session {
        final boolean failOpen; final int failAt;
        int next, frames, finished; boolean order;
        ProbeEncoder(boolean failOpen, int failAt) { this.failOpen = failOpen; this.failAt = failAt; }
        public String name() { return "probe"; }
        public Encoder.Capabilities capabilities() { return new Encoder.Capabilities(java.util.List.of("rgba8"), true, false); }
        public Encoder.Session open(Encoder.StreamInfo info, java.io.OutputStream out) throws Exception {
            if (failOpen) throw new java.io.IOException("no codec");
            frames = info.frames; order = true; return this;
        }
        public void frame(Encoder.Picture p) throws Exception {
            if (p.index != next || p.span < 1 || p.pixels.length != p.width * p.height * 4) order = false;
            next = p.index + p.span;
            if (failAt >= 0 && p.index >= failAt) throw new java.io.IOException("disk full");
        }
        public long finish() { finished++; return 0; }
    }

    static byte[] encodeGif(Scene sc) {
        var b = new java.io.ByteArrayOutputStream();
        try { sc.encode(new Sequence("", ""), null, Encoder.builtin("gif"), b); }
        catch (NomeException x) { return x.getMessage().getBytes(java.nio.charset.StandardCharsets.UTF_8); }
        return b.toByteArray();
    }

    static String encoder() {
        var out = new java.util.ArrayList<String>();
        var seq = new Sequence("", "");
        var sink = java.io.OutputStream.nullOutputStream();
        Scene sc = new Engine(Engine.newConfig()).scene(ENCODER_DOC);
        byte[] first = encodeGif(sc);
        out.add(sinkWord(() -> sc.encode(seq, null, new ProbeEncoder(true, -1), sink)));
        out.add(sinkWord(() -> sc.encode(seq, null, new ProbeEncoder(false, 7), sink)));
        Scene limited = new Engine(Engine.newConfig().limit("frames", 5)).scene(ENCODER_DOC);
        var p = new ProbeEncoder(false, -1);
        String w = sinkWord(() -> limited.encode(seq, null, p, sink));
        out.add(p.next == 0 ? w : "framed-past-the-limit(" + p.next + ")");
        Scene wide = new Engine(Engine.newConfig().threads(4)).scene(ENCODER_DOC);
        var q = new ProbeEncoder(false, -1);
        String qw = sinkWord(() -> wide.encode(seq, null, q, sink));
        if (qw.equals("no-error") && q.order && q.next == q.frames && q.frames == 20 && q.finished == 1) out.add("serial");
        else out.add("not-serial(" + qw + " order=" + q.order + " next=" + q.next + " frames=" + q.frames + " finished=" + q.finished + ")");
        out.add(java.util.Arrays.equals(encodeGif(sc), first) && java.util.Arrays.equals(encodeGif(wide), first) && first.length > 100 ? "reused" : "not-reused");
        // VT-175: a callback may call its own scene -- a frame and the
        // diagnostics from inside frames -- and the sequence goes on.
        Time at = Time.parse("0.5s");
        byte[] want = sc.renderFrame(at, null);
        String said = "ok " + sc.diagnostics().size();
        int[] calls = {0};
        String[] inner = {""};
        String rw = sinkWord(() -> sc.frames(seq, null, pic -> {
            if (++calls[0] == 1) {
                byte[] f = sc.renderFrame(at, null);
                inner[0] = (java.util.Arrays.equals(f, want) ? "ok " : "another-frame ") + sc.diagnostics().size();
            }
        }));
        out.add(rw.equals("no-error") && inner[0].equals(said) && calls[0] > 1 && want.length > 0 ? "reentrant"
                : "not-reentrant(" + rw + " " + inner[0] + " " + calls[0] + ")");
        out.addAll(audioArms());
        return String.join(" ", out);
    }

    // VT7: the audio plan at the encoder port (limits.go's audioArms).
    static final String AUDIO_DOC = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"16x16\",\"fps\":10,\"duration\":\"1s\",\"cues\":[\n"
        + " {\"id\":\"p\",\"at\":\"0.5s\",\"op\":\"pause\",\"target\":\"#a\"}]}</script></head><body><audio id=\"a\" src=\"%s\" autoplay></audio></body></html>";

    static final class AudioProbe implements Encoder, Encoder.Session {
        Encoder.AudioPlan plan;
        public String name() { return "audio-probe"; }
        public Encoder.Capabilities capabilities() { return new Encoder.Capabilities(java.util.List.of("rgba8"), true, true); }
        public Encoder.Session open(Encoder.StreamInfo info, java.io.OutputStream out) { plan = info.audio; return this; }
        public void frame(Encoder.Picture p) {}
        public long finish() { return 0; }
    }

    static java.util.List<String> audioArms() {
        var out = new java.util.ArrayList<String>();
        var seq = new Sequence("", "");
        var sink = java.io.OutputStream.nullOutputStream();
        Scene sc = new Engine(Engine.newConfig()).scene(String.format(AUDIO_DOC, "data:,tone"));
        String err = "no-error", err2 = "no-error";
        Encoder.AudioPlan want = null;
        try { want = sc.audio(seq); } catch (NomeException x) { err = x.getMessage(); }
        var p = new AudioProbe();
        try { sc.encode(seq, null, p, sink); } catch (NomeException x) { err2 = x.getMessage(); }
        Encoder.AudioPlan g = p.plan;
        if (err.equals("no-error") && err2.equals("no-error") && g != null && g.segments.size() == 1 && g.sources.size() == 1
                && g.sources.get(0).blob != null && new String(g.sources.get(0).blob, java.nio.charset.StandardCharsets.UTF_8).equals("tone")
                && g.json.equals(want.json) && g.samples == 48000 && g.segments.get(0).length == 24000 && !g.segments.get(0).muted)
            out.add("audio");
        else out.add("not-audio(" + err + " " + err2 + " " + (g == null ? 0 : g.segments.size()) + " " + (g == null ? 0 : g.sources.size()) + " " + (g == null ? 0 : g.samples) + ")");
        java.util.function.ToIntFunction<Scene> dropped = s -> {
            int n = 0;
            for (Diagnostic d : s.diagnostics()) if (d.name.equals("vt-audio-dropped")) n++;
            return n;
        };
        Encoder gif = Encoder.builtin("gif");
        Scene quiet = new Engine(Engine.newConfig()).scene(String.format(AUDIO_DOC, "data:,tone"));
        String e1 = "no-error", e2 = "no-error";
        try { quiet.encode(seq, null, gif, sink); } catch (NomeException x) { e1 = x.getMessage(); }
        try { quiet.encode(seq, null, gif, sink); } catch (NomeException x) { e2 = x.getMessage(); }
        if (e1.equals("no-error") && e2.equals("no-error") && dropped.applyAsInt(quiet) == 1 && dropped.applyAsInt(sc) == 0) out.add("dropped-once");
        else out.add("not-dropped-once(" + e1 + " " + e2 + " " + dropped.applyAsInt(quiet) + " " + dropped.applyAsInt(sc) + ")");
        Scene gone = new Engine(Engine.newConfig()).scene(String.format(AUDIO_DOC, "https://nowhere.test/a.wav"));
        var q = new AudioProbe();
        String e3 = "no-error";
        try { gone.encode(seq, null, q, sink); } catch (NomeException x) { e3 = x.getMessage(); }
        int loads = 0;
        for (Diagnostic d : gone.diagnostics()) if (d.name.equals("vt-media-load")) loads++;
        if (e3.equals("no-error") && q.plan != null && q.plan.segments.isEmpty() && q.plan.sources.isEmpty() && loads == 1 && q.plan.samples == 48000) out.add("unloaded");
        else out.add("not-unloaded(" + e3 + " " + (q.plan == null ? 0 : q.plan.segments.size()) + " " + (q.plan == null ? 0 : q.plan.sources.size()) + " " + loads + ")");
        return out;
    }

    // VT6: the MediaDecoder port's contract (limits.go's decoderScenario).
    static final String DECODER_DOC = "<html><head><script type=\"application/nome-timeline+json\">{\"nome-timeline\":1,\"size\":\"64x48\",\"fps\":10,\"cues\":[\n"
        + " {\"id\":\"gone\",\"at\":\"1s\",\"op\":\"remove\",\"target\":\"#v\"}]}</script>\n"
        + " <style>body{margin:0}video{width:32px;height:24px}</style></head><body><video id=\"v\" src=\"data:,media\" autoplay></video></body></html>";

    static final class ProbeDecoder implements MediaDecoder {
        final boolean failOpen, badSize; final String failAt;
        ProbeDecoder(boolean failOpen, boolean badSize, String failAt) { this.failOpen = failOpen; this.badSize = badSize; this.failAt = failAt; }
        public String name() { return "probe"; }
        public java.util.List<String> capabilities() { return java.util.List.of("video"); }
        public Session open(byte[] blob, String url) throws Exception {
            if (failOpen) throw new java.io.IOException("no codec");
            return new Session() {
                public Info info() { return new Info(Time.parse("4s"), 16, 12, "", false); }
                public Frame frame(Request req) throws Exception {
                    if (failAt != null && req.time.toString().equals(failAt)) throw new java.io.IOException("corrupt frame");
                    int n = req.width * req.height * 4 + (badSize ? 1 : 0);
                    byte[] px = new byte[n];
                    for (int i = 0; i < n; i++) px[i] = (byte) (i * 7);
                    for (int i = 3; i < n; i += 4) px[i] = (byte) 255;
                    return new Frame(req.time, req.width, req.height, "rgba8", px);
                }
                public void close() {}
            };
        }
    }

    static String decoder() {
        var out = new java.util.ArrayList<String>();
        Time t0 = Time.parse("0s"), t7 = Time.parse("0.7s");
        java.util.function.Function<ProbeDecoder, Scene> scene = d -> new Engine(Engine.newConfig().mediaDecoder(d)).scene(DECODER_DOC);
        out.add(sinkWord(() -> scene.apply(new ProbeDecoder(true, false, null)).renderFrame(t0, null)));
        Scene sc = scene.apply(new ProbeDecoder(false, false, "0.7s"));
        byte[][] first = new byte[1][];
        String w1 = sinkWord(() -> first[0] = sc.renderFrame(t0, null));
        out.add(w1.equals("no-error") ? "ok" : w1);
        out.add(sinkWord(() -> sc.renderFrame(t7, null)));
        byte[][] again = new byte[1][];
        String w2 = sinkWord(() -> again[0] = sc.renderFrame(t0, null));
        out.add(w2.equals("no-error") && java.util.Arrays.equals(again[0], first[0]) ? "reused" : "not-reused(" + w2 + ")");
        out.add(sinkWord(() -> scene.apply(new ProbeDecoder(false, true, null)).renderFrame(t0, null)));
        Scene full = scene.apply(new ProbeDecoder(false, false, null));
        Scene tight = new Engine(Engine.newConfig().limit("media-bytes", 1).mediaDecoder(new ProbeDecoder(false, false, null))).scene(DECODER_DOC);
        boolean same = true;
        for (Time t : new Time[] {t0, t7, t0, Time.parse("0.3s"), t7}) {
            try {
                if (!java.util.Arrays.equals(full.renderFrame(t, null), tight.renderFrame(t, null))) same = false;
            } catch (NomeException x) { same = false; }
        }
        out.add(same ? "bounded" : "not-bounded");
        return String.join(" ", out);
    }

    static String sinkWord(Body body) {
        try { body.run(); return "no-error"; } catch (NomeException x) { return x.kind() + ":" + x.name(); }
    }

    /** D1915: see the Go arm's `heldSpillScenario`; the same words. */
    static String heldSpill(String cases) {
        String src;
        try { src = new String(java.nio.file.Files.readAllBytes(java.nio.file.Paths.get(cases, "held-ledger.html")), java.nio.charset.StandardCharsets.UTF_8); }
        catch (java.io.IOException x) { return "no-ledger(" + x.getMessage() + ")"; }
        var m = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
        var out = new java.util.ArrayList<String>();
        byte[] whole = new Engine(Engine.newConfig().setting("eager-window-pages", "1000000")).render(src, m);
        byte[] held = new Engine(Engine.newConfig().setting("eager-window-pages", "0")).render(src, m);
        out.add(held.length > 0 && java.util.Arrays.equals(held, whole) ? "held-same" : "held-differs(" + held.length + " " + whole.length + ")");
        var opened = new java.util.ArrayList<CountingSpill>();
        var spilled = new Engine(Engine.newConfig().setting("eager-window-pages", "0").spill(() -> {
            var s = new CountingSpill(false);
            opened.add(s);
            return s;
        }));
        byte[] got = null;
        String failed = "";
        try { got = spilled.render(src, m); } catch (NomeException x) { failed = x.kind() + ":" + x.name() + " "; }
        int writes = 0, reads = 0;
        for (var s : opened) { writes += s.writes; reads += s.reads; }
        out.add(got != null && java.util.Arrays.equals(got, whole) && writes > 0 && reads == writes ? "held-spilled"
                : "held-not-spilled(" + failed + "writes=" + writes + " reads=" + reads + ")");
        var failing = new Engine(Engine.newConfig().setting("eager-window-pages", "0").spill(() -> new CountingSpill(true)));
        out.add(sinkWord(() -> failing.render(src, m)));
        return String.join(" ", out);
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


    // D1728 (B27 RQ8): THE RASTER PORT, as the Go arm's `rasterScenario` (same words).
    static final String RASTER_DOC = "<style>@page{size:120px 60px;margin:0}body{margin:0}div{height:60px}.a{background:#08f}.b{background:linear-gradient(red,blue)}</style><div class=a></div><div class=b style=\"break-before:page\"></div>";
    static final String RASTER_TEXT = "<style>@page{size:120px 60px;margin:5px 3px}body{margin:4px;font:15px sans-serif}p{transform:rotate(-7deg) translate(2px,1px)}</style><p>Hg&eacute; 12</p>";
    static final String RASTER_ISLAND = "<style>@page{size:120px 60px;margin:0}body{margin:0}</style><div style=\"margin:10px;width:30px;height:30px;background:#f00;filter:blur(2px)\"></div>";

    static final String RASTER_IMG = "<img src=\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E\">";
    static final String RASTER_IMAGES = "<style>@page{size:40px 40px;margin:0}body{margin:0}img{display:block;width:40px;height:40px;break-after:page}</style>"
        + RASTER_IMG + RASTER_IMG + RASTER_IMG + RASTER_IMG;

    /** Draws every unit as opaque magenta; declares every capability but {@code lacks}; records its sessions, definitions, sentences and the most calls it saw at once. */
    static final class FakeRaster implements RasterBackend {
        final String lacks, fail;
        final boolean serial;
        final java.util.List<String> notes = java.util.Collections.synchronizedList(new java.util.ArrayList<>());
        final java.util.concurrent.atomic.AtomicInteger drawn = new java.util.concurrent.atomic.AtomicInteger();
        final java.util.concurrent.atomic.AtomicInteger opened = new java.util.concurrent.atomic.AtomicInteger();
        final java.util.concurrent.atomic.AtomicInteger closed = new java.util.concurrent.atomic.AtomicInteger();
        final java.util.concurrent.ConcurrentHashMap<Long, Integer> defined = new java.util.concurrent.ConcurrentHashMap<>();
        final java.util.concurrent.atomic.AtomicInteger inside = new java.util.concurrent.atomic.AtomicInteger();
        final java.util.concurrent.atomic.AtomicInteger most = new java.util.concurrent.atomic.AtomicInteger();
        FakeRaster(String lacks, String fail, boolean serial) { this.lacks = lacks; this.fail = fail; this.serial = serial; }
        public String name() { return "fake"; }
        public java.util.List<String> capabilities() {
            var out = new java.util.ArrayList<String>();
            for (String w : RasterBackend.allCapabilities()) if (!w.equals(lacks)) out.add(w);
            out.add("a-word-nome-does-not-know");
            return out;
        }
        public Concurrency concurrency() { return serial ? Concurrency.SERIAL : Concurrency.CONCURRENT; }
        public RasterSession open() {
            opened.incrementAndGet();
            return new RasterSession() {
                private void enter() throws InterruptedException {
                    most.accumulateAndGet(inside.incrementAndGet(), Math::max);
                    Thread.sleep(2);
                }
                public void define(RasterResource r) throws Exception {
                    try { enter(); defined.merge(r.id, 1, Integer::sum); } finally { inside.decrementAndGet(); }
                }
                public void render(RasterUnit u, byte[] dst) throws Exception {
                    try {
                        enter();
                        if (fail.equals("error")) throw new Exception("the fake backend refuses");
                        if (fail.equals("panic")) throw new IllegalStateException("the fake backend panics");
                        if (u.tape.length < 72 || u.tape[0] != 'N' || u.tape[1] != 'R' || u.tape[2] != 'T' || u.tape[3] != '3'
                            || !u.format.sample.equals("u8") || !u.format.alpha.equals("premultiplied") || dst.length != u.width * u.height * 4)
                            throw new Exception("not a tape v3 unit in the display format");
                        drawn.incrementAndGet();
                        for (int i = 0; i < dst.length; i += 4) { dst[i] = (byte) 255; dst[i + 1] = 0; dst[i + 2] = (byte) 255; dst[i + 3] = (byte) 255; }
                    } finally { inside.decrementAndGet(); }
                }
                public void notice(String note) { notes.add(note); }
                public void close() { closed.incrementAndGet(); }
            };
        }
    }

    /** The built-in behind the port declaring every capability but {@code glyph-font}, so glyph runs reach it as outlines. */
    static final class OutlineTape implements RasterBackend {
        final java.util.concurrent.atomic.AtomicInteger renders = new java.util.concurrent.atomic.AtomicInteger();
        public String name() { return "outline-tape"; }
        public java.util.List<String> capabilities() {
            var out = new java.util.ArrayList<String>();
            for (String w : RasterBackend.builtinTape().capabilities()) if (!w.equals("glyph-font")) out.add(w);
            return out;
        }
        public Concurrency concurrency() { return Concurrency.SERIAL; }
        public RasterSession open() throws Exception {
            RasterSession inner = RasterBackend.builtinTape().open();
            return new RasterSession() {
                public void define(RasterResource r) throws Exception { inner.define(r); }
                public void render(RasterUnit u, byte[] dst) throws Exception { renders.incrementAndGet(); inner.render(u, dst); }
                public void close() throws Exception { inner.close(); }
            };
        }
    }

    static String rasterWords(java.util.List<String> notes) {
        int backend = 0, builtin = 0, reference = 0;
        var lacked = new java.util.TreeSet<String>();
        String key = "the raster backend lacks ";
        synchronized (notes) {
            for (String n : notes) {
                if (n.endsWith(": drawn by the raster backend")) backend++;
                else if (n.contains(key)) { builtin++; lacked.add(n.substring(n.indexOf(key) + key.length())); }
                else if (n.endsWith("the quality preset uses the reference")) reference++;
            }
        }
        if (reference > 0) return "backend=" + backend + " builtin=" + builtin + " reference=" + reference + ":" + String.join(",", lacked);
        return "backend=" + backend + " builtin=" + builtin + ":" + String.join(",", lacked);
    }

    static java.util.List<byte[]> pngPages(byte[] b) {
        byte[] sig = {(byte) 0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'};
        var starts = new java.util.ArrayList<Integer>();
        for (int i = 0; i + 8 <= b.length; i++) {
            boolean at = true;
            for (int k = 0; k < 8 && at; k++) at = b[i + k] == sig[k];
            if (at) starts.add(i);
        }
        starts.add(b.length);
        var out = new java.util.ArrayList<byte[]>();
        for (int i = 0; i + 1 < starts.size(); i++) out.add(java.util.Arrays.copyOfRange(b, starts.get(i), starts.get(i + 1)));
        return out;
    }

    static String raster() {
        var m = new Medium(7680, 3840, 3840, 0, 0);
        var out = new java.util.ArrayList<String>();
        java.util.function.Function<RasterBackend, Engine> png = b -> new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("output-format", "png").rasterBackend(b));
        var base = png.apply(null);
        byte[] want = base.render(RASTER_DOC, m);
        try {
            out.add(java.util.Arrays.equals(png.apply(RasterBackend.builtinTape()).render(RASTER_DOC, m), want) ? "tape:same" : "tape:differs");
        } catch (NomeException x) { out.add("tape:differs(" + x.getMessage() + ")"); }
        byte[] twant = base.render(RASTER_TEXT, m);
        var outline = new OutlineTape();
        try {
            out.add(java.util.Arrays.equals(png.apply(outline).render(RASTER_TEXT, m), twant) && outline.renders.get() == 1 ? "outline:same" : "outline:differs(" + outline.renders.get() + ")");
        } catch (NomeException x) { out.add("outline:differs(" + x.getMessage() + ")"); }
        var fake = new FakeRaster("gradient-linear", "", false);
        try {
            byte[] got = png.apply(fake).render(RASTER_DOC, m);
            var wp = pngPages(want); var gp = pngPages(got);
            out.add(wp.size() == 2 && gp.size() == 2 && !java.util.Arrays.equals(wp.get(0), gp.get(0)) && java.util.Arrays.equals(wp.get(1), gp.get(1))
                ? "fake:page1-drawn,page2-builtin" : "fake:wrong(" + wp.size() + " " + gp.size() + ")");
        } catch (NomeException x) { out.add("fake:wrong(" + x.getMessage() + ")"); }
        out.add(rasterWords(fake.notes));
        out.add("sessions:" + fake.opened.get() + "/" + fake.closed.get());
        // VT-101: at a reference preset the backend draws nothing.
        var master = new FakeRaster("", "", false);
        try {
            byte[] got = new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("output-format", "png").setting("quality", "master").rasterBackend(master)).render(RASTER_DOC, m);
            out.add(java.util.Arrays.equals(got, want) && master.drawn.get() == 0 ? "master:" + rasterWords(master.notes) : "master:wrong(" + master.drawn.get() + ")");
        } catch (NomeException x) { out.add("master:wrong(" + x.getMessage() + ")"); }
        // VT-103: one image on four pages is defined once; VT-106: a serial backend is never called twice at once, even from four workers.
        var images = new FakeRaster("", "", true);
        try {
            new Engine(Engine.newConfig().setting("pdf-ua", "no").setting("output-format", "png").threads(4).rasterBackend(images)).render(RASTER_IMAGES, m);
            int most = 0;
            for (int n : images.defined.values()) most = Math.max(most, n);
            out.add("defined:" + images.defined.size() + "-at-most-" + most + " serial:" + images.most.get() + " drawn:" + images.drawn.get());
        } catch (NomeException x) { out.add("images:wrong(" + x.getMessage() + ")"); }
        java.util.function.Function<RasterBackend, Engine> pdf = b -> new Engine(Engine.newConfig().setting("pdf-ua", "no").rasterBackend(b));
        byte[] pwant = pdf.apply(null).render(RASTER_ISLAND, m);
        var island = new FakeRaster("filter-blur", "", false);
        byte[] pgot = null;
        try {
            pgot = pdf.apply(island).render(RASTER_ISLAND, m);
            int notes = 0;
            synchronized (island.notes) {
                for (String n : island.notes) if (n.startsWith("filter island (") && n.endsWith(": drawn by the raster backend")) notes++;
            }
            out.add(!java.util.Arrays.equals(pgot, pwant) && notes == 1 && island.drawn.get() == notes && rasterWords(island.notes).equals("backend=1 builtin=1:filter-blur") ? "island:drawn"
                : "island:wrong(" + notes + " " + island.drawn.get() + ")");
        } catch (NomeException x) { out.add("island:wrong(" + x.getMessage() + ")"); }
        var nativeFilter = new FakeRaster("", "", false);
        try {
            byte[] pixels = pdf.apply(nativeFilter).render(RASTER_ISLAND, m);
            out.add(!java.util.Arrays.equals(pixels, pwant) && !java.util.Arrays.equals(pixels, pgot) && nativeFilter.drawn.get() == 2 &&
                    rasterWords(nativeFilter.notes).equals("backend=2 builtin=0:")
                ? "primitive:drawn" : "primitive:wrong(" + nativeFilter.drawn.get() + ")");
        } catch (NomeException x) { out.add("primitive:wrong(" + x.getMessage() + ")"); }
        out.add(sinkWord(() -> png.apply(new FakeRaster("", "error", false)).render(RASTER_DOC, m)));
        out.add(sinkWord(() -> png.apply(new FakeRaster("", "panic", false)).render(RASTER_DOC, m)));
        out.add(java.util.Arrays.equals(base.render(RASTER_DOC, m), want) ? "reused" : "not-reused");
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
            case "encoder":
                msg = encoder();
                break;
            case "decoder":
                msg = decoder();
                break;
            case "frames":
                try {
                    new Engine(Engine.newConfig()).scene(ENCODER_DOC).frames(new Sequence("", ""), null, p -> {});
                    msg = "no breach";
                } catch (NomeException x) { msg = x.getMessage(); }
                break;
            case "held-spill":
                msg = heldSpill(args[1]);
                break;
            case "raster":
                msg = raster();
                break;
            case "generators":
                try { msg = generators(args[1]); } catch (Exception x) { msg = "error(" + x + ")"; }
                break;
            case "replay":
                msg = replay();
                break;
            case "widths":
                msg = widths();
                break;
            case "generated-bytes":
                msg = generatedBytes();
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

    // ------------------------------------------------------ D1698 (BG3a)
    // GENERATORS, as the Go arm's `generatorsScenario` (same words).

    static final String GEN_HEAD = "<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style><table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>";
    static final String GEN_TAIL = "</tbody></table>";

    static String genRow(int i) { return "<tr><td>Account " + i + "</td><td class=\"n\">" + (i * 37 % 1000) + "</td></tr>"; }
    static String genDoc(String body) {
        return "<!doctype html><html lang=\"en\"><head><title>Ledger</title></head><body><h1>Report</h1>" + body + "<p>End.</p></body></html>";
    }

    static final class GenLog { int opens, nexts, closes; }
    static final class GenFailure extends Exception { GenFailure(String m) { super(m); } }

    static final class Ledger implements Generator {
        final int n, failAt; final boolean endless, failClose; final GenLog log; int at, calls;
        Ledger(int n, int failAt, boolean endless, boolean failClose, GenLog log) { this.n = n; this.failAt = failAt; this.endless = endless; this.failClose = failClose; this.log = log; }
        @Override public String next(int want) throws Exception {
            log.nexts++;
            int call = calls++;
            if (call == failAt) throw new GenFailure("cursor lost");
            if (endless) return "";
            if (at >= n) return null;
            StringBuilder b = new StringBuilder();
            for (int k = 0; k < want && at < n; k++) b.append(genRow(at++));
            return b.toString();
        }
        @Override public void close() throws Exception {
            log.closes++;
            if (failClose) throw new GenFailure("close refused");
        }
    }

    static Engine.Config genConfig(GenLog log, int n, int failAt, boolean endless, boolean failClose, boolean failOpen, boolean replayable) {
        return Engine.newConfig().setting("pdf-ua", "no").generator("x-ledger", GenOptions.of().token("ledger@1").replayable(replayable), ctx -> {
            log.opens++;
            if (failOpen) throw new GenFailure("no connection");
            return new Frame(GEN_HEAD, GEN_TAIL, new Ledger(n, failAt, endless, failClose, log));
        });
    }

    static String genWord(Call c) {
        try { c.run(); return "no-error"; }
        catch (NomeException x) { return x.kind() + ":" + x.name(); }
        catch (Exception x) { return "other(" + x + ")"; }
    }

    // ------------------------------------------------------ D1827 (B37)
    // A REPLAYABLE SOURCE THAT CHANGES ON REOPEN, as the Go arm's
    // `replayScenario` (same words).

    static final String REPLAY_SRC = "<!doctype html><style>@page{size:440px 450px;margin:30px;@bottom-right{content:counter(page) \"/\" counter(pages)}}body{page:ledger;margin:0}x-rows{display:block}</style><x-rows></x-rows>";
    static final String REPLAY_HEAD = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
    static final int REPLAY_ROWS = 2600;

    static String replayRow(int i, int open, int change, String how) {
        String cell = "<td>", name = "Entry " + i;
        if (how.equals("wide") && i == 2500) name = "W".repeat(60);
        else if (open == change && i == 2500) {
            if (how.equals("decline")) cell = "<td data-a=\"1\">"; else name = "Changed ".repeat(200);
        }
        return "<tr><td>" + i + "</td>" + cell + name + "</td></tr>\n";
    }

    static final class ReplayLedger implements Generator {
        final int open, change; final String how; final GenLog log; int at;
        ReplayLedger(int open, int change, String how, GenLog log) { this.open = open; this.change = change; this.how = how; this.log = log; }
        @Override public String next(int want) {
            log.nexts++;
            if (at >= REPLAY_ROWS) return null;
            StringBuilder b = new StringBuilder();
            for (int k = 0; k < Math.min(want, 37) && at < REPLAY_ROWS; k++) b.append(replayRow(at++, open, change, how));
            return b.toString();
        }
        @Override public void close() { log.closes++; }
    }

    static int pdfCount(byte[] b) {
        int n = 0;
        for (int i = 0; i + 5 <= b.length; i++) if (b[i] == '%' && b[i + 1] == 'P' && b[i + 2] == 'D' && b[i + 3] == 'F' && b[i + 4] == '-') n++;
        return n;
    }

    static String replay() {
        return replayRuns(REPLAY_HEAD, new Object[][]{{"stable", -1, "", true, true}, {"count", 2, "text", true, true}, {"count-decline", 2, "decline", true, true}, {"write", 3, "text", true, true}, {"late", 3, "decline", true, true}, {"bytes", 3, "decline", false, true}, {"render-count", 2, "text", false, true}, {"render-write", 3, "text", false, true}});
    }

    // ------------------------------------------------------ D1832 (BG3b 4a)
    // KNOWN COLUMN WIDTHS SKIP THE MEASURE PASS, as the Go arm's
    // `widthsScenario` (same words).

    static final String WIDTHS_FIXED_HEAD = "<style>table{table-layout:fixed;width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th style=\"width:120px\">ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";
    static final String WIDTHS_DECLARED_HEAD = "<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}th,td{width:150px}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>";

    static String widths() {
        return replayRuns(WIDTHS_FIXED_HEAD, new Object[][]{{"fixed", -1, "", true, true}, {"fixed-count", 1, "text", true, true}, {"fixed-write", 2, "text", true, true}, {"fixed-bytes", 2, "decline", false, true}, {"fixed-render", 2, "text", false, true}, {"fixed-once", -1, "", true, false}})
            + " " + replayRuns(WIDTHS_DECLARED_HEAD, new Object[][]{{"declared", -1, "", true, true}, {"declared-wide", -1, "wide", true, true}});
    }

    static byte[] replayLiteral(String head, String how, Medium m) {
        StringBuilder rows = new StringBuilder();
        for (int i = 0; i < REPLAY_ROWS; i++) rows.append(replayRow(i, 0, -1, how));
        String literal = REPLAY_SRC.replace("</x-rows>", "<template shadowrootmode=\"open\">" + head + rows + "</tbody></table></template></x-rows>");
        return new Engine(Engine.newConfig()).render(literal, m);
    }

    static String replayRuns(String head, Object[][] runs) {
        Medium m = new Medium(440 * 64, 450 * 64, 450 * 64, 0, 0);
        byte[] plain = replayLiteral(head, "", m);
        java.util.List<String> out = new java.util.ArrayList<>();
        for (Object[] r : runs) {
            int change = (Integer) r[1];
            String how = (String) r[2];
            byte[] want = how.equals("wide") ? replayLiteral(head, how, m) : plain;
            GenLog l = new GenLog();
            Engine e = new Engine(Engine.newConfig().generator("x-rows", GenOptions.of().replayable((Boolean) r[4]), ctx -> {
                l.opens++;
                return new Frame(head, "</tbody></table>", new ReplayLedger(l.opens, change, how, l));
            }));
            String w = r[0] + ":";
            byte[] got = new byte[0];
            java.io.ByteArrayOutputStream sink = new java.io.ByteArrayOutputStream();
            try {
                if ((Boolean) r[3]) { e.renderTo(REPLAY_SRC, m, sink); got = sink.toByteArray(); }
                else got = e.render(REPLAY_SRC, m);
                w += java.util.Arrays.equals(got, want) ? "same" : "differs(" + pdfCount(got) + ")";
            } catch (NomeException x) {
                w += x.kind() + ":" + x.name();
                if (x.getMessage().contains("the generator for <x-rows> failed at chunk ") && x.getMessage().endsWith(": generator content changed on replay")) w += ":changed";
                w += ":files=" + pdfCount(sink.toByteArray());
            }
            w += ":opens=" + l.opens;
            if (l.closes != l.opens) w += "(closes=" + l.closes + ")";
            out.add(w);
        }
        return String.join(" ", out);
    }

    static String generators(String root) throws Exception {
        Medium m = new Medium(19200, 12800, 16000, 0, 0);
        java.util.List<String> out = new java.util.ArrayList<>();
        StringBuilder rows = new StringBuilder();
        for (int i = 0; i < 300; i++) rows.append(genRow(i));
        String dsd = genDoc("<x-ledger><template shadowrootmode=\"open\">" + GEN_HEAD + rows + GEN_TAIL + "</template></x-ledger>");
        byte[] want = new Engine(Engine.newConfig().setting("pdf-ua", "no")).render(dsd, m);
        GenLog log = new GenLog();
        Engine gen = new Engine(genConfig(log, 300, -1, false, false, false, false));
        byte[] got = gen.render(genDoc("<x-ledger></x-ledger>"), m);
        java.io.ByteArrayOutputStream sink = new java.io.ByteArrayOutputStream();
        gen.renderTo(genDoc("<x-ledger></x-ledger>"), m, sink);
        if (java.util.Arrays.equals(got, want) && java.util.Arrays.equals(sink.toByteArray(), want) && log.closes == 2) out.add("same(nexts=" + log.nexts + ")");
        else out.add("differs(" + got.length + " " + want.length + " " + log.closes + ")");
        // (b)
        String[][] fails = {{"next", "at chunk 2", "cursor lost", "1"}, {"open", "opening", "no connection", "0"}, {"close", "closing", "close refused", "1"}};
        for (String[] f : fails) {
            GenLog l = new GenLog();
            Engine.Config c = genConfig(l, 300, f[0].equals("next") ? 2 : -1, false, f[0].equals("close"), f[0].equals("open"), false);
            String w = f[0] + ":";
            try {
                new Engine(c).render(genDoc("<x-ledger></x-ledger>"), m);
                w += "no-error";
            } catch (NomeException x) {
                w += x.kind() + ":" + x.name();
                if (x.getMessage().contains("the generator for <x-ledger> failed " + f[1] + ": " + f[2])) w += ":named";
                if (x.getCause() instanceof GenFailure && f[2].equals(x.getCause().getMessage())) w += ":cause";
            }
            w += ":closes=" + l.closes;
            if (l.closes != Integer.parseInt(f[3])) w += "(wrong)";
            out.add(w);
        }
        // (c)
        byte[] cat = java.nio.file.Files.readAllBytes(java.nio.file.Path.of(root, "gen-catalogue.tsv"));
        byte[] dict = java.nio.file.Files.readAllBytes(java.nio.file.Path.of(root, "gen-hyph.tex"));
        String packed = genDoc("<p lang=\"pl\" style=\"hyphens:auto;width:9em\">Konstantynopolita&#324;czykowianeczka nied&#378;wiedziowatych przeciwdzia&#322;aj&#261;cych</p><x-ledger></x-ledger>");
        java.util.List<byte[]> pdfs = new java.util.ArrayList<>();
        for (int i = 0; i < 2; i++) {
            boolean replayable = i == 1;
            GenLog l = new GenLog();
            Packs p = new Packs().mode(Packs.CACHE).cacheDir(java.nio.file.Path.of(root, "gen-cache-java-" + i)).catalogue(cat)
                .onPackNeeded(r -> Packs.PackDecision.provide(dict));
            String label = replayable ? "replay" : "memo";
            try {
                pdfs.add(new Engine(genConfig(l, 100, -1, false, false, false, replayable).packs(p)).render(packed, m));
                out.add(label + ":opens=" + l.opens + ":nexts=" + l.nexts + ":closes=" + l.closes);
            } catch (NomeException x) {
                out.add(label + ":" + x.kind() + ":" + x.name());
            }
        }
        out.add(pdfs.size() == 2 && java.util.Arrays.equals(pdfs.get(0), pdfs.get(1)) ? "equal" : "unequal");
        // (d)
        GenLog l4 = new GenLog();
        Engine.Config c4 = genConfig(l4, 300, -1, false, false, false, false).limit("generated-bytes", 2000);
        out.add("bytes:" + genWord(() -> new Engine(c4).render(genDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l4.closes);
        GenLog l5 = new GenLog();
        Engine.Config c5 = genConfig(l5, 0, -1, true, false, false, false).limit("work", 1);
        out.add("gas:" + genWord(() -> new Engine(c5).render(genDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l5.closes);
        GenLog l6 = new GenLog();
        Engine.Config c6 = genConfig(l6, 0, -1, true, false, false, false);
        out.add("endless:" + genWord(() -> new Engine(c6).render(genDoc("<x-ledger></x-ledger>"), m)) + ":closes=" + l6.closes);
        out.add("endless-nexts=" + l6.nexts);
        out.add(java.util.Arrays.equals(gen.render(genDoc("<x-ledger></x-ledger>"), m), want) ? "reused" : "not-reused");
        return String.join(" ", out);
    }

    static String generatedBytes() {
        return caught(() -> new Engine(genConfig(new GenLog(), 3, -1, false, false, false, false)).render(genDoc("<x-ledger></x-ledger>"), new Medium(19200, 12800, 16000, 0, 0)));
    }
}
