package nome

import (
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"runtime"
	"strconv"
	"sync"

	"nome/animate"
	"nome/emitfile"
	"nome/morph"
	"nome/port"
	"nome/transit"
	"nome/settings"
	"nome/vtenc"
	"nome/vtseq"
)

// VT5: FRAME SEQUENCES (SPEC-VT 5, design §7). A sequence is the frames at
// start + i*D/N for every i whose time is before the range's end, over exact
// rational time (`nome.vtseq`). Rendering is planned first: each frame's
// event count and animation fingerprint (VT-128) say which consecutive
// frames are the same picture, so the encoder is told the picture count
// when it opens and every picture is drawn once. Pictures are drawn a
// window at a time (`vs-window`: `frame-window-bytes` over the frame's
// size, never the thread count), each window split into contiguous chains
// whose frames after the first redraw only what changed (VT-105, VT-164),
// and handed to the encoder in order as the window completes; a window
// waits for the encoder, so a slow encoder holds the render back and no
// sequence is ever held whole. The scene's lock is not held while a
// picture is with the caller (VT-175), so a callback may call its scene.

// Sequence names a frame sequence: Range is `A..B` (times, `f` frames or
// marks; either end may be left out; empty is the whole scene, which needs
// a duration) and Fps the rate (`30`, `24000/1001`, `29.97`; empty is the
// timeline's, else 30).
type Sequence struct {
	Range, Fps string
}

// Frames renders seq and gives each picture to each, in order: premultiplied
// RGBA8, with its span and damage. An error from each stops the sequence and
// is the answer.
func (s *Scene) Frames(seq Sequence, settings map[string]string, each func(f Picture) error) (err error) {
	defer recovered(&err)
	defer func() {
		if r := recover(); r != nil {
			if st, ok := r.(stopSequence); ok {
				err = st.err
				return
			}
			panic(r)
		}
	}()
	s.sequence(seq, settings, []string{"rgba8"}, audioNone, func(StreamInfo) error { return nil }, func(f Picture) error {
		if e := each(f); e != nil {
			panic(stopSequence{e})
		}
		return nil
	})
	return nil
}

// stopSequence carries a Frames callback's error out of the sequence as it is.
type stopSequence struct{ err error }

// Encode renders seq through enc into w and answers what the encoder says
// it wrote. An encoder error is `encoder-failed` (KindRefused) naming it.
func (s *Scene) Encode(seq Sequence, settings map[string]string, enc Encoder, w io.Writer) (written int64, err error) {
	defer recovered(&err)
	if enc == nil {
		panic("vt-encoder-required: a sequence needs an encoder; a library never picks one (BuiltinEncoder names nome's)")
	}
	name := enc.Name()
	caps := enc.Capabilities()
	var session EncoderSession
	fail := func(e error) {
		if e != nil {
			panic(fmt.Sprintf("encoder-failed: the `%s` encoder failed: %s", name, e.Error()))
		}
	}
	straight := false
	audio := audioDropped
	if caps.Audio {
		audio = audioTaken
	}
	s.sequence(seq, settings, caps.Formats, audio, func(info StreamInfo) error {
		straight = vtenc.VeStraight([]byte(info.Format.Name)) == 1
		var e error
		session, e = enc.Open(info, w)
		fail(e)
		if session == nil {
			fail(fmt.Errorf("Open answered no session"))
		}
		if n, ok := session.(EncoderNoticer); ok {
			n.Notice(fmt.Sprintf("%dx%d at %s fps, %d frames in %d pictures", info.Width, info.Height,
				info.Fps, info.Frames, info.Pictures))
		}
		return nil
	}, func(f Picture) error {
		if !caps.Alpha {
			s.alphaDropped(f.Pixels)
		}
		if straight {
			out := port.NewBytes()
			vtenc.VeUnpremultiply(f.Pixels, out)
			f.Pixels = out.V
		}
		fail(session.Frame(f))
		return nil
	})
	written, e := session.Finish()
	fail(e)
	return written, nil
}

// alphaDropped notes, once a scene, that an encoder without alpha was given
// a frame with transparency.
func (s *Scene) alphaDropped(px []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.alphaNoted {
		return
	}
	for i := 3; i < len(px); i += 4 {
		if px[i] != 255 {
			s.alphaNoted = true
			s.diags = append(s.diags, Diagnostic{Name: "vt-alpha-dropped", Severity: "warning",
				Message: "the encoder keeps no alpha, and a frame has transparency; it is composited as the encoder does"})
			return
		}
	}
}

type seqPicture struct {
	index, span int
	count       int32
	time        Time
	// media: the picture's media rows (VT6), which its frame attaches.
	media *port.Cells
}

// What a sequence does with its audio plan (VT7): nothing but hand it over
// without bytes (Frames), load every source's bytes (an encoder that takes
// audio), or say `vt-audio-dropped` when it has sound (one that does not).
const (
	audioNone = iota
	audioTaken
	audioDropped
)

// sequence plans seq, opens the stream and renders it.
func (s *Scene) sequence(seq Sequence, set map[string]string, formats []string, audio int,
	open func(StreamInfo) error, each func(Picture) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused()
	// THE ENGINE FIRST: its limits (`frames`, `frame-window-bytes`) are in
	// force only inside its execution frame.
	se := s.engineFor(set, frameRaw)
	plan, refusal := port.NewCells(), port.NewBytes()
	var count, window int32
	func() {
		leave := se.e.cfg.execution.Enter()
		defer leave()
		count = vtseq.VsPlan([]byte(seq.Range), []byte(seq.Fps), s.body.V, s.t, s.hd, s.marks, s.cue, s.order,
			plan, refusal)
	}()
	if count < 0 {
		panic(string(refusal.V))
	}
	var format FrameFormat
	found := false
	for _, f := range formats {
		if format, found = frameFormat(f); found {
			break
		}
	}
	if !found {
		panic(fmt.Sprintf("encoder-format: the encoder takes none of the frame formats nome makes (%v); nome makes rgba8 and rgba8-straight", formats))
	}
	dpi := int32(96)
	if v, ok := se.e.cfg.settings[settings.SkRasterDpi()]; ok {
		dpi = v
	}
	w, h := vtseq.VsRasterSize(s.width, dpi), vtseq.VsRasterSize(s.height, dpi)
	func() {
		leave := se.e.cfg.execution.Enter()
		defer leave()
		window = vtseq.VsWindow(w, h)
	}()

	func() {
		leave := se.e.cfg.execution.Enter()
		defer leave()
		s.mediaSetup()
	}()
	// THE PLAN: every frame's count and fingerprint (its media rows too,
	// VT6), pictures by runs.
	var pics []seqPicture
	var last *port.Cells
	for i := 0; i < int(count); i++ {
		text := port.NewBytes()
		if vtseq.VsTime(plan, int32(i), text) != 1 {
			panic("vt-range: a frame of the range is past the times nome holds exactly")
		}
		t := Time{string(text.V)}
		c := s.due(t)
		if se.ledgers[c] == nil {
			s.ledgersTo(se, c)
		}
		print := port.NewCells()
		tn, td := timeRational(t.text)
		transit.TrPrint(se.ledgers[c].cells, se.ledgers[c].tx, tn, td, print)
		rows := s.mediaRows(t, dpi)
		port.CellsAppend(print, rows, 0, port.CellsLen(rows))
		if n := len(pics); n > 0 && pics[n-1].count == c && animate.AmSame(last, print) == 1 {
			pics[n-1].span++
			continue
		}
		pics = append(pics, seqPicture{index: i, span: 1, count: c, time: t, media: rows})
		last = print
	}
	var sound AudioPlan
	func() {
		leave := se.e.cfg.execution.Enter()
		defer leave()
		var cells *port.Cells
		sound, cells = s.audioPlan(plan, audio == audioTaken)
		if audio == audioDropped {
			s.audioDropped(cells)
		}
	}()
	rate, start, length := port.NewBytes(), port.NewBytes(), port.NewBytes()
	vtseq.VsRateText(plan, rate)
	vtseq.VsStartText(plan, start)
	vtseq.VsDurationText(plan, length)
	var err error
	s.unlocked(func() {
		err = open(StreamInfo{Width: int(w), Height: int(h), Fps: string(rate.V), Start: Time{string(start.V)},
			Duration: Time{string(length.V)}, Frames: int(count), Pictures: len(pics), DPI: int(dpi),
			Format: format, Audio: sound})
	})
	if err != nil {
		panic(err)
	}

	// THE WINDOWS. Chains: one when the config is serial, else a window
	// split over the workers; chain j keeps its history across windows.
	chains := 1
	if se.e.cfg.executor != nil || port.TasksParallel() {
		chains = min(int(window), runtime.GOMAXPROCS(0))
	}
	histories := make([]*port.FrameHistory, chains)
	for j := range histories {
		histories[j] = &port.FrameHistory{Surface: uint64(j + 1)}
	}
	var mu sync.Mutex
	for at := 0; at < len(pics); at += int(window) {
		stop := min(at+int(window), len(pics))
		n := stop - at
		trees := make([]*TreeBuilder, n)
		for k := range trees {
			trees[k] = s.stateAt(pics[at+k].count)
		}
		raws := make([][]byte, n)
		units := min(chains, n)
		first := make([]bool, n)
		for j := 0; j < units; j++ {
			first[j*n/units] = true
		}
		draw := func(j int) {
			lo, hi := j*n/units, (j+1)*n/units
			for k := lo; k < hi; k++ {
				raws[k] = s.seqFrame(se, trees[k], pics[at+k], histories[j], &mu)
			}
		}
		if units == 1 {
			draw(0)
		} else {
			func() {
				leave := se.e.cfg.execution.Enter()
				defer leave()
				port.ParallelFor(units, draw)
			}()
		}
		for k := 0; k < n; k++ {
			p := pics[at+k]
			f := parseRawFrame(raws[k], w, h)
			// A CHAIN'S FIRST PICTURE follows another chain's frame, so what
			// it redrew says nothing about the picture before it.
			if chains > 1 && first[k] {
				f.Damage = nil
			}
			f.Index, f.Span, f.Time = p.index, p.span, p.time
			raws[k] = nil
			s.unlocked(func() { err = each(f) })
			if err != nil {
				panic(err)
			}
		}
	}
}

// presetSettings layers a quality preset's output scale (VT-72) under the
// explicit settings: `thumbnail` and `draft` pick a raster dpi unless
// `output-scale` or `raster-dpi` is set.
func (s *Scene) presetSettings(set map[string]string) map[string]string {
	q, ok := set["quality"]
	if !ok {
		return set
	}
	if _, ok := set["output-scale"]; ok {
		return set
	}
	if _, ok := set["raster-dpi"]; ok {
		return set
	}
	code := settings.SkQualityOf([]byte(q))
	if code < 0 {
		return set
	}
	out := maps.Clone(set)
	out["raster-dpi"] = strconv.Itoa(int(vtseq.VsPresetDpi(code, s.width)))
	return out
}

// seqFrame draws one picture as the next frame of chain h: the raw frame.
func (s *Scene) seqFrame(se *sceneEngine, tb *TreeBuilder, p seqPicture, h *port.FrameHistory, mu *sync.Mutex) []byte {
	fixed := treeNodes(tb)
	e := se.e
	leave := e.cfg.execution.Enter()
	defer leave()
	restore := port.InstallFrameHistory(h)
	defer restore()
	h.Frame++
	r := s.run(se, p.count, p.time, fixed, false)
	tb.anim = r
	d := e.expandBuilt(tb, s.prepended, false, false, newGenMemo())
	if r.missing {
		panic("internal: a sequence frame's animation ledger was not planned")
	}
	d.renderOwned = true
	d.resolve(e)
	s.attachMedia(d, p.media)
	pr := e.project(d, se.m)
	out := e.emit(pr, d)
	if len(out) >= 16 && binary.LittleEndian.Uint32(out[12:]) > 1 {
		mu.Lock()
		if !s.overflowed {
			s.overflowed = true
			line := port.NewBytes()
			morph.VtOverflow([]byte(p.time.text), line)
			s.diags = append(s.diags, parseDiagnostics(line.V)...)
		}
		mu.Unlock()
	}
	return out
}

// parseRawFrame reads `ef-frame-page`'s raw frame: `NRF1`, width, height,
// pages, the region count (-1: all) and regions, then the pixels.
func parseRawFrame(raw []byte, w, h int32) Picture {
	le := binary.LittleEndian
	if len(raw) < 20 || le.Uint32(raw) != uint32(emitfile.EfFrameMagic()) {
		panic("internal: a sequence frame is not a raw frame")
	}
	fw, fh := int32(le.Uint32(raw[4:])), int32(le.Uint32(raw[8:]))
	if fw != w || fh != h {
		panic(fmt.Sprintf("internal: a sequence frame is %dx%d, not the planned %dx%d", fw, fh, w, h))
	}
	regions := int32(le.Uint32(raw[16:]))
	at := 20
	var damage []RasterRect
	if regions >= 0 {
		damage = make([]RasterRect, regions)
		for k := range damage {
			v := func(o int) int { return int(int32(le.Uint32(raw[at+o*4:]))) }
			damage[k] = RasterRect{X0: v(0), Y0: v(1), X1: v(2), Y1: v(3)}
			at += 16
		}
	}
	return Picture{Width: int(w), Height: int(h), Pixels: raw[at : at+int(w*h*4)], Damage: damage}
}
