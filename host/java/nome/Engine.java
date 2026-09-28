package nome;

/// The embedder-facing entry point: SPEC §8's `Engine` and its `Config`.
///
/// SMALL, AND THE SAME SHAPE IN ALL FOUR LANGUAGES, allowing for spelling.
/// This is P7.1's first slice, and the shape it matches is `host/go/nome`'s --
/// an engine is a VALUE, its registry does not change after construction, and
/// that is what keeps expansion a pure function of (source, config).
///
/// WHAT IS NOT HERE YET IS ABSENT AND NOT STUBBED. The Go half's `Expand` is
/// stage 0 and stage 1 together: the source parsed, every registered custom
/// element expanded to a fixpoint, the stylesheets found and cascaded. This
/// half does the parse. So there is no `register` on the config -- an engine
/// that cannot be given an expander cannot be asked to run one, which is why
/// `expand` is an honest name for what this does rather than a promise it does
/// not keep. The expansion loop, the stylesheet walk and the cascade are the
/// next slices, and `bb embedders` prints which of SPEC §8.1's names have
/// arrived.
public final class Engine {
    /// A Config is what an embedder holds and hands to an engine. It carries
    /// nothing yet; it exists so that the shape is the same one the Go and
    /// Rust halves have, where the registry and the resolvers hang off it.
    public static final class Config {
        /// The viewport an `@media` condition is asked about. A print engine's
        /// medium is fixed for a render, which is why `nome.conds` marks rather
        /// than prunes (D216).
        public int viewportWidth;
        public int viewportHeight;
        public int rootFontSize;
        /// How many device pixels one CSS pixel is worth, at `ss-one` -- so
        /// 1000000 is a one-times device and 2000000 a two-times one.
        ///
        /// A PRINT ENGINE HAS ONE, and it is not one by default only because it
        /// is a render's property rather than a device's: a page going to a
        /// three-hundred-dot printer wants the picture a three-times screen
        /// would take, and the embedder is who knows which render this is.
        public int devicePixelRatio;
        /// The document's character encoding, as the Encoding Standard names it
        /// -- and it is the EMBEDDER'S to state, because by the time a document
        /// reaches `expand` it is already text. HTML makes one block of its
        /// rendering section conditional on this being ISO-8859-8.
        public String encoding = "";
        /// What a relative reference resolves against when the document names
        /// no `<base href>`. Carried for slice 3, which is what reads it.
        public String baseURL = "";

        /// SHEETS SUPPLIED HERE, before the document's own -- a user-agent
        /// sheet is the case that needs it: `head { display: none }` has to be
        /// in the cascade when the cascade runs.
        final java.util.List<byte[]> sheetSrc = new java.util.ArrayList<>();
        final java.util.List<Integer> sheetOrigin = new java.util.ArrayList<>();

        private Config() { }

        /// A stylesheet at an origin -- 0 for a user-agent sheet, 1 for a user
        /// sheet. An author sheet comes from the document.
        ///
        /// A CONFIG FROM `newConfig` ALREADY HAS ONE at origin 0: HTML's
        /// rendering section. A sheet added here follows it and, at the same
        /// origin, wins the ties -- which is what an embedder replacing one of
        /// its rules wants, and is document order doing the work rather than a
        /// special case.
        public Config sheet(String css, int origin) {
            sheetSrc.add(css.getBytes(
                java.nio.charset.StandardCharsets.UTF_8));
            sheetOrigin.add(origin);
            return this;
        }

        /// THE RESOLVERS, BY SCHEME, which is what the resolve phase fetches
        /// through (P7.1 slice 3). An engine with none reaches nothing, which
        /// is the honest default for a print engine: SPEC §5.1 says every
        /// scheme is the EMBEDDER's to provide, so `https` is not built in and
        /// a document that references one gets the `no resolver` outcome
        /// rather than a network call nobody asked for.
        final java.util.List<String> resolverScheme =
            new java.util.ArrayList<>();
        final java.util.List<nome.Resources.Resolver> resolverFn =
            new java.util.ArrayList<>();

        public Config resolver(String scheme, nome.Resources.Resolver fn) {
            resolverScheme.add(scheme);
            resolverFn.add(fn);
            return this;
        }
    }

    private final Config cfg;

    public Engine(Config cfg) {
        this.cfg = cfg;
    }

    /// A config with the defaults, which INCLUDE THE USER-AGENT SHEET because
    /// `display`'s initial value is `inline`: a document cascaded without one
    /// has no blocks in it, `<head>` renders and `<li>` is not a list item, so
    /// a config that omitted it would answer nonsense rather than answer less.
    /// An embedder that wants its own builds a bare `Config` instead, which is
    /// the only way to get none.
    public static Config newConfig() {
        Config c = new Config();
        c.viewportWidth = 800 * 64;
        c.viewportHeight = 600 * 64;
        c.rootFontSize = 16 * 64;
        c.devicePixelRatio = nome.Srcset.ssOne();
        return c.sheet(userAgentSheet(), 0);
    }

    /// HTML's rendering section as CSS text -- the bytes `nome.ua` holds,
    /// which every arm shares so that four cascades can be compared.
    ///
    /// THE FOUR SHEETS BELOW NEED NO CASCADE AND NO WALK, which is why they
    /// arrive before the rest of slice 2: each is a kin arena turned into a
    /// string, and kin's four arms already agree about the bytes. What the
    /// walk decides is WHERE they go -- the user-agent sheet first, the hints
    /// sheet at the author origin, the quirks and encoding sheets only when
    /// the document asks for them -- and that is still absent.
    ///
    /// It is public for the reason the Go half's is: an embedder replacing the
    /// sheet wants to read it first, and a test that wants a document with no
    /// sheet at all has to be able to say so by not asking for this one.
    public static String userAgentSheet() {
        return sheetText(0);
    }

    /// The five blocks of HTML's rendering section that apply only in quirks
    /// mode.
    ///
    /// A SECOND SHEET RATHER THAN A FLAG ON THE FIRST, because a condition on
    /// a whole block is what a second sheet IS: a standards-mode document
    /// never sees these at all.
    public static String quirksSheet() {
        return sheetText(1);
    }

    /// The six blocks that are presentational hints, with every selector
    /// wrapped in `:where()`.
    ///
    /// AT THE AUTHOR ORIGIN AND NOT THE UA ONE, which is HTML's own sentence:
    /// an `<img align=left>` must lose to an author's `img { float: none }`,
    /// and zero is the smallest specificity there is.
    public static String hintsSheet() {
        return sheetText(2);
    }

    /// The one block that applies only when the document's encoding is
    /// ISO-8859-8 -- visual-order Hebrew, whose bytes are already in display
    /// order, so the bidi algorithm must not reorder them a second time.
    public static String encodingSheet() {
        return sheetText(3);
    }

    /// One of the four, as text. THE ARENA IS FILLED AND THEN READ AS BYTES,
    /// which is what the Go half does: `ua-fill` answers how many cells it
    /// wrote and every cell is one byte of ASCII.
    private static String sheetText(int which) {
        nome.Port.Cells cs = nome.Port.newCells();
        int n = 0;
        if (which == 0) {
            n = nome.Ua.uaFill(cs);
        } else if (which == 1) {
            n = nome.Ua.quirksFill(cs);
        } else if (which == 2) {
            n = nome.Ua.hintsFill(cs);
        } else {
            n = nome.Ua.encodingFill(cs);
        }
        byte[] b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) nome.Port.cellsAt(cs, i);
        }
        return new String(b, java.nio.charset.StandardCharsets.UTF_8);
    }

    /// SPEC §8's stage 1: the source parsed into a document.
    ///
    /// THE PARSER STATE IS KEPT, not thrown away -- `nome.tree` writes the
    /// document's quirks mode into it while parsing, and a caller that handed
    /// `build` a fresh arena and dropped it on the floor is why five blocks of
    /// HTML's rendering section had nothing to ask (D-note in the Go half).
    public Document expand(String source) {
        byte[] b = source.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells slotOf = nome.Port.newCells();
        nome.Port.Cells st = nome.Port.newCells();
        int root = nome.Tree.build(b, nodes, attrs, text,
                                  nome.Port.newCells(), st,
                                  nome.Port.newCells(),
                                  nome.Port.newCells());
        boolean quirks =
            nome.Port.cellsAt(st, nome.Tree.stDocQuirks()) == 1;
        Document d = new Document(nodes, attrs, text, slotOf, root, quirks,
                                  cfg);
        // THE SLOTS ARE ASSIGNED BEFORE THE CASCADE, because `cc-collect` is
        // given the assignment: `::slotted` and every selector that crosses a
        // shadow boundary reads it, and an unassigned arena makes each of them
        // match nothing. The Go half does it after the expansion fixpoint, for
        // the same reason -- a slot's assignment is a function of the tree.
        nome.Slots.assign(d.slotOf, d.nodes, d.attrs, d.text);
        // THE CONFIG'S SHEETS FIRST, so that a user-agent sheet is in the
        // cascade before the document's own and loses to it on origin.
        for (int i = 0; i < cfg.sheetSrc.size(); i++) {
            d.addSheetAt(cfg.sheetSrc.get(i), cfg.sheetOrigin.get(i), 0);
        }
        // AND THE ENCODING AND QUIRKS BLOCKS AFTER THEM, AT THE SAME ORIGIN --
        // `following those above`, which is what makes them win the ties they
        // exist to win. A standards-mode document never sees the quirks blocks
        // at all, which is what makes them a second sheet rather than a flag on
        // the first.
        if (isVisualHebrew(cfg.encoding)) {
            d.addSheetAt(encodingSheet().getBytes(
                java.nio.charset.StandardCharsets.UTF_8), 0, 0);
        }
        if (quirks) {
            d.addSheetAt(quirksSheet().getBytes(
                java.nio.charset.StandardCharsets.UTF_8), 0, 0);
        }
        // AND THE PRESENTATIONAL HINTS, at the AUTHOR origin and before any
        // author sheet -- the walk below is what adds those. Every selector in
        // it is wrapped in `:where()`, so every author rule beats it on
        // specificity and a tie with another zero goes to whichever came later,
        // which is always the author's.
        d.addSheetAt(hintsSheet().getBytes(
            java.nio.charset.StandardCharsets.UTF_8),
            nome.Cascade.orAuthor(), 0);
        d.collectSheets(this);
        d.cascade(this);
        return d;
    }

    /// Whether an encoding name is ISO-8859-8 -- visual-order Hebrew.
    ///
    /// THE CANONICAL NAME AND NOT A LABEL. The Encoding Standard gives this
    /// encoding half a dozen labels, and resolving one to the other is a table
    /// that belongs with whoever DECODED the bytes, which is not nome: by the
    /// time a document reaches `expand` it is already text.
    private static boolean isVisualHebrew(String name) {
        return name != null && name.equalsIgnoreCase("ISO-8859-8");
    }
}
