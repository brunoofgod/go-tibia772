package main

import (
	"errors"
	"flag"
	"io"
	"os"

	"github.com/brunoofgod/go-tibia772/cmd/gameserver/initworld"
)

// O comando que monta o mundo a partir do tarball original (specs/07-runtime.md,
// 5.7). As senhas vêm do ambiente, nunca da linha de comando.
//
//	GAMESERVER_PASSWORD=... gameserver init -tarball F [-dump F] -world DIR
func runInit(args []string, out io.Writer) error {
	o := initworld.Options{Password: os.Getenv("GAMESERVER_PASSWORD"), Stdout: out}
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.Tarball, "tarball", "tibia-game.tarball.tar.gz", "o tarball original")
	fs.StringVar(&o.Dump, "dump", "realots-schema-inc-players.sql", "o dump das contas (opcional)")
	fs.StringVar(&o.World, "world", "/game", "o diretório do mundo")
	fs.StringVar(&o.PublicIP, "public-ip", "127.0.0.1", "o IP que o login server anuncia")
	port := fs.Uint("game-port", 7172, "a porta do jogo")
	account := fs.Uint("account", 111111, "a conta inicial (sem o dump)")
	fs.StringVar(&o.Character, "char", "Tibia Player", "o personagem inicial (sem o dump)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *port == 0 || *port > 65535 {
		return errors.New("porta do jogo inválida")
	}
	o.GamePort, o.Account = uint16(*port), uint32(*account)
	return initworld.Run(o)
}
