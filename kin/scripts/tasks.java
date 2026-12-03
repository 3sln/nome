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
        } else if (arg.equals("skip") || arg.equals("twice") || arg.equals("early")) {
            // THE EXECUTOR'S CONTRACT (PP0, D1472) -- see the Go arm.
            nome.Executor e = arg.equals("skip") ? (n, job) -> { for (int i = 0; i < n - 1; i++) job.accept(i); }
                : arg.equals("twice") ? (n, job) -> { job.accept(0); for (int i = 0; i < n; i++) job.accept(i); }
                : (n, job) -> { for (int i = 0; i < n - 1; i++) job.accept(i); Thread t = new Thread(() -> job.accept(n - 1)); t.setDaemon(true); t.start(); };
            nome.Executor was = nome.Port.installExecutor(e);
            String why;
            try {
                nome.Port.taskRun(4, i -> { if (i == 3) sleep(200); return Integer.valueOf(i); });
                why = "no refusal";
            } catch (RuntimeException err) { why = err.getMessage(); }
            nome.Port.installExecutor(was);
            System.out.println(why.split(";")[0]);
        } else if (arg.equals("lowest")) {
            nome.Executor was = nome.Port.installExecutor((n, job) -> { for (int i = n - 1; i >= 0; i--) job.accept(i); });
            String why;
            try {
                nome.Port.taskRun(4, i -> { if (i % 2 == 1) throw new RuntimeException("unit" + i); return Integer.valueOf(i); });
                why = "no refusal";
            } catch (RuntimeException err) { why = err.getMessage(); }
            nome.Port.installExecutor(was);
            System.out.println(why);
        } else if (arg.equals("stock")) {
            nome.Port.installSetting(1, 3, true);
            nome.Executor was = nome.Port.installExecutor(nome.Executor.workers(3));
            int[] live = new int[2];
            java.util.List<Object> got = nome.Port.taskRun(8, i -> {
                synchronized (live) { live[0]++; live[1] = Math.max(live[1], live[0]); }
                sleep((8 - i) * 6L);
                synchronized (live) { live[0]--; }
                return i + ":" + nome.Port.settingOf(1);
            });
            nome.Port.installExecutor(was);
            System.out.println(join(got) + "|" + (live[1] > 3 ? live[1] + " at once" : "bounded"));
        } else if (arg.equals("empty")) {
            System.out.println(nome.Port.taskRun(0, i -> null).size());
        } else {
            System.out.println("?");
        }
    }

    static void sleep(long ms) {
        try { Thread.sleep(ms); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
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
