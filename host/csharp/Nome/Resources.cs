namespace nome;

// The CLR half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
public sealed class Resources {

    // The kinds an Outcome may be. DENIAL IS NOT ABSENCE, which is SPEC 5.3's
    // rule 5: "this exists and you may not have it" and "there is nothing
    // here" are different facts about a document, and a pipeline that
    // conflated them could not tell a permissions bug from a typo.
    public const int FOUND = 0;
    public const int ABSENT = 1;
    public const int DENIED = 2;
    public const int FAILED = 3;
    public const int NO_RESOLVER = 4;
    public const int BAD_URL = 5;
    /// NO ANSWER YET (rule 8). The host has not finished, which is a fact about
    /// the HOST and not about the resource -- so it is the one outcome that may be
    /// asked again, and the one the cache does not keep. A host that can block never
    /// produces it; the constant exists because the four halves must number the
    /// outcomes the same way or `bb resources` would compare different vocabularies.
    public const int DEFERRED = 6;

    public sealed class Outcome {
        public readonly int Kind;
        public readonly byte[] Bytes;
        public readonly string Message;

        internal Outcome(int kind, byte[] bytes, string message) {
            Kind = kind; Bytes = bytes; Message = message;
        }

        public static Outcome Found(byte[] b) { return new Outcome(FOUND, b, ""); }
        public static Outcome Absent() { return new Outcome(ABSENT, null, ""); }
        public static Outcome Denied(string why) { return new Outcome(DENIED, null, why); }
        public static Outcome Failed(string why) { return new Outcome(FAILED, null, why); }
        public static Outcome Deferred() { return new Outcome(DEFERRED, null, ""); }

        public int Length() { return Kind == FOUND ? Bytes.Length : -1; }
    }

    public delegate Outcome Resolution(string url);

    private readonly string baseUrl;
    private readonly System.Collections.Generic.Dictionary<string, Resolution> resolvers = new();
    private readonly System.Collections.Generic.Dictionary<string, Outcome> cache = new();
    // How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    private long bytes = 0;

    /// The running total of resource bytes this registry has charged.
    ///
    /// READ AND SEEDED BY THE CALLER, because SPEC 5.5 says the total is the
    /// DOCUMENT'S and a document may build more than one registry: the resolve phase
    /// can run in rounds and an expander's `ctx.resource` has one of its own. A bound
    /// that reset per registry would not be a bound.
    public long Charged() { return bytes; }

    /// Start from a total already charged elsewhere. See Charged.
    public void ChargeFrom(long already) { bytes = already; }
    // How many times a resolver was actually called, which is how the gate
    // sees the cache working rather than taking its word for it.
    public int Calls = 0;

    /// <summary>`base` is the config's base URL, or "" for none.</summary>
    public Resources(string b) { baseUrl = b; }

    /// <summary>`config.resolver("org", …)`, SPEC 5.3's own spelling.</summary>
    public void Resolver(string scheme, Resolution f) { resolvers[scheme] = f; }

    private static string TextOf(Port.Cells c, int at, int span) {
        var sb = new System.Text.StringBuilder();
        for (int i = at; i < at + span; i++) sb.Append((char)(Port.CellsAt(c, i) & 0xFF));
        return sb.ToString();
    }

    private static byte[] Utf8(string s) { return System.Text.Encoding.UTF8.GetBytes(s); }

    /// <summary>
    /// The absolute form of a reference, and its scheme, or null.
    ///
    /// RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference
    /// inside an `org://` document stays inside that scheme, which is rule 3
    /// and is not something four hand-written joins would agree about.
    /// </summary>
    public string[] Resolve(string reference) {
        return ResolveAgainst(baseUrl, reference);
    }

    /// <summary>
    /// The same, against a base the caller names.
    ///
    /// A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
    /// document -- css-values 4.2 -- so `background-image: url(cat.png)`
    /// written in `css/theme.css` means `css/cat.png` however deep the
    /// document sits.
    /// </summary>
    public string[] ResolveAgainst(string against, string reference) {
        var outC = Port.NewCells(); var recs = Port.NewCells();
        var tmp = Port.NewCells(); var inC = Port.NewCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        var i1 = Port.NewCells(); var i2 = Port.NewCells();
        var i3 = Port.NewCells(); var i4 = Port.NewCells();
        var i5 = Port.NewCells();
        int baseRec = -1;
        if (against.Length > 0) {
            var bb = Utf8(against);
            int at0 = Port.CellsLen(inC);
            int n0 = Url.Clean(inC, bb, 0, bb.Length);
            int b = Url.Parse(outC, recs, tmp, inC, at0, at0 + n0, -1, i1, i2, i3, i4, i5);
            if (Url.Field(recs, b, Url.UfValid()) == 1) baseRec = b;
        }
        var rb = Utf8(reference);
        int at = Port.CellsLen(inC);
        int n = Url.Clean(inC, rb, 0, rb.Length);
        int rec = Url.Parse(outC, recs, tmp, inC, at, at + n, baseRec, i1, i2, i3, i4, i5);
        if (Url.Field(recs, rec, Url.UfValid()) == 0) return null;
        string scheme = TextOf(outC, Url.Field(recs, rec, Url.UfSchemeAt()),
                               Url.Field(recs, rec, Url.UfSchemeSpan()));
        var sink = Port.NewCells();
        Url.Serialize(sink, outC, recs, rec);
        return new string[] { TextOf(sink, 0, Port.CellsLen(sink)), scheme };
    }

    /// <summary>Resolve, dispatch, cache.</summary>
    public Outcome Get(string reference) {
        var pair = Resolve(reference);
        if (pair == null) {
            return new Outcome(BAD_URL, null,
                "`" + reference + "` is not a URL, and is not a reference that"
                + " resolves against `" + baseUrl + "` either.");
        }
        string url = pair[0], scheme = pair[1];
        // `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the
        // URL, so there is no resolver to look up and nothing to cache.
        if (scheme == "data") return DecodeData(url);
        if (cache.TryGetValue(url, out var hit)) return hit;
        if (!resolvers.TryGetValue(scheme, out var f)) {
            return new Outcome(NO_RESOLVER, null,
                "no resolver is registered for the `" + scheme + ":` scheme in `"
                + url + "` -- register one, or correct the URL. A scheme nome"
                + " does not know is an error rather than an empty resource.");
        }
        Calls++;
        var outcome = Charge(f(url));
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice".
        // AND `DEFERRED` IS THE ONE IT DOES NOT KEEP, for the same underlying
        // reason NO_RESOLVER returns before reaching here: neither is a fact about
        // the resource, and caching "not yet" would make it permanent.
        if (outcome.Kind != DEFERRED) {
            cache[url] = outcome;
        }
        return outcome;
    }

    /// <summary>
    /// The byte limits of SPEC 5.5, enforced where every byte enters.
    ///
    /// TWO BOUNDS AND NOT ONE. A hundred-megabyte font inside a
    /// sixty-four-megabyte budget should say which RESOURCE was too big, not
    /// that the document was.
    /// </summary>
    private Outcome Charge(Outcome o) {
        if (o.Kind == FOUND) {
            long n = o.Bytes.Length;
            if (n > Port.LimitOf(Limits.LkResource())) {
                Port.LimitBreach(Limits.LkResource(), (int)System.Math.Min(n, int.MaxValue));
            }
            bytes += n;
            if (bytes > Port.LimitOf(Limits.LkBytes())) {
                Port.LimitBreach(Limits.LkBytes(), (int)System.Math.Min(bytes, int.MaxValue));
            }
        }
        return o;
    }

    private Outcome DecodeData(string url) {
        var outC = Port.NewCells(); var recs = Port.NewCells();
        var tmp = Port.NewCells(); var inC = Port.NewCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        var i1 = Port.NewCells(); var i2 = Port.NewCells();
        var i3 = Port.NewCells(); var i4 = Port.NewCells();
        var i5 = Port.NewCells();
        var ub = Utf8(url);
        int n = Url.Clean(inC, ub, 0, ub.Length);
        int rec = Url.Parse(outC, recs, tmp, inC, 0, n, -1, i1, i2, i3, i4, i5);
        var mt = Port.NewCells(); var ps = Port.NewCells();
        var body = Port.NewCells(); var text = Port.NewCells();
        if (Dataurl.Process(outC, mt, ps, body, text, recs, rec) < 0) {
            return Outcome.Failed("`" + url + "` is not a readable data: URL");
        }
        int len = Port.CellsLen(body);
        var b = new byte[len];
        for (int i = 0; i < len; i++) b[i] = (byte)Port.CellsAt(body, i);
        return Charge(Outcome.Found(b));
    }
}
