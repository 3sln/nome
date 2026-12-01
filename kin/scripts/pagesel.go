// Which `@page` rules match a given page?
//
// css-page-3 §4.2 to §4.4. This is cascade work rather than layout work:
// `nome.pagebox` sizes the boxes a page has, and this says which rules made
// them.
//
// THE PRELUDE IS TOKENIZED BY nome.csstokens, so the gate is reading the same
// tokens the parser does rather than a second lexer's idea of them -- which
// matters here more than usual, because `no whitespace is allowed between the
// productions` makes a whitespace token load-bearing.
//
// The expected answers come from the specification's own examples where it
// gives them -- §4.4 spells out seven specificities -- and from its sentences
// where it does not. That is the weaker kind of oracle and this file says so:
// there is no second implementation of page selectors to compare against.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/csstokens"
	"nome/pagesel"
	"nome/port"
)

type spec struct {
	i, f, g, h, flags int32
	line              int
}

type named struct {
	i    int32
	want string
	line int
}

type match struct {
	page                     string
	first, blank, left, right int32
	want                     int32 // -1 for none
	line                     int
}

// D1421: one `:nth()` item, `nth <selector> <A> <B> <of-name|->`, in the
// order the prelude writes them.
type nthItem struct {
	i, a, b int32
	of      string
	line    int
}

type caseRow struct {
	prelude string
	line    int
	valid   int32 // -1 for `invalid`
	told    bool
	specs   []spec
	names   []named
	matches []match
	nths    []nthItem
}

func tokens(src string) *port.Cells {
	c := port.NewCells()
	csstokens.CssTokenize(c, []byte(src))
	return c
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	path := filepath.Join(repo, "test", "pagesel", "selectors.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []*caseRow
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		raw := sc.Text()
		s := strings.TrimSpace(raw)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		head := s
		rest := ""
		if k := strings.Index(s, " "); k >= 0 {
			head, rest = s[:k], strings.TrimSpace(s[k+1:])
		}
		num := func(t string) int32 {
			v, _ := strconv.Atoi(t)
			return int32(v)
		}
		switch head {
		case "prelude":
			rows = append(rows, &caseRow{prelude: rest, line: n})
		case "valid":
			r := rows[len(rows)-1]
			r.valid, r.told = num(rest), true
		case "invalid":
			r := rows[len(rows)-1]
			r.valid, r.told = -1, true
		case "spec":
			f := strings.Fields(rest)
			if len(f) != 5 {
				fmt.Printf("  FAIL %s:%d: spec wants five numbers\n", path, n)
				os.Exit(1)
			}
			r := rows[len(rows)-1]
			r.specs = append(r.specs, spec{num(f[0]), num(f[1]), num(f[2]),
				num(f[3]), num(f[4]), n})
		case "name":
			f := strings.Fields(rest)
			r := rows[len(rows)-1]
			want := f[1]
			if want == "-" {
				want = ""
			}
			r.names = append(r.names, named{num(f[0]), want, n})
		case "nth":
			f := strings.Fields(rest)
			if len(f) != 4 {
				fmt.Printf("  FAIL %s:%d: nth wants a selector, A, B and a name\n", path, n)
				os.Exit(1)
			}
			want := f[3]
			if want == "-" {
				want = ""
			}
			r := rows[len(rows)-1]
			r.nths = append(r.nths, nthItem{num(f[0]), num(f[1]), num(f[2]), want, n})
		case "match":
			f := strings.Fields(rest)
			if len(f) != 7 || f[5] != "->" {
				fmt.Printf("  FAIL %s:%d: match wants five fields, `->` "+
					"and an answer\n", path, n)
				os.Exit(1)
			}
			page := f[0]
			if page == "-" {
				page = ""
			}
			want := int32(-1)
			if f[6] != "-" {
				want = num(f[6])
			}
			r := rows[len(rows)-1]
			r.matches = append(r.matches, match{page, num(f[1]), num(f[2]),
				num(f[3]), num(f[4]), want, n})
		default:
			fmt.Printf("  FAIL %s:%d: %q is not a keyword\n", path, n, head)
			os.Exit(1)
		}
	}
	fh.Close()

	sels := port.NewCells()
	nths := port.NewCells()
	valid, refused := 0, 0
	for _, r := range rows {
		src := []byte(r.prelude)
		toks := tokens(r.prelude)
		got := pagesel.PmCompileNth(src, toks, 0, port.CellsLen(toks), sels, nths)
		if !r.told {
			note(fmt.Sprintf("line %d: no answer recorded -- nome says %d",
				r.line, got))
			continue
		}
		if got != r.valid {
			note(fmt.Sprintf("%q (line %d): %d selectors, the corpus says "+
				"%d", r.prelude, r.line, got, r.valid))
			continue
		}
		pass++
		if got < 0 {
			refused++
			continue
		}
		valid++

		for _, sp := range r.specs {
			f, g, h := pagesel.PmF(sels, sp.i), pagesel.PmG(sels, sp.i),
				pagesel.PmH(sels, sp.i)
			fl := pagesel.PmFlags(sels, sp.i)
			if f != sp.f || g != sp.g || h != sp.h || fl != sp.flags {
				note(fmt.Sprintf("%q (line %d): selector %d is (%d,%d,%d) "+
					"flags %d, the corpus says (%d,%d,%d) flags %d",
					r.prelude, sp.line, sp.i, f, g, h, fl, sp.f, sp.g, sp.h,
					sp.flags))
				continue
			}
			pass++
		}

		// D1421: the `:nth()` items, every one and in order. A prelude
		// that lists none must have none.
		if int32(len(r.nths)) != pagesel.PmNthCount(nths) {
			note(fmt.Sprintf("%q (line %d): %d :nth() items, the corpus "+
				"says %d", r.prelude, r.line, pagesel.PmNthCount(nths),
				len(r.nths)))
		} else {
			for k, it := range r.nths {
				kk := int32(k)
				from, to := pagesel.PmNthField(nths, kk, 3), pagesel.PmNthField(nths, kk, 4)
				same := int32(0)
				if it.of == "" {
					if from == -1 {
						same = 1
					}
				} else if from >= 0 {
					same = pagesel.PmSameName(src, from, to, []byte(it.of), 0,
						int32(len(it.of)))
				}
				if pagesel.PmNthField(nths, kk, 0) != it.i ||
					pagesel.PmNthField(nths, kk, 1) != it.a ||
					pagesel.PmNthField(nths, kk, 2) != it.b || same != 1 {
					note(fmt.Sprintf("%q (line %d): :nth() item %d is "+
						"selector %d, %dn%+d, the corpus says selector %d, "+
						"%dn%+d of %q", r.prelude, it.line, k,
						pagesel.PmNthField(nths, kk, 0),
						pagesel.PmNthField(nths, kk, 1),
						pagesel.PmNthField(nths, kk, 2), it.i, it.a, it.b,
						it.of))
					continue
				}
				pass++
			}
		}

		// THE NAME IS COMPARED THROUGH nome's OWN DECODER, because an
		// escape is part of the name and not of the spelling: the corpus
		// writes `Chapter` and the prelude may say `\43 hapter`.
		for _, nm := range r.names {
			from, to := pagesel.PmNameStart(sels, nm.i),
				pagesel.PmNameEnd(sels, nm.i)
			same := int32(0)
			if nm.want == "" {
				if from == -1 {
					same = 1
				}
			} else if from >= 0 {
				same = pagesel.PmSameName(src, from, to, []byte(nm.want), 0,
					int32(len(nm.want)))
			}
			if same != 1 {
				note(fmt.Sprintf("%q (line %d): selector %d's name is not "+
					"%q", r.prelude, nm.line, nm.i, nm.want))
				continue
			}
			pass++
		}

		for _, m := range r.matches {
			pb := []byte(m.page)
			best := pagesel.PmBest(src, sels, pb, 0, int32(len(pb)),
				m.first, m.blank, m.left, m.right)
			if best != m.want {
				note(fmt.Sprintf("%q (line %d): page %q wins %d, the corpus "+
					"says %d", r.prelude, m.line, m.page, best, m.want))
				continue
			}
			pass++

			// AND THE WINNER REALLY MATCHES, which `pm-best` could get
			// right by accident if it returned the last index blindly.
			if best >= 0 {
				if pagesel.PmMatches(src, sels, best, pb, 0,
					int32(len(pb)), m.first, m.blank, m.left,
					m.right) != 1 {
					note(fmt.Sprintf("%q (line %d): the winner does not "+
						"match", r.prelude, m.line))
					continue
				}
				// and nothing that matches beats it
				loser := false
				for i := int32(0); i < pagesel.PmCount(sels); i++ {
					if pagesel.PmMatches(src, sels, i, pb, 0,
						int32(len(pb)), m.first, m.blank, m.left,
						m.right) != 1 {
						continue
					}
					if pagesel.PmBeats(sels, i, best) == 1 {
						loser = true
					}
				}
				if loser {
					note(fmt.Sprintf("%q (line %d): a matching selector "+
						"beats the winner", r.prelude, m.line))
					continue
				}
			} else {
				// nothing may match when nothing wins
				for i := int32(0); i < pagesel.PmCount(sels); i++ {
					if pagesel.PmMatches(src, sels, i, pb, 0,
						int32(len(pb)), m.first, m.blank, m.left,
						m.right) == 1 {
						loserNote := fmt.Sprintf("%q (line %d): selector "+
							"%d matches but nothing won", r.prelude,
							m.line, i)
						note(loserNote)
					}
				}
			}
			pass++
		}
	}

	// SPECIFICITY IS A TOTAL ORDER ON THE THREE COUNTS, and `pm-beats` has
	// to be one: never both ways round, never itself, and transitive. Every
	// selector in the corpus against every other, which is a few thousand
	// comparisons and catches an ordering written with the tests in the
	// wrong sequence.
	all := port.NewCells()
	for _, r := range rows {
		src := []byte(r.prelude)
		toks := tokens(r.prelude)
		s := port.NewCells()
		if pagesel.PmCompile(src, toks, 0, port.CellsLen(toks), s) <= 0 {
			continue
		}
		for i := int32(0); i < port.CellsLen(s); i++ {
			port.CellsPush(all, port.CellsAt(s, i))
		}
	}
	n := pagesel.PmCount(all)
	bad := 0
	for i := int32(0); i < n; i++ {
		if pagesel.PmBeats(all, i, i) != 0 {
			bad++
			break
		}
		for j := int32(0); j < n; j++ {
			if pagesel.PmBeats(all, i, j) == 1 &&
				pagesel.PmBeats(all, j, i) == 1 {
				bad++
				break
			}
			for k := int32(0); k < n; k++ {
				if pagesel.PmBeats(all, i, j) == 1 &&
					pagesel.PmBeats(all, j, k) == 1 &&
					pagesel.PmBeats(all, i, k) != 1 {
					bad++
					break
				}
			}
		}
	}
	if bad > 0 {
		note(fmt.Sprintf("specificity is not a strict order (%d)", bad))
	} else {
		pass++
	}

	fmt.Printf("  %d preludes, %d compiled, %d refused, %d selectors\n",
		len(rows), valid, refused, n)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pagesel: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
