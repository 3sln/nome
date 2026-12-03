// The Go arm of `bb repeat`: THE SAME CORPUS THREE TIMES, and every case must
// answer identically in all three passes.
//
// WHAT THIS IS FOR, and why it is not `bb identity` again. The identity gate asks
// whether two HOSTS agree; this asks whether ONE host agrees with ITSELF. Those are
// different questions and the second has caught real bugs in this repository twice:
//
//   - D799: two ports emitted a bundle's image rows in map order where Go sorted
//     them, so the same document serialized differently depending on nothing.
//   - D805: a supply table keyed by URL and not by document, so a case's answers
//     depended on which cases had run before it.
//
// Neither is a disagreement between hosts -- both hosts could have had them -- and
// `bb identity` found the first only because it compares BYTES and would not have
// found the second at all.
//
// SO THREE PASSES, each after a different question:
//
//   1. FORWARD, which is the reference.
//   2. FORWARD AGAIN IN THE SAME PROCESS, which asks whether anything was left
//      behind: a cache keyed too broadly, a counter not reset, a table that grew.
//      SPEC §7 says identical inputs give identical output, and "the second time"
//      is an identical input.
//   3. REVERSED, which asks whether a case's answer depends on its NEIGHBOURS.
//      This is the one that cannot be got by running the suite twice, and it is
//      the shape of the bug D805 found: state that outlives a case.
//
// AND THE COMPARISON IS PER CASE AND NOT PER FILE, because a reversed run's file
// differs by construction. What must not differ is any one case's block.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/nome"
	"nome/resources"
)

const corpusBase = "https://example.org/d/"

type kase struct {
	name  string
	html  string
	extra [][]string
	res   map[string]string
}

func schemes(table map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for u := range table {
		if i := strings.Index(u, ":"); i > 0 && !seen[u[:i]] {
			seen[u[:i]] = true
			out = append(out, u[:i])
		}
	}
	sort.Strings(out)
	return out
}

func unhex(h string) []byte {
	var out []byte
	for i := 0; i+1 < len(h); i += 2 {
		var v int
		fmt.Sscanf(h[i:i+2], "%02x", &v)
		out = append(out, byte(v))
	}
	return out
}

// Reads the corpus into cases. EACH CASE CARRIES ITS OWN TABLES, which is what makes
// reordering meaningful: a case that borrowed its neighbour's configuration would
// answer differently in a different order for a reason that is the HARNESS's and not
// the engine's, and the gate would be reporting its own bug.
func read(path string) ([]string, []kase) {
	fh, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer fh.Close()
	var props []string
	var out []kase
	var extra [][]string
	res := map[string]string{}
	name := ""
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "props ") {
			props = strings.Fields(t[6:])
			continue
		}
		if strings.HasPrefix(t, "case ") {
			name = strings.TrimSpace(t[5:])
			continue
		}
		if strings.HasPrefix(t, "config ") {
			f := strings.SplitN(strings.TrimSpace(t[7:]), " ", 2)
			if len(f) == 2 {
				extra = append(extra, f)
			}
			continue
		}
		if strings.HasPrefix(t, "resource ") {
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 2)
			if len(f) == 2 {
				res[f[0]] = f[1]
			}
			continue
		}
		if strings.HasPrefix(t, "resource-bytes ") {
			f := strings.SplitN(strings.TrimSpace(t[15:]), " ", 2)
			if len(f) == 2 {
				res[f[0]] = string(unhex(f[1]))
			}
			continue
		}
		if strings.HasPrefix(t, "resource-file ") {
			f := strings.SplitN(strings.TrimSpace(t[14:]), " ", 2)
			if len(f) == 2 {
				b, err := os.ReadFile(filepath.Join(filepath.Dir(path), f[1]))
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				res[f[0]] = string(b)
			}
			continue
		}
		// AND AN `expander` OR `provider` LINE IS SKIPPED, with the case it
		// configures. A CALLBACK IS THE HARNESS'S OWN STATE and this gate is
		// asking about the ENGINE's: an expander that counted its calls would
		// answer differently on a second pass because the harness remembered,
		// which is a fact about the arm rather than about nome.
		if strings.HasPrefix(t, "expander ") || strings.HasPrefix(t, "provider ") {
			continue
		}
		out = append(out, kase{name: name, html: t, extra: extra, res: res})
		extra = nil
		res = map[string]string{}
	}
	return props, out
}

func answer(props []string, k kase) string {
	cfg := nome.NewConfig()
	cfg.BaseURL = corpusBase
	for _, e := range k.extra {
		o := int32(0)
		fmt.Sscanf(e[0], "%d", &o)
		cfg = cfg.Sheet(e[1], o)
	}
	table := k.res
	for _, sch := range schemes(table) {
		cfg.Resolver(sch, func(u string) resources.Outcome {
			if b, ok := table[u]; ok {
				return resources.Outcome{Kind: resources.Found, Bytes: []byte(b)}
			}
			return resources.Outcome{Kind: resources.Absent}
		})
	}
	eng := mustNome(nome.New(cfg))
	var b strings.Builder
	doc, refused := tryExpand(eng, k.html)
	if refused {
		fmt.Fprintf(&b, "  expand refused\n")
		return b.String()
	}
	fmt.Fprintf(&b, "  resolved %d\n", mustNome(doc.Resolve(eng)))
	fmt.Fprintf(&b, "  quirks %v\n", doc.Quirks())
	fmt.Fprintf(&b, "  doc-element %d\n", doc.DocumentElement())
	fmt.Fprintf(&b, "  registry-comment %q\n", doc.RegistryComment())
	fmt.Fprintf(&b, "  resource-bytes %d\n", doc.ResourceBytes())
	// AND THE BUNDLE, WHICH IS BYTES. A cascade answers values and a bundle answers
	// an ORDER as well, which is where D799's bug lived: two runs can agree about
	// every value and disagree about the sequence they are written in.
	bundle := doc.Marshal()
	fmt.Fprintf(&b, "  bundle %d\n", len(bundle))
	fmt.Fprintf(&b, "  bundle-hash %d\n", hash(bundle))
	for i, el := range doc.Elements() {
		fmt.Fprintf(&b, "  %d %s\n", i, doc.TagName(el))
		fmt.Fprintf(&b, "    text = %q\n", doc.ChildText(el))
		fmt.Fprintf(&b, "    shadow = %q\n", doc.ShadowText(el))
		for _, p := range props {
			fmt.Fprintf(&b, "    %s = %q\n", p, doc.Value(el, p))
		}
	}
	return b.String()
}

// `h = h*31 + byte` from 17, wrapping, which is `bb embedders`' hash: a bundle is
// kilobytes and a gate nobody reads the output of is a gate.
func hash(s string) int32 {
	h := int32(17)
	for _, c := range []byte(s) {
		h = h*31 + int32(c)
	}
	return h
}

func tryExpand(eng *nome.Engine, src string) (d *nome.Document, refused bool) {
	defer func() {
		if r := recover(); r != nil {
			refused = true
		}
	}()
	return mustNome(eng.Expand(src)), false
}

func main() {
	props, cases := read(os.Args[1])
	// AND A DUMP MODE, which `bb fuzz` uses: the same reader and the same questions,
	// printed rather than compared with themselves. ONE PROGRAM FOR BOTH GATES for
	// D808's reason -- a reference that differs per gate is not a reference, and
	// `bb fuzz` comparing two hosts needs exactly the answers `bb repeat` compares
	// against each other.
	if len(os.Args) > 2 && os.Args[2] == "dump" {
		for _, k := range cases {
			fmt.Printf("case %s\n%s", k.name, answer(props, k))
		}
		fmt.Printf("ran %d\n", len(cases))
		return
	}
	forward := map[string]string{}
	for _, k := range cases {
		forward[k.name] = answer(props, k)
	}
	// AND A ONCE MODE, for the gate's SECOND PROCESS: its question is the dump
	// hash under a fresh process's seeds, which the forward pass alone answers --
	// passes 2 and 3 are the first process's, asked again of the same program.
	once := len(os.Args) > 2 && os.Args[2] == "once"
	// PASS 2: the same order, the same process.
	bad := 0
	for _, k := range cases {
		if once {
			break
		}
		if got := answer(props, k); got != forward[k.name] {
			fmt.Printf("  FAIL %s differs on a second pass\n", k.name)
			bad++
			if bad > 3 {
				break
			}
		}
	}
	// PASS 3: reversed.
	for i := len(cases) - 1; i >= 0 && !once; i-- {
		k := cases[i]
		if got := answer(props, k); got != forward[k.name] {
			fmt.Printf("  FAIL %s differs when the corpus runs backwards\n",
				k.name)
			bad++
			if bad > 6 {
				break
			}
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
	// AND A HASH OF THE WHOLE FORWARD DUMP, which the gate compares across TWO
	// PROCESSES -- the one thing three passes inside one process cannot see.
	//
	// WHY IT MATTERS HERE SPECIFICALLY: a map's iteration order is unspecified,
	// and in Rust it is seeded ONCE PER PROCESS. So a bundle written in map order
	// -- which is exactly D799's bug -- is perfectly stable within a run and
	// differs between runs. Three passes in one process would have called it
	// deterministic.
	names := make([]string, 0, len(forward))
	for n := range forward {
		names = append(names, n)
	}
	sort.Strings(names)
	var all strings.Builder
	for _, n := range names {
		all.WriteString(n)
		all.WriteString(forward[n])
	}
	fmt.Printf("dump %d\n", hash(all.String()))
	fmt.Printf("ran %d\n", len(cases))
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
