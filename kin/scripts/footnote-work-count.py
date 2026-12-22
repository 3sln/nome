#!/usr/bin/env python3
"""Count arena operations and loop iterations under fp-layout in the Go engine gate."""
from pathlib import Path
import re
import sys

work = Path(sys.argv[1])
port = work / "port" / "port.go"
source = port.read_text()
# Count bulk operations by their span. Use atomics for jobs that run through
# the projection's executor. No counters are compiled into shipping hosts.
for name, amount in {
    "CellsAt": "1",
    "CellsSet": "1",
    "CellsPush": "1",
    "CellsFill": "n",
    "CellsAppend": "n",
    "BlobU8": "1",
    "BlobU16": "2",
    "BlobI16": "2",
    "BytesAt": "1",
    "BytesPush": "1",
}.items():
    source, found = re.subn(
        rf"^(func {name}\([^\n]+\{{)", r"\1\n\tcountFootnoteWork(" + amount + ");",
        source, count=1, flags=re.MULTILINE,
    )
    if found != 1:
        raise SystemExit(f"FAIL D1780 cannot instrument {name}")
port.write_text(source + """
var footnoteWorkActive atomic.Bool
var footnoteWorkCount atomic.Uint64
var footnoteWorkCalls uint64
var footnoteWorkStopAt uint64

func countFootnoteWork(n int32) {
	if n > 0 && footnoteWorkActive.Load() {
		total := footnoteWorkCount.Add(uint64(n))
		if footnoteWorkStopAt > 0 && total >= footnoteWorkStopAt {
			fmt.Printf("  FAIL D1780 footnote-area work: at least twice the bound (%d operations)\\n", total)
			os.Exit(1)
		}
	}
}

func FootnoteWorkStep() { countFootnoteWork(1) }

func FootnoteWorkReset(stopAt uint64) {
	footnoteWorkStopAt = stopAt
	footnoteWorkCount.Store(0)
	footnoteWorkCalls = 0
}

func FootnoteWorkBegin() {
	footnoteWorkCalls++
	// The first layout also prepares the document's used-length fill.
	footnoteWorkActive.Store(footnoteWorkCalls > 1)
}

func FootnoteWorkEnd() { footnoteWorkActive.Store(false) }

func FootnoteWorkResult() (uint64, uint64) {
	return footnoteWorkCount.Load(), footnoteWorkCalls
}
""")
# Kin emits direct Go slice views in hot loops. Charge loop iterations too,
# so a pass that only reads through a view still adds to the work count.
generated = Path(__file__).resolve().parents[2] / "gen" / "go"
for module in generated.iterdir():
    target = work / module.name / f"{module.name}.go"
    if not target.is_file():
        continue
    source, found = re.subn(
        r"^(\s*for\b[^\n{]*\{)[ \t]*$",
        r"\1\n\tport.FootnoteWorkStep()",
        target.read_text(), flags=re.MULTILINE,
    )
    if found:
        if '"nome/port"' not in source:
            source = re.sub(r"^(package [^\n]+)", r'\1\n\nimport "nome/port"', source, count=1, flags=re.MULTILINE)
        target.write_text(source)

footpara = work / "footpara" / "footpara.go"
source, found = re.subn(
    r"^(func FpLayout\([^\n]+\{)",
    r"\1\n\tport.FootnoteWorkBegin()\n\tdefer port.FootnoteWorkEnd()",
    footpara.read_text(), count=1, flags=re.MULTILINE,
)
if found != 1:
    raise SystemExit("FAIL D1780 cannot instrument FpLayout")
footpara.write_text(source)

# D1795. Observe the actual arenas at the end of each fill, including the
# first footnote candidate (excluded from the steady-state work counter).
for module, function, arena, counter in [
    ("cascadeloop", "CwStyles", "style", "CascadePeak"),
    ("footpara", "fpAreaLengthsRange", "lens", "LengthPeak"),
    ("layoutfill", "LoLayoutFacts", "model", "ModelPeak"),
]:
    target = work / module / f"{module}.go"
    source, found = re.subn(
        rf"^(func {function}\([^\n]+\{{)",
        rf"\1\n\tdefer func() {{ if len({arena}.V) > {counter} {{ {counter} = len({arena}.V) }} }}()",
        target.read_text(), count=1, flags=re.MULTILINE,
    )
    if found != 1:
        raise SystemExit(f"FAIL D1795 cannot instrument {function}")
    target.write_text(source + f"\nvar {counter} int\n")

# Record what tg-build added to the layout model before any painter runs.
table = work / "tablegrid" / "tablegrid.go"
source, found = re.subn(
    r"^(func TgBuild\([^\n]+\{)",
    r"\1\n\tdefer func(start int) { if n := len(model.V)-start; n > Added { Added = n } }(len(model.V))",
    table.read_text(), count=1, flags=re.MULTILINE,
)
if found != 1:
    raise SystemExit("FAIL D1795 cannot instrument TgBuild")
table.write_text(source + "\nvar Added int\n")
