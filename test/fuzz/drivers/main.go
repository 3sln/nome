package main
import("fmt";"os";"strconv";"nome/fuzzharness")
func main(){kind,e:=strconv.Atoi(os.Args[1]);if e!=nil{panic(e)};b,e:=os.ReadFile(os.Args[2]);if e!=nil{panic(e)};fmt.Print(fuzzharness.Run(int32(kind),b))}
