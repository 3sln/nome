package com._3sln.nome;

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
        Port.zlib = Deflate::dzZlib;
        // PP2 (D1480): the page-tape jobs' unit.
        Port.tape = Emitloop::epTaggedPageTape;
        // PP3 (D1481): the font-preparation jobs' unit.
        Port.fontJob = Emitloop::epFontJob;
        // PP3 (D1487): the paint-row jobs' unit.
        Port.rowsJob = Paintfill::pfRowsJob;
        // PP5 (D1501): the layout-facts jobs' unit.
        Port.factsJob = Layoutfill::loFactsJob;
        // D1714: the page-raster jobs' unit.
        Port.rasterJob = Emitfile::efRasterJob;
        // D1728: `NOME_RASTER_BACKEND=builtin-tape`, the gates' poke.
        Port.envRaster = name -> "builtin-tape".equals(name) ? rasterInstall(RasterBackend.builtinTape()) : null;
        // PP4 (D1496): the text pass's paragraph jobs' unit.
        Port.textJob = Textpass::tpLiftJob;
        // B15: the port merges an engine's registry with the bundled one.
        Port.hyphenationMerge = (a, b) -> {
            Port.Bytes out = Port.newBytes();
            Hyphenreg.hrMerge(a, b, out);
            return Port.bytesBlob(out);
        };
    }

    final Port.Cells svgCache=Port.newCells();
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
        final Port.Cells job = Port.newCells();

        /**
         * THE SCENE SETTINGS (VT1): {@code time} (canonical text; also
         * {@code sk-scene}), {@code strict-timeline}, {@code frame-size} (the
         * authored size when the timeline has none) and {@code output-scale}
         * (a scene frame's raster scale, VT-71). {@code vtTimeline} is the
         * Scene's explicit timeline, never public.
         */
        String vtTime = "", vtScale = "";
        boolean vtStrict;
        int vtWidth, vtHeight;
        String vtTimeline;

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
            Pdfjob.jbAttach(job, name.getBytes(u), data, mime.getBytes(u),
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
            Pdfjob.jbIntent(job, profile);
            return this;
        }

        /** Configured bound; takes precedence over NOME_LIMIT_*. */
        public Config limit(String name, int value) { return NomeException.configured(() -> limitUnguarded(name, value)); }
        private Config limitUnguarded(String name, int value) {
            int kind=Limits.lkFind(name.getBytes(java.nio.charset.StandardCharsets.UTF_8));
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
            if (sceneSetting(name, value)) return this;
            // A JOB SETTING THAT IS NOT A NUMBER (D1300) goes to `nome.pdfjob`.
            int jobKind = Pdfjob.jbFind(name.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (jobKind >= 0) {
                Pdfjob.jbSet(job, jobKind, value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                return this;
            }
            settings.putAll(settingNamed(name, value));
            return this;
        }

        /**
         * The scene settings (VT1); false for any other name. Every value is
         * checked by kin's reader, and a refusal is the config's error like any
         * setting's.
         */
        private boolean sceneSetting(String name, String value) {
            switch (name) {
            case "time": {
                Port.Bytes out = Port.newBytes();
                if (Morph.vtTimeText(value.getBytes(java.nio.charset.StandardCharsets.UTF_8), out) != 1)
                    throw new IllegalArgumentException(new String(Port.bytesBlob(out), java.nio.charset.StandardCharsets.UTF_8));
                vtTime = new String(Port.bytesBlob(out), java.nio.charset.StandardCharsets.UTF_8);
                settings.put(Settings.skScene(), 1);
                return true;
            }
            case "strict-timeline":
                if (!value.equals("on") && !value.equals("off"))
                    throw new IllegalArgumentException("`" + value + "` is not a strict-timeline setting nome knows. Say one of: on, off.");
                vtStrict = value.equals("on");
                return true;
            case "frame-size": {
                int x = value.indexOf('x');
                int w = -1, h = -1;
                try {
                    if (x >= 0) { w = Integer.parseInt(value.substring(0, x)); h = Integer.parseInt(value.substring(x + 1)); }
                } catch (NumberFormatException e) { w = -1; }
                if (x < 0 || w < 1 || h < 1 || w > 16384 || h > 16384)
                    throw new IllegalArgumentException("`" + value + "` is not a frame-size nome takes: say WxH in CSS px, each 1 to 16384.");
                vtWidth = w;
                vtHeight = h;
                return true;
            }
            case "output-scale": {
                Port.Bytes refusal = Port.newBytes();
                // CHECKED HERE AGAINST NO SCENE (a 96 by 96 one) for its form; the
                // aspect is checked when a scene renders with it.
                if (Morph.vtOutputDpi(value.getBytes(java.nio.charset.StandardCharsets.UTF_8), 96, 96, refusal) < 0 && !value.contains("x"))
                    throw new IllegalArgumentException(new String(Port.bytesBlob(refusal), java.nio.charset.StandardCharsets.UTF_8));
                vtScale = value;
                return true;
            }
            default:
                return false;
            }
        }

        /**
         * What a scene's timeline needs (VT2): the timeline script's {@code src}
         * and every document a {@code template: "url#id"} names, fetched through
         * the config's resolvers against the document's base (the Resource port,
         * SPEC 5.3), kin asked again until it wants nothing more. Answers the
         * loads' byte pool and their cells.
         */
        Object[] sceneLoads(TreeBuilder t, byte[] explicit, int has) {
            java.nio.charset.Charset u = java.nio.charset.StandardCharsets.UTF_8;
            Port.Bytes pool = Port.newBytes(), base = Port.newBytes(), want = Port.newBytes();
            Port.Cells loads = Port.newCells();
            Morph.vtBaseUrl(t.nodes, t.attrs, t.text, t.doc, (baseURL == null ? "" : baseURL).getBytes(u), base);
            Resources res = new Resources(new String(Port.bytesBlob(base), u));
            for (int i = 0; i < resolverScheme.size(); i++) res.resolver(resolverScheme.get(i), resolverFn.get(i));
            while (Morph.vtWants(t.nodes, t.attrs, t.text, t.doc, explicit, has, pool, loads, want) > 0) {
                int got = 0;
                for (String r : new String(Port.bytesBlob(want), u).split("\n")) {
                    if (r.isEmpty()) continue;
                    Resources.Outcome o = res.get(r);
                    if (o.kind == Resources.DEFERRED) continue;
                    Morph.vtLoadPut(pool, loads, r.getBytes(u), o.kind, o.kind == Resources.FOUND ? o.bytes : new byte[0]);
                    got++;
                }
                if (got == 0) break;
            }
            return new Object[] {pool, loads};
        }

        /**
         * Applies the {@code time} setting's morph to a built tree (VT-22): the
         * document's own timeline at {@code vtTime}, before stage 0. A tree with
         * no timeline is left alone; a refusal throws its {@code name: message}.
         */
        void morphFor(TreeBuilder t) {
            if (vtTime.isEmpty()) return;
            byte[] explicit = vtTimeline == null ? new byte[0] : vtTimeline.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            Port.Bytes diag = Port.newBytes(), refusal = Port.newBytes();
            Port.Cells facts = Port.newCells(), org = Port.newCells();
            Object[] loaded = sceneLoads(t, explicit, vtTimeline == null ? 0 : 1);
            if (Morph.vtMorph(t.nodes, t.attrs, t.text, t.doc, t.src == null ? new byte[0] : t.src, explicit,
                    vtTimeline == null ? 0 : 1, (Port.Bytes) loaded[0], (Port.Cells) loaded[1],
                    vtTime.getBytes(java.nio.charset.StandardCharsets.UTF_8),
                    vtStrict ? 1 : 0, diag, refusal, facts, org) < 0)
                throw new IllegalArgumentException(new String(Port.bytesBlob(refusal), java.nio.charset.StandardCharsets.UTF_8));
        }

        /**
         * What this config says a setting is, or the port's answer when it says
         * nothing.
         *
         * WORTH EXPOSING because a spelling that parsed to the wrong number is
         * otherwise invisible until something reads the setting -- and nothing
         * does yet (P7.7's second leaf).
         */
        int settingOf(int kind) {
            Integer had = settings.get(kind);
            return had != null ? had.intValue() : Port.settingOf(kind);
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
                case "none":     part = Conform.cnNoPart();
                                 level = Conform.cnLevelB(); break;
                case "PDF/A-1b": part = Conform.cnPdfa1();
                                 level = Conform.cnLevelB(); break;
                case "PDF/A-1a": part = Conform.cnPdfa1();
                                 level = Conform.cnLevelA(); break;
                case "PDF/A-2b": part = Conform.cnPdfa2();
                                 level = Conform.cnLevelB(); break;
                case "PDF/A-2u": part = Conform.cnPdfa2();
                                 level = Conform.cnLevelU(); break;
                case "PDF/A-2a": part = Conform.cnPdfa2();
                                 level = Conform.cnLevelA(); break;
                case "PDF/A-3b": part = Conform.cnPdfa3();
                                 level = Conform.cnLevelB(); break;
                case "PDF/A-3u": part = Conform.cnPdfa3();
                                 level = Conform.cnLevelU(); break;
                case "PDF/A-3a": part = Conform.cnPdfa3();
                                 level = Conform.cnLevelA(); break;
                default: throw refused(value, "conformance claim",
                    "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, PDF/A-2u, PDF/A-2a, "
                    + "PDF/A-3b, PDF/A-3u, PDF/A-3a");
                }
                out.put(Settings.skProfilePart(), part);
                out.put(Settings.skProfileLevel(), level);
                return out;
            }
            // AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A: a document
            // may claim both, one, or neither.
            case "pdf-ua":
                if (value.equals("yes")) {
                    out.put(Settings.skProfileUa(), 1);
                    return out;
                }
                if (value.equals("no")) {
                    out.put(Settings.skProfileUa(), 0);
                    return out;
                }
                throw refused(value, "PDF/UA claim", "yes, no");
            case "duplex":
                if (value.equals("simplex")) {
                    out.put(Settings.skDuplex(),
                            Extension.xnDuplexSimplex());
                    return out;
                }
                if (value.equals("flip-short-edge")) {
                    out.put(Settings.skDuplex(),
                            Extension.xnDuplexShort());
                    return out;
                }
                if (value.equals("flip-long-edge")) {
                    out.put(Settings.skDuplex(),
                            Extension.xnDuplexLong());
                    return out;
                }
                throw refused(value, "duplex setting",
                              "simplex, flip-short-edge, flip-long-edge");
            case "imposition":
                if (value.equals("cut")) {
                    out.put(Settings.skMode(), Impose.imCut());
                    return out;
                }
                if (value.equals("fold")) {
                    out.put(Settings.skMode(), Impose.imFold());
                    return out;
                }
                throw refused(value, "imposition", "cut, fold");
            case "output-format":
                if (!value.equals("pdf") && !value.equals("png") && !value.equals("svg"))
                    throw refused(value, "output format", "pdf, png, svg");
                out.put(Settings.skOutputFormat(), value.equals("svg") ? 2 : value.equals("png") ? 1 : 0);
                return out;
            case "svg-text":
                if (!value.equals("text") && !value.equals("outline"))
                    throw refused(value, "SVG text", "text, outline");
                out.put(Settings.skSvgText(), value.equals("outline") ? 1 : 0);
                return out;
            case "raster-dpi": {
                int dpi;
                try { dpi = value.matches("[+-]?[0-9]+") ? Integer.parseInt(value) : 0; }
                catch (NumberFormatException ex) { dpi = 0; }
                if (Settings.skHolds(Settings.skRasterDpi(), dpi) != 1)
                    throw refused(value, "raster DPI", "an integer from 1 through 2400");
                out.put(Settings.skRasterDpi(), dpi);
                return out;
            }
            case "filter-dpi": {
                int dpi;
                try { dpi = value.matches("[+-]?[0-9]+") ? Integer.parseInt(value) : 0; }
                catch (NumberFormatException ex) { dpi = 0; }
                if (Settings.skHolds(Settings.skFilterDpi(), dpi) != 1)
                    throw refused(value, "filter DPI", "an integer from 1 through 2400");
                out.put(Settings.skFilterDpi(), dpi);
                return out;
            }
            // EW2 (D1876): the estimated pages above which an eager ledger
            // renders a page window at a time; 0 windows every document the
            // byte screen admits.
            case "eager-window-pages": {
                int n;
                try { n = value.matches("[+-]?[0-9]+") ? Integer.parseInt(value) : -1; }
                catch (NumberFormatException ex) { n = -1; }
                if (Settings.skHolds(Settings.skEagerWindowPages(), n) != 1)
                    throw refused(value, "page count", "an integer from 0 through 1000000");
                out.put(Settings.skEagerWindowPages(), n);
                return out;
            }
            // VT-101: the quality preset; today it picks the raster tier.
            case "quality": {
                int q = Settings.skQualityOf(value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                if (q < 0) throw refused(value, "quality preset", "thumbnail, draft, preview, review, master");
                out.put(Settings.skQuality(), q);
                return out;
            }
            case "font-sources": {
                int mode=Bundledfonts.bfMode(value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                if(mode<0)throw refused(value,"font-sources setting","bundled, bundled+system, system+bundled");
                out.put(Settings.skFontSources(), Settings.skFontSourcesCheck(mode));
                return out;
            }
            // FILLABLE FORMS (D1294): `interactive` makes HTML controls
            // AcroForm fields; `static`, the default, prints them as marks.
            case "forms":
                if (value.equals("static")) {
                    out.put(Settings.skForms(), Acroform.afStatic());
                    return out;
                }
                if (value.equals("interactive")) {
                    out.put(Settings.skForms(), Acroform.afInteractive());
                    return out;
                }
                throw refused(value, "forms setting", "static, interactive");
            // B26 (SPEC 12.4): Prince's names through the compatibility
            // bridge; on implies `extensions` (kin's `sk-extensions-on`).
            case "prince-compat":
                if (value.equals("on")) {
                    out.put(Settings.skPrinceCompat(), 1);
                    return out;
                }
                if (value.equals("off")) {
                    out.put(Settings.skPrinceCompat(), 0);
                    return out;
                }
                throw refused(value, "prince-compat setting", "on, off");
            case "extensions":
                if (value.equals("on")) {
                    out.put(Settings.skExtensions(),
                            Extension.xnOn());
                    return out;
                }
                if (value.equals("off")) {
                    out.put(Settings.skExtensions(),
                            Extension.xnOff());
                    return out;
                }
                throw refused(value, "extensions setting", "on, off");
            // A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range
            // is `nome.settings`' own: `skHolds` is the authority.
            case "n-up": {
                int n;
                try { n = Integer.parseInt(value); }
                catch (NumberFormatException e) { n = -1; }
                if (Settings.skHolds(Settings.skUp(), n) != 1) {
                    throw new IllegalArgumentException("`" + value + "` is not a "
                        + "number of page boxes nome will put on one side of a "
                        + "sheet -- it takes "
                        + Settings.skLeast(Settings.skUp()) + " to "
                        + Settings.skMost(Settings.skUp())
                        + ". Beyond that a page box is a thumbnail, and a caller "
                        + "that wants thumbnails wants an image.");
                }
                out.put(Settings.skUp(), n);
                return out;
            }
            }
            throw new IllegalArgumentException("`" + name + "` is not a setting "
                + "nome has. It has: conformance, pdf-ua, duplex, imposition, "
                + "extensions, prince-compat, n-up, font-sources, forms, encryption, user-password, "
                + "owner-password, permissions, factur-x, object-streams, output-format, raster-dpi, filter-dpi, svg-text, eager-window-pages, quality, "
                + "time, strict-timeline, frame-size, output-scale.");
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
        final java.util.List<Resources.Resolver> resolverFn =
            new java.util.ArrayList<>();

        public Config resolver(String scheme, Resources.Resolver fn) {
            resolverScheme.add(scheme);
            resolverFn.add(fn);
            return this;
        }

        /// VT6: the MediaDecoder port; null, the default, is none (posters
        /// only, and media with no duration).
        MediaDecoder decoder;

        /// Sets the decoder a scene's `<video>` and `<audio>` elements are opened with.
        public Config mediaDecoder(MediaDecoder d) {
            this.decoder = d;
            return this;
        }

        /// The hyphenation dictionaries registered by `hyphenation` (B15),
        /// `nome.hyphenreg`'s registry; the engine packs it.
        final Port.Cells hyph = Port.newCells();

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
            Port.Bytes msg = Port.newBytes();
            java.nio.charset.Charset utf8 = java.nio.charset.StandardCharsets.UTF_8;
            if (Hyphenreg.hrRegister(hyph, tag.getBytes(utf8), format.getBytes(utf8), dictionary, msg) != 1) {
                throw NomeException.configError(new String(Port.bytesBlob(msg), utf8));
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
            Port.Bytes msg = Port.newBytes();
            java.nio.charset.Charset utf8 = java.nio.charset.StandardCharsets.UTF_8;
            if (Segreg.srRegister(hyph, tag.getBytes(utf8), format.getBytes(utf8), words, msg) != 1) {
                throw NomeException.configError(new String(Port.bytesBlob(msg), utf8));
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
            int id = Bundledfonts.bfPackId(pack.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (id < 0) {
                throw new IllegalArgumentException("`" + pack + "` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.");
            }
            if (Bundledfonts.bfCheck(id, font) != 1) {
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
            Port.Cells entries = Port.newCells();
            Port.Bytes msg = Port.newBytes();
            if (Respack.rpRegister(pack, hyph, entries, msg) != 1) {
                throw NomeException.configError(new String(Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8));
            }
            int stride = Respack.rpStride();
            for (int e = 0; e + stride <= Port.cellsLen(entries); e += stride) {
                if (Port.cellsAt(entries, e + Respack.rpFKind()) != Respack.rpFont()) continue;
                int key = Port.cellsAt(entries, e + Respack.rpFKey());
                int data = Port.cellsAt(entries, e + Respack.rpFData());
                byte[] name = java.util.Arrays.copyOfRange(pack, key, key + Port.cellsAt(entries, e + Respack.rpFKeyLen()));
                fontPack(Bundledfonts.bfPackId(name),
                         java.util.Arrays.copyOfRange(pack, data, data + Port.cellsAt(entries, e + Respack.rpFDataLen())));
            }
            return this;
        }

        private Config fontPack(int id, byte[] font) {
            if (packs.isEmpty()) {
                resolver("nome-font", url -> {
                    byte[] b = packs.get(Bundledfonts.bfId(url.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                    return b == null ? Resources.Outcome.absent() : Resources.Outcome.found(b);
                });
            }
            if (!packs.containsKey(id)) {
                Port.Cells cs = Port.newCells();
                int n = Bundledfonts.bfPackFill(id, cs);
                byte[] css = new byte[n];
                for (int i = 0; i < n; i++) css[i] = (byte) Port.cellsAt(cs, i);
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
        final java.util.List<Expander> expanderFn =
            new java.util.ArrayList<>();
        /// A generator's registration (BG3a), or null for an expander, by row.
        final java.util.List<GenReg> expanderGen =
            new java.util.ArrayList<>();

        /// WHERE AN EXPANDER'S `acquire` GOES -- SPEC §2.0.2. None registered
        /// is not an error: it is a component asking for something this embedder
        /// does not supply, and `acquire` answers null.
        Provider provider;

        /// Who answers this config's pack requests (D1462); null asks nothing.
        Packs packsAnswer;

        /// Where a render's independent units run (PP0, D1472); null is serial.
        Executor executor;

        /// Opens each emission's spill (BG1a, D1623); null is memory.
        java.util.concurrent.Callable<Spill> spill;

        /**
         * Where each emission parks its deflated page streams (BG1a, D1623):
         * {@code open} is called once an emission and answers a fresh
         * {@link Spill}, closed when the emission ends; a failure fails the
         * render with {@code spill-failed}. Null, the default, is
         * {@link Spill#memory()}: the library never writes to disk itself.
         * A windowed render's held pages (D1915) go to one more spill it
         * answers, opened at the first held page and closed when the render
         * ends.
         */
        public Config spill(java.util.concurrent.Callable<Spill> open) {
            this.spill = open;
            return this;
        }

        /**
         * Where this config's renders run their independent units (PP0, D1472;
         * SPEC 6): see {@link Executor}. Null, the default, runs them one
         * after another on the rendering thread -- the byte reference -- and
         * any executor gives the same bytes. Today the units are a resolve's
         * image decodes; B21's per-page and per-paragraph jobs (PP1-PP6) join
         * as they land.
         */
        public Config executor(Executor e) {
            this.executor = e;
            return this;
        }

        /// The raster backend (D1728); null is the built-in.
        RasterBackend raster;

        /**
         * The raster backend this config's renders hand their raster units to
         * (B27 RQ8; docs/raster-backend.md): a unit -- a PNG page, or a raster
         * island of a PDF or SVG page -- the backend declares every capability
         * and format for is drawn by one of its sessions from tape v3 (under
         * the thumbnail, draft and preview quality presets), any other by the
         * built-in, and {@link RasterSession#notice} hears which. Null, the default, is
         * the built-in for every unit, the byte reference. A backend failure is
         * a {@link NomeException} named {@code raster-backend-failed}.
         */
        public Config rasterBackend(RasterBackend b) {
            this.raster = b;
            return this;
        }

        /** The stock executor at {@code k} workers ({@link Executor#workers}); 0 and 1 are serial. */
        public Config threads(int k) {
            this.executor = k > 1 ? Executor.workers(k) : null;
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
            n.vtTime = vtTime;
            n.vtScale = vtScale;
            n.vtStrict = vtStrict;
            n.vtWidth = vtWidth;
            n.vtHeight = vtHeight;
            n.vtTimeline = vtTimeline;
            n.limits.putAll(limits);
            Port.cellsAppend(n.job, job, 0, Port.cellsLen(job));
            n.entropy = entropy;
            n.executor = executor;
            n.raster = raster;
            n.spill = spill;
            n.decoder = decoder;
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
            Port.cellsAppend(n.hyph, hyph, 0, Port.cellsLen(hyph));
            if (!packs.isEmpty()) {
                n.packs.putAll(packs);
                java.util.Map<Integer, byte[]> m = n.packs;
                n.resolver("nome-font", url -> {
                    byte[] b = m.get(Bundledfonts.bfId(url.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
                    return b == null ? Resources.Outcome.absent() : Resources.Outcome.found(b);
                });
            }
            n.expanderName.addAll(expanderName);
            n.expanderToken.addAll(expanderToken);
            n.expanderHasToken.addAll(expanderHasToken);
            n.expanderFn.addAll(expanderFn);
            n.expanderGen.addAll(expanderGen);
            n.provider = provider;
            n.packsAnswer = packsAnswer;
            return n;
        }

        public Config provider(Provider p) {
            this.provider = p;
            return this;
        }

        /// An expander for a tag name.
        ///
        /// AND IT IS `expander` AND NOT `register`, because the Go half's is:
        /// the two surfaces are compared name for name (`bb embedders`), and a
        /// method that meant the same thing under another spelling is exactly
        /// the drift that gate exists to catch.
        public Config expander(String tag, Expander fn) {
            expanderName.add(tag);
            expanderToken.add("");
            expanderHasToken.add(false);
            expanderFn.add(fn);
            expanderGen.add(null);
            return this;
        }

        /// The same, with a TOKEN -- the version marker SPEC §2.0.1 lets a
        /// registration carry, which is what makes a document's record say
        /// which build expanded it.
        ///
        /// A NEGATIVE SPAN IS NO TOKEN, which is not the same as an empty one:
        /// `register(tag, fn)` records no token and `register(tag, "", fn)`
        /// records an empty one, and the document's comment tells them apart.
        public Config expander(String tag, String token, Expander fn) {
            expanderName.add(tag);
            expanderToken.add(token);
            expanderHasToken.add(true);
            expanderFn.add(fn);
            expanderGen.add(null);
            return this;
        }

        /// A GENERATOR for a tag name (BG3a, D1698; SPEC 2.0.5): a data-driven
        /// expander. {@code open} is called with the element's context and
        /// answers its {@link Frame} -- the head and tail of the host's shadow
        /// root and its {@link Generator}, whose {@code next} is pulled for
        /// chunks of rows until it answers null; the rows go into the shadow
        /// root between the head and the tail. An exception from the source,
        /// {@code next} or {@code close} fails the render with
        /// {@code generator-failed} naming the tag and the place, the exception
        /// its cause. A generator is an expander: a later expander or generator
        /// of the same tag replaces it.
        public Config generator(String tag, GenOptions opts, GeneratorSource open) {
            GenOptions o = opts == null ? GenOptions.of() : opts;
            expanderName.add(tag);
            expanderToken.add(o.token == null ? "" : o.token);
            expanderHasToken.add(o.token != null);
            expanderFn.add(ctx -> Answer.declined());
            expanderGen.add(new GenReg(open, o.replayable));
            return this;
        }

        /// The same with no token and memoised.
        public Config generator(String tag, GeneratorSource open) {
            return generator(tag, GenOptions.of(), open);
        }
    }

    // ------------------------------------------------- generators (BG3a)
    //
    // See the Go host's generator.go: the chunks are drained at expansion
    // today, byte for byte the rows written as a declarative shadow root;
    // GenCursor answers chunk i from the render's memo or the generator,
    // whoever asks, so BG2b-4's lazy windows need no API change. The hint, the
    // charges and the sentence are kin's (`nome.bulkgen`).

    static final class GenReg {
        final GeneratorSource open;
        final boolean replayable;
        GenReg(GeneratorSource open, boolean replayable) { this.open = open; this.replayable = replayable; }
    }

    /// One generator element's answer in one render.
    static final class GenTake {
        final String tag;
        Frame frame;
        final java.util.List<String> chunks = new java.util.ArrayList<>();
        boolean done;
        GenTake(String tag) { this.tag = tag; }
    }

    /// A render's generator answers in expansion order (kin's), shared by
    /// every pass of the render; {@code at} is the next element of this pass.
    static final class GenWindow {
        final Port.Cells st = Port.newCells(),
            summary = Port.newCells(),
            index = Port.newCells(),
            sizes = Port.newCells(),
            sheets = Port.newCells(),
            xref = Port.newCells(),
            pics = Port.newCells(),
            seen = Port.newCells(),
            pairs = Port.newCells(),
            map = Port.newCells(),
            hs = Port.newCells(),
            // The file's bytes so far when it is held to the end (object
            // streams, encryption, PDF/X, a claim: `pdStreamsFile` 0), which
            // the next window appends to (D1884).
            held = Port.newCells(),
            // Every windowed render's link and destination records by
            // window (EW9, D1906, D1907).
            links = Port.newCells(),
            lbytes = Port.newCells();
        // EW5's (D1970, as the Go host's genWindow): the named strings across
        // a cut and the bookmark records by window (D1899, D1900), the count
        // pass's merged body glyph map (D1920), the forward facts and the id
        // index (EW8, D1932); empty on every other windowed render. uni: the
        // last projection's glyph pairs (D1898).
        Port.Cells carry = Port.newCells(),
            marks = Port.newCells(),
            mbytes = Port.newCells(),
            plain = Port.newCells(),
            fwd = Port.newCells(),
            fids = Port.newCells(),
            uni;
        // The render's held pages (D1914; on the embedder's spill, D1915),
        // put on each window's emission and closed when the loop ends.
        Port.HeldStore heldStore;
        // The job with the render's one entropy draw, from the first write window.
        Port.Cells job;
        Frame frame;
        Port.Cells account;
        StringBuilder buf = new StringBuilder();
        int bytes;
        boolean invalid;
        final java.util.List<byte[]> fields = new java.util.ArrayList<>();
    }

    private static String replayFields(byte[] data) {
        var output = Port.newBytes();
        Pull.plReplay(data, output);
        return new String(Port.bytesBlob(output), java.nio.charset.StandardCharsets.UTF_8);
    }

    private static void declineWindow(GenWindow w, GenMemo memo, String tag, String rejected) {
        if (w.frame != null) {
            var take = new GenTake(tag);
            take.frame = w.frame;
            take.done = true;
            for (byte[] data : w.fields) take.chunks.add(replayFields(data));
            if (rejected != null) take.chunks.add(rejected);
            while (w.frame.rows != null && Pull.plLast(w.st) == 0) {
                String chunk;
                try { chunk = w.frame.rows.next(Bulkgen.grWant(0)); }
                catch (Exception x) { throw genFailure(tag, take.chunks.size(), x); }
                if (chunk == null) break;
                Bulkgen.grCharge(w.account, utf8Length(chunk), 1);
                take.chunks.add(chunk);
            }
            memo.takes.add(take);
        }
    }

    /// A decline. Once the write pass has handed a window to an embedder's
    /// stream ({@code streamed}), a fallback would write a second file after
    /// that prefix, so it is {@code generator-failed} instead (B37).
    private static void decline(GenWindow w, boolean once, boolean streamed, GenMemo fallback, String tag, String rejected, int at) {
        if (streamed && Pull.plWritten(w.st) != 0) throw changed(tag, at);
        if (once) declineWindow(w, fallback, tag, rejected);
    }

    /// {@code generator-failed} at chunk {@code at}, cause {@code gr-changed}:
    /// the rows differ from an earlier pass's (B38), an error in any pass.
    private static NomeException changed(String tag, int at) {
        var cause = Port.newBytes();
        Bulkgen.grChanged(cause);
        return genFailure(tag, at, new IllegalStateException(new String(Port.bytesBlob(cause), java.nio.charset.StandardCharsets.UTF_8)));
    }

    /// {@code streamed}: {@code file} is the embedder's stream (renderTo), not
    /// a buffer the caller discards on a decline (render).
    private boolean renderWindows(String source, Medium medium, java.io.OutputStream file, boolean streamed, GenMemo fallback) {
        if (cfg.expanderName.size() != 1 || cfg.packsAnswer != null || !onlyWindowSetting() || cfg.sheetSrc.size() > 1) return false;
        var g = cfg.expanderGen.get(0);
        String tag = cfg.expanderName.get(0);
        if (g == null || !fallback.takes.isEmpty() || !source.contains("<" + tag + "></" + tag + ">")
                || source.indexOf("<" + tag) != source.lastIndexOf("<" + tag)
                || Pull.plSource(utf8(source.toLowerCase(java.util.Locale.ROOT))) == 0) return false;
        boolean once = !g.replayable;
        var memo = new GenMemo();
        var w = new GenWindow();
        memo.window = w;
        Pull.plOpen(w.st);
        while (Pull.plPhase(w.st) < 3) {
            boolean finished = false;
            boolean replay = once && Pull.plReplays(w.st) != 0;
            try {
                expandLazily(source, memo);
                if (w.invalid || w.frame == null || (w.frame.rows == null && !replay)) {
                    decline(w, once, streamed, fallback, tag, null, 0);
                    finished = true;
                    return false;
                }
                int chunkIndex = 0;
                while (true) {
                    int want;
                    while ((want = Pull.plWant(w.st)) > 0) {
                        String chunk;
                        if (replay) chunk = chunkIndex == w.fields.size() ? null : replayFields(w.fields.get(chunkIndex));
                        else {
                            try { chunk = w.frame.rows.next(want); }
                            catch (Exception x) { throw genFailure(tag, chunkIndex, x); }
                        }
                        if (chunk == null) {
                            // A replayable source read other rows than the first
                            // pass: an error, not a decline (B38).
                            if (Pull.plEnd(w.st) != 0) throw changed(tag, chunkIndex);
                            break;
                        }
                        byte[] data = utf8(chunk);
                        if (!replay) Bulkgen.grCharge(w.account, data.length, 1);
                        chunkIndex++;
                        if (Pull.plChunk(w.st, data, w.bytes) != 0) {
                            decline(w, once, streamed, fallback, tag, chunk, chunkIndex - 1);
                            finished = true; return false;
                        }
                        if (once && !replay) {
                            var fields = Port.newBytes();
                            if (Pull.plValues(data, fields) != 0) {
                                declineWindow(w, fallback, tag, chunk);
                                finished = true; return false;
                            }
                            w.fields.add(Port.bytesBlob(fields));
                        }
                        w.buf.append(chunk);
                        w.bytes += data.length;
                    }
                    if (Pull.plResident(w.st) > 0) {
                        var doc = expandLazily(source, memo);
                        doc.renderOwned = true;
                        doc.resolve(this);
                        doc.fillFaces();
                        if (w.invalid || doc.containerRules()) {
                            decline(w, once, streamed, fallback, tag, null, chunkIndex);
                            finished = true;
                            return false;
                        }
                        var page = project(doc, medium);
                        if (Port.cellsLen(doc.blockMarks) == 0 || Pull.plReason(w.st) != 0) {
                            decline(w, once, streamed, fallback, tag, null, chunkIndex);
                            finished = true;
                            return false;
                        }
                        if (page != null) emitTo(page, doc, file);
                    } else if (Port.cellsLen(w.summary) == 0) {
                        decline(w, once, streamed, fallback, tag, null, chunkIndex);
                        finished = true;
                        return false;
                    }
                    int cut = Pull.plAdvance(w.st);
                    if (cut < 0) { w.buf = new StringBuilder(); w.bytes = 0; break; }
                    byte[] raw = utf8(w.buf.toString());
                    int chars = new String(raw, 0, cut, java.nio.charset.StandardCharsets.UTF_8).length();
                    w.buf.delete(0, chars);
                    w.bytes -= cut;
                }
                finished = true;
            } finally {
                if (w.frame != null && w.frame.rows != null) {
                    Generator rows = w.frame.rows;
                    w.frame = once ? new Frame(w.frame.head, w.frame.tail, w.frame.state, null) : null;
                    try { rows.close(); }
                    catch (Exception x) { if (finished) throw genFailure(tag, Bulkgen.grAtClose(), x); }
                }
            }
        }
        return true;
    }

    /// No job setting but {@code eager-window-pages}, which only picks the
    /// route (EW2, D1876); any other keeps the whole path.
    private boolean onlyWindowSetting() {
        // Nor a job input the windows' writer does not carry (`jbWindowed`,
        // D1884: object streams, encryption and attachments it does).
        if (Pdfjob.jbWindowed(job) == 0) return false;
        for (int k : cfg.settings.keySet()) if (k != Settings.skEagerWindowPages()) return false;
        return true;
    }

    /// BG2b-4b EW2 (D1876; see the Go host's eagerwin.go): an eager document
    /// whose own bytes are a D1818 frame and plain rows ({@code pl-document},
    /// on the bytes, before any parse) and whose rows are above
    /// {@code eager-window-pages} ({@code pl-over}) renders a page window at a
    /// time, each window the head, the rows it holds and the tail expanded as
    /// a small document. The resident rows are one byte range [lo, hi) of the
    /// rows. false before any byte: the caller renders the document whole.
    private boolean renderEager(String source, Medium medium, java.io.OutputStream file, boolean streamed) {
        if (!cfg.expanderName.isEmpty() || cfg.packsAnswer != null || cfg.sheetSrc.size() > 1 || !onlyWindowSetting()) return false;
        byte[] src = utf8(source);
        var span = Port.newCells();
        var ends = Port.newCells();
        // D1910: the screen reads the source's lowering in place (no lowered copy).
        if (Pull.plDocument(src, span, ends) == 0) return false;
        int rows = Pull.plResident(ends);
        if (Pull.plOver(rows) == 0) return false;
        int a = Port.cellsAt(span, 0), b = Port.cellsAt(span, 1);
        // D1902: the pages held for `counter(pages)` (no count pass), and the
        // count pass where the held pages refuse (`pl-held-refused`): nothing
        // has reached the writer then, so the render runs again.
        for (int pass = 0; pass < 2; pass++) {
            int got = eagerWindows(source, medium, file, streamed, src, ends, rows, a, b, pass == 0);
            if (got >= 0) return got == 1;
        }
        return false;
    }

    /// The eager window loop, the pages held or counted: 1 rendered, 0
    /// declined, -1 the held pages refused before any byte (D1902).
    private int eagerWindows(String source, Medium medium, java.io.OutputStream file, boolean streamed, byte[] src, Port.Cells ends, int rows, int a, int b, boolean held) {
        var memo = new GenMemo();
        var w = new GenWindow();
        memo.window = w;
        try {
            return eagerLoop(source, medium, file, streamed, src, ends, rows, a, b, held, memo, w);
        } finally {
            if (w.heldStore != null) w.heldStore.close();
        }
    }

    private int eagerLoop(String source, Medium medium, java.io.OutputStream file, boolean streamed, byte[] src, Port.Cells ends, int rows, int a, int b, boolean held, GenMemo memo, GenWindow w) {
        Pull.plOpen(w.st);
        if (held) Pull.plHold(w.st);
        while (Pull.plPhase(w.st) < 3) {
            int lo = 0, hi = 0, r = 0;
            while (true) {
                int want;
                while ((want = Pull.plWant(w.st)) > 0) {
                    if (r == rows) {
                        // The same bytes every pass: a digest mismatch is nome's bug.
                        if (Pull.plEnd(w.st) != 0) throw new IllegalStateException("eager-windows: the document's rows changed between passes");
                        break;
                    }
                    int next = Math.min(r + want, rows);
                    int stop = next == rows ? b - a : Pull.plRowEnd(ends, next - 1);
                    if (Pull.plChunkIn(w.st, src, a + hi, a + stop, hi - lo) != 0) return eagerDecline(w, streamed) ? 1 : 0;
                    hi = stop;
                    r = next;
                }
                if (Pull.plResident(w.st) > 0) {
                    byte[] doc = new byte[a + (hi - lo) + (src.length - b)];
                    System.arraycopy(src, 0, doc, 0, a);
                    System.arraycopy(src, a + lo, doc, a, hi - lo);
                    System.arraycopy(src, b, doc, a + (hi - lo), src.length - b);
                    var d = expandLazily(new String(doc, java.nio.charset.StandardCharsets.UTF_8), memo);
                    d.renderOwned = true;
                    d.resolve(this);
                    d.fillFaces();
                    if (d.containerRules()) return eagerDecline(w, streamed) ? 1 : 0;
                    var page = project(d, medium);
                    if (Pull.plReason(w.st) == Pull.plHeldRefused()) return -1;
                    if (Pull.plReason(w.st) != 0) return eagerDecline(w, streamed) ? 1 : 0;
                    if (Pull.plPhase(w.st) == 2 && page != null) {
                        emitTo(page, d, file);
                        if (Pull.plReason(w.st) == Pull.plHeldRefused()) return -1;
                    }
                } else if (Port.cellsLen(w.summary) == 0) return eagerDecline(w, streamed) ? 1 : 0;
                int cut = Pull.plAdvance(w.st);
                if (cut < 0) break;
                lo += cut;
            }
        }
        return 1;
    }

    /// A layout decline on the eager route: the whole path renders the
    /// document, unless a write window already reached the embedder's stream.
    private static boolean eagerDecline(GenWindow w, boolean streamed) {
        ewDeclined(Pull.plReason(w.st), 0);
        if (streamed && Pull.plWritten(w.st) != 0)
            throw new RuntimeException("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        return false;
    }

    // ------------------------------------------------- EW5 (D1897; D1970 here)
    //
    // BG2b-4b EW5: THE WINDOW LOOP OVER A RESIDENT DOCUMENT, the Go host's
    // eagerwin.go (`renderUnits`, `unitsWindows`, `unitsPlain`) and the Rust
    // host's `render_units`. The document is expanded, resolved and cascaded
    // once (`ewPrepare`), the census cuts its flow into units, and each window
    // is EW4's window document over units [lo, hi), projected and, in the
    // write pass, emitted; then dropped. Kin's cursor (`nome.pull`) carries
    // the page offset, the total, the column summary, the footnotes and the
    // writer state; the named strings (`mg-carry-*`), the bookmark and link
    // records, the plain-glyph verdict and the forward facts ride in the
    // GenWindow as the Go host's do. Every cut and every pass is kin's.

    /// D1962: the last eager window decline on this thread, {reason, detail}
    /// as the Go host's `declineProbe` sees it, or {0, windows} for a render
    /// EW5's loop took; a test seam ({@link #ewTakeDecline}); a declined
    /// render goes on whole.
    private static final ThreadLocal<int[]> EW_DECLINE = ThreadLocal.withInitial(() -> new int[] {0, 0});

    static void ewDeclined(int reason, int detail) {
        int[] d = EW_DECLINE.get();
        d[0] = reason;
        d[1] = detail;
    }

    /// The last eager window decline on this thread since the last call, and
    /// none after it.
    static int[] ewTakeDecline() {
        int[] d = EW_DECLINE.get();
        int[] got = {d[0], d[1]};
        d[0] = 0;
        d[1] = 0;
        return got;
    }

    /// The document as {@code render} holds it where the projection would
    /// build the box tree (EW4): expanded and resolved, its `@media` marks
    /// taken against m, the page medium and the viewport guess made,
    /// generated content and the display arena filled.
    Document ewPrepare(String source, Medium m) {
        Document d = expandLazily(source, new GenMemo());
        d.renderOwned = true;
        d.resolve(this);
        if (d.pendingFaces() == 0) ewPrefix(d, m);
        else {
            while (true) {
                long before = Port.faceWants();
                ewPrefix(d, m);
                if (Port.faceWants() == before || !d.refillFaces(before)) break;
            }
        }
        return d;
    }

    private void ewPrefix(Document d, Medium m) {
        d.media(this, m);
        d.viewportGuess(d.pageMedium(m));
        d.display(this);
    }

    /// The route's test on the source alone, before any parse: the
    /// configuration the windows carry, and a source past the threshold (its
    /// UTF-8 bytes are at least its census weight).
    private boolean unitsScreen(String source) {
        if (!cfg.expanderName.isEmpty() || cfg.packsAnswer != null || cfg.sheetSrc.size() > 1 || !onlyWindowSetting()) return false;
        return Eagerwin.ewOver(utf8Length(source)) == 1;
    }

    /// EW5's answer: whether it rendered, the windows it wrote (minus
    /// `pl-token-mismatch` where a resumed window missed its token, EW6), and
    /// the prepared document when it did not and no window touched it.
    static final class Units {
        boolean ok;
        int windows;
        Document prepared;
        Units(boolean ok, int windows, Document prepared) { this.ok = ok; this.windows = windows; this.prepared = prepared; }
    }

    /// EW5's window loop into {@code file}, {@code pages} a window's pages (0:
    /// `pw-pages`), past the threshold unless {@code force}.
    private Units renderUnits(java.io.OutputStream file, boolean streamed, String source, Medium m, int pages, boolean force) {
        Document d = ewPrepare(source, m);
        if (!d.ewCuttable() || d.containerRules() || d.ewPictures()) {
            ewDeclined(Pull.plUnitsWhy(0, 0, Port.newCells(), 0), -1);
            return new Units(false, 0, d);
        }
        Document.EwCensus c = d.ewCensus(this);
        int kind = Eagerwin.ewKind(c.tree, c.units, c.spine, c.n);
        // D1962: a refusal names its reason (`pl-units-why`).
        int why = Pull.plUnitsWhy(1, kind, c.res, force ? 1 : 0);
        if (why != 0) {
            int detail = kind == 0 ? -2 : Port.cellsAt(c.res, 0) | Port.cellsAt(c.res, 1) | Port.cellsAt(c.res, 2);
            ewDeclined(why, detail);
            return new Units(false, 0, d);
        }
        Port.Cells idx = d.ewGroups(c.ids, c.units);
        int stride = Eagerwin.ewUnitStride();
        // The units' weights summed from the first (`weight(a, b)` is
        // sum[b] - sum[a], the I32 sums the Go host's loop makes).
        int[] sum = new int[c.n + 1];
        int[] node = new int[c.n];
        for (int u = 0; u < c.n; u++) {
            sum[u + 1] = sum[u] + Port.cellsAt(c.units, u * stride + 3);
            node[u] = Port.cellsAt(c.ids, Port.cellsAt(c.units, u * stride));
        }
        int spine = Port.cellsAt(c.ids, c.spine);
        // D1902: held pages, and the count pass where they refuse; EW8
        // (D1932): a document with page references takes the count passes.
        boolean[] routes = c.forward ? new boolean[] {false} : new boolean[] {true, false};
        for (boolean held : routes) {
            int[] got = unitsWindows(file, streamed, d, c, idx, m, kind, pages, spine, node, sum, held);
            if (got[2] == 0) {
                // D1970: and a render the loop took, as (0, its windows).
                if (got[0] == 1) ewDeclined(0, got[1]);
                return new Units(got[0] == 1, got[1], null);
            }
        }
        return new Units(false, 0, null);
    }

    /// renderUnits' loop, the pages held or counted: {rendered, windows,
    /// again}; again 1 where the held pages refused before any byte (D1902).
    private int[] unitsWindows(java.io.OutputStream file, boolean streamed, Document d, Document.EwCensus c, Port.Cells idx,
            Medium m, int kind, int pages, int spine, int[] node, int[] sum, boolean held) {
        GenWindow gw = new GenWindow();
        try {
            return unitsLoop(file, streamed, d, c, idx, m, kind, pages, spine, node, sum, held, gw);
        } finally {
            if (gw.heldStore != null) gw.heldStore.close();
        }
    }

    private static void ewClone(Port.Cells to, Port.Cells from) {
        Port.cellsDrop(to, 0);
        Port.cellsAppend(to, from, 0, Port.cellsLen(from));
    }

    private int[] unitsLoop(java.io.OutputStream file, boolean streamed, Document d, Document.EwCensus c, Port.Cells idx,
            Medium m, int kind, int pages, int spine, int[] node, int[] sum, boolean held, GenWindow gw) {
        int n = c.n;
        Pull.plOpenUnits(gw.st, kind, pages);
        if (held) Pull.plHold(gw.st);
        // EW8 (D1932, D1944): the forward facts' table over the resident
        // document and the spine, whose ancestors no window holds whole.
        // D2011: the spans are the census's (`ew-spans`): the spine's flat
        // ancestors and the `display: contents` elements it looked through.
        if (c.forward) {
            Port.Cells spans = Port.newCells();
            Eagerwin.ewSpans(c.tree, c.ids, c.spine, spans);
            Pageref.xpFwdOpen(gw.fwd, gw.fids, d.nodes, d.attrs, d.text, d.documentElement(), spans);
        }
        int windows = 0;
        // D1898, D1920: the plain-glyph verdict where the body and margin
        // pairs meet, and every other glyph's (see the Go host).
        Port.Cells sim = Port.newCells(), notes = Port.newCells();
        int body = -2, plain = held ? -1 : -2;
        Port.Cells snap = Port.newCells(), snapSum = Port.newCells(), snapCarry = Port.newCells();
        int snapLo = 0, snapHi = 0;
        int[] decline = {0, 0, 0};
        while (Pull.plPhase(gw.st) < 3) {
            int lo = 0, hi = 0;
            // EW7 (D1899, D1900): each pass carries the named strings from an
            // empty table, and the write pass gathers the bookmark records.
            Margin.mgCarryOpen(gw.carry);
            gw.marks = Port.newCells();
            gw.mbytes = Port.newCells();
            Port.cellsDrop(gw.links, 0);
            Port.cellsDrop(gw.lbytes, 0);
            // EW8 (D1932): a pass records the table afresh; a count pass run
            // again merges its own body pairs from none.
            Pageref.xpFwdPass(gw.fwd);
            if (Pull.plPhase(gw.st) == 1) { sim = Port.newCells(); body = -2; }
            while (true) {
                if (kind == 2) {
                    while (hi < n && (sum[hi] - sum[lo] < Pull.plTarget(gw.st) || hi < lo + 2)) hi++;
                    if (hi == n && Pull.plLast(gw.st) == 0) Pull.plEnd(gw.st);
                } else {
                    for (int want = Pull.plWant(gw.st); want > 0; want = Pull.plWant(gw.st)) {
                        if (hi == n) { Pull.plEnd(gw.st); break; }
                        int next = Math.min(hi + want, n);
                        for (int u = hi; u < next; u++) Pull.plPushUnit(gw.st, u - lo + 1);
                        hi = next;
                    }
                }
                Port.Cells kept = Port.newCells();
                Document wd = d.ewWindow(idx, lo, hi, kept);
                Pageref.xpFwdWindow(gw.fwd, kept);
                if (kind == 2) {
                    Pull.plUnitsReset(gw.st, Ewslice.ewsNew(kept, spine));
                    for (int u = lo; u < hi; u++) Pull.plPushUnit(gw.st, Ewslice.ewsNew(kept, node[u]));
                }
                if (Pull.plPhase(gw.st) == 1) {
                    ewClone(snap, gw.st);
                    ewClone(snapSum, gw.summary);
                    ewClone(snapCarry, gw.carry);
                    snapLo = lo;
                    snapHi = hi;
                }
                GenMemo memo = new GenMemo();
                memo.window = gw;
                wd.gens = memo;
                Projection p = project(wd, m);
                int why = Pull.plReason(gw.st);
                if (why == Pull.plHeldRefused()) return new int[] {0, 0, 1};
                if (why == Pull.plGrow()) {
                    if (Pull.plGrowWindow(gw.st) == 0) { eagerDecline(gw, streamed); return decline; }
                    continue;
                }
                if (why == Pull.plTokenMismatch()) {
                    // EW6 (D1904): the window laid out again from its anchor
                    // did not reach its token; production renders whole and
                    // the loop's oracle is told.
                    eagerDecline(gw, streamed);
                    return new int[] {0, -why, 0};
                }
                if (why != 0) { eagerDecline(gw, streamed); return decline; }
                int phase = Pull.plPhase(gw.st);
                if (phase == 1) {
                    body = Emitfile.efPlainBodyLast(sim, gw.uni == null ? Port.newCells() : gw.uni, gw.st);
                } else if (phase == 2 && p != null) {
                    Port.Cells uni = p.uniCells();
                    boolean clash = Emitfile.efPlainNote(notes, gw.plain, uni, gw.st) == 1;
                    int got = Emitfile.efPlainCollision(sim, uni, gw.st);
                    if (clash || (got > -2 && got != plain) || (Pull.plLast(gw.st) == 1 && Emitfile.efPlainCheck(notes, sim) == 1)) {
                        if (held) return new int[] {0, 0, 1};
                        eagerDecline(gw, streamed);
                        return decline;
                    }
                    emitTo(p, wd, file);
                    if (Pull.plReason(gw.st) == Pull.plHeldRefused()) return new int[] {0, 0, 1};
                    windows++;
                }
                int cut;
                if (kind == 2) {
                    int prefix = Port.cellsAt(gw.st, 4), used = Port.cellsAt(gw.st, 7);
                    cut = Pull.plUnitAdvance(gw.st, sum[lo + used] - sum[lo + prefix]);
                } else cut = Pull.plAdvance(gw.st);
                if (cut < 0) break;
                // What left the committed window enters the next (D1899).
                Margin.mgCarryCommit(gw.carry);
                lo += cut;
            }
            // EW8 (D1932): a count pass is a round -- run again until one
            // reproduces the table it read; the write pass must have.
            if (Projloop.pjFwdNext(gw.st, gw.fwd) == 1) {
                if (Pull.plReason(gw.st) == Pull.plFwdMismatch())
                    throw new IllegalStateException("eager-windows: the write pass's page references are not the count pass's");
                eagerDecline(gw, streamed);
                return decline;
            }
            if (Pull.plPhase(gw.st) == 1) continue;
            if (Pull.plPhase(gw.st) == 2 && plain == -2) {
                plain = unitsPlain(d, idx, m, snap, snapSum, snapCarry, gw.fwd, gw.fids, snapLo, snapHi, body, Pull.plTotal(gw.st));
                Pull.plSetPlain(gw.st, plain);
                // D1920: the count pass's merged body map, the whole's.
                gw.plain = sim;
                sim = Port.newCells();
            }
        }
        return new int[] {1, windows, 0};
    }

    /// D1898's verdict for the write pass (see the Go host's `unitsPlain`):
    /// the count pass's last window projected again as the write pass will
    /// for the whole document's first margin pair; the glyph when it is the
    /// whole's last body pair, else -1.
    private int unitsPlain(Document d, Port.Cells idx, Medium m, Port.Cells snap, Port.Cells sum, Port.Cells carry,
            Port.Cells fwd, Port.Cells fids, int lo, int hi, int body, int total) {
        if (body < 0) return -1;
        GenWindow tmp = new GenWindow();
        Port.cellsAppend(tmp.st, snap, 0, Port.cellsLen(snap));
        Port.cellsAppend(tmp.summary, sum, 0, Port.cellsLen(sum));
        Port.cellsAppend(tmp.carry, carry, 0, Port.cellsLen(carry));
        // EW8 (D1932): the settled table, read as the write pass will; the
        // copy's records go nowhere.
        Port.cellsAppend(tmp.fwd, fwd, 0, Port.cellsLen(fwd));
        Port.cellsAppend(tmp.fids, fids, 0, Port.cellsLen(fids));
        Port.cellsSet(tmp.st, 0, 2);
        Port.cellsSet(tmp.st, 3, total);
        Port.Cells kept = Port.newCells();
        Document wd = d.ewWindow(idx, lo, hi, kept);
        Pageref.xpFwdWindow(tmp.fwd, kept);
        GenMemo memo = new GenMemo();
        memo.window = tmp;
        wd.gens = memo;
        if (project(wd, m) == null || tmp.uni == null) return -1;
        return Emitfile.efPlainMarginFirst(tmp.uni, tmp.st) == body ? body : -1;
    }

    /// EW5's window loop with windows of {@code pages} pages, whatever the
    /// document's size and the byte route (the oracle and the measurements
    /// force the general path with it; see the Go host's `EwLoopRender`): the
    /// PDF and the windows written, null where the loop declined; a resumed
    /// window that did not reach its break token (EW6) is a fault.
    ///
    /// Internal: for nome's own gates and tests, not part of the supported
    /// API (package-private).
    Object[] ewLoopRender(String source, Medium m, int pages) {
        return NomeException.guard(() -> { try (var scope = scope()) {
            var buf = new java.io.ByteArrayOutputStream();
            Units u = renderUnits(buf, false, source, m, pages, true);
            if (u.windows < 0) throw new IllegalStateException("nome: a resumed window did not reach its token (reason " + (-u.windows) + ")");
            return u.ok ? new Object[] {buf.toByteArray(), u.windows} : null;
        } });
    }

    /// {@link #ewLoopRender} into {@code out}, as renderTo writes: the
    /// windows written, 0 where the loop declined.
    int ewLoopRenderTo(java.io.OutputStream out, String source, Medium m, int pages) {
        return NomeException.guard(() -> { try (var scope = scope()) {
            Units u = renderUnits(out, true, source, m, pages, true);
            if (u.windows < 0) throw new IllegalStateException("nome: a resumed window did not reach its token (reason " + (-u.windows) + ")");
            return u.ok ? u.windows : 0;
        } });
    }

    static final class GenMemo {
        GenWindow window;
        final java.util.List<GenTake> takes = new java.util.ArrayList<>();
        int at;
    }

    /// The {@code generator-failed} refusal at {@code at}, its cause kept.
    static NomeException genFailure(String tag, int at, Throwable cause) {
        Port.Bytes out = Port.newBytes();
        Bulkgen.grFailed(utf8(tag), at, out);
        String msg = new String(Port.bytesBlob(out), java.nio.charset.StandardCharsets.UTF_8) + cause.getMessage();
        return NomeException.diagnosed(msg, cause);
    }

    /// A string's UTF-8 length, which is what kin charges.
    static int utf8Length(String s) {
        long n = 0;
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x80) n += 1;
            else if (c < 0x800) n += 2;
            else if (Character.isHighSurrogate(c) && i + 1 < s.length() && Character.isLowSurrogate(s.charAt(i + 1))) { n += 4; i++; }
            else n += 3;
        }
        return (int) Math.min(n, Integer.MAX_VALUE);
    }

    /// A generator element's answer: open (or the memo), every chunk drained
    /// in order into the shadow root, close -- which always runs.
    private Answer generated(Document d, Context ctx, GenReg g) {
        String tag = ctx.tagName();
        GenMemo m = d.gens;
        int at = m.at++;
        if (m.window != null) {
            var w = m.window;
            if (at != 0) { w.invalid = true; return Answer.declined(); }
            if (w.frame == null) {
                try { w.frame = g.open.open(ctx); }
                catch (Exception x) { throw genFailure(tag, Bulkgen.grAtOpen(), x); }
                if (w.frame == null) { w.invalid = true; return Answer.declined(); }
                w.account = Port.newCells();
                Bulkgen.grCharge(w.account, utf8(w.frame.head).length + utf8(w.frame.tail).length, 0);
                w.invalid = Pull.plFrame(utf8(w.frame.head.trim().toLowerCase(java.util.Locale.ROOT)), utf8(w.frame.tail.trim())) == 0;
            }
            var answer = new Answer();
            answer.shadow = w.frame.head + w.buf.toString() + w.frame.tail;
            answer.state = w.frame.state;
            return answer;
        }
        while (m.takes.size() <= at) m.takes.add(null);
        boolean keep = !g.replayable;
        GenTake take = m.takes.get(at);
        Generator rows = null;
        boolean ended;
        if (keep && take != null && take.tag.equals(tag) && take.done) {
            ended = true;
        } else {
            take = new GenTake(tag);
            Frame f;
            try {
                f = g.open.open(ctx);
            } catch (Exception x) {
                throw genFailure(tag, Bulkgen.grAtOpen(), x);
            }
            if (f == null) f = new Frame("", "", null);
            take.frame = f;
            rows = f.rows;
            ended = rows == null;
            if (keep) m.takes.set(at, take);
        }
        boolean finished = false;
        try {
            Frame f = take.frame;
            Bulkgen.grCharge(d.genAcct(), utf8Length(f.head) + utf8Length(f.tail), 0);
            StringBuilder sb = new StringBuilder(f.head);
            for (int i = 0; ; i++) {
                while (i >= take.chunks.size() && !ended) {
                    String s;
                    try {
                        s = rows.next(Bulkgen.grWant(0));
                    } catch (Exception x) {
                        throw genFailure(tag, take.chunks.size(), x);
                    }
                    if (s == null) {
                        ended = true;
                        take.done = keep;
                    } else {
                        take.chunks.add(s);
                    }
                }
                if (i >= take.chunks.size()) break;
                String s = take.chunks.get(i);
                Bulkgen.grCharge(d.genAcct(), utf8Length(s), 1);
                sb.append(s);
            }
            sb.append(f.tail);
            finished = true;
            Answer a = new Answer();
            a.shadow = sb.toString();
            a.state = f.state;
            return a;
        } finally {
            if (rows != null) {
                try {
                    rows.close();
                } catch (Exception x) {
                    if (finished) throw genFailure(tag, Bulkgen.grAtClose(), x);
                }
            }
        }
    }

    final Config cfg;

    /**
     * AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC 5.5's
     * mechanism: a setting is read through the port by a call that takes only its
     * own name, so nothing hands one down the call graph -- the host installs it
     * where the port can see it. The format and raster DPI are part of this
     * engine's emission job. Other numeric settings and the limits are kept on the engine and installed on
     * the thread for the length of each call (scope, D1495).
     */
    public Engine(Config cfg) {
        Port.cellsAppend(this.job, cfg.job, 0, Port.cellsLen(cfg.job));
        this.installedLimits.putAll(cfg.limits);
        for (java.util.Map.Entry<Integer, Integer> e : cfg.settings.entrySet()) {
            int kind = e.getKey();
            if (kind == Settings.skOutputFormat() || kind == Settings.skRasterDpi()
                    || kind == Settings.skSvgText()) {
                Pdfjob.jbPutOption(job, kind, e.getValue());
            } else {
                this.installedSettings.put(kind, e.getValue());
            }
        }
        Port.Bytes pack = Port.newBytes();
        Hyphenreg.hrPack(cfg.hyph, pack);
        this.hyph = Port.bytesBlob(pack).clone();
        this.entropy = cfg.entropy != null ? cfg.entropy : PLATFORM_ENTROPY::nextBytes;
        this.executor = cfg.executor;
        this.raster = cfg.raster == null ? null : rasterInstall(cfg.raster);
        this.spill = cfg.spill;
        this.cfg = cfg;
    }

    /** This engine's identity and the limits and settings it installs on the thread for each call (D1495). */
    private final long id = Port.nextEngineId();
    private final java.util.Map<Integer, Integer> installedSettings = new java.util.HashMap<>();
    private final java.util.Map<Integer, Integer> installedLimits = new java.util.HashMap<>();

    /** Puts this engine's limits, settings and dictionaries in force on the thread until closed (D1495). */
    Port.EngineInstall scope() { return Port.EngineInstall.enter(id, installedSettings, installedLimits, hyph); }

    /** Where this engine's stages run their independent units (PP0, D1472); null is serial. */
    final Executor executor;

    /** This engine's raster backend and its capability bits (D1728); null is the built-in. */
    final Port.RasterInstall raster;

    /** A backend with its capability bits: each word kin knows, by `rt-cap-of`. */
    static Port.RasterInstall rasterInstall(RasterBackend b) {
        long caps = 0;
        java.util.List<String> words = b.capabilities();
        if (words != null) for (String w : words) {
            int k = w == null ? -1 : Rastertape.rtCapOf(w.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (k >= 0) caps |= 1L << k;
        }
        return new Port.RasterInstall(b.name(), () -> {
            RasterSession s = b.open();
            return s == null ? null : new RasterPortAdapter(s);
        }, b.concurrency() == RasterBackend.Concurrency.SERIAL, caps);
    }

    /** Opens each emission's spill (BG1a); null is {@link Spill#memory()}. */
    private final java.util.concurrent.Callable<Spill> spill;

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
    Port.Cells withEntropy(Port.Cells job) {
        if (Pdfjob.jbEncrypting(job) != 1) return job;
        byte[] b = new byte[Pdfjob.jbEntropyBytes()];
        try {
            entropy.accept(b);
        } catch (RuntimeException e) {
            throw new RuntimeException("entropy-unavailable: the engine's entropy source failed: " + e.getMessage(), e);
        }
        Port.Cells own = Port.newCells();
        Pdfjob.jbWithEntropy(job, b, own);
        return own;
    }

    /** The registered hyphenation dictionaries, packed (B15): installed on the
     *  thread here and again by every stage that runs the text pass. */
    final byte[] hyph;

    /** The config's job table as it was when this engine was built (D1300). */
    final Port.Cells job = Port.newCells();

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
        c.devicePixelRatio = Srcset.ssOne();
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
    static String quirksSheet() {
        return sheetText(1);
    }

    /// The six blocks that are presentational hints, with every selector
    /// wrapped in `:where()`.
    ///
    /// AT THE AUTHOR ORIGIN AND NOT THE UA ONE, which is HTML's own sentence:
    /// an `<img align=left>` must lose to an author's `img { float: none }`,
    /// and zero is the smallest specificity there is.
    static String hintsSheet() {
        return sheetText(2);
    }

    /// The one block that applies only when the document's encoding is
    /// ISO-8859-8 -- visual-order Hebrew, whose bytes are already in display
    /// order, so the bidi algorithm must not reorder them a second time.
    static String encodingSheet() {
        return sheetText(3);
    }

    /// One of the four, as text. THE ARENA IS FILLED AND THEN READ AS BYTES,
    /// which is what the Go half does: `ua-fill` answers how many cells it
    /// wrote and every cell is one byte of ASCII.
    private static String sheetText(int which) {
        Port.Cells cs = Port.newCells();
        int n = 0;
        if (which == 0) {
            n = Ua.uaFill(cs);
        } else if (which == 1) {
            n = Ua.quirksFill(cs);
        } else if (which == 2) {
            n = Ua.hintsFill(cs);
        } else {
            n = Ua.encodingFill(cs);
        }
        byte[] b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) Port.cellsAt(cs, i);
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
    public Projection project(Document d, Medium given) { return NomeException.guard(() -> { try (var scope = scope()) { return projectTimed(d, given); } }); }
    private Projection projectTimed(Document d, Medium given) { Executor was=Port.installExecutor(executor); try { long started=System.nanoTime(); Projection result=projectFaces(d,given);Limits.lkStage(System.nanoTime()-started); return result; } finally { Port.installExecutor(was); } }
    // R1: a stage that asked for a pending face runs again once filled.
    private Projection projectFaces(Document d, Medium given) {
        if (d.pendingFaces()==0) return projectStage(d,given);
        while (true) {
            long before=Port.faceWants(); Projection p=projectStage(d,given);
            if (Port.faceWants()==before || !d.refillFaces(before)) return p;
        }
    }
    /// One projection and, for a document with `@container` rules, SPEC 2.2's
    /// loop one level out (D1323); see the Go host.
    private Projection projectStage(Document d, Medium given) {
        Projection p = projectOnce(d, given);
        if (!d.containerRules()) return p;
        for (int round = 0; round < Cq.cqRounds(); round++) {
            if (d.measureContainers(this, p.fragsCells(), p.medium) == 0) break;
            p = projectOnce(d, given);
        }
        return p;
    }

    private Projection projectOnce(Document d, Medium given) {
        d.media(this, given);
        Medium m = d.pageMedium(given);
        // The viewport is the first page's page area (D1225); see the Go host.
        d.viewportGuess(m);
        d.boxTree(this);
        if (d.renderOwned) d.releaseCascade();
        // Kin selects geometry after root break propagation (D1124).
        Port.Cells geo = Port.newCells();
        Port.Cells facts = Port.newCells();
        Port.Cells model = Port.newCells();
        d.layoutFacts(this, facts, model);
        d.boxTree(this);
        Port.Cells brk = Port.newCells();
        Port.Cells frags = Port.newCells();
        Port.Cells placed = Port.newCells();
        Port.Cells windows = Port.newCells();
        Port.Cells texts = Port.newCells();
        Port.Cells runs = Port.newCells();
        Port.Cells uni = Port.newCells();
        Port.Cells out = Port.newCells();
        Port.Cells info = Port.newCells();
        int svgRequest=d.projectLoop(facts, model, brk, frags, placed, windows, texts, runs,
            uni, out, info, geo, m);
        if (Port.cellsLen(info) == 0) return null;
        Projection p=new Projection(out,
            Port.cellsAt(info, Projloop.pjInfoBoxes()),
            Port.cellsAt(info, Projloop.pjInfoPages()),
            Port.cellsAt(info, Projloop.pjInfoRounds()),
            Port.cellsAt(info, Projloop.pjInfoSettled()) == 1, frags, placed,
            windows, m.mode, texts, runs, uni, Port.cellsAt(geo, Pagectx.pcxGeoInlineField(m.mode)),
            Port.cellsAt(geo, Pagectx.pcxGeoRoomField(m.mode)),
            Port.cellsAt(geo, Pagectx.pcxGeoStride() + Pagectx.pcxGeoRoomField(m.mode)), geo,
            Port.cellsAt(info, Projloop.pjInfoProgression()));
        p.medium = m;
        p.missing = Port.cellsAt(info, Projloop.pjInfoMissing());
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
    public byte[] emit(Projection p, Document d) { return NomeException.guard(() -> { try (var scope = scope()) { return emitBytes(p, d); } }); }

    /**
     * SPEC 8's {@code emit}, the file written to {@code out} as it is made
     * (BG1a, D1623) instead of answered: the bytes are {@link #emit}'s. A
     * stream that throws stops the emission with the {@link NomeException}
     * {@code sink-failed} (kind refused, the stream's exception its cause);
     * {@code out} may then hold a prefix of the file. A file nome refuses
     * after its first bytes reached {@code out} is {@code emit-incomplete}.
     * The stream is not closed.
     */
    public void emitTo(Projection p, Document d, java.io.OutputStream out) {
        NomeException.guard(() -> { try (var scope = scope()) { emitTimed(p, d, out, true); return null; } });
    }

    /** SPEC 8's {@code render}, the file written to {@code out} as it is made (BG1a); see {@link #emitTo}. */
    public void renderTo(String source, Medium m, java.io.OutputStream out) {
        NomeException.guard(() -> { try (var scope = scope()) { renderToStage(source, m, out, new GenMemo()); return null; } });
    }

    /// With the render's generator memo (BG3a): the render a {@code Packs}
    /// answer runs again shares it.
    private void renderToStage(String source, Medium m, java.io.OutputStream out, GenMemo memo) {
        boolean scene = !cfg.vtTime.isEmpty();
        if (!scene && (renderWindows(source, m, out, true, memo) || renderEager(source, m, out, true))) return;
        // EW5 (D1897, D1970): see renderStage.
        Document d = null;
        if (!scene && unitsScreen(source)) {
            Units u = renderUnits(out, true, source, m, 0, false);
            if (u.ok) return;
            d = u.prepared;
        }
        if (d == null) {
            d = expandLazily(source, memo);
            d.renderOwned = true;
            d.resolve(this);
        }
        Projection p = project(d, m);
        Packs ps = cfg.packsAnswer;
        if (ps != null && (ps.mode() != Packs.NEVER || ps.required())) {
            Config next = cfg.copy();
            next.packsAnswer = null;
            if (ps.answer(next, p) > 0) { Engine again = new Engine(next); try (var scope = again.scope()) { again.renderToStage(source, m, out, d.gens); } return; }
        }
        emitTo(p, d, out);
    }

    /** The bytes path is the writer path into a buffer (BG1a); a refused file answers no bytes. */
    private byte[] emitBytes(Projection p, Document d) {
        java.io.ByteArrayOutputStream b = new java.io.ByteArrayOutputStream();
        if (emitTimed(p, d, b, false) < 0) return new byte[0];
        return b.toByteArray();
    }

    private int emitTimed(Projection p, Document d, java.io.OutputStream out, boolean strict) {
        Executor was = Port.installExecutor(executor);
        Port.RasterRun run = Port.rasterRun(raster);
        Port.RasterRun wasRaster = Port.installRaster(run);
        try {
            long started = System.nanoTime();
            int result = emitFaces(p, d, out, strict);
            Limits.lkStage(System.nanoTime() - started);
            return result;
        } finally {
            Port.installExecutor(was);
            Port.installRaster(wasRaster);
            if (run != null) run.close();
        }
    }

    /**
     * What an emission writes to (BG1a): the writer while no face has been
     * wanted in this attempt, a held buffer after. A document still waiting
     * on faces may run the stage more than once (R1); a later attempt does
     * not write again what an earlier one wrote, but checks it makes the same
     * bytes there ({@code emit-incomplete} if not). See the Go host's emitTo.
     */
    private static final class StreamSink extends java.io.OutputStream {
        static final long OFFSET = 0xcbf29ce484222325L, PRIME = 0x100000001b3L;
        final java.io.OutputStream to;
        long written, hash = OFFSET, before, verify, vhash;
        java.io.ByteArrayOutputStream held = new java.io.ByteArrayOutputStream();
        boolean diverted;
        StreamSink(java.io.OutputStream to) { this.to = to; }
        static long fnv(long h, byte[] b, int off, int len) {
            for (int i = 0; i < len; i++) h = (h ^ (b[off + i] & 0xff)) * PRIME;
            return h;
        }
        void attempt(long before) { this.before = before; verify = written; vhash = OFFSET; held.reset(); diverted = false; }
        @Override public void write(int x) throws java.io.IOException { write(new byte[] {(byte) x}, 0, 1); }
        @Override public void write(byte[] b, int off, int len) throws java.io.IOException {
            if (verify > 0) {
                int k = (int) Math.min(len, verify);
                vhash = fnv(vhash, b, off, k);
                verify -= k; off += k; len -= k;
                if (verify == 0 && vhash != hash)
                    throw new IllegalStateException("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
                if (len == 0) return;
            }
            if (!diverted && Port.faceWants() != before) diverted = true;
            if (diverted) { held.write(b, off, len); return; }
            to.write(b, off, len);
            written += len;
            hash = fnv(hash, b, off, len);
        }
        void finish(boolean ok) {
            if (!ok) return;
            if (verify > 0)
                throw new IllegalStateException("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
            if (held.size() > 0) {
                try { held.writeTo(to); }
                catch (java.io.IOException x) { throw new RuntimeException("sink-failed: the output writer refused the file's bytes after " + written + " of them: " + x.getMessage(), x); }
                written += held.size();
            }
        }
    }

    /** Stage 3 into {@code out}, answering kin's answer; see {@link StreamSink}. */
    private int emitFaces(Projection p, Document d, java.io.OutputStream out, boolean strict) {
        StreamSink sink = new StreamSink(out);
        int answer;
        while (true) {
            long before = Port.faceWants();
            sink.attempt(before);
            answer = emitStage(p, d, sink);
            if (d.pendingFaces() == 0 || Port.faceWants() == before || !d.refillFaces(before)) break;
        }
        sink.finish(answer >= 0);
        if (answer < 0 && sink.written > 0 && strict)
            throw new RuntimeException("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        return answer;
    }

    private Spill openSpill() {
        if (spill == null) return Spill.memory();
        try {
            Spill s = spill.call();
            if (s == null) throw new java.io.IOException("the spill opener answered null");
            return s;
        } catch (Exception x) {
            throw new RuntimeException("spill-failed: the spill could not be opened: " + x.getMessage(), x);
        }
    }

    private int emitStage(Projection p, Document d, java.io.OutputStream sink) {
        Projection.PaintInputs paint = p.paintInputs(this, d, p.pages());
        Port.Cells keys = Port.newCells(), out = Port.newCells();
        d.requireResolved();
        byte[][] pictures = d.emissionPictures(this, keys, p.geoCells());
        int bgBase = Emitfile.efBgBase(keys);
        // D1884: ONE ENTROPY DRAW A RENDER. The windows' file is one file, so
        // its keys and identifier come from the first write window's draw.
        Port.Cells emitJob;
        if (d.gens.window != null) {
            if (d.gens.window.job == null) d.gens.window.job = withEntropy(job);
            emitJob = d.gens.window.job;
        } else emitJob = withEntropy(job);
        Spill s = openSpill();
        int answer;
        try (s) {
            Port.Emission emission = new Port.Emission(sink, new SpillPort(s));
            if (d.gens.window != null) {
                if (d.gens.window.heldStore == null)
                    d.gens.window.heldStore = new Port.HeldStore(spill == null ? null : () -> {
                        Spill h = spill.call();
                        if (h == null) throw new java.io.IOException("the spill opener answered null");
                        return new SpillPort(h);
                    });
                emission.held = d.gens.window.heldStore;
            }
            Port.Emission was = Port.installEmission(emission);
            try {
                answer = d.emitFile(p, paint, pictures, bgBase, out, emitJob);
            } finally {
                Port.installEmission(was);
            }
            // Anything the port left in `out` (none while an emission is installed).
            if (Port.cellsLen(out) > 0) {
                byte[] file = new byte[Port.cellsLen(out)];
                for (int i = 0; i < file.length; i++) file[i] = (byte) Port.cellsAt(out, i);
                try { sink.write(file); }
                catch (java.io.IOException x) { throw new RuntimeException("sink-failed: the output writer refused the file's bytes: " + x.getMessage(), x); }
            }
        } catch (java.io.IOException closing) {
            throw new RuntimeException("spill-failed: the spill could not be closed: " + closing.getMessage(), closing);
        }
        return answer;
    }

    /**
     * SPEC 8's `render(source, medium) -> bytes`: the whole engine in one call.
     * A CONVENIENCE AND NOT A FIFTH STAGE.
     *
     * A refusal, a limit breach, a broken executor or a bug in nome is a
     * {@link NomeException}, whose kind and name say which (D1484); the engine
     * is reusable after one.
     */
    public byte[] render(String source, Medium m) { return NomeException.guard(() -> { try (var scope = scope()) { return renderStage(source, m, new GenMemo()); } }); }
    /// With the render's generator memo (BG3a): the render a {@code Packs}
    /// answer runs again shares it, so a memoised generator is read once.
    private byte[] renderStage(String source, Medium m, GenMemo memo) {
        var buffer = new java.io.ByteArrayOutputStream();
        // A FRAME IS ONE RESIDENT DOCUMENT (VT1): the windowed and unit paths
        // read the source again, which the morph has not touched.
        boolean scene = !cfg.vtTime.isEmpty();
        if (!scene && renderWindows(source, m, buffer, false, memo)) return buffer.toByteArray();
        // EW2 (D1876): an eager ledger above `eager-window-pages`.
        var windowed = new java.io.ByteArrayOutputStream();
        if (!scene && renderEager(source, m, windowed, false)) return windowed.toByteArray();
        // EW5 (D1897, D1970): any other eager document above the threshold
        // that the census admits, a window at a time from one resident DOM.
        // One it refuses is projected from the document it prepared.
        Document d = null;
        if (!scene && unitsScreen(source)) {
            var units = new java.io.ByteArrayOutputStream();
            Units u = renderUnits(units, false, source, m, 0, false);
            if (u.ok) return units.toByteArray();
            d = u.prepared;
        }
        if (d == null) {
            d = expandLazily(source, memo);
            d.renderOwned = true;
            d.resolve(this);
        }
        Projection p = project(d, m);
        // D1462: what the config's `Packs` obtained for this render's
        // warnings, registered on a copy and rendered again; with none, or
        // nothing missing, this is the render it always was.
        Packs ps = cfg.packsAnswer;
        if (ps != null && (ps.mode() != Packs.NEVER || ps.required())) {
            Config next = cfg.copy();
            next.packsAnswer = null;
            if (ps.answer(next, p) > 0) { Engine again = new Engine(next); try (var scope = again.scope()) { return again.renderStage(source, m, d.gens); } }
        }
        return emit(p, d);
    }

    /**
     * Reads {@code source} and its timeline (VT1): {@code timeline}, when not
     * null, or the {@code <script type="application/nome-timeline+json">} the
     * document carries. A timeline with errors still makes a Scene.
     */
    public Scene scene(String source, String timeline) { return NomeException.guard(() -> { try (var scope = scope()) { return new Scene(this, source, timeline); } }); }

    /** {@link #scene(String, String)} with the document's own timeline. */
    public Scene scene(String source) { return scene(source, null); }

    public Document expand(String source) { return NomeException.guard(() -> { try (var scope = scope()) { return expandTimed(source); } }); }
    private Document expandTimed(String source) { return expandTimed(source, false, new GenMemo()); }
    // The lazy render's expansion (BG2b, D1660): render and renderTo take the
    // node mark after the fixpoint; expand is the eager form (SPEC 2.0.4).
    private Document expandLazily(String source, GenMemo memo) { return NomeException.guard(() -> { try (var scope = scope()) { return expandTimed(source, true, memo); } }); }
    private Document expandTimed(String source, boolean lazily, GenMemo memo) { long started=System.nanoTime(); Document result=expandStage(source, lazily, memo);Limits.lkStage(System.nanoTime()-started); return result; }
    private Document expandStage(String source, boolean lazily, GenMemo memo) {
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
                           !registryComment().isEmpty(), false, lazily, memo);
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
        Document result = expandBuilt(t, false, true, false, new GenMemo());
        Limits.lkStage(System.nanoTime() - started);
        return result;
    }

    /**
     * The {@code time} setting's run (VT3): the document's animations and
     * transitions started as its scene starts them (VT-139: no text sniff);
     * a document with no timeline has its animations start at 0.
     */
    private AnimRun timeRun(TreeBuilder t, boolean prepended) {
        String at = cfg.vtTime;
        Port.Cells n = Port.newCells(), a = Port.newCells(), x = Port.newCells();
        Morph.vtCopy(t.nodes, n);
        Morph.vtCopy(t.attrs, a);
        Morph.vtCopy(t.text, x);
        TreeBuilder c = new TreeBuilder(n, a, x, t.doc, t.quirks);
        c.src = t.src;
        Scene s = new Scene(this, c, t.src, cfg.vtTimeline, prepended);
        AnimRun r = s.timeRun(new Time(at));
        return r != null ? r : AnimRun.base(at);
    }

    Document expandBuilt(TreeBuilder t, boolean prepended,
                                 boolean insert, boolean lazily, GenMemo memo) {
        t.take();
        // THE `time` SETTING'S ANIMATIONS (VT3): their start times are read
        // off the unmorphed tree's scene, so it is taken before the morph.
        AnimRun run = t.anim;
        if (!cfg.vtTime.isEmpty()) run = timeRun(t, prepended);
        // THE `time` SETTING (VT1): the document's timeline applied to the
        // parsed tree before stage 0, so the morphed tree is what expands.
        cfg.morphFor(t);
        if (run != null && t.anim == null) run.fixed = Dom.nodeCount(t.nodes);
        Port.Cells slotOf = Port.newCells();
        Document d = new Document(t.nodes, t.attrs, t.text, slotOf, t.doc,
                                  t.quirks, cfg);
        d.anim = run;
        // A NEW PASS OVER THE RENDER'S GENERATORS (BG3a), from the first.
        memo.at = 0;
        d.gens = memo;
        String rc = registryComment();
        if (insert && !rc.isEmpty()) {
            byte[] payload = rc.substring(4, rc.length() - 3).getBytes(
                java.nio.charset.StandardCharsets.UTF_8);
            int c = Dombuild.dbComment(t.nodes, t.text, payload);
            Dom.insertBefore(t.nodes, t.doc, c,
                                  Dom.firstChild(t.nodes, t.doc));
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
        Slots.uaShadows(d.nodes, d.attrs, d.text);
        // THE LAZY RENDER'S NODE MARK (BG2b, D1660): every candidate host's
        // shadow tree numbered after every other node, before anything but the
        // expansion record has read a node number.
        if (lazily) {
            d.lazyMark = Lazy.lzMark(d.nodes, d.xr, d.attrs, d.text, d.lazyMarks);
            // THE MEMO (BG2b-4a, D1694): each candidate host's tree as the
            // mark left it, in a store of its own.
            Lazyorder.lzMemoPut(d.memo, d.nodes, d.attrs, d.text, d.lazyMarks);
        }
        Slots.assign(d.slotOf, d.nodes, d.attrs, d.text);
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
            Cascade.orAuthor(), 0).tree = Selectors.selEveryTree();
        // AND THE LIST ATTRIBUTES' HINTS (D870), written per document.
        Port.Cells lh = Port.newCells();
        if (Counters.lhSheet(d.nodes, d.attrs, d.text, lh) > 0) {
            byte[] lhb = new byte[Port.cellsLen(lh)];
            for (int i = 0; i < lhb.length; i++) lhb[i] = (byte) Port.cellsAt(lh, i);
            d.addSheetAt(lhb, Cascade.orAuthor(), 0).tree = Selectors.selEveryTree();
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
        Expand.xdInit(r.state, d.root);
        // A RUN IS THE DRIVER'S STATE FOR ONE EXPANSION, and `ctx.expand` needs
        // to reach it: forcing an element means pushing it onto the SAME path
        // the fixpoint is walking, or the cycle check would have nothing to
        // check against.
        d.run = r;
        try {
            while (true) {
                int el = Expand.xdNext(r.state, r.reg, r.was, d.nodes,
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
        final Port.Cells reg;
        final Port.Cells was;
        final Port.Cells state = Port.newCells();
        /// The tags this run has already written into `was`.
        private final java.util.Set<String> recorded =
            new java.util.HashSet<>();

        Run(Engine e, Port.Cells reg, Port.Cells was) {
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
        int at = Dom.nodeAt(d.nodes, el, Dom.nfStart());
        int span = Dom.nodeAt(d.nodes, el, Dom.nfSpan());
        int row = Registry.regFind(r.reg, d.text, at, span);
        if (row < 0) {
            return;
        }
        Registry.registerAt(r.was, d.text,
            Registry.regAt(r.reg, row, Registry.gfName()),
            Registry.regAt(r.reg, row, Registry.gfNameLen()),
            Registry.regAt(r.reg, row, Registry.gfToken()),
            Registry.regAt(r.reg, row, Registry.gfTokenLen()));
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
        Context ctx = new Context(d, el, r);
        Expander fn = null;
        GenReg gen = null;
        String tag = ctx.tagName();
        for (int i = 0; i < cfg.expanderName.size(); i++) {
            if (cfg.expanderName.get(i).equals(tag)) {
                fn = cfg.expanderFn.get(i);
                gen = cfg.expanderGen.get(i);
            }
        }
        Answer a = gen != null ? generated(d, ctx, gen) : fn == null ? Answer.declined() : fn.expand(ctx);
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
            a = Answer.declined();
        }
        int flags = 0;
        if (!a.shadow.isEmpty()) {
            flags |= Expand.xaShadow();
        }
        if (!a.children.isEmpty()) {
            flags |= Expand.xaChildren();
        }
        // AND THE STATE PAYLOAD HAS NO READER IN EITHER ARM'S PUBLIC SURFACE,
        // which is why a mutation that stops writing it survives: it goes into
        // the element's `nome:expanded` annotation, which TRAVELS WITH THE
        // DOCUMENT and is read by a LATER pass -- through `ctx.expand`'s result
        // (SPEC §2.0.2), which is the slice after this one. It is written anyway
        // because the annotation is the document's record and not this run's
        // convenience.
        if (!a.state.isEmpty()) {
            flags |= Expand.xaState();
        }
        Expand.xdApply(r.state, d.nodes, d.attrs, d.text,
            Port.newCells(), Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells(), el, flags,
            utf8(a.shadow), utf8(a.children), utf8(a.state));
        Lazy.lzNote(d.xr, el, flags);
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
    Port.Cells registryFor(Document d) {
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
        Port.Cells text = Port.newCells();
        Port.Cells reg = internRegistry(text);
        Port.Cells out = Port.newCells();
        Annot.writeRegistry(out, reg, text);
        StringBuilder sb = new StringBuilder("<!--");
        for (int i = 0; i < Port.cellsLen(out); i++) {
            sb.appendCodePoint(Port.cellsAt(out, i));
        }
        return sb.append("-->").toString();
    }

    /// Every registration interned into one text arena, which is the one thing
    /// `registryFor` and `registryComment` share -- and they must, or a document
    /// would be expanded under one registry and record another.
    private Port.Cells internRegistry(Port.Cells text) {
        Port.Cells reg = Port.newCells();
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
            Registry.register(reg, text, nb, 0,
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
