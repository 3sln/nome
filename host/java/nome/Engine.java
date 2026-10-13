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
        /**
         * The JOB SETTINGS (SPEC 5.5), by kind, as the EMBEDDER named them.
         *
         * ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC 5.5 spells out:
         * a setting is read through the port by a call that takes only its own
         * name, so nothing can hand one down the call graph.
         */
        final java.util.Map<Integer, Integer> settings =
            new java.util.LinkedHashMap<>();

        /**
         * A job setting BY THE NAME AN EMBEDDER WOULD USE -- SPEC 2.2, 2.3,
         * 12.2. `setting("conformance", "PDF/A-2a")`,
         * `setting("duplex", "flip-long-edge")`, `setting("n-up", "4")`.
         *
         * ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level,
         * because that is how a conformance claim is written down.
         */
        public Config setting(String name, String value) {
            settings.putAll(settingNamed(name, value));
            return this;
        }

        /**
         * What this config says a setting is, or the port's answer when it says
         * nothing.
         *
         * WORTH EXPOSING because a spelling that parsed to the wrong number is
         * otherwise invisible until something reads the setting -- and nothing
         * does yet (P7.7's second leaf).
         */
        public int settingOf(int kind) {
            Integer had = settings.get(kind);
            return had != null ? had.intValue() : nome.Port.settingOf(kind);
        }

        /**
         * The one place the EMBEDDER'S SPELLINGS live.
         *
         * WHY HERE AND NOT IN KIN: a spelling is a fact about how people write
         * things down, and the core holds numbers. `PDF/A-2a` is two numbers and
         * `flip-long-edge` is one, and WHICH numbers is `nome.conform`'s and
         * `nome.extension`'s business -- so this maps words to those modules'
         * own constants and owns no values of its own. D809.
         */
        private static java.util.Map<Integer, Integer> settingNamed(
                String name, String value) {
            java.util.Map<Integer, Integer> out =
                new java.util.LinkedHashMap<>();
            switch (name) {
            // THE CONFORMANCE CLAIM IS TWO SETTINGS IN ONE WORD, because that
            // is how it is written down: `PDF/A-2a` is a part AND a level, and
            // there is no such document as `level a` on its own.
            case "conformance": {
                int part, level;
                switch (value) {
                case "none":     part = nome.Conform.cnNoPart();
                                 level = nome.Conform.cnLevelB(); break;
                case "PDF/A-1b": part = nome.Conform.cnPdfa1();
                                 level = nome.Conform.cnLevelB(); break;
                case "PDF/A-1a": part = nome.Conform.cnPdfa1();
                                 level = nome.Conform.cnLevelA(); break;
                case "PDF/A-2b": part = nome.Conform.cnPdfa2();
                                 level = nome.Conform.cnLevelB(); break;
                case "PDF/A-2u": part = nome.Conform.cnPdfa2();
                                 level = nome.Conform.cnLevelU(); break;
                case "PDF/A-2a": part = nome.Conform.cnPdfa2();
                                 level = nome.Conform.cnLevelA(); break;
                case "PDF/A-3b": part = nome.Conform.cnPdfa3();
                                 level = nome.Conform.cnLevelB(); break;
                case "PDF/A-3u": part = nome.Conform.cnPdfa3();
                                 level = nome.Conform.cnLevelU(); break;
                case "PDF/A-3a": part = nome.Conform.cnPdfa3();
                                 level = nome.Conform.cnLevelA(); break;
                default: throw refused(value, "conformance claim",
                    "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, PDF/A-2u, PDF/A-2a, "
                    + "PDF/A-3b, PDF/A-3u, PDF/A-3a");
                }
                out.put(nome.Settings.skProfilePart(), part);
                out.put(nome.Settings.skProfileLevel(), level);
                return out;
            }
            // AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A: a document
            // may claim both, one, or neither.
            case "pdf-ua":
                if (value.equals("yes")) {
                    out.put(nome.Settings.skProfileUa(), 1);
                    return out;
                }
                if (value.equals("no")) {
                    out.put(nome.Settings.skProfileUa(), 0);
                    return out;
                }
                throw refused(value, "PDF/UA claim", "yes, no");
            case "duplex":
                if (value.equals("simplex")) {
                    out.put(nome.Settings.skDuplex(),
                            nome.Extension.xnDuplexSimplex());
                    return out;
                }
                if (value.equals("flip-short-edge")) {
                    out.put(nome.Settings.skDuplex(),
                            nome.Extension.xnDuplexShort());
                    return out;
                }
                if (value.equals("flip-long-edge")) {
                    out.put(nome.Settings.skDuplex(),
                            nome.Extension.xnDuplexLong());
                    return out;
                }
                throw refused(value, "duplex setting",
                              "simplex, flip-short-edge, flip-long-edge");
            case "imposition":
                if (value.equals("cut")) {
                    out.put(nome.Settings.skMode(), nome.Impose.imCut());
                    return out;
                }
                if (value.equals("fold")) {
                    out.put(nome.Settings.skMode(), nome.Impose.imFold());
                    return out;
                }
                throw refused(value, "imposition", "cut, fold");
            case "extensions":
                if (value.equals("on")) {
                    out.put(nome.Settings.skExtensions(),
                            nome.Extension.xnOn());
                    return out;
                }
                if (value.equals("off")) {
                    out.put(nome.Settings.skExtensions(),
                            nome.Extension.xnOff());
                    return out;
                }
                throw refused(value, "extensions setting", "on, off");
            // A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range
            // is `nome.settings`' own: `skHolds` is the authority.
            case "n-up": {
                int n;
                try { n = Integer.parseInt(value); }
                catch (NumberFormatException e) { n = -1; }
                if (nome.Settings.skHolds(nome.Settings.skUp(), n) != 1) {
                    throw new IllegalArgumentException("`" + value + "` is not a "
                        + "number of page boxes nome will put on one side of a "
                        + "sheet -- it takes "
                        + nome.Settings.skLeast(nome.Settings.skUp()) + " to "
                        + nome.Settings.skMost(nome.Settings.skUp())
                        + ". Beyond that a page box is a thumbnail, and a caller "
                        + "that wants thumbnails wants an image.");
                }
                out.put(nome.Settings.skUp(), n);
                return out;
            }
            }
            throw new IllegalArgumentException("`" + name + "` is not a setting "
                + "nome has. It has: conformance, pdf-ua, duplex, imposition, "
                + "extensions, n-up.");
        }

        private static IllegalArgumentException refused(String value, String what,
                                                        String allowed) {
            return new IllegalArgumentException("`" + value + "` is not a " + what
                + " nome knows. Say one of: " + allowed + ". A spelling nome does "
                + "not recognise is an error rather than a default, because the "
                + "alternative is a document that looks finished.");
        }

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

        /// THE REGISTRY, WHICH DOES NOT CHANGE AFTER CONSTRUCTION (P7.1 slice
        /// 5): an engine is a VALUE, and that is what keeps expansion a pure
        /// function of (source, config). An engine with no registry has nothing
        /// to expand, which is why `expand` was an honest name for the parse
        /// before this arrived.
        final java.util.List<String> expanderName =
            new java.util.ArrayList<>();
        final java.util.List<String> expanderToken =
            new java.util.ArrayList<>();
        final java.util.List<Boolean> expanderHasToken =
            new java.util.ArrayList<>();
        final java.util.List<nome.Expander> expanderFn =
            new java.util.ArrayList<>();

        /// WHERE AN EXPANDER'S `acquire` GOES -- SPEC §2.0.2. None registered
        /// is not an error: it is a component asking for something this embedder
        /// does not supply, and `acquire` answers null.
        nome.Provider provider;

        public Config provider(nome.Provider p) {
            this.provider = p;
            return this;
        }

        /// An expander for a tag name.
        ///
        /// AND IT IS `expander` AND NOT `register`, because the Go half's is:
        /// the two surfaces are compared name for name (`bb embedders`), and a
        /// method that meant the same thing under another spelling is exactly
        /// the drift that gate exists to catch.
        public Config expander(String tag, nome.Expander fn) {
            expanderName.add(tag);
            expanderToken.add("");
            expanderHasToken.add(false);
            expanderFn.add(fn);
            return this;
        }

        /// The same, with a TOKEN -- the version marker SPEC §2.0.1 lets a
        /// registration carry, which is what makes a document's record say
        /// which build expanded it.
        ///
        /// A NEGATIVE SPAN IS NO TOKEN, which is not the same as an empty one:
        /// `register(tag, fn)` records no token and `register(tag, "", fn)`
        /// records an empty one, and the document's comment tells them apart.
        public Config expander(String tag, String token, nome.Expander fn) {
            expanderName.add(tag);
            expanderToken.add(token);
            expanderHasToken.add(true);
            expanderFn.add(fn);
            return this;
        }
    }

    private final Config cfg;

    /**
     * AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC 5.5's
     * mechanism: a setting is read through the port by a call that takes only its
     * own name, so nothing hands one down the call graph -- the host installs it
     * where the port can see it. The last engine built wins, which 5.5 says
     * plainly: an embedder that wants two configurations at once wants two
     * threads.
     */
    public Engine(Config cfg) {
        for (java.util.Map.Entry<Integer, Integer> e : cfg.settings.entrySet()) {
            nome.Port.installSetting(e.getKey().intValue(),
                                     e.getValue().intValue(), true);
        }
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
    /**
     * Runs SPEC 2.2's loop and answers the `Projection` it settled on.
     *
     * THE LOOP IS THE HOST'S (SPEC 2.2.1, D824): TEXT is one of the five stages,
     * shaping needs a font, and the pass is a loop over paragraphs a kin module
     * cannot hold -- so no kin function can run a whole round. kin owns the three
     * stages in the middle, the comparison, the cap and the tie-break.
     *
     * AND TEXT IS NOT WIRED YET, stated rather than hidden: `lines` goes in empty,
     * so a paragraph contributes no line boxes. A document of BLOCKS is unaffected.
     *
     * THREE ARENAS GO IN EMPTY ON PURPOSE: `brk` empty means every box at its
     * INITIAL break values, which `blBreakAt` answers by reading off the end
     * deliberately; `flts` empty means no floats; `lines` empty is the TEXT gap.
     */
    public nome.Projection project(nome.Document d, nome.Medium given) {
        d.boxTree(this);
        // THE PAGE `@page` MAKES OF THE MEDIUM (D959), laid out in its AREA: the
        // first page's width and height, and a left page's room after it.
        nome.Port.Cells geo = nome.Port.newCells();
        d.pageGeometry(given, geo);
        nome.Medium m = new nome.Medium(
            nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoAreaWidth()),
            nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoAreaHeight()),
            nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoStride() + nome.Pagectx.pcxGeoAreaHeight()),
            given.mode, given.dir);
        nome.Port.Cells facts = nome.Port.newCells();
        nome.Port.Cells model = nome.Port.newCells();
        d.layoutFacts(this, facts, model);
        // EACH FLOAT'S `shape-outside` (D1032); see the Go host's `Project`.
        nome.Port.Cells shapes = d.floatShapes(this, model);
        int rootBox = d.boxTree(this);

        nome.Port.Cells frags = nome.Port.newCells();
        nome.Port.Cells links = nome.Port.newCells();
        nome.Port.Cells results = nome.Port.newCells();
        nome.Port.Cells struts = nome.Port.newCells();
        nome.Port.Cells pagefrags = nome.Port.newCells();
        nome.Port.Cells pages = nome.Port.newCells();
        nome.Port.Cells state = nome.Port.newCells();
        nome.Port.Cells kidbuf = nome.Port.newCells();
        nome.Port.Cells cands = nome.Port.newCells();
        nome.Port.Cells tokens = nome.Port.newCells();
        nome.Port.Cells intr = nome.Port.newCells();
        nome.Port.Cells heights = nome.Port.newCells();
        nome.Port.Cells flts = nome.Port.newCells();
        nome.Port.Cells brk = nome.Port.newCells();
        // AND THE BREAK VALUES (D887), which went in empty.
        d.breakValues(brk);
        // AND CARRIED TO WHERE THEY CAN HAPPEN (D1068): a first child's
        // `break-before` and a last child's `break-after` are its container's
        // too (css-break-3 §3.1.1), which no host had ever applied.
        nome.Round.rdPropagateBreaks(d.boxesArena(), d.boxKidsArena(), facts, model,
            rootBox, brk);
        nome.Port.Cells lines = nome.Port.newCells();
        nome.Port.Cells history = nome.Port.newCells();
        // THE PAGE SIZES, an arena rather than two numbers because `rdPageAvail`
        // and `rdPageRoom` answer a FALLBACK for any page the arena does not
        // describe. ONE ROW is all a medium with a first page and a rest needs.
        nome.Port.Cells sizes = nome.Port.newCells();
        nome.Port.cellsPush(sizes, m.inline);
        nome.Port.cellsPush(sizes, m.firstRoom);
        // STAGE TWO OF THE FIVE, BEFORE THE THREE `rd-run` HOLDS (SPEC 2.2.1). It
        // runs ONCE and not per round: a paragraph's lines depend on the box tree
        // and the cascade and on neither the pages nor the previous round.
        nome.Port.Cells texts = nome.Port.newCells();
        nome.Port.Cells runs = nome.Port.newCells();
        nome.Port.Cells uni = nome.Port.newCells();
        nome.Port.Cells atomics = nome.Port.newCells();
        // ROUND 0 BREAKS AGAINST NO BANDS (P3.13 S4), and nothing is left over
        // from an earlier projection of this document.
        d.bands = null;
        d.autoBlock = null;
        d.textPass(this, facts, model, lines, heights, texts, runs, uni,
            atomics, intr, m.inline, m.dir);
        // AND THE INTRINSIC SIZES FOLDED UP THE TREE (D938); the Go host's
        // comment has the rest.
        if (rootBox >= 0) {
            nome.Intrinsic.inFill(d.boxesArena(), d.boxKidsArena(), facts, model,
                intr, rootBox);
            // AND A `width: auto` INLINE-BLOCK SHRINKS TO FIT (D944); the Go
            // host's comment has the rest.
            // AND A FLEX ROW'S ITEMS ARE RESOLVED TO THEIR WIDTHS (D946).
            int flexed = nome.Round.rdFlexWidths(model, d.boxesArena(), d.boxKidsArena(), facts, intr, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), rootBox, m.inline, m.dir);
            // AND A GRID'S ITEMS ARE PLACED AND ITS COLUMNS SIZED (D951).
            int gridded = nome.Round.rdGridWidths(model, d.boxesArena(), d.boxKidsArena(), facts, intr, d.gridColumns(),
                nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), rootBox, m.inline, m.dir);
            // AND AGAIN WHILE A SHRUNK WIDTH MOVES (D967); the Go host's
            // comment has the rest.
            int moved = nome.Round.rdShrinkInlineBlocks(model, d.boxesArena(), d.boxKidsArena(), intr,
                nome.Port.newCells(), rootBox, m.inline, m.dir) + flexed + gridded;
            for (int pass = 0; moved > 0 && pass < 4; pass++) {
                for (nome.Port.Cells a : new nome.Port.Cells[] {lines, heights, texts, runs, uni, atomics}) {
                    nome.Port.cellsDrop(a, 0);
                }
                d.textPass(this, facts, model, lines, heights, texts, runs, uni, atomics, intr,
                    m.inline, m.dir);
                nome.Intrinsic.inFill(d.boxesArena(), d.boxKidsArena(), facts, model, intr, rootBox);
                moved = nome.Round.rdShrinkInlineBlocks(model, d.boxesArena(), d.boxKidsArena(), intr,
                    nome.Port.newCells(), rootBox, m.inline, m.dir);
            }
        }
        // AND EVERY PERCENTAGE HEIGHT, against a DEFINITE containing block's
        // (D883), after the text pass's percentage paddings (D885).
        nome.Blocklayout.bmResolveBlocks(model, facts, d.boxesArena(), d.boxKidsArena(),
            rootBox, m.firstRoom);

        int width = 0;
        int rounds = 0;
        int status = nome.Settle.seRunning();
        // THE BANDS THE CURRENT TEXT WAS BROKEN AGAINST, and this round's
        // (P3.13 S4): each round derives every paragraph's float bands from
        // where its floats landed, and when they differ from the ones the
        // text used, the text is broken again before the next round --
        // feedback BETWEEN rounds, as SPEC 2.2.1 has it, never a stage
        // revisited inside one.
        nome.Port.Cells textBands = nome.Port.newCells();
        nome.Port.Cells bands = nome.Port.newCells();
        // THE ROUNDS STILL TO RUN TO REACH THE WINNER (D1067): nought until the
        // loop stops on a CYCLE whose winner is not the round in hand, when it
        // runs on, pushing nothing, until the round in hand is the winner --
        // so the arenas below and the state `rd-absolute` reads are one round's.
        int chase = 0;
        nome.Port.Cells hist = nome.Port.newCells();
        nome.Port.Cells hix = nome.Port.newCells();
        nome.Port.Cells pins = nome.Port.newCells();
        nome.Port.Cells next = nome.Port.newCells();
        nome.Round.rdBandsBegin(hist, hix);
        while (true) {
            // AND IT IS `rd-break` AND NOT `rd-run`: the two are INDEPENDENT
            // IMPLEMENTATIONS OF ONE QUESTION (D685) -- `rd-run` fills finished
            // blocks into fragmentainers and cannot split a block, `rd-break`
            // calls layout with a page's ROOM and takes the token.
            nome.Round.rdBreak(frags, links, results, struts, kidbuf, pagefrags,
                cands, tokens, intr, heights, pages, state,
                d.boxesArena(), d.boxKidsArena(), facts, model, flts, brk, lines,
                sizes, rootBox, m.inline, m.nextRoom, m.mode, m.dir);
            // AND EACH PARAGRAPH'S BANDS, post-layout, from this round's
            // placements -- and one digest a box after the page assignments,
            // so a round whose bands moved is a round whose STATE moved,
            // which is what keeps `nome.settle` from calling a loop settled
            // while its text is stale.
            nome.Port.Cells rplaced = nome.Port.newCells();
            nome.Round.rdPlacements(frags, links, pagefrags, sizes, m.inline,
                m.nextRoom, rplaced);
            // READ THROUGH EACH PLACEMENT'S WINDOW (D1015): a paragraph split
            // across columns has pieces side by side on one page.
            nome.Port.Cells rwindows = nome.Port.newCells();
            nome.Round.rdLineWindows(frags, rplaced, lines, heights, model, brk,
                nome.Port.newCells(), rwindows);
            nome.Round.rdParaBands(frags, rplaced, d.boxesArena(), d.boxKidsArena(),
                facts, model, lines, rwindows, shapes, bands);
            // THE BANDS THE NEXT ROUND READS (D1069): this round's, with every pinned
            // paragraph's pin -- and where they would repeat an EARLIER round's, the
            // loop could never settle, so each paragraph that moves in that cycle is
            // pinned to the union of its rows over it (SPEC 2.2.1). The state's digest
            // is of these, and they are what the text is broken against.
            nome.Round.rdBandsNext(bands, hist, hix, pins, next);
            nome.Round.rdPushBandDigests(next, nome.Boxtree.bxCount(d.boxesArena()),
                state);
            if (width == 0) {
                width = nome.Port.cellsLen(state);
            }
            rounds++;
            if (chase > 0) {
                chase--;
                if (chase == 0 || nome.Settle.seHolds(history, width,
                        nome.Settle.seWinner(history, width), state) == 1) {
                    break;
                }
            } else {
                nome.Settle.sePush(history, state, width);
                // THE ROUND THAT WOULD REPEAT THIS ONE IS PUSHED, NOT RUN (D1069): when
                // the bands the next round would read are the ones this round read, it is
                // this round again -- a round is a pure function of them -- so its state
                // goes in twice and the loop is settled without the second `rd-break`.
                if (nome.Settle.seStatus(history, width) == nome.Settle.seRunning()
                        && nome.Round.rdBandsSame(next, textBands) == 1) {
                    nome.Settle.sePush(history, state, width);
                    rounds++;
                }
                // THE CAP IS A NAMED ERROR AND NOT A SILENT STOP (SPEC 2.2):
                // only a loop still MOVING when the rounds run out reaches it.
                // Its behaviour is gated in `settletest`.
                nome.Settle.seCheckCap(history, width);
                status = nome.Settle.seStatus(history, width);
                if (status == nome.Settle.seSettled()) {
                    break;
                }
                if (status == nome.Settle.seCycling()) {
                    if (nome.Settle.seHolds(history, width,
                            nome.Settle.seWinner(history, width), state) == 1) {
                        break;
                    }
                    chase = nome.Settle.seCycleLength(history, width);
                }
            }
            // THE TEXT AGAIN, ONLY WHEN THE BANDS CHANGED: a document with no
            // float never pays for it. The pass is the same one the shrink
            // loop above re-runs, with the same arenas cleared, and the
            // intrinsic sizes folded again since the pass refills the
            // paragraphs' rows.
            if (nome.Round.rdBandsSame(next, textBands) == 0) {
                nome.Port.cellsDrop(textBands, 0);
                for (int i = 0; i < nome.Port.cellsLen(next); i++) {
                    nome.Port.cellsPush(textBands, nome.Port.cellsAt(next, i));
                }
                d.bands = textBands;
                for (nome.Port.Cells a : new nome.Port.Cells[] {lines, heights, texts, runs, uni, atomics}) {
                    nome.Port.cellsDrop(a, 0);
                }
                d.textPass(this, facts, model, lines, heights, texts, runs, uni, atomics, intr,
                    m.inline, m.dir);
                if (rootBox >= 0) {
                    nome.Intrinsic.inFill(d.boxesArena(), d.boxKidsArena(), facts, model, intr,
                        rootBox);
                }
            }
        }
        // THE WINNER IS A ROUND AND THE ANSWER IS ITS STATE, and the arenas are
        // that round's (D1067): a settled loop's rounds all hold one state
        // (D825), and a cycling one ran on above until it held the winner's.
        int won = nome.Settle.seWinner(history, width);
        nome.Port.Cells out = nome.Port.newCells();
        for (int i = 0; i < width; i++) {
            nome.Port.cellsPush(out, nome.Port.cellsAt(history, won * width + i));
        }
        // WHERE EVERY FRAGMENT LANDED, from the arenas the last round left
        // behind. `rdPlacements` accumulates each parent's offset down the
        // path (D832).
        nome.Port.Cells placed = nome.Port.newCells();
        nome.Round.rdPlacements(frags, links, pagefrags, sizes, m.inline,
            m.nextRoom, placed);
        // AND WHICH LINES EACH PLACEMENT OF A PARAGRAPH HOLDS (D987).
        nome.Port.Cells windows = nome.Port.newCells();
        nome.Round.rdLineWindows(frags, placed, lines, heights, model, brk,
            nome.Port.newCells(), windows);
        // AND EACH MULTICOL PLACEMENT'S COLUMN RULES, on the same row (D1012).
        nome.Round.rdColumnRules(frags, links, facts, model, brk, placed, windows);
        // AND EVERY ATOMIC INLINE'S, inside its paragraph's (D927).
        nome.Round.rdPlaceAtomics(frags, placed, atomics, d.boxesArena(), model,
            windows);
        // AND EVERY INLINE-BLOCK'S (D944); the Go host's comment has the rest.
        nome.Round.rdInlineBlocks(frags, links, results, struts, kidbuf, cands,
            nome.Port.newCells(), d.boxesArena(), d.boxKidsArena(), facts, model, flts,
            brk, lines, intr, heights, placed, atomics, windows, m.mode, m.dir);
        // AND EVERY OUT-OF-FLOW BOX'S (P3.16); the Go host's comment has the rest.
        nome.Port.Cells fixed = nome.Port.newCells();
        nome.Port.Cells abs = nome.Port.newCells();
        nome.Port.Cells posn = nome.Port.newCells();
        nome.Port.Cells rel = nome.Port.newCells();
        nome.Port.Cells relpct = nome.Port.newCells();
        d.positionedRows(fixed, abs, posn, rel, relpct);
        if (nome.Port.cellsLen(fixed) > 0 || nome.Port.cellsLen(abs) > 0) {
            nome.Port.Cells oof = nome.Port.newCells();
            nome.Port.Cells oftok = nome.Port.newCells();
            nome.Port.Cells poi = nome.Port.newCells();
            nome.Port.Cells pob = nome.Port.newCells();
            // THE STATIC POSITIONS FIRST (D942); the Go host's comment has the rest.
            nome.Round.rdStatics(frags, links, d.boxesArena(), d.boxKidsArena(), model,
                posn, lines, heights, facts, nome.Port.newCells(), fixed, 0);
            nome.Round.rdFixed(frags, links, results, struts, kidbuf, oof, oftok,
                cands, poi, pob, d.boxesArena(), d.boxKidsArena(), facts, model,
                flts, brk, lines, intr, heights, fixed, sizes, nome.Port.cellsLen(pagefrags),
                m.inline, m.nextRoom, m.mode, m.dir);
            nome.Round.rdPlaceOut(frags, links, oof, placed);
            nome.Round.rdStatics(frags, links, d.boxesArena(), d.boxKidsArena(), model,
                posn, lines, heights, facts, nome.Port.newCells(), abs, 1);
            nome.Round.rdAbsolute(frags, links, results, struts, kidbuf, oof, oftok,
                cands, poi, pob, nome.Port.newCells(), d.boxesArena(),
                d.boxKidsArena(), facts, model, flts, brk, lines, intr, heights, abs,
                posn, out, m.inline, m.firstRoom, m.mode, m.dir);
            nome.Round.rdPlaceOut(frags, links, oof, placed);
        }
        // A PERCENTAGE OFFSET (D966) needs the containing block's laid-out size.
        nome.Round.rdRelPercent(rel, relpct, d.boxesArena(), d.boxKidsArena(), frags,
            model, placed, nome.Port.newCells());
        // AND LAST, §9.4.3's SHIFT (D940).
        nome.Round.rdPlaceShift(d.boxesArena(), d.boxKidsArena(), rel,
            nome.Port.newCells(), placed);
        // THE PAGE COUNT IS THE PAGE FRAGMENTS, one per page.
        return new nome.Projection(out, width, nome.Port.cellsLen(pagefrags),
            rounds, status == nome.Settle.seSettled(), frags, placed, windows, m.mode,
            texts, runs, uni, m.inline, m.firstRoom, m.nextRoom, geo,
            nome.Round.rdProgression(m.mode, m.dir));
    }

    /**
     * SPEC 8's `emit(projection) -> bytes`: a projection as a PDF file.
     *
     * THE LOOP OVER PAGES IS THE HOST'S, for the same reason the loop over rounds
     * and the loop over paragraphs are (D208, D824): each page's display list is
     * an arena, and a kin module cannot hold a collection of arenas.
     */
    public byte[] emit(nome.Projection p, nome.Document d) {
        // THE PAINT INPUTS ONCE (D1060), for both walks over the pages below.
        nome.Projection.PaintInputs paint = p.paintInputs(this, d);
        nome.Port.Cells streams = nome.Port.newCells();
        nome.Port.Cells index = nome.Port.newCells();
        nome.Port.Cells sizes = nome.Port.newCells();
        nome.Port.Cells ops = nome.Port.newCells();
        // THE PICTURES, one row an image id. ONLY A JPEG IS GIVEN BYTES, because
        // only a JPEG passes through whole (SPEC 2.3).
        nome.Port.Cells imgbytes = nome.Port.newCells();
        nome.Port.Cells images = nome.Port.newCells();
        // ONE FILE'S BYTES ONCE (D929); see the Go host's emit.
        java.util.Map<String, int[]> seenRow = new java.util.HashMap<>();
        for (int el : d.imageElements(this)) {
            for (int v : rowOf(seenRow, d.pictureOf(el), imgbytes)) {
                nome.Port.cellsPush(images, v);
            }
        }
        // AND THE BACKGROUND PICTURES AFTER THEM, in the same table: the two are
        // numbered from nought by two walks, so the backgrounds start at `bgBase`.
        int bgBase = d.imageElements(this).size();
        for (int el : d.bgImageElements(this)) {
            // EACH LAYER'S PICTURE, top first (D930).
            for (Document.BgLayer ly : d.bgLayers(el)) {
                for (int v : rowOf(seenRow, ly.image, imgbytes)) {
                    nome.Port.cellsPush(images, v);
                }
            }
        }
        // A TILE IS A TILING PATTERN (D856), which `pd-ops` records in
        // `patterns` -- one row a tile, across every page -- and `pd-file` writes.
        nome.Port.Cells patterns = nome.Port.newCells();
        // AN OPACITY GROUP IS A FORM (D919), which `pd-ops` cuts out of the
        // page into `gforms` -- one row a group, across every page -- and its
        // bytes into `gbytes`, and `pd-body` writes as a transparency group.
        nome.Port.Cells gforms = nome.Port.newCells();
        nome.Port.Cells gbytes = nome.Port.newCells();
        for (int pg = 0; pg < p.pages(); pg++) {
            nome.Port.Cells tape = nome.Port.newCells();
            p.displayListWith(paint, pg, tape);
            // THE AREA IN ITS BOX (D959): flipped against the box less the top
            // margin, and moved right by the left one ahead of everything else.
            nome.Pdfdl.pdOps(tape, p.flip(pg), images, bgBase, pg, patterns, ops,
                gforms, gbytes);
            nome.Port.Cells shift = nome.Port.newCells();
            nome.Pdfdl.pdShift(shift, p.areaLeft(pg));
            nome.Port.cellsPush(index, nome.Port.cellsLen(streams));
            nome.Port.cellsPush(index, nome.Port.cellsLen(shift) + nome.Port.cellsLen(ops));
            for (int i = 0; i < nome.Port.cellsLen(shift); i++) {
                nome.Port.cellsPush(streams, nome.Port.cellsAt(shift, i));
            }
            for (int i = 0; i < nome.Port.cellsLen(ops); i++) {
                nome.Port.cellsPush(streams, nome.Port.cellsAt(ops, i));
            }
            nome.Port.cellsPush(sizes, p.boxWidth(pg));
            nome.Port.cellsPush(sizes, p.boxHeight(pg));
        }
        // AND THE FONT, when any page drew a glyph. `keep` is the set of glyph
        // ids the document used, and an EMPTY one is how `pdFile` is told there is
        // no text. THE WHOLE FACE IS EMBEDDED AND NOT A SUBSET.
        // ONE `keep` PER FACE (D898): a glyph id means nothing outside its own
        // font, so each run's ids go to the face the tape says drew them.
        java.util.HashMap<Integer, nome.Port.Cells> keeps = new java.util.HashMap<>();
        java.util.HashMap<Integer, java.util.HashSet<Integer>> seen = new java.util.HashMap<>();
        // THE PAIRS ARE THE PROJECTION'S, which the TEXT stage wrote.
        nome.Port.Cells uni = p.uniPairs();
        // AND EVERY DISTINCT ALPHA BELOW 255, which the page's `/ExtGState` has
        // to declare so that `pdOps`' `/A128 gs` resolves.
        nome.Port.Cells alphas = nome.Port.newCells();
        java.util.HashSet<Integer> seenAlpha = new java.util.HashSet<>();
        for (int pg = 0; pg < p.pages(); pg++) {
            nome.Port.Cells tape = nome.Port.newCells();
            p.displayListWith(paint, pg, tape);
            int at = 0;
            int len = nome.Port.cellsLen(tape);
            while (at < len) {
                int op = nome.Displaylist.dlOp(tape, at);
                if (op == nome.Displaylist.dlFill()
                        || op == nome.Displaylist.dlGlyphs()) {
                    int word = op == nome.Displaylist.dlFill()
                        ? nome.Displaylist.dlFillColour(tape, at)
                        : nome.Displaylist.dlGlyphColour(tape, at);
                    int a = nome.Pdfdl.pdAlpha(word);
                    if (a < 255 && seenAlpha.add(a)) {
                        nome.Port.cellsPush(alphas, a);
                    }
                }
                // A GROUP'S ALPHA IS A BYTE AND NOT A WORD, so it is put where
                // `pd-alpha` finds it.
                if (op == nome.Displaylist.dlGroup()) {
                    int ga = nome.Pdfdl.pdAlpha(nome.Displaylist.dlGroupAlpha(tape, at) << 24);
                    if (ga < 255 && seenAlpha.add(ga)) {
                        nome.Port.cellsPush(alphas, ga);
                    }
                }
                if (nome.Displaylist.dlOp(tape, at) ==
                        nome.Displaylist.dlGlyphs()) {
                    int g = nome.Displaylist.dlGlyphCount(tape, at);
                    int gf = nome.Displaylist.dlGlyphFont(tape, at);
                    nome.Port.Cells fk = keeps.computeIfAbsent(gf, x -> nome.Port.newCells());
                    java.util.HashSet<Integer> fseen = seen.computeIfAbsent(gf,
                        x -> new java.util.HashSet<>());
                    for (int k = 0; k < g; k++) {
                        int id = nome.Displaylist.dlGlyphId(tape, at, k);
                        if (fseen.add(id)) {
                            nome.Port.cellsPush(fk, id);
                        }
                    }
                }
                at = nome.Displaylist.dlNext(tape, at);
            }
        }
        // A DOCUMENT OF NO PAGES IS NO FILE, asked FIRST because the fonts are
        // written before `pdBody`.
        if (nome.Pdfdl.pdPages(index) <= 0) {
            return new byte[0];
        }
        nome.Port.Cells base = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        nome.Port.Cells buf = nome.Port.newCells();
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells xref = nome.Port.newCells();
        nome.Port.Cells xobjects = nome.Port.newCells();
        nome.Port.Cells flags = nome.Port.newCells(), fbytes = nome.Port.newCells(),
            lo = nome.Port.newCells(), dir = nome.Port.newCells();
        nome.Port.Cells zout = nome.Port.newCells(), ztmp = nome.Port.newCells(),
            zst = nome.Port.newCells(), zhead = nome.Port.newCells();
        nome.Port.Cells zprev = nome.Port.newCells(), zbest = nome.Port.newCells(),
            ztoks = nome.Port.newCells();
        nome.Pdfwrite.pwBegin(out, xref);
        // EACH FACE A PAGE DREW EMBEDDED ONCE (D898), at its face's index in
        // `fonts`; a face nothing drew is -1. The Go host has the rest.
        nome.Port.Cells fonts = nome.Port.newCells();
        for (int f = 0; f < d.faceCount(); f++) {
            nome.Port.Cells keep = keeps.get(f);
            if (keep == null || nome.Port.cellsLen(keep) == 0) {
                nome.Port.cellsPush(fonts, -1);
                continue;
            }
            byte[] face = d.faceBytes(f);
            nome.Port.Cells sub = nome.Port.newCells();
            for (byte fb : face) {
                nome.Port.cellsPush(sub, fb & 0xFF);
            }
            nome.Port.Cells fname = nome.Port.newCells();
            for (byte fb : (f > 0 ? "Nome" + f : "Nome")
                    .getBytes(java.nio.charset.StandardCharsets.UTF_8)) {
                nome.Port.cellsPush(fname, fb & 0xFF);
            }
            nome.Port.Cells funi = nome.Port.newCells();
            nome.Para.paUniFace(uni, f, funi);
            int obj = nome.Pdfdl.pdFont(face, sub, keep, fname, funi, 1, out, xref,
                base, tmp, flags, fbytes, lo, dir, zout, ztmp, zst, zhead, zprev,
                zbest, ztoks);
            if (obj < 0) {
                return new byte[0];
            }
            nome.Port.cellsPush(fonts, obj);
        }
        while (nome.Port.cellsLen(fonts) > 0
                && nome.Port.cellsAt(fonts, nome.Port.cellsLen(fonts) - 1) < 0) {
            nome.Port.cellsDrop(fonts, nome.Port.cellsLen(fonts) - 1);
        }
        // AND THE LINKS (D956); the Go host's comment has the rest.
        nome.Port.Cells annots = nome.Port.newCells();
        nome.Port.Cells abytes = nome.Port.newCells();
        nome.Port.Cells placedLinks = nome.Port.newCells();
        nome.Round.rdPlaceLinks(p.placedArena(), p.windowsArena(), d.linkRows,
            placedLinks);
        nome.Resources res = new nome.Resources(d.baseURL());
        int lrows = nome.Port.cellsLen(placedLinks) / nome.Round.rdLinkStride();
        for (int r = 0; r < lrows; r++) {
            int at = r * nome.Round.rdLinkStride();
            int pg = nome.Port.cellsAt(placedLinks, at);
            String href = d.attr(nome.Port.cellsAt(placedLinks, at + 1), "href").trim();
            // A PLACE IN THIS DOCUMENT (D957); the Go host's comment has the rest.
            if (href.startsWith("#")) {
                int q = d.placementOfId(p.placedArena(), href.substring(1));
                if (q >= 0) {
                    nome.Port.Cells drect = nome.Port.newCells();
                    nome.Link.lkFlip(drect, nome.Port.cellsAt(placedLinks, at + 2) + p.areaLeft(pg), nome.Port.cellsAt(placedLinks, at + 3),
                        nome.Port.cellsAt(placedLinks, at + 4), nome.Port.cellsAt(placedLinks, at + 5), p.flip(pg));
                    int tp = nome.Round.rdFpAt(p.placedArena(), q, nome.Round.rdFpPage());
                    int top = p.flip(tp) - nome.Round.rdFpAt(p.placedArena(), q, nome.Round.rdFpBlock());
                    for (int v : new int[] {pg, nome.Link.lkGoto(), nome.Port.cellsAt(drect, 0), nome.Port.cellsAt(drect, 1),
                            nome.Port.cellsAt(drect, 2), nome.Port.cellsAt(drect, 3), tp, top}) {
                        nome.Port.cellsPush(annots, v);
                    }
                }
                continue;
            }
            String[] got = res.resolve(href);
            if (got == null) {
                continue;
            }
            String u = got[0];
            nome.Port.Cells rect = nome.Port.newCells();
            nome.Link.lkFlip(rect, nome.Port.cellsAt(placedLinks, at + 2) + p.areaLeft(pg), nome.Port.cellsAt(placedLinks, at + 3),
                nome.Port.cellsAt(placedLinks, at + 4), nome.Port.cellsAt(placedLinks, at + 5), p.flip(pg));
            byte[] ub = u.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            for (int v : new int[] {pg, nome.Link.lkUri(), nome.Port.cellsAt(rect, 0), nome.Port.cellsAt(rect, 1),
                    nome.Port.cellsAt(rect, 2), nome.Port.cellsAt(rect, 3), nome.Port.cellsLen(abytes), ub.length}) {
                nome.Port.cellsPush(annots, v);
            }
            for (byte ch : ub) {
                nome.Port.cellsPush(abytes, ch & 0xff);
            }
        }
        // AND THE OUTLINE (D958); the Go host's comment has the rest.
        nome.Port.Cells marks = nome.Port.newCells();
        nome.Port.Cells mbytes = nome.Port.newCells();
        java.util.HashSet<Integer> seenMark = new java.util.HashSet<>();
        int nb = d.boxCount(this);
        for (int b = 0; b < nb; b++) {
            int el = d.boxAt(this, b, nome.Boxtree.bfEl());
            if (el < 0 || nome.Dom.nodeAt(d.nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()
                    || !seenMark.add(el)) {
                continue;
            }
            int level;
            try {
                level = Integer.parseInt(d.value(el, "bookmark-level").trim());
            } catch (NumberFormatException ex) {
                continue;
            }
            if (level < 1) {
                continue;
            }
            int q = nome.Round.rdFirstPlacement(p.placedArena(), b);
            if (q < 0) {
                continue;
            }
            int state = d.value(el, "bookmark-state").trim().equals("closed") ? nome.Bookmark.boClosed() : nome.Bookmark.boOpen();
            String title = d.bookmarkLabel(el);
            int tp = nome.Round.rdFpAt(p.placedArena(), q, nome.Round.rdFpPage());
            int top = p.flip(tp) - nome.Round.rdFpAt(p.placedArena(), q, nome.Round.rdFpBlock());
            byte[] tbytes = title.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            for (int v : new int[] {level, state, tp, top, nome.Port.cellsLen(mbytes), tbytes.length}) {
                nome.Port.cellsPush(marks, v);
            }
            for (byte ch : tbytes) {
                nome.Port.cellsPush(mbytes, ch & 0xff);
            }
        }
        if (nome.Pdfdl.pdBody(streams, index, sizes, fonts, alphas, imgbytes,
                images, xobjects, buf, nome.Port.newCells(), out, xref, 1, zout,
                ztmp, zst, zhead, zprev, zbest, ztoks, patterns,
                nome.Port.newCells(), gforms, gbytes, annots, abytes, marks, mbytes) < 0) {
            return new byte[0];
        }
        byte[] file = new byte[nome.Port.cellsLen(out)];
        for (int i = 0; i < file.length; i++) {
            file[i] = (byte) nome.Port.cellsAt(out, i);
        }
        return file;
    }

    /**
     * SPEC 8's `render(source, medium) -> bytes`: the whole engine in one call.
     * A CONVENIENCE AND NOT A FIFTH STAGE.
     */
    public byte[] render(String source, nome.Medium m) {
        nome.Document d = expand(source);
        d.resolve(this);
        return emit(project(d, m), d);
    }

    /**
     * One picture's row in `nome.pdfdl`'s image table, appending its stream (and a
     * palette) to `imgbytes`. A picture the writer cannot draw exactly gets an
     * EMPTY row, which `pdOps` reads as `not drawable`.
     */
    /** `imageRow`, with one file's bytes appended once (D929). */
    static int[] rowOf(java.util.Map<String, int[]> seen, nome.Image im,
                       nome.Port.Cells imgbytes) {
        if (im == null) return imageRow(null, imgbytes);
        String key = im.kind + "\u0000"
            + new String(im.bytes, java.nio.charset.StandardCharsets.ISO_8859_1);
        int[] r = seen.get(key);
        if (r == null) {
            r = imageRow(im, imgbytes);
            seen.put(key, r);
        }
        return r;
    }

    static int[] imageRow(nome.Image im, nome.Port.Cells imgbytes) {
        int[] row = new int[nome.Pdfdl.pdImageStride()];
        if (im == null) {
            return row;
        }
        byte[] b = im.bytes;
        if ("jpeg".equals(im.kind)) {
            row[0] = nome.Port.cellsLen(imgbytes);
            row[1] = b.length;
            row[2] = nome.Jpeg.jgWidth(b);
            row[3] = nome.Jpeg.jgHeight(b);
            row[4] = nome.Jpeg.jgComponents(b);
            row[5] = nome.Jpeg.jgInverted(b);
            row[6] = nome.Pdfdl.pdKindJpeg();
            row[7] = 8;
            for (byte v : b) {
                nome.Port.cellsPush(imgbytes, v & 0xFF);
            }
        } else if ("png".equals(im.kind)) {
            // A PNG IS WHATEVER `pd-png-decode` MAKES OF IT (D855): its IDAT
            // as it stands, or decoded, with a soft mask beside either when
            // something is see-through.
            nome.Port.Cells z = nome.Port.newCells();
            nome.Port.Cells mask = nome.Port.newCells();
            int kind = nome.Pdfdl.pdPngDecode(b, nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), z, mask);
            if (kind < 0) {
                return row;
            }
            row[4] = nome.Pngread.prColourChannels(b);
            row[6] = kind;
            row[0] = nome.Port.cellsLen(imgbytes);
            row[1] = nome.Port.cellsLen(z);
            row[2] = nome.Pngread.prWidth(b);
            row[3] = nome.Pngread.prHeight(b);
            row[7] = nome.Pngread.prDepth(b);
            for (int i = 0; i < nome.Port.cellsLen(z); i++) {
                nome.Port.cellsPush(imgbytes, nome.Port.cellsAt(z, i));
            }
            int at = nome.Pngread.prFind(b, nome.Pngread.prTagPlte());
            if (at >= 0) {
                int n = nome.Pngread.prChunkLen(b, at);
                row[8] = nome.Port.cellsLen(imgbytes);
                row[9] = n;
                for (int i = 0; i < n; i++) {
                    nome.Port.cellsPush(imgbytes, b[at + 8 + i] & 0xFF);
                }
            }
            if (nome.Port.cellsLen(mask) > 0) {
                row[10] = nome.Port.cellsLen(imgbytes);
                row[11] = nome.Port.cellsLen(mask);
                row[12] = nome.Pngread.prAlphaDepth(b);
                for (int i = 0; i < nome.Port.cellsLen(mask); i++) {
                    nome.Port.cellsPush(imgbytes, nome.Port.cellsAt(mask, i));
                }
            }
        }
        return row;
    }

    public Document expand(String source) {
        // THE REGISTRY COMMENT IS PREPENDED TO THE SOURCE rather than spliced
        // into the tree (P7.1 slice 5), because a comment is a NODE and building
        // one by hand is DOM surgery the parser already does correctly -- and
        // because the comment then travels with the document, which is the whole
        // reason it is a comment and not a field.
        String withRecord = registryComment() + source;
        byte[] b = withRecord.getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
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
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED. Everything the
        // staleness rule does depends on this being the comment the DOCUMENT
        // arrived with and not the one this engine just prepended -- so it is
        // taken now, before anything asks.
        d.takeRecord(!registryComment().isEmpty());
        // AND STAGE 0, which is the expansion fixpoint: kin owns the ORDER
        // (`xd-next` answers which element is next) and the host owns the LOOP,
        // because an expander's answer is HTML and `nome.lang` has no way to
        // build a `Blob` from an arena (D190).
        //
        // EVERY ACQUISITION IS RELEASED WHEN THE RUN ENDS, INCLUDING WHEN IT
        // ENDS IN AN ERROR -- SPEC §2.0.2. A `finally` rather than a line after
        // the loop, because "including in an error" is the half that makes it a
        // lifecycle rather than a convention.
        try {
            runFixpoint(d);
        } finally {
            d.releaseAll();
        }
        // THE SLOTS ARE ASSIGNED BEFORE THE CASCADE, because `cc-collect` is
        // given the assignment: `::slotted` and every selector that crosses a
        // shadow boundary reads it, and an unassigned arena makes each of them
        // match nothing. The Go half does it after the expansion fixpoint, for
        // the same reason -- a slot's assignment is a function of the tree.
        // THE USER-AGENT SHADOW TREES FIRST (D859): `<details>`' §15.5.5.
        nome.Slots.uaShadows(d.nodes, d.attrs, d.text);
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
        // THE HINTS REACH EVERY TREE (D859): they are about each element's
        // own attributes, wherever the element stands.
        d.addSheetAt(hintsSheet().getBytes(
            java.nio.charset.StandardCharsets.UTF_8),
            nome.Cascade.orAuthor(), 0).tree = nome.Selectors.selEveryTree();
        // AND THE LIST ATTRIBUTES' HINTS (D870), written per document.
        nome.Port.Cells lh = nome.Port.newCells();
        if (nome.Counters.lhSheet(d.nodes, d.attrs, d.text, lh) > 0) {
            byte[] lhb = new byte[nome.Port.cellsLen(lh)];
            for (int i = 0; i < lhb.length; i++) lhb[i] = (byte) nome.Port.cellsAt(lh, i);
            d.addSheetAt(lhb, nome.Cascade.orAuthor(), 0).tree = nome.Selectors.selEveryTree();
        }
        d.collectSheets(this);
        d.cascade(this);
        return d;
    }

    /// Stage 0: every registered custom element expanded to a FIXPOINT.
    ///
    /// KIN OWNS THE ORDER AND THE HOST OWNS THE LOOP (D190). `xd-next` answers
    /// which element is waiting -- outermost first, and never one that is
    /// already annotated -- and `xd-apply` writes the answer into the tree; what
    /// the host does between them is call the embedder's code, which is the one
    /// thing kin cannot do.
    ///
    /// AND AN ENGINE WITH NO REGISTRY DOES NOTHING HERE, which is not the same
    /// as an engine that expanded and found nothing: the walk is not started at
    /// all, so a document with no custom elements pays for none of it.
    void runFixpoint(Document d) {
        if (cfg.expanderFn.isEmpty()) {
            return;
        }
        // WHAT THE DOCUMENT SAYS IT WAS EXPANDED UNDER, read back out of the
        // comment `takeRecord` took -- or out of one a previous run left, which
        // is the case staleness exists for.
        Run r = new Run(this, registryFor(d), d.recordedRegistry());
        nome.Expand.xdInit(r.state, d.root);
        // A RUN IS THE DRIVER'S STATE FOR ONE EXPANSION, and `ctx.expand` needs
        // to reach it: forcing an element means pushing it onto the SAME path
        // the fixpoint is walking, or the cycle check would have nothing to
        // check against.
        d.run = r;
        try {
            while (true) {
                int el = nome.Expand.xdNext(r.state, r.reg, r.was, d.nodes,
                                            d.text);
                if (el < 0) {
                    return;
                }
                r.step(d, el);
            }
        } finally {
            d.run = null;
        }
    }

    /// The driver's state for one expansion -- Go's `run`, which this is a port
    /// of name for name.
    static final class Run {
        final Engine e;
        final nome.Port.Cells reg;
        final nome.Port.Cells was;
        final nome.Port.Cells state = nome.Port.newCells();
        /// The tags this run has already written into `was`.
        private final java.util.Set<String> recorded =
            new java.util.HashSet<>();

        Run(Engine e, nome.Port.Cells reg, nome.Port.Cells was) {
            this.e = e;
            this.reg = reg;
            this.was = was;
        }

        void step(Document d, int el) {
            e.step(d, this, el);
            e.record(d, this, el);
        }
    }

    /// Says that this run has expanded a TAG, so the document's record of what
    /// it was expanded under now names that tag with THIS engine's token.
    ///
    /// WITHOUT THIS THE FIXPOINT NEVER ENDS, which is not a guess: the Go half's
    /// comment says the expansion budget caught it there at 100,001 expansions
    /// of one element, and leaving it out of this port was caught by the NODES
    /// limit at 1,000,001 -- the same runaway through a different bound.
    /// `xd-next` compares the document's recorded token against the registered
    /// one, the token is document-global rather than per element (SPEC §2.0.1
    /// says why), and an element this run has just expanded is indistinguishable
    /// from one an older run left. So the run REWRITES the record as it goes,
    /// which is what it means for this engine to be the one that expanded the
    /// document.
    private void record(Document d, Run r, int el) {
        String tag = d.tagName(el);
        // AND ONCE PER TAG IS A COST GUARD AND NOT A RULE, which is worth
        // saying because a mutation that drops it survives: `register-at`
        // DEDUPES the row -- it finds the name and updates the token rather than
        // appending a second row -- so the record is the same either way. What
        // the set saves is one COPY of the tag name into the text arena per
        // expanded element, which a page with four hundred `<x-card>`s would
        // otherwise pay four hundred times.
        if (!r.recorded.add(tag)) {
            return;
        }
        int at = nome.Dom.nodeAt(d.nodes, el, nome.Dom.nfStart());
        int span = nome.Dom.nodeAt(d.nodes, el, nome.Dom.nfSpan());
        int row = nome.Registry.regFind(r.reg, d.text, at, span);
        if (row < 0) {
            return;
        }
        nome.Registry.registerAt(r.was, d.text,
            nome.Registry.regAt(r.reg, row, nome.Registry.gfName()),
            nome.Registry.regAt(r.reg, row, nome.Registry.gfNameLen()),
            nome.Registry.regAt(r.reg, row, nome.Registry.gfToken()),
            nome.Registry.regAt(r.reg, row, nome.Registry.gfTokenLen()));
    }

    /// One element expanded: the embedder's code called, and its answer applied.
    ///
    /// A DEAD EXPANDER'S ANSWER IS DROPPED, which is SPEC §2.0.2's rule and not
    /// a courtesy: another expansion may have replaced the subtree this element
    /// was inside, and anything computed after that is discarded.
    ///
    /// AND A DECLINED ANSWER IS STILL AN EXPANSION: the element is annotated
    /// either way, because an element that stayed un-annotated would be offered
    /// again for ever -- which is what the expansion budget catches and what the
    /// annotation is for.
    private void step(Document d, Run r, int el) {
        nome.Context ctx = new nome.Context(d, el, r);
        nome.Expander fn = null;
        String tag = ctx.tagName();
        for (int i = 0; i < cfg.expanderName.size(); i++) {
            if (cfg.expanderName.get(i).equals(tag)) {
                fn = cfg.expanderFn.get(i);
            }
        }
        nome.Answer a = fn == null ? nome.Answer.declined() : fn.expand(ctx);
        // AND A DEAD EXPANDER'S ANSWER IS DROPPED -- which NOTHING IN THIS ARM
        // CAN REACH YET, and that is the honest state of it: an element becomes
        // dead when another expansion replaces a subtree it was inside, and the
        // only way to cause one from inside an expander is `ctx.expand`, which
        // is the slice after this one. The Go half's own comment says
        // disconnection is `nearly unreachable rather than common` even there,
        // because forcing goes outermost-first. So a mutation that drops this
        // survives here; the line stays because the rule is SPEC §2.0.2's and
        // the day `ctx.expand` lands it is reachable.
        if (!ctx.live()) {
            a = nome.Answer.declined();
        }
        int flags = 0;
        if (!a.shadow.isEmpty()) {
            flags |= nome.Expand.xaShadow();
        }
        if (!a.children.isEmpty()) {
            flags |= nome.Expand.xaChildren();
        }
        // AND THE STATE PAYLOAD HAS NO READER IN EITHER ARM'S PUBLIC SURFACE,
        // which is why a mutation that stops writing it survives: it goes into
        // the element's `nome:expanded` annotation, which TRAVELS WITH THE
        // DOCUMENT and is read by a LATER pass -- through `ctx.expand`'s result
        // (SPEC §2.0.2), which is the slice after this one. It is written anyway
        // because the annotation is the document's record and not this run's
        // convenience.
        if (!a.state.isEmpty()) {
            flags |= nome.Expand.xaState();
        }
        nome.Expand.xdApply(r.state, d.nodes, d.attrs, d.text,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), el, flags,
            utf8(a.shadow), utf8(a.children), utf8(a.state));
    }

    private static byte[] utf8(String s) {
        return s.getBytes(java.nio.charset.StandardCharsets.UTF_8);
    }

    /// The engine's registrations interned into a DOCUMENT'S text arena.
    ///
    /// PER DOCUMENT, NOT PER ENGINE, and the reason is `nome.registry`'s own: a
    /// registry row is a RUN IN THE CALLER'S TEXT ARENA -- the same one the DOM
    /// interns tag names into -- so that comparing a registration against an
    /// element is comparing two runs and nothing is copied twice. A registry
    /// interned into an arena of its own compares against nothing, which is what
    /// the first version of the Go half did: every expander registered and none
    /// ever reached.
    nome.Port.Cells registryFor(Document d) {
        return internRegistry(d.text);
    }

    /// The `<!--nome:registry …-->` that records what this engine's registry is,
    /// or "" when there is nothing registered.
    ///
    /// BUILT THROUGH `annot/write-registry` rather than by joining strings,
    /// because a name or a token may need escaping and the rule for that is SPEC
    /// §2.0.1's closed list (D183, D184). A host that spelled the comment itself
    /// would be a second implementation of it.
    String registryComment() {
        if (cfg.expanderFn.isEmpty()) {
            return "";
        }
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells reg = internRegistry(text);
        nome.Port.Cells out = nome.Port.newCells();
        nome.Annot.writeRegistry(out, reg, text);
        StringBuilder sb = new StringBuilder("<!--");
        for (int i = 0; i < nome.Port.cellsLen(out); i++) {
            sb.appendCodePoint(nome.Port.cellsAt(out, i));
        }
        return sb.append("-->").toString();
    }

    /// Every registration interned into one text arena, which is the one thing
    /// `registryFor` and `registryComment` share -- and they must, or a document
    /// would be expanded under one registry and record another.
    private nome.Port.Cells internRegistry(nome.Port.Cells text) {
        nome.Port.Cells reg = nome.Port.newCells();
        for (int i = 0; i < cfg.expanderName.size(); i++) {
            byte[] nb = utf8(cfg.expanderName.get(i));
            int tat = 0;
            int tspan = -1;
            if (cfg.expanderHasToken.get(i)) {
                byte[] tb = utf8(cfg.expanderToken.get(i));
                byte[] both = new byte[nb.length + tb.length];
                System.arraycopy(nb, 0, both, 0, nb.length);
                System.arraycopy(tb, 0, both, nb.length, tb.length);
                tat = nb.length;
                tspan = tb.length;
                nb = both;
            }
            nome.Registry.register(reg, text, nb, 0,
                utf8(cfg.expanderName.get(i)).length, tat, tspan);
        }
        return reg;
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
