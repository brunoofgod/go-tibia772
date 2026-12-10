// Command gameserver é o composition root do servidor: lê a configuração,
// monta os adapters de cada módulo (game, session, network), injeta as
// dependências e sobe o game loop (o pacote serve).
//
// Fica fora das camadas da Clean Architecture (não é checado pelo
// go-cleanarch) e é o único lugar que pode importar todos os módulos.
//
//	gameserver [-world DIR] [-db F] [-key F] [-login :7171] [-bind ADDR] [-motd T]
//	           [-example -public-ip A.B.C.D -example-account N -example-chars "A,B"]
//	gameserver account ...   (o comando de contas, ver account.go)
//
// A senha da conta de exemplo vem da variável GAMESERVER_EXAMPLE_PASSWORD
// (nunca de uma flag, que fica no histórico do shell).
//
// origin: main @main.c
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/brunoofgod/go-tibia772/cmd/gameserver/serve"
)

const version = "1.0.0"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "account" {
		if err := runAccount(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "init" {
		if err := runInit(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	var o serve.Options
	flag.StringVar(&o.World, "world", ".", "o diretório do mundo (o que tem o .tibia)")
	flag.StringVar(&o.DB, "db", "", "o banco de contas (padrão: <world>/save/accounts.db)")
	flag.StringVar(&o.KeyFile, "key", "", "a chave RSA em PEM (padrão: <world>/save/rsa.pem; gerada se não existe)")
	flag.StringVar(&o.LoginAddr, "login", ":7171", "onde o login server escuta")
	flag.StringVar(&o.Bind, "bind", "", "onde o jogo escuta (padrão: o IP do mundo)")
	flag.StringVar(&o.MOTD, "motd", "Welcome to Tibia.", "a mensagem do dia")
	flag.BoolVar(&o.Example, "example", false, "num banco sem o mundo, cria o mundo e a conta de exemplo")
	flag.StringVar(&o.PublicIP, "public-ip", "127.0.0.1", "o IP que o login server anuncia (com -example)")
	flag.BoolVar(&o.CleanPID, "clean-pid", false, "apaga o game.pid que sobrou de uma queda com o mesmo PID (container)")
	example := flag.Uint("example-account", 0, "o número da conta de exemplo (com -example)")
	chars := flag.String("example-chars", "", "os personagens da conta de exemplo, separados por vírgula")
	showVersion := flag.Bool("version", false, "mostra a versão e sai")
	flag.Parse()
	if *showVersion {
		fmt.Println("tibia-go gameserver", version)
		return
	}
	if o.Example && *example != 0 {
		o.ExampleAccount = uint32(*example)
		o.ExamplePassword = os.Getenv("GAMESERVER_EXAMPLE_PASSWORD")
		for _, c := range strings.Split(*chars, ",") {
			if c = strings.TrimSpace(c); c != "" {
				o.ExampleChars = append(o.ExampleChars, c)
			}
		}
	}
	s, err := serve.Start(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(int(s.Run(flag.Args())))
}
