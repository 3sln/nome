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
	"strings"

	"nome/annot"
	"nome/dom"
	"nome/port"
	"nome/srcset"
	"nome/registry"
	"nome/resources"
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
}

// A Config is what an engine is built from. Ports are supplied here with a
// default set; an embedder that wants a sandboxed resource loader, a fixed
// clock or its own font source replaces one and keeps the rest.
type Config struct {
	expanders []registration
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
	BaseURL   string
	resolvers []schemeResolver
}

type schemeResolver struct {
	scheme string
	fn     resources.Resolver
}

// Resolver registers where a scheme's bytes come from -- SPEC §5.3 rule 1's
// other side. Nothing is registered by default, and an unregistered scheme is
// a NAMED ERROR rather than an empty resource (rule 2), which is the
// registry's own rule and is gated by `bb resources`.
func (c *Config) Resolver(scheme string, f resources.Resolver) {
	c.resolvers = append(c.resolvers, schemeResolver{scheme, f})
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

// An Engine holds the ports and the registry. It is a value: its registry
// does not change after construction.
type Engine struct {
	cfg    *Config
	byName map[string]Expander
}

// New builds an engine from a config. The config is copied, so that an
// embedder holding one may keep configuring it without changing an engine
// already made.
func New(cfg *Config) *Engine {
	if cfg == nil {
		cfg = NewConfig()
	}
	copied := *cfg
	copied.expanders = append([]registration(nil), cfg.expanders...)
	copied.resolvers = append([]schemeResolver(nil), cfg.resolvers...)
	e := &Engine{cfg: &copied, byName: map[string]Expander{}}
	for _, r := range copied.expanders {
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
