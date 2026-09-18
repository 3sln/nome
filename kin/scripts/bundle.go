package main

// Does a Document survive being written down and read back?
//
// A real document and a real stylesheet are parsed, written as a bundle,
// read back, and compared CELL FOR CELL. That is the only comparison worth
// making: a round trip that answers "close enough" answers nothing, because
// SPEC 7 says identical inputs give identical output and an arena that came
// back different is a different document.
//
// THE TEXT IS SPLIT BY THE HOST. `bundle` reads a `Cells`, not a `Blob`, for
// the reason D190 gives: splitting on whitespace is trivial in every target
// and knowing what the integers mean is not.

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"nome/bundle"
	"nome/csstokens"
	"nome/port"
	"nome/sheet"
	"nome/tree"
)

const doc = `<html><head><style>p{color:red}</style></head>` +
	`<body><div id=a class="x y"><p>hello</p></div></body></html>`
const css = `#a .x, p > b { color: red; margin: 0 1px } @media print { i { color: blue } }`

func cells(v ...int32) *port.Cells {
	c := port.NewCells()
	for _, x := range v {
		port.CellsPush(c, x)
	}
	return c
}

func same(a, b *port.Cells) bool {
	if port.CellsLen(a) != port.CellsLen(b) {
		return false
	}
	for i := int32(0); i < port.CellsLen(a); i++ {
		if port.CellsAt(a, i) != port.CellsAt(b, i) {
			return false
		}
	}
	return true
}

func main() {
	filter, verbose := os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, ok bool, detail string) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if ok {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      %s\n", name, detail)
		}
	}

	// --- parse a document and a stylesheet
	hb := []byte(doc)
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	tree.Build(hb, nodes, attrs, text, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())

	cb := []byte(css)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, cb)
	rules, decls, sels := port.NewCells(), port.NewCells(), port.NewCells()
	sheet.Build(rules, decls, sels, port.NewCells(), port.NewCells(),
		port.NewCells(), cb, toks)
	source := port.NewCells()
	for _, by := range cb {
		port.CellsPush(source, int32(by))
	}

	// --- write
	var sb strings.Builder
	sections := []struct {
		kind int32
		c    *port.Cells
	}{
		{bundle.ScNodes(), nodes}, {bundle.ScAttrs(), attrs},
		{bundle.ScText(), text}, {bundle.ScSource(), source},
		{bundle.ScToks(), toks}, {bundle.ScRules(), rules},
		{bundle.ScDecls(), decls}, {bundle.ScSels(), sels},
	}
	bundle.BnBegin(&sb, int32(len(sections)))
	for _, s := range sections {
		bundle.BnSection(&sb, s.kind, s.c)
	}
	written := sb.String()

	// --- read back, host-split
	in := port.NewCells()
	for _, f := range strings.Fields(written) {
		v, err := strconv.Atoi(f)
		if err != nil {
			fmt.Println("  FAIL the bundle is not all integers:", f)
			os.Exit(1)
		}
		port.CellsPush(in, int32(v))
	}

	check("the header is recognised", bundle.BnOk(in) == 1, "it is not")
	check("the section count round trips",
		bundle.BnSections(in) == int32(len(sections)),
		fmt.Sprint("got ", bundle.BnSections(in)))

	for _, s := range sections {
		out := port.NewCells()
		n := bundle.BnLoad(out, in, s.kind, 0)
		name := fmt.Sprintf("round trip of section %d", s.kind)
		check(name, n == port.CellsLen(s.c) && same(out, s.c),
			fmt.Sprintf("wrote %d cells, read %d back",
				port.CellsLen(s.c), n))
	}

	// --- the rules a reader has to get right
	check("a missing section is -1, not empty",
		bundle.BnLoad(port.NewCells(), in, bundle.ScFont(), 0) == -1,
		"it answered something else")
	check("an empty section is 0, not missing", func() bool {
		var e strings.Builder
		bundle.BnBegin(&e, 1)
		bundle.BnSection(&e, bundle.ScStyle(), port.NewCells())
		c := port.NewCells()
		for _, f := range strings.Fields(e.String()) {
			v, _ := strconv.Atoi(f)
			port.CellsPush(c, int32(v))
		}
		return bundle.BnLoad(port.NewCells(), c, bundle.ScStyle(), 0) == 0
	}(), "an empty section did not read as empty")

	check("an unknown kind is stepped over", func() bool {
		var e strings.Builder
		bundle.BnBegin(&e, 2)
		bundle.BnSection(&e, 999, cells(1, 2, 3))
		bundle.BnSection(&e, bundle.ScNodes(), cells(7, 8))
		c := port.NewCells()
		for _, f := range strings.Fields(e.String()) {
			v, _ := strconv.Atoi(f)
			port.CellsPush(c, int32(v))
		}
		out := port.NewCells()
		return bundle.BnLoad(out, c, bundle.ScNodes(), 0) == 2 &&
			port.CellsAt(out, 0) == 7
	}(), "a section after an unknown one was not found")

	check("two sections of one kind are told apart by order", func() bool {
		var e strings.Builder
		bundle.BnBegin(&e, 2)
		bundle.BnSection(&e, bundle.ScToks(), cells(1))
		bundle.BnSection(&e, bundle.ScToks(), cells(2, 2))
		c := port.NewCells()
		for _, f := range strings.Fields(e.String()) {
			v, _ := strconv.Atoi(f)
			port.CellsPush(c, int32(v))
		}
		o0, o1 := port.NewCells(), port.NewCells()
		return bundle.BnCount(c, bundle.ScToks()) == 2 &&
			bundle.BnLoad(o0, c, bundle.ScToks(), 0) == 1 &&
			bundle.BnLoad(o1, c, bundle.ScToks(), 1) == 2 &&
			port.CellsAt(o0, 0) == 1 && port.CellsAt(o1, 0) == 2
	}(), "the second section of a kind was not reachable")

	check("a wrong magic is refused", func() bool {
		return bundle.BnOk(cells(1, bundle.BnVersion(), 0)) == 0
	}(), "it was accepted")
	check("a wrong version is refused", func() bool {
		return bundle.BnOk(cells(bundle.BnMagic(), 99, 0)) == 0
	}(), "it was accepted")
	check("a truncated header is refused", func() bool {
		return bundle.BnOk(cells(bundle.BnMagic(), bundle.BnVersion())) == 0
	}(), "it was accepted")

	total := pass + fail
	fmt.Printf("  bundle: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
