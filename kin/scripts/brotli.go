package main

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"nome/brotli"
	"nome/brotlidata"
	"nome/port"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func decode(b []byte, limit int32) (out []byte, code int32) {
	defer func() {
		if r := recover(); r != nil {
			panic(fmt.Sprintf("input %x: %v", b[:min(24, len(b))], r))
		}
	}()
	o := port.NewBytes()
	code = brotli.BrDecode(b, o, limit)
	out = append([]byte(nil), port.BytesBlob(o)...)
	return
}
func main() {
	dir := filepath.Join(os.Args[1], "test/brotli")
	files, _ := filepath.Glob(filepath.Join(dir, "*.compressed*"))
	pass, fail := 0, 0
	start := time.Now()
	total := 0
	check := func(ok bool, name string) {
		if ok {
			pass++
		} else {
			fail++
			fmt.Println("FAIL", name)
		}
	}

	// Published RFC 7932 check values, independent of this implementation.
	dict := make([]byte, 122784)
	for i := range dict {
		dict[i] = byte(brotlidata.BdWord(0, int32(i)))
	}
	check(crc32.ChecksumIEEE(dict) == 0x5136cb04, "RFC Appendix A dictionary CRC")
	for i, want := range []uint32{0x8e91efb7, 0xd01a32f4, 0x0dd7a0d6} {
		start := 1024 + i*256
		if i == 2 {
			start = 1792
		}
		b := make([]byte, 256)
		for j := range b {
			b[j] = byte(brotlidata.BdContextData[start+j])
		}
		check(crc32.ChecksumIEEE(b) == want, fmt.Sprintf("RFC literal context LUT %d CRC", i))
	}
	var trans []byte
	for i := 0; i < 121; i++ {
		pre, op, suf := brotlidata.BdTransformData[i*3], brotlidata.BdTransformData[i*3+1], brotlidata.BdTransformData[i*3+2]
		for _, idx := range []int32{pre} {
			at := brotlidata.BdAffixAtData[idx]
			n := brotlidata.BdAffixData[at]
			for j := int32(0); j < n; j++ {
				trans = append(trans, byte(brotlidata.BdAffixData[at+1+j]))
			}
			trans = append(trans, 0)
		}
		if op == 10 {
			op = 1
		} else if op == 11 {
			op = 2
		} else if op >= 12 {
			op -= 9
		} else if op >= 1 {
			op += 11
		}
		trans = append(trans, byte(op))
		at := brotlidata.BdAffixAtData[suf]
		n := brotlidata.BdAffixData[at]
		for j := int32(0); j < n; j++ {
			trans = append(trans, byte(brotlidata.BdAffixData[at+1+j]))
		}
		trans = append(trans, 0)
	}
	check(len(trans) == 648 && crc32.ChecksumIEEE(trans) == 0x3d965f81, "RFC Appendix B transform CRC")
	var transformed []byte
	word := port.NewCells()
	for n := int32(4); n <= 24; n++ {
		size := int32(1) << uint(brotlidata.BdSizebitsData[n])
		for _, idx := range []int32{0, size - 1} {
			for tr := int32(0); tr < 121; tr++ {
				code := brotli.BrDictionary(n, tr*size+idx, word)
				check(code == 0, "dictionary transform accepted")
				transformed = append(transformed, byte(port.CellsLen(word)))
				for j := int32(0); j < port.CellsLen(word); j++ {
					transformed = append(transformed, byte(port.CellsAt(word, j)))
				}
			}
		}
	}
	check(len(transformed) == 84834 && crc32.ChecksumIEEE(transformed) == 0xb29380fc, "5082 dictionary transforms against official C decoder")
	for _, file := range files {
		b, e := os.ReadFile(file)
		if e != nil {
			panic(e)
		}
		want, e := os.ReadFile(strings.Split(file, ".compressed")[0])
		if e != nil {
			panic(e)
		}
		got, c := decode(b, int32(len(want)))
		check(c == 0 && bytes.Equal(got, want), fmt.Sprintf("%s code=%d got=%d want=%d", filepath.Base(file), c, len(got), len(want)))
		total += len(want)
		if len(want) > 0 {
			got, c = decode(b, int32(len(want)-1))
			check(c == 3 && len(got) == 0, filepath.Base(file)+" output cap")
		}
		for _, cut := range []int{0, len(b) / 2, len(b) - 1} {
			if cut < 0 {
				continue
			}
			_, c = decode(b[:cut], int32(len(want)))
			check(c != 0, fmt.Sprintf("%s truncate %d", filepath.Base(file), cut))
		}
		_, c = decode(append(append([]byte(nil), b...), 0), int32(len(want)))
		check(c != 0, filepath.Base(file)+" trailing byte")
	}
	check(len(files) > 0, "nonempty official corpus")
	// RFC 7932 §11.1 trivial encoder: uncompressed block followed by final empty.
	for _, n := range []int{0, 1, 9, 256, 4096} {
		want := make([]byte, n)
		for i := range want {
			want[i] = byte(i)
		}
		var b []byte
		if n == 0 {
			b = []byte{0x06}
		} else {
			v := n - 1
			b = []byte{0x00 | byte(v<<4), byte(v >> 4), byte(v>>12) | 0x10}
			b = append(b, want...)
			b = append(b, 3)
		}
		got, c := decode(b, int32(n))
		check(c == 0 && bytes.Equal(got, want), fmt.Sprintf("RFC uncompressed %d code=%d", n, c))
	}
	// Reproducible malformed input sweep; refusal must never panic or retain bytes.
	seed := uint32(7932)
	for n := 0; n < 256; n++ {
		b := make([]byte, n)
		for i := range b {
			seed = seed*1664525 + 1013904223
			b[i] = byte(seed >> 24)
		}
		out, c := decode(b, 65536)
		check(c == 0 || len(out) == 0, fmt.Sprintf("malformed %d", n))
	}
	fmt.Printf("brotli: %d/%d; %d official streams; %d decoded bytes in %s\n", pass, pass+fail, len(files), total, time.Since(start))
	if fail > 0 {
		os.Exit(1)
	}
}
