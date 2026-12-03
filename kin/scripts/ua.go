package main

// Does HTML's user-agent sheet reach the cascade, and how much of it does
// nome understand?
//
// Two questions, and they are different. The first is plumbing: a document
// built from a default config must come out with `<head>` gone and `<div>` a
// block, because `display`'s initial value is `inline` and a sheet that did
// not arrive looks exactly like a sheet that arrived and said nothing. The
// second is a MEASUREMENT: nome drops a rule whose selector it cannot compile,
// which is what CSS says to do with a sheet from anywhere, and the number of
// rules that happens to is the size of the gap between this engine and the
// spec's sheet. It is printed every run and it is named — an unparsed
// selector is listed, so the gap is a list and not a feeling.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/csstokens"
	nomeapi "nome/nome"
	"nome/port"
	"nome/sheet"
)

type corpus struct {
	Cases []struct {
		Name string `json:"name"`
		HTML string `json:"html"`
		// An AUTHOR sheet, when the case is about the sheet's ORIGIN
		// rather than its content. Without one of these a gate cannot
		// tell a user-agent sheet from an author sheet that happens to
		// come first: every rule in it would still win against nothing.
		CSS  string `json:"css"`
		// The property to read, `display` when a case does not say. A
		// case about the sheet's ORIGIN needs a property the sheet sets
		// `!important` with a selector an author can tie on, and
		// `display` has none: every important `display` in the sheet
		// carries `:is(...)` or an attribute and outranks a bare type.
		Prop string `json:"prop"`
		Want string `json:"want"`
	} `json:"cases"`
	// Selectors the sheet holds that nome cannot compile. A corpus entry
	// rather than a number in the gate, because each one is a deferral and
	// a deferral has to name a CAUSE readable off the code.
	Unparsed []struct {
		Selector string `json:"selector"`
		Because  string `json:"because"`
	} `json:"unparsed"`
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "ua.json"))
	if err != nil {
		fmt.Println("  SKIP ua.json missing")
		return
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		fmt.Println("  SKIP ua.json unreadable:", err)
		return
	}

	bad := 0
	bad += shape(&c, verbose)
	bad += cascaded(&c, filter, verbose)
	if bad > 0 {
		os.Exit(1)
	}
}

// --------------------------------------------------------------- the shape
//
// What the sheet parses to, before any document sees it.

func shape(c *corpus, verbose string) int {
	src := []byte(nomeapi.UserAgentSheet())
	toks := port.NewCells()
	csstokens.CssTokenize(toks, src)
	rules, decls, sels := port.NewCells(), port.NewCells(), port.NewCells()
	sheet.Build(rules, decls, sels, port.NewCells(), port.NewCells(),
		port.NewCells(), src, toks)

	// A STYLE RULE WITH NO SELECTOR is one nome could not compile, and
	// `cc-collect` skips it — so counting them here counts exactly the
	// rules the cascade will never see. A rule with a selector is not
	// necessarily one that matches anything; that is the corpus's question.
	style, unparsed := 0, map[string]bool{}
	n := sheet.RuleCount(rules)
	for r := int32(0); r < n; r++ {
		if sheet.RuleAt(rules, r, sheet.RfKind()) != sheet.RkStyle() {
			continue
		}
		style++
		if sheet.RuleAt(rules, r, sheet.RfSel()) >= 0 {
			continue
		}
		unparsed[prelude(src, toks, rules, r)] = true
	}
	fmt.Printf("  sheet: %d bytes, %d rules (%d style, %d unparsed), %d declarations\n",
		len(src), n, style, len(unparsed), sheet.DeclCount(decls))

	// EVERY UNPARSED SELECTOR IS ACCOUNTED FOR, both ways: one the corpus
	// does not list is a new gap and one the corpus lists that parses is a
	// deferral that has been fixed and should be deleted.
	want := map[string]string{}
	for _, u := range c.Unparsed {
		want[u.Selector] = u.Because
	}
	bad := 0
	var got []string
	for s := range unparsed {
		got = append(got, s)
	}
	sort.Strings(got)
	for _, s := range got {
		if _, ok := want[s]; !ok {
			fmt.Printf("    UNLISTED  %s\n", s)
			bad++
		}
	}
	for s := range want {
		if !unparsed[s] {
			fmt.Printf("    PARSES NOW, drop the deferral  %s\n", s)
			bad++
		}
	}
	if verbose == "-v" {
		for _, s := range got {
			fmt.Printf("    unparsed  %s\n      %s\n", s, want[s])
		}
	}
	return bad
}

// prelude is a rule's selector text, whitespace squeezed, so that a listing
// reads as CSS and a corpus row can be typed by hand from it.
func prelude(src []byte, toks, rules *port.Cells, r int32) string {
	from := sheet.RuleAt(rules, r, sheet.RfPrelude())
	to := sheet.RuleAt(rules, r, sheet.RfPreludeEnd())
	if from < 0 || to < from {
		return "?"
	}
	at := port.CellsAt(toks, from+1)
	end := at
	for i := from; i < to; i += 3 {
		if e := port.CellsAt(toks, i+1) + port.CellsAt(toks, i+2); e > end {
			end = e
		}
	}
	return strings.Join(strings.Fields(string(src[at:end])), " ")
}

// ------------------------------------------------------------ the cascade
//
// What a document made from a default config comes out saying.

func cascaded(c *corpus, filter, verbose string) int {
	eng := mustNome(nomeapi.New(nomeapi.NewConfig()))
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		d := mustNome(eng.Expand("<html><head><style>" + cs.CSS +
			"</style></head><body>" + cs.HTML + "</body></html>"))
		prop := cs.Prop
		if prop == "" {
			prop = "display"
		}
		var parts []string
		for _, el := range d.Elements() {
			tag := d.TagName(el)
			v := strings.Join(strings.Fields(d.Value(el, prop)), " ")
			if v == "" {
				v = "-"
			}
			parts = append(parts, tag+"="+v)
		}
		got := strings.Join(parts, " ")
		if got == cs.Want {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %s\n      got  %s\n",
				cs.Name, cs.Want, got)
		}
	}
	total := pass + fail
	if total == 0 {
		fmt.Println("  ua: no cases")
		return 0
	}
	fmt.Printf("  ua: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	return fail
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
