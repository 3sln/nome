// svglogos <HTML> <resource-root> <count> <cold|warm>.
// A cold job makes a new engine. A warm batch shares one engine; both resolve
// each document independently and read the same local encoded resource bytes.
package main

import (
	"crypto/sha256"
	"fmt"
	nome "nome/nome"
	"nome/resources"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 5 {
		panic("svglogos HTML root count cold|warm")
	}
	html, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	count, err := strconv.Atoi(os.Args[3])
	if err != nil || count < 1 {
		panic("positive count required")
	}
	if os.Args[4] != "cold" && os.Args[4] != "warm" {
		panic("cold|warm required")
	}
	root := os.Args[2]
	cfg := nome.NewConfig()
	cfg.BaseURL = "https://svg-bench.invalid/"
	cfg.Resolver("https", func(u string) resources.Outcome {
		rel, ok := strings.CutPrefix(u, cfg.BaseURL)
		if !ok || strings.Contains(rel, "..") {
			return resources.Outcome{Kind: resources.Absent}
		}
		b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if e != nil {
			return resources.Outcome{Kind: resources.Absent}
		}
		return resources.Outcome{Kind: resources.Found, Bytes: b}
	})
	engine := mustNome(nome.New(cfg))
	total := 0
	var first [32]byte
	for i := 0; i < count; i++ {
		if os.Args[4] == "cold" {
			engine = mustNome(nome.New(cfg))
		}
		pdf := mustNome(engine.Render(string(html), nome.Medium{Inline: 640 * 64, FirstRoom: 480 * 64, NextRoom: 480 * 64}))
		digest := sha256.Sum256(pdf)
		if i == 0 {
			first = digest
		} else if digest != first {
			panic("document/cache order changed PDF")
		}
		total += len(pdf)
	}
	fmt.Printf("%s jobs=%d bytes=%d sha256=%x\n", os.Args[4], count, total, first)
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
