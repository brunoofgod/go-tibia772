package integration

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
)

// O main do servidor (Lifecycle.Main) sobre o mundo sintético: a
// configuração, o QueryManager embutido, a SHM, a trava, os sinais, todos
// os Init, o relógio e o jogo pronto; depois o SIGINT pela thread
// principal, o fim do laço e o ExitAll do atexit.
//
// A rede (InitConnections, InitCommunication, ReceiveData) é a R8: aqui um
// duplo que só registra. O avanço do jogo fica desligado: com o NPC e os
// ratos do mundo, a vez das criaturas é a R6 (o laço sem elas está em
// gameloop_test.go).

type fakeNet struct {
	mu  sync.Mutex
	log []string
	// as conexões (todas no estado 4, no jogo) e as contagens da batida
	sinks                            []*fakeSink
	process, check, summary, sendAll int
	// as conexões dos jogadores que o teste põe na lista (as falas e os
	// anúncios chegam a elas pelo GetFirstConnection)
	players []encode.Sink
}

func (n *fakeNet) Init(m string) error {
	n.mu.Lock()
	n.log = append(n.log, m)
	n.mu.Unlock()
	return nil
}
func (n *fakeNet) Exit(m string)       { n.mu.Lock(); n.log = append(n.log, m); n.mu.Unlock() }
func (n *fakeNet) ReceiveData() error  { return nil }
func (n *fakeNet) ProcessConnections() { n.process++ }
func (n *fakeNet) NetLoadCheck()       { n.check++ }
func (n *fakeNet) NetLoadSummary()     { n.summary++ }
func (n *fakeNet) SendAll()            { n.sendAll++ }
func (n *fakeNet) Connections() []encode.Sink {
	ss := make([]encode.Sink, 0, len(n.sinks)+len(n.players))
	for _, s := range n.sinks {
		ss = append(ss, s)
	}
	return append(ss, n.players...)
}

// State é o estado da conexão: a do jogador segue o TConnection (LOGIN até
// o EnterGame, GAME, DEAD, LOGOUT); as outras estão no jogo.
func (n *fakeNet) State(s encode.Sink) int32 {
	if c, ok := s.(*fakeConn); ok {
		return c.state
	}
	return 4
}

// fakeSink guarda os pacotes que o sending.c escreve na conexão.
type fakeSink struct {
	cur     []byte
	packets [][]byte
}

func (s *fakeSink) Begin() bool   { s.cur = nil; return true }
func (s *fakeSink) Byte(v byte)   { s.cur = append(s.cur, v) }
func (s *fakeSink) Word(v uint16) { s.cur = append(s.cur, byte(v), byte(v>>8)) }
func (s *fakeSink) Quad(v uint32) {
	s.cur = append(s.cur, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}
func (s *fakeSink) Text(t string) { s.cur = append(s.cur, t...) }
func (s *fakeSink) Finish()       { s.packets = append(s.packets, s.cur); s.cur = nil }

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestMainBootAndShutdown(t *testing.T) {
	t.Parallel()
	b, _, qenv := newBridge(t)
	c := &capture{}
	r := realm.New(copyWorld(t), c.logger())
	out := &syncBuffer{}
	net := &fakeNet{}
	r.QM, r.Net, r.Stdout = b, net, out
	exits := make(chan int32, 4)
	r.Exit = func(code int32) { exits <- code }
	lc := r.NewLifecycle()
	var ticks int32
	var tmu sync.Mutex
	lc.Advance = func(int32) { tmu.Lock(); ticks++; tmu.Unlock() }

	done := make(chan int32, 1)
	go func() { done <- lc.Main([]string{"game"}) }()
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(out.String(), "Game-Server ist bereit") {
		select {
		case code := <-exits:
			t.Fatalf("exit(%d) no boot:\n%s\n%v", code, out.String(), c.errors())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("o jogo não ficou pronto:\n%s\n%v %v", out.String(), c.errors(), qenv.errs)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !r.SHM.GameRunning() {
		t.Fatal("a SHM não diz que o jogo roda")
	}
	pid := filepath.Join(r.Path(r.Config.SavePath), "game.pid")
	if _, err := os.Stat(pid); err != nil {
		t.Fatalf("sem o arquivo do PID: %v", err)
	}
	time.Sleep(3 * time.Duration(r.Beat) * time.Millisecond) // algumas batidas
	if !r.Kernel.Kill(r.Kernel.Getpid(), posix.SIGINT) {
		t.Fatal("kill")
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("Main devolveu %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("o laço não acabou com o SIGINT:\n%s", out.String())
	}
	r.RunAtExit()
	s := out.String()
	for _, want := range []string{"Tibia Game-Server", "InitSignalHandler: 21 Signalhandler eingerichtet (Soll=28)",
		"LaunchGame: Game-Server ist bereit", "DefaultHandler: Beende Game-Server (SigNr. 2: Interrupt)",
		"Beende Game-Server..."} {
		if !strings.Contains(s, want) {
			t.Fatalf("a saída não tem %q:\n%s", want, s)
		}
	}
	tmu.Lock()
	n := ticks
	tmu.Unlock()
	if n == 0 {
		t.Fatal("o relógio não bateu")
	}
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatal("o arquivo do PID ficou")
	}
	if got := strings.Join(net.log, ","); got != "InitConnections,InitCommunication,ExitCommunication,ExitConnections" {
		t.Fatalf("rede: %s", got)
	}
	if len(exits) != 0 {
		t.Fatalf("exit inesperado: %d", <-exits)
	}
}

func (n *fakeNet) IPAddress(encode.Sink) string          { return "127.0.0.1" }
func (n *fakeNet) EnterGame(s encode.Sink)               { s.(*fakeConn).state = 4 }
func (n *fakeNet) Logout(s encode.Sink, _ int32, _ bool) { s.(*fakeConn).state = 6 }
func (n *fakeNet) LagDetected() bool                     { return false }
func (n *fakeNet) Name(s encode.Sink) string {
	if c, ok := s.(*fakeConn); ok {
		if p := c.r.Registry.Get(c.id); p != nil {
			return p.Name
		}
	}
	return ""
}
func (n *fakeNet) Terminal(encode.Sink) (typ, version int32) { return 2, 772 }
func (n *fakeNet) Die(s encode.Sink) {
	if c := s.(*fakeConn); c.state == 4 {
		c.state = 5
	}
	n.mu.Lock()
	n.log = append(n.log, "Die")
	n.mu.Unlock()
}
