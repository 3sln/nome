package com._3sln.nome;

/** An embedder's {@link Spill} as the port's spill store (BG1a, D1623). */
final class SpillPort implements Port.SpillStore {
    private final Spill spill;

    SpillPort(Spill spill) { this.spill = spill; }

    @Override
    public void write(byte[] b, int off, int len) throws java.io.IOException { spill.write(b, off, len); }

    @Override
    public void readAt(long at, byte[] b, int off, int len) throws java.io.IOException { spill.readAt(at, b, off, len); }
}
