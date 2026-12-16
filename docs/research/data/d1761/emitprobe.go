package emitloop

// D1761 spike probe (throwaway): per page, the held forms' sizes.
import (
	"fmt"
	"os"
	"sync"
	"time"

	"nome/deflate"
	"nome/displaylist"
	"nome/inflate"
	"nome/pdfdl"
	"nome/port"
)

var probeMu sync.Mutex
var probeMarginCells = map[int32]int32{}
var probeSeenGlyph = map[int64]bool{}
var probeOut *os.File

func probeMargin(page int32, n int32) {
	probeMu.Lock()
	probeMarginCells[page] = n
	probeMu.Unlock()
}

func probeCopy(c *port.Cells) *port.Cells {
	o := port.NewCells()
	o.V = append([]int32(nil), c.V...)
	return o
}

func probeZ(src *port.Cells) (int, time.Duration) {
	o, d := probeZb(src)
	return len(o.V), d
}

func probeZb(src *port.Cells) (*port.Cells, time.Duration) {
	out, tmp, st, head, prev, best, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	t0 := time.Now()
	deflate.DzZlib(src, out, tmp, st, head, prev, best, toks)
	return out, time.Since(t0)
}

func probeLower(tape *port.Cells, height int32, imgrows *port.Cells, bgbase int32, pg int32, patterns *port.Cells, gforms *port.Cells, gbytes *port.Cells, left int32, kseen *port.Cells, tags *port.Cells, xform *port.Cells, pics *port.Cells) (*port.Cells, time.Duration) {
	ops := port.NewCells()
	t0 := time.Now()
	pdfdl.PdColourOps(tape, height, imgrows, bgbase, pg, probeCopy(patterns), ops, probeCopy(gforms), probeCopy(gbytes), left, kseen, probeCopy(tags), probeCopy(xform), probeCopy(pics))
	return ops, time.Since(t0)
}

func probeEq(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// probePage: called after the real PdColourOps of page pg (ops = its operators).
func probePage(tape *port.Cells, ops *port.Cells, height int32, imgrows *port.Cells, bgbase int32, pg int32, patterns *port.Cells, gforms *port.Cells, gbytes *port.Cells, left int32, kseen *port.Cells, tags *port.Cells, xform *port.Cells, pics *port.Cells) {
	if os.Getenv("D1761_PROBE") == "" {
		return
	}
	if probeOut == nil {
		f, err := os.Create(os.Getenv("D1761_PROBE"))
		if err != nil {
			panic(err)
		}
		probeOut = f
	}
	probeMu.Lock()
	m, ok := probeMarginCells[pg]
	probeMu.Unlock()
	if !ok {
		m = -1
	}
	n := int32(len(tape.V))
	body := port.NewCells()
	marg := port.NewCells()
	if m >= 0 {
		body.V = append([]int32(nil), tape.V[:n-m]...)
		marg.V = append([]int32(nil), tape.V[n-m:]...)
	}
	bops, tb := probeLower(body, height, imgrows, bgbase, pg, patterns, gforms, gbytes, left, kseen, tags, xform, pics)
	mops, _ := probeLower(marg, height, imgrows, bgbase, pg, patterns, gforms, gbytes, left, kseen, tags, xform, pics)
	prefix := len(bops.V) <= len(ops.V) && probeEq(ops.V[:len(bops.V)], bops.V)
	concat := prefix && probeEq(ops.V[len(bops.V):], mops.V)
	shift := port.NewCells()
	pdfdl.PdShift(shift, left)
	whole := port.NewCells()
	whole.V = append(append(append([]int32(nil), shift.V...), ops.V...))
	zf, tz := probeZb(whole)
	zfull := len(zf.V)
	wb := port.NewCells()
	wb.V = append(append([]int32(nil), shift.V...), bops.V...)
	zbody, _ := probeZ(wb)
	t1 := time.Now()
	held := deflate.D1761Hold(wb)
	thold := time.Since(t1)
	t2 := time.Now()
	zz := deflate.D1761Finish(held, wb, mops)
	tfin := time.Since(t2)
	same := probeEq(zz.V, zf.V)
	t3 := time.Now()
	io, ist := port.NewCells(), port.NewCells()
	inflate.IzZlib(zf, io, ist, port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells())
	tinf := time.Since(t3)
	if !probeEq(io.V, whole.V) {
		panic("d1761: inflate differs")
	}
	// new body glyphs (first seen in a body, document order of bodies)
	newg := 0
	distinct := map[int64]bool{}
	at := int32(0)
	for at < int32(len(body.V)) {
		op := displaylist.DlOp(body, at)
		if op == displaylist.DlGlyphs() || op == 29 {
			gf := displaylist.DlGlyphFont(body, at)
			ng := displaylist.DlGlyphCount(body, at)
			for g := int32(0); g < ng; g++ {
				k := int64(gf)<<32 | int64(uint32(displaylist.DlGlyphId(body, at, g)))
				distinct[k] = true
				if !probeSeenGlyph[k] {
					probeSeenGlyph[k] = true
					newg++
				}
			}
		}
		at = displaylist.DlNext(body, at)
	}
	fmt.Fprintf(probeOut, "P %d tape=%d margin=%d shift=%d ops=%d bops=%d mops=%d prefix=%v concat=%v zfull=%d zbody=%d newglyphs=%d pageglyphs=%d tlower_us=%d tz_us=%d held=%d cut_tail=%d heldsame=%v thold_us=%d tfin_us=%d tinf_us=%d\n",
		pg, n, m, len(shift.V), len(ops.V), len(bops.V), len(mops.V), prefix, concat, zfull, zbody, newg, len(distinct), tb.Microseconds(), tz.Microseconds(), held.Bytes(), held.N-held.C, same, thold.Microseconds(), tfin.Microseconds(), tinf.Microseconds())
}
