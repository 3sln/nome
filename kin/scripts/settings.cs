// The CLR arm of the settings scenario. See `kin/scripts/settings`.
using Nome;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
static string Caught(System.Action f) {
    try {
        f();
        return "no refusal";
    } catch (System.Exception e) {
        return e.Message;
    }
}

static string Fnv(byte[] b) {
    uint h = 2166136261;
    foreach (byte c in b) { h ^= c; h = unchecked(h * 16777619); }
    return b.Length + ":" + h;
}

static int KindOf(string s) {
    switch (s) {
        case "font-sources": return Nome.Settings.SkFontSources();
        case "forms": return Nome.Settings.SkForms();
        case "output-format": return Nome.Settings.SkOutputFormat();
        case "raster-dpi": return Nome.Settings.SkRasterDpi();
        case "filter-dpi": return Nome.Settings.SkFilterDpi();
        case "eager-window-pages": return Nome.Settings.SkEagerWindowPages();
        case "scene": return Nome.Settings.SkScene();
        case "quality": return Nome.Settings.SkQuality();
        case "svg-text": return Nome.Settings.SkSvgText();
        case "prince-compat": return Nome.Settings.SkPrinceCompat();
        case "extensions": return Nome.Settings.SkExtensions();
        case "profile-part": return Nome.Settings.SkProfilePart();
        case "profile-level": return Nome.Settings.SkProfileLevel();
        case "profile-ua": return Nome.Settings.SkProfileUa();
        case "impose-mode": return Nome.Settings.SkMode();
        case "impose-up": return Nome.Settings.SkUp();
        case "duplex": return Nome.Settings.SkDuplex();
    }
    return -1;
}

string arg = System.Environment.GetCommandLineArgs().Length > 1
    ? System.Environment.GetCommandLineArgs()[1] : "";
if (arg == "extensions-on") {
    System.Console.WriteLine(Nome.Settings.SkExtensionsOn());
} else if (arg == "claim") {
    System.Console.WriteLine(Nome.Settings.SkClaim());
} else if (arg == "spellings") {
    // THE EMBEDDER'S SPELLINGS, as a list four languages print identically -- four
    // languages agreeing about a table none of them owns. D809.
    string[][] said = {
        new[] {"conformance", "PDF/A-1a"},
        new[] {"conformance", "PDF/A-2a"},
        new[] {"conformance", "PDF/A-3u"},
        new[] {"conformance", "none"},
        new[] {"pdf-ua", "yes"},
        new[] {"pdf-ua", "no"},
        new[] {"duplex", "simplex"},
        new[] {"duplex", "flip-short-edge"},
        new[] {"duplex", "flip-long-edge"},
        new[] {"imposition", "cut"},
        new[] {"imposition", "fold"},
        new[] {"extensions", "on"},
        new[] {"extensions", "off"},
        new[] {"n-up", "1"},
        new[] {"n-up", "4"},
        new[] {"n-up", "64"},
        new[] {"font-sources", "bundled"},
        new[] {"forms", "static"},
        new[] {"forms", "interactive"},
        new[] {"output-format", "png"},
        new[] {"output-format", "svg"},
        new[] {"raster-dpi", "192"},
        new[] {"filter-dpi", "150"},
        new[] {"svg-text", "outline"},
        new[] {"prince-compat", "on"},
        new[] {"eager-window-pages", "0"},
        new[] {"time", "2.5s"},
        new[] {"quality", "master"},
        new[] {"quality", "thumbnail"},
    };
    var parts = new System.Collections.Generic.List<string>();
    foreach (var sv in said) {
        var cfg = Nome.Engine.NewConfig();
        cfg.Setting(sv[0], sv[1]);
        var nums = new System.Collections.Generic.List<string>();
        // EVERY KIND AND NOT JUST THE ONE SET, because a spelling that wrote the
        // right number into the WRONG kind would otherwise read correctly.
        for (int k = 0; k < Nome.Settings.SkKinds(); k++) {
            nums.Add(cfg.SettingOf(k).ToString());
        }
        parts.Add(sv[1] + "=" + string.Join(",", nums));
    }
    System.Console.WriteLine(string.Join(" ", parts));
} else if (arg == "installed") {
    // AN EMBEDDER'S SPELLING, READ THE WAY KIN READS IT -- see the Rust arm's note.
    var icfg = Nome.Engine.NewConfig();
    icfg.Setting("conformance", "PDF/A-3u");
    icfg.Setting("pdf-ua", "yes");
    // D1499: through an engine call -- see the Rust arm.
    string ipdf = System.Text.Encoding.Latin1.GetString(new Nome.Engine(icfg).Render("<!doctype html><html lang=en><head><title>Claim</title></head><body><p>x</p></body></html>", new Nome.Medium(51200, 64000, 64000, 0, 0)));
    System.Console.WriteLine(ipdf.Contains("pdfaid:part>3<") && ipdf.Contains("pdfaid:conformance>U<") && ipdf.Contains("pdfuaid:part>1<") ? "claim:3U+UA1" : "claim:missing");
} else if (arg == "job-pdf") {
    // D1300: see the Go arm.
    string src = "<!doctype html><html lang=en><head><title>Job</title><meta name=\"dcterms.modified\" content=\"2025-01-31T09:30:00Z\"><style>@page{size:300px 200px;margin:20px}body{font:12px sans-serif}</style></head><body><p>Invoice total 100 EUR</p></body></html>";
    var u = System.Text.Encoding.UTF8;
    var enc = Nome.Engine.NewConfig().Setting("encryption", "aes-256").Setting("user-password", "u")
        .Setting("owner-password", "o").Setting("permissions", "print,copy").Setting("object-streams", "on")
        .Attach("data.csv", u.GetBytes("a,b\n1,2\n"), "text/csv", "Data", "Export", "");
    var fx = Nome.Engine.NewConfig().Setting("conformance", "PDF/A-3b").Setting("factur-x", "EN 16931")
        .Attach("factur-x.xml", u.GetBytes("<x/>"), "text/xml", "Alternative", "Invoice", "2025-01-31T09:30:00Z");
    string fixedSeed = System.Environment.GetEnvironmentVariable("NOME_FIXED_ENTROPY");
    if (fixedSeed != null) {
        long seed = long.Parse(fixedSeed, System.Globalization.CultureInfo.InvariantCulture);
        enc.FixedEntropy(seed); fx.FixedEntropy(seed);
    }
    System.Console.WriteLine(Fnv(new Nome.Engine(enc).Render(src, new Nome.Medium(51200, 64000, 64000, 0, 0))) + " "
        + Fnv(new Nome.Engine(fx).Render(src, new Nome.Medium(51200, 64000, 64000, 0, 0))));
} else if (arg == "two-engines") {
    // D1415: see the Go arm.
    string src = "<!doctype html><html><head><style>@page{size:300px 200px;margin:20px}</style></head><body><p>Secret</p></body></html>";
    var m = new Nome.Medium(51200, 64000, 64000, 0, 0);
    System.Func<Nome.Engine.Config> enc = () => Nome.Engine.NewConfig().Setting("encryption", "aes-256").Setting("user-password", "u");
    var a = new Nome.Engine(enc().FixedEntropy(1));
    var b = new Nome.Engine(enc().FixedEntropy(2));
    byte[] a1 = a.Render(src, m), b1 = b.Render(src, m), a2 = a.Render(src, m);
    byte[] r1 = new Nome.Engine(enc()).Render(src, m), r2 = new Nome.Engine(enc()).Render(src, m);
    System.Console.WriteLine(Fnv(a1) + " " + Fnv(b1) + " " + (System.Linq.Enumerable.SequenceEqual(a1, a2) ? "true" : "false") + " "
        + (!System.Linq.Enumerable.SequenceEqual(a1, b1) ? "true" : "false") + " "
        + (!System.Linq.Enumerable.SequenceEqual(r1, r2) ? "true" : "false"));
} else if (arg == "bad-attach") {
    System.Console.WriteLine(Caught(() => Nome.Engine.NewConfig().Attach("a.txt", new byte[0], "", "Other", "", "")));
} else if (arg.StartsWith("bad-spelling-")) {
    string rest = arg.Substring("bad-spelling-".Length);
    int eq = rest.IndexOf('=');
    string nm = rest.Substring(0, eq);
    string vl = rest.Substring(eq + 1);
    System.Console.WriteLine(Caught(() => {
        var cfg = Nome.Engine.NewConfig();
        cfg.Setting(nm, vl);
    }));
} else if (arg == "ranges") {
    var b = new System.Text.StringBuilder();
    for (int k = 0; k < Nome.Settings.SkKinds(); k++) {
        if (k > 0) b.Append(" ");
        b.Append(Nome.Settings.SkLeast(k)).Append("..")
         .Append(Nome.Settings.SkMost(k));
    }
    System.Console.WriteLine(b.ToString());
} else if (arg.StartsWith("bad-")) {
    int k = KindOf(arg.Substring(4));
    System.Console.WriteLine(Caught(() => Nome.Settings.SkOf(k)));
} else {
    System.Console.WriteLine(Nome.Settings.SkOf(KindOf(arg)));
}
