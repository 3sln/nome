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
	"nome/cssvalues"
	"nome/custom"
	"nome/conds"
	"nome/dom"
	"nome/layers"
	"nome/media"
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
		Vw   int32             `json:"vw"`
		Vh   int32             `json:"vh"`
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
	// WHICH RULES THE CONDITIONS LET THROUGH, one cell per rule.
	applies *port.Cells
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

// text is the source behind a token range, as it was written.
func (b built) text(from, to int32) string {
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

// wide is which CSS-wide keyword the declaration's value is, or -1. Asked
// of `nome.values` rather than decoded here, because the empty value range a
// shorthand's omitted component carries is `initial` and four hosts should
// not each have to know that.
func (b built) wide(d int32) int32 {
	return values.DeclWide(b.src, b.toks,
		sheet.DeclAt(b.decls, d, sheet.DfValue()),
		sheet.DeclAt(b.decls, d, sheet.DfValueEnd()),
		sheet.DeclAt(b.decls, d, sheet.DfProp()))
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
		// ONE REGISTRY PER DOCUMENT, because `--a` in one sheet and `--a` in
		// another are one property -- D199's reason, for a different name.
		cnames, ctext := port.NewCells(), port.NewCells()
		lys := map[int32]*port.Cells{}
		lyText := map[int32]*port.Cells{}
		ords := map[int32]*port.Cells{}
		for _, s := range cs.Sheets {
			sb := []byte(s.CSS)
			b := built{sb, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells()}
			csstokens.CssTokenize(b.toks, sb)
			sheet.Build(b.rules, b.decls, b.sels, port.NewCells(),
				port.NewCells(), port.NewCells(), sb, b.toks)
			values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				b.rules, b.decls, sb, b.toks)
			// THE CUSTOM PROPERTIES GET THEIR KEYS, after the validity pass
			// so that a dropped declaration does not put a name in the
			// registry nothing can reach, and before the expansion because
			// a custom property is never a shorthand.
			custom.CpScan(cnames, ctext, b.decls, b.rules, sb, b.toks)
			// AND THEN THE SHORTHANDS, because a shorthand has no cascaded
			// value of its own -- it is turned into its longhands before
			// anything is collected. After the validity pass, so that an
			// invalid `margin` is dropped rather than spread over four
			// longhands.
			shorthand.ShExpand(b.rules, b.decls, port.NewCells(), b.toks,
				b.src, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells())
			b.applies = mark(b, cs.Vw, cs.Vh)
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
			if strings.HasPrefix(name, "--") {
				// A CUSTOM PROPERTY IS LOOKED UP IN THE REGISTRY, not the
				// table. A name nothing declared has no key, which is -1 and
				// reads as an unknown property -- correctly, since nothing
				// can have cascaded it.
				i := custom.CnFind(cnames, ctext, nb, 0, int32(len(nb)))
				if i < 0 {
					rows = append(rows, -1)
				} else {
					rows = append(rows, custom.CpKey(i))
				}
				continue
			}
			rows = append(rows, propname.PropertyRow(nb, 0, int32(len(nb))))
		}
		// EVERY CUSTOM PROPERTY IS COLLECTED, whether the case asks about it
		// or not, because a `var()` in any other declaration may read it.
		// The same shape as `bb absolute` always collecting `font-size`: a
		// style arena holding only what was asked about cannot answer a
		// question that reaches sideways.
		// ONCE EACH. A custom property the case asks about is already in
		// `rows`, so appending every one of them again put two rows in the
		// style arena for the same key -- which the walk survived by taking
		// the first and the index caught by taking the other. The arena's
		// contract is one row per key; this is what keeps it.
		collect := append([]int32{}, rows...)
		seenKey := map[int32]bool{}
		for _, r := range collect {
			seenKey[r] = true
		}
		for i := int32(0); i < custom.CnCount(cnames); i++ {
			if k := custom.CpKey(i); !seenKey[k] {
				seenKey[k] = true
				collect = append(collect, k)
			}
		}

		// EVERY ELEMENT, because inheritance reads across them.
		style := port.NewCells()
		styleIndex := port.NewCells()
		reg := port.NewCells()
		for _, e := range elements(nodes, root) {
			cand := port.NewCells()
			for i, s := range cs.Sheets {
				b := sheets[i]
				cascade.CcCollect(cand, b.rules, b.decls, b.sels, nodes, attrs,
					text, b.src, b.toks, port.NewCells(), b.owner,
					ords[originOf(s.Origin)], b.applies, e, docEl, slotof, reg, -1,
					int32(i), originOf(s.Origin), s.Ctx)
			}
			for _, row := range collect {
				// -1 IS THE ONLY KEY THAT MEANS NOTHING. A custom property's
				// key is negative too (see `nome.custom`), so `< 0` skipped
				// every one of them and no `--a` ever reached the arena.
				if row == -1 {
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
				// AND EACH LAYER'S OWN WINNER, which is the third kind and
				// is `revert-layer`'s. A layer is a RANK -- origin,
				// importance, context, tier and slot in one number -- so
				// "one row per layer" is one row per distinct rank, and
				// the candidate that is its own rank's winner is the one
				// to keep.
				for i := int32(0); i < cascade.CandCount(cand); i++ {
					if cascade.CandAt(cand, i, cascade.CfProp()) != row {
						continue
					}
					k := cascade.CandAt(cand, i, cascade.CfRank())
					if cascade.CcWinnerAt(cand, row, k) != i {
						continue
					}
					add(style, sheets, e, row,
						cascade.CandAt(cand, i, cascade.CfOrigin()), 2, i,
						cand)
				}
			}
		}
		// THE INDEX, BUILT ONCE THE ARENA IS FINISHED. It is an
		// optimisation and the scan is the definition, so the harness
		// asserts they agree rather than trusting the faster one.
		computed.SvIndex(style, styleIndex)
		if computed.SvAgree(style, styleIndex, port.NewCells(), nodes) != 1 {
			fmt.Printf("    %s: the style index and the scan disagree\n",
				cs.Name)
			os.Exit(1)
		}

		// SUBSTITUTION IS TEXT SURGERY AND IT IS THE HOST'S. A `var()` in one
		// sheet may name a custom property declared in another, so the
		// replacement tokens come from a different blob -- and a token record
		// is an offset into one. kin says which `var()`, what it names and
		// where its fallback is; this splices and re-tokenizes. Same division
		// as D190 and D208.
		//
		// THE DEPTH IS BOUNDED, because `--a: var(--b)` and `--b: var(--a)`
		// is legal CSS to write and must answer invalid rather than run
		// forever. CSS Variables calls a cycle invalid at computed-value
		// time, which is what the empty answer here means.
		var substitute func(el int32, src string, depth int) (string, bool)
		valueOf := func(el, row int32, depth int) (string, bool) {
			r := computed.CvSpecified(style, styleIndex, nodes, el, row)
			if r < 0 {
				return "", false
			}
			sh := sheets[computed.SvAt(style, r, computed.VfSheet())]
			d := computed.SvAt(style, r, computed.VfDecl())
			at := computed.SvAt(style, r, computed.VfEl())
			return substitute(at, sh.text(
				sheet.DeclAt(sh.decls, d, sheet.DfValue()),
				sheet.DeclAt(sh.decls, d, sheet.DfValueEnd())), depth)
		}
		substitute = func(el int32, src string, depth int) (string, bool) {
			if depth > 16 {
				return "", false
			}
			for {
				sb := []byte(src)
				toks := port.NewCells()
				csstokens.CssTokenize(toks, sb)
				n := port.CellsLen(toks)
				j := custom.VarAt(sb, toks, 0, n)
				if j < 0 {
					return src, true
				}
				shut := custom.VarFallbackEnd(toks, j, n)
				from := port.CellsAt(toks, j+1)
				to := port.CellsAt(toks, shut+1) + port.CellsAt(toks, shut+2)
				rep, ok := "", false
				if arg := custom.VarArg(toks, j, n); arg >= 0 {
					at := port.CellsAt(toks, arg+1)
					nb := []byte(src[at : at+port.CellsAt(toks, arg+2)])
					if i := custom.CnFind(cnames, ctext, nb, 0,
						int32(len(nb))); i >= 0 {
						rep, ok = valueOf(el, custom.CpKey(i), depth+1)
					}
				}
				if !ok || strings.TrimSpace(rep) == "" {
					// THE FALLBACK. CSS Variables uses it when the custom
					// property is missing or its value is the
					// guaranteed-invalid one.
					fb := custom.VarFallback(toks, j, n)
					if fb < 0 {
						return "", false
					}
					r2, ok2 := substitute(el, strings.TrimSpace(
						src[port.CellsAt(toks, fb+1):port.CellsAt(toks, shut+1)]),
						depth+1)
					if !ok2 {
						return "", false
					}
					rep = r2
				}
				src = src[:from] + rep + src[to:]
			}
		}

		for k, name := range names {
			row := rows[k]
			got := "?unknown property"
			if row >= 0 || custom.CpIsCustom(row) == 1 {
				r := computed.CvSpecified(style, styleIndex, nodes, el, row)
				switch {
				case r == computed.CvInitial():
					got = initialOf(row)
				default:
					sh := sheets[computed.SvAt(style, r, computed.VfSheet())]
					d := computed.SvAt(style, r, computed.VfDecl())
					at := computed.SvAt(style, r, computed.VfEl())
					raw := sh.text(
						sheet.DeclAt(sh.decls, d, sheet.DfValue()),
						sheet.DeclAt(sh.decls, d, sheet.DfValueEnd()))
					if out, ok := substitute(at, raw, 0); ok {
						got = out
					} else {
						got = "?invalid at computed-value time"
					}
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
		sheets[which].wide(decl), cascade.CandAt(cand, w, cascade.CfRank()))
}


// THE MEDIUM AND THE LENGTH CONTEXT a condition is asked against. A print
// engine's medium is fixed for a render, which is why `nome.conds` MARKS
// rather than prunes: the same parsed sheet is asked about a page and a
// screen, and SPEC 5.3 rule 7 caches the parsed form.
func medium(vw, vh int32) *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(name string, a, b int32) {
		nb := []byte(name)
		r := media.FeatureRow(nb, 0, int32(len(nb)))
		if r >= 0 {
			port.CellsSet(c, r*media.McStride(), a)
			port.CellsSet(c, r*media.McStride()+1, b)
		}
	}
	set("width", vw, 0)
	set("height", vh, 0)
	set("device-width", vw, 0)
	set("device-height", vh, 0)
	port.CellsSet(c, media.MediaTypeSlot(), media.McScreen())
	return c
}

// lengthContext is what a relative length in a condition resolves against:
// the INITIAL font size, because a condition is asked before there is an
// element to take one from.
func lengthContext() *port.Cells {
	c := port.NewCells()
	cssvalues.CtxFill(c, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	return c
}

// mark is `nome.conds` with its dozen scratch arenas supplied.
func mark(b built, vw, vh int32) *port.Cells {
	applies := port.NewCells()
	conds.CdMark(applies, b.rules, b.src, b.toks,
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		medium(vw, vh), lengthContext(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	return applies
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
