package nome;

/**
 * PACK REQUESTS (B15, D1462): emon's pack SDK, mirrored; the Go host's
 * {@code packs.go} has the whole account. Kin ({@code nome.packreq}) says what
 * a render's warnings need, which action a hook's answer comes to, which URLs
 * a fetcher may use and whether bytes are the pinned ones; this is the I/O --
 * the hook, the fetcher ({@link java.net.http.HttpClient}), the
 * content-addressed cache the {@code nome} command shares, and the callbacks.
 * A config without {@code packs}, or one in mode {@link #NEVER} ({@code new
 * Packs()}'s), asks nothing and renders as it always did.
 */
public final class Packs {
    /** emon's modes: NEVER asks no hook and fetches nothing; CACHE asks the
     *  hook and uses what is present, never the network; AUTO fetches. */
    public static final int NEVER = 1, CACHE = 2, AUTO = 3;

    /** A hook's answer. DEFER (emon's none) leaves the pack missing for this
     *  render; DECLINE refuses it. */
    public static final class PackDecision {
        public static final int DEFER = 0, FETCH = 1, PROVIDE = 2, DECLINE = 3;
        public final int action;
        public final byte[] data;
        /** D1488: what PROVIDE gave instead of bytes, or null. */
        public final PackSource source;
        private PackDecision(int action, byte[] data, PackSource source) { this.action = action; this.data = data; this.source = source; }
        public static PackDecision defer() { return new PackDecision(DEFER, null, null); }
        public static PackDecision fetch() { return new PackDecision(FETCH, null, null); }
        public static PackDecision provide(byte[] data) { return new PackDecision(PROVIDE, data, null); }
        /** D1488: provides a {@link PackSource} instead of bytes. */
        public static PackDecision provide(PackSource source) { return new PackDecision(PROVIDE, null, source); }
        public static PackDecision decline() { return new PackDecision(DECLINE, null, null); }
    }

    /** D1488: what a hook may provide instead of bytes -- a size and reads by
     *  offset, so nome needs no path and no file handle. nome checks
     *  {@link #size} against the most a pack's file may be (kin's
     *  {@code pq-source-max}: the pinned sizes, or NOME_LIMIT_RESOURCE) before
     *  reading a byte, then reads it whole: the profile as its publisher serves
     *  it ({@code .icc}, {@code .icm}) or a ZIP holding it (kin's
     *  {@code pq-unpack} finds the entry; every byte used passes the pins). */
    public interface PackSource {
        long size() throws java.io.IOException;
        /** Up to {@code len} bytes from {@code offset} into {@code buf} at
         *  {@code off}; how many it read, or -1 at the end. */
        int read(long offset, byte[] buf, int off, int len) throws java.io.IOException;

        static PackSource of(byte[] bytes) {
            return new PackSource() {
                public long size() { return bytes.length; }
                public int read(long offset, byte[] buf, int off, int len) {
                    if (offset >= bytes.length) return -1;
                    int n = (int) Math.min(len, bytes.length - offset);
                    System.arraycopy(bytes, (int) offset, buf, off, n);
                    return n;
                }
            };
        }

        static PackSource of(java.nio.channels.SeekableByteChannel ch) {
            return new PackSource() {
                public long size() throws java.io.IOException { return ch.size(); }
                public int read(long offset, byte[] buf, int off, int len) throws java.io.IOException {
                    synchronized (ch) { ch.position(offset); return ch.read(java.nio.ByteBuffer.wrap(buf, off, len)); }
                }
            };
        }
    }

    /** One resource a render needs (kin's request line). {@code redistributable}
     *  false: copyleft-only, nome never ships it; the user's choice. */
    public static final class PackRequest {
        public final String reason, want, kind, pack, tag, format, sha256, licence, version, fallback;
        public final long bytes;
        public final boolean redistributable;
        public final java.util.List<String> urls;
        PackRequest(String[] f) {
            reason = f[0]; want = f[1]; kind = f[2]; pack = f[3]; tag = f[4]; format = f[5];
            bytes = Long.parseLong(f[6]); sha256 = f[7].toLowerCase(java.util.Locale.ROOT); licence = f[8];
            redistributable = f[9].equals("ship"); version = f[10];
            java.util.List<String> u = new java.util.ArrayList<>();
            for (String s : f[11].split(" ")) if (!s.isEmpty()) u.add(s);
            urls = java.util.Collections.unmodifiableList(u);
            fallback = f[12];
        }
    }

    /** emon's states plus DECLINED. */
    public static final int MISSING = 0, QUEUED = 1, DOWNLOADING = 2, VERIFYING = 3, READY = 4, FAILED = 5, DECLINED = 6;
    static final String[] STATE_NAMES = {"missing", "queued", "downloading", "verifying", "ready", "failed", "declined"};
    public static String stateName(int state) { return STATE_NAMES[state]; }

    /** One status change; {@code source}, on READY: memory, cache, provided or download. */
    public static final class PackStatus {
        public final String pack, mirror, reason, source;
        public final int state;
        public final long done, total;
        PackStatus(String pack, int state, long done, long total, String mirror, String reason, String source) {
            this.pack = pack; this.state = state; this.done = done; this.total = total;
            this.mirror = mirror; this.reason = reason; this.source = source;
        }
    }

    /** emon's download events. */
    public static final int START = 1, PROGRESS = 2, DONE = 3, FAIL = 4, CANCELLED = 5;

    public static final class PackEvent {
        public final int kind;
        public final String pack, mirror, message;
        public final long done, total;
        PackEvent(int kind, String pack, long done, long total, String mirror, String message) {
            this.kind = kind; this.pack = pack; this.done = done; this.total = total; this.mirror = mirror; this.message = message;
        }
    }

    /** One URL's bytes, at most {@code max}, calling {@code progress} as they
     *  arrive (true from it cancels: throw {@link Cancelled}). */
    public interface Fetcher {
        byte[] fetch(String url, long max, java.util.function.LongPredicate progress) throws Exception;
    }

    /** What a fetcher throws when {@code progress} asked it to stop. */
    public static final class Cancelled extends Exception {
        public Cancelled() { super("cancelled"); }
    }

    private int mode = NEVER;
    private java.util.function.Function<PackRequest, PackDecision> hook;
    private Fetcher fetcher;
    private java.nio.file.Path cacheDir = defaultCacheDir();
    private String mirrors = "";
    private boolean replace;
    private byte[] catalogue;
    private java.util.function.Predicate<PackEvent> onEvent;
    private java.util.function.Consumer<PackStatus> onStatus;
    private final java.util.List<String> notes = new java.util.ArrayList<>();
    private final java.util.Map<String, byte[]> memory = new java.util.HashMap<>();
    private boolean required;
    private long cacheLimit;

    /** Mode NEVER, the default cache directory, no fetcher. */
    public Packs() { }

    /** The turnkey set: AUTO, {@link #httpFetcher} and the default cache. */
    public static Packs defaults() { return new Packs().mode(AUTO).fetcher(httpFetcher()); }

    public Packs mode(int m) { this.mode = m; return this; }
    public int mode() { return mode; }
    /** D1473: a request that ends without its bytes fails the render (a
     *  RuntimeException, {@code pack-required: NOTE | NOTE}) instead of falling
     *  back. Off by default. In mode NEVER a required Packs asks nothing and
     *  fails any render that needs a pack. */
    public Packs required(boolean on) { this.required = on; return this; }
    public boolean required() { return required; }
    /** The hook, asked for every request that is not present (unless NEVER). One that throws declines. */
    public Packs onPackNeeded(java.util.function.Function<PackRequest, PackDecision> f) { this.hook = f; return this; }
    public Packs fetcher(Fetcher f) { this.fetcher = f; return this; }
    /** The cache root (null: none); files at ROOT/resources/sha256/HEX, each
     *  with its memo at ROOT/resources/memo/HEX (D1478): the size and
     *  modification time it had when last hashed, so a file whose size and
     *  time are unchanged is used without hashing it again. */
    public Packs cacheDir(java.nio.file.Path dir) { this.cacheDir = dir; return this; }
    /** D1478: caps the cache at {@code bytes}; after a file is written the
     *  least recently used others are deleted until it fits. 0, the default,
     *  is no cap. */
    public Packs cacheLimit(long bytes) { this.cacheLimit = bytes; return this; }
    public long cacheLimit() { return cacheLimit; }
    /** The app's mirrors, after the catalogue's URLs or (replace) instead of
     *  them: a base (BASE/sha256/HEX) or a template with {sha}, {id}, {name}. */
    public Packs mirrors(java.util.List<String> list, boolean replace) { this.mirrors = String.join("\n", list); this.replace = replace; return this; }
    /** A replacement catalogue in release/resources.tsv's format (null: nome's). */
    public Packs catalogue(byte[] tsv) { this.catalogue = tsv; return this; }
    public Packs onPackEvent(java.util.function.Predicate<PackEvent> f) { this.onEvent = f; return this; }
    public Packs onPackStatus(java.util.function.Consumer<PackStatus> f) { this.onStatus = f; return this; }

    private synchronized String report(int json) {
        nome.Port.Bytes b = nome.Port.newBytes();
        nome.Packreq.pqStatusReport(table, json, b);
        return new String(nome.Port.bytesBlob(b), UTF8);
    }

    /** D1483: one line over every pack this Packs has answered, by its last status:
     *  {@code packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0 unanswered}. */
    public String summary() { return report(0); }

    /** D1483: a JSON snapshot of the same table: the counts and, in order of first sight, each
     *  pack's state name, source, bytes done and total, mirror and reason. */
    public String statusJson() { return report(1); }

    /** Drains the diagnostics: {@code pack-WHAT:ID[: DETAIL]; fallback: ...}. */
    public synchronized java.util.List<String> takeNotes() {
        java.util.List<String> n = new java.util.ArrayList<>(notes);
        notes.clear();
        return n;
    }

    /** The {@code nome} command's cache root: NOME_CACHE_DIR, else an absolute
     *  $XDG_CACHE_HOME/nome, else ~/Library/Caches/nome on macOS,
     *  %LOCALAPPDATA%\nome\cache on Windows, ~/.cache/nome. */
    public static java.nio.file.Path defaultCacheDir() {
        String d = System.getenv("NOME_CACHE_DIR");
        if (d != null && !d.isEmpty()) return java.nio.file.Path.of(d);
        String x = System.getenv("XDG_CACHE_HOME");
        if (x != null && !x.isEmpty() && java.nio.file.Path.of(x).isAbsolute()) return java.nio.file.Path.of(x, "nome");
        String os = System.getProperty("os.name", "").toLowerCase(java.util.Locale.ROOT);
        if (os.contains("win")) {
            String l = System.getenv("LOCALAPPDATA");
            return l == null || l.isEmpty() ? null : java.nio.file.Path.of(l, "nome", "cache");
        }
        String home = System.getProperty("user.home");
        if (home == null || home.isEmpty()) return null;
        return os.contains("mac") ? java.nio.file.Path.of(home, "Library", "Caches", "nome") : java.nio.file.Path.of(home, ".cache", "nome");
    }

    private static byte[] builtin;

    /** The pinned catalogue (release/resources.tsv without its comments). */
    public static synchronized byte[] builtinCatalogue() {
        if (builtin == null) {
            nome.Port.Bytes b = nome.Port.newBytes();
            nome.Packreq.pqBuiltin(b);
            builtin = nome.Port.bytesBlob(b).clone();
        }
        return builtin;
    }

    static final java.nio.charset.Charset UTF8 = java.nio.charset.StandardCharsets.UTF_8;
    static final String[] FONT_PACKS = {"arabic", "hebrew", "devanagari", "bengali", "thai", "cjk-jp", "cjk-kr", "cjk-sc", "cjk-tc"};

    private byte[] cat() { return catalogue != null ? catalogue : builtinCatalogue(); }

    /** What {@code proj} needs that {@code cfg} has not registered:
     *  dictionaries, word lists and font packs from its warnings, and (D1488)
     *  the press profile a job that converts to CMYK needs when the config has
     *  no output intent. */
    public java.util.List<PackRequest> requests(Engine.Config cfg, Projection proj) {
        java.util.List<PackRequest> out = new java.util.ArrayList<>();
        java.util.List<PackRequest> press = new java.util.ArrayList<>();
        nome.Port.Bytes pb = nome.Port.newBytes();
        nome.Port.Cells job = nome.Port.newCells();
        nome.Port.cellsAppend(job, cfg.job, 0, nome.Port.cellsLen(cfg.job));
        nome.Packreq.pqPressRequests(job, cat(), mirrors.getBytes(UTF8), replace ? 1 : 0, pb);
        for (String line : new String(nome.Port.bytesBlob(pb), UTF8).split("\n")) {
            String[] f = line.split("\t", -1);
            if (f.length == 13) press.add(new PackRequest(f));
        }
        if (proj.missingHyphenation.isEmpty() && proj.missingSegmentation.isEmpty() && proj.missingWants.isEmpty()) return press;
        StringBuilder have = new StringBuilder();
        for (String name : FONT_PACKS)
            if (cfg.packs.containsKey(nome.Bundledfonts.bfPackId(name.getBytes(UTF8)))) have.append("font/").append(name).append('\n');
        nome.Port.Bytes b = nome.Port.newBytes();
        nome.Packreq.pqRequests(proj.missingHyphenation.getBytes(UTF8), proj.missingSegmentation.getBytes(UTF8),
            proj.missingWants.getBytes(UTF8), have.toString().getBytes(UTF8), catalogue != null ? catalogue : builtinCatalogue(),
            mirrors.getBytes(UTF8), replace ? 1 : 0, b);
        for (String line : new String(nome.Port.bytesBlob(b), UTF8).split("\n")) {
            String[] f = line.split("\t", -1);
            if (f.length == 13) out.add(new PackRequest(f));
        }
        out.addAll(press);
        return out;
    }

    /** D1488: what a fetcher or hook gave, as the pack's bytes -- the file
     *  itself, or the entry of a ZIP holding it (kin's {@code pq-unpack}) --
     *  every byte checked against the pins. Throws why not. */
    private byte[] unpack(PackRequest r, byte[] data, String url) {
        nome.Port.Bytes b = nome.Port.newBytes();
        int code = nome.Packreq.pqUnpack(data, cat(), r.pack.getBytes(UTF8), url.getBytes(UTF8), (int) r.bytes, r.sha256.getBytes(UTF8), b);
        if (code == 0) {
            byte[] out = nome.Port.bytesBlob(b);
            return out.length > 0 ? out.clone() : data;
        }
        if (code == 1) throw new IllegalStateException("size mismatch: expected " + r.bytes + " bytes, got " + data.length);
        if (code == 2) throw new IllegalStateException("SHA-256 mismatch");
        nome.Port.Bytes why = nome.Port.newBytes();
        nome.Packreq.pqUnpackWhy(code, 0, why);
        throw new IllegalStateException(new String(nome.Port.bytesBlob(why), UTF8));
    }

    /** D1488: a hook's {@link PackSource}, read whole -- refused, before a byte
     *  is read, when larger than kin's {@code pq-source-max}. */
    private byte[] readSource(PackRequest r, PackSource s) {
        int max = nome.Packreq.pqSourceMax(cat(), r.pack.getBytes(UTF8), (int) r.bytes);
        long n;
        try { n = s.size(); } catch (java.io.IOException e) { throw new IllegalStateException("the source: " + e.getMessage()); }
        if (n < 0 || n > max) {
            nome.Port.Bytes why = nome.Port.newBytes();
            nome.Packreq.pqUnpackWhy(-1, max, why);
            throw new IllegalStateException(new String(nome.Port.bytesBlob(why), UTF8));
        }
        byte[] b = new byte[(int) n];
        int at = 0;
        try {
            while (at < b.length) {
                int k = s.read(at, b, at, b.length - at);
                if (k <= 0) break;
                at += k;
            }
        } catch (java.io.IOException e) { throw new IllegalStateException("the source: " + e.getMessage()); }
        if (at != b.length) throw new IllegalStateException("the source gave " + at + " of its " + n + " bytes");
        return b;
    }

    /** Answers what {@code proj} needs and registers each pack it obtains on
     *  {@code cfg}; answers how many. A request that ends without bytes
     *  leaves a note and its fallback. */
    public synchronized int answer(Engine.Config cfg, Projection proj) { return NomeException.guard(() -> answerUnguarded(cfg, proj)); }
    private int answerUnguarded(Engine.Config cfg, Projection proj) {
        if (mode == NEVER && !required) return 0;
        int n = 0, before = notes.size();
        for (PackRequest r : requests(cfg, proj)) {
            if (mode == NEVER) { note(nome.Packreq.pqNoteUnavailable(), r, "the mode is never"); continue; }
            byte[] data = obtain(r);
            if (data == null) continue;
            try {
                switch (r.kind) {
                    case "hyphenation": cfg.hyphenation(r.tag, r.format, data); break;
                    case "segmentation": cfg.segmentation(r.tag, r.format, data); break;
                    case "font": cfg.fontPack(r.tag, data); break;
                    // D1488: the press profile, as the output intent with its
                    // registered condition and description (`jb-intent-pack`).
                    case "icc": nome.Pdfjob.jbIntentPack(cfg.job, data, r.tag.getBytes(UTF8), r.version.getBytes(UTF8)); break;
                    default: throw new IllegalArgumentException("a " + r.kind + " cannot be registered");
                }
                n++;
            } catch (RuntimeException e) {
                status(r, FAILED, 0, "", String.valueOf(e.getMessage()), "");
                note(nome.Packreq.pqNoteRegisterFailed(), r, String.valueOf(e.getMessage()));
            }
        }
        if (required && notes.size() > before) {
            nome.Port.Bytes b = nome.Port.newBytes();
            nome.Packreq.pqRequired(String.join("\n", notes.subList(before, notes.size())).getBytes(UTF8), b);
            throw new RuntimeException(new String(nome.Port.bytesBlob(b), UTF8));
        }
        return n;
    }

    private byte[] table = new byte[0];

    private void status(PackRequest r, int state, long done, String mirror, String reason, String source) {
        // D1483: kin's table keeps the last status of each pack.
        synchronized (this) {
            nome.Port.Bytes b = nome.Port.newBytes();
            nome.Packreq.pqStatusRecord(table, r.pack.getBytes(UTF8), state, done, r.bytes, mirror.getBytes(UTF8),
                reason.getBytes(UTF8), source.getBytes(UTF8), b);
            table = nome.Port.bytesBlob(b).clone();
        }
        if (onStatus != null) onStatus.accept(new PackStatus(r.pack, state, done, r.bytes, mirror, reason, source));
    }

    private boolean event(PackRequest r, int kind, long done, String mirror, String message) {
        return onEvent != null && onEvent.test(new PackEvent(kind, r.pack, done, r.bytes, mirror, message));
    }

    private void note(int what, PackRequest r, String detail) {
        nome.Port.Bytes b = nome.Port.newBytes();
        nome.Packreq.pqNote(what, r.pack.getBytes(UTF8), detail.getBytes(UTF8), r.fallback.getBytes(UTF8), b);
        notes.add(new String(nome.Port.bytesBlob(b), UTF8));
    }

    private static String verify(byte[] data, PackRequest r) {
        int v = nome.Packreq.pqVerify(data, (int) r.bytes, r.sha256.getBytes(UTF8));
        if (v == 0) return null;
        if (v == 1) return "size mismatch: expected " + r.bytes + " bytes, got " + data.length;
        return "SHA-256 mismatch";
    }

    private java.nio.file.Path cachePath(String sha) {
        return cacheDir == null || sha.length() != 64 ? null : cacheDir.resolve("resources").resolve("sha256").resolve(sha);
    }

    private java.nio.file.Path memoPath(String sha) {
        return cacheDir == null || sha.length() != 64 ? null : cacheDir.resolve("resources").resolve("memo").resolve(sha);
    }

    /** A file's size and modification time in microseconds, or null. */
    private static long[] stamp(java.nio.file.Path p) {
        try {
            var a = java.nio.file.Files.readAttributes(p, java.nio.file.attribute.BasicFileAttributes.class);
            return new long[] { a.size(), a.lastModifiedTime().to(java.util.concurrent.TimeUnit.MICROSECONDS) };
        } catch (java.io.IOException e) { return null; }
    }

    /** Records the cached file's size and time (kin's pq-memo); rewritten on
     *  every use, so the memo's own time is the file's last use. */
    private void memoWrite(String sha) {
        java.nio.file.Path path = cachePath(sha), memo = memoPath(sha);
        long[] s = path == null ? null : stamp(path);
        if (s == null) return;
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Packreq.pqMemo(s[0], s[1], out);
        try {
            java.nio.file.Files.createDirectories(memo.getParent());
            java.nio.file.Files.write(memo, nome.Port.bytesBlob(out));
        } catch (java.io.IOException e) { }
    }

    /** D1478: a file its memo vouches for (pq-memo-trusted) is not hashed
     *  again; any other is, and one that fails is removed. */
    private byte[] cacheRead(PackRequest r) {
        java.nio.file.Path path = cachePath(r.sha256);
        if (path == null) return null;
        long[] s = stamp(path);
        if (s == null) return null;
        try {
            byte[] m = java.nio.file.Files.readAllBytes(memoPath(r.sha256));
            if (nome.Packreq.pqMemoTrusted(m, s[0], s[1], (int) r.bytes) == 1) {
                byte[] b = java.nio.file.Files.readAllBytes(path);
                if (b.length == r.bytes) { memoWrite(r.sha256); return b; }
            }
        } catch (java.io.IOException e) { }
        byte[] b;
        try { b = java.nio.file.Files.readAllBytes(path); } catch (java.io.IOException e) { return null; }
        status(r, VERIFYING, b.length, "", "", "cache");
        if (verify(b, r) != null) {
            try { java.nio.file.Files.deleteIfExists(path); java.nio.file.Files.deleteIfExists(memoPath(r.sha256)); }
            catch (java.io.IOException e) { }
            return null;
        }
        memoWrite(r.sha256);
        return b;
    }

    /** D1478: keeps the cache under cacheLimit: kin (pq-evict) names the least
     *  recently used files -- a use is the memo's time, else the file's own --
     *  and never {@code keep}, the file just written. */
    private void evict(String keep) {
        if (cacheLimit <= 0 || cacheDir == null) return;
        StringBuilder listing = new StringBuilder();
        try (var files = java.nio.file.Files.newDirectoryStream(cacheDir.resolve("resources").resolve("sha256"))) {
            for (java.nio.file.Path f : files) {
                String name = f.getFileName().toString();
                if (name.length() != 64 || !java.nio.file.Files.isRegularFile(f)) continue;
                long[] s = stamp(f);
                if (s == null) continue;
                long[] m = stamp(memoPath(name));
                listing.append(m != null ? m[1] : s[1]).append(' ').append(s[0]).append(' ').append(name).append('\n');
            }
        } catch (java.io.IOException e) { return; }
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Packreq.pqEvict(listing.toString().getBytes(UTF8), cacheLimit, keep.getBytes(UTF8), out);
        for (String sha : new String(nome.Port.bytesBlob(out), UTF8).split("\n")) {
            if (sha.isEmpty()) continue;
            try { java.nio.file.Files.deleteIfExists(cachePath(sha)); java.nio.file.Files.deleteIfExists(memoPath(sha)); }
            catch (java.io.IOException e) { }
        }
    }

    private static final java.util.concurrent.atomic.AtomicLong NEXT = new java.util.concurrent.atomic.AtomicLong();

    private void cacheWrite(PackRequest r, byte[] b) {
        java.nio.file.Path dst = cachePath(r.sha256);
        if (dst == null) return;
        java.nio.file.Path tmp = cacheDir.resolve("resources").resolve("tmp");
        java.nio.file.Path part = tmp.resolve(ProcessHandle.current().pid() + "-" + System.nanoTime() + "-" + NEXT.incrementAndGet() + ".part");
        try {
            java.nio.file.Files.createDirectories(tmp);
            java.nio.file.Files.createDirectories(dst.getParent());
            java.nio.file.Files.write(part, b);
            java.nio.file.Files.move(part, dst, java.nio.file.StandardCopyOption.REPLACE_EXISTING, java.nio.file.StandardCopyOption.ATOMIC_MOVE);
        } catch (Exception e) {
            try { java.nio.file.Files.deleteIfExists(part); } catch (java.io.IOException x) { }
            return;
        }
        memoWrite(r.sha256);
        evict(r.sha256);
    }

    private byte[] keep(PackRequest r, byte[] data, String source) {
        byte[] b = data.clone();
        memory.put(r.sha256, b);
        cacheWrite(r, b);
        status(r, READY, r.bytes, "", "", source);
        return b;
    }

    /** One request's bytes, verified, or null. */
    private byte[] obtain(PackRequest r) {
        byte[] m = memory.get(r.sha256);
        if (m != null) { status(r, READY, r.bytes, "", "", "memory"); return m; }
        byte[] c = cacheRead(r);
        if (c != null) { memory.put(r.sha256, c); status(r, READY, r.bytes, "", "", "cache"); return c; }
        int answer = PackDecision.DEFER, hooked = 0;
        byte[] provided = null;
        PackSource source = null;
        if (mode != NEVER && hook != null) {
            hooked = 1;
            try {
                PackDecision d = hook.apply(r);
                answer = d == null ? PackDecision.DEFER : d.action;
                provided = d == null ? null : d.data;
                source = d == null ? null : d.source;
            } catch (RuntimeException e) {
                answer = PackDecision.DECLINE;
            }
        }
        int go = nome.Packreq.pqAction(0, mode, hooked, answer, fetcher != null ? 1 : 0);
        if (go == nome.Packreq.pqGoDeclined()) {
            status(r, DECLINED, 0, "", "", "");
            note(nome.Packreq.pqNoteDeclined(), r, "");
        } else if (go == nome.Packreq.pqGoUnavailable()) {
            String why = mode != AUTO ? "the network is not used in this mode" : "no fetcher";
            status(r, FAILED, 0, "", why, "");
            note(nome.Packreq.pqNoteUnavailable(), r, why);
        } else if (go == nome.Packreq.pqGoInstall()) {
            status(r, VERIFYING, 0, "", "", "");
            byte[] p;
            try {
                p = provided == null && source != null ? readSource(r, source) : provided == null ? new byte[0] : provided;
                p = unpack(r, p, "");
            } catch (IllegalStateException e) {
                String why = e.getMessage();
                status(r, FAILED, 0, "", why, "");
                note(nome.Packreq.pqNoteProvideFailed(), r, why);
                return null;
            }
            return keep(r, p, "provided");
        } else if (go == nome.Packreq.pqGoFetch()) {
            return download(r);
        } else {
            status(r, MISSING, 0, "", "", "");
            note(nome.Packreq.pqNoteDeferred(), r, "");
        }
        return null;
    }

    private byte[] download(PackRequest r) {
        status(r, QUEUED, 0, "", "", "");
        int what = nome.Packreq.pqNoteFetchFailed();
        String why = "no URL a fetcher may use";
        for (String url : r.urls) {
            if (nome.Packreq.pqUrlOk(url.getBytes(UTF8)) != 1) continue;
            status(r, DOWNLOADING, 0, url, "", "");
            if (event(r, START, 0, url, "")) return cancelled(r, url);
            byte[] data;
            try {
                long max = nome.Packreq.pqUrlMax(cat(), r.pack.getBytes(UTF8), url.getBytes(UTF8), (int) r.bytes);
                data = fetcher.fetch(url, max, done -> event(r, PROGRESS, done, url, ""));
            } catch (Cancelled e) {
                return cancelled(r, url);
            } catch (Exception e) {
                what = nome.Packreq.pqNoteFetchFailed();
                why = url + ": " + e.getMessage();
                event(r, FAIL, 0, url, why);
                continue;
            }
            status(r, VERIFYING, data.length, url, "", "");
            try {
                data = unpack(r, data, url);
            } catch (IllegalStateException e) {
                what = nome.Packreq.pqNoteHashMismatch();
                why = url + ": " + e.getMessage();
                event(r, FAIL, 0, url, why);
                continue;
            }
            event(r, DONE, r.bytes, url, "");
            return keep(r, data, "download");
        }
        status(r, FAILED, 0, "", why, "");
        note(what, r, why);
        return null;
    }

    private byte[] cancelled(PackRequest r, String url) {
        event(r, CANCELLED, 0, url, "");
        status(r, FAILED, 0, url, "cancelled", "");
        note(nome.Packreq.pqNoteCancelled(), r, "");
        return null;
    }

    /** The default fetcher: a GET of a URL kin allows (HTTPS, or HTTP to a
     *  loopback host), no redirect followed, connecting within 20 s, read in
     *  64 KiB chunks, refused past {@code max} bytes, anything but 200 an error. */
    public static Fetcher httpFetcher() {
        java.net.http.HttpClient client = java.net.http.HttpClient.newBuilder()
            .followRedirects(java.net.http.HttpClient.Redirect.NEVER)
            .proxy(java.net.ProxySelector.of(null))
            .connectTimeout(java.time.Duration.ofSeconds(20)).build();
        return (url, max, progress) -> {
            if (nome.Packreq.pqUrlOk(url.getBytes(UTF8)) != 1) throw new java.io.IOException("not an https:// URL or a loopback http:// one");
            java.net.http.HttpResponse<java.io.InputStream> resp = client.send(
                java.net.http.HttpRequest.newBuilder(java.net.URI.create(url)).GET().build(),
                java.net.http.HttpResponse.BodyHandlers.ofInputStream());
            try (java.io.InputStream in = resp.body()) {
                if (resp.statusCode() != 200) throw new java.io.IOException("HTTP " + resp.statusCode());
                java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
                byte[] buf = new byte[64 << 10];
                for (int n; (n = in.read(buf)) > 0; ) {
                    out.write(buf, 0, n);
                    if (out.size() > max) throw new java.io.IOException("more than the " + max + " bytes pinned");
                    if (progress != null && progress.test(out.size())) throw new Cancelled();
                }
                return out.toByteArray();
            }
        };
    }
}
