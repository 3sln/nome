// The JVM arm of the limits scenario. See `kin/scripts/limits`.
import nome.Resources;
import nome.Resources.Outcome;

public class Main {
    interface Body { void run(); }

    static String caught(Body b) {
        try {
            b.run();
            return "no breach";
        } catch (RuntimeException e) {
            return e.getMessage();
        }
    }

    static nome.Port.Cells xNodes, xText, xState, xReg;
    static int xEl;

    /// The two-sibling document, both tags registered, the driver started and
    /// stepped once -- so the scenario has the first element with it already
    /// on the path.
    static void setup() {
        byte[] b = "<x-a></x-a><x-b></x-b>".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        xNodes = nome.Port.newCells();
        xText = nome.Port.newCells();
        int root = nome.Tree.build(b, xNodes, nome.Port.newCells(), xText,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells());
        xReg = nome.Port.newCells();
        byte[] a = "x-a".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        byte[] c = "x-b".getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Registry.register(xReg, xText, a, 0, 3, 0, -1);
        nome.Registry.register(xReg, xText, c, 0, 3, 0, -1);
        xState = nome.Port.newCells();
        nome.Expand.xdInit(xState, root);
        xEl = nome.Expand.xdNext(xState, xReg, nome.Port.newCells(), xNodes, xText);
    }

    /// One expansion applied, declining every part -- a decline still counts.
    static void applyOne(int el) {
        nome.Expand.xdApply(xState, xNodes, nome.Port.newCells(), xText,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), el, 0,
            new byte[0], new byte[0], new byte[0]);
    }

    public static void main(String[] args) {
        String msg;
        switch (args[0]) {
            case "rounds":
                msg = caught(() -> nome.Fixpoint.settle(100));
                break;
            case "nodes":
                msg = caught(() -> {
                    nome.Port.Cells c = nome.Port.newCells();
                    for (int i = 0; i < 50; i++) nome.Dom.newNode(c, 1, 0, 0);
                });
                break;
            case "pages":
                msg = caught(() -> nome.Pagespike.paginate(1));
                break;
            case "bytes":
            case "resource":
                msg = caught(() -> {
                    Resources r = new Resources("");
                    r.resolver("test", u -> Outcome.found(new byte[100]));
                    r.get("test:big");
                });
                break;
            // TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path
            // needs an expander that forces something OUTSIDE its own
            // subtree -- forcing inside it finds the ancestor already on the
            // path and answers a cycle.
            case "depth":
                msg = caught(() -> {
                    setup();
                    int sib = nome.Dom.nodeAt(xNodes, xEl, nome.Dom.nfNext());
                    nome.Expand.xdForce(xState, xReg, nome.Port.newCells(),
                        xNodes, xText, sib);
                });
                break;
            case "expansions":
                msg = caught(() -> {
                    setup();
                    applyOne(xEl);
                    applyOne(nome.Expand.xdNext(xState, xReg,
                        nome.Port.newCells(), xNodes, xText));
                });
                break;
            default:
                msg = "unknown scenario";
        }
        System.out.println(msg);
    }
}
