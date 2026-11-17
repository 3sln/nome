package nome

import (
	"os"
	"strconv"
	"sync"
)

// A HEAP FLOOR FOR THE GO COLLECTOR, which is the one GC setting this SDK
// makes, and why (D1289).
//
// Go collects when the heap reaches twice what survived the last cycle
// (GOGC=100), with a 4 MiB minimum. A small document keeps ~3 MB live and
// allocates ~14 MB of arenas it drops at the end, so a batch of 200 invoices
// ran ~560 collections, and the sweeping and scavenging around them (the
// runtime handing pages back to the OS and faulting them in again) was ~25%
// of its CPU. A larger GOGC helps small documents and costs a book: it
// multiplies a 300 MB live heap too (book/48 RSS 0.6 -> 1.1 GB at 400, no
// CPU gain). What small documents need is a FLOOR, and Go has no knob for one,
// so the SDK holds the classic one: a never-touched, pointer-free allocation
// the collector counts as live. Its pages are mapped but never written, so it
// is address space, not resident memory; the heap goal becomes about
// 2 x (floor + live), so the WORKING heap may grow toward ~70 MB on small
// documents (RSS ~40 -> ~70 MB on 200 invoices) and +32 MB on a book.
//
// DEFAULT 32 MiB, installed once by the first `New`. `NOME_GO_HEAP_FLOOR_MB`
// sets it (0 turns it off). An embedder that already tunes its collector --
// `GOGC` or `GOMEMLIMIT` in the environment -- gets no floor unless it also
// sets `NOME_GO_HEAP_FLOOR_MB`, so this never overrides a process's own GC
// policy. Output bytes do not depend on it: it moves when the collector runs.
const defaultHeapFloorMB = 32

var (
	heapFloorOnce sync.Once
	heapFloor     []byte
)

func installHeapFloor() {
	heapFloorOnce.Do(func() {
		mb := defaultHeapFloorMB
		v, set := os.LookupEnv("NOME_GO_HEAP_FLOOR_MB")
		if set {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return
			}
			mb = n
		} else {
			if _, ok := os.LookupEnv("GOGC"); ok {
				return
			}
			if _, ok := os.LookupEnv("GOMEMLIMIT"); ok {
				return
			}
		}
		if mb > 0 {
			heapFloor = make([]byte, mb<<20)
		}
	})
}
