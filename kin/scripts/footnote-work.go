// The engine gate builds this program with counters in its private Go sources.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"nome/cascadeloop"
	"nome/footpara"
	"nome/layoutfill"
	"nome/limits"
	"nome/nome"
	"nome/port"
	"nome/tablegrid"
	"nome/textpass"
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

// One repeated style, one extra inline box per i, and one note. The
// cascade scratch should plateau, and the area's lengths need an index
// per added node. Derive the dense box cost from the rendered model.
func arenaPeaks(n int) ([3]int, error) {
	cascadeloop.CascadePeak, footpara.LengthPeak, layoutfill.ModelPeak = 0, 0, 0
	engine, err := nome.New(nome.NewConfig())
	if err != nil {
		return [3]int{}, err
	}
	html := "<style>.fn{float:footnote;footnote-display:inline}i{color:red;padding:0;margin:0}</style><p>Text<span class=fn>Note</span></p>" + strings.Repeat("<i></i>", n)
	doc, err := engine.Expand(html)
	if err != nil {
		return [3]int{}, err
	}
	if _, err = doc.Resolve(engine); err != nil {
		return [3]int{}, err
	}
	_, err = engine.Project(doc, nome.Medium{Inline: 800 * 64, FirstRoom: 600 * 64, NextRoom: 600 * 64})
	return [3]int{cascadeloop.CascadePeak, footpara.LengthPeak, layoutfill.ModelPeak}, err
}

func tableCells(n int) (int, error) {
	tablegrid.Added = 0
	engine, err := nome.New(nome.NewConfig())
	if err != nil {
		return 0, err
	}
	html := "<table>" + strings.Repeat("<tr><td></td><td></td><td></td></tr>", n) + "</table>"
	doc, err := engine.Expand(html)
	if err != nil {
		return 0, err
	}
	if _, err = doc.Resolve(engine); err != nil {
		return 0, err
	}
	_, err = engine.Project(doc, nome.Medium{Inline: 800 * 64, FirstRoom: 600 * 64, NextRoom: 600 * 64})
	return tablegrid.Added, err
}

func checkArenas() error {
	few, err := tableCells(64)
	if err != nil {
		return err
	}
	many, err := tableCells(512)
	if err != nil {
		return err
	}
	// One row pointer, four objects per added row. Discount the tag,
	// grid, coordinates, spans, group, alignment, hide and two width fields
	// needed by the parts themselves. Allow six more cells per object.
	const rows = 512 - 64
	extra := many - few - rows*(1+4*11)
	fmt.Printf("     D1795 table records: %d -> %d, %.2f extra cells/object\n", few, many, float64(extra)/(4*rows))
	if few <= 0 || many <= few || extra > 6*4*rows {
		return fmt.Errorf("table record growth")
	}

	const n = 2048
	small, err := arenaPeaks(n)
	if err != nil {
		return err
	}
	large, err := arenaPeaks(8 * n)
	if err != nil {
		return err
	}
	for i, v := range small {
		if v <= 0 || large[i] < v {
			return fmt.Errorf("missing arena samples %v %v", small, large)
		}
	}
	grant := int64(limits.LkEffective(limits.LkNodes(), 100000000))
	used := int64(large[2]-small[2]) * grant
	available := int64(limits.LkArenaCeiling()) * 7 * n
	fmt.Printf("     D1795 cascade, area lengths, model: %v -> %v, grant %d\n", small, large, grant)
	bad := false
	if large[0] > 3*small[0] {
		fmt.Println("  FAIL D1795 cascade scratch grew over 3x")
		bad = true
	}
	if large[1]-small[1] > 16*7*n {
		fmt.Println("  FAIL D1795 area lengths grew over 16 cells per node")
		bad = true
	}
	// Even one more box beyond the effective grant must exhaust the
	// measured dense stride. An optional tail cannot lower this grant.
	// D1854: the model's row (24) is no longer the widest per-node arena,
	// the text cache's 26 is, so the grant is tight against the wider of
	// the measured model slope and that stride -- and a model that grows
	// past it still fails the first half.
	wide := int64(large[2] - small[2])
	if cache := int64(textpass.TcStride()) * 7 * n; cache > wide {
		wide = cache
	}
	if used > available || grant*wide+wide <= available {
		fmt.Println("  FAIL D1795 node grant does not fit the measured model slope tightly")
		bad = true
	}
	if bad {
		return fmt.Errorf("arena scaling")
	}
	fmt.Println("  ok   D1795 cascade scratch, shared lengths and node grant")
	return nil
}

func main() {
	if err := checkArenas(); err != nil {
		fmt.Println("  FAIL D1795", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "D1795" {
		return
	}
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
