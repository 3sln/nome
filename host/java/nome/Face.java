package com._3sln.nome;

/// One `@font-face` the resolve phase filled -- `host/go/nome`'s `Face`.
///
/// A DATA HOLDER AND NOT A PHASE. The resolve phase that fills it is P7.1's
/// slice 3; this class arrives with slice 4, because a bundle READER has to
/// restore a face a bundle carries whether or not this host could have fetched
/// one. A format reader that refused what it cannot produce would refuse a
/// document Go wrote.
public final class Face {
    /// The `font-family` descriptor as written, and "" when the rule named none
    /// -- which is a face nothing can match, and is kept so that a caller can
    /// say so.
    public String family = "";
    /// The font, unwrapped from whatever container it arrived in.
    public byte[] sfnt = new byte[0];
    /// "sfnt" or "woff" -- WHICH CONTAINER IT CAME IN, not what it is now,
    /// because what it is now is always an sfnt. "" is bytes that were fetched
    /// and are not a font this build reads.
    public String kind = "";
    /// The `head` table's units per em, which is the font's own scale: nothing
    /// about a font means anything in pixels until it is divided by this.
    public int unitsPerEm;
    /// The rule's `font-family`, `font-weight`, `font-style` and
    /// `font-stretch` joined by semicolons -- what `fp-describe` reads to match
    /// an element to this face (D898).
    public String descr = "";
    /// Where a PENDING face's bytes are (R1, D1286): a bundled face no used
    /// `font-family` list reached keeps its place with no bytes until layout
    /// asks for it. See the Go host's `fillFaces`.
    String url = "";
    boolean pending;
}
