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

    public Engine(Config cfg) {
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

    // Parses a document. SPEC §2.0's stage 0 ends with an artefact that is
    // ordinary HTML text, and this is the half of it that turns text into a tree
    // -- the expansion loop itself is a later slice.
    public Document Expand(string source) {
        byte[] b = System.Text.Encoding.UTF8.GetBytes(source);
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
        // THE SLOTS ARE ASSIGNED BEFORE THE CASCADE, because `cc-collect` is
        // given the assignment: `::slotted` and every selector that crosses a
        // shadow boundary reads it, and an unassigned arena makes each of them
        // match nothing.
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
        d.AddSheetAt(System.Text.Encoding.UTF8.GetBytes(HintsSheet()),
                     nome.Cascade.OrAuthor(), 0);
        d.CollectSheets(this);
        d.Cascade(this);
        return d;
    }
}
