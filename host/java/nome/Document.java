package nome;

/// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
/// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
/// nothing and reads nothing.
///
/// THIS IS P7.1's FIRST SLICE AND IT SAYS SO. SPEC §8.1 lists what a Document
/// answers and the Go half answers all of it; what is here is THE TREE, AS AN
/// EMBEDDER SEES IT -- the first group in that list -- and nothing else. The
/// rest arrives with the cascade, the resolve phase and the bundle.
///
/// AND WHAT IS ABSENT IS ABSENT RATHER THAN EMPTY, which is the one design
/// decision in a translation. SPEC §8.1 says `a name nothing declared answers
/// the empty string`, so a `value` method that always answered `""` would be
/// indistinguishable from a working one on a document with no stylesheets --
/// it would claim the cascade had run and found nothing. `bb embedders` lists
/// which of SPEC §8.1's names this class has, and requires that list to grow
/// and never shrink; a method that lies would make the list meaningless.
public final class Document {
    /// The arenas, public because every accessor here is a convenience over
    /// them and an embedder with a box tree to build needs the arenas
    /// themselves. The Go half exposes the same four.
    public final nome.Port.Cells nodes;
    public final nome.Port.Cells attrs;
    public final nome.Port.Cells text;
    public final nome.Port.Cells slotOf;
    public final int root;

    private final boolean quirks;

    Document(nome.Port.Cells nodes, nome.Port.Cells attrs,
             nome.Port.Cells text, nome.Port.Cells slotOf, int root,
             boolean quirks) {
        this.nodes = nodes;
        this.attrs = attrs;
        this.text = text;
        this.slotOf = slotOf;
        this.root = root;
        this.quirks = quirks;
    }

    /// A run of the text arena, as text. Every accessor below is this plus an
    /// index, which is the whole reason they exist: an arena index is not a
    /// usable answer on its own.
    private String textAt(int at, int span) {
        StringBuilder sb = new StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.appendCodePoint(nome.Port.cellsAt(text, i));
        }
        return sb.toString();
    }

    /// The root ELEMENT -- `<html>` -- as distinct from the document node,
    /// which is what `root` is. A box tree starts here, because a document
    /// node is not an element and has no `display`.
    public int documentElement() {
        for (int c = nome.Dom.firstChild(nodes, root); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind())
                    == nome.Dom.nkElement()) {
                return c;
            }
        }
        return root;
    }

    /// Every element in the document, shadow trees included, in document
    /// order -- which is the order a cascade walks them in.
    public java.util.List<Integer> elements() {
        java.util.List<Integer> out = new java.util.ArrayList<>();
        walkElements(root, out);
        return out;
    }

    private void walkElements(int n, java.util.List<Integer> out) {
        if (nome.Dom.nodeAt(nodes, n, nome.Dom.nfKind())
                == nome.Dom.nkElement()) {
            out.add(n);
        }
        int sh = nome.Dom.nodeAt(nodes, n, nome.Dom.nfShadow());
        if (sh >= 0) {
            for (int c = nome.Dom.firstChild(nodes, sh); c >= 0;
                 c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
                walkElements(c, out);
            }
        }
        for (int c = nome.Dom.firstChild(nodes, n); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            walkElements(c, out);
        }
    }

    /// An element's name, lowercased as the parser interned it.
    public String tagName(int el) {
        return textAt(nome.Dom.nodeAt(nodes, el, nome.Dom.nfStart()),
                      nome.Dom.nodeAt(nodes, el, nome.Dom.nfSpan()));
    }

    /// An attribute of an element, or "".
    public String attr(int el, String name) {
        for (int a = nome.Dom.nodeAt(nodes, el, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
            String have = textAt(nome.Dom.attrAt(attrs, a, nome.Dom.afName()),
                                 nome.Dom.attrAt(attrs, a,
                                                 nome.Dom.afNameSpan()));
            if (have.equals(name)) {
                return textAt(nome.Dom.attrAt(attrs, a, nome.Dom.afValue()),
                              nome.Dom.attrAt(attrs, a,
                                              nome.Dom.afValueSpan()));
            }
        }
        return "";
    }

    /// The text of an element's light children, flattened.
    public String childText(int el) {
        return textUnder(el);
    }

    /// The text of an element's shadow root, flattened, or "" for an element
    /// with no shadow root.
    public String shadowText(int el) {
        int sh = nome.Dom.nodeAt(nodes, el, nome.Dom.nfShadow());
        if (sh < 0) return "";
        return textUnder(sh);
    }

    /// A node's own text, for a text node. Exposed because a box tree's leaves
    /// are text nodes and an arena index is not a usable answer.
    public String childTextOf(int n) {
        return textAt(nome.Dom.nodeAt(nodes, n, nome.Dom.nfStart()),
                      nome.Dom.nodeAt(nodes, n, nome.Dom.nfSpan()));
    }

    private String textUnder(int n) {
        StringBuilder sb = new StringBuilder();
        for (int c = nome.Dom.firstChild(nodes, n); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            textInto(c, sb);
        }
        return sb.toString();
    }

    private void textInto(int x, StringBuilder sb) {
        if (nome.Dom.nodeAt(nodes, x, nome.Dom.nfKind())
                == nome.Dom.nkText()) {
            sb.append(textAt(nome.Dom.nodeAt(nodes, x, nome.Dom.nfStart()),
                             nome.Dom.nodeAt(nodes, x, nome.Dom.nfSpan())));
        }
        for (int c = nome.Dom.firstChild(nodes, x); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            textInto(c, sb);
        }
    }

    /// Whether the parser put the document in quirks mode. KEPT FROM THE
    /// PARSER STATE and not re-derived: `nome.tree` decides it while parsing
    /// and writes it into `st-doc-quirks`, and a host that handed `build` a
    /// fresh state arena and dropped it would have nothing to ask.
    public boolean quirks() {
        return quirks;
    }

    /// What the document records about the registry it was expanded under, or
    /// "" for one that records nothing -- SPEC §2.0.1's staleness rule from
    /// the embedder's side.
    public String registryComment() {
        int rc = nome.Annot.firstRegistry(nodes, text, root);
        if (rc < 0) return "";
        return textAt(nome.Annot.commentAt(nodes, rc),
                      nome.Annot.commentLen(nodes, rc));
    }
}
