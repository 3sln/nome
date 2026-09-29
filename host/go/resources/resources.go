// The Go half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
package resources

import (
	"fmt"
	"nome/dataurl"
	"nome/limits"
	"nome/port"
	"nome/url"
)

// The kinds an Outcome may be. DENIAL IS NOT ABSENCE, which is SPEC 5.3's
// rule 5: "this exists and you may not have it" and "there is nothing here"
// are different facts about a document, and a pipeline that conflated them
// could not tell a permissions bug from a typo.
const (
	Found      = 0
	Absent     = 1
	Denied     = 2
	Failed     = 3
	NoResolver = 4
	BadURL     = 5
	// Deferred is NO ANSWER YET (rule 8). The host has not finished, which is
	// a fact about the HOST and not about the resource -- so it is the one
	// outcome that may be asked again, and the one the cache does not keep.
	//
	// A HOST THAT CAN BLOCK NEVER PRODUCES IT, and this one can: a Go resolver
	// waits on its own work and answers bytes. The kind exists because a
	// resolver is called synchronously from inside the resolve phase and one
	// target cannot block there (SPEC 2.0.3), and because the two halves must
	// number the outcomes the same way or `bb resources` would be comparing
	// different vocabularies.
	Deferred = 6
)

// Outcome is a struct rather than an interface because Go's zero value for an
// interface is nil, and a resolver that forgot to answer would then look like
// a resolver that found nothing -- which is the exact distinction rule 5 is
// about.
type Outcome struct {
	Kind    int
	Bytes   []byte
	Message string
}

func (o Outcome) Len() int {
	if o.Kind == Found {
		return len(o.Bytes)
	}
	return -1
}

type Resolver func(url string) Outcome

type Resources struct {
	base      string
	resolvers map[string]Resolver
	cache     map[string]Outcome
	// How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
	bytes int64
	// How many times a resolver was actually called, which is how the gate
	// sees the cache working rather than taking its word for it.
	Calls int
}

// New takes the config's base URL, or "" for none.
func New(base string) *Resources {
	return &Resources{base: base,
		resolvers: map[string]Resolver{},
		cache:     map[string]Outcome{}}
}

// Resolver is `config.resolver("org", …)`, SPEC 5.3's own spelling.
func (r *Resources) Resolver(scheme string, f Resolver) {
	r.resolvers[scheme] = f
}

func textOf(c *port.Cells, at, span int32) string {
	b := make([]byte, 0, span)
	for i := at; i < at+span; i++ {
		b = append(b, byte(port.CellsAt(c, i)))
	}
	return string(b)
}

// Resolve answers the absolute form of a reference and its scheme.
//
// RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference inside
// an `org://` document stays inside that scheme, which is rule 3 and is not
// something four hand-written joins would agree about.
func (r *Resources) Resolve(reference string) (string, string, bool) {
	return r.ResolveAgainst(r.base, reference)
}

// ResolveAgainst is the same, against a base the caller names.
//
// A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
// document -- css-values §4.2 -- so `background-image: url(cat.png)` written
// in `css/theme.css` means `css/cat.png` however deep the document sits.
// Nothing else needs this: a `<link href>` and an `<img src>` are written in
// the document and resolve against its base, which is what `Resolve` is.
func (r *Resources) ResolveAgainst(base, reference string) (string, string, bool) {
	out, recs, tmp, in := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	// AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
	// allocate for itself: it maps into one, normalises into a second with
	// a third for the ordering, decodes a label into a fourth and
	// re-normalises it into a fifth.
	i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	var baseRec int32 = -1
	if base != "" {
		at := int32(len(in.V))
		n := url.Clean(in, []byte(base), 0, int32(len(base)))
		b := url.Parse(out, recs, tmp, in, at, at+n, -1, i1, i2, i3, i4, i5)
		if url.Field(recs, b, url.UfValid()) == 1 {
			baseRec = b
		}
	}
	at := int32(len(in.V))
	n := url.Clean(in, []byte(reference), 0, int32(len(reference)))
	rec := url.Parse(out, recs, tmp, in, at, at+n, baseRec, i1, i2, i3, i4, i5)
	if url.Field(recs, rec, url.UfValid()) == 0 {
		return "", "", false
	}
	scheme := textOf(out, url.Field(recs, rec, url.UfSchemeAt()),
		url.Field(recs, rec, url.UfSchemeSpan()))
	sink := port.NewCells()
	url.Serialize(sink, out, recs, rec)
	return textOf(sink, 0, int32(len(sink.V))), scheme, true
}

// Get resolves, dispatches and caches.
func (r *Resources) Get(reference string) Outcome {
	u, scheme, ok := r.Resolve(reference)
	if !ok {
		return Outcome{Kind: BadURL, Message: fmt.Sprintf(
			"`%s` is not a URL, and is not a reference that resolves against `%s` either.",
			reference, r.base)}
	}
	// `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the URL,
	// so there is no resolver to look up and nothing to cache -- the URL is
	// already the storage, and a second copy would double what a large inline
	// image costs.
	if scheme == "data" {
		return r.decodeData(u)
	}
	if hit, seen := r.cache[u]; seen {
		return hit
	}
	f, known := r.resolvers[scheme]
	if !known {
		return Outcome{Kind: NoResolver, Message: fmt.Sprintf(
			"no resolver is registered for the `%s:` scheme in `%s` -- register one, "+
				"or correct the URL. A scheme nome does not know is an error rather "+
				"than an empty resource.", scheme, u)}
	}
	r.Calls++
	out := r.charge(f(u))
	// EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked twice
	// answers the same bytes" (rule 4) is the same rule as "asked twice and
	// denied twice" -- a cache that only remembered successes would make a
	// denial depend on how many times it was asked.
	// AND `Deferred` IS THE ONE IT DOES NOT KEEP, for the same underlying
	// reason `NoResolver` above returns before reaching here: neither is a
	// fact about the resource. Caching "not yet" would make it permanent,
	// which is the opposite of what it says. Rule 8.
	if out.Kind != Deferred {
		r.cache[u] = out
	}
	return out
}

// charge enforces the byte limits of SPEC 5.5, where every byte enters.
//
// TWO BOUNDS AND NOT ONE. A hundred-megabyte font inside a sixty-four-megabyte
// budget should say which RESOURCE was too big, not that the document was --
// so the per-resource bound is checked first and names itself, and the run's
// total is what a thousand small ones trip.
// Charged is the running total of resource bytes this registry has charged.
//
// READ AND SEEDED BY THE CALLER, because SPEC 5.5 says the total is the
// DOCUMENT'S and a document may build more than one registry: the resolve phase
// can run in rounds and `ctx.resource` has one of its own. A bound that reset
// per registry would not be a bound.
func (r *Resources) Charged() int64 { return r.bytes }

// ChargeFrom starts from a total already charged elsewhere. See Charged.
func (r *Resources) ChargeFrom(already int64) { r.bytes = already }

func (r *Resources) charge(o Outcome) Outcome {
	if o.Kind == Found {
		n := int64(len(o.Bytes))
		if n > int64(port.LimitOf(limits.LkResource())) {
			port.LimitBreach(limits.LkResource(), clamp(n))
		}
		r.bytes += n
		if r.bytes > int64(port.LimitOf(limits.LkBytes())) {
			port.LimitBreach(limits.LkBytes(), clamp(r.bytes))
		}
	}
	return o
}

func clamp(n int64) int32 {
	if n > 2147483647 {
		return 2147483647
	}
	return int32(n)
}

func (r *Resources) decodeData(u string) Outcome {
	out, recs, tmp, in := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	// AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
	// allocate for itself: it maps into one, normalises into a second with
	// a third for the ordering, decodes a label into a fourth and
	// re-normalises it into a fifth.
	i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells()
	n := url.Clean(in, []byte(u), 0, int32(len(u)))
	rec := url.Parse(out, recs, tmp, in, 0, n, -1, i1, i2, i3, i4, i5)
	mt, ps, body, text := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
	if dataurl.Process(out, mt, ps, body, text, recs, rec) < 0 {
		return Outcome{Kind: Failed, Message: fmt.Sprintf(
			"`%s` is not a readable data: URL", u)}
	}
	b := make([]byte, 0, len(body.V))
	for _, c := range body.V {
		b = append(b, byte(c))
	}
	return r.charge(Outcome{Kind: Found, Bytes: b})
}
