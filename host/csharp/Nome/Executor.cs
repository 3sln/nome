// Where a render's independent units run (PP0, D1472; SPEC 6;
// docs/research/parallel-pages.md section 2).

namespace Nome;

/// A fixed parallel-for: calls `job(i)` exactly once for every `i` in
/// `[0, n)`, on any threads and in any order, and returns when every call has
/// returned. nome wraps each job before an executor sees it: the unit runs
/// under the engine's settings, limits and dictionaries on whatever thread runs
/// it, its exception is caught into its own slot, the lowest-index exception is
/// rethrown after the join, and an executor that skips, repeats or abandons a
/// unit is refused with `executor-contract`. THE THREAD COUNT NEVER CHANGES A
/// BYTE: the units are a function of the document and every merge reads them
/// in index order. The default (null on the config) is the serial loop, the
/// byte reference.
public delegate void Executor(int n, System.Action<int> job);

/// The stock executors.
public static class Executors {
    /// The default: every unit in index order on the calling thread.
    public static Executor Serial() => (n, job) => { for (int i = 0; i < n; i++) job(i); };

    /// `Parallel.For` at most `k` units at once (`MaxDegreeOfParallelism`), on
    /// the thread pool, the calling thread among them. A unit's exception is
    /// caught, every other unit still runs, and the lowest-index exception is
    /// rethrown after the join. `k < 2` is the serial loop.
    public static Executor Workers(int k) {
        if (k < 2) return Serial();
        return (n, job) => {
            var failures = new System.Runtime.ExceptionServices.ExceptionDispatchInfo[n];
            System.Threading.Tasks.Parallel.For(0, n, new System.Threading.Tasks.ParallelOptions { MaxDegreeOfParallelism = k }, i => {
                try { job(i); }
                catch (System.Exception err) { failures[i] = System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(err); }
            });
            foreach (var failure in failures) failure?.Throw();
        };
    }

    /// `Parallel.For` under an embedder's options (a `TaskScheduler`, a
    /// degree of parallelism, a cancellation token).
    public static Executor Of(System.Threading.Tasks.ParallelOptions options) {
        return (n, job) => {
            var failures = new System.Runtime.ExceptionServices.ExceptionDispatchInfo[n];
            System.Threading.Tasks.Parallel.For(0, n, options, i => {
                try { job(i); }
                catch (System.Exception err) { failures[i] = System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(err); }
            });
            foreach (var failure in failures) failure?.Throw();
        };
    }
}
