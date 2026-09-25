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
