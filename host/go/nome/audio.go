package nome

import (
	"nome/port"
	"nome/resources"
	"nome/vtaudio"
	"nome/vtmedia"
	"nome/vtseq"
)

// VT7: THE AUDIO PLAN (SPEC-VT 4, design §4.5, VT-200..). Everything it
// means is kin's (`nome.vtaudio` over the media clock's segments); this file
// turns the kin plan into an AudioPlan and loads each source's bytes through
// the Resource port when the encoder takes audio.

// Audio is seq's audio plan with every source's bytes: what an encoder that
// takes audio is opened with. It renders no frame.
func (s *Scene) Audio(seq Sequence) (out AudioPlan, err error) {
	defer recovered(&err)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused()
	se := s.engineFor(map[string]string{}, frameRaw)
	leave := se.e.cfg.execution.Enter()
	defer leave()
	s.mediaSetup()
	plan, refusal := port.NewCells(), port.NewBytes()
	if vtseq.VsPlan([]byte(seq.Range), []byte(seq.Fps), s.body.V, s.t, s.hd, s.marks, s.cue, s.order,
		plan, refusal) < 0 {
		panic(string(refusal.V))
	}
	out, _ = s.audioPlan(plan, true)
	return out, nil
}

// audioPlan is the plan of a sequence plan; with blobs, each source's bytes
// loaded (a source that no longer loads is marked failed, its
// `vt-media-load` said, and the plan made again without it).
func (s *Scene) audioPlan(seq *port.Cells, blobs bool) (AudioPlan, *port.Cells) {
	m := s.media
	for {
		plan, srcs := port.NewCells(), port.NewCells()
		vtaudio.VaPlan(m.ml, m.msrc, seq, vtaudio.VaDefaultRate(), plan, srcs)
		out := AudioPlan{Rate: int(vtaudio.VaRate(plan)), Channels: int(vtaudio.VaChannels()), Layout: "stereo",
			Samples: vtaudio.VaSamples(plan), Sources: []AudioSource{}, Segments: []AudioSegment{}}
		text := port.NewBytes()
		vtaudio.VaSpanText(plan, 0, text)
		out.Start = Time{string(text.V)}
		vtaudio.VaSpanText(plan, 1, text)
		out.Duration = Time{string(text.V)}
		var res *resources.Resources
		failed := false
		for i := int32(0); i < port.CellsLen(srcs); i++ {
			url, file := port.NewBytes(), port.NewBytes()
			vtaudio.VaSourceUrl(srcs, m.mn, i, url)
			vtaudio.VaSourceFile(srcs, m.mn, i, file)
			src := AudioSource{URL: string(url.V), File: string(file.V)}
			if blobs {
				if res == nil {
					res = resources.New(m.base)
					for _, r := range s.e.cfg.resolvers {
						res.Resolver(r.scheme, r.fn)
					}
				}
				o := res.Get(src.URL)
				if o.Kind != resources.Found {
					vtmedia.VmSourcePut(m.msrc, port.CellsAt(srcs, i), vtmedia.VsFailed(), int32(o.Kind), nil, 0, 0, 0)
					failed = true
					continue
				}
				src.Blob = o.Bytes
			}
			out.Sources = append(out.Sources, src)
		}
		if failed {
			s.mediaNotesAgain()
			continue
		}
		for r := int32(0); r < vtaudio.VaCount(plan); r++ {
			g := AudioSegment{Element: int(vtaudio.VaAt(plan, r, vtaudio.VafElement())),
				Tag: "audio", Source: int(vtaudio.VaAt(plan, r, vtaudio.VafSource())),
				Muted: vtaudio.VaAt(plan, r, vtaudio.VafMuted()) == 1,
				At: vtaudio.VaSample(plan, r, 0), Length: vtaudio.VaSample(plan, r, 1),
				From: vtaudio.VaSample(plan, r, 2), To: vtaudio.VaSample(plan, r, 3)}
			if vtaudio.VaAt(plan, r, vtaudio.VafKind()) == 1 {
				g.Tag = "video"
			}
			vtaudio.VaIdText(plan, m.mn, r, text)
			g.ID = string(text.V)
			times := []*Time{&g.Start, &g.End, &g.In, &g.Out}
			for k, t := range times {
				vtaudio.VaTimeText(plan, r, int32(k), text)
				*t = Time{string(text.V)}
			}
			vtaudio.VaValueText(plan, r, 0, text)
			g.Rate = string(text.V)
			vtaudio.VaValueText(plan, r, 1, text)
			g.Gain = string(text.V)
			out.Segments = append(out.Segments, g)
		}
		js := port.NewBytes()
		vtaudio.VaJson(plan, srcs, m.mn, js)
		out.JSON = string(js.V)
		return out, plan
	}
}

// mediaNotesAgain adds the media warnings not yet said (a source the audio
// plan could not load after the setup had).
func (s *Scene) mediaNotesAgain() {
	notes := port.NewBytes()
	vtmedia.VmNotes(s.media.ml, s.media.msrc, s.media.mn, notes)
	for _, d := range parseDiagnostics(notes.V) {
		seen := false
		for _, e := range s.diags {
			if e.Name == d.Name && e.Message == d.Message {
				seen = true
				break
			}
		}
		if !seen {
			s.diags = append(s.diags, d)
		}
	}
}

// audioDropped says, once a scene, that an encoder that takes no audio was
// given a sequence with sound (`vt-audio-dropped`, kin's words).
func (s *Scene) audioDropped(plan *port.Cells) {
	if s.audioNoted || plan == nil {
		return
	}
	line := port.NewBytes()
	if vtaudio.VaDropped(plan, line) == 1 {
		s.audioNoted = true
		s.diags = append(s.diags, parseDiagnostics(line.V)...)
	}
}
