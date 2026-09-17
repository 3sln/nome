package main

// Does nome resolve a specified value the way CSS Cascade 5 §7 says?
//
// A case is a document, a list of stylesheets each with an ORIGIN and an
// encapsulation CONTEXT, one element, and what each named property's SPECIFIED
// VALUE should be. The answer is either a declaration -- printed as the CSS
// that was written -- or the property's initial value, printed as the property
// table spells it.
//
// THE CASCADE RUNS FOR EVERY ELEMENT, not only the one being asked about,
// because inheritance reads across elements. That is the shape a real engine
// has too: cascade top-down, then resolve. Here it is one pass over every
// element in the document collecting the winner per property per origin, and
// then one walk per property.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/cascade"
	"nome/computed"
	"nome/csstokens"
	"nome/dom"
	"nome/layers"
	"nome/port"
	"nome/propname"
	"nome/sheet"
	"nome/shorthand"
	"nome/slots"
	"nome/tree"
	"nome/values"
)

type corpus struct {
	Cases []struct {
		Name   string `json:"name"`
		HTML   string `json:"html"`
		Sheets []struct {
			CSS    string `json:"css"`
			Origin string `json:"origin"`
			Ctx    int32  `json:"ctx"`
		} `json:"sheets"`
		On   string            `json:"on"`
		Want map[string]string `json:"want"`
	} `json:"cases"`
}

type built struct {
	src   []byte
	rules *port.Cells
	decls *port.Cells
	sels  *port.Cells
	toks  *port.Cells
	owner *port.Cells
}

func originOf(name string) int32 {
	switch name {
	case "ua":
		return cascade.OrUa()
	case "user":
		return cascade.OrUser()
	}
	return cascade.OrAuthor()
}

// value is the declaration's value as it was written, from the first token of
// the range to the end of the last, trimmed.
func (b built) value(d int32) string {
	from := sheet.DeclAt(b.decls, d, sheet.DfValue())
	to := sheet.DeclAt(b.decls, d, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	start := port.CellsAt(b.toks, from+1)
	var end int32 = start
	for i := from; i < to; i += 3 {
		if port.CellsAt(b.toks, i) >= 25 {
			continue
		}
		e := port.CellsAt(b.toks, i+1) + port.CellsAt(b.toks, i+2)
		if e > end {
			end = e
		}
	}
	return strings.TrimSpace(string(b.src[start:end]))
}

// wide is which CSS-wide keyword the declaration's value is, or -1. Decoded
// here, once, because `nome.computed` stores it rather than re-reading bytes.
func (b built) wide(d int32) int32 {
	from := sheet.DeclAt(b.decls, d, sheet.DfValue())
	to := sheet.DeclAt(b.decls, d, sheet.DfValueEnd())
	if from >= to {
		return -1
	}
	// The first non-whitespace, non-comment token, and only if it is the only
	// one -- `inherit red` is not a wide keyword, it is invalid.
	var first int32 = -1
	count := 0
	for i := from; i < to; i += 3 {
		k := port.CellsAt(b.toks, i)
		if k == csstokens.CtWhitespace() || k == csstokens.CtComment() {
			continue
		}
		if first < 0 {
			first = i
		}
		count++
	}
	if first < 0 || count != 1 {
		return -1
	}
	return values.WhichWide(b.src, b.toks, first)
}

// initialOf is the property's initial value, as the property table spells it.
func initialOf(row int32) string {
	at, span := propname.InitialAt(row), propname.InitialLen(row)
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteByte(byte(propname.InitialChar(i)))
	}
	return sb.String()
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "computed.json"))
	if err != nil {
		fmt.Println("  SKIP computed.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP computed.json unreadable")
		return
	}
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		hb := []byte(cs.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		slotof := port.NewCells()
		root := tree.Build(hb, nodes, attrs, text, port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells())
		slots.Assign(slotof, nodes, attrs, text)
		el := byID(nodes, attrs, text, root, cs.On)
		if el < 0 {
			fail++
			fmt.Printf("    %s: no #%s\n", cs.Name, cs.On)
			continue
		}
		docEl := docElement(nodes, root)

		var sheets []built
		lys := map[int32]*port.Cells{}
		lyText := map[int32]*port.Cells{}
		ords := map[int32]*port.Cells{}
		for _, s := range cs.Sheets {
			sb := []byte(s.CSS)
			b := built{sb, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells()}
			csstokens.CssTokenize(b.toks, sb)
			sheet.Build(b.rules, b.decls, b.sels, port.NewCells(),
				port.NewCells(), port.NewCells(), sb, b.toks)
			values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				b.rules, b.decls, sb, b.toks)
			// AND THEN THE SHORTHANDS, because a shorthand has no cascaded
			// value of its own -- it is turned into its longhands before
			// anything is collected. After the validity pass, so that an
			// invalid `margin` is dropped rather than spread over four
			// longhands.
			shorthand.ShExpand(b.rules, b.decls, port.NewCells(), b.toks)
			o := originOf(s.Origin)
			if lys[o] == nil {
				lys[o], lyText[o], ords[o] = port.NewCells(), port.NewCells(),
					port.NewCells()
			}
			layers.LyScan(lys[o], lyText[o], b.owner, b.rules, sb, b.toks)
			sheets = append(sheets, b)
		}
		for o, ly := range lys {
			layers.LyOrder(ly, ords[o])
		}

		var names []string
		for k := range cs.Want {
			names = append(names, k)
		}
		sort.Strings(names)
		var rows []int32
		for _, name := range names {
			nb := []byte(name)
			rows = append(rows, propname.PropertyRow(nb, 0, int32(len(nb))))
		}

		// EVERY ELEMENT, because inheritance reads across them.
		style := port.NewCells()
		reg := port.NewCells()
		for _, e := range elements(nodes, root) {
			cand := port.NewCells()
			for i, s := range cs.Sheets {
				b := sheets[i]
				cascade.CcCollect(cand, b.rules, b.decls, b.sels, nodes, attrs,
					text, b.src, b.toks, port.NewCells(), b.owner,
					ords[originOf(s.Origin)], e, docEl, slotof, reg, -1,
					int32(i), originOf(s.Origin), s.Ctx)
			}
			for _, row := range rows {
				if row < 0 {
					continue
				}
				// The cascade's winner, and then each origin's own winner --
				// the second kind exists only so `revert` can roll back.
				if w := cascade.CcWinner(cand, row); w >= 0 {
					add(style, sheets, e, row,
						cascade.CandAt(cand, w, cascade.CfOrigin()), 1, w, cand)
				}
				for o := int32(0); o <= cascade.OrAuthor(); o++ {
					if w := cascade.CcWinnerIn(cand, row, o); w >= 0 {
						add(style, sheets, e, row, o, 0, w, cand)
					}
				}
			}
		}

		for k, name := range names {
			row := rows[k]
			got := "?unknown property"
			if row >= 0 {
				r := computed.CvSpecified(style, nodes, el, row)
				switch {
				case r == computed.CvInitial():
					got = initialOf(row)
				case r == computed.CvUnresolved():
					got = "?unresolved"
				default:
					got = sheets[computed.SvAt(style, r, computed.VfSheet())].
						value(computed.SvAt(style, r, computed.VfDecl()))
				}
			}
			if got == cs.Want[name] {
				pass++
				continue
			}
			fail++
			if verbose == "-v" {
				fmt.Printf("    %s: %s\n      want %q\n      got  %q\n",
					cs.Name, name, cs.Want[name], got)
			}
		}
	}
	total := pass + fail
	fmt.Printf("  computed: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func add(style *port.Cells, sheets []built, el, row, origin, overall,
	w int32, cand *port.Cells) {
	which := cascade.CandAt(cand, w, cascade.CfSheet())
	decl := cascade.CandAt(cand, w, cascade.CfDecl())
	computed.SvAdd(style, el, row, origin, overall, which, decl,
		sheets[which].wide(decl))
}

func docElement(nodes *port.Cells, root int32) int32 {
	for c := dom.FirstChild(nodes, root); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
			return c
		}
	}
	return root
}

// elements is every element of the document, shadow trees included, in
// document order -- which is the order a real engine would cascade them in.
func elements(nodes *port.Cells, root int32) []int32 {
	var out []int32
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			out = append(out, n)
		}
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			for c := dom.FirstChild(nodes, sh); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
				walk(c)
			}
		}
		for c := dom.FirstChild(nodes, n); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(root)
	return out
}

func str(c *port.Cells, at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

func byID(nodes, attrs, text *port.Cells, root int32, want string) int32 {
	for _, e := range elements(nodes, root) {
		for a := dom.NodeAt(nodes, e, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
			if str(text, dom.AttrAt(attrs, a, dom.AfName()),
				dom.AttrAt(attrs, a, dom.AfNameSpan())) != "id" {
				continue
			}
			if str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan())) == want {
				return e
			}
		}
	}
	return -1
}
