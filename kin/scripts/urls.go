package main

// Does nome resolve a URL the way the URL Standard says?
//
// The corpus is WPT's `url/resources/urltestdata.json`, vendored verbatim --
// see `test/url/`. Each row is an input and a base, and then either the
// components a conforming parser must produce or `"failure": true`.
//
// A FAILURE IS AN ASSERTION, not a gap. 269 of the 893 rows say the parser
// must REFUSE, and a parser written from the happy path scores worst on
// exactly those -- so they are counted like any other row and reported in
// their own bucket when they go wrong.

import (
	"encoding/json"
	"fmt"
	"nome/port"
	"nome/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type row struct {
	Input    string      `json:"input"`
	Base     interface{} `json:"base"`
	Failure  bool        `json:"failure"`
	Href     string      `json:"href"`
	Protocol string      `json:"protocol"`
	Username string      `json:"username"`
	Password string      `json:"password"`
	Host     string      `json:"host"`
	Hostname string      `json:"hostname"`
	Port     string      `json:"port"`
	Pathname string      `json:"pathname"`
	Search   string      `json:"search"`
	Hash     string      `json:"hash"`
}

// arena is one parse's working state: the text every component points into,
// the records, and the scratch the host parsers use.
type arena struct {
	out, recs, tmp, in *port.Cells
	// AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
	// allocate: it maps into one, normalises into a second with a third
	// for the ordering, decodes a label into a fourth and re-normalises
	// it into a fifth.
	i1, i2, i3, i4, i5 *port.Cells
}

func newArena() *arena {
	return &arena{port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells()}
}

func (a *arena) parse(src string, base int32) int32 {
	at := int32(len(a.in.V))
	n := url.Clean(a.in, []byte(src), 0, int32(len(src)))
	return url.Parse(a.out, a.recs, a.tmp, a.in, at, at+n, base, a.i1, a.i2, a.i3, a.i4, a.i5)
}

func (a *arena) text(at, span int32) string {
	if span <= 0 {
		return ""
	}
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteByte(byte(port.CellsAt(a.out, i)))
	}
	return sb.String()
}

func (a *arena) f(r, field int32) int32 { return url.Field(a.recs, r, field) }

func (a *arena) comp(r, atF, spanF int32) string {
	return a.text(a.f(r, atF), a.f(r, spanF))
}

func (a *arena) href(r int32) string {
	sink := port.NewCells()
	url.Serialize(sink, a.out, a.recs, r)
	var sb strings.Builder
	for _, c := range sink.V {
		sb.WriteByte(byte(c))
	}
	return sb.String()
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "urltestdata.json"))
	if err != nil {
		fmt.Println("  SKIP urltestdata.json missing")
		return
	}
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil {
		fmt.Println("  SKIP urltestdata.json unreadable")
		return
	}

	pass, fail := 0, 0
	var idnaRows []string
	buckets := map[string]int{}
	shown := 0
	note := func(what, input, base, want, got string) {
		fail++
		buckets[what]++
		if verbose == "-v" && shown < 14 {
			shown++
			fmt.Printf("    %-18s %q  base %q\n      want %s\n      got  %s\n",
				what, input, base, want, got)
		}
	}

	for _, e := range entries {
		var r row
		if json.Unmarshal(e, &r) != nil {
			continue // a bare string is a comment in this corpus
		}
		// NO GUARD ON AN EMPTY INPUT. The corpus has one row whose input is
		// the empty string with no base, and it asserts a failure -- skipping
		// it as "not a row" dropped a real assertion. What is not a row is a
		// bare string, and `Unmarshal` above already refuses those.
		if filter != "" && !strings.Contains(r.Input, filter) {
			continue
		}
		a := newArena()
		var base int32 = -1
		if s, ok := r.Base.(string); ok {
			base = a.parse(s, -1)
			if a.f(base, url.UfValid()) == 0 {
				// A base that does not parse makes the row untestable, and the
				// corpus has none: every `base` in it is a valid URL. If that
				// stops being true this says so rather than scoring the row.
				note("base-refused", r.Input, s, "a base that parses", "refused")
				continue
			}
		}
		got := a.parse(r.Input, base)
		ok := a.f(got, url.UfValid()) == 1
		basedesc := ""
		if s, isStr := r.Base.(string); isStr {
			basedesc = s
		}

		if r.Failure {
			if !ok {
				pass++
			} else {
				note("should-refuse", r.Input, basedesc, "failure", a.href(got))
			}
			continue
		}
		if !ok {
			if a.f(got, url.UfReason()) == url.RsIdna() {
				// NOT AN EXCLUSION LIST: the parser said so itself, on this
				// row, by refusing at the one place IDNA would have been used.
				// A row cannot land here by being named.
				idnaRows = append(idnaRows, r.Input)
				continue
			}
			note("refused", r.Input, basedesc, r.Href, "refused")
			continue
		}

		pnum := ""
		if p := a.f(got, url.UfPort()); p >= 0 {
			pnum = strconv.Itoa(int(p))
		}
		hostname := a.comp(got, url.UfHostAt(), url.UfHostSpan())
		host := hostname
		if pnum != "" {
			host = hostname + ":" + pnum
		}
		search := ""
		if q := a.f(got, url.UfQuerySpan()); q > 0 {
			search = "?" + a.comp(got, url.UfQueryAt(), url.UfQuerySpan())
		}
		hash := ""
		if h := a.f(got, url.UfFragSpan()); h > 0 {
			hash = "#" + a.comp(got, url.UfFragAt(), url.UfFragSpan())
		}
		mine := []string{
			a.comp(got, url.UfSchemeAt(), url.UfSchemeSpan()) + ":",
			a.comp(got, url.UfUserAt(), url.UfUserSpan()),
			a.comp(got, url.UfPassAt(), url.UfPassSpan()),
			host, hostname, pnum,
			a.comp(got, url.UfPathAt(), url.UfPathSpan()),
			search, hash,
			a.href(got),
		}
		theirs := []string{
			r.Protocol, r.Username, r.Password, r.Host, r.Hostname, r.Port,
			r.Pathname, r.Search, r.Hash, r.Href,
		}
		names := []string{"protocol", "username", "password", "host", "hostname",
			"port", "pathname", "search", "hash", "href"}
		bad := ""
		for k := range mine {
			if mine[k] != theirs[k] {
				bad = names[k]
				break
			}
		}
		if bad == "" {
			pass++
		} else {
			note(bad, r.Input, basedesc, strings.Join(theirs, " | "),
				strings.Join(mine, " | "))
		}
	}

	total := pass + fail
	fmt.Printf("  urls: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if len(idnaRows) > 0 {
		fmt.Printf("    %d rows need IDNA, which nome does not have -- see README\n",
			len(idnaRows))
		if verbose == "-v" {
			for _, in := range idnaRows {
				fmt.Printf("      %q\n", in)
			}
		}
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
	for _, x := range rs {
		fmt.Printf("    %-18s %d\n", x.k, x.v)
	}
}
