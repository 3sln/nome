package main

// Does nome find line break opportunities where UAX #14 says?
//
// Two corpora, and they fail for different reasons.
//
//	THE TABLE, against the UCD files it was generated from, for every one of
//	the 1114112 code points. A conformance file exercises the code points it
//	happens to contain; a table can be wrong everywhere else.
//
//	THE RULES, against `LineBreakTest.txt` -- Unicode's own, every line of it.
//
// The Go parse of the block defaults is deliberately a SECOND one. They are
// stated in English inside comments, so both readers have to find them, and
// a generator that agreed with itself would prove nothing.
import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/linebreak"
	"nome/port"
)

const maxCP = 0x110000

var classNames = []string{
	"XX", "AI", "AK", "AL", "AP", "AS", "B2", "BA", "BB", "BK", "CB", "CJ",
	"CL", "CM", "CP", "CR", "EB", "EM", "EX", "GL", "H2", "H3", "HH", "HL",
	"HY", "ID", "IN", "IS", "JL", "JT", "JV", "LF", "NL", "NS", "NU", "OP",
	"PO", "PR", "QU", "RI", "SA", "SG", "SP", "SY", "VF", "VI", "WJ", "ZW",
	"ZWJ",
}

func classNumber(s string) (int32, bool) {
	for i, n := range classNames {
		if n == s {
			return int32(i), true
		}
	}
	return 0, false
}

// ucdLines walks a UCD data file, handing each data line's fields to `data`
// and every comment line to `comment` -- which `LineBreak.txt` needs, because
// its block defaults are prose.
func ucdLines(path string, data func(a, b int32, fields []string),
	comment func(string)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		raw := sc.Text()
		if comment != nil && strings.HasPrefix(strings.TrimSpace(raw), "#") {
			comment(raw)
		}
		s := raw
		if i := strings.Index(s, "#"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		fields := strings.Split(s, ";")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		cps := fields[0]
		lo, hi := cps, cps
		if i := strings.Index(cps, ".."); i >= 0 {
			lo, hi = cps[:i], cps[i+2:]
		}
		a, e1 := strconv.ParseInt(lo, 16, 32)
		b, e2 := strconv.ParseInt(hi, 16, 32)
		if e1 != nil || e2 != nil {
			continue
		}
		data(int32(a), int32(b), fields)
	}
	return sc.Err()
}

var missingRe = regexp.MustCompile(
	`^#\s*@missing:\s*([0-9A-Fa-f]+)\.\.([0-9A-Fa-f]+);\s*(\S+)`)

// longClass maps the long Line_Break names the `@missing:` lines use onto the
// short ones the entries use, out of PropertyValueAliases.txt.
func longClass(repo string) (map[string]string, error) {
	out := map[string]string{}
	f, err := os.Open(filepath.Join(repo, "test", "linebreak",
		"PropertyValueAliases.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		p := strings.Split(line, ";")
		for i := range p {
			p[i] = strings.TrimSpace(p[i])
		}
		if len(p) < 3 || p[0] != "lb" {
			continue
		}
		for _, name := range p[1:] {
			out[name] = p[1]
		}
	}
	return out, sc.Err()
}

func checkTable(repo string, pass *int, note func(string)) {
	want := make([]int32, maxCP)
	flags := make([]int32, maxCP)

	long, err := longClass(repo)
	if err != nil || len(long) < 48 {
		note(fmt.Sprintf("only %d Line_Break aliases: %v", len(long), err))
		return
	}
	number := func(name string) (int32, bool) {
		short, ok := long[name]
		if !ok {
			short = name
		}
		return classNumber(short)
	}

	// --- the defaults, out of the `@missing` lines --------------------------
	//
	// THEY ARE COMMENTS, and they are also not the same ranges the prose in
	// `LineBreak.txt` states -- Supplemental Arrows-C is in the prose's Plane 1
	// range and not in these, and the conformance file agrees with these.
	path := filepath.Join(repo, "test", "linebreak", "DerivedLineBreak.txt")
	defaults := 0
	err = ucdLines(path,
		func(a, b int32, f []string) {},
		func(line string) {
			m := missingRe.FindStringSubmatch(line)
			if m == nil {
				return
			}
			v, ok := number(m[3])
			if !ok {
				note(fmt.Sprintf("@missing names %q", m[3]))
				return
			}
			defaults++
			a, _ := strconv.ParseInt(m[1], 16, 32)
			b, _ := strconv.ParseInt(m[2], 16, 32)
			for cp := a; cp <= b; cp++ {
				want[cp] = v
			}
		})
	if err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	if defaults < 9 {
		note(fmt.Sprintf("only %d `@missing:` lines; the file has ten and they "+
			"are the block defaults", defaults))
	} else {
		*pass++
	}

	// --- and the entries over the top --------------------------------------
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		v, ok := number(f[1])
		if !ok {
			note(fmt.Sprintf("DerivedLineBreak.txt: unknown class %q", f[1]))
			return
		}
		for cp := a; cp <= b; cp++ {
			want[cp] = v
		}
	}, nil); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}

	// --- the source file, as a cross-check ----------------------------------
	listed := 0
	bad := 0
	if err := ucdLines(filepath.Join(repo, "test", "linebreak",
		"LineBreak.txt"), func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		v, ok := number(f[1])
		if !ok {
			note(fmt.Sprintf("LineBreak.txt: unknown class %q", f[1]))
			return
		}
		for cp := a; cp <= b; cp++ {
			listed++
			if want[cp] != v && bad < 4 {
				bad++
				note(fmt.Sprintf("U+%04X: LineBreak.txt says %s, "+
					"DerivedLineBreak.txt says %s", cp, classNames[v],
					classNames[want[cp]]))
			}
		}
	}, nil); err != nil {
		note(fmt.Sprintf("cannot read LineBreak.txt: %v", err))
		return
	}
	if listed < 100000 {
		note(fmt.Sprintf("LineBreak.txt listed only %d code points", listed))
	} else if bad == 0 {
		*pass++
	}

	// --- the flags ----------------------------------------------------------
	gc := make([]string, maxCP)
	for i := range gc {
		gc[i] = "Cn"
	}
	path = filepath.Join(repo, "test", "linebreak",
		"DerivedGeneralCategory.txt")
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		for cp := a; cp <= b; cp++ {
			gc[cp] = f[1]
		}
	}, nil); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	for cp := int32(0); cp < maxCP; cp++ {
		switch gc[cp] {
		case "Mn", "Mc":
			flags[cp] |= 1
		case "Pi":
			flags[cp] |= 2
		case "Pf":
			flags[cp] |= 4
		}
	}
	path = filepath.Join(repo, "test", "linebreak", "emoji-data.txt")
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 || f[1] != "Extended_Pictographic" {
			return
		}
		for cp := a; cp <= b; cp++ {
			if gc[cp] == "Cn" {
				flags[cp] |= 8
			}
		}
	}, nil); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}
	path = filepath.Join(repo, "test", "linebreak", "EastAsianWidth.txt")
	// TWO SETS OUT OF ONE FILE, because UAX #14 and css-text-3 do not want the
	// same one: LB19a and LB30 read W, F or H, and css-text-3 5.2's suffix and
	// prefix rules read "Ambiguous, Fullwidth, or Wide". H is in the first and
	// A in the second, so one bit cannot serve both.
	if err := ucdLines(path, func(a, b int32, f []string) {
		if len(f) < 2 {
			return
		}
		if f[1] == "W" || f[1] == "F" || f[1] == "H" {
			for cp := a; cp <= b; cp++ {
				flags[cp] |= 16
			}
		}
		if f[1] == "A" || f[1] == "F" || f[1] == "W" {
			for cp := a; cp <= b; cp++ {
				flags[cp] |= 32
			}
		}
	}, nil); err != nil {
		note(fmt.Sprintf("cannot read %s: %v", path, err))
		return
	}

	bad = 0
	for cp := int32(0); cp < maxCP; cp++ {
		if linebreak.LbRawClass(cp) == want[cp] &&
			linebreak.LbFlags(cp) == flags[cp] {
			*pass++
		} else if bad++; bad <= 4 {
			note(fmt.Sprintf("U+%04X: class %s flags %d, want %s flags %d", cp,
				classNames[linebreak.LbRawClass(cp)], linebreak.LbFlags(cp),
				classNames[want[cp]], flags[cp]))
		}
	}
	if bad > 4 {
		note(fmt.Sprintf("... and %d more wrong rows", bad-4))
	}
	fmt.Printf("  %d code points against DerivedLineBreak.txt, LineBreak.txt "+
		"and three more\n", maxCP)
}

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	note := func(what string) {
		fail++
		if verbose && len(shown) < 20 {
			shown = append(shown, "    "+what)
		}
	}

	checkTable(repo, &pass, note)

	// --- LineBreakTest.txt ---------------------------------------------------
	//
	// Each line is a sequence of `÷` and `×` around code points: a break
	// opportunity or none at every position, including before the first
	// character and after the last.
	text := port.NewCells()
	cases := 0
	// The tailoring in force for the rows being read: nought until a
	// `@tailor` directive says otherwise, which is what the two untailored
	// files are read with.
	tailor := int32(0)
	strictNames := map[string]int32{"auto": linebreak.LbAuto(),
		"loose": linebreak.LbLoose(), "normal": linebreak.LbNormal(),
		"strict": linebreak.LbStrict(), "anywhere": linebreak.LbAnywhere()}
	wordNames := map[string]int32{"normal": linebreak.LbWbNormal(),
		"keep-all": linebreak.LbWbKeepAll(),
		"break-all": linebreak.LbWbBreakAll()}
	for _, name := range []string{"LineBreakTest.txt", "extra.txt",
		"tailor.txt"} {
		path := filepath.Join(repo, "test", "linebreak", name)
		f, err := os.Open(path)
		if err != nil {
			fmt.Printf("  FAIL cannot open %s: %v\n", path, err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		line := 0
		for sc.Scan() {
			line++
			s := sc.Text()
			if i := strings.Index(s, "#"); i >= 0 {
				s = s[:i]
			}
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			fields := strings.Fields(s)
			if fields[0] == "@tailor" {
				if len(fields) != 3 && len(fields) != 4 {
					note(fmt.Sprintf("%s line %d: @tailor wants a line-break, "+
						"a word-break and optionally a writing system", name,
						line))
					continue
				}
				st, ok1 := strictNames[fields[1]]
				wb, ok2 := wordNames[fields[2]]
				if !ok1 || !ok2 {
					note(fmt.Sprintf("%s line %d: %q %q is not a tailoring",
						name, line, fields[1], fields[2]))
					continue
				}
				// css-text-3 5.2 asks whether the writing system is Chinese or
				// Japanese, which is one bit and not a language tag.
				cjk := int32(0)
				if len(fields) == 4 {
					switch fields[3] {
					case "cjk":
						cjk = 1
					case "other":
						cjk = 0
					default:
						note(fmt.Sprintf("%s line %d: %q is not cjk or other",
							name, line, fields[3]))
						continue
					}
				}
				tailor = linebreak.LbTailor(st, wb, cjk)
				continue
			}
			var cps []int32
			var wantBreak []bool // one per position: before cp[i], then after the last
			ok := true
			for _, w := range fields {
				switch w {
				case "÷":
					wantBreak = append(wantBreak, true)
				case "×":
					wantBreak = append(wantBreak, false)
				default:
					v, err := strconv.ParseInt(w, 16, 32)
					if err != nil {
						ok = false
						continue
					}
					cps = append(cps, int32(v))
				}
			}
			if !ok || len(wantBreak) != len(cps)+1 {
				note(fmt.Sprintf("%s line %d: %d marks for %d code points",
					name, line, len(wantBreak), len(cps)))
				continue
			}
			cases++
			port.CellsDrop(text, 0)
			for _, cp := range cps {
				port.CellsPush(text, cp)
			}
			bad := -1
			for i := range wantBreak {
				// Position i is the boundary before code point i, which the
				// algorithm calls the break between i-1 and i.
				got := linebreak.LbBreakBetweenT(tailor, text, int32(i)-1) != 0
				if got != wantBreak[i] {
					bad = i
					break
				}
				// AND THE UNTAILORED ENTRY POINT IS THE UNTAILORED TAILORING,
				// which is the delegation this file's first two corpora prove
				// and the third would hide.
				if tailor == 0 &&
					linebreak.LbBreakBetween(text, int32(i)-1) !=
						linebreak.LbBreakBetweenT(0, text, int32(i)-1) {
					bad = i
					break
				}
			}
			if bad >= 0 {
				note(fmt.Sprintf("%s line %d: position %d is %v, want %v -- %s",
					name, line, bad, !wantBreak[bad], wantBreak[bad], s))
				continue
			}
			pass++
			// AND A MANDATORY BREAK IS NEVER TAILORED AWAY, over every
			// position of every case against every tailoring: css-text-3
			// changes where a line MAY end, and a hard break is the document
			// saying where one DOES. Fifteen tailorings over nineteen thousand
			// cases, which is the cheapest place this invariant can live.
			hard := ""
			for st := int32(0); st <= 4 && hard == ""; st++ {
				for wb := int32(0); wb <= 2; wb++ {
					t := linebreak.LbTailor(st, wb, 1)
					for i := int32(-1); i < int32(len(cps)); i++ {
						if linebreak.LbBreakBetween(text, i) == 2 &&
							linebreak.LbBreakBetweenT(t, text, i) != 2 {
							hard = fmt.Sprintf("%s line %d: position %d is a "+
								"hard break and tailoring %d makes it %d",
								name, line, i, t,
								linebreak.LbBreakBetweenT(t, text, i))
							break
						}
					}
					if hard != "" {
						break
					}
				}
			}
			if hard != "" {
				note(hard)
				continue
			}
			pass++
		}
		f.Close()
	}
	fmt.Printf("  %d cases from LineBreakTest.txt, extra.txt and tailor.txt\n",
		cases)
	if cases < 9000 {
		fmt.Printf("  FAIL only %d cases; the file has over nine thousand\n",
			cases)
		fail++
	}
	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  linebreak: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
