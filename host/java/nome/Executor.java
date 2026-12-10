package com._3sln.nome;

/**
 * Where a render's independent units run (PP0, D1472; SPEC 6;
 * docs/research/parallel-pages.md section 2): a fixed parallel-for whose
 * {@code run(n, job)} calls {@code job.accept(i)} exactly once for every
 * {@code i} in {@code [0, n)}, on any threads and in any order, and returns
 * when every call has returned.
 *
 * <p>nome wraps each job before an executor sees it: the unit runs under the
 * engine's settings, limits and dictionaries on whatever thread runs it, its
 * failure is caught into its own slot, the lowest-index failure is rethrown
 * after the join, and an executor that skips, repeats or abandons a unit is
 * refused with {@code executor-contract}. THE THREAD COUNT NEVER CHANGES A
 * BYTE: the units are a function of the document and every merge reads them
 * in index order. The default ({@code null} on the config) is the serial
 * loop, the byte reference.
 */
@FunctionalInterface
public interface Executor {
    void run(int n, java.util.function.IntConsumer job);

    /** The default: every unit in index order on the calling thread. */
    static Executor serial() {
        return (n, job) -> {
            for (int i = 0; i < n; i++) job.accept(i);
        };
    }

    /**
     * The stock executor: {@code k} workers, the calling thread among them,
     * pull unit indices from one {@link java.util.concurrent.atomic.AtomicInteger}.
     * The threads live for one run, so nothing outlives the scope. A unit's
     * failure is caught, every other unit still runs, and the lowest-index
     * failure is rethrown after the join. {@code k < 2} is the serial loop.
     */
    static Executor workers(int k) {
        if (k < 2) return serial();
        return (n, job) -> {
            int workers = Math.min(k, n);
            if (workers < 2) {
                serial().run(n, job);
                return;
            }
            java.util.concurrent.atomic.AtomicInteger next = new java.util.concurrent.atomic.AtomicInteger();
            Throwable[] failures = new Throwable[n];
            Runnable pull = () -> {
                for (int i; (i = next.getAndIncrement()) < n; ) {
                    try {
                        job.accept(i);
                    } catch (Throwable err) {
                        failures[i] = err;
                    }
                }
            };
            Thread[] ts = new Thread[workers - 1];
            for (int w = 0; w < ts.length; w++) {
                ts[w] = new Thread(pull, "nome-worker");
                ts[w].setDaemon(true);
                ts[w].start();
            }
            pull.run();
            boolean interrupted = false;
            for (Thread t : ts) {
                while (true) {
                    try {
                        t.join();
                        break;
                    } catch (InterruptedException e) {
                        interrupted = true;
                    }
                }
            }
            if (interrupted) Thread.currentThread().interrupt();
            Port.rethrowFirst(failures);
        };
    }

    /**
     * An embedder's pool: one task an index submitted to {@code pool}, all
     * awaited before {@code run} returns.
     */
    static Executor of(java.util.concurrent.ExecutorService pool) {
        return (n, job) -> {
            java.util.List<java.util.concurrent.Future<?>> fs = new java.util.ArrayList<>(n);
            for (int i = 0; i < n; i++) {
                final int k = i;
                fs.add(pool.submit(() -> job.accept(k)));
            }
            Throwable[] failures = new Throwable[n];
            boolean interrupted = false;
            for (int i = 0; i < n; i++) {
                while (true) {
                    try {
                        fs.get(i).get();
                        break;
                    } catch (InterruptedException e) {
                        interrupted = true;
                    } catch (java.util.concurrent.ExecutionException e) {
                        failures[i] = e.getCause();
                        break;
                    }
                }
            }
            if (interrupted) Thread.currentThread().interrupt();
            Port.rethrowFirst(failures);
        };
    }
}
