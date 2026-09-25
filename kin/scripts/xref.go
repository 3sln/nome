// Where does a cross-reference point?
//
// css-content-3 §2.6, vendored at test/xref/css-content-3.html:
//
//	These functions only take a fragment URL which points to a location in
//	the current document. If there's no fragment, if the ID referenced isn't
//	there, or if the URL points to an outside document, the user agent must
//	treat that as an error.
//
// THREE CAUSES AND THEY ARE ASKED FOR SEPARATELY. One requirement with three
// halves is three tests, because a caller that could not tell them apart
// could not tell an author which mistake they made -- and a gate that only
// checked "it failed" would pass a module that gave one answer to all three.
//
// THE DOCUMENTS ARE PARSED, so the ids are read out of a real attribute arena
// -- with the attribute NAME folded by the parser and the VALUE left alone,
// which is the distinction §2.6's `ID referenced` rests on and the one an
// id comparison gets wrong.
//
// AND `target-text` IS SHOWN TO BE `nome.stringset`'s FOUR SOURCES: §2.6.3
// says it takes `the same values as the string-set property above`, so the
// gate resolves a reference and asks `ss-value` for the element's string --
// the two modules composing is the claim, and neither knows about the other.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/port"
	"nome/stringset"
	"nome/xref"
	"nome/tree"
)

func text(c *port.Cells) string {
	var b strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		b.WriteRune(rune(port.CellsAt(c, i)))
	}
	return b.String()
}

// A URL written into a fresh arena, which is how a caller hands one over: an
// `href` attribute's value is a run of the text arena, so a test's URL is
// too.
func url(s string) (*port.Cells, int32, int32) {
	c := port.NewCells()
	for _, r := range s {
		port.CellsPush(c, int32(r))
	}
	return c, 0, port.CellsLen(c)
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

	// -------------------------------------------------- the URL, on its own
	urls := []struct {
		text string
		want int32
		name string
	}{
		{"#chapter4_sec2", xref.XrOk(), "a fragment"},
		{"#a", xref.XrOk(), "a short fragment"},
		{"#", xref.XrNoFragment(), "a hash and nothing"},
		{"", xref.XrNoFragment(), "nothing at all"},
		{"chapter4.html#sec2", xref.XrOutside(), "another document"},
		{"http://example.com/#x", xref.XrOutside(), "an absolute URL"},
		{"/index.html", xref.XrOutside(), "a path with no fragment"},
		{"a", xref.XrOutside(), "a bare word"},
	}
	for _, u := range urls {
		c, at, span := url(u.text)
		got := xref.XrStatus(c, at, span)
		ok(got == u.want,
			fmt.Sprintf("%q (%s): status %d and §2.6 says %d", u.text,
				u.name, got, u.want))
		// AND THE FRAGMENT IS ONLY THERE WHEN THE URL IS ONE. A caller
		// that read the span without asking the status would take `a` out
		// of `chapter4.html#a` and look for it -- which is the error the
		// section names third being mistaken for the one it names second.
		if got == xref.XrOk() {
			ok(xref.XrFragmentAt(c, at, span) == at+1 &&
				xref.XrFragmentSpan(c, at, span) == span-1,
				fmt.Sprintf("%q: the fragment is at %d for %d", u.text,
					xref.XrFragmentAt(c, at, span),
					xref.XrFragmentSpan(c, at, span)))
		} else {
			ok(xref.XrFragmentAt(c, at, span) == -1 &&
				xref.XrFragmentSpan(c, at, span) == 0,
				fmt.Sprintf("%q: a refused URL answered a fragment at %d",
					u.text, xref.XrFragmentAt(c, at, span)))
		}
	}

	// ------------------------------------------- and against a document
	html := "<h1 id=chap_01>Loomings</h1>" +
		"<p id=intro>See <a href='#chap_01'>the chapter</a>.</p>" +
		"<p id=Intro>Not the same element.</p>" +
		"<div id=dup>first</div><div id=dup>second</div>"
	nodes, attrs, txt := port.NewCells(), port.NewCells(), port.NewCells()
	root := tree.Build([]byte(html), nodes, attrs, txt, port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())

	find := func(u string) int32 {
		c, at, span := url(u)
		// The URL is in ITS OWN arena and the document's ids are in the
		// document's, so a caller must put the URL where the ids are --
		// which is what an `href` attribute already does. Copy it in.
		base := port.CellsLen(txt)
		for i := int32(0); i < span; i++ {
			port.CellsPush(txt, port.CellsAt(c, at+i))
		}
		return xref.XrResolve(nodes, attrs, txt, root, base, span)
	}

	{
		el := find("#chap_01")
		ok(el >= 0, fmt.Sprintf("#chap_01 resolved to %d", el))
		// AND THE ELEMENT IS THE RIGHT ONE, which is what the composition
		// with `nome.stringset` shows: §2.6.3's `target-text` of this
		// reference is the chapter's own text.
		out, from := port.NewCells(), port.NewCells()
		stringset.SsValue(nodes, txt, el, port.NewCells(), out, from)
		ok(text(out) == "Loomings",
			fmt.Sprintf("target-text(#chap_01) is %q", text(out)))
	}
	{
		// §2.6's SECOND cause, and it is not the third: the URL is a
		// fragment of this document and the id is not in it.
		ok(find("#nowhere") == -3,
			fmt.Sprintf("#nowhere answered %d", find("#nowhere")))
		ok(find("#") == -1, fmt.Sprintf("# answered %d", find("#")))
		ok(find("other.html#chap_01") == -2,
			fmt.Sprintf("another document answered %d",
				find("other.html#chap_01")))
	}
	{
		// AN ID IS CASE-SENSITIVE and an attribute name is not. The
		// document has `id=intro` and `id=Intro` on two elements, so a
		// folded comparison would resolve both references to the first.
		a, b := find("#intro"), find("#Intro")
		ok(a >= 0 && b >= 0 && a != b,
			fmt.Sprintf("#intro is %d and #Intro is %d", a, b))
		out, from := port.NewCells(), port.NewCells()
		stringset.SsValue(nodes, txt, b, port.NewCells(), out, from)
		ok(text(out) == "Not the same element.",
			fmt.Sprintf("#Intro's text is %q", text(out)))
	}
	{
		// A DUPLICATE ID IS A DOCUMENT ERROR AND NOT THIS MODULE'S: the
		// first in tree order answers, which is HTML's own rule for
		// `getElementById`.
		el := find("#dup")
		out, from := port.NewCells(), port.NewCells()
		stringset.SsValue(nodes, txt, el, port.NewCells(), out, from)
		ok(text(out) == "first",
			fmt.Sprintf("#dup resolved to the element holding %q",
				text(out)))
	}
	{
		// AND THE ATTRIBUTE NAME IS FOLDED, which is the other half of the
		// same distinction: `ID=` and `id=` are one attribute.
		n2, a2, t2 := port.NewCells(), port.NewCells(), port.NewCells()
		r2 := tree.Build([]byte("<p ID=shout>x</p>"), n2, a2, t2,
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		base := port.CellsLen(t2)
		for _, r := range "shout" {
			port.CellsPush(t2, int32(r))
		}
		ok(xref.XrById(n2, a2, t2, r2, base, 5) >= 0,
			"an uppercase attribute name hid the id")
	}
	{
		// AND AN ELEMENT WITH NO `id` HAS NO RECORD, which is the lookup
		// answering -1 rather than the first attribute it finds.
		n2, a2, t2 := port.NewCells(), port.NewCells(), port.NewCells()
		r2 := tree.Build([]byte("<p class=x>y</p>"), n2, a2, t2,
			port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells())
		found := int32(-1)
		for i := int32(0); i < port.CellsLen(n2)/13; i++ {
			if xref.XrIdOf(n2, a2, t2, i) >= 0 {
				found = i
			}
		}
		ok(found == -1,
			fmt.Sprintf("a document with no id answered at node %d", found))
		_ = r2
	}

	total := pass + fail
	fmt.Printf("  %d URLs and one document\n", len(urls))
	fmt.Printf("  xref: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
