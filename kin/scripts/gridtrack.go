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
	kindPercent
	kindFitContent
	kindFitPercent
)

const infinite = int32(-1)

type track struct{ minKind, minArg, maxKind, maxArg int32 }
type gitem struct{ track, span, least, min, max int32 }

type caseRow struct {
	name       string
	line       int
	avail      int32
	constraint int32
	tracks     []track
	items      []gitem
	want       []int32
	tops       []int32
	told       bool
}

func parseFn(fs []string, at int) (int32, int32, int, error) {
	switch fs[at] {
	case "auto":
		return kindAuto, 0, at + 1, nil
	case "min-content":
		return kindMinContent, 0, at + 1, nil
	case "max-content":
		return kindMaxContent, 0, at + 1, nil
	case "len", "flex", "pct", "fit", "fit-pct":
		v, err := strconv.Atoi(fs[at+1])
		if err != nil {
			return 0, 0, 0, err
		}
		k := int32(kindLength)
		if fs[at] == "flex" {
			k = kindFlex
		}
		// A PERCENTAGE IN HUNDREDTHS, which is `nome.background`'s scale: 33.5%
		// is 3350. The module rewrites it before §12 runs (D723).
		if fs[at] == "pct" {
			k = kindPercent
		}
		// `fit N` is fit-content(N) with a length limit and `fit-pct N` with a
		// percentage one -- two spellings because the rewrite tells them apart
		// and §12 does not (D724).
		if fs[at] == "fit" {
			k = kindFitContent
		}
		if fs[at] == "fit-pct" {
			k = kindFitPercent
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
			rows = append(rows, caseRow{name: name, line: n,
				avail: int32(v)})
		case "constraint":
			if len(rows) == 0 {
				return nil, fmt.Errorf("%s:%d: a constraint with no grid",
					path, n)
			}
			switch fs[1] {
			case "definite":
				rows[len(rows)-1].constraint = 0
			case "min-content":
				rows[len(rows)-1].constraint = 1
			case "max-content":
				rows[len(rows)-1].constraint = 2
			default:
				return nil, fmt.Errorf("%s:%d: %q is not a constraint",
					path, n, fs[1])
			}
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
		case "item", "span":
			// `item <track> <minimum> <min-content> <max-content>` and
			// `span <track> <span> <minimum> <min-content> <max-content>`
			want := 4
			if fs[0] == "span" {
				want = 5
			}
			v := make([]int32, want)
			for k := 0; k < want; k++ {
				if k+1 >= len(fs) {
					return nil, fmt.Errorf("%s:%d: %s wants %d numbers",
						path, n, fs[0], want)
				}
				x, err := strconv.Atoi(fs[k+1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				v[k] = int32(x)
			}
			r := &rows[len(rows)-1]
			if fs[0] == "span" {
				r.items = append(r.items,
					gitem{v[0], v[1], v[2], v[3], v[4]})
			} else {
				r.items = append(r.items, gitem{v[0], 1, v[1], v[2], v[3]})
			}
			it := r.items[len(r.items)-1]
			// the specification's own note, and the corpus has to obey it:
			// `minimum contribution <= min-content contribution <=
			// max-content contribution`
			if it.least > it.min || it.min > it.max {
				return nil, fmt.Errorf("%s:%d: contributions %d %d %d are "+
					"not in order", path, n, it.least, it.min, it.max)
			}
			if it.span < 1 {
				return nil, fmt.Errorf("%s:%d: a span of %d", path, n,
					it.span)
			}
		case "limits":
			r := &rows[len(rows)-1]
			for k := 1; k < len(fs); k++ {
				x, err := strconv.Atoi(fs[k])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", path, n, err)
				}
				r.tops = append(r.tops, int32(x))
			}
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
			return nil, fmt.Errorf("%s:%d: %q is not avail, constraint, track, item, span, limits or ->",
				path, n, fs[0])
		}
	}
	return rows, sc.Err()
}

// --- §12.4 to §12.7 written a second time

func intrinsic(k int32) bool { return k != kindLength && k != kindFlex }

// Has a fit-content() track reached its argument? An INFINITE growth limit has
// reached nothing, which the sentinel makes worth writing out.
func fitReached(tracks []track, limit []int32, i int) bool {
	if tracks[i].maxKind != kindFitContent {
		return false
	}
	return limit[i] != infinite && limit[i] >= tracks[i].maxArg
}

// §12.5's SECOND HALF, transcribed from the specification's step list
// rather than from the module: `increase sizes to accommodate spanning items
// crossing content-sized tracks`, and §12.5.1's `distributing extra space
// across spanned tracks` underneath it.
//
// The specification warns that this is not derivable -- `there is no single
// way to satisfy intrinsic sizing constraints when items span across
// multiple tracks ... this algorithm embodies a number of heuristics` -- so
// agreement between two transcriptions is the only check there can be.
// §12.5's step after the one below: `increase sizes to accommodate spanning
// items crossing flexible tracks`. It is `the previous step` with three
// changes, and it takes all such items TOGETHER rather than grouped by span
// size -- including items inside a single flexible track, which the first
// half never looked at because that half is `for each track with an
// intrinsic track sizing function AND NOT A FLEXIBLE SIZING FUNCTION`.
func spanningFlex(tracks []track, items []gitem, base, limit []int32) {
	n := len(tracks)
	flexOf := func(i int) int32 {
		if tracks[i].maxKind == kindFlex {
			return tracks[i].maxArg
		}
		return 0
	}
	// `distributing space only to flexible tracks (i.e. treating all other
	// tracks as having a fixed sizing function)`
	affects := func(i, phase int) bool {
		if tracks[i].maxKind != kindFlex {
			return false
		}
		t := tracks[i]
		switch phase {
		case 0:
			return intrinsic(t.minKind)
		case 1:
			return t.minKind == kindMinContent || t.minKind == kindMaxContent
		case 2:
			return t.minKind == kindMaxContent
		case 3:
			// a fit-content() track that has reached its argument is a FIXED
			// function and is in neither of the last two phases (D724)
			if t.maxKind == kindFitContent && fitReached(tracks, limit, i) {
				return false
			}
			return intrinsic(t.maxKind)
		}
		if t.maxKind == kindFitContent {
			return !fitReached(tracks, limit, i)
		}
		return t.maxKind == kindMaxContent
	}
	narrow := func(i, phase int) bool {
		if phase == 2 {
			return tracks[i].maxKind == kindMaxContent
		}
		return intrinsic(tracks[i].maxKind)
	}
	gives := func(it gitem, phase int) int32 {
		switch phase {
		case 0:
			return it.least
		case 1, 3:
			return it.min
		}
		return it.max
	}
	affected := func(i, phase int) int32 {
		if phase <= 2 {
			return base[i]
		}
		if limit[i] == infinite {
			return base[i]
		}
		return limit[i]
	}
	crossesFlex := func(it gitem) bool {
		for k := int32(0); k < it.span; k++ {
			if tracks[it.track+k].maxKind == kindFlex {
				return true
			}
		}
		return false
	}

	growable := map[int]bool{}
	for phase := 0; phase <= 4; phase++ {
		if phase == 3 {
			for i := range tracks {
				if limit[i] != infinite && limit[i] < base[i] {
					limit[i] = base[i]
				}
			}
		}
		planned := make([]int32, n)
		seen := make([]bool, n)
		for _, it := range items {
			if !crossesFlex(it) {
				continue
			}
			first := int(it.track)
			span := int(it.span)
			incr := make([]int32, n)
			frozen := make([]bool, n)
			anyNarrow := false
			for k := 0; k < span; k++ {
				if affects(first+k, phase) && narrow(first+k, phase) {
					anyNarrow = true
				}
			}
			takes := func(i, round int) bool {
				hit := affects(i, phase)
				if round == 1 {
					return !hit
				}
				if !hit {
					return false
				}
				if round == 0 || narrow(i, phase) {
					return true
				}
				return !anyNarrow && phase <= 2
			}
			ceiling := func(i int) int32 {
				// AND `fit-content()` IS IN BOTH SENTENCES (D724): for base
				// sizes the limit is `capped by its fit-content() argument
				// if any`, and for growth limits it is `otherwise its
				// fit-content() argument if it has a fit-content() track
				// sizing function, and infinity otherwise`.
				fit := infinite
				if tracks[i].maxKind == kindFitContent {
					fit = tracks[i].maxArg
				}
				if phase <= 2 {
					if fit == infinite {
						return limit[i]
					}
					if limit[i] == infinite || fit < limit[i] {
						return fit
					}
					return limit[i]
				}
				if growable[i] || limit[i] == infinite {
					return fit
				}
				return limit[i]
			}
			stop := func(i int, capped bool) int32 {
				if capped {
					return ceiling(i)
				}
				// `DISTRIBUTE SPACE BEYOND LIMITS` has no limit -- that is the
				// whole of it -- but a fit-content() track keeps one (D724),
				// because by then it `is treated as being a FIXED sizing
				// function of that argument`, and a fixed function does not
				// grow.
				if tracks[i].maxKind == kindFitContent {
					return tracks[i].maxArg
				}
				return infinite
			}
			// `the sum of the flexible sizing functions of all flexible
			// tracks spanned by the item`, fixed for the item
			whole := int32(0)
			for k := 0; k < span; k++ {
				whole += flexOf(first + k)
			}
			give := func(round int, space int32, capped, byRatio bool) int32 {
				for space > 0 {
					takers, ratio := 0, int32(0)
					for k := 0; k < span; k++ {
						if takes(first+k, round) && !frozen[first+k] {
							takers++
							ratio += flexOf(first + k)
						}
					}
					if takers == 0 {
						break
					}
					// `if the sum ... is greater than or equal to one,
					// according to the ratios ... and if the sum is less
					// than one, that proportion by ratio and the rest
					// equally`
					share := space
					if !byRatio || ratio == 0 {
						share = 0
					} else if whole < 1000 {
						share = space * whole / 1000
					}
					flat := space - share
					runRatio, runCount, moved := int32(0), int32(0), int32(0)
					for k := 0; k < span; k++ {
						t := first + k
						if !takes(t, round) || frozen[t] {
							continue
						}
						f := flexOf(t)
						room := int32(0)
						if ratio > 0 {
							room = share*(runRatio+f)/ratio -
								share*runRatio/ratio
						}
						room += flat*(runCount+1)/int32(takers) -
							flat*runCount/int32(takers)
						runRatio += f
						runCount++
						if room > space {
							room = space
						}
						top := stop(t, capped)
						at := affected(t, phase) + incr[t]
						if top != infinite {
							if at+room > top {
								room = top - at
							}
							if room < 0 {
								room = 0
							}
						}
						incr[t] += room
						space -= room
						moved += room
						if top != infinite &&
							affected(t, phase)+incr[t] >= top {
							frozen[t] = true
						}
					}
					if moved == 0 {
						break
					}
				}
				return space
			}

			var have int32
			for k := 0; k < span; k++ {
				have += affected(first+k, phase)
			}
			space := gives(it, phase) - have
			if space < 0 {
				space = 0
			}
			space = give(0, space, true, true)
			// the non-affected round goes to tracks with no flex factor, so
			// it is shared equally whatever the rule above says
			space = give(1, space, true, false)
			if space > 0 {
				for k := range frozen {
					frozen[k] = false
				}
				give(2, space, false, true)
			}
			for k := 0; k < span; k++ {
				t := first + k
				if !affects(t, phase) {
					continue
				}
				seen[t] = true
				if incr[t] > planned[t] {
					planned[t] = incr[t]
				}
			}
		}
		born := map[int]bool{}
		for i := range tracks {
			if !seen[i] {
				continue
			}
			if phase <= 2 {
				base[i] += planned[i]
				continue
			}
			if limit[i] == infinite {
				limit[i] = base[i] + planned[i]
				born[i] = true
			} else {
				limit[i] += planned[i]
			}
		}
		growable = born
	}
}

func spanning(tracks []track, items []gitem, base, limit []int32) {
	n := len(tracks)

	affects := func(i, phase int) bool {
		t := tracks[i]
		switch phase {
		case 0:
			return intrinsic(t.minKind)
		case 1:
			return t.minKind == kindMinContent || t.minKind == kindMaxContent
		case 2:
			return t.minKind == kindMaxContent
		case 3:
			// a fit-content() track that has reached its argument is a FIXED
			// function and is in neither of the last two phases (D724)
			if t.maxKind == kindFitContent && fitReached(tracks, limit, i) {
				return false
			}
			return intrinsic(t.maxKind)
		}
		if t.maxKind == kindFitContent {
			return !fitReached(tracks, limit, i)
		}
		return t.maxKind == kindMaxContent
	}
	// `distribute space beyond limits` picks by the MAXIMUM function, which
	// is a different question from the one that chose the affected set
	narrow := func(i, phase int) bool {
		if phase == 2 {
			return tracks[i].maxKind == kindMaxContent
		}
		return intrinsic(tracks[i].maxKind)
	}
	gives := func(it gitem, phase int) int32 {
		switch phase {
		case 0:
			return it.least
		case 1, 3:
			return it.min
		}
		return it.max
	}
	// `for infinite growth limits, substitute the track's base size`
	affected := func(i, phase int) int32 {
		if phase <= 2 {
			return base[i]
		}
		if limit[i] == infinite {
			return base[i]
		}
		return limit[i]
	}
	crossesFlex := func(it gitem) bool {
		for k := int32(0); k < it.span; k++ {
			if tracks[it.track+k].maxKind == kindFlex {
				return true
			}
		}
		return false
	}

	widest := 1
	for _, it := range items {
		if int(it.span) > widest {
			widest = int(it.span)
		}
	}
	growable := map[int]bool{}
	for span := 2; span <= widest; span++ {
		for phase := 0; phase <= 4; phase++ {
			if phase == 3 {
				// `if at this point any track's growth limit is now less
				// than its base size, increase its growth limit to match`
				for i := range tracks {
					if limit[i] != infinite && limit[i] < base[i] {
						limit[i] = base[i]
					}
				}
			}
			planned := make([]int32, n)
			seen := make([]bool, n)
			for _, it := range items {
				if int(it.span) != span || crossesFlex(it) {
					continue
				}
				first := int(it.track)
				incr := make([]int32, n)
				frozen := make([]bool, n)
				anyNarrow := false
				for k := 0; k < span; k++ {
					if affects(first+k, phase) && narrow(first+k, phase) {
						anyNarrow = true
					}
				}
				takes := func(i, round int) bool {
					hit := affects(i, phase)
					if round == 1 {
						return !hit
					}
					if !hit {
						return false
					}
					if round == 0 {
						return true
					}
					if narrow(i, phase) {
						return true
					}
					// `if there are no such tracks, then all affected
					// tracks` -- only where base sizes are affected
					return !anyNarrow && phase <= 2
				}
				ceiling := func(i int) int32 {
					// AND `fit-content()` IS IN BOTH SENTENCES (D724): for base
					// sizes the limit is `capped by its fit-content() argument
					// if any`, and for growth limits it is `otherwise its
					// fit-content() argument if it has a fit-content() track
					// sizing function, and infinity otherwise`.
					fit := infinite
					if tracks[i].maxKind == kindFitContent {
						fit = tracks[i].maxArg
					}
					if phase <= 2 {
						if fit == infinite {
							return limit[i]
						}
						if limit[i] == infinite || fit < limit[i] {
							return fit
						}
						return limit[i]
					}
					if growable[i] || limit[i] == infinite {
						return fit
					}
					return limit[i]
				}
				stop := func(i int, capped bool) int32 {
					if capped {
						return ceiling(i)
					}
					// `DISTRIBUTE SPACE BEYOND LIMITS` has no limit -- that is the
					// whole of it -- but a fit-content() track keeps one (D724),
					// because by then it `is treated as being a FIXED sizing
					// function of that argument`, and a fixed function does not
					// grow.
					if tracks[i].maxKind == kindFitContent {
						return tracks[i].maxArg
					}
					return infinite
				}
				hand := func(round int, space int32, capped bool) int32 {
					for space > 0 {
						takers := 0
						for k := 0; k < span; k++ {
							if takes(first+k, round) && !frozen[first+k] {
								takers++
							}
						}
						if takers == 0 {
							break
						}
						each := space / int32(takers)
						if each == 0 {
							each = 1
						}
						moved := int32(0)
						for k := 0; k < span; k++ {
							t := first + k
							if !takes(t, round) || frozen[t] {
								continue
							}
							room := each
							if room > space {
								room = space
							}
							top := stop(t, capped)
							at := affected(t, phase) + incr[t]
							if top != infinite {
								if at+room > top {
									room = top - at
								}
								if room < 0 {
									room = 0
								}
							}
							incr[t] += room
							space -= room
							moved += room
							if top != infinite &&
								affected(t, phase)+incr[t] >= top {
								frozen[t] = true
							}
						}
						if moved == 0 {
							break
						}
					}
					return space
				}

				var have int32
				for k := 0; k < span; k++ {
					have += affected(first+k, phase)
				}
				space := gives(it, phase) - have
				if space < 0 {
					space = 0
				}
				space = hand(0, space, true)
				space = hand(1, space, true)
				if space > 0 {
					for k := range frozen {
						frozen[k] = false
					}
					hand(2, space, false)
				}
				// `set the track's planned increase to that value` -- a
				// maximum, so the answer does not depend on item order
				for k := 0; k < span; k++ {
					t := first + k
					if !affects(t, phase) {
						continue
					}
					seen[t] = true
					if incr[t] > planned[t] {
						planned[t] = incr[t]
					}
				}
			}
			// `Update the tracks' affected sizes by adding in the planned
			// increase ... (if the affected size is an infinite growth
			// limit, set it to the track's base size plus the planned
			// increase.)` The parenthesis runs even when the increase is
			// zero, which is how a limit becomes finite without growing --
			// and only tracks some considered item actually spans are
			// touched.
			born := map[int]bool{}
			for i := range tracks {
				if !seen[i] {
					continue
				}
				if phase <= 2 {
					base[i] += planned[i]
					continue
				}
				if limit[i] == infinite {
					limit[i] = base[i] + planned[i]
					born[i] = true
				} else {
					limit[i] += planned[i]
				}
			}
			// `for the NEXT step`, so it is replaced and not accumulated
			growable = born
		}
	}
}

// frRange is §12.7.1 over a range of tracks, which the indefinite case of
// §12.7 needs per item.
func frRange(tracks []track, base []int32, space int32, from, span int) int32 {
	stop := from + span
	frozen := map[int]bool{}
	fr := int32(0)
	for {
		leftover := space
		factors := int32(0)
		for i := from; i < stop && i < len(tracks); i++ {
			if tracks[i].maxKind == kindFlex && !frozen[i] {
				factors += tracks[i].maxArg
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
		for i := from; i < stop && i < len(tracks); i++ {
			if tracks[i].maxKind == kindFlex && !frozen[i] &&
				hyp*tracks[i].maxArg/1000 < base[i] {
				frozen[i] = true
				restart = true
			}
		}
		fr = hyp
		if !restart {
			break
		}
	}
	return fr
}

// A PERCENTAGE TRACK, resolved before anything else and written again here
// rather than shared: §7.2.3.1 resolves a percentage against the container's
// content box, and treats it as `auto` when the container's size depends on its
// tracks -- which is exactly the two constraints. In hundredths, so 50% is 5000.
// Nought is `definite` here, which is the number the corpus reader writes and
// `gt-definite` answers.
func resolvePercents(tracks []track, avail int32, constraint int32) []track {
	out := make([]track, len(tracks))
	kind := func(k int32) int32 {
		if k == kindPercent {
			if constraint == 0 {
				return kindLength
			}
			return kindAuto
		}
		// AND `fit-content(<percentage>)` LOSES ITS CLAMP where the container is
		// indefinite (D724): §7.2.3 makes the track the smaller of
		// minmax(auto, max-content) and minmax(auto, limit), and a limit that
		// cannot be resolved cannot be the smaller of the two.
		if k == kindFitPercent {
			if constraint == 0 {
				return kindFitContent
			}
			return kindMaxContent
		}
		return k
	}
	arg := func(k, a int32) int32 {
		if k == kindPercent || k == kindFitPercent {
			if constraint == 0 {
				// rounded, which is what `lu-scale` does
				return int32((int64(avail)*int64(a) + 5000) / 10000)
			}
			return 0
		}
		return a
	}
	for i, t := range tracks {
		out[i] = track{kind(t.minKind), arg(t.minKind, t.minArg),
			kind(t.maxKind), arg(t.maxKind, t.maxArg)}
	}
	return out
}

func size(rawTracks []track, items []gitem, avail int32, constraint int32) []int32 {
	tracks := resolvePercents(rawTracks, avail, constraint)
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
	// §12.5, SIZE TRACKS TO FIT NON-SPANNING ITEMS -- `consider the items
	// in it with a span of 1`. Each minimum takes the contribution its own
	// function names, and there are THREE of them: `for min-content
	// minimums ... the min-content contributions`, `for max-content
	// minimums ... the max-content contributions`, `for auto minimums ...
	// the MINIMUM contributions`.
	for i, t := range tracks {
		var least, lo, hi int32
		saw := false
		for _, it := range items {
			if int(it.track) != i || it.span != 1 {
				continue
			}
			saw = true
			if it.least > least {
				least = it.least
			}
			if it.min > lo {
				lo = it.min
			}
			if it.max > hi {
				hi = it.max
			}
		}
		// `AND NOT A FLEXIBLE SIZING FUNCTION`: a `1fr` track is not sized
		// here at all, however few tracks its items span -- they belong to
		// the flexible step. And A TRACK WITH NO ITEM OF ITS OWN IS NOT SET
		// TO ZERO: every clause begins `consider the items in it with a
		// span of 1`, and with no such items there is nothing to take a
		// maximum of, so the growth limit stays infinite.
		if !saw || t.maxKind == kindFlex {
			continue
		}
		if intrinsic(t.minKind) {
			want := least
			if t.minKind == kindMinContent {
				want = lo
			}
			if t.minKind == kindMaxContent {
				want = hi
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
			// `For fit-content() maximums, furthermore clamp this growth limit
			// by the fit-content() argument` (D724)
			if t.maxKind == kindFitContent && t.maxArg < want {
				want = t.maxArg
			}
			limit[i] = want
		}
		if limit[i] != infinite && limit[i] < base[i] {
			limit[i] = base[i]
		}
	}
	spanning(tracks, items, base, limit)
	spanningFlex(tracks, items, base, limit)
	// §12.5's LAST sentence, and it is the last: a growth limit that is
	// still infinite becomes the base size, which is what leaves the
	// flexible tracks for §12.7 to expand instead of §12.6 to grow. Running
	// it before the spanning steps would destroy the infinite limits those
	// steps are built around.
	for i := range tracks {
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
	// §12.6's constraint clause: under a min-content constraint the free
	// space is zero, under a max-content constraint it is infinite -- which
	// is every track at its growth limit, all of them finite by now.
	maximised := false
	if constraint == 1 {
		maximised = true
	}
	if constraint == 2 {
		for i := range tracks {
			if limit[i] != infinite && limit[i] > base[i] {
				base[i] = limit[i]
			}
		}
		maximised = true
	}
	for !maximised {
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
	// §12.7's used flex fraction, which the constraint picks between
	fr := int32(0)
	switch constraint {
	case 1: // min-content: zero
	case 2: // max-content: the free space is INDEFINITE, so a maximum
		for i, t := range tracks {
			if t.maxKind != kindFlex {
				continue
			}
			want := base[i]
			if t.maxArg > 1000 {
				want = base[i] * 1000 / t.maxArg
			}
			if want > fr {
				fr = want
			}
		}
		for _, it := range items {
			crosses := false
			for k := it.track; k < it.track+it.span && int(k) < n; k++ {
				if tracks[k].maxKind == kindFlex {
					crosses = true
				}
			}
			if !crosses {
				continue
			}
			if want := frRange(tracks, base, it.max, int(it.track),
				int(it.span)); want > fr {
				fr = want
			}
		}
	default:
		fr = frRange(tracks, base, avail, 0, n)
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
	if autos > 0 && constraint == 0 {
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

	tcells, icells := port.NewCells(), port.NewCells()
	resolved := port.NewCells()
	sizes, scratch := port.NewCells(), port.NewCells()
	for _, row := range rows {
		port.CellsDrop(tcells, 0)
		for _, t := range row.tracks {
			for _, v := range []int32{t.minKind, t.minArg, t.maxKind, t.maxArg} {
				port.CellsPush(tcells, v)
			}
		}
		port.CellsDrop(icells, 0)
		for _, it := range row.items {
			for _, v := range []int32{it.track, it.span, it.least, it.min,
				it.max} {
				port.CellsPush(icells, v)
			}
		}
		port.CellsDrop(scratch, 0)
		// THE PERCENTAGES ARE RESOLVED FIRST (D723), which is what a caller
		// does: §12 is run over a track list with no percentages in it, and
		// `gt-resolve` is the one step between the two.
		//
		// AND THE ARENA IS REUSED ACROSS CASES, which is what a caller does
		// too -- one set of arenas for a whole document -- and is what makes
		// the module's `this arena is emptied` contract observable: a fresh
		// arena per case would agree with a `gt-resolve` that appended.
		gridtrack.GtResolve(tcells, row.avail, row.constraint, resolved)
		gridtrack.GtSize(resolved, icells, sizes, scratch, row.avail, 1,
			row.constraint)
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
		// GROWTH LIMITS, where a case records them: §12.6 to §12.8 only
		// move base sizes, so what is here after `gt-size` is what §12.5
		// left -- which is the only place the `infinitely growable`
		// machinery is visible at all.
		if len(row.tops) > 0 {
			var tops []int32
			for i := 0; i < len(row.tracks); i++ {
				tops = append(tops, gridtrack.GtLimit(sizes, int32(i)))
			}
			if fmt.Sprint(tops) != fmt.Sprint(row.tops) {
				note(fmt.Sprintf("%s (line %d): growth limits %v, the "+
					"corpus says %v", row.name, row.line, tops, row.tops))
				continue
			}
			pass++
		}

		want := size(row.tracks, row.items, row.avail, row.constraint)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			note(fmt.Sprintf("%s (line %d): %v, the harness says %v",
				row.name, row.line, got, want))
			continue
		}
		pass++

		bad := false
		total := int32(0)
		flexible := false
		crosses := false
		for _, it := range row.items {
			if it.span > 1 {
				crosses = true
			}
		}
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
			// a fixed maximum is not a wall once items span tracks: see
			// §12.5.1's `distribute space beyond limits`
			if !crosses && t.maxKind == kindLength && got[i] > t.maxArg &&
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

		// EVERY INVARIANT BELOW IS ABOUT A DEFINITE CONTAINER. A grid
		// being measured under a min-content or max-content constraint has
		// no available space to fill, so `the tracks total the container`
		// is not a claim about it -- `avail` is a number the row carries
		// and not a size the grid is being fitted to.
		if row.constraint != 0 {
			continue
		}

		// AND `gt-maximise` ON ITS OWN, straight after `gt-init`, where the
		// growth limits are still infinite. The whole pipeline never shows
		// that state -- §12.5's last sentence makes every limit finite
		// before maximise runs -- so a bound that only matters to a caller
		// who stops half way needs a caller who stops half way.
		// AND `gt-maximise` UNDER A MAX-CONTENT CONSTRAINT WITH THE LIMITS
		// STILL INFINITE, which is the one state where `every track
		// reaches its growth limit` has to mean something other than what
		// it says: an infinite limit is spelled -1, and a track sent to it
		// would come out negative. The whole pipeline never shows this
		// state -- §12.5's last sentence makes every limit finite first --
		// but `gt-maximise` is public and this caller stops half way.
		gridtrack.GtInit(tcells, sizes)
		gridtrack.GtMaximise(tcells, sizes, row.avail, gridtrack.GtUnderMax())
		for i := range row.tracks {
			if gridtrack.GtBase(sizes, int32(i)) < 0 {
				note(fmt.Sprintf("%s (line %d): track %d is %d after init "+
					"and a max-content maximise", row.name, row.line, i,
					gridtrack.GtBase(sizes, int32(i))))
				break
			}
		}

		gridtrack.GtInit(tcells, sizes)
		gridtrack.GtMaximise(tcells, sizes, row.avail, gridtrack.GtDefinite())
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
		// A FIXED MAXIMUM IS NOT A WALL ONCE ITEMS SPAN TRACKS. §12.5.1's
		// `distribute space beyond limits` unfreezes the affected tracks
		// when everything has hit its limit and space is still owed -- an
		// item's minimum contribution cannot be refused -- so a track can
		// finish above the length its `minmax()` named, and §12.4 then
		// raises the growth limit to match. The check below therefore only
		// applies where nothing spans, and the general invariant that
		// replaces it is the one after: no base above its growth limit.
		spans := false
		for _, it := range row.items {
			if it.span > 1 {
				spans = true
			}
		}
		for i, t := range row.tracks {
			b := gridtrack.GtBase(sizes, int32(i))
			if !spans && t.maxKind == kindLength && b > t.maxArg &&
				!(t.minKind == kindLength && t.minArg > t.maxArg) {
				note(fmt.Sprintf("%s (line %d): init and maximise alone put "+
					"track %d at %d past its maximum of %d", row.name,
					row.line, i, b, t.maxArg))
				bad = true
				break
			}
			if top := gridtrack.GtLimit(sizes, int32(i)); top != infinite &&
				b > top {
				note(fmt.Sprintf("%s (line %d): track %d is %d with a "+
					"growth limit of %d", row.name, row.line, i, b, top))
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		pass++
		// re-run the whole thing so the invariants below see the real answer
		gridtrack.GtSize(tcells, icells, sizes, scratch, row.avail, 1,
			row.constraint)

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
