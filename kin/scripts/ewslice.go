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
	feats := port.NewCells()
	n := int32(0)
	for _, el := range d.Elements() {
		if el >= n {
			n = el + 1
		}
	}
	for i := int32(0); i < n; i++ {
		port.CellsPush(feats, 0)
	}
	for _, el := range d.Elements() {
		port.CellsSet(feats, el, bits(e, d, el))
	}
	tree, ids, sums, units, skel := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	eagerwin.EwTreeIds(d.Nodes, disp, feats, d.DocumentElement(), tree, ids)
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
