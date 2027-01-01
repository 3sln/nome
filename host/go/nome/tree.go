package nome

import (
	"errors"
	"strconv"

	"nome/dombuild"
	"nome/port"
	"nome/tree"
)

// THE BUILT DOM IS THE DOCUMENT INPUT (D1467). A front end -- a Compiler --
// turns a document's bytes into a TreeBuilder's tree, and the engine expands
// the tree: parse -> DOM -> engine. nome's HTML parser is one Compiler, its
// XHTML reader another (D1468, optional at build time), and a parser an
// embedder brings is a third: it builds the same tree through the same
// methods. `Engine.Expand(source)` is the HTML compiler and `ExpandTree`
// composed, and gives the bytes it always gave.
//
// Every check and every name decision is kin's (`nome.dombuild`); this file
// carries strings across.

// The namespace URIs nome has codes for. Any other URI is accepted and kept
// apart from "no namespace" (an `epub:type` attribute does not match `[type]`).
const (
	NamespaceHTML   = "http://www.w3.org/1999/xhtml"
	NamespaceSVG    = "http://www.w3.org/2000/svg"
	NamespaceMathML = "http://www.w3.org/1998/Math/MathML"
	NamespaceXLink  = "http://www.w3.org/1999/xlink"
	NamespaceXML    = "http://www.w3.org/XML/1998/namespace"
	NamespaceXMLNS  = "http://www.w3.org/2000/xmlns/"
)

// A TreeBuilder builds one document's DOM. Nodes are int32 ids; a node is
// made detached and attached once with Append. An XML document compares
// element and attribute names exactly in selectors and is never in quirks
// mode; an HTML document folds the case of its HTML elements' names, as a
// parsed one does. A TreeBuilder is expanded once.
type TreeBuilder struct {
	nodes, attrs, text *port.Cells
	doc                int32
	xml, quirks        bool
	used, finished     bool
	// src is the HTML the tree was parsed from, for a timeline
	// diagnostic's place (VT1); nil for a built tree.
	src []byte
	// anim: the animations a scene's frame cascades with (VT3), handed to
	// its document before stage 0 cascades it.
	anim *animRun
}

// NewTreeBuilder starts a document; xml makes it an XML document.
func NewTreeBuilder(xml bool) *TreeBuilder {
	t := &TreeBuilder{nodes: port.NewCells(), attrs: port.NewCells(), text: port.NewCells(), xml: xml}
	x := int32(0)
	if xml {
		x = 1
	}
	t.doc = dombuild.DbDocument(t.nodes, x)
	return t
}

// ErrTree is what every TreeBuilder refusal and every *XMLError matches
// (errors.Is); a TreeBuilder refusal is an *Error of KindTree.
var ErrTree = errors.New("nome: tree")

const usedTree = "this TreeBuilder has been expanded; build another"

func treeErr(what string) error {
	return &Error{Kind: KindTree, Message: "nome: tree: " + what}
}

// Document is the document node, the parent of the root element.
func (t *TreeBuilder) Document() int32 { return t.doc }

// XML is whether this is an XML document.
func (t *TreeBuilder) XML() bool { return t.xml }

// Element makes a detached element named name in namespace (a URI; "" is
// no namespace). Names are case-sensitive: nome's HTML compiler lowercases
// HTML names before it calls this, an XML parser does not.
func (t *TreeBuilder) Element(namespace, name string) (int32, error) {
	if t.used {
		return -1, treeErr(usedTree)
	}
	el := dombuild.DbElement(t.nodes, t.text, []byte(name), dombuild.DbNsElement([]byte(namespace)))
	if el < 0 {
		return -1, treeErr("not an element name: " + quoteName(name))
	}
	return el, nil
}

// Attr sets an attribute on element el. An attribute of the same name in
// the same namespace is refused, as DOM and XML refuse it.
func (t *TreeBuilder) Attr(el int32, namespace, name, value string) error {
	if t.used {
		return treeErr(usedTree)
	}
	switch dombuild.DbAttr(t.nodes, t.attrs, t.text, el, []byte(name),
		dombuild.DbNsAttr([]byte(namespace)), []byte(value)) {
	case -1:
		return treeErr("no attribute " + quoteName(name) + " on node " + itoa(el))
	case -2:
		return treeErr("duplicate attribute " + quoteName(name))
	}
	return nil
}

// Text makes a detached text node. Adjacent text nodes become one. On a
// builder already expanded it makes nothing and answers -1, which Append
// refuses.
func (t *TreeBuilder) Text(data string) int32 {
	if t.used {
		return -1
	}
	return dombuild.DbText(t.nodes, t.text, []byte(data))
}

// Comment makes a detached comment.
func (t *TreeBuilder) Comment(data string) int32 {
	if t.used {
		return -1
	}
	return dombuild.DbComment(t.nodes, t.text, []byte(data))
}

// ProcessingInstruction makes a detached processing instruction.
func (t *TreeBuilder) ProcessingInstruction(target, data string) (int32, error) {
	if t.used {
		return -1, treeErr(usedTree)
	}
	n := dombuild.DbPi(t.nodes, t.text, []byte(target), []byte(data))
	if n < 0 {
		return -1, treeErr("not a processing-instruction target: " + quoteName(target))
	}
	return n, nil
}

// Doctype makes a detached doctype; an empty identifier is a missing one.
func (t *TreeBuilder) Doctype(name, publicID, systemID string) int32 {
	if t.used {
		return -1
	}
	return dombuild.DbDoctype(t.nodes, t.text, []byte(name), []byte(publicID), []byte(systemID))
}

// Append attaches a detached child as parent's last child.
func (t *TreeBuilder) Append(parent, child int32) error {
	if t.used {
		return treeErr(usedTree)
	}
	if dombuild.DbAppend(t.nodes, parent, child) < 0 {
		return treeErr("cannot append node " + itoa(child) + " to node " + itoa(parent))
	}
	return nil
}

// finish is `db-finish`, once.
func (t *TreeBuilder) finish() {
	if !t.finished {
		t.finished = true
		dombuild.DbFinish(t.nodes, t.attrs, t.text, t.doc)
	}
}

// A Compiler is a front end: a document's bytes, in the format it reads,
// into a built DOM.
type Compiler interface {
	Compile(source []byte) (*TreeBuilder, error)
}

// HTMLCompiler is nome's WHATWG HTML parser as a Compiler. Its tree is an
// HTML document whose quirks mode is the parser's decision.
type HTMLCompiler struct{}

// Compile parses source as HTML. HTML has no fatal errors; a limit the
// parse reaches (the tree depth) is the error.
func (HTMLCompiler) Compile(source []byte) (t *TreeBuilder, err error) {
	defer recovered(&err)
	return compileHTML(source), nil
}

func compileHTML(b []byte) *TreeBuilder {
	t := &TreeBuilder{nodes: port.NewCells(), attrs: port.NewCells(), text: port.NewCells(), finished: true, src: b}
	// THE PARSER STATE IS KEPT, not thrown away. `nome.tree` decides the
	// document's quirks mode while parsing and writes it into
	// `st-doc-quirks` -- a cell in this arena.
	st := port.NewCells()
	t.doc = tree.Build(b, t.nodes, t.attrs, t.text, port.NewCells(),
		st, port.NewCells(), port.NewCells())
	t.quirks = port.CellsAt(st, tree.StDocQuirks()) == 1
	return t
}

func quoteName(s string) string { return "\"" + s + "\"" }

func itoa(n int32) string { return strconv.Itoa(int(n)) }
