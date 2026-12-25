// The Go arm of `bb eagerwin` (BG2b-4b EW1, D1869): `nome.eagerwin`'s census
// over a list of inputs. Each input is expanded and resolved as the
// inventory's driver does (base https://example.org/d/, the resolver root it
// names), then the census tree is built from the DOM, the display arena and
// the feature bits below, and the spine, units and reasons come from kin.
//
// THE HOST'S PART IS THE FEATURE BITS: which computed values say `position:
// absolute`, a float, a `string-set`, a `counter(pages)` in content and the
// rest, read through `Document.Value`/`PseudoValue` as strings -- thin
// plumbing, the reasons, the spine and the partition are kin's. And the EW2
// byte screen: D1818's own frame screen (`pl-frame`, `pl-safe`, `pl-chunk`)
// run on the document's bytes split at its one `<tbody>`.
//
// One line per input on stdout (tab-separated, `doc` first), then the
// summary. A partition that does not hold prints FAIL and exits 1.
//
//	eagerwin LIST
//
// LIST: lines `name<TAB>path<TAB>resolver-root`.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"nome/dom"
	"nome/eagerwin"
	nomeapi "nome/nome"
	"nome/port"
	"nome/pull"
	"nome/resources"
)

const base = "https://example.org/d/"

func resolver(root string) func(string) resources.Outcome {
	return func(u string) resources.Outcome {
		rel, ok := strings.CutPrefix(u, base)
		if !ok || rel == "" || strings.Contains(rel, "..") {
			return resources.Outcome{Kind: resources.Absent}
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return resources.Outcome{Kind: resources.Absent}
		}
		return resources.Outcome{Kind: resources.Found, Bytes: b}
	}
}

var forward = []string{"counter(pages", "counters(pages", "target-counter", "target-text"}

func hasAny(v string, keys []string) bool {
	for _, k := range keys {
		if strings.Contains(v, k) {
			return true
		}
	}
	return false
}

func set(v string, none string) bool { return v != "" && v != none }

// bits are `nome.eagerwin`'s `eb-*` for one element, from its computed values.
func bits(e *nomeapi.Engine, d *nomeapi.Document, el int32) int32 {
	b := int32(0)
	switch pos := d.Value(el, "position"); {
	case pos == "absolute":
		b |= eagerwin.EbAbs() | eagerwin.EbCb()
	case pos == "fixed":
		b |= eagerwin.EbFixed() | eagerwin.EbCb()
	case pos == "relative" || pos == "sticky":
		b |= eagerwin.EbCb()
	case strings.HasPrefix(pos, "running("):
		b |= eagerwin.EbStrings()
	}
	if set(d.Value(el, "transform"), "none") {
		b |= eagerwin.EbCb()
	}
	switch f := d.Value(el, "float"); f {
	case "", "none":
	case "left", "right", "inline-start", "inline-end":
		b |= eagerwin.EbFloat()
	default:
		b |= eagerwin.EbPageFloat()
	}
	if r := d.Value(el, "float-reference"); r == "page" || r == "column" {
		b |= eagerwin.EbPageFloat()
	}
	if set(d.Value(el, "string-set"), "none") || set(d.Value(el, "bookmark-level"), "none") {
		b |= eagerwin.EbStrings()
	}
	content := d.Value(el, "content")
	for _, ps := range []string{"before", "after", "marker"} {
		content += " " + d.PseudoValue(e, el, ps, "content")
	}
	if hasAny(content, forward) {
		b |= eagerwin.EbForward()
	}
	for _, a := range []string{"href", "xlink:href"} {
		if strings.HasPrefix(strings.TrimSpace(d.Attr(el, a)), "#") {
			b |= eagerwin.EbLink()
		}
	}
	switch d.TagName(el) {
	case "input", "select", "textarea", "button":
		b |= eagerwin.EbForm()
	}
	if set(d.Value(el, "container-type"), "normal") {
		b |= eagerwin.EbContainer()
	}
	if set(d.Value(el, "page"), "auto") {
		b |= eagerwin.EbPage()
	}
	if set(d.Value(el, "column-count"), "auto") || set(d.Value(el, "column-width"), "auto") {
		b |= eagerwin.EbMulticol()
	}
	return b
}

var sides = regexp.MustCompile(`@page[^{;]*:(left|right|blank|nth\()`)

// ew2Bytes is EW2's byte screen, the render path's own (`pl-document`, D1876):
// the document's bytes as a D1818 frame (up to its one `<tbody>`), plain rows,
// and `</tbody></table>` then a safe rest.
func ew2Bytes(src string) bool {
	lower := port.NewBytes()
	pull.PlLower([]byte(src), lower)
	return pull.PlDocument(port.BytesBlob(lower), []byte(src), port.NewCells(), port.NewCells()) == 1
}

// covers is the partition law over a real document: unit and skeleton
// ranges, merged by start, tile [0, n).
func covers(n int32, units, skel *port.Cells) bool {
	type r struct{ a, b int32 }
	var rs []r
	us := eagerwin.EwUnitStride()
	for i := int32(0); i < port.CellsLen(units); i += us {
		rs = append(rs, r{port.CellsAt(units, i), port.CellsAt(units, i+1)})
	}
	for i := int32(0); i < port.CellsLen(skel); i += 2 {
		rs = append(rs, r{port.CellsAt(skel, i), port.CellsAt(skel, i+1)})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].a < rs[j].a })
	at := int32(0)
	for _, x := range rs {
		if x.a != at || x.b <= x.a {
			return false
		}
		at = x.b
	}
	return at == n
}

// The reasons, low to high.
var reasons []int32

func init() {
	for r := int32(1); r <= eagerwin.ErLast(); r *= 2 {
		reasons = append(reasons, r)
	}
}

type row struct {
	name                                        string
	nodes, units, spine, spineClass             int32
	weight, elems, chars                        int32
	unit, skel, doc                             int32
	unitCounts                                  map[int32]int
	shape, shapeAny, byteScreen, margin, shadow bool
	err                                         string
}

func census(name, path, root string) row {
	out := row{name: name, unitCounts: map[int32]int{}}
	defer func() {
		if r := recover(); r != nil {
			out.err = fmt.Sprint(r)
		}
	}()
	srcb, err := os.ReadFile(path)
	if err != nil {
		out.err = err.Error()
		return out
	}
	src := string(srcb)
	cfg := nomeapi.NewConfig()
	cfg.BaseURL = base
	cfg.Resolver("https", resolver(root))
	e, err := nomeapi.New(cfg)
	if err != nil {
		out.err = err.Error()
		return out
	}
	d, err := e.Expand(src)
	if err != nil {
		out.err = err.Error()
		return out
	}
	if _, err := d.Resolve(e); err != nil {
		out.err = err.Error()
		return out
	}
	disp := d.Display(e)
	feats := port.NewCells()
	n := dom.NodeCount(d.Nodes)
	for i := int32(0); i < n; i++ {
		port.CellsPush(feats, 0)
	}
	for _, el := range d.Elements() {
		port.CellsSet(feats, el, bits(e, d, el))
		if dom.NodeAt(d.Nodes, el, dom.NfShadow()) >= 0 {
			out.shadow = true
		}
	}
	low := strings.ToLower(src)
	doc := int32(0)
	if sides.MatchString(low) {
		doc |= eagerwin.EdPageSides()
	}
	if strings.Contains(low, "counter(pages") {
		doc |= eagerwin.EdMarginPages()
		out.margin = true
	}
	tree, sums, units, skel, res := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	out.nodes = eagerwin.EwTree(d.Nodes, disp, feats, d.DocumentElement(), tree)
	eagerwin.EwSums(tree, sums)
	out.spine = eagerwin.EwSpine(tree, sums)
	out.units = eagerwin.EwUnits(tree, sums, out.spine, units, skel)
	eagerwin.EwReasons(tree, sums, out.spine, units, skel, doc, eagerwin.EwWindowWeight(), 2, res)
	if out.spine >= 0 {
		out.spineClass = eagerwin.EwAt(tree, out.spine, eagerwin.EwFClass())
	}
	for i := int32(0); i < out.nodes; i++ {
		if eagerwin.EwLive(sums, i) == 1 {
			if eagerwin.EwAt(tree, i, eagerwin.EwFClass()) == eagerwin.EcText() {
				out.chars += eagerwin.EwAt(tree, i, eagerwin.EwFChars())
			} else {
				out.elems++
			}
		}
	}
	out.unit, out.skel, out.doc, out.weight = port.CellsAt(res, 0), port.CellsAt(res, 1), port.CellsAt(res, 2), port.CellsAt(res, 3)
	for u := int32(0); u < out.units; u++ {
		why := port.CellsAt(units, u*eagerwin.EwUnitStride()+2)
		for _, r := range reasons {
			if why&r != 0 {
				out.unitCounts[r]++
			}
		}
	}
	out.shape = eagerwin.EwEw2Shape(tree, out.spine, units, res) == 1
	// The same shape with the size threshold set aside: how many documents
	// EW2 would take were they long enough.
	big := port.NewCells()
	for i := int32(0); i < port.CellsLen(res); i++ {
		port.CellsPush(big, port.CellsAt(res, i))
	}
	port.CellsSet(big, 2, out.doc&^eagerwin.ErSmall())
	out.shapeAny = eagerwin.EwEw2Shape(tree, out.spine, units, big) == 1
	// The byte screen on its own, so that the report can say where it and
	// the census disagree: a document the screen passes and the census
	// refuses is a hole in the screen EW2 would route through.
	out.byteScreen = ew2Bytes(src)
	if !covers(out.nodes, units, skel) {
		out.err = "FAIL partition"
	}
	return out
}

// slice is the first slice of the GENERAL path after which nothing but the
// size threshold keeps the document on today's path, 0 for never (a reason
// no slice lifts). The general path starts at EW5, the window loop; EW2 is
// the byte route, reported apart.
func slice(mask int32) int32 {
	m := mask &^ eagerwin.ErSmall()
	for k := int32(5); k <= 10; k++ {
		if eagerwin.EwLifted(m, k) == 1 {
			return k
		}
	}
	return 0
}

func main() {
	args := os.Args[1:]
	sliceMode := len(args) > 0 && args[0] == "--slice"
	if sliceMode {
		args = args[1:]
	}
	fh, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var rows []row
	var list [][3]string
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 3 {
			continue
		}
		r := census(f[0], f[1], f[2])
		rows = append(rows, r)
		list = append(list, [3]string{f[0], f[1], f[2]})
		if sliceMode {
			continue
		}
		pages := float64(r.weight) / float64(eagerwin.EwPageWeight())
		fmt.Printf("doc\t%s\tnodes=%d\telements=%d\tchars=%d\tspine=%d\tclass=%d\tunits=%d\testpages=%.1f\tunit=%d\tskel=%d\tdoc=%d\tslice=%d\tew2shape=%v\tew2bytes=%v\tmarginpages=%v\tshadow=%v\t%s\n",
			r.name, r.nodes, r.elems, r.chars, r.spine, r.spineClass, r.units, pages, r.unit, r.skel, r.doc,
			slice(r.unit|r.skel|r.doc), r.shape, r.byteScreen, r.margin, r.shadow, r.err)
	}
	if sliceMode {
		sliceMain(rows, list)
		return
	}
	summary(rows)
	for _, r := range rows {
		if strings.HasPrefix(r.err, "FAIL") {
			fmt.Printf("FAIL %s: units and skeleton do not tile the document\n", r.name)
			defer os.Exit(1)
		}
	}
}

func group(name string) string {
	switch {
	case strings.HasPrefix(name, "ledger/"):
		return "ledger"
	case strings.HasPrefix(name, "book/"), strings.HasPrefix(name, "realistic/"):
		return "book"
	case strings.HasPrefix(name, "small/"):
		return "small"
	}
	return "tracked"
}

func summary(rows []row) {
	groups := []string{"tracked", "small", "ledger", "book"}
	fmt.Println()
	fmt.Println("summary: documents per group (errors are documents the census could not read)")
	for _, g := range groups {
		n, errs, units, above, above8 := 0, 0, 0, 0, 0
		for _, r := range rows {
			if group(r.name) != g {
				continue
			}
			n++
			if r.err != "" {
				errs++
				continue
			}
			units += int(r.units)
			if r.doc&eagerwin.ErSmall() == 0 {
				above++
			}
			if r.weight >= 8*eagerwin.EwWindowWeight() {
				above8++
			}
		}
		fmt.Printf("  %-8s documents %d, errors %d, units %d, above two windows %d, above eight windows %d\n", g, n, errs, units, above, above8)
	}
	fmt.Println()
	fmt.Println("reasons: documents with the reason in their units / skeleton / document mask, and units with it, per group")
	for _, rs := range reasons {
		line := fmt.Sprintf("  %4d (EW%d)", rs, eagerwin.EwSlice(rs))
		if eagerwin.EwSlice(rs) == 0 {
			line = fmt.Sprintf("  %4d (none)", rs)
		}
		for _, g := range groups {
			du, ds, dd, uu := 0, 0, 0, 0
			for _, r := range rows {
				if group(r.name) != g || r.err != "" {
					continue
				}
				if r.unit&rs != 0 {
					du++
				}
				if r.skel&rs != 0 {
					ds++
				}
				if r.doc&rs != 0 {
					dd++
				}
				uu += r.unitCounts[rs]
			}
			line += fmt.Sprintf("  %s %d/%d/%d u%d", g, du, ds, dd, uu)
		}
		fmt.Println(line)
	}
	fmt.Println()
	fmt.Println("admission, general path: documents (units) whose every reason but the size threshold is lifted by slice k; [above] also above two windows")
	for k := int32(5); k <= 10; k++ {
		line := fmt.Sprintf("  EW%-2d", k)
		for _, g := range groups {
			d, u, da, ua := 0, 0, 0, 0
			for _, r := range rows {
				if group(r.name) != g || r.err != "" {
					continue
				}
				if s := slice(r.unit | r.skel | r.doc); s > 0 && s <= k {
					d++
					u += int(r.units)
					if r.doc&eagerwin.ErSmall() == 0 {
						da++
						ua += int(r.units)
					}
				}
			}
			line += fmt.Sprintf("  %s %d (%d) [%d (%d)]", g, d, u, da, ua)
		}
		fmt.Println(line)
	}
	fmt.Println()
	fmt.Println("EW2 alone: no unit or document reasons, a row-group spine of rows (the shape), and D1818's byte screen")
	for _, g := range groups {
		shape, shapeAny, bytes := 0, 0, 0
		var names, disagree []string
		for _, r := range rows {
			if group(r.name) != g || r.err != "" {
				continue
			}
			if r.shape {
				shape++
			}
			if r.shapeAny {
				shapeAny++
			}
			if r.byteScreen && r.shape {
				bytes++
				names = append(names, r.name)
			}
			if r.byteScreen != r.shape {
				disagree = append(disagree, r.name)
			}
		}
		fmt.Printf("  %-8s shape %d (%d were it long enough), and the byte screen %d: %s\n", g, shape, shapeAny, bytes, strings.Join(names, " "))
		fmt.Printf("  %-8s the screen and the shape disagree on %d: %s\n", g, len(disagree), strings.Join(disagree, " "))
	}
}
