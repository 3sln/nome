// What a destination array says, and which of its parameters may be null.
//
// ISO 32000-1 §12.3.2's Table 151. Two halves: the arrays written and compared
// byte for byte, and the table's own rows read back out of the vendored extract
// -- the parameter counts, and `/FitR`'s silence about `null`.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/dest"
	"nome/port"
)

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
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}
	bytesOf := func(cs *port.Cells) string {
		out := make([]byte, 0, port.CellsLen(cs))
		for i := int32(0); i < port.CellsLen(cs); i++ {
			out = append(out, byte(port.CellsAt(cs, i)))
		}
		return string(out)
	}
	params := func(vs ...int32) *port.Cells {
		c := port.NewCells()
		for _, v := range vs {
			port.CellsPush(c, v)
		}
		return c
	}
	array := func(page, kind int32, vs ...int32) string {
		out := port.NewCells()
		dest.DsArray(out, page, kind, params(vs...))
		return bytesOf(out)
	}

	kept := dest.DsKept()

	// ------------------------------------------------ the eight arrays
	//
	// The coordinates are layout units and come out in default user space:
	// 2560 units is 30, 4224 is 49.5 (D759, D760).
	ok(array(4, dest.DsXyz(), 2560, 4224, 2) == "[4 0 R /XYZ 30 49.5 2]",
		"an /XYZ destination is not page, name, left, top, zoom")
	ok(array(4, dest.DsFit()) == "[4 0 R /Fit]",
		"a /Fit destination takes no parameters")
	ok(array(4, dest.DsFith(), 4224) == "[4 0 R /FitH 49.5]",
		"a /FitH destination takes one")
	ok(array(4, dest.DsFitv(), 2560) == "[4 0 R /FitV 30]",
		"and a /FitV takes one")
	ok(array(4, dest.DsFitr(), 2560, 4224, 8704, 5440) ==
		"[4 0 R /FitR 30 49.5 102 63.75]",
		"a /FitR destination takes four")
	ok(array(4, dest.DsFitb()) == "[4 0 R /FitB]", "a /FitB takes none")
	ok(array(4, dest.DsFitbh(), 4224) == "[4 0 R /FitBH 49.5]",
		"a /FitBH takes one")
	ok(array(4, dest.DsFitbv(), 2560) == "[4 0 R /FitBV 30]",
		"and a /FitBV takes one")

	// ---------------------------------------------- and `null` for a kept one
	//
	// `A null value for any of the parameters left, top, or zoom specifies that
	// the current value of that parameter shall be retained unchanged.`
	ok(array(1, dest.DsXyz(), kept, 4224, kept) ==
		"[1 0 R /XYZ null 49.5 null]",
		"a kept parameter is not written as null")
	ok(array(1, dest.DsFith(), kept) == "[1 0 R /FitH null]",
		"a kept /FitH top is not null")
	// AND THE EXTRA PARAMETERS ARE IGNORED: a caller that hands four numbers
	// to a /Fit gets a /Fit, because the count is the table's and not the
	// arena's length.
	ok(array(1, dest.DsFit(), 2560, 4224, 8704, 5440) == "[1 0 R /Fit]",
		"a /Fit wrote parameters it does not have")

	// THE ZOOM IS A FACTOR AND IS NOT CONVERTED, which is the array's one
	// asymmetry: `left` and `top` are lengths in user space, and a zoom of 2 is
	// twice actual size in any unit.
	ok(array(1, dest.DsXyz(), 0, 0, 1) == "[1 0 R /XYZ 0 0 1]",
		"a zoom of 1 was scaled like a length")
	ok(dest.DsIsZoom(dest.DsXyz(), 2) == 1, "the third /XYZ parameter is not the zoom")
	ok(dest.DsIsZoom(dest.DsXyz(), 1) == 0, "the second one is")
	ok(dest.DsIsZoom(dest.DsFitr(), 2) == 0, "a /FitR parameter is a zoom")

	// A ZOOM OF ZERO *IS* A NULL: `A zoom value of 0 has the same meaning as a
	// null value.` The one place a number and an absence agree.
	ok(dest.DsZoomKept(0) == 1, "a zoom of zero does not keep the current one")
	ok(dest.DsZoomKept(kept) == 1, "and neither does a null")
	ok(dest.DsZoomKept(1) == 0, "while a zoom of 1 is a magnification")
	ok(dest.DsZoomKept(-1) == 0, "and so is a negative one, oddly enough")

	// `/FitR`'S FOUR ARE NOT NULLABLE, which the table says by saying nothing.
	for i := int32(0); i < 4; i++ {
		ok(dest.DsNullable(dest.DsFitr(), i) == 0,
			fmt.Sprintf("/FitR's parameter %d is nullable", i))
	}
	for _, k := range []int32{dest.DsXyz(), dest.DsFith(), dest.DsFitv(),
		dest.DsFitbh(), dest.DsFitbv()} {
		ok(dest.DsNullable(k, 0) == 1, "a coordinate is not nullable")
	}
	// And a parameter a kind does not have is not nullable either, which is
	// the same answer for a different reason.
	ok(dest.DsNullable(dest.DsFit(), 0) == 0, "/Fit has a nullable parameter")
	ok(dest.DsNullable(dest.DsFith(), 1) == 0, "/FitH has a second one")

	// ------------------------------- and what the vendored extract says
	raw, err := os.ReadFile(repo + "/test/pdf/iso32000-extract.txt")
	if err != nil {
		fmt.Printf("  FAIL the extract is missing: %v\n", err)
		os.Exit(1)
	}
	text := string(raw)
	from := strings.Index(text, "Table 151 –  Destination syntax")
	if from < 0 {
		fmt.Println("  FAIL the extract no longer holds Table 151")
		os.Exit(1)
	}
	// Each row begins `[ page /Name ... ]`, and the extract breaks words across
	// line ends, so the rows are matched with the spaces squeezed out.
	squeezed := strings.Join(strings.Fields(text[from:]), "")
	for _, c := range []struct {
		row  string
		kind int32
		n    int32
	}{
		{"[page/XYZlefttopzoom]", dest.DsXyz(), 3},
		{"[page/Fit]", dest.DsFit(), 0},
		{"[page/FitHtop]", dest.DsFith(), 1},
		{"[page/FitVleft]", dest.DsFitv(), 1},
		{"[page/FitRleftbottomrighttop]", dest.DsFitr(), 4},
		{"[page/FitB]", dest.DsFitb(), 0},
		{"[page/FitBHtop]", dest.DsFitbh(), 1},
		{"[page/FitBVleft]", dest.DsFitbv(), 1},
	} {
		ok(strings.Contains(squeezed, c.row),
			"Table 151 no longer has the row "+c.row)
		ok(dest.DsParams(c.kind) == c.n,
			fmt.Sprintf("%s takes %d parameters here and %d there",
				c.row, dest.DsParams(c.kind), c.n))
	}
	// AND THE `null` SENTENCES: FIVE, one per nullable kind, and `/FitR`'s row
	// has none. Counted rather than located, because the rows wrap and a
	// sentence may sit three lines below the row it belongs to -- and counted
	// because the count is the claim: five sentences for five nullable kinds
	// means none of them is shared and the eighth row is the silent one.
	//
	// `/XYZ`'s covers THREE PARAMETERS IN ONE SENTENCE (`any of the parameters
	// left, top, or zoom`), so five sentences cover eight nullable parameters,
	// which is why they are counted as sentences and the parameters are
	// asserted through `ds-nullable` above.
	sentences := strings.Count(squeezed, "Anullvaluefor")
	ok(sentences == 5,
		fmt.Sprintf("Table 151 has %d `A null value for` sentences, not 5",
			sentences))
	ok(strings.Contains(squeezed, "Anullvalueforanyoftheparametersleft,top,orzoom"),
		"/XYZ's null sentence no longer covers all three")
	ok(strings.Contains(squeezed, "Azoomvalueof0hasthesamemeaningasanullvalue"),
		"the extract no longer says a zoom of 0 is a null")
	// The silence: no `null` sentence names `bottom` or `right`, which are
	// `/FitR`'s own two parameters and nobody else's.
	ok(!strings.Contains(squeezed, "Anullvalueforbottom") &&
		!strings.Contains(squeezed, "Anullvalueforright"),
		"the extract now allows a null in /FitR")

	total := pass + fail
	fmt.Printf("  dest: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
