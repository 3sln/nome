package nome

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"nome/animate"
	"nome/emitfile"
	"nome/morph"
	"nome/port"
	"nome/resources"
	"nome/settings"
	"nome/transit"
	"nome/vtime"
)

// VT1: A SCENE IS A DOCUMENT AND A TIMELINE (SPEC-VT; docs/research/
// vt-design-2026-12.md §6). The state at time t is the base document with
// every cue at or before t applied (`nome.morph`); a frame is page 1 of that
// state on the frame medium. Everything the timeline means is kin's: this
// file keeps arenas, copies them and hands them to the ordinary pipeline.

// Time is an exact time (VT-4): a rational number of seconds, held as its
// canonical text (`2.5s`, `1001/24000s`), so an editor never round-trips
// through floats.
type Time struct{ text string }

// ParseTime reads a plain time: `2.5s`, `250ms`, or the exact `N/Ds`.
func ParseTime(s string) (t Time, err error) {
	defer recovered(&err)
	out := port.NewBytes()
	if morph.VtTimeText([]byte(s), out) != 1 {
		panic(string(out.V))
	}
	return Time{string(out.V)}, nil
}

// FrameTime is frame index's start time at rate fps (`24`, `24000/1001`,
// `29.97`), exactly: index * D / N seconds.
func FrameTime(index int32, fps string) (t Time, err error) {
	defer recovered(&err)
	out := port.NewBytes()
	if morph.VtFrameText(index, []byte(fps), out) != 1 {
		panic(fmt.Sprintf("vt-fps: frame %d at `%s` is not a time nome can say", index, fps))
	}
	return Time{string(out.V)}, nil
}

// String is the canonical text, which ParseTime reads back to the same Time.
func (t Time) String() string { return t.text }

// Diagnostic is one timeline diagnostic (SPEC-VT 7): its name (`vt-...`),
// severity (`error`, `warning`, `info`), message, the cue's id, an RFC 6901
// pointer into the timeline, and a 1-based line and column (code points; 0
// when it has no place).
type Diagnostic struct {
	Name, Severity, Message, Cue, Pointer string
	Line, Col                             int
}

func parseDiagnostics(b []byte) []Diagnostic {
	var out []Diagnostic
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.SplitN(line, "\t", 7)
		if len(f) < 7 {
			continue
		}
		l, _ := strconv.Atoi(f[4])
		c, _ := strconv.Atoi(f[5])
		out = append(out, Diagnostic{Severity: f[0], Name: f[1], Cue: f[2], Pointer: f[3],
			Line: l, Col: c, Message: f[6]})
	}
	return out
}

// sceneEvery is how many event groups apart a scene keeps checkpoints
// (design §6.1).
const sceneEvery = 16

// sceneState is the walk's tree: the arenas, the origin table (VT-6) and the
// undo log the spans' ends read (VT-8), all copied together.
type sceneState struct {
	count                         int32
	nodes, attrs, text, org, undo *port.Cells
}

func (s *sceneState) clone() *sceneState {
	c := &sceneState{count: s.count, nodes: port.NewCells(), attrs: port.NewCells(),
		text: port.NewCells(), org: port.NewCells(), undo: port.NewCells()}
	morph.VtCopy(s.nodes, c.nodes)
	morph.VtCopy(s.attrs, c.attrs)
	morph.VtCopy(s.text, c.text)
	morph.VtCopy(s.org, c.org)
	morph.VtCopy(s.undo, c.undo)
	return c
}

func (s *sceneState) apply(sc *Scene, to int32, diag, refusal *port.Bytes) bool {
	return morph.VtApply(s.nodes, s.attrs, s.text, sc.doc, sc.body, sc.t, sc.hd, sc.cue, sc.order,
		s.count, to, s.org, s.undo, diag, sc.strict, refusal) >= 0
}

// record is apply for the scene's creation walk, which also writes the media
// log (VT6, `vt-apply-media`).
func (s *sceneState) record(sc *Scene, to int32, diag, refusal *port.Bytes) bool {
	m := sc.media
	return morph.VtApplyMedia(s.nodes, s.attrs, s.text, sc.doc, sc.body, sc.t, sc.hd, sc.cue, sc.order,
		s.count, to, s.org, s.undo, diag, sc.strict, refusal, m.ml, m.mk, m.mn) >= 0
}

// sceneLoads fetches what a scene's timeline needs (VT2): the timeline
// script's `src` and every document a `template: "url#id"` names, through
// the config's resolvers against the document's base (the `Resource` port,
// SPEC 5.3), asking kin again until it wants nothing more.
func (c *Config) sceneLoads(t *TreeBuilder, explicit []byte, has int32) (*port.Bytes, *port.Cells) {
	pool, loads, base, want := port.NewBytes(), port.NewCells(), port.NewBytes(), port.NewBytes()
	morph.VtBaseUrl(t.nodes, t.attrs, t.text, t.doc, []byte(c.BaseURL), base)
	res := resources.New(string(base.V))
	for _, r := range c.resolvers {
		res.Resolver(r.scheme, r.fn)
	}
	for morph.VtWants(t.nodes, t.attrs, t.text, t.doc, explicit, has, pool, loads, want) > 0 {
		got := 0
		for _, ref := range strings.Split(strings.TrimSuffix(string(want.V), "\n"), "\n") {
			o := res.Get(ref)
			if o.Kind == resources.Deferred {
				continue
			}
			morph.VtLoadPut(pool, loads, []byte(ref), int32(o.Kind), o.Bytes)
			got++
		}
		if got == 0 {
			break
		}
	}
	return pool, loads
}

// Scene is a document and its timeline, read once. It is safe for
// concurrent use; batches run one at a time.
type Scene struct {
	e          *Engine
	doc        int32
	quirks     bool
	prepended  bool
	strict     int32
	has        bool
	width      int32
	height     int32
	body       *port.Bytes
	t, hd, cue *port.Cells
	order      *port.Cells
	marks      *port.Cells
	diags      []Diagnostic
	refusal    string
	// overflowed: a frame's content has run past its first page, which
	// Diagnostics then says once (`vt-frame-overflow`, VT-35).
	overflowed bool
	// cutSaid: the event counts whose `vt-exit-cut` notes are said (VT4).
	cutSaid map[int32]bool
	mu      sync.Mutex
	// checkpoints, by event count, the first the base (count 0); work is
	// the walk's live state, kept across batches (VT-27).
	checkpoints []*sceneState
	work        *sceneState
	engines     map[string]*sceneEngine
	// ends: each event group's count (`vt-group-ends`), ascending (VT3).
	ends []int32
	// alphaNoted: `vt-alpha-dropped` has been said (VT5).
	alphaNoted bool
	// media: the media log, sources, sessions and pictures (VT6).
	media *sceneMedia
}

// What a frame engine emits: the config's output, a PNG (RenderFrame's
// default), or a sequence's raw frames.
const (
	frameNone int32 = iota
	framePNG
	frameRaw
)

type sceneEngine struct {
	e *Engine
	m Medium
	// ledgers: the animation ledger after each event count (VT3, VT-127),
	// folded as frames and facts documents cascade.
	ledgers map[int32]*animLedger
	// snaps: the previous state's document at each count's group time, the
	// transitions' before-change style (VT4, VT-133), until its count's
	// ledger is kept.
	snaps map[int32]*Document
}

// Scene reads source and its timeline: timeline, when not nil, or the
// `<script type="application/nome-timeline+json">` the document carries
// (SPEC-VT 2). A timeline with errors still makes a Scene: Diagnostics says
// what is wrong, and every render refuses with the first error (VT-28).
func (e *Engine) Scene(source string, timeline *string) (s *Scene, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	rc := e.registryComment()
	t := compileHTML([]byte(rc + source))
	return e.sceneOf(t, []byte(source), timeline, rc != ""), nil
}

// sceneOf is a scene of a built, unmorphed tree: Scene's, or the `time`
// setting's own (VT3), whose animations' start times are the scene's.
func (e *Engine) sceneOf(t *TreeBuilder, source []byte, timeline *string, prepended bool) (s *Scene) {
	s = &Scene{e: e, doc: t.doc, quirks: t.quirks, prepended: prepended,
		body: port.NewBytes(), t: port.NewCells(), hd: port.NewCells(), cue: port.NewCells(),
		order: port.NewCells(), marks: port.NewCells(), engines: map[string]*sceneEngine{},
		media: newSceneMedia()}
	if e.cfg.vtStrict {
		s.strict = 1
	}
	var explicit []byte
	has := int32(0)
	if timeline != nil {
		explicit, has = []byte(*timeline), 1
	} else if e.cfg.vtTimeline != nil {
		explicit, has = []byte(*e.cfg.vtTimeline), 1
	}
	diag, refusal, facts := port.NewBytes(), port.NewBytes(), port.NewCells()
	pool, loads := e.cfg.sceneLoads(t, explicit, has)
	r := morph.VtPrepare(t.nodes, t.attrs, t.text, t.doc, source, explicit, has,
		pool, loads, diag, refusal, facts, s.body, s.t, s.hd, s.marks, s.cue, s.order)
	base := &sceneState{nodes: t.nodes, attrs: t.attrs, text: t.text, org: port.NewCells(),
		undo: port.NewCells()}
	if r == 0 || r == 1 {
		e.cfg.mediaBegin(t, s.media)
	}
	s.checkpoints = []*sceneState{base}
	s.width, s.height = 0, 0
	if r == 0 {
		s.has = true
		s.width, s.height = port.CellsAt(facts, morph.MfWidth()), port.CellsAt(facts, morph.MfHeight())
		// THE SCENE'S WARNINGS ARE EVERY EVENT'S (VT-29), so the creation walk
		// applies them all, and keeps a checkpoint every sceneEvery groups.
		w := base.clone()
		groups := port.NewCells()
		morph.VtGroupEnds(s.cue, s.order, groups)
		for g := int32(0); g < port.CellsLen(groups); g++ {
			to := port.CellsAt(groups, g)
			s.ends = append(s.ends, to)
			if !w.record(s, to, diag, refusal) {
				r = -1
				break
			}
			w.count = to
			if (g+1)%sceneEvery == 0 {
				s.checkpoints = append(s.checkpoints, w.clone())
			}
		}
	}
	if r < 0 {
		s.refusal = string(refusal.V)
	}
	s.diags = parseDiagnostics(diag.V)
	if s.width <= 0 || s.height <= 0 {
		s.width, s.height = e.cfg.vtWidth, e.cfg.vtHeight
	}
	if s.width <= 0 || s.height <= 0 {
		s.width, s.height = 1920, 1080
	}
	return s
}

// Diagnostics is every timeline diagnostic, errors first in file order, and
// after the first frame whose content ran past its page, `vt-frame-overflow`.
func (s *Scene) Diagnostics() []Diagnostic {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.diags)
}

// Size is the scene's authored size in CSS px: the timeline's `size`, the
// `frame-size` setting, or 1920x1080.
func (s *Scene) Size() (width, height int32) { return s.width, s.height }

func (s *Scene) refused() {
	if s.refusal != "" {
		panic(s.refusal)
	}
}

// Canonical is the timeline in canonical form (design §6.6), which `nome
// timeline fmt` writes; it refuses a timeline with errors.
func (s *Scene) Canonical() (out string, err error) {
	defer recovered(&err)
	s.refused()
	if !s.has {
		panic("vt-json: the scene has no timeline")
	}
	b, refusal := port.NewBytes(), port.NewBytes()
	if morph.VtCanonical(s.body.V, b, refusal) != 1 {
		panic(string(refusal.V))
	}
	return string(b.V), nil
}

// stateAt moves the walk to count events and answers a copy of the tree.
func (s *Scene) stateAt(count int32) *TreeBuilder {
	w := s.work
	// THE NEAREST CHECKPOINT AT OR BEFORE THE TARGET, unless the live state is
	// already nearer (VT-27).
	var cp *sceneState
	for _, c := range s.checkpoints {
		if c.count <= count {
			cp = c
		}
	}
	if w == nil || w.count > count || w.count < cp.count {
		w = cp.clone()
	}
	if w.count < count {
		diag, refusal := port.NewBytes(), port.NewBytes()
		if !w.apply(s, count, diag, refusal) {
			panic(string(refusal.V))
		}
		w.count = count
	}
	s.work = w
	c := w.clone()
	return &TreeBuilder{nodes: c.nodes, attrs: c.attrs, text: c.text, doc: s.doc,
		quirks: s.quirks, finished: true}
}

func (s *Scene) due(t Time) int32 {
	return morph.VtDue(s.cue, s.order, []byte(t.text))
}

// engineFor is the frame engine for one batch's settings (VT-26): the
// scene's engine with those settings, the scene medium (`sk-scene`), the
// frame's page and the output scale.
func (s *Scene) engineFor(set map[string]string, format int32) *sceneEngine {
	set = s.presetSettings(set)
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	key := fmt.Sprint(format)
	for _, n := range names {
		key += "\x00" + n + "\x00" + set[n]
	}
	if se, ok := s.engines[key]; ok {
		return se
	}
	c := *s.e.cfg
	c.settings = maps.Clone(s.e.cfg.settings)
	if c.settings == nil {
		c.settings = map[int32]int32{}
	}
	c.limits = maps.Clone(s.e.cfg.limits)
	if s.e.cfg.job != nil {
		c.job = port.NewCells()
		port.CellsAppend(c.job, s.e.cfg.job, 0, port.CellsLen(s.e.cfg.job))
	}
	c.err = nil
	if format == framePNG {
		c.settings[settings.SkOutputFormat()] = 1
	}
	for _, n := range names {
		c.setting(n, set[n])
	}
	// A SEQUENCE'S FRAMES ARE RAW PIXELS (VT-164), whatever output-format says.
	if format == frameRaw {
		c.settings[settings.SkOutputFormat()] = emitfile.EfFrameFormat()
	}
	// A FRAME'S TREE IS MORPHED BY THE SCENE, never again by `time`.
	c.vtTime = ""
	if c.vtScale != "" {
		refusal := port.NewBytes()
		dpi := morph.VtOutputDpi([]byte(c.vtScale), s.width, s.height, refusal)
		if dpi < 0 {
			panic(string(refusal.V))
		}
		c.settings[settings.SkRasterDpi()] = dpi
	}
	c.settings[settings.SkScene()] = 1
	c.sheets = append(slices.Clone(c.sheets), cfgSheet{
		css: fmt.Sprintf("@page{size:%dpx %dpx;margin:0}", s.width, s.height), origin: 0})
	se := &sceneEngine{e: newEngine(&c), m: Medium{Inline: s.width * 64,
		FirstRoom: s.height * 64, NextRoom: s.height * 64}, ledgers: map[int32]*animLedger{},
		snaps: map[int32]*Document{}}
	s.engines[key] = se
	return se
}

// StateAt is the morphed document at t, expanded and resolved under the
// scene medium: for inspection, or Project and Emit for a PDF of frame t.
func (s *Scene) StateAt(t Time) (d *Document, err error) {
	defer recovered(&err)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused()
	se := s.engineFor(nil, frameNone)
	count := s.due(t)
	leave := se.e.cfg.execution.Enter()
	defer leave()
	for {
		tb := s.stateAt(count)
		r := s.run(se, count, t, treeNodes(tb), false)
		tb.anim = r
		d = se.e.expandBuilt(tb, s.prepended, false, false, newGenMemo())
		d.resolve(se.e)
		s.mediaSetup()
		s.attachMedia(d, s.mediaRows(t, se.frameDpi()))
		if !r.missing {
			se.keep(count, r)
			s.noteCuts(count, r)
			return d, nil
		}
		s.satisfy(se, count, r)
	}
}

// RenderFrame is frame t: page 1 of the state at t on the frame medium.
// settings are ordinary setting names and values (`output-format` png, the
// default, svg or pdf; `output-scale`; `raster-dpi`; ...), the same names
// Config.Setting takes.
func (s *Scene) RenderFrame(t Time, settings map[string]string) (frame []byte, err error) {
	err = s.RenderFrames([]Time{t}, settings, func(_ int, f []byte) bool {
		frame = f
		return false
	})
	return frame, err
}

// RenderFrames renders every time in times (any order, repeats allowed)
// with one settings record, and gives each frame to each as it finishes,
// with its index in times; each answering true cancels the rest (the
// callback-cancels pattern of Packs). The first time requested is rendered
// first, then the rest in time order, walking the scene forward once; times
// with the same state share one frame. The scene keeps its checkpoints and
// its live state for the next batch (VT-27).
func (s *Scene) RenderFrames(times []Time, settings map[string]string, each func(index int, frame []byte) bool) (err error) {
	defer recovered(&err)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused()
	if len(times) == 0 {
		return nil
	}
	se := s.engineFor(settings, framePNG)
	func() {
		leave := se.e.cfg.execution.Enter()
		defer leave()
		s.mediaSetup()
	}()
	dpi := se.frameDpi()
	byCount := map[int32][]int{}
	var counts []int32
	for i, t := range times {
		if t.text == "" {
			panic("vt-time: a zero Time is not a time; make one with ParseTime")
		}
		c := s.due(t)
		if _, ok := byCount[c]; !ok {
			counts = append(counts, c)
		}
		byCount[c] = append(byCount[c], i)
	}
	first := counts[0]
	rest := slices.Clone(counts[1:])
	sort.Slice(rest, func(a, b int) bool { return rest[a] < rest[b] })
	for _, c := range append([]int32{first}, rest...) {
		// TWO TIMES SHARE A FRAME when their states are the same and so is
		// every animation's phase, iteration and progress (VT3, VT-128): the
		// fingerprint, read off the count's ledger once a frame has folded it.
		type shared struct {
			print *port.Cells
			frame []byte
		}
		var done []shared
		for _, i := range byCount[c] {
			var frame []byte
			var print *port.Cells
			// AND EVERY PICTURE'S: the media rows (VT6) end the print, so
			// two times of one group share a frame only when each video
			// shows the same picture.
			rows := s.mediaRows(times[i], dpi)
			if l := se.ledgers[c]; l != nil {
				print = port.NewCells()
				tn, td := timeRational(times[i].text)
				transit.TrPrint(l.cells, l.tx, tn, td, print)
				port.CellsAppend(print, rows, 0, port.CellsLen(rows))
				for _, f := range done {
					if animate.AmSame(f.print, print) == 1 {
						frame = f.frame
						break
					}
				}
			} else {
				for _, f := range done {
					if f.print != nil && animate.AmSame(f.print, rows) == 1 {
						frame = f.frame
						break
					}
				}
			}
			if frame == nil {
				frame = s.frame(se, c, times[i], rows)
				if l := se.ledgers[c]; l != nil {
					print = port.NewCells()
					tn, td := timeRational(times[i].text)
					transit.TrPrint(l.cells, l.tx, tn, td, print)
					port.CellsAppend(print, rows, 0, port.CellsLen(rows))
				} else {
					print = rows
				}
				done = append(done, shared{print, frame})
			}
			var stop bool
			s.unlocked(func() { stop = each(i, frame) })
			if stop {
				return nil
			}
		}
	}
	return nil
}

// unlocked runs a caller's callback with the scene's lock released, taking
// it back however the callback ends (VT-175): a callback may call its own
// scene (a frame, a sequence, the diagnostics), which a lock held across it
// would deadlock, as Go's mutex is not reentrant. What a walk keeps across
// the call is its own; the scene's state is read again under the lock.
func (s *Scene) unlocked(f func()) {
	s.mu.Unlock()
	defer s.mu.Lock()
	f()
}

// prevCount is the event count of the group before count's: -1 for the
// base document (count 0), 0 for the first group.
func (s *Scene) prevCount(count int32) int32 {
	if count <= 0 {
		return -1
	}
	prev := int32(0)
	for _, c := range s.ends {
		if c < count {
			prev = c
		}
	}
	return prev
}

// run is the animation run of the state at count rendered at time at: the
// previous group's ledger folded with this state's facts at the group's
// cue time; facts says to animate nothing, for a document cascaded only for
// its facts. keep stores what the cascade folded.
func (s *Scene) run(se *sceneEngine, count int32, at Time, fixed int32, facts bool) *animRun {
	tn, td := timeRational(at.text)
	gt := port.NewCells()
	morph.VtGroupTime(s.cue, s.order, count, gt)
	r := &animRun{tn: tn, td: td, fixed: fixed, gn: vtime.VtNum(gt, 0), gd: vtime.VtDen(gt, 0),
		facts: facts}
	if !facts {
		r.use = se.ledgers[count]
	}
	if r.use == nil {
		if prev := s.prevCount(count); prev >= 0 {
			r.prev = se.ledgers[prev]
			r.want = r.prev == nil
		}
		r.snap = se.snaps[count]
	}
	return r
}

// keep records the ledger a cascade folded for count.
func (se *sceneEngine) keep(count int32, r *animRun) {
	if r.folded != nil {
		se.ledgers[count] = r.folded
		delete(se.snaps, count)
	}
}

// noteCuts says, once a count, the group's `remove` cues that ended a
// running animation or transition (`vt-exit-cut`, VT-142).
func (s *Scene) noteCuts(count int32, r *animRun) {
	if r.cuts == 0 || s.cutSaid[count] {
		return
	}
	if s.cutSaid == nil {
		s.cutSaid = map[int32]bool{}
	}
	s.cutSaid[count] = true
	line := port.NewBytes()
	morph.VtExitCut(s.body, s.t, s.hd, s.cue, s.order, s.prevCount(count), count, line)
	s.diags = append(s.diags, parseDiagnostics(line.V)...)
}

// satisfy makes what a run found missing (VT4): the previous group's
// ledger, or the previous state's document at the group's time.
func (s *Scene) satisfy(se *sceneEngine, count int32, r *animRun) {
	if r.want {
		s.ledgersTo(se, s.prevCount(count))
	}
	if r.needSnap {
		s.snapshot(se, count)
	}
}

// snapshot is the previous state's document at count's group time, its
// animations and transitions evaluated there: the before-change style of
// count's transitions (css-transitions-1 3).
func (s *Scene) snapshot(se *sceneEngine, count int32) {
	prev := s.prevCount(count)
	s.ledgersTo(se, prev)
	gt := port.NewCells()
	morph.VtGroupTime(s.cue, s.order, count, gt)
	tb := s.stateAt(prev)
	r := &animRun{tn: vtime.VtNum(gt, 0), td: vtime.VtDen(gt, 0), fixed: treeNodes(tb), gd: 1,
		use: se.ledgers[prev]}
	tb.anim = r
	e := se.e
	leave := e.cfg.execution.Enter()
	defer leave()
	se.snaps[count] = e.expandBuilt(tb, s.prepended, false, false, newGenMemo())
}

// ledgersTo folds every group's ledger up to count that no frame has: each
// state cascaded for its facts alone, in event order (VT3).
func (s *Scene) ledgersTo(se *sceneEngine, count int32) {
	chain := []int32{}
	for c := count; c >= 0 && se.ledgers[c] == nil; c = s.prevCount(c) {
		chain = append(chain, c)
	}
	for k := len(chain) - 1; k >= 0; k-- {
		c := chain[k]
		tb := s.stateAt(c)
		fixed := treeNodes(tb)
		e := se.e
		r := func() *animRun {
			leave := e.cfg.execution.Enter()
			defer leave()
			r := s.run(se, c, Time{"0s"}, fixed, true)
			tb.anim = r
			e.expandBuilt(tb, s.prepended, false, false, newGenMemo())
			se.keep(c, r)
			return r
		}()
		if r.needSnap {
			// THE TRANSITIONS' BEFORE-CHANGE STYLE, then the fold again.
			s.snapshot(se, c)
			k++
			continue
		}
		s.noteCuts(c, r)
		if se.ledgers[c] == nil {
			// A STATE THAT NEITHER ANIMATES NOR TRANSITIONS folds nothing:
			// its ledger is empty.
			se.ledgers[c] = emptyLedger()
		}
	}
}

func (s *Scene) frame(se *sceneEngine, count int32, at Time, rows *port.Cells) []byte {
	tb := s.stateAt(count)
	fixed := treeNodes(tb)
	e := se.e
	leave := e.cfg.execution.Enter()
	defer leave()
	r := s.run(se, count, at, fixed, false)
	tb.anim = r
	d := e.expandBuilt(tb, s.prepended, false, false, newGenMemo())
	if r.missing {
		s.satisfy(se, count, r)
		return s.frame(se, count, at, rows)
	}
	se.keep(count, r)
	s.noteCuts(count, r)
	d.renderOwned = true
	d.resolve(e)
	s.attachMedia(d, rows)
	p := e.project(d, se.m)
	out := e.emit(p, d)
	one := morph.VtPageOne(out)
	if int(one) < len(out) && !s.overflowed {
		s.overflowed = true
		line := port.NewBytes()
		morph.VtOverflow([]byte(at.text), line)
		s.diags = append(s.diags, parseDiagnostics(line.V)...)
	}
	return out[:one]
}

// sceneSetting takes the scene settings (VT1); false for any other name.
// Every value is checked by kin's reader, and a refusal is the config's
// error like any setting's.
func (c *Config) sceneSetting(name, value string) bool {
	switch name {
	case "time":
		out := port.NewBytes()
		if morph.VtTimeText([]byte(value), out) != 1 {
			panic(string(out.V))
		}
		c.vtTime = string(out.V)
		if c.settings == nil {
			c.settings = map[int32]int32{}
		}
		c.settings[settings.SkScene()] = 1
	case "strict-timeline":
		if value != "on" && value != "off" {
			panic(fmt.Sprintf("`%s` is not a strict-timeline setting nome knows. Say one of: on, off.", value))
		}
		c.vtStrict = value == "on"
	case "frame-size":
		w, h, ok := strings.Cut(value, "x")
		wn, e1 := strconv.Atoi(w)
		hn, e2 := strconv.Atoi(h)
		if !ok || e1 != nil || e2 != nil || wn < 1 || hn < 1 || wn > 16384 || hn > 16384 {
			panic(fmt.Sprintf("`%s` is not a frame-size nome takes: say WxH in CSS px, each 1 to 16384.", value))
		}
		c.vtWidth, c.vtHeight = int32(wn), int32(hn)
	case "output-scale":
		refusal := port.NewBytes()
		// CHECKED HERE AGAINST NO SCENE (a 96 by 96 one) for its form; the
		// aspect is checked when a scene renders with it.
		if morph.VtOutputDpi([]byte(value), 96, 96, refusal) < 0 && !strings.Contains(value, "x") {
			panic(string(refusal.V))
		}
		c.vtScale = value
	default:
		return false
	}
	return true
}

// morphFor applies the `time` setting's morph to a built tree (VT-22): the
// document's own timeline at c.vtTime, before stage 0. A tree with no
// timeline is left alone; a refusal panics with its `name: message`.
func (c *Config) morphFor(t *TreeBuilder) {
	if c.vtTime == "" {
		return
	}
	strict := int32(0)
	if c.vtStrict {
		strict = 1
	}
	var explicit []byte
	has := int32(0)
	if c.vtTimeline != nil {
		explicit, has = []byte(*c.vtTimeline), 1
	}
	diag, refusal, facts, org := port.NewBytes(), port.NewBytes(), port.NewCells(), port.NewCells()
	pool, loads := c.sceneLoads(t, explicit, has)
	if morph.VtMorph(t.nodes, t.attrs, t.text, t.doc, t.src, explicit, has, pool, loads,
		[]byte(c.vtTime), strict, diag, refusal, facts, org) < 0 {
		panic(string(refusal.V))
	}
}
