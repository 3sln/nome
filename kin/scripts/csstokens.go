package main

// Runs romainmenke/css-tokenizer-tests against nome's CSS tokenizer.
//
// The corpus records `startIndex` and `endIndex`, which is why it fits: nome
// emits `kind start span` triples pointing into the input, so the comparison
// is against what the tokenizer actually produces rather than a rendering of
// it. Only the type and the span are compared -- the corpus's `structured`
// values are a parser's job, not a tokenizer's, except where nome carries one
// as its own token (a hash's id flag, a number's integer flag, a dimension's
// unit).
//
// Nothing here adjusts a span. nome's tokens cover their SOURCE, delimiters
// and all, for the same reason the corpus records it that way: a value cannot
// be a span, since an escape is more bytes than the character it denotes.

import (
	"encoding/json"
	"fmt"
	"nome/csstokens"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type want struct {
	Type       string `json:"type"`
	Raw        string `json:"raw"`
	StartIndex int    `json:"startIndex"`
	EndIndex   int    `json:"endIndex"`
}

// names maps nome's kinds onto the corpus's type strings. The three flag
// kinds have no counterpart and are skipped.
var names = map[int32]string{
	0: "ident-token", 1: "function-token", 2: "at-keyword-token",
	3: "hash-token", 4: "string-token", 5: "bad-string-token",
	6: "url-token", 7: "bad-url-token", 8: "delim-token",
	9: "number-token", 10: "percentage-token", 11: "dimension-token",
	12: "whitespace-token", 13: "CDO-token", 14: "CDC-token",
	15: "colon-token", 16: "semicolon-token", 17: "comma-token",
	18: "[-token", 19: "]-token", 20: "(-token", 21: ")-token",
	22: "{-token", 23: "}-token",
}

type got struct {
	kind       string
	start, end int
}

// u16 maps a byte offset to a UTF-16 code unit index, which is what the
// corpus records -- its expectations were written by a JavaScript tokenizer,
// where a string index IS a UTF-16 unit. nome counts bytes. Neither is wrong;
// the conversion belongs here rather than in either of them.
func u16map(src string) []int {
	m := make([]int, len(src)+1)
	u := 0
	for i, r := range src {
		m[i] = u
		if r > 0xFFFF {
			u += 2
		} else {
			u++
		}
	}
	for i := range m {
		if i > 0 && m[i] == 0 {
			m[i] = m[i-1]
		}
	}
	m[len(src)] = u
	return m
}

func run(src string) []got {
	c := port.NewCells()
	csstokens.CssTokenize(c, []byte(src))
	var out []got
	for i := 0; i+2 < len(c.V); i += 3 {
		k, st, sp := c.V[i], int(c.V[i+1]), int(c.V[i+2])
		name, ok := names[k]
		if !ok {
			continue // a flag token, or a comment, which the corpus drops
		}
		out = append(out, got{name, st, st + sp})
	}
	return out
}

func main() {
	root, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	var cases []string
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Name() == "source.css" {
			cases = append(cases, filepath.Dir(p))
		}
		return nil
	})
	sort.Strings(cases)
	pass, fail := 0, 0
	buckets := map[string]int{}
	shown := 0
	for _, dir := range cases {
		rel, _ := filepath.Rel(root, dir)
		if filter != "" && !strings.Contains(rel, filter) {
			continue
		}
		srcB, e1 := os.ReadFile(filepath.Join(dir, "source.css"))
		wantB, e2 := os.ReadFile(filepath.Join(dir, "tokens.json"))
		if e1 != nil || e2 != nil {
			continue
		}
		var ws []want
		if json.Unmarshal(wantB, &ws) != nil {
			continue
		}
		src := string(srcB)
		var wl, gl []string
		for _, w := range ws {
			if w.Type == "comment" || w.Type == "EOF-token" {
				continue
			}
			wl = append(wl, fmt.Sprintf("%s %d %d", w.Type, w.StartIndex, w.EndIndex))
		}
		m := u16map(src)
		for _, g := range run(src) {
			gl = append(gl, fmt.Sprintf("%s %d %d", g.kind, m[g.start], m[g.end]))
		}
		if strings.Join(wl, "\n") == strings.Join(gl, "\n") {
			pass++
			continue
		}
		fail++
		buckets[strings.SplitN(rel, string(os.PathSeparator), 2)[0]]++
		if verbose == "-v" && shown < 6 {
			shown++
			fmt.Printf("    %s: %q\n      want %s\n      got  %s\n",
				rel, src, strings.Join(wl, " | "), strings.Join(gl, " | "))
		}
	}
	total := pass + fail
	fmt.Printf("  css tokenizer: %d of %d pass (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	// A GATE, now that it is green -- the same terms P2.6e settled for the
	// html5lib suite, and for the same reason: a corpus chosen to agree with
	// the implementation measures nothing, so it was not a gate while it was
	// not passing.
	if fail > 0 {
		defer os.Exit(1)
	}
	for i, r := range rs {
		if i == 10 {
			fmt.Printf("    ... and %d more\n", len(rs)-10)
			break
		}
		fmt.Printf("    %-26s %d\n", r.k, r.v)
	}
}
