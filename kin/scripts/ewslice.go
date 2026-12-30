// The EW4 oracle (BG2b-4b, D1890): `bb eagerwin --slice [filter]`. For every
// input the EW1 census admits to the general path at EW5 (no reason but the
// size threshold), and for every ledger and book whatever its reasons, the
// document is prepared as `Render` holds it before the box tree
// (`Engine.EwPrepare`), grouped by the census's units (`Document.EwGroups`)
// and cut into window documents (`Document.EwWindow`, kin's
// `nome.ewslice`):
//
//   - ONE WINDOW OVER EVERY UNIT renders the document byte for byte: its PDF
//     is `Engine.Render`'s.
//   - EVERY WINDOW of a partition of the units (three for a tracked input,
//     a window's weight of units -- 64 estimated pages -- for a ledger or a
//     book), and the first and the last unit alone: every per-node row the
//     window makes again (computed text, display, font sizes) or copies
//     (style rows by class, `pgen`, writing modes, slots, counter rows)
//     equals the resident row of the node it stands for (`Document.EwDiff`),
//     and its tree is the resident tree with the other units taken out,
//     found from the census alone (`Document.EwDiffTree`).
//
// One line an input, then a summary. Any difference prints FAIL and the run
// exits 1. NOME_EWSLICE_ADMITTED names a file for the inputs checked and
// their unit counts, which the Rust arm (kin/scripts/ewslice.rs) reads.
// NOME_EWSLICE_MEM=1 also prints each window document's arenas in cells next
// to the resident's, and its own Go heap after a collection with the
// resident alive (D1891).
package main

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"

	"nome/eagerwin"
	nomeapi "nome/nome"
	"nome/port"
)

var sliceMedium = nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800}

type sliceRow struct {
	name              string
	units, windows    int
	bytesOK, rendered bool
	diffs             map[string]int32
	skipped, err      string
	nodes, keptMax    int32
}

// windowsOf is the partition the rows are checked on, plus the first and the
// last unit alone.
func windowsOf(name string, units *port.Cells) [][2]int32 {
	n := port.CellsLen(units) / eagerwin.EwUnitStride()
	var out [][2]int32
	if n == 0 {
		return [][2]int32{{0, 0}}
	}
	if g := group(name); g == "ledger" || g == "book" {
		a, w := int32(0), int32(0)
		for u := int32(0); u < n; u++ {
			w += port.CellsAt(units, u*eagerwin.EwUnitStride()+3)
			if w >= eagerwin.EwWindowWeight() || u == n-1 {
				out = append(out, [2]int32{a, u + 1})
				a, w = u+1, 0
			}
		}
	} else {
		step := (n + 2) / 3
		for a := int32(0); a < n; a += step {
			out = append(out, [2]int32{a, min(a+step, n)})
		}
	}
	out = append(out, [2]int32{0, 1})
	if n > 1 {
		out = append(out, [2]int32{n - 1, n})
	}
	return out
}

func sliceOne(name, path, root string, admitted bool) (out sliceRow) {
	out = sliceRow{name: name, diffs: map[string]int32{}}
	defer func() {
		if r := recover(); r != nil {
			out.err = fmt.Sprint(r)
		}
	}()
	if !admitted {
		out.skipped = "not admitted"
		return
	}
	srcb, err := os.ReadFile(path)
	if err != nil {
		out.err = err.Error()
		return
	}
	src := string(srcb)
	cfg := nomeapi.NewConfig()
	cfg.BaseURL = base
	cfg.Resolver("https", resolver(root))
	e, err := nomeapi.New(cfg)
	if err != nil {
		out.err = err.Error()
		return
	}
	d, err := e.EwPrepare(src, sliceMedium)
	if err != nil {
		out.err = err.Error()
		return
	}
	disp := d.Display(e)
	feats := bits(e, d)
	tree, ids, sums, units, skel := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	eagerwin.EwTreeIds(d.Nodes, d.SlotOf, disp, feats, d.DocumentElement(), tree, ids)
	eagerwin.EwSums(tree, sums)
	spine := eagerwin.EwSpine(tree, sums)
	eagerwin.EwUnits(tree, sums, spine, units, skel)
	eagerwin.EwReasons(tree, sums, spine, units, skel, 0, eagerwin.EwWindowWeight(), 2, port.NewCells())
	out.units = int(port.CellsLen(units) / eagerwin.EwUnitStride())
	idx := d.EwGroups(ids, units)
	all := int32(out.units)
	whole, err := e.Render(src, sliceMedium)
	if err != nil {
		out.err = "render: " + err.Error()
		return
	}
	w, _, err := d.EwWindow(e, idx, 0, all)
	if err != nil {
		out.skipped = err.Error()
		return
	}
	one, err := e.EwRender(w, sliceMedium)
	if err != nil {
		out.err = "one window: " + err.Error()
		return
	}
	out.rendered = true
	out.bytesOK = bytes.Equal(one, whole)
	mem := os.Getenv("NOME_EWSLICE_MEM") == "1"
	if mem {
		fmt.Printf("mem\t%s\tresident\t%s\n", name, arenaLine(d.CascadeArenas()))
	}
	heap := func() int64 {
		var ms runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&ms)
		return int64(ms.HeapAlloc)
	}
	if mem {
		fmt.Printf("mem\t%s\tresident-heap\t%d\n", name, heap())
	}
	for _, ab := range windowsOf(name, units) {
		before := int64(0)
		if mem {
			before = heap()
		}
		ww, kept, err := d.EwWindow(e, idx, ab[0], ab[1])
		if err != nil {
			out.err = fmt.Sprintf("window [%d, %d): %v", ab[0], ab[1], err)
			return
		}
		out.windows++
		if k := port.CellsLen(kept); k > out.keptMax {
			out.keptMax = k
		}
		diff, err := d.EwDiff(e, ww, kept)
		if err != nil {
			out.err = fmt.Sprintf("diff [%d, %d): %v", ab[0], ab[1], err)
			return
		}
		for k, v := range diff {
			out.diffs[k] += v
		}
		out.diffs["tree"] += d.EwDiffTree(ww, kept, tree, ids, units, spine, ab[0], ab[1])
		if mem {
			// The window document's own heap: what it holds once its display
			// arena and computed-text table are made, the resident's alive.
			own := heap() - before
			fmt.Printf("mem\t%s\t[%d,%d)\tkept=%d\theap=%d\t%s\n", name, ab[0], ab[1], port.CellsLen(kept), own,
				arenaLine(ww.CascadeArenas()))
			runtime.KeepAlive(ww)
		}
	}
	out.nodes = int32(port.CellsLen(d.Nodes))
	return out
}

func arenaLine(m map[string]int64) string {
	var ks []string
	total := int64(0)
	for k, v := range m {
		ks = append(ks, k)
		total += v
	}
	sort.Strings(ks)
	var b strings.Builder
	fmt.Fprintf(&b, "total=%d", total)
	for _, k := range ks {
		fmt.Fprintf(&b, " %s=%d", k, m[k])
	}
	return b.String()
}

func sliceMain(rows []row, list [][3]string) {
	var out []sliceRow
	var admittedList strings.Builder
	for i, f := range list {
		r := rows[i]
		g := group(f[0])
		admitted := g == "ledger" || g == "book" ||
			(r.err == "" && slice(r.unit|r.skel|r.doc) == 5)
		s := sliceOne(f[0], f[1], f[2], admitted)
		if s.skipped == "not admitted" {
			continue
		}
		fmt.Fprintf(&admittedList, "%s\t%s\t%s\t%d\n", f[0], f[1], f[2], s.units)
		out = append(out, s)
		var dk []string
		for k, v := range s.diffs {
			dk = append(dk, fmt.Sprintf("%s=%d", k, v))
		}
		sort.Strings(dk)
		fmt.Printf("slice\t%s\tnodes=%d\tunits=%d\twindows=%d\tkeptmax=%d\tbytes=%v\tdiffs=%s\tskipped=%s\t%s\n",
			s.name, s.nodes/14, s.units, s.windows, s.keptMax, s.bytesOK, strings.Join(dk, ","), s.skipped, s.err)
	}
	if p := os.Getenv("NOME_EWSLICE_ADMITTED"); p != "" {
		if err := os.WriteFile(p, []byte(admittedList.String()), 0o644); err != nil {
			fmt.Printf("FAIL the admitted list: %v\n", err)
			os.Exit(1)
		}
	}
	groups := []string{"tracked", "small", "ledger", "book"}
	fmt.Println()
	fmt.Println("summary: inputs checked, skipped (why), one-window PDFs equal to Render's, windows whose every per-node row is the resident one")
	bad := 0
	for _, g := range groups {
		n, skipped, same, windows, clean := 0, map[string]int{}, 0, 0, 0
		for _, s := range out {
			if group(s.name) != g {
				continue
			}
			n++
			if s.skipped != "" {
				skipped[s.skipped]++
				continue
			}
			if s.err != "" {
				fmt.Printf("FAIL %s: %s\n", s.name, s.err)
				bad++
				continue
			}
			if s.bytesOK {
				same++
			} else {
				fmt.Printf("FAIL %s: one window over every unit is not Render's PDF\n", s.name)
				bad++
			}
			windows += s.windows
			total := int32(0)
			for _, v := range s.diffs {
				total += v
			}
			if total == 0 {
				clean += s.windows
			} else {
				fmt.Printf("FAIL %s: per-node rows differ: %v\n", s.name, s.diffs)
				bad++
			}
		}
		fmt.Printf("  %-8s inputs %d, skipped %v, one window = Render %d, windows %d, rows equal in %d\n", g, n, skipped, same, windows, clean)
	}
	if bad > 0 {
		os.Exit(1)
	}
}

// THE EW5 ORACLE (D1897): `bb eagerwin --loop [filter]`. For every input the
// census admits to the general path (as `--slice` admits them) and every
// ledger, book and block document (kin/scripts/blockdoc.py), the document is rendered through EW5's window loop
// (`Engine.EwLoopRender`, the byte route and the size threshold set aside)
// with windows of one and of two pages, which cuts it at every unit edge a
// page starts with, and its PDF must be `Render`'s byte for byte wherever
// the loop took it. And for every input, `Render` with `eager-window-pages`
// 0 (every admitted document windowed in production windows, every refused
// one projected from the document the route prepared) must be `Render`
// with the threshold out of reach. One line an input, then a summary.
// NOME_EWSLICE_ADMITTED names the list the Rust, Java and C# arms
// (kin/scripts/ewloop.rs, ewloop.java, ewloop.cs) check the same way on
// their hosts: the windows each loop wrote, the decline each loop and the
// production render reported (D1962's reason and detail, D1970), and the
// whole render's PDF (kept under NOME_EWLOOP_WHOLE), which every host's
// whole render must be byte for byte.
type loopRow struct {
	name                string
	admitted            bool
	windows             [2]int32
	equal               [2]bool
	routed, routedEqual bool
	err                 string
	// declines: the last decline the 1- and 2-page loops and the routed
	// render reported, "reason:detail" ("0:0" for none).
	declines [3]string
	whole    string
}

// lastDecline is the decline the nome package reported last (D1962's
// declineProbe, set through the gate-only ObserveDecline).
var lastDecline [2]int32

func takeDecline() string {
	s := fmt.Sprintf("%d:%d", lastDecline[0], lastDecline[1])
	lastDecline = [2]int32{}
	return s
}

func loopOne(name, path, root string, admitted bool) (out loopRow) {
	out = loopRow{name: name, admitted: admitted}
	defer func() {
		if r := recover(); r != nil {
			out.err = fmt.Sprint(r)
		}
	}()
	srcb, err := os.ReadFile(path)
	if err != nil {
		out.err = err.Error()
		return
	}
	src := string(srcb)
	engine := func(pages string) *nomeapi.Engine {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = base
		cfg.Resolver("https", resolver(root))
		if pages != "" {
			cfg.Setting("eager-window-pages", pages)
		}
		e, err := nomeapi.New(cfg)
		if err != nil {
			panic(err)
		}
		return e
	}
	whole, err := engine("1000000").Render(src, sliceMedium)
	if err != nil {
		out.err = "render: " + err.Error()
		return
	}
	if d := os.Getenv("NOME_EWLOOP_WHOLE"); d != "" {
		out.whole = d + "/" + strings.ReplaceAll(name, "/", "_") + ".pdf"
		if err := os.WriteFile(out.whole, whole, 0o644); err != nil {
			out.err = "whole: " + err.Error()
			return
		}
	}
	out.declines = [3]string{"0:0", "0:0", "0:0"}
	if admitted {
		e := engine("")
		for i, pages := range []int32{1, 2} {
			takeDecline()
			pdf, n, err := e.EwLoopRender(src, sliceMedium, pages)
			out.declines[i] = takeDecline()
			if err != nil {
				out.err = fmt.Sprintf("loop %d: %v", pages, err)
				return
			}
			out.windows[i] = n
			out.equal[i] = n == 0 || bytes.Equal(pdf, whole)
			// NOME_EWLOOP_DUMP=dir keeps an unequal input's two PDFs there
			// (whole.pdf and loop-N.pdf under the input's name) to compare.
			if d := os.Getenv("NOME_EWLOOP_DUMP"); d != "" && !out.equal[i] {
				stem := d + "/" + strings.ReplaceAll(name, "/", "_")
				_ = os.WriteFile(stem+"-whole.pdf", whole, 0o644)
				_ = os.WriteFile(fmt.Sprintf("%s-loop-%d.pdf", stem, pages), pdf, 0o644)
			}
		}
	}
	takeDecline()
	routed, err := engine("0").Render(src, sliceMedium)
	out.declines[2] = takeDecline()
	if err != nil {
		out.err = "routed: " + err.Error()
		return
	}
	out.routed = true
	out.routedEqual = bytes.Equal(routed, whole)
	if d := os.Getenv("NOME_EWLOOP_DUMP"); d != "" && !out.routedEqual {
		stem := d + "/" + strings.ReplaceAll(name, "/", "_")
		_ = os.WriteFile(stem+"-whole.pdf", whole, 0o644)
		_ = os.WriteFile(stem+"-routed.pdf", routed, 0o644)
	}
	return out
}

func loopMain(rows []row, list [][3]string) {
	nomeapi.ObserveDecline(func(r, d int32) { lastDecline = [2]int32{r, d} })
	var out []loopRow
	// The Rust arm's list (kin/scripts/ewloop.rs): every input, whether the
	// census admitted it, and the windows the Go loop wrote at one and two
	// pages, which the Rust loop must write too.
	var loopList bytes.Buffer
	for i, f := range list {
		r := rows[i]
		g := group(f[0])
		admitted := g == "ledger" || g == "book" || g == "block" ||
			(r.err == "" && slice(r.unit|r.skel|r.doc) == 5)
		s := loopOne(f[0], f[1], f[2], admitted)
		out = append(out, s)
		fmt.Printf("loop\t%s\tadmitted=%v\twindows1=%d\twindows2=%d\tequal=%v,%v\trouted=%v\t%s\n",
			s.name, s.admitted, s.windows[0], s.windows[1], s.equal[0], s.equal[1], s.routedEqual, s.err)
		adm := 0
		if s.admitted {
			adm = 1
		}
		fmt.Fprintf(&loopList, "%s\t%s\t%s\t%d\t%d\t%d\t%s\t%s\t%s\t%s\n", f[0], f[1], f[2], adm, s.windows[0], s.windows[1],
			s.declines[0], s.declines[1], s.declines[2], s.whole)
	}
	if p := os.Getenv("NOME_EWSLICE_ADMITTED"); p != "" {
		if err := os.WriteFile(p, loopList.Bytes(), 0o644); err != nil {
			fmt.Printf("FAIL the admitted list: %v\n", err)
			os.Exit(1)
		}
	}
	fmt.Println()
	fmt.Println("summary: inputs, admitted, windowed (1-page / 2-page windows), cuts (windows - 1, summed), PDFs equal; production route (threshold 0) equal to whole")
	bad := 0
	for _, g := range []string{"tracked", "small", "ledger", "book", "block"} {
		n, adm, routedOK := 0, 0, 0
		var win, cuts, same [2]int
		for _, s := range out {
			if group(s.name) != g {
				continue
			}
			n++
			if s.err != "" {
				fmt.Printf("FAIL %s: %s\n", s.name, s.err)
				bad++
				continue
			}
			if s.admitted {
				adm++
			}
			for i := 0; i < 2; i++ {
				// EW7 (c) (D1908): a block document is built to be cut, so
				// one the loop declined is a fault, not a pass: a decline
				// (a refusal the census missed, a layout feedback) would
				// otherwise hide a whole document from the comparison. And
				// since D1920 a bench book (`book/`), which the census
				// admits, and since D1932 a realistic one too: its
				// footnotes (D1924), chapter pages (D1918) and
				// `target-counter()` references (EW8) are carried.
				// EW7 (d) (D1934): a block document whose name ends
				// `-refused` is built to be declined (`pfloat-defer-refused`:
				// an authored `float-defer`, plan note §29.5), so one that
				// windows is the fault.
				// D1958 (plan note §35.5): a realistic book is declined
				// since, its `.aside` floats beside its `target-counter()`
				// references (`ew-float-forward`, the document's `er-float`:
				// a window's rounds and the whole's settle on different float
				// layouts), so one that windows is the fault.
				if (g == "block" && strings.HasSuffix(s.name, "-refused")) || strings.HasPrefix(s.name, "realistic/") {
					if s.windows[i] != 0 {
						fmt.Printf("FAIL %s: the %d-page windows took a document built to be refused (%d windows)\n", s.name, i+1, s.windows[i])
						bad++
					}
				} else if (g == "block" || g == "book") && s.windows[i] < 2 {
					fmt.Printf("FAIL %s: the %d-page windows declined or did not cut (%d windows)\n", s.name, i+1, s.windows[i])
					bad++
				}
				if s.windows[i] > 0 {
					win[i]++
					cuts[i] += int(s.windows[i]) - 1
					if s.equal[i] {
						same[i]++
					} else {
						fmt.Printf("FAIL %s: the %d-page windows' PDF is not Render's\n", s.name, i+1)
						bad++
					}
				}
			}
			if s.routedEqual {
				routedOK++
			} else {
				fmt.Printf("FAIL %s: Render at eager-window-pages 0 is not the whole render\n", s.name)
				bad++
			}
		}
		fmt.Printf("  %-8s inputs %d, admitted %d, windowed %d / %d, cuts %d / %d, equal %d / %d, routed equal %d\n",
			g, n, adm, win[0], win[1], cuts[0], cuts[1], same[0], same[1], routedOK)
	}
	if bad > 0 {
		os.Exit(1)
	}
}

// THE GENERATIVE DIFFERENTIAL'S GO ARM (D1948): `bb eagerwin --fuzz`
// (kin/scripts/ewfuzz.py) writes seeded documents (kin/scripts/fuzzdoc.py)
// and lists them here. Each is loopOne's, admitted whatever the census says
// (the loop's own census declines what it refuses): the 1- and 2-page
// window loops and Render at eager-window-pages 0 against the whole render.
// One machine-read line an input: name, windows at 1 and 2 pages, the two
// loops' and the routed render's equality, the census's unit, skeleton and
// document reasons (why a loop declined), whether EW2's byte screen takes
// the bytes, whether the two flows paginate it alike (flowsOne, D1917: a
// window lays out on the named-page flow, so a document they do not is a
// window's difference in waiting), the error. ewfuzz.py judges
// (windowed and unequal, routed unequal, or an error is a failure); this
// arm prints no verdict of its own.
func fuzzMain(list [][3]string) {
	for _, f := range list {
		r := census(f[0], f[1], f[2])
		s := loopOne(f[0], f[1], f[2], true)
		fl := flowsOne(f[0], f[1], f[2])
		fmt.Printf("fuzz\t%s\t%d\t%d\t%v\t%v\t%v\t%d/%d/%d\t%v\t%v\t%s\n", s.name, s.windows[0], s.windows[1],
			s.equal[0], s.equal[1], s.routedEqual, r.unit, r.skel, r.doc, r.byteScreen, fl.err == "" && fl.equal,
			strings.ReplaceAll(s.err, "\n", " "))
	}
}

// THE TWO FLOWS' DIFFERENTIAL (D1917): `bb eagerwin --flows [filter]`. EW5's
// block windows lay out on the named-page flow (`pl-named`), a whole render
// of a document that declares no page on flow 0 (`pj-flow`); a window is
// the whole render only where the two flows paginate alike. Every input is
// rendered as it is and again with a user sheet that declares a page of no
// rules on the root -- `@page nome-flows {}` and `:root { page:
// nome-flows }` -- which changes no page's geometry or style (the page's
// rules are the unnamed ones), so for a document on flow 0 it changes only
// the flow. An author `page` on the root wins over the user one; a document
// already on the named-page flow (a page declared, a footnote, `:nth()`)
// renders twice on it. Any difference prints FAIL, but for the inputs
// named in kin/scripts/flows-known.txt with their reason: the named-page
// flow's known divergences that EW5 refuses (`eb-flow`, D1897; D1917's
// open ones D1926 closed); a listed input that comes out equal is printed, so the
// list is kept short.
var flowsSheet = "@page nome-flows {} :root { page: nome-flows }"

type flowsRow struct {
	name  string
	equal bool
	err   string
}

func flowsOne(name, path, root string) (out flowsRow) {
	out = flowsRow{name: name}
	defer func() {
		if r := recover(); r != nil {
			out.err = fmt.Sprint(r)
		}
	}()
	srcb, err := os.ReadFile(path)
	if err != nil {
		out.err = err.Error()
		return
	}
	src := string(srcb)
	engine := func(sheet string) *nomeapi.Engine {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = base
		cfg.Resolver("https", resolver(root))
		if sheet != "" {
			cfg.Sheet(sheet, 1)
		}
		e, err := nomeapi.New(cfg)
		if err != nil {
			panic(err)
		}
		return e
	}
	a, err := engine("").Render(src, sliceMedium)
	if err != nil {
		out.err = "render: " + err.Error()
		return
	}
	b, err := engine(flowsSheet).Render(src, sliceMedium)
	if err != nil {
		out.err = "named: " + err.Error()
		return
	}
	out.equal = bytes.Equal(a, b)
	return out
}

func flowsMain(list [][3]string, known map[string]string) {
	bad := 0
	counts := map[string][3]int{}
	for _, f := range list {
		s := flowsOne(f[0], f[1], f[2])
		g := group(f[0])
		c := counts[g]
		c[0]++
		why, isKnown := known[s.name]
		switch {
		case s.err != "":
			fmt.Printf("FAIL %s: %s\n", s.name, s.err)
			bad++
		case s.equal:
			c[1]++
			if isKnown {
				fmt.Printf("flows\t%s\tequal (listed as known: %s)\n", s.name, why)
			}
		case isKnown:
			c[2]++
			fmt.Printf("flows\t%s\tdiffers, known: %s\n", s.name, why)
		default:
			fmt.Printf("FAIL %s: the declared-page copy's PDF is not the document's\n", s.name)
			bad++
		}
		counts[g] = c
	}
	fmt.Println()
	fmt.Println("summary: inputs, equal, known differences")
	for _, g := range []string{"tracked", "small", "ledger", "book"} {
		c := counts[g]
		fmt.Printf("  %-9s inputs %d, equal %d, known %d\n", g, c[0], c[1], c[2])
	}
	if bad > 0 {
		os.Exit(1)
	}
}
