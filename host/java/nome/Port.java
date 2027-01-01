// The Java half of nome's host ports.
//
// @kin:link:ns: nome.port

package com._3sln.nome;

import java.nio.charset.StandardCharsets;

final class Port {
    // @kin:link:form:utf8-len: {:template "Port.utf8Len({0})" :arity 1}
    public static int utf8Len(String s) {
        return s.getBytes(StandardCharsets.UTF_8).length;
    }

    // @kin:link:form:blob-len: {:template "Port.blobLen({0})" :arity 1}
    public static int blobLen(byte[] b) {
        return b.length;
    }

    // @kin:link:form:blob-slice: {:template "Port.blobSlice({0}, {1}, {2})" :arity 3}
    public static byte[] blobSlice(byte[] b, int from, int to) {
        return java.util.Arrays.copyOfRange(b, from, to);
    }

    // @kin:link:form:blob-u8: {:template "Port.blobU8({0}, {1})" :arity 2}
    //
    // `& 0xFF` IS JAVA'S ALONE. Its `byte` is signed, so `b[i]` is -1 where
    // every other target reads 255 -- and a kin source that had to know that
    // would be a kin source that knew which language it was.
    public static int blobU8(byte[] b, int i) {
        return b[i] & 0xFF;
    }

    // @kin:link:form:blob-u16: {:template "Port.blobU16({0}, {1})" :arity 2}
    public static int blobU16(byte[] b, int i) {
        return ((b[i] & 0xFF) << 8) | (b[i + 1] & 0xFF);
    }

    // @kin:link:form:blob-i16: {:template "Port.blobI16({0}, {1})" :arity 2}
    public static int blobI16(byte[] b, int i) {
        return (short) blobU16(b, i);
    }

    // ---------------------------------------------------------- the Cells
    //
    // See the Rust half for why this exists and what the rule is.
    public static final class Cells {
        int[] v = new int[16];
        int n = 0;
    }

    // THE MOST CELLS ONE ARENA HOLDS (D1691): kin's `lk-arena-ceiling`, the
    // same number in all four hosts (see the Go half) -- C#'s
    // `Array.MaxLength`, the smallest array the four can make, and inside the
    // JVM's own. A Cells or Bytes that would grow past it is refused by name;
    // the doubling saturates at it instead of overflowing (an `int` doubled
    // past 2^30 was a negative length, and `cellsReserve`'s loop spun on 0).
    static final int ARENA_CEILING = 2147483591;

    // @kin:link:form:arena-refused: {:template "Port.arenaRefused({0})" :arity 1}
    public static int arenaRefused(long cells) {
        throw new RuntimeException("arena-ceiling: this document needs " + cells + " cells in one arena, past the "
            + ARENA_CEILING + " one arena holds in every host -- render it as smaller documents.");
    }

    // The capacity an arena of `length` grows to so that it holds `need`:
    // doubled, at least 16, at most the ceiling; past the ceiling, refused.
    // D1758: a quarter more, not doubled, from ARENA_GROW_SLOW cells on (see
    // the Rust half).
    static final int ARENA_GROW_SLOW = 1 << 20;

    static int arenaCapacity(int length, long need) {
        if (need > ARENA_CEILING) {
            arenaRefused(need);
        }
        long cap = Math.max(length, 16);
        while (cap < need) {
            cap = cap >= ARENA_GROW_SLOW ? cap + cap / 4 : cap * 2;
        }
        return (int) Math.min(cap, ARENA_CEILING);
    }

    // `nome.lang`'s `cells-reserve` (D1758): room for `want` cells in all,
    // held at once; no cell changes.
    public static void cellsReserveTo(Cells c, int want) {
        if (want > ARENA_CEILING) {
            arenaRefused(want);
        }
        if (want > c.v.length) {
            c.v = java.util.Arrays.copyOf(c.v, want);
        }
    }

    // `nome.lang`'s `cells-trim` (D1758): the storage cut to the length (at
    // least 16), for an arena whose growth is over; no cell changes. A copy,
    // so only where an eighth or more of it is unused.
    public static void cellsTrim(Cells c) {
        int keep = Math.max(c.n, 16);
        if (c.v.length - keep >= 1024 && c.v.length - keep >= c.v.length / 8) {
            c.v = java.util.Arrays.copyOf(c.v, keep);
        }
    }

    public static Cells newCells() {
        return new Cells();
    }

    // @kin:link:form:cells-len: {:template "Port.cellsLen({0})" :arity 1}
    public static int cellsLen(Cells c) {
        return c.n;
    }

    // @kin:link:form:cells-at: {:template "Port.cellsAt({0}, {1})" :arity 2}
    public static int cellsAt(Cells c, int i) {
        if (i < 0 || i >= c.n) {
            throw new IndexOutOfBoundsException(i);
        }
        return c.v[i];
    }

    // @kin:link:form:cells-set: {:template "Port.cellsSet({0}, {1}, {2})" :arity 3}
    public static void cellsSet(Cells c, int i, int v) {
        if (i < 0 || i >= c.n) {
            throw new IndexOutOfBoundsException(i);
        }
        c.v[i] = v;
    }

    // @kin:link:form:cells-push: {:template "Port.cellsPush({0}, {1})" :arity 2}
    public static int cellsPush(Cells c, int v) {
        if (c.n == c.v.length) {
            int[] w = new int[arenaCapacity(c.v.length, (long) c.n + 1)];
            System.arraycopy(c.v, 0, w, 0, c.n);
            c.v = w;
        }
        c.v[c.n] = v;
        return c.n++;
    }

    // @kin:link:form:cells-fill: {:template "Port.cellsFill({0}, {1}, {2})" :arity 3}
    // `n` copies of `v` at once, answering the new length (see port.go).
    public static int cellsFill(Cells c, int n, int v) {
        if (n > 0) {
            cellsReserve(c, n);
            java.util.Arrays.fill(c.v, c.n, c.n + n, v);
            c.n += n;
        }
        return c.n;
    }

    // @kin:link:form:cells-append: {:template "Port.cellsAppend({0}, {1}, {2}, {3})" :arity 4}
    // `from`'s cells at..at+n pushed at once, answering the new length.
    public static int cellsAppend(Cells c, Cells from, int at, int n) {
        if (n > 0) {
            if (at < 0 || at + n > from.n) {
                throw new IndexOutOfBoundsException(at + n);
            }
            cellsReserve(c, n);
            System.arraycopy(from.v, at, c.v, c.n, n);
            c.n += n;
        }
        return c.n;
    }

    private static void cellsReserve(Cells c, int n) {
        if ((long) c.n + n > c.v.length) {
            int[] w = new int[arenaCapacity(c.v.length, (long) c.n + n)];
            System.arraycopy(c.v, 0, w, 0, c.n);
            c.v = w;
        }
    }

    // @kin:link:form:cells-drop: {:template "Port.cellsDrop({0}, {1})" :arity 2}
    public static void cellsDrop(Cells c, int n) {
        if (n < 0 || n > c.n) {
            throw new IndexOutOfBoundsException(n);
        }
        c.n = n;
    }

    // @kin:link:form:cells-release: {:template "Port.cellsRelease({0})" :arity 1}
    // D1633: empty AND its storage given back (see port.go).
    public static void cellsRelease(Cells c) {
        c.v = new int[16];
        c.n = 0;
    }

    // @kin:link:form:cells-swap: {:template "Port.cellsSwap({0}, {1})" :arity 2}
    // D1654: two arenas' contents exchanged, nothing copied (see port.go).
    public static void cellsSwap(Cells a, Cells b) {
        int[] v = a.v;
        int n = a.n;
        a.v = b.v;
        a.n = b.n;
        b.v = v;
        b.n = n;
    }

    // ---------------------------------------------------------- the Bytes
    //
    // HK.0's `Bytes` (`nome.lang`): an owned, growable byte run kin writes and
    // reads. A `Blob` is a `byte[]` of exact length here, so the view is a COPY
    // of the live bytes, taken where it is read.
    public static final class Bytes {
        byte[] v = new byte[16];
        int n = 0;
    }

    public static Bytes newBytes() {
        return new Bytes();
    }

    public static int bytesLen(Bytes b) {
        return b.n;
    }

    public static int bytesAt(Bytes b, int i) {
        if (i < 0 || i >= b.n) {
            throw new IndexOutOfBoundsException(i);
        }
        return b.v[i] & 0xFF;
    }

    public static int bytesPush(Bytes b, int v) {
        if (b.n == b.v.length) {
            b.v = java.util.Arrays.copyOf(b.v, arenaCapacity(b.v.length, (long) b.n + 1));
        }
        b.v[b.n] = (byte) v;
        return b.n++;
    }

    public static int bytesDrop(Bytes b, int n) {
        if (n < 0 || n > b.n) {
            throw new IndexOutOfBoundsException(n);
        }
        b.n = n;
        return n;
    }

    // Borrowed backing array. Read only the first b.n bytes before mutating b.
    static byte[] bytesView(Bytes b) { return b.v; }

    public static byte[] bytesBlob(Bytes b) {
        return java.util.Arrays.copyOf(b.v, b.n);
    }

    // @kin:link:form:sink-i32: {:template "Port.sinkI32({0}, {1})" :arity 2}
    public static void sinkI32(StringBuilder s, int v) {
        s.append(v).append(' ');
    }

    // @kin:link:form:resource-get: {:template "Port.resourceGet({0})" :arity 1 :throws true}
    // THROWS, which on the JVM is the whole of what `:throws true` asks for:
    // an exception unwinds and kin generates nothing at the call. Rust and Go
    // need the propagation written out; here the language already carries it.
    public static byte[] resourceGet(String url) {
        if (url.startsWith("file:")) {
            String path = url.substring(5);
            try {
                return java.nio.file.Files.readAllBytes(java.nio.file.Path.of(path));
            } catch (java.io.IOException e) {
                throw new RuntimeException("file: " + path + ": " + e.getMessage());
            }
        }
        if (url.startsWith("test:")) {
            return url.substring(5).getBytes(StandardCharsets.UTF_8);
        }
        int colon = url.indexOf(':');
        String scheme = colon < 0 ? "" : url.substring(0, colon);
        throw new RuntimeException(
            "no resolver is registered for the `" + scheme + ":` scheme in `" + url
            + "` -- register one, or correct the URL. A scheme nome does not know"
            + " is an error rather than an empty resource.");
    }

    // THE CLOCK AND THE ENTROPY ARE NOT PORTS ANY MORE (D1415). Nothing in
    // kin reads a clock -- the writer takes its dates from the document --
    // and the random bytes encryption needs reach kin in the emission job,
    // read by the host layer (`Engine.Config.entropy`) from the engine's own config
    // rather than from a process-wide `NOME_FIXED_ENTROPY`.

    // @kin:link:form:limit-of: {:template "Port.limitOf({0})" :arity 1}
    public static int limitOf(int kind) {
        Integer had = installedLimits.get().get(kind);
        if (had != null) return had;
        String name = limitName(kind);
        String v = System.getenv("NOME_LIMIT_" + name);
        if (v != null) { try { return Integer.parseInt(v); } catch (NumberFormatException e) {} }
        return limitDefault(kind);
    }

    // @kin:link:form:limit-breach: {:template "Port.limitBreach({0}, {1})" :arity 2}
    public static int limitBreach(int kind,int actual) {return limitBreachAt(kind,actual,limitOf(kind));}
    // @kin:link:form:limit-breach-at: {:template "Port.limitBreachAt({0}, {1}, {2})" :arity 3}
    public static int limitBreachAt(int kind, int actual, int bound) {
        String name = limitName(kind);
        throw new RuntimeException(
            "the " + name.toLowerCase(java.util.Locale.ROOT).replace('_', ' ') + " limit is " + bound
            + " and this document reached " + actual + ". Raise it with NOME_LIMIT_"
            + name + ", or find out why the document needs that much -- a limit is"
            + " a bound on nome, not a statement about the document.");
    }

    // A SETTING IS A CHOICE AND NOT A BOUND, which is why it is a second
    // pair of forms and not a seventh limit. `nome.settings` says which
    // settings exist and what values each one may have; this says what each
    // is called and what it is when nobody said.
    //
    // @kin:link:form:setting-of: {:template "Port.settingOf({0})" :arity 1}

    // ------------------------------------------------------------ the Task port
    //
    // SPEC 6: STRUCTURED FORK/JOIN and not a dependency-graph scheduler, and it is
    // the HOST's and not kin's -- the core never spawns and holds no closures, so
    // there is nothing for kin to submit. What kin does is make the independent
    // units NAMEABLE; the host submits them.
    //
    // THREE RULES, AND THE THIRD IS WHAT THIS SIGNATURE ENFORCES: results are merged
    // IN SUBMISSION ORDER and not completion order, so a caller cannot see
    // completion order even if it wanted to. That is what makes the output
    // independent of scheduling.

    // THE EXECUTOR (PP0, D1472; see Executor and the Go port's note):
    // where a unit runs is the embedder's, through the config; parFor wraps
    // the job so an executor never sees settings, failures or results.

    /** The batch NOME_CASCADE_BATCH asks the cascade for (EW10, D1912): the
     * gates' poke from outside, as NOME_TASKS is; 0 (unset, or not a positive
     * number) is kin's default. The Go half has why. */
    public static int cascadeBatch() {
        String v = System.getenv("NOME_CASCADE_BATCH");
        if (v == null) return 0;
        try {
            long n = Long.parseLong(v.trim());
            return n > 0 && n <= (1L << 30) ? (int) n : 0;
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    /** Whether NOME_TASKS=parallel asks for the stock workers where no executor
     *  is installed: `bb repeat`'s and `bb tasks`'s poke. SERIAL IS THE DEFAULT (SPEC 6). */
    public static boolean tasksParallel() {
        return "parallel".equals(System.getenv("NOME_TASKS"));
    }

    /** The running engine's executor, installed by its stages; null is serial. */
    private static final ThreadLocal<Executor> installedExecutor = new ThreadLocal<>();

    /** Puts an engine's executor in force on this thread and answers the one it replaced. */
    public static Executor installExecutor(Executor e) {
        Executor was = installedExecutor.get();
        if (e == null) installedExecutor.remove(); else installedExecutor.set(e);
        return was;
    }

    // ------------------------------------------------- the raster port (seam v3)
    // B27 RQ8, VT-100..VT-106: an embedder's raster backend draws the raster
    // units `nome.rasterroute` routes to it (by the `quality` tier, its
    // capabilities and frame formats) from tape v3 (`nome.rastertape`), on a
    // session that holds the resources units name, defined once by id. Thin
    // plumbing: words out as little-endian bytes, samples back, a failure
    // raised by name. The SDK's types are the engine layer's; Port compiles
    // without them.

    /** A session as the port drives it; the engine layer adapts the SDK's. */
    public interface RasterPortSession {
        void define(long id, String kind, int w, int h, int flags, byte[] data) throws Exception;
        /** `unit` is `nome.rasterroute`'s header words (0..17 and the regions), `dst` w x h x 4 samples. */
        void render(int[] unit, byte[] tape, byte[] dst) throws Exception;
        void notice(String note);
        void close() throws Exception;
    }

    /** A backend with its capability bits (kin's `rt-cap-of` of each word). */
    public static final class RasterInstall {
        public interface Open { RasterPortSession open() throws Exception; }
        final String name;
        final Open open;
        final boolean serial;
        final long caps;
        public RasterInstall(String name, Open open, boolean serial, long caps) {
            this.name = name; this.open = open; this.serial = serial; this.caps = caps;
        }
    }

    /** A render's use of a backend (VT-104): its session, opened at the first unit, and the ids it holds. */
    public static final class RasterRun {
        final RasterInstall install;
        private RasterPortSession session;
        private boolean opened;
        private String failed;
        private final java.util.HashSet<Long> defined = new java.util.HashSet<>();
        private final Object serial = new Object();
        RasterRun(RasterInstall install) { this.install = install; }

        RasterPortSession open(int w, int h) {
            synchronized (install.serial ? serial : this) {
                synchronized (this) {
                    if (!opened) {
                        opened = true;
                        try {
                            session = install.open.open();
                            if (session == null) failed = "it opened no session";
                        } catch (Throwable err) {
                            failed = String.valueOf(err.getMessage() != null ? err.getMessage() : err);
                        }
                    }
                    if (failed != null) throw rasterBackendFailed(install.name, w, h, failed);
                    return session;
                }
            }
        }

        synchronized boolean has(long id) { return defined.contains(id); }

        void define(long id, String kind, int w, int h, int flags, byte[] data) {
            RasterPortSession s = open(w, h);
            synchronized (install.serial ? serial : this) {
                synchronized (this) {
                    if (defined.contains(id)) return;
                    try {
                        s.define(id, kind, w, h, flags, data);
                    } catch (Throwable err) {
                        throw rasterBackendFailed(install.name, w, h, "defining a " + kind + ": "
                            + (err.getMessage() != null ? err.getMessage() : err));
                    }
                    defined.add(id);
                }
            }
        }

        /** Ends the session, when one was opened. */
        public void close() {
            synchronized (install.serial ? serial : this) {
                synchronized (this) {
                    if (session != null) {
                        try { session.close(); } catch (Throwable ignored) {}
                        session = null;
                    }
                }
            }
        }
    }

    /** The running render's raster run, installed by its stages; null is the built-in. */
    private static final ThreadLocal<RasterRun> installedRaster = new ThreadLocal<>();

    /** Puts a render's raster run in force on this thread and answers the one it replaced. */
    public static RasterRun installRaster(RasterRun r) {
        RasterRun was = installedRaster.get();
        if (r == null) installedRaster.remove(); else installedRaster.set(r);
        return was;
    }

    /** What `NOME_RASTER_BACKEND` names when no config installed one (the gates' poke); set by the engine layer. */
    public static volatile java.util.function.Function<String, RasterInstall> envRaster;
    private static volatile RasterInstall envRasterValue;
    private static volatile boolean envRasterRead;

    /** A render's run: the config's backend, or the gates' poke; null for the built-in. */
    public static RasterRun rasterRun(RasterInstall configured) {
        RasterInstall r = configured;
        if (r == null) {
            if (!envRasterRead) {
                synchronized (Port.class) {
                    if (!envRasterRead) {
                        String name = System.getenv("NOME_RASTER_BACKEND");
                        if (name != null && !name.isEmpty() && envRaster != null) envRasterValue = envRaster.apply(name);
                        envRasterRead = true;
                    }
                }
            }
            r = envRasterValue;
        }
        return r == null ? null : new RasterRun(r);
    }

    static RasterRun currentRaster() { return installedRaster.get(); }

    // @kin:link:form:raster-backend-caps: {:template "Port.rasterBackendCaps()" :arity 0}
    /** The installed backend's capability bits, or -1 when none is installed. */
    public static long rasterBackendCaps() {
        RasterRun r = currentRaster();
        return r == null ? -1 : r.install.caps;
    }

    static RuntimeException rasterBackendFailed(String name, int w, int h, String why) {
        return new IllegalStateException("raster-backend-failed: the raster backend \"" + name + "\" failed on a "
            + w + "x" + h + " unit: " + why);
    }

    static long rasterId(int hi, int lo) { return ((long) hi << 32) | (lo & 0xffffffffL); }

    // @kin:link:form:raster-backend-has: {:template "Port.rasterBackendHas({0}, {1})" :arity 2}
    /** 1 when the session holds resource (hi, lo). */
    public static int rasterBackendHas(int hi, int lo) {
        RasterRun r = currentRaster();
        return r != null && r.has(rasterId(hi, lo)) ? 1 : 0;
    }

    private static final String[] RASTER_KINDS = {"empty", "font", "image", "picture", "gradient"};

    static byte[] leBytes(int[] v, int from, int n) {
        byte[] out = new byte[n * 4];
        for (int i = 0; i < n; i++) {
            int x = v[from + i];
            out[4 * i] = (byte) x; out[4 * i + 1] = (byte) (x >>> 8);
            out[4 * i + 2] = (byte) (x >>> 16); out[4 * i + 3] = (byte) (x >>> 24);
        }
        return out;
    }

    // @kin:link:form:raster-backend-define: {:template "Port.rasterBackendDefine({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
    /** Defines an image (straight RGBA words, red low), picture, gradient or empty resource. */
    public static int rasterBackendDefine(int kind, int hi, int lo, int w, int h, int flags, Cells words) {
        RasterRun r = currentRaster();
        if (r == null) throw rasterBackendFailed("", w, h, "no raster backend is installed");
        if (kind < 0 || kind >= RASTER_KINDS.length) throw rasterBackendFailed(r.install.name, w, h, "an unknown resource kind");
        r.define(rasterId(hi, lo), RASTER_KINDS[kind], w, h, flags, leBytes(words.v, 0, words.n));
        return 0;
    }

    // @kin:link:form:raster-backend-define-font: {:template "Port.rasterBackendDefineFont({0}, {1}, {2})" :arity 3}
    /** Defines a font resource: the face's file bytes. */
    public static int rasterBackendDefineFont(int hi, int lo, byte[] face) {
        RasterRun r = currentRaster();
        if (r == null) throw rasterBackendFailed("", 0, 0, "no raster backend is installed");
        r.define(rasterId(hi, lo), "font", 0, 0, 0, face);
        return 0;
    }

    // @kin:link:form:raster-backend-draw: {:template "Port.rasterBackendDraw({0}, {1})" :arity 2}
    /**
     * Hands the session a unit (`nome.rasterroute`'s words) and leaves its w x h x 4 samples in `out`,
     * one cell each (a u16 or f16 sample its 16 bits); `out` arrives holding the previous frame's
     * samples when the unit carries regions.
     */
    public static int rasterBackendDraw(Cells unit, Cells out) {
        RasterRun r = currentRaster();
        int w = unit.n >= 4 ? unit.v[2] : 0, h = unit.n >= 4 ? unit.v[3] : 0;
        if (r == null) throw rasterBackendFailed("", w, h, "no raster backend is installed");
        if (unit.n < 18 || w < 0 || h < 0 || (unit.v[17] >= 0 && 18L + 4L * unit.v[17] > unit.n))
            throw rasterBackendFailed(r.install.name, w, h, "the unit is malformed");
        int at = unit.v[17] < 0 ? 18 : 18 + 4 * unit.v[17];
        int[] head = java.util.Arrays.copyOf(unit.v, at);
        byte[] tape = leBytes(unit.v, at, unit.n - at);
        int sample = unit.v[5] == 0 ? 1 : 2;
        int n = w * h * 4;
        byte[] dst = new byte[n * sample];
        if (unit.v[17] >= 0 && out.n == n)
            for (int i = 0; i < n; i++) {
                int v = out.v[i];
                if (sample == 1) dst[i] = (byte) v; else { dst[2 * i] = (byte) v; dst[2 * i + 1] = (byte) (v >>> 8); }
            }
        RasterPortSession s = r.open(w, h);
        try {
            if (r.install.serial) synchronized (r.serial) { s.render(head, tape, dst); }
            else s.render(head, tape, dst);
        } catch (Throwable err) {
            throw rasterBackendFailed(r.install.name, w, h, String.valueOf(err.getMessage() != null ? err.getMessage() : err));
        }
        out.n = 0;
        if (sample == 1) for (byte b : dst) cellsPush(out, b & 255);
        else for (int i = 0; i + 1 < dst.length; i += 2) cellsPush(out, (dst[i] & 255) | (dst[i + 1] & 255) << 8);
        clampAnswer(out);
        return 0;
    }

    /** A backend's answer as premultiplied 8-bit samples, as `su-set` would
     *  make it (VT-172): each sample at most 255, each colour at most its
     *  pixel's alpha. `rr-answer` takes the answer as the surface's samples. */
    static void clampAnswer(Cells out) {
        int[] v = out.v;
        for (int i = 0; i + 3 < out.n; i += 4) {
            int a = Math.min(Math.max(v[i + 3], 0), 255);
            v[i + 3] = a;
            for (int k = i; k < i + 3; k++) v[k] = Math.min(Math.min(Math.max(v[k], 0), 255), a);
        }
    }

    // @kin:link:form:raster-backend-note: {:template "Port.rasterBackendNote({0})" :arity 1}
    /** Gives the session a unit's sentence. */
    public static int rasterBackendNote(byte[] line) {
        RasterRun r = currentRaster();
        if (r == null) return 0;
        RasterPortSession s = r.open(0, 0);
        String text = new String(line, java.nio.charset.StandardCharsets.UTF_8);
        try {
            if (r.install.serial) synchronized (r.serial) { s.notice(text); } else s.notice(text);
        } catch (Throwable ignored) {}
        return 0;
    }

    /** Rethrows the lowest-index failure, if any. */
    static void rethrowFirst(Throwable[] failures) {
        for (Throwable err : failures) if (err != null) {
            if (err instanceof RuntimeException) throw (RuntimeException) err;
            if (err instanceof Error) throw (Error) err;
            throw new RuntimeException(err);
        }
    }

    /**
     * Runs job(i) for every i in [0, n) through this thread's executor: the
     * installed one; else, under NOME_TASKS=parallel, the stock workers at the
     * machine's processor count; else serially. A unit sees the caller's
     * settings, limits and hyphenation on whatever thread runs it, in copies of
     * its own, and runs any nested parFor serially.
     */
    public static void parFor(int n, java.util.function.IntConsumer job) {
        if (n <= 0) return;
        Executor executor = installedExecutor.get();
        // ONE UNIT IS NOT WORTH A THREAD.
        if (n == 1) executor = Executor.serial();
        else if (executor == null)
            executor = tasksParallel() ? Executor.workers(Runtime.getRuntime().availableProcessors()) : Executor.serial();
        java.util.Map<Integer, Integer> settings = new java.util.HashMap<>(installed.get());
        java.util.Map<Integer, Integer> limits = new java.util.HashMap<>(installedLimits.get());
        byte[] hyphenation = installedHyphenation.get();
        RasterRun raster = installedRaster.get();
        Throwable[] failures = new Throwable[n];
        java.util.concurrent.atomic.AtomicIntegerArray ran = new java.util.concurrent.atomic.AtomicIntegerArray(n);
        Executor outer = installExecutor(null);
        try {
            executor.run(n, i -> {
                if (i < 0 || i >= n) throw new IllegalStateException("executor-contract: the executor asked for unit " + i + " of " + n);
                java.util.Map<Integer, Integer> was = installed.get(), wasLimits = installedLimits.get();
                byte[] wasHyphenation = installedHyphenation.get();
                Executor wasExecutor = installExecutor(null);
                RasterRun wasRaster = installRaster(raster);
                installed.set(new java.util.HashMap<>(settings));
                installedLimits.set(new java.util.HashMap<>(limits));
                installedHyphenation.set(hyphenation);
                try {
                    job.accept(i);
                } catch (Throwable err) {
                    failures[i] = err;
                } finally {
                    installed.set(was);
                    installedLimits.set(wasLimits);
                    installedHyphenation.set(wasHyphenation);
                    installExecutor(wasExecutor);
                    installRaster(wasRaster);
                    ran.incrementAndGet(i);
                }
            });
        } finally {
            installExecutor(outer);
        }
        for (int i = 0; i < n; i++) {
            int got = ran.get(i);
            if (got != 1) throw new IllegalStateException("executor-contract: unit " + i + " of " + n + " had run " + got
                + " times when the executor returned; an executor runs every unit exactly once and returns after all have finished");
        }
        rethrowFirst(failures);
    }

    /** `nome.deflate`'s `dz-zlib` (PP1, D1479), registered by the engine layer. */
    @FunctionalInterface
    public interface Zlib {
        int run(Cells src, Cells out, Cells tmp, Cells st, Cells head, Cells prev, Cells best, Cells toks);
    }

    /** The registered deflater; null leaves zlibEach answering 0. */
    public static volatile Zlib zlib;

    /** One worker's deflate arenas, reused unit after unit (D1465 H8/H9). */
    private static final ThreadLocal<Cells[]> zlibScratch = ThreadLocal.withInitial(() -> {
        Cells[] s = new Cells[8];
        for (int i = 0; i < 8; i++) s[i] = new Cells();
        return s;
    });

    // @kin:link:form:zlib-each: {:template "Port.zlibEach({0}, {1}, {2}, {3})" :arity 4}
    /**
     * PP1's job form (D1479): the (start, length) spans of `raw`, each deflated
     * by `dz-zlib` as an independent unit through the running executor
     * (parFor), appended to `streams` IN SPAN ORDER with each stream's length
     * pushed to `lens`. Answers 1, or 0 when no deflater is registered.
     */
    public static int zlibEach(Cells raw, Cells spans, Cells streams, Cells lens) {
        Zlib z = zlib;
        if (z == null) return 0;
        int n = spans.n / 2;
        int[][] outs = new int[n][];
        parFor(n, i -> {
            Cells[] s = zlibScratch.get();
            int at = spans.v[2 * i], len = spans.v[2 * i + 1];
            s[0].n = 0;
            for (int k = 0; k < len; k++) cellsPush(s[0], raw.v[at + k]);
            z.run(s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7]);
            outs[i] = java.util.Arrays.copyOf(s[1].v, s[1].n);
        });
        for (int[] o : outs) {
            cellsPush(lens, o.length);
            for (int b : o) cellsPush(streams, b);
        }
        return 1;
    }

    /** `nome.emitloop`'s `ep-tagged-page-tape` (PP2, D1480), registered by the engine layer. */
    @FunctionalInterface
    public interface Tape {
        int run(Cells steps, Cells placed, Cells windows, Cells frags, Cells colours, Cells borders, Cells radii,
                Cells texts, Cells runs, Cells images, Cells lattice, int page, int mode, Cells path, Cells quad,
                Cells tape, Cells index, Cells geo, Cells tags);
    }

    /** The registered tape builder; null leaves tapeEach answering 0. */
    public static volatile Tape tape;

    /** One worker's tape arenas (path, quad, tape), reused unit after unit. */
    private static final ThreadLocal<Cells[]> tapeScratch = ThreadLocal.withInitial(() -> new Cells[] {new Cells(), new Cells(), new Cells()});

    /** tapeInputs' hand-over to the next tapeEach on this thread. */
    private static final ThreadLocal<Cells[]> tapeInputs = new ThreadLocal<>();

    // @kin:link:form:tape-inputs: {:template "Port.tapeInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /** Hands tapeEach its first ten read-only inputs (a form takes at most ten arguments). */
    public static int tapeInputs(Cells steps, Cells placed, Cells windows, Cells frags, Cells colours, Cells borders,
                                 Cells radii, Cells texts, Cells runs, Cells images) {
        tapeInputs.set(new Cells[] {steps, placed, windows, frags, colours, borders, radii, texts, runs, images});
        return 0;
    }

    // @kin:link:form:tape-each: {:template "Port.tapeEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8})" :arity 9}
    /**
     * PP2's job form (D1480): pages `first` to `end`, each one's display list
     * built by `ep-tagged-page-tape` as an independent unit through the running
     * executor (parFor), appended to `tapes` IN PAGE ORDER with each tape's
     * (start, length) pushed to `spans`. The first ten inputs came from
     * tapeInputs. Answers 1, or 0 when no tape builder is registered.
     */
    public static int tapeEach(Cells lattice, int first, int end, int mode, Cells index, Cells geo, Cells tags,
                               Cells tapes, Cells spans) {
        Cells[] in = tapeInputs.get();
        tapeInputs.remove();
        Tape t = tape;
        if (t == null || in == null) return 0;
        int n = Math.max(0, end - first);
        int[][] outs = new int[n][];
        parFor(n, i -> {
            Cells[] s = tapeScratch.get();
            s[2].n = 0;
            t.run(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], lattice, first + i, mode,
                  s[0], s[1], s[2], index, geo, tags);
            outs[i] = java.util.Arrays.copyOf(s[2].v, s[2].n);
        });
        for (int[] o : outs) {
            cellsPush(spans, tapes.n);
            cellsPush(spans, o.length);
            for (int b : o) cellsPush(tapes, b);
        }
        return 1;
    }

    /** `nome.textpass`'s `tp-lift-job` (PP4, D1496), registered by the engine layer. */
    @FunctionalInterface
    public interface TextJob {
        int run(Cells boxes, Cells kids, Cells nodes, Cells attrs, Cells text, byte[] t, Cells rows, Cells sizes,
                Cells lens, byte[][] faces, Cells ff, Cells fnm, Cells ftx, Cells cover, Cells ranges, Cells memo,
                Cells facts, Cells model, Cells lns, Cells texts, Cells intr, Cells bands, Cells auto, Cells widths,
                Cells lmetrics, Cells lastBase, Cells up, Cells bparents, Cells ubidi, Cells bface, Cells seen,
                Cells owidths, Cells lifted, int root, int rmode, int u, Cells wmemo, Cells wpd, Cells wwc, Cells out);
    }

    /** The registered paragraph job; null leaves textEach answering 0. */
    public static volatile TextJob textJob;

    /** textInputs' hand-over to the next textEach on this thread, thirty arenas in order. */
    private static final ThreadLocal<java.util.ArrayList<Cells>> textInputs = ThreadLocal.withInitial(java.util.ArrayList::new);

    // @kin:link:form:text-inputs: {:template "Port.textInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /** Hands textEach ten more of its thirty arenas, in order (a form takes at most ten arguments). */
    public static int textInputs(Cells a0, Cells a1, Cells a2, Cells a3, Cells a4, Cells a5, Cells a6, Cells a7,
                                 Cells a8, Cells a9) {
        java.util.ArrayList<Cells> in = textInputs.get();
        if (in.size() >= 30) in.clear();
        java.util.Collections.addAll(in, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9);
        return 0;
    }

    /** Whether this thread's execution has a parallel executor: the installed one, or NOME_TASKS=parallel's. */
    public static boolean parallelConfigured() {
        return installedExecutor.get() != null || tasksParallel();
    }

    // @kin:link:form:text-each: {:template "Port.textEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7})" :arity 8}
    /**
     * PP4's job form (D1496): `units` runs of the text pass's lifted
     * paragraphs, each broken by `tp-lift-job` as an independent unit through
     * the running executor (parFor), the records appended to `outs` IN UNIT
     * ORDER with each unit's (start, length) pushed to `ospans`. The first
     * thirty arenas came from textInputs; a unit writes only its own
     * paragraphs' rows of the shared ones. A worker's caches (memo copy,
     * positioning digests, word shapes) are fresh each call. Answers 1, or 0
     * when no job is registered, nothing was handed over or the executor is
     * serial: the walk then breaks every paragraph itself.
     */
    public static int textEach(Cells lifted, byte[] t, byte[][] faces, int root, int rmode, int units,
                               Cells outs, Cells ospans) {
        // A negative `units` only asks whether jobs would run, keeping the inputs.
        if (units < 0) return textJob != null && parallelConfigured() ? 1 : 0;
        java.util.ArrayList<Cells> list = textInputs.get();
        Cells[] in = list.toArray(new Cells[0]);
        list.clear();
        TextJob j = textJob;
        if (j == null || in.length != 30 || !parallelConfigured()) return 0;
        int n = Math.max(0, units);
        int[][] res = new int[n][];
        java.util.concurrent.ConcurrentLinkedQueue<Cells[]> pool = new java.util.concurrent.ConcurrentLinkedQueue<>();
        parFor(n, i -> {
            Cells[] s = pool.poll();
            if (s == null) s = new Cells[] {new Cells(), new Cells(), new Cells(), new Cells()};
            s[3].n = 0;
            j.run(in[0], in[1], in[2], in[3], in[4], t, in[5], in[6], in[7], faces,
                  in[8], in[9], in[10], in[11], in[12], in[13], in[14], in[15], in[16], in[17], in[18], in[19],
                  in[20], in[21], in[22], in[23], in[24], in[25], in[26], in[27], in[28], in[29], lifted,
                  root, rmode, i, s[0], s[1], s[2], s[3]);
            res[i] = java.util.Arrays.copyOf(s[3].v, s[3].n);
            pool.offer(s);
        });
        for (int[] o : res) {
            cellsPush(ospans, outs.n);
            cellsPush(ospans, o.length);
            for (int b : o) cellsPush(outs, b);
        }
        return 1;
    }

    /** `nome.paintfill`'s `pf-rows-job` (PP3, D1487), registered by the engine layer. */
    @FunctionalInterface
    public interface RowsJob {
        int run(Cells boxes, Cells nodes, byte[] t, Cells rows, Cells sizes, Cells lens, Cells dims, int i, Cells rec);
    }

    /** The registered row job; null leaves rowsEach answering 0. */
    public static volatile RowsJob rowsJob;

    // @kin:link:form:rows-each: {:template "Port.rowsEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /**
     * PP3's paint-row job form (D1487): `units` runs of boxes, each one's
     * background, border and radii rows made by `pf-rows-job` as an
     * independent unit through the running executor (parFor), appended to
     * `recs` IN UNIT ORDER with each record's (start, length) pushed to
     * `rspans`. The inputs are shared and only read. Answers 1, or 0 when no
     * row job is registered.
     */
    public static int rowsEach(Cells boxes, Cells nodes, byte[] t, Cells rows, Cells sizes, Cells lens, Cells dims,
                               int units, Cells recs, Cells rspans) {
        RowsJob j = rowsJob;
        if (j == null) return 0;
        int n = Math.max(0, units);
        int[][] outs = new int[n][];
        parFor(n, i -> {
            Cells rec = new Cells();
            j.run(boxes, nodes, t, rows, sizes, lens, dims, i, rec);
            outs[i] = java.util.Arrays.copyOf(rec.v, rec.n);
        });
        // D1758: `recs` held at every unit's rows summed, at once.
        long total = recs.n;
        for (int[] o : outs) total += o.length;
        if (total > ARENA_CEILING) arenaRefused(total);
        cellsReserveTo(recs, (int) total);
        for (int[] o : outs) {
            cellsPush(rspans, recs.n);
            cellsPush(rspans, o.length);
            for (int b : o) cellsPush(recs, b);
        }
        return 1;
    }

    /** `nome.layoutfill`'s `lo-facts-job` (PP5, D1501), registered by the engine layer. */
    @FunctionalInterface
    public interface FactsJob {
        int run(Cells boxes, Cells kids, Cells nodes, Cells source, Cells rows, Cells sizes, Cells lens, Cells imgs,
                Cells wmd, Cells present, Cells parents, byte[] t, Cells dims, int i, Cells rec);
    }

    /** The registered layout-facts job; null leaves factsEach answering 0. */
    public static volatile FactsJob factsJob;

    /** factsInputs' hand-over to the next factsEach on this thread. */
    private static final ThreadLocal<Cells[]> factsInputs = new ThreadLocal<>();

    // @kin:link:form:facts-inputs: {:template "Port.factsInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /** Hands factsEach its first ten read-only inputs (a form takes at most ten arguments). */
    public static int factsInputs(Cells boxes, Cells kids, Cells nodes, Cells source, Cells rows, Cells sizes,
                                  Cells lens, Cells imgs, Cells wmd, Cells present) {
        factsInputs.set(new Cells[] {boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present});
        return 0;
    }

    // @kin:link:form:facts-each: {:template "Port.factsEach({0}, {1}, {2}, {3}, {4}, {5})" :arity 6}
    /**
     * PP5's job form (D1501): `units` runs of boxes, each one's layout facts
     * and box-model rows made by `lo-facts-job` as an independent unit
     * through the running executor (parFor), appended to `recs` IN UNIT
     * ORDER with each record's (start, length) pushed to `rspans`. The first
     * ten inputs came from factsInputs; all are shared and only read.
     * Answers 1, or 0 when no job is registered, nothing was handed over or
     * the executor is serial. A negative `units` only asks whether it would
     * run jobs.
     */
    public static int factsEach(Cells parents, byte[] t, Cells dims, int units, Cells recs, Cells rspans) {
        if (units < 0) return factsJob != null && parallelConfigured() ? 1 : 0;
        Cells[] in = factsInputs.get();
        factsInputs.remove();
        FactsJob j = factsJob;
        if (j == null || in == null || !parallelConfigured()) return 0;
        int n = Math.max(0, units);
        int[][] outs = new int[n][];
        parFor(n, i -> {
            Cells rec = new Cells();
            j.run(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], parents, t, dims, i, rec);
            outs[i] = java.util.Arrays.copyOf(rec.v, rec.n);
        });
        for (int[] o : outs) {
            cellsPush(rspans, recs.n);
            cellsPush(rspans, o.length);
            for (int b : o) cellsPush(recs, b);
        }
        return 1;
    }

    /** `nome.emitloop`'s `ep-font-job` (PP3, D1481), registered by the engine layer. */
    @FunctionalInterface
    public interface FontJob {
        int run(byte[][] faces, Cells keeps, Cells kspan, Cells uni, int flate, int f, Cells rec,
            Cells zout, Cells tmp, Cells st, Cells head, Cells prev, Cells best, Cells toks);
    }

    /** The registered font job; null leaves fontEach answering 0. */
    public static volatile FontJob fontJob;

    // @kin:link:form:font-each: {:template "Port.fontEach({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
    /**
     * PP3's job form (D1481): every face's `ep-font-job` record (its checks,
     * subset and compressed streams) made as an independent unit through the
     * running executor (parFor), appended to `recs` IN FACE ORDER with each
     * record's (start, length) pushed to `rspans`. The inputs are shared and
     * only read. Answers 1, or 0 when no font job is registered.
     */
    public static int fontEach(byte[][] faces, Cells keeps, Cells kspan, Cells uni, int flate, Cells recs, Cells rspans) {
        FontJob j = fontJob;
        if (j == null) return 0;
        int n = faces.length;
        int[][] outs = new int[n][];
        parFor(n, i -> {
            Cells rec = new Cells();
            Cells[] s = zlibScratch.get();
            j.run(faces, keeps, kspan, uni, flate, i, rec, s[1], s[2], s[3], s[4], s[5], s[6], s[7]);
            outs[i] = java.util.Arrays.copyOf(rec.v, rec.n);
        });
        for (int[] o : outs) {
            cellsPush(rspans, recs.n);
            cellsPush(rspans, o.length);
            for (int b : o) cellsPush(recs, b);
        }
        return 1;
    }

    /** `nome.emitfile`'s `ef-raster-job` (D1714), registered by the engine layer. */
    @FunctionalInterface
    public interface RasterJob {
        int run(Cells tapes, Cells spans, byte[][] faces, Cells data, Cells rows, int bgbase, int dpi, int page, Cells out);
    }

    /** The registered raster job; null leaves rasterEach answering 0. */
    public static volatile RasterJob rasterJob;

    // @kin:link:form:raster-each: {:template "Port.rasterEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /**
     * D1714's job form: pages 0 to n of a window, each one's `ef-raster-job`
     * (its rasterisation under a budget of its own and its PNG datastream)
     * made as an independent unit through the running executor (parFor),
     * appended to `outs` IN PAGE ORDER with each stream's (start, length)
     * pushed to `ospans`. The inputs are shared and only read. Answers 1, or
     * 0 when no raster job is registered.
     */
    public static int rasterEach(Cells tapes, Cells spans, byte[][] faces, Cells data, Cells rows, int bgbase, int dpi,
                                 int n, Cells outs, Cells ospans) {
        RasterJob j = rasterJob;
        if (j == null) return 0;
        int[][] res = new int[Math.max(n, 0)][];
        parFor(res.length, i -> {
            Cells out = new Cells();
            j.run(tapes, spans, faces, data, rows, bgbase, dpi, i, out);
            res[i] = java.util.Arrays.copyOf(out.v, out.n);
        });
        for (int[] o : res) {
            cellsPush(ospans, outs.n);
            cellsPush(ospans, o.length);
            for (int b : o) cellsPush(outs, b);
        }
        return 1;
    }

    /**
     * Runs `n` independent units through parFor and answers their results IN
     * SUBMISSION ORDER: each unit writes its own slot, which is rule 3
     * structurally.
     */
    public static java.util.List<Object> taskRun(
            int n, java.util.function.IntFunction<Object> f) {
        Object[] got = new Object[n];
        parFor(n, i -> got[i] = f.apply(i));
        java.util.List<Object> out = new java.util.ArrayList<>(n);
        for (int i = 0; i < n; i++) out.add(got[i]);
        return out;
    }

    /**
     * The settings a host has put in force -- see settingOf.
     *
     * Per thread, as SPEC 5.5 requires. Settings and limits on another execution
     * thread cannot replace this thread's installed configuration.
     */
    private static final ThreadLocal<java.util.Map<Integer, Integer>> installed =
        ThreadLocal.withInitial(java.util.HashMap::new);
    private static final ThreadLocal<java.util.Map<Integer, Integer>> installedLimits =
        ThreadLocal.withInitial(java.util.HashMap::new);

    /// An engine's registered hyphenation dictionaries (B15): the blob
    /// `nome.hyphenreg` packed, a job input installed per thread like the
    /// settings and read through the port by the text pass. Never written.
    private static final ThreadLocal<byte[]> installedHyphenation =
        ThreadLocal.withInitial(() -> new byte[0]);

    public static void installHyphenation(byte[] pack) {
        installedHyphenation.set(pack == null ? new byte[0] : pack);
    }

    /**
     * THE BUNDLED DICTIONARIES (B15, SPEC "Bundled dictionaries"): Danish,
     * Dutch, French, German, Hungarian, Italian, Portuguese, Spanish, Swedish
     * and Turkish, precompiled into {@code Hyphdefaults} and answered as
     * though every engine had registered them before its own. Found by name,
     * so a slim jar that leaves the class out has none; built once, when a
     * paragraph first hyphenates.
     */
    private static volatile byte[] bundledHyphenation;

    public static byte[] bundledHyphenation() {
        byte[] b = bundledHyphenation;
        if (b != null) return b;
        synchronized (Port.class) {
            if (bundledHyphenation == null) {
                byte[] built = new byte[0];
                try {
                    Class<?> c = Class.forName("com._3sln.nome.Hyphdefaults");
                    Bytes out = newBytes();
                    c.getMethod("hdPack", Bytes.class).invoke(null, out);
                    built = bytesBlob(out);
                } catch (ClassNotFoundException absent) {
                    // a slim build
                } catch (ReflectiveOperationException e) {
                    throw new IllegalStateException(e);
                }
                bundledHyphenation = built;
            }
            return bundledHyphenation;
        }
    }

    /** `nome.hyphenreg`'s `hr-merge`, set by the engine layer (the port reaches no generated module). */
    public static volatile java.util.function.BinaryOperator<byte[]> hyphenationMerge;

    /** Each registry merged with the bundled dictionaries, by identity. */
    private static final java.util.Map<byte[], byte[]> mergedHyphenation =
        java.util.Collections.synchronizedMap(new java.util.WeakHashMap<>());

    // @kin:link:form:hyphenation-pack: {:template "Port.hyphenationPack()" :arity 0}
    public static byte[] hyphenationPack() {
        byte[] user = installedHyphenation.get();
        byte[] bundled = bundledHyphenation();
        if (bundled.length == 0) return user;
        if (user.length == 0) return bundled;
        return mergedHyphenation.computeIfAbsent(user, u -> hyphenationMerge.apply(u, bundled));
    }

    // ---------------------------------- an engine's installs, per call (D1495)
    //
    // A CONFIG'S LIMITS, SETTINGS AND DICTIONARIES BELONG TO THE CALLS OF ITS
    // ENGINE, not to the thread its constructor ran on: the constructor used to
    // install them and nothing took them back, so a default engine made after a
    // tight `nodes` one answered under its limit. An entry point holds an
    // EngineInstall for its duration; close() puts back what the thread had, by
    // return or by exception. Nested entry points of the one engine find it
    // installed and do nothing.
    private static final ThreadLocal<Long> installedEngine = ThreadLocal.withInitial(() -> 0L);
    private static final java.util.concurrent.atomic.AtomicLong engineIds = new java.util.concurrent.atomic.AtomicLong(1);

    /** A fresh identity for an engine (never 0, which is "none installed"). */
    static long nextEngineId() { return engineIds.getAndIncrement(); }

    static final class EngineInstall implements AutoCloseable {
        private final boolean active;
        private long wasId;
        private java.util.Map<Integer, Integer> wasSettings, wasLimits;
        private byte[] wasHyphenation;
        private EngineInstall(boolean active) { this.active = active; }

        /** Puts this engine's installs in force on the thread unless they are. */
        static EngineInstall enter(long id, java.util.Map<Integer, Integer> settings,
                                          java.util.Map<Integer, Integer> limits, byte[] hyphenation) {
            if (installedEngine.get() == id) return new EngineInstall(false);
            EngineInstall in = new EngineInstall(true);
            in.wasId = installedEngine.get();
            in.wasSettings = installed.get();
            in.wasLimits = installedLimits.get();
            in.wasHyphenation = installedHyphenation.get();
            installedEngine.set(id);
            installed.set(new java.util.HashMap<>(settings));
            installedLimits.set(new java.util.HashMap<>(limits));
            installHyphenation(hyphenation);
            return in;
        }

        @Override public void close() {
            if (!active) return;
            installed.set(wasSettings);
            installedLimits.set(wasLimits);
            installedHyphenation.set(wasHyphenation);
            installedEngine.set(wasId);
        }
    }

    public static void installLimit(int kind, int value, boolean on) {
        if (on) { installedLimits.get().put(kind, value); } else { installedLimits.get().remove(kind); }
    }

    /** Puts one in force, or clears it when `on` is false. */
    public static void installSetting(int kind, int value, boolean on) {
        if (on) { installed.get().put(kind, value); } else { installed.get().remove(kind); }
    }

    public static int settingOf(int kind) {
        // WHAT A HOST INSTALLED, FIRST. SPEC 5.5: a setting is read through the
        // port by a call that takes only its own name, so a host cannot HAND one
        // over -- it installs it where the port can see it. An embedder's config
        // wins over the environment, which is the POKE a gate uses from outside.
        Integer had = installed.get().get(kind);
        if (had != null) { return had.intValue(); }
        String name = settingName(kind);
        String v = System.getenv("NOME_SETTING_" + name);
        if (v != null) { try { return Integer.parseInt(v); } catch (NumberFormatException e) {} }
        return settingDefault(kind);
    }

    // AND THE ONE WAY A SETTING CAN FAIL IS A VALUE THAT IS NOT ONE OF ITS
    // VALUES. Like a breach, this never returns.
    //
    // @kin:link:form:setting-refused: {:template "Port.settingRefused({0}, {1})" :arity 2}
    public static int settingRefused(int kind, int actual) {
        String name = settingName(kind);
        throw new RuntimeException(
            actual + " is not a value of the " + name.toLowerCase(java.util.Locale.ROOT).replace('_', ' ')
            + " setting. Set NOME_SETTING_" + name + " to one of its own values -- a"
            + " setting nome does not recognise is an error rather than a default,"
            + " because the alternative is a document that looks finished.");
    }

    private static String settingName(int kind) {
        switch (kind) {
            case 0: return "EXTENSIONS";
            case 1: return "PROFILE_PART";
            case 2: return "PROFILE_LEVEL";
            case 3: return "PROFILE_UA";
            case 4: return "IMPOSE_MODE";
            case 5: return "IMPOSE_UP";
            case 6: return "DUPLEX";
            case 7: return "FONT_SOURCES";
            case 8: return "FORMS";
            case 9: return "OUTPUT_FORMAT";
            case 10: return "RASTER_DPI";
            case 11: return "SVG_TEXT";
            case 12: return "PRINCE_COMPAT";
            case 13: return "FILTER_DPI";
            case 14: return "EAGER_WINDOW_PAGES";
            case 15: return "SCENE";
            case 16: return "QUALITY";
            default: return "UNKNOWN";
        }
    }

    private static int settingDefault(int kind) {
        switch (kind) {
            case 5: return 1;
            case 10: return 96;
            case 13: return 300;
            case 14: return 128;
            case 15: return 0;
            default: return 0;
        }
    }

    private static String limitName(int kind) {
        switch (kind) {
            case 0: return "ROUNDS";
            case 1: return "DEPTH";
            case 2: return "NODES";
            case 3: return "BYTES";
            case 4: return "PAGES";
            case 5: return "RESOURCE";
            case 6: return "EXPANSIONS";
            case 7: return "PIXELS";
            case 8: return "PIXELS_TOTAL";
            case 9: return "FETCHES";
            case 10: return "TREE_DEPTH";
            case 11: return "IMPORT_DEPTH";
            case 12: return "STAGE_MS";
            case 13: return "ENTITIES";
            case 14: return "WORK";
            case 15: return "GENERATED_BYTES";
            case 16: return "FRAMES";
            case 17: return "FRAME_WINDOW_BYTES";
            case 18: return "MEDIA_BYTES";
            default: return "UNKNOWN";
        }
    }

    private static int limitDefault(int kind) {
        switch (kind) {
            case 0: return 8;
            case 1: return 64;
            case 2: return 100000000;
            case 3: return 67108864;
            case 4: return 100000;
            case 5: return 33554432;
            case 6: return 100000;
            case 7: return 67108864;
            case 8: return 268435456;
            case 9: return 1024;
            case 10: return 128;
            case 11: return 32;
            case 12: return 300000;
            case 13: return 1048576;
            case 14: return 8;
            case 15: return 1073741824;
            case 16: return 1000000;
            case 17: return 1073741824;
            case 18: return 1073741824;
            default: return 0;
        }
    }

    // @kin:link:form:font-scan: {:template "Port.fontScan({0}, {1})" :arity 2}
    public static int fontScan(Bytes paths,Bytes stamp) {
        var roots=new java.util.ArrayList<java.nio.file.Path>();
        String override=System.getenv("NOME_FONT_PATH"),home=System.getProperty("user.home"),os=System.getProperty("os.name");
        if(override!=null){if(!override.isEmpty())for(String p:override.split(java.util.regex.Pattern.quote(java.io.File.pathSeparator)))roots.add(java.nio.file.Path.of(p));}
        else if(os.startsWith("Mac")){for(String p:new String[]{"/System/Library/Fonts","/Library/Fonts",home+"/Library/Fonts"})roots.add(java.nio.file.Path.of(p));}
        else if(os.startsWith("Windows")){roots.add(java.nio.file.Path.of(System.getenv("WINDIR"),"Fonts"));roots.add(java.nio.file.Path.of(System.getenv("LOCALAPPDATA"),"Microsoft","Windows","Fonts"));}
        else {for(String p:new String[]{"/usr/share/fonts","/usr/local/share/fonts",home+"/.local/share/fonts",home+"/.fonts"})roots.add(java.nio.file.Path.of(p));}
        var facts=new java.util.ArrayList<String>();var files=new java.util.ArrayList<String>();
        for(var root:roots){facts.add(root.toString()+"\0");try {
            java.nio.file.Files.walkFileTree(root,new java.nio.file.SimpleFileVisitor<java.nio.file.Path>() {
                void fact(java.nio.file.Path p,java.nio.file.attribute.BasicFileAttributes a){facts.add(p+"\0"+a.lastModifiedTime().to(java.util.concurrent.TimeUnit.NANOSECONDS)+":"+a.size()+"\0");}
                public java.nio.file.FileVisitResult preVisitDirectory(java.nio.file.Path p,java.nio.file.attribute.BasicFileAttributes a){fact(p,a);return java.nio.file.FileVisitResult.CONTINUE;}
                public java.nio.file.FileVisitResult visitFile(java.nio.file.Path p,java.nio.file.attribute.BasicFileAttributes a){try{a=java.nio.file.Files.readAttributes(p,java.nio.file.attribute.BasicFileAttributes.class);if(a.isRegularFile()){fact(p,a);files.add(p.toString());}}catch(java.io.IOException e){}return java.nio.file.FileVisitResult.CONTINUE;}
                public java.nio.file.FileVisitResult visitFileFailed(java.nio.file.Path p,java.io.IOException e){return java.nio.file.FileVisitResult.CONTINUE;}
            });
        }catch(java.io.IOException e){}}
        java.util.Comparator<String> utf8Order=(a,b)->java.util.Arrays.compareUnsigned(a.getBytes(StandardCharsets.UTF_8),b.getBytes(StandardCharsets.UTF_8));facts.sort(utf8Order);files.sort(utf8Order);
        for(String f:facts)for(byte b:f.getBytes(StandardCharsets.UTF_8))bytesPush(stamp,b&255);
        for(String f:files){for(byte b:f.getBytes(StandardCharsets.UTF_8))bytesPush(paths,b&255);bytesPush(paths,0);}return files.size();
    }
    // @kin:link:form:font-read: {:template "Port.fontRead({0}, {1}, {2})" :arity 3}
    public static int fontRead(byte[] path,int most,Bytes out){try(var f=java.nio.file.Files.newInputStream(java.nio.file.Path.of(new String(path,StandardCharsets.UTF_8)))){byte[] b=f.readNBytes(most+1);if(b.length>most)return 0;for(byte v:b)bytesPush(out,v&255);return 1;}catch(java.io.IOException e){return 0;}}

    // R1 (D1286): A FACE THE RESOLVE STAGE LEFT PENDING was asked for. The Go
    // half's comment is the argument; process-wide, so another document's
    // want can only cost a spurious refill, never a missed one.
    static final java.util.concurrent.atomic.AtomicLong FACE_WANTS = new java.util.concurrent.atomic.AtomicLong();
    // @kin:link:form:face-pending: {:template "Port.facePending({0})" :arity 1}
    // FACE WANTS BY INDEX (B21; the Go half's comment): the count at which
    // each face index was last asked for; the last slot is an index past the
    // table, a want of every face.
    static final int FACE_WANT_SLOTS = 4096;
    static final java.util.concurrent.atomic.AtomicLongArray FACE_WANT_AT = new java.util.concurrent.atomic.AtomicLongArray(FACE_WANT_SLOTS + 1);
    public static int facePending(int face) {
        long n = FACE_WANTS.incrementAndGet();
        FACE_WANT_AT.accumulateAndGet(face >= 0 && face < FACE_WANT_SLOTS ? face : FACE_WANT_SLOTS, n, Math::max);
        return 0;
    }
    /** How many times kin has asked for a pending face so far. */
    public static long faceWants() { return FACE_WANTS.get(); }
    /** Whether face index {@code face} was asked for after the count was {@code since}. */
    static boolean faceWantedSince(int face, long since) {
        return FACE_WANT_AT.get(FACE_WANT_SLOTS) > since
            || (face >= 0 && face < FACE_WANT_SLOTS && FACE_WANT_AT.get(face) > since);
    }

    // ------------------------------------------------- BG1a: sink and spill (D1623)
    //
    // An emission writes its file to the host's SINK as it goes (`sink-put`,
    // from kin's `pw-flush`) and parks each 64-page window's deflated streams
    // in a SPILL (`spill-put`) until the fonts are written, reading them back
    // in page order (`spill-get`). Both are this thread's for one emission
    // (`installEmission`); outside one `sinkPut` answers 0 and `spillPut` -1,
    // and kin keeps the bytes in its arenas exactly as before.

    /** The spill an emission writes to; the engine adapts its public Spill. */
    interface SpillStore {
        void write(byte[] b, int off, int len) throws java.io.IOException;
        void readAt(long at, byte[] b, int off, int len) throws java.io.IOException;
    }

    /** One emission's sink and spill, and, in a windowed render, the render's held pages (D1914). */
    static final class Emission {
        final java.io.OutputStream sink;
        final SpillStore spill;
        HeldStore held;
        long written;
        long spilled;
        byte[] buf = new byte[0];
        Emission(java.io.OutputStream sink, SpillStore spill) { this.sink = sink; this.spill = spill; }
        byte[] bytesOf(Cells c, int from, int n) {
            if (buf.length < n) buf = new byte[Math.max(n, buf.length * 2)];
            for (int i = 0; i < n; i++) buf[i] = (byte) c.v[from + i];
            return buf;
        }
    }

    private static final ThreadLocal<Emission> emission = new ThreadLocal<>();

    /** Installs {@code e} as this thread's emission and answers the one it replaced. */
    static Emission installEmission(Emission e) {
        Emission was = emission.get();
        if (e == null) emission.remove(); else emission.set(e);
        return was;
    }

    // @kin:link:form:sink-put: {:template "Port.sinkPut({0})" :arity 1}
    /** Every cell of {@code out}, a byte each, to the installed sink: 1, or 0 with none. */
    public static int sinkPut(Cells out) {
        Emission e = emission.get();
        if (e == null || e.sink == null) return 0;
        byte[] b = e.bytesOf(out, 0, out.n);
        try {
            e.sink.write(b, 0, out.n);
        } catch (java.io.IOException | RuntimeException x) {
            if (x.getMessage() != null && x.getMessage().startsWith("emit-incomplete:")) throw (RuntimeException) x;
            throw new RuntimeException("sink-failed: the output writer refused the file's bytes after "
                + e.written + " of them: " + x.getMessage(), x);
        }
        e.written += out.n;
        return 1;
    }

    // @kin:link:form:spill-put: {:template "Port.spillPut({0}, {1}, {2})" :arity 3}
    /** {@code src}'s cells from..from+n appended to the spill: the offset they start at, or -1 with none. */
    public static int spillPut(Cells src, int from, int n) {
        Emission e = emission.get();
        if (e == null || e.spill == null) return -1;
        long at = e.spilled;
        if (at + n > Integer.MAX_VALUE)
            throw new RuntimeException("spill-failed: the spill would pass 2 GiB of deflated page streams");
        byte[] b = e.bytesOf(src, from, n);
        try {
            e.spill.write(b, 0, n);
        } catch (java.io.IOException | RuntimeException x) {
            throw new RuntimeException("spill-failed: the spill refused " + n + " bytes: " + x.getMessage(), x);
        }
        e.spilled += n;
        return (int) at;
    }

    // @kin:link:form:spill-get: {:template "Port.spillGet({0}, {1}, {2})" :arity 3}
    /** The spill's bytes at..at+n appended to {@code dst}, a cell each; answers n. */
    public static int spillGet(int at, int n, Cells dst) {
        Emission e = emission.get();
        if (e == null || e.spill == null)
            throw new RuntimeException("spill-failed: a page stream was spilled and no spill is installed");
        if (e.buf.length < n) e.buf = new byte[Math.max(n, e.buf.length * 2)];
        try {
            e.spill.readAt(at, e.buf, 0, n);
        } catch (java.io.IOException | RuntimeException x) {
            throw new RuntimeException("spill-failed: the spill could not read back " + n + " bytes at " + at
                + ": " + x.getMessage(), x);
        }
        for (int i = 0; i < n; i++) cellsPush(dst, e.buf[i] & 0xff);
        return n;
    }

    // ------------------------------------- the held pages' store (D1914, D1915)
    //
    // A windowed render that holds its pages for `counter(pages)` (D1902)
    // keeps each page's record, which kin builds (`ep-held-store`), until its
    // last window finishes them: one store a render, on the window loop's
    // state, put on each window's emission. In memory (the default) the
    // records go into pieces of HELD_PIECE cells that are never moved or
    // copied, so the store grows by its records alone: kin's one arena grew
    // by a quarter a step, the old and the new storage both live at the step,
    // about twice the records at the peak (D1910). NOT LOGIC: no cell
    // changes, only where the records are kept. Given an opener (the
    // embedder's `Config.spill`, D1915), the records go to one spill it opens
    // for the render at the first record, four little-endian bytes a cell,
    // and only their offsets stay in memory.

    static final int HELD_PIECE = 1 << 20;

    /** A render's held pages. */
    static final class HeldStore implements AutoCloseable {
        private final java.util.concurrent.Callable<SpillStore> open;
        private SpillStore spill;
        private final java.util.ArrayList<int[]> pieces = new java.util.ArrayList<>();
        private int fill;
        private long[] at = new long[64];
        private int[] len = new int[64];
        private int count;
        private long end, cells;
        private byte[] buf = new byte[0];

        /** In memory with {@code open} null, else on the spill it answers at the first record. */
        HeldStore(java.util.concurrent.Callable<SpillStore> open) { this.open = open; }

        long cells() { return cells; }

        @Override
        public void close() {
            if (spill instanceof AutoCloseable) {
                try { ((AutoCloseable) spill).close(); } catch (Exception x) {
                    throw new RuntimeException("spill-failed: the held pages' spill could not be closed: " + x.getMessage(), x);
                }
            }
            spill = null;
            pieces.clear();
        }

        int put(Cells src, int from, int n) {
            if (spill == null && open != null) {
                try { spill = open.call(); } catch (Exception x) {
                    throw new RuntimeException("spill-failed: the held pages' spill could not be opened: " + x.getMessage(), x);
                }
            }
            if (count == at.length) {
                at = java.util.Arrays.copyOf(at, count * 2);
                len = java.util.Arrays.copyOf(len, count * 2);
            }
            if (spill != null) {
                if (buf.length < 4 * n) buf = new byte[4 * n];
                for (int i = 0; i < n; i++) {
                    int v = src.v[from + i];
                    buf[4 * i] = (byte) v; buf[4 * i + 1] = (byte) (v >> 8);
                    buf[4 * i + 2] = (byte) (v >> 16); buf[4 * i + 3] = (byte) (v >> 24);
                }
                try { spill.write(buf, 0, 4 * n); } catch (java.io.IOException | RuntimeException x) {
                    throw new RuntimeException("spill-failed: the spill refused a held page of " + (4 * n) + " bytes: " + x.getMessage(), x);
                }
                at[count] = end;
                end += 4L * n;
            } else {
                if (pieces.isEmpty() || pieces.get(pieces.size() - 1).length - fill < n) {
                    pieces.add(new int[Math.max(n, HELD_PIECE)]);
                    fill = 0;
                }
                int k = pieces.size() - 1;
                System.arraycopy(src.v, from, pieces.get(k), fill, n);
                at[count] = ((long) k << 32) | fill;
                fill += n;
            }
            len[count] = n;
            cells += n;
            return count++;
        }

        int get(int k, Cells dst) {
            if (k < 0 || k >= count) return 0;
            int n = len[k];
            cellsReserve(dst, n);
            if (spill == null) {
                System.arraycopy(pieces.get((int) (at[k] >>> 32)), (int) (at[k] & 0xffffffffL), dst.v, dst.n, n);
            } else {
                if (buf.length < 4 * n) buf = new byte[4 * n];
                try { spill.readAt(at[k], buf, 0, 4 * n); } catch (java.io.IOException | RuntimeException x) {
                    throw new RuntimeException("spill-failed: the spill could not read back a held page of " + (4 * n)
                        + " bytes at " + at[k] + ": " + x.getMessage(), x);
                }
                for (int i = 0; i < n; i++)
                    dst.v[dst.n + i] = (buf[4 * i] & 0xff) | (buf[4 * i + 1] & 0xff) << 8
                        | (buf[4 * i + 2] & 0xff) << 16 | (buf[4 * i + 3] & 0xff) << 24;
            }
            dst.n += n;
            return n;
        }
    }

    // @kin:link:form:held-put: {:template "Port.heldPut({0}, {1}, {2})" :arity 3}
    /** {@code src}'s cells from..from+n kept as the render's next held record: its number, or -1 with no held store. */
    public static int heldPut(Cells src, int from, int n) {
        Emission e = emission.get();
        if (e == null || e.held == null) return -1;
        return e.held.put(src, from, n);
    }

    // @kin:link:form:held-get: {:template "Port.heldGet({0}, {1})" :arity 2}
    /** Held record k's cells appended to {@code dst}: their count, 0 with no held store or no such record. */
    public static int heldGet(int k, Cells dst) {
        Emission e = emission.get();
        if (e == null || e.held == null) return 0;
        return e.held.get(k, dst);
    }

    // ------------------------------------------- a scene's frame chain (VT5)
    //
    // VT-164 (VT-105): one chain of a scene's frames -- the surface and frame ids the
    // next frame is drawn as, and the history the frame before it left, which the next
    // frame redraws from only where the two differ. Installed on the thread for one
    // frame's emission.

    /** One chain of a scene's frames; {@code frame} is the id of the next one. */
    static final class FrameHistory {
        long surface;
        long frame;
        Cells cells = new Cells();
        FrameHistory(long surface) { this.surface = surface; }
    }

    private static final ThreadLocal<FrameHistory> history = new ThreadLocal<>();

    /** Installs {@code h} on this thread and answers the one it replaced. */
    static FrameHistory installFrameHistory(FrameHistory h) {
        FrameHistory was = history.get();
        history.set(h);
        return was;
    }

    // @kin:link:form:frame-history-take: {:template "Port.frameHistoryTake({0}, {1})" :arity 2}
    /** The chain's [surface hi, lo, frame hi, lo] into ids, the previous history moved into before. */
    public static int frameHistoryTake(Cells ids, Cells before) {
        ids.n = 0;
        FrameHistory h = history.get();
        if (h == null) return 0;
        cellsPush(ids, (int) (h.surface >>> 32));
        cellsPush(ids, (int) h.surface);
        cellsPush(ids, (int) (h.frame >>> 32));
        cellsPush(ids, (int) h.frame);
        int[] v = before.v; int n = before.n;
        before.v = h.cells.v; before.n = h.cells.n;
        h.cells.v = v; h.cells.n = 0;
        return 1;
    }

    // @kin:link:form:frame-job-keep: {:template "Port.frameJobKeep({0}, {1}, {2}, {3}, {4})" :arity 5}
    /** A deferring chain's hand-over of a lowered frame (VT-172); no Java chain defers, so 0. */
    public static int frameJobKeep(Cells head, Cells tape, Cells data, Cells rows, Cells budget) { return 0; }

    // @kin:link:form:frame-history-keep: {:template "Port.frameHistoryKeep({0})" :arity 1}
    /** The history a frame left moved into the installed chain. */
    public static int frameHistoryKeep(Cells after) {
        FrameHistory h = history.get();
        if (h == null) return 0;
        int[] v = h.cells.v;
        h.cells.v = after.v; h.cells.n = after.n;
        after.v = v; after.n = 0;
        return 1;
    }
}
