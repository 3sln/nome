// The Go arm of the settings scenario. See `kin/scripts/settings`.
package main

import (
	"fmt"
	"os"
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
		nome.New(cfg)
		fmt.Println(settings.SkClaim())
	case strings.HasPrefix(arg, "bad-spelling-"):
		// AND AN UNKNOWN SPELLING IS A NAMED ERROR, for the reason
		// `setting-refused` gives.
		rest := strings.TrimPrefix(arg, "bad-spelling-")
		eq := strings.Index(rest, "=")
		name, value := rest[:eq], rest[eq+1:]
		fmt.Println(caught(func() {
			cfg := nome.NewConfig()
			cfg.Setting(name, value)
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
