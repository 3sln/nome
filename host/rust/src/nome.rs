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

use crate::nome::{resolveloop,resolveplan,resolvesheet};
use std::collections::HashMap;
use std::rc::Rc;
use std::cell::RefCell;

use crate::nome::annot;
use crate::nome::htmlfilter;
use crate::nome::bundledfonts;
use crate::nome::hyphenreg;
use crate::nome::respack;
use crate::nome::segreg;
use crate::nome::prince;
use crate::nome::lazy;
use crate::nome::lazyorder;

// THE BUNDLED DICTIONARIES (B15): the port builds the registry through these,
// once, when a paragraph first hyphenates; a slim build (the `slim` feature)
// has no `nome.hyphdefaults` and so none.
#[cfg(not(feature = "slim"))]
fn bundled_hyphenation_blob() -> Vec<u8> {
    let mut out = Vec::new();
    crate::nome::hyphdefaults::hd_pack(&mut out);
    out
}

fn install_hyphenation_hooks() {
    // PP1 (D1479): the page-deflate jobs' unit, which the port cannot reach.
    port::set_zlib(crate::nome::deflate::dz_zlib);
    // PP2 (D1480): the page-tape jobs' unit.
    port::set_tape(crate::nome::emitloop::ep_tagged_page_tape);
    // PP3 (D1481): the font-preparation jobs' unit.
    port::set_font_job(crate::nome::emitloop::ep_font_job);
    // PP3 (D1487): the paint-row jobs' unit.
    port::set_rows_job(crate::nome::paintfill::pf_rows_job);
    // PP5 (D1501): the layout-facts jobs' unit.
    port::set_facts_job(crate::nome::layoutfill::lo_facts_job);
    // D1714: the page-raster jobs' unit.
    // VT-105/VT-107: `NOME_RASTER_CHAIN=1`, the changed-region gate's poke (as
    // the Go host's) -- each PNG page drawn as the next frame of the page
    // before, so `bb raster-plugin --identity --chain` can run a backend's
    // region redraw through the CLI.
    #[cfg(not(target_arch = "wasm32"))]
    let chain = std::env::var("NOME_RASTER_CHAIN").map(|v| v == "1").unwrap_or(false);
    #[cfg(target_arch = "wasm32")]
    let chain = false;
    port::set_raster_job(if chain { crate::nome::emitfile::ef_raster_chain_job } else { crate::nome::emitfile::ef_raster_job });
    // D1728: `NOME_RASTER_BACKEND=builtin-tape`, the gates' poke.
    port::set_env_raster(env_raster);
    port::set_raster_word(raster_word);
    // PP4 (D1496): the text pass's paragraph jobs' unit.
    port::set_text_job(crate::nome::textpass::tp_lift_job);
    #[cfg(not(feature = "slim"))]
    let bundled: Option<fn() -> Vec<u8>> = Some(bundled_hyphenation_blob);
    #[cfg(feature = "slim")]
    let bundled: Option<fn() -> Vec<u8>> = None;
    port::set_hyphenation_hooks(port::HyphenationHooks {
        bundled,
        merge: |a, b| { let mut out = Vec::new(); hyphenreg::hr_merge(a, b, &mut out); out },
    });
}
use crate::nome::cq;
use crate::nome::cqstyle;
use crate::nome::generated;
use crate::nome::bundle;
use crate::nome::boxtree;
use crate::nome::breaks;
use crate::nome::blocklayout;
use crate::nome::paintfill;
use crate::nome::layoutfill;
use crate::nome::textpass;
use crate::nome::textfaces;
use crate::nome::faceinstance;
use crate::nome::projloop;
use crate::nome::pull;
use crate::nome::emitloop;
use crate::nome::emitfile;
use crate::nome::cascadeloop;
use crate::nome::animate;
use crate::nome::keyframes;
use crate::nome::transit;
use crate::nome::substitute;
use crate::nome::pagectx;
use crate::nome::cascade;
use crate::nome::computed;
use crate::nome::conds;
use crate::nome::counters;
use crate::nome::csstokens;
use crate::nome::cssvalues;
use crate::nome::exclusion;
use crate::nome::custom;
use crate::nome::docurl;
use crate::nome::dom;
use crate::nome::usedlen;
use crate::nome::unitfaces;
use crate::nome::usedtext;
use crate::nome::expand;
use crate::nome::layers;
use crate::nome::media;
use crate::nome::propname;
use crate::nome::registry;
use crate::nome::selectors;
use crate::nome::sheet;
use crate::nome::shorthand;
use crate::nome::slots;
use crate::nome::srcset;
use crate::nome::tree;
use crate::nome::dombuild;
use crate::nome::url;
use crate::nome::ua;
use crate::nome::values;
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

    /// Every attribute of the element, in document order: what `attr` answers
    /// one name at a time, for an expander that cannot know the names ahead
    /// (the CLI's `--expander`, D2062, which sends them to a program).
    pub fn attributes(&mut self) -> Vec<(String, String)> {
        self.d.attributes_of(self.el)
    }

    /// SPEC §2.0.2's `ctx.children()` as MARKUP: the element's light children
    /// serialized as HTML, so that it parses back to the same children (the
    /// CLI's `--expander`, D2062, sends it to a program).
    pub fn children(&mut self) -> String {
        self.d.markup_of(self.el)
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
        self.d.note_reach(self.el, node);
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
        let _stage_clock=StageClock::start();
        let mut r = Result {
            outcome: Outcome::Expanded,
            state: String::new(),
            has_state: false,
            live: self.live(),
        };
        // A NODE INSIDE ANOTHER HOST'S SHADOW TREE, asked from outside it, is
        // that host reached into (BG2a, D1642): it cannot be laid out lazily.
        self.d.note_reach(self.el, node);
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
                panic!("expansion-cycle: `{}` is already being expanded, and a cycle is refused \
                        rather than broken: which element a traversal reached \
                        first would otherwise decide the document.",
                       self.d.tag_name(node));
            }
            if want < 0 {
                break;
            }
            self.e.step_unguarded(self.d, self.dr, want);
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
        lazy::lz_note(&mut d.xr, el, flags);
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
    /// A generator's registration (BG3a, `Config::generator`), or none for an
    /// expander.
    rows: Option<GenReg>,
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
    /// Optional font packs registered by `font_pack`, by catalogue face id.
    packs: Vec<(i32, Rc<Vec<u8>>)>,
    /// Pack faces whose `@font-face` rule is already in `sheets`.
    pack_faces: Vec<i32>,
    /// THE EXPANSION PROVIDER (SPEC §2.0.2), or none. `Rc` for the reason the
    /// resolvers are: a config is copied, and a trait object in a `Box` cannot be.
    provider: Option<Rc<dyn Provider>>,
    /// THE JOB SETTINGS (SPEC §5.5), by kind, as the EMBEDDER named them.
    ///
    /// ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC §5.5 spells out: a
    /// setting is read through the port by a call that takes only its own name, so
    /// nothing can hand one down the call graph. `Engine::new` installs them.
    settings: Vec<(i32, i32)>,
    limits: Vec<(i32, i32)>,
    /// THE JOB'S NON-NUMERIC INPUTS (D1300): attachments, passwords,
    /// permissions, Factur-X, object streams -- `nome.pdfjob`'s table, which
    /// only kin reads or writes.
    job: port::Cells,
    /// The hyphenation dictionaries registered by `hyphenation` (B15),
    /// `nome.hyphenreg`'s registry; `Engine::new` packs it.
    hyph: port::Cells,
    /// SPEC §8's Entropy port (D1415): where an encrypting emit reads its
    /// random bytes. `None` is the default, the platform's CSPRNG
    /// (`os_entropy`); `entropy` replaces it and `fixed_entropy` fixes it.
    /// An `Rc` for the reason the resolvers are one.
    entropy: Option<Rc<dyn Fn(&mut [u8]) -> std::result::Result<(), String>>>,
    /// The pack requests' answerer (D1462, `packs`); `None` asks nothing.
    packs_answer: Option<Rc<packs::Packs>>,
    /// Where a render's independent units run (PP0, D1472, `executor`);
    /// `None` is the serial default.
    executor: Option<std::sync::Arc<dyn Executor>>,
    /// The raster backend and its capability bits (D1728, `raster_backend`);
    /// `None` is the built-in.
    raster: Option<port::RasterInstall>,
    /// The MediaDecoder port (VT6, `media_decoder`); `None`, posters only.
    decoder: Option<std::sync::Arc<dyn MediaDecoder>>,
    /// Opens each emission's spill (BG1a, `spill`); `None` is memory.
    spill: Option<Rc<dyn Fn() -> std::io::Result<Box<dyn Spill>>>>,
    /// THE SCENE SETTINGS (VT1): `time` (canonical text; also `sk-scene`),
    /// `strict-timeline`, `frame-size` (the authored size when the timeline
    /// has none) and `output-scale` (a scene frame's raster scale, VT-71).
    /// `vt_timeline` is the Scene's explicit timeline, never public.
    vt_time: String,
    vt_scale: String,
    vt_strict: bool,
    vt_width: i32,
    vt_height: i32,
    vt_timeline: Option<String>,
}

/// Where an emission parks its deflated page streams until the file reaches
/// them (BG1a, D1623): appended to with `write`, read back with `read_at` at
/// the offsets earlier writes started at (`read_at` fills the whole buffer
/// or fails). One spill serves one emission and is dropped when it ends. The
/// default is [`MemorySpill`]; the library never opens a file itself, so a
/// spill on disk is one the embedder supplies ([`Config::spill`]).
pub use crate::port::SpillStore as Spill;

const FNV_OFFSET: u64 = 14695981039346656037;
fn fnv(mut h: u64, b: &[u8]) -> u64 {
    for &c in b { h = (h ^ c as u64).wrapping_mul(1099511628211); }
    h
}

/// What an emission writes to (BG1a): the writer while no face has been
/// wanted in this attempt, a held buffer after; see `emit_to_unguarded`.
struct StreamSink<'w> {
    w: &'w mut dyn std::io::Write,
    written: u64,
    hash: u64,
    before: i64,
    verify: u64,
    vhash: u64,
    held: Vec<u8>,
    diverted: bool,
}

impl StreamSink<'_> {
    fn attempt(&mut self, before: i64) {
        self.before = before; self.verify = self.written; self.vhash = FNV_OFFSET;
        self.held.clear(); self.diverted = false;
    }
    fn put(&mut self, mut b: &[u8]) -> std::io::Result<()> {
        if self.verify > 0 {
            let k = (b.len() as u64).min(self.verify) as usize;
            self.vhash = fnv(self.vhash, &b[..k]);
            self.verify -= k as u64;
            b = &b[k..];
            if self.verify == 0 && self.vhash != self.hash {
                panic!("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
            }
            if b.is_empty() { return Ok(()); }
        }
        if !self.diverted && port::face_wants() != self.before { self.diverted = true; }
        if self.diverted { self.held.extend_from_slice(b); return Ok(()); }
        self.w.write_all(b)?;
        self.written += b.len() as u64;
        self.hash = fnv(self.hash, b);
        Ok(())
    }
    fn finish(&mut self, ok: bool) {
        if !ok { return; }
        if self.verify > 0 {
            panic!("emit-incomplete: a face fetched during emission changed bytes the writer already took; discard them");
        }
        if !self.held.is_empty() {
            let held = std::mem::take(&mut self.held);
            if let Err(e) = self.w.write_all(&held) {
                panic!("sink-failed: the output writer refused the file's bytes after {} of them: {}", self.written, e);
            }
            self.written += held.len() as u64;
        }
    }
}

/// The default [`Spill`]: one growing `Vec<u8>`.
#[derive(Default)]
pub struct MemorySpill(Vec<u8>);

impl Spill for MemorySpill {
    fn write(&mut self, bytes: &[u8]) -> std::io::Result<()> {
        self.0.extend_from_slice(bytes);
        Ok(())
    }
    fn read_at(&mut self, at: u64, buf: &mut [u8]) -> std::io::Result<()> {
        let at = at as usize;
        match self.0.get(at..at + buf.len()) {
            Some(b) => { buf.copy_from_slice(b); Ok(()) }
            None => Err(std::io::Error::new(std::io::ErrorKind::UnexpectedEof, "spill read past its end")),
        }
    }
}

pub use crate::port::{Executor, SerialExecutor, ThreadsExecutor};

// ------------------------------------------- the raster port (seam v3, VT-100..VT-106)
//
// B27 RQ8 (docs/raster-backend.md): an embedder's raster backend makes the
// sessions that draw raster units -- PNG pages, the raster islands of PDF and
// SVG pages, filter primitives -- from their raster tape v3 streams. nome
// hands a unit to it when the `quality` setting is a fast preset
// (`thumbnail`, `draft`, `preview`, the default) and the backend declares
// every capability the unit uses and every word of its frame format; the
// built-in draws it otherwise, and always at `review` and `master`. A session
// opens at a render's first unit and closes when the render ends; the
// resources a unit names are defined on it once, by content id. The
// session's `notice` hears which rasteriser drew each unit. An `Err`, a panic
// or a wrong answer is the error `raster-backend-failed`; there is no retry
// on the built-in. OUTPUT IDENTITY IS PER BACKEND: the built-in's bytes are
// the reference.
pub use crate::port::{RasterFrameFormat, RasterBackend, RasterConcurrency, RasterDamage, RasterRect, RasterResource,
                      RasterSession, RasterUnit};

/// Every capability word raster tape defines, in bit order.
pub fn raster_capabilities() -> Vec<String> {
    (0..crate::nome::rastertape::rt_caps()).filter(|&k| k != 18).map(|k| {
        let mut b = Vec::new();
        crate::nome::rastertape::rt_cap_name(k, &mut b);
        String::from_utf8_lossy(&b).into_owned()
    }).collect()
}

fn raster_install(b: std::sync::Arc<dyn RasterBackend>) -> port::RasterInstall {
    let mut caps = 0i64;
    for w in b.capabilities() {
        let k = crate::nome::rastertape::rt_cap_of(w.as_bytes());
        if k >= 0 { caps |= 1 << k; }
    }
    port::RasterInstall { backend: b, caps }
}

fn raster_word(field: i32, code: i32) -> String {
    let mut b = Vec::new();
    if field < 0 { crate::nome::rasterroute::rr_unit_word(code, &mut b); }
    else { crate::nome::frameformat::ff_word(field, code, &mut b); }
    String::from_utf8_lossy(&b).into_owned()
}

/// `builtin-tape`: the built-in rasteriser behind the port, drawing the units
/// it is handed from the resources its session was given. Every drawing
/// capability and the display format; the built-in's bytes -- the reference
/// a conformance kit compares another backend against. It honours a
/// changed-region hint, redrawing only the regions.
pub struct TapeBackend;

impl RasterBackend for TapeBackend {
    fn name(&self) -> &str { "builtin-tape" }
    fn capabilities(&self) -> Vec<String> {
        (0..crate::nome::rastertape::rt_caps()).filter(|&k| k != 18 && (k < 37 || k == 45)).map(|k| {
            let mut b = Vec::new();
            crate::nome::rastertape::rt_cap_name(k, &mut b);
            String::from_utf8_lossy(&b).into_owned()
        }).collect()
    }
    fn open(&self) -> std::result::Result<Box<dyn RasterSession>, String> {
        Ok(Box::new(TapeSession(std::sync::RwLock::new((port::Cells::new(), Vec::new())))))
    }
}

/// `builtin-tape`'s session: the resources' store and the fonts' bytes.
struct TapeSession(std::sync::RwLock<(port::Cells, Vec<Vec<u8>>)>);

fn tape_words(b: &[u8]) -> port::Cells {
    let mut c = port::Cells::new();
    for w in b.chunks_exact(4) { port::cells_push(&mut c, i32::from_le_bytes([w[0], w[1], w[2], w[3]])); }
    c
}

impl RasterSession for TapeSession {
    fn define(&self, r: &RasterResource) -> std::result::Result<(), String> {
        let kind = match r.kind.as_str() { "empty" => 0, "font" => 1, "image" => 2, "picture" => 3, "gradient" => 4,
                                           _ => return Err("not a raster resource".into()) };
        let mut st = self.0.write().unwrap_or_else(|p| p.into_inner());
        let (hi, lo) = ((r.id >> 32) as u32 as i32, r.id as u32 as i32);
        if kind == 1 {
            st.1.push(r.data.clone());
            let face = st.1.len() as i32 - 1;
            crate::nome::rastertape::rt_store_put(&mut st.0, 1, hi, lo, face, 0, 0, &mut port::Cells::new());
            return Ok(());
        }
        if r.data.len() % 4 != 0 { return Err("not a raster resource".into()); }
        crate::nome::rastertape::rt_store_put(&mut st.0, kind, hi, lo, r.width as i32, r.height as i32, r.flags as i32,
                                              &mut tape_words(&r.data));
        Ok(())
    }
    fn render(&self, u: &RasterUnit, dst: &mut [u8]) -> std::result::Result<(), String> {
        use crate::nome::rastertape as rt;
        let mut s = tape_words(&u.tape);
        if u.tape.len() % 4 != 0 || rt::rt_valid(&mut s) == 0 || port::cells_at(&s, 3) as u32 != u.width || port::cells_at(&s, 4) as u32 != u.height
            || dst.len() != u.width as usize * u.height as usize * 4
        {
            return Err("not a raster tape stream in a format builtin-tape answers".into());
        }
        let st = self.0.read().unwrap_or_else(|p| p.into_inner());
        let faces: Vec<&[u8]> = st.1.iter().map(|f| f.as_slice()).collect();
        let mut store = st.0.clone();
        let mut pixels = port::Cells::new();
        let mut budget = port::Cells::new();
        let status = if rt::rt_filter_unit(&mut s) != 0 {
            crate::nome::filtergraph::fq_tape_render(&mut s, &mut pixels, &mut budget)
        } else if let Some(d) = &u.damage {
            port::cells_push(&mut pixels, u.width as i32);
            port::cells_push(&mut pixels, u.height as i32);
            for &b in dst.iter() { port::cells_push(&mut pixels, b as i32); }
            let mut regions = port::Cells::new();
            for r in &d.regions { for v in [r.x0, r.y0, r.x1, r.y1] { port::cells_push(&mut regions, v); } }
            rt::rt_render_regions(&mut s, &mut store, &faces, &mut regions, &mut pixels, &mut budget)
        } else {
            rt::rt_render(&mut s, &mut store, &faces, &mut pixels, &mut budget)
        };
        if status < 0 || port::cells_len(&pixels) as usize != dst.len() + 2 { return Err("the built-in did not draw the unit".into()); }
        for (i, b) in dst.iter_mut().enumerate() { *b = port::cells_at(&pixels, i as i32 + 2) as u8; }
        Ok(())
    }
}

fn env_raster(name: &str) -> Option<port::RasterInstall> {
    if name == "builtin-tape" { Some(raster_install(std::sync::Arc::new(TapeBackend))) } else { None }
}

// ------------------------------------------------------------ errors (D1484)
//
/// The crate's version, `version.edn`'s as the package was stamped (D1536):
/// Go's `nome.Version()`, Java's `Engine.version()`, C#'s `Engine.Version`,
/// JS's `version`, C's `nome_version()`, C++'s `nome::version()`.
pub fn version() -> &'static str { "0.0.0-dev" }

// A LIBRARY NEVER PANICS AT ITS CALLER (D1474 (b); owner decision 2026-12-03).
// Inside the engine a refusal, a limit breach or a broken executor contract
// still never returns -- kin's `panic!`, the port's `limit_breach` -- because
// that is what lets kin carry on after a check. Every public entry point runs
// its stage under `guarded`, which catches the unwind and answers an `Error`
// with the same sentence. Which kind a diagnostic is, and its name, is kin's
// (`nome.diag`), so the four SDKs agree. A `panic = "abort"` build cannot
// unwind, so there a refusal still aborts the process: build with the default
// `panic = "unwind"` to get the errors.

/// What sort of failure an [`Error`] is. The words ([`ErrorKind::as_str`]) are
/// the same in every SDK: Go's `nome.Kind`, Java's and C#'s
/// `NomeException.kind()`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum ErrorKind {
    /// A bound of SPEC 5.5 reached; the name is the limit's (`pixels-total`).
    Limit,
    /// A named refusal: a conformance profile the document cannot meet, a
    /// combination of settings nome will not write, a pack the render
    /// required, an expansion cycle.
    Refused,
    /// A document that is not a tree: an XML error, a `TreeBuilder` refusal.
    Tree,
    /// A setting, limit or pack nome does not have, or a value a setting
    /// does not take.
    Config,
    /// An executor that broke the parallel-for contract.
    Executor,
    /// No diagnostic nome names: a bug in nome (an invariant that failed, a
    /// Rust panic such as an index out of bounds) or a panic in an embedder's
    /// callback; `Error::backtrace` says where.
    Internal,
}

impl ErrorKind {
    /// The kind's word: `limit`, `refused`, `tree`, `config`, `executor`,
    /// `internal` (D1534: `as_str`, as `Error::name` is the diagnostic's name;
    /// `Display` writes the same word).
    pub fn as_str(&self) -> &'static str {
        match self {
            ErrorKind::Limit => "limit",
            ErrorKind::Refused => "refused",
            ErrorKind::Tree => "tree",
            ErrorKind::Config => "config",
            ErrorKind::Executor => "executor",
            ErrorKind::Internal => "internal",
        }
    }

    fn of(word: &[u8]) -> ErrorKind {
        match word {
            b"limit" => ErrorKind::Limit,
            b"refused" => ErrorKind::Refused,
            b"tree" => ErrorKind::Tree,
            b"config" => ErrorKind::Config,
            b"executor" => ErrorKind::Executor,
            _ => ErrorKind::Internal,
        }
    }
}

/// Every failure a public entry point answers.
#[derive(Debug, Clone)]
pub struct Error {
    kind: ErrorKind,
    name: String,
    message: String,
    backtrace: Option<String>,
    /// What the embedder's code answered, for a failure it caused (BG3a: a
    /// generator's error); `std::error::Error::source` answers it.
    cause: Option<std::sync::Arc<dyn std::error::Error + Send + Sync>>,
}

/// Equal when kind, name, message and place are: a cause is the embedder's
/// value, which nome cannot compare.
impl PartialEq for Error {
    fn eq(&self, o: &Error) -> bool {
        self.kind == o.kind && self.name == o.name && self.message == o.message && self.backtrace == o.backtrace
    }
}
impl Eq for Error {}


impl Error {
    /// The error for a diagnostic's sentence, by kin's table (`nome.diag`).
    /// Crate-private (D1534): an embedder receives errors and makes none, as
    /// Java's and C#'s `NomeException` constructors are internal; the C, pod and
    /// Wasm facades compile into this crate.
    pub(crate) fn diagnosed(message: &str) -> Error {
        let mut word = Vec::new();
        crate::nome::diag::dg_kind_word(crate::nome::diag::dg_kind(message.as_bytes()), &mut word);
        let mut name = Vec::new();
        crate::nome::diag::dg_name(message.as_bytes(), &mut name);
        Error { kind: ErrorKind::of(&word), name: String::from_utf8_lossy(&name).into_owned(),
                message: message.to_string(), backtrace: None, cause: None }
    }
    /// A configuration refusal: what a setter of `Config` answers.
    pub(crate) fn config(message: &str) -> Error {
        let mut e = Error::diagnosed(message);
        e.kind = ErrorKind::Config;
        e
    }
    /// A tree refusal, worded `nome: tree: WHAT` as every host words one.
    pub(crate) fn tree(what: &str) -> Error {
        Error { kind: ErrorKind::Tree, name: String::new(),
                message: format!("nome: tree: {}", what), backtrace: None, cause: None }
    }
    pub fn kind(&self) -> ErrorKind { self.kind }
    /// The named diagnostic (`pdf-ua-figure-alt`, `pixels-total`,
    /// `executor-contract`), or "" for one with no name.
    pub fn name(&self) -> &str { &self.name }
    /// The diagnostic's sentence, as nome words it in every host, unchanged
    /// from the panic that carried it.
    pub fn message(&self) -> &str { &self.message }
    /// Where an internal error was raised (the panic's location, and a
    /// backtrace), or `None`.
    pub fn backtrace(&self) -> Option<&str> { self.backtrace.as_deref() }

    fn from_panic(payload: Box<dyn std::any::Any + Send>) -> Error {
        let msg = if let Some(s) = payload.downcast_ref::<String>() { s.clone() }
                  else if let Some(s) = payload.downcast_ref::<&'static str>() { s.to_string() }
                  else if let Some(e) = payload.downcast_ref::<Error>() { return e.clone(); }
                  else { "a panic with no message".to_string() };
        let mut e = Error::diagnosed(&msg);
        let place = port::quiet_take();
        if e.kind == ErrorKind::Internal {
            e.backtrace = Some(place.unwrap_or_else(|| "(no location recorded)".to_string()));
        }
        e
    }
}

impl std::fmt::Display for ErrorKind {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { f.write_str(self.as_str()) }
}

impl std::fmt::Display for Error {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { f.write_str(&self.message) }
}
impl std::error::Error for Error {
    /// The embedder's error a failure carries (a generator's, BG3a), or none.
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        self.cause.as_ref().map(|c| &**c as &(dyn std::error::Error + 'static))
    }
}
impl From<TreeError> for Error {
    fn from(e: TreeError) -> Error { Error::tree(&e.0) }
}

/// Runs one entry point's work and answers its panic as an `Error`.
///
/// THE ENGINE IS LEFT REUSABLE: every thread-local a stage installs is put back
/// by a guard's `Drop` (an engine's limits, settings, dictionaries and executor by `EngineInstall`, a worker's settings,
/// limits and dictionaries by `par_for`'s `Unseed`, acquisitions by
/// `ReleaseGuard`), each of which runs while the panic unwinds, and the parsed
/// image cache's mutex is read through its poison. WHILE IT RUNS, nome's panic
/// hook keeps the panic off stderr (an error is the caller's to report) and
/// records where an internal one was raised.
/// `guarded` for a `Config` setter: what it refuses is the configuration, so
/// the kind is `Config` unless it was a bug.
fn configured<T>(f: impl FnOnce() -> T) -> std::result::Result<T, Error> {
    guarded(f).map_err(|mut e| {
        if e.kind != ErrorKind::Internal { e.kind = ErrorKind::Config; }
        e
    })
}

fn guarded<T>(f: impl FnOnce() -> T) -> std::result::Result<T, Error> {
    port::install_quiet_hook();
    let _quiet = port::Quiet::enter();
    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(f)) {
        Ok(v) => Ok(v),
        Err(payload) => Err(Error::from_panic(payload)),
    }
}

/// THE PLATFORM'S CSPRNG, the Entropy port's default (D1300, D1415):
/// `/dev/urandom` where there is one; elsewhere std's OS-seeded SipHash keys,
/// mixed with the clock and a counter. wasm32-unknown-unknown has neither a
/// random source nor a clock, so there the default refuses and its embedder
/// supplies one (the wasm binding sets `Config::entropy` from the bytes the
/// JavaScript SDK hands it, B22).
fn os_entropy(buf: &mut [u8]) -> std::result::Result<(), String> {
    if cfg!(all(target_arch = "wasm32", target_os = "unknown")) {
        return Err("this module was given no random bytes; the JavaScript SDK supplies crypto.getRandomValues, a raw embedder calls nome_entropy before emitting".to_string());
    }
    use std::io::Read;
    if let Ok(mut f) = std::fs::File::open("/dev/urandom") {
        if f.read_exact(buf).is_ok() {
            return Ok(());
        }
    }
    use std::hash::{BuildHasher, Hasher};
    for (i, chunk) in buf.chunks_mut(8).enumerate() {
        let mut h = std::collections::hash_map::RandomState::new().build_hasher();
        h.write_u128(std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0));
        h.write_usize(i);
        let w = h.finish().to_le_bytes();
        chunk.copy_from_slice(&w[..chunk.len()]);
    }
    Ok(())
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
        "output-format" => match value {
            "pdf" => vec![(sk::sk_output_format(), 0)],
            "png" => vec![(sk::sk_output_format(), 1)],
            "svg" => vec![(sk::sk_output_format(), 2)],
            _ => bad("output format", "pdf, png, svg"),
        },
        "svg-text" => match value {
            "text" => vec![(sk::sk_svg_text(), 0)],
            "outline" => vec![(sk::sk_svg_text(), 1)],
            _ => bad("SVG text", "text, outline"),
        },
        // VT-101: the quality preset; today it picks the raster tier.
        "quality" => {
            let q = sk::sk_quality_of(value.as_bytes());
            if q < 0 { return bad("quality preset", "thumbnail, draft, preview, review, master"); }
            vec![(sk::sk_quality(), q)]
        }
        "raster-dpi" => {
            let dpi: i32 = value.parse().unwrap_or(0);
            if sk::sk_holds(sk::sk_raster_dpi(), dpi) != 1 {
                return bad("raster DPI", "an integer from 1 through 2400");
            }
            vec![(sk::sk_raster_dpi(), dpi)]
        }
        "filter-dpi" => {
            let dpi: i32 = value.parse().unwrap_or(0);
            if sk::sk_holds(sk::sk_filter_dpi(), dpi) != 1 {
                return bad("filter DPI", "an integer from 1 through 2400");
            }
            vec![(sk::sk_filter_dpi(), dpi)]
        }
        // EW2 (D1876): the estimated pages above which an eager ledger renders
        // a page window at a time; 0 windows every document the screen admits.
        "eager-window-pages" => {
            let n: i32 = value.parse().unwrap_or(-1);
            if sk::sk_holds(sk::sk_eager_window_pages(), n) != 1 {
                return bad("page count", "an integer from 0 through 1000000");
            }
            vec![(sk::sk_eager_window_pages(), n)]
        }
        "font-sources" => {
            let mode=crate::nome::bundledfonts::bf_mode(value.as_bytes());
            if mode<0 { bad("font-sources setting", "bundled, bundled+system, system+bundled"); }
            vec![(sk::sk_font_sources(),sk::sk_font_sources_check(mode))]
        },
        // FILLABLE FORMS (D1294): `interactive` makes HTML controls AcroForm
        // fields; `static`, the default, prints them as marks only.
        "forms" => match value {
            "static" => vec![(sk::sk_forms(), crate::nome::acroform::af_static())],
            "interactive" => vec![(sk::sk_forms(), crate::nome::acroform::af_interactive())],
            _ => bad("forms setting", "static, interactive"),
        },
        "extensions" => match value {
            "on" => vec![(sk::sk_extensions(), xn::xn_on())],
            "off" => vec![(sk::sk_extensions(), xn::xn_off())],
            _ => bad("extensions setting", "on, off"),
        },
        // B26 (SPEC 12.4): Prince's names through the compatibility bridge; on
        // implies `extensions` (kin's `sk-extensions-on` reads both).
        "prince-compat" => match value {
            "on" => vec![(sk::sk_prince_compat(), 1)],
            "off" => vec![(sk::sk_prince_compat(), 0)],
            _ => bad("prince-compat setting", "on, off"),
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
                     duplex, imposition, extensions, prince-compat, n-up, font-sources, forms, \
                     encryption, user-password, owner-password, permissions, factur-x, \
                     object-streams, output-format, raster-dpi, filter-dpi, svg-text, eager-window-pages, quality, \
                     time, strict-timeline, frame-size, output-scale.", name),
    }
}

/// What `nome migrate --from prince` makes of a stylesheet written for Prince
/// (B26, SPEC 12.4): the same rewrite the `prince-compat` setting applies at
/// sheet preparation, as text.
pub struct PrinceMigration {
    /// The sheet with every exact Prince name rewritten to its `-nome-` or
    /// standard name, byte for byte the source between the rewrites (so
    /// comments and formatting survive), and `-prince-pdf-role-map` expanded
    /// to `-nome-pdf-role` rules after its at-rule.
    pub css: Vec<u8>,
    /// Each Prince name left as written -- it differs, is refused or is
    /// unsupported -- once, a line each, as `Projection::prince_compat` says it.
    pub unmapped: String,
    /// The job settings the sheet asked for and cannot carry, `name=value` a
    /// line each in `Config::setting`'s spelling (`output-intent=FILE` is the
    /// profile `Config::output_intent` takes); `extensions=on` when the
    /// rewrite uses a `-nome-` name.
    pub settings: String,
}

/// Rewrites a Prince stylesheet (B26). Pure: no engine, no settings.
pub fn migrate_prince(css: &[u8]) -> PrinceMigration {
    let mut seen = port::Cells::new();
    let mut out = Vec::new();
    let mut jobs = Vec::new();
    prince::pc_rewrite(css, 0, &mut seen, &mut out, &mut jobs);
    let mut text = Vec::new();
    prince::pc_text(&mut seen, &mut text);
    PrinceMigration {
        css: out,
        unmapped: String::from_utf8_lossy(&text).to_string(),
        settings: String::from_utf8_lossy(&jobs).to_string(),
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
            limits: Vec::new(),
            job: port::Cells::new(),
            hyph: port::Cells::new(),
            entropy: None,
            packs_answer: None,
            executor: None,
            raster: None,
            decoder: None,
            spill: None,
            vt_time: String::new(),
            vt_scale: String::new(),
            vt_strict: false,
            vt_width: 0,
            vt_height: 0,
            vt_timeline: None,
            expanders: Vec::new(),
            viewport_width: 800 * 64,
            viewport_height: 600 * 64,
            root_font_size: 16 * 64,
            device_pixel_ratio: srcset::ss_one(),
            encoding: String::new(),
            sheets: Vec::new(),
            base_url: String::new(),
            resolvers: Vec::new(),
            packs: Vec::new(),
            pack_faces: Vec::new(),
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
        install_hyphenation_hooks();
        let mut c = Config::default();
        c.sheet(&user_agent_sheet(), cascade::or_ua());
        c
    }

    /// Where each emission parks its page streams (BG1a): `open` is called
    /// once an emission and answers a fresh [`Spill`]; an `Err` fails the
    /// render with `spill-failed`. Unset, the default is [`MemorySpill`]. A
    /// windowed render's held pages (D1915) go to one more spill it answers,
    /// opened at the first held page and dropped when the render ends.
    pub fn spill<F>(&mut self, open: F)
    where F: Fn() -> std::io::Result<Box<dyn Spill>> + 'static {
        self.spill = Some(Rc::new(open));
    }

    /// Where this config's renders run their independent units (PP0, D1472;
    /// SPEC §6): a fixed parallel-for, `Executor::run(n, job)`, that calls
    /// `job(i)` exactly once for every `i` in `0..n` on any threads and returns
    /// when all have returned. `None`, the default, runs them one after another
    /// on the rendering thread -- the byte reference -- and any executor gives
    /// the same bytes: the units are a function of the document and every
    /// merge reads them in index order. nome wraps each job first: the unit
    /// runs under this engine's settings, limits and dictionaries on whatever
    /// thread runs it, its panic is caught into its own slot, the lowest-index
    /// panic is resumed after the join, and an executor that skips, repeats or
    /// abandons a unit is refused with `executor-contract`. Today the units are
    /// a resolve's image decodes; B21's per-page and per-paragraph jobs
    /// (PP1-PP6) join as they land.
    pub fn executor(&mut self, e: Option<std::sync::Arc<dyn Executor>>) {
        self.executor = e;
    }

    /// The raster backend this config's renders hand their raster units to
    /// (B27 RQ8; docs/raster-backend.md): a unit -- a PNG page, or a raster
    /// island of a PDF or SVG page -- the backend declares every capability
    /// for is lowered to raster tape and drawn by it, any other by the built-in.
    /// `None`, the default, is the built-in for every unit, the byte reference.
    pub fn raster_backend(&mut self, b: Option<std::sync::Arc<dyn RasterBackend>>) {
        self.raster = b.map(raster_install);
    }

    /// The stock executor at `threads` workers (`ThreadsExecutor`), or the
    /// serial default for 0 or 1. Serial on `wasm32-unknown-unknown`.
    pub fn threads(&mut self, threads: usize) {
        self.executor = if threads < 2 { None } else { Some(std::sync::Arc::new(ThreadsExecutor::new(threads))) };
    }

    /// Replaces the random source an encrypting emit reads (SPEC §8's
    /// Entropy port; the default is `os_entropy`, the platform's CSPRNG).
    /// It is asked to fill 32 bytes an emission, only when the job encrypts,
    /// and ON THIS CONFIG ALONE, so two engines in one thread may read two
    /// sources. An `Err` refuses the emit with `entropy-unavailable`.
    ///
    /// IT MUST BE A CRYPTOGRAPHICALLY SECURE SOURCE for a file anyone relies
    /// on: whoever can predict the bytes can decrypt the file without its
    /// password.
    pub fn entropy<F>(&mut self, f: F)
    where F: Fn(&mut [u8]) -> std::result::Result<(), String> + 'static {
        self.entropy = Some(Rc::new(f));
    }

    /// Fixes the random source to `seed`'s eight bytes, little-endian,
    /// repeated -- FOR TESTS: an encrypted PDF is then a pure function of the
    /// document and the seed, the same bytes in every host. The CLI and the
    /// test drivers set it from `NOME_FIXED_ENTROPY`; the engine itself reads
    /// no environment variable for it.
    pub fn fixed_entropy(&mut self, seed: i64) {
        let w = seed.to_le_bytes();
        self.entropy(move |b: &mut [u8]| {
            for (i, x) in b.iter_mut().enumerate() { *x = w[i % 8]; }
            Ok(())
        });
    }

    /// The job one emission reads: `job` and, when it encrypts, the engine's
    /// random bytes (`nome.pdfjob`'s kind-5 record). Host code because only
    /// the platform has the bytes; whether they are needed and what they key
    /// is kin's.
    fn with_entropy(&self, job: port::Cells) -> port::Cells {
        let mut job = job;
        if crate::nome::pdfjob::jb_encrypting(&mut job) != 1 { return job; }
        let mut b = vec![0u8; crate::nome::pdfjob::jb_entropy_bytes() as usize];
        let got = match &self.entropy { Some(f) => f(&mut b), None => os_entropy(&mut b) };
        if let Err(e) = got { panic!("entropy-unavailable: {}", e); }
        let mut own = port::Cells::new();
        crate::nome::pdfjob::jb_with_entropy(&mut job, &b, &mut own);
        own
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

    /// A configured bound, installed with settings when the engine is built.
    /// Names match NOME_LIMIT_* in lowercase; config takes precedence over env.
    /// A name nome does not have is an `Err` of kind `Config` (D1484).
    pub fn limit(&mut self, name: &str, value: i32) -> std::result::Result<(), Error> {
        use crate::nome::limits as lk;
        let kind = lk::lk_find(name.as_bytes());
        if kind < 0 { return Err(Error::config(&format!("`{}` is not a limit nome has.", name))); }
        self.limits.retain(|(k, _)| *k != kind);
        self.limits.push((kind, value));
        Ok(())
    }

    /// A job setting, BY THE NAME AN EMBEDDER WOULD USE -- SPEC §2.2, §2.3, §12.2.
    ///
    /// `setting("conformance", "PDF/A-2a")`, `setting("duplex", "flip-long-edge")`,
    /// `setting("n-up", "4")`. An unknown name or value is a named error rather
    /// than a default, for the reason `setting-refused` gives.
    ///
    /// ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level, because that
    /// is how a conformance claim is written down.
    ///
    /// The refusal is an `Err` of kind `Config` and the config is unchanged
    /// (D1484).
    pub fn setting(&mut self, name: &str, value: &str) -> std::result::Result<(), Error> {
        configured(|| self.setting_unchecked(name, value))
    }

    fn setting_unchecked(&mut self, name: &str, value: &str) {
        if self.scene_setting(name, value) { return; }
        // A JOB SETTING THAT IS NOT A NUMBER (D1300) goes to `nome.pdfjob`,
        // which checks the value and refuses a misspelling by name.
        let job_kind = crate::nome::pdfjob::jb_find(name.as_bytes());
        if job_kind >= 0 {
            crate::nome::pdfjob::jb_set(&mut self.job, job_kind, value.as_bytes());
            return;
        }
        for (kind, v) in setting_named(name, value) {
            self.settings.retain(|(k, _)| *k != kind);
            self.settings.push((kind, v));
        }
    }

    /// A file the PDF carries (D1300): an embedded file and an associated file
    /// of the document (ISO 32000-2 14.13). `mime` "" is
    /// application/octet-stream; `relationship` (Source, Data, Alternative,
    /// Supplement, EncryptedPayload, FormData, Schema, Unspecified) "" is
    /// Unspecified; `modified` is UTC `YYYY-MM-DDTHH:MM:SSZ` or "". With
    /// `setting("factur-x", "EN 16931")` under PDF/A-3, `factur-x.xml` makes a
    /// Factur-X / ZUGFeRD invoice.
    pub fn attach(&mut self, name: &str, data: &[u8], mime: &str, relationship: &str,
                  description: &str, modified: &str) -> std::result::Result<(), Error> {
        configured(|| crate::nome::pdfjob::jb_attach(&mut self.job, name.as_bytes(), data, mime.as_bytes(),
            relationship.as_bytes(), description.as_bytes(), modified.as_bytes())).map(|_| ())
    }

    /// The ICC profile of the press the PDF is for (B13): a CMYK output profile
    /// the file embeds as its PDF/X output intent and converts sRGB colour to,
    /// with `setting("pdf-x", "PDF/X-4")` or `setting("color-conversion",
    /// "cmyk")`. nome ships no press profile; see docs/settings.md.
    pub fn output_intent(&mut self, profile: &[u8]) -> std::result::Result<(), Error> {
        configured(|| { crate::nome::pdfjob::jb_intent(&mut self.job, profile); })
    }

    /// D1488: the press profile request this config's job makes (kin's
    /// `pq-press-requests`: one line when the job converts to CMYK and has no
    /// output intent), against `cat` (empty: nome's catalogue). The `Packs`
    /// of every binding asks this; the crate's, for the WebAssembly module's.
    pub(crate) fn pack_press_requests(&self, cat: &[u8], mirrors: &[u8], replace: bool) -> Vec<u8> {
        let mut builtin = Vec::new();
        if cat.is_empty() { crate::nome::packreq::pq_builtin(&mut builtin); }
        let mut out = Vec::new();
        crate::nome::packreq::pq_press_requests(&mut self.job.clone(), if cat.is_empty() { &builtin } else { cat },
                                                mirrors, if replace { 1 } else { 0 }, &mut out);
        out
    }

    /// D1488: registers a press profile pack's bytes as the output intent with
    /// its registered condition and the profile's description (kin's
    /// `jb-intent-pack`), as a `Packs` does on its copy of the config.
    pub(crate) fn output_intent_pack(&mut self, profile: &[u8], condition: &str, info: &str) {
        crate::nome::pdfjob::jb_intent_pack(&mut self.job, profile, condition.as_bytes(), info.as_bytes());
    }

    /// What this config says a setting is, or the port's answer when it says
    /// nothing. WORTH EXPOSING because a spelling that parsed to the wrong number
    /// is otherwise invisible until something reads the setting -- and nothing does
    /// yet (P7.7's second leaf).
    #[doc(hidden)]
    pub fn setting_of(&self, kind: i32) -> i32 {
        match self.settings.iter().find(|(k, _)| *k == kind) {
            Some((_, v)) => *v,
            None => port::setting_of(kind),
        }
    }

    /// Registers an optional font pack: `arabic`, `hebrew`, `devanagari`,
    /// `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc` (SPEC 5.3).
    /// `font` is the pack's unmodified regular face, checked here against the
    /// catalogue's pinned length and CRC-32; an unknown pack or a mismatch
    /// is an `Err` of kind `Config`. The pack's family joins the `nome-font:` catalogue, so
    /// `font-family: "Noto Sans Arabic"` loads it on demand; a config without
    /// the call behaves as it always did.
    /// Puts a pack's face in the `nome-font:` catalogue WITHOUT its bytes, for a
    /// host whose bytes arrive later (Wasm's deferred resolver). Answers the
    /// catalogue face id, or -1 for a name that is not a pack.
    pub(crate) fn font_pack_face(&mut self, pack: &str) -> i32 {
        let id = bundledfonts::bf_pack_id(pack.as_bytes());
        if id < 0 || self.pack_faces.contains(&id) { return id; }
        let mut cs = port::Cells::new();
        let n = bundledfonts::bf_pack_fill(id, &mut cs);
        let mut b = Vec::with_capacity(n as usize);
        for i in 0..n { b.push(port::cells_at(&mut cs, i) as u8); }
        self.sheet(&String::from_utf8(b).unwrap(), cascade::or_ua());
        self.pack_faces.push(id);
        id
    }

    pub fn font_pack(&mut self, pack: &str, font: Vec<u8>) -> std::result::Result<(), Error> {
        let id = bundledfonts::bf_pack_id(pack.as_bytes());
        if id < 0 {
            return Err(Error::config(&format!("`{}` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.", pack)));
        }
        if bundledfonts::bf_check(id, &font) != 1 {
            return Err(Error::config(&format!("font-pack-integrity: `{}` is not the pinned face", pack)));
        }
        configured(|| self.font_pack_checked(id, pack, font))
    }

    fn font_pack_checked(&mut self, id: i32, pack: &str, font: Vec<u8>) {
        self.font_pack_face(pack);
        self.packs.retain(|(k, _)| *k != id);
        self.packs.push((id, Rc::new(font)));
        let packs = self.packs.clone();
        self.resolver("nome-font", move |u: &str| {
            let id = bundledfonts::bf_id(u.as_bytes());
            match packs.iter().find(|(k, _)| *k == id) {
                Some((_, b)) => resources::Outcome::Found(b.as_ref().clone()),
                None => resources::Outcome::Absent,
            }
        });
    }

    /// Registers a hyphenation dictionary for a BCP 47 language tag (SPEC
    /// 5.3, B15) from its bytes in an open format: `tex` (hyph-utf8's
    /// `hyph-xx.tex`, with `\patterns{}` and `\hyphenation{}`), `pat`
    /// (hyph-utf8's `hyph-xx.pat.txt`; words without digits are exceptions)
    /// or `dic` (LibreOffice/Hunspell's `hyph_xx_YY.dic`, with LEFTHYPHENMIN,
    /// RIGHTHYPHENMIN and non-standard patterns that add letters before the
    /// hyphen). Kin parses and packs it here; what it cannot hold is an `Err`
    /// with the reason and the config is unchanged. It answers for its tag and
    /// every tag it is a prefix of, the longest registered match winning, and
    /// outranks the built-in dictionary; a later registration for the same tag
    /// replaces it. The library never fetches one: `missing_hyphenation` names
    /// a language no dictionary answered.
    pub fn hyphenation(&mut self, tag: &str, format: &str, dictionary: &[u8]) -> std::result::Result<(), Error> {
        let mut msg = Vec::new();
        if configured(|| hyphenreg::hr_register(&mut self.hyph, tag.as_bytes(), format.as_bytes(), dictionary, &mut msg))? != 1 {
            return Err(Error::config(&String::from_utf8_lossy(&msg)));
        }
        Ok(())
    }

    /// Registers a segmentation dictionary for a BCP 47 language tag (SPEC
    /// 5.3, B14/B15): the word list Southeast Asian line breaking splits a run
    /// of Thai, Lao, Khmer or Myanmar by, in ICU's open format `icu` (the
    /// brkitr dictionary sources -- `laodict.txt`, `khmerdict.txt`,
    /// `burmesedict.txt`, `thaidict.txt` -- one word a line, `#` comments).
    /// Kin packs it here; what it cannot hold is an `Err` with the reason and
    /// the config is unchanged. The last dictionary registered for a script
    /// answers its runs, a Thai one before the built-in one; a later
    /// registration for the same tag replaces it. The library never fetches
    /// one: `missing_segmentation` names a language no dictionary answered.
    pub fn segmentation(&mut self, tag: &str, format: &str, words: &[u8]) -> std::result::Result<(), Error> {
        let mut msg = Vec::new();
        if configured(|| segreg::sr_register(&mut self.hyph, tag.as_bytes(), format.as_bytes(), words, &mut msg))? != 1 {
            return Err(Error::config(&String::from_utf8_lossy(&msg)));
        }
        Ok(())
    }

    /// Registers a resource pack (SPEC 5.3 "Resource packs", B15): one file
    /// -- `nome-pack-NAME.nomepack`, a nome release artifact, or what `nome
    /// resources fetch NAME` assembles -- carrying a language's or a region's
    /// hyphenation dictionaries (each as `hyphenation` registers one, for its
    /// tag), its segmentation dictionaries (as `segmentation` does), its pack fonts (as `font_pack` registers one) and their licence
    /// notices. Kin checks the whole pack before anything is registered: a
    /// malformed pack, a dictionary nome cannot read or a face that is not the
    /// pinned one is an `Err` naming it, and the config is then unchanged.
    /// Nothing is fetched.
    pub fn pack(&mut self, pack: &[u8]) -> std::result::Result<(), Error> {
        for (name, from, to) in self.pack_dictionaries(pack)? {
            let id = bundledfonts::bf_pack_id(name.as_bytes());
            configured(|| self.font_pack_checked(id, &name, pack[from..to].to_vec()))?;
        }
        Ok(())
    }

    /// `pack`'s registration less its fonts, which it answers -- name and
    /// byte range, already checked -- for a binding that keeps fonts itself
    /// (the WebAssembly SDK).
    pub(crate) fn pack_dictionaries(&mut self, pack: &[u8]) -> std::result::Result<Vec<(String, usize, usize)>, Error> {
        let mut entries = port::Cells::new();
        let mut msg = Vec::new();
        if configured(|| respack::rp_register(pack, &mut self.hyph, &mut entries, &mut msg))? != 1 {
            return Err(Error::config(&String::from_utf8_lossy(&msg)));
        }
        let stride = respack::rp_stride();
        let mut fonts = Vec::new();
        let mut e = 0;
        while e + stride <= port::cells_len(&entries) {
            if port::cells_at(&entries, e + respack::rp_f_kind()) == respack::rp_font() {
                let key = port::cells_at(&entries, e + respack::rp_f_key()) as usize;
                let klen = port::cells_at(&entries, e + respack::rp_f_key_len()) as usize;
                let data = port::cells_at(&entries, e + respack::rp_f_data()) as usize;
                let dlen = port::cells_at(&entries, e + respack::rp_f_data_len()) as usize;
                fonts.push((String::from_utf8_lossy(&pack[key..key + klen]).to_string(), data, data + dlen));
            }
            e += stride;
        }
        Ok(fonts)
    }

    /// Who answers this config's pack requests (D1462): what a render's
    /// warnings need from nome's catalogue, obtained, registered on a copy of
    /// the config and rendered again by `Engine::render`. `None` (the
    /// default) asks nothing.
    pub fn packs(&mut self, p: Option<Rc<packs::Packs>>) {
        self.packs_answer = p;
    }

    /// The config's pack requests' answerer, if any (to read its notes).
    pub fn packs_of(&self) -> Option<Rc<packs::Packs>> {
        self.packs_answer.clone()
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
            rows: None,
        };
        self.register(r);
    }

    fn register(&mut self, r: Registration) {
        for e in self.expanders.iter_mut() {
            if e.name == r.name {
                *e = r;
                return;
            }
        }
        self.expanders.push(r);
    }

    /// Registers a GENERATOR for a custom element name (BG3a, SPEC 2.0.5): a
    /// data-driven expander. `open` is called with the element's context and
    /// answers its [`Frame`] (the head and tail of the host's shadow root) and
    /// its [`Generator`], whose `next` is pulled for chunks of rows until it
    /// answers `None`; the rows go into the shadow root between the head and
    /// the tail. An `Err` from `open`, `next` or `close` fails the render with
    /// `generator-failed` naming the tag and the place, the error kept as the
    /// failure's `source()`. A generator is an expander: a later expander or
    /// generator of the same name replaces it, and `opts.token` works as an
    /// expander's token.
    pub fn generator<F>(&mut self, name: &str, open: F, opts: GenOptions)
    where
        F: Fn(&mut Context) -> std::result::Result<(Frame, Box<dyn Generator>), GenError> + 'static,
    {
        let r = Registration {
            name: name.to_string(),
            token: opts.token.clone().unwrap_or_default(),
            has_token: opts.token.is_some(),
            f: Rc::new(|_: &mut Context| Answer::default()),
            rows: Some(GenReg { open: Rc::new(open), replayable: opts.replayable }),
        };
        self.register(r);
    }
}

// ------------------------------------------------------- generators (BG3a)
//
// See the Go host's generator.go: the chunks are drained at expansion today,
// byte for byte the rows written as a declarative shadow root; `GenCursor`
// answers chunk i from the render's memo or the generator, whoever asks, so
// BG2b-4's lazy windows need no API change. The hint, the charges and the
// sentence are kin's (`nome.bulkgen`).

/// An error a generator's code answers: any error, kept as the failure's cause.
pub type GenError = Box<dyn std::error::Error + Send + Sync>;

/// What a generator's `open` answers besides its rows: the markup before the
/// rows (`head`, e.g. `<style>…</style><table><tbody>`) and after them
/// (`tail`), and the state recorded in the element's `nome:expanded`
/// annotation, as an [`Answer`]'s.
#[derive(Default, Clone, Debug)]
pub struct Frame {
    pub head: String,
    pub tail: String,
    pub state: String,
}

/// One generator element's row source.
pub trait Generator {
    /// The next chunk -- one or more complete rows, markup -- or `None` once
    /// the rows have ended. `want` is a hint: about one and a half pages of
    /// rows.
    fn next(&mut self, want: usize) -> std::result::Result<Option<String>, GenError>;
    /// Called exactly once for every generator `open` answered: after the
    /// last chunk, after an error and after a refusal alike. An `Err` fails a
    /// render that was otherwise fine with `generator-failed`.
    fn close(&mut self) -> std::result::Result<(), GenError> { Ok(()) }
}

/// A generator registration's options. `token` is the version token, as an
/// expander's. `replayable` says the generator answers the same chunks every
/// time it is opened for the same element: by default nome MEMOISES (each
/// chunk read once a render; a second pass within the render -- the render a
/// `Packs` answer runs again, BG2b-4's lazy windows -- replays the memo); a
/// replayable generator is opened again for each pass and nothing is kept.
#[derive(Default, Clone, Debug)]
pub struct GenOptions {
    pub token: Option<String>,
    pub replayable: bool,
}

type GenOpen = Rc<dyn Fn(&mut Context) -> std::result::Result<(Frame, Box<dyn Generator>), GenError>>;

#[derive(Clone)]
struct GenReg {
    open: GenOpen,
    replayable: bool,
}

/// One generator element's answer in one render: its frame and the chunks
/// read so far; `done` once the generator said the rows ended.
#[derive(Default)]
struct GenTake {
    tag: String,
    frame: Frame,
    chunks: Vec<String>,
    done: bool,
}

/// A render's generator answers in expansion order (kin's), shared by every
/// pass of the render; `at` is the next element of the pass in progress.
#[derive(Default)]
pub(crate) struct GenMemo {
    window: Option<Box<GenWindow>>,
    takes: Vec<Option<Rc<RefCell<GenTake>>>>,
    at: usize,
}

// Only owned renders install this. The eight PDF arenas hold the page
// index, sizes, sheet geometry, xref, resources and font subset state.
#[derive(Default)]
struct GenWindow {
    st: port::Cells,
    summary: port::Cells,
    pdf: [port::Cells; 9],
    // The file's bytes so far when it is held to the end (object streams,
    // encryption, PDF/X, a claim: `pd-streams-file` 0), which the next window
    // appends to (D1884). Empty while the file streams.
    held: port::Cells,
    // The job with the render's one entropy draw, from the first write window.
    job: Option<port::Cells>,
    account: port::Cells,
    closer: GenCloser,
    frame: Frame,
    buf: String,
    invalid: bool,
    once: bool,
    fields: Vec<Vec<u8>>,
    client: bool,
    // The write pass goes straight to the embedder's writer (`render_to`),
    // so a decline after its first window cannot fall back (B37).
    streamed: bool,
    // The chunk of this pass a decline names.
    at: i32,
    // A count pass's projection's glyph pairs, which EW5's loop merges as the
    // writer will (D1898).
    uni: port::Cells,
    // EW5's named strings across a cut (D1899, `mg-carry-*`), empty on every
    // other windowed render; its bookmark records by window (D1900).
    carry: port::Cells,
    marks: port::Cells,
    mbytes: port::Cells,
    // Every windowed render's link and destination records by window
    // (EW9, D1906, D1907).
    links: port::Cells,
    lbytes: port::Cells,
    // EW5's count pass's merged body glyph map, which every write window's
    // plain-glyph verdict reads (D1920, `tp-plain-index-of`); empty while
    // the pages are held and on every other windowed render.
    plain: port::Cells,
    // EW5's forward facts (EW8, D1932): the table the windows' page
    // references read and record, and the resident document's id index
    // (`xp-fwd-*`); empty on every render whose units hold no page reference.
    fwd: port::Cells,
    fids: port::Cells,
    // The render's held pages (D1914; on the embedder's spill, D1915), put on
    // each window's emission.
    held_store: Option<std::rc::Rc<std::cell::RefCell<port::HeldStore>>>,
}

/// What a windowed eager render reports of its write windows' projections
/// (D1885; `Engine::try_render_eager`).
#[derive(Default)]
struct EagerReport {
    packs: bool,
    joined: port::Cells,
}

impl EagerReport {
    /// One write window's warnings; false where the joined ones could not be
    /// the whole render's.
    fn take(&mut self, p: &mut Projection) -> bool {
        if !p.missing_hyphenation.is_empty() || !p.missing_segmentation.is_empty() || !p.prince_compat.is_empty() { return false; }
        if p.missing == 0 { return true; }
        if self.packs { return false; }
        projloop::pj_missing_join(&mut self.joined, &mut p.missing_pairs, p.missing_more) == 0
    }
}

thread_local! {
    /// D1962: the last eager window decline on this thread, (reason, detail)
    /// as the Go host's `declineProbe` sees it, or (0, windows) for a render
    /// EW5's loop took (D1970); (0, 0) when none. A test seam
    /// (`ew_take_decline`); a declined render goes on whole.
    static EW_DECLINE: std::cell::Cell<(i32, i32)> = const { std::cell::Cell::new((0, 0)) };
}

fn ew_declined(reason: i32, detail: i32) {
    EW_DECLINE.with(|c| c.set((reason, detail)));
}

/// The last eager window decline on this thread since the last call (see
/// `ew_declined`), and none after it.
#[allow(dead_code)]
pub(crate) fn ew_take_decline() -> (i32, i32) {
    EW_DECLINE.with(|c| c.replace((0, 0)))
}

impl GenWindow {
    /// A layout decline on the eager route (EW2): the whole path renders the
    /// document, unless a write window already reached the embedder's writer.
    fn eager_decline(&mut self) -> bool {
        ew_declined(pull::pl_reason(&mut self.st), 0);
        if self.streamed && pull::pl_written(&mut self.st) != 0 {
            panic!("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        }
        false
    }

    fn replaying(&mut self) -> bool {
        self.once && pull::pl_replays(&mut self.st) != 0
    }

    fn replay(data: &[u8]) -> String {
        let mut out = Vec::new();
        pull::pl_replay(data, &mut out);
        String::from_utf8(out).unwrap()
    }

    // A source whose rows differ from an earlier pass's (B38): an error in
    // any pass, whatever was written, never a fallback.
    fn changed(&self, tag: &str) -> ! {
        std::panic::panic_any(changed_failure(tag, self.at))
    }

    // A late decline converts the fields back to the ordinary memo,
    // then drains the remainder of the same open source.
    fn decline(&mut self, tag: &str, memo: &mut GenMemo, rejected: Option<String>) -> bool {
        use crate::nome::bulkgen as gr;
        if self.streamed && pull::pl_written(&mut self.st) != 0 {
            // Part of the file is already the embedder's. A fallback would
            // append a second file to it, so refuse by name instead.
            self.changed(tag);
        }
        if self.once && (self.closer.rows.is_some() || self.replaying()) {
            let mut chunks: Vec<_> = self.fields.iter().map(|data| Self::replay(data)).collect();
            chunks.extend(rejected);
            if let Some(rows) = self.closer.rows.as_mut() {
                if pull::pl_last(&mut self.st) == 0 {
                    while let Some(chunk) = rows.next(gr::gr_want(0) as usize)
                        .unwrap_or_else(|e| std::panic::panic_any(gen_failure(tag, chunks.len() as i32, e))) {
                        gr::gr_charge(&mut self.account, size32(chunk.len()), 1);
                        chunks.push(chunk);
                    }
                }
            }
            memo.takes.push(Some(Rc::new(RefCell::new(GenTake {
                tag: tag.to_owned(), frame: self.frame.clone(), chunks, done: true,
            }))));
        }
        self.closer.finish(tag);
        false
    }
}

/// The `generator-failed` refusal at `at` (a chunk, or `gr-at-open`/`gr-at-close`).
fn gen_failure(tag: &str, at: i32, err: GenError) -> Error {
    let mut out = Vec::new();
    crate::nome::bulkgen::gr_failed(tag.as_bytes(), at, &mut out);
    let msg = format!("{}{}", String::from_utf8_lossy(&out), err);
    let mut e = Error::diagnosed(&msg);
    e.cause = Some(std::sync::Arc::from(err));
    e
}

/// `generator-failed` at chunk `at`, cause `gr-changed`: the rows differ
/// from an earlier pass's (B37, B38).
fn changed_failure(tag: &str, at: i32) -> Error {
    let mut cause = Vec::new();
    crate::nome::bulkgen::gr_changed(&mut cause);
    gen_failure(tag, at, String::from_utf8_lossy(&cause).into_owned().into())
}

/// The `generator-failed` refusal for a host that owns the expansion loop
/// (BG3b: the pod, the wasm module), whose embedder's error is words: `at` a
/// chunk index, or `gr-at-open`/`gr-at-close`.
pub(crate) fn generator_failed(tag: &str, at: i32, cause: &str) -> Error {
    gen_failure(tag, at, cause.to_string().into())
}

/// A generator element's answer, assembled by a host that owns the loop
/// (BG3b): the frame and the chunks it hands over one at a time, each charged
/// to the document's account as it arrives, as `Engine::generated` charges
/// them; `generator_answer` takes the shadow root and the state to apply.
pub(crate) struct GenAssembly {
    el: i32,
    shadow: String,
    tail: String,
    state: String,
}

// A replayable client keeps its cursor outside Rust. The pending
// element's document owns the trial until the client takes the PDF.
struct ClientWindow {
    source: String,
    medium: Medium,
    win: Box<GenWindow>,
    file: Vec<u8>,
    tag: String,
}

impl Document {
    pub(crate) fn window_open(&mut self, e: &Engine, el: i32, source: String, medium: Medium, frame: Frame) -> i32 {
        let _scope = e.scope();
        use crate::nome::bulkgen as gr;
        let tag = self.tag_name(el);
        if !e.window_source(&source, &tag) || pull::pl_frame(frame.head.trim().to_ascii_lowercase().as_bytes(), frame.tail.trim().as_bytes()) == 0 {
            self.client_window = None;
            return -1;
        }
        let trial = self.client_window.get_or_insert_with(|| {
            let mut win = Box::<GenWindow>::default();
            win.client = true;
            pull::pl_open(&mut win.st);
            Box::new(ClientWindow { source, medium, win, file: Vec::new(), tag: tag.clone() })
        });
        let win = &mut trial.win;
        win.at = 0;
        win.account = port::Cells::new();
        gr::gr_init(&mut win.account);
        gr::gr_charge(&mut win.account, size32(frame.head.len() + frame.tail.len()), 0);
        win.frame = frame;
        pull::pl_want(&mut win.st)
    }

    // Positive: next hint. Zero: reopen. -1: drain. -2: take the
    // result. -3: supply deferred assets and retry without a pull. -4: the
    // rows differ from an earlier pass's (B38): refuse with
    // `window_failure`, never drain.
    pub(crate) fn window_feed(&mut self, e: &Engine, chunk: Option<String>, retry: bool) -> i32 {
        let _scope = e.scope();
        let Some(mut trial) = self.client_window.take() else { return -1 };
        let win = &mut trial.win;
        if !retry {
            if let Some(c) = chunk {
                crate::nome::bulkgen::gr_charge(&mut win.account, size32(c.len()), 1);
                if pull::pl_chunk(&mut win.st, c.as_bytes(), size32(win.buf.len())) != 0 { return -1; }
                win.buf.push_str(&c);
                win.at += 1;
            } else if pull::pl_end(&mut win.st) != 0 {
                self.window_failed = Some(changed_failure(&trial.tag, win.at));
                return -4;
            }
        }
        let result = loop {
            let want = pull::pl_want(&mut win.st);
            if want > 0 { break want; }
            let status = e.window_step(&mut trial.file, &trial.source, trial.medium, win);
            if status != 1 { break status; }
        };
        if result != -1 { self.client_window = Some(trial); }
        result
    }

    /// The refusal a -4 from `window_feed` stands for: `generator-failed`,
    /// cause `gr-changed`, at the chunk of the pass that showed it.
    pub(crate) fn window_failure(&mut self) -> Option<Error> {
        self.window_failed.take()
    }

    pub(crate) fn window_take(&mut self) -> Vec<u8> {
        self.client_window.take().map(|t| t.file).unwrap_or_default()
    }
}

impl Document {
    /// Begins element `el`'s answer with its frame; answers the `want` hint.
    /// A breach of `generated-bytes` panics with the limit, as in a render.
    pub(crate) fn generator_open(&mut self, e: &Engine, el: i32, head: &str, tail: &str, state: &str) -> usize {
        let _scope = e.scope();
        use crate::nome::bulkgen as gr;
        gr::gr_charge(&mut self.gen_st, size32(head.len() + tail.len()), 0);
        self.gen_open.retain(|g| g.el != el);
        self.gen_open.push(GenAssembly { el, shadow: head.to_string(), tail: tail.to_string(), state: state.to_string() });
        gr::gr_want(0) as usize
    }

    /// One chunk of element `el`'s rows, charged (`generated-bytes`, one
    /// `work` unit); answers the next `want`, or -1 for an element with no
    /// answer begun.
    pub(crate) fn generator_chunk(&mut self, e: &Engine, el: i32, chunk: &str) -> i64 {
        let _scope = e.scope();
        use crate::nome::bulkgen as gr;
        let Some(at) = self.gen_open.iter().position(|g| g.el == el) else { return -1 };
        gr::gr_charge(&mut self.gen_st, size32(chunk.len()), 1);
        self.gen_open[at].shadow.push_str(chunk);
        gr::gr_want(0) as i64
    }

    /// Element `el`'s finished answer: (shadow root, state), or none.
    pub(crate) fn generator_answer(&mut self, el: i32) -> Option<(String, String)> {
        let at = self.gen_open.iter().position(|g| g.el == el)?;
        let mut g = self.gen_open.remove(at);
        g.shadow.push_str(&g.tail);
        Some((g.shadow, g.state))
    }

    /// Forgets element `el`'s answer in progress (its source failed).
    pub(crate) fn generator_drop(&mut self, el: i32) {
        self.gen_open.retain(|g| g.el != el);
    }
}

/// Closes a generator exactly once: `finish` on the way out of a drain that
/// went well (its error is the render's), `Drop` while a failure unwinds.
#[derive(Default)]
struct GenCloser {
    rows: Option<Box<dyn Generator>>,
}

impl GenCloser {
    fn finish(&mut self, tag: &str) {
        if let Some(mut g) = self.rows.take() {
            if let Err(e) = g.close() {
                std::panic::panic_any(gen_failure(tag, crate::nome::bulkgen::gr_at_close(), e));
            }
        }
    }
}

impl Drop for GenCloser {
    fn drop(&mut self) {
        if let Some(mut g) = self.rows.take() {
            let _ = g.close();
        }
    }
}

/// One generator element's rows in one pass: chunk i from the memo, else
/// pulled from the generator.
struct GenCursor {
    tag: String,
    take: Rc<RefCell<GenTake>>,
    closer: GenCloser,
    keep: bool,
    ended: bool,
}

impl GenCursor {
    fn chunk(&mut self, i: usize) -> Option<String> {
        while i >= self.take.borrow().chunks.len() {
            if self.ended { return None; }
            let want = crate::nome::bulkgen::gr_want(0) as usize;
            let at = self.take.borrow().chunks.len() as i32;
            let answer = match self.closer.rows.as_mut() {
                None => return None,
                Some(g) => g.next(want),
            };
            match answer {
                Err(e) => std::panic::panic_any(gen_failure(&self.tag, at, e)),
                Ok(None) => {
                    self.ended = true;
                    self.take.borrow_mut().done = self.keep;
                    return None;
                }
                Ok(Some(s)) => self.take.borrow_mut().chunks.push(s),
            }
        }
        Some(self.take.borrow().chunks[i].clone())
    }
}

fn size32(n: usize) -> i32 { n.min(i32::MAX as usize) as i32 }

/// Holds the ports and the registry. A value: its registry does not change
/// after construction.
// The native host supplies monotonic elapsed time; all budget policy is kin.
struct StageClock { #[cfg(not(target_arch="wasm32"))] start:std::time::Instant }
impl StageClock {fn start()->Self {Self {#[cfg(not(target_arch="wasm32"))] start:std::time::Instant::now()}}}
impl Drop for StageClock {fn drop(&mut self) {#[cfg(not(target_arch="wasm32"))] if !std::thread::panicking(){crate::nome::limits::lk_stage(self.start.elapsed().as_nanos().min(i64::MAX as u128) as i64);}}}

pub struct Engine {
    svg_cache:std::sync::Mutex<port::Cells>,
    cfg: Config,
    by_name: HashMap<String, Expander>,
    /// The generators among them (BG3a), by name.
    gens: HashMap<String, GenReg>,
    /// The registered hyphenation dictionaries, packed (B15): installed on
    /// the thread by `new` and again by every stage that runs the text pass.
    hyph: &'static [u8],
    /// This engine's identity, and the limits and settings it installs on the
    /// thread for the length of each call (D1495).
    id: u64,
    installed_settings: Vec<(i32, i32)>,
    installed_limits: Vec<(i32, i32)>,
}

impl Engine {
    /// Puts this engine's limits, settings, dictionaries and executor in force
    /// on the thread until the guard drops (D1495).
    fn scope(&self) -> port::EngineInstall {
        port::EngineInstall::enter(self.id, &self.installed_settings, &self.installed_limits, self.hyph, &self.cfg.executor, &self.cfg.raster)
    }

    /// `scope`, under a run of the backend the caller keeps (VT-172).
    fn scope_kept(&self, run: Option<&std::sync::Arc<port::RasterRun>>) -> port::EngineInstall {
        port::EngineInstall::enter_kept(self.id, &self.installed_settings, &self.installed_limits, self.hyph, &self.cfg.executor, &self.cfg.raster, run)
    }

    /// The limit this engine's calls run under, for a harness (D1495): read
    /// inside the scope, so what the config said and not what the thread holds.
    #[allow(dead_code)]
    pub(crate) fn limit_in_force(&self, kind: i32) -> i32 {
        let _scope = self.scope();
        port::limit_of(kind)
    }
}

impl Engine {
    /// AND THE CONFIG'S SETTINGS ARE INSTALLED HERE, which is SPEC §5.5's
    /// mechanism: a setting is read through the port by a call that takes only its
    /// own name, so nothing hands one down the call graph -- the host installs it
    /// where the port can see it. The format and raster DPI are part of the
    /// engine's emission job. Other numeric settings and the limits are kept on the engine and installed on the thread for the length of each call (`Engine::scope`, D1495).
    pub fn new(cfg: &Config) -> Engine {
        install_hyphenation_hooks();
        use crate::nome::settings as sk;
        let installed_limits = cfg.limits.clone();
        let mut installed_settings = Vec::new();
        // COPIED, for the reason the Go half gives: the func is shielded by
        // the map below, and the TOKEN is not — it reaches the document
        // through the registry comment, which is what staleness compares.
        let mut cfg = cfg.clone();
        for (kind, v) in cfg.settings.iter() {
            if *kind == sk::sk_output_format() || *kind == sk::sk_raster_dpi()
                || *kind == sk::sk_svg_text() {
                crate::nome::pdfjob::jb_put_option(&mut cfg.job, *kind, *v);
            } else {
                installed_settings.push((*kind, *v));
            }
        }
        let mut by_name = HashMap::new();
        let mut gens = HashMap::new();
        for r in cfg.expanders.iter() {
            by_name.insert(r.name.clone(), r.f.clone());
            if let Some(g) = &r.rows {
                gens.insert(r.name.clone(), g.clone());
            }
        }
        let mut pack = Vec::new();
        hyphenreg::hr_pack(&mut cfg.hyph, &mut pack);
        let hyph = port::intern_hyphenation(&pack);
        Engine { cfg, by_name, gens, svg_cache:std::sync::Mutex::new(port::Cells::new()), hyph,
                 id: port::next_engine_id(), installed_settings, installed_limits }
    }
}

/// One stylesheet, with the arenas that hold it. They travel together
/// because a declaration is a token range into the source.
pub struct Sheet {
    pub src: Vec<u8>,
    #[doc(hidden)]
    pub rules: port::Cells,
    #[doc(hidden)]
    pub decls: port::Cells,
    #[doc(hidden)]
    pub sels: port::Cells,
    #[doc(hidden)]
    pub toks: port::Cells,
    #[doc(hidden)]
    pub owner: port::Cells,
    #[doc(hidden)]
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

fn decode_image(cache:&std::sync::Mutex<port::Cells>,bytes:&[u8],identity:&[u8],mode:i32) -> Image {
    let mut info=port::Cells::new(); let mut kind=Vec::new(); let mut state=cache.lock().unwrap_or_else(|poison|poison.into_inner());
    resolveplan::rp_image_cached(bytes,identity,identity,mode,&mut state,&mut info,&mut kind); drop(state);
    Image {kind:String::from_utf8_lossy(&kind).to_string(),width:port::cells_at(&info,0),height:port::cells_at(&info,1),info,bytes:bytes.to_vec()}
}
fn rs_field(text:&Vec<u8>,rows:&port::Cells,k:i32) -> String {
    let a=port::cells_at(rows,k) as usize; let n=port::cells_at(rows,k+1) as usize;
    String::from_utf8_lossy(&text[a..a+n]).to_string()
}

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
    /// The PAGE's writing mode, not an element's -- the cascade's `wmd` holds each element's
    /// and that is what sizes a box. A `Projection` carries PAGES, and this decides
    /// fragment GEOMETRY, so nothing can yet observe it.
    pub mode: i32,
    pub dir: i32,
}

/// What a medium makes of a `Document` -- SPEC §8's second value, SPEC §2.2's
/// stage 2.
///
/// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC §2.2.1's vector: the page
/// of every box in box order, -1 for a box that produced no fragment.

/// The paint inputs `emit` builds once for every page (D1060).
struct PaintInputs {
    plan: port::Cells,
    steps: port::Cells,
    colours: port::Cells,
    borders: port::Cells,
    radii: port::Cells,
    images: port::Cells,
    lattice: port::Cells,
    index: port::Cells,
    tags: port::Cells,
    /// How many background pictures the document's boxes have
    /// (`pf_bg_pictures`): the page images' ids follow them (B23).
    bg_count: i32,
}

pub struct Projection {
    svg: port::Cells,
    state: port::Cells,
    boxes: i32,
    pages: i32,
    rounds: i32,
    settled: bool,
    frags: port::Cells,
    placed: port::Cells,
    windows: port::Cells,
    mode: i32,
    texts: port::Cells,
    runs: port::Cells,
    uni: port::Cells,
    inline: i32,
    first_room: i32,
    next_room: i32,
    geo: port::Cells,
    prog: i32,
    medium: Medium,
    /// The missing-glyph warning (D1299): distinct characters no face had,
    /// and the same in words. See `missing_glyphs`.
    missing: i32,
    missing_text: String,
    /// The same characters as a pack request reads them, each CJK one with
    /// its content language's region (D1473).
    missing_wants: String,
    /// The same characters portable across documents (D1885,
    /// `pj-missing-pairs`): a windowed render joins its windows' lists.
    missing_pairs: port::Cells,
    missing_more: i32,
    missing_hyphenation: String,
    missing_segmentation: String,
    prince_compat: String,
}

impl Projection {
    fn prepare_svg(&mut self,e:&Engine,d:&mut Document) {
        let mut paint=self.paint_inputs(e,d,0);
        let (pictures,bgbase)=d.emission_pictures(e,&mut self.geo);
        let pb:Vec<&[u8]>=pictures.iter().flat_map(|(kind,bytes,vector)|[kind.as_slice(),bytes.as_slice(),vector.as_slice()]).collect();
        let pages=self.pages; let (fdesc,mut fspan)=d.face_table(); let fb:Vec<&[u8]>=d.faces.iter().chain(d.derived.iter()).map(|f|&f.sfnt[..]).collect();
        emitfile::ef_svg_project(&mut paint.steps,&mut paint.colours,&mut paint.borders,&mut paint.radii,
            &mut paint.images,&mut paint.lattice,&mut paint.index,&mut self.placed,&mut self.windows,&mut self.frags,
            &mut self.texts,&mut self.runs,self.mode,&mut self.geo,pages,&pb,bgbase,&mut paint.tags,&fb,&fdesc,&mut fspan,&mut self.uni,&mut d.profiles,&mut self.svg);
    }

    /// One cell of a page's geometry row: the first page's, else a left or a
    /// right page's by §3.3's parity.
    fn page_geo(&mut self, page: i32, field: i32) -> i32 {
        emitloop::ep_page_geo(&mut self.geo, self.prog, page, field)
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
    pub fn boxes(&self) -> i32 { self.boxes }
    pub fn pages(&self) -> i32 { self.pages }
    /// How many distinct characters no face could draw (D1299): the
    /// missing-glyph warning. Each was drawn as a visible `.notdef`
    /// (css-fonts-4's last resort). Nought when every character had a face;
    /// at most 256 are counted. The Go host's `MissingGlyphs` has the rest.
    pub fn missing_glyphs(&self) -> i32 { self.missing }
    /// The same warning in words: each character or run and the
    /// `font-family` list its elements tried. Empty when none.
    pub fn missing_glyph_text(&self) -> String { self.missing_text.clone() }
    #[doc(hidden)]
    /// The missing characters as a pack request reads them (D1473); the
    /// Wasm module's `nome_pack_requests` reads it.
    pub fn missing_glyph_wants(&self) -> String { self.missing_wants.clone() }
    /// The missing-dictionary warning (B15): the `lang` tags whose text asks
    /// `hyphens: auto` and that no registered or built-in dictionary answers,
    /// e.g. `pl, cy`; that text breaks only where the document says. Empty
    /// when none. nome never fetches a dictionary.
    pub fn missing_hyphenation(&self) -> String { self.missing_hyphenation.clone() }
    /// The missing-word-list warning (B14/B15): the languages whose script
    /// the text has a run of -- `lo` Lao, `km` Khmer, `my` Myanmar -- that no
    /// registered segmentation dictionary answers, e.g. `lo, km`, in the
    /// order the text first has them; that text breaks only where UAX #14 or
    /// `overflow-wrap` lets it. Thai's is built in. Empty when none.
    pub fn missing_segmentation(&self) -> String { self.missing_segmentation.clone() }
    /// The Prince compatibility warning (B26, SPEC 12.4): with the
    /// `prince-compat` setting on, each Prince name the document's sheets use
    /// that nome does not map exactly -- one that differs, is refused (SPEC
    /// 12.3) or is unsupported -- once, in the order first met, a line each:
    /// the name, its class, nome's nearest name and the mapping table's note
    /// (docs/prince-compat.md). Empty when none, and always with it off.
    pub fn prince_compat(&self) -> String { self.prince_compat.clone() }
    /// How many rounds the loop ran. TWO IS THE FLOOR: settling is a cycle of
    /// length one, so it takes two states to see it.
    #[doc(hidden)]
    pub fn rounds(&self) -> i32 { self.rounds }
    /// Whether it ended by settling rather than cycling. A cycling loop has an
    /// answer too; the difference is that the document is AMBIGUOUS, not runaway.
    pub fn settled(&self) -> bool { self.settled }
    /// An accepted page's logical inline size in LayoutUnits.
    pub fn page_width(&mut self, page: i32) -> i32 { emitloop::ep_page_inline(&mut self.geo,self.prog,page,self.mode,self.inline) }

    /// The TEXT stage's glyph-and-character pairs, as a copy the caller owns.
    #[doc(hidden)]
    pub fn uni_pairs(&mut self) -> port::Cells {
        let mut out = port::Cells::new();
        let n = port::cells_len(&mut self.uni);
        for i in 0..n {
            let v = port::cells_at(&mut self.uni, i);
            port::cells_push(&mut out, v);
        }
        out
    }

    /// An accepted page's logical block room in LayoutUnits.
    pub fn page_height(&mut self, page: i32) -> i32 {
        emitloop::ep_page_room(&mut self.geo,self.prog,page,self.mode,self.first_room,self.next_room)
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
    #[doc(hidden)]
    pub fn display_list(&mut self, e: &Engine, d: &mut Document, page: i32,
                        tape: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        let mut paint = self.paint_inputs(e, d, 0);
        self.display_list_with(&mut paint, page, tape)
    }

    /// What every page's display list reads and no page changes: the paint
    /// order, the background, border, radius, image and lattice arenas, and
    /// `db_index`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
    /// building them once a page made emission O(pages x boxes) -- `emit`
    /// builds them once and hands them to every page.
    fn paint_inputs(&mut self, e: &Engine, d: &mut Document, file_pages: i32) -> PaintInputs {
        // `ep_paint_inputs` (HK.4): the order, its opacity groups and the paint
        // arenas, over the document's tables, at this projection's viewport.
        e.media(d, self.medium);
        projloop::pj_use_viewport(&mut d.vp, &mut self.geo, self.mode);
        d.box_tree(e);
        d.used();
        let mut imgs = d.image_table();
        let (mut bgx, mut bgl, mut bgn) = d.layer_tables();
        let (mut boxes, mut kids, root) = d.boxes.take().unwrap();
        let bg_count = paintfill::pf_bg_pictures(&mut boxes, &mut bgx, &mut bgn, &mut port::Cells::new());
        let mut paint = PaintInputs {
            plan: port::Cells::new(),
            steps: port::Cells::new(), colours: port::Cells::new(),
            borders: port::Cells::new(), radii: port::Cells::new(),
            images: port::Cells::new(), lattice: port::Cells::new(),
            index: port::Cells::new(), tags: port::Cells::new(), bg_count,
        };
        let (fdesc, mut fspan) = d.face_table();
        let assets = d.filter_assets();
        let ab: Vec<&[u8]> = assets.iter().map(|v| v.as_slice()).collect();
        let fb: Vec<&[u8]> = d.faces.iter().chain(d.derived.iter()).map(|f| &f.sfnt[..]).collect();
        emitloop::ep_table_paint_inputs(&mut boxes, &mut kids, &mut d.nodes, &d.ut_text,
            &mut d.ut_rows, &mut d.ut_sizes, &mut d.ut_lens, &mut imgs, &mut bgx,
            &mut bgl, &mut self.placed, &mut self.texts, &mut paint.steps,
            &mut paint.colours, &mut paint.borders, &mut paint.radii,
            &mut paint.images, &mut paint.lattice, &mut paint.index,
            d.cfg.root_font_size, d.cfg.viewport_width, d.cfg.viewport_height,
            &mut d.vp, &mut d.attrs, &mut d.text, &mut paint.tags, &mut self.frags,
            &fb, &fdesc, &mut fspan, &ab, file_pages, &mut paint.plan);
        d.boxes = Some((boxes, kids, root));
        paint
    }

    /// One page's display list over inputs built once.
    fn display_list_with(&mut self, paint: &mut PaintInputs, page: i32,
                         tape: &mut port::Cells) -> i32 {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `bd_side` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        let mut path = port::Cells::new();
        let mut quad = port::Cells::new();
        let n = emitloop::ep_tagged_page_tape(&mut paint.steps, &mut self.placed, &mut self.windows,
            &mut self.frags, &mut paint.colours, &mut paint.borders, &mut paint.radii,
            &mut self.texts, &mut self.runs, &mut paint.images, &mut paint.lattice, page,
            self.mode, &mut path, &mut quad, tape, &mut paint.index, &mut self.geo, &mut paint.tags);
        // B23: and the page's own background images, numbered after the
        // document's background pictures as emission numbers them.
        n + emitloop::ep_page_bg_images(&mut self.geo, page, tape, paint.bg_count)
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
    /// The computed-text table `nome.usedtext` reads (D1034): interned texts,
    /// a start, a length and a writer per (node, slot), and the intern map;
    /// and `nome.usedlen`'s font sizes and lengths over it (D1038). Dropped
    /// when the cascade runs again.
    ut_text: Vec<u8>,
    ut_rows: port::Cells,
    ut_seen: port::Cells,
    /// D1405: the `@color-profile` table (`nome.colorprofile`), filled by
    /// `resolve` and read by the computed-text table and the PDF writer.
    profiles: port::Cells,
    ut_sizes: port::Cells,
    ut_lens: port::Cells,
    /// Kin's viewport arena (`nome.cssvalues`' `vp-set`, D1226).
    vp: port::Cells,
    /// `nome.styleshare`'s four arenas over the table (D1091).
    ut_share: [port::Cells; 5],
    /// The `list-item` counter's values and the predefined symbols, made the
    /// first time a marker asks (D862).
    /// The grid line names (D991), `tg_intern`'s two arenas for the document.
    grid_names: port::Cells,
    grid_text: port::Cells,
    #[doc(hidden)]
    pub nodes: port::Cells,
    #[doc(hidden)]
    pub attrs: port::Cells,
    #[doc(hidden)]
    pub text: port::Cells,
    #[doc(hidden)]
    pub slot_of: port::Cells,
    /// The expansion record (BG2a, D1642): each answer this engine applied
    /// and each shadow tree another expansion reached into, which
    /// `lazy::lz_report` reads. The one fact the tree cannot keep, so a
    /// document read back from a bundle has none.
    xr: port::Cells,
    /// The lazy render's node mark (BG2b, D1660): `lazy::lz_mark` numbered
    /// every candidate host's shadow tree after every other node. Taken by
    /// `render` alone -- `expand` is the eager form (SPEC 2.0.4). Three
    /// cells a host it moved: the host, its tree's first node, one past its
    /// last; `lazy_mark` is the first moved node.
    lazy_mark: i32,
    lazy_marks: port::Cells,
    /// The lazy render's box mark (BG2b-3, D1678): `lazy::lz_box_tree` built
    /// every held host's boxes above it, `boxtree::bt_mark_stride` cells a
    /// host.
    box_marks: port::Cells,
    /// The lazy render's host summaries (BG2c, D1683) and block marks
    /// (BG2b-4a, D1694): `lazyorder::lz_block_order` put each held host's
    /// nodes and style rows in one block after every outer one, five cells a
    /// unit; `block_ordered` says it ran for this generation's records.
    host_sums: port::Cells,
    block_marks: port::Cells,
    block_ordered: bool,
    /// The document is `render`'s own (D1702): the cascade's working arenas
    /// go once the box tree is built; see the Go host's `renderOwned`.
    render_owned: bool,
    /// The lazy render's memo (D1694): `lazyorder::lz_memo_put`'s store.
    memo: port::Cells,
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
    /// The render's generator answers (BG3a): handed from pass to pass of one
    /// render, so a memoised generator is read once. `gen_st` is this
    /// document's generator account (`gr-init`).
    gens: GenMemo,
    gen_st: port::Cells,
    /// Generator answers a host that owns the loop is assembling (BG3b).
    gen_open: Vec<GenAssembly>,
    client_window: Option<Box<ClientWindow>>,
    /// The refusal of a client window whose rows changed (B38).
    window_failed: Option<Error>,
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
    limit_counters:Rc<RefCell<port::Cells>>,
    sheets: Vec<Sheet>,
    /// One per element carrying a `style` attribute, indexed PAST the end of
    /// `sheets`. Rebuilt every cascade, because the cascade runs twice and an
    /// attribute that stopped applying must stop existing.
    inline: Vec<Sheet>,
    /// The render time's animations (VT3), `None` for a print render; and
    /// the animation blocks the second cascade pass hands in, with their
    /// elements.
    anim: Option<AnimRun>,
    ablocks: Vec<AnimBlock>,
    style: port::Cells,
    /// A chain per (element, property) over `style`, built once the arena
    /// is finished. An empty one means "scan".
    style_index: port::Cells,
    /// The cascade's answer for a PSEUDO-ELEMENT, by its code -- one arena
    /// each, filled on demand by `pseudo_cascade`. A pseudo-element's cascade is
    /// its own (css-cascade runs one per element and per pseudo-element), and a
    /// style arena holding both would have no way to say which row was which.
    /// D773.
    pstyle: Vec<(i32, port::Cells)>,
    /// Every node `generated` made that is an IMAGE rather than text, which is
    /// what `display` gives a replaced row to.
    pimg: port::Cells,
    gcx: port::Cells,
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
    /// `nome.cascadeloop`'s arenas (HK.6), kept between the element cascade
    /// and the pseudo-elements' passes that read its matches; the Go half
    /// names them.
    cw: [port::Cells; 11],
    /// The batched cascade's (EW10, D1912; kin's `cw-batch`): the `style`
    /// attributes' matches in position order, a batch's matches and their
    /// order, the packing's three tables, the batch state, and the registry
    /// the batches matched with (D1913's `pseudo_rematch`).
    cwb: [port::Cells; 8],
    /// Every declaration's text, kept as each sheet is handed in
    /// (`cw-sheet-texts`, D1106) -- what `nome.substitute` reads.
    cdt: Vec<u8>,
    /// The link rectangles the text pass found (D956); the Go host has the rest.
    link_rows: port::Cells,
    /// WHICH PARAGRAPHS' BLOCK SIZE WAS `auto` before the text pass first
    /// wrote one; the float bands a pass breaks against are `pj_project`'s.
    auto_block: port::Cells,
    /// The query containers the last layout measured (D1323), `nome.cq`'s
    /// table: what a rule under `@container` is asked against.
    cq: port::Cells,
    cnames: port::Cells,
    ctext: port::Cells,
    /// The Prince names the bridge reported (B26, `prince-compat`):
    /// `nome.prince`'s record numbers, once each, in the order first met.
    pcseen: port::Cells,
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
    /// D1299: the DERIVED faces kin's `tf_derive_plan` asked for and
    /// `vi_derive` made, after `faces` in the face table; not bundled. See
    /// the Go host's `deriveFaces`.
    derived: Vec<Face>,
    face_by_url: HashMap<String, Face>,
    ords: Vec<(i32, port::Cells)>,
    cfg: Config,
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
            ut_text: Vec::new(),
            ut_rows: port::Cells::new(),
            ut_seen: port::Cells::new(),
            profiles: port::Cells::new(),
            ut_sizes: port::Cells::new(),
            ut_lens: port::Cells::new(),
            vp: port::Cells::new(),
            ut_share: Default::default(),
            was: port::Cells::new(),
            deferred: 0,
            res: None,
            res_bytes: 0,
            limit_counters:Rc::new(RefCell::new(port::Cells::new())),
            acquired: Vec::new(),
            gens: GenMemo::default(),
            gen_st: port::Cells::new(),
            gen_open: Vec::new(),
            client_window: None,
            window_failed: None,
            nodes: port::Cells::new(),
            attrs: port::Cells::new(),
            text: port::Cells::new(),
            slot_of: port::Cells::new(),
            xr: port::Cells::new(),
            lazy_mark: -1,
            lazy_marks: port::Cells::new(),
            box_marks: port::Cells::new(),
            host_sums: port::Cells::new(),
            block_marks: port::Cells::new(),
            block_ordered: false,
            render_owned: false,
            memo: port::Cells::new(),
            root: 0,
            quirks: false,
            sheets: Vec::new(),
            inline: Vec::new(),
            anim: None,
            ablocks: Vec::new(),
            style: port::Cells::new(),
            style_index: port::Cells::new(),
            pstyle: Vec::new(),
            pgen: None,
            pimg: port::Cells::new(),
            gcx: port::Cells::new(),
            grid_names: port::Cells::new(),
            grid_text: port::Cells::new(),
            disp: None,
            boxes: None,
            resolved: false,
            cw: Default::default(),
            cwb: Default::default(),
            cdt: Vec::new(),
            link_rows: port::Cells::new(),
            auto_block: port::Cells::new(),
            cq: port::Cells::new(),
            cnames: port::Cells::new(),
            ctext: port::Cells::new(),
            pcseen: port::Cells::new(),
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
            derived: Vec::new(),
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

    /// An element's attributes in document order, each name as written
    /// (`xlink:href` with its prefix), for `Context::attributes`.
    fn attributes_of(&mut self, el: i32) -> Vec<(String, String)> {
        let mut out = Vec::new();
        let mut a = dom::node_at(&mut self.nodes, el, dom::nf_attrs());
        while a >= 0 {
            let nat = dom::attr_at(&mut self.attrs, a, dom::af_name());
            let nsp = dom::attr_at(&mut self.attrs, a, dom::af_name_span());
            let vat = dom::attr_at(&mut self.attrs, a, dom::af_value());
            let vsp = dom::attr_at(&mut self.attrs, a, dom::af_value_span());
            let ns = dom::attr_at(&mut self.attrs, a, dom::af_ns());
            let nx = dom::attr_at(&mut self.attrs, a, dom::af_next());
            let name = self.str_at(nat, nsp);
            let name = if ns == dom::an_xlink() { format!("xlink:{name}") }
                else if ns == dom::an_xml() { format!("xml:{name}") }
                else if ns == dom::an_xmlns() && name != "xmlns" { format!("xmlns:{name}") }
                else { name };
            out.push((name, self.str_at(vat, vsp)));
            a = nx;
        }
        out
    }

    /// An element's light children as HTML (HTML's fragment serialization
    /// algorithm), for `Context::children`: text escaped (`&`, `<`, `>`,
    /// U+00A0) except in a raw-text parent, attribute values escaped (`&`,
    /// `"`, U+00A0), void elements with no end tag, a template's contents,
    /// and a light child's shadow root (not a user-agent one) as the
    /// `<template shadowrootmode>` it was authored as, so the markup parses
    /// back to the same children.
    fn markup_of(&mut self, el: i32) -> String {
        let mut out = String::new();
        let raw = self.raw_text_parent(el);
        let mut c = dom::first_child(&mut self.nodes, el);
        while c >= 0 {
            self.markup_into(c, raw, &mut out);
            c = dom::node_at(&mut self.nodes, c, dom::nf_next());
        }
        out
    }

    fn raw_text_parent(&mut self, el: i32) -> bool {
        dom::node_at(&mut self.nodes, el, dom::nf_kind()) == dom::nk_element()
            && dom::node_at(&mut self.nodes, el, dom::nf_ns()) == dom::ns_html()
            && matches!(self.tag_name(el).as_str(),
                "style" | "script" | "xmp" | "iframe" | "noembed" | "noframes" | "plaintext")
    }

    fn markup_into(&mut self, n: i32, raw: bool, out: &mut String) {
        let kind = dom::node_at(&mut self.nodes, n, dom::nf_kind());
        let at = dom::node_at(&mut self.nodes, n, dom::nf_start());
        let span = dom::node_at(&mut self.nodes, n, dom::nf_span());
        if kind == dom::nk_text() {
            let t = self.str_at(at, span);
            if raw { out.push_str(&t); return; }
            for ch in t.chars() {
                match ch {
                    '&' => out.push_str("&amp;"),
                    '<' => out.push_str("&lt;"),
                    '>' => out.push_str("&gt;"),
                    '\u{a0}' => out.push_str("&nbsp;"),
                    _ => out.push(ch),
                }
            }
            return;
        }
        if kind == dom::nk_comment() {
            out.push_str("<!--");
            out.push_str(&self.str_at(at, span));
            out.push_str("-->");
            return;
        }
        if kind == dom::nk_pi() {
            let dat = dom::node_at(&mut self.nodes, n, dom::nf_data());
            let dsp = dom::node_at(&mut self.nodes, n, dom::nf_data_span());
            out.push_str("<?");
            out.push_str(&self.str_at(at, span));
            out.push(' ');
            out.push_str(&self.str_at(dat, dsp));
            out.push('>');
            return;
        }
        if kind != dom::nk_element() { return; }
        let name = self.str_at(at, span);
        out.push('<');
        out.push_str(&name);
        for (k, v) in self.attributes_of(n) {
            out.push(' ');
            out.push_str(&k);
            out.push_str("=\"");
            for ch in v.chars() {
                match ch {
                    '&' => out.push_str("&amp;"),
                    '"' => out.push_str("&quot;"),
                    '\u{a0}' => out.push_str("&nbsp;"),
                    _ => out.push(ch),
                }
            }
            out.push('"');
        }
        out.push('>');
        let html = dom::node_at(&mut self.nodes, n, dom::nf_ns()) == dom::ns_html();
        if html && matches!(name.as_str(), "area" | "base" | "basefont" | "bgsound" | "br" | "col" | "embed"
            | "frame" | "hr" | "img" | "input" | "keygen" | "link" | "meta" | "param" | "source" | "track" | "wbr") {
            return;
        }
        let second = dom::node_at(&mut self.nodes, n, dom::nf_shadow());
        if second >= 0 {
            let root = dom::node_at(&mut self.nodes, second, dom::nf_kind()) == dom::nk_shadow();
            let ua = root && dom::node_at(&mut self.nodes, second, dom::nf_shadow_flags()) & dom::sr_ua_details() != 0;
            if root && !ua {
                let closed = dom::node_at(&mut self.nodes, second, dom::nf_shadow_mode()) == dom::sr_closed();
                out.push_str(if closed { "<template shadowrootmode=\"closed\">" } else { "<template shadowrootmode=\"open\">" });
            }
            if !ua {
                let mut c = dom::first_child(&mut self.nodes, second);
                while c >= 0 {
                    self.markup_into(c, false, out);
                    c = dom::node_at(&mut self.nodes, c, dom::nf_next());
                }
            }
            if root && !ua { out.push_str("</template>"); }
        }
        let raw = self.raw_text_parent(n);
        let mut c = dom::first_child(&mut self.nodes, n);
        while c >= 0 {
            self.markup_into(c, raw, out);
            c = dom::node_at(&mut self.nodes, c, dom::nf_next());
        }
        out.push_str("</");
        out.push_str(&name);
        out.push('>');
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

    /// SPEC §8's `emit(projection) → bytes`: the configured PDF or page PNGs.
    ///
    /// Kin emission; bind the requested immutable pictures and the existing tables.
    ///
    /// A refusal, a breach or a bug is the `Err`, never a panic (D1484).
    pub fn emit(&self, p: &mut Projection, d: &mut Document) -> std::result::Result<Vec<u8>, Error> {
        guarded(|| self.emit_unguarded(p, d))
    }

    /// SPEC §8's `emit`, the file written to `w` as it is made (BG1a, D1623)
    /// instead of answered: the bytes are `emit`'s. A writer that fails stops
    /// the emission with the error `sink-failed` (kind `refused`); `w` may
    /// then hold a prefix of the file. A file nome refuses after its first
    /// bytes reached `w` is the error `emit-incomplete` (`emit` answers such
    /// a file as no bytes).
    pub fn emit_to(&self, w: &mut dyn std::io::Write, p: &mut Projection, d: &mut Document) -> std::result::Result<(), Error> {
        guarded(|| { self.emit_to_unguarded(w, p, d, true); })
    }

    /// SPEC §8's `render`, the file written to `w` as it is made (BG1a);
    /// see [`Engine::emit_to`].
    pub fn render_to(&self, w: &mut dyn std::io::Write, source: &str, m: Medium) -> std::result::Result<(), Error> {
        guarded(|| self.render_to_unguarded(w, source, m))
    }

    /// The staged CLI can still inspect the ordinary projection on a miss.
    /// The CLI discards `w` on a miss, so a late decline falls back.
    #[doc(hidden)]
    pub fn try_render_windows(&self, w: &mut dyn std::io::Write, source: &str, m: Medium) -> std::result::Result<bool, Error> {
        guarded(|| { let _scope = self.scope(); self.gens.values().all(|g| g.replayable) && self.render_windows(w, false, source, m, &mut GenMemo::default()) })
    }

    /// The CLI's eager route (EW2, D1885): `render`'s windowed form of an
    /// eager ledger (D1876) into `w`, answering the warnings the staged path
    /// would have printed -- the missing-glyph count and words, joined over
    /// the windows (`pj-missing-join`) -- or `None` when the document is not
    /// windowed, in which case `w` may hold a prefix the caller discards
    /// before it renders the staged way. Declines (`None`) where the windows
    /// cannot answer as the whole render does: a missing-hyphenation or
    /// -segmentation warning, a missing glyph under `packs` (the caller's
    /// pack answer reads the whole projection), a join `pj-missing-join`
    /// refuses.
    #[doc(hidden)]
    pub fn try_render_eager(&self, w: &mut dyn std::io::Write, source: &str, m: Medium, packs: bool) -> std::result::Result<Option<(i32, String)>, Error> {
        guarded(|| {
            let _scope = self.scope();
            let mut r = EagerReport { packs, ..Default::default() };
            if !self.render_eager(w, false, source, m, Some(&mut r)) { return None; }
            if port::cells_len(&r.joined) == 0 { return Some((0, String::new())); }
            let mut words = Vec::new();
            let count = projloop::pj_pairs_text(&mut r.joined, 0, &mut words);
            Some((count, String::from_utf8_lossy(&words).into_owned()))
        })
    }

    fn window_source(&self, source: &str, tag: &str) -> bool {
        self.cfg.expanders.len() == 1 && self.cfg.expanders[0].name == tag
            && self.cfg.packs_answer.is_none() && self.only_window_setting()
            && self.cfg.sheets.len() <= 1 && source.matches(&format!("<{tag}")).count() == 1
            && source.contains(&format!("<{tag}></{tag}>"))
            && pull::pl_source(source.to_ascii_lowercase().as_bytes()) != 0
    }

    // A host can yield between any two steps. No document or layout
    // arenas go back to the client when a fetch is needed.
    fn window_step(&self, w: &mut dyn std::io::Write, source: &str, m: Medium, win: &mut Box<GenWindow>) -> i32 {
        if pull::pl_resident(&mut win.st) > 0 {
            let mut d = self.expand_with(source, true, GenMemo { window: Some(std::mem::take(win)), ..Default::default() });
            d.render_owned = true;
            d.resolve_unguarded(self);
            d.fill_wanted(-1);
            if d.gens.window.as_ref().unwrap().client && (d.deferred > 0 || d.pending_faces() > 0) {
                *win = d.gens.window.take().unwrap();
                return -3;
            }
            if d.projects_again() {
                *win = d.gens.window.take().unwrap();
                return -1;
            }
            let projection = { let _clock = StageClock::start(); self.project_step(&mut d, m) };
            let ctl = d.gens.window.as_mut().unwrap();
            if ctl.invalid || port::cells_len(&d.block_marks) == 0 || pull::pl_reason(&mut ctl.st) != 0 {
                *win = d.gens.window.take().unwrap();
                return -1;
            }
            if let Some(mut p) = projection {
                self.emit_to_unguarded(w, &mut p, &mut d, true);
            }
            *win = d.gens.window.take().unwrap();
        } else if port::cells_len(&win.summary) == 0 { return -1; }
        let cut = pull::pl_advance(&mut win.st);
        if cut < 0 {
            win.buf.clear();
            return if pull::pl_phase(&mut win.st) == 3 { -2 } else { 0 };
        }
        win.buf.drain(..cut as usize);
        1
    }

    // streamed: `w` is the embedder's writer, not a buffer the caller can
    // discard on a decline.
    fn render_windows(&self, w: &mut dyn std::io::Write, streamed: bool, source: &str, m: Medium, memo: &mut GenMemo) -> bool {
        use crate::nome::bulkgen as gr;
        if self.gens.len() != 1 || !memo.takes.is_empty() { return false; }
        let tag = self.gens.keys().next().unwrap();
        if !self.window_source(source, tag) { return false; }
        // D1895: the windows' arenas are pages of their own, given back whole.
        let _mapped = port::mapped_arenas();
        let mut win = Box::<GenWindow>::default();
        win.once = !self.gens[tag].replayable;
        win.streamed = streamed;
        pull::pl_open(&mut win.st);
        while pull::pl_phase(&mut win.st) < 3 {
            // Open through expansion so the provider receives its normal context.
            let mut placeholder = self.expand_with(source, true, GenMemo { window: Some(win), ..Default::default() });
            win = placeholder.gens.window.take().unwrap();
            drop(placeholder);
            if win.invalid || (win.closer.rows.is_none() && !win.replaying()) { return win.decline(tag, memo, None); }
            win.at = 0;
            loop {
                loop {
                    let want = pull::pl_want(&mut win.st);
                    if want == 0 { break; }
                    let chunk = if win.replaying() {
                        win.fields.get(win.at as usize).map(|data| GenWindow::replay(data))
                    } else {
                        let at = win.at;
                        win.closer.rows.as_mut().unwrap().next(want as usize)
                            .unwrap_or_else(|err| std::panic::panic_any(gen_failure(tag, at, err)))
                    };
                    let Some(chunk) = chunk else {
                        // A replayable source read other rows than the first pass:
                        // an error, not a decline (B38).
                        if pull::pl_end(&mut win.st) != 0 { win.changed(tag); }
                        break
                    };
                    if !win.replaying() {
                        gr::gr_charge(&mut win.account, size32(chunk.len()), 1);
                    }
                    if pull::pl_chunk(&mut win.st, chunk.as_bytes(), size32(win.buf.len())) != 0 {
                        return win.decline(tag, memo, Some(chunk));
                    }
                    if win.once && !win.replaying() {
                        let mut data = Vec::new();
                        if pull::pl_values(chunk.as_bytes(), &mut data) != 0 {
                            return win.decline(tag, memo, Some(chunk));
                        }
                        win.fields.push(data);
                    }
                    win.at += 1;
                    win.buf.push_str(&chunk);
                }
                match self.window_step(w, source, m, &mut win) {
                    1 => (),
                    0 | -2 => { win.closer.finish(tag); break; }
                    _ => return win.decline(tag, memo, None),
                }
            }
        }
        true
    }

    /// No setting but `eager-window-pages`, which only picks the route (EW2,
    /// D1876); any other keeps the whole path, as the generator's windows do.
    fn only_window_setting(&self) -> bool {
        // Nor a job input the windows' writer does not carry (`jb-windowed`,
        // D1884: object streams, encryption and attachments it does).
        crate::nome::pdfjob::jb_windowed(&mut self.cfg.job.clone()) == 1 && self.cfg.settings.iter().all(|&(k, _)| k == crate::nome::settings::sk_eager_window_pages())
    }

    /// BG2b-4b EW2 (D1876; see the Go host's eagerwin.go): an eager document
    /// whose own bytes are a D1818 frame and plain rows (`pl-document`, on the
    /// bytes, before any parse) and whose rows are above `eager-window-pages`
    /// (`pl-over`) renders a page window at a time, each window the head, the
    /// rows it holds and the tail expanded as a small document. The resident
    /// rows are one byte range [lo, hi) of the rows. false before any byte:
    /// the caller renders the document whole.
    fn render_eager(&self, w: &mut dyn std::io::Write, streamed: bool, source: &str, m: Medium, mut report: Option<&mut EagerReport>) -> bool {
        if !self.gens.is_empty() || !self.cfg.expanders.is_empty() || self.cfg.packs_answer.is_some()
            || self.cfg.sheets.len() > 1 || !self.only_window_setting() { return false; }
        let src = source.as_bytes();
        let mut span = port::Cells::new();
        let mut ends = port::Cells::new();
        // D1910: the screen reads the source's lowering in place; a lowered
        // copy of the whole source was the windowed live peak's larger part.
        if pull::pl_document(src, &mut span, &mut ends) == 0 { return false; }
        let rows = pull::pl_resident(&mut ends);
        if pull::pl_over(rows) == 0 { return false; }
        // D1895: the windows' arenas are pages of their own, given back whole.
        let _mapped = port::mapped_arenas();
        let (a, b) = (port::cells_at(&span, 0) as usize, port::cells_at(&span, 1) as usize);
        // D1902: the pages held for `counter(pages)` (no count pass), and the
        // count pass where the held pages refuse (`pl-held-refused`): nothing
        // has reached the writer then, so the render runs again.
        for held in [true, false] {
            if let Some(r) = report.as_deref_mut() { port::cells_drop(&mut r.joined, 0); }
            let (ok, again) = self.eager_windows(w, streamed, source, m, report.as_deref_mut(), &mut ends, rows, a, b, held);
            if !again { return ok; }
        }
        false
    }

    /// render_eager's window loop, the pages held or counted; again where the
    /// held pages refused before any byte (D1902).
    #[allow(clippy::too_many_arguments)]
    fn eager_windows(&self, w: &mut dyn std::io::Write, streamed: bool, source: &str, m: Medium, mut report: Option<&mut EagerReport>,
                     ends: &mut port::Cells, rows: i32, a: usize, b: usize, held: bool) -> (bool, bool) {
        let src = source.as_bytes();
        let (head, tail) = (&source[..a], &source[b..]);
        let end = |ends: &mut port::Cells, r: i32| -> usize {
            if r == rows { b - a } else { pull::pl_row_end(ends, r - 1) as usize }
        };
        let mut win = Box::<GenWindow>::default();
        win.streamed = streamed;
        pull::pl_open(&mut win.st);
        if held { pull::pl_hold(&mut win.st); }
        let refused = |st: &mut port::Cells| pull::pl_reason(st) == pull::pl_held_refused();
        while pull::pl_phase(&mut win.st) < 3 {
            let (mut lo, mut hi, mut r) = (0usize, 0usize, 0i32);
            loop {
                loop {
                    let want = pull::pl_want(&mut win.st);
                    if want == 0 { break; }
                    if r == rows {
                        // The same bytes every pass: a digest mismatch is nome's bug.
                        if pull::pl_end(&mut win.st) != 0 { panic!("eager-windows: the document's rows changed between passes"); }
                        break;
                    }
                    let next = (r + want).min(rows);
                    let stop = end(ends, next);
                    let base = (hi - lo) as i32;
                    if pull::pl_chunk_in(&mut win.st, src, (a + hi) as i32, (a + stop) as i32, base) != 0 {
                        return (win.eager_decline(), false);
                    }
                    hi = stop;
                    r = next;
                }
                if pull::pl_resident(&mut win.st) > 0 {
                    let doc = format!("{}{}{}", head, &source[a + lo..a + hi], tail);
                    let mut d = self.expand_with(&doc, true, GenMemo { window: Some(win), ..Default::default() });
                    d.render_owned = true;
                    d.resolve_unguarded(self);
                    d.fill_wanted(-1);
                    if d.projects_again() {
                        win = d.gens.window.take().unwrap();
                        return (win.eager_decline(), false);
                    }
                    let projection = { let _clock = StageClock::start(); self.project_step(&mut d, m) };
                    let ctl = d.gens.window.as_mut().unwrap();
                    if refused(&mut ctl.st) { return (false, true); }
                    if pull::pl_reason(&mut ctl.st) != 0 {
                        win = d.gens.window.take().unwrap();
                        return (win.eager_decline(), false);
                    }
                    if pull::pl_phase(&mut ctl.st) == 2 {
                        if let Some(mut p) = projection {
                            if let Some(r) = report.as_deref_mut() {
                                if !r.take(&mut p) {
                                    win = d.gens.window.take().unwrap();
                                    return (win.eager_decline(), false);
                                }
                            }
                            self.emit_to_unguarded(w, &mut p, &mut d, true);
                        }
                    }
                    win = d.gens.window.take().unwrap();
                    if refused(&mut win.st) { return (false, true); }
                } else if port::cells_len(&win.summary) == 0 { return (win.eager_decline(), false); }
                let cut = pull::pl_advance(&mut win.st);
                if cut < 0 { break; }
                lo += cut as usize;
            }
        }
        (true, false)
    }

    fn render_to_unguarded(&self, w: &mut dyn std::io::Write, source: &str, m: Medium) {
        self.render_to_with(w, source, m, GenMemo::default())
    }

    /// `render_to` with the render's generator memo (BG3a): the render a
    /// `Packs` answer runs again shares it.
    fn render_to_with(&self, w: &mut dyn std::io::Write, source: &str, m: Medium, mut memo: GenMemo) {
        let _scope=self.scope();
        // A FRAME IS ONE RESIDENT DOCUMENT (VT1): the windowed and unit paths
        // read the source again, which the morph has not touched.
        let scene = !self.cfg.vt_time.is_empty();
        if !scene && (self.render_windows(w, true, source, m, &mut memo) || self.render_eager(w, true, source, m, None)) { return; }
        let mut prepared = None;
        if !scene && self.units_screen(source) {
            let (ok, _, d) = self.render_units(w, true, source, m, 0, false);
            if ok { return; }
            prepared = d;
        }
        let mut d = match prepared {
            Some(d) => d,
            None => {
                let mut d = self.expand_with(source, true, memo);
                d.render_owned = true;
                d.resolve_unguarded(self);
                d
            }
        };
        let mut p = self.project_unguarded(&mut d, m);
        if let Some(ps) = self.cfg.packs_answer.clone() {
            if ps.get_mode() != packs::Mode::Never || ps.get_required() {
                let mut next = self.cfg.clone();
                next.packs_answer = None;
                if ps.answer_unguarded(&mut next, &p) > 0 {
                    return Engine::new(&next).render_to_with(w, source, m, std::mem::take(&mut d.gens));
                }
            }
        }
        self.emit_to_unguarded(w, &mut p, &mut d, true);
    }

    /// The bytes path is the writer path into a buffer (BG1a); a file kin
    /// refused answers no bytes, as it always did.
    fn emit_unguarded(&self, p: &mut Projection, d: &mut Document) -> Vec<u8> {
        let mut file = Vec::new();
        if self.emit_to_unguarded(&mut file, p, d, false) < 0 { file.clear(); }
        file
    }

    /// Stage 3 into `w`, answering kin's answer. A document still waiting on
    /// faces may run the stage more than once (R1): an attempt streams to `w`
    /// until a face is wanted and is held from then on, written only if it is
    /// the last; a later attempt does not write again what an earlier one
    /// wrote, but checks it makes the same bytes there (`emit-incomplete` if
    /// not). See the Go host's `emitTo`.
    fn emit_to_unguarded(&self, w: &mut dyn std::io::Write, p: &mut Projection, d: &mut Document, strict: bool) -> i32 {
        let _stage_clock=StageClock::start();
        let _scope=self.scope();
        let mut sink = StreamSink { w, written: 0, hash: FNV_OFFSET, before: 0, verify: 0, vhash: FNV_OFFSET, held: Vec::new(), diverted: false };
        let mut answer;
        loop {
            let before = port::face_wants();
            sink.attempt(before);
            answer = self.emit_stage(p, d, &mut sink);
            if d.pending_faces()==0 || port::face_wants()==before || !d.refill_faces(before) { break; }
        }
        sink.finish(answer >= 0);
        if answer < 0 && sink.written > 0 && strict {
            panic!("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them");
        }
        answer
    }

    fn emit_stage(&self, p: &mut Projection, d: &mut Document, sink: &mut StreamSink) -> i32 {
        let baseurl=d.base_url();
        let mut paint = p.paint_inputs(self, d, p.pages());
        d.require_resolved();
        let (pictures,bg_base)=d.emission_pictures(self,&mut p.geo);
        let pb:Vec<&[u8]>=pictures.iter().flat_map(|(kind,bytes,vector)|[kind.as_slice(),bytes.as_slice(),vector.as_slice()]).collect();
        let last_attempt = d.pending_faces() == 0 || {
            let mut imgs = d.image_table();
            let mut cimg = d.css_image_table();
            emitfile::ef_svg_request(&mut imgs, &mut cimg) == 0
        };
        if d.lazy_mark >= 0 && last_attempt && port::cells_len(&d.block_marks) > 0 {
            // THE CUT (BG2b-4a, D1695): every held host's records given back
            // from the arenas emission does not read. Only when this attempt
            // is the last: no face is pending, or nothing emission draws can
            // ask for one (an SVG picture's text).
            let [_, _, _, _, _, _, cwm, _, _, _, _] = &mut d.cw;
            let mut disp = d.disp.take().unwrap_or_else(port::Cells::new);
            let mut unused = port::Cells::new();
            let sizes = if port::cells_len(&mut paint.plan) > 0 { &mut unused } else { &mut d.ut_sizes };
            lazyorder::lz_cut_dead(&mut d.block_marks, &mut d.style, &mut d.style_index,
                &mut disp, cwm, &mut d.slot_of, sizes);
            d.disp = Some(disp);
        }
        let (mut boxes,mut kids,root)=d.boxes.take().unwrap();
        let fb: Vec<&[u8]> = d.faces.iter().chain(d.derived.iter()).map(|f| &f.sfnt[..]).collect();
        let mut out = port::Cells::new();
        let pages = p.pages();
        let mut raster_budget=port::Cells::new();crate::nome::limits::lk_budget_copy(&mut d.limit_counters.borrow_mut(),&mut raster_budget);
        // D1405: the document's profiles ride in its own copy of the job.
        let mut job=self.cfg.job.clone();
        if port::cells_len(&d.profiles) > 0 { let mut own=port::Cells::new(); crate::nome::pdfjob::jb_with_profiles(&mut job,&mut d.profiles,&mut own); job=own; }
        // D1884: ONE ENTROPY DRAW A RENDER. The windows' file is one file, so
        // its keys and identifier come from the first write window's draw.
        let mut job = match d.gens.window.as_mut() {
            Some(win) => win.job.get_or_insert_with(|| self.cfg.with_entropy(job)).clone(),
            None => self.cfg.with_entropy(job),
        };
        let mut spill: Box<dyn Spill> = match &self.cfg.spill {
            None => Box::new(MemorySpill::default()),
            Some(open) => match open() {
                Ok(s) => s,
                Err(e) => panic!("spill-failed: the spill could not be opened: {}", e),
            },
        };
        let mut put = |b: &[u8]| sink.put(b);
        // D1914: a windowed render's held pages are the render's, kept across
        // its windows' emissions; on the embedder's spill when it gave one.
        let held_store = d.gens.window.as_mut().map(|win| win.held_store.get_or_insert_with(|| {
            let open = self.cfg.spill.clone().map(|o| Box::new(move || o()) as port::HeldOpener);
            std::rc::Rc::new(std::cell::RefCell::new(port::HeldStore::new(open)))
        }).clone());
        let scope = port::EmissionScope::enter(port::Emission::new(&mut put, &mut *spill).with_held(held_store));
        let mut scratch: (port::Cells, [port::Cells; 9], [port::Cells; 8]) = Default::default();
        // D1884: a window's `out` is its held file's prefix, which kin keeps
        // after a window that is not the last when the file is held; the
        // last window's `ef-sink-rest` drains it.
        let windowed = d.gens.window.is_some();
        let (st, [index, sizes, sheets, xref, pics, seen, pairs, cmap, hs], out, carry, marks, mbytes, links, lbytes, plain, fwd, fids) = match d.gens.window.as_mut() {
            // D1946: and EW5's forward table, which its bookmark labels read.
            Some(win) => (&mut win.st, &mut win.pdf, &mut win.held, &mut win.carry, &mut win.marks, &mut win.mbytes, &mut win.links, &mut win.lbytes, &mut win.plain, &mut win.fwd, &mut win.fids),
            None => { let (ctl, pdf, [c, mk, mb, lk, lb, pl, fw, fi]) = &mut scratch; (ctl, pdf, &mut out, c, mk, mb, lk, lb, pl, fw, fi) },
        };
        let answer = emitfile::ef_step(&mut paint.steps, &mut paint.colours, &mut paint.borders,
            &mut paint.radii, &mut paint.images, &mut paint.lattice, &mut paint.index,
            &mut p.placed, &mut p.windows, &mut p.frags, &mut p.texts, &mut p.runs,
            p.mode, &mut p.geo, p.prog, pages, &pb, &mut p.svg, bg_base, &fb, &mut p.uni,
            &mut boxes, &mut d.nodes, &mut d.attrs, &mut d.text, &d.ut_text, &mut d.ut_rows,
            baseurl.as_bytes(), &mut d.link_rows, &mut paint.tags, out, &mut raster_budget, &mut d.cw[8],
            &mut job, &mut kids, d.pgen.as_mut().unwrap(), &mut d.gcx, &mut p.state,
            &mut paint.plan, &mut d.ut_sizes, &mut d.ut_lens, st, index, sizes, sheets, xref, pics, seen, pairs, cmap,
            carry, marks, mbytes, hs, links, lbytes, plain, fwd, fids);
        drop(scope);
        d.boxes = Some((boxes, kids, root));
        // Anything the port left in `out` (none while an emission is installed).
        if !windowed && port::cells_len(&out) > 0 {
            let file: Vec<u8> = (0..port::cells_len(&out)).map(|i| port::cells_at(&out, i) as u8).collect();
            if let Err(e) = put(&file) {
                panic!("sink-failed: the output writer refused the file's bytes: {}", e);
            }
        }
        answer
    }

    /// SPEC §8's `render(source, medium) → bytes`: the whole engine in one call.
    /// A CONVENIENCE AND NOT A FIFTH STAGE.
    ///
    /// IT NEVER PANICS (D1484): a refusal, a limit breach, a broken executor
    /// or a bug in nome is the `Err`, whose `kind()` and `name()` say which and
    /// whose `message()` is the diagnostic. The engine is reusable after one.
    pub fn render(&self, source: &str, m: Medium) -> std::result::Result<Vec<u8>, Error> {
        guarded(|| self.render_unguarded(source, m))
    }

    fn render_unguarded(&self, source: &str, m: Medium) -> Vec<u8> {
        self.render_with(source, m, GenMemo::default())
    }

    /// `render` with the render's generator memo (BG3a): the render a `Packs`
    /// answer runs again shares it, so a memoised generator is read once.
    fn render_with(&self, source: &str, m: Medium, mut memo: GenMemo) -> Vec<u8> {
        let _scope=self.scope();
        // A FRAME IS ONE RESIDENT DOCUMENT (VT1): the windowed and unit paths
        // read the source again, which the morph has not touched.
        let scene = !self.cfg.vt_time.is_empty();
        let mut file = Vec::new();
        if !scene && self.render_windows(&mut file, false, source, m, &mut memo) { return file; }
        // EW2 (D1876): an eager ledger above `eager-window-pages`.
        let mut file = Vec::new();
        if !scene && self.render_eager(&mut file, false, source, m, None) { return file; }
        // EW5 (D1897): any other eager document above the threshold that the
        // census admits; one it refuses is projected from the prepared document.
        let mut prepared = None;
        if !scene && self.units_screen(source) {
            let mut file = Vec::new();
            let (ok, _, d) = self.render_units(&mut file, false, source, m, 0, false);
            if ok { return file; }
            prepared = d;
        }
        let mut d = match prepared {
            Some(d) => d,
            None => {
                let mut d = self.expand_with(source, true, memo);
                d.render_owned = true;
                d.resolve_unguarded(self);
                d
            }
        };
        let mut p = self.project_unguarded(&mut d, m);
        // D1462: what the config's `Packs` obtained for this render's
        // warnings, registered on a copy and rendered again; with none, or
        // nothing missing, this is the render it always was.
        if let Some(ps) = self.cfg.packs_answer.clone() {
            if ps.get_mode() != packs::Mode::Never || ps.get_required() {
                let mut next = self.cfg.clone();
                next.packs_answer = None;
                if ps.answer_unguarded(&mut next, &p) > 0 {
                    return Engine::new(&next).render_with(source, m, std::mem::take(&mut d.gens));
                }
            }
        }
        self.emit_unguarded(&mut p, &mut d)
    }

    /// SPEC 2.2's loop, `pj_project` (HK.4): this builds its inputs -- §5.6's
    /// tables, the page geometry, the break values, the floats' shapes -- and
    /// reads the arenas a `Projection` keeps. The Go host's comment has the rest.
    ///
    /// A refusal, a breach or a bug is the `Err`, never a panic (D1484).
    pub fn project(&self, d: &mut Document, m: Medium) -> std::result::Result<Projection, Error> {
        guarded(|| self.project_unguarded(d, m))
    }

    fn project_unguarded(&self, d: &mut Document, m: Medium) -> Projection {
        let _stage_clock=StageClock::start();
        let _scope=self.scope();
        // R1: a stage that asked for a pending face runs again once filled.
        if d.pending_faces()==0 { return self.project_stage(d, m); }
        loop {
            let before=port::face_wants();
            let p=self.project_stage(d, m);
            if port::face_wants()==before || !d.refill_faces(before) { return p; }
        }
    }

    /// One projection and, for a document with `@container` rules, SPEC 2.2's
    /// loop one level out (D1323); see the Go host.
    fn project_stage(&self, d: &mut Document, m: Medium) -> Projection {
        let mut p = self.project_once(d, m);
        // B24: a `cq*` length also reads the containers' sizes.
        if !d.projects_again() {
            return p;
        }
        for _ in 0..cq::cq_rounds() {
            d.used();
            let changed = {
                let (boxes, _, _) = d.boxes.as_mut().unwrap();
                cq::cq_measure(&mut d.cq, &mut d.nodes, boxes, &mut p.frags,
                               &d.ut_text, &mut d.ut_rows, &mut d.ut_sizes,
                               &mut d.ut_lens, d.cfg.root_font_size,
                               p.medium.inline, p.medium.first_room, &mut d.vp)
            };
            if changed == 0 {
                break;
            }
            self.cascade(d);
            d.disp = None;
            d.pgen = None;
            d.boxes = None;
            p = self.project_once(d, m);
        }
        p
    }

    fn project_once(&self, d: &mut Document, m: Medium) -> Projection {
        self.project_step(d, m).expect("ordinary projection")
    }

    fn project_step(&self, d: &mut Document, m: Medium) -> Option<Projection> {
        self.media(d, m);
        // B25: the page takes the root's writing mode unless the embedder
        // named one (`pj-page-medium`); see the Go host.
        let m = {
            cascadeloop::cw_wm_grow(&mut d.cw[6], &mut d.nodes);
            let mut used = port::Cells::new();
            projloop::pj_page_medium(&mut d.cw[6], &mut d.nodes, m.inline, m.first_room,
                m.next_room, m.mode, m.dir, &mut used);
            Medium { inline: port::cells_at(&used, 0), first_room: port::cells_at(&used, 1),
                     next_room: port::cells_at(&used, 2), mode: port::cells_at(&used, 3),
                     dir: port::cells_at(&used, 4) }
        };
        // The viewport is the first page's page area (D1225); see the Go host.
        {
            let [_, _, _, cw_dx, cw_db, _, _, _, cpg, _, _] = &mut d.cw;
            projloop::pj_viewport_guess(cpg, &mut d.cdt, cw_dx, cw_db, m.inline,
                m.first_room, m.next_room, m.mode, m.dir, d.cfg.root_font_size, &mut d.vp);
        }
        d.box_tree(self);
        if d.render_owned { d.release_cascade(); }
        // Kin selects geometry after root break propagation (D1124).
        let mut geo = port::Cells::new();
        let mut facts = port::Cells::new();
        let mut model = port::Cells::new();
        d.layout_facts(self, &mut facts, &mut model);
        let root_box = d.box_tree(self);
        // D1882: the writing modes are the cascade's own arena, lent and not
        // copied (8 bytes a node); `pj-step` only reads them.
        cascadeloop::cw_wm_grow(&mut d.cw[6], &mut d.nodes);
        let mut imgs = d.image_table();
        d.used();
        d.derive_faces();
        let (fdesc, mut fspan) = d.face_table();
        let (mut boxes, mut kids, _) = d.boxes.take().unwrap();
        let mut brk = port::Cells::new();
        let mut frags = port::Cells::new();
        let mut placed = port::Cells::new();
        let mut windows = port::Cells::new();
        let mut texts = port::Cells::new();
        let mut runs = port::Cells::new();
        let mut uni = port::Cells::new();
        let mut out = port::Cells::new();
        let mut info = port::Cells::new();
        let mut cimg = d.css_image_table();
        let (mut skeys, spic) = d.shape_pictures();
        let spics: Vec<&[u8]> = spic.iter().map(|b| &b[..]).collect();
        let fb: Vec<&[u8]> = d.faces.iter().chain(d.derived.iter()).map(|f| &f.sfnt[..]).collect();
        let [_, _, _, cw_dx, cw_db, _, wmd, _, cpg, _, _] = &mut d.cw;
        let mut scratch = (port::Cells::new(), port::Cells::new(), port::Cells::new(), port::Cells::new(),
            port::Cells::new(), port::Cells::new());
        let (st, summary, carry, plain, fwd, fids) = match d.gens.window.as_mut() {
            Some(win) => (&mut win.st, &mut win.summary, &mut win.carry, &mut win.plain, &mut win.fwd, &mut win.fids),
            None => (&mut scratch.0, &mut scratch.1, &mut scratch.2, &mut scratch.3, &mut scratch.4, &mut scratch.5),
        };
        projloop::pj_step(&mut boxes, &mut kids, &mut d.nodes, &mut d.attrs,
            &mut d.text, &d.ut_text, &mut d.ut_rows, &mut d.ut_sizes, &mut d.ut_lens,
            wmd, &mut imgs, &fb, &fdesc, &mut fspan, &mut facts, &mut model,
            &mut brk, &mut d.grid_names, &mut d.grid_text,
            &mut d.auto_block, &mut d.link_rows, &mut frags, &mut placed,
            &mut windows, &mut texts, &mut runs, &mut uni, &mut out, &mut info, cpg,
            &mut d.cdt, cw_dx, cw_db, d.pgen.as_mut().unwrap(), &mut d.pimg,
            &mut d.gcx, &mut d.style, &mut d.style_index, &mut d.cnames, &mut d.ctext, &mut geo, root_box, m.inline, m.first_room, m.next_room, m.mode, m.dir,
            d.cfg.root_font_size, &mut d.ut_share[1], d.cfg.viewport_width,
            d.cfg.viewport_height, &mut d.vp, &mut cimg, &mut skeys, &spics, d.render_owned as i32, st, summary, carry, plain, fwd, fids);
        drop(fb);
        d.boxes = Some((boxes, kids, root_box));
        if port::cells_len(&info) == 0 {
            if let Some(win) = d.gens.window.as_mut() { win.uni = uni; }
            return None;
        }
        let mut projection=Projection {
            svg:port::Cells::new(),
            state: out,
            boxes: port::cells_at(&mut info, projloop::pj_info_boxes()),
            pages: port::cells_at(&mut info, projloop::pj_info_pages()),
            rounds: port::cells_at(&mut info, projloop::pj_info_rounds()),
            settled: port::cells_at(&mut info, projloop::pj_info_settled()) == 1,
            frags,
            placed,
            windows,
            mode: m.mode,
            texts,
            runs,
            uni,
            inline: port::cells_at(&geo, pagectx::pcx_geo_inline_field(m.mode)),
            first_room: port::cells_at(&geo, pagectx::pcx_geo_room_field(m.mode)),
            next_room: port::cells_at(&geo, pagectx::pcx_geo_stride() + pagectx::pcx_geo_room_field(m.mode)),
            geo,
            prog: port::cells_at(&info, projloop::pj_info_progression()),
            medium: m,
            missing: port::cells_at(&info, projloop::pj_info_missing()),
            missing_text: String::new(),
            missing_wants: String::new(),
            missing_pairs: port::Cells::new(),
            missing_more: 0,
            missing_hyphenation: String::new(),
            missing_segmentation: String::new(),
            prince_compat: String::new(),
        };
        if port::cells_len(&d.pcseen) > 0 {
            let mut words = Vec::new();
            prince::pc_text(&mut d.pcseen, &mut words);
            projection.prince_compat = String::from_utf8_lossy(&words).to_string();
        }
        let mut segs = Vec::new();
        if segreg::sr_missing(&mut d.nodes, &mut d.text, &mut segs) > 0 {
            projection.missing_segmentation = String::from_utf8_lossy(&segs).to_string();
        }
        let mut words = Vec::new();
        if hyphenreg::hr_missing(&mut d.nodes, &mut d.attrs, &mut d.text,
                                 &d.ut_text, &mut d.ut_rows, 0, &mut words) > 0 {
            projection.missing_hyphenation = String::from_utf8_lossy(&words).to_string();
            // A SLIM BUILD WITHOUT THE BUNDLED DICTIONARIES (B15) says when one
            // of them would have answered: WebAssembly then fetches them.
            if port::bundled_hyphenation().is_empty() {
                let mut bundled = Vec::new();
                if hyphenreg::hr_missing(&mut d.nodes, &mut d.attrs, &mut d.text,
                                         &d.ut_text, &mut d.ut_rows, 1, &mut bundled) > 0 {
                    port::want_bundled_hyphenation();
                }
            }
        }
        if projection.missing > 0 {
            let mut msg = Vec::new();
            projloop::pj_missing_text(&mut info, &d.ut_text, &mut d.ut_rows, &mut msg);
            projection.missing_text = String::from_utf8_lossy(&msg).to_string();
            projloop::pj_missing_pairs(&mut info, &d.ut_text, &mut d.ut_rows, &mut projection.missing_pairs);
            projection.missing_more = port::cells_at(&info, projloop::pj_info_missing_more());
            let mut wants = Vec::new();
            projloop::pj_missing_wants(&mut info, &mut d.nodes, &mut d.attrs, &mut d.text, &mut wants);
            projection.missing_wants = String::from_utf8_lossy(&wants).to_string();
        }
        let mut cimg=d.css_image_table(); if emitfile::ef_svg_request(&mut imgs,&mut cimg)==1 { projection.prepare_svg(self,d); }
        Some(projection)
    }

    /// SPEC §8's stages 0 and 1: the source parsed and expanded to a fixpoint,
    /// then settled. A refusal, a breach or a bug is the `Err` (D1484).
    pub fn expand(&self, source: &str) -> std::result::Result<Document, Error> {
        guarded(|| self.expand_unguarded(source))
    }

    fn expand_unguarded(&self, source: &str) -> Document {
        self.expand_as_unguarded(source, false)
    }

    /// `expand`, and with `lazily` the lazy render's: the node mark taken
    /// after the fixpoint (BG2b, D1660). `render` asks for it.
    fn expand_as_unguarded(&self, source: &str, lazily: bool) -> Document {
        self.expand_with(source, lazily, GenMemo::default())
    }

    /// `expand_as` with the render's generator memo (BG3a): a new pass over
    /// it, meeting the generators from the first in kin's order.
    fn expand_with(&self, source: &str, lazily: bool, memo: GenMemo) -> Document {
        let _scope=self.scope();
        let mut d = self.parse_unguarded(source);
        d.gens = memo;
        d.gens.at = 0;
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
        self.settle_as(&mut d, lazily);
        d
    }

    /// SPEC §8's stage 0 alone: the source parsed, with the registry comment
    /// prepended and the quirks bit kept.
    pub fn parse(&self, source: &str) -> std::result::Result<Document, Error> {
        guarded(|| self.parse_unguarded(source))
    }

    fn parse_unguarded(&self, source: &str) -> Document {
        let _scope=self.scope();
        let _stage_clock=StageClock::start();
        // THE REGISTRY COMMENT GOES INTO THE DOCUMENT — D225. Without it
        // every element the engine annotates reads as stale and is offered
        // again, for ever.
        let full = format!("{}{}", self.registry_comment(), source);
        // AN HTML DOCUMENT IS THE HTML COMPILER'S DOM (D1467), with the
        // registry comment parsed in rather than inserted.
        let t = compile_html(full.as_bytes());
        self.parse_built(t, !self.registry_comment().is_empty(), false)
    }

    /// Stage 0 on a built tree: what `expand_tree` does before its fixpoint,
    /// for a host that runs the expansion loop itself (`parse`'s twin).
    pub fn parse_tree(&self, t: TreeBuilder) -> std::result::Result<Document, Error> {
        guarded(|| self.parse_tree_unguarded(t))
    }

    fn parse_tree_unguarded(&self, mut t: TreeBuilder) -> Document {
        let _scope=self.scope();
        let _stage_clock=StageClock::start();
        t.finish();
        self.parse_built(t, false, true)
    }

    /// A host-timed stage boundary (the Wasm module's `nome_stage_check`): the
    /// `stage-ms` limit is this engine's, not the thread's (D1499).
    pub(crate) fn check_stage(&self, elapsed_ns: i64) {
        let _scope = self.scope();
        crate::nome::limits::lk_stage(elapsed_ns);
    }

    /// Reads `source` with `compiler` under THIS engine's limits and settings
    /// (D1499): a compiler runs before any engine call, and nothing is
    /// installed on the thread between calls, so `entities` and the other
    /// limits a compile reaches are the config's only through here.
    pub fn compile(&self, compiler: &dyn Compiler, source: &[u8]) -> std::result::Result<TreeBuilder, Error> {
        let _scope = self.scope();
        compiler.compile(source)
    }

    /// Stage 0 and stage 1 (SPEC §8) on a built tree: what `expand` does once
    /// its HTML is parsed.
    pub fn expand_tree(&self, t: TreeBuilder) -> std::result::Result<Document, Error> {
        guarded(|| {
            let mut d = self.parse_tree_unguarded(t);
            {
                let mut guard = ReleaseGuard { d: &mut d };
                self.run_fixpoint(guard.d);
            }
            self.settle_unguarded(&mut d);
            d
        })
    }

    /// A Document around a built tree. `insert` puts the engine's registry
    /// comment in as the document's first child, which a parsed document has
    /// had prepended to its source instead.
    fn parse_built(&self, mut t: TreeBuilder, prepended: bool, insert: bool) -> Document {
        // THE `time` SETTING'S ANIMATIONS (VT3): their start times are read
        // off the unmorphed tree's scene, so it is taken before the morph.
        let mut run = t.anim.take();
        let scene_run = run.is_some();
        if !self.cfg.vt_time.is_empty() {
            run = Some(self.time_run(&t, prepended));
        }
        // THE `time` SETTING (VT1): the document's timeline applied to the
        // parsed tree before stage 0, so the morphed tree is what expands.
        self.cfg.morph_for(&mut t);
        if let Some(r) = run.as_mut() {
            if !scene_run { r.fixed = dom::node_count(&mut t.nodes); }
        }
        let mut d = Document::empty(self.cfg.clone());
        d.anim = run;
        d.nodes = t.nodes;
        d.attrs = t.attrs;
        d.text = t.text;
        d.root = t.doc;
        d.quirks = t.quirks;
        let mut prepended = prepended;
        let rc = self.registry_comment();
        if insert && !rc.is_empty() {
            let payload = &rc.as_bytes()[4..rc.len() - 3];
            let c = dombuild::db_comment(&mut d.nodes, &mut d.text, payload);
            let first = dom::first_child(&mut d.nodes, d.root);
            dom::insert_before(&mut d.nodes, d.root, c, first);
            prepended = true;
        }
        // THE DOCUMENT'S OWN RECORD, READ AND THEN REMOVED -- and read HERE,
        // because the engine's comment is in the tree now and a later reader
        // cannot tell the two apart.
        Self::take_record(&mut d, prepended);
        d
    }

    /// EVERYTHING STAGE 1 DOES ONCE THE FIXPOINT IS REACHED: slots assigned,
    /// the config's sheets and the three conditional built-in ones added, the
    /// document's own sheets collected, and the cascade run.
    ///
    /// SEPARATE FROM `parse` FOR ONE REASON: the expansion loop runs between
    /// them, and a host that cannot block has to be able to stand in the gap.
    pub fn settle(&self, d: &mut Document) -> std::result::Result<(), Error> {
        guarded(|| self.settle_unguarded(d))
    }

    fn settle_unguarded(&self, d: &mut Document) {
        self.settle_as(d, false)
    }

    fn settle_as(&self, d: &mut Document, lazily: bool) {
        let _scope=self.scope();
        // THE USER-AGENT SHADOW TREES FIRST (D859): `<details>`' §15.5.5.
        slots::ua_shadows(&mut d.nodes, &mut d.attrs, &mut d.text);
        // THE LAZY RENDER'S NODE MARK (BG2b, D1660): every candidate host's
        // shadow tree numbered after every other node, before anything but
        // the expansion record has read a node number.
        if lazily {
            d.lazy_marks = port::Cells::new();
            d.lazy_mark = lazy::lz_mark(&mut d.nodes, &mut d.xr, &mut d.attrs, &mut d.text,
                                        &mut d.lazy_marks);
            // THE MEMO (BG2b-4a, D1694): each candidate host's tree as the
            // mark left it, in a store of its own.
            lazyorder::lz_memo_put(&mut d.memo, &mut d.nodes, &mut d.attrs, &mut d.text,
                                   &mut d.lazy_marks);
        }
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
            self.step_unguarded(d, &mut dr, el);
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
    pub fn step(&self, d: &mut Document, dr: &mut Driver, el: i32) -> std::result::Result<(), Error> {
        guarded(|| self.step_unguarded(d, dr, el))
    }

    fn step_unguarded(&self, d: &mut Document, dr: &mut Driver, el: i32) {
        let _scope=self.scope();
        let tag = d.tag_name(el);
        if let Some(win) = d.gens.window.as_mut().filter(|win| win.client) {
            d.gens.at += 1;
            win.invalid |= d.gens.at > 1;
            let shadow = format!("{}{}{}", win.frame.head, win.buf, win.frame.tail);
            let state = win.frame.state.clone();
            dr.apply(d, el, shadow.as_bytes(), b"", state.as_bytes());
            return;
        }
        if let Some(g) = self.gens.get(&tag).cloned() {
            let answered = self.generated(d, dr, el, &tag, &g);
            let a = if d.live(el) == 1 { answered } else { Answer::default() };
            dr.apply(d, el, a.shadow.as_bytes(), a.children.as_bytes(), a.state.as_bytes());
            return;
        }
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

    /// A generator element's answer (BG3a): open (or the render's memo),
    /// every chunk drained in order into the shadow root, close.
    fn generated(&self, d: &mut Document, dr: &mut Driver, el: i32, tag: &str, g: &GenReg) -> Answer {
        use crate::nome::bulkgen as gr;
        let at = d.gens.at;
        d.gens.at += 1;
        if let Some(mut window) = d.gens.window.take() {
            if at != 0 {
                window.invalid = true;
                d.gens.window = Some(window);
                return Answer { shadow: String::new(), children: String::new(), state: String::new() };
            }
            if window.closer.rows.is_none() && !window.replaying() {
                let mut ctx = Context { e: self, d, dr, el };
                let (frame, rows) = (g.open)(&mut ctx)
                    .unwrap_or_else(|err| std::panic::panic_any(gen_failure(tag, gr::gr_at_open(), err)));
                window.closer.rows = Some(rows);
                window.account = port::Cells::new();
                gr::gr_init(&mut window.account);
                gr::gr_charge(&mut window.account, size32(frame.head.len() + frame.tail.len()), 0);
                window.invalid = pull::pl_frame(frame.head.trim().to_ascii_lowercase().as_bytes(), frame.tail.trim().as_bytes()) == 0;
                window.frame = frame;
            }
            let answer = Answer { shadow: format!("{}{}{}", window.frame.head, window.buf, window.frame.tail),
                                  children: String::new(), state: window.frame.state.clone() };
            d.gens.window = Some(window);
            return answer;
        }
        while d.gens.takes.len() <= at {
            d.gens.takes.push(None);
        }
        let keep = !g.replayable;
        let memo = match &d.gens.takes[at] {
            Some(t) if keep && t.borrow().tag == tag && t.borrow().done => Some(t.clone()),
            _ => None,
        };
        let mut cur = match memo {
            Some(take) => GenCursor { tag: tag.to_string(), take, closer: GenCloser { rows: None }, keep, ended: true },
            None => {
                let opened = {
                    let mut ctx = Context { e: self, d: &mut *d, dr: &mut *dr, el };
                    (g.open)(&mut ctx)
                };
                let (frame, rows) = match opened {
                    Err(e) => std::panic::panic_any(gen_failure(tag, gr::gr_at_open(), e)),
                    Ok(v) => v,
                };
                let take = Rc::new(RefCell::new(GenTake { tag: tag.to_string(), frame, chunks: Vec::new(), done: false }));
                if keep {
                    d.gens.takes[at] = Some(take.clone());
                }
                GenCursor { tag: tag.to_string(), take, closer: GenCloser { rows: Some(rows) }, keep, ended: false }
            }
        };
        let frame = cur.take.borrow().frame.clone();
        gr::gr_charge(&mut d.gen_st, size32(frame.head.len() + frame.tail.len()), 0);
        let mut shadow = String::new();
        shadow.push_str(&frame.head);
        let mut i = 0;
        while let Some(chunk) = cur.chunk(i) {
            gr::gr_charge(&mut d.gen_st, size32(chunk.len()), 1);
            shadow.push_str(&chunk);
            i += 1;
        }
        shadow.push_str(&frame.tail);
        cur.closer.finish(tag);
        Answer { shadow, children: String::new(), state: frame.state }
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
        panic!("registry-comments: this document carries {} registry comments and a document may \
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

/// Encoded input and kin-owned intrinsic/parsed-source arenas.
#[derive(Clone)]
pub struct Image {
    pub width:i32, pub height:i32, pub kind:String, pub bytes:Vec<u8>, pub info:port::Cells,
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

/// One `@font-face` the resolve phase filled: what the page calls it, the
/// sfnt bytes stage 2 will shape with, and the one number it needs before it
/// can scale any of them.
///
/// THE BYTES AND NOT JUST A HEADER, which is where a font differs from an
/// image: stage 2 cannot lay a line out without the font's own tables.
pub struct Face {
    pub family: String,
    /// Borrowed for a bundled face (R1, D1286): the embedded bytes, checked
    /// once a process and shared rather than copied into every document.
    pub sfnt: std::borrow::Cow<'static, [u8]>,
    /// "sfnt" or "woff" — WHICH CONTAINER it came in, not what it is now.
    /// Empty for bytes that were fetched and are not a font this build
    /// reads.
    pub kind: String,
    pub units_per_em: i32,
    /// The rule's `font-family`, `font-weight`, `font-style` and
    /// `font-stretch` joined by semicolons -- what `fp-describe` reads to
    /// match an element to this face (D898).
    pub descr: String,
    /// Where a PENDING face's bytes are (R1, D1286): a bundled face no used
    /// `font-family` list reached keeps its place with no bytes until layout
    /// asks for it. See the Go host's `fillFaces`.
    pub(crate) url: String,
    pub(crate) pending: bool,
}

fn at_density(px:i32,den:i32) -> i32 { resolveplan::rp_density(px,den) }

/// `rs-decode-face`'s host half: the program, its container and its em square.
/// A raw sfnt keeps the bytes it came in, borrowed or owned, without a copy.
fn decode_face(bytes: std::borrow::Cow<'static, [u8]>) -> (std::borrow::Cow<'static, [u8]>, String, i32) {
    let mut sfnt = Vec::new(); let mut kind = Vec::new();
    let result = resolveplan::rp_font(&bytes, &mut sfnt, &mut kind);
    let program = if result == resolveplan::rp_font_raw() { bytes } else { std::borrow::Cow::Owned(sfnt) };
    let upem = resolveplan::rp_em(&program, result);
    (program, String::from_utf8_lossy(&kind).to_string(), upem)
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
fn build_sheet(d:&mut Document,mut s:Sheet) -> Sheet {
    let o=d.ord_for(s.origin); let mut out=Vec::new();
    resolvesheet::rb_build(&s.src,&mut out,&mut s.rules,&mut s.decls,&mut s.sels,&mut s.toks,&mut s.owner,&mut s.applies,&mut d.cnames,&mut d.ctext,&mut d.lys[o].1,&mut d.ly_text[o].1,d.cfg.viewport_width,d.cfg.viewport_height,d.cfg.device_pixel_ratio,d.cfg.root_font_size,s.layer,s.media.as_bytes(),&mut d.pcseen);
    s.src=out; s
}

impl Engine {
    /// Fills the style arena for every element and every property any sheet
    /// declares. Every element, because inheritance reads across them.
    /// AND IT DROPS THE PSEUDO-ELEMENTS' ARENAS, which is what keeps a
    /// cascaded answer from outliving the cascade that made it: the resolve
    /// phase runs this AGAIN when a `<link>` brought sheets, and a `::before`
    /// asked about before that would be answered out of the arena the first
    /// cascade built. D778, and the Go half has the same two lines.
    /// Marks every sheet again against `m`'s page box (`rb_mark`, D1227) and
    /// cascades again when an answer moved; see the Go host's `media`.
    fn media(&self, d: &mut Document, m: Medium) {
        let mut moved = 0;
        for s in d.sheets.iter_mut() {
            moved |= resolvesheet::rb_mark(&mut s.applies, &mut s.rules, &s.src, &mut s.toks, s.media.as_bytes(), m.inline, m.first_room, m.mode, d.cfg.device_pixel_ratio, d.cfg.root_font_size);
        }
        if moved == 1 { self.cascade(d); d.disp = None; d.pgen = None; d.boxes = None; }
    }

    fn cascade(&self, d: &mut Document) {
        self.cascade_once(d);
        // B24 (D1400): a `style()` container query reads the last cascade's
        // computed values (`nome.cqstyle`); the Go half has why.
        for _ in 0..cq::cq_rounds() {
            let mut want = port::Cells::new();
            for s in d.sheets.iter_mut() {
                if cq::cq_any(&mut s.applies) == 1 {
                    cq::cq_style_want(&mut want, &mut s.rules, &s.src, &mut s.toks,
                                      &mut d.cnames, &mut d.ctext);
                }
            }
            if port::cells_len(&want) == 0 {
                return;
            }
            let [_, _, _, cdx, cdb, _, _, _, _, _, _] = &mut d.cw;
            if cqstyle::cs_style_measure(&mut d.cq, &mut want, &mut d.style,
                                         &mut d.style_index, &mut d.nodes,
                                         &mut d.cnames, &mut d.ctext, &mut d.cdt,
                                         cdx, cdb) == 0 {
                return;
            }
            self.cascade_once(d);
        }
    }

    fn cascade_once(&self, d: &mut Document) {
        d.ablocks.clear();
        self.cascade_pass(d);
        // VT3 (VT-127): A DOCUMENT AT A RENDER TIME cascades again with each
        // animated element's values at the animation origin; the Go half has
        // why.
        if d.anim.is_some() {
            let blocks = self.anim_blocks(d);
            if !blocks.is_empty() {
                d.ablocks = blocks;
                self.cascade_pass(d);
            }
        }
    }

    fn cascade_pass(&self, d: &mut Document) {
        d.pstyle.clear();
        d.ut_text.clear();
        port::cells_drop(&mut d.ut_rows, 0);
        port::cells_drop(&mut d.ut_seen, 0);
        port::cells_drop(&mut d.ut_sizes, 0);
        port::cells_drop(&mut d.ut_lens, 0);
        d.inline.clear();
        for i in 0..d.lys.len() {
            let mut ord = port::Cells::new();
            layers::ly_order(&mut d.lys[i].1, &mut ord);
            d.ords[i].1 = ord;
        }
        // THE `style` ATTRIBUTES, each a sheet of its own, built by kin's
        // `rb-style-attr` (HK.6; D577, D608, D564, D175).
        let mut inline_el: Vec<i32> = Vec::new();
        for el in d.elements() {
            let sv = d.attr(el, "style");
            if sv.is_empty() {
                continue;
            }
            let mut is = placeholder();
            is.loaded = true;
            is.inline = true;
            let mut out = Vec::new();
            is.at = resolvesheet::rb_style_attr(sv.as_bytes(), &mut out, &mut is.rules,
                                                &mut is.decls, &mut is.sels, &mut is.toks, &mut d.cnames, &mut d.ctext, &mut d.pcseen);
            if is.at < 0 {
                continue;
            }
            is.src = out;
            d.inline.push(is);
            inline_el.push(el);
        }
        // WHAT `:defined` IS ASKED AGAINST: this engine's registry UNIONED
        // with what the document records it was expanded under (SPEC §2.0.1,
        // D805).
        let mut reg = self.registry_for(d);
        registry::reg_union(&mut reg, &mut d.text, &mut d.was.clone());
        // `nome.cascadeloop` (HK.6): each sheet in the cascade's order, then
        // each attribute, then the loop. The Go half has why.
        let [cel, cmt, cdr, cdx, cdb, cpp, cwm, cor, cpg, ckp, ckn] = &mut d.cw;
        // THE NODE MARK (D1679): the lazy render lists each candidate host's
        // flat descendants after every other element.
        let mark = if d.lazy_mark >= 0 { d.lazy_mark } else { dom::node_count(&mut d.nodes) };
        let n = cascadeloop::cw_begin_at(cel, cmt, cdr, cdx, cdb, cpp, cwm, cor,
                                      &mut d.cdt, cpg, ckp, ckn, &mut d.nodes,
                                      &mut d.attrs, &mut d.text, d.root, mark);
        // EW10 (D1912): a list longer than one batch, a batch at a time; the
        // Go half has why.
        let batch = cascadeloop::cw_batch_size(port::cascade_batch());
        let [cin, cbm, cbo, cph, cpk, cpc, cbs, creg] = &mut d.cwb;
        if cascadeloop::cw_batched(cel, cbs, batch) == 1 {
            cascadeloop::cw_batch_begin(cbs, cin, ckp, &mut d.nodes, batch);
            for i in 0..d.sheets.len() {
                let Sheet { src, rules, decls, toks, owner, applies, origin, ctx, tree, .. } = &mut d.sheets[i];
                let oi = d.ords.iter().position(|(o, _)| o == origin).unwrap();
                cascadeloop::cw_sheet_facts(cdr, cdx, cdb, cpp, &mut d.cdt, cpg, cbs, rules,
                    decls, src, toks, owner, &mut d.ords[oi].1, applies, *tree, *origin, *ctx);
            }
            for k in 0..d.inline.len() {
                let Sheet { src, rules, decls, toks, at, .. } = &mut d.inline[k];
                cascadeloop::cw_inline(cel, cin, cdr, cdx, cdb, cpp, &mut d.cdt,
                                       rules, decls, src, toks, *at, inline_el[k]);
            }
            for k in d.ablocks.iter_mut() {
                let Sheet { src, rules, decls, toks, at, .. } = &mut k.s;
                cascadeloop::cw_animated(cel, cin, cdr, cdx, cdb, cpp, &mut d.cdt,
                                         rules, decls, src, toks, *at, k.el, k.want, k.rank);
            }
            let n = cascadeloop::cw_batches_begin(cel, cpp, cin, cph, &mut d.style);
            let mut lo = 0;
            while lo < n {
                let hi = cascadeloop::cw_batch_end(cel, &mut d.nodes, cbs, lo);
                for w in 0..d.sheets.len() {
                    let Sheet { src, rules, decls, sels, toks, applies, origin, tree, .. } = &mut d.sheets[w];
                    cascadeloop::cw_sheet_range(cel, cbm, cdr, cbs, rules, decls, sels, src, toks,
                        applies, &mut d.nodes, &mut d.attrs, &mut d.text, &mut d.slot_of, &mut reg,
                        &mut d.cq, *tree, *origin, w as i32, lo, hi);
                }
                lo = cascadeloop::cw_batch(cel, cmt, cdr, cdx, cdb, cpp, cwm, &mut d.nodes, cbm,
                    cbo, cin, cbs, cph, cpk, cpc, &mut d.style, lo, hi);
            }
            cascadeloop::cw_batches_end(cel, cmt, cor, cwm, &mut d.nodes, cbs, cin, cbm, cbo,
                cph, cpk, cpc, &mut d.style, &mut d.style_index);
            *creg = reg;
            return;
        }
        for i in 0..d.sheets.len() {
            let Sheet {
                src, rules, decls, sels, toks, owner, applies, origin, ctx,
                tree, ..
            } = &mut d.sheets[i];
            let oi = d.ords.iter().position(|(o, _)| o == origin).unwrap();
            cascadeloop::cw_sheet(
                cel, cmt, cdr, cdx, cdb, cpp, &mut d.cdt, cpg, ckp, ckn, rules,
                decls, sels, src, toks,
                owner, &mut d.ords[oi].1, applies, &mut d.nodes, &mut d.attrs,
                &mut d.text, &mut d.slot_of, &mut reg, &mut d.cq, *tree, *origin,
                *ctx, 0, n,
            );
        }
        for k in 0..d.inline.len() {
            let Sheet { src, rules, decls, toks, at, .. } = &mut d.inline[k];
            cascadeloop::cw_inline(cel, cmt, cdr, cdx, cdb, cpp, &mut d.cdt,
                                   rules, decls, src, toks, *at, inline_el[k]);
        }
        for k in d.ablocks.iter_mut() {
            let Sheet { src, rules, decls, toks, at, .. } = &mut k.s;
            cascadeloop::cw_animated(cel, cmt, cdr, cdx, cdb, cpp, &mut d.cdt,
                                     rules, decls, src, toks, *at, k.el, k.want, k.rank);
        }
        cascadeloop::cw_cascade(cel, cmt, cdr, cdx, cdb, cpp, cor, cwm,
                                &mut d.nodes, &mut d.style,
                                &mut d.style_index);
    }
}

/// The code `nome.selectors` gives a pseudo-element's name, and -1 for a name
/// that is not one of the five it has.
///
/// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division
/// for a medium and D561's for a writing mode.
fn pseudo_code(name: &str) -> i32 {
    selectors::pseudo_name(name.trim().to_ascii_lowercase().as_bytes())
}

impl Document {
    /// Whether the projection may run the cascade again (`project_stage`'s
    /// test): a sheet with `@container` rules, or a `cq*` length in the
    /// computed text.
    fn projects_again(&mut self) -> bool {
        self.sheets.iter_mut().any(|s| cq::cq_any(&mut s.applies) == 1)
            || cq::cq_units_in(&self.ut_text) == 1
    }

    /// D1702: the document as `render`'s own, for a gate: a staged pipeline
    /// that will not read the document after emission gives back the
    /// cascade's working arenas as `render` does (`bb limits memory-peak`
    /// weighs the difference). Not part of the supported API.
    #[doc(hidden)]
    pub fn own_as_render(&mut self) {
        self.render_owned = true;
    }

    /// D1888, D1889: how many cells the style arena, its index (and that
    /// index's chain heads) and the computed-text table hold now, the style
    /// rows and the nodes, and (D1912, D1913) the batched cascade's batches,
    /// its batch peak and the pseudo-elements' matches kept -- the Go host's
    /// `CascadeArenas` -- for
    /// `bb limits memory-arenas`. Not part of the supported API.
    #[doc(hidden)]
    pub fn cascade_arenas(&mut self) -> Vec<(&'static str, i64)> {
        let buckets = if computed::sv_ix_ranged(&mut self.style_index) == 1 {
            port::cells_at(&mut self.style_index, 3) as i64
        } else {
            0
        };
        vec![
            ("style", port::cells_len(&mut self.style) as i64),
            ("style-index", port::cells_len(&mut self.style_index) as i64),
            ("style-index-buckets", buckets),
            ("style-rows", computed::sv_count(&mut self.style) as i64),
            ("rows", port::cells_len(&mut self.ut_rows) as i64),
            ("nodes", dom::node_count(&mut self.nodes) as i64),
            // D1912, D1913: the batched cascade's batches, the most cells one
            // batch's working arenas held, and the pseudo-elements' matches kept.
            ("batches", cascadeloop::cw_batch_stat(&mut self.cwb[6], 5) as i64),
            ("batch-peak", cascadeloop::cw_batch_stat(&mut self.cwb[6], 6) as i64),
            ("pseudo-matches", port::cells_len(&mut self.cw[1]) as i64),
        ]
    }

    /// D1702: the cascade's working arenas given back once the box tree is
    /// built (kin's `cw-release-working`); see the Go host.
    fn release_cascade(&mut self) {
        let keep = if self.projects_again() { 1 } else { 0 };
        let [cel, cmt, _, _, _, _, _, cor, _, _, ckn] = &mut self.cw;
        cascadeloop::cw_release_working(cel, cmt, cor, ckn, keep);
    }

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

    /// Native storage and I/O bindings for kin's suspended resolve program.
    ///
    /// A refusal, a breach or a bug is the `Err`, never a panic (D1484).
    pub fn resolve(&mut self, e: &Engine) -> std::result::Result<i32, Error> {
        let _scope=e.scope();
        guarded(|| self.resolve_unguarded(e))
    }

    fn resolve_unguarded(&mut self, e: &Engine) -> i32 {
        let _stage_clock=StageClock::start();
        let _scope=e.scope();
        self.ensure_resources();
        let mut res=self.res.take().unwrap();
        let base=self.base_url().into_bytes();
        let mut st=port::Cells::new(); let mut cache=port::Cells::new();
        let mut rows=port::Cells::new(); let mut pending=port::Cells::new(); let mut pending_index=port::Cells::new();
        let mut svg_sources=port::Cells::new();
        let mut svg_memo=port::Cells::new(); // D1658: the SVG roots, built on the first inline copy
        let mut cached=Vec::new(); let mut names=Vec::new(); let mut url=Vec::new();
        let mut raw:Vec<Vec<u8>>=Vec::new(); let mut fetched=Vec::new(); let mut image=0usize;
        let mut fetched_face:Option<&'static [u8]>=None;
        resolveloop::rs_begin(&mut st); self.deferred=0; self.profiles=port::Cells::new();
        // D1506: EVERY ROUND APPENDS THE WHOLE FACE TABLE AGAIN (phase 10 walks
        // every face row from the first), so the table starts empty each round,
        // as the profiles do: a face found at once in a round that then deferred
        // something (wasm, a bundled face already supplied to the instance) was
        // otherwise appended twice, and the table -- `/Nome<i>`, `/F<i>` -- moved
        // with what the instance had rendered before.
        self.faces.clear(); self.derived.clear();
        loop {
            let cmd=resolveloop::rs_next(&mut st,self.sheets.len() as i32,&mut rows,&mut names,&mut pending,&mut url);
            if cmd==resolveloop::rs_done() { break; }
            let i=resolveloop::rs_at(&mut st) as usize;
            let mut result=0; let mut handle=0;
            let u=String::from_utf8_lossy(&url).to_string();
            if cmd==resolveloop::rs_sheet() {
                let sh=&mut self.sheets[i];
                resolveloop::rs_pseudos(&mut st,&mut sh.rules,&mut sh.sels);
                resolveloop::rs_sheet_input(&mut st,&mut cache,&mut cached,&base,sh.href.as_bytes(),sh.base.as_bytes(),sh.loaded as i32,sh.scanned as i32,sh.layer,&mut url);
                continue;
            } else if cmd==resolveloop::rs_fetch_face() && res.bundled(&u).map(|b| fetched_face=Some(b)).is_some() {
                // R1: the embedded bytes, checked once a process and shared.
                result=0; handle=raw.len() as i32; raw.push(Vec::new());
            } else if cmd==resolveloop::rs_fetch_sheet() || cmd==resolveloop::rs_fetch_image() || cmd==resolveloop::rs_fetch_object() || cmd==resolveloop::rs_fetch_face() || cmd==resolveloop::rs_fetch_profile() {
                fetched_face=None;
                let outcome=res.get(&u);
                let (kind,bytes)=match outcome { resources::Outcome::Found(b)=>(0,b),resources::Outcome::Deferred=>(6,Vec::new()),_=>(1,Vec::new()) };
                fetched=bytes; result=kind; resolveloop::rs_resource_budget(cmd,result,&fetched,&mut self.limit_counters.borrow_mut()); handle=raw.len() as i32; raw.push(fetched.clone());
            } else if cmd==resolveloop::rs_build_sheet() {
                let mut sh=std::mem::replace(&mut self.sheets[i],placeholder()); sh.src=fetched.clone(); sh.url=u; sh.loaded=true;
                self.sheets[i]=build_sheet(self,sh);
                resolveloop::rs_cache_sheet(&mut st,&mut cache,&mut cached,&url);
            } else if cmd==resolveloop::rs_clone_sheet() {
                let mut sh=clone_sheet(&self.sheets[resolveloop::rs_result(&mut st) as usize]); sh.chain=self.sheets[i].chain.clone(); sh.scanned=false; sh.url=u; self.sheets[i]=sh;
            } else if cmd==resolveloop::rs_mark_sheet() {
                self.sheets[i].loaded=true; self.sheets[i].scanned=true;
            } else if cmd==resolveloop::rs_imports() {
                self.sheets[i].scanned=true;
                let origin=self.sheets[i].origin; let o=self.ord_for(origin); let sh=&mut self.sheets[i];
                let mut ir=port::Cells::new(); let mut it=Vec::new();
                let chain:Vec<&[u8]>=sh.chain.iter().map(|s|s.as_bytes()).collect();

                let n=resolveplan::rp_imports(&sh.src,&mut sh.toks,&mut sh.rules,sh.url.as_bytes(),&base,&chain,sh.layer,&mut self.lys[o].1,&mut self.ly_text[o].1,&mut ir,&mut it);
                let mut made=Vec::new();
                for j in 0..n {
                    let b=j*resolveplan::rp_import_stride(); let mut c=placeholder(); c.origin=sh.origin; c.ctx=sh.ctx; c.tree=sh.tree;
                    c.href=rs_field(&it,&ir,b); c.base=rs_field(&it,&ir,b+2); c.layer=port::cells_at(&ir,b+4); c.media=rs_field(&it,&ir,b+5);
                    c.chain=sh.chain.clone(); if port::cells_at(&ir,b+9)==1 { c.chain.push(rs_field(&it,&ir,b+7)); } made.push(c);
                }
                self.sheets.splice(i..i,made); resolveloop::rs_imported(&mut st,&mut cache,n); continue;
            } else if cmd==resolveloop::rs_cascade() {
                e.cascade(self);
            } else if cmd==resolveloop::rs_plan_images() {
                let mut els=self.rs_elements();
                resolveloop::rs_image_plan(&mut self.nodes,&mut self.attrs,&mut self.text,&mut els,self.cfg.viewport_width,self.cfg.viewport_height,self.cfg.device_pixel_ratio,self.cfg.root_font_size,&base,&mut rows,&mut names);
            } else if cmd==resolveloop::rs_lookup_image() {
                let hit=self.img_by_url.get(&u).copied(); result=hit.is_some() as i32; image=hit.unwrap_or(0);
            } else if cmd==resolveloop::rs_lookup_css() {
                let b=i as i32*resolveloop::rs_want_stride();
                let k=(port::cells_at(&rows,b),port::cells_at(&rows,b+1),port::cells_at(&rows,b+2),port::cells_at(&rows,b+3));
                result=(self.css_images.get(&k)==Some(&image)) as i32;
                handle=self.css_density.get(&k).copied().unwrap_or(-1);
            } else if cmd==resolveloop::rs_batch_images() {
                let n=(port::cells_len(&pending)/resolveloop::rs_task_stride()) as usize;
                let svg_cache=&e.svg_cache;
                let decoded=port::task_run(n,|j| {let b=j as i32*resolveloop::rs_task_stride(); decode_image(svg_cache,&raw[port::cells_at(&pending,b+2) as usize],rs_field(&names,&pending,b).as_bytes(),resolveloop::rs_static_mode())});
                for j in 0..n {
                    let b=j as i32*resolveloop::rs_task_stride(); let ix=self.imgs.len();
                    self.imgs.push(decoded[j].clone()); self.img_by_url.insert(rs_field(&names,&pending,b),ix);
                }
            } else if cmd==resolveloop::rs_decode_image() {
                image=self.imgs.len(); self.imgs.push(decode_image(&e.svg_cache,&fetched,&url,resolveloop::rs_decode_mode(&mut rows,i as i32))); self.img_by_url.insert(u,image);
            } else if cmd==resolveloop::rs_discover_image() {
                let picture=&mut self.imgs[image]; result=resolveloop::rs_discover_asset(&mut picture.info,&picture.bytes,&url,&mut rows,&mut names,i as i32,&mut svg_sources);
            } else if cmd==resolveloop::rs_build_inline() {
                let mut info=port::Cells::new(); let mut kind=Vec::new(); let [_,_,_,cdx,cdb,_,_,_,_,_,_]=&mut self.cw;
                resolveloop::rs_inline_asset(&mut self.nodes,&mut self.attrs,&mut self.text,&mut rows,i as i32,&base,&mut self.style,&mut self.style_index,&mut self.cnames,&mut self.ctext,&mut self.cdt,cdx,cdb,&mut svg_memo,&mut info,&mut kind);
                image=self.imgs.len(); self.imgs.push(Image {width:port::cells_at(&info,0),height:port::cells_at(&info,1),kind:String::from_utf8_lossy(&kind).to_string(),info,bytes:Vec::new()}); self.img_by_url.insert(u,image);
            } else if cmd==resolveloop::rs_link_images() {
                for picture in &mut self.imgs {resolveloop::rs_link_asset(&mut picture.info,&mut svg_sources);}
            } else if cmd==resolveloop::rs_attach_image() {
                let b=i as i32*resolveloop::rs_want_stride(); self.images.insert(port::cells_at(&rows,b),image); self.img_density.insert(port::cells_at(&rows,b),port::cells_at(&rows,b+4));
            } else if cmd==resolveloop::rs_attach_css() || cmd==resolveloop::rs_attach_css_density() {
                let b=i as i32*resolveloop::rs_want_stride(); let k=(port::cells_at(&rows,b),port::cells_at(&rows,b+1),port::cells_at(&rows,b+2),port::cells_at(&rows,b+3));
                self.css_images.insert(k,image); if cmd==resolveloop::rs_attach_css_density() { self.css_density.insert(k,port::cells_at(&rows,b+4)); }
            } else if cmd==resolveloop::rs_plan_css() {
                let code=resolveloop::rs_code(&mut st); let mut els=self.rs_elements();
                if code!=0 && !self.pstyle.iter().any(|(c,_)|*c==code) { self.pseudo_cascade(code); }
                let mut empty=port::Cells::new();
                let arena=if code==0 { &mut empty } else { &mut self.pstyle.iter_mut().find(|(c,_)|*c==code).unwrap().1 };
                let bases:Vec<&[u8]>=self.sheets.iter().map(|s|s.url.as_bytes()).collect();
                let [_,_,_,cdx,cdb,_,_,_,cpg,_,_]=&mut self.cw;
                resolveloop::rs_css_plan(&mut st,&mut self.style,&mut self.style_index,&mut self.nodes,&mut els,&mut self.cnames,&mut self.ctext,&mut self.cdt,cdx,cdb,arena,&bases,&base,self.cfg.device_pixel_ratio,self.cfg.root_font_size,self.cfg.viewport_width,self.cfg.viewport_height,&mut rows,&mut names,cpg);
            } else if cmd==resolveloop::rs_plan_objects() {
                let mut els=self.rs_elements(); resolveloop::rs_object_plan(&mut self.nodes,&mut self.attrs,&mut self.text,&mut els,&base,&mut rows,&mut names);
            } else if cmd==resolveloop::rs_lookup_object() {
                result=self.objects.get(&port::cells_at(&rows,i as i32*resolveloop::rs_want_stride())).map(|v|*v as i32).unwrap_or(-1);
            } else if cmd==resolveloop::rs_store_object() {
                self.objects.insert(port::cells_at(&rows,i as i32*resolveloop::rs_want_stride()),resolveloop::rs_result(&mut st)==1);
            } else if cmd==resolveloop::rs_plan_fonts() {
                let sh=&mut self.sheets[i]; resolveloop::rs_font_plan(&mut st,sh.loaded as i32,&sh.src,&mut sh.toks,&mut sh.rules,&mut sh.decls,sh.url.as_bytes(),&base,&mut rows,&mut names);
            } else if cmd==resolveloop::rs_lookup_face() {
                result=self.face_by_url.get(&u).map(|f|(!f.kind.is_empty()) as i32).unwrap_or(-1);
            } else if cmd==resolveloop::rs_decode_face() {
                let bytes:std::borrow::Cow<'static,[u8]>=match fetched_face { Some(b)=>std::borrow::Cow::Borrowed(b), None=>std::borrow::Cow::Owned(std::mem::take(&mut fetched)) };
                let (program,kind,upem)=decode_face(bytes); result=if kind.is_empty() {0} else {1};
                self.face_by_url.insert(u,Face{family:String::new(),descr:String::new(),sfnt:program,kind,units_per_em:upem,url:String::new(),pending:false});
            } else if cmd==resolveloop::rs_append_face() {
                let b=i as i32*resolveloop::rs_face_stride(); let face=self.face_by_url.get(&u).unwrap();
                self.faces.push(Face{family:rs_field(&names,&rows,b+1),descr:rs_field(&names,&rows,b+3),sfnt:face.sfnt.clone(),kind:face.kind.clone(),units_per_em:face.units_per_em,url:String::new(),pending:false});
            } else if cmd==resolveloop::rs_plan_profiles() {
                let sh=&mut self.sheets[i]; resolveloop::rs_profile_plan(&mut st,&sh.src,&mut sh.toks,&mut sh.rules,&mut sh.decls,sh.url.as_bytes(),&base,&mut self.cdt,&mut self.nodes,&mut self.attrs,&mut self.text,&mut rows,&mut names);
            } else if cmd==resolveloop::rs_store_profile() {
                crate::nome::colorprofile::cp_add(&mut self.profiles,&mut rows,&mut names,i as i32,&fetched,0);
                self.ut_text.clear(); port::cells_drop(&mut self.ut_rows,0); port::cells_drop(&mut self.ut_seen,0);
                port::cells_drop(&mut self.ut_sizes,0); port::cells_drop(&mut self.ut_lens,0);
            } else if cmd==resolveloop::rs_pending_face() {
                let b=i as i32*resolveloop::rs_face_stride();
                self.faces.push(Face{family:rs_field(&names,&rows,b+1),descr:rs_field(&names,&rows,b+3),sfnt:std::borrow::Cow::Borrowed(&[]),kind:String::new(),units_per_em:0,url:u,pending:true});
            }
            resolveloop::rs_apply(&mut st,&mut rows,&mut names,&mut pending,&mut pending_index,result,handle); self.deferred=resolveloop::rs_deferred(&mut st);
        }
        self.deferred=resolveloop::rs_deferred(&mut st); self.disp=None; self.boxes=None; self.resolved=true;
        self.res_bytes=res.charged(); self.res=Some(res); resolveloop::rs_loaded(&mut st)
    }

    fn rs_elements(&mut self) -> port::Cells {
        let mut out=port::Cells::new(); for el in self.elements() { port::cells_push(&mut out,el); } out
    }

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
        res.budget_from(self.limit_counters.clone());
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

    /// How many `@font-face` rules the resolve phase filled.
    pub fn face_count(&mut self) -> usize { self.faces.len() }

    /// How many faces resolve left pending (R1, D1286) and nothing has filled.
    pub fn pending_faces(&self) -> usize { self.faces.iter().filter(|f| f.pending).count() }

    /// Every pending face fetched, in order, through the resolve stage's own
    /// registry and charge, and unwrapped as `rs-decode-face` does. Indices do
    /// not move. Unit lengths read faces, so they are measured again.
    fn fill_faces(&mut self) -> bool { self.fill_wanted(-1) }

    /// After a stage asked for pending faces (the want count moved past
    /// `before`): the faces it asked for are filled (B21), or every pending
    /// face when the wants name none still pending, as before B21. Whether
    /// anything was filled, so the stage must run again. WebAssembly fills
    /// every pending face, as before B21: its faces arrive deferred, a round
    /// of the SDK's at a time, and filling only the asked ones there changed
    /// the bundled-font suite's face table (two derived faces); see B21.
    fn refill_faces(&mut self, before: i64) -> bool {
        if cfg!(target_arch = "wasm32") { return self.fill_wanted(-1); }
        self.fill_wanted(before) || self.fill_wanted(-1)
    }

    /// The pending faces asked for after the want count was `since` (-1:
    /// every pending face). A face never asked for stays pending: no answer
    /// of the stage read it, so its answer is the one every face filled gives.
    fn fill_wanted(&mut self, since: i64) -> bool {
        let pending = self.pending_faces();
        if pending == 0 { return false; }
        self.ensure_resources();
        let mut res = self.res.take().unwrap();
        for (i, f) in self.faces.iter_mut().enumerate() {
            // A bundled face is filled asked or not (its bytes are linked in and
            // checked once a process); an optional pack's face only when asked.
            if !f.pending || (since >= 0 && !port::face_wanted_since(i, since)
                && crate::nome::bundledfonts::bf_id(f.url.as_bytes()) >= crate::nome::bundledfonts::bf_count()) { continue; }
            let bytes: std::borrow::Cow<'static, [u8]> = match res.bundled(&f.url) {
                Some(b) => std::borrow::Cow::Borrowed(b),
                None => match res.get(&f.url) {
                    resources::Outcome::Found(b) => std::borrow::Cow::Owned(b),
                    // Not yet (wasm's deferred package): it stays pending and the
                    // SDK supplies it before projecting again.
                    resources::Outcome::Deferred => continue,
                    _ => { f.pending = false; continue }
                },
            };
            f.pending = false;
            let (program, kind, upem) = decode_face(bytes);
            f.sfnt = program; f.kind = kind; f.units_per_em = upem;
        }
        self.res_bytes = res.charged(); self.res = Some(res);
        if port::cells_len(&self.ut_sizes) > 0 { self.ut_sizes = port::Cells::new(); self.ut_lens = port::Cells::new(); }
        // Whether anything was filled: nothing is, in wasm, until supplied.
        self.pending_faces() < pending
    }

    /// One of them, in the order the document declared them.
    pub fn face_at(&mut self, i: usize) -> (String, i32, String) {
        let _ = self.fill_faces();
        match self.faces.get(i) {
            Some(f) => (f.family.clone(), f.units_per_em, f.kind.clone()),
            None => (String::new(), 0, String::new()),
        }
    }

    /// The sfnt of the ith face, which is what stage 2 shapes with.
    pub fn face_bytes(&mut self, i: usize) -> Vec<u8> {
        let _ = self.fill_faces();
        match self.faces.get(i) {
            Some(f) => f.sfnt.to_vec(),
            None => Vec::new(),
        }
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
        let _scope=e.scope();
        let code = pseudo_code(pseudo);
        if code < 0 {
            return String::new();
        }
        if !self.pstyle.iter().any(|(c, _)| *c == code) {
            self.pseudo_cascade(code);
        }
        let row = self.prop_row(property);
        if row == i32::MIN {
            return String::new();
        }
        let i = self.pstyle.iter().position(|(c, _)| *c == code).unwrap();
        let mut out: Vec<u8> = Vec::new();
        let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut self.cw;
        substitute::su_pseudo_value(
            &mut self.style, &mut self.style_index, &mut self.nodes,
            &mut self.cnames, &mut self.ctext, &mut self.cdt, cw_dx,
            cw_db, &mut self.pstyle[i].1, code, el, row, &mut out);
        String::from_utf8_lossy(&out).into_owned()
    }

    /// A `ctx.expand`/`ctx.state` from `requester` naming `target`: every host
    /// whose shadow tree holds the target and not the requester was reached
    /// into (BG2a, D1642).
    #[doc(hidden)]
    pub fn note_reach(&mut self, requester: i32, target: i32) {
        lazy::lz_reach(&mut self.xr, &mut self.nodes, requester, target);
    }

    /// The lazy-expansion diagnostic (BG2a, D1642; SPEC 2.0.4): a line per
    /// shadow host this engine expanded, in the order it expanded them -- its
    /// tag name, its node number and `lazy`, or `eager` and the first reason
    /// it could not be laid out as it is reached (`replaces-children`,
    /// `queried`, `not-block-level`, `not-block-container`, `out-of-flow`,
    /// `parent-not-in-order`, `intrinsic-ancestor`, `undeclared-resources`).
    /// Empty when this engine expanded no host. Asked after `resolve`, since
    /// the rule reads the cascade. Every render is still eager (BG2b acts on
    /// it).
    pub fn lazy_eligibility(&mut self, e: &Engine) -> String {
        let _scope=e.scope();
        if port::cells_len(&mut self.xr) == 0 {
            return String::new();
        }
        let mut disp = self.display(e);
        self.used();
        let mut out = Vec::new();
        lazy::lz_report(&mut out, &mut self.xr, &mut self.nodes, &mut self.attrs,
            &mut self.text, &self.ut_text, &mut self.ut_rows, &mut disp);
        String::from_utf8_lossy(&out).into_owned()
    }

    /// `nome.display`'s arena: `lo_display` (HK.2), over the resolve phase's
    /// `res` table (SPEC §5.6) and the content pass's image nodes.
    #[doc(hidden)]
    pub fn display(&mut self, e: &Engine) -> port::Cells {
        self.display_fill(e);
        self.disp.clone().unwrap()
    }

    /// `display` made and kept, with no copy handed out (D1882).
    fn display_fill(&mut self, e: &Engine) {
        let _scope=e.scope();
        if self.disp.is_some() {
            return;
        }
        self.generated_fill(e);
        self.used();
        let mut res = port::Cells::new();
        for el in 0..dom::node_count(&mut self.nodes) {
            let mut v = if self.images.contains_key(&el) { 1 } else { 0 };
            if let Some(got) = self.objects.get(&el) {
                v += if *got { 2 } else { 4 };
            }
            port::cells_push(&mut res, v);
        }
        let mut disp = port::Cells::new();
        layoutfill::lo_display(&mut self.nodes, &mut self.attrs, &mut self.text,
            &self.ut_text, &mut self.ut_rows, &mut res, if self.resolved { 1 } else { 0 },
            self.root, &mut self.pimg, &mut port::Cells::new(), &mut port::Cells::new(),
            &mut disp);
        self.disp = Some(disp);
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
    #[doc(hidden)]
    pub fn box_tree(&mut self, e: &Engine) -> i32 {
        let _scope=e.scope();
        if let Some((_, _, root)) = &self.boxes {
            return *root;
        }
        // D1882: the display and `pgen` arenas are lent, not copied -- each
        // copy was the arena again while the boxes are built (`pgen` dense,
        // `pg-stride` cells a node) -- and `disp` is kept only where the lazy
        // render's cut reads it again.
        self.display_fill(e);
        self.generated_fill(e);
        let lazy = self.lazy_mark >= 0 && port::cells_len(&self.xr) > 0;
        if lazy {
            self.block_order();
        }
        let mut boxes = port::Cells::new();
        let mut kids = port::Cells::new();
        let doc_el = self.document_element();
        let root = if self.lazy_mark >= 0 && port::cells_len(&self.xr) > 0 {
            // THE LAZY RENDER'S PLACEHOLDERS (BG2b-3, D1678): every held
            // host's boxes built after every other box, by kin's host loop.
            self.used();
            lazy::lz_box_tree(&mut boxes, &mut kids, &mut self.nodes,
                              &mut self.slot_of, &mut self.text, self.disp.as_mut().unwrap(),
                              self.pgen.as_mut().unwrap(), doc_el, &mut self.xr, &mut self.attrs,
                              &self.ut_text, &mut self.ut_rows,
                              &mut self.box_marks)
        } else {
            boxtree::bt_build(&mut boxes, &mut kids,
                              &mut port::Cells::new(),
                              &mut port::Cells::new(),
                              &mut port::Cells::new(),
                              &mut self.nodes, &mut self.slot_of,
                              &mut self.text, self.disp.as_mut().unwrap(),
                              self.pgen.as_mut().unwrap(), doc_el)
        };
        // A multicol container's own text moves into an anonymous block (D1016).
        self.used();
        layoutfill::lo_wrap_multicol(&mut boxes, &mut kids, &self.ut_text, &mut self.ut_rows,
            &mut self.ut_sizes, &mut self.ut_lens, self.cfg.root_font_size,
            &mut port::Cells::new());
        // D1694: the fix-ups' boxes put back in their owners' blocks.
        let root = if self.lazy_mark >= 0 && port::cells_len(&self.box_marks) > 0 {
            lazyorder::lz_box_block_order(&mut boxes, &mut kids, &mut self.box_marks, root)
        } else { root };
        // D1702: `pgen` packed, one cell a node; see the Go host.
        if let Some(p) = self.pgen.as_mut() { boxtree::pg_pack(p); }
        // D1882: nothing after the box tree reads `disp` but the lazy cut;
        // `display` makes it again for a caller that asks.
        if !lazy { self.disp = None; }
        self.boxes = Some((boxes, kids, root));
        root
    }

    /// BG2b-4a (D1694): each held host's records one block after every
    /// outer one (`lazyorder::lz_block_order`): the node arena, the style
    /// arena and every table naming a node. The maps this host keeps by node
    /// are moved by kin's permutation; the computed-text table and the
    /// pseudo-elements' arenas are dropped and refilled in the new order.
    /// Answers whether anything moved.
    fn block_order(&mut self) -> bool {
        if self.block_ordered || port::cells_len(&self.host_sums) == 0 {
            return false;
        }
        self.block_ordered = true;
        self.used();
        let mark = self.lazy_mark;
        let mut newid = port::Cells::new();
        let mut pgen = self.pgen.take().unwrap_or_else(port::Cells::new);
        let mut disp = self.disp.take().unwrap_or_else(port::Cells::new);
        let next = {
            let [cel, _, _, _, _, _, cwm, _, _, _, _] = &mut self.cw;
            lazyorder::lz_block_order(&mut self.nodes, &mut self.xr, &mut self.lazy_marks,
                &mut self.block_marks, &mut self.slot_of, &mut self.style,
                &mut self.style_index, cel, cwm, &mut pgen, &mut self.pimg, &mut self.gcx,
                &mut disp, &mut self.attrs, &mut self.text, &self.ut_text, &mut self.ut_rows,
                &mut self.host_sums, &mut self.cq, mark, &mut newid)
        };
        self.pgen = Some(pgen);
        self.disp = Some(disp);
        if next < 0 {
            return false;
        }
        self.lazy_mark = next;
        let n = port::cells_len(&newid);
        let moved = |el: i32| -> Option<i32> {
            if el < mark || el >= n { return None; }
            let to = port::cells_at(&newid, el);
            if to != el { Some(to) } else { None }
        };
        fn remap<K: std::hash::Hash + Eq + Copy, V>(m: &mut HashMap<K, V>, key: impl Fn(K) -> Option<K>) {
            let moving: Vec<K> = m.keys().copied().filter(|k| key(*k).is_some()).collect();
            let mut back = Vec::new();
            for k in moving {
                if let Some(v) = m.remove(&k) { back.push((key(k).unwrap(), v)); }
            }
            for (k, v) in back { m.insert(k, v); }
        }
        remap(&mut self.images, |el| moved(el));
        remap(&mut self.img_density, |el| moved(el));
        remap(&mut self.objects, |el| moved(el));
        remap(&mut self.css_images, |k: (i32, i32, i32, i32)| moved(k.0).map(|to| (to, k.1, k.2, k.3)));
        remap(&mut self.css_density, |k: (i32, i32, i32, i32)| moved(k.0).map(|to| (to, k.1, k.2, k.3)));
        self.ut_text.clear();
        port::cells_drop(&mut self.ut_rows, 0);
        port::cells_drop(&mut self.ut_seen, 0);
        port::cells_drop(&mut self.ut_sizes, 0);
        port::cells_drop(&mut self.ut_lens, 0);
        self.ut_share = Default::default();
        self.pstyle.clear();
        true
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
    /// Layout facts from kin.
    #[doc(hidden)]
    pub fn layout_facts(&mut self, e: &Engine, facts: &mut port::Cells,
                        model: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let mut imgs = self.image_table();
        let mut wmd = self.wm_table();
        let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
        let n = layoutfill::lo_layout_facts(&mut boxes, &mut kids, &mut self.nodes, &mut self.text, &self.ut_text,
            &mut self.ut_rows, &mut self.ut_sizes, &mut self.ut_lens, &mut imgs, &mut wmd,
            &mut self.grid_names, &mut self.grid_text, &mut port::Cells::new(), root,
            self.cfg.root_font_size, facts, model);
        self.boxes = Some((boxes, kids, root));
        n
    }

    #[doc(hidden)]
    pub fn text_pass(&mut self, e: &Engine, facts: &mut port::Cells,
                     model: &mut port::Cells, lines: &mut port::Cells,
                     heights: &mut port::Cells, texts: &mut port::Cells,
                     runs: &mut port::Cells, uni: &mut port::Cells,
                     atomics: &mut port::Cells, intr: &mut port::Cells,
                     inline: i32, dir: i32) -> i32 {
        let _scope=e.scope();
        // R1: a pass that asked for a pending face runs again once filled.
        // Its outputs are the caller's arenas, so they are emptied first.
        if self.pending_faces()==0 { return self.text_pass_once(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir); }
        let marks=[port::cells_len(facts),port::cells_len(model),port::cells_len(lines),port::cells_len(heights),port::cells_len(texts),port::cells_len(runs),port::cells_len(uni),port::cells_len(atomics),port::cells_len(intr)];
        loop {
            let before=port::face_wants();
            let n=self.text_pass_once(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir);
            if port::face_wants()==before || !self.refill_faces(before) { return n; }
            let mut outs=[&mut *facts,&mut *model,&mut *lines,&mut *heights,&mut *texts,&mut *runs,&mut *uni,&mut *atomics,&mut *intr];
            for k in 0..outs.len() { port::cells_drop(&mut *outs[k],marks[k]); }
        }
    }

    #[allow(clippy::too_many_arguments)]
    fn text_pass_once(&mut self, e: &Engine, facts: &mut port::Cells,
                     model: &mut port::Cells, lines: &mut port::Cells,
                     heights: &mut port::Cells, texts: &mut port::Cells,
                     runs: &mut port::Cells, uni: &mut port::Cells,
                     atomics: &mut port::Cells, intr: &mut port::Cells,
                     inline: i32, dir: i32) -> i32 {
        self.box_tree(e);
        let mut bands = port::Cells::new();
        let mut wmd = self.wm_table();
        let mut imgs = self.image_table();
        self.used();
        self.derive_faces();
        let (fdesc, mut fspan) = self.face_table();
        let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
        let fb: Vec<&[u8]> = self.faces.iter().chain(self.derived.iter()).map(|f| &f.sfnt[..]).collect();
        let measured = textpass::tp_text_pass(&mut boxes, &mut kids, &mut self.nodes,
            &mut self.attrs, &mut self.text, &self.ut_text, &mut self.ut_rows,
            &mut self.ut_sizes, &mut self.ut_lens, &mut wmd, &mut imgs, &fb, &fdesc,
            &mut fspan, facts, model, lines, heights, texts, runs, uni, atomics, intr,
            &mut bands, &mut self.auto_block, &mut self.link_rows, root, inline, dir,
            self.cfg.root_font_size);
        self.boxes = Some((boxes, kids, root));
        measured
    }

    /// A pseudo-element's style arena, from the element cascade's matches
    /// (`cw-pseudo`), kept by its code -- the Go half's `pseudoStyle`.
    fn pseudo_cascade(&mut self, code: i32) {
        let mut arena = port::Cells::new();
        if port::cells_len(&self.cw[0]) > 0 {
            if cascadeloop::cw_pseudo_dropped(&mut self.cwb[6], code) == 1 {
                arena = self.pseudo_rematch(code);
            } else {
                let [cel, cmt, cdr, cdx, cdb, cpp, cwm, cor, _, _, _] = &mut self.cw;
                cascadeloop::cw_pseudo(cel, cmt, cdr, cdx, cdb, cpp, cor, cwm,
                                       &mut arena, code);
            }
        }
        self.pstyle.retain(|(c, _)| *c != code);
        self.pstyle.push((code, arena));
    }

    /// A footnote pseudo-element's whole arena on a document whose batched
    /// cascade kept its matches only where a footnote can be (D1913); see
    /// the Go host's `pseudoRematch`.
    fn pseudo_rematch(&mut self, code: i32) -> port::Cells {
        let mut out = port::Cells::new();
        let [cel, _, cdr, cdx, cdb, cpp, cwm, _, _, _, _] = &mut self.cw;
        let [_, cbm, cbo, _, _, _, cbs, creg] = &mut self.cwb;
        let n = cascadeloop::cw_el_count(cel);
        let mut lo = 0;
        while lo < n {
            let hi = cascadeloop::cw_batch_end(cel, &mut self.nodes, cbs, lo);
            for w in 0..self.sheets.len() {
                let Sheet { src, rules, decls, sels, toks, applies, origin, tree, .. } = &mut self.sheets[w];
                cascadeloop::cw_sheet_range(cel, cbm, cdr, cbs, rules, decls, sels, src, toks,
                    applies, &mut self.nodes, &mut self.attrs, &mut self.text, &mut self.slot_of,
                    creg, &mut self.cq, *tree, *origin, w as i32, lo, hi);
            }
            lo = cascadeloop::cw_pseudo_batch(cel, cbm, cbo, cdr, cdx, cdb, cpp, cwm, &mut out,
                                              code, lo, hi);
        }
        out
    }

    /// `nome.layoutfill`'s `wmd` arena (SPEC §5.6): each node's writing mode
    /// and direction as the cascade folded with them (D561).
    fn wm_table(&mut self) -> port::Cells {
        cascadeloop::cw_wm_grow(&mut self.cw[6], &mut self.nodes);
        self.cw[6].clone()
    }

    /// `nome.paintfill`'s `imgs` arena (SPEC §5.6): each node's `image_of`,
    /// -1 and -1 for none.
    /// D1494's rule for the staged API: `resolve` is what prepares a document's
    /// pictures, so a document never resolved emits none of its img, inline svg or
    /// object pictures (under PDF/UA, a Figure refusal that says the svg has no
    /// alternative when it has one). `Engine::render` always resolves; a caller
    /// that skipped `resolve` is told, by name. A document with no such element
    /// emits unresolved as before.
    fn require_resolved(&mut self) {
        if self.resolved { return; }
        // D1565: kin's count (`rs-picture-elements`), an embed, a video poster
        // and an image input among them.
        let n=resolveloop::rs_picture_elements(&mut self.nodes,&mut self.attrs,&mut self.text);
        if n>0 { panic!("resolve-required: this document was never resolved, so its {} picture elements (img, svg, and an object, embed, video poster or image input naming one) are not prepared and the PDF would leave them out: call Resolve on the document before Project and Emit",n); }
    }

    fn emission_pictures(&mut self,e:&Engine,geo:&mut port::Cells) -> (Vec<(Vec<u8>,Vec<u8>,Vec<u8>)>,i32) {
        self.box_tree(e);
        let mut imgs = self.image_table();
        let (mut bgx, _, mut bgn) = self.layer_tables();
        let baseurl = self.base_url();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let mut keys = port::Cells::new();
        let bg_base = emitfile::ef_picture_keys(&mut boxes, &mut self.nodes, &self.ut_text,
            &mut self.ut_rows, &mut imgs, self.pgen.get_or_insert_with(port::Cells::new), &mut bgx, &mut bgn, geo, &mut keys);
        let mut pictures: Vec<(Vec<u8>, Vec<u8>, Vec<u8>)> = Vec::new();
        for i in (0..port::cells_len(&keys)).step_by(3) {
            let el = port::cells_at(&keys, i);
            let prop = port::cells_at(&keys, i + 1);
            let n = port::cells_at(&keys, i + 2);
            let ix = if prop < 0 { self.images.get(&el) } else { self.css_images.get(&(el, prop, n, 0)) };
            let mut vector=Vec::new();
            if let Some(&j)=ix { resolveplan::rp_vector(&mut self.imgs[j].info,&mut vector); }
            pictures.push(ix.map(|&j| (self.imgs[j].kind.as_bytes().to_vec(),self.imgs[j].bytes.clone(),vector)).unwrap_or_default());
        }
        self.boxes=Some((boxes,kids,root));
        (pictures,bg_base)
    }

    fn image_table(&mut self) -> port::Cells {
        let mut imgs=port::Cells::new();
        // B23: the table as last filled (`su_fill` is not free to rerun);
        // filled here only when it never was.
        if port::cells_len(&self.ut_rows) == 0 { self.used(); }
        let count=dom::node_count(&mut self.nodes); resolveplan::rp_natural_begin(&mut imgs,count);
        for (&el,&ix) in &self.images {
            let im=&mut self.imgs[ix];
            resolveplan::rp_natural(&mut im.info,im.kind.as_bytes(),*self.img_density.get(&el).unwrap_or(&0),el,&self.ut_text,&mut self.ut_rows,&mut imgs);
        }
        // D1671: the vector rows in element order, for `pf-natural` to halve.
        resolveplan::rp_natural_end(&mut imgs);
        imgs
    }

    /// `nome.paintfill`'s `bgx`, `bgl` and `bgn` arenas (SPEC §5.6), which
    /// `pf_layer_tables` builds from the table and `css_image_table`.
    fn layer_tables(&mut self) -> (port::Cells, port::Cells, port::Cells) {
        self.used();
        let mut cimg = self.css_image_table();
        let (mut bgx, mut bgl, mut bgn) = (port::Cells::new(), port::Cells::new(), port::Cells::new());
        paintfill::pf_layer_tables(&mut self.nodes, &self.ut_text, &mut self.ut_rows,
            &mut cimg, &mut bgx, &mut bgl, &mut bgn);
        (bgx, bgl, bgn)
    }

    /// `nome.paintfill`'s `cimg` arena (SPEC §5.6): every picture the resolve
    /// phase fetched for a computed value, by its key, with its natural size
    /// after its density (-1 and -1 for bytes no codec reads). In map order:
    /// kin's lookups do not depend on it.
    /// `pj_float_shapes`' `skeys` and `spics` (D1413): each element's
    /// fetched `shape-outside` picture as emission binds pictures -- its
    /// kind, bytes and vector source -- in element order. Kin decodes it.
    fn shape_pictures(&mut self) -> (port::Cells, Vec<Vec<u8>>) {
        let prop = projloop::pj_shape_prop();
        let mut found: Vec<(i32, usize)> = self.css_images.iter()
            .filter(|(&(_, p, n, code), _)| p == prop && n == 0 && code == 0)
            .map(|(&(el, _, _, _), &i)| (el, i)).collect();
        found.sort();
        let mut keys = port::Cells::new();
        let mut pics = Vec::new();
        for (el, i) in found {
            let mut vector = Vec::new();
            resolveplan::rp_vector(&mut self.imgs[i].info, &mut vector);
            port::cells_push(&mut keys, el);
            pics.push(self.imgs[i].kind.as_bytes().to_vec());
            pics.push(self.imgs[i].bytes.clone());
            pics.push(vector);
        }
        (keys, pics)
    }

    fn css_image_table(&mut self) -> port::Cells {
        if port::cells_len(&self.ut_rows) == 0 { self.used(); }
        let mut out=port::Cells::new();
        for (&(el,prop,n,code),&i) in &self.css_images {
            let im=&self.imgs[i]; let mut info=im.info.clone();
            let density=self.css_density.get(&(el,prop,n,code)).copied().unwrap_or(0);
            resolveplan::rp_css_natural(&mut info,im.kind.as_bytes(),el,prop,n,code,density,&self.ut_text,&mut self.ut_rows,&mut out);
        }
        out
    }

    /// `nome.paint`'s box arena: `pf_paint_boxes` (HK.2).
    #[doc(hidden)]
    pub fn paint_boxes(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let mut imgs = self.image_table();
        let (mut boxes, mut kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_paint_boxes(&mut boxes, &mut kids, &mut self.nodes,
            &self.ut_text, &mut self.ut_rows, &mut self.ut_lens, &mut imgs, out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// `nome.dlbuild`'s colour arena: `pf_backgrounds` (HK.2).
    #[doc(hidden)]
    pub fn backgrounds(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_backgrounds(&mut boxes, &mut self.nodes, &self.ut_text,
            &mut self.ut_rows, &mut self.ut_lens, &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(), out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// `nome.dlbuild`'s image arena: `pf_images` (HK.2).
    #[doc(hidden)]
    pub fn images(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let mut imgs = self.image_table();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_images(&mut boxes, &mut self.nodes, &self.ut_text,
            &mut self.ut_rows, &mut self.ut_sizes, &mut self.ut_lens, &mut imgs, &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), self.cfg.root_font_size,
            cssvalues::vp_width(&mut self.vp, self.cfg.viewport_width), cssvalues::vp_height(&mut self.vp, self.cfg.viewport_height), out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// An element's image as a PNG's bytes, or `None` for one that is not a PNG.
    fn png_of(&self, el: i32) -> Option<Vec<u8>> {
        match self.images.get(&el).map(|&i| &self.imgs[i]) {
            Some(im) if im.kind == "png" => Some(im.bytes.clone()),
            _ => None,
        }
    }

    /// `nome.dlbuild`'s background-image arena: `pf_lattices` (HK.2).
    #[doc(hidden)]
    pub fn lattices(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let (mut bgx, mut bgl, _) = self.layer_tables();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_lattices(&mut boxes, &self.ut_text, &mut self.ut_rows,
            &mut self.ut_sizes, &mut self.ut_lens, &mut bgx, &mut bgl, &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), self.cfg.root_font_size, cssvalues::vp_width(&mut self.vp, self.cfg.viewport_width),
            cssvalues::vp_height(&mut self.vp, self.cfg.viewport_height), out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// `nome.dlbuild`'s border arena: `pf_borders` (HK.2).
    #[doc(hidden)]
    pub fn borders(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_borders(&mut boxes, &mut self.nodes, &self.ut_text,
            &mut self.ut_rows, &mut self.ut_lens, &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// `nome.dlbuild`'s radii arena: `pf_radii` (HK.2).
    #[doc(hidden)]
    pub fn radii(&mut self, e: &Engine, out: &mut port::Cells) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        self.used();
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = paintfill::pf_radii(&mut boxes, &mut self.nodes, &self.ut_text,
            &mut self.ut_rows, &mut self.ut_sizes, &mut self.ut_lens, &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), &mut port::Cells::new(),
            &mut port::Cells::new(), &mut port::Cells::new(), self.cfg.root_font_size,
            cssvalues::vp_width(&mut self.vp, self.cfg.viewport_width), cssvalues::vp_height(&mut self.vp, self.cfg.viewport_height), out);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// How many boxes the tree has.
    #[doc(hidden)]
    pub fn box_count(&mut self, e: &Engine) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let n = boxtree::bx_count(&mut boxes);
        self.boxes = Some((boxes, kids, root));
        n
    }

    /// One field of one box -- `boxtree::bf_*` names them. A box's children are a
    /// CONTIGUOUS RUN in the kid arena, which `bf_first` and `bf_count` address.
    #[doc(hidden)]
    pub fn box_at(&mut self, e: &Engine, box_: i32, field: i32) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        let (mut boxes, kids, root) = self.boxes.take().unwrap();
        let v = boxtree::bx_at(&mut boxes, box_, field);
        self.boxes = Some((boxes, kids, root));
        v
    }

    /// The `i`th child of a box, by its position in that run.
    #[doc(hidden)]
    pub fn box_kid(&mut self, e: &Engine, box_: i32, i: i32) -> i32 {
        let _scope=e.scope();
        self.box_tree(e);
        let (boxes, kids, _) = self.boxes.as_mut().unwrap();
        boxtree::bx_kid(boxes, kids, box_, i)
    }

    #[doc(hidden)]
    pub fn generated(&mut self, e: &Engine) -> port::Cells {
        self.generated_fill(e);
        self.pgen.clone().unwrap()
    }

    /// `generated` made and kept, with no copy handed out (D1882).
    fn generated_fill(&mut self, _e: &Engine) {
        if self.pgen.is_some() {
            return;
        }
        self.used();
        let mut cimg = self.css_image_table();
        let mut pgen = port::Cells::new();
        let mut pimg = port::Cells::new();
        {
            // THE LAZY RENDER'S HOST BLOCKS (BG2c, D1683): with the node mark,
            // every candidate host's generated content after the outer
            // elements', block by block; the eager form passes the node count.
            let mark = if self.lazy_mark >= 0 { self.lazy_mark } else { dom::node_count(&mut self.nodes) };
            let [cel, cmt, cdr, cdx, cdb, cpp, cwm, cor, cpg, _, _] = &mut self.cw;
            self.block_ordered = false;
            generated::gn_generate_at(&mut self.style, &mut self.style_index,
                &mut self.nodes, &mut self.cnames, &mut self.ctext, &mut self.cdt,
                cdx, cdb, cel, cmt, cdr, cpp, cor, cwm, &self.ut_text, &mut self.ut_rows,
                &mut self.attrs, &mut cimg, &mut self.text, &mut pgen, &mut pimg,
                &mut self.gcx, cpg, mark, 0, &mut self.host_sums);
        }
        let mut keys = port::Cells::new();
        for i in 0..generated::gn_image_keys(&mut self.nodes, &mut self.text, &mut pimg, &mut keys) {
            let a = i*generated::gn_image_key_stride();
            let k = (port::cells_at(&keys,a+1),port::cells_at(&keys,a+2),port::cells_at(&keys,a+3),port::cells_at(&keys,a+4));
            self.images.insert(port::cells_at(&keys,a),self.css_images[&k]);
            self.img_density.insert(port::cells_at(&keys,a),self.css_density.get(&k).copied().unwrap_or(0));
        }
        self.pimg = pimg;
        self.pgen = Some(pgen);
    }

    /// D1299: the derived faces the text asks for and the face table lacks,
    /// planned by kin (`tf_derive_plan`) and made by kin (`vi_derive`); the
    /// host appends. A plan that needs a pending face fills them first.
    fn derive_faces(&mut self) {
        for _round in 0..2 {
            let (fdesc, mut fspan) = self.face_table();
            let mut wants = port::Cells::new();
            let n = {
                let fb: Vec<&[u8]> = self.faces.iter().chain(self.derived.iter()).map(|f| &f.sfnt[..]).collect();
                textfaces::tf_derive_plan(&mut self.nodes, &mut self.attrs, &mut self.text, &self.ut_text,
                    &mut self.ut_rows, &mut self.ut_sizes, self.cfg.root_font_size, &fb, &fdesc,
                    &mut fspan, &mut wants)
            };
            if n < 0 { self.fill_faces(); continue; }
            let mut at = 0;
            let mut made = Vec::new();
            while at < port::cells_len(&wants) {
                let base = port::cells_at(&wants, at);
                let k = port::cells_at(&wants, at + 1);
                let mut key = port::Cells::new();
                for i in 0..k { port::cells_push(&mut key, port::cells_at(&wants, at + 2 + i)); }
                at += 2 + k;
                let b = &self.faces[base as usize];
                let mut out: Vec<u8> = Vec::new();
                if faceinstance::vi_derive(&b.sfnt[..], base, &mut key, &mut out) == 1 {
                    // The prefix kin wrote, then the base's own bytes.
                    out.extend_from_slice(&b.sfnt[..]);
                    made.push(Face{family: b.family.clone(), descr: b.descr.clone(),
                        sfnt: std::borrow::Cow::Owned(out), kind: b.kind.clone(),
                        units_per_em: b.units_per_em, url: String::new(), pending: false});
                }
            }
            self.derived.extend(made);
            return;
        }
    }

    /// SPEC §5.6's face table (D1054): every face's descriptor text
    /// concatenated, and a start and a length a face into it; the sfnts
    /// are `self.faces`' own, borrowed where a call wants them.
    /// The inline SVGs' assets an HTML element's url() filter may draw a
    /// fetched feImage raster from (D1432), only when some feImage names one;
    /// in element order.
    fn filter_assets(&mut self) -> Vec<Vec<u8>> {
        let mut assets = Vec::new();
        if htmlfilter::hl_wants_assets(&mut self.nodes, &mut self.attrs, &mut self.text) == 0 {
            return assets;
        }
        let mut els: Vec<(i32, usize)> = self.images.iter().map(|(&el, &j)| (el, j)).collect();
        els.sort();
        for (_, j) in els {
            if self.imgs[j].kind != "svg" { continue; }
            let mut v = Vec::new();
            resolveplan::rp_vector(&mut self.imgs[j].info, &mut v);
            if !v.is_empty() { assets.push(v); }
        }
        assets
    }

    fn face_table(&mut self) -> (Vec<u8>, port::Cells) {
        let mut fdesc = Vec::new();
        let mut fspan = port::Cells::new();
        for f in self.faces.iter().chain(self.derived.iter()) {
            port::cells_push(&mut fspan, fdesc.len() as i32);
            port::cells_push(&mut fspan, f.descr.len() as i32);
            fdesc.extend_from_slice(f.descr.as_bytes());
        }
        (fdesc, fspan)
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
        let _scope=e.scope();
        let code = pseudo_code(pseudo);
        if code < 0 {
            return String::new();
        }
        if !self.pstyle.iter().any(|(c, _)| *c == code) {
            self.pseudo_cascade(code);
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
        let mut out: Vec<u8> = Vec::new();
        let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut self.cw;
        substitute::su_decl_text(&mut self.cdt, cw_dx,
                                 cw_db, which, decl, &mut out);
        String::from_utf8_lossy(&out).into_owned()
    }

    pub fn value(&mut self, el: i32, property: &str) -> String {
        let row = self.prop_row(property);
        if row == i32::MIN {
            return String::new();
        }
        self.value_row(el, row)
    }

    /// `value` for a property already looked up: `su-text` (D1106).
    fn value_row(&mut self, el: i32, row: i32) -> String {
        let mut out: Vec<u8> = Vec::new();
        let marked = {
            let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut self.cw;
            substitute::su_value_marked(&mut self.style, &mut self.style_index,
                                        &mut self.nodes, &mut self.cnames, &mut self.ctext,
                                        &mut self.cdt, cw_dx, cw_db,
                                        el, row, &mut out)
        };
        if marked == 0 {
            return String::from_utf8_lossy(&out).into_owned();
        }
        // D1451: a registered length made absolute at its writer, against
        // the used lengths; the text before the suffix should that fail.
        let plain = out.iter().position(|&b| b == 255).unwrap_or(out.len());
        self.used();
        let mut res: Vec<u8> = Vec::new();
        let ok = {
            let (fdesc, mut fspan) = self.face_table();
            let faces: Vec<&[u8]> = self.faces.iter().chain(self.derived.iter()).map(|f| &f.sfnt[..]).collect();
            unitfaces::uf_value_text(&faces, &fdesc, &mut fspan, &self.ut_text,
                                     &mut self.ut_rows, &mut self.nodes,
                                     &mut self.ut_sizes, &mut self.ut_lens, &mut self.vp,
                                     self.cfg.root_font_size, self.cfg.viewport_width,
                                     self.cfg.viewport_height, el, &out, &mut res)
        };
        if ok == 1 {
            return String::from_utf8_lossy(&res).into_owned();
        }
        String::from_utf8_lossy(&out[..plain]).into_owned()
    }

    /// The computed-text table `nome.usedtext` reads (D1034), filled by
    /// `su-fill` (D1106) and extended to every node made since it was last
    /// asked; see the Go host's `used`.
    fn used(&mut self) {
        let [byel, share, classes, buckets, key] = &mut self.ut_share;
        let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut self.cw;
        substitute::su_fill(&mut self.style, &mut self.style_index,
                            &mut self.nodes, &mut self.cnames, &mut self.ctext,
                            &mut self.cdt, cw_dx, cw_db,
                            &mut self.ut_text, &mut self.ut_rows,
                            &mut self.ut_seen, byel, share, classes, buckets,
                            &mut self.profiles, key);
        if unitfaces::uf_settle_wanted(&self.ut_text, &mut self.ut_rows, &mut self.ut_sizes, &mut self.nodes, &mut self.vp) == 1 {
            // R1: lengths measured against a pending face are measured again.
            loop {
                let before = port::face_wants();
                self.uf_fill();
                if port::face_wants() == before || !self.refill_faces(before) { break; }
            }
        }
    }

    fn uf_fill(&mut self) {
        {
            let (fdesc, mut fspan) = self.face_table();
            let faces: Vec<&[u8]> = self.faces.iter().chain(self.derived.iter()).map(|f| &f.sfnt[..]).collect();
            unitfaces::uf_viewport_settle(&faces, &fdesc, &mut fspan, &mut self.ut_text,
                             &mut self.ut_rows, &mut self.nodes,
                             &mut self.ut_sizes, &mut self.ut_lens,
                             &mut self.ut_share[1], self.cfg.root_font_size,
                             self.cfg.viewport_width, self.cfg.viewport_height, &mut self.vp);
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
    #[doc(hidden)]
    pub fn marshal(&mut self) -> String {
        // A bundle is self-contained (SPEC 9.1): pending faces travel filled.
        let _ = self.fill_faces();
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
            let mut fb = cells_of(&self.faces[i].sfnt[..]);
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
fn image_head(im:&Image) -> port::Cells {
    let mut c=port::Cells::new(); let mut info=im.info.clone();
    resolveplan::rp_image_head(&mut info,im.kind.as_bytes(),&mut c); c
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
fn image_from_head(c:&mut port::Cells) -> Option<Image> {
    let mut info=port::Cells::new(); let mut kind=Vec::new();
    if resolveplan::rp_image_unhead(c,&mut info,&mut kind)==0 {return None;}
    Some(Image {width:port::cells_at(&info,0),height:port::cells_at(&info,1),info,kind:String::from_utf8_lossy(&kind).to_string(),bytes:Vec::new()})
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
        sfnt: std::borrow::Cow::Owned(Vec::new()),
        units_per_em: port::cells_at(c, at),
        descr: out[0].clone(),
        url: String::new(),
        pending: false,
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
#[doc(hidden)]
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
    // AND EVERY DECLARATION'S TEXT, which `nome.substitute` reads for a
    // computed value: a bundle is not cascaded again (D1106).
    let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut d.cw;
    cascadeloop::cw_texts_begin(&mut d.cdt, cw_dx, cw_db);
    for i in 0..d.sheets.len() {
        let Sheet { src, decls, toks, .. } = &mut d.sheets[i];
        let [_, _, _, cw_dx, cw_db, _, _, _, _, _, _] = &mut d.cw;
        cascadeloop::cw_sheet_texts(&mut d.cdt, cw_dx, cw_db,
                                    decls, src, toks);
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
            f.sfnt.to_mut().push(port::cells_at(&mut fb, i) as u8);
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

/// BG2b-4b EW4 (D1890): THE WINDOW DOCUMENT BUILDER's host half -- the Go
/// host's `eagerwin.go` has the account. Kin's `nome.ewslice` picks the kept
/// nodes and copies the node records, the per-node tables and the style rows
/// by class; here is the Document value. Rust owns its arenas, so the arenas a
/// window SHARES with the resident document (attributes, text, sheets,
/// declaration texts, `@page` rules, faces, images) are moved into the window
/// and moved back by `ew_restore`: no copy, as Go shares the pointers. No
/// render calls these; `bb eagerwin --slice`'s Rust arm does. Not part of the
/// supported API.
impl Engine {
    /// The document as `render` holds it where the projection would build the
    /// box tree: expanded and resolved as the render does, `@media` marked,
    /// the page medium and the viewport guess made, generated content and the
    /// display arena filled.
    #[doc(hidden)]
    pub fn ew_prepare(&self, source: &str, m: Medium) -> std::result::Result<Document, Error> {
        guarded(|| self.ew_prepare_unguarded(source, m))
    }

    fn ew_prepare_unguarded(&self, source: &str, m: Medium) -> Document {
        let _scope = self.scope();
        let mut d = self.expand_with(source, true, GenMemo::default());
        d.render_owned = true;
        d.resolve_unguarded(self);
        if d.pending_faces() == 0 {
            self.ew_prefix(&mut d, m);
        } else {
            loop {
                let before = port::face_wants();
                self.ew_prefix(&mut d, m);
                if port::face_wants() == before || !d.refill_faces(before) { break; }
            }
        }
        d
    }

    fn ew_prefix(&self, d: &mut Document, m: Medium) {
        self.media(d, m);
        let m = {
            cascadeloop::cw_wm_grow(&mut d.cw[6], &mut d.nodes);
            let mut used = port::Cells::new();
            projloop::pj_page_medium(&mut d.cw[6], &mut d.nodes, m.inline, m.first_room,
                m.next_room, m.mode, m.dir, &mut used);
            Medium { inline: port::cells_at(&used, 0), first_room: port::cells_at(&used, 1),
                     next_room: port::cells_at(&used, 2), mode: port::cells_at(&used, 3),
                     dir: port::cells_at(&used, 4) }
        };
        {
            let [_, _, _, cw_dx, cw_db, _, _, _, cpg, _, _] = &mut d.cw;
            projloop::pj_viewport_guess(cpg, &mut d.cdt, cw_dx, cw_db, m.inline,
                m.first_room, m.next_room, m.mode, m.dir, d.cfg.root_font_size, &mut d.vp);
        }
        d.display_fill(self);
    }

    /// `render`'s tail on a document: project, then emit.
    #[doc(hidden)]
    pub fn ew_render(&self, d: &mut Document, m: Medium) -> std::result::Result<Vec<u8>, Error> {
        guarded(|| {
            let mut p = self.project_unguarded(d, m);
            self.emit_unguarded(&mut p, d)
        })
    }
}

impl Document {
    /// The nodes grouped by owner (`ews-owners`, `ews-index`) over the
    /// census's units; see the Go host's `EwGroups`.
    #[doc(hidden)]
    pub fn ew_groups(&mut self, ids: &mut port::Cells, units: &mut port::Cells) -> port::Cells {
        let mut own = port::Cells::new();
        let mut idx = port::Cells::new();
        let mut pgen = self.pgen.take().unwrap_or_default();
        crate::nome::ewslice::ews_owners(&mut self.nodes, &mut pgen, ids, units, &mut own);
        self.pgen = Some(pgen);
        let k = port::cells_len(units) / crate::nome::eagerwin::ew_unit_stride();
        crate::nome::ewslice::ews_index(&mut own, k, &mut idx);
        idx
    }

    /// The window document over units [a, b) and the resident node each of
    /// its nodes is; see the Go host's `EwWindow`. The shared arenas move into
    /// the window: give them back with `ew_restore` before the next window.
    #[doc(hidden)]
    pub fn ew_window(&mut self, e: &Engine, idx: &mut port::Cells, a: i32, b: i32)
        -> std::result::Result<(Document, port::Cells), Error> {
        if !self.ew_cuttable() {
            return Err(Error::config("ew-window: this document cannot be cut into window documents"));
        }
        guarded(|| {
            let _scope = e.scope();
            self.ew_window_unguarded(idx, a, b)
        })
    }

    /// The builder takes the document: no lazy host's marks, no measured
    /// container-query table, no box tree yet.
    fn ew_cuttable(&self) -> bool {
        !(port::cells_len(&self.lazy_marks) > 0 || port::cells_len(&self.cq) > 0
            || self.boxes.is_some() || self.pgen.is_none())
    }

    fn ew_window_unguarded(&mut self, idx: &mut port::Cells, a: i32, b: i32) -> (Document, port::Cells) {
        use crate::nome::ewslice as ews;
        {
            let mut kept = port::Cells::new();
            ews::ews_kept(idx, a, b, &mut kept, &mut port::Cells::new());
            let mut w = Document::empty(self.cfg.clone());
            ews::ews_nodes(&mut self.nodes, &mut kept, &mut w.nodes);
            w.root = ews::ews_new(&mut kept, self.root);
            if port::cells_len(&self.slot_of) > 0 {
                ews::ews_per_node(&mut self.slot_of, &mut kept, 1, 1, &mut w.slot_of);
            }
            ews::ews_style(&mut self.style, &mut kept, &mut w.style);
            computed::sv_index(&mut w.style, &mut w.style_index);
            cascadeloop::cw_wm_grow(&mut self.cw[6], &mut self.nodes);
            ews::ews_per_node(&mut self.cw[6], &mut kept, 2, 0, &mut w.cw[6]);
            for i in [2usize, 3, 4, 5, 8] {
                w.cw[i] = std::mem::take(&mut self.cw[i]);
            }
            let mut pgen = port::Cells::new();
            ews::ews_pgen(self.pgen.as_mut().unwrap(), &mut kept, &mut pgen);
            w.pgen = Some(pgen);
            ews::ews_pimg(&mut self.pimg, &mut kept, &mut w.pimg);
            ews::ews_gcx(&mut self.gcx, &mut kept, &mut w.gcx);
            w.vp = self.vp.clone();
            for (el, v) in &self.images {
                let to = ews::ews_new(&mut kept, *el);
                if to >= 0 { w.images.insert(to, *v); }
            }
            for (el, v) in &self.img_density {
                let to = ews::ews_new(&mut kept, *el);
                if to >= 0 { w.img_density.insert(to, *v); }
            }
            for (el, v) in &self.objects {
                let to = ews::ews_new(&mut kept, *el);
                if to >= 0 { w.objects.insert(to, *v); }
            }
            for (k, v) in &self.css_images {
                let to = ews::ews_new(&mut kept, k.0);
                if to >= 0 { w.css_images.insert((to, k.1, k.2, k.3), *v); }
            }
            for (k, v) in &self.css_density {
                let to = ews::ews_new(&mut kept, k.0);
                if to >= 0 { w.css_density.insert((to, k.1, k.2, k.3), *v); }
            }
            w.attrs = std::mem::take(&mut self.attrs);
            w.text = std::mem::take(&mut self.text);
            w.sheets = std::mem::take(&mut self.sheets);
            w.inline = std::mem::take(&mut self.inline);
            w.cdt = std::mem::take(&mut self.cdt);
            w.cnames = std::mem::take(&mut self.cnames);
            w.ctext = std::mem::take(&mut self.ctext);
            w.pcseen = std::mem::take(&mut self.pcseen);
            w.lys = std::mem::take(&mut self.lys);
            w.ly_text = std::mem::take(&mut self.ly_text);
            w.ords = std::mem::take(&mut self.ords);
            w.imgs = std::mem::take(&mut self.imgs);
            w.img_by_url = std::mem::take(&mut self.img_by_url);
            w.faces = std::mem::take(&mut self.faces);
            w.face_by_url = std::mem::take(&mut self.face_by_url);
            w.profiles = std::mem::take(&mut self.profiles);
            w.was = std::mem::take(&mut self.was);
            w.res = self.res.take();
            w.derived = std::mem::take(&mut self.derived);
            w.limit_counters = self.limit_counters.clone();
            w.res_bytes = self.res_bytes;
            w.quirks = self.quirks;
            w.resolved = self.resolved;
            w.render_owned = true;
            (w, kept)
        }
    }

    /// The arenas `ew_window` moved into a window, given back.
    #[doc(hidden)]
    pub fn ew_restore(&mut self, mut w: Document) {
        for i in [2usize, 3, 4, 5, 8] {
            self.cw[i] = std::mem::take(&mut w.cw[i]);
        }
        self.attrs = std::mem::take(&mut w.attrs);
        self.text = std::mem::take(&mut w.text);
        self.sheets = std::mem::take(&mut w.sheets);
        self.inline = std::mem::take(&mut w.inline);
        self.cdt = std::mem::take(&mut w.cdt);
        self.cnames = std::mem::take(&mut w.cnames);
        self.ctext = std::mem::take(&mut w.ctext);
        self.pcseen = std::mem::take(&mut w.pcseen);
        self.lys = std::mem::take(&mut w.lys);
        self.ly_text = std::mem::take(&mut w.ly_text);
        self.ords = std::mem::take(&mut w.ords);
        self.imgs = std::mem::take(&mut w.imgs);
        self.img_by_url = std::mem::take(&mut w.img_by_url);
        self.faces = std::mem::take(&mut w.faces);
        self.derived = std::mem::take(&mut w.derived);
        self.face_by_url = std::mem::take(&mut w.face_by_url);
        self.profiles = std::mem::take(&mut w.profiles);
        self.was = std::mem::take(&mut w.was);
        self.res = w.res.take();
    }

    /// The per-node oracle over a window (before `ew_restore`); see the Go
    /// host's `EwDiff`. The resident's tables are read as `ew_prepare` left
    /// them.
    #[doc(hidden)]
    pub fn ew_diff(&mut self, e: &Engine, w: &mut Document, kept: &mut port::Cells)
        -> std::result::Result<Vec<(&'static str, i32)>, Error> {
        use crate::nome::ewslice as ews;
        guarded(|| {
            let _scope = e.scope();
            w.display_fill(e);
            w.used();
            cascadeloop::cw_wm_grow(&mut w.cw[6], &mut w.nodes);
            let style = ews::ews_diff_style(&mut self.style, &mut w.style, kept);
            let mut reached = port::Cells::new();
            ews::ews_reached(&mut w.nodes, w.pgen.as_mut().unwrap(), &mut reached);
            let text = ews::ews_diff_text(&self.ut_text, &mut self.ut_rows, &w.ut_text, &mut w.ut_rows, kept, &mut reached);
            let display = ews::ews_diff_cells(self.disp.as_mut().unwrap(), w.disp.as_mut().unwrap(), kept,
                crate::nome::display::dp_size(), 0, 0);
            let pgen = ews::ews_diff_pgen(self.pgen.as_mut().unwrap(), w.pgen.as_mut().unwrap(), kept);
            let wm = ews::ews_diff_cells(&mut self.cw[6], &mut w.cw[6], kept, 2, 0, 0);
            let slot = ews::ews_diff_cells(&mut self.slot_of, &mut w.slot_of, kept, 1, 1, -1);
            let counters = ews::ews_diff_gcx(&mut self.gcx, &mut w.gcx, kept);
            let sizes = ews::ews_diff_cells(&mut self.ut_sizes, &mut w.ut_sizes, kept, 1, 0, 0);
            vec![("style", style), ("text", text), ("display", display), ("pgen", pgen), ("wm", wm),
                 ("slot", slot), ("counters", counters), ("sizes", sizes)]
        })
    }

    /// The structural half of the oracle (`ews-diff-tree`); see the Go host.
    #[doc(hidden)]
    pub fn ew_diff_tree(&mut self, w: &mut Document, kept: &mut port::Cells, tree: &mut port::Cells,
                        ids: &mut port::Cells, units: &mut port::Cells, spine: i32, a: i32, b: i32) -> i32 {
        let (root, wroot) = (self.root, w.root);
        crate::nome::ewslice::ews_diff_tree(&mut self.nodes, root, tree, ids, units, spine, a, b,
            &mut w.nodes, wroot, kept)
    }
}

/// PACK REQUESTS (B15, D1462): emon's pack SDK, mirrored -- the Go host's
/// `packs.go` has the whole account. Kin (`nome.packreq`) says what a render's
/// warnings need, which action a hook's answer comes to, which URLs a fetcher
/// may use and whether bytes are the pinned ones; this is the I/O: the hook,
/// the fetcher (curl, as the resolvers use it), the content-addressed cache
/// the `nome` command shares, and the callbacks. A config without `Packs`, or
/// one in `Mode::Never` (`Packs::new`'s), asks nothing and renders as it
/// always did.
pub mod packs {
    use crate::nome::packreq as pq;
    use crate::nome::bundledfonts;
    use std::cell::RefCell;
    use std::collections::HashMap;
    use std::path::PathBuf;
    use std::rc::Rc;

    /// emon's modes: `Never` asks no hook and fetches nothing; `Cache` asks
    /// the hook and uses what is present, never the network; `Auto` fetches.
    #[derive(Clone, Copy, PartialEq, Eq, Debug)]
    pub enum Mode { Never = 1, Cache = 2, Auto = 3 }

    /// A hook's answer. `Defer` (emon's none) leaves the pack missing for this
    /// render and asks again next time; `Decline` refuses it. `ProvideSource`
    /// (D1488) provides a `PackSource` instead of bytes.
    pub enum PackDecision { Defer, Fetch, Provide(Vec<u8>), ProvideSource(Box<dyn PackSource>), Decline }

    /// What a hook may provide instead of bytes (D1488): a size and reads by
    /// offset, so nome needs no path and no file handle. nome checks `size`
    /// against the most a pack's file may be (kin's `pq-source-max`: the pinned
    /// sizes, or NOME_LIMIT_RESOURCE) before reading a byte, then reads it
    /// whole: the profile as its publisher serves it (`.icc`, `.icm`) or a ZIP
    /// holding it (kin's `pq-unpack` finds the entry; every byte used passes
    /// the pack's pins). `Vec<u8>` is one.
    pub trait PackSource {
        fn size(&self) -> u64;
        /// Up to `buf.len()` bytes from `offset`; how many it read (0 at the end).
        fn read_at(&self, offset: u64, buf: &mut [u8]) -> std::io::Result<usize>;
    }

    impl PackSource for Vec<u8> {
        fn size(&self) -> u64 { self.len() as u64 }
        fn read_at(&self, offset: u64, buf: &mut [u8]) -> std::io::Result<usize> {
            let at = (offset as usize).min(self.len());
            let n = buf.len().min(self.len() - at);
            buf[..n].copy_from_slice(&self[at..at + n]);
            Ok(n)
        }
    }

    impl std::fmt::Debug for PackDecision {
        fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
            match self {
                PackDecision::Defer => write!(f, "Defer"),
                PackDecision::Fetch => write!(f, "Fetch"),
                PackDecision::Provide(b) => write!(f, "Provide({} bytes)", b.len()),
                PackDecision::ProvideSource(s) => write!(f, "ProvideSource({} bytes)", s.size()),
                PackDecision::Decline => write!(f, "Decline"),
            }
        }
    }

    /// One resource a render needs (kin's request line).
    #[derive(Clone, Debug, Default)]
    pub struct PackRequest {
        pub reason: String, pub want: String, pub kind: String, pub pack: String, pub tag: String,
        pub format: String, pub bytes: u64, pub sha256: String, pub licence: String,
        /// False: copyleft-only, nome never ships it; the user's choice.
        pub redistributable: bool,
        pub version: String, pub urls: Vec<String>, pub fallback: String,
    }

    /// emon's states plus `Declined`.
    #[derive(Clone, Copy, PartialEq, Eq, Debug)]
    pub enum PackState { Missing = 0, Queued = 1, Downloading = 2, Verifying = 3, Ready = 4, Failed = 5, Declined = 6 }

    impl PackState {
        pub fn name(&self) -> &'static str {
            ["missing", "queued", "downloading", "verifying", "ready", "failed", "declined"][*self as usize]
        }
    }

    /// One status change; `source`, on `Ready`: memory, cache, provided or download.
    #[derive(Clone, Debug)]
    pub struct PackStatus {
        pub pack: String, pub state: PackState, pub done: u64, pub total: u64,
        pub mirror: String, pub reason: String, pub source: String,
    }

    /// emon's download events.
    #[derive(Clone, Copy, PartialEq, Eq, Debug)]
    pub enum PackEventKind { Start = 1, Progress = 2, Done = 3, Failed = 4, Cancelled = 5 }

    #[derive(Clone, Debug)]
    pub struct PackEvent {
        pub kind: PackEventKind, pub pack: String, pub done: u64, pub total: u64,
        pub mirror: String, pub message: String,
    }

    /// The error a fetcher answers when `progress` asked it to stop.
    pub const CANCELLED: &str = "cancelled";

    /// One URL's bytes, at most `max`, calling `progress` as they arrive (true
    /// from it cancels).
    pub type PackFetcher = Rc<dyn Fn(&str, u64, &mut dyn FnMut(u64) -> bool) -> Result<Vec<u8>, String>>;

    struct Inner {
        notes: Vec<String>,
        memory: HashMap<String, Rc<Vec<u8>>>,
        table: Vec<u8>,
    }

    /// Answers a config's pack requests. Configure it, then `Config::packs`
    /// an `Rc` of it and keep a clone to read `take_notes`.
    pub struct Packs {
        mode: Mode,
        hook: Option<Box<dyn Fn(&PackRequest) -> PackDecision>>,
        fetcher: Option<PackFetcher>,
        cache_dir: Option<PathBuf>,
        mirrors: String,
        replace: bool,
        catalogue: Option<Vec<u8>>,
        on_event: Option<Box<dyn Fn(&PackEvent) -> bool>>,
        on_status: Option<Box<dyn Fn(&PackStatus)>>,
        required: bool,
        cache_limit: std::cell::Cell<u64>,
        inner: RefCell<Inner>,
    }

    /// The `nome` command's cache root: `NOME_CACHE_DIR`, else an absolute
    /// `$XDG_CACHE_HOME/nome`, else `~/Library/Caches/nome` on macOS,
    /// `%LOCALAPPDATA%\nome\cache` on Windows, `~/.cache/nome`.
    pub fn default_cache_dir() -> Option<PathBuf> {
        let var = |k: &str| std::env::var_os(k).filter(|v| !v.is_empty()).map(PathBuf::from);
        if let Some(d) = var("NOME_CACHE_DIR") { return Some(d); }
        if let Some(x) = var("XDG_CACHE_HOME").filter(|p| p.is_absolute()) { return Some(x.join("nome")); }
        if cfg!(windows) { return var("LOCALAPPDATA").map(|l| l.join("nome").join("cache")); }
        let home = var("HOME")?;
        Some(if cfg!(target_os = "macos") { home.join("Library/Caches/nome") } else { home.join(".cache/nome") })
    }

    /// The pinned catalogue (release/resources.tsv without its comments).
    pub fn builtin_catalogue() -> Vec<u8> {
        let mut out = Vec::new();
        pq::pq_builtin(&mut out);
        out
    }

    /// The default fetcher: curl as transport (no `.curlrc`, no redirect,
    /// no proxy), a URL kin allows (HTTPS, or HTTP to a loopback host),
    /// connecting within 20 s, read as it arrives, refused past `max` bytes.
    /// D1534: `http_fetcher`, every SDK's name for it (Java's and C#'s
    /// `Packs.httpFetcher`, JS's `Packs.httpFetcher`, Go's `HTTPPackFetcher`);
    /// curl is the transport, not the name.
    pub fn http_fetcher() -> PackFetcher {
        Rc::new(|url: &str, max: u64, progress: &mut dyn FnMut(u64) -> bool| {
            use std::io::Read;
            if pq::pq_url_ok(url.as_bytes()) != 1 { return Err("not an https:// URL or a loopback http:// one".into()); }
            let mut child = std::process::Command::new("curl")
                .args(["--disable", "--silent", "--show-error", "--fail", "--noproxy", "*", "--proto", "=https,http",
                       "--max-redirs", "0", "--connect-timeout", "20", "--max-filesize", &max.to_string(), "--output", "-", "--"])
                .arg(url).stdout(std::process::Stdio::piped()).stderr(std::process::Stdio::piped())
                .spawn().map_err(|e| format!("cannot run curl: {e}"))?;
            let mut out = Vec::new();
            let mut buf = vec![0u8; 64 << 10];
            let mut stdout = child.stdout.take().unwrap();
            loop {
                let n = stdout.read(&mut buf).map_err(|e| e.to_string())?;
                if n == 0 { break; }
                out.extend_from_slice(&buf[..n]);
                if out.len() as u64 > max { let _ = child.kill(); let _ = child.wait(); return Err(format!("more than the {max} bytes pinned")); }
                if progress(out.len() as u64) { let _ = child.kill(); let _ = child.wait(); return Err(CANCELLED.into()); }
            }
            let mut err = String::new();
            if let Some(mut e) = child.stderr.take() { let _ = e.read_to_string(&mut err); }
            let status = child.wait().map_err(|e| e.to_string())?;
            if !status.success() { return Err(err.trim().to_string()); }
            Ok(out)
        })
    }

    const FONT_PACKS: [&str; 9] = ["arabic", "hebrew", "devanagari", "bengali", "thai", "cjk-jp", "cjk-kr", "cjk-sc", "cjk-tc"];

    fn parse(text: &[u8]) -> Vec<PackRequest> {
        String::from_utf8_lossy(text).lines().filter_map(|line| {
            let f: Vec<&str> = line.split('\t').collect();
            if f.len() != 13 { return None; }
            Some(PackRequest {
                reason: f[0].into(), want: f[1].into(), kind: f[2].into(), pack: f[3].into(), tag: f[4].into(),
                format: f[5].into(), bytes: f[6].parse().unwrap_or(0), sha256: f[7].to_ascii_lowercase(),
                licence: f[8].into(), redistributable: f[9] == "ship", version: f[10].into(),
                urls: f[11].split(' ').filter(|u| !u.is_empty()).map(String::from).collect(), fallback: f[12].into(),
            })
        }).collect()
    }

    /// D1483: deletes the least recently used files of the cache at `root`
    /// (ROOT/resources/sha256) until the rest fit in `limit` bytes, and their
    /// memos, never `keep` (a digest); answers how many went. Kin's `pq-evict`
    /// chooses -- a use is the memo's modification time, else the file's own --
    /// this only stats and deletes. The runtime cap and `nome resources prune
    /// --max-bytes` are this one function.
    pub fn evict_cache(root: &std::path::Path, limit: u64, keep: &str) -> usize {
        if limit == 0 { return 0; }
        let (files, memos) = (root.join("resources").join("sha256"), root.join("resources").join("memo"));
        let Ok(entries) = std::fs::read_dir(&files) else { return 0 };
        let mut listing = String::new();
        for e in entries.flatten() {
            let name = e.file_name().to_string_lossy().into_owned();
            if name.len() != 64 || !e.file_type().map(|t| t.is_file()).unwrap_or(false) { continue; }
            let Some((size, mtime)) = stamp(&e.path()) else { continue };
            let used = stamp(&memos.join(&name)).map(|s| s.1).unwrap_or(mtime);
            listing.push_str(&format!("{used} {size} {name}\n"));
        }
        let mut out = Vec::new();
        pq::pq_evict(listing.as_bytes(), limit.min(i64::MAX as u64) as i64, keep.as_bytes(), &mut out);
        let mut gone = 0;
        for sha in String::from_utf8_lossy(&out).split_whitespace() {
            if sha.len() != 64 { continue; }
            let _ = std::fs::remove_file(files.join(sha));
            let _ = std::fs::remove_file(memos.join(sha));
            gone += 1;
        }
        gone
    }

    /// A file's size and modification time in microseconds.
    fn stamp(path: &std::path::Path) -> Option<(i64, i64)> {
        let m = std::fs::metadata(path).ok()?;
        let t = m.modified().ok()?;
        let us = match t.duration_since(std::time::UNIX_EPOCH) {
            Ok(d) => d.as_micros() as i64,
            Err(e) => -(e.duration().as_micros() as i64),
        };
        Some((m.len() as i64, us))
    }

    impl Packs {
        /// `Mode::Never`, the default cache directory, no fetcher.
        pub fn new() -> Packs {
            Packs { mode: Mode::Never, hook: None, fetcher: None, cache_dir: default_cache_dir(), mirrors: String::new(),
                    replace: false, catalogue: None, on_event: None, on_status: None, required: false, cache_limit: std::cell::Cell::new(0),
                    inner: RefCell::new(Inner { notes: Vec::new(), memory: HashMap::new(), table: Vec::new() }) }
        }
        /// The turnkey set: `Mode::Auto`, `http_fetcher` and the default cache.
        pub fn defaults() -> Packs { Packs::new().mode(Mode::Auto).fetcher(http_fetcher()) }
        pub fn mode(mut self, m: Mode) -> Packs { self.mode = m; self }
        /// The hook, asked for every request that is not present (unless `Never`).
        pub fn on_pack_needed<F: Fn(&PackRequest) -> PackDecision + 'static>(mut self, f: F) -> Packs { self.hook = Some(Box::new(f)); self }
        pub fn fetcher(mut self, f: PackFetcher) -> Packs { self.fetcher = Some(f); self }
        /// The cache root (`None`: no cache); files at ROOT/resources/sha256/HEX,
        /// each with its memo at ROOT/resources/memo/HEX (D1478): the size and
        /// modification time it had when last hashed, so a file whose size and
        /// time are unchanged is used without hashing it again.
        pub fn cache_dir(mut self, dir: Option<PathBuf>) -> Packs { self.cache_dir = dir; self }
        /// D1478: caps the cache at `bytes`; after a file is written the least
        /// recently used others are deleted until it fits. 0, the default, is
        /// no cap.
        pub fn cache_limit(self, bytes: u64) -> Packs { self.cache_limit.set(bytes); self }
        /// D1534: THE READERS ARE `get_*` BECAUSE THE BUILDER HAS THE BARE NAME,
        /// `std::process::Command`'s idiom (`arg`/`get_args`); Java and C#
        /// overload one name, Go and JS have no readers.
        pub fn get_cache_limit(&self) -> u64 { self.cache_limit.get() }
        /// D1483: the same cap on a `Packs` already on a config (the C API's
        /// `nome_config_pack_cache_limit`); it holds from the next write.
        pub fn set_cache_limit(&self, bytes: u64) { self.cache_limit.set(bytes); }
        /// The app's mirrors, after the catalogue's URLs or with `replace` instead
        /// of them: a base (BASE/sha256/HEX) or a template with {sha}, {id}, {name}.
        pub fn mirrors(mut self, list: &[&str], replace: bool) -> Packs { self.mirrors = list.join("\n"); self.replace = replace; self }
        /// A replacement catalogue in release/resources.tsv's format.
        pub fn catalogue(mut self, tsv: Vec<u8>) -> Packs { self.catalogue = Some(tsv); self }
        pub fn on_pack_event<F: Fn(&PackEvent) -> bool + 'static>(mut self, f: F) -> Packs { self.on_event = Some(Box::new(f)); self }
        pub fn on_pack_status<F: Fn(&PackStatus) + 'static>(mut self, f: F) -> Packs { self.on_status = Some(Box::new(f)); self }
        pub fn get_mode(&self) -> Mode { self.mode }
        /// D1473: a request that ends without its bytes fails the render (a
        /// panic, `pack-required: NOTE | NOTE`) instead of falling back. Off by
        /// default. Under `Mode::Never` a required `Packs` asks nothing and
        /// fails any render that needs a pack.
        pub fn required(mut self, on: bool) -> Packs { self.required = on; self }
        pub fn get_required(&self) -> bool { self.required }

        /// Drains the diagnostics: `pack-WHAT:ID[: DETAIL]; fallback: ...`.
        pub fn take_notes(&self) -> Vec<String> { std::mem::take(&mut self.inner.borrow_mut().notes) }

        fn cat(&self) -> std::borrow::Cow<'_, [u8]> {
            match &self.catalogue { Some(c) => std::borrow::Cow::Borrowed(c), None => std::borrow::Cow::Owned(builtin_catalogue()) }
        }

        /// What `proj` needs that `cfg` has not registered: dictionaries, word
        /// lists and font packs from its warnings, and (D1488) the press profile
        /// a job that converts to CMYK needs when the config has no output intent.
        pub fn requests(&self, cfg: &super::Config, proj: &super::Projection) -> Vec<PackRequest> {
            let press = parse(&cfg.pack_press_requests(&self.cat(), self.mirrors.as_bytes(), self.replace));
            if proj.missing_hyphenation.is_empty() && proj.missing_segmentation.is_empty() && proj.missing_wants.is_empty() {
                return press;
            }
            let mut have = String::new();
            for name in FONT_PACKS {
                let id = bundledfonts::bf_pack_id(name.as_bytes());
                if cfg.packs.iter().any(|(k, _)| *k == id) { have.push_str("font/"); have.push_str(name); have.push('\n'); }
            }
            let builtin;
            let cat: &[u8] = match &self.catalogue { Some(c) => c, None => { builtin = builtin_catalogue(); &builtin } };
            let mut out = Vec::new();
            pq::pq_requests(proj.missing_hyphenation.as_bytes(), proj.missing_segmentation.as_bytes(), proj.missing_wants.as_bytes(),
                            have.as_bytes(), cat, self.mirrors.as_bytes(), if self.replace { 1 } else { 0 }, &mut out);
            let mut all = parse(&out);
            all.extend(press);
            all
        }

        /// D1488: what a fetcher or hook gave, as the pack's bytes -- the file
        /// itself, or the entry of a ZIP holding it (kin's `pq-unpack`) -- every
        /// byte checked against the pins; or why not.
        fn unpack(&self, r: &PackRequest, data: Vec<u8>, url: &str) -> Result<Vec<u8>, String> {
            let mut out = Vec::new();
            match pq::pq_unpack(&data, &self.cat(), r.pack.as_bytes(), url.as_bytes(), r.bytes as i32, r.sha256.as_bytes(), &mut out) {
                0 => Ok(if out.is_empty() { data } else { out }),
                1 => Err(format!("size mismatch: expected {} bytes, got {}", r.bytes, data.len())),
                2 => Err("SHA-256 mismatch".into()),
                code => { let mut why = Vec::new(); pq::pq_unpack_why(code, 0, &mut why); Err(String::from_utf8_lossy(&why).into_owned()) }
            }
        }

        /// D1488: a hook's `PackSource`, read whole -- refused, before a byte is
        /// read, when larger than kin's `pq-source-max`.
        fn read_source(&self, r: &PackRequest, s: &dyn PackSource) -> Result<Vec<u8>, String> {
            let max = pq::pq_source_max(&self.cat(), r.pack.as_bytes(), r.bytes as i32) as u64;
            let n = s.size();
            if n > max {
                let mut why = Vec::new();
                pq::pq_unpack_why(-1, max as i32, &mut why);
                return Err(String::from_utf8_lossy(&why).into_owned());
            }
            let mut b = vec![0u8; n as usize];
            let mut at = 0usize;
            while at < b.len() {
                match s.read_at(at as u64, &mut b[at..]) {
                    Ok(0) => break,
                    Ok(k) => at += k,
                    Err(e) => return Err(format!("the source: {e}")),
                }
            }
            if at != b.len() { return Err(format!("the source gave {at} of its {n} bytes")); }
            Ok(b)
        }

        /// Answers what `proj` needs and registers each pack it obtains on `cfg`;
        /// answers how many. A request that ends without bytes leaves a note.
        ///
        /// A required request that ended without its bytes is the `Err`
        /// (`pack-required`, kind `Refused`), not a panic (D1484).
        pub fn answer(&self, cfg: &mut super::Config, proj: &super::Projection) -> std::result::Result<usize, super::Error> {
            super::guarded(|| self.answer_unguarded(cfg, proj))
        }

        pub(crate) fn answer_unguarded(&self, cfg: &mut super::Config, proj: &super::Projection) -> usize {
            if self.mode == Mode::Never && !self.required { return 0; }
            let (mut n, before) = (0, self.inner.borrow().notes.len());
            for r in self.requests(cfg, proj) {
                if self.mode == Mode::Never { self.note(pq::pq_note_unavailable(), &r, "the mode is never"); continue; }
                let Some(data) = self.obtain(&r) else { continue };
                let done = match r.kind.as_str() {
                    "hyphenation" => cfg.hyphenation(&r.tag, &r.format, &data).map_err(|e| e.message().to_string()),
                    "segmentation" => cfg.segmentation(&r.tag, &r.format, &data).map_err(|e| e.message().to_string()),
                    "font" => {
                        let id = bundledfonts::bf_pack_id(r.tag.as_bytes());
                        if id >= 0 && bundledfonts::bf_check(id, &data) == 1 { cfg.font_pack(&r.tag, data.as_ref().clone()).map_err(|e| e.message().to_string()) }
                        else { Err(format!("`{}` is not the pinned face", r.tag)) }
                    }
                    // D1488: the press profile, as the output intent with its
                    // registered condition and description (`jb-intent-pack`).
                    "icc" => { cfg.output_intent_pack(&data, &r.tag, &r.version); Ok(()) }
                    k => Err(format!("a {k} cannot be registered")),
                };
                match done {
                    Ok(()) => n += 1,
                    Err(e) => {
                        self.status(&r, PackState::Failed, 0, "", &e, "");
                        self.note(pq::pq_note_register_failed(), &r, &e);
                    }
                }
            }
            if self.required {
                let failed = self.inner.borrow().notes.get(before..).map(|s| s.join("\n")).unwrap_or_default();
                if !failed.is_empty() {
                    let mut out = Vec::new();
                    pq::pq_required(failed.as_bytes(), &mut out);
                    panic!("{}", String::from_utf8_lossy(&out));
                }
            }
            n
        }

        fn status(&self, r: &PackRequest, state: PackState, done: u64, mirror: &str, reason: &str, source: &str) {
            {
                // D1483: kin's table keeps the last status of each pack.
                let mut inner = self.inner.borrow_mut();
                let mut out = Vec::new();
                pq::pq_status_record(&inner.table, r.pack.as_bytes(), state as i32, done as i64, r.bytes as i64,
                                     mirror.as_bytes(), reason.as_bytes(), source.as_bytes(), &mut out);
                inner.table = out;
            }
            if let Some(f) = &self.on_status {
                f(&PackStatus { pack: r.pack.clone(), state, done, total: r.bytes, mirror: mirror.into(), reason: reason.into(), source: source.into() });
            }
        }

        /// D1483: one line over every pack this `Packs` has answered, by its last
        /// status: `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed,
        /// 0 unanswered` (kin's `pq-status-report`).
        pub fn summary(&self) -> String { self.report(0) }
        /// D1483: a JSON snapshot of the same table: the counts and, in order of
        /// first sight, each pack's state name, source, bytes done and total,
        /// mirror and reason.
        pub fn status_json(&self) -> String { self.report(1) }
        fn report(&self, json: i32) -> String {
            let mut out = Vec::new();
            pq::pq_status_report(&self.inner.borrow().table, json, &mut out);
            String::from_utf8_lossy(&out).into_owned()
        }

        fn event(&self, r: &PackRequest, kind: PackEventKind, done: u64, mirror: &str, message: &str) -> bool {
            match &self.on_event {
                Some(f) => f(&PackEvent { kind, pack: r.pack.clone(), done, total: r.bytes, mirror: mirror.into(), message: message.into() }),
                None => false,
            }
        }

        fn note(&self, what: i32, r: &PackRequest, detail: &str) {
            let mut out = Vec::new();
            pq::pq_note(what, r.pack.as_bytes(), detail.as_bytes(), r.fallback.as_bytes(), &mut out);
            self.inner.borrow_mut().notes.push(String::from_utf8_lossy(&out).into_owned());
        }

        fn verify(data: &[u8], r: &PackRequest) -> Option<String> {
            match pq::pq_verify(data, r.bytes as i32, r.sha256.as_bytes()) {
                0 => None,
                1 => Some(format!("size mismatch: expected {} bytes, got {}", r.bytes, data.len())),
                _ => Some("SHA-256 mismatch".into()),
            }
        }

        fn cache_path(&self, sha: &str) -> Option<PathBuf> {
            if sha.len() != 64 { return None; }
            self.cache_dir.as_ref().map(|d| d.join("resources").join("sha256").join(sha))
        }

        fn memo_path(&self, sha: &str) -> Option<PathBuf> {
            if sha.len() != 64 { return None; }
            self.cache_dir.as_ref().map(|d| d.join("resources").join("memo").join(sha))
        }

        /// Records the cached file's size and time (kin's `pq-memo`); rewritten
        /// on every use, so the memo's own time is the file's last use.
        fn memo_write(&self, sha: &str) {
            let (Some(path), Some(memo)) = (self.cache_path(sha), self.memo_path(sha)) else { return };
            let Some((size, mtime)) = stamp(&path) else { return };
            if std::fs::create_dir_all(memo.parent().unwrap()).is_err() { return; }
            let mut out = Vec::new();
            pq::pq_memo(size, mtime, &mut out);
            let _ = std::fs::write(&memo, out);
        }

        /// D1478: a file its memo vouches for (`pq-memo-trusted`) is not
        /// hashed again; any other is, and one that fails is removed.
        fn cache_read(&self, r: &PackRequest) -> Option<Vec<u8>> {
            let path = self.cache_path(&r.sha256)?;
            let (size, mtime) = stamp(&path)?;
            if let Some(m) = self.memo_path(&r.sha256).and_then(|p| std::fs::read(p).ok()) {
                if pq::pq_memo_trusted(&m, size, mtime, r.bytes as i32) == 1 {
                    if let Ok(b) = std::fs::read(&path) {
                        if b.len() as u64 == r.bytes { self.memo_write(&r.sha256); return Some(b); }
                    }
                }
            }
            let b = std::fs::read(&path).ok()?;
            self.status(r, PackState::Verifying, b.len() as u64, "", "", "cache");
            if Self::verify(&b, r).is_some() {
                let _ = std::fs::remove_file(&path);
                if let Some(m) = self.memo_path(&r.sha256) { let _ = std::fs::remove_file(m); }
                return None;
            }
            self.memo_write(&r.sha256);
            Some(b)
        }

        /// D1478: keeps the cache under `cache_limit` (see `evict_cache`), never
        /// `keep`, the file just written.
        fn evict(&self, keep: &str) {
            let limit = self.cache_limit.get();
            if limit == 0 { return; }
            if let Some(dir) = self.cache_dir.as_ref() { evict_cache(dir, limit, keep); }
        }

        fn cache_write(&self, r: &PackRequest, b: &[u8]) {
            let Some(dst) = self.cache_path(&r.sha256) else { return };
            let tmp = self.cache_dir.as_ref().unwrap().join("resources").join("tmp");
            if std::fs::create_dir_all(&tmp).is_err() || std::fs::create_dir_all(dst.parent().unwrap()).is_err() { return; }
            static NEXT: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
            let nanos = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map(|d| d.as_nanos()).unwrap_or(0);
            let part = tmp.join(format!("{}-{}-{}.part", std::process::id(), nanos, NEXT.fetch_add(1, std::sync::atomic::Ordering::Relaxed)));
            if std::fs::write(&part, b).is_err() || std::fs::rename(&part, &dst).is_err() { let _ = std::fs::remove_file(&part); return; }
            self.memo_write(&r.sha256);
            self.evict(&r.sha256);
        }

        fn keep(&self, r: &PackRequest, data: Vec<u8>, source: &str) -> Rc<Vec<u8>> {
            self.cache_write(r, &data);
            let b = Rc::new(data);
            self.inner.borrow_mut().memory.insert(r.sha256.clone(), b.clone());
            self.status(r, PackState::Ready, r.bytes, "", "", source);
            b
        }

        /// One request's bytes, verified, or `None`.
        fn obtain(&self, r: &PackRequest) -> Option<Rc<Vec<u8>>> {
            let remembered = self.inner.borrow().memory.get(&r.sha256).cloned();
            if let Some(b) = remembered {
                self.status(r, PackState::Ready, r.bytes, "", "", "memory");
                return Some(b);
            }
            if let Some(b) = self.cache_read(r) {
                let b = Rc::new(b);
                self.inner.borrow_mut().memory.insert(r.sha256.clone(), b.clone());
                self.status(r, PackState::Ready, r.bytes, "", "", "cache");
                return Some(b);
            }
            let (mut answer, mut hooked, mut provided) = (pq::pq_defer(), 0, Vec::new());
            let mut source: Option<Box<dyn PackSource>> = None;
            if self.mode != Mode::Never {
                if let Some(h) = &self.hook {
                    hooked = 1;
                    answer = match std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| h(r))) {
                        Ok(PackDecision::Defer) => pq::pq_defer(),
                        Ok(PackDecision::Fetch) => pq::pq_fetch(),
                        Ok(PackDecision::Provide(b)) => { provided = b; pq::pq_provide() }
                        Ok(PackDecision::ProvideSource(s)) => { source = Some(s); pq::pq_provide() }
                        Ok(PackDecision::Decline) | Err(_) => pq::pq_decline(),
                    };
                }
            }
            let go = pq::pq_action(0, self.mode as i32, hooked, answer, if self.fetcher.is_some() { 1 } else { 0 });
            if go == pq::pq_go_declined() {
                self.status(r, PackState::Declined, 0, "", "", "");
                self.note(pq::pq_note_declined(), r, "");
            } else if go == pq::pq_go_unavailable() {
                let why = if self.mode != Mode::Auto { "the network is not used in this mode" } else { "no fetcher" };
                self.status(r, PackState::Failed, 0, "", why, "");
                self.note(pq::pq_note_unavailable(), r, why);
            } else if go == pq::pq_go_install() {
                self.status(r, PackState::Verifying, 0, "", "", "");
                let got = match &source {
                    Some(s) => self.read_source(r, s.as_ref()),
                    None => Ok(provided),
                }.and_then(|b| self.unpack(r, b, ""));
                match got {
                    Err(why) => {
                        self.status(r, PackState::Failed, 0, "", &why, "");
                        self.note(pq::pq_note_provide_failed(), r, &why);
                        return None;
                    }
                    Ok(b) => return Some(self.keep(r, b, "provided")),
                }
            } else if go == pq::pq_go_fetch() {
                return self.download(r);
            } else {
                self.status(r, PackState::Missing, 0, "", "", "");
                self.note(pq::pq_note_deferred(), r, "");
            }
            None
        }

        fn download(&self, r: &PackRequest) -> Option<Rc<Vec<u8>>> {
            self.status(r, PackState::Queued, 0, "", "", "");
            let fetcher = self.fetcher.clone()?;
            let (mut what, mut why) = (pq::pq_note_fetch_failed(), "no URL a fetcher may use".to_string());
            for url in &r.urls {
                if pq::pq_url_ok(url.as_bytes()) != 1 { continue; }
                self.status(r, PackState::Downloading, 0, url, "", "");
                if self.event(r, PackEventKind::Start, 0, url, "") { return self.cancelled(r, url); }
                let max = pq::pq_url_max(&self.cat(), r.pack.as_bytes(), url.as_bytes(), r.bytes as i32) as u64;
                let got = fetcher(url, max, &mut |done| self.event(r, PackEventKind::Progress, done, url, ""));
                let data = match got {
                    Err(e) if e == CANCELLED => return self.cancelled(r, url),
                    Err(e) => {
                        what = pq::pq_note_fetch_failed(); why = format!("{url}: {e}");
                        self.event(r, PackEventKind::Failed, 0, url, &why);
                        continue;
                    }
                    Ok(d) => d,
                };
                self.status(r, PackState::Verifying, data.len() as u64, url, "", "");
                let data = match self.unpack(r, data, url) {
                    Ok(d) => d,
                    Err(v) => {
                        what = pq::pq_note_hash_mismatch(); why = format!("{url}: {v}");
                        self.event(r, PackEventKind::Failed, 0, url, &why);
                        continue;
                    }
                };
                self.event(r, PackEventKind::Done, r.bytes, url, "");
                return Some(self.keep(r, data, "download"));
            }
            self.status(r, PackState::Failed, 0, "", &why, "");
            self.note(what, r, &why);
            None
        }

        fn cancelled(&self, r: &PackRequest, url: &str) -> Option<Rc<Vec<u8>>> {
            self.event(r, PackEventKind::Cancelled, 0, url, "");
            self.status(r, PackState::Failed, 0, url, "cancelled", "");
            self.note(pq::pq_note_cancelled(), r, "");
            None
        }
    }
}

// ---------------------------------------------------------------------------
// THE BUILT DOM IS THE DOCUMENT INPUT (D1467). A front end -- a `Compiler` --
// turns a document's bytes into a `TreeBuilder`'s tree and the engine expands
// the tree: parse -> DOM -> engine. nome's HTML parser is one Compiler, its
// XHTML reader another (D1468, optional at build time), a parser an embedder
// brings a third. `Engine::expand(source)` is the HTML compiler and
// `expand_tree` composed and gives the bytes it always gave. Every check and
// every name decision is kin's (`nome.dombuild`); this carries strings across.

/// The namespace URIs nome has codes for. Any other URI is kept apart from
/// "no namespace" (an `epub:type` attribute does not match `[type]`).
pub const NAMESPACE_HTML: &str = "http://www.w3.org/1999/xhtml";
pub const NAMESPACE_SVG: &str = "http://www.w3.org/2000/svg";
pub const NAMESPACE_MATHML: &str = "http://www.w3.org/1998/Math/MathML";
pub const NAMESPACE_XLINK: &str = "http://www.w3.org/1999/xlink";
pub const NAMESPACE_XML: &str = "http://www.w3.org/XML/1998/namespace";
pub const NAMESPACE_XMLNS: &str = "http://www.w3.org/2000/xmlns/";

/// What a `TreeBuilder` refuses, and what a `Compiler` fails with.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TreeError(pub String);
impl std::fmt::Display for TreeError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { write!(f, "nome: tree: {}", self.0) }
}
impl std::error::Error for TreeError {}

/// One document's DOM, built a node at a time. Nodes are `i32` ids; a node is
/// made detached and attached once with `append`. An XML document compares
/// element and attribute names exactly in selectors and is never in quirks
/// mode; an HTML document folds its HTML elements' names, as a parsed one does.
pub struct TreeBuilder {
    nodes: port::Cells,
    attrs: port::Cells,
    text: port::Cells,
    doc: i32,
    xml: bool,
    quirks: bool,
    finished: bool,
    /// The HTML the tree was parsed from, for a timeline diagnostic's place
    /// (VT1); empty for a built tree.
    src: Vec<u8>,
    /// The animations a scene's frame cascades with (VT3).
    anim: Option<AnimRun>,
}

impl TreeBuilder {
    /// A document; `xml` makes it an XML document.
    pub fn new(xml: bool) -> TreeBuilder {
        let mut nodes = port::Cells::new();
        let doc = dombuild::db_document(&mut nodes, if xml { 1 } else { 0 });
        TreeBuilder { nodes, attrs: port::Cells::new(), text: port::Cells::new(), doc, xml, quirks: false, finished: false, src: Vec::new(), anim: None }
    }
    /// The document node, the parent of the root element.
    pub fn document(&self) -> i32 { self.doc }
    /// Whether this is an XML document.
    pub fn xml(&self) -> bool { self.xml }
    /// A detached element named `name` in `namespace` (a URI; "" is none).
    pub fn element(&mut self, namespace: &str, name: &str) -> std::result::Result<i32, TreeError> {
        let ns = dombuild::db_ns_element(namespace.as_bytes());
        let el = dombuild::db_element(&mut self.nodes, &mut self.text, name.as_bytes(), ns);
        if el < 0 { return Err(TreeError(format!("not an element name: {:?}", name))); }
        Ok(el)
    }
    /// An attribute on element `el`; a second one of the same name in the
    /// same namespace is refused, as DOM and XML refuse it.
    pub fn attr(&mut self, el: i32, namespace: &str, name: &str, value: &str) -> std::result::Result<(), TreeError> {
        let ns = dombuild::db_ns_attr(namespace.as_bytes());
        match dombuild::db_attr(&mut self.nodes, &mut self.attrs, &mut self.text, el, name.as_bytes(), ns, value.as_bytes()) {
            -1 => Err(TreeError(format!("no attribute {:?} on node {}", name, el))),
            -2 => Err(TreeError(format!("duplicate attribute {:?}", name))),
            _ => Ok(()),
        }
    }
    /// A detached text node. Adjacent text nodes become one.
    pub fn text(&mut self, data: &str) -> i32 { dombuild::db_text(&mut self.nodes, &mut self.text, data.as_bytes()) }
    /// A detached comment.
    pub fn comment(&mut self, data: &str) -> i32 { dombuild::db_comment(&mut self.nodes, &mut self.text, data.as_bytes()) }
    /// A detached processing instruction.
    pub fn processing_instruction(&mut self, target: &str, data: &str) -> std::result::Result<i32, TreeError> {
        let n = dombuild::db_pi(&mut self.nodes, &mut self.text, target.as_bytes(), data.as_bytes());
        if n < 0 { return Err(TreeError(format!("not a processing-instruction target: {:?}", target))); }
        Ok(n)
    }
    /// A detached doctype; an empty identifier is a missing one.
    pub fn doctype(&mut self, name: &str, public_id: &str, system_id: &str) -> i32 {
        dombuild::db_doctype(&mut self.nodes, &mut self.text, name.as_bytes(), public_id.as_bytes(), system_id.as_bytes())
    }
    /// Attaches a detached `child` as `parent`'s last child.
    pub fn append(&mut self, parent: i32, child: i32) -> std::result::Result<(), TreeError> {
        if dombuild::db_append(&mut self.nodes, parent, child) < 0 {
            return Err(TreeError(format!("cannot append node {} to node {}", child, parent)));
        }
        Ok(())
    }
    fn finish(&mut self) {
        if !self.finished {
            self.finished = true;
            dombuild::db_finish(&mut self.nodes, &mut self.attrs, &mut self.text, self.doc);
        }
    }
}

/// A front end: a document's bytes, in the format it reads, into a built DOM.
///
/// A compiler's failure is an `Error` (D1484): `Error::tree` for a document
/// that is not a tree (a `TreeError` converts with `?`), and a limit the
/// compile reaches is an `Error` of kind `Limit`.
pub trait Compiler {
    fn compile(&self, source: &[u8]) -> std::result::Result<TreeBuilder, Error>;
}

/// nome's WHATWG HTML parser as a `Compiler`. Its tree is an HTML document
/// whose quirks mode is the parser's decision; it never fails.
pub struct HtmlCompiler;
impl Compiler for HtmlCompiler {
    fn compile(&self, source: &[u8]) -> std::result::Result<TreeBuilder, Error> { guarded(|| compile_html(source)) }
}

fn compile_html(b: &[u8]) -> TreeBuilder {
    let mut t = TreeBuilder { nodes: port::Cells::new(), attrs: port::Cells::new(), text: port::Cells::new(),
                              doc: 0, xml: false, quirks: false, finished: true, src: b.to_vec(), anim: None };
    // THE STATE ARENA IS KEPT, not handed over fresh and dropped: the
    // builder decides the document's quirks mode while parsing and writes
    // it into `st-doc-quirks`. D571.
    let mut st = port::Cells::new();
    t.doc = tree::build(b, &mut t.nodes, &mut t.attrs, &mut t.text, &mut port::Cells::new(),
                        &mut st, &mut port::Cells::new(), &mut port::Cells::new());
    t.quirks = port::cells_at(&mut st, tree::st_doc_quirks()) == 1;
    t
}

/// nome's own `Compiler` for a content type (parameters ignored), or `None`:
/// `text/html`, and `application/xhtml+xml` when the XHTML compiler is built
/// in. A third-party Compiler needs no registering: its tree goes to
/// `expand_tree` like these.
pub fn compiler_for(content_type: &str) -> Option<Box<dyn Compiler>> {
    let mt = content_type.split(';').next().unwrap_or("").trim().to_ascii_lowercase();
    match mt.as_str() {
        "text/html" => Some(Box::new(HtmlCompiler)),
        "application/xhtml+xml" => xhtml_compiler(),
        _ => None,
    }
}

// THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into an XML tree through
// kin's `xr-document`, the reader SVG images already use, in its document
// mode. OPTIONAL: the `noxhtml` feature (`--cfg feature="noxhtml"` for a bare
// rustc build) leaves it out, and `compiler_for("application/xhtml+xml")`
// answers `None`. No DTD is loaded, no external entity fetched, and entity
// expansion is bounded by the `entities` limit (D1478, NOME_LIMIT_ENTITIES; a
// breach is an `Error` of kind `Limit`, D1484); the first error is fatal, worded by
// kin (`xr-error-text`) so every host says the same sentence.
#[cfg(not(feature = "noxhtml"))]
pub struct XhtmlCompiler;

#[cfg(not(feature = "noxhtml"))]
impl Compiler for XhtmlCompiler {
    fn compile(&self, source: &[u8]) -> std::result::Result<TreeBuilder, Error> {
        guarded(|| xhtml_compile(source))?.map_err(Error::from)
    }
}

#[cfg(not(feature = "noxhtml"))]
fn xhtml_compile(source: &[u8]) -> std::result::Result<TreeBuilder, TreeError> {
    {
        let mut t = TreeBuilder { nodes: port::Cells::new(), attrs: port::Cells::new(), text: port::Cells::new(),
                                  doc: 0, xml: true, quirks: false, finished: true, src: Vec::new(), anim: None };
        let mut err = port::Cells::new();
        if crate::nome::xmlread::xr_document(source, &mut t.nodes, &mut t.attrs, &mut t.text, &mut err) < 0 {
            let mut text = Vec::new();
            crate::nome::xmlread::xr_error_text(&mut err, &mut text);
            return Err(TreeError(String::from_utf8_lossy(&text).into_owned()));
        }
        Ok(t)
    }
}

#[cfg(not(feature = "noxhtml"))]
fn xhtml_compiler() -> Option<Box<dyn Compiler>> { Some(Box::new(XhtmlCompiler)) }
#[cfg(feature = "noxhtml")]
fn xhtml_compiler() -> Option<Box<dyn Compiler>> { None }

/// BG2b-4b EW5 (D1897): THE WINDOW LOOP OVER A RESIDENT DOCUMENT -- the Go
/// host's `eagerwin.go` has the account. The census's feature bits come from
/// the computed values here (host plumbing); the admission, every cut and
/// every pass are kin's (`ew-admits`, `ew-over`, `pl-unit-*`). A window is
/// `ew_window`'s document over units [lo, hi), its shared arenas moved in and
/// given back (`ew_restore`) after it is projected and, in the write pass,
/// emitted.
impl Document {
    /// The census's `eb-*` bits a DOM node (0 for a non-element).
    #[doc(hidden)]
    pub fn ew_features(&mut self, e: &Engine) -> port::Cells {
        let n = port::cells_len(&self.nodes) / dom::node_stride();
        let mut feats = port::Cells::new();
        for _ in 0..n { port::cells_push(&mut feats, 0); }
        let forward = self.ew_forward_text(e);
        // The rows looked up once (see the Go host's `EwFeatures`).
        let mut rows: Vec<(&'static str, i32)> = EW_PROPS.iter().map(|p| (*p, self.prop_row(p))).collect();
        // EW8 (D1946): read only where a sheet could name a forward reference.
        rows.push(("bookmark-label", self.prop_row("bookmark-label")));
        for el in self.elements() {
            if el < n {
                let b = self.ew_bits(e, el, forward, &rows);
                port::cells_set(&mut feats, el, b);
            }
        }
        feats
    }

    fn ew_value(&mut self, rows: &[(&'static str, i32)], el: i32, p: &str) -> String {
        match rows.iter().find(|(n, _)| *n == p) {
            Some(&(_, r)) if r != i32::MIN => self.value_row(el, r),
            _ => String::new(),
        }
    }

    /// Whether any author or user sheet, or a style attribute, could name a
    /// forward reference (`ew-sheet-forward`, kin's since D1970; see the Go
    /// host's `ewForwardText`).
    fn ew_forward_text(&mut self, e: &Engine) -> bool {
        use crate::nome::eagerwin::ew_sheet_forward;
        if self.sheets.iter().any(|s| ew_sheet_forward(&s.src) == 1) { return true; }
        if e.cfg.sheets.iter().any(|(css, _)| ew_sheet_forward(css.as_bytes()) == 1) { return true; }
        for el in self.elements() {
            let v = self.attr(el, "style");
            if !v.is_empty() && ew_sheet_forward(v.as_bytes()) == 1 { return true; }
        }
        false
    }

    fn ew_bits(&mut self, e: &Engine, el: i32, forward: bool, rows: &[(&'static str, i32)]) -> i32 {
        use crate::nome::eagerwin as ew;
        // D1940: which bits each computed value sets is kin's
        // (`ew-value-bits`), folded as the cascade's readers fold it (see the
        // Go host).
        let root = if el == self.document_element() { 1 } else { 0 };
        let mut b = 0;
        for &(p, r) in rows {
            if p == "content" || p == "bookmark-label" || (p == "margin-top" && root == 0) || r == i32::MIN { continue; }
            let v = self.value_row(el, r);
            b |= ew::ew_value_bits(r, v.as_bytes(), 0, v.len() as i32, root);
        }
        // EW7 (D1899, D1900): `string-set` and bookmarks cross a cut (the
        // named strings' exit values, the outline's records by window): no
        // reason; a running element still is.
        if forward {
            let mut content = self.ew_value(rows, el, "content");
            for ps in ["before", "after", "marker"] {
                content.push(' ');
                content.push_str(&self.pseudo_value(e, el, ps, "content"));
            }
            // A function name's escapes decoded (D1940, see the Go host).
            let cb = ew_plain(content.into_bytes());
            let cr = rows.iter().find(|(n, _)| *n == "content").map(|&(_, r)| r).unwrap_or(i32::MIN);
            b |= ew::ew_value_bits(cr, &cb, 0, cb.len() as i32, root);
            // D1948: a footnote's call or marker naming a page reference, read
            // on a footnote only (see the Go host).
            if b & ew::eb_footnote() != 0 {
                let mut note = self.pseudo_value(e, el, "footnote-call", "content");
                note.push(' ');
                note.push_str(&self.pseudo_value(e, el, "footnote-marker", "content"));
                let nb = ew_plain(note.into_bytes());
                b |= ew::ew_note_content_bits(&nb, 0, nb.len() as i32);
            }
            // EW8 (D1946): and the element's bookmark label (see the Go host).
            let lr = rows.iter().find(|(n, _)| *n == "bookmark-label").map(|&(_, r)| r).unwrap_or(i32::MIN);
            if lr != i32::MIN {
                let lv = self.value_row(el, lr);
                let lb = ew_plain(lv.into_bytes());
                b |= ew::ew_value_bits(lr, &lb, 0, lb.len() as i32, root);
            }
        }
        // EW9 (D1906): an HTML `<a>`'s `#name` link is carried across a cut
        // (its rows and every window's destinations, `ef-links-window`): no
        // reason. Any other `#` reference (an SVG `<use>`'s) resolves against
        // the whole document, which a window document is not, and an SVG
        // `<a>`'s is in a picture no windowed render has yet drawn as the
        // whole does (D1906): both stay one.
        // A form control and a fieldset or legend are reasons too; which
        // bits a name and its references set is kin's (`ew-element-bits`,
        // D1970).
        let ns = dom::node_at(&mut self.nodes, el, dom::nf_ns());
        let (tag, href, xhref) = (self.tag_name(el), self.attr(el, "href"), self.attr(el, "xlink:href"));
        b |= ew::ew_element_bits(tag.as_bytes(), ns, href.as_bytes(), xhref.as_bytes());
        b
    }

    /// The census's document flags from the author sheets (`ed-page-sides`,
    /// and D1948's `ed-page-lr`).
    #[doc(hidden)]
    pub fn ew_doc_flags(&mut self) -> i32 {
        let mut flags = 0;
        for s in &self.sheets {
            let mut lower = Vec::new();
            pull::pl_lower(&s.src, &mut lower);
            if crate::nome::eagerwin::ew_page_sides(&lower) == 1 { flags |= crate::nome::eagerwin::ed_page_sides(); }
            if crate::nome::eagerwin::ew_page_lr(&lower) == 1 { flags |= crate::nome::eagerwin::ed_page_lr(); }
        }
        flags
    }

    /// The census of a prepared document: (tree, ids, units, reasons, spine,
    /// unit count).
    fn ew_census(&mut self, e: &Engine) -> (port::Cells, port::Cells, port::Cells, port::Cells, i32, i32, bool) {
        use crate::nome::eagerwin as ew;
        let mut feats = self.ew_features(e);
        // EW8 (D1932): an element's content names a page reference (see the
        // Go host's `ewCensus.forward`).
        let forward = (0..port::cells_len(&feats)).any(|i| port::cells_at(&feats, i) & ew::eb_forward() != 0);
        let flags = self.ew_doc_flags();
        self.display_fill(e);
        let (mut tree, mut ids, mut sums, mut units, mut skel, mut res) = (port::Cells::new(), port::Cells::new(),
            port::Cells::new(), port::Cells::new(), port::Cells::new(), port::Cells::new());
        let de = self.document_element();
        ew::ew_tree_ids(&mut self.nodes, &mut self.slot_of, self.disp.as_mut().unwrap(), &mut feats, de, &mut tree, &mut ids);
        ew::ew_sums(&mut tree, &mut sums);
        let spine = ew::ew_spine(&mut tree, &mut sums);
        let n = ew::ew_units(&mut tree, &mut sums, spine, &mut units, &mut skel);
        let ww = ew::ew_window_weight();
        ew::ew_reasons(&mut tree, &mut sums, spine, &mut units, &mut skel, flags, ww, 2, &mut res);
        (tree, ids, units, res, spine, n, forward)
    }
}

const EW_PROPS: [&str; 17] = ["position", "transform", "float", "float-reference",
    "content", "container-type", "page", "break-before", "break-after", "column-count", "column-width",
    "max-lines", "continue", "margin-top", "overflow-x", "overflow-y", "float-defer"];

/// `b` with its CSS escapes decoded (`ew-unescape`, D1970), `b` itself where
/// it holds no backslash.
fn ew_plain(b: Vec<u8>) -> Vec<u8> {
    if !b.contains(&b'\\') { return b; }
    let mut out = Vec::new();
    crate::nome::eagerwin::ew_unescape(&b, &mut out);
    out
}

impl Engine {
    /// The route's test on the source alone (see the Go host's `unitsScreen`).
    fn units_screen(&self, source: &str) -> bool {
        self.gens.is_empty() && self.cfg.expanders.is_empty() && self.cfg.packs_answer.is_none()
            && self.cfg.sheets.len() <= 1 && self.only_window_setting()
            && crate::nome::eagerwin::ew_over(size32(source.len())) == 1
    }

    /// EW5's window loop into `w` (see the Go host's `renderUnits`): whether
    /// it rendered, the windows it wrote (minus `pl-token-mismatch` where a
    /// resumed window missed its token, EW6), and the prepared document when it
    /// did not and no window has touched it.
    fn render_units(&self, w: &mut dyn std::io::Write, streamed: bool, source: &str, m: Medium, pages: i32, force: bool)
        -> (bool, i32, Option<Document>) {
        use crate::nome::eagerwin as ew;
        use crate::nome::ewslice as ews;
        let mut d = self.ew_prepare_unguarded(source, m);
        // EW6 (D1905): a document with a picture is not windowed (see the Go
        // host's `ewPictures`).
        if !d.ew_cuttable() || d.projects_again() || !d.images.is_empty() || !d.css_images.is_empty() {
            ew_declined(crate::nome::pull::pl_units_why(0, 0, &mut port::Cells::new(), 0), -1);
            return (false, 0, Some(d));
        }
        let (mut tree, mut ids, mut units, mut res, spine, n, forward) = d.ew_census(self);
        let stride = ew::ew_unit_stride();
        let kind = ew::ew_kind(&mut tree, &mut units, spine, n);
        // D1962: a refusal names its reason (see the Go host's `renderUnits`).
        let why = crate::nome::pull::pl_units_why(1, kind, &mut res, if force { 1 } else { 0 });
        if why != 0 {
            let detail = if kind == 0 { -2 } else { port::cells_at(&res, 0) | port::cells_at(&res, 1) | port::cells_at(&res, 2) };
            ew_declined(why, detail);
            return (false, 0, Some(d));
        }
        // D1895: the windows' arenas are pages of their own, given back whole.
        let _mapped = port::mapped_arenas();
        let mut idx = d.ew_groups(&mut ids, &mut units);
        let node = |u: i32| port::cells_at(&ids, port::cells_at(&units, u * stride));
        let weight = |a: i32, b: i32| (a..b).map(|u| port::cells_at(&units, u * stride + 3)).sum::<i32>();
        let spine_node = port::cells_at(&ids, spine);
        // D2011: the nodes no window holds whole, for the page references'
        // target texts (`ew-spans`: the spine's flat ancestors and the
        // `display: contents` elements the census looked through).
        let mut spans = port::Cells::new();
        if forward { ew::ew_spans(&mut tree, &mut ids, spine, &mut spans); }
        // D1902: held pages, and the count pass where they refuse (see the Go
        // host's `renderUnits`).
        // EW8 (D1932): a document with page references takes the count passes,
        // one a round, which the held pages cannot be.
        let routes: &[bool] = if forward { &[false] } else { &[true, false] };
        for &held in routes {
            let (ok, windows, again) = self.units_windows(w, streamed, &mut d, &mut idx, &ids, &units, n, kind, pages, spine_node, &spans, m, held, forward);
            if !again {
                // D1970: and a render the loop took, as (0, its windows).
                if ok { ew_declined(0, windows); }
                return (ok, windows, None);
            }
        }
        (false, 0, None)
    }

    /// render_units' window loop over the prepared document, the pages held
    /// or counted; again where the held pages refused before any byte (D1902).
    #[allow(clippy::too_many_arguments)]
    fn units_windows(&self, w: &mut dyn std::io::Write, streamed: bool, d: &mut Document, idx: &mut port::Cells,
                     ids: &port::Cells, units: &port::Cells, n: i32, kind: i32, pages: i32, spine_node: i32,
                     spans: &port::Cells, m: Medium, held: bool, forward: bool) -> (bool, i32, bool) {
        use crate::nome::eagerwin as ew;
        use crate::nome::ewslice as ews;
        let stride = ew::ew_unit_stride();
        let node = |u: i32| port::cells_at(ids, port::cells_at(units, u * stride));
        let weight = |a: i32, b: i32| (a..b).map(|u| port::cells_at(units, u * stride + 3)).sum::<i32>();
        let mut win = Box::<GenWindow>::default();
        win.streamed = streamed;
        pull::pl_open_units(&mut win.st, kind, pages);
        if held { pull::pl_hold(&mut win.st); }
        // EW8 (D1932): the forward facts' table over the resident document
        // (D1944: and the spine, whose ancestors no window holds whole;
        // D2011: the census's spans).
        if forward {
            let root = d.document_element();
            let mut spans = spans.clone();
            crate::nome::pageref::xp_fwd_open(&mut win.fwd, &mut win.fids, &mut d.nodes, &mut d.attrs, &mut d.text, root, &mut spans);
        }
        let mut windows = 0;
        // D1898: the glyph where the whole document's body and margin pairs
        // meet (see the Go host's `renderUnits`).
        let mut sim = port::Cells::new();
        let (mut body, mut plain) = (-2i32, -2i32);
        // D1920: each write window's verdict for every glyph it names (see
        // the Go host's `unitsWindows`).
        let mut notes = port::Cells::new();
        // The held pages' verdict: no forced glyph (`pl-hold`).
        if held { plain = -1; }
        let (mut snap, mut snap_sum, mut snap_carry) = (port::Cells::new(), port::Cells::new(), port::Cells::new());
        let (mut snap_lo, mut snap_hi) = (0i32, 0i32);
        while pull::pl_phase(&mut win.st) < 3 {
            let (mut lo, mut hi) = (0i32, 0i32);
            // EW7 (D1899, D1900): each pass carries the named strings from an
            // empty table, and the write pass gathers the bookmark records.
            crate::nome::margin::mg_carry_open(&mut win.carry);
            win.marks = port::Cells::new();
            win.mbytes = port::Cells::new();
            win.links = port::Cells::new();
            win.lbytes = port::Cells::new();
            // EW8 (D1932): a pass records the table afresh; a count pass run
            // again merges its own body pairs from none.
            crate::nome::pageref::xp_fwd_pass(&mut win.fwd);
            if pull::pl_phase(&mut win.st) == 1 { sim = port::Cells::new(); body = -2; }
            loop {
                if kind == 2 {
                    while hi < n && (weight(lo, hi) < pull::pl_target(&mut win.st) || hi < lo + 2) { hi += 1; }
                    if hi == n && pull::pl_last(&mut win.st) == 0 { pull::pl_end(&mut win.st); }
                } else {
                    loop {
                        let want = pull::pl_want(&mut win.st);
                        if want == 0 { break; }
                        if hi == n { pull::pl_end(&mut win.st); break; }
                        let next = (hi + want).min(n);
                        for u in hi..next { pull::pl_push_unit(&mut win.st, u - lo + 1); }
                        hi = next;
                    }
                }
                let (mut wd, mut kept) = d.ew_window_unguarded(idx, lo, hi);
                crate::nome::pageref::xp_fwd_window(&mut win.fwd, &mut kept);
                if kind == 2 {
                    let sp = ews::ews_new(&mut kept, spine_node);
                    pull::pl_units_reset(&mut win.st, sp);
                    for u in lo..hi {
                        let v = ews::ews_new(&mut kept, node(u));
                        pull::pl_push_unit(&mut win.st, v);
                    }
                }
                if pull::pl_phase(&mut win.st) == 1 {
                    snap = win.st.clone();
                    snap_sum = win.summary.clone();
                    snap_carry = win.carry.clone();
                    snap_lo = lo;
                    snap_hi = hi;
                }
                wd.gens = GenMemo { window: Some(win), ..Default::default() };
                wd.fill_wanted(-1);
                let projection = { let _clock = StageClock::start(); self.project_step(&mut wd, m) };
                win = wd.gens.window.take().unwrap();
                let why = pull::pl_reason(&mut win.st);
                if why == pull::pl_held_refused() { d.ew_restore(wd); return (false, 0, true); }
                if why == pull::pl_grow() {
                    d.ew_restore(wd);
                    if pull::pl_grow_window(&mut win.st) == 0 { win.eager_decline(); return (false, 0, false); }
                    continue;
                }
                if why == pull::pl_token_mismatch() {
                    // EW6 (D1904): the window laid out again from its anchor
                    // did not reach its token; production renders whole and
                    // the loop's oracle is told (see the Go host).
                    d.ew_restore(wd);
                    win.eager_decline();
                    return (false, -why, false);
                }
                if why != 0 {
                    d.ew_restore(wd);
                    win.eager_decline();
                    return (false, 0, false);
                }
                if pull::pl_phase(&mut win.st) == 1 {
                    let mut u = match projection { Some(p) => p.uni, None => std::mem::take(&mut win.uni) };
                    body = emitfile::ef_plain_body_last(&mut sim, &mut u, &mut win.st);
                } else if pull::pl_phase(&mut win.st) == 2 {
                    if let Some(mut p) = projection {
                        let clash = emitfile::ef_plain_note(&mut notes, &mut win.plain, &mut p.uni, &mut win.st) == 1;
                        let got = emitfile::ef_plain_collision(&mut sim, &mut p.uni, &mut win.st);
                        let last = pull::pl_last(&mut win.st) == 1;
                        if clash || (got > -2 && got != plain) || (last && emitfile::ef_plain_check(&mut notes, &mut sim) == 1) {
                            d.ew_restore(wd);
                            if held { return (false, 0, true); }
                            win.eager_decline();
                            return (false, 0, false);
                        }
                        wd.gens = GenMemo { window: Some(win), ..Default::default() };
                        self.emit_to_unguarded(w, &mut p, &mut wd, true);
                        win = wd.gens.window.take().unwrap();
                        if pull::pl_reason(&mut win.st) == pull::pl_held_refused() { d.ew_restore(wd); return (false, 0, true); }
                        windows += 1;
                    }
                }
                d.ew_restore(wd);
                let cut = if kind == 2 {
                    let prefix = port::cells_at(&win.st, 4);
                    let used = port::cells_at(&win.st, 7);
                    let wt = weight(lo + prefix, lo + used);
                    pull::pl_unit_advance(&mut win.st, wt)
                } else {
                    pull::pl_advance(&mut win.st)
                };
                if cut < 0 { break; }
                // What left the committed window enters the next (D1899).
                crate::nome::margin::mg_carry_commit(&mut win.carry);
                lo += cut;
            }
            // EW8 (D1932): a count pass is a round -- run again until one
            // reproduces the table it read; the write pass must have.
            if projloop::pj_fwd_next(&mut win.st, &mut win.fwd) == 1 {
                if pull::pl_reason(&mut win.st) == pull::pl_fwd_mismatch() {
                    panic!("eager-windows: the write pass's page references are not the count pass's");
                }
                win.eager_decline();
                return (false, 0, false);
            }
            if pull::pl_phase(&mut win.st) == 1 { continue; }
            if pull::pl_phase(&mut win.st) == 2 && plain == -2 {
                let total = pull::pl_total(&mut win.st);
                plain = self.units_plain(d, idx, m, &snap, &snap_sum, &snap_carry, &win.fwd, &win.fids, snap_lo, snap_hi, body, total);
                pull::pl_set_plain(&mut win.st, plain);
                // D1920: the count pass's merged body map, the whole's.
                win.plain = std::mem::take(&mut sim);
            }
        }
        (true, windows, false)
    }

    /// D1898's verdict for the write pass (see the Go host's `unitsPlain`):
    /// the count pass's last window projected again as the write pass will
    /// for the whole document's first margin pair; the glyph when it is the
    /// whole's last body pair, else -1.
    #[allow(clippy::too_many_arguments)]
    fn units_plain(&self, d: &mut Document, idx: &mut port::Cells, m: Medium, snap: &port::Cells,
                   sum: &port::Cells, carry: &port::Cells, fwd: &port::Cells, fids: &port::Cells,
                   lo: i32, hi: i32, body: i32, total: i32) -> i32 {
        if body < 0 { return -1; }
        let mut tmp = Box::<GenWindow>::default();
        tmp.st = snap.clone();
        tmp.summary = sum.clone();
        tmp.carry = carry.clone();
        // EW8 (D1932): the settled table, read as the write pass will.
        tmp.fwd = fwd.clone();
        tmp.fids = fids.clone();
        port::cells_set(&mut tmp.st, 0, 2);
        port::cells_set(&mut tmp.st, 3, total);
        let (mut wd, mut kept) = d.ew_window_unguarded(idx, lo, hi);
        crate::nome::pageref::xp_fwd_window(&mut tmp.fwd, &mut kept);
        wd.gens = GenMemo { window: Some(tmp), ..Default::default() };
        wd.fill_wanted(-1);
        let projection = { let _clock = StageClock::start(); self.project_step(&mut wd, m) };
        let mut tmp = wd.gens.window.take().unwrap();
        d.ew_restore(wd);
        match projection {
            Some(mut p) => if emitfile::ef_plain_margin_first(&mut p.uni, &mut tmp.st) == body { body } else { -1 },
            None => -1,
        }
    }

    /// EW5's window loop with windows of `pages` pages, whatever the size and
    /// the byte route (see the Go host's `EwLoopRender`): the PDF and the
    /// windows written, `None` where the loop declined the document.
    #[doc(hidden)]
    pub fn ew_loop_render(&self, source: &str, m: Medium, pages: i32) -> std::result::Result<Option<(Vec<u8>, i32)>, Error> {
        guarded(|| {
            let _scope = self.scope();
            let mut file = Vec::new();
            let (ok, n, _) = self.render_units(&mut file, false, source, m, pages, true);
            if n < 0 { return Err(Error::diagnosed(&format!("nome: a resumed window did not reach its token (reason {})", -n))); }
            Ok(if ok { Some((file, n)) } else { None })
        })?
    }

    /// `ew_loop_render` into `w`, as `render_to` writes; the windows written,
    /// 0 where the loop declined.
    #[doc(hidden)]
    pub fn ew_loop_render_to(&self, w: &mut dyn std::io::Write, source: &str, m: Medium, pages: i32) -> std::result::Result<i32, Error> {
        guarded(|| {
            let _scope = self.scope();
            let (ok, n, _) = self.render_units(w, true, source, m, pages, true);
            if n < 0 { return Err(Error::diagnosed(&format!("nome: a resumed window did not reach its token (reason {})", -n))); }
            Ok(if ok { n } else { 0 })
        })?
    }
}

// ======================================================================= VT1
//
// A SCENE IS A DOCUMENT AND A TIMELINE (SPEC-VT; docs/research/
// vt-design-2026-12.md §6). The state at time t is the base document with
// every cue at or before t applied (`nome.morph`); a frame is page 1 of that
// state on the frame medium. Everything the timeline means is kin's: this
// half keeps arenas, copies them and hands them to the ordinary pipeline.
// The Go half's `scene.go` has the long comments.

/// An exact time (VT-4): a rational number of seconds, held as its canonical
/// text (`2.5s`, `1001/24000s`), so an editor never round-trips through
/// floats.
#[derive(Clone, Debug, Default, PartialEq, Eq, Hash)]
pub struct Time { text: String }

impl Time {
    /// Reads a plain time: `2.5s`, `250ms`, or the exact `N/Ds`.
    ///
    /// A SCENE'S REFUSALS ARE RETURNED, NOT UNWOUND (VT2): a bad time, a
    /// refused timeline or a bad frame setting is everyday input, and the Wasm
    /// binding, which cannot unwind, would otherwise trap on it.
    pub fn parse(s: &str) -> std::result::Result<Time, Error> {
        let mut out = Vec::new();
        let ok = guarded(|| crate::nome::morph::vt_time_text(s.as_bytes(), &mut out))?;
        let text = String::from_utf8_lossy(&out).into_owned();
        if ok != 1 { return Err(Error::diagnosed(&text)); }
        Ok(Time { text })
    }

    /// Frame `index`'s start time at rate `fps` (`24`, `24000/1001`,
    /// `29.97`), exactly: index * D / N seconds.
    pub fn frames(index: i32, fps: &str) -> std::result::Result<Time, Error> {
        let mut out = Vec::new();
        if guarded(|| crate::nome::morph::vt_frame_text(index, fps.as_bytes(), &mut out))? != 1 {
            return Err(Error::diagnosed(&format!("vt-fps: frame {} at `{}` is not a time nome can say", index, fps)));
        }
        Ok(Time { text: String::from_utf8_lossy(&out).into_owned() })
    }

    /// The canonical text, which `parse` reads back to the same `Time`.
    pub fn as_str(&self) -> &str { &self.text }
}

impl std::fmt::Display for Time {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { f.write_str(&self.text) }
}

/// One timeline diagnostic (SPEC-VT 7): its name (`vt-...`), severity
/// (`error`, `warning`, `info`), message, the cue's id, an RFC 6901 pointer
/// into the timeline, and a 1-based line and column (code points; 0 when it
/// has no place).
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Diagnostic {
    pub name: String,
    pub severity: String,
    pub message: String,
    pub cue: String,
    pub pointer: String,
    pub line: i32,
    pub col: i32,
}

fn parse_diagnostics(b: &[u8]) -> Vec<Diagnostic> {
    let mut out = Vec::new();
    for line in String::from_utf8_lossy(b).split('\n') {
        let f: Vec<&str> = line.splitn(7, '\t').collect();
        if f.len() < 7 { continue; }
        out.push(Diagnostic {
            severity: f[0].to_string(), name: f[1].to_string(), cue: f[2].to_string(),
            pointer: f[3].to_string(), line: f[4].parse().unwrap_or(0), col: f[5].parse().unwrap_or(0),
            message: f[6].to_string(),
        });
    }
    out
}

/// How many event groups apart a scene keeps checkpoints (design §6.1).
const SCENE_EVERY: usize = 16;

/// The walk's tree: the arenas, the origin table (VT-6) and the undo log the
/// spans' ends read (VT-8), all copied together.
struct SceneState {
    count: i32,
    nodes: port::Cells,
    attrs: port::Cells,
    text: port::Cells,
    org: port::Cells,
    undo: port::Cells,
}

impl SceneState {
    fn clone_state(&mut self) -> SceneState {
        let mut c = SceneState { count: self.count, nodes: port::Cells::new(), attrs: port::Cells::new(),
                                 text: port::Cells::new(), org: port::Cells::new(), undo: port::Cells::new() };
        crate::nome::morph::vt_copy(&mut self.nodes, &mut c.nodes);
        crate::nome::morph::vt_copy(&mut self.attrs, &mut c.attrs);
        crate::nome::morph::vt_copy(&mut self.text, &mut c.text);
        crate::nome::morph::vt_copy(&mut self.org, &mut c.org);
        crate::nome::morph::vt_copy(&mut self.undo, &mut c.undo);
        c
    }

    fn apply(&mut self, doc: i32, g: &mut SceneWalk, to: i32, strict: i32, diag: &mut Vec<u8>,
             refusal: &mut Vec<u8>) -> bool {
        crate::nome::morph::vt_apply(&mut self.nodes, &mut self.attrs, &mut self.text, doc, &mut g.body,
            &mut g.t, &mut g.hd, &mut g.cue, &mut g.order, self.count, to, &mut self.org, &mut self.undo,
            diag, strict, refusal) >= 0
    }

    /// `apply` for the scene's creation walk, which also writes the media
    /// log (VT6, `vt-apply-media`).
    #[allow(clippy::too_many_arguments)]
    fn record(&mut self, doc: i32, g: &mut SceneWalk, m: &mut SceneMedia, to: i32, strict: i32, diag: &mut Vec<u8>,
              refusal: &mut Vec<u8>) -> bool {
        crate::nome::morph::vt_apply_media(&mut self.nodes, &mut self.attrs, &mut self.text, doc, &mut g.body,
            &mut g.t, &mut g.hd, &mut g.cue, &mut g.order, self.count, to, &mut self.org, &mut self.undo,
            diag, strict, refusal, &mut m.ml, &mut m.mk, &mut m.mn) >= 0
    }
}

/// The timeline's tables, which every walk reads.
struct SceneWalk {
    body: Vec<u8>,
    t: port::Cells,
    hd: port::Cells,
    cue: port::Cells,
    order: port::Cells,
    /// The timeline's marks (VT5: a sequence's range may name them).
    marks: port::Cells,
}

impl Config {
    /// What a scene's timeline needs (VT2): the timeline script's `src` and
    /// every document a `template: "url#id"` names, fetched through the
    /// config's resolvers against the document's base (the `Resource` port,
    /// SPEC 5.3), kin asked again until it wants nothing more. A deferred
    /// answer (WebAssembly's) is left unloaded for the SDK to supply.
    fn scene_loads(&self, t: &mut TreeBuilder, explicit: &[u8], has: i32) -> (Vec<u8>, port::Cells) {
        use crate::nome::morph as mf;
        let (mut pool, mut loads, mut base, mut want) = (Vec::new(), port::Cells::new(), Vec::new(), Vec::new());
        mf::vt_base_url(&mut t.nodes, &mut t.attrs, &mut t.text, t.doc, self.base_url.as_bytes(), &mut base);
        let mut res = resources::Resources::new(&String::from_utf8_lossy(&base));
        for (scheme, f) in self.resolvers.clone().iter() {
            let f = f.clone();
            res.resolver(scheme, Box::new(move |u: &str| f(u)));
        }
        while mf::vt_wants(&mut t.nodes, &mut t.attrs, &mut t.text, t.doc, explicit, has, &mut pool,
                           &mut loads, &mut want) > 0 {
            let mut got = 0;
            let refs = String::from_utf8_lossy(&want).into_owned();
            for r in refs.lines().filter(|l| !l.is_empty()) {
                let o = res.get(r);
                if matches!(o, resources::Outcome::Deferred) { continue; }
                let body: &[u8] = match &o { resources::Outcome::Found(b) => b, _ => &[] };
                mf::vt_load_put(&mut pool, &mut loads, r.as_bytes(), o.kind(), body);
                got += 1;
            }
            if got == 0 { break; }
        }
        (pool, loads)
    }
}


// VT3: CSS ANIMATIONS AT A RENDER TIME (VT-127), VT4: AND TRANSITIONS
// (VT-133). The Go half's `animate.go` has the long comments; this half
// keeps the ledgers and loops.

/// A ledger and its names (`am-fold`), and the running transitions and
/// their texts (`tr-fold`).
#[derive(Clone)]
struct AnimLedger { cells: port::Cells, b: Vec<u8>, tx: port::Cells, txb: Vec<u8> }

impl AnimLedger {
    fn empty() -> AnimLedger {
        AnimLedger { cells: port::Cells::new(), b: Vec::new(), tx: port::Cells::new(), txb: Vec::new() }
    }
}

/// A document's animations and transitions at one render time: the time,
/// the timeline tree's node count (the keys), what the facts fold with --
/// the previous event group's ledger (`None`: the empty one) and the
/// previous state's document at this group's time (`snap`) -- and this
/// group's start time; the cascade answers the ledger it folded, or
/// `missing` when `prev` (`want`) or the snapshot (`need_snap`) was wanted
/// and absent. A `facts` run folds and animates nothing; a run with `use_`
/// folds nothing and animates that ledger.
#[derive(Clone)]
struct AnimRun {
    tn: i64, td: i64, fixed: i32, gn: i64, gd: i64,
    prev: Option<AnimLedger>, want: bool, facts: bool,
    use_: Option<AnimLedger>, snap: Option<Rc<RefCell<Document>>>, need_snap: bool,
    folded: Option<AnimLedger>, missing: bool,
    /// How many of the previous state's animations and transitions were
    /// running on an element this state no longer has (`tr-cuts`).
    cuts: i32,
}

impl AnimRun {
    fn at(tn: i64, td: i64, fixed: i32, gn: i64, gd: i64, facts: bool) -> AnimRun {
        AnimRun { tn, td, fixed, gn, gd, prev: None, want: false, facts, use_: None, snap: None,
                  need_snap: false, folded: None, missing: false, cuts: 0 }
    }
}

/// One box's declaration block at the animation or transition origin
/// (`cw-animated`): the element, the pseudo-element (-1 none) and the rank.
struct AnimBlock { s: Sheet, el: i32, want: i32, rank: i32 }

/// A plain time (a `Time`'s text) as an exact rational.
fn time_rational(text: &str) -> (i64, i64) {
    use crate::nome::vtime;
    let mut c = port::Cells::new();
    if vtime::vt_parse(text.as_bytes(), 0, text.len() as i32, 0, 1, &mut c, 0) != vtime::vr_ok() {
        panic!("vt-time: `{}` is not a time", text);
    }
    (vtime::vt_num(&mut c, 0), vtime::vt_den(&mut c, 0))
}

/// The run of a document with no timeline at `at`: every animation started
/// at 0 (SPEC-VT 3.5).
fn base_run(at: &str) -> AnimRun {
    let (tn, td) = time_rational(at);
    AnimRun::at(tn, td, 0, 0, 1, false)
}

impl Document {
    /// The `::before`, `::after` and `::marker` cascades the animation
    /// doors read, copied out.
    fn pseudo_arenas(&mut self) -> (port::Cells, port::Cells, port::Cells) {
        let mut get = |d: &mut Document, code: i32| {
            if !d.pstyle.iter().any(|(c, _)| *c == code) { d.pseudo_cascade(code); }
            d.pstyle.iter().find(|(c, _)| *c == code).unwrap().1.clone()
        };
        (get(self, selectors::ps_before()), get(self, selectors::ps_after()), get(self, selectors::ps_marker()))
    }

    /// Can the document's parsed sheets animate or transition (VT-139)?
    fn animates(&mut self, kt: &mut port::Cells) -> bool {
        if keyframes::kf_rules(kt) > 0 { return true; }
        self.sheets.iter_mut().any(|s| transit::tr_sheet_any(&mut s.rules, &mut s.decls) == 1
                                       || conds::cd_any_starting(&mut s.applies) == 1)
            || self.inline.iter_mut().any(|s| transit::tr_sheet_any(&mut s.rules, &mut s.decls) == 1)
    }

    /// Has any sheet a `@starting-style` rule?
    fn starting_any(&mut self) -> bool {
        self.sheets.iter_mut().any(|s| conds::cd_any_starting(&mut s.applies) == 1)
    }
}

impl Engine {
    /// The animation step between the two cascades (VT-127, VT-133); the Go
    /// half's `animBlocks` has why.
    fn anim_blocks(&self, d: &mut Document) -> Vec<AnimBlock> {
        let (mut kt, mut kf, mut kd, mut kb) = (port::Cells::new(), port::Cells::new(), port::Cells::new(), Vec::new());
        for i in 0..d.sheets.len() {
            let Sheet { src, rules, toks, applies, owner, origin, .. } = &mut d.sheets[i];
            let oi = d.ords.iter().position(|(o, _)| o == origin).unwrap();
            keyframes::kf_sheet(&mut kt, &mut kf, &mut kd, &mut kb, rules, toks, src, applies, owner,
                &mut d.ords[oi].1, *origin, &mut d.cnames, &mut d.ctext, &mut d.pcseen);
        }
        let quiet = {
            let r = d.anim.as_mut().unwrap();
            r.use_.as_mut().map_or(true, |l| transit::tr_count(&mut l.tx) == 0)
                && r.prev.as_mut().map_or(true, |l| transit::tr_count(&mut l.tx) == 0 && animate::am_count(&mut l.cells) == 0)
                && !r.want
        };
        if quiet && !d.animates(&mut kt) { return Vec::new(); }
        keyframes::kf_finish(&mut kt, &mut kb);
        let fixed = d.anim.as_ref().unwrap().fixed;
        let mut keys = port::Cells::new();
        animate::am_keys(&mut d.nodes, fixed, &mut keys);
        let (mut pb, mut pa, mut pm) = d.pseudo_arenas();
        let mut l = match d.anim.as_ref().unwrap().use_.clone() {
            Some(l) => l,
            None => {
                let r = d.anim.as_mut().unwrap();
                if r.want {
                    r.missing = true;
                    return Vec::new();
                }
                let (gn, gd) = (r.gn, r.gd);
                let mut old = r.prev.clone().unwrap_or_else(AnimLedger::empty);
                let (mut facts, mut fb) = (port::Cells::new(), Vec::new());
                {
                    let [cel, _, _, cdx, cdb, ..] = &mut d.cw;
                    animate::am_facts(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                        &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, cel, &mut keys, &mut facts, &mut fb);
                }
                let mut f = AnimLedger::empty();
                animate::am_fold(&mut old.cells, &mut old.b, &mut facts, &mut fb, gn, gd, &mut f.cells, &mut f.b);
                let cuts = transit::tr_cuts(&mut old.cells, &mut old.tx, &mut d.cw[0], &mut keys, gn, gd);
                d.anim.as_mut().unwrap().cuts = cuts;
                if !self.transitions(d, &mut kt, &mut kf, &mut kd, &mut kb, &mut keys, &mut old, &mut f) {
                    return Vec::new();
                }
                let r = d.anim.as_mut().unwrap();
                r.folded = Some(f.clone());
                if r.facts { return Vec::new(); }
                (pb, pa, pm) = d.pseudo_arenas();
                f
            }
        };
        let (tn, td) = { let r = d.anim.as_ref().unwrap(); (r.tn, r.td) };
        let (mut tv, mut tvb, mut used) = (port::Cells::new(), Vec::new(), port::Cells::new());
        let (mut out, mut idx, mut vals) = (Vec::new(), port::Cells::new(), port::Cells::new());
        {
            let [_, _, _, cdx, cdb, ..] = &mut d.cw;
            transit::tr_values(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, &mut l.tx, &mut l.txb, tn, td, &mut tv, &mut tvb);
            animate::am_blocks(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, &mut kt, &mut kf, &mut kd, &mut kb,
                &mut l.cells, &mut l.b, tn, td, &mut tv, &mut tvb, &mut used, &mut out, &mut idx, &mut vals);
        }
        transit::tr_blocks(&mut d.cnames, &mut d.ctext, &mut tv, &mut tvb, &mut used, &mut out, &mut idx);
        let mut blocks = Vec::new();
        for i in 0..port::cells_len(&idx) / 5 {
            let at = port::cells_at(&idx, i * 5 + 2) as usize;
            let size = port::cells_at(&idx, i * 5 + 3) as usize;
            let mut is = placeholder();
            is.loaded = true;
            is.inline = true;
            let mut src = Vec::new();
            is.at = resolvesheet::rb_style_attr(&out[at..at + size], &mut src, &mut is.rules, &mut is.decls,
                &mut is.sels, &mut is.toks, &mut d.cnames, &mut d.ctext, &mut d.pcseen);
            if is.at < 0 { continue; }
            is.src = src;
            let rank = if port::cells_at(&idx, i * 5 + 4) == 1 { cascade::cc_transition_rank() } else { cascade::cc_animation_rank() };
            blocks.push(AnimBlock { s: is, el: port::cells_at(&idx, i * 5), want: port::cells_at(&idx, i * 5 + 1), rank });
        }
        blocks
    }

    /// Folds the document's transitions into `f` (VT4, `nome.transit`); the
    /// Go half's `transitions` has why. False when the run must be retried
    /// with a snapshot.
    #[allow(clippy::too_many_arguments)]
    fn transitions(&self, d: &mut Document, kt: &mut port::Cells, kf: &mut port::Cells, kd: &mut port::Cells,
                   kb: &mut Vec<u8>, keys: &mut port::Cells, old: &mut AnimLedger, f: &mut AnimLedger) -> bool {
        let (mut pb, mut pa, mut pm) = d.pseudo_arenas();
        let (mut facts, mut fb) = (port::Cells::new(), Vec::new());
        {
            let [cel, _, _, cdx, cdb, ..] = &mut d.cw;
            transit::tr_facts(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, cel, keys, &mut old.tx, &mut facts, &mut fb);
        }
        if transit::tr_facts_count(&mut facts) == 0 { return true; }
        let (mut snap, mut sb) = (port::Cells::new(), Vec::new());
        let (snapdoc, has_prev, gn, gd) = {
            let r = d.anim.as_ref().unwrap();
            (r.snap.clone(), r.prev.is_some(), r.gn, r.gd)
        };
        if let Some(sd) = snapdoc {
            let mut s = sd.borrow_mut();
            let s = &mut *s;
            let mut skeys = port::Cells::new();
            let sfixed = s.anim.as_ref().map_or(0, |r| r.fixed);
            animate::am_keys(&mut s.nodes, sfixed, &mut skeys);
            let (mut sp, mut sa, mut sm) = s.pseudo_arenas();
            let [cel, _, _, cdx, cdb, ..] = &mut s.cw;
            transit::tr_snap(&mut s.style, &mut s.style_index, &mut s.nodes, &mut s.cnames, &mut s.ctext,
                &mut s.cdt, cdx, cdb, &mut sp, &mut sa, &mut sm, cel, &mut skeys, &mut facts, &mut snap, &mut sb);
        } else if has_prev {
            let r = d.anim.as_mut().unwrap();
            r.need_snap = true;
            r.missing = true;
            return false;
        }
        // THE AFTER-CHANGE STYLE has the animations the before-change style
        // had, at the group's time (css-transitions-1 3: the before-change
        // style's animation-* values), not the ones this group starts.
        let (mut tv, mut tvb, mut used) = (port::Cells::new(), Vec::new(), port::Cells::new());
        let (mut aout, mut aidx, mut avals) = (Vec::new(), port::Cells::new(), port::Cells::new());
        let (mut after, mut ab) = (port::Cells::new(), Vec::new());
        {
            let [_, _, _, cdx, cdb, ..] = &mut d.cw;
            animate::am_blocks(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, kt, kf, kd, kb, &mut old.cells, &mut old.b,
                gn, gd, &mut tv, &mut tvb, &mut used, &mut aout, &mut aidx, &mut avals);
            transit::tr_after(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, &mut facts, &mut avals, &mut aout, &mut after, &mut ab);
        }
        let (mut st, mut stb) = (port::Cells::new(), Vec::new());
        if transit::tr_wants_start(&mut facts, &mut snap) == 1 && d.starting_any() {
            let mut saved = Vec::new();
            for s in d.sheets.iter_mut() {
                let mut a = port::Cells::new();
                conds::cd_starting(&mut s.applies, &mut a);
                saved.push(std::mem::replace(&mut s.applies, a));
            }
            let sheets = std::mem::take(&mut d.ablocks);
            self.cascade_pass(d);
            let (mut sp, mut sa, mut sm) = d.pseudo_arenas();
            {
                let [_, _, _, cdx, cdb, ..] = &mut d.cw;
                transit::tr_start(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
                    &mut d.cdt, cdx, cdb, &mut sp, &mut sa, &mut sm, &mut facts, &mut snap, &mut st, &mut stb);
            }
            for (s, a) in d.sheets.iter_mut().zip(saved) { s.applies = a; }
            self.cascade_pass(d);
            d.ablocks = sheets;
            (pb, pa, pm) = d.pseudo_arenas();
        }
        let [_, _, _, cdx, cdb, ..] = &mut d.cw;
        transit::tr_fold(&mut d.style, &mut d.style_index, &mut d.nodes, &mut d.cnames, &mut d.ctext,
            &mut d.cdt, cdx, cdb, &mut pb, &mut pa, &mut pm, &mut old.tx, &mut old.txb, &mut facts, &mut fb,
            &mut snap, &mut sb, &mut after, &mut ab, &mut st, &mut stb, gn, gd, &mut f.tx, &mut f.txb);
        true
    }

    /// The `time` setting's run: the document's animations and transitions
    /// started as its scene starts them (VT-139: no text sniff); a document
    /// with no timeline has its animations start at 0.
    fn time_run(&self, t: &TreeBuilder, prepended: bool) -> AnimRun {
        let at = Time { text: self.cfg.vt_time.clone() };
        let tl = self.cfg.vt_timeline.clone();
        let c = TreeBuilder { nodes: t.nodes.clone(), attrs: t.attrs.clone(), text: t.text.clone(), doc: t.doc,
                              xml: t.xml, quirks: t.quirks, finished: true, src: t.src.clone(), anim: None };
        let sc = self.scene_of(c, &t.src, tl.as_deref(), prepended);
        if !sc.has || !sc.refusal.is_empty() { return base_run(&at.text); }
        let mut g = sc.lock();
        let se = match sc.engine_for(&mut g, &HashMap::new(), FRAME_NONE) {
            Ok(se) => se,
            Err(_) => return base_run(&at.text),
        };
        let count = sc.due(&mut g, &at);
        sc.ledgers_to(&mut g, &se, count);
        sc.run(&mut g, &se, count, &at, 0, false)
    }
}

/// What a frame engine emits: the config's output, a PNG (`render_frame`'s
/// default), or a sequence's raw frames (VT5).
const FRAME_NONE: i32 = 0;
const FRAME_PNG: i32 = 1;
const FRAME_RAW: i32 = 2;

struct SceneEngine {
    e: Engine,
    m: Medium,
    /// The animation ledger after each event count (VT3), folded as frames
    /// and facts documents cascade.
    ledgers: RefCell<HashMap<i32, AnimLedger>>,
    /// The previous state's document at each count's group time, the
    /// transitions' before-change style (VT4, VT-133), until its count's
    /// ledger is kept.
    snaps: RefCell<HashMap<i32, Rc<RefCell<Document>>>>,
}

/// A planned batch of frames (see `Scene::batch`).
pub struct FrameBatch {
    se: Option<Rc<SceneEngine>>,
    plan: Vec<(i32, Vec<usize>)>,
    times: Vec<Time>,
    next: usize,
    /// Where the last frame was taken from and the indices it found there,
    /// for `again` (VT3 splits a count's indices by fingerprint).
    last: Option<(usize, Vec<usize>)>,
}

impl FrameBatch {
    /// Steps back over the last frame, so `next_frame` renders it again: for
    /// the Wasm binding, whose deferring resolver can only fetch what a frame
    /// wanted once the frame has been made without it.
    pub(crate) fn again(&mut self) {
        if let Some((n, indices)) = self.last.take() {
            self.next = n;
            self.plan[n].1 = indices;
        }
    }
}

/// The walk's mutable half, behind the scene's lock: batches run one at a time.
struct SceneInner {
    walk: SceneWalk,
    /// The scene's diagnostics, which a frame whose content ran past its page
    /// extends once (`vt-frame-overflow`, VT-35).
    diags: Vec<Diagnostic>,
    overflowed: bool,
    /// The event counts whose `vt-exit-cut` notes are said (VT4).
    cut_said: Vec<i32>,
    /// By event count, the first the base (count 0); `work` is the walk's
    /// live state, kept across batches (VT-27).
    checkpoints: Vec<SceneState>,
    work: Option<SceneState>,
    engines: HashMap<String, Rc<SceneEngine>>,
    /// `vt-alpha-dropped` has been said (VT5).
    alpha_noted: bool,
    /// `vt-audio-dropped` has been said (VT7).
    audio_noted: bool,
    /// The media log, sources, sessions and pictures (VT6).
    media: SceneMedia,
}

/// A document and its timeline, read once. Batches run one at a time under
/// a lock; a `Scene` holds its engine's configuration, so it is as thread
/// bound as an `Engine` is.
pub struct Scene {
    cfg: Config,
    doc: i32,
    quirks: bool,
    prepended: bool,
    strict: i32,
    has: bool,
    width: i32,
    height: i32,
    refusal: String,
    /// Each event group's count (`vt-group-ends`), ascending (VT3).
    ends: Vec<i32>,
    inner: std::sync::Mutex<SceneInner>,
}

impl Engine {
    /// Reads `source` and its timeline: `timeline`, when `Some`, or the
    /// `<script type="application/nome-timeline+json">` the document carries
    /// (SPEC-VT 2). A timeline with errors still makes a `Scene`:
    /// `diagnostics` says what is wrong, and every render refuses with the
    /// first error (VT-28).
    pub fn scene(&self, source: &str, timeline: Option<&str>) -> std::result::Result<Scene, Error> {
        guarded(|| self.scene_unguarded(source, timeline))
    }

    fn scene_unguarded(&self, source: &str, timeline: Option<&str>) -> Scene {
        let _scope = self.scope();
        let rc = self.registry_comment();
        let t = compile_html(format!("{}{}", rc, source).as_bytes());
        self.scene_of(t, source.as_bytes(), timeline, !rc.is_empty())
    }

    /// A scene of a built, unmorphed tree: `scene`'s, or the `time`
    /// setting's own (VT3).
    fn scene_of(&self, mut t: TreeBuilder, source: &[u8], timeline: Option<&str>, prepended: bool) -> Scene {
        use crate::nome::morph as mf;
        let strict = if self.cfg.vt_strict { 1 } else { 0 };
        let (explicit, has): (&[u8], i32) = match (timeline, &self.cfg.vt_timeline) {
            (Some(x), _) => (x.as_bytes(), 1),
            (None, Some(x)) => (x.as_bytes(), 1),
            _ => (&[], 0),
        };
        let (mut pool, mut loads) = self.cfg.scene_loads(&mut t, explicit, has);
        let doc = t.doc;
        let mut base = SceneState { count: 0, nodes: t.nodes, attrs: t.attrs, text: t.text, org: port::Cells::new(),
                                    undo: port::Cells::new() };
        let (mut diag, mut refusal, mut facts) = (Vec::new(), Vec::new(), port::Cells::new());
        let mut inner = SceneInner { walk: SceneWalk { body: Vec::new(), t: port::Cells::new(), hd: port::Cells::new(),
            cue: port::Cells::new(), order: port::Cells::new(), marks: port::Cells::new() }, diags: Vec::new(),
            overflowed: false, cut_said: Vec::new(), checkpoints: Vec::new(), work: None, engines: HashMap::new(),
            alpha_noted: false, audio_noted: false, media: SceneMedia::default() };
        let w = &mut inner.walk;
        let mut r = mf::vt_prepare(&mut base.nodes, &mut base.attrs, &mut base.text, doc, source,
            explicit, has, &mut pool, &mut loads, &mut diag, &mut refusal, &mut facts, &mut w.body, &mut w.t,
            &mut w.hd, &mut w.marks, &mut w.cue, &mut w.order);
        if r == 0 || r == 1 {
            inner.media.begin(&self.cfg, &mut base.nodes, &mut base.attrs, &mut base.text, doc);
        }
        let (mut width, mut height) = (0, 0);
        let mut checkpoints = Vec::new();
        let mut has_tl = false;
        let mut ends = Vec::new();
        if r == 0 {
            has_tl = true;
            width = port::cells_at(&facts, mf::mf_width());
            height = port::cells_at(&facts, mf::mf_height());
            // THE SCENE'S WARNINGS ARE EVERY EVENT'S (VT-29), so the creation walk
            // applies them all, and keeps a checkpoint every SCENE_EVERY groups.
            let mut w = base.clone_state();
            let mut groups = port::Cells::new();
            mf::vt_group_ends(&mut inner.walk.cue, &mut inner.walk.order, &mut groups);
            for g in 0..port::cells_len(&groups) {
                let to = port::cells_at(&groups, g);
                ends.push(to);
                if !w.record(doc, &mut inner.walk, &mut inner.media, to, strict, &mut diag, &mut refusal) {
                    r = -1;
                    break;
                }
                w.count = to;
                if (g as usize + 1) % SCENE_EVERY == 0 {
                    checkpoints.push(w.clone_state());
                }
            }
        }
        inner.checkpoints.push(base);
        inner.checkpoints.extend(checkpoints);
        let refusal = if r < 0 { String::from_utf8_lossy(&refusal).into_owned() } else { String::new() };
        if width <= 0 || height <= 0 { width = self.cfg.vt_width; height = self.cfg.vt_height; }
        if width <= 0 || height <= 0 { width = 1920; height = 1080; }
        inner.diags = parse_diagnostics(&diag);
        Scene { cfg: self.cfg.clone(), doc, quirks: t.quirks, prepended, strict,
                has: has_tl, width, height, refusal, ends, inner: std::sync::Mutex::new(inner) }
    }
}

impl SceneInner {
    /// Moves the walk to `count` events and answers a copy of the tree.
    fn state_at(&mut self, sc: &Scene, count: i32) -> TreeBuilder {
        // THE NEAREST CHECKPOINT AT OR BEFORE THE TARGET, unless the live state
        // is already nearer (VT-27).
        let mut cp = 0;
        for (i, c) in self.checkpoints.iter().enumerate() {
            if c.count <= count { cp = i; }
        }
        let cp_count = self.checkpoints[cp].count;
        // TAKEN, so a refusal mid-walk leaves no half-applied live state.
        let mut w = match self.work.take() {
            Some(w) if w.count <= count && w.count >= cp_count => w,
            _ => self.checkpoints[cp].clone_state(),
        };
        if w.count < count {
            let (mut diag, mut refusal) = (Vec::new(), Vec::new());
            if !w.apply(sc.doc, &mut self.walk, count, sc.strict, &mut diag, &mut refusal) {
                panic!("{}", String::from_utf8_lossy(&refusal));
            }
            w.count = count;
        }
        let c = w.clone_state();
        self.work = Some(w);
        TreeBuilder { nodes: c.nodes, attrs: c.attrs, text: c.text, doc: sc.doc, xml: false,
                      quirks: sc.quirks, finished: true, src: Vec::new(), anim: None }
    }
}

impl Scene {
    /// Every timeline diagnostic, errors first in file order, and after the
    /// first frame whose content ran past its page, `vt-frame-overflow`.
    pub fn diagnostics(&self) -> Vec<Diagnostic> { self.lock().diags.clone() }

    /// The scene's authored size in CSS px: the timeline's `size`, the
    /// `frame-size` setting, or 1920x1080.
    pub fn size(&self) -> (i32, i32) { (self.width, self.height) }

    fn lock(&self) -> std::sync::MutexGuard<'_, SceneInner> {
        self.inner.lock().unwrap_or_else(|p| p.into_inner())
    }

    fn refused(&self) -> std::result::Result<(), Error> {
        if self.refusal.is_empty() { Ok(()) } else { Err(Error::diagnosed(&self.refusal)) }
    }

    /// The timeline in canonical form (design §6.6), which `nome timeline fmt`
    /// writes; it refuses a timeline with errors.
    pub fn canonical(&self) -> std::result::Result<String, Error> {
        self.refused()?;
        if !self.has { return Err(Error::diagnosed("vt-json: the scene has no timeline")); }
        let (mut b, mut refusal) = (Vec::new(), Vec::new());
        let ok = guarded(|| {
            let g = self.lock();
            crate::nome::morph::vt_canonical(&g.walk.body, &mut b, &mut refusal)
        })?;
        if ok != 1 { return Err(Error::diagnosed(&String::from_utf8_lossy(&refusal))); }
        Ok(String::from_utf8_lossy(&b).into_owned())
    }

    fn due(&self, g: &mut SceneInner, t: &Time) -> i32 {
        crate::nome::morph::vt_due(&mut g.walk.cue, &mut g.walk.order, t.text.as_bytes())
    }

    /// The frame engine for one batch's settings (VT-26): the scene's engine
    /// with those settings, the scene medium (`sk-scene`), the frame's page
    /// and the output scale.
    fn engine_for(&self, g: &mut SceneInner, set: &HashMap<String, String>, format: i32)
        -> std::result::Result<Rc<SceneEngine>, Error> {
        use crate::nome::settings as sk;
        let set = &self.preset_settings(set);
        let mut names: Vec<&String> = set.keys().collect();
        names.sort();
        let mut key = format!("{}", format);
        for n in &names { key.push('\0'); key.push_str(n); key.push('\0'); key.push_str(&set[*n]); }
        if let Some(se) = g.engines.get(&key) { return Ok(se.clone()); }
        let mut c = self.cfg.clone();
        c.packs_answer = None;
        if format == FRAME_PNG { c.put_setting(sk::sk_output_format(), 1); }
        for n in &names { c.setting_unchecked(n, &set[*n]); }
        // A SEQUENCE'S FRAMES ARE RAW PIXELS (VT-164), whatever output-format says.
        if format == FRAME_RAW { c.put_setting(sk::sk_output_format(), crate::nome::emitfile::ef_frame_format()); }
        // A FRAME'S TREE IS MORPHED BY THE SCENE, never again by `time`.
        c.vt_time = String::new();
        if !c.vt_scale.is_empty() {
            let mut refusal = Vec::new();
            let dpi = crate::nome::morph::vt_output_dpi(c.vt_scale.as_bytes(), self.width, self.height, &mut refusal);
            if dpi < 0 { return Err(Error::diagnosed(&String::from_utf8_lossy(&refusal))); }
            c.put_setting(sk::sk_raster_dpi(), dpi);
        }
        c.put_setting(sk::sk_scene(), 1);
        c.sheets.push((format!("@page{{size:{}px {}px;margin:0}}", self.width, self.height), 0));
        let se = Rc::new(SceneEngine { e: Engine::new(&c),
            m: Medium { inline: self.width * 64, first_room: self.height * 64, next_room: self.height * 64,
                        mode: 0, dir: 0 }, ledgers: RefCell::new(HashMap::new()),
            snaps: RefCell::new(HashMap::new()) });
        g.engines.insert(key, se.clone());
        Ok(se)
    }

    /// The morphed document at `t`, expanded and resolved under the scene
    /// medium: for inspection, or `project` and `emit` for a PDF of frame `t`.
    pub fn state_at(&self, t: &Time) -> std::result::Result<Document, Error> {
        self.refused()?;
        guarded(|| {
            let mut g = self.lock();
            let se = self.engine_for(&mut g, &HashMap::new(), FRAME_NONE)?;
            let count = self.due(&mut g, t);
            let _scope = se.e.scope();
            loop {
                let mut tb = g.state_at(self, count);
                let fixed = dom::node_count(&mut tb.nodes);
                tb.anim = Some(self.run(&mut g, &se, count, t, fixed, false));
                let mut d = se.e.expand_built_with(tb, self.prepended, GenMemo::default());
                if d.anim.as_ref().map_or(false, |r| r.missing) {
                    self.satisfy(&mut g, &se, count, &d);
                    continue;
                }
                self.keep(&se, count, &d);
                self.note_cuts(&mut g, count, &d);
                d.resolve_unguarded(&se.e);
                let g = &mut *g;
                g.media.setup(&self.cfg, &mut g.diags);
                let rows = g.media.rows(t, se.frame_dpi());
                g.media.attach(&self.cfg, &mut d, &rows);
                return Ok(d);
            }
        })?
    }

    /// Frame `t`: page 1 of the state at `t` on the frame medium. `settings`
    /// are ordinary setting names and values (`output-format` png, the
    /// default, svg or pdf; `output-scale`; `raster-dpi`; ...), the same
    /// names `Config::setting` takes.
    pub fn render_frame(&self, t: &Time, settings: &HashMap<String, String>) -> std::result::Result<Vec<u8>, Error> {
        let mut frame = Vec::new();
        self.render_frames(std::slice::from_ref(t), settings, |_, f| { frame = f.to_vec(); false })?;
        Ok(frame)
    }

    /// Renders every time in `times` (any order, repeats allowed) with one
    /// settings record, and gives each frame to `each` as it finishes, with
    /// its index in `times`; `each` answering true cancels the rest (the
    /// callback-cancels pattern of `Packs`). The first time requested is
    /// rendered first, then the rest in time order, walking the scene forward
    /// once; times with the same state share one frame. The scene keeps its
    /// checkpoints and its live state for the next batch (VT-27).
    pub fn render_frames<F>(&self, times: &[Time], settings: &HashMap<String, String>, mut each: F)
        -> std::result::Result<(), Error>
    where F: FnMut(usize, &[u8]) -> bool {
        let mut batch = self.batch(times, settings)?;
        while let Some((indices, frame)) = self.next_frame(&mut batch)? {
            for i in indices {
                if each(i, &frame) { return Ok(()); }
            }
        }
        Ok(())
    }

    /// A batch planned but not yet rendered: `render_frames` is this and
    /// `next_frame` in a loop, for a host that cannot be called back into
    /// (the Wasm binding steps it). Dropping a batch cancels the rest.
    pub fn batch(&self, times: &[Time], settings: &HashMap<String, String>)
        -> std::result::Result<FrameBatch, Error> {
        self.refused()?;
        if times.iter().any(|t| t.text.is_empty()) {
            return Err(Error::diagnosed("vt-time: a zero Time is not a time; make one with Time::parse"));
        }
        guarded(|| {
            let mut g = self.lock();
            if times.is_empty() {
                return Ok(FrameBatch { se: None, plan: Vec::new(), times: Vec::new(), next: 0, last: None });
            }
            let se = self.engine_for(&mut g, settings, FRAME_PNG)?;
            {
                let _scope = se.e.scope();
                let g = &mut *g;
                g.media.setup(&self.cfg, &mut g.diags);
            }
            let mut by_count: HashMap<i32, Vec<usize>> = HashMap::new();
            let mut counts: Vec<i32> = Vec::new();
            for (i, t) in times.iter().enumerate() {
                let c = self.due(&mut g, t);
                if !by_count.contains_key(&c) { counts.push(c); }
                by_count.entry(c).or_default().push(i);
            }
            let first = counts[0];
            let mut rest: Vec<i32> = counts[1..].to_vec();
            rest.sort();
            let plan = std::iter::once(first).chain(rest)
                .map(|c| (c, by_count.remove(&c).unwrap_or_default())).collect();
            Ok(FrameBatch { se: Some(se), plan, times: times.to_vec(), next: 0, last: None })
        })?
    }

    /// The batch's next frame and the indices (into its `times`) that share
    /// it, or `None` when it is done.
    pub fn next_frame(&self, b: &mut FrameBatch)
        -> std::result::Result<Option<(Vec<usize>, Vec<u8>)>, Error> {
        self.refused()?;
        guarded(|| {
            if b.next >= b.plan.len() { return None; }
            let se = b.se.clone()?;
            let mut g = self.lock();
            let (count, mut indices) = (b.plan[b.next].0, b.plan[b.next].1.clone());
            b.last = Some((b.next, indices.clone()));
            let at = b.times[indices[0]].clone();
            let dpi = se.frame_dpi();
            let rows = g.media.rows(&at, dpi);
            let frame = self.frame(&mut g, &se, count, &at, &rows);
            // TWO TIMES SHARE A FRAME when their states are the same and so
            // is every animation's phase, iteration and progress (VT3,
            // VT-128), AND EVERY PICTURE'S: the media rows (VT6) end the
            // print, so two times of one group share a frame only when each
            // video shows the same picture. The rest of the count's times
            // stay planned.
            let mut ledger = se.ledgers.borrow().get(&count).cloned();
            let mut print = |g: &mut SceneInner, t: &Time| {
                let mut out = port::Cells::new();
                if let Some(l) = ledger.as_mut() {
                    let (tn, td) = time_rational(&t.text);
                    transit::tr_print(&mut l.cells, &mut l.tx, tn, td, &mut out);
                }
                let r = g.media.rows(t, dpi);
                port::cells_append(&mut out, &r, 0, port::cells_len(&r));
                out
            };
            let mut first = print(&mut g, &at);
            let (mut same, mut rest) = (Vec::new(), Vec::new());
            for i in indices {
                let mut p = print(&mut g, &b.times[i]);
                if animate::am_same(&mut first, &mut p) == 1 { same.push(i); } else { rest.push(i); }
            }
            if !rest.is_empty() {
                b.plan[b.next].1 = rest;
                return Some((same, frame));
            }
            indices = same;
            b.next += 1;
            Some((indices, frame))
        })
    }

    /// The event count of the group before `count`'s: -1 for the base
    /// document (count 0), 0 for the first group.
    fn prev_count(&self, count: i32) -> i32 {
        if count <= 0 { return -1; }
        let mut prev = 0;
        for &c in &self.ends { if c < count { prev = c; } }
        prev
    }

    /// The animation run of the state at `count` rendered at `at` (VT3).
    fn run(&self, g: &mut SceneInner, se: &SceneEngine, count: i32, at: &Time, fixed: i32, facts: bool) -> AnimRun {
        use crate::nome::vtime;
        let (tn, td) = time_rational(&at.text);
        let mut gt = port::Cells::new();
        crate::nome::morph::vt_group_time(&mut g.walk.cue, &mut g.walk.order, count, &mut gt);
        let mut r = AnimRun::at(tn, td, fixed, vtime::vt_num(&mut gt, 0), vtime::vt_den(&mut gt, 0), facts);
        if !facts {
            r.use_ = se.ledgers.borrow().get(&count).cloned();
        }
        if r.use_.is_none() {
            let prev = self.prev_count(count);
            if prev >= 0 {
                r.prev = se.ledgers.borrow().get(&prev).cloned();
                r.want = r.prev.is_none();
            }
            r.snap = se.snaps.borrow().get(&count).cloned();
        }
        r
    }

    /// Records the ledger `d`'s cascade folded for `count`.
    fn keep(&self, se: &SceneEngine, count: i32, d: &Document) {
        if let Some(l) = d.anim.as_ref().and_then(|r| r.folded.clone()) {
            se.ledgers.borrow_mut().insert(count, l);
            se.snaps.borrow_mut().remove(&count);
        }
    }

    /// Says, once a count, the group's `remove` cues that ended a running
    /// animation or transition (`vt-exit-cut`, VT-142).
    fn note_cuts(&self, g: &mut SceneInner, count: i32, d: &Document) {
        if d.anim.as_ref().map_or(0, |r| r.cuts) == 0 || g.cut_said.contains(&count) { return; }
        g.cut_said.push(count);
        let mut line = Vec::new();
        let w = &mut g.walk;
        crate::nome::morph::vt_exit_cut(&mut w.body, &mut w.t, &mut w.hd, &mut w.cue, &mut w.order,
            self.prev_count(count), count, &mut line);
        g.diags.extend(parse_diagnostics(&line));
    }

    /// Makes what a run found missing (VT4): the previous group's ledger,
    /// or the previous state's document at the group's time.
    fn satisfy(&self, g: &mut SceneInner, se: &SceneEngine, count: i32, d: &Document) {
        let (want, need) = d.anim.as_ref().map_or((false, false), |r| (r.want, r.need_snap));
        if want { self.ledgers_to(g, se, self.prev_count(count)); }
        if need { self.snapshot(g, se, count); }
    }

    /// The previous state's document at `count`'s group time, its animations
    /// and transitions evaluated there: the before-change style of `count`'s
    /// transitions (css-transitions-1 3).
    fn snapshot(&self, g: &mut SceneInner, se: &SceneEngine, count: i32) {
        use crate::nome::vtime;
        let prev = self.prev_count(count);
        self.ledgers_to(g, se, prev);
        let mut gt = port::Cells::new();
        crate::nome::morph::vt_group_time(&mut g.walk.cue, &mut g.walk.order, count, &mut gt);
        let mut tb = g.state_at(self, prev);
        let fixed = dom::node_count(&mut tb.nodes);
        let mut r = AnimRun::at(vtime::vt_num(&mut gt, 0), vtime::vt_den(&mut gt, 0), fixed, 0, 1, false);
        r.use_ = se.ledgers.borrow().get(&prev).cloned();
        tb.anim = Some(r);
        let e = &se.e;
        let _scope = e.scope();
        let d = e.expand_built_with(tb, self.prepended, GenMemo::default());
        se.snaps.borrow_mut().insert(count, Rc::new(RefCell::new(d)));
    }

    /// Folds every group's ledger up to `count` that no frame has: each
    /// state cascaded for its facts alone, in event order.
    fn ledgers_to(&self, g: &mut SceneInner, se: &SceneEngine, count: i32) {
        let mut chain = Vec::new();
        let mut c = count;
        while c >= 0 && !se.ledgers.borrow().contains_key(&c) {
            chain.push(c);
            c = self.prev_count(c);
        }
        let mut k = chain.len();
        while k > 0 {
            let c = chain[k - 1];
            let mut tb = g.state_at(self, c);
            let fixed = dom::node_count(&mut tb.nodes);
            tb.anim = Some(self.run(g, se, c, &Time { text: "0s".to_string() }, fixed, true));
            let e = &se.e;
            let d = {
                let _scope = e.scope();
                e.expand_built_with(tb, self.prepended, GenMemo::default())
            };
            self.keep(se, c, &d);
            if d.anim.as_ref().map_or(false, |r| r.need_snap) {
                // THE TRANSITIONS' BEFORE-CHANGE STYLE, then the fold again.
                self.snapshot(g, se, c);
                continue;
            }
            self.note_cuts(g, c, &d);
            // A STATE THAT NEITHER ANIMATES NOR TRANSITIONS folds nothing:
            // its ledger is empty.
            se.ledgers.borrow_mut().entry(c).or_insert_with(AnimLedger::empty);
            k -= 1;
        }
    }

    fn frame(&self, g: &mut SceneInner, se: &SceneEngine, count: i32, at: &Time, rows: &port::Cells) -> Vec<u8> {
        let e = &se.e;
        let _scope = e.scope();
        let mut d = loop {
            let mut tb = g.state_at(self, count);
            let fixed = dom::node_count(&mut tb.nodes);
            tb.anim = Some(self.run(g, se, count, at, fixed, false));
            let d = e.expand_built_with(tb, self.prepended, GenMemo::default());
            if d.anim.as_ref().map_or(false, |r| r.missing) {
                self.satisfy(g, se, count, &d);
                continue;
            }
            self.keep(se, count, &d);
            self.note_cuts(g, count, &d);
            break d;
        };
        d.render_owned = true;
        d.resolve_unguarded(e);
        g.media.attach(&self.cfg, &mut d, rows);
        let mut p = e.project_unguarded(&mut d, se.m);
        let out = e.emit_unguarded(&mut p, &mut d);
        let n = crate::nome::morph::vt_page_one(&out) as usize;
        if n < out.len() && !g.overflowed {
            g.overflowed = true;
            let mut line = Vec::new();
            crate::nome::morph::vt_overflow(at.text.as_bytes(), &mut line);
            g.diags.extend(parse_diagnostics(&line));
        }
        out[..n].to_vec()
    }
}

impl Engine {
    /// `expand_with` over a built tree (what a scene's frame is): stage 0 on
    /// `t`, the fixpoint, then settled. The registry comment is already in a
    /// scene's tree when `prepended`.
    fn expand_built_with(&self, t: TreeBuilder, prepended: bool, memo: GenMemo) -> Document {
        let _scope = self.scope();
        let _stage_clock = StageClock::start();
        let mut d = self.parse_built(t, prepended, false);
        d.gens = memo;
        d.gens.at = 0;
        {
            let mut guard = ReleaseGuard { d: &mut d };
            self.run_fixpoint(guard.d);
        }
        self.settle_as(&mut d, false);
        d
    }
}

impl Config {
    fn put_setting(&mut self, kind: i32, v: i32) {
        self.settings.retain(|(k, _)| *k != kind);
        self.settings.push((kind, v));
    }

    /// Takes the scene settings (VT1); false for any other name. Every value
    /// is checked by kin's reader, and a refusal is the config's error like
    /// any setting's.
    fn scene_setting(&mut self, name: &str, value: &str) -> bool {
        match name {
            "time" => {
                let mut out = Vec::new();
                if crate::nome::morph::vt_time_text(value.as_bytes(), &mut out) != 1 {
                    panic!("{}", String::from_utf8_lossy(&out));
                }
                self.vt_time = String::from_utf8_lossy(&out).into_owned();
                self.put_setting(crate::nome::settings::sk_scene(), 1);
            }
            "strict-timeline" => {
                if value != "on" && value != "off" {
                    panic!("`{}` is not a strict-timeline setting nome knows. Say one of: on, off.", value);
                }
                self.vt_strict = value == "on";
            }
            "frame-size" => {
                let parsed = value.split_once('x').and_then(|(w, h)| Some((w.parse::<i32>().ok()?, h.parse::<i32>().ok()?)));
                match parsed {
                    Some((w, h)) if (1..=16384).contains(&w) && (1..=16384).contains(&h) => {
                        self.vt_width = w;
                        self.vt_height = h;
                    }
                    _ => panic!("`{}` is not a frame-size nome takes: say WxH in CSS px, each 1 to 16384.", value),
                }
            }
            "output-scale" => {
                let mut refusal = Vec::new();
                // CHECKED HERE AGAINST NO SCENE (a 96 by 96 one) for its form; the
                // aspect is checked when a scene renders with it.
                if crate::nome::morph::vt_output_dpi(value.as_bytes(), 96, 96, &mut refusal) < 0 && !value.contains('x') {
                    panic!("{}", String::from_utf8_lossy(&refusal));
                }
                self.vt_scale = value.to_string();
            }
            _ => return false,
        }
        true
    }

    /// The `time` setting's morph of a built tree (VT-22): the document's own
    /// timeline at `vt_time`, before stage 0. A tree with no timeline is left
    /// alone; a refusal panics with its `name: message`.
    fn morph_for(&self, t: &mut TreeBuilder) {
        if self.vt_time.is_empty() { return; }
        let strict = if self.vt_strict { 1 } else { 0 };
        let (explicit, has): (&[u8], i32) = match &self.vt_timeline {
            Some(x) => (x.as_bytes(), 1),
            None => (&[], 0),
        };
        let (mut diag, mut refusal, mut facts, mut org) = (Vec::new(), Vec::new(), port::Cells::new(), port::Cells::new());
        let (mut pool, mut loads) = self.scene_loads(t, explicit, has);
        if crate::nome::morph::vt_morph(&mut t.nodes, &mut t.attrs, &mut t.text, t.doc, &t.src, explicit, has,
            &mut pool, &mut loads, self.vt_time.as_bytes(), strict, &mut diag, &mut refusal, &mut facts,
            &mut org) < 0 {
            panic!("{}", String::from_utf8_lossy(&refusal));
        }
    }
}

// ------------------------------------------------------------ VT5: sequences and the Encoder port
//
// SPEC-VT 5, design §7 (VT-160..VT-166). A sequence is the frames at start +
// i*D/N whose times are before the range's end, over exact rational time
// (`nome.vtseq`). It is planned first -- each frame's event count and
// animation fingerprint (VT-128) say which consecutive frames are one
// picture -- so the encoder knows the picture count when it opens and each
// picture is drawn once, as the next frame of one chain whose frames after
// the first redraw only what changed (VT-105, VT-164). The Rust host draws
// serially (its engine is thread bound) and hands each picture to the
// encoder as it is made, so a sequence is never held whole.

/// A frame sequence: `range` is `A..B` (times, `f` frames or marks; either
/// end may be left out; empty is the whole scene, which needs a duration)
/// and `fps` the rate (`30`, `24000/1001`, `29.97`; empty is the
/// timeline's, else 30).
#[derive(Clone, Debug, Default)]
pub struct Sequence { pub range: String, pub fps: String }

/// The pixel record a sequence's frames are in (VT-55, `nome.vtenc`):
/// `rgba8` (premultiplied, the default) or `rgba8-straight`.
#[derive(Clone, Debug, PartialEq, Eq, Default)]
pub struct FrameFormat {
    pub name: String,
    pub layout: String,
    pub sample: String,
    pub depth: i32,
    pub alpha: String,
    pub primaries: String,
    pub transfer: String,
    pub reference_white: i32,
    pub peak: i32,
}

/// What an encoder takes: frame format names, best first, whether it keeps
/// alpha (false: a frame with transparency adds `vt-alpha-dropped`) and
/// whether it takes audio (false: a scene with sound adds
/// `vt-audio-dropped`, once, and the plan's sources carry no bytes).
#[derive(Clone, Debug)]
pub struct EncoderCapabilities { pub formats: Vec<String>, pub alpha: bool, pub audio: bool }

/// A sequence's sound (SPEC-VT 4, design §4.5, VT-200..): nome mixes
/// nothing, so this is what the encoder mixes. Segments are maximal stretches
/// of one media element playing one source at one rate, volume and muted
/// state, clipped to the sequence; a volume or rate change is a new segment.
/// Times are exact; `at`, `length`, `from` and `to` are sample indices at
/// `rate` by one absolute mapping, s(t) = floor(t*rate + 1/2). `samples` is
/// the output's length. `json` is the plan as `nome.vtaudio` writes it, the
/// same bytes on every host (the CLI's `{audio}` file).
#[derive(Clone, Debug, Default)]
pub struct AudioPlan {
    pub rate: u32,
    pub channels: u32,
    pub layout: String,
    pub start: Time,
    pub duration: Time,
    pub samples: i64,
    pub sources: Vec<AudioSource>,
    pub segments: Vec<AudioSegment>,
    pub json: String,
}

/// One source the segments play: its URL (no fragment), the file name the
/// plan gives it (`source-0.wav`) and its bytes as the Resource port loaded
/// them -- `None` unless the encoder takes audio.
#[derive(Clone, Debug, Default)]
pub struct AudioSource { pub url: String, pub file: String, pub blob: Option<Vec<u8>> }

/// One stretch of sound: media element `element` (the scene's media elements
/// numbered first seen first; `tag` `video` or `audio`, `id` its id
/// attribute) plays `sources[source]` from media time `in_` to `out` while
/// the timeline runs from `start` to `end`, at `rate` (an exact decimal) and
/// `gain` (the volume). A `muted` segment is silent: it is in the plan for
/// editors, and a mixer plays none of it. `at` and `length` place it in the
/// output, `from` and `to` its media, in samples at the plan's rate.
#[derive(Clone, Debug, Default)]
pub struct AudioSegment {
    pub element: usize,
    pub tag: String,
    pub id: String,
    pub source: usize,
    pub muted: bool,
    pub start: Time,
    pub end: Time,
    pub in_: Time,
    pub out: Time,
    pub rate: String,
    pub gain: String,
    pub at: i64,
    pub length: i64,
    pub from: i64,
    pub to: i64,
}

/// What an encoder is opened with.
#[derive(Clone, Debug)]
pub struct StreamInfo {
    pub width: u32,
    pub height: u32,
    /// The rate as an exact `N/D`.
    pub fps: String,
    pub start: Time,
    pub duration: Time,
    /// Sequence frames, and the Frame calls that carry them.
    pub frames: usize,
    pub pictures: usize,
    pub dpi: i32,
    pub format: FrameFormat,
    pub audio: AudioPlan,
}

/// One picture: it shows sequence frames `index` to `index + span - 1`, the
/// first at `time`. `damage`, when some, lists the regions outside which the
/// pixels are the previous picture's (empty: the same picture); a hint that
/// never changes what the pixels are.
pub struct Picture<'a> {
    pub index: usize,
    pub span: usize,
    pub time: Time,
    pub width: u32,
    pub height: u32,
    pub pixels: &'a [u8],
    pub damage: Option<&'a [RasterRect]>,
}

/// Makes a file of a frame sequence. Errors fail the encode with
/// `encoder-failed`; nome never retries.
pub trait Encoder {
    fn name(&self) -> String;
    fn capabilities(&self) -> EncoderCapabilities;
    fn open(&self, info: &StreamInfo, out: &mut dyn std::io::Write)
        -> std::result::Result<Box<dyn EncoderSession>, String>;
}

/// One stream: `frame` once a picture, in order, then `finish` once,
/// answering the bytes written. A call that blocks holds the sequence back.
pub trait EncoderSession {
    fn frame(&mut self, f: &Picture<'_>, out: &mut dyn std::io::Write) -> std::result::Result<(), String>;
    fn finish(&mut self, out: &mut dyn std::io::Write) -> std::result::Result<u64, String>;
    /// One sentence about the stream. Ignored by default.
    fn notice(&mut self, _sentence: &str) {}
}

/// One of nome's kin encoders: `gif`, `apng` or `png` (one PNG datastream a
/// sequence frame).
pub struct BuiltinEncoder { name: String, kind: i32 }

impl BuiltinEncoder {
    pub fn new(name: &str) -> std::result::Result<BuiltinEncoder, Error> {
        let kind = crate::nome::vtenc::ve_kind(name.as_bytes());
        if kind < 0 {
            return Err(Error::config(&format!("`{name}` is not a built-in encoder nome knows. Say one of: gif, apng, png.")));
        }
        Ok(BuiltinEncoder { name: name.to_string(), kind })
    }
}

struct BuiltinSession { kind: i32, st: port::Cells, out: port::Cells, written: u64, buf: Vec<u8> }

impl BuiltinSession {
    fn flush(&mut self, w: &mut dyn std::io::Write) -> std::result::Result<(), String> {
        self.buf.clear();
        let n = port::cells_len(&self.out);
        for i in 0..n { self.buf.push(port::cells_at(&self.out, i) as u8); }
        w.write_all(&self.buf).map_err(|e| e.to_string())?;
        self.written += self.buf.len() as u64;
        Ok(())
    }
}

fn rate_terms(fps: &str) -> (i32, i32) {
    match fps.split_once('/') {
        Some((n, d)) => (n.parse().unwrap_or(0), d.parse().unwrap_or(1)),
        None => (fps.parse().unwrap_or(0), 1),
    }
}

fn damage_cells(d: Option<&[RasterRect]>) -> port::Cells {
    let mut c = port::Cells::new();
    match d {
        None => { port::cells_push(&mut c, -1); }
        Some(d) => {
            port::cells_push(&mut c, d.len() as i32);
            for r in d { for v in [r.x0, r.y0, r.x1, r.y1] { port::cells_push(&mut c, v); } }
        }
    }
    c
}

impl Encoder for BuiltinEncoder {
    fn name(&self) -> String { self.name.clone() }
    fn capabilities(&self) -> EncoderCapabilities {
        EncoderCapabilities { formats: vec!["rgba8".into()], alpha: self.kind != crate::nome::vtenc::ve_gif(), audio: false }
    }
    fn open(&self, info: &StreamInfo, out: &mut dyn std::io::Write)
        -> std::result::Result<Box<dyn EncoderSession>, String> {
        let mut s = BuiltinSession { kind: self.kind, st: port::Cells::new(), out: port::Cells::new(), written: 0, buf: Vec::new() };
        let (n, d) = rate_terms(&info.fps);
        let mut refusal = Vec::new();
        if crate::nome::vtenc::ve_open(self.kind, &mut s.st, info.width as i32, info.height as i32, n, d,
            info.pictures as i32, info.dpi, &mut s.out, &mut refusal) != 0 {
            return Err(String::from_utf8_lossy(&refusal).into_owned());
        }
        s.flush(out)?;
        Ok(Box::new(s))
    }
}

impl EncoderSession for BuiltinSession {
    fn frame(&mut self, f: &Picture<'_>, out: &mut dyn std::io::Write) -> std::result::Result<(), String> {
        let mut damage = damage_cells(f.damage);
        let mut refusal = Vec::new();
        if crate::nome::vtenc::ve_frame(self.kind, &mut self.st, f.index as i32, f.span as i32, f.pixels,
            &mut damage, &mut self.out, &mut refusal) != 0 {
            return Err(String::from_utf8_lossy(&refusal).into_owned());
        }
        self.flush(out)
    }
    fn finish(&mut self, out: &mut dyn std::io::Write) -> std::result::Result<u64, String> {
        let mut refusal = Vec::new();
        if crate::nome::vtenc::ve_finish(self.kind, &mut self.st, &mut self.out, &mut refusal) != 0 {
            return Err(String::from_utf8_lossy(&refusal).into_owned());
        }
        self.flush(out)?;
        Ok(self.written)
    }
}

fn frame_format(name: &str) -> Option<FrameFormat> {
    let mut out = Vec::new();
    if crate::nome::vtenc::ve_format(name.as_bytes(), &mut out) != 1 { return None; }
    let text = String::from_utf8_lossy(&out).into_owned();
    let w: Vec<&str> = text.split_whitespace().collect();
    Some(FrameFormat { name: name.into(), layout: w[0].into(), sample: w[1].into(), depth: w[2].parse().unwrap_or(8),
        alpha: w[3].into(), primaries: w[4].into(), transfer: w[5].into(),
        reference_white: w[6].parse().unwrap_or(203), peak: w[7].parse().unwrap_or(0) })
}

/// A drawn picture: its index, span and time, its pixels (premultiplied
/// RGBA8) and damage.
type Drawn = (usize, usize, Time, Vec<u8>, Option<Vec<RasterRect>>);

/// A sequence planned but not yet drawn (`Scene::sequence`): the stream
/// information and, picture by picture, `next_picture`.
///
/// VT-172: THE PICTURES ARE DRAWN A STEP AT A TIME, one picture a chain.
/// A step lowers its pictures on the calling thread (the engine is the
/// thread's), each inside a chain that DEFERS, so the emission hands the
/// lowered frame over (`frame-job-keep`) instead of drawing it; then the
/// chains draw their frames through the engine's executor at once
/// (`ef-frame-draw`, a unit a chain), each as the next frame of its own
/// history. Chain j draws pictures j, j+n, j+2n, ... of n chains, so it
/// redraws what changed over n frames; at one chain that is the picture
/// before. The bytes are the same at every chain count.
pub struct SequencePlan {
    se: Rc<SceneEngine>,
    info: StreamInfo,
    pictures: Vec<(usize, usize, i32, Time, port::Cells)>,
    next: usize,
    chains: Vec<port::FrameHistory>,
    ready: std::collections::VecDeque<Drawn>,
    /// The backend's session for the whole sequence (VT-104), closed with
    /// the plan.
    run: Option<std::sync::Arc<port::RasterRun>>,
}

impl SequencePlan {
    /// What the encoder is opened with.
    pub fn info(&self) -> &StreamInfo { &self.info }

    /// Steps back over the last picture, so `next_picture` draws it again
    /// (the Wasm binding's deferring resolver, as `FrameBatch::again`), on a
    /// fresh chain: the redrawn frame must not follow its own first draw.
    /// The Wasm module's plan has one chain, so the last picture is the
    /// last step's.
    pub(crate) fn again(&mut self) {
        if self.next > 0 {
            self.next -= 1;
            self.ready.clear();
            let n = self.chains.len() as u64;
            for h in self.chains.iter_mut() {
                let mut fresh = port::FrameHistory::new(h.surface + n);
                fresh.defer = true;
                *h = fresh;
            }
        }
    }
}

impl Drop for SequencePlan {
    fn drop(&mut self) {
        if let Some(r) = &self.run { r.close(); }
    }
}

impl Scene {
    /// Plans `seq` under `settings` for an encoder taking `formats`; `audio`
    /// is whether it takes audio (the plan's sources loaded; `Some(false)`
    /// says `vt-audio-dropped` when the scene has sound), `None` for no
    /// encoder at all (`frames`).
    pub fn sequence(&self, seq: &Sequence, settings: &HashMap<String, String>, formats: &[String], audio: Option<bool>)
        -> std::result::Result<SequencePlan, Error> {
        self.refused()?;
        guarded(|| {
            let mut g = self.lock();
            // THE ENGINE FIRST: its limits (`frames`) are in force only in
            // its scope.
            let se = match self.engine_for(&mut g, settings, FRAME_RAW) { Ok(se) => se, Err(e) => std::panic::panic_any(e) };
            let _scope = se.e.scope();
            {
                let g = &mut *g;
                g.media.setup(&self.cfg, &mut g.diags);
            }
            let (mut plan, mut refusal) = (port::Cells::new(), Vec::new());
            let count = {
                let w = &mut g.walk;
                crate::nome::vtseq::vs_plan(seq.range.as_bytes(), seq.fps.as_bytes(), &w.body, &mut w.t, &mut w.hd,
                    &mut w.marks, &mut w.cue, &mut w.order, &mut plan, &mut refusal)
            };
            if count < 0 { panic!("{}", String::from_utf8_lossy(&refusal)); }
            let format = formats.iter().find_map(|f| frame_format(f)).unwrap_or_else(|| panic!(
                "encoder-format: the encoder takes none of the frame formats nome makes ({formats:?}); nome makes rgba8 and rgba8-straight"));
            let dpi = match se.e.cfg.settings.iter().find(|(k, _)| *k == crate::nome::settings::sk_raster_dpi()) {
                Some((_, v)) => *v,
                None => 96,
            };
            let (w, h) = (crate::nome::vtseq::vs_raster_size(self.width, dpi), crate::nome::vtseq::vs_raster_size(self.height, dpi));
            // THE PLAN: every frame's count and fingerprint (its media rows
            // too, VT6), pictures by runs.
            let mut pictures: Vec<(usize, usize, i32, Time, port::Cells)> = Vec::new();
            let mut last = port::Cells::new();
            for i in 0..count {
                let mut text = Vec::new();
                if crate::nome::vtseq::vs_time(&mut plan, i, &mut text) != 1 {
                    panic!("vt-range: a frame of the range is past the times nome holds exactly");
                }
                let t = Time { text: String::from_utf8_lossy(&text).into_owned() };
                let c = self.due(&mut g, &t);
                if !se.ledgers.borrow().contains_key(&c) { self.ledgers_to(&mut g, &se, c); }
                let mut print = port::Cells::new();
                let (tn, td) = time_rational(&t.text);
                {
                    let mut l = se.ledgers.borrow_mut();
                    let l = l.get_mut(&c).expect("a planned ledger");
                    transit::tr_print(&mut l.cells, &mut l.tx, tn, td, &mut print);
                }
                let rows = g.media.rows(&t, dpi);
                port::cells_append(&mut print, &rows, 0, port::cells_len(&rows));
                if let Some(p) = pictures.last_mut() {
                    if p.2 == c && animate::am_same(&mut last, &mut print) == 1 { p.1 += 1; continue; }
                }
                pictures.push((i as usize, 1, c, t, rows));
                last = print;
            }
            let (sound, mut cells) = g.audio_plan(&self.cfg, &mut plan, audio == Some(true));
            if audio == Some(false) { g.audio_dropped(&mut cells); }
            let (mut rate, mut start, mut length) = (Vec::new(), Vec::new(), Vec::new());
            crate::nome::vtseq::vs_rate_text(&mut plan, &mut rate);
            crate::nome::vtseq::vs_start_text(&mut plan, &mut start);
            crate::nome::vtseq::vs_duration_text(&mut plan, &mut length);
            let text = |b: Vec<u8>| Time { text: String::from_utf8_lossy(&b).into_owned() };
            let info = StreamInfo { width: w as u32, height: h as u32, fps: String::from_utf8_lossy(&rate).into_owned(),
                start: text(start), duration: text(length), frames: count as usize, pictures: pictures.len(), dpi,
                format, audio: sound };
            // THE CHAINS: one when the config is serial, else a window's
            // worth (`vs-window`: `frame-window-bytes` over the frame's
            // size, at most 16) up to the machine's parallelism.
            let window = crate::nome::vtseq::vs_window(w, h).max(1) as usize;
            let chains = if port::THREADS_AVAILABLE && (se.e.cfg.executor.is_some() || port::tasks_parallel()) {
                window.min(std::thread::available_parallelism().map(|p| p.get()).unwrap_or(1))
            } else { 1 };
            let chains = (0..chains).map(|j| {
                let mut h = port::FrameHistory::new(j as u64 + 1);
                h.defer = true;
                h
            }).collect();
            drop(_scope);
            let run = port::raster_run(&se.e.cfg.raster);
            SequencePlan { se, info, pictures, next: 0, chains, ready: std::collections::VecDeque::new(), run }
        })
    }

    /// The plan's next picture, drawn, or None when it is done: the picture's
    /// index, span and time, its pixels (premultiplied RGBA8) and damage.
    pub fn next_picture(&self, p: &mut SequencePlan)
        -> std::result::Result<Option<(usize, usize, Time, Vec<u8>, Option<Vec<RasterRect>>)>, Error> {
        self.refused()?;
        if let Some(d) = p.ready.pop_front() { return Ok(Some(d)); }
        if p.next >= p.pictures.len() { return Ok(None); }
        guarded(|| self.sequence_step(p))?;
        Ok(p.ready.pop_front())
    }

    /// One step of `p` (see `SequencePlan`): a picture a chain, lowered here
    /// and drawn by the executor, into `p.ready` in index order.
    fn sequence_step(&self, p: &mut SequencePlan) {
        let units = p.chains.len().min(p.pictures.len() - p.next);
        let se = p.se.clone();
        let e = &se.e;
        let _scope = e.scope_kept(p.run.as_ref());
        let mut jobs: Vec<std::sync::Mutex<(port::FrameJob, Vec<std::borrow::Cow<'static, [u8]>>)>> = Vec::with_capacity(units);
        {
            let mut g = self.lock();
            for k in 0..units {
                let (_, _, count, at, rows) = p.pictures[p.next + k].clone();
                let h = &mut p.chains[k];
                h.frame += 1;
                let _history = port::HistoryScope::enter(h);
                let mut tb = g.state_at(self, count);
                let fixed = dom::node_count(&mut tb.nodes);
                tb.anim = Some(self.run(&mut g, &se, count, &at, fixed, false));
                let mut d = e.expand_built_with(tb, self.prepended, GenMemo::default());
                if d.anim.as_ref().map_or(false, |r| r.missing) {
                    panic!("internal: a sequence frame's animation ledger was not planned");
                }
                d.render_owned = true;
                d.resolve_unguarded(e);
                g.media.attach(&self.cfg, &mut d, &rows);
                let mut pr = e.project_unguarded(&mut d, se.m);
                e.emit_unguarded(&mut pr, &mut d);
                drop(_history);
                let Some(job) = p.chains[k].job.take() else { panic!("internal: a sequence frame is not a raw frame") };
                if port::cells_at(&job.head, 2) > 1 && !g.overflowed {
                    g.overflowed = true;
                    let mut line = Vec::new();
                    crate::nome::morph::vt_overflow(at.text.as_bytes(), &mut line);
                    g.diags.extend(parse_diagnostics(&line));
                }
                // THE FACES THE FRAME'S TAPE NAMES, in emission's order,
                // moved out of the document, which goes now.
                let faces = std::mem::take(&mut d.faces).into_iter().chain(std::mem::take(&mut d.derived))
                    .map(|f| f.sfnt).collect();
                jobs.push(std::sync::Mutex::new((job, faces)));
            }
        }
        let (w, h) = (p.info.width as usize, p.info.height as usize);
        let chains: Vec<std::sync::Mutex<&mut port::FrameHistory>> =
            p.chains[..units].iter_mut().map(std::sync::Mutex::new).collect();
        let slots: Vec<std::sync::Mutex<Option<(Vec<u8>, Option<Vec<RasterRect>>)>>> =
            (0..units).map(|_| std::sync::Mutex::new(None)).collect();
        port::par_for(units, &|k| {
            let mut chain = chains[k].lock().unwrap_or_else(|p| p.into_inner());
            let mut job = jobs[k].lock().unwrap_or_else(|p| p.into_inner());
            let (job, faces) = &mut *job;
            let faces: Vec<&[u8]> = faces.iter().map(|f| &f[..]).collect();
            let mut ids = chain.ids();
            let mut before = std::mem::take(&mut chain.cells);
            let (mut after, mut pixels, mut drawn) = (port::Cells::new(), port::Cells::new(), port::Cells::new());
            crate::nome::emitfile::ef_frame_draw(&mut job.head, &mut job.tape, &mut job.data, &mut job.rows, &mut job.budget,
                &faces, &mut ids, &mut before, &mut after, &mut pixels, &mut drawn);
            chain.cells = after;
            let (fw, fh) = (port::cells_at(&job.head, 0) as usize, port::cells_at(&job.head, 1) as usize);
            if fw != w || fh != h {
                panic!("internal: a sequence frame is {fw}x{fh}, not the planned {w}x{h}");
            }
            *job = port::FrameJob::default();
            let bytes = port::cells_bytes(&pixels, 2, w * h * 4);
            let regions = port::cells_at(&drawn, 0);
            let damage = (regions >= 0).then(|| (0..regions as usize).map(|r| {
                let v = |o: usize| port::cells_at(&drawn, (1 + r * 4 + o) as i32);
                RasterRect { x0: v(0), y0: v(1), x1: v(2), y1: v(3) }
            }).collect());
            *slots[k].lock().unwrap_or_else(|p| p.into_inner()) = Some((bytes, damage));
        });
        let serial = p.chains.len() == 1;
        for (k, slot) in slots.into_iter().enumerate() {
            let (bytes, damage) = slot.into_inner().unwrap_or_else(|p| p.into_inner()).expect("a drawn picture");
            let (index, span, _, at, _) = p.pictures[p.next + k].clone();
            // A CHAIN'S DAMAGE is against its own previous frame, which is
            // the picture before only when there is one chain.
            let damage = if serial && p.next + k > 0 { damage } else { None };
            p.ready.push_back((index, span, at, bytes, damage));
        }
        p.next += units;
    }

    /// Renders `seq` and gives each picture to `each`, in order; an error
    /// from `each` stops the sequence and is the answer.
    pub fn frames<F>(&self, seq: &Sequence, settings: &HashMap<String, String>, mut each: F)
        -> std::result::Result<(), Error>
    where F: FnMut(&Picture<'_>) -> std::result::Result<(), Error> {
        let mut plan = self.sequence(seq, settings, &["rgba8".to_string()], None)?;
        let (w, h) = (plan.info.width, plan.info.height);
        while let Some((index, span, time, pixels, damage)) = self.next_picture(&mut plan)? {
            each(&Picture { index, span, time, width: w, height: h, pixels: &pixels, damage: damage.as_deref() })?;
        }
        Ok(())
    }

    /// Renders `seq` through `enc` into `out` and answers the bytes the
    /// encoder says it wrote. An encoder error is `encoder-failed`.
    pub fn encode(&self, seq: &Sequence, settings: &HashMap<String, String>, enc: &dyn Encoder,
                  out: &mut dyn std::io::Write) -> std::result::Result<u64, Error> {
        let name = enc.name();
        let caps = enc.capabilities();
        let failed = |e: String| Error::diagnosed(&format!("encoder-failed: the `{name}` encoder failed: {e}"));
        let mut plan = self.sequence(seq, settings, &caps.formats, Some(caps.audio))?;
        let straight = crate::nome::vtenc::ve_straight(plan.info.format.name.as_bytes()) == 1;
        let mut session = enc.open(&plan.info, out).map_err(&failed)?;
        let i = &plan.info;
        session.notice(&format!("{}x{} at {} fps, {} frames in {} pictures", i.width, i.height, i.fps, i.frames, i.pictures));
        let (w, h) = (plan.info.width, plan.info.height);
        while let Some((index, span, time, mut pixels, damage)) = self.next_picture(&mut plan)? {
            if !caps.alpha { self.alpha_dropped(&pixels); }
            if straight {
                let mut s = Vec::with_capacity(pixels.len());
                crate::nome::vtenc::ve_unpremultiply(&pixels, &mut s);
                pixels = s;
            }
            session.frame(&Picture { index, span, time, width: w, height: h, pixels: &pixels, damage: damage.as_deref() }, out)
                .map_err(&failed)?;
        }
        session.finish(out).map_err(&failed)
    }

    /// `seq`'s audio plan with every source's bytes: what an encoder that
    /// takes audio is opened with. It renders no frame.
    pub fn audio(&self, seq: &Sequence) -> std::result::Result<AudioPlan, Error> {
        self.refused()?;
        guarded(|| {
            let mut g = self.lock();
            let se = match self.engine_for(&mut g, &HashMap::new(), FRAME_RAW) { Ok(se) => se, Err(e) => std::panic::panic_any(e) };
            let _scope = se.e.scope();
            let g = &mut *g;
            g.media.setup(&self.cfg, &mut g.diags);
            let (mut plan, mut refusal) = (port::Cells::new(), Vec::new());
            let count = {
                let w = &mut g.walk;
                crate::nome::vtseq::vs_plan(seq.range.as_bytes(), seq.fps.as_bytes(), &w.body, &mut w.t, &mut w.hd,
                    &mut w.marks, &mut w.cue, &mut w.order, &mut plan, &mut refusal)
            };
            if count < 0 { panic!("{}", String::from_utf8_lossy(&refusal)); }
            g.audio_plan(&self.cfg, &mut plan, true).0
        })
    }

    pub(crate) fn alpha_dropped(&self, px: &[u8]) {
        let mut g = self.lock();
        if g.alpha_noted { return; }
        if px.chunks_exact(4).any(|p| p[3] != 255) {
            g.alpha_noted = true;
            g.diags.push(Diagnostic { name: "vt-alpha-dropped".into(), severity: "warning".into(),
                message: "the encoder keeps no alpha, and a frame has transparency; it is composited as the encoder does".into(),
                cue: String::new(), pointer: String::new(), line: 0, col: 0 });
        }
    }

    /// A quality preset's output scale (VT-72) under the explicit settings:
    /// `thumbnail` and `draft` pick a raster dpi unless `output-scale` or
    /// `raster-dpi` is set.
    fn preset_settings(&self, set: &HashMap<String, String>) -> HashMap<String, String> {
        let mut out = set.clone();
        if let Some(q) = set.get("quality") {
            if !set.contains_key("output-scale") && !set.contains_key("raster-dpi") {
                let code = crate::nome::settings::sk_quality_of(q.as_bytes());
                if code >= 0 {
                    out.insert("raster-dpi".into(), crate::nome::vtseq::vs_preset_dpi(code, self.width).to_string());
                }
            }
        }
        out
    }
}

// ------------------------------------------------------------ VT6: the MediaDecoder port
//
// SPEC-VT 4, design §4.4 (VT-180..). nome decodes no media (owner decision):
// a `<video>`'s picture at media time m is the decoder's. The port has the
// raster and encoder ports' shape -- a name, capabilities, and an `open` that
// starts a SESSION, one a source -- and it is given the bytes the Resource
// port loaded for the element's `src`, never a URL to fetch. Everything the
// clock means is kin's (`nome.vtmedia`); the Go half's `decoder.go` is the
// reference this mirrors.

/// What a decoder knows of a source once it is open. `duration` is exact
/// (`None` when unknown: the medium never ends or wraps); `width` and
/// `height` its natural picture size (0 when it has no video); `fps` its
/// frame rate as `N/D`, "" when unknown; `primaries` and `transfer` its
/// colour tags ("" for sRGB, the only ones nome reads until VT-P1b).
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct MediaInfo {
    pub duration: Option<Time>,
    pub width: u32,
    pub height: u32,
    pub fps: String,
    pub has_audio: bool,
    pub primaries: String,
    pub transfer: String,
}

/// Asks for the picture at media time `time`: the decoder's frame with the
/// greatest presentation time <= `time`. `width` and `height` are the size
/// nome would draw it at (the preset's raster scale, never above the
/// natural size), and `format` the pixel record nome would like; both are
/// hints -- nome scales and converts whatever arrives.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct MediaRequest {
    pub time: Time,
    pub width: u32,
    pub height: u32,
    pub format: FrameFormat,
}

/// A decoder's answer: `width` x `height` pixels in `format` (`rgba8`,
/// premultiplied, the default when "", or `rgba8-straight`), rows top to
/// bottom, and the frame's actual presentation time. `pixels` `None` is an
/// absent frame: the element shows its poster, or nothing.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct MediaFrame {
    pub time: Time,
    pub width: u32,
    pub height: u32,
    pub format: String,
    pub pixels: Option<Vec<u8>>,
}

/// Opens media sources. An error from any call fails the render that needed
/// it with `media-decoder-failed`, returned; the scene stays usable and asks
/// again next time. Object safe, and `Send + Sync` as the raster backend is.
pub trait MediaDecoder: Send + Sync {
    fn name(&self) -> String;
    /// Words (`video`, `audio-probe`); unknown ones are ignored.
    fn capabilities(&self) -> Vec<String>;
    fn open(&self, blob: &[u8], url: &str) -> std::result::Result<Box<dyn MediaSession>, String>;
}

/// One open source. nome serialises a session's calls.
pub trait MediaSession: Send {
    fn info(&self) -> MediaInfo;
    fn frame(&mut self, req: &MediaRequest) -> std::result::Result<MediaFrame, String>;
    /// Releases the source; nothing is called on the session after.
    fn close(&mut self) -> std::result::Result<(), String> { Ok(()) }
    /// One sentence about the source (what it is, what it cost). Ignored by
    /// default.
    fn notice(&mut self, _sentence: &str) {}
}

impl Config {
    /// The decoder a scene's `<video>` and `<audio>` elements are opened
    /// with. `None`, the default, is none: posters only, and media with no
    /// duration.
    pub fn media_decoder(&mut self, d: Option<std::sync::Arc<dyn MediaDecoder>>) {
        self.decoder = d;
    }
}

/// One kept picture of the `media-bytes` memo.
struct MediaPicture { im: Image, size: i64, used: i64 }

/// A scene's media: the log the creation walk wrote, the source table, the
/// open sessions and the `media-bytes` memo of pictures.
#[derive(Default)]
struct SceneMedia {
    ml: port::Cells,
    mk: port::Cells,
    msrc: port::Cells,
    mn: Vec<u8>,
    base: String,
    ready: bool,
    sessions: HashMap<i32, Box<dyn MediaSession>>,
    /// The memo, by (source, presentation time, size); `asked`, the request
    /// memo, by (source, media time, size), naming a picture's key.
    pictures: std::collections::BTreeMap<String, MediaPicture>,
    asked: HashMap<String, String>,
    bytes: i64,
    clock: i64,
}

impl SceneInner {
    /// VT7: the audio plan of a sequence plan (`nome.vtaudio`) and its cells;
    /// with `blobs`, each source's bytes loaded through the Resource port (a
    /// source that no longer loads is marked failed, its `vt-media-load`
    /// said, and the plan made again without it).
    fn audio_plan(&mut self, cfg: &Config, seq: &mut port::Cells, blobs: bool) -> (AudioPlan, port::Cells) {
        use crate::nome::vtaudio as va;
        let txt = |b: &[u8]| String::from_utf8_lossy(b).into_owned();
        loop {
            let m = &mut self.media;
            let (mut plan, mut srcs) = (port::Cells::new(), port::Cells::new());
            va::va_plan(&mut m.ml, &mut m.msrc, seq, va::va_default_rate(), &mut plan, &mut srcs);
            let mut text = Vec::new();
            let mut out = AudioPlan { rate: va::va_rate(&mut plan) as u32, channels: va::va_channels() as u32,
                layout: "stereo".into(), samples: va::va_samples(&mut plan), ..Default::default() };
            va::va_span_text(&mut plan, 0, &mut text);
            out.start = Time { text: txt(&text) };
            va::va_span_text(&mut plan, 1, &mut text);
            out.duration = Time { text: txt(&text) };
            let mut res: Option<resources::Resources> = None;
            let mut failed = false;
            for i in 0..port::cells_len(&srcs) {
                let (mut url, mut file) = (Vec::new(), Vec::new());
                va::va_source_url(&mut srcs, &mut m.mn, i, &mut url);
                va::va_source_file(&mut srcs, &mut m.mn, i, &mut file);
                let mut src = AudioSource { url: txt(&url), file: txt(&file), blob: None };
                if blobs {
                    let r = res.get_or_insert_with(|| {
                        let mut r = resources::Resources::new(&m.base);
                        for (scheme, f) in cfg.resolvers.iter() {
                            let f = f.clone();
                            r.resolver(scheme, Box::new(move |u: &str| f(u)));
                        }
                        r
                    });
                    match r.get(&src.url) {
                        resources::Outcome::Found(b) => src.blob = Some(b),
                        o => {
                            crate::nome::vtmedia::vm_source_put(&mut m.msrc, port::cells_at(&srcs, i),
                                crate::nome::vtmedia::vs_failed(), o.kind(), &[], 0, 0, 0);
                            failed = true;
                            continue;
                        }
                    }
                }
                out.sources.push(src);
            }
            if failed { self.media_notes_again(); continue; }
            for r in 0..va::va_count(&mut plan) {
                let mut g = AudioSegment { element: va::va_at(&mut plan, r, va::vaf_element()) as usize,
                    tag: if va::va_at(&mut plan, r, va::vaf_kind()) == 1 { "video" } else { "audio" }.into(),
                    source: va::va_at(&mut plan, r, va::vaf_source()) as usize,
                    muted: va::va_at(&mut plan, r, va::vaf_muted()) == 1,
                    at: va::va_sample(&mut plan, r, 0), length: va::va_sample(&mut plan, r, 1),
                    from: va::va_sample(&mut plan, r, 2), to: va::va_sample(&mut plan, r, 3), ..Default::default() };
                va::va_id_text(&mut plan, &mut m.mn, r, &mut text);
                g.id = txt(&text);
                for k in 0..4 {
                    va::va_time_text(&mut plan, r, k, &mut text);
                    let t = Time { text: txt(&text) };
                    match k { 0 => g.start = t, 1 => g.end = t, 2 => g.in_ = t, _ => g.out = t }
                }
                va::va_value_text(&mut plan, r, 0, &mut text);
                g.rate = txt(&text);
                va::va_value_text(&mut plan, r, 1, &mut text);
                g.gain = txt(&text);
                out.segments.push(g);
            }
            let mut js = Vec::new();
            va::va_json(&mut plan, &mut srcs, &mut m.mn, &mut js);
            out.json = txt(&js);
            return (out, plan);
        }
    }

    /// The media warnings not yet said (a source the audio plan could not
    /// load after the setup had).
    fn media_notes_again(&mut self) {
        let mut notes = Vec::new();
        crate::nome::vtmedia::vm_notes(&mut self.media.ml, &mut self.media.msrc, &mut self.media.mn, &mut notes);
        for d in parse_diagnostics(&notes) {
            if !self.diags.iter().any(|e| e.name == d.name && e.message == d.message) { self.diags.push(d); }
        }
    }

    /// Says, once a scene, that an encoder that takes no audio was given a
    /// sequence with sound (`vt-audio-dropped`, kin's words).
    fn audio_dropped(&mut self, plan: &mut port::Cells) {
        if self.audio_noted { return; }
        let mut line = Vec::new();
        if crate::nome::vtaudio::va_dropped(plan, &mut line) == 1 {
            self.audio_noted = true;
            self.diags.extend(parse_diagnostics(&line));
        }
    }
}

impl SceneMedia {
    /// Starts the media log on the base tree: what a `src` resolves against,
    /// and every media element of the base at time 0.
    fn begin(&mut self, cfg: &Config, nodes: &mut port::Cells, attrs: &mut port::Cells, text: &mut port::Cells, doc: i32) {
        let mut base = Vec::new();
        crate::nome::morph::vt_base_url(nodes, attrs, text, doc, cfg.base_url.as_bytes(), &mut base);
        self.base = String::from_utf8_lossy(&base).into_owned();
        crate::nome::vtmedia::vm_begin(nodes, attrs, text, doc, &base, &mut self.ml, &mut self.mk, &mut self.mn);
    }

    /// Opens every source the log names, once a scene (VT-181): the Resource
    /// port loads its bytes and the decoder opens them. With no decoder
    /// nothing is loaded. A decoder that fails is `media-decoder-failed`
    /// (a panic, inside `guarded`) and the setup runs again at the next render.
    fn setup(&mut self, cfg: &Config, diags: &mut Vec<Diagnostic>) {
        use crate::nome::vtmedia as vm;
        if self.ready { return; }
        let mut srcs = port::Cells::new();
        vm::vm_sources(&mut self.ml, &mut srcs);
        if let Some(dec) = cfg.decoder.as_ref() {
            if port::cells_len(&srcs) > 0 {
                let mut res = resources::Resources::new(&self.base);
                for (scheme, f) in cfg.resolvers.iter() {
                    let f = f.clone();
                    res.resolver(scheme, Box::new(move |u: &str| f(u)));
                }
                for i in 0..port::cells_len(&srcs) {
                    let line = port::cells_at(&srcs, i);
                    if self.sessions.contains_key(&line) { continue; }
                    let mut url = Vec::new();
                    vm::vm_line(&mut self.mn, line, &mut url);
                    let url = String::from_utf8_lossy(&url).into_owned();
                    let o = res.get(&url);
                    let blob = match &o {
                        resources::Outcome::Found(b) => b,
                        _ => {
                            vm::vm_source_put(&mut self.msrc, line, vm::vs_failed(), o.kind(), &[], 0, 0, 0);
                            continue;
                        }
                    };
                    let sess = match dec.open(blob, &url) {
                        Ok(s) => s,
                        Err(e) => panic!("media-decoder-failed: the `{}` decoder could not open {}: {}", dec.name(), url, e),
                    };
                    let info = sess.info();
                    self.sessions.insert(line, sess);
                    let dur = info.duration.as_ref().map_or("", |t| t.as_str());
                    if vm::vm_source_put(&mut self.msrc, line, vm::vs_open(), 0, dur.as_bytes(),
                        info.width as i32, info.height as i32, info.has_audio as i32) != 1 {
                        panic!("media-decoder-failed: the `{}` decoder gave {} the duration `{}`, which is not a time", dec.name(), url, dur);
                    }
                }
            }
        }
        let mut notes = Vec::new();
        vm::vm_notes(&mut self.ml, &mut self.msrc, &mut self.mn, &mut notes);
        diags.extend(parse_diagnostics(&notes));
        self.ready = true;
    }

    /// The pictures of time `t` at raster `dpi` (`vm-frames`): a row a
    /// connected `<video>` with a source. The rows are the frame's media
    /// fingerprint.
    fn rows(&mut self, t: &Time, dpi: i32) -> port::Cells {
        let mut rows = port::Cells::new();
        let (tn, td) = time_rational(&t.text);
        crate::nome::vtmedia::vm_frames(&mut self.ml, &mut self.msrc, tn, td, dpi, &mut rows);
        rows
    }

    /// Gives each `<video>` of `rows` its picture in `d` (SPEC-VT 4.3): the
    /// poster while the show-poster flag is set and it has one, else the
    /// decoder's frame at its position, else the poster, else nothing.
    fn attach(&mut self, cfg: &Config, d: &mut Document, rows: &port::Cells) {
        let stride = crate::nome::vtmedia::vf_stride();
        let mut r = 0;
        while r + stride <= port::cells_len(rows) {
            let el = port::cells_at(rows, r);
            let at = r;
            r += stride;
            if port::cells_at(rows, at + 3) != 1 { continue; }
            if port::cells_at(rows, at + 1) == 1
                && d.images.get(&el).map_or(false, |&ix| !d.imgs[ix].kind.is_empty()) { continue; }
            let Some(im) = self.picture(cfg, rows, at) else { continue };
            d.imgs.push(im);
            d.images.insert(el, d.imgs.len() - 1);
            d.img_density.insert(el, crate::nome::srcset::ss_one());
        }
    }

    /// Row `r`'s picture: from the memo, or asked of the source's session
    /// and kept under `media-bytes`, least recently used let go first.
    fn picture(&mut self, cfg: &Config, rows: &port::Cells, r: i32) -> Option<Image> {
        use crate::nome::vtmedia as vm;
        let mut rows_c = rows.clone();
        let src = port::cells_at(rows, r + 2);
        let (nw, nh) = (port::cells_at(rows, r + 4), port::cells_at(rows, r + 5));
        let (rw, rh) = (port::cells_at(rows, r + 6), port::cells_at(rows, r + 7));
        let mut at = Vec::new();
        vm::vm_time_text(&mut rows_c, r + 8, &mut at);
        let at = String::from_utf8_lossy(&at).into_owned();
        let ask = format!("{}\0{}\0{}x{}", src, at, rw, rh);
        self.clock += 1;
        if let Some(key) = self.asked.get(&ask) {
            if let Some(p) = self.pictures.get_mut(key) {
                p.used = self.clock;
                return Some(p.im.clone());
            }
        }
        let name = cfg.decoder.as_ref().map_or(String::new(), |d| d.name());
        let mut url = Vec::new();
        vm::vm_line(&mut self.mn, src, &mut url);
        let url = String::from_utf8_lossy(&url).into_owned();
        let sess = self.sessions.get_mut(&src)?;
        let req = MediaRequest { time: Time { text: at.clone() }, width: rw.max(0) as u32, height: rh.max(0) as u32,
                                 format: frame_format("rgba8").unwrap_or_default() };
        let f = match sess.frame(&req) {
            Ok(f) => f,
            Err(e) => panic!("media-decoder-failed: the `{}` decoder failed on {} at {}: {}", name, url, at, e),
        };
        let pixels = f.pixels.as_ref()?;
        let straight = match f.format.as_str() {
            "" | "rgba8" => 0,
            "rgba8-straight" => 1,
            other => panic!("media-decoder-failed: the `{}` decoder answered {} at {} in `{}`; nome takes rgba8 and rgba8-straight", name, url, at, other),
        };
        let mut pts = port::Cells::new();
        if f.time.text.is_empty() || vm::vm_parse_time(f.time.text.as_bytes(), &mut pts, 0) != 1 {
            panic!("media-decoder-failed: the `{}` decoder answered {} at {} with the presentation time `{}`, which is not a time", name, url, at, f.time.text);
        }
        let mut pts_text = Vec::new();
        vm::vm_time_text(&mut pts, 0, &mut pts_text);
        let key = format!("{}\0{}\0{}x{}", src, String::from_utf8_lossy(&pts_text), f.width, f.height);
        self.asked.insert(ask, key.clone());
        if let Some(p) = self.pictures.get_mut(&key) {
            p.used = self.clock;
            return Some(p.im.clone());
        }
        let (mut png, mut info, mut kind) = (Vec::new(), port::Cells::new(), Vec::new());
        if vm::vm_frame_image(pixels, straight, f.width as i32, f.height as i32, nw, nh, &mut png, &mut info, &mut kind) != 1 {
            panic!("media-decoder-failed: the `{}` decoder answered {} at {} with {} bytes for {}x{} pixels", name, url, at, pixels.len(), f.width, f.height);
        }
        let im = Image { width: nw, height: nh, kind: String::from_utf8_lossy(&kind).into_owned(), bytes: png, info };
        let size = im.bytes.len() as i64;
        self.pictures.insert(key.clone(), MediaPicture { im: im.clone(), size, used: self.clock });
        self.bytes += size;
        let budget = crate::nome::limits::lk_bound(crate::nome::limits::lk_media_bytes()) as i64;
        while self.bytes > budget && self.pictures.len() > 1 {
            // THE LEAST RECENTLY USED, ties by key order (the map is sorted).
            let mut oldest: Option<(&String, i64)> = None;
            for (k, q) in self.pictures.iter() {
                if *k != key && oldest.map_or(true, |(_, least)| q.used < least) { oldest = Some((k, q.used)); }
            }
            let Some((k, _)) = oldest else { break };
            let k = k.clone();
            if let Some(p) = self.pictures.remove(&k) { self.bytes -= p.size; }
        }
        Some(im)
    }

    /// Closes every session and forgets the sources and pictures; the scene
    /// reopens them at its next render.
    fn close(&mut self) -> Vec<String> {
        let mut errs = Vec::new();
        let mut lines: Vec<i32> = self.sessions.keys().copied().collect();
        lines.sort();
        for line in lines {
            if let Some(mut s) = self.sessions.remove(&line) {
                if let Err(e) = s.close() { errs.push(e); }
            }
        }
        self.ready = false;
        self.msrc = port::Cells::new();
        self.pictures.clear();
        self.asked.clear();
        self.bytes = 0;
        errs
    }
}

impl Scene {
    /// Closes the scene's media sessions (a scene made with a MediaDecoder
    /// holds one a source); the scene renders again after it, reopening
    /// them. Dropping a scene closes them too, its errors unheard.
    pub fn close(&self) -> std::result::Result<(), Error> {
        let errs = self.lock().media.close();
        if errs.is_empty() { Ok(()) } else { Err(Error::diagnosed(&format!("media-decoder-failed: closing: {}", errs.join("; ")))) }
    }
}

impl Drop for Scene {
    fn drop(&mut self) {
        let _ = self.lock().media.close();
    }
}

impl SceneEngine {
    /// The frame engine's raster dpi.
    fn frame_dpi(&self) -> i32 {
        self.e.cfg.settings.iter().find(|(k, _)| *k == crate::nome::settings::sk_raster_dpi()).map_or(96, |(_, v)| *v)
    }
}
