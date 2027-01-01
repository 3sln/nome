package nome

import (
	"fmt"
	"strings"
	"sync"

	"nome/limits"
	"nome/morph"
	"nome/port"
	"nome/resources"
	"nome/settings"
	"nome/srcset"
	"nome/vtmedia"
)

// VT6: THE MEDIADECODER PORT (SPEC-VT 4, design §4.4, VT-180..). nome
// decodes no media (owner decision): a `<video>`'s picture at media time m is
// the decoder's. The port has the raster and encoder ports' shape -- a name,
// capabilities, and an Open that starts a SESSION, one a source -- and it is
// given the bytes the Resource port loaded for the element's `src`, never a
// URL to fetch. Everything the clock means is kin's (`nome.vtmedia`): this
// file loads the sources, asks for pictures and keeps them.

// MediaInfo is what a decoder knows of a source once it is open. Duration is
// exact (a zero Time, "", when unknown: the medium never ends or wraps);
// Width and Height its natural picture size (0 when it has no video); Fps
// its frame rate as `N/D`, "" when unknown; Primaries and Transfer its
// colour tags ("" for sRGB, the only ones nome reads until VT-P1b).
type MediaInfo struct {
	Duration            Time
	Width, Height       int
	Fps                 string
	HasAudio            bool
	Primaries, Transfer string
}

// MediaRequest asks for the picture at media time Time: the decoder's frame
// with the greatest presentation time <= Time. Width and Height are the size
// nome would draw it at (the preset's raster scale, never above the natural
// size), and Format the pixel record nome would like; both are hints -- nome
// scales and converts whatever arrives.
type MediaRequest struct {
	Time          Time
	Width, Height int
	Format        FrameFormat
}

// MediaFrame is a decoder's answer: Width x Height pixels in Format
// (`rgba8`, premultiplied, or `rgba8-straight`), rows top to bottom, and the
// frame's actual presentation time. A frame with nil Pixels is absent: the
// element shows its poster, or nothing.
type MediaFrame struct {
	Time          Time
	Width, Height int
	Format        string
	Pixels        []byte
}

// MediaDecoder opens media sources. An error from any call fails the render
// that needed it with `media-decoder-failed`, returned; the scene stays
// usable and asks again next time.
type MediaDecoder interface {
	Name() string
	// Capabilities are words (`video`, `audio-probe`); unknown ones are ignored.
	Capabilities() []string
	Open(blob []byte, url string) (MediaSession, error)
}

// MediaSession is one open source. Frame may be called from several
// goroutines of one scene, one at a time (nome serialises a session's calls).
type MediaSession interface {
	Info() MediaInfo
	Frame(req MediaRequest) (MediaFrame, error)
	Close() error
}

// MediaNoticer is an optional MediaSession method: one sentence about the
// source (what it is, what it cost).
type MediaNoticer interface {
	Notice(sentence string)
}

// MediaDecoder sets the decoder a scene's `<video>` and `<audio>` elements
// are opened with. Nil, the default, is none: posters only, and media with
// no duration.
func (c *Config) MediaDecoder(d MediaDecoder) *Config {
	c.decoder = d
	return c
}

// sceneMedia is a scene's media: the log the creation walk wrote, the source
// table, the open sessions and the `media-bytes` memo of pictures.
type sceneMedia struct {
	ml, mk, msrc *port.Cells
	mn           *port.Bytes
	base         string
	ready        bool
	sessions     map[int32]MediaSession
	mu           sync.Mutex
	// pictures: the memo, by (source, presentation time, size); asked: the
	// request memo, by (source, media time, size), naming a picture's key.
	pictures map[string]*mediaPicture
	asked    map[string]string
	bytes    int64
	clock    int64
}

type mediaPicture struct {
	im   *Image
	size int64
	used int64
}

func newSceneMedia() *sceneMedia {
	return &sceneMedia{ml: port.NewCells(), mk: port.NewCells(), msrc: port.NewCells(),
		mn: port.NewBytes(), sessions: map[int32]MediaSession{}, pictures: map[string]*mediaPicture{},
		asked: map[string]string{}}
}

// mediaSetup opens every source the log names, once a scene (VT-181): the
// Resource port loads its bytes and the decoder opens them. With no decoder
// nothing is loaded. A decoder that fails is `media-decoder-failed` and the
// setup runs again at the next render.
func (s *Scene) mediaSetup() {
	m := s.media
	if m.ready {
		return
	}
	dec := s.e.cfg.decoder
	srcs := port.NewCells()
	vtmedia.VmSources(m.ml, srcs)
	if dec != nil && port.CellsLen(srcs) > 0 {
		res := resources.New(m.base)
		for _, r := range s.e.cfg.resolvers {
			res.Resolver(r.scheme, r.fn)
		}
		for i := int32(0); i < port.CellsLen(srcs); i++ {
			line := port.CellsAt(srcs, i)
			if _, ok := m.sessions[line]; ok {
				continue
			}
			url := port.NewBytes()
			vtmedia.VmLine(m.mn, line, url)
			o := res.Get(string(url.V))
			if o.Kind != resources.Found {
				vtmedia.VmSourcePut(m.msrc, line, vtmedia.VsFailed(), int32(o.Kind), nil, 0, 0, 0)
				continue
			}
			sess, err := dec.Open(o.Bytes, string(url.V))
			if err != nil {
				panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder could not open %s: %s", dec.Name(), url.V, err.Error()))
			}
			if sess == nil {
				panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder opened %s as nothing", dec.Name(), url.V))
			}
			m.sessions[line] = sess
			info := sess.Info()
			audio := int32(0)
			if info.HasAudio {
				audio = 1
			}
			if vtmedia.VmSourcePut(m.msrc, line, vtmedia.VsOpen(), 0, []byte(info.Duration.text),
				int32(info.Width), int32(info.Height), audio) != 1 {
				panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder gave %s the duration `%s`, which is not a time", dec.Name(), url.V, info.Duration.text))
			}
		}
	}
	notes := port.NewBytes()
	vtmedia.VmNotes(m.ml, m.msrc, m.mn, notes)
	s.diags = append(s.diags, parseDiagnostics(notes.V)...)
	m.ready = true
}

// mediaRows is the pictures of time t at raster dpi (`vm-frames`): a row a
// connected `<video>` with a source. The rows are the frame's media
// fingerprint.
func (s *Scene) mediaRows(t Time, dpi int32) *port.Cells {
	rows := port.NewCells()
	tn, td := timeRational(t.text)
	vtmedia.VmFrames(s.media.ml, s.media.msrc, tn, td, dpi, rows)
	return rows
}

// frameDpi is a frame engine's raster dpi.
func (se *sceneEngine) frameDpi() int32 {
	if v, ok := se.e.cfg.settings[settings.SkRasterDpi()]; ok {
		return v
	}
	return 96
}

// attachMedia gives each `<video>` of rows its picture in d (SPEC-VT 4.3):
// the poster while the show-poster flag is set and it has one, else the
// decoder's frame at its position, else the poster, else nothing.
func (s *Scene) attachMedia(d *Document, rows *port.Cells) {
	m := s.media
	stride := vtmedia.VfStride()
	for r := int32(0); r+stride <= port.CellsLen(rows); r += stride {
		el := port.CellsAt(rows, r)
		if port.CellsAt(rows, r+3) != 1 {
			continue
		}
		if port.CellsAt(rows, r+1) == 1 && d.images[el] != nil && d.images[el].Kind != "" {
			continue
		}
		im := m.picture(s.e.cfg.decoder, rows, r)
		if im == nil {
			continue
		}
		d.images[el] = im
		d.imgDensity[el] = srcset.SsOne()
	}
}

// picture is row r's picture: from the memo, or asked of the source's
// session and kept under `media-bytes`, least recently used let go first.
func (m *sceneMedia) picture(dec MediaDecoder, rows *port.Cells, r int32) *Image {
	m.mu.Lock()
	defer m.mu.Unlock()
	src := port.CellsAt(rows, r+2)
	nw, nh := port.CellsAt(rows, r+4), port.CellsAt(rows, r+5)
	rw, rh := port.CellsAt(rows, r+6), port.CellsAt(rows, r+7)
	at := port.NewBytes()
	vtmedia.VmTimeText(rows, r+8, at)
	ask := fmt.Sprintf("%d\x00%s\x00%dx%d", src, at.V, rw, rh)
	m.clock++
	if key, ok := m.asked[ask]; ok {
		if p := m.pictures[key]; p != nil {
			p.used = m.clock
			return p.im
		}
	}
	sess := m.sessions[src]
	if sess == nil {
		return nil
	}
	format, _ := frameFormat("rgba8")
	f, err := sess.Frame(MediaRequest{Time: Time{string(at.V)}, Width: int(rw), Height: int(rh), Format: format})
	url := port.NewBytes()
	vtmedia.VmLine(m.mn, src, url)
	if err != nil {
		panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder failed on %s at %s: %s", dec.Name(), url.V, at.V, err.Error()))
	}
	if f.Pixels == nil {
		return nil
	}
	straight := int32(0)
	switch f.Format {
	case "", "rgba8":
	case "rgba8-straight":
		straight = 1
	default:
		panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder answered %s at %s in `%s`; nome takes rgba8 and rgba8-straight", dec.Name(), url.V, at.V, f.Format))
	}
	pts := port.NewCells()
	if f.Time.text == "" || vtmedia.VmParseTime([]byte(f.Time.text), pts, 0) != 1 {
		panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder answered %s at %s with the presentation time `%s`, which is not a time", dec.Name(), url.V, at.V, f.Time.text))
	}
	ptsText := port.NewBytes()
	vtmedia.VmTimeText(pts, 0, ptsText)
	key := fmt.Sprintf("%d\x00%s\x00%dx%d", src, ptsText.V, f.Width, f.Height)
	m.asked[ask] = key
	if p := m.pictures[key]; p != nil {
		p.used = m.clock
		return p.im
	}
	png, info, kind := port.NewBytes(), port.NewCells(), port.NewBytes()
	if vtmedia.VmFrameImage(f.Pixels, straight, int32(f.Width), int32(f.Height), nw, nh, png, info, kind) != 1 {
		panic(fmt.Sprintf("media-decoder-failed: the `%s` decoder answered %s at %s with %d bytes for %dx%d pixels", dec.Name(), url.V, at.V, len(f.Pixels), f.Width, f.Height))
	}
	im := &Image{Width: nw, Height: nh, Kind: string(kind.V), Info: info, Bytes: png.V}
	p := &mediaPicture{im: im, size: int64(len(png.V)), used: m.clock}
	m.pictures[key] = p
	m.bytes += p.size
	budget := int64(limits.LkBound(limits.LkMediaBytes()))
	for m.bytes > budget && len(m.pictures) > 1 {
		var oldest string
		var least int64 = -1
		for k, q := range m.pictures {
			if q != p && (least < 0 || q.used < least || (q.used == least && k < oldest)) {
				oldest, least = k, q.used
			}
		}
		if oldest == "" {
			break
		}
		m.bytes -= m.pictures[oldest].size
		delete(m.pictures, oldest)
	}
	return im
}

// Close closes the scene's media sessions (a scene made with a MediaDecoder
// holds one a source); the scene renders again after it, reopening them.
func (s *Scene) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []string
	for line, sess := range s.media.sessions {
		if err := sess.Close(); err != nil {
			errs = append(errs, err.Error())
		}
		delete(s.media.sessions, line)
	}
	s.media.ready = false
	s.media.msrc = port.NewCells()
	s.media.pictures, s.media.asked, s.media.bytes = map[string]*mediaPicture{}, map[string]string{}, 0
	if len(errs) > 0 {
		return fmt.Errorf("media-decoder-failed: closing: %s", strings.Join(errs, "; "))
	}
	return nil
}

// mediaBegin starts the media log on the base tree (VT6): what a `src`
// resolves against, and every media element of the base at time 0.
func (c *Config) mediaBegin(t *TreeBuilder, m *sceneMedia) {
	base := port.NewBytes()
	morph.VtBaseUrl(t.nodes, t.attrs, t.text, t.doc, []byte(c.BaseURL), base)
	m.base = string(base.V)
	vtmedia.VmBegin(t.nodes, t.attrs, t.text, t.doc, base.V, m.ml, m.mk, m.mn)
}
