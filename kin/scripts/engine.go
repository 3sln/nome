package main

// Does the embedder-facing API do what SPEC §8 says?
//
// Every other gate reaches into kin directly and wires the stages itself.
// This one calls `nome.New` and `engine.Expand` the way an embedder would,
// which is the only way to find out whether the pieces compose — and the
// first two things it found were that they did not.

import (
	"fmt"
	"os"
	"strings"

	nomeapi "nome/nome"
)

func main() {
	filter, verbose := os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, got, want string) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %q\n      got  %q\n",
				name, want, got)
		}
	}

	// --- the shape SPEC 8 names
	eng := nomeapi.New(nil)
	d := eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	el := byID(d, "t")
	check("a document cascades an inline style sheet",
		d.Value(el, "color"), "red")
	// `visibility` RATHER THAN `display`, and the swap is the point: this
	// row asked for `display` and wanted `inline` until `NewConfig` began
	// carrying HTML's user-agent sheet, which declares `block` on every `p`
	// there is. The fixture had recorded the ABSENCE of that sheet as a
	// fact about initial values. `visibility` is a property the sheet does
	// not mention on a `p`, so the row asks what it meant to ask.
	check("and answers the initial value for what nothing declared",
		d.Value(el, "visibility"), "visible")

	// --- inheritance across the tree
	d = eng.Expand(`<html><head><style>body{color:blue}</style></head>` +
		`<body><div><p id=t>hi</p></div></body></html>`)
	check("an inherited property reaches down the tree",
		d.Value(byID(d, "t"), "color"), "blue")

	// --- an expander, which is the whole reason the API exists
	cfg := nomeapi.NewConfig()
	cfg.Expander("x-card", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{
			Shadow:   "<b>" + c.Attr("label") + "</b>",
			Children: "",
			State:    `{"v":1}`,
		}
	})
	eng2 := nomeapi.New(cfg)
	d = eng2.Expand(`<html><body><x-card id=t label=Hello></x-card></body></html>`)
	check("an expander is reached and sees its attributes",
		shadowText(d, byID(d, "t")), "Hello")

	// --- one that declines, which is still an expansion
	cfg2 := nomeapi.NewConfig()
	seen := 0
	cfg2.Expander("x-icon", func(c *nomeapi.Context) nomeapi.Answer {
		seen++
		return nomeapi.Answer{Declined: true}
	})
	d = nomeapi.New(cfg2).Expand(
		`<html><body><x-icon></x-icon></body></html>`)
	check("a declining expander runs exactly once",
		fmt.Sprint(seen), "1")

	// --- a user sheet, which no document names
	d = eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	d.AddSheet(eng, "p{color:green !important}", 1 /* user */)
	// The sheet arrived after the cascade ran, so it changes nothing until
	// the document is cascaded again -- which is the honest behaviour for a
	// value, and the check is here to say so rather than to hide it.
	check("a sheet added after the cascade does not retroactively apply",
		d.Value(byID(d, "t"), "color"), "red")

	// --- the bundle round trip, through the public API
	d = eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	text := d.Marshal()
	back, err := nomeapi.Unmarshal(text)
	if err != nil {
		check("a document round trips", err.Error(), "no error")
	} else {
		check("a document round trips", back.Marshal(), text)
		check("and the round trip keeps the cascade's answers",
			back.Value(byID(back, "t"), "color"), "red")
	}
	_, err = nomeapi.Unmarshal("1 2 3")
	check("a bundle this build cannot read is refused",
		fmt.Sprint(err != nil), "true")

	// --- a config is copied, so an engine does not change under an embedder
	cfg3 := nomeapi.NewConfig()
	cfg3.Expander("x-a", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>one</i>"}
	})
	eng3 := nomeapi.New(cfg3)
	// REPLACING one and ADDING one, because they fail differently: the
	// replacement is caught by `byName` being snapshotted, and the addition
	// only by the expander SLICE being copied -- which is what the registry
	// comment is built from, so an uncopied config would record an expander
	// the engine does not have.
	cfg3.Expander("x-a", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>two</i>"}
	})
	cfg3.Expander("x-b", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>bee</i>"}
	})
	d = eng3.Expand(`<html><body><x-a id=t></x-a><x-b id=u></x-b></body></html>`)
	check("an engine holds the config it was built from",
		firstText(d, byID(d, "t")), "one")
	check("and an expander added after it is not in it",
		firstText(d, byID(d, "u")), "")

	// --- the version token, which is the part a shared slice would corrupt
	cfg4 := nomeapi.NewConfig()
	cfg4.Expander("x-v", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>v</i>"}
	}, "v1")
	eng4 := nomeapi.New(cfg4)
	// REPLACING the same name in the config after the engine was built. The
	// func is shielded by the engine's own map; the TOKEN is not, and it
	// reaches the document through the registry comment -- which is what
	// SPEC 2.0.1's staleness rule compares.
	cfg4.Expander("x-v", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>v</i>"}
	}, "v2")
	d = eng4.Expand(`<html><body><x-v></x-v></body></html>`)
	check("the recorded token is the one the engine was built with",
		d.RegistryComment(), "nome:registry x-v@v1")

	total := pass + fail
	fmt.Printf("  engine: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// --- small helpers the checks share -----------------------------------------

func byID(d *nomeapi.Document, want string) int32 {
	for _, el := range d.Elements() {
		if attrOf(d, el, "id") == want {
			return el
		}
	}
	return -1
}

func attrOf(d *nomeapi.Document, el int32, name string) string {
	return d.Attr(el, name)
}

func shadowText(d *nomeapi.Document, el int32) string {
	return d.ShadowText(el)
}

func firstText(d *nomeapi.Document, el int32) string {
	return d.ChildText(el)
}
