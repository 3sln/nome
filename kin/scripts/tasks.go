// The Go arm of `bb tasks`. See `kin/scripts/tasks` and `tasks.rs`.
package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"nome/port"
)

// contract runs four units through `exec` and answers its refusal up to the
// explanation.
func contract(exec port.Executor) string {
	leave := port.NewExecutionContext(nil, nil).WithExecutor(exec).Enter()
	defer leave()
	why := refused(func() {
		port.TaskRun(4, func(i int) any {
			if i == 3 {
				time.Sleep(200 * time.Millisecond)
			}
			return i
		})
	})
	if k := strings.Index(why, ";"); k >= 0 {
		why = why[:k]
	}
	return why
}

func refused(f func()) (msg string) {
	defer func() {
		if v := recover(); v != nil {
			msg = fmt.Sprint(v)
		}
	}()
	f()
	return "no refusal"
}

func main() {
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch arg {
	case "which":
		if port.TasksParallel() {
			fmt.Println("parallel")
		} else {
			fmt.Println("serial")
		}
	// RULE 3, ASKED WITH A RUNNER BUILT TO BREAK IT -- see the Rust arm's note.
	case "order":
		got := port.TaskRun(8, func(i int) any {
			time.Sleep(time.Duration((8-i)*12) * time.Millisecond)
			return i
		})
		parts := make([]string, len(got))
		for i, x := range got {
			parts[i] = fmt.Sprint(x)
		}
		fmt.Println(strings.Join(parts, ","))
	case "values":
		got := port.TaskRun(6, func(i int) any { return i*i + 1 })
		parts := make([]string, len(got))
		for i, x := range got {
			parts[i] = fmt.Sprint(x)
		}
		fmt.Println(strings.Join(parts, ","))
	case "context":
		port.InstallLimit(7, 777, true)
		port.InstallSetting(1, 3, true)
		got := port.TaskRun(6, func(int) any { return port.LimitOf(7) + port.SettingOf(1) })
		parts := make([]string, len(got))
		for i, v := range got {
			parts[i] = fmt.Sprint(v)
		}
		fmt.Printf("%s|%d|%d\n", strings.Join(parts, ","), port.LimitOf(7), port.SettingOf(1))
	case "failure":
		msg := func() (msg string) {
			defer func() {
				if v := recover(); v != nil {
					msg = fmt.Sprint(v)
				}
			}()
			port.TaskRun(2, func(i int) any {
				if i == 0 {
					time.Sleep(20 * time.Millisecond)
				}
				return port.LimitBreachAt(7+int32(i), 1, 0)
			})
			return "no breach"
		}()
		fmt.Println(msg)
	case "empty":
		fmt.Println(len(port.TaskRun(0, func(int) any { return 0 })))
	// THE EXECUTOR'S CONTRACT (PP0, D1472), asked with executors built to
	// break it: one skips the last unit, one runs the first twice, one
	// returns before its last unit has finished. Each must be refused.
	case "skip", "twice", "early":
		var exec port.Executor
		switch arg {
		case "skip":
			exec = func(n int, job func(int)) {
				for i := 0; i < n-1; i++ {
					job(i)
				}
			}
		case "twice":
			exec = func(n int, job func(int)) {
				job(0)
				for i := 0; i < n; i++ {
					job(i)
				}
			}
		default:
			exec = func(n int, job func(int)) {
				for i := 0; i < n-1; i++ {
					job(i)
				}
				go job(n - 1)
			}
		}
		fmt.Println(contract(exec))
	// THE LOWEST-INDEX FAILURE, from an executor that runs the units BACKWARDS:
	// unit 3 fails first in time, and unit 1's is the one the serial loop
	// would have met.
	case "lowest":
		leave := port.NewExecutionContext(nil, nil).WithExecutor(func(n int, job func(int)) {
			for i := n - 1; i >= 0; i-- {
				job(i)
			}
		}).Enter()
		defer leave()
		fmt.Println(refused(func() {
			port.TaskRun(4, func(i int) any {
				if i%2 == 1 {
					panic(fmt.Sprintf("unit%d", i))
				}
				return i
			})
		}))
	// THE STOCK WORKERS ARE BOUNDED: eight sleeping units on three workers
	// run on at most three threads, and still merge in submission order.
	case "stock":
		leave := port.NewExecutionContext(map[int32]int32{1: 3}, nil).WithExecutor(port.Workers(3)).Enter()
		defer leave()
		var mu sync.Mutex
		var live, most int
		got := port.TaskRun(8, func(i int) any {
			mu.Lock()
			live++
			if live > most {
				most = live
			}
			mu.Unlock()
			time.Sleep(time.Duration((8-i)*6) * time.Millisecond)
			mu.Lock()
			live--
			mu.Unlock()
			return fmt.Sprint(i, ":", port.SettingOf(1))
		})
		parts := make([]string, len(got))
		for i, x := range got {
			parts[i] = fmt.Sprint(x)
		}
		bound := "bounded"
		if most > 3 {
			bound = fmt.Sprintf("%d at once", most)
		}
		fmt.Printf("%s|%s\n", strings.Join(parts, ","), bound)
	default:
		fmt.Println("?")
	}
}
