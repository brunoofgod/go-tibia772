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

func TestGameLoopUntilReboot(t *testing.T) {
	t.Parallel()
	b, _, qenv := newBridge(t)
	c := &capture{}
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
	r := realm.New(root, c.logger())
	out := &syncBuffer{}
	sink := &fakeSink{}
	net := &fakeNet{sinks: []*fakeSink{sink}}
	clock := &fakeTime{t: time.Date(2026, 12, 7, 8, 53, 30, 0, time.Local)}
	r.QM, r.Net, r.Stdout, r.Now = b, net, out, clock.now
	exits := make(chan int32, 4)
	r.Exit = func(code int32) { exits <- code }
	lc := r.NewLifecycle()
	var crash string
	// as maçãs às 8:54 (antes do refresh) e às 8:58 (depois do cilindro do, que o RefreshCylinders das 8:55:30 pede ao leitor)
	// setor 1001/1000, que o RefreshCylinders das 8:55:30 pede ao leitor);
	// o sangue às 8:54 e às 8:58 (o cron o apagou)
	has := func(x, y, typ int32) bool {
		for o := r.Store.FirstObject(x, y, 7); o != 0; o = r.Store.Next(o) {
			if r.Store.Type(o).ID() == typ {
				return true
			}
		}
		return false
	}
	apples, blood := map[string]bool{}, map[string]bool{}
	// às 8:56 o monitor manda um aviso pela SHM e o jogo já está fechado
	// (o CloseGame do aviso de 5 minutos)
	closed, shmRound := false, false
	notice := "Synthetica 100%"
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
			clock.add(time.Duration(r.Beat) * time.Millisecond)
			r.Clock.AdvanceGame(r.Beat)
			for _, hm := range []string{"08:54", "08:58"} {
				if _, ok := apples[hm]; !ok && clock.now().Format("15:04") == hm {
					apples[hm], blood[hm] = has(32040, 32020, 133), has(32010, 32010, 119)
				}
			}
			if !closed && clock.now().Format("15:04") == "08:56" {
				closed, shmRound = r.SHM.GameEnding(), r.SHM.GetRoundNr() == r.Round && r.Round != 0
				r.SHM.SetCommand(1, &notice)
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
		t.Fatalf("exit(%d):\n%s\n%v", code, out.String(), c.errors())
	case <-time.After(60 * time.Second):
		t.Fatalf("o jogo não chegou ao reinício (rodada %d, %s):\n%s\n%v %v", r.Round, clock.now(), out.String(),
			c.errors(), qenv.errs)
	}
	r.RunAtExit()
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
	first := gameclock.NewClock(fixedClock(time.Date(2026, 12, 7, 8, 53, 31, 0, time.Local)), time.Local)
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
	if e := c.errors(); len(e) != 0 || len(qenv.errs) != 0 {
		t.Fatalf("erros: %v %v", e, qenv.errs)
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
