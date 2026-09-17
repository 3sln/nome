// The Go half of nome's host ports.
//
// @kin:link:ns: nome.port

package port

import (
	"fmt"
	"os"
	"strconv"
	"strings"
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

// @kin:link:form:entropy-u32: {:template "port.EntropyU32({0})" :import "nome/port" :arity 1}
func EntropyU32(i int32) int32 {
	var seed int64
	if v, ok := os.LookupEnv("NOME_FIXED_ENTROPY"); ok {
		seed, _ = strconv.ParseInt(v, 10, 64)
	} else {
		seed = int64(time.Now().Nanosecond())
	}
	return mix(seed, i)
}

// See the Rust half: the index is mixed BEFORE any shift.
func mix(seed int64, i int32) int32 {
	z := seed + int64(i)*-7046029254386353131
	z = (z ^ int64(uint64(z)>>30)) * -4658895280553007687
	z = (z ^ int64(uint64(z)>>27)) * -7723592293110705685
	return int32(uint64(z)>>31) & 0x7FFFFFFF
}

// @kin:link:form:limit-of: {:template "port.LimitOf({0})" :import "nome/port" :arity 1}
func LimitOf(kind int32) int32 {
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
func LimitBreach(kind int32, actual int32) int32 {
	name, _ := limitSpec(kind)
	panic(fmt.Sprintf(
		"the %s limit is %d and this document reached %d. Raise it with "+
			"NOME_LIMIT_%s, or find out why the document needs that much -- a "+
			"limit is a bound on nome, not a statement about the document.",
		strings.ToLower(strings.ReplaceAll(name, "_", " ")), LimitOf(kind), actual, name))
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
	}
	return "UNKNOWN", 0
}
