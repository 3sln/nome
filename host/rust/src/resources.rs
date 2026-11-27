// The Rust half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls. A registry is a
// map of closures, a cache is owned storage and a denial is a policy, and
// none of the three survives a vocabulary with no allocation and no closures.
// What is shared is underneath: the URL parser and the `data:` decoder are
// kin's, so the four agree about what `../a/b` means against a base before
// they disagree about anything else.
//
// SPEC 5.3's six rules, and where each one is:
//
//   1. an unregistered scheme is a NAMED error         `Outcome::NoResolver`
//   2. network schemes are opt-in                      nothing registers one
//   3. relative URLs resolve against a base            `resolve`
//   4. results are cached by resolved URL for the run  `cache`
//   5. a resolver may DENY, distinct from absence      `Denied` / `Absent`
//   6. reproducibility is the embedder's               documented, not coded
//   7. the PARSED form is cached, not only bytes      `nome.rs`'s sheet table
//   8. a resolver may say NOT YET, and only that      `Deferred`, uncached
//      outcome may be asked again

use std::collections::HashMap;
#[cfg(not(target_arch="wasm32"))]
include!("fontbytes.inc");

/// What a resolver answers, and what `get` answers back.
///
/// DENIAL IS NOT ABSENCE, which is rule 5 and is the reason this is an enum
/// and not an `Option`. "This exists and you may not have it" and "there is
/// nothing here" are different facts about a document, and a pipeline that
/// conflated them could not tell a permissions bug from a typo.
#[derive(Clone, Debug)]
pub enum Outcome {
    Found(Vec<u8>),
    /// There is nothing at this URL.
    Absent,
    /// There is something, and policy says no. `why` is for the report.
    Denied(String),
    /// The resolver tried and failed -- an I/O error, a malformed `data:`.
    Failed(String),
    /// No resolver is registered for this scheme (rule 1).
    NoResolver(String),
    /// The URL itself will not parse.
    BadUrl(String),
    /// NO ANSWER YET (rule 8). The host has not finished, which is a fact about
    /// the HOST and not about the resource -- so this is the one outcome that may
    /// be asked again, and the one outcome the cache does not keep.
    ///
    /// A HOST THAT CAN BLOCK NEVER PRODUCES IT. This arm waits on its own future
    /// inside the resolver and answers bytes; the variant exists because a
    /// resolver is called synchronously from inside the resolve phase and one
    /// target cannot block there (SPEC §2.0.3). It is on the Outcome rather than
    /// on a separate channel because the resolve phase has exactly one place it
    /// learns what it may have, and two places would be two chances to disagree.
    Deferred,
}

impl Outcome {
    pub fn kind(&self) -> i32 {
        match self {
            Outcome::Found(_) => 0,
            Outcome::Absent => 1,
            Outcome::Denied(_) => 2,
            Outcome::Failed(_) => 3,
            Outcome::NoResolver(_) => 4,
            Outcome::BadUrl(_) => 5,
            Outcome::Deferred => 6,
        }
    }
    pub fn len(&self) -> i32 {
        match self {
            Outcome::Found(b) => b.len() as i32,
            _ => -1,
        }
    }
}

pub type Resolver = Box<dyn Fn(&str) -> Outcome>;

/// Stock resolvers are never registered implicitly. Timeouts are milliseconds.
#[derive(Clone)]
pub struct HttpOptions {
    pub allow_hosts: Vec<String>, pub max_bytes: i32, pub timeout: i32,
    pub max_redirects: i32, pub deny_private_addrs: bool,
}
impl Default for HttpOptions {
    fn default() -> Self { Self { allow_hosts: Vec::new(), max_bytes: crate::nome::resolverpolicy::sp_default(0),
        timeout: crate::nome::resolverpolicy::sp_default(1), max_redirects: crate::nome::resolverpolicy::sp_default(2), deny_private_addrs: true } }
}
pub fn files(root: &str, extensions: &[&str]) -> Resolver {
    let mut ext=extensions.join("\n");if !extensions.is_empty() && ext.is_empty(){ext.push('\n');}
    stock(root.to_owned(), ext, HttpOptions::default(), 1)
}
pub fn http(options: HttpOptions) -> Resolver {
    stock(String::new(), String::new(), options, 0)
}
fn stock_text(s: &mut crate::port::Cells, slot: i32) -> String {
    let mut b=Vec::new(); crate::nome::resolverpolicy::sp_text(s,slot,&mut b);
    String::from_utf8(b).unwrap_or_default()
}
#[cfg(not(target_arch="wasm32"))]
fn canonical_candidate(path:&std::path::Path,depth:u32)->std::io::Result<std::path::PathBuf> {
    if depth>64 {return Err(std::io::Error::other("too many filesystem links"));}
    match std::fs::canonicalize(path) {
        Ok(p)=>Ok(p),
        Err(e) if e.kind()==std::io::ErrorKind::NotFound => {
            if let Ok(target)=std::fs::read_link(path) {
                let target=if target.is_absolute(){target}else{path.parent().unwrap_or(std::path::Path::new("/")).join(target)};
                return canonical_candidate(&target,depth+1);
            }
            let parent=path.parent().ok_or(e)?;
            Ok(canonical_candidate(parent,depth+1)?.join(path.file_name().unwrap_or_default()))
        },Err(e)=>Err(e),
    }
}
fn stock(root: String, extensions: String, options: HttpOptions, mode: i32) -> Resolver {
    #[cfg(not(target_arch="wasm32"))]
    let root_fact=std::cell::OnceCell::new();
    let mut allow=options.allow_hosts.join("\n");if !options.allow_hosts.is_empty() && allow.is_empty(){allow.push('\n');}
    Box::new(move |u| {
        use crate::nome::resolverpolicy as sp;
        let mut s=crate::port::Cells::new();
        sp::sp_init(&mut s,u.as_bytes(),root.as_bytes(),allow.as_bytes(),
            extensions.as_bytes(),options.max_bytes,options.timeout,options.max_redirects,
            if options.deny_private_addrs {1} else {0},mode);
        let mut body=Vec::new();
        #[cfg(not(target_arch="wasm32"))]
        {
            use std::io::Read;
            use std::net::ToSocketAddrs;
            let started=std::time::Instant::now();
            while crate::port::cells_at(&s,0)!=0 {
                let elapsed=started.elapsed().as_millis() as i64;
                let remaining=options.timeout as i64-elapsed;
                if remaining<=0 {sp::sp_apply(&mut s,7,&[],0);break;}
                let action=crate::port::cells_at(&s,0);
                body.clear();
                let mut reply=Vec::new(); let mut status=0;
                let io: std::io::Result<()> = (|| {
                    match action {
                        1|2 => {
                            let path=stock_text(&mut s,if action==1 {12} else {24});
                            let real=if action==1 {match root_fact.get_or_init(||std::fs::canonicalize(&root)) {Ok(path)=>path.clone(),Err(e)=>return Err(std::io::Error::new(e.kind(),e.to_string()))}}else{canonical_candidate(std::path::Path::new(&path),0)?};
                            reply=real.to_string_lossy().as_bytes().to_vec();
                        },
                        3 => {
                            std::fs::File::open(stock_text(&mut s,24))?
                                .take(options.max_bytes as u64+1).read_to_end(&mut body)?;
                        },
                        4 => {
                            let host=stock_text(&mut s,20).trim_matches(&['[',']'][..]).to_owned();
                            let (tx,rx)=std::sync::mpsc::sync_channel(1);
                            std::thread::spawn(move || {let _=tx.send((host.as_str(),0).to_socket_addrs().map(|it|it.collect::<Vec<_>>()));});
                            match rx.recv_timeout(std::time::Duration::from_millis(remaining as u64)) {
                                Ok(Ok(ips)) => for ip in ips {reply.extend_from_slice(&match ip.ip() {
                                    std::net::IpAddr::V4(v)=>v.to_ipv6_mapped().octets(), std::net::IpAddr::V6(v)=>v.octets() });},
                                Ok(Err(e)) => return Err(e),
                                Err(_) => status=7,
                            }
                        },
                        5 => {
                            let mut packed=Vec::new(); sp::sp_text(&mut s,26,&mut packed);
                            let mut octets=[0u8;16]; octets.copy_from_slice(&packed[..16]);
                            let ip=std::net::Ipv6Addr::from(octets);
                            let address=match ip.to_ipv4_mapped() {Some(v)=>v.to_string(),None=>format!("[{}]",ip)};
                            let url=stock_text(&mut s,10);let host=stock_text(&mut s,20);
                            // curl is transport I/O only: no redirects, proxies, DNS,
                            // cookies or decompression; kin approves the pinned peer.
                            let port=crate::port::cells_at(&s,30);
                            static NEXT: std::sync::atomic::AtomicU64=std::sync::atomic::AtomicU64::new(0);
                            let work=std::env::temp_dir().join(format!("nome-http-{}-{}",std::process::id(),NEXT.fetch_add(1,std::sync::atomic::Ordering::Relaxed)));
                            let mut directory=std::fs::DirBuilder::new();
                            #[cfg(unix)] {use std::os::unix::fs::DirBuilderExt;directory.mode(0o700);}
                            directory.create(&work)?;
                            struct Temp(std::path::PathBuf);impl Drop for Temp {fn drop(&mut self){let _=std::fs::remove_dir_all(&self.0);}}
                            let _temp=Temp(work.clone()); let headers=work.join("headers");let output=work.join("body");
                            let result=std::process::Command::new("curl").args(["--disable","--silent","--show-error","--noproxy","*","--proto","=http,https",
                                "--max-time",&format!("{:.3}",remaining as f64/1000.0),"--max-filesize",&options.max_bytes.to_string(),
                                "--resolve",&format!("{}:{}:{}",host,port,address),"--dump-header"])
                                .arg(&headers).arg("--output").arg(&output).arg("--").arg(&url).output()?;
                            match result.status.code() {
                                Some(0) => {
                                    std::fs::File::open(output)?.take(options.max_bytes as u64+1).read_to_end(&mut body)?;
                                    let header=std::fs::read_to_string(headers)?;
                                    let code=header.lines().filter(|l|l.starts_with("HTTP/")).last().and_then(|l|l.split_whitespace().nth(1)).and_then(|c|c.parse::<i32>().ok()).unwrap_or(0);
                                    let location=header.lines().filter_map(|l|l.split_once(':')).find(|(k,_)|k.eq_ignore_ascii_case("location")).map(|(_,v)|v.trim()).unwrap_or("");
                                    sp::sp_http(&mut s,code,location.as_bytes(),body.len() as i32);
                                },
                                Some(28)=>status=7,Some(63)=>status=8,_=>status=3,
                            }
                        },_=>{},
                    }
                    Ok(())
                })();
                if let Err(e)=io {status=if action<=3 {match e.kind() {std::io::ErrorKind::NotFound=>1,std::io::ErrorKind::PermissionDenied=>2,_=>3}}else{3};}
                if started.elapsed().as_millis()>=options.timeout as u128 {status=7;}
                if action!=5 || status!=0 {sp::sp_apply(&mut s,status,&reply,body.len() as i32);}
            }
        }
        #[cfg(target_arch="wasm32")]
        sp::sp_apply(&mut s,2,&[],0); // SDK drives the same machine asynchronously.
        let mut message=Vec::new(); let reason=crate::port::cells_at(&s,2);
        sp::sp_message(reason,&mut message);let message=String::from_utf8(message).unwrap_or_default();
        match crate::port::cells_at(&s,1) {0=>Outcome::Found(body),1=>Outcome::Absent,2=>Outcome::Denied(message),_=>Outcome::Failed(message)}
    })
}

pub struct Resources {
    budget:std::rc::Rc<std::cell::RefCell<crate::port::Cells>>,
    base: String,
    resolvers: HashMap<String, Resolver>,
    cache: HashMap<String, Outcome>,
    /// How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    /// Resolution is where every byte enters, so it is where the bound is.
    bytes: i64,
    /// How many times a resolver was actually called, which is how the gate
    /// sees the cache working rather than taking its word for it.
    pub calls: i32,
    /// The bundled faces this registry has charged (R1), a bit each: a face
    /// is charged once however often it is asked, as the cache does for a URL.
    bundled_charged: u64,
}

/// R1 (D1286): EACH EMBEDDED FACE IS CHECKED ONCE A PROCESS AND SHARED. The
/// bytes are linked into the binary and cannot change, so the first use of a
/// face runs kin's `bf-check` and every later document borrows the same
/// verified bytes -- D1195 copied and checked all of them for each document.
/// A face that fails is never marked, so every use of it refuses.
#[cfg(not(target_arch="wasm32"))]
pub fn bundled_font(id: i32) -> &'static [u8] {
    static OK: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
    let b = bundled_bytes(id);
    let bit = 1u64 << ((id as u32) & 63);
    if OK.load(std::sync::atomic::Ordering::Acquire) & bit == 0 {
        if crate::nome::bundledfonts::bf_check(id, b) != 1 { panic!("bundled-font-integrity"); }
        OK.fetch_or(bit, std::sync::atomic::Ordering::AcqRel);
    }
    b
}

impl Resources {
    /// `base` is the config's base URL, or "" for none.
    pub fn new(base: &str) -> Resources {
        Resources {
            budget:std::rc::Rc::new(std::cell::RefCell::new(crate::port::Cells::new())),
            base: base.to_string(),
            resolvers: HashMap::new(),
            cache: HashMap::new(),
            bytes: 0,
            calls: 0,
            bundled_charged: 0,
        }
    }

    /// A `nome-font:` URL's embedded bytes, borrowed and charged as `get`
    /// charges them (R1); `None` for anything else, and always in wasm, whose
    /// bundled faces arrive through its resolver.
    pub fn bundled(&mut self, reference: &str) -> Option<&'static [u8]> {
        #[cfg(target_arch="wasm32")] { let _ = reference; return None; }
        #[cfg(not(target_arch="wasm32"))] {
            let (url, scheme) = self.resolve(reference)?;
            if scheme != "nome-font" { return None; }
            let id = crate::nome::bundledfonts::bf_id(url.as_bytes());
            if id < 0 || id >= crate::nome::bundledfonts::bf_count() { return None; }
            let b = bundled_font(id);
            let bit = 1u64 << ((id as u32) & 63);
            if self.bundled_charged & bit == 0 {
                self.bundled_charged |= bit;
                self.bytes=crate::nome::resourcepolicy::rr_charge(self.bytes,b.len() as i64,0,0,&mut self.budget.borrow_mut());crate::nome::resourcepolicy::rr_budget(self.bytes);
            }
            Some(b)
        }
    }

    /// `config.resolver("org", …)`, which is SPEC 5.3's own spelling.
    pub fn resolver(&mut self, scheme: &str, f: Resolver) {
        self.resolvers.insert(scheme.to_string(), f);
    }

    /// The absolute form of `reference`, and its scheme.
    ///
    /// RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference
    /// inside an `org://` document stays inside that scheme, which is rule 3
    /// and is not something four hand-written joins would agree about.
    pub fn resolve(&self, reference: &str) -> Option<(String, String)> {
        self.resolve_against(&self.base, reference)
    }

    /// The same, against a base the caller names.
    ///
    /// A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
    /// document -- css-values §4.2 -- so `background-image: url(cat.png)`
    /// written in `css/theme.css` means `css/cat.png` however deep the
    /// document sits. Nothing else needs this: a `<link href>` and an
    /// `<img src>` are written in the document and resolve against its base,
    /// which is what `resolve` is.
    pub fn resolve_against(&self,base:&str,reference:&str)->Option<(String,String)> {
        let mut url=Vec::new();let mut scheme=Vec::new();
        if crate::nome::resolverpolicy::sp_resolve(base.as_bytes(),reference.as_bytes(),&mut url,&mut scheme)==0 {return None;}
        Some((String::from_utf8(url).unwrap(),String::from_utf8(scheme).unwrap()))
    }

    /// Resolve, dispatch, cache.
    pub fn get(&mut self, reference: &str) -> Outcome {
        let (url, scheme) = match self.resolve(reference) {
            Some(p) => p,
            None => return Outcome::BadUrl(format!(
                "`{}` is not a URL, and is not a reference that resolves \
                 against `{}` either.", reference, self.base)),
        };
        // `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the
        // URL, so there is no resolver to look up and nothing to cache -- the
        // URL is already the storage, and a second copy in the cache would
        // double what a large inline image costs.
        if scheme == "data" {
            return self.decode_data(&url);
        }
        if let Some(hit) = self.cache.get(&url) {
            return hit.clone();
        }
        if scheme == "nome-system" {
            let mut b=Vec::new();let out=if crate::nome::systemfonts::sf_load(url.as_bytes(),&mut b)==1 {self.charge(Outcome::Found(b),0)}else{Outcome::Absent};
            self.cache.insert(url,out.clone());return out;
        }
        if scheme == "nome-font" && crate::nome::bundledfonts::bf_id(url.as_bytes()) < 0 { return Outcome::Absent; }
        // An optional pack's face (B9) is the embedder's registered bytes or
        // nothing: with no `nome-font` resolver the pack was never registered.
        if scheme == "nome-font" && crate::nome::bundledfonts::bf_id(url.as_bytes()) >= crate::nome::bundledfonts::bf_count() && !self.resolvers.contains_key("nome-font") { return Outcome::Absent; }
        #[cfg(not(target_arch="wasm32"))]
        if scheme == "nome-font" && crate::nome::bundledfonts::bf_id(url.as_bytes()) < crate::nome::bundledfonts::bf_count() {
            let id = crate::nome::bundledfonts::bf_id(url.as_bytes());
            if id < 0 { return Outcome::Absent; }
            let b = bundled_font(id);
            let out = self.charge(Outcome::Found(b.to_vec()),0);
            self.cache.insert(url,out.clone());
            return out;
        }
        let out = match self.resolvers.get(&scheme) {
            None => Outcome::NoResolver(format!(
                "no resolver is registered for the `{}:` scheme in `{}` -- \
                 register one, or correct the URL. A scheme nome does not \
                 know is an error rather than an empty resource.", scheme, url)),
            Some(f) => {
                // Bundled and pack faces are bytes, not external fetches.
                #[cfg(target_arch="wasm32")] { self.calls += 1; }
                #[cfg(not(target_arch="wasm32"))] { if scheme != "nome-font" { self.calls += 1; } }
                f(&url)
            }
        };
        if scheme == "nome-font" {
            if let Outcome::Found(ref b) = out {
                if crate::nome::bundledfonts::bf_check(crate::nome::bundledfonts::bf_id(url.as_bytes()),b) != 1 { panic!("bundled-font-integrity"); }
            }
        }
        let out = self.charge(out,if scheme=="nome-font" {0} else {1});
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice" -- a cache that only remembered successes
        // would make a denial depend on how many times it was asked.
        // AND `Deferred` IS THE SECOND ONE IT DOES NOT KEEP, for the same
        // underlying reason `NoResolver` is the first: neither is a fact about the
        // resource. Caching "not yet" would make it permanent, which is the
        // opposite of what it says. Rule 8.
        if crate::nome::resourcepolicy::rr_cacheable(out.kind()) == 1 {
            self.cache.insert(url, out.clone());
        }
        out
    }

/// The running total of resource bytes this registry has charged.
    ///
    /// READ AND SEEDED BY THE CALLER, because SPEC §5.5 says the total is the
    /// DOCUMENT'S and a document may build more than one registry: the resolve
    /// phase can run in rounds and `ctx.resource` builds one of its own. A bound
    /// that reset per registry would not be a bound.
    pub fn charged(&self) -> i64 {
        self.bytes
    }

    /// Start from a total already charged elsewhere. See `charged`.
    pub fn charge_from(&mut self, already: i64) {
        self.bytes = already;
    }

    /// The byte limits of SPEC 5.5, enforced where every byte enters.
    /// TWO BOUNDS AND NOT ONE. A hundred-megabyte font inside a
    /// sixty-four-megabyte budget should say which RESOURCE was too big, not
    /// that the document was -- so the per-resource bound is checked first
    /// and names itself, and the run's total is what a thousand small ones
    /// trip.
    pub fn budget_from(&mut self,b:std::rc::Rc<std::cell::RefCell<crate::port::Cells>>) {self.budget=b;}
    fn charge(&mut self,out:Outcome,fetch:i32) -> Outcome {
        self.bytes=crate::nome::resourcepolicy::rr_charge(self.bytes,out.len() as i64,out.kind(),fetch,&mut self.budget.borrow_mut());crate::nome::resourcepolicy::rr_budget(self.bytes);out
    }

    fn decode_data(&mut self,u:&str)->Outcome {
        let mut bytes=Vec::new();if crate::nome::resolverpolicy::sp_data(u.as_bytes(),&mut bytes)==0 {return Outcome::Failed(format!("`{}` is not a readable data: URL",u));}
        self.charge(Outcome::Found(bytes),0)
    }
}
