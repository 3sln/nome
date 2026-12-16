import sys
T = sys.argv[1]
p = T + '/footflow/footflow.go'
s = open(p).read()
call = 'flowpage.FgLayoutModel(raw, model, boxes, kids, facts, trackIntr, gridcols, tracks, tables, width, insets, side, root, pw, ph, dir, mainModel)'
s = s.replace(call, call + '\n\t\t\t\t\tflowpage.ProbeDiff(model, mainModel, port.CellsLen(boxes)/1)', 1)
open(p, 'w').write(s)
p = T + '/flowpage/flowpage.go'
s = open(p).read()
s += '''
func ProbeDiff(a *port.Cells, b *port.Cells, nb int32) {
	st := blocklayout.BmStride()
	la, lb := port.CellsLen(a), port.CellsLen(b)
	diff := 0
	fields := map[int32]int{}
	tail := 0
	for i := int32(0); i < la && i < lb; i++ {
		if port.CellsAt(a, i) != port.CellsAt(b, i) {
			diff++
			if i < blocklayout.BmCount(a)*st { fields[i%st]++ } else { tail++ }
		}
	}
	out := port.NewCells()
	kept := FgRawPacked(a, blocklayout.BmCount(a), out)
	println("PROBE lenA", la, "lenB", lb, "boxes", blocklayout.BmCount(a), "diff", diff, "tail", tail, "distinct", kept, "packed", port.CellsLen(out))
	for f, c := range fields { println("PROBE field", f, c) }
}
'''
open(p, 'w').write(s)
