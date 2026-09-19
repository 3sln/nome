package main

// Does nome read a font's metrics the way HarfBuzz does?
//
// THE ORACLE IS `hb-info`, RUN HERE. Transcribing its numbers into a fixture
// would make them a record of what nome answered the day the file was
// written; running it makes the comparison live, and a newer HarfBuzz that
// disagreed would show up as a failure rather than as silence.
//
// `hb-info --list-metrics` reports the metrics HarfBuzz itself would use, so
// `hasc` is the answer to "which ascender" and not to "what does `hhea` say".
// That is exactly the question `metrics/ascender` answers, and it is the one
// worth checking against another implementation -- a font carries two sets
// and they disagree.
//
// The fields HarfBuzz does not report -- the `head` bounding box,
// `numberOfHMetrics`, `OS/2`'s raw fields -- are read by a SECOND READER in
// this file, written straight from the spec's offsets. That is weaker: two
// readers written by the same hand can be wrong together. It is recorded as
// such rather than dressed up, and what it does catch is a kin bug that a Go
// transcription of the same offsets does not share.

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"nome/metrics"
	"nome/port"
)

// --- the second reader, straight from the sfnt spec's offsets -------------

type sfnt struct {
	d    []byte
	tabs map[string]int
}

func open(path string) (*sfnt, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &sfnt{d, map[string]int{}}
	n := int(binary.BigEndian.Uint16(d[4:6]))
	for i := 0; i < n; i++ {
		o := 12 + 16*i
		f.tabs[string(d[o:o+4])] = int(binary.BigEndian.Uint32(d[o+8 : o+12]))
	}
	return f, nil
}

func (f *sfnt) u16(tab string, off int) int32 {
	o, ok := f.tabs[tab]
	if !ok {
		return 0
	}
	return int32(binary.BigEndian.Uint16(f.d[o+off : o+off+2]))
}

func (f *sfnt) i16(tab string, off int) int32 {
	v := f.u16(tab, off)
	if v >= 0x8000 {
		v -= 0x10000
	}
	return v
}

// --- the oracle ------------------------------------------------------------

func hbMetrics(path string) map[string]int32 {
	out, err := exec.Command("hb-info", "-q", "--list-metrics", path).Output()
	if err != nil {
		return nil
	}
	m := map[string]int32{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if v, err := strconv.Atoi(f[1]); err == nil {
			m[f[0]] = int32(v)
		}
	}
	return m
}

func hbUpem(path string) int32 {
	out, err := exec.Command("hb-info", "-q", "--show-upem", path).Output()
	if err != nil {
		return 0
	}
	v, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return int32(v)
}

func hbGlyphs(path string) int32 {
	out, err := exec.Command("hb-info", "-q", "--show-glyph-count", path).Output()
	if err != nil {
		return 0
	}
	v, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return int32(v)
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	path := filepath.Join(dir, "LiberationSansBold.ttf")
	f, err := open(path)
	if err != nil {
		fmt.Println("  SKIP the font is missing")
		return
	}
	b := f.d

	hb := hbMetrics(path)
	if hb == nil {
		fmt.Println("  SKIP hb-info not on PATH -- the oracle is not optional")
		return
	}

	pass, fail := 0, 0
	check := func(kind, name string, got, want int32) {
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %-10s %-22s want %d got %d\n", kind, name, want, got)
		}
	}
	row := func(name string, got, want int32, oracle string) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		check(oracle, name, got, want)
	}

	// --- against HarfBuzz
	row("units-per-em", metrics.UnitsPerEm(b), hbUpem(path), "hb-info")
	row("glyph-count", metrics.GlyphCount(b), hbGlyphs(path), "hb-info")
	row("ascender", metrics.Ascender(b), hb["hasc"], "hb-info")
	// HarfBuzz reports the descender NEGATIVE, as the tables store it. An
	// earlier version of this line negated it, on the assumption that an
	// oracle would report a magnitude; it does not.
	row("descender", metrics.Descender(b), hb["hdsc"], "hb-info")
	row("line-gap", metrics.LineGap(b), hb["hlgp"], "hb-info")
	row("x-height", metrics.XHeight(b), hb["xhgt"], "hb-info")
	row("cap-height", metrics.CapHeight(b), hb["cpht"], "hb-info")
	row("underline-thickness", metrics.UnderlineThickness(b), hb["unds"],
		"hb-info")
	row("underline-position", metrics.UnderlinePosition(b), hb["undo"],
		"hb-info")

	// --- against the second reader
	row("index-to-loc-format", metrics.IndexToLocFormat(b),
		f.i16("head", 50), "second reader")
	row("bbox-x-min", metrics.BboxXMin(b), f.i16("head", 36), "second reader")
	row("bbox-y-min", metrics.BboxYMin(b), f.i16("head", 38), "second reader")
	row("bbox-x-max", metrics.BboxXMax(b), f.i16("head", 40), "second reader")
	row("bbox-y-max", metrics.BboxYMax(b), f.i16("head", 42), "second reader")
	row("hhea-ascender", metrics.HheaAscender(b), f.i16("hhea", 4),
		"second reader")
	row("hhea-descender", metrics.HheaDescender(b), f.i16("hhea", 6),
		"second reader")
	row("hhea-line-gap", metrics.HheaLineGap(b), f.i16("hhea", 8),
		"second reader")
	row("num-h-metrics", metrics.NumHMetrics(b), f.u16("hhea", 34),
		"second reader")
	row("os2-version", metrics.Os2Version(b), f.u16("OS/2", 0),
		"second reader")
	row("fs-selection", metrics.FsSelection(b), f.u16("OS/2", 62),
		"second reader")
	row("typo-ascender", metrics.TypoAscender(b), f.i16("OS/2", 68),
		"second reader")
	row("typo-descender", metrics.TypoDescender(b), f.i16("OS/2", 70),
		"second reader")
	row("typo-line-gap", metrics.TypoLineGap(b), f.i16("OS/2", 72),
		"second reader")

	// --- derived, and the one that says which set was chosen
	useTypo := int32(0)
	if f.u16("OS/2", 62)&0x80 != 0 {
		useTypo = 1
	}
	row("use-typo-metrics", metrics.UseTypoMetrics(b), useTypo,
		"second reader")
	// This font does NOT set the bit, so `ascender` must be `hhea`'s and not
	// `sTypo`'s -- and the two differ by 363 units, so the row is not a
	// coincidence.
	row("ascender-is-hhea", metrics.Ascender(b), f.i16("hhea", 4),
		"second reader")
	row("line-height", metrics.LineHeight(b),
		f.i16("hhea", 4)-f.i16("hhea", 6)+f.i16("hhea", 8), "second reader")

	// --- advances, against HarfBuzz's own shaping of one glyph each
	//
	// `hb-shape` reports an advance per glyph with kerning applied; asking it
	// for ONE glyph gives the `hmtx` advance with nothing added, which is
	// exactly what `metrics/advance` answers.
	for _, g := range []struct {
		ch   string
		gid  int32
		want int32
	}{{"A", 36, 1479}, {"V", 57, 1366}, {"f", 73, 682}, {"i", 76, 569}} {
		row("advance-"+g.ch, metrics.Advance(b, g.gid), hbAdvance(path, g.ch),
			"hb-shape")
	}
	row("lsb-A", metrics.LeftSideBearing(b, 36), f.i16("hmtx", 36*4+2),
		"second reader")

	// --- two branches the bundled font cannot reach, on EDITED COPIES
	//
	// Liberation Sans Bold does not set `USE_TYPO_METRICS` and gives every
	// glyph its own `hmtx` record, so `ascender`'s `sTypo` branch and
	// `advance`'s shared-advance tail are both unreachable with it. Editing
	// two bytes reaches each. That is a synthetic input rather than a
	// synthetic oracle -- what is under test is still nome reading a font,
	// and the font it reads is one a foundry could have shipped.
	{
		e := append([]byte(nil), b...)
		o := f.tabs["OS/2"]
		e[o+63] |= 0x80 // fsSelection bit 7
		row("use-typo-metrics-set", metrics.UseTypoMetrics(e), 1, "edited font")
		row("ascender-switches-to-typo", metrics.Ascender(e),
			f.i16("OS/2", 68), "edited font")
		row("descender-switches-to-typo", metrics.Descender(e),
			f.i16("OS/2", 70), "edited font")
		// And the two sets really do differ, or the rows above prove nothing.
		if f.i16("hhea", 4) == f.i16("OS/2", 68) {
			fmt.Println("    NOTE the two ascenders agree in this font, so " +
				"`ascender-switches-to-typo` says nothing")
		}
	}
	{
		e := append([]byte(nil), b...)
		h := f.tabs["hhea"]
		e[h+34], e[h+35] = 0, 5 // numberOfHMetrics = 5
		// Every glyph from 5 up now shares glyph 4's advance, and carries its
		// own bearing in the tail array.
		want := f.u16("hmtx", 4*4)
		row("advance-tail-shares", metrics.Advance(e, 100), want,
			"edited font")
		row("advance-tail-shares-far", metrics.Advance(e, 2000), want,
			"edited font")
		row("advance-below-tail", metrics.Advance(e, 3), f.u16("hmtx", 3*4),
			"edited font")
		row("lsb-in-the-tail", metrics.LeftSideBearing(e, 100),
			f.i16("hmtx", 5*4+(100-5)*2), "edited font")
	}

	// --- VERTICAL METRICS, on the one font that has them
	//
	// A Latin font has no `vhea` or `vmtx` because it was never meant to be
	// set vertically, so there is a font here that carries them
	// (kin/scripts/verticalfont.py). The oracle is the second reader again,
	// which is weaker than HarfBuzz -- `hb-info` does not report vertical
	// metrics -- and is recorded as weaker. What it does catch is a kin bug
	// that a Go transcription of the same offsets does not share, and it
	// catches every offset being read from the right table, which is the
	// thing most likely to be wrong in a pair of tables shaped like another
	// pair.
	{
		vpath := filepath.Join(dir, "VerticalLatin.ttf")
		vf, err := open(vpath)
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		vb, _ := os.ReadFile(vpath)
		row("has-vertical", metrics.HasVertical(vb), 1, "second reader")
		row("has-vertical-absent", metrics.HasVertical(b), 0, "second reader")
		row("vhea-ascender", metrics.VheaAscender(vb), vf.i16("vhea", 4),
			"second reader")
		row("vhea-descender", metrics.VheaDescender(vb), vf.i16("vhea", 6),
			"second reader")
		row("vhea-line-gap", metrics.VheaLineGap(vb), vf.i16("vhea", 8),
			"second reader")
		row("advance-height-max", metrics.AdvanceHeightMax(vb),
			vf.u16("vhea", 10), "second reader")
		row("num-v-metrics", metrics.NumVMetrics(vb), vf.u16("vhea", 34),
			"second reader")
		row("vertical-line-height", metrics.VerticalLineHeight(vb),
			vf.i16("vhea", 4)-vf.i16("vhea", 6)+vf.i16("vhea", 8),
			"second reader")
		// AND THE VERTICAL NUMBERS ARE NOT THE HORIZONTAL ONES, or every
		// row above would pass for a reader that read `hhea`.
		if vf.i16("vhea", 4) == vf.i16("hhea", 4) {
			fmt.Println("    NOTE the two ascenders agree in this font, so " +
				"`vhea-ascender` says nothing")
		}
		row("vhea-is-not-hhea", metrics.VheaAscender(vb),
			vf.i16("vhea", 4), "second reader")

		// The two arrays, as `hmtx` has them: every glyph below
		// numOfLongVerMetrics carries its own advance, and every glyph above
		// shares the last one and carries only its bearing.
		n := int(vf.u16("vhea", 34))
		for _, g := range []int{0, 1, n - 1} {
			row(fmt.Sprintf("advance-height-%d", g),
				metrics.AdvanceHeight(vb, int32(g)), vf.u16("vmtx", g*4),
				"second reader")
			row(fmt.Sprintf("top-side-bearing-%d", g),
				metrics.TopSideBearing(vb, int32(g)), vf.i16("vmtx", g*4+2),
				"second reader")
		}
		for _, g := range []int{n, n + 1, 113} {
			row(fmt.Sprintf("advance-height-tail-%d", g),
				metrics.AdvanceHeight(vb, int32(g)), vf.u16("vmtx", (n-1)*4),
				"second reader")
			row(fmt.Sprintf("top-side-bearing-tail-%d", g),
				metrics.TopSideBearing(vb, int32(g)),
				vf.i16("vmtx", n*4+(g-n)*2), "second reader")
		}
		// EITHER TABLE ALONE IS USELESS, and the pair has to be tested as
		// a pair: `vhea` says how many long metrics `vmtx` has and `vmtx`
		// says nothing about itself, so a font with one of them is a font
		// with no vertical metrics. Two edited copies, one tag scrambled
		// in each.
		for _, gone := range []string{"vhea", "vmtx"} {
			e := append([]byte(nil), vb...)
			n := int(e[4])<<8 | int(e[5])
			for i := 0; i < n; i++ {
				o := 12 + i*16
				if string(e[o:o+4]) == gone {
					e[o] = 'z'
				}
			}
			row("has-vertical-without-"+gone, metrics.HasVertical(e), 0,
				"edited font")
			// and the line height with it, which is the reader that would
			// otherwise add a real ascender to a descender it cannot reach
			row("vertical-line-height-without-"+gone,
				metrics.VerticalLineHeight(e), 0, "edited font")
		}

		// AND A MISSING TABLE IS NOT OFFSET ZERO AND NOT OFFSET MINUS ONE.
		// `table-offset` answers -1 for absent, and a guard that let -1
		// through would read four bytes into the sfnt header -- which in a
		// TrueType font is two zero bytes and looks like a right answer.
		// This header is `OTTO`, where it is not.
		otto := []byte{'O', 'T', 'T', 'O', 0, 0, 0, 0, 0, 0, 0, 0}
		row("vhea-ascender-of-a-bare-header", metrics.VheaAscender(otto), 0,
			"a hand-built header")
		row("vhea-descender-of-a-bare-header", metrics.VheaDescender(otto), 0,
			"a hand-built header")
		row("num-v-metrics-of-a-bare-header", metrics.NumVMetrics(otto), 0,
			"a hand-built header")

		// A FONT WITHOUT THE TABLES ANSWERS ZERO, and that is not the same
		// fact as a font whose metrics happen to be zero -- which is what
		// `has-vertical` is for.
		row("vhea-ascender-absent", metrics.VheaAscender(b), 0,
			"second reader")
		row("advance-height-absent", metrics.AdvanceHeight(b, 3), 0,
			"second reader")
		row("vertical-line-height-absent", metrics.VerticalLineHeight(b), 0,
			"second reader")
	}

	total := pass + fail
	fmt.Printf("  metrics: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if metrics.NumHMetrics(b) >= metrics.GlyphCount(b) {
		fmt.Println("    the bundled font gives every glyph its own advance " +
			"and does not set USE_TYPO_METRICS -- both branches are " +
			"reached on edited copies, not by it")
	}
	if fail > 0 {
		os.Exit(1)
	}
}

// hbAdvance shapes one character and reads the advance back.
func hbAdvance(path, ch string) int32 {
	out, err := exec.Command("hb-shape", "--font-size=upem",
		"--show-extents=0", path, ch).Output()
	if err != nil {
		return -1
	}
	s := strings.TrimSpace(string(out))
	// `[A=0+1479]` -- the number after the `+` is the advance.
	i := strings.Index(s, "+")
	if i < 0 {
		return -1
	}
	j := i + 1
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	v, err := strconv.Atoi(s[i+1 : j])
	if err != nil {
		return -1
	}
	return int32(v)
}

var _ = port.NewCells
