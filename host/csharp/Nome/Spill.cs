namespace Nome;

/// Where an emission parks its deflated page streams until the file reaches
/// them (BG1a, D1623): appended to with `Write`, read back with `ReadAt` at the
/// offsets earlier writes started at. One spill serves one emission and is
/// disposed when it ends. The default is memory (`Spill.Memory()`); the
/// library never opens a file itself, so a spill on disk is one the embedder
/// supplies (`Engine.Config.Spill`).
public interface ISpill : System.IDisposable {
    /// Appends `bytes`.
    void Write(System.ReadOnlySpan<byte> bytes);

    /// Reads exactly `into.Length` bytes at offset `at`.
    void ReadAt(long at, System.Span<byte> into);
}

/// The spills nome makes itself.
public static class Spill {
    /// The default spill: one growing byte array.
    public static ISpill Memory() => new MemorySpill();

    private sealed class MemorySpill : ISpill {
        private byte[] bytes = System.Array.Empty<byte>();
        private int size;

        public void Write(System.ReadOnlySpan<byte> b) {
            if (size + b.Length > bytes.Length) {
                System.Array.Resize(ref bytes, System.Math.Max(size + b.Length, bytes.Length * 2));
            }
            b.CopyTo(new System.Span<byte>(bytes, size, b.Length));
            size += b.Length;
        }

        public void ReadAt(long at, System.Span<byte> into) {
            if (at < 0 || at + into.Length > size) throw new System.IO.EndOfStreamException("spill read past its end");
            new System.ReadOnlySpan<byte>(bytes, (int) at, into.Length).CopyTo(into);
        }

        public void Dispose() { }
    }
}

/// An embedder's `ISpill` as the port's spill store (BG1a, D1623).
internal sealed class SpillAdapter : Nome.Port.ISpillStore, System.IDisposable {
    private readonly ISpill s;
    internal SpillAdapter(ISpill s) { this.s = s; }
    public void Write(System.ReadOnlySpan<byte> bytes) => s.Write(bytes);
    public void ReadAt(long at, System.Span<byte> into) => s.ReadAt(at, into);
    /// The embedder's spill disposed: a render's held pages' spill (D1915), which the store disposes.
    public void Dispose() => s.Dispose();
}
