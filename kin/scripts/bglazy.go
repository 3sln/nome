// The Go arm of `bb bglazy` (BG2a, D1642; BG2b, D1660): every case rendered
// by `Engine.Render` -- the LAZY render -- and by the staged path (expand,
// resolve, project, emit) -- the EAGER form, SPEC 2.0.4 -- the two files
// compared byte for byte, and the eligibility report compared with the case's
// `want` lines. See kin/scripts/bglazy.

package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nome/nome"
	"nome/port"
	"nome/pull"
)

type part struct{ tag, kind, body string }

type kase struct {
	name  string
	parts []part
	want  []string
	held  []string
	doc   string
}

func read(path string) []kase {
	fh, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer fh.Close()
	var out []kase
	var cur kase
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasPrefix(t, "case "):
			cur = kase{name: strings.TrimSpace(t[5:])}
		case strings.HasPrefix(t, "expander "):
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 3)
			p := part{tag: f[0]}
			if len(f) > 1 {
				p.kind = f[1]
			}
			if len(f) > 2 {
				p.body = f[2]
			}
			cur.parts = append(cur.parts, p)
		case strings.HasPrefix(t, "want "):
			cur.want = append(cur.want, strings.TrimSpace(t[5:]))
		case strings.HasPrefix(t, "held "):
			cur.held = append(cur.held, strings.TrimSpace(t[5:]))
		default:
			cur.doc = t
			out = append(out, cur)
		}
	}
	return out
}

// config registers the case's expanders: per tag a shadow root, a children
// replacement, or an `ask` -- `ctx.expand` of the first element with a tag.
func config(k kase) *nome.Config {
	cfg := nome.NewConfig()
	tags := []string{}
	byTag := map[string][]part{}
	for _, p := range k.parts {
		if _, ok := byTag[p.tag]; !ok {
			tags = append(tags, p.tag)
		}
		byTag[p.tag] = append(byTag[p.tag], p)
	}
	for _, tag := range tags {
		ps := byTag[tag]
		cfg = cfg.Expander(tag, func(ctx *nome.Context) nome.Answer {
			var a nome.Answer
			for _, p := range ps {
				switch p.kind {
				case "shadow":
					a.Shadow = p.body
				case "children":
					a.Children = p.body
				case "ask":
					d := ctx.Document()
					for _, el := range d.Elements() {
						if d.TagName(el) == p.body {
							ctx.Expand(el)
							break
						}
					}
				}
			}
			return a
		})
	}
	return cfg
}

// report is the eligibility report without node numbers: `tag lazy` or
// `tag eager reason`, in the order the hosts were expanded.
func report(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		out = append(out, strings.Join(append([]string{f[0]}, f[2:]...), " "))
	}
	return out
}

func main() {
	windowOracle()
	financialOracle()
	eagerOracle()
	// bglazy CASES[,CASES...] [filter] [-v]: every case file in turn.
	filter, verbose := "", ""
	if len(os.Args) > 2 {
		filter = os.Args[2]
	}
	if len(os.Args) > 3 {
		verbose = os.Args[3]
	}
	var cases []kase
	for _, path := range strings.Split(os.Args[1], ",") {
		cases = append(cases, read(path)...)
	}
	m := nome.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800}
	pass, total, heldTotal := 0, 0, 0
	for _, k := range cases {
		if filter != "" && !strings.Contains(k.name, filter) {
			continue
		}
		total++
		fail := func(why string) {
			fmt.Printf("  FAIL %s: %s\n", k.name, why)
		}
		eng, err := nome.New(config(k))
		if err != nil {
			fail(err.Error())
			continue
		}
		// D1678: and the box mark checked on every box tree it builds
		// (kin/scripts/bglazy_order.go, `checkBoxMarks`).
		nome.BoxMarkCheck = true
		nome.BoxMarkHeld, nome.BoxMarkSizes, nome.BoxMarkFail = nil, nil, nil
		nome.UnitLines = nil
		sumChecked, sumDiffer, sumRecords := nome.HostSumChecked, nome.HostSumDiffer, nome.HostSumRecords
		lazy, err := eng.Render(k.doc, m)
		nome.BoxMarkCheck = false
		if err != nil {
			fail("lazy render: " + err.Error())
			continue
		}
		held, sizes, markFail := nome.BoxMarkHeld, nome.BoxMarkSizes, nome.BoxMarkFail
		unitLines := nome.UnitLines
		sumChecked, sumDiffer = nome.HostSumChecked-sumChecked, nome.HostSumDiffer-sumDiffer
		for i := range sumRecords {
			sumRecords[i] = nome.HostSumRecords[i] - sumRecords[i]
		}
		heldTotal += len(held)
		// THE STAGED PATH, the eager form: expand, resolve, the rule asked,
		// project, emit -- on a second engine, so nothing is shared.
		eng2, _ := nome.New(config(k))
		d, err := eng2.Expand(k.doc)
		if err != nil {
			fail("expand: " + err.Error())
			continue
		}
		if _, err := d.Resolve(eng2); err != nil {
			fail("resolve: " + err.Error())
			continue
		}
		got := report(d.LazyEligibility(eng2))
		p, err := eng2.Project(d, m)
		if err != nil {
			fail("project: " + err.Error())
			continue
		}
		eager, err := eng2.Emit(p, d)
		if err != nil {
			fail("emit: " + err.Error())
			continue
		}
		ok := true
		if !bytes.Equal(eager, lazy) {
			fail(fmt.Sprintf("the lazy path's PDF differs from the eager one (%d bytes, %d bytes)",
				len(lazy), len(eager)))
			ok = false
		}
		if strings.Join(got, "\n") != strings.Join(k.want, "\n") {
			fail("the eligibility report differs")
			ok = false
		}
		// D1678: the hosts the box tree held, in mark order, and the mark.
		if h := held; strings.Join(h, " ") != strings.Join(k.held, " ") {
			fail(fmt.Sprintf("held %q, want %q", h, k.held))
			ok = false
		}
		for _, f := range markFail {
			fail("box mark: " + f)
			ok = false
		}
		if !ok || verbose == "-v" {
			fmt.Printf("    want %q\n    got  %q\n", k.want, got)
		}
		if ok {
			pass++
			fmt.Printf("  ok   %s: %s\n", k.name, strings.Join(got, "; "))
			for _, sz := range sizes {
				fmt.Printf("         held %s\n", sz)
			}
			for _, sz := range unitLines {
				fmt.Printf("         units %s\n", sz)
			}
			if sumRecords[1]+sumRecords[2]+sumRecords[3] > 0 {
				fmt.Printf("         summaries: %d counter, %d list-item, %d quote runs; %d compared with the whole walk, %d differ\n",
					sumRecords[1], sumRecords[2], sumRecords[3], sumChecked, sumDiffer)
			}
		}
	}
	fmt.Printf("  bglazy: %d of %d (%d hosts held as placeholders, box mark checked; %d box trees block-ordered, every arena's units read off it)\n", pass, total, heldTotal, nome.UnitOrdered)
	fmt.Printf("  bglazy cut: %d renders cut every unit from the arenas emission does not read as it began (%d cells given back), and stayed the eager bytes\n",
		nome.CutRenders, nome.CutCells)
	if filter == "" && nome.CutRenders == 0 {
		fmt.Printf("  FAIL cut: no render cut its units\n")
		pass = -1
	}
	fmt.Printf("  bglazy memo: %d host trees materialised from their memo, %d cells differ (%d memo cells)\n",
		nome.MemoTrees, nome.MemoDiffer, nome.MemoCells)
	if nome.MemoDiffer != 0 || (filter == "" && nome.MemoTrees == 0) {
		fmt.Printf("  FAIL memo: every host's tree must come back from its memo\n")
		pass = -1
	}
	// D1694: the block order reached the cases that hold a host.
	if filter == "" && nome.UnitOrdered == 0 {
		fmt.Printf("  FAIL block order: no render put its units in block order\n")
		pass = -1
	}
	fmt.Printf("  bglazy host summaries: %d counter, %d list-item, %d quote runs; %d comparisons with the whole walk, %d differ\n",
		nome.HostSumRecords[1], nome.HostSumRecords[2], nome.HostSumRecords[3], nome.HostSumChecked, nome.HostSumDiffer)
	bad := pass != total || total == 0 || (filter == "" && heldTotal == 0)
	// D1683: the summaries were compared, and none differed.
	if nome.HostSumDiffer != 0 || (filter == "" && (nome.HostSumChecked == 0 ||
		nome.HostSumRecords[1] == 0 || nome.HostSumRecords[2] == 0 || nome.HostSumRecords[3] == 0)) {
		fmt.Printf("  FAIL host summaries: every kind must be recorded and compared, none may differ\n")
		bad = true
	}
	if !boxOrder(cases, filter, m) {
		bad = true
	}
	if bad {
		os.Exit(1)
	}
}

// renderOrdered renders a case with the box-order probe in `mode`
// (kin/scripts/bglazy_order.go), plain or PDF/UA, and answers the PDF and how
// many boxes the probe renumbered.
func renderOrdered(k kase, doc string, ua bool, mode string, m nome.Medium) (out []byte, moved int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
		nome.BoxOrder = ""
	}()
	cfg := config(k)
	if ua {
		cfg = cfg.Setting("pdf-ua", "yes")
	}
	nome.BoxOrder, nome.BoxOrderMoved = mode, 0
	eng, err := nome.New(cfg)
	if err != nil {
		return nil, 0, err
	}
	out, err = eng.Render(doc, m)
	return out, nome.BoxOrderMoved, err
}

// boxOrder (D1667, BG2b-2): BOX NUMBERS CARRY NO ORDER. Every case, plain and
// PDF/UA, rendered with every expanded host's descendant boxes moved to the
// end of the box arena (BG2b's box mark) must be the reference's bytes; and
// the tracked inputs NOME_BGLAZY_SAMPLE lists (a sample of the inventory, no
// shadow trees needed) rendered with three random subtrees' boxes moved to
// the end, and with every box given a random new number, must be too.
func boxOrder(cases []kase, filter string, m nome.Medium) bool {
	ok, total, reached := 0, 0, 0
	check := func(name string, k kase, doc string, ua bool, mode string) {
		total++
		a, _, err1 := renderOrdered(k, doc, ua, "", m)
		b, moved, err2 := renderOrdered(k, doc, ua, mode, m)
		tag := name + " [" + mode + "]"
		if ua {
			tag += " (pdf-ua)"
		}
		switch {
		case err1 != nil && err2 != nil && err1.Error() == err2.Error():
			ok++ // refused alike
		case err1 != nil || err2 != nil:
			fmt.Printf("  FAIL box order %s: %v / %v\n", tag, err1, err2)
		case !bytes.Equal(a, b):
			fmt.Printf("  FAIL box order %s: renumbering %d boxes changed the PDF (%d / %d bytes)\n",
				tag, moved, len(a), len(b))
		default:
			ok++
			if moved > 0 {
				reached++
			}
		}
	}
	for _, k := range cases {
		if filter != "" && !strings.Contains(k.name, filter) {
			continue
		}
		for _, ua := range []bool{false, true} {
			doc := k.doc
			if ua {
				doc = `<html lang="en"><title>T</title>` + doc
			}
			check(k.name, k, doc, ua, "hosts")
		}
	}
	if list := os.Getenv("NOME_BGLAZY_SAMPLE"); list != "" && filter == "" {
		raw, err := os.ReadFile(list)
		if err != nil {
			fmt.Printf("  FAIL box order: %v\n", err)
			return false
		}
		for i, path := range strings.Fields(string(raw)) {
			src, err := os.ReadFile(path)
			if err != nil {
				fmt.Printf("  FAIL box order %s: %v\n", path, err)
				total++
				continue
			}
			seed := strconv.Itoa(i + 1)
			check(path, kase{name: path}, string(src), false, "subtree:"+seed)
			check(path, kase{name: path}, string(src), false, "shuffle:"+seed)
		}
	}
	fmt.Printf("  bglazy box order: %d of %d renders unchanged by renumbering (%d renumbered a box)\n",
		ok, total, reached)
	return ok == total && reached > 0
}

// The last row sets the first column's minimum. Alternating backgrounds,
// repeated totals and the page count exercise both sides of the cut.
type ledgerRows struct {
	at, end, fail int
	closed        *int
	mode          string
}

func (r *ledgerRows) Next(want int) (string, bool, error) {
	if r.at >= r.end {
		return "", false, nil
	}
	if r.fail > 0 && r.at >= r.fail {
		return "", false, fmt.Errorf("cursor stopped")
	}
	var b strings.Builder
	for i := 0; i < min(want, 37) && r.at < r.end; i++ {
		r.at++
		value := strconv.Itoa(r.at)
		if r.end == 2380 && (r.at%7 == 2 || r.at%13 == 0) {
			value = strings.Repeat("Trade receivables and non-current liabilities ", 6)
		}
		if r.at == r.end {
			value = "Final-wide-column-123456789"
			if r.mode == "outgrow" {
				value = strings.Repeat("W", 60)
			}
		}
		fmt.Fprintf(&b, "<tr><td class=\"v\">%s</td><td>Entrée %d</td></tr>\n", value, r.at)
	}
	if r.mode == "decline" && r.at >= 2300 {
		return strings.Replace(b.String(), "<td>", `<td data-a="1">`, 1), true, nil
	}
	return b.String(), true, nil
}
func (r *ledgerRows) Close() error {
	*r.closed++
	if r.mode == "close" {
		return fmt.Errorf("cursor stopped")
	}
	return nil
}

// The frames the oracle pulls rows into: an automatic table, whose column
// widths need a measure pass over every row (D1818), and two whose widths are
// known before the first row (BG3b 4a, D1832) -- `table-layout: fixed` with a
// definite width, and every column a declared width in the header, footer and
// body cells that no row's content outgrows.
var windowHeads = []struct{ name, head string }{
	{"auto", `<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}tbody tr:nth-child(even){background:#eee}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>`},
	{"fixed", `<style>table{table-layout:fixed;width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}tbody tr:nth-child(even){background:#eee}</style><table><thead><tr><th style="width:120px">ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>`},
	{"declared", `<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}th,td{width:150px}.v{width:200px}td{border-bottom:1px solid #888}tbody tr:nth-child(even){background:#eee}</style><table><thead><tr><th class="v">ID</th><th>Name</th></tr></thead><tfoot><tr><td class="v">Total</td><td>All</td></tr></tfoot><tbody>`},
}

func windowOracle() {
	const src = `<!doctype html><style>@page {size:440px 450px;margin:30px;@bottom-right{content:counter(page) "/" counter(pages)}}body{page:ledger;margin:0}x-rows{display:block}</style><x-rows></x-rows>`
	m := nome.Medium{Inline: 440 * 64, FirstRoom: 450 * 64, NextRoom: 450 * 64}
	for _, layout := range windowHeads {
		windowLayout(layout.name, src, layout.head, m)
	}
}

func windowLayout(layout, src, head string, m nome.Medium) {
	known := layout != "auto"
	for _, n := range []int{3000, 12000, 2380} {
		var ref []byte
		for _, mode := range []string{"drain", "pull", "once", "error", "decline", "close", "outgrow-drain", "outgrow"} {
			if n == 2380 && mode != "drain" && mode != "pull" {
				continue
			}
			if n > 3000 && (mode == "decline" || mode == "close") {
				continue
			}
			if known && (mode == "error" || mode == "decline" || mode == "close") {
				continue
			}
			if strings.HasPrefix(mode, "outgrow") && (layout != "declared" || n != 3000) {
				continue
			}
			opens, closed, peak, writes, measures := 0, 0, 0, 0, 0
			cfg := nome.NewConfig()
			cfg.Generator("x-rows", func(*nome.Context) (nome.Frame, nome.Generator, error) {
				opens++
				fail := 0
				if mode == "error" && opens == 2 {
					fail = 2300
				}
				return nome.Frame{Head: head, Tail: "</tbody></table>"}, &ledgerRows{0, n, fail, &closed, strings.TrimSuffix(mode, "-drain")}, nil
			}, nome.GenOptions{Replayable: mode == "pull" || mode == "error" || mode == "outgrow"})
			e, err := nome.New(cfg)
			if err != nil {
				panic(err)
			}
			nome.ObserveWindow(func(buf []byte, cut, phase int32) {
				peak = max(peak, bytes.Count(buf, []byte("<tr>")))
				if phase == 2 {
					writes++
				}
				if phase == 0 {
					measures++
				}
			})
			var got []byte
			if strings.HasSuffix(mode, "drain") {
				d, x := e.Expand(src)
				if x != nil {
					panic(x)
				}
				if _, x = d.Resolve(e); x != nil {
					panic(x)
				}
				p, x := e.Project(d, m)
				if x != nil {
					panic(x)
				}
				got, err = e.Emit(p, d)
			} else {
				got, err = e.Render(src, m)
			}
			if (mode == "once" || mode == "decline" || mode == "close") && opens != 1 {
				panic("reopened a one-shot source")
			}
			nome.ObserveWindow(nil)
			if closed != opens {
				panic(fmt.Sprintf("generator closed %d of %d sources", closed, opens))
			}
			if mode == "error" || mode == "close" {
				if err == nil || !strings.Contains(err.Error(), "generator-failed") || !strings.Contains(err.Error(), "cursor stopped") {
					panic(fmt.Sprintf("lost generator error: %v", err))
				}
				continue
			}
			if err != nil {
				panic(err)
			}
			if strings.HasSuffix(mode, "drain") {
				ref = got
				continue
			}
			if mode == "outgrow" {
				// A row wider than its declared width moves the columns: the
				// count pass declines before any byte and the render falls
				// back to the drained document.
				if writes != 0 || !bytes.Equal(ref, got) {
					panic(fmt.Sprintf("window oracle %s %d rows: an outgrown declared width wrote %d windows", layout, n, writes))
				}
				fmt.Printf("  ok generator %s %s %d rows declines before the first byte, %d bytes identical\n", layout, mode, n, len(got))
				continue
			}
			if mode == "decline" {
				if peak == 0 || writes != 0 || !bytes.Equal(ref, got) {
					panic("a late one-shot decline lost the cursor prefix or remainder")
				}
				continue
			}
			if writes < 2 || len(got) == 0 || !bytes.Equal(got, ref) {
				panic(fmt.Sprintf("window oracle %s %d rows: %d writes, %d vs %d bytes", layout, n, writes, len(got), len(ref)))
			}
			// THE MEASURE PASS'S WORK (4a). A measure pass stops one window
			// per 64 x 32 rows; known widths skip it. Bound: a quarter of the
			// windows a measure pass takes. An automatic table must measure.
			if known && measures*4*64*32 > n {
				panic(fmt.Sprintf("window oracle %s %d rows: %d measure windows, bound %d/%d", layout, n, measures, n, 4*64*32))
			}
			if !known && measures*64*32 < n {
				panic(fmt.Sprintf("window oracle %s %d rows: %d measure windows for an automatic table", layout, n, measures))
			}
			if mode == "pull" && known && opens != 2 {
				panic(fmt.Sprintf("window oracle %s %d rows: %d opens, want count and write", layout, n, opens))
			}
			// More than twice a 64-page prefetch, less than half 4n.
			bound := 2 * (64*32 + 37)
			if peak > bound {
				panic(fmt.Sprintf("%d rows resident for %d rows, bound %d", peak, n, bound))
			}
			fmt.Printf("  ok generator %s %s %d rows, %d opens, %d measure windows, %d emissions, %d peak resident, %d bytes identical\n", layout, mode, n, opens, measures, writes, peak, len(got))
		}
	}
}

// THE FINANCIAL LEDGER WITH KNOWN WIDTHS (BG3b 4a, D1832). The owner's report
// as `bench/stress/financial.py --widths fixed|declared --generator-dir`:
// the CSV rows through the row template into the frame, rendered windowed
// (Render), drained (the staged path) and as the plain HTML ledger; the three
// files must be equal, the windowed render must write more than one window
// and must lay out no measure window. NOME_BGLAZY_FINANCIAL lists the fixture
// directories, each also holding `plain.html`.
type csvRows struct {
	file    *os.File
	rows    *csv.Reader
	literal []string
	columns []int
}

func (c *csvRows) Next(want int) (string, bool, error) {
	var out strings.Builder
	for i := 0; i < max(want, 1); i++ {
		row, err := c.rows.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false, err
		}
		for k, column := range c.columns {
			out.WriteString(c.literal[k])
			out.WriteString(html.EscapeString(row[column]))
		}
		out.WriteString(c.literal[len(c.columns)])
	}
	return out.String(), out.Len() > 0, nil
}

func (c *csvRows) Close() error { return c.file.Close() }

func openCSV(dir, template string) (*csvRows, error) {
	file, err := os.Open(filepath.Join(dir, "rows.csv"))
	if err != nil {
		return nil, err
	}
	c := &csvRows{file: file, rows: csv.NewReader(file)}
	header, err := c.rows.Read()
	if err != nil {
		file.Close()
		return nil, err
	}
	index := map[string]int{}
	for i, name := range header {
		index[name] = i
	}
	placeholder := regexp.MustCompile(`\{(\w+)\}`)
	c.literal = placeholder.Split(template, -1)
	for _, match := range placeholder.FindAllStringSubmatch(template, -1) {
		c.columns = append(c.columns, index[match[1]])
	}
	return c, nil
}

func financialOracle() {
	dirs := os.Getenv("NOME_BGLAZY_FINANCIAL")
	if dirs == "" {
		return
	}
	m := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
	for _, dir := range strings.Split(dirs, ",") {
		read := func(name string) string {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				panic(err)
			}
			return string(b)
		}
		frame, template, report, plain := read("frame.html"), read("row.html"), read("report.html"), read("plain.html")
		head, tail, ok := strings.Cut(frame, "<!--rows-->")
		if !ok {
			panic("frame has no insertion marker")
		}
		eager := mustBytes(mustEngine(nome.NewConfig()).Render(plain, m))
		render := func(windowed bool) ([]byte, int, int, int) {
			opens, measures, writes := 0, 0, 0
			cfg := nome.NewConfig()
			cfg.Generator("x-ledger", func(*nome.Context) (nome.Frame, nome.Generator, error) {
				opens++
				rows, err := openCSV(dir, template)
				return nome.Frame{Head: head, Tail: tail}, rows, err
			}, nome.GenOptions{Replayable: true})
			e := mustEngine(cfg)
			if !windowed {
				d, x := e.Expand(report)
				if x != nil {
					panic(x)
				}
				if _, x = d.Resolve(e); x != nil {
					panic(x)
				}
				p, x := e.Project(d, m)
				if x != nil {
					panic(x)
				}
				return mustBytes(e.Emit(p, d)), opens, 0, 0
			}
			nome.ObserveWindow(func(buf []byte, cut, phase int32) {
				if phase == 0 {
					measures++
				}
				if phase == 2 {
					writes++
				}
			})
			defer nome.ObserveWindow(nil)
			return mustBytes(e.Render(report, m)), opens, measures, writes
		}
		drained, _, _, _ := render(false)
		got, opens, measures, writes := render(true)
		name := filepath.Base(dir)
		if !bytes.Equal(drained, eager) || !bytes.Equal(got, eager) {
			panic(fmt.Sprintf("financial %s: windowed %d, drained %d and plain %d bytes differ", name, len(got), len(drained), len(eager)))
		}
		if writes < 2 || measures != 0 || opens != 2 {
			panic(fmt.Sprintf("financial %s: %d opens, %d measure windows, %d writes; want 2, 0, more than 1", name, opens, measures, writes))
		}
		fmt.Printf("  ok generator financial %s: %d opens, %d measure windows, %d emissions, %d bytes identical to the drained and plain ledger\n", name, opens, measures, writes, len(got))
		// D1884: THE GENERATOR'S WINDOWS UNDER THE JOB INPUTS THEY NOW
		// ADMIT (`jb-windowed` guards both routes): object streams and
		// encryption (a counting entropy source, one draw a render) windowed
		// = the plain ledger's whole render under the same job.
		for _, job := range [][]string{{"object-streams", "on"}, {"object-streams", "on", "encryption", "aes-256", "user-password", "ledger"}} {
			jobbed := func(gen bool) ([]byte, int) {
				cfg := nome.NewConfig()
				for i := 0; i+1 < len(job); i += 2 {
					cfg.Setting(job[i], job[i+1])
				}
				cfg.Entropy(&countingSource{next: 3})
				src := plain
				if gen {
					src = report
					cfg.Generator("x-ledger", func(*nome.Context) (nome.Frame, nome.Generator, error) {
						rows, err := openCSV(dir, template)
						return nome.Frame{Head: head, Tail: tail}, rows, err
					}, nome.GenOptions{Replayable: true})
				} else {
					cfg.Setting("eager-window-pages", "1000000")
				}
				writes := 0
				nome.ObserveWindow(func(buf []byte, cut, phase int32) {
					if phase == 2 {
						writes++
					}
				})
				defer nome.ObserveWindow(nil)
				return mustBytes(mustEngine(cfg).Render(src, m)), writes
			}
			ref, w0 := jobbed(false)
			win, w1 := jobbed(true)
			if w0 != 0 || w1 < 2 || !bytes.Equal(win, ref) {
				panic(fmt.Sprintf("financial %s with %v: %d windows written, %d vs %d bytes", name, job, w1, len(win), len(ref)))
			}
			fmt.Printf("  ok generator financial %s with %s: windowed (%d writes) = the plain ledger's whole render, %d bytes\n", name, strings.Join(job, " "), w1, len(ref))
		}
	}
}

// THE EAGER LEDGER FROM ITS OWN BYTES (BG2b-4b EW2, D1876). A plain HTML
// ledger -- `financial.py` with no generator -- whose bytes pass `pl-document`
// renders windowed through `Render` once its rows are above
// `eager-window-pages` (default two windows), and its PDF is the whole render's
// byte for byte. NOME_BGLAZY_EAGER lists `file:pages` pairs: each is rendered
// at the default threshold, forced windowed (`eager-window-pages=0`) and whole
// (1000000, which no document here reaches); `pages` says whether the default
// windows it (`+`) or not (`-`). Then every tracked input whose bytes pass the
// screen is rendered forced and whole (none passes today: census §10.4), so a
// fixture that starts to pass is checked the day it does.
// heldRun is one eager window loop's report to `nome.ObserveHeld` (D1903).
type heldRun struct {
	ran, held           bool
	pages, cells, index int32
}

// heldBound is the held store's bound, in cells a held page (D1903: 8,192;
// D1914: 6,144, the ledgers' pages holding 4,040-5,703 cells, index and
// records), and heldIndex the window arena's, the index alone (D1914).
const heldBound = 6144
const heldIndex = 3

func eagerOracle() {
	list := os.Getenv("NOME_BGLAZY_EAGER")
	if list == "" {
		return
	}
	m := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
	var held heldRun
	counts := 0
	render := func(src, pages string, also ...string) ([]byte, int) {
		cfg := nome.NewConfig()
		if pages != "" {
			cfg.Setting("eager-window-pages", pages)
		}
		for i := 0; i+1 < len(also); i += 2 {
			switch also[i] {
			case "attach":
				cfg.Attach(nome.Attachment{Name: also[i+1], Data: []byte("ledger,total\n"), MIME: "text/csv", Relationship: "Data"})
			case "entropy":
				// A counting source: an encrypting render's file is then a
				// function of its input, so windowed = whole is a byte
				// comparison, and a second draw reads other bytes than the
				// first -- the windows must draw once (D1884), as the whole
				// render does. (`FixedEntropy` answers every draw alike.)
				seed, _ := strconv.Atoi(also[i+1])
				cfg.Entropy(&countingSource{next: byte(seed)})
			default:
				cfg.Setting(also[i], also[i+1])
			}
		}
		writes := 0
		nome.ObserveWindow(func(buf []byte, cut, phase int32) {
			if phase == 2 {
				writes++
			}
			if phase == 1 {
				counts++
			}
		})
		defer nome.ObserveWindow(nil)
		held = heldRun{}
		nome.ObserveHeld(func(h bool, pages, cells, index int32) { held = heldRun{true, h, pages, cells, index} })
		defer nome.ObserveHeld(nil)
		counts = 0
		return mustBytes(mustEngine(cfg).Render(src, m)), writes
	}
	// THE HELD PAGES (D1902, D1903): a ledger's only forward fact is the page
	// total in its margin boxes, so its windows hold their pages for
	// `counter(pages)` and take no count pass -- no window of phase 1 -- and
	// the held store stays under heldBound cells a held page (a page's
	// content stream, deflated, packed four bytes a cell: ~17-22 KB a ledger
	// page). Where the held pages refuse (a named string its rows assign on
	// the pages a later window writes), the count pass renders, = whole.
	check := func(name, what string) {
		if !held.ran || !held.held || counts != 0 {
			panic(fmt.Sprintf("eager %s%s: held=%v (ran %v), %d count-pass windows; want the held pages and none", name, what, held.held, held.ran, counts))
		}
		if held.pages < 1 || held.cells > heldBound*held.pages {
			panic(fmt.Sprintf("eager %s%s: the held store at its largest is %d cells for %d pages, bound %d a page", name, what, held.cells, held.pages, heldBound))
		}
		// D1914: THE RECORDS ARE THE RENDER'S HELD STORE'S, NOT A WINDOW
		// ARENA'S: the window's own `hs` is the index, a record number and a
		// glyph range a page. Records kept in one arena of the window's again
		// would grow it by a quarter at a time, copying every record at each
		// step with the old and the new storage live at once (D1910's 2x).
		if held.index > 1+heldIndex*held.pages {
			panic(fmt.Sprintf("eager %s%s: the window's own held arena is %d cells for %d pages, bound %d a page: the records are back in an arena that copies as it grows", name, what, held.index, held.pages, heldIndex))
		}
	}
	for _, item := range strings.Split(list, ",") {
		path, want, _ := strings.Cut(item, ":")
		b, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		src, name := string(b), filepath.Base(path)
		whole, w0 := render(src, "1000000")
		forced, w1 := render(src, "0")
		auto, w2 := render(src, "")
		if w0 != 0 || w1 < 2 || !bytes.Equal(forced, whole) || !bytes.Equal(auto, whole) {
			panic(fmt.Sprintf("eager %s: whole %d bytes (%d writes), forced %d (%d writes), default %d (%d writes)", name, len(whole), w0, len(forced), w1, len(auto), w2))
		}
		if (want == "+") != (w2 > 0) {
			panic(fmt.Sprintf("eager %s: the default threshold wrote %d windows, want %s", name, w2, want))
		}
		fmt.Printf("  ok eager %s: windowed (%d writes forced, %d at the default) = whole, %d bytes\n", name, w1, w2, len(whole))
		forced, _ = render(src, "0")
		check(name, "")
		fmt.Printf("  ok eager %s held: no count pass, the held store %d cells at %d pages (bound %d a page), its index %d cells\n", name, held.cells, held.pages, heldBound, held.index)
		if strings.Contains(name, "l200") {
			// EW5's loop over the same document (D1897), its pages held too.
			e := mustEngine(nome.NewConfig())
			held = heldRun{}
			nome.ObserveHeld(func(h bool, pages, cells, index int32) { held = heldRun{true, h, pages, cells, index} })
			loop, n, err := e.EwLoopRender(src, m, 2)
			nome.ObserveHeld(nil)
			if err != nil || n < 2 || !bytes.Equal(loop, whole) {
				panic(fmt.Sprintf("eager %s loop: %d windows, %v, %d vs %d bytes", name, n, err, len(loop), len(whole)))
			}
			counts = 0
			check(name, " (EW5's loop)")
			fmt.Printf("  ok eager %s loop held: %d windows = whole, the held store %d cells at %d pages\n", name, n, held.cells, held.pages)
			// A named string the rows assign: the held pages refuse, and since
			// D1956 (plan note §35.1) the count pass refuses it too, by the
			// held pages' own table check (`mg-rows-carried`, 44): a byte-row
			// window carries no row's assignment across a cut, so a later
			// window's first pages read the head's value (fuzz seed 5837,
			// wrong bytes on the production route). This variant was equal
			// only because a subtotal row assigns on every page. Whole: at most one write,
			// the held pages' first window before they refuse (held, so no
			// byte reaches the sink), then the count pass's first window and
			// its decline at the second.
			str := strings.Replace(src, "td.n { color: #b00020; }", "td.n { color: #b00020; }\ntr.sub td.d { string-set: statement content(); }", 1)
			if str == src {
				panic("eager " + name + ": the named-string variant did not apply")
			}
			ref, _ := render(str, "1000000")
			got, w := render(str, "0")
			if w > 1 || held.held || !bytes.Equal(got, ref) {
				panic(fmt.Sprintf("eager %s named strings: %d writes, held=%v, %d count-pass windows, %d vs %d bytes; want the whole path", name, w, held.held, counts, len(got), len(ref)))
			}
			fmt.Printf("  ok eager %s named strings: the held pages and the count pass (%d windows counted) refuse, the whole path renders\n", name, counts)
		}
		if strings.Contains(name, "l200-auto") {
			// D1972: A CELL'S STRUCTURAL PSEUDO-CLASS WINDOWS, A ROW'S DOES
			// NOT. EW2's screen takes `td:nth-child(N)` and its kin (a cell's
			// place in its row is the same in every window) and still refuses
			// `tr:nth-child(3)`: a window's rows are a run behind one or two
			// carried rows, so its third row is not the document's. The cell
			// rules colour a column and the last cell red; forced windowed
			// (>= 2 writes) = whole. The row rule colours the third body row
			// red; it renders whole, no window written, = whole.
			for _, v := range []struct{ tag, rule string }{
				{"cell", "tbody td:nth-child(11), td:last-child, td:first-child + td { color: #b00020; }"},
				{"row", "tbody tr:nth-child(3) td { color: #b00020; }"},
			} {
				vsrc := strings.Replace(src, "td.n { color: #b00020; }", "td.n { color: #b00020; }\n"+v.rule, 1)
				if vsrc == src {
					panic("eager " + name + ": the " + v.tag + " variant did not apply")
				}
				ref, _ := render(vsrc, "1000000")
				got, w := render(vsrc, "0")
				if !bytes.Equal(got, ref) || (v.tag == "cell") != (w >= 2) || (v.tag == "row" && w != 0) {
					panic(fmt.Sprintf("eager %s %s rule: %d windows written, %d vs %d bytes; want %s", name, v.tag, w, len(got), len(ref),
						map[string]string{"cell": "windowed = whole", "row": "no window, = whole"}[v.tag]))
				}
				fmt.Printf("  ok eager %s %s rule %q: %d windows written, = whole\n", name, v.tag, v.rule, w)
			}
		}
		if want != "-" {
			continue
		}
		// THE JOB INPUTS THE WINDOWS' WRITER CARRIES (D1884, `jb-windowed`),
		// in each width form: a held file -- object streams repack it,
		// encryption rewrites it, with the render's one entropy draw -- stays
		// in the window's `out` to the end; attachments and the colour words
		// a conversion would read. Forced windowed (>= 2 writes) = whole:
		// the held files in every width form, the rest in the auto one.
		// Before D1884 the object-streams render crashed (index out of range
		// in the xref: each window handed its part of a held file to the
		// sink, so the pack read offsets past what was left).
		jobs := [][]string{
			{"object-streams", "on"},
			{"encryption", "aes-256", "user-password", "ledger", "permissions", "print", "entropy", "7"},
		}
		if strings.Contains(name, "auto") {
			jobs = append(jobs,
				[]string{"object-streams", "on", "encryption", "aes-256", "owner-password", "ledger", "entropy", "11"},
				[]string{"attach", "ledger.csv"},
				[]string{"rendering-intent", "perceptual", "black-point-compensation", "on"})
		}
		for _, job := range jobs {
			ref, _ := render(src, "1000000", job...)
			got, w := render(src, "0", job...)
			if w < 2 || !bytes.Equal(got, ref) {
				panic(fmt.Sprintf("eager %s with %v: %d windows written, %d vs %d bytes", name, job, w, len(got), len(ref)))
			}
			check(name, fmt.Sprintf(" with %v", job))
			fmt.Printf("  ok eager %s with %s: windowed (%d writes) = whole, %d bytes\n", name, strings.Join(job, " "), w, len(ref))
		}
		// ANY OTHER KEEPS THE WHOLE PATH, forced or not: an imposed job
		// (its pages read back from the spill as sheets) and an installed
		// setting (PDF/UA's structure tree is a whole-document record, EW9).
		if strings.Contains(name, "auto") {
			for _, job := range [][]string{{"sheet-size", "A3 landscape"}, {"pdf-ua", "yes"}} {
				ref, _ := render(src, "1000000", job...)
				got, w := render(src, "0", job...)
				if w != 0 || !bytes.Equal(got, ref) {
					panic(fmt.Sprintf("eager %s with %s: %d windows written, %d vs %d bytes", name, job[0], w, len(got), len(ref)))
				}
				fmt.Printf("  ok eager %s with %s: the whole render, no window\n", name, job[0])
			}
		}
	}
	// D1962 (plan note §37.6): A REFUSAL NAMES ITS REASON. A document whose
	// bytes pass EW5's screen but whose units are not over the threshold
	// (D1942's 500-page ledger in a shadow root, whose shadow tree the census
	// did not walk, rendered whole with no reason anywhere; here two
	// paragraphs and a 500 KB comment, which the census does not weigh) is 49; one whose
	// census holds a reason (a form control in a unit: `er-structure`) is 48
	// with that reason in the detail; a windowed one declines nothing and
	// reports its windows (reason 0, D1970).
	type refusal struct{ reason, detail int32 }
	var got []refusal
	nome.ObserveDecline(func(r, d int32) { got = append(got, refusal{r, d}) })
	para := strings.Repeat("<p>"+strings.Repeat("lorem ipsum dolor sit amet ", 20)+"</p>\n", 900)
	for _, c := range []struct {
		name, src string
		reason    int32
		detail    int32
	}{
		{"light", "<!DOCTYPE html><body><p>one line</p><p>and another</p><!--" + strings.Repeat("x", 500000) + "--></body>", 49, -1},
		{"census", "<!DOCTYPE html><body>" + para + "<p><input value=x></p></body>", 48, 2048},
		{"windowed", "<!DOCTYPE html><body>" + para + "</body>", 0, 0},
	} {
		got = nil
		whole, _ := render(c.src, "1000000")
		got = nil
		pdf, _ := render(c.src, "")
		if !bytes.Equal(pdf, whole) {
			panic(fmt.Sprintf("eager refusal %s: %d vs %d bytes", c.name, len(pdf), len(whole)))
		}
		if c.reason == 0 {
			if len(got) != 1 || got[0].reason != 0 || got[0].detail < 1 {
				panic(fmt.Sprintf("eager refusal %s: declined %v, want windowed", c.name, got))
			}
		} else if len(got) != 1 || got[0].reason != c.reason || (c.detail >= 0 && got[0].detail&c.detail == 0) {
			panic(fmt.Sprintf("eager refusal %s: %v, want one refusal %d (detail %d)", c.name, got, c.reason, c.detail))
		}
		fmt.Printf("  ok eager refusal %s: %v, the whole render's bytes\n", c.name, got)
	}
	nome.ObserveDecline(nil)
	tracked := os.Getenv("NOME_BGLAZY_TRACKED")
	if tracked == "" {
		return
	}
	fh, err := os.ReadFile(tracked)
	if err != nil {
		panic(err)
	}
	screened, total := 0, 0
	for _, path := range strings.Fields(string(fh)) {
		b, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		total++
		if pull.PlDocument(b, port.NewCells(), port.NewCells()) == 0 {
			continue
		}
		screened++
		whole, _ := render(string(b), "1000000")
		forced, writes := render(string(b), "0")
		if !bytes.Equal(forced, whole) {
			panic(fmt.Sprintf("eager %s: forced windowed (%d writes) is not the whole render", path, writes))
		}
	}
	fmt.Printf("  ok eager: %d of %d tracked inputs pass the byte screen, each forced windowed = whole\n", screened, total)
}

// countingSource reads 0, 1, 2 ... from its seed, a different block each draw.
type countingSource struct{ next byte }

func (c *countingSource) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = c.next
		c.next++
	}
	return len(b), nil
}

func mustEngine(c *nome.Config) *nome.Engine {
	e, err := nome.New(c)
	if err != nil {
		panic(err)
	}
	return e
}

func mustBytes(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
