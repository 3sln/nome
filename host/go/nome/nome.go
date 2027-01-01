// Package nome is the embedder-facing API: SPEC §8's `Engine`, its `Config`,
// and the `Document` that stage 1 produces.
//
// SMALL, AND THE SAME SHAPE IN ALL FOUR LANGUAGES, allowing for spelling.
// Everything below is either a value the embedder holds or a stage it calls;
// none of it is a place to put logic. What logic there is lives in kin and is
// generated four times, and the whole reason this file exists is to be the
// part that cannot be.
//
// WHAT IS HERE THAT IS NOT IN KIN, and why each one is here:
//
//   - THE EXPANSION LOOP. D190: an expander's answer is HTML and `nome.lang`
//     has no way to build a `Blob` from an arena, so the host steps the
//     driver and kin owns the order. The registry is the host's for the same
//     reason -- an expander is a func, and a kin tag names one host type per
//     target with no generics.
//   - THE STYLESHEET WALK. A document's sheets are found by walking it for
//     `<style>`, which is a host loop over per-sheet arenas kin cannot hold a
//     collection of (D208).
//   - THE PORTS. SPEC §5.2 -- hand-written per target, kin-tagged.
//
// An engine is a VALUE and its registry does not change after construction,
// which is what lets the registry comment describe a whole run and what keeps
// expansion a pure function of (source, config).
package nome

import (
	"crypto/rand"
	"errors"
	"os"
	"fmt"
	"io"
	"maps"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"nome/acroform"
	"nome/annot"
	"nome/bundledfonts"
	"nome/conform"
	"nome/deflate"
	"nome/dom"
	"nome/emitfile"
	"nome/emitloop"
	"nome/expand"
	"nome/extension"
	"nome/filtergraph"
	"nome/frameformat"
	"nome/hyphenreg"
	"nome/impose"
	"nome/layoutfill"
	"nome/limits"
	"nome/paintfill"
	"nome/pdfjob"
	"nome/port"
	"nome/rasterroute"
	"nome/rastertape"
	"nome/registry"
	"nome/resources"
	"nome/respack"
	"nome/segreg"
	"nome/settings"
	"nome/srcset"
	"nome/textpass"
	"nome/ua"
)

// An Expander is what the embedder registers against a tag name. It is handed
// the element's context and answers the three parts SPEC §2.0 names.
//
// THE SHADOW ROOT IS OPTIONAL and so are the children: an expander that wants
// neither returns two empty strings and is still an expansion, which is what
// lets `<x-icon>` annotate itself and render its light children.
type Expander func(ctx *Context) Answer

// An Answer is what an expander gives back. Any part may be empty.
type Answer struct {
	// Shadow is the shadow root's HTML, or "" to decline one. A declined
	// shadow root is not a failure -- the element's light children render.
	Shadow string
	// Children replaces the element's light children, or "" to leave them.
	Children string
	// State is the opaque JSON-ish payload written into the element's
	// `nome:expanded` annotation, or "" for none.
	State string
	// Declined marks an expander that did nothing at all. It is still an
	// expansion and the element is still annotated, because SPEC §2.0.2 says
	// a declined shadow root counts as expanded -- otherwise the fixpoint
	// would offer it again forever.
	Declined bool
}

// A Context is what an expander may ask about the element it is expanding.
// It is a narrow window on the document by design: an expander that could
// reach anything could depend on anything, and SPEC §7 needs expansion to be
// a pure function of what it was given.
type Context struct {
	doc *Document
	el  int32
	run *run
}

// An Outcome is what `ctx.Expand` found -- SPEC §2.0.2's four, plus one SPEC
// does not list and needs.
type Outcome int

const (
	// Expanded: it was waiting, and it has now run.
	Expanded Outcome = iota
	// AlreadyExpanded: it had run before this call, in this run or a
	// previous one whose annotation is still trusted.
	AlreadyExpanded
	// NoExpander: a custom element name with nothing registered for it.
	NoExpander
	// NotCustom: not a custom element name at all (HTML's `PCENChar`).
	NotCustom
)

// A CYCLE IS NOT AN OUTCOME. SPEC §2.0.2 lists four and stops there, and the
// section above it says why: a cycle "is refused with an error naming every
// element on the path", not broken and not quietly answered. Adding a fifth
// outcome would have made it a value an expander could ignore, and letting it
// answer `already-expanded` would be exactly the "absent" SPEC rules out --
// either makes the output depend on which element the traversal reached
// first. So it raises, carrying the path, the way a limit breach does.

func (o Outcome) String() string {
	switch o {
	case Expanded:
		return "expanded"
	case AlreadyExpanded:
		return "already-expanded"
	case NoExpander:
		return "no-expander"
	}
	return "not-custom"
}

// A Result is what `ctx.expand`'s continuation is handed -- SPEC §2.0.2's
// `{ outcome, state, live }`. A result and not a value, because the
// interesting answer is often that the CALLER is gone.
type Result struct {
	Outcome Outcome
	// State is the callee's recorded state.
	//
	// ABSENT IS NOT EMPTY, which the annotation is careful about and so is
	// this: an expander that recorded nothing and one that recorded the
	// empty string are different facts, so `HasState` is the first and the
	// string alone cannot say.
	State    string
	HasState bool
	// Live is whether the CALLER is still in the tree. False means stop:
	// anything computed now is discarded, and that is a rule rather than a
	// courtesy (SPEC §2.0.2).
	Live bool
}

// Document is the document being expanded. Exposed because `ctx.expand`
// takes a node and an expander has no other way to find one -- the queries
// that name nodes are the document's.
func (c *Context) Document() *Document { return c.doc }

// Live is `ctx.live()`: am I still in the tree?
//
// ASKED BY WALKING UP TO THE ROOT rather than by a flag, because there is no
// moment at which something could set one -- an expander disconnects a
// requester by replacing its own children, which detaches a subtree without
// touching anything inside it.
func (c *Context) Live() bool {
	return expand.Live(c.doc.Nodes, c.el, c.doc.Root) == 1
}

// Expand is `ctx.expand(node, k)`: force a node's expansion, and answer what
// happened along with whether the caller survived it.
//
// OUTERMOST FIRST (SPEC §2.0.2, amended), which `expand/xd-force` owns:
// forcing a deep element expands the chain above it rather than reaching
// under it, so an expansion never lands inside a parent that has not run.
// That is also why disconnection is nearly unreachable rather than common --
// the rewrite that would orphan a requester has usually already happened.
func (c *Context) Expand(node int32) Result {
	d := c.doc
	r := Result{Live: c.Live()}
	if node < 0 {
		r.Outcome = NotCustom
		return r
	}
	// A NODE INSIDE ANOTHER HOST'S SHADOW TREE, asked from outside it, is
	// that host reached into (BG2a, D1642): it cannot be laid out lazily.
	d.noteReach(c.el, node)
	at := dom.NodeAt(d.Nodes, node, dom.NfStart())
	span := dom.NodeAt(d.Nodes, node, dom.NfSpan())
	if dom.NodeAt(d.Nodes, node, dom.NfKind()) != dom.NkElement() ||
		registry.CustomName(d.Text, at, span) == 0 {
		r.Outcome = NotCustom
		return r
	}
	rn := c.run
	if rn == nil {
		// Outside a run there is no path to push onto and nothing to
		// force. The element's own state is still a fair answer.
		r.Outcome = AlreadyExpanded
		r.State, r.HasState = d.recordedState(node)
		return r
	}
	if registry.RegFind(rn.reg, d.Text, at, span) < 0 {
		r.Outcome = NoExpander
		r.State, r.HasState = d.recordedState(node)
		return r
	}
	if expand.Pending(rn.reg, rn.was, d.Nodes, d.Text, node) == 0 {
		r.Outcome = AlreadyExpanded
		r.State, r.HasState = d.recordedState(node)
		return r
	}
	// FORCED TO COMPLETION BEFORE THE REQUESTER RESUMES (SPEC §2.0.2), and
	// a loop because `xd-force` names ONE element -- the outermost still
	// waiting -- so the chain above the target runs an element at a time.
	for expand.Pending(rn.reg, rn.was, d.Nodes, d.Text, node) == 1 {
		want := expand.XdForce(rn.state, rn.reg, rn.was, d.Nodes,
			d.Text, node)
		if want == expand.XdCycle() {
			panic(cycleMessage(d, rn, node))
		}
		if want < 0 {
			break
		}
		rn.step(d, want)
	}
	r.Outcome = Expanded
	r.State, r.HasState = d.recordedState(node)
	// ASKED AGAIN AFTER THE EXPANSION AND NOT BEFORE IT: the whole point
	// of the flag is that what just ran may have orphaned the caller.
	r.Live = expand.Live(d.Nodes, c.el, d.Root) == 1
	return r
}

// cycleMessage names every element on the path, which is the whole of what
// SPEC §2.0.2 asks a cycle to report: the path IS the stack, and `xd-force`
// left it in place rather than unwinding it precisely so this can read it.
//
// kin DETECTS AND THE HOST WORDS IT, which is where `limit-breach`'s wording
// lives too -- a sentence is not something four languages should have to
// agree about character for character.
func cycleMessage(d *Document, rn *run, want int32) string {
	var sb strings.Builder
	sb.WriteString("expansion-cycle: expanding <")
	sb.WriteString(d.TagName(want))
	sb.WriteString("> would re-enter an expansion already running. The path is: ")
	n := expand.XdDepth(rn.state)
	for i := int32(0); i < n; i++ {
		if i > 0 {
			sb.WriteString(" -> ")
		}
		sb.WriteString("<")
		sb.WriteString(d.TagName(expand.XdAt(rn.state, i)))
		sb.WriteString(">")
	}
	sb.WriteString(" -> <")
	sb.WriteString(d.TagName(want))
	sb.WriteString(">. A cycle is refused rather than broken, because " +
		"breaking one arbitrarily would make the output depend on which " +
		"element the traversal reached first.")
	return sb.String()
}

// State is `ctx.state(node, k)`: a node's recorded state, EXPANDING IT IF
// NEEDED -- which is what makes it different from reading the annotation.
// A component asking a sibling what it decided wants the decision, not
// whichever of the two the walk happened to reach first.
//
// ABSENT IS NOT EMPTY, so the second answer is whether there is a state at
// all rather than whether the string is long.
func (c *Context) State(node int32) (string, bool) {
	r := c.Expand(node)
	return r.State, r.HasState
}

// Resource is `ctx.resource(url, k)`: resolve a URL (SPEC §5.3) and answer
// its bytes, or false when it does not resolve or the fetch fails.
//
// AN EXPANDER PERFORMS NO I/O OF ITS OWN and this is why -- SPEC §2.0.2's
// fourth point says anything it needs comes through the CONTEXT, "so that
// caching and determinism hold". An expander that opened a file itself would
// be outside both.
//
// THE REFERENCE IS RESOLVED AGAINST THE DOCUMENT'S BASE, SPEC §5.3 rule 3,
// so an expander writes the same relative reference the markup around it
// would.
func (c *Context) Resource(ref string) ([]byte, bool) {
	res := c.doc.expandResources()
	if res == nil {
		return nil, false
	}
	// `Get` TAKES A REFERENCE AND RESOLVES IT ITSELF, against the base the
	// registry was built with. Resolving here first and handing it the
	// answer would be the same work done twice -- and a second place that
	// could disagree with the registry about what rule 3 means.
	// AND THE DOCUMENT'S RUNNING TOTAL IS CARRIED THROUGH (SPEC 5.5), because
	// this registry is not the resolve phase's: a total that lived on the
	// registry would give an expander its own budget.
	res.ChargeFrom(c.doc.resBytes)
	out := res.Get(ref)
	c.doc.resBytes = res.Charged()
	if out.Kind != resources.Found {
		return nil, false
	}
	return out.Bytes, true
}

// recordedState reads back what an expander recorded on an element, out of
// the `nome:expanded` annotation where `apply-answer` put it.
func (d *Document) recordedState(el int32) (string, bool) {
	n := annot.ExpandedAt(d.Nodes, d.Text, el)
	if n < 0 {
		return "", false
	}
	at := annot.CommentAt(d.Nodes, n)
	span := annot.CommentLen(d.Nodes, n)
	// ABSENT IS NOT EMPTY, and the LENGTH cannot say which: a payload of
	// length zero is exactly what an expander that recorded the empty
	// string wrote. The span is where the difference lives.
	if annot.HasPayload(span) != 1 {
		return "", false
	}
	plen := annot.PayloadLen(span)
	out := port.NewCells()
	if annot.ReadPayload(out, d.Text, annot.PayloadAt(d.Text, at, span),
		plen) != 1 {
		return "", false
	}
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(out); i++ {
		sb.WriteRune(rune(port.CellsAt(out, i)))
	}
	return sb.String(), true
}

// A Provider is the embedder's, and is dependency injection for expanders
// (SPEC §2.0.2): it is what lets a component expand itself from something it
// could not otherwise reach -- a data source, a configuration value, a
// template store, a translation catalogue.
//
// CALLED `Provider` RATHER THAN ANYTHING NARROWER because what it hands back
// is not always a service -- configuration and static data are the obvious
// cases -- and not `ResourceProvider`, because `Resource` already means URL
// resolution (SPEC §5.3) and two adjacent things called resource would be a
// reading hazard.
//
// `key` is a string; `options` and the thing are OPAQUE TO NOME, which
// carries them and never looks inside. The same line drawn around recorded
// state and around a kin tag.
type Provider interface {
	Acquire(key string, options any) any
	Release(thing any)
}

// acquisition is one outstanding thing, in the order it was acquired.
type acquisition struct {
	thing    any
	released bool
}

// Acquire obtains something from the provider -- SPEC §2.0.2. nil when no
// provider is registered, which is a component asking for something this
// embedder does not supply and is not an error.
//
// SPEC §2.0.3 makes this continuation-passing in the binding an expander is
// written against, because JavaScript cannot block on a promise. In Go the
// host blocks on its own future and the core never knows, so `k` is invoked
// inline and this reads as an ordinary call -- which is what §2.0.3 says the
// Rust, Go, Java and C# bindings do.
func (c *Context) Acquire(key string, options any) any {
	p := c.doc.cfg.provider
	if p == nil {
		return nil
	}
	thing := p.Acquire(key, options)
	c.doc.acquired = append(c.doc.acquired, &acquisition{thing: thing})
	return thing
}

// Release gives one back early. SPEC §2.0.2: a second release is a NO-OP
// rather than an error, so an expander that releases and is then swept at
// the end of the run does not see its provider called twice.
func (c *Context) Release(thing any) {
	// THE LAST MATCHING ACQUISITION, not the first: acquiring one key
	// twice and releasing once should give back the later one, so that
	// what is left outstanding is the one that was held longest.
	for i := len(c.doc.acquired) - 1; i >= 0; i-- {
		a := c.doc.acquired[i]
		if a.released || !sameThing(a.thing, thing) {
			continue
		}
		a.released = true
		c.doc.cfg.provider.Release(thing)
		return
	}
}

// sameThing is equality that cannot panic. A thing is opaque, so it may be
// of a type Go refuses to compare -- a slice or a map -- and `==` on two of
// those is a runtime panic rather than a false. For those the identity of
// the underlying object is the only answer there is.
//
// THIS IS NOT THE ADDRESS-DEPENDENT BEHAVIOUR SPEC §7 FORBIDS: that rule is
// about nome's OUTPUT, and which release call matches which acquisition
// changes nothing that is emitted. The end-of-run sweep is ordered by
// acquisition, never by address.
func sameThing(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Type() != vb.Type() {
		return false
	}
	if !va.Comparable() {
		switch va.Kind() {
		case reflect.Slice, reflect.Map, reflect.Func,
			reflect.Pointer, reflect.Chan, reflect.UnsafePointer:
			return va.Pointer() == vb.Pointer()
		}
		return false
	}
	return a == b
}

// releaseAll gives back everything still outstanding, IN REVERSE ORDER --
// SPEC §2.0.2, so an expander that forgets does not leak. Reverse because an
// acquisition made while another was held may depend on it, exactly as a
// stack of defers does.
//
// IT RUNS EVEN WHEN THE RUN ENDS IN AN ERROR, which is the half that makes
// this a lifecycle rather than a convention -- so it is deferred rather than
// called after the loop.
// Outstanding is how many WORTH EXPOSING because the lifecycle is otherwise invisible from outside:
// "every acquisition released by the time the run has ended" (SPEC 2.0.2) is a
// claim a gate can only check by asking.
func (d *Document) Outstanding() int {
	n := 0
	for _, a := range d.acquired {
		if !a.released {
			n++
		}
	}
	return n
}

func (d *Document) releaseAll() {
	p := d.cfg.provider
	for i := len(d.acquired) - 1; i >= 0; i-- {
		a := d.acquired[i]
		if a.released {
			continue
		}
		a.released = true
		if p != nil {
			p.Release(a.thing)
		}
	}
	d.acquired = nil
}

// Element is the element being expanded, as an index into the document's
// node arena. Exposed so that an expander can reach the same queries the
// engine does, and nothing more.
func (c *Context) Element() int32 { return c.el }

// Attr answers an attribute of the element being expanded, or "".
func (c *Context) Attr(name string) string {
	return c.doc.attr(c.el, name)
}

// attr answers an attribute of any element, or "". The engine wants the same
// walk `Context.Attr` does -- a `<link>`'s `href` is read by the resolve
// phase, which has no expander to ask.
func (d *Document) attr(el int32, name string) string {
	for a := dom.NodeAt(d.Nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.Attrs, a, dom.AfNext()) {
		if d.text(dom.AttrAt(d.Attrs, a, dom.AfName()),
			dom.AttrAt(d.Attrs, a, dom.AfNameSpan())) == name {
			return d.text(dom.AttrAt(d.Attrs, a, dom.AfValue()),
				dom.AttrAt(d.Attrs, a, dom.AfValueSpan()))
		}
	}
	return ""
}

// TagName is the element's name, lowercased as the parser interned it.
func (c *Context) TagName() string {
	return c.doc.text(dom.NodeAt(c.doc.Nodes, c.el, dom.NfStart()),
		dom.NodeAt(c.doc.Nodes, c.el, dom.NfSpan()))
}

type registration struct {
	name  string
	token string
	fn    Expander
	// hasToken distinguishes `expander(name, fn)` from
	// `expander(name, fn, "")`. SPEC §2.0.1: NO TOKEN IS ITSELF A TOKEN
	// VALUE, so adding a token to an expander that had none has to
	// invalidate what it expanded before.
	hasToken bool
	// gen is a generator's registration (BG3a, `Config.Generator`), nil
	// for an expander.
	gen *genReg
}

// A Config is what an engine is built from. Ports are supplied here with a
// default set; an embedder that wants a sandboxed resource loader, a fixed
// clock or its own font source replaces one and keeps the rest.
type Config struct {
	execution *port.ExecutionContext
	expanders []registration
	// settings is the JOB SETTINGS (SPEC 5.5), by kind, as the EMBEDDER named
	// them.
	//
	// ON THE CONFIG AND INSTALLED BY THE ENGINE, which SPEC 5.5 spells out: a
	// setting is read through the port by a call that takes only its own name,
	// so nothing can hand one down the call graph. `New` freezes them in an execution context.
	settings map[int32]int32
	limits   map[int32]int32
	// THE SCENE SETTINGS (VT1): `time` (canonical text; also `sk-scene`),
	// `strict-timeline`, `frame-size` (the authored size when the timeline
	// has none) and `output-scale` (a scene frame's raster scale, VT-71).
	// vtTimeline is the Scene's explicit timeline, never public.
	vtTime, vtScale   string
	vtStrict          bool
	vtWidth, vtHeight int32
	vtTimeline        *string
	// job is the JOB'S NON-NUMERIC INPUTS (D1300): attachments, passwords,
	// permissions, Factur-X, object streams -- `nome.pdfjob`'s table, which
	// only kin reads or writes.
	job *port.Cells
	// Medium is what an `@media` condition is asked against. A print engine's
	// medium is fixed for a render, which is why `nome.conds` marks rather
	// than prunes (D216).
	ViewportWidth  int32
	ViewportHeight int32
	RootFontSize   int32
	// DevicePixelRatio is how many device pixels one CSS pixel is worth, at
	// `srcset.SsOne()` -- so 1000000 is a one-times device and 2000000 is a
	// two-times one. It is what `srcset` is chosen against.
	//
	// A PRINT ENGINE HAS ONE, and it is not one by default only because it
	// is a render's property rather than a device's: a page going to a
	// three-hundred-dot printer wants the picture a three-times screen
	// would take, and the embedder is who knows which render this is.
	DevicePixelRatio int32
	// SHEETS SUPPLIED HERE, before the document's own. A user-agent sheet
	// is the case that needs it: `head { display: none }` has to be in the
	// cascade when the cascade runs, and `AddSheet` on a finished Document
	// deliberately does not re-run it.
	sheets []cfgSheet
	// BaseURL is what a relative reference resolves against when the
	// document names no `<base href>` -- SPEC §5.3 rule 3's first half.
	BaseURL string
	// Encoding is the document's character encoding, as the Encoding
	// Standard names it -- and it is the EMBEDDER'S to state, because by
	// the time a document reaches `Expand` it is already text. HTML makes
	// one block of its rendering section conditional on this being
	// ISO-8859-8; nothing else reads it.
	Encoding  string
	resolvers []schemeResolver
	provider  Provider
	// Optional font packs registered by FontPack, keyed by catalogue face id.
	packs map[int32][]byte
	// hyph is the hyphenation dictionaries registered by Hyphenation (B15),
	// `nome.hyphenreg`'s registry; `New` packs it into the engine's
	// execution context.
	hyph *port.Cells
	// entropy is SPEC §8's Entropy port (D1415): where an encrypting emit
	// reads its random bytes. Nil is the default, the platform's CSPRNG
	// (`crypto/rand`); `Entropy` replaces it and `FixedEntropy` fixes it.
	entropy func([]byte) error
	// answer is the pack requests' answerer (D1462, `Config.Packs`); nil
	// asks nothing.
	answer *Packs
	// executor is where a render's independent units run (PP0, D1472,
	// `Config.Executor`); nil is the serial default.
	executor Executor
	// raster is the raster backend and its capability bits (D1728,
	// `Config.RasterBackend`); nil is the built-in.
	raster *port.RasterInstall
	// decoder: the MediaDecoder port (VT6); nil, posters only.
	decoder MediaDecoder
	// spill opens each emission's Spill (BG1a, `Config.Spill`); nil is
	// memory.
	spill func() (Spill, error)
	// err is the first setter call this config refused (D1484): `Err`
	// answers it and `New` returns it.
	err error
}

// Version is the module's version, version.edn's as the module was packaged
// (D1536): Rust's `nome::version()`, Java's `Engine.version()`, C#'s
// `Engine.Version`, JS's `version`, C's `nome_version()`.
func Version() string { return version }

// Err is the first refusal a setter of this config met -- an unknown
// setting, limit or font pack, a value a setting does not take -- or nil.
// The setters chain, so they keep the refusal here rather than returning it;
// `New` returns it and builds no engine (D1484).
func (c *Config) Err() error { return c.err }

// guard runs one setter's work and keeps its refusal as the config's error.
// What a setter refuses is the configuration, so its kind is KindConfig
// unless it was a bug.
// The result is named and set first: a recovered call answers its named
// results, and the chain must go on with this config.
func (c *Config) guard(f func()) (same *Config) {
	same = c
	defer func() {
		if r := recover(); r != nil {
			e := asError(r)
			if e.Kind != KindInternal {
				e.Kind = KindConfig
			}
			if c.err == nil {
				c.err = e
			}
		}
	}()
	f()
	return c
}

// registered runs a registration that answers its refusal as an error, and
// turns a panic in it into one too.
func registered(f func() error) (err error) {
	defer recovered(&err)
	if e := f(); e != nil {
		return e
	}
	return nil
}

// Entropy replaces the random source an encrypting emit reads (SPEC §8's
// Entropy port; nil restores the default, `crypto/rand.Reader`). It is read
// only when the job encrypts -- 32 bytes an emission, which key the file key,
// salts and IVs -- and ON THIS CONFIG ALONE, so two engines in one process
// may read two sources. A source that fails or runs short refuses the emit
// with `entropy-unavailable`.
//
// IT MUST BE A CRYPTOGRAPHICALLY SECURE SOURCE for a file anyone relies on:
// whoever can predict the bytes can decrypt the file without its password.
func (c *Config) Entropy(r io.Reader) *Config {
	c.entropy = nil
	if r != nil {
		c.entropy = func(b []byte) error { _, err := io.ReadFull(r, b); return err }
	}
	return c
}

// FixedEntropy fixes the random source to `seed`'s eight bytes,
// little-endian, repeated -- FOR TESTS: an encrypted PDF is then a pure
// function of the document and the seed, the same bytes in every host. The
// CLI and the test drivers set it from `NOME_FIXED_ENTROPY`; the engine
// itself reads no environment variable for it.
func (c *Config) FixedEntropy(seed int64) *Config {
	c.entropy = func(b []byte) error {
		for i := range b {
			b[i] = byte(uint64(seed) >> (8 * (i % 8)))
		}
		return nil
	}
	return c
}

// withEntropy is the job one emission reads: `job` and, when it encrypts,
// the engine's random bytes (`nome.pdfjob`'s kind-5 record). Host code
// because only the platform has the bytes; whether they are needed and what
// they key is kin's.
func (c *Config) withEntropy(job *port.Cells) *port.Cells {
	if pdfjob.JbEncrypting(job) != 1 {
		return job
	}
	fill := c.entropy
	if fill == nil {
		fill = func(b []byte) error { _, err := io.ReadFull(rand.Reader, b); return err }
	}
	b := make([]byte, pdfjob.JbEntropyBytes())
	if err := fill(b); err != nil {
		panic(fmt.Sprintf("entropy-unavailable: the engine's entropy source failed: %v", err))
	}
	own := port.NewCells()
	pdfjob.JbWithEntropy(job, b, own)
	return own
}

// Hyphenation registers a hyphenation dictionary for a BCP 47 language tag
// (SPEC 5.3, B15) from its bytes in an open format: `tex` (hyph-utf8's
// `hyph-xx.tex`, with `\patterns{}` and `\hyphenation{}`), `pat` (hyph-utf8's
// `hyph-xx.pat.txt`; words without digits are exceptions, so the `.hyp.txt`
// may follow) or `dic` (LibreOffice/Hunspell's `hyph_xx_YY.dic`, with
// LEFTHYPHENMIN, RIGHTHYPHENMIN and libhyphen's non-standard patterns that add
// letters before the hyphen). Kin parses and packs it at this call; what it
// cannot hold is refused here with the reason, and the config is unchanged.
//
// A registered dictionary answers for its tag and every tag it is a prefix
// of (`de-CH` for `de-CH-1996`), the longest registered match winning, and
// outranks nome's built-in dictionary for those tags; a later registration
// for the same tag replaces the earlier one. The library never fetches a
// dictionary: a `lang` neither a registration nor a built-in dictionary
// answers is hyphenated by hand only, and `Projection.MissingHyphenation`
// says so.
func init() {
	// PP1 (D1479): the page-deflate jobs' unit, which the port cannot import.
	port.Zlib = deflate.DzZlib
	// PP2 (D1480): the page-tape jobs' unit.
	port.Tape = emitloop.EpTaggedPageTape
	// PP3 (D1481): the font-preparation jobs' unit.
	port.FontJob = emitloop.EpFontJob
	// PP3 (D1487): the paint-row jobs' unit.
	port.RowsJob = paintfill.PfRowsJob
	// PP5 (D1501): the layout-facts jobs' unit.
	port.FactsJob = layoutfill.LoFactsJob
	// D1714: the page-raster jobs' unit.
	port.RasterJob = emitfile.EfRasterJob
	// VT-105: `NOME_RASTER_CHAIN=1`, the changed-region gate's poke -- each
	// page drawn as the next frame of the page before (`ef-raster-chain-job`).
	if os.Getenv("NOME_RASTER_CHAIN") == "1" {
		port.RasterJob = emitfile.EfRasterChainJob
	}
	// PP4 (D1496): the text pass's paragraph jobs' unit.
	port.TextJob = textpass.TpLiftJob
	port.HyphenationMerge = func(first, then []byte) []byte {
		out := port.NewBytes()
		hyphenreg.HrMerge(first, then, out)
		return out.V
	}
}

// Hyphenation registers a hyphenation dictionary for a BCP 47 language tag
// (B15): bytes in an open format, `tex`, `pat` or `dic`. Kin parses it here;
// what nome's trie cannot hold is the config's error (`Err`, and `New`
// returns it) with the reason, and the dictionary is not registered. The
// setter chains like every other (D1534).
func (c *Config) Hyphenation(tag, format string, dictionary []byte) *Config {
	return c.kept(registered(func() error { return c.hyphenation(tag, format, dictionary) }))
}

// kept records a registration's refusal as the config's first error (D1534):
// the registrations chain as every other setter does (D1484).
func (c *Config) kept(err error) *Config {
	if err != nil && c.err == nil {
		c.err = err
	}
	return c
}

func (c *Config) hyphenation(tag, format string, dictionary []byte) error {
	if c.hyph == nil {
		c.hyph = port.NewCells()
	}
	msg := port.NewBytes()
	if hyphenreg.HrRegister(c.hyph, []byte(tag), []byte(format), dictionary, msg) != 1 {
		return configError(string(msg.V))
	}
	return nil
}

// Segmentation registers a segmentation dictionary for a BCP 47 language
// tag (SPEC 5.3, B14/B15): the word list Southeast Asian line breaking splits
// a run of Thai, Lao, Khmer or Myanmar by, in ICU's open format `icu` (the
// brkitr dictionary sources -- `laodict.txt`, `khmerdict.txt`,
// `burmesedict.txt`, `thaidict.txt` -- one word a line, `#` comments). Kin
// packs it at this call; what it cannot hold is refused here with the reason,
// and the config is unchanged. The script is the words'; the last dictionary
// registered for a script answers its runs, a Thai one before the built-in
// one. A later registration for the same tag replaces the earlier one. The
// library never fetches one: a run no dictionary answers is not divided, and
// `Projection.MissingSegmentation` says so. A refusal is the config's error
// (`Err`), and the setter chains (D1534).
func (c *Config) Segmentation(tag, format string, words []byte) *Config {
	return c.kept(registered(func() error { return c.segmentation(tag, format, words) }))
}

func (c *Config) segmentation(tag, format string, words []byte) error {
	if c.hyph == nil {
		c.hyph = port.NewCells()
	}
	msg := port.NewBytes()
	if segreg.SrRegister(c.hyph, []byte(tag), []byte(format), words, msg) != 1 {
		return configError(string(msg.V))
	}
	return nil
}

// Pack registers a resource pack (SPEC 5.3 "Resource packs", B15): one
// file -- `nome-pack-NAME.nomepack`, a nome release artifact, or what
// `nome resources fetch NAME` assembles -- carrying a language's or a
// region's hyphenation dictionaries (each as `Hyphenation` registers one, for
// its tag), its segmentation dictionaries (as `Segmentation` does), its pack fonts (each as `FontPack` registers one) and their
// licence notices. Kin checks the whole pack before anything is registered:
// a malformed pack, a dictionary nome cannot read or a face that is not the
// pinned one is an error naming it, and the config is then unchanged. A
// later registration for a tag replaces an earlier one, whichever call made
// it. Nothing is fetched. A refusal is the config's error (`Err`, and `New`
// returns it), and the setter chains (D1534).
func (c *Config) Pack(pack []byte) *Config {
	return c.kept(registered(func() error { return c.pack(pack) }))
}

func (c *Config) pack(pack []byte) error {
	if c.hyph == nil {
		c.hyph = port.NewCells()
	}
	entries, msg := port.NewCells(), port.NewBytes()
	if respack.RpRegister(pack, c.hyph, entries, msg) != 1 {
		return configError(string(msg.V))
	}
	stride := respack.RpStride()
	for e := int32(0); e+stride <= port.CellsLen(entries); e += stride {
		if port.CellsAt(entries, e+respack.RpFKind()) != respack.RpFont() {
			continue
		}
		key := port.CellsAt(entries, e+respack.RpFKey())
		name := pack[key : key+port.CellsAt(entries, e+respack.RpFKeyLen())]
		data := port.CellsAt(entries, e+respack.RpFData())
		c.fontPack(bundledfonts.BfPackId(name), append([]byte(nil), pack[data:data+port.CellsAt(entries, e+respack.RpFDataLen())]...))
	}
	return nil
}

// Packs sets who answers this config's pack requests (D1462, packs.go): what
// a render's warnings need from nome's catalogue, obtained, registered on a
// copy of the config and rendered again by `Render`. Nil (the default) asks
// nothing.
func (c *Config) Packs(p *Packs) *Config { c.answer = p; return c }

// Executor sets where this config's renders run their independent units
// (PP0, D1472). Nil, the default, runs them one after another on the
// rendering goroutine -- the byte reference -- and any executor gives the same
// bytes. Today the units are a resolve's image decodes; the per-page and
// per-paragraph jobs (B21's PP1-PP6) join as they land.
func (c *Config) Executor(e Executor) *Config { c.executor = e; return c }

// Threads sets the stock executor at k workers (`Workers(k)`); 0 and 1 are
// the serial default. Any k gives the same bytes.
func (c *Config) Threads(k int) *Config {
	c.executor = nil
	if k > 1 {
		c.executor = Workers(k)
	}
	return c
}

// Provider registers where an expander's `acquire` goes -- SPEC §2.0.2.
// Nothing is registered by default, and with none an `acquire` answers nil
// rather than failing: a component asking for something this embedder does
// not supply is not an error.
func (c *Config) Provider(p Provider) *Config {
	c.provider = p
	return c
}

type schemeResolver struct {
	scheme string
	fn     resources.Resolver
}

// Resolver registers where a scheme's bytes come from -- SPEC §5.3 rule 1's
// other side. Nothing is registered by default, and an unregistered scheme is
// a NAMED ERROR rather than an empty resource (rule 2), which is the
// registry's own rule and is gated by `bb resources`.
func (c *Config) Resolver(scheme string, f resources.Resolver) *Config {
	c.resolvers = append(c.resolvers, schemeResolver{scheme, f})
	return c
}

// FontPack registers an optional font pack: `arabic`, `hebrew`,
// `devanagari`, `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc`
// (SPEC 5.3). `font` is the pack's unmodified regular face, checked here
// against the catalogue's pinned length and CRC-32; a mismatch or an unknown
// pack name is the config's error (`Err`, and `New` returns it). The pack's family joins the `nome-font:` catalogue, so
// `font-family: "Noto Sans Arabic"` loads it on demand; a config without the
// call behaves as it always did. The bytes consume resource byte grants and
// no external-fetch grant.
func (c *Config) FontPack(pack string, font []byte) *Config {
	return c.guard(func() { c.checkedFontPack(pack, font) })
}

func (c *Config) checkedFontPack(pack string, font []byte) *Config {
	id := bundledfonts.BfPackId([]byte(pack))
	if id < 0 {
		panic(fmt.Sprintf("`%s` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.", pack))
	}
	if bundledfonts.BfCheck(id, font) != 1 {
		panic("font-pack-integrity: `" + pack + "` is not the pinned face")
	}
	return c.fontPack(id, font)
}

// fontPack keeps a checked pack face.
func (c *Config) fontPack(id int32, font []byte) *Config {
	if c.packs == nil {
		c.packs = map[int32][]byte{}
		packs := c.packs
		c.Resolver("nome-font", func(url string) resources.Outcome {
			if b, ok := packs[bundledfonts.BfId([]byte(url))]; ok {
				return resources.Outcome{Kind: resources.Found, Bytes: b}
			}
			return resources.Outcome{Kind: resources.Absent}
		})
	}
	if _, again := c.packs[id]; !again {
		cs := port.NewCells()
		n := bundledfonts.BfPackFill(id, cs)
		b := make([]byte, n)
		for i := int32(0); i < n; i++ {
			b[i] = byte(port.CellsAt(cs, i))
		}
		c.Sheet(string(b), 0)
	}
	c.packs[id] = append([]byte(nil), font...)
	return c
}

type cfgSheet struct {
	css    string
	origin int32
}

// NewConfig is the default set: a screen-sized viewport, a 16px root and
// HTML's user-agent stylesheet.
//
// THE USER-AGENT SHEET IS IN THE DEFAULTS because `display`'s initial value
// is `inline`: a document cascaded without one has no blocks in it, `<head>`
// renders and `<li>` is not a list item, so a config that omitted it would
// answer nonsense rather than answer less. An embedder that wants its own
// builds a `Config` literal instead, which is the only way to get none.
func NewConfig() *Config {
	c := &Config{
		ViewportWidth:    800 * 64,
		ViewportHeight:   600 * 64,
		RootFontSize:     16 * 64,
		DevicePixelRatio: srcset.SsOne(),
	}
	return c.Sheet(UserAgentSheet(), 0)
}

// UserAgentSheet is HTML's rendering section as CSS text — the bytes
// `nome.uasheet` holds, which every arm shares so that four cascades can be
// compared. It is exported because an embedder replacing it wants to read it
// first, and because a test that wants a document with no sheet at all has
// to be able to say so by not asking for this one.
func UserAgentSheet() string {
	cs := port.NewCells()
	n := ua.UaFill(cs)
	b := make([]byte, n)
	for i := int32(0); i < n; i++ {
		b[i] = byte(port.CellsAt(cs, i))
	}
	return string(b)
}

// QuirksSheet is the five blocks of HTML's rendering section that apply only
// in quirks mode, as CSS text.
//
// A SECOND SHEET RATHER THAN A FLAG ON THE FIRST, because a condition on a
// whole block is what a second sheet IS: a standards-mode document never sees
// these at all, and a quirks-mode one gets them at the same origin after the
// sheet they qualify. Whether after matters is unobservable today -- the two
// never declare one property on one element at one specificity -- and
// `test/engine/README.md` says so rather than claiming a row proves it.
// Exported for the same reason `UserAgentSheet` is: an embedder replacing
// either wants to read it first.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func QuirksSheet() string {
	cs := port.NewCells()
	n := ua.QuirksFill(cs)
	b := make([]byte, n)
	for i := int32(0); i < n; i++ {
		b[i] = byte(port.CellsAt(cs, i))
	}
	return string(b)
}

// HintsSheet is the six blocks of HTML's rendering section that are
// presentational hints, as CSS text, with every selector wrapped in
// `:where()`.
//
// AT THE AUTHOR ORIGIN AND NOT THE UA ONE, which is HTML's own sentence:
// "the author-level zero-specificity presentational hints part of the CSS
// cascade". An `<img align=left>` must lose to an author's
// `img { float: none }`, and it does -- zero is the smallest specificity
// there is, and the sheet goes in before any author sheet so order settles a
// tie with another zero.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func HintsSheet() string {
	cs := port.NewCells()
	n := ua.HintsFill(cs)
	b := make([]byte, n)
	for i := int32(0); i < n; i++ {
		b[i] = byte(port.CellsAt(cs, i))
	}
	return string(b)
}

// EncodingSheet is the one block of HTML's rendering section that applies
// only when the document's character encoding is ISO-8859-8.
//
// VISUAL-ORDER HEBREW is what that encoding is: the bytes are already in
// display order, so the bidi algorithm must not reorder them a second time,
// and the block says so by overriding it everywhere except in the form
// controls a user types into.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func EncodingSheet() string {
	cs := port.NewCells()
	n := ua.EncodingFill(cs)
	b := make([]byte, n)
	for i := int32(0); i < n; i++ {
		b[i] = byte(port.CellsAt(cs, i))
	}
	return string(b)
}

// isVisualHebrew is whether an encoding name is ISO-8859-8.
//
// THE CANONICAL NAME AND NOT A LABEL. The Encoding Standard gives this
// encoding half a dozen labels -- `visual`, `iso-ir-138`, `csiso88598e` and
// the rest -- and resolving one to the other is a table that belongs with
// whoever DECODED the bytes, which is not nome: by the time a document
// reaches `Expand` it is already text. So the config names the encoding the
// Standard calls it, and this compares that, ASCII-case-insensitively as
// every other name in CSS is compared.
func isVisualHebrew(name string) bool {
	return strings.EqualFold(name, "ISO-8859-8")
}

// Expander registers one, with an optional version token.
//
//	config.Expander("x-card", fn)          // never reported stale
//	config.Expander("x-card", fn, "v3")    // staleness detected
//
// A second registration of one name REPLACES the first rather than being
// refused, because a config is built up and the last word is the embedder's.
func (c *Config) Expander(name string, fn Expander, token ...string) *Config {
	r := registration{name: name, fn: fn}
	if len(token) > 0 {
		r.token, r.hasToken = token[0], true
	}
	for i := range c.expanders {
		if c.expanders[i].name == name {
			c.expanders[i] = r
			return c
		}
	}
	c.expanders = append(c.expanders, r)
	return c
}

// Generator registers a generator for a custom element name (BG3a, D1698;
// generator.go has the types and the loop). open is
// called with the element's context when the element is expanded and answers
// its Frame and its Generator, or an error (`generator-failed`). A generator
// is an expander: a later Expander or Generator of the same name replaces it,
// and Token works as an expander's.
//
//	cfg.Generator("x-ledger", func(ctx *nome.Context) (nome.Frame, nome.Generator, error) {
//		return nome.Frame{Head: head, Tail: tail}, &ledger{rows: rows}, nil
//	}, nome.GenOptions{Token: "ledger@1"})
func (c *Config) Generator(name string, open func(ctx *Context) (Frame, Generator, error), opts ...GenOptions) *Config {
	var o GenOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	r := registration{name: name, gen: &genReg{open: open, replayable: o.Replayable}}
	if len(opts) > 0 && o.Token != "" {
		r.token, r.hasToken = o.Token, true
	}
	for i := range c.expanders {
		if c.expanders[i].name == name {
			c.expanders[i] = r
			return c
		}
	}
	c.expanders = append(c.expanders, r)
	return c
}

// Engine keeps an immutable registry and synchronized parsed-asset storage.
type Engine struct {
	svgMu    sync.Mutex
	svgCache *port.Cells
	cfg      *Config
	byName   map[string]Expander
	gens     map[string]*genReg
}

// New builds an engine from a config. The config is copied, so that an
// embedder holding one may keep configuring it without changing an engine
// already made.
// settingNamed is the one place the EMBEDDER'S SPELLINGS live.
//
// WHY HERE AND NOT IN KIN: a spelling is a fact about how people write things
// down, and the core holds numbers. `PDF/A-2a` is two numbers and
// `flip-long-edge` is one, and WHICH numbers is `nome.conform`'s and
// `nome.extension`'s business -- so this maps words to those modules' own
// constants and owns no values of its own. D809.
func settingNamed(name, value string) map[int32]int32 {
	bad := func(what, allowed string) map[int32]int32 {
		panic(fmt.Sprintf("`%s` is not a %s nome knows. Say one of: %s. A "+
			"spelling nome does not recognise is an error rather than a "+
			"default, because the alternative is a document that looks "+
			"finished.", value, what, allowed))
	}
	switch name {
	// THE CONFORMANCE CLAIM IS TWO SETTINGS IN ONE WORD, because that is how it
	// is written down: `PDF/A-2a` is a part AND a level, and there is no such
	// document as `level a` on its own (`cn-claim` drops a level with no part).
	case "conformance":
		claims := map[string][2]int32{
			"none":     {conform.CnNoPart(), conform.CnLevelB()},
			"PDF/A-1b": {conform.CnPdfa1(), conform.CnLevelB()},
			"PDF/A-1a": {conform.CnPdfa1(), conform.CnLevelA()},
			"PDF/A-2b": {conform.CnPdfa2(), conform.CnLevelB()},
			"PDF/A-2u": {conform.CnPdfa2(), conform.CnLevelU()},
			"PDF/A-2a": {conform.CnPdfa2(), conform.CnLevelA()},
			"PDF/A-3b": {conform.CnPdfa3(), conform.CnLevelB()},
			"PDF/A-3u": {conform.CnPdfa3(), conform.CnLevelU()},
			"PDF/A-3a": {conform.CnPdfa3(), conform.CnLevelA()},
		}
		if c, ok := claims[value]; ok {
			return map[int32]int32{
				settings.SkProfilePart():  c[0],
				settings.SkProfileLevel(): c[1],
			}
		}
		return bad("conformance claim", "none, PDF/A-1b, PDF/A-1a, PDF/A-2b, "+
			"PDF/A-2u, PDF/A-2a, PDF/A-3b, PDF/A-3u, PDF/A-3a")
	// AND PDF/UA IS ITS OWN SETTING, not a level of PDF/A: a document may claim
	// both, one, or neither, which is why `cn-claim` carries it in a bit of its
	// own rather than as a fourth level.
	case "pdf-ua":
		if value == "yes" {
			return map[int32]int32{settings.SkProfileUa(): 1}
		}
		if value == "no" {
			return map[int32]int32{settings.SkProfileUa(): 0}
		}
		return bad("PDF/UA claim", "yes, no")
	case "duplex":
		switch value {
		case "simplex":
			return map[int32]int32{settings.SkDuplex(): extension.XnDuplexSimplex()}
		case "flip-short-edge":
			return map[int32]int32{settings.SkDuplex(): extension.XnDuplexShort()}
		case "flip-long-edge":
			return map[int32]int32{settings.SkDuplex(): extension.XnDuplexLong()}
		}
		return bad("duplex setting", "simplex, flip-short-edge, flip-long-edge")
	case "imposition":
		if value == "cut" {
			return map[int32]int32{settings.SkMode(): impose.ImCut()}
		}
		if value == "fold" {
			return map[int32]int32{settings.SkMode(): impose.ImFold()}
		}
		return bad("imposition", "cut, fold")
	case "output-format":
		switch value {
		case "pdf":
			return map[int32]int32{settings.SkOutputFormat(): 0}
		case "png":
			return map[int32]int32{settings.SkOutputFormat(): 1}
		case "svg":
			return map[int32]int32{settings.SkOutputFormat(): 2}
		}
		return bad("output format", "pdf, png, svg")
	case "svg-text":
		switch value {
		case "text":
			return map[int32]int32{settings.SkSvgText(): 0}
		case "outline":
			return map[int32]int32{settings.SkSvgText(): 1}
		}
		return bad("SVG text", "text, outline")
	// VT-101: the quality preset; today it picks the raster tier.
	case "quality":
		q := settings.SkQualityOf([]byte(value))
		if q < 0 {
			return bad("quality preset", "thumbnail, draft, preview, review, master")
		}
		return map[int32]int32{settings.SkQuality(): q}
	case "raster-dpi":
		dpi, err := strconv.ParseInt(value, 10, 32)
		if err != nil || settings.SkHolds(settings.SkRasterDpi(), int32(dpi)) != 1 {
			return bad("raster DPI", "an integer from 1 through 2400")
		}
		return map[int32]int32{settings.SkRasterDpi(): int32(dpi)}
	case "filter-dpi":
		dpi, err := strconv.ParseInt(value, 10, 32)
		if err != nil || settings.SkHolds(settings.SkFilterDpi(), int32(dpi)) != 1 {
			return bad("filter DPI", "an integer from 1 through 2400")
		}
		return map[int32]int32{settings.SkFilterDpi(): int32(dpi)}
	// EW2 (D1876): the estimated pages above which an eager ledger renders a
	// page window at a time; 0 windows every document the byte screen admits.
	case "eager-window-pages":
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || settings.SkHolds(settings.SkEagerWindowPages(), int32(n)) != 1 {
			return bad("page count", "an integer from 0 through 1000000")
		}
		return map[int32]int32{settings.SkEagerWindowPages(): int32(n)}
	case "font-sources":
		mode := bundledfonts.BfMode([]byte(value))
		if mode < 0 {
			return bad("font-sources setting", "bundled, bundled+system, system+bundled")
		}
		return map[int32]int32{settings.SkFontSources(): settings.SkFontSourcesCheck(mode)}
	// FILLABLE FORMS (D1294): `interactive` makes HTML controls AcroForm
	// fields; `static`, the default, prints them as marks only.
	case "forms":
		if value == "static" {
			return map[int32]int32{settings.SkForms(): acroform.AfStatic()}
		}
		if value == "interactive" {
			return map[int32]int32{settings.SkForms(): acroform.AfInteractive()}
		}
		return bad("forms setting", "static, interactive")
	case "extensions":
		if value == "on" {
			return map[int32]int32{settings.SkExtensions(): extension.XnOn()}
		}
		if value == "off" {
			return map[int32]int32{settings.SkExtensions(): extension.XnOff()}
		}
		return bad("extensions setting", "on, off")
	// B26 (SPEC 12.4): Prince's names through the compatibility bridge; on
	// implies `extensions` (kin's `sk-extensions-on` reads both).
	case "prince-compat":
		if value == "on" {
			return map[int32]int32{settings.SkPrinceCompat(): 1}
		}
		if value == "off" {
			return map[int32]int32{settings.SkPrinceCompat(): 0}
		}
		return bad("prince-compat setting", "on, off")
	// A NUMBER AND NOT A WORD, and RANGE-CHECKED HERE because the range is
	// `nome.settings`' own: `SkHolds` is the authority and this asks it rather
	// than repeating the bound.
	case "n-up":
		n, err := strconv.Atoi(value)
		if err != nil {
			n = -1
		}
		if settings.SkHolds(settings.SkUp(), int32(n)) != 1 {
			panic(fmt.Sprintf("`%s` is not a number of page boxes nome will put "+
				"on one side of a sheet -- it takes %d to %d. Beyond that a "+
				"page box is a thumbnail, and a caller that wants thumbnails "+
				"wants an image.", value, settings.SkLeast(settings.SkUp()),
				settings.SkMost(settings.SkUp())))
		}
		return map[int32]int32{settings.SkUp(): int32(n)}
	}
	panic(fmt.Sprintf("`%s` is not a setting nome has. It has: conformance, "+
		"pdf-ua, duplex, imposition, extensions, prince-compat, n-up, font-sources, forms, "+
		"encryption, user-password, owner-password, permissions, factur-x, "+
		"object-streams, output-format, raster-dpi, filter-dpi, svg-text, eager-window-pages, quality, "+
		"time, strict-timeline, frame-size, output-scale.", name))
}

// Setting records a job setting BY THE NAME AN EMBEDDER WOULD USE -- SPEC 2.2,
// 2.3, 12.2. `Setting("conformance", "PDF/A-2a")`,
// `Setting("duplex", "flip-long-edge")`, `Setting("n-up", "4")`.
//
// ONE WORD MAY BE TWO SETTINGS: `PDF/A-2a` is a part AND a level.
//
// A name or value nome does not have is the config's error (`Err`; `New`
// returns it), not a panic (D1484).
func (c *Config) Setting(name, value string) *Config {
	return c.guard(func() { c.setting(name, value) })
}

func (c *Config) setting(name, value string) {
	if c.sceneSetting(name, value) {
		return
	}
	// A JOB SETTING THAT IS NOT A NUMBER (D1300) goes to `nome.pdfjob`, which
	// checks the value and refuses a misspelling by name.
	if kind := pdfjob.JbFind([]byte(name)); kind >= 0 {
		if c.job == nil {
			c.job = port.NewCells()
		}
		pdfjob.JbSet(c.job, kind, []byte(value))
		return
	}
	if c.settings == nil {
		c.settings = map[int32]int32{}
	}
	for k, v := range settingNamed(name, value) {
		c.settings[k] = v
	}
}

// Attachment is a file the PDF carries (D1300): an embedded file, and an
// associated file of the document (ISO 32000-2 14.13). MIME defaults to
// application/octet-stream, Relationship (Source, Data, Alternative,
// Supplement, EncryptedPayload, FormData, Schema, Unspecified) to
// Unspecified; Modified is UTC `YYYY-MM-DDTHH:MM:SSZ` or empty.
type Attachment struct {
	Name         string
	Data         []byte
	MIME         string
	Relationship string
	Description  string
	Modified     string
}

// Attach adds a file to embed. With `Setting("factur-x", "EN 16931")` and
// `Setting("conformance", "PDF/A-3b")`, an attachment named `factur-x.xml`
// makes a Factur-X / ZUGFeRD invoice.
func (c *Config) Attach(a Attachment) *Config {
	return c.guard(func() {
		if c.job == nil {
			c.job = port.NewCells()
		}
		pdfjob.JbAttach(c.job, []byte(a.Name), a.Data, []byte(a.MIME), []byte(a.Relationship),
			[]byte(a.Description), []byte(a.Modified))
	})
}

// OutputIntent sets the ICC profile of the press the PDF is for (B13): a CMYK
// output profile whose bytes the file embeds as its PDF/X output intent and
// converts sRGB colour to, with `Setting("pdf-x", "PDF/X-4")` or
// `Setting("color-conversion", "cmyk")`. nome ships no press profile; see
// docs/settings.md#cmyk-and-pdfx.
func (c *Config) OutputIntent(profile []byte) *Config {
	return c.guard(func() {
		if c.job == nil {
			c.job = port.NewCells()
		}
		pdfjob.JbIntent(c.job, profile)
	})
}

// SettingOf returns this config's choice, or the environment/Kin default.
// Other engines never supply defaults for this config.
//
// Unspecified choices follow the same environment/default route as renders.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (c *Config) SettingOf(kind int32) int32 {
	if v, ok := c.settings[kind]; ok {
		return v
	}
	leave := port.NewExecutionContext(nil, nil).Enter()
	defer leave()
	return port.SettingOf(kind)
}

// Limit configures a bound by its lowercase NOME_LIMIT_* name. A name nome
// does not have is the config's error (`Err`; `New` returns it).
func (c *Config) Limit(name string, value int32) *Config {
	return c.guard(func() {
		kind := limits.LkFind([]byte(name))
		if kind < 0 {
			panic(fmt.Sprintf("`%s` is not a limit nome has.", name))
		}
		if c.limits == nil {
			c.limits = map[int32]int32{}
		}
		c.limits[kind] = value
	})
}

// New freezes configured inputs in an immutable execution context. Native
// thread scopes bind that context at every SDK entry and restore it on exit.
//
// The config's first refusal (`Config.Err`) is New's error, and no engine is
// built (D1484).
func New(cfg *Config) (e *Engine, err error) {
	if cfg != nil && cfg.err != nil {
		return nil, cfg.err
	}
	defer recovered(&err)
	return newEngine(cfg), nil
}

func newEngine(cfg *Config) *Engine {
	installHeapFloor()
	// Default the config before installing its settings.
	if cfg == nil {
		cfg = NewConfig()
	}
	copied := *cfg
	copied.settings = maps.Clone(cfg.settings)
	copied.limits = maps.Clone(cfg.limits)
	copied.job = port.NewCells()
	if cfg.job != nil {
		port.CellsAppend(copied.job, cfg.job, 0, port.CellsLen(cfg.job))
	}
	pack := port.NewBytes()
	if cfg.hyph != nil {
		hyphenreg.HrPack(cfg.hyph, pack)
	}
	// KEPT, a copy: a render whose pack requests were answered builds the
	// next engine from it (`Engine.packed`).
	copied.hyph = nil
	if cfg.hyph != nil {
		copied.hyph = port.NewCells()
		port.CellsAppend(copied.hyph, cfg.hyph, 0, port.CellsLen(cfg.hyph))
	}
	copied.execution = port.NewExecutionContext(copied.settings, copied.limits).WithHyphenation(pack.V).WithExecutor(copied.executor).WithRaster(copied.raster)
	// NOT PUBLISHED as the process's unscoped defaults (D1495): an engine's limits and
	// settings are its own calls', entered per call, so a later engine -- or a raw port
	// read -- never finds an earlier engine's.
	copied.expanders = append([]registration(nil), cfg.expanders...)
	copied.resolvers = append([]schemeResolver(nil), cfg.resolvers...)
	e := &Engine{cfg: &copied, byName: map[string]Expander{}, gens: map[string]*genReg{}, svgCache: port.NewCells()}
	for _, r := range copied.expanders {
		if r.gen != nil {
			// A GENERATOR IS AN EXPANDER to the fixpoint, which asks
			// `byName` whether anything is registered at all.
			e.gens[r.name] = r.gen
			e.byName[r.name] = nil
			continue
		}
		e.byName[r.name] = r.fn
	}
	return e
}

// registryFor interns the engine's registrations into a DOCUMENT'S text
// arena.
//
// PER DOCUMENT, NOT PER ENGINE, and the reason is `nome.registry`'s own: a
// registry row is a RUN IN THE CALLER'S TEXT ARENA -- the same one the DOM
// interns tag names into -- so that comparing a registration against an
// element is comparing two runs and nothing is copied twice. A registry
// interned into an arena of its own compares against nothing, which is what
// the first version of this did: every expander was registered and none was
// ever reached.
func (e *Engine) registryFor(d *Document) *port.Cells {
	reg := port.NewCells()
	for _, r := range e.cfg.expanders {
		nb := []byte(r.name)
		// A NEGATIVE SPAN IS NO TOKEN, which is not the same as an empty one
		// (SPEC §2.0.1).
		tat, tspan := int32(0), int32(-1)
		if r.hasToken {
			tat = int32(len(nb))
			nb = append(nb, []byte(r.token)...)
			tspan = int32(len(r.token))
		}
		registry.Register(reg, d.Text, nb, 0, int32(len(r.name)), tat, tspan)
	}
	return reg
}

// registryComment is the `<!--nome:registry …-->` that records what this
// engine's registry is, or "" when there is nothing registered.
//
// BUILT THROUGH `annot/write-registry` rather than by joining strings,
// because a name or a token may need escaping and the rule for that is
// SPEC §2.0.1's closed list (D183, D184). A host that spelled the comment
// itself would be a second implementation of it.
func (e *Engine) registryComment() string {
	if len(e.cfg.expanders) == 0 {
		return ""
	}
	reg, text := port.NewCells(), port.NewCells()
	for _, r := range e.cfg.expanders {
		nb := []byte(r.name)
		tat, tspan := int32(0), int32(-1)
		if r.hasToken {
			tat = int32(len(nb))
			nb = append(nb, []byte(r.token)...)
			tspan = int32(len(r.token))
		}
		registry.Register(reg, text, nb, 0, int32(len(r.name)), tat, tspan)
	}
	out := port.NewCells()
	annot.WriteRegistry(out, reg, text)
	var sb strings.Builder
	sb.WriteString("<!--")
	for i := int32(0); i < port.CellsLen(out); i++ {
		sb.WriteRune(rune(port.CellsAt(out, i)))
	}
	sb.WriteString("-->")
	return sb.String()
}

// Sheet supplies a stylesheet at an origin — 0 for a user-agent sheet, 1 for
// a user sheet. An author sheet comes from the document.
//
// A CONFIG FROM NewConfig ALREADY HAS ONE at origin 0: HTML's rendering
// section, generated into `nome.uasheet` from the vendored spec. A sheet
// added here follows it and, at the same origin, wins the ties — which is
// what an embedder replacing one of its rules wants and is document order
// doing the work, not a special case.
func (c *Config) Sheet(css string, origin int32) *Config {
	c.sheets = append(c.sheets, cfgSheet{css, origin})
	return c
}

// ------------------------------------ the raster port (seam v3, VT-100..VT-106)

// RasterBackend makes the sessions that draw raster units -- PNG pages, the
// raster islands of PDF and SVG pages, filter primitives -- from their raster
// tape v3 streams (docs/raster-backend.md). nome hands a unit to the backend
// when the `quality` setting is a fast preset (`thumbnail`, `draft`,
// `preview`, the default) and the backend declares every capability the unit
// uses and every word of its frame format (`Capabilities`); the built-in
// rasteriser draws it otherwise, and always at `review` and `master`. A
// session is opened at a render's first unit and closed when the render
// ends; the resources a unit names are defined on it once, by content id.
// `Concurrency` "serial" runs every session call on one goroutine;
// "concurrent" lets Render run on several at once (PNG pages are executor
// units). An error, a panic or a wrong answer fails the render with an
// *Error named `raster-backend-failed`; there is no retry on the built-in. A
// session that also has `RasterNotice(note string)` (RasterNoticer) hears, a
// sentence a unit, which rasteriser drew it and why. OUTPUT IDENTITY IS PER
// BACKEND: the built-in's bytes are the reference, and every gate runs on it.
type RasterBackend = port.RasterBackend

// RasterSession is a backend's state for one render or scene.
type RasterSession = port.RasterSession

// RasterUnit is one unit a session draws.
type RasterUnit = port.RasterUnit

// RasterResource is a font, image, picture or gradient a unit names by id.
type RasterResource = port.RasterResource

// RasterDamage is a frame's changed-region hint.
type RasterDamage = port.RasterDamage

// RasterRect is a device-pixel rectangle.
type RasterRect = port.RasterRect

// RasterFrameFormat is the pixel format a unit is drawn and answered in.
type RasterFrameFormat = port.RasterFrameFormat

// RasterNoticer is RasterSession's optional diagnostic method.
type RasterNoticer = port.RasterNoticer

// RasterBackend sets the backend this config's renders hand their raster
// units to. Nil, the default, is the built-in for every unit.
func (c *Config) RasterBackend(b RasterBackend) *Config {
	c.raster = nil
	if b != nil {
		c.raster = rasterInstall(b)
	}
	return c
}

// RasterCapabilities is every capability word raster tape defines, in bit order.
func RasterCapabilities() []string {
	var out []string
	for k := int32(0); k < rastertape.RtCaps(); k++ {
		if k == 18 {
			continue
		}
		b := port.NewBytes()
		rastertape.RtCapName(k, b)
		out = append(out, string(b.V))
	}
	return out
}

func rasterInstall(b RasterBackend) *port.RasterInstall {
	var caps int64
	for _, w := range b.Capabilities() {
		if k := rastertape.RtCapOf([]byte(w)); k >= 0 {
			caps |= 1 << k
		}
	}
	return &port.RasterInstall{Backend: b, Caps: caps, Serial: b.Concurrency() == "serial"}
}

// TapeBackend is `builtin-tape`: the built-in rasteriser behind the port,
// drawing the units it is handed from the resources its session was given.
// It declares every capability (each format but the display one's words
// excepted: it draws the display format) and gives the built-in's bytes --
// the reference a conformance kit compares another backend against, and the
// proof that lowering to raster tape loses nothing (D1727). It honours a
// changed-region hint, redrawing only the regions.
func TapeBackend() RasterBackend { return tapeBackend{} }

type tapeBackend struct{}

func (tapeBackend) Name() string { return "builtin-tape" }
func (tapeBackend) Capabilities() []string {
	var out []string
	for k := int32(0); k < rastertape.RtCaps(); k++ {
		if k == 18 || (k >= 37 && k != 45) {
			continue
		}
		b := port.NewBytes()
		rastertape.RtCapName(k, b)
		out = append(out, string(b.V))
	}
	return out
}
func (tapeBackend) Concurrency() string { return "concurrent" }
func (tapeBackend) Open() (RasterSession, error) {
	return &tapeSession{store: port.NewCells()}, nil
}

type tapeSession struct {
	mu    sync.RWMutex
	store *port.Cells
	faces [][]byte
}

var tapeKinds = map[string]int32{"empty": 0, "font": 1, "image": 2, "picture": 3, "gradient": 4}

func wordsOf(b []byte) *port.Cells {
	c := port.NewCells()
	for i := 0; i+3 < len(b); i += 4 {
		port.CellsPush(c, int32(uint32(b[i])|uint32(b[i+1])<<8|uint32(b[i+2])<<16|uint32(b[i+3])<<24))
	}
	return c
}

func (s *tapeSession) Define(r RasterResource) error {
	kind, ok := tapeKinds[r.Kind]
	if !ok || len(r.Data)%4 != 0 && r.Kind != "font" {
		return errors.New("not a raster resource")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hi, lo := int32(uint32(r.ID>>32)), int32(uint32(r.ID))
	if r.Kind == "font" {
		s.faces = append(s.faces, r.Data)
		rastertape.RtStorePut(s.store, kind, hi, lo, int32(len(s.faces)-1), 0, 0, port.NewCells())
		return nil
	}
	rastertape.RtStorePut(s.store, kind, hi, lo, int32(r.Width), int32(r.Height), int32(r.Flags), wordsOf(r.Data))
	return nil
}

func (s *tapeSession) Render(u RasterUnit, dst []byte) error {
	t := wordsOf(u.Tape)
	if len(u.Tape)%4 != 0 || rastertape.RtValid(t) == 0 || u.Width != int(t.V[3]) || u.Height != int(t.V[4]) ||
		len(dst) != u.Width*u.Height*4 {
		return errors.New("not a raster tape stream in a format builtin-tape answers")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	pixels := port.NewCells()
	var status int32
	switch {
	case rastertape.RtFilterUnit(t) != 0:
		status = filtergraph.FqTapeRender(t, pixels, port.NewCells())
	case u.Damage != nil:
		port.CellsPush(pixels, int32(u.Width))
		port.CellsPush(pixels, int32(u.Height))
		for _, b := range dst {
			port.CellsPush(pixels, int32(b))
		}
		regions := port.NewCells()
		for _, r := range u.Damage.Regions {
			port.CellsPush(regions, int32(r.X0))
			port.CellsPush(regions, int32(r.Y0))
			port.CellsPush(regions, int32(r.X1))
			port.CellsPush(regions, int32(r.Y1))
		}
		status = rastertape.RtRenderRegions(t, s.store, s.faces, regions, pixels, port.NewCells())
	default:
		status = rastertape.RtRender(t, s.store, s.faces, pixels, port.NewCells())
	}
	if status < 0 || len(pixels.V) != len(dst)+2 {
		return errors.New("the built-in did not draw the unit")
	}
	for i := range dst {
		dst[i] = byte(pixels.V[i+2])
	}
	return nil
}

func (s *tapeSession) Close() error { return nil }

func init() {
	// D1728: `NOME_RASTER_BACKEND=builtin-tape`, the gates' poke from outside.
	port.EnvRasterBackend = func(name string) *port.RasterInstall {
		if name == "builtin-tape" {
			return rasterInstall(TapeBackend())
		}
		return nil
	}
	port.RasterWord = func(field, code int32) string {
		b := port.NewBytes()
		if field < 0 {
			rasterroute.RrUnitWord(code, b)
		} else {
			frameformat.FfWord(field, code, b)
		}
		return string(b.V)
	}
}
