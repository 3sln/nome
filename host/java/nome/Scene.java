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
public final class Scene implements AutoCloseable {
    /** How many event groups apart a scene keeps checkpoints (design 6.1). */
    private static final int EVERY = 16;
    private static final java.nio.charset.Charset U = StandardCharsets.UTF_8;
    /** What a frame engine emits: the config's output, a PNG, or a sequence's raw frames (VT5). */
    private static final int FRAME_NONE = 0, FRAME_PNG = 1, FRAME_RAW = 2;
    private boolean alphaNoted;
    /** {@code vt-audio-dropped} has been said (VT7). */
    private boolean audioNoted;
    /** The media log, sources, sessions and pictures (VT6). */
    private final SceneMedia media = new SceneMedia();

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

    /** {@link #apply} for the creation walk, which also writes the media log (VT6, {@code vt-apply-media}). */
    private boolean record(State w, int to, Port.Bytes diag, Port.Bytes ref) {
        return Morph.vtApplyMedia(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
            w.count, to, w.org, w.undo, diag, strict, ref, media.ml, media.mk, media.mn) >= 0;
    }

    private static final class FrameEngine {
        final Engine e;
        final Medium m;
        /** The animation ledger after each event count (VT3), folded as frames and facts documents cascade. */
        final Map<Integer, AnimRun.Ledger> ledgers = new java.util.HashMap<>();
        /** The previous state's document at each count's group time, the transitions' before-change style (VT4, VT-133), until its count's ledger is kept. */
        final Map<Integer, Document> snaps = new java.util.HashMap<>();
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
    // The event counts whose `vt-exit-cut` notes are said (VT4).
    private final java.util.Set<Integer> cutSaid = new java.util.HashSet<>();
    private final Object lock = new Object();
    // checkpoints, by event count, the first the base (count 0); work is the
    // walk's live state, kept across batches (VT-27).
    private final List<State> checkpoints = new ArrayList<>();
    private State work;
    private final Map<String, FrameEngine> engines = new java.util.HashMap<>();
    /** Each event group's count ({@code vt-group-ends}), ascending (VT3). */
    private final List<Integer> ends = new ArrayList<>();

    Scene(Engine e, String source, String timeline) {
        this(e, TreeBuilder.compileHtml((e.registryComment() + source).getBytes(U)), source.getBytes(U),
            timeline, !e.registryComment().isEmpty());
    }

    /** A scene of a built, unmorphed tree: the public one's, or the {@code time} setting's own (VT3). */
    Scene(Engine e, TreeBuilder tb, byte[] source, String timeline, boolean prepended) {
        this.e = e;
        this.doc = tb.doc;
        this.quirks = tb.quirks;
        this.prepended = prepended;
        this.strict = e.cfg.vtStrict ? 1 : 0;
        String tl = timeline != null ? timeline : e.cfg.vtTimeline;
        byte[] explicit = tl == null ? new byte[0] : tl.getBytes(U);
        Port.Bytes diag = Port.newBytes(), ref = Port.newBytes();
        Port.Cells facts = Port.newCells();
        Object[] loaded = e.cfg.sceneLoads(tb, explicit, tl == null ? 0 : 1);
        int r = Morph.vtPrepare(tb.nodes, tb.attrs, tb.text, tb.doc, source, explicit, tl == null ? 0 : 1,
            (Port.Bytes) loaded[0], (Port.Cells) loaded[1], diag, ref, facts, body, t, hd, marks, cue, order);
        State base = new State();
        base.nodes = tb.nodes; base.attrs = tb.attrs; base.text = tb.text;
        checkpoints.add(base);
        if (r == 0 || r == 1) media.begin(e.cfg, tb);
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
                ends.add(to);
                if (!record(w, to, diag, ref)) {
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

    private void parseDiagnostics(Port.Bytes diag) { diags.addAll(diagnosticsOf(diag)); }

    private static List<Diagnostic> diagnosticsOf(Port.Bytes diag) {
        List<Diagnostic> out = new ArrayList<>();
        for (String line : new String(Port.bytesBlob(diag), U).split("\n", -1)) {
            String[] f = line.split("\t", 7);
            if (f.length < 7) continue;
            out.add(new Diagnostic(f[1], f[0], f[6], f[2], f[3], atoi(f[4]), atoi(f[5])));
        }
        return out;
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
    private FrameEngine engineFor(Map<String, String> set, int format) {
        // A QUALITY PRESET'S OUTPUT SCALE (VT-72) under the explicit settings:
        // thumbnail and draft pick a raster dpi unless output-scale or raster-dpi is set.
        if (set != null && set.containsKey("quality") && !set.containsKey("output-scale") && !set.containsKey("raster-dpi")) {
            int code = Settings.skQualityOf(set.get("quality").getBytes(U));
            if (code >= 0) {
                set = new java.util.HashMap<>(set);
                set.put("raster-dpi", String.valueOf(Vtseq.vsPresetDpi(code, width)));
            }
        }
        List<String> names = new ArrayList<>(set == null ? List.<String>of() : set.keySet());
        java.util.Collections.sort(names);
        StringBuilder key = new StringBuilder(String.valueOf(format));
        for (String n : names) key.append('\0').append(n).append('\0').append(set.get(n));
        FrameEngine se = engines.get(key.toString());
        if (se != null) return se;
        Engine.Config c = e.cfg.copy();
        if (format == FRAME_PNG) c.settings.put(Settings.skOutputFormat(), 1);
        for (String n : names) c.setting(n, set.get(n));
        // A SEQUENCE'S FRAMES ARE RAW PIXELS (VT-164), whatever output-format says.
        if (format == FRAME_RAW) c.settings.put(Settings.skOutputFormat(), Emitfile.efFrameFormat());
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
                FrameEngine se = engineFor(null, FRAME_NONE);
                int count = due(at);
                try (var scope = se.e.scope()) {
                    while (true) {
                        TreeBuilder tb = stateAt(count);
                        AnimRun r = run(se, count, at, Dom.nodeCount(tb.nodes), false);
                        tb.anim = r;
                        Document d = se.e.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
                        if (r.missing) {
                            satisfy(se, count, r);
                            continue;
                        }
                        keep(se, count, r);
                        noteCuts(count, r);
                        d.resolve(se.e);
                        mediaSetup();
                        attachMedia(se, d, mediaRows(at, frameDpi(se)));
                        return d;
                    }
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
                FrameEngine se = engineFor(settings, FRAME_PNG);
                try (var scope = se.e.scope()) { mediaSetup(); }
                int dpi = frameDpi(se);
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
                    // TWO TIMES SHARE A FRAME when their states are the same
                    // and so is every animation's phase, iteration and
                    // progress (VT3, VT-128); the rest of the count's times
                    // render again.
                    List<Integer> left = byCount.get(c);
                    while (!left.isEmpty()) {
                        Time at = times.get(left.get(0));
                        // AND EVERY PICTURE'S: the media rows (VT6) end the
                        // print, so two times of one group share a frame only
                        // when each video shows the same picture.
                        Port.Cells firstRows = mediaRows(at, dpi);
                        byte[] frame = frame(se, c, at, firstRows);
                        List<Integer> same = new ArrayList<>(), others = new ArrayList<>();
                        AnimRun.Ledger l = se.ledgers.get(c);
                        Port.Cells first = fingerprint(l, at, firstRows);
                        for (int i : left) {
                            Time ti = times.get(i);
                            Port.Cells print = i == left.get(0) ? first : fingerprint(l, ti, mediaRows(ti, dpi));
                            if (Animate.amSame(first, print) == 1) same.add(i);
                            else others.add(i);
                        }
                        for (int i : same) if (each.test(i, frame)) return null;
                        left = others;
                    }
                }
                return null;
            }
        });
    }

    /** A frame's fingerprint: its animations' (none without a ledger) and then its media rows (VT6). */
    private static Port.Cells fingerprint(AnimRun.Ledger l, Time at, Port.Cells rows) {
        Port.Cells print = l == null ? Port.newCells() : AnimRun.print(l, at);
        Port.cellsAppend(print, rows, 0, Port.cellsLen(rows));
        return print;
    }

    /** A frame engine's raster dpi. */
    private static int frameDpi(FrameEngine se) {
        Integer d = se.e.cfg.settings.get(Settings.skRasterDpi());
        return d == null ? 96 : d;
    }

    // ------------------------------------------------------------ VT6: media

    /**
     * Opens every source the log names, once a scene (VT-181): the Resource
     * port loads its bytes and the decoder opens them. With no decoder nothing
     * is loaded. A decoder that fails is {@code media-decoder-failed} and the
     * setup runs again at the next render. Call under the scene's lock and an
     * engine scope.
     */
    private void mediaSetup() {
        SceneMedia m = media;
        if (m.ready) return;
        MediaDecoder dec = e.cfg.decoder;
        Port.Cells srcs = Port.newCells();
        Vtmedia.vmSources(m.ml, srcs);
        if (dec != null && Port.cellsLen(srcs) > 0) {
            Resources res = new Resources(m.base);
            for (int i = 0; i < e.cfg.resolverScheme.size(); i++) res.resolver(e.cfg.resolverScheme.get(i), e.cfg.resolverFn.get(i));
            for (int i = 0; i < Port.cellsLen(srcs); i++) {
                int line = Port.cellsAt(srcs, i);
                if (m.sessions.containsKey(line)) continue;
                Port.Bytes ub = Port.newBytes();
                Vtmedia.vmLine(m.mn, line, ub);
                String url = new String(Port.bytesBlob(ub), U);
                Resources.Outcome o = res.get(url);
                if (o.kind != Resources.FOUND) {
                    Vtmedia.vmSourcePut(m.msrc, line, Vtmedia.vsFailed(), o.kind, new byte[0], 0, 0, 0);
                    continue;
                }
                MediaDecoder.Session sess;
                try { sess = dec.open(o.bytes, url); }
                catch (Exception x) {
                    throw new IllegalStateException("media-decoder-failed: the `" + dec.name() + "` decoder could not open " + url + ": " + SceneMedia.why(x));
                }
                if (sess == null)
                    throw new IllegalStateException("media-decoder-failed: the `" + dec.name() + "` decoder opened " + url + " as nothing");
                m.sessions.put(line, sess);
                MediaDecoder.Info info;
                try { info = sess.info(); }
                catch (Exception x) {
                    throw new IllegalStateException("media-decoder-failed: the `" + dec.name() + "` decoder could not open " + url + ": " + SceneMedia.why(x));
                }
                String dur = info.duration == null ? "" : info.duration.text;
                if (Vtmedia.vmSourcePut(m.msrc, line, Vtmedia.vsOpen(), 0, dur.getBytes(U), info.width, info.height, info.hasAudio ? 1 : 0) != 1)
                    throw new IllegalStateException("media-decoder-failed: the `" + dec.name() + "` decoder gave " + url + " the duration `" + dur + "`, which is not a time");
            }
        }
        Port.Bytes notes = Port.newBytes();
        Vtmedia.vmNotes(m.ml, m.msrc, m.mn, notes);
        parseDiagnostics(notes);
        m.ready = true;
    }

    /** The pictures of time {@code at} at raster dpi ({@code vm-frames}): a row a connected {@code <video>} with a source; the frame's media fingerprint. */
    private Port.Cells mediaRows(Time at, int dpi) {
        Port.Cells rows = Port.newCells();
        long[] r = AnimRun.rational(at.text);
        Vtmedia.vmFrames(media.ml, media.msrc, r[0], r[1], dpi, rows);
        return rows;
    }

    /**
     * Gives each {@code <video>} of {@code rows} its picture in {@code d}
     * (SPEC-VT 4.3): the poster while the show-poster flag is set and it has
     * one, else the decoder's frame at its position, else the poster, else
     * nothing. Call in the engine's scope.
     */
    private void attachMedia(FrameEngine se, Document d, Port.Cells rows) {
        int stride = Vtmedia.vfStride();
        for (int r = 0; r + stride <= Port.cellsLen(rows); r += stride) {
            int el = Port.cellsAt(rows, r);
            if (Port.cellsAt(rows, r + 3) != 1) continue;
            if (Port.cellsAt(rows, r + 1) == 1 && d.images.get(el) != null && !d.images.get(el).kind.isEmpty()) continue;
            Image im = media.picture(se.e.cfg.decoder, rows, r);
            if (im == null) continue;
            d.images.put(el, im);
            d.imgDensity.put(el, Srcset.ssOne());
        }
    }

    /**
     * Closes the scene's media sessions (a scene made with a MediaDecoder
     * holds one a source); the scene renders again after it, reopening them.
     * Throws {@code media-decoder-failed} when a session failed to close (the
     * rest are closed).
     */
    @Override
    public void close() {
        NomeException.guard(() -> {
            synchronized (lock) {
                String errs = media.close();
                if (!errs.isEmpty()) throw new IllegalStateException("media-decoder-failed: closing: " + errs);
                return null;
            }
        });
    }

    /** The event count of the group before {@code count}'s: -1 for the base document (count 0), 0 for the first group. */
    private int prevCount(int count) {
        if (count <= 0) return -1;
        int prev = 0;
        for (int c : ends) if (c < count) prev = c;
        return prev;
    }

    /** The animation run of the state at {@code count} rendered at {@code at} (VT3). */
    private AnimRun run(FrameEngine se, int count, Time at, int fixed, boolean facts) {
        long[] t = AnimRun.rational(at.text);
        Port.Cells gt = Port.newCells();
        Morph.vtGroupTime(cue, order, count, gt);
        AnimRun r = new AnimRun();
        r.tn = t[0];
        r.td = t[1];
        r.fixed = fixed;
        r.gn = Vtime.vtNum(gt, 0);
        r.gd = Vtime.vtDen(gt, 0);
        r.facts = facts;
        if (!facts) r.use = se.ledgers.get(count);
        if (r.use == null) {
            int prev = prevCount(count);
            if (prev >= 0) {
                r.prev = se.ledgers.get(prev);
                r.want = r.prev == null;
            }
            r.snap = se.snaps.get(count);
        }
        return r;
    }

    private static void keep(FrameEngine se, int count, AnimRun r) {
        if (r.folded != null) {
            se.ledgers.put(count, r.folded);
            se.snaps.remove(count);
        }
    }

    /** Says, once a count, the group's {@code remove} cues that ended a running animation or transition ({@code vt-exit-cut}, VT-142). */
    private void noteCuts(int count, AnimRun r) {
        if (r.cuts == 0 || !cutSaid.add(count)) return;
        Port.Bytes line = Port.newBytes();
        Morph.vtExitCut(body, t, hd, cue, order, prevCount(count), count, line);
        parseDiagnostics(line);
    }

    /** Makes what a run found missing (VT4): the previous group's ledger, or the previous state's document at the group's time. */
    private void satisfy(FrameEngine se, int count, AnimRun r) {
        if (r.want) ledgersTo(se, prevCount(count));
        if (r.needSnap) snapshot(se, count);
    }

    /** The previous state's document at {@code count}'s group time, its animations and transitions evaluated there: the before-change style of {@code count}'s transitions (css-transitions-1 3). */
    private void snapshot(FrameEngine se, int count) {
        int prev = prevCount(count);
        ledgersTo(se, prev);
        Port.Cells gt = Port.newCells();
        Morph.vtGroupTime(cue, order, count, gt);
        TreeBuilder tb = stateAt(prev);
        AnimRun r = new AnimRun();
        r.tn = Vtime.vtNum(gt, 0);
        r.td = Vtime.vtDen(gt, 0);
        r.fixed = Dom.nodeCount(tb.nodes);
        r.use = se.ledgers.get(prev);
        tb.anim = r;
        try (var scope = se.e.scope()) {
            se.snaps.put(count, se.e.expandBuilt(tb, prepended, false, false, new Engine.GenMemo()));
        }
    }

    /** Folds every group's ledger up to {@code count} that no frame has: each state cascaded for its facts alone, in event order. */
    private void ledgersTo(FrameEngine se, int count) {
        List<Integer> chain = new ArrayList<>();
        for (int c = count; c >= 0 && !se.ledgers.containsKey(c); c = prevCount(c)) chain.add(c);
        for (int k = chain.size() - 1; k >= 0; k--) {
            int c = chain.get(k);
            TreeBuilder tb = stateAt(c);
            AnimRun r = run(se, c, new Time("0s"), Dom.nodeCount(tb.nodes), true);
            tb.anim = r;
            try (var scope = se.e.scope()) {
                se.e.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
            }
            keep(se, c, r);
            if (r.needSnap) {
                // THE TRANSITIONS' BEFORE-CHANGE STYLE, then the fold again.
                snapshot(se, c);
                k++;
                continue;
            }
            noteCuts(c, r);
            // A STATE THAT NEITHER ANIMATES NOR TRANSITIONS folds nothing:
            // its ledger is empty.
            se.ledgers.putIfAbsent(c, new AnimRun.Ledger());
        }
    }

    /** The {@code time} setting's run of this scene's document at {@code at}, or null when it has no timeline to start animations. */
    AnimRun timeRun(Time at) {
        if (!has || !refusal.isEmpty()) return null;
        synchronized (lock) {
            FrameEngine se = engineFor(null, FRAME_NONE);
            int count = due(at);
            ledgersTo(se, count);
            return run(se, count, at, 0, false);
        }
    }

    private byte[] frame(FrameEngine se, int count, Time at, Port.Cells rows) {
        Engine fe = se.e;
        try (var scope = fe.scope()) {
            Document d;
            while (true) {
                TreeBuilder tb = stateAt(count);
                AnimRun r = run(se, count, at, Dom.nodeCount(tb.nodes), false);
                tb.anim = r;
                d = fe.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
                if (!r.missing) {
                    keep(se, count, r);
                    noteCuts(count, r);
                    break;
                }
                satisfy(se, count, r);
            }
            d.renderOwned = true;
            d.resolve(fe);
            attachMedia(se, d, rows);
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

    // ------------------------------------------------------------ VT5: sequences

    /** A picture of a planned sequence: its first frame, span, event count and time. */
    private record Pic(int index, int span, int count, Time time, Port.Cells media) {}

    /**
     * Renders {@code seq} and gives each picture to {@code each}, in order:
     * premultiplied RGBA8, with its span and damage.
     */
    public void frames(Sequence seq, Map<String, String> settings, java.util.function.Consumer<Encoder.Picture> each) {
        NomeException.guard(() -> {
            sequence(seq, settings, List.of("rgba8"), AUDIO_NONE, info -> {}, each);
            return null;
        });
    }

    /** Renders {@code seq} through {@code enc} into {@code out}; answers what the encoder wrote. */
    public long encode(Sequence seq, Map<String, String> settings, Encoder enc, java.io.OutputStream out) {
        return NomeException.guard(() -> {
            if (enc == null) throw new IllegalArgumentException("vt-encoder-required: a sequence needs an encoder; a library never picks one (Encoder.builtin names nome's)");
            String name = enc.name();
            Encoder.Capabilities caps = enc.capabilities();
            Encoder.Session[] session = new Encoder.Session[1];
            boolean[] straight = {false};
            java.util.function.Function<Exception, RuntimeException> failed = x -> new IllegalStateException(
                "encoder-failed: the `" + name + "` encoder failed: " + x.getMessage());
            sequence(seq, settings, caps.formats, caps.audio ? AUDIO_TAKEN : AUDIO_DROPPED, info -> {
                straight[0] = Vtenc.veStraight(info.format.name.getBytes(U)) == 1;
                try { session[0] = enc.open(info, out); } catch (Exception x) { throw failed.apply(x); }
                if (session[0] == null) throw failed.apply(new IllegalStateException("open answered no session"));
                session[0].notice(info.width + "x" + info.height + " at " + info.fps + " fps, " + info.frames + " frames in " + info.pictures + " pictures");
            }, p -> {
                if (!caps.alpha) alphaDropped(p.pixels);
                Encoder.Picture q = p;
                if (straight[0]) {
                    Port.Bytes s = Port.newBytes();
                    Vtenc.veUnpremultiply(p.pixels, s);
                    q = new Encoder.Picture(p.index, p.span, p.time, p.width, p.height, Port.bytesBlob(s), p.damage);
                }
                try { session[0].frame(q); } catch (Exception x) { throw failed.apply(x); }
            });
            try { return session[0].finish(); } catch (Exception x) { throw failed.apply(x); }
        });
    }

    /**
     * Seq's audio plan with every source's bytes: what an encoder that takes
     * audio is opened with. It renders no frame (VT7).
     */
    public Encoder.AudioPlan audio(Sequence seq) {
        return NomeException.guard(() -> {
            synchronized (lock) {
                refused();
                FrameEngine se = engineFor(null, FRAME_RAW);
                try (var scope = se.e.scope()) {
                    mediaSetup();
                    Port.Cells plan = Port.newCells();
                    Port.Bytes ref = Port.newBytes();
                    if (Vtseq.vsPlan(seq.range.getBytes(U), seq.fps.getBytes(U), Port.bytesBlob(body), t, hd, marks, cue, order, plan, ref) < 0)
                        throw new IllegalArgumentException(new String(Port.bytesBlob(ref), U));
                    return audioPlan(plan, true, new Port.Cells[1]);
                }
            }
        });
    }

    /**
     * The audio plan of a sequence plan; with blobs, each source's bytes loaded
     * (a source that no longer loads is marked failed, its {@code vt-media-load}
     * said, and the plan made again without it). {@code kept} gets kin's plan.
     * Call under the scene's lock and an engine scope.
     */
    private Encoder.AudioPlan audioPlan(Port.Cells seq, boolean blobs, Port.Cells[] kept) {
        SceneMedia m = media;
        while (true) {
            Port.Cells plan = Port.newCells(), srcs = Port.newCells();
            Vtaudio.vaPlan(m.ml, m.msrc, seq, Vtaudio.vaDefaultRate(), plan, srcs);
            Port.Bytes text = Port.newBytes();
            Vtaudio.vaSpanText(plan, 0, text);
            Time start = new Time(new String(Port.bytesBlob(text), U));
            Vtaudio.vaSpanText(plan, 1, text);
            Time duration = new Time(new String(Port.bytesBlob(text), U));
            List<Encoder.AudioSource> sources = new ArrayList<>();
            Resources res = null;
            boolean failed = false;
            for (int i = 0; i < Port.cellsLen(srcs); i++) {
                Port.Bytes url = Port.newBytes(), file = Port.newBytes();
                Vtaudio.vaSourceUrl(srcs, m.mn, i, url);
                Vtaudio.vaSourceFile(srcs, m.mn, i, file);
                String u = new String(Port.bytesBlob(url), U);
                byte[] blob = null;
                if (blobs) {
                    if (res == null) {
                        res = new Resources(m.base);
                        for (int k = 0; k < e.cfg.resolverScheme.size(); k++) res.resolver(e.cfg.resolverScheme.get(k), e.cfg.resolverFn.get(k));
                    }
                    Resources.Outcome o = res.get(u);
                    if (o.kind != Resources.FOUND) {
                        Vtmedia.vmSourcePut(m.msrc, Port.cellsAt(srcs, i), Vtmedia.vsFailed(), o.kind, new byte[0], 0, 0, 0);
                        failed = true;
                        continue;
                    }
                    blob = o.bytes;
                }
                sources.add(new Encoder.AudioSource(u, new String(Port.bytesBlob(file), U), blob));
            }
            if (failed) {
                mediaNotesAgain();
                continue;
            }
            List<Encoder.AudioSegment> segments = new ArrayList<>();
            for (int r = 0; r < Vtaudio.vaCount(plan); r++) {
                String tag = Vtaudio.vaAt(plan, r, Vtaudio.vafKind()) == 1 ? "video" : "audio";
                Vtaudio.vaIdText(plan, m.mn, r, text);
                String id = new String(Port.bytesBlob(text), U);
                Time[] times = new Time[4];
                for (int k = 0; k < 4; k++) {
                    Vtaudio.vaTimeText(plan, r, k, text);
                    times[k] = new Time(new String(Port.bytesBlob(text), U));
                }
                Vtaudio.vaValueText(plan, r, 0, text);
                String rate = new String(Port.bytesBlob(text), U);
                Vtaudio.vaValueText(plan, r, 1, text);
                String gain = new String(Port.bytesBlob(text), U);
                segments.add(new Encoder.AudioSegment(Vtaudio.vaAt(plan, r, Vtaudio.vafElement()), tag, id,
                    Vtaudio.vaAt(plan, r, Vtaudio.vafSource()), Vtaudio.vaAt(plan, r, Vtaudio.vafMuted()) == 1,
                    times[0], times[1], times[2], times[3], rate, gain,
                    Vtaudio.vaSample(plan, r, 0), Vtaudio.vaSample(plan, r, 1), Vtaudio.vaSample(plan, r, 2), Vtaudio.vaSample(plan, r, 3)));
            }
            Port.Bytes js = Port.newBytes();
            Vtaudio.vaJson(plan, srcs, m.mn, js);
            kept[0] = plan;
            return new Encoder.AudioPlan(Vtaudio.vaRate(plan), Vtaudio.vaChannels(), "stereo", start, duration,
                Vtaudio.vaSamples(plan), sources, segments, new String(Port.bytesBlob(js), U));
        }
    }

    /** Adds the media warnings not yet said (a source the audio plan could not load after the setup had). */
    private void mediaNotesAgain() {
        Port.Bytes notes = Port.newBytes();
        Vtmedia.vmNotes(media.ml, media.msrc, media.mn, notes);
        for (Diagnostic d : diagnosticsOf(notes)) {
            boolean seen = false;
            for (Diagnostic x : diags) if (x.name.equals(d.name) && x.message.equals(d.message)) { seen = true; break; }
            if (!seen) diags.add(d);
        }
    }

    /** Says, once a scene, that an encoder that takes no audio was given a sequence with sound ({@code vt-audio-dropped}, kin's words). */
    private void audioDropped(Port.Cells plan) {
        if (audioNoted || plan == null) return;
        Port.Bytes line = Port.newBytes();
        if (Vtaudio.vaDropped(plan, line) == 1) {
            audioNoted = true;
            parseDiagnostics(line);
        }
    }

    private void alphaDropped(byte[] px) {
        if (alphaNoted) return;
        for (int i = 3; i < px.length; i += 4) {
            if ((px[i] & 255) != 255) {
                alphaNoted = true;
                diags.add(new Diagnostic("vt-alpha-dropped", "warning",
                    "the encoder keeps no alpha, and a frame has transparency; it is composited as the encoder does", "", "", 0, 0));
                return;
            }
        }
    }

    // What a sequence does with its audio plan (VT7): hand it over without bytes
    // (frames), load every source's bytes (an encoder that takes audio), or say
    // vt-audio-dropped when it has sound (one that does not).
    private static final int AUDIO_NONE = 0, AUDIO_TAKEN = 1, AUDIO_DROPPED = 2;

    private void sequence(Sequence seq, Map<String, String> set, List<String> formats, int audio,
                          java.util.function.Consumer<Encoder.StreamInfo> open, java.util.function.Consumer<Encoder.Picture> each) {
        synchronized (lock) {
            refused();
            // THE ENGINE FIRST: its limits (`frames`) are in force only in its scope.
            FrameEngine se = engineFor(set, FRAME_RAW);
            Port.Cells plan = Port.newCells();
            Port.Bytes ref = Port.newBytes();
            int count;
            try (var scope = se.e.scope()) {
                count = Vtseq.vsPlan(seq.range.getBytes(U), seq.fps.getBytes(U), Port.bytesBlob(body), t, hd, marks, cue, order, plan, ref);
            }
            if (count < 0) throw new IllegalArgumentException(new String(Port.bytesBlob(ref), U));
            Encoder.FrameFormat format = null;
            for (String f : formats) if ((format = Encoder.FrameFormat.of(f)) != null) break;
            if (format == null) throw new IllegalArgumentException("encoder-format: the encoder takes none of the frame formats nome makes (" + formats + "); nome makes rgba8 and rgba8-straight");
            Integer d = se.e.cfg.settings.get(Settings.skRasterDpi());
            int dpi = d == null ? 96 : d;
            int w = Vtseq.vsRasterSize(width, dpi), h = Vtseq.vsRasterSize(height, dpi);
            List<Pic> pics = new ArrayList<>();
            Port.Cells last = null;
            try (var scope = se.e.scope()) { mediaSetup(); }
            for (int i = 0; i < count; i++) {
                Port.Bytes text = Port.newBytes();
                if (Vtseq.vsTime(plan, i, text) != 1) throw new IllegalArgumentException("vt-range: a frame of the range is past the times nome holds exactly");
                Time at = new Time(new String(Port.bytesBlob(text), U));
                int c = due(at);
                if (!se.ledgers.containsKey(c)) ledgersTo(se, c);
                Port.Cells rows = mediaRows(at, dpi);
                Port.Cells print = fingerprint(se.ledgers.get(c), at, rows);
                if (!pics.isEmpty() && pics.get(pics.size() - 1).count() == c && Animate.amSame(last, print) == 1) {
                    Pic p = pics.remove(pics.size() - 1);
                    pics.add(new Pic(p.index(), p.span() + 1, p.count(), p.time(), p.media()));
                    continue;
                }
                pics.add(new Pic(i, 1, c, at, rows));
                last = print;
            }
            Encoder.AudioPlan sound;
            try (var scope = se.e.scope()) {
                Port.Cells[] cells = new Port.Cells[1];
                sound = audioPlan(plan, audio == AUDIO_TAKEN, cells);
                if (audio == AUDIO_DROPPED) audioDropped(cells[0]);
            }
            Port.Bytes rate = Port.newBytes(), start = Port.newBytes(), length = Port.newBytes();
            Vtseq.vsRateText(plan, rate);
            Vtseq.vsStartText(plan, start);
            Vtseq.vsDurationText(plan, length);
            open.accept(new Encoder.StreamInfo(w, h, new String(Port.bytesBlob(rate), U), new Time(new String(Port.bytesBlob(start), U)),
                new Time(new String(Port.bytesBlob(length), U)), count, pics.size(), dpi, format, sound));
            Port.FrameHistory history = new Port.FrameHistory(1);
            for (int k = 0; k < pics.size(); k++) {
                Pic p = pics.get(k);
                byte[] raw = seqFrame(se, p, history);
                java.nio.ByteBuffer b = java.nio.ByteBuffer.wrap(raw).order(java.nio.ByteOrder.LITTLE_ENDIAN);
                if (raw.length < 20 || b.getInt(0) != Emitfile.efFrameMagic()) throw new IllegalStateException("internal: a sequence frame is not a raw frame");
                if (b.getInt(4) != w || b.getInt(8) != h) throw new IllegalStateException("internal: a sequence frame is not the planned size");
                int regions = b.getInt(16), at = 20;
                RasterRect[] damage = null;
                if (regions >= 0) {
                    damage = new RasterRect[regions];
                    for (int r = 0; r < regions; r++, at += 16) damage[r] = new RasterRect(b.getInt(at), b.getInt(at + 4), b.getInt(at + 8), b.getInt(at + 12));
                }
                if (k == 0) damage = null;
                byte[] px = Arrays.copyOfRange(raw, at, at + w * h * 4);
                each.accept(new Encoder.Picture(p.index(), p.span(), p.time(), w, h, px, damage));
            }
        }
    }

    /** One picture drawn as the next frame of chain {@code history}: the raw frame. */
    private byte[] seqFrame(FrameEngine se, Pic p, Port.FrameHistory history) {
        Engine fe = se.e;
        try (var scope = fe.scope()) {
            history.frame++;
            Port.FrameHistory was = Port.installFrameHistory(history);
            try {
                TreeBuilder tb = stateAt(p.count());
                AnimRun r = run(se, p.count(), p.time(), Dom.nodeCount(tb.nodes), false);
                tb.anim = r;
                Document d = fe.expandBuilt(tb, prepended, false, false, new Engine.GenMemo());
                if (r.missing) throw new IllegalStateException("internal: a sequence frame's animation ledger was not planned");
                d.renderOwned = true;
                d.resolve(fe);
                attachMedia(se, d, p.media());
                Projection pr = fe.project(d, se.m);
                byte[] out = fe.emit(pr, d);
                if (out.length >= 16 && java.nio.ByteBuffer.wrap(out).order(java.nio.ByteOrder.LITTLE_ENDIAN).getInt(12) > 1 && !overflowed) {
                    overflowed = true;
                    Port.Bytes line = Port.newBytes();
                    Morph.vtOverflow(p.time().text.getBytes(U), line);
                    parseDiagnostics(line);
                }
                return out;
            } finally {
                Port.installFrameHistory(was);
            }
        }
    }
}
