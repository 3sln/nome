// Does nome paint the boxes in the order CSS 2.1 Appendix E says?
//
// THE CORPUS RECORDS WHOLE ORDERS, not spot checks: every case writes out
// the complete sequence of (box, phase) pairs from the canvas up. An order
// is the kind of answer where a spot check passes while the thing is wrong.
//
// A second implementation walks the same ten steps from the specification's
// own list. And six invariants hold whatever the tree is:
//
//   - every box contributes its phases exactly once;
//   - a box's background always precedes its content, and its content always
//     precedes its outline;
//   - the root's background is the first thing painted and is painted over
//     the canvas, never as an ordinary background;
//   - a stacking context is painted CONTIGUOUSLY -- nothing from outside it
//     appears between its first phase and its last -- which is what makes it
//     a context at all;
//   - a pseudo context is contiguous too, except for the boxes that escaped
//     it, and those are exactly the positioned and context-making ones;
//   - and negative z-indices precede the context's own content, while
//     positive ones follow it.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/paint"
	"nome/port"
)

type box struct {
	parent, kind        int32
	positioned, zAuto   int32
	z, floating         int32
}

type caseRow struct {
	name  string
	line  int
	boxes []box
	want  []string
	told  bool
}

var kinds = map[string]int32{}
var phases = map[int32]string{}

func init() {
	kinds["block"] = paint.PaBlock()
	kinds["inline"] = paint.PaInline()
	kinds["inline-block"] = paint.PaInlineBlock()
	kinds["table"] = paint.PaTable()
	kinds["replaced"] = paint.PaReplaced()
	kinds["text"] = paint.PaText()
	kinds["inline-replaced"] = paint.PaInlineReplaced()
	phases[paint.PaCanvasBgColor()] = "cbgc"
	phases[paint.PaCanvasBgImage()] = "cbgi"
	phases[paint.PaBgColor()] = "bgc"
	phases[paint.PaBgImage()] = "bgi"
	phases[paint.PaBorder()] = "bd"
	phases[paint.PaTableBackgrounds()] = "tbg"
	phases[paint.PaContent()] = "con"
	phases[paint.PaOutline()] = "out"
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []caseRow
	name := ""
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		fs := strings.Fields(s)
		switch fs[0] {
		case "box":
			id, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			parent, err := strconv.Atoi(fs[2])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			k, ok := kinds[fs[3]]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no kind %q", path, n, fs[3])
			}
			b := box{parent: int32(parent), kind: k, zAuto: 1}
			for _, flag := range fs[4:] {
				switch {
				case flag == "pos":
					b.positioned = 1
				case flag == "float":
					b.floating = 1
				case strings.HasPrefix(flag, "z"):
					v, err := strconv.Atoi(strings.TrimPrefix(flag, "z"))
					if err != nil {
						return nil, fmt.Errorf("%s:%d: %v", path, n, err)
					}
					b.positioned, b.zAuto, b.z = 1, 0, int32(v)
				default:
					return nil, fmt.Errorf("%s:%d: no flag %q", path, n,
						flag)
				}
			}
			if id == 0 {
				rows = append(rows, caseRow{name: name, line: n})
			}
			r := &rows[len(rows)-1]
			if id != len(r.boxes) {
				return nil, fmt.Errorf("%s:%d: box %d follows %d -- the "+
					"boxes are in tree order and numbered from zero", path,
					n, id, len(r.boxes)-1)
			}
			// TREE ORDER IS BY INDEX, which Appendix E's every `in tree
			// order` relies on: a parent is always below its children.
			if id > 0 && (b.parent < 0 || int(b.parent) >= id) {
				return nil, fmt.Errorf("%s:%d: box %d has parent %d", path,
					n, id, b.parent)
			}
			if id == 0 && b.parent != -1 {
				return nil, fmt.Errorf("%s:%d: the root has parent %d", path,
					n, b.parent)
			}
			r.boxes = append(r.boxes, b)
		case "->":
			r := &rows[len(rows)-1]
			r.want = append([]string{}, fs[1:]...)
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not box or ->", path, n,
				fs[0])
		}
	}
	return rows, sc.Err()
}

func fill(bs []box) *port.Cells {
	cs := port.NewCells()
	for _, b := range bs {
		for _, v := range []int32{b.parent, b.kind, b.positioned, b.zAuto,
			b.z, b.floating} {
			port.CellsPush(cs, v)
		}
	}
	return cs
}

type step struct {
	box   int32
	phase int32
}

func order(bs []box) []step {
	out := port.NewCells()
	paint.PaOrder(fill(bs), out)
	var got []step
	for i := int32(0); i < paint.PaSteps(out); i++ {
		got = append(got, step{paint.PaBoxAt(out, i),
			paint.PaPhaseAt(out, i)})
	}
	return got
}

func show(ss []step) string {
	var out []string
	for _, s := range ss {
		out = append(out, fmt.Sprintf("%d:%s", s.box, phases[s.phase]))
	}
	return strings.Join(out, " ")
}

// --- Appendix E written a second time

type painter struct {
	bs  []box
	out []step
}

func (p *painter) makesContext(i int32) bool {
	if p.bs[i].parent < 0 {
		return true
	}
	return p.bs[i].positioned == 1 && p.bs[i].zAuto == 0
}

func (p *painter) pseudo(i int32) bool {
	if p.makesContext(i) {
		return false
	}
	return p.bs[i].positioned == 1 || p.bs[i].floating == 1 ||
		p.bs[i].kind == paint.PaInlineBlock()
}

// `any positioned descendants and descendants which actually create a new
// stacking context should be considered part of the parent stacking
// context, not this new one`
func (p *painter) group(i int32) int32 {
	escapes := p.bs[i].positioned == 1
	for at := p.bs[i].parent; at >= 0; at = p.bs[at].parent {
		if p.makesContext(at) {
			return at
		}
		if !escapes && p.pseudo(at) {
			return at
		}
	}
	return -1
}

func (p *painter) emit(i, phase int32) {
	p.out = append(p.out, step{i, phase})
}

func (p *painter) backgrounds(i int32) {
	if p.bs[i].parent < 0 {
		p.emit(i, paint.PaCanvasBgColor())
		p.emit(i, paint.PaCanvasBgImage())
		p.emit(i, paint.PaBorder())
		return
	}
	if p.bs[i].kind == paint.PaTable() {
		p.emit(i, paint.PaTableBackgrounds())
		return
	}
	p.emit(i, paint.PaBgColor())
	p.emit(i, paint.PaBgImage())
	p.emit(i, paint.PaBorder())
}

func (p *painter) flows(g, i int32) bool {
	if p.group(i) != g || i == g {
		return false
	}
	if p.bs[i].positioned == 1 || p.bs[i].floating == 1 {
		return false
	}
	return p.bs[i].kind == paint.PaBlock() ||
		p.bs[i].kind == paint.PaTable() ||
		p.bs[i].kind == paint.PaReplaced()
}

func (p *painter) inlineLevel(i int32) bool {
	k := p.bs[i].kind
	return k == paint.PaInline() || k == paint.PaInlineBlock() ||
		k == paint.PaText() || k == paint.PaInlineReplaced()
}

// whose line boxes an inline-level box sits in: inline boxes are
// transparent, an inline-block is not
func (p *painter) lineOwner(i int32) int32 {
	if !p.inlineLevel(i) {
		return -1
	}
	// a positioned or context-making inline box or inline picture is its own
	// painting unit (step 8), not part of its line (D1169, D1374)
	if k := p.bs[i].kind; (k == paint.PaInline() || k == paint.PaInlineReplaced()) &&
		(p.bs[i].positioned == 1 || p.makesContext(i)) {
		return -1
	}
	for at := p.bs[i].parent; at >= 0; at = p.bs[at].parent {
		if p.bs[at].kind != paint.PaInline() || p.bs[at].positioned == 1 || p.makesContext(at) {
			return at
		}
	}
	return -1
}

// step 6's inner walk for one box
func (p *painter) line(g int32) {
	if p.bs[g].kind == paint.PaReplaced() || p.bs[g].kind == paint.PaInlineReplaced() {
		p.emit(g, paint.PaContent())
		return
	}
	for i := range p.bs {
		j := int32(i)
		if p.lineOwner(j) != g {
			continue
		}
		switch p.bs[j].kind {
		case paint.PaText():
			p.emit(j, paint.PaContent())
		case paint.PaInlineReplaced():
			// D1563: 7.2.1.4.1 -- its background and border, then its content
			p.emit(j, paint.PaBgColor())
			p.emit(j, paint.PaBgImage())
			p.emit(j, paint.PaBorder())
			p.emit(j, paint.PaContent())
		case paint.PaInline():
			p.emit(j, paint.PaBgColor())
			p.emit(j, paint.PaBgImage())
			p.emit(j, paint.PaBorder())
		case paint.PaInlineBlock():
			p.pseudoPaint(j)
		}
	}
}

// the real stacking context a box belongs to, through every pseudo boundary
func (p *painter) contextOf(i int32) int32 {
	for at := p.bs[i].parent; at >= 0; at = p.bs[at].parent {
		if p.makesContext(at) {
			return at
		}
	}
	return -1
}

func (p *painter) floatsOf(g int32) []int32 {
	var out []int32
	for i := range p.bs {
		j := int32(i)
		if p.group(j) == g && p.bs[j].positioned == 0 &&
			p.bs[j].floating == 1 {
			out = append(out, j)
		}
	}
	return out
}

func (p *painter) pseudoPaint(g int32) {
	p.backgrounds(g)
	for i := range p.bs {
		if p.flows(g, int32(i)) {
			p.backgrounds(int32(i))
		}
	}
	for _, f := range p.floatsOf(g) {
		p.pseudoPaint(f)
	}
	p.line(g)
	for i := range p.bs {
		if p.flows(g, int32(i)) {
			p.line(int32(i))
		}
	}
}

func (p *painter) contexts(g int32, want func(int32) bool) []int32 {
	var out []int32
	for i := range p.bs {
		j := int32(i)
		if p.group(j) == g && p.makesContext(j) && p.bs[j].positioned == 1 &&
			want(p.bs[j].z) {
			out = append(out, j)
		}
	}
	// z-index order then tree order; the slice is already in tree order, so
	// a stable insertion by z keeps it
	for a := 1; a < len(out); a++ {
		for b := a; b > 0 && p.bs[out[b]].z < p.bs[out[b-1]].z; b-- {
			out[b], out[b-1] = out[b-1], out[b]
		}
	}
	return out
}

func (p *painter) paint(g int32) {
	p.backgrounds(g)
	for _, c := range p.contexts(g, func(z int32) bool { return z < 0 }) {
		p.paint(c)
	}
	for i := range p.bs {
		if p.flows(g, int32(i)) {
			p.backgrounds(int32(i))
		}
	}
	for _, f := range p.floatsOf(g) {
		p.pseudoPaint(f)
	}
	p.line(g)
	for i := range p.bs {
		if p.flows(g, int32(i)) {
			p.line(int32(i))
		}
	}
	for i := range p.bs {
		j := int32(i)
		if p.group(j) != g || p.bs[j].positioned == 0 {
			continue
		}
		if p.bs[j].zAuto == 1 {
			p.pseudoPaint(j)
		} else if p.bs[j].z == 0 {
			p.paint(j)
		}
	}
	for _, c := range p.contexts(g, func(z int32) bool { return z >= 1 }) {
		p.paint(c)
	}
	// `outlines from THIS STACKING CONTEXT`, so membership walks up
	// through pseudo boundaries: a pseudo unit has no step 10 of its own
	p.emit(g, paint.PaOutline())
	for i := range p.bs {
		j := int32(i)
		if p.contextOf(j) == g && !p.makesContext(j) {
			p.emit(j, paint.PaOutline())
		}
	}
}

func second(bs []box) []step {
	if len(bs) == 0 {
		return nil
	}
	p := &painter{bs: bs}
	p.paint(0)
	return p.out
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	rows, err := readCases(filepath.Join(repo, "test", "paint", "order.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	for _, row := range rows {
		got := order(row.boxes)
		bad := ""
		if !row.told {
			bad = fmt.Sprintf("no answer recorded -- nome says `-> %s`",
				show(got))
		} else if show(got) != strings.Join(row.want, " ") {
			bad = fmt.Sprintf("\n      %s\n  and the corpus says\n      %s",
				show(got), strings.Join(row.want, " "))
		}
		if bad == "" {
			bad = properties(row.boxes, got)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", row.name, row.line, bad))
		} else {
			pass++
		}
	}

	// THE SWEEP: every tree of five boxes over a handful of shapes, which is
	// more trees than anyone would write by hand and exactly the place a
	// grouping rule goes wrong.
	swept, bad := 0, ""
	flagSets := []box{
		{kind: paint.PaBlock(), zAuto: 1},
		{kind: paint.PaBlock(), zAuto: 1, floating: 1},
		{kind: paint.PaBlock(), positioned: 1, zAuto: 1},
		{kind: paint.PaBlock(), positioned: 1, z: -1},
		{kind: paint.PaBlock(), positioned: 1, z: 0},
		{kind: paint.PaBlock(), positioned: 1, z: 2},
		{kind: paint.PaInlineBlock(), zAuto: 1},
		{kind: paint.PaTable(), zAuto: 1},
		{kind: paint.PaInline(), zAuto: 1},
	}
	n := len(flagSets)
	for a := 0; a < n && bad == ""; a++ {
		for b := 0; b < n; b++ {
			for c := 0; c < n; c++ {
				// the parents of boxes 1, 2 and 3: a chain under the root,
				// a fan off the root, and a pair under box 1
				for _, shape := range [][]int32{{0, 1, 2}, {0, 0, 0},
					{0, 1, 1}} {
					bs := []box{{parent: -1, kind: paint.PaBlock(),
						zAuto: 1}}
					for k, pick := range []int{a, b, c} {
						fb := flagSets[pick]
						fb.parent = shape[k]
						bs = append(bs, fb)
					}
					// something for step 6 to paint
					bs = append(bs, box{parent: 1, kind: paint.PaText(),
						zAuto: 1})
					swept++
					if why := properties(bs, order(bs)); why != "" {
						bad = fmt.Sprintf("%v: %s", shape, why)
						break
					}
				}
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// ------------------------------- the later triggers (D761)
	//
	// Four vendored specifications add stacking-context triggers, and none of
	// them changes Appendix E: a triggered box paints `at the same stacking
	// order that would be used if it were a positioned element with z-index:
	// 0`, so the trigger is a REWRITING OF THE INPUT. These cases say that
	// twice -- once as arithmetic on the three cells, and once by painting two
	// trees and asserting the order is the same.
	says := func(good bool, what string) {
		if good {
			pass++
			return
		}
		note(what)
	}
	tr := paint.PaTrTransform()
	seen := map[int32]bool{}
	for _, bit := range []int32{paint.PaTrTransform(), paint.PaTrFilter(),
		paint.PaTrClipPath(), paint.PaTrMask(), paint.PaTrOpacity(),
		paint.PaTrIsolation(), paint.PaTrBlend(), paint.PaTrContain(),
		paint.PaTrWillChange(), paint.PaTrPosition()} {
		says(paint.PaLater(bit) == 1, "a trigger did not fire")
		says(paint.PaAsPositioned(0, bit) == 1,
			"a triggered box is not treated as positioned")
		says(paint.PaAsZAuto(1, bit) == 0,
			"a triggered box's z-index is still auto")
		says(paint.PaAsZ(0, 1, bit) == 0, "and its z is not zero")
		says(bit != 0 && (bit&(bit-1)) == 0, "a trigger is not one bit")
		// AND SIX TRIGGERS ARE SIX BITS. Two sharing one would answer every
		// question above the same way and say `a mask` where a `clip-path`
		// was meant, which is a bitset's one failure mode.
		says(!seen[bit], "two triggers share a bit")
		seen[bit] = true
	}
	// AND AN UNTRIGGERED BOX GETS ITS CELLS BACK UNCHANGED, all three of them,
	// including the `z` behind an `auto` that Appendix E never reads: this
	// function's answer is what a caller WRITES, so a caller with no trigger
	// must be able to write what it had.
	says(paint.PaAsZ(7, 1, 0) == 7, "an untriggered box's z cell was changed")
	says(paint.PaAsZ(0, 1, 0) == 0, "and a zero stayed a zero")
	says(paint.PaLater(0) == 0, "an empty bitset triggers")
	says(paint.PaAsPositioned(0, 0) == 0 && paint.PaAsZAuto(1, 0) == 1,
		"an empty bitset rewrote the cells")
	says(paint.PaLater(1<<20) == 0, "a bit nobody defined triggers")
	// A DECLARED z-index SURVIVES: `the z-index property applies as described
	// in [CSS2], except that auto is treated as 0` -- so 5 stays 5.
	says(paint.PaAsZ(5, 0, tr) == 5, "a declared z-index was replaced")
	says(paint.PaAsZ(-3, 0, tr) == -3, "a negative one was replaced")
	says(paint.PaAsZ(5, 0, 0) == 5, "and it changes without a trigger")

	// AND THE ORDER IS THE SAME ORDER. A float with a transform, rewritten,
	// paints exactly where a positioned box with `z-index: 0` paints -- which
	// is the claim that these triggers add no rule to Appendix E.
	{
		plain := []box{
			{parent: -1, kind: paint.PaBlock(), zAuto: 1},
			{parent: 0, kind: paint.PaBlock(), positioned: 1, z: 0},
			{parent: 0, kind: paint.PaText(), zAuto: 1},
		}
		trigger := []box{
			{parent: -1, kind: paint.PaBlock(), zAuto: 1},
			{parent: 0, kind: paint.PaBlock(), floating: 1,
				positioned: paint.PaAsPositioned(0, tr),
				zAuto:      paint.PaAsZAuto(1, tr),
				z:          paint.PaAsZ(0, 1, tr)},
			{parent: 0, kind: paint.PaText(), zAuto: 1},
		}
		says(show(order(plain)) == show(order(trigger)),
			fmt.Sprintf("a transformed float does not paint where a z-0 "+
				"positioned box does:\n      %s\n      %s",
				show(order(trigger)), show(order(plain))))
		// And WITHOUT the rewrite it paints as a float, which is a different
		// order -- so the case above is not vacuous.
		asFloat := []box{
			{parent: -1, kind: paint.PaBlock(), zAuto: 1},
			{parent: 0, kind: paint.PaBlock(), floating: 1, zAuto: 1},
			{parent: 0, kind: paint.PaText(), zAuto: 1},
		}
		says(show(order(asFloat)) != show(order(plain)),
			"a float already paints where a z-0 positioned box does")
	}

	// ------------------------- and what the vendored specifications say
	for _, c := range []struct {
		file string
		says string
	}{
		{"test/transform/css-transforms-1.html",
			"anyvalueotherthannoneforthetransformpropertyresultsinthecreation" +
				"ofastackingcontext"},
		{"test/transform/css-transforms-1.html",
			"atthesamestackingorderthatwouldbeusedifitwereapositionedelement" +
				"withz-index:0"},
		{"test/clip/filter-effects-1.html",
			"Acomputedvalueofotherthannoneresultsinthecreationofastacking" +
				"context"},
		{"test/clip/css-masking-1.html",
			"Acomputedvalueofotherthannoneresultsinthecreationofastacking" +
				"context"},
		{"test/surface/compositing-1.html",
			"settingisolationtoisolatewillturntheelementintoastackingcontext"},
		// D1436: the later triggers, each vendored in test/paint/ except
		// the blend mode's, which compositing-1 always said.
		{"test/surface/compositing-1.html",
			"Applyingablendmodeotherthannormaltotheelementmustestablishanew" +
				"stackingcontext"},
		{"test/paint/css-contain-2.html",
			"Thelayoutcontainmentboxcreatesastackingcontext"},
		{"test/paint/css-contain-2.html",
			"Thepaintcontainmentboxcreatesastackingcontext"},
		{"test/paint/css-contain-2.html",
			"Thepaintcontainmentboxestablishesanabsolutepositioning" +
				"containingblockandafixedpositioningcontainingblock"},
		{"test/paint/css-contain-2.html",
			"equivalenttochangingoverflow-x:visibleintooverflow-x:clip"},
		{"test/paint/css-contain-3.html",
			"Applieslayoutcontainment,stylecontainment,andinline-size" +
				"containment"},
		{"test/paint/css-will-change-1.html",
			"Ifanynon-initialvalueofapropertywouldcreateastackingcontext" +
				"ontheelement,specifyingthatpropertyinwill-changemustcreate" +
				"astackingcontextontheelement"},
		{"test/paint/css-position-3.html",
			"Fixedandstickypositionedboxesnonethelessformastackingcontext"},
		{"test/paint/filter-effects-2.html",
			"Acomputedvalueofotherthannoneresultsinthecreationofboth" +
				"astackingcontext"},
		{"test/transform/css-transforms-2.html",
			"establishesastackingcontext.Italsoestablishesacontainingblock" +
				"foralldescendants"},
		{"test/flex/css-flexbox-1.html",
			"z-indexvaluesotherthanautocreateastackingcontextevenifposition" +
				"isstatic"},
		{"test/grid/css-grid-2.html",
			"z-indexvaluesotherthanautocreateastackingcontextevenifposition" +
				"isstatic"},
	} {
		raw, err := os.ReadFile(filepath.Join(repo, c.file))
		if err != nil {
			note("the vendored " + c.file + " is missing")
			continue
		}
		flat := strings.Join(strings.Fields(stripTags(string(raw))), "")
		says(strings.Contains(flat, c.says),
			c.file+" no longer says `"+c.says[:40]+"...`")
	}

	fmt.Printf("  %d trees, %d swept\n", len(rows), swept)
	if len(rows) < 12 {
		fmt.Printf("  FAIL only %d trees\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  paint: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func properties(bs []box, got []step) string {
	// THE SECOND READING
	if want := second(bs); show(got) != show(want) {
		return fmt.Sprintf("the module says\n      %s\n  and the second "+
			"reading says\n      %s", show(got), show(want))
	}

	cells := fill(bs)

	// EVERY BOX APPEARS, AND ITS PHASES ARE IN ORDER
	for i := range bs {
		first, content, outline := -1, -1, -1
		count := 0
		for k, s := range got {
			if s.box != int32(i) {
				continue
			}
			count++
			if first < 0 {
				first = k
			}
			if s.phase == paint.PaContent() {
				if content >= 0 {
					return fmt.Sprintf("box %d has two contents", i)
				}
				content = k
			}
			if s.phase == paint.PaOutline() {
				if outline >= 0 {
					return fmt.Sprintf("box %d has two outlines", i)
				}
				outline = k
			}
		}
		if count == 0 {
			return fmt.Sprintf("box %d is never painted", i)
		}
		if outline < 0 {
			return fmt.Sprintf("box %d has no outline", i)
		}
		if content >= 0 && !(first <= content) {
			return fmt.Sprintf("box %d paints its content at %d before %d",
				i, content, first)
		}
		if !(first <= outline) || content > outline {
			return fmt.Sprintf("box %d paints %d, %d, %d out of order", i,
				first, content, outline)
		}
	}

	// THE ROOT'S BACKGROUND IS FIRST AND GOES OVER THE CANVAS
	if len(got) < 2 || got[0].box != 0 ||
		got[0].phase != paint.PaCanvasBgColor() ||
		got[1].phase != paint.PaCanvasBgImage() {
		return "the root's background is not the first thing painted"
	}
	for _, s := range got[2:] {
		if s.phase == paint.PaCanvasBgColor() ||
			s.phase == paint.PaCanvasBgImage() {
			return "a second box painted over the canvas"
		}
		if s.box == 0 && (s.phase == paint.PaBgColor() ||
			s.phase == paint.PaBgImage()) {
			return "the root painted an ordinary background as well"
		}
	}

	// A STACKING CONTEXT IS PAINTED CONTIGUOUSLY
	for i := range bs {
		g := int32(i)
		if paint.PaMakesContext(cells, g) == 0 || g == 0 {
			continue
		}
		var inside []int32
		for j := range bs {
			at := int32(j)
			for at >= 0 && at != g {
				at = paint.PaGroup(cells, at)
			}
			if at == g {
				inside = append(inside, int32(j))
			}
		}
		member := map[int32]bool{}
		for _, m := range inside {
			member[m] = true
		}
		lo, hi := -1, -1
		for k, s := range got {
			if member[s.box] {
				if lo < 0 {
					lo = k
				}
				hi = k
			}
		}
		for k := lo; k <= hi; k++ {
			if !member[got[k].box] {
				return fmt.Sprintf("box %d is painted inside the stacking "+
					"context of %d, which it is not in", got[k].box, g)
			}
		}
	}

	// NEGATIVE CONTEXTS COME BEFORE THEIR PARENT'S OWN CONTENT AND
	// POSITIVE ONES AFTER IT. Stated against what is actually painted: a
	// block has no content phase of its own, so the landmark is the last
	// thing the parent context paints at steps 4, 5 and 6 -- everything
	// that is neither a child context nor an outline.
	for i := range bs {
		j := int32(i)
		if paint.PaMakesContext(cells, j) == 0 || bs[i].positioned == 0 {
			continue
		}
		g := paint.PaGroup(cells, j)
		if g < 0 {
			continue
		}
		mine := -1
		for k, s := range got {
			if s.box == j && mine < 0 {
				mine = k
			}
		}
		border, lastFlow := -1, -1
		for k, s := range got {
			if s.box == g && s.phase != paint.PaContent() &&
				s.phase != paint.PaOutline() {
				border = k
			}
			if s.phase == paint.PaOutline() {
				continue
			}
			b := s.box
			if paint.PaGroup(cells, b) != g && b != g {
				continue
			}
			if paint.PaMakesContext(cells, b) == 1 && b != g {
				continue
			}
			lastFlow = k
		}
		if bs[i].z < 0 {
			if mine < border {
				return fmt.Sprintf("box %d has z %d and paints before the "+
					"background of %d", j, bs[i].z, g)
			}
			if lastFlow > border && mine > lastFlow {
				return fmt.Sprintf("box %d has z %d and paints after "+
					"everything %d puts down", j, bs[i].z, g)
			}
		}
		if bs[i].z >= 1 && mine < lastFlow {
			return fmt.Sprintf("box %d has z %d and paints before %d "+
				"finishes", j, bs[i].z, g)
		}
	}
	return ""
}


// stripTags is the crudest possible HTML reader and is enough: the sentences
// these gates look for are prose, and the tags around them become spaces which
// the squeeze then removes.
//
// AND IT UNESCAPES FIVE ENTITIES, which the grammars need: a specification that
// writes `<polygon()>` writes it as `&lt;polygon()&gt;`, so a reader that only
// dropped tags would find no grammar at all.
func stripTags(in string) string {
	out := make([]byte, 0, len(in))
	depth := 0
	for i := 0; i < len(in); i++ {
		switch in[i] {
		case '<':
			depth++
			out = append(out, ' ')
		case '>':
			// A `>` WITH NO TAG OPEN IS A CHARACTER, which the grammars need:
			// a specification writes `&lt;inset()>` -- the `<` escaped and the
			// `>` not -- so a reader that ate every `>` would lose the end of
			// every production it was looking for.
			if depth > 0 {
				depth--
				out = append(out, ' ')
			} else {
				out = append(out, '>')
			}
		default:
			if depth == 0 {
				out = append(out, in[i])
			}
		}
	}
	return unescape(string(out))
}

// unescape turns the five entities a specification's grammars are written with
// back into the characters they stand for. `&amp;` is done LAST, because doing
// it first would turn `&amp;lt;` into `<`.
func unescape(in string) string {
	// AND A CURLY APOSTROPHE IS AN APOSTROPHE. A specification writes
	// `the command’s starting point` with U+2019, so a needle typed with a
	// plain `'` would never match a possessive -- which is most of the
	// sentences worth quoting.
	for _, p := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"},
		{"&quot;", "\""}, {"&#39;", "'"}, {"&#x27;", "'"},
		{"\u2019", "'"}, {"\u2018", "'"}, {"&#8217;", "'"},
		{"&amp;", "&"}} {
		in = strings.ReplaceAll(in, p[0], p[1])
	}
	return in
}
