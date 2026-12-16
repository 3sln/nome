// The engine gate builds this program with counters in its private Go sources.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"nome/nome"
	"nome/port"
)

func measureFootnoteWork(pages, padding int, stopAt uint64) (uint64, uint64, error) {
	var html strings.Builder
	html.WriteString("<style>@page{size:200px 300px;margin:0}p{margin:0;break-before:page}i{transform:none}.fn{float:footnote;footnote-display:inline}</style>")
	html.WriteString("<div style='display:none'>")
	for i := 0; i < padding; i++ {
		html.WriteString("<i></i>")
	}
	html.WriteString("</div>")
	for i := 0; i < pages; i++ {
		html.WriteString("<p>Page <span class=fn>Note <b>body</b></span></p>")
	}
	engine, err := nome.New(nome.NewConfig())
	if err != nil {
		return 0, 0, err
	}
	document, err := engine.Expand(html.String())
	if err != nil {
		return 0, 0, err
	}
	if _, err := document.Resolve(engine); err != nil {
		return 0, 0, err
	}
	port.FootnoteWorkReset(stopAt)
	projection, err := engine.Project(document, nome.Medium{Inline: 200 * 64, FirstRoom: 300 * 64, NextRoom: 300 * 64})
	if err != nil {
		return 0, 0, err
	}
	if projection.Pages() != int32(pages) {
		return 0, 0, fmt.Errorf("projected %d pages, want %d", projection.Pages(), pages)
	}
	pdf, err := engine.Emit(projection, document)
	if err != nil {
		return 0, 0, err
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return 0, 0, fmt.Errorf("render produced no PDF")
	}
	total, calls := port.FootnoteWorkResult()
	if calls < uint64(pages) || total == 0 {
		return 0, 0, fmt.Errorf("counted %d operations across %d calls for %d pages", total, calls, pages)
	}
	return total, calls, nil
}

func main() {
	small, smallCalls, err := measureFootnoteWork(4, 100, 0)
	if err != nil {
		fmt.Println("  FAIL D1780 footnote-area work:", err)
		os.Exit(1)
	}
	const bound = 9
	// Keep the heavy refill mutant bounded. Crossing this cutoff already
	// demonstrates at least twice the permitted work.
	fmt.Printf("     D1780 reference: %d operations, bound %dx\n", small, bound)
	large, largeCalls, err := measureFootnoteWork(16, 460000, 2*bound*small)
	if err != nil {
		fmt.Println("  FAIL D1780 footnote-area work:", err)
		os.Exit(1)
	}
	ratio := float64(large) / float64(small)
	if large > bound*small {
		fmt.Printf("  FAIL D1780 footnote-area work: %.2fx (bound %dx, %d/%d operations, %d/%d calls)\n", ratio, bound, small, large, smallCalls, largeCalls)
		os.Exit(1)
	}
	fmt.Printf("  ok   D1780 footnote-area work: %.2fx (bound %dx, %d/%d operations, %d/%d calls)\n", ratio, bound, small, large, smallCalls, largeCalls)
}
