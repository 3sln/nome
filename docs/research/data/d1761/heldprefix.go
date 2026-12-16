package deflate

// D1761 spike (throwaway): THE SETTLED DEFLATE PREFIX. A page's body
// (shift + operators before the margin boxes) deflated as far as no later
// byte can change its tokens; the rest finished once the margin boxes'
// operators exist. Fixed Huffman codes, greedy matching and blocks of
// 65,535 from position 0 make every token whose match cannot reach the
// body's end final: dz-find reads at most 258 bytes ahead and the chains
// only behind.

import "nome/port"

type Held struct {
	Done       []int32 // finished blocks' bytes (deflate payload)
	Acc, K     int32   // bit state after them
	F, C, N    int32   // open block start, cut, body length
	Bits       []int32 // open block's token bits from bit 0 (no header)
	BAcc, BK   int32
	Cost       int32 // fixed cost of the open block so far (header + EOB counted, as dz-tokens)
}

func (h *Held) Bytes() int { return len(h.Done) + len(h.Bits) + 9*4 }

func d1761Put(out *port.Cells, st *port.Cells, toks *port.Cells) {
	n := int32(len(toks.V)) / 3
	acc, k := st.V[0], st.V[1]
	for i := int32(0); i < n; i++ {
		if toks.V[i*3] == 0 {
			b := toks.V[i*3+1]
			bl := DzLitLen(b)
			acc = dzPut(out, acc, k, dzRlit[b], bl)
			k = (k + bl) % 8
		} else {
			run, back := toks.V[i*3+1], toks.V[i*3+2]
			lc, dc := DzLengthCode(run), DzDistCode(back)
			ll, le, de := DzLitLen(lc), dzExtra(lc), dzDextra(dc)
			acc = dzPut(out, acc, k, dzRlit[lc], ll)
			k = (k + ll) % 8
			acc = dzPut(out, acc, k, run-dzBase(lc), le)
			k = (k + le) % 8
			acc = dzPut(out, acc, k, dzRdist[dc], 5)
			k = (k + 5) % 8
			acc = dzPut(out, acc, k, back-dzDbase(dc), de)
			k = (k + de) % 8
		}
	}
	st.V[0], st.V[1] = acc, k
}

// tokens from `at` while at+261 < limit (limit = body length), stop = the
// block's stop as dz-tokens has it (only reached when limit == stop).
func d1761Tokens(src *port.Cells, at, stop, limit int32, head, prev, best, toks *port.Cells, bits int32) (int32, int32) {
	srcV := src.V
	var h int32
	if at+2 < stop {
		h = DzHash(srcV[at], srcV[at+1], srcV[at+2])
	}
	for at < stop && at+261 < limit {
		dzFind(src, head, prev, at, stop, h, best)
		run, back := best.V[0], best.V[1]
		if run >= DzMinMatch() {
			port.CellsPush(toks, 1)
			port.CellsPush(toks, run)
			port.CellsPush(toks, back)
			lc, dc := DzLengthCode(run), DzDistCode(back)
			bits += (DzLitLen(lc) + dzExtra(lc)) + (5 + dzDextra(dc))
			for k := int32(0); k < run; k++ {
				if at+2 < stop {
					dzInsert(head, prev, at, h)
				}
				h = dzRoll(src, h, at, stop)
				at++
			}
		} else {
			port.CellsPush(toks, 0)
			port.CellsPush(toks, srcV[at])
			port.CellsPush(toks, 0)
			bits += DzLitLen(srcV[at])
			if at+2 < stop {
				dzInsert(head, prev, at, h)
			}
			h = dzRoll(src, h, at, stop)
			at++
		}
	}
	return at, bits
}

// D1761Hold: body B (shift + body operators), the margin's bytes still to come
// (at least one).
func D1761Hold(B *port.Cells) *Held {
	head, prev, best, toks, out, st := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	DzStart(st)
	dzReset(head, prev, best)
	n := int32(len(B.V))
	from := int32(0)
	for from+DzBlock() <= n {
		stop := from + DzBlock()
		fixed := dzTokens(B, from, stop, head, prev, best, toks)
		if fixed <= (stop-from)*8+47 {
			dzFixed(out, st, toks, 0)
		} else {
			dzStored(out, st, B, from, stop, 0)
		}
		from = stop
	}
	h := &Held{Done: out.V, Acc: st.V[0], K: st.V[1], F: from, N: n}
	port.CellsDrop(toks, 0)
	// the open block's stop is past n (a margin byte follows), so pass a stop past n
	c, cost := d1761Tokens(B, from, n+1, n, head, prev, best, toks, 3+DzLitLen(256))
	bo, bst := port.NewCells(), port.NewCells()
	DzStart(bst)
	d1761Put(bo, bst, toks)
	h.C, h.Cost, h.Bits, h.BAcc, h.BK = c, cost, bo.V, bst.V[0], bst.V[1]
	return h
}

// D1761Finish: the page's zlib stream from the held prefix, the body's raw bytes
// (recovered by inflating the prefix in a real build; passed here) and the margin's.
func D1761Finish(h *Held, B *port.Cells, M *port.Cells) *port.Cells {
	src := port.NewCells()
	src.V = append(append(make([]int32, 0, len(B.V)+len(M.V)), B.V...), M.V...)
	n := int32(len(src.V))
	head, prev, best, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	dzReset(head, prev, best)
	stopF := h.F + DzBlock()
	if stopF > n {
		stopF = n
	}
	// the chains: every position of the window behind the cut, in order
	lo := h.C - DzWindow()
	if lo < 0 {
		lo = 0
	}
	for q := lo; q < h.C; q++ {
		var stop int32
		if q < h.F {
			stop = (q/DzBlock() + 1) * DzBlock()
		} else {
			stop = stopF
		}
		if q+2 < stop {
			dzInsert(head, prev, q, DzHash(src.V[q], src.V[q+1], src.V[q+2]))
		}
	}
	_, cost := d1761Tokens(src, h.C, stopF, 1<<30, head, prev, best, toks, h.Cost)
	out, st := port.NewCells(), port.NewCells()
	out.V = append([]int32(nil), h.Done...)
	st.V = []int32{h.Acc, h.K}
	last := dzLast(stopF, n)
	if cost <= (stopF-h.F)*8+47 {
		DzBits(out, st, last, 1)
		DzBits(out, st, 1, 2)
		for _, b := range h.Bits {
			DzBits(out, st, b, 8)
		}
		DzBits(out, st, h.BAcc, h.BK)
		d1761Put(out, st, toks)
		acc := dzPut(out, st.V[0], st.V[1], dzRlit[256], DzLitLen(256))
		st.V[0], st.V[1] = acc, (st.V[1]+DzLitLen(256))%8
	} else {
		dzStored(out, st, src, h.F, stopF, last)
	}
	from := stopF
	for from < n {
		stop := from + DzBlock()
		if stop > n {
			stop = n
		}
		fixed := dzTokens(src, from, stop, head, prev, best, toks)
		if fixed <= (stop-from)*8+47 {
			dzFixed(out, st, toks, dzLast(stop, n))
		} else {
			dzStored(out, st, src, from, stop, dzLast(stop, n))
		}
		from = stop
	}
	DzFlush(out, st)
	z := port.NewCells()
	port.CellsPush(z, DzCmf())
	port.CellsPush(z, DzFlg())
	z.V = append(z.V, out.V...)
	DzAdlerPush(src, z)
	return z
}
