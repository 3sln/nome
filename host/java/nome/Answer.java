package com._3sln.nome;

/// What an expander gives back -- SPEC §2.0's three parts. Any may be empty.
///
/// A CLASS AND NOT THREE RETURNS, because Java has one return: the three parts
/// travel together for the same reason Go's struct does, and `declined` is the
/// fourth thing an expander may say.
public final class Answer {
    /// The shadow root's HTML, or "" to decline one. A declined shadow root is
    /// not a failure -- the element's light children render.
    public String shadow = "";
    /// What replaces the element's light children, or "" to leave them.
    public String children = "";
    /// The opaque payload written into the element's `nome:expanded`
    /// annotation, or "" for none.
    public String state = "";
    /// Whether this expander did nothing at all. It is STILL AN EXPANSION and
    /// the element is still annotated, because SPEC §2.0.2 says a declined
    /// shadow root counts as expanded -- otherwise the fixpoint would offer it
    /// again for ever.
    public boolean declined;

    public Answer() { }

    /// An answer that declines, which is what an element with no expander gets.
    public static Answer declined() {
        Answer a = new Answer();
        a.declined = true;
        return a;
    }

    public Answer withShadow(String html) {
        this.shadow = html;
        return this;
    }

    public Answer withChildren(String html) {
        this.children = html;
        return this;
    }

    public Answer withState(String payload) {
        this.state = payload;
        return this;
    }
}
