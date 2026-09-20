// Does a dead DTD still choose the right mode?
//
// HTML's tree construction picks quirks, limited-quirks or no-quirks from a
// doctype's force-quirks flag, its name, and a list of public and system
// identifiers from the 1990s. The flag and the name are the parser's; this is
// the list, which `kin/scripts/tagnames.py` extracts from the spec's own text
// into `kin/tags.kin`.
//
// IT WAS WRITTEN AND UNCHECKED. The roadmap line that asked for it said the
// list was "unwritten rather than written and unchecked" -- and by the time
// anyone looked, it was written and unchecked, which is the state that line
// existed to avoid. html5lib's tests cannot help: their format records the
// tree and not the mode, so a document that reaches the table proves nothing
// about what it answered.
//
// THE TABLE IS ITS OWN CORPUS. Every row's bytes are reachable through
// `dt-byte`, so this rebuilds each identifier from the table and asks
// `doctype-mode` whether it agrees with the row's own declared kind. A
// hand-written fixture would be a second copy of the spec's list, and two
// copies of a list is one copy and one liability.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/tags"
)

// THE TABLE IS TWO FLAT ARRAYS, which is how `kin.lang/flat-array` emits
// one: `DtIdRows` is three numbers a row -- an offset, a length and a kind --
// and `DtIdBytes` holds every identifier end to end, lowercased.
func rowCount() int32 { return int32(len(tags.DtIdRows) / 3) }

func rowAt(row, field int32) int32 { return tags.DtIdRows[row*3+field] }

// One row's identifier, rebuilt from the generated table.
func idOf(row int32) string {
	at, n := rowAt(row, 0), rowAt(row, 1)
	var sb strings.Builder
	for i := int32(0); i < n; i++ {
		sb.WriteByte(byte(tags.DtIdBytes[at+i]))
	}
	return sb.String()
}

const (
	noQuirks = 0
	quirks   = 1
	limited  = 2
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

	// `mode` asks the question the way tree construction does: a public
	// identifier, a system identifier, either of which may be absent.
	// BOTH IDENTIFIERS LIVE IN ONE BLOB, as spans, because that is how
	// tree construction hands them over: the tokenizer recorded where each
	// one began in the input and how long it was.
	mode := func(pub, sys string) int32 {
		b := []byte(pub + sys)
		plen, slen := int32(len(pub)), int32(len(sys))
		return tags.DoctypeMode(b, 0, plen, plen, slen)
	}

	n := rowCount()
	ok(n > 0, "the doctype table is empty")
	fmt.Printf("  %d dead DTDs in the table\n", n)

	byKind := map[int32]int{}
	for i := int32(0); i < n; i++ {
		byKind[rowAt(i, 2)]++
	}

	// EVERY ROW ANSWERS ITS OWN KIND. This is the whole of the table's
	// meaning: a row says which of the five questions it answers, and the
	// code has to agree with it on the row's own bytes.
	{
		bad := ""
		for i := int32(0); i < n; i++ {
			id := idOf(i)
			kind := rowAt(i, 2)
			var got, want int32
			var how string
			switch kind {
			case tags.DtSystemQuirks():
				got, want, how = mode("", id), quirks, "as a system identifier"
			case tags.DtExactQuirks(), tags.DtPrefixQuirks():
				got, want, how = mode(id, ""), quirks, "as a public identifier"
			case tags.DtPrefixEither():
				// `The two HTML 4.01 prefixes are in BOTH lists and the
				// system identifier decides`: absent is full quirks.
				got, want, how = mode(id, ""), quirks,
					"with no system identifier"
			case tags.DtPrefixLimited():
				got, want, how = mode(id, ""), limited, "as a public identifier"
			default:
				bad = fmt.Sprintf("row %d has kind %d, which is none of the"+
					" five", i, kind)
				continue
			}
			if got != want && bad == "" {
				bad = fmt.Sprintf("%q %s gives %d and its row says %d",
					id, how, got, want)
			}
		}
		ok(bad == "", bad)
	}

	// AND THE `EITHER` ROWS TURN ON THE SYSTEM IDENTIFIER, which is the one
	// place a row answers two different modes: `-//W3C//DTD HTML 4.01
	// Frameset//` is full quirks with no system identifier and LIMITED
	// quirks with one. One row with a kind of its own rather than two rows
	// that disagree.
	{
		bad, seen := "", 0
		for i := int32(0); i < n; i++ {
			if rowAt(i, 2) != tags.DtPrefixEither() {
				continue
			}
			seen++
			id := idOf(i)
			if got := mode(id, ""); got != quirks && bad == "" {
				bad = fmt.Sprintf("%q with no system identifier gives %d",
					id, got)
			}
			if got := mode(id, "http://example.com/x.dtd"); got != limited &&
				bad == "" {
				bad = fmt.Sprintf("%q with a system identifier gives %d",
					id, got)
			}
		}
		ok(seen > 0, "no row answers the `either` question")
		ok(bad == "", bad)
	}

	// A PREFIX IS A PREFIX AND AN EXACT MATCH IS NOT. Every prefix row still
	// answers with anything appended; every exact row stops answering.
	{
		prefixBad, exactBad := "", ""
		for i := int32(0); i < n; i++ {
			id := idOf(i)
			kind := rowAt(i, 2)
			longer := id + "Netscape 4.0"
			switch kind {
			case tags.DtPrefixQuirks():
				if mode(longer, "") != quirks && prefixBad == "" {
					prefixBad = fmt.Sprintf("%q with more after it stopped"+
						" answering", id)
				}
			case tags.DtPrefixLimited():
				if mode(longer, "") != limited && prefixBad == "" {
					prefixBad = fmt.Sprintf("%q with more after it stopped"+
						" answering", id)
				}
			case tags.DtExactQuirks():
				if mode(longer, "") == quirks && exactBad == "" {
					exactBad = fmt.Sprintf("%q with more after it still"+
						" answered", id)
				}
			case tags.DtSystemQuirks():
				if mode("", longer) == quirks && exactBad == "" {
					exactBad = fmt.Sprintf("%q with more after it still"+
						" answered", id)
				}
			}
		}
		ok(prefixBad == "", prefixBad)
		ok(exactBad == "", exactBad)
	}

	// AND THE COMPARISON IS ASCII CASE-INSENSITIVE, which the spec says of
	// both identifiers. The table holds them lowercased, so upper case is
	// the side that has to be folded.
	{
		bad := ""
		for i := int32(0); i < n; i++ {
			id := idOf(i)
			kind := rowAt(i, 2)
			up := strings.ToUpper(id)
			var got, want int32
			if kind == tags.DtSystemQuirks() {
				got, want = mode("", up), quirks
			} else if kind == tags.DtPrefixLimited() {
				got, want = mode(up, ""), limited
			} else {
				got, want = mode(up, ""), quirks
			}
			if got != want && bad == "" {
				bad = fmt.Sprintf("%q in upper case gives %d and should give"+
					" %d", up, got, want)
			}
		}
		ok(bad == "", bad)
	}

	// A SHORTER STRING IS NOT A MATCH. Every row's identifier with its last
	// byte removed must stop answering -- otherwise a prefix test would be
	// matching on length rather than on content.
	{
		bad := ""
		for i := int32(0); i < n; i++ {
			id := idOf(i)
			if len(id) < 2 {
				continue
			}
			short := id[:len(id)-1]
			kind := rowAt(i, 2)
			var got int32
			if kind == tags.DtSystemQuirks() {
				got = mode("", short)
			} else {
				got = mode(short, "")
			}
			// It may still match a DIFFERENT row -- several of the spec's
			// prefixes nest -- so what is checked is that it is not the
			// same row's answer by accident of length.
			if got != noQuirks && !nests(short, n) && bad == "" {
				bad = fmt.Sprintf("%q, one byte short, still answered %d",
					short, got)
			}
		}
		ok(bad == "", bad)
	}

	// AND SOMETHING THAT IS ON NO LIST IS NO QUIRKS, including the two the
	// spec explicitly leaves in standards mode: HTML 4.01 Strict and
	// XHTML 1.0 Strict.
	{
		wrong := 0
		for _, id := range []string{
			"-//W3C//DTD HTML 4.01//EN",
			"-//W3C//DTD XHTML 1.0 Strict//EN",
			"-//W3C//DTD XHTML 1.1//EN",
			"", "x", "-//Nobody//DTD Nothing//EN",
		} {
			if mode(id, "") != noQuirks {
				wrong++
			}
		}
		// And a system identifier that is on no list decides nothing.
		if mode("", "http://www.w3.org/TR/html4/strict.dtd") != noQuirks {
			wrong++
		}
		ok(wrong == 0, fmt.Sprintf("%d identifiers outside the list were not"+
			" no-quirks", wrong))
	}

	// The five kinds are all used -- a kind with no rows would mean the
	// extractor had stopped finding one of the spec's lists.
	{
		missing := []string{}
		for _, k := range []struct {
			v    int32
			name string
		}{
			{tags.DtPrefixQuirks(), "prefix-quirks"},
			{tags.DtExactQuirks(), "exact-quirks"},
			{tags.DtPrefixEither(), "either"},
			{tags.DtPrefixLimited(), "prefix-limited"},
			{tags.DtSystemQuirks(), "system-quirks"},
		} {
			if byKind[k.v] == 0 {
				missing = append(missing, k.name)
			}
		}
		ok(len(missing) == 0, fmt.Sprintf("no rows answer: %s",
			strings.Join(missing, ", ")))
		fmt.Printf("  %d prefix, %d exact, %d either, %d limited, %d system\n",
			byKind[tags.DtPrefixQuirks()], byKind[tags.DtExactQuirks()],
			byKind[tags.DtPrefixEither()], byKind[tags.DtPrefixLimited()],
			byKind[tags.DtSystemQuirks()])
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  doctype: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// nests answers whether `s` is itself a prefix of some row, which is how
// several of the spec's entries relate -- `-//IETF//DTD HTML 2.0//` sits
// inside `-//IETF//DTD HTML 2.0 Level 1//` and so on.
func nests(s string, n int32) bool {
	for i := int32(0); i < n; i++ {
		id := idOf(i)
		if len(id) <= len(s) && strings.EqualFold(id, s[:len(id)]) {
			return true
		}
	}
	return false
}
