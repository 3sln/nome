package main

// D1855 harness (scratch): the Go driver's live heap objects sampled every
// 5 ms (runtime/metrics, garbage included, as D1789's sampler), the peak on
// stderr at exit. GOGC is the caller's (GOGC=20).
import (
	"fmt"
	"os"
	"runtime/metrics"
	"sync/atomic"
	"time"
)

var heapPeak atomic.Uint64

func sampleHeap() {
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	for {
		metrics.Read(s)
		v := s[0].Value.Uint64()
		for {
			p := heapPeak.Load()
			if v <= p || heapPeak.CompareAndSwap(p, v) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func main() {
	go sampleHeap()
	realMain()
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	if v := s[0].Value.Uint64(); v > heapPeak.Load() {
		heapPeak.Store(v)
	}
	fmt.Fprintf(os.Stderr, "peak_heap_mb %.1f\n", float64(heapPeak.Load())/1048576.0)
}
