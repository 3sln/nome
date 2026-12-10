namespace Nome;

// The CLR half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
public sealed class Resources {

    // The kinds an Outcome may be. DENIAL IS NOT ABSENCE, which is SPEC 5.3's
    // rule 5: "this exists and you may not have it" and "there is nothing
    // here" are different facts about a document, and a pipeline that
    // conflated them could not tell a permissions bug from a typo.
    public const int FOUND = 0;
    public const int ABSENT = 1;
    public const int DENIED = 2;
    public const int FAILED = 3;
    public const int NO_RESOLVER = 4;
    public const int BAD_URL = 5;
    /// NO ANSWER YET (rule 8). The host has not finished, which is a fact about
    /// the HOST and not about the resource -- so it is the one outcome that may be
    /// asked again, and the one the cache does not keep. A host that can block never
    /// produces it; the constant exists because the four halves must number the
    /// outcomes the same way or `bb resources` would compare different vocabularies.
    public const int DEFERRED = 6;

    public sealed class Outcome {
        public readonly int Kind;
        public readonly byte[] Bytes;
        public readonly string Message;

        internal Outcome(int kind, byte[] bytes, string message) {
            Kind = kind; Bytes = bytes; Message = message;
        }

        public static Outcome Found(byte[] b) { return new Outcome(FOUND, b, ""); }
        public static Outcome Absent() { return new Outcome(ABSENT, null, ""); }
        public static Outcome Denied(string why) { return new Outcome(DENIED, null, why); }
        public static Outcome Failed(string why) { return new Outcome(FAILED, null, why); }
        public static Outcome Deferred() { return new Outcome(DEFERRED, null, ""); }

        public int Length() { return Kind == FOUND ? Bytes.Length : -1; }
    }

    public delegate Outcome Resolution(string url);

    public sealed class HttpOptions {
        public string[] AllowHosts = System.Array.Empty<string>();
        public int MaxBytes = Resolverpolicy.SpDefault(0), Timeout = Resolverpolicy.SpDefault(1),
            MaxRedirects = Resolverpolicy.SpDefault(2);
        public bool DenyPrivateAddrs = true;
    }
    public static Resolution Files(string root, string[] extensions) {string ext=string.Join("\n",extensions);return Stock(root,extensions.Length>0&&ext.Length==0?"\n":ext,new HttpOptions(),1);}
    public static Resolution Http(HttpOptions options) => Stock("","",options,0);
    private static string StockText(Port.Cells s, int slot) {
        var b=Port.NewBytes();Resolverpolicy.SpText(s,slot,b);return System.Text.Encoding.UTF8.GetString(Port.BytesBlob(b));
    }
    // Resolve each path component: ResolveLinkTarget on just the last component
    // would miss a directory symlink, the confinement case this adapter must expose.
    private static string RealPath(string path, int depth=0) {
        if(depth>64)throw new System.IO.IOException("too many filesystem links");
        var full=System.IO.Path.GetFullPath(path);var current=System.IO.Path.GetPathRoot(full)!;
        foreach (string part in full.Substring(current.Length).Split(System.IO.Path.DirectorySeparatorChar,System.StringSplitOptions.RemoveEmptyEntries)) {
            current=System.IO.Path.Combine(current,part);
            System.IO.FileSystemInfo item=System.IO.Directory.Exists(current)?new System.IO.DirectoryInfo(current):new System.IO.FileInfo(current);
            string target=item.LinkTarget;
            if (target!=null) current=RealPath(System.IO.Path.IsPathRooted(target)?target:System.IO.Path.Combine(System.IO.Path.GetDirectoryName(current)!,target),depth+1);
        }
        return current;
    }
    private static byte[] ReadBounded(System.IO.Stream input, int max, System.Threading.CancellationToken token) {
        using var output=new System.IO.MemoryStream();var buffer=new byte[8192];
        while (output.Length<=max) {
            int n=input.ReadAsync(new System.Memory<byte>(buffer,0,(int)System.Math.Min(buffer.Length,(long)max+1-output.Length)),token).AsTask().GetAwaiter().GetResult();
            if (n==0) break;output.Write(buffer,0,n);
        }
        return output.ToArray();
    }
    private static Resolution Stock(string root, string extensions, HttpOptions options, int mode) {
        string allow=string.Join("\n",options.AllowHosts);if(options.AllowHosts.Length>0&&allow.Length==0)allow="\n";int max=options.MaxBytes,timeout=options.Timeout,redirects=options.MaxRedirects,deny=options.DenyPrivateAddrs?1:0;
        var rootFact=new System.Lazy<string>(()=>{if(!System.IO.Directory.Exists(root))throw new System.IO.DirectoryNotFoundException();return RealPath(root);},true);
        return url => {
            var s=Port.NewCells();Resolverpolicy.SpInit(s,Utf8(url),Utf8(root),Utf8(allow),Utf8(extensions),max,timeout,redirects,deny,mode);
            using var cancel=new System.Threading.CancellationTokenSource(System.Math.Max(1,timeout));
            byte[] body=System.Array.Empty<byte>();
            while (Port.CellsAt(s,0)!=0) {
                int action=Port.CellsAt(s,0),status=0;byte[] reply=System.Array.Empty<byte>();body=System.Array.Empty<byte>();
                try {
                    if (action==1 || action==2) {
                        string path=StockText(s,action==1?12:24);
                        reply=Utf8(action==1?rootFact.Value:RealPath(path));
                    }
                    else if (action==3) {using var input=System.IO.File.OpenRead(StockText(s,24));body=ReadBounded(input,max,cancel.Token);}
                    else if (action==4) {
                        var ips=System.Net.Dns.GetHostAddressesAsync(StockText(s,20).Trim('[',']'),cancel.Token).GetAwaiter().GetResult();
                        using var packed=new System.IO.MemoryStream();foreach (var ip in ips) packed.Write(ip.MapToIPv6().GetAddressBytes());reply=packed.ToArray();
                    } else if (action==5) {
                        var packed=Port.NewBytes();Resolverpolicy.SpText(s,26,packed);var ip=new System.Net.IPAddress(new System.ReadOnlySpan<byte>(Port.BytesBlob(packed),0,16));
                        if (ip.IsIPv4MappedToIPv6) ip=ip.MapToIPv4();
                        using var handler=new System.Net.Http.SocketsHttpHandler {AllowAutoRedirect=false,UseProxy=false,AutomaticDecompression=System.Net.DecompressionMethods.None,
                            ConnectCallback=async (context,token) => {
                                var socket=new System.Net.Sockets.Socket(ip.AddressFamily,System.Net.Sockets.SocketType.Stream,System.Net.Sockets.ProtocolType.Tcp);
                                try {await socket.ConnectAsync(new System.Net.IPEndPoint(ip,context.DnsEndPoint.Port),token);return new System.Net.Sockets.NetworkStream(socket,true);}
                                catch {socket.Dispose();throw;}
                            }};
                        using var client=new System.Net.Http.HttpClient(handler);client.Timeout=System.Threading.Timeout.InfiniteTimeSpan;
                        using var request=new System.Net.Http.HttpRequestMessage(System.Net.Http.HttpMethod.Get,StockText(s,10));
                        using var response=client.SendAsync(request,System.Net.Http.HttpCompletionOption.ResponseHeadersRead,cancel.Token).GetAwaiter().GetResult();
                        using var input=response.Content.ReadAsStream(cancel.Token);body=ReadBounded(input,max,cancel.Token);
                        Resolverpolicy.SpHttp(s,(int)response.StatusCode,Utf8(response.Headers.Location?.OriginalString??""),body.Length);
                    }
                } catch (System.OperationCanceledException) {status=7;}
                  catch (System.IO.FileNotFoundException) {status=1;}
                  catch (System.IO.DirectoryNotFoundException) {status=1;}
                  catch (System.UnauthorizedAccessException) {status=2;}
                  catch (System.Exception) {status=3;}
                if (cancel.IsCancellationRequested) status=7;
                if (action!=5 || status!=0) Resolverpolicy.SpApply(s,status,reply,body.Length);
            }
            var message=Port.NewBytes();Resolverpolicy.SpMessage(Port.CellsAt(s,2),message);
            return new Outcome(Port.CellsAt(s,1),Port.CellsAt(s,1)==FOUND?body:null,System.Text.Encoding.UTF8.GetString(Port.BytesBlob(message)));
        };
    }

    private readonly string baseUrl;
    private readonly System.Collections.Generic.Dictionary<string, Resolution> resolvers = new();
    private readonly System.Collections.Generic.Dictionary<string, Outcome> cache = new();
    // How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    private long bytes = 0;
    private Port.Cells budget=Port.NewCells();
    internal void BudgetFrom(Port.Cells b){budget=b;}

    /// The running total of resource bytes this registry has charged.
    ///
    /// READ AND SEEDED BY THE CALLER, because SPEC 5.5 says the total is the
    /// DOCUMENT'S and a document may build more than one registry: the resolve phase
    /// can run in rounds and an expander's `ctx.resource` has one of its own. A bound
    /// that reset per registry would not be a bound.
    public long Charged() { return bytes; }

    /// Start from a total already charged elsewhere. See Charged.
    public void ChargeFrom(long already) { bytes = already; }
    // How many times a resolver was actually called, which is how the gate
    // sees the cache working rather than taking its word for it.
    public int Calls = 0;

    /// <summary>`base` is the config's base URL, or "" for none.</summary>
    public Resources(string b) { baseUrl = b; }

    /// <summary>`config.resolver("org", …)`, SPEC 5.3's own spelling.</summary>
    public void Resolver(string scheme, Resolution f) { resolvers[scheme] = f; }

    private static byte[] Utf8(string s) { return System.Text.Encoding.UTF8.GetBytes(s); }

    /// <summary>
    /// The absolute form of a reference, and its scheme, or null.
    ///
    /// RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference
    /// inside an `org://` document stays inside that scheme, which is rule 3
    /// and is not something four hand-written joins would agree about.
    /// </summary>
    public string[] Resolve(string reference) {
        return ResolveAgainst(baseUrl, reference);
    }

    /// <summary>
    /// The same, against a base the caller names.
    ///
    /// A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
    /// document -- css-values 4.2 -- so `background-image: url(cat.png)`
    /// written in `css/theme.css` means `css/cat.png` however deep the
    /// document sits.
    /// </summary>
    public string[] ResolveAgainst(string against,string reference) {
        var url=Port.NewBytes();var scheme=Port.NewBytes();
        if(Resolverpolicy.SpResolve(Utf8(against),Utf8(reference),url,scheme)==0)return null;
        return new[]{System.Text.Encoding.UTF8.GetString(Port.BytesBlob(url)),System.Text.Encoding.UTF8.GetString(Port.BytesBlob(scheme))};
    }

    /// <summary>Resolve, dispatch, cache.</summary>
    public Outcome Get(string reference) {
        var pair = Resolve(reference);
        if (pair == null) {
            return new Outcome(BAD_URL, null,
                "`" + reference + "` is not a URL, and is not a reference that"
                + " resolves against `" + baseUrl + "` either.");
        }
        string url = pair[0], scheme = pair[1];
        // `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the
        // URL, so there is no resolver to look up and nothing to cache.
        if (scheme == "data") return DecodeData(url);
        if (cache.TryGetValue(url, out var hit)) return hit;
        if (scheme == "nome-system") {
            var b=new Port.Bytes();var found=Systemfonts.SfLoad(Utf8(url),b)==1?Charge(Outcome.Found(Port.BytesBlob(b)),0):Outcome.Absent();cache[url]=found;return found;
        }
        if (scheme == "nome-font") {
            int id=Bundledfonts.BfId(Utf8(url));
            if(id<0)return Outcome.Absent();
            if(id>=Bundledfonts.BfCount()) {
                // An optional pack's face (B9): the embedder's registered
                // bytes, which must be the pinned file, or nothing. Charged as
                // bytes, not as an external fetch.
                if(!resolvers.TryGetValue("nome-font",out var pack))return Outcome.Absent();
                var got=pack(url);
                if(got.Kind==FOUND&&Bundledfonts.BfCheck(id,got.Bytes)!=1)throw new System.InvalidOperationException("bundled-font-integrity");
                got=Charge(got,0);
                if(Resourcepolicy.RrCacheable(got.Kind)==1)cache[url]=got;
                return got;
            }
            var found=Charge(Outcome.Found(BundledFont(id,url.Substring(10))),0);cache[url]=found;return found;
        }
        if (!resolvers.TryGetValue(scheme, out var f)) {
            return new Outcome(NO_RESOLVER, null,
                "no resolver is registered for the `" + scheme + ":` scheme in `"
                + url + "` -- register one, or correct the URL. A scheme nome"
                + " does not know is an error rather than an empty resource.");
        }
        Calls++;
        var outcome = Charge(f(url),1);
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice".
        // AND `DEFERRED` IS THE ONE IT DOES NOT KEEP, for the same underlying
        // reason NO_RESOLVER returns before reaching here: neither is a fact about
        // the resource, and caching "not yet" would make it permanent.
        if (Resourcepolicy.RrCacheable(outcome.Kind)==1) {
            cache[url] = outcome;
        }
        return outcome;
    }

    private Outcome Charge(Outcome o,int fetch) {
        bytes=Resourcepolicy.RrCharge(bytes,(long)o.Length(),o.Kind,fetch,budget); Resourcepolicy.RrBudget(bytes);
        return o;
    }


    private Outcome DecodeData(string url) {
        var bytes=Port.NewBytes();if(Resolverpolicy.SpData(Utf8(url),bytes)==0)return Outcome.Failed("`"+url+"` is not a readable data: URL");
        return Charge(Outcome.Found(Port.BytesBlob(bytes)),0);
    }

    // R1 (D1286): EACH EMBEDDED FACE IS CHECKED ONCE A PROCESS AND SHARED. The
    // Go host's comment is the argument: the bytes are in the assembly and
    // cannot change, so the first use runs kin's `bf-check` and every later
    // document reads the same array. A face that fails is never kept.
    static readonly byte[][] bundled=new byte[64][];
    static readonly object bundledLock=new object();
    static byte[] BundledFont(int id,string name) {
        lock(bundledLock) {
            if(bundled[id]!=null)return bundled[id];
            using var stream=typeof(Resources).Assembly.GetManifestResourceStream("nome.fonts."+name);
            using var memory=new System.IO.MemoryStream();
            if(stream!=null)stream.CopyTo(memory);
            var b=memory.ToArray();
            if(Bundledfonts.BfCheck(id,b)!=1)throw new System.InvalidOperationException("bundled-font-integrity");
            bundled[id]=b;return b;
        }
    }
}
