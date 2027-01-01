//! `--expander TAG=exec:["PROGRAM","ARG",...]` (D2062; SPEC 2.0): a custom
//! element expanded by a program, over JSON lines on its standard input and
//! output (docs/guide/cli.md, "Expanders").
//!
//! THE PROTOCOL. For each element the CLI writes one line,
//! `{"tag":T,"attributes":{NAME:VALUE,...},"children":MARKUP}`, and reads
//! lines back until the answer: `{"shadow":S,"children":C,"state":X}` (each
//! optional; absent or "" leaves that part alone, as `nome::Answer` does) or
//! `{"error":SENTENCE}`. Before answering the program may ask for a resource,
//! `{"ask":"resource","url":U}`, answered `{"bytes":HEX}` or `{"bytes":null}`
//! through the render's resolvers and limits (SPEC 2.0.2's `ctx.resource`);
//! no other context operation crosses the pipe (`state`, `expand` and
//! `acquire`/`release` need a node or a provider the program cannot hold),
//! and asking for one fails the render naming it.
//!
//! ONE PROCESS PER PROGRAM, started at its first element and kept for the
//! run: a process per element would be a fork and an interpreter start for
//! each of thousands of `<x-figref>`s. Its standard input is closed when the
//! CLI is done; one still running a second later is killed.
//!
//! MEMOISED BY INPUT (SPEC 2.0, property 4: an expander is a function of
//! what it reads): an element whose tag, attributes and children were
//! answered before takes that answer without asking the program -- the same
//! element in a second pass (a language-resource answer's render again), or
//! a thousand identical ones. Its asks need not be asked again: what a
//! program asks is its request's to decide, and a URL resolves the same way
//! for the whole run. So the program must answer the same request the same
//! way whenever and however often it is asked.
//!
//! EVERY FAILURE IS `expander-failed: the expander for <TAG> failed: CAUSE`,
//! a named refusal (the library's `refused` kind): a program that cannot
//! start, exits or closes its output before answering (its status and
//! stderr's last 2 KiB), answers a line that is not a JSON object or not an
//! answer, says `error`, asks what the CLI does not answer, or does not
//! answer within the `stage-ms` limit (the bound a stage has; the call is the
//! stage's to wait for, and a program that hangs would otherwise hang it).

use std::cell::RefCell;
use std::collections::HashMap;
use std::io::{BufRead, BufReader, Write};
use std::rc::Rc;
use std::sync::mpsc;
use std::time::{Duration, Instant};

use crate::exec::{self, Child};
use crate::json::Json;

/// One `--expander`: its tag and the program's argv.
#[derive(Clone, Debug)]
pub struct Spec {
    pub tag: String,
    pub argv: Vec<String>,
}

/// `TAG=exec:["PROGRAM","ARG",...]` or `TAG=exec:PROGRAM`.
pub fn parse_spec(value: &str) -> Result<Spec, String> {
    const HELP: &str = "exec:[\"PROGRAM\",\"ARG\",...]";
    let (tag, source) = exec::split_tag("--expander", value, HELP)?;
    let Some(cmd) = source.strip_prefix("exec:") else {
        return Err(format!("--expander {value}: SOURCE is {HELP} (an expander is a program; rows from a file are --generator's)"));
    };
    Ok(Spec { tag: tag.to_string(), argv: exec::parse_argv("--expander", value, cmd)? })
}

/// A running program: requests go to a writer thread and lines come back
/// from a reader thread, so a program that stops reading or writing is a
/// timeout rather than a CLI blocked in a pipe.
struct Proc {
    child: Child,
    send: Option<mpsc::Sender<Vec<u8>>>,
    lines: mpsc::Receiver<Result<String, String>>,
    /// Why it can answer no more, once it cannot.
    dead: Option<String>,
}

impl Proc {
    fn start(argv: &[String]) -> Result<Proc, String> {
        let mut child = Child::spawn(argv, true)?;
        let mut stdin = child.stdin()?;
        let stdout = child.stdout()?;
        let (send, todo) = mpsc::channel::<Vec<u8>>();
        std::thread::spawn(move || {
            for line in todo { if stdin.write_all(&line).and_then(|_| stdin.flush()).is_err() { break; } }
        });
        let (tell, lines) = mpsc::channel();
        std::thread::spawn(move || {
            let mut r = BufReader::with_capacity(1 << 16, stdout);
            loop {
                let mut buf = Vec::new();
                match r.read_until(b'\n', &mut buf) {
                    Ok(0) => break,
                    Ok(_) => {
                        let line = String::from_utf8(buf).map_err(|_| "a line that is not UTF-8".to_string());
                        if tell.send(line).is_err() { break; }
                    }
                    Err(e) => { let _ = tell.send(Err(e.to_string())); break; }
                }
            }
        });
        Ok(Proc { child, send: Some(send), lines, dead: None })
    }

    fn write(&mut self, j: &Json) {
        let mut s = String::new();
        j.write(&mut s);
        s.push('\n');
        if let Some(tx) = &self.send { let _ = tx.send(s.into_bytes()); }
    }

    /// The next line, waiting until `deadline`.
    fn line(&mut self, deadline: Instant, ms: i32) -> Result<String, String> {
        let wait = deadline.saturating_duration_since(Instant::now());
        match self.lines.recv_timeout(wait) {
            Ok(Ok(l)) => Ok(l),
            Ok(Err(e)) => Err(format!("{}: {e}", self.child.argv0)),
            Err(mpsc::RecvTimeoutError::Timeout) => {
                self.child.kill();
                Err(format!("{} did not answer within {ms} ms (the stage-ms limit)", self.child.argv0))
            }
            // Its output closed: it exited (its status and stderr say how)
            // or will; one still running at the deadline is killed.
            Err(mpsc::RecvTimeoutError::Disconnected) => {
                let exited = self.child.exited_by(deadline);
                Err(match (exited, self.child.finish(!exited)) {
                    (true, Err(e)) => e,
                    _ => format!("{} closed its standard output without answering", self.child.argv0),
                })
            }
        }
    }
}

impl Drop for Proc {
    /// Standard input closed, a second to exit, then killed.
    fn drop(&mut self) {
        self.send = None;
        let until = Instant::now() + Duration::from_secs(1);
        while Instant::now() < until {
            if matches!(self.lines.recv_timeout(Duration::from_millis(20)), Err(mpsc::RecvTimeoutError::Disconnected)) { break; }
        }
        self.child.kill();
    }
}

type Key = (String, Vec<(String, String)>, String);

#[derive(Default)]
struct Pool {
    procs: HashMap<Vec<String>, Proc>,
    memo: HashMap<Key, nome::Answer>,
}

/// Registers every `--expander` on the config. Two tags naming the same
/// argv share one process (the request names the tag).
pub fn register(cfg: &mut nome::Config, specs: &[Spec]) {
    let pool: Rc<RefCell<Pool>> = Rc::default();
    for spec in specs {
        let (spec, pool) = (spec.clone(), pool.clone());
        let tag = spec.tag.clone();
        cfg.expander(&tag, move |ctx: &mut nome::Context| {
            match expand(&mut pool.borrow_mut(), &spec, ctx) {
                Ok(a) => a,
                Err(cause) => panic!("expander-failed: the expander for <{}> failed: {cause}", spec.tag),
            }
        }, None);
    }
}

fn hex(b: &[u8]) -> String {
    let mut s = String::with_capacity(b.len() * 2);
    for x in b { s.push_str(&format!("{x:02x}")); }
    s
}

fn expand(pool: &mut Pool, spec: &Spec, ctx: &mut nome::Context) -> Result<nome::Answer, String> {
    let key: Key = (spec.tag.clone(), ctx.attributes(), ctx.children());
    if let Some(a) = pool.memo.get(&key) { return Ok(a.clone()); }
    let ms = nome::port::limit_of(nome::nome::limits::lk_stage_ms());
    let deadline = Instant::now() + Duration::from_millis(ms.max(0) as u64);
    if !pool.procs.contains_key(&spec.argv) { pool.procs.insert(spec.argv.clone(), Proc::start(&spec.argv)?); }
    let p = pool.procs.get_mut(&spec.argv).expect("started");
    if let Some(why) = &p.dead { return Err(why.clone()); }
    let r = call(p, &key, ctx, deadline, ms);
    match r {
        Ok(answer) => {
            pool.memo.insert(key, answer.clone());
            Ok(answer)
        }
        Err(e) => { p.dead = Some(e.clone()); p.child.kill(); Err(e) }
    }
}

fn call(p: &mut Proc, key: &Key, ctx: &mut nome::Context, deadline: Instant, ms: i32) -> Result<nome::Answer, String> {
    let (tag, attributes, children) = key;
    p.write(&Json::Obj(vec![
        ("tag".into(), Json::Str(tag.clone())),
        ("attributes".into(), Json::Obj(attributes.iter().map(|(k, v)| (k.clone(), Json::Str(v.clone()))).collect())),
        ("children".into(), Json::Str(children.clone())),
    ]));
    let prog = p.child.argv0.clone();
    loop {
        let line = p.line(deadline, ms)?;
        let text = line.trim_end_matches(['\n', '\r']);
        let members = match Json::parse(text) {
            Ok(Json::Obj(m)) => m,
            Ok(_) => return Err(format!("{prog} answered a line that is not a JSON object: {}", clip(text))),
            Err(e) => return Err(format!("{prog} answered a line that is not JSON ({e}): {}", clip(text))),
        };
        let get = |name: &str| members.iter().find(|(k, _)| k == name).map(|(_, v)| v);
        if let Some(ask) = get("ask") {
            let what = match ask { Json::Str(s) => s.as_str(), _ => "" };
            if what != "resource" {
                return Err(format!("{prog} asked for {}, which an exec: expander cannot: the CLI answers \"resource\" alone \
                                    (state, expand and acquire/release need a node or a provider a program cannot hold)",
                                   clip(&{ let mut s = String::new(); ask.write(&mut s); s })));
            }
            let Some(Json::Str(url)) = get("url") else { return Err(format!("{prog} asked for a resource with no \"url\" string")) };
            let got = ctx.resource(url);
            p.write(&Json::Obj(vec![("bytes".into(), match &got { Some(b) => Json::Str(hex(b)), None => Json::Null })]));
            continue;
        }
        if let Some(e) = get("error") {
            return Err(match e { Json::Str(s) => format!("{prog} said: {s}"), j => { let mut s = format!("{prog} said: "); j.write(&mut s); s } });
        }
        let mut answer = nome::Answer::default();
        for (k, v) in &members {
            let slot = match k.as_str() {
                "shadow" => &mut answer.shadow,
                "children" => &mut answer.children,
                "state" => &mut answer.state,
                _ => return Err(format!("{prog} answered a member {k:?}; an answer's are \"shadow\", \"children\" and \"state\" (or \"error\", or an \"ask\")")),
            };
            match v {
                Json::Str(s) => *slot = s.clone(),
                Json::Null => {}
                _ => return Err(format!("{prog} answered {k:?} that is not a string or null")),
            }
        }
        return Ok(answer);
    }
}

fn clip(s: &str) -> String {
    if s.chars().count() <= 200 { s.to_string() } else { format!("{}...", s.chars().take(200).collect::<String>()) }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn spec_is_exec_only() {
        let s = parse_spec("x-card=exec:[\"python3\",\"card.py\"]").unwrap();
        assert_eq!((s.tag.as_str(), s.argv), ("x-card", vec!["python3".to_string(), "card.py".to_string()]));
        assert_eq!(parse_spec("x-card=exec:card").unwrap().argv, vec!["card".to_string()]);
        for (v, says) in [("x-card", "TAG=SOURCE"), ("card=exec:x", "not a custom element name"),
                          ("x-card=file:a.csv", "an expander is a program"), ("x-card=exec:[1]", "a JSON array of strings"),
                          ("x-card=exec:[]", "needs a program")] {
            let e = parse_spec(v).unwrap_err();
            assert!(e.starts_with(&format!("--expander {v}: ")) && e.contains(says), "{v}: {e}");
        }
    }
}
