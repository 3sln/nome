package main

// The value serialiser, shared by `bb color`, `bb computed` and
// `bb absolute`.
//
// IT IS ONE FILE AND NOT TWO COPIES because the two gates ask the same
// question from different ends: `bb color` parses a bare value and `bb
// absolute` reaches one through a document and a cascade, and a colour that
// serialised differently in the two would be a difference in the harness
// pretending to be a difference in the engine. Every rule about how a colour
// is written -- six significant digits, `none` for a missing component, the
// `/ a` that disappears at an alpha of one -- lives here once.

import (
	"fmt"
	"nome/custom"
	"nome/cssvalues"
	"nome/port"
	"nome/propname"
	"strings"
)

// showColor spells the colour `parse-color-range` left in `out`, given the
// kind it answered. The empty string is "not a colour", which is what every
// caller wants to print as its own refusal.
func showColor(out *port.Cells, kind int32) string {
	switch kind {
	case cssvalues.CkCurrent():
		return "currentcolor"
	case cssvalues.CkSpace():
		return space(out)
	case cssvalues.CkRgba():
		r := port.CellsAt(out, 0)
		g := port.CellsAt(out, 1)
		bl := port.CellsAt(out, 2)
		a := port.CellsAt(out, 3)
		// A COLOUR WITH A MISSING COMPONENT IS TOLD BY ITS MASK and no
		// longer by the length of the answer. `hsl()` and `hwb()` now
		// answer the long form whether or not anything is missing,
		// because a colour has to remember the space it was written in
		// for `color-mix(in hsl, …)` to mix it there -- so the flag
		// moved from the shape to the mask, which is what it always
		// meant.
		if port.CellsLen(out) == cssvalues.CmCells() &&
			port.CellsAt(out, 4) != 0 {
			return missing(out)
		}
		if a == cssvalues.AlphaOne() {
			return fmt.Sprintf("rgb(%d, %d, %d)", r, g, bl)
		}
		return fmt.Sprintf("rgba(%d, %d, %d, %s)", r, g, bl, alpha(a))
	}
	return ""
}

// missing spells a colour that has one. Color 4 gives the two halves
// different forms, because a LEGACY colour cannot say `none` at all:
//
//	rgb(128 none none)  ->  color(srgb 0.50196078 none none)
//	hsl(120 80% none)   ->  hsl(120 80% none)
//
// sRGB is written from the bytes themselves -- 0.50196078 is 128/255, and
// `rgb(20% none none)` gives 0.2, which is 51/255 exactly -- so nothing has
// to be kept for it. hsl and hwb are written from their own components,
// which is why those two spaces carry them out of the parser.
func missing(out *port.Cells) string {
	mask := port.CellsAt(out, 4)
	space := port.CellsAt(out, 5)
	c0 := port.CellsAt(out, 6)
	c1 := port.CellsAt(out, 7)
	c2 := port.CellsAt(out, 8)
	gone := func(bit int32) bool { return mask&bit != 0 }

	tail := ""
	if gone(cssvalues.CmAlpha()) {
		tail = " / none"
	} else if port.CellsAt(out, 3) != cssvalues.AlphaOne() {
		tail = " / " + alpha(port.CellsAt(out, 3))
	}

	switch space {
	case cssvalues.CmHsl(), cssvalues.CmHwb():
		name, u1, u2 := "hsl", "%", "%"
		if space == cssvalues.CmHwb() {
			name = "hwb"
		}
		return fmt.Sprintf("%s(%s %s %s%s)", name,
			polar(gone(cssvalues.CmFirst()), c0, ""),
			polar(gone(cssvalues.CmSecond()), c1, u1),
			polar(gone(cssvalues.CmThird()), c2, u2), tail)
	}
	return fmt.Sprintf("color(srgb %s %s %s%s)",
		srgb(gone(cssvalues.CmFirst()), port.CellsAt(out, 0)),
		srgb(gone(cssvalues.CmSecond()), port.CellsAt(out, 1)),
		srgb(gone(cssvalues.CmThird()), port.CellsAt(out, 2)), tail)
}

// space spells a colour that is not sRGB. The nine cells are the ones
// `push-space` writes, and the first three are NOT r, g and b -- a lab
// colour has none until there is a conversion, which is exactly what its own
// kind exists to say.
func space(out *port.Cells) string {
	mask := port.CellsAt(out, 4)
	gone := func(bit int32) bool { return mask&bit != 0 }
	// A SPACE PAST `cm-space-first` IS ONE OF `color()`'s TEN, and its
	// name is read out of the packed table the parser matched it in --
	// not out of a second list kept here, which would be a second thing
	// to keep right. `cs-at` and `cs-byte` are public for this.
	if tag := port.CellsAt(out, 5); tag >= cssvalues.CmSpaceFirst() {
		s := tag - cssvalues.CmSpaceFirst()
		var kw strings.Builder
		for i := cssvalues.CsAt(s); i < cssvalues.CsAt(s+1); i++ {
			kw.WriteByte(byte(cssvalues.CsByte(i)))
		}
		return fmt.Sprintf("color(%s %s %s %s%s)", kw.String(),
			sixSig(gone(cssvalues.CmFirst()), port.CellsAt(out, 6)),
			sixSig(gone(cssvalues.CmSecond()), port.CellsAt(out, 7)),
			sixSig(gone(cssvalues.CmThird()), port.CellsAt(out, 8)),
			spaceAlpha(out, gone))
	}
	// A MIX IN hsl OR hwb THAT KEPT A MISSING COMPONENT stays where it
	// was mixed, which is the one case a `color(srgb …)` cannot express:
	// `color-mix(in hsl, hsl(120deg 40% 40% / none), hsl(0deg 40% 40% /
	// none))` is `hsl(60 40% 40% / none)`. Without one it comes out sRGB,
	// and the parser has already converted it -- see `mix-answer`.
	switch port.CellsAt(out, 5) {
	case cssvalues.CmHsl(), cssvalues.CmHwb():
		kw := "hsl"
		if port.CellsAt(out, 5) == cssvalues.CmHwb() {
			kw = "hwb"
		}
		return fmt.Sprintf("%s(%s %s %s%s)", kw,
			sixSig(gone(cssvalues.CmFirst()), port.CellsAt(out, 6)),
			pct(gone(cssvalues.CmSecond()), port.CellsAt(out, 7)),
			pct(gone(cssvalues.CmThird()), port.CellsAt(out, 8)),
			spaceAlpha(out, gone))
	}
	name := "lab"
	switch port.CellsAt(out, 5) {
	case cssvalues.CmLch():
		name = "lch"
	case cssvalues.CmOklab():
		name = "oklab"
	case cssvalues.CmOklch():
		name = "oklch"
	}
	tail := spaceAlpha(out, gone)
	return fmt.Sprintf("%s(%s %s %s%s)", name,
		sixSig(gone(cssvalues.CmFirst()), port.CellsAt(out, 6)),
		sixSig(gone(cssvalues.CmSecond()), port.CellsAt(out, 7)),
		sixSig(gone(cssvalues.CmThird()), port.CellsAt(out, 8)), tail)
}

// pct is `sixSig` with a per cent after it, which is how hsl and hwb write
// their second and third components -- and `none` still has none.
func pct(gone bool, v int32) string {
	if gone {
		return "none"
	}
	return sixSig(false, v) + "%"
}

// spaceAlpha is the ` / a` a non-sRGB colour ends with, which is nothing at
// all when the alpha is one -- `color(srgb 0 0 0 / 1)` computes to
// `color(srgb 0 0 0)`.
func spaceAlpha(out *port.Cells, gone func(int32) bool) string {
	if gone(cssvalues.CmAlpha()) {
		return " / none"
	}
	if port.CellsAt(out, 3) != cssvalues.AlphaOne() {
		return " / " + alpha(port.CellsAt(out, 3))
	}
	return ""
}

// sixSig spells a value at `one` to SIX SIGNIFICANT DIGITS, which is what
// Chrome does and what the corpus therefore states. The corpus alone could
// not settle it: its one revealing row, `lch(10 20 1.28rad)` -> `73.3386`,
// reads equally well as six significant digits or as four decimal places.
// Chrome was asked directly -- `lch(50 123.456789 12.3456789)` computes to
// `lch(50 123.457 12.3457)` and `lab(33.3333333 …)` to `lab(33.3333 …)` --
// and six significant digits is the rule.
//
// WHAT NOME CANNOT MATCH IS BELOW A MILLIONTH, and that is a property of the
// scale rather than of this function. A component is carried at `one`, so
// its resolution is absolute (1e-6) where Chrome's is relative: Chrome
// serialises `lch(10 20 0.001rad)` as `0.0572958` and nome has only
// `0.057296` to serialise. No row in the corpus goes near it; the divergence
// is stated here so that the first one that does is recognised rather than
// puzzled over.
func sixSig(gone bool, v int32) string {
	if gone {
		return "none"
	}
	neg := ""
	if v < 0 {
		neg, v = "-", -v
	}
	one := cssvalues.One()
	// The digits before the point decide how many are left for after it.
	places := 6
	for w := v / one; w > 0; w /= 10 {
		places--
	}
	if places < 0 {
		places = 0
	}
	if places > 6 {
		places = 6
	}
	// Round away the digits that do not fit, half away from zero, then
	// print what is left. Integer arithmetic throughout: the harness is
	// allowed a float by SPEC 7.1 rule 5 and does not need one here.
	drop := int32(1)
	for i := 0; i < 6-places; i++ {
		drop *= 10
	}
	v = (v + drop/2) / drop
	whole, frac := v/(one/drop), v%(one/drop)
	if places == 0 {
		return neg + fmt.Sprintf("%d", whole)
	}
	digits := strings.TrimRight(fmt.Sprintf("%0*d", places, frac), "0")
	if digits == "" {
		return neg + fmt.Sprintf("%d", whole)
	}
	return neg + fmt.Sprintf("%d.%s", whole, digits)
}

// srgb spells one sRGB component as a fraction: the byte over 255, to eight
// decimals, with trailing zeros dropped. 128 is 0.50196078 and 51 is 0.2.
func srgb(gone bool, v int32) string {
	if gone {
		return "none"
	}
	// EIGHT DECIMALS EXACTLY, computed by long division rather than a
	// float: the value wanted is n/255 and every digit of it is an
	// integer operation.
	whole := v / 255
	rem := int64(v % 255)
	digits := ""
	for i := 0; i < 8; i++ {
		rem *= 10
		digits += fmt.Sprintf("%d", rem/255)
		rem %= 255
	}
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		return fmt.Sprintf("%d", whole)
	}
	return fmt.Sprintf("%d.%s", whole, digits)
}

// polar spells an hsl or hwb component, which the corpus writes in the units
// it was given: a hue bare, the other two with a per cent.
func polar(gone bool, v int32, unit string) string {
	if gone {
		return "none"
	}
	return trimNum(v) + unit
}

// trimNum spells a value at `one` as the corpus does: shortest decimal, no
// trailing zeros.
func trimNum(v int32) string {
	neg := ""
	if v < 0 {
		neg, v = "-", -v
	}
	s := fmt.Sprintf("%d.%06d", v/cssvalues.One(), v%cssvalues.One())
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	return neg + s
}

// alpha spells a fixed-point alpha the way the corpus spells it: shortest
// decimal, no trailing zeros, `0` rather than `0.00000`.
func alpha(a int32) string {
	s := fmt.Sprintf("%d.%05d", a/cssvalues.AlphaOne(), a%cssvalues.AlphaOne())
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// initialOf is the property's initial value, as the property table spells it.
//
// A CUSTOM PROPERTY HAS NO INITIAL VALUE. CSS Variables gives it the
// guaranteed-invalid value instead, which is not a value at all -- it makes
// any `var()` reading it fall back or fail. It has no row in the table
// either, so asking would read off the front of it.
func initialOf(row int32) string {
	if custom.CpIsCustom(row) == 1 {
		return "?guaranteed-invalid"
	}
	at, span := propname.InitialAt(row), propname.InitialLen(row)
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteByte(byte(propname.InitialChar(i)))
	}
	return sb.String()
}

// colorRow is the `color` property's row in the property table, which is the
// one property `currentcolor` means something different on (CSS Color 4
// §6.2). Looked up rather than written down: the table is generated and a row
// index is nobody's constant.
var theColorRow = func() int32 {
	nb := []byte("color")
	return propname.PropertyRow(nb, 0, int32(len(nb)))
}()

func colorRow() int32 { return theColorRow }
