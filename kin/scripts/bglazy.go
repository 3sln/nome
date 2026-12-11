// The Go arm of `bb bglazy` (BG2a, D1642; BG2b, D1660): every case rendered
// by `Engine.Render` -- the LAZY render -- and by the staged path (expand,
// resolve, project, emit) -- the EAGER form, SPEC 2.0.4 -- the two files
// compared byte for byte, and the eligibility report compared with the case's
// `want` lines. See kin/scripts/bglazy.

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strings"

	"nome/nome"
)

type part struct{ tag, kind, body string }

type kase struct {
	name  string
	parts []part
	want  []string
	doc   string
}

func read(path string) []kase {
	fh, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer fh.Close()
	var out []kase
	var cur kase
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasPrefix(t, "case "):
			cur = kase{name: strings.TrimSpace(t[5:])}
		case strings.HasPrefix(t, "expander "):
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 3)
			p := part{tag: f[0]}
			if len(f) > 1 {
				p.kind = f[1]
			}
			if len(f) > 2 {
				p.body = f[2]
			}
			cur.parts = append(cur.parts, p)
		case strings.HasPrefix(t, "want "):
			cur.want = append(cur.want, strings.TrimSpace(t[5:]))
		default:
			cur.doc = t
			out = append(out, cur)
		}
	}
	return out
}

// config registers the case's expanders: per tag a shadow root, a children
// replacement, or an `ask` -- `ctx.expand` of the first element with a tag.
func config(k kase) *nome.Config {
	cfg := nome.NewConfig()
	tags := []string{}
	byTag := map[string][]part{}
	for _, p := range k.parts {
		if _, ok := byTag[p.tag]; !ok {
			tags = append(tags, p.tag)
		}
		byTag[p.tag] = append(byTag[p.tag], p)
	}
	for _, tag := range tags {
		ps := byTag[tag]
		cfg = cfg.Expander(tag, func(ctx *nome.Context) nome.Answer {
			var a nome.Answer
			for _, p := range ps {
				switch p.kind {
				case "shadow":
					a.Shadow = p.body
				case "children":
					a.Children = p.body
				case "ask":
					d := ctx.Document()
					for _, el := range d.Elements() {
						if d.TagName(el) == p.body {
							ctx.Expand(el)
							break
						}
					}
				}
			}
			return a
		})
	}
	return cfg
}

// report is the eligibility report without node numbers: `tag lazy` or
// `tag eager reason`, in the order the hosts were expanded.
func report(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		out = append(out, strings.Join(append([]string{f[0]}, f[2:]...), " "))
	}
	return out
}

func main() {
	// bglazy CASES[,CASES...] [filter] [-v]: every case file in turn.
	filter, verbose := "", ""
	if len(os.Args) > 2 {
		filter = os.Args[2]
	}
	if len(os.Args) > 3 {
		verbose = os.Args[3]
	}
	var cases []kase
	for _, path := range strings.Split(os.Args[1], ",") {
		cases = append(cases, read(path)...)
	}
	m := nome.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800}
	pass, total := 0, 0
	for _, k := range cases {
		if filter != "" && !strings.Contains(k.name, filter) {
			continue
		}
		total++
		fail := func(why string) {
			fmt.Printf("  FAIL %s: %s\n", k.name, why)
		}
		eng, err := nome.New(config(k))
		if err != nil {
			fail(err.Error())
			continue
		}
		lazy, err := eng.Render(k.doc, m)
		if err != nil {
			fail("lazy render: " + err.Error())
			continue
		}
		// THE STAGED PATH, the eager form: expand, resolve, the rule asked,
		// project, emit -- on a second engine, so nothing is shared.
		eng2, _ := nome.New(config(k))
		d, err := eng2.Expand(k.doc)
		if err != nil {
			fail("expand: " + err.Error())
			continue
		}
		if _, err := d.Resolve(eng2); err != nil {
			fail("resolve: " + err.Error())
			continue
		}
		got := report(d.LazyEligibility(eng2))
		p, err := eng2.Project(d, m)
		if err != nil {
			fail("project: " + err.Error())
			continue
		}
		eager, err := eng2.Emit(p, d)
		if err != nil {
			fail("emit: " + err.Error())
			continue
		}
		ok := true
		if !bytes.Equal(eager, lazy) {
			fail(fmt.Sprintf("the lazy path's PDF differs from the eager one (%d bytes, %d bytes)",
				len(lazy), len(eager)))
			ok = false
		}
		if strings.Join(got, "\n") != strings.Join(k.want, "\n") {
			fail("the eligibility report differs")
			ok = false
		}
		if !ok || verbose == "-v" {
			fmt.Printf("    want %q\n    got  %q\n", k.want, got)
		}
		if ok {
			pass++
			fmt.Printf("  ok   %s: %s\n", k.name, strings.Join(got, "; "))
		}
	}
	fmt.Printf("  bglazy: %d of %d\n", pass, total)
	if pass != total || total == 0 {
		os.Exit(1)
	}
}
