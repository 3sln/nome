package com._3sln.nome;

import java.nio.charset.StandardCharsets;

/**
 * One document's DOM, built a node at a time -- THE DOCUMENT INPUT (D1467).
 * A {@link Compiler} (nome's HTML parser, its XHTML reader, or a parser an
 * embedder brings) produces one; {@link Engine#expandTree} expands it.
 * Nodes are int ids; a node is made detached and attached once with
 * {@link #append}. An XML document compares element and attribute names
 * exactly in selectors and is never in quirks mode; an HTML document folds
 * its HTML elements' names, as a parsed one does. Every check is kin's
 * ({@code nome.dombuild}); this carries strings across.
 */
public final class TreeBuilder {
    public static final String NAMESPACE_HTML = "http://www.w3.org/1999/xhtml";
    public static final String NAMESPACE_SVG = "http://www.w3.org/2000/svg";
    public static final String NAMESPACE_MATHML = "http://www.w3.org/1998/Math/MathML";
    public static final String NAMESPACE_XLINK = "http://www.w3.org/1999/xlink";
    public static final String NAMESPACE_XML = "http://www.w3.org/XML/1998/namespace";
    public static final String NAMESPACE_XMLNS = "http://www.w3.org/2000/xmlns/";

    final Port.Cells nodes;
    final Port.Cells attrs;
    final Port.Cells text;
    int doc;
    /** The HTML the tree was parsed from, for a timeline diagnostic's place (VT1); null for a built tree. */
    byte[] src;
    final boolean xml;
    boolean quirks;
    private boolean used, finished;
    /** The animations a scene's frame cascades with (VT3). */
    AnimRun anim;

    /** A document; {@code xml} makes it an XML document. */
    public TreeBuilder(boolean xml) {
        this.nodes = Port.newCells(); this.attrs = Port.newCells(); this.text = Port.newCells();
        this.xml = xml;
        this.doc = Dombuild.dbDocument(nodes, xml ? 1 : 0);
    }

    /** A finished tree over arenas a scene's walk copied. */
    TreeBuilder(Port.Cells nodes, Port.Cells attrs, Port.Cells text, int doc, boolean quirks) {
        this.nodes = nodes; this.attrs = attrs; this.text = text;
        this.doc = doc; this.quirks = quirks;
        this.xml = false;
        this.finished = true;
    }

    private TreeBuilder(boolean xml, boolean finished) {
        this.nodes = Port.newCells(); this.attrs = Port.newCells(); this.text = Port.newCells();
        this.xml = xml;
        this.finished = finished;
    }

    private static byte[] utf8(String s) { return s.getBytes(StandardCharsets.UTF_8); }

    /** The document node, the parent of the root element. */
    public int document() { return doc; }

    /** Whether this is an XML document. */
    public boolean xml() { return xml; }

    /** A detached element named {@code name} in {@code namespace} (a URI; "" is none). */
    public int element(String namespace, String name) {
        live();
        int el = Dombuild.dbElement(nodes, text, utf8(name),
                                         Dombuild.dbNsElement(utf8(namespace)));
        if (el < 0) throw NomeException.tree("not an element name: \"" + name + "\"");
        return el;
    }

    /** An attribute on element {@code el}; a second of the same name in the same namespace is refused. */
    public void attr(int el, String namespace, String name, String value) {
        live();
        int r = Dombuild.dbAttr(nodes, attrs, text, el, utf8(name),
                                     Dombuild.dbNsAttr(utf8(namespace)), utf8(value));
        if (r == -1) throw NomeException.tree("no attribute \"" + name + "\" on node " + el);
        if (r == -2) throw NomeException.tree("duplicate attribute \"" + name + "\"");
    }

    /** A detached text node. Adjacent text nodes become one. */
    public int text(String data) { live(); return Dombuild.dbText(nodes, text, utf8(data)); }

    /** A detached comment. */
    public int comment(String data) { live(); return Dombuild.dbComment(nodes, text, utf8(data)); }

    /** A detached processing instruction. */
    public int processingInstruction(String target, String data) {
        live();
        int n = Dombuild.dbPi(nodes, text, utf8(target), utf8(data));
        if (n < 0) throw NomeException.tree("not a processing-instruction target: \"" + target + "\"");
        return n;
    }

    /** A detached doctype; an empty identifier is a missing one. */
    public int doctype(String name, String publicId, String systemId) {
        live();
        return Dombuild.dbDoctype(nodes, text, utf8(name), utf8(publicId), utf8(systemId));
    }

    /** Attaches a detached {@code child} as {@code parent}'s last child. */
    public void append(int parent, int child) {
        live();
        if (Dombuild.dbAppend(nodes, parent, child) < 0)
            throw NomeException.tree("cannot append node " + child + " to node " + parent);
    }

    private void live() {
        if (used) throw NomeException.tree("this TreeBuilder has been expanded; build another");
    }

    void finish() {
        if (!finished) {
            finished = true;
            Dombuild.dbFinish(nodes, attrs, text, doc);
        }
    }

    void take() {
        live();
        used = true;
    }

    /** An empty XML tree for a compiler to fill: the arenas without a document node yet. */
    static TreeBuilder forXml() {
        TreeBuilder t = new TreeBuilder(true, true);
        t.doc = 0;
        return t;
    }

    /** nome's HTML parser into a tree: an HTML document, quirks as the parser decides. */
    static TreeBuilder compileHtml(byte[] b) {
        TreeBuilder t = new TreeBuilder(false, true);
        t.src = b;
        // THE PARSER STATE IS KEPT: `nome.tree` decides quirks mode while
        // parsing and writes it into `st-doc-quirks`.
        Port.Cells st = Port.newCells();
        t.doc = Tree.build(b, t.nodes, t.attrs, t.text, Port.newCells(), st,
                                Port.newCells(), Port.newCells());
        t.quirks = Port.cellsAt(st, Tree.stDocQuirks()) == 1;
        return t;
    }
}
