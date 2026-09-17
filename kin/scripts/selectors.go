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
	"nome/expand"
	"nome/port"
	"nome/registry"
	"nome/selectors"
	"nome/slots"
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
	slotof             *port.Cells
	// THE CUSTOM ELEMENT REGISTRY, which `:defined` reads and nothing else
	// does. Empty for the corpus documents -- WPT registers its elements
	// with script, which nome does not run -- so everything in them is
	// defined except a dash-containing tag, which is the right answer.
	reg *port.Cells
	// Every element carrying an `id`, taken once when the document was
	// built. See `elementById`.
	byId map[string]int32
	root               int32
	// THE SCOPING ROOT: the shadow root a rule came from, or -1 for a rule
	// in the document. `:host` and `::slotted()` are the two selectors that
	// mean different things depending on it.
	scope int32
}

func build(src string) doc {
	b := []byte(src)
	d := doc{src, port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), nil, 0, -1}
	stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	d.root = tree.Build(b, d.nodes, d.attrs, d.text, stack, st, afe, toks)
	slots.Assign(d.slotof, d.nodes, d.attrs, d.text)
	d.byId = map[string]int32{}
	d.walkAll(d.root, func(n int32) {
		if id := d.idOf(n); id != "" {
			if _, seen := d.byId[id]; !seen {
				d.byId[id] = n
			}
		}
	})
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

// ownCorpus is nome's own, transcribed rather than vendored -- WPT's shadow
// selector tests build their trees with script, and the nesting cases below
// are about a program shape rather than a selector. See README.md.
type ownCorpus struct {
	Document string `json:"document"`
	// Selectors that must be REFUSED. The vendored corpus has its own such
	// list; these are the shapes it does not reach.
	Invalid []string `json:"invalid"`
	// WHAT THE EMBEDDER REGISTERED, which only `:defined` reads. Each entry
	// is a tag name and a version token, and a null token is a registration
	// that carried none -- which SPEC 2.0.1 makes a token value of its own
	// rather than an absence.
	Register [][]*string `json:"register"`
	// ELEMENTS TO DETACH before the rows run. `live` is a question about a
	// node that is no longer in the tree, and a parse cannot produce one --
	// an expander disconnects a requester by replacing its own children
	// (SPEC 2.0.2), which is the mutation this stands in for.
	Detach []string `json:"detach"`
	Rows   []struct {
		// WHICH QUESTION. Empty is the selector query the vendored corpus
		// asks; the rest are `nome.expand`'s, which are not selector
		// questions at all -- `ancestors` and `children` take no selector.
		Kind     string   `json:"kind"`
		From     string   `json:"from"`
		Selector string   `json:"selector"`
		Scope    string   `json:"scope"`
		Expect   []string `json:"expect"`
	} `json:"rows"`
}

// ctx answers one of `nome.expand`'s questions, as the list of ids the
// vendored rows are already scored against.
func (d doc) ctx(kind, from, sel string) ([]string, bool) {
	el := d.elementById(from)
	if el < 0 {
		return nil, false
	}
	out := port.NewCells()
	switch kind {
	case "children":
		expand.Children(out, d.nodes, el)
	case "ancestors":
		expand.Ancestors(out, d.nodes, el)
	case "root":
		// A ROOT IS OFTEN NOT AN ELEMENT, so it is named rather than
		// listed by id: `document` for the document, `shadow:<host>` for
		// a shadow root, and the id otherwise.
		n := expand.RootOf(d.nodes, el)
		switch dom.NodeAt(d.nodes, n, dom.NfKind()) {
		case dom.NkDocument():
			return []string{"document"}, true
		case dom.NkShadow():
			return []string{"shadow:" + d.idOf(dom.NodeAt(d.nodes, n, dom.NfParent()))}, true
		}
		if id := d.idOf(n); id != "" {
			return []string{id}, true
		}
		return []string{}, true
	case "live":
		if expand.Live(d.nodes, el, d.root) == 1 {
			return []string{from}, true
		}
		return []string{}, true
	case "closest", "query":
		sb := []byte(sel)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, sb)
		prog := port.NewCells()
		if selectors.ParseSelector(prog, sb, toks) < 0 {
			return nil, false
		}
		bounds := port.NewCells()
		if kind == "closest" {
			n := expand.Closest(d.nodes, d.attrs, d.text, sb, toks, prog,
				bounds, el, d.docElement(), d.slotof, d.reg, -1)
			if n < 0 {
				return []string{}, true
			}
			return []string{d.idOf(n)}, true
		}
		expand.Query(out, d.nodes, d.attrs, d.text, sb, toks, prog, bounds,
			el, d.docElement(), d.slotof, d.reg, -1)
	default:
		return nil, false
	}
	var ids []string
	for i := int32(0); i < int32(len(out.V)); i++ {
		if id := d.idOf(port.CellsAt(out, i)); id != "" {
			ids = append(ids, id)
		}
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, true
}

// docElement is the root for `:root`, which every match needs.
func (d doc) docElement() int32 {
	var docEl int32 = -1
	for c := dom.FirstChild(d.nodes, d.root); c >= 0; c = dom.NodeAt(d.nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.nodes, c, dom.NfKind()) == dom.NkElement() {
			docEl = c
		}
	}
	return docEl
}

// walkAll visits every element including those inside shadow trees, which a
// plain tree walk cannot reach -- a shadow root hangs off its host by a
// second edge, by design (D80).
func (d doc) walkAll(n int32, visit func(int32)) {
	if dom.NodeAt(d.nodes, n, dom.NfKind()) == dom.NkElement() {
		visit(n)
	}
	if s := dom.NodeAt(d.nodes, n, dom.NfShadow()); s >= 0 {
		d.walkAll(s, visit)
	}
	for c := dom.FirstChild(d.nodes, n); c >= 0; c = dom.NodeAt(d.nodes, c, dom.NfNext()) {
		d.walkAll(c, visit)
	}
}

// elementById is how a fixture names its scoping root: the shadow root of the
// element with that id.
// elementById answers from a snapshot taken when the document was built, not
// from a walk. A walk cannot find a DETACHED node, and `ctx.live` is the one
// question whose whole subject is a node that is no longer in the tree.
func (d doc) elementById(want string) int32 {
	if n, ok := d.byId[want]; ok {
		return n
	}
	return -1
}

func (d doc) queryScoped(sel string, scope int32) ([]string, bool) {
	sb := []byte(sel)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	prog := port.NewCells()
	if selectors.ParseSelector(prog, sb, toks) < 0 {
		return nil, false
	}
	bounds := port.NewCells()
	var docEl int32 = -1
	for c := dom.FirstChild(d.nodes, d.root); c >= 0; c = dom.NodeAt(d.nodes, c, dom.NfNext()) {
		if dom.NodeAt(d.nodes, c, dom.NfKind()) == dom.NkElement() {
			docEl = c
		}
	}
	var out []string
	d.walkAll(d.root, func(n int32) {
		if selectors.Matches(d.nodes, d.attrs, d.text, sb, toks, prog, bounds,
			n, docEl, d.slotof, d.reg, scope) == 1 {
			if id := d.idOf(n); id != "" {
				out = append(out, id)
			}
		}
	})
	return out, true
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
				bounds, n, docEl, d.slotof, d.reg, d.scope) == 1 {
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
	pass, fail, excluded, ownRows := 0, 0, 0, 0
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
	// nome's OWN fixtures, which say so. `shadow.json` is the shadow tree,
	// `nested.json` is the selectors whose argument is written inline --
	// neither is reachable from a corpus that builds its tree with script or
	// asks its questions through `querySelectorAll`.
	for _, own := range []string{"shadow.json", "nested.json", "parts.json",
		"pseudoelements.json", "defined.json", "expand.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, own))
		if err != nil {
			continue
		}
		var sc ownCorpus
		if json.Unmarshal(raw, &sc) == nil {
			sd := build(sc.Document)
			for _, e := range sc.Register {
				if len(e) == 0 || e[0] == nil {
					continue
				}
				nb := []byte(*e[0])
				tb, tat, tlen := nb, int32(0), int32(-1)
				if len(e) > 1 && e[1] != nil {
					tb = append(append([]byte{}, nb...), []byte(*e[1])...)
					tat, tlen = int32(len(nb)), int32(len(*e[1]))
				}
				registry.Register(sd.reg, sd.text, tb, 0, int32(len(nb)),
					tat, tlen)
			}
			for _, bad := range sc.Invalid {
				if filter != "" && !strings.Contains(bad, filter) {
					continue
				}
				sb := []byte(bad)
				tk := port.NewCells()
				csstokens.CssTokenize(tk, sb)
				if selectors.ParseSelector(port.NewCells(), sb, tk) < 0 {
					pass++
					ownRows++
					continue
				}
				note("own-accepted", bad, bad, "refused", "parsed")
			}
			for _, id := range sc.Detach {
				if n := sd.elementById(id); n >= 0 {
					dom.Detach(sd.nodes, n)
				}
			}
			for _, r := range sc.Rows {
				what := r.Selector
				if r.Kind != "" {
					what = r.Kind + "(" + r.Selector + ") from #" + r.From
				}
				if r.Scope != "" {
					what += " [scoped to #" + r.Scope + "]"
				}
				if filter != "" && !strings.Contains(what, filter) {
					continue
				}
				scope := int32(-1)
				if r.Scope != "" {
					host := sd.elementById(r.Scope)
					if host >= 0 {
						scope = dom.NodeAt(sd.nodes, host, dom.NfShadow())
					}
				}
				got, ok := sd.queryScoped(r.Selector, scope)
				if r.Kind != "" {
					got, ok = sd.ctx(r.Kind, r.From, r.Selector)
				}
				if !ok {
					note("own-refused", what, r.Selector, "parsed", "refused")
					continue
				}
				want := r.Expect
				if want == nil {
					want = []string{}
				}
				if got == nil {
					got = []string{}
				}
				if strings.Join(got, ",") == strings.Join(want, ",") {
					pass++
					ownRows++
					continue
				}
				note("own-wrong", what, r.Selector,
					"["+strings.Join(want, ",")+"]", "["+strings.Join(got, ",")+"]")
			}
		}
	}
	total := pass + fail
	fmt.Printf("  selectors: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if ownRows > 0 {
		fmt.Printf("    %d of those are nome's own fixtures -- transcribed, see README.md\n",
			ownRows)
	}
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
