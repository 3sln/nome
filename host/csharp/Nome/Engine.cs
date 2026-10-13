// An Engine is what an embedder configures once and expands documents with.
// SPEC §8.1's second group.
//
// P7.2's FIRST SLICE: a `Config` with the numbers a medium needs, and an
// `Expand` that PARSES. The registry, the stylesheet walk, the cascade, the
// resolve phase and the bundle are the slices after this one, and they are
// listed in `host/csharp-deferred.txt` rather than stubbed -- a `Value` that
// answered `""` would claim the cascade had run.

namespace nome;

public sealed class Engine {
    // A Config is what an embedder holds and hands to an engine. It carries the
    // medium's numbers; the registry and the resolvers hang off it in the other
    // three hosts and arrive here with their slices.
    public sealed class Config {
        /// The JOB SETTINGS (SPEC 5.5), by kind, as the EMBEDDER named them.
        ///
        /// ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC 5.5 spells out: a
        /// setting is read through the port by a call that takes only its own name,
        /// so nothing can hand one down the call graph.
        internal readonly System.Collections.Generic.Dictionary<int, int> Settings
            = new();

        /// A job setting BY THE NAME AN EMBEDDER WOULD USE -- SPEC 2.2, 2.3, 12.2.
        /// `Setting("conformance", "PDF/A-2a")`, `Setting("duplex",
        /// "flip-long-edge")`, `Setting("n-up", "4")`.
        ///
        /// ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level, because
        /// that is how a conformance claim is written down.
        public Config Setting(string name, string value) {
            foreach (var kv in SettingNamed(name, value)) {
                Settings[kv.Key] = kv.Value;
            }
            return this;
        }

        /// What this config says a setting is, or the port's answer when it says
        /// nothing.
        ///
        /// WORTH EXPOSING because a spelling that parsed to the wrong number is
        /// otherwise invisible until something reads the setting -- and nothing does
        /// yet (P7.7's second leaf).
        public int SettingOf(int kind) {
            if (Settings.TryGetValue(kind, out int had)) {
                return had;
            }
            return nome.Port.SettingOf(kind);
        }

        /// The one place the EMBEDDER'S SPELLINGS live.
        ///
        /// WHY HERE AND NOT IN KIN: a spelling is a fact about how people write
        /// things down, and the core holds numbers. `PDF/A-2a` is two numbers and
        /// `flip-long-edge` is one, and WHICH numbers is `nome.conform`'s and
        /// `nome.extension`'s business -- so this maps words to those modules' own
        /// constants and owns no values of its own. D809.
        private static System.Collections.Generic.Dictionary<int, int> SettingNamed(
                string name, string value) {
            var outp = new System.Collections.Generic.Dictionary<int, int>();
            switch (name) {
            // THE CONFORMANCE CLAIM IS TWO SETTINGS IN ONE WORD, because that is how
            // it is written down: there is no such document as `level a` on its own.
            case "conformance": {
                int part, level;
                switch (value) {
                case "none":     part = nome.Conform.CnNoPart();
                                 level = nome.Conform.CnLevelB(); break;
                case "PDF/A-1b": part = nome.Conform.CnPdfa1();
                                 level = nome.Conform.CnLevelB(); break;
                case "PDF/A-1a": part = nome.Conform.CnPdfa1();
                                 level = nome.Conform.CnLevelA(); break;
                case "PDF/A-2b": part = nome.Conform.CnPdfa2();
                                 level = nome.Conform.CnLevelB(); break;
                case "PDF/A-2u": part = nome.Conform.CnPdfa2();
                                 level = nome.Conform.CnLevelU(); break;
                case "PDF/A-2a": part = nome.Conform.CnPdfa2();
                                 level = nome.Conform.CnLevelA(); break;
                case "PDF/A-3b": part = nome.Conform.CnPdfa3();
                                 level = nome.Conform.CnLevelB(); break;
                case "PDF/A-3u": part = nome.Conform.CnPdfa3();
                                 level = nome.Conform.CnLevelU(); break;
                case "PDF/A-3a": part = nome.Conform.CnPdfa3();
                                 level = nome.Conform.CnLevelA(); break;
                default: throw Refused(value, "conformance claim",
                    "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, PDF/A-2u, PDF/A-2a, " +
                    "PDF/A-3b, PDF/A-3u, PDF/A-3a");
                }
                outp[nome.Settings.SkProfilePart()] = part;
                outp[nome.Settings.SkProfileLevel()] = level;
                return outp;
            }
            // AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A.
            case "pdf-ua":
                if (value == "yes") {
                    outp[nome.Settings.SkProfileUa()] = 1;
                    return outp;
                }
                if (value == "no") {
                    outp[nome.Settings.SkProfileUa()] = 0;
                    return outp;
                }
                throw Refused(value, "PDF/UA claim", "yes, no");
            case "duplex":
                if (value == "simplex") {
                    outp[nome.Settings.SkDuplex()] =
                        nome.Extension.XnDuplexSimplex();
                    return outp;
                }
                if (value == "flip-short-edge") {
                    outp[nome.Settings.SkDuplex()] =
                        nome.Extension.XnDuplexShort();
                    return outp;
                }
                if (value == "flip-long-edge") {
                    outp[nome.Settings.SkDuplex()] =
                        nome.Extension.XnDuplexLong();
                    return outp;
                }
                throw Refused(value, "duplex setting",
                              "simplex, flip-short-edge, flip-long-edge");
            case "imposition":
                if (value == "cut") {
                    outp[nome.Settings.SkMode()] = nome.Impose.ImCut();
                    return outp;
                }
                if (value == "fold") {
                    outp[nome.Settings.SkMode()] = nome.Impose.ImFold();
                    return outp;
                }
                throw Refused(value, "imposition", "cut, fold");
            case "extensions":
                if (value == "on") {
                    outp[nome.Settings.SkExtensions()] = nome.Extension.XnOn();
                    return outp;
                }
                if (value == "off") {
                    outp[nome.Settings.SkExtensions()] = nome.Extension.XnOff();
                    return outp;
                }
                throw Refused(value, "extensions setting", "on, off");
            // A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range is
            // `nome.settings`' own: `SkHolds` is the authority.
            case "n-up": {
                if (!int.TryParse(value, out int n)) {
                    n = -1;
                }
                if (nome.Settings.SkHolds(nome.Settings.SkUp(), n) != 1) {
                    throw new System.ArgumentException("`" + value + "` is not a " +
                        "number of page boxes nome will put on one side of a " +
                        "sheet -- it takes " +
                        nome.Settings.SkLeast(nome.Settings.SkUp()) + " to " +
                        nome.Settings.SkMost(nome.Settings.SkUp()) +
                        ". Beyond that a page box is a thumbnail, and a caller " +
                        "that wants thumbnails wants an image.");
                }
                outp[nome.Settings.SkUp()] = n;
                return outp;
            }
            }
            throw new System.ArgumentException("`" + name + "` is not a setting " +
                "nome has. It has: conformance, pdf-ua, duplex, imposition, " +
                "extensions, n-up.");
        }

        private static System.ArgumentException Refused(string value, string what,
                                                        string allowed) {
            return new System.ArgumentException("`" + value + "` is not a " + what +
                " nome knows. Say one of: " + allowed + ". A spelling nome does " +
                "not recognise is an error rather than a default, because the " +
                "alternative is a document that looks finished.");
        }

        // The viewport an `@media` condition is asked about. A print engine's
        // medium is fixed for a render, which is why `nome.conds` marks rather
        // than prunes (D216).
        public int ViewportWidth;
        public int ViewportHeight;
        public int RootFontSize;
        // How many device pixels one CSS pixel is worth, at `ss-one` -- so
        // 1000000 is a one-times device and 2000000 a two-times one.
        public int DevicePixelRatio;
        // The document's character encoding, as the Encoding Standard names it
        // -- and it is the EMBEDDER'S to state, because by the time a document
        // reaches `Expand` it is already text.
        public string Encoding = "";
        // What a relative reference resolves against when the document names no
        // `<base href>`. Carried for the resolve phase, which is what reads it.
        public string BaseURL = "";

        // SHEETS SUPPLIED HERE, before the document's own -- a user-agent sheet
        // is the case that needs it: `head { display: none }` has to be in the
        // cascade when the cascade runs.
        internal readonly System.Collections.Generic.List<byte[]> SheetSrc =
            new System.Collections.Generic.List<byte[]>();
        internal readonly System.Collections.Generic.List<int> SheetOrigin =
            new System.Collections.Generic.List<int>();

        internal Config() { }

        // THE RESOLVERS, by scheme -- which is what the resolve phase fetches
        // through. SPEC §5.3: a scheme nothing registered does not resolve, so a
        // document that names one loads nothing rather than reaching the network.
        internal readonly System.Collections.Generic.List<string>
            ResolverScheme = new System.Collections.Generic.List<string>();
        internal readonly System.Collections.Generic.List<
            nome.Resources.Resolution> ResolverFn =
            new System.Collections.Generic.List<nome.Resources.Resolution>();

        // One scheme's resolver.
        public Config Resolver(string scheme, nome.Resources.Resolution f) {
            ResolverScheme.Add(scheme);
            ResolverFn.Add(f);
            return this;
        }

        // THE REGISTRY: what an embedder registers against a tag name, and
        // optionally the version TOKEN that makes a document's record stale when it
        // changes (SPEC §2.0.1).
        internal readonly System.Collections.Generic.List<string> ExpanderName =
            new System.Collections.Generic.List<string>();
        internal readonly System.Collections.Generic.List<nome.Expander>
            ExpanderFn = new System.Collections.Generic.List<nome.Expander>();
        internal readonly System.Collections.Generic.List<string> ExpanderToken =
            new System.Collections.Generic.List<string>();
        internal readonly System.Collections.Generic.List<bool>
            ExpanderHasToken = new System.Collections.Generic.List<bool>();
        // AND THE PROVIDER, which is what `ctx.acquire` asks. One per engine,
        // because SPEC §2.0.2 gives the CONTEXT one way to ask and not a registry
        // of them.
        internal nome.Provider TheProvider;

        // A custom element's expander, with no version token.
        public Config Expander(string tag, nome.Expander fn) {
            ExpanderName.Add(tag);
            ExpanderFn.Add(fn);
            ExpanderToken.Add("");
            ExpanderHasToken.Add(false);
            return this;
        }

        // And one WITH a token, which is what makes a document's record stale: a
        // component whose template changed registers a new token, and every element
        // the old one expanded is expanded again.
        public Config Expander(string tag, string token, nome.Expander fn) {
            ExpanderName.Add(tag);
            ExpanderFn.Add(fn);
            ExpanderToken.Add(token);
            ExpanderHasToken.Add(true);
            return this;
        }

        // The provider `ctx.acquire` asks.
        public Config Provider(nome.Provider p) {
            TheProvider = p;
            return this;
        }

        // A stylesheet at an origin -- 0 for a user-agent sheet, 1 for a user
        // sheet. An author sheet comes from the document.
        //
        // A CONFIG FROM `NewConfig` ALREADY HAS ONE at origin 0: HTML's
        // rendering section. A sheet added here follows it and, at the same
        // origin, loses to it on order -- which is what an embedder adding to the
        // user-agent sheet rather than replacing it wants.
        public Config Sheet(string src, int origin) {
            SheetSrc.Add(System.Text.Encoding.UTF8.GetBytes(src));
            SheetOrigin.Add(origin);
            return this;
        }
    }

    private readonly Config cfg;

    /// AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC 5.5's mechanism:
    /// a setting is read through the port by a call that takes only its own name, so
    /// nothing hands one down the call graph -- the host installs it where the port
    /// can see it. The last engine built wins, which 5.5 says plainly: an embedder
    /// that wants two configurations at once wants two threads.
    public Engine(Config cfg) {
        foreach (var kv in cfg.Settings) {
            nome.Port.InstallSetting(kv.Key, kv.Value, true);
        }
        this.cfg = cfg;
    }

    // A config with the defaults, which INCLUDE THE USER-AGENT SHEET because
    // `display`'s initial value is `inline`: a document cascaded without one has
    // no blocks in it, `<head>` renders and `<li>` is not a list item, so a
    // config that omitted it would answer nonsense rather than answer less. An
    // embedder that wants its own builds a bare `Config` instead, which is the
    // only way to get none.
    public static Config NewConfig() {
        var c = new Config();
        c.ViewportWidth = 800 * 64;
        c.ViewportHeight = 600 * 64;
        c.RootFontSize = 16 * 64;
        c.DevicePixelRatio = nome.Srcset.SsOne();
        return c.Sheet(UserAgentSheet(), 0);
    }

    // HTML's rendering section as CSS text -- the bytes `nome.ua` holds, which
    // every arm shares so that four cascades can be compared.
    //
    // It is public for the reason the other three halves' are: an embedder
    // replacing the sheet wants to read it first, and a test that wants a
    // document with no sheet at all has to be able to say so by not asking for
    // this one.
    public static string UserAgentSheet() {
        return SheetText(0);
    }

    // The quirks-mode sheet, which the walk adds only for a document the parser
    // put in quirks mode.
    public static string QuirksSheet() {
        return SheetText(1);
    }

    // The presentational-hints sheet, which goes at the AUTHOR origin -- HTML
    // says a presentational hint is an author-level rule, which is why `width=50`
    // loses to a `width` in a `<style>`.
    public static string HintsSheet() {
        return SheetText(2);
    }

    // The block HTML makes conditional on the document's encoding being
    // ISO-8859-8, which is the one place a sheet depends on a byte.
    public static string EncodingSheet() {
        return SheetText(3);
    }

    // One of `nome.ua`'s four arenas as a string. WHICH one is kin's own
    // numbering, asked for by the same four calls in every arm.
    private static string SheetText(int which) {
        var cs = nome.Port.NewCells();
        int n;
        if (which == 0) {
            n = nome.Ua.UaFill(cs);
        } else if (which == 1) {
            n = nome.Ua.QuirksFill(cs);
        } else if (which == 2) {
            n = nome.Ua.HintsFill(cs);
        } else {
            n = nome.Ua.EncodingFill(cs);
        }
        var b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) nome.Port.CellsAt(cs, i);
        }
        return System.Text.Encoding.UTF8.GetString(b);
    }

    // HTML makes one block of its rendering section conditional on the
    // document's encoding being ISO-8859-8, which is the one place a sheet
    // depends on a byte.
    private static bool IsVisualHebrew(string name) {
        return name != null && string.Equals(name, "ISO-8859-8",
            System.StringComparison.OrdinalIgnoreCase);
    }

    // A RUN IS THE DRIVER'S STATE FOR ONE EXPANSION, and `ctx.expand` needs to
    // reach it: forcing an element means pushing it onto the SAME path the fixpoint
    // is walking, or the cycle check would have nothing to check against.
    internal sealed class Run {
        internal readonly Engine E;
        internal readonly nome.Port.Cells Reg;
        internal readonly nome.Port.Cells Was;
        internal readonly nome.Port.Cells State = nome.Port.NewCells();
        // The tags this run has already written into `Was`.
        internal readonly System.Collections.Generic.HashSet<string> Recorded =
            new System.Collections.Generic.HashSet<string>();

        internal Run(Engine e, nome.Port.Cells reg, nome.Port.Cells was) {
            E = e;
            Reg = reg;
            Was = was;
        }

        internal void Step(nome.Document d, int el) {
            E.StepOne(d, this, el);
            E.Record(d, this, el);
        }
    }

    // Stage 0: every registered custom element expanded to a FIXPOINT.
    //
    // KIN OWNS THE ORDER AND THE HOST OWNS THE LOOP (D190). `xd-next` answers which
    // element is waiting -- outermost first, and never one that is already
    // annotated -- and `xd-apply` writes the answer into the tree; what the host
    // does between them is call the embedder's code, which is the one thing kin
    // cannot do.
    //
    // AND AN ENGINE WITH NO REGISTRY DOES NOTHING HERE, which is not the same as an
    // engine that expanded and found nothing: the walk is not started at all.
    private void RunFixpoint(nome.Document d) {
        // AND AN ENGINE WITH NO REGISTRY DOES NOTHING HERE, which is a COST guard
        // and not a rule -- a mutation dropping it survives, because `xd-next`
        // answers -1 for an empty registry and the walk it starts ends at once.
        // What the guard saves is building a `Run` and an arena for a document that
        // has nothing to expand.
        if (cfg.ExpanderFn.Count == 0) {
            return;
        }
        // WHAT THE DOCUMENT SAYS IT WAS EXPANDED UNDER, read back out of the comment
        // `TakeRecord` took -- or out of one a previous run left, which is the case
        // staleness exists for.
        var r = new Run(this, RegistryFor(d), d.RecordedRegistry());
        nome.Expand.XdInit(r.State, d.Root);
        d.Run = r;
        try {
            while (true) {
                int el = nome.Expand.XdNext(r.State, r.Reg, r.Was, d.Nodes,
                                            d.Text);
                if (el < 0) {
                    return;
                }
                r.Step(d, el);
            }
        } finally {
            d.Run = null;
        }
    }

    // The run REWRITES the document's record as it goes, or an element it just
    // expanded is indistinguishable from one an older run left and the fixpoint
    // never ends.
    //
    // AND ONCE PER TAG IS A COST GUARD AND NOT A RULE: `register-at` DEDUPES the row
    // -- it finds the name and updates the token rather than appending a second --
    // so the record is the same either way. What the set saves is one COPY of the
    // tag name into the text arena per expanded element.
    private void Record(nome.Document d, Run r, int el) {
        string tag = d.TagName(el);
        // AND ONCE PER TAG IS A COST GUARD, which D786 argued in the Java arm and
        // a mutation says again here: `register-at` DEDUPES the row, so the record
        // is the same either way. What the set saves is one COPY of the tag name
        // into the text arena per expanded element.
        if (!r.Recorded.Add(tag)) {
            return;
        }
        int at = nome.Dom.NodeAt(d.Nodes, el, nome.Dom.NfStart());
        int span = nome.Dom.NodeAt(d.Nodes, el, nome.Dom.NfSpan());
        int row = nome.Registry.RegFind(r.Reg, d.Text, at, span);
        if (row < 0) {
            return;
        }
        nome.Registry.RegisterAt(r.Was, d.Text,
            nome.Registry.RegAt(r.Reg, row, nome.Registry.GfName()),
            nome.Registry.RegAt(r.Reg, row, nome.Registry.GfNameLen()),
            nome.Registry.RegAt(r.Reg, row, nome.Registry.GfToken()),
            nome.Registry.RegAt(r.Reg, row, nome.Registry.GfTokenLen()));
    }

    // One element expanded: the embedder's code called, and its answer applied.
    //
    // A DEAD EXPANDER'S ANSWER IS DROPPED, which is SPEC §2.0.2's rule and not a
    // courtesy: another expansion may have replaced the subtree this element was
    // inside, and anything computed after that is discarded.
    //
    // AND A DECLINED ANSWER IS STILL AN EXPANSION: the element is annotated either
    // way, because an element that stayed un-annotated would be offered again for
    // ever.
    private void StepOne(nome.Document d, Run r, int el) {
        var ctx = new nome.Context(d, el, r);
        nome.Expander fn = null;
        string tag = ctx.TagName();
        for (int i = 0; i < cfg.ExpanderName.Count; i++) {
            if (cfg.ExpanderName[i] == tag) {
                fn = cfg.ExpanderFn[i];
            }
        }
        nome.Answer a = fn == null ? nome.Answer.Declined_() : fn(ctx);
        if (!ctx.Live()) {
            a = nome.Answer.Declined_();
        }
        int flags = 0;
        if (a.Shadow.Length > 0) {
            flags |= nome.Expand.XaShadow();
        }
        if (a.Children.Length > 0) {
            flags |= nome.Expand.XaChildren();
        }
        if (a.State.Length > 0) {
            flags |= nome.Expand.XaState();
        }
        nome.Expand.XdApply(r.State, d.Nodes, d.Attrs, d.Text,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), el, flags,
            Utf8(a.Shadow), Utf8(a.Children), Utf8(a.State));
    }

    private static byte[] Utf8(string s) {
        return System.Text.Encoding.UTF8.GetBytes(s);
    }

    // The engine's registrations interned into a DOCUMENT'S text arena.
    //
    // PER DOCUMENT, NOT PER ENGINE: a registry row is a RUN IN THE CALLER'S TEXT
    // ARENA -- the same one the DOM interns tag names into -- so that comparing a
    // registration against an element is comparing two runs and nothing is copied
    // twice. A registry interned into an arena of its own compares against nothing.
    internal nome.Port.Cells RegistryFor(nome.Document d) {
        return InternRegistry(d.Text);
    }

    // The `<!--nome:registry …-->` that records what this engine's registry is, or
    // "" when there is nothing registered.
    //
    // BUILT THROUGH `annot/write-registry` rather than by joining strings, because a
    // name or a token may need escaping and the rule for that is SPEC §2.0.1's
    // closed list (D183, D184).
    internal string RegistryComment() {
        if (cfg.ExpanderFn.Count == 0) {
            return "";
        }
        var text = nome.Port.NewCells();
        nome.Port.Cells reg = InternRegistry(text);
        var outc = nome.Port.NewCells();
        nome.Annot.WriteRegistry(outc, reg, text);
        var sb = new System.Text.StringBuilder("<!--");
        for (int i = 0; i < nome.Port.CellsLen(outc); i++) {
            sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(outc, i)));
        }
        return sb.Append("-->").ToString();
    }

    // Every registration interned into one text arena, which is the one thing
    // `RegistryFor` and `RegistryComment` share -- and they must, or a document would
    // be expanded under one registry and record another.
    private nome.Port.Cells InternRegistry(nome.Port.Cells text) {
        var reg = nome.Port.NewCells();
        for (int i = 0; i < cfg.ExpanderName.Count; i++) {
            byte[] nb = Utf8(cfg.ExpanderName[i]);
            int tat = 0;
            int tspan = -1;
            if (cfg.ExpanderHasToken[i]) {
                byte[] tb = Utf8(cfg.ExpanderToken[i]);
                var both = new byte[nb.Length + tb.Length];
                System.Array.Copy(nb, 0, both, 0, nb.Length);
                System.Array.Copy(tb, 0, both, nb.Length, tb.Length);
                tat = nb.Length;
                tspan = tb.Length;
                nb = both;
            }
            nome.Registry.Register(reg, text, nb, 0,
                Utf8(cfg.ExpanderName[i]).Length, tat, tspan);
        }
        return reg;
    }

    // Parses a document. SPEC §2.0's stage 0 ends with an artefact that is
    // ordinary HTML text, and this is the half of it that turns text into a tree
    // -- the expansion loop itself is a later slice.
    /// <summary>Runs SPEC 2.2's loop and answers the `Projection` it settled
    /// on.</summary>
    ///
    /// THE LOOP IS THE HOST'S (SPEC 2.2.1, D824): TEXT is one of the five stages,
    /// shaping needs a font, and the pass is a loop over paragraphs a kin module
    /// cannot hold. kin owns the three stages in the middle, the comparison, the
    /// cap and the tie-break.
    ///
    /// AND TEXT IS NOT WIRED YET, stated rather than hidden: `lines` goes in empty.
    /// THREE ARENAS GO IN EMPTY ON PURPOSE -- `brk` empty means every box at its
    /// INITIAL break values, `flts` empty means no floats, `lines` empty is the
    /// TEXT gap.
    public nome.Projection Project(nome.Document d, nome.Medium given) {
        d.BoxTree(this);
        // THE PAGE `@page` MAKES OF THE MEDIUM (D959), laid out in its AREA: the
        // first page's width and height, and a left page's room after it.
        nome.Port.Cells geo = nome.Port.NewCells();
        d.PageGeometry(given, geo);
        nome.Medium m = new nome.Medium(
            nome.Port.CellsAt(geo, nome.Pagectx.PcxGeoAreaWidth()),
            nome.Port.CellsAt(geo, nome.Pagectx.PcxGeoAreaHeight()),
            nome.Port.CellsAt(geo, nome.Pagectx.PcxGeoStride() + nome.Pagectx.PcxGeoAreaHeight()),
            given.Mode, given.Dir);
        nome.Port.Cells facts = nome.Port.NewCells();
        nome.Port.Cells model = nome.Port.NewCells();
        d.LayoutFacts(this, facts, model);
        // EACH FLOAT'S `shape-outside` (D1032); see the Go host's `Project`.
        nome.Port.Cells shapes = d.FloatShapes(this, model);
        int rootBox = d.BoxTree(this);

        nome.Port.Cells frags = nome.Port.NewCells();
        nome.Port.Cells links = nome.Port.NewCells();
        nome.Port.Cells results = nome.Port.NewCells();
        nome.Port.Cells struts = nome.Port.NewCells();
        nome.Port.Cells pagefrags = nome.Port.NewCells();
        nome.Port.Cells pages = nome.Port.NewCells();
        nome.Port.Cells state = nome.Port.NewCells();
        nome.Port.Cells kidbuf = nome.Port.NewCells();
        nome.Port.Cells cands = nome.Port.NewCells();
        nome.Port.Cells tokens = nome.Port.NewCells();
        nome.Port.Cells intr = nome.Port.NewCells();
        nome.Port.Cells heights = nome.Port.NewCells();
        nome.Port.Cells flts = nome.Port.NewCells();
        nome.Port.Cells brk = nome.Port.NewCells();
        // AND THE BREAK VALUES (D887), which went in empty.
        d.BreakValues(brk);
        // AND CARRIED TO WHERE THEY CAN HAPPEN (D1068): a first child's
        // `break-before` and a last child's `break-after` are its container's
        // too (css-break-3 §3.1.1), which no host had ever applied.
        nome.Round.RdPropagateBreaks(d.BoxesArena(), d.BoxKidsArena(), facts, model,
            rootBox, brk);
        nome.Port.Cells lines = nome.Port.NewCells();
        nome.Port.Cells history = nome.Port.NewCells();
        // THE PAGE SIZES, an arena because `RdPageAvail`/`RdPageRoom` answer a
        // FALLBACK for any page it does not describe. One row is all a medium with
        // a first page and a rest needs.
        nome.Port.Cells sizes = nome.Port.NewCells();
        nome.Port.CellsPush(sizes, m.Inline);
        nome.Port.CellsPush(sizes, m.FirstRoom);
        // STAGE TWO OF THE FIVE, BEFORE THE THREE `rd-run` HOLDS (SPEC 2.2.1), and
        // it runs ONCE and not per round.
        nome.Port.Cells texts = nome.Port.NewCells();
        nome.Port.Cells runs = nome.Port.NewCells();
        nome.Port.Cells uni = nome.Port.NewCells();
        nome.Port.Cells atomics = nome.Port.NewCells();
        // ROUND 0 BREAKS AGAINST NO BANDS (P3.13 S4), and nothing is left over
        // from an earlier projection of this document.
        d.Bands = null;
        nome.Port.CellsDrop(d.AutoBlock, 0);
        d.TextPass(this, facts, model, lines, heights, texts, runs, uni, atomics,
            intr, m.Inline, m.Dir);
        // AND THE INTRINSIC SIZES FOLDED UP THE TREE (D938); the Go host's
        // comment has the rest.
        if (rootBox >= 0) {
            nome.Intrinsic.InFill(d.BoxesArena(), d.BoxKidsArena(), facts, model,
                intr, rootBox);
            // AND A `width: auto` INLINE-BLOCK SHRINKS TO FIT (D944); the Go
            // host's comment has the rest.
            // AND A FLEX ROW'S ITEMS ARE RESOLVED TO THEIR WIDTHS (D946).
            int flexed = nome.Round.RdFlexWidths(model, d.BoxesArena(), d.BoxKidsArena(), facts, intr, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), rootBox, m.Inline, m.Dir);
            // AND A GRID'S ITEMS ARE PLACED AND ITS COLUMNS SIZED (D951).
            int gridded = nome.Round.RdGridWidths(model, d.BoxesArena(), d.BoxKidsArena(), facts, intr, d.GridColumns(),
                nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), rootBox, m.Inline, m.Dir);
            // AND AGAIN WHILE A SHRUNK WIDTH MOVES (D967); the Go host's
            // comment has the rest.
            int moved = nome.Round.RdShrinkInlineBlocks(model, d.BoxesArena(), d.BoxKidsArena(), intr,
                nome.Port.NewCells(), rootBox, m.Inline, m.Dir) + flexed + gridded;
            for (int pass = 0; moved > 0 && pass < 4; pass++) {
                foreach (nome.Port.Cells a in new nome.Port.Cells[] {lines, heights, texts, runs, uni, atomics}) {
                    nome.Port.CellsDrop(a, 0);
                }
                d.TextPass(this, facts, model, lines, heights, texts, runs, uni, atomics, intr,
                    m.Inline, m.Dir);
                nome.Intrinsic.InFill(d.BoxesArena(), d.BoxKidsArena(), facts, model, intr, rootBox);
                moved = nome.Round.RdShrinkInlineBlocks(model, d.BoxesArena(), d.BoxKidsArena(), intr,
                    nome.Port.NewCells(), rootBox, m.Inline, m.Dir);
            }
        }
        // AND EVERY PERCENTAGE HEIGHT, against a DEFINITE containing block's
        // (D883), after the text pass's percentage paddings (D885).
        nome.Blocklayout.BmResolveBlocks(model, facts, d.BoxesArena(), d.BoxKidsArena(),
            rootBox, m.FirstRoom);

        int width = 0;
        int rounds = 0;
        int status = nome.Settle.SeRunning();
        // THE BANDS THE CURRENT TEXT WAS BROKEN AGAINST, and this round's
        // (P3.13 S4): each round derives every paragraph's float bands from
        // where its floats landed, and when they differ from the ones the
        // text used, the text is broken again before the next round --
        // feedback BETWEEN rounds, as SPEC 2.2.1 has it, never a stage
        // revisited inside one.
        nome.Port.Cells textBands = nome.Port.NewCells();
        // THE ROUNDS STILL TO RUN TO REACH THE WINNER (D1067): nought until the
        // loop stops on a CYCLE whose winner is not the round in hand, when it
        // runs on, pushing nothing, until the round in hand is the winner --
        // so the arenas below and the state `rd-absolute` reads are one round's.
        int chase = 0;
        nome.Port.Cells hist = nome.Port.NewCells();
        nome.Port.Cells hix = nome.Port.NewCells();
        nome.Port.Cells pins = nome.Port.NewCells();
        nome.Port.Cells next = nome.Port.NewCells();
        nome.Round.RdBandsBegin(hist, hix);
        nome.Port.Cells bands = nome.Port.NewCells();
        while (true) {
            // AND IT IS `rd-break` AND NOT `rd-run`: INDEPENDENT
            // IMPLEMENTATIONS OF ONE QUESTION (D685) -- the fill cannot split a
            // block, the token loop can.
            nome.Round.RdBreak(frags, links, results, struts, kidbuf, pagefrags,
                cands, tokens, intr, heights, pages, state,
                d.BoxesArena(), d.BoxKidsArena(), facts, model, flts, brk, lines,
                sizes, rootBox, m.Inline, m.NextRoom, m.Mode, m.Dir);
            // AND EACH PARAGRAPH'S BANDS, post-layout, from this round's
            // placements -- and one digest a box after the page assignments,
            // so a round whose bands moved is a round whose STATE moved,
            // which is what keeps `nome.settle` from calling a loop settled
            // while its text is stale.
            nome.Port.Cells rplaced = nome.Port.NewCells();
            nome.Round.RdPlacements(frags, links, pagefrags, sizes, m.Inline,
                m.NextRoom, rplaced);
            // READ THROUGH EACH PLACEMENT'S WINDOW (D1015): a paragraph split
            // across columns has pieces side by side on one page.
            nome.Port.Cells rwindows = nome.Port.NewCells();
            nome.Round.RdLineWindows(frags, rplaced, lines, heights, model, brk,
                nome.Port.NewCells(), rwindows);
            nome.Round.RdParaBands(frags, rplaced, d.BoxesArena(), d.BoxKidsArena(),
                facts, model, lines, rwindows, shapes, bands);
            // THE BANDS THE NEXT ROUND READS (D1069): this round's, with every pinned
            // paragraph's pin -- and where they would repeat an EARLIER round's, the
            // loop could never settle, so each paragraph that moves in that cycle is
            // pinned to the union of its rows over it (SPEC 2.2.1). The state's digest
            // is of these, and they are what the text is broken against.
            nome.Round.RdBandsNext(bands, hist, hix, pins, next);
            nome.Round.RdPushBandDigests(next, nome.Boxtree.BxCount(d.BoxesArena()),
                state);
            if (width == 0) {
                width = nome.Port.CellsLen(state);
            }
            rounds++;
            if (chase > 0) {
                chase--;
                if (chase == 0 || nome.Settle.SeHolds(history, width,
                        nome.Settle.SeWinner(history, width), state) == 1) {
                    break;
                }
            } else {
                nome.Settle.SePush(history, state, width);
                // THE ROUND THAT WOULD REPEAT THIS ONE IS PUSHED, NOT RUN (D1069): when
                // the bands the next round would read are the ones this round read, it is
                // this round again -- a round is a pure function of them -- so its state
                // goes in twice and the loop is settled without the second `rd-break`.
                if (nome.Settle.SeStatus(history, width) == nome.Settle.SeRunning()
                        && nome.Round.RdBandsSame(next, textBands) == 1) {
                    nome.Settle.SePush(history, state, width);
                    rounds++;
                }
                // THE CAP IS A NAMED ERROR AND NOT A SILENT STOP (SPEC 2.2):
                // only a loop still MOVING when the rounds run out reaches it.
                nome.Settle.SeCheckCap(history, width);
                status = nome.Settle.SeStatus(history, width);
                if (status == nome.Settle.SeSettled()) {
                    break;
                }
                if (status == nome.Settle.SeCycling()) {
                    if (nome.Settle.SeHolds(history, width,
                            nome.Settle.SeWinner(history, width), state) == 1) {
                        break;
                    }
                    chase = nome.Settle.SeCycleLength(history, width);
                }
            }
            // THE TEXT AGAIN, ONLY WHEN THE BANDS CHANGED: a document with no
            // float never pays for it. The pass is the same one the shrink
            // loop above re-runs, with the same arenas cleared, and the
            // intrinsic sizes folded again since the pass refills the
            // paragraphs' rows.
            if (nome.Round.RdBandsSame(next, textBands) == 0) {
                nome.Port.CellsDrop(textBands, 0);
                for (int i = 0; i < nome.Port.CellsLen(next); i++) {
                    nome.Port.CellsPush(textBands, nome.Port.CellsAt(next, i));
                }
                d.Bands = textBands;
                foreach (nome.Port.Cells a in new nome.Port.Cells[] {lines, heights, texts, runs, uni, atomics}) {
                    nome.Port.CellsDrop(a, 0);
                }
                d.TextPass(this, facts, model, lines, heights, texts, runs, uni, atomics, intr,
                    m.Inline, m.Dir);
                if (rootBox >= 0) {
                    nome.Intrinsic.InFill(d.BoxesArena(), d.BoxKidsArena(), facts, model, intr,
                        rootBox);
                }
            }
        }
        // THE WINNER IS A ROUND AND THE ANSWER IS ITS STATE (D825), and the arenas
        // are that round's (D1067): a cycling loop ran on above until it held it.
        int won = nome.Settle.SeWinner(history, width);
        nome.Port.Cells outp = nome.Port.NewCells();
        for (int i = 0; i < width; i++) {
            nome.Port.CellsPush(outp, nome.Port.CellsAt(history, won * width + i));
        }
        // WHERE EVERY FRAGMENT LANDED, from the arenas the last round left
        // behind. `RdPlacements` accumulates each parent's offset down the
        // path (D832).
        nome.Port.Cells placed = nome.Port.NewCells();
        nome.Round.RdPlacements(frags, links, pagefrags, sizes, m.Inline,
            m.NextRoom, placed);
        // AND WHICH LINES EACH PLACEMENT OF A PARAGRAPH HOLDS (D987).
        nome.Port.Cells windows = nome.Port.NewCells();
        nome.Round.RdLineWindows(frags, placed, lines, heights, model, brk,
            nome.Port.NewCells(), windows);
        // AND EACH MULTICOL PLACEMENT'S COLUMN RULES, on the same row (D1012).
        nome.Round.RdColumnRules(frags, links, facts, model, brk, placed, windows);
        // AND EVERY ATOMIC INLINE'S, inside its paragraph's (D927).
        nome.Round.RdPlaceAtomics(frags, placed, atomics, d.BoxesArena(), model,
            windows);
        // AND EVERY INLINE-BLOCK'S (D944); the Go host's comment has the rest.
        nome.Round.RdInlineBlocks(frags, links, results, struts, kidbuf, cands,
            nome.Port.NewCells(), d.BoxesArena(), d.BoxKidsArena(), facts, model, flts,
            brk, lines, intr, heights, placed, atomics, windows, m.Mode, m.Dir);
        // AND EVERY OUT-OF-FLOW BOX'S (P3.16); the Go host's comment has the rest.
        nome.Port.Cells fixedRows = nome.Port.NewCells();
        nome.Port.Cells absRows = nome.Port.NewCells();
        nome.Port.Cells posn = nome.Port.NewCells();
        nome.Port.Cells rel = nome.Port.NewCells();
        nome.Port.Cells relpct = nome.Port.NewCells();
        d.PositionedRows(fixedRows, absRows, posn, rel, relpct);
        if (nome.Port.CellsLen(fixedRows) > 0 || nome.Port.CellsLen(absRows) > 0) {
            nome.Port.Cells oof = nome.Port.NewCells();
            nome.Port.Cells oftok = nome.Port.NewCells();
            nome.Port.Cells poi = nome.Port.NewCells();
            nome.Port.Cells pob = nome.Port.NewCells();
            // THE STATIC POSITIONS FIRST (D942); the Go host's comment has the rest.
            nome.Round.RdStatics(frags, links, d.BoxesArena(), d.BoxKidsArena(), model,
                posn, lines, heights, facts, nome.Port.NewCells(), fixedRows, 0);
            nome.Round.RdFixed(frags, links, results, struts, kidbuf, oof, oftok,
                cands, poi, pob, d.BoxesArena(), d.BoxKidsArena(), facts, model,
                flts, brk, lines, intr, heights, fixedRows, sizes, nome.Port.CellsLen(pagefrags),
                m.Inline, m.NextRoom, m.Mode, m.Dir);
            nome.Round.RdPlaceOut(frags, links, oof, placed);
            nome.Round.RdStatics(frags, links, d.BoxesArena(), d.BoxKidsArena(), model,
                posn, lines, heights, facts, nome.Port.NewCells(), absRows, 1);
            nome.Round.RdAbsolute(frags, links, results, struts, kidbuf, oof, oftok,
                cands, poi, pob, nome.Port.NewCells(), d.BoxesArena(),
                d.BoxKidsArena(), facts, model, flts, brk, lines, intr, heights,
                absRows, posn, outp, m.Inline, m.FirstRoom, m.Mode, m.Dir);
            nome.Round.RdPlaceOut(frags, links, oof, placed);
        }
        // A PERCENTAGE OFFSET (D966) needs the containing block's laid-out size.
        nome.Round.RdRelPercent(rel, relpct, d.BoxesArena(), d.BoxKidsArena(), frags,
            model, placed, nome.Port.NewCells());
        // AND LAST, §9.4.3's SHIFT (D940).
        nome.Round.RdPlaceShift(d.BoxesArena(), d.BoxKidsArena(), rel,
            nome.Port.NewCells(), placed);
        // THE PAGE COUNT IS THE PAGE FRAGMENTS, one per page.
        return new nome.Projection(outp, width, nome.Port.CellsLen(pagefrags),
            rounds, status == nome.Settle.SeSettled(), frags, placed, windows, m.Mode,
            texts, runs, uni, m.Inline, m.FirstRoom, m.NextRoom, geo,
            nome.Round.RdProgression(m.Mode, m.Dir));
    }

    /// <summary>SPEC 8's `emit(projection) -> bytes`: a projection as a PDF
    /// file.</summary>
    ///
    /// THE LOOP OVER PAGES IS THE HOST'S, for the same reason the loop over rounds
    /// and the loop over paragraphs are (D208, D824): each page's display list is
    /// an arena, and a kin module cannot hold a collection of arenas.
    public byte[] Emit(nome.Projection p, nome.Document d) {
        // THE PAINT INPUTS ONCE (D1060), for both walks over the pages below.
        var paint = p.PaintInputsOf(this, d);
        nome.Port.Cells streams = nome.Port.NewCells();
        nome.Port.Cells index = nome.Port.NewCells();
        nome.Port.Cells sizes = nome.Port.NewCells();
        nome.Port.Cells ops = nome.Port.NewCells();
        // THE PICTURES, one row an image id. ONLY A JPEG IS GIVEN BYTES, because
        // only a JPEG passes through whole (SPEC 2.3).
        nome.Port.Cells imgbytes = nome.Port.NewCells();
        nome.Port.Cells images = nome.Port.NewCells();
        // ONE FILE'S BYTES ONCE (D929); see the Go host's emit.
        var seenRow = new System.Collections.Generic.Dictionary<string, int[]>();
        foreach (int el in d.ImageElements(this)) {
            foreach (int v in RowOf(seenRow, d.PictureOf(el), imgbytes)) {
                nome.Port.CellsPush(images, v);
            }
        }
        // AND THE BACKGROUND PICTURES AFTER THEM, in the same table: the two are
        // numbered from nought by two walks, so the backgrounds start at `bgBase`.
        int bgBase = d.ImageElements(this).Count;
        foreach (int el in d.BgImageElements(this)) {
            // EACH LAYER'S PICTURE, top first (D930).
            foreach (var ly in d.BgLayers(el)) {
                foreach (int v in RowOf(seenRow, ly.Image, imgbytes)) {
                    nome.Port.CellsPush(images, v);
                }
            }
        }
        // A TILE IS A TILING PATTERN (D856), which `pd-ops` records in
        // `patterns` -- one row a tile, across every page -- and `pd-file` writes.
        nome.Port.Cells patterns = nome.Port.NewCells();
        // AN OPACITY GROUP IS A FORM (D919), which `pd-ops` cuts out of the
        // page into `gforms` -- one row a group, across every page -- and its
        // bytes into `gbytes`, and `pd-body` writes as a transparency group.
        nome.Port.Cells gforms = nome.Port.NewCells();
        nome.Port.Cells gbytes = nome.Port.NewCells();
        for (int pg = 0; pg < p.Pages(); pg++) {
            nome.Port.Cells tape = nome.Port.NewCells();
            p.DisplayListWith(paint, pg, tape);
            // THE AREA IN ITS BOX (D959): flipped against the box less the top
            // margin, and moved right by the left one ahead of everything else.
            nome.Pdfdl.PdOps(tape, p.Flip(pg), images, bgBase, pg, patterns, ops,
                gforms, gbytes);
            nome.Port.Cells shift = nome.Port.NewCells();
            nome.Pdfdl.PdShift(shift, p.AreaLeft(pg));
            nome.Port.CellsPush(index, nome.Port.CellsLen(streams));
            nome.Port.CellsPush(index, nome.Port.CellsLen(shift) + nome.Port.CellsLen(ops));
            for (int i = 0; i < nome.Port.CellsLen(shift); i++) {
                nome.Port.CellsPush(streams, nome.Port.CellsAt(shift, i));
            }
            for (int i = 0; i < nome.Port.CellsLen(ops); i++) {
                nome.Port.CellsPush(streams, nome.Port.CellsAt(ops, i));
            }
            nome.Port.CellsPush(sizes, p.BoxWidth(pg));
            nome.Port.CellsPush(sizes, p.BoxHeight(pg));
        }
        // AND THE FONTS, one for each face a page drew a glyph in. THE WHOLE
        // FACE IS EMBEDDED AND NOT A SUBSET.
        // THE PAIRS ARE THE PROJECTION'S, which the TEXT stage wrote.
        nome.Port.Cells uni = p.UniPairs();
        // ONE `keep` PER FACE (D898): a glyph id means nothing outside its own
        // font, so each run's ids go to the face the tape says drew them.
        var keeps = new System.Collections.Generic.Dictionary<int, nome.Port.Cells>();
        var seen = new System.Collections.Generic.Dictionary<int,
            System.Collections.Generic.HashSet<int>>();
        // AND EVERY DISTINCT ALPHA BELOW 255, which the page's `/ExtGState` has
        // to declare so that `PdOps`' `/A128 gs` resolves.
        nome.Port.Cells alphas = nome.Port.NewCells();
        var seenAlpha = new System.Collections.Generic.HashSet<int>();
        for (int pg = 0; pg < p.Pages(); pg++) {
            nome.Port.Cells tape = nome.Port.NewCells();
            p.DisplayListWith(paint, pg, tape);
            int at = 0;
            int len = nome.Port.CellsLen(tape);
            while (at < len) {
                int op = nome.Displaylist.DlOp(tape, at);
                if (op == nome.Displaylist.DlFill()
                        || op == nome.Displaylist.DlGlyphs()) {
                    int word = op == nome.Displaylist.DlFill()
                        ? nome.Displaylist.DlFillColour(tape, at)
                        : nome.Displaylist.DlGlyphColour(tape, at);
                    int a = nome.Pdfdl.PdAlpha(word);
                    if (a < 255 && seenAlpha.Add(a)) {
                        nome.Port.CellsPush(alphas, a);
                    }
                }
                // A GROUP'S ALPHA IS A BYTE AND NOT A WORD, so it is put where
                // `pd-alpha` finds it.
                if (op == nome.Displaylist.DlGroup()) {
                    int ga = nome.Pdfdl.PdAlpha(nome.Displaylist.DlGroupAlpha(tape, at) << 24);
                    if (ga < 255 && seenAlpha.Add(ga)) {
                        nome.Port.CellsPush(alphas, ga);
                    }
                }
                if (nome.Displaylist.DlOp(tape, at) ==
                        nome.Displaylist.DlGlyphs()) {
                    int g = nome.Displaylist.DlGlyphCount(tape, at);
                    int gf = nome.Displaylist.DlGlyphFont(tape, at);
                    if (!keeps.ContainsKey(gf)) {
                        keeps[gf] = nome.Port.NewCells();
                        seen[gf] = new System.Collections.Generic.HashSet<int>();
                    }
                    for (int k = 0; k < g; k++) {
                        int id = nome.Displaylist.DlGlyphId(tape, at, k);
                        if (seen[gf].Add(id)) {
                            nome.Port.CellsPush(keeps[gf], id);
                        }
                    }
                }
                at = nome.Displaylist.DlNext(tape, at);
            }
        }
        // A DOCUMENT OF NO PAGES IS NO FILE, asked FIRST because the fonts are
        // written before `PdBody`.
        if (nome.Pdfdl.PdPages(index) <= 0) {
            return new byte[0];
        }
        nome.Port.Cells fbase = nome.Port.NewCells();
        nome.Port.Cells ftmp = nome.Port.NewCells();
        nome.Port.Cells buf = nome.Port.NewCells();
        nome.Port.Cells outp = nome.Port.NewCells();
        nome.Port.Cells xref = nome.Port.NewCells();
        nome.Port.Cells xobjects = nome.Port.NewCells();
        nome.Port.Cells flags = nome.Port.NewCells(), fbytes = nome.Port.NewCells(),
            flo = nome.Port.NewCells(), fdir = nome.Port.NewCells();
        nome.Port.Cells zout = nome.Port.NewCells(), ztmp = nome.Port.NewCells(),
            zst = nome.Port.NewCells(), zhead = nome.Port.NewCells();
        nome.Port.Cells zprev = nome.Port.NewCells(), zbest = nome.Port.NewCells(),
            ztoks = nome.Port.NewCells();
        nome.Pdfwrite.PwBegin(outp, xref);
        // EACH FACE A PAGE DREW EMBEDDED ONCE (D898), at its face's index in
        // `fonts`; a face nothing drew is -1. The Go host has the rest.
        nome.Port.Cells fonts = nome.Port.NewCells();
        for (int fi = 0; fi < d.FaceCount(); fi++) {
            if (!keeps.TryGetValue(fi, out nome.Port.Cells fkeep)
                    || nome.Port.CellsLen(fkeep) == 0) {
                nome.Port.CellsPush(fonts, -1);
                continue;
            }
            byte[] face = d.FaceBytes(fi);
            nome.Port.Cells sub = nome.Port.NewCells();
            foreach (byte fb in face) {
                nome.Port.CellsPush(sub, fb);
            }
            nome.Port.Cells fname = nome.Port.NewCells();
            foreach (byte fb in System.Text.Encoding.UTF8.GetBytes(
                         fi > 0 ? "Nome" + fi : "Nome")) {
                nome.Port.CellsPush(fname, fb);
            }
            nome.Port.Cells funi = nome.Port.NewCells();
            nome.Para.PaUniFace(uni, fi, funi);
            int obj = nome.Pdfdl.PdFont(face, sub, fkeep, fname, funi, 1, outp,
                xref, fbase, ftmp, flags, fbytes, flo, fdir, zout, ztmp, zst,
                zhead, zprev, zbest, ztoks);
            if (obj < 0) {
                return new byte[0];
            }
            nome.Port.CellsPush(fonts, obj);
        }
        while (nome.Port.CellsLen(fonts) > 0
                && nome.Port.CellsAt(fonts, nome.Port.CellsLen(fonts) - 1) < 0) {
            nome.Port.CellsDrop(fonts, nome.Port.CellsLen(fonts) - 1);
        }
        // AND THE LINKS (D956); the Go host's comment has the rest.
        nome.Port.Cells annots = nome.Port.NewCells();
        nome.Port.Cells abytes = nome.Port.NewCells();
        nome.Port.Cells placedLinks = nome.Port.NewCells();
        nome.Round.RdPlaceLinks(p.PlacedArena(), p.WindowsArena(), d.LinkRows,
            placedLinks);
        nome.Resources res = new nome.Resources(d.BaseURL());
        int lrows = nome.Port.CellsLen(placedLinks) / nome.Round.RdLinkStride();
        for (int r = 0; r < lrows; r++) {
            int at = r * nome.Round.RdLinkStride();
            int pg = nome.Port.CellsAt(placedLinks, at);
            string href = d.Attr(nome.Port.CellsAt(placedLinks, at + 1), "href").Trim();
            // A PLACE IN THIS DOCUMENT (D957); the Go host's comment has the rest.
            if (href.StartsWith("#")) {
                int q = d.PlacementOfId(p.PlacedArena(), href.Substring(1));
                if (q >= 0) {
                    nome.Port.Cells drect = nome.Port.NewCells();
                    nome.Link.LkFlip(drect, nome.Port.CellsAt(placedLinks, at + 2) + p.AreaLeft(pg), nome.Port.CellsAt(placedLinks, at + 3),
                        nome.Port.CellsAt(placedLinks, at + 4), nome.Port.CellsAt(placedLinks, at + 5), p.Flip(pg));
                    int tp = nome.Round.RdFpAt(p.PlacedArena(), q, nome.Round.RdFpPage());
                    int top = p.Flip(tp) - nome.Round.RdFpAt(p.PlacedArena(), q, nome.Round.RdFpBlock());
                    foreach (int v in new int[] {pg, nome.Link.LkGoto(), nome.Port.CellsAt(drect, 0), nome.Port.CellsAt(drect, 1),
                            nome.Port.CellsAt(drect, 2), nome.Port.CellsAt(drect, 3), tp, top}) {
                        nome.Port.CellsPush(annots, v);
                    }
                }
                continue;
            }
            string[] got = res.Resolve(href);
            if (got == null) {
                continue;
            }
            string u = got[0];
            nome.Port.Cells rect = nome.Port.NewCells();
            nome.Link.LkFlip(rect, nome.Port.CellsAt(placedLinks, at + 2) + p.AreaLeft(pg), nome.Port.CellsAt(placedLinks, at + 3),
                nome.Port.CellsAt(placedLinks, at + 4), nome.Port.CellsAt(placedLinks, at + 5), p.Flip(pg));
            byte[] ub = System.Text.Encoding.UTF8.GetBytes(u);
            foreach (int v in new int[] {pg, nome.Link.LkUri(), nome.Port.CellsAt(rect, 0), nome.Port.CellsAt(rect, 1),
                    nome.Port.CellsAt(rect, 2), nome.Port.CellsAt(rect, 3), nome.Port.CellsLen(abytes), ub.Length}) {
                nome.Port.CellsPush(annots, v);
            }
            foreach (byte ch in ub) {
                nome.Port.CellsPush(abytes, ch & 0xff);
            }
        }
        // AND THE OUTLINE (D958); the Go host's comment has the rest.
        nome.Port.Cells marks = nome.Port.NewCells();
        nome.Port.Cells mbytes = nome.Port.NewCells();
        var seenMark = new System.Collections.Generic.HashSet<int>();
        int nb = d.BoxCount(this);
        for (int b = 0; b < nb; b++) {
            int el = d.BoxAt(this, b, nome.Boxtree.BfEl());
            if (el < 0 || nome.Dom.NodeAt(d.Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()
                    || !seenMark.Add(el)) {
                continue;
            }
            if (!int.TryParse(d.Value(el, "bookmark-level").Trim(), out int level)) {
                continue;
            }
            if (level < 1) {
                continue;
            }
            int q = nome.Round.RdFirstPlacement(p.PlacedArena(), b);
            if (q < 0) {
                continue;
            }
            int state = d.Value(el, "bookmark-state").Trim() == "closed" ? nome.Bookmark.BoClosed() : nome.Bookmark.BoOpen();
            string title = d.BookmarkLabel(el);
            int tp = nome.Round.RdFpAt(p.PlacedArena(), q, nome.Round.RdFpPage());
            int top = p.Flip(tp) - nome.Round.RdFpAt(p.PlacedArena(), q, nome.Round.RdFpBlock());
            byte[] tbytes = System.Text.Encoding.UTF8.GetBytes(title);
            foreach (int v in new int[] {level, state, tp, top, nome.Port.CellsLen(mbytes), tbytes.Length}) {
                nome.Port.CellsPush(marks, v);
            }
            foreach (byte ch in tbytes) {
                nome.Port.CellsPush(mbytes, ch & 0xff);
            }
        }
        if (nome.Pdfdl.PdBody(streams, index, sizes, fonts, alphas, imgbytes,
                images, xobjects, buf, nome.Port.NewCells(), outp, xref, 1, zout,
                ztmp, zst, zhead, zprev, zbest, ztoks, patterns,
                nome.Port.NewCells(), gforms, gbytes, annots, abytes, marks, mbytes) < 0) {
            return new byte[0];
        }
        byte[] file = new byte[nome.Port.CellsLen(outp)];
        for (int i = 0; i < file.Length; i++) {
            file[i] = (byte) nome.Port.CellsAt(outp, i);
        }
        return file;
    }

    /// <summary>SPEC 8's `render(source, medium) -> bytes`: the whole engine in
    /// one call. A CONVENIENCE AND NOT A FIFTH STAGE.</summary>
    public byte[] Render(string source, nome.Medium m) {
        nome.Document d = Expand(source);
        d.Resolve(this);
        return Emit(Project(d, m), d);
    }

    /// <summary>One picture's row in `nome.pdfdl`'s image table, appending its
    /// stream (and a palette) to `imgbytes`. A picture the writer cannot draw
    /// exactly gets an EMPTY row, which `PdOps` reads as `not drawable`.</summary>
    /// <summary>`ImageRow`, with one file's bytes appended once (D929).</summary>
    static int[] RowOf(System.Collections.Generic.Dictionary<string, int[]> seen,
                       nome.Image im, nome.Port.Cells imgbytes) {
        if (im == null) return ImageRow(null, imgbytes);
        string key = im.Kind + "\u0000" + System.Convert.ToBase64String(im.Bytes);
        if (!seen.TryGetValue(key, out int[] r)) {
            r = ImageRow(im, imgbytes);
            seen[key] = r;
        }
        return r;
    }

    static int[] ImageRow(nome.Image im, nome.Port.Cells imgbytes) {
        int[] row = new int[nome.Pdfdl.PdImageStride()];
        if (im == null) {
            return row;
        }
        byte[] b = im.Bytes;
        if (im.Kind == "jpeg") {
            row[0] = nome.Port.CellsLen(imgbytes);
            row[1] = b.Length;
            row[2] = nome.Jpeg.JgWidth(b);
            row[3] = nome.Jpeg.JgHeight(b);
            row[4] = nome.Jpeg.JgComponents(b);
            row[5] = nome.Jpeg.JgInverted(b);
            row[6] = nome.Pdfdl.PdKindJpeg();
            row[7] = 8;
            foreach (byte v in b) {
                nome.Port.CellsPush(imgbytes, v);
            }
        } else if (im.Kind == "png") {
            // A PNG IS WHATEVER `pd-png-decode` MAKES OF IT (D855): its IDAT
            // as it stands, or decoded, with a soft mask beside either when
            // something is see-through.
            nome.Port.Cells z = nome.Port.NewCells();
            nome.Port.Cells mask = nome.Port.NewCells();
            int kind = nome.Pdfdl.PdPngDecode(b, nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), z, mask);
            if (kind < 0) {
                return row;
            }
            row[4] = nome.Pngread.PrColourChannels(b);
            row[6] = kind;
            row[0] = nome.Port.CellsLen(imgbytes);
            row[1] = nome.Port.CellsLen(z);
            row[2] = nome.Pngread.PrWidth(b);
            row[3] = nome.Pngread.PrHeight(b);
            row[7] = nome.Pngread.PrDepth(b);
            for (int i = 0; i < nome.Port.CellsLen(z); i++) {
                nome.Port.CellsPush(imgbytes, nome.Port.CellsAt(z, i));
            }
            int at = nome.Pngread.PrFind(b, nome.Pngread.PrTagPlte());
            if (at >= 0) {
                int n = nome.Pngread.PrChunkLen(b, at);
                row[8] = nome.Port.CellsLen(imgbytes);
                row[9] = n;
                for (int i = 0; i < n; i++) {
                    nome.Port.CellsPush(imgbytes, b[at + 8 + i]);
                }
            }
            if (nome.Port.CellsLen(mask) > 0) {
                row[10] = nome.Port.CellsLen(imgbytes);
                row[11] = nome.Port.CellsLen(mask);
                row[12] = nome.Pngread.PrAlphaDepth(b);
                for (int i = 0; i < nome.Port.CellsLen(mask); i++) {
                    nome.Port.CellsPush(imgbytes, nome.Port.CellsAt(mask, i));
                }
            }
        }
        return row;
    }

    public Document Expand(string source) {
        // THE REGISTRY COMMENT IS PREPENDED TO THE SOURCE rather than spliced into
        // the tree, because a comment is a NODE and building one by hand is DOM
        // surgery the parser already does correctly -- and because the comment then
        // travels with the document, which is the whole reason it is a comment and
        // not a field.
        string withRecord = RegistryComment() + source;
        byte[] b = System.Text.Encoding.UTF8.GetBytes(withRecord);
        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        var slotOf = nome.Port.NewCells();
        var st = nome.Port.NewCells();
        int root = nome.Tree.Build(b, nodes, attrs, text,
                                   nome.Port.NewCells(), st,
                                   nome.Port.NewCells(),
                                   nome.Port.NewCells());
        bool quirks = nome.Port.CellsAt(st, nome.Tree.StDocQuirks()) == 1;
        var d = new Document(nodes, attrs, text, slotOf, root, quirks, cfg);
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED, which is what the
        // staleness rule stands on.
        d.TakeRecord(RegistryComment().Length > 0);
        // AND THE RELEASE IS IN A `finally`, which is what makes the acquisitions a
        // LIFECYCLE rather than a convention: SPEC §2.0.2 says the run gives back
        // what an expander forgot, including when the run ends in an error.
        try {
            RunFixpoint(d);
        } finally {
            d.ReleaseAll();
        }
        // THE SLOTS ARE ASSIGNED BEFORE THE CASCADE, because `cc-collect` is
        // given the assignment: `::slotted` and every selector that crosses a
        // shadow boundary reads it, and an unassigned arena makes each of them
        // match nothing.
        // THE USER-AGENT SHADOW TREES FIRST (D859): `<details>`' §15.5.5.
        nome.Slots.UaShadows(d.Nodes, d.Attrs, d.Text);
        nome.Slots.Assign(d.SlotOf, d.Nodes, d.Attrs, d.Text);
        // THE CONFIG'S SHEETS FIRST, so that a user-agent sheet is in the
        // cascade before the document's own and loses to it on origin.
        for (int i = 0; i < cfg.SheetSrc.Count; i++) {
            d.AddSheetAt(cfg.SheetSrc[i], cfg.SheetOrigin[i], 0);
        }
        // AND THE ENCODING AND QUIRKS BLOCKS AFTER THEM, AT THE SAME ORIGIN --
        // `following those above`, which is what makes them win the ties they
        // exist to win. A standards-mode document never sees the quirks blocks at
        // all, which is what makes them a second sheet rather than a flag on the
        // first.
        if (IsVisualHebrew(cfg.Encoding)) {
            d.AddSheetAt(System.Text.Encoding.UTF8.GetBytes(EncodingSheet()),
                         0, 0);
        }
        if (quirks) {
            d.AddSheetAt(System.Text.Encoding.UTF8.GetBytes(QuirksSheet()),
                         0, 0);
        }
        // AND THE PRESENTATIONAL HINTS, at the AUTHOR origin and before any
        // author sheet -- the walk below is what adds those. Every selector in it
        // is wrapped in `:where()`, so every author rule beats it on specificity
        // and a tie with another zero goes to whichever came later, which is
        // always the author's.
        // THE HINTS REACH EVERY TREE (D859): they are about each element's
        // own attributes, wherever the element stands.
        d.AddSheetAt(System.Text.Encoding.UTF8.GetBytes(HintsSheet()),
                     nome.Cascade.OrAuthor(), 0).Tree = nome.Selectors.SelEveryTree();
        // AND THE LIST ATTRIBUTES' HINTS (D870), written per document.
        var lh = nome.Port.NewCells();
        if (nome.Counters.LhSheet(d.Nodes, d.Attrs, d.Text, lh) > 0) {
            var lhb = new byte[nome.Port.CellsLen(lh)];
            for (int i = 0; i < lhb.Length; i++) lhb[i] = (byte) nome.Port.CellsAt(lh, i);
            d.AddSheetAt(lhb, nome.Cascade.OrAuthor(), 0).Tree = nome.Selectors.SelEveryTree();
        }
        d.CollectSheets(this);
        d.Cascade(this);
        return d;
    }
}
