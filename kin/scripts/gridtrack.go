// Does nome size a grid's tracks the way css-grid-2 §12.4 to §12.7 says?
//
// The corpus records the base size each track ends with. One of its cases is
// the spike P1.5's own answer -- `100px auto 1fr 3fr auto` in 600 resolving
// to 100 30 105 315 50 -- which was checked against an independent
// implementation when the spike was written, so it is evidence rather than a
// recording of today's behaviour.
//
// A second implementation here re-runs the four steps. And four invariants
// hold whatever the tracks are:
//
//   - every base size is at least what its minimum sizing function asks for;
//   - no base size is above a finite growth limit, unless the minimum
//     required it — §12.4 raises the limit to the base rather than clipping;
//   - the tracks never total more than the available space when something
//     could have absorbed it;
//   - and a grid with flexible tracks and positive free space uses ALL of it,
//     which is what `find the size of an fr` is for.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/gridtrack"
	"nome/port"
)

const (
	kindLength = iota
	kindAuto
	kindMinContent
	kindMaxContent
	kindFlex
)

const infinite = int32(-1)

type track struct{ minKind, minArg, maxKind, maxArg int32 }
type gitem struct{ track, min, max int32 }

type caseRow struct {
	name   string
	line   int
	avail  int32
	tracks []track
	items  []gitem
	want   []int32
	told   bool
}

func parseFn(fs []string, at int) (int32, int32, int, error) {
	switch fs[at] {
	case "auto":
		return kindAuto, 0, at + 1, nil
	case "min-content":
		return kindMinContent, 0, at + 1, nil
	case "max-content":
		return kindMaxContent, 0, at + 1, nil
	case "len", "flex":
		v, err := strconv.Atoi(fs[at+1])
		if err != nil {
			return 0, 0, 0, err
		}
		k := int32(kindLength)
		if fs[at] == "flex" {
			k = kindFlex
		}
		return k, int32(v), at + 2, nil
	}
	return 0, 0, 0, fmt.Errorf("%q is not a sizing function", fs[at])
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
		case "avail":
			v, err := strconv.Atoi(fs[1])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			rows = append(rows, caseRow{name: name, line: n, avail: int32(v)})
		case "track":
			mk, ma, next, err := parseFn(fs, 1)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			xk, xa, _, err := parseFn(fs, next)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n, err)
			}
			r := &rows[len(rows)-1]
			r.tracks = append(r.tracks, track{mk, ma, xk, xa})
		case "item":
			var v [3]int32
			for k := 0; k < 3; k++ {
				x, err := strconv.Atoi(fs[k+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[k] = int32(x)
			}
			r := &rows[len(rows)-1]
			r.items = append(r.items, gitem{v[0], v[1], v[2]})
		case "->":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				x, err := strconv.Atoi(fs[k])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.want = append(r.want, int32(x))
			}
			r.told = true
		default:
			return nil, fmt.Errorf("%s:%d: %q is not avail, track, item or ->",
				path, n, fs[0])
		}
	}
	return rows, sc.Err()
}

// --- §12.4 to §12.7 written a second time

func intrinsic(k int32) bool { return k != kindLength && k != kindFlex }

func size(tracks []track, items []gitem, avail int32) []int32 {
	n := len(tracks)
	base := make([]int32, n)
	limit := make([]int32, n)
	for i, t := range tracks {
		if t.minKind == kindLength {
			base[i] = t.minArg
		}
		limit[i] = infinite
		if t.maxKind == kindLength {
			limit[i] = t.maxArg
		}
		if limit[i] != infinite && limit[i] < base[i] {
			limit[i] = base[i]
		}
	}
	for i, t := range tracks {
		var lo, hi int32
		for _, it := range items {
			if int(it.track) != i {
				continue
			}
			if it.min > lo {
				lo = it.min
			}
			if it.max > hi {
				hi = it.max
			}
		}
		if intrinsic(t.minKind) {
			want := hi
			if t.minKind == kindMinContent {
				want = lo
			}
			if want > base[i] {
				base[i] = want
			}
		}
		if intrinsic(t.maxKind) {
			want := hi
			if t.maxKind == kindMinContent {
				want = lo
			}
			limit[i] = want
		}
		if limit[i] != infinite && limit[i] < base[i] {
			limit[i] = base[i]
		}
		// §12.5's last sentence: a growth limit that is still infinite
		// becomes the base size, which is what leaves the flexible tracks
		// for §12.7 to expand instead of §12.6 to grow.
		if limit[i] == infinite {
			limit[i] = base[i]
		}
	}
	used := func() int32 {
		s := int32(0)
		for _, b := range base {
			s += b
		}
		return s
	}
	for {
		free := avail - used()
		if free <= 0 {
			break
		}
		growable := 0
		for i := range tracks {
			if limit[i] == infinite || base[i] < limit[i] {
				growable++
			}
		}
		if growable == 0 {
			break
		}
		each := free / int32(growable)
		if each == 0 {
			each = 1
		}
		moved := int32(0)
		for i := range tracks {
			room := each
			if moved > free-1 {
				room = 0
			}
			if limit[i] != infinite && base[i]+room > limit[i] {
				room = limit[i] - base[i]
			}
			if room > 0 {
				base[i] += room
				moved += room
			}
		}
		if moved == 0 {
			break
		}
	}
	// find the size of an fr
	frozen := make([]bool, n)
	fr := int32(0)
	for {
		leftover := avail
		factors := int32(0)
		for i, t := range tracks {
			if t.maxKind == kindFlex && !frozen[i] {
				factors += t.maxArg
			} else {
				leftover -= base[i]
			}
		}
		if factors < 1000 {
			factors = 1000
		}
		if leftover < 0 {
			leftover = 0
		}
		hyp := leftover * 1000 / factors
		restart := false
		for i, t := range tracks {
			if t.maxKind == kindFlex && !frozen[i] && hyp*t.maxArg/1000 < base[i] {
				frozen[i] = true
				restart = true
			}
		}
		fr = hyp
		if !restart {
			break
		}
	}
	for i, t := range tracks {
		if t.maxKind == kindFlex {
			if want := fr * t.maxArg / 1000; want > base[i] {
				base[i] = want
			}
		}
	}
	// §12.8, stretch auto tracks: equal SHARES of the free space, not equal
	// sizes.
	autos := 0
	for _, t := range tracks {
		if t.maxKind == kindAuto {
			autos++
		}
	}
	if autos > 0 {
		if free := avail - used(); free > 0 {
			share := free / int32(autos)
			for i, t := range tracks {
				if t.maxKind == kindAuto {
					base[i] += share
				}
			}
		}
	}
	return base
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

	rows, err := readCases(filepath.Join(repo, "test", "grid", "tracks.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	tcells, icells, sizes := port.NewCells(), port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(tcells, 0)
		for _, t := range row.tracks {
			for _, v := range []int32{t.minKind, t.minArg, t.maxKind, t.maxArg} {
				port.CellsPush(tcells, v)
			}
		}
		port.CellsDrop(icells, 0)
		for _, it := range row.items {
			for _, v := range []int32{it.track, it.min, it.max} {
				port.CellsPush(icells, v)
			}
		}
		gridtrack.GtSize(tcells, icells, sizes, row.avail, 1)
		var got []int32
		for i := 0; i < len(row.tracks); i++ {
			got = append(got, gridtrack.GtBase(sizes, int32(i)))
		}

		if !row.told {
			note(fmt.Sprintf("%s (line %d): no answer recorded -- nome says "+
				"`-> %v`", row.name, row.line, got))
		} else {
			if fmt.Sprint(got) != fmt.Sprint(row.want) {
				note(fmt.Sprintf("%s (line %d): %v, the corpus says %v",
					row.name, row.line, got, row.want))
				continue
			}
			pass++
		}

		want := size(row.tracks, row.items, row.avail)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("%s (line %d): %v, the harness says %v",
				row.name, row.line, got, want))
			continue
		}
		pass++

		bad := false
		total := int32(0)
		flexible := false
		for i, t := range row.tracks {
			total += got[i]
			if t.maxKind == kindFlex {
				flexible = true
			}
			if t.minKind == kindLength && got[i] < t.minArg {
				note(fmt.Sprintf("%s (line %d): track %d is %d and its "+
					"minimum is %d", row.name, row.line, i, got[i], t.minArg))
				bad = true
				break
			}
			if t.maxKind == kindLength && got[i] > t.maxArg &&
				!(t.minKind == kindLength && t.minArg > t.maxArg) {
				note(fmt.Sprintf("%s (line %d): track %d is %d and its "+
					"maximum is %d", row.name, row.line, i, got[i], t.maxArg))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++

		// AND `gt-maximise` ON ITS OWN, straight after `gt-init`, where the
		// growth limits are still infinite. The whole pipeline never shows
		// that state -- §12.5's last sentence makes every limit finite
		// before maximise runs -- so a bound that only matters to a caller
		// who stops half way needs a caller who stops half way.
		gridtrack.GtInit(tcells, sizes)
		gridtrack.GtMaximise(tcells, sizes, row.avail)
		partial := int32(0)
		for i := range row.tracks {
			partial += gridtrack.GtBase(sizes, int32(i))
		}
		if partial > row.avail && row.avail > 0 {
			note(fmt.Sprintf("%s (line %d): init and maximise alone total "+
				"%d of %d", row.name, row.line, partial, row.avail))
			continue
		}
		// A TRACK WHOSE GROWTH LIMIT IS STILL INFINITE ABSORBS EVERYTHING.
		// After `gt-init` alone, every intrinsic and flexible maximum has an
		// infinite limit, so maximise has somewhere to put all the free
		// space and the tracks must total the container exactly.
		bottomless := false
		floor := int32(0)
		for _, t := range row.tracks {
			if t.maxKind != kindLength {
				bottomless = true
			}
			if t.minKind == kindLength {
				floor += t.minArg
			}
		}
		if bottomless && row.avail > floor && partial != row.avail {
			note(fmt.Sprintf("%s (line %d): a track has no growth limit and "+
				"init plus maximise total %d of %d", row.name, row.line,
				partial, row.avail))
			continue
		}
		for i, t := range row.tracks {
			b := gridtrack.GtBase(sizes, int32(i))
			if t.maxKind == kindLength && b > t.maxArg &&
				!(t.minKind == kindLength && t.minArg > t.maxArg) {
				note(fmt.Sprintf("%s (line %d): init and maximise alone put "+
					"track %d at %d past its maximum of %d", row.name,
					row.line, i, b, t.maxArg))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++
		// re-run the whole thing so the invariants below see the real answer
		gridtrack.GtSize(tcells, icells, sizes, row.avail, 1)

		// a grid with a flexible track and room to spare uses the room
		if flexible && total < row.avail {
			note(fmt.Sprintf("%s (line %d): the tracks total %d of %d and "+
				"one of them is flexible", row.name, row.line, total, row.avail))
			continue
		}
		pass++
	}

	fmt.Printf("  %d track lists\n", len(rows))
	if len(rows) < 8 {
		fmt.Printf("  FAIL only %d track lists\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  gridtrack: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
