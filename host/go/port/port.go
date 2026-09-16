// The Go half of nome's host ports.
//
// @kin:link:ns: nome.port

package port

// @kin:link:form:utf8-len: {:template "port.Utf8Len({0})" :import "nome/port" :arity 1}
//
// `:import` IS GO'S ALONE, and it is why the payload is opaque to kin. Rust
// reaches a sibling module by path, and Java and C# take a fully qualified
// name, so none of the three needs a header line -- Go does, and says so here
// rather than anywhere kin would have to understand it.
func Utf8Len(s string) int32 {
	return int32(len(s))
}
