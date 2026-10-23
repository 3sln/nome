package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"nome/port"
	"nome/woff2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

func u16(b []byte, p int) int { return int(binary.BigEndian.Uint16(b[p:])) }
func u32(b []byte, p int) int { return int(binary.BigEndian.Uint32(b[p:])) }
func s16(b []byte, p int) int { return int(int16(binary.BigEndian.Uint16(b[p:]))) }
func tables(b []byte, off int) map[string][]byte {
	m := map[string][]byte{}
	for i := 0; i < u16(b, off+4); i++ {
		p := off + 12 + 16*i
		a, n := u32(b, p+8), u32(b, p+12)
		m[string(b[p:p+4])] = b[a : a+n]
	}
	return m
}
func glyphs(t map[string][]byte) []string {
	if len(t["glyf"]) == 0 {
		return nil
	}
	n := u16(t["maxp"], 4)
	format := u16(t["head"], 50)
	loc := func(i int) int {
		if format == 0 {
			return u16(t["loca"], 2*i) * 2
		}
		return u32(t["loca"], 4*i)
	}
	out := make([]string, n)
	for g := 0; g < n; g++ {
		a, z := loc(g), loc(g+1)
		if a == z {
			continue
		}
		b := t["glyf"][a:z]
		nc := s16(b, 0)
		v := []int{nc, s16(b, 2), s16(b, 4), s16(b, 6), s16(b, 8)}
		p := 10
		if nc < 0 {
			more, inst := true, false
			for more {
				f := u16(b, p)
				size := 6
				if f&1 != 0 {
					size = 8
				}
				if f&8 != 0 {
					size += 2
				} else if f&64 != 0 {
					size += 4
				} else if f&128 != 0 {
					size += 8
				}
				for _, x := range b[p : p+size] {
					v = append(v, int(x))
				}
				p += size
				more = f&32 != 0
				inst = inst || f&256 != 0
			}
			if inst {
				n := u16(b, p)
				v = append(v, n)
				for _, x := range b[p+2 : p+2+n] {
					v = append(v, int(x))
				}
			}
			out[g] = fmt.Sprint(v)
			continue
		}
		if nc == 0 {
			continue
		}
		n := 0
		for i := 0; i < nc; i++ {
			n = u16(b, p) + 1
			v = append(v, n-1)
			p += 2
		}
		il := u16(b, p)
		p += 2
		v = append(v, il)
		for _, x := range b[p : p+il] {
			v = append(v, int(x))
		}
		p += il
		flags := make([]int, 0, n)
		for len(flags) < n {
			f := int(b[p])
			p++
			run := 1
			if f&8 != 0 {
				run += int(b[p])
				p++
			}
			for i := 0; i < run; i++ {
				flags = append(flags, f)
			}
		}
		xs, ys := make([]int, n), make([]int, n)
		for axis, coords := range [][]int{xs, ys} {
			value := 0
			for i, f := range flags {
				short, same := 2, 16
				if axis == 1 {
					short, same = 4, 32
				}
				d := 0
				if f&short != 0 {
					d = int(b[p])
					p++
					if f&same == 0 {
						d = -d
					}
				} else if f&same == 0 {
					d = s16(b, p)
					p += 2
				}
				value += d
				coords[i] = value
			}
		}
		for i, f := range flags {
			v = append(v, xs[i], ys[i], f&1)
			if i == 0 {
				v = append(v, f&64)
			}
		}
		out[g] = fmt.Sprint(v)
	}
	return out
}
func unwrap(b []byte) (out []byte, code int32) {
	o := port.NewCells()
	code = woff2.W2Unwrap(b, o)
	for i := int32(0); i < port.CellsLen(o); i++ {
		out = append(out, byte(port.CellsAt(o, i)))
	}
	return
}
func main() {
	repo := os.Args[1]
	dir := filepath.Join(repo, "test/woff2")
	var rows []struct{ Woff2, Source, Sha256 string }
	b, e := os.ReadFile(filepath.Join(dir, "sources.json"))
	if e != nil {
		panic(e)
	}
	if e = json.Unmarshal(b, &rows); e != nil {
		panic(e)
	}
	pass, fail := 0, 0
	check := func(ok bool, s string) {
		if ok {
			pass++
		} else {
			fmt.Println("FAIL", s)
			fail++
		}
	}
	check(len(rows) >= 11, "fixture count")
	var sample []byte
	for _, row := range rows {
		src, e := os.ReadFile(filepath.Join(repo, row.Source))
		if e != nil {
			panic(e)
		}
		sum := sha256.Sum256(src)
		check(hex.EncodeToString(sum[:]) == row.Sha256, row.Woff2+" source checksum")
		packed, e := os.ReadFile(filepath.Join(dir, row.Woff2))
		if e != nil {
			panic(e)
		}
		start := time.Now()
		got, code := unwrap(packed)
		check(code == 0, row.Woff2+fmt.Sprint(" decode ", code))
		if code != 0 {
			continue
		}
		fmt.Printf("  %s: %d -> %d bytes, %s\n", row.Woff2, len(packed), len(got), time.Since(start))
		wantT, gotT := tables(src, 0), tables(got, 0)
		wg, gg := glyphs(wantT), glyphs(gotT)
		check(fmt.Sprint(wg) == fmt.Sprint(gg), row.Woff2+" glyph coordinates/contours/flags/instructions/components/bounds")
		for tag, w := range wantT {
			g, ok := gotT[tag]
			if tag == "DSIG" {
				continue
			}
			check(ok, row.Woff2+" has "+tag)
			if !ok {
				continue
			}
			if (tag == "glyf" || tag == "loca") && !strings.Contains(row.Woff2, "null") && !strings.Contains(row.Woff2, "hmtx-raw") {
				continue
			}
			if tag == "head" {
				w = append([]byte(nil), w...)
				g = append([]byte(nil), g...)
				for i := 8; i < 12; i++ {
					w[i] = 0
					g[i] = 0
				}
				w[16] |= 8 /* compressor sets bit 11 */
			}
			check(bytes.Equal(g, w), row.Woff2+" byte-identical "+tag)
		}
		check(uint32sum(got) == 0xb1b0afba, row.Woff2+" whole-font checksum")
		if row.Woff2 == "SubsetLatin.woff2" {
			sample = packed
		}
	}
	// Collections: every member survives and table offsets are relative to TTC.
	packed, e := os.ReadFile(filepath.Join(dir, "LatinCollection.woff2"))
	if e != nil {
		panic(e)
	}
	got, c := unwrap(packed)
	check(c == 0, "collection decode")
	if c == 0 {
		check(string(got[:4]) == "ttcf" && u32(got, 8) == 2, "collection header")
		for i, name := range []string{"SubsetLatin", "LookupsLatin"} {
			src, _ := os.ReadFile(filepath.Join(repo, "test/fonts", name+".ttf"))
			check(fmt.Sprint(glyphs(tables(got, u32(got, 12+i*4)))) == fmt.Sprint(glyphs(tables(src, 0))), "collection "+name)
		}
	}

	packed, e = os.ReadFile(filepath.Join(dir, "LatinCollectionV2.woff2"))
	if e != nil {
		panic(e)
	}
	got, c = unwrap(packed)
	check(c == 0, "collection v2 decode")
	if c == 0 {
		check(u32(got, 4) == 0x20000 && u32(got, 20) == 0 && u32(got, 24) == 0 && u32(got, 28) == 0, "TTC v2 null DSIG fields")
	}
	baseline, c := unwrap(sample)
	check(c == 0, "advisory control")
	for _, at := range []int{14, 15, 16, 17, 18, 19} {
		b := append([]byte(nil), sample...)
		b[at] = 255
		got, c := unwrap(b)
		check(c == 0 && bytes.Equal(got, baseline), fmt.Sprint("W3C 3.2 ignored reserved/totalSfntSize byte ", at))
	}
	b, e = os.ReadFile(filepath.Join(dir, "SubsetLatin-extras.woff2"))
	if e != nil {
		panic(e)
	}
	before, c := unwrap(b)
	check(c == 0, "extra block control")
	for _, at := range []int{u32(b, 28), u32(b, 40)} {
		bad := append([]byte(nil), b...)
		bad[at] ^= 255
		got, c := unwrap(bad)
		check(c == 0 && bytes.Equal(got, before), "metadata/private content cannot alter font")
	}
	// Every truncation of a real transformed font; bounded malformed headers.
	for i := 0; i < len(sample); i++ {
		o, c := unwrap(sample[:i])
		check(c != 0 && len(o) == 0, fmt.Sprint("truncate ", i))
	}
	for _, p := range []int{0, 8, 12, 20, 28, 32, 36, 40, 44, 48, 49, 50} {
		b := append([]byte(nil), sample...)
		b[p] ^= 255
		o, c := unwrap(b)
		check(c != 0 && len(o) == 0, fmt.Sprint("corruption ", p))
	}
	if fail == 0 {
		benchmark(dir)
	}
	fmt.Printf("woff2: %d/%d\n", pass, pass+fail)
	if fail > 0 {
		os.Exit(1)
	}
}
func uint32sum(b []byte) uint32 {
	var s uint32
	for i, v := range b {
		s += uint32(v) << uint(24-(i%4)*8)
	}
	return s
}

func benchmark(dir string) {
	names, _ := filepath.Glob(filepath.Join(dir, "*.woff2"))
	data := make([][]byte, len(names))
	wall, cpu := make([][]float64, len(names)), make([][]float64, len(names))
	for i, p := range names {
		data[i], _ = os.ReadFile(p)
	}
	usage := func() float64 {
		var r syscall.Rusage
		if syscall.Getrusage(syscall.RUSAGE_SELF, &r) != nil {
			panic("rusage")
		}
		return float64(r.Utime.Sec+r.Stime.Sec)*1000 + float64(r.Utime.Usec+r.Stime.Usec)/1000
	}
	for run := 0; run < 11; run++ {
		for j := range names {
			i := (j + run) % len(names)
			c0 := usage()
			t := time.Now()
			_, code := unwrap(data[i])
			elapsed := float64(time.Since(t)) / 1e6
			c1 := usage()
			if code != 0 {
				panic("benchmark decode refused")
			}
			wall[i] = append(wall[i], elapsed)
			cpu[i] = append(cpu[i], c1-c0)
		}
	}
	for i, p := range names {
		fmt.Printf("  decode raw %s: wall_ms=%v cpu_ms=%v\n", filepath.Base(p), wall[i], cpu[i])
		sort.Float64s(wall[i])
		sort.Float64s(cpu[i])
		fmt.Printf("  decode %s: n=11 wall_ms min=%.3f median=%.3f cpu_ms min=%.3f median=%.3f\n", filepath.Base(p), wall[i][0], wall[i][5], cpu[i][0], cpu[i][5])
	}
}
