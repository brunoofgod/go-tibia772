// Command gameserver é o composition root do servidor: lê a configuração,
// monta os adapters de cada módulo (game, session, network), injeta as
// dependências e sobe o game loop.
//
// Fica fora das camadas da Clean Architecture (não é checado pelo
// go-cleanarch) e é o único lugar que pode importar todos os módulos.
//
// origin: main @main.c (a mapear em specs/inventory/tracking.csv)
package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "0.0.0-skeleton"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "account" {
		if err := runAccount(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	configPath := flag.String("config", ".tibia", "arquivo de configuração no formato .tibia")
	showVersion := flag.Bool("version", false, "mostra a versão e sai")
	flag.Parse()

	if *showVersion {
		fmt.Println("tibia-go gameserver", version)
		return
	}

	fmt.Fprintf(os.Stderr, "tibia-go %s: esqueleto da Fase 0, nada implementado ainda (config=%s)\n", version, *configPath)
	os.Exit(2)
}
