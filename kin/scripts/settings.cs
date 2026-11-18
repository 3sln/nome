// The CLR arm of the settings scenario. See `kin/scripts/settings`.
using nome;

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

static int KindOf(string s) {
    switch (s) {
        case "font-sources": return nome.Settings.SkFontSources();
        case "forms": return nome.Settings.SkForms();
        case "extensions": return nome.Settings.SkExtensions();
        case "profile-part": return nome.Settings.SkProfilePart();
        case "profile-level": return nome.Settings.SkProfileLevel();
        case "profile-ua": return nome.Settings.SkProfileUa();
        case "impose-mode": return nome.Settings.SkMode();
        case "impose-up": return nome.Settings.SkUp();
        case "duplex": return nome.Settings.SkDuplex();
    }
    return -1;
}

string arg = System.Environment.GetCommandLineArgs().Length > 1
    ? System.Environment.GetCommandLineArgs()[1] : "";
if (arg == "extensions-on") {
    System.Console.WriteLine(nome.Settings.SkExtensionsOn());
} else if (arg == "claim") {
    System.Console.WriteLine(nome.Settings.SkClaim());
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
    };
    var parts = new System.Collections.Generic.List<string>();
    foreach (var sv in said) {
        var cfg = nome.Engine.NewConfig();
        cfg.Setting(sv[0], sv[1]);
        var nums = new System.Collections.Generic.List<string>();
        // EVERY KIND AND NOT JUST THE ONE SET, because a spelling that wrote the
        // right number into the WRONG kind would otherwise read correctly.
        for (int k = 0; k < nome.Settings.SkKinds(); k++) {
            nums.Add(cfg.SettingOf(k).ToString());
        }
        parts.Add(sv[1] + "=" + string.Join(",", nums));
    }
    System.Console.WriteLine(string.Join(" ", parts));
} else if (arg == "installed") {
    // AN EMBEDDER'S SPELLING, READ THE WAY KIN READS IT -- see the Rust arm's note.
    var icfg = nome.Engine.NewConfig();
    icfg.Setting("conformance", "PDF/A-3u");
    icfg.Setting("pdf-ua", "yes");
    new nome.Engine(icfg);
    System.Console.WriteLine(nome.Settings.SkClaim());
} else if (arg.StartsWith("bad-spelling-")) {
    string rest = arg.Substring("bad-spelling-".Length);
    int eq = rest.IndexOf('=');
    string nm = rest.Substring(0, eq);
    string vl = rest.Substring(eq + 1);
    System.Console.WriteLine(Caught(() => {
        var cfg = nome.Engine.NewConfig();
        cfg.Setting(nm, vl);
    }));
} else if (arg == "ranges") {
    var b = new System.Text.StringBuilder();
    for (int k = 0; k < nome.Settings.SkKinds(); k++) {
        if (k > 0) b.Append(" ");
        b.Append(nome.Settings.SkLeast(k)).Append("..")
         .Append(nome.Settings.SkMost(k));
    }
    System.Console.WriteLine(b.ToString());
} else if (arg.StartsWith("bad-")) {
    int k = KindOf(arg.Substring(4));
    System.Console.WriteLine(Caught(() => nome.Settings.SkOf(k)));
} else {
    System.Console.WriteLine(nome.Settings.SkOf(KindOf(arg)));
}
