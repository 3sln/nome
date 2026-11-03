package main

import (
    "os"
    nome "github.com/3sln/nome/go"
)

func main() {
    source, err := os.ReadFile("invoice.html")
    if err != nil { panic(err) }
    engine := nome.New(nome.NewConfig())
    medium := nome.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}
    pdf := engine.Render(string(source), medium)
    if err := os.WriteFile("out.pdf", pdf, 0600); err != nil { panic(err) }
}
