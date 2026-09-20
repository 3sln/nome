// Is the subset the same font with fewer glyphs in it?
//
// A subsetter has two jobs and they fail differently. Choosing the glyph set
// is an ALGORITHM -- a composite drags its components in, transitively -- and
// getting it wrong writes a font that passes every structural check and draws
// nothing where the accent was. Writing the file is a COPY, and getting that
// wrong writes something no reader will open.
//
// So the two are checked by two different things. The set is hb-subset's
// answer, in test/fontsubset/closures.txt (D244). The file is taken apart
// here by a reader that shares no code with nome: the directory, the
// checksums, the padding, and every kept glyph's bytes compared against the
// ORIGINAL font's, because a subsetter that is copying has nothing to be
// creative about.
//
// AND THE THREE THINGS THAT ARE NOT COPIES are what the rest of it watches:
// `loca` is rebuilt, `head` has two fields rewritten, and the whole file
// carries a checksum of itself.
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nome/fontsubset"
	"nome/metrics"
	"nome/outline"
	"nome/port"
)

func bytesOf(c *port.Cells) []byte {
	n := port.CellsLen(c)
	out := make([]byte, n)
	for i := int32(0); i < n; i++ {
		out[i] = byte(port.CellsAt(c, i))
	}
	return out
}

// A second reader for an sfnt. Nothing below calls nome.
type table struct {
	tag            string
	sum, off, span uint32
}

type sfnt struct {
	d     []byte
	tabs  []table
	byTag map[string]table
}

func read(d []byte) (*sfnt, error) {
	if len(d) < 12 {
		return nil, fmt.Errorf("%d bytes is not a font", len(d))
	}
	if v := binary.BigEndian.Uint32(d); v != 0x00010000 {
		return nil, fmt.Errorf("sfntVersion is %08x", v)
	}
	n := int(binary.BigEndian.Uint16(d[4:]))
	if 12+16*n > len(d) {
		return nil, fmt.Errorf("%d tables do not fit", n)
	}
	f := &sfnt{d: d, byTag: map[string]table{}}
	for i := 0; i < n; i++ {
		r := d[12+16*i:]
		t := table{
			tag:  string(r[0:4]),
			sum:  binary.BigEndian.Uint32(r[4:]),
			off:  binary.BigEndian.Uint32(r[8:]),
			span: binary.BigEndian.Uint32(r[12:]),
		}
		if int(t.off)+int(t.span) > len(d) {
			return nil, fmt.Errorf("%s runs past the end", t.tag)
		}
		f.tabs = append(f.tabs, t)
		f.byTag[t.tag] = t
	}
	return f, nil
}

func (f *sfnt) body(tag string) []byte {
	t, ok := f.byTag[tag]
	if !ok {
		return nil
	}
	return f.d[t.off : t.off+t.span]
}

// The checksum of a range, padded with zeros to a four-byte boundary -- the
// definition, arrived at without looking at how nome spells it.
func sum32(b []byte) uint32 {
	var acc uint32
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		acc += binary.BigEndian.Uint32(w[:])
	}
	return acc
}

// Every glyph's [start, end) inside glyf, from loca.
func locas(f *sfnt) ([]uint32, error) {
	head := f.body("head")
	maxp := f.body("maxp")
	lo := f.body("loca")
	if len(head) < 54 || len(maxp) < 6 || lo == nil {
		return nil, fmt.Errorf("head, maxp or loca is missing")
	}
	long := binary.BigEndian.Uint16(head[50:]) == 1
	ng := int(binary.BigEndian.Uint16(maxp[4:]))
	out := make([]uint32, ng+1)
	for i := 0; i <= ng; i++ {
		if long {
			if 4*i+4 > len(lo) {
				return nil, fmt.Errorf("loca is short at %d", i)
			}
			out[i] = binary.BigEndian.Uint32(lo[4*i:])
		} else {
			if 2*i+2 > len(lo) {
				return nil, fmt.Errorf("loca is short at %d", i)
			}
			out[i] = 2 * uint32(binary.BigEndian.Uint16(lo[2*i:]))
		}
	}
	return out, nil
}

func drawn(f *sfnt) ([]int, error) {
	offs, err := locas(f)
	if err != nil {
		return nil, err
	}
	var out []int
	for g := 0; g+1 < len(offs); g++ {
		if offs[g+1] > offs[g] {
			out = append(out, g)
		}
	}
	return out, nil
}

type row struct {
	font string
	ask  []int32
	want []int
	line int
}

func nums(s string) []int {
	if s == "-" {
		return nil
	}
	var out []int
	for _, f := range strings.Split(s, ",") {
		v, err := strconv.Atoi(f)
		if err != nil {
			panic(err)
		}
		out = append(out, v)
	}
	return out
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}
	ok := func(cond bool, what string) {
		if cond {
			pass++
		} else {
			note(what)
		}
	}

	path := filepath.Join(repo, "test", "fontsubset", "closures.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var rows []row
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 4 || f[0] != "closure" {
			fmt.Printf("  FAIL closures.txt:%d is %q\n", n, line)
			os.Exit(1)
		}
		var ask []int32
		for _, v := range nums(f[2]) {
			ask = append(ask, int32(v))
		}
		rows = append(rows, row{f[1], ask, nums(f[3]), n})
	}
	fh.Close()
	if len(rows) == 0 {
		fmt.Printf("  FAIL closures.txt is empty\n")
		os.Exit(1)
	}

	fonts := map[string][]byte{}
	source := map[string]*sfnt{}
	load := func(name string) ([]byte, *sfnt) {
		if b, seen := fonts[name]; seen {
			return b, source[name]
		}
		b, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		f, err := read(b)
		if err != nil {
			fmt.Printf("  FAIL %s: %v\n", name, err)
			os.Exit(1)
		}
		fonts[name], source[name] = b, f
		return b, f
	}

	keep := port.NewCells()
	out, lo, dir := port.NewCells(), port.NewCells(), port.NewCells()
	kept := []string{"cvt ", "fpgm", "glyf", "head", "hhea", "hmtx", "loca",
		"maxp", "prep"}
	hb, _ := exec.LookPath("hb-subset")
	accepted := 0

	for _, r := range rows {
		src, orig := load(r.font)
		fontsubset.SbKeepNone(src, keep)
		for _, g := range r.ask {
			fontsubset.SbAsk(keep, g)
		}
		fontsubset.SbClose(keep, src)
		st := fontsubset.SbSubset(src, keep, out, lo, dir)
		if st != fontsubset.SbOk() {
			note(fmt.Sprintf("closures.txt:%d was refused (%d)", r.line, st))
			continue
		}
		pass++
		file := bytesOf(out)

		f, err := read(file)
		if err != nil {
			note(fmt.Sprintf("closures.txt:%d %v", r.line, err))
			continue
		}
		pass++

		// THE SET, which is the only question hb-subset answers.
		got, err := drawn(f)
		if err != nil {
			note(fmt.Sprintf("closures.txt:%d %v", r.line, err))
			continue
		}
		same := len(got) == len(r.want)
		for i := range got {
			if same && got[i] != r.want[i] {
				same = false
			}
		}
		ok(same, fmt.Sprintf("closures.txt:%d draws %v and hb-subset says %v",
			r.line, got, r.want))

		// The directory: sorted, aligned, and exactly the tables 9.9.1
		// asks for that the source actually has.
		var tags []string
		for _, t := range f.tabs {
			tags = append(tags, t.tag)
		}
		var wantTags []string
		for _, t := range kept {
			if _, has := orig.byTag[t]; has {
				wantTags = append(wantTags, t)
			}
		}
		ok(strings.Join(tags, ",") == strings.Join(wantTags, ","),
			fmt.Sprintf("closures.txt:%d has tables %v, wanted %v", r.line,
				tags, wantTags))
		ok(sort.SliceIsSorted(f.tabs, func(i, j int) bool {
			return f.tabs[i].tag < f.tabs[j].tag
		}), fmt.Sprintf("closures.txt:%d directory is not sorted", r.line))

		// searchRange, entrySelector, rangeShift -- worked out here from
		// the count rather than read back from the file.
		n := len(f.tabs)
		p, e := 1, 0
		for p*2 <= n {
			p, e = p*2, e+1
		}
		hdr := fmt.Sprintf("%d,%d,%d",
			binary.BigEndian.Uint16(file[6:]),
			binary.BigEndian.Uint16(file[8:]),
			binary.BigEndian.Uint16(file[10:]))
		ok(hdr == fmt.Sprintf("%d,%d,%d", p*16, e, n*16-p*16),
			fmt.Sprintf("closures.txt:%d header search fields are %s", r.line,
				hdr))

		aligned, gaps := true, true
		for i, t := range f.tabs {
			if t.off%4 != 0 {
				aligned = false
			}
			end := int(t.off) + int(t.span)
			for ; end%4 != 0; end++ {
				if end < len(file) && file[end] != 0 {
					gaps = false
				}
			}
			if i+1 < len(f.tabs) && uint32(end) > f.tabs[i+1].off {
				gaps = false
			}
		}
		ok(aligned, fmt.Sprintf("closures.txt:%d has an unaligned table",
			r.line))
		ok(gaps, fmt.Sprintf("closures.txt:%d pads with something other than"+
			" zero", r.line))

		// Every table's checksum, and head's taken with the adjustment
		// zeroed, which is what the specification says to do.
		bad := ""
		for _, t := range f.tabs {
			b := append([]byte(nil), f.d[t.off:t.off+t.span]...)
			if t.tag == "head" && len(b) >= 12 {
				copy(b[8:12], []byte{0, 0, 0, 0})
			}
			if s := sum32(b); s != t.sum {
				bad = fmt.Sprintf("%s checksum is %08x and should be %08x",
					t.tag, t.sum, s)
			}
		}
		ok(bad == "", fmt.Sprintf("closures.txt:%d %s", r.line, bad))

		// And the file's own: 0xB1B0AFBA minus the sum of everything,
		// with that field zero while it is summed.
		whole := append([]byte(nil), file...)
		ht := f.byTag["head"]
		copy(whole[ht.off+8:ht.off+12], []byte{0, 0, 0, 0})
		want := 0xB1B0AFBA - sum32(whole)
		ok(binary.BigEndian.Uint32(file[ht.off+8:]) == want,
			fmt.Sprintf("closures.txt:%d checkSumAdjustment is %08x, wanted"+
				" %08x", r.line,
				binary.BigEndian.Uint32(file[ht.off+8:]), want))

		// head is the source's, with exactly two fields changed.
		oh := orig.body("head")
		nh := f.body("head")
		patched := len(oh) == len(nh)
		if patched {
			a := append([]byte(nil), oh...)
			copy(a[8:12], []byte{0, 0, 0, 0})
			a[50], a[51] = 0, 1
			c := append([]byte(nil), nh...)
			copy(c[8:12], []byte{0, 0, 0, 0})
			patched = bytes.Equal(a, c)
		}
		ok(patched, fmt.Sprintf("closures.txt:%d head is not the source's"+
			" with indexToLocFormat rewritten", r.line))

		// Everything that is not rebuilt is the source's, byte for byte.
		copied := ""
		for _, t := range []string{"cvt ", "fpgm", "hhea", "hmtx", "maxp",
			"prep"} {
			if _, has := orig.byTag[t]; !has {
				continue
			}
			if !bytes.Equal(orig.body(t), f.body(t)) {
				copied = t + " was not copied"
			}
		}
		ok(copied == "", fmt.Sprintf("closures.txt:%d %s", r.line, copied))

		// loca is long, monotonic, and ends where glyf does.
		offs, err := locas(f)
		if err != nil {
			note(fmt.Sprintf("closures.txt:%d %v", r.line, err))
			continue
		}
		ok(binary.BigEndian.Uint16(nh[50:]) == 1,
			fmt.Sprintf("closures.txt:%d indexToLocFormat is not long",
				r.line))
		mono := true
		for i := 1; i < len(offs); i++ {
			if offs[i] < offs[i-1] {
				mono = false
			}
		}
		ok(mono, fmt.Sprintf("closures.txt:%d loca goes backwards", r.line))
		// loca ends where glyf does -- unless nothing was kept that has
		// an outline, where glyf is one byte that belongs to no glyph
		// because a zero-length table is refused by readers.
		glyfLen := len(f.body("glyf"))
		ok(int(offs[len(offs)-1]) == glyfLen ||
			(offs[len(offs)-1] == 0 && glyfLen == 1),
			fmt.Sprintf("closures.txt:%d loca ends at %d and glyf is %d",
				r.line, offs[len(offs)-1], glyfLen))
		ok(glyfLen > 0, fmt.Sprintf("closures.txt:%d glyf is empty", r.line))

		// EVERY KEPT GLYPH'S BYTES ARE THE ORIGINAL'S. A subsetter that is
		// copying has nothing to be creative about, so this is equality
		// and not a comparison of shapes.
		srcOffs, err := locas(orig)
		if err != nil {
			note(fmt.Sprintf("closures.txt:%d source: %v", r.line, err))
			continue
		}
		og, ng := orig.body("glyf"), f.body("glyf")
		moved := ""
		for g := 0; g+1 < len(offs) && moved == ""; g++ {
			mine := ng[offs[g]:offs[g+1]]
			theirs := og[srcOffs[g]:srcOffs[g+1]]
			if fontsubset.SbKept(keep, int32(g)) == 1 {
				if !bytes.Equal(mine, theirs) {
					moved = fmt.Sprintf("glyph %d is %d bytes and was %d",
						g, len(mine), len(theirs))
				}
			} else if len(mine) != 0 {
				moved = fmt.Sprintf("glyph %d was dropped and has %d bytes",
					g, len(mine))
			}
		}
		ok(moved == "", fmt.Sprintf("closures.txt:%d %s", r.line, moved))

		// AND NOME READS ITS OWN SUBSET. The points of every kept glyph,
		// through the reader the rest of the engine uses.
		{
			p1, e1 := port.NewCells(), port.NewCells()
			p2, e2 := port.NewCells(), port.NewCells()
			fl, xs, ys := port.NewCells(), port.NewCells(), port.NewCells()
			differ, seen := 0, 0
			for g := int32(0); g+1 < int32(len(offs)); g++ {
				if fontsubset.SbKept(keep, g) != 1 {
					continue
				}
				a := outline.OgOutline(src, g, p1, e1, fl, xs, ys)
				b := outline.OgOutline(file, g, p2, e2, fl, xs, ys)
				if a != b {
					differ++
					continue
				}
				if a != outline.OgOk() {
					continue
				}
				seen++
				if port.CellsLen(p1) != port.CellsLen(p2) ||
					port.CellsLen(e1) != port.CellsLen(e2) {
					differ++
					continue
				}
				for i := int32(0); i < port.CellsLen(p1); i++ {
					if port.CellsAt(p1, i) != port.CellsAt(p2, i) {
						differ++
						break
					}
				}
			}
			ok(differ == 0, fmt.Sprintf("closures.txt:%d %d glyphs read back"+
				" differently", r.line, differ))
			ok(seen > 0 || len(r.want) == 0,
				fmt.Sprintf("closures.txt:%d read no glyph back", r.line))
		}

		// The same input, the same bytes. SPEC §7.
		again := port.NewCells()
		fontsubset.SbSubset(src, keep, again, lo, dir)
		ok(bytes.Equal(file, bytesOf(again)),
			fmt.Sprintf("closures.txt:%d subsets differently twice", r.line))

		// It is smaller, which is the point.
		ok(len(file) < len(src),
			fmt.Sprintf("closures.txt:%d is %d bytes and the font is %d",
				r.line, len(file), len(src)))

		// AND HARFBUZZ OPENS IT. Not a structural claim this file can
		// make about itself: another library parsing the container.
		if hb != "" {
			tmp, err := os.CreateTemp("", "nome-sub-*.ttf")
			if err == nil {
				tmp.Write(file)
				tmp.Close()
				cmd := exec.Command(hb, "--gids=*", "--retain-gids",
					"-o", tmp.Name()+".out", tmp.Name())
				if err := cmd.Run(); err != nil {
					note(fmt.Sprintf("closures.txt:%d hb-subset will not"+
						" read it: %v", r.line, err))
				} else {
					pass++
					accepted++
				}
				os.Remove(tmp.Name())
				os.Remove(tmp.Name() + ".out")
			}
		}
	}

	// ------------------------------------------------ what it refuses
	//
	// A FONT THAT WORKS, DAMAGED ONE TABLE AT A TIME. Every one of the six
	// tables 9.9.1 requires unconditionally is removed from the directory
	// in turn, and each time the subsetter has to say no -- which is what
	// makes the six guards six tests rather than one. Reaching the case by
	// breaking something that worked is the same technique RFC 1950's
	// three checks needed (D370).
	{
		whole, _ := load("test/outline/Composites.ttf")
		for _, drop := range []string{"glyf", "loca", "head", "hhea",
			"hmtx", "maxp"} {
			d := append([]byte(nil), whole...)
			n := int(binary.BigEndian.Uint16(d[4:]))
			at := -1
			for i := 0; i < n; i++ {
				if string(d[12+16*i:16+16*i]) == drop {
					at = i
				}
			}
			if at < 0 {
				note(drop + " is not in the font to begin with")
				continue
			}
			copy(d[12+16*at:], d[12+16*(at+1):12+16*n])
			binary.BigEndian.PutUint16(d[4:], uint16(n-1))
			fontsubset.SbKeepNone(d, keep)
			fontsubset.SbAsk(keep, 36)
			fontsubset.SbClose(keep, d)
			st := fontsubset.SbSubset(d, keep, out, lo, dir)
			ok(st == fontsubset.SbNotTruetype() && port.CellsLen(out) == 0,
				fmt.Sprintf("a font with no %s gave status %d and %d bytes",
					drop, st, port.CellsLen(out)))
		}
	}

	{
		cff, err := os.ReadFile(filepath.Join(repo, "test", "cff",
			"SubsetLatinCFF.otf"))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		fontsubset.SbKeepNone(cff, keep)
		fontsubset.SbAsk(keep, 4)
		st := fontsubset.SbSubset(cff, keep, out, lo, dir)
		ok(st == fontsubset.SbNotTruetype() && port.CellsLen(out) == 0,
			fmt.Sprintf("a CFF font gave status %d and %d bytes", st,
				port.CellsLen(out)))
		// AND NOT A FONT AT ALL.
		fontsubset.SbKeepNone([]byte("not a font"), keep)
		st = fontsubset.SbSubset([]byte("not a font"), keep, out, lo, dir)
		ok(st == fontsubset.SbNotTruetype() && port.CellsLen(out) == 0,
			fmt.Sprintf("ten bytes gave status %d", st))
	}

	// ------------------------------------- a loca that points nowhere
	//
	// `loca` is an index into `glyf` and nothing in a font says the two
	// agree. Composites.ttf is damaged here so that one glyph ends four
	// bytes past the end of `glyf` -- still inside the file, where the
	// `name` table lives -- which is the version of this that does not
	// crash and therefore the version worth testing: a subsetter without
	// the bound copies `name` into the subset and calls it a glyph.
	{
		whole, orig := load("test/outline/Composites.ttf")
		d := append([]byte(nil), whole...)
		lt, gt := orig.byTag["loca"], orig.byTag["glyf"]
		end := gt.span + 4
		binary.BigEndian.PutUint16(d[int(lt.off)+2*37:], uint16(end/2))
		fontsubset.SbKeepNone(d, keep)
		fontsubset.SbAsk(keep, 36)
		fontsubset.SbClose(keep, d)
		st := fontsubset.SbSubset(d, keep, out, lo, dir)
		ok(st == fontsubset.SbOk(), "a damaged loca was refused outright")
		f, err := read(bytesOf(out))
		if err != nil {
			note(fmt.Sprintf("the damaged subset: %v", err))
		} else {
			pass++
			g, err := drawn(f)
			ok(err == nil && len(g) == 0,
				fmt.Sprintf("the damaged subset draws %v", g))
		}
	}

	// -------------------------------------- .notdef is never dropped
	{
		src, _ := load("test/fonts/LiberationSansBold.ttf")
		fontsubset.SbKeepNone(src, keep)
		ok(fontsubset.SbCount(keep) == 0, "a fresh set is not empty")
		fontsubset.SbClose(keep, src)
		ok(fontsubset.SbKept(keep, 0) == 1, "glyph 0 was not kept")
		ok(fontsubset.SbCount(keep) == 1,
			fmt.Sprintf("asking for nothing kept %d glyphs",
				fontsubset.SbCount(keep)))
		st := fontsubset.SbSubset(src, keep, out, lo, dir)
		ok(st == fontsubset.SbOk(), "the empty subset was refused")
		f, err := read(bytesOf(out))
		if err != nil {
			note(fmt.Sprintf("the empty subset: %v", err))
		} else {
			pass++
			g, _ := drawn(f)
			ok(len(g) == 1 && g[0] == 0,
				fmt.Sprintf("the empty subset draws %v", g))
			ok(int(metrics.GlyphCount(bytesOf(out))) ==
				int(metrics.GlyphCount(src)),
				"the glyph count changed")
		}
		// A GLYPH ID OUT OF RANGE IS NOT A CRASH, AND IS NOT IN THE SET.
		// Asking whether it is kept has to answer as well: nothing inside
		// this module ever walks past the end of its own arena, so the
		// question is only ever asked from outside and only a test asks
		// it.
		before := fontsubset.SbCount(keep)
		fontsubset.SbAsk(keep, -1)
		fontsubset.SbAsk(keep, 1<<20)
		ok(fontsubset.SbCount(keep) == before,
			"a glyph the font does not have was kept")
		ok(fontsubset.SbKept(keep, -1) == 0, "glyph -1 is in the set")
		ok(fontsubset.SbKept(keep, metrics.GlyphCount(src)) == 0,
			"a glyph past the last one is in the set")
		ok(fontsubset.SbKept(keep, 1<<20) == 0, "glyph 1048576 is in the set")
	}

	fmt.Printf("  %d subsets, %d of them opened by hb-subset\n", len(rows),
		accepted)
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  fontsubset: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
