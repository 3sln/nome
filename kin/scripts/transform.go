// Does a transformed box land where a browser puts it?
//
// css-transforms-1, vendored at test/transform/css-transforms-1.html. The
// corpus is `test/transform/boxes.txt`, written OFFLINE by
// kin/scripts/transformcorpus.py out of Chrome's printed page -- SPEC §9.3
// keeps Chromium out of the runtime, so the file is committed and this never
// looks for a browser.
//
// WHAT IS COMPARED IS WHERE THE CORNERS WENT, not the matrix Chrome wrote.
// §3's model is a statement about POINTS -- `post-multiply the transformation
// matrix TM of the element by p local` -- and how a browser factored the
// matrix on the way is its own business. It factors them differently for a
// scale, in fact: that one case goes into a form XObject whose own /Matrix
// carries the scaling, which the corpus reader follows.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/port"
	"nome/transform"
	"nome/trig"
)

// The box the corpus is written about, in layout units.
const (
	boxX = 40 * 64
	boxY = 48 * 64
	boxW = 160 * 64
	boxH = 96 * 64
)

type shot struct {
	name   string
	ox, oy int32
	ops    [][]int32 // each: kind then arguments
	want   [8]int32
	line   int
}

const (
	opTranslate = iota
	opScale
	opRotate
	opSkew
	opMatrix
)

var arity = map[string]int{"translate": 2, "scale": 2, "rotate": 1,
	"skew": 2, "matrix": 6}
var kinds = map[string]int32{"translate": opTranslate, "scale": opScale,
	"rotate": opRotate, "skew": opSkew, "matrix": opMatrix}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	path := filepath.Join(repo, "test", "transform", "boxes.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var shots []shot
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		iv := func(at int) int32 {
			v, err := strconv.Atoi(f[at])
			if err != nil {
				fmt.Printf("  FAIL %s:%d: %q is not a number\n", path, n,
					f[at])
				os.Exit(1)
			}
			return int32(v)
		}
		if len(f) < 6 || f[0] != "case" || f[2] != "origin" ||
			f[5] != "ops" {
			fmt.Printf("  FAIL %s:%d: not a case line\n", path, n)
			os.Exit(1)
		}
		one := shot{name: f[1], ox: iv(3), oy: iv(4), line: n}
		at := 6
		for at < len(f) && f[at] != "->" {
			if f[at] == "none" {
				at++
				continue
			}
			k, good := arity[f[at]]
			if !good {
				fmt.Printf("  FAIL %s:%d: %q is not an operation\n", path, n,
					f[at])
				os.Exit(1)
			}
			op := []int32{kinds[f[at]]}
			for i := 0; i < k; i++ {
				op = append(op, iv(at+1+i))
			}
			one.ops = append(one.ops, op)
			at += 1 + k
		}
		if at+8 >= len(f) {
			fmt.Printf("  FAIL %s:%d: eight corner numbers wanted\n", path, n)
			os.Exit(1)
		}
		for i := 0; i < 8; i++ {
			one.want[i] = iv(at + 1 + i)
		}
		shots = append(shots, one)
	}

	m, acc, tmp, pt := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells()

	// The matrix for one case: §3's `multiply by each of the transform
	// functions in transform property from left to right`, then §3's
	// origin sandwich. THE LIST IS WALKED BACKWARDS because the LAST
	// function is the one a point meets FIRST -- `A B C` maps p as
	// A(B(C(p))) -- and `tf-then` names its arguments in the order a
	// point travels through them.
	build := func(s shot, into *port.Cells) {
		transform.TfIdentity(acc)
		for i := len(s.ops) - 1; i >= 0; i-- {
			op := s.ops[i]
			switch op[0] {
			case opTranslate:
				transform.TfTranslate(m, op[1], op[2])
			case opScale:
				transform.TfScale(m, op[1], op[2])
			case opRotate:
				transform.TfRotate(m, op[1])
			case opSkew:
				transform.TfSkew(m, op[1], op[2])
			case opMatrix:
				transform.TfMatrix(m, op[1], op[2], op[3], op[4], op[5],
					op[6])
			}
			transform.TfThen(tmp, acc, m)
			transform.TfIdentity(acc)
			for j := int32(0); j < 6; j++ {
				port.CellsSet(acc, j, port.CellsAt(tmp, j))
			}
		}
		// The origin is given relative to the box, and the corners are on
		// the page -- so it is the box's own corner plus the offset.
		transform.TfAround(into, acc, boxX+s.ox, boxY+s.oy)
	}

	corners := [4][2]int32{{boxX, boxY}, {boxX + boxW, boxY},
		{boxX + boxW, boxY + boxH}, {boxX, boxY + boxH}}
	worst := 0
	for _, s := range shots {
		build(s, tmp)
		bad := ""
		for i, c := range corners {
			transform.TfPoint(pt, tmp, c[0], c[1])
			for k := 0; k < 2; k++ {
				got := port.CellsAt(pt, int32(k))
				want := s.want[i*2+k]
				d := int(got - want)
				if d < 0 {
					d = -d
				}
				if d > worst {
					worst = d
				}
				// SIX UNITS, a tenth of a pixel. Chrome prints the page at
				// 0.24 of its own coordinates and rounds what it writes to
				// eight decimals of a point; a corner a page-width out
				// carries that rounding multiplied by the matrix.
				if d > 6 && bad == "" {
					bad = fmt.Sprintf("%s: corner %d is %d and Chrome says"+
						" %d", s.name, i, got, want)
				}
			}
		}
		ok(bad == "", bad)
	}
	fmt.Printf("  %d transformed boxes against Chrome, worst difference %d"+
		" units\n", len(shots), worst)

	// ------------------------------ and what a browser cannot be asked
	//
	// §14's tangent, which is the one thing `nome.trig` grew for this and
	// is gated here because this is its only caller.
	{
		worstTan, at := 0.0, int32(0)
		for a := int32(-5700); a <= 5700; a += 7 {
			got := float64(trig.TgTan(a)) / 65536
			want := math.Tan(float64(a) / 64 * math.Pi / 180)
			// RELATIVE, because a tangent has no bound: at a degree short
			// of the quarter turn it is already sixty, and a thousandth of
			// one there is not the same question as a thousandth of one at
			// forty-five degrees.
			d := math.Abs(got-want) / math.Max(1, math.Abs(want))
			if d > worstTan {
				worstTan, at = d, a
			}
		}
		// A THOUSANDTH, over everything short of the quarter turn. A
		// tangent is a ratio of two interpolated table reads and it grows
		// without bound, so the error grows with it.
		ok(worstTan < 0.001, fmt.Sprintf("the tangent is out by %.6f of"+
			" itself at %d", worstTan, at))
		// AND A QUARTER TURN HAS NO TANGENT. The answer is the top of the
		// type, signed the way the approach was, rather than a division.
		ok(trig.TgTan(5760) == 2147483647 && trig.TgTan(-5760) == -2147483647,
			"a quarter turn's tangent was a number")
		// And it is the sine over the cosine wherever both are ordinary,
		// which is what makes it unable to disagree with them.
		apart := 0
		for a := int32(-23040); a <= 23040; a += 61 {
			c := trig.TgCos(a)
			if c == 0 {
				continue
			}
			want := int32(int64(trig.TgSin(a)) * 65536 / int64(c))
			if trig.TgTan(a) != want {
				apart++
			}
		}
		ok(apart == 0, fmt.Sprintf("the tangent left the sine and the"+
			" cosine %d times", apart))
		fmt.Printf("  the tangent is within %.6f of itself, worst at %d\n",
			worstTan, at)
	}

	// THE IDENTITY IS AN IDENTITY, on both sides of a compose and on every
	// point.
	{
		moved, sided := 0, 0
		transform.TfIdentity(m)
		for x := int32(-40000); x <= 40000; x += 2731 {
			for y := int32(-40000); y <= 40000; y += 3137 {
				transform.TfPoint(pt, m, x, y)
				if port.CellsAt(pt, 0) != x || port.CellsAt(pt, 1) != y {
					moved++
				}
			}
		}
		transform.TfMatrix(acc, 41234, -9137, 20481, 70001, 3331, -7777)
		for _, pair := range [][2]*port.Cells{{m, acc}, {acc, m}} {
			transform.TfThen(tmp, pair[0], pair[1])
			for j := int32(0); j < 6; j++ {
				if port.CellsAt(tmp, j) != port.CellsAt(acc, j) {
					sided++
				}
			}
		}
		ok(moved == 0, fmt.Sprintf("the identity moved a point %d times",
			moved))
		ok(sided == 0, fmt.Sprintf("the identity changed a matrix %d times",
			sided))
	}

	// AND A LINEAR MAP HAS NO PREFERRED SIDE, so neither may the rounding
	// of one. With no translation in it a matrix takes -p exactly where it
	// takes p and back again, and an arithmetic that rounded one way for a
	// positive number and another for a negative one would quietly make a
	// rotated box a unit wider on one side of the origin than the other.
	// HALF AWAY FROM ZERO IS WHAT MAKES THIS HOLD, and it is the only law
	// here that can tell it from truncation.
	{
		lopsided := 0
		neg := port.NewCells()
		for k := int32(0); k < 20; k++ {
			transform.TfRotate(m, k*1151-11000)
			transform.TfScale(acc, 32768+k*3001, 98304-k*2003)
			transform.TfThen(tmp, m, acc)
			for x := int32(-9999); x <= 9999; x += 1373 {
				for y := int32(-9999); y <= 9999; y += 1117 {
					transform.TfPoint(pt, tmp, x, y)
					transform.TfPoint(neg, tmp, -x, -y)
					if port.CellsAt(pt, 0) != -port.CellsAt(neg, 0) ||
						port.CellsAt(pt, 1) != -port.CellsAt(neg, 1) {
						lopsided++
					}
				}
			}
		}
		ok(lopsided == 0, fmt.Sprintf("a matrix with no translation did not"+
			" treat the two sides of the origin alike %d times", lopsided))
	}

	// COMPOSING IS DOING ONE AND THEN THE OTHER. This is the law the whole
	// module rests on: the matrix for `m then n` maps a point exactly where
	// `n` maps where `m` put it.
	{
		apart, worstApart := 0, 0
		p2 := port.NewCells()
		for k := int32(0); k < 12; k++ {
			transform.TfRotate(m, k*1913-11000)
			transform.TfScale(acc, 20000+k*9000, 90000-k*6000)
			transform.TfThen(tmp, m, acc)
			for x := int32(-20000); x <= 20000; x += 6151 {
				for y := int32(-20000); y <= 20000; y += 5417 {
					transform.TfPoint(pt, m, x, y)
					transform.TfPoint(p2, acc, port.CellsAt(pt, 0),
						port.CellsAt(pt, 1))
					transform.TfPoint(pt, tmp, x, y)
					for i := int32(0); i < 2; i++ {
						d := int(port.CellsAt(pt, i) - port.CellsAt(p2, i))
						if d < 0 {
							d = -d
						}
						if d > worstApart {
							worstApart = d
						}
						// TWO UNITS. Going through the point loses the
						// sub-unit once more than going through the matrix,
						// and a scale of two doubles what was lost.
						if d > 2 {
							apart++
						}
					}
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("composing was not doing one and then"+
			" the other, %d times, worst %d units", apart, worstApart))
	}

	// AND THE ORIGIN IS A POINT THAT DOES NOT MOVE, which is the whole of
	// what transform-origin means and the one thing §3's sandwich is for.
	{
		stuck, dirs := 0, 0
		for k := int32(0); k < 16; k++ {
			transform.TfRotate(m, k*1439-9000)
			transform.TfScale(acc, 30000+k*7000, 120000-k*5000)
			transform.TfThen(tmp, m, acc)
			for _, o := range [][2]int32{{0, 0}, {2560, 3072}, {-4000, 900},
				{40000, -40000}} {
				transform.TfAround(m, tmp, o[0], o[1])
				transform.TfPoint(pt, m, o[0], o[1])
				dx := port.CellsAt(pt, 0) - o[0]
				dy := port.CellsAt(pt, 1) - o[1]
				if dx < 0 {
					dx = -dx
				}
				if dy < 0 {
					dy = -dy
				}
				if dx > 2 || dy > 2 {
					stuck++
				}
				// AND THE FOUR RATIOS COME THROUGH UNTOUCHED, because
				// where the origin sits cannot change what the matrix does
				// to a direction.
				for j := int32(0); j < 4; j++ {
					if port.CellsAt(m, j) != port.CellsAt(tmp, j) {
						dirs++
					}
				}
			}
		}
		ok(stuck == 0, fmt.Sprintf("the origin moved %d times", stuck))
		ok(dirs == 0, fmt.Sprintf("an origin changed what a matrix does to"+
			" a direction %d times", dirs))
	}

	// §9.2's DERIVED FUNCTIONS ARE THE PRIMITIVES WITH A NEUTRAL ARGUMENT,
	// which is why they are not written out: `translate() for translateX(),
	// translateY() and translate(). scale() for scaleX(), scaleY() and
	// scale().`
	{
		wrong := 0
		for v := int32(-100000); v <= 100000; v += 8191 {
			transform.TfTranslate(m, v, 0)
			transform.TfPoint(pt, m, 1000, 2000)
			if port.CellsAt(pt, 0) != 1000+v || port.CellsAt(pt, 1) != 2000 {
				wrong++
			}
			transform.TfScale(acc, v, 65536)
			transform.TfPoint(pt, acc, 65536, 2000)
			if port.CellsAt(pt, 0) != v || port.CellsAt(pt, 1) != 2000 {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("a derived function was not its"+
			" primitive %d times", wrong))
	}

	// A ROTATION OF NOTHING, A SCALE OF ONE AND A SKEW OF NOTHING ARE THE
	// IDENTITY -- §9.2's `neutral element` for each primitive.
	{
		transform.TfIdentity(acc)
		neutral := 0
		transform.TfRotate(m, 0)
		for j := int32(0); j < 6; j++ {
			if port.CellsAt(m, j) != port.CellsAt(acc, j) {
				neutral++
			}
		}
		transform.TfScale(m, 65536, 65536)
		for j := int32(0); j < 6; j++ {
			if port.CellsAt(m, j) != port.CellsAt(acc, j) {
				neutral++
			}
		}
		transform.TfSkew(m, 0, 0)
		for j := int32(0); j < 6; j++ {
			if port.CellsAt(m, j) != port.CellsAt(acc, j) {
				neutral++
			}
		}
		transform.TfTranslate(m, 0, 0)
		for j := int32(0); j < 6; j++ {
			if port.CellsAt(m, j) != port.CellsAt(acc, j) {
				neutral++
			}
		}
		ok(neutral == 0, fmt.Sprintf("a neutral argument was not the"+
			" identity, %d cells apart", neutral))
		// AND A FULL TURN IS ONE TOO.
		transform.TfRotate(m, 23040)
		full := 0
		for j := int32(0); j < 6; j++ {
			if port.CellsAt(m, j) != port.CellsAt(acc, j) {
				full++
			}
		}
		ok(full == 0, fmt.Sprintf("a whole turn was not the identity, %d"+
			" cells apart", full))
		ok(transform.TfCells() == 6 && port.CellsLen(m) == 6,
			"a matrix was not six numbers")
	}

	// AND A SHORT TAPE IS NOT A MATRIX. Every entry point reads six cells,
	// so every one of them has to say so rather than read past the end.
	{
		short := port.NewCells()
		port.CellsPush(short, 65536)
		transform.TfPoint(pt, short, 100, 200)
		empty := port.CellsLen(pt) == 0
		transform.TfIdentity(acc)
		transform.TfThen(tmp, short, acc)
		empty = empty && port.CellsLen(tmp) == 0
		transform.TfThen(tmp, acc, short)
		empty = empty && port.CellsLen(tmp) == 0
		transform.TfAround(tmp, short, 10, 20)
		ok(empty && port.CellsLen(tmp) == 0,
			"a tape too short to be a matrix was treated as one")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  transform: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
