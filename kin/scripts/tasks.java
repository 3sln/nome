// The Java arm of `bb tasks`. See `kin/scripts/tasks` and `tasks.rs`.
public class Main {
    public static void main(String[] args) {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String arg = args.length > 0 ? args[0] : "";
        if (arg.equals("which")) {
            System.out.println(nome.Port.tasksParallel() ? "parallel" : "serial");
        } else if (arg.equals("order")) {
            // RULE 3, ASKED WITH A RUNNER BUILT TO BREAK IT -- see the Rust arm.
            java.util.List<Object> got = nome.Port.taskRun(8, i -> {
                try {
                    Thread.sleep((8 - i) * 12L);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return Integer.valueOf(i);
            });
            System.out.println(join(got));
        } else if (arg.equals("values")) {
            System.out.println(join(nome.Port.taskRun(6,
                i -> Integer.valueOf(i * i + 1))));
        } else if (arg.equals("context")) {
            nome.Port.installLimit(7,777,true);nome.Port.installSetting(1,3,true);
            var got=nome.Port.taskRun(6,i->Integer.valueOf(nome.Port.limitOf(7)+nome.Port.settingOf(1)));
            System.out.println(join(got)+"|"+nome.Port.limitOf(7)+"|"+nome.Port.settingOf(1));
        } else if (arg.equals("failure")) {
            try {nome.Port.taskRun(2,i->{if(i==0)try{Thread.sleep(20);}catch(InterruptedException err){throw new RuntimeException(err);}return nome.Port.limitBreachAt(7+i,1,0);});System.out.println("no breach");}
            catch(RuntimeException err){System.out.println(err.getMessage());}
        } else if (arg.equals("empty")) {
            System.out.println(nome.Port.taskRun(0, i -> null).size());
        } else {
            System.out.println("?");
        }
    }

    static String join(java.util.List<Object> xs) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < xs.size(); i++) {
            if (i > 0) b.append(',');
            b.append(xs.get(i));
        }
        return b.toString();
    }
}
