// Does an element carry the right structure type?
//
// ISO 32000-1 §14.8.4, extracted into test/pdf/iso32000-extract.txt. The
// corpus is `test/roles/types.txt`, written OFFLINE by
// kin/scripts/rolescorpus.py out of Chrome's own /StructTreeRoot.
//
// THE VOCABULARY IS NORMATIVE AND THE MAPPING IS NOT, so this gate is in two
// halves and says which is which. The laws check what §14.8.4 states. The
// corpus is CORROBORATION: Chrome's structure tree is built from its
// accessibility tree and applies heuristics no specification states, so by
// D375 it cannot settle the mapping -- where the two agree that is worth
// recording, and where they differ the divergence is listed here rather than
// adopted.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/port"
	"nome/roles"
	"nome/tags"
)

// The elements the corpus asked about, and what nome says each is. The tag
// ids come from `nome.tags`, which interns what tree construction needs.
var asked = []struct {
	name string
	tag  func() int32
}{
	{"h1", tags.TagH1}, {"h2", tags.TagH2}, {"h3", tags.TagH3},
	{"h4", tags.TagH4}, {"h5", tags.TagH5}, {"h6", tags.TagH6},
	{"p", tags.TagP}, {"div", tags.TagDiv}, {"span", tags.TagSpan},
	{"ul", tags.TagUl}, {"ol", tags.TagOl}, {"li", tags.TagLi},
	{"dl", tags.TagDl}, {"dt", tags.TagDt}, {"dd", tags.TagDd},
	{"table", tags.TagTable}, {"thead", tags.TagThead},
	{"tbody", tags.TagTbody}, {"tfoot", tags.TagTfoot}, {"tr", tags.TagTr},
	{"th", tags.TagTh}, {"td", tags.TagTd}, {"caption", tags.TagCaption},
	{"blockquote", tags.TagBlockquote}, {"figure", tags.TagFigure},
	{"figcaption", tags.TagFigcaption}, {"img", tags.TagImg},
	{"strong", tags.TagStrong}, {"em", tags.TagEm}, {"code", tags.TagCode},
	{"pre", tags.TagPre}, {"sub", tags.TagSub}, {"sup", tags.TagSup},
	{"article", tags.TagArticle}, {"section", tags.TagSection},
	{"nav", tags.TagNav}, {"aside", tags.TagAside},
	{"header", tags.TagHeader}, {"footer", tags.TagFooter},
	{"main", tags.TagMain}, {"hr", tags.TagHr}, {"input", tags.TagInput},
	{"select", tags.TagSelect}, {"textarea", tags.TagTextarea},
	{"ruby", tags.TagRuby}, {"rt", tags.TagRt},
	{"abbr", tags.TagAbbr},
}

// The names §14.8.4 gives the types nome uses, in its own order.
var names = map[int32]string{
	roles.RoDocument(): "Document", roles.RoPart(): "Part",
	roles.RoArt(): "Art", roles.RoSect(): "Sect", roles.RoDiv(): "Div",
	roles.RoBlockquote(): "BlockQuote", roles.RoCaption(): "Caption",
	roles.RoToc(): "TOC", roles.RoToci(): "TOCI", roles.RoIndex(): "Index",
	roles.RoNonstruct(): "NonStruct", roles.RoPrivate(): "Private",
	roles.RoP(): "P", roles.RoH(): "H", roles.RoH1(): "H1",
	roles.RoH2(): "H2", roles.RoH3(): "H3", roles.RoH4(): "H4",
	roles.RoH5(): "H5", roles.RoH6(): "H6", roles.RoL(): "L",
	roles.RoLi(): "LI", roles.RoLbl(): "Lbl", roles.RoLbody(): "LBody",
	roles.RoTable(): "Table", roles.RoTr(): "TR", roles.RoTh(): "TH",
	roles.RoTd(): "TD", roles.RoThead(): "THead", roles.RoTbody(): "TBody",
	roles.RoTfoot(): "TFoot", roles.RoSpan(): "Span",
	roles.RoQuote(): "Quote", roles.RoNote(): "Note",
	roles.RoReference(): "Reference", roles.RoBibentry(): "BibEntry",
	roles.RoCode(): "Code", roles.RoLink(): "Link",
	roles.RoAnnot(): "Annot", roles.RoRuby(): "Ruby", roles.RoRb(): "RB",
	roles.RoRt(): "RT", roles.RoRp(): "RP", roles.RoWarichu(): "Warichu",
	roles.RoWt(): "WT", roles.RoWp(): "WP", roles.RoFigure(): "Figure",
	roles.RoFormula(): "Formula", roles.RoForm(): "Form",
}

func main() {
	repo := os.Args[1]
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

	for kind, name := range names {
		out := port.NewCells()
		roles.RoName(out, kind)
		var emitted strings.Builder
		for i := int32(0); i < port.CellsLen(out); i++ {
			emitted.WriteRune(rune(port.CellsAt(out, i)))
		}
		ok(emitted.String() == "/"+name, "emitted standard role "+name)
	}

	// --------------------------------- the three with no interned name
	//
	// `ro-of` keys on an interned name and `<q>`, `<cite>` and `<dfn>`
	// have none -- `nome.tags` interns what TREE CONSTRUCTION names, and
	// the parser does not name those. `ro-named` answers them by name out
	// of the text arena, and this is where the one type §14.8.4 has that
	// nothing else could reach becomes reachable: `Quote`.
	//
	// THE ARENA IS BUILT HERE, one code point a cell, which is what
	// `text-span` leaves behind -- and lowercased, because an element
	// name is decoded with `lower` of 1. So `<Q>` and `<q>` are the same
	// run by the time anything asks.
	{
		arena := port.NewCells()
		at := map[string]int32{}
		for _, name := range []string{"q", "cite", "dfn", "abbr", "span",
			"my-widget", "", "quote", "c"} {
			at[name] = port.CellsLen(arena)
			for _, r := range name {
				port.CellsPush(arena, int32(r))
			}
		}
		named := func(name string) int32 {
			return roles.RoNamed(arena, at[name], int32(len(name)))
		}
		ok(named("q") == roles.RoQuote(),
			fmt.Sprintf("<q> is %s", names[named("q")]))
		ok(named("cite") == roles.RoSpan(),
			fmt.Sprintf("<cite> is %s", names[named("cite")]))
		ok(named("dfn") == roles.RoSpan(),
			fmt.Sprintf("<dfn> is %s", names[named("dfn")]))
		// AND NOTHING ELSE IS ANY OF THEM. A name that only STARTS with
		// one of the three is not one of them -- `quote` is not `q` --
		// which is what makes the length part of the comparison rather
		// than a prefix test.
		for _, name := range []string{"my-widget", "", "quote", "c",
			"span", "abbr"} {
			ok(named(name) == roles.RoNone(),
				fmt.Sprintf("<%s> came back as %s", name,
					names[named(name)]))
		}
		// AND `Quote` WAS UNREACHABLE BEFORE THIS. Every type but one is
		// reachable from `ro-of`, so the gate says which: a type no
		// element maps to is either a gap in the mapping or a type HTML
		// has no element for, and the two are told apart by counting.
		reachable := map[int32]bool{}
		for _, a := range asked {
			reachable[roles.RoOf(a.tag())] = true
		}
		ok(!reachable[roles.RoQuote()],
			"Quote is reachable from ro-of, so ro-named is not the only"+
				" way to it")
		ok(named("q") == roles.RoQuote(),
			"Quote is not reachable at all")
	}

	// ------------------------------------- what §14.8.4 states
	//
	// EVERY TYPE HAS A NAME AND EVERY NAME IS ITS OWN. The enumeration is
	// transcribed from the specification's tables, so the one thing that
	// can go wrong is a collision or a gap -- two elements answering the
	// same type is fine, two TYPES sharing a number is not.
	{
		ok(len(names) == int(roles.RoTypes()),
			fmt.Sprintf("%d types have names and the enumeration has %d",
				len(names), roles.RoTypes()))
		seen := map[string]int32{}
		clash := 0
		for v, n := range names {
			if was, dup := seen[n]; dup {
				clash++
				_ = was
			}
			seen[n] = v
			if roles.RoStandard(v) != 1 {
				clash++
			}
		}
		ok(clash == 0, fmt.Sprintf("%d type names collide or are not"+
			" standard", clash))
		// AND NOTHING OUTSIDE THE ENUMERATION IS STANDARD, which is what a
		// writer asks before deciding it needs a /RoleMap entry.
		ok(roles.RoStandard(-1) == 0 && roles.RoStandard(roles.RoTypes()) == 0 &&
			roles.RoStandard(9999) == 0,
			"a type outside §14.8.4 was called standard")
	}

	// EVERY ELEMENT ANSWERS A STANDARD TYPE OR NOTHING AT ALL. There is no
	// third answer: a type that needed a /RoleMap entry would be one this
	// module invented, and §14.8.4's vocabulary is wide enough that it
	// never has to.
	{
		odd := 0
		for _, a := range asked {
			got := roles.RoOf(a.tag())
			if got == roles.RoNone() {
				continue
			}
			if roles.RoStandard(got) != 1 {
				odd++
			}
		}
		// And an element the parser does not intern is a custom element,
		// which has no structure type of its own.
		ok(odd == 0, fmt.Sprintf("%d elements answered a type that is not"+
			" §14.8.4's", odd))
		ok(roles.RoOf(-1) == roles.RoNone(),
			"a custom element was given a structure type")
		ok(roles.RoOf(9999) == roles.RoNone(),
			"an unknown tag was given a structure type")
	}

	// THE HEADINGS ARE SIX DIFFERENT TYPES and not one with a level, which
	// is what §14.8.4 means by `headings with specific levels, for use in
	// conforming writers that cannot hierarchically nest sections`.
	{
		hs := []int32{roles.RoOf(tags.TagH1()), roles.RoOf(tags.TagH2()),
			roles.RoOf(tags.TagH3()), roles.RoOf(tags.TagH4()),
			roles.RoOf(tags.TagH5()), roles.RoOf(tags.TagH6())}
		want := []int32{roles.RoH1(), roles.RoH2(), roles.RoH3(),
			roles.RoH4(), roles.RoH5(), roles.RoH6()}
		wrong := 0
		for i := range hs {
			if hs[i] != want[i] {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("%d headings carry the wrong level",
			wrong))
	}

	// A TABLE IS A TABLE, ALWAYS. This is the decision Chrome does not
	// share, so it is stated as a law: every part of a table answers its
	// own type, with no heuristic about whether the author `really meant`
	// a layout table.
	{
		wrong := 0
		for _, p := range [][2]int32{
			{tags.TagTable(), roles.RoTable()},
			{tags.TagTr(), roles.RoTr()},
			{tags.TagTh(), roles.RoTh()},
			{tags.TagTd(), roles.RoTd()},
			{tags.TagThead(), roles.RoThead()},
			{tags.TagTbody(), roles.RoTbody()},
			{tags.TagTfoot(), roles.RoTfoot()},
			{tags.TagCaption(), roles.RoCaption()},
		} {
			if roles.RoOf(p[0]) != p[1] {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("%d parts of a table lost their type",
			wrong))
	}

	// AND A LIST IS A LIST WHICHEVER MARKER IT HAS: §14.8.4's `L` says
	// nothing about ordering, so the numbering is a layout attribute and
	// not a structure one.
	{
		ok(roles.RoOf(tags.TagUl()) == roles.RoL() &&
			roles.RoOf(tags.TagOl()) == roles.RoL() &&
			roles.RoOf(tags.TagDl()) == roles.RoL(),
			"the three kinds of list are not all lists")
		ok(roles.RoOf(tags.TagDt()) == roles.RoLbl() &&
			roles.RoOf(tags.TagDd()) == roles.RoLbody(),
			"a description list's pairs are not a label and a body")
	}

	// AND THE GENERIC INLINE IS WHAT §14.8.4 HAS FOR EVERYTHING IT DOES
	// NOT NAME. `Span` is `a generic inline portion of text having no
	// particular inherent characteristics`, and five HTML inlines get it:
	// `<span>` itself, the two PDF 2.0 would call `Strong` and `Em`, the
	// two positional ones, and `<abbr>` -- whose whole contribution is a
	// `title` attribute rather than a structure.
	//
	// IT IS A LAW AND NOT A DIVERGENCE COUNT, because the corpus cannot
	// tell this mapping from no mapping at all: Chrome produces nothing
	// for an `<abbr>` and puts its text in the enclosing `P`, so both
	// answers are one divergence and the count is the same either way. A
	// mutation proved exactly that.
	{
		for _, t := range []struct {
			name string
			tag  func() int32
		}{
			{"span", tags.TagSpan}, {"strong", tags.TagStrong},
			{"em", tags.TagEm}, {"sub", tags.TagSub}, {"sup", tags.TagSup},
			{"abbr", tags.TagAbbr},
		} {
			ok(roles.RoOf(t.tag()) == roles.RoSpan(),
				fmt.Sprintf("<%s> is %s and not Span", t.name,
					names[roles.RoOf(t.tag())]))
		}
	}

	// THE DOCUMENT IS THE ROOT AND THE ONLY ROOT. §14.8.4: `the structure
	// tree root ... shall have only one child in its K (kids) array. If
	// the PDF file contains a complete document, the structure type
	// Document should be used for this top-level element`. So exactly one
	// element answers `Document`, and it is the one that IS the document.
	{
		roots := 0
		for _, a := range asked {
			if roles.RoOf(a.tag()) == roles.RoDocument() {
				roots++
			}
		}
		ok(roles.RoOf(tags.TagHtml()) == roles.RoDocument(),
			"the document element is not Document")
		ok(roots == 0, fmt.Sprintf("%d elements inside the document also"+
			" answered Document", roots))
		// And the body is not a second one: it is where content starts,
		// not a division of it.
		ok(roles.RoOf(tags.TagBody()) == roles.RoNone(),
			"the body element produced a structure element of its own")
	}

	// A CAPTION IS A CAPTION WHEREVER IT IS. §14.8.4 has one `Caption`,
	// described as `a brief portion of text describing a table or figure`
	// -- so `<caption>` and `<figcaption>` answer the same type, and
	// neither answers the type of the thing it describes.
	{
		ok(roles.RoOf(tags.TagFigcaption()) == roles.RoCaption() &&
			roles.RoOf(tags.TagCaption()) == roles.RoCaption(),
			"a caption did not answer Caption")
		ok(roles.RoOf(tags.TagFigcaption()) != roles.RoOf(tags.TagFigure()),
			"a figure's caption answered the same type as the figure")
		ok(roles.RoOf(tags.TagCaption()) != roles.RoOf(tags.TagTable()),
			"a table's caption answered the same type as the table")
	}

	// AND A RULE IS AN ARTIFACT. §14.8.2 puts presentational marks outside
	// the structure tree, and an `<hr>` carries no content a reader would
	// read out -- Chrome agrees, a page holding only one comes back with
	// no structure tree at all, which is why the corpus has it as dropped
	// and cannot corroborate anything about it.
	{
		ok(roles.RoOf(tags.TagHr()) == roles.RoNone(),
			"a rule produced a structure element")
	}

	// ------------------------------- and the corpus, as corroboration
	//
	// WHAT THIS CAN AND CANNOT SETTLE. The comparison asks whether
	// Chrome's path for a case CONTAINS the type nome gives the element
	// asked about -- which cannot attribute a type to a particular
	// element: a case whose markup nests two elements has both their
	// types in the path, so `figcaption` answering `Figure` would still
	// `agree`. That is why the laws above carry the mapping and this
	// carries only the divergence count. A mutation pass found exactly
	// that hole, and the answer was another law rather than a cleverer
	// comparison.
	path := filepath.Join(repo, "test", "roles", "types.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	chrome := map[string][]string{}
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		if len(f) < 4 || f[0] != "case" || f[2] != "->" {
			continue
		}
		chrome[f[1]] = f[3:]
	}

	agree, differ := 0, []string{}
	for _, a := range asked {
		path, have := chrome[a.name]
		if !have {
			continue
		}
		mine := roles.RoOf(a.tag())
		// THE QUESTION IS WHETHER CHROME'S PATH CONTAINS THE TYPE, not
		// whether it ENDS in it. The corpus records the whole path for a
		// case's markup, and a case like `thead` has a `th` inside it --
		// so the last entry is a descendant's type, and the element being
		// asked about may have contributed nothing at all. Containment
		// answers exactly the question worth asking: does Chrome produce
		// this type for this markup?
		want := ""
		if mine != roles.RoNone() {
			want = names[mine]
		}
		found := false
		for _, t := range path {
			if t == want {
				found = true
			}
		}
		if want == "" {
			// nome produces nothing; Chrome agrees if its path holds
			// nothing but what the markup's wrapper contributed.
			found = len(path) > 0 && path[0] == "none"
			if !found && len(path) == 1 && path[0] == "Document" {
				found = true
			}
		}
		if found {
			agree++
		} else {
			differ = append(differ, fmt.Sprintf("%s: nome %q, Chrome has"+
				" %s", a.name, want, strings.Join(path, " ")))
		}
	}
	fmt.Printf("  %d of %d elements agree with Chrome, %d differ\n", agree,
		agree+len(differ), len(differ))
	for _, d := range differ {
		fmt.Printf("    divergence %s\n", d)
	}
	// THE DIVERGENCES ARE EXPECTED AND COUNTED, not tolerated silently: if
	// the number changes, either Chrome changed or nome did, and both are
	// worth a look. See test/roles/README.md for what each one is.
	ok(len(differ) == 24, fmt.Sprintf("%d divergences from Chrome and 24"+
		" are recorded", len(differ)))

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  roles: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
