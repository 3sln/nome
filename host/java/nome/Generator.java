package com._3sln.nome;

/// One generator element's row source (BG3a, D1698; SPEC 2.0.5): a
/// data-driven expander's rows, pulled a chunk at a time and written into the
/// host's shadow root between its {@link Frame}'s head and tail.
///
/// AN ITERATOR THAT IS {@code AutoCloseable}: {@link #next} answers the next
/// chunk -- one or more complete rows, markup -- or {@code null} once the
/// rows have ended; {@link #close} is called exactly once for every generator a
/// {@link GeneratorSource} answered, after the last chunk, after an exception
/// and after a refusal (a limit breach) alike. An exception from either (or
/// from the source) fails the render with the {@link NomeException}
/// {@code generator-failed}, naming the tag and the chunk, the exception its
/// cause.
public interface Generator extends AutoCloseable {
    /// The next chunk, or null at the end. {@code want} is a hint: about one
    /// and a half pages of rows; answer fewer or more as the source likes.
    String next(int want) throws Exception;

    /// Gives back what the source holds (a cursor, a connection). The default
    /// holds nothing.
    @Override
    default void close() throws Exception { }
}
