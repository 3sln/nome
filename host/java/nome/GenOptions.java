package com._3sln.nome;

/// A generator registration's options (BG3a, D1698).
///
/// {@code token} is the registration's version token, as an expander's (SPEC
/// 2.0.1); null is none. {@code replayable} says the generator answers the
/// same chunks every time it is opened for the same element. By default nome
/// MEMOISES: each chunk is read once a render, and a second pass within the
/// render (the render a {@link Packs} answer runs again, and the windows
/// BG2b-4 will lay out lazily) replays the memo. A replayable generator is
/// opened again for each pass and nothing is kept.
public final class GenOptions {
    String token;
    boolean replayable;

    private GenOptions() { }

    public static GenOptions of() { return new GenOptions(); }

    public GenOptions token(String token) { this.token = token; return this; }

    public GenOptions replayable(boolean on) { this.replayable = on; return this; }
}
