// The Go half of nome's host ports.
//
// @kin:link:ns: nome.port

package port

import (
	"fmt"
	"os"
 "io"
 "path/filepath"
 "runtime"
 "sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// @kin:link:form:utf8-len: {:template "port.Utf8Len({0})" :import "nome/port" :arity 1}
//
// `:import` IS GO'S ALONE, and it is why the payload is opaque to kin. Rust
// reaches a sibling module by path, and Java and C# take a fully qualified
// name, so none of the three needs a header line -- Go does, and says so here
// rather than anywhere kin would have to understand it.
func Utf8Len(s string) int32 {
	return int32(len(s))
}

// @kin:link:form:blob-len: {:template "port.BlobLen({0})" :import "nome/port" :arity 1}
func BlobLen(b []byte) int32 {
	return int32(len(b))
}

// @kin:link:form:blob-u8: {:template "port.BlobU8({0}, {1})" :import "nome/port" :arity 2}
func BlobU8(b []byte, i int32) int32 {
	return int32(b[i])
}

// @kin:link:form:blob-u16: {:template "port.BlobU16({0}, {1})" :import "nome/port" :arity 2}
func BlobU16(b []byte, i int32) int32 {
	return int32(b[i])<<8 | int32(b[i+1])
}

// @kin:link:form:blob-i16: {:template "port.BlobI16({0}, {1})" :import "nome/port" :arity 2}
func BlobI16(b []byte, i int32) int32 {
	return int32(int16(BlobU16(b, i)))
}

// ------------------------------------------------------------- the Cells
//
// See the Rust half for why this exists and what the rule is.
type Cells struct {
	V []int32
}

func NewCells() *Cells {
	return &Cells{}
}

// @kin:link:form:cells-len: {:template "port.CellsLen({0})" :import "nome/port" :arity 1}
func CellsLen(c *Cells) int32 {
	return int32(len(c.V))
}

// @kin:link:form:cells-at: {:template "port.CellsAt({0}, {1})" :import "nome/port" :arity 2}
func CellsAt(c *Cells, i int32) int32 {
	return c.V[i]
}

// @kin:link:form:cells-set: {:template "port.CellsSet({0}, {1}, {2})" :import "nome/port" :arity 3}
func CellsSet(c *Cells, i int32, v int32) {
	c.V[i] = v
}

// @kin:link:form:cells-push: {:template "port.CellsPush({0}, {1})" :import "nome/port" :arity 2}
func CellsPush(c *Cells, v int32) int32 {
	c.V = append(c.V, v)
	return int32(len(c.V) - 1)
}

// @kin:link:form:cells-drop: {:template "port.CellsDrop({0}, {1})" :import "nome/port" :arity 2}
func CellsDrop(c *Cells, n int32) {
	c.V = c.V[:n]
}

// ------------------------------------------------------------- the Bytes
//
// HK.0's `Bytes` (`nome.lang`): an owned, growable byte run kin writes and
// reads, and views as a `Blob` (the slice itself, no copy).
type Bytes struct {
	V []byte
}

func NewBytes() *Bytes { return &Bytes{} }

func BytesLen(b *Bytes) int32 { return int32(len(b.V)) }

func BytesAt(b *Bytes, i int32) int32 { return int32(b.V[i]) }

func BytesPush(b *Bytes, v int32) int32 {
	b.V = append(b.V, byte(v))
	return int32(len(b.V) - 1)
}

func BytesDrop(b *Bytes, n int32) int32 {
	b.V = b.V[:n]
	return n
}

func BytesBlob(b *Bytes) []byte { return b.V }

// @kin:link:form:sink-i32: {:template "port.SinkI32({0}, {1})" :import "nome/port" :arity 2}
func SinkI32(s *strings.Builder, v int32) {
	s.WriteString(strconv.Itoa(int(v)))
	s.WriteByte(' ')
}

// @kin:link:form:resource-get: {:template "port.ResourceGet({0})" :import "nome/port" :arity 1 :throws true}
// RETURNS ITS FAILURE, which is Go's whole convention -- and which a
// host-linked form had no way to ask kin to generate until kin `8a4a0cb`.
// See the note in the Rust half.
func ResourceGet(url string) ([]byte, error) {
	if path, ok := strings.CutPrefix(url, "file:"); ok {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("file: %s: %v", path, err)
		}
		return b, nil
	}
	if body, ok := strings.CutPrefix(url, "test:"); ok {
		return []byte(body), nil
	}
	scheme, _, _ := strings.Cut(url, ":")
	return nil, fmt.Errorf(
		"no resolver is registered for the `%s:` scheme in `%s` -- register one, "+
			"or correct the URL. A scheme nome does not know is an error rather "+
			"than an empty resource.", scheme, url)
}

// @kin:link:form:clock-seconds: {:template "port.ClockSeconds()" :import "nome/port" :arity 0}
func ClockSeconds() int64 {
	if v, ok := os.LookupEnv("NOME_FIXED_TIME"); ok {
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return time.Now().Unix()
}

// EntropySeed is the ONE THING ONLY A HOST CAN ANSWER: an unpredictable
// number, or the fixed one a test asked for. The mixing that turns it into
// words is `nome.splitmix`, in kin, once -- it used to be twenty lines here
// and in three other languages, which is what D646 removed.
//
// @kin:link:form:entropy-seed: {:template "port.EntropySeed()" :import "nome/port" :arity 0}
func EntropySeed() int64 {
	if v, ok := os.LookupEnv("NOME_FIXED_ENTROPY"); ok {
		seed, _ := strconv.ParseInt(v, 10, 64)
		return seed
	}
	return int64(time.Now().Nanosecond())
}

// @kin:link:form:limit-of: {:template "port.LimitOf({0})" :import "nome/port" :arity 1}
func LimitOf(kind int32) int32 {
	if v, ok := installedLimits[kind]; ok {
		return v
	}
	name, def := limitSpec(kind)
	if v, ok := os.LookupEnv("NOME_LIMIT_" + name); ok {
		n, err := strconv.Atoi(v)
		if err == nil {
			return int32(n)
		}
	}
	return def
}

// @kin:link:form:limit-breach: {:template "port.LimitBreach({0}, {1})" :import "nome/port" :arity 2}
func LimitBreach(kind int32, actual int32) int32 { return LimitBreachAt(kind, actual, LimitOf(kind)) }

// @kin:link:form:limit-breach-at: {:template "port.LimitBreachAt({0}, {1}, {2})" :import "nome/port" :arity 3}
func LimitBreachAt(kind int32, actual int32, bound int32) int32 {
	name, _ := limitSpec(kind)
	panic(fmt.Sprintf(
		"the %s limit is %d and this document reached %d. Raise it with "+
			"NOME_LIMIT_%s, or find out why the document needs that much -- a "+
			"limit is a bound on nome, not a statement about the document.",
		strings.ToLower(strings.ReplaceAll(name, "_", " ")), bound, actual, name))
}

// A SETTING IS A CHOICE AND NOT A BOUND, which is why it is a second pair of
// forms and not a seventh limit. `nome.settings` says which settings exist and
// what values each one may have; this says what each is called and what it is
// when nobody said. The environment is the low-level poke, the way
// NOME_LIMIT_DEPTH is: an embedder says `PDF/A-2a` through its own API.
//
// @kin:link:form:setting-of: {:template "port.SettingOf({0})" :import "nome/port" :arity 1}
func SettingOf(kind int32) int32 {
	// WHAT A HOST INSTALLED, FIRST. SPEC 5.5: a setting is read through the port
	// by a call that takes only its own name, so a host cannot HAND one over --
	// it installs it where the port can see it. An embedder's config wins over
	// the environment because the environment is the POKE a gate uses from
	// outside and not the surface.
	if v, ok := installed[kind]; ok {
		return v
	}
	name, def := settingSpec(kind)
	if v, ok := os.LookupEnv("NOME_SETTING_" + name); ok {
		n, err := strconv.Atoi(v)
		if err == nil {
			return int32(n)
		}
	}
	return def
}

// ---------------------------------------------------------------- the Task port
//
// SPEC 6: STRUCTURED FORK/JOIN and not a dependency-graph scheduler. Submit work
// within a scope, join before the scope closes, and let the caller's own structure
// express dependencies.
//
// AND IT IS THE HOST'S AND NOT KIN'S. The core never spawns and holds no closures, so
// there is nothing for kin to submit; what kin does is make the independent units
// NAMEABLE. The host submits them.
//
// THREE RULES, AND THE THIRD IS THE ONE THIS SIGNATURE ENFORCES: results are merged
// IN SUBMISSION ORDER, not completion order. `TaskRun` answers a slice indexed by
// submission, so a caller cannot see completion order even if it wanted to -- which
// is what makes the output independent of scheduling.
//
// TasksParallel is which runner TaskRun uses. SERIAL IS THE DEFAULT AND STAYS THE
// DEFAULT until a benchmark on a real document says otherwise (SPEC 6).
func TasksParallel() bool {
	return os.Getenv("NOME_TASKS") == "parallel"
}

// TaskRun runs n independent units and answers their results IN SUBMISSION ORDER.
//
// A `WaitGroup` AND NOT A CHANNEL, which is rule 3 made structural: a channel would
// deliver in completion order and the merge would have to sort it back, and a merge
// that CAN see completion order is a merge that can be got wrong. Each task writes
// its own slot and nothing reads another's.
func TaskRun(n int, f func(int) any) []any {
	out := make([]any, n)
	if n == 0 {
		return out
	}
	// ONE UNIT IS NOT WORTH A GOROUTINE, and saying so here rather than at every
	// call site is the point of having one runner.
	if n == 1 || !TasksParallel() {
		for i := 0; i < n; i++ {
			out[i] = f(i)
		}
		return out
	}
	failures := make([]any, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			defer func() { failures[i] = recover() }()
			out[i] = f(i)
		}(i)
	}
	wg.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	return out
}

// installed is the settings a host has put in force -- see SettingOf.
//
// Go's existing process scope is shared by settings and limits. This supports
// one configuration in force per process; it does not provide thread isolation.
// Go has no supported goroutine-local storage API. An execution-context surface
// is needed before independent concurrent configurations can be promised.
var installed = map[int32]int32{}
var installedLimits = map[int32]int32{}

// InstallLimit uses the same installation scope as settings.
func InstallLimit(kind int32, value int32, ok bool) {
	if ok {
		installedLimits[kind] = value
	} else {
		delete(installedLimits, kind)
	}
}

// InstallSetting puts one in force, or clears it with ok=false.
func InstallSetting(kind int32, value int32, ok bool) {
	if ok {
		installed[kind] = value
	} else {
		delete(installed, kind)
	}
}

// AND THE ONE WAY A SETTING CAN FAIL IS A VALUE THAT IS NOT ONE OF ITS VALUES.
// Like a breach, this never returns: a host that passed 7 for a three-valued
// setting has a bug, and treating it as the default would hide the bug behind
// a document that looks finished.
//
// @kin:link:form:setting-refused: {:template "port.SettingRefused({0}, {1})" :import "nome/port" :arity 2}
func SettingRefused(kind int32, actual int32) int32 {
	name, _ := settingSpec(kind)
	panic(fmt.Sprintf(
		"%d is not a value of the %s setting. Set NOME_SETTING_%s to one of "+
			"its own values -- a setting nome does not recognise is an error "+
			"rather than a default, because the alternative is a document "+
			"that looks finished.",
		actual, strings.ToLower(strings.ReplaceAll(name, "_", " ")), name))
}

func settingSpec(kind int32) (string, int32) {
	switch kind {
	case 0:
		return "EXTENSIONS", 0
	case 1:
		return "PROFILE_PART", 0
	case 2:
		return "PROFILE_LEVEL", 0
	case 3:
		return "PROFILE_UA", 0
	case 4:
		return "IMPOSE_MODE", 0
	case 5:
		return "IMPOSE_UP", 1
	case 6:
		return "DUPLEX", 0
	case 7:
		return "FONT_SOURCES", 0
	}
	return "UNKNOWN", 0
}

func limitSpec(kind int32) (string, int32) {
	switch kind {
	case 0:
		return "ROUNDS", 8
	case 1:
		return "DEPTH", 64
	case 2:
		return "NODES", 1000000
	case 3:
		return "BYTES", 67108864
	case 4:
		return "PAGES", 100000
	case 5:
		return "RESOURCE", 33554432
	case 6:
		return "EXPANSIONS", 100000
	case 7:
		return "PIXELS", 67108864
	case 8:
		return "PIXELS_TOTAL", 268435456
	case 9:
		return "FETCHES", 1024
	case 10:
		return "TREE_DEPTH", 128
	case 11:
		return "IMPORT_DEPTH", 32
	case 12:
		return "STAGE_MS", 300000
	}
	return "UNKNOWN", 0
}

// Directory facts and bounded file I/O only; kin owns the index and font policy.
// @kin:link:form:font-scan: {:template "port.FontScan({0}, {1})" :import "nome/port" :arity 2}
func FontScan(paths, stamp *Bytes) int32 {
 roots:=[]string{}
 if v,ok:=os.LookupEnv("NOME_FONT_PATH");ok { if v!="" {roots=filepath.SplitList(v)} } else {
  home,_:=os.UserHomeDir()
  switch runtime.GOOS {
  case "darwin": roots=[]string{"/System/Library/Fonts","/Library/Fonts",filepath.Join(home,"Library/Fonts")}
  case "windows": roots=[]string{filepath.Join(os.Getenv("WINDIR"),"Fonts"),filepath.Join(os.Getenv("LOCALAPPDATA"),"Microsoft/Windows/Fonts")}
  default: roots=[]string{"/usr/share/fonts","/usr/local/share/fonts",filepath.Join(home,".local/share/fonts"),filepath.Join(home,".fonts")}
  }
 }
 facts,files:=[]string{},[]string{}
 for _,root:=range roots {
  facts=append(facts,root+"\x00")
  filepath.WalkDir(root,func(path string,e os.DirEntry,err error)error {
   if err!=nil {return nil};info,err:=os.Stat(path);if err!=nil{return nil}
   facts=append(facts,path+"\x00"+strconv.FormatInt(info.ModTime().UnixNano(),10)+":"+strconv.FormatInt(info.Size(),10)+"\x00")
   if !info.IsDir(){files=append(files,path)};return nil
  })
 }
 sort.Strings(facts);sort.Strings(files)
 for _,f:=range facts {stamp.V=append(stamp.V,[]byte(f)...)}
 for _,f:=range files {paths.V=append(paths.V,[]byte(f)...);paths.V=append(paths.V,0)}
 return int32(len(files))
}
// @kin:link:form:font-read: {:template "port.FontRead({0}, {1}, {2})" :import "nome/port" :arity 3}
func FontRead(path []byte, most int32, out *Bytes) int32 {
 f,err:=os.Open(string(path));if err!=nil{return 0};defer f.Close()
 b,err:=io.ReadAll(io.LimitReader(f,int64(most)+1));if err!=nil||len(b)>int(most){return 0}
 out.V=append(out.V,b...);return 1
}
