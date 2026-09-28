// What `ctx.expand` found -- SPEC §2.0.2's four answers.
//
// FOUR AND NOT TWO, because `no-expander` and `not-custom` are different facts: a
// custom element NAME this engine does not know is the first, and a name that is
// not a custom element at all -- HTML's `PCENChar` -- is the second. An embedder
// debugging a component that did not expand needs to know which.

// AND THE KEBAB SPELLING LIVES ON `Result.OutcomeName()` AND NOT HERE, which is a
// host difference worth stating rather than hiding: the Java half gives its enum a
// `toString` that answers `not-custom`, and a C# enum cannot carry one. So the
// spelling three arms compare is a method on the result, and an embedder reading
// `Outcome.NOT_CUSTOM` in C# sees C#'s own name for it.

namespace nome;

public enum Outcome {
    NOT_CUSTOM,
    NO_EXPANDER,
    ALREADY_EXPANDED,
    EXPANDED,
}
