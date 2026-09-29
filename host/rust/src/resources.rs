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

pub struct Resources {
    base: String,
    resolvers: HashMap<String, Resolver>,
    cache: HashMap<String, Outcome>,
    /// How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    /// Resolution is where every byte enters, so it is where the bound is.
    bytes: i64,
    /// How many times a resolver was actually called, which is how the gate
    /// sees the cache working rather than taking its word for it.
    pub calls: i32,
}

impl Resources {
    /// `base` is the config's base URL, or "" for none.
    pub fn new(base: &str) -> Resources {
        Resources {
            base: base.to_string(),
            resolvers: HashMap::new(),
            cache: HashMap::new(),
            bytes: 0,
            calls: 0,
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
    pub fn resolve_against(&self, base: &str, reference: &str)
                           -> Option<(String, String)> {
        use crate::nome::url;
        let mut out = crate::port::Cells::new();
        let mut recs = crate::port::Cells::new();
        let mut tmp = crate::port::Cells::new();
        let mut input = crate::port::Cells::new();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        let mut i1 = crate::port::Cells::new();
        let mut i2 = crate::port::Cells::new();
        let mut i3 = crate::port::Cells::new();
        let mut i4 = crate::port::Cells::new();
        let mut i5 = crate::port::Cells::new();
        let mut base_rec: i32 = -1;
        if !base.is_empty() {
            let at = crate::port::cells_len(&input);
            let n = url::clean(&mut input, base.as_bytes(), 0,
                               base.len() as i32);
            let r = url::parse(&mut out, &mut recs, &mut tmp, &mut input,
                               at, at + n, -1, &mut i1, &mut i2, &mut i3, &mut i4, &mut i5);
            if url::field(&mut recs, r, url::uf_valid()) == 1 {
                base_rec = r;
            }
        }
        let at = crate::port::cells_len(&input);
        let n = url::clean(&mut input, reference.as_bytes(), 0, reference.len() as i32);
        let r = url::parse(&mut out, &mut recs, &mut tmp, &mut input, at, at + n,
                           base_rec, &mut i1, &mut i2, &mut i3, &mut i4, &mut i5);
        if url::field(&mut recs, r, url::uf_valid()) == 0 {
            return None;
        }
        let sat = url::field(&mut recs, r, url::uf_scheme_at());
        let sn = url::field(&mut recs, r, url::uf_scheme_span());
        let scheme = text_of(&out, sat, sn);
        let mut sink = crate::port::Cells::new();
        url::serialize(&mut sink, &mut out, &mut recs, r);
        let n2 = crate::port::cells_len(&sink);
        Some((text_of(&sink, 0, n2), scheme))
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
        let out = match self.resolvers.get(&scheme) {
            None => Outcome::NoResolver(format!(
                "no resolver is registered for the `{}:` scheme in `{}` -- \
                 register one, or correct the URL. A scheme nome does not \
                 know is an error rather than an empty resource.", scheme, url)),
            Some(f) => {
                self.calls += 1;
                f(&url)
            }
        };
        let out = self.charge(out);
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice" -- a cache that only remembered successes
        // would make a denial depend on how many times it was asked.
        // AND `Deferred` IS THE SECOND ONE IT DOES NOT KEEP, for the same
        // underlying reason `NoResolver` is the first: neither is a fact about the
        // resource. Caching "not yet" would make it permanent, which is the
        // opposite of what it says. Rule 8.
        if !matches!(out, Outcome::NoResolver(_) | Outcome::Deferred) {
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
    fn charge(&mut self, out: Outcome) -> Outcome {
        if let Outcome::Found(ref b) = out {
            let n = b.len() as i64;
            if n > crate::port::limit_of(crate::nome::limits::lk_resource()) as i64 {
                crate::port::limit_breach(crate::nome::limits::lk_resource(),
                                          n.min(i32::MAX as i64) as i32);
            }
            self.bytes += n;
            if self.bytes > crate::port::limit_of(crate::nome::limits::lk_bytes()) as i64 {
                crate::port::limit_breach(crate::nome::limits::lk_bytes(),
                                          self.bytes.min(i32::MAX as i64) as i32);
            }
        }
        out
    }

    fn decode_data(&mut self, u: &str) -> Outcome {
        use crate::nome::{dataurl, url};
        let mut out = crate::port::Cells::new();
        let mut recs = crate::port::Cells::new();
        let mut tmp = crate::port::Cells::new();
        let mut input = crate::port::Cells::new();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
        // cannot allocate for itself.
        let mut i1 = crate::port::Cells::new();
        let mut i2 = crate::port::Cells::new();
        let mut i3 = crate::port::Cells::new();
        let mut i4 = crate::port::Cells::new();
        let mut i5 = crate::port::Cells::new();
        let n = url::clean(&mut input, u.as_bytes(), 0, u.len() as i32);
        let r = url::parse(&mut out, &mut recs, &mut tmp, &mut input, 0, n, -1, &mut i1, &mut i2, &mut i3, &mut i4, &mut i5);
        let mut mt = crate::port::Cells::new();
        let mut ps = crate::port::Cells::new();
        let mut body = crate::port::Cells::new();
        let mut text = crate::port::Cells::new();
        let m = dataurl::process(&mut out, &mut mt, &mut ps, &mut body,
                                 &mut text, &mut recs, r);
        if m < 0 {
            return Outcome::Failed(format!("`{}` is not a readable data: URL", u));
        }
        let mut bytes = Vec::new();
        for i in 0..crate::port::cells_len(&body) {
            bytes.push(crate::port::cells_at(&body, i) as u8);
        }
        self.charge(Outcome::Found(bytes))
    }
}

fn text_of(c: &crate::port::Cells, at: i32, span: i32) -> String {
    let mut s = String::new();
    for i in at..at + span {
        s.push(crate::port::cells_at(c, i) as u8 as char);
    }
    s
}
