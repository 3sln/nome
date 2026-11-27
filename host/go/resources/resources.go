// The Go half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
package resources

import (
	"context"
	"embed"
	"fmt"
	"io"
	"net"
	"net/http"
	"nome/bundledfonts"
 "nome/systemfonts"
	"nome/port"
	"nome/resolverpolicy"
	"nome/resourcepolicy"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed fonts/*.ttf
var bundledBytes embed.FS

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

// Stock resolvers are opt-in. Durations are milliseconds; nil options select
// kin's documented defaults. Policy transitions belong to resolverpolicy.
type FileOptions struct{ Extensions []string }
type HTTPOptions struct {
	AllowHosts        []string
	MaxBytes, Timeout int32
	MaxRedirects      *int32
	DenyPrivateAddrs  *bool
}

func Files(root string, opts FileOptions) Resolver {
	ext := strings.Join(opts.Extensions, "\n")
	if len(opts.Extensions) > 0 && ext == "" {
		ext = "\n"
	}
	return stock(root, ext, "", resolverpolicy.SpDefault(0), resolverpolicy.SpDefault(1), 0, 1, 1)
}

func HTTP(opts *HTTPOptions) Resolver {
	max, timeout, redirects, deny, allow := resolverpolicy.SpDefault(0), resolverpolicy.SpDefault(1), resolverpolicy.SpDefault(2), resolverpolicy.SpDefault(3), ""
	if opts != nil {
		allow = strings.Join(opts.AllowHosts, "\n")
		if len(opts.AllowHosts) > 0 && allow == "" {
			allow = "\n"
		}
		if opts.MaxBytes != 0 {
			max = opts.MaxBytes
		}
		if opts.Timeout != 0 {
			timeout = opts.Timeout
		}
		if opts.MaxRedirects != nil {
			redirects = *opts.MaxRedirects
		}
		if opts.DenyPrivateAddrs != nil && !*opts.DenyPrivateAddrs {
			deny = 0
		}
	}
	return stock("", "", allow, max, timeout, redirects, deny, 0)
}

func stockText(s *port.Cells, slot int32) string {
	b := port.NewBytes()
	resolverpolicy.SpText(s, slot, b)
	return string(port.BytesBlob(b))
}

// realpath with a missing suffix: expose a dangling symlink's canonical target
// to kin before a subsequent read reports ENOENT.
func canonicalCandidate(path string, depth int) (string, error) {
	if depth > 64 {
		return "", fmt.Errorf("too many filesystem links")
	}
	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Abs(real)
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if target, e := os.Readlink(path); e == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		return canonicalCandidate(target, depth+1)
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	real, err = canonicalCandidate(parent, depth+1)
	if err != nil {
		return "", err
	}
	return filepath.Join(real, filepath.Base(path)), nil
}

func stock(root, extensions, allow string, max, timeout, redirects, deny, files int32) Resolver {
	var rootOnce sync.Once
	var canonicalRoot string
	var rootError error
	return func(u string) Outcome {
		s := port.NewCells()
		resolverpolicy.SpInit(s, []byte(u), []byte(root), []byte(allow), []byte(extensions), max, timeout, redirects, deny, files)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Millisecond)
		defer cancel()
		var body []byte
		for port.CellsAt(s, 0) != 0 {
			body = nil
			var text []byte
			var err error
			status := int32(0)
			switch port.CellsAt(s, 0) {
			case 1, 2:
				path := stockText(s, 12)
				if port.CellsAt(s, 0) == 2 {
					path = stockText(s, 24)
				}
				var real string
				if port.CellsAt(s, 0) == 2 {
					real, err = canonicalCandidate(path, 0)
				} else {
					rootOnce.Do(func() {
						canonicalRoot, rootError = filepath.EvalSymlinks(root)
						if rootError == nil {
							canonicalRoot, rootError = filepath.Abs(canonicalRoot)
						}
					})
					real, err = canonicalRoot, rootError
				}
				if err == nil {
					real, err = filepath.Abs(real)
				}
				text = []byte(real)
			case 3:
				var f *os.File
				f, err = os.Open(stockText(s, 24))
				if err == nil {
					body, err = io.ReadAll(io.LimitReader(f, int64(max)+1))
					f.Close()
				}
			case 4:
				var ips []net.IPAddr
				ips, err = net.DefaultResolver.LookupIPAddr(ctx, strings.Trim(stockText(s, 20), "[]"))
				for _, ip := range ips {
					text = append(text, ip.IP.To16()...)
				}
			case 5:
				packed := port.NewBytes()
				resolverpolicy.SpText(s, 26, packed)
				ip := net.IP(port.BytesBlob(packed)[:16]).String()
				transport := &http.Transport{Proxy: nil, DisableCompression: true, DisableKeepAlives: true, DialContext: func(c context.Context, network, address string) (net.Conn, error) {
					_, p, e := net.SplitHostPort(address)
					if e != nil {
						return nil, e
					}
					return (&net.Dialer{}).DialContext(c, network, net.JoinHostPort(ip, p))
				}}
				client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				var request *http.Request
				request, err = http.NewRequestWithContext(ctx, "GET", stockText(s, 10), nil)
				var response *http.Response
				if err == nil {
					response, err = client.Do(request)
				}
				if err == nil {
					// Bound encoded bytes: no transparent decompression or unbounded ReadAll.
					body, err = io.ReadAll(io.LimitReader(response.Body, int64(max)+1))
					response.Body.Close()
					if err == nil {
						resolverpolicy.SpHttp(s, int32(response.StatusCode), []byte(response.Header.Get("Location")), int32(len(body)))
					}
				}
				transport.CloseIdleConnections()
				if err == nil {
					continue
				}
			}
			if err != nil {
				status = 3
				if os.IsNotExist(err) {
					status = 1
				}
				if os.IsPermission(err) {
					status = 2
				}
			}
			if ctx.Err() != nil {
				status = 7
			}
			resolverpolicy.SpApply(s, status, text, int32(len(body)))
		}
		message := port.NewBytes()
		resolverpolicy.SpMessage(port.CellsAt(s, 2), message)
		out := Outcome{Kind: int(port.CellsAt(s, 1)), Message: string(port.BytesBlob(message))}
		if out.Kind == Found {
			out.Bytes = body
		}
		return out
	}
}

type Resources struct {
	budget    *port.Cells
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
	u, scheme := port.NewBytes(), port.NewBytes()
	ok := resolverpolicy.SpResolve([]byte(base), []byte(reference), u, scheme)
	return string(port.BytesBlob(u)), string(port.BytesBlob(scheme)), ok == 1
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
	if scheme == "nome-system" {
  b:=port.NewBytes();out:=Outcome{Kind:Absent}
  if systemfonts.SfLoad([]byte(u),b)==1 {out=r.charge(Outcome{Kind:Found,Bytes:b.V},0)}
  r.cache[u]=out;return out
 }
 if scheme == "nome-font" {
		id := bundledfonts.BfId([]byte(u))
		if id < 0 {
			return Outcome{Kind: Absent}
		}
		if id >= bundledfonts.BfCount() {
			// An optional pack's face: its bytes exist only where the embedder
			// registered the pack (`Config.FontPack`), and are the pinned file
			// or nothing. Charged as bytes, not as an external fetch.
			f, ok := r.resolvers["nome-font"]
			if !ok {
				return Outcome{Kind: Absent}
			}
			out := f(u)
			if out.Kind == Found && bundledfonts.BfCheck(id, out.Bytes) != 1 {
				panic("bundled-font-integrity")
			}
			out = r.charge(out, 0)
			if resourcepolicy.RrCacheable(int32(out.Kind)) == 1 {
				r.cache[u] = out
			}
			return out
		}
		out := r.charge(Outcome{Kind: Found, Bytes: bundledFont(id, u[10:])}, 0)
		r.cache[u] = out
		return out
	}
	f, known := r.resolvers[scheme]
	if !known {
		return Outcome{Kind: NoResolver, Message: fmt.Sprintf(
			"no resolver is registered for the `%s:` scheme in `%s` -- register one, "+
				"or correct the URL. A scheme nome does not know is an error rather "+
				"than an empty resource.", scheme, u)}
	}
	r.Calls++
	out := r.charge(f(u), 1)
	// EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked twice
	// answers the same bytes" (rule 4) is the same rule as "asked twice and
	// denied twice" -- a cache that only remembered successes would make a
	// denial depend on how many times it was asked.
	// AND `Deferred` IS THE ONE IT DOES NOT KEEP, for the same underlying
	// reason `NoResolver` above returns before reaching here: neither is a
	// fact about the resource. Caching "not yet" would make it permanent,
	// which is the opposite of what it says. Rule 8.
	if resourcepolicy.RrCacheable(int32(out.Kind)) == 1 {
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

func (r *Resources) BudgetFrom(b *port.Cells) { r.budget = b }
func (r *Resources) charge(o Outcome, fetch int32) Outcome {
	if r.budget == nil {
		r.budget = port.NewCells()
	}
	r.bytes = resourcepolicy.RrCharge(r.bytes, int64(o.Len()), int32(o.Kind), fetch, r.budget)
	resourcepolicy.RrBudget(r.bytes)
	return o
}

func (r *Resources) decodeData(u string) Outcome {
	b := port.NewBytes()
	if resolverpolicy.SpData([]byte(u), b) == 0 {
		return Outcome{Kind: Failed, Message: fmt.Sprintf("`%s` is not a readable data: URL", u)}
	}
	return r.charge(Outcome{Kind: Found, Bytes: port.BytesBlob(b)}, 0)
}

// R1 (D1286): EACH EMBEDDED FACE IS CHECKED ONCE A PROCESS AND SHARED. The
// bytes are linked into the binary and cannot change, so the first use of
// each face runs kin's length and CRC-32 check (`bf-check`) and every later
// document reads the same verified slice -- D1195 read a fresh copy and
// checked all of it for every document. A face that fails is not kept, so
// every use refuses. Nothing writes to a face's bytes.
var bundledMu sync.Mutex
var bundledOK = map[int32][]byte{}

func bundledFont(id int32, name string) []byte {
	bundledMu.Lock()
	defer bundledMu.Unlock()
	if b, ok := bundledOK[id]; ok {
		return b
	}
	b, err := bundledBytes.ReadFile("fonts/" + name)
	if err != nil || bundledfonts.BfCheck(id, b) != 1 {
		panic("bundled-font-integrity")
	}
	bundledOK[id] = b
	return b
}
