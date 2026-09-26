// What does a `content` value say?
//
// css-content-3 §1, vendored at test/xref/css-content-3.html:
//
//	content: normal | none | [ <content-replacement> | <content-list> ]
//	                         [/ [ <string> | <counter> | <attr()> ]+ ]?
//	<content-list> = [ <string> | <image> | <attr()> | contents | <quote> |
//	                   <leader()> | <target> | <string()> | <content()> |
//	                   <counter> | <symbolic-counter-style> ]+
//
// ELEVEN ALTERNATIVES AND ELEVEN OWNERS, so the claim under test is a
// CLASSIFICATION and not an answer: each component value is handed to whoever
// owns it, and this says which one that is. The gate is the production's own
// alternatives, one case each, plus the compositions a table of contents
// writes -- because those are where a walk that read a function's arguments as
// items of the list would show it.
package main

import (
	"fmt"
	"os"

	"nome/contentlist"
	"nome/csstokens"
	"nome/port"
)

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	// kinds reads a value and answers `kind:detail` for each item.
	kinds := func(css string) string {
		src := []byte(css)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, src)
		n := port.CellsLen(toks)
		items := port.NewCells()
		end := n
		if alt := contentlist.ClAltAt(src, toks, 0, n); alt >= 0 {
			end = alt - 3
		}
		contentlist.ClRead(src, toks, 0, end, items)
		out := ""
		for i := int32(0); i < contentlist.ClCount(items); i++ {
			if i > 0 {
				out += " "
			}
			out += fmt.Sprintf("%d:%d", contentlist.ClKind(items, i),
				contentlist.ClDetail(items, i))
		}
		return out
	}
	value := func(css string) int32 {
		src := []byte(css)
		toks := port.NewCells()
		csstokens.CssTokenize(toks, src)
		return contentlist.ClValue(src, toks, 0, port.CellsLen(toks))
	}

	// ------------------------------------------- the whole value's two words
	{
		ok(value("normal") == contentlist.ClNormal(), "normal is not normal")
		ok(value("NORMAL") == contentlist.ClNormal(),
			"a keyword is ASCII case-insensitive")
		ok(value("none") == contentlist.ClNone(), "none is not none")
		ok(value("\"x\"") == contentlist.ClList(), "a string is not a list")
		ok(value("normal \"x\"") == contentlist.ClList(),
			"`normal` beside something is not the keyword")
		ok(value("contents") == contentlist.ClList(),
			"`contents` is an item and not a whole-value keyword")
	}

	// ---------------------------------------------- one case per alternative
	{
		cases := []struct {
			css  string
			want string
			why  string
		}{
			{"\"a\"", "0:-1", "<string>"},
			{"url(a.png)", "1:-1", "<image>, written as a url"},
			{"linear-gradient(red, blue)", "1:-1",
				"and an image written as a function nobody here owns"},
			{"image-set(\"a.png\" 1x)", "1:-1", "and another"},
			{"attr(data-x)", "2:-1", "<attr()>"},
			{"contents", "3:-1", "the `contents` keyword"},
			{"open-quote", "4:0", "<quote>, first of four"},
			{"close-quote", "4:1", "second"},
			{"no-open-quote", "4:2", "third"},
			{"no-close-quote", "4:3", "fourth"},
			{"leader(dotted)", "5:-1", "<leader()>"},
			{"target-counter(url(#a), page)", "6:0", "<target>, first of three"},
			{"target-counters(url(#a), c, \".\")", "6:1", "second"},
			{"target-text(url(#a))", "6:2", "third"},
			{"string(title)", "7:-1", "<string()>"},
			{"content(text)", "8:-1", "<content()>"},
			{"counter(page)", "9:0", "<counter>, which is two functions"},
			{"counters(c, \".\")", "9:1", "and the other one"},
			{"disc", "10:0", "<symbolic-counter-style>, first of five"},
			{"circle", "10:1", "second"},
			{"square", "10:2", "third"},
			{"disclosure-open", "10:3", "fourth"},
			{"disclosure-closed", "10:4", "fifth"},
		}
		for _, c := range cases {
			got := kinds(c.css)
			ok(got == c.want, fmt.Sprintf("%s read as %q, wanted %q -- %s",
				c.css, got, c.want, c.why))
		}
	}

	// ----------------------------------- a word that is not one of them
	//
	// AND A TRUNCATED KEYWORD IS NOT AN ITEM. The grammar has already
	// refused a value that holds one, so this cannot be reached by a valid
	// declaration -- and a reader that stopped comparing at the end of the
	// TOKEN would read `no-open` as `no-open-quote` and put a quote where
	// the author wrote a mistake.
	{
		cases := []struct{ css, why string }{
			{"no-open", "a prefix of `no-open-quote`"},
			{"disclosur", "a prefix of `disclosure-open`"},
			{"conten", "a prefix of `contents`"},
			{"counter", "a counter is a FUNCTION and the bare word is nothing"},
			{"bogus", "and a word that is not a prefix of anything"},
		}
		for _, c := range cases {
			got := kinds(c.css)
			ok(got == "", fmt.Sprintf("%s read as %q -- %s", c.css, got, c.why))
		}
	}

	// ------------------------------------------------------ the compositions
	{
		// THE TABLE OF CONTENTS the section itself writes, twice over.
		ok(kinds("leader('.') target-counter(attr(href url), page)") ==
			"5:-1 6:0",
			fmt.Sprintf("§2.6.1's example read as %q",
				kinds("leader('.') target-counter(attr(href url), page)")))
		// A FUNCTION'S ARGUMENTS ARE NOT ITEMS: the string inside
		// `counters()` is its separator and the url inside `target-text()`
		// is its target.
		ok(kinds("counters(c, \".\") target-text(url(#a), before)") == "9:1 6:2",
			fmt.Sprintf("a nested string became an item: %q",
				kinds("counters(c, \".\") target-text(url(#a), before)")))
		// AND A QUOTE BESIDE A COUNTER BESIDE A STRING is three items in the
		// order they were written, which is the whole of what a caller
		// walking them needs.
		ok(kinds("open-quote counter(page) \" of \" counter(pages) close-quote") ==
			"4:0 9:0 0:-1 9:0 4:1",
			fmt.Sprintf("five items read as %q",
				kinds("open-quote counter(page) \" of \" counter(pages) close-quote")))
	}

	// ------------------------------------------------------- the alt text
	{
		src := []byte("url(star.png) / \"New!\"")
		toks := port.NewCells()
		csstokens.CssTokenize(toks, src)
		n := port.CellsLen(toks)
		alt := contentlist.ClAltAt(src, toks, 0, n)
		ok(alt >= 0, "§1.2's own example has no alt text")
		// The content half stops at the solidus and the alt half is a list of
		// its own.
		items := port.NewCells()
		contentlist.ClRead(src, toks, 0, alt-3, items)
		ok(contentlist.ClCount(items) == 1 &&
			contentlist.ClKind(items, 0) == contentlist.CiImage(),
			"the content half is not one image")
		contentlist.ClRead(src, toks, alt, n, items)
		ok(contentlist.ClCount(items) == 1 &&
			contentlist.ClKind(items, 0) == contentlist.CiString(),
			"the alt half is not one string")
		// AND A VALUE WITH NO SOLIDUS HAS NO ALT TEXT, which is -1 and not an
		// empty list -- `content: url(a.png)` says nothing about its name.
		src2 := []byte("url(a.png)")
		toks2 := port.NewCells()
		csstokens.CssTokenize(toks2, src2)
		ok(contentlist.ClAltAt(src2, toks2, 0, port.CellsLen(toks2)) == -1,
			"a value with no solidus answered an alt text")
		// AND A SOLIDUS INSIDE A FUNCTION IS NOT THE DIVIDER, which an
		// `attr()` fallback can hold: `attr(data-x, a/b)` is one argument.
		src3 := []byte("attr(data-x, a/b) \"y\"")
		toks3 := port.NewCells()
		csstokens.CssTokenize(toks3, src3)
		ok(contentlist.ClAltAt(src3, toks3, 0, port.CellsLen(toks3)) == -1,
			"a solidus inside a function divided the value")
		// AND ANOTHER DELIMITER IS NOT THE DIVIDER, which is the character
		// and not the token kind: a `+` is a delim as much as a `/` is.
		src4 := []byte("\"a\" + \"b\"")
		toks4 := port.NewCells()
		csstokens.CssTokenize(toks4, src4)
		ok(contentlist.ClAltAt(src4, toks4, 0, port.CellsLen(toks4)) == -1,
			"a plus sign divided the value")
		ok(kinds("attr(data-x, a/b) \"y\"") == "2:-1 0:-1",
			fmt.Sprintf("the two items read as %q",
				kinds("attr(data-x, a/b) \"y\"")))
	}

	total := pass + fail
	fmt.Printf("  %d alternatives, %d compositions\n", 23, 3)
	fmt.Printf("  contentlist: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
