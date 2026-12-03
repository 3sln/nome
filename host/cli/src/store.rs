//! The CLI's resource store (B15): a pinned catalogue of hyphenation
//! dictionaries and font packs, a per-user cache addressed by SHA-256, and a
//! project lockfile. The library never fetches anything (SPEC "Registered
//! dictionaries"); this is the one place nome touches the network for its
//! own data, and only for URLs the catalogue pins. HOST CODE, not kin: it is
//! one host's program, made of file and process I/O; the digest is kin's
//! (`nome.digest`'s `dg-sha256`), and what a dictionary or a pack may be is
//! still decided by kin when it is registered.
use nome::nome::digest;
use nome::port::{self, Cells};
use std::fs;
use std::path::{Path, PathBuf};
use std::process::Command;

/// The catalogue this binary was built with (`release/resources.tsv`, from
/// `tools/resources_catalogue.py`).
pub const CATALOGUE: &str = include_str!(concat!(env!("CARGO_MANIFEST_DIR"), "/resources.tsv"));
pub const LOCK_NAME: &str = "nome-resources.lock";
const LOCK_HEADER: &str = "# nome-resources.lock v1";
/// No resource nome pins is larger (the CJK font packs are 16.5 MB, the
/// `cjk` resource pack of all four 66 MB).
const MAX_BYTES: u64 = 128 << 20;

#[derive(Clone, Debug, PartialEq)]
pub enum Kind { Hyphenation, Segmentation, Font, Pack }

impl Kind {
    fn parse(s: &str) -> Result<Kind, String> {
        match s {
            "hyphenation" => Ok(Kind::Hyphenation),
            "segmentation" => Ok(Kind::Segmentation),
            "font" => Ok(Kind::Font),
            "pack" => Ok(Kind::Pack),
            _ => Err(format!("unknown resource kind `{s}`")),
        }
    }
    pub fn name(&self) -> &'static str {
        match self {
            Kind::Hyphenation => "hyphenation", Kind::Segmentation => "segmentation",
            Kind::Font => "font", Kind::Pack => "pack",
        }
    }
}

/// One pinned resource. `tags` are BCP 47 language tags for a dictionary and
/// the pack name for a font pack.
#[derive(Clone, Debug)]
pub struct Entry {
    pub kind: Kind,
    pub id: String,
    pub tags: Vec<String>,
    pub format: String,
    pub bytes: u64,
    pub sha256: String,
    pub licence: String,
    pub fetch_only: bool,
    pub version: String,
    pub url: String,
    /// A resource pack's members (B15): (the tag a dictionary is registered
    /// for, or None for a font pack; the member's id). A pack is never
    /// downloaded whole: `nome resources fetch NAME` fetches its members, each
    /// pinned on its own row, and registers them as the pack file would.
    pub members: Vec<(Option<String>, String)>,
}

fn check_id(id: &str) -> Result<(), String> {
    if id.is_empty() || id.len() > 80 || !id.bytes().all(|b| b.is_ascii_alphanumeric() || b"._/-".contains(&b)) {
        return Err(format!("bad resource id `{id}`"));
    }
    Ok(())
}

fn check_sha(sha: &str) -> Result<(), String> {
    if sha.len() != 64 || !sha.bytes().all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b)) {
        return Err(format!("bad sha256 `{sha}` (64 lower-case hex digits)"));
    }
    Ok(())
}

fn check_bytes(s: &str) -> Result<u64, String> {
    match s.parse::<u64>() {
        Ok(n) if n > 0 && n <= MAX_BYTES => Ok(n),
        _ => Err(format!("bad byte size `{s}`")),
    }
}

fn check_format(kind: &Kind, format: &str) -> Result<(), String> {
    let ok = match kind {
        Kind::Hyphenation => ["tex", "pat", "dic"].contains(&format),
        Kind::Segmentation => format == "icu",
        Kind::Font => ["ttf", "otf"].contains(&format),
        Kind::Pack => format == "nomepack",
    };
    if ok { Ok(()) } else { Err(format!("bad {} format `{format}`", kind.name())) }
}

fn check_tags(tags: &str) -> Result<Vec<String>, String> {
    let tags: Vec<String> = tags.split(',').map(|t| t.to_string()).collect();
    for t in &tags {
        if t.is_empty() || t.len() > 64 || !t.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'-') {
            return Err(format!("bad tag `{t}`"));
        }
    }
    Ok(tags)
}

/// HTTPS only, and a plain authority: no credentials, no spaces, no
/// fragment. The catalogue is the only source of these URLs.
pub fn check_url(url: &str) -> Result<(), String> {
    let rest = url.strip_prefix("https://").ok_or_else(|| format!("`{url}` is not an https URL"))?;
    let host = rest.split('/').next().unwrap_or("");
    if host.is_empty() || host.contains('@') || url.bytes().any(|b| b <= b' ' || b >= 0x7f || b == b'#' || b == b'\\') {
        return Err(format!("`{url}` is not a plain https URL"));
    }
    Ok(())
}

pub struct Catalogue { pub entries: Vec<Entry> }

impl Catalogue {
    pub fn parse(text: &str) -> Result<Catalogue, String> {
        let mut entries: Vec<Entry> = Vec::new();
        for (n, line) in text.lines().enumerate() {
            if line.is_empty() || line.starts_with('#') { continue; }
            let at = |e: String| format!("catalogue line {}: {e}", n + 1);
            let c: Vec<&str> = line.split('\t').collect();
            if c.len() != 10 { return Err(at(format!("{} columns, not 10", c.len()))); }
            // D1488: a press profile (`icc`) and the archive that carries one
            // (`zip`) are the library's `Packs`' rows, asked by a CMYK job;
            // the command's store keeps no file of them.
            if c[0] == "icc" || c[0] == "zip" { continue; }
            let kind = Kind::parse(c[0]).map_err(at)?;
            check_id(c[1]).map_err(at)?;
            let tags = check_tags(c[2]).map_err(at)?;
            check_format(&kind, c[3]).map_err(at)?;
            let bytes = check_bytes(c[4]).map_err(at)?;
            check_sha(c[5]).map_err(at)?;
            if c[6].is_empty() { return Err(at("no licence".into())); }
            let fetch_only = match c[7] { "ship" => false, "fetch-only" => true, u => return Err(at(format!("bad use `{u}`"))) };
            let mut members = Vec::new();
            if kind == Kind::Pack {
                let spec = c[9].strip_prefix("pack:").ok_or_else(|| at(format!("a pack's members are `pack:...`, not `{}`", c[9])))?;
                for m in spec.split('+') {
                    let (tag, id) = match m.split_once('=') { Some((t, i)) => (Some(t.to_string()), i), None => (None, m) };
                    if let Some(t) = &tag { check_tags(t).map_err(at)?; }
                    check_id(id).map_err(at)?;
                    members.push((tag, id.to_string()));
                }
            } else {
                check_url(c[9]).map_err(at)?;
            }
            if entries.iter().any(|e| e.id == c[1]) { return Err(at(format!("duplicate id `{}`", c[1]))); }
            entries.push(Entry { kind, id: c[1].into(), tags, format: c[3].into(), bytes, sha256: c[5].into(),
                licence: c[6].into(), fetch_only, version: c[8].into(), url: c[9].into(), members });
        }
        // A pack names catalogued, shippable resources: a dictionary with the
        // tag it answers, a font pack by itself.
        for e in entries.iter().filter(|e| e.kind == Kind::Pack) {
            if e.fetch_only { return Err(format!("catalogue: pack {} is fetch-only, which a pack is never", e.id)); }
            for (tag, id) in &e.members {
                let m = entries.iter().find(|m| &m.id == id)
                    .ok_or_else(|| format!("catalogue: pack {} names {id}, which is not in the catalogue", e.id))?;
                let ok = match m.kind {
                    Kind::Hyphenation | Kind::Segmentation => tag.is_some(), Kind::Font => tag.is_none(), Kind::Pack => false,
                };
                if !ok || m.fetch_only {
                    return Err(format!("catalogue: pack {} cannot hold {id} as it is named", e.id));
                }
            }
        }
        Ok(Catalogue { entries })
    }

    /// What registering `entry` means: itself for its tags, or a pack's
    /// members, each for its tag (a font pack for its name).
    pub fn expand<'a>(&'a self, entry: &'a Entry, tags: Vec<String>) -> Vec<(&'a Entry, Vec<String>)> {
        if entry.kind != Kind::Pack { return vec![(entry, tags)]; }
        entry.members.iter().filter_map(|(tag, id)| {
            let m = self.by_id(id)?;
            Some((m, tag.clone().map_or_else(|| m.tags.clone(), |t| vec![t])))
        }).collect()
    }

    pub fn by_id(&self, id: &str) -> Option<&Entry> { self.entries.iter().find(|e| e.id == id) }

    /// RFC 4647 lookup, as registration answers (SPEC "Registered
    /// dictionaries"): the dictionary whose tag is the whole tag or a
    /// `-`-bounded prefix of it, case-insensitively, the longest winning and
    /// the catalogue's order breaking a tie. Answers the tag that matched,
    /// which is the tag to register the dictionary for.
    pub fn hyphenation_for(&self, tag: &str) -> Option<(&Entry, String)> {
        self.dictionary_for(Kind::Hyphenation, tag)
    }

    /// The same lookup over segmentation dictionaries (B14/B15): what a
    /// missing `lo`, `km` or `my` is answered with.
    pub fn segmentation_for(&self, tag: &str) -> Option<(&Entry, String)> {
        self.dictionary_for(Kind::Segmentation, tag)
    }

    fn dictionary_for(&self, kind: Kind, tag: &str) -> Option<(&Entry, String)> {
        let want = tag.to_ascii_lowercase();
        let mut best: Option<(&Entry, String)> = None;
        // A pack's dictionaries answer for the tags the pack registers them
        // for (B15): `hyphenation-de` is hyph-utf8's de-1996 for `de`, the
        // bundled German. Pack rows come first, so they win a tie.
        let mut candidates: Vec<(&Entry, &String)> = Vec::new();
        for e in &self.entries {
            match e.kind {
                Kind::Pack => for (tag, id) in &e.members {
                    if let (Some(t), Some(m)) = (tag, self.by_id(id)) {
                        if m.kind == kind { candidates.push((m, t)); }
                    }
                },
                ref k if *k == kind => candidates.extend(e.tags.iter().map(|t| (e, t))),
                _ => {}
            }
        }
        for (e, t) in candidates {
            let lt = t.to_ascii_lowercase();
            let hit = want == lt || (want.starts_with(&lt) && want.as_bytes().get(lt.len()) == Some(&b'-'));
            if hit && best.as_ref().map_or(true, |(_, b)| lt.len() > b.len()) {
                best = Some((e, t.clone()));
            }
        }
        best
    }

    /// A resource pack by its name (`cjk`) or id (`pack/cjk`).
    pub fn pack(&self, name: &str) -> Option<&Entry> {
        self.entries.iter().find(|e| e.kind == Kind::Pack && (e.id == name || e.id.strip_prefix("pack/") == Some(name)))
    }

    /// What a command line names: an id, a font pack's name, or a language
    /// tag. Answers the entry and the tags it is wanted for.
    pub fn find(&self, query: &str) -> Result<(&Entry, Vec<String>), String> {
        if let Some(e) = self.by_id(query) { return Ok((e, e.tags.clone())); }
        if let Some(e) = self.entries.iter().find(|e| e.kind == Kind::Font && e.tags.iter().any(|t| t == query)) {
            return Ok((e, e.tags.clone()));
        }
        if let Some(e) = self.pack(query) { return Ok((e, e.tags.clone())); }
        if let Some((e, t)) = self.hyphenation_for(query) { return Ok((e, vec![t])); }
        if let Some((e, t)) = self.segmentation_for(query) { return Ok((e, vec![t])); }
        Err(format!("no resource in the catalogue is `{query}` (see `nome resources list`)"))
    }
}

/// The digest, by kin (FIPS 180-4), in lower-case hex.
pub fn sha256_hex(data: &[u8]) -> String {
    let mut msg = Cells::new();
    for &b in data { port::cells_push(&mut msg, b as i32); }
    let mut out = Cells::new();
    digest::dg_sha256(&mut msg, &mut out);
    (0..32).map(|i| format!("{:02x}", port::cells_at(&out, i))).collect()
}

/// THE CHECK EVERY READ AND EVERY DOWNLOAD PASSES: the exact size, then the
/// exact digest. Nothing that fails it is registered, kept or renamed.
pub fn verify(data: &[u8], bytes: u64, sha256: &str) -> Result<(), String> {
    if data.len() as u64 != bytes {
        return Err(format!("size mismatch: expected {bytes} bytes, got {}", data.len()));
    }
    let got = sha256_hex(data);
    if got != sha256 {
        return Err(format!("sha256 mismatch: expected {sha256}, got {got}"));
    }
    Ok(())
}

/// The per-user cache: `NOME_CACHE_DIR`, else `$XDG_CACHE_HOME/nome`, else
/// `~/Library/Caches/nome` (macOS), `%LOCALAPPDATA%\nome\cache` (Windows) or
/// `~/.cache/nome`. Files live at `resources/sha256/<digest>`.
pub fn cache_root() -> Result<PathBuf, String> {
    let env = |k: &str| std::env::var_os(k).filter(|v| !v.is_empty()).map(PathBuf::from);
    if let Some(p) = env("NOME_CACHE_DIR") { return Ok(p); }
    if cfg!(windows) {
        return env("LOCALAPPDATA").map(|p| p.join("nome").join("cache")).ok_or_else(|| "LOCALAPPDATA is not set; set NOME_CACHE_DIR".into());
    }
    if let Some(p) = env("XDG_CACHE_HOME").filter(|p| p.is_absolute()) { return Ok(p.join("nome")); }
    let home = env("HOME").ok_or("HOME is not set; set NOME_CACHE_DIR")?;
    Ok(if cfg!(target_os = "macos") { home.join("Library/Caches/nome") } else { home.join(".cache/nome") })
}

/// An entry's URLs, best first, as the library asks them (kin's `pq-urls`
/// over the entry's own catalogue row).
pub fn entry_urls(entry: &Entry, mirrors: &[String], replace: bool) -> Vec<String> {
    use nome::nome::packreq;
    let row = [entry.kind.name(), &entry.id, &entry.tags.join(","), &entry.format, &entry.bytes.to_string(), &entry.sha256,
               &entry.licence, if entry.fetch_only { "fetch-only" } else { "ship" }, &entry.version, &entry.url].join("\t");
    let mut rows = Cells::new();
    if packreq::pq_rows(row.as_bytes(), &mut rows) != 1 { return vec![entry.url.clone()]; }
    let mut out = Vec::new();
    packreq::pq_urls(row.as_bytes(), &mut rows, 0, mirrors.join("\n").as_bytes(), replace as i32, &mut out);
    String::from_utf8_lossy(&out).split(' ').filter(|u| !u.is_empty()).map(String::from).collect()
}

pub struct Cache { pub dir: PathBuf }

impl Cache {
    pub fn new(root: PathBuf) -> Cache { Cache { dir: root.join("resources") } }
    pub fn path(&self, sha256: &str) -> PathBuf { self.dir.join("sha256").join(sha256) }
    fn tmp(&self) -> PathBuf { self.dir.join("tmp") }

    pub fn has(&self, sha256: &str) -> bool { self.path(sha256).is_file() }

    /// The verified bytes, or `None` when absent or not the bytes asked for.
    /// A file whose digest is not its name is corrupt and removed (its name
    /// is all it is); one of another size than asked is only not used.
    pub fn read(&self, bytes: u64, sha256: &str) -> Option<Vec<u8>> {
        let p = self.path(sha256);
        let data = fs::read(&p).ok()?;
        match verify(&data, bytes, sha256) {
            Ok(()) => Some(data),
            Err(e) if sha256_hex(&data) != sha256 => {
                eprintln!("nome: warning: removed corrupt cache file {}: {e}", p.display());
                let _ = fs::remove_file(&p);
                None
            }
            Err(e) => { eprintln!("nome: warning: cache file {} not used: {e}", p.display()); None }
        }
    }

    /// Downloads `entry` from the first of its URLs that answers with its
    /// bytes (D1473: the library's list, kin's `pq-urls` -- the pinned URL,
    /// the same commit on jsDelivr, then `mirrors`, or with `replace` only
    /// them); a URL that is not HTTPS is skipped, and a failure or a wrong
    /// byte moves to the next one.
    pub fn fetch(&self, entry: &Entry, mirrors: &[String], replace: bool) -> Result<Vec<u8>, String> {
        let urls = entry_urls(entry, mirrors, replace);
        let mut errors = Vec::new();
        for url in &urls {
            match check_url(url).and_then(|()| self.fetch_url(entry, url)) {
                Ok(d) => return Ok(d),
                Err(e) => errors.push(e),
            }
        }
        if errors.is_empty() { return Err(format!("fetching {}: no URL", entry.id)); }
        Err(errors.join("; "))
    }

    /// One URL over HTTPS with curl (transport only: no redirects, no
    /// .curlrc, HTTPS to the end), into a temporary file in the cache,
    /// verifies size and digest, and renames it into place, so the cache only
    /// ever holds whole, verified files. Downloaded bytes are data: nothing
    /// is executed or made executable.
    fn fetch_url(&self, entry: &Entry, url: &str) -> Result<Vec<u8>, String> {
        let tmp = self.tmp();
        fs::create_dir_all(&tmp).map_err(|e| format!("{}: {e}", tmp.display()))?;
        fs::create_dir_all(self.dir.join("sha256")).map_err(|e| format!("{}: {e}", self.dir.display()))?;
        static NEXT: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
        let nanos = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map(|d| d.subsec_nanos()).unwrap_or(0);
        let part = tmp.join(format!("{}-{}-{}.part", std::process::id(), nanos,
            NEXT.fetch_add(1, std::sync::atomic::Ordering::Relaxed)));
        struct Part(PathBuf);
        impl Drop for Part { fn drop(&mut self) { let _ = fs::remove_file(&self.0); } }
        let guard = Part(part.clone());
        let out = Command::new("curl")
            .args(["--disable", "--silent", "--show-error", "--proto", "=https", "--proto-redir", "=https",
                "--max-redirs", "0", "--max-time", "600", "--max-filesize", &entry.bytes.to_string(),
                "--write-out", "%{http_code}", "--output"])
            .arg(&part).arg("--").arg(url)
            .output().map_err(|e| format!("fetching {}: cannot run curl: {e}", entry.id))?;
        let code = String::from_utf8_lossy(&out.stdout).trim().to_string();
        if !out.status.success() {
            return Err(format!("fetching {} from {}: {}", entry.id, url, String::from_utf8_lossy(&out.stderr).trim()));
        }
        if code != "200" {
            return Err(format!("fetching {} from {}: HTTP {code} (redirects are not followed)", entry.id, url));
        }
        let data = fs::read(&part).map_err(|e| format!("{}: {e}", part.display()))?;
        verify(&data, entry.bytes, &entry.sha256).map_err(|e| format!("fetching {} from {}: {e}", entry.id, url))?;
        let dst = self.path(&entry.sha256);
        if let Err(e) = fs::rename(&part, &dst) {
            if !dst.is_file() { return Err(format!("{}: {e}", dst.display())); }
        }
        drop(guard);
        Ok(data)
    }

    /// Every cached file: (digest, path).
    pub fn files(&self) -> Vec<(String, PathBuf)> {
        let mut v: Vec<(String, PathBuf)> = fs::read_dir(self.dir.join("sha256")).into_iter().flatten().flatten()
            .map(|e| (e.file_name().to_string_lossy().to_string(), e.path())).collect();
        v.sort();
        v
    }
}

/// A resource the project's lockfile pins: exactly these bytes, for exactly
/// these tags.
#[derive(Clone, Debug, PartialEq)]
pub struct Locked {
    pub kind: Kind,
    pub id: String,
    pub tags: Vec<String>,
    pub format: String,
    pub bytes: u64,
    pub sha256: String,
}

#[derive(Default, Debug)]
pub struct Lock { pub entries: Vec<Locked> }

impl Lock {
    pub fn parse(text: &str) -> Result<Lock, String> {
        let mut lines = text.lines().enumerate();
        match lines.next() {
            Some((_, l)) if l.trim_end() == LOCK_HEADER => {}
            _ => return Err(format!("not a nome lockfile (the first line must be `{LOCK_HEADER}`)")),
        }
        let mut entries: Vec<Locked> = Vec::new();
        for (n, line) in lines {
            if line.is_empty() || line.starts_with('#') { continue; }
            let at = |e: String| format!("lockfile line {}: {e}", n + 1);
            let c: Vec<&str> = line.split('\t').collect();
            if c.len() != 6 { return Err(at(format!("{} columns, not 6", c.len()))); }
            let kind = Kind::parse(c[0]).map_err(at)?;
            check_id(c[1]).map_err(at)?;
            let tags = check_tags(c[2]).map_err(at)?;
            check_format(&kind, c[3]).map_err(at)?;
            let bytes = check_bytes(c[4]).map_err(at)?;
            check_sha(c[5]).map_err(at)?;
            if entries.iter().any(|e| e.id == c[1]) { return Err(at(format!("`{}` is locked twice", c[1]))); }
            entries.push(Locked { kind, id: c[1].into(), tags, format: c[3].into(), bytes, sha256: c[5].into() });
        }
        Ok(Lock { entries })
    }

    pub fn render(&self) -> String {
        let mut s = format!("{LOCK_HEADER}\n# Written by `nome resources pin`: the exact resources a render in this directory may use.\n");
        for e in &self.entries {
            s += &format!("{}\t{}\t{}\t{}\t{}\t{}\n", e.kind.name(), e.id, e.tags.join(","), e.format, e.bytes, e.sha256);
        }
        s
    }

    /// Pins `entry` for `tags`, replacing an earlier pin of the same id or a
    /// dictionary for any of the same tags, so one tag has one dictionary.
    pub fn pin(&mut self, entry: &Entry, tags: Vec<String>) {
        let lower = |v: &Vec<String>| v.iter().map(|t| t.to_ascii_lowercase()).collect::<Vec<_>>();
        let want = lower(&tags);
        self.entries.retain(|l| l.id != entry.id
            && !(l.kind == entry.kind && matches!(l.kind, Kind::Hyphenation | Kind::Segmentation)
                 && lower(&l.tags).iter().any(|t| want.contains(t))));
        self.entries.push(Locked { kind: entry.kind.clone(), id: entry.id.clone(), tags, format: entry.format.clone(),
            bytes: entry.bytes, sha256: entry.sha256.clone() });
    }

    /// The locked dictionary answering `tag`, by the same lookup.
    pub fn hyphenation_for(&self, tag: &str) -> Option<&Locked> {
        let want = tag.to_ascii_lowercase();
        let mut best: Option<(&Locked, usize)> = None;
        for l in self.entries.iter().filter(|l| l.kind == Kind::Hyphenation) {
            for t in &l.tags {
                let lt = t.to_ascii_lowercase();
                if (want == lt || (want.starts_with(&lt) && want.as_bytes().get(lt.len()) == Some(&b'-')))
                    && best.map_or(true, |(_, n)| lt.len() > n) {
                    best = Some((l, lt.len()));
                }
            }
        }
        best.map(|(l, _)| l)
    }
}

/// The lockfile a run reads: `--lockfile PATH`, else `nome-resources.lock` in
/// the current directory when there is one.
pub fn lock_path(explicit: &Option<PathBuf>) -> Option<PathBuf> {
    match explicit {
        Some(p) => Some(p.clone()),
        None => { let p = PathBuf::from(LOCK_NAME); if p.is_file() { Some(p) } else { None } }
    }
}

pub fn read_lock(path: &Path) -> Result<Lock, String> {
    let text = fs::read_to_string(path).map_err(|e| format!("{}: {e}", path.display()))?;
    Lock::parse(&text).map_err(|e| format!("{}: {e}", path.display()))
}

/// Replaces a file whole: a temporary sibling, then a rename.
pub fn write_atomic(path: &Path, data: &[u8]) -> Result<(), String> {
    let dir = path.parent().filter(|p| !p.as_os_str().is_empty()).unwrap_or(Path::new("."));
    let tmp = dir.join(format!(".{}.{}.tmp", path.file_name().and_then(|n| n.to_str()).unwrap_or("nome"), std::process::id()));
    fs::write(&tmp, data).map_err(|e| format!("{}: {e}", tmp.display()))?;
    fs::rename(&tmp, path).map_err(|e| { let _ = fs::remove_file(&tmp); format!("{}: {e}", path.display()) })
}

/// Where a run gets its resources: the catalogue, the cache, the lockfile,
/// and whether it may use the network.
pub struct Store {
    pub catalogue: Catalogue,
    pub cache: Cache,
    pub lock: Option<(PathBuf, Lock)>,
    pub offline: bool,
    /// The app's mirrors (`--mirror`, D1473), after the catalogue's URLs.
    pub mirrors: Vec<String>,
}

impl Store {
    /// `create`: a named lockfile that does not exist yet is empty (for
    /// `pin`) rather than an error.
    pub fn open(catalogue: &Option<PathBuf>, lockfile: &Option<PathBuf>, offline: bool, create: bool) -> Result<Store, String> {
        let text = match catalogue {
            Some(p) => fs::read_to_string(p).map_err(|e| format!("{}: {e}", p.display()))?,
            None => CATALOGUE.to_string(),
        };
        let catalogue = Catalogue::parse(&text)?;
        let lock = match lock_path(lockfile) {
            Some(p) => { let l = if create && !p.exists() { Lock::default() } else { read_lock(&p)? }; Some((p, l)) }
            None => None,
        };
        Ok(Store { catalogue, cache: Cache::new(cache_root()?), lock, offline, mirrors: Vec::new() })
    }

    /// A catalogue entry's verified bytes: the cache, else the network when
    /// allowed.
    pub fn get(&self, entry: &Entry) -> Result<Vec<u8>, String> {
        if entry.kind == Kind::Pack {
            return Err(format!("{} is a pack: its members are fetched, not the pack", entry.id));
        }
        if let Some(d) = self.cache.read(entry.bytes, &entry.sha256) { return Ok(d); }
        if self.offline {
            return Err(format!("{} is not cached and the network is off", entry.id));
        }
        let d = self.cache.fetch(entry, &self.mirrors, false)?;
        eprintln!("nome: fetched {} ({}, {} bytes, {}) into {}", entry.id, entry.tags.join(","), entry.bytes, entry.licence, self.cache.dir.display());
        Ok(d)
    }

    /// A locked resource's bytes: the cache by its digest, else the catalogue
    /// entry with that id AND that digest. A lock is never satisfied by other
    /// bytes than it names.
    pub fn get_locked(&self, l: &Locked) -> Result<Vec<u8>, String> {
        if let Some(d) = self.cache.read(l.bytes, &l.sha256) { return Ok(d); }
        match self.catalogue.by_id(&l.id) {
            Some(e) if e.sha256 == l.sha256 && e.bytes == l.bytes => self.get(e),
            Some(_) => Err(format!("{} is locked at sha256 {} but this nome's catalogue pins other bytes, and it is not cached", l.id, l.sha256)),
            None => Err(format!("{} is locked but not in this nome's catalogue, and it is not cached", l.id)),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    const SHA_ABC: &str = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad";

    fn row(id: &str, tags: &str) -> String {
        format!("hyphenation\t{id}\t{tags}\tpat\t3\t{SHA_ABC}\tMIT\tship\t1\thttps://example.org/{id}\n")
    }

    #[test]
    fn digest_is_fips_180_4() {
        assert_eq!(sha256_hex(b"abc"), SHA_ABC);
        assert_eq!(sha256_hex(b""), "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
    }

    #[test]
    fn verify_wants_size_and_digest() {
        assert!(verify(b"abc", 3, SHA_ABC).is_ok());
        assert!(verify(b"abd", 3, SHA_ABC).unwrap_err().contains("sha256 mismatch"));
        assert!(verify(b"abcd", 3, SHA_ABC).unwrap_err().contains("size mismatch"));
        assert!(verify(b"ab", 3, SHA_ABC).unwrap_err().contains("size mismatch"));
        assert!(verify(b"abc", 4, SHA_ABC).is_err());
    }

    #[test]
    fn catalogue_refuses_what_it_cannot_pin() {
        assert!(Catalogue::parse(&row("a", "pl")).is_ok());
        for (bad, word) in [
            (row("a", "pl").replace("https://", "http://"), "https"),
            (row("a", "pl").replace(SHA_ABC, &SHA_ABC[1..]), "sha256"),
            (row("a", "pl").replace("\t3\t", "\t0\t"), "size"),
            (row("a", "pl").replace("\tpat\t", "\texe\t"), "format"),
            (row("a", "pl").replace("\tship\t", "\tmaybe\t"), "use"),
            (row("a", "pl").replace("\tMIT\t", "\t\t"), "licence"),
            (row("a", "p l"), "tag"),
            (row("a", "pl") + &row("a", "cy"), "duplicate"),
            (row("a", "pl").replace("https://example.org", "https://u@example.org"), "plain"),
        ] {
            let e = Catalogue::parse(&bad).err().unwrap_or_default();
            assert!(e.contains(word), "{bad:?} -> {e:?}");
        }
    }

    #[test]
    fn lookup_is_rfc_4647_longest_prefix() {
        let c = Catalogue::parse(&(row("pl", "pl") + &row("plx", "plx") + &row("de1901", "de-CH-1901") + &row("no", "no,nb,nn") + &row("pl2", "pl"))).unwrap();
        let id = |t: &str| c.hyphenation_for(t).map(|(e, m)| format!("{}:{m}", e.id));
        assert_eq!(id("pl"), Some("pl:pl".into()));
        assert_eq!(id("PL-pl"), Some("pl:pl".into()));
        assert_eq!(id("plx-a"), Some("plx:plx".into()));
        assert_eq!(id("plz"), None);
        assert_eq!(id("p"), None);
        assert_eq!(id("de-ch-1901"), Some("de1901:de-CH-1901".into()));
        assert_eq!(id("de-CH"), None);
        assert_eq!(id("nb-NO"), Some("no:nb".into()));
        assert_eq!(c.find("no").unwrap().0.id, "no");
        assert_eq!(c.find("nn").unwrap().1, vec!["nn".to_string()]);
        assert!(c.find("klingon").is_err());
    }

    #[test]
    fn lockfile_round_trips_and_refuses() {
        let c = Catalogue::parse(&(row("pl", "pl") + &row("pl2", "pl,pl-PL") + &row("cy", "cy"))).unwrap();
        let mut l = Lock::default();
        l.pin(c.by_id("pl").unwrap(), vec!["pl".into()]);
        l.pin(c.by_id("cy").unwrap(), vec!["cy".into()]);
        let text = l.render();
        let back = Lock::parse(&text).unwrap();
        assert_eq!(back.entries, l.entries);
        // A second dictionary for a locked tag replaces the first.
        l.pin(c.by_id("pl2").unwrap(), vec!["pl".into(), "pl-PL".into()]);
        assert_eq!(l.entries.iter().map(|e| e.id.as_str()).collect::<Vec<_>>(), vec!["cy", "pl2"]);
        assert_eq!(l.hyphenation_for("pl-pl-x").unwrap().id, "pl2");
        assert!(l.hyphenation_for("de").is_none());
        assert!(Lock::parse("hyphenation\tpl\tpl\tpat\t3\tab\n").unwrap_err().contains("not a nome lockfile"));
        for (bad, word) in [
            (text.replace(SHA_ABC, &SHA_ABC.to_uppercase()), "sha256"),
            (text.replace("\tpat\t3\t", "\tpat\t-3\t"), "size"),
            (text.clone() + &text.lines().nth(2).unwrap().to_string(), "twice"),
            (text.replace("\tpat\t", "\t"), "columns"),
        ] {
            let e = Lock::parse(&bad).err().unwrap_or_default();
            assert!(e.contains(word), "{bad:?} -> {e:?}");
        }
    }

    #[test]
    fn cache_read_verifies_and_drops_bad_files() {
        let dir = std::env::temp_dir().join(format!("nome-store-test-{}", std::process::id()));
        let cache = Cache::new(dir.clone());
        fs::create_dir_all(cache.path(SHA_ABC).parent().unwrap()).unwrap();
        fs::write(cache.path(SHA_ABC), b"abc").unwrap();
        assert_eq!(cache.read(3, SHA_ABC), Some(b"abc".to_vec()));
        fs::write(cache.path(SHA_ABC), b"abd").unwrap();
        assert_eq!(cache.read(3, SHA_ABC), None);
        assert!(!cache.has(SHA_ABC), "a corrupt file is removed");
        let _ = fs::remove_dir_all(dir);
    }
}
