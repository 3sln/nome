// The CLR arm of `bb repeat` and `bb fuzz`. See `kin/scripts/repeat` and `repeat.go`.
//
// AND ITS OUTPUT IS BYTE-IDENTICAL TO THE GO ARM'S BY CONSTRUCTION -- `Quoted` is
// Go's `%q` and `Hash` is `h*31 + byte` from 17 wrapping, written out here rather
// than taken from a library that might spell them differently. `unchecked` because
// C# traps integer overflow by default and the hash is defined as wrapping.
using System.Collections.Generic;
using System.Linq;
using System;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
var argv = System.Environment.GetCommandLineArgs();
var cases = Arm.Read(argv[1]);
if (argv.Length > 2 && argv[2] == "dump") {
    var outp = new System.Text.StringBuilder();
    foreach (var k in cases) {
        outp.Append("case ").Append(k.Name).Append('\n').Append(Arm.Answer(k));
    }
    outp.Append("ran ").Append(cases.Count).Append('\n');
    System.Console.Write(outp.ToString());
    return;
}
var forward = new System.Collections.Generic.Dictionary<string, string>();
foreach (var k in cases) forward[k.Name] = Arm.Answer(k);
// AND A ONCE MODE for the gate's second process -- see the Go arm's note.
bool once = argv.Length > 2 && argv[2] == "once";
int bad = 0;
foreach (var k in cases) {
    if (once) break;
    if (Arm.Answer(k) != forward[k.Name]) {
        System.Console.WriteLine("  FAIL " + k.Name + " differs on a second pass");
        if (++bad > 3) break;
    }
}
for (int i = cases.Count - 1; i >= 0 && !once; i--) {
    var k = cases[i];
    if (Arm.Answer(k) != forward[k.Name]) {
        System.Console.WriteLine("  FAIL " + k.Name
            + " differs when the corpus runs backwards");
        if (++bad > 6) break;
    }
}
if (bad > 0) {
    System.Environment.Exit(1);
}
var names = new System.Collections.Generic.List<string>(forward.Keys);
names.Sort((a,b) => System.Text.Encoding.UTF8.GetBytes(a).AsSpan().SequenceCompareTo(System.Text.Encoding.UTF8.GetBytes(b)));
var all = new System.Text.StringBuilder();
foreach (string n in names) all.Append(n).Append(forward[n]);
System.Console.WriteLine("dump " + Arm.Hash(all.ToString()));
System.Console.WriteLine("ran " + cases.Count);

static class Arm {
    const string CorpusBase = "https://example.org/d/";

    public sealed class Kase {
        public string Name;
        public string Html;
        public List<int> Origins = new();
        public List<string> Csss = new();
        public Dictionary<string, byte[]> Res = new();
    }

    public static List<string> Props = new();

    public static string Quoted(string s) {
        var b = new System.Text.StringBuilder("\"");
        foreach (char c in s) {
            if (c == '"') b.Append("\\\"");
            else if (c == '\\') b.Append("\\\\");
            else if (c == '\n') b.Append("\\n");
            else if (c == '\t') b.Append("\\t");
            else if (c == '\r') b.Append("\\r");
            else if (c < 0x20 || c == 0x7f) b.Append($"\\x{(int)c:x2}");
            else b.Append(c);
        }
        return b.Append('"').ToString();
    }

    public static int Hash(string s) {
        unchecked {
            int h = 17;
            // UNSIGNED, as Go's and Rust's are -- see the Java arm's note: the hash
            // is compared ACROSS arms and a signed byte is a different number.
            foreach (byte x in System.Text.Encoding.UTF8.GetBytes(s)) {
                h = h * 31 + x;
            }
            return h;
        }
    }

    static byte[] Unhex(string h) {
        var out_ = new byte[h.Length / 2];
        for (int i = 0; i < out_.Length; i++) {
            out_[i] = System.Convert.ToByte(h.Substring(i * 2, 2), 16);
        }
        return out_;
    }

    public static List<Kase> Read(string path) {
        var outp = new List<Kase>();
        var origins = new List<int>();
        var csss = new List<string>();
        var res = new Dictionary<string, byte[]>();
        string name = "";
        string dir = System.IO.Path.GetDirectoryName(path);
        foreach (string raw in System.IO.File.ReadAllLines(path)) {
            string t = raw.Trim();
            if (t.Length == 0 || t.StartsWith("#")) continue;
            if (t.StartsWith("props ")) {
                Props = t.Substring(6).Trim()
                    .Split(' ', System.StringSplitOptions.RemoveEmptyEntries)
                    .ToList();
                continue;
            }
            if (t.StartsWith("case ")) { name = t.Substring(5).Trim(); continue; }
            if (t.StartsWith("config ")) {
                string b = t.Substring(7).Trim();
                int sp = b.IndexOf(' ');
                if (sp > 0) {
                    origins.Add(int.Parse(b.Substring(0, sp)));
                    csss.Add(b.Substring(sp + 1));
                }
                continue;
            }
            if (t.StartsWith("resource-bytes ")) {
                string b = t.Substring(15).Trim();
                int sp = b.IndexOf(' ');
                if (sp > 0) res[b.Substring(0, sp)] = Unhex(b.Substring(sp + 1));
                continue;
            }
            if (t.StartsWith("resource-file ")) {
                string b = t.Substring(14).Trim();
                int sp = b.IndexOf(' ');
                if (sp > 0) {
                    res[b.Substring(0, sp)] = System.IO.File.ReadAllBytes(
                        System.IO.Path.Combine(dir, b.Substring(sp + 1)));
                }
                continue;
            }
            if (t.StartsWith("resource ")) {
                string b = t.Substring(9).Trim();
                int sp = b.IndexOf(' ');
                if (sp > 0) {
                    res[b.Substring(0, sp)] = System.Text.Encoding.UTF8
                        .GetBytes(b.Substring(sp + 1));
                }
                continue;
            }
            // AND A CALLBACK LINE IS SKIPPED WITH ITS CASE -- see the Go arm.
            if (t.StartsWith("expander ") || t.StartsWith("provider ")) continue;
            outp.Add(new Kase { Name = name, Html = t, Origins = origins,
                                Csss = csss, Res = res });
            origins = new List<int>();
            csss = new List<string>();
            res = new Dictionary<string, byte[]>();
        }
        return outp;
    }

    public static string Answer(Kase k) {
        var cfg = nome.Engine.NewConfig();
        cfg.BaseURL = CorpusBase;
        for (int i = 0; i < k.Csss.Count; i++) {
            cfg.Sheet(k.Csss[i], k.Origins[i]);
        }
        var schemes = new List<string>();
        foreach (string u in k.Res.Keys) {
            int c = u.IndexOf(':');
            if (c > 0 && !schemes.Contains(u.Substring(0, c))) {
                schemes.Add(u.Substring(0, c));
            }
        }
        schemes.Sort((a,b) => System.Text.Encoding.UTF8.GetBytes(a).AsSpan().SequenceCompareTo(System.Text.Encoding.UTF8.GetBytes(b)));
        var table = k.Res;
        foreach (string sch in schemes) {
            cfg.Resolver(sch, u => table.TryGetValue(u, out var b)
                ? nome.Resources.Outcome.Found(b)
                : nome.Resources.Outcome.Absent());
        }
        var eng = new nome.Engine(cfg);
        var sb = new System.Text.StringBuilder();
        nome.Document doc;
        try {
            doc = eng.Expand(k.Html);
        } catch (System.Exception) {
            return "  expand refused\n";
        }
        sb.Append("  resolved ").Append(doc.Resolve(eng)).Append('\n');
        sb.Append("  quirks ").Append(doc.Quirks() ? "true" : "false").Append('\n');
        sb.Append("  doc-element ").Append(doc.DocumentElement()).Append('\n');
        sb.Append("  registry-comment ").Append(Quoted(doc.RegistryComment()))
          .Append('\n');
        sb.Append("  resource-bytes ").Append(doc.ResourceBytes()).Append('\n');
        // AND THE BUNDLE, WHICH IS BYTES -- see the Go arm.
        string bundle = doc.Marshal();
        sb.Append("  bundle ")
          .Append(System.Text.Encoding.UTF8.GetByteCount(bundle)).Append('\n');
        sb.Append("  bundle-hash ").Append(Hash(bundle)).Append('\n');
        var els = doc.Elements();
        for (int i = 0; i < els.Count; i++) {
            int el = els[i];
            sb.Append("  ").Append(i).Append(' ').Append(doc.TagName(el)).Append('\n');
            sb.Append("    text = ").Append(Quoted(doc.ChildText(el))).Append('\n');
            sb.Append("    shadow = ").Append(Quoted(doc.ShadowText(el))).Append('\n');
            foreach (string p in Props) {
                sb.Append("    ").Append(p).Append(" = ")
                  .Append(Quoted(doc.Value(el, p))).Append('\n');
            }
        }
        return sb.ToString();
    }
}
