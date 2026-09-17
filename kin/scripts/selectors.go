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
	"nome/dom"
	"nome/port"
	"nome/selectors"
	"nome/tree"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// doc is the parsed content document, built once.
type doc struct {
	src                string
	nodes, attrs, text *port.Cells
	root               int32
}

func build(src string) doc {
	b := []byte(src)
	d := doc{src, port.NewCells(), port.NewCells(), port.NewCells(), 0}
	stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	d.root = tree.Build(b, d.nodes, d.attrs, d.text, stack, st, afe, toks)
	return d
}

func (d doc) str(at, span int32) string {
	if span <= 0 {
		return ""
	}
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(d.text, i)))
	}
	return sb.String()
}

// idOf answers an element's `id` attribute, which is how the corpus names the
// elements it expects.
func (d doc) idOf(n int32) string {
	for a := dom.NodeAt(d.nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.attrs, a, dom.AfNext()) {
		if d.str(dom.AttrAt(d.attrs, a, dom.AfName()), dom.AttrAt(d.attrs, a, dom.AfNameSpan())) == "id" {
			return d.str(dom.AttrAt(d.attrs, a, dom.AfValue()), dom.AttrAt(d.attrs, a, dom.AfValueSpan()))
		}
	}
	return ""
}

// queryAll walks the document in tree order and collects the ids of matching
// elements, which is exactly what the corpus records.
func (d doc) queryAll(sel string) ([]string, bool) {
	sb := []byte(sel)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	prog := port.NewCells()
	if selectors.ParseSelector(prog, sb, toks) < 0 {
		return nil, false
	}
	bounds := port.NewCells()
	var out []string
	// The document element is the root for `:root`.
	var docEl int32 = -1
	for c := dom.FirstChild(d.nodes, d.root); c >= 0; c = dom.NodeAt(d.nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.nodes, c, dom.NfKind()) == dom.NkElement() {
			docEl = c
		}
	}
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(d.nodes, n, dom.NfKind()) == dom.NkElement() {
			if selectors.Matches(d.nodes, d.attrs, d.text, sb, toks, prog,
				bounds, n, docEl) == 1 {
				if id := d.idOf(n); id != "" {
					out = append(out, id)
				}
			}
		}
		for c := dom.FirstChild(d.nodes, n); c >= 0; c = dom.NodeAt(d.nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(d.root)
	return out, true
}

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
		TestType int      `json:"testType"`
	} `json:"valid"`
}

// compile answers the program length, or -1 for a refused selector.
func compile(sel string) int32 {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(sel))
	out := port.NewCells()
	return selectors.ParseSelector(out, []byte(sel), t)
}

// exclusions reads the selectors this harness cannot answer, with a reason.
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

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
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
	content, cerr := os.ReadFile(filepath.Join(dir, "content.html"))
	if cerr != nil {
		fmt.Println("  SKIP content.html missing")
		return
	}
	d := build(string(content))
	// `=<selector>` runs one selector and says what it compiled to and what
	// it matched -- the affordance a failing corpus row needs and a grep
	// cannot give.
	if strings.HasPrefix(filter, "=") {
		sel := filter[1:]
		got, ok := d.queryAll(sel)
		fmt.Printf("  %q -> compiled %d, ok %v, matched %v\n",
			sel, compile(sel), ok, got)
		return
	}
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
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
	skipped := 0
	for _, t := range c.Valid {
		if filter != "" && !strings.Contains(t.Name+t.Selector, filter) {
			continue
		}
		// TWO FILTERS, BOTH THE CORPUS'S OWN. `testType` is a bitmask:
		// 0x01 is a querySelectorAll row, whose `expect` is the complete
		// match list; 0x10 is a `matches()` row, whose `expect` is a sample
		// of elements that match and NOT an exhaustive list. Reading a
		// matches() row as a query would fail every time, and reading it as
		// a pass would measure nothing.
		//
		// And `exclude` names the CONTEXTS a row does not apply to. This
		// harness queries the whole document, so a row excluding "document"
		// is for the element, fragment or detached context instead.
		// `exclude` also names DOCUMENT TYPES. nome parses HTML, so a row
		// excluding "html" is the XHTML half of a case-sensitivity pair.
		if t.TestType&0x01 == 0 || contains(t.Exclude, "document") ||
			contains(t.Exclude, "html") {
			skipped++
			continue
		}
		if skip[t.Selector] {
			excluded++
			continue
		}
		got, ok := d.queryAll(t.Selector)
		if !ok {
			note("valid-refused", t.Name, t.Selector, "parsed", "refused")
			continue
		}
		want := t.Expect
		if want == nil {
			want = []string{}
		}
		if got == nil {
			got = []string{}
		}
		if strings.Join(got, ",") == strings.Join(want, ",") {
			pass++
			continue
		}
		note("wrong-matches", t.Name, t.Selector,
			"["+strings.Join(want, ",")+"]", "["+strings.Join(got, ",")+"]")
	}
	total := pass + fail
	fmt.Printf("  selectors: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if skipped > 0 {
		fmt.Printf("    %d rows are for another context or another API\n", skipped)
	}
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	if fail > 0 {
		defer os.Exit(1)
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
}
