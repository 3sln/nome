// Does nome turn a `<grid-line>` into the line number css-grid-2 §8.3 says?
//
// THE CORPUS LEADS WITH THE SPECIFICATION'S OWN WORKED EXAMPLE -- an
// eight-column grid whose nine lines are named A B C A B C A B C, and
// eleven declarations printed with their answers. Transcribed, not derived,
// which is the strongest a corpus gets. The second worked example, about
// which side a span may reach into, is the twelfth.
//
// The second implementation here is a different algorithm rather than the
// same arithmetic twice: it MATERIALISES the sequence of lines carrying a
// name -- the explicit ones, then the implicit ones on the relevant side,
// which is what "all implicit grid lines are assumed to have that name"
// means -- and indexes into it. The module counts and extrapolates; this
// enumerates and subscripts, and they must agree.
//
// Four invariants hold whatever the grid is:
//
//   - a placed item's start is strictly before its end, so no item is empty
//     or inside out;
//   - the Nth line with a name is strictly before the (N+1)th, both
//     directions, which is what makes "the Nth" mean anything;
//   - swapping a definite pair changes nothing, because §8.3.1 swaps them
//     back;
//   - and an unnamed span of N covers exactly N tracks.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gridline"
	"nome/port"
)

type value struct {
	kind, n, name, area int32
}

type namedLine struct {
	name, line int32
}

type useCase struct {
	name       string
	line       int
	tracks     int32
	lines      []namedLine
	a, b       value
	wantStart  int32
	wantEnd    int32
	wantAuto   bool
	wantSpan   int32
}

// the interning the cascade would do, kept here because strings are not
// this module's business
type pool struct {
	ids map[string]int32
}

func newPool() *pool { return &pool{ids: map[string]int32{}} }

func (p *pool) id(s string) int32 {
	if s == "" {
		return gridline.GlUnnamed()
	}
	if v, ok := p.ids[s]; ok {
		return v
	}
	v := int32(len(p.ids) + 1)
	p.ids[s] = v
	return v
}

func isInt(t string) bool {
	_, err := strconv.Atoi(t)
	return err == nil
}

// `auto` | `span` [int] [ident] | int [ident] | ident [int]
func parseValue(ts []string, side int, p *pool) (value, error) {
	if len(ts) == 0 {
		return value{}, fmt.Errorf("an empty <grid-line>")
	}
	if ts[0] == "auto" {
		return value{kind: gridline.GlAuto()}, nil
	}
	if ts[0] == "span" {
		v := value{kind: gridline.GlSpan(), n: 1}
		for _, t := range ts[1:] {
			if isInt(t) {
				k, _ := strconv.Atoi(t)
				v.n = int32(k)
			} else {
				v.name = p.id(t)
			}
		}
		return v, nil
	}
	if ts[0] == "ident" {
		if len(ts) != 2 {
			return value{}, fmt.Errorf("`ident <name>`")
		}
		tail := "-start"
		if side == 1 {
			tail = "-end"
		}
		return value{kind: gridline.GlIdent(), n: 1, name: p.id(ts[0+1]),
			area: p.id(ts[1] + tail)}, nil
	}
	v := value{kind: gridline.GlLine()}
	got := false
	for _, t := range ts {
		if isInt(t) {
			k, _ := strconv.Atoi(t)
			v.n, got = int32(k), true
		} else {
			v.name = p.id(t)
		}
	}
	if !got {
		// A BARE CUSTOM-IDENT, which looks for the area's edge first
		tail := "-start"
		if side == 1 {
			tail = "-end"
		}
		return value{kind: gridline.GlIdent(), n: 1, name: v.name,
			area: p.id(ts[0] + tail)}, nil
	}
	return v, nil
}

func readCases(path string) ([]useCase, *pool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	p := newPool()
	var cases []useCase
	var lines []namedLine
	tracks := int32(0)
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
		ts := strings.Fields(s)
		switch ts[0] {
		case "grid":
			v, err := strconv.Atoi(ts[1])
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			tracks = int32(v)
			lines = nil
		case "name":
			if len(ts) != 3 {
				return nil, nil, fmt.Errorf("%s:%d: `name <id> <line>`",
					path, n)
			}
			v, err := strconv.Atoi(ts[2])
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			lines = append(lines, namedLine{p.id(ts[1]), int32(v)})
		case "place":
			cut := -1
			for i, t := range ts {
				if t == "/" {
					cut = i
				}
			}
			if cut < 0 {
				return nil, nil, fmt.Errorf("%s:%d: `place <a> / <b>`",
					path, n)
			}
			a, err := parseValue(ts[1:cut], 0, p)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			b, err := parseValue(ts[cut+1:], 1, p)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			held := make([]namedLine, len(lines))
			copy(held, lines)
			cases = append(cases, useCase{name: name, line: n,
				tracks: tracks, lines: held, a: a, b: b})
		case "->":
			if len(cases) == 0 {
				return nil, nil, fmt.Errorf("%s:%d: an answer with no case",
					path, n)
			}
			c := &cases[len(cases)-1]
			if ts[1] == "auto" {
				v, err := strconv.Atoi(ts[2])
				if err != nil {
					return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				c.wantAuto, c.wantSpan = true, int32(v)
			} else {
				x, err := strconv.Atoi(ts[1])
				if err != nil {
					return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				y, err := strconv.Atoi(ts[2])
				if err != nil {
					return nil, nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				c.wantStart, c.wantEnd = int32(x), int32(y)
			}
		default:
			return nil, nil, fmt.Errorf("%s:%d: no such line %q", path, n,
				ts[0])
		}
	}
	return cases, p, sc.Err()
}

func fillLines(ls []namedLine) *port.Cells {
	cs := port.NewCells()
	for _, l := range ls {
		port.CellsPush(cs, l.name)
		port.CellsPush(cs, l.line)
	}
	return cs
}

func fillVals(a, b value) *port.Cells {
	cs := port.NewCells()
	for _, v := range []value{a, b} {
		port.CellsPush(cs, v.kind)
		port.CellsPush(cs, v.n)
		port.CellsPush(cs, v.name)
		port.CellsPush(cs, v.area)
	}
	return cs
}

// THE SEQUENCE OF LINES CARRYING A NAME, materialised. Forward: the
// explicit ones in order, then the implicit lines endward of the explicit
// grid. Backward: the explicit ones from the end, then the implicit lines
// startward. `want` is 1-based.
func nth(ls []namedLine, tracks, name, want int32) int32 {
	var seq []int32
	// ONE LINE IS ONE ENTRY IN THE SEQUENCE however many times it carries
	// the name: §8.3 counts `lines with that name`, and `[a a] 1fr` is
	// legal, as is a subgrid inheriting a name it also declares itself.
	add := func(line int32) {
		if len(seq) > 0 && seq[len(seq)-1] == line {
			return
		}
		seq = append(seq, line)
	}
	if want > 0 {
		for _, l := range ls {
			if l.name == name {
				add(l.line)
			}
		}
		for at := tracks + 2; int32(len(seq)) < want; at++ {
			seq = append(seq, at)
		}
		return seq[want-1]
	}
	for i := len(ls) - 1; i >= 0; i-- {
		if ls[i].name == name {
			add(ls[i].line)
		}
	}
	for at := int32(0); int32(len(seq)) < -want; at-- {
		seq = append(seq, at)
	}
	return seq[-want-1]
}

// and the same for a span, which may only reach the implicit lines on the
// side it is travelling towards
func spanTo(ls []namedLine, tracks, name, howfar, from, way int32) int32 {
	if name == gridline.GlUnnamed() {
		return from + howfar*way
	}
	var seq []int32
	add := func(line int32) {
		if len(seq) > 0 && seq[len(seq)-1] == line {
			return
		}
		seq = append(seq, line)
	}
	if way > 0 {
		for _, l := range ls {
			if l.name == name && l.line > from {
				add(l.line)
			}
		}
		at := tracks + 2
		if at <= from {
			at = from + 1
		}
		for int32(len(seq)) < howfar {
			seq = append(seq, at)
			at++
		}
		return seq[howfar-1]
	}
	for i := len(ls) - 1; i >= 0; i-- {
		if ls[i].name == name && ls[i].line < from {
			add(ls[i].line)
		}
	}
	at := int32(0)
	if at >= from {
		at = from - 1
	}
	for int32(len(seq)) < howfar {
		seq = append(seq, at)
		at--
	}
	return seq[howfar-1]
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

	cases, _, err := readCases(filepath.Join(repo, "test", "grid",
		"lines.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	grids := 0
	var was []namedLine
	wasTracks := int32(-1)
	for _, c := range cases {
		if c.tracks != wasTracks || len(c.lines) != len(was) {
			grids++
			wasTracks, was = c.tracks, c.lines
		}
		// the precondition the module states: every named line is inside
		// the explicit grid
		for _, l := range c.lines {
			if l.line < 1 || l.line > c.tracks+1 {
				note(fmt.Sprintf("%s (line %d): a named line at %d in a "+
					"grid of %d tracks", c.name, c.line, l.line, c.tracks))
			}
		}
		ls := fillLines(c.lines)
		vs := fillVals(c.a, c.b)
		placed := gridline.GlPlaced(ls, c.tracks, vs) == 1
		span := gridline.GlSpanSize(ls, c.tracks, vs)
		bad := ""
		if c.wantAuto {
			if placed {
				bad = fmt.Sprintf("placed at %d..%d, the corpus says it is "+
					"auto-placed", gridline.GlStart(ls, c.tracks, vs),
					gridline.GlEnd(ls, c.tracks, vs))
			} else if span != c.wantSpan {
				bad = fmt.Sprintf("spans %d and the corpus says %d", span,
					c.wantSpan)
			}
		} else {
			if !placed {
				bad = fmt.Sprintf("auto-placed with a span of %d, the "+
					"corpus says %d..%d", span, c.wantStart, c.wantEnd)
			} else {
				at := gridline.GlStart(ls, c.tracks, vs)
				to := gridline.GlEnd(ls, c.tracks, vs)
				if at != c.wantStart || to != c.wantEnd {
					bad = fmt.Sprintf("%d..%d and the corpus says %d..%d",
						at, to, c.wantStart, c.wantEnd)
				}
			}
		}
		if bad == "" {
			bad = properties(c.lines, c.tracks, c.a, c.b)
		}
		if bad != "" {
			note(fmt.Sprintf("%s (line %d): %s", c.name, c.line, bad))
		} else {
			pass++
		}
	}

	// THE SECOND IMPLEMENTATION AND THE INVARIANTS, over grids and values
	// the corpus does not reach.
	swept, bad := 0, ""
	whole := []namedLine{{1, 2}, {2, 3}, {1, 5}, {3, 5}, {2, 8}}
	// EVERY NAMED LINE LIES WITHIN THE EXPLICIT GRID -- names come from the
	// track list and from `grid-template-areas`, which is what defines that
	// grid -- so a narrow grid gets the names that fit in it and not the
	// others.
	within := func(tracks int32) []namedLine {
		var out []namedLine
		for _, l := range whole {
			if l.line >= 1 && l.line <= tracks+1 {
				out = append(out, l)
			}
		}
		return out
	}
	for tracks := int32(0); tracks <= 9 && bad == ""; tracks++ {
		table := within(tracks)
		for _, name := range []int32{1, 2, 3, 4} {
			// the Nth line with a name, both directions, against the
			// enumeration -- and strictly ordered
			var last int32
			for want := int32(1); want <= 8; want++ {
				got := gridline.GlNamedNth(fillLines(table), tracks, name,
					want)
				swept++
				if w := nth(table, tracks, name, want); got != w {
					bad = fmt.Sprintf("line %d called %d in %d tracks is "+
						"%d, the enumeration says %d", want, name, tracks,
						got, w)
					break
				}
				if want > 1 && got <= last {
					bad = fmt.Sprintf("line %d called %d is %d, after %d",
						want, name, got, last)
					break
				}
				last = got
			}
			for want := int32(-1); want >= -8 && bad == ""; want-- {
				got := gridline.GlNamedNth(fillLines(table), tracks, name,
					want)
				swept++
				if w := nth(table, tracks, name, want); got != w {
					bad = fmt.Sprintf("line %d called %d in %d tracks is "+
						"%d, the enumeration says %d", want, name, tracks,
						got, w)
					break
				}
				if want < -1 && got >= last {
					bad = fmt.Sprintf("line %d called %d is %d, after %d",
						want, name, got, last)
					break
				}
				last = got
			}
			// and where a span lands, in both directions
			for _, way := range []int32{1, -1} {
				for from := int32(-2); from <= 11 && bad == ""; from++ {
					for howfar := int32(1); howfar <= 4; howfar++ {
						swept++
						got := gridline.GlSpanTo(fillLines(table), tracks,
							name, howfar, from, way)
						if w := spanTo(table, tracks, name, howfar, from,
							way); got != w {
							bad = fmt.Sprintf("a span of %d %d-ward from "+
								"%d in %d tracks lands at %d, the "+
								"enumeration says %d", howfar, way, from,
								tracks, got, w)
							break
						}
						if way > 0 && got <= from {
							bad = fmt.Sprintf("an endward span from %d "+
								"landed at %d", from, got)
							break
						}
						if way < 0 && got >= from {
							bad = fmt.Sprintf("a startward span from %d "+
								"landed at %d", from, got)
							break
						}
					}
				}
			}
		}
	}

	// every pair of value shapes, over the same table
	shapes := []value{
		{gridline.GlAuto(), 0, 0, 0},
		{gridline.GlLine(), 2, 0, 0},
		{gridline.GlLine(), -1, 0, 0},
		{gridline.GlLine(), -3, 0, 0},
		{gridline.GlLine(), 2, 1, 0},
		{gridline.GlLine(), -2, 2, 0},
		{gridline.GlSpan(), 1, 0, 0},
		{gridline.GlSpan(), 3, 0, 0},
		{gridline.GlSpan(), 2, 1, 0},
		{gridline.GlIdent(), 1, 1, 3},
		{gridline.GlIdent(), 1, 4, 4},
	}
	for tracks := int32(1); tracks <= 9 && bad == ""; tracks++ {
		table := within(tracks)
		for _, a := range shapes {
			for _, b := range shapes {
				swept++
				if why := properties(table, tracks, a, b); why != "" {
					bad = fmt.Sprintf("%d tracks, %v / %v: %s", tracks, a, b,
						why)
					break
				}
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d cases, %d grids, %d swept\n", len(cases), grids, swept)
	if len(cases) < 25 {
		fmt.Printf("  FAIL only %d cases\n", len(cases))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  gridline: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func properties(ls []namedLine, tracks int32, a, b value) string {
	cs := fillLines(ls)
	vs := fillVals(a, b)
	placed := gridline.GlPlaced(cs, tracks, vs) == 1
	span := gridline.GlSpanSize(cs, tracks, vs)
	if span < 1 {
		return fmt.Sprintf("a span of %d", span)
	}
	// TWO SPANS MEAN NO PLACEMENT, §8.3.1 having removed the end one
	both := gridline.GlBothSpans(vs) == 1
	if both && placed {
		return "two spans and yet a placement"
	}
	if !placed {
		// `IF THE PLACEMENT CONTAINS ONLY A SPAN FOR A NAMED LINE, REPLACE
		// IT WITH A SPAN OF 1`
		named := (a.kind == gridline.GlSpan() && a.name != 0) ||
			(b.kind == gridline.GlSpan() && b.name != 0 && !both)
		if named && span != 1 {
			return fmt.Sprintf("an auto-placed span of a named line is %d",
				span)
		}
		return ""
	}
	at := gridline.GlStart(cs, tracks, vs)
	to := gridline.GlEnd(cs, tracks, vs)
	if at >= to {
		return fmt.Sprintf("starts at %d and ends at %d", at, to)
	}
	if to-at != span {
		return fmt.Sprintf("%d..%d is not a span of %d", at, to, span)
	}
	// AN UNNAMED SPAN OF N COVERS EXACTLY N TRACKS
	if a.kind == gridline.GlSpan() && a.name == 0 && !both && to-at != a.n {
		return fmt.Sprintf("span %d covers %d", a.n, to-at)
	}
	if b.kind == gridline.GlSpan() && b.name == 0 && !both && to-at != b.n {
		return fmt.Sprintf("span %d covers %d", b.n, to-at)
	}
	// SWAPPING A DEFINITE PAIR CHANGES NOTHING, because §8.3.1 swaps back
	definite := func(v value) bool {
		return v.kind == gridline.GlLine() || v.kind == gridline.GlIdent()
	}
	if definite(a) && definite(b) {
		// the idents carry a side-dependent area name, so only swap the
		// shapes that do not
		if a.kind == gridline.GlLine() && b.kind == gridline.GlLine() {
			other := fillVals(b, a)
			if gridline.GlStart(cs, tracks, other) != at ||
				gridline.GlEnd(cs, tracks, other) != to {
				return fmt.Sprintf("swapping gives %d..%d rather than %d..%d",
					gridline.GlStart(cs, tracks, other),
					gridline.GlEnd(cs, tracks, other), at, to)
			}
		}
	}
	return ""
}
