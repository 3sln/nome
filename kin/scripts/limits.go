// The Go arm of the limits scenario. See `kin/scripts/limits`.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"nome/adjoin"
	"nome/blocklayout"
	"nome/boxtree"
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
	"nome/styleshare"
	"nome/textpass"
	"nome/tree"
	"nome/usedtext"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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
	case "encoder":
		msg = encoderScenario()
	case "decoder":
		msg = decoderScenario()
	case "frames":
		msg = caught(func() {
			sc := mustNome(mustNome(nome.New(nome.NewConfig())).Scene(encoderDoc, nil))
			if err := sc.Frames(nome.Sequence{}, nil, func(nome.Picture) error { return nil }); err != nil {
				panic(err)
			}
		})
	case "held-spill":
		msg = heldSpillScenario(os.Args[2])
	case "raster":
		msg = rasterScenario()
	case "generators":
		msg = generatorsScenario(os.Args[2])
	case "replay":
		msg = replayScenario()
	case "widths":
		msg = widthsScenario()
	case "generated-bytes":
		msg = generatedBytesScenario()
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

// heldSpillScenario is D1915: a windowed render's held pages on the
// embedder's spill. A ledger forced windowed holds its pages for
// `counter(pages)` (D1902); in memory by default, and with a spill opener
// every held page goes to one spill opened for the render and is read back
// once at the last window, the whole render's bytes either way; a spill that
// fails is `spill-failed`, an error and not a panic. Same words in every host.
func heldSpillScenario(cases string) string {
	b, err := os.ReadFile(cases + "/held-ledger.html")
	if err != nil {
		return "no-ledger(" + err.Error() + ")"
	}
	src := string(b)
	m := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
	var out []string
	windowed := func(pages string) *nome.Config { return nome.NewConfig().Setting("eager-window-pages", pages) }
	whole, _ := mustNome(nome.New(windowed("1000000"))).Render(src, m)
	if got, err := mustNome(nome.New(windowed("0"))).Render(src, m); err == nil && len(got) > 0 && bytes.Equal(got, whole) {
		out = append(out, "held-same")
	} else {
		out = append(out, fmt.Sprintf("held-differs(%v %d %d)", err, len(got), len(whole)))
	}
	writes, reads := 0, 0
	var opened []*countingSpill
	sc := windowed("0").Spill(func() (nome.Spill, error) {
		s := &countingSpill{}
		opened = append(opened, s)
		return s, nil
	})
	got, err := mustNome(nome.New(sc)).Render(src, m)
	for _, s := range opened {
		writes, reads = writes+s.writes, reads+s.reads
	}
	if err == nil && bytes.Equal(got, whole) && writes > 0 && reads == writes {
		out = append(out, "held-spilled")
	} else {
		out = append(out, fmt.Sprintf("held-not-spilled(%v writes=%d reads=%d)", err, writes, reads))
	}
	fc := windowed("0").Spill(func() (nome.Spill, error) { return &countingSpill{fail: true}, nil })
	if _, err := mustNome(nome.New(fc)).Render(src, m); err != nil {
		var e *nome.Error
		if errors.As(err, &e) {
			out = append(out, string(e.Kind)+":"+e.Name)
		} else {
			out = append(out, fmt.Sprintf("no-kind(%v)", err))
		}
	} else {
		out = append(out, "no-error")
	}
	return strings.Join(out, " ")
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

// VT5: THE ENCODER PORT'S CONTRACT. An encoder whose Open or Frame fails is
// `encoder-failed`, a returned error; a sequence past `frames` is that
// limit's breach before a frame is made; the encoder is called one picture
// at a time in index order, every frame accounted for by the spans, even on
// four workers; and the scene encodes the same bytes after the failures.
const encoderDoc = `<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"duration":"2s","cues":[
 {"id":"a","at":"0.5s","op":"class","target":"#b","add":"on"},
 {"id":"t","at":"1.2s","op":"text","target":"#b","text":"two"}]}</script>
 <style>body{margin:0}p{margin:0;font-size:12px}.on{color:red}</style></head><body><p id="b">one</p></body></html>`

type probeEncoder struct {
	failOpen, failAt int
	next, frames     int
	inFlight         int32
	order            bool
	finished         int
}

func (p *probeEncoder) Name() string { return "probe" }
func (p *probeEncoder) Capabilities() nome.EncoderCapabilities {
	return nome.EncoderCapabilities{Formats: []string{"rgba8"}, Alpha: true}
}
func (p *probeEncoder) Open(info nome.StreamInfo, w io.Writer) (nome.EncoderSession, error) {
	if p.failOpen == 1 {
		return nil, errors.New("no codec")
	}
	p.frames = info.Frames
	p.order = true
	return p, nil
}
func (p *probeEncoder) Frame(f nome.Picture) error {
	if atomic.AddInt32(&p.inFlight, 1) != 1 {
		p.order = false
	}
	defer atomic.AddInt32(&p.inFlight, -1)
	if f.Index != p.next || f.Span < 1 || len(f.Pixels) != f.Width*f.Height*4 {
		p.order = false
	}
	p.next = f.Index + f.Span
	if p.failAt >= 0 && f.Index >= p.failAt {
		return errors.New("disk full")
	}
	return nil
}
func (p *probeEncoder) Finish() (int64, error) { p.finished++; return 0, nil }

func encoderScenario() string {
	var out []string
	word := func(err error) string {
		var e *nome.Error
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return fmt.Sprintf("no-error(%v)", err)
	}
	seq := nome.Sequence{}
	gif := func(sc *nome.Scene) []byte {
		enc, err := nome.BuiltinEncoder("gif")
		if err != nil {
			panic(err)
		}
		var b bytes.Buffer
		if _, err := sc.Encode(seq, nil, enc, &b); err != nil {
			return []byte(err.Error())
		}
		return b.Bytes()
	}
	sc := mustNome(mustNome(nome.New(nome.NewConfig())).Scene(encoderDoc, nil))
	first := gif(sc)
	_, err := sc.Encode(seq, nil, &probeEncoder{failOpen: 1, failAt: -1}, io.Discard)
	out = append(out, word(err))
	_, err = sc.Encode(seq, nil, &probeEncoder{failAt: 7}, io.Discard)
	out = append(out, word(err))
	limited := mustNome(mustNome(nome.New(nome.NewConfig().Limit("frames", 5))).Scene(encoderDoc, nil))
	p := &probeEncoder{failAt: -1}
	_, err = limited.Encode(seq, nil, p, io.Discard)
	if p.next == 0 {
		out = append(out, word(err))
	} else {
		out = append(out, fmt.Sprintf("framed-past-the-limit(%d)", p.next))
	}
	wide := mustNome(mustNome(nome.New(nome.NewConfig().Threads(4))).Scene(encoderDoc, nil))
	q := &probeEncoder{failAt: -1}
	if _, err := wide.Encode(seq, nil, q, io.Discard); err == nil && q.order && q.next == q.frames && q.frames == 20 && q.finished == 1 {
		out = append(out, "serial")
	} else {
		out = append(out, fmt.Sprintf("not-serial(%v order=%v next=%d frames=%d finished=%d)", err, q.order, q.next, q.frames, q.finished))
	}
	if again := gif(sc); bytes.Equal(again, first) && bytes.Equal(gif(wide), first) && len(first) > 100 {
		out = append(out, "reused")
	} else {
		out = append(out, "not-reused")
	}
	// VT-175: a callback may call its own scene -- a frame and the
	// diagnostics from inside Frames -- and the sequence goes on.
	at, _ := nome.ParseTime("0.5s")
	want, _ := sc.RenderFrame(at, nil)
	said := fmt.Sprintf("<nil> %d", len(sc.Diagnostics()))
	calls, inner := 0, ""
	done := make(chan error, 1)
	go func() {
		done <- sc.Frames(seq, nil, func(nome.Picture) error {
			calls++
			if calls == 1 {
				f, err := sc.RenderFrame(at, nil)
				inner = fmt.Sprintf("%v %d", err, len(sc.Diagnostics()))
				if err == nil && !bytes.Equal(f, want) {
					inner = "another-frame"
				}
			}
			return nil
		})
	}()
	select {
	case err := <-done:
		if err == nil && inner == said && calls > 1 && len(want) > 0 {
			out = append(out, "reentrant")
		} else {
			out = append(out, fmt.Sprintf("not-reentrant(%v %q %d)", err, inner, calls))
		}
	case <-time.After(120 * time.Second):
		out = append(out, "deadlocked")
	}
	out = append(out, audioArms()...)
	return strings.Join(out, " ")
}

// VT7: THE AUDIO PLAN AT THE ENCODER PORT. An encoder that takes audio is
// opened with Scene.Audio's plan and each source's bytes (`audio`); one
// that does not gets `vt-audio-dropped` once a scene however often it
// encodes (`dropped-once`); a source that does not load leaves the plan
// without it, says `vt-media-load` and fails nothing (`unloaded`).
const audioDoc = `<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"16x16","fps":10,"duration":"1s","cues":[
 {"id":"p","at":"0.5s","op":"pause","target":"#a"}]}</script></head><body><audio id="a" src="%s" autoplay></audio></body></html>`

type audioProbe struct {
	plan nome.AudioPlan
}

func (p *audioProbe) Name() string { return "audio-probe" }
func (p *audioProbe) Capabilities() nome.EncoderCapabilities {
	return nome.EncoderCapabilities{Formats: []string{"rgba8"}, Alpha: true, Audio: true}
}
func (p *audioProbe) Open(info nome.StreamInfo, w io.Writer) (nome.EncoderSession, error) {
	p.plan = info.Audio
	return p, nil
}
func (p *audioProbe) Frame(nome.Picture) error { return nil }
func (p *audioProbe) Finish() (int64, error)   { return 0, nil }

func audioArms() []string {
	var out []string
	seq := nome.Sequence{}
	sc := mustNome(mustNome(nome.New(nome.NewConfig())).Scene(fmt.Sprintf(audioDoc, "data:,tone"), nil))
	want, err := sc.Audio(seq)
	p := &audioProbe{}
	_, err2 := sc.Encode(seq, nil, p, io.Discard)
	g := p.plan
	if err == nil && err2 == nil && len(g.Segments) == 1 && len(g.Sources) == 1 && string(g.Sources[0].Blob) == "tone" &&
		g.JSON == want.JSON && g.Samples == 48000 && g.Segments[0].Length == 24000 && !g.Segments[0].Muted {
		out = append(out, "audio")
	} else {
		out = append(out, fmt.Sprintf("not-audio(%v %v %d %d %d)", err, err2, len(g.Segments), len(g.Sources), g.Samples))
	}
	dropped := func(sc *nome.Scene) int {
		n := 0
		for _, d := range sc.Diagnostics() {
			if d.Name == "vt-audio-dropped" {
				n++
			}
		}
		return n
	}
	gif := mustNome(nome.BuiltinEncoder("gif"))
	quiet := mustNome(mustNome(nome.New(nome.NewConfig())).Scene(fmt.Sprintf(audioDoc, "data:,tone"), nil))
	_, e1 := quiet.Encode(seq, nil, gif, io.Discard)
	_, e2 := quiet.Encode(seq, nil, gif, io.Discard)
	if e1 == nil && e2 == nil && dropped(quiet) == 1 && dropped(sc) == 0 {
		out = append(out, "dropped-once")
	} else {
		out = append(out, fmt.Sprintf("not-dropped-once(%v %v %d %d)", e1, e2, dropped(quiet), dropped(sc)))
	}
	gone := mustNome(mustNome(nome.New(nome.NewConfig())).Scene(fmt.Sprintf(audioDoc, "https://nowhere.test/a.wav"), nil))
	q := &audioProbe{}
	_, e3 := gone.Encode(seq, nil, q, io.Discard)
	loads := 0
	for _, d := range gone.Diagnostics() {
		if d.Name == "vt-media-load" {
			loads++
		}
	}
	if e3 == nil && len(q.plan.Segments) == 0 && len(q.plan.Sources) == 0 && loads == 1 && q.plan.Samples == 48000 {
		out = append(out, "unloaded")
	} else {
		out = append(out, fmt.Sprintf("not-unloaded(%v %d %d %d)", e3, len(q.plan.Segments), len(q.plan.Sources), loads))
	}
	return out
}

// VT6: THE MEDIADECODER PORT'S CONTRACT. A decoder whose Open fails, whose
// Frame fails, or whose answer is not its size's pixels is
// `media-decoder-failed`, a returned error, and the scene renders the same
// bytes after; a `media-bytes` limit of one byte evicts every picture and
// changes none.
const decoderDoc = `<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"64x48","fps":10,"cues":[
 {"id":"gone","at":"1s","op":"remove","target":"#v"}]}</script>
 <style>body{margin:0}video{width:32px;height:24px}</style></head><body><video id="v" src="data:,media" autoplay></video></body></html>`

type probeDecoder struct {
	failOpen, badSize bool
	failAt            string // the media time whose Frame fails; "" never
}

type probeMedia struct{ p *probeDecoder }

func (p *probeDecoder) Name() string           { return "probe" }
func (p *probeDecoder) Capabilities() []string { return []string{"video"} }
func (p *probeDecoder) Open(blob []byte, url string) (nome.MediaSession, error) {
	if p.failOpen {
		return nil, errors.New("no codec")
	}
	return &probeMedia{p}, nil
}
func (m *probeMedia) Info() nome.MediaInfo {
	return nome.MediaInfo{Duration: mustNome(nome.ParseTime("4s")), Width: 16, Height: 12}
}
func (m *probeMedia) Frame(req nome.MediaRequest) (nome.MediaFrame, error) {
	if m.p.failAt != "" && req.Time.String() == m.p.failAt {
		return nome.MediaFrame{}, errors.New("corrupt frame")
	}
	n := req.Width * req.Height * 4
	if m.p.badSize {
		n++
	}
	px := make([]byte, n)
	for i := range px {
		px[i] = byte(i * 7)
	}
	for i := 3; i < len(px); i += 4 {
		px[i] = 255
	}
	return nome.MediaFrame{Time: req.Time, Width: req.Width, Height: req.Height, Format: "rgba8", Pixels: px}, nil
}
func (m *probeMedia) Close() error { return nil }

func decoderScenario() string {
	var out []string
	word := func(err error) string {
		var e *nome.Error
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return fmt.Sprintf("no-error(%v)", err)
	}
	scene := func(cfg *nome.Config, d *probeDecoder) *nome.Scene {
		return mustNome(mustNome(nome.New(cfg.MediaDecoder(d))).Scene(decoderDoc, nil))
	}
	t0, t7 := mustNome(nome.ParseTime("0s")), mustNome(nome.ParseTime("0.7s"))
	_, err := scene(nome.NewConfig(), &probeDecoder{failOpen: true}).RenderFrame(t0, nil)
	out = append(out, word(err))
	sc := scene(nome.NewConfig(), &probeDecoder{failAt: "0.7s"})
	first, err := sc.RenderFrame(t0, nil)
	if err == nil {
		out = append(out, "ok")
	} else {
		out = append(out, word(err))
	}
	_, err = sc.RenderFrame(t7, nil)
	out = append(out, word(err))
	if again, err := sc.RenderFrame(t0, nil); err == nil && bytes.Equal(again, first) {
		out = append(out, "reused")
	} else {
		out = append(out, fmt.Sprintf("not-reused(%v)", err))
	}
	_, err = scene(nome.NewConfig(), &probeDecoder{badSize: true}).RenderFrame(t0, nil)
	out = append(out, word(err))
	full := scene(nome.NewConfig(), &probeDecoder{})
	tight := scene(nome.NewConfig().Limit("media-bytes", 1), &probeDecoder{})
	times := []nome.Time{t0, t7, t0, mustNome(nome.ParseTime("0.3s")), t7}
	same := true
	for _, t := range times {
		a, e1 := full.RenderFrame(t, nil)
		b, e2 := tight.RenderFrame(t, nil)
		if e1 != nil || e2 != nil || !bytes.Equal(a, b) {
			same = false
		}
	}
	if same {
		out = append(out, "bounded")
	} else {
		out = append(out, "not-bounded")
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
	// D1702: and `pgen`, as a projected document holds it, is packed -- a
	// cell a node and a row only a node with generated content has (these
	// tables have none) -- against the dense `pg-stride` cells a node.
	{
		e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
		d := mustNome(e.Expand(doc(800)))
		if _, err := d.Resolve(e); err != nil {
			panic(err)
		}
		mustNome(e.Project(d, nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}))
		cells, n := port.CellsLen(d.Generated(e)), dom.NodeCount(d.Nodes)
		if n == 0 || 2*int64(cells) >= int64(n)*int64(boxtree.PgStride()) {
			return fmt.Sprintf("dense pgen: %d cells for %d nodes, half the dense arena is %d", cells, n, int64(n)*int64(boxtree.PgStride())/2)
		}
	}
	// D1855 (ST42): AND THE LAYOUT MODEL STAYS NARROWER THAN THE ARENA THAT
	// SETS THE NODE CEILING. A box's dense row was 69 cells (D1774 -> 28,
	// D1854 -> 24); its cold fields live in a record only a box that sets
	// one has. On a document of headings, paragraphs and lists that sets
	// none of them, the model the production fill builds (`LayoutFacts`:
	// rows and tail) grows per box it adds by its row and nothing else, and
	// that must stay within the widest other per-box arena -- the node, the
	// box or the text cache row, whichever `lk-node-ceiling` divides by -- so
	// the model is never what lowers the ceiling. A cold field moved back
	// into the row (D1854's four clamps: 28 cells), every cold field dense
	// again (74), or a default that makes every box a record (24 + 52) is
	// over it. The difference of two documents cancels the root's boxes.
	modelNote := ""
	{
		prose := func(sections int) string {
			var b strings.Builder
			b.WriteString("<!doctype html><html lang=\"en\"><head><title>t</title><style>\n" +
				"h2 { margin: 12pt 0 6pt } p { margin: 0 0 6pt; text-align: justify } li { margin: 0 }\n" +
				"</style></head><body>")
			for i := 0; i < sections; i++ {
				fmt.Fprintf(&b, "<h2>Section %d</h2><p>Paragraph %d of the guard, <em>with</em> some inline text.</p>"+
					"<p>Another paragraph %d.</p><ul><li>one</li><li>two %d</li></ul>", i, i, i, i)
			}
			b.WriteString("</body></html>")
			return b.String()
		}
		model := func(sections int) (int64, int64) {
			e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
			d := mustNome(e.Expand(prose(sections)))
			if _, err := d.Resolve(e); err != nil {
				panic(err)
			}
			facts, m := port.NewCells(), port.NewCells()
			d.LayoutFacts(e, facts, m)
			return int64(port.CellsLen(m)), int64(d.BoxCount(e))
		}
		cs, bs := model(100)
		cl, bl := model(400)
		widest := int64(dom.NodeStride())
		for _, w := range []int32{boxtree.BoxStride(), textpass.TcStride()} {
			if int64(w) > widest {
				widest = int64(w)
			}
		}
		if bl <= bs || cl <= cs {
			return fmt.Sprintf("no model growth: %d boxes %d cells, then %d boxes %d cells", bs, cs, bl, cl)
		}
		if cl-cs > widest*(bl-bs) {
			return fmt.Sprintf("dense model: %d cells a box added (%d over %d boxes), the widest other per-box arena is %d",
				(cl-cs)/(bl-bs), cl-cs, bl-bs, widest)
		}
		modelNote = fmt.Sprintf("; layout model %d cells over %d boxes added, within the widest other per-box arena (%d a box)", cl-cs, bl-bs, widest)
	}
	// D1882 (EW3): AN ARENA WHOSE ROWS ARE A FUNCTION OF THE STYLE CLASS
	// DOES NOT GROW WITH THE NODES. D1882's census of the 2,000-page ledger
	// (1.2M nodes, 65 classes) found every per-node row of the display
	// arena, the sparse computed rows and the style runs repeated by class.
	// After projection the classification's rows by element (`sy-index`,
	// 31 bytes a node there), `su-fill`'s footer key (its copy of the sparse
	// rows, 20) and the box tree's display arena (28) are kept no more: the
	// first two are given back when the table is complete, the third once
	// the box tree is built. So between two documents of the same classes
	// each of these, and the classes and their buckets, must grow by less
	// than one cell a node added -- an arena kept a cell or more a node is
	// one of them back. The difference of two documents cancels the root's.
	classNote := ""
	{
		arenas := func(rows int) (map[string]int64, int64) {
			e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
			d := mustNome(e.Expand(doc(rows)))
			if _, err := d.Resolve(e); err != nil {
				panic(err)
			}
			mustNome(e.Project(d, nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}))
			return d.CascadeArenas(), int64(dom.NodeCount(d.Nodes))
		}
		as, ns := arenas(200)
		al, nl := arenas(800)
		stride := int64(styleshare.SyClassStride())
		if nl <= ns || al["share-nodes"] <= as["share-nodes"] {
			return fmt.Sprintf("no cascade growth: %d nodes, then %d", ns, nl)
		}
		if as["share-classes"]/stride != al["share-classes"]/stride {
			return fmt.Sprintf("the guard's documents differ in classes: %d and %d", as["share-classes"]/stride, al["share-classes"]/stride)
		}
		added := int64(0)
		for _, k := range []string{"share-byel", "share-key", "share-classes", "share-buckets", "disp"} {
			if al[k]-as[k] >= nl-ns {
				return fmt.Sprintf("per-node %s: %d cells kept over %d nodes added, rows of a style class held once a node", k, al[k]-as[k], nl-ns)
			}
			added += al[k] - as[k]
		}
		// D1883: AND THE STYLE INDEX IS A START A NODE, NOT A LINK A ROW. The
		// cascade adds an element's rows together, in element order, so the
		// index finds an element's candidates by its range; it grows by a
		// start a node added (and a sixteenth of the rows in chain heads),
		// which is less than the rows the document added. The chains (a link
		// a row and a head a bucket) are at least as many.
		dr, dx := al["style-rows"]-as["style-rows"], al["style-index"]-as["style-index"]
		if dr <= 0 {
			return fmt.Sprintf("no style rows added: %d, then %d", as["style-rows"], al["style-rows"])
		}
		if dx >= dr {
			return fmt.Sprintf("style index: %d cells added for %d rows added, a link a row", dx, dr)
		}
		// D1888, D1889 (EW3): AND THE STYLE ROWS AND THE SPARSE COMPUTED ROWS
		// ARE KEPT A CLASS AT A TIME. The style arena's directory is a start
		// and a block an element (two cells a node id), not an element and a
		// block a row (two cells a row, 8.3 rows a node here); its index has no
		// starts of its own (the arena's), so past its chain heads it grows
		// by none a node; and the computed-text table's sparse rows (every
		// node under a table inherits `font-variant-numeric`, five cells a
		// row by node) are a block's, so the table grows by its index (a block
		// and a parent a node) and no row a node. Each bound is a cell a node
		// above what the class form holds and below the form it replaced.
		dn := nl - ns
		if ds := al["style"] - as["style"]; ds >= 3*dn {
			return fmt.Sprintf("style rows by row: %d cells over %d nodes added, a directory cell pair a row", ds, dn)
		}
		if dh := dx - (al["style-index-buckets"] - as["style-index-buckets"]); dh >= dn {
			return fmt.Sprintf("style index starts of its own: %d cells past its chain heads over %d nodes added", dh, dn)
		}
		if dt := al["rows"] - as["rows"]; dt >= 3*dn {
			return fmt.Sprintf("sparse rows by node: the computed-text table %d cells over %d nodes added", dt, dn)
		}
		classNote = fmt.Sprintf("; class arenas %d cells over %d nodes added (%d classes); style index %d cells for %d rows added; style %d cells, computed text %d cells over the nodes added",
			added, nl-ns, al["share-classes"]/stride, dx, dr, al["style"]-as["style"], al["rows"]-as["rows"])
	}
	// D1912 (EW10): AND THE CASCADE'S WORKING ARENAS ARE A BATCH'S, NOT THE
	// DOCUMENT'S. A document of more elements than a batch (4,096) is
	// matched and cascaded a batch of elements at a time, so the most cells
	// one batch's matches, their order and its dense style rows held at once
	// is the same on a document three times as long, which runs three times
	// the batches; the whole-document arenas were 114 MiB of matches and 24
	// of order on the 2,000-page ledger. D1913: and the pseudo-elements'
	// matches kept are by pseudo-element an element has, not one per
	// element: HTML's sheet gives every element a `::footnote-call` and a
	// `::footnote-marker` (ten cells), kept now only where a footnote can be
	// (these tables have none), so they grow by under a cell a node added.
	batchNote := ""
	{
		arenas := func(rows int) map[string]int64 {
			e := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
			d := mustNome(e.Expand(doc(rows)))
			if _, err := d.Resolve(e); err != nil {
				panic(err)
			}
			return d.CascadeArenas()
		}
		as, al := arenas(1200), arenas(3600)
		if as["batches"] < 2 || al["batches"] < 2*as["batches"] {
			return fmt.Sprintf("the cascade ran whole: %d batches over %d nodes, %d over %d", as["batches"], as["nodes"], al["batches"], al["nodes"])
		}
		if al["batch-peak"] > as["batch-peak"]+as["batch-peak"]/4 {
			return fmt.Sprintf("working arenas by the document: one batch held %d cells over %d nodes, %d over %d", as["batch-peak"], as["nodes"], al["batch-peak"], al["nodes"])
		}
		dn := al["nodes"] - as["nodes"]
		if dp := al["pseudo-matches"] - as["pseudo-matches"]; dp >= dn {
			return fmt.Sprintf("pseudo-element matches by element: %d cells kept over %d nodes added", dp, dn)
		}
		batchNote = fmt.Sprintf("; cascade batches %d and %d, one batch's working arenas %d and %d cells over %d and %d nodes, pseudo-element matches %d cells added",
			as["batches"], al["batches"], as["batch-peak"], al["batch-peak"], as["nodes"], al["nodes"], al["pseudo-matches"]-as["pseudo-matches"])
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
	return fmt.Sprintf("lean: %d bytes kept a node added, under one dense computed row (%d)%s%s%s", per, row, modelNote, classNote, batchNote)
}

// ---------------------------------------------------------- D1698 (BG3a)
//
// GENERATORS: a data-driven expander's rows equal the same rows written as a
// declarative shadow root; a failing open, next or close is `generator-failed`
// naming the tag and the place, its cause kept, and close ran; a memoised
// generator is read once in a render its Packs renders twice, a replayable
// one opened again; `generated-bytes` and the `work` gas refuse by name, and
// close ran. Every host prints the same words (`kin/scripts/limits`).

const genHead = `<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style><table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>`
const genTail = `</tbody></table>`

func genRow(i int) string {
	return fmt.Sprintf(`<tr><td>Account %d</td><td class="n">%d</td></tr>`, i, i*37%1000)
}

func genDoc(body string) string {
	return `<!doctype html><html lang="en"><head><title>Ledger</title></head><body><h1>Report</h1>` + body + `<p>End.</p></body></html>`
}

// ledger is a row cursor over n rows: `want` rows a chunk (fewer at the end),
// failing at the call failAt if it is >= 0, its Close failing if failClose;
// empty chunks forever if endless.
type ledger struct {
	n, at, failAt, calls int
	endless, failClose   bool
	log                  *genLog
}

type genLog struct{ opens, nexts, closes int }

var errCursor = errors.New("cursor lost")
var errConn = errors.New("no connection")
var errClose = errors.New("close refused")

func (l *ledger) Next(want int) (string, bool, error) {
	l.log.nexts++
	call := l.calls
	l.calls++
	if call == l.failAt {
		return "", false, errCursor
	}
	if l.endless {
		return "", true, nil
	}
	if l.at >= l.n {
		return "", false, nil
	}
	var b strings.Builder
	for k := 0; k < want && l.at < l.n; k++ {
		b.WriteString(genRow(l.at))
		l.at++
	}
	return b.String(), true, nil
}

func (l *ledger) Close() error {
	l.log.closes++
	if l.failClose {
		return errClose
	}
	return nil
}

func genConfig(log *genLog, n int, failAt int, endless, failClose, failOpen, replayable bool) *nome.Config {
	return nome.NewConfig().Setting("pdf-ua", "no").Generator("x-ledger", func(ctx *nome.Context) (nome.Frame, nome.Generator, error) {
		log.opens++
		if failOpen {
			return nome.Frame{}, nil, errConn
		}
		return nome.Frame{Head: genHead, Tail: genTail}, &ledger{n: n, failAt: failAt, endless: endless, failClose: failClose, log: log}, nil
	}, nome.GenOptions{Token: "ledger@1", Replayable: replayable})
}

func generatorsScenario(root string) string {
	m := nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}
	var out []string
	word := func(err error) string {
		var e *nome.Error
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return fmt.Sprintf("no-error(%v)", err)
	}
	// (a) the rows as a generator == the rows as a declarative shadow root.
	var rows strings.Builder
	for i := 0; i < 300; i++ {
		rows.WriteString(genRow(i))
	}
	dsd := genDoc(`<x-ledger><template shadowrootmode="open">` + genHead + rows.String() + genTail + `</template></x-ledger>`)
	plain := mustNome(nome.New(nome.NewConfig().Setting("pdf-ua", "no")))
	want := mustNome(plain.Render(dsd, m))
	log := &genLog{}
	gen := mustNome(nome.New(genConfig(log, 300, -1, false, false, false, false)))
	got, err := gen.Render(genDoc(`<x-ledger></x-ledger>`), m)
	var sink bytes.Buffer
	err2 := gen.RenderTo(&sink, genDoc(`<x-ledger></x-ledger>`), m)
	if err == nil && err2 == nil && bytes.Equal(got, want) && bytes.Equal(sink.Bytes(), want) && log.closes == 2 {
		out = append(out, fmt.Sprintf("same(nexts=%d)", log.nexts))
	} else {
		out = append(out, fmt.Sprintf("differs(%v %v %d %d %d)", err, err2, len(got), len(want), log.closes))
	}
	// (b) a failing next, open and close.
	fail := func(label, place string, cause error, wantCloses int, cfg *nome.Config, l *genLog) {
		_, err := mustNome(nome.New(cfg)).Render(genDoc(`<x-ledger></x-ledger>`), m)
		w := label + ":" + word(err)
		var e *nome.Error
		if errors.As(err, &e) && strings.Contains(e.Message, "the generator for <x-ledger> failed "+place+": "+cause.Error()) {
			w += ":named"
		}
		if errors.Is(err, cause) {
			w += ":cause"
		}
		w += fmt.Sprintf(":closes=%d", l.closes)
		if l.closes != wantCloses {
			w += "(wrong)"
		}
		out = append(out, w)
	}
	l1 := &genLog{}
	fail("next", "at chunk 2", errCursor, 1, genConfig(l1, 300, 2, false, false, false, false), l1)
	l2 := &genLog{}
	fail("open", "opening", errConn, 0, genConfig(l2, 300, -1, false, false, true, false), l2)
	l3 := &genLog{}
	fail("close", "closing", errClose, 1, genConfig(l3, 300, -1, false, true, false, false), l3)
	// (c) memoised and replayable, through a render its Packs runs twice.
	cat, _ := os.ReadFile(filepath.Join(root, "gen-catalogue.tsv"))
	dict, _ := os.ReadFile(filepath.Join(root, "gen-hyph.tex"))
	packed := genDoc(`<p lang="pl" style="hyphens:auto;width:9em">Konstantynopolita&#324;czykowianeczka nied&#378;wiedziowatych przeciwdzia&#322;aj&#261;cych</p><x-ledger></x-ledger>`)
	var pdfs [][]byte
	for i, replayable := range []bool{false, true} {
		l := &genLog{}
		cache := filepath.Join(root, fmt.Sprintf("gen-cache-go-%d", i))
		p := nome.NewPacks().Mode(nome.PacksCache).CacheDir(cache).Catalogue(cat).OnPackNeeded(func(r nome.PackRequest) nome.PackDecision {
			return nome.PackDecision{Action: nome.PackProvide, Data: dict}
		})
		e := mustNome(nome.New(genConfig(l, 100, -1, false, false, false, replayable).Packs(p)))
		b, err := e.Render(packed, m)
		label := "memo"
		if replayable {
			label = "replay"
		}
		if err != nil {
			out = append(out, label+":"+word(err))
			continue
		}
		pdfs = append(pdfs, b)
		out = append(out, fmt.Sprintf("%s:opens=%d:nexts=%d:closes=%d", label, l.opens, l.nexts, l.closes))
	}
	if len(pdfs) == 2 && bytes.Equal(pdfs[0], pdfs[1]) {
		out = append(out, "equal")
	} else {
		out = append(out, "unequal")
	}
	// (d) the limits, by name, and close ran.
	limit := func(label string, cfg *nome.Config, l *genLog) {
		_, err := mustNome(nome.New(cfg)).Render(genDoc(`<x-ledger></x-ledger>`), m)
		out = append(out, fmt.Sprintf("%s:%s:closes=%d", label, word(err), l.closes))
	}
	l4 := &genLog{}
	limit("bytes", genConfig(l4, 300, -1, false, false, false, false).Limit("generated-bytes", 2000), l4)
	l5 := &genLog{}
	limit("gas", genConfig(l5, 0, -1, true, false, false, false).Limit("work", 1), l5)
	l6 := &genLog{}
	limit("endless", genConfig(l6, 0, -1, true, false, false, false), l6)
	out = append(out, fmt.Sprintf("endless-nexts=%d", l6.nexts))
	// and the engine that failed renders again, the same bytes.
	if again, err := gen.Render(genDoc(`<x-ledger></x-ledger>`), m); err == nil && bytes.Equal(again, want) {
		out = append(out, "reused")
	} else {
		out = append(out, "not-reused")
	}
	return strings.Join(out, " ")
}

// ------------------------------------------------- D1827 (B37), D1839 (B38)
//
// A REPLAYABLE SOURCE THAT CHANGES ON REOPEN IS AN ERROR. A windowed render
// (D1818) opens a replayable ledger three times: measure, count, write. Rows
// that differ on the count or the write pass are `generator-failed` naming the
// change, in RenderTo and Render alike: no fallback, never a second file after
// the first's prefix, no PDF from Render. A cell the window grammar declines
// is a layout decline, not a change: it falls back unless a window is already
// the embedder's. Every host prints the same words (`kin/scripts/limits`).

const replaySrc = `<!doctype html><style>@page{size:440px 450px;margin:30px;@bottom-right{content:counter(page) "/" counter(pages)}}body{page:ledger;margin:0}x-rows{display:block}</style><x-rows></x-rows>`
const replayHead = `<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>`
const replayRows = 2600

// replayRow is row i on open `open`; open `change` alters row 2500, as plain
// text ("text") or as a cell the window grammar refuses ("decline").
func replayRow(i, open, change int, how string) string {
	cell := "<td>"
	name := fmt.Sprintf("Entry %d", i)
	if how == "wide" && i == 2500 {
		name = strings.Repeat("W", 60)
	} else if open == change && i == 2500 {
		if how == "decline" {
			cell = `<td data-a="1">`
		} else {
			name = strings.Repeat("Changed ", 200)
		}
	}
	return fmt.Sprintf("<tr><td>%d</td>%s%s</td></tr>\n", i, cell, name)
}

type replayLedger struct {
	at, open, change int
	how              string
	log              *genLog
}

func (r *replayLedger) Next(want int) (string, bool, error) {
	r.log.nexts++
	if r.at >= replayRows {
		return "", false, nil
	}
	var b strings.Builder
	for k := 0; k < min(want, 37) && r.at < replayRows; k++ {
		b.WriteString(replayRow(r.at, r.open, r.change, r.how))
		r.at++
	}
	return b.String(), true, nil
}

func (r *replayLedger) Close() error { r.log.closes++; return nil }

func replayScenario() string {
	var out []string
	run := replayRunner(replayHead, &out)
	run("stable", -1, "", true, true)
	run("count", 2, "text", true, true)
	run("count-decline", 2, "decline", true, true)
	run("write", 3, "text", true, true)
	run("late", 3, "decline", true, true)
	run("bytes", 3, "decline", false, true)
	run("render-count", 2, "text", false, true)
	run("render-write", 3, "text", false, true)
	return strings.Join(out, " ")
}

// ---------------------------------------------------------- D1832 (BG3b 4a)
//
// KNOWN COLUMN WIDTHS SKIP THE MEASURE PASS. A fixed table with a definite
// width, or one whose every column has a declared width no row outgrows, is
// opened twice, count and write: the count pass is the first read, and the
// write pass's rows are compared with its (B37). A change on the first read is
// found once the write pass has started, so RenderTo refuses it by name; a row
// that outgrows its declared width declines in the count pass and falls back.
// A one-shot source is opened once. Every host prints the same words.
const widthsFixedHead = `<style>table{table-layout:fixed;width:100%;border-collapse:collapse;font:12px sans-serif}td{border-bottom:1px solid #888}</style><table><thead><tr><th style="width:120px">ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>`
const widthsDeclaredHead = `<style>table{width:100%;border-collapse:collapse;font:12px sans-serif}th,td{width:150px}td{border-bottom:1px solid #888}</style><table><thead><tr><th>ID</th><th>Name</th></tr></thead><tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>`

func widthsScenario() string {
	var out []string
	fixed := replayRunner(widthsFixedHead, &out)
	fixed("fixed", -1, "", true, true)
	fixed("fixed-count", 1, "text", true, true)
	fixed("fixed-write", 2, "text", true, true)
	fixed("fixed-bytes", 2, "decline", false, true)
	fixed("fixed-render", 2, "text", false, true)
	fixed("fixed-once", -1, "", true, false)
	declared := replayRunner(widthsDeclaredHead, &out)
	declared("declared", -1, "", true, true)
	declared("declared-wide", -1, "wide", true, true)
	return strings.Join(out, " ")
}

// replayRunner renders a generator of replayRows rows into the frame `head`
// and appends each run's words to out: the bytes against the literal
// document's, a refusal by name, the opens.
func replayRunner(head string, out *[]string) func(string, int, string, bool, bool) {
	m := nome.Medium{Inline: 440 * 64, FirstRoom: 450 * 64, NextRoom: 450 * 64}
	literal := func(how string) []byte {
		var rows strings.Builder
		for i := 0; i < replayRows; i++ {
			rows.WriteString(replayRow(i, 0, -1, how))
		}
		doc := strings.Replace(replaySrc, "</x-rows>", `<template shadowrootmode="open">`+head+rows.String()+`</tbody></table></template></x-rows>`, 1)
		return mustNome(mustNome(nome.New(nome.NewConfig())).Render(doc, m))
	}
	plain := literal("")
	return func(label string, change int, how string, streamed, replayable bool) {
		want := plain
		if how == "wide" {
			want = literal(how)
		}
		l := &genLog{}
		e := mustNome(nome.New(nome.NewConfig().Generator("x-rows", func(*nome.Context) (nome.Frame, nome.Generator, error) {
			l.opens++
			return nome.Frame{Head: head, Tail: "</tbody></table>"}, &replayLedger{open: l.opens, change: change, how: how, log: l}, nil
		}, nome.GenOptions{Replayable: replayable})))
		var got []byte
		var err error
		if streamed {
			var sink bytes.Buffer
			err = e.RenderTo(&sink, replaySrc, m)
			got = sink.Bytes()
		} else {
			got, err = e.Render(replaySrc, m)
		}
		w := label + ":"
		var ne *nome.Error
		switch {
		case err == nil && bytes.Equal(got, want):
			w += "same"
		case err == nil:
			w += fmt.Sprintf("differs(%d)", bytes.Count(got, []byte("%PDF-")))
		case errors.As(err, &ne):
			w += string(ne.Kind) + ":" + ne.Name
			if strings.Contains(ne.Message, "the generator for <x-rows> failed at chunk ") && strings.HasSuffix(ne.Message, ": generator content changed on replay") {
				w += ":changed"
			}
			w += fmt.Sprintf(":files=%d", bytes.Count(got, []byte("%PDF-")))
		default:
			w += fmt.Sprintf("error(%v)", err)
		}
		w += fmt.Sprintf(":opens=%d", l.opens)
		if l.closes != l.opens {
			w += fmt.Sprintf("(closes=%d)", l.closes)
		}
		*out = append(*out, w)
	}
}

// generatedBytesScenario is the NOME_LIMIT_GENERATED_BYTES row: three chunks
// of rows, refused when the bound is low and quiet at the default.
func generatedBytesScenario() string {
	return caught(func() {
		e := mustNome(nome.New(genConfig(&genLog{}, 3, -1, false, false, false, false)))
		mustNome(e.Render(genDoc(`<x-ledger></x-ledger>`), nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}))
	})
}

// D1728, VT-100..VT-106: THE RASTER PORT. Two PNG pages, a flat background
// and a linear gradient; and a PDF page with a blurred box (a filter island).
// See `kin/scripts/limits`.
const rasterDoc = `<style>@page{size:120px 60px;margin:0}body{margin:0}div{height:60px}` +
	`.a{background:#08f}.b{background:linear-gradient(red,blue)}</style>` +
	`<div class=a></div><div class=b style="break-before:page"></div>`
const rasterText = `<style>@page{size:120px 60px;margin:5px 3px}body{margin:4px;font:15px sans-serif}p{transform:rotate(-7deg) translate(2px,1px)}</style><p>Hg&eacute; 12</p>`
const rasterIsland = `<style>@page{size:120px 60px;margin:0}body{margin:0}</style>` +
	`<div style="margin:10px;width:30px;height:30px;background:#f00;filter:blur(2px)"></div>`

// rasterImages is four PNG pages each drawing the same image: its id is
// defined on the session once.
const rasterImages = `<style>@page{size:40px 40px;margin:0}body{margin:0}img{display:block;width:40px;height:40px;break-after:page}</style>` +
	`<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E">` +
	`<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E">` +
	`<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E">` +
	`<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='4'%3E%3Crect width='4' height='2' fill='%2300f'/%3E%3C/svg%3E">`

// fakeRaster draws every unit it is handed as opaque magenta, declares every
// capability but `lacks`, and records its sessions, definitions, the
// sentences it hears, and the most calls it saw at once.
type fakeRaster struct {
	lacks   string
	fail    string
	serial  bool
	mu      sync.Mutex
	notes   []string
	drawn   int
	opened  int
	closed  int
	defined map[uint64]int
	inside  int
	most    int
}

func (f *fakeRaster) Name() string { return "fake" }
func (f *fakeRaster) Capabilities() []string {
	var out []string
	for _, w := range nome.RasterCapabilities() {
		if w != f.lacks {
			out = append(out, w)
		}
	}
	return append(out, "a-word-nome-does-not-know")
}
func (f *fakeRaster) Concurrency() string {
	if f.serial {
		return "serial"
	}
	return "concurrent"
}
func (f *fakeRaster) Open() (nome.RasterSession, error) {
	f.mu.Lock()
	f.opened++
	f.mu.Unlock()
	return &fakeSession{f}, nil
}

type fakeSession struct{ f *fakeRaster }

func (s *fakeSession) enter() func() {
	f := s.f
	f.mu.Lock()
	f.inside++
	if f.inside > f.most {
		f.most = f.inside
	}
	f.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	return func() { f.mu.Lock(); f.inside--; f.mu.Unlock() }
}
func (s *fakeSession) Define(r nome.RasterResource) error {
	defer s.enter()()
	f := s.f
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.defined == nil {
		f.defined = map[uint64]int{}
	}
	f.defined[r.ID]++
	return nil
}
func (s *fakeSession) Render(u nome.RasterUnit, dst []byte) error {
	defer s.enter()()
	f := s.f
	if f.fail == "error" {
		return errors.New("the fake backend refuses")
	}
	if f.fail == "panic" {
		panic("the fake backend panics")
	}
	if len(u.Tape) < 72 || string(u.Tape[:4]) != "NRT3" || u.Format.Sample != "u8" || u.Format.Alpha != "premultiplied" ||
		len(dst) != u.Width*u.Height*4 {
		return errors.New("not a tape v3 unit in the display format")
	}
	f.mu.Lock()
	f.drawn++
	f.mu.Unlock()
	for i := 0; i < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = 255, 0, 255, 255
	}
	return nil
}
func (s *fakeSession) RasterNotice(note string) {
	s.f.mu.Lock()
	s.f.notes = append(s.f.notes, note)
	s.f.mu.Unlock()
}
func (s *fakeSession) Close() error {
	s.f.mu.Lock()
	s.f.closed++
	s.f.mu.Unlock()
	return nil
}

// outlineTape is the built-in behind the port declaring every capability but
// `glyph-font`, so glyph runs reach it as outlines (command 64).
type outlineTape struct{ renders int }

func (o *outlineTape) Name() string { return "outline-tape" }
func (o *outlineTape) Capabilities() []string {
	var out []string
	for _, w := range nome.TapeBackend().Capabilities() {
		if w != "glyph-font" {
			out = append(out, w)
		}
	}
	return out
}
func (o *outlineTape) Concurrency() string { return "serial" }
func (o *outlineTape) Open() (nome.RasterSession, error) {
	s, err := nome.TapeBackend().Open()
	return &outlineSession{s, o}, err
}

type outlineSession struct {
	nome.RasterSession
	o *outlineTape
}

func (s *outlineSession) Render(u nome.RasterUnit, dst []byte) error {
	s.o.renders++
	return s.RasterSession.Render(u, dst)
}

// rasterWords sums a backend's sentences: how many units each rasteriser drew
// and, for the fallbacks, what the backend lacked.
func rasterWords(notes []string) string {
	backend, builtin, reference := 0, 0, 0
	lacked := map[string]bool{}
	for _, n := range notes {
		if strings.HasSuffix(n, ": drawn by the raster backend") {
			backend++
		} else if i := strings.Index(n, "the raster backend lacks "); i >= 0 {
			builtin++
			lacked[n[i+len("the raster backend lacks "):]] = true
		} else if strings.HasSuffix(n, "the quality preset uses the reference") {
			reference++
		}
	}
	var ls []string
	for k := range lacked {
		ls = append(ls, k)
	}
	sort.Strings(ls)
	if reference > 0 {
		return fmt.Sprintf("backend=%d builtin=%d reference=%d:%s", backend, builtin, reference, strings.Join(ls, ","))
	}
	return fmt.Sprintf("backend=%d builtin=%d:%s", backend, builtin, strings.Join(ls, ","))
}

// pngPages splits a PNG stream at each signature.
func pngPages(b []byte) [][]byte {
	sig := []byte("\x89PNG\r\n\x1a\n")
	var out [][]byte
	for len(b) > 0 {
		next := bytes.Index(b[1:], sig)
		if next < 0 {
			out = append(out, b)
			break
		}
		out = append(out, b[:next+1])
		b = b[next+1:]
	}
	return out
}

func rasterScenario() string {
	m := nome.Medium{Inline: 7680, FirstRoom: 3840, NextRoom: 3840}
	var out []string
	word := func(err error) string {
		var e *nome.Error
		if errors.As(err, &e) {
			return string(e.Kind) + ":" + e.Name
		}
		return fmt.Sprintf("no-error(%v)", err)
	}
	png := func() *nome.Config { return nome.NewConfig().Setting("pdf-ua", "no").Setting("output-format", "png") }
	base := mustNome(nome.New(png()))
	want := mustNome(base.Render(rasterDoc, m))
	tape := mustNome(nome.New(png().RasterBackend(nome.TapeBackend())))
	if got, err := tape.Render(rasterDoc, m); err == nil && bytes.Equal(got, want) {
		out = append(out, "tape:same")
	} else {
		out = append(out, fmt.Sprintf("tape:differs(%v)", err))
	}
	twant := mustNome(base.Render(rasterText, m))
	outline := &outlineTape{}
	if got, err := mustNome(nome.New(png().RasterBackend(outline))).Render(rasterText, m); err == nil && bytes.Equal(got, twant) && outline.renders == 1 {
		out = append(out, "outline:same")
	} else {
		out = append(out, fmt.Sprintf("outline:differs(%v %d)", err, outline.renders))
	}
	fake := &fakeRaster{lacks: "gradient-linear"}
	got, err := mustNome(nome.New(png().RasterBackend(fake))).Render(rasterDoc, m)
	wp, gp := pngPages(want), pngPages(got)
	if err == nil && len(wp) == 2 && len(gp) == 2 && !bytes.Equal(wp[0], gp[0]) && bytes.Equal(wp[1], gp[1]) {
		out = append(out, "fake:page1-drawn,page2-builtin")
	} else {
		out = append(out, fmt.Sprintf("fake:wrong(%v %d %d)", err, len(wp), len(gp)))
	}
	out = append(out, rasterWords(fake.notes))
	out = append(out, fmt.Sprintf("sessions:%d/%d", fake.opened, fake.closed))
	// VT-101: at a reference preset the backend draws nothing.
	master := &fakeRaster{}
	if got, err := mustNome(nome.New(png().Setting("quality", "master").RasterBackend(master))).Render(rasterDoc, m); err == nil && bytes.Equal(got, want) && master.drawn == 0 {
		out = append(out, "master:"+rasterWords(master.notes))
	} else {
		out = append(out, fmt.Sprintf("master:wrong(%v %d)", err, master.drawn))
	}
	// VT-103: one image on four pages is defined once; VT-106: a serial
	// backend is never called twice at once, even from four workers.
	images := &fakeRaster{serial: true}
	if _, err := mustNome(nome.New(png().Threads(4).RasterBackend(images))).Render(rasterImages, m); err == nil {
		most := 0
		for _, n := range images.defined {
			if n > most {
				most = n
			}
		}
		out = append(out, fmt.Sprintf("defined:%d-at-most-%d serial:%d drawn:%d", len(images.defined), most, images.most, images.drawn))
	} else {
		out = append(out, fmt.Sprintf("images:wrong(%v)", err))
	}
	pdf := func() *nome.Config { return nome.NewConfig().Setting("pdf-ua", "no") }
	pwant := mustNome(mustNome(nome.New(pdf())).Render(rasterIsland, m))
	island := &fakeRaster{lacks: "filter-blur"}
	pgot, err := mustNome(nome.New(pdf().RasterBackend(island))).Render(rasterIsland, m)
	islandNotes := 0
	for _, n := range island.notes {
		if strings.HasPrefix(n, "filter island (") && strings.HasSuffix(n, ": drawn by the raster backend") {
			islandNotes++
		}
	}
	if err == nil && !bytes.Equal(pgot, pwant) && islandNotes == 1 && island.drawn == islandNotes && rasterWords(island.notes) == "backend=1 builtin=1:filter-blur" {
		out = append(out, "island:drawn")
	} else {
		out = append(out, fmt.Sprintf("island:wrong(%v %d %d)", err, islandNotes, island.drawn))
	}
	native := &fakeRaster{}
	ngot, err := mustNome(nome.New(pdf().RasterBackend(native))).Render(rasterIsland, m)
	if err == nil && !bytes.Equal(ngot, pgot) && native.drawn == 2 &&
		rasterWords(native.notes) == "backend=2 builtin=0:" {
		out = append(out, "primitive:drawn")
	} else {
		out = append(out, fmt.Sprintf("primitive:wrong(%v %d)", err, native.drawn))
	}
	_, err = mustNome(nome.New(png().RasterBackend(&fakeRaster{fail: "error"}))).Render(rasterDoc, m)
	out = append(out, word(err))
	_, err = mustNome(nome.New(png().RasterBackend(&fakeRaster{fail: "panic"}))).Render(rasterDoc, m)
	out = append(out, word(err))
	if again, err := base.Render(rasterDoc, m); err == nil && bytes.Equal(again, want) {
		out = append(out, "reused")
	} else {
		out = append(out, "not-reused")
	}
	return strings.Join(out, " ")
}
