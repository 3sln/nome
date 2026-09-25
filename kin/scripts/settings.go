// The Go arm of the settings scenario. See `kin/scripts/settings`.
package main

import (
	"fmt"
	"os"
	"strings"

	"nome/settings"
)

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
