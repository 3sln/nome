// nome's C++ SDK -- header-only, over `host/c/nome.h`.
//
// A WRAPPER AND NOT A SECOND BINDING, which is the whole design. Everything below
// forwards to the C API; what it adds is the three things C cannot express and C++
// programmers rightly expect:
//
//   - OWNERSHIP. A `nome_str` must be freed and a handle must be freed, and in C
//     that is the caller's discipline. Here it is a destructor, so the discipline is
//     the compiler's -- and the types are move-only, because two owners of one
//     document would free it twice.
//   - CLOSURES. A C expander is a function pointer plus `void *user`; here it is a
//     `std::function`, so an expander can capture. The trampoline that bridges them
//     is `Config`'s, and the `std::function`s live as long as the config does --
//     which is why `build()` requires the config to outlive the engine and says so.
//   - ERRORS AS EXCEPTIONS. A C caller checks for NULL and reads
//     `nome_last_error`; here a failed `expand` throws `nome::Error` with nome's own
//     sentence in it, so a breached limit (SPEC §5.5) or a refused document (SPEC
//     §2.0.1) cannot be ignored by accident.
//
// AND NOTHING ELSE IS ADDED. No caching, no convenience that changes an answer, no
// second opinion about what a document says -- so a C++ program and a C program
// asking the same questions get the same bytes, which is what `bb capi` checks.

#ifndef NOME_HPP
#define NOME_HPP

#include <functional>
#include <cstdio>
#include <cstring>
#include <exception>
#include <map>
#include <memory>
#include <optional>
#include <ostream>
#include <stdexcept>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

#include "nome.h"

namespace nome {

/// What nome said went wrong, with nome's own wording, and its kind (D1484):
/// `limit`, `refused`, `tree`, `config`, `executor` or `internal` (a bug in
/// nome) -- the words every SDK uses.
class Error : public std::runtime_error {
public:
    explicit Error(const std::string &what, std::string kind = "config")
        : std::runtime_error(what), kind_(std::move(kind)) {}
    const std::string &kind() const noexcept { return kind_; }
private:
    std::string kind_;
};

namespace detail {

/// A `nome_str` turned into a `std::string` and freed. THE LENGTH AND NOT THE NUL.
///
/// AND NO GATE CAN TELL, which is worth stating rather than leaving to be found: a
/// mutation that reads to the NUL instead survives, because nome's tree builder turns
/// a NUL in the source into a REPLACEMENT CHARACTER, so no text arena holds one and
/// every `nome_str` comes from a text arena.
///
/// The length is carried anyway, and that is the point of writing this down: relying
/// on the NUL would mean relying on the parser's behaviour from the far side of two
/// language boundaries, where nothing here could notice it changing.
inline std::string take(nome_str s) {
    std::string out(s.ptr ? s.ptr : "", s.ptr ? static_cast<size_t>(s.len) : 0);
    nome_str_free(s);
    return out;
}

inline std::string last_error() {
    return take(nome_last_error());
}

/// The last failing call as an `Error`, its sentence and its kind.
inline Error last_failure() {
    std::string what = take(nome_last_error());
    std::string kind = take(nome_last_error_kind());
    return Error(what, kind.empty() ? std::string("internal") : kind);
}

} // namespace detail

/// The library's version, `version.edn`'s as the package was stamped (D1536):
/// the C library's `nome_version()`, which this header wraps.
inline std::string version() { return nome_version(); }

/// What an expander answers. Any part left empty is a part DECLINED (SPEC §2.0.1):
/// a declined shadow root is not a failure, and the element is still recorded as
/// expanded.
struct Answer {
    std::string shadow;
    std::string children;
    std::string state;
};

/// A generator's frame (BG3b, SPEC §2.0.5): the markup before the rows
/// (`head`, e.g. `<style>…</style><table><tbody>`), after them (`tail`), and the
/// state recorded in the element's annotation, as an `Answer`'s.
struct Frame {
    std::string head;
    std::string tail;
    std::string state;
};

/// One generator element's row source. `next` answers a chunk of complete rows,
/// or `std::nullopt` once they have ended (`want` is a hint: about one and a half
/// pages of rows); `close` is called exactly once for every source `open`
/// answered, after the end, an error or a refusal alike. Either may throw: the
/// render then fails with `nome::Error` `generator-failed` naming the tag and the
/// place, `what()` as its cause.
class Generator {
public:
    virtual ~Generator() = default;
    virtual std::optional<std::string> next(int32_t want) = 0;
    virtual void close() {}
};

/// A generator registration's options: the version token (as an expander's;
/// `std::nullopt` is no token, not an empty one) and `replayable` (the source
/// answers the same chunks every time it is opened, so nome keeps nothing and
/// opens it again for each pass of a render instead of memoising).
struct GenOptions {
    std::optional<std::string> token;
    bool replayable = false;
};

/// What `ctx.expand` answers about the element it was asked for.
enum class Outcome {
    Expanded = NOME_EXPANDED,
    AlreadyExpanded = NOME_ALREADY_EXPANDED,
    NoExpander = NOME_NO_EXPANDER,
    NotCustom = NOME_NOT_CUSTOM,
};

inline const char *name_of(Outcome o) {
    switch (o) {
    case Outcome::Expanded: return "expanded";
    case Outcome::AlreadyExpanded: return "already-expanded";
    case Outcome::NoExpander: return "no-expander";
    case Outcome::NotCustom: return "not-custom";
    }
    return "not-custom";
}

struct Result {
    Outcome outcome = Outcome::Expanded;
    std::string state;
    bool has_state = false;
    bool live = false;
};

class Document;

/// What an expander may ask about the element it is expanding.
///
/// A BORROWED VIEW AND NOT AN OWNER: it is valid for the length of the call and no
/// longer, which is the same rule the C API states -- and a `Context` that outlived
/// the call would hold a pointer into a document mid-expansion.
class Context {
public:
    explicit Context(nome_context *raw) : raw_(raw) {}

    int32_t element() const { return nome_ctx_element(raw_); }
    std::string tag_name() const { return detail::take(nome_ctx_tag_name(raw_)); }
    std::string attr(std::string_view name) const {
        return detail::take(nome_ctx_attr(raw_, name.data(),
                                          static_cast<int32_t>(name.size())));
    }
    /// Whether the CALLER is still in the tree. False means stop: anything computed
    /// now is discarded (SPEC §2.0.2).
    bool live() const { return nome_ctx_live(raw_) == 1; }

    /// Another element's recorded state. ABSENT IS NOT EMPTY, so the bool is the
    /// first question and the string alone cannot say.
    std::pair<std::string, bool> state(int32_t node) const {
        int32_t has = 0;
        auto s = detail::take(nome_ctx_state(raw_, node, &has));
        return {std::move(s), has == 1};
    }

    /// A resource, through the registry so that caching and determinism hold (SPEC
    /// §2.0.2's fourth point). Empty and `false` when it does not resolve.
    std::pair<std::string, bool> resource(std::string_view ref) const {
        int32_t n = 0;
        const uint8_t *b = nome_ctx_resource(
            raw_, ref.data(), static_cast<int32_t>(ref.size()), &n);
        if (!b) return {std::string(), false};
        std::string out(reinterpret_cast<const char *>(b),
                        static_cast<size_t>(n));
        nome_bytes_free(b, n);
        return {std::move(out), true};
    }

    void *acquire(std::string_view key) const {
        return nome_ctx_acquire(raw_, key.data(),
                                static_cast<int32_t>(key.size()));
    }
    void release(void *thing) const { nome_ctx_release(raw_, thing); }

    /// Saying the run cannot go on -- SPEC §2.0.2's error path. Returns from the
    /// expander as usual; nome raises once this frame is gone and `expand` throws.
    void fail(std::string_view why) const {
        nome_ctx_fail(raw_, why.data(), static_cast<int32_t>(why.size()));
    }

    /// Another element expanded to COMPLETION before this one resumes (SPEC
    /// §2.0.2). Throws when the expansion would cycle, because a cycle is a
    /// REFUSAL and an outcome an embedder could mistake for an answer is worse.
    Result expand(int32_t node) const {
        nome_str st{nullptr, 0};
        int32_t has = 0, live = 0;
        int32_t code = nome_ctx_expand(raw_, node, &st, &has, &live);
        if (code < 0) throw detail::last_failure();
        Result r;
        r.outcome = static_cast<Outcome>(code);
        r.state = detail::take(st);
        r.has_state = has == 1;
        r.live = live == 1;
        return r;
    }

    /// The document being expanded. BORROWED -- see `Document::borrowed`.
    Document document() const;

private:
    nome_context *raw_;
};

/// Where an expander gets something it does not own (SPEC §2.0.2).
struct Provider {
    std::function<void *(std::string_view)> acquire;
    std::function<void(void *)> release;
};

/// Page-area geometry in LayoutUnits (1/64 CSS px).
class Medium {
public:
    Medium(int32_t inline_size, int32_t first_room, int32_t next_room,
           int32_t mode = 0, int32_t dir = 0)
        : raw_(nome_medium_new(inline_size, first_room, next_room, mode, dir)) {}
    nome_medium raw() const { return raw_; }
private:
    nome_medium raw_;
};

class Engine;

/// A pack hook's answer (D1462): NOME_PACK_DEFER, NOME_PACK_FETCH,
/// NOME_PACK_PROVIDE (with `data`, or D1488's source) or NOME_PACK_DECLINE.
struct PackDecision {
    int32_t action = NOME_PACK_DEFER;
    std::vector<uint8_t> data;
    /// D1488: a source instead of bytes -- its size and reads by offset
    /// (`read_at(offset, buf, len)` answers how many it read, 0 at the end, -1
    /// an error) -- holding the file or a ZIP of it; nome checks the size
    /// before reading a byte and reads it before the render returns.
    int64_t size = 0;
    std::function<int64_t(int64_t, uint8_t *, int64_t)> read_at;
    static PackDecision provide_source(int64_t size, std::function<int64_t(int64_t, uint8_t *, int64_t)> read_at) {
        PackDecision d;
        d.action = NOME_PACK_PROVIDE;
        d.size = size;
        d.read_at = std::move(read_at);
        return d;
    }
};

/// The pixel format a raster unit is drawn in (docs/raster-backend.md).
struct RasterFrameFormat {
    std::string sample, alpha, primaries, transfer, compositing;
    uint32_t reference_white = 203;
};
/// A device-pixel rectangle: x0, y0 inside; x1, y1 past.
struct RasterRect { int32_t x0, y0, x1, y1; };
/// A frame's changed-region hint: every pixel outside `regions` is the
/// previous frame's (id `previous`), which `dst` already holds.
struct RasterDamage {
    uint64_t previous = 0;
    std::vector<RasterRect> regions;
};
/// One raster unit to draw. `kind` is `png-page`, `filter-island`,
/// `backdrop-island`, `svg-filter-island`, `conic-island` or
/// `filter-primitive`; `tape` (`tape_size` bytes) is the raster tape v3
/// stream, valid for the call.
struct RasterUnit {
    std::string kind;
    int32_t index = -1;
    uint32_t width = 0, height = 0, dpi = 0;
    RasterFrameFormat format;
    uint64_t surface = 0, frame = 0;
    std::optional<RasterDamage> damage;
    const uint8_t *tape = nullptr;
    size_t tape_size = 0;
};
/// A resource a unit names by id: `kind` is `font`, `image`, `picture`,
/// `gradient` or `empty`; `data` (`size` bytes) is valid for the call.
struct RasterResource {
    uint64_t id = 0;
    std::string kind;
    uint32_t width = 0, height = 0, flags = 0;
    const uint8_t *data = nullptr;
    size_t size = 0;
};
/// A backend's state for one render or scene; destroying it closes it.
class RasterSession {
public:
    virtual ~RasterSession() = default;
    /// Gives the session a resource; each id is defined once.
    virtual void define(const RasterResource &resource) = 0;
    /// Draws `unit` into `dst`, `len` bytes: width * height * 4 samples in its
    /// format (u8: a byte each; u16, f16: two little-endian bytes). With a
    /// damage hint `dst` holds the previous frame; otherwise it is zeroed.
    virtual void render(const RasterUnit &unit, uint8_t *dst, size_t len) = 0;
    /// One sentence a unit: which rasteriser drew it, and why.
    virtual void notice(std::string_view) {}
};
/// A raster backend: makes the sessions that draw raster units.
class RasterBackend {
public:
    virtual ~RasterBackend() = default;
    virtual std::string name() const = 0;
    /// The raster tape words it supports, separated by spaces.
    virtual std::string capabilities() const = 0;
    /// True when a session's calls must not overlap (one thread's GPU context).
    virtual bool serial() const { return false; }
    /// Starts a session: one render, or one scene.
    virtual std::unique_ptr<RasterSession> open() = 0;
};

// --- the MediaDecoder port (VT6, SPEC-VT 4) ----------------------------------
//
// nome decodes no media: a `<video>`'s picture at media time m is the
// decoder's. A `MediaDecoder` a program writes is installed with
// `Config::media_decoder`; `open` gets the bytes the resource port loaded for
// an element's `src` and starts a `MediaSession`. What any method throws fails
// the render that needed it with `media-decoder-failed` (kind refused); the
// scene stays usable and asks again next time.

/// What a decoder knows of a source: `duration` an exact time text ("4s",
/// "1001/24000s"; "" unknown), the natural picture size (0 without video), `fps`
/// "N/D" or "", `primaries` and `transfer` colour tags ("" sRGB).
struct MediaInfo {
    std::string duration;
    uint32_t width = 0, height = 0;
    std::string fps, primaries, transfer;
    bool has_audio = false;
};
/// The picture at media `time` (the frame with the greatest presentation time
/// <= it), at about `width` x `height` in `format`; both are hints.
struct MediaRequest {
    std::string time;
    uint32_t width = 0, height = 0;
    std::string format;
};
/// A decoder's answer: `width` x `height` RGBA8 pixels in `format` ("" or "rgba8"
/// premultiplied, "rgba8-straight"), rows top to bottom, shown at `time`;
/// no `pixels` is an absent frame (the element shows its poster).
struct MediaFrame {
    std::string time;
    uint32_t width = 0, height = 0;
    std::string format;
    std::optional<std::vector<uint8_t>> pixels;
};
/// One open source; destroying it closes it, after `close()`.
class MediaSession {
public:
    virtual ~MediaSession() = default;
    virtual MediaInfo info() const = 0;
    virtual MediaFrame frame(const MediaRequest &request) = 0;
    /// Releases the source (`Scene::close` reports what it throws); nothing is called after.
    virtual void close() {}
    /// One sentence about the source.
    virtual void notice(std::string_view) {}
};
/// Opens media sources.
class MediaDecoder {
public:
    virtual ~MediaDecoder() = default;
    virtual std::string name() const = 0;
    /// Words (`video`, `audio-probe`) separated by spaces; unknown ones are ignored.
    virtual std::string capabilities() const = 0;
    virtual std::unique_ptr<MediaSession> open(const uint8_t *blob, size_t size, std::string_view url) = 0;
};

namespace detail {
/// Runs `f`, turning a throw into the callback's nonzero answer and reason.
template <class F> inline int32_t raster_guard(char *error, int32_t cap, F &&f) {
    try {
        f();
        return 0;
    } catch (const std::exception &x) {
        std::snprintf(error, static_cast<size_t>(cap), "%s", x.what());
    } catch (...) {
        std::snprintf(error, static_cast<size_t>(cap), "%s", "an exception");
    }
    return 1;
}
}  // namespace detail

class Config {
public:
    Config() : raw_(nome_config_new()) {
        if (!raw_) throw Error("nome: no config");
    }
    ~Config() { nome_config_free(raw_); }
    Config(const Config &) = delete;
    Config &operator=(const Config &) = delete;
    Config(Config &&o) noexcept : raw_(o.raw_), packs_(std::move(o.packs_)), exec_(std::move(o.exec_)),
                                raster_(std::move(o.raster_)), raster_name_(std::move(o.raster_name_)),
                                raster_caps_(std::move(o.raster_caps_)), media_(std::move(o.media_)),
                                media_name_(std::move(o.media_name_)), media_caps_(std::move(o.media_caps_)),
                                gens_(std::move(o.gens_)) { o.raw_ = nullptr; }

    Config &setting(std::string_view name, std::string_view value) {
        if (nome_config_setting(raw_, name.data(), static_cast<int32_t>(name.size()),
                                value.data(), static_cast<int32_t>(value.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    // The press's ICC profile (B13): the PDF/X output intent and the CMYK
    // that sRGB converts to, with setting("pdf-x", ...) or
    // setting("color-conversion", "cmyk").
    Config &output_intent(const std::vector<uint8_t> &profile) {
        if (nome_config_output_intent(raw_, profile.data(), static_cast<int32_t>(profile.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    Config &attach(std::string_view name, const std::vector<uint8_t> &data,
                   std::string_view mime = {}, std::string_view relationship = {},
                   std::string_view description = {}, std::string_view modified = {}) {
        if (nome_config_attach(raw_, name.data(), static_cast<int32_t>(name.size()),
                               data.data(), static_cast<int32_t>(data.size()),
                               mime.data(), static_cast<int32_t>(mime.size()),
                               relationship.data(), static_cast<int32_t>(relationship.size()),
                               description.data(), static_cast<int32_t>(description.size()),
                               modified.data(), static_cast<int32_t>(modified.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    // Registered dictionaries and resource packs (SPEC 5.3, B15; B22): a
    // refusal throws nome::Error with kin's reason and leaves the config as
    // it was. hyphenation's formats are "tex", "pat" and "dic";
    // segmentation's is "icu".
    Config &hyphenation(std::string_view tag, std::string_view format,
                        const std::vector<uint8_t> &dictionary) {
        if (nome_config_hyphenation(raw_, tag.data(), static_cast<int32_t>(tag.size()),
                                    format.data(), static_cast<int32_t>(format.size()),
                                    dictionary.data(), static_cast<int32_t>(dictionary.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    Config &segmentation(std::string_view tag, std::string_view format,
                         const std::vector<uint8_t> &words) {
        if (nome_config_segmentation(raw_, tag.data(), static_cast<int32_t>(tag.size()),
                                     format.data(), static_cast<int32_t>(format.size()),
                                     words.data(), static_cast<int32_t>(words.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    Config &pack(const std::vector<uint8_t> &pack) {
        if (nome_config_pack(raw_, pack.data(), static_cast<int32_t>(pack.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    Config &limit(std::string_view name, int32_t value) {
        if (nome_config_limit(raw_, name.data(), static_cast<int32_t>(name.size()), value) < 0)
            throw detail::last_failure();
        return *this;
    }
    /// Fixes the Entropy port -- the platform's CSPRNG by default -- to
    /// `seed`'s eight bytes, little-endian, repeated: FOR TESTS (D1415).
    Config &fixed_entropy(int64_t seed) {
        if (nome_config_fixed_entropy(raw_, seed) < 0)
            throw detail::last_failure();
        return *this;
    }

    /// WHERE A RENDER'S INDEPENDENT UNITS RUN (PP0, D1472): `fn(n, job)` calls
    /// `job(i)` once for every i in [0, n) on any threads and returns when all
    /// have returned -- e.g. TBB's `parallel_for`. nome catches each unit's
    /// failure inside `job`. The function lives here, so this config must
    /// outlive every engine built from it. An empty function is serial.
    Config &executor(std::function<void(int32_t, const std::function<void(int32_t)> &)> fn) {
        exec_ = fn ? std::make_unique<std::function<void(int32_t, const std::function<void(int32_t)> &)>>(std::move(fn)) : nullptr;
        nome_executor run = nullptr;
        if (exec_)
            run = [](void *user, int32_t n, nome_job job, void *job_ctx) {
                auto *f = static_cast<std::function<void(int32_t, const std::function<void(int32_t)> &)> *>(user);
                (*f)(n, [job, job_ctx](int32_t i) { job(job_ctx, i); });
            };
        if (nome_config_executor(raw_, run, exec_.get()) < 0)
            throw detail::last_failure();
        return *this;
    }
    /// The raster backend (docs/raster-backend.md, seam v3): a `RasterBackend`
    /// whose `open()` makes the `RasterSession` that defines resources and draws
    /// units. A call that throws fails the render (`raster-backend-failed`).
    /// The config keeps the backend alive, and so must outlive every engine
    /// built from it. A null pointer restores the built-in rasteriser.
    Config &raster_backend(std::shared_ptr<RasterBackend> backend) {
        if (!backend) {
            raster_.reset();
            if (nome_config_raster_backend(raw_, nullptr) < 0) throw detail::last_failure();
            return *this;
        }
        raster_ = std::move(backend);
        RasterBackend *b = raster_.get();
        raster_name_ = b->name();
        raster_caps_ = b->capabilities();
        nome_raster_backend t{};
        t.user = b;
        t.name = raster_name_.c_str();
        t.capabilities = raster_caps_.c_str();
        t.serial = b->serial() ? 1 : 0;
        t.open = [](void *user, void **session, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                *session = static_cast<RasterBackend *>(user)->open().release();
                if (!*session) throw std::runtime_error("open gave no session");
            });
        };
        t.define = [](void *session, const nome_raster_resource *r, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                RasterResource res{r->id, r->kind, r->width, r->height, r->flags, r->data, r->data_len};
                static_cast<RasterSession *>(session)->define(res);
            });
        };
        t.render = [](void *session, const nome_raster_unit *u, uint8_t *dst, size_t len, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                RasterUnit unit;
                unit.kind = u->kind;
                unit.index = u->index;
                unit.width = u->width;
                unit.height = u->height;
                unit.dpi = u->dpi;
                unit.format = {u->format.sample, u->format.alpha, u->format.primaries, u->format.transfer,
                               u->format.compositing, u->format.reference_white};
                unit.surface = u->surface;
                unit.frame = u->frame;
                if (u->damage_count >= 0) {
                    RasterDamage d;
                    d.previous = u->previous;
                    for (int32_t i = 0; i < u->damage_count; i++)
                        d.regions.push_back({u->damage[i].x0, u->damage[i].y0, u->damage[i].x1, u->damage[i].y1});
                    unit.damage = std::move(d);
                }
                unit.tape = u->tape;
                unit.tape_size = u->tape_len;
                static_cast<RasterSession *>(session)->render(unit, dst, len);
            });
        };
        t.notice = [](void *session, const char *text, int32_t n) {
            try { static_cast<RasterSession *>(session)->notice(std::string_view(text, static_cast<size_t>(n))); } catch (...) {}
        };
        t.close = [](void *session) {
            try { delete static_cast<RasterSession *>(session); } catch (...) {}
        };
        if (nome_config_raster_backend(raw_, &t) < 0) throw detail::last_failure();
        return *this;
    }
    /// The MediaDecoder port (VT6): what `<video>` and `<audio>` elements are
    /// opened with. The config keeps it alive, and so must outlive every
    /// engine built from it and every scene of those engines (their sessions
    /// call the decoder). A null pointer is none: posters only.
    Config &media_decoder(std::shared_ptr<MediaDecoder> decoder) {
        if (!decoder) {
            media_.reset();
            if (nome_config_media_decoder(raw_, nullptr) < 0) throw detail::last_failure();
            return *this;
        }
        media_ = std::move(decoder);
        MediaDecoder *d = media_.get();
        media_name_ = d->name();
        media_caps_ = d->capabilities();
        // One session's state: the decoder's session, and the strings and pixels
        // of its last answer, which C reads after the callback returns.
        struct Held { std::unique_ptr<MediaSession> s; MediaInfo info; MediaFrame frame; };
        nome_media_decoder t{};
        t.user = d;
        t.name = media_name_.c_str();
        t.capabilities = media_caps_.c_str();
        t.open = [](void *user, const uint8_t *blob, size_t n, const char *url, int32_t url_len, nome_media_info *info,
                    void **session, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                std::unique_ptr<Held> h(new Held);
                h->s = static_cast<MediaDecoder *>(user)->open(blob, n, std::string_view(url, static_cast<size_t>(url_len)));
                if (!h->s) throw std::runtime_error("open gave no session");
                h->info = h->s->info();
                info->duration = h->info.duration.c_str();
                info->width = h->info.width;
                info->height = h->info.height;
                info->fps = h->info.fps.c_str();
                info->primaries = h->info.primaries.c_str();
                info->transfer = h->info.transfer.c_str();
                info->has_audio = h->info.has_audio ? 1 : 0;
                *session = h.release();
            });
        };
        t.frame = [](void *session, const nome_media_request *r, nome_media_frame *out, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                Held *h = static_cast<Held *>(session);
                MediaRequest req{r->time ? r->time : "", r->width, r->height, r->format ? r->format : ""};
                h->frame = h->s->frame(req);
                out->time = h->frame.time.c_str();
                out->width = h->frame.width;
                out->height = h->frame.height;
                out->format = h->frame.format.c_str();
                out->pixels = h->frame.pixels ? (h->frame.pixels->empty() ? reinterpret_cast<const uint8_t *>("") : h->frame.pixels->data()) : nullptr;
                out->pixels_len = h->frame.pixels ? h->frame.pixels->size() : 0;
            });
        };
        t.notice = [](void *session, const char *text, int32_t n) {
            try { static_cast<Held *>(session)->s->notice(std::string_view(text, static_cast<size_t>(n))); } catch (...) {}
        };
        t.close = [](void *session, char *error, int32_t cap) -> int32_t {
            std::unique_ptr<Held> h(static_cast<Held *>(session));
            return detail::raster_guard(error, cap, [&] { h->s->close(); });
        };
        if (nome_config_media_decoder(raw_, &t) < 0) throw detail::last_failure();
        return *this;
    }
    /// `builtin-tape`: the built-in behind the port, the reference backend.
    Config &raster_builtin_tape() {
        raster_.reset();
        if (nome_config_raster_builtin_tape(raw_) < 0) throw detail::last_failure();
        return *this;
    }
    /// The stock pool at `threads` workers; 0 or 1 is serial.
    Config &threads(int32_t threads) {
        if (nome_config_threads(raw_, threads) < 0)
            throw detail::last_failure();
        return *this;
    }

    Config &files(std::string_view root, std::string_view extensions = {}) {
        if (nome_config_files(raw_,root.data(),static_cast<int32_t>(root.size()),
                              extensions.data(),static_cast<int32_t>(extensions.size())) < 0)
            throw detail::last_failure();
        return *this;
    }
    Config &http(std::string_view allow_hosts = {}, int32_t max_bytes = 0,
                 int32_t timeout_ms = 0, int32_t max_redirects = -1,
                 bool deny_private_addrs = true) {
        if (nome_config_http(raw_,allow_hosts.data(),static_cast<int32_t>(allow_hosts.size()),
                             max_bytes,timeout_ms,max_redirects,deny_private_addrs?1:0) < 0)
            throw detail::last_failure();
        return *this;
    }

    /// PACK REQUESTS (B15, D1462): emon's pack hook as closures. `hook` answers
    /// each request with a PackDecision (FETCH uses the library's curl fetcher
    /// under PacksMode AUTO); `status` and `event` see its progress (an event
    /// answering true cancels the download). The closures live here, so this
    /// config must outlive every engine built from it, as an expander's does.
    /// `cache_dir` nullptr is the `nome` command's cache, "" none. D1473:
    /// `mode | NOME_PACKS_REQUIRED` makes a request that ends without its bytes
    /// fail the render (nome::Error, `pack-required: ...`) instead of falling back.
    Config &packs(int32_t mode, std::function<PackDecision(const nome_pack_request &)> hook = {},
                  std::function<void(const nome_pack_status &)> status = {},
                  std::function<bool(const nome_pack_event &)> event = {},
                  const std::string *cache_dir = nullptr, std::string_view mirrors = {}, bool replace = false) {
        packs_ = std::make_unique<PackHandlers>(PackHandlers{std::move(hook), std::move(status), std::move(event), {}, {}});
        if (nome_config_packs(raw_, mode, cache_dir ? cache_dir->data() : nullptr,
                              cache_dir ? static_cast<int32_t>(cache_dir->size()) : 0,
                              mirrors.data(), static_cast<int32_t>(mirrors.size()), replace ? 1 : 0,
                              packs_->hook ? +[](void *user, const nome_pack_request *req, nome_pack_decision *out) {
                                  auto *h = static_cast<PackHandlers *>(user);
                                  PackDecision d = h->hook(*req);
                                  h->provided = std::move(d.data);
                                  out->action = d.action;
                                  out->data = h->provided.data();
                                  out->len = static_cast<int32_t>(h->provided.size());
                                  h->read_at = std::move(d.read_at);
                                  if (h->read_at && h->provided.empty()) {
                                      out->data = nullptr;
                                      out->size = d.size;
                                      out->source = h;
                                      out->read_at = [](void *s, int64_t at, uint8_t *buf, int64_t n) -> int64_t {
                                          try { return static_cast<PackHandlers *>(s)->read_at(at, buf, n); } catch (...) { return -1; }
                                      };
                                  }
                              } : nullptr,
                              packs_->status ? +[](void *user, const nome_pack_status *st) {
                                  static_cast<PackHandlers *>(user)->status(*st);
                              } : nullptr,
                              packs_->event ? +[](void *user, const nome_pack_event *ev) -> int32_t {
                                  return static_cast<PackHandlers *>(user)->event(*ev) ? 1 : 0;
                              } : nullptr,
                              packs_.get()) < 0)
            throw detail::last_failure();
        return *this;
    }
    /// The notes pack requests left (`pack-WHAT:ID[: DETAIL]; fallback: ...`),
    /// one a line, drained.
    std::string pack_notes() {
        nome_str n = nome_config_pack_notes(raw_);
        std::string out(n.ptr ? n.ptr : "", n.ptr ? static_cast<size_t>(n.len) : 0);
        nome_str_free(n);
        return out;
    }

    /// D1483: caps the pack cache at `bytes` (0: no cap): after a write the
    /// least recently used files go until it fits, never the one just
    /// written. Needs `packs` first.
    Config &pack_cache_limit(int64_t bytes) {
        if (nome_config_pack_cache_limit(raw_, bytes) < 0)
            throw detail::last_failure();
        return *this;
    }
    /// D1483: one line over every pack requested, by its last status:
    /// `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0
    /// unanswered`. Not drained.
    std::string pack_summary() {
        nome_str n = nome_config_pack_summary(raw_);
        std::string out(n.ptr ? n.ptr : "", n.ptr ? static_cast<size_t>(n.len) : 0);
        nome_str_free(n);
        return out;
    }
    /// D1483: the same table as a JSON snapshot (see nome.h).
    std::string pack_status_json() {
        nome_str n = nome_config_pack_status_json(raw_);
        std::string out(n.ptr ? n.ptr : "", n.ptr ? static_cast<size_t>(n.len) : 0);
        nome_str_free(n);
        return out;
    }

    Config &sheet(std::string_view css, int32_t origin) {
        nome_config_sheet(raw_, css.data(), static_cast<int32_t>(css.size()),
                          origin);
        return *this;
    }
    Config &base_url(std::string_view url) {
        nome_config_base_url(raw_, url.data(),
                             static_cast<int32_t>(url.size()));
        return *this;
    }
    Config &viewport(int32_t w, int32_t h) {
        nome_config_viewport(raw_, w, h);
        return *this;
    }

    /// The strings an expander answers (and a resolver's bytes, and a pack hook's data)
    /// are read by nome AFTER the callback returns (nome.h, MEMORY): this wrapper keeps
    /// them in storage (thread-local, or the config's own for the pack hook) that lives until that callback's next call on the
    /// thread, which is exactly what the C API asks of its callbacks.
    ///
    /// An expander for a tag, AS A CLOSURE. The `std::function` lives here, and the
    /// `void *user` the C API carries is its address -- so this config must outlive
    /// every engine built from it. That is the one ownership rule this header adds
    /// to the C API's, and it is stated rather than left to be discovered.
    ///
    /// `token` is a version (SPEC §2.0.1) and `nullptr` is NOT an empty one: no
    /// token is itself a token value, so a document recorded under one is stale
    /// under the other.
    Config &expander(std::string_view tag,
                     std::function<Answer(Context &)> f,
                     const std::string *token = nullptr) {
        fns_.push_back(std::make_unique<std::function<Answer(Context &)>>(
            std::move(f)));
        auto *slot = fns_.back().get();
        nome_config_expander(
            raw_, tag.data(), static_cast<int32_t>(tag.size()),
            [](nome_context *ctx, nome_answer *out, void *user) {
                auto *fn = static_cast<std::function<Answer(Context &)> *>(user);
                Context c(ctx);
                // THE ANSWER OUTLIVES THIS LAMBDA AND NOT THE CALL, which is what
                // this is for: `out` points at strings nome reads after this
                // returns, so they cannot be locals -- and they need not survive
                // past the next expander, because nome copies them immediately.
                //
                // AND ONE SLOT IS ENOUGH EVEN THOUGH AN EXPANDER IS RE-ENTRANT,
                // which took a mutation to establish. `ctx.expand` runs other
                // expanders on this same stack, so the obvious worry is a callee
                // overwriting what the caller has already put here. It cannot: this
                // slot is written ONCE, at the point of RETURN, after every nested
                // call has finished -- and nome copies the callee's answer before
                // the caller resumes. A version indexed by depth survived every
                // mutation, correctly, because the depth was never load-bearing.
                //
                // WHAT WOULD BREAK IT is an expander that built its answer by
                // mutating this slot in stages rather than assigning it whole. The
                // C arm's `static` buffers did exactly that and corrupted each other.
                //
                // `thread_local` AND NOT `static`, because the core is
                // single-threaded per run (SPEC §6) and two runs on two threads are
                // two answers.
                thread_local Answer held;
                held = (*fn)(c);
                const Answer &a = held;
                out->shadow = a.shadow.data();
                out->shadow_len = static_cast<int32_t>(a.shadow.size());
                out->children = a.children.data();
                out->children_len = static_cast<int32_t>(a.children.size());
                out->state = a.state.data();
                out->state_len = static_cast<int32_t>(a.state.size());
            },
            slot,
            token ? token->data() : nullptr,
            token ? static_cast<int32_t>(token->size()) : 0);
        return *this;
    }

    Config &resolver(std::string_view scheme,
                     std::function<std::pair<std::string, bool>(std::string_view)> f) {
        rs_.push_back(std::make_unique<
            std::function<std::pair<std::string, bool>(std::string_view)>>(
                std::move(f)));
        auto *slot = rs_.back().get();
        nome_config_resolver(
            raw_, scheme.data(), static_cast<int32_t>(scheme.size()),
            [](const char *url, int32_t len, int32_t *out_len,
               void *user) -> const uint8_t * {
                auto *fn = static_cast<std::function<
                    std::pair<std::string, bool>(std::string_view)> *>(user);
                thread_local std::string held;
                auto [bytes, ok] = (*fn)(std::string_view(url,
                                                          static_cast<size_t>(len)));
                if (!ok) { *out_len = 0; return nullptr; }
                held = std::move(bytes);
                *out_len = static_cast<int32_t>(held.size());
                return reinterpret_cast<const uint8_t *>(held.data());
            },
            slot);
        return *this;
    }

    Config &provider(Provider p) {
        prov_ = std::make_unique<Provider>(std::move(p));
        nome_config_provider(
            raw_,
            [](const char *key, int32_t len, void *user) -> void * {
                auto *p = static_cast<Provider *>(user);
                return p->acquire(std::string_view(key,
                                                   static_cast<size_t>(len)));
            },
            [](void *thing, void *user) {
                static_cast<Provider *>(user)->release(thing);
            },
            prov_.get());
        return *this;
    }

    /// A GENERATOR for a tag (BG3b, SPEC §2.0.5): a data-driven expander. `open`
    /// is called with the element's context and answers its `Frame` and its row
    /// source; nome pulls the source's chunks into the shadow root between the
    /// head and the tail and closes it. An exception from `open`, `next` or
    /// `close` fails the render with `generator-failed` (kind `refused`). As for
    /// `expander`, this config must outlive every engine built from it.
    using GenOpen = std::function<std::pair<Frame, std::unique_ptr<Generator>>(Context &)>;
    Config &generator(std::string_view tag, GenOpen open, GenOptions opts = {}) {
        gens_.push_back(std::make_unique<GenOpen>(std::move(open)));
        auto *slot = gens_.back().get();
        int32_t rc = nome_config_generator(
            raw_, tag.data(), static_cast<int32_t>(tag.size()),
            [](nome_context *ctx, nome_frame *frame, void **rows, void *user) -> int32_t {
                auto *fn = static_cast<GenOpen *>(user);
                try {
                    Context c(ctx);
                    auto got = (*fn)(c);
                    if (!got.second) return gen_fail("open answered no row source");
                    // THE FRAME AND EVERY CHUNK LIVE IN THE SOURCE'S HOLDER, which
                    // `close` frees: nome reads them after the callback returns.
                    auto *h = new GenHeld{std::move(got.first), std::move(got.second), {}};
                    frame->head = h->frame.head.data();
                    frame->head_len = static_cast<int32_t>(h->frame.head.size());
                    frame->tail = h->frame.tail.data();
                    frame->tail_len = static_cast<int32_t>(h->frame.tail.size());
                    frame->state = h->frame.state.data();
                    frame->state_len = static_cast<int32_t>(h->frame.state.size());
                    *rows = h;
                    return 0;
                } catch (const std::exception &e) {
                    return gen_fail(e.what());
                } catch (...) {
                    return gen_fail("open threw something that is not a std::exception");
                }
            },
            [](void *rows, int32_t want, const char **chunk, int32_t *len, void *) -> int32_t {
                auto *h = static_cast<GenHeld *>(rows);
                try {
                    auto got = h->rows->next(want);
                    if (!got) return NOME_GEN_END;
                    h->chunk = std::move(*got);
                    *chunk = h->chunk.data();
                    *len = static_cast<int32_t>(h->chunk.size());
                    return NOME_GEN_CHUNK;
                } catch (const std::exception &e) {
                    return gen_fail(e.what());
                } catch (...) {
                    return gen_fail("next threw something that is not a std::exception");
                }
            },
            [](void *rows, void *) -> int32_t {
                // CLOSE FREES THE HOLDER, and nome calls it exactly once a source.
                std::unique_ptr<GenHeld> h(static_cast<GenHeld *>(rows));
                try {
                    h->rows->close();
                    return 0;
                } catch (const std::exception &e) {
                    return gen_fail(e.what());
                } catch (...) {
                    return gen_fail("close threw something that is not a std::exception");
                }
            },
            slot,
            opts.token ? opts.token->data() : nullptr,
            opts.token ? static_cast<int32_t>(opts.token->size()) : 0,
            opts.replayable ? 1 : 0);
        if (rc < 0) throw detail::last_failure();
        return *this;
    }

    nome_config *raw() const { return raw_; }

private:
    /// One opened row source and the strings nome reads after a callback returns.
    struct GenHeld {
        Frame frame;
        std::unique_ptr<Generator> rows;
        std::string chunk;
    };
    static int32_t gen_fail(const char *why) {
        nome_gen_fail(why, static_cast<int32_t>(std::strlen(why)));
        return NOME_GEN_ERROR;
    }
    nome_config *raw_;
    struct PackHandlers {
        std::function<PackDecision(const nome_pack_request &)> hook;
        std::function<void(const nome_pack_status &)> status;
        std::function<bool(const nome_pack_event &)> event;
        std::vector<uint8_t> provided;
        std::function<int64_t(int64_t, uint8_t *, int64_t)> read_at;
    };
    std::unique_ptr<PackHandlers> packs_;
    std::unique_ptr<std::function<void(int32_t, const std::function<void(int32_t)> &)>> exec_;
    /// The raster backend, kept alive here (C holds its address).
    std::shared_ptr<RasterBackend> raster_;
    std::string raster_name_, raster_caps_;
    /// The media decoder, kept alive here (C holds its address).
    std::shared_ptr<MediaDecoder> media_;
    std::string media_name_, media_caps_;
    /// A `unique_ptr` PER EXPANDER AND NOT A `vector` OF THEM BY VALUE, because the
    /// address of each `std::function` is handed to C and must never move: a
    /// `vector<std::function>` reallocates on the second `push_back` and every
    /// address already given out is dangling. The indirection is the whole point of
    /// the type.
    ///
    /// AND THAT IS ARGUED RATHER THAN MUTATION-TESTED, because breaking it takes two
    /// edits -- the declaration and the use -- and a runner that applies one at a
    /// time cannot express it. What IS tested is that the slot handed over is the
    /// expander just registered.
    std::vector<std::unique_ptr<std::function<Answer(Context &)>>> fns_;
    std::vector<std::unique_ptr<
        std::function<std::pair<std::string, bool>(std::string_view)>>> rs_;
    std::unique_ptr<Provider> prov_;
    /// A `unique_ptr` a generator, for `fns_`' reason: C holds each address.
    std::vector<std::unique_ptr<GenOpen>> gens_;
};

/// A document. MOVE-ONLY, because two owners of one handle would free it twice --
/// and BORROWED in one case, which `borrowed` exists to say: what `ctx.document()`
/// answers is the run's own document and must not be freed.
class Document {
public:
    Document() = default;
    explicit Document(nome_document *raw, bool owned = true)
        : raw_(raw), owned_(owned) {}
    ~Document() { if (owned_ && raw_) nome_document_free(raw_); }
    Document(const Document &) = delete;
    Document &operator=(const Document &) = delete;
    Document(Document &&o) noexcept : raw_(o.raw_), owned_(o.owned_) {
        o.raw_ = nullptr;
    }
    Document &operator=(Document &&o) noexcept {
        if (this != &o) {
            if (owned_ && raw_) nome_document_free(raw_);
            raw_ = o.raw_;
            owned_ = o.owned_;
            o.raw_ = nullptr;
        }
        return *this;
    }

    static Document borrowed(nome_document *raw) {
        return Document(raw, false);
    }

    std::vector<int32_t> elements() const {
        int32_t n = 0;
        int32_t *p = nome_elements(raw_, &n);
        std::vector<int32_t> out(p, p + n);
        nome_i32s_free(p, n);
        return out;
    }

    int32_t document_element() const { return nome_document_element(raw_); }
    bool quirks() const { return nome_quirks(raw_) == 1; }
    std::string tag_name(int32_t el) const {
        return detail::take(nome_tag_name(raw_, el));
    }
    std::string attr(int32_t el, std::string_view name) const {
        return detail::take(nome_attr(raw_, el, name.data(),
                                      static_cast<int32_t>(name.size())));
    }
    std::string child_text(int32_t el) const {
        return detail::take(nome_child_text(raw_, el));
    }
    std::string shadow_text(int32_t el) const {
        return detail::take(nome_shadow_text(raw_, el));
    }
    int32_t shadow_root(int32_t el) const {
        return nome_shadow_root(raw_, el);
    }
    std::string value(int32_t el, std::string_view prop) const {
        return detail::take(nome_value(raw_, el, prop.data(),
                                       static_cast<int32_t>(prop.size())));
    }
    std::string registry_comment() const {
        return detail::take(nome_registry_comment(raw_));
    }
    int32_t expanded(int32_t el) const { return nome_expanded(raw_, el); }
    std::string expanded_state(int32_t el) const {
        return detail::take(nome_expanded_state(raw_, el));
    }
    int32_t outstanding() const { return nome_outstanding(raw_); }
    int64_t resource_bytes() const { return nome_resource_bytes(raw_); }

    nome_document *raw() const { return raw_; }

private:
    nome_document *raw_ = nullptr;
    bool owned_ = true;
};

inline Document Context::document() const {
    return Document::borrowed(nome_ctx_document(raw_));
}

/// One document's DOM, built node by node (D1467) -- what a parser you bring hands
/// the engine; `Engine::expand_tree` expands it. Nodes are int32 ids, made detached
/// and attached once with `append`; namespaces are URIs ("" is none). An XML
/// document compares names exactly in selectors and is never in quirks mode. A
/// refusal throws `nome::Error` with the builder's sentence.
class TreeBuilder {
public:
    static constexpr const char *html = "http://www.w3.org/1999/xhtml";
    static constexpr const char *svg = "http://www.w3.org/2000/svg";
    static constexpr const char *mathml = "http://www.w3.org/1998/Math/MathML";
    static constexpr const char *xlink = "http://www.w3.org/1999/xlink";
    static constexpr const char *xml_ns = "http://www.w3.org/XML/1998/namespace";
    static constexpr const char *xmlns = "http://www.w3.org/2000/xmlns/";

    explicit TreeBuilder(bool xml = false) : raw_(nome_tree_new(xml ? 1 : 0)) {
        if (!raw_) throw Error("nome: tree: no tree", "tree");
    }
    ~TreeBuilder() { nome_tree_free(raw_); }
    TreeBuilder(const TreeBuilder &) = delete;
    TreeBuilder &operator=(const TreeBuilder &) = delete;
    TreeBuilder(TreeBuilder &&o) noexcept : raw_(o.raw_) { o.raw_ = nullptr; }

    int32_t document() const { return nome_tree_document(raw_); }
    int32_t element(std::string_view ns, std::string_view name) {
        return check(nome_tree_element(live(), ns.data(), len(ns), name.data(), len(name)));
    }
    void attr(int32_t el, std::string_view ns, std::string_view name, std::string_view value) {
        check(nome_tree_attr(live(), el, ns.data(), len(ns), name.data(), len(name),
                             value.data(), len(value)));
    }
    int32_t text(std::string_view data) { return check(nome_tree_text(live(), data.data(), len(data))); }
    int32_t comment(std::string_view data) { return check(nome_tree_comment(live(), data.data(), len(data))); }
    int32_t processing_instruction(std::string_view target, std::string_view data) {
        return check(nome_tree_pi(live(), target.data(), len(target), data.data(), len(data)));
    }
    int32_t doctype(std::string_view name, std::string_view public_id = {}, std::string_view system_id = {}) {
        return check(nome_tree_doctype(live(), name.data(), len(name), public_id.data(), len(public_id),
                                       system_id.data(), len(system_id)));
    }
    void append(int32_t parent, int32_t child) { check(nome_tree_append(live(), parent, child)); }

    /// Hands the tree over; this object is empty after.
    nome_tree *release() { nome_tree *t = live(); raw_ = nullptr; return t; }

private:
    friend class Engine;
    explicit TreeBuilder(nome_tree *raw) : raw_(raw) {}
    nome_tree *live() const {
        if (!raw_) throw Error("nome: tree: this tree has been expanded; build another", "tree");
        return raw_;
    }
    static int32_t len(std::string_view s) { return static_cast<int32_t>(s.size()); }
    static int32_t check(int32_t v) {
        if (v < 0) throw detail::last_failure();
        return v;
    }
    nome_tree *raw_;
};

// --- scenes and frame sequences (VT5) --------------------------------------
//
// THE FOUR BLOCKING HOSTS' SHAPE (Go's `Scene.Frames`/`Encode`, Rust's, Java's,
// C#'s): a `Scene` from `Engine::scene`, its `diagnostics()` and `size()`,
// `frames()` with a closure, and `encode()` through an `Encoder` -- a class a
// program writes, or nome's own by name (`BuiltinEncoder("gif")`). What an
// encoder method throws is the encode's `encoder-failed` (kind refused), and
// what a `frames` closure throws is rethrown as it was, after nome has
// stopped: neither crosses the C ABI.

/// One timeline diagnostic (SPEC-VT 7).
struct Diagnostic {
    std::string name, severity, message, cue, pointer;
    int32_t line = 0, col = 0;
};
/// A sequence: `range` "A..B" (either end optional; "" the whole scene) and
/// `fps` ("" the timeline's, else 30).
struct Sequence {
    std::string range, fps;
};
/// A sequence's settings: a quality preset, output-scale, raster-dpi, ...
using Settings = std::map<std::string, std::string>;
/// What an encoder is opened with: the raster size, the exact rate "N/D",
/// the first frame's time and the duration, frame and picture counts, the
/// raster dpi, and the frame format chosen from the encoder's.
struct StreamInfo;
/// A sequence's sound (VT7), which nome mixes none of: `json` is the plan's
/// canonical JSON (rate, channels, layout, start, duration, samples, sources
/// [{source,url,file}], segments [...]), the same bytes on every host;
/// `blobs[i]` is plan source i's bytes, empty when the encoder takes no audio.
struct AudioPlan {
    std::string json;
    std::vector<std::optional<std::string>> blobs;
};
struct StreamInfo {
    uint32_t width = 0, height = 0;
    std::string fps, start, duration, format;
    int32_t frames = 0, pictures = 0, dpi = 0;
    AudioPlan audio;
};
/// One picture: sequence frames `index` .. `index + span - 1`, the first at
/// `time`; `size` bytes of RGBA8 at `pixels`, valid for the call; `damage`,
/// when set, the regions outside which it is the previous picture.
struct Picture {
    int32_t index = 0, span = 1;
    std::string time;
    uint32_t width = 0, height = 0;
    const uint8_t *pixels = nullptr;
    size_t size = 0;
    std::optional<std::vector<RasterRect>> damage;
};
/// What an encoder takes: frame format names, best first, and whether it keeps alpha.
struct EncoderCapabilities {
    std::vector<std::string> formats{"rgba8"};
    bool alpha = true;
    /// Whether it takes audio: false, and a scene with sound adds `vt-audio-dropped`
    /// (once) and the plan's `blobs` are empty.
    bool audio = false;
};
/// Where an encoder's bytes go: the caller's writer. `write` throws when the
/// writer refused them.
class Writer {
public:
    Writer(nome_write_fn fn, void *user) : fn_(fn), user_(user) {}
    void write(const uint8_t *bytes, size_t len) {
        while (len > 0) {
            int32_t n = len > 0x7fffffff ? 0x7fffffff : static_cast<int32_t>(len);
            if (fn_(user_, bytes, n) != 0) throw std::runtime_error("the writer refused the bytes");
            bytes += n;
            len -= static_cast<size_t>(n);
        }
    }
    void write(std::string_view s) { write(reinterpret_cast<const uint8_t *>(s.data()), s.size()); }
    nome_write_fn fn() const { return fn_; }
    void *user() const { return user_; }
private:
    nome_write_fn fn_;
    void *user_;
};
/// One stream: `frame` once a picture, in order, then `finish` once,
/// answering the bytes written. Destroying it closes it.
class EncoderSession {
public:
    virtual ~EncoderSession() = default;
    virtual void frame(const Picture &picture, Writer &out) = 0;
    virtual int64_t finish(Writer &out) = 0;
    /// One sentence about the stream.
    virtual void notice(std::string_view) {}
};
/// Makes a file of a frame sequence (VT-160's Encoder port).
class Encoder {
public:
    virtual ~Encoder() = default;
    virtual std::string name() const = 0;
    virtual EncoderCapabilities capabilities() const = 0;
    virtual std::unique_ptr<EncoderSession> open(const StreamInfo &info, Writer &out) = 0;
    /// nome's own table, for the built-ins; nullptr for an encoder of yours.
    virtual const nome_encoder *table() const { return nullptr; }
};

namespace detail {
inline StreamInfo stream_info(const nome_stream_info *i) {
    StreamInfo s;
    s.width = i->width; s.height = i->height;
    s.fps = i->fps ? i->fps : ""; s.start = i->start ? i->start : ""; s.duration = i->duration ? i->duration : "";
    s.format = i->format ? i->format : "";
    s.frames = i->frames; s.pictures = i->pictures; s.dpi = i->dpi;
    s.audio.json = i->audio ? i->audio : "";
    for (int32_t k = 0; k < i->audio_sources; k++) {
        const nome_audio_blob &b = i->audio_blobs[k];
        if (b.bytes) s.audio.blobs.emplace_back(std::string(reinterpret_cast<const char *>(b.bytes), b.len));
        else s.audio.blobs.emplace_back(std::nullopt);
    }
    return s;
}
inline nome_stream_info stream_info(const StreamInfo &s, std::vector<nome_audio_blob> &store) {
    nome_stream_info i{};
    i.width = s.width; i.height = s.height;
    i.fps = s.fps.c_str(); i.start = s.start.c_str(); i.duration = s.duration.c_str(); i.format = s.format.c_str();
    i.frames = s.frames; i.pictures = s.pictures; i.dpi = s.dpi;
    i.audio = s.audio.json.c_str();
    store.clear();
    for (const auto &b : s.audio.blobs)
        store.push_back(b ? nome_audio_blob{reinterpret_cast<const uint8_t *>(b->data()), b->size()} : nome_audio_blob{nullptr, 0});
    i.audio_sources = static_cast<int32_t>(store.size());
    i.audio_blobs = store.data();
    return i;
}
inline Picture picture(const nome_picture *p) {
    Picture f;
    f.index = p->index; f.span = p->span; f.time = p->time ? p->time : "";
    f.width = p->width; f.height = p->height; f.pixels = p->pixels; f.size = p->pixels_len;
    if (p->damage_count >= 0) {
        std::vector<RasterRect> d;
        for (int32_t i = 0; i < p->damage_count; i++) d.push_back({p->damage[i].x0, p->damage[i].y0, p->damage[i].x1, p->damage[i].y1});
        f.damage = std::move(d);
    }
    return f;
}
inline std::string setting_lines(const Settings &s) {
    std::string out;
    for (const auto &kv : s) { out += kv.first; out += '='; out += kv.second; out += '\n'; }
    return out;
}
inline int32_t len(const std::string &s) { return static_cast<int32_t>(s.size()); }
}  // namespace detail

/// One of nome's kin encoders: `gif`, `apng` or `png` (a PNG datastream a
/// frame). Throws kind config for a name nome does not know.
class BuiltinEncoder : public Encoder {
public:
    explicit BuiltinEncoder(std::string_view name)
        : raw_(nome_encoder_builtin(name.data(), static_cast<int32_t>(name.size()))) {
        if (!raw_) throw detail::last_failure();
    }
    ~BuiltinEncoder() override { nome_encoder_free(raw_); }
    BuiltinEncoder(const BuiltinEncoder &) = delete;
    BuiltinEncoder &operator=(const BuiltinEncoder &) = delete;
    std::string name() const override { return raw_->name; }
    EncoderCapabilities capabilities() const override {
        EncoderCapabilities c;
        c.formats.clear();
        std::string f = raw_->formats;
        for (size_t at = 0; at < f.size();) {
            size_t end = f.find_first_of(" ,", at);
            if (end == std::string::npos) end = f.size();
            if (end > at) c.formats.push_back(f.substr(at, end - at));
            at = end + 1;
        }
        c.alpha = raw_->alpha != 0;
        c.audio = raw_->audio != 0;
        return c;
    }
    std::unique_ptr<EncoderSession> open(const StreamInfo &info, Writer &out) override {
        std::vector<nome_audio_blob> store;
        nome_stream_info i = detail::stream_info(info, store);
        void *session = nullptr;
        char why[512] = {0};
        if (raw_->open(raw_->user, &i, out.fn(), out.user(), &session, why, sizeof why) != 0) throw std::runtime_error(why);
        return std::unique_ptr<EncoderSession>(new Session(raw_, session));
    }
    const nome_encoder *table() const override { return raw_; }
private:
    class Session : public EncoderSession {
    public:
        Session(const nome_encoder *t, void *s) : t_(t), s_(s) {}
        ~Session() override { if (t_->close) t_->close(s_); }
        void frame(const Picture &f, Writer &out) override {
            std::vector<nome_raster_rect> rects;
            if (f.damage) for (const auto &r : *f.damage) rects.push_back({r.x0, r.y0, r.x1, r.y1});
            nome_picture p{f.index, f.span, f.time.c_str(), f.width, f.height, f.pixels, f.size,
                           f.damage ? rects.data() : nullptr, f.damage ? static_cast<int32_t>(rects.size()) : -1};
            char why[512] = {0};
            if (t_->frame(s_, &p, out.fn(), out.user(), why, sizeof why) != 0) throw std::runtime_error(why);
        }
        int64_t finish(Writer &out) override {
            int64_t n = 0;
            char why[512] = {0};
            if (t_->finish(s_, out.fn(), out.user(), &n, why, sizeof why) != 0) throw std::runtime_error(why);
            return n;
        }
    private:
        const nome_encoder *t_;
        void *s_;
    };
    nome_encoder *raw_;
};

/// A document and its timeline, read once (`Engine::scene`). Move-only.
class Scene {
public:
    ~Scene() { nome_scene_free(raw_); }
    Scene(const Scene &) = delete;
    Scene &operator=(const Scene &) = delete;
    Scene(Scene &&o) noexcept : raw_(o.raw_) { o.raw_ = nullptr; }

    /// Every timeline diagnostic, errors first in file order.
    std::vector<Diagnostic> diagnostics() const {
        int32_t n = 0;
        nome_diagnostic *d = nome_scene_diagnostics(raw_, &n);
        std::vector<Diagnostic> out;
        for (int32_t i = 0; i < n; i++) {
            auto s = [](const nome_str &x) { return std::string(x.ptr ? x.ptr : "", x.ptr ? static_cast<size_t>(x.len) : 0); };
            out.push_back({s(d[i].name), s(d[i].severity), s(d[i].message), s(d[i].cue), s(d[i].pointer), d[i].line, d[i].col});
        }
        nome_diagnostics_free(d, n);
        return out;
    }
    /// The authored size in CSS px.
    std::pair<int32_t, int32_t> size() const {
        int32_t w = 0, h = 0;
        nome_scene_size(raw_, &w, &h);
        return {w, h};
    }
    /// Gives each picture to `each`, in order (premultiplied RGBA8). What
    /// `each` throws stops the sequence and is rethrown here.
    void frames(const Sequence &seq, const Settings &settings, const std::function<void(const Picture &)> &each) const {
        struct Ctx { const std::function<void(const Picture &)> *each; std::exception_ptr thrown; };
        Ctx ctx{&each, nullptr};
        auto trampoline = [](void *user, const nome_picture *p) -> int32_t {
            Ctx *c = static_cast<Ctx *>(user);
            try { (*c->each)(detail::picture(p)); return 0; }
            catch (...) { c->thrown = std::current_exception(); return 1; }
        };
        std::string set = detail::setting_lines(settings);
        int32_t rc = nome_scene_frames(raw_, seq.range.data(), detail::len(seq.range), seq.fps.data(), detail::len(seq.fps),
                                       set.data(), detail::len(set), trampoline, &ctx);
        if (ctx.thrown) std::rethrow_exception(ctx.thrown);
        if (rc < 0) throw detail::last_failure();
    }
    /// Renders the sequence through `enc`, its bytes handed to `write` as they
    /// are made (answer false to refuse them); answers what the encoder wrote.
    /// Any encoder failure throws nome::Error `encoder-failed`.
    int64_t encode(const Sequence &seq, const Settings &settings, Encoder &enc,
                   const std::function<bool(const uint8_t *, size_t)> &write) const {
        struct W { const std::function<bool(const uint8_t *, size_t)> *write; };
        W w{&write};
        auto put = [](void *user, const uint8_t *bytes, int32_t len) -> int32_t {
            try { return (*static_cast<W *>(user)->write)(bytes, static_cast<size_t>(len)) ? 0 : 1; }
            catch (...) { return 2; }
        };
        std::string set = detail::setting_lines(settings);
        if (const nome_encoder *t = enc.table()) {
            int64_t n = nome_scene_encode(raw_, seq.range.data(), detail::len(seq.range), seq.fps.data(), detail::len(seq.fps),
                                          set.data(), detail::len(set), t, put, &w);
            if (n < 0) throw detail::last_failure();
            return n;
        }
        struct E { Encoder *enc; std::string name, formats; };
        EncoderCapabilities caps = enc.capabilities();
        E e{&enc, enc.name(), ""};
        for (const auto &f : caps.formats) { if (!e.formats.empty()) e.formats += ' '; e.formats += f; }
        nome_encoder t{};
        t.user = &e;
        t.name = e.name.c_str();
        t.formats = e.formats.c_str();
        t.alpha = caps.alpha ? 1 : 0;
        t.audio = caps.audio ? 1 : 0;
        t.open = [](void *user, const nome_stream_info *info, nome_write_fn fn, void *wu, void **session, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                Writer out(fn, wu);
                *session = static_cast<E *>(user)->enc->open(detail::stream_info(info), out).release();
                if (!*session) throw std::runtime_error("open gave no session");
            });
        };
        t.frame = [](void *session, const nome_picture *p, nome_write_fn fn, void *wu, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                Writer out(fn, wu);
                static_cast<EncoderSession *>(session)->frame(detail::picture(p), out);
            });
        };
        t.finish = [](void *session, nome_write_fn fn, void *wu, int64_t *written, char *error, int32_t cap) -> int32_t {
            return detail::raster_guard(error, cap, [&] {
                Writer out(fn, wu);
                *written = static_cast<EncoderSession *>(session)->finish(out);
            });
        };
        t.notice = [](void *session, const char *text, int32_t n) {
            try { static_cast<EncoderSession *>(session)->notice(std::string_view(text, static_cast<size_t>(n))); } catch (...) {}
        };
        t.close = [](void *session) {
            try { delete static_cast<EncoderSession *>(session); } catch (...) {}
        };
        int64_t n = nome_scene_encode(raw_, seq.range.data(), detail::len(seq.range), seq.fps.data(), detail::len(seq.fps),
                                      set.data(), detail::len(set), &t, put, &w);
        if (n < 0) throw detail::last_failure();
        return n;
    }
    /// encode() into a std::ostream; a stream that goes bad fails the encoder.
    int64_t encode(const Sequence &seq, const Settings &settings, Encoder &enc, std::ostream &out) const {
        return encode(seq, settings, enc, [&out](const uint8_t *bytes, size_t len) {
            out.write(reinterpret_cast<const char *>(bytes), static_cast<std::streamsize>(len));
            return static_cast<bool>(out);
        });
    }
    /// The sequence's audio plan (VT7) with every source's bytes: what an
    /// encoder that takes audio is opened with. Renders no frame.
    AudioPlan audio(const Sequence &seq) const {
        nome_str *blobs = nullptr;
        int32_t n = 0;
        nome_str j = nome_scene_audio(raw_, seq.range.data(), detail::len(seq.range), seq.fps.data(), detail::len(seq.fps), &blobs, &n);
        if (!j.ptr || j.len <= 0) {  // a plan is never empty text; empty is the error
            nome_str_free(j);
            throw detail::last_failure();
        }
        AudioPlan out;
        out.json.assign(j.ptr, static_cast<size_t>(j.len));
        for (int32_t k = 0; k < n; k++) out.blobs.emplace_back(std::string(blobs[k].ptr, static_cast<size_t>(blobs[k].len)));
        nome_str_free(j);
        nome_audio_blobs_free(blobs, n);
        return out;
    }
    /// Closes the scene's media sessions (a scene made with a MediaDecoder holds
    /// one a source); it renders again after, reopening them. Throws
    /// `media-decoder-failed` when a session's `close` threw.
    void close() const {
        if (nome_scene_close(raw_) < 0) throw detail::last_failure();
    }
    nome_scene *raw() const { return raw_; }

private:
    friend class Engine;
    explicit Scene(nome_scene *raw) : raw_(raw) {}
    nome_scene *raw_;
};

class Engine {
public:
    /// THE CONFIG MUST OUTLIVE THIS, because the closures the C API was handed live
    /// there. The engine itself reads the config ONCE -- a later change to it does
    /// not reach an engine already built.
    explicit Engine(const Config &cfg) : raw_(nome_engine_new(cfg.raw())) {
        if (!raw_) throw Error("nome: no engine");
    }
    ~Engine() { nome_engine_free(raw_); }
    Engine(const Engine &) = delete;
    Engine &operator=(const Engine &) = delete;
    Engine(Engine &&o) noexcept : raw_(o.raw_) { o.raw_ = nullptr; }

    /// SPEC §8's stage 0 and stage 1. Throws with nome's own wording on a refusal
    /// or a breached limit -- which is the difference from the C API and the reason
    /// this header exists: a NULL an embedder forgot to check is a crash later.
    Document expand(std::string_view src) const {
        nome_document *d = nome_expand(raw_, src.data(),
                                       static_cast<int32_t>(src.size()));
        if (!d) throw detail::last_failure();
        return Document(d);
    }

    /// Stage 0 and stage 1 on a built tree (D1467), which this USES UP: `expand`
    /// is nome's HTML compiler and this.
    Document expand_tree(TreeBuilder &tree) const {
        nome_document *d = nome_expand_tree(raw_, tree.release());
        if (!d) throw detail::last_failure();
        return Document(d);
    }

#ifndef NOME_NO_XHTML
    /// nome's XHTML compiler (D1468) for THIS engine (D1534; Go's, Rust's,
    /// Java's and C#'s `Engine.compile`): the bytes into an XML tree for
    /// `expand_tree`, under this engine's limits -- its config's `entities`
    /// among them. Throws with the line, column and reason when they are not
    /// well-formed XML (kind `tree`), and kind `limit` past a limit.
    TreeBuilder compile_xhtml(std::string_view bytes) const {
        nome_tree *t = nome_compile_xhtml(raw_, bytes.data(), static_cast<int32_t>(bytes.size()));
        if (!t) throw detail::last_failure();
        return TreeBuilder(t);
    }
#endif

    std::vector<uint8_t> render(std::string_view source, Medium medium) const {
        int32_t n = 0;
        const uint8_t *p = nome_render(raw_, source.data(),
                                      static_cast<int32_t>(source.size()), medium.raw(), &n);
        if (!p) throw detail::last_failure();
        // Own the allocation while copying, including if vector allocation throws.
        auto free_bytes = [n](const uint8_t *b) { nome_bytes_free(b, n); };
        std::unique_ptr<const uint8_t, decltype(free_bytes)> owned(p, free_bytes);
        return std::vector<uint8_t>(p, p + n);
    }

    /// BG1a (D1623): render() with the file handed to `write` as it is made, in
    /// order -- the same bytes. `write` answers false (or throws) to stop the
    /// render, which then throws nome::Error `sink-failed`; it may have
    /// received a prefix of the file. An exception `write` throws is not
    /// carried across the C ABI: it becomes `sink-failed` too.
    void render_to(std::string_view source, Medium medium,
                   const std::function<bool(const uint8_t *, size_t)> &write) const {
        struct Ctx { const std::function<bool(const uint8_t *, size_t)> *write; };
        Ctx ctx{&write};
        auto trampoline = [](void *user, const uint8_t *bytes, int32_t len) -> int32_t {
            try {
                return (*static_cast<Ctx *>(user)->write)(bytes, static_cast<size_t>(len)) ? 0 : 1;
            } catch (...) {
                return 2;
            }
        };
        if (nome_render_to(raw_, source.data(), static_cast<int32_t>(source.size()),
                           medium.raw(), trampoline, &ctx) != 0)
            throw detail::last_failure();
    }

    /// render_to() into a std::ostream; a stream that goes bad stops the render.
    void render_to(std::string_view source, Medium medium, std::ostream &out) const {
        render_to(source, medium, [&out](const uint8_t *bytes, size_t len) {
            out.write(reinterpret_cast<const char *>(bytes), static_cast<std::streamsize>(len));
            return static_cast<bool>(out);
        });
    }

    /// Stage 2. Throws on a breached limit.
    int32_t resolve(Document &doc) const {
        int32_t n = nome_resolve(doc.raw(), raw_);
        if (n < 0) throw detail::last_failure();
        return n;
    }

    /// A scene (VT1, VT5): `source` and its timeline -- `timeline`, or the
    /// document's own when it is nullopt. A timeline with errors still makes a
    /// scene: diagnostics() says what is wrong, and its sequences throw.
    Scene scene(std::string_view source, std::optional<std::string_view> timeline = std::nullopt) const {
        nome_scene *s = nome_scene_new(raw_, source.data(), static_cast<int32_t>(source.size()),
                                       timeline ? timeline->data() : nullptr,
                                       timeline ? static_cast<int32_t>(timeline->size()) : 0);
        if (!s) throw detail::last_failure();
        return Scene(s);
    }

    /// The lazy-expansion diagnostic (BG2a, SPEC §2.0.4), asked after resolve():
    /// a line per shadow host this engine expanded -- tag name, node number and
    /// `lazy`, or `eager` and the reason. "" when none.
    std::string lazy_eligibility(Document &doc) const {
        return detail::take(nome_lazy_eligibility(doc.raw(), raw_));
    }

private:
    nome_engine *raw_;
};

} // namespace nome

#endif // NOME_HPP
