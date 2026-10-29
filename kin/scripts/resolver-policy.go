package main

import (
	"fmt"
	"nome/resources"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	data, e := os.ReadFile(os.Getenv("NOME_STOCK_CASES"))
	if e != nil {
		panic(e)
	}
	var acc []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		row := strings.Split(line, "\t")
		mode, u := row[0], row[1]
		r := resources.New("")
		if mode == "files" || mode == "rootpin" || mode == "files-empty" {
			root := os.Getenv("NOME_STOCK_ROOT")
			factoryRoot := root
			if mode == "files-empty" {
				factoryRoot = ""
			}
			if mode == "rootpin" {
				factoryRoot = root + "-alias"
				os.Remove(factoryRoot)
				if err := os.Symlink(root, factoryRoot); err != nil {
					panic(err)
				}
			}
			r.Resolver("file", resources.Files(factoryRoot, resources.FileOptions{Extensions: []string{".txt"}}))
			if mode == "rootpin" {
				if r.Get("file://"+root+"/ok.txt").Kind != resources.Found {
					panic("prime root")
				}
				os.Remove(factoryRoot)
				if err := os.Symlink(filepath.Join(filepath.Dir(root), "outside"), factoryRoot); err != nil {
					panic(err)
				}
			}
		} else if mode != "none" {
			deny := mode == "protected"
			redirects := int32(2)
			opts := &resources.HTTPOptions{MaxBytes: 16, Timeout: 2000, MaxRedirects: &redirects, DenyPrivateAddrs: &deny}
			if mode == "protected" {
				opts.DenyPrivateAddrs = nil
			}
			if mode == "slow" {
				opts.Timeout = 100
			}
			if mode == "zero" {
				redirects = 0
			}
			if mode == "empty-host" {
				opts.AllowHosts = []string{""}
			}
			if mode == "allow" {
				opts.AllowHosts = []string{"127.0.0.1", "localhost"}
			}
			r.Resolver("http", resources.HTTP(opts))
		}
		o := r.Get(u)
		again := r.Get(u)
		if again.Kind != o.Kind || string(again.Bytes) != string(o.Bytes) {
			panic("cache changed")
		}
		message := o.Message
		if o.Kind == 4 {
			message = ""
		}
		acc = append(acc, fmt.Sprintf("%d:%d:%s:%d", o.Kind, o.Len(), message, r.Calls))
	}
	fmt.Println(strings.Join(acc, " "))
}
