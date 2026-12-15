package com._3sln.nome;

/// What a {@link GeneratorSource} answers (BG3a, D1698): the markup before the
/// rows ({@code head}, e.g. {@code <style>…</style><table><tbody>}) and after
/// them ({@code tail}), the state recorded in the element's
/// {@code nome:expanded} annotation (as an {@link Answer}'s), and the rows.
public final class Frame {
    public final String head;
    public final String tail;
    public final String state;
    public final Generator rows;

    public Frame(String head, String tail, Generator rows) {
        this(head, tail, "", rows);
    }

    public Frame(String head, String tail, String state, Generator rows) {
        this.head = head == null ? "" : head;
        this.tail = tail == null ? "" : tail;
        this.state = state == null ? "" : state;
        this.rows = rows;
    }
}
