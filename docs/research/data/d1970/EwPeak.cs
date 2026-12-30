// D1970's measurement probe, C#: as EwPeak.java. Prints the digest, the
// windows and the largest heap a GC left (GCMemoryInfo.HeapSizeBytes, sampled
// every 20 ms: the live peak); CPU is the caller's (/usr/bin/time).
using System;
using System.IO;
using System.Security.Cryptography;

sealed class HashStream : Stream {
    internal readonly IncrementalHash H = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
    internal long N;
    public override void Write(byte[] b, int off, int len) { H.AppendData(b, off, len); N += len; }
    public override void Write(ReadOnlySpan<byte> b) { H.AppendData(b); N += b.Length; }
    public override void WriteByte(byte b) { H.AppendData(new[] {b}); N++; }
    public override bool CanRead => false; public override bool CanSeek => false; public override bool CanWrite => true;
    public override long Length => N; public override long Position { get => N; set => throw new NotSupportedException(); }
    public override void Flush() {}
    public override int Read(byte[] b, int o, int c) => throw new NotSupportedException();
    public override long Seek(long o, SeekOrigin s) => throw new NotSupportedException();
    public override void SetLength(long v) => throw new NotSupportedException();
}

static class EwPeak {
    static int Main(string[] args) {
        string mode = args[0];
        string src = System.Text.Encoding.UTF8.GetString(File.ReadAllBytes(args[1]));
        var cfg = Nome.Engine.NewConfig();
        cfg.BaseURL = "https://example.org/d/";
        if (mode == "whole") cfg.Setting("eager-window-pages", "1000000");
        var e = new Nome.Engine(cfg);
        var m = new Nome.Medium(40800, 52800, 52800, Nome.Wm.WmHorizontalTb(), Nome.Wm.WmLtr());
        long peak = 0; bool done = false;
        var sampler = new System.Threading.Thread(() => {
            while (!System.Threading.Volatile.Read(ref done)) {
                long h = GC.GetGCMemoryInfo(GCKind.Any).HeapSizeBytes;
                if (h > peak) peak = h;
                System.Threading.Thread.Sleep(20);
            }
        }) { IsBackground = true };
        sampler.Start();
        var hs = new HashStream();
        int windows = -1;
        if (mode == "loop") windows = e.EwLoopRenderTo(hs, src, m, 0);
        else e.RenderTo(src, m, hs);
        System.Threading.Volatile.Write(ref done, true);
        sampler.Join();
        long h2 = GC.GetGCMemoryInfo(GCKind.Any).HeapSizeBytes; if (h2 > peak) peak = h2;
        Console.WriteLine($"{mode} bytes={hs.N} windows={windows} sha256={Convert.ToHexString(hs.H.GetHashAndReset()).ToLowerInvariant()} live_peak_mib={peak / 1048576.0:F1}");
        return 0;
    }
}
