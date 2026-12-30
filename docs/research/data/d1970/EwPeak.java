// D1970's measurement probe, Java: one render of a document, the PDF streamed
// into a SHA-256 (renderTo / ewLoopRenderTo), as `whole` (eager-window-pages
// 1000000), `loop` (EW5's loop forced, production windows) or `route` (the
// default configuration: the production route). Prints the digest and the
// windows; and the live peak (the most heap a collection left in use); CPU is the
// caller's (/usr/bin/time).
package com._3sln.nome;

import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;

public class EwPeak {
    public static void main(String[] args) throws Exception {
        String mode = args[0];
        String src = new String(Files.readAllBytes(Path.of(args[1])), java.nio.charset.StandardCharsets.UTF_8);
        Engine.Config cfg = Engine.newConfig();
        cfg.baseURL = "https://example.org/d/";
        if (mode.equals("whole")) cfg.setting("eager-window-pages", "1000000");
        Engine e = new Engine(cfg);
        Medium m = new Medium(40800, 52800, 52800, Wm.wmHorizontalTb(), Wm.wmLtr());
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        long[] n = {0};
        java.io.OutputStream out = new java.io.OutputStream() {
            @Override public void write(int b) { md.update((byte) b); n[0]++; }
            @Override public void write(byte[] b, int off, int len) { md.update(b, off, len); n[0] += len; }
        };
        // the live peak: the most heap any collection left in use, read from
        // each collector's last-GC after-usage every 20 ms
        long[] peak = {0};
        boolean[] done = {false};
        Thread sampler = new Thread(() -> {
            while (!done[0]) {
                for (java.lang.management.GarbageCollectorMXBean g : java.lang.management.ManagementFactory.getGarbageCollectorMXBeans()) {
                    if (g instanceof com.sun.management.GarbageCollectorMXBean sg && sg.getLastGcInfo() != null) {
                        long u = 0;
                        for (java.lang.management.MemoryUsage mu : sg.getLastGcInfo().getMemoryUsageAfterGc().values()) u += mu.getUsed();
                        if (u > peak[0]) peak[0] = u;
                    }
                }
                try { Thread.sleep(20); } catch (InterruptedException ie) { return; }
            }
        });
        sampler.setDaemon(true);
        sampler.start();
        int windows = -1;
        if (mode.equals("loop")) windows = e.ewLoopRenderTo(out, src, m, 0);
        else e.renderTo(src, m, out);
        done[0] = true;
        sampler.join();
        StringBuilder hex = new StringBuilder();
        for (byte b : md.digest()) hex.append(String.format("%02x", b));
        System.out.println(mode + " bytes=" + n[0] + " windows=" + windows + " sha256=" + hex + String.format(" live_peak_mib=%.1f", peak[0] / 1048576.0));
    }
}
