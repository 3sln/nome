// Decode Go's native single-[]byte crash corpus without reinterpreting escapes.
package main
import("os";"strings";"strconv")
func main(){b,e:=os.ReadFile(os.Args[1]);if e!=nil{panic(e)};lines:=strings.Split(strings.TrimSpace(string(b)),"\n");if len(lines)!=2||lines[0]!="go test fuzz v1"{panic("unexpected native corpus")};s:=strings.TrimPrefix(lines[1],"[]byte(");s=strings.TrimSuffix(s,")");raw,e:=strconv.Unquote(s);if e!=nil{panic(e)};os.Stdout.Write([]byte(raw))}
