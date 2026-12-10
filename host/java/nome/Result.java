package com._3sln.nome;

/// What `ctx.expand`'s continuation is handed -- SPEC §2.0.2's
/// `{ outcome, state, live }`.
///
/// A RESULT AND NOT A VALUE, because the interesting answer is often that the
/// CALLER is gone: `live` false means stop, and anything computed after it is
/// discarded. That is a rule rather than a courtesy.
public final class Result {
    public final com._3sln.nome.Outcome outcome;
    /// The callee's recorded state.
    ///
    /// ABSENT IS NOT EMPTY, which the annotation is careful about and so is
    /// this: an expander that recorded nothing and one that recorded the empty
    /// string are different facts, so `hasState` is the first and the string
    /// alone cannot say.
    public final String state;
    public final boolean hasState;
    /// Whether the CALLER is still in the tree.
    public final boolean live;

    Result(com._3sln.nome.Outcome outcome, String state, boolean hasState,
           boolean live) {
        this.outcome = outcome;
        this.state = state;
        this.hasState = hasState;
        this.live = live;
    }
}
