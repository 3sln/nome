// The EW5 oracle's C# arm (BG2b-4b, D1970): `bb eagerwin --loop` runs
// kin/scripts/ewslice.go's loopMain first, which writes every input, whether
// the census admitted it, the windows the Go loop wrote at one and two pages,
// the decline each loop and the production render reported (D1962) and the
// whole render's PDF; this checks the same on the C# host, as
// kin/scripts/ewloop.rs does on Rust's and ewloop.java on Java's. Built into
// the host's own assembly, so it reaches the internal `EwLoopRender` and
// `EwTakeDecline`.
using System;
using System.IO;

static class EwLoop {
    const string Base = "https://example.org/d/";
    static readonly Nome.Medium Medium = new Nome.Medium(40800, 52800, 52800, Nome.Wm.WmHorizontalTb(), Nome.Wm.WmLtr());

    static Nome.Engine Engine(string root, string pages) {
        var cfg = Nome.Engine.NewConfig();
        cfg.BaseURL = Base;
        cfg.Resolver("https", u => {
            if (!u.StartsWith(Base)) return Nome.Resources.Outcome.Absent();
            string rel = u.Substring(Base.Length);
            if (rel == "" || rel.Contains("..")) return Nome.Resources.Outcome.Absent();
            string path = Path.Combine(root, rel.Replace('/', Path.DirectorySeparatorChar));
            if (!File.Exists(path)) return Nome.Resources.Outcome.Absent();
            return Nome.Resources.Outcome.Found(File.ReadAllBytes(path));
        });
        if (pages != null) cfg.Setting("eager-window-pages", pages);
        return new Nome.Engine(cfg);
    }

    static string Take() {
        var (r, d) = Nome.Engine.EwTakeDecline();
        return r + ":" + d;
    }

    static string Group(string name) {
        if (name.StartsWith("ledger/")) return "ledger";
        if (name.StartsWith("book/") || name.StartsWith("realistic/")) return "book";
        if (name.StartsWith("small/")) return "small";
        if (name.StartsWith("block/")) return "block";
        return "tracked";
    }

    sealed class Out {
        internal int[] Windows = new int[2];
        internal bool[] Equal = new bool[2];
        internal bool RoutedEqual;
        internal string Err = "";
        internal string[] Declines = {"0:0", "0:0", "0:0"};
        internal byte[] Whole;
    }

    static bool Same(byte[] a, byte[] b) => a != null && b != null && a.AsSpan().SequenceEqual(b);

    static Out One(string path, string root, bool admitted) {
        var o = new Out();
        try {
            string src = System.Text.Encoding.UTF8.GetString(File.ReadAllBytes(path));
            o.Whole = Engine(root, "1000000").Render(src, Medium);
            if (admitted) {
                var e = Engine(root, null);
                for (int i = 0; i < 2; i++) {
                    Take();
                    (byte[] pdf, int windows)? got;
                    try {
                        got = e.EwLoopRender(src, Medium, i + 1);
                    } catch (Exception x) {
                        o.Err = "loop " + (i + 1) + ": " + x.Message;
                        return o;
                    }
                    o.Declines[i] = Take();
                    if (got == null) { o.Windows[i] = 0; o.Equal[i] = true; }
                    else { o.Windows[i] = got.Value.windows; o.Equal[i] = Same(got.Value.pdf, o.Whole); }
                }
            }
            Take();
            byte[] routed = Engine(root, "0").Render(src, Medium);
            o.Declines[2] = Take();
            o.RoutedEqual = Same(routed, o.Whole);
        } catch (Exception x) {
            o.Err = x.GetType().Name + ": " + x.Message;
        }
        return o;
    }

    static int Main(string[] args) {
        var lines = File.ReadAllLines(args[0], System.Text.Encoding.UTF8);
        int bad = 0;
        string[] groups = {"tracked", "small", "ledger", "book", "block"};
        var tally = new int[groups.Length, 7];
        foreach (var line in lines) {
            var f = line.Split('\t');
            if (f.Length != 10) continue;
            string name = f[0];
            bool admitted = f[3] == "1";
            int[] goWindows = {int.Parse(f[4]), int.Parse(f[5])};
            var o = One(f[1], f[2], admitted);
            Console.WriteLine($"loop-csharp\t{name}\tadmitted={admitted}\twindows1={o.Windows[0]}\twindows2={o.Windows[1]}\tequal={o.Equal[0]},{o.Equal[1]}\trouted={o.RoutedEqual}\t{o.Err}");
            int g = Array.IndexOf(groups, Group(name));
            tally[g, 0]++;
            if (o.Err != "") {
                Console.WriteLine($"FAIL csharp {name}: {o.Err}");
                bad++;
                continue;
            }
            if (admitted) tally[g, 1]++;
            for (int i = 0; i < 2; i++) {
                if (o.Windows[i] != goWindows[i]) {
                    Console.WriteLine($"FAIL csharp {name}: the {i + 1}-page loop wrote {o.Windows[i]} windows, Go's {goWindows[i]}");
                    bad++;
                }
                if (o.Windows[i] > 0) {
                    tally[g, 2 + i]++;
                    if (o.Equal[i]) tally[g, 4 + i]++;
                    else { Console.WriteLine($"FAIL csharp {name}: the {i + 1}-page windows' PDF is not Render's"); bad++; }
                }
            }
            string[] what = {"1-page loop", "2-page loop", "routed render"};
            for (int i = 0; i < 3; i++) {
                if (o.Declines[i] != f[6 + i]) {
                    Console.WriteLine($"FAIL csharp {name}: the {what[i]} declined {o.Declines[i]}, Go's {f[6 + i]}");
                    bad++;
                }
            }
            byte[] go = File.Exists(f[9]) ? File.ReadAllBytes(f[9]) : null;
            if (!Same(go, o.Whole)) {
                Console.WriteLine($"FAIL csharp {name}: the whole render is not Go's");
                bad++;
            }
            if (o.RoutedEqual) tally[g, 6]++;
            else { Console.WriteLine($"FAIL csharp {name}: Render at eager-window-pages 0 is not the whole render"); bad++; }
        }
        Console.WriteLine();
        Console.WriteLine("summary (C#): inputs, admitted, windowed (1-page / 2-page windows), PDFs equal; production route (threshold 0) equal to whole");
        for (int g = 0; g < groups.Length; g++)
            Console.WriteLine($"  {groups[g],-8} inputs {tally[g, 0]}, admitted {tally[g, 1]}, windowed {tally[g, 2]} / {tally[g, 3]}, equal {tally[g, 4]} / {tally[g, 5]}, routed equal {tally[g, 6]}");
        return bad > 0 ? 1 : 0;
    }
}
