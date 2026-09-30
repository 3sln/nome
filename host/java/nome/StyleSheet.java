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

    public final nome.Port.Cells rules;
    public final nome.Port.Cells decls;
    public final nome.Port.Cells sels;
    public final nome.Port.Cells toks;
    /// Which layer row each top-level rule belongs to -- `nome.layers`' answer.
    public final nome.Port.Cells owner;
    /// Whether each rule's conditions hold -- `nome.conds`' mark, which is a
    /// MARK and not a prune because the medium is not a property of a sheet
    /// (D216).
    public final nome.Port.Cells applies;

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

    // --- what the RESOLVE PHASE needs (P7.1 slice 3) -----------------------
    //
    // A PLACEHOLDER IS STILL A SHEET, and that is what keeps the cascade's
    // order right: a `<link>` before a `<style>` has to come first, and the
    // only way to know where it goes is to put it there while walking the
    // document. An unfetched one contributes nothing -- its arenas are empty --
    // which is also the right answer when the fetch fails.

    /// The reference a `<link rel=stylesheet>` or an `@import` named, and ""
    /// for a sheet whose bytes the document already had.
    public String href = "";
    /// Whether the resolve phase has filled it. A sheet built from bytes the
    /// document already had is loaded the moment it exists.
    public boolean loaded = false;
    /// Whether this sheet's own `@import`s have been spliced in.
    public boolean scanned = false;
    /// The media query list an `@import` carried, and "" for none. A sheet
    /// whose list does not match contributes nothing -- but it is still parsed
    /// and still in the list, because the medium is not a property of a sheet
    /// (D216).
    public String media = "";
    /// What `href` resolves against, which is the sheet that NAMED it.
    public String base = "";
    /// This sheet's own resolved URL, which is what a reference written INSIDE
    /// it resolves against. `css/a.css` naming `b.css` is the case that needs
    /// both: the import's href resolves against `css/a.css` and a `url()` in
    /// the fetched `css/b.css` against `css/b.css`.
    public String url = "";
    /// The resolved URLs of the sheets this one was imported THROUGH, itself
    /// last. CSS ignores an `@import` that names a sheet already in that chain,
    /// which is what stops `a.css` importing itself.
    public final java.util.List<String> chain = new java.util.ArrayList<>();

    /// The shadow root the sheet was written in, or -1 for the document
    /// (D859): `sel-reach` asks it, and `:host` needs it at all.
    public int tree = -1;

    StyleSheet(byte[] src, int origin, int ctx, boolean inline) {
        this.src = src;
        this.origin = origin;
        this.ctx = ctx;
        this.inline = inline;
        this.rules = nome.Port.newCells();
        this.decls = nome.Port.newCells();
        this.sels = nome.Port.newCells();
        this.toks = nome.Port.newCells();
        this.owner = nome.Port.newCells();
        this.applies = nome.Port.newCells();
    }

    /// THE SAME ARENAS AND NOT A COPY (P7.1 slice 3), which is SPEC §5.3 rule
    /// 7 surviving the sheet walk: two `<link>`s to one URL are two POSITIONS
    /// in the cascade over ONE parsed sheet, and caching only the bytes would
    /// make that two parses producing two identical arenas. What differs is the
    /// CHAIN -- the same sheet reached two ways has two sets of ancestors -- so
    /// that is the one thing this does not share.
    StyleSheet(nome.StyleSheet other) {
        this.src = other.src;
        this.origin = other.origin;
        this.ctx = other.ctx;
        this.tree = other.tree;
        this.inline = other.inline;
        this.rules = other.rules;
        this.decls = other.decls;
        this.sels = other.sels;
        this.toks = other.toks;
        this.owner = other.owner;
        this.applies = other.applies;
        this.at = other.at;
        // AND THE LAYER IS THE SHEET'S OWN AND NOT THE PLACEHOLDER'S, which is
        // the Go half's answer too: the layer was declared by whoever IMPORTED
        // this sheet first, and a second reference to the same bytes is a
        // second position rather than a second declaration.
        this.layer = other.layer;
        this.href = other.href;
        this.media = other.media;
        this.base = other.base;
        this.loaded = other.loaded;
    }
}
