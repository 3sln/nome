// The Go arm of `bb tasks`. See `kin/scripts/tasks` and `tasks.rs`.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"nome/port"
)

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
	default:
		fmt.Println("?")
	}
}
