//! JSON (RFC 8259), read and written: `--generator`'s JSON lines and
//! `exec:[...]` argv, and `--expander`'s protocol (D2062). No crate: the CLI
//! depends on nome alone. A number is kept as written.

#[derive(Debug, Clone, PartialEq)]
pub enum Json { Null, Bool(bool), Num(String), Str(String), Arr(Vec<Json>), Obj(Vec<(String, Json)>) }

impl Json {
    pub fn parse(s: &str) -> Result<Json, String> {
        let b = s.as_bytes();
        let mut i = 0;
        let v = json_value(b, &mut i)?;
        skip_ws(b, &mut i);
        if i != b.len() { return Err(format!("text after the value at byte {i}")); }
        Ok(v)
    }

    /// A value as a cell's text: a string as itself, a number as written,
    /// `true`/`false`, null as nothing, an array or object as compact JSON.
    pub fn cell(&self) -> String {
        match self {
            Json::Null => String::new(),
            Json::Str(s) => s.clone(),
            _ => { let mut o = String::new(); self.write(&mut o); o }
        }
    }

    /// `s` as a JSON string.
    pub fn quote(s: &str) -> String { let mut o = String::new(); Json::Str(s.to_string()).write(&mut o); o }

    pub fn write(&self, o: &mut String) {
        match self {
            Json::Null => o.push_str("null"),
            Json::Bool(b) => o.push_str(if *b { "true" } else { "false" }),
            Json::Num(n) => o.push_str(n),
            Json::Str(s) => {
                o.push('"');
                for c in s.chars() {
                    match c {
                        '"' => o.push_str("\\\""),
                        '\\' => o.push_str("\\\\"),
                        '\n' => o.push_str("\\n"),
                        '\r' => o.push_str("\\r"),
                        '\t' => o.push_str("\\t"),
                        c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
                        c => o.push(c),
                    }
                }
                o.push('"');
            }
            Json::Arr(v) => {
                o.push('[');
                for (k, x) in v.iter().enumerate() { if k > 0 { o.push(','); } x.write(o); }
                o.push(']');
            }
            Json::Obj(v) => {
                o.push('{');
                for (k, (n, x)) in v.iter().enumerate() {
                    if k > 0 { o.push(','); }
                    Json::Str(n.clone()).write(o);
                    o.push(':');
                    x.write(o);
                }
                o.push('}');
            }
        }
    }
}

fn skip_ws(b: &[u8], i: &mut usize) { while *i < b.len() && matches!(b[*i], b' ' | b'\t' | b'\n' | b'\r') { *i += 1; } }

fn json_value(b: &[u8], i: &mut usize) -> Result<Json, String> {
    skip_ws(b, i);
    let Some(&c) = b.get(*i) else { return Err("a value was expected".to_string()) };
    let lit = |i: &mut usize, w: &str, v: Json| -> Result<Json, String> {
        if b[*i..].starts_with(w.as_bytes()) { *i += w.len(); Ok(v) } else { Err(format!("an unknown word at byte {}", *i)) }
    };
    match c {
        b'n' => lit(i, "null", Json::Null),
        b't' => lit(i, "true", Json::Bool(true)),
        b'f' => lit(i, "false", Json::Bool(false)),
        b'"' => json_string(b, i).map(Json::Str),
        b'[' => {
            *i += 1;
            let mut v = Vec::new();
            skip_ws(b, i);
            if b.get(*i) == Some(&b']') { *i += 1; return Ok(Json::Arr(v)); }
            loop {
                v.push(json_value(b, i)?);
                skip_ws(b, i);
                match b.get(*i) {
                    Some(b',') => *i += 1,
                    Some(b']') => { *i += 1; return Ok(Json::Arr(v)); }
                    _ => return Err(format!("`,` or `]` expected at byte {}", *i)),
                }
            }
        }
        b'{' => {
            *i += 1;
            let mut v = Vec::new();
            skip_ws(b, i);
            if b.get(*i) == Some(&b'}') { *i += 1; return Ok(Json::Obj(v)); }
            loop {
                skip_ws(b, i);
                if b.get(*i) != Some(&b'"') { return Err(format!("a member name expected at byte {}", *i)); }
                let k = json_string(b, i)?;
                skip_ws(b, i);
                if b.get(*i) != Some(&b':') { return Err(format!("`:` expected at byte {}", *i)); }
                *i += 1;
                v.push((k, json_value(b, i)?));
                skip_ws(b, i);
                match b.get(*i) {
                    Some(b',') => *i += 1,
                    Some(b'}') => { *i += 1; return Ok(Json::Obj(v)); }
                    _ => return Err(format!("`,` or `}}` expected at byte {}", *i)),
                }
            }
        }
        b'-' | b'0'..=b'9' => {
            let s = *i;
            if b[*i] == b'-' { *i += 1; }
            let digits = |i: &mut usize| { let s = *i; while *i < b.len() && b[*i].is_ascii_digit() { *i += 1; } *i > s };
            if !digits(i) { return Err(format!("a number expected at byte {s}")); }
            if b.get(*i) == Some(&b'.') { *i += 1; if !digits(i) { return Err(format!("a fraction expected at byte {}", *i)); } }
            if matches!(b.get(*i), Some(b'e') | Some(b'E')) {
                *i += 1;
                if matches!(b.get(*i), Some(b'+') | Some(b'-')) { *i += 1; }
                if !digits(i) { return Err(format!("an exponent expected at byte {}", *i)); }
            }
            Ok(Json::Num(String::from_utf8_lossy(&b[s..*i]).into_owned()))
        }
        _ => Err(format!("a value expected at byte {}", *i)),
    }
}

fn json_string(b: &[u8], i: &mut usize) -> Result<String, String> {
    *i += 1;
    let mut out: Vec<u8> = Vec::new();
    loop {
        let Some(&c) = b.get(*i) else { return Err("a string is not closed".to_string()) };
        *i += 1;
        match c {
            b'"' => return String::from_utf8(out).map_err(|_| "a string is not UTF-8".to_string()),
            b'\\' => {
                let Some(&e) = b.get(*i) else { return Err("a string is not closed".to_string()) };
                *i += 1;
                match e {
                    b'"' => out.push(b'"'), b'\\' => out.push(b'\\'), b'/' => out.push(b'/'),
                    b'b' => out.push(8), b'f' => out.push(12), b'n' => out.push(b'\n'), b'r' => out.push(b'\r'), b't' => out.push(b'\t'),
                    b'u' => {
                        let hex = |i: &mut usize| -> Result<u32, String> {
                            let h = b.get(*i..*i + 4).ok_or("a \\u escape needs four hex digits")?;
                            *i += 4;
                            u32::from_str_radix(std::str::from_utf8(h).map_err(|_| "bad \\u escape")?, 16).map_err(|_| "bad \\u escape".to_string())
                        };
                        let mut cp = hex(i)?;
                        if (0xD800..0xDC00).contains(&cp) && b.get(*i..*i + 2) == Some(b"\\u") {
                            *i += 2;
                            let lo = hex(i)?;
                            if (0xDC00..0xE000).contains(&lo) { cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00); }
                        }
                        let ch = char::from_u32(cp).unwrap_or('\u{fffd}');
                        let mut tmp = [0u8; 4];
                        out.extend_from_slice(ch.encode_utf8(&mut tmp).as_bytes());
                    }
                    _ => return Err(format!("an unknown escape \\{}", e as char)),
                }
            }
            c if c < 0x20 => return Err("a control character in a string".to_string()),
            c => out.push(c),
        }
    }
}

