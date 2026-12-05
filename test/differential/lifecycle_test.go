package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/platform/shm"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O ciclo de vida do servidor (main.c, fatia 3): LoadWorldConfig,
// InitAll, ExitAll, LaunchGame, DaemonInit e main, com os módulos, a
// trava, o QueryManager, os sinais, o fork, o exec e companhia registrados
// (e às vezes lançando) no emulador e a memória compartilhada de verdade.
// O teste compara as chamadas (em ordem), os erros, a saída padrão, a
// exceção, a saída do processo, os globais da configuração e o bloco.

const (
	lcWorldType = 0x8131c64
	lcAddress   = 0x8131c20
	lcPort      = 0x8131c08
	lcMaxPl     = 0x8131c88 // MaxPlayers, MaxNewbies, PremiumPlayerBuffer, PremiumNewbieBuffer
	lcDaemon    = 0x8128b10
	lcBinPath   = 0x8128c00
	lcSavePath  = 0x812fc00
	lcQMPass    = 0x8131c68
	lcExitAll   = 0x804c820
	lcHandler   = 0x804b8f0 // HandlerSigUsr1
)

type lcWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	l      *gameloop.Lifecycle
	s      *shm.SHM
	block  uint32
	calls  []string
	errs   []string
	out    strings.Builder
	exit   *int32
	seq    map[string][]int
	throw  map[string]any
	world  []int32
	conn   bool
	pauses [][3]int32 // os sinais de cada sigpause: SIGUSR1, SIGALRM e o estado do jogo
	fork   int32
	files  map[string]bool
}

func (w *lcWorld) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, "call "+canonJSON(w.t, b))
}

func (w *lcWorld) pop(key string, def int) int {
	s := w.seq[key]
	if len(s) == 0 {
		return def
	}
	w.seq[key] = s[1:]
	return s[0]
}

// step é um passo registrado que pode lançar: o texto é a exceção char*
// (InitError); o número, a RESULT (Exception de tipo 4).
func (w *lcWorld) step(m map[string]any) error {
	w.rec(m)
	switch t := w.throw[m["fn"].(string)].(type) {
	case string:
		return &gameloop.InitError{Text: t}
	case int:
		return &gameloop.Exception{Kind: 4, Value: int32(t)}
	}
	return nil
}

// panicStep é o passo que lança de dentro do jogo (o pânico chega ao main).
func (w *lcWorld) panicStep(m map[string]any) {
	if err := w.step(m); err != nil {
		if ie, ok := err.(*gameloop.InitError); ok {
			panic(&gameloop.Exception{Kind: 3, Text: ie.Text})
		}
		panic(err)
	}
}

type lcConn struct{ w *lcWorld }

func (c lcConn) Connected() bool { return c.w.conn }
func (c lcConn) Close()          {}
func (c lcConn) LoadWorldConfig(cfg *gameloop.WorldConfig) int32 {
	c.w.rec(map[string]any{"fn": "loadWorldConfig"})
	if r := c.w.pop("loadWorldConfigRet", 0); r != 0 {
		return int32(r)
	}
	v := c.w.world
	*cfg = gameloop.WorldConfig{WorldType: v[0], RebootTime: v[1], IP: [4]int32{v[2], v[3], v[4], v[5]}, Port: v[6],
		MaxPlayers: v[7], PremiumPlayerBuffer: v[8], MaxNewbies: v[9], PremiumNewbieBuffer: v[10]}
	return 0
}

type lcEnv struct{ w *lcWorld }

func (e lcEnv) ReadConfig() error            { return e.w.step(map[string]any{"fn": "ReadConfig"}) }
func (e lcEnv) QueryManagerPassword() string { return "synthetic" }
func (e lcEnv) SetQueryManagerLoginData(t int32, pw string) {
	e.w.step(map[string]any{"fn": "SetQueryManagerLoginData", "type": t, "password": pw})
}
func (e lcEnv) NewQueryConnection(size int32) gameloop.WorldConfigConn {
	b, _ := json.Marshal(map[string]any{"method": "connect", "bufsize": size})
	e.w.calls = append(e.w.calls, "qm "+canonJSON(e.w.t, b))
	return lcConn(e)
}
func (e lcEnv) InitSHM(v bool) error {
	return e.w.step(map[string]any{"fn": "InitSHM", "verbose": b01(v)})
}
func (e lcEnv) LockGame() error     { return e.w.step(map[string]any{"fn": "LockGame"}) }
func (e lcEnv) UnlockGame()         { e.w.step(map[string]any{"fn": "UnlockGame"}) }
func (e lcEnv) InitLog(name string) { e.w.step(map[string]any{"fn": "InitLog", "name": name}) }
func (e lcEnv) SeedRandom()         {}
func (e lcEnv) InitSignalHandler()  { e.w.step(map[string]any{"fn": "InitSignalHandler"}) }
func (e lcEnv) Init(m string) error { return e.w.step(map[string]any{"fn": m}) }
func (e lcEnv) Exit(m string)       { e.w.step(map[string]any{"fn": m}) }
func (e lcEnv) ExitMap(save bool)   { e.w.step(map[string]any{"fn": "ExitMap", "save": b01(save)}) }
func (e lcEnv) Handle(sig int32, h gameloop.Handler) bool {
	flags := saRestart
	if sig == 14 {
		flags = saInterrup
	}
	addr := sgHandlerAddr[h]
	if h == gameloop.HandlerUsr1 {
		addr = lcHandler
	}
	e.w.rec(map[string]any{"fn": "sigaction", "sig": sig, "handler": addr, "flags": flags})
	return true
}
func (e lcEnv) SetTimer(usec int32) {
	e.w.rec(map[string]any{"fn": "setitimer", "which": 0, "isec": 0, "iusec": 0, "sec": 0, "usec": usec})
}
func (e lcEnv) StartGame()          { e.w.s.StartGame() }
func (e lcEnv) EndGame()            { e.w.s.EndGame() }
func (e lcEnv) GameRunning() bool   { return e.w.s.GameRunning() }
func (e lcEnv) LogoutAllPlayers()   { e.w.rec(map[string]any{"fn": "LogoutAllPlayers"}) }
func (e lcEnv) ReceiveData()        { e.w.panicStep(map[string]any{"fn": "ReceiveData"}) }
func (e lcEnv) SigBlock(mask int32) { e.w.rec(map[string]any{"fn": "sigblock", "mask": mask}) }
func (e lcEnv) SigPause() {
	e.w.rec(map[string]any{"fn": "sigpause"})
	if len(e.w.pauses) == 0 {
		e.w.t.Fatal("sigpause sem roteiro")
	}
	p := e.w.pauses[0]
	e.w.pauses = e.w.pauses[1:]
	e.w.l.Signals.Usr1Counter, e.w.l.Signals.AlarmCounter = p[0], p[1]
	binary.LittleEndian.PutUint32(e.w.s.Mem[0x651c:], uint32(p[2]))
}
func (e lcEnv) Getpid() int32 { return selfPID }
func (e lcEnv) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": text})
}
func (e lcEnv) Puts(text string)  { e.w.out.WriteString(text + "\n") }
func (e lcEnv) Error(text string) { e.w.errs = append(e.w.errs, text) }
func (e lcEnv) Quit(code int32) {
	e.w.exit = &code
	panic(lcQuit{})
}
func (e lcEnv) AtExit(fn func()) { e.w.rec(map[string]any{"fn": "atexit", "func": lcExitAll}) }
func (e lcEnv) Fork() int32      { return e.w.fork }
func (e lcEnv) Setsid()          { e.w.rec(map[string]any{"fn": "setsid"}) }
func (e lcEnv) Umask(m int32)    { e.w.rec(map[string]any{"fn": "umask", "mask": m}) }
func (e lcEnv) Chdir(p string)   { e.w.rec(map[string]any{"fn": "chdir", "path": p}) }
func (e lcEnv) OpenMax() int32 {
	e.w.rec(map[string]any{"fn": "sysconf", "name": 4})
	return int32(e.w.pop("Sysconf", 4))
}
func (e lcEnv) CloseFD(fd int32)              { e.w.rec(map[string]any{"fn": "close", "fd": fd}) }
func (e lcEnv) FileExists(p string) bool      { return e.w.files[p] }
func (e lcEnv) Execv(p string, args []string) { e.w.rec(map[string]any{"fn": "execv", "path": p}) }

// lcQuit para o lado Go no exit(), como o processo do original.
type lcQuit struct{}

func (w *lcWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *lcWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// goRun roda o lado Go, parando no exit() (lcQuit).
func (w *lcWorld) goRun(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(lcQuit); !ok {
				panic(r)
			}
		}
	}()
	fn()
}

func (w *lcWorld) setup(r *rand.Rand) map[string]any {
	steps := []string{"ReadConfig", "InitSHM", "LockGame", "InitConnections", "InitWriter", "InitMap", "InitHouses", "ApplyPatches",
		"ReceiveData", "AdvanceGame"}
	w.throw = map[string]any{}
	if r.IntN(3) == 0 {
		name := steps[r.IntN(len(steps))]
		w.throw[name] = []any{"cannot do " + name, -1, 3}[r.IntN(3)]
	}
	ipByte := func() int32 { return []int32{r.Int32N(256), r.Int32N(256), -1, 12345}[r.IntN(4)] } // fora da faixa: o endereço passa de 15
	w.world = []int32{r.Int32N(3), r.Int32N(1440), 10, ipByte(), ipByte(), 1 + r.Int32N(254), 7171, r.Int32N(1000),
		r.Int32N(100), r.Int32N(100), r.Int32N(100)}
	w.conn = r.IntN(8) != 0
	w.seq = map[string][]int{"loadWorldConfigRet": {[]int{0, 0, 0, 1}[r.IntN(4)]}, "Sysconf": {[]int{0, 3, 5, -1}[r.IntN(4)]}}
	// os sinais do laço: alguns dados e batidas, e o fim
	w.pauses = nil
	var acts []any
	for i, n := 0, r.IntN(4); i <= n; i++ {
		u, a, st := r.Int32N(2), r.Int32N(3), int32(1)
		if i == n {
			a, st = 1, 3
		}
		w.pauses = append(w.pauses, [3]int32{u, a, st})
		acts = append(acts, []any{[]any{sgUsr1, u}, []any{sgUsr1 + 4, a}, []any{w.block + 0x651c, st}})
	}
	if err := w.emu.QMSet(map[string]int{"connect": b01(!w.conn)}); err != nil {
		w.t.Fatal(err)
	}
	return map[string]any{"ThreadsRecord": 1, "CloseRet": []int{}, "Throw": w.throw, "WorldConfig": w.world,
		"loadWorldConfigRet": w.seq["loadWorldConfigRet"], "Sysconf": w.seq["Sysconf"], "Sigpause": acts}
}

func (w *lcWorld) op(r *rand.Rand, where string) {
	t := w.t
	l := w.l
	if err := w.emu.QMData(w.setup(r)); err != nil {
		t.Fatal(err)
	}
	// o estado de antes
	st := r.Int32N(4)
	binary.LittleEndian.PutUint32(w.s.Mem[0x651c:], uint32(st))
	w.put(w.block+0x651c, w3le(uint32(st)))
	l.Clock.SaveMapOn = r.IntN(2) == 0
	w.put(glRebootF, []byte{byte(b01(l.Clock.SaveMapOn)), byte(b01(l.Clock.Reboot))})
	l.BeADaemon = r.IntN(2) == 0
	w.put(lcDaemon, []byte{byte(b01(l.BeADaemon))})
	w.fork = []int32{0, 0, 1234, -1}[r.IntN(4)]
	if err := w.emu.OS(map[string]any{"fork_result": w.fork}); err != nil {
		t.Fatal(err)
	}
	var o emuclient.Result
	var goErr error
	var goRet, emuRet any
	switch k := r.IntN(6); k {
	case 0:
		where += " LoadWorldConfig"
		w.goRun(func() { goErr = l.LoadWorldConfig() })
		o = call(t, w.emu, "_Z15LoadWorldConfigv")
	case 1:
		where += " InitAll"
		w.goRun(func() { goErr = l.InitAll() })
		o = call(t, w.emu, "_Z7InitAllv")
	case 2:
		where += " ExitAll"
		w.goRun(l.ExitAll)
		o = call(t, w.emu, "_Z7ExitAllv")
	case 3:
		where += " LaunchGame"
		w.goRun(func() {
			defer func() {
				if r := recover(); r != nil {
					x, ok := r.(*gameloop.Exception)
					if !ok {
						panic(r)
					}
					goErr = x
				}
			}()
			l.LaunchGame()
		})
		o = call(t, w.emu, "_Z10LaunchGamev")
	case 4:
		nofork := r.IntN(2) == 0
		where += fmt.Sprintf(" DaemonInit(%v)", nofork)
		w.goRun(func() { goRet = l.DaemonInit(nofork) })
		o = call(t, w.emu, "_Z10DaemonInitb", b01(nofork))
		emuRet = int32(o.EAX)
		if w.exit != nil {
			goRet, emuRet = nil, nil
		}
	default:
		args := []string{"game"}
		for i, n := 0, r.IntN(3); i < n; i++ {
			args = append(args, []string{"daemon", "nofork", "x", "daemonx"}[r.IntN(4)])
		}
		w.files = map[string]bool{"/bin/reboot-daily": r.IntN(2) == 0}
		files := map[string]any{}
		if w.files["/bin/reboot-daily"] {
			files["/bin/reboot-daily"] = hex.EncodeToString([]byte("#!/bin/sh\n"))
		} else if err := w.emu.OS(map[string]any{"clear": true}); err != nil {
			t.Fatal(err)
		}
		if err := w.emu.OS(map[string]any{"files": files, "fork_result": w.fork}); err != nil {
			t.Fatal(err)
		}
		where += fmt.Sprintf(" main%v", args)
		var ptrs []uint32
		for _, a := range args {
			p, err := w.emu.Alloc(16, append([]byte(a), 0))
			if err != nil {
				t.Fatal(err)
			}
			ptrs = append(ptrs, p)
		}
		argv, err := w.emu.Alloc(4*len(ptrs)+4, w3le(append(ptrs, 0)...))
		if err != nil {
			t.Fatal(err)
		}
		w.goRun(func() {
			defer func() { // a exceção que sai do main
				if r := recover(); r != nil {
					x, ok := r.(*gameloop.Exception)
					if !ok {
						panic(r)
					}
					goErr, goRet = x, nil
				}
			}()
			goRet = l.Main(args)
		})
		o = call(t, w.emu, "main", int32(len(args)), argv)
		emuRet = int32(o.EAX)
		if w.exit != nil || o.Thrown != nil {
			goRet, emuRet = nil, nil
		}
	}
	w.compare(where, o, goErr, goRet, emuRet)
}

func (w *lcWorld) compare(where string, o emuclient.Result, goErr error, goRet, emuRet any) {
	t := w.t
	t.Helper()
	thrown := ""
	if goErr != nil {
		thrown = goErr.Error()
		if x, ok := goErr.(*gameloop.Exception); ok && x.Kind == 4 {
			thrown = fmt.Sprint(x.Value)
		}
	}
	if o.Thrown != nil && o.ThrownText() == "" { // a RESULT
		if o.Thrown.Value == nil {
			t.Fatalf("%s: exceção sem valor %v", where, o.Thrown)
		}
	}
	if got := o.ThrownText(); got != thrown {
		t.Fatalf("%s: exceção Go %q, original %q", where, thrown, got)
	}
	if (o.Exit != nil) != (w.exit != nil) || (o.Exit != nil && int32(*o.Exit) != *w.exit) {
		t.Fatalf("%s: saída Go %v, original %v", where, w.exit, o.Exit)
	}
	w.exit = nil
	var calls []string
	var out strings.Builder
	for _, x := range o.Output {
		switch x[0] {
		case "call", "qm":
			calls = append(calls, x[0]+" "+canonJSON(t, []byte(l1runes(x[1]))))
		case "stdout":
			out.WriteString(x[1])
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	if w.out.String() != out.String() {
		t.Fatalf("%s: saída padrão Go %q, original %q", where, w.out.String(), out.String())
	}
	w.calls, w.errs = nil, nil
	w.out.Reset()
	if fmt.Sprint(goRet) != fmt.Sprint(emuRet) {
		t.Fatalf("%s: retorno Go %v, original %v", where, goRet, emuRet)
	}
	l := w.l
	v := func(a uint32) int32 { return int32(binary.LittleEndian.Uint32(w.get(a, 4))) }
	g := fmt.Sprint(l.World.WorldType, l.Clock.RebootTime, l.World.Port, l.World.MaxPlayers, l.World.MaxNewbies,
		l.World.PremiumPlayerBuffer, l.World.PremiumNewbieBuffer, l.Address, l.Clock.SaveMapOn, l.Clock.Reboot, l.BeADaemon,
		l.Signals.Usr1Counter, l.Signals.AlarmCounter)
	fl := w.get(glRebootF, 2)
	cb := w.get(sgUsr1, 8)
	e := fmt.Sprint(v(lcWorldType), v(glReboot), v(lcPort), v(lcMaxPl), v(lcMaxPl+4), v(lcMaxPl+8), v(lcMaxPl+12),
		cString(w.get(lcAddress, 16)), fl[0] != 0, fl[1] != 0, w.get(lcDaemon, 1)[0] != 0,
		int32(binary.LittleEndian.Uint32(cb)), int32(binary.LittleEndian.Uint32(cb[4:])))
	if g != e {
		t.Fatalf("%s: estado Go %s, original %s", where, g, e)
	}
	if !bytes.Equal(w.get(w.block, shm.Size), w.s.Mem) {
		t.Fatalf("%s: a memória compartilhada difere", where)
	}
}

func TestLifecycleAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 400
	if testing.Short() {
		worlds, ops = 2, 100
	}
	inShards(t, 2, worlds, 14001, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		stubs := []string{"_Z5printiPcz", "_Z16LogoutAllPlayersv", "_Z24SetQueryManagerLoginDataiPc", "_Z7InitSHMb",
			"_Z7InitLogPc", "_Z7ExitMapb", "_Z11AdvanceGamei", "atexit",
			"_ZN23TQueryManagerConnection15loadWorldConfigERiS0_PiS0_S0_S0_S0_S0_"}
		for _, n := range []string{"ReadConfig", "LockGame", "UnlockGame", "InitSignalHandler", "InitConnections", "InitCommunication",
			"InitStrings", "InitWriter", "InitReader", "InitObjects", "InitMap", "InitInfo", "InitMoveUse", "InitMagic", "InitCr",
			"InitHouses", "ApplyPatches", "ExitCr", "ExitMagic", "ExitMoveUse", "ExitInfo", "ExitHouses", "ExitObjects", "ExitReader",
			"ExitWriter", "ExitStrings", "ExitCommunication", "ExitConnections", "ExitSHM", "ReceiveData"} {
			stubs = append(stubs, fmt.Sprintf("_Z%d%sv", len(n), n))
		}
		for _, fn := range stubs {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &lcWorld{t: t, emu: emu}
			var err error
			if w.block, err = emu.Alloc(shm.Size, nil); err != nil {
				t.Fatal(err)
			}
			w.put(w.block, make([]byte, shm.Size))
			w.put(smPtr, w3le(w.block))
			w.put(lcBinPath, []byte("/bin\x00"))
			w.put(lcSavePath, []byte("/save\x00"))
			w.put(lcQMPass, []byte("synthetic\x00")) // a senha do QueryManager (sintética)
			w.put(glBeat, w3le(50))
			w.put(glReboot, w3le(0))
			w.put(lcWorldType, w3le(0))
			w.put(lcPort, w3le(0))
			w.put(lcMaxPl, make([]byte, 16))
			w.put(lcAddress, make([]byte, 16))
			w.put(sgUsr1, make([]byte, 8))
			w.s = &shm.SHM{Mem: make([]byte, shm.Size), Error: func(s string) { w.errs = append(w.errs, s) }}
			clock := gameloop.NewClock(nil)
			clock.Beat = 50
			sg := &gameloop.Signals{Env: lcSignals{w}, Clock: clock}
			w.l = &gameloop.Lifecycle{Env: lcEnv{w}, Clock: clock, Signals: sg, SavePath: "/save", BinPath: "/bin"}
			w.l.Advance = func(d int32) { w.panicStep(map[string]any{"fn": "AdvanceGame", "delay": d}) }
			for i := 0; i < ops; i++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}

// lcSignals são os sinais do ciclo de vida (o InitTime e o ExitTime).
type lcSignals struct{ w *lcWorld }

func (s lcSignals) Handle(sig int32, h gameloop.Handler) bool { return lcEnv(s).Handle(sig, h) }
func (s lcSignals) SetTimer(usec int32)                       { lcEnv(s).SetTimer(usec) }
func (s lcSignals) SignalName(sig int32) string               { return "" }
func (s lcSignals) Print(level int32, text string)            { lcEnv(s).Print(level, text) }
func (s lcSignals) Error(text string)                         { lcEnv(s).Error(text) }
func (s lcSignals) AbortWriter()                              {}
func (s lcSignals) EndGame()                                  { s.w.s.EndGame() }
func (s lcSignals) CloseGame()                                { s.w.s.CloseGame() }
func (s lcSignals) LogoutAllPlayers()                         { lcEnv(s).LogoutAllPlayers() }
func (s lcSignals) GetRealTime() (int32, int32)               { return 0, 0 }
func (s lcSignals) Exit(code int32)                           { lcEnv(s).Quit(code) }
