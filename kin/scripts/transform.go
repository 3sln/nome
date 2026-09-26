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
	opTranslate3
	opScale3
	opRotate3
	opPerspective
)

var arity = map[string]int{"translate": 2, "scale": 2, "rotate": 1,
	"skew": 2, "matrix": 6, "translate3": 3, "scale3": 3, "rotate3": 4,
	"perspective": 1}
var kinds = map[string]int32{"translate": opTranslate, "scale": opScale,
	"rotate": opRotate, "skew": opSkew, "matrix": opMatrix,
	"translate3": opTranslate3, "scale3": opScale3, "rotate3": opRotate3,
	"perspective": opPerspective}

// A case is three-dimensional if any of its operations is.
func spatial(s shot) bool {
	for _, op := range s.ops {
		if op[0] >= opTranslate3 {
			return true
		}
	}
	return false
}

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

	// And the same in four dimensions, for the cases that need it.
	// EVERY 2D FUNCTION IS A 3D ONE -- §14 says so for each of them -- so
	// a mixed list lifts the flat ones rather than keeping two paths.
	m3, acc3, tmp3, spare3 := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	build3 := func(s shot, into *port.Cells) {
		transform.TfIdentity3(acc3)
		for i := len(s.ops) - 1; i >= 0; i-- {
			op := s.ops[i]
			switch op[0] {
			case opTranslate3:
				transform.TfTranslate3(m3, op[1], op[2], op[3])
			case opScale3:
				transform.TfScale3(m3, op[1], op[2], op[3])
			case opRotate3:
				transform.TfRotate3(m3, op[1], op[2], op[3], op[4])
			case opPerspective:
				transform.TfPerspective(m3, op[1])
			default:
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
				transform.TfLift(m3, m)
			}
			transform.TfThen3(tmp3, acc3, m3)
			transform.TfIdentity3(acc3)
			for j := int32(0); j < 16; j++ {
				port.CellsSet(acc3, j, port.CellsAt(tmp3, j))
			}
		}
		transform.TfAround3(into, tmp3, spare3, acc3, boxX+s.ox, boxY+s.oy)
	}

	corners := [4][2]int32{{boxX, boxY}, {boxX + boxW, boxY},
		{boxX + boxW, boxY + boxH}, {boxX, boxY + boxH}}
	worst, flat, deep := 0, 0, 0
	for _, s := range shots {
		if spatial(s) {
			build3(s, m3)
			deep++
		} else {
			build(s, tmp)
			flat++
		}
		bad := ""
		for i, c := range corners {
			if spatial(s) {
				transform.TfProject(pt, m3, c[0], c[1])
				if port.CellsLen(pt) != 2 {
					bad = s.name + ": the corner has no place on the page"
					break
				}
			} else {
				transform.TfPoint(pt, tmp, c[0], c[1])
			}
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
	fmt.Printf("  %d transformed boxes against Chrome (%d flat, %d in three"+
		" dimensions), worst difference %d units\n", len(shots), flat, deep,
		worst)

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

	// ------------------------------------- css-transforms-2, and flattening
	//
	// §14: `A 2D rotation with the parameter alpha is equivalent to a 3D
	// rotation with vector [0,0,1] and parameter alpha`, and the same for
	// the translation and the scale. THE TWO PATHS ARE REQUIRED TO AGREE
	// rather than assumed to: a 2D matrix lifted into four dimensions is
	// the 3D function with the neutral third argument.
	{
		apart := 0
		for k := int32(-23040); k <= 23040; k += 317 {
			transform.TfRotate(m, k)
			transform.TfLift(m3, m)
			transform.TfRotate3(acc3, 0, 0, 65536, k)
			for j := int32(0); j < 16; j++ {
				d := port.CellsAt(m3, j) - port.CellsAt(acc3, j)
				if d < 0 {
					d = -d
				}
				// A UNIT IN 65536. The 3D one normalises its axis and
				// multiplies by a `1 - cos` that the 2D one never forms.
				if d > 1 {
					apart++
				}
			}
		}
		for v := int32(-100000); v <= 100000; v += 8191 {
			transform.TfTranslate(m, v, v/3)
			transform.TfLift(m3, m)
			transform.TfTranslate3(acc3, v, v/3, 0)
			transform.TfScale(m, v, 65536-v)
			transform.TfLift(tmp3, m)
			transform.TfScale3(spare3, v, 65536-v, 65536)
			for j := int32(0); j < 16; j++ {
				if port.CellsAt(m3, j) != port.CellsAt(acc3, j) {
					apart++
				}
				if port.CellsAt(tmp3, j) != port.CellsAt(spare3, j) {
					apart++
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("a 2D function was not its own 3D one"+
			" %d times", apart))
	}

	// AND LIFTING IS UNDONE BY FLATTENING. Six numbers up to sixteen and
	// back are the same six -- which is what makes `tf-lift` a promotion
	// rather than a conversion.
	{
		lost := 0
		for k := int32(0); k < 40; k++ {
			transform.TfRotate(m, k*1013-9000)
			transform.TfSkew(acc, k*211-3000, 2000-k*173)
			transform.TfThen(tmp, m, acc)
			transform.TfLift(m3, tmp)
			transform.TfFlatten(m, m3)
			if port.CellsLen(m) != 6 {
				lost++
				continue
			}
			for j := int32(0); j < 6; j++ {
				if port.CellsAt(m, j) != port.CellsAt(tmp, j) {
					lost++
				}
			}
		}
		ok(lost == 0, fmt.Sprintf("a matrix did not survive being lifted"+
			" and flattened %d times", lost))
	}

	// WHAT FLATTENS AND WHAT DOES NOT. Everything without a perspective is
	// affine -- the z column never reaches w -- and a perspective is
	// exactly what makes a rectangle stop being a parallelogram.
	{
		wrong := 0
		for k := int32(0); k < 30; k++ {
			transform.TfRotate3(m3, 65536, 32768, k*2000-20000, k*613-9000)
			transform.TfScale3(acc3, 40000+k*3001, 90000-k*2003,
				20000+k*4001)
			transform.TfThen3(tmp3, m3, acc3)
			if transform.TfAffine(tmp3) != 1 {
				wrong++
			}
			transform.TfTranslate3(m3, k*311, -k*417, k*1013)
			transform.TfThen3(spare3, tmp3, m3)
			if transform.TfAffine(spare3) != 1 {
				wrong++
			}
			// And with one, it is not -- BUT ONLY IN ONE ORDER. CSS's
			// `perspective(500px) rotateY(40deg)` means the rotation
			// reaches the point FIRST and the perspective sees content
			// that has been lifted off the z=0 plane. That is the
			// composition that cannot be flattened.
			transform.TfPerspective(m3, 6400+k*1600)
			transform.TfRotate3(acc3, 0, 65536, 0, 2000+k*97)
			transform.TfThen3(tmp3, acc3, m3)
			if transform.TfAffine(tmp3) != 0 {
				wrong++
			}
			transform.TfFlatten(m, tmp3)
			if port.CellsLen(m) != 0 {
				wrong++
			}
			// AND THE OTHER ORDER IS AFFINE AFTER ALL, which is not a
			// quirk: a perspective applied before anything has lifted the
			// content off the z=0 plane has nothing to see. Every point
			// still has w of one, so the map stays a parallelogram --
			// `points on the z=0 plane are unchanged`.
			transform.TfThen3(spare3, m3, acc3)
			if transform.TfAffine(spare3) != 1 {
				wrong++
			}
			// AND THE TWO CELLS THAT DECIDE IT ARE TWO. A rotation about
			// Y puts a value in the first and leaves the second at
			// nothing; only a rotation about X fills the other one. A
			// test that asked about one of them would pass every case
			// above and let half the perspectives through.
			transform.TfRotate3(acc3, 65536, 0, 0, 2000+k*97)
			transform.TfThen3(tmp3, acc3, m3)
			if transform.TfAffine(tmp3) != 0 {
				wrong++
			}
			transform.TfRotate3(acc3, 32768, 65536, -20000, 2000+k*97)
			transform.TfThen3(tmp3, acc3, m3)
			if transform.TfAffine(tmp3) != 0 {
				wrong++
			}
		}
		ok(wrong == 0, fmt.Sprintf("a matrix was called flattenable when"+
			" it was not, or the other way round, %d times", wrong))
	}

	// A CONSTANT w THAT IS NOT ONE IS A UNIFORM SCALE, and six numbers
	// hold it perfectly well -- so the flattening DIVIDES IT OUT rather
	// than assuming it away. A depth translation followed by a perspective
	// is exactly that case: every point of the content is at the same z,
	// so w is the same everywhere and the box comes out bigger. It is in
	// the corpus too, as `persp-translate-z`.
	{
		wrong := 0
		p2 := port.NewCells()
		for z := int32(1280); z <= 12000; z += 937 {
			transform.TfTranslate3(m3, 0, 0, z)
			transform.TfPerspective(acc3, 32000)
			transform.TfThen3(tmp3, m3, acc3)
			if transform.TfAffine(tmp3) != 1 {
				wrong++
				continue
			}
			// The w it carries is not one, or there would be nothing to
			// divide out and this law would be checking nothing.
			if port.CellsAt(tmp3, 15) == 65536 {
				wrong++
			}
			transform.TfFlatten(m, tmp3)
			if port.CellsLen(m) != 6 {
				wrong++
				continue
			}
			// AND THE SCALE IS BIGGER THAN ONE, because the content moved
			// towards the viewer.
			if port.CellsAt(m, 0) <= 65536 || port.CellsAt(m, 3) <= 65536 {
				wrong++
			}
			for x := int32(-9000); x <= 9000; x += 2311 {
				transform.TfProject(pt, tmp3, x, x/2)
				transform.TfPoint(p2, m, x, x/2)
				for i := int32(0); i < 2; i++ {
					d := port.CellsAt(pt, i) - port.CellsAt(p2, i)
					if d < 0 {
						d = -d
					}
					if d > 2 {
						wrong++
					}
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a constant w that is not one was not"+
			" divided out %d times", wrong))
	}

	// AND WHERE IT IS AFFINE, THE TWO WAYS AGREE. A point through the whole
	// 4x4 with its division lands where the flattened six numbers put it --
	// which is what makes the flattening a shortcut rather than a second
	// answer.
	{
		apart, worstApart := 0, 0
		p2 := port.NewCells()
		for k := int32(0); k < 24; k++ {
			transform.TfRotate3(m3, k*997-12000, 65536, 32768-k*2711,
				k*811-9000)
			transform.TfTranslate3(acc3, k*1301-16000, 9000-k*733, k*1511)
			transform.TfThen3(tmp3, m3, acc3)
			transform.TfFlatten(m, tmp3)
			if port.CellsLen(m) != 6 {
				apart++
				continue
			}
			for x := int32(-20000); x <= 20000; x += 6151 {
				for y := int32(-20000); y <= 20000; y += 5417 {
					transform.TfProject(pt, tmp3, x, y)
					transform.TfPoint(p2, m, x, y)
					for i := int32(0); i < 2; i++ {
						d := int(port.CellsAt(pt, i) - port.CellsAt(p2, i))
						if d < 0 {
							d = -d
						}
						if d > worstApart {
							worstApart = d
						}
						if d > 2 {
							apart++
						}
					}
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("projecting and flattening disagreed %d"+
			" times, worst %d units", apart, worstApart))
	}

	// §11's own sentences about the axis.
	{
		wrong := 0
		for k := int32(0); k < 20; k++ {
			ang := k*1151 - 11000
			// `if the vector does not have a length, the transform is not
			// applied`.
			transform.TfRotate3(m3, 0, 0, 0, ang)
			transform.TfIdentity3(acc3)
			for j := int32(0); j < 16; j++ {
				if port.CellsAt(m3, j) != port.CellsAt(acc3, j) {
					wrong++
				}
			}
			// AND THE VECTOR IS A DIRECTION: its length means nothing, so
			// the same axis stated larger is the same rotation.
			transform.TfRotate3(m3, 65536, 131072, -32768, ang)
			transform.TfRotate3(acc3, 65536*7, 131072*7, -32768*7, ang)
			for j := int32(0); j < 16; j++ {
				d := port.CellsAt(m3, j) - port.CellsAt(acc3, j)
				if d < 0 {
					d = -d
				}
				if d > 2 {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("the axis of a rotation was read wrong"+
			" %d times", wrong))
	}

	// Z ALONE DOES NOTHING WITHOUT A PERSPECTIVE, which is §4.1's `a
	// transform with a positive Z translation may make an element look
	// larger` read the other way: only under a perspective does it.
	{
		still, moved := 0, 0
		for z := int32(-20000); z <= 20000; z += 1373 {
			transform.TfTranslate3(m3, 0, 0, z)
			transform.TfProject(pt, m3, 5000, 7000)
			if port.CellsAt(pt, 0) != 5000 || port.CellsAt(pt, 1) != 7000 {
				still++
			}
			transform.TfScale3(m3, 65536, 65536, 65536+z)
			transform.TfProject(pt, m3, 5000, 7000)
			if port.CellsAt(pt, 0) != 5000 || port.CellsAt(pt, 1) != 7000 {
				still++
			}
			// AND WITH ONE IT DOES. `the scaling is proportional to
			// d/(d - Z)`, so a positive Z is nearer the viewer and larger.
			if z <= 0 {
				continue
			}
			transform.TfPerspective(acc3, 32000)
			transform.TfTranslate3(m3, 0, 0, z)
			transform.TfThen3(tmp3, m3, acc3)
			transform.TfProject(pt, tmp3, 5000, 7000)
			if port.CellsAt(pt, 0) <= 5000 || port.CellsAt(pt, 1) <= 7000 {
				moved++
			}
		}
		ok(still == 0, fmt.Sprintf("a depth moved a point with no"+
			" perspective to see it, %d times", still))
		ok(moved == 0, fmt.Sprintf("a point nearer the viewer did not grow"+
			" %d times", moved))
	}

	// `Points on the z=0 plane are unchanged` by a perspective on its own.
	{
		moved := 0
		for d := int32(6400); d <= 200000; d += 6113 {
			transform.TfPerspective(m3, d)
			for x := int32(-30000); x <= 30000; x += 7919 {
				transform.TfProject(pt, m3, x, x/2)
				if port.CellsAt(pt, 0) != x || port.CellsAt(pt, 1) != x/2 {
					moved++
				}
			}
			if transform.TfAffine(m3) != 1 {
				moved++
			}
		}
		// A PERSPECTIVE ALONE IS STILL FLATTENABLE, because nothing has
		// put the content off the z=0 plane yet -- which is why the test
		// above composes it with a rotation before asking.
		ok(moved == 0, fmt.Sprintf("a perspective moved the plane it is"+
			" measured from %d times", moved))
		// AND A DISTANCE OF NOTHING IS NOT A SCENE.
		transform.TfPerspective(m3, 0)
		transform.TfIdentity3(acc3)
		same := true
		for j := int32(0); j < 16; j++ {
			if port.CellsAt(m3, j) != port.CellsAt(acc3, j) {
				same = false
			}
		}
		ok(same, "a perspective of nothing was not the identity")
		ok(transform.TfFar() == 65536*65536,
			"the fourth column's scale was not 65536 squared")
		ok(transform.TfCells3() == 16 && port.CellsLen(m3) == 16,
			"a 4x4 was not sixteen numbers")
	}

	// A PROJECTIVE MATRIX IS THE SAME MAP SCALED. Every cell negated is
	// the same transform -- the numerator and the denominator both change
	// sign and the quotient does not -- SO THE DIVISION HAS TO FOLD BOTH
	// SIGNS. An arithmetic that rounded on the sign of the numerator alone
	// would put the two versions of one matrix a unit apart.
	{
		apart := 0
		p2 := port.NewCells()
		flip := port.NewCells()
		for k := int32(0); k < 16; k++ {
			transform.TfPerspective(m3, 12800+k*2311)
			transform.TfRotate3(acc3, 32768, 65536, -20000, k*971-7000)
			transform.TfThen3(tmp3, acc3, m3)
			port.CellsDrop(flip, 0)
			for j := int32(0); j < 16; j++ {
				port.CellsPush(flip, -port.CellsAt(tmp3, j))
			}
			for x := int32(-9000); x <= 9000; x += 2311 {
				for y := int32(-9000); y <= 9000; y += 3119 {
					transform.TfProject(pt, tmp3, x, y)
					transform.TfProject(p2, flip, x, y)
					if port.CellsLen(pt) != port.CellsLen(p2) {
						apart++
						continue
					}
					for i := int32(0); i < port.CellsLen(pt); i++ {
						if port.CellsAt(pt, i) != port.CellsAt(p2, i) {
							apart++
						}
					}
				}
			}
		}
		ok(apart == 0, fmt.Sprintf("a matrix and its negation were not the"+
			" same map %d times", apart))
	}

	// AND A POINT WHOSE w IS NOTHING HAS NO PLACE ON THE PAGE. It sits in
	// the viewer's own plane, where the projection has no answer -- so the
	// answer is NO POINT rather than the origin, which is a place and a
	// wrong one. Moving content down the z axis by exactly the perspective
	// distance is how to arrive there.
	{
		wrong := 0
		// UP TO 1024 PIXELS, which is where the exactness runs out: the
		// stored reciprocal is rounded, so `d` times it is back within
		// half of `d` of the scale it came from, and half of 65536 layout
		// units is the last one that vanishes in the division that
		// follows. Past there a point in the viewer's plane comes out very
		// far away rather than nowhere, which is recorded in the README
		// and is past where anyone puts a perspective.
		for d := int32(6400); d <= 65536; d += 3137 {
			transform.TfTranslate3(m3, 0, 0, d)
			transform.TfPerspective(acc3, d)
			transform.TfThen3(tmp3, m3, acc3)
			if port.CellsAt(tmp3, 15) != 0 {
				wrong++
			}
			// It is not flattenable either: six numbers scaled by nothing
			// are not a map.
			if transform.TfAffine(tmp3) != 0 {
				wrong++
			}
			for x := int32(-8000); x <= 8000; x += 3371 {
				transform.TfProject(pt, tmp3, x, x/3)
				if port.CellsLen(pt) != 0 {
					wrong++
				}
			}
		}
		ok(wrong == 0, fmt.Sprintf("a point in the viewer's own plane was"+
			" given a place %d times", wrong))
	}

	// AND A SHORT TAPE IS NOT A 4x4 EITHER.
	{
		short := port.NewCells()
		port.CellsPush(short, 65536)
		transform.TfProject(pt, short, 100, 200)
		empty := port.CellsLen(pt) == 0
		transform.TfIdentity3(acc3)
		transform.TfThen3(tmp3, short, acc3)
		empty = empty && port.CellsLen(tmp3) == 0
		transform.TfThen3(tmp3, acc3, short)
		empty = empty && port.CellsLen(tmp3) == 0
		transform.TfAround3(tmp3, m3, spare3, short, 10, 20)
		empty = empty && port.CellsLen(tmp3) == 0
		transform.TfFlatten(m, short)
		empty = empty && port.CellsLen(m) == 0
		transform.TfLift(m3, short)
		ok(empty && port.CellsLen(m3) == 0 && transform.TfAffine(short) == 0,
			"a tape too short to be a 4x4 was treated as one")
	}

	// ------------------- §6's reference box and §5's origin (D764)
	//
	// FIVE KEYWORDS ARE TWO ANSWERS. §6's second used-value mapping says that
	// an element WITH a CSS layout box -- which is everything nome has --
	// reads `fill-box` as `content-box` and `stroke-box` and `view-box` as
	// `border-box`. So the initial value, `view-box`, is the BORDER box.
	{
		laid := int32(1)
		ok(transform.TfBoxUsed(transform.TfBoxInitial(), laid) ==
			transform.TfBorderBox(),
			"the initial reference box is not the border box")
		ok(transform.TfBoxUsed(transform.TfFillBox(), laid) ==
			transform.TfContentBox() &&
			transform.TfBoxUsed(transform.TfStrokeBox(), laid) ==
				transform.TfBorderBox(),
			"an SVG keyword does not used-value away")
		ok(transform.TfBoxUsed(transform.TfContentBox(), laid) ==
			transform.TfContentBox() &&
			transform.TfBoxUsed(transform.TfBorderBox(), laid) ==
				transform.TfBorderBox(),
			"a CSS keyword did not survive the mapping")
		// Two answers and no others, over all five keywords.
		for b := int32(0); b < transform.TfBoxes(); b++ {
			u := transform.TfBoxUsed(b, laid)
			ok(u == transform.TfContentBox() || u == transform.TfBorderBox(),
				"an element with a layout box got a bounding box")
		}
		// AND THE OTHER MAPPING RUNS THE OTHER WAY, for an element with no
		// layout box at all: `content-box` becomes `fill-box`, `border-box`
		// becomes `stroke-box`, and `view-box` -- inside an SVG viewport --
		// stays what it is.
		ok(transform.TfBoxUsed(transform.TfContentBox(), 0) ==
			transform.TfFillBox() &&
			transform.TfBoxUsed(transform.TfBorderBox(), 0) ==
				transform.TfStrokeBox(),
			"a CSS keyword does not become a bounding box")
		ok(transform.TfBoxUsed(transform.TfViewBox(), 0) ==
			transform.TfViewBox(),
			"view-box moved for an element with no layout box")
		// The two mappings are inverses on the four keywords they touch.
		for _, b := range []int32{transform.TfContentBox(),
			transform.TfBorderBox()} {
			ok(transform.TfBoxUsed(transform.TfBoxUsed(b, 0), 1) == b,
				"the two mappings are not inverses")
		}
		// FIVE DISTINCT KEYWORDS, all under the count.
		seenBox := map[int32]bool{}
		for _, b := range []int32{transform.TfContentBox(),
			transform.TfBorderBox(), transform.TfFillBox(),
			transform.TfStrokeBox(), transform.TfViewBox()} {
			ok(!seenBox[b], "two reference-box keywords share a number")
			ok(b >= 0 && b < transform.TfBoxes(),
				"a reference-box keyword is outside the count")
			seenBox[b] = true
		}
		// A TABLE IS THE BORDER EDGE OF A BOX THE AUTHOR NEVER WROTE, for
		// both keywords -- which is why `content-box` on a table is not a
		// content box.
		for _, b := range []int32{transform.TfContentBox(),
			transform.TfBorderBox(), transform.TfViewBox()} {
			ok(transform.TfBoxEdge(b, 1, 1) == transform.TfBorderBox(),
				"a table's reference box is not a border box")
			ok(transform.TfBoxWrapper(b, 1, 1) == 1,
				"a table's reference box is its own")
			ok(transform.TfBoxWrapper(b, 1, 0) == 0,
				"a box that is not a table's went to a wrapper")
		}
		ok(transform.TfBoxEdge(transform.TfContentBox(), 1, 0) ==
			transform.TfContentBox(),
			"content-box on something that is not a table moved")
		// And an element with no layout box has neither edge: the edge
		// question answers the bounding box the used value named.
		ok(transform.TfBoxEdge(transform.TfContentBox(), 0, 0) ==
			transform.TfFillBox() &&
			transform.TfBoxWrapper(transform.TfContentBox(), 0, 1) == 0,
			"an element with no layout box was given an edge")
	}

	// §5's KEYWORDS ARE PERCENTAGES, and the offset is from the TOP LEFT
	// corner of the reference box rather than from the page.
	{
		whole := transform.TfOrgWhole()
		// A PERCENTAGE IS IN HUNDREDTHS, as `nome.background`'s are: the
		// number matters and not only its ratio to itself, because a caller
		// writes `50%` as 5000 and a module that meant whole per cent would
		// put the origin fifty boxes away.
		ok(whole == 10000, "a percentage is not in hundredths")
		ok(transform.TfOrgOffset(boxW, 3333, 0) !=
			transform.TfOrgOffset(boxW, 3300, 0),
			"a third of a box is a whole number of per cent")
		ok(transform.TfOrgPercent(transform.TfOrgLeft()) == 0 &&
			transform.TfOrgPercent(transform.TfOrgTop()) == 0,
			"left and top are not 0%")
		ok(transform.TfOrgPercent(transform.TfOrgRight()) == whole &&
			transform.TfOrgPercent(transform.TfOrgBottom()) == whole,
			"right and bottom are not 100%")
		ok(transform.TfOrgPercent(transform.TfOrgCenter()) == whole/2,
			"center is not 50%")
		ok(transform.TfOrgHorizontal(transform.TfOrgTop()) == 0 &&
			transform.TfOrgHorizontal(transform.TfOrgBottom()) == 0,
			"a vertical keyword is horizontal")
		ok(transform.TfOrgHorizontal(transform.TfOrgLeft()) == 1 &&
			transform.TfOrgHorizontal(transform.TfOrgCenter()) == 1,
			"a horizontal keyword is vertical")
		// A PERCENTAGE IS OF THE BOX'S OWN SIZE ON ITS OWN AXIS, and a
		// length is added to it -- which is how `calc(50% + 10px)` arrives.
		ok(transform.TfOrgOffset(boxW, whole/2, 0) == boxW/2,
			"50% of the width is not half the width")
		ok(transform.TfOrgOffset(boxH, whole, 0) == boxH,
			"100% of the height is not the height")
		ok(transform.TfOrgOffset(boxW, whole/2, 640) == boxW/2+640,
			"a length is not added to a percentage")
		ok(transform.TfOrgOffset(boxW, 0, -640) == -640,
			"a negative origin was clamped")
		// AND THE REFERENCE BOX ADDS ITS OWN OFFSET, which is §6's last
		// sentence: the origin `tf-around` wants is the box's near edge plus
		// the offset inside it, and the two are not one number.
		ok(transform.TfOrgAt(boxX, boxW, whole/2, 0) == boxX+boxW/2,
			"the origin is not the box's edge plus the offset")
		ok(transform.TfOrgAt(boxY, boxH, 0, 0) == boxY,
			"an origin of 0% is not the box's near edge")
		ok(transform.TfOrgAt(boxX, boxW, whole/2, 0) !=
			transform.TfOrgOffset(boxW, whole/2, 0),
			"a box at the page's corner would hide the offset")
		// THE MIDDLE OF THE BOX IS WHAT THE CORPUS TRANSFORMS ABOUT, so the
		// two answers agree with the numbers its cases are written with.
		ok(transform.TfOrgAt(boxX, boxW, whole/2, 0) == boxX+boxW/2 &&
			transform.TfOrgAt(boxY, boxH, whole/2, 0) == boxY+boxH/2,
			"the default origin is not the middle of the box")
		// AN OMITTED SECOND VALUE IS THE MIDDLE AND AN OMITTED THIRD IS
		// NOTHING, which are two different absences.
		ok(transform.TfOrgFill(transform.TfOrgUnsaid(), 1) == whole/2,
			"a missing second value is not center")
		ok(transform.TfOrgFill(transform.TfOrgUnsaid(), 2) == whole/2,
			"a missing value with two written is not center")
		ok(transform.TfOrgFill(transform.TfOrgUnsaid(), 3) == 0,
			"a missing third value is not 0px")
		ok(transform.TfOrgFill(transform.TfOrgSaid(), 1) == 0,
			"a value that was written was filled in")
		// And the initial used value: the middle of the box here, the top
		// left corner for an SVG element with no layout box.
		ok(transform.TfOrgInitial(1) == whole/2,
			"the initial origin is not 50%")
		ok(transform.TfOrgInitial(0) == 0,
			"the initial origin for an element with no layout box is not 0")
	}

	// ------------------------------- and what the vendored specification says
	for _, c := range []struct {
		file  string
		says  string
		times int
	}{
		// TWICE: the property definition and the index of properties that
		// closes the document, which is a copy of it.
		{"test/transform/css-transforms-1.html",
			"content-box|border-box|fill-box|stroke-box|view-box", 2},
		// The two used-value mappings, which run in opposite directions.
		{"test/transform/css-transforms-1.html",
			"ForSVGelementswithoutassociatedCSSlayoutbox,theusedvaluefor" +
				"content-boxisfill-boxandforborder-boxisstroke-box", 1},
		{"test/transform/css-transforms-1.html",
			"ForelementswithassociatedCSSlayoutbox,theusedvaluefor" +
				"fill-boxiscontent-boxandforstroke-boxandview-boxis" +
				"border-box", 1},
		// SAID TWICE, once under each keyword -- which is the whole reason
		// `content-box` on a table is a border box.
		{"test/transform/css-transforms-1.html",
			"Thereferenceboxofatableistheborderboxofitstablewrapperbox," +
				"notitstablebox", 2},
		{"test/transform/css-transforms-1.html",
			"Areferenceboxaddsanadditionaloffsettotheoriginspecifiedby" +
				"thetransform-originproperty", 1},
		// §5's percentages, its corner, and its two defaults.
		{"test/transform/css-transforms-1.html",
			"Apercentageforthehorizontaloffsetisrelativetothewidthofthe" +
				"referencebox", 1},
		// ALSO TWICE, and this pair is the specification's own doing: the
		// sentence is said once under `<length-percentage>` and once under
		// `<length>`, which is why `tf-org-offset` takes both and adds them.
		{"test/transform/css-transforms-1.html",
			"Thevalueforthehorizontalandverticaloffsetrepresentanoffset" +
				"fromthetopleftcornerofthereferencebox", 2},
		{"test/transform/css-transforms-1.html",
			"Ifonlyonevalueisspecified,thesecondvalueisassumedtobecenter",
			1},
		{"test/transform/css-transforms-1.html",
			"Ifoneortwovaluesarespecified,thethirdvalueisassumedtobe0px",
			1},
		{"test/transform/css-transforms-1.html",
			"Computesto100%forthehorizontalposition", 1},
		{"test/transform/css-transforms-1.html",
			"ForSVGelementswithoutassociatedCSSlayoutboxtheinitialused" +
				"valueis00", 1},
	} {
		raw, err := os.ReadFile(filepath.Join(repo, c.file))
		if err != nil {
			ok(false, "the vendored "+c.file+" is missing")
			continue
		}
		flat := strings.Join(strings.Fields(stripTags(string(raw))), "")
		short := c.says
		if len(short) > 44 {
			short = short[:44] + "..."
		}
		ok(strings.Count(flat, c.says) == c.times,
			c.file+" no longer says `"+short+"` "+
				strconv.Itoa(c.times)+" times")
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


// stripTags is the crudest possible HTML reader and is enough: the sentences
// this gate looks for are prose, and the tags around them become spaces which
// the squeeze then removes. A `>` with no tag open is a CHARACTER, since a
// specification writes `&lt;length-percentage>` with the `<` escaped and the
// `>` not.
func stripTags(in string) string {
	out := make([]byte, 0, len(in))
	depth := 0
	for i := 0; i < len(in); i++ {
		switch in[i] {
		case '<':
			depth++
			out = append(out, ' ')
		case '>':
			if depth > 0 {
				depth--
				out = append(out, ' ')
			} else {
				out = append(out, '>')
			}
		default:
			if depth == 0 {
				out = append(out, in[i])
			}
		}
	}
	return unescape(string(out))
}

// unescape turns the entities and the typographic apostrophes back into the
// characters they stand for. `&amp;` is done LAST, because doing it first
// would turn `&amp;lt;` into `<`.
func unescape(in string) string {
	for _, p := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"},
		{"&quot;", "\""}, {"&#39;", "'"}, {"&#x27;", "'"},
		{"’", "'"}, {"‘", "'"}, {"&#8217;", "'"},
		{"&amp;", "&"}} {
		in = strings.ReplaceAll(in, p[0], p[1])
	}
	return in
}
