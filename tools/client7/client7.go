// Package client7 é um cliente 7.72 sintético: pede a lista de
// personagens ao login server e joga no servidor do jogo, com o bloco RSA
// do login e os pacotes cifrados em XTEA. Os testes de integração e o
// smoke test do Docker o usam.
package client7

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
)

// Version é a versão do terminal que o cliente diz ter.
const Version = 772

// rsaBlock cifra o bloco de 128 bytes com a chave pública (sem
// preenchimento, como o cliente 7.72).
func rsaBlock(pub *rsa.PublicKey, block []byte) []byte {
	m := new(big.Int).SetBytes(block)
	return new(big.Int).Exp(m, big.NewInt(int64(pub.E)), pub.N).FillBytes(make([]byte, 128))
}

func frame(p []byte) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, uint16(len(p))), p...)
}

func putString(b []byte, s string) int {
	binary.LittleEndian.PutUint16(b, uint16(len(s)))
	copy(b[2:], s)
	return 2 + len(s)
}

// CharacterList pede a lista de personagens ao login server e devolve a
// resposta decifrada.
func CharacterList(addr string, pub *rsa.PublicKey, key [16]byte, account uint32, password string) ([]byte, error) {
	block := make([]byte, 128)
	copy(block[1:], key[:])
	binary.LittleEndian.PutUint32(block[17:], account)
	putString(block[21:], password)
	p := []byte{0x01, 2, 0} // o protocolo do login e o sistema
	p = binary.LittleEndian.AppendUint16(p, Version)
	p = append(p, make([]byte, 12)...) // as assinaturas dos arquivos do cliente
	p = append(p, rsaBlock(pub, block)...)
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(frame(p)); err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(c)
	if len(raw) < 2 || (len(raw)-2)%8 != 0 {
		return nil, fmt.Errorf("a resposta do login server tem %d bytes", len(raw))
	}
	var k crypto.XTEAKey
	k.SetKey(key[:])
	body := append([]byte(nil), raw[2:]...)
	for i := 0; i < len(body); i += 8 {
		k.DecryptBlock(body[i : i+8])
	}
	return body, nil
}

// Game é a conexão com o servidor do jogo.
type Game struct {
	c    net.Conn
	key  crypto.XTEAKey
	raw  [16]byte
	read chan []byte
	done chan struct{}

	mu  sync.Mutex
	got [][]byte
}

// Dial abre a conexão com o servidor do jogo; key é a chave XTEA que o
// cliente vai mandar no login.
func Dial(addr string, key [16]byte) (*Game, error) {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	g := &Game{c: c, raw: key, read: make(chan []byte, 1024), done: make(chan struct{})}
	g.key.SetKey(key[:])
	go g.reader()
	return g, nil
}

// Close fecha a conexão.
func (g *Game) Close() { g.c.Close() }

// Done fecha quando o servidor fecha a conexão.
func (g *Game) Done() <-chan struct{} { return g.done }

// Login manda o pacote 0x0a: o bloco RSA com a chave, o terminal (2, 772),
// a conta, o nome e a senha.
func (g *Game) Login(pub *rsa.PublicKey, account uint32, name, password string) error {
	block := make([]byte, 128)
	copy(block[1:], g.raw[:])
	binary.LittleEndian.PutUint16(block[17:], 2)
	binary.LittleEndian.PutUint16(block[19:], Version)
	binary.LittleEndian.PutUint32(block[22:], account)
	p := 26
	p += putString(block[p:], name)
	putString(block[p:], password)
	_, err := g.c.Write(frame(append([]byte{0x0a}, rsaBlock(pub, block)...)))
	return err
}

// Send manda um comando cifrado: o tamanho de dentro, o comando e o
// preenchimento até 8, cifrados, com o tamanho de fora.
func (g *Game) Send(cmd ...byte) error {
	inner := frame(cmd)
	for len(inner)%8 != 0 {
		inner = append(inner, 0)
	}
	for i := 0; i < len(inner); i += 8 {
		g.key.EncryptBlock(inner[i : i+8])
	}
	_, err := g.c.Write(frame(inner))
	return err
}

// Talk é o comando de falar (0x96) no modo 1.
func (g *Game) Talk(text string) error {
	return g.Send(append([]byte{0x96, 1}, frame([]byte(text))...)...)
}

// reader lê os quadros do servidor e os decifra. Um quadro pode ter vários
// pacotes do jogo; a mensagem do login que vem aberta começa com 0xff.
func (g *Game) reader() {
	defer close(g.done)
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(g.c, hdr[:]); err != nil {
			return
		}
		body := make([]byte, binary.LittleEndian.Uint16(hdr[:]))
		if _, err := io.ReadFull(g.c, body); err != nil {
			return
		}
		if len(body)%8 != 0 {
			g.read <- append([]byte{0xff}, body...)
			continue
		}
		for i := 0; i < len(body); i += 8 {
			g.key.DecryptBlock(body[i : i+8])
		}
		n := int(binary.LittleEndian.Uint16(body))
		if n > len(body)-2 {
			continue
		}
		g.read <- body[2 : 2+n]
	}
}

// ErrClosed é a conexão fechada pelo servidor.
var ErrClosed = errors.New("o servidor fechou a conexão")

// Wait lê até um quadro que satisfaz ok, até o prazo.
func (g *Game) Wait(timeout time.Duration, ok func([]byte) bool) ([]byte, error) {
	deadline := time.After(timeout)
	for {
		select {
		case b := <-g.read:
			g.mu.Lock()
			g.got = append(g.got, b)
			g.mu.Unlock()
			if ok(b) {
				return b, nil
			}
		case <-g.done:
			return nil, ErrClosed
		case <-deadline:
			return nil, fmt.Errorf("prazo esgotado (%s)", g.Kinds())
		}
	}
}

// InitGame é o começo do jogo (0x0a) com o ID do personagem, no meio de um
// quadro qualquer.
func InitGame(id uint32) func([]byte) bool {
	want := binary.LittleEndian.AppendUint32([]byte{0x0a}, id)
	return func(p []byte) bool { return bytes.Contains(p, want) }
}

// FirstInitGame é o primeiro 0x0a do quadro e o ID dele.
func FirstInitGame(p []byte) (uint32, bool) {
	if len(p) >= 5 && p[0] == 0x0a {
		return binary.LittleEndian.Uint32(p[1:]), true
	}
	return 0, false
}

// Kinds é o primeiro byte de cada quadro recebido.
func (g *Game) Kinds() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var ks []string
	for _, p := range g.got {
		if len(p) > 0 {
			ks = append(ks, fmt.Sprintf("%02x", p[0]))
		}
	}
	return strings.Join(ks, " ")
}

// Got são os quadros recebidos.
func (g *Game) Got() [][]byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([][]byte(nil), g.got...)
}

// LoadPublicKey lê a parte pública de uma chave privada RSA em PEM (PKCS#1
// ou PKCS#8).
func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, errors.New("o arquivo não é PEM")
	}
	if k, err := x509.ParsePKCS1PrivateKey(blk.Bytes); err == nil {
		return &k.PublicKey, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("a chave não é RSA")
	}
	return &rk.PublicKey, nil
}
