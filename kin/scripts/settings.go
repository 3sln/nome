// The Go arm of the settings scenario. See `kin/scripts/settings`.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"nome/nome"
	"nome/settings"
)

// THE EMBEDDER'S SPELLINGS, as a list four languages print identically -- which is
// four languages agreeing about a table none of them owns. D809.
var said = [][2]string{
	{"conformance", "PDF/A-1a"},
	{"conformance", "PDF/A-2a"},
	{"conformance", "PDF/A-3u"},
	{"conformance", "none"},
	{"pdf-ua", "yes"},
	{"pdf-ua", "no"},
	{"duplex", "simplex"},
	{"duplex", "flip-short-edge"},
	{"duplex", "flip-long-edge"},
	{"imposition", "cut"},
	{"imposition", "fold"},
	{"extensions", "on"},
	{"extensions", "off"},
	{"n-up", "1"},
	{"n-up", "4"},
	{"n-up", "64"},
 {"font-sources", "bundled"},
	{"forms", "static"},
	{"forms", "interactive"},
	{"output-format", "png"},
	{"output-format", "svg"},
	{"raster-dpi", "192"},
	{"filter-dpi", "150"},
	{"svg-text", "outline"},
	{"prince-compat", "on"},
	{"eager-window-pages", "0"},
	{"time", "2.5s"},
	{"quality", "master"},
	{"quality", "thumbnail"},
}

func caught(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		} else {
			msg = "no refusal"
		}
	}()
	f()
	return
}

func kindOf(s string) int32 {
	switch s {
	case "extensions":
		return settings.SkExtensions()
	case "profile-part":
		return settings.SkProfilePart()
	case "profile-level":
		return settings.SkProfileLevel()
	case "profile-ua":
		return settings.SkProfileUa()
	case "impose-mode":
		return settings.SkMode()
	case "impose-up":
		return settings.SkUp()
	case "font-sources": return settings.SkFontSources()
	case "forms":
		return settings.SkForms()
	case "output-format":
		return settings.SkOutputFormat()
	case "raster-dpi":
		return settings.SkRasterDpi()
	case "filter-dpi":
		return settings.SkFilterDpi()
	case "eager-window-pages":
		return settings.SkEagerWindowPages()
	case "scene":
		return settings.SkScene()
	case "quality":
		return settings.SkQuality()
	case "svg-text":
		return settings.SkSvgText()
	case "prince-compat":
		return settings.SkPrinceCompat()
	case "duplex":
		return settings.SkDuplex()
	}
	return -1
}

func main() {
	arg := os.Args[1]
	switch {
	case arg == "extensions-on":
		fmt.Println(settings.SkExtensionsOn())
	case arg == "claim":
		fmt.Println(settings.SkClaim())
	case arg == "spellings":
		var out []string
		for _, sv := range said {
			cfg := nome.NewConfig()
			cfg = cfg.Setting(sv[0], sv[1])
			// EVERY KIND AND NOT JUST THE ONE SET, because a spelling that wrote
			// the right number into the WRONG kind would otherwise read correctly.
			var parts []string
			for k := int32(0); k < settings.SkKinds(); k++ {
				parts = append(parts, fmt.Sprint(cfg.SettingOf(k)))
			}
			out = append(out, sv[1]+"="+strings.Join(parts, ","))
		}
		fmt.Println(strings.Join(out, " "))
	case arg == "installed":
		// AN EMBEDDER'S SPELLING, READ THE WAY KIN READS IT -- see the Rust arm's
		// note. `SkClaim` goes through the port, so building an engine must put
		// the config's settings where the port can see them.
		cfg := nome.NewConfig()
		cfg = cfg.Setting("conformance", "PDF/A-3u")
		cfg = cfg.Setting("pdf-ua", "yes")
		// D1499: through an engine call -- see the Rust arm.
		pdf := string(mustNome(mustNome(nome.New(cfg)).Render("<!doctype html><html lang=en><head><title>Claim</title></head><body><p>x</p></body></html>", nome.Medium{Inline: 51200, FirstRoom: 64000, NextRoom: 64000})))
		if strings.Contains(pdf, "pdfaid:part>3<") && strings.Contains(pdf, "pdfaid:conformance>U<") && strings.Contains(pdf, "pdfuaid:part>1<") {
			fmt.Println("claim:3U+UA1")
		} else {
			fmt.Println("claim:missing")
		}
	case arg == "job-pdf":
		// D1300: the job's non-numeric inputs reach the writer alike in four
		// hosts -- encryption, permissions, object streams, an attachment, and
		// Factur-X under PDF/A-3 -- as the same bytes (NOME_FIXED_ENTROPY,
		// which this driver turns into the config's fixed entropy: D1415).
		src := "<!doctype html><html lang=en><head><title>Job</title><meta name=\"dcterms.modified\" content=\"2025-01-31T09:30:00Z\"><style>@page{size:300px 200px;margin:20px}body{font:12px sans-serif}</style></head><body><p>Invoice total 100 EUR</p></body></html>"
		m := nome.Medium{Inline: 51200, FirstRoom: 64000, NextRoom: 64000}
		fnv := func(b []byte) string {
			h := uint32(2166136261)
			for _, c := range b {
				h ^= uint32(c)
				h *= 16777619
			}
			return fmt.Sprintf("%d:%d", len(b), h)
		}
		enc := nome.NewConfig().Setting("encryption", "aes-256").Setting("user-password", "u").
			Setting("owner-password", "o").Setting("permissions", "print,copy").Setting("object-streams", "on").
			Attach(nome.Attachment{Name: "data.csv", Data: []byte("a,b\n1,2\n"), MIME: "text/csv", Relationship: "Data", Description: "Export"})
		fx := nome.NewConfig().Setting("conformance", "PDF/A-3b").Setting("factur-x", "EN 16931").
			Attach(nome.Attachment{Name: "factur-x.xml", Data: []byte("<x/>"), MIME: "text/xml", Relationship: "Alternative",
				Description: "Invoice", Modified: "2025-01-31T09:30:00Z"})
		if v, ok := os.LookupEnv("NOME_FIXED_ENTROPY"); ok {
			seed, _ := strconv.ParseInt(v, 10, 64)
			enc.FixedEntropy(seed)
			fx.FixedEntropy(seed)
		}
		fmt.Println(fnv(mustNome(mustNome(nome.New(enc)).Render(src, m))), fnv(mustNome(mustNome(nome.New(fx)).Render(src, m))))
	case arg == "two-engines":
		// D1415: THE ENTROPY IS THE ENGINE'S, NOT THE PROCESS'S. Two engines
		// in one process with two fixed sources print two files, each the
		// same file twice; two with the default CSPRNG print two files too.
		src := "<!doctype html><html><head><style>@page{size:300px 200px;margin:20px}</style></head><body><p>Secret</p></body></html>"
		m := nome.Medium{Inline: 51200, FirstRoom: 64000, NextRoom: 64000}
		enc := func() *nome.Config {
			return nome.NewConfig().Setting("encryption", "aes-256").Setting("user-password", "u")
		}
		a, b := mustNome(nome.New(enc().FixedEntropy(1))), mustNome(nome.New(enc().FixedEntropy(2)))
		a1, b1, a2 := mustNome(a.Render(src, m)), mustNome(b.Render(src, m)), mustNome(a.Render(src, m))
		r1, r2 := mustNome(mustNome(nome.New(enc())).Render(src, m)), mustNome(mustNome(nome.New(enc())).Render(src, m))
		fmt.Println(fnvOf(a1), fnvOf(b1), string(a1) == string(a2), string(a1) != string(b1), string(r1) != string(r2))
	case arg == "bad-attach":
		fmt.Println(caught(func() {
			// D1484: a setter's refusal is the config's error, New's.
			mustNome(nome.New(nome.NewConfig().Attach(nome.Attachment{Name: "a.txt", Relationship: "Other"})))
		}))
	case strings.HasPrefix(arg, "bad-spelling-"):
		// AND AN UNKNOWN SPELLING IS A NAMED ERROR, for the reason
		// `setting-refused` gives.
		rest := strings.TrimPrefix(arg, "bad-spelling-")
		eq := strings.Index(rest, "=")
		name, value := rest[:eq], rest[eq+1:]
		fmt.Println(caught(func() {
			cfg := nome.NewConfig()
			cfg.Setting(name, value)
			mustNome(nome.New(cfg))
		}))
	case arg == "ranges":
		var b strings.Builder
		for k := int32(0); k < settings.SkKinds(); k++ {
			if k > 0 {
				b.WriteString(" ")
			}
			fmt.Fprintf(&b, "%d..%d", settings.SkLeast(k), settings.SkMost(k))
		}
		fmt.Println(b.String())
	case strings.HasPrefix(arg, "bad-"):
		k := kindOf(strings.TrimPrefix(arg, "bad-"))
		fmt.Println(caught(func() { settings.SkOf(k) }))
	default:
		fmt.Println(settings.SkOf(kindOf(arg)))
	}
}

// fnvOf is the job-pdf arm's FNV-1a over a file, with its length.
func fnvOf(b []byte) string {
	h := uint32(2166136261)
	for _, c := range b {
		h ^= uint32(c)
		h *= 16777619
	}
	return fmt.Sprintf("%d:%d", len(b), h)
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
