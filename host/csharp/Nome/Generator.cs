// BULK GENERATORS (BG3a, D1698; SPEC 2.0.5): a data-driven expander's rows,
// pulled a chunk at a time and written into the host's shadow root between its
// frame's head and tail. See the Go host's generator.go for the shape; the hint,
// the charges and the sentence are kin's (`nome.bulkgen`).

namespace Nome;

/// <summary>One generator element's row source. <see cref="Next"/> answers the
/// next chunk -- one or more complete rows, markup -- or null once the rows have
/// ended; <c>want</c> is a hint, about one and a half pages of rows.
/// <c>Dispose</c> is the close: called exactly once for every generator a
/// <see cref="GeneratorSource"/> answered, after the last chunk, after an
/// exception and after a refusal (a limit breach) alike. An exception from
/// either (or from the source) fails the render with the
/// <see cref="NomeException"/> <c>generator-failed</c>, naming the tag and the
/// chunk, the exception its <c>InnerException</c>.</summary>
public interface IGenerator : System.IDisposable {
    string Next(int want);
}

/// <summary>A generator registration's open function: called with the element's
/// context when the element is expanded, it answers the element's
/// <see cref="Frame"/>. An exception is <c>generator-failed</c> at
/// "opening".</summary>
public delegate Nome.Frame GeneratorSource(Nome.Context ctx);

/// <summary>What a <see cref="GeneratorSource"/> answers: the markup before the
/// rows (<c>Head</c>, e.g. <c>&lt;style&gt;…&lt;/style&gt;&lt;table&gt;&lt;tbody&gt;</c>)
/// and after them (<c>Tail</c>), the state recorded in the element's
/// <c>nome:expanded</c> annotation (as an <see cref="Answer"/>'s), and the
/// rows.</summary>
public sealed class Frame {
    public string Head { get; }
    public string Tail { get; }
    public string State { get; }
    public Nome.IGenerator Rows { get; }

    public Frame(string head, string tail, Nome.IGenerator rows, string state = "") {
        Head = head ?? "";
        Tail = tail ?? "";
        State = state ?? "";
        Rows = rows;
    }
}

/// <summary>A generator registration's options. <c>Token</c> is the version
/// token, as an expander's (null: none). <c>Replayable</c> says the generator
/// answers the same chunks every time it is opened for the same element. By
/// default nome MEMOISES: each chunk is read once a render, and a second pass
/// within the render (the render a <see cref="Packs"/> answer runs again, and
/// the windows BG2b-4 will lay out lazily) replays the memo. A replayable
/// generator is opened again for each pass and nothing is kept.</summary>
public sealed class GenOptions {
    public string Token { get; init; }
    public bool Replayable { get; init; }
}
