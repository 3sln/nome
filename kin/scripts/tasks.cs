// The CLR arm of `bb tasks`. See `kin/scripts/tasks` and `tasks.rs`.
System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
var argv = System.Environment.GetCommandLineArgs();
string arg = argv.Length > 1 ? argv[1] : "";
if (arg == "which") {
    System.Console.WriteLine(nome.Port.TasksParallel() ? "parallel" : "serial");
} else if (arg == "order") {
    // RULE 3, ASKED WITH A RUNNER BUILT TO BREAK IT -- see the Rust arm.
    var got = nome.Port.TaskRun(8, i => {
        System.Threading.Thread.Sleep((8 - i) * 12);
        return (object)i;
    });
    System.Console.WriteLine(string.Join(",", got));
} else if (arg == "values") {
    System.Console.WriteLine(string.Join(",",
        nome.Port.TaskRun(6, i => (object)(i * i + 1))));
} else if (arg == "context") {
    nome.Port.InstallLimit(7,777,true);nome.Port.InstallSetting(1,3,true);
    var got=nome.Port.TaskRun(6,i=>(object)(nome.Port.LimitOf(7)+nome.Port.SettingOf(1)));
    System.Console.WriteLine(string.Join(",",got)+"|"+nome.Port.LimitOf(7)+"|"+nome.Port.SettingOf(1));
} else if (arg == "failure") {
    try {nome.Port.TaskRun(2,i=>{if(i==0)System.Threading.Thread.Sleep(20);return (object)nome.Port.LimitBreachAt(7+i,1,0);});System.Console.WriteLine("no breach");}
    catch(System.Exception err){System.Console.WriteLine(err.Message);}
} else if (arg == "skip" || arg == "twice" || arg == "early") {
    // THE EXECUTOR'S CONTRACT (PP0, D1472) -- see the Go arm.
    nome.Executor e = arg == "skip" ? (n, job) => { for (int i = 0; i < n - 1; i++) job(i); }
        : arg == "twice" ? (n, job) => { job(0); for (int i = 0; i < n; i++) job(i); }
        : (n, job) => { for (int i = 0; i < n - 1; i++) job(i); var t = new System.Threading.Thread(() => job(n - 1)) { IsBackground = true }; t.Start(); };
    var was = nome.Port.InstallExecutor(e);
    string why;
    try { nome.Port.TaskRun(4, i => { if (i == 3) System.Threading.Thread.Sleep(200); return (object)i; }); why = "no refusal"; }
    catch (System.Exception err) { why = err.Message; }
    nome.Port.InstallExecutor(was);
    System.Console.WriteLine(why.Split(';')[0]);
} else if (arg == "lowest") {
    var was = nome.Port.InstallExecutor((n, job) => { for (int i = n - 1; i >= 0; i--) job(i); });
    string why;
    try { nome.Port.TaskRun(4, i => { if (i % 2 == 1) throw new System.Exception("unit" + i); return (object)i; }); why = "no refusal"; }
    catch (System.Exception err) { why = err.Message; }
    nome.Port.InstallExecutor(was);
    System.Console.WriteLine(why);
} else if (arg == "stock") {
    nome.Port.InstallSetting(1, 3, true);
    var was = nome.Port.InstallExecutor(nome.Executors.Workers(3));
    var live = new int[2];
    var got = nome.Port.TaskRun(8, i => {
        lock (live) { live[0]++; live[1] = System.Math.Max(live[1], live[0]); }
        System.Threading.Thread.Sleep((8 - i) * 6);
        lock (live) { live[0]--; }
        return (object)(i + ":" + nome.Port.SettingOf(1));
    });
    nome.Port.InstallExecutor(was);
    System.Console.WriteLine(string.Join(",", got) + "|" + (live[1] > 3 ? live[1] + " at once" : "bounded"));
} else if (arg == "empty") {
    System.Console.WriteLine(nome.Port.TaskRun(0, i => (object)0).Count);
} else {
    System.Console.WriteLine("?");
}
