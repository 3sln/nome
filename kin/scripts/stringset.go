// What does a named string copy?
//
// css-gcpm-3 §1.1.1.1, vendored at test/running/css-gcpm-3.html: `the string
// value of the element, determined as if white-space: normal had been set`.
//
// THE DOCUMENTS ARE PARSED. `nome.tree` builds the tree and `nome.dom` holds
// it, so the walk is asked about a real arena -- with entities decoded, CRLF
// normalised and implied elements inserted -- rather than one the harness
// wrote. Which means the cases can be written as markup, and the two things
// that go wrong in a text walk are both reachable from markup: a comment
// between two text nodes, and a text node inside a descendant.
//
// AND THE EXPECTED STRING IS PYTHON'S -- no: it is Go's, in this file, from
// the two specifications. A second reading again (D668), because the answer
// is the composition of two rules and a corpus would have to be written by
// somebody who had already applied them.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/dom"
	"nome/port"
	"nome/stringset"
	"nome/tags"
	"nome/tree"
)

// The two tag ids the cases name, out of `nome.tags`.
func tagP() int32   { return tags.TagP() }
func tagDiv() int32 { return tags.TagDiv() }

func text(c *port.Cells) string {
	var b strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		b.WriteRune(rune(port.CellsAt(c, i)))
	}
	return b.String()
}

// The element with the given tag, in document order -- which is how a case
// names the element it is about without an id machinery.
func firstOf(nodes *port.Cells, root int32, tag int32) int32 {
	n := port.CellsLen(nodes) / dom.NodeStride()
	for i := int32(0); i < n; i++ {
		if dom.NodeAt(nodes, i, dom.NfKind()) == dom.NkElement() &&
			dom.NodeAt(nodes, i, dom.NfTag()) == tag {
			return i
		}
	}
	return -1
}

// §4.1 read again, over a string: collapse runs of white space to one space
// and trim the ends. The full reading lives in kin/scripts/wspace.go; this is
// the `normal` case of it, which is all a named string asks for.
func collapse(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteRune(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	cases := []struct {
		name string
		html string
		// the text the walk should gather, before collapsing -- written
		// out so that the two steps are checked apart as well as
		// together.
		raw  string
		want string
	}{
		{"one text node", "<p>Loomings</p>", "Loomings", "Loomings"},
		{"a source line break",
			"<p>Here is an English paragraph that\nis broken.</p>",
			"Here is an English paragraph that\nis broken.",
			"Here is an English paragraph that is broken."},
		{"runs of spaces", "<p>A    B</p>", "A    B", "A B"},
		{"leading and trailing", "<p>   A   </p>", "   A   ", "A"},
		{"a descendant element",
			"<p><i>Miranda v. Arizona</i> in Context</p>",
			"Miranda v. Arizona in Context",
			"Miranda v. Arizona in Context"},
		{"a comment between two text nodes",
			"<p>Chapter<!-- a note -->One</p>", "ChapterOne", "ChapterOne"},
		{"nested twice", "<p>a<b>b<i>c</i>d</b>e</p>", "abcde", "abcde"},
		{"an empty element", "<p></p>", "", ""},
		{"only white space", "<p>  \n  </p>", "  \n  ", ""},
		{"an entity", "<p>caf&eacute;</p>", "café", "café"},
		{"a CRLF in the source", "<p>a\r\nb</p>", "a\nb", "a b"},
		{"a tab", "<p>a\tb</p>", "a\tb", "a b"},
	}

	for _, c := range cases {
		nodes, attrs, txt := port.NewCells(), port.NewCells(),
			port.NewCells()
		root := tree.Build([]byte(c.html), nodes, attrs, txt,
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		el := firstOf(nodes, root, tagP())
		if el < 0 {
			fail++
			if verbose {
				shown = append(shown, "    "+c.name+": no <p>")
			}
			continue
		}
		pass++
		raw := port.NewCells()
		stringset.SsGather(nodes, txt, el, raw)
		ok(text(raw) == c.raw,
			fmt.Sprintf("%s: gathered %q and the document holds %q",
				c.name, text(raw), c.raw))

		out, from := port.NewCells(), port.NewCells()
		stringset.SsValue(nodes, txt, el, port.NewCells(), out, from)
		ok(text(out) == c.want,
			fmt.Sprintf("%s: the string value is %q and §1.1.1.1 says %q",
				c.name, text(out), c.want))
		// AND THE TWO STEPS COMPOSE, which is the claim that the module
		// is the two specifications and not a third: collapsing the
		// gathered text by a reading in this file gives the same string.
		ok(text(out) == collapse(c.raw),
			fmt.Sprintf("%s: %q is not the collapse of %q", c.name,
				text(out), c.raw))
		ok(port.CellsLen(out) == port.CellsLen(from),
			fmt.Sprintf("%s: %d characters and %d indices", c.name,
				port.CellsLen(out), port.CellsLen(from)))
	}

	// ------------------------------------------- the walk is a SUBTREE walk
	//
	// A named string is set on an element and copies THAT element's text, so
	// the walk must stop at the element's own end -- a walk that fell out
	// into the next sibling would put the following paragraph in the
	// running head.
	{
		nodes, attrs, txt := port.NewCells(), port.NewCells(),
			port.NewCells()
		html := "<div><p>first</p><p>second</p></div>"
		root := tree.Build([]byte(html), nodes, attrs, txt,
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		first := firstOf(nodes, root, tagP())
		out, from := port.NewCells(), port.NewCells()
		stringset.SsValue(nodes, txt, first, port.NewCells(), out, from)
		ok(text(out) == "first",
			fmt.Sprintf("the first paragraph's string value is %q",
				text(out)))
		div := firstOf(nodes, root, tagDiv())
		stringset.SsValue(nodes, txt, div, port.NewCells(), out, from)
		ok(text(out) == "firstsecond",
			fmt.Sprintf("the div's string value is %q", text(out)))
	}

	// AND AN ELEMENT THAT IS NOT ONE ANSWERS NOTHING, which is what a
	// caller handed -1 needs: `string-set` on a pseudo-element, or on an
	// element the caller could not find.
	{
		nodes, attrs, txt := port.NewCells(), port.NewCells(),
			port.NewCells()
		tree.Build([]byte("<p>a</p>"), nodes, attrs, txt, port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells())
		out, from := port.NewCells(), port.NewCells()
		ok(stringset.SsValue(nodes, txt, -1, port.NewCells(), out,
			from) == 0, "an element of -1 answered something")
		ok(port.CellsLen(out) == 0, "an element of -1 left text behind")
		ok(stringset.SsValue(nodes, txt, 99999, port.NewCells(), out,
			from) == 0, "an element past the arena answered something")
	}

	// §1.1.1.1's FOUR SOURCES ARE NUMBERED AND `text` IS THE DEFAULT, which
	// the section says outright -- so `content()` and `content(text)` are
	// the same number, and the four are distinct.
	{
		ids := []int32{stringset.SsText(), stringset.SsBefore(),
			stringset.SsAfter(), stringset.SsFirstLetter()}
		seen := map[int32]bool{}
		for _, v := range ids {
			seen[v] = true
		}
		ok(len(seen) == 4, "the four sources are not four numbers")
		ok(stringset.SsDefault() == stringset.SsText(),
			"the default source is not text")
	}

	total := pass + fail
	fmt.Printf("  %d documents parsed\n", len(cases)+2)
	fmt.Printf("  stringset: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
