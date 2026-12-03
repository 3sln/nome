//go:build !nome_noxhtml

package nome

import (
	"strconv"

	"nome/port"
	"nome/xmlread"
)

// THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into a built XML DOM,
// through kin's `xr-document` -- the reader SVG images already use, in its
// document mode. Optional: `go build -tags nome_noxhtml` leaves this file
// out, and CompilerFor("application/xhtml+xml") then answers nil.
//
// No DTD is loaded and no external entity is fetched; internal entities
// expand within a budget (`xr-entity-budget`), so a billion-laughs document
// is refused. The first well-formedness error is fatal (XML 1.0 2.8).

// XHTMLCompiler compiles XHTML -- or any XML -- into an XML TreeBuilder.
type XHTMLCompiler struct{}

// XMLError is why a document is not XML: where, and which kind of failure.
type XMLError struct {
	Line, Column int
	Reason       string
}

func (e *XMLError) Error() string {
	return "nome: not well-formed XML at line " + strconv.Itoa(e.Line) +
		", column " + strconv.Itoa(e.Column) + ": " + e.Reason
}

// Compile reads source as XML. A document that is not well-formed is an
// *XMLError and no tree.
func (XHTMLCompiler) Compile(source []byte) (*TreeBuilder, error) {
	t := &TreeBuilder{nodes: port.NewCells(), attrs: port.NewCells(), text: port.NewCells(),
		xml: true, finished: true}
	errs := port.NewCells()
	if xmlread.XrDocument(source, t.nodes, t.attrs, t.text, errs) < 0 {
		return nil, &XMLError{Line: int(port.CellsAt(errs, 1)), Column: int(port.CellsAt(errs, 2)),
			Reason: xmlReason(port.CellsAt(errs, 0))}
	}
	t.doc = 0
	return t, nil
}

func xmlReason(kind int32) string {
	switch kind {
	case xmlread.XeEncoding():
		return "the bytes are not UTF-8 or BOM-marked UTF-16, or hold a character XML forbids"
	case xmlread.XeEntityBudget():
		return "entity expansion exceeds nome's budget"
	}
	return "not well-formed or not namespace-well-formed"
}

func init() { xhtmlCompiler = XHTMLCompiler{} }
