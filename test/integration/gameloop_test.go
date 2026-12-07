package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/gameclock"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
)

// O laço do jogo (R5) sobre o mundo sintético: o main sobe, e cada batida
// do relógio anda muitas batidas do jogo, com a hora de parede falsa. O
// relógio começa às 8:53:30 e o reinício do mundo é às 9:00: passam os
// minutos com a lista de jogadores, a gravação e a estatística das mortes,
// os avisos de 5, 3 e 1 minuto, o refresh dos cilindros e, na hora, o
// fechamento, o RefreshMap, o SaveMap e o fim do jogo. Sem o script de
// reinício, o main termina sozinho.
//
// O mundo vai sem NPCs e sem ninhos: a vez das criaturas (o IdleStimulus)
// é a R6.

const beatsPerTick = 200 // batidas do jogo por batida do relógio

// synthZone é o fuso dos testes do laço: fixo, para a hora falsa (e a
// semente do rand, que vem dela) ser a mesma em qualquer máquina.
var synthZone = time.FixedZone("BRT", -3*3600)

type fakeTime struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeTime) now() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.t }
func (f *fakeTime) add(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.mu.Unlock()
}

type fixedClock time.Time

func (f fixedClock) Now() time.Time { return time.Time(f) }

// broadcasts são os textos das mensagens a todos (0xb4, modo 0x12) e as
// luzes (0x82) que a conexão recebeu.
func broadcasts(s *fakeSink) (texts []string, lights [][2]byte) {
	for _, p := range s.packets {
		switch {
		case len(p) > 4 && p[0] == 0xb4 && p[1] == 0x12:
			n := int(p[2]) | int(p[3])<<8
			texts = append(texts, string(p[4:4+n]))
		case len(p) == 3 && p[0] == 0x82:
			lights = append(lights, [2]byte{p[1], p[2]})
		}
	}
	return texts, lights
}

// loopRun é o main sobre um mundo, com a hora falsa e cada batida do
// relógio andando beatsPerTick batidas do jogo; each roda depois de cada
// batida do jogo (na thread do jogo).
type loopRun struct {
	r     *realm.Realm
	c     *capture
	qenv  *qmEnv
	st    *accountdb.Store
	out   *syncBuffer
	sink  *fakeSink
	net   *fakeNet
	clock *fakeTime
	each  func()
}

func newLoop(t *testing.T, root string, start time.Time) *loopRun {
	t.Helper()
	b, st, qenv := newBridge(t)
	l := &loopRun{c: &capture{}, qenv: qenv, st: st, out: &syncBuffer{}, sink: &fakeSink{}, clock: &fakeTime{t: start}}
	l.net = &fakeNet{sinks: []*fakeSink{l.sink}}
	l.r = realm.New(root, l.c.logger())
	l.r.QM, l.r.Net, l.r.Stdout, l.r.Now, l.r.Location = b, l.net, l.out, l.clock.now, synthZone
	return l
}

// hhmm é a hora falsa como "15:04".
func (l *loopRun) hhmm() string { return l.clock.now().Format("15:04") }

// run roda o main até ele terminar sozinho (o reinício) e o atexit.
func (l *loopRun) run(t *testing.T) {
	t.Helper()
	r := l.r
	exits := make(chan int32, 4)
	r.Exit = func(code int32) { exits <- code }
	lc := r.NewLifecycle()
	var crash string
	lc.Advance = func(int32) {
		if crash != "" {
			return
		}
		defer func() {
			if p := recover(); p != nil {
				crash = fmt.Sprintf("%v\n%s", p, debug.Stack())
				r.SHM.EndGame()
			}
		}()
		for i := 0; i < beatsPerTick && r.SHM.GameRunning(); i++ {
			l.clock.add(time.Duration(r.Beat) * time.Millisecond)
			r.Clock.AdvanceGame(r.Beat)
			if l.each != nil {
				l.each()
			}
		}
	}
	done := make(chan int32, 1)
	go func() { done <- lc.Main([]string{"game"}) }()
	select {
	case code := <-done:
		if crash != "" {
			t.Fatalf("pânico no laço: %s", crash)
		}
		if code != 0 {
			t.Fatalf("Main devolveu %d", code)
		}
	case code := <-exits:
		t.Fatalf("exit(%d):\n%s\n%v", code, l.out.String(), l.c.errors())
	case <-time.After(60 * time.Second):
		t.Fatalf("o jogo não chegou ao reinício (rodada %d, %s):\n%s\n%v %v", r.Round, l.clock.now(), l.out.String(),
			l.c.errors(), l.qenv.errs)
	}
	r.RunAtExit()
}

// has diz se o campo (no andar 7) tem um objeto do tipo.
func (l *loopRun) has(x, y, typ int32) bool {
	for o := l.r.Store.FirstObject(x, y, 7); o != 0; o = l.r.Store.Next(o) {
		if l.r.Store.Type(o).ID() == typ {
			return true
		}
	}
	return false
}

func TestGameLoopUntilReboot(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	if err := os.Remove(filepath.Join(root, "npc", "guide.npc")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dat", "monster.db"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// o campo do refresh perde as maçãs no mapa vivo (o origmap ainda as
	// tem), e uma mancha de sangue (60 s até sumir) vai para outro campo
	editSector(t, filepath.Join(root, "map", "1001-1000-07.sec"), "8-20: Refresh, Content={100, 133 Amount=3}",
		"8-20: Refresh, Content={100}")
	editSector(t, filepath.Join(root, "map", "1000-1000-07.sec"), "10-10: Content={100}", "10-10: Content={100, 119}")
	l := newLoop(t, root, time.Date(2026, 12, 7, 8, 53, 30, 0, synthZone))
	r, c, out, sink, net, qenv := l.r, l.c, l.out, l.sink, l.net, l.qenv
	// as maçãs às 8:54 (antes do refresh) e às 8:58 (depois do cilindro do
	// setor 1001/1000, que o RefreshCylinders das 8:55:30 pede ao leitor);
	// o sangue às 8:54 e às 8:58 (o cron o apagou)
	apples, blood := map[string]bool{}, map[string]bool{}
	// às 8:56 o monitor manda um aviso pela SHM e o jogo já está fechado
	// (o CloseGame do aviso de 5 minutos)
	closed, shmRound := false, false
	notice := "Synthetica 100%"
	l.each = func() {
		hm := l.hhmm()
		if _, ok := apples[hm]; !ok && (hm == "08:54" || hm == "08:58") {
			apples[hm], blood[hm] = l.has(32040, 32020, 133), l.has(32010, 32010, 119)
		}
		if !closed && hm == "08:56" {
			closed, shmRound = r.SHM.GameEnding(), r.SHM.GetRoundNr() == r.Round && r.Round != 0
			r.SHM.SetCommand(1, &notice)
		}
	}
	l.run(t)
	s := out.String()
	for _, want := range []string{"LaunchGame: Game-Server ist bereit", "Reboot-Skript existiert nicht."} {
		if !strings.Contains(s, want) {
			t.Fatalf("a saída não tem %q:\n%s", want, s)
		}
	}
	// uma rodada por segundo, das 8:53:30 às 9:00:30 (o minuto do relógio
	// dispara meio minuto depois da virada)
	if r.Round != 420 {
		t.Fatalf("rodada %d", r.Round)
	}
	if net.process != int(r.Round) || net.check != int(r.Round)/10 || net.summary != 1 || net.sendAll == 0 {
		t.Fatalf("rede: process=%d check=%d summary=%d sendAll=%d (rodada %d)", net.process, net.check, net.summary,
			net.sendAll, r.Round)
	}
	if apples["08:54"] || !apples["08:58"] {
		t.Fatalf("o refresh dos cilindros não renovou o campo: %v", apples)
	}
	if !blood["08:54"] || blood["08:58"] {
		t.Fatalf("o cron não apagou o sangue: %v", blood)
	}
	texts, lights := broadcasts(sink)
	want := []string{"Server is saving game in 5 minutes.\nPlease come back in 10 minutes.", notice,
		"Server is saving game in 3 minutes.\nPlease come back in 10 minutes.",
		"Server is saving game in one minute.\nPlease log out."}
	if strings.Join(texts, "|") != strings.Join(want, "|") {
		t.Fatalf("mensagens a todos: %q", texts)
	}
	// a luz da primeira rodada (8:53:31) vai a toda conexão no jogo
	first := gameclock.NewClock(fixedClock(time.Date(2026, 12, 7, 8, 53, 31, 0, synthZone)), synthZone)
	if b, c := first.AmbientLight(); len(lights) == 0 || lights[0] != [2]byte{byte(b), byte(c)} {
		t.Fatalf("luzes %v, a primeira devia ser %d/%d", lights, b, c)
	}
	// 7 minutos reais são quase 3 horas do jogo (21:12 a 0:00): a luz baixa
	// de novo às 22:00 e às 23:00
	if len(lights) != 3 {
		t.Fatalf("luzes %v", lights)
	}
	if !closed {
		t.Fatal("o aviso de 5 minutos não fechou o jogo")
	}
	if !shmRound {
		t.Fatal("a rodada não foi para a SHM")
	}
	if !r.SHM.GameEnding() && r.SHM.GameRunning() {
		t.Fatal("o jogo não terminou")
	}
	// o RefreshMap e o SaveMap do reinício, e o ExitMap sem gravar de novo
	if strings.Count(s, "Speichere Karte") != 1 {
		t.Fatalf("o SaveMap não rodou uma vez:\n%s", s)
	}
	if _, err := os.Stat(filepath.Join(r.Path(r.Config.SavePath), "game.pid")); !os.IsNotExist(err) {
		t.Fatal("o arquivo do PID ficou")
	}
	if e := l.errorLog(t); len(e) != 0 || len(c.errors()) != 0 || len(qenv.errs) != 0 {
		t.Fatalf("erros: %q %v %v", e, c.errors(), qenv.errs)
	}
}

func editSector(t *testing.T, path, old, repl string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), old, repl, 1)
	if s == string(b) {
		t.Fatalf("%q não está em %s", old, path)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// errorLog são as linhas do LOGPATH/error.log (sem a data), onde o error()
// cai depois do InitSHM.
func (l *loopRun) errorLog(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(l.r.Path(l.r.Config.LogPath), "error.log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, ln := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		lines = append(lines, ln)
	}
	return lines
}
