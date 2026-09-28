// What `ctx.expand` answers: what happened, what the element recorded, and
// whether the CALLER survived it.
//
// THE LIVENESS IS THE CALLER'S AND NOT THE TARGET'S, which is the whole reason
// this is a record rather than an enum: forcing an expansion may replace a subtree
// the requester was inside, and SPEC §2.0.2 says anything computed after that is
// discarded.

namespace nome;

public sealed class Result {
    public readonly nome.Outcome Outcome;
    // What the expanded element recorded, and whether it recorded anything --
    // ABSENT IS NOT EMPTY, because a payload of length zero is what an expander
    // that recorded the empty string wrote.
    public readonly string State;
    public readonly bool HasState;
    // Whether the element that ASKED is still in the tree.
    public readonly bool Live;

    internal Result(nome.Outcome outcome, string state, bool hasState,
                    bool live) {
        Outcome = outcome;
        State = state;
        HasState = hasState;
        Live = live;
    }

    // The kebab spelling the other arms print, so three arms compare one word.
    public string OutcomeName() {
        switch (Outcome) {
            case nome.Outcome.NOT_CUSTOM: return "not-custom";
            case nome.Outcome.NO_EXPANDER: return "no-expander";
            case nome.Outcome.ALREADY_EXPANDED: return "already-expanded";
            default: return "expanded";
        }
    }
}
