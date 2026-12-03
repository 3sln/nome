package main

// P8.1 (B18): general fragment assertions over one document.
//
// `kin/scripts/fragassert` runs this once per inventory input and judges the
// counts it prints; this program only measures. It projects the document
// exactly as `driver.go --stage=render` does (same Config, resolver and
// medium) and then reads the projection's PLACEMENT LIST -- `rd-fp-*`'s
// (page, box, fragment, x, y) records, x and y physical offsets from the
// page area's corner -- and the fragment arena beside it.
//
// THOSE TWO ARENAS ARE NOT PUBLIC API, and this is a test, so it reads them
// through `reflect` and `unsafe` rather than growing the host's surface for a
// gate: the Projection's `placed` and `frags` fields. A rename of either field
// fails this program loudly (FieldByName answers an invalid Value), which is
// the intended failure.
//
// It prints one JSON object: the page count, the number of placements, and
// for each assertion the number of records that break it plus up to three
// examples. The assertions:
//
//   page-range       every placement's page is one of the document's pages
//   page-of          a box's first placed fragment is on Projection.PageOf(box)
//   size             no placed fragment has a negative inline or block size
//   continuation     a fragment that stopped (break token >= 0) has a later
//                    fragment of the same box on its page or a later one
//   order            in the page trees, a box that finished on a page does
//                    not stop again on a later one (its fragments go forward)
//   off-page         no fragment with an area lies wholly outside its page box
//   outside-parent   a child's border box lies inside its parent's (1px slack),
//                    in the page trees, where the parent shows no slice band
//
// The page trees are the first section of the placement list: one tree a
// page, in page order, written depth first from the page fragment
// (`rd-placements`), each fragment followed by its placed children. They are
// rebuilt from each fragment's child count; a tree that does not close where
// the counts say (a column footnote's marker is a child that is not placed)
// is reported as `trees: false` and the tree assertions are not counted for
// that document rather than guessed.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unsafe"

	"nome/boxtree"
	"nome/fragment"
	"nome/geom"
	nomeapi "nome/nome"
	"nome/port"
	"nome/resources"
	"nome/round"
	"nome/wm"
)

func cellsField(p *nomeapi.Projection, name string) *port.Cells {
	v := reflect.ValueOf(p).Elem().FieldByName(name)
	if !v.IsValid() {
		panic("Projection has no field " + name)
	}
	return *(**port.Cells)(unsafe.Pointer(v.UnsafeAddr()))
}

type check struct {
	Count    int      `json:"count"`
	Examples []string `json:"examples,omitempty"`
}

func (c *check) add(format string, args ...any) {
	c.Count++
	if len(c.Examples) < 3 {
		c.Examples = append(c.Examples, fmt.Sprintf(format, args...))
	}
}

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: fragassert BASE ROOT FILE [name=value settings...]")
		os.Exit(2)
	}
	base, root, input := os.Args[1], os.Args[2], os.Args[3]
	src, err := os.ReadFile(input)
	if err != nil {
		panic(err)
	}
	cfg := nomeapi.NewConfig()
	cfg.ViewportWidth, cfg.ViewportHeight = 800*64, 600*64
	for _, kv := range os.Args[4:] {
		if i := strings.Index(kv, "="); i > 0 {
			cfg.Setting(kv[:i], kv[i+1:])
		}
	}
	cfg.BaseURL = base
	scheme, _, _ := strings.Cut(base, ":")
	cfg.Resolver(scheme, func(u string) resources.Outcome {
		rel, ok := strings.CutPrefix(u, base)
		if !ok || rel == "" || strings.Contains(rel, "..") {
			return resources.Outcome{Kind: resources.Absent}
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return resources.Outcome{Kind: resources.Absent}
		}
		return resources.Outcome{Kind: resources.Found, Bytes: b}
	})
	eng := mustNome(nomeapi.New(cfg))
	d := mustNome(eng.Expand(string(src)))
	mustNome(d.Resolve(eng))
	p := mustNome(eng.Project(d, nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
		NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
	placed, frags := cellsField(p, "placed"), cellsField(p, "frags")

	pages := p.Pages()
	n := round.RdFpCount(placed)
	at := func(i, f int32) int32 { return round.RdFpAt(placed, i, f) }
	fr := func(f, field int32) int32 { return fragment.FrAt(frags, f, field) }
	type rect struct{ x0, y0, x1, y1 int32 }
	rectOf := func(i int32) rect {
		f := at(i, round.RdFpFrag())
		is, bs, m := fr(f, fragment.FfInlineSize()), fr(f, fragment.FfBlockSize()), fr(f, fragment.FfMode())
		x, y := at(i, round.RdFpInline()), at(i, round.RdFpBlock())
		return rect{x, y, x + geom.GmWidth(is, bs, m), y + geom.GmHeight(is, bs, m)}
	}
	checks := map[string]*check{}
	for _, k := range []string{"page-range", "page-of", "size", "continuation", "order", "off-page", "outside-parent"} {
		checks[k] = &check{}
	}
	const slack = 64 // one CSS pixel, in the layout's 1/64 px

	// Per record: page range, size, off-page; per box: pages seen.
	// WHICH OVERFLOW CSS ALLOWS: a child may leave its parent when it is
	// out of the parent's flow (a float, a positioned or transformed box), has
	// a negative margin, or the parent's size in that axis is not `auto`
	// (CSS 2.1 11.1: content overflows a box whose size it does not set).
	style := func(box int32, prop string) string {
		if box < 0 {
			return ""
		}
		el := d.BoxAt(eng, box, boxtree.BfEl())
		if el < 0 {
			return ""
		}
		return d.Value(el, prop)
	}
	escapes := func(box int32) bool {
		if f := style(box, "float"); f != "" && f != "none" {
			return true
		}
		if ps := style(box, "position"); ps != "" && ps != "static" {
			return true
		}
		if t := style(box, "transform"); t != "" && t != "none" {
			return true
		}
		for _, m := range []string{"margin-top", "margin-right", "margin-bottom", "margin-left", "text-indent", "letter-spacing", "word-spacing"} {
			if strings.HasPrefix(style(box, m), "-") {
				return true
			}
		}
		return false
	}
	who := func(box int32) string {
		if box < 0 {
			return "anonymous"
		}
		el := d.BoxAt(eng, box, boxtree.BfEl())
		if el < 0 {
			return fmt.Sprintf("box %d (anonymous)", box)
		}
		s := fmt.Sprintf("box %d <%s", box, d.TagName(el))
		if c := d.Attr(el, "class"); c != "" {
			s += " class=" + c
		}
		if m := d.BoxAt(eng, box, boxtree.BfMarker()); m > 0 {
			s += fmt.Sprintf(" marker=%d", m)
		}
		return s + ">"
	}
	sized := func(box int32, axis string) bool {
		for _, prop := range map[string][]string{"x": {"width", "max-width"}, "y": {"height", "max-height"}}[axis] {
			if v := style(box, prop); v != "" && v != "auto" && v != "none" {
				return true
			}
		}
		if ov := style(box, "overflow-"+axis); ov != "" && ov != "visible" {
			return true
		}
		return false
	}
	for i := int32(0); i < n; i++ {
		pg, box, f := at(i, round.RdFpPage()), at(i, round.RdFpBox()), at(i, round.RdFpFrag())
		if pg < 0 || pg >= pages {
			checks["page-range"].add("frag %d box %d on page %d of %d", f, box, pg, pages)
			continue
		}
		if fr(f, fragment.FfInlineSize()) < 0 || fr(f, fragment.FfBlockSize()) < 0 {
			checks["size"].add("frag %d box %d size %dx%d", f, box, fr(f, fragment.FfInlineSize()), fr(f, fragment.FfBlockSize()))
		}
		r := rectOf(i)
		if r.x1 > r.x0 && r.y1 > r.y0 && fr(f, fragment.FfBandSize()) < 0 {
			left, top := -p.AreaLeft(pg), -p.AreaTop(pg)
			right, bottom := left+p.BoxWidth(pg), top+p.BoxHeight(pg)
			if (r.x1 <= left || r.x0 >= right || r.y1 <= top || r.y0 >= bottom) && !escapes(box) {
				checks["off-page"].add("frag %d %s page %d at (%d,%d)-(%d,%d) page box (%d,%d)-(%d,%d)",
					f, who(box), pg, r.x0/64, r.y0/64, r.x1/64, r.y1/64, left/64, top/64, right/64, bottom/64)
			}
		}
	}
	for i := int32(0); i < n; i++ {
		pg, box, f := at(i, round.RdFpPage()), at(i, round.RdFpBox()), at(i, round.RdFpFrag())
		if box < 0 || fr(f, fragment.FfBreak()) < 0 || fr(f, fragment.FfBreak()) == fragment.FrNoteAnchor() {
			continue
		}
		found := false
		for j := int32(0); j < n && !found; j++ {
			found = j != i && at(j, round.RdFpBox()) == box && at(j, round.RdFpFrag()) != f && at(j, round.RdFpPage()) >= pg
		}
		if !found {
			checks["continuation"].add("box %d frag %d stopped on page %d (token %d) and has no later fragment", box, f, pg, fr(f, fragment.FfBreak()))
		}
	}

	// The page trees: one depth-first tree a page, in page order.
	type open struct {
		rec  int32
		left int32
	}
	trees := true
	treeEnd := int32(0)
	i := int32(0)
	lastPage := int32(-1)
	for i < n && trees {
		pg := at(i, round.RdFpPage())
		if pg <= lastPage {
			break // the out-of-flow and note sections start here
		}
		lastPage = pg
		stack := []open{{i, fr(at(i, round.RdFpFrag()), fragment.FfCount())}}
		i++
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.left == 0 {
				stack = stack[:len(stack)-1]
				continue
			}
			if i >= n || at(i, round.RdFpPage()) != pg {
				trees = false
				break
			}
			top.left--
			parent := top.rec
			pr, cr := rectOf(parent), rectOf(i)
			pf, cf := at(parent, round.RdFpFrag()), at(i, round.RdFpFrag())
			pbox, cbox := at(parent, round.RdFpBox()), at(i, round.RdFpBox())
			outX := cr.x0 < pr.x0-slack || cr.x1 > pr.x1+slack
			outY := cr.y0 < pr.y0-slack || cr.y1 > pr.y1+slack
			if fr(pf, fragment.FfBandSize()) < 0 && cr.x1 > cr.x0 && cr.y1 > cr.y0 &&
				((outX && !sized(pbox, "x") && !sized(cbox, "x")) || (outY && !sized(pbox, "y") && !sized(cbox, "y"))) && !escapes(cbox) {
				checks["outside-parent"].add("page %d %s frag %d (%d,%d)-(%d,%d) outside %s frag %d (%d,%d)-(%d,%d)",
					pg, who(cbox), cf, cr.x0/64, cr.y0/64, cr.x1/64, cr.y1/64,
					who(pbox), pf, pr.x0/64, pr.y0/64, pr.x1/64, pr.y1/64)
			}
			stack = append(stack, open{i, fr(cf, fragment.FfCount())})
			i++
		}
	}
	treeEnd = i
	firstPage := map[int32]int32{}
	for j := int32(0); j < treeEnd; j++ {
		if box, pg := at(j, round.RdFpBox()), at(j, round.RdFpPage()); box >= 0 {
			if fp, ok := firstPage[box]; !ok || pg < fp {
				firstPage[box] = pg
			}
		}
	}
	for box, pg := range firstPage {
		if got := p.PageOf(box); got != pg {
			checks["page-of"].add("%s first placed on page %d, PageOf says %d", who(box), pg, got)
		}
	}
	if trees {
		// ORDER: within the page trees a box that finished on a page does not
		// stop again on a later one -- its fragments go forward, the stopped
		// ones before the finished one. (A box finished on every page, a
		// repeated table header or a fixed box, is in order.)
		finished := map[int32]int32{}
		for j := int32(0); j < treeEnd; j++ {
			box, pg, f := at(j, round.RdFpBox()), at(j, round.RdFpPage()), at(j, round.RdFpFrag())
			if box >= 0 && fr(f, fragment.FfBreak()) == -1 {
				if fp, ok := finished[box]; !ok || pg < fp {
					finished[box] = pg
				}
			}
		}
		for j := int32(0); j < treeEnd; j++ {
			box, pg, f := at(j, round.RdFpBox()), at(j, round.RdFpPage()), at(j, round.RdFpFrag())
			if box < 0 || fr(f, fragment.FfBreak()) < 0 || fr(f, fragment.FfBreak()) == fragment.FrNoteAnchor() {
				continue
			}
			if fp, ok := finished[box]; ok && pg > fp {
				checks["order"].add("box %d finished on page %d but stops again on page %d", box, fp, pg)
			}
		}
	} else {
		checks["outside-parent"] = &check{}
	}
	out := map[string]any{"pages": pages, "placements": n, "trees": trees, "tree-records": treeEnd, "checks": checks}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
