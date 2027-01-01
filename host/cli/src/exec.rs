//! What `--generator` and `--expander` share (D1706, D2062): the `TAG=SOURCE`
//! split, a custom element name's test, the `exec:` argv (a JSON array of
//! strings, run with no shell) and a running program, whose stderr is
//! drained on a thread so a failure can say what it said.

use std::io::Read;

use crate::json::Json;

/// `TAG=SOURCE`, the tag a custom element name. `flag` and `help` word the
/// refusal (`--generator x=y: TAG=SOURCE, SOURCE being ...`).
pub fn split_tag<'a>(flag: &str, value: &'a str, help: &str) -> Result<(&'a str, &'a str), String> {
    let (tag, source) = value.split_once('=').ok_or_else(|| format!("{flag} {value}: TAG=SOURCE, SOURCE being {help}"))?;
    if !tag.contains('-') || tag.starts_with('-') {
        return Err(format!("{flag} {value}: {tag} is not a custom element name (it needs a hyphen)"));
    }
    Ok((tag, source))
}

/// What follows `exec:`: `["PROGRAM","ARG",...]` (argv, no shell) or a
/// program with no arguments.
pub fn parse_argv(flag: &str, value: &str, cmd: &str) -> Result<Vec<String>, String> {
    let argv = if cmd.trim_start().starts_with('[') {
        match Json::parse(cmd) {
            Ok(Json::Arr(items)) => items.into_iter().map(|j| match j { Json::Str(s) => Ok(s), _ => Err(()) })
                .collect::<Result<Vec<_>, _>>()
                .map_err(|_| format!("{flag} {value}: exec:[...] is a JSON array of strings"))?,
            _ => return Err(format!("{flag} {value}: exec:[...] is a JSON array of strings")),
        }
    } else {
        vec![cmd.to_string()]
    };
    if argv.is_empty() || argv[0].is_empty() { return Err(format!("{flag} {value}: exec: needs a program")); }
    Ok(argv)
}

/// A running program: its stdout read by the caller, its stdin piped when
/// asked for (an expander's requests) and null otherwise (a generator's);
/// its stderr drained on a thread, the last 2 KiB kept for the error a
/// failure becomes.
pub struct Child {
    pub argv0: String,
    proc: std::process::Child,
    stderr: Option<std::thread::JoinHandle<Vec<u8>>>,
}

impl Child {
    pub fn spawn(argv: &[String], stdin: bool) -> Result<Child, String> {
        use std::process::{Command, Stdio};
        let mut proc = Command::new(&argv[0]).args(&argv[1..])
            .stdin(if stdin { Stdio::piped() } else { Stdio::null() }).stdout(Stdio::piped()).stderr(Stdio::piped())
            .spawn().map_err(|e| format!("cannot run {}: {e}", argv[0]))?;
        let mut err = proc.stderr.take().expect("piped");
        let stderr = std::thread::spawn(move || {
            let mut tail: Vec<u8> = Vec::new();
            let mut buf = [0u8; 8192];
            loop {
                match err.read(&mut buf) {
                    Ok(0) | Err(_) => break,
                    Ok(n) => {
                        tail.extend_from_slice(&buf[..n]);
                        if tail.len() > 4096 { tail.drain(..tail.len() - 2048); }
                    }
                }
            }
            if tail.len() > 2048 { tail.drain(..tail.len() - 2048); }
            tail
        });
        Ok(Child { argv0: argv[0].clone(), proc, stderr: Some(stderr) })
    }

    /// The program's standard output, taken once.
    pub fn stdout(&mut self) -> Result<Box<dyn Read + Send>, String> {
        let out = self.proc.stdout.take().ok_or_else(|| format!("{}: no standard output", self.argv0))?;
        Ok(Box::new(out))
    }

    /// The program's standard input, taken once (spawned with `stdin`).
    pub fn stdin(&mut self) -> Result<std::process::ChildStdin, String> {
        self.proc.stdin.take().ok_or_else(|| format!("{}: no standard input", self.argv0))
    }

    /// Whether the program has exited by `deadline` (polled).
    pub fn exited_by(&mut self, deadline: std::time::Instant) -> bool {
        loop {
            if !matches!(self.proc.try_wait(), Ok(None)) { return true; }
            if std::time::Instant::now() >= deadline { return false; }
            std::thread::sleep(std::time::Duration::from_millis(5));
        }
    }

    /// Kills the program, when it has not exited.
    pub fn kill(&mut self) {
        if let Ok(None) = self.proc.try_wait() { let _ = self.proc.kill(); }
    }

    /// Waits (after killing it, when its output stopped early); a non-zero
    /// exit is an error naming the program, its status and its stderr's tail.
    pub fn finish(&mut self, early: bool) -> Result<(), String> {
        if early { let _ = self.proc.kill(); }
        let status = self.proc.wait().map_err(|e| format!("{}: {e}", self.argv0))?;
        let tail = self.stderr.take().and_then(|h| h.join().ok()).unwrap_or_default();
        if early || status.success() { return Ok(()); }
        let said = String::from_utf8_lossy(&tail).trim().to_string();
        let how = match status.code() { Some(c) => format!("exited with status {c}"), None => "was killed by a signal".to_string() };
        Err(if said.is_empty() { format!("{} {how}", self.argv0) } else { format!("{} {how}: {said}", self.argv0) })
    }
}

impl Drop for Child {
    fn drop(&mut self) {
        if let Ok(None) = self.proc.try_wait() { let _ = self.proc.kill(); let _ = self.proc.wait(); }
    }
}
