// The Go half of nome's host ports.
//
// @kin:link:ns: nome.port

package port

import (
	"strconv"
	"strings"
)

// Sink IS ALIASED HERE so that the generated code's signatures need only the
// import a CALL already brings in.
//
// kin's `need!` is call-driven: a form asks for what it needs while
// rendering, and the target's `:emit` writes the header. A TYPE in a
// signature asks for nothing -- nothing renders it but `defn` -- so
// `*strings.Builder` in a parameter list gave `undefined: strings`. Naming
// the type in the package the calls already import sidesteps that, and
// costs one line.
type Sink = strings.Builder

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

// @kin:link:form:sink-i32: {:template "port.SinkI32({0}, {1})" :import "nome/port" :arity 2}
func SinkI32(s *strings.Builder, v int32) {
	s.WriteString(strconv.Itoa(int(v)))
	s.WriteByte(' ')
}
