// The C# half of nome's host ports.
//
// @kin:link:ns: nome.port

namespace Nome;

internal static class Port {
    // @kin:link:form:utf8-len: {:template "Port.Utf8Len({0})" :arity 1}
    public static int Utf8Len(string s) {
        return System.Text.Encoding.UTF8.GetByteCount(s);
    }

    // @kin:link:form:blob-len: {:template "Port.BlobLen({0})" :arity 1}
    public static int BlobLen(byte[] b) {
        return b.Length;
    }

    // @kin:link:form:blob-slice: {:template "Port.BlobSlice({0}, {1}, {2})" :arity 3}
    public static byte[] BlobSlice(byte[] b, int from, int to) {
        return b[from..to];
    }

    // @kin:link:form:blob-u8: {:template "Port.BlobU8({0}, {1})" :arity 2}
    public static int BlobU8(byte[] b, int i) {
        return b[i];
    }

    // @kin:link:form:blob-u16: {:template "Port.BlobU16({0}, {1})" :arity 2}
    public static int BlobU16(byte[] b, int i) {
        return (b[i] << 8) | b[i + 1];
    }

    // @kin:link:form:blob-i16: {:template "Port.BlobI16({0}, {1})" :arity 2}
    public static int BlobI16(byte[] b, int i) {
        return (short) BlobU16(b, i);
    }

    // ---------------------------------------------------------- the Cells
    //
    // See the Rust half for why this exists and what the rule is.
    public sealed class Cells {
        internal int[] V = new int[16];
        internal int N = 0;
    }

    // THE MOST CELLS ONE ARENA HOLDS (D1691): kin's `lk-arena-ceiling`, the
    // same number in all four hosts (see port.go) -- `Array.MaxLength`, the
    // smallest array the four can make. A Cells or Bytes that would grow past
    // it is refused by name; the doubling saturates at it instead of
    // overflowing (an `int` doubled past 2^30 was a negative length, and
    // `CellsReserve`'s loop spun on 0).
    internal const int ArenaCeiling = 2147483591;

    // @kin:link:form:arena-refused: {:template "Port.ArenaRefused({0})" :arity 1}
    public static int ArenaRefused(long cells) {
        throw new System.Exception("arena-ceiling: this document needs " + cells.ToString(System.Globalization.CultureInfo.InvariantCulture)
            + " cells in one arena, past the " + ArenaCeiling.ToString(System.Globalization.CultureInfo.InvariantCulture)
            + " one arena holds in every host -- render it as smaller documents.");
    }

    // The capacity an arena of `length` grows to so that it holds `need`:
    // doubled, at least 16, at most the ceiling; past the ceiling, refused.
    // D1758: a quarter more, not doubled, from ArenaGrowSlow cells on (see
    // the Rust half).
    internal const int ArenaGrowSlow = 1 << 20;

    internal static int ArenaCapacity(int length, long need) {
        if (need > ArenaCeiling) {
            ArenaRefused(need);
        }
        long cap = System.Math.Max(length, 16);
        while (cap < need) {
            cap = cap >= ArenaGrowSlow ? cap + cap / 4 : cap * 2;
        }
        return (int) System.Math.Min(cap, ArenaCeiling);
    }

    // `nome.lang`'s `cells-reserve` (D1758): room for `want` cells in all,
    // held at once; no cell changes.
    public static void CellsReserveTo(Cells c, int want) {
        if (want > ArenaCeiling) {
            ArenaRefused(want);
        }
        if (want > c.V.Length) {
            System.Array.Resize(ref c.V, want);
        }
    }

    // `nome.lang`'s `cells-trim` (D1758): the storage cut to the length (at
    // least 16), for an arena whose growth is over; no cell changes. A copy,
    // so only where an eighth or more of it is unused.
    public static void CellsTrim(Cells c) {
        int keep = System.Math.Max(c.N, 16);
        if (c.V.Length - keep >= 1024 && c.V.Length - keep >= c.V.Length / 8) {
            System.Array.Resize(ref c.V, keep);
        }
    }

    public static Cells NewCells() {
        return new Cells();
    }

    // @kin:link:form:cells-len: {:template "Port.CellsLen({0})" :arity 1}
    public static int CellsLen(Cells c) {
        return c.N;
    }

    // @kin:link:form:cells-at: {:template "Port.CellsAt({0}, {1})" :arity 2}
    public static int CellsAt(Cells c, int i) {
        if (i < 0 || i >= c.N) {
            throw new System.IndexOutOfRangeException();
        }
        return c.V[i];
    }

    // @kin:link:form:cells-set: {:template "Port.CellsSet({0}, {1}, {2})" :arity 3}
    public static void CellsSet(Cells c, int i, int v) {
        if (i < 0 || i >= c.N) {
            throw new System.IndexOutOfRangeException();
        }
        c.V[i] = v;
    }

    // @kin:link:form:cells-push: {:template "Port.CellsPush({0}, {1})" :arity 2}
    public static int CellsPush(Cells c, int v) {
        if (c.N == c.V.Length) {
            var w = new int[ArenaCapacity(c.V.Length, (long) c.N + 1)];
            System.Array.Copy(c.V, w, c.N);
            c.V = w;
        }
        c.V[c.N] = v;
        return c.N++;
    }

    // @kin:link:form:cells-fill: {:template "Port.CellsFill({0}, {1}, {2})" :arity 3}
    // `n` copies of `v` at once, answering the new length (see port.go).
    public static int CellsFill(Cells c, int n, int v) {
        if (n > 0) {
            CellsReserve(c, n);
            System.Array.Fill(c.V, v, c.N, n);
            c.N += n;
        }
        return c.N;
    }

    // @kin:link:form:cells-append: {:template "Port.CellsAppend({0}, {1}, {2}, {3})" :arity 4}
    // `from`'s cells at..at+n pushed at once, answering the new length.
    public static int CellsAppend(Cells c, Cells from, int at, int n) {
        if (n > 0) {
            if (at < 0 || at + n > from.N) {
                throw new System.IndexOutOfRangeException();
            }
            CellsReserve(c, n);
            System.Array.Copy(from.V, at, c.V, c.N, n);
            c.N += n;
        }
        return c.N;
    }

    static void CellsReserve(Cells c, int n) {
        if ((long) c.N + n > c.V.Length) {
            var w = new int[ArenaCapacity(c.V.Length, (long) c.N + n)];
            System.Array.Copy(c.V, w, c.N);
            c.V = w;
        }
    }

    // @kin:link:form:cells-drop: {:template "Port.CellsDrop({0}, {1})" :arity 2}
    public static void CellsDrop(Cells c, int n) {
        if (n < 0 || n > c.N) {
            throw new System.IndexOutOfRangeException();
        }
        c.N = n;
    }

    // @kin:link:form:cells-release: {:template "Port.CellsRelease({0})" :arity 1}
    // D1633: empty AND its storage given back (see port.go).
    public static void CellsRelease(Cells c) {
        c.V = new int[16];
        c.N = 0;
    }

    // @kin:link:form:cells-swap: {:template "Port.CellsSwap({0}, {1})" :arity 2}
    // D1654: two arenas' contents exchanged, nothing copied (see port.go).
    public static void CellsSwap(Cells a, Cells b) {
        int[] v = a.V;
        int n = a.N;
        a.V = b.V;
        a.N = b.N;
        b.V = v;
        b.N = n;
    }

    // ---------------------------------------------------------- the Bytes
    //
    // HK.0's `Bytes` (`nome.lang`): an owned, growable byte run kin writes and
    // reads. A `Blob` is a `byte[]` of exact length here, so the view is a COPY
    // of the live bytes, taken where it is read.
    public sealed class Bytes {
        internal byte[] V = new byte[16];
        internal int N = 0;
    }

    public static Bytes NewBytes() {
        return new Bytes();
    }

    public static int BytesLen(Bytes b) {
        return b.N;
    }

    public static int BytesAt(Bytes b, int i) {
        if (i < 0 || i >= b.N) {
            throw new System.IndexOutOfRangeException();
        }
        return b.V[i];
    }

    public static int BytesPush(Bytes b, int v) {
        if (b.N == b.V.Length) {
            System.Array.Resize(ref b.V, ArenaCapacity(b.V.Length, (long) b.N + 1));
        }
        b.V[b.N] = (byte) v;
        return b.N++;
    }

    public static int BytesDrop(Bytes b, int n) {
        if (n < 0 || n > b.N) {
            throw new System.IndexOutOfRangeException();
        }
        b.N = n;
        return n;
    }

    // Borrowed backing array. Read only the first b.N bytes before mutating b.
    internal static byte[] BytesView(Bytes b) => b.V;

    public static byte[] BytesBlob(Bytes b) {
        var o = new byte[b.N];
        System.Array.Copy(b.V, o, b.N);
        return o;
    }

    // @kin:link:form:sink-i32: {:template "Port.SinkI32({0}, {1})" :arity 2}
    public static void SinkI32(System.Text.StringBuilder s, int v) {
        // DIGITS ON THE STACK, not a string per cell (D1315): a bundle is
        // millions of cells. Invariant, as `ToString` was.
        System.Span<char> buf = stackalloc char[12];
        v.TryFormat(buf, out int n, default, System.Globalization.CultureInfo.InvariantCulture);
        s.Append(buf.Slice(0, n)).Append(' ');
    }

    // @kin:link:form:resource-get: {:template "Port.ResourceGet({0})" :arity 1 :throws true}
    // THROWS, as the JVM half does: an exception unwinds and kin generates
    // nothing at the call.
    public static byte[] ResourceGet(string url) {
        if (url.StartsWith("file:", System.StringComparison.Ordinal)) {
            string path = url.Substring(5);
            try {
                return System.IO.File.ReadAllBytes(path);
            } catch (System.IO.IOException e) {
                throw new System.Exception("file: " + path + ": " + e.Message);
            }
        }
        if (url.StartsWith("test:", System.StringComparison.Ordinal)) {
            return System.Text.Encoding.UTF8.GetBytes(url.Substring(5));
        }
        int colon = url.IndexOf(':');
        string scheme = colon < 0 ? "" : url.Substring(0, colon);
        throw new System.Exception(
            "no resolver is registered for the `" + scheme + ":` scheme in `" + url
            + "` -- register one, or correct the URL. A scheme nome does not know"
            + " is an error rather than an empty resource.");
    }

    // THE CLOCK AND THE ENTROPY ARE NOT PORTS ANY MORE (D1415). Nothing in
    // kin reads a clock -- the writer takes its dates from the document --
    // and the random bytes encryption needs reach kin in the emission job,
    // read by the host layer (`Engine.Config.Entropy`) from the engine's own config
    // rather than from a process-wide `NOME_FIXED_ENTROPY`.

    // @kin:link:form:limit-of: {:template "Port.LimitOf({0})" :arity 1}
    public static int LimitOf(int kind) {
        if (installedLimits.Value.TryGetValue(kind, out int had)) return had;
        string name = LimitName(kind);
        string v = System.Environment.GetEnvironmentVariable("NOME_LIMIT_" + name);
        if (v != null && int.TryParse(v, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out int n)) return n;
        return LimitDefault(kind);
    }

    // @kin:link:form:limit-breach: {:template "Port.LimitBreach({0}, {1})" :arity 2}
    public static int LimitBreach(int kind,int actual) {return LimitBreachAt(kind,actual,LimitOf(kind));}
    // @kin:link:form:limit-breach-at: {:template "Port.LimitBreachAt({0}, {1}, {2})" :arity 3}
    public static int LimitBreachAt(int kind, int actual, int bound) {
        string name = LimitName(kind);
        throw new System.Exception(
            "the " + name.ToLowerInvariant().Replace('_', ' ') + " limit is " + bound.ToString(System.Globalization.CultureInfo.InvariantCulture)
            + " and this document reached " + actual.ToString(System.Globalization.CultureInfo.InvariantCulture) + ". Raise it with NOME_LIMIT_"
            + name + ", or find out why the document needs that much -- a limit is"
            + " a bound on nome, not a statement about the document.");
    }

    // A SETTING IS A CHOICE AND NOT A BOUND, which is why it is a second
    // pair of forms and not a seventh limit. `nome.settings` says which
    // settings exist and what values each one may have; this says what each
    // is called and what it is when nobody said.
    //
    // @kin:link:form:setting-of: {:template "Port.SettingOf({0})" :arity 1}

    // ------------------------------------------------------------- the Task port
    //
    // SPEC 6: STRUCTURED FORK/JOIN and not a dependency-graph scheduler, and it is the
    // HOST's and not kin's -- the core never spawns and holds no closures. What kin
    // does is make the independent units NAMEABLE; the host submits them.
    //
    // THREE RULES, AND THE THIRD IS WHAT THIS SIGNATURE ENFORCES: results are merged IN
    // SUBMISSION ORDER and not completion order.

    // THE EXECUTOR (PP0, D1472; see Nome.Executor and the Go port's note):
    // where a unit runs is the embedder's, through the config; ParFor wraps the
    // job so an executor never sees settings, failures or results.

    /// The batch NOME_CASCADE_BATCH asks the cascade for (EW10, D1912): the
    /// gates' poke from outside, as NOME_TASKS is; 0 (unset, or not a positive
    /// number) is kin's default. The Go half has why.
    public static int CascadeBatch() {
        string v = System.Environment.GetEnvironmentVariable("NOME_CASCADE_BATCH");
        if (v != null && long.TryParse(v.Trim(), out long n) && n > 0 && n <= (1L << 30))
            return (int) n;
        return 0;
    }

    /// Whether NOME_TASKS=parallel asks for the stock workers where no executor
    /// is installed: `bb repeat`'s and `bb tasks`'s poke. SERIAL IS THE DEFAULT (SPEC 6).
    public static bool TasksParallel() {
        return System.Environment.GetEnvironmentVariable("NOME_TASKS") == "parallel";
    }

    /// The running engine's executor, installed by its stages; null is serial.
    [System.ThreadStatic] private static Nome.Executor installedExecutor;

    /// Puts an engine's executor in force on this thread and answers the one it replaced.
    public static Nome.Executor InstallExecutor(Nome.Executor e) {
        var was = installedExecutor;
        installedExecutor = e;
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

    /// A session as the port drives it; the engine layer adapts the SDK's.
    public interface IRasterPortSession {
        void Define(ulong id, string kind, int w, int h, int flags, byte[] data);
        /// `unit` is `nome.rasterroute`'s header words (0..17 and the regions), `dst` w x h x 4 samples.
        void Render(int[] unit, byte[] tape, byte[] dst);
        void Notice(string note);
        void Close();
    }

    /// A backend with its capability bits (kin's `rt-cap-of` of each word).
    public sealed class RasterInstall {
        internal readonly string Name;
        internal readonly System.Func<IRasterPortSession> Open;
        internal readonly bool Serial;
        internal readonly long Caps;
        public RasterInstall(string name, System.Func<IRasterPortSession> open, bool serial, long caps) {
            Name = name; Open = open; Serial = serial; Caps = caps;
        }
    }

    /// A render's use of a backend (VT-104): its session, opened at the first unit, and the ids it holds.
    public sealed class RasterRun {
        internal readonly RasterInstall Install;
        private IRasterPortSession session;
        private bool opened;
        private string failed;
        private readonly System.Collections.Generic.HashSet<ulong> defined = new();
        internal readonly object SerialLock = new();
        private readonly object own = new();
        internal RasterRun(RasterInstall install) { Install = install; }

        internal IRasterPortSession Open(int w, int h) {
            lock (Install.Serial ? SerialLock : own) lock (own) {
                if (!opened) {
                    opened = true;
                    try {
                        session = Install.Open();
                        if (session == null) failed = "it opened no session";
                    } catch (System.Exception err) { failed = err.Message; }
                }
                if (failed != null) throw RasterBackendFailed(Install.Name, w, h, failed);
                return session;
            }
        }

        internal bool Has(ulong id) { lock (own) return defined.Contains(id); }

        internal void Define(ulong id, string kind, int w, int h, int flags, byte[] data) {
            var s = Open(w, h);
            lock (Install.Serial ? SerialLock : own) lock (own) {
                if (defined.Contains(id)) return;
                try { s.Define(id, kind, w, h, flags, data); }
                catch (System.Exception err) { throw RasterBackendFailed(Install.Name, w, h, "defining a " + kind + ": " + err.Message); }
                defined.Add(id);
            }
        }

        /// Ends the session, when one was opened.
        public void Close() {
            lock (Install.Serial ? SerialLock : own) lock (own) {
                if (session != null) {
                    try { session.Close(); } catch (System.Exception) {}
                    session = null;
                }
            }
        }
    }

    /// The running render's raster run, installed by its stages; null is the built-in.
    [System.ThreadStatic] private static RasterRun installedRaster;

    /// Puts a render's raster run in force on this thread and answers the one it replaced.
    public static RasterRun InstallRaster(RasterRun r) {
        var was = installedRaster;
        installedRaster = r;
        return was;
    }

    /// What `NOME_RASTER_BACKEND` names when no config installed one (the gates' poke); set by the engine layer.
    public static volatile System.Func<string, RasterInstall> EnvRaster;
    private static readonly System.Lazy<RasterInstall> envRasterValue = new(() => {
        var name = System.Environment.GetEnvironmentVariable("NOME_RASTER_BACKEND");
        return string.IsNullOrEmpty(name) || EnvRaster == null ? null : EnvRaster(name);
    });

    /// A render's run: the config's backend, or the gates' poke; null for the built-in.
    public static RasterRun NewRasterRun(RasterInstall configured) {
        var r = configured ?? envRasterValue.Value;
        return r == null ? null : new RasterRun(r);
    }

    internal static RasterRun CurrentRaster() => installedRaster;

    // @kin:link:form:raster-backend-caps: {:template "Port.RasterBackendCaps()" :arity 0}
    /// The installed backend's capability bits, or -1 when none is installed.
    public static long RasterBackendCaps() {
        var r = CurrentRaster();
        return r == null ? -1 : r.Install.Caps;
    }

    static System.Exception RasterBackendFailed(string name, int w, int h, string why) =>
        new System.InvalidOperationException("raster-backend-failed: the raster backend \"" + name + "\" failed on a "
            + w + "x" + h + " unit: " + why);

    internal static ulong RasterId(int hi, int lo) => ((ulong)(uint)hi << 32) | (uint)lo;

    // @kin:link:form:raster-backend-has: {:template "Port.RasterBackendHas({0}, {1})" :arity 2}
    /// 1 when the session holds resource (hi, lo).
    public static int RasterBackendHas(int hi, int lo) {
        var r = CurrentRaster();
        return r != null && r.Has(RasterId(hi, lo)) ? 1 : 0;
    }

    private static readonly string[] RasterKinds = { "empty", "font", "image", "picture", "gradient" };

    static byte[] LeBytes(int[] v, int from, int n) {
        var outb = new byte[n * 4];
        for (int i = 0; i < n; i++) {
            uint x = (uint)v[from + i];
            outb[4 * i] = (byte)x; outb[4 * i + 1] = (byte)(x >> 8);
            outb[4 * i + 2] = (byte)(x >> 16); outb[4 * i + 3] = (byte)(x >> 24);
        }
        return outb;
    }

    // @kin:link:form:raster-backend-define: {:template "Port.RasterBackendDefine({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
    /// Defines an image (straight RGBA words, red low), picture, gradient or empty resource.
    public static int RasterBackendDefine(int kind, int hi, int lo, int w, int h, int flags, Cells words) {
        var r = CurrentRaster();
        if (r == null) throw RasterBackendFailed("", w, h, "no raster backend is installed");
        if (kind < 0 || kind >= RasterKinds.Length) throw RasterBackendFailed(r.Install.Name, w, h, "an unknown resource kind");
        r.Define(RasterId(hi, lo), RasterKinds[kind], w, h, flags, LeBytes(words.V, 0, words.N));
        return 0;
    }

    // @kin:link:form:raster-backend-define-font: {:template "Port.RasterBackendDefineFont({0}, {1}, {2})" :arity 3}
    /// Defines a font resource: the face's file bytes.
    public static int RasterBackendDefineFont(int hi, int lo, byte[] face) {
        var r = CurrentRaster();
        if (r == null) throw RasterBackendFailed("", 0, 0, "no raster backend is installed");
        r.Define(RasterId(hi, lo), "font", 0, 0, 0, face);
        return 0;
    }

    // @kin:link:form:raster-backend-draw: {:template "Port.RasterBackendDraw({0}, {1})" :arity 2}
    /// Hands the session a unit (`nome.rasterroute`'s words) and leaves its w x h x 4 samples in `out_`,
    /// one cell each (a u16 or f16 sample its 16 bits); `out_` arrives holding the previous frame's
    /// samples when the unit carries regions.
    public static int RasterBackendDraw(Cells unit, Cells out_) {
        var r = CurrentRaster();
        int w = unit.N >= 4 ? unit.V[2] : 0, h = unit.N >= 4 ? unit.V[3] : 0;
        if (r == null) throw RasterBackendFailed("", w, h, "no raster backend is installed");
        if (unit.N < 18 || w < 0 || h < 0 || (unit.V[17] >= 0 && 18L + 4L * unit.V[17] > unit.N))
            throw RasterBackendFailed(r.Install.Name, w, h, "the unit is malformed");
        int at = unit.V[17] < 0 ? 18 : 18 + 4 * unit.V[17];
        var head = new int[at];
        System.Array.Copy(unit.V, head, at);
        var tape = LeBytes(unit.V, at, unit.N - at);
        int sample = unit.V[5] == 0 ? 1 : 2;
        int n = w * h * 4;
        var dst = new byte[n * sample];
        if (unit.V[17] >= 0 && out_.N == n)
            for (int i = 0; i < n; i++) {
                int v = out_.V[i];
                if (sample == 1) dst[i] = (byte)v; else { dst[2 * i] = (byte)v; dst[2 * i + 1] = (byte)(v >> 8); }
            }
        var s = r.Open(w, h);
        try {
            if (r.Install.Serial) lock (r.SerialLock) s.Render(head, tape, dst);
            else s.Render(head, tape, dst);
        } catch (System.Exception err) {
            throw RasterBackendFailed(r.Install.Name, w, h, err.Message);
        }
        out_.N = 0;
        if (sample == 1) foreach (var b in dst) CellsPush(out_, b);
        else for (int i = 0; i + 1 < dst.Length; i += 2) CellsPush(out_, dst[i] | dst[i + 1] << 8);
        ClampAnswer(out_);
        return 0;
    }

    /// A backend's answer as premultiplied 8-bit samples, as `su-set` would
    /// make it (VT-172): each sample at most 255, each colour at most its
    /// pixel's alpha. `rr-answer` takes the answer as the surface's samples.
    static void ClampAnswer(Cells out_) {
        var v = out_.V;
        for (int i = 0; i + 3 < out_.N; i += 4) {
            int a = System.Math.Min(System.Math.Max(v[i + 3], 0), 255);
            v[i + 3] = a;
            for (int k = i; k < i + 3; k++) v[k] = System.Math.Min(System.Math.Min(System.Math.Max(v[k], 0), 255), a);
        }
    }

    // @kin:link:form:raster-backend-note: {:template "Port.RasterBackendNote({0})" :arity 1}
    /// Gives the session a unit's sentence.
    public static int RasterBackendNote(byte[] line) {
        var r = CurrentRaster();
        if (r == null) return 0;
        var s = r.Open(0, 0);
        var text = System.Text.Encoding.UTF8.GetString(line);
        try {
            if (r.Install.Serial) lock (r.SerialLock) s.Notice(text); else s.Notice(text);
        } catch (System.Exception) {}
        return 0;
    }

    /// Runs job(i) for every i in [0, n) through this thread's executor: the
    /// installed one; else, under NOME_TASKS=parallel, the stock workers at the
    /// machine's processor count; else serially. A unit sees the caller's
    /// settings, limits and hyphenation on whatever thread runs it, in copies of
    /// its own, and runs any nested ParFor serially.
    public static void ParFor(int n, System.Action<int> job) {
        if (n <= 0) return;
        var executor = installedExecutor;
        // ONE UNIT IS NOT WORTH A THREAD.
        if (n == 1) executor = Nome.Executors.Serial();
        else if (executor == null)
            executor = TasksParallel() ? Nome.Executors.Workers(System.Environment.ProcessorCount) : Nome.Executors.Serial();
        var settings = new System.Collections.Generic.Dictionary<int, int>(installed.Value);
        var limits = new System.Collections.Generic.Dictionary<int, int>(installedLimits.Value);
        var hyphenation = installedHyphenation.Value;
        var raster = installedRaster;
        var failures = new System.Runtime.ExceptionServices.ExceptionDispatchInfo[n];
        var ran = new int[n];
        var outer = InstallExecutor(null);
        try {
            executor(n, i => {
                if (i < 0 || i >= n) throw new System.InvalidOperationException("executor-contract: the executor asked for unit " + i + " of " + n);
                var was = installed.Value; var wasLimits = installedLimits.Value; var wasHyphenation = installedHyphenation.Value;
                var wasExecutor = InstallExecutor(null);
                var wasRaster = InstallRaster(raster);
                installed.Value = new(settings); installedLimits.Value = new(limits); installedHyphenation.Value = hyphenation;
                try { job(i); }
                catch (System.Exception err) { failures[i] = System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(err); }
                finally {
                    installed.Value = was; installedLimits.Value = wasLimits; installedHyphenation.Value = wasHyphenation;
                    InstallExecutor(wasExecutor);
                    InstallRaster(wasRaster);
                    System.Threading.Interlocked.Increment(ref ran[i]);
                }
            });
        } finally {
            InstallExecutor(outer);
        }
        for (int i = 0; i < n; i++) {
            int got = System.Threading.Volatile.Read(ref ran[i]);
            if (got != 1) throw new System.InvalidOperationException("executor-contract: unit " + i + " of " + n + " had run " + got
                + " times when the executor returned; an executor runs every unit exactly once and returns after all have finished");
        }
        foreach (var failure in failures) failure?.Throw();
    }

    /// `nome.deflate`'s `dz-zlib` (PP1, D1479), registered by the engine layer.
    public delegate int ZlibFn(Cells src, Cells @out, Cells tmp, Cells st, Cells head, Cells prev, Cells best, Cells toks);

    /// The registered deflater; null leaves ZlibEach answering 0.
    public static volatile ZlibFn Zlib;

    /// One worker's deflate arenas, reused unit after unit (D1465 H8/H9).
    private static readonly System.Threading.ThreadLocal<Cells[]> zlibScratch = new(() => {
        var s = new Cells[8];
        for (int i = 0; i < 8; i++) s[i] = new Cells();
        return s;
    });

    // @kin:link:form:zlib-each: {:template "Port.ZlibEach({0}, {1}, {2}, {3})" :arity 4}
    /// PP1's job form (D1479): the (start, length) spans of `raw`, each
    /// deflated by `dz-zlib` as an independent unit through the running
    /// executor (ParFor), appended to `streams` IN SPAN ORDER with each
    /// stream's length pushed to `lens`. Answers 1, or 0 when no deflater is
    /// registered.
    public static int ZlibEach(Cells raw, Cells spans, Cells streams, Cells lens) {
        var z = Zlib;
        if (z == null) return 0;
        int n = spans.N / 2;
        var outs = new int[n][];
        ParFor(n, i => {
            var s = zlibScratch.Value;
            int at = spans.V[2 * i], len = spans.V[2 * i + 1];
            s[0].N = 0;
            for (int k = 0; k < len; k++) CellsPush(s[0], raw.V[at + k]);
            z(s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7]);
            outs[i] = new int[s[1].N]; System.Array.Copy(s[1].V, outs[i], s[1].N);
        });
        foreach (var o in outs) {
            CellsPush(lens, o.Length);
            foreach (int b in o) CellsPush(streams, b);
        }
        return 1;
    }

    /// `nome.emitloop`'s `ep-tagged-page-tape` (PP2, D1480), registered by the engine layer.
    public delegate int TapeFn(Cells steps, Cells placed, Cells windows, Cells frags, Cells colours, Cells borders, Cells radii,
                               Cells texts, Cells runs, Cells images, Cells lattice, int page, int mode, Cells path, Cells quad,
                               Cells tape, Cells index, Cells geo, Cells tags);

    /// The registered tape builder; null leaves TapeEach answering 0.
    public static volatile TapeFn Tape;

    /// One worker's tape arenas (path, quad, tape), reused unit after unit.
    private static readonly System.Threading.ThreadLocal<Cells[]> tapeScratch = new(() => new[] { new Cells(), new Cells(), new Cells() });

    /// TapeInputs' hand-over to the next TapeEach on this thread.
    [System.ThreadStatic] private static Cells[] tapeInputs;

    // @kin:link:form:tape-inputs: {:template "Port.TapeInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /// Hands TapeEach its first ten read-only inputs (a form takes at most ten arguments).
    public static int TapeInputs(Cells steps, Cells placed, Cells windows, Cells frags, Cells colours, Cells borders,
                                 Cells radii, Cells texts, Cells runs, Cells images) {
        tapeInputs = new[] { steps, placed, windows, frags, colours, borders, radii, texts, runs, images };
        return 0;
    }

    // @kin:link:form:tape-each: {:template "Port.TapeEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8})" :arity 9}
    /// PP2's job form (D1480): pages `first` to `end`, each one's display list
    /// built by `ep-tagged-page-tape` as an independent unit through the
    /// running executor (ParFor), appended to `tapes` IN PAGE ORDER with each
    /// tape's (start, length) pushed to `spans`. The first ten inputs came from
    /// TapeInputs. Answers 1, or 0 when no tape builder is registered.
    public static int TapeEach(Cells lattice, int first, int end, int mode, Cells index, Cells geo, Cells tags,
                               Cells tapes, Cells spans) {
        var inp = tapeInputs;
        tapeInputs = null;
        var t = Tape;
        if (t == null || inp == null) return 0;
        int n = System.Math.Max(0, end - first);
        var outs = new int[n][];
        ParFor(n, i => {
            var s = tapeScratch.Value;
            s[2].N = 0;
            t(inp[0], inp[1], inp[2], inp[3], inp[4], inp[5], inp[6], inp[7], inp[8], inp[9], lattice, first + i, mode,
              s[0], s[1], s[2], index, geo, tags);
            outs[i] = new int[s[2].N];
            System.Array.Copy(s[2].V, outs[i], s[2].N);
        });
        foreach (var o in outs) {
            CellsPush(spans, tapes.N);
            CellsPush(spans, o.Length);
            foreach (int b in o) CellsPush(tapes, b);
        }
        return 1;
    }

    /// `nome.textpass`'s `tp-lift-job` (PP4, D1496), registered by the engine layer.
    public delegate int TextJobFn(Cells boxes, Cells kids, Cells nodes, Cells attrs, Cells text, byte[] t, Cells rows,
                                  Cells sizes, Cells lens, byte[][] faces, Cells ff, Cells fnm, Cells ftx, Cells cover,
                                  Cells ranges, Cells memo, Cells facts, Cells model, Cells lns, Cells texts, Cells intr,
                                  Cells bands, Cells auto, Cells widths, Cells lmetrics, Cells lastBase, Cells up,
                                  Cells bparents, Cells ubidi, Cells bface, Cells seen, Cells owidths, Cells lifted,
                                  int root, int rmode, int u, Cells wmemo, Cells wpd, Cells wwc, Cells @out);

    /// The registered paragraph job; null leaves TextEach answering 0.
    public static volatile TextJobFn TextJob;

    /// TextInputs' hand-over to the next TextEach on this thread, thirty arenas in order.
    [System.ThreadStatic] private static System.Collections.Generic.List<Cells> textInputs;

    // @kin:link:form:text-inputs: {:template "Port.TextInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /// Hands TextEach ten more of its thirty arenas, in order (a form takes at most ten arguments).
    public static int TextInputs(Cells a0, Cells a1, Cells a2, Cells a3, Cells a4, Cells a5, Cells a6, Cells a7,
                                 Cells a8, Cells a9) {
        textInputs ??= new System.Collections.Generic.List<Cells>();
        if (textInputs.Count >= 30) textInputs.Clear();
        textInputs.AddRange(new[] { a0, a1, a2, a3, a4, a5, a6, a7, a8, a9 });
        return 0;
    }

    /// Whether this thread's execution has a parallel executor: the installed one, or NOME_TASKS=parallel's.
    public static bool ParallelConfigured() {
        return installedExecutor != null || TasksParallel();
    }

    // @kin:link:form:text-each: {:template "Port.TextEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7})" :arity 8}
    /// PP4's job form (D1496): `units` runs of the text pass's lifted
    /// paragraphs, each broken by `tp-lift-job` as an independent unit through
    /// the running executor (ParFor), the records appended to `outs` IN UNIT
    /// ORDER with each unit's (start, length) pushed to `ospans`. The first
    /// thirty arenas came from TextInputs; a unit writes only its own
    /// paragraphs' rows of the shared ones. A worker's caches (memo copy,
    /// positioning digests, word shapes) are fresh each call. Answers 1, or 0
    /// when no job is registered, nothing was handed over or the executor is
    /// serial: the walk then breaks every paragraph itself.
    public static int TextEach(Cells lifted, byte[] t, byte[][] faces, int root, int rmode, int units,
                               Cells outs, Cells ospans) {
        // A negative `units` only asks whether jobs would run, keeping the inputs.
        if (units < 0) return TextJob != null && ParallelConfigured() ? 1 : 0;
        var inp = textInputs == null ? System.Array.Empty<Cells>() : textInputs.ToArray();
        textInputs?.Clear();
        var j = TextJob;
        if (j == null || inp.Length != 30 || !ParallelConfigured()) return 0;
        int n = System.Math.Max(0, units);
        var res = new int[n][];
        var pool = new System.Collections.Concurrent.ConcurrentBag<Cells[]>();
        ParFor(n, i => {
            if (!pool.TryTake(out var s)) s = new[] { new Cells(), new Cells(), new Cells(), new Cells() };
            s[3].N = 0;
            j(inp[0], inp[1], inp[2], inp[3], inp[4], t, inp[5], inp[6], inp[7], faces,
              inp[8], inp[9], inp[10], inp[11], inp[12], inp[13], inp[14], inp[15], inp[16], inp[17], inp[18], inp[19],
              inp[20], inp[21], inp[22], inp[23], inp[24], inp[25], inp[26], inp[27], inp[28], inp[29], lifted,
              root, rmode, i, s[0], s[1], s[2], s[3]);
            res[i] = new int[s[3].N];
            System.Array.Copy(s[3].V, res[i], s[3].N);
            pool.Add(s);
        });
        foreach (var o in res) {
            CellsPush(ospans, outs.N);
            CellsPush(ospans, o.Length);
            foreach (int b in o) CellsPush(outs, b);
        }
        return 1;
    }

    /// `nome.paintfill`'s `pf-rows-job` (PP3, D1487), registered by the engine layer.
    public delegate int RowsJobFn(Cells boxes, Cells nodes, byte[] t, Cells rows, Cells sizes, Cells lens, Cells dims, int i, Cells rec);

    /// The registered row job; null leaves RowsEach answering 0.
    public static volatile RowsJobFn RowsJob;

    // @kin:link:form:rows-each: {:template "Port.RowsEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /// PP3's paint-row job form (D1487): `units` runs of boxes, each one's
    /// background, border and radii rows made by `pf-rows-job` as an
    /// independent unit through the running executor (ParFor), appended to
    /// `recs` IN UNIT ORDER with each record's (start, length) pushed to
    /// `rspans`. The inputs are shared and only read. Answers 1, or 0 when no
    /// row job is registered.
    public static int RowsEach(Cells boxes, Cells nodes, byte[] t, Cells rows, Cells sizes, Cells lens, Cells dims,
                               int units, Cells recs, Cells rspans) {
        var j = RowsJob;
        if (j == null) return 0;
        int n = System.Math.Max(0, units);
        var outs = new int[n][];
        ParFor(n, i => {
            var rec = new Cells();
            j(boxes, nodes, t, rows, sizes, lens, dims, i, rec);
            outs[i] = new int[rec.N];
            System.Array.Copy(rec.V, outs[i], rec.N);
        });
        // D1758: `recs` held at every unit's rows summed, at once.
        long total = recs.N;
        foreach (var o in outs) total += o.Length;
        if (total > ArenaCeiling) ArenaRefused(total);
        CellsReserveTo(recs, (int) total);
        foreach (var o in outs) {
            CellsPush(rspans, recs.N);
            CellsPush(rspans, o.Length);
            foreach (int b in o) CellsPush(recs, b);
        }
        return 1;
    }

    /// `nome.layoutfill`'s `lo-facts-job` (PP5, D1501), registered by the engine layer.
    public delegate int FactsJobFn(Cells boxes, Cells kids, Cells nodes, Cells source, Cells rows, Cells sizes,
                                   Cells lens, Cells imgs, Cells wmd, Cells present, Cells parents, byte[] t,
                                   Cells dims, int i, Cells rec);

    /// The registered layout-facts job; null leaves FactsEach answering 0.
    public static volatile FactsJobFn FactsJob;

    /// FactsInputs' hand-over to the next FactsEach on this thread.
    [System.ThreadStatic] private static Cells[] factsInputs;

    // @kin:link:form:facts-inputs: {:template "Port.FactsInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /// Hands FactsEach its first ten read-only inputs (a form takes at most ten arguments).
    public static int FactsInputs(Cells boxes, Cells kids, Cells nodes, Cells source, Cells rows, Cells sizes,
                                  Cells lens, Cells imgs, Cells wmd, Cells present) {
        factsInputs = new[] { boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present };
        return 0;
    }

    // @kin:link:form:facts-each: {:template "Port.FactsEach({0}, {1}, {2}, {3}, {4}, {5})" :arity 6}
    /// PP5's job form (D1501): `units` runs of boxes, each one's layout facts
    /// and box-model rows made by `lo-facts-job` as an independent unit
    /// through the running executor (ParFor), appended to `recs` IN UNIT
    /// ORDER with each record's (start, length) pushed to `rspans`. The first
    /// ten inputs came from FactsInputs; all are shared and only read.
    /// Answers 1, or 0 when no job is registered, nothing was handed over or
    /// the executor is serial. A negative `units` only asks whether it would
    /// run jobs.
    public static int FactsEach(Cells parents, byte[] t, Cells dims, int units, Cells recs, Cells rspans) {
        if (units < 0) return FactsJob != null && ParallelConfigured() ? 1 : 0;
        var inp = factsInputs;
        factsInputs = null;
        var j = FactsJob;
        if (j == null || inp == null || !ParallelConfigured()) return 0;
        int n = System.Math.Max(0, units);
        var outs = new int[n][];
        ParFor(n, i => {
            var rec = new Cells();
            j(inp[0], inp[1], inp[2], inp[3], inp[4], inp[5], inp[6], inp[7], inp[8], inp[9], parents, t, dims, i, rec);
            outs[i] = new int[rec.N];
            System.Array.Copy(rec.V, outs[i], rec.N);
        });
        // D1758: `recs` held at every unit's rows summed, at once.
        long total = recs.N;
        foreach (var o in outs) total += o.Length;
        if (total > ArenaCeiling) ArenaRefused(total);
        CellsReserveTo(recs, (int) total);
        foreach (var o in outs) {
            CellsPush(rspans, recs.N);
            CellsPush(rspans, o.Length);
            foreach (int b in o) CellsPush(recs, b);
        }
        return 1;
    }

    /// `nome.emitloop`'s `ep-font-job` (PP3, D1481), registered by the engine layer.
    public delegate int FontJobFn(byte[][] faces, Cells keeps, Cells kspan, Cells uni, int flate, int f, Cells rec,
            Cells zout, Cells tmp, Cells st, Cells head, Cells prev, Cells best, Cells toks);

    /// The registered font job; null leaves FontEach answering 0.
    public static volatile FontJobFn FontJob;

    // @kin:link:form:font-each: {:template "Port.FontEach({0}, {1}, {2}, {3}, {4}, {5}, {6})" :arity 7}
    /// PP3's job form (D1481): every face's `ep-font-job` record (its checks,
    /// subset and compressed streams) made as an independent unit through the
    /// running executor (ParFor), appended to `recs` IN FACE ORDER with each
    /// record's (start, length) pushed to `rspans`. The inputs are shared and
    /// only read. Answers 1, or 0 when no font job is registered.
    public static int FontEach(byte[][] faces, Cells keeps, Cells kspan, Cells uni, int flate, Cells recs, Cells rspans) {
        var j = FontJob;
        if (j == null) return 0;
        int n = faces.Length;
        var outs = new int[n][];
        ParFor(n, i => {
            var rec = new Cells();
            var s = zlibScratch.Value;
            j(faces, keeps, kspan, uni, flate, i, rec, s[1], s[2], s[3], s[4], s[5], s[6], s[7]);
            outs[i] = new int[rec.N];
            System.Array.Copy(rec.V, outs[i], rec.N);
        });
        // D1758: `recs` held at every unit's rows summed, at once.
        long total = recs.N;
        foreach (var o in outs) total += o.Length;
        if (total > ArenaCeiling) ArenaRefused(total);
        CellsReserveTo(recs, (int) total);
        foreach (var o in outs) {
            CellsPush(rspans, recs.N);
            CellsPush(rspans, o.Length);
            foreach (int b in o) CellsPush(recs, b);
        }
        return 1;
    }

    /// `nome.emitfile`'s `ef-raster-job` (D1714), registered by the engine layer.
    public delegate int RasterJobFn(Cells tapes, Cells spans, byte[][] faces, Cells data, Cells rows, int bgbase, int dpi, int page, Cells out_);

    /// The registered raster job; null leaves RasterEach answering 0.
    public static volatile RasterJobFn RasterJob;

    // @kin:link:form:raster-each: {:template "Port.RasterEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :arity 10}
    /// D1714's job form: pages 0 to n of a window, each one's `ef-raster-job`
    /// (its rasterisation under a budget of its own and its PNG datastream)
    /// made as an independent unit through the running executor (ParFor),
    /// appended to `outs` IN PAGE ORDER with each stream's (start, length)
    /// pushed to `ospans`. The inputs are shared and only read. Answers 1, or
    /// 0 when no raster job is registered.
    public static int RasterEach(Cells tapes, Cells spans, byte[][] faces, Cells data, Cells rows, int bgbase, int dpi,
                                 int n, Cells outs, Cells ospans) {
        var j = RasterJob;
        if (j == null) return 0;
        var res = new int[System.Math.Max(n, 0)][];
        ParFor(res.Length, i => {
            var out_ = new Cells();
            j(tapes, spans, faces, data, rows, bgbase, dpi, i, out_);
            res[i] = new int[out_.N];
            System.Array.Copy(out_.V, res[i], out_.N);
        });
        foreach (var o in res) {
            CellsPush(ospans, outs.N);
            CellsPush(ospans, o.Length);
            foreach (int b in o) CellsPush(outs, b);
        }
        return 1;
    }

    /// Runs `n` independent units through ParFor and answers their results IN
    /// SUBMISSION ORDER: each unit writes its own slot, which is rule 3.
    public static System.Collections.Generic.IList<object> TaskRun(
            int n, System.Func<int, object> f) {
        var outp = new object[n];
        ParFor(n, i => outp[i] = f(i));
        return outp;
    }

    /// The settings a host has put in force -- see SettingOf.
    ///
    /// Per thread, as SPEC 5.5 requires. Another execution thread cannot replace
    /// this thread's installed settings or limits.
    private static readonly System.Threading.ThreadLocal<System.Collections.Generic.Dictionary<int, int>> installed
        = new(() => new());
    private static readonly System.Threading.ThreadLocal<System.Collections.Generic.Dictionary<int, int>> installedLimits
        = new(() => new());

    /// An engine's registered hyphenation dictionaries (B15): the blob
    /// `nome.hyphenreg` packed, a job input installed per thread like the
    /// settings and read through the port by the text pass. Never written.
    private static readonly System.Threading.ThreadLocal<byte[]> installedHyphenation
        = new(() => System.Array.Empty<byte>());

    public static void InstallHyphenation(byte[] pack) {
        installedHyphenation.Value = pack ?? System.Array.Empty<byte>();
    }

    /// THE BUNDLED DICTIONARIES (B15, SPEC "Bundled dictionaries"): Danish,
    /// Dutch, French, German, Hungarian, Italian, Portuguese, Spanish, Swedish
    /// and Turkish, precompiled into `Nome.Hyphdefaults` and answered as though
    /// every engine had registered them before its own. Found by name, so a
    /// slim build that leaves the class out has none; built once, when a
    /// paragraph first hyphenates.
    private static readonly System.Lazy<byte[]> bundledHyphenation = new(() => {
        var type = typeof(Port).Assembly.GetType("Nome.Hyphdefaults");
        if (type == null) return System.Array.Empty<byte>();
        var output = NewBytes();
        type.GetMethod("HdPack")!.Invoke(null, new object[] { output });
        return BytesBlob(output);
    });

    public static byte[] BundledHyphenation() => bundledHyphenation.Value;

    /// `nome.hyphenreg`'s `hr-merge`, set by the engine layer (the port
    /// reaches no generated module).
    public static System.Func<byte[], byte[], byte[]> HyphenationMerge;

    /// Each registry merged with the bundled dictionaries, by identity.
    private static readonly System.Runtime.CompilerServices.ConditionalWeakTable<byte[], byte[]> mergedHyphenation = new();

    // @kin:link:form:hyphenation-pack: {:template "Port.HyphenationPack()" :arity 0}
    public static byte[] HyphenationPack() {
        var user = installedHyphenation.Value;
        var bundled = bundledHyphenation.Value;
        if (bundled.Length == 0) return user;
        if (user.Length == 0) return bundled;
        return mergedHyphenation.GetValue(user, u => HyphenationMerge(u, bundled));
    }

    // ---------------------------------- an engine's installs, per call (D1495)
    //
    // A CONFIG'S LIMITS, SETTINGS AND DICTIONARIES BELONG TO THE CALLS OF ITS
    // ENGINE, not to the thread its constructor ran on: the constructor used to
    // install them and nothing took them back, so a default engine made after a
    // tight `nodes` one answered under its limit. An entry point holds an
    // EngineInstall for its duration; Dispose puts back what the thread had, by
    // return or by exception. Nested entry points of the one engine find it
    // installed and do nothing.
    private static readonly System.Threading.ThreadLocal<long> installedEngine = new(() => 0L);
    private static long engineIds = 0;

    /// A fresh identity for an engine (never 0, which is "none installed").
    internal static long NextEngineId() => System.Threading.Interlocked.Increment(ref engineIds);

    internal sealed class EngineInstall : System.IDisposable {
        private readonly bool active;
        private long wasId;
        private System.Collections.Generic.Dictionary<int, int> wasSettings, wasLimits;
        private byte[] wasHyphenation;
        private EngineInstall(bool active) { this.active = active; }

        /// Puts this engine's installs in force on the thread unless they are.
        internal static EngineInstall Enter(long id, System.Collections.Generic.Dictionary<int, int> settings,
                                          System.Collections.Generic.Dictionary<int, int> limits, byte[] hyphenation) {
            if (installedEngine.Value == id) return new EngineInstall(false);
            var scope = new EngineInstall(true);
            scope.wasId = installedEngine.Value;
            scope.wasSettings = installed.Value;
            scope.wasLimits = installedLimits.Value;
            scope.wasHyphenation = installedHyphenation.Value;
            installedEngine.Value = id;
            installed.Value = new System.Collections.Generic.Dictionary<int, int>(settings);
            installedLimits.Value = new System.Collections.Generic.Dictionary<int, int>(limits);
            InstallHyphenation(hyphenation);
            return scope;
        }

        public void Dispose() {
            if (!active) return;
            installed.Value = wasSettings;
            installedLimits.Value = wasLimits;
            installedHyphenation.Value = wasHyphenation;
            installedEngine.Value = wasId;
        }
    }

    public static void InstallLimit(int kind, int value, bool on) {
        if (on) { installedLimits.Value[kind] = value; } else { installedLimits.Value.Remove(kind); }
    }

    /// Puts one in force, or clears it when `on` is false.
    public static void InstallSetting(int kind, int value, bool on) {
        if (on) { installed.Value[kind] = value; } else { installed.Value.Remove(kind); }
    }

    public static int SettingOf(int kind) {
        // WHAT A HOST INSTALLED, FIRST -- see the Java half's note and SPEC 5.5.
        if (installed.Value.TryGetValue(kind, out int had)) {
            return had;
        }
        string name = SettingName(kind);
        string v = System.Environment.GetEnvironmentVariable("NOME_SETTING_" + name);
        if (v != null && int.TryParse(v, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out int n)) return n;
        return SettingDefault(kind);
    }

    // AND THE ONE WAY A SETTING CAN FAIL IS A VALUE THAT IS NOT ONE OF ITS
    // VALUES. Like a breach, this never returns.
    //
    // @kin:link:form:setting-refused: {:template "Port.SettingRefused({0}, {1})" :arity 2}
    public static int SettingRefused(int kind, int actual) {
        string name = SettingName(kind);
        throw new System.Exception(
            actual.ToString(System.Globalization.CultureInfo.InvariantCulture) + " is not a value of the " + name.ToLowerInvariant().Replace('_', ' ')
            + " setting. Set NOME_SETTING_" + name + " to one of its own values -- a"
            + " setting nome does not recognise is an error rather than a default,"
            + " because the alternative is a document that looks finished.");
    }

    private static string SettingName(int kind) {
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

    private static int SettingDefault(int kind) {
        switch (kind) {
            case 5: return 1;
            case 10: return 96;
            case 13: return 300;
            case 14: return 128;
            case 15: return 0;
            default: return 0;
        }
    }

    private static string LimitName(int kind) {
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

    private static int LimitDefault(int kind) {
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

    // ------------------------------------------------------------ the laws
    //
    // The assertions `nome.test` calls. The Go half's comment is the argument
    // for their being here rather than in each framework's own vocabulary arm,
    // and for their carrying no host-linkage annotation.
    //
    // A PLAIN EXCEPTION AND NOT `Xunit.Assert`, so that this file needs no
    // xunit reference: `Port.cs` is compiled into every C# build of nome and a
    // test-framework dependency in it would reach the engine. xunit reports a
    // thrown exception as a failed test with its message, which is all the
    // assert API would have given.
    public static int AssertEq(int got, int want, string name) {
        if (got != want) {
            throw new System.Exception(
                name + "\n      want " + want.ToString(System.Globalization.CultureInfo.InvariantCulture) + "\n      got  " + got.ToString(System.Globalization.CultureInfo.InvariantCulture));
        }
        return 0;
    }

    // kin has no `Bool` in its arithmetic -- every predicate in this engine
    // answers 0 or 1 -- so this asks about the integer rather than inventing a
    // conversion at the boundary.
    public static int AssertTrue(int v, string name) {
        if (v != 1) {
            throw new System.Exception(
                name + "\n      want 1 (true)\n      got  " + v.ToString(System.Globalization.CultureInfo.InvariantCulture));
        }
        return 0;
    }

    // Which row of a sweep an assertion was about: " [3]", " [3 7]",
    // " [3 7 0]", or nothing. The Go half's comment says why these are indices
    // and not values.
    private static string AtSuffix(int i, int j, int k) {
        if (i < 0) return "";
        string s = " [" + i.ToString(System.Globalization.CultureInfo.InvariantCulture);
        if (j >= 0) {
            s += " " + j.ToString(System.Globalization.CultureInfo.InvariantCulture);
            if (k >= 0) s += " " + k.ToString(System.Globalization.CultureInfo.InvariantCulture);
        }
        return s + "]";
    }

    // AssertEq for a law over a sweep: the same assertion, plus which row.
    public static int AssertEqAt(int got, int want, string name,
                                 int i, int j, int k) {
        if (got != want) {
            throw new System.Exception(
                name + AtSuffix(i, j, k) +
                "\n      want " + want.ToString(System.Globalization.CultureInfo.InvariantCulture) + "\n      got  " + got.ToString(System.Globalization.CultureInfo.InvariantCulture));
        }
        return 0;
    }

    // AssertThat for a law over a sweep. It exists because `kin.lang`'s `if`
    // is a STATEMENT, so a law inside a loop cannot turn a comparison into a
    // 0 or a 1.
    public static int AssertThatAt(bool v, string name, int i, int j, int k) {
        if (!v) {
            throw new System.Exception(
                name + AtSuffix(i, j, k) + "\n      does not hold");
        }
        return 0;
    }

    // The `bool` half: `kin.lang`'s comparisons produce one, a kin predicate
    // produces 0 or 1, and the two are different types in all three languages.
    public static int AssertThat(bool v, string name) {
        if (!v) {
            throw new System.Exception(name + "\n      does not hold");
        }
        return 0;
    }

    // A string as an arena of CODE POINTS. The Go half's comment is the
    // argument. `EnumerateRunes` rather than indexing, because a C# `char` is
    // a UTF-16 unit and a code point past the BMP is two of them.
    // A SINK A LAW CAN WRITE TO, and the way to read back what it wrote.
    // The Go half's comment is the argument.
    public static System.Text.StringBuilder NewSink() {
        return new System.Text.StringBuilder();
    }

    // A sink's text as the arena `bn-ok` and `bn-load` read. A field that is
    // not an integer answers an EMPTY arena, which makes that a failed law
    // rather than a thrown one.
    public static Cells SinkCells(System.Text.StringBuilder s) {
        Cells c = NewCells();
        foreach (string f in s.ToString().Split(
                     (char[])null, System.StringSplitOptions.RemoveEmptyEntries)) {
            int v;
            if (!int.TryParse(f, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out v)) {
                return NewCells();
            }
            CellsPush(c, v);
        }
        return c;
    }

    // A string as a `Blob` -- UTF-8 BYTES. The Go half's comment is the
    // argument. `GetBytes` and not a cast, because a C# string is UTF-16.
    public static byte[] TextBlob(string s) {
        return System.Text.Encoding.UTF8.GetBytes(s);
    }

    // Runs `f` and fails unless it THROWS. `assert.go`'s comment is the
    // argument: kin has no lambda, so the law writes the CALL and the
    // template wraps it.
    public static int AssertThrows(string name, System.Action f) {
        try {
            f();
        } catch (System.Exception) {
            return 0;
        }
        throw new System.Exception(name + "\n      expected a breach and none came");
    }

    // The other half: a limit that fires when it should not is as wrong as
    // one that does not fire.
    public static int AssertNoThrow(string name, System.Action f) {
        try {
            f();
        } catch (System.Exception e) {
            throw new System.Exception(name + "\n      unexpected breach: " + e.Message);
        }
        return 0;
    }

    // A `Cells` of BYTE VALUES as a `Blob`. `assert.go`'s comment is the
    // argument: a law that asks a module to FIND a name it read out a byte
    // at a time needs the bytes back as the type the lookup takes.
    public static byte[] CellsBlob(Cells c) {
        byte[] b = new byte[CellsLen(c)];
        for (int i = 0; i < b.Length; i++) {
            b[i] = (byte)CellsAt(c, i);
        }
        return b;
    }

    public static Cells TextCells(string s) {
        Cells c = NewCells();
        foreach (System.Text.Rune r in s.EnumerateRunes()) {
            CellsPush(c, r.Value);
        }
        return c;
    }

    // @kin:link:form:font-scan: {:template "Port.FontScan({0}, {1})" :arity 2}
    public static int FontScan(Bytes paths,Bytes stamp) {
        var roots=new System.Collections.Generic.List<string>();
        string ov=System.Environment.GetEnvironmentVariable("NOME_FONT_PATH"),home=System.Environment.GetFolderPath(System.Environment.SpecialFolder.UserProfile);
        if(ov!=null){if(ov.Length>0)roots.AddRange(ov.Split(System.IO.Path.PathSeparator));}
        else if(System.OperatingSystem.IsMacOS())roots.AddRange(new[]{"/System/Library/Fonts","/Library/Fonts",home+"/Library/Fonts"});
        else if(System.OperatingSystem.IsWindows())roots.AddRange(new[]{System.IO.Path.Combine(System.Environment.GetEnvironmentVariable("WINDIR"),"Fonts"),System.IO.Path.Combine(System.Environment.GetEnvironmentVariable("LOCALAPPDATA"),"Microsoft","Windows","Fonts")});
        else roots.AddRange(new[]{"/usr/share/fonts","/usr/local/share/fonts",home+"/.local/share/fonts",home+"/.fonts"});
        var facts=new System.Collections.Generic.List<string>();var files=new System.Collections.Generic.List<string>();
        void Visit(string p){try {var a=System.IO.File.GetAttributes(p);bool dir=(a&System.IO.FileAttributes.Directory)!=0;facts.Add(p+"\0"+System.IO.File.GetLastWriteTimeUtc(p).Ticks.ToString(System.Globalization.CultureInfo.InvariantCulture)+":"+(dir?0:new System.IO.FileInfo(p).Length).ToString(System.Globalization.CultureInfo.InvariantCulture)+"\0");if(dir){if((a&System.IO.FileAttributes.ReparsePoint)==0)foreach(string c in System.IO.Directory.EnumerateFileSystemEntries(p))Visit(c);}else files.Add(p);}catch(System.IO.IOException){}catch(System.UnauthorizedAccessException){}}
        foreach(string r in roots){facts.Add(r+"\0");Visit(r);}
        int Utf8Order(string a,string b)=>System.MemoryExtensions.SequenceCompareTo<byte>(new System.ReadOnlySpan<byte>(System.Text.Encoding.UTF8.GetBytes(a)),new System.ReadOnlySpan<byte>(System.Text.Encoding.UTF8.GetBytes(b)));
        facts.Sort(Utf8Order);files.Sort(Utf8Order);
        foreach(string f in facts)foreach(byte b in System.Text.Encoding.UTF8.GetBytes(f))BytesPush(stamp,b);
        foreach(string f in files){foreach(byte b in System.Text.Encoding.UTF8.GetBytes(f))BytesPush(paths,b);BytesPush(paths,0);}return files.Count;
    }
    // @kin:link:form:font-read: {:template "Port.FontRead({0}, {1}, {2})" :arity 3}
    public static int FontRead(byte[] path,int most,Bytes output){try{using var f=System.IO.File.OpenRead(System.Text.Encoding.UTF8.GetString(path));using var m=new System.IO.MemoryStream();byte[] buffer=new byte[8192];while(m.Length<=most){int n=f.Read(buffer,0,(int)System.Math.Min(buffer.Length,most+1-m.Length));if(n==0)break;m.Write(buffer,0,n);}if(m.Length>most)return 0;foreach(byte b in m.ToArray())BytesPush(output,b);return 1;}catch(System.IO.IOException){return 0;}catch(System.UnauthorizedAccessException){return 0;}}

    // R1 (D1286): A FACE THE RESOLVE STAGE LEFT PENDING was asked for. The Go
    // half's comment is the argument; process-wide, so another document's
    // want can only cost a spurious refill, never a missed one.
    static long faceWants;
    // @kin:link:form:face-pending: {:template "Port.FacePending({0})" :arity 1}
    public static int FacePending(int face) {
        long n = System.Threading.Interlocked.Increment(ref faceWants);
        int slot = face >= 0 && face < FaceWantSlots ? face : FaceWantSlots;
        while (true) {
            long was = System.Threading.Interlocked.Read(ref faceWantAt[slot]);
            if (was >= n || System.Threading.Interlocked.CompareExchange(ref faceWantAt[slot], n, was) == was) break;
        }
        return 0;
    }
    /// <summary>How many times kin has asked for a pending face so far.</summary>
    public static long FaceWants() { return System.Threading.Interlocked.Read(ref faceWants); }
    // FACE WANTS BY INDEX (B21; the Go half's comment): the count at which
    // each face index was last asked for; the last slot is an index past the
    // table, a want of every face. Raised by compare-and-swap, never lowered.
    const int FaceWantSlots = 4096;
    static readonly long[] faceWantAt = new long[FaceWantSlots + 1];
    /// <summary>Whether face index <c>face</c> was asked for after the count was <c>since</c>.</summary>
    internal static bool FaceWantedSince(int face, long since) {
        return System.Threading.Interlocked.Read(ref faceWantAt[FaceWantSlots]) > since
            || (face >= 0 && face < FaceWantSlots && System.Threading.Interlocked.Read(ref faceWantAt[face]) > since);
    }

    // ------------------------------------------------- BG1a: sink and spill (D1623)
    //
    // An emission writes its file to the host's SINK as it goes (`sink-put`,
    // from kin's `pw-flush`) and parks each 64-page window's deflated streams
    // in a SPILL (`spill-put`) until the fonts are written, reading them back
    // in page order (`spill-get`). Both are this thread's for one emission
    // (`InstallEmission`); outside one `SinkPut` answers 0 and `SpillPut` -1,
    // and kin keeps the bytes in its arenas exactly as before.

    /// The spill an emission writes to; the engine adapts its public `ISpill`.
    internal interface ISpillStore {
        void Write(System.ReadOnlySpan<byte> bytes);
        void ReadAt(long at, System.Span<byte> into);
    }

    /// One emission's sink and spill, and, in a windowed render, the render's held pages (D1914).
    internal sealed class Emission {
        internal readonly System.IO.Stream Sink;
        internal readonly ISpillStore Spill;
        internal HeldStore Held;
        internal long Written;
        internal long Spilled;
        internal byte[] Buf = System.Array.Empty<byte>();
        internal Emission(System.IO.Stream sink, ISpillStore spill) { Sink = sink; Spill = spill; }
        internal byte[] BytesOf(Cells c, int from, int n) {
            if (Buf.Length < n) Buf = new byte[System.Math.Max(n, Buf.Length * 2)];
            for (int i = 0; i < n; i++) Buf[i] = (byte) c.V[from + i];
            return Buf;
        }
    }

    [System.ThreadStatic] private static Emission emission;

    /// Installs `e` as this thread's emission and answers the one it replaced.
    internal static Emission InstallEmission(Emission e) {
        var was = emission;
        emission = e;
        return was;
    }

    // @kin:link:form:sink-put: {:template "Port.SinkPut({0})" :arity 1}
    /// Every cell of `out`, a byte each, to the installed sink: 1, or 0 with none.
    public static int SinkPut(Cells output) {
        var e = emission;
        if (e == null || e.Sink == null) return 0;
        var b = e.BytesOf(output, 0, output.N);
        try {
            e.Sink.Write(b, 0, output.N);
        } catch (System.Exception x) when (!(x.Message ?? "").StartsWith("emit-incomplete:", System.StringComparison.Ordinal)) {
            throw new System.InvalidOperationException("sink-failed: the output writer refused the file's bytes after "
                + e.Written + " of them: " + x.Message, x);
        }
        e.Written += output.N;
        return 1;
    }

    // @kin:link:form:spill-put: {:template "Port.SpillPut({0}, {1}, {2})" :arity 3}
    /// `src`'s cells from..from+n appended to the spill: the offset they start at, or -1 with none.
    public static int SpillPut(Cells src, int from, int n) {
        var e = emission;
        if (e == null || e.Spill == null) return -1;
        long at = e.Spilled;
        if (at + n > int.MaxValue)
            throw new System.InvalidOperationException("spill-failed: the spill would pass 2 GiB of deflated page streams");
        var b = e.BytesOf(src, from, n);
        try {
            e.Spill.Write(new System.ReadOnlySpan<byte>(b, 0, n));
        } catch (System.Exception x) {
            throw new System.InvalidOperationException("spill-failed: the spill refused " + n + " bytes: " + x.Message, x);
        }
        e.Spilled += n;
        return (int) at;
    }

    // @kin:link:form:spill-get: {:template "Port.SpillGet({0}, {1}, {2})" :arity 3}
    /// The spill's bytes at..at+n appended to `dst`, a cell each; answers n.
    public static int SpillGet(int at, int n, Cells dst) {
        var e = emission;
        if (e == null || e.Spill == null)
            throw new System.InvalidOperationException("spill-failed: a page stream was spilled and no spill is installed");
        if (e.Buf.Length < n) e.Buf = new byte[System.Math.Max(n, e.Buf.Length * 2)];
        try {
            e.Spill.ReadAt(at, new System.Span<byte>(e.Buf, 0, n));
        } catch (System.Exception x) {
            throw new System.InvalidOperationException("spill-failed: the spill could not read back " + n + " bytes at " + at
                + ": " + x.Message, x);
        }
        for (int i = 0; i < n; i++) CellsPush(dst, e.Buf[i]);
        return n;
    }

    // ------------------------------------- the held pages' store (D1914, D1915)
    //
    // A windowed render that holds its pages for `counter(pages)` (D1902)
    // keeps each page's record, which kin builds (`ep-held-store`), until its
    // last window finishes them: one store a render, on the window loop's
    // state, put on each window's emission. In memory (the default) the
    // records go into pieces of HeldPiece cells that are never moved or
    // copied, so the store grows by its records alone: kin's one arena grew
    // by a quarter a step, the old and the new storage both live at the step,
    // about twice the records at the peak (D1910). NOT LOGIC: no cell
    // changes, only where the records are kept. Given an opener (the
    // embedder's `Config.Spill`, D1915), the records go to one spill it opens
    // for the render at the first record, four little-endian bytes a cell,
    // and only their offsets stay in memory.

    internal const int HeldPiece = 1 << 20;

    /// A render's held pages.
    internal sealed class HeldStore : System.IDisposable {
        private readonly System.Func<ISpillStore> open;
        private ISpillStore spill;
        private readonly System.Collections.Generic.List<int[]> pieces = new System.Collections.Generic.List<int[]>();
        private int fill;
        private long[] at = new long[64];
        private int[] len = new int[64];
        private int count;
        private long end, cells;
        private byte[] buf = System.Array.Empty<byte>();

        /// In memory with `open` null, else on the spill it answers at the first record.
        internal HeldStore(System.Func<ISpillStore> open) { this.open = open; }

        internal long Cells => cells;

        public void Dispose() {
            (spill as System.IDisposable)?.Dispose();
            spill = null;
            pieces.Clear();
        }

        internal int Put(Cells src, int from, int n) {
            if (spill == null && open != null) {
                try { spill = open(); }
                catch (System.Exception x) { throw new System.InvalidOperationException("spill-failed: the held pages' spill could not be opened: " + x.Message, x); }
                if (spill == null) throw new System.InvalidOperationException("spill-failed: the held pages' spill could not be opened: the opener answered null");
            }
            if (count == at.Length) {
                System.Array.Resize(ref at, count * 2);
                System.Array.Resize(ref len, count * 2);
            }
            if (spill != null) {
                if (buf.Length < 4 * n) buf = new byte[4 * n];
                for (int i = 0; i < n; i++) {
                    int v = src.V[from + i];
                    buf[4 * i] = (byte) v; buf[4 * i + 1] = (byte) (v >> 8);
                    buf[4 * i + 2] = (byte) (v >> 16); buf[4 * i + 3] = (byte) (v >> 24);
                }
                try { spill.Write(new System.ReadOnlySpan<byte>(buf, 0, 4 * n)); }
                catch (System.Exception x) { throw new System.InvalidOperationException("spill-failed: the spill refused a held page of " + (4 * n) + " bytes: " + x.Message, x); }
                at[count] = end;
                end += 4L * n;
            } else {
                if (pieces.Count == 0 || pieces[pieces.Count - 1].Length - fill < n) {
                    pieces.Add(new int[System.Math.Max(n, HeldPiece)]);
                    fill = 0;
                }
                int k = pieces.Count - 1;
                System.Array.Copy(src.V, from, pieces[k], fill, n);
                at[count] = ((long) k << 32) | (uint) fill;
                fill += n;
            }
            len[count] = n;
            cells += n;
            return count++;
        }

        internal int Get(int k, Cells dst) {
            if (k < 0 || k >= count) return 0;
            int n = len[k];
            CellsReserve(dst, n);
            if (spill == null) {
                System.Array.Copy(pieces[(int) (at[k] >> 32)], (int) (at[k] & 0xffffffffL), dst.V, dst.N, n);
            } else {
                if (buf.Length < 4 * n) buf = new byte[4 * n];
                try { spill.ReadAt(at[k], new System.Span<byte>(buf, 0, 4 * n)); }
                catch (System.Exception x) {
                    throw new System.InvalidOperationException("spill-failed: the spill could not read back a held page of " + (4 * n)
                        + " bytes at " + at[k] + ": " + x.Message, x);
                }
                for (int i = 0; i < n; i++)
                    dst.V[dst.N + i] = buf[4 * i] | buf[4 * i + 1] << 8 | buf[4 * i + 2] << 16 | buf[4 * i + 3] << 24;
            }
            dst.N += n;
            return n;
        }
    }

    // @kin:link:form:held-put: {:template "Port.HeldPut({0}, {1}, {2})" :arity 3}
    /// `src`'s cells from..from+n kept as the render's next held record: its number, or -1 with no held store.
    public static int HeldPut(Cells src, int from, int n) {
        var e = emission;
        if (e == null || e.Held == null) return -1;
        return e.Held.Put(src, from, n);
    }

    // @kin:link:form:held-get: {:template "Port.HeldGet({0}, {1})" :arity 2}
    /// Held record k's cells appended to `dst`: their count, 0 with no held store or no such record.
    public static int HeldGet(int k, Cells dst) {
        var e = emission;
        if (e == null || e.Held == null) return 0;
        return e.Held.Get(k, dst);
    }

    // ------------------------------------------- a scene's frame chain (VT5)
    //
    // VT-164 (VT-105): one chain of a scene's frames -- the surface and frame ids the
    // next frame is drawn as, and the history the frame before it left, which the next
    // frame redraws from only where the two differ. Installed on the thread for one
    // frame's emission.

    /// One chain of a scene's frames; `Frame` is the id of the next one.
    internal sealed class FrameHistory {
        internal ulong Surface;
        internal ulong Frame;
        internal Cells Cells = new Cells();
        internal FrameHistory(ulong surface) { Surface = surface; }
    }

    [System.ThreadStatic] private static FrameHistory history;

    /// Installs `h` on this thread and answers the one it replaced.
    internal static FrameHistory InstallFrameHistory(FrameHistory h) {
        var was = history;
        history = h;
        return was;
    }

    // @kin:link:form:frame-history-take: {:template "Port.FrameHistoryTake({0}, {1})" :arity 2}
    /// The chain's [surface hi, lo, frame hi, lo] into ids, the previous history moved into before.
    public static int FrameHistoryTake(Cells ids, Cells before) {
        ids.N = 0;
        var h = history;
        if (h == null) return 0;
        CellsPush(ids, (int) (uint) (h.Surface >> 32));
        CellsPush(ids, (int) (uint) h.Surface);
        CellsPush(ids, (int) (uint) (h.Frame >> 32));
        CellsPush(ids, (int) (uint) h.Frame);
        var v = before.V;
        before.V = h.Cells.V; before.N = h.Cells.N;
        h.Cells.V = v; h.Cells.N = 0;
        return 1;
    }

    // @kin:link:form:frame-job-keep: {:template "Port.FrameJobKeep({0}, {1}, {2}, {3}, {4})" :arity 5}
    /// A deferring chain's hand-over of a lowered frame (VT-172); no C# chain defers, so 0.
    public static int FrameJobKeep(Cells head, Cells tape, Cells data, Cells rows, Cells budget) => 0;

    // @kin:link:form:frame-history-keep: {:template "Port.FrameHistoryKeep({0})" :arity 1}
    /// The history a frame left moved into the installed chain.
    public static int FrameHistoryKeep(Cells after) {
        var h = history;
        if (h == null) return 0;
        var v = h.Cells.V;
        h.Cells.V = after.V; h.Cells.N = after.N;
        after.V = v; after.N = 0;
        return 1;
    }
}
