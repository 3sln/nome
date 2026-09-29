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
	case "empty":
		fmt.Println(len(port.TaskRun(0, func(int) any { return 0 })))
	default:
		fmt.Println("?")
	}
}
