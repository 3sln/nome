package nome;

/// What an expander may ask about the element it is expanding.
///
/// A NARROW WINDOW ON THE DOCUMENT BY DESIGN: an expander that could reach
/// anything could depend on anything, and SPEC §7 needs expansion to be a pure
/// function of what it was given.
///
/// WHAT IS NOT HERE YET IS ABSENT AND NOT STUBBED, which is this host layer's
/// rule (`host/java-deferred.txt`): `expand` -- the forced expansion of another
/// element, with SPEC §2.0.2's four outcomes and its cycle refusal --
/// `acquire`, `release` and `resource` are the slices after this one. An
/// expander that cannot ask for them cannot be surprised by an answer that is
/// always the same.
public final class Context {
    private final nome.Document doc;
    private final int el;

    Context(nome.Document doc, int el) {
        this.doc = doc;
        this.el = el;
    }

    /// The document being expanded. Exposed because the queries that name nodes
    /// are the document's, and an expander has no other way to find one.
    public nome.Document document() {
        return doc;
    }

    /// The element being expanded.
    public int element() {
        return el;
    }

    /// Its tag name, which is what the registry matched.
    public String tagName() {
        return doc.tagName(el);
    }

    /// One of its attributes, or "" -- which is what an expander reads its
    /// parameters from.
    public String attr(String name) {
        return doc.attr(el, name);
    }

    /// Whether the element is STILL IN THE TREE, which is a question and not a
    /// courtesy: another expansion may have replaced the subtree this one is
    /// inside, and SPEC §2.0.2 says anything computed after that is discarded.
    /// An answer from a dead expander is dropped rather than applied.
    public boolean live() {
        return doc.isLive(el);
    }
}
