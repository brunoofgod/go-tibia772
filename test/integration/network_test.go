package integration

import (
	"bytes"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/dispatch"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/loginlink"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/sessionlink"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/session/application/login"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/protocol"
	"github.com/brunoofgod/go-tibia772/tools/client7"
)

// o realm é o jogo que a rede pede
var _ dispatch.Game = realm.NetGame{}

var gameKey = [16]byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 11, 12, 13, 14, 15, 16}

// O cliente sintético do login server até sair do jogo (R8): a lista de
// personagens pela porta 7171; no servidor do jogo de verdade, a porta
// TCP, as threads da comunicação com os sinais do posix, o login com RSA,
// o QueryManager embutido pelo pool, a entrada no jogo pelo ReceiveData,
// e depois os comandos cifrados: andar, falar, a entrada por outra
// conexão (TakeOver) e sair. O laço roda com a hora falsa, desacelerado
// enquanto o cliente joga.
func TestNetworkGameSession(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	if err := os.WriteFile(filepath.Join(root, "dat", "monster.db"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	k, err := rsa.GenerateKey(cryptorand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var priv crypto.RSAPrivateKey
	priv.Init(k.Primes[0].String(), k.Primes[1].String())

	l := newLoop(t, root, time.Date(2026, 12, 7, 8, 57, 0, 0, synthZone))
	r := l.r
	r.Kernel = posix.New()
	b := r.QM
	n := &dispatch.Network{Game: r.NetGame(), K: r.Kernel, Threads: &r.Threads, Key: &priv,
		QM: &sessionlink.Link{Config: b.Config, Env: b.Env, OS: b.OS}, PortOverride: true, Port: 0}
	r.Net = n
	// o login server embutido, com a mesma chave e o mesmo banco
	ls := &loginlink.Server{Login: &protocol.LoginServer{Service: &login.Service{Store: l.st, MOTD: "Synthetica.", MOTDNumber: 1,
		Now: func() int64 { return 5_000_000 }}}, Key: &priv, Timeout: 5 * time.Second}
	lsAddr, err := ls.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ls.Close() })

	var busy atomic.Bool
	busy.Store(true)
	l.each = func() {
		if busy.Load() {
			time.Sleep(time.Millisecond) // o jogo espera o cliente em tempo real
		}
	}
	var (
		fails      []string
		moved      bool
		heard      bool
		logoutDone bool
		tookOver   bool
	)
	fail := func(f string, a ...any) { fails = append(fails, fmt.Sprintf(f, a...)) }
	const wait = 10 * time.Second
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		defer busy.Store(false)
		deadline := time.Now().Add(20 * time.Second)
		for n.Addr() == "" || !r.SHM.GameRunning() || r.SHM.GameStarting() {
			if time.Now().After(deadline) {
				fail("o servidor não abriu a porta")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		// a lista de personagens do login server
		if list, err := client7.CharacterList(lsAddr.String(), &k.PublicKey, gameKey, 111111, "synthpw"); !bytes.Contains(list, []byte("Amy Synth")) {
			fail("a lista de personagens não tem a Amy: %q %v", list, err)
			return
		}
		addr := strings.Replace(n.Addr(), "[::]", "127.0.0.1", 1)
		cl, err := client7.Dial(addr, gameKey)
		if err != nil {
			fail("%v", err)
			return
		}
		defer cl.Close()
		// o nome em minúsculas: o QueryManager o devolve como está no banco
		_ = cl.Login(&k.PublicKey, 111111, "amy synth", "synthpw")
		// o começo do jogo: 0x0a com o ID do personagem
		p, err := cl.Wait(wait, func(p []byte) bool { _, ok := client7.FirstInitGame(p); return ok })
		amyID, _ := client7.FirstInitGame(p)
		if err != nil || amyID == 0 {
			fail("sem o 0x0a: %v %v %q", err, cl.Kinds(), cl.Got())
			return
		}
		// um passo para o leste (o comando 102) e o movimento da criatura
		_ = cl.Send(102)
		_, err = cl.Wait(wait, func(p []byte) bool { return len(p) > 0 && p[0] == 0x6d })
		moved = err == nil
		// a fala (o comando 0x96, modo 1) volta para quem fala
		say := "hello network"
		_ = cl.Talk(say)
		_, err = cl.Wait(wait, func(p []byte) bool { return len(p) > 0 && p[0] == 0xaa && bytes.Contains(p, []byte(say)) })
		heard = err == nil
		// a Amy entra de novo por outra conexão: ela assume o personagem
		// (TakeOver), e a conexão antiga cai. O 0x0a vem no meio do quadro,
		// depois dos pacotes do StopAttack e dos canais.
		cl2, err := client7.Dial(addr, gameKey)
		if err != nil {
			fail("%v", err)
			return
		}
		defer cl2.Close()
		_ = cl2.Login(&k.PublicKey, 111111, "Amy Synth", "synthpw")
		if _, err := cl2.Wait(wait, client7.InitGame(amyID)); err != nil {
			fail("a conexão nova não assumiu a Amy: %v", err)
			return
		}
		select {
		case <-cl.Done():
			tookOver = true
		case <-time.After(wait):
		}
		// sair: o comando 0x14; o servidor fecha a conexão
		_ = cl2.Send(0x14)
		select {
		case <-cl2.Done():
			logoutDone = true
		case <-time.After(15 * time.Second):
		}
	}()
	l.run(t)
	<-clientDone
	if len(fails) != 0 {
		t.Fatal(strings.Join(fails, "\n"))
	}
	if !moved || !heard || !tookOver || !logoutDone {
		t.Fatalf("andou %v, ouviu %v, a conexão antiga caiu %v, saiu %v", moved, heard, tookOver, logoutDone)
	}
	s := l.out.String()
	if !strings.Contains(s, "Spieler Amy Synth loggt ein an Socket") {
		t.Fatalf("o game.log não tem a entrada da Amy:\n%s", s)
	}
	// a saída chegou ao jogo: o único erro é a cidade do templo sintético
	// no LogoutOrder
	e := l.errorLog(t)
	if len(e) != 1 || !strings.Contains(e[0], "LogoutOrder: Unbekannte Startkoordinate [32020,32020,7] bei Spieler Amy Synth.") {
		t.Fatalf("erros: %q", e)
	}
	if len(l.c.errors()) != 0 || len(l.qenv.errs) != 0 {
		t.Fatalf("erros: %v %v", l.c.errors(), l.qenv.errs)
	}
}
