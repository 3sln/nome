// bgstream.go -- `bb bg-stream`'s Go arm (BG1d, D1645). Built by
// kin/scripts/bg-stream in a tree whose `rn-bg-oracle` answers 1, so every
// render checks each page form of the passes after the projection loop
// (BG1b) and the windowed margin boxes (BG1c) against their whole-document
// forms and panics on a difference.
//
// For each input it renders twice: to a writer (the streaming path: the
// file handed over as it is made) and to bytes. It answers, one line an
// input:
//
//	<name> <bytes> <fnv64 of the file> <writes> <pages> <ttfb-cpu-s> <cpu-s> <live-peak-MB>
//
// and fails when the two files differ, when a document past one emission
// window (64 pages) reaches the writer in one piece, or when a render is
// refused. The PDF itself goes to <out>/<name>.pdf for the four-host
// comparison the script makes.
package main

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	nomeapi "nome/nome"
)

func cpu() float64 {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}

type recorder struct {
	buf    bytes.Buffer
	c0     float64
	first  float64
	writes int
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.writes == 0 && len(b) > 0 {
		w.first = cpu() - w.c0
	}
	w.writes++
	return w.buf.Write(b)
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: bgstream <out-dir> <input.html>...")
		os.Exit(2)
	}
	outDir := os.Args[1]
	var peak atomic.Uint64
	go func() {
		s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		for {
			time.Sleep(20 * time.Millisecond)
			metrics.Read(s)
			if v := s[0].Value.Uint64(); v > peak.Load() {
				peak.Store(v)
			}
		}
	}()
	fails := 0
	for _, in := range os.Args[2:] {
		name := strings.TrimSuffix(filepath.Base(in), ".html")
		src, err := os.ReadFile(in)
		if err != nil {
			fmt.Printf("  FAIL %s: %v\n", name, err)
			fails++
			continue
		}
		cfg := nomeapi.NewConfig()
		cfg.Limit("nodes", 100000000)
		cfg.Limit("stage-ms", 2000000000)
		eng, err := nomeapi.New(cfg)
		if err != nil {
			fmt.Printf("  FAIL %s: %v\n", name, err)
			fails++
			continue
		}
		medium := nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800}
		runtime.GC()
		peak.Store(0)
		w := &recorder{c0: cpu()}
		if err := eng.RenderTo(w, string(src), medium); err != nil {
			fmt.Printf("  FAIL %s: the streaming render was refused: %v\n", name, err)
			fails++
			continue
		}
		total := cpu() - w.c0
		live := float64(peak.Load()) / 1048576
		held, err := eng.Render(string(src), medium)
		if err != nil {
			fmt.Printf("  FAIL %s: the bytes render was refused: %v\n", name, err)
			fails++
			continue
		}
		file := w.buf.Bytes()
		pages := bytes.Count(file, []byte("/Type /Page\n")) + bytes.Count(file, []byte("/Type /Page/")) +
			bytes.Count(file, []byte("/Type /Page ")) + bytes.Count(file, []byte("/Type /Page>"))
		h := fnv.New64a()
		h.Write(file)
		fmt.Printf("%s %d %016x %d %d %.3f %.3f %.1f\n", name, len(file), h.Sum64(), w.writes, pages, w.first, total, live)
		if !bytes.Equal(file, held) {
			fmt.Printf("  FAIL %s: the streamed file (%d bytes) is not the held one (%d bytes)\n", name, len(file), len(held))
			fails++
		}
		if pages > 64 && w.writes < 2 {
			fmt.Printf("  FAIL %s: %d pages reached the writer in one piece\n", name, pages)
			fails++
		}
		if err := os.WriteFile(filepath.Join(outDir, name+".pdf"), file, 0o644); err != nil {
			fmt.Printf("  FAIL %s: %v\n", name, err)
			fails++
		}
	}
	if fails > 0 {
		os.Exit(1)
	}
}
