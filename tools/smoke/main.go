// Command smoke é o smoke test do gameserver no Docker: o cliente 7.72
// sintético pede a lista de personagens ao login server, entra no jogo com
// o primeiro personagem da conta, fala e sai.
//
//	SMOKE_PASSWORD=... go run ./tools/smoke -login 127.0.0.1:7171 -game 127.0.0.1:7172 -key rsa.pem -account N -char NOME
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/brunoofgod/go-tibia772/tools/client7"
)

func main() {
	loginAddr := flag.String("login", "127.0.0.1:7171", "o login server")
	gameAddr := flag.String("game", "127.0.0.1:7172", "o servidor do jogo")
	keyFile := flag.String("key", "rsa.pem", "a chave RSA do servidor (PEM)")
	acc := flag.Uint("account", 0, "a conta")
	char := flag.String("char", "", "o personagem")
	wait := flag.Duration("wait", 60*time.Second, "quanto esperar o servidor subir")
	flag.Parse()
	if err := run(*loginAddr, *gameAddr, *keyFile, uint32(*acc), os.Getenv("SMOKE_PASSWORD"), *char, *wait); err != nil {
		fmt.Fprintln(os.Stderr, "smoke:", err)
		os.Exit(1)
	}
	fmt.Println("smoke: ok")
}

func run(loginAddr, gameAddr, keyFile string, acc uint32, password, char string, wait time.Duration) error {
	key := [16]byte{2, 7, 1, 8, 2, 8, 1, 8, 2, 8, 4, 5, 9, 0, 4, 5}
	deadline := time.Now().Add(wait)
	var list []byte
	for {
		pub, err := client7.LoadPublicKey(keyFile)
		if err == nil {
			if list, err = client7.CharacterList(loginAddr, pub, key, acc, password); err == nil {
				break
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("o login server não respondeu: %w", err)
		}
		time.Sleep(time.Second)
	}
	if !bytes.Contains(list, []byte(char)) {
		return fmt.Errorf("a lista não tem %s: %q", char, list)
	}
	fmt.Printf("smoke: a lista tem %s\n", char)
	pub, _ := client7.LoadPublicKey(keyFile)
	var g *client7.Game
	var p []byte
	for {
		var err error
		if g, err = client7.Dial(gameAddr, key); err == nil {
			if err = g.Login(pub, acc, char, password); err == nil {
				if p, err = g.Wait(15*time.Second, func(p []byte) bool { _, ok := client7.FirstInitGame(p); return ok }); err == nil {
					break
				}
			}
			g.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("não entrou no jogo: %w", err)
		}
		time.Sleep(time.Second)
	}
	defer g.Close()
	id, _ := client7.FirstInitGame(p)
	fmt.Printf("smoke: %s entrou (id %d)\n", char, id)
	if err := g.Talk("smoke test"); err != nil {
		return err
	}
	if _, err := g.Wait(15*time.Second, func(p []byte) bool { return bytes.Contains(p, []byte("smoke test")) }); err != nil {
		return fmt.Errorf("a fala não voltou: %w", err)
	}
	if err := g.Send(0x14); err != nil {
		return err
	}
	select {
	case <-g.Done():
	case <-time.After(30 * time.Second):
		return fmt.Errorf("o servidor não fechou a conexão depois da saída")
	}
	return nil
}
