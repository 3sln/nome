// smalldocsgo <dir> <root> <n> -- the Go arm of the "many small documents"
// workload (`docs/research/path-to-10x.md`): ONE PROCESS, N DISTINCT SMALL
// DOCUMENTS (`smalldoc.py`'s invoices/letters, `<dir>/doc0.html`..
// `doc{n-1}.html`), each rendered exactly once through the public API, back
// to back. Research harness, not a gate -- the shell wrapper times the whole
// process with `/usr/bin/time -l`, the same instrument `chromebench` uses on
// Chrome, so the two sides of the comparison are read off the same tool.
package main

import (
	"fmt"
	"os"
	"runtime/pprof"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	nomeapi "nome/nome"
	"nome/resources"
	"nome/wm"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "smalldocsgo <dir> <root> <n>")
		os.Exit(2)
	}
	dir := os.Args[1]
	root := os.Args[2]
	n, _ := strconv.Atoi(os.Args[3])
	base := "https://example.org/d/"
	var totalPages, totalBytes int64
	reps := 1
	if r := os.Getenv("REPS"); r != "" { reps, _ = strconv.Atoi(r) }
	if pf := os.Getenv("PPROF"); pf != "" {
		f, _ := os.Create(pf)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	t0 := time.Now()
	for rep := 0; rep < reps; rep++ {
	for i := 0; i < n; i++ {
		path := filepath.Join(dir, fmt.Sprintf("doc%d.html", i))
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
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
		d := mustNome(eng.Expand(string(src)))
		mustNome(d.Resolve(eng))
		p := mustNome(eng.Project(d, nomeapi.Medium{Inline: 40800, FirstRoom: 52800,
			NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
		pdf := mustNome(eng.Emit(p, d))
		totalPages += int64(p.Pages())
		totalBytes += int64(len(pdf))
	}
	}
	elapsed := time.Since(t0).Seconds()
	fmt.Fprintf(os.Stderr,
		"go-oneprocess docs %d pages %d bytes %d wall-s %.4f docs/wall-s %.1f pages/wall-s %.1f\n",
		n, totalPages, totalBytes, elapsed, float64(n)/elapsed, float64(totalPages)/elapsed)
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
