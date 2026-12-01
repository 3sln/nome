// nome's own vocabulary, and the two locks on it.
//
// SPEC §12.2 asks for both a `-nome-` prefix and an `extensions` flag, `because
// they solve different problems`, so the first thing this asserts is that
// neither lock opens the other: with the flag off no name resolves at all, and
// with it on only a prefixed name is looked up.
//
// AND THE PDF SPELLINGS ARE CHECKED AGAINST THE SPECIFICATION ITSELF. Every key
// and value `@-nome-pdf` writes has to appear in ISO 32000-1's own table --
// Table 28 for the catalogue entries and Table 150 for the viewer preferences
// -- both extracted into test/pdf/iso32000-extract.txt, and each is looked for
// in the right one. That is the one mistake in a hand-typed name table that no
// amount of internal consistency would catch: a reader that does not recognise
// `/DisplayDocTtle` ignores it in silence.
//
// The rest is the algebra a registry has: the names are distinct, they are all
// spelled the way a CSS name may be spelled, the descriptors are NOT prefixed
// because the at-rule is, and a value resolves within its own descriptor --
// which matters because `use-none` belongs to two of them and their lists are
// different lengths.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/conform"
	"nome/extension"
	"nome/impose"
	"nome/port"
	"nome/roles"
)

var (
	pass, fail int
	shown      []string
	verbose    bool
)

func ok(good bool, what string) {
	if good {
		pass++
		return
	}
	fail++
	if verbose && len(shown) < 40 {
		shown = append(shown, "    "+what)
	}
}

// A name out of the arena, as text.
func text(off, span int32) string {
	var b strings.Builder
	for k := int32(0); k < span; k++ {
		b.WriteByte(byte(extension.XnByte(off + k)))
	}
	return b.String()
}

func cellText(c *port.Cells) string {
	var b strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		b.WriteByte(byte(port.CellsAt(c, i)))
	}
	return b.String()
}

// A CSS name, as a name may be spelled: lower-case ASCII and hyphens, no run
// of two, and not ending in one.
func spelledWell(s string) bool {
	if s == "" || strings.HasSuffix(s, "-") || strings.Contains(s, "--") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	verbose = len(os.Args) > 3 && os.Args[3] == "-v"
	on, off := extension.XnOn(), extension.XnOff()

	// --------------------------------------------------- the registry itself
	names := []string{}
	for i := int32(0); i < extension.XnNames(); i++ {
		s := text(extension.XnNameOffset(i), extension.XnNameSpan(i))
		names = append(names, s)
		ok(strings.HasPrefix(s, "-nome-"),
			fmt.Sprintf("%q does not carry the prefix", s))
		ok(spelledWell(s), fmt.Sprintf("%q is not spelled like a CSS name", s))
		ok(len(s) > len("-nome-"),
			fmt.Sprintf("%q is the prefix and nothing else", s))
		k := extension.XnKind(i)
		ok(k >= extension.XnAtRule() && k <= extension.XnValue(),
			fmt.Sprintf("%q has kind %d", s, k))
	}
	seen := map[string]bool{}
	for _, s := range names {
		ok(!seen[s], fmt.Sprintf("%q is registered twice", s))
		seen[s] = true
	}
	ok(len(names) >= 7, fmt.Sprintf("%d names registered", len(names)))
	// The prefix is read out of the arena, so it cannot disagree with the
	// names it is the prefix of.
	{
		var b strings.Builder
		for k := int32(0); k < extension.XnPrefixLen(); k++ {
			b.WriteByte(byte(extension.XnPrefixByte(k)))
		}
		ok(b.String() == "-nome-",
			fmt.Sprintf("the prefix is %q", b.String()))
	}
	ok(extension.XnKind(-1) == -1 &&
		extension.XnKind(extension.XnNames()) == -1,
		"a name outside the table has a kind")

	// -------------------------------------------------------- the two locks
	for i, s := range names {
		b := []byte(s)
		to := int32(len(b))
		ok(extension.XnNameOf(on, b, 0, to) == int32(i),
			fmt.Sprintf("%q resolves to %d and not %d", s,
				extension.XnNameOf(on, b, 0, to), i))
		// WITH THE FLAG OFF NOTHING RESOLVES, which is not the same as being
		// ignored: an unresolved property name is dropped by the ordinary
		// rule, which is what `validated as standards-pure` means.
		ok(extension.XnNameOf(off, b, 0, to) == -1,
			fmt.Sprintf("%q resolved with the flag off", s))
		// ASCII case-insensitive, and escaped forms decode first.
		up := []byte(strings.ToUpper(s))
		ok(extension.XnNameOf(on, up, 0, int32(len(up))) == int32(i),
			fmt.Sprintf("%q did not resolve in upper case", s))
		esc := []byte("\\2Dnome-" + s[len("-nome-"):])
		ok(extension.XnNameOf(on, esc, 0, int32(len(esc))) == int32(i),
			fmt.Sprintf("%q did not resolve through an escape", s))
	}
	// `float`'s value reads the column footnote's row by name (values.kin).
	{
		b := []byte("-nome-column-footnote")
		ok(extension.XnNameOf(on, b, 0, int32(len(b))) == extension.XnColumnFootnote() &&
			extension.XnKind(extension.XnColumnFootnote()) == 2,
			"xn-column-footnote is not the column footnote value's row")
	}
	// And nothing else resolves, prefixed or not.
	for _, s := range []string{"color", "margin-top", "-webkit-pdf",
		"-nome-", "-nome-nothing", "nome-pdf", "-nome-pdfx", "pdf",
		"-nome-inset", ""} {
		b := []byte(s)
		ok(extension.XnNameOf(on, b, 0, int32(len(b))) == -1,
			fmt.Sprintf("%q resolved to %d", s,
				extension.XnNameOf(on, b, 0, int32(len(b)))))
	}
	// The prefix test is the prefix test and not a lookup: a name nome does
	// not know but that carries the prefix is still nome's to refuse.
	ok(extension.XnPrefixed([]byte("-nome-anything"), 0, 14) == 1,
		"a prefixed unknown name is not recognised as prefixed")
	ok(extension.XnPrefixed([]byte("-moz-anything"), 0, 13) == 0,
		"another vendor's prefix is nome's")
	ok(extension.XnPrefixed([]byte("-nom"), 0, 4) == 0,
		"a name shorter than the prefix carries it")
	// THE SIXTH BYTE IS PART OF THE PREFIX: `-nomexyz` is somebody else's
	// name, and a prefix one byte short would claim it.
	ok(extension.XnPrefixed([]byte("-nomexyz"), 0, 8) == 0,
		"`-nomexyz` was taken for one of nome's")
	ok(extension.XnPrefixLen() == 6,
		fmt.Sprintf("the prefix is %d bytes", extension.XnPrefixLen()))

	// ------------------------------------------------- the descriptors
	descrs := []string{}
	for d := int32(0); d < extension.XnDescriptors(); d++ {
		key := port.NewCells()
		extension.XnPdfKey(d, key)
		css := ""
		// The CSS spelling is not exposed as an offset, so it is found by
		// resolving every candidate: the table's own name must resolve to
		// its own row, which is the round trip worth asserting anyway.
		for _, cand := range candidates() {
			b := []byte(cand)
			if extension.XnDescriptorOf(on, b, 0, int32(len(b))) == d {
				css = cand
			}
		}
		ok(css != "", fmt.Sprintf("descriptor %d answers to no name it was"+
			" asked about", d))
		descrs = append(descrs, css)
		ok(!strings.HasPrefix(css, "-"),
			fmt.Sprintf("the descriptor %q is prefixed and the at-rule"+
				" already was", css))
		ok(spelledWell(css),
			fmt.Sprintf("the descriptor %q is not spelled like a CSS name",
				css))
		b := []byte(css)
		ok(extension.XnDescriptorOf(off, b, 0, int32(len(b))) == -1,
			fmt.Sprintf("%q resolved with the flag off", css))
		t := extension.XnDescriptorType(d)
		ok(t >= extension.XnTypeName() && t <= extension.XnTypeInteger(),
			fmt.Sprintf("%q has type %d", css, t))
		// A NAME-TYPED DESCRIPTOR HAS VALUES AND THE OTHER TWO DO NOT: a
		// boolean's value is not a name to look up.
		if t == extension.XnTypeName() {
			ok(extension.XnValueCount(d) >= 2,
				fmt.Sprintf("%q is a name with %d values", css,
					extension.XnValueCount(d)))
		} else {
			ok(extension.XnValueCount(d) == 0,
				fmt.Sprintf("%q is not a name and has %d values", css,
					extension.XnValueCount(d)))
			ok(extension.XnPdfName(d, 0, port.NewCells()) == -1,
				fmt.Sprintf("%q has a PDF name for value nought", css))
		}
		ok(extension.XnValueRow(d, -1) == -1 &&
			extension.XnValueRow(d, extension.XnValueCount(d)) == -1,
			fmt.Sprintf("%q has a row for a value it does not have", css))
	}
	{
		seen := map[string]bool{}
		for _, s := range descrs {
			ok(!seen[s], fmt.Sprintf("the descriptor %q is registered twice",
				s))
			seen[s] = true
		}
	}

	// ---------------------------- a value resolves within its own descriptor
	//
	// `use-none` belongs to `page-mode` and to `non-full-screen-page-mode`,
	// and Table 150 gives the second FOUR values where the catalogue gives
	// the first six -- a page mode to return to out of full screen cannot be
	// full screen. So a value looked up globally would be the wrong answer
	// for one of them.
	pageMode, nonFull := int32(-1), int32(-1)
	for d := int32(0); d < extension.XnDescriptors(); d++ {
		if descrs[d] == "page-mode" {
			pageMode = d
		}
		if descrs[d] == "non-full-screen-page-mode" {
			nonFull = d
		}
	}
	ok(pageMode >= 0 && nonFull >= 0, "the two page-mode descriptors are not"+
		" both registered")
	if pageMode >= 0 && nonFull >= 0 {
		fs := []byte("full-screen")
		ok(extension.XnValueOf(pageMode, fs, 0, int32(len(fs))) >= 0,
			"`page-mode: full-screen` does not resolve")
		ok(extension.XnValueOf(nonFull, fs, 0, int32(len(fs))) == -1,
			"`non-full-screen-page-mode: full-screen` resolves, and Table 150"+
				" does not offer it")
		un := []byte("use-none")
		ok(extension.XnValueOf(pageMode, un, 0, int32(len(un))) >= 0 &&
			extension.XnValueOf(nonFull, un, 0, int32(len(un))) >= 0,
			"`use-none` does not resolve for both")
		ok(extension.XnValueCount(nonFull) == 4 &&
			extension.XnValueCount(pageMode) == 6,
			fmt.Sprintf("the two lists are %d and %d long",
				extension.XnValueCount(nonFull),
				extension.XnValueCount(pageMode)))
	}

	// ------------------------------------------ what the specification says
	//
	// THE ORACLE. Every PDF name has to be in ISO 32000-1's own table, and in
	// the right one: the catalogue's entries in §7.7.2 and the viewer
	// preferences' in §12.2.
	catalog, viewer, ok1 := sections(dir)
	if !ok1 {
		fmt.Println("  SKIP the ISO 32000-1 extract is not where it was")
	} else {
		for d := int32(0); d < extension.XnDescriptors(); d++ {
			key := port.NewCells()
			extension.XnPdfKey(d, key)
			name := cellText(key)
			where := viewer
			label := "§12.2's Table 150"
			if extension.XnInCatalog(d) == 1 {
				where, label = catalog, "§7.7.2's Table 28"
			}
			ok(strings.Contains(where, name),
				fmt.Sprintf("/%s is not in %s", name, label))
			// A name in the WRONG table is the mistake this catches: both
			// sections are searched and the other one must not be the only
			// one that has it.
			for v := int32(0); v < extension.XnValueCount(d); v++ {
				out := port.NewCells()
				n := extension.XnPdfName(d, v, out)
				val := cellText(out)
				ok(n == int32(len(val)) && val != "",
					fmt.Sprintf("/%s value %d is %q", name, v, val))
				ok(strings.Contains(where, val),
					fmt.Sprintf("/%s's value /%s is not in %s", name, val,
						label))
			}
		}
	}

	// -------------------------------------------- the binding-relative insets
	//
	// A recto's binding edge is its inline-START edge and a verso's its
	// inline-END edge, in every writing direction -- which is why the answer
	// takes no direction, and why a logical property cannot express it: the
	// logical axis is fixed for the document and this one flips every page.
	ok(extension.XnRecto(0) == 0, "page nought is a recto")
	ok(extension.XnRecto(-3) == 0, "a negative page is a recto")
	for page := int32(1); page <= 12; page++ {
		recto := page%2 == 1
		ok((extension.XnRecto(page) == 1) == recto,
			fmt.Sprintf("page %d is a recto: %d", page,
				extension.XnRecto(page)))
		inside := extension.XnInsideEdge(page)
		want := extension.XnEnd()
		if recto {
			want = extension.XnStart()
		}
		ok(inside == want,
			fmt.Sprintf("page %d's inside edge is %d", page, inside))
		ok(extension.XnOutsideEdge(page) != inside,
			fmt.Sprintf("page %d's two edges are the same", page))
		// The pair is the two edges and nothing else.
		ok(inside+extension.XnOutsideEdge(page) ==
			extension.XnStart()+extension.XnEnd(),
			fmt.Sprintf("page %d's edges are not a pair", page))
		// And the inset asked for on a side is the property that names it.
		in, out := int32(640), int32(1280)
		ok(extension.XnInset(page, in, out, inside) == in,
			fmt.Sprintf("page %d's inside inset is not the inside one", page))
		ok(extension.XnInset(page, in, out,
			extension.XnOutsideEdge(page)) == out,
			fmt.Sprintf("page %d's outside inset is not the outside one",
				page))
		// FACING PAGES MIRROR, which is the property the extension exists
		// for: a spread's two pages put their inside insets against each
		// other.
		if page+1 <= 12 {
			ok(extension.XnInsideEdge(page) !=
				extension.XnInsideEdge(page+1),
				fmt.Sprintf("pages %d and %d bind on the same side", page,
					page+1))
		}
	}

	// ----------------------------------------------------- the role mapping
	for role := int32(-2); role < int32(roles.RoTypes())+3; role++ {
		valid := role >= 0 && role < roles.RoTypes()
		ok((extension.XnRoleOk(role) == 1) == valid,
			fmt.Sprintf("role %d is allowed: %d", role,
				extension.XnRoleOk(role)))
		// With the flag off the author's value is not read at all.
		ok(extension.XnRoleOf(off, role, roles.RoDiv()) == roles.RoDiv(),
			fmt.Sprintf("role %d was taken with the flag off", role))
		want := roles.RoDiv()
		if valid {
			want = role
		}
		ok(extension.XnRoleOf(on, role, roles.RoDiv()) == want,
			fmt.Sprintf("role %d resolved to %d, not %d", role,
				extension.XnRoleOf(on, role, roles.RoDiv()), want))
	}

	// D1412: `-nome-pdf-role`'s value is the type's own ISO 32000-1 name,
	// exactly: every one of `nome.roles`' names reads back as its type, and
	// a folded, longer or shorter spelling as none.
	for role := int32(0); role < roles.RoTypes(); role++ {
		c := port.NewCells()
		roles.RoName(c, role)
		name := []byte{}
		for k := int32(1); k < port.CellsLen(c); k++ {
			name = append(name, byte(port.CellsAt(c, k)))
		}
		ok(extension.XnRoleNamed(name, 0, int32(len(name))) == role,
			fmt.Sprintf("%q does not name role %d", name, role))
		lower := []byte(strings.ToLower(string(name)))
		ok(extension.XnRoleNamed(lower, 0, int32(len(lower))) == roles.RoNone(),
			fmt.Sprintf("%q names a role", lower))
		long := append(append([]byte{}, name...), 'X')
		ok(extension.XnRoleNamed(long, 0, int32(len(long))) == roles.RoNone(),
			fmt.Sprintf("%q names a role", long))
		ok(extension.XnRoleNamed(name, 0, int32(len(name))-1) != role,
			fmt.Sprintf("a prefix of %q names it", name))
	}
	ok(extension.XnRoleNamed([]byte("x"), 0, 0) == roles.RoNone(), "an empty value names a role")

	// ------------------------------------- what two other modules also say
	//
	// These are not free-standing rows: they are the same fact another module
	// answers, and the gate is that the two cannot disagree.
	ok(extension.XnDuplexFlip(extension.XnDuplexShort()) ==
		impose.ImFlipShort(),
		"`duplex: flip-short-edge` is not `nome.impose`'s short-edge flip")
	ok(extension.XnDuplexFlip(extension.XnDuplexLong()) ==
		impose.ImFlipLong(),
		"`duplex: flip-long-edge` is not `nome.impose`'s long-edge flip")
	ok(extension.XnDuplexFlip(extension.XnDuplexSimplex()) == -1,
		"`simplex` is a flip")
	{
		uaClaim := conform.CnClaim(conform.CnNoPart(), conform.CnLevelB(), 1)
		plain := conform.CnClaim(conform.CnPdfa2(), conform.CnLevelA(), 0)
		needs := conform.CnRequires(uaClaim, conform.CnReqTitleDisplayed())
		ok(needs == 1, "PDF/UA stopped requiring the title to be displayed")
		ok(extension.XnTitleConflict(0, needs) == 1,
			"turning the title off under PDF/UA is not a conflict")
		ok(extension.XnTitleConflict(1, needs) == 0,
			"leaving the title on under PDF/UA is a conflict")
		ok(extension.XnTitleConflict(0,
			conform.CnRequires(plain, conform.CnReqTitleDisplayed())) == 0,
			"turning the title off without PDF/UA is a conflict")
	}

	total := pass + fail
	fmt.Printf("  %d names, %d descriptors, %d values\n", len(names),
		extension.XnDescriptors(), valueTotal())
	fmt.Printf("  extension: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}

func valueTotal() int32 {
	n := int32(0)
	for d := int32(0); d < extension.XnDescriptors(); d++ {
		n += extension.XnValueCount(d)
	}
	return n
}

// The descriptor names this gate knows to ask about. A descriptor the table
// has and this list does not is a failure above, which is the point: adding a
// row means saying so here too.
func candidates() []string {
	return []string{"page-layout", "page-mode", "non-full-screen-page-mode",
		"direction", "display-doc-title", "duplex", "print-scaling",
		"pick-tray-by-size", "num-copies", "hide-toolbar", "hide-menubar",
		"hide-window-ui", "fit-window", "center-window"}
}

// The two sections of the extract, with their whitespace removed -- the PDF's
// own text has spaces inside words ("Di splay one page at a time"), so a name
// is looked for in the concatenation rather than in the prose.
func sections(dir string) (string, string, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "test", "pdf",
		"iso32000-extract.txt"))
	if err != nil {
		return "", "", false
	}
	all := string(raw)
	// A section is a header line between two rules of `=`, then its pages up
	// to the next rule -- so the body starts after the rule BELOW the header.
	cut := func(from string) string {
		i := strings.Index(all, from)
		if i < 0 {
			return ""
		}
		rest := all[i:]
		k := strings.Index(rest, "======")
		if k < 0 {
			return ""
		}
		rest = rest[k:]
		k = strings.Index(rest, "\n")
		if k < 0 {
			return ""
		}
		rest = rest[k:]
		if j := strings.Index(rest, "======"); j >= 0 {
			rest = rest[:j]
		}
		return strings.Join(strings.Fields(rest), "")
	}
	catalog := cut("7.7.2 Document catalog and 7.7.3 Page tree  (pages")
	viewer := cut("12.2 Viewer preferences  (pages")
	if catalog == "" || viewer == "" {
		return "", "", false
	}
	return catalog, viewer, true
}
