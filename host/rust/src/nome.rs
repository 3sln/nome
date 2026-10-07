//! The embedder-facing API: SPEC §8's `Engine`, its `Config`, and the
//! `Document` that stage 1 produces.
//!
//! THE SAME SHAPE AS THE GO HALF, allowing for spelling, and that is not a
//! nicety: SPEC §9.1's gate ships one source to both and compares the
//! serialized `Document` byte for byte, which is only a test of nome if the
//! two layers do the same things in the same order. Where one has a comment
//! explaining a decision, the other has the same decision and points at it
//! rather than restating it.
//!
//! WHAT IS HERE THAT IS NOT IN KIN is the list `host/go/nome/nome.go` gives:
//! the expansion loop (D190), the expander registry, the stylesheet walk
//! (D208), and the ports (SPEC §5.2).

use std::collections::HashMap;
use std::rc::Rc;

use crate::nome::annot;
use crate::nome::bundle;
use crate::nome::boxtree;
use crate::nome::intrinsic;
use crate::nome::breaks;
use crate::nome::casemap;
use crate::nome::adjoin;
use crate::nome::blocklayout;
use crate::nome::background;
use crate::nome::clip;
use crate::nome::radius;
use crate::nome::border;
use crate::nome::objectfit;
use crate::nome::linebox;
use crate::nome::fragment;
use crate::nome::lu;
use crate::nome::round;
use crate::nome::bookmark;
use crate::nome::link;
use crate::nome::gridtemplate;
use crate::nome::flexmain;
use crate::nome::flexcross;
use crate::nome::positioned;
use crate::nome::settle;
use crate::nome::para;
use crate::nome::script;
use crate::nome::bidi;
use crate::nome::pdfdl;
use crate::nome::pagectx;
use crate::nome::shape;
use crate::nome::sizing;
use crate::nome::geom;
use crate::nome::cascade;
use crate::nome::computed;
use crate::nome::contentlist;
use crate::nome::stringset;
use crate::nome::display;
use crate::nome::multicol;
use crate::nome::pagecol;
use crate::nome::displaylist;
use crate::nome::dlbuild;
use crate::nome::paint;
use crate::nome::conds;
use crate::nome::counters;
use crate::nome::counterstyle;
use crate::nome::cmap;
use crate::nome::csstokens;
use crate::nome::urange;
use crate::nome::fontmatch;
use crate::nome::fontpick;
use crate::nome::pdfwrite;
use crate::nome::cssvalues;
use crate::nome::exclusion;
use crate::nome::custom;
use crate::nome::docurl;
use crate::nome::dom;
use crate::nome::fontface;
use crate::nome::imageset;
use crate::nome::expand;
use crate::nome::jpeg;
use crate::nome::layers;
use crate::nome::logical;
use crate::nome::lines;
use crate::nome::marker;
use crate::nome::media;
use crate::nome::metrics;
use crate::nome::pngread;
use crate::nome::propname;
use crate::nome::registry;
use crate::nome::selectors;
use crate::nome::sheet;
use crate::nome::shorthand;
use crate::nome::slots;
use crate::nome::srcset;
use crate::nome::supports;
use crate::nome::tags;
use crate::nome::tree;
use crate::nome::url;
use crate::nome::ua;
use crate::nome::values;
use crate::nome::wm;
use crate::nome::woff;
use crate::port;
use crate::resources;

/// What an expander gives back. Any part may be empty.
#[derive(Default, Clone)]
pub struct Answer {
    /// The shadow root's HTML, or empty to decline one. A declined shadow
    /// root is not a failure — the element's light children render.
    pub shadow: String,
    /// Replaces the element's light children, or empty to leave them.
    pub children: String,
    /// The payload written into the element's `nome:expanded` annotation.
    pub state: String,
}

/// What an expander may ask about the element it is expanding. A narrow
/// window by design: an expander that could reach anything could depend on
/// anything, and SPEC §7 needs expansion to be a pure function of what it
/// was given.
/// AND IT REACHES THE DOCUMENT NOW, which it did not until P7.5. The element, its
/// tag and its attributes were all it carried, so SPEC §2.0.2's other five
/// operations -- `document`, `state`, `expand`, `acquire`, `release` -- had nowhere
/// to live: `host/api-differences.txt` listed four of them, `Document::acquire` was
/// reachable by an embedder and not by an expander, and `ReleaseGuard` swept a list
/// nothing could add to. Three parked findings pointed here.
///
/// WHAT IT TOOK WAS TWO REBORROWS AND A SIGNATURE CHANGE. `Expander` is
/// `fn(&mut Context)` now, and a `Context` borrows the document and the driver for
/// exactly as long as the call: the fixpoint loop lends both, the expander answers,
/// the context is dropped, and the loop goes on using them. What the borrow checker
/// makes hard is holding that borrow in a value which OUTLIVES the call -- which is
/// a thing no binding wants.
pub struct Context<'a> {
    /// THE ENGINE TOO, because `ctx.expand` runs another expander and the table of
    /// them is the engine's -- and because making a caller pass it back in would be
    /// a parameter Go's binding does not have. Go's `Context` reaches it through the
    /// run; this reaches it directly.
    e: &'a Engine,
    d: &'a mut Document,
    dr: &'a mut Driver,
    el: i32,
}

impl<'a> Context<'a> {
    pub fn element(&self) -> i32 {
        self.el
    }

    pub fn tag_name(&mut self) -> String {
        self.d.tag_name(self.el)
    }

    pub fn attr(&mut self, name: &str) -> String {
        self.d.attr(self.el, name)
    }

    /// The document being expanded. AVAILABLE MID-EXPANSION AND THAT IS THE POINT:
    /// `expand` has not returned yet, so an expander has no other way to reach the
    /// tree it is part of -- and `ctx.expand(node)` takes a node, which has to come
    /// from somewhere.
    pub fn document(&mut self) -> &mut Document {
        self.d
    }

    /// Whether the CALLER is still in the tree. False means stop: anything computed
    /// now is discarded, and that is a rule rather than a courtesy (SPEC §2.0.2).
    pub fn live(&mut self) -> bool {
        self.d.live(self.el) == 1
    }

    /// Another element's recorded state, and whether it HAS one. ABSENT IS NOT
    /// EMPTY, which the annotation is careful about and so is this.
    pub fn state(&mut self, node: i32) -> (String, bool) {
        (self.d.expanded_state(node), self.d.expanded(node) == 2)
    }

    /// Reads a resource through the registry -- SPEC §2.0.2's fourth point, which is
    /// a correctness rule and not a convenience: anything an expander needs comes
    /// through the context "so that caching and determinism hold".
    pub fn resource(&mut self, reference: &str) -> Option<Vec<u8>> {
        match self.d.resource(reference) {
            resources::Outcome::Found(b) => Some(b),
            _ => None,
        }
    }

    /// Obtains something from the provider -- SPEC §2.0.2.
    pub fn acquire(&mut self, key: &str, options: Option<Thing>) -> Option<Thing> {
        self.d.acquire(key, options)
    }

    /// Gives one back early. A second release is a no-op.
    pub fn release(&mut self, thing: &Thing) {
        self.d.release(thing)
    }

    /// `ctx.expand(node)`: ANOTHER ELEMENT EXPANDED TO COMPLETION BEFORE THIS ONE
    /// RESUMES (SPEC §2.0.2), so that what this expander then reads is finished
    /// rather than half-built.
    ///
    /// FORCED A STEP AT A TIME, because `xd-force` names ONE element -- the
    /// outermost still waiting -- so the chain above the target runs one element per
    /// turn. A CYCLE IS REFUSED rather than broken: breaking one arbitrarily, or
    /// answering "already expanded", would make the output depend on which element
    /// the traversal reached first, which is what SPEC §7 cannot allow.
    pub fn expand(&mut self, node: i32) -> Result {
        let mut r = Result {
            outcome: Outcome::Expanded,
            state: String::new(),
            has_state: false,
            live: self.live(),
        };
        if self.d.is_custom(node) != 1 {
            r.outcome = Outcome::NotCustom;
            return r;
        }
        if self.dr.has_expander(self.d, node) != 1 {
            r.outcome = Outcome::NoExpander;
            let (st, has) = self.state(node);
            r.state = st;
            r.has_state = has;
            return r;
        }
        if self.dr.pending(self.d, node) != 1 {
            r.outcome = Outcome::AlreadyExpanded;
            let (st, has) = self.state(node);
            r.state = st;
            r.has_state = has;
            return r;
        }
        while self.dr.pending(self.d, node) == 1 {
            let want = self.dr.force(self.d, node);
            if want == expand::xd_cycle() {
                panic!("`{}` is already being expanded, and a cycle is refused \
                        rather than broken: which element a traversal reached \
                        first would otherwise decide the document.",
                       self.d.tag_name(node));
            }
            if want < 0 {
                break;
            }
            self.e.step(self.d, self.dr, want);
        }
        r.live = self.live();
        let (st, has) = self.state(node);
        r.state = st;
        r.has_state = has;
        r
    }
}

/// What `ctx.expand` answers about the element it was asked for.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Outcome {
    /// It was waiting, and it has now run.
    Expanded,
    /// It had run before this call, in this run or an earlier one.
    AlreadyExpanded,
    /// A custom element name with nothing registered for it.
    NoExpander,
    /// Not a custom element name at all (HTML's `PCENChar`).
    NotCustom,
}

impl Outcome {
    pub fn name(&self) -> &'static str {
        match self {
            Outcome::Expanded => "expanded",
            Outcome::AlreadyExpanded => "already-expanded",
            Outcome::NoExpander => "no-expander",
            Outcome::NotCustom => "not-custom",
        }
    }
}

/// A RESULT AND NOT A VALUE, because the interesting answer is often that the
/// CALLER is gone -- SPEC §2.0.2's `{ outcome, state, live }`.
pub struct Result {
    pub outcome: Outcome,
    /// The callee's recorded state. ABSENT IS NOT EMPTY, so `has_state` is the first
    /// question and the string alone cannot say.
    pub state: String,
    pub has_state: bool,
    /// Whether the CALLER is still in the tree. False means stop.
    pub live: bool,
}

/// AN `Rc` AND NOT A BARE `fn` POINTER, and the difference is capability rather
/// than spelling: a `fn` pointer captures NOTHING, so a Rust expander could not be
/// written against anything it was configured with -- no table, no connection, no
/// `user` pointer. Go's is a closure, Java's and C#'s are objects, and this was the
/// one binding where an expander had to be a top-level function. The C SDK is what
/// made it impossible to ignore: a C callback carries `void *user` and there was
/// nowhere to put it. `Rc` for the reason the resolvers use one -- a config is
/// copied, and a boxed closure cannot be.
pub type Expander = Rc<dyn Fn(&mut Context) -> Answer>;

/// THE EXPANSION LOOP, AS A VALUE A HOST CAN STEP.
///
/// SPEC §2.0.3's correction: the core interface is a STATE MACHINE and not a
/// continuation, so kin holds the order, the cycle check and the two counters
/// while the HOST holds the loop. `Engine::expand` steps it to the end in one
/// call, which is what a host that can block should do. The WASM binding steps
/// it from JavaScript and awaits in between, which is the whole reason the
/// machine is a value at all.
///
/// `next` names the element and `apply` gives it its answer. Nothing else is
/// exposed, because nothing else is the host's: the ORDER is kin's, and a host
/// that could choose the next element could break §7's fixpoint.
pub struct Driver {
    reg: port::Cells,
    was: port::Cells,
    state: port::Cells,
    /// The tags this run has already written into `was` -- see `record`.
    recorded: Vec<String>,
}

impl Driver {
    /// The next element to expand, or a negative number when there is none:
    /// `expand::xd_cycle()` for a cycle, and -1 for a fixpoint reached.
    pub fn next(&mut self, d: &mut Document) -> i32 {
        expand::xd_next(&mut self.state, &mut self.reg, &mut self.was,
                        &mut d.nodes, &mut d.text)
    }

    /// The answer for the element `next` named.
    ///
    /// THE FLAGS ARE DERIVED FROM THE ANSWER AND NOT PASSED IN, which is the one
    /// thing this hides on purpose: `xa-shadow`, `xa-children` and `xa-state`
    /// say WHICH PARTS the expander answered, and an empty part is a part not
    /// answered (SPEC §2.0.1 — a declined shadow root is not a failure). A host
    /// that passed the flags itself would be a host that could say "a shadow
    /// root, and here is nothing", which means something different.
    pub fn apply(&mut self, d: &mut Document, el: i32, shadow: &[u8],
                 children: &[u8], state: &[u8]) {
        let mut flags = 0;
        if !shadow.is_empty() {
            flags |= expand::xa_shadow();
        }
        if !children.is_empty() {
            flags |= expand::xa_children();
        }
        if !state.is_empty() {
            flags |= expand::xa_state();
        }
        self.record(d, el);
        expand::xd_apply(
            &mut self.state,
            &mut d.nodes,
            &mut d.attrs,
            &mut d.text,
            &mut port::Cells::new(),
            &mut port::Cells::new(),
            &mut port::Cells::new(),
            &mut port::Cells::new(),
            &mut port::Cells::new(),
            el,
            flags,
            shadow,
            children,
            state,
        );
    }

    /// Says that this run has expanded a tag, so the document's record of what it
    /// was expanded under now names that tag with THIS engine's token.
    ///
    /// WITHOUT THIS THE FIXPOINT NEVER ENDS, and the expansion budget is what says
    /// so. `xd-next` compares the document's RECORDED token against the registered
    /// one, the token is document-global rather than per element (SPEC §2.0.1 says
    /// why), and an element THIS run has just expanded is otherwise
    /// indistinguishable from one an older run left stale. So the run rewrites the
    /// record as it goes, which is what it means for this engine to be the one that
    /// expanded the document.
    ///
    /// THE GO HALF HAS HAD THIS SINCE D190 AND THIS ONE DID NOT, which no gate
    /// could see until P7.4's driver arm: every fixture before it handed the engine
    /// a document the engine had expanded itself, where the recorded token and the
    /// registered one are the same bytes and nothing is ever stale. The first
    /// fixture with a document that arrived already annotated ran until the budget
    /// breached. D801.
    fn record(&mut self, d: &mut Document, el: i32) {
        let tag = d.tag_name(el);
        if self.recorded.iter().any(|t| *t == tag) {
            return;
        }
        self.recorded.push(tag);
        let at = dom::node_at(&mut d.nodes, el, dom::nf_start());
        let span = dom::node_at(&mut d.nodes, el, dom::nf_span());
        let row = registry::reg_find(&mut self.reg, &mut d.text, at, span);
        if row < 0 {
            return;
        }
        // BOUND FIRST, because `register_at` borrows `text` mutably and each of
        // these reads `reg` -- four arguments and one borrow between them.
        let nat = registry::reg_at(&mut self.reg, row, registry::gf_name());
        let nlen = registry::reg_at(&mut self.reg, row, registry::gf_name_len());
        let tat = registry::reg_at(&mut self.reg, row, registry::gf_token());
        let tlen = registry::reg_at(&mut self.reg, row,
                                    registry::gf_token_len());
        registry::register_at(&mut self.was, &mut d.text, nat, nlen, tat, tlen);
    }

    /// `ctx.expand(node)`'s one step: WHICH element to run now in order to satisfy
    /// a request for `node`. `expand::xd_cycle()` (-2) when the element is already
    /// on the path, and -1 when there is nothing left to run.
    ///
    /// OUTERMOST FIRST (SPEC §2.0.2), which is why this names one element and a
    /// caller loops: forcing a deep element expands the CHAIN above it rather than
    /// reaching under it, so an expansion never lands inside a parent that has not
    /// run yet.
    ///
    /// AND A CYCLE IS REFUSED RATHER THAN BROKEN. Breaking one arbitrarily, or
    /// answering "absent", would make the output depend on which element the
    /// traversal reached first -- the one thing SPEC §7 cannot allow.
    pub fn force(&mut self, d: &mut Document, node: i32) -> i32 {
        expand::xd_force(&mut self.state, &mut self.reg, &mut self.was,
                         &mut d.nodes, &mut d.text, node)
    }

    /// Whether this element is still waiting to be expanded.
    pub fn pending(&mut self, d: &mut Document, node: i32) -> i32 {
        expand::pending(&mut self.reg, &mut self.was, &mut d.nodes, &mut d.text,
                        node)
    }

    /// Whether this run has an expander registered for the element's tag. A
    /// DIFFERENT QUESTION from `pending`: a tag with nothing registered is not
    /// pending either, and an embedder asking `ctx.expand` deserves to be told
    /// which of the two it hit.
    pub fn has_expander(&mut self, d: &mut Document, node: i32) -> i32 {
        let at = dom::node_at(&mut d.nodes, node, dom::nf_start());
        let span = dom::node_at(&mut d.nodes, node, dom::nf_span());
        if registry::reg_find(&mut self.reg, &mut d.text, at, span) < 0 {
            0
        } else {
            1
        }
    }

    /// The path, outermost first -- the elements currently being expanded. What a
    /// cycle REPORT is made of: the refusal above names the element, and this is
    /// how a host says which chain reached it.
    pub fn path(&mut self) -> Vec<i32> {
        let mut out = Vec::new();
        for i in 0..self.depth() {
            out.push(expand::xd_at(&mut self.state, i));
        }
        out
    }

    /// How deep the expansion path is, which is what a cycle is measured on.
    pub fn depth(&mut self) -> i32 {
        expand::xd_depth(&mut self.state)
    }
}

#[derive(Clone)]
struct Registration {
    name: String,
    token: String,
    // Distinguishes `expander(name, fn)` from `expander(name, fn, "")`.
    // SPEC §2.0.1: no token is itself a token value.
    has_token: bool,
    f: Expander,
}

/// What an engine is built from.
#[derive(Clone)]
pub struct Config {
    expanders: Vec<Registration>,
    pub viewport_width: i32,
    pub viewport_height: i32,
    pub root_font_size: i32,
    /// How many device pixels one CSS pixel is worth, at `srcset::ss_one()`
    /// — so 1000000 is a one-times device and 2000000 a two-times one. It is
    /// what `srcset` is chosen against.
    pub device_pixel_ratio: i32,
    /// The document's character encoding, as the Encoding Standard's
    /// canonical name. THE EMBEDDER STATES IT because nome never sees the
    /// bytes: by the time a document reaches `expand` it is already text and
    /// no `<meta charset>` or BOM is reachable (D521). The one block of
    /// HTML's rendering section that reads it is ISO-8859-8's. D571.
    pub encoding: String,
    /// SHEETS SUPPLIED HERE, before the document's own, so that a user-agent
    /// sheet is in the cascade before an author's and loses to it on origin.
    /// `add_sheet` on a finished `Document` deliberately does not re-run it.
    sheets: Vec<(String, i32)>,
    /// What a relative reference resolves against when the document names no
    /// `<base href>` — SPEC §5.3 rule 3's first half.
    pub base_url: String,
    /// AN `Rc` AND NOT A `Box`, which is Rust's half of "a config is copied":
    /// `Engine::new` clones the config so that an embedder may keep
    /// configuring one without changing an engine already made, and a boxed
    /// closure cannot be cloned. The Go half gets this for nothing.
    resolvers: Vec<(String, Rc<dyn Fn(&str) -> resources::Outcome>)>,
    /// THE EXPANSION PROVIDER (SPEC §2.0.2), or none. `Rc` for the reason the
    /// resolvers are: a config is copied, and a trait object in a `Box` cannot be.
    provider: Option<Rc<dyn Provider>>,
    /// THE JOB SETTINGS (SPEC §5.5), by kind, as the EMBEDDER named them.
    ///
    /// ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC §5.5 spells out: a
    /// setting is read through the port by a call that takes only its own name, so
    /// nothing can hand one down the call graph. `Engine::new` installs them.
    settings: Vec<(i32, i32)>,
}

/// The one place the EMBEDDER'S SPELLINGS live.
///
/// WHY HERE AND NOT IN KIN: a spelling is a fact about how people write things
/// down, and the core holds numbers. `PDF/A-2a` is two numbers and `flip-long-edge`
/// is one, and which numbers is `nome.conform`'s and `nome.extension`'s business --
/// so this table maps words to those modules' own constants and owns no values of
/// its own. D809.
///
/// AND AN UNKNOWN NAME OR VALUE IS A NAMED ERROR, for the reason `setting-refused`
/// gives: a host that passed a spelling nome does not know has a bug, and treating
/// it as the default would hide the bug behind a document that looks finished.
fn setting_named(name: &str, value: &str) -> Vec<(i32, i32)> {
    use crate::nome::{conform as cn, extension as xn, impose as im,
                      settings as sk};
    let bad = |what: &str, allowed: &str| -> ! {
        panic!("`{}` is not a {} nome knows. Say one of: {}. A spelling nome does \
                not recognise is an error rather than a default, because the \
                alternative is a document that looks finished.",
               value, what, allowed)
    };
    match name {
        // THE CONFORMANCE CLAIM IS TWO SETTINGS IN ONE WORD, because that is how it
        // is written down: `PDF/A-2a` is a part and a level, and there is no such
        // document as `level a` on its own (`cn-claim` drops a level with no part).
        "conformance" => match value {
            "none" => vec![(sk::sk_profile_part(), cn::cn_no_part()),
                           (sk::sk_profile_level(), cn::cn_level_b())],
            "PDF/A-1b" => vec![(sk::sk_profile_part(), cn::cn_pdfa_1()),
                               (sk::sk_profile_level(), cn::cn_level_b())],
            "PDF/A-1a" => vec![(sk::sk_profile_part(), cn::cn_pdfa_1()),
                               (sk::sk_profile_level(), cn::cn_level_a())],
            "PDF/A-2b" => vec![(sk::sk_profile_part(), cn::cn_pdfa_2()),
                               (sk::sk_profile_level(), cn::cn_level_b())],
            "PDF/A-2u" => vec![(sk::sk_profile_part(), cn::cn_pdfa_2()),
                               (sk::sk_profile_level(), cn::cn_level_u())],
            "PDF/A-2a" => vec![(sk::sk_profile_part(), cn::cn_pdfa_2()),
                               (sk::sk_profile_level(), cn::cn_level_a())],
            "PDF/A-3b" => vec![(sk::sk_profile_part(), cn::cn_pdfa_3()),
                               (sk::sk_profile_level(), cn::cn_level_b())],
            "PDF/A-3u" => vec![(sk::sk_profile_part(), cn::cn_pdfa_3()),
                               (sk::sk_profile_level(), cn::cn_level_u())],
            "PDF/A-3a" => vec![(sk::sk_profile_part(), cn::cn_pdfa_3()),
                               (sk::sk_profile_level(), cn::cn_level_a())],
            _ => bad("conformance claim",
                     "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, PDF/A-2u, PDF/A-2a, \
                      PDF/A-3b, PDF/A-3u, PDF/A-3a"),
        },
        // AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A: a document may claim
        // both, one, or neither, which is why `cn-claim` carries it in a bit of its
        // own rather than as a fourth level.
        "pdf-ua" => match value {
            "yes" => vec![(sk::sk_profile_ua(), 1)],
            "no" => vec![(sk::sk_profile_ua(), 0)],
            _ => bad("PDF/UA claim", "yes, no"),
        },
        "duplex" => match value {
            "simplex" => vec![(sk::sk_duplex(), xn::xn_duplex_simplex())],
            "flip-short-edge" => vec![(sk::sk_duplex(), xn::xn_duplex_short())],
            "flip-long-edge" => vec![(sk::sk_duplex(), xn::xn_duplex_long())],
            _ => bad("duplex setting",
                     "simplex, flip-short-edge, flip-long-edge"),
        },
        "imposition" => match value {
            "cut" => vec![(sk::sk_mode(), im::im_cut())],
            "fold" => vec![(sk::sk_mode(), im::im_fold())],
            _ => bad("imposition", "cut, fold"),
        },
        "extensions" => match value {
            "on" => vec![(sk::sk_extensions(), xn::xn_on())],
            "off" => vec![(sk::sk_extensions(), xn::xn_off())],
            _ => bad("extensions setting", "on, off"),
        },
        // A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range is
        // `nome.settings`' own: `sk-holds` is the authority and this asks it rather
        // than repeating the bound.
        "n-up" => {
            let n: i32 = value.parse().unwrap_or(-1);
            if sk::sk_holds(sk::sk_up(), n) != 1 {
                panic!("`{}` is not a number of page boxes nome will put on one \
                        side of a sheet -- it takes {} to {}. Beyond that a page \
                        box is a thumbnail, and a caller that wants thumbnails \
                        wants an image.",
                       value, sk::sk_least(sk::sk_up()), sk::sk_most(sk::sk_up()));
            }
            vec![(sk::sk_up(), n)]
        }
        _ => panic!("`{}` is not a setting nome has. It has: conformance, pdf-ua, \
                     duplex, imposition, extensions, n-up.", name),
    }
}

/// AN OPAQUE THING AN EMBEDDER HANDED OVER, which nome carries and never looks
/// inside — the same line drawn around recorded state and around a kin tag.
///
/// `Rc<dyn Any>` IS THE RUST SPELLING OF GO'S `any`, and the `Rc` is not
/// incidental: SPEC §2.0.2's lifecycle needs to know whether the thing being
/// released is one that was acquired, and pointer identity is the only test that
/// does not require the embedder's type to be comparable. Go reaches for
/// reflection to answer the same question.
pub type Thing = Rc<dyn std::any::Any>;

/// Where an expander gets something it does not own — SPEC §2.0.2.
///
/// `key` IS A STRING AND EVERYTHING ELSE IS OPAQUE. nome carries `options` and the
/// thing and never looks inside either, which is what lets a provider be a database
/// handle, a connection pool or a file descriptor without nome knowing.
pub trait Provider {
    fn acquire(&self, key: &str, options: Option<Thing>) -> Option<Thing>;
    fn release(&self, thing: Thing);
}

/// One outstanding acquisition, in the order it was made.
struct Acquisition {
    thing: Thing,
    released: bool,
}

impl Default for Config {
    fn default() -> Config {
        Config {
            provider: None,
            settings: Vec::new(),
            expanders: Vec::new(),
            viewport_width: 800 * 64,
            viewport_height: 600 * 64,
            root_font_size: 16 * 64,
            device_pixel_ratio: srcset::ss_one(),
            encoding: String::new(),
            sheets: Vec::new(),
            base_url: String::new(),
            resolvers: Vec::new(),
        }
    }
}

impl Config {
    /// The default set: a screen-sized viewport, a 16px root and HTML's
    /// user-agent stylesheet.
    ///
    /// THE USER-AGENT SHEET IS IN THE DEFAULTS because `display`'s initial
    /// value is `inline`: a document cascaded without one has no blocks in
    /// it, `<head>` renders and `<li>` is not a list item, so a config that
    /// omitted it would answer nonsense rather than answer less.
    /// `Config::default()` is how an embedder gets none.
    pub fn new() -> Config {
        let mut c = Config::default();
        c.sheet(&user_agent_sheet(), cascade::or_ua());
        c
    }

    /// Supplies a stylesheet at an origin — 0 for a user-agent sheet, 1 for
    /// a user sheet. An author sheet comes from the document.
    ///
    /// A config from `Config::new` already has one at origin 0. A sheet
    /// added here follows it and, at the same origin, wins the ties — which
    /// is what an embedder replacing one of its rules wants, and is document
    /// order doing the work rather than a special case.
    pub fn sheet(&mut self, css: &str, origin: i32) {
        self.sheets.push((css.to_string(), origin));
    }

    /// Registers where a scheme's bytes come from — SPEC §5.3 rule 1's
    /// other side. Nothing is registered by default, and an unregistered
    /// scheme is a NAMED ERROR rather than an empty resource (rule 2).
    /// Registers the expansion provider — SPEC §2.0.2. One per config: a second
    /// call replaces the first, because "where does a component get its data" is a
    /// question with one answer per embedder and a list would make the order matter.
    pub fn provider(&mut self, p: Rc<dyn Provider>) {
        self.provider = Some(p);
    }

    /// A job setting, BY THE NAME AN EMBEDDER WOULD USE -- SPEC §2.2, §2.3, §12.2.
    ///
    /// `setting("conformance", "PDF/A-2a")`, `setting("duplex", "flip-long-edge")`,
    /// `setting("n-up", "4")`. An unknown name or value is a named error rather
    /// than a default, for the reason `setting-refused` gives.
    ///
    /// ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level, because that
    /// is how a conformance claim is written down.
    pub fn setting(&mut self, name: &str, value: &str) {
        for (kind, v) in setting_named(name, value) {
            self.settings.retain(|(k, _)| *k != kind);
            self.settings.push((kind, v));
        }
    }

    /// What this config says a setting is, or the port's answer when it says
    /// nothing. WORTH EXPOSING because a spelling that parsed to the wrong number
    /// is otherwise invisible until something reads the setting -- and nothing does
    /// yet (P7.7's second leaf).
    pub fn setting_of(&self, kind: i32) -> i32 {
        match self.settings.iter().find(|(k, _)| *k == kind) {
            Some((_, v)) => *v,
            None => port::setting_of(kind),
        }
    }

    pub fn resolver<F>(&mut self, scheme: &str, f: F)
    where
        F: Fn(&str) -> resources::Outcome + 'static,
    {
        self.resolvers.push((scheme.to_string(), Rc::new(f)));
    }

    /// Registers an expander, with an optional version token. A second
    /// registration of one name REPLACES the first, because a config is
    /// built up and the last word is the embedder's.
    pub fn expander<F>(&mut self, name: &str, f: F, token: Option<&str>)
    where
        F: Fn(&mut Context) -> Answer + 'static,
    {
        self.expander_rc(name, Rc::new(f), token)
    }

    /// The same registration with the closure already shared, which is what a
    /// binding built on top of this one has: the C layer hands over an `Rc` it
    /// made, and wrapping it again would be a second allocation for nothing.
    pub fn expander_rc(&mut self, name: &str, f: Expander, token: Option<&str>) {
        let r = Registration {
            name: name.to_string(),
            token: token.unwrap_or("").to_string(),
            has_token: token.is_some(),
            f,
        };
        for e in self.expanders.iter_mut() {
            if e.name == r.name {
                *e = r;
                return;
            }
        }
        self.expanders.push(r);
    }
}

/// Holds the ports and the registry. A value: its registry does not change
/// after construction.
pub struct Engine {
    cfg: Config,
    by_name: HashMap<String, Expander>,
}

impl Engine {
    /// AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC §5.5's
    /// mechanism: a setting is read through the port by a call that takes only its
    /// own name, so nothing hands one down the call graph -- the host installs it
    /// where the port can see it. Per thread, and the last engine built wins, which
    /// §5.5 says plainly: an embedder that wants two configurations at once wants
    /// two threads.
    pub fn new(cfg: &Config) -> Engine {
        for (kind, v) in cfg.settings.iter() {
            port::install_setting(*kind, Some(*v));
        }
        // COPIED, for the reason the Go half gives: the func is shielded by
        // the map below, and the TOKEN is not — it reaches the document
        // through the registry comment, which is what staleness compares.
        let cfg = cfg.clone();
        let mut by_name = HashMap::new();
        for r in cfg.expanders.iter() {
            by_name.insert(r.name.clone(), r.f.clone());
        }
        Engine { cfg, by_name }
    }
}

/// One stylesheet, with the arenas that hold it. They travel together
/// because a declaration is a token range into the source.
pub struct Sheet {
    pub src: Vec<u8>,
    pub rules: port::Cells,
    pub decls: port::Cells,
    pub sels: port::Cells,
    pub toks: port::Cells,
    pub owner: port::Cells,
    pub applies: port::Cells,
    pub origin: i32,
    pub ctx: i32,
    /// The shadow root the sheet was written in, or -1 for the document
    /// (D859): `sel_reach` asks it, and `:host` needs it at all.
    pub tree: i32,
    /// Whether this `Sheet` is a `style` ATTRIBUTE and not a stylesheet. It
    /// never appears in `sheets` and is never answered by `style_sheets` —
    /// see `Document::inline`. It IS serialized as a sheet section, because
    /// the bundle is not the API and a candidate's `which` has to index it
    /// (D576).
    pub inline: bool,
    /// The rule `build_style` synthesized for an attribute's declaration
    /// list, which is what `cc_inline` is given. Kept because the sheet is
    /// built in one pass and collected in another. D577.
    at: i32,
    /// The reference a `<link rel=stylesheet>` named, and empty for a sheet
    /// whose bytes the document already had.
    ///
    /// A PLACEHOLDER IS STILL A SHEET, and that is what keeps the cascade's
    /// order right: a `<link>` before a `<style>` has to come first, and the
    /// only way to know where it goes is to put it there while walking the
    /// document. An unfetched one contributes nothing.
    pub href: String,
    /// Whether the resolve phase has filled it.
    pub loaded: bool,
    /// The layer row every top-level rule belongs to, and -1 for a sheet
    /// that is nobody's import.
    pub layer: i32,
    /// The media query list an `@import` carried, and empty for none.
    pub media: String,
    /// Whether this sheet's own `@import`s have been spliced in.
    pub scanned: bool,
    /// The resolved URLs of the sheets this one was imported THROUGH,
    /// itself last. CSS ignores an `@import` naming a sheet already in that
    /// chain, which is what stops `a.css` importing itself.
    pub chain: Vec<String>,
    /// What `href` resolves against — the importing sheet's own URL for an
    /// `@import`, and empty (the document's base) for a `<link>` or an
    /// inline `<style>`. An `@import` is written in a STYLESHEET, so the
    /// reference in it is relative to that stylesheet (css-values §4.2).
    pub base: String,
    /// This sheet's own resolved URL, and empty for one that was never
    /// fetched. It is what every reference written INSIDE the sheet
    /// resolves against.
    pub url: String,
}

/// Stage 1's value: the DOM, the stylesheets, and the cascade's answers.
/// What an image's HEADER says: its kind, its width and its height.
///
/// A FREE FUNCTION AND A PURE ONE, which is what lets it be a task (SPEC §6 rule 1):
/// bytes in, owned answer out, nothing captured and nothing shared. Both the serial
/// `image_at` and the parallel step in `resolve_images` call it, so the two cannot
/// disagree about what a header says.
///
/// AND BYTES THAT ARE NOT AN IMAGE ANSWER AN EMPTY KIND rather than nothing, because
/// "fetched and not an image" is a different fact from "not fetched" -- the caller
/// interns the first and counts the second as absent.
fn decode_image(bytes: &[u8]) -> (String, i32, i32) {
    if pngread::pr_signature(bytes) == 1 {
        ("png".to_string(), pngread::pr_width(bytes), pngread::pr_height(bytes))
    } else if jpeg::jg_start(bytes) >= 0 {
        ("jpeg".to_string(), jpeg::jg_width(bytes), jpeg::jg_height(bytes))
    } else {
        (String::new(), 0, 0)
    }
}

/// The OpenType LANGUAGE tag every run is shaped with, `dflt`. The SCRIPT tag is
/// each run's own (script S2): `sc-ot-tag` of the script `pa-script-runs` gave it.
const DFLT_TAG: i32 = (b'd' as i32) << 24 | (b'f' as i32) << 16
    | (b'l' as i32) << 8 | (b't' as i32);

/// What a `Document` is projected ONTO -- SPEC §8: "`Document`, `Projection` and
/// the medium are values."
///
/// FIVE NUMBERS, AND THEY ARE THE DEFAULT PAGE (D959): a caller says how wide a
/// page is and how tall the first and later pages are, and a document's `@page`
/// rules are applied over that -- `size` replaces it and the margins place the
/// page area inside it. SPEC §2.2.
#[derive(Clone, Copy)]
pub struct Medium {
    pub inline: i32,
    pub first_room: i32,
    pub next_room: i32,
    /// The PAGE's writing mode, not an element's -- `wm_of` holds each element's
    /// and that is what sizes a box. A `Projection` carries PAGES, and this decides
    /// fragment GEOMETRY, so nothing can yet observe it.
    pub mode: i32,
    pub dir: i32,
}

/// A comma-separated value's items at the TOP LEVEL (D930); see the Go host's
/// `listItems`.
fn list_items(text: &str) -> Vec<String> {
    let mut out = Vec::new();
    let (mut depth, mut quote, mut start) = (0i32, 0u8, 0usize);
    let b = text.as_bytes();
    for i in 0..b.len() {
        let c = b[i];
        if quote != 0 {
            if c == quote {
                quote = 0;
            }
        } else if c == b'"' || c == b'\'' {
            quote = c;
        } else if c == b'(' {
            depth += 1;
        } else if c == b')' {
            if depth > 0 {
                depth -= 1;
            }
        } else if c == b',' && depth == 0 {
            out.push(text[start..i].trim().to_string());
            start = i + 1;
        }
    }
    out.push(text[start..].trim().to_string());
    out
}

/// A list's item for layer `k`, a short list repeated (D930).
fn layer_item(items: &[String], k: usize) -> String {
    if items.is_empty() {
        return String::new();
    }
    items[k % items.len()].clone()
}

/// What a medium makes of a `Document` -- SPEC §8's second value, SPEC §2.2's
/// stage 2.
///
/// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC §2.2.1's vector: the page
/// of every box in box order, -1 for a box that produced no fragment.
/// One picture's row in `nome.pdfdl`'s image table, appending its stream (and a
/// palette) to `imgbytes`. A picture the writer cannot draw exactly gets an EMPTY
/// row, which `pd_ops` reads as `not drawable` -- so a `Do` never names an XObject
/// that was not written.
fn image_row(pic: Option<(String, Vec<u8>)>, imgbytes: &mut port::Cells) -> Vec<i32> {
    let mut row = vec![0i32; pdfdl::pd_image_stride() as usize];
    let (kind, b) = match pic {
        Some(p) => p,
        None => return row,
    };
    if kind == "jpeg" {
        row[0] = port::cells_len(imgbytes);
        row[1] = b.len() as i32;
        row[2] = jpeg::jg_width(&b);
        row[3] = jpeg::jg_height(&b);
        row[4] = jpeg::jg_components(&b);
        row[5] = jpeg::jg_inverted(&b);
        row[6] = pdfdl::pd_kind_jpeg();
        row[7] = 8;
        for v in &b {
            port::cells_push(imgbytes, *v as i32);
        }
    } else if kind == "png" {
        // A PNG IS WHATEVER `pd_png_decode` MAKES OF IT (D855): its IDAT as
        // it stands, or decoded, with a soft mask beside either when
        // something is see-through.
        let mut z = port::Cells::new();
        let mut mask = port::Cells::new();
        let kind = pdfdl::pd_png_decode(&b, &mut port::Cells::new(),
                                        &mut port::Cells::new(), &mut port::Cells::new(),
                                        &mut port::Cells::new(), &mut port::Cells::new(),
                                        &mut port::Cells::new(), &mut port::Cells::new(),
                                        &mut port::Cells::new(), &mut port::Cells::new(),
                                        &mut z, &mut mask);
        if kind < 0 {
            return row;
        }
        row[4] = pngread::pr_colour_channels(&b);
        row[6] = kind;
        let zn = port::cells_len(&mut z);
        row[0] = port::cells_len(imgbytes);
        row[1] = zn;
        row[2] = pngread::pr_width(&b);
        row[3] = pngread::pr_height(&b);
        row[7] = pngread::pr_depth(&b);
        for i in 0..zn {
            let v = port::cells_at(&mut z, i);
            port::cells_push(imgbytes, v);
        }
        let at = pngread::pr_find(&b, pngread::pr_tag_plte());
        if at >= 0 {
            let n = pngread::pr_chunk_len(&b, at);
            row[8] = port::cells_len(imgbytes);
            row[9] = n;
            for i in 0..n {
                port::cells_push(imgbytes, b[(at + 8 + i) as usize] as i32);
            }
        }
        let mn = port::cells_len(&mut mask);
        if mn > 0 {
            row[10] = port::cells_len(imgbytes);
            row[11] = mn;
            row[12] = pngread::pr_alpha_depth(&b);
            for i in 0..mn {
                let v = port::cells_at(&mut mask, i);
                port::cells_push(imgbytes, v);
            }
        }
    }
    row
}

pub struct Projection {
    state: port::Cells,
    boxes: i32,
    pages: i32,
    rounds: i32,
    settled: bool,
    /// AND THE GEOMETRY, because SPEC §8 says `emit(projection)` and a projection
    /// that could not answer where a fragment landed could not be emitted from.
    /// The state vector is what two ROUNDS are compared on; this is what a BACKEND
    /// needs, and the two are different questions about one answer.
    ///
    /// IT IS THE LAST ROUND'S AND THE STATE IS THE WINNER'S, which today is the
    /// same round: `rd-break` is a pure function of inputs that do not change
    /// between rounds. The day a running header makes one differ is the day this
    /// has to keep the winner's arenas rather than the ones left in hand.
    frags: port::Cells,
    placed: port::Cells,
    /// AND EACH PLACEMENT'S LINE WINDOW (D987), `rd-line-windows`.
    windows: port::Cells,
    mode: i32,
    /// AND THE TEXT, which is the TEXT stage's output rather than a round's.
    texts: port::Cells,
    runs: port::Cells,
    /// AND WHAT EVERY GLYPH STANDS FOR, for the font's ToUnicode CMap.
    uni: port::Cells,
    /// AND THE MEDIUM'S GEOMETRY, because SPEC §8's `emit(projection) → bytes`
    /// takes no medium: a page's `/MediaBox` is its size.
    inline: i32,
    first_room: i32,
    next_room: i32,
    /// AND THE PAGE BOX AROUND THAT AREA (D959): three geometry rows, and the
    /// progression that says which a page number reads.
    geo: port::Cells,
    prog: i32,
}

impl Projection {
    /// One cell of a page's geometry row: the first page's, else a left or a
    /// right page's by §3.3's parity.
    fn page_geo(&mut self, page: i32, field: i32) -> i32 {
        let mut row = 0;
        if page > 0 {
            row = if round::rd_page_left(page, self.prog) == 1 { 1 } else { 2 };
        }
        port::cells_at(&mut self.geo, row * pagectx::pcx_geo_stride() + field)
    }
    /// A page's page box -- its `/MediaBox` -- and where its area sits in it.
    pub fn box_width(&mut self, page: i32) -> i32 {
        self.page_geo(page, pagectx::pcx_geo_box_width())
    }
    pub fn box_height(&mut self, page: i32) -> i32 {
        self.page_geo(page, pagectx::pcx_geo_box_height())
    }
    pub fn area_left(&mut self, page: i32) -> i32 {
        self.page_geo(page, pagectx::pcx_geo_area_left())
    }
    pub fn area_top(&mut self, page: i32) -> i32 {
        self.page_geo(page, pagectx::pcx_geo_area_top())
    }
    /// The height a page's y is flipped against: the box's less the top margin.
    fn flip(&mut self, page: i32) -> i32 {
        self.box_height(page) - self.area_top(page)
    }
    pub fn boxes(&self) -> i32 { self.boxes }
    pub fn pages(&self) -> i32 { self.pages }
    /// How many rounds the loop ran. TWO IS THE FLOOR: settling is a cycle of
    /// length one, so it takes two states to see it.
    pub fn rounds(&self) -> i32 { self.rounds }
    /// Whether it ended by settling rather than cycling. A cycling loop has an
    /// answer too; the difference is that the document is AMBIGUOUS, not runaway.
    pub fn settled(&self) -> bool { self.settled }
    /// A page's inline size in LayoutUnits. ONE NUMBER FOR EVERY PAGE, because a
    /// medium has one available inline size -- the FIRST page's area (D959).
    pub fn page_width(&self, _page: i32) -> i32 { self.inline }

    /// The TEXT stage's glyph-and-character pairs, as a copy the caller owns.
    pub fn uni_pairs(&mut self) -> port::Cells {
        let mut out = port::Cells::new();
        let n = port::cells_len(&mut self.uni);
        for i in 0..n {
            let v = port::cells_at(&mut self.uni, i);
            port::cells_push(&mut out, v);
        }
        out
    }

    /// A page's block room. THE FIRST PAGE MAY DIFFER FROM THE REST, which is the
    /// same asymmetry `rd_break` takes.
    pub fn page_height(&self, page: i32) -> i32 {
        if page == 0 { self.first_room } else { self.next_room }
    }

    /// One page's backgrounds as `nome.displaylist`'s tape, in paint order, and
    /// how many commands it wrote.
    ///
    /// THIS IS THE JOIN SPEC §2.3 CALLS `the backend contract`: `pa_order` says
    /// what is painted first and knows nothing about pages, `rd_placements` says
    /// where every fragment landed and knows nothing about what is painted first,
    /// and the cascade says what colour -- which no kin module may ask (D208), so
    /// the host brings it.
    ///
    /// IT IS BACKGROUNDS AND NOT YET EVERYTHING, which `nome.dlbuild` states:
    /// borders are P5.8's, glyph runs need the shaped buffer the TEXT stage
    /// holds, and images need the resource ids.
    pub fn display_list(&mut self, e: &Engine, d: &mut Document, page: i32,
                        tape: &mut port::Cells) -> i32 {
        let mut order = port::Cells::new();
        d.paint_boxes(e, &mut order);
        // THE ORDER ARENA IS NOT THE BOX ARENA: `pa_order` READS six cells a box
        // and WRITES two cells a step, so the input and the output are two
        // arenas that happen to describe one tree.
        let mut steps = port::Cells::new();
        paint::pa_order(&mut order, &mut steps);
        let mut colours = port::Cells::new();
        d.backgrounds(e, &mut colours);
        // AND A GROUP AROUND EVERY BOX WHOSE `opacity` IS BELOW ONE (D918).
        let nboxes = paint::pa_count(&mut order);
        for b in 0..nboxes {
            if dlbuild::bg_opacity(&mut colours, b) < 255 {
                let mut marked = port::Cells::new();
                paint::pa_group_marks(&mut order, &mut steps, b, &mut marked);
                steps = marked;
            }
        }
        let mut borders = port::Cells::new();
        d.borders(e, &mut borders);
        let mut radii = port::Cells::new();
        d.radii(e, &mut radii);
        let mut images = port::Cells::new();
        d.images(e, &mut images);
        let mut lattice = port::Cells::new();
        d.lattices(e, &mut lattice);
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `bd_side` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        let mut path = port::Cells::new();
        let mut quad = port::Cells::new();
        dlbuild::db_page(&mut steps, &mut self.placed, &mut self.windows, &mut self.frags,
                         &mut colours, &mut borders, &mut radii,
                         &mut self.texts,
                         &mut self.runs, &mut images, &mut lattice, page,
                         self.mode, &mut path, &mut quad, tape)
    }

    /// The page a box's first fragment landed on, or -1 for a box that produced
    /// none -- a value in the vector like any other (SPEC §2.2.1).
    pub fn page_of(&mut self, b: i32) -> i32 {
        if b < 0 || b >= self.boxes {
            return -1;
        }
        port::cells_at(&mut self.state, b)
    }
}

/// SPEC §2.0.2's "released even when the run ends in an error", as a Drop.
///
/// A GUARD AND NOT A CALL AFTER THE LOOP, because "including in an error" is the half
/// that makes it a lifecycle rather than a convention: an expander that panics, a
/// limit that breaches, anything that unwinds -- the provider still gets its things
/// back. Go spells it `defer`, Java and C# spell it `finally`, and Rust spells it
/// this.
///
/// AND IT IS CORRECT AND UNREACHABLE IN THIS HOST, which is worth saying rather than
/// leaving to be discovered. An `Expander` here is `fn(&Context)`, and a `Context`
/// carries the element and its attributes and no way back to the document -- so
/// nothing can call `Document::acquire` DURING a run, and the list this sweeps is
/// always empty. A mutation that emptied this `drop` survives every gate, correctly.
///
/// The provider is reachable, just not from where SPEC §2.0.2 puts it: an EMBEDDER can
/// call `acquire` and `release` on a document, and the WASM binding does exactly that
/// -- its context is JavaScript and steps the module. Closing the gap means giving
/// Rust's `Context` a way to reach the document, which is the same blocker
/// `host/api-differences.txt` lists `document` and `state` for. D804.
struct ReleaseGuard<'a> {
    d: &'a mut Document,
}

impl<'a> Drop for ReleaseGuard<'a> {
    fn drop(&mut self) {
        self.d.release_all();
    }
}

pub struct Document {
    /// Each element's computed `font-size` (D901), dropped when the cascade
    /// runs again (D902).
    fsizes: HashMap<i32, i32>,
    /// The `list-item` counter's values and the predefined symbols, made the
    /// first time a marker asks (D862).
    li_values: Option<HashMap<i32, i32>>,
    cs_symbols: port::Cells,
    /// The grid line names (D991), `tg_intern`'s two arenas for the document.
    grid_names: port::Cells,
    grid_text: port::Cells,
    pub nodes: port::Cells,
    pub attrs: port::Cells,
    pub text: port::Cells,
    pub slot_of: port::Cells,
    pub root: i32,
    /// Whether the tree builder found no doctype. `tree::build` writes it
    /// into `st-doc-quirks` and this reads it -- the Go half's comment says
    /// why: every caller used to hand `build` a fresh state arena and drop
    /// it on the floor, which left five blocks of HTML's rendering section
    /// with nothing to ask. This arm did exactly that until D571.
    quirks: bool,
    /// THE REGISTRY THE DOCUMENT ITSELF RECORDS, read out of its own
    /// `nome:registry` comment at parse time and not later.
    ///
    /// AT PARSE TIME BECAUSE `expand` PREPENDS ONE. `Engine::parse` puts the
    /// engine's registry comment in front of the source, so from that moment
    /// the FIRST registry comment in the tree is the engine's and not the
    /// document's -- and everything SPEC §2.0.1's staleness rule does depends
    /// on comparing the engine's registry against the DOCUMENT'S. Reading it
    /// where the prepending is known is the only place the two are still
    /// distinguishable.
    ///
    /// THIS WAS A BUG UNTIL P7.4's DRIVER ARM (D801). `run_fixpoint` read
    /// `annot::first_registry` and got the comment the engine had just written,
    /// so the recorded token always equalled the registered one and NOTHING WAS
    /// EVER STALE in this host. Every fixture until then handed the engine a
    /// document it had expanded itself, where the two are the same bytes.
    was: port::Cells,
    /// How many positions the LAST `resolve` left unfilled because the host said
    /// "not yet" (SPEC §5.3 rule 8). Zero for every host that can block.
    deferred: i32,
    /// EVERYTHING AN EXPANDER TOOK FROM THE PROVIDER during this document's run,
    /// in the order it was taken -- SPEC §2.0.2's lifecycle.
    acquired: Vec<Acquisition>,
    /// THE DOCUMENT'S RESOURCE REGISTRY, built once and kept.
    ///
    /// ONE PER DOCUMENT AND NOT ONE PER CALL, which is SPEC §5.3 rule 4 read
    /// exactly: "results are cached by resolved URL FOR THE RUN", and a run is a
    /// document. The first version built a fresh registry inside every `resolve`
    /// call, which was harmless while `resolve` was called once and became wrong
    /// the moment the resolve phase ran in ROUNDS (D802) -- a URL fetched in one
    /// round was fetched and CHARGED AGAIN in the next, because each round had its
    /// own cache. The corpus arm found it as a document that had spent 110 bytes
    /// where Go said 73. D805.
    res: Option<resources::Resources>,
    /// THE DOCUMENT'S RUNNING TOTAL OF RESOURCE BYTES -- SPEC §5.5.
    ///
    /// ON THE DOCUMENT AND NOT ON THE REGISTRY, which is the whole point: a
    /// registry is built per `resolve` call and per `ctx.resource` call, and the
    /// resolve phase may run in ROUNDS, so a total living on the registry would
    /// hand the document a fresh budget every round. A bound that resets is not a
    /// bound.
    res_bytes: i64,
    sheets: Vec<Sheet>,
    /// One per element carrying a `style` attribute, indexed PAST the end of
    /// `sheets`. Rebuilt every cascade, because the cascade runs twice and an
    /// attribute that stopped applying must stop existing.
    inline: Vec<Sheet>,
    style: port::Cells,
    /// A chain per (element, property) over `style`, built once the arena
    /// is finished. An empty one means "scan".
    style_index: port::Cells,
    /// The cascade's answer for a PSEUDO-ELEMENT, by its code -- one arena
    /// each, filled on demand by `cascade_as`. A pseudo-element's cascade is
    /// its own (css-cascade runs one per element and per pseudo-element), and a
    /// style arena holding both would have no way to say which row was which.
    /// D773.
    pstyle: Vec<(i32, port::Cells)>,
    /// Every node `generated` made that is an IMAGE rather than text, which is
    /// what `display` gives a replaced row to.
    pimg: Vec<i32>,
    /// The display arena the box tree takes, built on demand -- see `display`.
    disp: Option<port::Cells>,
    /// The box tree, made on demand and kept, like `disp` and `pgen`.
    ///
    /// IT IS A `Document`'s AND NOT A `Projection`'s, which SPEC §2.2.1 decides:
    /// `the box tree does not change: it is built from the Document and the
    /// computed display values, neither of which a page number can move`. SPEC §8
    /// says a `Document` answers about the document and its cascade and NOTHING
    /// THAT NEEDS A MEDIUM, and a box tree needs none.
    boxes: Option<(port::Cells, port::Cells, i32)>,
    /// Whether the resolve phase has RUN on this document, which is a different
    /// fact from whether it found anything.
    ///
    /// HTML §15.4.2's SECOND AND THIRD BRANCHES ARE TOLD APART BY EXACTLY THIS.
    /// `an img element that is a key part of the content but ... the image is not
    /// available` and `an img element that represents some text` are different
    /// answers about the same markup, and what separates them is whether the fetch
    /// was ATTEMPTED and failed or has not happened. Before this phase runs an
    /// `<img src=x alt=y>` is still arriving and is a replaced box; after it, with
    /// nothing fetched, it is the text.
    resolved: bool,
    /// The generated content the box tree takes, resolved on demand -- see
    /// `generated`. None until something asks, which is what keeps a document
    /// nobody asked for a box tree from growing text nodes.
    pgen: Option<port::Cells>,
    /// What the element pass resolved for each element, kept because a PSEUDO
    /// pass needs them: a pseudo-element inherits the writing mode and the
    /// direction, and the logical fold wants them before any winner is asked
    /// for.
    wm_of: HashMap<i32, i32>,
    dir_of: HashMap<i32, i32>,
    /// The link rectangles the text pass found (D956); the Go host has the rest.
    link_rows: port::Cells,
    /// THE FLOAT BANDS THE TEXT PASS BREAKS AGAINST (P3.13 S4): the previous
    /// round's `rd-para-bands` rows, `None` before the first round has any. And
    /// which paragraphs' block size was `auto` before the text pass first
    /// wrote one, so a later pass -- banded lines are more lines -- can write
    /// it again rather than mistake its own answer for the author's.
    bands: Option<port::Cells>,
    auto_block: HashMap<i32, bool>,
    cnames: port::Cells,
    ctext: port::Cells,
    lys: Vec<(i32, port::Cells)>,
    /// Where a layer's NAME is copied, per origin -- the Go half's comment
    /// is the argument: `@layer a` in two sheets of one origin is ONE layer,
    /// and a fresh arena per sheet made them two.
    ly_text: Vec<(i32, port::Cells)>,
    /// Every `<img>` the resolve phase reached, by element, and the same
    /// answers by RESOLVED URL -- SPEC §5.3 rule 7 for a decoded image,
    /// which here is its intrinsic size.
    /// EVERY DISTINCT IMAGE ONCE, and the maps below hold an INDEX into
    /// this rather than a copy. SPEC §5.3 rule 7 makes two places at one URL
    /// ONE image, and an `Image` stored by value in two maps has no way to
    /// say so: the Go half compares POINTERS, which is the same fact in a
    /// language that has them. An index is the fact both languages can hold
    /// and neither has to keep a URL around to recompute. D573.
    imgs: Vec<Image>,
    /// The `<object>` elements whose `data` the resolve phase FETCHED.
    ///
    /// HTML §15.4: `An object element that represents an image, plugin, or its
    /// content navigable` is a replaced element, and `Other object elements are
    /// expected to be treated as ordinary elements` -- which is to say they show
    /// their fallback content. So the question is whether the resource ARRIVED,
    /// and not what it turned out to be: a PDF, a nested document and an image
    /// are all `represents its resource`.
    ///
    /// AND IT IS NOT THE IMAGE TABLE, deliberately. An `<object>` that resolved
    /// may be no kind of image at all, so interning it beside the `<img>`s would
    /// make `image_of` answer for something that has no intrinsic size to give.
    /// What an object's size IS waits on something painting one.
    ///
    /// THREE STATES AND NOT TWO, which a gate row caught: `true` is arrived,
    /// `false` is SETTLED as nothing, and ABSENT is "no answer yet". A deferred
    /// fetch has to be the third -- SPEC §5.3 rule 8 says NOT YET is the one
    /// outcome that may be asked again, so concluding the object represents
    /// nothing would make its fallback permanent on a fetch still in flight. A
    /// set of the arrived ones cannot say that, and said `ordinary`.
    objects: HashMap<i32, bool>,
    images: HashMap<i32, usize>,
    img_by_url: HashMap<String, usize>,
    /// How dense the picture each `<img>` ended up with is, at
    /// `srcset::ss_one()`. It belongs to the ELEMENT and not to the Image,
    /// because the Image is keyed by URL and shared.
    img_density: HashMap<i32, i32>,
    /// The same answers for an image a VALUE names rather than an element,
    /// keyed by the element, the property row, WHICH image — because
    /// `background-image` takes a list and each layer is its own — and WHICH
    /// PSEUDO-ELEMENT.
    ///
    /// A FOURTH DIMENSION AND NOT A SECOND MAP (D778), because every reader of
    /// this store asks the same question and a second map would be a second
    /// place to forget. 0 is the element's own value; a `selectors::ps_*` code
    /// is one of its pseudo-elements, which is how
    /// `p::before { content: url(pic.png) }` gets a picture at all.
    css_images: HashMap<(i32, i32, i32, i32), usize>,
    /// How dense each of those is, at `srcset::ss_one()`. Only an
    /// `image-set()` ever makes it anything but one times.
    css_density: HashMap<(i32, i32, i32, i32), i32>,
    /// Every `@font-face` the resolve phase reached, in the order the
    /// document declared them, and the same answers by RESOLVED URL — SPEC
    /// §5.3 rule 7 for a parsed font.
    faces: Vec<Face>,
    face_by_url: HashMap<String, Face>,
    ords: Vec<(i32, port::Cells)>,
    cfg: Config,
}

/// A property's computed value: the text, or its initial value.
struct Resolved {
    initial: bool,
    text: String,
    /// The style row the answer came from, and -1 when `initial` — which is
    /// how a caller finds WHICH SHEET the declaration was written in, and so
    /// what a `url()` in it resolves against.
    row: i32,
}

impl Resolved {
    fn initial() -> Resolved {
        Resolved { initial: true, text: String::new(), row: -1 }
    }
}

/// Does a value mention a `var()` at all? Through `custom/var-at`, which is
/// the same test the substitution uses — a function name is
/// case-insensitive, so `VAR(--a)` is one.
/// Every OVERALL WINNER in one style arena that is not a custom property, as
/// (property, sheet, declaration) -- which is as far as a walk can get while
/// holding the arena, because the next question is the declaration's TEXT and
/// that is the document's. D778 needs it twice: once for the element arena and
/// once per pseudo-element's.
fn url_rows(arena: &mut port::Cells) -> Vec<(i32, i32, i32)> {
    let mut rows: Vec<(i32, i32, i32)> = Vec::new();
    let n = computed::sv_count(arena);
    for r in 0..n {
        if computed::sv_at(arena, r, computed::vf_overall()) != 1 {
            continue;
        }
        let prop = computed::sv_at(arena, r, computed::vf_prop());
        if custom::cp_is_custom(prop) == 1 {
            continue;
        }
        rows.push((prop, computed::sv_at(arena, r, computed::vf_sheet()),
                   computed::sv_at(arena, r, computed::vf_decl())));
    }
    rows
}

/// Whether a content list names `contents` at all -- the ITEM and not the whole
/// value, because it may be written beside others and nome's answer there is
/// D736's: the descendants win and the rest of the list is dropped.
fn holds_contents(tb: &[u8], toks: &mut port::Cells, n: i32) -> bool {
    let mut items = port::Cells::new();
    contentlist::cl_read(tb, toks, 0, n, &mut items);
    let count = contentlist::cl_count(&mut items);
    for i in 0..count {
        if contentlist::cl_kind(&mut items, i) == contentlist::ci_contents() {
            return true;
        }
    }
    false
}

/// Whether an `<image>` written at this token NAMES A URL, which is the one
/// question that decides whether the resolve phase gave it an index: a gradient
/// does not, so it is an image item the store has nothing for and it must not
/// consume a key some other item owns.
fn url_bearing(tb: &[u8], toks: &mut port::Cells, t: i32, end: i32) -> bool {
    if imageset::is_at(tb, toks, t) == 1 {
        return true;
    }
    sheet::url_here(tb, toks, t, end) >= 0
}

/// `content`'s own property row, asked for by name once rather than spelled.
fn content_row() -> i32 {
    propname::property_row(b"content", 0, 7)
}

/// A property's initial value, as the property table spells it.
fn initial_text(prop: i32) -> String {
    let at = propname::initial_at(prop);
    let span = propname::initial_len(prop);
    let mut s = String::new();
    for i in at..at + span {
        s.push(propname::initial_char(i) as u8 as char);
    }
    s
}

fn has_var(src: &str) -> bool {
    let sb = src.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    csstokens::css_tokenize(&mut toks, &sb);
    // A LOCAL AND NOT AN ARGUMENT TO THE SAME CALL, which is Rust's rule:
    // `f(&mut toks, g(&mut toks))` borrows the arena twice at once and the
    // other three targets do not care.
    let n = port::cells_len(&mut toks);
    custom::var_at(&sb, &mut toks, 0, n) >= 0
}

/// A substituted value against its property's grammar. CSS Variables assumes
/// a declaration containing a `var()` valid at parse time and syntax-checks
/// it at computed-value time instead.
fn check_text(row: i32, src: &str) -> i32 {
    let sb = src.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    csstokens::css_tokenize(&mut toks, &sb);
    let n = port::cells_len(&mut toks);
    values::check_value(
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &sb, &mut toks, 0, n, row,
    )
}

/// And against a grammar NODE, which is `@property`'s question.
fn check_node(node: i32, src: &str) -> i32 {
    let sb = src.as_bytes().to_vec();
    let mut toks = port::Cells::new();
    csstokens::css_tokenize(&mut toks, &sb);
    let n = port::cells_len(&mut toks);
    values::check_node(
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &sb, &mut toks, 0, n, node,
    )
}

fn cells_of(b: &[u8]) -> port::Cells {
    let mut c = port::Cells::new();
    for &x in b {
        port::cells_push(&mut c, x as i32);
    }
    c
}

impl Document {
    fn empty(cfg: Config) -> Document {
        Document {
            fsizes: HashMap::new(),
            was: port::Cells::new(),
            deferred: 0,
            res: None,
            res_bytes: 0,
            acquired: Vec::new(),
            nodes: port::Cells::new(),
            attrs: port::Cells::new(),
            text: port::Cells::new(),
            slot_of: port::Cells::new(),
            root: 0,
            quirks: false,
            sheets: Vec::new(),
            inline: Vec::new(),
            style: port::Cells::new(),
            style_index: port::Cells::new(),
            pstyle: Vec::new(),
            pgen: None,
            pimg: Vec::new(),
            li_values: None,
            cs_symbols: port::Cells::new(),
            grid_names: port::Cells::new(),
            grid_text: port::Cells::new(),
            disp: None,
            boxes: None,
            resolved: false,
            wm_of: HashMap::new(),
            dir_of: HashMap::new(),
            link_rows: port::Cells::new(),
            bands: None,
            auto_block: HashMap::new(),
            cnames: port::Cells::new(),
            ctext: port::Cells::new(),
            lys: Vec::new(),
            ly_text: Vec::new(),
            objects: HashMap::new(),
            images: HashMap::new(),
            img_by_url: HashMap::new(),
            imgs: Vec::new(),
            img_density: HashMap::new(),
            css_images: HashMap::new(),
            css_density: HashMap::new(),
            faces: Vec::new(),
            face_by_url: HashMap::new(),
            ords: Vec::new(),
            cfg,
        }
    }

    fn str_at(&mut self, at: i32, span: i32) -> String {
        let mut s = String::new();
        for i in at..at + span {
            if let Some(c) = char::from_u32(port::cells_at(&mut self.text, i) as u32) {
                s.push(c);
            }
        }
        s
    }

    /// One node's own text — a text node's characters, a comment's body.
    ///
    /// THE SECOND METHOD THE GO HALF HAD AND THIS ONE DID NOT, found the same
    /// way as `document_element` and in the same hour: by a driver stage
    /// calling both. See the parking lot. D602.
    pub fn child_text_of(&mut self, n: i32) -> String {
        let at = dom::node_at(&mut self.nodes, n, dom::nf_start());
        let span = dom::node_at(&mut self.nodes, n, dom::nf_span());
        self.str_at(at, span)
    }

    /// The text of an element's light children, FLATTENED -- every text node
    /// under it, in order.
    ///
    /// ADDED FOR THE WASM ARM (P7.4), which is the first consumer this host has
    /// that is not a gate: the JavaScript SDK sits on this layer, so a name the
    /// Go half exposed and this one kept private was a name the SDK could not
    /// offer. `host/api-differences.txt` got shorter by three lines rather than
    /// the SDK getting smaller by three names.
    pub fn child_text(&mut self, el: i32) -> String {
        self.text_under(el)
    }

    /// An outline item's title (D965): the element's `bookmark-label`, whose
    /// strings are themselves and whose `content(text)` is its collapsed text.
    /// The Go host's comment has the rest.
    fn bookmark_label(&mut self, el: i32) -> String {
        let text = self.child_text(el).split_whitespace().collect::<Vec<_>>().join(" ");
        let v = self.value(el, "bookmark-label").trim().to_string();
        if v.is_empty() {
            return text;
        }
        let tb = v.as_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, tb);
        let n = port::cells_len(&mut toks);
        let mut items = port::Cells::new();
        contentlist::cl_read(tb, &mut toks, 0, n, &mut items);
        let mut out = String::new();
        for i in 0..contentlist::cl_count(&mut items) {
            let t = contentlist::cl_token(&mut items, i);
            let kind = contentlist::cl_kind(&mut items, i);
            if kind == contentlist::ci_string() {
                let from = sheet::ref_at(tb, &mut toks, t);
                let span = sheet::ref_span(tb, &mut toks, t);
                if span > 0 {
                    let mut cps = port::Cells::new();
                    let m = csstokens::text_decode(tb, from, from + span, &mut cps);
                    for k in 0..m {
                        if let Some(c) = char::from_u32(port::cells_at(&mut cps, k) as u32) {
                            out.push(c);
                        }
                    }
                }
            } else if kind == contentlist::ci_content_fn() {
                if stringset::ss_which(tb, &mut toks, t, n) == stringset::ss_text() {
                    out.push_str(&text);
                }
            }
        }
        out
    }

    /// The element's shadow root node, or -1 for an element with none.
    ///
    /// WORTH EXPOSING BECAUSE "NO SHADOW ROOT" AND "AN EMPTY ONE" ARE DIFFERENT
    /// DOCUMENTS and `shadow_text` cannot tell them apart: both answer "". SPEC
    /// §2.0.1 makes the difference visible -- an expander that DECLINES a shadow
    /// root lets the element's light children render, and one that answers an
    /// empty shadow root replaces them with nothing. A mutation that set
    /// `xa-shadow` for every answer survived P7.4's driver arm until this
    /// existed. D801.
    pub fn shadow_root(&mut self, el: i32) -> i32 {
        dom::node_at(&mut self.nodes, el, dom::nf_shadow())
    }

    /// The text of an element's shadow root, flattened, or "" for an element with
    /// no shadow root.
    pub fn shadow_text(&mut self, el: i32) -> String {
        let sh = dom::node_at(&mut self.nodes, el, dom::nf_shadow());
        if sh < 0 {
            return String::new();
        }
        self.text_under(sh)
    }

    /// Whether this node is an element whose tag is a CUSTOM ELEMENT NAME --
    /// HTML's `PCENChar` production, which `registry::custom_name` decides. A
    /// different answer from "has an expander": `<x-card>` with nothing registered
    /// is still a custom element name, and `ctx.expand` on `<p>` is a different
    /// mistake from `ctx.expand` on an unregistered `<x-card>`.
    pub fn is_custom(&mut self, node: i32) -> i32 {
        if node < 0
            || dom::node_at(&mut self.nodes, node, dom::nf_kind())
                != dom::nk_element()
        {
            return 0;
        }
        let at = dom::node_at(&mut self.nodes, node, dom::nf_start());
        let span = dom::node_at(&mut self.nodes, node, dom::nf_span());
        registry::custom_name(&mut self.text, at, span)
    }

    /// THE SAME QUESTION GO SPELLS `ctx.Live()`, with the element passed in rather
    /// than carried: Go's `Context` holds the element it was built for, and this
    /// half's does not -- so the predicate lives on the document and takes one.
    ///
    /// Whether the element is still in the tree -- which an expander needs because
    /// an ancestor's expansion may have replaced the subtree it sits in. False
    /// means stop: anything computed now is discarded (SPEC §2.0.2).
    pub fn live(&mut self, el: i32) -> i32 {
        expand::live(&mut self.nodes, el, self.root)
    }

    /// Whether the parser put the document in quirks mode. KEPT FROM THE PARSER
    /// STATE and not re-derived: `nome.tree` decides it while parsing and writes
    /// it into `st-doc-quirks`.
    pub fn quirks(&self) -> bool {
        self.quirks
    }

    fn text_under(&mut self, n: i32) -> String {
        let mut out = String::new();
        let mut c = dom::first_child(&mut self.nodes, n);
        while c >= 0 {
            self.text_into(c, &mut out);
            c = dom::node_at(&mut self.nodes, c, dom::nf_next());
        }
        out
    }

    fn text_into(&mut self, x: i32, out: &mut String) {
        if dom::node_at(&mut self.nodes, x, dom::nf_kind()) == dom::nk_text() {
            let at = dom::node_at(&mut self.nodes, x, dom::nf_start());
            let span = dom::node_at(&mut self.nodes, x, dom::nf_span());
            out.push_str(&self.str_at(at, span));
        }
        let mut c = dom::first_child(&mut self.nodes, x);
        while c >= 0 {
            self.text_into(c, out);
            c = dom::node_at(&mut self.nodes, c, dom::nf_next());
        }
    }

    pub fn tag_name(&mut self, el: i32) -> String {
        // BOUND FIRST, because both arguments borrow `nodes` mutably and
        // Rust will not have two at once. The same shape the generated code
        // uses wherever kin nests two arena reads in one call.
        let at = dom::node_at(&mut self.nodes, el, dom::nf_start());
        let span = dom::node_at(&mut self.nodes, el, dom::nf_span());
        self.str_at(at, span)
    }

    pub fn attr(&mut self, el: i32, name: &str) -> String {
        let mut a = dom::node_at(&mut self.nodes, el, dom::nf_attrs());
        while a >= 0 {
            // EVERY READ BOUND BEFORE THE NEXT, for the reason `tag_name`
            // gives: kin emits `&mut` for a read and Rust allows one at a
            // time.
            let nat = dom::attr_at(&mut self.attrs, a, dom::af_name());
            let nsp = dom::attr_at(&mut self.attrs, a, dom::af_name_span());
            let vat = dom::attr_at(&mut self.attrs, a, dom::af_value());
            let vsp = dom::attr_at(&mut self.attrs, a, dom::af_value_span());
            let nx = dom::attr_at(&mut self.attrs, a, dom::af_next());
            if self.str_at(nat, nsp) == name {
                return self.str_at(vat, vsp);
            }
            a = nx;
        }
        String::new()
    }

    /// Whether the element carries the attribute AT ALL, which is a different
    /// question from what its value is.
    ///
    /// HTML'S BOOLEAN ATTRIBUTES ARE WHY THIS IS NOT `!attr(el, n).is_empty()`.
    /// `<audio controls>` has a `controls` whose value is the empty string, and
    /// `attr` cannot tell that from an `<audio>` carrying no `controls` at all --
    /// so HTML §15.4.1's "when it is exposing a user interface" was a question
    /// NO HOST COULD ANSWER, and the roadmap recorded the gap as `alt` not being
    /// exposed when what was missing was presence.
    pub fn has_attr(&mut self, el: i32, name: &str) -> bool {
        let mut a = dom::node_at(&mut self.nodes, el, dom::nf_attrs());
        while a >= 0 {
            let nat = dom::attr_at(&mut self.attrs, a, dom::af_name());
            let nsp = dom::attr_at(&mut self.attrs, a, dom::af_name_span());
            let nx = dom::attr_at(&mut self.attrs, a, dom::af_next());
            if self.str_at(nat, nsp) == name {
                return true;
            }
            a = nx;
        }
        false
    }

    /// What the element REPRESENTS, in HTML §15.4's own vocabulary — the third
    /// argument `tags/un-effective` and `tags/un-forces-none` take.
    ///
    /// §15.4 SAYS EIGHT ELEMENTS *CAN BE* REPLACED, and for four of them whether
    /// one IS depends on what it represents, which is a question about a
    /// RESOURCE. kin holds the rule; this is the host answering the question,
    /// which is what `rp-unsaid` was the placeholder for.
    ///
    /// AND IT IS ASKED PER CONDITION, because each of §15.4's sentences asks
    /// about something different: an `audio` about its controls, an `img` about
    /// its image and then its text, an `object` about its data.
    fn represents(&mut self, el: i32, cn: i32) -> i32 {
        if cn == tags::cn_interface() {
            // §15.4.1: `WHEN IT IS EXPOSING A USER INTERFACE`. A `controls`
            // attribute is what asks for one, and PRESENCE is the test -- the
            // value of a boolean attribute says nothing.
            if self.has_attr(el, "controls") {
                return tags::rp_resource();
            }
            return tags::rp_nothing();
        }
        if cn == tags::cn_text() {
            // §15.4.2's five branches, IN ORDER, which is what makes this a
            // chain and not a table.
            //
            // AN `input` IS NEVER THE TEXT BRANCH: the fifth branch is an image
            // button, and a button that cannot show its image is still a
            // replaced box. Only an `img` reaches the third.
            if self.images.contains_key(&el) {
                return tags::rp_resource();
            }
            // AND AN UNATTEMPTED FETCH IS NOT A FAILED ONE, which is the whole
            // of §15.4.2's second branch: `an img element that is a key part of
            // the content but ... the image is not available` is still a
            // REPLACED element. So a document whose resolve phase has not run
            // says nothing, and one whose has says the text.
            if !self.resolved {
                return tags::rp_unsaid();
            }
            if self.tag_name(el) == "img" && !self.attr(el, "alt").is_empty() {
                // THE THIRD BRANCH: `an img element that represents some text
                // and the user agent does not expect this to change` is `a
                // NON-REPLACED phrasing element whose content is the text`. And
                // nome never expects it to change, because nothing in a print
                // run fetches twice.
                return tags::rp_text();
            }
            // THE FOURTH BRANCH, and it is still replaced: `a replaced element
            // whose natural dimensions are 0`. This is the answer the corpus
            // already states -- `an <img> with no src is still an empty
            // replaced box` -- so nothing that predates the question moves.
            return tags::rp_nothing();
        }
        if cn == tags::cn_resource() {
            // §15.4: `An object element that represents an image, plugin, or its
            // content navigable` is replaced, and `Other object elements are
            // expected to be treated as ordinary elements` -- so an object whose
            // data arrived is its resource, and one whose data did not is
            // nothing, which is what makes its FALLBACK CONTENT render.
            // THREE STATES, AND THE THIRD IS THE ONE A GATE ROW FOUND MISSING.
            // Arrived is its resource; SETTLED as nothing is nothing, which is
            // what renders the fallback; and no answer yet -- the phase has not
            // run, or the resolver said NOT YET -- leaves the element exactly
            // what it was before there was a question, which is replaced.
            return match self.objects.get(&el) {
                Some(true) => tags::rp_resource(),
                Some(false) => tags::rp_nothing(),
                None => tags::rp_unsaid(),
            };
        }
        tags::rp_unsaid()
    }

    /// The document element — `<html>` in an HTML document — which is the
    /// first ELEMENT child of the root, and the root itself when there is
    /// none.
    ///
    /// THE GO HALF HAD THIS AND THIS ONE DID NOT, which nothing could report:
    /// `bb hosts` compares the four trees' `@kin:link` annotations and the
    /// embedder API carries none (D567), and `bb embedders` compiles each
    /// tree without comparing them. SPEC §8 says the two are the same shape;
    /// until something asks, "the same shape" is a sentence rather than a
    /// gate. See the parking lot. D602.
    pub fn document_element(&mut self) -> i32 {
        let mut c = dom::first_child(&mut self.nodes, self.root);
        while c >= 0 {
            if dom::node_at(&mut self.nodes, c, dom::nf_kind()) == dom::nk_element() {
                return c;
            }
            c = dom::node_at(&mut self.nodes, c, dom::nf_next());
        }
        self.root
    }

    /// Every element, shadow trees included, in document order — the order a
    /// cascade walks them in.
    pub fn elements(&mut self) -> Vec<i32> {
        let mut out = Vec::new();
        let mut stack = vec![self.root];
        // AN EXPLICIT STACK rather than recursion, and the order is the Go
        // half's: self, then the shadow root's children, then the light
        // children. Pushing in reverse is what keeps a stack in that order.
        while let Some(n) = stack.pop() {
            if dom::node_at(&mut self.nodes, n, dom::nf_kind()) == dom::nk_element() {
                out.push(n);
            }
            let mut kids: Vec<i32> = Vec::new();
            let sh = dom::node_at(&mut self.nodes, n, dom::nf_shadow());
            if sh >= 0 {
                let mut c = dom::first_child(&mut self.nodes, sh);
                while c >= 0 {
                    kids.push(c);
                    c = dom::node_at(&mut self.nodes, c, dom::nf_next());
                }
            }
            let mut c = dom::first_child(&mut self.nodes, n);
            while c >= 0 {
                kids.push(c);
                c = dom::node_at(&mut self.nodes, c, dom::nf_next());
            }
            for k in kids.into_iter().rev() {
                stack.push(k);
            }
        }
        out
    }

    fn ord_for(&mut self, origin: i32) -> usize {
        if let Some(i) = self.lys.iter().position(|(o, _)| *o == origin) {
            return i;
        }
        self.lys.push((origin, port::Cells::new()));
        self.ly_text.push((origin, port::Cells::new()));
        self.ords.push((origin, port::Cells::new()));
        self.lys.len() - 1
    }

    /// Does a media query list match this document's medium? A list that
    /// does not parse becomes `not all` — Media Queries 4 says so in those
    /// words — which does not match.
    fn media_matches(&mut self, list: &str) -> bool {
        let mb = list.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &mb);
        let n = port::cells_len(&mut toks);
        let mut prog = port::Cells::new();
        media::parse_media(&mut prog, &mut port::Cells::new(),
                           &mut port::Cells::new(), &mb, &mut toks, 0, n);
        let mut medium = self.medium();
        let mut lctx = self.length_context();
        media::matches(&mut port::Cells::new(), &mut prog, &mut medium,
                       &mut lctx) == 1
    }

    fn medium(&mut self) -> port::Cells {
        let mut c = port::Cells::new();
        for _ in 0..media::media_size() {
            port::cells_push(&mut c, 0);
        }
        let mut set = |name: &str, v: i32| {
            let nb = name.as_bytes();
            let r = media::feature_row(nb, 0, nb.len() as i32);
            if r >= 0 {
                port::cells_set(&mut c, r * media::mc_stride(), v);
            }
        };
        let w = self.cfg.viewport_width;
        let h = self.cfg.viewport_height;
        set("width", w);
        set("height", h);
        set("device-width", w);
        set("device-height", h);
        // AND THE THREE DERIVED FROM THOSE TWO, which this host did not set at all
        // until P7.4's full-corpus arm (D805) -- so `orientation` answered whatever an
        // unset slot happens to mean and `@media (orientation: landscape)` did not
        // match an 800x600 page. The Go half's comment is the argument: they are the
        // same fact asked a different way, and an engine that answered `portrait` for
        // an 800x600 page while answering 800 for its width would be disagreeing with
        // itself.
        //
        // A KEYWORD BY ITS CODE AND NOT BY A NUMBER, because `keyword_code` is where
        // the spelling lives -- a position written here would drift the moment webref
        // reordered an alternative, silently.
        let mut key = |name: &str, word: &str| {
            let nb = name.as_bytes();
            let r = media::feature_row(nb, 0, nb.len() as i32);
            if r < 0 {
                return;
            }
            let wb = word.as_bytes();
            let k = media::keyword_code(wb, 0, wb.len() as i32, r);
            if k < 0 {
                return;
            }
            port::cells_set(&mut c, r * media::mc_stride(), k);
        };
        if w > h {
            key("orientation", "landscape");
        } else {
            key("orientation", "portrait");
        }
        // A RATIO IS A QUOTIENT AND NOT A PAIR, at a millionth, for the reason
        // `ratio-at` gives: cross-multiplying two ratios at any useful scale does not
        // fit an i32. In i64 here and narrowed once, because 800px at a sixty-fourth
        // times a million is eleven digits.
        let mut ratio = |name: &str, w: i32, h: i32| {
            if h <= 0 {
                return;
            }
            let nb = name.as_bytes();
            let r = media::feature_row(nb, 0, nb.len() as i32);
            if r >= 0 {
                let q = w as i64 * 1000000 / h as i64;
                port::cells_set(&mut c, r * media::mc_stride(), q as i32);
            }
        };
        ratio("aspect-ratio", w, h);
        ratio("device-aspect-ratio", w, h);
        port::cells_set(&mut c, media::media_type_slot(), media::mc_print());
        c
    }

    fn length_context(&mut self) -> port::Cells {
        let mut c = port::Cells::new();
        cssvalues::ctx_fill(
            &mut c,
            self.cfg.root_font_size,
            self.cfg.root_font_size,
            0,
            0,
            0,
            0,
            self.cfg.viewport_width,
            self.cfg.viewport_height,
            0,
        );
        c
    }

    /// The page box and page area `@page` makes of a medium (D959): three rows
    /// of `pcx-geo-stride` into `geo` -- the first page, a left page and a
    /// right page. THE MEDIUM IS THE DEFAULT SHEET, so a document with no
    /// `@page` gets the page it always had; a vertical medium keeps it (parked).
    /// The Go half's comment is the argument.
    fn page_geometry(&mut self, m: &Medium, geo: &mut port::Cells) {
        let prog = round::rd_progression(m.mode, m.dir);
        for k in 0..3 {
            let (mut dh, mut first, mut left, mut right) = (m.next_room, 0, 0, 0);
            match k {
                0 => {
                    dh = m.first_room;
                    first = 1;
                    right = round::rd_page_right(0, prog);
                    left = 1 - right;
                }
                1 => left = 1,
                _ => right = 1,
            }
            if wm::wm_vertical(m.mode) == 1 {
                for v in [m.inline, dh, 0, 0, m.inline, dh] {
                    port::cells_push(geo, v);
                }
                continue;
            }
            let mut cand = port::Cells::new();
            for i in 0..self.sheets.len() {
                let Sheet { src, rules, decls, toks, owner, applies, origin, .. } =
                    &mut self.sheets[i];
                let oi = self.ords.iter().position(|(o, _)| o == origin).unwrap();
                let from = cascade::cand_count(&mut cand);
                pagectx::pcx_collect(&mut cand, rules, decls, &mut port::Cells::new(),
                    owner, &mut self.ords[oi].1, applies, src, toks, &[], 0, 0,
                    first, 0, left, right, i as i32, *origin);
                pagectx::pcx_only_size(&mut cand, decls, src, toks, from);
            }
            // THE WINNER'S SHEET AND TOKEN RANGE.
            let value = |cand: &mut port::Cells, sheets: &mut Vec<Sheet>, prop: i32|
                -> Option<(usize, i32, i32)> {
                let w = cascade::cc_winner(cand, prop);
                if w < 0 {
                    return None;
                }
                let which = cascade::cand_at(cand, w, cascade::cf_sheet()) as usize;
                let decl = cascade::cand_at(cand, w, cascade::cf_decl());
                let s = &mut sheets[which];
                let from = sheet::decl_at(&mut s.decls, decl, sheet::df_value());
                let to = sheet::decl_at(&mut s.decls, decl, sheet::df_value_end());
                Some((which, from, to))
            };
            let mut size = port::Cells::new();
            let mut kind = pagectx::pcx_size_invalid();
            if let Some((which, from, to)) = value(&mut cand, &mut self.sheets, -1) {
                let mut ctx = self.length_context();
                let s = &mut self.sheets[which];
                kind = pagectx::pcx_size(&mut size, &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(), &mut ctx,
                    &s.src, &mut s.toks, from, to);
            }
            let mut row = port::Cells::new();
            pagectx::pcx_page_box(&mut row, kind, &mut size, m.inline, dh);
            let w = port::cells_at(&mut row, 0);
            let h = port::cells_at(&mut row, 1);
            // A MARGIN'S PERCENTAGE IS OF ITS OWN AXIS (§3).
            let mut margin = |name: &str, basis: i32| -> i32 {
                let prop = propname::property_row(name.as_bytes(), 0, name.len() as i32);
                match value(&mut cand, &mut self.sheets, prop) {
                    None => 0,
                    Some((which, from, to)) => {
                        let mut ctx = self.length_context();
                        port::cells_set(&mut ctx, cssvalues::cx_basis(), basis);
                        port::cells_set(&mut ctx, cssvalues::cx_basis_ok(), 1);
                        let s = &mut self.sheets[which];
                        pagectx::pcx_used(&mut port::Cells::new(), &mut port::Cells::new(),
                            &mut port::Cells::new(), &mut ctx, &s.src, &mut s.toks,
                            from, to, 0)
                    }
                }
            };
            let mt = margin("margin-top", h);
            let mr = margin("margin-right", w);
            let mb = margin("margin-bottom", h);
            let ml = margin("margin-left", w);
            pagectx::pcx_page_area(&mut row, mt, mr, mb, ml);
            for i in 0..pagectx::pcx_geo_stride() {
                let v = port::cells_at(&mut row, i);
                port::cells_push(geo, v);
            }
        }
    }
}

impl Engine {
    /// The registry comment recording what this engine's registry is, or
    /// empty when nothing is registered. Built through
    /// `annot/write-registry` rather than by joining strings, because a name
    /// or token may need escaping (D183, D184).
    fn registry_comment(&self) -> String {
        if self.cfg.expanders.is_empty() {
            return String::new();
        }
        let mut reg = port::Cells::new();
        let mut text = port::Cells::new();
        for r in self.cfg.expanders.iter() {
            let mut nb = r.name.as_bytes().to_vec();
            let (tat, tspan) = if r.has_token {
                let at = nb.len() as i32;
                nb.extend_from_slice(r.token.as_bytes());
                (at, r.token.len() as i32)
            } else {
                (0, -1)
            };
            registry::register(&mut reg, &mut text, &nb, 0,
                               r.name.len() as i32, tat, tspan);
        }
        let mut out = port::Cells::new();
        annot::write_registry(&mut out, &mut reg, &mut text);
        let mut s = String::from("<!--");
        for i in 0..port::cells_len(&out) {
            if let Some(c) = char::from_u32(port::cells_at(&mut out, i) as u32) {
                s.push(c);
            }
        }
        s.push_str("-->");
        s
    }

    /// Interns the registrations into a DOCUMENT'S text arena. Per document,
    /// not per engine — D224.
    fn registry_for(&self, d: &mut Document) -> port::Cells {
        let mut reg = port::Cells::new();
        for r in self.cfg.expanders.iter() {
            let mut nb = r.name.as_bytes().to_vec();
            let (tat, tspan) = if r.has_token {
                let at = nb.len() as i32;
                nb.extend_from_slice(r.token.as_bytes());
                (at, r.token.len() as i32)
            } else {
                (0, -1)
            };
            registry::register(&mut reg, &mut d.text, &nb, 0,
                               r.name.len() as i32, tat, tspan);
        }
        reg
    }

    /// SPEC §8's stage 0 plus stage 1.
    ///
    /// AND IT IS THREE CALLS WITH A NAME EACH, because SPEC §2.0.3 says the
    /// expansion loop belongs to the HOST and one of the hosts cannot block.
    /// `parse` is stage 0, `run_fixpoint` is the loop, `settle` is everything
    /// stage 1 does after it — and a host that must await between naming an
    /// element and applying its answer calls the first and the third and runs
    /// the middle itself, through `Driver`. This one still does all three in a
    /// row, because Rust can block and an expander written against this binding
    /// should read as straight-line code.
    /// Runs SPEC §2.2's loop and answers the `Projection` it settled on.
    ///
    /// THE LOOP IS THE HOST'S, which SPEC §2.2.1 says and D824 established: TEXT is
    /// one of the five stages, shaping needs a font, and the pass is a loop over
    /// paragraphs a kin module cannot hold -- so no kin function can run a whole
    /// round. kin owns the three stages in the middle (`rd_run`), the comparison,
    /// the cap and the tie-break (`nome.settle`); this owns the sequence.
    ///
    /// AND TEXT IS NOT WIRED YET, the one stage missing and stated rather than
    /// hidden: `lines` goes in empty, so a paragraph contributes no line boxes.
    /// `nome.para` exists (D682) and the loop over paragraphs that feeds it is the
    /// next slice; a document of BLOCKS is unaffected.
    ///
    /// THREE ARENAS GO IN EMPTY ON PURPOSE and each means something: `brk` empty
    /// means every box at its INITIAL break values, which `bl_break_at` answers by
    /// reading off the end deliberately; `flts` empty means no floats; `lines` empty
    /// is the TEXT gap. None is a placeholder for a number nobody computed.
    /// SPEC §8's `emit(projection) → bytes`: a projection as a PDF file.
    ///
    /// THE LOOP OVER PAGES IS THE HOST'S, for the same reason the loop over rounds
    /// and the loop over paragraphs are (D208, D824): each page's display list is
    /// an arena, and a kin module cannot hold a collection of arenas.
    pub fn emit(&self, p: &mut Projection, d: &mut Document) -> Vec<u8> {
        let mut streams = port::Cells::new();
        let mut index = port::Cells::new();
        let mut sizes = port::Cells::new();
        let mut ops = port::Cells::new();
        let pages = p.pages();
        // THE PICTURES, one row an image id. ONLY A JPEG IS GIVEN BYTES, because
        // only a JPEG passes through whole (SPEC §2.3); a row with no bytes is how
        // `pd_ops` is told not to write a `Do` for it.
        let mut imgbytes = port::Cells::new();
        let mut images = port::Cells::new();
        // ONE FILE'S BYTES ONCE (D929); see the Go host's emit.
        let mut seen_row: HashMap<(String, Vec<u8>), Vec<i32>> = HashMap::new();
        let mut row_of = |pic: Option<(String, Vec<u8>)>, imgbytes: &mut port::Cells| -> Vec<i32> {
            match pic {
                None => image_row(None, imgbytes),
                Some(p) => {
                    if let Some(r) = seen_row.get(&p) {
                        return r.clone();
                    }
                    let r = image_row(Some(p.clone()), imgbytes);
                    seen_row.insert(p, r.clone());
                    r
                }
            }
        };
        for el in d.image_elements(self) {
            let pic = d.picture_of(el);
            for v in row_of(pic, &mut imgbytes) {
                port::cells_push(&mut images, v);
            }
        }
        // AND THE BACKGROUND PICTURES AFTER THEM, in the same table: the two are
        // numbered from nought by two walks, so the backgrounds start at `bg_base`
        // and `dl_flatten_tiles` adds it to every tile.
        let bg_base = d.image_elements(self).len() as i32;
        for el in d.bg_image_elements(self) {
            // EACH LAYER'S PICTURE, top first (D930).
            for ly in d.bg_layers(el) {
                for v in row_of(Some((ly.1, ly.2)), &mut imgbytes) {
                    port::cells_push(&mut images, v);
                }
            }
        }
        // A TILE IS A TILING PATTERN (D856), which `pd_ops` records in
        // `patterns` -- one row a tile, across every page -- and `pd_file` writes.
        let mut patterns = port::Cells::new();
        // AN OPACITY GROUP IS A FORM (D919), which `pd_ops` cuts out of the
        // page into `gforms` -- one row a group, across every page -- and its
        // bytes into `gbytes`, and `pd_body` writes as a transparency group.
        let mut gforms = port::Cells::new();
        let mut gbytes = port::Cells::new();
        for pg in 0..pages {
            let mut tape = port::Cells::new();
            p.display_list(self, d, pg, &mut tape);
            // THE AREA IN ITS BOX (D959): flipped against the box less the top
            // margin, and moved right by the left one ahead of everything else.
            let flip = p.flip(pg);
            pdfdl::pd_ops(&mut tape, flip, &mut images, bg_base, pg, &mut patterns,
                          &mut ops, &mut gforms, &mut gbytes);
            let mut shift = port::Cells::new();
            let left = p.area_left(pg);
            pdfdl::pd_shift(&mut shift, left);
            let at = port::cells_len(&mut streams);
            let moved = port::cells_len(&mut shift);
            let many = port::cells_len(&mut ops);
            port::cells_push(&mut index, at);
            port::cells_push(&mut index, moved + many);
            for i in 0..moved {
                let v = port::cells_at(&mut shift, i);
                port::cells_push(&mut streams, v);
            }
            for i in 0..many {
                let v = port::cells_at(&mut ops, i);
                port::cells_push(&mut streams, v);
            }
            let w = p.box_width(pg);
            let h = p.box_height(pg);
            port::cells_push(&mut sizes, w);
            port::cells_push(&mut sizes, h);
        }
        // AND THE FONT, when any page drew a glyph. `keep` is the set of glyph
        // ids the document used, and an EMPTY one is how `pd_file` is told there
        // is no text. THE WHOLE FACE IS EMBEDDED AND NOT A SUBSET, which is a
        // slice of its own -- a whole face is a larger file, not a wrong one.
        // ONE `keep` PER FACE (D898): a glyph id means nothing outside its own
        // font, so each run's ids go to the face the tape says drew them.
        let mut keeps: HashMap<i32, (port::Cells, Vec<i32>)> = HashMap::new();
        // THE PAIRS ARE THE PROJECTION'S, which the TEXT stage wrote.
        let mut uni = p.uni_pairs();
        // AND EVERY DISTINCT ALPHA BELOW 255, which the page's `/ExtGState` has
        // to declare so that `pd_ops`' `/A128 gs` resolves.
        let mut alphas = port::Cells::new();
        let mut seen_alpha: Vec<i32> = Vec::new();
        for pg in 0..pages {
            let mut tape = port::Cells::new();
            p.display_list(self, d, pg, &mut tape);
            let mut at = 0;
            let n = port::cells_len(&mut tape);
            while at < n {
                let op = displaylist::dl_op(&mut tape, at);
                let word = if op == displaylist::dl_fill() {
                    Some(displaylist::dl_fill_colour(&mut tape, at))
                } else if op == displaylist::dl_glyphs() {
                    Some(displaylist::dl_glyph_colour(&mut tape, at))
                } else if op == displaylist::dl_group() {
                    // A GROUP'S ALPHA IS A BYTE AND NOT A WORD, so it is put
                    // where `pd_alpha` finds it.
                    Some(displaylist::dl_group_alpha(&mut tape, at) << 24)
                } else {
                    None
                };
                if let Some(w) = word {
                    let a = pdfdl::pd_alpha(w);
                    if a < 255 && !seen_alpha.contains(&a) {
                        seen_alpha.push(a);
                        port::cells_push(&mut alphas, a);
                    }
                }
                if displaylist::dl_op(&mut tape, at) == displaylist::dl_glyphs() {
                    let g = displaylist::dl_glyph_count(&mut tape, at);
                    let f = displaylist::dl_glyph_font(&mut tape, at);
                    let entry = keeps.entry(f).or_insert_with(|| (port::Cells::new(), Vec::new()));
                    for k in 0..g {
                        let id = displaylist::dl_glyph_id(&mut tape, at, k);
                        if !entry.1.contains(&id) {
                            entry.1.push(id);
                            port::cells_push(&mut entry.0, id);
                        }
                    }
                }
                at = displaylist::dl_next(&mut tape, at);
            }
        }
        // A DOCUMENT OF NO PAGES IS NO FILE, asked FIRST because the fonts are
        // written before `pd_body`.
        if pdfdl::pd_pages(&mut index) <= 0 {
            return Vec::new();
        }
        let mut buf = port::Cells::new();
        let mut out = port::Cells::new();
        let mut xref = port::Cells::new();
        let mut base = port::Cells::new();
        let mut tmp = port::Cells::new();
        let mut xobjects = port::Cells::new();
        let (mut flags, mut fbytes, mut lo, mut dir) = (port::Cells::new(),
            port::Cells::new(), port::Cells::new(), port::Cells::new());
        let (mut zout, mut ztmp, mut zst, mut zhead) = (port::Cells::new(),
            port::Cells::new(), port::Cells::new(), port::Cells::new());
        let (mut zprev, mut zbest, mut ztoks) = (port::Cells::new(),
            port::Cells::new(), port::Cells::new());
        pdfwrite::pw_begin(&mut out, &mut xref);
        // EACH FACE A PAGE DREW EMBEDDED ONCE (D898), at its face's index in
        // `fonts`; a face nothing drew is -1. The Go host has the rest.
        let mut fonts = port::Cells::new();
        for f in 0..d.face_count() {
            let keep = match keeps.get_mut(&(f as i32)) {
                Some((k, _)) if port::cells_len(k) > 0 => k,
                _ => {
                    port::cells_push(&mut fonts, -1);
                    continue;
                }
            };
            let face = d.face_bytes(f);
            let mut sub = port::Cells::new();
            for b in &face {
                port::cells_push(&mut sub, *b as i32);
            }
            let name = if f > 0 { format!("Nome{}", f) } else { "Nome".to_string() };
            let mut fname = port::Cells::new();
            for b in name.as_bytes() {
                port::cells_push(&mut fname, *b as i32);
            }
            let mut funi = port::Cells::new();
            para::pa_uni_face(&mut uni, f as i32, &mut funi);
            let obj = pdfdl::pd_font(&face, &mut sub, keep, &mut fname, &mut funi,
                                     1, &mut out, &mut xref, &mut base, &mut tmp,
                                     &mut flags, &mut fbytes, &mut lo, &mut dir,
                                     &mut zout, &mut ztmp, &mut zst, &mut zhead,
                                     &mut zprev, &mut zbest, &mut ztoks);
            if obj < 0 {
                return Vec::new();
            }
            port::cells_push(&mut fonts, obj);
        }
        while port::cells_len(&fonts) > 0
            && port::cells_at(&fonts, port::cells_len(&fonts) - 1) < 0 {
            let last = port::cells_len(&fonts) - 1;
            port::cells_drop(&mut fonts, last);
        }
        // AND THE LINKS (D956); the Go host's comment has the rest.
        let mut annots = port::Cells::new();
        let mut abytes = port::Cells::new();
        {
            let mut placed_links = port::Cells::new();
            round::rd_place_links(&mut p.placed, &mut p.windows, &mut d.link_rows,
                                  &mut placed_links);
            let base = d.base_url();
            let res = resources::Resources::new(&base);
            let rows = port::cells_len(&placed_links) / round::rd_link_stride();
            for r in 0..rows {
                let at = r * round::rd_link_stride();
                let pg = port::cells_at(&placed_links, at);
                let a = port::cells_at(&placed_links, at + 1);
                let href = d.attr(a, "href").trim().to_string();
                let mut rect = port::Cells::new();
                let (x, y) = (port::cells_at(&placed_links, at + 2), port::cells_at(&placed_links, at + 3));
                let (w, h) = (port::cells_at(&placed_links, at + 4), port::cells_at(&placed_links, at + 5));
                let (left, flip) = (p.area_left(pg), p.flip(pg));
                link::lk_flip(&mut rect, x + left, y, w, h, flip);
                // A PLACE IN THIS DOCUMENT (D957); the Go host's comment has the rest.
                if let Some(name) = href.strip_prefix('#') {
                    let q = d.placement_of_id(&mut p.placed, name);
                    if q >= 0 {
                        let tp = round::rd_fp_at(&mut p.placed, q, round::rd_fp_page());
                        let ty = round::rd_fp_at(&mut p.placed, q, round::rd_fp_block());
                        let top = p.flip(tp) - ty;
                        for v in [pg, link::lk_goto(), port::cells_at(&rect, 0),
                                  port::cells_at(&rect, 1), port::cells_at(&rect, 2),
                                  port::cells_at(&rect, 3), tp, top] {
                            port::cells_push(&mut annots, v);
                        }
                    }
                    continue;
                }
                let u = match res.resolve(&href) {
                    Some((u, _)) => u,
                    None => continue,
                };
                for v in [pg, link::lk_uri(), port::cells_at(&rect, 0), port::cells_at(&rect, 1),
                          port::cells_at(&rect, 2), port::cells_at(&rect, 3),
                          port::cells_len(&abytes), u.len() as i32] {
                    port::cells_push(&mut annots, v);
                }
                for c in u.bytes() {
                    port::cells_push(&mut abytes, c as i32);
                }
            }
        }
        // AND THE OUTLINE (D958); the Go host's comment has the rest.
        let mut marks = port::Cells::new();
        let mut mbytes = port::Cells::new();
        {
            let mut seen = std::collections::HashSet::new();
            let n = d.box_count(self);
            for b in 0..n {
                let el = d.box_at(self, b, boxtree::bf_el());
                if el < 0 || !seen.insert(el)
                    || dom::node_at(&mut d.nodes, el, dom::nf_kind()) != dom::nk_element() {
                    continue;
                }
                let level: i32 = match d.value(el, "bookmark-level").trim().parse() {
                    Ok(v) => v,
                    Err(_) => continue,
                };
                if level < 1 {
                    continue;
                }
                let q = round::rd_first_placement(&mut p.placed, b);
                if q < 0 {
                    continue;
                }
                let state = if d.value(el, "bookmark-state").trim() == "closed" {
                    bookmark::bo_closed()
                } else {
                    bookmark::bo_open()
                };
                let title = d.bookmark_label(el);
                let tp = round::rd_fp_at(&mut p.placed, q, round::rd_fp_page());
                let top = p.flip(tp) - round::rd_fp_at(&mut p.placed, q, round::rd_fp_block());
                for v in [level, state, tp, top, port::cells_len(&mbytes), title.len() as i32] {
                    port::cells_push(&mut marks, v);
                }
                for c in title.bytes() {
                    port::cells_push(&mut mbytes, c as i32);
                }
            }
        }
        if pdfdl::pd_body(&mut streams, &mut index, &mut sizes, &mut fonts,
                          &mut alphas, &mut imgbytes, &mut images,
                          &mut xobjects, &mut buf, &mut port::Cells::new(),
                          &mut out, &mut xref, 1, &mut zout, &mut ztmp,
                          &mut zst, &mut zhead, &mut zprev, &mut zbest,
                          &mut ztoks, &mut patterns,
                          &mut port::Cells::new(), &mut gforms,
                          &mut gbytes, &mut annots, &mut abytes, &mut marks,
                          &mut mbytes) < 0 {
            return Vec::new();
        }
        let n = port::cells_len(&mut out);
        let mut file = Vec::with_capacity(n as usize);
        for i in 0..n {
            file.push(port::cells_at(&mut out, i) as u8);
        }
        file
    }

    /// SPEC §8's `render(source, medium) → bytes`: the whole engine in one call.
    /// A CONVENIENCE AND NOT A FIFTH STAGE.
    pub fn render(&self, source: &str, m: Medium) -> Vec<u8> {
        let mut d = self.expand(source);
        d.resolve(self);
        let mut p = self.project(&mut d, m);
        self.emit(&mut p, &mut d)
    }

    pub fn project(&self, d: &mut Document, m: Medium) -> Projection {
        d.box_tree(self);
        // THE PAGE `@page` MAKES OF THE MEDIUM (D959), laid out in its AREA:
        // the first page's width and height, and a left page's room after it.
        let mut m = m;
        let mut geo = port::Cells::new();
        d.page_geometry(&m, &mut geo);
        m.inline = port::cells_at(&mut geo, pagectx::pcx_geo_area_width());
        m.first_room = port::cells_at(&mut geo, pagectx::pcx_geo_area_height());
        m.next_room = port::cells_at(&mut geo,
            pagectx::pcx_geo_stride() + pagectx::pcx_geo_area_height());
        let mut facts = port::Cells::new();
        let mut model = port::Cells::new();
        d.layout_facts(self, &mut facts, &mut model);
        // EACH FLOAT'S `shape-outside` (D1032); see the Go host's `Project`.
        let mut shapes = d.float_shapes(self, &mut model);
        let root_box = d.box_tree(self);
        let (mut boxes, mut kids, _) = d.boxes.take().unwrap();

        let mut frags = port::Cells::new();
        let mut links = port::Cells::new();
        let mut results = port::Cells::new();
        let mut struts = port::Cells::new();
        let mut pagefrags = port::Cells::new();
        let mut pages = port::Cells::new();
        let mut state = port::Cells::new();
        let mut kidbuf = port::Cells::new();
        let mut cands = port::Cells::new();
        let mut tokens = port::Cells::new();
        let mut intr = port::Cells::new();
        let mut heights = port::Cells::new();
        let mut flts = port::Cells::new();
        let mut brk = port::Cells::new();
        // AND THE BREAK VALUES (D887), which went in empty.
        d.break_values(&mut boxes, &mut kids, &mut brk);
        let mut lines = port::Cells::new();
        let mut history = port::Cells::new();
        // THE PAGE SIZES, an arena rather than two numbers because
        // `rd_page_avail`/`rd_page_room` answer a FALLBACK for any page the arena
        // does not describe. So ONE ROW is all a medium with a first page and a
        // rest needs: page 0 gets its own room and the rest fall back.
        let mut sizes = port::Cells::new();
        port::cells_push(&mut sizes, m.inline);
        port::cells_push(&mut sizes, m.first_room);
        // STAGE TWO OF THE FIVE, BEFORE THE THREE `rd_run` HOLDS -- SPEC §2.2.1
        // fixes the order. It runs ONCE and not per round: a paragraph's lines
        // depend on the box tree and the cascade and on neither the page
        // assignments nor the previous round.
        let mut texts = port::Cells::new();
        let mut runs = port::Cells::new();
        let mut uni = port::Cells::new();
        let mut atomics = port::Cells::new();
        // ROUND 0 BREAKS AGAINST NO BANDS (P3.13 S4), and nothing is left over
        // from an earlier projection of this document.
        d.bands = None;
        d.auto_block.clear();
        d.text_pass(self, &mut facts, &mut model, &mut lines, &mut heights,
                    &mut texts, &mut runs, &mut uni, &mut atomics, &mut intr,
                    m.inline, m.dir);
        // AND THE INTRINSIC SIZES FOLDED UP THE TREE (D938); the Go host's
        // comment has the rest.
        if root_box >= 0 {
            intrinsic::in_fill(&mut boxes, &mut kids, &mut facts, &mut model, &mut intr,
                               root_box);
            // AND A `width: auto` INLINE-BLOCK SHRINKS TO FIT (D944); the Go
            // host's comment has the rest.
            // AND A FLEX ROW'S ITEMS ARE RESOLVED TO THEIR WIDTHS (D946).
            let flexed = round::rd_flex_widths(&mut model, &mut boxes, &mut kids, &mut facts,
                                               &mut intr, &mut port::Cells::new(),
                                               &mut port::Cells::new(), &mut port::Cells::new(),
                                               &mut port::Cells::new(), &mut port::Cells::new(),
                                               &mut port::Cells::new(), &mut port::Cells::new(),
                                               &mut port::Cells::new(),
                                               root_box, m.inline, m.dir);
            // AND A GRID'S ITEMS ARE PLACED AND ITS COLUMNS SIZED (D951).
            let mut gridcols = d.grid_columns(&mut boxes);
            let gridded = round::rd_grid_widths(&mut model, &mut boxes, &mut kids, &mut facts,
                                                &mut intr, &mut gridcols,
                                                &mut port::Cells::new(), &mut port::Cells::new(),
                                                &mut port::Cells::new(), &mut port::Cells::new(),
                                                &mut port::Cells::new(), &mut port::Cells::new(),
                                                &mut port::Cells::new(), &mut port::Cells::new(),
                                                &mut port::Cells::new(), root_box, m.inline,
                                                m.dir);
            // AND AGAIN WHILE A SHRUNK WIDTH MOVES (D967); the Go host's
            // comment has the rest.
            let mut moved = round::rd_shrink_inline_blocks(&mut model, &mut boxes, &mut kids,
                                                           &mut intr, &mut port::Cells::new(),
                                                           root_box, m.inline, m.dir)
                + flexed + gridded;
            let mut pass = 0;
            while moved > 0 && pass < 4 {
                for a in [&mut lines, &mut heights, &mut texts, &mut runs, &mut uni,
                          &mut atomics] {
                    port::cells_drop(a, 0);
                }
                d.text_pass(self, &mut facts, &mut model, &mut lines, &mut heights,
                            &mut texts, &mut runs, &mut uni, &mut atomics, &mut intr,
                            m.inline, m.dir);
                intrinsic::in_fill(&mut boxes, &mut kids, &mut facts, &mut model,
                                   &mut intr, root_box);
                moved = round::rd_shrink_inline_blocks(&mut model, &mut boxes, &mut kids,
                                                       &mut intr, &mut port::Cells::new(),
                                                       root_box, m.inline, m.dir);
                pass += 1;
            }
        }
        // AND EVERY PERCENTAGE HEIGHT, against a DEFINITE containing block's
        // (D883), after the text pass's percentage paddings (D885).
        blocklayout::bm_resolve_blocks(&mut model, &mut facts, &mut boxes, &mut kids, root_box,
                                       m.first_room);

        let mut width = 0;
        let mut rounds = 0;
        let mut status = settle::se_running();
        // THE BANDS THE CURRENT TEXT WAS BROKEN AGAINST, and this round's
        // (P3.13 S4): each round derives every paragraph's float bands from
        // where its floats landed, and when they differ from the ones the
        // text used, the text is broken again before the next round --
        // feedback BETWEEN rounds, as SPEC 2.2.1 has it, never a stage
        // revisited inside one.
        let mut text_bands = port::Cells::new();
        let mut bands = port::Cells::new();
        loop {
            // THE ARENAS ARE REUSED BETWEEN ROUNDS BY DESIGN, which is why
            // `se_push` copies out of `state`: the next round writes over it.
            // AND IT IS `rd_break` AND NOT `rd_run`. The two are INDEPENDENT
            // IMPLEMENTATIONS OF ONE QUESTION and D685 kept both on purpose:
            // `rd_run` fills a flow of FINISHED blocks into fragmentainers, which
            // is what multicol needs and cannot split a block; `rd_break` calls
            // layout with a page's ROOM, takes the token and calls again, which is
            // what a breakable document needs. A law asserts they agree wherever a
            // block is unbreakable, so this changes the answer only where the old
            // one was wrong.
            round::rd_break(&mut frags, &mut links, &mut results, &mut struts,
                            &mut kidbuf, &mut pagefrags, &mut cands,
                            &mut tokens, &mut intr, &mut heights, &mut pages,
                            &mut state, &mut boxes, &mut kids, &mut facts,
                            &mut model, &mut flts, &mut brk, &mut lines,
                            &mut sizes, root_box, m.inline, m.next_room,
                            m.mode, m.dir);
            // AND EACH PARAGRAPH'S BANDS, post-layout, from this round's
            // placements -- and one digest a box after the page assignments,
            // so a round whose bands moved is a round whose STATE moved,
            // which is what keeps `nome.settle` from calling a loop settled
            // while its text is stale.
            let mut rplaced = port::Cells::new();
            round::rd_placements(&mut frags, &mut links, &mut pagefrags, &mut sizes,
                                 m.inline, m.next_room, &mut rplaced);
            // READ THROUGH EACH PLACEMENT'S WINDOW (D1015): a paragraph split
            // across columns has pieces side by side on one page.
            let mut rwindows = port::Cells::new();
            round::rd_line_windows(&mut frags, &mut rplaced, &mut lines, &mut heights,
                                   &mut model, &mut brk, &mut port::Cells::new(),
                                   &mut rwindows);
            round::rd_para_bands(&mut frags, &mut rplaced, &mut boxes, &mut kids,
                                 &mut facts, &mut model, &mut lines, &mut rwindows,
                                 &mut shapes, &mut bands);
            round::rd_push_band_digests(&mut bands, boxtree::bx_count(&mut boxes),
                                        &mut state);
            if width == 0 {
                width = port::cells_len(&mut state);
            }
            settle::se_push(&mut history, &mut state, width);
            rounds += 1;
            // THE CAP IS A NAMED ERROR AND NOT A SILENT STOP (SPEC §2.2), and
            // nothing here can make it fire: only a loop still MOVING when the
            // rounds run out reaches it, and nothing in this pipeline can change
            // a state between rounds. Its behaviour is gated in `settletest`.
            settle::se_check_cap(&mut history, width);
            status = settle::se_status(&mut history, width);
            if status != settle::se_running() {
                break;
            }
            // THE TEXT AGAIN, ONLY WHEN THE BANDS CHANGED: a document with no
            // float never pays for it. The pass is the same one the shrink
            // loop above re-runs, with the same arenas cleared, and the
            // intrinsic sizes folded again since the pass refills the
            // paragraphs' rows.
            if round::rd_bands_same(&mut bands, &mut text_bands) == 0 {
                port::cells_drop(&mut text_bands, 0);
                for i in 0..port::cells_len(&mut bands) {
                    let v = port::cells_at(&mut bands, i);
                    port::cells_push(&mut text_bands, v);
                }
                d.bands = Some(text_bands.clone());
                for a in [&mut lines, &mut heights, &mut texts, &mut runs, &mut uni,
                          &mut atomics] {
                    port::cells_drop(a, 0);
                }
                d.text_pass(self, &mut facts, &mut model, &mut lines, &mut heights,
                            &mut texts, &mut runs, &mut uni, &mut atomics, &mut intr,
                            m.inline, m.dir);
                if root_box >= 0 {
                    intrinsic::in_fill(&mut boxes, &mut kids, &mut facts, &mut model,
                                       &mut intr, root_box);
                }
            }
        }
        // THE WINNER IS A ROUND AND THE ANSWER IS ITS STATE. For a settled loop
        // the last round would do -- D825's argument -- and the two differ only
        // for a CYCLING loop, which is exactly the case not to get wrong later.
        let won = settle::se_winner(&mut history, width);
        let mut out = port::Cells::new();
        for i in 0..width {
            port::cells_push(&mut out, port::cells_at(&mut history, won * width + i));
        }
        // THE PAGE COUNT IS THE PAGE FRAGMENTS, one per page.
        let used = port::cells_len(&mut pagefrags);
        // WHERE EVERY FRAGMENT LANDED, from the arenas the last round left behind.
        // `rd-placements` accumulates each parent's offset down the path (D832).
        let mut placed = port::Cells::new();
        round::rd_placements(&mut frags, &mut links, &mut pagefrags, &mut sizes,
                             m.inline, m.next_room, &mut placed);
        // AND WHICH LINES EACH PLACEMENT OF A PARAGRAPH HOLDS (D987).
        let mut windows = port::Cells::new();
        round::rd_line_windows(&mut frags, &mut placed, &mut lines, &mut heights,
                               &mut model, &mut brk, &mut port::Cells::new(),
                               &mut windows);
        // AND EACH MULTICOL PLACEMENT'S COLUMN RULES, on the same row (D1012).
        round::rd_column_rules(&mut frags, &mut links, &mut facts, &mut model,
                               &mut brk, &mut placed, &mut windows);
        // AND EVERY ATOMIC INLINE'S, inside its paragraph's (D927).
        round::rd_place_atomics(&mut frags, &mut placed, &mut atomics, &mut boxes,
                                &mut model, &mut windows);
        // AND EVERY INLINE-BLOCK'S (D944); the Go host's comment has the rest.
        round::rd_inline_blocks(&mut frags, &mut links, &mut results, &mut struts,
                                &mut kidbuf, &mut cands, &mut port::Cells::new(),
                                &mut boxes, &mut kids, &mut facts, &mut model,
                                &mut flts, &mut brk, &mut lines, &mut intr,
                                &mut heights, &mut placed, &mut atomics, &mut windows,
                                m.mode, m.dir);
        // AND EVERY OUT-OF-FLOW BOX'S (P3.16); the Go host's comment has the rest.
        let mut fixed = port::Cells::new();
        let mut abs = port::Cells::new();
        let mut posn = port::Cells::new();
        let mut rel = port::Cells::new();
        let mut relpct = port::Cells::new();
        d.positioned_rows(&mut boxes, &mut fixed, &mut abs, &mut posn, &mut rel, &mut relpct);
        if port::cells_len(&mut fixed) > 0 || port::cells_len(&mut abs) > 0 {
            let mut oof = port::Cells::new();
            let mut oftok = port::Cells::new();
            let mut poi = port::Cells::new();
            let mut pob = port::Cells::new();
            // THE STATIC POSITIONS FIRST (D942); the Go host's comment has the rest.
            round::rd_statics(&mut frags, &mut links, &mut boxes, &mut kids, &mut model,
                              &mut posn, &mut lines, &mut heights, &mut facts,
                              &mut port::Cells::new(), &mut fixed, 0);
            round::rd_fixed(&mut frags, &mut links, &mut results, &mut struts,
                            &mut kidbuf, &mut oof, &mut oftok, &mut cands, &mut poi,
                            &mut pob, &mut boxes, &mut kids, &mut facts, &mut model,
                            &mut flts, &mut brk, &mut lines, &mut intr, &mut heights,
                            &mut fixed, &mut sizes, used, m.inline, m.next_room, m.mode,
                            m.dir);
            round::rd_place_out(&mut frags, &mut links, &mut oof, &mut placed);
            round::rd_statics(&mut frags, &mut links, &mut boxes, &mut kids, &mut model,
                              &mut posn, &mut lines, &mut heights, &mut facts,
                              &mut port::Cells::new(), &mut abs, 1);
            round::rd_absolute(&mut frags, &mut links, &mut results, &mut struts,
                               &mut kidbuf, &mut oof, &mut oftok, &mut cands, &mut poi,
                               &mut pob, &mut port::Cells::new(), &mut boxes, &mut kids,
                               &mut facts, &mut model, &mut flts, &mut brk, &mut lines,
                               &mut intr, &mut heights, &mut abs, &mut posn, &mut out,
                               m.inline, m.first_room, m.mode, m.dir);
            round::rd_place_out(&mut frags, &mut links, &mut oof, &mut placed);
        }
        // A PERCENTAGE OFFSET (D966) needs the containing block's laid-out size.
        round::rd_rel_percent(&mut rel, &mut relpct, &mut boxes, &mut kids, &mut frags,
                              &mut model, &mut placed, &mut port::Cells::new());
        // AND LAST, §9.4.3's SHIFT (D940).
        round::rd_place_shift(&mut boxes, &mut kids, &mut rel, &mut port::Cells::new(),
                              &mut placed);
        d.boxes = Some((boxes, kids, root_box));
        Projection {
            state: out,
            boxes: width,
            pages: used,
            rounds,
            settled: status == settle::se_settled(),
            frags,
            placed,
            windows,
            mode: m.mode,
            texts,
            runs,
            uni,
            inline: m.inline,
            first_room: m.first_room,
            next_room: m.next_room,
            geo,
            prog: round::rd_progression(m.mode, m.dir),
        }
    }

    pub fn expand(&self, source: &str) -> Document {
        let mut d = self.parse(source);
        // EVERY ACQUISITION RELEASED WHEN THE RUN ENDS, INCLUDING WHEN IT ENDS IN AN
        // ERROR -- SPEC §2.0.2. Rust has no `defer`, so the sweep is a Drop: a panic
        // inside an expander unwinds through this and the provider still gets its
        // things back. Scoped to the FIXPOINT and nothing else, which is what the Go
        // half's deferred `releaseAll` is scoped to as well -- stage 1 is where an
        // expander runs and therefore the only place one can acquire.
        {
            let mut guard = ReleaseGuard { d: &mut d };
            self.run_fixpoint(guard.d);
        }
        self.settle(&mut d);
        d
    }

    /// SPEC §8's stage 0 alone: the source parsed, with the registry comment
    /// prepended and the quirks bit kept.
    pub fn parse(&self, source: &str) -> Document {
        // THE REGISTRY COMMENT GOES INTO THE DOCUMENT — D225. Without it
        // every element the engine annotates reads as stale and is offered
        // again, for ever.
        let full = format!("{}{}", self.registry_comment(), source);
        let b = full.as_bytes().to_vec();
        let mut d = Document::empty(self.cfg.clone());
        // THE STATE ARENA IS KEPT, not handed over fresh and dropped: the
        // builder decides the document's quirks mode while parsing and
        // writes it into `st-doc-quirks`. D571.
        let mut st = port::Cells::new();
        d.root = tree::build(
            &b,
            &mut d.nodes,
            &mut d.attrs,
            &mut d.text,
            &mut port::Cells::new(),
            &mut st,
            &mut port::Cells::new(),
            &mut port::Cells::new(),
        );
        d.quirks = port::cells_at(&mut st, tree::st_doc_quirks()) == 1;
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REMOVED -- and read HERE,
        // because the comment prepended above is in the tree now and a later
        // reader cannot tell the two apart.
        Self::take_record(&mut d, !self.registry_comment().is_empty());
        d
    }

    /// EVERYTHING STAGE 1 DOES ONCE THE FIXPOINT IS REACHED: slots assigned,
    /// the config's sheets and the three conditional built-in ones added, the
    /// document's own sheets collected, and the cascade run.
    ///
    /// SEPARATE FROM `parse` FOR ONE REASON: the expansion loop runs between
    /// them, and a host that cannot block has to be able to stand in the gap.
    pub fn settle(&self, d: &mut Document) {
        // THE USER-AGENT SHADOW TREES FIRST (D859): `<details>`' §15.5.5.
        slots::ua_shadows(&mut d.nodes, &mut d.attrs, &mut d.text);
        slots::assign(&mut d.slot_of, &mut d.nodes, &mut d.attrs, &mut d.text);
        // THE CONFIG'S SHEETS FIRST, so that a user-agent sheet is in the
        // cascade before the document's own and loses to it on origin.
        for (css, origin) in self.cfg.sheets.clone() {
            add_sheet(d, css.as_bytes(), origin, 0);
        }
        // THE THREE CONDITIONAL BLOCKS OF HTML'S RENDERING SECTION, in the
        // Go half's order and at its origins. The gate compares the two
        // bundles byte for byte, so `before any author sheet` is not a
        // preference: `collect_sheets` below adds those, and an author rule
        // beats a hint on specificity because every selector in the hints
        // sheet is wrapped in `:where()`. D571.
        if is_visual_hebrew(&self.cfg.encoding) {
            add_sheet(d, encoding_sheet().as_bytes(), 0, 0);
        }
        if d.quirks {
            add_sheet(d, quirks_sheet().as_bytes(), 0, 0);
        }
        add_sheet(d, hints_sheet().as_bytes(), cascade::or_author(), 0);
        // THE HINTS REACH EVERY TREE (D859): they are about each element's
        // own attributes, wherever the element stands.
        d.sheets.last_mut().unwrap().tree = selectors::sel_every_tree();
        // AND THE LIST ATTRIBUTES' HINTS (D870), written per document.
        let mut lh = port::Cells::new();
        if counters::lh_sheet(&mut d.nodes, &mut d.attrs, &mut d.text, &mut lh) > 0 {
            let b: Vec<u8> = (0..port::cells_len(&lh)).map(|i| port::cells_at(&lh, i) as u8).collect();
            add_sheet(d, &b, cascade::or_author(), 0);
            d.sheets.last_mut().unwrap().tree = selectors::sel_every_tree();
        }
        self.collect_sheets(d);
        self.cascade(d);
    }

    fn run_fixpoint(&self, d: &mut Document) {
        if self.by_name.is_empty() {
            return;
        }
        let mut dr = self.driver(d);
        loop {
            let el = dr.next(d);
            if el < 0 {
                return;
            }
            self.step(d, &mut dr, el);
        }
    }

    /// ONE ELEMENT RUN AND ITS ANSWER APPLIED -- the body the fixpoint loop and
    /// `ctx.expand` SHARE, so that neither can expand out of turn, skip the cycle
    /// check or forget to count. The Go half factored the same body out at D190 and
    /// the reason is the same: two copies of "run an expander" are two chances to
    /// disagree about what running one means.
    ///
    /// AND THE CONTEXT BORROWS BOTH FOR THE LENGTH OF THE CALL. It is built here and
    /// dropped here, which is what lets an expander reach the document without
    /// anything holding that borrow afterwards.
    pub fn step(&self, d: &mut Document, dr: &mut Driver, el: i32) {
        let tag = d.tag_name(el);
        let a = match self.by_name.get(&tag) {
            Some(f) => {
                let mut ctx = Context { e: self, d, dr, el };
                let answered = f(&mut ctx);
                // AND AN ANSWER FROM A DISCONNECTED EXPANDER IS DISCARDED, IN FULL
                // (SPEC §2.0.2): the element it describes is no longer in the
                // document, so applying it would write into a tree nothing can
                // reach -- and keeping it silently would make the output depend on
                // the traversal order that orphaned it. The element is still applied
                // with NO parts, because that is what pops it off the path and
                // counts it.
                if ctx.live() {
                    answered
                } else {
                    Answer::default()
                }
            }
            // AN UNREGISTERED TAG IS NOT PENDING, so this branch is unreachable --
            // and answering an empty expansion rather than panicking keeps it that
            // way if it ever is.
            None => Answer::default(),
        };
        let (sh, kd, st) = (
            a.shadow.as_bytes().to_vec(),
            a.children.as_bytes().to_vec(),
            a.state.as_bytes().to_vec(),
        );
        dr.apply(d, el, &sh, &kd, &st);
    }

    /// THE EXPANSION LOOP'S STATE, for a host that owns the loop.
    ///
    /// SPEC §2.0.3: kin owns the ORDER, the cycle check and the two counters,
    /// and the host owns the loop — because holding the loop is how the host
    /// holds the STACK, and holding the stack is what lets a host that must
    /// await do so between naming an element and applying its answer. This is
    /// that state, named, so the WASM binding runs THE SAME MACHINE
    /// `run_fixpoint` runs rather than a second copy of it.
    pub fn driver(&self, d: &mut Document) -> Driver {
        let reg = self.registry_for(d);
        // THE RECORD `parse` TOOK, and not a fresh read: by now the engine's own
        // comment is the first one in the tree, so reading here would compare the
        // engine's registry against itself and find it never stale. D801.
        let was = d.was.clone();
        let mut state = port::Cells::new();
        expand::xd_init(&mut state, d.root);
        Driver { reg, was, state, recorded: Vec::new() }
    }

    /// Reads the document's OWN `nome:registry` comment into `d.was`, and removes it
/// when the engine prepended one of its own.
///
/// THE GO HALF'S `takeRecord`, and it has to be: everything SPEC §2.0.1's
/// staleness rule does is a comparison between the registry the document WAS
/// expanded under and the registry in force now, and `Engine::parse` has just put
/// the second one in front of the first. From here on `annot::first_registry`
/// answers the ENGINE's comment, so this is the last moment the two can be told
/// apart.
///
/// AND TWO OF THEM IS A REFUSAL AND NOT A CHOICE. A document carrying two registry
/// comments is two engines disagreeing about what it was expanded under, and
/// taking whichever was written first would be nome picking one at random.
fn take_record(d: &mut Document, prepended: bool) {
    let mut found: Vec<i32> = Vec::new();
    let mut c = dom::first_child(&mut d.nodes, d.root);
    while c >= 0 {
        if annot::registry_comment(&mut d.nodes, &mut d.text, c) == 1 {
            found.push(c);
        }
        c = dom::node_at(&mut d.nodes, c, dom::nf_next());
    }
    let own: &[i32] = if prepended && !found.is_empty() {
        &found[1..]
    } else {
        &found[..]
    };
    if own.len() > 1 {
        let mut texts: Vec<String> = Vec::new();
        for &c in own {
            let at = annot::comment_at(&mut d.nodes, c);
            let span = annot::comment_len(&mut d.nodes, c);
            texts.push(format!("<!--{}-->", d.str_at(at, span)));
        }
        panic!("this document carries {} registry comments and a document may \
                carry one: {}. Two of them is two engines disagreeing about \
                what the document was expanded under, and nome refuses rather \
                than taking whichever was written first.",
               texts.len(), texts.join(" and "));
    }
    d.was = port::Cells::new();
    if own.is_empty() {
        return;
    }
    let c = own[0];
    let at = annot::comment_at(&mut d.nodes, c);
    let span = annot::comment_len(&mut d.nodes, c);
    let pat = annot::payload_at(&mut d.text, at, span);
    let plen = annot::payload_len(span);
    let mut was = port::Cells::new();
    annot::read_registry(&mut was, &mut port::Cells::new(), &mut d.text, pat,
                         plen);
    d.was = was;
    // AND THE DOCUMENT'S OWN IS REMOVED, so the tree carries ONE registry comment
    // again -- this engine's. The Go half does the same and for the same reason: the
    // refusal above is what a document with two of them gets, and a document this
    // engine expanded and handed on would otherwise arrive at the next one carrying
    // two and be refused for a fault it did not have.
    //
    // NO GATE REACHES THIS LINE, and that is stated rather than left to be found. A
    // mutation that removed the detach survived `bb wasm`, correctly: nothing in that
    // arm re-reads a document it produced, comments are not elements and do not match
    // selectors, and `registry_comment` reads the FIRST comment, which is this
    // engine's either way. `bb identity` would show it -- a bundle is bytes and two
    // comments are not one -- but its fixtures hand the engine no document-supplied
    // record either. The case that proves it is a document expanded, serialized and
    // expanded again, which needs a serializer the SDK does not have. Parked. D801.
    if prepended {
        dom::detach(&mut d.nodes, c);
    }
}

/// Walks the document for `<style>` elements. ONLY INLINE `<style>`:
    /// a `<link>` names a resource, and fetching one would make stage 1 do
    /// I/O, which SPEC §2.1 says it must not.
    /// Walks the document for `<style>` and `<link rel=stylesheet>`, in
    /// document order, parsing the first and RESERVING A PLACE for the
    /// second.
    ///
    /// NO I/O HERE. SPEC §2.1 says stage 1 opens nothing and reads nothing,
    /// so a `<link>` cannot be fetched while the document is being expanded
    /// — that is the resolve phase's. But the ORDER is stage 1's: a `<link>`
    /// before a `<style>` beats it on order of appearance, and nothing later
    /// can work out where it would have been.
    fn collect_sheets(&self, d: &mut Document) {
        // GATHERED FIRST AND ADDED AFTER, because the walk borrows the
        // document's arenas and `add_sheet` borrows the document. The Go
        // half does the same thing and does not have to say so.
        enum Found {
            // THE DEPTH RIDES WITH THE TEXT, because the element is gone by
            // the time the sheet is added: this arm collects first and adds
            // afterwards so that the walk and `add_sheet` do not borrow the
            // document at once. The Go half adds as it walks and needs no
            // second field.
            Inline(String, i32, i32),
            Linked(String),
        }
        let mut found: Vec<Found> = Vec::new();
        for el in d.elements() {
            match d.tag_name(el).as_str() {
                "style" => {
                    let mut s = String::new();
                    let mut c = dom::first_child(&mut d.nodes, el);
                    while c >= 0 {
                        if dom::node_at(&mut d.nodes, c, dom::nf_kind())
                            == dom::nk_text()
                        {
                            let at = dom::node_at(&mut d.nodes, c, dom::nf_start());
                            let span = dom::node_at(&mut d.nodes, c, dom::nf_span());
                            s.push_str(&d.str_at(at, span));
                        }
                        c = dom::node_at(&mut d.nodes, c, dom::nf_next());
                    }
                    // AT ITS OWN ENCAPSULATION CONTEXT, which until D616
                    // was always the document's: `elements` walks into
                    // shadow trees, so a `<style>` inside one arrived here
                    // exactly like a document `<style>`.
                    let depth = dom::shadow_depth(&mut d.nodes, el);
                    let tree = selectors::tree_of(&mut d.nodes, el);
                    found.push(Found::Inline(s, depth, tree));
                }
                "link" => {
                    // `rel` IS A LIST AND IT IS CASE-INSENSITIVE, which HTML
                    // says of every link type.
                    if !has_token(&d.attr(el, "rel"), "stylesheet") {
                        continue;
                    }
                    let href = d.attr(el, "href");
                    if href.trim().is_empty() {
                        continue;
                    }
                    found.push(Found::Linked(href));
                }
                _ => {}
            }
        }
        for f in found {
            match f {
                Found::Inline(s, ctx, tree) => {
                    add_sheet(d, s.as_bytes(), cascade::or_author(), ctx);
                    d.sheets.last_mut().unwrap().tree = tree;
                }
                Found::Linked(href) => d.sheets.push(Sheet {
                    src: Vec::new(),
                    rules: port::Cells::new(),
                    decls: port::Cells::new(),
                    sels: port::Cells::new(),
                    toks: port::Cells::new(),
                    owner: port::Cells::new(),
                    applies: port::Cells::new(),
                    origin: cascade::or_author(),
                    inline: false,
                    at: -1,
                    ctx: 0,
                    tree: -1,
                    href,
                    loaded: false,
                    layer: -1,
                    media: String::new(),
                    scanned: false,
                    chain: Vec::new(),
                    base: String::new(),
                    url: String::new(),
                }),
            }
        }
    }
}

/// An image's intrinsic metadata: what stage 2 needs to size a replaced
/// element, and nothing more.
///
/// NOT THE PIXELS. SPEC §2.1 wants the resolve phase to leave stage 2 with
/// everything it needs, and stage 2 does not need the pixels -- a box is
/// sized from the intrinsic dimensions and the decode is the painter's.
#[derive(Clone)]
pub struct Image {
    pub width: i32,
    pub height: i32,
    /// The image as it was fetched, ENCODED. Nothing here decodes -- SPEC
    /// §2.1 asks the resolve phase for the header and not the pixels -- but
    /// §9.1 asks a bundle to carry "encoded images", and its first promise
    /// is that a `Document` opens nothing: one that kept only the size would
    /// have to FETCH again to paint. The Go half says the same. D573.
    pub bytes: Vec<u8>,
    /// "png" or "jpeg", and empty for bytes neither reader recognised --
    /// a fetched resource that is not an image, which is a different answer
    /// from one that was never fetched.
    pub kind: String,
}

/// The layer an `@import` brings its sheet into: -1 for none, a fresh
/// anonymous one for `layer`, the named path for `layer(a.b)`, and -2 for a
/// `layer()` with nothing in it -- which is a malformed `@import` and is
/// dropped rather than imported unlayered.
fn import_layer(d: &mut Document, s: &mut Sheet, r: i32) -> i32 {
    let src = s.src.clone();
    let kind = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                  sheet::ip_layer_kind());
    if kind == 0 {
        return -1;
    }
    let i = d.ord_for(s.origin);
    let parent = s.layer;
    if kind == 1 {
        return layers::ly_anon(&mut d.lys[i].1, &mut d.ly_text[i].1, &src,
                               parent);
    }
    let from = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                  sheet::ip_layer_at());
    let to = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                sheet::ip_layer_end());
    if from < 0 || to <= from {
        return -2;
    }
    let (lys, ly_text) = (&mut d.lys, &mut d.ly_text);
    layers::ly_path(&mut lys[i].1, &mut ly_text[i].1, &src, &mut s.toks,
                    from, to, parent)
}

/// Every reference a sheet's `@import` rules name, in the order it named
/// them.
fn import_refs(s: &mut Sheet) -> Vec<(i32, String)> {
    let src = s.src.clone();
    let mut out = Vec::new();
    let n = sheet::rule_count(&mut s.rules);
    for r in 0..n {
        if sheet::rule_at(&mut s.rules, r, sheet::rf_kind()) != sheet::rk_at() {
            continue;
        }
        let name = sheet::rule_at(&mut s.rules, r, sheet::rf_name());
        if sheet::at_is_import(&src, &mut s.toks, name) != 1 {
            continue;
        }
        let t = sheet::import_ref(&src, &mut s.toks, &mut s.rules, r);
        if t < 0 {
            continue;
        }
        let span = sheet::ref_span(&src, &mut s.toks, t);
        if span <= 0 {
            continue;
        }
        let at = sheet::ref_at(&src, &mut s.toks, t) as usize;
        out.push((r, String::from_utf8_lossy(&src[at..at + span as usize])
            .to_string()));
    }
    out
}

/// An empty sheet, which is what a `<link>` holds until the resolve phase
/// fills it and what `std::mem::replace` leaves behind while it does.
fn placeholder() -> Sheet {
    Sheet {
        src: Vec::new(),
        rules: port::Cells::new(),
        decls: port::Cells::new(),
        sels: port::Cells::new(),
        toks: port::Cells::new(),
        owner: port::Cells::new(),
        applies: port::Cells::new(),
        origin: cascade::or_author(),
        inline: false,
        at: -1,
        ctx: 0,
        tree: -1,
        href: String::new(),
        loaded: false,
        layer: -1,
        media: String::new(),
        scanned: false,
        chain: Vec::new(),
        base: String::new(),
        url: String::new(),
    }
}

/// A second position in the cascade over the same parsed sheet — SPEC §5.3
/// rule 7. The ARENAS are copied and the WORK is not: nothing is tokenized,
/// built, pruned, expanded or marked a second time, which is the whole point
/// of the rule. The Go half shares one pointer instead, which it can.
fn clone_sheet(s: &Sheet) -> Sheet {
    Sheet {
        src: s.src.clone(),
        rules: s.rules.clone(),
        decls: s.decls.clone(),
        sels: s.sels.clone(),
        toks: s.toks.clone(),
        owner: s.owner.clone(),
        applies: s.applies.clone(),
        origin: s.origin,
        ctx: s.ctx,
        tree: s.tree,
        inline: s.inline,
        at: s.at,
        href: s.href.clone(),
        loaded: true,
        layer: s.layer,
        media: s.media.clone(),
        scanned: false,
        chain: s.chain.clone(),
        base: s.base.clone(),
        url: s.url.clone(),
    }
}

/// Where the `<source-size-value>` of one entry begins — the LAST component
/// value in it — or -1 when the entry ends in something that cannot be one.
///
/// BACKWARDS, because the condition in front of it is the variable-length
/// half. AND KIND 25 AND UP IS NOT A COMPONENT VALUE but a note the
/// tokenizer left about the one in front of it, so `400px` is three tokens
/// and only the first is the value.
fn size_start(toks: &mut port::Cells, from: i32, to: i32) -> i32 {
    let mut i = to - 3;
    while i >= from {
        let k = port::cells_at(toks, i);
        if k != csstokens::ct_whitespace() && k != csstokens::ct_comment()
            && k < 25
        {
            break;
        }
        i -= 3;
    }
    if i < from {
        return -1;
    }
    let k = port::cells_at(toks, i);
    if k == csstokens::ct_dimension() || k == csstokens::ct_percentage() {
        return i;
    }
    if k == csstokens::ct_number() {
        // A BARE NUMBER IS NOT A LENGTH — `abs_length` answers a number for
        // it and the caller refuses it there, so nothing is decided here.
        return i;
    }
    if k == csstokens::ct_rparen() {
        // A `)` IS EITHER A FUNCTION OR A CONDITION, and they are opposite
        // answers: `calc(…)` is the size and `(max-width: 600px)` is the
        // condition with no size after it.
        let mut depth = 0;
        let mut j = i;
        while j >= from {
            let kj = port::cells_at(toks, j);
            if kj == csstokens::ct_rparen() {
                depth += 1;
            } else if kj == csstokens::ct_lparen() {
                depth -= 1;
                if depth == 0 {
                    return -1;
                }
            } else if kj == csstokens::ct_function() {
                depth -= 1;
                if depth == 0 {
                    return j;
                }
            }
            j -= 3;
        }
        return -1;
    }
    -1
}

/// One `@font-face` the resolve phase filled: what the page calls it, the
/// sfnt bytes stage 2 will shape with, and the one number it needs before it
/// can scale any of them.
///
/// THE BYTES AND NOT JUST A HEADER, which is where a font differs from an
/// image: stage 2 cannot lay a line out without the font's own tables.
pub struct Face {
    pub family: String,
    pub sfnt: Vec<u8>,
    /// "sfnt" or "woff" — WHICH CONTAINER it came in, not what it is now.
    /// Empty for bytes that were fetched and are not a font this build
    /// reads.
    pub kind: String,
    pub units_per_em: i32,
    /// The rule's `font-family`, `font-weight`, `font-style` and
    /// `font-stretch` joined by semicolons -- what `fp-describe` reads to
    /// match an element to this face (D898).
    pub descr: String,
}

/// The document's faces as `nome.fontpick` reads them (D898), and the answer
/// per element remembered for the one pass it is built for; the Go host's
/// `faceSet` has the rest.
pub struct FaceSet {
    faces: port::Cells,
    names: port::Cells,
    text: port::Cells,
    memo: HashMap<i32, i32>,
    weights: HashMap<i32, i32>,
    drawing: HashMap<(i32, i32), i32>,
    /// Each face's `unicode-range` (D916), empty for every character.
    ranges: Vec<port::Cells>,
}

/// Whether this build can turn a `format()` code into an sfnt.
///
/// THE HINT IS FOR PRUNING BEFORE THE FETCH, which is the whole of what
/// `format()` is for. `fontface/format-code` answers a CODE and leaves this
/// to a caller, because what nome can decode is a fact about nome and it
/// moves — WOFF2 arrives when something decodes Brotli. D221 is that
/// argument; this function is the caller it named.
fn decodes(code: i32) -> bool {
    code == fontface::fmt_none()
        || code == fontface::fmt_truetype()
        || code == fontface::fmt_opentype()
        || code == fontface::fmt_woff()
}

/// Fetched bytes as an sfnt, and which container they came in — or an empty
/// kind for bytes that are not a font this build reads.
fn sfnt_of(b: &[u8]) -> (Vec<u8>, String) {
    if b.len() >= 4 && b[0] == b'w' && b[1] == b'O' && b[2] == b'F'
        && b[3] == b'F'
    {
        let mut src = port::Cells::new();
        for c in b {
            port::cells_push(&mut src, *c as i32);
        }
        let mut out = port::Cells::new();
        let mut a1 = port::Cells::new();
        let mut a2 = port::Cells::new();
        let mut a3 = port::Cells::new();
        let mut a4 = port::Cells::new();
        let mut a5 = port::Cells::new();
        let mut a6 = port::Cells::new();
        let mut a7 = port::Cells::new();
        let mut a8 = port::Cells::new();
        let mut a9 = port::Cells::new();
        let mut a10 = port::Cells::new();
        if woff::wo_unwrap(&mut src, &mut out, &mut a1, &mut a2, &mut a3,
                           &mut a4, &mut a5, &mut a6, &mut a7, &mut a8,
                           &mut a9, &mut a10) != woff::wo_ok()
        {
            return (Vec::new(), String::new());
        }
        let n = port::cells_len(&mut out);
        let mut sfnt = Vec::with_capacity(n as usize);
        for i in 0..n {
            sfnt.push(port::cells_at(&mut out, i) as u8);
        }
        return (sfnt, "woff".to_string());
    }
    // AN sfnt IS ITS VERSION TAG: `\0\1\0\0` for TrueType outlines, `OTTO`
    // for CFF ones, `true` for the old Apple spelling.
    if b.len() >= 4 {
        let ok = (b[0] == 0 && b[1] == 1 && b[2] == 0 && b[3] == 0)
            || &b[0..4] == b"OTTO"
            || &b[0..4] == b"true";
        if ok {
            return (b.to_vec(), "sfnt".to_string());
        }
    }
    (Vec::new(), String::new())
}

/// A length in image pixels as a length in CSS pixels, rounded to nearest.
/// In sixty-four bits, because a picture's width times a million leaves an
/// i32 at three thousand pixels across.
fn at_density(px: i32, den: i32) -> i32 {
    if den <= 0 {
        return px;
    }
    (((px as i64) * (srcset::ss_one() as i64) + (den as i64) / 2)
        / (den as i64)) as i32
}

/// Whether a `<source type>` names a picture this build reads.
fn reads_type(t: &str) -> bool {
    let mut t = t.trim().to_ascii_lowercase();
    if let Some(i) = t.find(';') {
        t = t[..i].trim().to_string();
    }
    t == "image/png" || t == "image/jpeg"
}

/// HTML's test for whether `src` still belongs in the set: a width
/// descriptor anywhere, or a candidate already at one times, and it does not.
fn has_one_times(out: &mut port::Cells, n: i32) -> bool {
    for i in 0..n {
        if srcset::ss_at(out, i, srcset::sf_kind()) == srcset::ss_width() {
            return true;
        }
        if srcset::ss_at(out, i, srcset::sf_value()) == srcset::ss_one() {
            return true;
        }
    }
    false
}

/// HTML's "is this in the space-separated list", ASCII-folded.
fn has_token(list: &str, want: &str) -> bool {
    list.split_whitespace().any(|t| t.eq_ignore_ascii_case(want))
}

/// HTML's rendering section as CSS text — the bytes `nome::uasheet` holds,
/// which every arm shares so that four cascades can be compared. It is
/// public because an embedder replacing it wants to read it first, and
/// because a test that wants a document with no sheet at all has to be able
/// to say so by not asking for this one.
pub fn user_agent_sheet() -> String {
    let mut cs = port::Cells::new();
    let n = ua::ua_fill(&mut cs);
    let mut b = Vec::with_capacity(n as usize);
    for i in 0..n {
        b.push(port::cells_at(&mut cs, i) as u8);
    }
    String::from_utf8(b).unwrap()
}

/// Parses a stylesheet into the document at a given origin.
/// The three blocks of HTML's rendering section the engine supplies itself.
///
/// FROM `nome.ua` AND NOT FROM A STRING HERE, which is what makes them the
/// same bytes in every language: the sheet is a kin table and these only
/// copy it out a byte at a time. The Go half says the same beside its own
/// three.
fn ua_fill(fill: fn(&mut port::Cells) -> i32) -> String {
    let mut cs = port::Cells::new();
    let n = fill(&mut cs);
    let mut b = Vec::with_capacity(n as usize);
    for i in 0..n {
        b.push(port::cells_at(&mut cs, i) as u8);
    }
    String::from_utf8_lossy(&b).into_owned()
}

fn quirks_sheet() -> String {
    ua_fill(ua::quirks_fill)
}

fn hints_sheet() -> String {
    ua_fill(ua::hints_fill)
}

fn encoding_sheet() -> String {
    ua_fill(ua::encoding_fill)
}

/// VISUAL-ORDER HEBREW is what ISO-8859-8 is: the bytes are already in
/// display order, so the bidi algorithm must not reorder them again.
fn is_visual_hebrew(name: &str) -> bool {
    name.eq_ignore_ascii_case("ISO-8859-8")
}

pub fn add_sheet(d: &mut Document, src: &[u8], origin: i32, ctx: i32) {
    let s = Sheet {
        src: src.to_vec(),
        rules: port::Cells::new(),
        decls: port::Cells::new(),
        sels: port::Cells::new(),
        toks: port::Cells::new(),
        owner: port::Cells::new(),
        applies: port::Cells::new(),
        origin,
        ctx,
        tree: -1,
        inline: false,
        at: -1,
        href: String::new(),
        loaded: true,
        layer: -1,
        media: String::new(),
        scanned: false,
        chain: Vec::new(),
        base: String::new(),
        url: String::new(),
    };
    let s = build_sheet(d, s);
    d.sheets.push(s);
}

/// Everything that happens to a sheet's bytes.
///
/// SPLIT OUT because the resolve phase does it to a placeholder that is
/// ALREADY in the list — appending it there would put a linked sheet after
/// every inline one and lose the order the document wrote. The sheet is
/// taken and given back rather than borrowed, because it lives in the same
/// `Document` every one of these calls also borrows.
fn build_sheet(d: &mut Document, mut s: Sheet) -> Sheet {
    let mut src = s.src.clone();
    let origin = s.origin;
    csstokens::css_tokenize(&mut s.toks, &src[..]);
    // THE LEXICON, AND IT GOES ON AFTER TOKENIZING. `nome.shorthand` needs
    // bytes for text a shorthand's longhands require and the sheet may not
    // contain -- `flex: 1` wants `flex-basis: 0%` -- and it gets them by
    // having the BLOB carry them rather than by growing a token. Appending
    // cannot move what is already there, so every offset the tokenizer just
    // wrote is still the byte it was, and nothing tokenizes the bytes that
    // arrive afterwards. kin owns what they say; this owns the copy.
    if shorthand::syn_base(&src[..]) < 0 {
        for c in shorthand::SYN_TEXT.iter() {
            src.push(*c as u8);
        }
        s.src = src.clone();
    }
    let src = &src[..];
    sheet::build(
        &mut s.rules,
        &mut s.decls,
        &mut s.sels,
        &mut port::Cells::new(),
        &mut port::Cells::new(),
        &mut port::Cells::new(),
        src,
        &mut s.toks,
    );
    // `@property` FIRST, BEFORE THE PRUNE: a descriptor is not a property,
    // so the prune drops `syntax`, `initial-value` and `inherits` as unknown
    // properties, and it would leave nothing to register.
    custom::cp_register(&mut d.cnames, &mut d.ctext, &mut s.rules,
                        &mut s.decls, src, &mut s.toks);
    // THE ORDER OF THESE FOUR IS LOAD-BEARING and is the Go half's: prune,
    // then key the custom properties, then expand the shorthands, then mark
    // the conditions.
    values::check_sheet(
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(),
        &mut s.rules, &mut s.decls, src, &mut s.toks,
    );
    custom::cp_scan(&mut d.cnames, &mut d.ctext, &mut s.decls, &mut s.rules,
                    src, &mut s.toks);
    shorthand::sh_expand(&mut s.rules, &mut s.decls,
                         &mut port::Cells::new(), &mut s.toks, src,
                         &mut port::Cells::new(), &mut port::Cells::new(),
                         &mut port::Cells::new(), &mut port::Cells::new(),
                         &mut port::Cells::new(), &mut port::Cells::new(),
                         &mut port::Cells::new(), &mut port::Cells::new());
    let mut medium = d.medium();
    let mut lctx = d.length_context();
    conds::cd_mark(
        &mut s.applies, &mut s.rules, src, &mut s.toks,
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut medium, &mut lctx,
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(),
    );
    let i = d.ord_for(origin);
    let outer = s.layer;
    // THE ARENAS ARE TAKEN APART because `ly_scan` wants two of the
    // document's fields at once and indexing twice is two overlapping
    // borrows. The Go half indexes and never has to say so.
    let (lys, ly_text) = (&mut d.lys, &mut d.ly_text);
    layers::ly_scan(&mut lys[i].1, &mut ly_text[i].1, &mut s.owner,
                    &mut s.rules, src, &mut s.toks, outer);
    // AN `@import`'s MEDIA LIST IS A MARK AND NOT A PRUNE, which is D216's
    // rule one level up: the medium is not a property of a SHEET either, so
    // a sheet whose list does not match is still parsed, still in the list
    // and still in the cascade's order -- it simply applies nothing.
    if !s.media.is_empty() && !d.media_matches(&s.media.clone()) {
        let n = port::cells_len(&mut s.applies);
        for k in 0..n {
            port::cells_set(&mut s.applies, k, 0);
        }
    }
    s
}

/// An `@import`'s `supports()`: 1, 0, or -1 for one that does not parse.
///
/// TWO GRAMMARS AND NOT ONE. css-cascade writes it
/// `supports( [ <supports-condition> | <declaration> ] )`, so
/// `supports(display: flex)` is a BARE declaration where
/// `@supports (display: flex)` is a parenthesised condition — and the
/// condition parser refuses the bare form, correctly.
fn supports_ok(src: &[u8], toks: &mut port::Cells, from: i32, to: i32) -> i32 {
    let got = supports::supports_condition(
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        src, toks, from, to,
    );
    if got >= 0 {
        return got;
    }
    supports::decl_value(
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        &mut port::Cells::new(), &mut port::Cells::new(),
        src, toks, from, to,
    )
}

/// The source a token range covers, or empty.
fn token_text(src: &[u8], toks: &mut port::Cells, from: i32, to: i32) -> String {
    if from < 0 || to <= from {
        return String::new();
    }
    let start = port::cells_at(toks, from + 1);
    let mut end = start;
    let mut i = from;
    while i < to {
        let e = port::cells_at(toks, i + 1) + port::cells_at(toks, i + 2);
        if e > end {
            end = e;
        }
        i += 3;
    }
    String::from_utf8_lossy(&src[start as usize..end as usize])
        .trim()
        .to_string()
}

impl Engine {
    /// Fills the style arena for every element and every property any sheet
    /// declares. Every element, because inheritance reads across them.
    /// AND IT DROPS THE PSEUDO-ELEMENTS' ARENAS, which is what keeps a
    /// cascaded answer from outliving the cascade that made it: the resolve
    /// phase runs this AGAIN when a `<link>` brought sheets, and a `::before`
    /// asked about before that would be answered out of the arena the first
    /// cascade built. D778, and the Go half has the same two lines.
    fn cascade(&self, d: &mut Document) {
        d.pstyle.clear();
        self.cascade_as(d, -1);
    }

    /// The cascade, for an ELEMENT or for one of its PSEUDO-ELEMENTS.
    ///
    /// `want` IS -1 FOR THE ELEMENT and a pseudo-element code otherwise, which
    /// is `cc-collect-as`'s own parameter — and the Go half's comment is the
    /// argument for all three of the things that differ: a `style` ATTRIBUTE is
    /// the element's, so a pseudo pass collects none; the writing mode is the
    /// element's too, so a pseudo pass reads what the element pass recorded;
    /// and the rows go to an arena of the pseudo-element's own. D773.
    fn cascade_as(&self, d: &mut Document, want: i32) {
        // THE ARENA IS EMPTIED FIRST. The Go half's comment is the argument:
        // the cascade can run twice once the resolve phase brings sheets the
        // expansion did not have, and appending to what was there leaves
        // every earlier winner in place -- which `sv-find`, answering the
        // FIRST row it matches, then prefers. Latent here until this host
        // has a resolve phase, and one line either way.
        if want < 0 {
            port::cells_drop(&mut d.style, 0);
            port::cells_drop(&mut d.style_index, 0);
            // AND THE FONT SIZES THE OLD ARENA ANSWERED (D902).
            d.fsizes.clear();
            d.inline.clear();
        }
        for i in 0..d.lys.len() {
            let mut ord = port::Cells::new();
            layers::ly_order(&mut d.lys[i].1, &mut ord);
            d.ords[i].1 = ord;
        }
        let mut doc_el = d.root;
        let mut c = dom::first_child(&mut d.nodes, d.root);
        while c >= 0 {
            if dom::node_at(&mut d.nodes, c, dom::nf_kind()) == dom::nk_element() {
                doc_el = c;
                break;
            }
            c = dom::node_at(&mut d.nodes, c, dom::nf_next());
        }
        // THE `style` ATTRIBUTES ARE BUILT BEFORE THE PROPERTY LIST IS
        // ASKED FOR, and that ordering is the whole of D577: the walk only
        // asks about properties something DECLARES, and an attribute
        // declares. Building them here rather than inside the walk also
        // costs nothing — an attribute does not depend on the cascade.
        let mut inline_of: HashMap<i32, i32> = HashMap::new();
        for el in d.elements() {
            if want >= 0 {
                // A PSEUDO PASS COLLECTS NO INLINE DECLARATIONS and so builds
                // none: `style="color: red"` on a `<p>` says nothing about
                // that `<p>`'s `::before`.
                break;
            }
            let sv = d.attr(el, "style");
            if sv.trim().is_empty() {
                continue;
            }
            let mut ab = sv.into_bytes();
            let mut is = placeholder();
            is.loaded = true;
            is.inline = true;
            csstokens::css_tokenize(&mut is.toks, &ab);
            // THE LEXICON, exactly as `build_sheet` gives it to a sheet's
            // bytes (D608): an attribute is a sheet for this purpose too,
            // and a shorthand expanded below reads text the attribute may
            // not contain — `style="flex: 1"` wants `0%`.
            if shorthand::syn_base(&ab) < 0 {
                for c in shorthand::SYN_TEXT.iter() {
                    ab.push(*c as u8);
                }
            }
            is.src = ab.clone();
            is.at = sheet::build_style(
                &mut is.rules, &mut is.decls, &mut is.sels,
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &ab, &mut is.toks,
            );
            // THE SAME VALIDITY PASS EVERY SHEET GETS. An attribute is not a
            // place where an invalid declaration becomes valid, and skipping
            // it would let `style="width: 1s"` reach the cascade where
            // `p { width: 1s }` cannot (D564).
            values::check_sheet(
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(),
                &mut is.rules, &mut is.decls, &ab, &mut is.toks,
            );
            // AND THE SHORTHANDS, WHICH WERE NEVER EXPANDED HERE AT ALL. An
            // attribute is not a place where `margin: 1px 2px` means
            // something different from what it means in a rule, and until
            // this line it reached the cascade as one declaration of a
            // property no consumer asks about — so `style="margin: 1px"`
            // set no margin. AFTER the prune, for the reason
            // `build_sheet`'s own order is in that order: a declaration
            // whose value its property cannot take is dropped before it can
            // be spread over four longhands (D175).
            shorthand::sh_expand(
                &mut is.rules, &mut is.decls, &mut port::Cells::new(),
                &mut is.toks, &ab,
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
                &mut port::Cells::new(), &mut port::Cells::new(),
            );
            inline_of.insert(el, d.inline.len() as i32);
            d.inline.push(is);
        }
        let props = declared_properties(d);
        // WHAT `:defined` IS ASKED AGAINST: what this engine has registered, UNIONED
        // with what the document RECORDS it was expanded under (SPEC §2.0.1).
        //
        // BOTH HALVES MATTER AND IN OPPOSITE DIRECTIONS. Without the engine's, a tag
        // it registered and expanded still reads undefined. Without the document's, a
        // tag some earlier pass defined stops being defined when a second engine that
        // has no expander for it reads the document -- and absence is meaningful in a
        // selector, so that is a visible change in rendering rather than a detail.
        //
        // THIS WAS AN EMPTY ARENA UNTIL P7.4's FULL-CORPUS ARM (D805), which means
        // `:defined` matched NOTHING in this host: every custom element read as
        // undefined however it was registered, and `x-card:not(:defined)` matched a
        // card the engine had just expanded -- the exact opposite of what SPEC §2.0.1
        // calls the point of the idiom. The Go half has had it since D260 and says so
        // in the same words. No gate reached it because `bb identity`'s fixtures
        // register no expanders, and the cascade corpus arm that does had never been
        // run against this host.
        let mut reg = self.registry_for(d);
        registry::reg_union(&mut reg, &mut d.text, &mut d.was.clone());
        // THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH.
        // Both properties inherit, so this is a walk in document order with
        // the parent's answer standing when the element declares nothing.
        // The Go half's comment is the argument. D562.
        let wm_row = propname::property_row(b"writing-mode", 0, 12);
        let dir_row = propname::property_row(b"direction", 0, 9);
        let mut wm_of: HashMap<i32, i32> = HashMap::new();
        let mut dir_of: HashMap<i32, i32> = HashMap::new();
        if want >= 0 {
            // THE ELEMENT PASS'S ANSWERS, because a pseudo-element inherits
            // the two and the fold needs them before any winner is asked for.
            wm_of = d.wm_of.clone();
            dir_of = d.dir_of.clone();
        }
        let els = d.elements();
        // THE ROWS ARE GATHERED FIRST AND PUSHED AFTER, because collecting
        // borrows the sheets and pushing borrows the style arena, and Rust
        // will not have both at once. The Go half does the same thing and
        // does not have to say so — which is the one place the two layers
        // differ in shape rather than in spelling.
        let mut rows: Vec<(i32, i32, i32, i32, i32, i32, i32)> = Vec::new();
        for el in els {
            let mut cand = port::Cells::new();
            for i in 0..d.sheets.len() {
                // DESTRUCTURED INTO DISJOINT FIELD BORROWS, because
                // `cc_collect` wants six of a sheet's arenas at once and kin
                // emits every one of them as `&mut`. Indexing six times
                // would be six overlapping borrows of `d.sheets`; taking the
                // struct apart once is what tells the compiler they do not
                // overlap. The Go half indexes and never has to say so.
                let Sheet {
                    src, rules, decls, sels, toks, owner, applies, origin, ctx,
                    tree, ..
                } = &mut d.sheets[i];
                let oi = d.ords.iter().position(|(o, _)| o == origin).unwrap();
                cascade::cc_collect_as(
                    &mut cand, rules, decls, sels, &mut d.nodes,
                    &mut d.attrs, &mut d.text, src, toks,
                    &mut port::Cells::new(), owner, &mut d.ords[oi].1,
                    applies, el, doc_el, &mut d.slot_of, &mut reg, *tree,
                    i as i32, *origin, *ctx, want,
                );
            }
            // THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing
            // and says something: an inline declaration wins its tier on the
            // style BIT rather than on the row index, so putting it where the
            // index most favours it is the arrangement that would hide a
            // missing bit. D569, and the Go half's comment is the argument.
            if let Some(&k) = inline_of.get(&el) {
                let which = d.sheets.len() as i32 + k;
                let Sheet { rules, decls, at, .. } = &mut d.inline[k as usize];
                cascade::cc_inline(&mut cand, rules, decls, *at, which, 0);
            }
            if want >= 0 {
                // THE MODE AND THE DIRECTION ARE THE ELEMENT'S, and the fold
                // below is the only thing that reads them here. ONLY THE
                // OVERALL WINNER IS KEPT, because `revert` and `revert-layer`
                // on a pseudo-element wait on the computed-value stage that
                // reads one -- P3.19's box leaf.
                let mode = *wm_of.get(&el).unwrap_or(&0);
                let dir = *dir_of.get(&el).unwrap_or(&0);
                cascade::cc_fold_logical(&mut cand, mode, dir);
                for &row in props.iter() {
                    let w = cascade::cc_winner(&mut cand, row);
                    if w >= 0 {
                        rows.push((
                            el, row,
                            cascade::cand_at(&mut cand, w, cascade::cf_origin()),
                            1,
                            cascade::cand_at(&mut cand, w, cascade::cf_sheet()),
                            cascade::cand_at(&mut cand, w, cascade::cf_decl()),
                            cascade::cand_at(&mut cand, w, cascade::cf_rank()),
                        ));
                    }
                }
                continue;
            }
            // A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY
            // WINNER IS ASKED FOR, which is what lets `cc-beats` compare the
            // two by declaration order -- CSS Logical 4.1's rule, got for
            // nothing. It cannot run inside the cascade that produces
            // `writing-mode`, so it runs between the collect and the
            // winners. D561, and the Go half is the same eight lines.
            let parent = dom::node_at(&mut d.nodes, el, dom::nf_parent());
            let mut mode = *wm_of.get(&parent).unwrap_or(&0);
            let mut dir = *dir_of.get(&parent).unwrap_or(&0);
            let w = cascade::cc_winner(&mut cand, wm_row);
            if w >= 0 {
                let which = cascade::cand_at(&mut cand, w, cascade::cf_sheet());
                let decl = cascade::cand_at(&mut cand, w, cascade::cf_decl());
                mode = wm_code(&d.decl_text(which, decl));
            }
            let w = cascade::cc_winner(&mut cand, dir_row);
            if w >= 0 {
                let which = cascade::cand_at(&mut cand, w, cascade::cf_sheet());
                let decl = cascade::cand_at(&mut cand, w, cascade::cf_decl());
                dir = dir_code(&d.decl_text(which, decl));
            }
            wm_of.insert(el, mode);
            dir_of.insert(el, dir);
            cascade::cc_fold_logical(&mut cand, mode, dir);
            for &row in props.iter() {
                let w = cascade::cc_winner(&mut cand, row);
                if w >= 0 {
                    rows.push((
                        el, row,
                        cascade::cand_at(&mut cand, w, cascade::cf_origin()), 1,
                        cascade::cand_at(&mut cand, w, cascade::cf_sheet()),
                        cascade::cand_at(&mut cand, w, cascade::cf_decl()),
                        cascade::cand_at(&mut cand, w, cascade::cf_rank()),
                    ));
                }
                for o in 0..=cascade::or_author() {
                    let w = cascade::cc_winner_in(&mut cand, row, o);
                    if w >= 0 {
                        rows.push((
                            el, row, o, 0,
                            cascade::cand_at(&mut cand, w, cascade::cf_sheet()),
                            cascade::cand_at(&mut cand, w, cascade::cf_decl()),
                            cascade::cand_at(&mut cand, w, cascade::cf_rank()),
                        ));
                    }
                }
                // AND EACH LAYER'S OWN WINNER, which is `revert-layer`'s the
                // way the origin's own winner is `revert`'s. A layer is a
                // RANK, so one row per layer is one row per distinct rank.
                let n = cascade::cand_count(&mut cand);
                for i in 0..n {
                    if cascade::cand_at(&mut cand, i, cascade::cf_prop())
                        != row
                    {
                        continue;
                    }
                    let k = cascade::cand_at(&mut cand, i, cascade::cf_rank());
                    if cascade::cc_winner_at(&mut cand, row, k) != i {
                        continue;
                    }
                    rows.push((
                        el, row,
                        cascade::cand_at(&mut cand, i, cascade::cf_origin()), 2,
                        cascade::cand_at(&mut cand, i, cascade::cf_sheet()),
                        cascade::cand_at(&mut cand, i, cascade::cf_decl()),
                        k,
                    ));
                }
            }
            let _ = &mut reg;
        }
        if want >= 0 {
            // A PSEUDO ARENA GETS NO INDEX, because nothing walks it: the
            // index is a chain for `cv-specified`'s inheritance walk, and what
            // reads this arena is `sv-find` with an empty index -- the scan,
            // which is the same answer by `sv-agree`'s own law.
            let mut arena = port::Cells::new();
            for (el, row, origin, overall, which, decl, rank) in rows {
                let wide = wide_of(d, which, decl);
                computed::sv_add(&mut arena, el, row, origin, overall, which,
                                 decl, wide, rank);
            }
            d.pstyle.retain(|(c, _)| *c != want);
            d.pstyle.push((want, arena));
            return;
        }
        d.wm_of = wm_of;
        d.dir_of = dir_of;
        for (el, row, origin, overall, which, decl, rank) in rows {
            let wide = wide_of(d, which, decl);
            computed::sv_add(&mut d.style, el, row, origin, overall, which,
                             decl, wide, rank);
        }
        computed::sv_index(&mut d.style, &mut d.style_index);
    }
}

/// Every property key any sheet mentions. Collecting only what is declared
/// keeps the style arena the size of the stylesheets rather than the size of
/// the property table times the document.
/// AND THE `style` ATTRIBUTES, which is why they are built before this is
/// asked. A property declared ONLY in an attribute used to be declared
/// nowhere: `<p style="color: teal">` with no stylesheet mentioning `color`
/// produced no style row at all, because this list is what the walk asks for
/// and it read `sheets` alone. D569 wired the attribute into the cascade and
/// the cascade was never asked about it. D577.
fn declared_properties(d: &mut Document) -> Vec<i32> {
    let mut seen: Vec<i32> = Vec::new();
    for s in d.sheets.iter_mut().chain(d.inline.iter_mut()) {
        let n = sheet::decl_count(&mut s.decls);
        for i in 0..n {
            let p = sheet::decl_at(&mut s.decls, i, sheet::df_prop());
            if p == -1 || seen.contains(&p) {
                continue;
            }
            seen.push(p);
        }
    }
    // AND EVERY PHYSICAL PROPERTY A DECLARED LOGICAL ONE CAN BECOME — the Go
    // half's comment is the argument. D598.
    for i in 0..seen.len() {
        let lg = logical::lg_of_row(seen[i]);
        if lg < 0 {
            continue;
        }
        for mode in 0..5 {
            for dir in 0..2 {
                let q = logical::lg_physical_row(lg, mode, dir);
                if q < 0 || seen.contains(&q) {
                    continue;
                }
                seen.push(q);
            }
        }
    }
    seen
}

/// The two keywords a logical fold needs, read from the text of a winning
/// declaration. THE HOST SPELLS THE KEYWORD AND KIN OWNS THE CODE, which is
/// the division D518 settled and `kin/scripts/wmkeyword.go` restates: a
/// POSITION typed by hand drifts when a table is reordered, a CSS keyword
/// does not. `wm/wm-mode-of` answers the same question from a `Cells` arena
/// of computed text, and the cascade has a `String`. D563.
fn wm_code(v: &str) -> i32 {
    match v.trim() {
        "vertical-rl" => wm::wm_vertical_rl(),
        "vertical-lr" => wm::wm_vertical_lr(),
        "sideways-rl" => wm::wm_sideways_rl(),
        "sideways-lr" => wm::wm_sideways_lr(),
        _ => wm::wm_horizontal_tb(),
    }
}

/// The code `nome.selectors` gives a pseudo-element's name, and -1 for a name
/// that is not one of the five it has.
///
/// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division
/// for a medium and D561's for a writing mode.
fn pseudo_code(name: &str) -> i32 {
    match name.trim().to_ascii_lowercase().as_str() {
        "before" => selectors::ps_before(),
        "after" => selectors::ps_after(),
        "first-line" => selectors::ps_first_line(),
        "first-letter" => selectors::ps_first_letter(),
        "marker" => selectors::ps_marker(),
        _ => -1,
    }
}

fn dir_code(v: &str) -> i32 {
    if v.trim() == "rtl" {
        wm::wm_rtl()
    } else {
        wm::wm_ltr()
    }
}

fn wide_of(d: &mut Document, which: i32, decl: i32) -> i32 {
    let s = d.sheet_at(which);
    let from = sheet::decl_at(&mut s.decls, decl, sheet::df_value());
    let to = sheet::decl_at(&mut s.decls, decl, sheet::df_value_end());
    let prop = sheet::decl_at(&mut s.decls, decl, sheet::df_prop());
    values::decl_wide(&mut s.src, &mut s.toks, from, to, prop)
}

impl Document {
    /// AN ATTRIBUTE IS NOT A STYLESHEET, so it does not go in `sheets`: an
    /// embedder asking a document for its stylesheets should not be handed
    /// one per styled element, and SPEC §9.1's bundle would grow a pair of
    /// sections with the markup rather than with the CSS. The candidates
    /// carry an index PAST THE END of `sheets` and this answers from the
    /// inline store — the same trick `custom` plays with a negative property
    /// key: one number space, two kinds of thing, one place that knows. D569.
    fn sheet_at(&mut self, which: i32) -> &mut Sheet {
        if (which as usize) < self.sheets.len() {
            &mut self.sheets[which as usize]
        } else {
            let i = which as usize - self.sheets.len();
            &mut self.inline[i]
        }
    }

    fn decl_text(&mut self, which: i32, decl: i32) -> String {
        let s = self.sheet_at(which);
        let from = sheet::decl_at(&mut s.decls, decl, sheet::df_value());
        let to = sheet::decl_at(&mut s.decls, decl, sheet::df_value_end());
        if from >= to {
            return String::new();
        }
        // EACH TOKEN'S OWN TEXT, joined by a space where two are not
        // adjacent (D924); see the Go host's `declText`.
        let mut out: Vec<u8> = Vec::new();
        let mut prev = -1;
        let mut i = from;
        while i < to {
            if port::cells_at(&mut s.toks, i) < 25 {
                let st = port::cells_at(&mut s.toks, i + 1);
                let en = st + port::cells_at(&mut s.toks, i + 2);
                if prev >= 0 && st != prev {
                    out.push(b' ');
                }
                out.extend_from_slice(&s.src[st as usize..en as usize]);
                prev = en;
            }
            i += 3;
        }
        String::from_utf8_lossy(&out).trim().to_string()
    }

    /// THE RESOLVE PHASE, SPEC §2.1's stage between expansion and layout:
    /// every URL the document references is fetched, and what comes back is
    /// parsed. `expand` deliberately does none of it.
    ///
    /// AND THE CASCADE RUNS AGAIN AT THE END, which is the opposite of what
    /// `add_sheet` does and is right for the same reason: a STAGE ends with
    /// the document consistent, and a lone sheet handed to a finished
    /// document does not.
    ///
    /// Answers how many sheets it loaded, so that a caller can tell "nothing
    /// to do" from "nothing worked".
    pub fn resolve(&mut self, e: &Engine) -> i32 {
        // PER CALL AND NOT PER DOCUMENT, because the whole point of the count is
        // to tell a caller whether to come back -- and a caller that came back
        // would otherwise be told about the round before.
        self.deferred = 0;
        // THE DOCUMENT'S OWN REGISTRY, so a URL fetched in an earlier round is not
        // fetched again in this one -- SPEC §5.3 rule 4, which is about the RUN.
        self.ensure_resources();
        let mut res = self.res.take().unwrap();
        // THE PARSED FORM, KEYED BY THE RESOLVED URL — SPEC §5.3 rule 7. Two
        // `<link>`s to one URL are two positions in the cascade over ONE
        // parsed sheet; caching only the bytes would parse identical bytes
        // twice into identical arenas.
        //
        // THE INDEX AND NOT THE SHEET, because a `Sheet` holds arenas and
        // Rust will not have two owners of them. What is shared is which
        // slot already holds the parse, and the copy below is of the arenas
        // rather than of the work.
        let mut parsed: HashMap<String, usize> = HashMap::new();
        let mut loaded = 0;
        // ONE PASS AND NO ROUNDS, because an import is spliced in FRONT of
        // the sheet that named it: the walk has not reached those positions
        // yet, so it meets them next and the nesting unwinds on the way
        // through.
        let mut i = 0;
        while i < self.sheets.len() {
            if !self.sheets[i].href.is_empty() && !self.sheets[i].loaded {
                let href = self.sheets[i].href.clone();
                let hb = self.href_base(i);
                let u = match res.resolve_against(&hb, &href) {
                    Some((u, _)) => u,
                    None => {
                        self.sheets[i].loaded = true;
                        self.sheets[i].scanned = true;
                        i += 1;
                        continue;
                    }
                };
                if let Some(&j) = parsed.get(&u) {
                    // THE ARENAS ARE COPIED AND THE WORK IS NOT -- D489.
                    // The chain is the new position's, because the same
                    // sheet reached two ways has two sets of ancestors.
                    let chain = self.sheets[i].chain.clone();
                    let mut copy = clone_sheet(&self.sheets[j]);
                    copy.chain = chain;
                    copy.url = u;
                    self.sheets[i] = copy;
                    loaded += 1;
                } else if self.sheets[i].layer == -2 {
                    // A MALFORMED `@import` IS DROPPED, not imported
                    // unlayered: `layer()` with no name is not a layer.
                    self.sheets[i].loaded = true;
                    self.sheets[i].scanned = true;
                    i += 1;
                    continue;
                } else {
                    match res.get(&u) {
                        resources::Outcome::Found(bytes) => {
                            let mut s = std::mem::replace(&mut self.sheets[i],
                                                          placeholder());
                            s.src = bytes;
                            s.loaded = true;
                            s.url = u.clone();
                            let s = build_sheet(self, s);
                            self.sheets[i] = s;
                            parsed.insert(u, i);
                            loaded += 1;
                        }
                        // NOT YET, so the position is LEFT ALONE -- not loaded,
                        // not scanned, and counted so the caller knows to come
                        // back. SPEC §5.3 rule 8: every other outcome is final
                        // and this one is a fact about the host.
                        //
                        // AND IT IS THE ONE BRANCH THAT DOES NOT ADVANCE `i`
                        // PAST A DECIDED SHEET, which is what makes a second
                        // call to `resolve` pick it up: the walk below moves on,
                        // but the flags it moves on from still say "unloaded".
                        resources::Outcome::Deferred => {
                            self.deferred += 1;
                            i += 1;
                            continue;
                        }
                        _ => {
                            // MARKED LOADED EVEN THOUGH IT IS NOT, so a fetch
                            // that failed is not tried again. The placeholder
                            // stays empty and contributes nothing.
                            self.sheets[i].loaded = true;
                            self.sheets[i].scanned = true;
                            i += 1;
                            continue;
                        }
                    }
                }
            }
            if self.sheets[i].loaded && !self.sheets[i].scanned {
                self.sheets[i].scanned = true;
                // AND WHAT IT IMPORTS GOES BEFORE IT, so the walk stays
                // where it is: what was just put in front of `i` is what it
                // should look at next.
                let spliced = self.splice_imports(&mut res, i);
                if spliced > 0 {
                    // AND THE PARSE CACHE IS RE-BASED, because `splice_imports`
                    // INSERTED sheets at `i` and `parsed` holds INDICES: every
                    // index at or after the insertion point now names a different
                    // sheet.
                    //
                    // THIS WAS A BUG UNTIL `bb repeat` DUMPED THE CORPUS (D812).
                    // Rule 7's cache hands out the slot that already holds a
                    // parse, and a stale slot hands out SOME OTHER SHEET'S
                    // ARENAS -- so a document could be given rules it never
                    // named. It showed as an import cycle whose bundle carried
                    // one empty sheet where Go's carried the sheet twice, and
                    // the values agreed only because the two sheets involved
                    // held identical rules.
                    //
                    // GO IS IMMUNE BY ACCIDENT OF TYPE: its `parsed` maps a URL
                    // to a `*Sheet`, and a pointer survives an insertion. Ours
                    // maps to a `usize` because Rust will not have two owners of
                    // one sheet's arenas -- which is the same reason the copy
                    // below exists, and the cost of it is this.
                    for v in parsed.values_mut() {
                        if *v >= i {
                            *v += spliced as usize;
                        }
                    }
                    continue;
                }
            }
            i += 1;
        }
        // AND THE CASCADE BEFORE THE IMAGES, not after. A stage ends with
        // the document consistent, which is why it runs at all — but a CSS
        // image is named by a COMPUTED VALUE, so the walk that finds one
        // needs the cascade to have already taken the sheets this phase
        // fetched into account. An image changes no computed value.
        if loaded > 0 {
            e.cascade(self);
        }
        loaded += self.resolve_images(&mut res);
        loaded += self.resolve_css_images(e, &mut res);
        loaded += self.resolve_objects(&mut res);
        loaded += self.resolve_fonts(&mut res);
        // AND THE DISPLAY ARENA IS DROPPED, because what an element REPRESENTS is
        // now part of it and this phase is what settles that. Nothing cleared this
        // cache before and nothing needed to: `rp-unsaid` was the only answer, so
        // the arena did not depend on the phase. It does now, and a cache that
        // outlived the fact it was computed from would make `display()` before
        // `resolve()` permanent.
        self.disp = None;
        // AND THE BOX TREE WITH IT: the tree is built FROM `disp`, so a cache
        // outliving that arena would outlive the facts underneath it. An
        // `<object>` whose data did not arrive becomes an ORDINARY element here,
        // and an ordinary element's children are visited where a replaced
        // element's are not -- so the tree's shape changes across this line.
        self.boxes = None;
        self.resolved = true;
        // AND WRITTEN BACK, so the next round starts where this one stopped -- and
        // the registry goes back too, cache and all.
        self.res_bytes = res.charged();
        self.res = Some(res);
        loaded
    }

    /// What `sheets[i].href` resolves against, and what a reference written
    /// INSIDE that sheet resolves against. They are different questions —
    /// `css/a.css` names `b.css`, so the import's href resolves against
    /// `css/a.css` while a `url()` in the fetched `css/b.css` resolves
    /// against `css/b.css` — and both fall back to the document's base.
    fn href_base(&mut self, i: usize) -> String {
        let b = self.sheets[i].base.clone();
        if b.is_empty() { self.base_url() } else { b }
    }

    fn inner_base(&mut self, i: usize) -> String {
        if i >= self.sheets.len() {
            return self.base_url();
        }
        let u = self.sheets[i].url.clone();
        if u.is_empty() { self.base_url() } else { u }
    }

    /// An element's intrinsic image size, and false when the element is not
    /// an `<img>`, or its `src` did not resolve, or what came back was not
    /// an image this build reads.
    /// Obtains something from the provider -- SPEC §2.0.2. `None` when no provider
    /// is registered, which is a component asking for something this embedder does
    /// not supply and is not an error.
    ///
    /// SPEC §2.0.3 makes this continuation-passing in the binding an expander is
    /// written against, because JavaScript cannot block on a promise. THIS HOST CAN
    /// BLOCK, so the provider answers inline and this reads as an ordinary call --
    /// which is what §2.0.3 says the Rust, Go, Java and C# bindings do.
    pub fn acquire(&mut self, key: &str, options: Option<Thing>) -> Option<Thing> {
        let p = match self.cfg.provider.clone() {
            None => return None,
            Some(p) => p,
        };
        let thing = p.acquire(key, options);
        if let Some(t) = thing.clone() {
            self.acquired.push(Acquisition { thing: t, released: false });
        }
        thing
    }

    /// Gives one back early. SPEC §2.0.2: A SECOND RELEASE IS A NO-OP rather than an
    /// error, so an expander that releases and is then swept at the end of the run
    /// does not see its provider called twice.
    pub fn release(&mut self, thing: &Thing) {
        // THE LAST MATCHING ACQUISITION, not the first: acquiring one key twice and
        // releasing once should give back the later one, so that what is left
        // outstanding is the one that was held longest.
        //
        // AND THE DIRECTION CANNOT BE OBSERVED FROM OUTSIDE, which is stated rather
        // than left for a mutation to find. Two acquisitions only race here when they
        // are THE SAME THING -- `Rc::ptr_eq` is the test -- and then whichever slot is
        // marked, the other is swept at the end of the run and the provider is handed
        // an identical value both times. So a scan in either direction produces the
        // same sequence of `release` calls. A mutation that reverses it survives
        // `bb wasm`, correctly; what the direction buys is that the document's own
        // list stays in the order SPEC §2.0.2 describes, which matters to a reader
        // and to any future rule that looks at WHICH acquisition is outstanding.
        // D804.
        let mut found = None;
        for i in (0..self.acquired.len()).rev() {
            if self.acquired[i].released {
                continue;
            }
            if Rc::ptr_eq(&self.acquired[i].thing, thing) {
                found = Some(i);
                break;
            }
        }
        if let Some(i) = found {
            self.acquired[i].released = true;
            let t = self.acquired[i].thing.clone();
            if let Some(p) = self.cfg.provider.clone() {
                p.release(t);
            }
        }
    }

    /// Releases everything still outstanding, NEWEST FIRST -- SPEC §2.0.2, so an
    /// expander that forgets does not leak.
    ///
    /// REVERSE because an acquisition made while another was held may depend on it,
    /// exactly as a stack of drops does. AND IT RUNS EVEN WHEN THE RUN ENDS IN AN
    /// ERROR, which is the half that makes this a lifecycle rather than a convention
    /// -- `ReleaseGuard` is how, because Rust has no `defer`.
    pub fn release_all(&mut self) {
        let p = self.cfg.provider.clone();
        for i in (0..self.acquired.len()).rev() {
            if self.acquired[i].released {
                continue;
            }
            self.acquired[i].released = true;
            if let Some(ref p) = p {
                p.release(self.acquired[i].thing.clone());
            }
        }
        self.acquired.clear();
    }

    /// How many acquisitions are still outstanding. WORTH EXPOSING because the
    /// lifecycle is otherwise invisible from outside: "every acquisition released by
    /// the time the run has ended" is a claim a gate can only check by asking.
    pub fn outstanding(&mut self) -> i32 {
        self.acquired.iter().filter(|a| !a.released).count() as i32
    }

    /// A resource registry for THIS document, built from an engine's resolvers --
    /// what `ctx.resource` reads through.
    ///
    /// AN EXPANDER PERFORMS NO I/O OF ITS OWN, which is SPEC §2.0.2's fourth point:
    /// anything it needs comes through the CONTEXT, "so that caching and determinism
    /// hold". An expander that opened a file itself would be outside both.
    ///
    /// THE REFERENCE IS RESOLVED BY THE REGISTRY and not here (SPEC §5.3 rule 3),
    /// against the base it was built with -- resolving first and handing over the
    /// answer would be a second place that could disagree with the registry about
    /// what rule 3 means.
    /// NO ENGINE PARAMETER, because a document carries the config it was expanded
    /// under and the resolvers are the CONFIG's -- so asking for the engine back
    /// would be a parameter the Go binding does not have and could not disagree
    /// with.
    pub fn resource(&mut self, reference: &str) -> resources::Outcome {
        self.ensure_resources();
        let mut res = self.res.take().unwrap();
        let out = res.get(reference);
        self.res_bytes = res.charged();
        self.res = Some(res);
        out
    }

    /// Builds the document's registry if it has none yet.
    ///
    /// TAKEN AND PUT BACK by every caller, because a registry holds closures and a
    /// `&mut self` method cannot lend one out while `self` is also borrowed. The Go
    /// half keeps a pointer and never has to say so.
    fn ensure_resources(&mut self) {
        if self.res.is_some() {
            return;
        }
        let base = self.base_url();
        let mut res = resources::Resources::new(&base);
        res.charge_from(self.res_bytes);
        for (scheme, f) in self.cfg.resolvers.clone().iter() {
            let f = f.clone();
            res.resolver(scheme, Box::new(move |u: &str| f(u)));
        }
        self.res = Some(res);
    }

    /// How many resource bytes this document has charged against SPEC 5.5's total.
    /// 
    /// WORTH EXPOSING for two reasons. An embedder reporting progress or accounting for
    /// a budget wants it, and it is the only way a gate can SEE that the total is the
    /// document's: a bound is enforced by a panic, so a test that the total is carried
    /// between registries otherwise has to provoke a breach -- and the WASM arm cannot,
    /// because that build has no environment to lower a limit through. A number that can
    /// be printed is a claim that can be compared.
    pub fn resource_bytes(&mut self) -> i64 {
        self.res_bytes
    }

    /// How many positions the last `resolve` left unfilled because a resolver
    /// answered "not yet" (SPEC §5.3 rule 8). A caller that sees more than nought
    /// supplies what was wanted and calls `resolve` again. Always nought for a
    /// host that can block, which is why `expand` does not look at it.
    pub fn deferred(&mut self) -> i32 {
        self.deferred
    }

    /// Whether `float` takes effect on an element (P3.13 inline floats S3):
    /// `left` or `right`, and not on an out-of-flow box (CSS 2.1 §9.7) or a
    /// flex or grid item (css-flexbox-1 §4, css-grid-1 §5.2) -- the same
    /// three exclusions `layout_facts` makes for `bm-float`. Asked where no
    /// box model is to hand: the display arena and the paint arena.
    fn floats(&mut self, el: i32) -> bool {
        if el < 0 || dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
            return false;
        }
        match self.value(el, "float").trim() {
            "left" | "right" => {}
            _ => return false,
        }
        match self.value(el, "position").trim() {
            "absolute" | "fixed" => return false,
            _ => {}
        }
        let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        if p >= 0 && dom::node_at(&mut self.nodes, p, dom::nf_kind()) == dom::nk_element() {
            match self.value(p, "display").trim() {
                "flex" | "inline-flex" | "grid" | "inline-grid" => return false,
                _ => {}
            }
        }
        true
    }

    /// A replaced element's used width and height (D926); see the Go host's
    /// `replacedSize`.
    fn replaced_size(&mut self, el: i32, wv: i32, hv: i32) -> (i32, i32) {
        let (nw, nh, ok) = self.image_of(el);
        if !ok || self.value(el, "width").contains('%')
            || self.value(el, "height").contains('%') {
            return (wv, hv);
        }
        let nw_lu = lu::lu_from_px(nw);
        let nh_lu = lu::lu_from_px(nh);
        let w = sizing::sz_replaced(wv, hv, nw_lu, nh_lu, nw_lu, nh_lu, 1);
        (w, sizing::sz_replaced_height(hv, wv, w, nh_lu, nw_lu, nh_lu))
    }

    pub fn image_of(&mut self, el: i32) -> (i32, i32, bool) {
        // AND DIVIDED BY ITS DENSITY, which is what a `2x` descriptor MEANS:
        // a two-hundred pixel picture offered at `2x` is a hundred CSS
        // pixels across.
        let den = match self.img_density.get(&el) {
            Some(&d) if d > 0 => d,
            _ => srcset::ss_one(),
        };
        match self.images.get(&el).map(|&i| &self.imgs[i]) {
            Some(im) if !im.kind.is_empty() =>
                (at_density(im.width, den), at_density(im.height, den), true),
            _ => (0, 0, false),
        }
    }

    /// The width a picture will be drawn at, in CSS pixels, which is what
    /// turns a `w` descriptor into a density.
    ///
    /// THE VIEWPORT IS THE DEFAULT AND `sizes` IS THE OVERRIDE — HTML's
    /// default source size is `100vw`, so this is the right answer for
    /// every `<img>` that carries no `sizes`.
    fn source_size(&mut self) -> i32 {
        let px = self.cfg.viewport_width / 64;
        if px <= 0 { 1 } else { px }
    }

    /// The `srcset` text that applies to an `<img>`, and whether it came
    /// from a `<source>` rather than from the element itself.
    ///
    /// THE `<source>`s COME FIRST AND THE `<img>` IS THE FALLBACK, which is
    /// the whole of what `<picture>` is. A `type` this build cannot read is
    /// how a page says "skip me", and the two types are the two readers
    /// `image_at` has.
    fn source_set_for(&mut self, el: i32) -> (String, String, bool) {
        let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        if p < 0 || self.tag_name(p) != "picture" {
            return (self.attr(el, "srcset"), self.attr(el, "sizes"), false);
        }
        let mut c = dom::node_at(&mut self.nodes, p, dom::nf_first());
        while c >= 0 && c != el {
            let next = dom::node_at(&mut self.nodes, c, dom::nf_next());
            let kind = dom::node_at(&mut self.nodes, c, dom::nf_kind());
            if kind == dom::nk_element() && self.tag_name(c) == "source" {
                let ss = self.attr(c, "srcset");
                let t = self.attr(c, "type");
                let m = self.attr(c, "media");
                if !ss.trim().is_empty()
                    && (t.trim().is_empty() || reads_type(&t))
                    && (m.trim().is_empty() || self.media_matches(&m))
                {
                    // AND THE `sizes` COMES WITH IT: it belongs to
                    // whichever element provided the source set.
                    let sizes = self.attr(c, "sizes");
                    return (ss, sizes, true);
                }
            }
            c = next;
        }
        (self.attr(el, "srcset"), self.attr(el, "sizes"), false)
    }

    /// HTML's `sizes` attribute as a width in CSS pixels, or -1 when it
    /// names none.
    ///
    /// A LIST OF (CONDITION, LENGTH) AND THE FIRST MATCH WINS. An entry
    /// whose length does not resolve is skipped rather than ending the list,
    /// which is what makes `sizes="auto"` harmless: it is a lazy-loading
    /// hint and a print engine loads nothing lazily.
    fn sizes_value(&mut self, text: &str) -> i32 {
        if text.trim().is_empty() {
            return -1;
        }
        let b = text.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let n = port::cells_len(&mut toks);
        let mut ctx = self.length_context();
        let mut prog = port::Cells::new();
        let mut ops = port::Cells::new();
        let mut stack = port::Cells::new();
        let mut from = 0;
        let mut depth = 0;
        let mut i = 0;
        while i <= n {
            if i < n {
                let k = port::cells_at(&mut toks, i);
                if k == csstokens::ct_function() || k == csstokens::ct_lparen() {
                    depth += 1;
                    i += 3;
                    continue;
                }
                if k == csstokens::ct_rparen() {
                    if depth > 0 {
                        depth -= 1;
                    }
                    i += 3;
                    continue;
                }
                // THE SPLIT IS AT A TOP-LEVEL COMMA: a `clamp(1px, 2vw,
                // 3px)` holds two commas that separate nothing.
                if k != csstokens::ct_comma() || depth > 0 {
                    i += 3;
                    continue;
                }
            }
            let at = size_start(&mut toks, from, i);
            if at >= 0 && self.condition_matches(&b, &mut toks, from, at) {
                let sort = cssvalues::abs_length(&mut prog, &mut ops,
                                                 &mut stack, &mut ctx, &b,
                                                 &mut toks, at, i);
                if sort == cssvalues::ev_length() {
                    let v = cssvalues::math_value(&mut stack) / 64;
                    if v > 0 {
                        return v;
                    }
                }
            }
            from = i + 3;
            i += 3;
        }
        -1
    }

    /// Whether the media condition in front of a size applies. An EMPTY one
    /// always does, which is what the last entry of a `sizes` list is.
    fn condition_matches(&mut self, b: &[u8], toks: &mut port::Cells,
                         from: i32, to: i32) -> bool {
        let mut start: i32 = -1;
        let mut end: i32 = -1;
        let mut i = from;
        while i < to {
            let k = port::cells_at(toks, i);
            if k != csstokens::ct_whitespace() && k != csstokens::ct_comment() {
                if start < 0 {
                    start = port::cells_at(toks, i + 1);
                }
                let e = port::cells_at(toks, i + 1)
                    + port::cells_at(toks, i + 2);
                if e > end {
                    end = e;
                }
            }
            i += 3;
        }
        if start < 0 {
            return true;
        }
        let text = String::from_utf8_lossy(
            &b[start as usize..end as usize]).to_string();
        self.media_matches(&text)
    }

    /// HTML's "select an image source" for one `<img>`: which reference to
    /// fetch, and how dense the picture it names is.
    fn pick_source(&mut self, el: i32) -> (String, i32) {
        let one = srcset::ss_one();
        let (text, sizes, from_source) = self.source_set_for(el);
        let src = self.attr(el, "src").trim().to_string();
        if text.trim().is_empty() {
            if from_source {
                return (String::new(), one);
            }
            return (src, one);
        }
        let mut size = self.source_size();
        let named = self.sizes_value(&sizes);
        if named > 0 {
            size = named;
        }
        let mut out = port::Cells::new();
        let mut work = port::Cells::new();
        let mut b = text.clone().into_bytes();
        let mut n = srcset::ss_parse(&mut out, &mut work, &b, 0,
                                     b.len() as i32);
        // AND THE `src` IS A CANDIDATE TOO, at one times — but only when the
        // set has no width descriptor and nothing already at one times,
        // which is HTML's own rule. Appended as TEXT because that is the one
        // spelling `ss_parse` reads it back from, so a `src` with a space in
        // it is left out rather than cut in half.
        if !from_source && !src.is_empty()
            && src.split_whitespace().count() == 1
            && !has_one_times(&mut out, n)
        {
            b = format!("{}, {}", text, src).into_bytes();
            n = srcset::ss_parse(&mut out, &mut work, &b, 0, b.len() as i32);
        }
        if n == 0 {
            if from_source {
                return (String::new(), one);
            }
            return (src, one);
        }
        let i = srcset::ss_pick(&mut out, self.cfg.device_pixel_ratio, size);
        if i < 0 {
            return (String::new(), one);
        }
        let at = srcset::ss_at(&mut out, i, srcset::sf_url_at());
        let span = srcset::ss_at(&mut out, i, srcset::sf_url_span());
        let r = String::from_utf8_lossy(
            &b[at as usize..(at + span) as usize]).to_string();
        (r, srcset::ss_density_of(&mut out, i, size))
    }

    /// The intrinsic size of the nth image a computed value names —
    /// `background-image: url(cat.png)` is n = 0 — and false when there is
    /// no nth image, or its URL did not resolve, or what came back was not
    /// an image this build reads.
    ///
    /// AN INHERITED ONE COUNTS. `list-style-image` inherits, so a child that
    /// declares nothing still has the image its parent's declaration named.
    pub fn image_in(&mut self, el: i32, property: &str, n: i32)
                    -> (i32, i32, bool) {
        let row = self.prop_row(property);
        if row == i32::MIN {
            return (0, 0, false);
        }
        let den = match self.css_density.get(&(el, row, n, 0)) {
            Some(&d) if d > 0 => d,
            _ => srcset::ss_one(),
        };
        match self.css_images.get(&(el, row, n, 0)).map(|&i| &self.imgs[i]) {
            Some(im) if !im.kind.is_empty() =>
                (at_density(im.width, den), at_density(im.height, den), true),
            _ => (0, 0, false),
        }
    }

    /// Which option of an `image-set()` this build takes, and how dense it
    /// is.
    ///
    /// THE `type()` FILTER IS THE HOST'S, because which MIME types can be
    /// read is a property of this BUILD — its decoders — and kin has none.
    /// AND THE CHOICE IS `srcset`'s, which is the point of the row shape.
    fn pick_image_set(&mut self, src: &[u8], toks: &mut port::Cells,
                      at: i32, end: i32) -> Option<(String, i32)> {
        let mut out = port::Cells::new();
        let mut types = port::Cells::new();
        let n = imageset::is_parse(&mut out, &mut types, src, toks, at, end);
        if n == 0 {
            return None;
        }
        let mut keep: Vec<i32> = Vec::new();
        let mut filtered = port::Cells::new();
        for k in 0..n {
            let ta = port::cells_at(&mut types,
                k * imageset::is_stride() + imageset::if_type_at());
            if ta >= 0 {
                let ts = port::cells_at(&mut types,
                    k * imageset::is_stride() + imageset::if_type_span());
                let t = String::from_utf8_lossy(
                    &src[ta as usize..(ta + ts) as usize]).to_string();
                if !reads_type(&t) {
                    continue;
                }
            }
            for f in 0..srcset::ss_stride() {
                let v = srcset::ss_at(&mut out, k, f);
                port::cells_push(&mut filtered, v);
            }
            keep.push(k);
        }
        if keep.is_empty() {
            return None;
        }
        // THE SOURCE SIZE MEANS NOTHING HERE: an `image-set()` has no width
        // descriptors, so no option needs one.
        let i = srcset::ss_pick(&mut filtered, self.cfg.device_pixel_ratio, 0);
        if i < 0 {
            return None;
        }
        let k = keep[i as usize];
        let u = srcset::ss_at(&mut out, k, srcset::sf_url_at());
        let span = srcset::ss_at(&mut out, k, srcset::sf_url_span());
        if span <= 0 {
            return None;
        }
        let r = String::from_utf8_lossy(
            &src[u as usize..(u + span) as usize]).to_string();
        Some((r, srcset::ss_at(&mut out, k, srcset::sf_value())))
    }

    /// A property's row, custom or not, and `i32::MIN` for a name nothing
    /// knows — because a custom property's row is itself negative.
    fn prop_row(&mut self, property: &str) -> i32 {
        let nb = property.as_bytes();
        if property.starts_with("--") {
            let i = custom::cn_find(&mut self.cnames, &mut self.ctext, nb, 0,
                                    nb.len() as i32);
            if i < 0 {
                return i32::MIN;
            }
            return custom::cp_key(i);
        }
        let r = propname::property_row(nb, 0, nb.len() as i32);
        if r < 0 { i32::MIN } else { r }
    }

    /// Fetches one reference and reads its header, once per resolved URL —
    /// SPEC §5.3 rule 7. None when the reference does not resolve or the
    /// fetch fails, which is a different thing from bytes that are not an
    /// image: those answer an Image with an empty kind.
    fn image_at(&mut self, res: &mut resources::Resources, base: &str,
                reference: &str) -> Option<usize> {
        let u = match res.resolve_against(base, reference) {
            Some((u, _)) => u,
            None => return None,
        };
        if let Some(&hit) = self.img_by_url.get(&u) {
            return Some(hit);
        }
        let bytes = match res.get(&u) {
            resources::Outcome::Found(b) => b,
            // NOT YET (SPEC §5.3 rule 8), so NOTHING IS INTERNED and the deferral
            // is counted. Interning an absent image would be indistinguishable
            // from an image that was fetched and is not one -- which is a real
            // answer this document does not have yet.
            resources::Outcome::Deferred => {
                self.deferred += 1;
                return None;
            }
            _ => return None,
        };
        // THE SAME PURE FUNCTION THE TASK PATH USES, so the two cannot disagree
        // about what a header says -- which is the only reason one of them being
        // parallel is safe.
        let (kind, width, height) = decode_image(&bytes);
        let im = Image { width, height, bytes, kind };
        // INTERNED ONCE, and the index is what rule 7 hands out: a second
        // place naming this URL gets the same number and the bundle carries
        // the bytes once.
        let ix = self.imgs.len();
        self.imgs.push(im);
        self.img_by_url.insert(u, ix);
        Some(ix)
    }

    /// How many `@font-face` rules the resolve phase filled.
    pub fn face_count(&mut self) -> usize { self.faces.len() }

    /// One of them, in the order the document declared them.
    pub fn face_at(&mut self, i: usize) -> (String, i32, String) {
        match self.faces.get(i) {
            Some(f) => (f.family.clone(), f.units_per_em, f.kind.clone()),
            None => (String::new(), 0, String::new()),
        }
    }

    /// The sfnt of the ith face, which is what stage 2 shapes with.
    pub fn face_bytes(&mut self, i: usize) -> Vec<u8> {
        match self.faces.get(i) {
            Some(f) => f.sfnt.clone(),
            None => Vec::new(),
        }
    }

    /// The token index of the named descriptor in an at-rule, or -1. A
    /// DESCRIPTOR IS NOT A PROPERTY (D220), so the name is compared as a
    /// spelled-out word.
    fn descriptor_of(&mut self, i: usize, rule: i32, which: i32) -> i32 {
        let src = self.sheets[i].src.clone();
        let mut d = sheet::rule_at(&mut self.sheets[i].rules, rule,
                                   sheet::rf_first_decl());
        while d >= 0 {
            let next = sheet::decl_at(&mut self.sheets[i].decls, d,
                                      sheet::df_next());
            let t = sheet::decl_at(&mut self.sheets[i].decls, d,
                                   sheet::df_name());
            if t >= 0 {
                let at = port::cells_at(&mut self.sheets[i].toks, t + 1);
                let span = port::cells_at(&mut self.sheets[i].toks, t + 2);
                if sheet::span_word(&src, at, at + span, sheet::ds_size(which),
                                    which) == 1 {
                    return d;
                }
            }
            d = next;
        }
        -1
    }

    /// Fills the font set SPEC §2.1 asks for: every `@font-face` the
    /// document declares, with the bytes stage 2 will need.
    /// Fetches every `<object data>`, and keeps only WHETHER it arrived.
    ///
    /// §15.4's condition for an `object` is about what the element REPRESENTS,
    /// and that is a question about a fetch rather than about a decode. So this
    /// asks the registry and records the elements that got an answer; what the
    /// bytes were is nobody's question yet.
    ///
    /// AN `<object>` WITH NO `data` NEVER ENTERS THE SET, which is the right
    /// answer and not an oversight: an object naming nothing represents nothing,
    /// so it is an ordinary element showing its fallback.
    fn resolve_objects(&mut self, res: &mut resources::Resources) -> i32 {
        let base = self.base_url();
        let mut got = 0;
        // THE SAME TWO-STEP THE IMAGES USE: which elements name what, and then
        // the fetches. Here the plan is only needed to keep `self` unborrowed
        // while the resolver runs.
        let mut plan: Vec<(i32, String)> = Vec::new();
        let mut settled: Vec<i32> = Vec::new();
        for el in self.elements() {
            if self.tag_name(el) != "object" {
                continue;
            }
            let data = self.attr(el, "data");
            if data.is_empty() {
                // AN `<object>` NAMING NOTHING REPRESENTS NOTHING, and that is
                // SETTLED rather than unanswered: there is no fetch to wait for,
                // so it is an ordinary element showing its fallback at once.
                settled.push(el);
                continue;
            }
            // AN `<object data>` IS WRITTEN IN THE DOCUMENT, so it resolves
            // against the document's base like an `<img src>` does.
            if let Some((u, _)) = res.resolve_against(&base, &data) {
                plan.push((el, u));
            }
        }
        for el in settled {
            self.objects.entry(el).or_insert(false);
        }
        for (el, u) in plan {
            match res.get(&u) {
                resources::Outcome::Found(_) => {
                    if self.objects.insert(el, true) != Some(true) {
                        got += 1;
                    }
                }
                // NOT YET (SPEC §5.3 rule 8): nothing is recorded and the
                // deferral is counted, so a later round asks again. Recording it
                // either way would settle a fetch that had not finished -- as
                // absent it would make the fallback permanent, and the element
                // stays what it was until something definite arrives.
                resources::Outcome::Deferred => self.deferred += 1,
                // AND EVERY OTHER OUTCOME IS SETTLED: absent, denied, failed and
                // a URL that is not one are all "this object represents
                // nothing", which is what makes its fallback render.
                _ => {
                    self.objects.entry(el).or_insert(false);
                }
            }
        }
        got
    }

    fn resolve_fonts(&mut self, res: &mut resources::Resources) -> i32 {
        let mut jobs: Vec<(usize, i32)> = Vec::new();
        for i in 0..self.sheets.len() {
            if !self.sheets[i].loaded || self.sheets[i].src.is_empty() {
                continue;
            }
            let src = self.sheets[i].src.clone();
            let n = sheet::rule_count(&mut self.sheets[i].rules);
            for r in 0..n {
                if sheet::rule_at(&mut self.sheets[i].rules, r,
                                  sheet::rf_kind()) != sheet::rk_at() {
                    continue;
                }
                let name = sheet::rule_at(&mut self.sheets[i].rules, r,
                                          sheet::rf_name());
                if name < 0 {
                    continue;
                }
                if sheet::at_is_font_face(&src, &mut self.sheets[i].toks, name)
                    == 1
                {
                    jobs.push((i, r));
                }
            }
        }
        let mut got = 0;
        for (i, r) in jobs {
            let base = self.inner_base(i);
            if let Some(f) = self.face_from(res, i, r, &base) {
                self.faces.push(f);
                got += 1;
            }
        }
        got
    }

    /// One `@font-face` rule filled, or None when nothing in its `src` could
    /// be had.
    ///
    /// THE SOURCES ARE TRIED IN WRITTEN ORDER AND THE FIRST THAT WORKS WINS,
    /// which is what the `src` list IS. A source pruned by `format()` costs
    /// no fetch at all, and one that turns out not to be a font does not end
    /// the list either.
    fn face_from(&mut self, res: &mut resources::Resources, i: usize, r: i32,
                 base: &str) -> Option<Face> {
        let sd = self.descriptor_of(i, r, sheet::ds_src());
        if sd < 0 {
            return None;
        }
        let fd = self.descriptor_of(i, r, sheet::ds_family());
        let family = if fd >= 0 {
            self.decl_text(i as i32, fd)
        } else {
            String::new()
        };
        let mut descr = family.clone();
        // AND `unicode-range` AS A FIFTH PART (D916).
        for which in [sheet::ds_weight(), sheet::ds_style(), sheet::ds_stretch(),
                      sheet::ds_unicode_range()] {
            descr.push(';');
            let dd = self.descriptor_of(i, r, which);
            if dd >= 0 {
                descr.push_str(&self.decl_text(i as i32, dd));
            }
        }
        let src = self.sheets[i].src.clone();
        let from = sheet::decl_at(&mut self.sheets[i].decls, sd,
                                  sheet::df_value());
        let to = sheet::decl_at(&mut self.sheets[i].decls, sd,
                                sheet::df_value_end());
        let mut list = port::Cells::new();
        let count = fontface::ff_src(&mut list, &src,
                                     &mut self.sheets[i].toks, from, to);
        for k in 0..count {
            if fontface::src_at(&mut list, k, fontface::sf_ok()) != 1 {
                continue;
            }
            // A `local()` IS NOT A FETCH AND IS NOT DONE: it names a face
            // the SYSTEM has, and nome has no system font source yet.
            if fontface::src_at(&mut list, k, fontface::sf_kind())
                != fontface::sk_url()
            {
                continue;
            }
            if !decodes(fontface::src_at(&mut list, k, fontface::sf_format())) {
                continue;
            }
            let t = fontface::src_at(&mut list, k, fontface::sf_at());
            if t < 0 {
                continue;
            }
            let at = fontface::text_at(&mut self.sheets[i].toks, t);
            let span = fontface::text_span(&mut self.sheets[i].toks, t);
            if span <= 0 {
                continue;
            }
            let reference = String::from_utf8_lossy(
                &src[at as usize..(at + span) as usize]).to_string();
            let u = match res.resolve_against(base, &reference) {
                Some((u, _)) => u,
                None => continue,
            };
            if let Some(hit) = self.face_by_url.get(&u) {
                if hit.kind.is_empty() {
                    continue;
                }
                return Some(Face {
                    family,
                    sfnt: hit.sfnt.clone(),
                    kind: hit.kind.clone(),
                    units_per_em: hit.units_per_em,
                    descr,
                });
            }
            let bytes = match res.get(&u) {
                resources::Outcome::Found(b) => b,
                // NOT YET (SPEC §5.3 rule 8): nothing goes in `face_by_url`, so the
                // next round asks again.
                resources::Outcome::Deferred => {
                    self.deferred += 1;
                    continue;
                }
                _ => continue,
            };
            let (sfnt, kind) = sfnt_of(&bytes);
            let upem = if kind.is_empty() {
                0
            } else {
                metrics::units_per_em(&sfnt)
            };
            self.face_by_url.insert(u, Face {
                family: String::new(),
                sfnt: sfnt.clone(),
                kind: kind.clone(),
                units_per_em: upem,
                descr: String::new(),
            });
            if kind.is_empty() {
                continue;
            }
            return Some(Face { family, sfnt, kind, units_per_em: upem, descr });
        }
        None
    }

    /// Fetches every `<img src>` and reads its header.
    /// Fetches every `<img src>` and reads its header.
    ///
    /// THE FIRST CALLER OF THE `Task` PORT, and it is three steps because SPEC §6's
    /// first rule demands it: a task is a pure function of IMMUTABLE INPUTS to owned
    /// output. So the phase splits into what can be a task and what cannot.
    ///
    ///   1. FETCH, SERIALLY. A resolver is the EMBEDDER'S code and nome does not
    ///      know whether it may be called from two threads -- the WASM and pod
    ///      bindings' resolvers read thread-local tables, and a C one takes a
    ///      `void *user` nobody promised was shared. So fetching stays on one
    ///      thread. This is the honest boundary: the parallelisable part of image
    ///      resolution is the DECODE, not the fetch.
    ///   2. DECODE, THROUGH THE PORT. `decode_image` is a pure function of bytes,
    ///      which is what rule 1 asks for and what makes it safe to hand to four
    ///      different memory models.
    ///   3. PAIR EACH RESULT WITH ITS OWN SUBMISSION, which is rule 3 -- and the
    ///      pairing is the WHOLE of rule 3 here. I first wrote that the intern INDEX
    ///      was what made the order matter, because rule 7 hands the index out. That
    ///      is false, and a mutation said so: fetching in REVERSE mention order
    ///      renumbers every image and changes nothing, because `image_rows`
    ///      renumbers again by first reference in element order, on purpose, so a
    ///      bundle never carries an interning accident. WHAT IS OBSERVABLE IS WHICH
    ///      BYTES A DECODED HEADER BELONGS TO: reading `decoded` by any other index
    ///      than its submission gives one image another's size, and that is red.
    ///
    /// AND THE ORDER OF EVERY ANSWER IS UNCHANGED FROM THE SERIAL VERSION, which is
    /// the point of the exercise: `bb repeat`'s fifth pass runs the 180-document
    /// corpus under both runners and requires one hash.    ///
    /// AND IT STAYS A CALLER THOUGH THE BENCHMARK SAYS PARALLEL LOSES. `bb bench-tasks`
    /// makes the parallel runner twice as slow over 4,096 images and slower at every
    /// scale down to eight, because `pr_find` reaches IHDR on the first chunk and the
    /// work per unit is O(1) -- SPEC §6 has image decoding struck off its candidate
    /// list now. What this caller is FOR is the gate: serial is the default, so
    /// `task_run` here is a plain map and costs nothing, and it is the only thing that
    /// makes `bb repeat`'s fifth pass ask about real documents instead of a harness.
    /// Deleting it would make that pass vacuous, which is a worse trade than a call
    /// that is a map.
    fn resolve_images(&mut self, res: &mut resources::Resources) -> i32 {
        let base = self.base_url();
        // STEP 1a: which elements name what, in document order.
        let mut plan: Vec<(i32, i32, String)> = Vec::new();
        for el in self.elements() {
            if self.tag_name(el) != "img" {
                continue;
            }
            let (reference, den) = self.pick_source(el);
            if reference.is_empty() {
                continue;
            }
            // AN `<img src>` IS WRITTEN IN THE DOCUMENT, so it resolves against the
            // document's base and not against any stylesheet.
            if let Some((u, _)) = res.resolve_against(&base, &reference) {
                plan.push((el, den, u));
            }
        }
        // STEP 1b: FETCH, serially, the URLs not already interned -- in FIRST-MENTION
        // order, which is the order the serial version interned them in.
        let mut fetch: Vec<(String, Vec<u8>)> = Vec::new();
        for (_, _, u) in plan.iter() {
            if self.img_by_url.contains_key(u) {
                continue;
            }
            // AND THE SAME URL TWICE IS FETCHED ONCE. A COST GUARD AND NOT A
            // CORRECTNESS ONE, and a mutation proved which: dropping this line
            // interns the bytes twice, the second `insert` wins, and both elements
            // still share one image -- so the bundle is identical. What it costs is
            // a second copy of a possibly large image and a second decode task,
            // which no gate can see. SPEC §5.3 rule 7 is kept by `img_by_url`
            // either way.
            if fetch.iter().any(|(k, _)| k == u) {
                continue;
            }
            match res.get(u) {
                resources::Outcome::Found(b) => fetch.push((u.clone(), b)),
                // NOT YET (SPEC §5.3 rule 8): nothing is interned and the deferral
                // is counted, so a later round asks again.
                resources::Outcome::Deferred => self.deferred += 1,
                _ => {}
            }
        }
        // STEP 2: DECODE, through the port.
        let decoded = port::task_run(fetch.len(), |i| decode_image(&fetch[i].1));
        // STEP 3: INTERN IN SUBMISSION ORDER.
        for (i, (u, bytes)) in fetch.into_iter().enumerate() {
            let (kind, width, height) = decoded[i].clone();
            let ix = self.imgs.len();
            self.imgs.push(Image { width, height, bytes, kind });
            self.img_by_url.insert(u, ix);
        }
        let mut got = 0;
        for (el, den, u) in plan {
            if let Some(&ix) = self.img_by_url.get(&u) {
                self.images.insert(el, ix);
                self.img_density.insert(el, den);
                got += 1;
            }
        }
        got
    }

    /// Fetches every image a computed VALUE names.
    ///
    /// A DIFFERENT WALK FROM `<img>`'s, AND THE SAME PHASE. An `<img src>`
    /// is an attribute, so the walk over elements finds it;
    /// `background-image: url(cat.png)` is a VALUE, so nothing in the DOM
    /// mentions it and the cascade has to have run first.
    ///
    /// TWO PASSES, BECAUSE THE SECOND ONE IS OVER EVERY ELEMENT. The set of
    /// properties that could name an image is tiny and the document decides
    /// it; the second pass then asks the resolver for those properties on
    /// every element, which is what makes an inherited `list-style-image` an
    /// answer and not a gap.
    ///
    /// NOT RESTRICTED TO THE PROPERTIES THAT TAKE `<image>`, which would be
    /// a second hand-kept table of what the grammar already says. The
    /// phase's job is every REFERENCED URL, so `url()` anywhere is fetched
    /// and the header decides what it is.
    fn resolve_css_images(&mut self, e: &Engine,
                          res: &mut resources::Resources) -> i32 {
        let mut got = 0;
        for prop in self.url_properties() {
            for el in self.elements() {
                let v = self.resolved(el, prop, 0);
                if v.initial || v.text.is_empty() {
                    continue;
                }
                // WHICH SHEET IT WAS WRITTEN IN is what the reference
                // resolves against (css-values §4.2), and the winning row
                // is what says.
                let base = if v.row >= 0 {
                    let which = computed::sv_at(&mut self.style, v.row,
                                                computed::vf_sheet());
                    self.inner_base(which as usize)
                } else {
                    self.base_url()
                };
                got += self.fetch_value_images(res, el, prop, 0, &v.text,
                                               &base);
            }
        }
        // AND THE PSEUDO-ELEMENTS THAT GENERATE, which is the other half of
        // the same phase (D778): `p::before { content: url(pic.png) }` names
        // an image no element declares and no element inherits, so a walk over
        // the element arena alone fetched nothing and the box tree had a
        // `content` list with an image item it had to drop. The Go half's
        // comments are the argument for the three names and for asking
        // `declares_pseudo` before building an arena.
        for name in ["before", "after", "marker"] {
            let code = pseudo_code(name);
            if !self.declares_pseudo(code) {
                continue;
            }
            if !self.pstyle.iter().any(|(c, _)| *c == code) {
                e.cascade_as(self, code);
            }
            for prop in self.url_properties_in(code) {
                for el in self.elements() {
                    if let Some((text, base)) = self.pseudo_own(code, el, prop)
                    {
                        got += self.fetch_value_images(res, el, prop, code,
                                                       &text, &base);
                    }
                }
            }
        }
        got
    }

    /// Whether any stylesheet has a rule about one particular generated
    /// pseudo-element.
    ///
    /// ASKED BEFORE THE ARENA IS BUILT, because building one is a cascade and
    /// the resolve phase is the one caller that has to ask about all three at
    /// once. A `style` attribute has no selector, so there is nothing in one
    /// that could be about a pseudo-element.
    ///
    /// AND ONLY ONE OF ITS TWO ANSWERS IS A RULE: saying NO when a rule names
    /// one loses an image, and saying YES when none does costs a cascade over
    /// an arena that ends up empty. The Go half's comment is the equivalence
    /// argument, which is why a mutation making this over-eager survives.
    fn declares_pseudo(&mut self, code: i32) -> bool {
        let mut bounds = port::Cells::new();
        for i in 0..self.sheets.len() {
            let mut sh = std::mem::replace(&mut self.sheets[i], placeholder());
            let mut found = false;
            let rules = sheet::rule_count(&mut sh.rules);
            for r in 0..rules {
                let base = sheet::rule_at(&mut sh.rules, r, sheet::rf_sel());
                let span = sheet::rule_at(&mut sh.rules, r,
                                          sheet::rf_sel_len());
                if base < 0 || span <= 0 {
                    continue;
                }
                let stop = base + span;
                let count = selectors::selector_count(&mut sh.sels, base);
                for k in 0..count {
                    let at = selectors::selector_at(&mut sh.sels, base, k);
                    if at < 0 {
                        continue;
                    }
                    if cascade::cc_member_pseudo(&mut sh.sels, &mut bounds, at,
                                                 stop) == code {
                        found = true;
                    }
                }
            }
            self.sheets[i] = sh;
            if found {
                return true;
            }
        }
        false
    }

    /// What a PSEUDO-ELEMENT declared for itself: the winning declaration's
    /// text with every `var()` gone, and the sheet a reference in it resolves
    /// against.
    ///
    /// ITS OWN AND NOT THE INHERITED ONE, which is the bound that keeps the
    /// image store from holding the same picture four times over -- the Go
    /// half's comment is the argument, and `image_of_row` is the fallback it
    /// pairs with.
    fn pseudo_own(&mut self, code: i32, el: i32,
                  prop: i32) -> Option<(String, String)> {
        let i = self.pstyle.iter().position(|(c, _)| *c == code)?;
        let mut empty = port::Cells::new();
        let own = computed::sv_find(&mut self.pstyle[i].1, &mut empty, el, prop,
                                    0, 1);
        if own < 0 {
            return None;
        }
        let which = computed::sv_at(&mut self.pstyle[i].1, own,
                                    computed::vf_sheet());
        let text = self.pseudo_text(code, el, own, 0)?;
        if text.is_empty() {
            return None;
        }
        let base = self.inner_base(which as usize);
        Some((text, base))
    }

    /// Every image ONE computed value names, fetched and filed under
    /// (element, property, index, pseudo-element).
    ///
    /// THE WALK AND NOT THE VALUE'S SOURCE, which is why it takes the text and
    /// the base rather than finding them: an element's value comes from the
    /// resolver and a pseudo-element's from its own arena, and the tokenizing,
    /// the `image-set()` step-over and the indexing are the same either way.
    fn fetch_value_images(&mut self, res: &mut resources::Resources, el: i32,
                          prop: i32, code: i32, text: &str,
                          base: &str) -> i32 {
        let mut got = 0;
        let src = text.to_string().into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &src);
        let end = port::cells_len(&mut toks);
        let mut n = 0;
        let mut i = 0;
        while i < end {
            // AN `image-set()` IS ONE IMAGE AND CHOOSES ITSELF, so
            // the walk steps OVER the whole function rather than
            // into it and the options it did not take are never
            // fetched.
            if imageset::is_at(&src, &mut toks, i) == 1 {
                let j = imageset::is_end(&mut toks, i, end);
                if let Some((r, den)) =
                    self.pick_image_set(&src, &mut toks, i, end)
                {
                    if let Some(im) = self.image_at(res, base, &r) {
                        self.css_images.insert((el, prop, n, code), im);
                        self.css_density.insert((el, prop, n, code), den);
                        got += 1;
                    }
                }
                n += 1;
                i = j;
                continue;
            }
            let t = sheet::url_here(&src, &mut toks, i, end);
            if t < 0 {
                i += 3;
                continue;
            }
            let at = sheet::ref_at(&src, &mut toks, t);
            let span = sheet::ref_span(&src, &mut toks, t);
            if span > 0 {
                let r = String::from_utf8_lossy(
                    &src[at as usize..(at + span) as usize]).to_string();
                if let Some(im) = self.image_at(res, base, &r) {
                    self.css_images.insert((el, prop, n, code), im);
                    got += 1;
                }
            }
            n += 1;
            i = t + 3;
        }
        got
    }

    /// Every non-custom property some declaration in the document gives a
    /// value that could name a URL — a `url()` outright, or a `var()` that
    /// might substitute one.
    ///
    /// A CUSTOM PROPERTY IS NOT ONE OF THEM. `--bg: url(cat.png)` is a URL
    /// nothing has referenced yet; whatever reads it through `var()` is what
    /// references it, and the resolver puts the text there.
    fn url_properties(&mut self) -> Vec<i32> {
        let mut arena = std::mem::replace(&mut self.style, port::Cells::new());
        let rows = url_rows(&mut arena);
        self.style = arena;
        self.url_props_of(rows)
    }

    /// That over a PSEUDO-ELEMENT's arena, because a pseudo-element's cascade
    /// is an arena of its own (D773) and a property no element declares may
    /// still be declared on one: `p::before { background-image: url(x) }` puts
    /// nothing in the element arena at all. D778.
    fn url_properties_in(&mut self, code: i32) -> Vec<i32> {
        let i = match self.pstyle.iter().position(|(c, _)| *c == code) {
            Some(i) => i,
            None => return Vec::new(),
        };
        let mut arena = std::mem::replace(&mut self.pstyle[i].1,
                                          port::Cells::new());
        let rows = url_rows(&mut arena);
        self.pstyle[i].1 = arena;
        self.url_props_of(rows)
    }

    /// Which of those rows' properties could name a URL, which needs the
    /// declaration's TEXT and so cannot be answered while the arena is out.
    fn url_props_of(&mut self, rows: Vec<(i32, i32, i32)>) -> Vec<i32> {
        let mut seen: Vec<i32> = Vec::new();
        for (prop, which, decl) in rows {
            if seen.contains(&prop) {
                continue;
            }
            let raw = self.decl_text(which, decl);
            if raw.is_empty() {
                continue;
            }
            if !has_var(&raw) {
                let src = raw.clone().into_bytes();
                let mut toks = port::Cells::new();
                csstokens::css_tokenize(&mut toks, &src);
                let n = port::cells_len(&mut toks);
                // AND AN `image-set()` COUNTS EVEN WITH NO `url()` IN IT,
                // because its options may be bare strings.
                if sheet::url_ref(&src, &mut toks, 0, n) < 0
                    && imageset::is_find(&src, &mut toks, 0, n) < 0
                {
                    continue;
                }
            }
            seen.push(prop);
        }
        seen
    }

    /// Puts a placeholder in front of `at` for every `@import` the sheet
    /// there names, in the order it named them. Answers how many.
    ///
    /// THE SHEET IS TAKEN OUT AND PUT BACK, because reading its rules
    /// borrows it while declaring a layer borrows the document it lives in.
    fn splice_imports(&mut self, res: &mut resources::Resources,
                      at: usize) -> usize {
        let mut s = std::mem::replace(&mut self.sheets[at], placeholder());
        let refs = import_refs(&mut s);
        let mut made: Vec<Sheet> = Vec::new();
        for (r, reference) in refs {
            // `supports()` IS STATIC, so a false one means the import is
            // never PERFORMED -- there is nothing to fetch and nothing to
            // keep. A condition that does not parse invalidates the whole
            // rule, which is the same action for a different reason.
            let src = s.src.clone();
            let sat = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                         sheet::ip_supports_at());
            if sat >= 0 {
                let send = sheet::import_part(&src, &mut s.toks, &mut s.rules,
                                              r, sheet::ip_supports_end());
                if supports_ok(&src, &mut s.toks, sat, send) != 1 {
                    continue;
                }
            }
            let mat = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                         sheet::ip_media_at());
            let mend = sheet::import_part(&src, &mut s.toks, &mut s.rules, r,
                                          sheet::ip_media_end());
            let media = token_text(&src, &mut s.toks, mat, mend);
            let base = {
                let u = s.url.clone();
                if u.is_empty() { self.base_url() } else { u }
            };
            let u = res.resolve_against(&base, &reference).map(|(u, _)| u);
            if let Some(ref u) = u {
                // A CYCLE IS IGNORED AND NOT FOLLOWED, which is CSS's own
                // rule: an `@import` naming a sheet already in the chain
                // this one was reached through is not performed.
                if s.chain.iter().any(|c| c == u) {
                    continue;
                }
            }
            let mut chain = s.chain.clone();
            if let Some(u) = u {
                chain.push(u);
            }
            let layer = import_layer(self, &mut s, r);
            let mut p = placeholder();
            p.origin = s.origin;
            p.ctx = s.ctx;
            p.tree = s.tree;
            p.href = reference;
            p.base = base;
            p.layer = layer;
            p.media = media;
            p.chain = chain;
            made.push(p);
        }
        self.sheets[at] = s;
        let n = made.len();
        for (k, p) in made.into_iter().enumerate() {
            self.sheets.insert(at + k, p);
        }
        n
    }

    /// What a relative reference resolves against: the `<base href>` the
    /// document names, or the config's — SPEC §5.3 rule 3, both halves.
    /// `nome.docurl` is what decides, because which `<base>` counts is
    /// HTML's rule and not a host's.
    fn base_url(&mut self) -> String {
        let cfg = self.cfg.base_url.clone();
        let mut out = port::Cells::new();
        let mut recs = port::Cells::new();
        let mut tmp = port::Cells::new();
        let mut inp = port::Cells::new();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
        // allocate for itself: it maps into one, normalises into a second
        // with a third for the ordering, decodes a label into a fourth and
        // re-normalises it into a fifth. The Go half says the same beside
        // the same two calls.
        let mut i1 = port::Cells::new();
        let mut i2 = port::Cells::new();
        let mut i3 = port::Cells::new();
        let mut i4 = port::Cells::new();
        let mut i5 = port::Cells::new();
        let mut cfg_rec: i32 = -1;
        if !cfg.is_empty() {
            for c in cfg.as_bytes() {
                port::cells_push(&mut inp, *c as i32);
            }
            let n = port::cells_len(&mut inp);
            cfg_rec = url::parse(&mut out, &mut recs, &mut tmp, &mut inp, 0, n, -1,
                                 &mut i1, &mut i2, &mut i3, &mut i4, &mut i5);
            if port::cells_at(&mut recs, cfg_rec + url::uf_valid()) != 1 {
                cfg_rec = -1;
            }
        }
        let r = docurl::document_base(&mut out, &mut recs, &mut tmp, &mut inp,
                                      &mut self.nodes, &mut self.attrs,
                                      &mut self.text, self.root, cfg_rec,
                                      &mut i1, &mut i2, &mut i3, &mut i4, &mut i5);
        if r < 0 || port::cells_at(&mut recs, r + url::uf_valid()) != 1 {
            return cfg;
        }
        let mut sink = port::Cells::new();
        url::serialize(&mut sink, &mut out, &mut recs, r);
        let n = port::cells_len(&mut sink);
        let mut b = Vec::with_capacity(n as usize);
        for i in 0..n {
            b.push(port::cells_at(&mut sink, i) as u8);
        }
        String::from_utf8_lossy(&b).to_string()
    }

    /// The computed value of a property on an element, as CSS text — or the
    /// property's initial value when nothing declared it.
    ///
    /// WITH `var()` GONE, which is what makes it a COMPUTED value rather than
    /// a declared one. The Go half's comment is the argument; this is the
    /// same rule written twice because the host layer is written per
    /// language, and `bb identity` is what keeps the two honest.
    /// The COMPUTED value of a property on one of an element's
    /// pseudo-elements -- what the box that pseudo-element generates renders
    /// with.
    ///
    /// WHERE `pseudo_winner` ANSWERS THE CASCADE, THIS ANSWERS THE VALUE, and
    /// the difference is one sentence of CSS: a pseudo-element INHERITS FROM
    /// ITS ORIGINATING ELEMENT. So `p { color: red }` contributes nothing to
    /// that `p`'s `::before` cascade and the `::before` box still renders in
    /// red. D776, and the Go half's comments are the argument for each of the
    /// six answers.
    pub fn pseudo_value(&mut self, e: &Engine, el: i32, pseudo: &str,
                        property: &str) -> String {
        let code = pseudo_code(pseudo);
        if code < 0 {
            return String::new();
        }
        if !self.pstyle.iter().any(|(c, _)| *c == code) {
            e.cascade_as(self, code);
        }
        let row = self.prop_row(property);
        if row == i32::MIN {
            return String::new();
        }
        match self.pseudo_resolve(code, el, row, 0) {
            Some(t) => t,
            None => {
                if custom::cp_is_custom(row) == 1 {
                    String::new()
                } else {
                    initial_text(row)
                }
            }
        }
    }

    /// That as the substitution sees it: the text, or none.
    ///
    /// SIX ANSWERS AND EACH IS A SENTENCE -- the pseudo-element's own winning
    /// declaration, `initial`, `inherit`, `unset`, `revert` rolled back inside
    /// the pseudo-element's own arena, and nothing declared at all.
    fn pseudo_resolve(&mut self, code: i32, el: i32, row: i32,
                      depth: i32) -> Option<String> {
        if depth > 32 {
            return None;
        }
        let i = match self.pstyle.iter().position(|(c, _)| *c == code) {
            Some(i) => i,
            None => return None,
        };
        let mut empty = port::Cells::new();
        let own = computed::sv_find(&mut self.pstyle[i].1, &mut empty, el, row,
                                   0, 1);
        if own < 0 {
            return self.inherited_into(el, row, depth);
        }
        let wide = computed::sv_at(&mut self.pstyle[i].1, own,
                                   computed::vf_wide());
        if wide == values::wk_initial() {
            return self.initial_into(row);
        }
        if wide == values::wk_inherit() {
            return self.outer_value(el, row, depth);
        }
        if wide == values::wk_unset() {
            return self.inherited_into(el, row, depth);
        }
        if wide == values::wk_revert() || wide == values::wk_revert_layer() {
            // ROLLED BACK IN THE PSEUDO-ELEMENT'S OWN ARENA, with the answer
            // FILTERED to rows of this element: a row belonging to an ancestor
            // is that ancestor's pseudo-element and not an origin below this
            // one.
            let mut index = port::Cells::new();
            let mut arena = std::mem::replace(&mut self.pstyle[i].1,
                                              port::Cells::new());
            let r = computed::cv_specified(&mut arena, &mut index,
                                          &mut self.cnames, &mut self.nodes,
                                          el, row);
            let at = if r >= 0 {
                computed::sv_at(&mut arena, r, computed::vf_el())
            } else {
                -1
            };
            self.pstyle[i].1 = arena;
            if r >= 0 && at == el && r != own {
                return self.pseudo_text(code, el, r, depth);
            }
            return self.inherited_into(el, row, depth);
        }
        self.pseudo_text(code, el, own, depth)
    }

    /// One row of a pseudo-element's arena as text, with every `var()`
    /// replaced.
    fn pseudo_text(&mut self, code: i32, el: i32, r: i32,
                   depth: i32) -> Option<String> {
        let i = match self.pstyle.iter().position(|(c, _)| *c == code) {
            Some(i) => i,
            None => return None,
        };
        let which = computed::sv_at(&mut self.pstyle[i].1, r,
                                    computed::vf_sheet());
        let decl = computed::sv_at(&mut self.pstyle[i].1, r,
                                   computed::vf_decl());
        let prop = computed::sv_at(&mut self.pstyle[i].1, r,
                                   computed::vf_prop());
        let raw = self.decl_text(which, decl);
        if !has_var(&raw) {
            return Some(raw);
        }
        match self.substitute_in(el, &raw, depth, code) {
            // AN INVALID SUBSTITUTION IS `unset`, which for a pseudo-element is
            // the hand-over and not the initial value.
            None => self.inherited_into(el, prop, depth),
            Some(out) => {
                if custom::cp_is_custom(prop) != 1
                    && check_text(prop, &out) == values::vr_invalid()
                {
                    return self.inherited_into(el, prop, depth);
                }
                Some(out)
            }
        }
    }

    /// The hand-over: the ELEMENT's computed value where the property inherits,
    /// and the initial value where it does not.
    fn inherited_into(&mut self, el: i32, prop: i32,
                      depth: i32) -> Option<String> {
        if custom::cp_is_custom(prop) == 1 || propname::inherits(prop) == 1 {
            return self.outer_value(el, prop, depth);
        }
        self.initial_into(prop)
    }

    /// The originating element's own computed value, which is what a
    /// pseudo-element inherits.
    fn outer_value(&mut self, el: i32, prop: i32,
                   depth: i32) -> Option<String> {
        let v = self.resolved(el, prop, depth);
        if v.initial {
            return self.initial_into(prop);
        }
        Some(v.text)
    }

    /// A property's initial value, and the guaranteed-invalid one for a custom
    /// property nothing registered.
    fn initial_into(&mut self, prop: i32) -> Option<String> {
        if custom::cp_is_custom(prop) == 1 {
            return self.registered_initial(prop);
        }
        Some(initial_text(prop))
    }

    /// The `disp` arena the box tree takes: `dp-size` cells per NODE, holding
    /// the outer and inner display type, the list-item flag, and which kind of
    /// unusual element it is.
    ///
    /// WHO FILLS `disp` OUTSIDE A GATE (D777), and the Go half's comment is the
    /// argument: it had been written three times -- in each driver arm and in
    /// `bb boxtree`'s harness -- because a computed value is TEXT until
    /// something parses it and kin cannot hold a collection of stylesheets.
    ///
    /// ONE ROW PER NODE AND NOT PER ELEMENT, because the content pass makes
    /// nodes and an image node's row is what says it is replaced.
    pub fn display(&mut self, e: &Engine) -> port::Cells {
        if let Some(p) = &self.disp {
            return p.clone();
        }
        self.generated(e);
        let mut disp = port::Cells::new();
        let nodes = port::cells_len(&mut self.nodes) / dom::node_stride();
        for _ in 0..nodes {
            port::cells_push(&mut disp, display::ot_block());
            port::cells_push(&mut disp, display::it_flow());
            port::cells_push(&mut disp, 0);
            port::cells_push(&mut disp, tags::un_none());
            // AND `list-style-position`, whose INITIAL VALUE is `outside` -- so a
            // node the walk below never reaches reads the right answer.
            port::cells_push(&mut disp, display::lp_outside());
            // AND `dp_skips`, 0: `content-visibility`'s initial skips nothing.
            port::cells_push(&mut disp, 0);
            // AND `dp_caption_side`, `top`, the initial value (D875).
            port::cells_push(&mut disp, display::cp_top());
        }
        let els = self.elements();
        for el in els {
            let v = self.value(el, "display");
            if v.is_empty() {
                continue;
            }
            let vb = v.into_bytes();
            let mut toks = port::Cells::new();
            csstokens::css_tokenize(&mut toks, &vb);
            let n = port::cells_len(&mut toks);
            let mut out = port::Cells::new();
            if display::dp_parse(&mut out, &vb, &mut toks, 0, n) != 1 {
                continue;
            }
            for f in 0..display::dp_size() {
                let c = port::cells_at(&mut out, f);
                port::cells_set(&mut disp, el * display::dp_size() + f, c);
            }
            // WHICH KIND OF UNUSUAL ELEMENT, and WHAT IT REPRESENTS -- the
            // bound the Go half used to state here is lifted, and the reason it
            // was a bound is worth keeping: a box tree that asked the resolve
            // phase would depend on whether a fetch SUCCEEDED. It does now, and
            // that is what HTML §15.4 says: four of its eight conditions are
            // questions about a resource. What kept the old corpus is that a
            // host which resolved nothing still says `rp-unsaid` and an `<img>`
            // with no src is still an empty replaced box -- §15.4.2's fourth
            // branch, not its third.
            let name = self.tag_name(el);
            let nb = name.as_bytes();
            let mut nt = port::Cells::new();
            for ch in nb {
                port::cells_push(&mut nt, *ch as i32);
            }
            let un = tags::unusual_of(&mut nt, 0, nb.len() as i32);
            let cn = tags::unusual_cond(&mut nt, 0, nb.len() as i32);
            let rep = self.represents(el, cn);
            let u = tags::un_effective(un, cn, rep);
            port::cells_set(&mut disp,
                            el * display::dp_size() + display::dp_replaced(), u);
            // §15.4.1'S ONE PROSE OVERRIDE, which no stylesheet can express:
            // `the user agent is expected to force its display property to
            // compute to none, IRRESPECTIVE OF CSS RULES`. So it is written
            // AFTER the cascade's answer was copied in, because overriding it is
            // the whole point -- and it is the only place this arena contradicts
            // a computed value.
            if tags::un_forces_none(cn, rep) == 1 {
                port::cells_set(&mut disp,
                                el * display::dp_size() + display::dp_outer(),
                                display::ot_none());
            }
            // WHERE THIS ELEMENT'S MARKER SITS, which css-lists-3 §3.5 makes a
            // question about `list-style-position` and which NOTHING READ UNTIL
            // NOW. HTML's quirks-mode sheet says `li { list-style-position:
            // inside }` and that sheet has worked since D519, so a quirks-mode
            // list item has computed `inside` all along and got an outside
            // marker anyway.
            //
            // A SPELLING HERE AND A CODE IN kin, which is D518's division and
            // `wm_code`'s: the host knows the keyword, the core knows the number.
            let lp = if self.value(el, "list-style-position").trim() == "inside" {
                display::lp_inside()
            } else {
                display::lp_outside()
            };
            port::cells_set(&mut disp,
                            el * display::dp_size() + display::dp_position(), lp);
            // AND WHETHER IT SKIPS ITS CONTENTS (D858): `content-visibility:
            // hidden`. `auto` does not (SPEC §2.2).
            if self.value(el, "content-visibility").trim() == "hidden" {
                port::cells_set(&mut disp,
                                el * display::dp_size() + display::dp_skips(), 1);
            }
            // AND WHICH END OF ITS TABLE A CAPTION GOES AT (D875).
            if self.value(el, "caption-side").trim() == "bottom" {
                port::cells_set(&mut disp,
                                el * display::dp_size() + display::dp_caption_side(),
                                display::cp_bottom());
            }
            // AND A FLOAT INSIDE INLINE CONTENT IS AN ATOMIC (P3.13 inline
            // floats S3): CSS 2.1 §9.7 blockifies a float, and the box tree
            // keeps it OUTER-INLINE where it is -- its placeholder in the
            // text is its anchor, and §9.2.1's all-block-or-all-inline
            // invariant is kept -- so only the INNER half is blockified,
            // `flow` to `flow-root`, the inline-block shape `pa_atomic_box`
            // already treats as one box.
            if port::cells_at(&disp, el * display::dp_size()) == display::ot_inline()
                && port::cells_at(&disp, el * display::dp_size() + 1) == display::it_flow()
                && self.floats(el)
            {
                port::cells_set(&mut disp, el * display::dp_size() + 1,
                                display::it_flow_root());
            }
        }
        // AND AN IMAGE NODE THE CONTENT PASS MADE IS AN ATOMIC INLINE, which is
        // D738's law.
        for node in self.pimg.clone() {
            port::cells_set(&mut disp, node * display::dp_size(),
                            display::ot_inline());
            port::cells_set(&mut disp, node * display::dp_size() + 1,
                            display::it_flow_root());
            let u = tags::un_effective(tags::un_replaced(),
                                       tags::cn_resource(),
                                       tags::rp_resource());
            port::cells_set(&mut disp,
                            node * display::dp_size() + display::dp_replaced(),
                            u);
        }
        self.disp = Some(disp.clone());
        disp
    }

    /// The `pgen` arena the box tree takes: what the cascade decided is in each
    /// element's `::before` and `::after`, and the text nodes that content is
    /// in.
    ///
    /// THE DRIVER'S HALF OF `who fills pgen outside a gate` (D775), and the Go
    /// half's comment is the argument for every rule in it: nothing declared is
    /// no box and so is `normal`, two string items are ONE box's text, an
    /// escape is decoded because CSS Syntax decodes one when it tokenises, the
    /// alt text after the solidus is not the content, the display is the
    /// pseudo-element's own with `inline` where nothing said, and an item this
    /// build cannot resolve contributes nothing and stops nothing.
    ///
    /// IT ANSWERS A COPY, where Go answers a pointer -- which is the borrow
    /// checker and not a difference in shape: a caller needs the arena AND the
    /// document's nodes at once, and the arena is a `Vec<i32>`.
    /// Builds the box tree and answers its ROOT box, or -1 for a document that
    /// makes none.
    ///
    /// FIRST CALLER OUTSIDE A GATE. `bt-build` has been right since D235 and its
    /// only callers were `bb boxtree` and `bb driver` -- which D824 measured, and
    /// is why the projection loop had nowhere to start.
    ///
    /// AND THE CACHE IS A COST GUARD AND NOT A CORRECTNESS ONE: rebuilding gives
    /// the same tree, because `bt_build` is a deterministic function of inputs
    /// that do not move between two calls. The correctness half is the
    /// INVALIDATION, in `resolve`.
    pub fn box_tree(&mut self, e: &Engine) -> i32 {
        if let Some((_, _, root)) = &self.boxes {
            return *root;
        }
        let mut disp = self.display(e);
        let mut pgen = self.generated(e);
        let mut boxes = port::Cells::new();
        let mut kids = port::Cells::new();
        let doc_el = self.document_element();
        let root = boxtree::bt_build(&mut boxes, &mut kids,
                                     &mut port::Cells::new(),
                                     &mut port::Cells::new(),
                                     &mut port::Cells::new(),
                                     &mut self.nodes, &mut self.slot_of,
                                     &mut self.text, &mut disp, &mut pgen,
                                     doc_el);
        // A MULTI-COLUMN CONTAINER HOLDS NO LINES OF ITS OWN (D1016): text
        // directly in one is moved into an anonymous block child, which the
        // column walk breaks across the columns like any paragraph child.
        let mut probe = port::Cells::new();
        blocklayout::bm_push(&mut probe, 0, 0, 0, 0, 0, 0, 0, 0, sizing::sz_auto(),
                             sizing::sz_auto());
        let nb = boxtree::bx_count(&mut boxes);
        for b in 0..nb {
            let el = boxtree::bx_at(&mut boxes, b, boxtree::bf_el());
            if el < 0 {
                continue;
            }
            let inner = boxtree::bx_at(&mut boxes, b, boxtree::bf_inner());
            let outer = boxtree::bx_at(&mut boxes, b, boxtree::bf_outer());
            if self.multicol_cells(el, inner, outer, 0, &mut probe) {
                boxtree::bt_wrap_inline(&mut boxes, &mut kids, b);
            }
        }
        self.boxes = Some((boxes, kids, root));
        root
    }

    /// Fills the two arenas `rd_run` reads -- `nome.adjoin`'s facts and
    /// `nome.blocklayout`'s box model -- one row per box in box order. Answers how
    /// many rows it wrote.
    ///
    /// THE SECOND OF THE PROJECTION DRIVER'S THREE PREREQUISITES (D824). The laws
    /// in `roundtest` fill these by hand with `af-push` and `bm-push`; this reads
    /// them out of the cascade, which is what the roadmap has called `who fills it`
    /// since D688.
    ///
    /// AND THE LOGICAL-TO-PHYSICAL MAPPING IS ASKED, NOT COPIED: `bm_push` takes
    /// BLOCK and INLINE values and the cascade answers PHYSICAL ones, so
    /// `wm_physical` is asked which side a logical term names in this box's mode.
    /// A host that wrote §6.4's table out would be a fifth copy of a table kin
    /// owns, which is what D593 removed from `bb logical`.
    /// `nome.exclusion`'s `shapes` arena (D1032); see the Go host's
    /// `floatShapes`.
    pub fn float_shapes(&mut self, e: &Engine, model: &mut port::Cells) -> port::Cells {
        let mut out = port::Cells::new();
        let n = self.box_count(e);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            if el < 0 || blocklayout::bm_at(model, b, blocklayout::bm_float()) == 0 {
                continue;
            }
            let v = self.value(el, "shape-outside").trim().to_string();
            if v.is_empty() || v == "none" {
                continue;
            }
            let mv = self.value(el, "shape-margin").trim().to_string();
            let margin = if mv.contains('%') {
                self.length_split(el, "shape-margin", &mv).map(|(_, add)| add).unwrap_or(0)
            } else {
                self.length_in(el, "shape-margin", &mv)
            };
            let src = v.as_bytes().to_vec();
            let mut toks = port::Cells::new();
            csstokens::css_tokenize(&mut toks, &src);
            let at = self.writer_of(el, "shape-outside");
            let em = self.font_size_of(at);
            let mut ctx = port::Cells::new();
            cssvalues::ctx_fill(&mut ctx, em, self.cfg.root_font_size, 0, 0, 0, 0,
                                self.cfg.viewport_width, self.cfg.viewport_height, 0);
            exclusion::ex_parse_outside(&mut out, &mut port::Cells::new(),
                                        &mut port::Cells::new(), &mut port::Cells::new(),
                                        &mut ctx, &src, &mut toks, b, margin);
        }
        out
    }

    pub fn layout_facts(&mut self, e: &Engine, facts: &mut port::Cells,
                        model: &mut port::Cells) -> i32 {
        self.box_tree(e);
        let n = self.box_count(e);
        let root_box = self.boxes.as_ref().map(|(_, _, r)| *r).unwrap_or(-1);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            let root = if b == root_box { 1 } else { 0 };
            if el < 0 {
                // AN ANONYMOUS BOX HAS NO ELEMENT and so no declarations: zero
                // edges and an AUTO block size, which is the right answer rather
                // than a placeholder -- its size is entirely its contents'.
                blocklayout::bm_push(model, 0, 0, 0, 0, 0, 0, 0, 0,
                                     sizing::sz_auto(), sizing::sz_auto());
                adjoin::af_push(facts, 1, 1, 0, 0, 0, 1, 0, 1, 0, 0, root, 0);
                continue;
            }
            let mode = *self.wm_of.get(&el).unwrap_or(&0);
            let dir = *self.dir_of.get(&el).unwrap_or(&0);
            let used = wm::wm_used_dir(mode, dir, wm::wm_mixed());
            let mbs = self.edge_lu(el, "margin", wm::lg_block_start(), mode, used);
            let mbe = self.edge_lu(el, "margin", wm::lg_block_end(), mode, used);
            let mis = self.edge_lu(el, "margin", wm::lg_inline_start(), mode, used);
            let mie = self.edge_lu(el, "margin", wm::lg_inline_end(), mode, used);
            // AN EDGE IS BORDER PLUS PADDING, which is what `bm_push` means by
            // one: block layout never tells the two apart, only painting does.
            let ebs = self.edge_lu(el, "border", wm::lg_block_start(), mode, used)
                + self.edge_lu(el, "padding", wm::lg_block_start(), mode, used);
            let ebe = self.edge_lu(el, "border", wm::lg_block_end(), mode, used)
                + self.edge_lu(el, "padding", wm::lg_block_end(), mode, used);
            let eis = self.edge_lu(el, "border", wm::lg_inline_start(), mode, used)
                + self.edge_lu(el, "padding", wm::lg_inline_start(), mode, used);
            let eie = self.edge_lu(el, "border", wm::lg_inline_end(), mode, used)
                + self.edge_lu(el, "padding", wm::lg_inline_end(), mode, used);
            // AND THE TWO SIZES GO THROUGH `nome.geom`, §6.4's other half.
            let wv = self.size_lu(el, "width");
            let hv = self.size_lu(el, "height");
            // AND A REPLACED ELEMENT BY §10.3.2 AND §10.6.2 (D926).
            let (wv, hv) = self.replaced_size(el, wv, hv);
            let bsize = geom::gm_block_size(wv, hv, mode);
            let isize = geom::gm_inline_size(wv, hv, mode);
            // AND HOW MUCH OF EACH EDGE WAS BORDER (D942).
            let bbs = self.edge_lu(el, "border", wm::lg_block_start(), mode, used);
            let bbe = self.edge_lu(el, "border", wm::lg_block_end(), mode, used);
            let bis = self.edge_lu(el, "border", wm::lg_inline_start(), mode, used);
            let bie = self.edge_lu(el, "border", wm::lg_inline_end(), mode, used);
            let row = blocklayout::bm_push_bordered(model, mbs, mbe, mis, mie, ebs, ebe,
                                                    eis, eie, bsize, isize, bbs, bbe,
                                                    bis, bie);
            // AND A PERCENTAGE INLINE SIZE (D877), resolved in layout.
            let pct_prop = if wm::wm_vertical(mode) == 1 { "height" } else { "width" };
            let pvs = self.value(el, pct_prop).trim().to_string();
            let pv = pvs.clone().into_bytes();
            let p = sizing::sz_pct_of(&pv);
            if p != sizing::sz_auto() {
                blocklayout::bm_set_pct(model, row, p);
            } else if pvs.contains('%') {
                // AND A `calc()` WITH A PERCENTAGE IN IT (D906).
                if let Some((pct, add)) = self.length_split(el, pct_prop, &pvs) {
                    blocklayout::bm_set_pct(model, row, pct);
                    blocklayout::bm_set_pct_add(model, row, add);
                }
            }
            // AND PERCENTAGE MARGINS AND PADDINGS (D881).
            let terms = [wm::lg_block_start(), wm::lg_block_end(),
                         wm::lg_inline_start(), wm::lg_inline_end()];
            for (k, term) in terms.iter().enumerate() {
                let side = match wm::wm_physical(*term, mode, used) {
                    s if s == wm::px_top() => "top",
                    s if s == wm::px_right() => "right",
                    s if s == wm::px_bottom() => "bottom",
                    _ => "left",
                };
                for (base, which) in [(0, "margin"), (4, "padding")] {
                    // AND A `calc()` WITH ONE IN IT (D907).
                    let prop = format!("{}-{}", which, side);
                    if let Some((p, _)) = self.pct_or_split(el, &prop) {
                        blocklayout::bm_set_edge_pct(model, row, k as i32 + base, p);
                    }
                }
            }
            // AND §10.4's CLAMPS (D882), which no host passed even as lengths.
            let (min_prop, max_prop) = if wm::wm_vertical(mode) == 1 {
                ("min-height", "max-height")
            } else {
                ("min-width", "max-width")
            };
            let (mut lo, mut hi) = (0, sizing::sz_no_max());
            let minv = self.value(el, min_prop).trim().to_string();
            if let Some((pmin, add)) = self.pct_or_split(el, min_prop) {
                blocklayout::bm_set_bound_pct(model, row, 0, pmin);
                lo = add;
            } else if !minv.is_empty() && minv != "auto" {
                lo = self.length_in(el, min_prop, &minv);
            }
            let maxv = self.value(el, max_prop).trim().to_string();
            if let Some((pmax, add)) = self.pct_or_split(el, max_prop) {
                blocklayout::bm_set_bound_pct(model, row, 1, pmax);
                // A BARE PERCENTAGE KEEPS `none` UNTIL IT IS RESOLVED (D907).
                if add != 0 {
                    hi = add;
                }
            } else if !maxv.is_empty() && maxv != "none" {
                hi = self.length_in(el, max_prop, &maxv);
            }
            blocklayout::bm_set_bounds(model, row, lo, hi);
            // AND A PERCENTAGE BLOCK SIZE (D883).
            let block_prop = if wm::wm_vertical(mode) == 1 { "width" } else { "height" };
            // AND A `calc()` WITH ONE IN IT (D908).
            if let Some((pb, add)) = self.pct_or_split(el, block_prop) {
                blocklayout::bm_set_block_pct(model, row, pb);
                blocklayout::bm_set_block_pct_add(model, row, add);
            }
            // AND §10.7's BLOCK-AXIS CLAMPS (D884).
            let bminv = self.value(el, &format!("min-{}", block_prop)).trim().to_string();
            let bmaxv = self.value(el, &format!("max-{}", block_prop)).trim().to_string();
            let (mut blo, mut bhi) = (0, sizing::sz_no_max());
            if let Some((pbmin, add)) = self.pct_or_split(el, &format!("min-{}", block_prop)) {
                blocklayout::bm_set_block_bound_pct(model, row, 0, pbmin);
                blo = add;
            } else if !bminv.is_empty() && bminv != "auto" {
                blo = self.length_in(el, &format!("min-{}", block_prop), &bminv);
            }
            if let Some((pbmax, add)) = self.pct_or_split(el, &format!("max-{}", block_prop)) {
                blocklayout::bm_set_block_bound_pct(model, row, 1, pbmax);
                if add != 0 {
                    bhi = add;
                }
            } else if !bmaxv.is_empty() && bmaxv != "none" {
                bhi = self.length_in(el, &format!("max-{}", block_prop), &bmaxv);
            }
            blocklayout::bm_set_block_bounds(model, row, blo, bhi);
            // AND THE FLEX CELLS (D946); the Go host's comment has the rest.
            self.flex_cells(el, row, model);
            // AND THE MULTICOL CELLS (D1005, P4.8 S3); the Go host's comment
            // has the rest.
            let inner = self.box_at(e, b, boxtree::bf_inner());
            let outer = self.box_at(e, b, boxtree::bf_outer());
            let multicol = self.multicol_cells(el, inner, outer, row, model);
            // AND ITS GRID LINES (D951); the Go host's comment has the rest.
            let cs = self.grid_line(el, "grid-column-start");
            let ce = self.grid_line(el, "grid-column-end");
            let rs = self.grid_line(el, "grid-row-start");
            let re = self.grid_line(el, "grid-row-end");
            blocklayout::bm_set_grid_lines(model, row, cs, ce, rs, re);
            // AND `justify-self` (D963); the Go host's comment has the rest.
            let mut js = self.value(el, "justify-self").trim().to_string();
            if js.is_empty() || js == "auto" {
                js = String::new();
                let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
                if p >= 0 && dom::node_at(&mut self.nodes, p, dom::nf_kind()) == dom::nk_element() {
                    js = self.value(p, "justify-items").trim().to_string();
                }
            }
            let ja = match js.as_str() {
                "start" | "flex-start" | "self-start" | "left" => flexcross::ca_flex_start(),
                "end" | "flex-end" | "self-end" | "right" => flexcross::ca_flex_end(),
                "center" => flexcross::ca_center(),
                _ => flexcross::ca_stretch(),
            };
            blocklayout::bm_set_justify_self(model, row, ja);
            // AND `grid-auto-flow` (D969); the Go host's comment has the rest.
            let mut gflow = 0;
            for w in self.value(el, "grid-auto-flow").split_whitespace() {
                match w {
                    "dense" => gflow |= 1,
                    "column" => gflow |= 2,
                    _ => {}
                }
            }
            blocklayout::bm_set_grid_flow(model, row, gflow);
            // AND `box-sizing` (D885).
            if self.value(el, "box-sizing").trim() == "border-box" {
                blocklayout::bm_set_border_box(model, row);
            }
            let block = if self.box_at(e, b, boxtree::bf_outer())
                == display::ot_block() { 1 } else { 0 };
            // `height-auto` IS ABOUT THE BLOCK SIZE and not about `height`: in a
            // vertical mode the property that decides it is `width`.
            let height_auto = if bsize == sizing::sz_auto() { 1 } else { 0 };
            let height_zero = if bsize == 0 { 1 } else { 0 };
            let pos = self.value(el, "position").trim().to_string();
            let mut flow = if pos == "absolute" || pos == "fixed" { 0 } else { 1 };
            // AND `af-top-edge` AGREES WITH `bm-edges-block-start` BY
            // CONSTRUCTION, which `nome.blocklayout`'s own comment asks for:
            // keeping the two consistent is the host's job, and a host that let
            // them disagree would get a box whose margins collapse by one rule
            // and whose size is computed by another.
            let top_edge = if ebs > 0 { 1 } else { 0 };
            let bottom_edge = if ebe > 0 { 1 } else { 0 };
            // AND WHETHER IT ESTABLISHES A BLOCK FORMATTING CONTEXT (D858),
            // which no host set until then: §9.4.1's list, in `aj_new_bfc`.
            let plain = if self.box_at(e, b, boxtree::bf_inner())
                == display::it_flow() { 1 } else { 0 };
            let fl = self.value(el, "float").trim().to_string();
            let floated = if fl != "" && fl != "none" { 1 } else { 0 };
            // AND WHICH SIDE IT FLOATS TO (D976, P3.13 S1); the Go host's
            // comment has the rest. Not for a flex item, a grid item or an
            // out-of-flow box, on which `float` has no effect.
            let mut fside = 0;
            if pos != "absolute" && pos != "fixed" {
                let mut parent_flex_or_grid = false;
                let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
                if p >= 0 && dom::node_at(&mut self.nodes, p, dom::nf_kind()) == dom::nk_element() {
                    match self.value(p, "display").trim() {
                        "flex" | "inline-flex" | "grid" | "inline-grid" => parent_flex_or_grid = true,
                        _ => {}
                    }
                }
                if !parent_flex_or_grid {
                    // A FLOAT'S SIDE IS PHYSICAL (CSS 2.1 §9.5.1 / css-writing-modes-4
                    // §7.5: the keywords always refer to the left/right side of the
                    // line, relative to the writing mode of the CONTAINING BLOCK, once
                    // `inline-start`/`inline-end` have already computed to the keyword
                    // by the box's OWN direction, D751). `bl-flush`'s mirror (D1007)
                    // undoes `bm-float`'s start/end by the CONTAINER's `af-dir`, so the
                    // side must be chosen by the containing block's used direction too
                    // -- a float whose own `direction` differs from its container's got
                    // the wrong physical side before this, mapped by its own.
                    let cb_used = if p >= 0 {
                        wm::wm_used_dir(*self.wm_of.get(&p).unwrap_or(&0),
                                        *self.dir_of.get(&p).unwrap_or(&0), wm::wm_mixed())
                    } else {
                        used
                    };
                    match fl.as_str() {
                        "left" => fside = if cb_used == wm::wm_rtl() { 2 } else { 1 },
                        "right" => fside = if cb_used == wm::wm_rtl() { 1 } else { 2 },
                        _ => {}
                    }
                }
            }
            blocklayout::bm_set_float(model, row, fside);
            // AND A FLOAT LEAVES THE FLOW (P3.13 S4), which is the switch S1-S3
            // waited behind: `bl-layout` places a child as a float only when
            // `af-flow` is 0 AND `bm-float` is not. A float inside inline content
            // too (P3.13 inline floats S3): `display` made it an outer-inline
            // atomic, `pa_gather` keeps its placeholder, `text_pass` writes its
            // anchor and the paragraph's own `bl-inline-floats` places it.
            if fside != 0 {
                flow = 0;
            }
            let mut scrolls = 0;
            for axis in ["overflow-x", "overflow-y"] {
                let o = self.value(el, axis).trim().to_string();
                if o != "" && o != "visible" && o != "clip" {
                    scrolls = 1;
                }
            }
            let mut bfc = adjoin::aj_new_bfc(plain, floated, scrolls, 1 - flow);
            // AND A MULTICOL CONTAINER ESTABLISHES ONE (css-multicol-1 §2); the
            // Go host's comment has the rest.
            if multicol {
                bfc = 1;
            }
            // AND `clear` (P3.13 S4), which no host set: `af-clear` was always
            // nought, which nobody could see while no float left the flow. Start
            // and end by the used direction, as `float` is above.
            let mut clear = 0;
            let clr = self.value(el, "clear").trim().to_string();
            match clr.as_str() {
                "left" => {
                    clear = 1;
                    if used == wm::wm_rtl() { clear = 2; }
                }
                "right" => {
                    clear = 2;
                    if used == wm::wm_rtl() { clear = 1; }
                }
                "inline-start" => clear = 1,
                "inline-end" => clear = 2,
                "both" => clear = 3,
                _ => {}
            }
            let frow = adjoin::af_push(facts, flow, block, bfc, top_edge, bottom_edge,
                                       height_auto, height_zero, 1, 0, 0, root, clear);
            // AND THE BOX'S OWN `direction` (P3.16 RTL), which `rd-statics`
            // reads off a box's PARENT when it fills `rd-fx-dir` -- the
            // static-position containing block's own, not the page's.
            adjoin::af_set(facts, frow, adjoin::af_dir(), dir);
        }
        n
    }

    /// SPEC §2.2's TEXT stage: every inline formatting context broken into lines,
    /// written where `rd_run` reads them. Answers how many paragraphs it measured.
    ///
    /// THE FIFTH OF THE FIVE STAGES, and the one that is not kin's: shaping needs a
    /// font and the pass is a loop over paragraphs, which a kin module cannot hold
    /// (D208, D682) -- the same reason the loop above it is the host's.
    ///
    /// IT IS A PASS OF ITS OWN AND NOT PART OF `layout_facts`: `pa_context` asks the
    /// FACTS arena whether a box establishes an inline formatting context, so the
    /// facts have to be complete before this can run.
    ///
    /// THE OUTPUT IS TWO ARENAS, which `nome.blocklayout` already reads: `lines` is
    /// two cells per box -- how many line boxes, and where its heights begin -- and
    /// `heights` holds one height per line. `bl_line_height_at` answers NOUGHT past
    /// the end, so a paragraph nobody measured behaves as a paragraph of no height.
    /// An inline-block laid out once everything inside it has its lines, and
    /// its margin box and baseline written into its metrics row (D944); the Go
    /// host's `inlineBlockMetrics` has the rest.
    fn inline_block_metrics(&mut self, b: i32, facts: &mut port::Cells,
                            model: &mut port::Cells, lines: &mut port::Cells,
                            heights: &mut port::Cells, intr: &mut port::Cells,
                            lmetrics: &mut port::Cells, last_base: &mut port::Cells) {
        let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
        if round::rd_is_inline_block(&mut boxes, model, b) != 1 {
            self.boxes = Some((boxes, kids, root));
            return;
        }
        // AND NOT A FLOAT (P3.13 inline floats S3): it is laid out by its
        // paragraph's `bl-inline-floats`, beside the line and not on it, so
        // its height is no line's business and its row keeps its font's.
        if para::pa_float_box(facts, model, b) == 1 {
            self.boxes = Some((boxes, kids, root));
            return;
        }
        let el = boxtree::bx_at(&mut boxes, b, boxtree::bf_el());
        let (mut mode, mut dir) = (wm::wm_horizontal_tb(), wm::wm_ltr());
        if el >= 0 {
            mode = *self.wm_of.get(&el).unwrap_or(&0);
            dir = *self.dir_of.get(&el).unwrap_or(&0);
        }
        let mut frags = port::Cells::new();
        let mut links = port::Cells::new();
        let f = round::rd_ib_layout(&mut frags, &mut links, &mut port::Cells::new(),
                                    &mut port::Cells::new(), &mut port::Cells::new(),
                                    &mut port::Cells::new(), &mut port::Cells::new(),
                                    &mut boxes, &mut kids, facts, model,
                                    &mut port::Cells::new(), &mut port::Cells::new(),
                                    lines, intr, heights, b, mode, dir);
        self.boxes = Some((boxes, kids, root));
        if f < 0 {
            return;
        }
        let mt = blocklayout::bm_at(model, b, blocklayout::bm_margin_block_start());
        let mb = blocklayout::bm_at(model, b, blocklayout::bm_margin_block_end());
        let hgt = fragment::fr_at(&mut frags, f, fragment::ff_block_size()) + mt + mb;
        let mut base = round::rd_last_baseline(&mut frags, &mut links, model, last_base, f);
        let mut has = 1;
        if base < 0 {
            base = 0;
            has = 0;
        } else {
            base += mt;
        }
        let mut visible = 1;
        if el >= 0 {
            for axis in ["overflow-x", "overflow-y"] {
                let o = self.value(el, axis).trim().to_string();
                if !o.is_empty() && o != "visible" {
                    visible = 0;
                }
            }
        }
        let at = b * linebox::lb_stride();
        port::cells_set(lmetrics, at, linebox::lb_atomic_ascent(hgt, base, has, visible));
        port::cells_set(lmetrics, at + 1, linebox::lb_atomic_descent(hgt, base, has, visible));
        port::cells_set(lmetrics, at + 2, hgt);
    }

    pub fn text_pass(&mut self, e: &Engine, facts: &mut port::Cells,
                     model: &mut port::Cells, lines: &mut port::Cells,
                     heights: &mut port::Cells, texts: &mut port::Cells,
                     runs: &mut port::Cells, uni: &mut port::Cells,
                     atomics: &mut port::Cells, intr: &mut port::Cells,
                     inline: i32, dir: i32) -> i32 {
        self.box_tree(e);
        let n = self.box_count(e);
        self.link_rows = port::Cells::new();
        // THE PREVIOUS ROUND'S FLOAT BANDS (P3.13 S4), cloned out rather than
        // taken: `rd_para_flts` needs `&mut` to it while the rest of this
        // function also borrows `self`.
        let mut tbands = self.bands.clone();
        // AND EVERY BOX'S INTRINSIC SIZES (D938); the Go host's comment has the rest.
        port::cells_drop(intr, 0);
        for _ in 0..n {
            port::cells_push(intr, 0);
            port::cells_push(intr, 0);
        }
        // EVERY BOX'S USED CONTENT WIDTH (D865), which a paragraph breaks to:
        // the box model holds the COMPUTED width, `auto` for most paragraphs.
        let mut widths = port::Cells::new();
        for _ in 0..n {
            port::cells_push(&mut widths, 0);
        }
        {
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            if root >= 0 {
                blocklayout::bl_content_inline(model, &mut boxes, &mut kids, root,
                                               inline, dir, &mut widths);
            }
            self.boxes = Some((boxes, kids, root));
        }
        // THE TEXT INDEX IS FILLED FOR EVERY BOX BEFORE THE LOOP, which is forced
        // by which box a row belongs to: a paragraph's row is filed under its TEXT
        // box, and a text box comes AFTER its paragraph in box order.
        for _ in 0..n {
            port::cells_push(texts, -1);
            port::cells_push(texts, 0);
            port::cells_push(texts, -1);
            port::cells_push(texts, 0);
            port::cells_push(texts, dlbuild::bg_none());
            port::cells_push(texts, 0);
            port::cells_push(texts, -1);
            // AND NO DECORATION STROKES (D904).
            port::cells_push(texts, -1);
            port::cells_push(texts, 0);
            port::cells_push(texts, 0);
        }
        // THE LINE-BOX METRICS, one `nome.linebox` row per box (D896); the Go
        // host's `lineMetrics` has the rest.
        let mut fset = self.face_set();
        let mut lmetrics = self.line_metrics(e, n, &mut fset, model);
        let mut lbs = port::Cells::new();
        let mut measured = 0;
        // THE ARENA IS WIDENED FOR EVERY BOX FIRST, and FROM THE LAST BOX TO THE
        // FIRST (D944); the Go host's comments have the rest.
        let mut last_base = port::Cells::new();
        for _ in 0..n {
            port::cells_push(lines, 0);
            port::cells_push(lines, 0);
            port::cells_push(&mut last_base, -1);
        }
        // A BOX WITH NO ELEMENT IS ANONYMOUS (CSS 2.1 §9.2.1.1): the nearest
        // ancestor box's element is what every inherited property below is
        // asked of instead; see the Go host's `TextPass`.
        let parent = self.box_parents(e);
        // AND EVERY INLINE'S `unicode-bidi` AND `direction` (bidi S4), two
        // cells a box, with every box's parent; see the Go host's `TextPass`.
        let mut bparents = port::Cells::new();
        let mut ubidi = port::Cells::new();
        {
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            para::pa_metric_parents(&mut boxes, &mut kids, &mut self.nodes,
                                    &mut bparents);
            self.boxes = Some((boxes, kids, root));
        }
        for ub in 0..n {
            let (mut kind, mut rtl) = (para::pa_ub_normal(), 0);
            let uel = self.box_at(e, ub, boxtree::bf_el());
            if uel >= 0 && self.box_at(e, ub, boxtree::bf_outer()) == display::ot_inline()
                && dom::node_at(&mut self.nodes, uel, dom::nf_kind()) == dom::nk_element() {
                match self.value(uel, "unicode-bidi").trim() {
                    "embed" => kind = para::pa_ub_embed(),
                    "isolate" => kind = para::pa_ub_isolate(),
                    "bidi-override" => kind = para::pa_ub_bidi_override(),
                    "isolate-override" => kind = para::pa_ub_isolate_override(),
                    "plaintext" => kind = para::pa_ub_plaintext(),
                    _ => {}
                }
                if self.value(uel, "direction").trim() == "rtl" {
                    rtl = 1;
                }
            }
            port::cells_push(&mut ubidi, kind);
            port::cells_push(&mut ubidi, rtl);
        }
        for b in (-1..n).rev() {
            if b + 1 < n {
                self.inline_block_metrics(b + 1, facts, model, lines, heights, intr,
                                          &mut lmetrics, &mut last_base);
            }
            if b < 0 {
                break;
            }
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            let is_para = para::pa_context(&mut boxes, &mut kids, facts, b);
            self.boxes = Some((boxes, kids, root));
            if is_para != 1 {
                continue;
            }
            // AND IT NEEDS A FONT: nome has no system font source -- `local()` is a
            // stated gap (P2.23) -- so the only font a document has is one it
            // resolved. A paragraph with no font gets no lines.
            if self.face_count() == 0 {
                continue;
            }
            let mut el = self.box_at(e, b, boxtree::bf_el());
            if el < 0 {
                // THE BOX ITSELF HAS NO STYLE TO ASK, BUT IT STILL HAS TEXT
                // (found in D1005): every read below is an INHERITED
                // property, so the enclosing box's element is the right one
                // to ask; a NON-inherited one (background, padding, border)
                // is never reached through `el` and stays at its initial
                // value.
                el = self.ancestor_el(e, &parent, b);
                if el < 0 {
                    continue;
                }
            }
            let lh = self.line_height_of(el);
            if lh <= 0 {
                // `normal` IS NOT A LENGTH: CSS §10.8.1 makes it a factor of the
                // font's own metrics, which wants the per-box metrics arena
                // `pa-line-boxes` takes and this does not build.
                continue;
            }
            let mut cps = port::Cells::new();
            let mut owner = port::Cells::new();
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            // AN EMPTY GATHER IS NOT SKIPPED HERE (D1019): `pa-settle` below
            // still has to say its lines do not count.
            para::pa_gather_floats(&mut boxes, &mut kids, facts, model,
                                   &mut self.nodes, &mut self.text, b,
                                   &mut cps, &mut owner);
            self.boxes = Some((boxes, kids, root));
            // AND ITS WHITE SPACE IS COLLAPSED (D863), css-text-3 §4.1.1, EACH
            // CHARACTER BY ITS OWN INLINE'S `white-space` (D868).
            let mut modes = port::Cells::new();
            let (mut last, mut mode) = (-1, 0);
            for i in 0..port::cells_len(&owner) {
                let bx = port::cells_at(&owner, i);
                if bx != last {
                    last = bx;
                    let (mut boxes, kids, root) = self.boxes.take().unwrap();
                    let oe = para::pa_owner_el(&mut boxes, &mut self.nodes, bx);
                    self.boxes = Some((boxes, kids, root));
                    mode = self.white_space(if oe >= 0 { oe } else { el });
                }
                port::cells_push(&mut modes, mode);
            }
            para::pa_white_space(&mut modes, &mut cps, &mut owner,
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new(),
                                 &mut port::Cells::new());
            // AND §9.4.2 DECIDES WHETHER ITS LINES COUNT (D1019).
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            let settled = para::pa_settle(&mut boxes, &mut kids, facts, model,
                                          &mut self.nodes, &mut cps, &mut owner, b);
            self.boxes = Some((boxes, kids, root));
            if settled == 0 {
                continue;
            }
            // AND `text-transform` (D890), each character by its own inline's
            // value; the paragraph and its owners are replaced, since a
            // mapping may lengthen the text.
            let mut tts = port::Cells::new();
            let (mut tlast, mut tmode) = (-1, casemap::tt_none());
            for i in 0..port::cells_len(&owner) {
                let bx = port::cells_at(&owner, i);
                if bx != tlast {
                    tlast = bx;
                    let (mut boxes, kids, root) = self.boxes.take().unwrap();
                    let oe = para::pa_owner_el(&mut boxes, &mut self.nodes, bx);
                    self.boxes = Some((boxes, kids, root));
                    tmode = self.text_transform(if oe >= 0 { oe } else { el });
                }
                port::cells_push(&mut tts, tmode);
            }
            let mut tcps = port::Cells::new();
            let mut towner = port::Cells::new();
            casemap::cm_transform(&mut tts, &mut cps, &mut owner, &mut tcps, &mut towner);
            cps = tcps;
            owner = towner;
            // AND EACH CHARACTER'S EMBEDDING LEVEL (bidi S3), UAX #9 over the
            // gathered text before it is shaped or broken: lines break in
            // logical order and each is reordered when drawn. The higher-level
            // protocol is CSS's -- the paragraph's level is its `direction`,
            // and its own `unicode-bidi` asks for P2/P3 (`plaintext`) or forces
            // every character to that direction (`bidi-override`, or
            // `isolate-override`, which on a block container is the same).
            // A paragraph whose every level is nought keeps EMPTY levels, which
            // every walk below reads as the identity -- the order it always had.
            let mut levels = port::Cells::new();
            {
                let (_, plevel) = self.text_align(el);
                let (mut plain, mut forced) = (0, 0);
                match self.value(el, "unicode-bidi").trim() {
                    "plaintext" => plain = 1,
                    "bidi-override" | "isolate-override" => forced = 1,
                    _ => {}
                }
                // AND EACH INLINE'S OWN `unicode-bidi` (bidi S4), as virtual
                // explicit controls mapped back to the text.
                let (mut boxes, kids, root) = self.boxes.take().unwrap();
                para::pa_bidi_levels_inline(&mut cps, &mut owner, &mut boxes,
                    &mut self.nodes, &mut bparents, &mut ubidi, b, plevel, plain,
                    forced, &mut levels,
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new(), &mut port::Cells::new(),
                    &mut port::Cells::new());
                self.boxes = Some((boxes, kids, root));
                let mut flat = true;
                let mut fi = 0;
                while fi < port::cells_len(&levels) && flat {
                    flat = port::cells_at(&levels, fi) == 0;
                    fi += 1;
                }
                if flat {
                    port::cells_drop(&mut levels, 0);
                }
            }
            // AND EACH CHARACTER'S SCRIPT (script S2), Blink's itemizer over the
            // transformed text: `scripts` holds (end, ICU script) pairs, and a
            // shaping run ends at a script boundary as well as at a face or a
            // level one, so each run is shaped with ITS script's OpenType tag
            // -- Arabic as `arab`, which is what joins it.
            let mut scripts = port::Cells::new();
            let mut sr_meta = port::Cells::new();
            let mut sr_setoff = port::Cells::new();
            let mut sr_setpool = port::Cells::new();
            let mut sr_hanset = port::Cells::new();
            let mut sr_cur = port::Cells::new();
            let mut sr_nxt = port::Cells::new();
            let mut sr_ahd = port::Cells::new();
            let mut sr_brackets = port::Cells::new();
            let mut sr_st = port::Cells::new();
            para::pa_script_runs(&mut cps, &mut sr_meta, &mut sr_setoff,
                &mut sr_setpool, &mut sr_hanset, &mut sr_cur, &mut sr_nxt,
                &mut sr_ahd, &mut sr_brackets, &mut sr_st, &mut scripts);
            // EACH CHARACTER IN ITS OWN INLINE'S FACE (D898); the Go host's
            // comment has the rest.
            let pface = self.face_of(&mut fset, el);
            let mut chface = port::Cells::new();
            let mut box_face: HashMap<i32, i32> = HashMap::new();
            let (mut flast, mut fcur, mut fel) = (-1, pface, el);
            for i in 0..port::cells_len(&owner) {
                let bx = port::cells_at(&owner, i);
                if bx != flast {
                    flast = bx;
                    fcur = pface;
                    fel = el;
                    let (mut boxes, kids, root) = self.boxes.take().unwrap();
                    let oe = para::pa_owner_el(&mut boxes, &mut self.nodes, bx);
                    self.boxes = Some((boxes, kids, root));
                    if oe >= 0 {
                        fcur = self.face_of(&mut fset, oe);
                        fel = oe;
                    }
                    box_face.insert(bx, fcur);
                }
                // AND A CHARACTER ITS FACE CANNOT DRAW FALLS BACK (D915).
                let mut cf = fcur;
                let cp = port::cells_at(&cps, i);
                if cp > 32 {
                    if !self.covers(&mut fset, fcur, cp) {
                        let g = self.face_drawing(&mut fset, fel, cp);
                        if g >= 0 {
                            cf = g;
                        }
                    }
                }
                port::cells_push(&mut chface, cf);
            }
            let size = self.font_size_of(el);
            // EACH CHARACTER AT ITS OWN INLINE'S `font-size` (D895).
            let mut sizes = port::Cells::new();
            let (mut zlast, mut zsz) = (-1, size);
            for i in 0..port::cells_len(&owner) {
                let bx = port::cells_at(&owner, i);
                if bx != zlast {
                    zlast = bx;
                    zsz = size;
                    let (mut boxes, kids, root) = self.boxes.take().unwrap();
                    let oe = para::pa_owner_el(&mut boxes, &mut self.nodes, bx);
                    self.boxes = Some((boxes, kids, root));
                    if oe >= 0 {
                        let v = self.font_size_of(oe);
                        if v > 0 {
                            zsz = v;
                        }
                    }
                }
                port::cells_push(&mut sizes, zsz);
            }
            // THE SHAPER, driven exactly as `bb lines` drives it -- once per run
            // of one face (D898), each run joined by `sh_append` and scaled by
            // its own face's em square into LAYOUT UNITS.
            let mut buf = port::Cells::new();
            let mut norm = port::Cells::new();
            let mut work = port::Cells::new();
            let mut plan = port::Cells::new();
            let mut want = port::Cells::new();
            shape::sh_default_features(&mut want);
            let mut part = port::Cells::new();
            let mut sub = port::Cells::new();
            let total_cps = port::cells_len(&cps);
            let mut start = 0;
            while start < total_cps {
                let f = port::cells_at(&chface, start);
                let mut end = start;
                port::cells_drop(&mut sub, 0);
                while end < total_cps && port::cells_at(&chface, end) == f {
                    end += 1;
                }
                // AND OF ONE DIRECTION (bidi S3): a run at an odd level is
                // shaped right to left, which its GSUB and GPOS expect, and
                // kept in logical order (`sh_shape_logical`), its paired
                // brackets mirrored first (L4) -- HarfBuzz's own order.
                end = para::pa_level_run_end(&mut levels, start, end);
                // AND OF ONE SCRIPT (script S2), shaped with that script's tag;
                // joining sees only its own run (cross-run context is parked).
                end = para::pa_script_run_end(&mut scripts, start, end);
                let mut tag = script::sc_tag_dflt();
                let mut k = 0;
                while k + 1 < port::cells_len(&scripts) {
                    if port::cells_at(&scripts, k) > start {
                        tag = script::sc_ot_tag(port::cells_at(&scripts, k + 1));
                        break;
                    }
                    k += 2;
                }
                let mut rtl_run = 0;
                if port::cells_len(&levels) > 0 && port::cells_at(&levels, start) % 2 == 1 {
                    rtl_run = 1;
                    bidi::bd_mirror_brackets(&mut cps, &mut levels, start, end, &mut sub);
                } else {
                    for k in start..end {
                        port::cells_push(&mut sub, port::cells_at(&cps, k));
                    }
                }
                let face = self.face_bytes(f as usize);
                shape::sh_shape_logical(&face, &mut sub, tag, DFLT_TAG, &mut want,
                                &mut part, &mut norm, &mut work, &mut plan, rtl_run);
                let den = if size > 0 { self.face_at(f as usize).1 } else { 0 };
                // AND EACH GLYPH CARRIES ITS FACE (D914).
                shape::sh_append(&mut buf, &mut part, start, &mut sizes, den, f);
                start = end;
            }
            let (_, upem, _) = self.face_at(pface as usize);
            // AND EACH ATOMIC INLINE'S OBJECT AS WIDE AS ITS MARGIN BOX (D927).
            let mut owidths = port::Cells::new();
            for ob in 0..n {
                let w = para::pa_outer_inline(model, ob);
                port::cells_push(&mut owidths, w);
            }
            para::pa_object_widths(&mut cps, &mut buf, &mut owner, &mut owidths);
            // AND AN INLINE FLOAT'S PLACEHOLDER NO ADVANCE AT ALL (P3.13
            // inline floats S3): it marks the float's anchor and takes no
            // room on the line -- the line is banded round the float instead.
            para::pa_float_objects(&mut cps, &mut buf, &mut owner, facts, model);
            // AND AN ABSPOS BOX'S PLACEHOLDER NO ADVANCE EITHER (P3.16): the
            // same shape as a float's -- its position is its STATIC-POSITION
            // anchor and not a glyph with room on the line.
            para::pa_abs_objects(&mut cps, &mut buf, &mut owner, facts, model);
            // AND `letter-spacing` AND `word-spacing` (D891), into the advances.
            let mut letters = port::Cells::new();
            let mut words = port::Cells::new();
            let (mut slast, mut ls, mut wsp) = (-1, 0, 0);
            for i in 0..port::cells_len(&owner) {
                let bx = port::cells_at(&owner, i);
                if bx != slast {
                    slast = bx;
                    let (mut boxes, kids, root) = self.boxes.take().unwrap();
                    let oe = para::pa_owner_el(&mut boxes, &mut self.nodes, bx);
                    self.boxes = Some((boxes, kids, root));
                    let at = if oe >= 0 { oe } else { el };
                    let lv = self.value(at, "letter-spacing");
                    ls = self.length_in(at, "letter-spacing", &lv);
                    let wv = self.value(at, "word-spacing");
                    wsp = self.length_in(at, "word-spacing", &wv);
                }
                port::cells_push(&mut letters, ls);
                port::cells_push(&mut words, wsp);
            }
            para::pa_spacing(&mut cps, &mut buf, &mut letters, &mut words);
            // THE AVAILABLE INLINE SIZE IS THE BOX'S OWN, out of the model the
            // facts pass wrote -- which is why that pass has to have run.
            let avail = port::cells_at(&mut widths, b);
            let mut out = port::Cells::new();
            // AND `text-indent` (D888): a length, or a percentage of the width.
            let tv = self.value(el, "text-indent").trim().to_string();
            let tp = sizing::sz_pct_of(tv.as_bytes());
            let indent = if tv.is_empty() {
                0
            } else if tp != sizing::sz_auto() {
                lu::lu_scale(avail, tp, 6400)
            } else {
                self.length_in(el, "text-indent", &tv)
            };
            // AND `tab-size` (D905); the Go host has the rest.
            let tface = self.face_bytes(pface as usize);
            let space = para::pa_space_advance(&tface, size, upem);
            let (mut tabw, mut half) = (0, 0);
            if space > 0 {
                tabw = self.tab_width(el, space);
                half = space / 2;
                para::pa_tabs(&mut cps, &mut buf, tabw, half, indent);
            }
            // THE PARAGRAPH'S MIN- AND MAX-CONTENT WIDTHS (D938).
            {
                let mut imeas = port::Cells::new();
                let lo = intrinsic::in_para_min(&mut cps, &mut buf, &mut imeas);
                port::cells_set(intr, b * intrinsic::in_stride() + intrinsic::in_min(), lo);
                let hi = intrinsic::in_para_max(&mut cps, &mut buf, &mut imeas);
                port::cells_set(intr, b * intrinsic::in_stride() + intrinsic::in_max(), hi);
                // AND ITS INLINE FLOATS (P3.13 inline floats S3), whose
                // placeholders measured nothing: the paragraph is at least as
                // wide as its widest float, and its widest line is its text
                // with every float beside it.
                let mut pmin = port::cells_at(intr, b * intrinsic::in_stride() + intrinsic::in_min());
                let mut pmax = port::cells_at(intr, b * intrinsic::in_stride() + intrinsic::in_max());
                let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
                for i in 0..port::cells_len(&cps) {
                    let fb = port::cells_at(&owner, i);
                    if port::cells_at(&cps, i) != para::pa_object()
                        || para::pa_float_box(facts, model, fb) != 1
                    {
                        continue;
                    }
                    let fmin = intrinsic::in_inner(&mut boxes, &mut kids, facts, model, intr, fb,
                                                   intrinsic::in_min());
                    let fmax = intrinsic::in_inner(&mut boxes, &mut kids, facts, model, intr, fb,
                                                   intrinsic::in_max());
                    let omin = intrinsic::in_outer(model, fb, fmin);
                    if omin > pmin {
                        pmin = omin;
                    }
                    let omax = intrinsic::in_outer(model, fb, fmax);
                    pmax += omax;
                }
                self.boxes = Some((boxes, kids, root));
                port::cells_set(intr, b * intrinsic::in_stride() + intrinsic::in_min(), pmin);
                port::cells_set(intr, b * intrinsic::in_stride() + intrinsic::in_max(), pmax);
            }
            let mut count = para::pa_lines_indent(&mut cps, &mut buf, avail, &mut out, indent);
            // AND BESIDE A FLOAT (P3.13 S4): the previous round's bands for this
            // paragraph, in its content box, and where there are any the lines
            // are broken against them -- each line its own room and its own
            // start (`pa_lines_band`), a line that fits beside no float moved
            // down past it. `lh` is the height each line is ASSUMED to be when
            // its band is asked, the paragraph's own `line-height`. Hyphenation
            // and the tab re-measure are the un-banded breaker's and are not
            // asked of a banded paragraph.
            let mut flts = port::Cells::new();
            let mut spots = port::Cells::new();
            let (_, frtl) = self.text_align(el);
            let banded = tbands.is_some()
                && round::rd_para_flts(tbands.as_mut().unwrap(), b, frtl, avail, &mut flts) > 0;
            if banded {
                // THE BANDS ARE PHYSICAL; `rd_para_flts` mirrors them, side
                // and extents, by the paragraph's own direction (D1018).
                count = para::pa_lines_band(&mut cps, &mut buf, avail, &mut out, indent,
                                            &mut flts, &mut spots, 0, lh);
            }
            // AND `hyphens` (D894); the Go host's comment has the rest.
            let mut hflags = port::Cells::new();
            let (mut hglyph, mut hyw) = (-1, 0);
            let hmode = self.hyphens_mode(el);
            if hmode != lines::ln_hy_manual() && !banded {
                let mut hyps = port::Cells::new();
                if hmode == lines::ln_hy_auto() && self.english_at(el) {
                    lines::ln_hyphens(&mut cps, &mut port::Cells::new(), &mut port::Cells::new(),
                                      &mut port::Cells::new(), &mut hyps, 2, 3, hmode);
                    let face = self.face_bytes(pface as usize);
                    hglyph = para::pa_hyphen_glyph(&face);
                    let hs = self.font_size_of(el);
                    if hs > 0 {
                        hyw = para::pa_hyphen_advance(&face, hglyph, hs, upem);
                    }
                }
                count = para::pa_lines_hyphenated(&mut cps, &mut buf, avail, &mut hyps, hyw,
                                                  hmode, &mut port::Cells::new(), &mut out,
                                                  &mut hflags, indent);
            }
            // AND A TAB ON A WRAPPED LINE (D936); see the Go host.
            if tabw > 0 && !banded
                && para::pa_retab(&mut cps, &mut buf, &mut out, tabw, half, indent) > 0
                && hmode == lines::ln_hy_manual() {
                count = para::pa_lines_indent(&mut cps, &mut buf, avail, &mut out, indent);
                para::pa_retab(&mut cps, &mut buf, &mut out, tabw, half, indent);
            }
            if count <= 0 {
                continue;
            }
            // EACH BANDED LINE'S DROP, its spot's top less where the line before
            // it ended: nought for a line that fit where it was, the distance
            // past a float for one that did not. It is added to that line's
            // height, so layout makes room for it, and to every baseline from
            // that line on. And each line's own room and start, which
            // `text-align` and `justify` measure against instead of `avail`.
            let mut drop = vec![0i32; count as usize];
            let mut cum = vec![0i32; count as usize];
            let mut band_avail = vec![0i32; count as usize];
            let mut band_start = vec![0i32; count as usize];
            let (_, prtl) = self.text_align(el);
            {
                let (mut prev, mut acc) = (0, 0);
                for i in 0..count {
                    let idx = i as usize;
                    band_avail[idx] = avail;
                    if !banded {
                        continue;
                    }
                    let top = lines::ln_spot_top(&mut spots, i);
                    drop[idx] = top - prev;
                    acc += drop[idx];
                    cum[idx] = acc;
                    prev = top + lh;
                    band_avail[idx] = para::pa_band_avail(&mut flts, &mut spots, i, lh, avail);
                    band_start[idx] = lines::ln_spot_inline(&mut spots, i);
                    if prtl == 1 {
                        band_start[idx] = avail - band_start[idx] - band_avail[idx];
                    }
                }
            }
            // AND NO LETTER SPACING AT A LINE'S END (D909).
            para::pa_trim_spacing(&mut cps, &mut buf, &mut letters, &mut out);
            // AND WHERE EACH INLINE FLOAT IS ANCHORED (P3.13 inline floats
            // S3), AND EACH ABSPOS BOX (P3.16): the line its placeholder
            // fell on, paragraph-wide as `lines` and `heights` count them,
            // and the advance before it there -- the first line's
            // `text-indent` included, which `pa_anchor_before` leaves to its
            // caller. REWRITTEN EVERY PASS, as `autoBlock` is: a banded pass
            // moves the placeholder, and the float or abspos box follows it
            // next round.
            for i in 0..port::cells_len(&cps) {
                let fb = port::cells_at(&owner, i);
                if port::cells_at(&cps, i) != para::pa_object()
                    || (para::pa_float_box(facts, model, fb) != 1
                        && para::pa_abs_box(facts, model, fb) != 1)
                {
                    continue;
                }
                let aline = para::pa_anchor_line(&mut out, i);
                let mut before = para::pa_anchor_before(&mut buf, &mut out, i);
                if aline == 0 {
                    before += indent;
                }
                blocklayout::bm_set_anchor(model, fb, aline, before);
            }
            // AND WHERE EACH ATOMIC INLINE LANDED ON ITS LINE (D927). BESIDE A
            // FLOAT (P3.13), in the line's own band, exactly as the glyphs are.
            {
                let (aalign, artl) = self.text_align(el);
                let ax0 = blocklayout::bm_at(model, b, blocklayout::bm_edges_inline_start());
                let ay0 = blocklayout::bm_at(model, b, blocklayout::bm_edges_block_start());
                let mut bs_cells = port::Cells::new();
                let mut ba_cells = port::Cells::new();
                let mut cum_cells = port::Cells::new();
                for i in 0..count {
                    let idx = i as usize;
                    port::cells_push(&mut bs_cells, band_start[idx]);
                    port::cells_push(&mut ba_cells, band_avail[idx]);
                    port::cells_push(&mut cum_cells, cum[idx]);
                }
                let (mut boxes, kids, root) = self.boxes.take().unwrap();
                // IN VISUAL ORDER (bidi S3), so a box lands where `pa_run_of_v`
                // leaves room for it.
                para::pa_place_atomics_v(&mut cps, &mut buf, &mut out, &mut owner,
                                       &mut lmetrics, &mut boxes, model, b, ax0, ay0,
                                       aalign, artl, avail, indent, &mut bs_cells,
                                       &mut ba_cells, &mut cum_cells, &mut levels,
                                       &mut port::Cells::new(), &mut port::Cells::new(),
                                       &mut lbs, &mut port::Cells::new(), atomics);
                self.boxes = Some((boxes, kids, root));
            }
            // ONE HEIGHT PER LINE, all the same, which is the ONE-FONT boundary:
            // `pa_line_height` is "for a paragraph in ONE font".
            port::cells_set(lines, b * blocklayout::bl_lines_stride(), count);
            port::cells_set(lines, b * blocklayout::bl_lines_stride() + 1,
                            port::cells_len(heights));
            // EACH LINE'S OWN HEIGHT (D896).
            let mut total = 0;
            for i in 0..count {
                let hi = para::pa_counted_height(&mut out, &mut owner, &mut lmetrics, b, i,
                                                 &mut lbs, facts) + drop[i as usize];
                port::cells_push(heights, hi);
                total += hi;
            }
            // AND WHERE ITS LAST LINE'S BASELINE IS (D944).
            if count > 0 {
                let top = para::pa_line_top_of(&mut out, &mut owner, &mut lmetrics, b,
                                               &mut lbs, count - 1);
                let above = para::pa_box_baseline_of(&mut out, &mut owner, &mut lmetrics,
                                                     b, count - 1, b, &mut lbs);
                port::cells_set(&mut last_base, b, top + above + cum[(count - 1) as usize]);
                // AND BOTH INTO THE MODEL (D968).
                let ftop = para::pa_line_top_of(&mut out, &mut owner, &mut lmetrics, b,
                                                &mut lbs, 0);
                let fabove = para::pa_box_baseline_of(&mut out, &mut owner, &mut lmetrics,
                                                      b, 0, b, &mut lbs);
                blocklayout::bm_set_baselines(model, b, ftop + fabove + cum[0],
                                              top + above + cum[(count - 1) as usize]);
            }
            // AND THE PARAGRAPH'S FULL HEIGHT GOES INTO THE BOX MODEL, which is
            // what `bl_para_size` says the caller must do in its own words.
            //
            // WITHOUT IT A PARAGRAPH CANNOT BREAK, and the reason is a circle: a
            // child is laid out with NO room first, and the parent re-lays it with
            // the room that is LEFT only when `bl_taller` says it does not fit --
            // so a paragraph measuring nought always fits and never gets a room.
            //
            // ONLY WHEN THE HEIGHT IS AUTO, because a declared one wins (CSS
            // §10.6.3). Fragmentation cannot tell the difference -- every fragment
            // is as tall as the lines it took -- but an intrinsic-sizing reader
            // could, and clobbering a declared value would be wrong for it.
            // AND AGAIN ON A LATER PASS (P3.13 S4) for a paragraph whose height
            // was `auto` before the first one wrote it: a banded paragraph has
            // more lines than it had, and the first pass's answer is not the
            // author's.
            if blocklayout::bm_at(model, b, blocklayout::bm_block_size())
                == sizing::sz_auto() || *self.auto_block.get(&b).unwrap_or(&false) {
                self.auto_block.insert(b, true);
                port::cells_set(model, b * blocklayout::bm_stride()
                    + blocklayout::bm_block_size(), total);
            }
            // AND THE GLYPH RUNS, one per line -- the last thing the TEXT stage
            // owes a backend. The positions are relative to the BOX and not the
            // page, because this stage runs once and a box may land on any page.
            // AND WHAT EACH GLYPH STANDS FOR -- 9.10.3's ToUnicode, and the last
            // point where a glyph and its character are one array read apart.
            para::pa_unicode_faced(&mut cps, &mut buf, uni);
            if let Some(colour) = self.colour_of(el, "color") {
                let (align, rtl) = self.text_align(el);
                let x0 = blocklayout::bm_at(model, b,
                                            blocklayout::bm_edges_inline_start());
                let y0 = blocklayout::bm_at(model, b,
                                            blocklayout::bm_edges_block_start());
                // ONE ROW PER TEXT BOX (D893): each holds, per line, only the
                // glyphs its characters own, in its own colour; a hidden text
                // box files none (D889). The Go host's comment has the rest.
                let mut run = port::Cells::new();
                // EACH LINE'S GLYPHS IN VISUAL ORDER (bidi S3), L2 over the
                // line's drawn slice -- once a line, and read by every text box.
                let mut vis: Vec<port::Cells> = (0..count).map(|_| port::Cells::new()).collect();
                let mut glevels = port::Cells::new();
                for i in 0..count {
                    para::pa_visual_glyphs(&mut buf, &mut cps, &mut out, i, &mut levels,
                                           &mut glevels, &mut vis[i as usize]);
                }
                let mut seen: Vec<i32> = Vec::new();
                for k in 0..port::cells_len(&owner) {
                    let tb = port::cells_at(&owner, k);
                    if seen.contains(&tb) {
                        continue;
                    }
                    seen.push(tb);
                    let tel = self.box_at(e, tb, boxtree::bf_el());
                    if tel < 0
                        || dom::node_at(&mut self.nodes, tel, dom::nf_kind()) != dom::nk_text()
                        || self.hidden(tel)
                    {
                        continue;
                    }
                    let mut tcolour = colour;
                    let pe = dom::node_at(&mut self.nodes, tel, dom::nf_parent());
                    if pe >= 0 {
                        if let Some(c) = self.colour_of(pe, "color") {
                            tcolour = c;
                        }
                    }
                    // ITS OWN SIZE (D895).
                    let mut tsize = size;
                    if pe >= 0 {
                        let v = self.font_size_of(pe);
                        if v > 0 {
                            tsize = v;
                        }
                    }
                    // AND ITS DECORATIONS (D904); the Go host has the rest.
                    let decs = self.decorations_of(tel);
                    let dfi = *box_face.get(&tb).unwrap_or(&0) as usize;
                    let dface = self.face_bytes(dfi);
                    let dupem = self.face_at(dfi).1;
                    let mut strokes = port::Cells::new();
                    let mut ext = port::Cells::new();
                    let mut lext = port::Cells::new();
                    let link = self.link_of(tel, el);
                    let at = port::cells_len(runs);
                    for i in 0..count {
                        // EACH LINE'S OWN TOP AND BASELINE (D896).
                        let top = para::pa_line_top_of(&mut out, &mut owner, &mut lmetrics, b,
                                                       &mut lbs, i);
                        // AND THE TEXT BOX'S OWN BASELINE ON IT (D900).
                        let above = para::pa_box_baseline_of(&mut out, &mut owner,
                                                             &mut lmetrics, b, i, tb,
                                                             &mut lbs);
                        // AND WHERE ON ITS LINE IT STARTS, `text-align` (D866).
                        // BESIDE A FLOAT (S4), in the line's own band.
                        let off = para::pa_line_offset(&mut cps, &mut out, i, align,
                                                       rtl, band_avail[i as usize], indent)
                                   + band_start[i as usize];
                        // AND WHAT A JUSTIFIED LINE IS STRETCHED TO (D867).
                        let stretch = para::pa_line_stretch(&mut cps, &mut out, i, align,
                                                            band_avail[i as usize], indent);
                        let mut nglyphs = para::pa_run_of_v(&mut cps, &mut buf, &mut out,
                                                          &mut owner, tb, i, x0 + off,
                                                          y0 + top + above + cum[i as usize], stretch,
                                                          &mut vis[i as usize], &mut run);
                        // AND WHERE A LINK'S TEXT IS (D956); the Go host has the
                        // rest. ONE RECTANGLE A VISUAL PIECE (bidi S5), not one
                        // across whatever a reorder put between two of its own.
                        if link >= 0 {
                            let np = para::pa_run_pieces_v(&mut cps, &mut buf, &mut out,
                                                           &mut owner, tb, i, x0 + off, stretch,
                                                           &mut vis[i as usize], &mut lext);
                            let asc = para::pa_metric_at(&mut lmetrics, tb, 0);
                            let desc = para::pa_metric_at(&mut lmetrics, tb, 1);
                            for pi in 0..np {
                                let (lo, hi) = (port::cells_at(&lext, pi * 2),
                                               port::cells_at(&lext, pi * 2 + 1));
                                for v in [link, b, lo, y0 + top + above + cum[i as usize] - asc,
                                         hi - lo, asc + desc] {
                                    port::cells_push(&mut self.link_rows, v);
                                }
                            }
                        }
                        // AND A DECORATION'S STROKE, the same reason.
                        if !decs.is_empty() {
                            let np = para::pa_run_pieces_v(&mut cps, &mut buf, &mut out,
                                                           &mut owner, tb, i, x0 + off, stretch,
                                                           &mut vis[i as usize], &mut ext);
                            for pi in 0..np {
                                let (lo, hi) = (port::cells_at(&ext, pi * 2),
                                               port::cells_at(&ext, pi * 2 + 1));
                                for dec in &decs {
                                    push_strokes(&mut strokes, dec, &dface, dupem, tsize, lo, hi,
                                                 y0 + top + above + cum[i as usize]);
                                }
                            }
                        }
                        // THE HYPHEN IS THE LAST CHARACTER'S BOX'S (D894).
                        if i < port::cells_len(&hflags) && port::cells_at(&hflags, i) == 1
                            && hglyph >= 0
                        {
                            let end = lines::ln_line_end(&mut out, i);
                            if end > 0 && port::cells_at(&owner, end - 1) == tb {
                                let lw = lines::ln_line_width(&mut out, i);
                                // IN THE FACE IT WAS FOUND IN (D914).
                                port::cells_push(&mut run,
                                                 hglyph + (pface + 1) * shape::sh_face_unit());
                                port::cells_push(&mut run, x0 + off + lw - hyw);
                                port::cells_push(&mut run, y0 + top + above + cum[i as usize]);
                                nglyphs += 1;
                            }
                        }
                        port::cells_push(runs, nglyphs);
                        let rn = port::cells_len(&mut run);
                        for c in 0..rn {
                            let v = port::cells_at(&mut run, c);
                            port::cells_push(runs, v);
                        }
                    }
                    let row = tb * dlbuild::tx_stride();
                    port::cells_set(texts, row, at);
                    port::cells_set(texts, row + 1, count);
                    // AND ITS OWN FACE (D898), the `/Fn` its glyphs are drawn in.
                    port::cells_set(texts, row + 2, *box_face.get(&tb).unwrap_or(&0));
                    port::cells_set(texts, row + 3, tsize);
                    port::cells_set(texts, row + 4, displaylist::dl_srgb());
                    port::cells_set(texts, row + 5, tcolour);
                    port::cells_set(texts, row + 6, b);
                    // AND ITS STROKES AFTER ITS RUNS (D904).
                    port::cells_set(texts, row + 7, -1);
                    port::cells_set(texts, row + 8, 0);
                    let k = port::cells_len(&strokes);
                    if k > 0 {
                        port::cells_set(texts, row + 7, port::cells_len(runs));
                        port::cells_set(texts, row + 8, k / dlbuild::dk_stride());
                        port::cells_set(texts, row + 9, 0);
                        for c in 0..k {
                            port::cells_push(runs, port::cells_at(&strokes, c));
                        }
                    }
                }
            }
            measured += 1;
        }
        measured
    }

    /// The distance between tab stops (D905); see the Go host's `tabWidth`.
    fn tab_width(&mut self, el: i32, space: i32) -> i32 {
        let v = self.value(el, "tab-size").trim().to_string();
        let lsv = self.value(el, "letter-spacing");
        let wsv = self.value(el, "word-spacing");
        let per = space + self.length_in(el, "letter-spacing", &lsv)
            + self.length_in(el, "word-spacing", &wsv);
        if let Ok(n) = v.parse::<f64>() {
            return (n * per as f64 + 0.5).floor() as i32;
        }
        self.length_in(el, "tab-size", &v)
    }

    /// Every decorating box a text node is inside, innermost first (D904,
    /// D917); see the Go host's `decorationsOf`.
    fn decorations_of(&mut self, text: i32) -> Vec<Decorator> {
        let mut out = Vec::new();
        let mut e = dom::node_at(&mut self.nodes, text, dom::nf_parent());
        while e >= 0 {
            if dom::node_at(&mut self.nodes, e, dom::nf_kind()) == dom::nk_element() {
                let mut dec = Decorator { lines: 0, colour: 0, thick: -1, style: 0, double: false };
                let v = self.value(e, "text-decoration-line");
                for w in v.split_whitespace() {
                    match w {
                        "underline" => dec.lines |= DECO_UNDER,
                        "overline" => dec.lines |= DECO_OVER,
                        "line-through" => dec.lines |= DECO_THROUGH,
                        _ => {}
                    }
                }
                if dec.lines != 0 {
                    if let Some(c) = self.colour_of(e, "text-decoration-color") {
                        dec.colour = c;
                    } else if let Some(c) = self.colour_of(e, "color") {
                        dec.colour = c;
                    }
                    let t = self.value(e, "text-decoration-thickness").trim().to_string();
                    if !t.is_empty() && t != "auto" && t != "from-font" {
                        let v = self.length_in(e, "text-decoration-thickness", &t);
                        if v > 0 {
                            dec.thick = v;
                        }
                    }
                    // AND THE STYLE (D933); see the Go host.
                    match self.value(e, "text-decoration-style").trim() {
                        "double" => dec.double = true,
                        "dotted" => dec.style = dlbuild::dk_dotted(),
                        "dashed" => dec.style = dlbuild::dk_dashed(),
                        "wavy" => dec.style = dlbuild::dk_wavy(),
                        _ => {}
                    }
                    out.push(dec);
                }
            }
            e = dom::node_at(&mut self.nodes, e, dom::nf_parent());
        }
        out
    }

    /// One side of `margin`, `border` or `padding` in LayoutUnits, asked for by the
    /// physical side the logical term names in this box's writing mode.
    ///
    /// `border` IS `border-<side>-width`, the one of the three whose longhand is
    /// not the property plus the side -- reading `border-<side>` would read a
    /// shorthand whose computed value is not a length at all.
    /// `round`'s out-of-flow rows (P3.16), one per fixed and per absolute box,
    /// and `posn`; the Go host's `positionedRows` has the rest. `boxes` is
    /// passed because `project` holds the box tree out of `self` while it runs.
    /// One inset as `round` wants it: `po_auto` for `auto` and for a
    /// percentage, which is the containing block's and not resolved here.
    fn inset(&mut self, el: i32, prop: &str) -> i32 {
        let v = self.value(el, prop).trim().to_string();
        if v.is_empty() || v == "auto" || v.contains('%') {
            return positioned::po_auto();
        }
        self.length_in(el, prop, &v)
    }

    fn positioned_rows(&mut self, boxes: &mut port::Cells, fixed: &mut port::Cells,
                       abs: &mut port::Cells, posn: &mut port::Cells,
                       rel: &mut port::Cells, relpct: &mut port::Cells) {
        let n = boxtree::bx_count(boxes);
        port::cells_drop(fixed, 0);
        port::cells_drop(abs, 0);
        port::cells_drop(posn, 0);
        port::cells_drop(rel, 0);
        port::cells_drop(relpct, 0);
        for b in 0..n {
            let el = boxtree::bx_at(boxes, b, boxtree::bf_el());
            let pos = if el >= 0 { self.value(el, "position").trim().to_string() } else { String::new() };
            let positioned = matches!(pos.as_str(), "relative" | "absolute" | "fixed" | "sticky");
            port::cells_push(posn, if positioned { 1 } else { 0 });
            // AND THE §9.4.3 SHIFT (D940); the Go host's comment has the rest.
            let (mut dx, mut dy, mut stops) = (0, 0, 0);
            if pos == "relative" {
                let flip = if *self.dir_of.get(&el).unwrap_or(&0) == wm::wm_rtl() { 1 } else { 0 };
                let l = self.inset(el, "left");
                let r = self.inset(el, "right");
                let t = self.inset(el, "top");
                let bo = self.inset(el, "bottom");
                dx = round::rd_rel_offset(l, r, flip);
                dy = round::rd_rel_offset(t, bo, 0);
                // AND THE PERCENTAGES (D966); the Go host's comment has the rest.
                for v in [flip, l, r, t, bo] {
                    port::cells_push(relpct, v);
                }
                for side in ["left", "right", "top", "bottom"] {
                    let v = self.value(el, side).trim().to_string();
                    let pct = if v.contains('%') { sizing::sz_pct_of(v.as_bytes()) } else { sizing::sz_auto() };
                    port::cells_push(relpct, pct);
                }
            } else {
                port::cells_push(relpct, 0);
                for _ in 0..4 {
                    port::cells_push(relpct, positioned::po_auto());
                }
                for _ in 0..4 {
                    port::cells_push(relpct, sizing::sz_auto());
                }
            }
            if pos == "fixed" {
                stops = 1;
            }
            port::cells_push(rel, dx);
            port::cells_push(rel, dy);
            port::cells_push(rel, stops);
            if pos != "absolute" && pos != "fixed" {
                continue;
            }
            let mode = *self.wm_of.get(&el).unwrap_or(&0);
            // PHYSICAL, NOT THE BOX'S OWN DIRECTION (found at D1009):
            // `left`/`right`/`top`/`bottom` are physical CSS properties, and
            // `rd-fx-one`'s ladder expects these four cells physical always
            // -- only the over-constrained/auto resolution is direction-
            // aware, and that reads the CONTAINING BLOCK's direction
            // (`rd-fx-dir`, D997), not this box's own. `wm_ltr()` here picks
            // the direction-invariant column of the physical table; the
            // block-start/-end pair never varies by direction in that
            // table, so this is a no-op for them.
            let mut row = vec![b];
            let mut props: Vec<&str> = Vec::new();
            for term in [wm::lg_inline_start(), wm::lg_inline_end(),
                         wm::lg_block_start(), wm::lg_block_end()] {
                let prop = match wm::wm_physical(term, mode, wm::wm_ltr()) {
                    s if s == wm::px_top() => "top",
                    s if s == wm::px_right() => "right",
                    s if s == wm::px_bottom() => "bottom",
                    _ => "left",
                };
                row.push(self.inset(el, prop));
                props.push(prop);
            }
            row.push(0);
            row.push(0);
            // AND EACH INSET'S PERCENTAGE (D943).
            for prop in props {
                let v = self.value(el, prop).trim().to_string();
                row.push(sizing::sz_pct_of(v.as_bytes()));
            }
            // AND `rd-fx-dir` (P3.16 RTL): a default `rd_statics` overwrites
            // from the box's own parent once there is a fragment to read.
            row.push(wm::wm_ltr());
            let into = if pos == "absolute" { &mut *abs } else { &mut *fixed };
            for c in row {
                port::cells_push(into, c);
            }
        }
    }

    /// Where a `#name` link lands (D957); the Go host's `placementOfID`.
    fn placement_of_id(&mut self, placed: &mut port::Cells, name: &str) -> i32 {
        if name.is_empty() {
            return -1;
        }
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = boxtree::bx_count(&mut boxes);
        let mut target = -1;
        for b in 0..n {
            let el = boxtree::bx_at(&mut boxes, b, boxtree::bf_el());
            if el >= 0 && dom::node_at(&mut self.nodes, el, dom::nf_kind()) == dom::nk_element()
                && self.attr(el, "id") == name {
                target = el;
                break;
            }
        }
        let mut answer = -1;
        let mut el = target;
        'up: while el >= 0 {
            for b in 0..n {
                if boxtree::bx_at(&mut boxes, b, boxtree::bf_el()) == el {
                    let q = round::rd_first_placement(placed, b);
                    if q >= 0 {
                        answer = q;
                        break 'up;
                    }
                }
            }
            el = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        }
        self.boxes = Some((boxes, kids, root));
        answer
    }

    /// The `<a href>` a text node is inside (D956); the Go host's `linkOf`.
    fn link_of(&mut self, tel: i32, stop: i32) -> i32 {
        let mut el = dom::node_at(&mut self.nodes, tel, dom::nf_parent());
        while el >= 0 {
            if dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
                return -1;
            }
            if self.tag_name(el) == "a" && !self.attr(el, "href").trim().is_empty() {
                return el;
            }
            if el == stop {
                return -1;
            }
            el = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        }
        -1
    }

    /// One `grid-*-start`/`-end` value as `tg_line` reads it (D951).
    fn grid_line(&mut self, el: i32, prop: &str) -> i32 {
        let v = self.value(el, prop).trim().to_string();
        if v.is_empty() {
            return 0;
        }
        let b = v.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let n = port::cells_len(&mut toks) / 3;
        let side = if prop.ends_with("-end") { 1 } else { 0 };
        gridtemplate::tg_line(&b, &mut toks, 0, n, &mut self.grid_names, &mut self.grid_text,
                              side)
    }

    /// Every grid container's column tracks (D951); the Go host's
    /// `gridColumns` has the rest. `boxes` because `project` holds the tree.
    fn grid_columns(&mut self, boxes: &mut port::Cells) -> port::Cells {
        let mut out = port::Cells::new();
        let n = boxtree::bx_count(boxes);
        for b in 0..n {
            if boxtree::bx_at(boxes, b, boxtree::bf_inner()) != display::it_grid() {
                continue;
            }
            let el = boxtree::bx_at(boxes, b, boxtree::bf_el());
            if el < 0 {
                continue;
            }
            // THE ROWS TOO (D973), under the key `-1 - b`; the Go host's
            // comment has the rest.
            for (prop, key) in [("grid-template-columns", b), ("grid-template-rows", -1 - b),
                                ("grid-auto-rows", -1000000 - b),
                                ("grid-auto-columns", -2000000 - b)] {
            let v = self.value(el, prop).trim().to_string();
            if v.is_empty() || v == "none" {
                continue;
            }
            let bs = v.as_bytes().to_vec();
            let mut toks = port::Cells::new();
            csstokens::css_tokenize(&mut toks, &bs);
            let at = self.writer_of(el, prop);
            let em = self.font_size_of(at);
            let mut ctx = port::Cells::new();
            cssvalues::ctx_fill(&mut ctx, em, self.cfg.root_font_size, 0, 0, 0, 0,
                                self.cfg.viewport_width, self.cfg.viewport_height, 0);
            let ntok = port::cells_len(&mut toks) / 3;
            // `tg_emit` writes the record and the axis's line names (D991).
            gridtemplate::tg_emit(&bs, &mut toks, 0, ntok, &mut ctx, key,
                                  &mut self.grid_names, &mut self.grid_text, &mut out,
                                  &mut port::Cells::new(), &mut port::Cells::new(),
                                  &mut port::Cells::new(), &mut port::Cells::new(),
                                  &mut port::Cells::new(), &mut port::Cells::new());
            }
            // AND `grid-template-areas` (D992); the Go host's comment.
            let av = self.value(el, "grid-template-areas").trim().to_string();
            if !av.is_empty() && av != "none" {
                let abs = av.as_bytes().to_vec();
                let mut atoks = port::Cells::new();
                csstokens::css_tokenize(&mut atoks, &abs);
                let an = port::cells_len(&mut atoks) / 3;
                gridtemplate::tg_areas(&abs, &mut atoks, 0, an, b, &mut self.grid_names,
                                       &mut self.grid_text, &mut out, &mut port::Cells::new(),
                                       &mut port::Cells::new());
            }
        }
        out
    }

    /// One box's flex cells (D946); the Go host's `flexCells` has the rest.
    fn flex_cells(&mut self, el: i32, row: i32, model: &mut port::Cells) {
        let mut num = |d: &mut Document, prop: &str, def: i32| -> i32 {
            let v = d.value(el, prop).trim().to_string();
            if v.is_empty() {
                return def;
            }
            cssvalues::number_value(v.as_bytes(), 0, v.len() as i32) / 1000
        };
        let grow = num(self, "flex-grow", 0);
        let shrink = num(self, "flex-shrink", 1000);
        let mut basis = sizing::sz_auto();
        let v = self.value(el, "flex-basis").trim().to_string();
        if v.is_empty() || v == "auto" || v == "content" {
        } else if v.contains('%') {
            // A PERCENTAGE IS THE CONTAINER'S (D962), so layout resolves it.
            blocklayout::bm_set_basis_pct(model, row, sizing::sz_pct_of(v.as_bytes()));
        } else {
            basis = self.length_in(el, "flex-basis", &v);
        }
        let mut align = self.value(el, "align-self").trim().to_string();
        if align.is_empty() || align == "auto" {
            align = "stretch".to_string();
            let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
            if p >= 0 && dom::node_at(&mut self.nodes, p, dom::nf_kind()) == dom::nk_element() {
                align = self.value(p, "align-items").trim().to_string();
            }
        }
        let a = match align.as_str() {
            "flex-start" | "start" | "self-start" => flexcross::ca_flex_start(),
            "flex-end" | "end" | "self-end" => flexcross::ca_flex_end(),
            "center" => flexcross::ca_center(),
            "baseline" | "first baseline" | "last baseline" => flexcross::ca_baseline(),
            _ => flexcross::ca_stretch(),
        };
        blocklayout::bm_set_flex_item(model, row, grow, shrink, basis, a);
        let dir = match self.value(el, "flex-direction").trim() {
            "row-reverse" => 1,
            "column" => 2,
            "column-reverse" => 3,
            _ => 0,
        };
        let justify = match self.value(el, "justify-content").trim() {
            "flex-end" | "end" | "right" => flexmain::mn_flex_end(),
            "center" => flexmain::mn_center(),
            "space-between" => flexmain::mn_space_between(),
            "space-around" => flexmain::mn_space_around(),
            "space-evenly" => flexmain::mn_space_evenly(),
            _ => flexmain::mn_flex_start(),
        };
        // THE MAIN AXIS'S GAP (D948); the Go host's comment has the rest.
        let gap_prop = if dir >= 2 { "row-gap" } else { "column-gap" };
        let mut gap = 0;
        let g = self.value(el, gap_prop).trim().to_string();
        if !g.is_empty() && g != "normal" && !g.contains('%') {
            gap = self.length_in(el, gap_prop, &g);
        }
        blocklayout::bm_set_flex_box(model, row, dir, justify, gap);
        // AND `flex-wrap` (D949); the Go host's comment has the rest.
        let wrap = match self.value(el, "flex-wrap").trim() {
            "wrap" => 1,
            "wrap-reverse" => 2,
            _ => 0,
        };
        let cross_prop = if dir >= 2 { "column-gap" } else { "row-gap" };
        let mut cgap = 0;
        let cg = self.value(el, cross_prop).trim().to_string();
        if !cg.is_empty() && cg != "normal" && !cg.contains('%') {
            cgap = self.length_in(el, cross_prop, &cg);
        }
        blocklayout::bm_set_flex_wrap(model, row, wrap, cgap);
        // AND `align-content` (D960); the Go host's comment has the rest.
        let ac = match self.value(el, "align-content").trim() {
            "flex-start" | "start" => flexcross::ca_flex_start(),
            "flex-end" | "end" => flexcross::ca_flex_end(),
            "center" => flexcross::ca_center(),
            "space-between" => flexcross::ca_space_between(),
            "space-around" => flexcross::ca_space_around(),
            "space-evenly" => flexcross::ca_space_evenly(),
            _ => flexcross::ca_stretch(),
        };
        blocklayout::bm_set_align_content(model, row, ac);
    }

    // multicol_cells writes one box's multicol cells (D1005, P4.8 S3) and
    // answers whether it is a multicol container; the Go host's
    // `multicolCells` has the rest.
    fn multicol_cells(&mut self, el: i32, inner: i32, outer: i32, row: i32,
                       model: &mut port::Cells) -> bool {
        if inner != display::it_flow() && inner != display::it_flow_root() {
            return false;
        }
        if inner == display::it_flow() && outer == display::ot_inline() {
            return false;
        }
        let mut width = multicol::mu_auto();
        let v = self.value(el, "column-width").trim().to_string();
        if !v.is_empty() && v != "auto" && !v.contains('%') {
            let w = self.length_in(el, "column-width", &v);
            if w >= 0 {
                width = w;
            }
        }
        let mut count = multicol::mu_auto();
        let v = self.value(el, "column-count").trim().to_string();
        if !v.is_empty() && v != "auto" {
            if let Ok(c) = v.parse::<i32>() {
                if c >= 1 {
                    count = c;
                }
            }
        }
        if multicol::mu_is_multicol(width, count) == 0 {
            return false;
        }
        let mut gap = self.length_in(el, "column-gap", "1em");
        let v = self.value(el, "column-gap").trim().to_string();
        if !v.is_empty() && v != "normal" {
            gap = 0;
            if !v.contains('%') {
                gap = self.length_in(el, "column-gap", &v);
            }
        }
        let fill = match self.value(el, "column-fill").trim() {
            "auto" => pagecol::pc_auto(),
            "balance-all" => pagecol::pc_balance_all(),
            _ => pagecol::pc_balance_last(),
        };
        blocklayout::bm_set_multicol(model, row, width, count, gap, fill);
        true
    }

    fn edge_lu(&mut self, el: i32, which: &str, term: i32, mode: i32,
               used: i32) -> i32 {
        let side = match wm::wm_physical(term, mode, used) {
            s if s == wm::px_top() => "top",
            s if s == wm::px_right() => "right",
            s if s == wm::px_bottom() => "bottom",
            _ => "left",
        };
        if which == "border" {
            return self.border_width(el, side);
        }
        let prop = format!("{}-{}", which, side);
        let v = self.value(el, &prop);
        // AN `auto` MARGIN IS `sz-auto` AND NOT NOUGHT (D886).
        if which == "margin" && v.trim() == "auto" {
            return sizing::sz_auto();
        }
        // A PERCENTAGE IS LAYOUT'S, and a `calc()` holding one is its length
        // here (D907); the Go host has the rest.
        if v.contains('%') {
            return match self.length_split(el, &prop, &v) {
                Some((_, add)) => add,
                None => 0,
            };
        }
        self.length_in(el, &prop, &v)
    }

    /// `width` or `height` in LayoutUnits, or `sz-auto`.
    ///
    /// AND A PERCENTAGE IS `sz-auto` HERE: it resolves against the containing
    /// block's size, which is layout's to know, so the caller hands it to
    /// `bm_set_pct` (D877).
    fn size_lu(&mut self, el: i32, prop: &str) -> i32 {
        let v = self.value(el, prop).trim().to_string();
        // ANY PERCENTAGE, bare or inside a `calc()` (D906).
        if v.is_empty() || v == "auto" || v.contains('%') {
            return sizing::sz_auto();
        }
        self.length_in(el, prop, &v)
    }

    /// One computed length in LayoutUnits, or 0. The same door a `calc()` goes
    /// through, because `abs_length` resolves both.
    fn length_lu(&mut self, text: &str) -> i32 {
        let mut ctx = self.length_context();
        self.length_with(&mut ctx, text)
    }

    /// `length_lu` in a context the caller built (D902).
    fn length_with(&mut self, ctx: &mut port::Cells, text: &str) -> i32 {
        let t = text.trim();
        if t.is_empty() {
            return 0;
        }
        let b = t.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let n = port::cells_len(&mut toks);
        let mut prog = port::Cells::new();
        let mut ops = port::Cells::new();
        let mut stack = port::Cells::new();
        if cssvalues::abs_length(&mut prog, &mut ops, &mut stack, ctx,
                                 &b, &mut toks, 0, n) != cssvalues::ev_length() {
            return 0;
        }
        cssvalues::math_value(&mut stack)
    }

    /// `nome.paint`'s box arena from the box tree -- six cells a box, in tree
    /// order. Answers how many boxes it wrote.
    ///
    /// THE INDEX IS THE BOX TREE'S, and that is why this is one function rather
    /// than three: `pa_order` answers steps naming a PAINT-ARENA index, and
    /// `db_page` looks that index up in the placement record and in the colour
    /// arena, both indexed by BOX. The three agree only because one row goes in
    /// per box, in box order, and nothing here may skip one.
    ///
    /// AND THE PARENT IS DERIVED RATHER THAN READ, because the box tree carries
    /// none: `bf_first` and `bf_count` address a contiguous run of children, so
    /// one walk over the runs finds every parent. The root's is -1.
    pub fn box_parents(&mut self, e: &Engine) -> Vec<i32> {
        let n = self.box_count(e);
        let mut parent = vec![-1i32; n.max(0) as usize];
        for b in 0..n {
            let kids = self.box_at(e, b, boxtree::bf_count());
            for k in 0..kids {
                let kid = self.box_kid(e, b, k);
                if kid >= 0 && kid < n {
                    parent[kid as usize] = b;
                }
            }
        }
        parent
    }

    /// The element of the nearest ancestor box that has one -- CSS 2.1
    /// §9.2.1.1: an anonymous box (`bf_el` -1) is not itself styled, so every
    /// INHERITED property it is asked for reads as the enclosing non-
    /// anonymous box's computed value, which this walk finds. A box that
    /// already has an element answers it unchanged.
    pub fn ancestor_el(&mut self, e: &Engine, parent: &[i32], b: i32) -> i32 {
        let mut b = b;
        while b >= 0 {
            let el = self.box_at(e, b, boxtree::bf_el());
            if el >= 0 {
                return el;
            }
            b = parent[b as usize];
        }
        -1
    }

    pub fn paint_boxes(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        let parent = self.box_parents(e);
        port::cells_drop(out, 0);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            let mut kind = paint::pa_block();
            // AN INLINE FLOAT PAINTS AS THE BLOCK §9.7 MAKES IT (P3.13 inline
            // floats S3): the box tree keeps it outer-inline only to anchor
            // it, and `pa_inline` would paint its background in its
            // paragraph's line boxes as well as at step 5, and its text in
            // its parent's lines.
            if self.box_at(e, b, boxtree::bf_outer()) == display::ot_inline()
                && !self.floats(el)
            {
                kind = paint::pa_inline();
            }
            // AND A REPLACED ELEMENT IS `pa_replaced`, WHICH IS THE OTHER HALF
            // OF WHAT MAKES A CONTENT STEP EXIST: Appendix E's step 6 has two
            // branches and the kind chooses between them. An element with an
            // image is what `replaced` means here.
            if el >= 0 {
                let (_, _, has) = self.image_of(el);
                if has {
                    kind = if kind == paint::pa_inline() {
                        paint::pa_inline_replaced()
                    } else {
                        paint::pa_replaced()
                    };
                }
            }
            // AND A TEXT BOX IS `pa_text`, WHICH IS WHAT MAKES A CONTENT STEP
            // EXIST: Appendix E's step 6 walks a block's line boxes and emits
            // `pa_content` for each TEXT box in them. `bf_el` holds the NODE for a
            // text box, so the question is asked of the DOM.
            if el >= 0
                && dom::node_at(&mut self.nodes, el, dom::nf_kind())
                    == dom::nk_text() {
                kind = paint::pa_text();
            }
            // AN ANONYMOUS BOX HAS NO STYLE TO ASK, so it is an in-flow block
            // that makes no stacking context -- which is what it IS rather than
            // a default: a box the document did not ask for was not positioned.
            let (mut posed, mut zauto, mut z, mut floats) = (0, 1, 0, 0);
            if el >= 0 {
                match self.value(el, "position").trim() {
                    "relative" | "absolute" | "fixed" | "sticky" => posed = 1,
                    _ => {}
                }
                match self.value(el, "float").trim() {
                    "left" | "right" => floats = 1,
                    _ => {}
                }
                // `z-index: auto` IS THE INITIAL VALUE and an integer is the
                // only other thing it can be, so anything that does not parse as
                // one is `auto`.
                let zi = self.value(el, "z-index").trim().to_string();
                if !zi.is_empty() && zi != "auto" {
                    if let Ok(v) = zi.parse::<i32>() {
                        zauto = 0;
                        z = v;
                    }
                }
                // AND `opacity` BELOW ONE MAKES A STACKING CONTEXT (D918).
                if self.opacity_of(el) < 255 {
                    let bits = paint::pa_tr_opacity();
                    posed = paint::pa_as_positioned(posed, bits);
                    z = paint::pa_as_z(z, zauto, bits);
                    zauto = paint::pa_as_z_auto(zauto, bits);
                }
            }
            port::cells_push(out, parent[b as usize]);
            port::cells_push(out, kind);
            port::cells_push(out, posed);
            port::cells_push(out, zauto);
            port::cells_push(out, z);
            port::cells_push(out, floats);
        }
        n
    }

    /// `nome.dlbuild`'s colour arena -- two cells a box, the colour space and the
    /// word -- from the cascade. Answers how many boxes it wrote.
    ///
    /// THE HOST READS THE DECLARATIONS AND kin DOES THE ARITHMETIC (D208): no kin
    /// module can ask the cascade, so the producer takes an arena and this fills
    /// it -- the same division the box model and the adjoining facts use.
    ///
    /// A BOX WITH NO BACKGROUND IS `bg_none` AND NOT A TRANSPARENT ONE. The
    /// initial value of `background-color` IS `transparent`, so a cascade that
    /// answered it is a box that declared nothing, and an alpha of nought becomes
    /// `bg_none`: a fill nobody can see is a command nobody needs. AND A COLOUR
    /// THAT IS NOT sRGB IS `bg_none` too, which is `ck_space` doing its job --
    /// `lab(50 -20 0)` has no r, g and b until P5.7's conversions land.
    /// Whether an element's box paints nothing -- `visibility: hidden` or
    /// `collapse` (D889). Inherited, so a text node answers for its parent.
    fn hidden(&mut self, el: i32) -> bool {
        if el < 0 {
            return false;
        }
        let mut at = el;
        if dom::node_at(&mut self.nodes, at, dom::nf_kind()) == dom::nk_text() {
            at = dom::node_at(&mut self.nodes, at, dom::nf_parent());
            if at < 0 {
                return false;
            }
        }
        let v = self.value(at, "visibility");
        let v = v.trim();
        v == "hidden" || v == "collapse"
    }

    pub fn backgrounds(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        port::cells_drop(out, 0);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            let mut space = dlbuild::bg_none();
            let mut word = 0;
            if el >= 0 && !self.hidden(el) {
                if let Some(w) = self.colour_of(el, "background-color") {
                    space = displaylist::dl_srgb();
                    word = w;
                }
            }
            port::cells_push(out, space);
            port::cells_push(out, word);
            // AND THE BOX'S `opacity` AS AN ALPHA (D918).
            let alpha = if el >= 0 { self.opacity_of(el) } else { 255 };
            port::cells_push(out, alpha);
            // AND `background-clip` AND THE FOUR PADDINGS (D925); see the Go
            // host's `Backgrounds`.
            let mut clip_box = clip::cp_border();
            let mut pads = [0i32; 4];
            if el >= 0 && !self.hidden(el)
                && dom::node_at(&mut self.nodes, el, dom::nf_kind()) == dom::nk_element() {
                let v = self.value(el, "background-clip");
                clip_box = Document::box_code(&v, clip::cp_border());
                for (i, side) in ["top", "right", "bottom", "left"].iter().enumerate() {
                    pads[i] = self.padding_of(el, side);
                }
            }
            port::cells_push(out, clip_box);
            for p in pads {
                port::cells_push(out, p);
            }
        }
        n
    }

    /// One `<visual-box>` keyword as `nome.clip`'s code (D925); see the Go
    /// host's `boxCode`.
    fn box_code(text: &str, absent: i32) -> i32 {
        match text.split(',').last().unwrap_or("").trim() {
            "border-box" => clip::cp_border(),
            "padding-box" => clip::cp_padding(),
            "content-box" => clip::cp_content(),
            _ => absent,
        }
    }

    /// One side's padding in LayoutUnits, a percentage's length part only
    /// (D925); see the Go host's `paddingOf`.
    fn padding_of(&mut self, el: i32, side: &str) -> i32 {
        let prop = format!("padding-{}", side);
        let v = self.value(el, &prop);
        if v.contains('%') {
            return match self.length_split(el, &prop, &v) {
                Some((_, add)) => add,
                None => 0,
            };
        }
        self.length_in(el, &prop, &v)
    }

    /// An element's `opacity` as an alpha from 0 to 255 (D918); see the Go
    /// host's `opacityOf`.
    fn opacity_of(&mut self, el: i32) -> i32 {
        if el < 0 || dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
            return 255;
        }
        let v = self.value(el, "opacity").trim().to_string();
        let (text, scale) = match v.strip_suffix('%') {
            Some(p) => (p.to_string(), 0.01),
            None => (v.clone(), 1.0),
        };
        let f = match text.trim().parse::<f64>() {
            Ok(f) => (f * scale).max(0.0).min(1.0),
            Err(_) => return 255,
        };
        (f * 255.0 + 0.5).floor() as i32
    }

    /// `nome.dlbuild`'s image arena -- sixteen cells a box -- from the resolved
    /// images and the cascade. Answers how many boxes it wrote.
    ///
    /// A REPLACED ELEMENT'S CONTENT AND NOT A BACKGROUND IMAGE: `pa_bg_image` is a
    /// LATTICE, and whether a tape carries one command per tile or gains a tiling
    /// command of its own is a decision nothing has forced yet.
    ///
    /// THE ID IS ONE PER ELEMENT WITH AN IMAGE, IN BOX ORDER, and two elements
    /// given one file get two ids -- a stated boundary. A writer embeds one stream
    /// per id, so folding them is worth doing, and `same_image` is the question to
    /// ask; the fold belongs with the writer, which has the stream table.
    pub fn images(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        let mut next = 0;
        port::cells_drop(out, 0);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            let (nw, nh, mut ok) = if el >= 0 {
                self.image_of(el)
            } else {
                (0, 0, false)
            };
            // A HIDDEN IMAGE KEEPS ITS ID and draws nothing (D889).
            if ok && self.hidden(el) {
                next += 1;
                ok = false;
            }
            if !ok {
                port::cells_push(out, -1);
                for _ in 1..dlbuild::im_stride() {
                    port::cells_push(out, 0);
                }
                continue;
            }
            let id = next;
            next += 1;
            // THE NATURAL SIZE IS IN CSS PIXELS AND THE ARENA IS IN LAYOUT UNITS.
            let nw_lu = lu::lu_from_px(nw);
            let nh_lu = lu::lu_from_px(nh);
            let fit = Document::object_fit(&self.value(el, "object-fit"));
            let (fx, lx, px) = self.position_half(el, "object-position", 0);
            let (fy, ly, py) = self.position_half(el, "object-position", 1);
            port::cells_push(out, id);
            port::cells_push(out, nw_lu);
            port::cells_push(out, nh_lu);
            port::cells_push(out, nw_lu);
            port::cells_push(out, nh_lu);
            port::cells_push(out, fit);
            port::cells_push(out, fx);
            port::cells_push(out, lx);
            port::cells_push(out, px);
            port::cells_push(out, fy);
            port::cells_push(out, ly);
            port::cells_push(out, py);
        }
        n
    }

    /// Every element a box shows a picture for, in box order -- the order `images`
    /// assigns ids in, so the nth entry is image id n. ONE LIST FOR BOTH CALLERS:
    /// the display list names a picture by id and the file writes its bytes by id.
    fn image_elements(&mut self, e: &Engine) -> Vec<i32> {
        let n = self.box_count(e);
        let mut out = Vec::new();
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            if el < 0 {
                continue;
            }
            let (_, _, ok) = self.image_of(el);
            if ok {
                out.push(el);
            }
        }
        out
    }

    /// An element's image as a JPEG's bytes, or `None` for one that is not a JPEG.
    fn jpeg_of(&self, el: i32) -> Option<Vec<u8>> {
        match self.images.get(&el).map(|&i| &self.imgs[i]) {
            Some(im) if im.kind == "jpeg" => Some(im.bytes.clone()),
            _ => None,
        }
    }

    /// An element's image as a PNG's bytes, or `None` for one that is not a PNG.
    fn png_of(&self, el: i32) -> Option<Vec<u8>> {
        match self.images.get(&el).map(|&i| &self.imgs[i]) {
            Some(im) if im.kind == "png" => Some(im.bytes.clone()),
            _ => None,
        }
    }

    /// An element's replaced picture as its kind and bytes, or `None`.
    fn picture_of(&self, el: i32) -> Option<(String, Vec<u8>)> {
        match self.images.get(&el).map(|&i| &self.imgs[i]) {
            Some(im) if !im.kind.is_empty() => Some((im.kind.clone(), im.bytes.clone())),
            _ => None,
        }
    }

    /// An element's first `background-image` picture as its kind and bytes, or
    /// `None` -- the same key `image_in` reads.
    /// Every layer of an element's `background-image` with a picture, top
    /// first (D930): its item index, kind and bytes, and natural size. See the
    /// Go host's `bgLayers`.
    fn bg_layers(&mut self, el: i32) -> Vec<(usize, String, Vec<u8>, i32, i32)> {
        let row = self.prop_row("background-image");
        if row == i32::MIN {
            return Vec::new();
        }
        let v = self.value(el, "background-image");
        let mut out = Vec::new();
        let mut m = 0;
        for (k, item) in list_items(&v).iter().enumerate() {
            if !item.contains("url(") && !item.contains("image-set(") {
                continue;
            }
            let (nw, nh, ok) = self.image_in(el, "background-image", m);
            if ok {
                if let Some(im) = self.css_images.get(&(el, row, m, 0)).map(|&i| &self.imgs[i]) {
                    out.push((k, im.kind.clone(), im.bytes.clone(), nw, nh));
                }
            }
            m += 1;
        }
        out
    }

    /// Every element a box paints a background image for, in box order -- the
    /// order `lattices` assigns tile ids in.
    fn bg_image_elements(&mut self, e: &Engine) -> Vec<i32> {
        let n = self.box_count(e);
        let mut out = Vec::new();
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            if el >= 0 && !self.bg_layers(el).is_empty() {
                out.push(el);
            }
        }
        out
    }

    /// One `object-fit` keyword as `nome.objectfit`'s code. ANYTHING UNRECOGNISED
    /// IS `fill`, the initial value.
    fn object_fit(text: &str) -> i32 {
        match text.trim() {
            "contain" => objectfit::of_contain(),
            "cover" => objectfit::of_cover(),
            "none" => objectfit::of_none(),
            "scale-down" => objectfit::of_scale_down(),
            _ => objectfit::of_fill(),
        }
    }

    /// One axis of an `object-position` as `bg_offset`'s triple: from the far edge,
    /// a length, and a percentage in `bg_whole` units.
    ///
    /// `50% 50%` IS THE INITIAL VALUE, which is why an unreadable one is a HALF and
    /// not a nought: a picture nobody positioned is centred. And only the
    /// two-value form is read -- the three- and four-value forms are what the `far`
    /// cell exists for and a stated gap.
    fn position_half(&mut self, el: i32, property: &str, axis: usize)
                     -> (i32, i32, i32) {
        let t = self.position_axes(el, property);
        (t[axis][0], t[axis][1], t[axis][2])
    }

    /// css-backgrounds-3 §2.6's `<bg-position>`, both axes (D928); see the Go
    /// host's `positionAxes`.
    fn position_axes(&mut self, el: i32, property: &str) -> [[i32; 3]; 2] {
        let v = self.value(el, property);
        let item = layer_item(&list_items(&v), 0);
        self.position_axes_of(el, property, &item)
    }

    /// `position_axes` over one layer's item of the list (D930).
    fn position_axes_of(&mut self, el: i32, property: &str, text: &str) -> [[i32; 3]; 2] {
        let half = background::bg_whole() / 2;
        let whole = background::bg_whole();
        let parts: Vec<String> = text.split_whitespace().map(|t| t.to_string()).collect();
        let horiz = |t: &str| t == "left" || t == "right";
        let vert = |t: &str| t == "top" || t == "bottom";
        let kw = |t: &str| horiz(t) || vert(t) || t == "center";
        let centre = [[0, 0, half], [0, 0, half]];
        // AN OFFSET IS A LENGTH OR A PERCENTAGE, in the element's own context.
        let mut off = |me: &mut Self, t: &str| -> (i32, i32) {
            if let Some(num) = t.strip_suffix('%') {
                return match num.parse::<f64>() {
                    Ok(v) => (0, (v * whole as f64 / 100.0) as i32),
                    Err(_) => (0, 0),
                };
            }
            (me.length_in(el, property, t), 0)
        };
        let mut axis = |me: &mut Self, k: &str, o: &str| -> [i32; 3] {
            match k {
                "center" => [0, 0, half],
                "left" | "top" | "right" | "bottom" => {
                    let far = if k == "right" || k == "bottom" { 1 } else { 0 };
                    if o.is_empty() {
                        [far, 0, 0]
                    } else {
                        let (l, p) = off(me, o);
                        [far, l, p]
                    }
                }
                _ => {
                    let (l, p) = off(me, k);
                    [0, l, p]
                }
            }
        };
        match parts.len() {
            0 => return centre,
            1 => {
                if vert(&parts[0]) {
                    return [[0, 0, half], axis(self, &parts[0], "")];
                }
                return [axis(self, &parts[0], ""), [0, 0, half]];
            }
            2 => {
                let (mut a, mut b) = (parts[0].clone(), parts[1].clone());
                if kw(&a) && kw(&b) && (vert(&a) || horiz(&b)) {
                    std::mem::swap(&mut a, &mut b);
                }
                return [axis(self, &a, ""), axis(self, &b, "")];
            }
            _ => {}
        }
        // THREE OR FOUR: each keyword takes the offset after it, if one follows.
        let (mut xs, mut ys) = ((String::new(), String::new()), (String::new(), String::new()));
        let mut centres: Vec<String> = Vec::new();
        let mut i = 0;
        while i < parts.len() {
            let k = parts[i].clone();
            let mut o = String::new();
            if i + 1 < parts.len() && !kw(&parts[i + 1]) {
                o = parts[i + 1].clone();
                i += 1;
            }
            if horiz(&k) {
                xs = (k, o);
            } else if vert(&k) {
                ys = (k, o);
            } else {
                centres.push(k);
            }
            i += 1;
        }
        for c in centres {
            if xs.0.is_empty() {
                xs = (c, String::new());
            } else if ys.0.is_empty() {
                ys = (c, String::new());
            }
        }
        if xs.0.is_empty() || ys.0.is_empty() {
            return centre;
        }
        [axis(self, &xs.0, &xs.1), axis(self, &ys.0, &ys.1)]
    }

    /// `nome.dlbuild`'s background-image arena -- eighteen cells a box, the
    /// specified values `db-lattice` asks `bg_layer` with (D925). Answers how
    /// many boxes it wrote.
    ///
    /// ONE LAYER AND NOT §2.1's LIST, which is a stated leaf: a comma list wants a
    /// run per box with an index, which is `tx_*`'s shape.
    pub fn lattices(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        let mut next = 0;
        port::cells_drop(out, 0);
        // THE LAYERS UNDER EACH BOX'S TOP ONE (D930); see the Go host.
        let mut under: Vec<Vec<i32>> = Vec::new();
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            let layers = if el >= 0 { self.bg_layers(el) } else { Vec::new() };
            if layers.is_empty() {
                port::cells_push(out, -1);
                for _ in 1..dlbuild::bi_stride() {
                    port::cells_push(out, 0);
                }
                continue;
            }
            let sizes = list_items(&self.value(el, "background-size"));
            let repeats = list_items(&self.value(el, "background-repeat"));
            let positions = list_items(&self.value(el, "background-position"));
            let origins = list_items(&self.value(el, "background-origin"));
            let clips = list_items(&self.value(el, "background-clip"));
            for (j, ly) in layers.iter().enumerate() {
                let id = next;
                next += 1;
                let k = ly.0;
                let nw_lu = lu::lu_from_px(ly.3);
                let nh_lu = lu::lu_from_px(ly.4);
                let size = layer_item(&sizes, k);
                let (kx, vx) = self.bg_size_half(el, &size, 0);
                let (ky, vy) = self.bg_size_half(el, &size, 1);
                let repeat = layer_item(&repeats, k);
                let rx = Document::bg_repeat_half(&repeat, 0);
                let ry = Document::bg_repeat_half(&repeat, 1);
                let pos = self.position_axes_of(el, "background-position",
                                                &layer_item(&positions, k));
                let mut link = 0;
                if j + 1 < layers.len() {
                    link = n + under.len() as i32 + 1;
                    if j > 0 {
                        link += 1;
                    }
                }
                let row = vec![id, nw_lu, nh_lu, nw_lu, nh_lu, kx, vx, ky, vy, rx, ry,
                               pos[0][0], pos[0][1], pos[0][2], pos[1][0], pos[1][1],
                               pos[1][2],
                               Document::box_code(&layer_item(&origins, k), clip::cp_padding()),
                               Document::box_code(&layer_item(&clips, k), clip::cp_border()),
                               link];
                if j == 0 {
                    for v in row {
                        port::cells_push(out, v);
                    }
                } else {
                    under.push(row);
                }
            }
        }
        for row in under {
            for v in row {
                port::cells_push(out, v);
            }
        }
        n
    }

    /// One axis of `background-size` as `bg_layer`'s kind and value. `auto auto` is
    /// the initial value, and `cover`/`contain` answer for BOTH axes -- which is
    /// why they are a kind rather than a size.
    fn bg_size_half(&mut self, el: i32, text: &str, axis: usize) -> (i32, i32) {
        let t = text.trim().to_string();
        if t == "cover" {
            return (background::bg_cover(), 0);
        }
        if t == "contain" {
            return (background::bg_contain(), 0);
        }
        let parts: Vec<&str> = t.split_whitespace().collect();
        if parts.is_empty() {
            return (background::bg_auto(), 0);
        }
        // ONE VALUE SIZES THE FIRST AXIS AND LEAVES THE SECOND `auto`, which §2.9
        // says outright -- not "the same value twice".
        if parts.len() == 1 && axis == 1 {
            return (background::bg_auto(), 0);
        }
        let at = if parts.len() == 1 { 0 } else { axis };
        if at >= parts.len() {
            return (background::bg_auto(), 0);
        }
        let p = parts[at];
        if p == "auto" {
            return (background::bg_auto(), 0);
        }
        if let Some(num) = p.strip_suffix('%') {
            if let Ok(v) = num.parse::<f64>() {
                return (background::bg_percent(),
                        (v * background::bg_whole() as f64 / 100.0) as i32);
            }
            return (background::bg_auto(), 0);
        }
        let l = self.length_in(el, "background-size", p);
        (background::bg_length(), l)
    }

    /// One axis of `background-repeat`. `repeat` is the initial value, and
    /// `repeat-x`/`repeat-y` are the two-value form written as one word.
    fn bg_repeat_half(text: &str, axis: usize) -> i32 {
        let t = text.trim();
        if t == "repeat-x" {
            return if axis == 0 {
                background::bg_repeat()
            } else {
                background::bg_no_repeat()
            };
        }
        if t == "repeat-y" {
            return if axis == 0 {
                background::bg_no_repeat()
            } else {
                background::bg_repeat()
            };
        }
        let parts: Vec<&str> = t.split_whitespace().collect();
        if parts.is_empty() {
            return background::bg_repeat();
        }
        let at = if parts.len() == 1 { 0 } else { axis };
        if at >= parts.len() {
            return background::bg_repeat();
        }
        match parts[at] {
            "no-repeat" => background::bg_no_repeat(),
            "space" => background::bg_space(),
            "round" => background::bg_round(),
            _ => background::bg_repeat(),
        }
    }

    /// `nome.dlbuild`'s border arena -- four sides a box and four cells a side,
    /// the width, the style, the colour space and the word -- from the cascade.
    /// Answers how many boxes it wrote.
    ///
    /// THE SIDES ARE PHYSICAL AND NOT LOGICAL, which is the opposite of what
    /// `layout_facts` asks for and is the one thing to get right here: block
    /// layout wants `border-block-start`, because it ADDS an edge along an axis,
    /// and a painter wants `border-top`, because `bd_side`'s trapezium is a shape
    /// on the page whose corners are cut by the sides that touch them.
    ///
    /// AND A STYLE OF `none` OR `hidden` ZEROES THE WIDTH. css-backgrounds-3
    /// §3.2 says the used width of such a side is nought, and that reaches beyond
    /// the band itself: `bd_side` cuts the TOP band's ends by the left and right
    /// widths, so a `none` side that kept its width would mitre the top against a
    /// band that is not there.
    pub fn borders(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        port::cells_drop(out, 0);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            // AND A FIFTH SIDE, the COLUMN RULE (D1012).
            for side in ["border-top", "border-right", "border-bottom", "border-left",
                         "column-rule"] {
                let mut width = 0;
                let mut style = border::bd_none();
                let mut space = dlbuild::bg_none();
                let mut word = 0;
                if el >= 0 && !self.hidden(el) {
                    style = Document::border_style(
                        &self.value(el, &format!("{}-style", side)));
                    width = self.line_width(el, side);
                    if let Some(w) = self.colour_of(
                            el, &format!("{}-color", side)) {
                        space = displaylist::dl_srgb();
                        word = w;
                    }
                }
                port::cells_push(out, width);
                port::cells_push(out, style);
                port::cells_push(out, space);
                port::cells_push(out, word);
            }
        }
        n
    }

    /// `nome.dlbuild`'s radii arena (D924); see the Go host's `Radii`.
    pub fn radii(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let n = self.box_count(e);
        port::cells_drop(out, 0);
        for b in 0..n {
            let el = self.box_at(e, b, boxtree::bf_el());
            for c in ["top-left", "top-right", "bottom-right", "bottom-left"] {
                let prop = format!("border-{}-radius", c);
                let mut vals: Vec<String> = Vec::new();
                if el >= 0 && !self.hidden(el) {
                    vals = self.value(el, &prop).split_whitespace()
                        .map(|t| t.to_string()).collect();
                }
                if vals.len() == 1 {
                    let v = vals[0].clone();
                    vals.push(v);
                }
                for k in 0..2 {
                    let mut kind = radius::rd_length();
                    let mut value = 0;
                    if vals.len() == 2 {
                        let t = vals[k].clone();
                        if let Some(num) = t.strip_suffix('%') {
                            if let Ok(f) = num.parse::<f64>() {
                                if f > 0.0 {
                                    kind = radius::rd_percent();
                                    value = (f * 100.0).round() as i32;
                                }
                            }
                        } else {
                            let v = self.length_in(el, &prop, &t);
                            if v > 0 {
                                value = v;
                            }
                        }
                    }
                    port::cells_push(out, kind);
                    port::cells_push(out, value);
                }
            }
        }
        n
    }

    /// One `border-*-style` keyword as `nome.border`'s code. ANYTHING
    /// UNRECOGNISED IS `none`, which is the initial value and the safe
    /// direction: a keyword this does not know must not paint.
    /// The computed `border-<side>-width` (D920); see the Go host's
    /// `borderWidth`.
    fn border_width(&mut self, el: i32, side: &str) -> i32 {
        self.line_width(el, &format!("border-{}", side))
    }

    /// `<prefix>-width` computed against `<prefix>-style`: a border side's or
    /// a column rule's (D1012); see the Go host's `lineWidth`.
    fn line_width(&mut self, el: i32, prefix: &str) -> i32 {
        let prop = format!("{}-width", prefix);
        let v = self.value(el, &prop).trim().to_string();
        let v = match v.as_str() {
            "thin" => "1px".to_string(),
            "medium" => "3px".to_string(),
            "thick" => "5px".to_string(),
            _ => v,
        };
        let style = Document::border_style(
            &self.value(el, &format!("{}-style", prefix)));
        border::bd_computed_width(style, self.length_in(el, &prop, &v))
    }

    fn border_style(text: &str) -> i32 {
        match text.trim() {
            "hidden" => border::bd_hidden(),
            "dotted" => border::bd_dotted(),
            "dashed" => border::bd_dashed(),
            "solid" => border::bd_solid(),
            "double" => border::bd_double(),
            "groove" => border::bd_groove(),
            "ridge" => border::bd_ridge(),
            "inset" => border::bd_inset(),
            "outset" => border::bd_outset(),
            _ => border::bd_none(),
        }
    }

    /// One computed colour as `0xAARRGGBB`, or none.
    ///
    /// `currentcolor` IS RESOLVED, and it has to be: it is the INITIAL value of
    /// `border-*-color`, so a border that reported no colour for it would be a
    /// border that almost never painted. The lookup is the element's own `color`,
    /// ONCE -- a `color` that computed to `currentcolor` again would be a cascade
    /// that had not resolved it.
    fn colour_of(&mut self, el: i32, property: &str) -> Option<i32> {
        if !self.value(el, property).trim().is_empty()
            && self.colour_kind(el, property) == cssvalues::ck_current() {
            return self.colour_word(el, "color");
        }
        self.colour_word(el, property)
    }

    /// What `parse_color` makes of one property's value, and nothing more.
    fn colour_kind(&mut self, el: i32, property: &str) -> i32 {
        let t = self.value(el, property).trim().to_string();
        if t.is_empty() {
            return cssvalues::ck_none();
        }
        let b = t.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let mut out = port::Cells::new();
        let mut prog = port::Cells::new();
        let mut ops = port::Cells::new();
        let mut stack = port::Cells::new();
        let mut ctx = port::Cells::new();
        cssvalues::parse_color(&mut out, &mut prog, &mut ops, &mut stack,
                               &mut ctx, &b, &mut toks)
    }

    /// One property's value as a word, with no `currentcolor` step.
    fn colour_word(&mut self, el: i32, property: &str) -> Option<i32> {
        let t = self.value(el, property).trim().to_string();
        if t.is_empty() {
            return None;
        }
        let b = t.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let mut out = port::Cells::new();
        let mut prog = port::Cells::new();
        let mut ops = port::Cells::new();
        let mut stack = port::Cells::new();
        let mut ctx = port::Cells::new();
        if cssvalues::parse_color(&mut out, &mut prog, &mut ops, &mut stack,
                                  &mut ctx, &b, &mut toks) != cssvalues::ck_rgba() {
            return None;
        }
        if port::cells_len(&mut out) < 4 {
            return None;
        }
        let r = port::cells_at(&mut out, 0);
        let g = port::cells_at(&mut out, 1);
        let bl = port::cells_at(&mut out, 2);
        // ALPHA ARRIVES AT `alpha_one` AND LEAVES AS A BYTE, which is a narrowing
        // that has to happen somewhere: the word is four bytes and the parser's
        // alpha is a fixed-point fraction, so the scale is named rather than
        // assumed equal.
        let mut a = port::cells_at(&mut out, 3) * 255 / cssvalues::alpha_one();
        if a <= 0 {
            return None;
        }
        if a > 255 {
            a = 255;
        }
        Some(a << 24 | r << 16 | g << 8 | bl)
    }

    /// How many boxes the tree has.
    pub fn box_count(&mut self, e: &Engine) -> i32 {
        self.box_tree(e);
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = boxtree::bx_count(&mut boxes);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// One field of one box -- `boxtree::bf_*` names them. A box's children are a
    /// CONTIGUOUS RUN in the kid arena, which `bf_first` and `bf_count` address.
    pub fn box_at(&mut self, e: &Engine, box_: i32, field: i32) -> i32 {
        self.box_tree(e);
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let v = boxtree::bx_at(&mut boxes, box_, field);
        self.boxes = Some((boxes, kids, root));
        v
    }

    /// The `i`th child of a box, by its position in that run.
    pub fn box_kid(&mut self, e: &Engine, box_: i32, i: i32) -> i32 {
        let first = self.box_at(e, box_, boxtree::bf_first());
        let (boxes, mut kids, root) = self.boxes.take().unwrap();
        let v = port::cells_at(&mut kids, first + i);
        self.boxes = Some((boxes, kids, root));
        v
    }

    pub fn generated(&mut self, e: &Engine) -> port::Cells {
        if let Some(p) = &self.pgen {
            return p.clone();
        }
        let mut pgen = port::Cells::new();
        let els = self.elements();
        let mut max = 0;
        for el in els.iter() {
            if *el > max {
                max = *el;
            }
        }
        // ONE ROW PER NODE UP TO THE LAST ELEMENT, and `ot-none` in every cell
        // -- which is what a node past the end reads, so a row nobody filled is
        // a node with no generated content.
        for _ in 0..=max {
            for _ in 0..boxtree::pg_stride() {
                port::cells_push(&mut pgen, display::ot_none());
            }
        }
        for el in els {
            // THE ELEMENT'S OWN CONTENT FIRST, although its slot is the third
            // (D780): `contents` may be used once per element and the order is
            // element, `::before`, `::after`, so whether a pseudo-element MAY
            // claim the descendants is an answer both of them need first. An
            // element's own content REPLACES its children (D736).
            let mut free = !self.generate_self(e, &mut pgen, el);
            if self.generate(e, &mut pgen, el, boxtree::pg_before(), "before",
                             free) {
                free = false;
            }
            self.generate(e, &mut pgen, el, boxtree::pg_after(), "after", free);
            // AND THE MARKER, whose content is the first of §3.2's four
            // ordered conditions.
            self.generate_marker(e, &mut pgen, el);
        }
        self.pgen = Some(pgen.clone());
        pgen
    }

    /// An element's own `content`: its descendants, nothing at all, or the
    /// characters it names.
    /// AND IT ANSWERS WHETHER THE ELEMENT KEPT ITS DESCENDANTS, which is what
    /// a pseudo-element has to know before it may claim them (D780).
    fn generate_self(&mut self, _e: &Engine, pgen: &mut port::Cells,
                     el: i32) -> bool {
        // AND NOTHING DECLARED IS `normal` AND NOT THE EMPTY STRING, which is
        // why there is no guard for one: `value` answers the INITIAL value when
        // nothing declared the property (D780).
        let text = self.value(el, "content").trim().to_string();
        let tb = text.into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &tb);
        let n = port::cells_len(&mut toks);
        let base = el * boxtree::pg_stride()
            + boxtree::pg_self() * boxtree::pg_size();
        let kind = contentlist::cl_value(&tb, &mut toks, 0, n);
        if kind == contentlist::cl_none() {
            port::cells_set(pgen, base, boxtree::pg_empty());
            return false;
        }
        if kind == contentlist::cl_list() {
            // AND `contents` IS THE DESCENDANTS, which is `pg-keeps` and not a
            // text box with no characters in it -- the Go half's comment is
            // the argument.
            if holds_contents(&tb, &mut toks, n) {
                return true;
            }
            // AND THE PSEUDO IS 0, BECAUSE THIS IS THE ELEMENT'S OWN
            // `content` (D736) and not a pseudo-element's.
            let node = self.content_node(&tb, &mut toks, n, el,
                                         content_row(), 0);
            port::cells_set(pgen, base, boxtree::pg_text());
            port::cells_set(pgen, base + 2, node + 1);
            return false;
        }
        // `normal` ON AN ELEMENT IS `contents`, which is the default and is
        // zero: nothing to write.
        true
    }

    /// The `::marker`'s content, which is §3.2's FIRST TWO conditions: its own
    /// `content` value, and failing that the marker image. The Go half's
    /// comments are the argument for the order, for why `none` stops here, and
    /// for the space that follows the image (D749, D778).
    fn generate_marker(&mut self, e: &Engine, pgen: &mut port::Cells, el: i32) {
        let base = el * boxtree::pg_stride()
            + boxtree::pg_marker() * boxtree::pg_size();
        let text = self.pseudo_winner(e, el, "marker", "content")
            .trim().to_string();
        let tb = text.clone().into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &tb);
        let n = port::cells_len(&mut toks);
        let kind = if text.is_empty() {
            contentlist::cl_normal()
        } else {
            contentlist::cl_value(&tb, &mut toks, 0, n)
        };
        if kind == contentlist::cl_list() {
            let node = self.content_node(&tb, &mut toks, n, el, content_row(),
                                         selectors::ps_marker());
            port::cells_set(pgen, base, marker::mk_content() + 1);
            port::cells_set(pgen, base + 2, node + 1);
            return;
        }
        // `none` IS NOT `normal` AND STOPS HERE: it is still condition ONE, and
        // what it means -- a marker box with no contents -- is a different
        // answer from every one of the other three.
        if kind != contentlist::cl_normal() {
            return;
        }
        // THE ::marker'S OWN `list-style-image`, WHICH IS THE ELEMENT'S: §3.3
        // asks about `the element` and the ::marker INHERITS the property, so
        // the two are the same value unless the ::marker declared one of its
        // own -- and `image_of_row` falls back to the element's key, which is
        // where the resolve phase filed an inherited value.
        let node = self.image_node(el, propname::row_list_style_image(),
                                   selectors::ps_marker(), 0);
        if node < 0 {
            // AND §3.2'S THIRD CONDITION IS THE MARKER STRING (D862).
            self.marker_string(pgen, el, base);
            return;
        }
        port::cells_set(pgen, base, marker::mk_image() + 1);
        port::cells_set(pgen, base + 2, node + 1);
        // AND THE SPACE IS A SECOND NODE (D749), which is §3.2's own `followed
        // by a text run consisting of a single space (U+0020 SPACE)`.
        // `mk-space-cp` is the code point, so the character is kin's -- and it
        // is CHAINED to the image (D779), which is the same list every other
        // slot holds.
        let start = port::cells_len(&mut self.text);
        port::cells_push(&mut self.text, marker::mk_space_cp());
        let span = port::cells_len(&mut self.text) - start;
        let space = dom::new_node(&mut self.nodes, dom::nk_text(), start, span);
        dom::node_put(&mut self.nodes, node, dom::nf_next(), space);
    }

    /// A content list resolved into NODES, and the FIRST of them -- the rest
    /// follow it by `nf-next`, which is the chain a `pgen` cell names (D779).
    ///
    /// ONE NODE PER RUN OF STRINGS AND ONE PER IMAGE, and the Go half's comment
    /// is the argument for each of the four rules: consecutive strings are one
    /// text run, an image item is an ELEMENT node (D737), an item this build
    /// cannot resolve contributes nothing and closes no run, and the image
    /// INDEX is the resolve phase's -- so an `<image>` that names no url takes
    /// no key.
    /// `text-align` as `pa_line_offset`'s logical code, `left` and `right`
    /// resolved against the direction, and whether that is right to left
    /// (D866).
    fn text_align(&mut self, el: i32) -> (i32, i32) {
        let rtl = if self.value(el, "direction").trim() == "rtl" { 1 } else { 0 };
        let a = match self.value(el, "text-align").trim() {
            "end" => lines::ln_end(),
            "center" => lines::ln_center(),
            "justify" => lines::ln_justify(),
            "left" if rtl == 1 => lines::ln_end(),
            "right" if rtl == 0 => lines::ln_end(),
            _ => lines::ln_start(),
        };
        (a, rtl)
    }

    /// `white-space` as `pa_white_space`'s mode, read from its two longhands:
    /// the cascade expands the shorthand into them (D869).
    /// `nome.linebox`'s arena, one seven-cell row per box (D896); see the Go
    /// host's `lineMetrics`.
    fn line_metrics(&mut self, e: &Engine, n: i32, fs: &mut FaceSet,
                    model: &mut port::Cells) -> port::Cells {
        let mut out = port::Cells::new();
        let have = self.face_count() > 0;
        // EACH BOX'S CHAIN PARENT (D935); see the Go host.
        let mut parents = port::Cells::new();
        {
            let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
            para::pa_metric_parents(&mut boxes, &mut kids, &mut self.nodes, &mut parents);
            self.boxes = Some((boxes, kids, root));
        }
        // AND EACH BOX'S ANCESTOR ELEMENT, for a box with none of its own
        // (found in D1005): `pa_line_boxes` reads row `box` as the STRUT --
        // "the paragraph box's own metrics", §10.8 -- so an anonymous
        // block's row must take the enclosing element's, not nought
        // throughout.
        let box_parent = self.box_parents(e);
        for b in 0..n {
            let mut el = self.box_at(e, b, boxtree::bf_el());
            if el < 0 {
                el = self.ancestor_el(e, &box_parent, b);
            }
            if el >= 0 && dom::node_at(&mut self.nodes, el, dom::nf_kind()) == dom::nk_text() {
                el = dom::node_at(&mut self.nodes, el, dom::nf_parent());
            }
            // THE BOX'S OWN FACE (D898).
            let (face, upem) = if have && el >= 0 {
                let f = self.face_of(fs, el) as usize;
                let face = self.face_bytes(f);
                let upem = metrics::units_per_em(&face);
                (face, upem)
            } else {
                (Vec::new(), 0)
            };
            let (mut asc, mut desc, mut lh, mut xh) = (0, 0, 0, 0);
            let (mut align, mut shift) = (linebox::lb_baseline(), 0);
            if el >= 0 && have && upem > 0 {
                let size = self.font_size_of(el);
                if size > 0 {
                    asc = lu::lu_scale(metrics::hhea_ascender(&face), size, upem);
                    desc = lu::lu_scale(-metrics::hhea_descender(&face), size, upem);
                    // THE X-HEIGHT `middle` centres on (D900), or half an em.
                    xh = size / 2;
                    let x = metrics::x_height(&face);
                    if x > 0 {
                        xh = lu::lu_scale(x, size, upem);
                    }
                }
                lh = self.line_height_of(el);
                if lh <= 0 {
                    lh = asc + desc;
                }
                let (a, s) = self.vertical_align(el, size, lh);
                align = a;
                shift = s;
                // AND THE FONT'S OWN SCRIPT OFFSETS (D934).
                if align == linebox::lb_sub() {
                    shift = linebox::lb_script_shift_font(align, size,
                        metrics::subscript_y_offset(&face), upem);
                } else if align == linebox::lb_super() {
                    shift = linebox::lb_script_shift_font(align, size,
                        metrics::superscript_y_offset(&face), upem);
                }
            }
            // AN ATOMIC INLINE WITH A SIZE IS ITS MARGIN BOX (D927); see the Go
            // host's `lineMetrics`.
            if el >= 0 {
                let (mut boxes, kids, root) = self.boxes.take().unwrap();
                let atomic = para::pa_atomic_box(&mut boxes, b);
                self.boxes = Some((boxes, kids, root));
                // NOT A FLOAT'S (P3.13 inline floats S3): its placeholder
                // sits on the line with no advance and must not make it a
                // picture's height tall, so its row keeps its font's -- the
                // strut of its own lines.
                if atomic == 1 && blocklayout::bm_at(model, b, blocklayout::bm_float()) == 0
                    && self.image_of(el).2
                {
                    let bs = blocklayout::bm_at(model, b, blocklayout::bm_block_size());
                    if sizing::sz_is_auto(bs) == 0 {
                        let hgt = bs
                            + blocklayout::bm_at(model, b, blocklayout::bm_edges_block_start())
                            + blocklayout::bm_at(model, b, blocklayout::bm_edges_block_end())
                            + blocklayout::bm_at(model, b, blocklayout::bm_margin_block_start())
                            + blocklayout::bm_at(model, b, blocklayout::bm_margin_block_end());
                        asc = linebox::lb_atomic_ascent(hgt, 0, 0, 1);
                        desc = linebox::lb_atomic_descent(hgt, 0, 0, 1);
                        lh = hgt;
                    }
                }
            }
            // THE PARENT IS THE STRUT; the Go host's comment has the rest.
            let mp = para::pa_metric_parent(&mut parents, b);
            for v in [asc, desc, lh, align, shift, mp, xh] {
                port::cells_push(&mut out, v);
            }
        }
        out
    }

    /// `vertical-align` as `nome.linebox`'s keyword and shift (D900); see the
    /// Go host's `verticalAlign`.
    fn vertical_align(&mut self, el: i32, size: i32, lh: i32) -> (i32, i32) {
        let v = self.value(el, "vertical-align").trim().to_string();
        match v.as_str() {
            "" | "baseline" => return (linebox::lb_baseline(), 0),
            "sub" => return (linebox::lb_sub(),
                             linebox::lb_script_shift(linebox::lb_sub(), size)),
            "super" => return (linebox::lb_super(),
                               linebox::lb_script_shift(linebox::lb_super(), size)),
            "text-top" => return (linebox::lb_text_top(), 0),
            "text-bottom" => return (linebox::lb_text_bottom(), 0),
            "middle" => return (linebox::lb_middle(), 0),
            "top" => return (linebox::lb_top(), 0),
            "bottom" => return (linebox::lb_bottom(), 0),
            _ => {}
        }
        if let Some(p) = v.strip_suffix('%') {
            return match p.trim().parse::<f64>() {
                Ok(f) => (linebox::lb_length(), (lh as f64 * f / 100.0) as i32),
                Err(_) => (linebox::lb_baseline(), 0),
            };
        }
        (linebox::lb_length(), self.length_in(el, "vertical-align", &v))
    }

    /// The document's faces as `fp-describe` rows (D898).
    fn face_set(&mut self) -> FaceSet {
        let mut fs = FaceSet {
            faces: port::Cells::new(),
            names: port::Cells::new(),
            text: port::Cells::new(),
            memo: HashMap::new(),
            weights: HashMap::new(),
            drawing: HashMap::new(),
            ranges: Vec::new(),
        };
        for f in &self.faces {
            let b = f.descr.as_bytes().to_vec();
            let mut toks = port::Cells::new();
            csstokens::css_tokenize(&mut toks, &b);
            fontpick::fp_describe(&b, &mut toks, &mut fs.faces, &mut fs.names,
                                  &mut fs.text, &mut port::Cells::new(),
                                  &mut port::Cells::new());
            let mut r = port::Cells::new();
            fontpick::fp_range_of(&b, &mut toks, &mut r);
            fs.ranges.push(r);
        }
        fs
    }

    /// The face an element's text is drawn in (D898); see the Go host's
    /// `faceOf`.
    fn face_of(&mut self, fs: &mut FaceSet, el: i32) -> i32 {
        if let Some(f) = fs.memo.get(&el) {
            return *f;
        }
        let text = format!("{};{};{};{}", self.value(el, "font-family"),
                           self.value(el, "font-weight"),
                           self.value(el, "font-style"),
                           self.value(el, "font-stretch"));
        let b = text.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let parent = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        let inherited = self.weight_of(fs, parent);
        let mut f = fontpick::fp_choose(&b, &mut toks, &mut fs.faces,
                                        &mut fs.names, &mut fs.text,
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(), 0, inherited,
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new(),
                                        &mut port::Cells::new());
        if f < 0 {
            f = 0;
        }
        fs.memo.insert(el, f);
        f
    }

    /// An element's COMPUTED `font-size` in LayoutUnits (D901); see the Go
    /// host's `fontSizeOf`. The element a declaration was written on is its
    /// style row's `vf-el`.
    fn font_size_of(&mut self, el: i32) -> i32 {
        let root = self.cfg.root_font_size;
        if el < 0 || dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
            return root;
        }
        if let Some(v) = self.fsizes.get(&el) {
            return *v;
        }
        let mut size = root;
        let row = self.prop_row("font-size");
        if row != i32::MIN {
            let r = self.resolved(el, row, 0);
            if !r.initial {
                let at = if r.row >= 0 {
                    computed::sv_at(&mut self.style, r.row, computed::vf_el())
                } else {
                    el
                };
                if at >= 0 && at != el {
                    size = self.font_size_of(at);
                } else {
                    let parent = dom::node_at(&mut self.nodes, el, dom::nf_parent());
                    let base = self.font_size_of(parent);
                    size = base;
                    let b = r.text.trim().as_bytes().to_vec();
                    let mut toks = port::Cells::new();
                    csstokens::css_tokenize(&mut toks, &b);
                    let n = port::cells_len(&toks);
                    let px = cssvalues::abs_font_size(&b, &mut toks, 0, n, base, root);
                    if px >= 0 {
                        size = px;
                    } else {
                        let mut ctx = port::Cells::new();
                        cssvalues::ctx_fill(&mut ctx, base, root, 0, 0, 0, 0,
                                            self.cfg.viewport_width,
                                            self.cfg.viewport_height, 0);
                        port::cells_set(&mut ctx, cssvalues::cx_basis(), base);
                        port::cells_set(&mut ctx, cssvalues::cx_basis_ok(), 1);
                        let mut stack = port::Cells::new();
                        if cssvalues::abs_length(&mut port::Cells::new(),
                                                 &mut port::Cells::new(), &mut stack,
                                                 &mut ctx, &b, &mut toks, 0, n)
                            == cssvalues::ev_length()
                        {
                            size = cssvalues::math_value(&mut stack);
                        }
                    }
                }
            }
        }
        self.fsizes.insert(el, size);
        size
    }

    /// The element a property's winning declaration was written on (D902);
    /// see the Go host's `writerOf`.
    fn writer_of(&mut self, el: i32, prop: &str) -> i32 {
        if el < 0 {
            return el;
        }
        let row = self.prop_row(prop);
        if row == i32::MIN {
            return el;
        }
        let r = self.resolved(el, row, 0);
        if r.initial || r.row < 0 {
            return el;
        }
        let at = computed::sv_at(&mut self.style, r.row, computed::vf_el());
        if at >= 0 { at } else { el }
    }

    /// One of an element's lengths with `em` its writer's font size (D902);
    /// see the Go host's `lengthIn`.
    fn length_in(&mut self, el: i32, prop: &str, text: &str) -> i32 {
        if text.trim().is_empty() {
            return 0;
        }
        let at = self.writer_of(el, prop);
        let em = self.font_size_of(at);
        let mut ctx = port::Cells::new();
        cssvalues::ctx_fill(&mut ctx, em, self.cfg.root_font_size, 0, 0, 0, 0,
                            self.cfg.viewport_width, self.cfg.viewport_height, 0);
        self.length_with(&mut ctx, text)
    }

    /// A property's percentage and what a `calc()` adds to it (D907); see the
    /// Go host's `pctOrSplit`.
    fn pct_or_split(&mut self, el: i32, prop: &str) -> Option<(i32, i32)> {
        let v = self.value(el, prop).trim().to_string();
        let p = sizing::sz_pct_of(v.as_bytes());
        if p != sizing::sz_auto() {
            return Some((p, 0));
        }
        if !v.contains('%') {
            return None;
        }
        self.length_split(el, prop, &v)
    }

    /// A length with a percentage in it, split for layout (D906); see the Go
    /// host's `lengthSplit`.
    fn length_split(&mut self, el: i32, prop: &str, text: &str) -> Option<(i32, i32)> {
        let b = text.trim().as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let at = self.writer_of(el, prop);
        let em = self.font_size_of(at);
        let mut ctx = port::Cells::new();
        cssvalues::ctx_fill(&mut ctx, em, self.cfg.root_font_size, 0, 0, 0, 0,
                            self.cfg.viewport_width, self.cfg.viewport_height, 0);
        let mut out = port::Cells::new();
        let n = port::cells_len(&toks);
        if cssvalues::abs_length_split(&mut port::Cells::new(), &mut port::Cells::new(),
                                       &mut port::Cells::new(), &mut ctx, &b, &mut toks,
                                       0, n, &mut out) != 1 {
            return None;
        }
        Some((port::cells_at(&out, 0), port::cells_at(&out, 1)))
    }

    /// An element's used `line-height`, or nought for `normal` (D902); see
    /// the Go host's `lineHeightOf`.
    fn line_height_of(&mut self, el: i32) -> i32 {
        let t = self.value(el, "line-height").trim().to_string();
        if t.is_empty() || t == "normal" {
            return 0;
        }
        if let Ok(v) = t.parse::<f64>() {
            return (v * self.font_size_of(el) as f64 + 0.5).floor() as i32;
        }
        if let Some(p) = t.strip_suffix('%') {
            return match p.trim().parse::<f64>() {
                Ok(v) => {
                    let at = self.writer_of(el, "line-height");
                    (v * self.font_size_of(at) as f64 / 100.0 + 0.5).floor() as i32
                }
                Err(_) => 0,
            };
        }
        self.length_in(el, "line-height", &t)
    }

    /// Whether face `j` can draw `cp` (D916); see the Go host's `covers`.
    fn covers(&mut self, fs: &mut FaceSet, j: i32, cp: i32) -> bool {
        if j < 0 || j as usize >= fs.ranges.len() {
            return false;
        }
        let fb = self.face_bytes(j as usize);
        if cmap::glyph_for(&fb, cp) <= 0 {
            return false;
        }
        let r = &mut fs.ranges[j as usize];
        urange::ur_count(r) == 0 || urange::ur_covers(r, cp) == 1
    }

    /// The face that draws `cp` for `el` when its own cannot (D915); see the
    /// Go host's `faceDrawing`.
    fn face_drawing(&mut self, fs: &mut FaceSet, el: i32, cp: i32) -> i32 {
        if let Some(f) = fs.drawing.get(&(el, cp)) {
            return *f;
        }
        let mut has = port::Cells::new();
        for j in 0..self.face_count() {
            let v = if self.covers(fs, j as i32, cp) { 1 } else { 0 };
            port::cells_push(&mut has, v);
        }
        let text = format!("{};{};{};{}", self.value(el, "font-family"),
                           self.value(el, "font-weight"),
                           self.value(el, "font-style"),
                           self.value(el, "font-stretch"));
        let b = text.as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let parent = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        let inherited = self.weight_of(fs, parent);
        let f = fontpick::fp_choose_drawing(&b, &mut toks, &mut fs.faces, &mut fs.names,
                                            &mut fs.text, &mut has, cp, inherited,
                                            &mut port::Cells::new(), &mut port::Cells::new(),
                                            &mut port::Cells::new(), &mut port::Cells::new(),
                                            &mut port::Cells::new(), &mut port::Cells::new(),
                                            &mut port::Cells::new());
        fs.drawing.insert((el, cp), f);
        f
    }

    /// An element's computed `font-weight` as a number (D898); see the Go
    /// host's `weightOf`.
    fn weight_of(&mut self, fs: &mut FaceSet, el: i32) -> i32 {
        if el < 0 || dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
            return 400 * fontmatch::fm_one();
        }
        if let Some(w) = fs.weights.get(&el) {
            return *w;
        }
        let b = self.value(el, "font-weight").as_bytes().to_vec();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &b);
        let parent = dom::node_at(&mut self.nodes, el, dom::nf_parent());
        let inherited = self.weight_of(fs, parent);
        let n = port::cells_len(&toks);
        let w = fontpick::fp_computed_weight(&b, &mut toks, 0, n, inherited,
                                             &mut port::Cells::new(),
                                             &mut port::Cells::new());
        fs.weights.insert(el, w);
        w
    }

    /// `hyphens` as `nome.lines`' mode; `manual` is the initial value (D894).
    fn hyphens_mode(&mut self, el: i32) -> i32 {
        match self.value(el, "hyphens").trim() {
            "none" => lines::ln_hy_none(),
            "auto" => lines::ln_hy_auto(),
            _ => lines::ln_hy_manual(),
        }
    }

    /// Whether an element's language -- its nearest `lang` -- is English (D894).
    fn english_at(&mut self, el: i32) -> bool {
        let mut e = el;
        while e >= 0 {
            if dom::node_at(&mut self.nodes, e, dom::nf_kind()) == dom::nk_element()
                && self.has_attr(e, "lang")
            {
                let l = self.attr(e, "lang").trim().to_lowercase();
                return l == "en" || l.starts_with("en-");
            }
            e = dom::node_at(&mut self.nodes, e, dom::nf_parent());
        }
        false
    }

    /// `text-transform` as `nome.casemap`'s mode (D890); `full-width` and
    /// `full-size-kana` are not implemented.
    fn text_transform(&mut self, el: i32) -> i32 {
        // AND `full-width` AND `full-size-kana`, bits above the case (D910).
        let v = self.value(el, "text-transform");
        let mut mode = casemap::tt_none();
        for w in v.split_whitespace() {
            mode += match w {
                "uppercase" => casemap::tt_uppercase(),
                "lowercase" => casemap::tt_lowercase(),
                "capitalize" => casemap::tt_capitalize(),
                "full-width" => casemap::tt_full_width(),
                "full-size-kana" => casemap::tt_full_size_kana(),
                _ => 0,
            };
        }
        // AND THE LANGUAGE (D911); see the Go host.
        if mode % 4 != 0 {
            match self.lang_of(el).as_str() {
                "tr" | "az" => mode += casemap::tt_lang_tr(),
                "lt" => mode += casemap::tt_lang_lt(),
                _ => {}
            }
        }
        mode
    }

    /// The primary subtag of an element's nearest `lang`, lowercased (D911).
    fn lang_of(&mut self, el: i32) -> String {
        let mut e = el;
        while e >= 0 {
            if dom::node_at(&mut self.nodes, e, dom::nf_kind()) == dom::nk_element()
                && self.has_attr(e, "lang")
            {
                let l = self.attr(e, "lang").trim().to_lowercase();
                return l.split('-').next().unwrap_or("").to_string();
            }
            e = dom::node_at(&mut self.nodes, e, dom::nf_parent());
        }
        String::new()
    }

    fn white_space(&mut self, el: i32) -> i32 {
        let collapse = match self.value(el, "white-space-collapse").trim() {
            "preserve" => 1,
            "preserve-breaks" => 2,
            "break-spaces" => 3,
            _ => 0,
        };
        let wrap = if self.value(el, "text-wrap-mode").trim() == "nowrap" { 1 } else { 0 };
        para::pa_ws_mode(collapse, wrap)
    }

    /// css-lists-3 §3.2's third condition (D862): `list-style-type` as the
    /// marker's text -- a `<string>` as itself, a counter style through
    /// `cs_marker` at this item's `list-item` value, an unknown one as
    /// `decimal`. The Go half's comment has the rest.
    fn marker_string(&mut self, pgen: &mut port::Cells, el: i32, base: i32) {
        let text = self.value(el, "list-style-type").trim().to_string();
        if text.is_empty() || text == "none" {
            return;
        }
        let tb = text.clone().into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &tb);
        let n = port::cells_len(&mut toks);
        if n > 0 && port::cells_at(&mut toks, 0) == csstokens::ct_string() {
            let node = self.content_node(&tb, &mut toks, n, el, content_row(),
                                         selectors::ps_marker());
            if node < 0 {
                return;
            }
            port::cells_set(pgen, base, marker::mk_string() + 1);
            port::cells_set(pgen, base + 2, node + 1);
            return;
        }
        let mut name = port::Cells::new();
        for ch in text.chars() {
            port::cells_push(&mut name, ch as i32);
        }
        let span = port::cells_len(&mut name);
        let mut row = counterstyle::cs_predefined(&mut name, 0, span);
        if row < 0 {
            row = 0;
        }
        let rtl = if self.value(el, "direction").trim() == "rtl" { 1 } else { 0 };
        let value = self.list_item_value(el);
        let mut out = port::Cells::new();
        // AND ITS WRITING MODE, which a disclosure triangle points by (D873).
        let mode = wm_code(&self.value(el, "writing-mode"));
        counterstyle::cs_marker(row, value, mode, rtl, &mut out, &mut self.cs_symbols,
                                &mut port::Cells::new(), &mut port::Cells::new());
        let at = port::cells_len(&mut self.text);
        let len = port::cells_len(&mut out);
        for i in 0..len {
            let v = port::cells_at(&mut out, i);
            port::cells_push(&mut self.text, v);
        }
        let span = port::cells_len(&mut self.text) - at;
        let node = dom::new_node(&mut self.nodes, dom::nk_text(), at, span);
        port::cells_set(pgen, base, marker::mk_string() + 1);
        port::cells_set(pgen, base + 2, node + 1);
    }

    /// An element's `list-item` counter value, css-lists-3 §4, resolved once
    /// over every element in tree order by `ct_resolve` (D862).
    fn list_item_value(&mut self, el: i32) -> i32 {
        if self.li_values.is_none() {
            let els = self.elements();
            let mut row: HashMap<i32, i32> = HashMap::new();
            for (i, e) in els.iter().enumerate() {
                row.insert(*e, i as i32);
            }
            let mut tree = port::Cells::new();
            for &e in els.iter() {
                let mut parent = -1;
                let mut p = dom::node_at(&mut self.nodes, e, dom::nf_parent());
                while p >= 0 {
                    if let Some(r) = row.get(&p) {
                        parent = *r;
                        break;
                    }
                    p = dom::node_at(&mut self.nodes, p, dom::nf_parent());
                }
                let mut prev = -1;
                let mut s = dom::node_at(&mut self.nodes, e, dom::nf_prev());
                while s >= 0 {
                    if let Some(r) = row.get(&s) {
                        prev = *r;
                        break;
                    }
                    s = dom::node_at(&mut self.nodes, s, dom::nf_prev());
                }
                let disp = self.value(e, "display").trim().to_string();
                let boxed = if disp == "none" { 0 } else { 1 };
                let li = if disp.contains("list-item") { 1 } else { 0 };
                let (hr, rv) = self.counter_read(e, "counter-reset", 0);
                let (hi, iv) = self.counter_read(e, "counter-increment", 1);
                let (hs, sv) = self.counter_read(e, "counter-set", 0);
                counters::ct_push_row(&mut tree, parent, prev, boxed, hr, rv, hi,
                                      iv, hs, sv, li);
            }
            let mut sets = port::Cells::new();
            let mut index = port::Cells::new();
            counters::ct_resolve(&mut tree, counters::ct_implicit(), &mut sets,
                                 &mut index);
            let mut values = HashMap::new();
            for (e, r) in row.iter() {
                values.insert(*e, counters::ct_value(&mut index, &mut sets, *r));
            }
            self.li_values = Some(values);
        }
        *self.li_values.as_ref().unwrap().get(&el).unwrap_or(&0)
    }

    /// What one counter property says about `list-item`: whether it names it
    /// -- for `counter-reset`, `ct_reset_kind`'s answer, which also says
    /// whether it is reversed (D871) -- and the amount, `dflt` for a bare name.
    fn counter_read(&mut self, e: i32, prop: &str, dflt: i32) -> (i32, i32) {
        let v = self.value(e, prop).trim().to_string();
        if v.is_empty() || v == "none" {
            return (0, dflt);
        }
        let vb = v.into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &vb);
        let has = if prop == "counter-reset" {
            counters::ct_reset_kind(&vb, &mut toks)
        } else {
            counters::ct_names_list_item(&vb, &mut toks)
        };
        (has, counters::ct_list_item_amount(&vb, &mut toks, dflt))
    }

    fn content_node(&mut self, tb: &[u8], toks: &mut port::Cells, n: i32,
                    el: i32, prop: i32, pseudo: i32) -> i32 {
        let mut end = n;
        let at = contentlist::cl_alt_at(tb, toks, 0, n);
        if at >= 0 {
            end = at;
        }
        let mut items = port::Cells::new();
        contentlist::cl_read(tb, toks, 0, end, &mut items);
        let count = contentlist::cl_count(&mut items);
        let mut chain: Vec<i32> = Vec::new();
        // THE RUN'S END IS REMEMBERED AND NOT MEASURED AT THE CLOSE, because an
        // image node puts its own characters -- the tag name -- on the same
        // arena, so a span taken as `len - start` at the close reads `aimg`.
        let mut open = -1;
        let mut open_end = 0;
        let mut nth = 0;
        for i in 0..count {
            let t = contentlist::cl_token(&mut items, i);
            let kind = contentlist::cl_kind(&mut items, i);
            if kind == contentlist::ci_string() {
                if open < 0 {
                    open = port::cells_len(&mut self.text);
                }
                let from = sheet::ref_at(tb, toks, t);
                let span = sheet::ref_span(tb, toks, t);
                if span > 0 {
                    let mut out = port::Cells::new();
                    let m = csstokens::text_decode(tb, from, from + span,
                                                   &mut out);
                    for k in 0..m {
                        let c = port::cells_at(&mut out, k);
                        port::cells_push(&mut self.text, c);
                    }
                }
                open_end = port::cells_len(&mut self.text);
                continue;
            }
            if kind != contentlist::ci_image() {
                continue;
            }
            if !url_bearing(tb, toks, t, end) {
                continue;
            }
            let node = self.image_node(el, prop, pseudo, nth);
            nth += 1;
            if node < 0 {
                continue;
            }
            if open >= 0 {
                let tn = dom::new_node(&mut self.nodes, dom::nk_text(), open,
                                       open_end - open);
                chain.push(tn);
                open = -1;
            }
            chain.push(node);
        }
        if open >= 0 {
            let tn = dom::new_node(&mut self.nodes, dom::nk_text(), open,
                                   open_end - open);
            chain.push(tn);
        }
        if chain.is_empty() {
            return -1;
        }
        for w in 0..chain.len() - 1 {
            dom::node_put(&mut self.nodes, chain[w], dom::nf_next(),
                          chain[w + 1]);
        }
        chain[0]
    }

    /// An `<img>` ELEMENT node for an image a `content` value named, or -1 where
    /// the resolve phase did not reach one.
    fn image_node(&mut self, el: i32, prop: i32, pseudo: i32,
                  nth: i32) -> i32 {
        if !self.image_of_row(el, prop, nth, pseudo) {
            return -1;
        }
        let start = port::cells_len(&mut self.text);
        for c in "img".chars() {
            port::cells_push(&mut self.text, c as i32);
        }
        let span = port::cells_len(&mut self.text) - start;
        let node = dom::new_element(&mut self.nodes, start, span, 0, 0);
        self.pimg.push(node);
        node
    }

    /// Whether the resolve phase reached an image for the FIRST value of a
    /// property on an element or on one of its pseudo-elements.
    ///
    /// THE PSEUDO-ELEMENT'S OWN ANSWER, THEN THE ELEMENT'S, which is D776's
    /// hand-over said in the image store: a pseudo-element inherits from its
    /// originating element, so `ul { list-style-image: url(x) }` is fetched
    /// once -- under the element's key -- and every `::marker` that inherits it
    /// finds it there. The resolve phase files a pseudo key only for a
    /// declaration the pseudo-element MADE (`pseudo_own`), which is why this is
    /// two lookups and not one. D778.
    /// AND THE SECOND LOOKUP IS `propname::inherits`' AND NOT EVERY
    /// PROPERTY'S, which is the same test `inherited_into` makes and has to be:
    /// `content` DOES NOT INHERIT, so an element's own `content: url()` must
    /// not become its `::after`'s picture.
    fn image_of_row(&mut self, el: i32, prop: i32, nth: i32,
                    pseudo: i32) -> bool {
        let mut ix = self.css_images.get(&(el, prop, nth, pseudo)).cloned();
        if ix.is_none() && pseudo != 0 && propname::inherits(prop) == 1 {
            ix = self.css_images.get(&(el, prop, nth, 0)).cloned();
        }
        match ix {
            Some(i) => !self.imgs[i].kind.is_empty(),
            None => false,
        }
    }

    /// One pseudo-element of one element: its content value read, its
    /// characters put in a node, and its row written.
    /// AND `free` IS WHETHER THE ELEMENT'S DESCENDANTS ARE STILL UNCLAIMED,
    /// which `contents` needs: it may be used once per element, in the order
    /// element, `::before`, `::after` (D780). Answers whether this
    /// pseudo-element took them.
    fn generate(&mut self, e: &Engine, pgen: &mut port::Cells, el: i32,
                slot: i32, name: &str, free: bool) -> bool {
        let text = self.pseudo_winner(e, el, name, "content");
        if text.trim().is_empty() {
            return false;
        }
        let tb = text.clone().into_bytes();
        let mut toks = port::Cells::new();
        csstokens::css_tokenize(&mut toks, &tb);
        let n = port::cells_len(&mut toks);
        if contentlist::cl_value(&tb, &mut toks, 0, n) != contentlist::cl_list()
        {
            return false;
        }
        let node = self.content_node(&tb, &mut toks, n, el, content_row(),
                                     pseudo_code(name));
        let mut outer = display::ot_inline();
        let mut inner = display::it_flow();
        let dv = self.pseudo_winner(e, el, name, "display");
        if !dv.trim().is_empty() {
            let vb = dv.trim().as_bytes().to_vec();
            let mut dtoks = port::Cells::new();
            csstokens::css_tokenize(&mut dtoks, &vb);
            let dn = port::cells_len(&mut dtoks);
            let mut out = port::Cells::new();
            if display::dp_parse(&mut out, &vb, &mut dtoks, 0, dn) == 1 {
                outer = port::cells_at(&mut out, 0);
                inner = port::cells_at(&mut out, 1);
            }
        }
        let base = el * boxtree::pg_stride() + slot * boxtree::pg_size();
        port::cells_set(pgen, base, outer);
        port::cells_set(pgen, base + 1, inner);
        // AND `contents` IS THE ELEMENT'S DESCENDANTS, WHICH IS -1 (D780) --
        // and only if they are still free, which is the section's `once per
        // element`. The Go half's comments are the argument.
        if free && holds_contents(&tb, &mut toks, n) {
            port::cells_set(pgen, base + 2, -1);
            return true;
        }
        // PLUS ONE, because 0 is a real node and an empty arena has to read as
        // nothing -- `pg-text-node`'s own arithmetic.
        port::cells_set(pgen, base + 2, node + 1);
        false
    }

    /// The winning DECLARATION for a property on one of an element's
    /// pseudo-elements, as it was written -- and "" where nothing won, which is
    /// a different answer from a property whose winner is its initial value.
    ///
    /// THE CASCADE'S ANSWER AND NOT THE COMPUTED ONE, which is the question the
    /// cascade corpus asks: `p { color: red }` contributes NOTHING to that
    /// `p`'s `::before`, so the answer there is empty and not `red`. What a
    /// pseudo-element INHERITS is the computed-value stage's, and that stage is
    /// P3.19's box leaf. D773, and the Go half is the same twenty lines.
    ///
    /// CASCADED ON DEMAND AND KEPT, because which pseudo-elements a document
    /// has is not a question anything asks until something asks for one.
    pub fn pseudo_winner(&mut self, e: &Engine, el: i32, pseudo: &str,
                         property: &str) -> String {
        let code = pseudo_code(pseudo);
        if code < 0 {
            return String::new();
        }
        if !self.pstyle.iter().any(|(c, _)| *c == code) {
            e.cascade_as(self, code);
        }
        let row = self.prop_row(property);
        if row == i32::MIN {
            return String::new();
        }
        let i = match self.pstyle.iter().position(|(c, _)| *c == code) {
            Some(i) => i,
            None => return String::new(),
        };
        let mut empty = port::Cells::new();
        let r = computed::sv_find(&mut self.pstyle[i].1, &mut empty, el, row,
                                  0, 1);
        if r < 0 {
            return String::new();
        }
        let which = computed::sv_at(&mut self.pstyle[i].1, r,
                                    computed::vf_sheet());
        let decl = computed::sv_at(&mut self.pstyle[i].1, r,
                                   computed::vf_decl());
        self.decl_text(which, decl)
    }

    /// `nome.blocklayout`'s `brk` arena, six cells a box (D887); see the Go
    /// host's `BreakValues`. `boxes` is passed because the projection holds it.
    fn break_values(&mut self, boxes: &mut port::Cells, kids: &mut port::Cells,
                    out: &mut port::Cells) {
        port::cells_drop(out, 0);
        let n = boxtree::bx_count(boxes);
        let mut parent = vec![-1i32; n.max(0) as usize];
        for p in 0..n {
            for k in 0..boxtree::bx_at(boxes, p, boxtree::bf_count()) {
                let kid = boxtree::bx_kid(boxes, kids, p, k);
                if kid >= 0 && kid < n {
                    parent[kid as usize] = p;
                }
            }
        }
        for b in 0..n {
            let el = boxtree::bx_at(boxes, b, boxtree::bf_el());
            if el < 0 || dom::node_at(&mut self.nodes, el, dom::nf_kind()) != dom::nk_element() {
                // BUT `orphans` AND `widows` ARE INHERITED (D1016): an
                // anonymous block's are its nearest styled ancestor's.
                let mut ow = [2, 2];
                if el < 0 {
                    let mut a = b;
                    while a >= 0 && boxtree::bx_at(boxes, a, boxtree::bf_el()) < 0 {
                        a = parent[a as usize];
                    }
                    if a >= 0 {
                        let ae = boxtree::bx_at(boxes, a, boxtree::bf_el());
                        if dom::node_at(&mut self.nodes, ae, dom::nf_kind()) == dom::nk_element() {
                            for (i, prop) in ["orphans", "widows"].iter().enumerate() {
                                let k = self.value(ae, prop).trim().parse::<i32>().unwrap_or(2);
                                ow[i] = if k < 1 { 2 } else { k };
                            }
                        }
                    }
                }
                for v in [breaks::bk_auto(), breaks::bk_auto(), breaks::bk_auto(), ow[0], ow[1],
                          breaks::bk_slice()] {
                    port::cells_push(out, v);
                }
                continue;
            }
            // THE LEGACY `page-break-*` ARE EXPANDED INTO THESE (D937).
            for prop in ["break-before", "break-after", "break-inside"] {
                let mv = self.value(el, prop).into_bytes();
                let v = breaks::bk_value_of(&mv);
                port::cells_push(out, v);
            }
            for prop in ["orphans", "widows"] {
                let n = self.value(el, prop).trim().parse::<i32>().unwrap_or(2);
                port::cells_push(out, if n < 1 { 2 } else { n });
            }
            let dec = if self.value(el, "box-decoration-break").trim() == "clone" {
                breaks::bk_clone()
            } else {
                breaks::bk_slice()
            };
            port::cells_push(out, dec);
        }
    }

    pub fn value(&mut self, el: i32, property: &str) -> String {
        let row = self.prop_row(property);
        if row == i32::MIN {
            return String::new();
        }
        let v = self.resolved(el, row, 0);
        if !v.initial {
            return v.text;
        }
        if custom::cp_is_custom(row) == 1 {
            return String::new();
        }
        initial_text(row)
    }

    /// A property's computed value on an element, with `var()` gone and the
    /// result re-checked.
    ///
    /// AN INVALID SUBSTITUTION IS `unset`, which CSS Variables says in those
    /// terms: the property's inherited value if it inherits and its initial
    /// value otherwise. Three things reach it — a cycle, a `var()` naming
    /// nothing with no fallback, and a substitution the grammar refuses.
    ///
    /// NO LENGTH COERCION HERE, for the reason the Go half gives: a
    /// registered `<length>` computes to an absolute length, which wants a
    /// font-size chain this layer does not build.
    fn resolved(&mut self, el: i32, row: i32, depth: i32) -> Resolved {
        if depth > 32 {
            return Resolved::initial();
        }
        let r = computed::cv_specified(&mut self.style, &mut self.style_index,
                                       &mut self.cnames, &mut self.nodes,
                                       el, row);
        if r < 0 {
            if custom::cp_is_custom(row) == 1 {
                if let Some(t) = self.registered_initial(row) {
                    return Resolved { initial: false, text: t, row: -1 };
                }
            }
            return Resolved::initial();
        }
        let at = computed::sv_at(&mut self.style, r, computed::vf_el());
        let which = computed::sv_at(&mut self.style, r, computed::vf_sheet());
        let decl = computed::sv_at(&mut self.style, r, computed::vf_decl());
        let raw = self.decl_text(which, decl);
        if !has_var(&raw) {
            // A REGISTERED SYNTAX IS CHECKED WHETHER OR NOT THERE WAS A
            // `var()`: a custom property has no grammar at parse time, so
            // this is the only place its syntax can be asked.
            if !self.registered_ok(row, &raw) {
                return self.unset_value(el, row, depth);
            }
            return Resolved { initial: false, text: raw, row: r };
        }
        let out = match self.substitute(at, &raw, depth) {
            Some(t) => t,
            None => return self.unset_value(el, row, depth),
        };
        if custom::cp_is_custom(row) != 1
            && check_text(row, &out) == values::vr_invalid()
        {
            return self.unset_value(el, row, depth);
        }
        if !self.registered_ok(row, &out) {
            return self.unset_value(el, row, depth);
        }
        Resolved { initial: false, text: out, row: r }
    }

    /// What a declaration invalid at computed-value time becomes.
    fn unset_value(&mut self, el: i32, row: i32, depth: i32) -> Resolved {
        // THE CUSTOM TEST COMES FIRST, because a custom property's key is
        // negative and `propname/inherits` would index the property table
        // with it.
        if custom::cp_is_custom(row) == 1 || propname::inherits(row) == 1 {
            let p = dom::node_at(&mut self.nodes, el, dom::nf_parent());
            if p >= 0 {
                return self.resolved(p, row, depth + 1);
            }
        }
        if custom::cp_is_custom(row) == 1 {
            if let Some(t) = self.registered_initial(row) {
                return Resolved { initial: false, text: t, row: -1 };
            }
        }
        Resolved::initial()
    }

    /// A registered custom property's `initial-value`, and None when nothing
    /// registered one — which is the guaranteed-invalid value.
    fn registered_initial(&mut self, row: i32) -> Option<String> {
        let i = custom::cp_index(row);
        if i < 0 || i >= custom::cn_count(&mut self.cnames) {
            return None;
        }
        let at = custom::cn_at(&mut self.cnames, i, custom::nf_init_at());
        let span = custom::cn_at(&mut self.cnames, i, custom::nf_init_span());
        if at < 0 || span <= 0 {
            return None;
        }
        let mut s = String::new();
        for k in 0..span {
            s.push(port::cells_at(&mut self.ctext, at + k) as u8 as char);
        }
        Some(s)
    }

    /// Does a registered custom property's own syntax accept this value?
    /// True for everything unregistered, for the universal syntax, and for a
    /// syntax nome cannot turn into one grammar node — a cannot say and not
    /// a refusal.
    fn registered_ok(&mut self, row: i32, src: &str) -> bool {
        if custom::cp_is_custom(row) != 1 {
            return true;
        }
        let node = custom::cn_syntax_node(&mut self.cnames, &mut self.ctext,
                                          row);
        if node < 0 {
            return true;
        }
        check_node(node, src) != values::vr_invalid()
    }

    /// Every `var()` in a value replaced, or None when the result is invalid
    /// at computed-value time.
    ///
    /// THE DEPTH TRAVELS, which is what ends a cycle: this and `resolved`
    /// call each other, and a substitution that started its own count at
    /// nought would go round for ever.
    fn substitute(&mut self, el: i32, src: &str, depth: i32) -> Option<String> {
        self.substitute_in(el, src, depth, -1)
    }

    /// The substitution, for an ELEMENT or for one of its PSEUDO-ELEMENTS.
    ///
    /// `code` IS -1 FOR THE ELEMENT, and otherwise the pseudo-element whose
    /// custom properties a `var()` here reads: `--x` declared on the `::before`
    /// wins there, and one declared only on the element reaches it by the same
    /// hand-over every inherited property takes. D776.
    fn substitute_in(&mut self, el: i32, src: &str, depth: i32,
                     code: i32) -> Option<String> {
        if depth > 16 {
            return None;
        }
        let mut cur = src.to_string();
        loop {
            let sb = cur.clone().into_bytes();
            let mut toks = port::Cells::new();
            csstokens::css_tokenize(&mut toks, &sb);
            let n = port::cells_len(&mut toks);
            let j = custom::var_at(&sb, &mut toks, 0, n);
            if j < 0 {
                return Some(cur);
            }
            let shut = custom::var_fallback_end(&mut toks, j, n);
            let from = port::cells_at(&mut toks, j + 1) as usize;
            let to = (port::cells_at(&mut toks, shut + 1)
                      + port::cells_at(&mut toks, shut + 2)) as usize;
            let mut rep: Option<String> = None;
            let arg = custom::var_arg(&mut toks, j, n);
            if arg >= 0 {
                let at = port::cells_at(&mut toks, arg + 1) as usize;
                let ln = port::cells_at(&mut toks, arg + 2) as usize;
                let nb = cur[at..at + ln].as_bytes().to_vec();
                let i = custom::cn_find(&mut self.cnames, &mut self.ctext,
                                        &nb, 0, nb.len() as i32);
                if i >= 0 {
                    let key = custom::cp_key(i);
                    if code >= 0 {
                        rep = self.pseudo_resolve(code, el, key, depth + 1);
                    } else {
                        let v = self.resolved(el, key, depth + 1);
                        if !v.initial {
                            rep = Some(v.text);
                        }
                    }
                }
            }
            let rep = match rep {
                Some(t) if !t.trim().is_empty() => t,
                _ => {
                    // THE FALLBACK. CSS Variables uses it when the custom
                    // property is missing or its value is the
                    // guaranteed-invalid one.
                    let fb = custom::var_fallback(&mut toks, j, n);
                    if fb < 0 {
                        return None;
                    }
                    let a = port::cells_at(&mut toks, fb + 1) as usize;
                    let b = port::cells_at(&mut toks, shut + 1) as usize;
                    let inner = cur[a..b].trim().to_string();
                    match self.substitute_in(el, &inner, depth + 1, code) {
                        Some(t) => t,
                        None => return None,
                    }
                }
            };
            cur = format!("{}{}{}", &cur[..from], rep, &cur[to..]);
        }
    }

    /// What the document records about the registry it was expanded under.
    pub fn registry_comment(&mut self) -> String {
        let rc = annot::first_registry(&mut self.nodes, &mut self.text, self.root);
        if rc < 0 {
            return String::new();
        }
        let at = annot::comment_at(&mut self.nodes, rc);
        let span = annot::comment_len(&mut self.nodes, rc);
        self.str_at(at, span)
    }


    /// What the document records about THIS element's expansion: 0 for no
    /// annotation, 1 for annotated with no payload, 2 for annotated with one.
    ///
    /// WHY THREE AND NOT TWO: SPEC §2.0.1 makes an expander that recorded
    /// NOTHING and one that recorded the EMPTY STRING different facts, and a
    /// length cannot carry the difference because both are nought characters
    /// long. `annot::has_payload` reads it off the SPAN, where the separating
    /// space lives.
    ///
    /// ADDED FOR P7.4's DRIVER ARM, and the reason is worth keeping: the
    /// payload an expander writes was invisible to every embedder in every
    /// host. The record is a COMMENT node and not an attribute, so an arm that
    /// read `attr(el, "nome:expanded")` got "" for every element of every case
    /// and could not have failed.
    pub fn expanded(&mut self, el: i32) -> i32 {
        let a = annot::expanded_at(&mut self.nodes, &mut self.text, el);
        if a < 0 {
            return 0;
        }
        if annot::has_payload(annot::comment_len(&mut self.nodes, a)) == 0 {
            return 1;
        }
        2
    }

    /// The payload the element's `nome:expanded` annotation carries, or "" for
    /// an element with no annotation OR one whose annotation has no payload.
    /// `expanded` tells those apart.
    pub fn expanded_state(&mut self, el: i32) -> String {
        let a = annot::expanded_at(&mut self.nodes, &mut self.text, el);
        if a < 0 {
            return String::new();
        }
        let at = annot::comment_at(&mut self.nodes, a);
        let span = annot::comment_len(&mut self.nodes, a);
        // BOUND FIRST, because both arguments would borrow `text` mutably and
        // Rust will not have two at once. The same shape `tag_name` has.
        let pat = annot::payload_at(&mut self.text, at, span);
        self.str_at(pat, annot::payload_len(span))
    }

    /// Writes the document as SPEC §9.1's bundle.
    ///
    /// THE SECTIONS AND THEIR ORDER ARE THE GO HALF'S EXACTLY, because the
    /// gate compares the two byte for byte — a different order here would
    /// report a difference that is not one.
    pub fn marshal(&mut self) -> String {
        let mut s = String::new();
        // THE ROWS ARE BUILT BEFORE THE HEADER, because the header states how
        // many sections follow and the images are not countable until they
        // have been deduplicated.
        let (imgs, mut img_at) = self.image_rows();
        let sections = 4
            + 5 * (self.sheets.len() + self.inline.len()) as i32
            + 2 * self.faces.len() as i32
            + 2 * imgs.len() as i32 + 1;
        bundle::bn_begin(&mut s, sections);
        bundle::bn_section(&mut s, bundle::sc_nodes(), &mut self.nodes);
        bundle::bn_section(&mut s, bundle::sc_attrs(), &mut self.attrs);
        bundle::bn_section(&mut s, bundle::sc_text(), &mut self.text);
        bundle::bn_section(&mut s, bundle::sc_style(), &mut self.style);
        // AND THE INLINE SHEETS AFTER THEM, in the order `sheet_at` reads
        // them, so that a style row's `vf-sheet` indexes the bundle the way
        // it indexes the engine. The Go half's comment is the argument. D576.
        for sh in self.sheets.iter_mut().chain(self.inline.iter_mut()) {
            let mut src = cells_of(&sh.src);
            bundle::bn_section(&mut s, bundle::sc_source(), &mut src);
            bundle::bn_section(&mut s, bundle::sc_toks(), &mut sh.toks);
            bundle::bn_section(&mut s, bundle::sc_rules(), &mut sh.rules);
            bundle::bn_section(&mut s, bundle::sc_decls(), &mut sh.decls);
            bundle::bn_section(&mut s, bundle::sc_sels(), &mut sh.sels);
        }
        // AND EACH FACE'S TWO, together and in order for the same reason.
        // What the RULE said travels beside the bytes because neither half
        // is in the other: a font names itself in `name` and a page may
        // declare it under any family it likes, and the container is
        // unwrapped by the time the bytes are here.
        //
        // THE STRINGS TRAVEL AS TEXT AND NOT AS CODES, so there is no enum
        // for two languages to agree about. The Go half says the same.
        for i in 0..self.faces.len() {
            let mut head = face_head(&self.faces[i]);
            bundle::bn_section(&mut s, bundle::sc_face(), &mut head);
            let mut fb = cells_of(&self.faces[i].sfnt);
            bundle::bn_section(&mut s, bundle::sc_font(), &mut fb);
        }
        // THE IMAGES ONCE EACH AND THE PLACES POINTING AT THEM, because SPEC
        // §5.3 rule 7 makes two elements at one URL ONE image -- a bundle
        // that inlined an image per place would hand each place its own copy
        // and quietly undo the rule the resolve phase exists to keep.
        for &ix in imgs.iter() {
            let mut head = image_head(&self.imgs[ix]);
            bundle::bn_section(&mut s, bundle::sc_image(), &mut head);
            let mut ib = cells_of(&self.imgs[ix].bytes);
            bundle::bn_section(&mut s, bundle::sc_imagebytes(), &mut ib);
        }
        bundle::bn_section(&mut s, bundle::sc_imageat(), &mut img_at);
        s
    }

    /// Every distinct image the resolve phase reached, and the places that
    /// name them as rows of six cells: which kind of place, the element, the
    /// property and index for a value, the image, the density.
    ///
    /// NUMBERED IN THE ORDER THE ROWS ARE WALKED and not in the order the
    /// images were fetched, because the Go half numbers them that way and
    /// the gate compares the two byte for byte. A css image fetched before
    /// an `<img src>` would otherwise be image 0 here and image 1 there.
    ///
    /// IN A SETTLED ORDER, because a map is not one and a bundle that
    /// changed between two marshals of one document would fail the round
    /// trip for a reason that had nothing to do with images.
    fn image_rows(&mut self) -> (Vec<usize>, port::Cells) {
        let mut order: Vec<usize> = Vec::new();
        let mut at = port::Cells::new();
        let mut els: Vec<i32> = self.images.keys().cloned().collect();
        els.sort();
        let mut keys: Vec<(i32, i32, i32, i32)> =
            self.css_images.keys().cloned().collect();
        keys.sort();
        for el in els {
            let ix = self.images[&el];
            let which = match order.iter().position(|&o| o == ix) {
                Some(i) => i as i32,
                None => { order.push(ix); order.len() as i32 - 1 }
            };
            let den = *self.img_density.get(&el).unwrap_or(&0);
            for v in [0, el, 0, 0, which, den] {
                port::cells_push(&mut at, v);
            }
        }
        for k in keys {
            let ix = self.css_images[&k];
            let which = match order.iter().position(|&o| o == ix) {
                Some(i) => i as i32,
                None => { order.push(ix); order.len() as i32 - 1 }
            };
            let den = *self.css_density.get(&k).unwrap_or(&0);
            // 0 IS AN `<img>` ELEMENT, 1 IS A VALUE OF THE ELEMENT'S OWN, AND
            // `2 + code` IS ONE OF ITS PSEUDO-ELEMENTS' (D778): the kind cell
            // is where the fourth dimension travels, so a bundle carries an
            // image a `::before` named without the section growing a column.
            let kind = if k.3 != 0 { 2 + k.3 } else { 1 };
            for v in [kind, k.0, k.1, k.2, which, den] {
                port::cells_push(&mut at, v);
            }
        }
        (order, at)
    }
}

/// One face's head section: its family and its container kind as
/// length-prefixed bytes, then its units per em.
///
/// THE SAME CELLS THE GO HALF'S `faceHead` WRITES, in the same order,
/// because the gate compares the two byte for byte. D572.
/// What was read out of an image: its intrinsic size and its kind. Carried
/// rather than re-derived -- see `sc-image`.
fn image_head(im: &Image) -> port::Cells {
    let mut c = port::Cells::new();
    port::cells_push(&mut c, im.width);
    port::cells_push(&mut c, im.height);
    port::cells_push(&mut c, im.kind.len() as i32);
    for by in im.kind.as_bytes() {
        port::cells_push(&mut c, *by as i32);
    }
    c
}

/// The three `text-decoration-line` values that draw, as bits (D904).
const DECO_UNDER: i32 = 1;
const DECO_OVER: i32 = 2;
const DECO_THROUGH: i32 = 4;

/// One decorating box's lines (D917); see the Go host's `decorator`.
struct Decorator {
    lines: i32,
    colour: i32,
    thick: i32,
    style: i32,
    double: bool,
}

/// One decorator's strokes on one line (D904, D917); see the Go host's
/// `pushStrokes`.
fn push_strokes(strokes: &mut port::Cells, dec: &Decorator, face: &[u8], upem: i32,
                size: i32, lo: i32, hi: i32, y: i32) {
    if upem <= 0 || hi <= lo {
        return;
    }
    let mut th = dec.thick;
    if th <= 0 {
        th = lu::lu_scale(metrics::underline_thickness(face), size, upem);
    }
    if th <= 0 {
        th = size / 16;
    }
    if th <= 0 {
        th = 1;
    }
    let mut xh = size / 2;
    let x = metrics::x_height(face);
    if x > 0 {
        xh = lu::lu_scale(x, size, upem);
    }
    let mut push = |kind: i32, top: i32, th: i32| {
        for v in [kind, lo, top, hi - lo, th, dec.colour, dec.style] {
            port::cells_push(strokes, v);
        }
    };
    if dec.lines & DECO_UNDER != 0 {
        let top = y + lu::lu_scale(-metrics::underline_position(face), size, upem);
        push(dlbuild::dk_beneath(), top, th);
        if dec.double {
            push(dlbuild::dk_beneath(), top + 2 * th, th);
        }
    }
    if dec.lines & DECO_OVER != 0 {
        let top = y - lu::lu_scale(metrics::hhea_ascender(face), size, upem);
        push(dlbuild::dk_beneath(), top, th);
        if dec.double {
            push(dlbuild::dk_beneath(), top - 2 * th, th);
        }
    }
    if dec.lines & DECO_THROUGH != 0 {
        // THE FONT'S OWN STRIKEOUT (D933), where it has one.
        let mut sth = th;
        let mut top = y - xh / 2 - th / 2;
        let p = metrics::strikeout_position(face);
        if p > 0 {
            if dec.thick <= 0 {
                let sz = lu::lu_scale(metrics::strikeout_size(face), size, upem);
                if sz > 0 {
                    sth = sz;
                }
            }
            top = y - lu::lu_scale(p, size, upem);
        }
        if dec.double {
            push(dlbuild::dk_through(), top - sth, sth);
            push(dlbuild::dk_through(), top + sth, sth);
        } else {
            push(dlbuild::dk_through(), top, sth);
        }
    }
}

fn face_head(f: &Face) -> port::Cells {
    let mut c = port::Cells::new();
    for s in [&f.family, &f.kind] {
        port::cells_push(&mut c, s.len() as i32);
        for by in s.as_bytes() {
            port::cells_push(&mut c, *by as i32);
        }
    }
    port::cells_push(&mut c, f.units_per_em);
    // AND ITS DESCRIPTORS AFTER (D898), last so an older bundle still reads.
    port::cells_push(&mut c, f.descr.len() as i32);
    for by in f.descr.as_bytes() {
        port::cells_push(&mut c, *by as i32);
    }
    c
}

/// One image's head read back, or `None` if the section is not one.
fn image_from_head(c: &mut port::Cells) -> Option<Image> {
    if port::cells_len(c) < 3 {
        return None;
    }
    let n = port::cells_at(c, 2);
    if n < 0 || 3 + n > port::cells_len(c) {
        return None;
    }
    let mut b: Vec<u8> = Vec::new();
    for i in 0..n {
        b.push(port::cells_at(c, 3 + i) as u8);
    }
    Some(Image {
        width: port::cells_at(c, 0),
        height: port::cells_at(c, 1),
        bytes: Vec::new(),
        kind: String::from_utf8_lossy(&b).to_string(),
    })
}

/// One face's head read back, or `None` if the section is not one.
fn face_from_head(c: &mut port::Cells) -> Option<Face> {
    let mut out = [String::new(), String::new()];
    let mut at = 0;
    for k in 0..2 {
        if at >= port::cells_len(c) {
            return None;
        }
        let n = port::cells_at(c, at);
        at += 1;
        if n < 0 || at + n > port::cells_len(c) {
            return None;
        }
        let mut b: Vec<u8> = Vec::new();
        for i in 0..n {
            b.push(port::cells_at(c, at + i) as u8);
        }
        at += n;
        out[k] = String::from_utf8_lossy(&b).to_string();
    }
    if at >= port::cells_len(c) {
        return None;
    }
    let mut f = Face {
        family: out[0].clone(),
        kind: out[1].clone(),
        sfnt: Vec::new(),
        units_per_em: port::cells_at(c, at),
        descr: out[0].clone(),
    };
    at += 1;
    if at < port::cells_len(c) {
        let n = port::cells_at(c, at);
        at += 1;
        if n < 0 || at + n > port::cells_len(c) {
            return None;
        }
        let mut b: Vec<u8> = Vec::new();
        for i in 0..n {
            b.push(port::cells_at(c, at + i) as u8);
        }
        f.descr = String::from_utf8_lossy(&b).to_string();
    }
    Some(f)
}

/// SPEC §9.1's bundle read back into a `Document`.
///
/// THE ARENAS ARE RESTORED EXACTLY AND WHAT A HOST PORT OWNS IS RE-DERIVED,
/// which is SPEC §5's line and is why there is nothing here to re-derive yet.
/// The Go half says the same and this is the same function; the only
/// divergence is Rust's `Option` where Go returns an error, because a bundle
/// this build cannot read is one fact and not a family of them.
///
/// WHAT THE BUNDLE DOES NOT CARRY IS NOT RESTORED, and that is the format
/// saying what it is for: a sheet's ORIGIN, its owner and applies arenas, its
/// href and its layer are all the CASCADE's inputs, and the bundle carries
/// the cascade's ANSWER in `sc-style`. A reader of a serialized `Document`
/// does not re-cascade it, so it does not need them — which is exactly what
/// SPEC §9.1 means by a document that "already holds its resources".
///
/// AND THE SHARING SURVIVES. Every place that pointed at one image before the
/// round trip points at one image after it, because `sc-imageat` carries the
/// INDEX and not a copy — SPEC §5.3 rule 7 surviving the bundle rather than
/// being re-derived by a second fetch a self-contained document cannot make.
pub fn unmarshal(text: &str) -> Option<Document> {
    let mut r#in = port::Cells::new();
    for f in text.split_whitespace() {
        match f.parse::<i32>() {
            Ok(v) => { port::cells_push(&mut r#in, v); }
            Err(_) => return None,
        }
    }
    if bundle::bn_ok(&mut r#in) != 1 {
        return None;
    }
    let mut d = Document::empty(Config::new());
    bundle::bn_load(&mut d.nodes, &mut r#in, bundle::sc_nodes(), 0);
    bundle::bn_load(&mut d.attrs, &mut r#in, bundle::sc_attrs(), 0);
    bundle::bn_load(&mut d.text, &mut r#in, bundle::sc_text(), 0);
    bundle::bn_load(&mut d.style, &mut r#in, bundle::sc_style(), 0);
    let (style, style_index) = (&mut d.style, &mut d.style_index);
    computed::sv_index(style, style_index);
    let nsheets = bundle::bn_count(&mut r#in, bundle::sc_source());
    for n in 0..nsheets {
        let mut s = placeholder();
        s.loaded = true;
        let mut src = port::Cells::new();
        bundle::bn_load(&mut src, &mut r#in, bundle::sc_source(), n);
        for i in 0..port::cells_len(&mut src) {
            s.src.push(port::cells_at(&mut src, i) as u8);
        }
        bundle::bn_load(&mut s.toks, &mut r#in, bundle::sc_toks(), n);
        bundle::bn_load(&mut s.rules, &mut r#in, bundle::sc_rules(), n);
        bundle::bn_load(&mut s.decls, &mut r#in, bundle::sc_decls(), n);
        bundle::bn_load(&mut s.sels, &mut r#in, bundle::sc_sels(), n);
        d.sheets.push(s);
    }
    // THE FACES ARE RESTORED RATHER THAN RE-DERIVED, which is SPEC §5's line
    // read the other way: re-deriving one would mean FETCHING its `src`
    // again, and the whole point of carrying the bytes is that the machine
    // reading the bundle may not be able to.
    let nfaces = bundle::bn_count(&mut r#in, bundle::sc_face());
    for n in 0..nfaces {
        let mut head = port::Cells::new();
        bundle::bn_load(&mut head, &mut r#in, bundle::sc_face(), n);
        let mut f = face_from_head(&mut head)?;
        let mut fb = port::Cells::new();
        bundle::bn_load(&mut fb, &mut r#in, bundle::sc_font(), n);
        for i in 0..port::cells_len(&mut fb) {
            f.sfnt.push(port::cells_at(&mut fb, i) as u8);
        }
        d.faces.push(f);
    }
    let nimgs = bundle::bn_count(&mut r#in, bundle::sc_image());
    for n in 0..nimgs {
        let mut head = port::Cells::new();
        bundle::bn_load(&mut head, &mut r#in, bundle::sc_image(), n);
        let mut im = image_from_head(&mut head)?;
        let mut ib = port::Cells::new();
        bundle::bn_load(&mut ib, &mut r#in, bundle::sc_imagebytes(), n);
        for i in 0..port::cells_len(&mut ib) {
            im.bytes.push(port::cells_at(&mut ib, i) as u8);
        }
        d.imgs.push(im);
    }
    let mut at = port::Cells::new();
    bundle::bn_load(&mut at, &mut r#in, bundle::sc_imageat(), 0);
    let n = port::cells_len(&mut at);
    if n % 6 != 0 {
        return None;
    }
    let mut i = 0;
    while i < n {
        let which = port::cells_at(&mut at, i);
        let el = port::cells_at(&mut at, i + 1);
        let prop = port::cells_at(&mut at, i + 2);
        let nth = port::cells_at(&mut at, i + 3);
        let ix = port::cells_at(&mut at, i + 4);
        let den = port::cells_at(&mut at, i + 5);
        if ix < 0 || ix as usize >= d.imgs.len() {
            return None;
        }
        if which == 0 {
            d.images.insert(el, ix as usize);
            d.img_density.insert(el, den);
        } else {
            // AND `2 + code` IS A PSEUDO-ELEMENT'S VALUE (D778). A reader that
            // took every non-zero kind for the element's own would file it
            // under the element and hand the `::before` nothing.
            let pseudo = if which >= 2 { which - 2 } else { 0 };
            d.css_images.insert((el, prop, nth, pseudo), ix as usize);
            d.css_density.insert((el, prop, nth, pseudo), den);
        }
        i += 6;
    }
    Some(d)
}

