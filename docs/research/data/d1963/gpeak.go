// Go peak-heap probe (D1876 scratch): RenderTo into a buffered file with
// GOGC=20 (unless set), sampling live heap objects every 5 ms (D1833's method).
package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"time"

	nome "nome/nome"
)

func main() {
	if _, ok := os.LookupEnv("GOGC"); !ok {
		debug.SetGCPercent(20)
	}
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var mu sync.Mutex
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	var high uint64
	done := make(chan bool)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
				mu.Lock()
				metrics.Read(s)
				high = max(high, s[0].Value.Uint64())
				mu.Unlock()
			}
		}
	}()
	out, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	w := bufio.NewWriterSize(io.MultiWriter(out, h), 1<<20)
	e, err := nome.New(nome.NewConfig())
	if err != nil {
		panic(err)
	}
	nome.ObserveDecline(func(r, d int32) { fmt.Fprintf(os.Stderr, "decline=%d detail=%d\n", r, d) })
	err = e.RenderTo(w, string(src), nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64})
	w.Flush()
	out.Close()
	close(done)
	mu.Lock()
	fmt.Fprintf(os.Stderr, "err=%v sha256=%x peak_heap_MiB=%.1f\n", err, h.Sum(nil)[:8], float64(high)/1048576)
	mu.Unlock()
}
