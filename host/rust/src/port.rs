// The Rust half of nome's host ports.
//
// @kin:link:ns: nome.port
//
// THE MARKER IS BESIDE THE FUNCTION IT DESCRIBES, which is the whole reason
// kin reads annotations rather than a table. A table saying "this kin name
// calls that function, spelled thus per target" sits far from the code and
// drifts silently -- an entry declaring the wrong arity is only exercised
// once some source happens to call it, which may be many commits later.

// @kin:link:form:utf8-len: {:template "crate::port::utf8_len({0})" :arity 1}
pub fn utf8_len(s: &str) -> i32 {
    s.len() as i32
}
