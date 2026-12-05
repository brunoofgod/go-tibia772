package loginlink

import (
	cryptorand "crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/session/application/login"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/protocol"
)

// O login server com um cliente 7.72 sintético: a chave RSA de teste é
// gerada na hora (nunca a do binário), o cliente cifra o bloco com a
// pública e decifra a resposta com a chave XTEA que mandou.

type world struct {
	srv   *Server
	addr  string
	pub   *rsa.PublicKey
	store *accountdb.Store
	now   int64
}

func newWorld(t *testing.T) *world {
	t.Helper()
	k, err := rsa.GenerateKey(cryptorand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var priv crypto.RSAPrivateKey
	priv.Init(k.Primes[0].String(), k.Primes[1].String())
	st, err := accountdb.Open(":memory:", accountdb.WithBcryptCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	w := &world{pub: &k.PublicKey, store: st, now: 5_000_000}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SaveWorld(port.World{Name: "Synthetica", IP: [4]byte{10, 0, 0, 1}, Port: 7172}))
	must(st.CreateAccount(111111, "synthpw"))
	for _, n := range []string{"Zed Synth", "Amy Synth", "Old Synth"} {
		_, err := st.CreateCharacter(account.Character{Account: 111111, Name: n, World: "Synthetica", Sex: account.Male})
		must(err)
	}
	old, _ := st.CharacterByName("Old Synth")
	old.Deleted = true
	must(st.SaveCharacter(old))
	_, err = st.CreateCharacter(account.Character{Account: 111111, Name: "Lost Synth", World: "Nowhere"})
	must(err)
	a, _ := st.Account(111111)
	a.AddPremium(3, w.now)
	must(st.SaveAccount(a))

	svc := &login.Service{Store: st, MOTD: "Welcome to Synthetica.", MOTDNumber: 7, Now: func() int64 { return w.now }}
	w.srv = &Server{Login: &protocol.LoginServer{Service: svc}, Key: &priv, Timeout: 5 * time.Second,
		Status: func() protocol.StatusInfo {
			return protocol.StatusInfo{ServerName: "Synthetica", Port: 7171, PlayersOnline: 2, PlayersMax: 900, ClientVersion: "7.72"}
		}}
	addr, err := w.srv.Listen("127.0.0.1:0")
	must(err)
	t.Cleanup(func() { w.srv.Close() })
	w.addr = addr.String()
	return w
}

var xteaKey = [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

// request monta o pedido do cliente 7.72.
func (w *world) request(version uint16, acc uint32, password string, firstByte byte) []byte {
	block := make([]byte, 128)
	block[0] = firstByte
	copy(block[1:], xteaKey[:])
	binary.LittleEndian.PutUint32(block[17:], acc)
	binary.LittleEndian.PutUint16(block[21:], uint16(len(password)))
	copy(block[23:], password)
	m := new(big.Int).SetBytes(block)
	c := new(big.Int).Exp(m, big.NewInt(int64(w.pub.E)), w.pub.N).FillBytes(make([]byte, 128))
	p := []byte{protocol.ProtocolLogin, 2, 0}
	p = binary.LittleEndian.AppendUint16(p, version)
	p = append(p, make([]byte, 12)...)
	p = append(p, c...)
	return append(binary.LittleEndian.AppendUint16(nil, uint16(len(p))), p...)
}

func (w *world) send(t *testing.T, req []byte) []byte {
	t.Helper()
	c, err := net.Dial("tcp", w.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(c)
	return out
}

// answer decifra a resposta e devolve os dados.
func answer(t *testing.T, raw []byte) *stream.ReadBuffer {
	t.Helper()
	if len(raw) < 2 || int(binary.LittleEndian.Uint16(raw)) != len(raw)-2 || (len(raw)-2)%8 != 0 {
		t.Fatalf("resposta mal enquadrada: %d bytes", len(raw))
	}
	var k crypto.XTEAKey
	k.SetKey(xteaKey[:])
	body := append([]byte(nil), raw[2:]...)
	for i := 0; i < len(body); i += 8 {
		k.DecryptBlock(body[i : i+8])
	}
	n := int(binary.LittleEndian.Uint16(body))
	if n > len(body)-2 {
		t.Fatalf("tamanho interno %d > %d", n, len(body)-2)
	}
	return stream.NewReadBuffer(body[2 : 2+n])
}

func str(t *testing.T, r *stream.ReadBuffer) string {
	t.Helper()
	s, err := stream.ReadString(r, 0x1000)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCharacterList(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r := answer(t, w.send(t, w.request(772, 111111, "synthpw", 0)))
	if op, _ := r.ReadByte(); op != 0x14 {
		t.Fatalf("op %#x", op)
	}
	if m := str(t, r); m != "7\nWelcome to Synthetica." {
		t.Fatalf("MOTD %q", m)
	}
	if op, _ := r.ReadByte(); op != 0x64 {
		t.Fatalf("op lista %#x", op)
	}
	n, _ := r.ReadByte()
	if n != 2 { // o apagado e o de mundo inexistente não aparecem
		t.Fatalf("%d personagens", n)
	}
	var names []string
	for i := 0; i < int(n); i++ {
		names = append(names, str(t, r))
		if wn := str(t, r); wn != "Synthetica" {
			t.Fatalf("mundo %q", wn)
		}
		ip := make([]byte, 4)
		r.ReadBytes(ip)
		port, _ := r.ReadWord()
		if string(ip) != "\x0a\x00\x00\x01" || port != 7172 {
			t.Fatalf("endereço %v %d", ip, port)
		}
	}
	if strings.Join(names, ",") != "Amy Synth,Zed Synth" {
		t.Fatalf("ordem %v", names)
	}
	if d, _ := r.ReadWord(); d != 3 || !r.EOF() {
		t.Fatalf("premium %d", d)
	}
	// o premium grátis
	w.srv.Login.Service.FreePremium = true
	r = answer(t, w.send(t, w.request(772, 111111, "synthpw", 0)))
	b := make([]byte, r.Remaining())
	r.ReadBytes(b)
	if b[len(b)-2] != 0xff || b[len(b)-1] != 0xff {
		t.Fatalf("premium grátis %v", b[len(b)-2:])
	}
}

func refusal(t *testing.T, w *world, req []byte) string {
	t.Helper()
	r := answer(t, w.send(t, req))
	if op, _ := r.ReadByte(); op != 0x0a {
		t.Fatalf("op %#x", op)
	}
	return str(t, r)
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if m := refusal(t, w, w.request(760, 111111, "synthpw", 0)); m != login.MsgWrongVersion {
		t.Fatalf("versão: %q", m)
	}
	if m := refusal(t, w, w.request(772, 999, "synthpw", 0)); m != login.MsgWrongPassword {
		t.Fatalf("conta: %q", m)
	}
	for i := 0; i < account.MaxFailedLogins; i++ {
		if m := refusal(t, w, w.request(772, 111111, "errada", 0)); m != login.MsgWrongPassword {
			t.Fatalf("senha: %q", m)
		}
	}
	if m := refusal(t, w, w.request(772, 111111, "synthpw", 0)); m != login.MsgAccountBlocked {
		t.Fatalf("bloqueio: %q", m)
	}
	w.now += account.AccountBlockTime
	w.store.AddPunishment(punishment.Punishment{Kind: punishment.AccountBanishment, Account: 111111, Time: w.now})
	if m := refusal(t, w, w.request(772, 111111, "synthpw", 0)); m != login.MsgBanished {
		t.Fatalf("banida: %q", m)
	}
	// o bloco RSA que não decifra para um 0 na frente e o pacote curto: a
	// conexão fecha sem resposta
	if out := w.send(t, w.request(772, 111111, "synthpw", 7)); len(out) != 0 {
		t.Fatalf("bloco inválido respondeu %d bytes", len(out))
	}
	if out := w.send(t, []byte{3, 0, 1, 2, 3}); len(out) != 0 {
		t.Fatal("pacote curto respondeu")
	}
	if out := w.send(t, []byte{0, 0}); len(out) != 0 {
		t.Fatal("tamanho 0 respondeu")
	}
	if out := w.send(t, []byte{6, 0, 0xff, 0xff, 'x', 'x', 'x', 'x'}); len(out) != 0 {
		t.Fatal("status sem info respondeu")
	}
	// a conta apagada é a senha errada
	a, _ := w.store.Account(111111)
	a.Deleted = true
	w.store.SaveAccount(a)
	if m := refusal(t, w, w.request(772, 111111, "synthpw", 0)); m != login.MsgWrongPassword {
		t.Fatalf("apagada: %q", m)
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	req := []byte{6, 0, 0xff, 0xff, 'i', 'n', 'f', 'o'}
	out := w.send(t, req)
	if len(out) < 2 || int(binary.LittleEndian.Uint16(out)) != len(out)-2 {
		t.Fatalf("status %d bytes", len(out))
	}
	x := string(out[2:])
	for _, want := range []string{`<tsqp version="1.0">`, `servername="Synthetica"`, `online="2"`, `max="900"`, `client="7.72"`} {
		if !strings.Contains(x, want) {
			t.Fatalf("status sem %s: %s", want, x)
		}
	}
	w.srv.Status = nil
	if out := w.send(t, req); len(out) != 0 {
		t.Fatal("status sem Status respondeu")
	}
}

func TestEncryptFraming(t *testing.T) {
	t.Parallel()
	var k crypto.XTEAKey
	k.SetKey(xteaKey[:])
	for _, n := range []int{0, 1, 5, 6, 7, 14, 100} {
		out := Encrypt(&k, make([]byte, n))
		if (len(out)-2)%8 != 0 || len(out)-2 < n+2 || len(out)-2 >= n+2+8 {
			t.Fatalf("%d: %d bytes", n, len(out))
		}
	}
}
