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
    static {
        // PP1 (D1479): the page-deflate jobs' unit.
        nome.Port.zlib = nome.Deflate::dzZlib;
        // PP2 (D1480): the page-tape jobs' unit.
        nome.Port.tape = nome.Emitloop::epTaggedPageTape;
        // PP3 (D1481): the font-preparation jobs' unit.
        nome.Port.fontJob = nome.Emitloop::epFontJob;
        // PP3 (D1487): the paint-row jobs' unit.
        nome.Port.rowsJob = nome.Paintfill::pfRowsJob;
        // PP5 (D1501): the layout-facts jobs' unit.
        nome.Port.factsJob = nome.Layoutfill::loFactsJob;
        // PP4 (D1496): the text pass's paragraph jobs' unit.
        nome.Port.textJob = nome.Textpass::tpLiftJob;
        // B15: the port merges an engine's registry with the bundled one.
        nome.Port.hyphenationMerge = (a, b) -> {
            nome.Port.Bytes out = nome.Port.newBytes();
            nome.Hyphenreg.hrMerge(a, b, out);
            return nome.Port.bytesBlob(out);
        };
    }

    final nome.Port.Cells svgCache=nome.Port.newCells();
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

        final java.util.Map<Integer, Integer> limits = new java.util.LinkedHashMap<>();

        /** The job's non-numeric inputs (D1300), `nome.pdfjob`'s table. */
        final nome.Port.Cells job = nome.Port.newCells();

        /** SPEC 8's Entropy port (D1415); null is the platform's CSPRNG. */
        java.util.function.Consumer<byte[]> entropy;

        /**
         * Replaces the random source an encrypting emit reads (SPEC 8's
         * Entropy port; null restores the default, {@link java.security.SecureRandom}).
         * It is asked to fill 32 bytes an emission, only when the job
         * encrypts, and ON THIS CONFIG ALONE, so two engines in one process
         * may read two sources. A source that throws refuses the emit with
         * {@code entropy-unavailable}.
         *
         * IT MUST BE A CRYPTOGRAPHICALLY SECURE SOURCE for a file anyone
         * relies on: whoever can predict the bytes can decrypt the file
         * without its password. {@code new SecureRandom()::nextBytes} is one.
         */
        public Config entropy(java.util.function.Consumer<byte[]> fill) {
            this.entropy = fill;
            return this;
        }

        /**
         * Fixes the random source to {@code seed}'s eight bytes,
         * little-endian, repeated -- FOR TESTS: an encrypted PDF is then a
         * pure function of the document and the seed, the same bytes in every
         * host. The test drivers set it from {@code NOME_FIXED_ENTROPY}; the
         * engine itself reads no environment variable for it.
         */
        public Config fixedEntropy(long seed) {
            return entropy(b -> {
                for (int i = 0; i < b.length; i++) b[i] = (byte) (seed >>> (8 * (i % 8)));
            });
        }

        /**
         * A file the PDF carries (D1300): an embedded file and an associated
         * file of the document (ISO 32000-2 14.13). An empty mime is
         * application/octet-stream; relationship (Source, Data, Alternative,
         * Supplement, EncryptedPayload, FormData, Schema, Unspecified) empty is
         * Unspecified; modified is UTC `YYYY-MM-DDTHH:MM:SSZ` or empty.
         */
        public Config attach(String name, byte[] data, String mime, String relationship,
                             String description, String modified) { return NomeException.configured(() -> attachUnguarded(name, data, mime, relationship, description, modified)); }
        private Config attachUnguarded(String name, byte[] data, String mime, String relationship, String description, String modified) {
            java.nio.charset.Charset u = java.nio.charset.StandardCharsets.UTF_8;
            nome.Pdfjob.jbAttach(job, name.getBytes(u), data, mime.getBytes(u),
                relationship.getBytes(u), description.getBytes(u), modified.getBytes(u));
            return this;
        }

        /**
         * The ICC profile of the press the PDF is for (B13): a CMYK output
         * profile the file embeds as its PDF/X output intent and converts sRGB
         * colour to, with setting("pdf-x", "PDF/X-4") or
         * setting("color-conversion", "cmyk"). nome ships no press profile.
         */
        public Config outputIntent(byte[] profile) { return NomeException.configured(() -> outputIntentUnguarded(profile)); }
        private Config outputIntentUnguarded(byte[] profile) {
            nome.Pdfjob.jbIntent(job, profile);
            return this;
        }

        /** Configured bound; takes precedence over NOME_LIMIT_*. */
        public Config limit(String name, int value) { return NomeException.configured(() -> limitUnguarded(name, value)); }
        private Config limitUnguarded(String name, int value) {
            int kind=nome.Limits.lkFind(name.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if(kind<0)throw new IllegalArgumentException("`"+name+"` is not a limit nome has.");
            limits.put(kind, value);
            return this;
        }

        /**
         * A job setting BY THE NAME AN EMBEDDER WOULD USE -- SPEC 2.2, 2.3,
         * 12.2. `setting("conformance", "PDF/A-2a")`,
         * `setting("duplex", "flip-long-edge")`, `setting("n-up", "4")`.
         *
         * ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level,
         * because that is how a conformance claim is written down.
         */
        public Config setting(String name, String value) { return NomeException.configured(() -> settingUnguarded(name, value)); }
        private Config settingUnguarded(String name, String value) {
            // A JOB SETTING THAT IS NOT A NUMBER (D1300) goes to `nome.pdfjob`.
            int jobKind = nome.Pdfjob.jbFind(name.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (jobKind >= 0) {
                nome.Pdfjob.jbSet(job, jobKind, value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                return this;
            }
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
            case "output-format":
                if (!value.equals("pdf") && !value.equals("png") && !value.equals("svg"))
                    throw refused(value, "output format", "pdf, png, svg");
                out.put(nome.Settings.skOutputFormat(), value.equals("svg") ? 2 : value.equals("png") ? 1 : 0);
                return out;
            case "svg-text":
                if (!value.equals("text") && !value.equals("outline"))
                    throw refused(value, "SVG text", "text, outline");
                out.put(nome.Settings.skSvgText(), value.equals("outline") ? 1 : 0);
                return out;
            case "raster-dpi": {
                int dpi;
                try { dpi = value.matches("[+-]?[0-9]+") ? Integer.parseInt(value) : 0; }
                catch (NumberFormatException ex) { dpi = 0; }
                if (nome.Settings.skHolds(nome.Settings.skRasterDpi(), dpi) != 1)
                    throw refused(value, "raster DPI", "an integer from 1 through 2400");
                out.put(nome.Settings.skRasterDpi(), dpi);
                return out;
            }
            case "font-sources": {
                int mode=nome.Bundledfonts.bfMode(value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                if(mode<0)throw refused(value,"font-sources setting","bundled, bundled+system, system+bundled");
                out.put(nome.Settings.skFontSources(), nome.Settings.skFontSourcesCheck(mode));
                return out;
            }
            // FILLABLE FORMS (D1294): `interactive` makes HTML controls
            // AcroForm fields; `static`, the default, prints them as marks.
            case "forms":
                if (value.equals("static")) {
                    out.put(nome.Settings.skForms(), nome.Acroform.afStatic());
                    return out;
                }
                if (value.equals("interactive")) {
                    out.put(nome.Settings.skForms(), nome.Acroform.afInteractive());
                    return out;
                }
                throw refused(value, "forms setting", "static, interactive");
            // B26 (SPEC 12.4): Prince's names through the compatibility
            // bridge; on implies `extensions` (kin's `sk-extensions-on`).
            case "prince-compat":
                if (value.equals("on")) {
                    out.put(nome.Settings.skPrinceCompat(), 1);
                    return out;
                }
                if (value.equals("off")) {
                    out.put(nome.Settings.skPrinceCompat(), 0);
                    return out;
                }
                throw refused(value, "prince-compat setting", "on, off");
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
                + "extensions, prince-compat, n-up, font-sources, forms, encryption, user-password, "
                + "owner-password, permissions, factur-x, object-streams, output-format, raster-dpi, svg-text.");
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

        /// The hyphenation dictionaries registered by `hyphenation` (B15),
        /// `nome.hyphenreg`'s registry; the engine packs it.
        final nome.Port.Cells hyph = nome.Port.newCells();

        /// Hyphenation registers a hyphenation dictionary for a BCP 47 language tag (SPEC
        /// 5.3, B15) from its bytes in an open format: `tex` (hyph-utf8's
        /// `hyph-xx.tex`, with `\patterns{}` and `\hyphenation{}`), `pat`
        /// (hyph-utf8's `hyph-xx.pat.txt`; words without digits are
        /// exceptions) or `dic` (LibreOffice/Hunspell's `hyph_xx_YY.dic`, with
        /// LEFTHYPHENMIN, RIGHTHYPHENMIN and non-standard patterns that add
        /// letters before the hyphen). Kin parses and packs it here; what it
        /// cannot hold throws with the reason and the config is unchanged. It
        /// answers for its tag and every tag it is a prefix of, the longest
        /// registered match winning, and outranks the built-in dictionary; a
        /// later registration for the same tag replaces it. The library never
        /// fetches one: the projection's missing-hyphenation warning names a
        /// language no dictionary answered.
        public Config hyphenation(String tag, String format, byte[] dictionary) { return NomeException.configured(() -> hyphenationUnguarded(tag, format, dictionary)); }
        private Config hyphenationUnguarded(String tag, String format, byte[] dictionary) {
            nome.Port.Bytes msg = nome.Port.newBytes();
            java.nio.charset.Charset utf8 = java.nio.charset.StandardCharsets.UTF_8;
            if (nome.Hyphenreg.hrRegister(hyph, tag.getBytes(utf8), format.getBytes(utf8), dictionary, msg) != 1) {
                throw NomeException.configError(new String(nome.Port.bytesBlob(msg), utf8));
            }
            return this;
        }

        /// Registers a segmentation dictionary for a BCP 47 language tag (SPEC
        /// 5.3, B14/B15): the word list a run of Thai, Lao, Khmer or Myanmar
        /// is split by, in ICU's open format `icu` (the brkitr dictionary
        /// sources -- `laodict.txt`, `khmerdict.txt`, `burmesedict.txt`,
        /// `thaidict.txt` -- one word a line, `#` comments). Kin packs it here;
        /// what it cannot hold throws with the reason and the config is
        /// unchanged. The last dictionary registered for a script answers its
        /// runs, a Thai one before the built-in one; a later registration for
        /// the same tag replaces it. The library never fetches one: the
        /// projection's missing-segmentation warning names a language no
        /// dictionary answered.
        public Config segmentation(String tag, String format, byte[] words) { return NomeException.configured(() -> segmentationUnguarded(tag, format, words)); }
        private Config segmentationUnguarded(String tag, String format, byte[] words) {
            nome.Port.Bytes msg = nome.Port.newBytes();
            java.nio.charset.Charset utf8 = java.nio.charset.StandardCharsets.UTF_8;
            if (nome.Segreg.srRegister(hyph, tag.getBytes(utf8), format.getBytes(utf8), words, msg) != 1) {
                throw NomeException.configError(new String(nome.Port.bytesBlob(msg), utf8));
            }
            return this;
        }

        /// Optional font packs registered by `fontPack`, by catalogue face id.
        final java.util.Map<Integer, byte[]> packs = new java.util.LinkedHashMap<>();

        /// Registers an optional font pack: `arabic`, `hebrew`, `devanagari`,
        /// `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc` (SPEC
        /// 5.3). `font` is the pack's unmodified regular face, checked here
        /// against the catalogue's pinned length and CRC-32; an unknown pack or
        /// a mismatch throws. The pack's family joins the `nome-font:`
        /// catalogue, so `font-family: "Noto Sans Arabic"` loads it on demand;
        /// a config without the call behaves as it always did.
        public Config fontPack(String pack, byte[] font) { return NomeException.configured(() -> fontPackUnguarded(pack, font)); }
        private Config fontPackUnguarded(String pack, byte[] font) {
            int id = nome.Bundledfonts.bfPackId(pack.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (id < 0) {
                throw new IllegalArgumentException("`" + pack + "` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.");
            }
            if (nome.Bundledfonts.bfCheck(id, font) != 1) {
                throw new IllegalArgumentException("font-pack-integrity: `" + pack + "` is not the pinned face");
            }
            return fontPack(id, font.clone());
        }

        /// Pack registers a resource pack (SPEC 5.3 "Resource packs",
        /// B15): one file -- `nome-pack-NAME.nomepack`, a nome release
        /// artifact, or what `nome resources fetch NAME` assembles -- carrying
        /// a language's or a region's hyphenation dictionaries (each as
        /// `hyphenation` registers one, for its tag), its pack fonts (as
        /// `fontPack` registers one) and their licence notices. Kin checks the
        /// whole pack before anything is registered: a malformed pack, a
        /// dictionary nome cannot read or a face that is not the pinned one
        /// throws, naming it, and the config is then unchanged. Nothing is
        /// fetched.
        public Config pack(byte[] pack) { return NomeException.configured(() -> packUnguarded(pack)); }
        private Config packUnguarded(byte[] pack) {
            nome.Port.Cells entries = nome.Port.newCells();
            nome.Port.Bytes msg = nome.Port.newBytes();
            if (nome.Respack.rpRegister(pack, hyph, entries, msg) != 1) {
                throw NomeException.configError(new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8));
            }
            int stride = nome.Respack.rpStride();
            for (int e = 0; e + stride <= nome.Port.cellsLen(entries); e += stride) {
                if (nome.Port.cellsAt(entries, e + nome.Respack.rpFKind()) != nome.Respack.rpFont()) continue;
                int key = nome.Port.cellsAt(entries, e + nome.Respack.rpFKey());
                int data = nome.Port.cellsAt(entries, e + nome.Respack.rpFData());
                byte[] name = java.util.Arrays.copyOfRange(pack, key, key + nome.Port.cellsAt(entries, e + nome.Respack.rpFKeyLen()));
                fontPack(nome.Bundledfonts.bfPackId(name),
                         java.util.Arrays.copyOfRange(pack, data, data + nome.Port.cellsAt(entries, e + nome.Respack.rpFDataLen())));
            }
            return this;
        }

        private Config fontPack(int id, byte[] font) {
            if (packs.isEmpty()) {
                resolver("nome-font", url -> {
                    byte[] b = packs.get(nome.Bundledfonts.bfId(url.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                    return b == null ? nome.Resources.Outcome.absent() : nome.Resources.Outcome.found(b);
                });
            }
            if (!packs.containsKey(id)) {
                nome.Port.Cells cs = nome.Port.newCells();
                int n = nome.Bundledfonts.bfPackFill(id, cs);
                byte[] css = new byte[n];
                for (int i = 0; i < n; i++) css[i] = (byte) nome.Port.cellsAt(cs, i);
                sheet(new String(css, java.nio.charset.StandardCharsets.UTF_8), 0);
            }
            packs.put(id, font);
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

        /// Who answers this config's pack requests (D1462); null asks nothing.
        Packs packsAnswer;

        /// Where a render's independent units run (PP0, D1472); null is serial.
        nome.Executor executor;

        /**
         * Where this config's renders run their independent units (PP0, D1472;
         * SPEC 6): see {@link nome.Executor}. Null, the default, runs them one
         * after another on the rendering thread -- the byte reference -- and
         * any executor gives the same bytes. Today the units are a resolve's
         * image decodes; B21's per-page and per-paragraph jobs (PP1-PP6) join
         * as they land.
         */
        public Config executor(nome.Executor e) {
            this.executor = e;
            return this;
        }

        /** The stock executor at {@code k} workers ({@link nome.Executor#workers}); 0 and 1 are serial. */
        public Config threads(int k) {
            this.executor = k > 1 ? nome.Executor.workers(k) : null;
            return this;
        }

        /// The pack requests' answerer (D1462): what a render's warnings need
        /// from nome's catalogue, obtained, registered on a copy of the config
        /// and rendered again by `render`. Null (the default) asks nothing.
        public Config packs(Packs p) {
            this.packsAnswer = p;
            return this;
        }

        /// A config whose registrations may grow without touching this one.
        Config copy() {
            Config n = new Config();
            n.settings.putAll(settings);
            n.limits.putAll(limits);
            nome.Port.cellsAppend(n.job, job, 0, nome.Port.cellsLen(job));
            n.entropy = entropy;
            n.executor = executor;
            n.viewportWidth = viewportWidth;
            n.viewportHeight = viewportHeight;
            n.rootFontSize = rootFontSize;
            n.devicePixelRatio = devicePixelRatio;
            n.encoding = encoding;
            n.baseURL = baseURL;
            n.sheetSrc.addAll(sheetSrc);
            n.sheetOrigin.addAll(sheetOrigin);
            for (int i = 0; i < resolverScheme.size(); i++) {
                if (resolverScheme.get(i).equals("nome-font") && !packs.isEmpty()) continue;
                n.resolver(resolverScheme.get(i), resolverFn.get(i));
            }
            nome.Port.cellsAppend(n.hyph, hyph, 0, nome.Port.cellsLen(hyph));
            if (!packs.isEmpty()) {
                n.packs.putAll(packs);
                java.util.Map<Integer, byte[]> m = n.packs;
                n.resolver("nome-font", url -> {
                    byte[] b = m.get(nome.Bundledfonts.bfId(url.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                    return b == null ? nome.Resources.Outcome.absent() : nome.Resources.Outcome.found(b);
                });
            }
            n.expanderName.addAll(expanderName);
            n.expanderToken.addAll(expanderToken);
            n.expanderHasToken.addAll(expanderHasToken);
            n.expanderFn.addAll(expanderFn);
            n.provider = provider;
            n.packsAnswer = packsAnswer;
            return n;
        }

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
     * where the port can see it. The format and raster DPI are part of this
     * engine's emission job. Other numeric settings and the limits are kept on the engine and installed on
     * the thread for the length of each call (scope, D1495).
     */
    public Engine(Config cfg) {
        nome.Port.cellsAppend(this.job, cfg.job, 0, nome.Port.cellsLen(cfg.job));
        this.installedLimits.putAll(cfg.limits);
        for (java.util.Map.Entry<Integer, Integer> e : cfg.settings.entrySet()) {
            int kind = e.getKey();
            if (kind == nome.Settings.skOutputFormat() || kind == nome.Settings.skRasterDpi()
                    || kind == nome.Settings.skSvgText()) {
                nome.Pdfjob.jbPutOption(job, kind, e.getValue());
            } else {
                this.installedSettings.put(kind, e.getValue());
            }
        }
        nome.Port.Bytes pack = nome.Port.newBytes();
        nome.Hyphenreg.hrPack(cfg.hyph, pack);
        this.hyph = nome.Port.bytesBlob(pack).clone();
        this.entropy = cfg.entropy != null ? cfg.entropy : PLATFORM_ENTROPY::nextBytes;
        this.executor = cfg.executor;
        this.cfg = cfg;
    }

    /** This engine's identity and the limits and settings it installs on the thread for each call (D1495). */
    private final long id = nome.Port.nextEngineId();
    private final java.util.Map<Integer, Integer> installedSettings = new java.util.HashMap<>();
    private final java.util.Map<Integer, Integer> installedLimits = new java.util.HashMap<>();

    /** Puts this engine's limits, settings and dictionaries in force on the thread until closed (D1495). */
    nome.Port.EngineInstall scope() { return nome.Port.EngineInstall.enter(id, installedSettings, installedLimits, hyph); }

    /** Where this engine's stages run their independent units (PP0, D1472); null is serial. */
    final nome.Executor executor;

    /** The Entropy port's default: the platform's CSPRNG (D1300). */
    private static final java.security.SecureRandom PLATFORM_ENTROPY = new java.security.SecureRandom();

    /** The config's random source as it was when this engine was built (D1415). */
    final java.util.function.Consumer<byte[]> entropy;

    /**
     * The job one emission reads: {@code job} and, when it encrypts, this
     * engine's random bytes ({@code nome.pdfjob}'s kind-5 record). Host code
     * because only the platform has the bytes; whether they are needed and
     * what they key is kin's.
     */
    nome.Port.Cells withEntropy(nome.Port.Cells job) {
        if (nome.Pdfjob.jbEncrypting(job) != 1) return job;
        byte[] b = new byte[nome.Pdfjob.jbEntropyBytes()];
        try {
            entropy.accept(b);
        } catch (RuntimeException e) {
            throw new RuntimeException("entropy-unavailable: the engine's entropy source failed: " + e.getMessage(), e);
        }
        nome.Port.Cells own = nome.Port.newCells();
        nome.Pdfjob.jbWithEntropy(job, b, own);
        return own;
    }

    /** The registered hyphenation dictionaries, packed (B15): installed on the
     *  thread here and again by every stage that runs the text pass. */
    final byte[] hyph;

    /** The config's job table as it was when this engine was built (D1300). */
    final nome.Port.Cells job = nome.Port.newCells();

    /// The library's version, version.edn's as the package was stamped (D1536).
    public static String version() { return PackageVersion.VALUE; }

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
     * SPEC 2.2's loop, and the `Projection` it settled on.
     *
     * THE LOOP IS KIN'S (HK.4): {@code pjProject} runs the text, the rounds with
     * their bands, pins and settle check, and every placement after them. This
     * builds its inputs -- the page geometry, the layout facts, the break values,
     * the floats' shapes -- and reads the arenas a `Projection` keeps.
     */
    public nome.Projection project(nome.Document d, nome.Medium given) { return NomeException.guard(() -> { try (var scope = scope()) { return projectTimed(d, given); } }); }
    private nome.Projection projectTimed(nome.Document d, nome.Medium given) { nome.Executor was=nome.Port.installExecutor(executor); try { long started=System.nanoTime(); nome.Projection result=projectFaces(d,given);nome.Limits.lkStage(System.nanoTime()-started); return result; } finally { nome.Port.installExecutor(was); } }
    // R1: a stage that asked for a pending face runs again once filled.
    private nome.Projection projectFaces(nome.Document d, nome.Medium given) {
        if (d.pendingFaces()==0) return projectStage(d,given);
        while (true) {
            long before=nome.Port.faceWants(); nome.Projection p=projectStage(d,given);
            if (nome.Port.faceWants()==before || !d.refillFaces(before)) return p;
        }
    }
    /// One projection and, for a document with `@container` rules, SPEC 2.2's
    /// loop one level out (D1323); see the Go host.
    private nome.Projection projectStage(nome.Document d, nome.Medium given) {
        nome.Projection p = projectOnce(d, given);
        if (!d.containerRules()) return p;
        for (int round = 0; round < nome.Cq.cqRounds(); round++) {
            if (d.measureContainers(this, p.fragsCells(), p.medium) == 0) break;
            p = projectOnce(d, given);
        }
        return p;
    }

    private nome.Projection projectOnce(nome.Document d, nome.Medium given) {
        d.media(this, given);
        nome.Medium m = d.pageMedium(given);
        // The viewport is the first page's page area (D1225); see the Go host.
        d.viewportGuess(m);
        d.boxTree(this);
        // Kin selects geometry after root break propagation (D1124).
        nome.Port.Cells geo = nome.Port.newCells();
        nome.Port.Cells facts = nome.Port.newCells();
        nome.Port.Cells model = nome.Port.newCells();
        d.layoutFacts(this, facts, model);
        d.boxTree(this);
        nome.Port.Cells brk = nome.Port.newCells();
        nome.Port.Cells frags = nome.Port.newCells();
        nome.Port.Cells placed = nome.Port.newCells();
        nome.Port.Cells windows = nome.Port.newCells();
        nome.Port.Cells texts = nome.Port.newCells();
        nome.Port.Cells runs = nome.Port.newCells();
        nome.Port.Cells uni = nome.Port.newCells();
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells info = nome.Port.newCells();
        int svgRequest=d.projectLoop(facts, model, brk, frags, placed, windows, texts, runs,
            uni, out, info, geo, m);
        nome.Projection p=new nome.Projection(out,
            nome.Port.cellsAt(info, nome.Projloop.pjInfoBoxes()),
            nome.Port.cellsAt(info, nome.Projloop.pjInfoPages()),
            nome.Port.cellsAt(info, nome.Projloop.pjInfoRounds()),
            nome.Port.cellsAt(info, nome.Projloop.pjInfoSettled()) == 1, frags, placed,
            windows, m.mode, texts, runs, uni, nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoInlineField(m.mode)),
            nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoRoomField(m.mode)),
            nome.Port.cellsAt(geo, nome.Pagectx.pcxGeoStride() + nome.Pagectx.pcxGeoRoomField(m.mode)), geo,
            nome.Port.cellsAt(info, nome.Projloop.pjInfoProgression()));
        p.medium = m;
        p.missing = nome.Port.cellsAt(info, nome.Projloop.pjInfoMissing());
        if (p.missing > 0) { p.missingText = d.missingText(info); p.missingWants = d.missingWants(info); }
        p.missingHyphenation = d.missingHyphenation();
        p.missingSegmentation = d.missingSegmentation();
        p.princeCompat = d.princeCompat();
        if (svgRequest==1) p.prepareSVG(this,d);
        return p;
    }

    /**
     * SPEC 8's `emit(projection) -> bytes`: the configured PDF or page PNGs.
     *
     * Kin owns emission (HK.4); this binds pictures and the existing tables.
     */
    public byte[] emit(nome.Projection p, nome.Document d) { return NomeException.guard(() -> { try (var scope = scope()) { return emitTimed(p, d); } }); }
    private byte[] emitTimed(nome.Projection p, nome.Document d) { nome.Executor was=nome.Port.installExecutor(executor); try { long started=System.nanoTime(); byte[] result=emitFaces(p,d);nome.Limits.lkStage(System.nanoTime()-started); return result; } finally { nome.Port.installExecutor(was); } }
    private byte[] emitFaces(nome.Projection p, nome.Document d) {
        if (d.pendingFaces()==0) return emitStage(p,d);
        while (true) {
            long before=nome.Port.faceWants(); byte[] out=emitStage(p,d);
            if (nome.Port.faceWants()==before || !d.refillFaces(before)) return out;
        }
    }
    private byte[] emitStage(nome.Projection p, nome.Document d) {
        nome.Projection.PaintInputs paint = p.paintInputs(this, d);
        nome.Port.Cells keys = nome.Port.newCells(), out = nome.Port.newCells();
        d.requireResolved();
        byte[][] pictures = d.emissionPictures(this, keys, p.geoCells());
        int bgBase = nome.Emitfile.efBgBase(keys);
        d.emitFile(p, paint, pictures, bgBase, out, withEntropy(job));
        byte[] file = new byte[nome.Port.cellsLen(out)];
        for (int i = 0; i < file.length; i++) file[i] = (byte) nome.Port.cellsAt(out, i);
        return file;
    }

    /**
     * SPEC 8's `render(source, medium) -> bytes`: the whole engine in one call.
     * A CONVENIENCE AND NOT A FIFTH STAGE.
     *
     * A refusal, a limit breach, a broken executor or a bug in nome is a
     * {@link NomeException}, whose kind and name say which (D1484); the engine
     * is reusable after one.
     */
    public byte[] render(String source, nome.Medium m) { return NomeException.guard(() -> { try (var scope = scope()) { return renderStage(source, m); } }); }
    private byte[] renderStage(String source, nome.Medium m) {
        nome.Document d = expand(source);
        d.resolve(this);
        nome.Projection p = project(d, m);
        // D1462: what the config's `Packs` obtained for this render's
        // warnings, registered on a copy and rendered again; with none, or
        // nothing missing, this is the render it always was.
        Packs ps = cfg.packsAnswer;
        if (ps != null && (ps.mode() != Packs.NEVER || ps.required())) {
            Config next = cfg.copy();
            next.packsAnswer = null;
            if (ps.answer(next, p) > 0) return new Engine(next).render(source, m);
        }
        return emit(p, d);
    }

    public Document expand(String source) { return NomeException.guard(() -> { try (var scope = scope()) { return expandTimed(source); } }); }
    private Document expandTimed(String source) { long started=System.nanoTime(); Document result=expandStage(source);nome.Limits.lkStage(System.nanoTime()-started); return result; }
    private Document expandStage(String source) {
        // THE REGISTRY COMMENT IS PREPENDED TO THE SOURCE rather than spliced
        // into the tree (P7.1 slice 5), because a comment is a NODE and building
        // one by hand is DOM surgery the parser already does correctly -- and
        // because the comment then travels with the document, which is the whole
        // reason it is a comment and not a field.
        String withRecord = registryComment() + source;
        byte[] b = withRecord.getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        // AN HTML DOCUMENT IS THE HTML COMPILER'S DOM, EXPANDED (D1467), with
        // the registry comment parsed in rather than inserted.
        return expandBuilt(TreeBuilder.compileHtml(b),
                           !registryComment().isEmpty(), false);
    }

    /**
     * nome's own {@link Compiler} for a content type (parameters ignored), or
     * null: {@code text/html}, and {@code application/xhtml+xml} when the XHTML
     * compiler is built in (D1467).
     */
    public static Compiler compilerFor(String contentType) {
        String mt = contentType.split(";", 2)[0].trim().toLowerCase(java.util.Locale.ROOT);
        if (mt.equals("text/html")) return Compiler.HTML;
        if (mt.equals("application/xhtml+xml")) return Compilers.xhtml();
        return null;
    }

    /**
     * Reads {@code source} with {@code compiler} under THIS engine's limits and
     * settings (D1499): a compiler runs before any engine call, and nothing is
     * installed on the thread between calls, so {@code entities} and the other
     * limits a compile reaches are the config's only through here.
     */
    public TreeBuilder compile(Compiler compiler, byte[] source) {
        return NomeException.guard(() -> { try (var scope = scope()) { return compiler.compile(source); } });
    }

    /** Stage 0 and stage 1 (SPEC 8) on a built tree: what {@code expand}
     *  does once its HTML is parsed. A TreeBuilder is expanded once. */
    public Document expandTree(TreeBuilder t) { return NomeException.guard(() -> { try (var scope = scope()) { return expandTreeTimed(t); } }); }
    private Document expandTreeTimed(TreeBuilder t) {
        long started = System.nanoTime();
        t.finish();
        Document result = expandBuilt(t, false, true);
        nome.Limits.lkStage(System.nanoTime() - started);
        return result;
    }

    private Document expandBuilt(TreeBuilder t, boolean prepended,
                                 boolean insert) {
        t.take();
        nome.Port.Cells slotOf = nome.Port.newCells();
        Document d = new Document(t.nodes, t.attrs, t.text, slotOf, t.doc,
                                  t.quirks, cfg);
        String rc = registryComment();
        if (insert && !rc.isEmpty()) {
            byte[] payload = rc.substring(4, rc.length() - 3).getBytes(
                java.nio.charset.StandardCharsets.UTF_8);
            int c = nome.Dombuild.dbComment(t.nodes, t.text, payload);
            nome.Dom.insertBefore(t.nodes, t.doc, c,
                                  nome.Dom.firstChild(t.nodes, t.doc));
            prepended = true;
        }
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED. Everything the
        // staleness rule depends on is this being the comment the DOCUMENT
        // arrived with and not the one this engine put in -- so it is taken
        // now, before anything asks.
        d.takeRecord(prepended);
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
        if (t.quirks) {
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
