package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"nome/deflate"
	"nome/inflate"
	"nome/port"
)

func nc() *port.Cells { return port.NewCells() }

func cells(b []byte) *port.Cells {
	c := nc()
	for _, v := range b {
		port.CellsPush(c, int32(v))
	}
	return c
}
func bin(c *port.Cells) []byte {
	b := make([]byte, len(c.V))
	for i, v := range c.V {
		b[i] = byte(v)
	}
	return b
}

func check() {
	src := nc()
	bad := 0
	cnt := 0
	for kind := int32(0); kind < 8; kind++ {
		for _, n := range []int32{0, 1, 5, 261, 600, 70000, 150000, 200000} {
			deflate.DzHeldFill(src, kind, n, 11+kind)
			splits := []int32{0, 1, 259, 260, 261, 262, n / 2, n - 262, n - 261, n - 260, n - 1, n}
			for b := int32(1); b < 4; b++ {
				e := b * 65535
				for _, d := range []int32{-1, 0, 1, 258, 259, 260, 261, 262, 32768, 33029, 65274, 65275} {
					splits = append(splits, e+d)
				}
			}
			for _, s := range splits {
			for pol := int32(0); pol < 2; pol++ {
				if s < 0 || s > n {
					continue
				}
				cnt++
				r := func() (r int32) {
					defer func() {
						if x := recover(); x != nil {
							r = 9
						}
					}()
					return deflate.DzHeldCheck(src, s, nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), pol)
				}()
				if r != 0 {
					bad++
					if bad < 20 {
						fmt.Println("BAD kind", kind, "n", n, "split", s, "pol", pol, "r", r)
					}
				}
			}
			}
		}
	}
	fmt.Println("checks", cnt, "bad", bad)
}

// the held prefix as an inflatable raw deflate stream: the finished blocks,
// then the open block's bits closed as a final fixed block.
func prefixStream(held *port.Cells) *port.Cells {
	h := held.V
	nd, nb := h[10], h[11]
	base := int32(15)
	out := nc()
	out.V = append(out.V, h[base:base+nd]...)
	st := nc()
	port.CellsPush(st, h[3])
	port.CellsPush(st, h[4])
	deflate.DzBits(out, st, 1, 1)
	deflate.DzBits(out, st, 1, 2)
	for i := int32(0); i < nb; i++ {
		deflate.DzBits(out, st, h[base+nd+i], 8)
	}
	deflate.DzBits(out, st, h[5], h[6])
	deflate.DzBits(out, st, 0, 7)
	deflate.DzFlush(out, st)
	return out
}

func median(d []float64) float64 {
	sort.Float64s(d)
	return d[len(d)/2]
}

func pages(dir string, marginFrac float64, reps int) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.bin"))
	var tZ, tH, tF, tI, tU, tF1 []float64
	var held1 int64
	var heldAll, heldNoWin, rawWin, zsz, nbody int64
	np := 0
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if len(raw) < 1000 {
			continue
		}
		np++
		cut := len(raw) - int(float64(len(raw))*marginFrac)
		body, suf := cells(raw[:cut]), cells(raw[cut:])
		whole := cells(raw)
		held, tmp, bits, st, head, prev, best, toks, res := nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc(), nc()
		out, win, ztmp := nc(), nc(), nc()
		ref := nc()
		var bz, bh, bf, bi, bu, bf1 time.Duration = 1 << 62, 1 << 62, 1 << 62, 1 << 62, 1 << 62, 1 << 62
		tab, held1c, out1, uo := nc(), nc(), nc(), nc()
		for r := 0; r < reps; r++ {
			t0 := time.Now()
			deflate.DzZlib(whole, ref, ztmp, st, head, prev, best, toks)
			t1 := time.Now()
			deflate.DzHold(body, held, tmp, bits, st, head, prev, best, toks, res, 0)
			t2 := time.Now()
			if deflate.DzFinish(held, suf, out, win, st, head, prev, best, toks, res, tab) != 0 {
				panic("refused")
			}
			t3 := time.Now()
			deflate.DzHold(body, held1c, tmp, bits, st, head, prev, best, toks, res, 1)
			u0 := time.Now()
			if deflate.DzUnhold(held1c, uo, tab) != 0 || !bytes.Equal(bin(uo), raw[:held1c.V[2]]) {
				panic("unhold mismatch")
			}
			u1 := time.Now()
			if deflate.DzFinish(held1c, suf, out1, win, st, head, prev, best, toks, res, tab) != 0 {
				panic("refused1")
			}
			u2 := time.Now()
			if u1.Sub(u0) < bu {
				bu = u1.Sub(u0)
			}
			if u2.Sub(u1) < bf1 {
				bf1 = u2.Sub(u1)
			}
			ps := prefixStream(held)
			ist, a, b, c, d, e, iout := nc(), nc(), nc(), nc(), nc(), nc(), nc()
			t4 := time.Now()
			rc := inflate.IzInflate(ps, iout, ist, a, b, c, d, e)
			t5 := time.Now()
			if rc != 0 || !bytes.Equal(bin(iout), raw[:held.V[2]]) {
				panic(fmt.Sprint("inflate mismatch rc ", rc, " len ", len(iout.V), " cut ", held.V[2]))
			}
			if t1.Sub(t0) < bz {
				bz = t1.Sub(t0)
			}
			if t2.Sub(t1) < bh {
				bh = t2.Sub(t1)
			}
			if t3.Sub(t2) < bf {
				bf = t3.Sub(t2)
			}
			if t5.Sub(t4) < bi {
				bi = t5.Sub(t4)
			}
		}
		if !bytes.Equal(bin(out), bin(ref)) || !bytes.Equal(bin(out1), bin(ref)) {
			panic("not identical " + f)
		}
		tU = append(tU, float64(bu.Microseconds()))
		tF1 = append(tF1, float64(bf1.Microseconds()))
		held1 += int64(len(held1c.V))
		tZ = append(tZ, float64(bz.Microseconds()))
		tH = append(tH, float64(bh.Microseconds()))
		tF = append(tF, float64(bf.Microseconds()))
		tI = append(tI, float64(bi.Microseconds()))
		h := held.V
		heldAll += int64(len(h))
		rw := int64(h[2] - h[12])
		rawWin += rw
		heldNoWin += int64(len(h)) - rw
		zsz += int64(len(ref.V))
		nbody += int64(cut)
	}
	P := int64(np)
	fmt.Printf("pages %d body mean %d zlib mean %d\n", np, nbody/P, zsz/P)
	fmt.Printf("held mean (cells=bytes): with raw window %d, without window %d, raw window part %d\n", heldAll/P, heldNoWin/P, rawWin/P)
	fmt.Printf("unwind policy: held mean %d; median us: unhold (fast decode) %.0f, finish incl. unhold %.0f\n", held1/P, median(tU), median(tF1))
	fmt.Printf("median us: dz-zlib whole %.0f, hold %.0f, finish %.0f, re-inflate prefix (iz) %.0f\n", median(tZ), median(tH), median(tF), median(tI))
}

func main() {
	switch os.Args[1] {
	case "check":
		check()
	case "pages":
		f, _ := strconv.ParseFloat(os.Args[3], 64)
		r, _ := strconv.Atoi(os.Args[4])
		pages(os.Args[2], f, r)
	}
}
