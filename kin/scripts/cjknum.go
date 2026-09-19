// The Chinese longhand counter styles, which are an algorithm and not a
// list. css-counter-styles-3 7.1.3.
//
// THE SPECIFICATION STATES THE ANSWERS TWICE, in two different shapes, and
// this gate reads both:
//
//   - 7.1's table of worked values gives 0, 1, 2, 3, 10, 11, 99, 100, 101
//     and 6001 for each of the four Chinese styles -- forty values chosen to
//     show where the styles DIFFER, which is exactly where an implementation
//     goes wrong;
//   - and 7.1.3 prints THE FIRST 120 VALUES of simp-chinese-informal in
//     full, which is a hundred and twenty consecutive answers rather than a
//     selection, and so catches what a selection cannot.
//
// Neither is a corpus written here. Between them they pin every branch of
// the five-step algorithm: the zero case, the informal ten, the trailing
// zeros and the collapsed run.
//
// And three invariants, because a spec's examples stop at 120 and 6001:
//
//   - EVERY VALUE IN RANGE HAS A REPRESENTATION, and no value outside it
//     does -- the range is -9999 to 9999 by the specification's decision,
//     not by any limit of the algorithm;
//   - THE NEGATIVE SIGN APPEARS EXACTLY WHEN THE VALUE IS BELOW ZERO, and
//     what follows it is what the positive value would have been;
//   - AND NO REPRESENTATION CONTAINS TWO ZERO CHARACTERS IN A ROW, which is
//     step 4's collapse stated as a property rather than as a procedure.
package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/cjknum"
	"nome/port"
)

var tagRe = regexp.MustCompile(`<[^>]+>`)

func plain(repo string) string {
	raw, err := os.ReadFile(filepath.Join(repo, "test", "counters",
		"css-counter-styles-3.html"))
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	return html.UnescapeString(tagRe.ReplaceAllString(string(raw), ""))
}

var styles = map[string]int32{}

// REFUSING IS NOT THE SAME AS ANSWERING NOTHING, and conflating them let a
// mutation through: widen the range to 10000 and `cj-format` accepts a value
// whose four digits are all zero, answering success with an empty string --
// which a reader that only looked at the string could not tell from the
// refusal it should have been.
func answered(style, v int32) (string, bool) {
	scratch, out := port.NewCells(), port.NewCells()
	if cjknum.CjFormat(style, v, scratch, out) != 1 {
		return "", false
	}
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(out); i++ {
		sb.WriteRune(rune(port.CellsAt(out, i)))
	}
	return sb.String(), true
}

func format(style, v int32) string {
	scratch, out := port.NewCells(), port.NewCells()
	if cjknum.CjFormat(style, v, scratch, out) != 1 {
		return ""
	}
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(out); i++ {
		sb.WriteRune(rune(port.CellsAt(out, i)))
	}
	return sb.String()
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

	styles["simp-chinese-informal"] = cjknum.CjSimpInformal()
	styles["simp-chinese-formal"] = cjknum.CjSimpFormal()
	styles["trad-chinese-informal"] = cjknum.CjTradInformal()
	styles["trad-chinese-formal"] = cjknum.CjTradFormal()

	text := plain(repo)
	var all []string
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			all = append(all, t)
		}
	}

	// 7.1's table of worked values
	head := -1
	for i := 0; i+11 < len(all); i++ {
		if all[i] != "Counter Style" {
			continue
		}
		ok := true
		for k := 1; k <= 10; k++ {
			if _, err := strconv.Atoi(all[i+k]); err != nil {
				ok = false
			}
		}
		if ok && all[i+11] == "japanese-informal" {
			head = i
			break
		}
	}
	worked := 0
	if head < 0 {
		note("7.1's table is not where it was")
	} else {
		var header []int32
		for _, t := range all[head+1 : head+11] {
			v, _ := strconv.Atoi(t)
			header = append(header, int32(v))
		}
		for i := head + 11; i+10 < len(all); i += 11 {
			name := all[i]
			style, mine := styles[name]
			if !mine {
				if !strings.Contains(name, "-") {
					break
				}
				continue
			}
			for k, v := range header {
				want := all[i+1+k]
				if got := format(style, v); got != want {
					note(fmt.Sprintf("7.1: %s of %d is %q and the "+
						"specification says %q", name, v, got, want))
				} else {
					worked++
				}
			}
		}
	}
	if worked == 40 {
		pass++
	} else {
		note(fmt.Sprintf("7.1's table gave %d values and should give 40",
			worked))
	}

	// 7.1.3's first 120 values of simp-chinese-informal
	at := strings.Index(text, "here are the first 120 values")
	listed := 0
	if at < 0 {
		note("7.1.3's list of 120 is not where it was")
	} else {
		rest := text[at:]
		rest = rest[strings.Index(rest, "\n"):]
		toks := strings.Fields(rest)
		for k := 0; k+1 < len(toks); k += 2 {
			v, err := strconv.Atoi(toks[k])
			if err != nil {
				break
			}
			want := toks[k+1]
			if got := format(cjknum.CjSimpInformal(), int32(v)); got != want {
				note(fmt.Sprintf("7.1.3: %d is %q and the specification says "+
					"%q", v, got, want))
			} else {
				listed++
			}
		}
	}
	if listed == 120 {
		pass++
	} else {
		note(fmt.Sprintf("7.1.3's list gave %d values and should give 120",
			listed))
	}

	// EVERY VALUE IN RANGE HAS A REPRESENTATION, and none outside it
	bad := ""
	for _, style := range styles {
		for v := int32(-10001); v <= 10001 && bad == ""; v++ {
			got, ok := answered(style, v)
			inRange := v >= -9999 && v <= 9999
			if inRange && (!ok || got == "") {
				bad = fmt.Sprintf("%d has no representation", v)
			}
			if !inRange && ok {
				bad = fmt.Sprintf("%d is out of range and was answered %q",
					v, got)
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// THE NEGATIVE SIGN APPEARS EXACTLY WHEN THE VALUE IS BELOW ZERO
	bad = ""
	for _, style := range styles {
		sign := string(rune(cjknum.CjNegative(style)))
		for v := int32(1); v <= 9999 && bad == ""; v++ {
			up, down := format(style, v), format(style, -v)
			if strings.Contains(up, sign) {
				bad = fmt.Sprintf("%d carries the negative sign", v)
			}
			if down != sign+up {
				bad = fmt.Sprintf("-%d is %q and %q was expected", v, down,
					sign+up)
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	// AND NO REPRESENTATION HAS TWO ZEROS IN A ROW
	bad = ""
	for _, style := range styles {
		zero := string(rune(cjknum.CjDigit(style, 0)))
		for v := int32(1); v <= 9999 && bad == ""; v++ {
			got := format(style, v)
			if strings.Contains(got, zero+zero) {
				bad = fmt.Sprintf("%d is %q, with two zeros together", v, got)
			}
			if strings.HasSuffix(got, zero) {
				bad = fmt.Sprintf("%d is %q, ending in a zero", v, got)
			}
		}
	}
	if bad != "" {
		note(bad)
	} else {
		pass++
	}

	fmt.Printf("  %d worked by 7.1, %d listed by 7.1.3, 4 styles over "+
		"19999 values each\n", worked, listed)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  cjknum: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
