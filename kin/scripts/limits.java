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
                msg = caught(() -> nome.Fragment.paginate(1));
                break;
            case "bytes":
            case "resource":
                msg = caught(() -> {
                    Resources r = new Resources("");
                    r.resolver("test", u -> Outcome.found(new byte[100]));
                    r.get("test:big");
                });
                break;
            default:
                msg = "unknown scenario";
        }
        System.out.println(msg);
    }
}
