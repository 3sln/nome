// What an expander gives back -- SPEC §2.0's three parts. Any may be empty.
//
// A CLASS AND NOT THREE RETURNS: the three parts travel together for the same
// reason Go's struct does, and `Declined` is the fourth thing an expander may
// say.

namespace nome;

public sealed class Answer {
    // The shadow root's HTML, or "" to decline one. A declined shadow root is not
    // a failure -- the element's light children render.
    public string Shadow = "";
    // What replaces the element's light children, or "" to leave them.
    public string Children = "";
    // The opaque payload written into the element's `nome:expanded` annotation,
    // or "" for none.
    public string State = "";
    // Whether this expander did nothing at all. It is STILL AN EXPANSION and the
    // element is still annotated, because SPEC §2.0.2 says a declined shadow root
    // counts as expanded -- otherwise the fixpoint would offer it again for ever.
    public bool Declined;

    public Answer() { }

    // An answer that declines, which is what an element with no expander gets.
    public static Answer Declined_() {
        var a = new Answer();
        a.Declined = true;
        return a;
    }

    public Answer WithShadow(string html) {
        Shadow = html;
        return this;
    }

    public Answer WithChildren(string html) {
        Children = html;
        return this;
    }

    public Answer WithState(string payload) {
        State = payload;
        return this;
    }
}
