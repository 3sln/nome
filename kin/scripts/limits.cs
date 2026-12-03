// The CLR arm of the limits scenario. See `kin/scripts/limits`.
using nome;

System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
static string Caught(System.Action f) {
    try {
        f();
        return "no breach";
    } catch (System.Exception e) {
        return e.Message;
    }
}

// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break` takes
// box-indexed arenas, and building a tree to reach them would drag `bt-build`
// into a bound that is about pages.
void PageDoc(nome.Port.Cells boxes, nome.Port.Cells kids,
             nome.Port.Cells facts, nome.Port.Cells model) {
    for (int i = 0; i < 4; i++) {
        int count = i == 0 ? 3 : 0;
        int auto = i == 0 ? 1 : 0;
        int root = i == 0 ? 1 : 0;
        int size = i == 0 ? nome.Lu.LuNone() : 3200;
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, 0);
        nome.Port.CellsPush(boxes, count);
        nome.Port.CellsPush(boxes, -1);
        nome.Adjoin.AfPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0);
        nome.Blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size,
            nome.Lu.LuNone());
    }
    nome.Port.CellsPush(kids, 1);
    nome.Port.CellsPush(kids, 2);
    nome.Port.CellsPush(kids, 3);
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
    case "catalog":
        msg=Caught(()=>{for(int k=0;k<nome.Limits.LkCount();k++)if(nome.Port.LimitOf(k)!=nome.Limits.LkDefault(k))throw new System.Exception("default mismatch "+k);});break;
    case "rounds":
        msg = Caught(() => nome.Fixpoint.Settle(100));
        break;
    case "nodes":
        msg = Caught(() => {
            var c = nome.Port.NewCells();
            for (int i = 0; i < 50; i++) nome.Dom.NewNode(c, 1, 0, 0);
        });
        break;
    // AND THE PAGE LOOP IS WHAT COUNTS PAGES: `rd-break` asks for another
    // page while the token says the document is not finished. It drove
    // `pagespike` until D691 -- the P1.1 spike, which is not the engine and
    // never was.
    case "pages":
        msg = Caught(() => {
            nome.Port.Cells boxes = nome.Port.NewCells();
            nome.Port.Cells kids = nome.Port.NewCells();
            nome.Port.Cells facts = nome.Port.NewCells();
            nome.Port.Cells model = nome.Port.NewCells();
            PageDoc(boxes, kids, facts, model);
            nome.Round.RdBreak(nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                boxes, kids, facts, model, nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(),
                0, 12800, 3200, 0, 0);
        });
        break;
    // TWO REGISTRIES AND ONE BUDGET, which is SPEC 5.5's "total resource bytes
    // is total FOR THE DOCUMENT". Each fetch is 6 bytes and the bound is set to
    // 10, so neither registry breaches alone and the pair does -- and only if
    // the total is CARRIED between them.
    // 
    // WHY THIS CASE EXISTS: the resolve phase may run in ROUNDS (SPEC 2.0.3) and
    // `ctx.resource` builds a registry of its own, so a total living on the
    // registry hands the document a fresh budget every time. A bound that resets
    // is not a bound.
    case "carried":
        msg = Caught(() => {
            long carried = 0;
            for (int i = 0; i < 2; i++) {
                var r = new Resources("");
                r.ChargeFrom(carried);
                r.Resolver("test", u => Resources.Outcome.Found(new byte[6]));
                r.Get("test:" + i);
                carried = r.Charged();
            }
        });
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
    // D1478: the XHTML compiler's entity budget, a limit.
    case "entities":
        msg = Caught(() => { nome.Engine.CompilerFor("application/xhtml+xml")
            .Compile(System.Text.Encoding.UTF8.GetBytes("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>")); });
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
        msg=Caught(()=>{
         string root=System.Environment.GetCommandLineArgs()[2];string src=System.IO.File.ReadAllText(System.IO.Path.Combine(root,which+".html"));
         var c=nome.Engine.NewConfig().Setting("pdf-ua","no");c.Resolver("file",nome.Resources.Files(root,new string[]{}));
         new nome.Engine(c).Render(src,new nome.Medium(19200,12800,16000,0,0));
        });
        break;
}
System.Console.WriteLine(msg);
