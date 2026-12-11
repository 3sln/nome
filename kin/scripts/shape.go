package main

// Does nome turn characters into the same glyphs HarfBuzz does?
//
// THE ORACLE IS `hb-shape` AND THE QUESTION IS GLYPH IDS. Positions are P3.9b;
// this asks only what glyphs come out, which is already three things at once:
// `cmap`, the font-aware normalization, and the GSUB plan.
//
// Every case runs twice -- once through nome and once through `hb-shape` with
// the same script, language and features -- and the two lists must be equal.
// A corpus of strings is not a proof, so the gate also asserts that every
// lookup the plan selects is one this shaper can actually run: a limitation
// that is checked is a limitation, and one that is assumed is a bug waiting.
import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/bidi"
	"nome/cmap"
	"nome/port"
	"nome/shape"
	"nome/textfaces"
	"nome/usedtext"
	"nome/wordcache"
)

type caseRow struct {
	name     string
	font     string // the file under test/fonts, switched by an `@font` line
	script   string // the ISO 15924 tag, as hb-shape wants it
	dir      string // `rtl` from a `Latn:rtl` field, forcing the direction
	lang     string
	features string
	cps      []int32
	line     int
}

func tag(s string) int32 {
	var v int32
	for i := 0; i < 4; i++ {
		c := byte(' ')
		if i < len(s) {
			c = s[i]
		}
		v = v*256 + int32(c)
	}
	return v
}

// langKey is a case's language field as the shaper takes it: the BCP 47 tag
// read as HTML's `lang` is (`ut-language-key`, D1363), which `dflt` passes
// through as itself, so the field means what hb-shape's `--language` does.
func langKey(s string) int32 {
	cells := port.NewCells()
	for _, r := range s {
		port.CellsPush(cells, int32(r))
	}
	return usedtext.UtLanguageKey(cells, 0, port.CellsLen(cells))
}

// otScript is the OpenType tag for an ISO 15924 script code, which for every
// script this corpus has is the same four letters in lower case -- but Lao,
// whose tag is `lao ` (`sc-ot-tag` in kin/script.kin says the same).
func otScript(iso string) int32 {
	if iso == "Laoo" {
		return tag("lao ")
	}
	return tag(strings.ToLower(iso))
}

func readCases(path string) ([]caseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []caseRow
	name := ""
	font := "LiberationSansBold.ttf"
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(s, "#") {
			name = strings.TrimSpace(strings.TrimPrefix(s, "#"))
			continue
		}
		// A FONT IS PART OF A CASE. The rules that ask the font what it has
		// cannot be tested against a font that has everything, so the corpus
		// switches fonts partway through.
		if rest, ok := strings.CutPrefix(s, "@font "); ok {
			font = strings.TrimSpace(rest)
			continue
		}
		if s == "" {
			continue
		}
		fields := strings.Fields(s)
		if len(fields) < 4 {
			return nil, fmt.Errorf("line %d: %q has too few fields", line, s)
		}
		// A SCRIPT FIELD MAY FORCE A DIRECTION: `Latn:rtl` is Latin shaped
		// right to left, which is how a bidi-override or an odd level hands
		// it to the shaper -- `hb-shape --direction=rtl` then shapes it in
		// the script's own direction, the graphemes reversed.
		script, dir, _ := strings.Cut(fields[0], ":")
		row := caseRow{name: name, font: font, script: script, dir: dir,
			lang: fields[1], features: fields[2], line: line}
		for _, w := range fields[3:] {
			v, err := strconv.ParseInt(w, 16, 32)
			if err != nil {
				return nil, fmt.Errorf("line %d: %q is not hex", line, w)
			}
			row.cps = append(row.cps, int32(v))
		}
		out = append(out, row)
	}
	return out, sc.Err()
}

// wanted turns the default feature set plus the case's `+tag`/`-tag` list into
// the set nome's plan asks for. The same string goes to hb-shape unchanged,
// so the two cannot drift.
func wanted(features string, out *port.Cells) {
	shape.ShDefaultFeatures(out)
	if features == "-" {
		return
	}
	for _, f := range strings.Split(features, ",") {
		if f == "" {
			continue
		}
		on := f[0] != '-'
		name := strings.TrimLeft(f, "+-")
		t := tag(name)
		if on {
			found := false
			for i := int32(0); i < port.CellsLen(out); i++ {
				if port.CellsAt(out, i) == t {
					found = true
				}
			}
			if !found {
				port.CellsPush(out, t)
			}
			continue
		}
		var keep []int32
		for i := int32(0); i < port.CellsLen(out); i++ {
			if port.CellsAt(out, i) != t {
				keep = append(keep, port.CellsAt(out, i))
			}
		}
		port.CellsDrop(out, 0)
		for _, v := range keep {
			port.CellsPush(out, v)
		}
	}
}

// harfbuzz shapes a whole GROUP of cases in one process. `hb-shape` reads a
// text file a line at a time and prints one answer per line, so a corpus of
// hundreds of cases costs one fork rather than hundreds -- which is what makes
// it affordable to sweep whole Unicode blocks instead of picking samples.
func harfbuzz(font string, dir string, key string, rows []caseRow) ([][]int32,
	error) {
	first := rows[0]
	path := filepath.Join(dir, "text.txt")
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var runes []rune
		for _, cp := range row.cps {
			runes = append(runes, rune(cp))
		}
		fmt.Fprintln(f, string(runes))
	}
	f.Close()

	args := []string{"--no-glyph-names", "--show-flags",
		"--script=" + first.script, "--language=" + first.lang,
		"--text-file=" + path, font}
	if first.features != "-" {
		args = append([]string{"--features=" + first.features}, args...)
	}
	if first.dir != "" {
		args = append([]string{"--direction=" + first.dir}, args...)
	}
	out, err := exec.Command("hb-shape", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("hb-shape %s: %v", key, err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(rows) {
		return nil, fmt.Errorf("hb-shape %s answered %d lines for %d cases",
			key, len(lines), len(rows))
	}
	answers := make([][]int32, len(rows))
	for i, line := range lines {
		s := strings.TrimSpace(line)
		s = strings.TrimPrefix(s, "[")
		s = strings.TrimSuffix(s, "]")
		if s == "" {
			continue
		}
		for _, w := range strings.Split(s, "|") {
			// `glyph=cluster[@xoffset,yoffset]+advance[#flags]`, with the
			// offsets printed only when they are not zero. The cluster is an
			// index into the input CODE POINTS, which is what nome counts in
			// too, and `#1` is UNSAFE TO BREAK: shaping the text split in
			// front of this glyph would not give what shaping the whole gives.
			unsafe := "0"
			if head, tail, has := strings.Cut(w, "#"); has {
				w = head
				unsafe = tail
			}
			g, rest, ok := strings.Cut(w, "=")
			if !ok {
				return nil, fmt.Errorf("hb-shape said %q", line)
			}
			cl, rest, ok := strings.Cut(rest, "+")
			if !ok {
				return nil, fmt.Errorf("hb-shape said %q", line)
			}
			xo, yo := "0", "0"
			if head, tail, has := strings.Cut(cl, "@"); has {
				cl = head
				xo, yo, _ = strings.Cut(tail, ",")
			}
			var six [6]int32
			for k, field := range []string{g, cl, rest, xo, yo, unsafe} {
				v, err := strconv.Atoi(field)
				if err != nil {
					return nil, fmt.Errorf("hb-shape said %q", line)
				}
				six[k] = int32(v)
			}
			answers[i] = append(answers[i], six[0], six[1], six[2],
				six[3], six[4], six[5])
		}
	}
	return answers, nil
}

// show5 is show without the flag, for comparing a slice with a reshape --
// the flag is not expected to survive a cut, because the lookup that set it
// is exactly the one the cut removed.
func show5(v []int32) string {
	var parts []string
	for i := 0; i+4 < len(v); i += 5 {
		parts = append(parts, fmt.Sprintf("%d=%d+%d@%d,%d", v[i], v[i+1],
			v[i+2], v[i+3], v[i+4]))
	}
	return strings.Join(parts, " ")
}

// show prints a buffer as `glyph=cluster+advance@x,y#unsafe`, six numbers a
// glyph, which is what both sides are compared as.
func show(v []int32) string {
	var parts []string
	for i := 0; i+5 < len(v); i += 6 {
		parts = append(parts, fmt.Sprintf("%d=%d+%d@%d,%d#%d", v[i], v[i+1],
			v[i+2], v[i+3], v[i+4], v[i+5]))
	}
	return strings.Join(parts, " ")
}

// rowsOf prints every cell of every row of a shaped buffer but the ligature
// id (cell 8), which is numbered within the shaping that made it.
func rowsOf(buf *port.Cells) string {
	var parts []string
	for i := int32(0); i < shape.ShBufferLen(buf); i++ {
		var r []string
		for k := int32(0); k < 12; k++ {
			if k == 8 {
				continue
			}
			r = append(r, strconv.Itoa(int(port.CellsAt(buf, i*12+k))))
		}
		parts = append(parts, strings.Join(r, ","))
	}
	return strings.Join(parts, " ")
}

// cmapGlyph is the font's glyph for a code point, through nome's own cmap.
func cmapGlyph(b []byte, cp int32) int32 {
	return cmap.GlyphFor(b, cp)
}

// ligatureFont is the smallest font `sh-cut-free` can read that has one rule:
// a GSUB with `latn` under `liga` and one ligature lookup -- glyph 10 then
// glyph 20 make glyph 30 -- and nothing else. Glyph 20 is ONLY a component,
// which no font in the corpus has: each of theirs that is one is also a
// coverage glyph somewhere, so the component rule could go unread and no
// verdict would move.
func ligatureFont() []byte {
	var g []byte
	u16 := func(v int) { g = append(g, byte(v>>8), byte(v)) }
	tag4 := func(t string) { g = append(g, t...) }
	// GSUB header: version 1.0, then the three list offsets.
	u16(1)
	u16(0)
	u16(10)
	u16(30)
	u16(44)
	// 10: ScriptList, one record `latn` -> Script at +8 from the list.
	u16(1)
	tag4("latn")
	u16(8)
	// 18: Script: default LangSys at +4, no others.
	u16(4)
	u16(0)
	// 22: LangSys: no order, no required feature, one feature (index 0).
	u16(0)
	u16(0xFFFF)
	u16(1)
	u16(0)
	// 30: FeatureList, one record `liga` -> Feature at +8.
	u16(1)
	tag4("liga")
	u16(8)
	// 38: Feature: no params, one lookup (index 0).
	u16(0)
	u16(1)
	u16(0)
	// 44: LookupList, one lookup at +4.
	u16(1)
	u16(4)
	// 48: Lookup: type 4, flags 0, one subtable at +8.
	u16(4)
	u16(0)
	u16(1)
	u16(8)
	// 56: LigatureSubst 1: coverage at +8, one set at +14.
	u16(1)
	u16(8)
	u16(1)
	u16(14)
	// 64: Coverage 1: glyph 10.
	u16(1)
	u16(1)
	u16(10)
	// 70: LigatureSet: one ligature at +4.
	u16(1)
	u16(4)
	// 74: Ligature: glyph 30 from two components, the second glyph 20.
	u16(30)
	u16(2)
	u16(20)
	head := []byte{0, 1, 0, 0, 0, 1, 0, 16, 0, 0, 0, 0}
	head = append(head, "GSUB"...)
	head = append(head, 0, 0, 0, 0, 0, 0, 0, 28)
	n := len(g)
	head = append(head, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	return append(head, g...)
}

// pairFont is LiberationSansBold with its GPOS replaced by one `latn` `kern`
// lookup of two pair subtables (D1628): `one one` moves BOTH glyphs (a
// second value, -100 and -50), so a pair matched there carries the cursor
// past the second `one` and the pair after it never applies -- no font in
// the corpus has a second value on a glyph `sh-solo-free` would pass -- and
// `two two` moves only the first (-70, no second value).
func pairFont(base []byte) []byte {
	g1, g2 := int(cmapGlyph(base, '1')), int(cmapGlyph(base, '2'))
	var g []byte
	u16 := func(v int) { g = append(g, byte(v>>8), byte(v)) }
	tag4 := func(t string) { g = append(g, t...) }
	u16(1)
	u16(0)
	u16(10)
	u16(30)
	u16(44)
	// 10: ScriptList `latn` -> 18: Script -> 22: LangSys, feature 0.
	u16(1)
	tag4("latn")
	u16(8)
	u16(4)
	u16(0)
	u16(0)
	u16(0xFFFF)
	u16(1)
	u16(0)
	// 30: FeatureList `kern` -> 38: Feature, lookup 0.
	u16(1)
	tag4("kern")
	u16(8)
	u16(0)
	u16(1)
	u16(0)
	// 44: LookupList -> 48: Lookup type 2, two subtables at 58 and 84.
	u16(1)
	u16(4)
	u16(2)
	u16(0)
	u16(2)
	u16(10)
	u16(36)
	// 58: PairPos 1, both values: coverage at +20, the set at +12.
	u16(1)
	u16(20)
	u16(4)
	u16(4)
	u16(1)
	u16(12)
	u16(1)
	u16(g1)
	u16(0x10000 - 100)
	u16(0x10000 - 50)
	u16(1)
	u16(1)
	u16(g1)
	// 84: PairPos 1, the first value only: coverage at +18, the set at +12.
	u16(1)
	u16(18)
	u16(4)
	u16(0)
	u16(1)
	u16(12)
	u16(1)
	u16(g2)
	u16(0x10000 - 70)
	u16(1)
	u16(1)
	u16(g2)
	out := append([]byte{}, base...)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	at := len(out)
	n := int(out[4])<<8 | int(out[5])
	for i := 0; i < n; i++ {
		rec := 12 + 16*i
		if string(out[rec:rec+4]) == "GPOS" {
			for k, v := range []int{at, len(g)} {
				out[rec+8+4*k] = byte(v >> 24)
				out[rec+9+4*k] = byte(v >> 16)
				out[rec+10+4*k] = byte(v >> 8)
				out[rec+11+4*k] = byte(v)
			}
		}
	}
	return append(out, g...)
}

// cssWant is `wanted`, and for a list named `css...` the CSS form of it
// (`ff-*`): the marker, then tag and value pairs, `tnum` on, `kern` off for
// `css-kern` -- the form under which a legacy `kern` table is read (D1628).
func cssWant(feats string, out *port.Cells) {
	wanted(feats, out)
	if !strings.HasPrefix(feats, "css") {
		return
	}
	var tags []int32
	for i := int32(0); i < port.CellsLen(out); i++ {
		tags = append(tags, port.CellsAt(out, i))
	}
	port.CellsDrop(out, 0)
	port.CellsPush(out, shape.ShFeatureMarker())
	for _, t := range append(tags, tag("tnum")) {
		v := int32(1)
		if t == tag("kern") && feats == "css-kern" {
			v = 0
		}
		port.CellsPush(out, t)
		port.CellsPush(out, v)
	}
}

// replaceTables is `base` with each named table's directory entry pointed at
// new bytes appended to the file (checksums are not read).
func replaceTables(base []byte, tables map[string][]byte) []byte {
	out := append([]byte{}, base...)
	n := int(out[4])<<8 | int(out[5])
	for _, name := range []string{"GDEF", "GSUB", "GPOS", "kern"} {
		t, ok := tables[name]
		if !ok {
			continue
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		at := len(out)
		for i := 0; i < n; i++ {
			rec := 12 + 16*i
			if string(out[rec:rec+4]) == name {
				for k, v := range []int{at, len(t)} {
					out[rec+8+4*k] = byte(v >> 24)
					out[rec+9+4*k] = byte(v >> 16)
					out[rec+10+4*k] = byte(v >> 8)
					out[rec+11+4*k] = byte(v)
				}
			}
		}
		out = append(out, t...)
	}
	return out
}

// markContextFont is a face (Arimo) whose GSUB is one `latn` `ccmp` chained
// context, format 3 -- input `x`, lookahead `y` then `z`, `x` made `X` by a
// single substitution -- and whose GDEF makes `y` its only mark (D1635).
// `x` starts a context whose next glyph must be a mark, as Arimo's `i` does,
// but this one reaches a glyph further: put together from `xy` and `yz`,
// neither of which fires, `xyz` would keep its `x`.
func markContextFont(base []byte) []byte {
	gx, gy, gz := int(cmapGlyph(base, 'x')), int(cmapGlyph(base, 'y')), int(cmapGlyph(base, 'z'))
	gX := int(cmapGlyph(base, 'X'))
	var g []byte
	u16 := func(v int) { g = append(g, byte(v>>8), byte(v)) }
	tag4 := func(t string) { g = append(g, t...) }
	u16(1)
	u16(0)
	u16(10)
	u16(30)
	u16(44)
	// 10: ScriptList `latn` -> 18: Script -> 22: LangSys, feature 0.
	u16(1)
	tag4("latn")
	u16(8)
	u16(4)
	u16(0)
	u16(0)
	u16(0xFFFF)
	u16(1)
	u16(0)
	// 30: FeatureList `ccmp` -> 38: Feature, lookup 0.
	u16(1)
	tag4("ccmp")
	u16(8)
	u16(0)
	u16(1)
	u16(0)
	// 44: LookupList, two lookups at 50 and 96.
	u16(2)
	u16(6)
	u16(52)
	// 50: Lookup 0, chained context, one subtable at 58.
	u16(6)
	u16(0)
	u16(1)
	u16(8)
	// 58: ChainContextSubst 3: no backtrack, input `x` (78), lookahead `y`
	// (84) and `z` (90), lookup 1 at input 0.
	u16(3)
	u16(0)
	u16(1)
	u16(20)
	u16(2)
	u16(26)
	u16(32)
	u16(1)
	u16(0)
	u16(1)
	for _, c := range []int{gx, gy, gz} {
		u16(1)
		u16(1)
		u16(c)
	}
	// 96: Lookup 1, single substitution, one subtable at 104.
	u16(1)
	u16(0)
	u16(1)
	u16(8)
	// 104: SingleSubst 2: coverage at +8, `x` -> `X`.
	u16(2)
	u16(8)
	u16(1)
	u16(gX)
	u16(1)
	u16(1)
	u16(gx)
	var d []byte
	for _, v := range []int{1, 0, 12, 0, 0, 0, 1, gy, 1, 3} {
		d = append(d, byte(v>>8), byte(v))
	}
	// An empty GPOS (no script, feature or lookup), so no positioning
	// lookup's flags skip `y` and only its being a mark keeps it from solo.
	var p []byte
	for _, v := range []int{1, 0, 10, 12, 14, 0, 0, 0} {
		p = append(p, byte(v>>8), byte(v))
	}
	return replaceTables(base, map[string][]byte{"GSUB": g, "GDEF": d, "GPOS": p})
}

// legacyFont is a face (Arimo) whose legacy `kern` table is one format-0
// pair, `A space` by -100 (D1635): the space is only ever a pair's SECOND
// glyph, which is what moves it past a cut.
func legacyFont(base []byte) []byte {
	ga, gs := int(cmapGlyph(base, 'A')), int(cmapGlyph(base, ' '))
	var k []byte
	for _, v := range []int{0, 1, 0, 20, 1, 1, 6, 0, 0, ga, gs, 0x10000 - 100} {
		k = append(k, byte(v>>8), byte(v))
	}
	return replaceTables(base, map[string][]byte{"kern": k})
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail, cuts, held, logical := 0, 0, 0, 0, 0
	digested := 0
	dbuf := port.NewCells()
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	fonts := map[string][]byte{}
	load := func(name string) []byte {
		if b, seen := fonts[name]; seen {
			return b
		}
		b, err := os.ReadFile(filepath.Join(repo, "test", "fonts", name))
		if err != nil {
			fmt.Printf("  FAIL cannot read %s: %v\n", name, err)
			os.Exit(1)
		}
		fonts[name] = b
		return b
	}
	blob := load("LiberationSansBold.ttf")
	rows, err := readCases(filepath.Join(repo, "test", "shape", "runs.txt"))
	if err == nil {
		for _, row := range rows {
			load(row.font)
		}
	}
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}

	want := port.NewCells()
	lbuf, lnorm, lwork, lplan := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	rbuf, rnorm, rwork, rplan := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	half := port.NewCells()
	buf, norm, work, plan := port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	gsub := shape.ShTable(blob, shape.ShTagGsub())

	// --- the ignorables table, against the UCD ------------------------------
	//
	// Seventeen ranges is small enough to be tempting to write out by hand,
	// and that is exactly the kind of table that is wrong two Unicode
	// versions later without anyone noticing.
	{
		want := make([]bool, 0x110000)
		f, err := os.Open(filepath.Join(repo, "test", "shape",
			"DerivedCoreProperties.txt"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if i := strings.Index(line, "#"); i >= 0 {
				line = line[:i]
			}
			p := strings.Split(line, ";")
			if len(p) < 2 ||
				strings.TrimSpace(p[1]) != "Default_Ignorable_Code_Point" {
				continue
			}
			r := strings.TrimSpace(p[0])
			lo, hi := r, r
			if i := strings.Index(r, ".."); i >= 0 {
				lo, hi = r[:i], r[i+2:]
			}
			a, e1 := strconv.ParseInt(lo, 16, 32)
			b, e2 := strconv.ParseInt(hi, 16, 32)
			if e1 != nil || e2 != nil {
				continue
			}
			for cp := a; cp <= b; cp++ {
				want[cp] = true
			}
		}
		f.Close()
		// And the other column: a mark above U+007F continues a cluster,
		// and so does the zero-width joiner, alone among the format
		// characters.
		mark := make([]bool, 0x110000)
		f2, err := os.Open(filepath.Join(repo, "test", "shape",
			"DerivedGeneralCategory.txt"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		sc2 := bufio.NewScanner(f2)
		sc2.Buffer(make([]byte, 1<<20), 1<<20)
		for sc2.Scan() {
			line := sc2.Text()
			if i := strings.Index(line, "#"); i >= 0 {
				line = line[:i]
			}
			p := strings.Split(line, ";")
			if len(p) < 2 {
				continue
			}
			switch strings.TrimSpace(p[1]) {
			case "Mn", "Mc", "Me":
			default:
				continue
			}
			r := strings.TrimSpace(p[0])
			lo, hi := r, r
			if i := strings.Index(r, ".."); i >= 0 {
				lo, hi = r[:i], r[i+2:]
			}
			a, e1 := strconv.ParseInt(lo, 16, 32)
			b, e2 := strconv.ParseInt(hi, 16, 32)
			if e1 != nil || e2 != nil {
				continue
			}
			for cp := a; cp <= b; cp++ {
				if cp >= 0x80 {
					mark[cp] = true
				}
			}
		}
		f2.Close()
		mark[0x200D] = true

		bad := 0
		for cp := int32(0); cp < 0x110000; cp++ {
			gotIgnorable := shape.ShIgnorable(cp) == 1
			gotContinues := shape.ShContinues(cp) == 1
			if gotIgnorable == want[cp] && gotContinues == mark[cp] {
				pass++
			} else if bad++; bad <= 4 {
				note(fmt.Sprintf("U+%04X: ignorable %v continues %v, want "+
					"%v and %v", cp, gotIgnorable, gotContinues, want[cp],
					mark[cp]))
			}
		}
		if bad > 4 {
			note(fmt.Sprintf("... and %d more", bad-4))
		}
		fmt.Printf("  %d code points against DerivedCoreProperties.txt and "+
			"DerivedGeneralCategory.txt\n", 0x110000)
	}

	// --- every lookup the plans reach is one this shaper runs ---------------
	//
	// The ignore bits and the mark attachment class need GDEF and are P3.9b.
	// If a plan selected a lookup with one set, the shaper would quietly do
	// the wrong thing, so it is an assertion rather than a comment.
	gpos := shape.ShTable(blob, shape.ShTagGpos())
	seen := map[string]bool{}
	for _, row := range rows {
		wanted(row.features, want)
		for _, t := range []struct {
			name  string
			table int32
		}{{"GSUB", gsub}, {"GPOS", gpos}} {
			shape.ShPlan(blob, t.table, otScript(row.script), langKey(row.lang),
				want, plan)
			for i := int32(0); i < port.CellsLen(plan)/3; i++ {
				idx := port.CellsAt(plan, i*3+1)
				key := fmt.Sprintf("%s %d", t.name, idx)
				if seen[key] {
					continue
				}
				seen[key] = true
				flags := shape.ShLookupFlags(blob, t.table, idx)
				if flags&0x10 != 0 {
					note(fmt.Sprintf("%s lookup %d has flags %#x, and the "+
						"mark filtering set is not implemented", t.name, idx,
						flags))
				} else {
					pass++
				}
			}
		}
	}
	fmt.Printf("  %d lookups reached, all runnable\n", len(seen))

	// --- every subtable format in every font is one the shaper implements ---
	//
	// The flags check above asks what the PLAN reaches; this asks what the
	// font contains, because a chaining lookup runs other lookups the plan
	// never names. An unimplemented format is a silent wrong answer, so it
	// is an assertion rather than a comment.
	implemented := map[string]bool{
		"GSUB1.1": true, "GSUB1.2": true, "GSUB2.1": true, "GSUB3.1": true,
		"GSUB4.1": true, "GSUB5.1": true, "GSUB5.2": true, "GSUB5.3": true,
		"GSUB6.1": true, "GSUB6.2": true, "GSUB6.3": true,
		"GSUB8.1": true,
		"GPOS1.1": true, "GPOS1.2": true, "GPOS2.1": true, "GPOS2.2": true,
		"GPOS3.1": true, "GPOS4.1": true, "GPOS5.1": true, "GPOS6.1": true,
		"GPOS7.1": true, "GPOS7.2": true, "GPOS7.3": true, "GPOS8.1": true, "GPOS8.2": true, "GPOS8.3": true,
	}
	kinds := map[string]bool{}
	for name := range fonts {
		b := fonts[name]
		u16 := func(o int32) int32 {
			return int32(b[o])<<8 | int32(b[o+1])
		}
		for _, which := range []struct {
			label string
			tag   int32
		}{{"GSUB", shape.ShTagGsub()}, {"GPOS", shape.ShTagGpos()}} {
			base := shape.ShTable(b, which.tag)
			if base < 0 {
				continue
			}
			ll := base + u16(base+8)
			for i := int32(0); i < u16(ll); i++ {
				lk := ll + u16(ll+2+i*2)
				ty := u16(lk)
				for j := int32(0); j < u16(lk+4); j++ {
					st := lk + u16(lk+6+j*2)
					t, o := ty, st
					if (which.label == "GSUB" && t == 7) ||
						(which.label == "GPOS" && t == 9) {
						t = u16(o + 2)
						o += int32(b[o+4])<<24 | int32(b[o+5])<<16 |
							int32(b[o+6])<<8 | int32(b[o+7])
					}
					kinds[fmt.Sprintf("%s%d.%d", which.label, t, u16(o))] = true
				}
			}
		}
	}
	var unimplemented []string
	for k := range kinds {
		if !implemented[k] {
			unimplemented = append(unimplemented, k)
		}
	}
	sort.Strings(unimplemented)
	if len(unimplemented) > 0 {
		note(fmt.Sprintf("the corpus fonts use %v, which the shaper does not "+
			"implement", unimplemented))
	} else {
		pass++
	}
	fmt.Printf("  %d subtable kinds in the corpus fonts, all implemented\n",
		len(kinds))

	// One hb-shape per (script, language, features) rather than per case.
	dir, err := os.MkdirTemp("", "nome-shape")
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	var keys []string
	groups := map[string][]caseRow{}
	for _, row := range rows {
		k := row.font + "|" + row.script + ":" + row.dir + "|" + row.lang +
			"|" + row.features
		if _, seen := groups[k]; !seen {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], row)
	}
	for _, k := range keys {
		batch := groups[k]
		blob := load(batch[0].font)
		theirs, err := harfbuzz(filepath.Join(repo, "test", "fonts",
			batch[0].font), dir, k, batch)
		if err != nil {
			note(fmt.Sprintf("%v", err))
			continue
		}
		// ONE DIGEST ARENA A BATCH (D1086), as the text pass keeps one a
		// pass: every case below is shaped again through it and must give
		// the same row HarfBuzz printed.
		pd := port.NewCells()
		shape.ShPosDigestStart(pd, 1)
		for i, row := range batch {
			wanted(row.features, want)
			rtl := int32(0)
			if shape.ShScriptDirection(otScript(row.script)) == 1 || row.dir == "rtl" {
				rtl = 1
			}
			// L4 IS THE SHAPER'S, AS IT IS HARFBUZZ'S (B16): a right-to-left
			// case is handed over as written and `nome.shape` substitutes each
			// Bidi_Mirroring_Glyph the font has (and asks `rtlm` for the
			// rest), so both shapers are given the same text.
			cps := port.NewCells()
			for _, cp := range row.cps {
				port.CellsPush(cps, cp)
			}
			src := make([]int32, port.CellsLen(cps))
			for j := range src {
				src[j] = port.CellsAt(cps, int32(j))
			}
			shape.ShShape(blob, cps, otScript(row.script), langKey(row.lang),
				want, buf, norm, work, plan, rtl)
			var got []int32
			for j := int32(0); j < shape.ShBufferLen(buf); j++ {
				got = append(got, shape.ShGlyphAt(buf, j),
					shape.ShClusterAt(buf, j), shape.ShAdvanceAt(buf, j),
					shape.ShXOffsetAt(buf, j), shape.ShYOffsetAt(buf, j),
					shape.ShUnsafeAt(buf, j))
			}
			if show(got) != show(theirs[i]) {
				note(fmt.Sprintf("%s (line %d): %s, HarfBuzz says %s",
					row.name, row.line, show(got), show(theirs[i])))
				continue
			}
			pass++
			shape.ShShapeX(blob, cps, otScript(row.script), langKey(row.lang),
				want, dbuf, norm, work, plan, rtl, pd, 0)
			var dgot []int32
			for j := int32(0); j < shape.ShBufferLen(dbuf); j++ {
				dgot = append(dgot, shape.ShGlyphAt(dbuf, j),
					shape.ShClusterAt(dbuf, j), shape.ShAdvanceAt(dbuf, j),
					shape.ShXOffsetAt(dbuf, j), shape.ShYOffsetAt(dbuf, j),
					shape.ShUnsafeAt(dbuf, j))
			}
			if show(dgot) != show(theirs[i]) {
				note(fmt.Sprintf("%s (line %d), through the lookup digests: %s, HarfBuzz says %s",
					row.name, row.line, show(dgot), show(theirs[i])))
				continue
			}
			digested++

			// STORED LOGICAL, DRAWN VISUAL (bidi S2): `sh-shape-logical`
			// turns a right-to-left run back into logical order, and L2 at
			// level one -- `bd-reorder` over one level per glyph -- has to
			// give back exactly the visual run HarfBuzz printed.
			if rtl == 1 {
				shape.ShShapeLogical(blob, cps, otScript(row.script),
					langKey(row.lang), want, lbuf, lnorm, lwork, lplan, rtl)
				n := shape.ShBufferLen(lbuf)
				glv, order := port.NewCells(), port.NewCells()
				ordered := true
				for j := int32(0); j < n; j++ {
					port.CellsPush(glv, 1)
					if j > 0 && shape.ShClusterAt(lbuf, j) <
						shape.ShClusterAt(lbuf, j-1) {
						ordered = false
					}
				}
				bidi.BdReorder(glv, order, 0, n)
				var vis []int32
				for j := int32(0); j < n; j++ {
					g := port.CellsAt(order, j)
					vis = append(vis, shape.ShGlyphAt(lbuf, g),
						shape.ShClusterAt(lbuf, g), shape.ShAdvanceAt(lbuf, g),
						shape.ShXOffsetAt(lbuf, g), shape.ShYOffsetAt(lbuf, g),
						shape.ShUnsafeAt(lbuf, g))
				}
				if !ordered || show(vis) != show(got) {
					note(fmt.Sprintf("%s (line %d): stored logical and "+
						"reordered gives %s, shaped visual %s", row.name,
						row.line, show(vis), show(got)))
					continue
				}
				logical++
				pass++
			}

			// SHAPE ONCE, SLICE PER LINE -- and the flag says where that is
			// allowed. So for every cut the shaper calls SAFE, shaping the
			// two halves has to give what slicing the whole gives; that is
			// what the flag MEANS, and it is checked rather than assumed.
			for k := int32(1); k < int32(len(src)); k++ {
				if shape.ShCutSafe(buf, k) != 1 {
					held++
					continue
				}
				// D1455: A SYRIAC ALAPH TAKES ITS FORM FROM A LETTER THAT DOES
				// NOT JOIN IT -- `fin2` after waw, `fin3` after dalath -- and
				// HarfBuzz still calls the cut in front of it safe, because
				// it reshapes a piece WITH its pre-context
				// (`hb_buffer_set_pre_context`), which these halves do not
				// have. A slice keeps the whole's glyphs, so nome agrees with
				// HarfBuzz on the flag and on the slice; only the context-free
				// reshape differs.
				if row.script == "Syrc" && src[k] == 0x710 {
					held++
					continue
				}
				fill := func(cells *port.Cells, from, to int) {
					port.CellsDrop(cells, 0)
					for _, cp := range src[from:to] {
						port.CellsPush(cells, cp)
					}
				}
				fill(half, 0, int(k))
				shape.ShShape(blob, half, otScript(row.script), langKey(row.lang),
					want, lbuf, lnorm, lwork, lplan, rtl)
				var left []int32
				for j := int32(0); j < shape.ShBufferLen(lbuf); j++ {
					left = append(left, shape.ShGlyphAt(lbuf, j),
						shape.ShClusterAt(lbuf, j), shape.ShAdvanceAt(lbuf, j),
						shape.ShXOffsetAt(lbuf, j), shape.ShYOffsetAt(lbuf, j))
				}
				fill(half, int(k), len(src))
				shape.ShShape(blob, half, otScript(row.script), langKey(row.lang),
					want, rbuf, rnorm, rwork, rplan, rtl)
				var right []int32
				for j := int32(0); j < shape.ShBufferLen(rbuf); j++ {
					right = append(right, shape.ShGlyphAt(rbuf, j),
						shape.ShClusterAt(rbuf, j)+k,
						shape.ShAdvanceAt(rbuf, j),
						shape.ShXOffsetAt(rbuf, j), shape.ShYOffsetAt(rbuf, j))
				}
				// the whole, split by cluster and keeping the order it has:
				// a right-to-left run puts the later clusters first and the
				// two halves are each ordered the same way.
				var lo, hi []int32
				for j := 0; j+5 < len(got); j += 6 {
					five := got[j : j+5 : j+5]
					if five[1] < k {
						lo = append(lo, five...)
					} else {
						hi = append(hi, five...)
					}
				}
				if show5(lo) != show5(left) || show5(hi) != show5(right) {
					note(fmt.Sprintf("%s (line %d): a safe cut at %d does not "+
						"slice -- whole %s | %s, halves %s | %s", row.name,
						row.line, k, show5(lo), show5(hi), show5(left),
						show5(right)))
					continue
				}
				// and the slice's WIDTH, which is what a line breaker asks
				// for -- computed here by adding up the halves the long way,
				// so `sh-slice-first`, `sh-slice-last` and the advances are
				// checked against something that did not use them.
				sum := func(v []int32) int32 {
					var w int32
					for j := 2; j < len(v); j += 5 {
						w += v[j]
					}
					return w
				}
				n := int32(len(src))
				if shape.ShSliceWidth(buf, 0, k) != sum(lo) ||
					shape.ShSliceWidth(buf, k, n) != sum(hi) {
					note(fmt.Sprintf("%s (line %d): the slice at %d measures "+
						"%d and %d, the glyphs measure %d and %d", row.name,
						row.line, k, shape.ShSliceWidth(buf, 0, k),
						shape.ShSliceWidth(buf, k, n), sum(lo), sum(hi)))
					continue
				}
				cuts++
				pass += 2
			}
		}
	}
	// --- a run shaped a word at a time (D1097) -------------------------------
	//
	// `nome.wordcache` cuts a run in front of each run of spaces after a word
	// and shapes the pieces apart, through a cache, where `sh-cut-free` says
	// no lookup reaches across the space. So first the verdict, against
	// `kin/scripts`-independent arithmetic: these were read off each font
	// with fontTools (every lookup the default plan and its contexts reach,
	// the rules `sh-cut-free` states), and each 0 names why.
	{
		verdicts := []struct {
			font, script string
			cp           int32
			want         int32
		}{
			{"LiberationSansBold.ttf", "latn", 0x20, 1}, // kerns `A space` with no second value
			{"LiberationSansBold.ttf", "latn", 0x2019, 1},
			{"LiberationSansBold.ttf", "latn", 0x2C, 1},
			{"LiberationSansBold.ttf", "latn", 0x2E9, 0}, // a ccmp ligature component (GSUB 3)
			{"LiberationSansBold.ttf", "latn", 0x2E5, 0}, // a ccmp ligature's first glyph
			{"LiberationSansBold.ttf", "latn", 0x41, 0},  // a mark base (GPOS 26)
			{"LiberationSansBold.ttf", "latn", 0x301, 0}, // a mark (GPOS 26)
			{"LiberationSansBold.ttf", "hebr", 0x20, 0},  // skipped by GPOS 3's flags 7
			{"LiberationSansBold.ttf", "grek", 0x20, 1},
			{"LiberationSansBold.ttf", "arab", 0x20, 0}, // a joining script is never cut
			{"SubsetLatin.ttf", "latn", 0x20, 1},
			{"ContextPosLatin.ttf", "latn", 0x20, 0}, // a glyph of a GPOS 7.1 rule, `l space l`
			{"ContextPosLatin.ttf", "latn", 0x71, 0}, // `q`: a GPOS 7.2 class rule may name any glyph
			{"VerticalLatin.ttf", "latn", 0x20, 1},
			{"LookupsLatin.ttf", "latn", 0x20, 1},
			{"LookupsLatin.ttf", "latn", 0x61, 0},         // a chained rule's glyph (GSUB 3)
			{"LookupsLatin.ttf", "latn", 0x69, 0},         // only a ligature component (GSUB 6)
			{"NotoSansArabicSubset.ttf", "latn", 0x20, 0}, // a mark base (GPOS 2)
		}
		dflt := port.NewCells()
		shape.ShDefaultFeatures(dflt)
		for _, v := range verdicts {
			b := load(v.font)
			g := cmapGlyph(b, v.cp)
			got := shape.ShCutFree(b, tag(v.script), shape.ShTagDfltLang(),
				dflt, g)
			if got != v.want {
				note(fmt.Sprintf("sh-cut-free %s %s U+%04X: %d, want %d",
					v.font, v.script, v.cp, got, v.want))
				continue
			}
			pass++
		}
		lig := ligatureFont()
		for _, v := range []struct{ g, want int32 }{
			{20, 0}, // a component
			{10, 0}, // the coverage glyph
			{30, 1}, // the ligature itself, which no rule reads
			{21, 1},
		} {
			if got := shape.ShCutFree(lig, tag("latn"),
				shape.ShTagDfltLang(), dflt, v.g); got != v.want {
				note(fmt.Sprintf("sh-cut-free, one ligature, glyph %d: %d, "+
					"want %d", v.g, got, v.want))
				continue
			}
			pass++
		}
		fmt.Printf("  %d cut verdicts against the fonts' lookups, 4 against "+
			"a one-ligature font\n", len(verdicts))
	}

	// Then THE ROWS THEMSELVES: every case, three times over with each cut
	// character between and around the copies, shaped whole and shaped by
	// `wc-shape-run` -- cold, and again through the cache it filled -- must
	// give the same rows in every cell but a ligature's id (cell 8, numbered
	// within the shaping that made it). A cut character the verdict refuses
	// is shaped whole, so it must agree too; one it allows is where a wrong
	// verdict, a lost pair or a lost flag would show.
	{
		caches := map[string]*port.Cells{}
		acaches := map[string]*port.Cells{}
		wbuf, ubuf, unit := port.NewCells(), port.NewCells(), port.NewCells()
		part, pbuf, ebuf := port.NewCells(), port.NewCells(), port.NewCells()
		appended := 0
		wpd := port.NewCells()
		shape.ShPosDigestStart(wpd, 1)
		compared, hits := 0, 0
		for _, row := range rows {
			blob := load(row.font)
			wanted(row.features, want)
			rtl := int32(0)
			if shape.ShScriptDirection(otScript(row.script)) == 1 || row.dir == "rtl" {
				rtl = 1
			}
			for _, cut := range []int32{0x20, 0x2E9, 0x41, 0x69} {
				key := fmt.Sprintf("%s|%x", row.font, cut)
				if caches[key] == nil {
					caches[key] = port.NewCells()
				}
				wc := caches[key]
				if acaches[key] == nil {
					acaches[key] = port.NewCells()
				}
				awc := acaches[key]
				text := port.NewCells()
				for _, c := range append(append(append(append(append(
					[]int32{cut}, row.cps...), cut), row.cps...), cut, cut),
					append(row.cps, cut)...) {
					port.CellsPush(text, c)
				}
				shape.ShShapeLogicalX(blob, text, otScript(row.script),
					langKey(row.lang), want, buf, norm, work, plan, rtl, wpd, 0)
				whole := rowsOf(buf)
				for round := 0; round < 2; round++ {
					before := wordcache.WcUnits(wc)
					wordcache.WcShapeRun(blob, 0, text, otScript(row.script),
						langKey(row.lang), want, wbuf, norm, work, plan, rtl, wpd,
						wc, cut, unit, ubuf)
					if round == 1 && wordcache.WcUnits(wc) == before &&
						before > 0 {
						hits++
					}
					if got := rowsOf(wbuf); got != whole {
						note(fmt.Sprintf("%s (line %d), cut at U+%04X, %s: "+
							"word by word %s, whole %s", row.name, row.line,
							cut, []string{"cold", "cached"}[round], got,
							whole))
						continue
					}
					compared++
					pass++
				}
				// D1104: `wc-shape-append` -- the units copied once, straight
				// into a paragraph's buffer -- against `sh-append` of the run
				// shaped whole, onto a buffer already holding three glyphs
				// (attachments move by them), at character 5 (clusters move),
				// each character its own size (one of them none) over an em of
				// 1000, in face 1; cold and through its own cache.
				sizes := port.NewCells()
				for i := int32(0); i < 5+port.CellsLen(text); i++ {
					v := int32(1536 + 256*(i%3))
					if i%7 == 6 {
						v = 0
					}
					port.CellsPush(sizes, v)
				}
				for round := 0; round < 2; round++ {
					port.CellsDrop(pbuf, 0)
					port.CellsDrop(ebuf, 0)
					for g := int32(0); g < 3; g++ {
						for k := int32(0); k < 12; k++ {
							v := int32(0)
							if k == 0 {
								v = 7 + g
							}
							if k == 1 {
								v = g
							}
							if k == 6 {
								v = -1
							}
							port.CellsPush(pbuf, v)
							port.CellsPush(ebuf, v)
						}
					}
					wordcache.WcShapeAppend(blob, 0, text, otScript(row.script),
						langKey(row.lang), want, part, norm, work, plan, rtl, wpd,
						awc, cut, unit, ubuf, pbuf, 5, sizes, 1000, 1)
					shape.ShAppend(ebuf, buf, 5, sizes, 1000, 1)
					if got, exp := rowsOf(pbuf), rowsOf(ebuf); got != exp {
						note(fmt.Sprintf("%s (line %d), cut at U+%04X, %s: "+
							"appended a word at a time %s, whole %s", row.name,
							row.line, cut, []string{"cold", "cached"}[round],
							got, exp))
						continue
					}
					appended++
					pass++
				}
			}
		}
		fmt.Printf("  %d runs shaped a word at a time against whole, %d of "+
			"them wholly from the cache\n", compared, hits)
		fmt.Printf("  %d appended a word at a time into a paragraph against "+
			"whole (D1104)\n", appended)
	}

	// D1628 (B21 ST9): A UNIT OF SOLO CHARACTERS PUT TOGETHER FROM ITS PAIRS
	// (`wc-compose`) must be the unit shaped whole -- on every face the repo
	// has (test/fonts and the bundled faces), under four scripts and five
	// feature lists (two of them CSS lists, where a legacy `kern` table is
	// read). Each face's solo set (`sh-solo-free` over a sweep of
	// Latin, Greek, Cyrillic, punctuation and arrows) gives seeded words of 1
	// to 9 of its characters, which must compose (answer 1) and agree with
	// `sh-shape-logical-x` row for row; and NEAR MISSES -- a solo word with
	// one character of the face that is not solo put in it -- must not
	// compose, and `wc-shape-run` (cold and cached) must still agree with the
	// whole. Then the verdict the analysis exists for: Inter's `frac` is a
	// chained context whose first input is a digit (`1/2` becomes a
	// fraction), so under `frac` its digits are not solo, while under the
	// default features they are -- and `12/34` agrees either way.
	{
		var faces []string
		for _, dir := range []string{filepath.Join(repo, "test", "fonts"),
			filepath.Join(repo, "host", "go", "resources", "fonts")} {
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				n := e.Name()
				if strings.HasSuffix(n, ".ttf") || strings.HasSuffix(n, ".otf") {
					faces = append(faces, filepath.Join(dir, n))
				}
			}
		}
		sort.Strings(faces)
		var sweep []int32
		for _, r := range [][2]int32{{0x20, 0x7E}, {0xA0, 0x24F}, {0x370, 0x3FF},
			{0x400, 0x45F}, {0x2010, 0x205E}, {0x2190, 0x21FF}} {
			for c := r[0]; c <= r[1]; c++ {
				sweep = append(sweep, c)
			}
		}
		seed := uint32(1628)
		rnd := func(n int) int {
			seed = seed*1664525 + 1013904223
			return int((seed >> 8) % uint32(n))
		}
		sbuf, wbuf2, ubuf2, unit2 := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		swant := port.NewCells()
		composed, misses, solos, faceN := 0, 0, 0, 0
		for _, path := range faces {
			b, err := os.ReadFile(path)
			if err != nil {
				fmt.Printf("  FAIL cannot read %s: %v\n", path, err)
				os.Exit(1)
			}
			faceN++
			name := filepath.Base(path)
			for _, sc := range []string{"latn", "grek", "cyrl", "zyyy"} {
				for _, feats := range []string{"-", "tnum", "frac,-kern", "css", "css-kern"} {
					wanted(feats, swant)
					if strings.HasPrefix(feats, "css") {
						// A CSS feature list (`ff-*`): the marker, then tag and
						// value pairs -- where a legacy `kern` table is read.
						var tags []int32
						for i := int32(0); i < port.CellsLen(swant); i++ {
							tags = append(tags, port.CellsAt(swant, i))
						}
						port.CellsDrop(swant, 0)
						port.CellsPush(swant, shape.ShFeatureMarker())
						for _, t := range append(tags, tag("tnum")) {
							v := int32(1)
							if t == tag("kern") && feats == "css-kern" {
								v = 0
							}
							port.CellsPush(swant, t)
							port.CellsPush(swant, v)
						}
					}
					pd, wc := port.NewCells(), port.NewCells()
					shape.ShPosDigestStart(pd, 1)
					ctx := wordcache.WcContextOf(wc, 0, tag(sc), shape.ShTagDfltLang(), 0, 0x20, swant, 1)
					var safe, unsafe []int32
					for _, c := range sweep {
						if cmapGlyph(b, c) <= 0 {
							continue
						}
						if shape.ShSoloFree(b, tag(sc), shape.ShTagDfltLang(), swant, c) == 1 {
							safe = append(safe, c)
						} else {
							unsafe = append(unsafe, c)
						}
					}
					solos += len(safe)
					word := func(cs []int32) *port.Cells {
						w := port.NewCells()
						for _, c := range cs {
							port.CellsPush(w, c)
						}
						return w
					}
					whole := func(w *port.Cells) string {
						shape.ShShapeLogicalX(b, w, tag(sc), shape.ShTagDfltLang(), swant, buf, norm, work, plan, 0, pd, 0)
						return rowsOf(buf)
					}
					for i := 0; len(safe) > 0 && i < 24; i++ {
						var cs []int32
						for k := 0; k < 1+rnd(9); k++ {
							cs = append(cs, safe[rnd(len(safe))])
						}
						w := word(cs)
						exp := whole(w)
						if wordcache.WcCompose(b, 0, w, tag(sc), shape.ShTagDfltLang(), swant, sbuf, norm, work, plan, 0, pd, wc, ctx) != 1 {
							note(fmt.Sprintf("%s %s %s: solo word %q did not compose", name, sc, feats, string(runesOf(cs))))
							continue
						}
						if got := rowsOf(sbuf); got != exp {
							note(fmt.Sprintf("%s %s %s: %q from its pairs %s, whole %s", name, sc, feats, string(runesOf(cs)), got, exp))
							continue
						}
						composed++
						pass++
					}
					for i := 0; len(safe) > 0 && len(unsafe) > 0 && i < 8; i++ {
						var cs []int32
						for k := 0; k < 1+rnd(6); k++ {
							cs = append(cs, safe[rnd(len(safe))])
						}
						at := rnd(len(cs) + 1)
						cs = append(cs[:at], append([]int32{unsafe[rnd(len(unsafe))]}, cs[at:]...)...)
						w := word(cs)
						exp := whole(w)
						if wordcache.WcCompose(b, 0, w, tag(sc), shape.ShTagDfltLang(), swant, sbuf, norm, work, plan, 0, pd, wc, ctx) != 0 {
							note(fmt.Sprintf("%s %s %s: near miss %q composed", name, sc, feats, string(runesOf(cs))))
							continue
						}
						ok := true
						for round := 0; round < 2; round++ {
							wordcache.WcShapeRun(b, 0, w, tag(sc), shape.ShTagDfltLang(), swant, wbuf2, norm, work, plan, 0, pd, wc, 0x20, unit2, ubuf2)
							if got := rowsOf(wbuf2); got != exp {
								note(fmt.Sprintf("%s %s %s: near miss %q word by word %s, whole %s", name, sc, feats, string(runesOf(cs)), got, exp))
								ok = false
							}
						}
						if ok {
							misses++
							pass++
						}
					}
				}
			}
		}
		// The verdict: a digit that IS a contextual lookup's first input.
		inter := load("InterVariable.ttf")
		for _, v := range []struct {
			feats string
			want  int32
		}{{"-", 1}, {"frac", 0}} {
			wanted(v.feats, swant)
			got := shape.ShSoloFree(inter, tag("latn"), shape.ShTagDfltLang(), swant, '1')
			if got != v.want {
				note(fmt.Sprintf("sh-solo-free Inter %s `1`: %d, want %d", v.feats, got, v.want))
				continue
			}
			pd, wc := port.NewCells(), port.NewCells()
			shape.ShPosDigestStart(pd, 1)
			w := port.NewCells()
			for _, c := range "12/34" {
				port.CellsPush(w, int32(c))
			}
			shape.ShShapeLogicalX(inter, w, tag("latn"), shape.ShTagDfltLang(), swant, buf, norm, work, plan, 0, pd, 0)
			exp := rowsOf(buf)
			wordcache.WcShapeRun(inter, 0, w, tag("latn"), shape.ShTagDfltLang(), swant, wbuf2, norm, work, plan, 0, pd, wc, 0x20, unit2, ubuf2)
			if got := rowsOf(wbuf2); got != exp {
				note(fmt.Sprintf("Inter %s `12/34` through the cache %s, whole %s", v.feats, got, exp))
				continue
			}
			pass += 2
		}
		// And the pair that carries the cursor past its second glyph.
		pf := pairFont(load("LiberationSansBold.ttf"))
		dflt := port.NewCells()
		shape.ShDefaultFeatures(dflt)
		for _, v := range []struct {
			cp   int32
			want int32
		}{{'1', 0}, {'2', 1}} {
			if got := shape.ShSoloFree(pf, tag("latn"), shape.ShTagDfltLang(), dflt, v.cp); got != v.want {
				note(fmt.Sprintf("sh-solo-free, a second value, %c: %d, want %d", v.cp, got, v.want))
				continue
			}
			pass++
		}
		for _, text := range []string{"111", "1111 11", "222 2222", "12112"} {
			pd, wc := port.NewCells(), port.NewCells()
			shape.ShPosDigestStart(pd, 1)
			w := port.NewCells()
			for _, c := range text {
				port.CellsPush(w, int32(c))
			}
			shape.ShShapeLogicalX(pf, w, tag("latn"), shape.ShTagDfltLang(), dflt, buf, norm, work, plan, 0, pd, 0)
			exp := rowsOf(buf)
			wordcache.WcShapeRun(pf, 0, w, tag("latn"), shape.ShTagDfltLang(), dflt, wbuf2, norm, work, plan, 0, pd, wc, 0x20, unit2, ubuf2)
			if got := rowsOf(wbuf2); got != exp {
				note(fmt.Sprintf("a second value, %q through the cache %s, whole %s", text, got, exp))
				continue
			}
			pass++
		}
		fmt.Printf("  %d solo words composed from their pairs and %d near misses shaped whole, "+
			"over %d faces (%d solo verdicts; D1628)\n", composed, misses, faceN, solos)
	}

	// D1635 (B21 ST20): A CSS RUN IS CUT WHERE THE LEGACY `kern` TABLE IS NOT
	// READ. `sh-cut-free` refused every face with a legacy `kern` table under
	// a CSS feature list; it now refuses only where `sh-apply-legacy` reads
	// the table (`kern` on, no GPOS `kern` for the script) and a pair of it
	// names the cut glyph with a value. And a format-3 context whose next
	// glyph must be a GDEF mark no longer stops its first glyph being solo
	// (Arimo's `ccmp`: `i` and `j` turn dotless before a mark above).
	//
	// THE ROWS: on every face of the repo, four scripts, five feature lists
	// (two CSS lists, `kern` on and off), seeded runs of two to five words
	// of the face's solo characters -- a third of them with one character
	// that is not solo put in, combining marks among those -- separated by
	// one or two spaces, and fixed texts that kern against the space (`A A`,
	// `AV  Y.`) or put a mark after `i`/`j`: `wc-shape-run`, cold and through
	// the cache it filled, must equal the run shaped whole. Then the
	// verdicts the change exists for, read off the fonts (a GPOS `kern` for
	// `latn` and none for `zyyy` in Arimo, whose legacy table kerns
	// `A space` by -113), and a font whose context reaches two glyphs past
	// a solo glyph through a mark.
	{
		var faces []string
		for _, dir := range []string{filepath.Join(repo, "test", "fonts"),
			filepath.Join(repo, "host", "go", "resources", "fonts")} {
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				n := e.Name()
				if strings.HasSuffix(n, ".ttf") || strings.HasSuffix(n, ".otf") {
					faces = append(faces, filepath.Join(dir, n))
				}
			}
		}
		sort.Strings(faces)
		var sweep []int32
		for _, r := range [][2]int32{{0x21, 0x7E}, {0xA1, 0x17F}, {0x300, 0x36F},
			{0x391, 0x3C9}, {0x410, 0x44F}, {0x2010, 0x2027}} {
			for c := r[0]; c <= r[1]; c++ {
				sweep = append(sweep, c)
			}
		}
		seed := uint32(1635)
		rnd := func(n int) int {
			seed = seed*1664525 + 1013904223
			return int((seed >> 8) % uint32(n))
		}
		rbuf2, ubuf3, unit3 := port.NewCells(), port.NewCells(), port.NewCells()
		swant := port.NewCells()
		agreed, cutCtx, cssCut, cached := 0, 0, 0, 0
		fixed := []string{"A A", "AV  Y. T", "1 A 2", "i̇ j́", "ij i j", " Ta  ."}
		shapeAgree := func(b []byte, name, sc, feats string, w *port.Cells, wc *port.Cells, pd *port.Cells) bool {
			shape.ShShapeLogicalX(b, w, tag(sc), shape.ShTagDfltLang(), swant, buf, norm, work, plan, 0, pd, 0)
			exp := rowsOf(buf)
			for round := 0; round < 2; round++ {
				before := wordcache.WcUnits(wc)
				wordcache.WcShapeRun(b, 0, w, tag(sc), shape.ShTagDfltLang(), swant, rbuf2, norm, work, plan, 0, pd, wc, 0x20, unit3, ubuf3)
				if got := rowsOf(rbuf2); got != exp {
					var cs []int32
					for i := int32(0); i < port.CellsLen(w); i++ {
						cs = append(cs, port.CellsAt(w, i))
					}
					note(fmt.Sprintf("D1635 %s %s %s: %q %s word by word %s, whole %s", name, sc, feats,
						string(runesOf(cs)), []string{"cold", "cached"}[round], got, exp))
					return false
				}
				if round == 1 && before > 0 && wordcache.WcUnits(wc) == before {
					cached++
				}
			}
			return true
		}
		for _, path := range faces {
			b, err := os.ReadFile(path)
			if err != nil {
				fmt.Printf("  FAIL cannot read %s: %v\n", path, err)
				os.Exit(1)
			}
			name := filepath.Base(path)
			for _, sc := range []string{"latn", "grek", "cyrl", "zyyy"} {
				for _, feats := range []string{"-", "tnum", "frac,-kern", "css", "css-kern"} {
					cssWant(feats, swant)
					if shape.ShCutFree(b, tag(sc), shape.ShTagDfltLang(), swant, cmapGlyph(b, 0x20)) == 1 {
						cutCtx++
						if strings.HasPrefix(feats, "css") {
							cssCut++
						}
					}
					pd, wc := port.NewCells(), port.NewCells()
					shape.ShPosDigestStart(pd, 1)
					var safe, unsafe []int32
					for _, c := range sweep {
						if cmapGlyph(b, c) <= 0 {
							continue
						}
						if shape.ShSoloFree(b, tag(sc), shape.ShTagDfltLang(), swant, c) == 1 {
							safe = append(safe, c)
						} else {
							unsafe = append(unsafe, c)
						}
					}
					var texts [][]int32
					for _, t := range fixed {
						texts = append(texts, []rune(t))
					}
					for i := 0; len(safe) > 0 && i < 10; i++ {
						var cs []int32
						words := 2 + rnd(4)
						for k := 0; k < words; k++ {
							if k > 0 || rnd(4) == 0 {
								for s := 0; s < 1+rnd(2); s++ {
									cs = append(cs, 0x20)
								}
							}
							for c := 0; c < 1+rnd(6); c++ {
								cs = append(cs, safe[rnd(len(safe))])
							}
						}
						if len(unsafe) > 0 && rnd(3) == 0 {
							at := 1 + rnd(len(cs)-1)
							cs = append(cs[:at], append([]int32{unsafe[rnd(len(unsafe))]}, cs[at:]...)...)
						}
						texts = append(texts, cs)
					}
					for _, cs := range texts {
						w := port.NewCells()
						for _, c := range cs {
							port.CellsPush(w, c)
						}
						if shapeAgree(b, name, sc, feats, w, wc, pd) {
							agreed++
							pass++
						}
					}
				}
			}
		}
		// What the change is for: a bundled face's CSS text in a script with
		// a GPOS `kern` is cut, and in one without, where the legacy table
		// kerns the space, is not.
		arimo, err := os.ReadFile(filepath.Join(repo, "host", "go", "resources", "fonts", "Arimo-Regular.ttf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		for _, v := range []struct {
			sc, feats string
			want      int32
		}{{"latn", "css", 1}, {"zyyy", "css", 0}} {
			cssWant(v.feats, swant)
			if got := shape.ShCutFree(arimo, tag(v.sc), shape.ShTagDfltLang(), swant, cmapGlyph(arimo, 0x20)); got != v.want {
				note(fmt.Sprintf("D1635 sh-cut-free Arimo %s %s space: %d, want %d", v.sc, v.feats, got, v.want))
				continue
			}
			pass++
		}
		// Arimo's `ccmp` lookup 4: `i`/`j` (and dotless `i`) then a glyph of
		// a lookahead whose every glyph is a GDEF mark.
		for _, feats := range []string{"-", "css"} {
			cssWant(feats, swant)
			for _, c := range []int32{'i', 'j'} {
				if got := shape.ShSoloFree(arimo, tag("latn"), shape.ShTagDfltLang(), swant, c); got != 1 {
					note(fmt.Sprintf("D1635 sh-solo-free Arimo latn %s %c: %d, want 1", feats, c, got))
					continue
				}
				pass++
			}
		}
		// A context two glyphs long behind a mark: `x` then `y` (made a GDEF
		// mark) then `z` turns `x` into `X`. `x` stays solo -- its next glyph
		// must be a mark -- and `y`, a mark, is not, or `xyz` would be put
		// together from `xy` and `yz`, neither of which fires.
		mf := markContextFont(arimo)
		dflt := port.NewCells()
		shape.ShDefaultFeatures(dflt)
		swant = dflt
		for _, v := range []struct {
			cp   int32
			want int32
		}{{'x', 1}, {'y', 0}, {'z', 1}} {
			if got := shape.ShSoloFree(mf, tag("latn"), shape.ShTagDfltLang(), dflt, v.cp); got != v.want {
				note(fmt.Sprintf("D1635 sh-solo-free, a mark context, %c: %d, want %d", v.cp, got, v.want))
				continue
			}
			pass++
		}
		for _, text := range []string{"xyz", "xy z", "zxyzx", "xyzxyz xyz"} {
			pd, wc := port.NewCells(), port.NewCells()
			shape.ShPosDigestStart(pd, 1)
			w := port.NewCells()
			for _, c := range text {
				port.CellsPush(w, int32(c))
			}
			if shapeAgree(mf, "markContextFont", "latn", "-", w, wc, pd) {
				pass++
			}
		}
		xyz, xpd := port.NewCells(), port.NewCells()
		shape.ShPosDigestStart(xpd, 1)
		for _, c := range "xyz" {
			port.CellsPush(xyz, int32(c))
		}
		shape.ShShapeLogicalX(mf, xyz, tag("latn"), shape.ShTagDfltLang(), dflt, buf, norm, work, plan, 0, xpd, 0)
		if shape.ShGlyphAt(buf, 0) != cmapGlyph(mf, 'X') {
			note("D1635 a mark context: `xyz` did not make `X` -- the fixture no longer fires")
		} else {
			pass++
		}
		// The space only ever second in the legacy table: under `zyyy`, where
		// the table is read, a pair `(A, space)` moves the space, so it is no
		// cut; under `latn` Arimo's GPOS `kern` means the table is not read.
		lf := legacyFont(arimo)
		for _, v := range []struct {
			sc   string
			want int32
		}{{"zyyy", 0}, {"latn", 1}} {
			cssWant("css", swant)
			if got := shape.ShCutFree(lf, tag(v.sc), shape.ShTagDfltLang(), swant, cmapGlyph(lf, 0x20)); got != v.want {
				note(fmt.Sprintf("D1635 sh-cut-free, a legacy (A, space), %s: %d, want %d", v.sc, got, v.want))
				continue
			}
			pass++
			for _, text := range []string{"A A", "AA  BA A", "xA yA"} {
				pd, wc := port.NewCells(), port.NewCells()
				shape.ShPosDigestStart(pd, 1)
				w := port.NewCells()
				for _, c := range text {
					port.CellsPush(w, int32(c))
				}
				if shapeAgree(lf, "legacyFont", v.sc, "css", w, wc, pd) {
					pass++
				}
			}
		}
		if cssCut == 0 {
			note("D1635 no face's space is cut under a CSS feature list")
		} else {
			pass++
		}
		fmt.Printf("  %d runs cut a word at a time against whole over five feature lists, two CSS "+
			"(%d contexts cut, %d of them CSS; %d runs wholly cached; D1635)\n", agreed, cutCtx, cssCut, cached)
	}

	// D1104: `tf-covers-memo`, the text pass's per-character coverage
	// question with an ASCII character's answer kept in the face set's memo,
	// against `tf-covers` -- for every ASCII character in three faces whose
	// coverage differs (a Latin face, an Arabic subset, a Latin subset held
	// to U+0-5F by its `unicode-range`), asked cold and again warm, and in
	// an order that interleaves the faces so a slot shared between two
	// would answer for the wrong one.
	{
		names := []string{"LiberationSansBold.ttf", "NotoSansArabicSubset.ttf",
			"SubsetLatin.ttf"}
		descs := []string{"A;400;normal;normal;", "B;400;normal;normal;",
			"C;400;normal;normal;U+0-5F"}
		var faces [][]byte
		fdesc := ""
		fspan := port.NewCells()
		for i, n := range names {
			faces = append(faces, load(n))
			port.CellsPush(fspan, int32(len(fdesc)))
			port.CellsPush(fspan, int32(len(descs[i])))
			fdesc += descs[i]
		}
		ff, fnm, ftx := port.NewCells(), port.NewCells(), port.NewCells()
		cover, ranges, memo := port.NewCells(), port.NewCells(), port.NewCells()
		textfaces.TfFaceSet(faces, []byte(fdesc), fspan, 4, ff, fnm, ftx,
			cover, ranges, memo)
		asked, differ, yes := 0, 0, map[int32]int{}
		for round := 0; round < 2; round++ {
			for cp := int32(0); cp < 130; cp++ {
				for j := int32(-1); j <= 3; j++ {
					got := textfaces.TfCoversMemo(faces, cover, ranges, memo, j, cp)
					exp := textfaces.TfCovers(faces, cover, ranges, j, cp)
					asked++
					if got != exp {
						differ++
						if differ < 5 {
							note(fmt.Sprintf("face %d U+%04X round %d: memo %d, "+
								"covers %d", j, cp, round, got, exp))
						}
					}
					if exp == 1 {
						yes[j]++
					}
				}
			}
		}
		if differ == 0 && yes[0] > yes[2] && yes[2] > yes[1] {
			pass++
		} else {
			fail++
			fmt.Printf("  FAIL coverage memo: %d of %d differ; covered %v\n",
				differ, asked, yes)
		}
		fmt.Printf("  %d ASCII coverage questions through the memo against "+
			"the cmap (D1104), covered by face %v\n", asked, yes)
	}

	// --- BCP 47 tags to OpenType language systems, against HarfBuzz ---------
	//
	// D1363: test/shape/langtags.txt is HarfBuzz 14.3.1's own answer
	// (`hb_ot_tags_from_script_and_language`, test/shape/langtags-oracle.c)
	// for every subtag and multi-subtag rule in the vendored table, in the
	// places each must and must not match, `-hbot` in each spelling and
	// seeded random tags. nome reads each with `ut-language-key` and lists
	// what `sh-lang-tag` asks for. HarfBuzz trying `dflt` is nome asking for
	// nothing (both then take `dflt`), and a tag whose first byte is no
	// printable ASCII or a lower-case letter -- `-hbot-6d617220`, `1ab` -- is
	// read as `dflt` by decision (kin/usedtext.kin), counted apart.
	{
		f, err := os.Open(filepath.Join(repo, "test", "shape", "langtags.txt"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(f)
		cells := port.NewCells()
		asked, odd, wrong := 0, 0, 0
		for sc.Scan() {
			lang, answer, ok := strings.Cut(sc.Text(), "\t")
			if !ok {
				continue
			}
			var expect []int32
			unreadable := false
			if answer != "-" {
				for _, h := range strings.Split(answer, ",") {
					v, err := strconv.ParseUint(h, 16, 32)
					if err != nil {
						fmt.Printf("  FAIL langtags.txt: %q\n", sc.Text())
						os.Exit(1)
					}
					first := v >> 24
					if first < 0x20 || first > 0x7e || (first >= 'a' && first <= 'z' && v != 0x64666c74) {
						unreadable = true
					}
					if v != 0x64666c74 {
						expect = append(expect, int32(v))
					}
				}
			}
			if unreadable {
				expect = nil
				odd++
			}
			port.CellsDrop(cells, 0)
			for _, r := range lang {
				port.CellsPush(cells, int32(r))
			}
			key := usedtext.UtLanguageKey(cells, 0, port.CellsLen(cells))
			var got []int32
			for k := int32(0); k < 3; k++ {
				t := shape.ShLangTag(key, k)
				if t == 0 {
					break
				}
				got = append(got, t)
			}
			asked++
			if fmt.Sprint(got) == fmt.Sprint(expect) {
				pass++
			} else {
				wrong++
				note(fmt.Sprintf("lang %q: nome %v, HarfBuzz %v", lang, got, expect))
			}
		}
		f.Close()
		fmt.Printf("  %d BCP 47 tags against HarfBuzz's language systems (D1363), "+
			"%d wrong, %d read as dflt by decision\n", asked, wrong, odd)
		if asked < 30000 {
			fmt.Printf("  FAIL only %d language tags\n", asked)
			fail++
		}
	}

	fmt.Printf("  %d cases against hb-shape\n", len(rows))
	fmt.Printf("  %d safe cuts sliced and reshaped, %d the flag held back\n",
		cuts, held)
	fmt.Printf("  %d right-to-left runs stored logical and reordered\n",
		logical)
	fmt.Printf("  %d shaped again through the lookup digests (D1086)\n",
		digested)
	if len(rows) < 20 {
		fmt.Printf("  FAIL only %d cases\n", len(rows))
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  shape: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// runesOf is a word's code points as runes, for a message.
func runesOf(cs []int32) []rune {
	r := make([]rune, len(cs))
	for i, c := range cs {
		r[i] = rune(c)
	}
	return r
}
