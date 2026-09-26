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
	{"@page { @top-center { content: element(header) } }", true,
		"the element() value, which css-gcpm-3 allows HERE and nowhere else"},
	{"p { content: element(header) }", false,
		"and in a style rule it is dropped, though the grammar matches it"},
	{"@page { content: element(header) }", false,
		"and a page context that is not a margin box is not a margin box"},
	{"@page { @top-center { content: element(header) \"x\" } }", false,
		"and it cannot be combined with another content value, which is a " +
			"rule and not the `|`: css-images-4's element() shares the name"},
	{"@page { @top-center { content: element(header, last) } }", true,
		"while its own optional keyword is not a combination"},
	{"p { content: attr(data-x, element(header)) }", true,
		"and element() inside another function's arguments is not the " +
			"element() VALUE -- an attr() fallback may hold any tokens"},
	{"@page { @top-center { content: \"x\" } }", true,
		"while the value it cannot be combined with is fine alone"},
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

// THE VALUES A SPEC ADDS TO A PROPERTY IT DOES NOT DEFINE, which webref
// publishes as `newValues` and this table is the only thing that watches
// (D725). The vendored WPT corpus has no row for any of the 33 -- the specs
// that write them are the ones WPT has not got parsing tests for -- so a
// merge that dropped them scored 1701 of 1701 either way.
var extCases = []struct {
	prop  string
	value string
	valid bool
	why   string
}{
	{"position", "running(header)", true, "css-gcpm-3 §1.2.1's new value"},
	{"position", "running()", false, "and the ident is not optional"},
	{"position", "running", false, "nor is the bare word a value"},
	{"position", "absolute", true, "and what the property already had stays"},
	{"position", "running(header) static", false,
		"and a new value cannot be combined with an old one -- it is a `|`"},
	{"content", "element(header)", true, "css-gcpm-3 §1.2.2's new value"},
	{"content", "element(header, first)", true, "with §1.2.2's keyword"},
	{"content", "element(header, bogus)", false, "and only those four keywords"},
	{"content", "element(header)", true,
		"and the grammar alone cannot refuse a combination -- see atCases"},
	{"float", "footnote", true, "css-gcpm-3 §2.1"},
	{"float", "footnotes", false, "and nothing next to it"},
	{"text-align", "start", true, "css-logical §5.2"},
	{"caption-side", "inline-start", true, "css-logical §4.1"},
	{"clear", "inline-end", true, "and the same pair on `clear`"},
	{"top", "anchor(top)", true, "css-anchor-position §2"},
	{"width", "anchor-size(width)", false,
		"and `anchor-size( [ <anchor-name> || <anchor-size> ]? , ...)` in " +
			"this snapshot makes the comma mandatory, so the one-argument " +
			"form the specification's own examples use does not match"},
	{"align-self", "anchor-center", true, "and §5's keyword"},
	{"display", "grid-lanes", true, "css-grid-3, whose LAYOUT is out of scope"},
	{"appearance", "base", true, "css-forms"},
}

// AND THE DRAFT PROPERTIES nome IMPLEMENTS, which `kin/scripts/draftprops.txt`
// names and mdn/data does not carry (D726). A property with no row is a name
// CSS has not got as far as a stylesheet is concerned, so every one of these
// was dropped from every sheet that wrote it while the module implementing it
// sat in `kin/`.
var draftCases = []struct {
	prop  string
	value string
	valid bool
	why   string
}{
	{"float-reference", "page", true, "css-page-floats §5.1, nome.pagefloat"},
	{"float-reference", "sideways", false, "and not a value it does not have"},
	{"float-defer", "2", true, "§5.1's integer form"},
	{"float-defer", "last", true, "and its keyword"},
	{"float-offset", "1in", true, "§7, which nome.pagefloat names"},
	{"string-set", "title content(text)", true,
		"css-gcpm-3 §1.1's content-list form, which nome.stringset implements " +
			"-- css-content-3's own `<string>+` would refuse it"},
	{"string-set", "none", true, "and the keyword"},
	{"string-set", "content(text)", false, "but the ident is not optional"},
	{"footnote-display", "compact", true,
		"css-gcpm-3 §2.3, whose three values are nome.footnote's fn-display-*"},
	{"footnote-policy", "line", true, "§2.5, which fn-break-at reads"},
	{"bookmark-level", "1", true, "css-content-3 §6.1, nome.bookmark's tree"},
	{"bookmark-level", "none", true, "and the keyword that is not a level"},
	{"bookmark-state", "closed", true, "§6.3"},
	{"text-align-all", "justify", true, "css-text-4, D702's ln-align-of"},
	{"text-align-all", "bogus", false, "and a word that is not an alignment"},
}

// AND THE ARBITRARY SUBSTITUTION FUNCTIONS, all seven (D727). A declaration
// that uses one is valid at PARSE time whatever else it says, so the answer is
// `cannot say` and not `valid` -- nome cannot know what the function will
// become. The vendored WPT subset has a row for none of them, which is why
// this table is here: `var()` was special-cased by name and the other six were
// being judged by a grammar that cannot see through them, so
// `target-counter(attr(href url), page)` -- css-content-3's own example, given
// twice in §2.6.1 -- was INVALID.
var substCases = []struct {
	prop  string
	value string
	want  int32
	why   string
}{
	{"color", "var(--c)", 2, "the one nome already knew"},
	{"color", "VAR(--c)", 2, "and a function name is ASCII case-insensitive"},
	{"width", "attr(x px)", 2, "css-values-5's attr(), with a type"},
	{"content", "target-counter(attr(href url), page)", 2,
		"which is css-content-3 §2.6.1's own example and was invalid"},
	{"width", "env(safe-area-inset-left)", 2, "css-env"},
	{"color", "if(style(--x: 1): red; else: blue)", 2, "css-values-5 §4"},
	{"content", "ident(x)", 2, "css-values-5"},
	{"color", "inherit(--c)", 2, "css-values-5"},
	{"width", "random-item(--k, 1px, 2px)", 2, "css-values-5"},
	{"width", "calc(1px + 2px)", 1,
		"and a function that is NOT a substitution is still decided"},
	{"color", "rgb(1, 2, 3)", 1, "so is a colour"},
	{"width", "bogus(1)", 0, "and a function CSS has not got is still invalid"},
	{"content", "counter(page)", 1, "nor is counter() a substitution"},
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

	// AND THE VALUES A SPEC ADDED TO SOMEONE ELSE'S PROPERTY.
	extOk, extBad := 0, 0
	for _, x := range extCases {
		want := values.VrInvalid()
		if x.valid {
			want = values.VrValid()
		}
		if decide(x.prop, x.value) == want {
			extOk++
			continue
		}
		extBad++
		fmt.Printf("    new value: %s: %s should be %v -- %s\n", x.prop,
			x.value, x.valid, x.why)
	}
	pass += extOk
	fail += extBad

	// AND THE SUBSTITUTIONS, WHOSE ANSWER IS THE THIRD ONE.
	subOk, subBad := 0, 0
	for _, x := range substCases {
		if decide(x.prop, x.value) == x.want {
			subOk++
			continue
		}
		subBad++
		fmt.Printf("    substitution: %s: %s should be %d, got %d -- %s\n",
			x.prop, x.value, x.want, decide(x.prop, x.value), x.why)
	}
	pass += subOk
	fail += subBad

	// AND THE DRAFT PROPERTIES THE MODULES IMPLEMENT.
	draftOk, draftBad := 0, 0
	for _, x := range draftCases {
		want := values.VrInvalid()
		if x.valid {
			want = values.VrValid()
		}
		if decide(x.prop, x.value) == want {
			draftOk++
			continue
		}
		draftBad++
		fmt.Printf("    draft property: %s: %s should be %v -- %s\n", x.prop,
			x.value, x.valid, x.why)
	}
	pass += draftOk
	fail += draftBad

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
	fmt.Printf("    %d of %d values a spec added to a property with `New values:`\n",
		extOk, extOk+extBad)
	fmt.Printf("    %d of %d draft properties a nome module implements\n",
		draftOk, draftOk+draftBad)
	fmt.Printf("    %d of %d values using an arbitrary substitution function\n",
		subOk, subOk+subBad)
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
		fmt.Printf("    %d answered `cannot say` -- an unchecked terminal or a substitution\n",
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
