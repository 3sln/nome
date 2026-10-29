package nome_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"nome/limits"
	"nome/nome"
	"nome/port"
	"nome/settings"
	"os"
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
		engines[i] = nome.New(cfg)
		// Construction must freeze the map, not retain the mutable Config maps.
		cfg.Setting("n-up", "16").Setting("extensions", "off").Limit("nodes", 0)
	}
	expected := make([][32]byte, 2)
	for i, e := range engines {
		expected[i] = sha256.Sum256(e.Render(scopeSource, scopeMedium))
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
				if got := sha256.Sum256(e.Render(scopeSource, scopeMedium)); got != expected[i] {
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
	denied := nome.New(scopeConfig("2", "off", "flip-short-edge", 0))
	want := refusal(func() { denied.Render("<p>bound</p>", scopeMedium) })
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
			nome.New(scopeConfig("16", "off", "simplex", 1))
		}
	}()
	for round := 0; round < 4; round++ {
		for i, e := range engines {
			wg.Add(1)
			go func(i int, e *nome.Engine) {
				defer wg.Done()
				why := refusal(func() {
					if got := sha256.Sum256(e.Render(scopeSource, scopeMedium)); got != expected[i] {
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
			if got := refusal(func() { denied.Render("<p>bound</p>", scopeMedium) }); got != want {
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
	inner := nome.New(scopeConfig("4", "off", "flip-short-edge", 5000))
	var outer *nome.Engine
	cfg := scopeConfig("2", "on", "flip-long-edge", 20000)
	cfg.Expander("x-scope", func(*nome.Context) nome.Answer {
		if port.SettingOf(settings.SkUp()) != 2 {
			panic("outer context absent")
		}
		nome.New(scopeConfig("16", "off", "simplex", 1))
		if !bytes.Contains(inner.Render("<p>inner</p>", scopeMedium), []byte("/Subtype /Form")) {
			panic("nested setting absent")
		}
		if port.SettingOf(settings.SkUp()) != 2 || port.LimitOf(limits.LkNodes()) != 20000 {
			panic("nested context not restored")
		}
		bad := nome.New(scopeConfig("16", "off", "simplex", 20000).Expander("x-bad", func(*nome.Context) nome.Answer { panic("callback sentinel") }))
		if refusal(func() { bad.Render("<x-bad></x-bad>", scopeMedium) }) != "callback sentinel" {
			panic("panic was lost")
		}
		if port.SettingOf(settings.SkUp()) != 2 {
			panic("panic context not restored")
		}
		return nome.Answer{Declined: true}
	})
	outer = nome.New(cfg)
	want := outer.Render(scopeSource, scopeMedium)
	// Every stage may run on a different goroutine. An unrelated construction
	// between stages cannot choose its settings; Value uses the document context.
	var d *nome.Document
	done := make(chan struct{})
	go func() { d = outer.Expand(scopeSource); close(done) }()
	<-done
	nome.New(scopeConfig("16", "off", "simplex", 0))
	done = make(chan struct{})
	go func() { d.Resolve(outer); close(done) }()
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
	go func() { p = outer.Project(d, scopeMedium); close(done) }()
	<-done
	var got []byte
	done = make(chan struct{})
	go func() { got = outer.Emit(p, d); close(done) }()
	<-done
	if !bytes.Equal(got, want) {
		t.Fatal("staged context changed PDF")
	}
	// After an SDK panic, a later independent render can still enter normally.
	if why := refusal(func() { inner.Render("<p>after</p>", scopeMedium) }); why != "" {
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
			nome.New(scopeConfig("16", "off", "simplex", 1))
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
	nome.New(scopeConfig("4", "on", "flip-long-edge", 0))
	if got := nome.NewConfig().SettingOf(settings.SkUp()); got != 1 {
		t.Fatalf("config inherited n-up %d", got)
	}
	e := nome.New(nil)
	pdf := e.Render("<p>default context</p>", scopeMedium)
	if bytes.Contains(pdf, []byte("/Subtype /Form")) || bytes.Contains(pdf, []byte("/Duplex")) {
		t.Fatal("unspecified inputs inherited another engine")
	}
	// Config still wins over environment inside its execution scope.
	explicit := nome.New(scopeConfig("2", "off", "simplex", 20000))
	if !bytes.Contains(explicit.Render("<p>configured context</p>", scopeMedium), []byte("/Subtype /Form")) {
		t.Fatal("environment replaced configured n-up")
	}
}
