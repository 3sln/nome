// `bb bench-doc` -- WHERE DOES A BOOK'S TIME GO? (track CP's S0, SPEC §10)
//
// The Go arm of the stage benchmark: one named document (`benchbook.py`'s
// book, generated, deterministic), run through the public API stage by stage
// -- `Expand`, `Resolve`, `Project`, `Emit` -- best of N wall-clock each, and
// under a CPU profile whose CUMULATIVE samples attribute the time INSIDE the
// stages: the cascade (`cascadeAs`: its collect, its winners, its pseudo
// passes), the layout facts, the text pass, the computed-text table.
//
// THE PROFILE IS READ BY `bench-doc`, not here: `go tool pprof -top -cum` is
// the attribution, and a hand-rolled timer inside the host would be a fifth
// copy of something the four hosts would then have to keep in step.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"time"

	nomeapi "nome/nome"
	"nome/resources"
	"nome/wm"
)

func main() {
	if len(os.Args) < 5 {
		fmt.Fprintln(os.Stderr, "benchdoc <doc.html> <root> <runs> <cpuprofile|->")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	root := os.Args[2]
	runs, _ := strconv.Atoi(os.Args[3])
	base := "https://example.org/d/"
	if os.Args[4] != "-" {
		f, err := os.Create(os.Args[4])
		if err != nil {
			panic(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	best := map[string]time.Duration{}
	order := []string{"expand", "resolve", "project", "emit", "total"}
	pdfLen := 0
	for r := 0; r < runs; r++ {
		runtime.GC()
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
		eng := mustNome(nomeapi.New(cfg))
		t0 := time.Now()
		d := mustNome(eng.Expand(string(src)))
		t1 := time.Now()
		mustNome(d.Resolve(eng))
		t2 := time.Now()
		p := mustNome(eng.Project(d, nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
			NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
		t3 := time.Now()
		pdf := mustNome(eng.Emit(p, d))
		t4 := time.Now()
		pdfLen = len(pdf)
		for k, v := range map[string]time.Duration{"expand": t1.Sub(t0),
			"resolve": t2.Sub(t1), "project": t3.Sub(t2), "emit": t4.Sub(t3),
			"total": t4.Sub(t0)} {
			if b, ok := best[k]; !ok || v < b {
				best[k] = v
			}
		}
	}
	fmt.Printf("go  elements %d  pdf %d bytes  best of %d\n",
		len(mustNome(mustNome(nomeapi.New(nomeapi.NewConfig())).Expand(string(src))).Elements()), pdfLen, runs)
	for _, k := range order {
		fmt.Printf("  %-8s %9.1f ms\n", k, float64(best[k].Microseconds())/1000)
	}
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
