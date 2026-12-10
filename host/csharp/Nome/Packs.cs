// PACK REQUESTS (B15, D1462): emon's pack SDK, mirrored; the Go host's
// `packs.go` has the whole account. Kin (`nome.packreq`) says what a render's
// warnings need, which action a hook's answer comes to, which URLs a fetcher
// may use and whether bytes are the pinned ones; this is the I/O -- the hook,
// the fetcher (HttpClient), the content-addressed cache the `nome` command
// shares, and the callbacks. A config without `Packs`, or one in mode Never
// (`new Packs()`'s), asks nothing and renders as it always did.
namespace Nome;

public sealed class Packs {
    // emon's modes: Never asks no hook and fetches nothing; Cache asks the
    // hook and uses what is present, never the network; Auto fetches.
    public const int Never = 1, Cache = 2, Auto = 3;

    // A hook's answer. Defer (emon's none) leaves the pack missing for this
    // render; Decline refuses it.
    public sealed class PackDecision {
        public const int DeferAction = 0, FetchAction = 1, ProvideAction = 2, DeclineAction = 3;
        public readonly int Action;
        public readonly byte[] Data;
        // D1488: what Provide gave instead of bytes, or null.
        public readonly System.IO.Stream Source;
        private PackDecision(int action, byte[] data, System.IO.Stream source = null) { Action = action; Data = data; Source = source; }
        public static PackDecision Defer() => new(DeferAction, null);
        public static PackDecision Fetch() => new(FetchAction, null);
        public static PackDecision Provide(byte[] data) => new(ProvideAction, data);
        // D1488: provides a Stream instead of bytes -- .NET's blob with a size
        // and reads by offset when it can seek (its Length is checked against
        // the most a pack's file may be, kin's `pq-source-max`, before a byte
        // is read), else read to that cap. nome reads it whole -- the profile
        // as its publisher serves it (.icc, .icm) or a ZIP holding it (kin's
        // `pq-unpack` finds the entry) -- and disposes of it.
        public static PackDecision Provide(System.IO.Stream source) => new(ProvideAction, null, source);
        public static PackDecision Decline() => new(DeclineAction, null);
    }

    // One resource a render needs (kin's request line). Redistributable
    // false: copyleft-only, nome never ships it; the user's choice.
    public sealed class PackRequest {
        public readonly string Reason, Want, Kind, Pack, Tag, Format, Sha256, Licence, Version, Fallback;
        public readonly long Bytes;
        public readonly bool Redistributable;
        public readonly System.Collections.Generic.IReadOnlyList<string> Urls;
        internal PackRequest(string[] f) {
            Reason = f[0]; Want = f[1]; Kind = f[2]; Pack = f[3]; Tag = f[4]; Format = f[5];
            Bytes = long.Parse(f[6], System.Globalization.CultureInfo.InvariantCulture);
            Sha256 = f[7].ToLowerInvariant(); Licence = f[8]; Redistributable = f[9] == "ship"; Version = f[10];
            Urls = f[11].Split(' ', System.StringSplitOptions.RemoveEmptyEntries);
            Fallback = f[12];
        }
    }

    // emon's states plus Declined.
    public const int Missing = 0, Queued = 1, Downloading = 2, Verifying = 3, Ready = 4, Failed = 5, Declined = 6;
    static readonly string[] StateNames = { "missing", "queued", "downloading", "verifying", "ready", "failed", "declined" };
    public static string StateName(int state) => StateNames[state];

    // One status change; Source, on Ready: memory, cache, provided or download.
    public sealed record PackStatus(string Pack, int State, long Done, long Total, string Mirror, string Reason, string Source);

    // emon's download events.
    public const int Start = 1, Progress = 2, Done = 3, Fail = 4, Cancelled = 5;
    public sealed record PackEvent(int Kind, string Pack, long Done, long Total, string Mirror, string Message);

    // One URL's bytes, at most `max`, calling `progress` as they arrive (true
    // from it cancels: throw OperationCanceledException).
    public delegate byte[] PackFetcher(string url, long max, System.Func<long, bool> progress);

    int mode = Never;
    System.Func<PackRequest, PackDecision> hook;
    PackFetcher fetcher;
    string cacheDir = DefaultCacheDir();
    string mirrors = "";
    bool replace;
    byte[] catalogue;
    System.Func<PackEvent, bool> onEvent;
    System.Action<PackStatus> onStatus;
    readonly System.Collections.Generic.List<string> notes = new();
    readonly System.Collections.Generic.Dictionary<string, byte[]> memory = new();
    readonly object gate = new();
    bool required;
    long cacheLimit;

    // Mode Never, the default cache directory, no fetcher.
    public Packs() { }

    // The turnkey set: Auto, HttpFetcher and the default cache.
    public static Packs Defaults() => new Packs().Mode(Auto).Fetcher(HttpFetcher());

    public Packs Mode(int m) { mode = m; return this; }
    public int Mode() => mode;
    // D1473: a request that ends without its bytes fails the render (an
    // exception, `pack-required: NOTE | NOTE`) instead of falling back. Off by
    // default. In mode Never a required Packs asks nothing and fails any
    // render that needs a pack.
    public Packs Required(bool on) { required = on; return this; }
    public bool Required() => required;
    // The hook, asked for every request that is not present (unless Never). One that throws declines.
    public Packs OnPackNeeded(System.Func<PackRequest, PackDecision> f) { hook = f; return this; }
    public Packs Fetcher(PackFetcher f) { fetcher = f; return this; }
    // The cache root (null: none); files at ROOT/resources/sha256/HEX, each with
    // its memo at ROOT/resources/memo/HEX (D1478): the size and modification
    // time it had when last hashed, so a file whose size and time are unchanged
    // is used without hashing it again.
    public Packs CacheDir(string dir) { cacheDir = dir; return this; }
    // D1478: caps the cache at `bytes`; after a file is written the least
    // recently used others are deleted until it fits. 0, the default, is no cap.
    public Packs CacheLimit(long bytes) { cacheLimit = bytes; return this; }
    public long CacheLimit() => cacheLimit;
    // The app's mirrors, after the catalogue's URLs or (replace) instead of
    // them: a base (BASE/sha256/HEX) or a template with {sha}, {id}, {name}.
    public Packs Mirrors(System.Collections.Generic.IEnumerable<string> list, bool replace) {
        mirrors = string.Join("\n", list); this.replace = replace; return this;
    }
    // A replacement catalogue in release/resources.tsv's format (null: nome's).
    public Packs Catalogue(byte[] tsv) { catalogue = tsv; return this; }
    public Packs OnPackEvent(System.Func<PackEvent, bool> f) { onEvent = f; return this; }
    public Packs OnPackStatus(System.Action<PackStatus> f) { onStatus = f; return this; }

    string Report(int json) {
        lock (gate) {
            var b = Nome.Port.NewBytes();
            Nome.Packreq.PqStatusReport(table, json, b);
            return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b));
        }
    }

    // D1483: one line over every pack this Packs has answered, by its last status:
    // `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0 unanswered`.
    public string Summary() => Report(0);

    // D1483: a JSON snapshot of the same table: the counts and, in order of first sight,
    // each pack's state name, source, bytes done and total, mirror and reason.
    public string StatusJson() => Report(1);

    // Drains the diagnostics: `pack-WHAT:ID[: DETAIL]; fallback: ...`.
    public System.Collections.Generic.List<string> TakeNotes() {
        lock (gate) { var n = new System.Collections.Generic.List<string>(notes); notes.Clear(); return n; }
    }

    // The `nome` command's cache root: NOME_CACHE_DIR, else an absolute
    // $XDG_CACHE_HOME/nome, else ~/Library/Caches/nome on macOS,
    // %LOCALAPPDATA%\nome\cache on Windows, ~/.cache/nome.
    public static string DefaultCacheDir() {
        var d = System.Environment.GetEnvironmentVariable("NOME_CACHE_DIR");
        if (!string.IsNullOrEmpty(d)) return d;
        var x = System.Environment.GetEnvironmentVariable("XDG_CACHE_HOME");
        if (!string.IsNullOrEmpty(x) && System.IO.Path.IsPathRooted(x)) return System.IO.Path.Combine(x, "nome");
        if (System.OperatingSystem.IsWindows()) {
            var l = System.Environment.GetEnvironmentVariable("LOCALAPPDATA");
            return string.IsNullOrEmpty(l) ? null : System.IO.Path.Combine(l, "nome", "cache");
        }
        var home = System.Environment.GetEnvironmentVariable("HOME");
        if (string.IsNullOrEmpty(home)) return null;
        return System.OperatingSystem.IsMacOS() ? System.IO.Path.Combine(home, "Library", "Caches", "nome")
                                                : System.IO.Path.Combine(home, ".cache", "nome");
    }

    static byte[] builtin;

    // The pinned catalogue (release/resources.tsv without its comments).
    public static byte[] BuiltinCatalogue() {
        lock (StateNames) {
            if (builtin == null) {
                var b = Nome.Port.NewBytes();
                Nome.Packreq.PqBuiltin(b);
                builtin = (byte[]) Nome.Port.BytesBlob(b).Clone();
            }
            return builtin;
        }
    }

    static byte[] U(string s) => System.Text.Encoding.UTF8.GetBytes(s);
    static readonly string[] FontPacks = { "arabic", "hebrew", "devanagari", "bengali", "thai", "cjk-jp", "cjk-kr", "cjk-sc", "cjk-tc" };

    byte[] Cat() => catalogue ?? BuiltinCatalogue();

    // What `proj` needs that `cfg` has not registered: dictionaries, word
    // lists and font packs from its warnings, and (D1488) the press profile a
    // job that converts to CMYK needs when the config has no output intent.
    public System.Collections.Generic.List<PackRequest> Requests(Engine.Config cfg, Projection proj) {
        var reqs = new System.Collections.Generic.List<PackRequest>();
        var press = new System.Collections.Generic.List<PackRequest>();
        var pb = Nome.Port.NewBytes();
        var job = Nome.Port.NewCells();
        Nome.Port.CellsAppend(job, cfg.Job, 0, Nome.Port.CellsLen(cfg.Job));
        Nome.Packreq.PqPressRequests(job, Cat(), U(mirrors), replace ? 1 : 0, pb);
        foreach (var line in System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(pb)).Split('\n')) {
            var f = line.Split('\t');
            if (f.Length == 13) press.Add(new PackRequest(f));
        }
        if (proj.MissingHyphenationText.Length == 0 && proj.MissingSegmentationText.Length == 0 && proj.MissingWants.Length == 0) return press;
        var have = new System.Text.StringBuilder();
        foreach (var name in FontPacks)
            if (cfg.FontPackBytes.ContainsKey(Nome.Bundledfonts.BfPackId(U(name)))) have.Append("font/").Append(name).Append('\n');
        var b = Nome.Port.NewBytes();
        Nome.Packreq.PqRequests(U(proj.MissingHyphenationText), U(proj.MissingSegmentationText), U(proj.MissingWants),
            U(have.ToString()), catalogue ?? BuiltinCatalogue(), U(mirrors), replace ? 1 : 0, b);
        foreach (var line in System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b)).Split('\n')) {
            var f = line.Split('\t');
            if (f.Length == 13) reqs.Add(new PackRequest(f));
        }
        reqs.AddRange(press);
        return reqs;
    }

    // D1488: what a fetcher or hook gave, as the pack's bytes -- the file
    // itself, or the entry of a ZIP holding it (kin's `pq-unpack`) -- every
    // byte checked against the pins; `why` says why not.
    byte[] Unpack(PackRequest r, byte[] data, string url, out string why) {
        var b = Nome.Port.NewBytes();
        int code = Nome.Packreq.PqUnpack(data, Cat(), U(r.Pack), U(url), (int) r.Bytes, U(r.Sha256), b);
        why = null;
        if (code == 0) {
            var o = Nome.Port.BytesBlob(b);
            return o.Length > 0 ? (byte[])o.Clone() : data;
        }
        if (code == 1) why = "size mismatch: expected " + r.Bytes + " bytes, got " + data.Length;
        else if (code == 2) why = "SHA-256 mismatch";
        else {
            var w = Nome.Port.NewBytes();
            Nome.Packreq.PqUnpackWhy(code, 0, w);
            why = System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(w));
        }
        return null;
    }

    // D1488: a hook's Stream, read whole -- a seekable one refused, before a
    // byte is read, when longer than kin's `pq-source-max`; another read to
    // one byte past it.
    byte[] ReadSource(PackRequest r, System.IO.Stream s, out string why) {
        int max = Nome.Packreq.PqSourceMax(Cat(), U(r.Pack), (int) r.Bytes);
        why = null;
        try {
            using (s) {
                if (s.CanSeek && s.Length - s.Position > max) {
                    var w = Nome.Port.NewBytes();
                    Nome.Packreq.PqUnpackWhy(-1, max, w);
                    why = System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(w));
                    return null;
                }
                var ms = new System.IO.MemoryStream();
                var buf = new byte[1 << 16];
                int k;
                while ((k = s.Read(buf, 0, buf.Length)) > 0) {
                    ms.Write(buf, 0, k);
                    if (ms.Length > max) {
                        var w = Nome.Port.NewBytes();
                        Nome.Packreq.PqUnpackWhy(-1, max, w);
                        why = System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(w));
                        return null;
                    }
                }
                return ms.ToArray();
            }
        } catch (System.IO.IOException e) {
            why = "the source: " + e.Message;
            return null;
        }
    }

    // Answers what `proj` needs and registers each pack it obtains on `cfg`;
    // answers how many. A request that ends without bytes leaves a note.
    public int Answer(Engine.Config cfg, Projection proj) => NomeException.Guard(() => AnswerUnguarded(cfg, proj));
    private int AnswerUnguarded(Engine.Config cfg, Projection proj) {
        if (mode == Never && !required) return 0;
        lock (gate) {
            int n = 0, before = notes.Count;
            foreach (var r in Requests(cfg, proj)) {
                if (mode == Never) { Note(Nome.Packreq.PqNoteUnavailable(), r, "the mode is never"); continue; }
                var data = Obtain(r);
                if (data == null) continue;
                try {
                    switch (r.Kind) {
                        case "hyphenation": cfg.Hyphenation(r.Tag, r.Format, data); break;
                        case "segmentation": cfg.Segmentation(r.Tag, r.Format, data); break;
                        case "font": cfg.FontPack(r.Tag, data); break;
                        // D1488: the press profile, as the output intent with its
                        // registered condition and description (`jb-intent-pack`).
                        case "icc": Nome.Pdfjob.JbIntentPack(cfg.Job, data, U(r.Tag), U(r.Version)); break;
                        default: throw new System.ArgumentException("a " + r.Kind + " cannot be registered");
                    }
                    n++;
                } catch (System.ArgumentException e) {
                    Status(r, Failed, 0, "", e.Message, "");
                    Note(Nome.Packreq.PqNoteRegisterFailed(), r, e.Message);
                }
            }
            if (required && notes.Count > before) {
                var b = Nome.Port.NewBytes();
                Nome.Packreq.PqRequired(U(string.Join("\n", notes.GetRange(before, notes.Count - before))), b);
                throw new System.Exception(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b)));
            }
            return n;
        }
    }

    byte[] table = System.Array.Empty<byte>();

    void Status(PackRequest r, int state, long done, string mirror, string reason, string source) {
        // D1483: kin's table keeps the last status of each pack.
        lock (gate) {
            var b = Nome.Port.NewBytes();
            Nome.Packreq.PqStatusRecord(table, U(r.Pack), state, done, r.Bytes, U(mirror), U(reason), U(source), b);
            table = (byte[])Nome.Port.BytesBlob(b).Clone();
        }
        onStatus?.Invoke(new PackStatus(r.Pack, state, done, r.Bytes, mirror, reason, source));
    }

    bool Event(PackRequest r, int kind, long done, string mirror, string message) =>
        onEvent != null && onEvent(new PackEvent(kind, r.Pack, done, r.Bytes, mirror, message));

    void Note(int what, PackRequest r, string detail) {
        var b = Nome.Port.NewBytes();
        Nome.Packreq.PqNote(what, U(r.Pack), U(detail), U(r.Fallback), b);
        notes.Add(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b)));
    }

    static string Verify(byte[] data, PackRequest r) {
        int v = Nome.Packreq.PqVerify(data, (int) r.Bytes, U(r.Sha256));
        if (v == 0) return null;
        if (v == 1) return "size mismatch: expected " + r.Bytes + " bytes, got " + data.Length;
        return "SHA-256 mismatch";
    }

    string CachePath(string sha) =>
        cacheDir == null || sha.Length != 64 ? null : System.IO.Path.Combine(cacheDir, "resources", "sha256", sha);

    string MemoPath(string sha) =>
        cacheDir == null || sha.Length != 64 ? null : System.IO.Path.Combine(cacheDir, "resources", "memo", sha);

    // A file's size and modification time in microseconds, or null.
    static long[] Stamp(string path) {
        try {
            var f = new System.IO.FileInfo(path);
            if (!f.Exists) return null;
            return new[] { f.Length, (f.LastWriteTimeUtc - System.DateTime.UnixEpoch).Ticks / 10 };
        } catch (System.Exception) { return null; }
    }

    // Records the cached file's size and time (kin's pq-memo); rewritten on
    // every use, so the memo's own time is the file's last use.
    void MemoWrite(string sha) {
        var path = CachePath(sha);
        var s = path == null ? null : Stamp(path);
        if (s == null) return;
        var memo = MemoPath(sha);
        var output = Nome.Port.NewBytes();
        Nome.Packreq.PqMemo(s[0], s[1], output);
        try {
            System.IO.Directory.CreateDirectory(System.IO.Path.GetDirectoryName(memo));
            System.IO.File.WriteAllBytes(memo, Nome.Port.BytesBlob(output));
        } catch (System.Exception) { }
    }

    // D1478: a file its memo vouches for (pq-memo-trusted) is not hashed
    // again; any other is, and one that fails is removed.
    byte[] CacheRead(PackRequest r) {
        var path = CachePath(r.Sha256);
        if (path == null || !System.IO.File.Exists(path)) return null;
        var s = Stamp(path);
        if (s == null) return null;
        try {
            var memo = MemoPath(r.Sha256);
            if (System.IO.File.Exists(memo)
                && Nome.Packreq.PqMemoTrusted(System.IO.File.ReadAllBytes(memo), s[0], s[1], (int) r.Bytes) == 1) {
                var t = System.IO.File.ReadAllBytes(path);
                if (t.Length == r.Bytes) { MemoWrite(r.Sha256); return t; }
            }
        } catch (System.Exception) { }
        byte[] b;
        try { b = System.IO.File.ReadAllBytes(path); } catch (System.Exception) { return null; }
        Status(r, Verifying, b.Length, "", "", "cache");
        if (Verify(b, r) != null) {
            try { System.IO.File.Delete(path); System.IO.File.Delete(MemoPath(r.Sha256)); } catch (System.Exception) { }
            return null;
        }
        MemoWrite(r.Sha256);
        return b;
    }

    // D1478: keeps the cache under CacheLimit: kin (pq-evict) names the least
    // recently used files -- a use is the memo's time, else the file's own --
    // and never `keep`, the file just written.
    void Evict(string keep) {
        if (cacheLimit <= 0 || cacheDir == null) return;
        var listing = new System.Text.StringBuilder();
        try {
            foreach (var f in System.IO.Directory.GetFiles(System.IO.Path.Combine(cacheDir, "resources", "sha256"))) {
                var name = System.IO.Path.GetFileName(f);
                if (name.Length != 64) continue;
                var s = Stamp(f);
                if (s == null) continue;
                var m = Stamp(MemoPath(name));
                listing.Append((m != null ? m[1] : s[1]).ToString(System.Globalization.CultureInfo.InvariantCulture)).Append(' ')
                    .Append(s[0].ToString(System.Globalization.CultureInfo.InvariantCulture)).Append(' ').Append(name).Append('\n');
            }
        } catch (System.Exception) { return; }
        var output = Nome.Port.NewBytes();
        Nome.Packreq.PqEvict(U(listing.ToString()), cacheLimit, U(keep), output);
        foreach (var sha in System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(output)).Split('\n')) {
            if (sha.Length == 0) continue;
            try { System.IO.File.Delete(CachePath(sha)); System.IO.File.Delete(MemoPath(sha)); } catch (System.Exception) { }
        }
    }

    static long next;

    void CacheWrite(PackRequest r, byte[] b) {
        var dst = CachePath(r.Sha256);
        if (dst == null) return;
        var tmp = System.IO.Path.Combine(cacheDir, "resources", "tmp");
        var part = System.IO.Path.Combine(tmp, System.Environment.ProcessId + "-" + System.DateTime.UtcNow.Ticks + "-"
            + System.Threading.Interlocked.Increment(ref next) + ".part");
        try {
            System.IO.Directory.CreateDirectory(tmp);
            System.IO.Directory.CreateDirectory(System.IO.Path.GetDirectoryName(dst));
            System.IO.File.WriteAllBytes(part, b);
            System.IO.File.Move(part, dst, true);
        } catch (System.Exception) {
            try { System.IO.File.Delete(part); } catch (System.Exception) { }
            return;
        }
        MemoWrite(r.Sha256);
        Evict(r.Sha256);
    }

    byte[] Keep(PackRequest r, byte[] data, string source) {
        var b = (byte[]) data.Clone();
        memory[r.Sha256] = b;
        CacheWrite(r, b);
        Status(r, Ready, r.Bytes, "", "", source);
        return b;
    }

    // One request's bytes, verified, or null.
    byte[] Obtain(PackRequest r) {
        if (memory.TryGetValue(r.Sha256, out var m)) { Status(r, Ready, r.Bytes, "", "", "memory"); return m; }
        var c = CacheRead(r);
        if (c != null) { memory[r.Sha256] = c; Status(r, Ready, r.Bytes, "", "", "cache"); return c; }
        int answer = PackDecision.DeferAction, hooked = 0;
        byte[] provided = null;
        System.IO.Stream source = null;
        if (mode != Never && hook != null) {
            hooked = 1;
            try {
                var d = hook(r);
                answer = d?.Action ?? PackDecision.DeferAction;
                provided = d?.Data;
                source = d?.Source;
            } catch (System.Exception) {
                answer = PackDecision.DeclineAction;
            }
        }
        int go = Nome.Packreq.PqAction(0, mode, hooked, answer, fetcher != null ? 1 : 0);
        if (go == Nome.Packreq.PqGoDeclined()) {
            Status(r, Declined, 0, "", "", "");
            Note(Nome.Packreq.PqNoteDeclined(), r, "");
        } else if (go == Nome.Packreq.PqGoUnavailable()) {
            var why = mode != Auto ? "the network is not used in this mode" : "no fetcher";
            Status(r, Failed, 0, "", why, "");
            Note(Nome.Packreq.PqNoteUnavailable(), r, why);
        } else if (go == Nome.Packreq.PqGoInstall()) {
            Status(r, Verifying, 0, "", "", "");
            string why = null;
            var p = provided ?? (source != null ? ReadSource(r, source, out why) : System.Array.Empty<byte>());
            if (why == null) p = Unpack(r, p, "", out why);
            if (why != null) {
                Status(r, Failed, 0, "", why, "");
                Note(Nome.Packreq.PqNoteProvideFailed(), r, why);
                return null;
            }
            return Keep(r, p, "provided");
        } else if (go == Nome.Packreq.PqGoFetch()) {
            return Download(r);
        } else {
            Status(r, Missing, 0, "", "", "");
            Note(Nome.Packreq.PqNoteDeferred(), r, "");
        }
        return null;
    }

    byte[] Download(PackRequest r) {
        Status(r, Queued, 0, "", "", "");
        int what = Nome.Packreq.PqNoteFetchFailed();
        var why = "no URL a fetcher may use";
        foreach (var url in r.Urls) {
            if (Nome.Packreq.PqUrlOk(U(url)) != 1) continue;
            Status(r, Downloading, 0, url, "", "");
            if (Event(r, Start, 0, url, "")) return CancelledAt(r, url);
            byte[] data;
            try {
                long max = Nome.Packreq.PqUrlMax(Cat(), U(r.Pack), U(url), (int) r.Bytes);
                data = fetcher(url, max, done => Event(r, Progress, done, url, ""));
            } catch (System.OperationCanceledException) {
                return CancelledAt(r, url);
            } catch (System.Exception e) {
                what = Nome.Packreq.PqNoteFetchFailed();
                why = url + ": " + e.Message;
                Event(r, Fail, 0, url, why);
                continue;
            }
            Status(r, Verifying, data.Length, url, "", "");
            data = Unpack(r, data, url, out var v);
            if (v != null) {
                what = Nome.Packreq.PqNoteHashMismatch();
                why = url + ": " + v;
                Event(r, Fail, 0, url, why);
                continue;
            }
            Event(r, Done, r.Bytes, url, "");
            return Keep(r, data, "download");
        }
        Status(r, Failed, 0, "", why, "");
        Note(what, r, why);
        return null;
    }

    byte[] CancelledAt(PackRequest r, string url) {
        Event(r, Cancelled, 0, url, "");
        Status(r, Failed, 0, url, "cancelled", "");
        Note(Nome.Packreq.PqNoteCancelled(), r, "");
        return null;
    }

    // The default fetcher: a GET of a URL kin allows (HTTPS, or HTTP to a
    // loopback host), no redirect followed, connecting within 20 s, read in
    // 64 KiB chunks, refused past `max` bytes, anything but 200 an error.
    public static PackFetcher HttpFetcher() {
        var client = new System.Net.Http.HttpClient(new System.Net.Http.SocketsHttpHandler {
            AllowAutoRedirect = false, UseProxy = false, ConnectTimeout = System.TimeSpan.FromSeconds(20),
        }) { Timeout = System.Threading.Timeout.InfiniteTimeSpan };
        return (url, max, progress) => {
            if (Nome.Packreq.PqUrlOk(U(url)) != 1) throw new System.IO.IOException("not an https:// URL or a loopback http:// one");
            using var resp = client.Send(new System.Net.Http.HttpRequestMessage(System.Net.Http.HttpMethod.Get, url),
                System.Net.Http.HttpCompletionOption.ResponseHeadersRead);
            if ((int) resp.StatusCode != 200) throw new System.IO.IOException("HTTP " + (int) resp.StatusCode);
            using var input = resp.Content.ReadAsStream();
            var output = new System.IO.MemoryStream();
            var buf = new byte[64 << 10];
            for (int n; (n = input.Read(buf, 0, buf.Length)) > 0; ) {
                output.Write(buf, 0, n);
                if (output.Length > max) throw new System.IO.IOException("more than the " + max + " bytes pinned");
                if (progress != null && progress(output.Length)) throw new System.OperationCanceledException();
            }
            return output.ToArray();
        };
    }
}
