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
	"nome/sheet"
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

// keeps runs the SAME row through the stylesheet path: a rule is built, every
// declaration in it checked against its property's grammar, and the invalid
// ones dropped from the rule that holds them. It answers whether the
// declaration survived.
//
// Not a second opinion on validity -- `decide` above is the opinion. It is
// the WIRING that is being tested: that a built sheet is pruned by the same
// verdict, that the pruning relinks rather than corrupts, and that a custom
// property and an unknown property come out on opposite sides.
// AT-RULE BODIES, which `keeps` cannot reach: it wraps one declaration in a
// STYLE rule, and the third question `decl-keeps` asks is about the rule a
// declaration is IN. A descriptor is kept because nome has no grammar for one
// (D220); an `@page` rule's declarations are PROPERTIES and are checked (D710);
// so are a page-margin box's, which is asked structurally (D714).
var atCases = []struct {
	css  string
	keep bool
	why  string
}{
	{"@font-face { src: url(a.ttf) }", true, "a descriptor with no property row"},
	{"@font-face { font-weight: 100 400 }", true,
		"a descriptor whose name IS a property and whose value is a RANGE"},
	{"@font-face { unicode-range: U+0-7F }", true, "and one that is not a property"},
	{"@page { margin-top: 1in }", true, "a page property"},
	{"@page { margin-top: bogus }", false, "and the same property with a bad value"},
	{"@page { size: A4 }", true, "a page descriptor, which has no row"},
	{"@page { @top-center { content: \"x\" } }", true, "a margin box's property"},
	{"@page { @top-center { content: bogus } }", false, "and a bad value in one"},
	{"@page { @top-center { src: url(x) } }", true,
		"and a descriptor there is still kept"},
	{"@media print { p { color: red } }", true, "a style rule under a condition"},
	{"@media print { p { color: bogus } }", false, "and a bad value in one"},
	{"@page { --x: bogus }", true, "a custom property is kept whatever it says"},
	{"p { --x: bogus }", true,
		"and in a style rule too, which is the only place the dashed test is " +
			"the reason"},
}

// anyDecl is whether ANY declaration in the sheet survived the validity pass.
// Every case above writes exactly one, so the two questions are the same.
func anyDecl(css string) bool {
	src := []byte(css)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, src)
	rules, decls := port.NewCells(), port.NewCells()
	sheet.Build(rules, decls, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), src, toks)
	values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), rules, decls, src, toks)
	for r := int32(0); r < sheet.RuleCount(rules); r++ {
		if sheet.RuleAt(rules, r, sheet.RfFirstDecl()) >= 0 {
			return true
		}
	}
	return false
}

func keeps(prop, value string) bool {
	src := []byte("*{" + prop + ":" + value + "}")
	toks := port.NewCells()
	csstokens.CssTokenize(toks, src)
	rules, decls := port.NewCells(), port.NewCells()
	sels, jobs := port.NewCells(), port.NewCells()
	ev, stack := port.NewCells(), port.NewCells()
	root := sheet.Build(rules, decls, sels, jobs, ev, stack, src, toks)
	work, accs := port.NewCells(), port.NewCells()
	vals, flags := port.NewCells(), port.NewCells()
	mp, mo := port.NewCells(), port.NewCells()
	ms, mc := port.NewCells(), port.NewCells()
	keep := port.NewCells()
	values.CheckSheet(work, accs, vals, flags, mp, mo, ms, mc, keep, rules,
		decls, src, toks)
	// The one style rule the wrapper makes is the root's only child.
	for r := sheet.RuleAt(rules, root, sheet.RfFirstKid()); r >= 0; r = sheet.RuleAt(rules, r, sheet.RfNext()) {
		if sheet.RuleAt(rules, r, sheet.RfKind()) != sheet.RkStyle() {
			continue
		}
		if sheet.RuleAt(rules, r, sheet.RfFirstDecl()) >= 0 {
			return true
		}
	}
	return false
}

// wanted is what a stylesheet keeps, which is not quite what `decide`
// answers: `decide` says `cannot say` for a property it has no row for, and a
// stylesheet has to choose. It drops it -- the table has all 495 properties,
// so a name with no row is a name CSS has not got -- unless the name is a
// custom property, which has no grammar to fail.
func wanted(prop, value string) bool {
	if strings.HasPrefix(prop, "--") {
		return true
	}
	pb := []byte(prop)
	if propname.PropertyRow(pb, 0, int32(len(pb))) < 0 {
		return false
	}
	return decide(prop, value) != values.VrInvalid()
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
	// THE SAME ROWS THROUGH A STYLESHEET. A value carrying a `}` or a `;`
	// cannot go inside `*{ … }` without becoming a different question, so
	// those are counted apart rather than quietly dropped.
	wired, wrong, unwrappable := 0, 0, 0
	var wrongRow []string
	for _, r := range c.Rows {
		what := r.Property + ": " + r.Value
		if filter != "" && !strings.Contains(what, filter) {
			continue
		}
		if skip[what] {
			continue
		}
		if strings.ContainsAny(r.Value, "{};") {
			unwrappable++
			continue
		}
		if keeps(r.Property, r.Value) == wanted(r.Property, r.Value) {
			wired++
			continue
		}
		wrong++
		if len(wrongRow) < 8 {
			wrongRow = append(wrongRow, what)
		}
	}

	// AND THE AT-RULE BODIES.
	atOk, atBad := 0, 0
	for _, a := range atCases {
		if anyDecl(a.css) == a.keep {
			atOk++
			continue
		}
		atBad++
		fmt.Printf("    at-rule body: %q should be %v -- %s\n", a.css, a.keep,
			a.why)
	}
	pass += atOk
	fail += atBad

	total := pass + fail
	fmt.Printf("  declaration validity: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	fmt.Printf("    %d of %d at-rule bodies keep what the rule they are in says\n",
		atOk, atOk+atBad)
	fmt.Printf("    %d of %d agree through a stylesheet -- built, checked, pruned\n",
		wired, wired+wrong)
	if unwrappable > 0 {
		fmt.Printf("    %d values carry a `{`, `}` or `;` and cannot be wrapped in a rule\n",
			unwrappable)
	}
	for _, w := range wrongRow {
		fmt.Printf("    sheet and value layer disagree: %s\n", w)
	}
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
	if fail > 0 || wrong > 0 {
		os.Exit(1)
	}
}
