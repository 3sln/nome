package com._3sln.nome;

// The JVM half of nome's RESOURCE REGISTRY (SPEC 5.3).
//
// WRITTEN FOUR TIMES ON PURPOSE, unlike everything it calls -- see the Rust
// half for why. What is shared is underneath: the URL parser and the `data:`
// decoder are kin's, so the four agree about what `../a/b` means against a
// base before they disagree about anything else.
public final class Resources {

    // The kinds an Outcome may be. DENIAL IS NOT ABSENCE, which is SPEC 5.3's
    // rule 5: "this exists and you may not have it" and "there is nothing
    // here" are different facts about a document, and a pipeline that
    // conflated them could not tell a permissions bug from a typo.
    public static final int FOUND = 0;
    public static final int ABSENT = 1;
    public static final int DENIED = 2;
    public static final int FAILED = 3;
    public static final int NO_RESOLVER = 4;
    public static final int BAD_URL = 5;
    /**
     * NO ANSWER YET (rule 8). The host has not finished, which is a fact about
     * the HOST and not about the resource -- so it is the one outcome that may be
     * asked again, and the one the cache does not keep. A host that can block never
     * produces it; the constant exists because the four halves must number the
     * outcomes the same way or `bb resources` would compare different vocabularies.
     */
    public static final int DEFERRED = 6;

    public static final class Outcome {
        public final int kind;
        public final byte[] bytes;
        public final String message;

        Outcome(int kind, byte[] bytes, String message) {
            this.kind = kind;
            this.bytes = bytes;
            this.message = message;
        }

        public static Outcome found(byte[] b) { return new Outcome(FOUND, b, ""); }
        public static Outcome absent() { return new Outcome(ABSENT, null, ""); }
        public static Outcome denied(String why) { return new Outcome(DENIED, null, why); }
        public static Outcome failed(String why) { return new Outcome(FAILED, null, why); }
        public static Outcome deferred() { return new Outcome(DEFERRED, null, ""); }

        public int length() { return kind == FOUND ? bytes.length : -1; }
    }

    public interface Resolver {
        Outcome resolve(String url);
    }

    /** Opt-in stock HTTP resolver; timeout is milliseconds. */
    public static final class HttpOptions {
        public String[] allowHosts = new String[0];
        public int maxBytes = Resolverpolicy.spDefault(0), timeout = Resolverpolicy.spDefault(1),
            maxRedirects = Resolverpolicy.spDefault(2);
        public boolean denyPrivateAddrs = true;
    }
    public static Resolver files(String root, String[] extensions) {
        String ext=String.join("\n",extensions);return stock(root,extensions.length>0&&ext.isEmpty()?"\n":ext,new HttpOptions(),1);
    }
    public static Resolver http(HttpOptions options) { return stock("", "", options, 0); }
    private static String stockText(Port.Cells state, int slot) {
        Port.Bytes b=Port.newBytes(); Resolverpolicy.spText(state,slot,b);
        return new String(Port.bytesBlob(b), java.nio.charset.StandardCharsets.UTF_8);
    }
    private static java.nio.file.Path canonicalCandidate(java.nio.file.Path path,int depth) throws java.io.IOException {
        if(depth>64)throw new java.io.IOException("too many filesystem links");
        try{return path.toRealPath();}catch(java.nio.file.NoSuchFileException ex){
            if(java.nio.file.Files.isSymbolicLink(path)) {
                var target=java.nio.file.Files.readSymbolicLink(path);
                return canonicalCandidate(target.isAbsolute()?target:path.getParent().resolve(target),depth+1);
            }
            if(path.getParent()==null)throw ex;
            return canonicalCandidate(path.getParent(),depth+1).resolve(path.getFileName());
        }
    }
    private static Resolver stock(String root, String extensions, HttpOptions options, int mode) {
        String joined=String.join("\n",options.allowHosts);final String allow=options.allowHosts.length>0&&joined.isEmpty()?"\n":joined;
        final int max=options.maxBytes, timeout=options.timeout, redirects=options.maxRedirects, deny=options.denyPrivateAddrs?1:0;
        var rootFact=new java.util.concurrent.FutureTask<java.nio.file.Path>(() -> java.nio.file.Path.of(root).toRealPath());
        return url -> {
            Port.Cells s=Port.newCells();
            Resolverpolicy.spInit(s,utf8(url),utf8(root),utf8(allow),utf8(extensions),max,timeout,redirects,deny,mode);
            long start=System.nanoTime(); byte[] body=new byte[0];
            while (Port.cellsAt(s,0)!=0) {
                int remaining=timeout-(int)((System.nanoTime()-start)/1000000);
                if (remaining<=0) {Resolverpolicy.spApply(s,7,new byte[0],0);break;}
                int action=Port.cellsAt(s,0), status=0; byte[] reply=new byte[0]; body=new byte[0];
                try {
                    if (action==1 || action==2) {
                        var path=java.nio.file.Path.of(stockText(s,action==1?12:24));
                        if(action==1){rootFact.run();try{reply=utf8(rootFact.get().toString());}catch(java.util.concurrent.ExecutionException ex){if(ex.getCause() instanceof java.io.IOException)throw (java.io.IOException)ex.getCause();throw ex;}}
                        else reply=utf8(canonicalCandidate(path,0).toString());
                    } else if (action==3) {
                        try (var in=java.nio.file.Files.newInputStream(java.nio.file.Path.of(stockText(s,24)))) { body=in.readNBytes(max+1); }
                    } else if (action==4) {
                        String host=stockText(s,20).replace("[", "").replace("]", "");
                        var result=new java.util.concurrent.FutureTask<java.net.InetAddress[]>(()->java.net.InetAddress.getAllByName(host));
                        var thread=new Thread(result,"nome-dns");thread.setDaemon(true);thread.start();
                        var ips=result.get(remaining,java.util.concurrent.TimeUnit.MILLISECONDS);
                        var packed=new java.io.ByteArrayOutputStream();
                        for (var ip:ips) {
                            byte[] bytes=ip.getAddress();
                            if (bytes.length==4) {packed.write(new byte[10]);packed.write(255);packed.write(255);}
                            packed.write(bytes);
                        }
                        reply=packed.toByteArray();
                    } else if (action==5) {
                        Port.Bytes packed=Port.newBytes();Resolverpolicy.spText(s,26,packed);
                        byte[] first=java.util.Arrays.copyOf(Port.bytesBlob(packed),16);
                        String address=java.net.InetAddress.getByAddress(first).getHostAddress();
                        if (address.contains(":")) address="["+address+"]";
                        var work=java.nio.file.Files.createTempDirectory("nome-http-");
                        try {
                            var headers=work.resolve("headers");var output=work.resolve("body");
                            var command=new ProcessBuilder("curl","--disable","--silent","--show-error","--noproxy","*","--proto","=http,https",
                                "--max-time",String.format(java.util.Locale.ROOT,"%.3f",remaining/1000.0),"--max-filesize",Integer.toString(max),
                                "--resolve",stockText(s,20)+":"+Port.cellsAt(s,30)+":"+address,"--dump-header",headers.toString(),
                                "--output",output.toString(),"--",stockText(s,10));
                            command.redirectOutput(ProcessBuilder.Redirect.DISCARD).redirectError(ProcessBuilder.Redirect.DISCARD);
                            var process=command.start();
                            if (!process.waitFor(remaining,java.util.concurrent.TimeUnit.MILLISECONDS)) {process.destroyForcibly();process.waitFor();status=7;}
                            else if (process.exitValue()==28) status=7;
                            else if (process.exitValue()==63) status=8;
                            else if (process.exitValue()!=0) status=3;
                            else {
                                try (var in=java.nio.file.Files.newInputStream(output)) {body=in.readNBytes(max+1);}
                                int code=0;String location="";
                                for (String line:java.nio.file.Files.readAllLines(headers)) {
                                    if (line.startsWith("HTTP/")) {code=Integer.parseInt(line.split(" ")[1]);location="";}
                                    int colon=line.indexOf(':');
                                    if (colon>0 && line.substring(0,colon).equalsIgnoreCase("location")) location=line.substring(colon+1).trim();
                                }
                                Resolverpolicy.spHttp(s,code,utf8(location),body.length);
                            }
                        } finally {
                            java.nio.file.Files.deleteIfExists(work.resolve("headers"));java.nio.file.Files.deleteIfExists(work.resolve("body"));java.nio.file.Files.deleteIfExists(work);
                        }
                    }
                } catch (java.util.concurrent.TimeoutException ex) {status=7;}
                  catch (java.nio.file.NoSuchFileException ex) {status=1;}
                  catch (java.nio.file.AccessDeniedException | SecurityException ex) {status=2;}
                  catch (Exception ex) {status=3;}
                if ((System.nanoTime()-start)/1000000>=timeout) status=7;
                if (action!=5 || status!=0) Resolverpolicy.spApply(s,status,reply,body.length);
            }
            Port.Bytes message=Port.newBytes();Resolverpolicy.spMessage(Port.cellsAt(s,2),message);
            return new Outcome(Port.cellsAt(s,1),Port.cellsAt(s,1)==FOUND?body:null,new String(Port.bytesBlob(message),java.nio.charset.StandardCharsets.UTF_8));
        };
    }

    private final String base;
    private final java.util.Map<String, Resolver> resolvers = new java.util.HashMap<>();
    private final java.util.Map<String, Outcome> cache = new java.util.HashMap<>();
    // How many bytes this run has resolved, for the BYTES limit (SPEC 5.5).
    private long bytes = 0;
    private Port.Cells budget=Port.newCells();
    void budgetFrom(Port.Cells b){budget=b;}

    /**
     * The running total of resource bytes this registry has charged.
     * 
     * READ AND SEEDED BY THE CALLER, because SPEC 5.5 says the total is the
     * DOCUMENT'S and a document may build more than one registry: the resolve
     * phase can run in rounds and an expander's `ctx.resource` has one of its
     * own. A bound that reset per registry would not be a bound.
     */
    public long charged() { return bytes; }

    /** Start from a total already charged elsewhere. See charged. */
    public void chargeFrom(long already) { bytes = already; }
    // How many times a resolver was actually called, which is how the gate
    // sees the cache working rather than taking its word for it.
    public int calls = 0;

    /** `base` is the config's base URL, or "" for none. */
    public Resources(String base) {
        this.base = base;
    }

    /** `config.resolver("org", …)`, SPEC 5.3's own spelling. */
    public void resolver(String scheme, Resolver f) {
        resolvers.put(scheme, f);
    }

    private static byte[] utf8(String s) {
        return s.getBytes(java.nio.charset.StandardCharsets.UTF_8);
    }

    /**
     * The absolute form of a reference, and its scheme, or null.
     *
     * RESOLUTION IS THE URL STANDARD'S, from kin -- so a relative reference
     * inside an `org://` document stays inside that scheme, which is rule 3
     * and is not something four hand-written joins would agree about.
     */
    public String[] resolve(String reference) {
        return resolveAgainst(base, reference);
    }

    /**
     * The same, against a base the caller names.
     *
     * A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET and not to the
     * document -- css-values 4.2 -- so `background-image: url(cat.png)`
     * written in `css/theme.css` means `css/cat.png` however deep the
     * document sits.
     */
    public String[] resolveAgainst(String against,String reference) {
        var url=Port.newBytes();var scheme=Port.newBytes();
        if(Resolverpolicy.spResolve(utf8(against),utf8(reference),url,scheme)==0)return null;
        return new String[]{new String(Port.bytesBlob(url),java.nio.charset.StandardCharsets.UTF_8),new String(Port.bytesBlob(scheme),java.nio.charset.StandardCharsets.UTF_8)};
    }

    /** Resolve, dispatch, cache. */
    public Outcome get(String reference) {
        String[] pair = resolve(reference);
        if (pair == null) {
            return new Outcome(BAD_URL, null,
                "`" + reference + "` is not a URL, and is not a reference that"
                + " resolves against `" + base + "` either.");
        }
        String url = pair[0], scheme = pair[1];
        // `data:` IS A DECODING AND NOT A FETCH (D145): the bytes are in the
        // URL, so there is no resolver to look up and nothing to cache -- the
        // URL is already the storage, and a second copy would double what a
        // large inline image costs.
        if (scheme.equals("data")) return decodeData(url);
        Outcome hit = cache.get(url);
        if (hit != null) return hit;
        if (scheme.equals("nome-system")) {
            var b=new Port.Bytes();var out=Systemfonts.sfLoad(utf8(url),b)==1?charge(Outcome.found(Port.bytesBlob(b)),0):Outcome.absent();cache.put(url,out);return out;
        }
        if (scheme.equals("nome-font")) {
            int id=Bundledfonts.bfId(utf8(url));
            if(id<0)return Outcome.absent();
            if(id>=Bundledfonts.bfCount()) {
                // An optional pack's face (B9): the embedder's registered
                // bytes, which must be the pinned file, or nothing. Charged as
                // bytes, not as an external fetch.
                Resolver pack=resolvers.get("nome-font");
                if(pack==null)return Outcome.absent();
                Outcome got=pack.resolve(url);
                if(got.kind==FOUND&&Bundledfonts.bfCheck(id,got.bytes)!=1)throw new IllegalStateException("bundled-font-integrity");
                got=charge(got,0);
                if(Resourcepolicy.rrCacheable(got.kind)==1)cache.put(url,got);
                return got;
            }
            Outcome out=charge(Outcome.found(bundledFont(id,url.substring(10))),0);cache.put(url,out);return out;
        }
        Resolver f = resolvers.get(scheme);
        if (f == null) {
            return new Outcome(NO_RESOLVER, null,
                "no resolver is registered for the `" + scheme + ":` scheme in `"
                + url + "` -- register one, or correct the URL. A scheme nome"
                + " does not know is an error rather than an empty resource.");
        }
        calls++;
        Outcome out = charge(f.resolve(url),1);
        // EVERY OUTCOME IS CACHED, not only the bytes. "The same URL asked
        // twice answers the same bytes" (rule 4) is the same rule as "asked
        // twice and denied twice".
        // AND `DEFERRED` IS THE ONE IT DOES NOT KEEP, for the same underlying
        // reason NO_RESOLVER returns before reaching here: neither is a fact
        // about the resource, and caching "not yet" would make it permanent.
        if (Resourcepolicy.rrCacheable(out.kind)==1) cache.put(url, out);
        return out;
    }


    private Outcome charge(Outcome o,int fetch) {
        bytes=Resourcepolicy.rrCharge(bytes,(long)o.length(),o.kind,fetch,budget); Resourcepolicy.rrBudget(bytes);
        return o;
    }


    private Outcome decodeData(String url) {
        var bytes=Port.newBytes();if(Resolverpolicy.spData(utf8(url),bytes)==0)return Outcome.failed("`"+url+"` is not a readable data: URL");
        return charge(Outcome.found(Port.bytesBlob(bytes)),0);
    }

    // R1 (D1286): EACH EMBEDDED FACE IS CHECKED ONCE A PROCESS AND SHARED. The
    // Go host's comment is the argument: the bytes are in the jar and cannot
    // change, so the first use runs kin's `bf-check` and every later document
    // reads the same array. A face that fails is never kept. Nothing writes to it.
    private static final byte[][] BUNDLED=new byte[64][];
    static synchronized byte[] bundledFont(int id,String name) {
        if(BUNDLED[id]!=null)return BUNDLED[id];
        try(var stream=Resources.class.getResourceAsStream("/nome/fonts/"+name)) {
            byte[] b=stream==null?new byte[0]:stream.readAllBytes();
            if(Bundledfonts.bfCheck(id,b)!=1)throw new IllegalStateException("bundled-font-integrity");
            BUNDLED[id]=b;return b;
        } catch(java.io.IOException e) {throw new IllegalStateException("bundled-font-integrity",e);}
    }
}
