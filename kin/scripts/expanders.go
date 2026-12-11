// THE GO REFERENCE ARM for `test/engine/expanders.txt`, used by `bb wasm`,
// `bb capi` and `bb pod`.
//
// ONE FILE AND NOT THREE COPIES, which is a reversal. `bb capi` carried its own copy
// on the argument that two gates sharing a program stop being independent checks --
// and that is right about a gate's own harness and wrong about a REFERENCE. Three
// copies of the answers every other arm is compared against is three chances for one
// gate to be measuring something slightly different, and a reference that moves per
// gate is not a reference. A change made for one gate SHOULD change all three.
//
// `kin/scripts/*.go` is already this repository's shape for a per-language arm; this
// is the first one more than one gate reads.

package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"

	"nome/nome"
	"nome/resources"
)

// One case's registrations, in the ORDER THE FILE GAVE THEM, because the registry
// comment records them in that order and a map's iteration order is unspecified.
type reg struct {
	tag                  string
	shadow, kids, state  string
	// `shadow-attr <name>` and `shadow-tag` are answers that READ THE CONTEXT, which
	// is the only way a fixture can say the context reached the right element.
	fromAttr             string
	fromTag              bool
	// `ask <tag>` makes the expander call `ctx.expand` on the first element with
	// that tag and write the ANSWER into its own children.
	ask                  string
	// `fetch <ref>` makes it call `ctx.resource` and write what came back.
	fetch                string
	// `acquire <key>` takes something from the provider and writes it; `give
	// <key>` takes it and gives it back EARLY, which is the half of SPEC §2.0.2's
	// lifecycle the end-of-run sweep cannot show.
	acquire              string
	give                 string
	// `throw <key>` makes the expander acquire and then FAIL, which is the only
	// way to state the half of SPEC §2.0.2 that says the sweep runs even when
	// the run ends in an error.
	throwAfter           string
	// `hold-two <a> <b>` acquires two things and gives back THE FIRST -- the only
	// shape that can say `release` goes by IDENTITY rather than by recency.
	holdTwo              string
	token                string
	hasToken             bool
}

// `ctx.expand` on the first element with a tag, as text -- AND A REFUSAL CAUGHT,
// because a cycle raises (SPEC §2.0.2 refuses rather than breaking one) and what the
// two arms must agree about is THAT it was refused. The message is each host's own:
// two languages' error text is not the claim, and comparing it would make this gate
// fail on wording.
// WHAT A RELATIVE REFERENCE IN `ctx.resource` RESOLVES AGAINST (SPEC §5.3 rule 3),
// the same in both arms.
const expanderBase = "https://example.org/e/"

// The schemes a resource table names, sorted, because a resolver is registered per
// scheme and two arms must register the same ones.
func expSchemes(table map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for u := range table {
		if i := strings.Index(u, ":"); i > 0 && !seen[u[:i]] {
			seen[u[:i]] = true
			out = append(out, u[:i])
		}
	}
	sort.Strings(out)
	return out
}

// A provider that answers from the case's table and LOGS, because the lifecycle --
// every acquisition released, newest first, by the time the run has ended -- is
// otherwise invisible from outside.
type providerLog struct {
	answers   map[string]string
	got, gave int
	order     []string
}

func (p *providerLog) Acquire(key string, options any) any {
	p.got++
	v, ok := p.answers[key]
	if !ok {
		return nil
	}
	// A FRESH POINTER PER ACQUISITION, so that acquiring one key twice is two
	// things: SPEC §2.0.2's release rule is about identity and a shared value
	// would make the two indistinguishable.
	s := v
	return &s
}

func (p *providerLog) Release(thing any) {
	p.gave++
	p.order = append(p.order, thingText(thing))
}

// `Expand` with a failure caught. THE SWEEP HAS ALREADY RUN by the time this
// returns, because `Expand` defers it -- which is the claim, and the provider's log is
// the only thing outside that can see it.
func tryExpand(eng *nome.Engine, src string) (d *nome.Document, why string) {
	defer func() {
		if r := recover(); r != nil {
			why = fmt.Sprintf("%v", r)
		}
	}()
	return mustNome(eng.Expand(src)), ""
}

func thingText(t any) string {
	if t == nil {
		return ""
	}
	if s, ok := t.(*string); ok {
		return *s
	}
	return fmt.Sprintf("%v", t)
}

func askOf(ctx *nome.Context, d *nome.Document, tag string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = "refused"
		}
	}()
	target := int32(-1)
	for _, el := range d.Elements() {
		if d.TagName(el) == tag {
			target = el
			break
		}
	}
	if target < 0 {
		return "no-such-tag"
	}
	r := ctx.Expand(target)
	return fmt.Sprintf("%s has=%v state=%q live=%v", r.Outcome, r.HasState,
		r.State, r.Live)
}

func main() {
	fh, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer fh.Close()
	var props []string
	name := ""
	var regs []*reg
	// A RESOURCE TABLE, RESET PER CASE like the registry above -- what
	// `ctx.resource` reads through.
	res := map[string]string{}
	// AND WHAT THE PROVIDER ANSWERS, also per case.
	prov := map[string]string{}
	find := func(tag string) *reg {
		for _, r := range regs {
			if r.tag == tag {
				return r
			}
		}
		r := &reg{tag: tag}
		regs = append(regs, r)
		return r
	}
	cases := 0
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "props ") {
			props = strings.Fields(t[6:])
			continue
		}
		if strings.HasPrefix(t, "case ") {
			name = strings.TrimSpace(t[5:])
			// THE TABLE RESETS, which is this file's difference from cascade.txt.
			regs = nil
			res = map[string]string{}
			prov = map[string]string{}
			continue
		}
		if strings.HasPrefix(t, "expander ") {
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 3)
			r := find(f[0])
			body := ""
			if len(f) == 3 {
				body = f[2]
			}
			if len(f) >= 2 {
				switch f[1] {
				case "shadow":
					r.shadow = body
				case "children":
					r.kids = body
				case "state":
					r.state = body
				case "shadow-attr":
					r.fromAttr = body
				case "shadow-tag":
					r.fromTag = true
				case "ask":
					r.ask = body
				case "fetch":
					r.fetch = body
				case "acquire":
					r.acquire = body
				case "give":
					r.give = body
				case "throw":
					r.throwAfter = body
				case "hold-two":
					r.holdTwo = body
				case "token":
					r.token = body
					r.hasToken = true
				}
			}
			continue
		}
		if strings.HasPrefix(t, "resource ") {
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 2)
			if len(f) == 2 {
				res[f[0]] = f[1]
			}
			continue
		}
		if strings.HasPrefix(t, "provider ") {
			f := strings.SplitN(strings.TrimSpace(t[9:]), " ", 2)
			if len(f) == 2 {
				prov[f[0]] = f[1]
			}
			continue
		}
		cfg := nome.NewConfig()
		cfg.BaseURL = expanderBase
		log := &providerLog{answers: prov}
		if len(prov) > 0 {
			cfg = cfg.Provider(log)
		}
		table := res
		for _, sch := range expSchemes(table) {
			cfg.Resolver(sch, func(u string) resources.Outcome {
				if b, ok := table[u]; ok {
					return resources.Outcome{Kind: resources.Found,
						Bytes: []byte(b)}
				}
				return resources.Outcome{Kind: resources.Absent}
			})
		}
		for _, r := range regs {
			r := r
			f := func(ctx *nome.Context) nome.Answer {
				a := nome.Answer{Shadow: r.shadow, Children: r.kids,
					State: r.state}
				if r.fromAttr != "" {
					a.Shadow = "<i>" + ctx.Attr(r.fromAttr) + "</i>"
				}
				if r.fromTag {
					a.Shadow = "<i>" + ctx.TagName() + "</i>"
				}
				if r.ask != "" {
					a.Children = "<b>" + askOf(ctx, ctx.Document(),
						r.ask) + "</b>"
				}
				if r.acquire != "" {
					t := ctx.Acquire(r.acquire, nil)
					a.Children = fmt.Sprintf("<b>%s</b>", thingText(t))
				}
				if r.give != "" {
					t := ctx.Acquire(r.give, nil)
					ctx.Release(t)
					// AND RELEASED TWICE ON PURPOSE: SPEC §2.0.2 says a
					// second release is a NO-OP, and the provider's `gave`
					// count is the only thing that can say so.
					ctx.Release(t)
					a.Children = fmt.Sprintf("<b>%s</b>", thingText(t))
				}
				if r.holdTwo != "" {
					keys := strings.Fields(r.holdTwo)
					first := ctx.Acquire(keys[0], nil)
					ctx.Acquire(keys[1], nil)
					// THE FIRST AND NOT THE LAST: a `release` that gave back
					// whatever was most recently acquired would pass every
					// case with one acquisition in it.
					// AND HOW MANY ARE OUTSTANDING WHILE ONE STILL IS,
					// which is the only moment the count can differ from
					// nought: after the run it is always nought, so an
					// `outstanding` that counted every acquisition rather
					// than the unreleased ones would answer the same.
					held := ctx.Document().Outstanding()
					ctx.Release(first)
					a.Children = fmt.Sprintf("<b>%s held=%d then=%d</b>",
						thingText(first), held,
						ctx.Document().Outstanding())
				}
				if r.throwAfter != "" {
					ctx.Acquire(r.throwAfter, nil)
					panic("the expander gave up")
				}
				if r.fetch != "" {
					// THE BYTES AND NOT ONLY THEIR LENGTH, which the first
					// version printed: a mutation that read the result at
					// the wrong offset survived, because a wrong offset is
					// the same LENGTH. What a resource read can get wrong
					// is which bytes come back.
					b, ok := ctx.Resource(r.fetch)
					a.Children = fmt.Sprintf("<b>%v %d %s</b>", ok, len(b),
						string(b))
				}
				return a
			}
			if r.hasToken {
				cfg = cfg.Expander(r.tag, f, r.token)
			} else {
				cfg = cfg.Expander(r.tag, f)
			}
		}
		cases++
		fmt.Printf("case %s\n", name)
		// AND A RUN THAT ENDED IN AN ERROR IS STILL A CASE, because SPEC §2.0.2's
		// lifecycle is at its most interesting exactly then: the provider's log
		// is what says the sweep ran, and there is no document left to ask
		// anything else of.
		eng := mustNome(nome.New(cfg))
		doc, why := tryExpand(eng, t)
		if why != "" {
			// AND WHAT IT SAID, because a failed run's MESSAGE is the only
			// thing either host answers about it -- and when the reason is the
			// EMBEDDER's own words, both halves can print them, so a host that
			// mangled or dropped them would differ here.
			fmt.Printf("  run-failed %q\n", why)
			fmt.Printf("  provider got=%d gave=%d order=%s\n", log.got,
				log.gave, strings.Join(log.order, ","))
			continue
		}
		fmt.Printf("  registry-comment %q\n", doc.RegistryComment())
		// AND WHICH SHADOW HOSTS COULD BE LAID OUT LAZILY (BG2a, D1642): a
		// line each, the rule the same kin function on every host and the
		// record (what was applied, what was reached into) each host's own
		// expansion loop's -- so a host that forgot to record a part, or a
		// `ctx.expand` into a shadow tree, answers a different line.
		for _, line := range strings.Split(doc.LazyEligibility(eng), "\n") {
			if line != "" {
				fmt.Printf("  lazy %s\n", line)
			}
		}
		// AND WHAT THE DOCUMENT HAS CHARGED (SPEC §5.5), which is how these
		// arms see that the total is the DOCUMENT'S and not any one
		// registry's: the resolve phase builds one per ROUND and a
		// `ctx.resource` read builds another, so a total that was not carried
		// between them would answer nought here.
		fmt.Printf("  resource-bytes %d\n", doc.ResourceBytes())
		// AND THE LIFECYCLE: how many were taken, how many given back, in what
		// order, and how many are still out by the time the run has ended --
		// which SPEC §2.0.2 says must be nought.
		fmt.Printf("  provider got=%d gave=%d order=%s outstanding=%d\n",
			log.got, log.gave, strings.Join(log.order, ","),
			doc.Outstanding())
		for i, el := range doc.Elements() {
			fmt.Printf("  %d %s\n", i, doc.TagName(el))
			fmt.Printf("    text = %q\n", doc.ChildText(el))
			// WHETHER THERE IS ONE AT ALL, which is a different question from
			// what is in it: an expander that DECLINED a shadow root and one
			// that answered an EMPTY one both give `shadow = ""`, and SPEC
			// §2.0.1 makes those different documents -- the first lets the
			// light children render and the second replaces them with
			// nothing.
			fmt.Printf("    shadow-root = %v\n", doc.ShadowRoot(el) >= 0)
			fmt.Printf("    shadow = %q\n", doc.ShadowText(el))
			// THE RECORD IS A COMMENT AND NOT AN ATTRIBUTE, which the
			// first version of this line got wrong: it read
			// `Attr(el, "nome:expanded")`, got "" for every element of
			// every case, and could not have failed. `Expanded` answers
			// 0, 1 or 2 because SPEC §2.0.1 makes recording NOTHING and
			// recording the EMPTY STRING different facts.
			fmt.Printf("    expanded = %d %q\n", doc.Expanded(el),
				doc.ExpandedState(el))
			for _, p := range props {
				fmt.Printf("    %s = %q\n", p, doc.Value(el, p))
			}
		}
	}
	fmt.Printf("ran %d\n", cases)
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
