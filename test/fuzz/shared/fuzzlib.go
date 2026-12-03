// Shared I/O adapter for native Go fuzzing and four-host replay.
package fuzzharness

import (
 "fmt"
 "os"
 "strings"
 "nome/fuzzprobe"
 "nome/limits"
 nomeapi "nome/nome"
 "nome/port"
)

func limitName(kind int32) string {
 c:=port.NewBytes();limits.LkName(kind,c)
 var b strings.Builder;for _,v:=range c.V {b.WriteRune(rune(v))};return b.String()
}
func NamedLimit(s string) bool {
 for k:=int32(0);k<limits.LkCount();k++ {
  name:=limitName(k)
  if strings.HasPrefix(s,"the "+strings.ReplaceAll(name,"-"," ")+" limit is ") && strings.Contains(s,". Raise it with NOME_LIMIT_") {return true}
 };return false
}
func Run(kind int32, raw []byte) (answer string) {
 grants:=map[int32]int32{}
 for k:=int32(0);k<limits.LkCount();k++ {grants[k]=fuzzprobe.FzLimit(k)}
 leave:=port.NewExecutionContext(nil,grants).Enter();defer leave()
 defer func(){if p:=recover();p!=nil {if s:=fmt.Sprint(p);NamedLimit(s) {answer="LIMIT "+s;return};panic(p)}}()
 if fuzzprobe.FzRenders(kind)==1 {
  doc:=port.NewBytes();fuzzprobe.FzDocument(kind,raw,doc)
  cfg:=nomeapi.NewConfig()
  for k:=int32(0);k<limits.LkCount();k++ {cfg.Limit(limitName(k),fuzzprobe.FzLimit(k))}
  eng:=mustNome(nomeapi.New(cfg))
  pdf:=mustNome(eng.Render(string(doc.V),nomeapi.Medium{Inline:15360,FirstRoom:15360,NextRoom:15360}))
  var b strings.Builder;fmt.Fprintf(&b,"PDF %d",len(pdf));for _,v:=range pdf {fmt.Fprintf(&b," %d",v)};return b.String()
 }
 return fmt.Sprint(fuzzprobe.FzProbe(kind,raw))
}
func SaveInput(kind int32, raw []byte) {
 // Best effort, written in place: the last input before a hang is the one a
 // failure without a testdata entry is attributed to. A rename here raced the
 // fuzzing engine's own process handling and failed spuriously (D1202).
 if root:=os.Getenv("NOME_FUZZ_LAST");root!="" {
  _=os.WriteFile(fmt.Sprintf("%s/%d.bin",root,kind),raw,0600)
 }
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
