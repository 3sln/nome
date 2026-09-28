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

        internal Config() { }
    }

    private readonly Config cfg;

    public Engine(Config cfg) {
        this.cfg = cfg;
    }

    // A config with the defaults. IT DOES NOT CARRY THE USER-AGENT SHEET YET,
    // and that is an absence rather than a choice: the sheets are the stylesheet
    // walk's, which is the next slice -- `NewConfig` in the other three hosts
    // returns one holding HTML's rendering section, and this one will when there
    // is a walk to put it in. Listed in `host/csharp-deferred.txt`.
    public static Config NewConfig() {
        var c = new Config();
        c.ViewportWidth = 800 * 64;
        c.ViewportHeight = 600 * 64;
        c.RootFontSize = 16 * 64;
        c.DevicePixelRatio = nome.Srcset.SsOne();
        return c;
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
        return new Document(nodes, attrs, text, slotOf, root, quirks);
    }
}
