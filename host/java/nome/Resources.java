package nome;

// The JVM half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
public final class Resources {

    // The kinds an Outcome may be. DENIAL IS NOT ABSENCE, which is SPEC 5.3's
    // rule 5: "this exists and you may not have it" and "there is nothing
    // here" are different facts about a document, and a pipeline that
    // conflated them could not tell a permissions bug from a typo.
    public static final int FOUND = 0;
    public static final int ABSENT = 1;
    public static final int DENIED = 2;
    public static final int FAILED = 3;
    public static final int NO_RESOLVER = 4;
    public static final int BAD_URL = 5;
    /**
     * NO ANSWER YET (rule 8). The host has not finished, which is a fact about
     * the HOST and not about the resource -- so it is the one outcome that may be
     * asked again, and the one the cache does not keep. A host that can block never
     * produces it; the constant exists because the four halves must number the
     * outcomes the same way or `bb resources` would compare different vocabularies.
     */
    public static final int DEFERRED = 6;

    public static final class Outcome {
        public final int kind;
        public final byte[] bytes;
        public final String message;

        Outcome(int kind, byte[] bytes, String message) {
            this.kind = kind;
            this.bytes = bytes;
            this.message = message;
        }

        public static Outcome found(byte[] b) { return new Outcome(FOUND, b, ""); }
        public static Outcome absent() { return new Outcome(ABSENT, null, ""); }
        public static Outcome denied(String why) { return new Outcome(DENIED, null, why); }
        public static Outcome failed(String why) { return new Outcome(FAILED, null, why); }
        public static Outcome deferred() { return new Outcome(DEFERRED, null, ""); }

        public int length() { return kind == FOUND ? bytes.length : -1; }
    }

    public interface Resolver {
        Outcome resolve(String url);
    }

    private final String base;
    private final java.util.Map<String, Resolver> resolvers = new java.util.HashMap<>();
    private final java.util.Map<String, Outcome> cache = new java.util.HashMap<>();
    // How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    private long bytes = 0;

    /**
     * The running total of resource bytes this registry has charged.
     * 
     * READ AND SEEDED BY THE CALLER, because SPEC 5.5 says the total is the
     * DOCUMENT'S and a document may build more than one registry: the resolve
     * phase can run in rounds and an expander's `ctx.resource` has one of its
     * own. A bound that reset per registry would not be a bound.
     */
    public long charged() { return bytes; }

    /** Start from a total already charged elsewhere. See charged. */
    public void chargeFrom(long already) { bytes = already; }
    // How many times a resolver was actually called, which is how the gate
    // sees the cache working rather than taking its word for it.
    public int calls = 0;

    /** `base` is the config's base URL, or "" for none. */
    public Resources(String base) {
        this.base = base;
    }

    /** `config.resolver("org", …)`, SPEC 5.3's own spelling. */
    public void resolver(String scheme, Resolver f) {
        resolvers.put(scheme, f);
    }

    private static String textOf(Port.Cells c, int at, int span) {
        StringBuilder sb = new StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.append((char) (Port.cellsAt(c, i) & 0xFF));
        }
        return sb.toString();
    }

    private static byte[] utf8(String s) {
        return s.getBytes(java.nio.charset.StandardCharsets.UTF_8);
    }

    /**
     * The absolute form of a reference, and its scheme, or null.
     *
     * RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference
     * inside an `org://` document stays inside that scheme, which is rule 3
     * and is not something four hand-written joins would agree about.
     */
    public String[] resolve(String reference) {
        return resolveAgainst(base, reference);
    }

    /**
     * The same, against a base the caller names.
     *
     * A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
     * document -- css-values 4.2 -- so `background-image: url(cat.png)`
     * written in `css/theme.css` means `css/cat.png` however deep the
     * document sits.
     */
    public String[] resolveAgainst(String against, String reference) {
        Port.Cells out = Port.newCells(), recs = Port.newCells();
        Port.Cells tmp = Port.newCells(), in = Port.newCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        Port.Cells i1 = Port.newCells(), i2 = Port.newCells();
        Port.Cells i3 = Port.newCells(), i4 = Port.newCells();
        Port.Cells i5 = Port.newCells();
        int baseRec = -1;
        if (!against.isEmpty()) {
            byte[] bb = utf8(against);
            int at = Port.cellsLen(in);
            int n = Url.clean(in, bb, 0, bb.length);
            int b = Url.parse(out, recs, tmp, in, at, at + n, -1, i1, i2, i3, i4, i5);
            if (Url.field(recs, b, Url.ufValid()) == 1) baseRec = b;
        }
        byte[] rb = utf8(reference);
        int at = Port.cellsLen(in);
        int n = Url.clean(in, rb, 0, rb.length);
        int rec = Url.parse(out, recs, tmp, in, at, at + n, baseRec, i1, i2, i3, i4, i5);
        if (Url.field(recs, rec, Url.ufValid()) == 0) return null;
        String scheme = textOf(out, Url.field(recs, rec, Url.ufSchemeAt()),
                               Url.field(recs, rec, Url.ufSchemeSpan()));
        Port.Cells sink = Port.newCells();
        Url.serialize(sink, out, recs, rec);
        return new String[] { textOf(sink, 0, Port.cellsLen(sink)), scheme };
    }

    /** Resolve, dispatch, cache. */
    public Outcome get(String reference) {
        String[] pair = resolve(reference);
        if (pair == null) {
            return new Outcome(BAD_URL, null,
                "`" + reference + "` is not a URL, and is not a reference that"
                + " resolves against `" + base + "` either.");
        }
        String url = pair[0], scheme = pair[1];
        // `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the
        // URL, so there is no resolver to look up and nothing to cache -- the
        // URL is already the storage, and a second copy would double what a
        // large inline image costs.
        if (scheme.equals("data")) return decodeData(url);
        Outcome hit = cache.get(url);
        if (hit != null) return hit;
        Resolver f = resolvers.get(scheme);
        if (f == null) {
            return new Outcome(NO_RESOLVER, null,
                "no resolver is registered for the `" + scheme + ":` scheme in `"
                + url + "` -- register one, or correct the URL. A scheme nome"
                + " does not know is an error rather than an empty resource.");
        }
        calls++;
        Outcome out = charge(f.resolve(url));
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice".
        // AND `DEFERRED` IS THE ONE IT DOES NOT KEEP, for the same underlying
        // reason NO_RESOLVER returns before reaching here: neither is a fact
        // about the resource, and caching "not yet" would make it permanent.
        if (out.kind != DEFERRED) cache.put(url, out);
        return out;
    }

    /**
     * The byte limits of SPEC 5.5, enforced where every byte enters.
     *
     * TWO BOUNDS AND NOT ONE. A hundred-megabyte font inside a
     * sixty-four-megabyte budget should say which RESOURCE was too big, not
     * that the document was.
     */
    private Outcome charge(Outcome o) {
        if (o.kind == FOUND) {
            long n = o.bytes.length;
            if (n > Port.limitOf(Limits.lkResource())) {
                Port.limitBreach(Limits.lkResource(), (int) Math.min(n, Integer.MAX_VALUE));
            }
            bytes += n;
            if (bytes > Port.limitOf(Limits.lkBytes())) {
                Port.limitBreach(Limits.lkBytes(), (int) Math.min(bytes, Integer.MAX_VALUE));
            }
        }
        return o;
    }

    private Outcome decodeData(String url) {
        Port.Cells out = Port.newCells(), recs = Port.newCells();
        Port.Cells tmp = Port.newCells(), in = Port.newCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        Port.Cells i1 = Port.newCells(), i2 = Port.newCells();
        Port.Cells i3 = Port.newCells(), i4 = Port.newCells();
        Port.Cells i5 = Port.newCells();
        byte[] ub = utf8(url);
        int n = Url.clean(in, ub, 0, ub.length);
        int rec = Url.parse(out, recs, tmp, in, 0, n, -1, i1, i2, i3, i4, i5);
        Port.Cells mt = Port.newCells(), ps = Port.newCells();
        Port.Cells body = Port.newCells(), text = Port.newCells();
        if (Dataurl.process(out, mt, ps, body, text, recs, rec) < 0) {
            return Outcome.failed("`" + url + "` is not a readable data: URL");
        }
        int len = Port.cellsLen(body);
        byte[] b = new byte[len];
        for (int i = 0; i < len; i++) b[i] = (byte) Port.cellsAt(body, i);
        return charge(Outcome.found(b));
    }
}
