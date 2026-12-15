package main

// D1715 peak-heap harness: Engine.Render, heap profile at the observed peak,
// and the largest live heap seen in each phase between port.Mark calls.
import (
	"bytes"
	"fmt"
	"os"
	"runtime/metrics"
	"runtime/pprof"
	"sync"
	"syscall"
	"time"

	nomeapi "nome/nome"
	"nome/port"
)

func cpu() float64 {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}

func main() {
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	out, prefix := os.Args[2], os.Args[3]
	var mu sync.Mutex
	var peak uint64
	var peakProf bytes.Buffer
	phase := "start"
	phases := []string{"start"}
	pmax := map[string]uint64{}
	plast := map[string]uint64{}
	pprof_ := map[string][]byte{}
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	sample := func() uint64 {
		metrics.Read(s)
		v := s[0].Value.Uint64()
		if v > pmax[phase] {
			pmax[phase] = v
		}
		return v
	}
	port.MarkHook = func(m string) {
		mu.Lock()
		sample()
		phase = m
		phases = append(phases, m)
		sample()
		mu.Unlock()
	}
	done := make(chan bool)
	go func() {
		var last uint64
		for {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Millisecond):
			}
			mu.Lock()
			v := sample()
			if v > peak {
				peak = v
			}
			if v > last+last/20 {
				last = v
				peakProf.Reset()
				pprof.Lookup("heap").WriteTo(&peakProf, 0)
			}
			if v > plast[phase]+plast[phase]/20 {
				plast[phase] = v
				b := pprof.Lookup("heap")
				var buf bytes.Buffer
				b.WriteTo(&buf, 0)
				pprof_[phase] = buf.Bytes()
			}
			mu.Unlock()
		}
	}()
	cfg := nomeapi.NewConfig()
	cfg.Limit("nodes", 100000000)
	cfg.Limit("stage-ms", 2000000000)
	eng, err := nomeapi.New(cfg)
	if err != nil {
		panic(err)
	}
	t0 := cpu()
	pdf, err := eng.Render(string(src), nomeapi.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64})
	if err != nil {
		panic(err)
	}
	t1 := cpu()
	close(done)
	os.WriteFile(out, pdf, 0o644)
	mu.Lock()
	os.WriteFile(prefix+".peakheap.pprof", peakProf.Bytes(), 0o644)
	for k, b := range pprof_ {
		os.WriteFile(prefix+"."+k+".pprof", b, 0o644)
	}
	for _, p := range phases {
		fmt.Printf("phase %-12s max live %.1f MB\n", p, float64(pmax[p])/1048576)
	}
	mu.Unlock()
	fmt.Printf("{\"cpu\": %.3f, \"peak_heap_objects_mb\": %.1f}\n", t1-t0, float64(peak)/1048576)
}
