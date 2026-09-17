// The CLR arm of the limits scenario. See `kin/scripts/limits`.
using nome;

static string Caught(System.Action f) {
    try {
        f();
        return "no breach";
    } catch (System.Exception e) {
        return e.Message;
    }
}

var which = System.Environment.GetCommandLineArgs()[1];
string msg;
switch (which) {
    case "rounds":
        msg = Caught(() => nome.Fixpoint.Settle(100));
        break;
    case "nodes":
        msg = Caught(() => {
            var c = nome.Port.NewCells();
            for (int i = 0; i < 50; i++) nome.Dom.NewNode(c, 1, 0, 0);
        });
        break;
    case "pages":
        msg = Caught(() => nome.Fragment.Paginate(1));
        break;
    case "bytes":
    case "resource":
        msg = Caught(() => {
            var r = new Resources("");
            r.Resolver("test", u => Resources.Outcome.Found(new byte[100]));
            r.Get("test:big");
        });
        break;
    default:
        msg = "unknown scenario";
        break;
}
System.Console.WriteLine(msg);
