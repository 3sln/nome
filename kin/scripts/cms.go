// Does nome convert sRGB to an output profile's CMYK the way Little CMS does?
//
// B13 / P5.7 (SPEC "CMYK and PDF/X"). The profiles are test/icc/cmyk-*.icc,
// built by kin/scripts/cmykprofiles.py; what Little CMS's transicc made of
// each is committed in test/cms by kin/scripts/cmscorpus.py (SPEC 9.3's
// offline oracle). Two directions a profile: sRGB through B2A1 (what the
// PDF writer converts) and CMYK through A2B1 to the PCS.
//
// The tolerance is stated, not tuned per row: a CMYK component within
// 0.05 per cent of lcms's, an L, a or b within 0.01 (an XYZ component within
// 0.0001). nome's arithmetic is fixed point at 2^24 and lcms's float, so the
// two differ in the last places; a wrong table, interpolation, encoding or
// curve is off by whole per cent.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/cms"
	"nome/port"
)

func cellsOf(b []byte) *port.Cells {
	c := port.NewCells()
	for _, v := range b {
		port.CellsPush(c, int32(v))
	}
	return c
}

func at(c *port.Cells, i int) float64 { return float64(port.CellsAt(c, int32(i))) }

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	check := func(cond bool, what string) {
		if cond {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(repo, "test", "icc", name))
		if err != nil {
			fmt.Println("  FAIL cannot read", name, err)
			os.Exit(1)
		}
		return b
	}
	for _, name := range []string{"cmyk-lut16", "cmyk-lut8", "cmyk-mab", "cmyk-xyz16", "cmyk-intents"} {
		x := port.NewCells()
		st := cms.CmBuild(cellsOf(read(name+".icc")), x)
		// B13: the perceptual and saturation transforms, rows of their own.
		xi := map[string]*port.Cells{"perceptual": port.NewCells(), "saturation": port.NewCells()}
		check(cms.CmBuildIntent(cellsOf(read(name+".icc")), cms.CmPerceptual(), xi["perceptual"]) == cms.CmOk(), name+": builds perceptual")
		check(cms.CmBuildIntent(cellsOf(read(name+".icc")), cms.CmSaturation(), xi["saturation"]) == cms.CmOk(), name+": builds saturation")
		check(st == cms.CmOk(), fmt.Sprintf("%s: builds (status %d)", name, st))
		if st != cms.CmOk() {
			continue
		}
		f, err := os.Open(filepath.Join(repo, "test", "cms", name+".txt"))
		if err != nil {
			fmt.Println("  FAIL no oracle for", name, err)
			os.Exit(1)
		}
		worstC, worstP := 0.0, 0.0
		rows := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "#") || line == "" {
				continue
			}
			parts := strings.SplitN(line, " -> ", 2)
			ins := strings.Fields(parts[0])
			want := strings.Fields(parts[1])
			num := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
			v := port.NewCells()
			rows++
			if xo, ok := xi[ins[0]]; ok {
				cms.CmRgbQ24(xo, int32(num(ins[1])), int32(num(ins[2])), int32(num(ins[3])), v)
				bad := ""
				for i := 0; i < 4; i++ {
					got := at(v, i) / 16777216 * 100
					d := math.Abs(got - num(want[i]))
					worstC = math.Max(worstC, d)
					if d > 0.05 {
						bad = fmt.Sprintf("%s %s: channel %d %.4f, lcms %s", name, parts[0], i, got, want[i])
					}
				}
				check(bad == "", bad)
			} else if ins[0] == "srgb" {
				cms.CmRgbQ24(x, int32(num(ins[1])), int32(num(ins[2])), int32(num(ins[3])), v)
				bad := ""
				for i := 0; i < 4; i++ {
					got := at(v, i) / 16777216 * 100
					d := math.Abs(got - num(want[i]))
					worstC = math.Max(worstC, d)
					if d > 0.05 {
						bad = fmt.Sprintf("%s srgb %s: channel %d %.4f, lcms %s", name, parts[0][5:], i, got, want[i])
					}
				}
				check(bad == "", bad)
				// the memo answers what the transform does, in thousandths
				w := port.NewCells()
				word := int32(-16777216) | int32(num(ins[1]))<<16 | int32(num(ins[2]))<<8 | int32(num(ins[3]))
				cms.CmWord(x, word, w)
				cms.CmWord(x, word, w)
				same := port.CellsLen(w) == 8
				for i := 0; i < 4 && same; i++ {
					m := math.Floor(at(v, i)*1000/16777216 + 0.5)
					same = at(w, i) == m && at(w, i+4) == m
				}
				check(same, fmt.Sprintf("%s: the memo answers the transform for %s", name, parts[0][5:]))
			} else {
				c := func(i int) int32 { return int32(math.Round(num(ins[i]) / 100 * 16777216)) }
				r := cms.CmCmykPcs(x, c(1), c(2), c(3), c(4), v)
				if r < 0 {
					check(false, name+": has an A2B table")
					continue
				}
				bad := ""
				for i := 0; i < 3; i++ {
					var got, tol float64
					if strings.Contains(name, "xyz") {
						got, tol = at(v, i)/16777216*100, 0.01
					} else {
						got, tol = at(v, i)/65536, 0.01
					}
					d := math.Abs(got - num(want[i]))
					worstP = math.Max(worstP, d)
					if d > tol {
						bad = fmt.Sprintf("%s pcs %s: component %d %.4f, lcms %s", name, parts[0][4:], i, got, want[i])
					}
				}
				check(bad == "", bad)
			}
		}
		f.Close()
		fmt.Printf("  %s: %d rows, worst CMYK %.4f%%, worst PCS %.4f\n", name, rows, worstC, worstP)
	}
	// D1405: INPUT profiles (css-color-5's `@color-profile`): data -> PCS ->
	// sRGB2014 under four intents, and -> three output intents. Every
	// component within 0.05 per cent of full scale of lcms's, as above: an
	// sRGB one within 0.1275 on 0..255, a CMYK one within 0.05. (lcms reads
	// a sixteen-bit CLUT through sixteen-bit arithmetic even in a float
	// transform, and the sRGB curve's toe multiplies a dark XYZ's last
	// places by 12.92 -- the XYZ-PCS table's worst row.)
	for _, name := range []string{"gray", "rgb", "rgb-curv", "rgb-para", "cmyk-input", "cmyk-lut16", "cmyk-mab", "cmyk-xyz16", "cmyk-lut8"} {
		prof := cellsOf(read(name + ".icc"))
		xi := map[int]*port.Cells{}
		for t := 0; t < 4; t++ {
			xi[t] = port.NewCells()
			st := cms.CmBuildInput(prof, int32(t), xi[t])
			check(st == cms.CmOk(), fmt.Sprintf("input %s: builds intent %d (status %d)", name, t, st))
		}
		xo := map[string]*port.Cells{}
		white := map[string]*port.Cells{}
		f, err := os.Open(filepath.Join(repo, "test", "cms", "input-"+name+".txt"))
		if err != nil {
			fmt.Println("  FAIL no oracle for input", name, err)
			os.Exit(1)
		}
		worstS, worstC, rows := 0.0, 0.0, 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "#") || line == "" {
				continue
			}
			parts := strings.SplitN(line, " -> ", 2)
			ins := strings.Fields(parts[0])
			want := strings.Fields(parts[1])
			num := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
			t := int(ins[0][len(ins[0])-1] - '0')
			if cms.CmInputChannels(xi[t]) < 1 {
				check(false, fmt.Sprintf("input %s: no transform for intent %d", name, t))
				continue
			}
			chans := ins[1:]
			out := ""
			if strings.HasPrefix(ins[0], "to") {
				out = ins[1]
				chans = ins[2:]
			}
			c := port.NewCells()
			for _, s := range chans {
				scale := 100.0
				if len(chans) != 4 {
					scale = 255
				}
				port.CellsPush(c, int32(math.Round(num(s)/scale*16777216)))
			}
			rows++
			v := port.NewCells()
			bad := ""
			if out == "" {
				cms.CmInputSrgb(xi[t], c, v)
				for i := 0; i < 3; i++ {
					got := at(v, i) / 65535 * 255
					d := math.Abs(got - num(want[i]))
					worstS = math.Max(worstS, d)
					if d > 0.1275 {
						bad = fmt.Sprintf("input %s %s: channel %d %.4f, lcms %s", name, parts[0], i, got, want[i])
					}
				}
			} else {
				key := fmt.Sprint(out, t)
				if xo[key] == nil {
					xo[key] = port.NewCells()
					ip := t
					if ip == 3 {
						ip = 1
					}
					cms.CmBuildIntent(cellsOf(read(out+".icc")), int32(ip), xo[key])
					white[out] = port.NewCells()
					cms.CmWhite(cellsOf(read(out+".icc")), white[out])
				}
				cms.CmInputCmyk(xi[t], xo[key], white[out], c, v)
				for i := 0; i < 4; i++ {
					got := at(v, i) / 16777216 * 100
					d := math.Abs(got - num(want[i]))
					worstC = math.Max(worstC, d)
					if d > 0.05 {
						bad = fmt.Sprintf("input %s %s: ink %d %.4f, lcms %s", name, parts[0], i, got, want[i])
					}
				}
			}
			check(bad == "", bad)
		}
		f.Close()
		fmt.Printf("  input %s: %d rows, worst sRGB %.4f (of 255), worst CMYK %.4f%%\n", name, rows, worstS, worstC)
	}
	// Status: what is not an output CMYK profile is refused by name.
	st := func(name string) int32 { return cms.CmBuild(cellsOf(read(name)), port.NewCells()) }
	check(st("rgb.icc") == cms.CmNotCmyk(), "an RGB profile is not a CMYK output intent")
	check(st("cmyk.icc") == cms.CmNoTable(), "a CMYK profile with no B2A table cannot convert")
	short := read("cmyk-lut16.icc")[:400]
	check(cms.CmBuild(cellsOf(short), port.NewCells()) == cms.CmNotIcc(), "a profile cut short is not one")
	check(cms.CmBuild(cellsOf([]byte("not a profile")), port.NewCells()) == cms.CmNotIcc(), "nor is text")
	// Two laws that need no oracle: white paper and the ink limits.
	x := port.NewCells()
	cms.CmBuild(cellsOf(read("cmyk-lut16.icc")), x)
	v := port.NewCells()
	cms.CmRgbQ24(x, 0, 0, 0, v)
	k := at(v, 3)
	cms.CmRgbQ24(x, 255, 255, 255, v)
	check(at(v, 3) < k, "black has more black ink than white")
	for i := 0; i < 4; i++ {
		check(at(v, i) >= 0 && at(v, i) <= 16777216, "a component is a fraction")
	}
	if verbose {
		for _, s := range shown {
			fmt.Println(s)
		}
	}
	if fail > 0 {
		fmt.Printf("  FAIL cms: %d of %d\n", pass, pass+fail)
		os.Exit(1)
	}
	fmt.Printf("  ok   cms: %d of %d\n", pass, pass+fail)
}
