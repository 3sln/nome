package main

// Does nome decide a declaration's validity the way the CSS grammars say?
//
// The corpus is WPT's per-property parsing tests, vendored verbatim -- see
// `test/values/`. Each file asserts declaration validity and nothing else,
// which is exactly the question `nome.values` answers.
//
// THREE ANSWERS, NOT TWO. A grammar that reaches a terminal nome cannot
// decide answers `unknown`, and a row whose answer is unknown is counted
// separately rather than scored either way. So is a value with `var()` in it,
// which CSS says is valid at parse time whatever it turns out to be.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/csstokens"
	"nome/port"
	"nome/propname"
	"nome/values"
)

type row struct {
	Valid    bool   `json:"valid"`
	Property string `json:"property"`
	Value    string `json:"value"`
	File     string `json:"file"`
}

type corpus struct {
	Rows         []row `json:"rows"`
	NotExtracted int   `json:"notExtracted"`
}

func decide(prop, value string) int32 {
	pb := []byte(prop)
	r := propname.PropertyRow(pb, 0, int32(len(pb)))
	if r < 0 {
		return values.VrUnknown()
	}
	vb := []byte(value)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, vb)
	work, accs := port.NewCells(), port.NewCells()
	vals, flags := port.NewCells(), port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	return values.CheckValue(work, accs, vals, flags, mp, mo, ms, mc, vb, toks,
		0, int32(len(toks.V)), r)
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

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	if strings.HasPrefix(filter, "=") {
		rest := filter[1:]
		i := strings.Index(rest, ":")
		if i < 0 {
			fmt.Println("  give it `=property:value`")
			return
		}
		prop, value := rest[:i], strings.TrimSpace(rest[i+1:])
		fmt.Printf("  %s: %s -> %d\n", prop, value, decide(prop, value))
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, "values.json"))
	if err != nil {
		fmt.Println("  SKIP values.json missing -- run test/values/extract.py")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP values.json unreadable")
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, unknown, excluded := 0, 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	for _, r := range c.Rows {
		what := r.Property + ": " + r.Value
		if filter != "" && !strings.Contains(what, filter) {
			continue
		}
		if skip[what] {
			excluded++
			continue
		}
		got := decide(r.Property, r.Value)
		if got == values.VrUnknown() {
			unknown++
			continue
		}
		want := values.VrInvalid()
		if r.Valid {
			want = values.VrValid()
		}
		if got == want {
			pass++
			continue
		}
		fail++
		kind := "said invalid, is valid"
		if r.Valid == false {
			kind = "said valid, is invalid"
		}
		buckets[r.Property]++
		if verbose == "-v" && shown < 20 {
			shown++
			fmt.Printf("    %-24s %s\n", kind, what)
		}
	}
	total := pass + fail
	fmt.Printf("  declaration validity: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if unknown > 0 {
		fmt.Printf("    %d answered `cannot say` -- an unchecked terminal or a var()\n",
			unknown)
	}
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	if c.NotExtracted > 0 {
		fmt.Printf("    %d assertions are built by a JavaScript loop and are not extracted\n",
			c.NotExtracted)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].v != rs[j].v {
			return rs[i].v > rs[j].v
		}
		return rs[i].k < rs[j].k
	})
	for i, r := range rs {
		if i >= 12 {
			fmt.Printf("    ... and %d more properties\n", len(rs)-12)
			break
		}
		fmt.Printf("    %-30s %d\n", r.k, r.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
