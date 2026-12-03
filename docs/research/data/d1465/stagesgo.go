// stagesgo <doc.html> <root> <reps> [cpu.pprof] -- D1465 per-stage timing
// (wall and process CPU) of the Go host, plus an optional pprof CPU profile
// over every rep. Research harness, not a gate.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"time"

	nomeapi "nome/nome"
	"nome/resources"
	"nome/wm"
)

func cpu() float64 {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)*1e-6
}

func main() {
	path, root := os.Args[1], os.Args[2]
	reps, _ := strconv.Atoi(os.Args[3])
	src, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	if len(os.Args) > 4 {
		f, _ := os.Create(os.Args[4])
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	base := "https://example.org/d/"
	for rep := 0; rep < reps; rep++ {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = base
		cfg.Resolver("https", func(u string) resources.Outcome {
			rel, ok := strings.CutPrefix(u, base)
			if !ok || rel == "" || strings.Contains(rel, "..") {
				return resources.Outcome{Kind: resources.Absent}
			}
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return resources.Outcome{Kind: resources.Absent}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: b}
		})
		w0, c0 := time.Now(), cpu()
		eng := nomeapi.New(cfg)
		d := eng.Expand(string(src))
		w1, c1 := time.Now(), cpu()
		d.Resolve(eng)
		w2, c2 := time.Now(), cpu()
		p := eng.Project(d, nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
			NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
		w3, c3 := time.Now(), cpu()
		pdf := eng.Emit(p, d)
		w4, c4 := time.Now(), cpu()
		fmt.Fprintf(os.Stderr, "rep %d pages %d bytes %d | wall expand %.3f resolve %.3f project %.3f emit %.3f total %.3f | cpu expand %.3f resolve %.3f project %.3f emit %.3f total %.3f\n",
			rep, p.Pages(), len(pdf),
			w1.Sub(w0).Seconds(), w2.Sub(w1).Seconds(), w3.Sub(w2).Seconds(), w4.Sub(w3).Seconds(), w4.Sub(w0).Seconds(),
			c1-c0, c2-c1, c3-c2, c4-c3, c4-c0)
		if rep == reps-1 && os.Getenv("STAGES_OUT") != "" {
			os.WriteFile(os.Getenv("STAGES_OUT"), pdf, 0o644)
		}
	}
}
