package fuzz_test
import("testing";"os";"path/filepath";"time";"unicode/utf8";"nome/fuzzprobe";"nome/fuzzharness")
// One native target per probe kind. A run slower than the bound is a failure
// too: the watchdog panics on its own goroutine, which kills the worker, and
// the coordinator keeps the running input as a crasher -- an input that never
// returns would otherwise be dropped silently when -fuzztime ends.
func exercise(f *testing.F,kind int32) {
 root:=os.Getenv("NOME_FUZZ_SEEDS")
 files,err:=filepath.Glob(filepath.Join(root,"*.bin"));if err!=nil {f.Fatal(err)}
 for _,p:=range files {b,e:=os.ReadFile(p);if e!=nil {f.Fatal(e)};f.Add(b)}
 // Coverage instrumentation runs several times slower than replay.
 slow:=5*time.Second;if fuzzprobe.FzRenders(kind)==1 {slow=30*time.Second}
 f.Fuzz(func(t *testing.T,b []byte){
  if len(b)>int(fuzzprobe.FzMaxInput()) {return}
  if kind==19 && !utf8.Valid(b) {return}
  fuzzharness.SaveInput(kind,b)
  watchdog:=time.AfterFunc(slow,func(){panic("slow input: over "+slow.String())})
  fuzzharness.Run(kind,b);watchdog.Stop()
 })
}
func FuzzHTMLTokenizer(f *testing.F) {exercise(f,0)}
func FuzzHTMLTree(f *testing.F) {exercise(f,1)}
func FuzzCSSTokenizer(f *testing.F) {exercise(f,2)}
func FuzzCSSParser(f *testing.F) {exercise(f,3)}
func FuzzSFNT(f *testing.F) {exercise(f,4)}
func FuzzCFF(f *testing.F) {exercise(f,5)}
func FuzzGSUB(f *testing.F) {exercise(f,6)}
func FuzzGPOS(f *testing.F) {exercise(f,7)}
func FuzzWOFF(f *testing.F) {exercise(f,8)}
func FuzzWOFF2(f *testing.F) {exercise(f,9)}
func FuzzBrotli(f *testing.F) {exercise(f,10)}
func FuzzInflate(f *testing.F) {exercise(f,11)}
func FuzzPNG(f *testing.F) {exercise(f,12)}
func FuzzGIF(f *testing.F) {exercise(f,13)}
func FuzzWebP(f *testing.F) {exercise(f,14)}
func FuzzJPEG(f *testing.F) {exercise(f,15)}
func FuzzJP2(f *testing.F) {exercise(f,16)}
func FuzzSVG(f *testing.F) {exercise(f,17)}
func FuzzDataURL(f *testing.F) {exercise(f,18)}
func FuzzRender(f *testing.F) {exercise(f,19)}
func FuzzFontRender(f *testing.F) {exercise(f,20)}
