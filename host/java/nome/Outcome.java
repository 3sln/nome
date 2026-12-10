package com._3sln.nome;

/// What `ctx.expand` found -- SPEC §2.0.2's four.
///
/// A CYCLE IS NOT ONE OF THEM. SPEC §2.0.2 lists four and stops there, and the
/// section above it says why: a cycle "is refused with an error naming every
/// element on the path", not broken and not quietly answered. A fifth value
/// would have made it something an expander could ignore, and answering
/// `already-expanded` would be exactly the "absent" SPEC rules out -- either
/// makes the output depend on which element the traversal reached first.
public enum Outcome {
    /// It was waiting, and it has now run.
    EXPANDED("expanded"),
    /// It had run before this call, in this run or a previous one whose
    /// annotation is still trusted.
    ALREADY_EXPANDED("already-expanded"),
    /// A custom element name with nothing registered for it.
    NO_EXPANDER("no-expander"),
    /// Not a custom element name at all (HTML's `PCENChar`).
    NOT_CUSTOM("not-custom");

    private final String spelling;

    Outcome(String spelling) {
        this.spelling = spelling;
    }

    /// SPEC's own spelling, which is what a gate compares across arms.
    @Override
    public String toString() {
        return spelling;
    }
}
