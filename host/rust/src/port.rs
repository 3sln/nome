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

// -------------------------------------------------------------- the Resource
//
// SCHEME-DISPATCHED, per SPEC 5.3. Every URL in a document reaches here --
// `src`, `href`, `url()`, `@import`, `@font-face src` -- and what resolves it
// is chosen by scheme.
//
// THE PORT ORIGINATES THE ERROR, and for now it does so by UNWINDING -- a
// panic here, an exception in Java and C#, an error value in Go. That is not
// where this should end up: Go and Rust both want a returned failure, and
// `^:throws` already generates the propagation for a kin `defn`. What is
// missing is a way for a HOST-LINKED form to say it can fail, so kin hoists
// and checks a port call as it does a kin one. See ROADMAP P0.2e.
//
// An unregistered scheme is a NAMED failure and not an empty blob either way:
// a missing resource that reports nothing is the failure mode every document
// pipeline has and nobody wants.
//
// NO NETWORK SCHEME IS REGISTERED. Fetching by default makes a document a
// request forgery and makes rendering non-reproducible; an embedder that wants
// it says so.

// @kin:link:form:resource-get: {:template "crate::port::resource_get({0})" :arity 1}
pub fn resource_get(url: &str) -> Vec<u8> {
    if let Some(path) = url.strip_prefix("file:") {
        return std::fs::read(path)
            .unwrap_or_else(|e| panic!("file: {}: {}", path, e));
    }
    if let Some(body) = url.strip_prefix("test:") {
        return body.as_bytes().to_vec();
    }
    let scheme = url.split(':').next().unwrap_or("");
    panic!(
        "no resolver is registered for the `{}:` scheme in `{}` -- register one, \
         or correct the URL. A scheme nome does not know is an error rather than \
         an empty resource.",
        scheme, url
    )
}
