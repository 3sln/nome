package port

import (
	"runtime"
	"sync"
	"testing"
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
