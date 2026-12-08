package integration

import (
	"bytes"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"net"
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
)

// o realm é o jogo que a rede pede
var _ dispatch.Game = realm.NetGame{}

// client7 é um cliente 7.72 sintético do servidor do jogo: o login com o
// bloco RSA e, depois, os pacotes cifrados com a chave XTEA dele.
type client7 struct {
	t    *testing.T
	c    net.Conn
	key  crypto.XTEAKey
	got  [][]byte // os pacotes do servidor, decifrados
	read chan []byte
	done chan struct{}
}

var gameKey = [16]byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 11, 12, 13, 14, 15, 16}

func dialGame(t *testing.T, addr string) *client7 {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	cl := &client7{t: t, c: c, read: make(chan []byte, 256), done: make(chan struct{})}
	cl.key.SetKey(gameKey[:])
	go cl.reader()
	return cl
}

// login manda o pacote 0x0a: o bloco RSA com a chave, o terminal (2, 772),
// a conta, o nome e a senha.
func (cl *client7) login(pub *rsa.PublicKey, acc uint32, name, password string) {
	block := make([]byte, 128)
	copy(block[1:], gameKey[:])
	binary.LittleEndian.PutUint16(block[17:], 2)
	binary.LittleEndian.PutUint16(block[19:], 772)
	binary.LittleEndian.PutUint32(block[22:], acc)
	p := 26
	for _, s := range []string{name, password} {
		binary.LittleEndian.PutUint16(block[p:], uint16(len(s)))
		copy(block[p+2:], s)
		p += 2 + len(s)
	}
	m := new(big.Int).SetBytes(block)
	enc := new(big.Int).Exp(m, big.NewInt(int64(pub.E)), pub.N).FillBytes(make([]byte, 128))
	pkt := append([]byte{0x0a}, enc...)
	cl.write(append(binary.LittleEndian.AppendUint16(nil, uint16(len(pkt))), pkt...))
}

// send manda um comando cifrado: o tamanho de dentro, o comando e o
// preenchimento até 8, cifrados, com o tamanho de fora.
func (cl *client7) send(cmd ...byte) {
	inner := append(binary.LittleEndian.AppendUint16(nil, uint16(len(cmd))), cmd...)
	for len(inner)%8 != 0 {
		inner = append(inner, 0)
	}
	for i := 0; i < len(inner); i += 8 {
		cl.key.EncryptBlock(inner[i : i+8])
	}
	cl.write(append(binary.LittleEndian.AppendUint16(nil, uint16(len(inner))), inner...))
}

func (cl *client7) write(b []byte) {
	if _, err := cl.c.Write(b); err != nil {
		cl.t.Errorf("escrita: %v", err)
	}
}

// reader lê os quadros do servidor e os decifra. Um quadro pode ter vários
// pacotes do jogo; cada um vai inteiro ao canal (o tipo é o primeiro
// byte).
func (cl *client7) reader() {
	defer close(cl.done)
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(cl.c, hdr[:]); err != nil {
			return
		}
		body := make([]byte, binary.LittleEndian.Uint16(hdr[:]))
		if _, err := io.ReadFull(cl.c, body); err != nil {
			return
		}
		if len(body)%8 != 0 {
			cl.read <- append([]byte{0xff}, body...) // uma mensagem do login, aberta
			continue
		}
		for i := 0; i < len(body); i += 8 {
			cl.key.DecryptBlock(body[i : i+8])
		}
		n := int(binary.LittleEndian.Uint16(body))
		if n > len(body)-2 {
			continue
		}
		cl.read <- body[2 : 2+n]
	}
}

// wait lê até um quadro que satisfaz ok (ou o prazo).
func (cl *client7) wait(what string, ok func([]byte) bool) []byte {
	deadline := time.After(10 * time.Second)
	for {
		select {
		case b := <-cl.read:
			cl.got = append(cl.got, b)
			if ok(b) {
				return b
			}
		case <-cl.done:
			cl.t.Errorf("a conexão caiu esperando %s", what)
			return nil
		case <-deadline:
			cl.t.Errorf("sem %s (%d quadros)", what, len(cl.got))
			return nil
		}
	}
}

// characterList pede a lista de personagens ao login server (a porta 7171):
// o bloco RSA com a chave XTEA, a conta e a senha; a resposta vem cifrada.
func characterList(t *testing.T, addr string, pub *rsa.PublicKey, acc uint32, password string) []byte {
	block := make([]byte, 128)
	copy(block[1:], gameKey[:])
	binary.LittleEndian.PutUint32(block[17:], acc)
	binary.LittleEndian.PutUint16(block[21:], uint16(len(password)))
	copy(block[23:], password)
	m := new(big.Int).SetBytes(block)
	enc := new(big.Int).Exp(m, big.NewInt(int64(pub.E)), pub.N).FillBytes(make([]byte, 128))
	p := []byte{protocol.ProtocolLogin, 2, 0}
	p = binary.LittleEndian.AppendUint16(p, 772)
	p = append(p, make([]byte, 12)...)
	p = append(p, enc...)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Error(err)
		return nil
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(append(binary.LittleEndian.AppendUint16(nil, uint16(len(p))), p...)); err != nil {
		t.Error(err)
		return nil
	}
	raw, _ := io.ReadAll(c)
	if len(raw) < 2 || (len(raw)-2)%8 != 0 {
		t.Errorf("a resposta do login server: %d bytes", len(raw))
		return nil
	}
	var k crypto.XTEAKey
	k.SetKey(gameKey[:])
	body := append([]byte(nil), raw[2:]...)
	for i := 0; i < len(body); i += 8 {
		k.DecryptBlock(body[i : i+8])
	}
	return body
}

// O cliente sintético do login server até sair do jogo (R8a): a lista de
// personagens pela porta 7171; no servidor do jogo de verdade, a porta TCP, as
// threads da comunicação com os sinais do posix, o login com RSA, o
// QueryManager embutido pelo pool, a entrada no jogo pelo ReceiveData, e
// depois os comandos cifrados: andar, falar e sair.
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
		amyID      uint32
		moved      bool
		heard      bool
		logoutDone bool
		tookOver   bool
	)
	fail := func(f string, a ...any) { fails = append(fails, fmt.Sprintf(f, a...)) }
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
		if list := characterList(t, lsAddr.String(), &k.PublicKey, 111111, "synthpw"); !bytes.Contains(list, []byte("Amy Synth")) {
			fail("a lista de personagens não tem a Amy: %q", list)
			return
		}
		addr := strings.Replace(n.Addr(), "[::]", "127.0.0.1", 1)
		cl := dialGame(t, addr)
		defer cl.c.Close()
		cl.login(&k.PublicKey, 111111, "amy synth", "synthpw")
		// o começo do jogo: 0x0a com o ID do personagem
		if p := cl.wait("o começo do jogo", func(p []byte) bool { return len(p) > 0 && p[0] == 0x0a }); p != nil && len(p) >= 5 {
			amyID = binary.LittleEndian.Uint32(p[1:])
		}
		if amyID == 0 {
			fail("sem o 0x0a: %v %q", kinds(cl.got), cl.got)
			return
		}
		// um passo para o leste (o comando 102) e o movimento da criatura
		cl.send(102)
		moved = cl.wait("o passo", func(p []byte) bool { return len(p) > 0 && p[0] == 0x6d }) != nil
		// a fala (o comando 0x96, modo 1) volta para quem fala
		say := "hello network"
		cl.send(append([]byte{0x96, 1}, append(binary.LittleEndian.AppendUint16(nil, uint16(len(say))), say...)...)...)
		heard = cl.wait("a fala", func(p []byte) bool { return len(p) > 0 && p[0] == 0xaa && bytes.Contains(p, []byte(say)) }) != nil
		// a Amy entra de novo por outra conexão: ela assume o personagem
		// (TakeOver), e a conexão antiga cai
		cl2 := dialGame(t, addr)
		defer cl2.c.Close()
		cl2.login(&k.PublicKey, 111111, "Amy Synth", "synthpw")
		// o 0x0a com o ID vem no meio do quadro, depois dos pacotes do StopAttack
		// e dos canais
		initGame := binary.LittleEndian.AppendUint32([]byte{0x0a}, amyID)
		if cl2.wait("o começo do jogo na conexão nova", func(p []byte) bool { return bytes.Contains(p, initGame) }) == nil {
			fail("a conexão nova não assumiu a Amy: %v", kinds(cl2.got))
			return
		}
		select {
		case <-cl.done:
			tookOver = true
		case <-time.After(10 * time.Second):
		}
		// sair: o comando 0x14; o servidor fecha a conexão
		cl2.send(0x14)
		select {
		case <-cl2.done:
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
	for _, want := range []string{"Spieler Amy Synth loggt ein an Socket", "Amy Synth"} {
		if !strings.Contains(s, want) {
			t.Fatalf("o game.log não tem %q:\n%s", want, s)
		}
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

func kinds(ps [][]byte) string {
	var ks []string
	for _, p := range ps {
		if len(p) > 0 {
			ks = append(ks, fmt.Sprintf("%02x", p[0]))
		}
	}
	return strings.Join(ks, " ")
}
