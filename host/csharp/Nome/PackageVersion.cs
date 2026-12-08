namespace nome {

// The package's version, version.edn's as the package was stamped (D1536): read
// through `Engine.Version`, a property and not a public const, which the compiler
// would copy into a caller built against another version.
internal static class PackageVersion {
    internal const string Value = "0.0.0-dev";
}

}
