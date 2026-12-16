package nome

// D1761 spike probe (throwaway): the arenas emission reads, at its entry.
import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"

	"nome/port"
)

func probeArenas(at string, p *Projection, d *Document, paint *paintInputs) {
	if os.Getenv("D1761_PROBE") == "" {
		return
	}
	f, err := os.OpenFile(os.Getenv("D1761_PROBE")+".arenas", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	n := func(c *port.Cells) int {
		if c == nil {
			return -1
		}
		return len(c.V)
	}
	if hp, err := os.Create(os.Getenv("D1761_PROBE") + "." + at + ".heap"); err == nil {
		pprof.Lookup("heap").WriteTo(hp, 0)
		hp.Close()
	}
	fmt.Fprintf(f, "A %s pages=%d boxes=%d heap_live=%d\n", at, p.pages, p.boxes, ms.HeapAlloc)
	for _, kv := range []struct {
		k string
		c *port.Cells
	}{{"frags", p.frags}, {"placed", p.placed}, {"windows", p.windows}, {"texts", p.texts}, {"runs", p.runs},
		{"uni", p.uni}, {"geo", p.geo}, {"state", p.state}, {"svg", p.svg},
		{"d.boxes", d.boxes}, {"d.boxKids", d.boxKids}, {"d.Nodes", d.Nodes}, {"d.Attrs", d.Attrs}, {"d.Text", d.Text},
		{"d.style", d.style}, {"d.disp", d.disp}, {"d.linkRows", d.linkRows}} {
		fmt.Fprintf(f, "C %s %s %d\n", at, kv.k, n(kv.c))
	}
	if paint != nil {
		for _, kv := range []struct {
			k string
			c *port.Cells
		}{{"steps", paint.steps}, {"colours", paint.colours}, {"borders", paint.borders}, {"radii", paint.radii},
			{"images", paint.images}, {"lattice", paint.lattice}, {"index", paint.index}, {"tags", paint.tags}} {
			fmt.Fprintf(f, "C %s paint.%s %d\n", at, kv.k, n(kv.c))
		}
	}
}
