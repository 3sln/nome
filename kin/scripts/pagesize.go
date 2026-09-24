// How big is a page box, and how big is the margin its sixteen boxes live in?
//
// css-page-3 §3 and §7.1. THE `size` PROPERTY IS THE CONTAINING BLOCK AND NOT
// THE PAGE BOX -- §3 says so in one sentence, and the page box's own width
// and margins are then resolved against it "exactly as for a non-replaced
// block element in normal flow", with one rung changed: an over-constrained
// element loses a margin, and an over-constrained page grows its sheet.
//
// The ten media names are checked against the specification's own
// measurements, converted here by the same `nome.lu` scaling every length in
// the engine goes through -- so what the corpus records is the millimetre and
// the inch, and the rounding is one place rather than two.
//
// The ladder is written out a second time in Go. Two readers by one hand can
// be wrong together, and this file says so; what it catches is a kin bug the
// Go does not share and an arithmetic slip in either.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/pagesize"
	"nome/port"
)

const auto = int32(-1)

type sizeRow struct {
	name      string
	landscape int32
	w, h      int32
	line      int
}

type nameRow struct {
	text string
	want int32
	line int
}

// A SHEET ROW: §7.2's marks, §7.3's bleed and §7.1.2's page-orientation,
// which are about the sheet rather than the page box.
type sheetRow struct {
	bleed, marks  int32
	w, h, turn    int32
	want          [5]int32
	line          int
}

type boxRow struct {
	avail, bs, ps, pe, be  int32
	size, ms, me           int32
	want                   [4]int32
	line                   int
}

// second is §3's ladder written out a second time.
func second(r boxRow) [4]int32 {
	frame := r.bs + r.ps + r.pe + r.be
	h, ms, me, block := r.size, r.ms, r.me, r.avail
	if h != auto {
		known := frame + h
		if ms != auto {
			known += ms
		}
		if me != auto {
			known += me
		}
		if known > block {
			if ms == auto {
				ms = 0
			}
			if me == auto {
				me = 0
			}
		}
	}
	if h != auto && ms != auto && me != auto {
		block = frame + h + ms + me
	}
	autos := 0
	for _, v := range []int32{h, ms, me} {
		if v == auto {
			autos++
		}
	}
	switch {
	case autos == 1:
		if h == auto {
			h = block - frame - ms - me
		} else if ms == auto {
			ms = block - frame - h - me
		} else {
			me = block - frame - h - ms
		}
	case autos > 1 && h == auto:
		if ms == auto {
			ms = 0
		}
		if me == auto {
			me = 0
		}
		h = block - frame - ms - me
	case autos > 1:
		rest := block - frame - h
		ms, me = rest/2, rest-rest/2
	}
	return [4]int32{ms, h, me, block}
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

	path := filepath.Join(repo, "test", "pagesize", "pages.txt")
	fh, err := os.Open(path)
	if err != nil {
		fmt.Printf("  FAIL %v\n", err)
		os.Exit(1)
	}
	var sizes []sizeRow
	var names []nameRow
	var sheets []sheetRow
	var boxes []boxRow
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		f := strings.Fields(s)
		num := func(t string) int32 {
			if t == "auto" {
				return auto
			}
			v, _ := strconv.Atoi(t)
			return int32(v)
		}
		switch f[0] {
		case "size":
			if len(f) != 6 || f[3] != "->" {
				fmt.Printf("  FAIL %s:%d: size wants a name, an "+
					"orientation, `->` and two numbers\n", path, n)
				os.Exit(1)
			}
			l := int32(0)
			if f[2] == "landscape" {
				l = 1
			} else if f[2] != "portrait" {
				fmt.Printf("  FAIL %s:%d: %q is not an orientation\n", path,
					n, f[2])
				os.Exit(1)
			}
			sizes = append(sizes, sizeRow{f[1], l, num(f[4]), num(f[5]), n})
		case "name":
			// the text may contain a space, as an escape does: everything
			// between the keyword and the arrow is the name
			k := strings.LastIndex(s, " -> ")
			if k < 0 {
				fmt.Printf("  FAIL %s:%d: name wants `->`\n", path, n)
				os.Exit(1)
			}
			text := strings.TrimSpace(s[len("name"):k])
			want := int32(-1)
			if tail := strings.TrimSpace(s[k+4:]); tail != "-" {
				want = num(tail)
			}
			names = append(names, nameRow{text, want, n})
		case "box":
			if len(f) != 14 || f[9] != "->" {
				fmt.Printf("  FAIL %s:%d: box wants eight fields, `->` and "+
					"four\n", path, n)
				os.Exit(1)
			}
			r := boxRow{num(f[1]), num(f[2]), num(f[3]), num(f[4]),
				num(f[5]), num(f[6]), num(f[7]), num(f[8]),
				[4]int32{num(f[10]), num(f[11]), num(f[12]), num(f[13])}, n}
			boxes = append(boxes, r)
		case "sheet":
			if len(f) != 12 || f[6] != "->" {
				fmt.Printf("  FAIL %s:%d: sheet wants five fields, `->` and "+
					"five\n", path, n)
				os.Exit(1)
			}
			// THE THREE KEYWORD COLUMNS ARE SPELLED HERE AND NOT IN kin,
			// which is D518's division: `crop cross` is a SET and the
			// corpus writes the four combinations by name, while
			// `nome.pagesize` carries the two bits.
			marks := map[string]int32{
				"none": pagesize.PzMarksNone(), "crop": pagesize.PzMarksCrop(),
				"cross": pagesize.PzMarksCross(), "both": pagesize.PzMarksBoth(),
			}
			turns := map[string]int32{
				"upright": pagesize.PzUpright(),
				"left":    pagesize.PzRotateLeft(),
				"right":   pagesize.PzRotateRight(),
			}
			mk, ok1 := marks[f[2]]
			tn, ok2 := turns[f[5]]
			if !ok1 || !ok2 {
				fmt.Printf("  FAIL %s:%d: %q and %q are the keyword "+
					"columns\n", path, n, f[2], f[5])
				os.Exit(1)
			}
			bl := pagesize.PzBleedAuto()
			if f[1] != "auto" {
				bl = num(f[1])
			}
			sheets = append(sheets, sheetRow{bl, mk, num(f[3]), num(f[4]), tn,
				[5]int32{num(f[7]), num(f[8]), num(f[9]), num(f[10]),
					num(f[11])}, n})
		default:
			fmt.Printf("  FAIL %s:%d: %q is not a keyword\n", path, n, f[0])
			os.Exit(1)
		}
	}
	fh.Close()

	for _, r := range sizes {
		i := pagesize.PzNameIndex([]byte(r.name), 0, int32(len(r.name)))
		if i < 0 {
			note(fmt.Sprintf("line %d: %q is not a media name", r.line,
				r.name))
			continue
		}
		w := pagesize.PzWidth(i, r.landscape)
		h := pagesize.PzHeight(i, r.landscape)
		if w != r.w || h != r.h {
			note(fmt.Sprintf("line %d: %s is %d x %d, the corpus says "+
				"%d x %d", r.line, r.name, w, h, r.w, r.h))
			continue
		}
		pass++
		// AND THE TWO ORIENTATIONS ARE THE SAME TWO NUMBERS, which is what
		// says landscape is a choice of which is which rather than a second
		// table that could disagree with the first.
		ow := pagesize.PzWidth(i, 1-r.landscape)
		oh := pagesize.PzHeight(i, 1-r.landscape)
		if ow != h || oh != w {
			note(fmt.Sprintf("line %d: %s turned is %d x %d and should be "+
				"%d x %d", r.line, r.name, ow, oh, h, w))
			continue
		}
		pass++
		// and the shorter side really is the shorter one
		if pagesize.PzWidth(i, 0) > pagesize.PzHeight(i, 0) {
			note(fmt.Sprintf("line %d: %s is wider than it is tall in "+
				"portrait", r.line, r.name))
			continue
		}
		pass++
	}

	for _, r := range names {
		got := pagesize.PzNameIndex([]byte(r.text), 0, int32(len(r.text)))
		if got != r.want {
			note(fmt.Sprintf("line %d: %q is index %d, the corpus says %d",
				r.line, r.text, got, r.want))
			continue
		}
		pass++
	}

	// EVERY NAME IS ITS OWN INDEX AND NO OTHER'S, which a table written by
	// hand can break by a single transposed digit.
	seen := map[[2]int32]string{}
	for i := int32(0); i < pagesize.PzSizes(); i++ {
		key := [2]int32{pagesize.PzWidth(i, 0), pagesize.PzHeight(i, 0)}
		if other, ok := seen[key]; ok {
			note(fmt.Sprintf("size %d has the same measurements as %s",
				i, other))
		}
		seen[key] = fmt.Sprintf("size %d", i)
	}
	if len(seen) == int(pagesize.PzSizes()) {
		pass++
	}
	// and an index outside the table is zero rather than a read past its end
	if pagesize.PzWidth(-1, 0) != 0 || pagesize.PzWidth(pagesize.PzSizes(),
		0) != 0 || pagesize.PzHeight(-1, 0) != 0 ||
		pagesize.PzHeight(pagesize.PzSizes(), 0) != 0 {
		note("a size index outside the table is not zero")
	} else {
		pass++
	}

	out := port.NewCells()
	for _, r := range boxes {
		pagesize.PzResolve(r.avail, r.bs, r.ps, r.pe, r.be, r.size, r.ms,
			r.me, out)
		got := [4]int32{pagesize.PzMarginStart(out),
			pagesize.PzUsedSize(out), pagesize.PzMarginEnd(out),
			pagesize.PzBlock(out)}
		if got != r.want {
			note(fmt.Sprintf("line %d: %v, the corpus says %v", r.line, got,
				r.want))
			continue
		}
		pass++
		if s := second(r); got != s {
			note(fmt.Sprintf("line %d: %v, the harness says %v", r.line,
				got, s))
			continue
		}
		pass++
		// THE EQUALITY HOLDS AGAINST THE CONTAINING BLOCK THAT CAME OUT,
		// which is the point of answering it: after the over-constrained
		// rung the block is not the one that went in.
		frame := r.bs + r.ps + r.pe + r.be
		if got[0]+frame+got[1]+got[2] != got[3] {
			note(fmt.Sprintf("line %d: %v does not sum to %d", r.line, got,
				got[3]))
			continue
		}
		pass++
		// and the page area starts past the margin, the border and the
		// padding
		if pagesize.PzAreaStart(out, r.bs, r.ps) != got[0]+r.bs+r.ps {
			note(fmt.Sprintf("line %d: the page area starts in the wrong "+
				"place", r.line))
			continue
		}
		pass++
	}

	// ---- the sheet: §7.2, §7.3 and §7.1.2 --------------------------------
	//
	// FIVE ANSWERS A ROW, because the used bleed, the bleed AREA and the
	// SHEET are three different things and a row that reported only the last
	// would pass an implementation that rotated before bleeding.
	for _, r := range sheets {
		b := pagesize.PzUsedBleed(r.bleed, r.marks)
		bw := pagesize.PzBleedSize(r.w, r.bleed, r.marks)
		bh := pagesize.PzBleedSize(r.h, r.bleed, r.marks)
		sw := pagesize.PzSheetWidth(bw, bh, r.turn)
		sheetH := pagesize.PzSheetHeight(bw, bh, r.turn)
		got := [5]int32{b, bw, bh, sw, sheetH}
		if got != r.want {
			note(fmt.Sprintf("line %d: the sheet is %v and the corpus says %v",
				r.line, got, r.want))
			continue
		}
		pass++
	}

	fmt.Printf("  %d sizes, %d names, %d page boxes, %d sheets\n", len(sizes),
		len(names), len(boxes), len(sheets))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  pagesize: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
