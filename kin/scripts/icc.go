// Does nome read an ICC profile's header the way everybody else does?
//
// ICC.1:2010 §7.2's header is 128 bytes of fixed fields, and nome reads five
// of them: how long the profile says it is, what device class it describes,
// what colour space its numbers are in, what space they are connected
// through, and which version wrote it. Nothing else is needed, because
// NOTHING HERE INTERPRETS A PROFILE -- the reader that opens the PDF has a
// colour engine and is the one displaying the page.
//
// The profiles are test/icc, built by kin/scripts/iccprofile.py rather than
// copied off the machine, because every profile on a machine belongs to
// somebody. The header fields are read here a second time, by a reader that
// shares no code with nome, and ImageMagick is asked whether the bytes
// survive a trip through a PNG and a JPEG (that half is in bb pngread and
// bb jpeg).
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"nome/icc"
	"nome/port"
)

func cellsOf(b []byte) *port.Cells {
	c := port.NewCells()
	for _, v := range b {
		port.CellsPush(c, int32(v))
	}
	return c
}

func sig(b []byte, at int) string {
	if at+4 > len(b) {
		return ""
	}
	return string(b[at : at+4])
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

	want := map[string]struct {
		space, class string
		components   int32
	}{
		"rgb.icc":  {"RGB ", "mntr", 3},
		"gray.icc": {"GRAY", "mntr", 1},
		"big.icc":  {"RGB ", "mntr", 3},
		"cmyk.icc": {"CMYK", "prtr", 4},
	}

	files := map[string][]byte{}
	for name, w := range want {
		d, err := os.ReadFile(filepath.Join(repo, "test", "icc", name))
		if err != nil {
			fmt.Printf("  FAIL %v\n", err)
			os.Exit(1)
		}
		files[name] = d
		p := cellsOf(d)

		ok(icc.IcStatus(p) == icc.IcOk(),
			fmt.Sprintf("%s gave status %d", name, icc.IcStatus(p)))
		ok(int(icc.IcSize(p)) == len(d),
			fmt.Sprintf("%s says it is %d bytes and is %d", name,
				icc.IcSize(p), len(d)))
		ok(int(icc.IcSize(p)) == int(binary.BigEndian.Uint32(d)),
			fmt.Sprintf("%s: the size field is %d", name, icc.IcSize(p)))
		ok(icc.IcComponents(p) == w.components,
			fmt.Sprintf("%s has %d components and %s wants %d", name,
				icc.IcComponents(p), w.space, w.components))
		// The four-byte signatures, compared as the text they are.
		ok(fmt.Sprintf("%c%c%c%c", byte(icc.IcSpace(p)>>24),
			byte(icc.IcSpace(p)>>16), byte(icc.IcSpace(p)>>8),
			byte(icc.IcSpace(p))) == w.space,
			fmt.Sprintf("%s's space is %08x", name, icc.IcSpace(p)))
		ok(fmt.Sprintf("%c%c%c%c", byte(icc.IcClass(p)>>24),
			byte(icc.IcClass(p)>>16), byte(icc.IcClass(p)>>8),
			byte(icc.IcClass(p))) == w.class,
			fmt.Sprintf("%s's class is %08x", name, icc.IcClass(p)))
		ok(sig(d, 20) == "XYZ " &&
			int(icc.IcPcs(p)) == int(binary.BigEndian.Uint32(d[20:])),
			fmt.Sprintf("%s's connection space is %08x", name,
				icc.IcPcs(p)))
		// §7.2.4: the version is BCD in the top two bytes -- 2.1 is
		// 0x02100000, so the major is 2 and the minor is the top nibble
		// of the next byte.
		ok(icc.IcVersion(p) == int32(d[8])*256+int32(d[9]),
			fmt.Sprintf("%s's version is %d", name, icc.IcVersion(p)))
	}

	// ---------------------------------------------- damaged on purpose
	{
		good := files["rgb.icc"]
		damage := func(what string, f func(d []byte) []byte, want int32) {
			d := f(append([]byte(nil), good...))
			st := icc.IcStatus(cellsOf(d))
			ok(st == want,
				fmt.Sprintf("%s gave status %d and should be %d", what, st,
					want))
		}
		damage("a profile with no signature", func(d []byte) []byte {
			d[38] = 'X'
			return d
		}, icc.IcNotIcc())
		damage("a profile shorter than a header", func(d []byte) []byte {
			return d[:100]
		}, icc.IcNotIcc())
		damage("nothing at all", func(d []byte) []byte {
			return nil
		}, icc.IcNotIcc())
		damage("a profile that claims more than it has",
			func(d []byte) []byte {
				binary.BigEndian.PutUint32(d, uint32(len(d)+1))
				return d
			}, icc.IcTruncated())
		damage("a profile cut short", func(d []byte) []byte {
			return d[:len(d)-1]
		}, icc.IcTruncated())
		damage("a size of zero", func(d []byte) []byte {
			binary.BigEndian.PutUint32(d, 0)
			return d
		}, icc.IcTruncated())
		damage("a size inside the header", func(d []byte) []byte {
			binary.BigEndian.PutUint32(d, 127)
			return d
		}, icc.IcTruncated())
		// §8.6.5.5 allows /N of 1, 3 and 4. A profile for six inks is a
		// real profile and not one an image XObject can name.
		damage("six channels of ink", func(d []byte) []byte {
			copy(d[16:20], []byte("6CLR"))
			return d
		}, icc.IcUnsupported())
		damage("a space nobody defined", func(d []byte) []byte {
			copy(d[16:20], []byte("nome"))
			return d
		}, icc.IcUnsupported())
		// AND A PROFILE LONGER THAN IT SAYS is not truncated: §7.2.2's
		// size is what the profile occupies, and bytes after it are
		// somebody's padding rather than a fault.
		longer := append(append([]byte(nil), good...), 0, 0, 0, 0)
		ok(icc.IcStatus(cellsOf(longer)) == icc.IcOk(),
			"a profile with padding after it was refused")
		ok(int(icc.IcSize(cellsOf(longer))) == len(good),
			"the size field followed the padding")

		// THE SPACES PDF CAN NAME, each reached by saying so.
		for space, n := range map[string]int32{"GRAY": 1, "RGB ": 3,
			"Lab ": 3, "XYZ ": 3, "CMYK": 4} {
			d := append([]byte(nil), good...)
			copy(d[16:20], []byte(space))
			ok(icc.IcComponents(cellsOf(d)) == n,
				fmt.Sprintf("%s is %d components and should be %d", space,
					icc.IcComponents(cellsOf(d)), n))
		}
	}

	fmt.Printf("  %d profiles\n", len(want))
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  icc: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
