// The CLR arm of the settings scenario. See `kin/scripts/settings`.
using nome;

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
