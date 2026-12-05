package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/platform/shm"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A memória compartilhada (shm.c): o estado do jogo, os contadores, o
// comando, o printlog, o ErrorHandler e o PrintHandler, a criação, a
// ligação e a soltura do segmento, com o shmget, o shmat, o shmdt e o
// shmctl modelados (e registrados) no emulador e o segmento comparado
// byte a byte. Os erros sem a memória vão ao error() capturado; o Log ao
// stream do log; o printf e o puts à saída padrão.

const (
	smPtr       = 0x812770c // SHM
	smIsServer  = 0x8127708
	smVerbose   = 0x8127709
	smKey       = 0x8131c00
	smDebug     = 0x8131c5c
	smMutex     = 0x81765c0
	smPrintFunc = 0x8125720 // PrintFunction, ErrorFunction
	smErrorH    = 0x8056820
	smPrintH    = 0x80568b0
)

type shmWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	s     *shm.SHM
	lg    *logging.Logger
	seg   []byte // o segmento do lado Go (um só, como o do emulador)
	segA  uint32 // o do emulador (depois do primeiro shmat)
	errs  []string
	calls []string
	logs  []string
	out   bytes.Buffer
	seq   map[string][]any
	debug int32
	buf   uint32
}

func (w *shmWorld) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

func (w *shmWorld) pop(key string, def any) any {
	s := w.seq[key]
	if len(s) == 0 {
		return def
	}
	w.seq[key] = s[1:]
	return s[0]
}

type shmSys struct{ w *shmWorld }

func (s shmSys) Get(key, size, flags int32) (int32, int32) {
	s.w.rec(map[string]any{"fn": "shmget", "key": key, "size": uint32(size), "flags": uint32(flags)})
	p := s.w.pop("Shmget", []any{7, 0}).([]any)
	return int32(p[0].(int)), int32(p[1].(int))
}

func (s shmSys) Attach(id int32) ([]byte, bool) {
	s.w.rec(map[string]any{"fn": "shmat", "id": id})
	if s.w.pop("ShmatFail", 0).(int) != 0 {
		return nil, false
	}
	if s.w.seg == nil {
		s.w.seg = make([]byte, shm.Size)
	}
	return s.w.seg, true
}

func (s shmSys) Detach(mem []byte) bool {
	s.w.rec(map[string]any{"fn": "shmdt", "seg": b01(len(mem) > 0 && &mem[0] == &s.w.seg[0])})
	return s.w.pop("ShmdtRet", 0).(int) == 0
}

func (s shmSys) Remove(id int32) bool {
	s.w.rec(map[string]any{"fn": "shmctl", "id": id, "cmd": 0})
	return s.w.pop("ShmctlRet", 0).(int) == 0
}

func (s shmSys) Getpid() int32 { return selfPID }

type shmSem struct{ w *shmWorld }

func (s shmSem) Down() { s.w.rec(map[string]any{"fn": "Semaphore::down", "sem": smMutex}) }
func (s shmSem) Up()   { s.w.rec(map[string]any{"fn": "Semaphore::up", "sem": smMutex}) }

// texts são os textos do print e do erro (sem '%': o ErrorHandler passa o
// texto ao Log como formato).
func shmText(r *rand.Rand) string {
	return []string{"", "\n", "hello\n", "no newline", strings.Repeat("x", 125), strings.Repeat("y", 126),
		strings.Repeat("z", 127) + "\n", strings.Repeat("w", 200), "Fehler \xe4\n"}[r.IntN(9)]
}

func (w *shmWorld) step(r *rand.Rand, where string) {
	t := w.t
	w.seq = map[string][]any{}
	pairs := func() []any {
		var s []any
		for i := 0; i < 3; i++ {
			s = append(s, [][]any{{7, 0}, {7, 0}, {-1, 17}, {-1, 2}, {12, 0}}[r.IntN(5)])
		}
		return s
	}
	w.seq["Shmget"] = pairs()
	w.seq["ShmatFail"] = []any{[]int{0, 0, 0, 1}[r.IntN(4)]}
	w.seq["ShmdtRet"] = []any{[]int{0, 0, -1}[r.IntN(3)]}
	w.seq["ShmctlRet"] = []any{[]int{0, 0, -1}[r.IntN(3)]}
	qd := map[string]any{"SemRecord": 1, "ThreadsRecord": 1}
	for k, v := range w.seq {
		qd[k] = append([]any(nil), v...)
	}
	if err := w.emu.QMData(qd); err != nil {
		t.Fatal(err)
	}
	if r.IntN(10) == 0 {
		w.s.Verbose = !w.s.Verbose
		w.put(smVerbose, []byte{byte(b01(w.s.Verbose))})
	}
	if r.IntN(10) == 0 {
		w.debug = r.Int32N(5)
		w.put(smDebug, w3le(uint32(w.debug)))
	}
	if r.IntN(12) == 0 && w.s.Mem != nil { // o monitor mexe no estado
		st := r.Int32N(6) - 1 // às vezes negativo: as comparações sem sinal
		binary.LittleEndian.PutUint32(w.s.Mem[0x651c:], uint32(st))
		w.put(w.segA+0x651c, w3le(uint32(st)))
	}
	if r.IntN(15) == 0 && w.s.Mem != nil { // o printlog perto da volta
		pos := 195 + r.Int32N(5)
		binary.LittleEndian.PutUint32(w.s.Mem[0x118:], uint32(pos))
		w.put(w.segA+0x118, w3le(uint32(pos)))
	}
	var o emuclient.Result
	var goErr error
	var goRet, emuRet any
	ret := func() any { return o.EAX }
	b8 := func() any { return o.EAX&0xff != 0 }
	switch k := r.IntN(26); k {
	case 0:
		where += " InitSHM"
		v := r.IntN(2) == 0
		goErr = w.s.InitSHM(v)
		o = call(t, w.emu, "_Z7InitSHMb", b01(v))
		if w.s.Mem != nil && w.segA == 0 {
			w.segA = w.u32(smPtr)
		}
	case 1:
		where += " ExitSHM"
		w.s.ExitSHM()
		o = call(t, w.emu, "_Z7ExitSHMv")
	case 2:
		where += " InitSHMExtern"
		v := r.IntN(2) == 0
		goErr = w.s.InitSHMExtern(v)
		o = call(t, w.emu, "_Z13InitSHMExternb", b01(v))
		if w.s.Mem != nil && w.segA == 0 {
			w.segA = w.u32(smPtr)
		}
	case 3:
		where += " ExitSHMExtern"
		w.s.ExitSHMExtern()
		o = call(t, w.emu, "_Z13ExitSHMExternv")
	case 4:
		where += " DeleteSHM"
		goRet = w.s.DeleteSHM()
		o, emuRet = call(t, w.emu, "_Z9DeleteSHMv"), nil
		emuRet = b8()
	case 5:
		where += " CreateSHM"
		goErr = w.s.CreateSHM()
		o = call(t, w.emu, "_Z9CreateSHMv")
	case 6, 7:
		fns := []string{"StartGame", "CloseGame", "EndGame"}
		i := r.IntN(3)
		where += " " + fns[i]
		[]func(){w.s.StartGame, w.s.CloseGame, w.s.EndGame}[i]()
		o = call(t, w.emu, fmt.Sprintf("_Z%d%sv", len(fns[i]), fns[i]))
	case 8, 9:
		fns := []string{"LoginAllowed", "GameRunning", "GameStarting", "GameEnding"}
		i := r.IntN(4)
		where += " " + fns[i]
		goRet = []func() bool{w.s.LoginAllowed, w.s.GameRunning, w.s.GameStarting, w.s.GameEnding}[i]()
		o = call(t, w.emu, fmt.Sprintf("_Z%d%sv", len(fns[i]), fns[i]))
		emuRet = b8()
	case 10:
		where += " GetGameThreadPID"
		goRet = uint32(w.s.GetGameThreadPID())
		o = call(t, w.emu, "_Z16GetGameThreadPIDv")
		emuRet = ret()
	case 11, 12, 13:
		where += " ErrorHandler"
		text := shmText(r)
		if r.IntN(4) == 0 && w.s.Mem != nil { // perto do limite de erros
			n := uint32(0x7ffe + r.IntN(4))
			binary.LittleEndian.PutUint32(w.s.Mem[0x10c:], n)
			w.put(w.segA+0x10c, w3le(n))
		}
		w.s.ErrorHandler(text)
		o = call(t, w.emu, "_Z12ErrorHandlerPc", w.str(text))
	case 14, 15, 16, 17:
		where += " PrintHandler"
		level, text := r.Int32N(5), shmText(r)
		w.s.PrintHandler(level, text)
		o = call(t, w.emu, "_Z12PrintHandleriPc", level, w.str(text))
	case 18:
		where += " GetPrintlogPosition/Line"
		i := []int32{-1, 0, 199, 200, 200, r.Int32N(200)}[r.IntN(6)]
		goRet = fmt.Sprint(w.s.GetPrintlogPosition(), w.s.GetPrintlogLine(i) != nil)
		o1 := call(t, w.emu, "_Z19GetPrintlogPositionv")
		o = call(t, w.emu, "_Z15GetPrintlogLinei", i)
		emuRet = fmt.Sprint(int32(o1.EAX), o.EAX != 0)
		if o.EAX != 0 && o.EAX != w.segA+uint32(0x11c+i*0x80) {
			t.Fatalf("%s: linha %d no lugar errado", where, i)
		}
	case 19, 20:
		counters := []string{"ObjectCounter", "PlayersOnline", "NewbiesOnline"}
		c, op := r.IntN(3), r.IntN(3)
		name := []string{"Increment", "Decrement", "Get"}[op] + counters[c]
		where += " " + name
		switch op {
		case 0:
			[]func(){w.s.IncrementObjectCounter, w.s.IncrementPlayersOnline, w.s.IncrementNewbiesOnline}[c]()
		case 1:
			[]func(){w.s.DecrementObjectCounter, w.s.DecrementPlayersOnline, w.s.DecrementNewbiesOnline}[c]()
		default:
			goRet = []func() uint32{w.s.GetObjectCounter, func() uint32 { return uint32(w.s.GetPlayersOnline()) },
				func() uint32 { return uint32(w.s.GetNewbiesOnline()) }}[c]()
		}
		o = call(t, w.emu, fmt.Sprintf("_Z%d%sv", len(name), name))
		if op == 2 {
			emuRet = ret()
		}
	case 21:
		v := r.Uint32()
		where += " SetRoundNr/GetRoundNr"
		w.s.SetRoundNr(v)
		call(t, w.emu, "_Z10SetRoundNrm", v)
		goRet = w.s.GetRoundNr()
		o = call(t, w.emu, "_Z10GetRoundNrv")
		emuRet = ret()
	case 22, 23:
		where += " SetCommand"
		cmd := r.Int32N(4)
		text := []string{"", "kick Bob", strings.Repeat("c", 300)}[r.IntN(3)]
		p, tp := w.str(text), &text
		if r.IntN(4) == 0 {
			p, tp = 0, nil
		}
		w.s.SetCommand(cmd, tp)
		o = call(t, w.emu, "_Z10SetCommandiPc", cmd, p)
	case 24:
		where += " GetCommand/Buffer"
		goRet = fmt.Sprint(w.s.GetCommand(), w.s.GetCommandBuffer() != nil)
		o1 := call(t, w.emu, "_Z10GetCommandv")
		o = call(t, w.emu, "_Z16GetCommandBufferv")
		emuRet = fmt.Sprint(int32(o1.EAX), o.EAX != 0)
	default:
		where += " DetachSHM"
		w.s.DetachSHM()
		o = call(t, w.emu, "_Z9DetachSHMv")
	}
	w.compare(where, o, goErr, goRet, emuRet)
}

func (w *shmWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *shmWorld) u32(a uint32) uint32 {
	b, err := w.emu.Read(a, 4)
	if err != nil {
		w.t.Fatal(err)
	}
	return binary.LittleEndian.Uint32(b)
}

func (w *shmWorld) str(s string) uint32 {
	if err := w.emu.Write(w.buf, append([]byte(s), 0)); err != nil {
		w.t.Fatal(err)
	}
	return w.buf
}

func (w *shmWorld) compare(where string, o emuclient.Result, goErr error, goRet, emuRet any) {
	t := w.t
	t.Helper()
	thrown := ""
	if goErr != nil {
		thrown = goErr.Error()
	}
	if o.ThrownText() != thrown || o.Exit != nil {
		t.Fatalf("%s: exceção Go %q, original %q (saída %v)", where, thrown, o.ThrownText(), o.Exit)
	}
	var calls, logs []string
	var out strings.Builder
	for _, x := range o.Output {
		switch {
		case x[0] == "call":
			calls = append(calls, canonJSON(t, []byte(l1runes(x[1]))))
		case x[0] == "stdout":
			out.WriteString(x[1])
		case strings.HasPrefix(x[0], "log:"):
			logs = append(logs, x[0][4:]+": "+x[1])
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(w.logs, "|") != strings.Join(logs, "|") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.logs, logs)
	}
	if w.out.String() != out.String() {
		t.Fatalf("%s: saída Go %q, original %q", where, w.out.String(), out.String())
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.logs, w.errs = nil, nil, nil
	w.out.Reset()
	if fmt.Sprint(goRet) != fmt.Sprint(emuRet) {
		t.Fatalf("%s: retorno Go %v, original %v", where, goRet, emuRet)
	}
	// o ponteiro, as marcas, as saídas instaladas e o segmento
	p := w.u32(smPtr)
	if (p != 0) != (w.s.Mem != nil) || (p != 0 && p != w.segA) {
		t.Fatalf("%s: SHM Go %v, original %#x (segmento %#x)", where, w.s.Mem != nil, p, w.segA)
	}
	fl, err := w.emu.Read(smIsServer, 2)
	if err != nil {
		t.Fatal(err)
	}
	if g, e := fmt.Sprint(w.s.IsGameServer, w.s.Verbose), fmt.Sprint(fl[0] != 0, fl[1] != 0); g != e {
		t.Fatalf("%s: marcas Go %s, original %s", where, g, e)
	}
	pf, ef := w.u32(smPrintFunc), w.u32(smPrintFunc+4)
	if g, e := fmt.Sprint(w.lg.PrintFunc != nil, w.lg.ErrorFunc != nil), fmt.Sprint(pf == smPrintH, ef == smErrorH); g != e {
		t.Fatalf("%s: saídas Go %s, original %s (%#x %#x)", where, g, e, pf, ef)
	}
	if w.segA != 0 && w.seg != nil {
		e, err := w.emu.Read(w.segA, shm.Size)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(e, w.seg) {
			i := 0
			for e[i] == w.seg[i] {
				i++
			}
			t.Fatalf("%s: segmento difere em %#x: Go %q, original %q", where, i, w.seg[i:min(i+40, len(e))], e[i:min(i+40, len(e))])
		}
	}
}

func TestSHMAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13701, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		var seg []byte
		var segA uint32
		for k := lo; k < hi; k++ {
			w := &shmWorld{t: t, emu: emu, debug: 2}
			var err error
			if w.buf, err = emu.Alloc(400, nil); err != nil {
				t.Fatal(err)
			}
			key := r.Int32()
			// o segmento do emulador é um só: o mundo novo começa sem ele ligado
			w.put(smPtr, w3le(0))
			w.put(smIsServer, []byte{0, 0})
			w.put(smKey, w3le(uint32(key)))
			w.put(smDebug, w3le(uint32(w.debug)))
			w.put(smPrintFunc, make([]byte, 8))
			w.lg = &logging.Logger{}
			w.s = &shm.SHM{Sys: shmSys{w}, Key: key, DebugLevel: func() int32 { return w.debug }, Mutex: shmSem{w},
				Stdout: &w.out, Logger: w.lg, Log: func(name, text string) { w.logs = append(w.logs, name+": "+text) },
				Error: func(s string) { w.errs = append(w.errs, s) }}
			w.seg, w.segA = seg, segA // o segmento do emulador é o mesmo entre os mundos
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
			seg, segA = w.seg, w.segA
		}
	})
}
