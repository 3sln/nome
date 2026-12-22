package nome_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	pngenc "image/png"
	"nome/limits"
	"nome/nome"
	"nome/port"
	"nome/settings"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

var scopeMedium = nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}

const scopeSource = `<!doctype html><html lang=en><title>Contexts</title><style>@page{size:100px 80px;margin:0}body{margin:0}section+section{break-before:page}@-nome-pdf{hide-toolbar:true}#x{-nome-inset-inside:23px}</style><x-scope></x-scope><section id=x>one</section><section>two</section><section>three</section></html>`

func scopeConfig(up, ext, duplex string, bound int32) *nome.Config {
	return nome.NewConfig().Setting("n-up", up).Setting("extensions", ext).Setting("duplex", duplex).Setting("imposition", "cut").Setting("conformance", "none").Setting("pdf-ua", "no").Setting("font-sources", "bundled").Limit("nodes", bound)
}
func refusal(f func()) (message string) {
	defer func() {
		if r := recover(); r != nil {
			message = fmt.Sprint(r)
		}
	}()
	f()
	return
}
func TestConcurrentEngineExecutionContexts(t *testing.T) {
	var armed atomic.Bool
	arrived := make(chan int, 2)
	release := make(chan struct{})
	problems := make(chan string, 100)
	engines := make([]*nome.Engine, 2)
	for i := 0; i < 2; i++ {
		idx := i
		up, ext, duplex := "1", "off", "simplex"
		if i == 1 {
			up, ext, duplex = "4", "on", "flip-long-edge"
		}
		cfg := scopeConfig(up, ext, duplex, int32(20000+i*1000))
		cfg.Expander("x-scope", func(*nome.Context) nome.Answer {
			check := func() {
				if got := port.SettingOf(settings.SkUp()); got != []int32{1, 4}[idx] {
					problems <- fmt.Sprintf("engine%d n-up=%d", idx, got)
				}
				if got := port.LimitOf(limits.LkNodes()); got != int32(20000+idx*1000) {
					problems <- fmt.Sprintf("engine%d nodes=%d", idx, got)
				}
			}
			check()
			if armed.Load() {
				arrived <- idx
				<-release
				check()
			}
			return nome.Answer{Declined: true}
		})
		engines[i] = mustNome(nome.New(cfg))
		// Construction must freeze the map, not retain the mutable Config maps.
		cfg.Setting("n-up", "16").Setting("extensions", "off").Limit("nodes", 0)
	}
	expected := make([][32]byte, 2)
	for i, e := range engines {
		expected[i] = sha256.Sum256(mustNome(e.Render(scopeSource, scopeMedium)))
	}
	if expected[0] == expected[1] {
		t.Fatal("settings controls must move bytes")
	}
	armed.Store(true)
	var wg sync.WaitGroup
	for i, e := range engines {
		wg.Add(1)
		go func(i int, e *nome.Engine) {
			defer wg.Done()
			if why := refusal(func() {
				if got := sha256.Sum256(mustNome(e.Render(scopeSource, scopeMedium))); got != expected[i] {
					problems <- fmt.Sprintf("engine%d PDF differs", i)
				}
			}); why != "" {
				problems <- why
			}
		}(i, e)
	}
	<-arrived
	<-arrived
	// Both live executions stay in scope while another constructor installs
	// contradictory defaults. Global serialization would deadlock this barrier.
	denied := mustNome(nome.New(scopeConfig("2", "off", "flip-short-edge", 0)))
	want := refusal(func() { mustNome(denied.Render("<p>bound</p>", scopeMedium)) })
	if want == "" {
		t.Fatal("zero-node control must refuse")
	}
	close(release)
	wg.Wait()
	armed.Store(false)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			mustNome(nome.New(scopeConfig("16", "off", "simplex", 1)))
		}
	}()
	for round := 0; round < 4; round++ {
		for i, e := range engines {
			wg.Add(1)
			go func(i int, e *nome.Engine) {
				defer wg.Done()
				why := refusal(func() {
					if got := sha256.Sum256(mustNome(e.Render(scopeSource, scopeMedium))); got != expected[i] {
						problems <- fmt.Sprintf("round%d engine%d differs", round, i)
					}
				})
				if why != "" {
					problems <- why
				}
			}(i, e)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := refusal(func() { mustNome(denied.Render("<p>bound</p>", scopeMedium)) }); got != want {
				problems <- fmt.Sprintf("limit changed: %s", got)
			}
		}()
		wg.Wait()
	}
	close(problems)
	for why := range problems {
		t.Error(why)
	}
}
func TestNestedPanicAndStagedContextRestoration(t *testing.T) {
	inner := mustNome(nome.New(scopeConfig("4", "off", "flip-short-edge", 5000)))
	var outer *nome.Engine
	cfg := scopeConfig("2", "on", "flip-long-edge", 20000)
	cfg.Expander("x-scope", func(*nome.Context) nome.Answer {
		if port.SettingOf(settings.SkUp()) != 2 {
			panic("outer context absent")
		}
		mustNome(nome.New(scopeConfig("16", "off", "simplex", 1)))
		if !bytes.Contains(mustNome(inner.Render("<p>inner</p>", scopeMedium)), []byte("/Subtype /Form")) {
			panic("nested setting absent")
		}
		if port.SettingOf(settings.SkUp()) != 2 || port.LimitOf(limits.LkNodes()) != 20000 {
			panic("nested context not restored")
		}
		bad := mustNome(nome.New(scopeConfig("16", "off", "simplex", 20000).Expander("x-bad", func(*nome.Context) nome.Answer { panic("callback sentinel") })))
		if refusal(func() { mustNome(bad.Render("<x-bad></x-bad>", scopeMedium)) }) != "callback sentinel" {
			panic("panic was lost")
		}
		if port.SettingOf(settings.SkUp()) != 2 {
			panic("panic context not restored")
		}
		return nome.Answer{Declined: true}
	})
	outer = mustNome(nome.New(cfg))
	want := mustNome(outer.Render(scopeSource, scopeMedium))
	// Every stage may run on a different goroutine. An unrelated construction
	// between stages cannot choose its settings; Value uses the document context.
	var d *nome.Document
	done := make(chan struct{})
	go func() { d = mustNome(outer.Expand(scopeSource)); close(done) }()
	<-done
	mustNome(nome.New(scopeConfig("16", "off", "simplex", 0)))
	done = make(chan struct{})
	go func() { mustNome(d.Resolve(outer)); close(done) }()
	<-done
	var x int32
	for _, el := range d.Elements() {
		if d.Attr(el, "id") == "x" {
			x = el
		}
	}
	if got := d.Value(x, "-nome-inset-inside"); got != "23px" {
		t.Fatalf("document setting: %q", got)
	}
	var p *nome.Projection
	done = make(chan struct{})
	go func() { p = mustNome(outer.Project(d, scopeMedium)); close(done) }()
	<-done
	var got []byte
	done = make(chan struct{})
	go func() { got = mustNome(outer.Emit(p, d)); close(done) }()
	<-done
	if !bytes.Equal(got, want) {
		t.Fatal("staged context changed PDF")
	}
	// After an SDK panic, a later independent render can still enter normally.
	if why := refusal(func() { mustNome(inner.Render("<p>after</p>", scopeMedium)) }); why != "" {
		t.Fatal(why)
	}
}
func TestTaskContextsInheritAndRestore(t *testing.T) {
	old, had := os.LookupEnv("NOME_TASKS")
	defer func() {
		if had {
			os.Setenv("NOME_TASKS", old)
		} else {
			os.Unsetenv("NOME_TASKS")
		}
	}()
	for _, mode := range []string{"serial", "parallel"} {
		os.Setenv("NOME_TASKS", mode)
		context := port.NewExecutionContext(map[int32]int32{settings.SkUp(): 4}, map[int32]int32{limits.LkNodes(): 123})
		func() {
			leave := context.Enter()
			defer leave()
			mustNome(nome.New(scopeConfig("16", "off", "simplex", 1)))
			results := port.TaskRun(4, func(i int) any {
				if port.SettingOf(settings.SkUp()) != 4 || port.LimitOf(limits.LkNodes()) != 123 {
					return "worker context absent"
				}
				port.InstallSetting(settings.SkUp(), int32(i+20), true)
				port.InstallLimit(limits.LkNodes(), int32(i+10), true)
				return i
			})
			for i, v := range results {
				if v != i {
					t.Errorf("%s worker%d: %v", mode, i, v)
				}
			}
			if port.SettingOf(settings.SkUp()) != 4 || port.LimitOf(limits.LkNodes()) != 123 {
				t.Errorf("%s worker changed parent", mode)
			}
			why := refusal(func() { port.TaskRun(3, func(i int) any { panic(fmt.Sprintf("task%d", i)) }) })
			if why != "task0" {
				t.Errorf("%s first submission: %s", mode, why)
			}
			if port.SettingOf(settings.SkUp()) != 4 {
				t.Errorf("%s failed worker changed parent", mode)
			}
		}()
	}
}
func TestUnspecifiedInputsUseDefaultsAndEnvironment(t *testing.T) {
	t.Setenv("NOME_SETTING_IMPOSE_UP", "1")
	t.Setenv("NOME_LIMIT_NODES", "20000")
	mustNome(nome.New(scopeConfig("4", "on", "flip-long-edge", 0)))
	if got := nome.NewConfig().SettingOf(settings.SkUp()); got != 1 {
		t.Fatalf("config inherited n-up %d", got)
	}
	e := mustNome(nome.New(nil))
	pdf := mustNome(e.Render("<p>default context</p>", scopeMedium))
	if bytes.Contains(pdf, []byte("/Subtype /Form")) || bytes.Contains(pdf, []byte("/Duplex")) {
		t.Fatal("unspecified inputs inherited another engine")
	}
	// Config still wins over environment inside its execution scope.
	explicit := mustNome(nome.New(scopeConfig("2", "off", "simplex", 20000)))
	if !bytes.Contains(mustNome(explicit.Render("<p>configured context</p>", scopeMedium)), []byte("/Subtype /Form")) {
		t.Fatal("environment replaced configured n-up")
	}
}

// PP0 (D1472): THE THREAD COUNT NEVER CHANGES A BYTE, under the race
// detector, with many renders at once. A document with several PNGs sends
// its image decodes through the executor (the one job that ran on the task
// runner before PP0); every render, at every thread count, with the stock
// workers or an embedder's goroutine-per-unit pool, and concurrently with
// renders of other settings, must give its settings' serial bytes. The
// counting wrapper proves the units really reached a parallel executor.
func TestThreadCountNeverChangesBytes(t *testing.T) {
	var png bytes.Buffer
	pngs := ""
	for i := 0; i < 6; i++ {
		img := image.NewRGBA(image.Rect(0, 0, 3+i, 2+i))
		for p := range img.Pix {
			img.Pix[p] = uint8(37*i + p)
		}
		png.Reset()
		if err := pngenc.Encode(&png, img); err != nil {
			t.Fatal(err)
		}
		pngs += `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(png.Bytes()) + `">`
	}
	source := `<!doctype html><html lang=en><title>Threads</title><style>@page{size:200px 160px;margin:0}body{margin:0}img{width:20px}</style><p>` + pngs + `</p><p>two</p></html>`
	type arm struct {
		up      string
		threads int
	}
	var parallelRuns atomic.Int64
	counting := func(e nome.Executor) nome.Executor {
		return func(n int, job func(int)) {
			if n > 1 {
				parallelRuns.Add(1)
			}
			e(n, job)
		}
	}
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	build := func(a arm) *nome.Engine {
		cfg := scopeConfig(a.up, "off", "simplex", 20000)
		switch {
		case a.threads < 0:
			cfg.Executor(counting(goroutineEach))
		case a.threads > 1:
			cfg.Executor(counting(nome.Workers(a.threads)))
		}
		return mustNome(nome.New(cfg))
	}
	want := map[string][32]byte{}
	for _, up := range []string{"1", "2", "4"} {
		want[up] = sha256.Sum256(mustNome(build(arm{up, 0}).Render(source, scopeMedium)))
	}
	if want["1"] == want["2"] || want["2"] == want["4"] {
		t.Fatal("the n-up arms must differ, or the compare cannot see a crossed setting")
	}
	var wg sync.WaitGroup
	problems := make(chan string, 64)
	for r := 0; r < 24; r++ {
		a := arm{[]string{"1", "2", "4"}[r%3], []int{0, 2, 3, 8, -1}[r%5]}
		wg.Add(1)
		go func(r int, a arm) {
			defer wg.Done()
			e := build(a)
			for k := 0; k < 2; k++ {
				var got []byte
				if why := refusal(func() { got = mustNome(e.Render(source, scopeMedium)) }); why != "" {
					problems <- fmt.Sprintf("render %d (%+v): %s", r, a, why)
					return
				}
				if sha256.Sum256(got) != want[a.up] {
					problems <- fmt.Sprintf("render %d (%+v) changed bytes", r, a)
				}
			}
		}(r, a)
	}
	wg.Wait()
	close(problems)
	for why := range problems {
		t.Error(why)
	}
	if parallelRuns.Load() == 0 {
		t.Fatal("no render sent more than one unit to its executor; the document no longer reaches the task runner")
	}
}

// PP1 (D1479) and PP2 (D1480): the page-deflate and page-tape jobs give
// kin's own bytes. A 150-page document (two full 64-page windows and a
// remainder) rendered with no deflater and no tape builder registered -- kin
// builds each tape and deflates each page itself, one after another -- is the
// reference; the registered jobs, serially, on the stock workers and on a
// goroutine-a-unit pool, must print it exactly (and the race detector sees
// any write a job makes to the inputs it shares), and a window must reach the
// executor as more than one unit.
func TestPageJobsGiveKinsBytes(t *testing.T) {
	src := `<!doctype html><html lang=en><title>Pages</title><style>@page{size:200px 120px;margin:10px}body{margin:0}section{break-before:page}</style>`
	for i := 0; i < 150; i++ {
		src += fmt.Sprintf("<section>page %d %s</section>", i, strings.Repeat("words ", i%9))
	}
	src += `</html>`
	medium := nome.Medium{Inline: 12800, FirstRoom: 7680, NextRoom: 7680}
	saved, savedTape := port.Zlib, port.Tape
	port.Zlib, port.Tape = nil, nil
	want := sha256.Sum256(mustNome(mustNome(nome.New(scopeConfig("1", "off", "simplex", 20000))).Render(src, medium)))
	port.Zlib, port.Tape = saved, savedTape
	if saved == nil || savedTape == nil {
		t.Fatal("the engine layer registered no deflater or tape builder")
	}
	var units atomic.Int64
	counting := func(e nome.Executor) nome.Executor {
		return func(n int, job func(int)) {
			if n > 1 {
				units.Add(int64(n))
			}
			e(n, job)
		}
	}
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	for name, e := range map[string]nome.Executor{"serial": nil, "workers": counting(nome.Workers(8)), "goroutines": counting(goroutineEach)} {
		cfg := scopeConfig("1", "off", "simplex", 20000)
		if e != nil {
			cfg.Executor(e)
		}
		if got := sha256.Sum256(mustNome(mustNome(nome.New(cfg)).Render(src, medium))); got != want {
			t.Errorf("%s: the page jobs changed the PDF", name)
		}
	}
	if units.Load() < 64 {
		t.Fatalf("only %d units reached a parallel executor; a full window is 64", units.Load())
	}
}

// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// PP3 (D1481): every face's subset and streams are prepared as an independent
// job (`ep-font-job` through `FontEach`) and written serially in face order;
// any executor gives the bytes kin's own face-by-face loop gives, and the
// race detector sees the jobs share only what they read.
func TestFontJobsGiveKinsBytes(t *testing.T) {
	src := `<!doctype html><html lang=en><title>Faces</title><style>@page{size:300px 200px;margin:10px}body{margin:0}</style>` +
		`<p style="font-family:serif">Serif text, plain.</p><p style="font-family:serif;font-weight:bold">Serif bold.</p>` +
		`<p style="font-family:sans-serif">Sans text.</p><p style="font-family:sans-serif;font-style:italic">Sans italic.</p>` +
		`<p style="font-family:monospace">Mono text.</p><p style="font-family:monospace;font-weight:bold;font-style:italic">Mono bold italic.</p></html>`
	medium := nome.Medium{Inline: 19200, FirstRoom: 11520, NextRoom: 11520}
	saved := port.FontJob
	if saved == nil {
		t.Fatal("the engine layer registered no font job")
	}
	port.FontJob = nil
	want := sha256.Sum256(mustNome(mustNome(nome.New(scopeConfig("1", "off", "simplex", 20000))).Render(src, medium)))
	var jobs atomic.Int64
	port.FontJob = func(faces [][]byte, keeps, kspan, uni *port.Cells, flate, f int32, rec, out, tmp, st, head, prev, best, toks *port.Cells) int32 {
		r := saved(faces, keeps, kspan, uni, flate, f, rec, out, tmp, st, head, prev, best, toks)
		if len(rec.V) > 0 {
			jobs.Add(1)
		}
		return r
	}
	defer func() { port.FontJob = saved }()
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	for name, e := range map[string]nome.Executor{"serial": nil, "workers": nome.Workers(8), "goroutines": goroutineEach} {
		cfg := scopeConfig("1", "off", "simplex", 20000)
		if e != nil {
			cfg.Executor(e)
		}
		if got := sha256.Sum256(mustNome(mustNome(nome.New(cfg)).Render(src, medium))); got != want {
			t.Errorf("%s: the font jobs changed the PDF", name)
		}
	}
	if jobs.Load() < 3*4 {
		t.Fatalf("only %d face records were made by jobs; three renders of at least four faces want 12", jobs.Load())
	}
}

// PP3 (D1487): the background, border and radii rows of every run of
// `pf-row-boxes` boxes are made as an independent job (`pf-rows-job` through
// `RowsEach`) and joined in box order; any executor gives the bytes kin's own
// unit-by-unit loop gives, the body's background propagated to the canvas
// after the join, and the race detector sees the jobs share only what they
// read.
func TestRowJobsGiveKinsBytes(t *testing.T) {
	src := `<!doctype html><html lang=en><title>Rows</title><style>@page{size:600px 800px;margin:10px}body{margin:0;background:#fe9}` +
		`span{border:1px solid #c00;background:#eef;border-radius:3px}span:nth-child(3n){border-style:dashed;border-radius:0 6px}</style><body><p>`
	for i := 0; i < 1100; i++ {
		src += fmt.Sprintf("<span>w%d</span> ", i)
	}
	src += `</p></body></html>`
	medium := nome.Medium{Inline: 38400, FirstRoom: 49920, NextRoom: 49920}
	saved := port.RowsJob
	if saved == nil {
		t.Fatal("the engine layer registered no row job")
	}
	port.RowsJob = nil
	want := sha256.Sum256(mustNome(mustNome(nome.New(scopeConfig("1", "off", "simplex", 200000))).Render(src, medium)))
	var jobs atomic.Int64
	port.RowsJob = func(boxes, nodes *port.Cells, text []byte, rows, sizes, lens, dims *port.Cells, i int32, rec *port.Cells) int32 {
		jobs.Add(1)
		return saved(boxes, nodes, text, rows, sizes, lens, dims, i, rec)
	}
	defer func() { port.RowsJob = saved }()
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	for name, e := range map[string]nome.Executor{"serial": nil, "workers": nome.Workers(8), "goroutines": goroutineEach} {
		cfg := scopeConfig("1", "off", "simplex", 200000)
		if e != nil {
			cfg.Executor(e)
		}
		if got := sha256.Sum256(mustNome(mustNome(nome.New(cfg)).Render(src, medium))); got != want {
			t.Errorf("%s: the row jobs changed the PDF", name)
		}
	}
	if jobs.Load() < 3*2 {
		t.Fatalf("only %d row units ran; three renders of at least two units (over 2,048 boxes) want 6", jobs.Load())
	}
}

// PP4 (D1496): the text pass's leaf paragraphs are broken first as
// independent jobs (`tp-lift-job` through `TextEach`), `tp-unit-paras` at a
// time, and the walk adopts their records where it would have broken them;
// any executor gives the bytes of the walk that breaks every paragraph itself
// (no job registered), and the race detector sees each job write only its
// own paragraphs' rows of the arenas the jobs share. The documents mix what
// a job must not take (inline-blocks and their holders, floats beside the
// text, a line-clamp run, outside markers, math) with what it must (links,
// decorations, first lines, vertical text, painted inline boxes).
func TestTextJobsGiveKinsBytes(t *testing.T) {
	body := ""
	for i := 0; i < 220; i++ {
		switch i % 11 {
		case 0:
			body += fmt.Sprintf(`<div class=aside>Aside %d with a few words to wrap around.</div>`, i)
		case 3:
			body += fmt.Sprintf(`<p>Holder %d <span style="display:inline-block;width:70px">inner block text %d</span> after it.</p>`, i, i)
		case 5:
			body += fmt.Sprintf(`<ol><li>Item %d one</li><li>Item two %s</li></ol>`, i, strings.Repeat("more ", i%7))
		case 7:
			body += fmt.Sprintf(`<div class=clamp><p>Clamped %d %s</p><p>second %s</p></div>`, i, strings.Repeat("text ", 12), strings.Repeat("line ", 9))
		case 9:
			body += fmt.Sprintf(`<p class=v>縦書き %d テキスト</p><p><math><mi>x</mi><mo>+</mo><mn>%d</mn></math> and words</p>`, i, i)
		default:
			body += fmt.Sprintf(`<p>Paragraph %d: <a href="https://example.org/%d">a link</a>, <em>emphasis</em>, <span class=u>underlined words</span> %s.</p>`,
				i, i, strings.Repeat("filler words go here ", 1+i%5))
		}
	}
	style := `@page{size:300px 260px;margin:10px}body{margin:0;font-family:serif}p::first-line{font-weight:bold}` +
		`.aside{float:right;width:40%;margin:2px}.u{text-decoration:underline}` +
		`.clamp{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;overflow:hidden}` +
		`.v{writing-mode:vertical-rl;height:80px}`
	docs := map[string]string{
		"plain":   `<!doctype html><html lang=en><title>Text</title><style>` + style + `</style><body>` + body + `</body></html>`,
		"painted": `<!doctype html><html lang=en><title>Text</title><style>` + style + `em{background:#eef;border:1px solid #c00}</style><body>` + body + `</body></html>`,
	}
	medium := nome.Medium{Inline: 19200, FirstRoom: 16640, NextRoom: 16640}
	saved := port.TextJob
	if saved == nil {
		t.Fatal("the engine layer registered no paragraph job")
	}
	want := map[string][32]byte{}
	port.TextJob = nil
	for name, src := range docs {
		want[name] = sha256.Sum256(mustNome(mustNome(nome.New(scopeConfig("1", "off", "simplex", 200000))).Render(src, medium)))
	}
	var jobs atomic.Int64
	port.TextJob = func(boxes, kids, nodes, attrs, text *port.Cells, tb []byte, rows, sizes, lens *port.Cells, faces [][]byte,
		ff, fnm, ftx, cover, ranges, memo, facts, model, lns, texts, intr, bands, auto, widths, lmetrics,
		lastBase, up, bparents, ubidi, bface, seen, owidths, lifted *port.Cells, root, rmode, u int32,
		wmemo, wpd, wwc, out *port.Cells) int32 {
		jobs.Add(1)
		return saved(boxes, kids, nodes, attrs, text, tb, rows, sizes, lens, faces, ff, fnm, ftx, cover, ranges, memo,
			facts, model, lns, texts, intr, bands, auto, widths, lmetrics, lastBase, up, bparents, ubidi, bface,
			seen, owidths, lifted, root, rmode, u, wmemo, wpd, wwc, out)
	}
	defer func() { port.TextJob = saved }()
	serialLoop := func(n int, job func(int)) {
		for i := 0; i < n; i++ {
			job(i)
		}
	}
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	for name, src := range docs {
		for arm, e := range map[string]nome.Executor{"default": nil, "serial executor": serialLoop, "workers": nome.Workers(8), "goroutines": goroutineEach} {
			cfg := scopeConfig("1", "off", "simplex", 200000)
			if e != nil {
				cfg.Executor(e)
			}
			if got := sha256.Sum256(mustNome(mustNome(nome.New(cfg)).Render(src, medium))); got != want[name] {
				t.Errorf("%s, %s: the paragraph jobs changed the PDF", name, arm)
			}
		}
	}
	if jobs.Load() < 2*3*2 {
		t.Fatalf("only %d paragraph units ran; two documents on three executors of at least two units want 12", jobs.Load())
	}
}

// PP5 (D1501): the layout facts and box-model rows are made `lo-fact-boxes`
// boxes a job (`lo-facts-job` through `FactsEach`) and joined in box order;
// any executor gives the bytes of the loop that makes every box's rows itself
// (no job registered), and the race detector sees each job only read what the
// jobs share. The document crosses several 2,048-box units with what the rows
// read beside the box itself -- anonymous flex and grid items (the parent box's
// cells), named grid lines and areas (interned in box order, so made again by
// the join), floats, absolute boxes, tables, multicol, vertical text, an image
// -- in every unit.
func TestFactsJobsGiveKinsBytes(t *testing.T) {
	body := ""
	for i := 0; i < 380; i++ {
		switch i % 7 {
		case 0:
			body += fmt.Sprintf(`<div class=g><div class=a>head %d</div><div class=b>side</div><div style="grid-column: c%d / span 2">named %d</div></div>`, i, i%3, i)
		case 1:
			body += fmt.Sprintf(`<div class=f>loose text %d<span>item</span> more loose text</div>`, i)
		case 2:
			body += fmt.Sprintf(`<p><span class=fl>float %d</span>Paragraph with <em>words</em> and <b>more</b>.</p>`, i)
		case 3:
			body += fmt.Sprintf(`<table><tr><td>cell %d</td><td style="width:30%%">pct</td></tr></table>`, i)
		case 4:
			body += fmt.Sprintf(`<div class=mc><p>column text %d</p><h3 class=sp>spanner</h3><p>after</p></div>`, i)
		case 5:
			body += fmt.Sprintf(`<div class=rel><span class=abs>abs %d</span><p class=v>縦 %d</p></div>`, i, i)
		default:
			body += fmt.Sprintf(`<p style="margin: 1em 5%%; padding: 2px; min-height: 10%%">sized %d <img src="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==" width=10 height=5></p>`, i)
		}
	}
	style := `@page{size:400px 500px;margin:10px}body{margin:0}` +
		`.g{display:grid;grid-template-columns:[c0] 1fr [c1] 1fr [c2] 1fr [c3];grid-template-areas:"h h s"}.a{grid-area:h}.b{grid-row-start:1;grid-column-end:c3}` +
		`.f{display:flex;flex-wrap:wrap}.fl{float:left;width:50px}.mc{columns:2}.sp{column-span:all}` +
		`.rel{position:relative}.abs{position:absolute;right:0}.v{writing-mode:vertical-rl;height:60px}`
	src := `<!doctype html><html lang=en><title>Facts</title><style>` + style + `</style><body>` + body + `</body></html>`
	medium := nome.Medium{Inline: 25600, FirstRoom: 32000, NextRoom: 32000}
	saved := port.FactsJob
	if saved == nil {
		t.Fatal("the engine layer registered no layout-facts job")
	}
	port.FactsJob = nil
	want := sha256.Sum256(mustNome(mustNome(nome.New(scopeConfig("1", "off", "simplex", 200000))).Render(src, medium)))
	var jobs atomic.Int64
	port.FactsJob = func(boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present, parents *port.Cells, tb []byte, dims *port.Cells, i int32, rec *port.Cells) int32 {
		jobs.Add(1)
		return saved(boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present, parents, tb, dims, i, rec)
	}
	defer func() { port.FactsJob = saved }()
	serialLoop := func(n int, job func(int)) {
		for i := 0; i < n; i++ {
			job(i)
		}
	}
	goroutineEach := func(n int, job func(int)) {
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer wg.Done(); job(i) }(i)
		}
		wg.Wait()
	}
	for arm, e := range map[string]nome.Executor{"default": nil, "serial executor": serialLoop, "workers": nome.Workers(8), "goroutines": goroutineEach} {
		cfg := scopeConfig("1", "off", "simplex", 200000)
		if e != nil {
			cfg.Executor(e)
		}
		if got := sha256.Sum256(mustNome(mustNome(nome.New(cfg)).Render(src, medium))); got != want {
			t.Errorf("%s: the layout-facts jobs changed the PDF", arm)
		}
	}
	if jobs.Load() < 3*2 {
		t.Fatalf("only %d layout-facts units ran; three executors of at least two units (over 2,048 boxes) want 6", jobs.Load())
	}
}
