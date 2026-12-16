package main

import (
	"encoding/csv"
	"html"
	"io"
	"log"
	"os"
	"strings"

	nome "github.com/3sln/nome/go"
)

type ledger struct {
	file *os.File
	rows *csv.Reader
}

func openLedger() (*ledger, error) {
	file, err := os.Open("ledger.tsv")
	if err != nil {
		return nil, err
	}
	rows := csv.NewReader(file)
	rows.Comma = '\t'
	if _, err := rows.Read(); err != nil { // skip the column names
		file.Close()
		return nil, err
	}
	return &ledger{file, rows}, nil
}

func (l *ledger) Next(want int) (string, bool, error) {
	var chunk strings.Builder
	for i := 0; i < max(want, 1); i++ {
		fields, err := l.rows.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false, err
		}
		chunk.WriteString("<tr>")
		for _, field := range fields {
			chunk.WriteString("<td>" + html.EscapeString(field) + "</td>")
		}
		chunk.WriteString("</tr>\n")
	}
	return chunk.String(), chunk.Len() != 0, nil
}

func (l *ledger) Close() error { return l.file.Close() }

func run() error {
	source, err := os.ReadFile("index.html")
	if err != nil {
		return err
	}
	markup, err := os.ReadFile("frame.html")
	if err != nil {
		return err
	}
	head, tail, ok := strings.Cut(string(markup), "<!--rows-->")
	if !ok {
		return io.ErrUnexpectedEOF
	}
	cfg := nome.NewConfig()
	cfg.Generator("x-ledger", func(*nome.Context) (nome.Frame, nome.Generator, error) {
		rows, err := openLedger()
		return nome.Frame{Head: head, Tail: tail}, rows, err
	}, nome.GenOptions{})
	engine, err := nome.New(cfg)
	if err != nil {
		return err
	}
	medium := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
	pdf, err := engine.Render(string(source), medium)
	if err != nil {
		return err
	}
	return os.WriteFile("out.pdf", pdf, 0600)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
