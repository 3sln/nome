package port

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// D1444: a frame is found by the reading thread's identity. Many
// concurrent executions, each with its own values, read their own frame
// across yields, nested entries and task workers, while unscoped goroutines
// keep reading the process defaults; an identity that two live threads
// share, or that moves under a pinned thread, shows here as a wrong value.
func TestConcurrentFramesNeverShareAThread(t *testing.T) {
	const executions, reads = 24, 4000
	defaults := NewExecutionContext(map[int32]int32{9: -1}, map[int32]int32{2: -1})
	defaults.PublishDefaults()
	var wg sync.WaitGroup
	problems := make(chan string, 64)
	report := func(why string) {
		select {
		case problems <- why:
		default:
		}
	}
	for i := 0; i < executions; i++ {
		wg.Add(1)
		go func(i int32) {
			defer wg.Done()
			context := NewExecutionContext(map[int32]int32{9: i}, map[int32]int32{2: 1000 + i})
			leave := context.Enter()
			defer leave()
			for r := 0; r < reads; r++ {
				if SettingOf(9) != i || LimitOf(2) != 1000+i {
					report("an execution read another frame")
					return
				}
				if r%500 == 0 {
					nested := context.Enter()
					if SettingOf(9) != i {
						report("a nested entry lost its frame")
					}
					nested()
					got := TaskRun(3, func(int) any { return SettingOf(9) })
					for _, v := range got {
						if v != i {
							report("a task worker read another frame")
						}
					}
				}
				runtime.Gosched()
			}
		}(int32(i))
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := 0; r < reads; r++ {
				if SettingOf(9) != -1 || LimitOf(2) != -1 {
					report("an unscoped read saw an execution's frame")
					return
				}
				runtime.Gosched()
			}
		}()
	}
	wg.Wait()
	close(problems)
	for why := range problems {
		t.Error(why)
	}
	if got := executionFrameCount.Load(); got != 0 {
		t.Fatalf("retained %d active thread frames", got)
	}
}

// D1829: a frame is found by the goroutine's runtime identity, which the
// runtime reuses once a goroutine exits. Waves of short goroutines alternate
// between entering a frame (and leaving it, by return or panic) and reading
// unscoped; a recycled identity that kept a frame would show as an unscoped
// read of a scoped value, and a key shared by two live goroutines as a scoped
// read of another's.
func TestRecycledGoroutinesNeverInheritAFrame(t *testing.T) {
	NewExecutionContext(map[int32]int32{9: -1}, map[int32]int32{2: -1}).PublishDefaults()
	var bad atomic.Int64
	for wave := 0; wave < 200; wave++ {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int32) {
				defer wg.Done()
				if i%2 == 1 {
					defer func() { _ = recover() }()
					leave := NewExecutionContext(map[int32]int32{9: i}, map[int32]int32{2: 500 + i}).Enter()
					defer leave()
					runtime.Gosched()
					if SettingOf(9) != i || LimitOf(2) != 500+i {
						bad.Add(1)
					}
					if i%4 == 3 {
						panic("leave through a panic")
					}
					return
				}
				runtime.Gosched()
				if SettingOf(9) != -1 || LimitOf(2) != -1 {
					bad.Add(1)
				}
			}(int32(i))
		}
		wg.Wait()
	}
	if n := bad.Load(); n != 0 {
		t.Fatalf("%d reads saw the wrong frame", n)
	}
	if got := executionFrameCount.Load(); got != 0 {
		t.Fatalf("retained %d active frames", got)
	}
}

func TestExecutionFramesLeaveNoThreadState(t *testing.T) {
	inputs := map[int32]int32{7: 41}
	context := NewExecutionContext(inputs, nil)
	inputs[7] = 99
	for i := 0; i < 100; i++ {
		func() {
			defer func() {
				if recover() != "scope sentinel" {
					t.Error("panic changed")
				}
			}()
			leave := context.Enter()
			defer leave()
			if value, present := configuredInput(7, false); !present || value != 41 {
				t.Error("scope input absent")
			}
			nested := context.Enter()
			nested()
			panic("scope sentinel")
		}()
	}
	if got := executionFrameCount.Load(); got != 0 {
		t.Fatalf("retained %d active thread frames", got)
	}
	if m := executionFrames.Load(); m != nil {
		for key := range *m {
			t.Errorf("retained thread frame: %v", key)
		}
	}
}

// PP0 (D1472): the stock workers enter the caller's frame ONCE PER WORKER,
// not once a unit (H3), and every unit still sees the caller's inputs in a
// frame of its own: 64 units on 4 workers find at most 4 distinct frames
// (a per-unit `Enter` would make 64), read the caller's setting, and what a
// unit installs reaches neither a later unit nor the caller.
func TestWorkersEnterOncePerRun(t *testing.T) {
	context := NewExecutionContext(map[int32]int32{9: 5}, nil).WithExecutor(Workers(4))
	leave := context.Enter()
	defer leave()
	var mu sync.Mutex
	frames := map[*executionFrame]bool{}
	bad := 0
	ParallelFor(64, func(i int) {
		f := currentFrame()
		mu.Lock()
		frames[f] = true
		if SettingOf(9) != 5 {
			bad++
		}
		mu.Unlock()
		InstallSetting(9, int32(100+i), true)
	})
	if len(frames) > 4 {
		t.Errorf("64 units entered %d frames on 4 workers", len(frames))
	}
	if bad != 0 {
		t.Errorf("%d units saw another unit's install", bad)
	}
	if SettingOf(9) != 5 {
		t.Errorf("a unit's install reached the caller: %d", SettingOf(9))
	}
}

// PP0 (D1472): the executor contract -- every unit exactly once, all done
// before it returns, the lowest-index failure re-raised whatever the order --
// and a nested `ParallelFor` runs serially inside a unit.
func TestExecutorContract(t *testing.T) {
	refused := func(e Executor, n int, job func(int)) (why string) {
		leave := NewExecutionContext(nil, nil).WithExecutor(e).Enter()
		defer leave()
		defer func() {
			if r := recover(); r != nil {
				why = fmt.Sprint(r)
			}
		}()
		ParallelFor(n, job)
		return ""
	}
	nothing := func(int) {}
	skip := func(n int, job func(int)) {
		for i := 1; i < n; i++ {
			job(i)
		}
	}
	twice := func(n int, job func(int)) {
		for i := 0; i < n; i++ {
			job(i)
		}
		job(n - 1)
	}
	var stray sync.WaitGroup
	early := func(n int, job func(int)) {
		stray.Add(n)
		for i := 0; i < n; i++ {
			go func(i int) { defer stray.Done(); time.Sleep(50 * time.Millisecond); job(i) }(i)
		}
	}
	backwards := func(n int, job func(int)) {
		for i := n - 1; i >= 0; i-- {
			job(i)
		}
	}
	for name, e := range map[string]Executor{"skip": skip, "twice": twice, "early": early} {
		if why := refused(e, 3, nothing); !strings.HasPrefix(why, "executor-contract: unit ") {
			t.Errorf("%s executor: %q", name, why)
		}
	}
	stray.Wait()
	if why := refused(backwards, 5, func(i int) {
		if i%2 == 1 {
			panic(fmt.Sprint("unit", i))
		}
	}); why != "unit1" {
		t.Errorf("lowest failure: %q", why)
	}
	if why := refused(Workers(3), 9, func(i int) {
		if i >= 4 {
			panic(fmt.Sprint("unit", i))
		}
	}); why != "unit4" {
		t.Errorf("stock workers' lowest failure: %q", why)
	}
	// A unit's own ParallelFor runs serially: no executor is in its frame.
	var inner atomic.Int32
	if why := refused(Workers(3), 4, func(int) {
		if currentFrame().executor != nil {
			panic("a unit inherited the executor")
		}
		ParallelFor(3, func(int) { inner.Add(1) })
	}); why != "" || inner.Load() != 12 {
		t.Errorf("nested: %q, %d inner units", why, inner.Load())
	}
	if got := executionFrameCount.Load(); got != 0 {
		t.Fatalf("retained %d active thread frames", got)
	}
}
