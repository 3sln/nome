package nome

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"nome/port"
	"nome/vtenc"
)

// VT5: THE ENCODER PORT (SPEC-VT 5, design §7.2, VT-160..VT-162). A scene's
// frame sequence goes to an Encoder, which writes a file to the caller's
// writer. It has the raster port's shape (docs/raster-backend.md): a name,
// capabilities, and an Open that starts a SESSION, which takes the frames
// in order and finishes. nome ships three in kin -- `gif`, `apng` and `png`
// (a PNG datastream a frame) -- byte-identical on every host; anything else
// (ffmpeg, a platform codec) is the embedder's. A library never picks one:
// Scene.Encode needs it named.

// FrameFormat is the pixel record a sequence's frames are in (VT-55,
// `nome.vtenc`): `rgba8` (premultiplied, the raster port's pixels, and the
// default) or `rgba8-straight`.
type FrameFormat struct {
	Name                       string
	Layout, Sample             string
	Depth                      int
	Alpha, Primaries, Transfer string
	ReferenceWhite, Peak       int
}

// EncoderCapabilities is what an encoder takes: the frame format names it
// accepts, best first (nome makes the first it can), whether it keeps
// alpha (false: a frame with transparency adds a `vt-alpha-dropped` warning
// to the scene's diagnostics, once) and whether it takes audio (false: a
// scene with sound adds `vt-audio-dropped`, once, and the plan's sources
// carry no bytes).
type EncoderCapabilities struct {
	Formats []string
	Alpha   bool
	Audio   bool
}

// AudioPlan is a sequence's sound (SPEC-VT 4, design §4.5, VT-200..): nome
// mixes nothing, so this is what the encoder mixes. Segments are maximal
// stretches of one media element playing one source at one rate, volume
// and muted state, clipped to the sequence; a volume or rate change is a
// new segment. Times are exact; At, Length, From and To are sample indices
// at Rate by one absolute mapping, s(t) = floor(t*Rate + 1/2), so segments
// tile exactly. Samples is the output's length. JSON is the plan as
// `nome.vtaudio` writes it, the same bytes on every host (the CLI's
// `{audio}` file).
type AudioPlan struct {
	Rate, Channels  int
	Layout          string
	Start, Duration Time
	Samples         int64
	Sources         []AudioSource
	Segments        []AudioSegment
	JSON            string
}

// AudioSource is one source the segments play: its URL (no fragment), the
// file name the plan gives it (`source-0.wav`), and its bytes as the
// Resource port loaded them -- nil unless the encoder takes audio.
type AudioSource struct {
	URL, File string
	Blob      []byte
}

// AudioSegment is one stretch of sound: media element Element (the scene's
// media elements numbered first seen first; Tag `video` or `audio`, ID its
// id attribute) plays Sources[Source] from media time In to Out while the
// timeline runs from Start to End, at Rate (exact decimal, `1`, `0.5`) and
// Gain (the volume, `0` to `1`). A Muted segment is silent: it is in the
// plan for editors, and a mixer plays none of it. At and Length place it
// in the output, From and To its media, in samples at the plan's rate.
type AudioSegment struct {
	Element              int
	Tag, ID              string
	Source               int
	Muted                bool
	Start, End, In, Out  Time
	Rate, Gain           string
	At, Length, From, To int64
}

// StreamInfo is what an encoder is opened with: the frame size in pixels,
// the rate as an exact `N/D`, the sequence's start and length, how many
// sequence frames it has and how many Frame calls will carry them (a
// picture spans identical consecutive frames), the raster's dpi, the frame
// format and the audio plan.
type StreamInfo struct {
	Width, Height   int
	Fps             string
	Start, Duration Time
	Frames          int
	Pictures        int
	DPI             int
	Format          FrameFormat
	Audio           AudioPlan
}

// Picture is one picture of a sequence: it shows sequence frames Index to
// Index+Span-1 (identical consecutive frames share one picture, VT-128), the
// first at Time. Pixels are Width x Height in the stream's format, rows top
// to bottom. Damage, when not nil, lists the regions outside which Pixels are
// the previous picture's (empty: the same picture); nil says nothing is
// known. It is a hint (VT-105): it depends on how the sequence was split
// over threads, never what the pixels are.
type Picture struct {
	Index, Span   int
	Time          Time
	Width, Height int
	Pixels        []byte
	Damage        []RasterRect
}

// Encoder makes a file of a frame sequence. Open starts one stream, whose
// bytes go to w. An error from any call fails the encode with
// `encoder-failed`; nome never panics at its caller and never retries.
type Encoder interface {
	Name() string
	Capabilities() EncoderCapabilities
	Open(info StreamInfo, w io.Writer) (EncoderSession, error)
}

// EncoderSession is one stream: Frame is called once a picture, in order,
// and Finish once, answering the bytes written to the writer. A Frame that
// blocks holds the sequence back (backpressure); nome buffers at most one
// window of frames.
type EncoderSession interface {
	Frame(p Picture) error
	Finish() (written int64, err error)
}

// EncoderNoticer is an optional EncoderSession method: one sentence about
// the stream (its plan at the start, its totals at the end).
type EncoderNoticer interface {
	Notice(sentence string)
}

// BuiltinEncoder is one of nome's kin encoders: `gif` (per-frame median-cut
// palette, ordered dithering, changed rectangles, delays on the exact
// timeline), `apng` (lossless, changed rectangles) or `png` (one PNG
// datastream a sequence frame, the bytes RenderFrame gives).
func BuiltinEncoder(name string) (Encoder, error) {
	kind := vtenc.VeKind([]byte(name))
	if kind < 0 {
		return nil, configError(fmt.Sprintf("`%s` is not a built-in encoder nome knows. Say one of: gif, apng, png.", name))
	}
	return builtinEncoder{name: name, kind: kind}, nil
}

type builtinEncoder struct {
	name string
	kind int32
}

func (b builtinEncoder) Name() string { return b.name }
func (b builtinEncoder) Capabilities() EncoderCapabilities {
	return EncoderCapabilities{Formats: []string{"rgba8"}, Alpha: b.kind != vtenc.VeGif()}
}

func (b builtinEncoder) Open(info StreamInfo, w io.Writer) (EncoderSession, error) {
	s := &builtinSession{kind: b.kind, st: port.NewCells(), out: port.NewCells(), w: w}
	n, d := rateTerms(info.Fps)
	refusal := port.NewBytes()
	if vtenc.VeOpen(b.kind, s.st, int32(info.Width), int32(info.Height), n, d, int32(info.Pictures),
		int32(info.DPI), s.out, refusal) != 0 {
		return nil, fmt.Errorf("%s", refusal.V)
	}
	return s, s.flush()
}

type builtinSession struct {
	kind    int32
	st, out *port.Cells
	w       io.Writer
	written int64
	buf     []byte
}

func (s *builtinSession) flush() error {
	s.buf = s.buf[:0]
	for _, v := range s.out.V {
		s.buf = append(s.buf, byte(v))
	}
	n, err := s.w.Write(s.buf)
	s.written += int64(n)
	return err
}

func (s *builtinSession) Frame(f Picture) error {
	damage := damageCells(f.Damage)
	refusal := port.NewBytes()
	if vtenc.VeFrame(s.kind, s.st, int32(f.Index), int32(f.Span), f.Pixels, damage, s.out, refusal) != 0 {
		return fmt.Errorf("%s", refusal.V)
	}
	return s.flush()
}

func (s *builtinSession) Finish() (int64, error) {
	refusal := port.NewBytes()
	if vtenc.VeFinish(s.kind, s.st, s.out, refusal) != 0 {
		return s.written, fmt.Errorf("%s", refusal.V)
	}
	err := s.flush()
	return s.written, err
}

// damageCells is a frame's damage as kin reads it: [count, x0 y0 x1 y1 ...],
// count -1 for unknown.
func damageCells(d []RasterRect) *port.Cells {
	c := port.NewCells()
	if d == nil {
		c.V = append(c.V, -1)
		return c
	}
	c.V = append(c.V, int32(len(d)))
	for _, r := range d {
		c.V = append(c.V, int32(r.X0), int32(r.Y0), int32(r.X1), int32(r.Y1))
	}
	return c
}

// rateTerms is an `N/D` rate's terms.
func rateTerms(fps string) (int32, int32) {
	a, b, ok := strings.Cut(fps, "/")
	n, _ := strconv.Atoi(a)
	d := 1
	if ok {
		d, _ = strconv.Atoi(b)
	}
	return int32(n), int32(d)
}

// frameFormat is format name's record, or false when nome does not make it.
func frameFormat(name string) (FrameFormat, bool) {
	out := port.NewBytes()
	if vtenc.VeFormat([]byte(name), out) != 1 {
		return FrameFormat{}, false
	}
	w := strings.Fields(string(out.V))
	depth, _ := strconv.Atoi(w[2])
	white, _ := strconv.Atoi(w[6])
	peak, _ := strconv.Atoi(w[7])
	return FrameFormat{Name: name, Layout: w[0], Sample: w[1], Depth: depth, Alpha: w[3],
		Primaries: w[4], Transfer: w[5], ReferenceWhite: white, Peak: peak}, true
}
