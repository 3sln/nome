#!/bin/sh
# Run from the repo root on a private Go driver tree with main.go already copied.
# Markers print MiB maxima since the preceding mark for HeapObjects, last
# collection's live bytes and the heap goal. Use with one serial render.
set -eu
T=${1:?pass a scratch tree}
python3 docs/research/data/d1715/marks.py "$T"
sed -i '' '/^import (/a\
    "runtime/metrics"; "time"
 /^func main() {/a\
    defer monitor()()
' "$T/main.go"
cat >> "$T/main.go" <<'GO'
func monitor() func() {
	var mu sync.Mutex
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}, {Name: "/gc/heap/goal:bytes"}}
	var high, live, goal uint64
	phase := "start"
	sample := func() {
		metrics.Read(s)
		high = max(high, s[0].Value.Uint64())
		live = max(live, s[1].Value.Uint64())
		goal = max(goal, s[2].Value.Uint64())
	}
	port.MarkHook = func(p string) {
		mu.Lock()
		defer mu.Unlock()
		sample()
		fmt.Fprintf(os.Stderr, "phase %s %.1f %.1f %.1f\n", phase, float64(high)/1048576, float64(live)/1048576, float64(goal)/1048576)
		phase = p
		high = 0
		live = 0
		goal = 0
	}
	done := make(chan bool)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
				mu.Lock()
				sample()
				mu.Unlock()
			}
		}
	}()
	return func() { close(done); port.Mark("exit") }
}
GO
sed -i '' '/^func (e .* emitStage.*{/a\
    port.Mark("paint")
/answer := emitfile.EfEmitJob/i\
    port.Mark("file")
' "$T/nome/document.go"
sed -i '' '/if tablepaint.TpPaintInputs/i\
    port.Mark("table")
/for pg < pages {/i\
    port.Mark("pages")
' "$T/emitloop/emitloop.go"
