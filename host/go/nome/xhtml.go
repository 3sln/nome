//go:build !nome_noxhtml

package nome

import (
	"strings"

	"nome/port"
	"nome/xmlread"
)

// THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into a built XML DOM,
// through kin's `xr-document` -- the reader SVG images already use, in its
// document mode. Optional: `go build -tags nome_noxhtml` leaves this file
// out, and CompilerFor("application/xhtml+xml") then answers nil.
//
// No DTD is loaded and no external entity is fetched; internal entities
// expand within the `entities` limit (D1478, NOME_LIMIT_ENTITIES), so a
// billion-laughs document is a named breach, KindLimit (D1484).
// The first well-formedness error is fatal (XML 1.0 2.8).

// XHTMLCompiler compiles XHTML -- or any XML -- into an XML TreeBuilder.
type XHTMLCompiler struct{}

// XMLError is why a document is not XML: where, and which kind of failure.
// Its text is kin's (`xr-error-text`, D1478) after the `nome: tree: ` every
// tree refusal starts with, so every host says the same sentence.
type XMLError struct {
	Line, Column int
	Reason       string
	text         string
}

func (e *XMLError) Error() string { return "nome: tree: " + e.text }

// Unwrap is ErrTree: a document that is not XML is a tree refusal.
func (e *XMLError) Unwrap() error { return ErrTree }

// Compile reads source as XML. A document that is not well-formed is an
// *XMLError and no tree.
//
// A limit the read reaches (`entities`, the tree depth) is an *Error of
// KindLimit, not a panic (D1484).
func (XHTMLCompiler) Compile(source []byte) (tb *TreeBuilder, err error) {
	defer recovered(&err)
	t := &TreeBuilder{nodes: port.NewCells(), attrs: port.NewCells(), text: port.NewCells(),
		xml: true, finished: true}
	errs := port.NewCells()
	if xmlread.XrDocument(source, t.nodes, t.attrs, t.text, errs) < 0 {
		text := port.NewBytes()
		xmlread.XrErrorText(errs, text)
		s := string(text.V)
		return nil, &XMLError{Line: int(port.CellsAt(errs, 1)), Column: int(port.CellsAt(errs, 2)),
			Reason: s[strings.Index(s, ": ")+2:], text: s}
	}
	t.doc = 0
	return t, nil
}

func init() { xhtmlCompiler = XHTMLCompiler{} }
