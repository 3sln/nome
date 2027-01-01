namespace Nome;

/// <summary>
/// One document's DOM, built a node at a time -- THE DOCUMENT INPUT (D1467). A
/// <see cref="ICompiler"/> (nome's HTML parser, its XHTML reader, or a parser an
/// embedder brings) produces one; <see cref="Engine.ExpandTree"/> expands it.
/// Nodes are int ids; a node is made detached and attached once with
/// <see cref="Append"/>. An XML document compares element and attribute names
/// exactly in selectors and is never in quirks mode; an HTML document folds its
/// HTML elements' names, as a parsed one does. Every check is kin's
/// (<c>nome.dombuild</c>); this carries strings across.
/// </summary>
public sealed class TreeBuilder {
    public const string NamespaceHtml = "http://www.w3.org/1999/xhtml";
    public const string NamespaceSvg = "http://www.w3.org/2000/svg";
    public const string NamespaceMathMl = "http://www.w3.org/1998/Math/MathML";
    public const string NamespaceXLink = "http://www.w3.org/1999/xlink";
    public const string NamespaceXml = "http://www.w3.org/XML/1998/namespace";
    public const string NamespaceXmlns = "http://www.w3.org/2000/xmlns/";

    internal Nome.Port.Cells nodes = Nome.Port.NewCells();
    internal Nome.Port.Cells attrs = Nome.Port.NewCells();
    internal Nome.Port.Cells text = Nome.Port.NewCells();
    // The HTML the tree was parsed from, for a timeline diagnostic's place
    // (VT1); null for a built tree.
    internal byte[] src;
    internal int doc;
    internal bool quirks;
    private bool used, finished;
    // The animations a scene's frame cascades with (VT3).
    internal AnimRun anim;

    /// <summary>A document; <paramref name="xml"/> makes it an XML document.</summary>
    public TreeBuilder(bool xml) {
        Xml = xml;
        doc = Nome.Dombuild.DbDocument(nodes, xml ? 1 : 0);
    }

    private TreeBuilder(bool xml, bool finished) {
        Xml = xml;
        this.finished = finished;
    }

    private static byte[] Utf8(string s) => System.Text.Encoding.UTF8.GetBytes(s);

    /// <summary>The document node, the parent of the root element.</summary>
    public int Document => doc;

    /// <summary>Whether this is an XML document.</summary>
    public bool Xml { get; }

    /// <summary>A detached element named <paramref name="name"/> in <paramref name="ns"/> (a URI; "" is none).</summary>
    public int Element(string ns, string name) {
        Live();
        int el = Nome.Dombuild.DbElement(nodes, text, Utf8(name), Nome.Dombuild.DbNsElement(Utf8(ns)));
        if (el < 0) throw NomeException.Tree("not an element name: \"" + name + "\"");
        return el;
    }

    /// <summary>An attribute on element <paramref name="el"/>; a second of the same name in the same namespace is refused.</summary>
    public void Attr(int el, string ns, string name, string value) {
        Live();
        int r = Nome.Dombuild.DbAttr(nodes, attrs, text, el, Utf8(name), Nome.Dombuild.DbNsAttr(Utf8(ns)), Utf8(value));
        if (r == -1) throw NomeException.Tree("no attribute \"" + name + "\" on node " + el);
        if (r == -2) throw NomeException.Tree("duplicate attribute \"" + name + "\"");
    }

    /// <summary>A detached text node. Adjacent text nodes become one.</summary>
    public int Text(string data) { Live(); return Nome.Dombuild.DbText(nodes, text, Utf8(data)); }

    /// <summary>A detached comment.</summary>
    public int Comment(string data) { Live(); return Nome.Dombuild.DbComment(nodes, text, Utf8(data)); }

    /// <summary>A detached processing instruction.</summary>
    public int ProcessingInstruction(string target, string data) {
        Live();
        int n = Nome.Dombuild.DbPi(nodes, text, Utf8(target), Utf8(data));
        if (n < 0) throw NomeException.Tree("not a processing-instruction target: \"" + target + "\"");
        return n;
    }

    /// <summary>A detached doctype; an empty identifier is a missing one.</summary>
    public int Doctype(string name, string publicId, string systemId) {
        Live();
        return Nome.Dombuild.DbDoctype(nodes, text, Utf8(name), Utf8(publicId), Utf8(systemId));
    }

    /// <summary>Attaches a detached <paramref name="child"/> as <paramref name="parent"/>'s last child.</summary>
    public void Append(int parent, int child) {
        Live();
        if (Nome.Dombuild.DbAppend(nodes, parent, child) < 0)
            throw NomeException.Tree("cannot append node " + child + " to node " + parent);
    }

    private void Live() {
        if (used) throw NomeException.Tree("this TreeBuilder has been expanded; build another");
    }

    internal void Finish() {
        if (!finished) {
            finished = true;
            Nome.Dombuild.DbFinish(nodes, attrs, text, doc);
        }
    }

    internal void Take() {
        Live();
        used = true;
    }

    /// <summary>An empty XML tree for a compiler to fill.</summary>
    internal static TreeBuilder ForXml() {
        var t = new TreeBuilder(true, true);
        t.doc = 0;
        return t;
    }

    /// <summary>nome's HTML parser into a tree: an HTML document, quirks as the parser decides.</summary>
    internal static TreeBuilder CompileHtml(byte[] b) {
        var t = new TreeBuilder(false, true);
        var st = Nome.Port.NewCells();
        t.doc = Nome.Tree.Build(b, t.nodes, t.attrs, t.text, Nome.Port.NewCells(), st,
                                Nome.Port.NewCells(), Nome.Port.NewCells());
        t.quirks = Nome.Port.CellsAt(st, Nome.Tree.StDocQuirks()) == 1;
        t.src = b;
        return t;
    }

    /// <summary>A finished HTML tree over arenas a scene keeps (VT1).</summary>
    internal static TreeBuilder Over(Nome.Port.Cells nodes, Nome.Port.Cells attrs, Nome.Port.Cells text, int doc, bool quirks) {
        var t = new TreeBuilder(false, true);
        t.nodes = nodes;
        t.attrs = attrs;
        t.text = text;
        t.doc = doc;
        t.quirks = quirks;
        return t;
    }
}

/// <summary>A front end (D1467): a document's bytes, in the format it reads, into a
/// built DOM for <see cref="Engine.ExpandTree"/>. A third-party parser implements
/// it, or simply builds a <see cref="TreeBuilder"/>; nothing needs registering.</summary>
public interface ICompiler {
    TreeBuilder Compile(byte[] source);
}

/// <summary>nome's own compilers.</summary>
public static class Compilers {
    private sealed class HtmlCompiler : ICompiler {
        public TreeBuilder Compile(byte[] source) => NomeException.Guard(() => TreeBuilder.CompileHtml(source));
    }

    /// <summary>nome's WHATWG HTML parser. It never fails: HTML has no fatal errors.</summary>
    public static readonly ICompiler Html = new HtmlCompiler();

    /// <summary>nome's XHTML compiler (D1468), or null in a build with
    /// <c>NOME_NOXHTML</c> defined, which leaves <c>XhtmlCompiler.cs</c> empty.</summary>
#if NOME_NOXHTML
    internal static ICompiler Xhtml => null;
#else
    internal static ICompiler Xhtml => new XhtmlCompiler();
#endif
}
