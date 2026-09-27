package nome;

/// One stylesheet, with the arenas that hold it -- `host/go/nome`'s `Sheet`.
///
/// THEY TRAVEL TOGETHER because a declaration is a token RANGE into the source:
/// without the bytes every one of them is an offset into nothing.
///
/// AND IT IS `StyleSheet` AND NOT `Sheet` because `nome.Sheet` IS ALREADY A
/// CLASS HERE -- the generated `nome.sheet` module, whose `build` this hands a
/// sheet's arenas to. Go has two namespaces for the two things and Java has
/// one, so the host's half takes the longer name; the name is not part of the
/// embedder API either way, since every method an embedder calls is on
/// `Document` or `Engine`.
public final class StyleSheet {
    /// The bytes, which GROW ONCE: `buildSheet` appends `nome.shorthand`'s
    /// lexicon when the blob does not carry it, so a shorthand's longhands can
    /// name text the sheet never wrote.
    public byte[] src;

    public final nome.Port.Cells rules = nome.Port.newCells();
    public final nome.Port.Cells decls = nome.Port.newCells();
    public final nome.Port.Cells sels = nome.Port.newCells();
    public final nome.Port.Cells toks = nome.Port.newCells();
    /// Which layer row each top-level rule belongs to -- `nome.layers`' answer.
    public final nome.Port.Cells owner = nome.Port.newCells();
    /// Whether each rule's conditions hold -- `nome.conds`' mark, which is a
    /// MARK and not a prune because the medium is not a property of a sheet
    /// (D216).
    public final nome.Port.Cells applies = nome.Port.newCells();

    /// The cascade origin: 0 user-agent, 1 user, 2 author.
    public final int origin;
    /// The encapsulation context -- a `<style>` inside a shadow tree is at its
    /// own depth, which is the one thing that makes a shadow sheet a shadow
    /// sheet.
    public final int ctx;

    /// Whether this is a `style` ATTRIBUTE rather than a stylesheet. It never
    /// appears in a document's sheet list and is never answered as one.
    public final boolean inline;
    /// The rule `build-style` synthesized for an attribute's declaration list,
    /// which is what `cc-inline` is given.
    public int at = -1;
    /// The layer row every top-level rule of this sheet belongs to, and -1 for
    /// a sheet that is nobody's import.
    public int layer = -1;

    StyleSheet(byte[] src, int origin, int ctx, boolean inline) {
        this.src = src;
        this.origin = origin;
        this.ctx = ctx;
        this.inline = inline;
    }
}
