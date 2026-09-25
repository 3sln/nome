// The JVM arm of the settings scenario. See `kin/scripts/settings`.
public class Main {
    interface Body { void run(); }

    static String caught(Body b) {
        try {
            b.run();
            return "no refusal";
        } catch (RuntimeException e) {
            return e.getMessage();
        }
    }

    static int kindOf(String s) {
        switch (s) {
            case "extensions": return nome.Settings.skExtensions();
            case "profile-part": return nome.Settings.skProfilePart();
            case "profile-level": return nome.Settings.skProfileLevel();
            case "profile-ua": return nome.Settings.skProfileUa();
            case "impose-mode": return nome.Settings.skMode();
            case "impose-up": return nome.Settings.skUp();
            case "duplex": return nome.Settings.skDuplex();
        }
        return -1;
    }

    public static void main(String[] args) {
        String arg = args[0];
        if (arg.equals("extensions-on")) {
            System.out.println(nome.Settings.skExtensionsOn());
        } else if (arg.equals("claim")) {
            System.out.println(nome.Settings.skClaim());
        } else if (arg.equals("ranges")) {
            StringBuilder b = new StringBuilder();
            for (int k = 0; k < nome.Settings.skKinds(); k++) {
                if (k > 0) b.append(" ");
                b.append(nome.Settings.skLeast(k)).append("..")
                 .append(nome.Settings.skMost(k));
            }
            System.out.println(b.toString());
        } else if (arg.startsWith("bad-")) {
            final int k = kindOf(arg.substring(4));
            System.out.println(caught(() -> nome.Settings.skOf(k)));
        } else {
            System.out.println(nome.Settings.skOf(kindOf(arg)));
        }
    }
}
