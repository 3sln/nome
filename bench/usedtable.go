// bb bench table: the actual computed-text fill at the configured NODES bound.
// No parser/layout memory is included: this measures the table and its style
// sharing/index arenas over a wide tree with only initial computed values.
package main

import (
	"fmt"
	"nome/dom"
	"nome/limits"
	"nome/port"
	"nome/substitute"
	"nome/usedtext"
	"runtime"
	"time"
)

func main() {
	n := port.LimitOf(limits.LkNodes())
	nodes := port.NewCells()
	nodes.V = make([]int32, int(n)*int(dom.NodeStride()))
	for i := range nodes.V {
		nodes.V[i] = -1
	}
	for el := int32(0); el < n; el++ {
		dom.NodePut(nodes, el, dom.NfKind(), dom.NkElement())
		if el > 0 {
			dom.NodePut(nodes, el, dom.NfParent(), 0)
			if el > 1 {
				dom.NodePut(nodes, el, dom.NfPrev(), el-1)
			}
			if el+1 < n {
				dom.NodePut(nodes, el, dom.NfNext(), el+1)
			}
		}
	}
	if n > 1 {
		dom.NodePut(nodes, 0, dom.NfFirst(), 1)
		dom.NodePut(nodes, 0, dom.NfLast(), n-1)
	}
	style, index, cnames, ctext := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	cdt, cdx, cdb := port.NewBytes(), port.NewCells(), port.NewCells()
	table, rows, seen := port.NewBytes(), port.NewCells(), port.NewCells()
	byel, share, classes, buckets := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	live := []any{nodes, style, index, cnames, ctext, cdt, cdx, cdb, table, rows, seen, byel, share, classes, buckets}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	resolved := substitute.SuFill(style, index, nodes, cnames, ctext, cdt, cdx, cdb, table, rows, seen, byel, share, classes, buckets)
	elapsed := time.Since(start)
	want := int64(n) * int64(usedtext.UtSlotCount()) * int64(usedtext.UtStride())
	if int64(port.CellsLen(rows)) != want {
		panic(fmt.Sprintf("table cells: got %d want %d", port.CellsLen(rows), want))
	}
	last := port.CellsLen(rows) - 1
	if port.CellsAt(rows, last) != n-1 {
		panic("last node's writer was not filled")
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	fmt.Printf("NODES=%d slots=%d stride=%d resolved=%d elapsed=%s\n", n, usedtext.UtSlotCount(), usedtext.UtStride(), resolved, elapsed)
	fmt.Printf("row cells=%d raw bytes=%d capacity bytes=%d interned text bytes=%d\n", want, want*4, int64(cap(rows.V))*4, len(table.V))
	fmt.Printf("live heap before=%d after=%d delta=%d total allocated delta=%d\n", before.HeapAlloc, after.HeapAlloc, int64(after.HeapAlloc)-int64(before.HeapAlloc), after.TotalAlloc-before.TotalAlloc)
	runtime.KeepAlive(live)
}
