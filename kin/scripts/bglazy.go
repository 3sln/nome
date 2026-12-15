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
	"strconv"
	"strings"

	"nome/nome"
)

type part struct{ tag, kind, body string }

type kase struct {
	name  string
	parts []part
	want  []string
	held  []string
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
		case strings.HasPrefix(t, "held "):
			cur.held = append(cur.held, strings.TrimSpace(t[5:]))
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
	pass, total, heldTotal := 0, 0, 0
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
		// D1678: and the box mark checked on every box tree it builds
		// (kin/scripts/bglazy_order.go, `checkBoxMarks`).
		nome.BoxMarkCheck = true
		nome.BoxMarkHeld, nome.BoxMarkSizes, nome.BoxMarkFail = nil, nil, nil
		nome.UnitLines = nil
		sumChecked, sumDiffer, sumRecords := nome.HostSumChecked, nome.HostSumDiffer, nome.HostSumRecords
		lazy, err := eng.Render(k.doc, m)
		nome.BoxMarkCheck = false
		if err != nil {
			fail("lazy render: " + err.Error())
			continue
		}
		held, sizes, markFail := nome.BoxMarkHeld, nome.BoxMarkSizes, nome.BoxMarkFail
		unitLines := nome.UnitLines
		sumChecked, sumDiffer = nome.HostSumChecked-sumChecked, nome.HostSumDiffer-sumDiffer
		for i := range sumRecords {
			sumRecords[i] = nome.HostSumRecords[i] - sumRecords[i]
		}
		heldTotal += len(held)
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
		// D1678: the hosts the box tree held, in mark order, and the mark.
		if h := held; strings.Join(h, " ") != strings.Join(k.held, " ") {
			fail(fmt.Sprintf("held %q, want %q", h, k.held))
			ok = false
		}
		for _, f := range markFail {
			fail("box mark: " + f)
			ok = false
		}
		if !ok || verbose == "-v" {
			fmt.Printf("    want %q\n    got  %q\n", k.want, got)
		}
		if ok {
			pass++
			fmt.Printf("  ok   %s: %s\n", k.name, strings.Join(got, "; "))
			for _, sz := range sizes {
				fmt.Printf("         held %s\n", sz)
			}
			for _, sz := range unitLines {
				fmt.Printf("         units %s\n", sz)
			}
			if sumRecords[1]+sumRecords[2]+sumRecords[3] > 0 {
				fmt.Printf("         summaries: %d counter, %d list-item, %d quote runs; %d compared with the whole walk, %d differ\n",
					sumRecords[1], sumRecords[2], sumRecords[3], sumChecked, sumDiffer)
			}
		}
	}
	fmt.Printf("  bglazy: %d of %d (%d hosts held as placeholders, box mark checked; %d box trees block-ordered, every arena's units read off it)\n", pass, total, heldTotal, nome.UnitOrdered)
	fmt.Printf("  bglazy cut: %d renders cut every unit from the arenas emission does not read as it began (%d cells given back), and stayed the eager bytes\n",
		nome.CutRenders, nome.CutCells)
	if filter == "" && nome.CutRenders == 0 {
		fmt.Printf("  FAIL cut: no render cut its units\n")
		pass = -1
	}
	fmt.Printf("  bglazy memo: %d host trees materialised from their memo, %d cells differ (%d memo cells)\n",
		nome.MemoTrees, nome.MemoDiffer, nome.MemoCells)
	if nome.MemoDiffer != 0 || (filter == "" && nome.MemoTrees == 0) {
		fmt.Printf("  FAIL memo: every host's tree must come back from its memo\n")
		pass = -1
	}
	// D1694: the block order reached the cases that hold a host.
	if filter == "" && nome.UnitOrdered == 0 {
		fmt.Printf("  FAIL block order: no render put its units in block order\n")
		pass = -1
	}
	fmt.Printf("  bglazy host summaries: %d counter, %d list-item, %d quote runs; %d comparisons with the whole walk, %d differ\n",
		nome.HostSumRecords[1], nome.HostSumRecords[2], nome.HostSumRecords[3], nome.HostSumChecked, nome.HostSumDiffer)
	bad := pass != total || total == 0 || (filter == "" && heldTotal == 0)
	// D1683: the summaries were compared, and none differed.
	if nome.HostSumDiffer != 0 || (filter == "" && (nome.HostSumChecked == 0 ||
		nome.HostSumRecords[1] == 0 || nome.HostSumRecords[2] == 0 || nome.HostSumRecords[3] == 0)) {
		fmt.Printf("  FAIL host summaries: every kind must be recorded and compared, none may differ\n")
		bad = true
	}
	if !boxOrder(cases, filter, m) {
		bad = true
	}
	if bad {
		os.Exit(1)
	}
}

// renderOrdered renders a case with the box-order probe in `mode`
// (kin/scripts/bglazy_order.go), plain or PDF/UA, and answers the PDF and how
// many boxes the probe renumbered.
func renderOrdered(k kase, doc string, ua bool, mode string, m nome.Medium) (out []byte, moved int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
		nome.BoxOrder = ""
	}()
	cfg := config(k)
	if ua {
		cfg = cfg.Setting("pdf-ua", "yes")
	}
	nome.BoxOrder, nome.BoxOrderMoved = mode, 0
	eng, err := nome.New(cfg)
	if err != nil {
		return nil, 0, err
	}
	out, err = eng.Render(doc, m)
	return out, nome.BoxOrderMoved, err
}

// boxOrder (D1667, BG2b-2): BOX NUMBERS CARRY NO ORDER. Every case, plain and
// PDF/UA, rendered with every expanded host's descendant boxes moved to the
// end of the box arena (BG2b's box mark) must be the reference's bytes; and
// the tracked inputs NOME_BGLAZY_SAMPLE lists (a sample of the inventory, no
// shadow trees needed) rendered with three random subtrees' boxes moved to
// the end, and with every box given a random new number, must be too.
func boxOrder(cases []kase, filter string, m nome.Medium) bool {
	ok, total, reached := 0, 0, 0
	check := func(name string, k kase, doc string, ua bool, mode string) {
		total++
		a, _, err1 := renderOrdered(k, doc, ua, "", m)
		b, moved, err2 := renderOrdered(k, doc, ua, mode, m)
		tag := name + " [" + mode + "]"
		if ua {
			tag += " (pdf-ua)"
		}
		switch {
		case err1 != nil && err2 != nil && err1.Error() == err2.Error():
			ok++ // refused alike
		case err1 != nil || err2 != nil:
			fmt.Printf("  FAIL box order %s: %v / %v\n", tag, err1, err2)
		case !bytes.Equal(a, b):
			fmt.Printf("  FAIL box order %s: renumbering %d boxes changed the PDF (%d / %d bytes)\n",
				tag, moved, len(a), len(b))
		default:
			ok++
			if moved > 0 {
				reached++
			}
		}
	}
	for _, k := range cases {
		if filter != "" && !strings.Contains(k.name, filter) {
			continue
		}
		for _, ua := range []bool{false, true} {
			doc := k.doc
			if ua {
				doc = `<html lang="en"><title>T</title>` + doc
			}
			check(k.name, k, doc, ua, "hosts")
		}
	}
	if list := os.Getenv("NOME_BGLAZY_SAMPLE"); list != "" && filter == "" {
		raw, err := os.ReadFile(list)
		if err != nil {
			fmt.Printf("  FAIL box order: %v\n", err)
			return false
		}
		for i, path := range strings.Fields(string(raw)) {
			src, err := os.ReadFile(path)
			if err != nil {
				fmt.Printf("  FAIL box order %s: %v\n", path, err)
				total++
				continue
			}
			seed := strconv.Itoa(i + 1)
			check(path, kase{name: path}, string(src), false, "subtree:"+seed)
			check(path, kase{name: path}, string(src), false, "shuffle:"+seed)
		}
	}
	fmt.Printf("  bglazy box order: %d of %d renders unchanged by renumbering (%d renumbered a box)\n",
		ok, total, reached)
	return ok == total && reached > 0
}
