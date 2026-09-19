// `min-width: auto` and `min-height: auto` on a flex item, css-flexbox-1 4.5.
//
// The keyword is the INITIAL VALUE of both properties, so this is what every
// flex item does unless an author says otherwise. The section is four
// definitions and two rules, and the two rules disagree:
//
//   For REPLACED elements: use the SMALLER of the content size suggestion
//   and the transferred size suggestion, capped by the specified one.
//   For NON-REPLACED elements: use the LARGER of the same two.
//
// A second implementation transcribes those four definitions as optional
// values -- a size and a `have I got one` flag -- where the module encodes
// `no suggestion` as a sentinel. Agreement means the sentinel is not being
// mistaken for a size anywhere, which is the failure that encoding invites.
//
// And three properties over a sweep of every input shape:
//
//   - THE ANSWER IS NEVER NEGATIVE, whatever the ratio and the bounds do;
//   - IT NEVER EXCEEDS A DEFINITE MAXIMUM MAIN SIZE, which is 4.5's last
//     sentence and applies to both rules above it;
//   - AND A SCROLL CONTAINER IS ALWAYS ZERO, whatever else is set.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/automin"
)

const none = -1

type row struct {
	line                       int
	scrolls, replaced          int32
	minContent, prefMain       int32
	ratioMain, ratioCross      int32
	prefCross                  int32
	minCross, maxCross         int32
	maxMain                    int32
	want                       int32
}

// A SECOND IMPLEMENTATION: 4.5's four definitions with an explicit `exists`
// beside each suggestion, rather than a sentinel inside it.
func second(r row) int32 {
	if r.scrolls == 1 {
		return 0
	}
	hasRatio := r.ratioCross > 0
	through := func(v int32) int32 { return v * r.ratioMain / r.ratioCross }

	content := r.minContent
	if hasRatio {
		if r.minCross != none {
			if lo := through(r.minCross); content < lo {
				content = lo
			}
		}
		if r.maxCross != none {
			if hi := through(r.maxCross); content > hi {
				content = hi
			}
		}
	}

	transferred, hasTransferred := int32(0), false
	if hasRatio && r.prefCross != none {
		v := r.prefCross
		if r.minCross != none && v < r.minCross {
			v = r.minCross
		}
		if r.maxCross != none && v > r.maxCross {
			v = r.maxCross
		}
		transferred, hasTransferred = through(v), true
	}

	out := content
	if hasTransferred {
		if r.replaced == 1 {
			if transferred < out {
				out = transferred
			}
		} else if transferred > out {
			out = transferred
		}
	}
	if r.prefMain != none && out > r.prefMain {
		out = r.prefMain
	}
	if r.maxMain != none && out > r.maxMain {
		out = r.maxMain
	}
	if out < 0 {
		out = 0
	}
	return out
}

func ask(r row) int32 {
	return automin.AuMinimum(r.scrolls, r.replaced, r.minContent, r.prefMain,
		r.ratioMain, r.ratioCross, r.prefCross, r.minCross, r.maxCross,
		r.maxMain)
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	f, err := os.Open(filepath.Join(repo, "test", "flex", "automin.txt"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	rows := 0
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fs := strings.Fields(s)
		if fs[0] != "item" || len(fs) != 13 || fs[11] != "->" {
			note(fmt.Sprintf("line %d: %q is not an item row", n, s))
			continue
		}
		var v [10]int32
		ok := true
		for i := 0; i < 10; i++ {
			t := fs[i+1]
			if t == "-" {
				v[i] = none
				continue
			}
			x, err := strconv.Atoi(t)
			if err != nil {
				note(fmt.Sprintf("line %d: %v", n, err))
				ok = false
				break
			}
			v[i] = int32(x)
		}
		if !ok {
			continue
		}
		want, err := strconv.Atoi(fs[12])
		if err != nil {
			note(fmt.Sprintf("line %d: %v", n, err))
			continue
		}
		r := row{n, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8],
			v[9], int32(want)}
		rows++
		got := ask(r)
		if got != r.want {
			note(fmt.Sprintf("line %d: %d, the corpus says %d", n, got,
				r.want))
		} else if w := second(r); got != w {
			note(fmt.Sprintf("line %d: %d and the second implementation "+
				"says %d", n, got, w))
		} else {
			pass++
		}
	}

	// A SWEEP OVER EVERY SHAPE OF INPUT, against the second implementation
	// and the three properties.
	sizes := []int32{none, 0, 1, 7, 40}
	swept, bad := 0, ""
	for _, scrolls := range []int32{0, 1} {
		for _, replaced := range []int32{0, 1} {
			for _, mc := range []int32{0, 3, 50} {
				for _, pm := range sizes {
					for _, rc := range []int32{0, 1, 3} {
						for _, pc := range sizes {
							for _, mnc := range sizes {
								for _, mxc := range sizes {
									for _, mm := range sizes {
										r := row{0, scrolls, replaced, mc,
											pm, 2, rc, pc, mnc, mxc, mm, 0}
										got := ask(r)
										swept++
										if bad != "" {
											continue
										}
										if got < 0 {
											bad = fmt.Sprintf("%v gave %d",
												r, got)
										} else if mm != none && got > mm {
											bad = fmt.Sprintf("%v gave %d "+
												"past a maximum of %d", r,
												got, mm)
										} else if scrolls == 1 && got != 0 {
											bad = fmt.Sprintf("a scroll "+
												"container gave %d", got)
										} else if w := second(r); got != w {
											bad = fmt.Sprintf("%v gave %d "+
												"and the second "+
												"implementation %d", r, got,
												w)
										}
									}
								}
							}
						}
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

	fmt.Printf("  %d items, %d swept\n", rows, swept)
	if rows < 12 {
		fmt.Printf("  FAIL only %d items\n", rows)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  automin: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
