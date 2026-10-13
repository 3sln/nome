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
	"nome/port"
	"nome/shape"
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

// otScript is the OpenType tag for an ISO 15924 script code, which for every
// script this font has is the same four letters in lower case.
func otScript(iso string) int32 {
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
			shape.ShPlan(blob, t.table, otScript(row.script), tag(row.lang),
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
		"GSUB4.1": true, "GSUB5.3": true, "GSUB6.1": true, "GSUB6.3": true,
		"GSUB8.1": true,
		"GPOS1.1": true, "GPOS1.2": true, "GPOS2.1": true, "GPOS2.2": true,
		"GPOS3.1": true, "GPOS4.1": true, "GPOS5.1": true, "GPOS6.1": true,
		"GPOS7.3": true, "GPOS8.1": true, "GPOS8.3": true,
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
			raw := port.NewCells()
			odd := port.NewCells()
			for _, cp := range row.cps {
				port.CellsPush(raw, cp)
				port.CellsPush(odd, 1)
			}
			rtl := int32(0)
			if row.script == "Hebr" || row.script == "Arab" || row.dir == "rtl" {
				rtl = 1
			}
			// L4 BEFORE SHAPING, AS THE HOST DOES IT (bidi S2): a right-to-
			// left case is all at level one, so every paired bracket is
			// handed to the shaper as its pair -- which is what HarfBuzz does
			// for itself with a right-to-left direction, so `hb-shape` is
			// given the text as written.
			cps := port.NewCells()
			if rtl == 1 {
				bidi.BdMirrorBrackets(raw, odd, 0, int32(len(row.cps)), cps)
			} else {
				for _, cp := range row.cps {
					port.CellsPush(cps, cp)
				}
			}
			src := make([]int32, port.CellsLen(cps))
			for j := range src {
				src[j] = port.CellsAt(cps, int32(j))
			}
			shape.ShShape(blob, cps, otScript(row.script), tag(row.lang),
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
			shape.ShShapeX(blob, cps, otScript(row.script), tag(row.lang),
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
					tag(row.lang), want, lbuf, lnorm, lwork, lplan, rtl)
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
				fill := func(cells *port.Cells, from, to int) {
					port.CellsDrop(cells, 0)
					for _, cp := range src[from:to] {
						port.CellsPush(cells, cp)
					}
				}
				fill(half, 0, int(k))
				shape.ShShape(blob, half, otScript(row.script), tag(row.lang),
					want, lbuf, lnorm, lwork, lplan, rtl)
				var left []int32
				for j := int32(0); j < shape.ShBufferLen(lbuf); j++ {
					left = append(left, shape.ShGlyphAt(lbuf, j),
						shape.ShClusterAt(lbuf, j), shape.ShAdvanceAt(lbuf, j),
						shape.ShXOffsetAt(lbuf, j), shape.ShYOffsetAt(lbuf, j))
				}
				fill(half, int(k), len(src))
				shape.ShShape(blob, half, otScript(row.script), tag(row.lang),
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
