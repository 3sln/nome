// The CLR arm of the resource-registry scenario. See `kin/scripts/resources`.
using System.Text;
using Nome;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
static Resources.Outcome Table(string url) {
    if (url == "org://docs/a/b/d.txt") return Resources.Outcome.Found(Encoding.UTF8.GetBytes("delta"));
    if (url == "org://docs/a/e.txt") return Resources.Outcome.Found(Encoding.UTF8.GetBytes("eps"));
    if (url == "test:denied") return Resources.Outcome.Denied("policy");
    if (url == "test:gone") return Resources.Outcome.Absent();
    if (url == "test:boom") return Resources.Outcome.Failed("boom");
    return Resources.Outcome.Absent();
}

var fixture = System.Environment.GetCommandLineArgs()[1];
var r = new Resources("org://docs/a/b/c");
var acc = new StringBuilder();

void Step(string reference) {
    var o = r.Get(reference);
    acc.Append(o.Kind).Append(':').Append(o.Length()).Append(' ');
}

Step("d.txt");

r.Resolver("org", Table);
Step("d.txt");
Step("../e.txt");
Step("d.txt");

r.Resolver("test", Table);
Step("test:denied");
Step("test:gone");
Step("test:boom");
Step("test:denied");

Step("data:,X");
Step("data:;base64,W");

Step("https://example.com/");
Step("http://[bad");

r.Resolver("file", u => {
    var p = u.StartsWith("file://") ? u.Substring(7)
          : u.StartsWith("file:") ? u.Substring(5) : u;
    try {
        return Resources.Outcome.Found(System.IO.File.ReadAllBytes(p));
    } catch (System.IO.FileNotFoundException) {
        return Resources.Outcome.Absent();
    } catch (System.IO.IOException e) {
        return Resources.Outcome.Failed(e.Message);
    }
});
Step("file://" + fixture);

// AND A RESOLVER THAT SAYS NOT YET (rule 8), the one outcome that may be asked
// again -- so this one defers the FIRST ask and answers the second. Three asks:
// deferred, found, and found from the cache. If DEFERRED were cached the second
// would be deferred too and the call count would be one instead of two, so the
// count is what says the rule holds and not merely that the constant exists.
int deferOnce = 0;
r.Resolver("defer", u => {
    deferOnce++;
    if (deferOnce == 1) {
        return Resources.Outcome.Deferred();
    }
    return Resources.Outcome.Found(
        System.Text.Encoding.UTF8.GetBytes("late"));
});
Step("defer:x");
Step("defer:x");
Step("defer:x");

acc.Append("calls:").Append(r.Calls);
System.Console.WriteLine(acc.ToString());
