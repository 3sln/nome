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
	"strconv"
	"strings"

	"nome/cascade"
	"nome/conds"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/dom"
	"nome/layers"
	"nome/pagectx"
	"nome/pagesize"
	"nome/port"
	"nome/propname"
	"nome/selectors"
	"nome/sheet"
	"nome/shorthand"
	"nome/slots"
	"nome/tree"
	"nome/values"
	"nome/wm"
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
		// WHICH PSEUDO-ELEMENT THE CASE IS ABOUT (D732), by name and empty
		// for the element itself: the cascade runs per element AND per
		// pseudo-element, so a case that says `before` is asking what
		// `p::before`'s declarations are.
		Pseudo string `json:"pseudo"`
	} `json:"cases"`
}

// wmCode and dirCode are `wmkeyword.go`'s, the file `bb absolute` and
// `bb computed` share -- this gate kept a third copy of the spelling until D864.

// pseudoCode maps a case's `pseudo` name to `nome.selectors`' code, or -1 for
// the element itself. An unknown name is a fault in the corpus rather than a
// missing feature, so it stops the run.
func pseudoCode(name string) int32 {
	switch name {
	case "":
		return -1
	case "before":
		return selectors.PsBefore()
	case "after":
		return selectors.PsAfter()
	case "marker":
		return selectors.PsMarker()
	case "first-line":
		return selectors.PsFirstLine()
	case "first-letter":
		return selectors.PsFirstLetter()
	case "footnote-call":
		return selectors.PsFootnoteCall()
	case "footnote-marker":
		return selectors.PsFootnoteMarker()
	}
	fmt.Printf("  FAIL a case names the pseudo-element %q, which is not one\n",
		name)
	os.Exit(1)
	return -1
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

// sheetIn is one stylesheet as a corpus names it.
type sheetIn struct {
	css, origin string
	ctx         int32
	// TREE is the shadow root the sheet was written in, or -1 for the
	// document -- the engine's `Sheet.Tree`, which `sel-reach` asks (D860).
	tree int32
}

// buildSheets is the whole parse path, in the order the engine runs it:
// tokenize, build, drop the invalid declarations, expand the shorthands, scan
// the layers -- and only then is anything collected, because a layer's slot is
// not known until every sheet that might name it has been read. Answers the
// built sheets and the layer order per ORIGIN.
//
// IT IS SHARED WITH THE PAGE CONTEXT (D710), which needs the same path and no
// document at all: an `@page` rule's declarations are validated, expanded and
// layered exactly as a style rule's are.
func buildSheets(ins []sheetIn, vw, vh int32) ([]built, map[int32]*port.Cells) {
	var sheets []built
	lys := map[int32]*port.Cells{}
	lyText := map[int32]*port.Cells{}
	ords := map[int32]*port.Cells{}
	for _, s := range ins {
		sb := []byte(s.css)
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
		b.applies = mark(b, vw, vh)
		o := originOf(s.origin)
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
	return sheets, ords
}

// --- the page context (D710). css-page-3 §4.4 cascades the declarations of the
// `@page` rules that match one PAGE, and a page is not an element: there is no
// document, no selector to match and no inline style. What there is instead is
// five facts -- a name and where the page falls -- and a specificity made of
// three counts.

type pageCorpus struct {
	Cases []struct {
		Name   string `json:"name"`
		Sheets []struct {
			CSS    string `json:"css"`
			Origin string `json:"origin"`
		} `json:"sheets"`
		Page struct {
			Name  string `json:"name"`
			First int32  `json:"first"`
			Blank int32  `json:"blank"`
			Left  int32  `json:"left"`
			Right int32  `json:"right"`
		} `json:"page"`
		Want     map[string]string `json:"want"`
		Box      string            `json:"box"`
		Pagesize *struct {
			Kind      string `json:"kind"`
			Width     int32  `json:"width"`
			Height    int32  `json:"height"`
			Landscape int32  `json:"landscape"`
		} `json:"pagesize"`
		Used *struct {
			Axis   string `json:"axis"`
			Width  int32  `json:"width"`
			Height int32  `json:"height"`
			Size   string `json:"size"`
			Want   struct {
				Start int32 `json:"start"`
				Size  int32 `json:"size"`
				End   int32 `json:"end"`
				Block int32 `json:"block"`
			} `json:"want"`
		} `json:"used"`
	} `json:"cases"`
}

// THE SIXTEEN MARGIN BOXES, in css-page-3 §3.1's own order: start with
// @top-left-corner and go clockwise. The harness spells them out where the
// module DERIVES them from seven words, so the two are independent statements
// of the same list and a case that names a box checks both.
var marginBoxes = []string{
	"top-left-corner", "top-left", "top-center", "top-right",
	"top-right-corner", "right-top", "right-middle", "right-bottom",
	"bottom-right-corner", "bottom-right", "bottom-center", "bottom-left",
	"bottom-left-corner", "left-bottom", "left-middle", "left-top",
}

// and the spellings that are NOT one of the sixteen, which the structure
// refuses rather than a list: a place that is not on that side, a corner that
// is not spelled side-first, a word on its own, and one too many.
var notMarginBoxes = []string{
	"top-middle", "left-center", "bottom-middle", "right-center",
	"left-top-corner", "top-center-corner", "top-middle-corner",
	"right-top-corner", "bottom-center-corner", "bottom-middle-corner",
	"left-bottom-corner", "corner", "top", "center", "top-left-center",
	"top-left-corner-corner", "page", "top-lefty", "toplef",
}

func boxIndex(name string) int32 {
	for i, n := range marginBoxes {
		if n == name {
			return int32(i)
		}
	}
	return -1
}

// boxOf asks the module which box an `@name` is, by tokenizing the at-keyword
// on its own -- which is what a stylesheet hands it and is the only input it
// takes.
func boxOf(name string) int32 {
	src := []byte("@" + name)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, src)
	return pagectx.PcxBox(src, toks, 0)
}

// pageCases is the page half of the gate: the same parse path, `pcx-collect`
// instead of `cc-collect`, and the same `cc-winner` answering.
func pageCases(dir, filter, verbose string, vw, vh int32) (int, int) {
	raw, err := os.ReadFile(filepath.Join(dir, "page.json"))
	if err != nil {
		fmt.Println("  SKIP page.json missing")
		return 0, 0
	}
	var c pageCorpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  FAIL page.json unreadable")
		return 0, 1
	}
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		var ins []sheetIn
		for _, s := range cs.Sheets {
			ins = append(ins, sheetIn{s.CSS, s.Origin, 0, -1})
		}
		sheets, ords := buildSheets(ins, vw, vh)
		cand := port.NewCells()
		// ONE SCRATCH ARENA FOR THE COMPILED SELECTORS, shared across sheets
		// and rules, which is the module's own contract: `pm-compile` empties
		// it and it never holds two rules' preludes at once.
		sels := port.NewCells()
		pb := []byte(cs.Page.Name)
		// A CASE MAY NAME A MARGIN BOX, and then it is that box's context
		// being cascaded rather than the page box's -- §5.1's sixteen
		// at-rules, each of which is a context of its own.
		box := int32(-1)
		if cs.Box != "" {
			box = boxIndex(cs.Box)
			if box < 0 {
				fail++
				fmt.Printf("    %s: %q is not a page-margin box\n", cs.Name,
					cs.Box)
				continue
			}
		}
		for i, s := range ins {
			o := originOf(s.origin)
			b := sheets[i]
			pagectx.PcxCollectIn(cand, b.rules, b.decls, sels, b.owner,
				ords[o], b.applies, b.src, b.toks, pb, 0, int32(len(pb)),
				cs.Page.First, cs.Page.Blank, cs.Page.Left, cs.Page.Right,
				int32(i), o, box)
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
				got = sheets[which].value(cascade.CandAt(cand, w,
					cascade.CfDecl()))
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

		// AND §7.1's `size`, which is a DESCRIPTOR and not a property: it has
		// no row in the property table, so its candidates land in the -1
		// bucket and a size case declares no other unknown name. What the
		// cascade hands over is a token range, and `pcx-size` is the grammar.
		if cs.Pagesize != nil {
			ctx := port.NewCells()
			cssvalues.CtxFill(ctx, 16*64, 16*64, 0, 0, 0, 0, 51200, 38400, 0)
			out := port.NewCells()
			kind := int32(-1)
			if w := cascade.CcWinner(cand, -1); w >= 0 {
				b := sheets[cascade.CandAt(cand, w, cascade.CfSheet())]
				d := cascade.CandAt(cand, w, cascade.CfDecl())
				kind = pagectx.PcxSize(out, port.NewCells(), port.NewCells(),
					port.NewCells(), ctx, b.src, b.toks,
					sheet.DeclAt(b.decls, d, sheet.DfValue()),
					sheet.DeclAt(b.decls, d, sheet.DfValueEnd()))
			}
			names := map[string]int32{"invalid": pagectx.PcxSizeInvalid(),
				"auto":     pagectx.PcxSizeAuto(),
				"definite": pagectx.PcxSizeDefinite()}
			wantKind, ok := names[cs.Pagesize.Kind]
			if !ok {
				fail++
				fmt.Printf("    %s: %q is not a size kind\n", cs.Name,
					cs.Pagesize.Kind)
				continue
			}
			gw, gh := pagectx.PcxSizeWidth(out), pagectx.PcxSizeHeight(out)
			gl := pagectx.PcxSizeLandscape(out)
			if kind == wantKind && gw == cs.Pagesize.Width &&
				gh == cs.Pagesize.Height && gl == cs.Pagesize.Landscape {
				pass++
			} else {
				fail++
				if verbose == "-v" {
					fmt.Printf("    %s: size kind %d %d×%d landscape %d, the "+
						"corpus says kind %d %d×%d landscape %d\n", cs.Name,
						kind, gw, gh, gl, wantKind, cs.Pagesize.Width,
						cs.Pagesize.Height, cs.Pagesize.Landscape)
				}
			}
		}

		// AND THE USED VALUES, WHICH IS THE OTHER HALF OF `what the used
		// margins then are` (D711): the winner is a token range, `pcx-used`
		// makes it a number against the page context, and `pz-resolve` is
		// §3's ladder over the two margins and the size.
		if cs.Used != nil {
			u := cs.Used
			// THE BASIS IS THE AXIS' OWN DIMENSION, which is css-page-3 §3
			// and is not CSS 2.1's rule for an element: `for right and left
			// values, percentages are relative to the width of the
			// containing block; for top and bottom values, percentages are
			// relative to the height`.
			avail, basis := u.Width, u.Width
			startName, endName := "margin-left", "margin-right"
			if u.Axis == "block" {
				avail, basis = u.Height, u.Height
				startName, endName = "margin-top", "margin-bottom"
			}
			ctx := port.NewCells()
			// the page context's font is the ROOT ELEMENT's, which §3 says in
			// as many words, and 16px is `Config`'s own default
			cssvalues.CtxFill(ctx, 16*64, 16*64, 0, 0, 0, 0, u.Width, u.Height, 0)
			port.CellsSet(ctx, cssvalues.CxBasis(), basis)
			port.CellsSet(ctx, cssvalues.CxBasisOk(), 1)
			// A MARGIN NO RULE DECLARED IS ITS INITIAL VALUE, which is nought
			// -- and that is also the fallback for a value nome cannot make a
			// number of, because `margin` has no other answer to fall back to.
			used := func(name string) int32 {
				nb := []byte(name)
				w := cascade.CcWinner(cand, propname.PropertyRow(nb, 0,
					int32(len(nb))))
				if w < 0 {
					return 0
				}
				b := sheets[cascade.CandAt(cand, w, cascade.CfSheet())]
				d := cascade.CandAt(cand, w, cascade.CfDecl())
				return pagectx.PcxUsed(port.NewCells(), port.NewCells(),
					port.NewCells(), ctx, b.src, b.toks,
					sheet.DeclAt(b.decls, d, sheet.DfValue()),
					sheet.DeclAt(b.decls, d, sheet.DfValueEnd()), 0)
			}
			size := pagesize.PzAuto()
			if u.Size != "auto" {
				n, err := strconv.Atoi(u.Size)
				if err != nil {
					fail++
					fmt.Printf("    %s: size %q is neither auto nor a number\n",
						cs.Name, u.Size)
					continue
				}
				size = int32(n)
			}
			out := port.NewCells()
			pagesize.PzResolve(avail, 0, 0, 0, 0, size, used(startName),
				used(endName), out)
			gs, gz := pagesize.PzMarginStart(out), pagesize.PzUsedSize(out)
			ge, gb := pagesize.PzMarginEnd(out), pagesize.PzBlock(out)
			if gs == u.Want.Start && gz == u.Want.Size && ge == u.Want.End &&
				gb == u.Want.Block {
				pass++
			} else {
				fail++
				if verbose == "-v" {
					fmt.Printf("    %s: used %d/%d/%d in %d, the corpus says "+
						"%d/%d/%d in %d\n", cs.Name, gs, gz, ge, gb,
						u.Want.Start, u.Want.Size, u.Want.End, u.Want.Block)
				}
			}
		}
	}
	// AND THE SIXTEEN NAMES, which the module derives from seven words and
	// the harness lists: the same claim from two directions, plus the
	// spellings that look like one and are not.
	for i, n := range marginBoxes {
		if got := boxOf(n); got != int32(i) {
			fail++
			fmt.Printf("    @%s is box %d, the list says %d\n", n, got, i)
			continue
		}
		pass++
	}
	for _, n := range notMarginBoxes {
		if got := boxOf(n); got != -1 {
			fail++
			fmt.Printf("    @%s is not a margin box and nome says %d\n", n, got)
			continue
		}
		pass++
	}
	// AND A NAME IS A NAME however it is spelled, which is the decoding every
	// reader of an at-keyword has to do.
	for _, n := range []string{"TOP-CENTER", "Top-Left-Corner", "left-MIDDLE"} {
		if got := boxOf(n); got != boxIndex(strings.ToLower(n)) {
			fail++
			fmt.Printf("    @%s is box %d, not %d\n", n, got,
				boxIndex(strings.ToLower(n)))
			continue
		}
		pass++
	}
	if got := boxOf("top\\2d center"); got != 2 {
		fail++
		fmt.Printf("    an escaped hyphen is still a hyphen: got %d\n", got)
	} else {
		pass++
	}
	if got := boxOf("top-cent\\65 r"); got != 2 {
		fail++
		fmt.Printf("    an escaped letter is still a letter: got %d\n", got)
	} else {
		pass++
	}
	if pagectx.PcxBoxes() != int32(len(marginBoxes)) {
		fail++
		fmt.Printf("    nome counts %d margin boxes and the list has %d\n",
			pagectx.PcxBoxes(), len(marginBoxes))
	} else {
		pass++
	}

	fmt.Printf("  %d pages cascaded\n", len(c.Cases))
	if len(c.Cases) < 15 {
		fmt.Printf("  FAIL only %d page cases\n", len(c.Cases))
		fail++
	}
	return pass, fail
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

		// THE DOCUMENT'S OWN `<style>` ELEMENTS, AFTER THE CORPUS'S
		// SHEETS, which is the engine's order: `collectSheets` runs after
		// the config's sheets are in. Until this existed the corpus could
		// not put a rule inside a SHADOW TREE at all -- a `ctx` field on a
		// corpus sheet states a context, and only a real shadow root
		// PRODUCES one. The depth is `dom/shadow-depth`, the same function
		// the engine calls, so the number is not computed twice. D616.
		var ins []sheetIn
		for _, s := range cs.Sheets {
			ins = append(ins, sheetIn{s.CSS, s.Origin, s.Ctx, -1})
		}
		for _, se := range styleElements(nodes, attrs, text, root) {
			ins = append(ins, sheetIn{styleTextOf(nodes, text, se), "author",
				dom.ShadowDepth(nodes, se), selectors.TreeOf(nodes, se)})
		}

		cand := port.NewCells()
		reg := port.NewCells()
		sheets, ords := buildSheets(ins, cs.Vw, cs.Vh)
		// AND THE SAME COLLECT OVER EACH SHEET'S INDEX (D1078), which is what
		// the hosts run: it must answer the full walk's candidates, cell for
		// cell, on every case of the corpus.
		icand, ireg := port.NewCells(), port.NewCells()
		for i, s := range ins {
			o := originOf(s.origin)
			b := sheets[i]
			cascade.CcCollectAs(cand, b.rules, b.decls, b.sels, nodes, attrs,
				text, b.src, b.toks, port.NewCells(), b.owner, ords[o], b.applies, el,
				docEl, slotof, reg, s.tree, int32(i), o, s.ctx,
				pseudoCode(cs.Pseudo))
			ix := port.NewCells()
			cascade.CcSheetIndex(b.rules, b.sels, port.NewCells(), ix)
			cascade.CcCollectIx(icand, b.rules, b.decls, b.sels, ix, nodes,
				attrs, text, b.src, b.toks, port.NewCells(), b.owner, ords[o],
				b.applies, el, docEl, slotof, ireg, s.tree, int32(i), o, s.ctx,
				pseudoCode(cs.Pseudo))
		}
		if !sameCells(cand, icand) {
			fmt.Printf("  FAIL %s: the indexed collect is not the full walk's\n", cs.Name)
			ixFail++
		}
		// AND OVER EVERY ELEMENT OF THE DOCUMENT WITH ONE INDEX A SHEET
		// (D1084), as the hosts keep it for a pass: its name table's verdicts
		// are read by every later element of a name -- with sixty-four slots,
		// and with ONE, so that every new name evicts the last.
		for _, slots := range []int32{64, 1} {
			shared := make([]*port.Cells, len(ins))
			for i := range ins {
				shared[i] = port.NewCells()
				cascade.CcSheetIndexK(sheets[i].rules, sheets[i].sels,
					port.NewCells(), shared[i], slots)
			}
			for e := int32(0); e < dom.NodeCount(nodes); e++ {
				if dom.NodeAt(nodes, e, dom.NfKind()) != dom.NkElement() {
					continue
				}
				wc, ic, wreg, xreg := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
				for i, s := range ins {
					o := originOf(s.origin)
					b := sheets[i]
					cascade.CcCollectAs(wc, b.rules, b.decls, b.sels, nodes, attrs,
						text, b.src, b.toks, port.NewCells(), b.owner, ords[o], b.applies, e,
						docEl, slotof, wreg, s.tree, int32(i), o, s.ctx,
						pseudoCode(cs.Pseudo))
					cascade.CcCollectIx(ic, b.rules, b.decls, b.sels, shared[i], nodes,
						attrs, text, b.src, b.toks, port.NewCells(), b.owner, ords[o],
						b.applies, e, docEl, slotof, xreg, s.tree, int32(i), o, s.ctx,
						pseudoCode(cs.Pseudo))
				}
				sharedAsked++
				if !sameCells(wc, ic) {
					fmt.Printf("  FAIL %s: element %d's collect over a shared index (%d slots) is not the full walk's\n", cs.Name, e, slots)
					ixFail++
				}
			}
		}

		// AND THE WHOLE CASCADE, BOTH WAYS (D1104): the hosts' full walk as it
		// was before HK.6 and `nome.cascadeloop`, every element and every
		// pseudo-element of the case's document, arena for arena.
		{
			var ws []cwSheet
			for i, s := range ins {
				b := sheets[i]
				ws = append(ws, cwSheet{src: b.src, rules: b.rules,
					decls: b.decls, sels: b.sels, toks: b.toks, owner: b.owner,
					applies: b.applies, origin: originOf(s.origin),
					ctx: s.ctx, tree: s.tree})
			}
			loopAsked++
			if d := cwCompare(ws, ords, nodes, attrs, text, slotof,
				port.NewCells(), root); d != "" {
				fmt.Printf("  FAIL %s: nome.cascadeloop is not the full walk: %s\n",
					cs.Name, d)
				loopFail++
			}
		}

		// THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing and
		// says something: an inline declaration wins its tier on the style
		// bit rather than on the row index, so putting it where the index
		// most favours it is the arrangement that would hide a missing bit.
		// `an inline style loses to an important rule` is the case that then
		// has to pass anyway.
		//
		// AND NOT AT ALL WHEN THE CASCADE IS A PSEUDO-ELEMENT'S, which this
		// did unconditionally. `cc-inline` has no pseudo parameter and cannot
		// have one -- its own comment says "THERE IS NOTHING TO MATCH", because
		// an inline style applies from WHERE IT IS WRITTEN and there is nowhere
		// to write one on a `::before`. So not calling it is the caller's job,
		// and the harness was calling it, which put `style="color: red"` into
		// the `::before`'s candidate set where it outranked
		// `p::before { color: blue }` on the style bit. The case that says so
		// was never reached: it sits after the `placeholder` case this gate
		// used to exit on.
		if cs.Pseudo == "" {
			if is := inlineStyleOf(nodes, attrs, text, el); is != nil {
				sheets = append(sheets, built{is.Src, is.Rules, is.Decls,
					is.Sels, is.Toks, is.Owner, is.Applies})
				cascade.CcInline(cand, is.Rules, is.Decls, is.At,
					int32(len(sheets)-1), 0)
			}
		}

		// A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY WINNER IS
		// ASKED FOR -- CSS Logical 4.1, and it is what lets `cc-beats` compare
		// the two by declaration order. IT CANNOT RUN INSIDE THE CASCADE THAT
		// PRODUCES `writing-mode`, so it runs here, between the collect and the
		// winners, exactly as both host halves do it.
		//
		// AND THIS HARNESS DID NOT FOLD AT ALL, which nothing could report: one
		// case in 255 asks, and it sits after the `placeholder` case this gate
		// used to exit on. So `margin-block-start` on a `::before` answered
		// nothing where the corpus says `margin-right: 5px`.
		//
		// THE MODE IS THE ELEMENT'S WHEN THE CASCADE IS A PSEUDO-ELEMENT'S,
		// because a pseudo-element has no writing mode of its own to declare --
		// the same reason the host reads the element's there and the PARENT'S
		// for an element, since `writing-mode` is inherited and the fold has to
		// happen before the value that decides it is computed.
		wmRow := propname.PropertyRow([]byte("writing-mode"), 0, 12)
		dirRow := propname.PropertyRow([]byte("direction"), 0, 9)
		winnerText := func(c *port.Cells, row int32) string {
			if w := cascade.CcWinner(c, row); w >= 0 {
				which := cascade.CandAt(c, w, cascade.CfSheet())
				return sheets[which].value(cascade.CandAt(c, w, cascade.CfDecl()))
			}
			return ""
		}
		mode, dir := wm.WmHorizontalTb(), wm.WmLtr()
		if pseudoCode(cs.Pseudo) >= 0 {
			// THE ELEMENT'S OWN CASCADE, run again with no pseudo, because that
			// is where a `writing-mode` declaration can be.
			ecand := port.NewCells()
			ereg := port.NewCells()
			for i, sh := range ins {
				o := originOf(sh.origin)
				b := sheets[i]
				cascade.CcCollectAs(ecand, b.rules, b.decls, b.sels, nodes,
					attrs, text, b.src, b.toks, port.NewCells(), b.owner,
					ords[o], b.applies, el, docEl, slotof, ereg, sh.tree,
					int32(i), o, sh.ctx, -1)
			}
			mode = wmCode(winnerText(ecand, wmRow))
			dir = dirCode(winnerText(ecand, dirRow))
		} else {
			mode = wmCode(winnerText(cand, wmRow))
			dir = dirCode(winnerText(cand, dirRow))
		}
		cascade.CcFoldLogical(cand, mode, dir)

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
	// AND THE PAGE CONTEXT, which shares the parse path and nothing else.
	// The viewport is the element cases' default, because a media query in a
	// page case is about the medium and not about the page.
	pp, pf := pageCases(dir, filter, verbose, 51200, 38400)
	pass, fail = pass+pp, fail+pf

	total := pass + fail
	fmt.Printf("  cascade: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	fmt.Printf("  %d element collects compared over shared indexes\n", sharedAsked)
	if ixFail > 0 {
		fmt.Printf("  FAIL %d cases' indexed collect is not the full walk's\n", ixFail)
	} else {
		fmt.Println("  ok   the indexed collect is the full walk's on every element case")
	}
	fmt.Printf("  %d case documents cascaded both ways\n", loopAsked)
	if loopFail > 0 {
		fmt.Printf("  FAIL %d cases' nome.cascadeloop arenas are not the full walk's\n", loopFail)
	} else {
		fmt.Println("  ok   nome.cascadeloop is the full walk on every case, element and pseudo-elements")
	}
	if fail > 0 || ixFail > 0 || loopFail > 0 {
		os.Exit(1)
	}
}

// loopAsked and loopFail count the cases cascaded both ways, and those whose
// arenas differ (D1104).
var loopAsked, loopFail int

// ixFail counts the element cases whose collect over the sheet index
// (`cc-collect-ix`, D1078) differs from the full walk's.
var ixFail int

// sharedAsked counts the element collects compared over a shared index
// (D1084).
var sharedAsked int

// sameCells is whether two arenas hold the same cells.
func sameCells(a, b *port.Cells) bool {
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

// styleElements is every `<style>` in the tree, shadow trees included, in
// document order -- the same walk `Document.Elements` does in the host, and
// the same order `collectSheets` relies on.
func styleElements(nodes, attrs, text *port.Cells, root int32) []int32 {
	var out []int32
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() &&
			tagOf(nodes, text, n) == "style" {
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

// tagOf is `Document.tagOf` in the host: an element's NAME is its own
// `nf-start`/`nf-span`, the same two cells a text node's data uses.
func tagOf(nodes, text *port.Cells, el int32) string {
	return str(text, dom.NodeAt(nodes, el, dom.NfStart()),
		dom.NodeAt(nodes, el, dom.NfSpan()))
}

// styleTextOf is a `<style>`'s text children joined, which is what the
// element's stylesheet IS -- the engine's `collectSheets` says the same.
func styleTextOf(nodes, text *port.Cells, el int32) string {
	var sb strings.Builder
	for c := dom.FirstChild(nodes, el); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkText() {
			sb.WriteString(str(text, dom.NodeAt(nodes, c, dom.NfStart()),
				dom.NodeAt(nodes, c, dom.NfSpan())))
		}
	}
	return sb.String()
}
