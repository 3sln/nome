package port

import (
	"fmt"
	"strconv"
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

func TextCells(s string) *Cells {
	c := NewCells()
	for _, r := range s {
		CellsPush(c, int32(r))
	}
	return c
}

var _ = fmt.Sprintf
