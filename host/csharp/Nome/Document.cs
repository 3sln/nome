// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
// nothing and reads nothing.
//
// THIS IS P7.2's FIRST SLICE AND IT SAYS SO. SPEC §8.1 lists what a Document
// answers; the Go half answers all of it and the Java half caught up over six
// slices (D789). What is here is THE TREE, AS AN EMBEDDER SEES IT -- the first
// group in that list -- and nothing else.
//
// AND WHAT IS ABSENT IS ABSENT RATHER THAN EMPTY, which is the one design
// decision in a translation and the reason `host/csharp-deferred.txt` exists.
// SPEC §8.1 says `a name nothing declared answers the empty string`, so a
// `Value` that always answered `""` would be indistinguishable from a working
// one on a document with no stylesheets -- it would claim the cascade had run
// and found nothing. `bb embedders` requires that list to get shorter and never
// longer without a sentence.
//
// AND IT IS THE JAVA HALF'S ORDER AND ITS SENTENCES, not a second design: two
// hosts that decide anything differently are two answers to a question SPEC §7
// says has one. Where a sentence is already written in `host/java/nome`, this
// carries the short form and leaves the argument there.

namespace nome;

public sealed class Document {
    // The arenas, public because every accessor here is a convenience over them
    // and an embedder with a box tree to build needs the arenas themselves. The
    // other three hosts expose the same four.
    public readonly nome.Port.Cells Nodes;
    public readonly nome.Port.Cells Attrs;
    public readonly nome.Port.Cells Text;
    public readonly nome.Port.Cells SlotOf;
    public readonly int Root;

    private readonly bool quirks;

    internal Document(nome.Port.Cells nodes, nome.Port.Cells attrs,
                      nome.Port.Cells text, nome.Port.Cells slotOf, int root,
                      bool quirks) {
        Nodes = nodes;
        Attrs = attrs;
        Text = text;
        SlotOf = slotOf;
        Root = root;
        this.quirks = quirks;
    }

    // A run of the text arena, as text. Every accessor below is this plus an
    // index, which is the whole reason they exist: an arena index is not a
    // usable answer on its own.
    private string TextAt(int at, int span) {
        var sb = new System.Text.StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(Text, i)));
        }
        return sb.ToString();
    }

    // The root ELEMENT -- `<html>` -- as distinct from the document node, which
    // is what `Root` is. A box tree starts here, because a document node is not
    // an element and has no `display`.
    public int DocumentElement() {
        for (int c = nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(Nodes, c, nome.Dom.NfKind())
                    == nome.Dom.NkElement()) {
                return c;
            }
        }
        return Root;
    }

    // Every element in the document, shadow trees included, in document order --
    // which is the order a cascade walks them in.
    public System.Collections.Generic.List<int> Elements() {
        var outp = new System.Collections.Generic.List<int>();
        WalkElements(Root, outp);
        return outp;
    }

    private void WalkElements(int n,
                              System.Collections.Generic.List<int> outp) {
        if (nome.Dom.NodeAt(Nodes, n, nome.Dom.NfKind())
                == nome.Dom.NkElement()) {
            outp.Add(n);
        }
        // THE SHADOW ROOT'S CHILDREN AND NOT THE ROOT, which is the other
        // three hosts' spelling and is EQUIVALENT to walking the root itself --
        // a mutation says so. A shadow root is not an element, so walking it
        // would add nothing, and it has no shadow root of its own, so the walk
        // would reach the same children by the same loop one level down. The
        // explicit loop stays because four hosts spelling one walk four ways is
        // how a difference hides.
        int sh = nome.Dom.NodeAt(Nodes, n, nome.Dom.NfShadow());
        if (sh >= 0) {
            for (int c = nome.Dom.FirstChild(Nodes, sh); c >= 0;
                 c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
                WalkElements(c, outp);
            }
        }
        for (int c = nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            WalkElements(c, outp);
        }
    }

    // An element's name, lowercased as the parser interned it.
    public string TagName(int el) {
        return TextAt(nome.Dom.NodeAt(Nodes, el, nome.Dom.NfStart()),
                      nome.Dom.NodeAt(Nodes, el, nome.Dom.NfSpan()));
    }

    // An attribute of an element, or "".
    public string Attr(int el, string name) {
        for (int a = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfAttrs()); a >= 0;
             a = nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNext())) {
            string have = TextAt(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfName()),
                                 nome.Dom.AttrAt(Attrs, a,
                                                 nome.Dom.AfNameSpan()));
            if (have == name) {
                return TextAt(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfValue()),
                              nome.Dom.AttrAt(Attrs, a,
                                              nome.Dom.AfValueSpan()));
            }
        }
        return "";
    }

    // The text of an element's light children, flattened.
    public string ChildText(int el) {
        return TextUnder(el);
    }

    // The text of an element's shadow root, flattened, or "" for an element with
    // no shadow root.
    public string ShadowText(int el) {
        int sh = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfShadow());
        if (sh < 0) {
            return "";
        }
        return TextUnder(sh);
    }

    // A node's own text, for a text node. Exposed because a box tree's leaves
    // are text nodes and an arena index is not a usable answer.
    public string ChildTextOf(int n) {
        return TextAt(nome.Dom.NodeAt(Nodes, n, nome.Dom.NfStart()),
                      nome.Dom.NodeAt(Nodes, n, nome.Dom.NfSpan()));
    }

    private string TextUnder(int n) {
        var sb = new System.Text.StringBuilder();
        for (int c = nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
        return sb.ToString();
    }

    private void TextInto(int x, System.Text.StringBuilder sb) {
        if (nome.Dom.NodeAt(Nodes, x, nome.Dom.NfKind())
                == nome.Dom.NkText()) {
            sb.Append(TextAt(nome.Dom.NodeAt(Nodes, x, nome.Dom.NfStart()),
                             nome.Dom.NodeAt(Nodes, x, nome.Dom.NfSpan())));
        }
        for (int c = nome.Dom.FirstChild(Nodes, x); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
    }

    // Whether the parser put the document in quirks mode. KEPT FROM THE PARSER
    // STATE and not re-derived: `nome.tree` decides it while parsing and writes
    // it into `st-doc-quirks`, and a host that handed `build` a fresh state arena
    // and dropped it would have nothing to ask.
    public bool Quirks() {
        return quirks;
    }

    // The `nome:registry` comment the document carries, without its markers, or
    // "" -- which is what SPEC §2.0.1 says a document expanded by nome records.
    public string RegistryComment() {
        int rc = nome.Annot.FirstRegistry(Nodes, Text, Root);
        if (rc < 0) {
            return "";
        }
        return TextAt(nome.Annot.CommentAt(Nodes, rc),
                      nome.Annot.CommentLen(Nodes, rc));
    }
}
