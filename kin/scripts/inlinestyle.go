package main

import (
	"strings"

	"nome/csstokens"
	"nome/dom"
	"nome/port"
	"nome/sheet"
	"nome/values"
)

// inlineSheet is a `style` ATTRIBUTE parsed as the one-rule sheet
// `sheet/build-style` makes of it, with the rule index that call answered.
//
// SHARED BECAUSE FOUR PLACES BUILD A CANDIDATE ARENA and each has to collect
// an attribute for itself: `bb cascade`, `bb absolute`, `bb computed` and the
// engine. The engine has its own copy -- a different package, which cannot
// copy a harness file -- and three copies among the harnesses is the point at
// which D563 says share it rather than write it again.
type inlineSheet struct {
	Src                                      []byte
	Rules, Decls, Sels, Toks, Owner, Applies *port.Cells
	// At is the rule `sheet/build-style` answered, which `cc-inline` wants.
	At int32
}

// inlineStyleOf parses an element's `style` attribute, or answers nil when it
// has none.
//
// THE SAME VALIDITY PASS EVERY SHEET GETS, because an attribute is not a
// place where an invalid declaration becomes valid: `style="width: 1s"` is no
// more a width than `p { width: 1s }` is (D564).
//
// ITS OWN ATTRIBUTE READER rather than the harnesses', because only one of
// the three has an `attrOf` and a shared file cannot depend on a helper two
// of its callers do not define.
func inlineStyleOf(nodes, attrs, text *port.Cells, el int32) *inlineSheet {
	v := ""
	for a := dom.NodeAt(nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
		if str(text, dom.AttrAt(attrs, a, dom.AfName()),
			dom.AttrAt(attrs, a, dom.AfNameSpan())) == "style" {
			v = str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan()))
			break
		}
	}
	if strings.TrimSpace(v) == "" {
		return nil
	}
	is := &inlineSheet{Src: []byte(v), Rules: port.NewCells(),
		Decls: port.NewCells(), Sels: port.NewCells(), Toks: port.NewCells(),
		Owner: port.NewCells(), Applies: port.NewCells()}
	csstokens.CssTokenize(is.Toks, is.Src)
	is.At = sheet.BuildStyle(is.Rules, is.Decls, is.Sels, port.NewCells(),
		port.NewCells(), port.NewCells(), is.Src, is.Toks)
	values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(),
		is.Rules, is.Decls, is.Src, is.Toks)
	return is
}
