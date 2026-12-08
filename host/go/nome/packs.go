package nome

// PACK REQUESTS (B15, D1462): emon's pack SDK, mirrored. After a projection
// reports a language with no dictionary, a Southeast Asian run with no word
// list or characters no font has, kin (`nome.packreq`) turns the warnings into
// requests against nome's pinned catalogue -- id, kind, tag, format, exact
// size, SHA-256, licence, whether nome may redistribute it, URLs best first
// and the fallback -- and a `Packs` on the config answers them: from memory,
// from a content-addressed cache, from the embedder's hook (provide the bytes,
// fetch, decline or defer) or through a fetcher. Every byte passes kin's
// integrity check (`pq-verify`) before it is cached or registered. What is
// answered is registered on a copy of the config and the document rendered
// again; what is not falls back (no hyphenation for that language, UAX #14
// breaking, the configured fonts) with a note, and the render goes on --
// unless the `Packs` is REQUIRED (Required, D1473), when it fails with
// `pack-required: NOTE | NOTE`.
//
// THE LIBRARY DEFAULT IS emon's: a config without `Packs`, or a `Packs` in
// mode NEVER (NewPacks's), asks nothing and fetches nothing, so it renders as
// it always did. DefaultPacks is the turnkey one: AUTO, the HTTP fetcher and
// the per-user cache the `nome` command shares.
//
// Host code because it is I/O (SPEC 5/8): the hook, the fetcher, the cache
// directory and the callbacks. What is needed, which action an answer comes
// to, which URLs a fetcher may use and whether bytes are the pinned ones are
// kin's.

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nome/bundledfonts"
	"nome/packreq"
	"nome/pdfjob"
	"nome/port"
	"nome/resources"
)

// PacksMode is emon's: NEVER asks no hook and fetches nothing; CACHE asks the
// hook and uses what is present but never the network; AUTO fetches.
type PacksMode int32

const (
	PacksNever PacksMode = 1
	PacksCache PacksMode = 2
	PacksAuto  PacksMode = 3
)

// PackAction is a hook's answer. DEFER (emon's none) leaves the pack missing
// for this render and asks again next time; DECLINE refuses it.
type PackAction int32

const (
	PackDefer   PackAction = 0
	PackFetch   PackAction = 1
	PackProvide PackAction = 2
	PackDecline PackAction = 3
)

// PackDecision is what the hook answers: an action and, for PROVIDE, the bytes
// -- or, instead of them, a Source (D1488).
type PackDecision struct {
	Action PackAction
	Data   []byte
	Source PackSource
}

// PackSource is what a hook may PROVIDE instead of bytes (D1488): a size and
// reads by offset -- `*bytes.Reader`, `*strings.Reader` and `*io.SectionReader`
// are ones -- so nome never needs a path or a file handle. nome checks Size
// against the most a pack's file may be (kin's `pq-source-max`: the pinned
// sizes, or NOME_LIMIT_RESOURCE) before reading a byte, then reads it whole: a
// profile as its publisher serves it (`.icc`, `.icm`) or a ZIP holding it (kin's
// `pq-unpack` finds the entry; every byte used passes the pack's pins).
type PackSource interface {
	io.ReaderAt
	Size() int64
}

// PackRequest is one resource a render needs (kin's request line).
type PackRequest struct {
	Reason          string // missing-hyphenation, missing-segmentation, missing-glyphs or missing-output-intent
	Want            string // the document's tag, the font pack's name, or the printing condition
	Kind            string // hyphenation, segmentation, font or icc (a press profile, D1488)
	Pack            string // the catalogue id, e.g. hyph-utf8/pl
	Tag             string // what it is registered for (a font pack's name)
	Format          string
	Bytes           int64
	SHA256          string // 64 lower-case hex digits
	Licence         string // SPDX
	Redistributable bool   // false: copyleft-only, nome never ships it; the user's choice
	Version         string
	URLs            []string // best first
	Fallback        string   // what the render does without it
}

// PackState is a request's status, emon's states plus DECLINED.
type PackState int32

const (
	PackMissing     PackState = 0
	PackQueued      PackState = 1
	PackDownloading PackState = 2
	PackVerifying   PackState = 3
	PackReady       PackState = 4
	PackFailed      PackState = 5
	PackDeclined    PackState = 6
)

var packStateNames = []string{"missing", "queued", "downloading", "verifying", "ready", "failed", "declined"}

func (s PackState) String() string {
	if s >= 0 && int(s) < len(packStateNames) {
		return packStateNames[s]
	}
	return strconv.Itoa(int(s))
}

// PackStatus is one status change. Source, on READY, is where the bytes came
// from: memory, cache, provided or download.
type PackStatus struct {
	Pack        string
	State       PackState
	Done, Total int64
	Mirror      string
	Reason      string
	Source      string
}

// PackEventKind is a download event's kind (emon's).
type PackEventKind int32

const (
	PackStart     PackEventKind = 1
	PackProgress  PackEventKind = 2
	PackDone      PackEventKind = 3
	PackFail      PackEventKind = 4
	PackCancelled PackEventKind = 5
)

// PackEvent is one download event. Answering true from the callback cancels.
type PackEvent struct {
	Kind        PackEventKind
	Pack        string
	Done, Total int64
	Mirror      string
	Message     string
}

// PackFetcher fetches one URL: at most `max` bytes, calling `progress` as they
// arrive (true from it cancels, and the fetcher answers ErrPackCancelled).
type PackFetcher func(url string, max int64, progress func(done int64) bool) ([]byte, error)

// ErrPackCancelled is a fetch an event callback cancelled.
var ErrPackCancelled = errors.New("cancelled")

// Packs answers a config's pack requests. Its zero value is not usable; make
// one with NewPacks or DefaultPacks. Safe for several engines at once: one
// request is answered at a time, as emon serialises its fetches.
type Packs struct {
	mu        sync.Mutex
	mode      PacksMode
	hook      func(PackRequest) PackDecision
	fetcher   PackFetcher
	cacheDir  string
	mirrors   string
	replace   bool
	catalogue []byte
	onEvent   func(PackEvent) bool
	onStatus  func(PackStatus)
	notes     []string
	memory    map[string][]byte
	required  bool
	limit     int64
	smu       sync.Mutex
	table     []byte
}

// NewPacks is mode NEVER with the default cache directory and no fetcher.
func NewPacks() *Packs {
	return &Packs{mode: PacksNever, cacheDir: DefaultPackCacheDir(), memory: map[string][]byte{}}
}

// DefaultPacks is the turnkey set: AUTO, HTTPPackFetcher and the default cache.
func DefaultPacks() *Packs {
	return NewPacks().Mode(PacksAuto).Fetcher(HTTPPackFetcher())
}

// Mode sets who is asked and what is fetched: NEVER (the default) asks
// nothing, CACHE uses what is present, AUTO fetches. The setters chain and
// have Config's bare names (D1534; they were SetMode, SetRequired, ...).
func (p *Packs) Mode(m PacksMode) *Packs { p.mode = m; return p }

// Required makes a request that ends without its bytes fail the render
// (a panic, `pack-required: NOTE | NOTE`, the notes those requests left)
// instead of falling back (D1473). Off by default. In mode NEVER a required
// Packs asks nothing and fails any render that needs a pack.
func (p *Packs) Required(on bool) *Packs { p.required = on; return p }

// OnPackNeeded sets the hook, asked for every request that is not present
// (unless the mode is NEVER). A hook that panics declines.
func (p *Packs) OnPackNeeded(f func(PackRequest) PackDecision) *Packs { p.hook = f; return p }

func (p *Packs) Fetcher(f PackFetcher) *Packs { p.fetcher = f; return p }

// CacheDir is the cache's root ("" for none): files live at
// ROOT/resources/sha256/HEX, the `nome` command's layout, each with its memo
// at ROOT/resources/memo/HEX (D1478): the size and modification time it had
// when it was last hashed, so a file whose size and time are unchanged is
// used without hashing it again.
func (p *Packs) CacheDir(dir string) *Packs { p.cacheDir = dir; return p }

// CacheLimit caps the cache at `bytes` (D1478): after a file is written, the
// least recently used others are deleted until the cache fits. 0, the
// default, is no cap.
func (p *Packs) CacheLimit(bytes int64) *Packs { p.limit = bytes; return p }

// Mirrors adds the app's mirrors after the catalogue's URLs (or, with
// replace, instead of them): a base URL, asked as BASE/sha256/HEX, or a
// template with {sha}, {id} and {name}.
func (p *Packs) Mirrors(mirrors []string, replace bool) *Packs {
	p.mirrors, p.replace = strings.Join(mirrors, "\n"), replace
	return p
}

// Catalogue replaces nome's pinned catalogue (release/resources.tsv's
// format); nil restores it.
func (p *Packs) Catalogue(tsv []byte) *Packs { p.catalogue = tsv; return p }

func (p *Packs) OnPackEvent(f func(PackEvent) bool) *Packs { p.onEvent = f; return p }
func (p *Packs) OnPackStatus(f func(PackStatus)) *Packs   { p.onStatus = f; return p }

// record keeps the last status of each pack in kin's table (D1483).
func (p *Packs) record(s PackStatus) {
	p.smu.Lock()
	defer p.smu.Unlock()
	out := port.NewBytes()
	packreq.PqStatusRecord(p.table, []byte(s.Pack), int32(s.State), s.Done, s.Total, []byte(s.Mirror), []byte(s.Reason), []byte(s.Source), out)
	p.table = out.V
}

func (p *Packs) report(json int32) string {
	p.smu.Lock()
	defer p.smu.Unlock()
	out := port.NewBytes()
	packreq.PqStatusReport(p.table, json, out)
	return string(out.V)
}

// Summary is one line over every pack this Packs has answered, by its last
// status (D1483): `packs: 3 requested, 2 served (1 cached), 0 declined, 1
// failed, 0 unanswered`. Served is ready, cached a served one that came from
// memory or the cache, unanswered anything not yet ready, declined or failed.
func (p *Packs) Summary() string { return p.report(0) }

// StatusJSON is a snapshot of the same table as JSON: the counts and, in order
// of first sight, each pack's state name, source, bytes done and total,
// mirror and reason (kin's `pq-status-report`).
func (p *Packs) StatusJSON() string { return p.report(1) }

// TakeNotes drains the diagnostics: `pack-WHAT:ID[: DETAIL]; fallback: ...`.
func (p *Packs) TakeNotes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.notes
	p.notes = nil
	return n
}


var builtinCatalogue = sync.OnceValue(func() []byte {
	b := port.NewBytes()
	packreq.PqBuiltin(b)
	return b.V
})

var fontPackNames = []string{"arabic", "hebrew", "devanagari", "bengali", "thai", "cjk-jp", "cjk-kr", "cjk-sc", "cjk-tc"}

// Requests is what `proj` needs that `cfg` has not registered: dictionaries,
// word lists and font packs from its warnings, and (D1488) the press profile
// a job that converts to CMYK needs when the config has no OutputIntent.
func (p *Packs) Requests(cfg *Config, proj *Projection) []PackRequest {
	press := cfg.pressRequests(p.cat(), p.mirrors, p.replace)
	if proj == nil || (proj.missingHyphenation == "" && proj.missingSegmentation == "" && proj.missingWants == "") {
		return press
	}
	var have strings.Builder
	for _, name := range fontPackNames {
		if _, ok := cfg.packs[bundledfonts.BfPackId([]byte(name))]; ok {
			have.WriteString("font/" + name + "\n")
		}
	}
	cat := p.catalogue
	if cat == nil {
		cat = builtinCatalogue()
	}
	replace := int32(0)
	if p.replace {
		replace = 1
	}
	out := port.NewBytes()
	packreq.PqRequests([]byte(proj.missingHyphenation), []byte(proj.missingSegmentation), []byte(proj.missingWants),
		[]byte(have.String()), cat, []byte(p.mirrors), replace, out)
	return append(parsePackRequests(string(out.V)), press...)
}

func (p *Packs) cat() []byte {
	if p.catalogue != nil {
		return p.catalogue
	}
	return builtinCatalogue()
}

// pressRequests is kin's press profile request (`pq-press-requests`): one
// when the job converts and has no output intent, for its condition.
func (c *Config) pressRequests(cat []byte, mirrors string, replace bool) []PackRequest {
	job := c.job
	if job == nil {
		job = port.NewCells()
	}
	r := int32(0)
	if replace {
		r = 1
	}
	out := port.NewBytes()
	if packreq.PqPressRequests(job, cat, []byte(mirrors), r, out) == 0 {
		return nil
	}
	return parsePackRequests(string(out.V))
}

// wantsPress: the job converts and has no output intent (kin's iff rule).
func (c *Config) wantsPress() bool {
	return c.job != nil && packreq.PqPressWant(c.job, port.NewBytes()) == 1
}

func parsePackRequests(text string) []PackRequest {
	var reqs []PackRequest
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 13 {
			continue
		}
		n, _ := strconv.ParseInt(f[6], 10, 64)
		reqs = append(reqs, PackRequest{Reason: f[0], Want: f[1], Kind: f[2], Pack: f[3], Tag: f[4], Format: f[5],
			Bytes: n, SHA256: strings.ToLower(f[7]), Licence: f[8], Redistributable: f[9] == "ship", Version: f[10],
			URLs: strings.Fields(f[11]), Fallback: f[12]})
	}
	return reqs
}

// Answer answers what `proj` needs and registers each pack it obtains on
// `cfg` (which a later engine reads); it answers how many it registered. A
// request that ends without bytes leaves a note and its fallback.
//
// A required request that ended without its bytes is the error
// (`pack-required`, KindRefused), not a panic (D1484).
func (p *Packs) Answer(cfg *Config, proj *Projection) (n int, err error) {
	defer recovered(&err)
	return p.answer(cfg, proj), nil
}

func (p *Packs) answer(cfg *Config, proj *Projection) int {
	if p == nil || (p.mode == PacksNever && !p.required) {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	registered, before := 0, len(p.notes)
	for _, r := range p.Requests(cfg, proj) {
		if p.mode == PacksNever {
			p.note(packreq.PqNoteUnavailable(), r, "the mode is never")
			continue
		}
		data, ok := p.obtain(r)
		if !ok {
			continue
		}
		if err := registerPack(cfg, r, data); err != nil {
			p.status(PackStatus{Pack: r.Pack, State: PackFailed, Total: r.Bytes, Reason: err.Error()})
			p.note(packreq.PqNoteRegisterFailed(), r, err.Error())
			continue
		}
		registered++
	}
	if p.required && len(p.notes) > before {
		out := port.NewBytes()
		packreq.PqRequired([]byte(strings.Join(p.notes[before:], "\n")), out)
		panic(string(out.V))
	}
	return registered
}

func registerPack(cfg *Config, r PackRequest, data []byte) (err error) {
	switch r.Kind {
	case "hyphenation":
		return registered(func() error { return cfg.hyphenation(r.Tag, r.Format, data) })
	case "segmentation":
		return registered(func() error { return cfg.segmentation(r.Tag, r.Format, data) })
	case "font":
		defer recovered(&err)
		cfg.checkedFontPack(r.Tag, data)
		return nil
	case "icc":
		// D1488: the press profile, as the output intent with its registered
		// condition and description (kin's `jb-intent-pack`).
		if cfg.job == nil {
			cfg.job = port.NewCells()
		}
		pdfjob.JbIntentPack(cfg.job, data, []byte(r.Tag), []byte(r.Version))
		return nil
	}
	return fmt.Errorf("a %s cannot be registered", r.Kind)
}

func (p *Packs) status(s PackStatus) {
	p.record(s)
	if p.onStatus != nil {
		p.onStatus(s)
	}
}

func (p *Packs) event(e PackEvent) bool {
	if p.onEvent != nil {
		return p.onEvent(e)
	}
	return false
}

func (p *Packs) note(what int32, r PackRequest, detail string) {
	out := port.NewBytes()
	packreq.PqNote(what, []byte(r.Pack), []byte(detail), []byte(r.Fallback), out)
	p.notes = append(p.notes, string(out.V))
}

func verifyPack(data []byte, r PackRequest) string {
	switch packreq.PqVerify(data, int32(r.Bytes), []byte(r.SHA256)) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("size mismatch: expected %d bytes, got %d", r.Bytes, len(data))
	}
	return "SHA-256 mismatch"
}

// unpack is what a fetcher or hook gave, as the pack's bytes (D1488): the
// file itself, or the entry of a ZIP holding it (kin's `pq-unpack`), every
// byte checked against the pins; and "" or why not.
func (p *Packs) unpack(r PackRequest, data []byte, url string) ([]byte, string) {
	out := port.NewBytes()
	switch code := packreq.PqUnpack(data, p.cat(), []byte(r.Pack), []byte(url), int32(r.Bytes), []byte(r.SHA256), out); code {
	case 0:
		if len(out.V) > 0 {
			return out.V, ""
		}
		return data, ""
	case 1:
		return nil, fmt.Sprintf("size mismatch: expected %d bytes, got %d", r.Bytes, len(data))
	case 2:
		return nil, "SHA-256 mismatch"
	default:
		why := port.NewBytes()
		packreq.PqUnpackWhy(code, 0, why)
		return nil, string(why.V)
	}
}

// readSource reads a hook's PackSource whole, refusing one larger than kin's
// `pq-source-max` before reading a byte.
func (p *Packs) readSource(r PackRequest, s PackSource) ([]byte, string) {
	max := int64(packreq.PqSourceMax(p.cat(), []byte(r.Pack), int32(r.Bytes)))
	n := s.Size()
	if n < 0 || n > max {
		why := port.NewBytes()
		packreq.PqUnpackWhy(-1, int32(max), why)
		return nil, string(why.V)
	}
	b := make([]byte, n)
	if k, err := s.ReadAt(b, 0); int64(k) != n {
		return nil, fmt.Sprintf("the source gave %d of its %d bytes: %v", k, n, err)
	}
	return b, ""
}

// obtain is one request's bytes, verified, or false.
func (p *Packs) obtain(r PackRequest) ([]byte, bool) {
	if b, ok := p.memory[r.SHA256]; ok {
		p.status(PackStatus{Pack: r.Pack, State: PackReady, Done: r.Bytes, Total: r.Bytes, Source: "memory"})
		return b, true
	}
	if b := p.cacheRead(r); b != nil {
		p.memory[r.SHA256] = b
		p.status(PackStatus{Pack: r.Pack, State: PackReady, Done: r.Bytes, Total: r.Bytes, Source: "cache"})
		return b, true
	}
	answer, hooked := PackDefer, int32(0)
	var provided []byte
	var source PackSource
	if p.mode != PacksNever && p.hook != nil {
		hooked = 1
		answer = PackDecline
		func() {
			defer func() { recover() }()
			d := p.hook(r)
			answer, provided, source = d.Action, d.Data, d.Source
		}()
	}
	fetcher := int32(0)
	if p.fetcher != nil {
		fetcher = 1
	}
	switch packreq.PqAction(0, int32(p.mode), hooked, int32(answer), fetcher) {
	case packreq.PqGoDeclined():
		p.status(PackStatus{Pack: r.Pack, State: PackDeclined, Total: r.Bytes})
		p.note(packreq.PqNoteDeclined(), r, "")
	case packreq.PqGoUnavailable():
		why := "no fetcher"
		if p.mode != PacksAuto {
			why = "the network is not used in this mode"
		}
		p.status(PackStatus{Pack: r.Pack, State: PackFailed, Total: r.Bytes, Reason: why})
		p.note(packreq.PqNoteUnavailable(), r, why)
	case packreq.PqGoInstall():
		p.status(PackStatus{Pack: r.Pack, State: PackVerifying, Total: r.Bytes})
		why := ""
		if source != nil && provided == nil {
			provided, why = p.readSource(r, source)
		}
		if why == "" {
			provided, why = p.unpack(r, provided, "")
		}
		if why != "" {
			p.status(PackStatus{Pack: r.Pack, State: PackFailed, Total: r.Bytes, Reason: why})
			p.note(packreq.PqNoteProvideFailed(), r, why)
			return nil, false
		}
		return p.keep(r, provided, "provided"), true
	case packreq.PqGoFetch():
		return p.download(r)
	default:
		p.status(PackStatus{Pack: r.Pack, State: PackMissing, Total: r.Bytes})
		p.note(packreq.PqNoteDeferred(), r, "")
	}
	return nil, false
}

func (p *Packs) keep(r PackRequest, data []byte, source string) []byte {
	b := append([]byte(nil), data...)
	p.memory[r.SHA256] = b
	p.cacheWrite(r, b)
	p.status(PackStatus{Pack: r.Pack, State: PackReady, Done: r.Bytes, Total: r.Bytes, Source: source})
	return b
}

func (p *Packs) download(r PackRequest) ([]byte, bool) {
	p.status(PackStatus{Pack: r.Pack, State: PackQueued, Total: r.Bytes})
	what, why := packreq.PqNoteFetchFailed(), "no URL a fetcher may use"
	for _, url := range r.URLs {
		if packreq.PqUrlOk([]byte(url)) != 1 {
			continue
		}
		p.status(PackStatus{Pack: r.Pack, State: PackDownloading, Total: r.Bytes, Mirror: url})
		if p.event(PackEvent{Kind: PackStart, Pack: r.Pack, Total: r.Bytes, Mirror: url}) {
			return p.cancelled(r, url)
		}
		max := int64(packreq.PqUrlMax(p.cat(), []byte(r.Pack), []byte(url), int32(r.Bytes)))
		data, err := p.fetcher(url, max, func(done int64) bool {
			return p.event(PackEvent{Kind: PackProgress, Pack: r.Pack, Done: done, Total: r.Bytes, Mirror: url})
		})
		if errors.Is(err, ErrPackCancelled) {
			return p.cancelled(r, url)
		}
		if err != nil {
			what, why = packreq.PqNoteFetchFailed(), url+": "+err.Error()
			p.event(PackEvent{Kind: PackFail, Pack: r.Pack, Total: r.Bytes, Mirror: url, Message: why})
			continue
		}
		p.status(PackStatus{Pack: r.Pack, State: PackVerifying, Done: int64(len(data)), Total: r.Bytes, Mirror: url})
		data, v := p.unpack(r, data, url)
		if v != "" {
			what, why = packreq.PqNoteHashMismatch(), url+": "+v
			p.event(PackEvent{Kind: PackFail, Pack: r.Pack, Total: r.Bytes, Mirror: url, Message: why})
			continue
		}
		p.event(PackEvent{Kind: PackDone, Pack: r.Pack, Done: r.Bytes, Total: r.Bytes, Mirror: url})
		return p.keep(r, data, "download"), true
	}
	p.status(PackStatus{Pack: r.Pack, State: PackFailed, Total: r.Bytes, Reason: why})
	p.note(what, r, why)
	return nil, false
}

func (p *Packs) cancelled(r PackRequest, url string) ([]byte, bool) {
	p.event(PackEvent{Kind: PackCancelled, Pack: r.Pack, Total: r.Bytes, Mirror: url})
	p.status(PackStatus{Pack: r.Pack, State: PackFailed, Total: r.Bytes, Mirror: url, Reason: "cancelled"})
	p.note(packreq.PqNoteCancelled(), r, "")
	return nil, false
}

// ----------------------------------------------------------------- cache

// DefaultPackCacheDir is the `nome` command's cache root: NOME_CACHE_DIR,
// else an absolute $XDG_CACHE_HOME/nome, else ~/Library/Caches/nome on
// macOS, %LOCALAPPDATA%\nome\cache on Windows, ~/.cache/nome; "" when none
// can be named.
func DefaultPackCacheDir() string {
	if d := os.Getenv("NOME_CACHE_DIR"); d != "" {
		return d
	}
	if x := os.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "nome")
	}
	if runtime.GOOS == "windows" {
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			return filepath.Join(l, "nome", "cache")
		}
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Caches", "nome")
	}
	return filepath.Join(home, ".cache", "nome")
}

func (p *Packs) cachePath(sha string) string {
	return filepath.Join(p.cacheDir, "resources", "sha256", sha)
}

func (p *Packs) memoPath(sha string) string {
	return filepath.Join(p.cacheDir, "resources", "memo", sha)
}

// memoWrite records the cached file's size and time (kin's `pq-memo`); it is
// rewritten on every use, so its own time is the file's last use.
func (p *Packs) memoWrite(sha string) {
	fi, err := os.Stat(p.cachePath(sha))
	if err != nil || os.MkdirAll(filepath.Dir(p.memoPath(sha)), 0o755) != nil {
		return
	}
	out := port.NewBytes()
	packreq.PqMemo(fi.Size(), fi.ModTime().UnixMicro(), out)
	os.WriteFile(p.memoPath(sha), out.V, 0o644)
}

// cacheRead is a cached file that passes the check; one that does not is
// removed and treated as absent. A file its memo vouches for (the pinned
// size, and the size and time it had when last hashed: kin's
// `pq-memo-trusted`) is not hashed again (D1478).
func (p *Packs) cacheRead(r PackRequest) []byte {
	if p.cacheDir == "" || len(r.SHA256) != 64 {
		return nil
	}
	path := p.cachePath(r.SHA256)
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if m, err := os.ReadFile(p.memoPath(r.SHA256)); err == nil &&
		packreq.PqMemoTrusted(m, fi.Size(), fi.ModTime().UnixMicro(), int32(r.Bytes)) == 1 {
		if b, err := os.ReadFile(path); err == nil && int64(len(b)) == r.Bytes {
			p.memoWrite(r.SHA256)
			return b
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	p.status(PackStatus{Pack: r.Pack, State: PackVerifying, Done: int64(len(b)), Total: r.Bytes, Source: "cache"})
	if verifyPack(b, r) != "" {
		os.Remove(path)
		os.Remove(p.memoPath(r.SHA256))
		return nil
	}
	p.memoWrite(r.SHA256)
	return b
}

// evict keeps the cache under CacheLimit: kin (`pq-evict`) names the least
// recently used files -- a file's use is its memo's time, else its own -- and
// never `keep`, the file just written.
func (p *Packs) evict(keep string) {
	if p.limit <= 0 {
		return
	}
	entries, err := os.ReadDir(filepath.Join(p.cacheDir, "resources", "sha256"))
	if err != nil {
		return
	}
	var listing strings.Builder
	for _, e := range entries {
		name := e.Name()
		fi, err := e.Info()
		if len(name) != 64 || err != nil || !fi.Mode().IsRegular() {
			continue
		}
		use := fi.ModTime().UnixMicro()
		if mi, err := os.Stat(p.memoPath(name)); err == nil {
			use = mi.ModTime().UnixMicro()
		}
		fmt.Fprintf(&listing, "%d %d %s\n", use, fi.Size(), name)
	}
	out := port.NewBytes()
	packreq.PqEvict([]byte(listing.String()), p.limit, []byte(keep), out)
	for _, sha := range strings.Fields(string(out.V)) {
		os.Remove(p.cachePath(sha))
		os.Remove(p.memoPath(sha))
	}
}

var packTmp atomic.Int64

// cacheWrite stores verified bytes atomically: a temporary file in the cache,
// renamed into place. A cache that cannot be written is not an error.
func (p *Packs) cacheWrite(r PackRequest, b []byte) {
	if p.cacheDir == "" || len(r.SHA256) != 64 {
		return
	}
	dst := p.cachePath(r.SHA256)
	tmp := filepath.Join(p.cacheDir, "resources", "tmp")
	if os.MkdirAll(tmp, 0o755) != nil || os.MkdirAll(filepath.Dir(dst), 0o755) != nil {
		return
	}
	part := filepath.Join(tmp, fmt.Sprintf("%d-%d-%d.part", os.Getpid(), time.Now().UnixNano(), packTmp.Add(1)))
	if os.WriteFile(part, b, 0o644) != nil {
		os.Remove(part)
		return
	}
	if os.Rename(part, dst) != nil {
		os.Remove(part)
		return
	}
	p.memoWrite(r.SHA256)
	p.evict(r.SHA256)
}

// ------------------------------------------------------------- the fetcher

// HTTPPackFetcher is the default fetcher: a GET of a URL kin allows (HTTPS,
// or HTTP to a loopback host), no redirect followed, connecting within 20 s,
// read in 64 KiB chunks, refused past `max` bytes, anything but 200 an error.
func HTTPPackFetcher() PackFetcher {
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 20 * time.Second}).DialContext,
			TLSHandshakeTimeout: 20 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(url string, max int64, progress func(int64) bool) ([]byte, error) {
		if packreq.PqUrlOk([]byte(url)) != 1 {
			return nil, errors.New("not an https:// URL or a loopback http:// one")
		}
		resp, err := client.Get(url)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		var out []byte
		buf := make([]byte, 64<<10)
		for {
			n, err := resp.Body.Read(buf)
			out = append(out, buf[:n]...)
			if int64(len(out)) > max {
				return nil, fmt.Errorf("more than the %d bytes pinned", max)
			}
			if n > 0 && progress != nil && progress(int64(len(out))) {
				return nil, ErrPackCancelled
			}
			if err == io.EOF {
				return out, nil
			}
			if err != nil {
				return nil, err
			}
		}
	}
}

// ------------------------------------------------------ the render's loop

// packed is the engine that renders again with what `p` obtained, or nil.
// The copy has no `Packs`, so it asks nothing again.
func (e *Engine) packed(proj *Projection) *Engine {
	ps := e.cfg.answer
	if ps == nil || (ps.mode == PacksNever && !ps.required) {
		return nil
	}
	if proj.missingHyphenation == "" && proj.missingSegmentation == "" && proj.missingWants == "" && !e.cfg.wantsPress() {
		return nil
	}
	next := e.cfg.clone()
	next.answer = nil
	if ps.answer(next, proj) == 0 {
		return nil
	}
	return newEngine(next)
}

// clone is a config whose registrations may grow without touching this one.
func (c *Config) clone() *Config {
	n := *c
	n.settings = maps.Clone(c.settings)
	n.limits = maps.Clone(c.limits)
	n.job = port.NewCells()
	if c.job != nil {
		port.CellsAppend(n.job, c.job, 0, port.CellsLen(c.job))
	}
	if c.hyph != nil {
		n.hyph = port.NewCells()
		port.CellsAppend(n.hyph, c.hyph, 0, port.CellsLen(c.hyph))
	}
	n.sheets = append([]cfgSheet(nil), c.sheets...)
	n.expanders = append([]registration(nil), c.expanders...)
	n.resolvers = nil
	for _, r := range c.resolvers {
		if r.scheme != "nome-font" || c.packs == nil {
			n.resolvers = append(n.resolvers, r)
		}
	}
	if c.packs != nil {
		m := maps.Clone(c.packs)
		n.packs = m
		n.resolvers = append(n.resolvers, schemeResolver{"nome-font", packResolver(m)})
	}
	return &n
}

// packResolver answers registered pack faces' `nome-font:` URLs.
func packResolver(packs map[int32][]byte) resources.Resolver {
	return func(url string) resources.Outcome {
		if b, ok := packs[bundledfonts.BfId([]byte(url))]; ok {
			return resources.Outcome{Kind: resources.Found, Bytes: b}
		}
		return resources.Outcome{Kind: resources.Absent}
	}
}
