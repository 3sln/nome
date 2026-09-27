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
        private Config() { }
    }

    private final Config cfg;

    public Engine(Config cfg) {
        this.cfg = cfg;
    }

    public static Config newConfig() {
        return new Config();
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
        return new Document(nodes, attrs, text, slotOf, root, quirks);
    }
}
