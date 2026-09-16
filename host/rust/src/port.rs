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

// ---------------------------------------------------------------- the Blob
//
// EVERY SFNT TABLE IS BIG-ENDIAN, and has been since 1991. So the readers
// name the order rather than taking the machine's: `u16` here always means
// "two bytes, most significant first", on every target, whatever the host
// CPU does.

// @kin:link:form:blob-len: {:template "crate::port::blob_len({0})" :arity 1}
pub fn blob_len(b: &[u8]) -> i32 {
    b.len() as i32
}

// @kin:link:form:blob-u8: {:template "crate::port::blob_u8({0}, {1})" :arity 2}
pub fn blob_u8(b: &[u8], i: i32) -> i32 {
    b[i as usize] as i32
}

// @kin:link:form:blob-u16: {:template "crate::port::blob_u16({0}, {1})" :arity 2}
pub fn blob_u16(b: &[u8], i: i32) -> i32 {
    let i = i as usize;
    ((b[i] as i32) << 8) | (b[i + 1] as i32)
}

// @kin:link:form:blob-i16: {:template "crate::port::blob_i16({0}, {1})" :arity 2}
//
// SIGNED, because a GPOS delta is. Sign-extending is the one place the
// readers differ from each other rather than from the machine.
pub fn blob_i16(b: &[u8], i: i32) -> i32 {
    (blob_u16(b, i) as i16) as i32
}

// ------------------------------------------------------------------ the Sink
//
// ONE FUNCTION, deliberately. The IR's format is the ORDER kin emits in, not
// anything decided here -- so all a host owes is a decimal and a separator,
// and four hosts cannot drift from each other about that.

// @kin:link:form:sink-i32: {:template "crate::port::sink_i32({0}, {1})" :arity 2}
pub fn sink_i32(s: &mut String, v: i32) {
    s.push_str(&v.to_string());
    s.push(' ');
}
