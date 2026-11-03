# Security and resource resolvers

nome reads static HTML/CSS and never executes document scripts. Expansion
callbacks are application code supplied by the embedder; they are not document
JavaScript. Keep untrusted input within the [configured bounds](limits.md),
including decoded pixels, fetch counts and tree/import depth. Stage time is
checked when a stage completes and cannot interrupt a running call. Applications
needing a hard wall-clock deadline must enforce it around their rendering worker.
The [fuzz replay](research/fuzzing.md) and [conformance](conformance.md) evidence
describe tested scope, not an assurance that every malformed input is harmless.

For reproducible jobs pin resource bytes and use [bundled fonts](fonts.md).
System-font discovery is a separate explicit capability. No rendering or
resource-admission policy is reimplemented by the CLI or SDK wrappers.

No file or network resolver is registered by default (SPEC §5.3). Register a
stock factory on the schemes the document may use. Custom resolvers remain the
embedder's responsibility and receive an absolute URL from kin's URL parser.

| Host | File factory | HTTP factory | HTTP I/O |
| --- | --- | --- | --- |
| Go | `resources.Files(root, FileOptions{Extensions: ...})` | `resources.HTTP(options)` | net/http with a pinned dialer |
| Rust | `resources::files(root, extensions)` | `resources::http(HttpOptions { ..Default::default() })` | curl executable |
| Java | `Resources.files(root, extensions)` | `Resources.http(options)` | curl executable |
| C# | `Resources.Files(root, extensions)` | `Resources.Http(options)` | HttpClient with a pinned connection callback |
| JS/TS | `files(root, {extensions})` | `http(options)` | Node DNS/http/https; browser fetch when address denial is explicitly disabled |

Pass the factory result to the config's scheme resolver registration. JS
factories return descriptors bound to the config's wasm module. Files are
available in Node; browser file requests are denied. C exposes `nome_config_files` and `nome_config_http`; C++ exposes
`Config.files` and `Config.http`; pod exposes `config-files` and `config-http`.
Those configuration shortcuts register file, or both HTTP schemes. Lists use
newline-separated names. HTTP size/time zero and redirect count -1 select defaults;
private-address denial is 1. Their gates compare stock-file PDF geometry against
an inline stylesheet reference and an unregistered control.

`files` pins the root at first use and admits absolute file URLs under that
canonical root. An empty root is denied. Retargeting a root alias cannot widen the grant. Use the canonical
root in a document's base URL. Candidate canonicalization follows symlinks;
escaping the root is a policy denial, even when the target is missing. Whole-component comparison prevents a
root named `assets` from granting `assets-other`. Extension lists include the
dot and are exact and case-sensitive on the canonical target. Missing permitted
files are absent; policy refusals and permission refusals are denied.

HTTP option names are `allowHosts`, `maxBytes`, `timeout`, `maxRedirects` and
`denyPrivateAddrs` (native language spelling applies). Defaults come from kin:
32 MiB of body bytes, 30,000 ms, five redirects, private-address denial on.
Go uses optional pointers for `MaxRedirects` and `DenyPrivateAddrs`, so zero
redirects and a deliberate private-network opt-in differ from an omitted option.
Host lists contain canonical ASCII hostnames, including brackets for IPv6.
With a nonempty list, both the initial request and each redirect must be listed.
Without a list, public initial hosts and same-host redirects are admitted.
Cross-host redirects always require an explicit list entry. An allowlist containing
only an empty hostname denies all hosts; it cannot become an unrestricted list.

All DNS answers must pass kin's address policy, including IPv4-mapped IPv6.
The transport connects to a checked address without another DNS lookup. Each
redirect starts another DNS check; URL Host and TLS identity stay intact.
Proxies and automatic redirects are disabled. Rust and Java disable curl's
configuration file; neither resolver depends on a user's curl configuration.
Response bodies are bounded even when Content-Length is missing or false.

`resolver-timeout` is failed and cached, including DNS timeout. It never becomes
absent and is never retried within the same run. Size, root, extension, host,
address and redirect refusals have distinct `resolver-*` names. JS callback
exceptions now become failed outcomes instead of absence; callbacks may also
return a resolution with numeric `kind`, `message` and optional `bytes`.

Protected browser HTTP fails closed: browser fetch cannot enumerate DNS answers
or pin a connection. An embedder may explicitly set `denyPrivateAddrs: false`
when its browser/network environment supplies the required isolation. Cross-origin
manual redirects whose Location the browser hides produce failure.

`bb resolver-policy` uses temporary files, a symlink and IPv4/IPv6 loopback
servers. It compares expected kinds, messages, lengths and cache call counts in
all four native hosts, then checks JS over the same wasm policy. Kin laws replay
mixed DNS answers and a public-to-metadata rebinding between redirect hops without
making a public network request. `bb engine` checks file-backed cascade behavior.
