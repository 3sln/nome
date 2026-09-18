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

nome.Port.Cells xNodes = null, xText = null, xState = null, xReg = null;
int xEl = 0;

// The two-sibling document, both tags registered, the driver started and
// stepped once -- so the scenario has the first element with it already on
// the path.
void Setup() {
    byte[] b = System.Text.Encoding.UTF8.GetBytes("<x-a></x-a><x-b></x-b>");
    xNodes = nome.Port.NewCells();
    xText = nome.Port.NewCells();
    int root = nome.Tree.Build(b, xNodes, nome.Port.NewCells(), xText,
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells());
    xReg = nome.Port.NewCells();
    nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-a"), 0, 3, 0, -1);
    nome.Registry.Register(xReg, xText,
        System.Text.Encoding.UTF8.GetBytes("x-b"), 0, 3, 0, -1);
    xState = nome.Port.NewCells();
    nome.Expand.XdInit(xState, root);
    xEl = nome.Expand.XdNext(xState, xReg, nome.Port.NewCells(), xNodes, xText);
}

// One expansion applied, declining every part -- a decline still counts.
void ApplyOne(int el) {
    nome.Expand.XdApply(xState, xNodes, nome.Port.NewCells(), xText,
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), el, 0,
        new byte[0], new byte[0], new byte[0]);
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
        msg = Caught(() => nome.Pagespike.Paginate(1));
        break;
    case "bytes":
    case "resource":
        msg = Caught(() => {
            var r = new Resources("");
            r.Resolver("test", u => Resources.Outcome.Found(new byte[100]));
            r.Get("test:big");
        });
        break;
    // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path needs an
    // expander that forces something OUTSIDE its own subtree -- forcing
    // inside it finds the ancestor already on the path and answers a cycle.
    case "depth":
        msg = Caught(() => {
            Setup();
            int sib = nome.Dom.NodeAt(xNodes, xEl, nome.Dom.NfNext());
            nome.Expand.XdForce(xState, xReg, nome.Port.NewCells(), xNodes,
                xText, sib);
        });
        break;
    case "expansions":
        msg = Caught(() => {
            Setup();
            ApplyOne(xEl);
            ApplyOne(nome.Expand.XdNext(xState, xReg, nome.Port.NewCells(),
                xNodes, xText));
        });
        break;
    default:
        msg = "unknown scenario";
        break;
}
System.Console.WriteLine(msg);
