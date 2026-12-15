package com._3sln.nome;

/// A generator registration's open function (BG3a, D1698): called with the
/// element's context when the element is expanded, it answers the element's
/// {@link Frame} -- the head and tail of its shadow root and its
/// {@link Generator}. An exception is {@code generator-failed} at "opening".
@FunctionalInterface
public interface GeneratorSource {
    Frame open(Context ctx) throws Exception;
}
