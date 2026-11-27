// Dev harness: register dictionary files and print refusals, or the breaks of
// words read from stdin (one per line) as `word<TAB>hy-phen-ated`.
//
//	regall FILE:FORMAT...            refusal or ok per file
//	regall -words TAG FILE:FORMAT    breaks of each stdin word, minima 1/1
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"nome/hyphen"
	"nome/hyphenreg"
	"nome/port"
)

func reg(tag, spec string) (*port.Cells, string) {
	i := strings.LastIndex(spec, ":")
	file, format := spec[:i], spec[i+1:]
	b, err := os.ReadFile(file)
	if err != nil {
		panic(err)
	}
	list, msg := port.NewCells(), port.NewBytes()
	if hyphenreg.HrRegister(list, []byte(tag), []byte(format), b, msg) != 1 {
		return nil, string(msg.V)
	}
	return list, ""
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-words" {
		tag := os.Args[2]
		list, msg := reg(tag, os.Args[3])
		if list == nil {
			fmt.Println("REFUSED", msg)
			os.Exit(1)
		}
		packed := port.NewBytes()
		hyphenreg.HrPack(list, packed)
		blob := packed.V
		langs := port.NewCells()
		for _, c := range tag {
			langs.V = append(langs.V, int32(c))
		}
		d := hyphen.HyRegisteredFind(blob, langs, 0, int32(len(langs.V)))
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			w := strings.TrimSpace(sc.Text())
			if w == "" || !utf8.ValidString(w) {
				continue
			}
			word := port.NewCells()
			for _, r := range w {
				word.V = append(word.V, int32(r))
			}
			dotted, out, alt := port.NewCells(), port.NewCells(), port.NewCells()
			hyphen.HyBreaksIn(blob, word, dotted, out, alt, hyphen.HyLeft(blob, d), hyphen.HyRight(blob, d), d)
			rs := []rune(w)
			var sb strings.Builder
			k := 0
			for i, r := range rs {
				if k < len(out.V) && int(out.V[k]) == i {
					if a := alt.V[k]; a >= 0 {
						for j := int32(0); j < hyphen.HyAltLength(blob, a); j++ {
							sb.WriteRune(rune(hyphen.HyAltLetter(blob, a, j)))
						}
					}
					sb.WriteString("=")
					k++
				}
				sb.WriteRune(r)
			}
			fmt.Printf("%s\t%s\n", w, sb.String())
		}
		return
	}
	for _, spec := range os.Args[1:] {
		list, msg := reg("xx", spec)
		if list == nil {
			fmt.Printf("REFUSED %s: %s\n", spec, msg)
		} else {
			units := port.NewCells()
			n := hyphenreg.HrUnits(list, []byte("xx"), units)
			fmt.Printf("ok      %s (%d units, %d cells)\n", spec, n, len(list.V))
		}
	}
}
