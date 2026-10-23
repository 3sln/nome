package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"nome/port"
	"nome/webp"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

func cpu() float64 {
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		panic(err)
	}
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}
func reference(path string, w, h int32) image.Image {
	if strings.HasPrefix(filepath.Base(path), "animated-") {
		raw, e := os.ReadFile(strings.TrimSuffix(path, ".webp") + ".rgba")
		if e != nil {
			panic(e)
		}
		if len(raw) != int(4*w*h) {
			panic("animation reference size")
		}
		return &image.NRGBA{Pix: raw, Stride: int(4 * w), Rect: image.Rect(0, 0, int(w), int(h))}
	}
	raw, e := exec.Command("dwebp", path, "-nofancy", "-quiet", "-o", "-").Output()
	if e != nil {
		panic(e)
	}
	im, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		panic(e)
	}
	return im
}
func decode(b []byte) (status int32, pix, info *port.Cells) {
	pix, info = port.NewCells(), port.NewCells()
	defer func() {
		if p := recover(); p != nil {
			fmt.Println("FAIL decoder panic", p)
			status = 99
		}
	}()
	status = webp.WpDecode(b, pix, info)
	return
}
func same(a, b *port.Cells) bool {
	if port.CellsLen(a) != port.CellsLen(b) {
		return false
	}
	for i := int32(0); i < port.CellsLen(a); i++ {
		if port.CellsAt(a, i) != port.CellsAt(b, i) {
			return false
		}
	}
	return true
}
func find(b []byte, tag string) int {
	for p := 12; p+8 <= len(b); {
		if string(b[p:p+4]) == tag {
			return p
		}
		n := int(binary.LittleEndian.Uint32(b[p+4:]))
		p += 8 + n + (n & 1)
	}
	return -1
}
func main() {
	root := os.Args[1]
	checks, fail, pixels := 0, 0, int64(0)
	check := func(name string, ok bool) {
		checks++
		if !ok {
			fail++
			fmt.Println("FAIL", name)
		}
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/webp/sha256.json"))
	if e != nil {
		panic(e)
	}
	var hashes map[string]string
	if e = json.Unmarshal(raw, &hashes); e != nil {
		panic(e)
	}
	for name, digest := range hashes {
		if !strings.HasSuffix(name, ".rgba") {
			continue
		}
		oracle, err := os.ReadFile(filepath.Join(root, "test/webp", name))
		if err != nil {
			panic(err)
		}
		check("libwebp animation oracle hash "+name, fmt.Sprintf("%x", sha256.Sum256(oracle)) == digest)
	}
	files, e := filepath.Glob(filepath.Join(root, "test/webp/*.webp"))
	if e != nil || len(files) < 60 {
		panic("missing WebP corpus")
	}
	for _, path := range files {
		b, e := os.ReadFile(path)
		if e != nil {
			panic(e)
		}
		check("fixture hash "+filepath.Base(path), fmt.Sprintf("%x", sha256.Sum256(b)) == hashes[filepath.Base(path)])
		status, out, info := decode(b)
		w, h := int32(0), int32(0)
		if port.CellsLen(info) >= 2 {
			w, h = port.CellsAt(info, 0), port.CellsAt(info, 1)
		}
		good := status == 0 && port.CellsLen(out) == 4*w*h && w > 0 && h > 0
		maxerr, mismatches := int32(0), 0
		if good {
			im := reference(path, w, h)
			good = im.Bounds().Dx() == int(w) && im.Bounds().Dy() == int(h)
			for y := int32(0); y < h; y++ {
				for x := int32(0); x < w; x++ {
					co := color.NRGBAModel.Convert(im.At(int(x), int(y))).(color.NRGBA)
					for c, v := range []byte{co.R, co.G, co.B, co.A} {
						got := port.CellsAt(out, 4*(y*w+x)+int32(c))
						delta := got - int32(v)
						if delta < 0 {
							delta = -delta
						}
						if delta > maxerr {
							maxerr = delta
						}
						if delta != 0 {
							mismatches++
							good = false
							if mismatches <= 3 {
								fmt.Printf("pixel %d %d c%d got%d want%d\n", x, y, c, got, v)
							}
						}
					}
				}
			}
		}
		check("pixel exact "+filepath.Base(path), good)
		fmt.Printf("  %s status=%d pixels=%d max-sample-error=%d mismatches=%d\n", filepath.Base(path), status, w*h, maxerr, mismatches)
		pixels += int64(w) * int64(h)
	}
	// Every prefix of a complete tiny container must refuse without partial output.
	tiny, e := os.ReadFile(filepath.Join(root, "test/webp/lossless-solid-m0.webp"))
	if e != nil {
		panic(e)
	}
	for n := 0; n < len(tiny); n++ {
		status, out, _ := decode(tiny[:n])
		check(fmt.Sprintf("truncated container %d", n), status != 0 && status != 99 && port.CellsLen(out) == 0)
	}
	// Input that looks like RIFF must not allocate from a claimed huge canvas.
	alpha, e := os.ReadFile(filepath.Join(root, "test/webp/lossy-alpha-filter3-c1.webp"))
	if e != nil {
		panic(e)
	}
	status, expected, _ := decode(alpha)
	if status != 0 {
		panic("alpha control")
	}
	altered := append([]byte(nil), alpha...)
	x := find(altered, "VP8X")
	a := find(altered, "ALPH")
	altered[x+8] |= 193
	altered[x+9] = 255
	altered[x+10] = 255
	altered[x+11] = 255
	altered[a+8] |= 240
	status, out, _ := decode(altered)
	check("reserved container and ALPH bits are ignored", status == 0 && same(out, expected))
	altered = append([]byte(nil), alpha...)
	for i := x + 12; i < x+18; i++ {
		altered[i] = 255
	}
	status, out, _ = decode(altered)
	check("canvas budget refuses before pixels", status != 0 && status != 99 && port.CellsLen(out) == 0)
	// Unknown odd-sized chunks have their own RIFF padding, never image bytes.
	altered = append([]byte(nil), tiny...)
	altered = append(altered, []byte{'t', 'e', 's', 't', 1, 0, 0, 0, 77, 0}...)
	binary.LittleEndian.PutUint32(altered[4:], uint32(len(altered)-8))
	status, out, _ = decode(altered)
	_, want, _ := decode(tiny)
	check("unknown padded chunk", status == 0 && same(out, want))
	fmt.Printf("webp: %d/%d; %d reference images; %d pixels, every RGBA sample exact\n", checks-fail, checks, len(files), pixels)
	if fail > 0 {
		os.Exit(1)
	}
	if len(os.Args) > 2 && os.Args[2] == "--measure" {
		names := []string{"lossless.webp", "lossy-opaque-q80.webp", "lossless-ref-yellow_rose.lossless.webp", "lossy-ref-blue-purple-pink-large.normal-filter.lossy.webp"}
		type sample struct {
			Wall float64 `json:"wall_ms"`
			CPU  float64 `json:"cpu_ms"`
		}
		data := map[string][]sample{}
		for round := 0; round < 12; round++ {
			for j := range names {
				name := names[(j+round)%len(names)]
				b, e := os.ReadFile(filepath.Join(root, "test/webp", name))
				if e != nil {
					panic(e)
				}
				startCPU, start := cpu(), time.Now()
				status, _, _ := decode(b)
				wall, used := float64(time.Since(start).Nanoseconds())/1e6, (cpu()-startCPU)*1000
				if status != 0 {
					panic("timed decode failed")
				}
				if round > 0 {
					data[name] = append(data[name], sample{wall, used})
				}
			}
		}
		summary := map[string]any{}
		for name, rows := range data {
			ws, cs := []float64{}, []float64{}
			for _, r := range rows {
				ws = append(ws, r.Wall)
				cs = append(cs, r.CPU)
			}
			sort.Float64s(ws)
			sort.Float64s(cs)
			summary[name] = map[string]any{"samples": rows, "wall_min_ms": ws[0], "wall_median_ms": ws[len(ws)/2], "cpu_min_ms": cs[0], "cpu_median_ms": cs[len(cs)/2]}
		}
		encoded, e := json.MarshalIndent(summary, "", "  ")
		if e != nil {
			panic(e)
		}
		if e = os.WriteFile(filepath.Join(root, "docs/research/data/d1162/decode.json"), append(encoded, '\n'), 0644); e != nil {
			panic(e)
		}
		fmt.Println("  decode min/median wall+CPU recorded (11 rotated rounds plus warmup)")
	}
}
