package com._3sln.nome;

/** The package's version, version.edn's as the package was stamped (D1536): read
 * through {@link Engine#version()}. A method and not a public constant, which javac
 * would copy into a caller compiled against another version. */
final class PackageVersion {
    static final String VALUE = "0.0.0-dev";
    private PackageVersion() {}
}
