package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/platform/shm"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O tempo e os sinais (main.c, fatia 2): a batida pelo SIGALRM, os
// tratadores (o fim, o fim com contagem, a thread de escrita, o erro) e a
// instalação de todos, com o handler() de verdade sobre o sigaction e o
// setitimer modelados (e registrados) no emulador, o print, o AbortWriter
// e o LogoutAllPlayers registrados e a memória compartilhada de verdade.

const (
	sgSiglist  = 0x8128820
	sgUsr1     = 0x8128b14 // SigUsr1Counter, SigAlarmCounter
	saRestart  = 0x10000000
	saInterrup = 0x20000000
)

var sgHandlerAddr = map[gameloop.Handler]uint32{
	gameloop.HandlerDefault: 0, gameloop.HandlerIgnore: 1, gameloop.HandlerAlarm: 0x804b780,
	gameloop.HandlerHup: 0x804b8b0, gameloop.HandlerTerminate: 0x804b900, gameloop.HandlerAbort: 0x804b8c0,
}

type sgWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	sg     *gameloop.Signals
	s      *shm.SHM
	block  uint32
	calls  []string
	errs   []string
	exited bool
	seq    map[string][]int
	times  [][2]int32
}

func (w *sgWorld) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

func (w *sgWorld) pop(key string) int {
	s := w.seq[key]
	if len(s) == 0 {
		return 0
	}
	w.seq[key] = s[1:]
	return s[0]
}

type sgEnv struct{ w *sgWorld }

func (e sgEnv) Handle(sig int32, h gameloop.Handler) bool {
	flags := saRestart
	if sig == 14 {
		flags = saInterrup
	}
	e.w.rec(map[string]any{"fn": "sigaction", "sig": sig, "handler": sgHandlerAddr[h], "flags": flags})
	if e.w.pop("SigactionRet") != 0 {
		return false
	}
	return e.w.pop("SigactionOld") != -1
}
func (e sgEnv) SetTimer(usec int32) {
	e.w.rec(map[string]any{"fn": "setitimer", "which": 0, "isec": 0, "iusec": 0, "sec": 0, "usec": usec})
}
func (e sgEnv) SignalName(sig int32) string { return sgName(int(sig)) }

// sgName é o nome do sinal no teste (o 31 é longo: o texto passa de 127 bytes).
func sgName(i int) string {
	if i == 31 {
		return strings.Repeat("L", 150)
	}
	return fmt.Sprintf("Signal %d", i)
}
func (e sgEnv) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": text})
}
func (e sgEnv) Error(text string) { e.w.errs = append(e.w.errs, text) }
func (e sgEnv) AbortWriter()      { e.w.rec(map[string]any{"fn": "AbortWriter"}) }
func (e sgEnv) EndGame()          { e.w.s.EndGame() }
func (e sgEnv) CloseGame()        { e.w.s.CloseGame() }
func (e sgEnv) LogoutAllPlayers() { e.w.rec(map[string]any{"fn": "LogoutAllPlayers"}) }
func (e sgEnv) Exit(code int32)   { e.w.exited = true }
func (e sgEnv) GetRealTime() (int32, int32) {
	if len(e.w.times) == 0 {
		return 0, 0
	}
	t := e.w.times[0]
	e.w.times = e.w.times[1:]
	return t[0], t[1]
}

func (w *sgWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *sgWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *sgWorld) step(r *rand.Rand, where string) {
	t := w.t
	c := w.sg.Clock
	if r.IntN(8) == 0 { // o estado de antes
		c.Beat, c.RebootTime = []int32{50, 100, 1000}[r.IntN(3)], r.Int32N(1440)
		c.Reboot, c.SaveMapOn = r.IntN(2) == 0, r.IntN(2) == 0
		w.sg.AlarmCounter, w.sg.Usr1Counter = r.Int32N(5), r.Int32N(5)
		st := r.Int32N(4)
		binary.LittleEndian.PutUint32(w.s.Mem[0x651c:], uint32(st))
		w.put(w.block+0x651c, w3le(uint32(st)))
		w.put(glBeat, w3le(uint32(c.Beat)))
		w.put(glReboot, w3le(uint32(c.RebootTime)))
		w.put(glRebootF, []byte{byte(b01(c.SaveMapOn)), byte(b01(c.Reboot))})
		w.put(sgUsr1, w3le(uint32(w.sg.Usr1Counter), uint32(w.sg.AlarmCounter)))
	}
	w.seq = map[string][]int{}
	for i := 0; i < 30; i++ {
		w.seq["SigactionRet"] = append(w.seq["SigactionRet"], []int{0, 0, 0, 0, 0, 0, 0, -1}[r.IntN(8)])
		w.seq["SigactionOld"] = append(w.seq["SigactionOld"], []int{0, 1, -1, 0}[r.IntN(4)])
	}
	h, m := r.Int32N(24), r.Int32N(60)
	w.times = [][2]int32{{h, m}}
	if err := w.emu.QMData(map[string]any{"ThreadsRecord": 1, "SigactionRet": w.seq["SigactionRet"],
		"SigactionOld": w.seq["SigactionOld"], "RealTime": [][]int32{{h, m}}}); err != nil {
		t.Fatal(err)
	}
	sig := []int32{1, 2, 3, 6, 9, 11, 14, 15, 24, 25, 30, 31}[r.IntN(12)]
	var o emuclient.Result
	exit := false
	switch r.IntN(11) {
	case 0:
		where += " HandlerSigAlarm"
		w.sg.HandlerSigAlarm()
		o = call(t, w.emu, "_Z15HandlerSigAlarmi", int32(14))
	case 1:
		where += " TimeReset"
		w.sg.TimeReset()
		o = call(t, w.emu, "_Z9TimeResetv")
	case 2:
		where += " InitTime"
		w.sg.InitTime()
		o = call(t, w.emu, "_Z8InitTimev")
	case 3:
		where += " ExitTime"
		w.sg.ExitTime()
		o = call(t, w.emu, "_Z8ExitTimev")
	case 4:
		where += " SigHupHandler"
		w.sg.SigHupHandler()
		o = call(t, w.emu, "_Z13SigHupHandleri", int32(1))
	case 5:
		where += " SigAbortHandler"
		w.sg.SigAbortHandler()
		o = call(t, w.emu, "_Z15SigAbortHandleri", int32(6))
	case 6:
		where += " HandlerSigUsr1"
		w.sg.HandlerSigUsr1()
		o = call(t, w.emu, "_Z14HandlerSigUsr1i", int32(10))
	case 7, 8:
		where += fmt.Sprintf(" DefaultHandler(%d)", sig)
		w.sg.DefaultHandler(sig)
		o = call(t, w.emu, "_Z14DefaultHandleri", sig)
	case 9:
		where += fmt.Sprintf(" ErrorHandler(%d)", sig)
		w.sg.ErrorHandler(sig)
		o = call(t, w.emu, "_Z12ErrorHandleri", sig)
		exit = true
	default:
		if r.IntN(2) == 0 {
			where += " InitSignalHandler"
			w.sg.InitSignalHandler()
			o = call(t, w.emu, "_Z17InitSignalHandlerv")
		} else {
			where += " ExitSignalHandler"
			w.sg.ExitSignalHandler()
			o = call(t, w.emu, "_Z17ExitSignalHandlerv")
		}
	}
	if o.Thrown != nil || (o.Exit != nil) != exit || w.exited != exit {
		t.Fatalf("%s: o original lançou %v / saiu %v (Go saiu %v)", where, o.Thrown, o.Exit, w.exited)
	}
	w.exited = false
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			calls = append(calls, canonJSON(t, []byte(x[1])))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
	cb := w.get(sgUsr1, 8)
	g := fmt.Sprint(w.sg.Usr1Counter, w.sg.AlarmCounter, c.RebootTime, c.SaveMapOn, c.Reboot)
	e := fmt.Sprint(int32(binary.LittleEndian.Uint32(cb)), int32(binary.LittleEndian.Uint32(cb[4:])),
		int32(binary.LittleEndian.Uint32(w.get(glReboot, 4))), w.get(glRebootF, 1)[0] != 0, w.get(glRebootF+1, 1)[0] != 0)
	if g != e {
		t.Fatalf("%s: estado Go %s, original %s", where, g, e)
	}
	if !bytes.Equal(w.get(w.block, shm.Size), w.s.Mem) {
		t.Fatalf("%s: a memória compartilhada difere", where)
	}
}

func TestGameSignalsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13901, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11AbortWriterv", "_Z16LogoutAllPlayersv", "_Z11GetRealTimeRiS_"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		// os nomes dos sinais (sys_siglist)
		table := make([]byte, 4*64)
		for i := 0; i < 64; i++ {
			a, err := emu.Alloc(160, append([]byte(sgName(i)), 0))
			if err != nil {
				t.Fatal(err)
			}
			binary.LittleEndian.PutUint32(table[4*i:], a)
		}
		if err := emu.Write(sgSiglist, table); err != nil {
			t.Fatal(err)
		}
		for k := lo; k < hi; k++ {
			w := &sgWorld{t: t, emu: emu}
			var err error
			if w.block, err = emu.Alloc(shm.Size, nil); err != nil {
				t.Fatal(err)
			}
			w.put(w.block, make([]byte, shm.Size))
			w.put(smPtr, w3le(w.block))
			w.s = &shm.SHM{Mem: make([]byte, shm.Size), Error: func(s string) { w.errs = append(w.errs, s) }}
			clock := gameloop.NewClock(nil)
			clock.Beat = 50
			w.sg = &gameloop.Signals{Env: sgEnv{w}, Clock: clock}
			w.put(glBeat, w3le(50))
			w.put(glReboot, w3le(0))
			w.put(glRebootF, []byte{0, 0})
			w.put(sgUsr1, make([]byte, 8))
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
