package main

// Runs the WPT html5lib tree-construction corpus against nome's parser.
//
// The .dat format is one test per blank-line-separated block: `#data` is the
// input, `#document` the expected tree in html5lib's indented notation. A
// block with `#document-fragment` parses in a context element, which nome has
// no entry point for yet, so those are counted separately rather than failed.
//
// The serializer here is the interesting half: it walks nome's three integer
// arrays and prints them in the corpus's notation, which is the only way to
// compare a DOM built in four languages against a fixture written in none.

import (
	"fmt"
	"nome/dom"
	"nome/port"
	"nome/tokens"
	"nome/tree"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type doc struct {
	nodes, attrs, text *port.Cells
	root               int32
}

func parse(src string) doc {
	b := []byte(src)
	toks := port.NewCells()
	tokens.Tokenize(toks, b)
	d := doc{port.NewCells(), port.NewCells(), port.NewCells(), 0}
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	d.root = tree.Build(b, d.nodes, d.attrs, d.text, stack, st, afe, toks)
	return d
}

func (d doc) str(at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(d.text, i)))
	}
	return sb.String()
}

func (d doc) field(n, f int32) int32 { return dom.NodeAt(d.nodes, n, f) }

func (d doc) walk(n, depth int32, out *strings.Builder) {
	d.self(n, depth, out)
	next := depth
	if d.field(n, dom.NfKind()) != dom.NkDocument() {
		next++
	}
	for c := dom.FirstChild(d.nodes, n); c >= 0; c = d.field(c, dom.NfNext()) {
		d.walk(c, next, out)
	}
}

func (d doc) self(n, depth int32, out *strings.Builder) {
	if d.field(n, dom.NfKind()) == dom.NkDocument() {
		return
	}
	pad := "| " + strings.Repeat("  ", int(depth))
	name := d.str(d.field(n, dom.NfStart()), d.field(n, dom.NfSpan()))
	switch d.field(n, dom.NfKind()) {
	case dom.NkElement():
		// html5lib prints a foreign element with its namespace prefix.
		switch d.field(n, dom.NfNs()) {
		case dom.NsMathml():
			name = "math " + name
		case dom.NsSvg():
			name = "svg " + name
		}
		fmt.Fprintf(out, "%s<%s>\n", pad, name)
		var as []string
		for a := d.field(n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.attrs, a, dom.AfNext()) {
			as = append(as, fmt.Sprintf("%s  %s=\"%s\"\n", pad,
				d.str(dom.AttrAt(d.attrs, a, dom.AfName()), dom.AttrAt(d.attrs, a, dom.AfNameSpan())),
				d.str(dom.AttrAt(d.attrs, a, dom.AfValue()), dom.AttrAt(d.attrs, a, dom.AfValueSpan()))))
		}
		sort.Strings(as)
		for _, a := range as {
			out.WriteString(a)
		}
	case dom.NkText():
		fmt.Fprintf(out, "%s\"%s\"\n", pad, name)
	case dom.NkComment():
		fmt.Fprintf(out, "%s<!-- %s -->\n", pad, name)
	case dom.NkDoctype():
		fmt.Fprintf(out, "%s<!DOCTYPE %s>\n", pad, name)
	case dom.NkPi():
		fmt.Fprintf(out, "%s<?%s %s?>\n", pad, name,
			d.str(d.field(n, dom.NfData()), d.field(n, dom.NfDataSpan())))
	case dom.NkFragment():
		// A template's content prints as a bare `content` line.
		fmt.Fprintf(out, "%scontent\n", pad)
	}
}

type tcase struct {
	data, want string
	fragment   bool
}

func cases(src string) []tcase {
	var out []tcase
	for _, block := range strings.Split(src, "\n\n#data\n") {
		block = strings.TrimPrefix(block, "#data\n")
		di := strings.Index(block, "\n#errors")
		if di < 0 {
			continue
		}
		t := tcase{data: block[:di]}
		t.fragment = strings.Contains(block, "#document-fragment")
		if k := strings.Index(block, "\n#document\n"); k >= 0 {
			t.want = strings.TrimRight(block[k+len("\n#document\n"):], "\n")
		}
		out = append(out, t)
	}
	return out
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	files, _ := filepath.Glob(filepath.Join(dir, "*.dat"))
	sort.Strings(files)
	pass, fail, skip := 0, 0, 0
	worst := map[string]int{}
	shown := 0
	for _, fn := range files {
		base := strings.TrimSuffix(filepath.Base(fn), ".dat")
		if filter != "" && !strings.Contains(base, filter) {
			continue
		}
		raw, err := os.ReadFile(fn)
		if err != nil {
			continue
		}
		for _, t := range cases(string(raw)) {
			if t.fragment {
				skip++
				continue
			}
			var got strings.Builder
			func() {
				defer func() {
					if r := recover(); r != nil {
						got.WriteString(fmt.Sprintf("PANIC %v\n", r))
					}
				}()
				d := parse(t.data)
				d.walk(d.root, 0, &got)
			}()
			g := strings.TrimRight(got.String(), "\n")
			if g == t.want {
				pass++
				continue
			}
			fail++
			worst[base]++
			if verbose == "-v" && shown < 8 {
				shown++
				fmt.Printf("    %s: %q\n      want\n%s\n      got\n%s\n",
					base, t.data, indent(t.want), indent(g))
			}
		}
	}
	total := pass + fail
	fmt.Printf("  wpt tree construction: %d of %d pass (%.1f%%), %d fragment tests not run\n",
		pass, total, 100*float64(pass)/float64(total), skip)
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range worst {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for i, r := range rs {
		if i == 12 {
			fmt.Printf("    ... and %d more files\n", len(rs)-12)
			break
		}
		fmt.Printf("    %-34s %d\n", r.k, r.v)
	}
}

func indent(s string) string {
	if s == "" {
		return "        (nothing)"
	}
	return "        " + strings.ReplaceAll(s, "\n", "\n        ")
}
