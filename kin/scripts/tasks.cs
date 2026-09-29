// The CLR arm of `bb tasks`. See `kin/scripts/tasks` and `tasks.rs`.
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
} else if (arg == "empty") {
    System.Console.WriteLine(nome.Port.TaskRun(0, i => (object)0).Count);
} else {
    System.Console.WriteLine("?");
}
