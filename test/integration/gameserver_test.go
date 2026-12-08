package integration

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/cmd/gameserver/serve"
	"github.com/brunoofgod/go-tibia772/tools/client7"
)

// O gameserver montado pelo composition root (R9), como o main o sobe: o
// mundo sintético, o banco de contas novo com o mundo e a conta de
// exemplo, a chave RSA gerada na hora e gravada, o login server e o jogo
// em tempo real. O cliente sintético pede a lista, entra, fala e sai; o
// SIGINT desliga o jogo.
func TestGameserverServe(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	out := &syncBuffer{}
	exits := make(chan int32, 4)
	s, err := serve.Start(serve.Options{World: root, LoginAddr: "127.0.0.1:0", Bind: "127.0.0.1",
		GamePortSet: true, GamePort: 0, MOTD: "Synthetica.", Example: true, PublicIP: "127.0.0.1",
		ExampleAccount: 222222, ExamplePassword: "examplepw", ExampleChars: []string{"Zoe Synth"},
		Stdout: out, Exit: func(code int32) { exits <- code }})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int32, 1)
	go func() { done <- s.Run(nil) }()
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(out.String(), "Game-Server ist bereit") || s.Net.Addr() == "" {
		select {
		case code := <-exits:
			t.Fatalf("exit(%d) no boot:\n%s", code, out.String())
		case code := <-done:
			t.Fatalf("o main acabou (%d) no boot:\n%s", code, out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("o jogo não ficou pronto:\n%s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	// os objetos do mapa contados na SHM (a estatística que o monitor lê)
	if n := s.Realm.SHM.GetObjectCounter(); n < 4000 {
		t.Fatalf("a SHM conta %d objetos", n)
	}
	// a chave gerada ficou no save do mundo, e a pública é a do servidor
	pub, err := client7.LoadPublicKey(filepath.Join(root, "save", "rsa.pem"))
	if err != nil || pub.N.Cmp(s.PublicKey.N) != 0 {
		t.Fatalf("a chave gravada: %v", err)
	}
	key := [16]byte{3, 1, 4, 1, 5, 9, 2, 6, 5, 3, 5, 8, 9, 7, 9, 3}
	list, err := client7.CharacterList(s.LoginAddr.String(), pub, key, 222222, "examplepw")
	if err != nil || !bytes.Contains(list, []byte("Zoe Synth")) || !bytes.Contains(list, []byte("Synthetica.")) {
		t.Fatalf("a lista de personagens: %q %v", list, err)
	}
	g, err := client7.Dial(s.Net.Addr(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if err := g.Login(pub, 222222, "Zoe Synth", "examplepw"); err != nil {
		t.Fatal(err)
	}
	p, err := g.Wait(10*time.Second, func(p []byte) bool { _, ok := client7.FirstInitGame(p); return ok })
	if err != nil {
		t.Fatalf("sem o começo do jogo: %v\n%s", err, out.String())
	}
	id, _ := client7.FirstInitGame(p)
	if c := s.Realm.Registry.Get(id); c == nil || c.Name != "Zoe Synth" {
		t.Fatalf("o personagem %d não está no jogo", id)
	}
	if err := g.Talk("hello from the composition root"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Wait(10*time.Second, func(p []byte) bool {
		return bytes.Contains(p, []byte("hello from the composition root"))
	}); err != nil {
		t.Fatalf("a fala: %v", err)
	}
	if err := g.Send(0x14); err != nil {
		t.Fatal(err)
	}
	select {
	case <-g.Done():
	case <-time.After(15 * time.Second):
		t.Fatal("o servidor não fechou a conexão depois da saída")
	}
	s.Stop()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("o main devolveu %d:\n%s", code, out.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("o jogo não desligou:\n%s", out.String())
	}
	o := out.String()
	for _, want := range []string{"Chave RSA nova em", "Spieler Zoe Synth loggt ein an Socket", "Beende Game-Server..."} {
		if !strings.Contains(o, want) {
			t.Fatalf("a saída não tem %q:\n%s", want, o)
		}
	}
}
