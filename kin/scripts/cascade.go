package main

// Does nome cascade the way CSS Cascading 4 §6.1 sorts?
//
// A case is a document, a list of stylesheets each with an ORIGIN and an
// encapsulation CONTEXT, one element, and what each named property should end
// up as. The harness collects the candidates sheet by sheet -- in the order
// the case lists them, because that is what makes the row index the order of
// appearance -- and then asks for the winner.
//
// WHAT IT PRINTS IS THE WINNING DECLARATION'S VALUE, read back out of the
// sheet it came from. A winner reported as a row index would be a test of
// this harness's bookkeeping; a value is a test of the cascade.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/cascade"
	"nome/csstokens"
	"nome/cssvalues"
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

// built is one stylesheet, kept because a winner names the sheet it came from
// and the harness has to be able to look there.
type built struct {
	src   []byte
	rules *port.Cells
	decls *port.Cells
	sels  *port.Cells
	toks  *port.Cells
	// WHICH LAYER EACH RULE IS IN, per sheet, because a rule index is per
	// sheet. The registry the indices point into is per ORIGIN.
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

// value is the declaration's value, as it was written -- and it is a WALK
// over the tokens rather than one byte span, which it used to be.
//
// A SHORTHAND MAY LEAVE A VALUE THAT HAS NO CONTIGUOUS SOURCE TEXT.
// `border-radius: 1px 2px / 8px 9px` gives `border-top-left-radius` the
// tokens `1px` and `8px`, which are not adjacent in the stylesheet and are
// COPIES appended to the end of the token arena (see `nome.shorthand`). Taking
// the first token's start to the last token's end spans everything written
// between them, so this walks instead: each token contributes its own bytes,
// and a SPACE is written wherever two tokens are not adjacent in the source,
// which is exactly the seam where a copy was made. For a range that was never
// copied every token abuts the next and the original text comes back
// unchanged, whitespace and all.
func (b built) value(d int32) string {
	from := sheet.DeclAt(b.decls, d, sheet.DfValue())
	to := sheet.DeclAt(b.decls, d, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	var sb strings.Builder
	var prevEnd int32 = -1
	for i := from; i < to; i += 3 {
		if port.CellsAt(b.toks, i) >= 25 {
			continue
		}
		at := port.CellsAt(b.toks, i+1)
		span := port.CellsAt(b.toks, i+2)
		if prevEnd >= 0 && at != prevEnd {
			sb.WriteByte(' ')
		}
		sb.Write(b.src[at : at+span])
		prevEnd = at + span
	}
	return strings.TrimSpace(sb.String())
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "cascade.json"))
	if err != nil {
		fmt.Println("  SKIP cascade.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP cascade.json unreadable")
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
		el := byId(nodes, attrs, text, root, cs.On)
		if el < 0 {
			fail++
			fmt.Printf("    %s: no #%s\n", cs.Name, cs.On)
			continue
		}
		docEl := docElement(nodes, root)

		var sheets []built
		cand := port.NewCells()
		reg := port.NewCells()

		// ONE LAYER REGISTRY PER ORIGIN, because two author sheets that both
		// say `@layer a` mean the same layer. So every sheet is parsed and
		// scanned first, and only then is anything collected: a layer's slot
		// is not known until every sheet that might name it has been read.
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
			// PRUNED BEFORE IT IS CASCADED. A declaration whose value its
			// property cannot take was dropped at parse time (D175), and a
			// cascade that saw one would let it win -- which is what the
			// `an invalid declaration never applies` case is for.
			values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				b.rules, b.decls, sb, b.toks)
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
		for i, s := range cs.Sheets {
			o := originOf(s.Origin)
			b := sheets[i]
			cascade.CcCollect(cand, b.rules, b.decls, b.sels, nodes, attrs,
				text, b.src, b.toks, port.NewCells(), b.owner, ords[o], b.applies, el,
				docEl, slotof, reg, -1, int32(i), o, s.Ctx)
		}

		// THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing and
		// says something: an inline declaration wins its tier on the style
		// bit rather than on the row index, so putting it where the index
		// most favours it is the arrangement that would hide a missing bit.
		// `an inline style loses to an important rule` is the case that then
		// has to pass anyway.
		if v := attrOf(nodes, attrs, text, el, "style"); v != "" {
			ab := []byte(v)
			b := built{ab, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells()}
			csstokens.CssTokenize(b.toks, ab)
			at := sheet.BuildStyle(b.rules, b.decls, b.sels, port.NewCells(),
				port.NewCells(), port.NewCells(), ab, b.toks)
			values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				b.rules, b.decls, ab, b.toks)
			sheets = append(sheets, b)
			cascade.CcInline(cand, b.rules, b.decls, at,
				int32(len(sheets)-1), 0)
		}

		var names []string
		for k := range cs.Want {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			nb := []byte(name)
			row := propname.PropertyRow(nb, 0, int32(len(nb)))
			got := ""
			if w := cascade.CcWinner(cand, row); w >= 0 {
				which := cascade.CandAt(cand, w, cascade.CfSheet())
				got = sheets[which].value(cascade.CandAt(cand, w, cascade.CfDecl()))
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
	fmt.Printf("  cascade: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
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

func str(c *port.Cells, at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

func attrOf(nodes, attrs, text *port.Cells, el int32, want string) string {
	for a := dom.NodeAt(nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
		if str(text, dom.AttrAt(attrs, a, dom.AfName()),
			dom.AttrAt(attrs, a, dom.AfNameSpan())) == want {
			return str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan()))
		}
	}
	return ""
}

func byId(nodes, attrs, text *port.Cells, root int32, want string) int32 {
	found := int32(-1)
	var walk func(int32)
	walk = func(n int32) {
		if found >= 0 {
			return
		}
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
				if str(text, dom.AttrAt(attrs, a, dom.AfName()),
					dom.AttrAt(attrs, a, dom.AfNameSpan())) != "id" {
					continue
				}
				if str(text, dom.AttrAt(attrs, a, dom.AfValue()),
					dom.AttrAt(attrs, a, dom.AfValueSpan())) == want {
					found = n
					return
				}
			}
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
	return found
}
