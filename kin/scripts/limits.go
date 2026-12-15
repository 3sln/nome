// The Go arm of the limits scenario. See `kin/scripts/limits`.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"nome/adjoin"
	"nome/blocklayout"
	"nome/bundle"
	"nome/computed"
	"nome/dom"
	"nome/expand"
	"nome/fixpoint"
	"nome/limits"
	"nome/lu"
	"nome/nome"
	"nome/port"
	"nome/registry"
	"nome/resources"
	"nome/round"
	"nome/settings"
	"nome/tree"
	"nome/usedtext"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func caught(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		} else {
			msg = "no breach"
		}
	}()
	f()
	return
}

// expandSetup builds the two-sibling document, registers both tags, starts
// the driver and steps it once -- so the caller has the first element with it
// already on the path.
func expandSetup() (*port.Cells, *port.Cells, *port.Cells, *port.Cells, int32) {
	b := []byte("<x-a></x-a><x-b></x-b>")
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	root := tree.Build(b, nodes, attrs, text, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())
	reg := port.NewCells()
	registry.Register(reg, text, []byte("x-a"), 0, 3, 0, -1)
	registry.Register(reg, text, []byte("x-b"), 0, 3, 0, -1)
	state := port.NewCells()
	expand.XdInit(state, root)
	el := expand.XdNext(state, reg, port.NewCells(), nodes, text)
	return nodes, text, state, reg, el
}

// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break` takes
// box-indexed arenas, and building a tree to reach them would drag `bt-build`
// into a bound that is about pages.
func pageDoc() (*port.Cells, *port.Cells, *port.Cells, *port.Cells) {
	boxes, kids := port.NewCells(), port.NewCells()
	facts, model := port.NewCells(), port.NewCells()
	for i := int32(0); i < 4; i++ {
		count, auto, root, size := int32(0), int32(0), int32(0), int32(3200)
		if i == 0 {
			count, auto, root, size = 3, 1, 1, lu.LuNone()
		}
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, count)
		port.CellsPush(boxes, -1)
		port.CellsPush(boxes, 0) // D1667: rank and order, deltas
		port.CellsPush(boxes, 0)
		adjoin.AfPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0)
		blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size, lu.LuNone())
	}
	port.CellsPush(kids, 1)
	port.CellsPush(kids, 2)
	port.CellsPush(kids, 3)
	return boxes, kids, facts, model
}

func main() {
	var msg string
	switch os.Args[1] {
	case "catalog":
		msg = caught(func() {
			for k := int32(0); k < limits.LkCount(); k++ {
				if port.LimitOf(k) != limits.LkDefault(k) {
					panic(fmt.Sprintf("default mismatch for kind %d", k))
				}
			}
		})
	case "rounds":
		msg = caught(func() { fixpoint.Settle(100) })
	case "nodes":
		msg = caught(func() {
			c := port.NewCells()
			for i := 0; i < 50; i++ {
				dom.NewNode(c, 1, 0, 0)
			}
		})
	// AND THE PAGE LOOP IS WHAT COUNTS PAGES. `rd-break` lays a document out
	// against a room and asks for another page while the token says the
	// document is not finished, which is the loop SPEC 5.5's bound is about.
	// It drove `pagespike` until D691 -- the P1.1 spike, which is not the
	// engine and never was.
	case "pages":
		msg = caught(func() {
			boxes, kids, facts, model := pageDoc()
			round.RdBreak(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				boxes, kids, facts, model,
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(),
				0, 12800, 3200, 0, 0)
		})
	case "carried":
		// TWO REGISTRIES AND ONE BUDGET, which is SPEC 5.5's "total resource
		// bytes is total FOR THE DOCUMENT". Each fetch is 6 bytes and the
		// bound is set to 10, so neither registry breaches alone and the
		// pair does -- and only if the total is CARRIED between them.
		//
		// WHY THIS CASE EXISTS: the resolve phase may run in ROUNDS (SPEC
		// 2.0.3) and `ctx.resource` builds a registry of its own, so a total
		// living on the registry hands the document a fresh budget every
		// time. A bound that resets is not a bound.
		msg = caught(func() {
			carried := int64(0)
			for i := 0; i < 2; i++ {
				r := resources.New("")
				r.ChargeFrom(carried)
				r.Resolver("test", func(string) resources.Outcome {
					return resources.Outcome{Kind: resources.Found,
						Bytes: make([]byte, 6)}
				})
				r.Get(fmt.Sprintf("test:%d", i))
				carried = r.Charged()
			}
		})
	// D1478: THE XHTML COMPILER'S ENTITY BUDGET, a limit: sixteen code
	// points of replacement text against a bound of ten.
	case "entities":
		msg = caught(func() {
			mustNome(nome.CompilerFor("application/xhtml+xml").Compile([]byte("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>")))
		})
	case "bytes", "resource":
		msg = caught(func() {
			r := resources.New("")
			r.Resolver("test", func(string) resources.Outcome {
				b := make([]byte, 100)
				return resources.Outcome{Kind: resources.Found, Bytes: b}
			})
			r.Get("test:big")
		})
	// TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path needs an
	// expander that forces something OUTSIDE its own subtree -- forcing
	// inside it finds the ancestor already on the path and answers a cycle,
	// which is the point of the ordering rule and not a way to get deep.
	case "depth":
		msg = caught(func() {
			nodes, text, state, reg, el := expandSetup()
			sib := dom.NodeAt(nodes, el, dom.NfNext())
			expand.XdForce(state, reg, port.NewCells(), nodes, text, sib)
		})
	case "expansions":
		msg = caught(func() {
			nodes, text, state, reg, el := expandSetup()
			apply := func(n int32) {
				expand.XdApply(state, nodes, port.NewCells(), text,
					port.NewCells(), port.NewCells(), port.NewCells(),
					port.NewCells(), port.NewCells(), n, 0, nil, nil, nil)
			}
			apply(el)
			apply(expand.XdNext(state, reg, port.NewCells(), nodes, text))
		})
	// D1484: EVERY KIND OF FAILURE IS AN ERROR THE SDK RETURNS. Nothing here
	// recovers: a panic that escaped an entry point would end this program
	// and the four arms would not agree.
	case "memory":
		msg = memoryScenario()
	case "isolated":
		msg = isolatedScenario()
	case "errors":
		msg = errorsScenario(os.Args[2])
	case "sink":
		msg = sinkScenario()
	default:
		msg = caught(func() {
			root := os.Args[2]
			b, err := os.ReadFile(filepath.Join(root, os.Args[1]+".html"))
			if err != nil {
				panic(err)
			}
			c := nome.NewConfig()
			c.Setting("pdf-ua", "no")
			c.Resolver("file", resources.Files(root, resources.FileOptions{}))
			e := mustNome(nome.New(c))
			mustNome(e.Render(string(b), nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}))
		})
	}
	fmt.Println(msg)
}


// isolatedScenario is D1495: engines on one thread each answer under their own
// limits and settings, whatever order they were made and run in.
func isolatedScenario() string {
	m := nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}
	big := "<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a"
	untitled := "<!doctype html><html lang=\"en\"><p>untitled</p></html>"
	word := func(err error) string {
		var e *nome.Error
		if err == nil {
			return "ok"
		}
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return "other(" + err.Error() + ")"
	}
	plain := func() *nome.Config { return nome.NewConfig().Setting("pdf-ua", "no") }
	seenLimit, seenSetting := port.LimitOf(limits.LkNodes()), port.SettingOf(settings.SkProfileUa())
	first, _ := nome.New(plain())
	tight, _ := nome.New(plain().Limit("nodes", 30))
	after, _ := nome.New(plain())
	var out []string
	run := func(label string, e *nome.Engine, src string) {
		_, err := e.Render(src, m)
		out = append(out, label+":"+word(err))
	}
	run("first", first, big)
	run("tight", tight, big)
	run("after", after, big)
	run("before", first, big)
	run("tight2", tight, big)
	ua, _ := nome.New(nome.NewConfig().Setting("pdf-ua", "yes"))
	no, _ := nome.New(plain())
	run("ua", ua, untitled)
	run("plain", no, untitled)
	both, _ := nome.New(nome.NewConfig().Setting("pdf-ua", "yes").Limit("nodes", 30))
	run("both", both, untitled)
	if port.LimitOf(limits.LkNodes()) == seenLimit && port.SettingOf(settings.SkProfileUa()) == seenSetting {
		out = append(out, "thread:clean")
	} else {
		out = append(out, "thread:stale")
	}
	return strings.Join(out, " ")
}

// errorsScenario provokes one failure of each kind through the public API
// and prints `kind:name` for each, then renders again on the engines that
// failed (D1484). The words must be the same in every host.
func errorsScenario(root string) string {
	m := nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}
	var out []string
	say := func(err error) {
		var e *nome.Error
		if !errors.As(err, &e) {
			out = append(out, fmt.Sprintf("no-error(%v)", err))
			return
		}
		word := string(e.Kind) + ":" + e.Name
		if e.Kind == nome.KindInternal && e.Stack != "" {
			word += "+stack"
		}
		out = append(out, word)
	}
	doc := "<!doctype html><html lang=\"en\"><title>Errors</title><p>reuse</p></html>"
	bug := nome.NewConfig().Setting("pdf-ua", "no").Expander("x-bug", func(*nome.Context) nome.Answer {
		var none []int
		return nome.Answer{Shadow: fmt.Sprint(none[len(root)])}
	})
	e, err := nome.New(bug)
	if err != nil {
		return "new: " + err.Error()
	}
	first, err := e.Render(doc, m)
	if err != nil {
		return "first: " + err.Error()
	}
	lim, _ := nome.New(nome.NewConfig().Setting("pdf-ua", "no").Limit("nodes", 30))
	_, err = lim.Render("<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a<p>a", m)
	say(err)
	ua, _ := nome.New(nome.NewConfig().Setting("pdf-ua", "yes"))
	_, err = ua.Render("<!doctype html><html lang=\"en\"><p>untitled</p></html>", m)
	say(err)
	t := nome.NewTreeBuilder(true)
	el, _ := t.Element("", "a")
	t.Attr(el, "", "x", "1")
	say(t.Attr(el, "", "x", "2"))
	_, err = nome.New(nome.NewConfig().Setting("duplex", "sideways"))
	say(err)
	skip, _ := nome.New(nome.NewConfig().Setting("pdf-ua", "no").Executor(func(n int, job func(int)) {
		for i := 1; i < n; i++ {
			job(i)
		}
	}))
	images, _ := os.ReadFile(filepath.Join(root, "errors-images.html"))
	_, err = skip.Render(string(images), m)
	say(err)
	_, err = e.Render("<x-bug></x-bug>", m)
	say(err)
	// D1494: the staged API without Resolve leaves an svg unprepared; Emit says so by name.
	staged := func(resolve bool) error {
		d, err := e.Expand("<!doctype html><html lang=\"en\"><title>Staged</title><svg width=\"8\" height=\"8\"><title>Box</title><rect width=\"8\" height=\"8\"/></svg></html>")
		if err != nil {
			return err
		}
		if resolve {
			if _, err = d.Resolve(e); err != nil {
				return err
			}
		}
		p, err := e.Project(d, m)
		if err != nil {
			return err
		}
		_, err = e.Emit(p, d)
		return err
	}
	say(staged(false))
	// D1565: and a document whose only picture is a video poster (it emitted
	// without it: the hosts counted img, svg and object elements by name).
	poster := func() error {
		d, err := e.Expand("<!doctype html><html lang=\"en\"><title>Staged</title><video poster=\"p.png\"></video></html>")
		if err != nil {
			return err
		}
		p, err := e.Project(d, m)
		if err != nil {
			return err
		}
		_, err = e.Emit(p, d)
		return err
	}
	say(poster())
	if err := staged(true); err != nil {
		out = append(out, fmt.Sprintf("not-resolved(%v)", err))
	} else {
		out = append(out, "resolved")
	}
	again, err := e.Render(doc, m)
	_, small := lim.Render("<p>a", m)
	if err == nil && small == nil && bytes.Equal(first, again) {
		out = append(out, "reused")
	} else {
		out = append(out, fmt.Sprintf("not-reused(%v %v)", err, small))
	}
	return strings.Join(out, " ")
}

// sinkDoc is BG1a's document: 80 forced pages (more than one 64-page window
// of deflated streams, so the spill is written and read back twice), headings
// (an outline), links (annotations after the streams) and enough text that
// the file passes the 64 KiB in-loop flush several times.
func sinkDoc(title bool) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\">")
	if title {
		b.WriteString("<title>Sink</title>")
	}
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "<h1 id=\"p%d\" style=\"break-before: page\">Page %d</h1><p><a href=\"#p%d\">next</a> ", i, i, (i+1)%80)
		for j := 0; j < 40; j++ {
			fmt.Fprintf(&b, "word%d-%d ", i, j)
		}
		b.WriteString("</p>")
	}
	b.WriteString("</html>")
	return b.String()
}

// chunks is a buffer that counts the writes it took.
type chunks struct {
	b bytes.Buffer
	n int
}

func (c *chunks) Write(p []byte) (int, error) { c.n++; return c.b.Write(p) }

// failingWriter takes `left` bytes and then fails.
type failingWriter struct{ left int }

func (w *failingWriter) Write(p []byte) (int, error) {
	if len(p) > w.left {
		return 0, errors.New("disk full")
	}
	w.left -= len(p)
	return len(p), nil
}

// countingSpill is an embedder's spill in memory that counts its calls.
type countingSpill struct {
	b             []byte
	writes, reads int
	fail          bool
}

func (s *countingSpill) Write(p []byte) (int, error) {
	if s.fail {
		return 0, errors.New("spill device gone")
	}
	s.writes++
	s.b = append(s.b, p...)
	return len(p), nil
}

func (s *countingSpill) ReadAt(p []byte, off int64) (int, error) {
	s.reads++
	return copy(p, s.b[off:]), nil
}

// sinkScenario is BG1a (D1623): the writer path's bytes are the bytes path's,
// streamed and held (a PDF/UA file is held whole: its identifier hashes it);
// an embedder's spill is written and read back and changes no byte; a writer
// or a spill that fails is a named error, not a panic; and the engine renders
// the same bytes afterwards. The words must be the same in every host.
func sinkScenario() string {
	m := nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}
	var out []string
	word := func(err error) string {
		var e *nome.Error
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return fmt.Sprintf("no-error(%v)", err)
	}
	same := func(label string, e *nome.Engine, src string) []byte {
		want, err := e.Render(src, m)
		if err != nil {
			out = append(out, label+"-failed("+err.Error()+")")
			return nil
		}
		got := &chunks{}
		if err := e.RenderTo(got, src, m); err != nil {
			out = append(out, label+"-failed("+err.Error()+")")
			return nil
		}
		// A streamed file reaches the writer in pieces as it is made; a held
		// one (its identifier hashes the file) in one piece at the end.
		if bytes.Equal(want, got.b.Bytes()) && len(want) > 65536 && (got.n > 1) == (label == "same") {
			out = append(out, label)
		} else {
			out = append(out, fmt.Sprintf("%s-differs(%d %d %d)", label, len(want), got.b.Len(), got.n))
		}
		return want
	}
	plain := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
	first := same("same", plain, sinkDoc(false))
	same("same-held", mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "yes"))), sinkDoc(true))
	out = append(out, word(plain.RenderTo(&failingWriter{left: 1000}, sinkDoc(false), m)))
	broken := &countingSpill{fail: true}
	// D1630: only an imposed job's page streams wait in the spill.
	twoUp := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2")))
	twoUpFirst := mustNome(twoUp.Render(sinkDoc(false), m))
	failing := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2").Spill(func() (nome.Spill, error) { return broken, nil })))
	_, err := failing.Render(sinkDoc(false), m)
	out = append(out, word(err))
	mine := &countingSpill{}
	spilled := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no").Setting("n-up", "2").Spill(func() (nome.Spill, error) { return mine, nil })))
	if got, err := spilled.Render(sinkDoc(false), m); err == nil && bytes.Equal(got, twoUpFirst) && mine.writes >= 2 && mine.reads >= 80 {
		out = append(out, "spilled")
	} else {
		out = append(out, fmt.Sprintf("not-spilled(%v writes=%d reads=%d)", err, mine.writes, mine.reads))
	}
	if again, err := plain.Render(sinkDoc(false), m); err == nil && bytes.Equal(again, first) {
		out = append(out, "reused")
	} else {
		out = append(out, "not-reused")
	}
	return strings.Join(out, " ")
}

// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// memoryScenario is D1616's guard: a document of table rows grown fourfold
// keeps, per node it adds, less than ONE DENSE ROW of the computed-text table
// (`ut-slot-count` x `ut-stride` cells, 2,000 bytes) once projected, with the
// document and projection alive and the heap collected. Before D1616/D1617
// every node held such a row and a dense row of used lengths, and every
// property's two cascade rows that only `revert` reads: 5,375 bytes a node of
// the stress financial table, 1,310 after. A per-node dense table coming back
// -- the computed texts' (+2,000) or the used lengths' (+780) -- puts the
// marginal cost over the bound. The difference of two runs cancels everything
// fixed (the heap floor, the fonts, the engine).
func memoryScenario() string {
	doc := func(rows int) string {
		var b strings.Builder
		b.WriteString("<!doctype html><html lang=\"en\"><head><title>t</title><style>\n" +
			"table { border-collapse: collapse; width: 100%; font-variant-numeric: tabular-nums }\n" +
			"th, td { padding: 1px 4px; border-bottom: 0.25pt solid #ccc; white-space: nowrap }\n" +
			"td.n { text-align: right } tr:nth-child(even) td { background: #f6f6f6 }\n" +
			"</style></head><body>")
		// Tables of 40 rows, as the owner's report is: one table thousands of
		// rows long is ST1-ST3's (layout), not this guard's.
		for r := 0; r < rows; r++ {
			if r%40 == 0 {
				if r > 0 {
					b.WriteString("</tbody></table>")
				}
				fmt.Fprintf(&b, "<h3>Ledger %d</h3><table><thead><tr><th>Account<th>Q1<th>Q2<th>Q3<th>Q4<th>Total</thead><tbody>", r/40)
			}
			fmt.Fprintf(&b, "<tr><td>Account %d", r)
			for c := 0; c < 5; c++ {
				fmt.Fprintf(&b, "<td class=\"n\">%d,%03d.%02d", (r*7+c)%97, (r*131+c*17)%1000, (r+c)%100)
			}
		}
		b.WriteString("</tbody></table></body></html>")
		return b.String()
	}
	retained := func(rows int) (uint64, int32) {
		e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
		var ms runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&ms)
		before := ms.HeapAlloc
		d := mustNome(e.Expand(doc(rows)))
		if _, err := d.Resolve(e); err != nil {
			panic(err)
		}
		p := mustNome(e.Project(d, nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}))
		runtime.GC()
		runtime.ReadMemStats(&ms)
		n := dom.NodeCount(d.Nodes)
		runtime.KeepAlive(d)
		runtime.KeepAlive(p)
		return ms.HeapAlloc - before, n
	}
	// D1624: the cascade's arena, as the document holds it, is packed -- two
	// cells a row and a block a distinct style, against the dense
	// `sv-stride` a row -- read back out of the document's bundle.
	{
		e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
		d := mustNome(e.Expand(doc(800)))
		if _, err := d.Resolve(e); err != nil {
			panic(err)
		}
		in := port.NewCells()
		for _, f := range strings.Fields(d.Marshal()) {
			v, err := strconv.Atoi(f)
			if err != nil {
				panic(err)
			}
			port.CellsPush(in, int32(v))
		}
		st := port.NewCells()
		bundle.BnLoad(st, in, bundle.ScStyle(), 0)
		rows, cells := computed.SvCount(st), port.CellsLen(st)
		if rows == 0 || 2*int64(cells) >= int64(rows)*int64(computed.SvStride()) {
			return fmt.Sprintf("dense style: %d cells for %d rows, half the dense arena is %d", cells, rows, int64(rows)*int64(computed.SvStride())/2)
		}
	}
	small, ns := retained(200)
	large, nl := retained(800)
	if nl <= ns || large <= small {
		return fmt.Sprintf("no growth: %d nodes %d bytes, then %d nodes %d bytes", ns, small, nl, large)
	}
	per := int64(large-small) / int64(nl-ns)
	row := int64(usedtext.UtSlotCount()) * int64(usedtext.UtStride()) * 4
	if per >= row {
		return fmt.Sprintf("dense: %d bytes kept a node added, one dense computed row is %d", per, row)
	}
	return fmt.Sprintf("lean: %d bytes kept a node added, under one dense computed row (%d)", per, row)
}
