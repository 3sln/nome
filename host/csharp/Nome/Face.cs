// One `@font-face` the resolve phase filled -- `host/go/nome`'s `Face`.
//
// A DATA HOLDER AND NOT A PHASE. It is the resolve phase that fills it; a bundle
// READER also has to restore a face a bundle carries whether or not this host
// could have fetched one, which is why the holder and the phase are separable.

namespace nome;

public sealed class Face {
    // The `font-family` descriptor as written, and "" when the rule named none
    // -- which is a face nothing can match, and is kept so that a caller can say
    // so.
    public string Family = "";
    // The font, unwrapped from whatever container it arrived in.
    public byte[] Sfnt = new byte[0];
    // "sfnt" or "woff" -- WHICH CONTAINER IT CAME IN, not what it is now,
    // because what it is now is always an sfnt. "" is bytes that were fetched
    // and are not a font this build reads.
    public string Kind = "";
    // The `head` table's units per em, which is the font's own scale: nothing
    // about a font means anything in pixels until it is divided by this.
    public int UnitsPerEm;
    // The rule's `font-family`, `font-weight`, `font-style` and `font-stretch`
    // joined by semicolons -- what `fp-describe` reads to match an element to
    // this face (D898).
    public string Descr = "";
}
