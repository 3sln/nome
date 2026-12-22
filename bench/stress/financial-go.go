// A command-line driver for the financial checkpoint using the staged Go API.
// Usage: financial-go INPUT OUTPUT [GENERATOR_DIR]
package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	nome "github.com/3sln/nome/go"
)

type ledgerCursor struct {
	file    *os.File
	rows    *csv.Reader
	literal []string
	columns []int
}

func (c *ledgerCursor) Next(want int) (string, bool, error) {
	var out strings.Builder
	for i := 0; i < max(want, 1); i++ {
		row, err := c.rows.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false, err
		}
		for i, column := range c.columns {
			out.WriteString(c.literal[i])
			out.WriteString(html.EscapeString(row[column]))
		}
		out.WriteString(c.literal[len(c.columns)])
	}
	return out.String(), out.Len() > 0, nil
}

func (c *ledgerCursor) Close() error { return c.file.Close() }

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

func openLedger(dir, template string) (*ledgerCursor, error) {
	file, err := os.Open(filepath.Join(dir, "rows.csv"))
	if err != nil {
		return nil, err
	}
	cursor := &ledgerCursor{file: file, rows: csv.NewReader(file)}
	header, err := cursor.rows.Read()
	if err != nil {
		file.Close()
		return nil, err
	}
	index := make(map[string]int)
	for i, name := range header {
		index[name] = i
	}
	cursor.literal = placeholder.Split(template, -1)
	for _, match := range placeholder.FindAllStringSubmatch(template, -1) {
		column, ok := index[match[1]]
		if !ok {
			file.Close()
			return nil, fmt.Errorf("row template references unknown column %q", match[1])
		}
		cursor.columns = append(cursor.columns, column)
	}
	return cursor, nil
}

func run(input, output, fixture string) error {
	source, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	config := nome.NewConfig()
	if fixture != "" {
		frame, err := os.ReadFile(filepath.Join(fixture, "frame.html"))
		if err != nil {
			return err
		}
		template, err := os.ReadFile(filepath.Join(fixture, "row.html"))
		if err != nil {
			return err
		}
		head, tail, ok := strings.Cut(string(frame), "<!--rows-->")
		if !ok {
			return fmt.Errorf("frame has no insertion marker")
		}
		config.Generator("x-ledger", func(*nome.Context) (nome.Frame, nome.Generator, error) {
			cursor, err := openLedger(fixture, string(template))
			return nome.Frame{Head: head, Tail: tail}, cursor, err
		}, nome.GenOptions{Replayable: true})
	}
	engine, err := nome.New(config)
	if err != nil {
		return err
	}
	document, err := engine.Expand(string(source))
	if err != nil {
		return err
	}
	if _, err := document.Resolve(engine); err != nil {
		return err
	}
	projection, err := engine.Project(document, nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64})
	if err != nil {
		return err
	}
	file, err := os.Create(output)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := bufio.NewWriterSize(file, 1<<20)
	if err := engine.EmitTo(writer, projection, document); err != nil {
		return err
	}
	return writer.Flush()
}

func main() {
	// This process owns one large ledger. Bound the collector's headroom
	// here so embedding applications retain control of their own GC.
	if _, configured := os.LookupEnv("GOGC"); !configured {
		debug.SetGCPercent(20)
	}
	log.SetFlags(0)
	if len(os.Args) < 3 || len(os.Args) > 4 {
		log.Fatal("usage: financial-go INPUT OUTPUT [GENERATOR_DIR]")
	}
	var fixture string
	if len(os.Args) == 4 {
		fixture = os.Args[3]
	}
	if err := run(os.Args[1], os.Args[2], fixture); err != nil {
		log.Fatal(err)
	}
}
