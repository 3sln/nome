package com._3sln.nome;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;

/**
 * A SCENE IS A DOCUMENT AND A TIMELINE (SPEC-VT; docs/research/
 * vt-design-2026-12.md section 6). The state at time t is the base document
 * with every cue at or before t applied ({@code nome.morph}); a frame is page
 * 1 of that state on the frame medium. Everything the timeline means is kin's:
 * this class keeps arenas, copies them and hands them to the ordinary
 * pipeline. Safe for concurrent use; batches run one at a time.
 */
public final class Scene {
    /** How many event groups apart a scene keeps checkpoints (design 6.1). */
    private static final int EVERY = 16;
    private static final java.nio.charset.Charset U = StandardCharsets.UTF_8;

    /** The walk's tree: the arenas, the origin table (VT-6) and the undo log the spans' ends read (VT-8). */
    private static final class State {
        int count;
        Port.Cells nodes = Port.newCells(), attrs = Port.newCells(), text = Port.newCells(), org = Port.newCells(),
            undo = Port.newCells();

        State copy() {
            State c = new State();
            c.count = count;
            Morph.vtCopy(nodes, c.nodes);
            Morph.vtCopy(attrs, c.attrs);
            Morph.vtCopy(text, c.text);
            Morph.vtCopy(org, c.org);
            Morph.vtCopy(undo, c.undo);
            return c;
        }
    }

    private boolean apply(State w, int to, Port.Bytes diag, Port.Bytes ref) {
        return Morph.vtApply(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
            w.count, to, w.org, w.undo, diag, strict, ref) >= 0;
    }

    private static final class FrameEngine {
        final Engine e;
        final Medium m;
        FrameEngine(Engine e, Medium m) { this.e = e; this.m = m; }
    }

    private final Engine e;
    private final int doc;
    private final boolean quirks, prepended;
    private final int strict;
    private boolean has;
    private int width, height;
    private final Port.Bytes body = Port.newBytes();
    private final Port.Cells t = Port.newCells(), hd = Port.newCells(), cue = Port.newCells(),
        order = Port.newCells(), marks = Port.newCells();
    private final List<Diagnostic> diags = new ArrayList<>();
    private String refusal = "";
    // A frame's content has run past its first page, which diagnostics() then
    // says once (`vt-frame-overflow`, VT-35).
    private boolean overflowed;
    private final Object lock = new Object();
    // checkpoints, by event count, the first the base (count 0); work is the
    // walk's live state, kept across batches (VT-27).
    private final List<State> checkpoints = new ArrayList<>();
    private State work;
    private final Map<String, FrameEngine> engines = new java.util.HashMap<>();

    Scene(Engine e, String source, String timeline) {
        this.e = e;
        String rc = e.registryComment();
        TreeBuilder tb = TreeBuilder.compileHtml((rc + source).getBytes(U));
        this.doc = tb.doc;
        this.quirks = tb.quirks;
        this.prepended = !rc.isEmpty();
        this.strict = e.cfg.vtStrict ? 1 : 0;
        String tl = timeline != null ? timeline : e.cfg.vtTimeline;
        byte[] explicit = tl == null ? new byte[0] : tl.getBytes(U);
        Port.Bytes diag = Port.newBytes(), ref = Port.newBytes();
        Port.Cells facts = Port.newCells();
        Object[] loaded = e.cfg.sceneLoads(tb, explicit, tl == null ? 0 : 1);
        int r = Morph.vtPrepare(tb.nodes, tb.attrs, tb.text, tb.doc, source.getBytes(U), explicit, tl == null ? 0 : 1,
            (Port.Bytes) loaded[0], (Port.Cells) loaded[1], diag, ref, facts, body, t, hd, marks, cue, order);
        State base = new State();
        base.nodes = tb.nodes; base.attrs = tb.attrs; base.text = tb.text;
        checkpoints.add(base);
        if (r == 0) {
            has = true;
            width = Port.cellsAt(facts, Morph.mfWidth());
            height = Port.cellsAt(facts, Morph.mfHeight());
            // THE SCENE'S WARNINGS ARE EVERY EVENT'S (VT-29), so the creation walk
            // applies them all, and keeps a checkpoint every EVERY groups.
            State w = base.copy();
            Port.Cells groups = Port.newCells();
            Morph.vtGroupEnds(cue, order, groups);
            for (int g = 0; g < Port.cellsLen(groups); g++) {
                int to = Port.cellsAt(groups, g);
                if (!apply(w, to, diag, ref)) {
                    r = -1;
                    break;
                }
                w.count = to;
                if ((g + 1) % EVERY == 0) checkpoints.add(w.copy());
            }
        }
        if (r < 0) refusal = new String(Port.bytesBlob(ref), U);
        parseDiagnostics(diag);
        if (width <= 0 || height <= 0) { width = e.cfg.vtWidth; height = e.cfg.vtHeight; }
        if (width <= 0 || height <= 0) { width = 1920; height = 1080; }
    }

    private void parseDiagnostics(Port.Bytes diag) {
        for (String line : new String(Port.bytesBlob(diag), U).split("\n", -1)) {
            String[] f = line.split("\t", 7);
            if (f.length < 7) continue;
            diags.add(new Diagnostic(f[1], f[0], f[6], f[2], f[3], atoi(f[4]), atoi(f[5])));
        }
    }

    private static int atoi(String s) {
        try { return Integer.parseInt(s); } catch (NumberFormatException x) { return 0; }
    }

    /**
     * Every timeline diagnostic, errors first in file order, and after the first
     * frame whose content ran past its page, {@code vt-frame-overflow}.
     */
    public List<Diagnostic> diagnostics() {
        synchronized (lock) { return new ArrayList<>(diags); }
    }

    /** The scene's authored size in CSS px: the timeline's {@code size}, the {@code frame-size} setting, or 1920x1080. */
    public int[] size() { return new int[] {width, height}; }

    private void refused() {
        if (!refusal.isEmpty()) throw new IllegalArgumentException(refusal);
    }

    /** The timeline in canonical form (design 6.6), which {@code nome timeline fmt} writes; it refuses a timeline with errors. */
    public String canonical() {
        return NomeException.guard(() -> {
            refused();
            if (!has) throw new IllegalArgumentException("vt-json: the scene has no timeline");
            Port.Bytes b = Port.newBytes(), ref = Port.newBytes();
            if (Morph.vtCanonical(Port.bytesBlob(body), b, ref) != 1)
                throw new IllegalArgumentException(new String(Port.bytesBlob(ref), U));
            return new String(Port.bytesBlob(b), U);
        });
    }

    /** Moves the walk to {@code count} events and answers a copy of the tree. */
    private TreeBuilder stateAt(int count) {
        State w = work;
        // THE NEAREST CHECKPOINT AT OR BEFORE THE TARGET, unless the live state is
        // already nearer (VT-27).
        State cp = null;
        for (State c : checkpoints) if (c.count <= count) cp = c;
        if (w == null || w.count > count || w.count < cp.count) w = cp.copy();
        if (w.count < count) {
            Port.Bytes diag = Port.newBytes(), ref = Port.newBytes();
            if (!apply(w, count, diag, ref))
                throw new IllegalArgumentException(new String(Port.bytesBlob(ref), U));
            w.count = count;
        }
        work = w;
        State c = w.copy();
        return new TreeBuilder(c.nodes, c.attrs, c.text, doc, quirks);
    }

    private int due(Time at) {
        return Morph.vtDue(cue, order, at.text.getBytes(U));
    }

    /**
     * The frame engine for one batch's settings (VT-26): the scene's engine with
     * those settings, the scene medium ({@code sk-scene}), the frame's page and
     * the output scale.
     */
    private FrameEngine engineFor(Map<String, String> set, boolean format) {
        List<String> names = new ArrayList<>(set == null ? List.<String>of() : set.keySet());
        java.util.Collections.sort(names);
        StringBuilder key = new StringBuilder(String.valueOf(format));
        for (String n : names) key.append('\0').append(n).append('\0').append(set.get(n));
        FrameEngine se = engines.get(key.toString());
        if (se != null) return se;
        Engine.Config c = e.cfg.copy();
        if (format) c.settings.put(Settings.skOutputFormat(), 1);
        for (String n : names) c.setting(n, set.get(n));
        // A FRAME'S TREE IS MORPHED BY THE SCENE, never again by `time`.
        c.vtTime = "";
        if (!c.vtScale.isEmpty()) {
            Port.Bytes ref = Port.newBytes();
            int dpi = Morph.vtOutputDpi(c.vtScale.getBytes(U), width, height, ref);
            if (dpi < 0) throw new IllegalArgumentException(new String(Port.bytesBlob(ref), U));
            c.settings.put(Settings.skRasterDpi(), dpi);
        }
        c.settings.put(Settings.skScene(), 1);
        c.sheet("@page{size:" + width + "px " + height + "px;margin:0}", 0);
        se = new FrameEngine(new Engine(c), new Medium(width * 64, height * 64, height * 64, Wm.wmHorizontalTb(), Wm.wmLtr()));
        engines.put(key.toString(), se);
        return se;
    }

    /**
     * The morphed document at {@code at}, expanded and resolved under the scene
     * medium: for inspection, or project and emit for a PDF of frame t.
     */
    public Document stateAt(Time at) {
        return NomeException.guard(() -> {
            synchronized (lock) {
                refused();
                FrameEngine se = engineFor(null, false);
                TreeBuilder tb = stateAt(due(at));
                try (var scope = se.e.scope()) {
                    Document d = se.e.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
                    d.resolve(se.e);
                    return d;
                }
            }
        });
    }

    /**
     * Frame {@code at}: page 1 of the state at {@code at} on the frame medium.
     * {@code settings} are ordinary setting names and values
     * ({@code output-format} png, the default, svg or pdf; {@code output-scale};
     * {@code raster-dpi}; ...), the same names {@code Config.setting} takes.
     */
    public byte[] renderFrame(Time at, Map<String, String> settings) {
        byte[][] frame = new byte[1][];
        renderFrames(List.of(at), settings, (i, f) -> { frame[0] = f; return false; });
        return frame[0];
    }

    /**
     * Renders every time in {@code times} (any order, repeats allowed) with one
     * settings record, and gives each frame to {@code each} as it finishes, with
     * its index in {@code times}; {@code each} answering true cancels the rest
     * (the callback-cancels pattern of Packs). The first time requested is
     * rendered first, then the rest in time order, walking the scene forward
     * once; times with the same state share one frame. The scene keeps its
     * checkpoints and its live state for the next batch (VT-27).
     */
    public void renderFrames(List<Time> times, Map<String, String> settings, java.util.function.BiPredicate<Integer, byte[]> each) {
        NomeException.guard(() -> {
            synchronized (lock) {
                refused();
                if (times.isEmpty()) return null;
                FrameEngine se = engineFor(settings, true);
                java.util.Map<Integer, List<Integer>> byCount = new java.util.HashMap<>();
                List<Integer> counts = new ArrayList<>();
                for (int i = 0; i < times.size(); i++) {
                    Time at = times.get(i);
                    if (at == null || at.text.isEmpty())
                        throw new IllegalArgumentException("vt-time: a zero Time is not a time; make one with Time.parse");
                    int c = due(at);
                    if (!byCount.containsKey(c)) { counts.add(c); byCount.put(c, new ArrayList<>()); }
                    byCount.get(c).add(i);
                }
                List<Integer> rest = new ArrayList<>(counts.subList(1, counts.size()));
                java.util.Collections.sort(rest);
                List<Integer> all = new ArrayList<>();
                all.add(counts.get(0));
                all.addAll(rest);
                for (int c : all) {
                    byte[] frame = frame(se, c, times.get(byCount.get(c).get(0)));
                    for (int i : byCount.get(c)) if (each.test(i, frame)) return null;
                }
                return null;
            }
        });
    }

    private byte[] frame(FrameEngine se, int count, Time at) {
        TreeBuilder tb = stateAt(count);
        Engine fe = se.e;
        try (var scope = fe.scope()) {
            Document d = fe.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            d.renderOwned = true;
            d.resolve(fe);
            Projection p = fe.project(d, se.m);
            byte[] out = fe.emit(p, d);
            int one = Morph.vtPageOne(out);
            if (one < out.length && !overflowed) {
                overflowed = true;
                Port.Bytes line = Port.newBytes();
                Morph.vtOverflow(at.text.getBytes(U), line);
                parseDiagnostics(line);
            }
            return Arrays.copyOf(out, one);
        }
    }
}
