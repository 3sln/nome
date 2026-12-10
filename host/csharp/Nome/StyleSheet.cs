// One stylesheet, with the arenas that hold it -- `host/go/nome`'s `Sheet`.
//
// THEY TRAVEL TOGETHER because a declaration is a token RANGE into the source:
// without the bytes every one of them is an offset into nothing.
//
// AND IT IS `StyleSheet` AND NOT `Sheet` because `Nome.Sheet` IS ALREADY A CLASS
// HERE -- the generated `nome.sheet` module, whose `Build` this hands a sheet's
// arenas to. Go has two namespaces for the two things and C# has one, so the
// host's half takes the longer name, exactly as the Java half does; the name is
// not part of the embedder API either way, since every method an embedder calls
// is on `Document` or `Engine`.

namespace Nome;

public sealed class StyleSheet {
    // The bytes, which GROW ONCE: `BuildSheet` appends `nome.shorthand`'s
    // lexicon when the blob does not carry it, so a shorthand's longhands can
    // name text the sheet never wrote.
    public byte[] Src;

    internal readonly Nome.Port.Cells Rules;
    internal readonly Nome.Port.Cells Decls;
    internal readonly Nome.Port.Cells Sels;
    internal readonly Nome.Port.Cells Toks;
    // Which layer row each top-level rule belongs to -- `nome.layers`' answer.
    internal readonly Nome.Port.Cells Owner;
    // Whether each rule's conditions hold -- `nome.conds`' MARK and not a
    // prune, because the medium is not a property of a sheet (D216).
    internal readonly Nome.Port.Cells Applies;

    // The cascade origin: 0 user-agent, 1 user, 2 author.
    public readonly int Origin;
    // The encapsulation context -- a `<style>` inside a shadow tree is at its
    // own depth, which is the one thing that makes a shadow sheet a shadow
    // sheet.
    public readonly int Ctx;

    // Whether this is a `style` ATTRIBUTE rather than a stylesheet. It never
    // appears in a document's sheet list and is never answered as one.
    public readonly bool Inline;
    // The rule `build-style` synthesized for an attribute's declaration list,
    // which is what `cc-inline` is given.
    public int At = -1;
    // The layer row every top-level rule of this sheet belongs to, and -1 for a
    // sheet that is nobody's import.
    public int Layer = -1;

    // --- what the RESOLVE PHASE needs (P7.2 slice 3) ------------------------
    //
    // A PLACEHOLDER IS STILL A SHEET, and that is what keeps the cascade's order
    // right: a `<link>` before a `<style>` has to come first, and the only way to
    // know where it goes is to put it there while walking the document. An
    // unfetched one contributes nothing -- its arenas are empty -- which is also
    // the right answer when the fetch fails.
    public string Href = "";
    public bool Loaded = false;
    public bool Scanned = false;
    public string Media = "";
    public string Base = "";
    public string Url = "";
    public readonly System.Collections.Generic.List<string> Chain =
        new System.Collections.Generic.List<string>();

    /// The shadow root the sheet was written in, or -1 for the document
    /// (D859): `sel-reach` asks it, and `:host` needs it at all.
    public int Tree = -1;

    internal StyleSheet(byte[] src, int origin, int ctx, bool inline) {
        Src = src;
        Origin = origin;
        Ctx = ctx;
        Inline = inline;
        Rules = Nome.Port.NewCells();
        Decls = Nome.Port.NewCells();
        Sels = Nome.Port.NewCells();
        Toks = Nome.Port.NewCells();
        Owner = Nome.Port.NewCells();
        Applies = Nome.Port.NewCells();
    }

    // THE SAME ARENAS AND NOT A COPY (slice 3), which is SPEC §5.3 rule 7
    // surviving the sheet walk: two `<link>`s to one URL are two POSITIONS in
    // the cascade over ONE parsed sheet, and caching only the bytes would make
    // that two parses producing two identical arenas. What differs is the CHAIN
    // -- the same sheet reached two ways has two sets of ancestors -- so that is
    // the one thing this does not share.
    internal StyleSheet(Nome.StyleSheet other) {
        Src = other.Src;
        Origin = other.Origin;
        Ctx = other.Ctx;
        Tree = other.Tree;
        Inline = other.Inline;
        Rules = other.Rules;
        Decls = other.Decls;
        Sels = other.Sels;
        Toks = other.Toks;
        Owner = other.Owner;
        Applies = other.Applies;
        At = other.At;
        // AND THE LAYER IS THE SHEET'S OWN AND NOT THE PLACEHOLDER'S: the layer
        // was declared by whoever IMPORTED this sheet first, and a second
        // reference to the same bytes is a second position rather than a second
        // declaration.
        Layer = other.Layer;
        Href = other.Href;
        Media = other.Media;
        Base = other.Base;
        Loaded = other.Loaded;
    }
}
