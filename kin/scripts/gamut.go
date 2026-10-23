package main

// Reference comparisons belong to this harness; the runtime remains integer kin.
import (
	"encoding/json"
	"fmt"
	"math"
	"nome/gamut"
	"nome/port"
	"os"
)

type sample struct {
	Space    int32
	Name     string
	Input    []int32
	Expected []float64
}

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var rows []sample
	if err = json.Unmarshal(raw, &rows); err != nil {
		panic(err)
	}
	if len(rows) != 1807 {
		panic("precision grid inventory changed")
	}
	worst := 0.0
	at := -1
	channel := -1
	byteError := 0
	out := port.NewCells()
	for i, row := range rows {
		if len(row.Input) != 3 || len(row.Expected) != 3 {
			panic("malformed precision row")
		}
		for _, v := range row.Expected {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
				panic("nonfinite or unbounded reference")
			}
		}
		gamut.GmSrgb(row.Space, row.Input[0], row.Input[1], row.Input[2], out)
		for j := 0; j < 3; j++ {
			q := port.CellsAt(out, int32(j))
			if q < 0 || q > 16777216 {
				panic("mapped component outside sRGB")
			}
			v := float64(q) / 16777216
			e := math.Abs(v - row.Expected[j])
			if e > worst {
				worst = e
				at = i
				channel = j
			}
			be := int(math.Abs(math.Floor(v*255+.5) - math.Floor(row.Expected[j]*255+.5)))
			if be > byteError {
				byteError = be
			}
		}
	}
	summary := map[string]interface{}{"samples": len(rows), "components": len(rows) * 3, "max_absolute_srgb_error": worst, "max_byte_error": byteError, "worst_sample": at, "worst_channel": channel, "source_quantization": "Q24", "reference": "independent CSSWG sample conversions and local-MINDE doubles"}
	if at >= 0 {
		summary["worst_input"] = rows[at]
	}
	b, _ := json.MarshalIndent(summary, "", "  ")
	fmt.Println(string(b))
	// Measured 0.00010059536 over the documented 1807-point, fifteen-space grid.
	if worst > .0002 || byteError > 1 {
		fmt.Println("FAIL gamut precision exceeds .0002 or one rounded byte")
		os.Exit(1)
	}
}
