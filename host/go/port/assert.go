package port

import (
	"fmt"
	"strconv"
	"strings"
)

// The assertions `nome.test` calls, and the reason they are HERE rather than
// in each framework's own vocabulary arm.
//
// `assert_eq!` in Rust, `t.Errorf` in Go and `Assert.Equal` in C# take their
// arguments in three orders and report in three shapes, so a law that read
// differently per target would be a law written three times. One function per
// target, and the kin source says the same thing everywhere.
//
// THEY CARRY NO HOST-LINKAGE ANNOTATION, deliberately. `bb hosts` compares the
// four trees' annotations against each other and reports a form three of them
// declare and the fourth does not -- which is exactly right for a PORT and
// exactly wrong for these: Java has no test arm at all (no JDK on this
// machine, see `nome.test`), so annotating them would make that deliberate
// absence look like drift. The templates live in the vocabulary instead.
//
// GO TAKES AN INTERFACE AND NOT `*testing.T`, so that `nome/port` does not
// import `testing`. Every binary in this project imports the port; one that
// dragged the testing package in with it would carry that package's flag
// registration and its init into a print engine. `*testing.T` satisfies this
// without being named.

// T is what a Go test failure is reported to. `*testing.T` implements it.
type T interface {
	Errorf(format string, args ...interface{})
}

// AssertEq fails the test unless `got` equals `want`, naming the law.
//
// IT REPORTS AND DOES NOT STOP, which is `Errorf` rather than `Fatalf` and is
// the same choice every gate in this project already makes: a run that halts
// on the first failure answers one question per run, and the thing a person
// wants from a law suite is the whole list.
func AssertEq(t T, got, want int32, name string) int32 {
	if got != want {
		t.Errorf("%s\n      want %d\n      got  %d", name, want, got)
	}
	return 0
}

// AssertTrue fails the test unless `v` is 1. kin has no `Bool` in its
// arithmetic -- every predicate in this engine answers 0 or 1 -- so this asks
// about the integer rather than inventing a conversion at the boundary.
func AssertTrue(t T, v int32, name string) int32 {
	if v != 1 {
		t.Errorf("%s\n      want 1 (true)\n      got  %d", name, v)
	}
	return 0
}

// atSuffix names which row of a sweep an assertion was about: `" [3]"`,
// `" [3 7]"`, `" [3 7 0]"`, or nothing at all.
//
// THE NUMBERS ARE INDICES AND -1 MEANS UNUSED, which is why they are indices:
// `strut`'s margin sweep contains -1 as a VALUE, so -1 could not have been
// both a case and a sentinel. An index cannot be negative and the sentinel is
// free.
func atSuffix(i, j, k int32) string {
	if i < 0 {
		return ""
	}
	s := " [" + strconv.Itoa(int(i))
	if j >= 0 {
		s += " " + strconv.Itoa(int(j))
		if k >= 0 {
			s += " " + strconv.Itoa(int(k))
		}
	}
	return s + "]"
}

// AssertEqAt is AssertEq for a law over a sweep: the same assertion, plus
// which row of it this was.
func AssertEqAt(t T, got, want int32, name string, i, j, k int32) int32 {
	if got != want {
		t.Errorf("%s%s\n      want %d\n      got  %d",
			name, atSuffix(i, j, k), want, got)
	}
	return 0
}

// AssertThatAt is AssertThat for a law over a sweep. It exists because
// `kin.lang`'s `if` is a STATEMENT, so a law inside a loop cannot turn a
// comparison into the 0 or 1 `AssertEqAt` wants.
func AssertThatAt(t T, v bool, name string, i, j, k int32) int32 {
	if !v {
		t.Errorf("%s%s\n      does not hold", name, atSuffix(i, j, k))
	}
	return 0
}

// AssertThat fails the test unless `v` holds. This is the `Bool` half:
// `kin.lang`'s comparisons produce one, and a kin predicate produces 0 or 1,
// and the two are different types in all three languages -- so the vocabulary
// has an assertion for each rather than a cast every law would have to write.
func AssertThat(t T, v bool, name string) int32 {
	if !v {
		t.Errorf("%s\n      does not hold", name)
	}
	return 0
}

// TextCells is a string as an arena of CODE POINTS, which is what every arena
// in this engine holds: `word-is`, `gr-break-between` and the rest compare
// cells against code points, and bytes agree with them only for ASCII. A law
// that fed UTF-8 bytes to `wm-mode-of` would pass on every keyword CSS has and
// be wrong the day one of them is not ASCII.
//
// IT IS BESIDE THE ASSERTIONS AND NOT IN `port.go`, for the same reason they
// are: nothing in the engine needs it. A `Cells` reaching a kin function comes
// from the document, and a string literal is a thing only a test has.
// NewSink and SinkCells are a SINK A LAW CAN WRITE TO and the way to read
// back what it wrote. `nome.bundle` writes through a `Sink` -- SPEC §5 says
// kin may not allocate, so everything the engine writes goes somewhere the
// host supplied -- and a law about the bundle FORMAT has no host to be given
// one by, exactly as a law about an arena has none to be given a `Cells` by.
//
// THE SPLIT WAS THE HARNESS'S AND IS NOW THE PORT'S, which is the part worth
// having. `kin/scripts/bundle.go` wrote this loop once, in Go; three hosts
// writing it means a law that round-trips a bundle is asking all three
// whether they agree about what an integer looks like written down. That is
// a question about the FORMAT and not about the arm count.
func NewSink() *strings.Builder {
	return &strings.Builder{}
}

// SinkCells is a sink's text as the arena `bn-ok` and `bn-load` read. A field
// that is not an integer is a bundle that is not a bundle, and answering an
// EMPTY arena is what makes that a failed law rather than a crashed one.
func SinkCells(s *strings.Builder) *Cells {
	c := NewCells()
	for _, f := range strings.Fields(s.String()) {
		v, err := strconv.Atoi(f)
		if err != nil {
			return NewCells()
		}
		CellsPush(c, int32(v))
	}
	return c
}

// TextBlob is a string as a `Blob` -- UTF-8 BYTES, which is the other thing a
// law may need and the opposite of `TextCells`. The two exist side by side
// because the engine holds both: an arena of code points is what the text
// layer compares against, and a `Blob` is what anything reading a STYLESHEET
// takes, because a sheet arrives as bytes and its tokens are offsets into
// them. `parse-selector` is the caller this was added for.
//
// WHICH ONE A LAW WANTS IS DECIDED BY THE FUNCTION IT IS TESTING, and getting
// it wrong is not a compile error in Go -- so the two names say which is
// which rather than one name guessing.
func TextBlob(s string) []byte {
	return []byte(s)
}

// AssertThrows runs `f` and fails the test unless it PANICS, which is how a
// limit breach reaches a caller in all three hosts (`limit-breach` does not
// return, so a caller cannot forget to check the answer -- P1.2's argument).
//
// THE THUNK IS THE VOCABULARY'S AND NOT THE LAW'S. kin has no lambda, so a
// law cannot pass a function; what it writes is the CALL, and `nome.test`'s
// template wraps it. That is the same arrangement `text-blob` uses for a
// literal -- the kin side spells the thing it means and the template spells
// the language's way of holding it.
//
// IT REPORTS AND DOES NOT STOP, like every other assertion here.
func AssertThrows(t T, name string, f func()) {
	defer func() {
		if recover() == nil {
			t.Errorf("%s\n      expected a breach and none came", name)
		}
	}()
	f()
}

// AssertNoThrow is the other half, and it is not the absence of a test: a
// limit that fires when it should not is as wrong as one that does not fire,
// and `settle`'s cap has three cases that must NOT breach for three different
// reasons.
func AssertNoThrow(t T, name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s\n      unexpected breach: %v", name, r)
		}
	}()
	f()
}

// CellsBlob is a `Cells` of BYTE VALUES as a `Blob`, which is the seam a law
// needs and the engine does not: a module that holds a name blob reads it a
// byte at a time, and asking it to FIND that name wants the bytes back as the
// type its own lookup takes. See `nome.test`.
func CellsBlob(c *Cells) []byte {
	b := make([]byte, len(c.V))
	for i, v := range c.V {
		b[i] = byte(v)
	}
	return b
}

func TextCells(s string) *Cells {
	c := NewCells()
	for _, r := range s {
		CellsPush(c, int32(r))
	}
	return c
}

var _ = fmt.Sprintf
