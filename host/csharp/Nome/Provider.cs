// What `ctx.acquire` asks -- SPEC §2.0.2's provider.
//
// TWO HALVES BECAUSE A LIFECYCLE HAS TWO ENDS: what an expander takes it must be
// able to give back, and the run gives back whatever it forgot. An embedder that
// supplies none is an embedder whose components ask for nothing, which is not an
// error.

namespace Nome;

public interface Provider {
    // Something opaque, by key. Null is a fair answer.
    object Acquire(string key, object options);
    // And back again. SPEC §2.0.2: a second release is a NO-OP rather than an
    // error, so an expander that releases and is then swept at the end of the run
    // does not see its provider called twice.
    void Release(object thing);
}
