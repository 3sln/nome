// An Engine is what an embedder configures once and expands documents with.
// SPEC §8.1's second group.
//
// P7.2's FIRST SLICE: a `Config` with the numbers a medium needs, and an
// `Expand` that PARSES. The registry, the stylesheet walk, the cascade, the
// resolve phase and the bundle are the slices after this one, and they are
// listed in `host/csharp-deferred.txt` rather than stubbed -- a `Value` that
// answered `""` would claim the cascade had run.

namespace Nome;

public sealed partial class Engine {
    static Engine() {
        // PP1 (D1479): the page-deflate jobs' unit.
        Nome.Port.Zlib = Nome.Deflate.DzZlib;
        // PP2 (D1480): the page-tape jobs' unit.
        Nome.Port.Tape = Nome.Emitloop.EpTaggedPageTape;
        // PP3 (D1481): the font-preparation jobs' unit.
        Nome.Port.FontJob = Nome.Emitloop.EpFontJob;
        // PP3 (D1487): the paint-row jobs' unit.
        Nome.Port.RowsJob = Nome.Paintfill.PfRowsJob;
        // PP5 (D1501): the layout-facts jobs' unit.
        Nome.Port.FactsJob = Nome.Layoutfill.LoFactsJob;
        // D1714: the page-raster jobs' unit.
        Nome.Port.RasterJob = Nome.Emitfile.EfRasterJob;
        // D1728: `NOME_RASTER_BACKEND=builtin-tape`, the gates' poke.
        Nome.Port.EnvRaster = name => name == "builtin-tape" ? RasterInstallOf(Nome.RasterBackends.BuiltinTape()) : null;
        // PP4 (D1496): the text pass's paragraph jobs' unit.
        Nome.Port.TextJob = Nome.Textpass.TpLiftJob;
        // B15: the port merges an engine's registry with the bundled one.
        Nome.Port.HyphenationMerge = (a, b) => {
            var output = Nome.Port.NewBytes();
            Nome.Hyphenreg.HrMerge(a, b, output);
            return Nome.Port.BytesBlob(output);
        };
    }

    internal readonly Nome.Port.Cells SvgCache=Nome.Port.NewCells();
    // A Config is what an embedder holds and hands to an engine. It carries the
    // medium's numbers; the registry and the resolvers hang off it in the other
    // three hosts and arrive here with their slices.
    public sealed partial class Config {
        /// The JOB SETTINGS (SPEC 5.5), by kind, as the EMBEDDER named them.
        ///
        /// ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC 5.5 spells out: a
        /// setting is read through the port by a call that takes only its own name,
        /// so nothing can hand one down the call graph.
        internal readonly System.Collections.Generic.Dictionary<int, int> Settings
            = new();

        internal readonly System.Collections.Generic.Dictionary<int, int> Limits = new();

        // THE SCENE SETTINGS (VT1): `time` (canonical text; also `sk-scene`),
        // `strict-timeline`, `frame-size` (the authored size when the timeline
        // has none) and `output-scale` (a scene frame's raster scale, VT-71).
        // VtTimeline is the Scene's explicit timeline, never public.
        internal string VtTime = "", VtScale = "";
        internal bool VtStrict;
        internal int VtWidth, VtHeight;
        internal string VtTimeline;

        /// The job's non-numeric inputs (D1300), `nome.pdfjob`'s table.
        internal readonly Nome.Port.Cells Job = Nome.Port.NewCells();

        /// SPEC 8's Entropy port (D1415); null is the platform's CSPRNG.
        internal System.Action<byte[]> EntropySource;

        /// Replaces the random source an encrypting emit reads (SPEC 8's
        /// Entropy port; null restores the default,
        /// `RandomNumberGenerator.Fill`). It is asked to fill 32 bytes an
        /// emission, only when the job encrypts, and ON THIS CONFIG ALONE, so
        /// two engines in one process may read two sources. A source that
        /// throws refuses the emit with `entropy-unavailable`.
        ///
        /// IT MUST BE A CRYPTOGRAPHICALLY SECURE SOURCE for a file anyone
        /// relies on: whoever can predict the bytes can decrypt the file
        /// without its password.
        public Config Entropy(System.Action<byte[]> fill) {
            EntropySource = fill;
            return this;
        }

        /// Fixes the random source to `seed`'s eight bytes, little-endian,
        /// repeated -- FOR TESTS: an encrypted PDF is then a pure function of
        /// the document and the seed, the same bytes in every host. The test
        /// drivers set it from `NOME_FIXED_ENTROPY`; the engine itself reads
        /// no environment variable for it.
        public Config FixedEntropy(long seed) {
            return Entropy(b => {
                for (int i = 0; i < b.Length; i++) b[i] = (byte)((ulong)seed >> (8 * (i % 8)));
            });
        }

        /// A file the PDF carries (D1300): an embedded file and an associated
        /// file of the document (ISO 32000-2 14.13). An empty mime is
        /// application/octet-stream; relationship (Source, Data, Alternative,
        /// Supplement, EncryptedPayload, FormData, Schema, Unspecified) empty is
        /// Unspecified; modified is UTC `YYYY-MM-DDTHH:MM:SSZ` or empty.
        public Config Attach(string name, byte[] data, string mime = "", string relationship = "",
                             string description = "", string modified = "") => NomeException.Configured(() => AttachUnguarded(name, data, mime, relationship, description, modified));
        private Config AttachUnguarded(string name, byte[] data, string mime, string relationship, string description, string modified) {
            var u = System.Text.Encoding.UTF8;
            Nome.Pdfjob.JbAttach(Job, u.GetBytes(name), data, u.GetBytes(mime), u.GetBytes(relationship),
                u.GetBytes(description), u.GetBytes(modified));
            return this;
        }

        /// The ICC profile of the press the PDF is for (B13): a CMYK output
        /// profile the file embeds as its PDF/X output intent and converts sRGB
        /// colour to, with Setting("pdf-x", "PDF/X-4") or
        /// Setting("color-conversion", "cmyk"). nome ships no press profile.
        public Config OutputIntent(byte[] profile) => NomeException.Configured(() => OutputIntentUnguarded(profile));
        private Config OutputIntentUnguarded(byte[] profile) {
            Nome.Pdfjob.JbIntent(Job, profile);
            return this;
        }

        /// Configured bound; takes precedence over NOME_LIMIT_*.
        public Config Limit(string name, int value) => NomeException.Configured(() => LimitUnguarded(name, value));
        private Config LimitUnguarded(string name, int value) {
            int kind=Nome.Limits.LkFind(System.Text.Encoding.UTF8.GetBytes(name));
            if(kind<0)throw new System.ArgumentException("`"+name+"` is not a limit nome has.");
            Limits[kind] = value;
            return this;
        }

        /// A job setting BY THE NAME AN EMBEDDER WOULD USE -- SPEC 2.2, 2.3, 12.2.
        /// `Setting("conformance", "PDF/A-2a")`, `Setting("duplex",
        /// "flip-long-edge")`, `Setting("n-up", "4")`.
        ///
        /// ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level, because
        /// that is how a conformance claim is written down.
        public Config Setting(string name, string value) => NomeException.Configured(() => SettingUnguarded(name, value));
        internal Config SettingUnguarded(string name, string value) {
            if (SceneSetting(name, value)) return this;
            // A JOB SETTING THAT IS NOT A NUMBER (D1300) goes to `nome.pdfjob`.
            int jobKind = Nome.Pdfjob.JbFind(System.Text.Encoding.UTF8.GetBytes(name));
            if (jobKind >= 0) {
                Nome.Pdfjob.JbSet(Job, jobKind, System.Text.Encoding.UTF8.GetBytes(value));
                return this;
            }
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
        internal int SettingOf(int kind) {
            if (Settings.TryGetValue(kind, out int had)) {
                return had;
            }
            return Nome.Port.SettingOf(kind);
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
                case "none":     part = Nome.Conform.CnNoPart();
                                 level = Nome.Conform.CnLevelB(); break;
                case "PDF/A-1b": part = Nome.Conform.CnPdfa1();
                                 level = Nome.Conform.CnLevelB(); break;
                case "PDF/A-1a": part = Nome.Conform.CnPdfa1();
                                 level = Nome.Conform.CnLevelA(); break;
                case "PDF/A-2b": part = Nome.Conform.CnPdfa2();
                                 level = Nome.Conform.CnLevelB(); break;
                case "PDF/A-2u": part = Nome.Conform.CnPdfa2();
                                 level = Nome.Conform.CnLevelU(); break;
                case "PDF/A-2a": part = Nome.Conform.CnPdfa2();
                                 level = Nome.Conform.CnLevelA(); break;
                case "PDF/A-3b": part = Nome.Conform.CnPdfa3();
                                 level = Nome.Conform.CnLevelB(); break;
                case "PDF/A-3u": part = Nome.Conform.CnPdfa3();
                                 level = Nome.Conform.CnLevelU(); break;
                case "PDF/A-3a": part = Nome.Conform.CnPdfa3();
                                 level = Nome.Conform.CnLevelA(); break;
                default: throw Refused(value, "conformance claim",
                    "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, PDF/A-2u, PDF/A-2a, " +
                    "PDF/A-3b, PDF/A-3u, PDF/A-3a");
                }
                outp[Nome.Settings.SkProfilePart()] = part;
                outp[Nome.Settings.SkProfileLevel()] = level;
                return outp;
            }
            // AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A.
            case "pdf-ua":
                if (value == "yes") {
                    outp[Nome.Settings.SkProfileUa()] = 1;
                    return outp;
                }
                if (value == "no") {
                    outp[Nome.Settings.SkProfileUa()] = 0;
                    return outp;
                }
                throw Refused(value, "PDF/UA claim", "yes, no");
            case "duplex":
                if (value == "simplex") {
                    outp[Nome.Settings.SkDuplex()] =
                        Nome.Extension.XnDuplexSimplex();
                    return outp;
                }
                if (value == "flip-short-edge") {
                    outp[Nome.Settings.SkDuplex()] =
                        Nome.Extension.XnDuplexShort();
                    return outp;
                }
                if (value == "flip-long-edge") {
                    outp[Nome.Settings.SkDuplex()] =
                        Nome.Extension.XnDuplexLong();
                    return outp;
                }
                throw Refused(value, "duplex setting",
                              "simplex, flip-short-edge, flip-long-edge");
            case "imposition":
                if (value == "cut") {
                    outp[Nome.Settings.SkMode()] = Nome.Impose.ImCut();
                    return outp;
                }
                if (value == "fold") {
                    outp[Nome.Settings.SkMode()] = Nome.Impose.ImFold();
                    return outp;
                }
                throw Refused(value, "imposition", "cut, fold");
            case "output-format":
                if (value != "pdf" && value != "png" && value != "svg")
                    throw Refused(value, "output format", "pdf, png, svg");
                outp[Nome.Settings.SkOutputFormat()] = value == "svg" ? 2 : value == "png" ? 1 : 0;
                return outp;
            case "svg-text":
                if (value != "text" && value != "outline")
                    throw Refused(value, "SVG text", "text, outline");
                outp[Nome.Settings.SkSvgText()] = value == "outline" ? 1 : 0;
                return outp;
            case "raster-dpi": {
                if (value.Contains('\0')
                    || !int.TryParse(value, System.Globalization.NumberStyles.AllowLeadingSign,
                                  System.Globalization.CultureInfo.InvariantCulture, out int dpi)
                    || Nome.Settings.SkHolds(Nome.Settings.SkRasterDpi(), dpi) != 1)
                    throw Refused(value, "raster DPI", "an integer from 1 through 2400");
                outp[Nome.Settings.SkRasterDpi()] = dpi;
                return outp;
            }
            case "filter-dpi": {
                if (value.Contains('\0')
                    || !int.TryParse(value, System.Globalization.NumberStyles.AllowLeadingSign,
                                  System.Globalization.CultureInfo.InvariantCulture, out int dpi)
                    || Nome.Settings.SkHolds(Nome.Settings.SkFilterDpi(), dpi) != 1)
                    throw Refused(value, "filter DPI", "an integer from 1 through 2400");
                outp[Nome.Settings.SkFilterDpi()] = dpi;
                return outp;
            }
            // EW2 (D1876): the estimated pages above which an eager ledger
            // renders a page window at a time; 0 windows every document the
            // byte screen admits.
            case "eager-window-pages": {
                if (value.Contains('\0')
                    || !int.TryParse(value, System.Globalization.NumberStyles.AllowLeadingSign,
                                  System.Globalization.CultureInfo.InvariantCulture, out int pages)
                    || Nome.Settings.SkHolds(Nome.Settings.SkEagerWindowPages(), pages) != 1)
                    throw Refused(value, "page count", "an integer from 0 through 1000000");
                outp[Nome.Settings.SkEagerWindowPages()] = pages;
                return outp;
            }
            // VT-101: the quality preset; today it picks the raster tier.
            case "quality": {
                int q = Nome.Settings.SkQualityOf(System.Text.Encoding.UTF8.GetBytes(value));
                if (q < 0) throw Refused(value, "quality preset", "thumbnail, draft, preview, review, master");
                outp[Nome.Settings.SkQuality()] = q;
                return outp;
            }
            case "font-sources": {
                int mode=Nome.Bundledfonts.BfMode(System.Text.Encoding.UTF8.GetBytes(value));
                if(mode<0)throw Refused(value,"font-sources setting","bundled, bundled+system, system+bundled");
                outp[Nome.Settings.SkFontSources()] = Nome.Settings.SkFontSourcesCheck(mode);
                return outp;
            }
            // FILLABLE FORMS (D1294): `interactive` makes HTML controls AcroForm
            // fields; `static`, the default, prints them as marks only.
            case "forms":
                if (value == "static") {
                    outp[Nome.Settings.SkForms()] = Nome.Acroform.AfStatic();
                    return outp;
                }
                if (value == "interactive") {
                    outp[Nome.Settings.SkForms()] = Nome.Acroform.AfInteractive();
                    return outp;
                }
                throw Refused(value, "forms setting", "static, interactive");
            // B26 (SPEC 12.4): Prince's names through the compatibility
            // bridge; on implies `extensions` (kin's `sk-extensions-on`).
            case "prince-compat":
                if (value == "on") {
                    outp[Nome.Settings.SkPrinceCompat()] = 1;
                    return outp;
                }
                if (value == "off") {
                    outp[Nome.Settings.SkPrinceCompat()] = 0;
                    return outp;
                }
                throw Refused(value, "prince-compat setting", "on, off");
            case "extensions":
                if (value == "on") {
                    outp[Nome.Settings.SkExtensions()] = Nome.Extension.XnOn();
                    return outp;
                }
                if (value == "off") {
                    outp[Nome.Settings.SkExtensions()] = Nome.Extension.XnOff();
                    return outp;
                }
                throw Refused(value, "extensions setting", "on, off");
            // A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range is
            // `nome.settings`' own: `SkHolds` is the authority.
            case "n-up": {
                if (!int.TryParse(value, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out int n)) {
                    n = -1;
                }
                if (Nome.Settings.SkHolds(Nome.Settings.SkUp(), n) != 1) {
                    throw new System.ArgumentException("`" + value + "` is not a " +
                        "number of page boxes nome will put on one side of a " +
                        "sheet -- it takes " +
                        Nome.Settings.SkLeast(Nome.Settings.SkUp()) + " to " +
                        Nome.Settings.SkMost(Nome.Settings.SkUp()) +
                        ". Beyond that a page box is a thumbnail, and a caller " +
                        "that wants thumbnails wants an image.");
                }
                outp[Nome.Settings.SkUp()] = n;
                return outp;
            }
            }
            throw new System.ArgumentException("`" + name + "` is not a setting " +
                "nome has. It has: conformance, pdf-ua, duplex, imposition, " +
                "extensions, prince-compat, n-up, font-sources, forms, encryption, user-password, " +
                "owner-password, permissions, factur-x, object-streams, output-format, raster-dpi, filter-dpi, svg-text, eager-window-pages, quality, " +
                "time, strict-timeline, frame-size, output-scale.");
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
            Nome.Resources.Resolution> ResolverFn =
            new System.Collections.Generic.List<Nome.Resources.Resolution>();

        // One scheme's resolver.
        public Config Resolver(string scheme, Nome.Resources.Resolution f) {
            ResolverScheme.Add(scheme);
            ResolverFn.Add(f);
            return this;
        }

        // The hyphenation dictionaries registered by Hyphenation (B15),
        // `nome.hyphenreg`'s registry; the engine packs it.
        internal readonly Nome.Port.Cells Hyph = Nome.Port.NewCells();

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
        public Config Hyphenation(string tag, string format, byte[] dictionary) => NomeException.Configured(() => HyphenationUnguarded(tag, format, dictionary));
        private Config HyphenationUnguarded(string tag, string format, byte[] dictionary) {
            var msg = Nome.Port.NewBytes();
            var utf8 = System.Text.Encoding.UTF8;
            if (Nome.Hyphenreg.HrRegister(Hyph, utf8.GetBytes(tag), utf8.GetBytes(format), dictionary, msg) != 1) {
                throw NomeException.ConfigError(utf8.GetString(Nome.Port.BytesBlob(msg)));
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
        public Config Segmentation(string tag, string format, byte[] words) => NomeException.Configured(() => SegmentationUnguarded(tag, format, words));
        private Config SegmentationUnguarded(string tag, string format, byte[] words) {
            var msg = Nome.Port.NewBytes();
            var utf8 = System.Text.Encoding.UTF8;
            if (Nome.Segreg.SrRegister(Hyph, utf8.GetBytes(tag), utf8.GetBytes(format), words, msg) != 1) {
                throw NomeException.ConfigError(utf8.GetString(Nome.Port.BytesBlob(msg)));
            }
            return this;
        }

        // Optional font packs registered by FontPack, by catalogue face id.
        internal readonly System.Collections.Generic.Dictionary<int, byte[]> FontPackBytes = new();

        // Registers an optional font pack: `arabic`, `hebrew`, `devanagari`,
        // `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc` (SPEC
        // 5.3). `font` is the pack's unmodified regular face, checked here
        // against the catalogue's pinned length and CRC-32; an unknown pack or
        // a mismatch throws. The pack's family joins the `nome-font:`
        // catalogue, so `font-family: "Noto Sans Arabic"` loads it on demand;
        // a config without the call behaves as it always did.
        public Config FontPack(string pack, byte[] font) => NomeException.Configured(() => FontPackUnguarded(pack, font));
        private Config FontPackUnguarded(string pack, byte[] font) {
            int id = Nome.Bundledfonts.BfPackId(System.Text.Encoding.UTF8.GetBytes(pack));
            if (id < 0) {
                throw new System.ArgumentException("`" + pack + "` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.");
            }
            if (Nome.Bundledfonts.BfCheck(id, font) != 1) {
                throw new System.ArgumentException("font-pack-integrity: `" + pack + "` is not the pinned face");
            }
            return FontPack(id, (byte[]) font.Clone());
        }

        /// Pack registers a resource pack (SPEC 5.3 "Resource packs",
        /// B15): one file -- `nome-pack-NAME.nomepack`, a nome release
        /// artifact, or what `nome resources fetch NAME` assembles -- carrying
        /// a language's or a region's hyphenation dictionaries (each as
        /// `Hyphenation` registers one, for its tag), its pack fonts (as
        /// `FontPack` registers one) and their licence notices. Kin checks the
        /// whole pack before anything is registered: a malformed pack, a
        /// dictionary nome cannot read or a face that is not the pinned one
        /// throws, naming it, and the config is then unchanged. Nothing is
        /// fetched.
        public Config Pack(byte[] pack) => NomeException.Configured(() => PackUnguarded(pack));
        private Config PackUnguarded(byte[] pack) {
            var entries = Nome.Port.NewCells();
            var msg = Nome.Port.NewBytes();
            if (Nome.Respack.RpRegister(pack, Hyph, entries, msg) != 1) {
                throw NomeException.ConfigError(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg)));
            }
            int stride = Nome.Respack.RpStride();
            for (int e = 0; e + stride <= Nome.Port.CellsLen(entries); e += stride) {
                if (Nome.Port.CellsAt(entries, e + Nome.Respack.RpFKind()) != Nome.Respack.RpFont()) continue;
                int key = Nome.Port.CellsAt(entries, e + Nome.Respack.RpFKey());
                int data = Nome.Port.CellsAt(entries, e + Nome.Respack.RpFData());
                var name = pack[key..(key + Nome.Port.CellsAt(entries, e + Nome.Respack.RpFKeyLen()))];
                FontPack(Nome.Bundledfonts.BfPackId(name), pack[data..(data + Nome.Port.CellsAt(entries, e + Nome.Respack.RpFDataLen()))]);
            }
            return this;
        }

        private Config FontPack(int id, byte[] font) {
            if (FontPackBytes.Count == 0) {
                Resolver("nome-font", url => FontPackBytes.TryGetValue(Nome.Bundledfonts.BfId(System.Text.Encoding.UTF8.GetBytes(url)), out var b)
                    ? Nome.Resources.Outcome.Found(b) : Nome.Resources.Outcome.Absent());
            }
            if (!FontPackBytes.ContainsKey(id)) {
                var cs = Nome.Port.NewCells();
                int n = Nome.Bundledfonts.BfPackFill(id, cs);
                var css = new byte[n];
                for (int i = 0; i < n; i++) css[i] = (byte) Nome.Port.CellsAt(cs, i);
                Sheet(System.Text.Encoding.UTF8.GetString(css), 0);
            }
            FontPackBytes[id] = font;
            return this;
        }

        // THE REGISTRY: what an embedder registers against a tag name, and
        // optionally the version TOKEN that makes a document's record stale when it
        // changes (SPEC §2.0.1).
        internal readonly System.Collections.Generic.List<string> ExpanderName =
            new System.Collections.Generic.List<string>();
        internal readonly System.Collections.Generic.List<Nome.Expander>
            ExpanderFn = new System.Collections.Generic.List<Nome.Expander>();
        internal readonly System.Collections.Generic.List<string> ExpanderToken =
            new System.Collections.Generic.List<string>();
        internal readonly System.Collections.Generic.List<bool>
            ExpanderHasToken = new System.Collections.Generic.List<bool>();
        // A generator's registration (BG3a), or null for an expander, by row.
        internal readonly System.Collections.Generic.List<GenReg>
            ExpanderGen = new System.Collections.Generic.List<GenReg>();
        // AND THE PROVIDER, which is what `ctx.acquire` asks. One per engine,
        // because SPEC §2.0.2 gives the CONTEXT one way to ask and not a registry
        // of them.
        internal Nome.Provider TheProvider;

        // A custom element's expander, with no version token.
        public Config Expander(string tag, Nome.Expander fn) {
            ExpanderName.Add(tag);
            ExpanderFn.Add(fn);
            ExpanderToken.Add("");
            ExpanderHasToken.Add(false);
            ExpanderGen.Add(null);
            return this;
        }

        // And one WITH a token, which is what makes a document's record stale: a
        // component whose template changed registers a new token, and every element
        // the old one expanded is expanded again.
        public Config Expander(string tag, string token, Nome.Expander fn) {
            ExpanderName.Add(tag);
            ExpanderFn.Add(fn);
            ExpanderToken.Add(token);
            ExpanderHasToken.Add(true);
            ExpanderGen.Add(null);
            return this;
        }

        /// <summary>A GENERATOR for a tag name (BG3a, D1698; SPEC 2.0.5): a
        /// data-driven expander. <paramref name="open"/> is called with the
        /// element's context and answers its <see cref="Frame"/> -- the head and
        /// tail of the host's shadow root and its <see cref="IGenerator"/>, whose
        /// <c>Next</c> is pulled for chunks of rows until it answers null; the rows
        /// go into the shadow root between the head and the tail. An exception from
        /// the source, <c>Next</c> or <c>Dispose</c> fails the render with
        /// <c>generator-failed</c> naming the tag and the place, the exception its
        /// <c>InnerException</c>. A generator is an expander: a later expander or
        /// generator of the same tag replaces it.</summary>
        public Config Generator(string tag, Nome.GeneratorSource open, Nome.GenOptions opts = null) {
            var o = opts ?? new Nome.GenOptions();
            ExpanderName.Add(tag);
            ExpanderFn.Add(ctx => Nome.Answer.Declined_());
            ExpanderToken.Add(o.Token ?? "");
            ExpanderHasToken.Add(o.Token != null);
            ExpanderGen.Add(new GenReg(open, o.Replayable));
            return this;
        }

        // The provider `ctx.acquire` asks.
        // Who answers this config's pack requests (D1462); null asks nothing.
        internal Nome.Packs PacksAnswer;

        // Where a render's independent units run (PP0, D1472); null is serial.
        internal Nome.Executor ExecutorRun;

        // Opens each emission's spill (BG1a, D1623); null is memory.
        internal System.Func<Nome.ISpill> SpillOpen;

        /// Where each emission parks its deflated page streams (BG1a, D1623):
        /// `open` is called once an emission and answers a fresh `ISpill`,
        /// disposed when the emission ends; an exception fails the render with
        /// `spill-failed`. Null, the default, is `Nome.Spill.Memory()`: the
        /// library never writes to disk itself. A windowed render's held pages
        /// (D1915) go to one more spill it answers, opened at the first held
        /// page and disposed when the render ends.
        public Config Spill(System.Func<Nome.ISpill> open) {
            SpillOpen = open;
            return this;
        }

        /// Where this config's renders run their independent units (PP0,
        /// D1472; SPEC 6): see `Nome.Executor`, and `Nome.Executors` for the
        /// stock ones. Null, the default, runs them one after another on the
        /// rendering thread -- the byte reference -- and any executor gives the
        /// same bytes. Today the units are a resolve's image decodes; B21's
        /// per-page and per-paragraph jobs (PP1-PP6) join as they land.
        public Config Executor(Nome.Executor e) {
            ExecutorRun = e;
            return this;
        }

        // The raster backend (D1728); null is the built-in.
        internal Nome.IRasterBackend Raster;

        /// The raster backend this config's renders hand their raster units to
        /// (B27 RQ8; docs/raster-backend.md): a unit -- a PNG page, or a raster
        /// island of a PDF or SVG page -- the backend declares every capability
        /// and format for is drawn by one of its sessions from tape v3 (under the
        /// thumbnail, draft and preview quality presets), any other by the
        /// built-in, and `IRasterSession.Notice` hears which. Null, the default, is the
        /// built-in for every unit, the byte reference. A backend failure is a
        /// `NomeException` named `raster-backend-failed`.
        public Config RasterBackend(Nome.IRasterBackend b) {
            Raster = b;
            return this;
        }

        /// The stock executor at `k` workers (`Executors.Workers`); 0 and 1 are serial.
        public Config Threads(int k) {
            ExecutorRun = k > 1 ? Nome.Executors.Workers(k) : null;
            return this;
        }

        // The pack requests' answerer (D1462): what a render's warnings need
        // from nome's catalogue, obtained, registered on a copy of the config
        // and rendered again by `Render`. Null (the default) asks nothing.
        public Config Packs(Nome.Packs p) {
            PacksAnswer = p;
            return this;
        }

        // A config whose registrations may grow without touching this one.
        internal Config Copy() {
            var n = new Config();
            foreach (var kv in Settings) n.Settings[kv.Key] = kv.Value;
            foreach (var kv in Limits) n.Limits[kv.Key] = kv.Value;
            Nome.Port.CellsAppend(n.Job, Job, 0, Nome.Port.CellsLen(Job));
            n.EntropySource = EntropySource;
            n.ExecutorRun = ExecutorRun;
            n.Raster = Raster;
            n.SpillOpen = SpillOpen;
            n.ViewportWidth = ViewportWidth;
            n.ViewportHeight = ViewportHeight;
            n.RootFontSize = RootFontSize;
            n.DevicePixelRatio = DevicePixelRatio;
            n.Encoding = Encoding;
            n.BaseURL = BaseURL;
            n.SheetSrc.AddRange(SheetSrc);
            n.SheetOrigin.AddRange(SheetOrigin);
            for (int i = 0; i < ResolverScheme.Count; i++) {
                if (ResolverScheme[i] == "nome-font" && FontPackBytes.Count > 0) continue;
                n.Resolver(ResolverScheme[i], ResolverFn[i]);
            }
            Nome.Port.CellsAppend(n.Hyph, Hyph, 0, Nome.Port.CellsLen(Hyph));
            if (FontPackBytes.Count > 0) {
                foreach (var kv in FontPackBytes) n.FontPackBytes[kv.Key] = kv.Value;
                var m = n.FontPackBytes;
                n.Resolver("nome-font", url => m.TryGetValue(Nome.Bundledfonts.BfId(System.Text.Encoding.UTF8.GetBytes(url)), out var b)
                    ? Nome.Resources.Outcome.Found(b) : Nome.Resources.Outcome.Absent());
            }
            n.ExpanderName.AddRange(ExpanderName);
            n.ExpanderFn.AddRange(ExpanderFn);
            n.ExpanderToken.AddRange(ExpanderToken);
            n.ExpanderHasToken.AddRange(ExpanderHasToken);
            n.ExpanderGen.AddRange(ExpanderGen);
            n.TheProvider = TheProvider;
            n.PacksAnswer = PacksAnswer;
            n.VtTime = VtTime;
            n.VtScale = VtScale;
            n.VtStrict = VtStrict;
            n.VtWidth = VtWidth;
            n.VtHeight = VtHeight;
            n.VtTimeline = VtTimeline;
            return n;
        }

        public Config Provider(Nome.Provider p) {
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
    /// The config's job table as it was when this engine was built (D1300).
    private readonly Nome.Port.Cells job = Nome.Port.NewCells();

    /// AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC 5.5's mechanism:
    /// a setting is read through the port by a call that takes only its own name, so
    /// nothing hands one down the call graph -- the host installs it where the port
    /// can see it. The format and raster DPI belong to this engine's emission
    /// job. Other numeric settings and the limits are kept on the engine and installed on
    /// the thread for the length of each call (Scope, D1495).
    public Engine(Config cfg) {
        Nome.Port.CellsAppend(job, cfg.Job, 0, Nome.Port.CellsLen(cfg.Job));
        foreach (var kv in cfg.Limits) {
            installedLimits[kv.Key] = kv.Value;
        }
        foreach (var kv in cfg.Settings) {
            if (kv.Key == Nome.Settings.SkOutputFormat() || kv.Key == Nome.Settings.SkRasterDpi()
                    || kv.Key == Nome.Settings.SkSvgText()) {
                Nome.Pdfjob.JbPutOption(job, kv.Key, kv.Value);
            } else {
                installedSettings[kv.Key] = kv.Value;
            }
        }
        var pack = Nome.Port.NewBytes();
        Nome.Hyphenreg.HrPack(cfg.Hyph, pack);
        Hyph = (byte[])Nome.Port.BytesBlob(pack).Clone();
        entropy = cfg.EntropySource ?? (b => System.Security.Cryptography.RandomNumberGenerator.Fill(b));
        Executor = cfg.ExecutorRun;
        raster = cfg.Raster == null ? null : RasterInstallOf(cfg.Raster);
        spillOpen = cfg.SpillOpen;
        this.cfg = cfg;
    }

    /// This engine's identity and the limits and settings it installs on the thread for each call (D1495).
    private readonly long id = Nome.Port.NextEngineId();
    private readonly System.Collections.Generic.Dictionary<int, int> installedSettings = new();
    private readonly System.Collections.Generic.Dictionary<int, int> installedLimits = new();

    /// Puts this engine's limits, settings and dictionaries in force on the thread until disposed (D1495).
    internal Nome.Port.EngineInstall Scope() => Nome.Port.EngineInstall.Enter(id, installedSettings, installedLimits, Hyph);

    /// Where this engine's stages run their independent units (PP0, D1472); null is serial.
    internal readonly Nome.Executor Executor;

    /// This engine's raster backend and its capability bits (D1728); null is the built-in.
    private readonly Nome.Port.RasterInstall raster;

    /// A backend with its capability bits: each word kin knows, by `rt-cap-of`.
    internal static Nome.Port.RasterInstall RasterInstallOf(Nome.IRasterBackend b) {
        long caps = 0;
        var words = b.Capabilities;
        if (words != null) foreach (var w in words) {
            int k = w == null ? -1 : Nome.Rastertape.RtCapOf(System.Text.Encoding.UTF8.GetBytes(w));
            if (k >= 0) caps |= 1L << k;
        }
        return new Nome.Port.RasterInstall(b.Name, () => {
            var s = b.Open();
            return s == null ? null : new PortSession(s);
        }, b.Concurrency == Nome.RasterConcurrency.Serial, caps);
    }

    private static string RasterWord(int field, int code) {
        var o = Nome.Port.NewBytes();
        if (field < 0) Nome.Rasterroute.RrUnitWord(code, o); else Nome.Frameformat.FfWord(field, code, o);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o));
    }

    // The SDK's session behind the port's: header words become a `RasterUnit`, as Go's `rasterUnitOf`.
    private sealed class PortSession : Nome.Port.IRasterPortSession {
        private readonly Nome.IRasterSession session;
        internal PortSession(Nome.IRasterSession session) { this.session = session; }

        public void Define(ulong id, string kind, int w, int h, int flags, byte[] data) =>
            session.Define(new Nome.RasterResource(id, kind, w, h, flags, data));

        public void Render(int[] c, byte[] tape, byte[] dst) {
            var format = new Nome.RasterFrameFormat(RasterWord(0, c[5]), RasterWord(1, c[6]), RasterWord(2, c[7]),
                RasterWord(3, c[8]), c[9], RasterWord(5, c[10]));
            Nome.RasterDamage damage = null;
            if (c[17] >= 0) {
                var regions = new System.Collections.Generic.List<Nome.RasterRect>();
                for (int i = 0; i < c[17]; i++)
                    regions.Add(new Nome.RasterRect(c[18 + 4 * i], c[19 + 4 * i], c[20 + 4 * i], c[21 + 4 * i]));
                damage = new Nome.RasterDamage(Nome.Port.RasterId(c[15], c[16]), regions);
            }
            session.Render(new Nome.RasterUnit(RasterWord(-1, c[0]), c[1], c[2], c[3], c[4], format,
                Nome.Port.RasterId(c[11], c[12]), Nome.Port.RasterId(c[13], c[14]), damage, tape), dst);
        }

        public void Notice(string note) => session.Notice(note);

        public void Close() => session.Dispose();
    }

    // Opens each emission's spill (BG1a); null is `Nome.Spill.Memory()`.
    private readonly System.Func<Nome.ISpill> spillOpen;

    /// The config's random source as it was when this engine was built (D1415).
    private readonly System.Action<byte[]> entropy;

    /// The job one emission reads: `job` and, when it encrypts, this engine's
    /// random bytes (`nome.pdfjob`'s kind-5 record). Host code because only
    /// the platform has the bytes; whether they are needed and what they key
    /// is kin's.
    internal Nome.Port.Cells WithEntropy(Nome.Port.Cells job) {
        if (Nome.Pdfjob.JbEncrypting(job) != 1) return job;
        var b = new byte[Nome.Pdfjob.JbEntropyBytes()];
        try {
            entropy(b);
        } catch (System.Exception e) {
            throw new System.Exception("entropy-unavailable: the engine's entropy source failed: " + e.Message, e);
        }
        var own = Nome.Port.NewCells();
        Nome.Pdfjob.JbWithEntropy(job, b, own);
        return own;
    }

    // The registered hyphenation dictionaries, packed (B15): installed on the
    // thread here and again by every stage that runs the text pass.
    internal readonly byte[] Hyph;

    // The library's version, version.edn's as the package was stamped (D1536).
    public static string Version => PackageVersion.Value;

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
        c.DevicePixelRatio = Nome.Srcset.SsOne();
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
    internal static string QuirksSheet() {
        return SheetText(1);
    }

    // The presentational-hints sheet, which goes at the AUTHOR origin -- HTML
    // says a presentational hint is an author-level rule, which is why `width=50`
    // loses to a `width` in a `<style>`.
    internal static string HintsSheet() {
        return SheetText(2);
    }

    // The block HTML makes conditional on the document's encoding being
    // ISO-8859-8, which is the one place a sheet depends on a byte.
    internal static string EncodingSheet() {
        return SheetText(3);
    }

    // One of `nome.ua`'s four arenas as a string. WHICH one is kin's own
    // numbering, asked for by the same four calls in every arm.
    private static string SheetText(int which) {
        var cs = Nome.Port.NewCells();
        int n;
        if (which == 0) {
            n = Nome.Ua.UaFill(cs);
        } else if (which == 1) {
            n = Nome.Ua.QuirksFill(cs);
        } else if (which == 2) {
            n = Nome.Ua.HintsFill(cs);
        } else {
            n = Nome.Ua.EncodingFill(cs);
        }
        var b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) Nome.Port.CellsAt(cs, i);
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
        internal readonly Nome.Port.Cells Reg;
        internal readonly Nome.Port.Cells Was;
        internal readonly Nome.Port.Cells State = Nome.Port.NewCells();
        // The tags this run has already written into `Was`.
        internal readonly System.Collections.Generic.HashSet<string> Recorded =
            new System.Collections.Generic.HashSet<string>();

        internal Run(Engine e, Nome.Port.Cells reg, Nome.Port.Cells was) {
            E = e;
            Reg = reg;
            Was = was;
        }

        internal void Step(Nome.Document d, int el) {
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
    private void RunFixpoint(Nome.Document d) {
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
        Nome.Expand.XdInit(r.State, d.Root);
        d.Run = r;
        try {
            while (true) {
                int el = Nome.Expand.XdNext(r.State, r.Reg, r.Was, d.Nodes,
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
    private void Record(Nome.Document d, Run r, int el) {
        string tag = d.TagName(el);
        // AND ONCE PER TAG IS A COST GUARD, which D786 argued in the Java arm and
        // a mutation says again here: `register-at` DEDUPES the row, so the record
        // is the same either way. What the set saves is one COPY of the tag name
        // into the text arena per expanded element.
        if (!r.Recorded.Add(tag)) {
            return;
        }
        int at = Nome.Dom.NodeAt(d.Nodes, el, Nome.Dom.NfStart());
        int span = Nome.Dom.NodeAt(d.Nodes, el, Nome.Dom.NfSpan());
        int row = Nome.Registry.RegFind(r.Reg, d.Text, at, span);
        if (row < 0) {
            return;
        }
        Nome.Registry.RegisterAt(r.Was, d.Text,
            Nome.Registry.RegAt(r.Reg, row, Nome.Registry.GfName()),
            Nome.Registry.RegAt(r.Reg, row, Nome.Registry.GfNameLen()),
            Nome.Registry.RegAt(r.Reg, row, Nome.Registry.GfToken()),
            Nome.Registry.RegAt(r.Reg, row, Nome.Registry.GfTokenLen()));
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
    private void StepOne(Nome.Document d, Run r, int el) {
        var ctx = new Nome.Context(d, el, r);
        Nome.Expander fn = null;
        GenReg gen = null;
        string tag = ctx.TagName();
        for (int i = 0; i < cfg.ExpanderName.Count; i++) {
            if (cfg.ExpanderName[i] == tag) {
                fn = cfg.ExpanderFn[i];
                gen = cfg.ExpanderGen[i];
            }
        }
        Nome.Answer a = gen != null ? Generated(d, ctx, gen) : fn == null ? Nome.Answer.Declined_() : fn(ctx);
        if (!ctx.Live()) {
            a = Nome.Answer.Declined_();
        }
        int flags = 0;
        if (a.Shadow.Length > 0) {
            flags |= Nome.Expand.XaShadow();
        }
        if (a.Children.Length > 0) {
            flags |= Nome.Expand.XaChildren();
        }
        if (a.State.Length > 0) {
            flags |= Nome.Expand.XaState();
        }
        Nome.Expand.XdApply(r.State, d.Nodes, d.Attrs, d.Text,
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), el, flags,
            Utf8(a.Shadow), Utf8(a.Children), Utf8(a.State));
        Nome.Lazy.LzNote(d.Xr, el, flags);
    }

    // ------------------------------------------------- generators (BG3a)
    //
    // See the Go host's generator.go: the chunks are drained at expansion
    // today, byte for byte the rows written as a declarative shadow root; the
    // loop below answers chunk i from the render's memo or the generator, so
    // BG2b-4's lazy windows need no API change. The hint, the charges and the
    // sentence are kin's (`nome.bulkgen`).

    internal sealed class GenReg {
        internal readonly Nome.GeneratorSource Open;
        internal readonly bool Replayable;
        internal GenReg(Nome.GeneratorSource open, bool replayable) { Open = open; Replayable = replayable; }
    }

    // One generator element's answer in one render.
    internal sealed class GenTake {
        internal string Tag;
        internal Nome.Frame Frame;
        internal readonly System.Collections.Generic.List<string> Chunks = new System.Collections.Generic.List<string>();
        internal bool Done;
    }

    // A render's generator answers in expansion order (kin's), shared by every
    // pass of the render; At is the next element of this pass.
    internal sealed class GenWindow {
        internal readonly Nome.Port.Cells st = Nome.Port.NewCells(),
            summary = Nome.Port.NewCells(),
            index = Nome.Port.NewCells(),
            sizes = Nome.Port.NewCells(),
            sheets = Nome.Port.NewCells(),
            xref = Nome.Port.NewCells(),
            pics = Nome.Port.NewCells(),
            seen = Nome.Port.NewCells(),
            pairs = Nome.Port.NewCells(),
            map = Nome.Port.NewCells(),
            hs = Nome.Port.NewCells(),
            // The file's bytes so far when it is held to the end (object
            // streams, encryption, PDF/X, a claim: `PdStreamsFile` 0), which
            // the next window appends to (D1884).
            held = Nome.Port.NewCells(),
            // Every windowed render's link and destination records by
            // window (EW9, D1906, D1907).
            links = Nome.Port.NewCells(),
            lbytes = Nome.Port.NewCells();
        // EW5's (D1970, as the Go host's genWindow): the named strings across
        // a cut and the bookmark records by window (D1899, D1900), the count
        // pass's merged body glyph map (D1920), the forward facts and the id
        // index (EW8, D1932); empty on every other windowed render. uni: the
        // last projection's glyph pairs (D1898).
        internal Nome.Port.Cells carry = Nome.Port.NewCells(),
            marks = Nome.Port.NewCells(),
            mbytes = Nome.Port.NewCells(),
            plain = Nome.Port.NewCells(),
            fwd = Nome.Port.NewCells(),
            fids = Nome.Port.NewCells(),
            uni;
        // The render's held pages (D1914; on the embedder's spill, D1915),
        // put on each window's emission and disposed when the loop ends.
        internal Nome.Port.HeldStore heldStore;
        // The job with the render's one entropy draw, from the first write window.
        internal Nome.Port.Cells job;
        internal Nome.Frame frame;
        internal Nome.Port.Cells account;
        internal System.Text.StringBuilder buf = new System.Text.StringBuilder();
        internal int bytes;
        internal bool invalid;
        internal readonly System.Collections.Generic.List<byte[]> fields = new System.Collections.Generic.List<byte[]>();
    }

    private static string replayFields(byte[] data) {
        var output = Nome.Port.NewBytes();
        Nome.Pull.PlReplay(data, output);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(output));
    }

    private static void declineWindow(GenWindow w, GenMemo memo, string tag, string rejected) {
        if (w.frame != null) {
            var take = new GenTake { Tag = tag, Frame = w.frame, Done = true };
            foreach (var data in w.fields) take.Chunks.Add(replayFields(data));
            if (rejected != null) take.Chunks.Add(rejected);
            while (w.frame.Rows != null && Nome.Pull.PlLast(w.st) == 0) {
                string chunk;
                try { chunk = w.frame.Rows.Next(Nome.Bulkgen.GrWant(0)); }
                catch (System.Exception x) { throw GenFailure(tag, take.Chunks.Count, x); }
                if (chunk == null) break;
                Nome.Bulkgen.GrCharge(w.account, Utf8(chunk).Length, 1);
                take.Chunks.Add(chunk);
            }
            memo.Takes.Add(take);
        }
    }

    // A decline. Once the write pass has handed a window to an embedder's
    // stream (`streamed`), a fallback would write a second file after that
    // prefix, so it is `generator-failed` instead (B37).
    private static void decline(GenWindow w, bool once, bool streamed, GenMemo fallback, string tag, string rejected, int at) {
        if (streamed && Nome.Pull.PlWritten(w.st) != 0) throw Changed(tag, at);
        if (once) declineWindow(w, fallback, tag, rejected);
    }

    // `generator-failed` at chunk `at`, cause `gr-changed`: the rows differ
    // from an earlier pass's (B38), an error in any pass.
    private static NomeException Changed(string tag, int at) {
        var cause = Nome.Port.NewBytes();
        Nome.Bulkgen.GrChanged(cause);
        return GenFailure(tag, at, new System.InvalidOperationException(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(cause))));
    }

    // streamed: `file` is the embedder's stream (RenderTo), not a buffer the
    // caller discards on a decline (Render).
    private bool renderWindows(string source, Nome.Medium medium, System.IO.Stream file, bool streamed, GenMemo fallback) {
        if (cfg.ExpanderName.Count != 1 || cfg.PacksAnswer != null || !OnlyWindowSetting() || cfg.SheetSrc.Count > 1) return false;
        var g = cfg.ExpanderGen[0];
        string tag = cfg.ExpanderName[0];
        if (g == null || fallback.Takes.Count != 0 || !source.Contains("<" + tag + "></" + tag + ">")
                || source.IndexOf("<" + tag) != source.LastIndexOf("<" + tag)
                || Nome.Pull.PlSource(Utf8(source.ToLowerInvariant())) == 0) return false;
        bool once = !g.Replayable;
        var memo = new GenMemo();
        var w = new GenWindow();
        memo.window = w;
        Nome.Pull.PlOpen(w.st);
        while (Nome.Pull.PlPhase(w.st) < 3) {
            bool finished = false;
            bool replay = once && Nome.Pull.PlReplays(w.st) != 0;
            try {
                ExpandLazily(source, memo);
                if (w.invalid || w.frame == null || (w.frame.Rows == null && !replay)) {
                    decline(w, once, streamed, fallback, tag, null, 0);
                    finished = true;
                    return false;
                }
                int chunkIndex = 0;
                while (true) {
                    int want;
                    while ((want = Nome.Pull.PlWant(w.st)) > 0) {
                        string chunk;
                        if (replay) chunk = chunkIndex == w.fields.Count ? null : replayFields(w.fields[chunkIndex]);
                        else {
                            try { chunk = w.frame.Rows.Next(want); }
                            catch (System.Exception x) { throw GenFailure(tag, chunkIndex, x); }
                        }
                        if (chunk == null) {
                            // A replayable source read other rows than the first
                            // pass: an error, not a decline (B38).
                            if (Nome.Pull.PlEnd(w.st) != 0) throw Changed(tag, chunkIndex);
                            break;
                        }
                        byte[] data = Utf8(chunk);
                        if (!replay) Nome.Bulkgen.GrCharge(w.account, data.Length, 1);
                        chunkIndex++;
                        if (Nome.Pull.PlChunk(w.st, data, w.bytes) != 0) {
                            decline(w, once, streamed, fallback, tag, chunk, chunkIndex - 1);
                            finished = true; return false;
                        }
                        if (once && !replay) {
                            var fields = Nome.Port.NewBytes();
                            if (Nome.Pull.PlValues(data, fields) != 0) {
                                declineWindow(w, fallback, tag, chunk);
                                finished = true; return false;
                            }
                            w.fields.Add(Nome.Port.BytesBlob(fields));
                        }
                        w.buf.Append(chunk);
                        w.bytes += data.Length;
                    }
                    if (Nome.Pull.PlResident(w.st) > 0) {
                        var doc = ExpandLazily(source, memo);
                        doc.RenderOwned = true;
                        doc.Resolve(this);
                        doc.FillFaces();
                        if (w.invalid || doc.ContainerRules()) {
                            decline(w, once, streamed, fallback, tag, null, chunkIndex);
                            finished = true;
                            return false;
                        }
                        var page = Project(doc, medium);
                        if (Nome.Port.CellsLen(doc.BlockMarks) == 0 || Nome.Pull.PlReason(w.st) != 0) {
                            decline(w, once, streamed, fallback, tag, null, chunkIndex);
                            finished = true;
                            return false;
                        }
                        if (page != null) EmitTo(page, doc, file);
                    } else if (Nome.Port.CellsLen(w.summary) == 0) {
                        decline(w, once, streamed, fallback, tag, null, chunkIndex);
                        finished = true;
                        return false;
                    }
                    int cut = Nome.Pull.PlAdvance(w.st);
                    if (cut < 0) { w.buf = new System.Text.StringBuilder(); w.bytes = 0; break; }
                    byte[] raw = Utf8(w.buf.ToString());
                    int chars = System.Text.Encoding.UTF8.GetCharCount(raw, 0, cut);
                    w.buf.Remove(0, chars);
                    w.bytes -= cut;
                }
                finished = true;
            } finally {
                if (w.frame != null && w.frame.Rows != null) {
                    Nome.IGenerator rows = w.frame.Rows;
                    w.frame = once ? new Nome.Frame(w.frame.Head, w.frame.Tail, null, w.frame.State) : null;
                    try { rows.Dispose(); }
                    catch (System.Exception x) { if (finished) throw GenFailure(tag, Nome.Bulkgen.GrAtClose(), x); }
                }
            }
        }
        return true;
    }

    // No job setting but `eager-window-pages`, which only picks the route
    // (EW2, D1876); any other keeps the whole path.
    private bool OnlyWindowSetting() {
        // Nor a job input the windows' writer does not carry (`JbWindowed`,
        // D1884: object streams, encryption and attachments it does).
        if (Nome.Pdfjob.JbWindowed(job) == 0) return false;
        foreach (int k in cfg.Settings.Keys) if (k != Nome.Settings.SkEagerWindowPages()) return false;
        return true;
    }

    // BG2b-4b EW2 (D1876; see the Go host's eagerwin.go): an eager document
    // whose own bytes are a D1818 frame and plain rows (`pl-document`, on the
    // bytes, before any parse) and whose rows are above `eager-window-pages`
    // (`pl-over`) renders a page window at a time, each window the head, the
    // rows it holds and the tail expanded as a small document. The resident
    // rows are one byte range [lo, hi) of the rows. false before any byte:
    // the caller renders the document whole.
    private bool RenderEager(string source, Nome.Medium medium, System.IO.Stream file, bool streamed) {
        if (cfg.ExpanderName.Count != 0 || cfg.PacksAnswer != null || cfg.SheetSrc.Count > 1 || !OnlyWindowSetting()) return false;
        byte[] src = Utf8(source);
        var span = Nome.Port.NewCells();
        var ends = Nome.Port.NewCells();
        // D1910: the screen reads the source's lowering in place (no lowered copy).
        if (Nome.Pull.PlDocument(src, span, ends) == 0) return false;
        int rows = Nome.Pull.PlResident(ends);
        if (Nome.Pull.PlOver(rows) == 0) return false;
        int a = Nome.Port.CellsAt(span, 0), b = Nome.Port.CellsAt(span, 1);
        // D1902: the pages held for `counter(pages)` (no count pass), and the
        // count pass where the held pages refuse (`pl-held-refused`): nothing
        // has reached the writer then, so the render runs again.
        for (int pass = 0; pass < 2; pass++) {
            int got = EagerWindows(source, medium, file, streamed, src, ends, rows, a, b, pass == 0);
            if (got >= 0) return got == 1;
        }
        return false;
    }

    /// The eager window loop, the pages held or counted: 1 rendered, 0
    /// declined, -1 the held pages refused before any byte (D1902).
    private int EagerWindows(string source, Nome.Medium medium, System.IO.Stream file, bool streamed, byte[] src, Nome.Port.Cells ends, int rows, int a, int b, bool held) {
        var memo = new GenMemo();
        var w = new GenWindow();
        memo.window = w;
        try {
            return EagerLoop(source, medium, file, streamed, src, ends, rows, a, b, held, memo, w);
        } finally {
            w.heldStore?.Dispose();
        }
    }

    private int EagerLoop(string source, Nome.Medium medium, System.IO.Stream file, bool streamed, byte[] src, Nome.Port.Cells ends, int rows, int a, int b, bool held, GenMemo memo, GenWindow w) {
        Nome.Pull.PlOpen(w.st);
        if (held) Nome.Pull.PlHold(w.st);
        while (Nome.Pull.PlPhase(w.st) < 3) {
            int lo = 0, hi = 0, r = 0;
            while (true) {
                int want;
                while ((want = Nome.Pull.PlWant(w.st)) > 0) {
                    if (r == rows) {
                        // The same bytes every pass: a digest mismatch is nome's bug.
                        if (Nome.Pull.PlEnd(w.st) != 0) throw new System.InvalidOperationException("eager-windows: the document's rows changed between passes");
                        break;
                    }
                    int next = System.Math.Min(r + want, rows);
                    int stop = next == rows ? b - a : Nome.Pull.PlRowEnd(ends, next - 1);
                    if (Nome.Pull.PlChunkIn(w.st, src, a + hi, a + stop, hi - lo) != 0) return EagerDecline(w, streamed) ? 1 : 0;
                    hi = stop;
                    r = next;
                }
                if (Nome.Pull.PlResident(w.st) > 0) {
                    var doc = new byte[a + (hi - lo) + (src.Length - b)];
                    System.Array.Copy(src, 0, doc, 0, a);
                    System.Array.Copy(src, a + lo, doc, a, hi - lo);
                    System.Array.Copy(src, b, doc, a + (hi - lo), src.Length - b);
                    var d = ExpandLazily(System.Text.Encoding.UTF8.GetString(doc), memo);
                    d.RenderOwned = true;
                    d.Resolve(this);
                    d.FillFaces();
                    if (d.ContainerRules()) return EagerDecline(w, streamed) ? 1 : 0;
                    var page = Project(d, medium);
                    if (Nome.Pull.PlReason(w.st) == Nome.Pull.PlHeldRefused()) return -1;
                    if (Nome.Pull.PlReason(w.st) != 0) return EagerDecline(w, streamed) ? 1 : 0;
                    if (Nome.Pull.PlPhase(w.st) == 2 && page != null) {
                        EmitTo(page, d, file);
                        if (Nome.Pull.PlReason(w.st) == Nome.Pull.PlHeldRefused()) return -1;
                    }
                } else if (Nome.Port.CellsLen(w.summary) == 0) return EagerDecline(w, streamed) ? 1 : 0;
                int cut = Nome.Pull.PlAdvance(w.st);
                if (cut < 0) break;
                lo += cut;
            }
        }
        return 1;
    }

    // A layout decline on the eager route: the whole path renders the
    // document, unless a write window already reached the embedder's stream.
    private static bool EagerDecline(GenWindow w, bool streamed) {
        EwDeclined(Nome.Pull.PlReason(w.st), 0);
        if (streamed && Nome.Pull.PlWritten(w.st) != 0)
            throw new System.InvalidOperationException("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        return false;
    }

    // ------------------------------------------------- EW5 (D1897; D1970 here)
    //
    // BG2b-4b EW5: THE WINDOW LOOP OVER A RESIDENT DOCUMENT, the Go host's
    // eagerwin.go (`renderUnits`, `unitsWindows`, `unitsPlain`) and the Rust
    // host's `render_units`. The document is expanded, resolved and cascaded
    // once (`EwPrepare`), the census cuts its flow into units, and each window
    // is EW4's window document over units [lo, hi), projected and, in the
    // write pass, emitted; then dropped. Kin's cursor (`nome.pull`) carries
    // the page offset, the total, the column summary, the footnotes and the
    // writer state; the named strings (`mg-carry-*`), the bookmark and link
    // records, the plain-glyph verdict and the forward facts ride in the
    // GenWindow as the Go host's do. Every cut and every pass is kin's.

    // D1962: the last eager window decline on this thread, (reason, detail)
    // as the Go host's `declineProbe` sees it, or (0, windows) for a render
    // EW5's loop took; a test seam (`EwTakeDecline`); a declined render goes
    // on whole.
    [System.ThreadStatic] private static int ewDeclineReason, ewDeclineDetail;

    internal static void EwDeclined(int reason, int detail) {
        ewDeclineReason = reason;
        ewDeclineDetail = detail;
    }

    // The last eager window decline on this thread since the last call, and
    // none after it.
    internal static (int, int) EwTakeDecline() {
        var got = (ewDeclineReason, ewDeclineDetail);
        ewDeclineReason = 0;
        ewDeclineDetail = 0;
        return got;
    }

    // The document as `Render` holds it where the projection would build the
    // box tree (EW4): expanded and resolved, its `@media` marks taken against
    // m, the page medium and the viewport guess made, generated content and
    // the display arena filled.
    internal Nome.Document EwPrepare(string source, Nome.Medium m) {
        var d = ExpandLazily(source, new GenMemo());
        d.RenderOwned = true;
        d.Resolve(this);
        if (d.PendingFaces() == 0) EwPrefix(d, m);
        else {
            while (true) {
                long before = Nome.Port.FaceWants();
                EwPrefix(d, m);
                if (Nome.Port.FaceWants() == before || !d.RefillFaces(before)) break;
            }
        }
        return d;
    }

    private void EwPrefix(Nome.Document d, Nome.Medium m) {
        d.Media(this, m);
        d.ViewportGuess(d.PageMedium(m));
        d.Display(this);
    }

    // The route's test on the source alone, before any parse: the
    // configuration the windows carry, and a source past the threshold (its
    // UTF-8 bytes are at least its census weight).
    private bool UnitsScreen(string source) {
        if (cfg.ExpanderName.Count != 0 || cfg.PacksAnswer != null || cfg.SheetSrc.Count > 1 || !OnlyWindowSetting()) return false;
        return Nome.Eagerwin.EwOver(Utf8Length(source)) == 1;
    }

    // EW5's window loop into `file`, `pages` a window's pages (0:
    // `pw-pages`), past the threshold unless `force`: whether it rendered,
    // the windows it wrote (minus `pl-token-mismatch` where a resumed window
    // missed its token, EW6), and the prepared document when it did not and
    // no window touched it.
    private (bool ok, int windows, Nome.Document prepared) RenderUnits(System.IO.Stream file, bool streamed, string source, Nome.Medium m, int pages, bool force) {
        var d = EwPrepare(source, m);
        if (!d.EwCuttable() || d.ContainerRules() || d.EwPictures()) {
            EwDeclined(Nome.Pull.PlUnitsWhy(0, 0, Nome.Port.NewCells(), 0), -1);
            return (false, 0, d);
        }
        var c = d.EwCensus(this);
        int kind = Nome.Eagerwin.EwKind(c.Tree, c.Units, c.Spine, c.N);
        // D1962: a refusal names its reason (`pl-units-why`).
        int why = Nome.Pull.PlUnitsWhy(1, kind, c.Res, force ? 1 : 0);
        if (why != 0) {
            int detail = kind == 0 ? -2 : Nome.Port.CellsAt(c.Res, 0) | Nome.Port.CellsAt(c.Res, 1) | Nome.Port.CellsAt(c.Res, 2);
            EwDeclined(why, detail);
            return (false, 0, d);
        }
        var idx = d.EwGroups(c.Ids, c.Units);
        int stride = Nome.Eagerwin.EwUnitStride();
        // The units' weights summed from the first (`weight(a, b)` is
        // sum[b] - sum[a], the I32 sums the Go host's loop makes).
        var sum = new int[c.N + 1];
        var node = new int[c.N];
        for (int u = 0; u < c.N; u++) {
            sum[u + 1] = unchecked(sum[u] + Nome.Port.CellsAt(c.Units, u * stride + 3));
            node[u] = Nome.Port.CellsAt(c.Ids, Nome.Port.CellsAt(c.Units, u * stride));
        }
        int spine = Nome.Port.CellsAt(c.Ids, c.Spine);
        // D1902: held pages, and the count pass where they refuse; EW8
        // (D1932): a document with page references takes the count passes.
        bool[] routes = c.Forward ? new[] {false} : new[] {true, false};
        foreach (bool held in routes) {
            var gw = new GenWindow();
            (bool ok, int windows, bool again) got;
            try {
                got = UnitsLoop(file, streamed, d, c, idx, m, kind, pages, spine, node, sum, held, gw);
            } finally {
                gw.heldStore?.Dispose();
            }
            if (!got.again) {
                // D1970: and a render the loop took, as (0, its windows).
                if (got.ok) EwDeclined(0, got.windows);
                return (got.ok, got.windows, null);
            }
        }
        return (false, 0, null);
    }

    private static void EwClone(Nome.Port.Cells to, Nome.Port.Cells from) {
        Nome.Port.CellsDrop(to, 0);
        Nome.Port.CellsAppend(to, from, 0, Nome.Port.CellsLen(from));
    }

    // RenderUnits' loop, the pages held or counted; again where the held
    // pages refused before any byte (D1902).
    private (bool ok, int windows, bool again) UnitsLoop(System.IO.Stream file, bool streamed, Nome.Document d,
            Nome.Document.EwCensusOf c, Nome.Port.Cells idx, Nome.Medium m, int kind, int pages, int spine,
            int[] node, int[] sum, bool held, GenWindow gw) {
        int n = c.N;
        Nome.Pull.PlOpenUnits(gw.st, kind, pages);
        if (held) Nome.Pull.PlHold(gw.st);
        // EW8 (D1932, D1944): the forward facts' table over the resident
        // document and the spine, whose ancestors no window holds whole.
        // D2011: the spans are the census's (`ew-spans`): the spine's flat
        // ancestors and the `display: contents` elements it looked through.
        if (c.Forward) {
            var spans = Nome.Port.NewCells();
            Nome.Eagerwin.EwSpans(c.Tree, c.Ids, c.Spine, spans);
            Nome.Pageref.XpFwdOpen(gw.fwd, gw.fids, d.Nodes, d.Attrs, d.Text, d.DocumentElement(), spans);
        }
        int windows = 0;
        // D1898, D1920: the plain-glyph verdict where the body and margin
        // pairs meet, and every other glyph's (see the Go host).
        Nome.Port.Cells sim = Nome.Port.NewCells(), notes = Nome.Port.NewCells();
        int body = -2, plain = held ? -1 : -2;
        Nome.Port.Cells snap = Nome.Port.NewCells(), snapSum = Nome.Port.NewCells(), snapCarry = Nome.Port.NewCells();
        int snapLo = 0, snapHi = 0;
        while (Nome.Pull.PlPhase(gw.st) < 3) {
            int lo = 0, hi = 0;
            // EW7 (D1899, D1900): each pass carries the named strings from an
            // empty table, and the write pass gathers the bookmark records.
            Nome.Margin.MgCarryOpen(gw.carry);
            gw.marks = Nome.Port.NewCells();
            gw.mbytes = Nome.Port.NewCells();
            Nome.Port.CellsDrop(gw.links, 0);
            Nome.Port.CellsDrop(gw.lbytes, 0);
            // EW8 (D1932): a pass records the table afresh; a count pass run
            // again merges its own body pairs from none.
            Nome.Pageref.XpFwdPass(gw.fwd);
            if (Nome.Pull.PlPhase(gw.st) == 1) { sim = Nome.Port.NewCells(); body = -2; }
            while (true) {
                if (kind == 2) {
                    while (hi < n && (unchecked(sum[hi] - sum[lo]) < Nome.Pull.PlTarget(gw.st) || hi < lo + 2)) hi++;
                    if (hi == n && Nome.Pull.PlLast(gw.st) == 0) Nome.Pull.PlEnd(gw.st);
                } else {
                    for (int want = Nome.Pull.PlWant(gw.st); want > 0; want = Nome.Pull.PlWant(gw.st)) {
                        if (hi == n) { Nome.Pull.PlEnd(gw.st); break; }
                        int next = System.Math.Min(hi + want, n);
                        for (int u = hi; u < next; u++) Nome.Pull.PlPushUnit(gw.st, u - lo + 1);
                        hi = next;
                    }
                }
                var kept = Nome.Port.NewCells();
                var wd = d.EwWindow(idx, lo, hi, kept);
                Nome.Pageref.XpFwdWindow(gw.fwd, kept);
                if (kind == 2) {
                    Nome.Pull.PlUnitsReset(gw.st, Nome.Ewslice.EwsNew(kept, spine));
                    for (int u = lo; u < hi; u++) Nome.Pull.PlPushUnit(gw.st, Nome.Ewslice.EwsNew(kept, node[u]));
                }
                if (Nome.Pull.PlPhase(gw.st) == 1) {
                    EwClone(snap, gw.st);
                    EwClone(snapSum, gw.summary);
                    EwClone(snapCarry, gw.carry);
                    snapLo = lo;
                    snapHi = hi;
                }
                var memo = new GenMemo();
                memo.window = gw;
                wd.Gens = memo;
                var p = Project(wd, m);
                int why = Nome.Pull.PlReason(gw.st);
                if (why == Nome.Pull.PlHeldRefused()) return (false, 0, true);
                if (why == Nome.Pull.PlGrow()) {
                    if (Nome.Pull.PlGrowWindow(gw.st) == 0) { EagerDecline(gw, streamed); return (false, 0, false); }
                    continue;
                }
                if (why == Nome.Pull.PlTokenMismatch()) {
                    // EW6 (D1904): the window laid out again from its anchor
                    // did not reach its token; production renders whole and
                    // the loop's oracle is told.
                    EagerDecline(gw, streamed);
                    return (false, -why, false);
                }
                if (why != 0) { EagerDecline(gw, streamed); return (false, 0, false); }
                int phase = Nome.Pull.PlPhase(gw.st);
                if (phase == 1) {
                    body = Nome.Emitfile.EfPlainBodyLast(sim, gw.uni ?? Nome.Port.NewCells(), gw.st);
                } else if (phase == 2 && p != null) {
                    var uni = p.UniCells();
                    bool clash = Nome.Emitfile.EfPlainNote(notes, gw.plain, uni, gw.st) == 1;
                    int got = Nome.Emitfile.EfPlainCollision(sim, uni, gw.st);
                    if (clash || (got > -2 && got != plain) || (Nome.Pull.PlLast(gw.st) == 1 && Nome.Emitfile.EfPlainCheck(notes, sim) == 1)) {
                        if (held) return (false, 0, true);
                        EagerDecline(gw, streamed);
                        return (false, 0, false);
                    }
                    EmitTo(p, wd, file);
                    if (Nome.Pull.PlReason(gw.st) == Nome.Pull.PlHeldRefused()) return (false, 0, true);
                    windows++;
                }
                int cut;
                if (kind == 2) {
                    int prefix = Nome.Port.CellsAt(gw.st, 4), used = Nome.Port.CellsAt(gw.st, 7);
                    cut = Nome.Pull.PlUnitAdvance(gw.st, unchecked(sum[lo + used] - sum[lo + prefix]));
                } else cut = Nome.Pull.PlAdvance(gw.st);
                if (cut < 0) break;
                // What left the committed window enters the next (D1899).
                Nome.Margin.MgCarryCommit(gw.carry);
                lo += cut;
            }
            // EW8 (D1932): a count pass is a round -- run again until one
            // reproduces the table it read; the write pass must have.
            if (Nome.Projloop.PjFwdNext(gw.st, gw.fwd) == 1) {
                if (Nome.Pull.PlReason(gw.st) == Nome.Pull.PlFwdMismatch())
                    throw new System.InvalidOperationException("eager-windows: the write pass's page references are not the count pass's");
                EagerDecline(gw, streamed);
                return (false, 0, false);
            }
            if (Nome.Pull.PlPhase(gw.st) == 1) continue;
            if (Nome.Pull.PlPhase(gw.st) == 2 && plain == -2) {
                plain = UnitsPlain(d, idx, m, snap, snapSum, snapCarry, gw.fwd, gw.fids, snapLo, snapHi, body, Nome.Pull.PlTotal(gw.st));
                Nome.Pull.PlSetPlain(gw.st, plain);
                // D1920: the count pass's merged body map, the whole's.
                gw.plain = sim;
                sim = Nome.Port.NewCells();
            }
        }
        return (true, windows, false);
    }

    // D1898's verdict for the write pass (see the Go host's `unitsPlain`):
    // the count pass's last window projected again as the write pass will
    // for the whole document's first margin pair; the glyph when it is the
    // whole's last body pair, else -1.
    private int UnitsPlain(Nome.Document d, Nome.Port.Cells idx, Nome.Medium m, Nome.Port.Cells snap, Nome.Port.Cells sum,
            Nome.Port.Cells carry, Nome.Port.Cells fwd, Nome.Port.Cells fids, int lo, int hi, int body, int total) {
        if (body < 0) return -1;
        var tmp = new GenWindow();
        Nome.Port.CellsAppend(tmp.st, snap, 0, Nome.Port.CellsLen(snap));
        Nome.Port.CellsAppend(tmp.summary, sum, 0, Nome.Port.CellsLen(sum));
        Nome.Port.CellsAppend(tmp.carry, carry, 0, Nome.Port.CellsLen(carry));
        // EW8 (D1932): the settled table, read as the write pass will; the
        // copy's records go nowhere.
        Nome.Port.CellsAppend(tmp.fwd, fwd, 0, Nome.Port.CellsLen(fwd));
        Nome.Port.CellsAppend(tmp.fids, fids, 0, Nome.Port.CellsLen(fids));
        Nome.Port.CellsSet(tmp.st, 0, 2);
        Nome.Port.CellsSet(tmp.st, 3, total);
        var kept = Nome.Port.NewCells();
        var wd = d.EwWindow(idx, lo, hi, kept);
        Nome.Pageref.XpFwdWindow(tmp.fwd, kept);
        var memo = new GenMemo();
        memo.window = tmp;
        wd.Gens = memo;
        if (Project(wd, m) == null || tmp.uni == null) return -1;
        return Nome.Emitfile.EfPlainMarginFirst(tmp.uni, tmp.st) == body ? body : -1;
    }

    // EW5's window loop with windows of `pages` pages, whatever the
    // document's size and the byte route (the oracle and the measurements
    // force the general path with it; see the Go host's `EwLoopRender`): the
    // PDF and the windows written, null where the loop declined; a resumed
    // window that did not reach its break token (EW6) is a fault.
    //
    // Internal: for nome's own gates and tests, not part of the supported API.
    internal (byte[] pdf, int windows)? EwLoopRender(string source, Nome.Medium m, int pages) =>
        NomeException.Guard<(byte[], int)?>(() => {
            using var scope = Scope();
            var buf = new System.IO.MemoryStream();
            var u = RenderUnits(buf, false, source, m, pages, true);
            if (u.windows < 0) throw new System.InvalidOperationException("nome: a resumed window did not reach its token (reason " + (-u.windows) + ")");
            return u.ok ? (buf.ToArray(), u.windows) : null;
        });

    // `EwLoopRender` into `output`, as RenderTo writes: the windows written,
    // 0 where the loop declined.
    internal int EwLoopRenderTo(System.IO.Stream output, string source, Nome.Medium m, int pages) =>
        NomeException.Guard(() => {
            using var scope = Scope();
            var u = RenderUnits(output, true, source, m, pages, true);
            if (u.windows < 0) throw new System.InvalidOperationException("nome: a resumed window did not reach its token (reason " + (-u.windows) + ")");
            return u.ok ? u.windows : 0;
        });

    internal sealed class GenMemo {
        internal GenWindow window;
        internal readonly System.Collections.Generic.List<GenTake> Takes = new System.Collections.Generic.List<GenTake>();
        internal int At;
    }

    // The `generator-failed` refusal at `at`, its cause kept.
    static NomeException GenFailure(string tag, int at, System.Exception cause) {
        var b = Nome.Port.NewBytes();
        Nome.Bulkgen.GrFailed(Utf8(tag), at, b);
        return NomeException.Diagnosed(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(b)) + cause.Message, cause);
    }

    static int Utf8Length(string s) => (int)System.Math.Min((long)System.Text.Encoding.UTF8.GetByteCount(s), int.MaxValue);

    // A generator element's answer: open (or the memo), every chunk drained in
    // order into the shadow root, and Dispose -- which always runs.
    private Nome.Answer Generated(Nome.Document d, Nome.Context ctx, GenReg g) {
        string tag = ctx.TagName();
        GenMemo m = d.Gens;
        int at = m.At++;
        if (m.window != null) {
            var w = m.window;
            if (at != 0) { w.invalid = true; return Nome.Answer.Declined_(); }
            if (w.frame == null) {
                try { w.frame = g.Open(ctx); }
                catch (System.Exception x) { throw GenFailure(tag, Nome.Bulkgen.GrAtOpen(), x); }
                if (w.frame == null) { w.invalid = true; return Nome.Answer.Declined_(); }
                w.account = Nome.Port.NewCells();
                Nome.Bulkgen.GrCharge(w.account, Utf8(w.frame.Head).Length + Utf8(w.frame.Tail).Length, 0);
                w.invalid = Nome.Pull.PlFrame(Utf8(w.frame.Head.Trim().ToLowerInvariant()), Utf8(w.frame.Tail.Trim())) == 0;
            }
            var answer = new Nome.Answer();
            answer.Shadow = w.frame.Head + w.buf.ToString() + w.frame.Tail;
            answer.State = w.frame.State;
            return answer;
        }
        while (m.Takes.Count <= at) m.Takes.Add(null);
        bool keep = !g.Replayable;
        GenTake take = m.Takes[at];
        Nome.IGenerator rows = null;
        bool ended;
        if (keep && take != null && take.Tag == tag && take.Done) {
            ended = true;
        } else {
            take = new GenTake { Tag = tag };
            Nome.Frame f;
            try {
                f = g.Open(ctx);
            } catch (System.Exception x) when (x is not System.OutOfMemoryException) {
                throw GenFailure(tag, Nome.Bulkgen.GrAtOpen(), x);
            }
            f ??= new Nome.Frame("", "", null);
            take.Frame = f;
            rows = f.Rows;
            ended = rows == null;
            if (keep) m.Takes[at] = take;
        }
        bool finished = false;
        try {
            var f = take.Frame;
            Nome.Bulkgen.GrCharge(d.GenAcct(), Utf8Length(f.Head) + Utf8Length(f.Tail), 0);
            var sb = new System.Text.StringBuilder(f.Head);
            for (int i = 0; ; i++) {
                while (i >= take.Chunks.Count && !ended) {
                    string s;
                    try {
                        s = rows.Next(Nome.Bulkgen.GrWant(0));
                    } catch (System.Exception x) when (x is not System.OutOfMemoryException) {
                        throw GenFailure(tag, take.Chunks.Count, x);
                    }
                    if (s == null) {
                        ended = true;
                        take.Done = keep;
                    } else {
                        take.Chunks.Add(s);
                    }
                }
                if (i >= take.Chunks.Count) break;
                string c = take.Chunks[i];
                Nome.Bulkgen.GrCharge(d.GenAcct(), Utf8Length(c), 1);
                sb.Append(c);
            }
            sb.Append(f.Tail);
            finished = true;
            var a = new Nome.Answer();
            a.Shadow = sb.ToString();
            a.State = f.State;
            return a;
        } finally {
            if (rows != null) {
                try {
                    rows.Dispose();
                } catch (System.Exception x) when (finished && x is not System.OutOfMemoryException) {
                    throw GenFailure(tag, Nome.Bulkgen.GrAtClose(), x);
                } catch (System.Exception) when (!finished) {
                }
            }
        }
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
    internal Nome.Port.Cells RegistryFor(Nome.Document d) {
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
        var text = Nome.Port.NewCells();
        Nome.Port.Cells reg = InternRegistry(text);
        var outc = Nome.Port.NewCells();
        Nome.Annot.WriteRegistry(outc, reg, text);
        var sb = new System.Text.StringBuilder("<!--");
        for (int i = 0; i < Nome.Port.CellsLen(outc); i++) {
            sb.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(outc, i)));
        }
        return sb.Append("-->").ToString();
    }

    // Every registration interned into one text arena, which is the one thing
    // `RegistryFor` and `RegistryComment` share -- and they must, or a document would
    // be expanded under one registry and record another.
    private Nome.Port.Cells InternRegistry(Nome.Port.Cells text) {
        var reg = Nome.Port.NewCells();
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
            Nome.Registry.Register(reg, text, nb, 0,
                Utf8(cfg.ExpanderName[i]).Length, tat, tspan);
        }
        return reg;
    }

    /// <summary>SPEC 2.2's loop, and the `Projection` it settled on.</summary>
    ///
    /// THE LOOP IS KIN'S (HK.4): `PjProject` runs the text, the rounds with their
    /// bands, pins and settle check, and every placement after them. This builds
    /// its inputs -- the page geometry, the layout facts, the break values, the
    /// floats' shapes -- and reads the arenas a `Projection` keeps.
    public Nome.Projection Project(Nome.Document d, Nome.Medium given) => NomeException.Guard(() => { using var scope = Scope(); return ProjectTimed(d, given); });
    private Nome.Projection ProjectTimed(Nome.Document d, Nome.Medium given) { var was=Nome.Port.InstallExecutor(Executor); try { long started=System.Diagnostics.Stopwatch.GetTimestamp(); Nome.Projection result=ProjectFaces(d,given);Nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks*100); return result; } finally { Nome.Port.InstallExecutor(was); } }
    // R1: a stage that asked for a pending face runs again once filled.
    private Nome.Projection ProjectFaces(Nome.Document d, Nome.Medium given) {
        if (d.PendingFaces()==0) return ProjectStage(d,given);
        while (true) {
            long before=Nome.Port.FaceWants(); var p=ProjectStage(d,given);
            if (Nome.Port.FaceWants()==before || !d.RefillFaces(before)) return p;
        }
    }
    // One projection and, for a document with `@container` rules, SPEC 2.2's
    // loop one level out (D1323); see the Go host.
    private Nome.Projection ProjectStage(Nome.Document d, Nome.Medium given) {
        Nome.Projection p = ProjectOnce(d, given);
        if (!d.ContainerRules()) return p;
        for (int round = 0; round < Nome.Cq.CqRounds(); round++) {
            if (d.MeasureContainers(this, p.FragsCells(), p.Medium) == 0) break;
            p = ProjectOnce(d, given);
        }
        return p;
    }

    private Nome.Projection ProjectOnce(Nome.Document d, Nome.Medium given) {
        d.Media(this, given);
        Nome.Medium m = d.PageMedium(given);
        // The viewport is the first page's page area (D1225); see the Go host.
        d.ViewportGuess(m);
        d.BoxTree(this);
        if (d.RenderOwned) d.ReleaseCascade();
        // Kin selects geometry after root break propagation (D1124).
        Nome.Port.Cells geo = Nome.Port.NewCells();
        Nome.Port.Cells facts = Nome.Port.NewCells();
        Nome.Port.Cells model = Nome.Port.NewCells();
        d.LayoutFacts(this, facts, model);
        d.BoxTree(this);
        Nome.Port.Cells brk = Nome.Port.NewCells();
        Nome.Port.Cells frags = Nome.Port.NewCells();
        Nome.Port.Cells placed = Nome.Port.NewCells();
        Nome.Port.Cells windows = Nome.Port.NewCells();
        Nome.Port.Cells texts = Nome.Port.NewCells();
        Nome.Port.Cells runs = Nome.Port.NewCells();
        Nome.Port.Cells uni = Nome.Port.NewCells();
        Nome.Port.Cells outp = Nome.Port.NewCells();
        Nome.Port.Cells info = Nome.Port.NewCells();
        int svgRequest=d.ProjectLoop(facts, model, brk, frags, placed, windows, texts, runs,
            uni, outp, info, geo, m);
        if (Nome.Port.CellsLen(info) == 0) return null;
        var p=new Nome.Projection(outp,
            Nome.Port.CellsAt(info, Nome.Projloop.PjInfoBoxes()),
            Nome.Port.CellsAt(info, Nome.Projloop.PjInfoPages()),
            Nome.Port.CellsAt(info, Nome.Projloop.PjInfoRounds()),
            Nome.Port.CellsAt(info, Nome.Projloop.PjInfoSettled()) == 1, frags, placed,
            windows, m.Mode, texts, runs, uni, Nome.Port.CellsAt(geo, Nome.Pagectx.PcxGeoInlineField(m.Mode)),
            Nome.Port.CellsAt(geo, Nome.Pagectx.PcxGeoRoomField(m.Mode)),
            Nome.Port.CellsAt(geo, Nome.Pagectx.PcxGeoStride() + Nome.Pagectx.PcxGeoRoomField(m.Mode)), geo,
            Nome.Port.CellsAt(info, Nome.Projloop.PjInfoProgression()));
        p.Medium = m;
        p.Missing = Nome.Port.CellsAt(info, Nome.Projloop.PjInfoMissing());
        if (p.Missing > 0) { p.MissingText = d.MissingText(info); p.MissingWants = d.MissingWants(info); }
        p.MissingHyphenationText = d.MissingHyphenation();
        p.MissingSegmentationText = d.MissingSegmentation();
        p.PrinceCompatText = d.PrinceCompat();
        if (svgRequest==1) p.PrepareSVG(this,d);
        return p;
    }

    /// <summary>SPEC 8's `emit(projection) -> bytes`, the configured PDF or page PNGs.</summary>
    ///
    /// Kin owns emission (HK.4); this binds pictures and the existing tables.
    public byte[] Emit(Nome.Projection p, Nome.Document d) => NomeException.Guard(() => { using var scope = Scope(); return EmitBytes(p, d); });

    /// <summary>SPEC 8's `emit`, the file written to `output` as it is made
    /// (BG1a, D1623) instead of answered: the bytes are `Emit`'s. A stream that
    /// throws stops the emission with the <see cref="NomeException"/>
    /// `sink-failed` (kind refused, the stream's exception its inner one);
    /// `output` may then hold a prefix of the file. A file nome refuses after
    /// its first bytes reached `output` is `emit-incomplete`. The stream is not
    /// closed.</summary>
    public void EmitTo(Nome.Projection p, Nome.Document d, System.IO.Stream output) =>
        NomeException.Guard(() => { using var scope = Scope(); EmitTimed(p, d, output, true); return 0; });

    /// <summary>SPEC 8's `render`, the file written to `output` as it is made
    /// (BG1a); see <see cref="EmitTo"/>.</summary>
    public void RenderTo(string source, Nome.Medium m, System.IO.Stream output) =>
        NomeException.Guard(() => { using var scope = Scope(); RenderToStage(source, m, output, new GenMemo()); return 0; });

    // With the render's generator memo (BG3a): the render a Packs answer runs
    // again shares it.
    private void RenderToStage(string source, Nome.Medium m, System.IO.Stream output, GenMemo memo) {
        bool scene = cfg.VtTime != "";
        if (!scene && (renderWindows(source, m, output, true, memo) || RenderEager(source, m, output, true))) return;
        // EW5 (D1897, D1970): see RenderStage.
        Nome.Document d = null;
        if (!scene && UnitsScreen(source)) {
            var u = RenderUnits(output, true, source, m, 0, false);
            if (u.ok) return;
            d = u.prepared;
        }
        if (d == null) {
            d = ExpandLazily(source, memo);
            d.RenderOwned = true;
            d.Resolve(this);
        }
        Nome.Projection p = Project(d, m);
        var ps = cfg.PacksAnswer;
        if (ps != null && (ps.Mode() != Nome.Packs.Never || ps.Required())) {
            var next = cfg.Copy();
            next.PacksAnswer = null;
            if (ps.Answer(next, p) > 0) { var again = new Engine(next); using (var scope = again.Scope()) { again.RenderToStage(source, m, output, d.Gens); } return; }
        }
        EmitTo(p, d, output);
    }

    // The bytes path is the writer path into a buffer (BG1a); a refused file answers no bytes.
    private byte[] EmitBytes(Nome.Projection p, Nome.Document d) {
        var b = new System.IO.MemoryStream();
        if (EmitTimed(p, d, b, false) < 0) return System.Array.Empty<byte>();
        return b.ToArray();
    }

    private int EmitTimed(Nome.Projection p, Nome.Document d, System.IO.Stream output, bool strict) {
        var was = Nome.Port.InstallExecutor(Executor);
        var run = Nome.Port.NewRasterRun(raster);
        var wasRaster = Nome.Port.InstallRaster(run);
        try {
            long started = System.Diagnostics.Stopwatch.GetTimestamp();
            int result = EmitFaces(p, d, output, strict);
            Nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks * 100);
            return result;
        } finally {
            Nome.Port.InstallExecutor(was);
            Nome.Port.InstallRaster(wasRaster);
            run?.Close();
        }
    }

    // What an emission writes to (BG1a): the writer while no face has been
    // wanted in this attempt, a held buffer after. A document still waiting on
    // faces may run the stage more than once (R1); a later attempt does not
    // write again what an earlier one wrote, but checks it makes the same bytes
    // there (`emit-incomplete` if not). See the Go host's emitTo.
    private sealed class StreamSink : System.IO.Stream {
        private const ulong Offset = 14695981039346656037UL, Prime = 1099511628211UL;
        private readonly System.IO.Stream to;
        internal long Written; private ulong hash = Offset, vhash; private long before, verify;
        private readonly System.IO.MemoryStream held = new System.IO.MemoryStream();
        private bool diverted;
        internal StreamSink(System.IO.Stream to) { this.to = to; }
        private static ulong Fnv(ulong h, byte[] b, int off, int len) {
            for (int i = 0; i < len; i++) h = unchecked((h ^ b[off + i]) * Prime);
            return h;
        }
        internal void Attempt(long before) { this.before = before; verify = Written; vhash = Offset; held.SetLength(0); diverted = false; }
        public override bool CanRead => false;
        public override bool CanSeek => false;
        public override bool CanWrite => true;
        public override long Length => throw new System.NotSupportedException();
        public override long Position { get => throw new System.NotSupportedException(); set => throw new System.NotSupportedException(); }
        public override void Flush() => to.Flush();
        public override int Read(byte[] buffer, int offset, int count) => throw new System.NotSupportedException();
        public override long Seek(long offset, System.IO.SeekOrigin origin) => throw new System.NotSupportedException();
        public override void SetLength(long value) => throw new System.NotSupportedException();
        public override void Write(byte[] b, int off, int len) {
            if (verify > 0) {
                int k = (int) System.Math.Min(len, verify);
                vhash = Fnv(vhash, b, off, k);
                verify -= k; off += k; len -= k;
                if (verify == 0 && vhash != hash)
                    throw new System.InvalidOperationException("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
                if (len == 0) return;
            }
            if (!diverted && Nome.Port.FaceWants() != before) diverted = true;
            if (diverted) { held.Write(b, off, len); return; }
            to.Write(b, off, len);
            Written += len;
            hash = Fnv(hash, b, off, len);
        }
        internal void Finish(bool ok) {
            if (!ok) return;
            if (verify > 0)
                throw new System.InvalidOperationException("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
            if (held.Length > 0) {
                try { held.WriteTo(to); }
                catch (System.Exception x) { throw new System.InvalidOperationException("sink-failed: the output writer refused the file's bytes after " + Written + " of them: " + x.Message, x); }
                Written += held.Length;
            }
        }
    }

    // Stage 3 into `output`, answering kin's answer; see `StreamSink`.
    private int EmitFaces(Nome.Projection p, Nome.Document d, System.IO.Stream output, bool strict) {
        var sink = new StreamSink(output);
        int answer;
        while (true) {
            long before = Nome.Port.FaceWants();
            sink.Attempt(before);
            answer = EmitStage(p, d, sink);
            if (d.PendingFaces() == 0 || Nome.Port.FaceWants() == before || !d.RefillFaces(before)) break;
        }
        sink.Finish(answer >= 0);
        if (answer < 0 && sink.Written > 0 && strict)
            throw new System.InvalidOperationException("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        return answer;
    }

    private Nome.ISpill OpenSpill() {
        if (spillOpen == null) return Nome.Spill.Memory();
        Nome.ISpill s;
        try { s = spillOpen(); }
        catch (System.Exception x) { throw new System.InvalidOperationException("spill-failed: the spill could not be opened: " + x.Message, x); }
        if (s == null) throw new System.InvalidOperationException("spill-failed: the spill could not be opened: the opener answered null");
        return s;
    }

    private int EmitStage(Nome.Projection p, Nome.Document d, System.IO.Stream sink) {
        Nome.Projection.PaintInputs paint = p.PaintInputsOf(this, d, p.Pages());
        Nome.Port.Cells keys = Nome.Port.NewCells(), output = Nome.Port.NewCells();
        d.RequireResolved();
        byte[][] pictures = d.EmissionPictures(this, keys, p.GeoCells());
        int bgBase = Nome.Emitfile.EfBgBase(keys);
        // D1884: ONE ENTROPY DRAW A RENDER. The windows' file is one file, so
        // its keys and identifier come from the first write window's draw.
        Nome.Port.Cells emitJob;
        if (d.Gens.window != null) {
            if (d.Gens.window.job == null) d.Gens.window.job = WithEntropy(job);
            emitJob = d.Gens.window.job;
        } else emitJob = WithEntropy(job);
        using var spill = OpenSpill();
        var emission = new Nome.Port.Emission(sink, new Nome.SpillAdapter(spill));
        if (d.Gens.window != null) {
            d.Gens.window.heldStore ??= new Nome.Port.HeldStore(spillOpen == null ? null : () => {
                var h = spillOpen();
                return h == null ? null : new Nome.SpillAdapter(h);
            });
            emission.Held = d.Gens.window.heldStore;
        }
        var was = Nome.Port.InstallEmission(emission);
        int answer;
        try {
            answer = d.EmitFile(p, paint, pictures, bgBase, output, emitJob);
        } finally {
            Nome.Port.InstallEmission(was);
        }
        // Anything the port left in `output` (none while an emission is installed).
        if (Nome.Port.CellsLen(output) > 0) {
            byte[] file = new byte[Nome.Port.CellsLen(output)];
            for (int i = 0; i < file.Length; i++) file[i] = (byte) Nome.Port.CellsAt(output, i);
            try { sink.Write(file, 0, file.Length); }
            catch (System.Exception x) { throw new System.InvalidOperationException("sink-failed: the output writer refused the file's bytes: " + x.Message, x); }
        }
        return answer;
    }

    /// <summary>SPEC 8's `render(source, medium) -> bytes`: the whole engine in
    /// one call. A CONVENIENCE AND NOT A FIFTH STAGE. A refusal, a limit breach, a
    /// broken executor or a bug in nome is a <see cref="NomeException"/>, whose
    /// kind and name say which (D1484); the engine is reusable after one.</summary>
    public byte[] Render(string source, Nome.Medium m) => NomeException.Guard(() => { using var scope = Scope(); return RenderStage(source, m, new GenMemo()); });
    // With the render's generator memo (BG3a): the render a Packs answer runs
    // again shares it, so a memoised generator is read once.
    private byte[] RenderStage(string source, Nome.Medium m, GenMemo memo) {
        // A FRAME IS ONE RESIDENT DOCUMENT (VT1): the windowed and unit paths
        // read the source again, which the morph has not touched.
        bool scene = cfg.VtTime != "";
        var buffer = new System.IO.MemoryStream();
        if (!scene && renderWindows(source, m, buffer, false, memo)) return buffer.ToArray();
        // EW2 (D1876): an eager ledger above `eager-window-pages`.
        var windowed = new System.IO.MemoryStream();
        if (!scene && RenderEager(source, m, windowed, false)) return windowed.ToArray();
        // EW5 (D1897, D1970): any other eager document above the threshold
        // that the census admits, a window at a time from one resident DOM.
        // One it refuses is projected from the document it prepared.
        Nome.Document d = null;
        if (!scene && UnitsScreen(source)) {
            var units = new System.IO.MemoryStream();
            var u = RenderUnits(units, false, source, m, 0, false);
            if (u.ok) return units.ToArray();
            d = u.prepared;
        }
        if (d == null) {
            d = ExpandLazily(source, memo);
            d.RenderOwned = true;
            d.Resolve(this);
        }
        Nome.Projection p = Project(d, m);
        // D1462: what the config's `Packs` obtained for this render's
        // warnings, registered on a copy and rendered again; with none, or
        // nothing missing, this is the render it always was.
        var ps = cfg.PacksAnswer;
        if (ps != null && (ps.Mode() != Nome.Packs.Never || ps.Required())) {
            var next = cfg.Copy();
            next.PacksAnswer = null;
            if (ps.Answer(next, p) > 0) { var again = new Engine(next); using (var scope = again.Scope()) { return again.RenderStage(source, m, d.Gens); } }
        }
        return Emit(p, d);
    }

    public Document Expand(string source) => NomeException.Guard(() => { using var scope = Scope(); return ExpandTimed(source); });
    private Document ExpandTimed(string source) => ExpandTimed(source, false, new GenMemo());
    // The lazy render's expansion (BG2b, D1660): Render and RenderTo take the
    // node mark after the fixpoint; Expand is the eager form (SPEC 2.0.4).
    private Document ExpandLazily(string source, GenMemo memo) => NomeException.Guard(() => { using var scope = Scope(); return ExpandTimed(source, true, memo); });
    private Document ExpandTimed(string source, bool lazily, GenMemo memo) { long started=System.Diagnostics.Stopwatch.GetTimestamp(); Document result=ExpandStage(source, lazily, memo);Nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks*100); return result; }
    private Document ExpandStage(string source, bool lazily, GenMemo memo) {
        // THE REGISTRY COMMENT IS PREPENDED TO THE SOURCE rather than spliced into
        // the tree, because a comment is a NODE and building one by hand is DOM
        // surgery the parser already does correctly -- and because the comment then
        // travels with the document, which is the whole reason it is a comment and
        // not a field.
        string withRecord = RegistryComment() + source;
        byte[] b = System.Text.Encoding.UTF8.GetBytes(withRecord);
        // AN HTML DOCUMENT IS THE HTML COMPILER'S DOM, EXPANDED (D1467), with the
        // registry comment parsed in rather than inserted.
        return ExpandBuilt(TreeBuilder.CompileHtml(b), RegistryComment().Length > 0, false, lazily, memo);
    }

    /// <summary>nome's own compiler for a content type (parameters ignored), or
    /// null: <c>text/html</c>, and <c>application/xhtml+xml</c> when the XHTML
    /// compiler is built in (D1467).</summary>
    public static ICompiler CompilerFor(string contentType) {
        string mt = contentType.Split(';', 2)[0].Trim().ToLowerInvariant();
        if (mt == "text/html") return Compilers.Html;
        if (mt == "application/xhtml+xml") return Compilers.Xhtml;
        return null;
    }

    /// <summary>Reads <paramref name="source"/> with <paramref name="compiler"/> under THIS engine's limits and settings (D1499): a compiler runs before any engine call, and nothing is installed on the thread between calls, so <c>entities</c> and the other limits a compile reaches are the config's only through here.</summary>
    public TreeBuilder Compile(ICompiler compiler, byte[] source) => NomeException.Guard(() => { using var scope = Scope(); return compiler.Compile(source); });
    /// <summary>Stage 0 and stage 1 (SPEC 8) on a built tree: what <c>Expand</c>
    /// does once its HTML is parsed. A TreeBuilder is expanded once.</summary>
    public Document ExpandTree(TreeBuilder t) => NomeException.Guard(() => { using var scope = Scope(); return ExpandTreeTimed(t); });
    private Document ExpandTreeTimed(TreeBuilder t) {
        long started = System.Diagnostics.Stopwatch.GetTimestamp();
        t.Finish();
        Document result = ExpandBuilt(t, false, true, false, new GenMemo());
        Nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks * 100);
        return result;
    }

    internal Document ExpandBuilt(TreeBuilder t, bool prepended, bool insert, bool lazily, GenMemo memo) {
        t.Take();
        // THE `time` SETTING (VT1): the document's timeline applied to the
        // parsed tree before stage 0, so the morphed tree is what expands.
        cfg.MorphFor(t);
        var slotOf = Nome.Port.NewCells();
        var d = new Document(t.nodes, t.attrs, t.text, slotOf, t.doc, t.quirks, cfg);
        // A NEW PASS OVER THE RENDER'S GENERATORS (BG3a), from the first.
        memo.At = 0;
        d.Gens = memo;
        string rc = RegistryComment();
        if (insert && rc.Length > 0) {
            byte[] payload = System.Text.Encoding.UTF8.GetBytes(rc.Substring(4, rc.Length - 7));
            int c = Nome.Dombuild.DbComment(t.nodes, t.text, payload);
            Nome.Dom.InsertBefore(t.nodes, t.doc, c, Nome.Dom.FirstChild(t.nodes, t.doc));
            prepended = true;
        }
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REPLACED, which is what the
        // staleness rule stands on.
        d.TakeRecord(prepended);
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
        Nome.Slots.UaShadows(d.Nodes, d.Attrs, d.Text);
        // THE LAZY RENDER'S NODE MARK (BG2b, D1660): every candidate host's
        // shadow tree numbered after every other node, before anything but the
        // expansion record has read a node number.
        if (lazily) {
            d.LazyMark = Nome.Lazy.LzMark(d.Nodes, d.Xr, d.Attrs, d.Text, d.LazyMarks);
            // THE MEMO (BG2b-4a, D1694): each candidate host's tree as the
            // mark left it, in a store of its own.
            Nome.Lazyorder.LzMemoPut(d.Memo, d.Nodes, d.Attrs, d.Text, d.LazyMarks);
        }
        Nome.Slots.Assign(d.SlotOf, d.Nodes, d.Attrs, d.Text);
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
        if (t.quirks) {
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
                     Nome.Cascade.OrAuthor(), 0).Tree = Nome.Selectors.SelEveryTree();
        // AND THE LIST ATTRIBUTES' HINTS (D870), written per document.
        var lh = Nome.Port.NewCells();
        if (Nome.Counters.LhSheet(d.Nodes, d.Attrs, d.Text, lh) > 0) {
            var lhb = new byte[Nome.Port.CellsLen(lh)];
            for (int i = 0; i < lhb.Length; i++) lhb[i] = (byte) Nome.Port.CellsAt(lh, i);
            d.AddSheetAt(lhb, Nome.Cascade.OrAuthor(), 0).Tree = Nome.Selectors.SelEveryTree();
        }
        d.CollectSheets(this);
        d.Cascade(this);
        return d;
    }
}
