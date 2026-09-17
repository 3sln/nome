package main

// Runs WPT's `dom/nodes/selectors.js` against nome's selector parser.
//
// Two halves. The INVALID list asserts that nome refuses each selector, which
// needs only the parser. The VALID list asserts which element ids a selector
// matches in a fixed document, which needs matching as well -- so until that
// lands, a valid selector is scored on whether it PARSES, and the harness says
// which of the two it is measuring.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/port"
	"nome/selectors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type corpus struct {
	Invalid []struct {
		Name     string `json:"name"`
		Selector string `json:"selector"`
	} `json:"invalid"`
	Valid []struct {
		Name     string   `json:"name"`
		Selector string   `json:"selector"`
		Expect   []string `json:"expect"`
		Exclude  []string `json:"exclude"`
	} `json:"valid"`
}

// compile answers the program length, or -1 for a refused selector.
func compile(sel string) int32 {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(sel))
	out := port.NewCells()
	return selectors.ParseSelector(out, []byte(sel), t)
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "selectors.json"))
	if err != nil {
		fmt.Println("  SKIP selectors.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP selectors.json unreadable")
		return
	}
	// `=<selector>` compiles one selector and says what happened, which is
	// the affordance a failing corpus case needs and a grep cannot give.
	if strings.HasPrefix(filter, "=") {
		sel := filter[1:]
		fmt.Printf("  %q -> %d\n", sel, compile(sel))
		return
	}
	pass, fail := 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(kind, name, sel, want, got string) {
		fail++
		buckets[kind]++
		if verbose == "-v" && shown < 8 {
			shown++
			fmt.Printf("    %s: %s\n      %q\n      want %s, got %s\n",
				kind, name, sel, want, got)
		}
	}
	for _, t := range c.Invalid {
		if filter != "" && !strings.Contains(t.Name+t.Selector, filter) {
			continue
		}
		if compile(t.Selector) < 0 {
			pass++
		} else {
			note("invalid-accepted", t.Name, t.Selector, "refused", "accepted")
		}
	}
	for _, t := range c.Valid {
		if filter != "" && !strings.Contains(t.Name+t.Selector, filter) {
			continue
		}
		if compile(t.Selector) >= 0 {
			pass++
		} else {
			note("valid-refused", t.Name, t.Selector, "parsed", "refused")
		}
	}
	total := pass + fail
	fmt.Printf("  selectors, PARSING ONLY: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		defer os.Exit(1)
	}
	fmt.Println("    matching is not implemented yet, so a valid selector")
	fmt.Println("    scores on whether it parses -- not on what it matches")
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
}
