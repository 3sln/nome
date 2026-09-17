// The Go arm of the resource-registry scenario. See `kin/scripts/resources`.
package main

import (
	"fmt"
	"nome/resources"
	"os"
	"strings"
)

func table(url string) resources.Outcome {
	switch url {
	case "org://docs/a/b/d.txt":
		return resources.Outcome{Kind: resources.Found, Bytes: []byte("delta")}
	case "org://docs/a/e.txt":
		return resources.Outcome{Kind: resources.Found, Bytes: []byte("eps")}
	case "test:denied":
		return resources.Outcome{Kind: resources.Denied, Message: "policy"}
	case "test:gone":
		return resources.Outcome{Kind: resources.Absent}
	case "test:boom":
		return resources.Outcome{Kind: resources.Failed, Message: "boom"}
	}
	return resources.Outcome{Kind: resources.Absent}
}

func main() {
	fixture := os.Args[1]
	r := resources.New("org://docs/a/b/c")
	var acc []string
	step := func(ref string) {
		o := r.Get(ref)
		acc = append(acc, fmt.Sprintf("%d:%d", o.Kind, o.Len()))
	}

	step("d.txt")

	r.Resolver("org", table)
	step("d.txt")
	step("../e.txt")
	step("d.txt")

	r.Resolver("test", table)
	step("test:denied")
	step("test:gone")
	step("test:boom")
	step("test:denied")

	step("data:,X")
	step("data:;base64,W")

	step("https://example.com/")
	step("http://[bad")

	r.Resolver("file", func(u string) resources.Outcome {
		p := strings.TrimPrefix(strings.TrimPrefix(u, "file://"), "file:")
		b, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				return resources.Outcome{Kind: resources.Absent}
			}
			return resources.Outcome{Kind: resources.Failed, Message: err.Error()}
		}
		return resources.Outcome{Kind: resources.Found, Bytes: b}
	})
	step("file://" + fixture)

	acc = append(acc, fmt.Sprintf("calls:%d", r.Calls))
	fmt.Println(strings.Join(acc, " "))
}
