package com._3sln.nome;

/**
 * Where an emission parks its deflated page streams until the file reaches
 * them (BG1a, D1623): appended to with {@link #write}, read back with
 * {@link #readAt} at the offsets earlier writes started at. One spill serves
 * one emission and is closed when it ends. The default is memory
 * ({@link #memory()}); the library never opens a file itself, so a spill on
 * disk is one the embedder supplies ({@code Engine.Config.spill}).
 */
public interface Spill extends java.io.Closeable {
    /** Appends {@code len} bytes of {@code b} from {@code off}. */
    void write(byte[] b, int off, int len) throws java.io.IOException;

    /** Reads exactly {@code len} bytes at offset {@code at} into {@code b} from {@code off}. */
    void readAt(long at, byte[] b, int off, int len) throws java.io.IOException;

    @Override
    default void close() throws java.io.IOException {}

    /** The default spill: one growing byte array. */
    static Spill memory() {
        return new Spill() {
            private byte[] bytes = new byte[0];
            private int size = 0;

            @Override
            public void write(byte[] b, int off, int len) {
                if (size + len > bytes.length) {
                    bytes = java.util.Arrays.copyOf(bytes, Math.max(size + len, bytes.length * 2));
                }
                System.arraycopy(b, off, bytes, size, len);
                size += len;
            }

            @Override
            public void readAt(long at, byte[] b, int off, int len) throws java.io.IOException {
                if (at < 0 || at + len > size) throw new java.io.EOFException("spill read past its end");
                System.arraycopy(bytes, (int) at, b, off, len);
            }
        };
    }
}
