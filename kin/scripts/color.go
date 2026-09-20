package main

// How much of css-parsing-tests' colour corpus does nome answer?
//
// The corpus is a flat array of input/expected pairs. `expected` is null for
// "not a colour" and otherwise a CSS serialisation -- `rgb(r, g, b)` when the
// colour is opaque and `rgba(r, g, b, a)` when it is not. nome answers a kind
// and four integers, so the harness serialises them and compares strings,
// which is the only normalisation here and is stated rather than assumed.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// answer runs one input through the tokenizer and the value layer.
//
// THE CONTEXT IS WPT'S DEFAULT, sixteen pixels, and it has to be: 38 of these
// rows are `sign(1em - 10px)` inside a channel, which the tests use precisely
// to make a colour depend on one. With no context that is unresolvable and
// the row is a deferral; with 16px it is `+1`, and
// `hsl(calc(50deg + (sign(1em - 10px) * 10deg)), ...)` is hue 60 as the
// expectation says. So the sixteen is not a convenience -- it is the
// condition the expectations were written under, and reading it back off them
// is what says so.
//
// The root size is the same sixteen, and the viewport is left at zero because
// no row here uses a viewport unit. The six rows that use CONTAINER units
// stay deferred, because the length context has no slot for one.
func answer(src string) string {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	out := port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	cssvalues.CtxFill(mc, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	switch cssvalues.ParseColorRange(out, mp, mo, ms, mc, b, toks, 0,
		port.CellsLen(toks)) {
	case cssvalues.CkCurrent():
		return "currentcolor"
	case cssvalues.CkRgba():
		r := port.CellsAt(out, 0)
		g := port.CellsAt(out, 1)
		bl := port.CellsAt(out, 2)
		a := port.CellsAt(out, 3)
		if a == cssvalues.AlphaOne() {
			return fmt.Sprintf("rgb(%d, %d, %d)", r, g, bl)
		}
		return fmt.Sprintf("rgba(%d, %d, %d, %s)", r, g, bl, alpha(a))
	}
	return ""
}

// alpha spells a fixed-point alpha the way the corpus spells it: shortest
// decimal, no trailing zeros, `0` rather than `0.00000`.
func alpha(a int32) string {
	s := fmt.Sprintf("%d.%05d", a/cssvalues.AlphaOne(), a%cssvalues.AlphaOne())
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// exclusions reads the inputs this harness does not score, with a reason.
func exclusions(path string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var in string
		if json.Unmarshal([]byte(line), &in) == nil {
			out[in] = true
		}
	}
	return out
}

// four is the Color 4 corpus. An expectation is a LIST, because WPT allows
// more than one acceptable serialisation for a row -- `rgb(2.5, 3.4, 4.6)`
// may come out either rounded or not -- and `deferred` carries the count of
// what `extract.py` left out, and why, beside it.
type fourRow struct {
	In   string   `json:"in"`
	Want []string `json:"want"`
}

type four struct {
	Rows []fourRow `json:"rows"`
	// THE ROWS AND NOT A COUNT. `extract.py` used to record only how
	// many rows each deferral swallowed, which made them unauditable:
	// the roadmap claimed for a long time that nothing in the corpus
	// reached Color 4's wider `hsl()`, while the file was quietly
	// counting six rows that did, and there was no way to see them
	// without editing the extractor.
	Deferred map[string][]struct {
		In   string   `json:"in"`
		Want []string `json:"want"`
	} `json:"deferred"`
}

func main() {
	dirs, filter, verbose := strings.Split(os.Args[1], ":"), os.Args[2], os.Args[3]
	dir := dirs[0]
	if strings.HasPrefix(filter, "=") {
		in := filter[1:]
		fmt.Printf("  %q -> %q\n", in, answer(in))
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	for _, d := range dirs[1:] {
		for in := range exclusions(filepath.Join(d, "exclusions.txt")) {
			skip[in] = true
		}
	}
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	score := func(in string, want ...string) {
		if filter != "" && !strings.Contains(in, filter) {
			return
		}
		if skip[in] {
			excluded++
			return
		}
		got := answer(in)
		for _, w := range want {
			if got == w {
				pass++
				return
			}
		}
		fail++
		buckets[bucket(want[0], got)]++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %-32q want %-24q got %q\n", in, want[0], got)
		}
	}
	for _, name := range []string{"color3.json", "color3_keywords.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			fmt.Printf("  SKIP %s missing\n", name)
			continue
		}
		var rows []interface{}
		if json.Unmarshal(raw, &rows) != nil {
			fmt.Printf("  SKIP %s unreadable\n", name)
			continue
		}
		for i := 0; i+1 < len(rows); i += 2 {
			in, _ := rows[i].(string)
			want := ""
			if s, ok := rows[i+1].(string); ok {
				want = s
			}
			score(in, want)
		}
	}
	three := pass + fail
	deferred := map[string]int{}
	if len(dirs) > 1 {
		raw, err := os.ReadFile(filepath.Join(dirs[1], "color4.json"))
		if err != nil {
			fmt.Println("  SKIP color4.json missing -- run test/color4/extract.py")
		} else {
			var c four
			if json.Unmarshal(raw, &c) != nil {
				fmt.Println("  SKIP color4.json unreadable")
			} else {
				for k, v := range c.Deferred {
					deferred[k] = len(v)
				}
				for _, r := range c.Rows {
					score(r.In, r.Want...)
				}
			}
		}
	}
	total := pass + fail
	fmt.Printf("  colour: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if total > three {
		fmt.Printf("    %d of them are Color 4 computed values from WPT\n",
			total-three)
	}
	var why []string
	for k := range deferred {
		why = append(why, k)
	}
	sort.Strings(why)
	for _, k := range why {
		fmt.Printf("    %d deferred: %s\n", deferred[k], k)
	}
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, r := range rs {
		fmt.Printf("    %-26s %d\n", r.k, r.v)
	}
	// A GATE ON BOTH HALVES, now that both are green. The Color 4 half was
	// scored without gating while it was not, which is the discipline P2.6e
	// settled: a corpus becomes a gate once it is green, and not before,
	// because the way to make it green early is to vendor only the rows that
	// pass.
	if fail > 0 {
		os.Exit(1)
	}
}

// bucket names the SHAPE of a failure, so that a hundred of them read as
// three problems rather than a hundred.
func bucket(want, got string) string {
	switch {
	case want == "" && got != "":
		return "accepted-a-non-colour"
	case want != "" && got == "":
		return "refused-a-colour"
	case head(want) != head(got):
		return "wrong-kind"
	}
	if !strconv.CanBackquote(want) {
		return "wrong-value"
	}
	return "wrong-value"
}

func head(s string) string {
	if i := strings.IndexByte(s, '('); i >= 0 {
		return s[:i]
	}
	return s
}
