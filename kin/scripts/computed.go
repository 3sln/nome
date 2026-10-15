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
	"nome/conds"
	"nome/csstokens"
	"nome/custom"
	"nome/dom"
	"nome/layers"
	nomeapi "nome/nome"
	"nome/port"
	"nome/propname"
	"nome/sheet"
	"nome/shorthand"
	"nome/slots"
	"nome/substitute"
	"nome/tree"
	"nome/usedtext"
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
		// PSEUDO NAMES A PSEUDO-ELEMENT, and this gate cannot answer one: it
		// builds a stylesheet pipeline by hand rather than a `Document`, and a
		// pseudo-element's cascade is a DOCUMENT's arena -- one per code,
		// cascaded on demand (D773). So those cases are SKIPPED here and asked
		// by `bb driverdocs computed`, which has a document. D776.
		Pseudo string           `json:"pseudo"`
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
	skipped := 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		if cs.Pseudo != "" {
			skipped++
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
			// THE LEXICON, exactly as the hosts append it (see
			// `buildSheet` in host/go/nome): `nome.shorthand` reads text
			// the sheet may not contain out of the END of the blob, and
			// appending after tokenizing is what puts it there without
			// moving a byte the tokenizer already named.
			if shorthand.SynBase(sb) < 0 {
				for _, c := range shorthand.SynText {
					sb = append(sb, byte(c))
				}
				b.src = sb
			}
			sheet.Build(b.rules, b.decls, b.sels, port.NewCells(),
				port.NewCells(), port.NewCells(), sb, b.toks)
			// `@property` FIRST, before the validity pass: a descriptor is
			// not a property, so `check-sheet` drops `syntax`,
			// `initial-value` and `inherits` as unknown properties -- which
			// is right for a style rule and would leave nothing to register.
			custom.CpRegister(cnames, ctext, b.rules, b.decls, sb, b.toks)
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
			layers.LyScan(lys[o], lyText[o], b.owner, b.rules, sb, b.toks, -1)
			sheets = append(sheets, b)
		}
		for o, ly := range lys {
			layers.LyOrder(ly, ords[o])
		}
		// AND THE WHOLE CASCADE, BOTH WAYS (D1104): the hosts' full walk as
		// it was before HK.6 and `nome.cascadeloop`, every element and every
		// pseudo-element of the case's document, arena for arena.
		{
			var ws []cwSheet
			for i, s := range cs.Sheets {
				b := sheets[i]
				ws = append(ws, cwSheet{src: b.src, rules: b.rules,
					decls: b.decls, sels: b.sels, toks: b.toks, owner: b.owner,
					applies: b.applies, origin: originOf(s.Origin),
					ctx: s.Ctx, tree: -1})
			}
			loopAsked++
			if d := cwCompare(ws, ords, nodes, attrs, text, slotof,
				port.NewCells(), root); d != "" {
				fmt.Printf("  FAIL %s: nome.cascadeloop is not the full walk: %s\n",
					cs.Name, d)
				loopFail++
			}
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

		// AND EVERY COMPUTED VALUE, BOTH WAYS (D1106): `nome.substitute` against
		// the Go resolver every host ran before it, over `nome.cascadeloop`'s
		// arenas -- every element, every property the case asks, every custom
		// property and every slot of the computed-text table, on the element
		// and on each pseudo-element.
		{
			var ws []cwSheet
			for i, s := range cs.Sheets {
				b := sheets[i]
				ws = append(ws, cwSheet{src: b.src, rules: b.rules,
					decls: b.decls, sels: b.sels, toks: b.toks, owner: b.owner,
					applies: b.applies, origin: originOf(s.Origin),
					ctx: s.Ctx, tree: -1})
			}
			vrows := append([]int32{}, collect...)
			for s := int32(0); s < usedtext.UtSlotCount(); s++ {
				vrows = append(vrows, usedtext.UtSlotRow(s))
			}
			d, n := cmpValues(ws, ords, nodes, attrs, text, slotof, root,
				cnames, ctext, vrows)
			valueAsked += n
			if d != "" {
				fmt.Printf("  FAIL %s: nome.substitute is not the Go resolver: %s\n",
					cs.Name, d)
				valueFail++
			}
		}

		// EVERY ELEMENT, because inheritance reads across them.
		style := port.NewCells()
		styleIndex := port.NewCells()
		reg := port.NewCells()
		// THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH.
		// Both properties inherit, so this is a walk in document order with
		// the parent's answer standing when the element declares nothing.
		wmRow := propname.PropertyRow([]byte("writing-mode"), 0, 12)
		dirRow := propname.PropertyRow([]byte("direction"), 0, 9)
		wmOf := map[int32]int32{}
		dirOf := map[int32]int32{}
		for _, e := range elements(nodes, root) {
			cand := port.NewCells()
			for i, s := range cs.Sheets {
				b := sheets[i]
				cascade.CcCollect(cand, b.rules, b.decls, b.sels, nodes, attrs,
					text, b.src, b.toks, port.NewCells(), b.owner,
					ords[originOf(s.Origin)], b.applies, e, docEl, slotof, reg, -1,
					int32(i), originOf(s.Origin), s.Ctx)
			}
			// THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing
			// and says something: an inline declaration wins its tier on the
			// style BIT rather than on the row index, so putting it where the
			// index most favours it is the arrangement that would hide a
			// missing bit. This gate builds its own candidate arena, so the
			// engine collecting one says nothing about it. D570.
			if is := inlineStyleOf(nodes, attrs, text, e); is != nil {
				sheets = append(sheets, built{is.Src, is.Rules, is.Decls,
					is.Sels, is.Toks, is.Owner, is.Applies})
				cascade.CcInline(cand, is.Rules, is.Decls, is.At,
					int32(len(sheets)-1), 0)
			}
			// THE THIRD AND LAST CASCADE SITE. A gate that does not fold
			// can pass on a document the ENGINE answers differently, which
			// is D562's lesson stated the other way round: three sites
			// build their own candidate arena, so all three fold or the
			// set is not closed. D563.
			parent := dom.NodeAt(nodes, e, dom.NfParent())
			mode, dir := wmOf[parent], dirOf[parent]
			if w := cascade.CcWinner(cand, wmRow); w >= 0 {
				mode = wmCode(sheets[cascade.CandAt(cand, w,
					cascade.CfSheet())].value(cascade.CandAt(cand, w,
					cascade.CfDecl())))
			}
			if w := cascade.CcWinner(cand, dirRow); w >= 0 {
				dir = dirCode(sheets[cascade.CandAt(cand, w,
					cascade.CfSheet())].value(cascade.CandAt(cand, w,
					cascade.CfDecl())))
			}
			wmOf[e], dirOf[e] = mode, dir
			cascade.CcFoldLogical(cand, mode, dir)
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
		if computed.SvAgree(style, styleIndex, port.NewCells(), cnames,
			nodes) != 1 {
			fmt.Printf("    %s: the style index and the scan disagree\n",
				cs.Name)
			os.Exit(1)
		}

		resolve := nomeapi.ResolverFor(style, styleIndex, nodes, cnames, ctext,
			func(which, decl int32) string {
				sh := sheets[which]
				return sh.text(
					sheet.DeclAt(sh.decls, decl, sheet.DfValue()),
					sheet.DeclAt(sh.decls, decl, sheet.DfValueEnd()))
			},
			// NO COERCION HERE. A registered custom property's computed
			// value depends on its syntax and a `<length>` computes to an
			// absolute length -- which wants a length context per element,
			// and this gate is the SPECIFIED-value gate and has none. It
			// sees the value as written; `bb absolute` is where the
			// coercion is asked.
			nil)

		for k, name := range names {
			row := rows[k]
			// THE EMPTY STRING AND NOT A SENTINEL, which is SPEC 8.1's
			// rule and was this harness's invention before it was:
			// `value` answers TEXT, so "there is no value" is no text.
			// A sentinel would be a value the engine had to reserve, and
			// it was also the last thing `bb driverdocs computed` had to
			// excuse -- the corpus recorded a HARNESS spelling where the
			// engine answered "". D618.
			got := ""
			if row >= 0 || custom.CpIsCustom(row) == 1 {
				if v := resolve(el, row, 0); v.Initial {
					got = initialOf(row)
				} else {
					got = v.Text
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
	if skipped > 0 {
		fmt.Printf("    %d cases name a pseudo-element, which wants a"+
			" Document -- `bb driverdocs computed` asks those\n", skipped)
	}
	total := pass + fail
	fmt.Printf("  computed: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	fmt.Printf("  %d case documents cascaded both ways\n", loopAsked)
	fmt.Printf("  %d computed values resolved both ways\n", valueAsked)
	if valueFail > 0 {
		fmt.Printf("  FAIL %d cases' nome.substitute answers are not the Go resolver's\n", valueFail)
	} else {
		fmt.Println("  ok   nome.substitute is the Go resolver on every case, element and pseudo-elements")
	}
	if loopFail > 0 {
		fmt.Printf("  FAIL %d cases' nome.cascadeloop arenas are not the full walk's\n", loopFail)
	} else {
		fmt.Println("  ok   nome.cascadeloop is the full walk on every case, element and pseudo-elements")
	}
	if fail > 0 || loopFail > 0 || valueFail > 0 {
		os.Exit(1)
	}
}

// loopAsked and loopFail count the cases cascaded both ways, and those whose
// arenas differ (D1104).
var loopAsked, loopFail int

// valueAsked and valueFail count the computed values resolved both ways, and
// the cases where kin and the Go resolver disagree (D1106).
var valueAsked, valueFail int

// cmpValues resolves every element's and pseudo-element's value for `rows`
// through `nome.substitute` and through the Go resolver every host ran
// before D1106 (`kin/scripts/substitute.go`, and the pseudo-element path
// `oldPseudo` restates from the hosts' document.go), over the arenas
// `nome.cascadeloop` leaves. Answers the first difference, or "", and how
// many were asked.
func cmpValues(ws []cwSheet, ords map[int32]*port.Cells, nodes, attrs, text,
	slotof *port.Cells, root int32, cnames, ctext *port.Cells,
	rows []int32) (string, int) {
	inline, inlineEl := cwInlineOf(nodes, attrs, text, root)
	l := cwLoopRun(ws, inline, inlineEl, ords, nodes, attrs, text, slotof,
		port.NewCells(), root)
	all := append(append([]cwSheet{}, ws...), inline...)
	old := nomeapi.ResolverFor(l.style, l.index, nodes, cnames, ctext,
		func(which, decl int32) string { return cwDeclText(all[which], decl) },
		nil)
	out, info := port.NewBytes(), port.NewCells()
	asked := 0
	for _, el := range cwElements(nodes, root) {
		for _, r := range rows {
			if r == -1 {
				continue
			}
			v := old(el, r, 0)
			got := substitute.SuValue(l.style, l.index, nodes, cnames, ctext,
				l.cdt, l.c[3], l.c[4], el, r, 0, out, info)
			asked++
			if v.Initial != (got == 0) {
				return fmt.Sprintf("element %d row %d: Go initial %v, kin %d", el,
					r, v.Initial, got), asked
			}
			if !v.Initial && (v.Text != string(out.V) ||
				v.At != port.CellsAt(info, 0) || v.Row != port.CellsAt(info, 1)) {
				return fmt.Sprintf("element %d row %d: Go %q at %d row %d, kin %q at %d row %d",
					el, r, v.Text, v.At, v.Row, string(out.V),
					port.CellsAt(info, 0), port.CellsAt(info, 1)), asked
			}
		}
		for _, code := range cwPseudos {
			o := oldPseudo{ps: l.pseudo[code], all: all, nodes: nodes,
				cnames: cnames, ctext: ctext, res: old}
			for _, r := range rows {
				if r == -1 {
					continue
				}
				t, ok := o.resolve(el, r, 0)
				got := substitute.SuPseudoResolve(l.style, l.index, nodes, cnames,
					ctext, l.cdt, l.c[3], l.c[4], l.pseudo[code], code, el, r, 0,
					out)
				asked++
				if ok != (got == 1) || (ok && t != string(out.V)) {
					return fmt.Sprintf("pseudo %d element %d row %d: Go %q %v, kin %q %d",
						code, el, r, t, ok, string(out.V), got), asked
				}
			}
		}
	}
	return "", asked
}

// oldPseudo is the hosts' pseudo-element path before D1106, as Go's
// document.go wrote it: `pseudoResolve`, `pseudoText`, `inheritedInto`,
// `outerValue`, `initialInto`.
type oldPseudo struct {
	ps                   *port.Cells
	all                  []cwSheet
	nodes, cnames, ctext *port.Cells
	res                  func(el, row int32, depth int) nomeapi.Resolved
}

func (o oldPseudo) resolve(el, row int32, depth int) (string, bool) {
	if depth > 32 {
		return "", false
	}
	own := computed.SvFind(o.ps, port.NewCells(), el, row, 0, 1)
	if own < 0 {
		return o.inherited(el, row, depth)
	}
	switch computed.SvAt(o.ps, own, computed.VfWide()) {
	case values.WkInitial():
		return o.initial(row)
	case values.WkInherit():
		return o.outer(el, row, depth)
	case values.WkUnset():
		return o.inherited(el, row, depth)
	case values.WkRevert(), values.WkRevertLayer():
		r := computed.CvSpecified(o.ps, port.NewCells(), o.cnames, o.nodes, el,
			row)
		if r >= 0 && computed.SvAt(o.ps, r, computed.VfEl()) == el && r != own {
			return o.text(el, r, depth)
		}
		return o.inherited(el, row, depth)
	}
	return o.text(el, own, depth)
}

func (o oldPseudo) text(el, r int32, depth int) (string, bool) {
	raw := cwDeclText(o.all[computed.SvAt(o.ps, r, computed.VfSheet())],
		computed.SvAt(o.ps, r, computed.VfDecl()))
	if !nomeapi.HasVar(raw) {
		return raw, true
	}
	sub := nomeapi.Substituter(o.cnames, o.ctext,
		func(_, row int32, depth int) (string, bool) {
			return o.resolve(el, row, depth)
		})
	out, ok := sub(el, raw, depth)
	prop := computed.SvAt(o.ps, r, computed.VfProp())
	if !ok {
		return o.inherited(el, prop, depth)
	}
	if custom.CpIsCustom(prop) != 1 &&
		nomeapi.CheckText(prop, out) == values.VrInvalid() {
		return o.inherited(el, prop, depth)
	}
	return out, true
}

func (o oldPseudo) inherited(el, prop int32, depth int) (string, bool) {
	if custom.CpIsCustom(prop) == 1 || propname.Inherits(prop) == 1 {
		return o.outer(el, prop, depth)
	}
	return o.initial(prop)
}

func (o oldPseudo) outer(el, prop int32, depth int) (string, bool) {
	v := o.res(el, prop, depth)
	if v.Initial {
		return o.initial(prop)
	}
	return v.Text, true
}

func (o oldPseudo) initial(prop int32) (string, bool) {
	if custom.CpIsCustom(prop) == 1 {
		return nomeapi.RegisteredInitial(o.cnames, o.ctext, prop)
	}
	at, span := propname.InitialAt(prop), propname.InitialLen(prop)
	var b []byte
	for i := at; i < at+span; i++ {
		b = append(b, byte(propname.InitialChar(i)))
	}
	return string(b), true
}

func add(style *port.Cells, sheets []built, el, row, origin, overall,
	w int32, cand *port.Cells) {
	which := cascade.CandAt(cand, w, cascade.CfSheet())
	decl := cascade.CandAt(cand, w, cascade.CfDecl())
	computed.SvAdd(style, el, row, origin, overall, which, decl,
		sheets[which].wide(decl), cascade.CandAt(cand, w, cascade.CfRank()))
}

// mark is `nome.conds` with its dozen scratch arenas supplied.
func mark(b built, vw, vh int32) *port.Cells {
	applies := port.NewCells()
	conds.CdMark(applies, b.rules, b.src, b.toks,
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		medium(vw, vh), lengthContext(vw, vh),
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
