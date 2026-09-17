package main

// Does nome answer `@supports` the way CSS Conditional says?
//
// The corpus is WPT's `CSS.supports()` tests -- see `test/supports/`. Each
// asserts what a support query comes to, in the one-argument form (a
// condition, or a bare declaration) or the two-argument form (a property and
// a value). `CSS.supports()` and `@supports` ask the same question of the
// same grammar, so scoring one scores both.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/csstokens"
	"nome/port"
	"nome/supports"
)

type row struct {
	Condition string `json:"condition"`
	Property  string `json:"property"`
	Value     string `json:"value"`
	Want      bool   `json:"want"`
	File      string `json:"file"`
}

type corpus struct {
	Rows         []row `json:"rows"`
	NotExtracted int   `json:"notExtracted"`
}

func scratch(n int) []*port.Cells {
	out := make([]*port.Cells, n)
	for i := range out {
		out[i] = port.NewCells()
	}
	return out
}

func ask(text string) int32 {
	b := []byte(text)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	c := scratch(12)
	return supports.SupportsText(c[0], c[1], c[2], c[3], c[4], c[5], c[6],
		c[7], c[8], c[9], c[10], c[11], b, toks)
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

// text is what the row asks, in one form. THE TWO-ARGUMENT FORM IS THE
// ONE-ARGUMENT FORM with a colon in it, which is what CSSOM says it is.
func text(r row) string {
	if r.Condition != "" {
		return r.Condition
	}
	return r.Property + ": " + r.Value
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	if strings.HasPrefix(filter, "=") {
		q := filter[1:]
		fmt.Printf("  %q -> %d\n", q, ask(q))
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, "supports.json"))
	if err != nil {
		fmt.Println("  SKIP supports.json missing -- run test/supports/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP supports.json unreadable")
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	for _, r := range c.Rows {
		q := text(r)
		if filter != "" && !strings.Contains(q, filter) {
			continue
		}
		if skip[q] {
			excluded++
			continue
		}
		got := ask(q) == 1
		if got == r.Want {
			pass++
			continue
		}
		fail++
		buckets[r.File]++
		if verbose == "-v" && shown < 16 {
			shown++
			fmt.Printf("    want %-5v got %-5v  %q\n", r.Want, got, q)
		}
	}
	total := pass + fail
	fmt.Printf("  supports: %d of %d (%.1f%%)\n", pass, total,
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
		fmt.Printf("    %-34s %d\n", r.k, r.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
