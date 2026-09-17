package main

// Does nome read a CSS length the way the CSS Values tests say?
//
// Two assertions, from two vendored WPT files -- see `test/css-lengths/`.
//
//   computed  a value and what it computes to in a 200x100 viewport. The
//             EXPECTED side is parsed by Go's own `strconv`, deliberately:
//             scoring nome's parse against nome's parse would let a bug in it
//             cancel itself out.
//
//   equal     two lengths the corpus says are the same, without saying what
//             either one is. This is the only oracle that pins `cm`, `mm`,
//             `Q`, `in`, `pt` and `pc` to the pixel, and it pins them as a
//             chain rather than one at a time.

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

type corpus struct {
	Viewport struct {
		Width  int32 `json:"width"`
		Height int32 `json:"height"`
	} `json:"viewport"`
	Computed [][]string        `json:"computed"`
	Equal    [][]string        `json:"equal"`
	Minmax   []json.RawMessage `json:"minmax"`
}

// context builds the `Cells` a relative unit is resolved against.
//
// THE FONT METRICS ARE THE HARNESS'S, NOT THE CORPUS'S, and they have to be:
// `min(1ex, 2ex)` says nothing about what an ex is. They are set to plausible
// fractions of the font size, and every row that uses them compares like with
// like, so no choice of value can make a row pass or fail -- only a choice of
// ZERO could, by making both sides zero, which is why they are not zero.
func context(fontPx, vw, vh int32) *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < cssvalues.CtxSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(k, v int32) { port.CellsSet(c, k, v) }
	set(cssvalues.CxFontSize(), fontPx)
	set(cssvalues.CxRootFontSize(), 16*64)
	set(cssvalues.CxEx(), fontPx/2)
	set(cssvalues.CxRex(), 16*64/2)
	set(cssvalues.CxCh(), fontPx/2)
	set(cssvalues.CxRch(), 16*64/2)
	set(cssvalues.CxCap(), fontPx*7/10)
	set(cssvalues.CxRcap(), 16*64*7/10)
	set(cssvalues.CxIc(), fontPx)
	set(cssvalues.CxRic(), 16*64)
	set(cssvalues.CxLh(), fontPx*3/2)
	set(cssvalues.CxRlh(), 16*64*3/2)
	set(cssvalues.CxVw(), vw)
	set(cssvalues.CxVh(), vh)
	set(cssvalues.CxBasis(), 100*64)
	set(cssvalues.CxBasisOk(), 1)
	return c
}

// resolve runs a value all the way through: tokenize, compile to a math
// program, evaluate against a context. A plain `10px` takes the same path as
// `calc(1em + 2px)`, which is the point of the math layer having one entry.
func resolve(src string, ctx *port.Cells) (int32, bool) {
	b := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	prog, ops := port.NewCells(), port.NewCells()
	if cssvalues.ParseMath(prog, ops, b, toks) != 1 {
		return 0, false
	}
	stack := port.NewCells()
	if cssvalues.EvalMath(stack, prog, ctx) != cssvalues.EvLength() {
		return 0, false
	}
	return cssvalues.MathValue(stack), true
}

// wantPx reads the corpus's expected `<n>px` with Go's own arithmetic.
func wantPx(s string) (int32, bool) {
	if !strings.HasSuffix(s, "px") {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil {
		return 0, false
	}
	return int32(f*64 + 0.5), true
}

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

func dump(c *port.Cells) []int32 {
	var out []int32
	for i := int32(0); i < port.CellsLen(c); i++ {
		out = append(out, port.CellsAt(c, i))
	}
	return out
}

func show(v int32) string {
	return fmt.Sprintf("%d/64px (%.4f)", v, float64(v)/64)
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "lengths.json"))
	if err != nil {
		fmt.Println("  SKIP lengths.json missing -- run test/css-lengths/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP lengths.json unreadable")
		return
	}
	vw, vh := c.Viewport.Width*64, c.Viewport.Height*64
	ctx := context(16*64, vw, vh)
	if strings.HasPrefix(filter, "=") {
		src := filter[1:]
		b := []byte(src)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, b)
		prog, ops := port.NewCells(), port.NewCells()
		pm := cssvalues.ParseMath(prog, ops, b, toks)
		got, ok := resolve(src, ctx)
		fmt.Printf("  %q -> parse %d, program %v; %s (ok %v)\n",
			src, pm, dump(prog), show(got), ok)
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(kind, what, want, got string) {
		fail++
		buckets[kind]++
		if verbose == "-v" && shown < 12 {
			shown++
			fmt.Printf("    %s: %s\n      want %s, got %s\n", kind, what, want, got)
		}
	}
	for _, row := range c.Computed {
		if filter != "" && !strings.Contains(row[0], filter) {
			continue
		}
		if skip[row[0]] {
			excluded++
			continue
		}
		want, ok := wantPx(row[1])
		if !ok {
			note("unreadable-expectation", row[0], row[1], "")
			continue
		}
		got, ok := resolve(row[0], ctx)
		if !ok {
			note("refused-a-length", row[0], show(want), "refused")
			continue
		}
		if got != want {
			note("wrong-length", row[0], show(want), show(got))
			continue
		}
		pass++
	}
	for _, row := range c.Equal {
		what := row[0] + " == " + row[1]
		if filter != "" && !strings.Contains(what, filter) {
			continue
		}
		if skip[what] {
			excluded++
			continue
		}
		a, aok := resolve(row[0], ctx)
		b, bok := resolve(row[1], ctx)
		if !aok || !bok {
			note("refused-a-length", what, "two lengths", "refused")
			continue
		}
		if a != b {
			note("not-equal", what, show(a), show(b))
			continue
		}
		pass++
	}
	// The min/max rows carry their own font size, because the file changes it
	// partway down and the rows after the change mean something different.
	for _, raw := range c.Minmax {
		var row []interface{}
		if json.Unmarshal(raw, &row) != nil || len(row) != 3 {
			continue
		}
		spec, _ := row[0].(string)
		want, _ := row[1].(string)
		fontF, _ := row[2].(float64)
		what := spec + " == " + want
		if filter != "" && !strings.Contains(what, filter) {
			continue
		}
		if skip[spec] {
			excluded++
			continue
		}
		mctx := context(int32(fontF)*64, vw, vh)
		a, aok := resolve(spec, mctx)
		b, bok := resolve(want, mctx)
		if !aok || !bok {
			note("refused-a-length", what, "two lengths", "refused")
			continue
		}
		if a != b {
			note("not-equal", what, show(b), show(a))
			continue
		}
		pass++
	}
	total := pass + fail
	fmt.Printf("  lengths: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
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
	if fail > 0 {
		os.Exit(1)
	}
}
