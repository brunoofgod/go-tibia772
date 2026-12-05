// Command synthworld gera o mundo sintético que o gameserver carrega nos
// testes e no Docker (specs/07-runtime.md, seção 5.6): o .tibia, dat/,
// map/, mon/ e npc/, sem nenhum dado original.
//
//	go run ./tools/synthworld -out test/fixtures/world
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	out := flag.String("out", "test/fixtures/world", "diretório do mundo")
	flag.Parse()
	if err := Generate(*out); err != nil {
		fmt.Fprintln(os.Stderr, "synthworld:", err)
		os.Exit(1)
	}
}
