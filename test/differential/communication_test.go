package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A comunicação (communication.c, fatia 1): a carga da rede, o lag, o
// contador das conexões ativas e a fila de espera, com as funções de
// verdade do original. O teste compara o retorno, as chamadas, os prints,
// os logs, as globais (o histórico, os contadores, o lag, o adiamento) e a
// fila (percorrida a partir de WaitinglistHead).

const (
	cmHistory     = 0xeb41e40
	cmPointer     = 0xeb423e0 // e os 5 seguintes: TotalLoad, TotalSend, TotalRecv, LagEnd, Earliest
	cmLastRecv    = 0x81283cc
	cmActive      = 0xa67f9fc
	cmHead        = 0xeb42400
	cmStore       = 0xeb423f8 // Waitinglist: a lista dos blocos e a lista livre
	cmMaxPlayers  = 0x8131c88 // e MaxNewbies, PremiumPlayerBuffer, PremiumNewbieBuffer
	cmConnState   = 0x4820
	cmConnStamp   = 0x4854
	cmConnsTested = 8
)

var cmNames = []string{"Ana", "ANA", "Bob Smith", "bob smith", "J\xf6rg", "Carla", "Dino", "Eva Maria Longname"}

type cmWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	c      *communication.Comm
	tab    *connection.Table
	round  uint32
	online int32
	newb   int32
	orders int32
	calls  []string
	logs   []string
	name   uint32 // o buffer do nome
	outs   uint32 // os parâmetros de saída
}

// cmEnv é o communication.Env e o connection.Env do lado Go.
type cmEnv struct{ w *cmWorld }

func (e cmEnv) Round() uint32       { return e.w.round }
func (e cmEnv) InitLog(name string) {}
func (e cmEnv) Log(file, text string) {
	e.w.logs = append(e.w.logs, file+": "+text)
}
func (e cmEnv) Print(level int32, text string) {
	e.w.calls = append(e.w.calls, canon(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)}))
}
func (e cmEnv) PlayersOnline() int32    { return e.w.online }
func (e cmEnv) NewbiesOnline() int32    { return e.w.newb }
func (e cmEnv) OrderBufferSpace() int32 { return e.w.orders }

// o resto de connection.Env (EmergencyPing só usa Round)
func (e cmEnv) Error(text string)                                    { e.w.t.Fatalf("erro inesperado %q", text) }
func (e cmEnv) PlayerExists(id uint32) bool                          { return false }
func (e cmEnv) ClearConnection(id uint32)                            {}
func (e cmEnv) StartLogout(id uint32, force, flag bool)              {}
func (e cmEnv) PlayerPosition(id uint32) (int32, int32, int32, bool) { return 0, 0, 0, false }
func (e cmEnv) GetPID() int32                                        { return 1000 }
func (e cmEnv) PeerAddress(s int32) string                           { return "" }
func (e cmEnv) Rand() uint32                                         { return 0 }
func (e cmEnv) Kill(pid, sig int32)                                  {}

func newCmWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cmWorld {
	t.Helper()
	w := &cmWorld{t: t, emu: emu, c: &communication.Comm{}, tab: &connection.Table{}}
	var err error
	if w.name, err = emu.Alloc(64, nil); err != nil {
		t.Fatal(err)
	}
	if w.outs, err = emu.Alloc(16, nil); err != nil {
		t.Fatal(err)
	}
	w.c.Config = communication.Config{
		MaxPlayers: []int32{60, 100, 900}[r.IntN(3)], PremiumPlayerBuffer: []int32{0, 10, 50}[r.IntN(3)],
		MaxNewbies: []int32{5, 30, 200}[r.IntN(3)], PremiumNewbieBuffer: []int32{0, 3, 20}[r.IntN(3)],
	}
	cfg := []uint32{uint32(w.c.MaxPlayers), uint32(w.c.MaxNewbies), uint32(w.c.PremiumPlayerBuffer), uint32(w.c.PremiumNewbieBuffer)}
	w.write(cmMaxPlayers, cfg...)
	w.round = 1000 + r.Uint32N(4000)
	// o que InitLoadHistory não zera vem do mundo anterior
	w.c.LastRecv, w.c.ActiveConnections = int32(w.read(cmLastRecv, 1)[0]), int32(w.read(cmActive, 1)[0])
	w.step(r, "início", 0) // InitLoadHistory
	return w
}

func (w *cmWorld) write(addr uint32, vs ...uint32) {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *cmWorld) read(addr uint32, n int) []uint32 {
	b, err := w.emu.Read(addr, 4*n)
	if err != nil {
		w.t.Fatal(err)
	}
	vs := make([]uint32, n)
	for i := range vs {
		vs[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return vs
}

func (w *cmWorld) setName(s string) uint32 {
	if err := w.emu.Write(w.name, append([]byte(s), 0)); err != nil {
		w.t.Fatal(err)
	}
	return w.name
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// prepare sorteia a rodada, os contadores do jogo e, às vezes, o adiamento
// e as conexões do teste.
func (w *cmWorld) prepare(r *rand.Rand) {
	w.round += r.Uint32N(4)
	if r.IntN(30) == 0 {
		w.round += r.Uint32N(70)
	}
	w.online = []int32{0, 3, 10, 49, 50, 55, 80, 95, 200, 890}[r.IntN(10)] + r.Int32N(3)
	w.newb = r.Int32N(w.c.MaxNewbies + 5)
	if r.IntN(4) == 0 { // as fronteiras da lotação
		w.online, w.newb = w.c.MaxPlayers-r.Int32N(4), w.c.MaxNewbies-r.Int32N(4)
	}
	w.orders = []int32{1000, 100, 60, 52}[r.IntN(4)]
	if r.IntN(15) == 0 {
		w.c.EarliestFreeAccountAdmissionRound = w.round - 20 + r.Uint32N(60)
		if r.IntN(3) == 0 { // a espera no limite (240)
			w.c.EarliestFreeAccountAdmissionRound = w.round + 232 + r.Uint32N(12)
		}
		w.write(cmPointer+20, w.c.EarliestFreeAccountAdmissionRound)
	}
	if r.IntN(10) == 0 {
		for i := 0; i < cmConnsTested; i++ {
			c := &w.tab.Conns[i]
			c.State = r.Int32N(8)
			c.TimeStamp = w.round - []uint32{0, 50, 79, 80, 81, 200}[r.IntN(6)]
			w.write(cnAddr(i)+cmConnState, uint32(c.State))
			w.write(cnAddr(i)+cmConnStamp, c.TimeStamp)
		}
	}
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		w.t.Fatal(err)
	}
	if err := w.emu.QMData(map[string]any{"PlayersOnline": w.online, "NewbiesOnline": w.newb, "OrderBufferSpace": w.orders}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *cmWorld) step(r *rand.Rand, where string, k int) {
	t := w.t
	w.prepare(r)
	env := cmEnv{w}
	name := cmNames[r.IntN(len(cmNames))]
	free, newbie := r.IntN(2) == 0, r.IntN(2) == 0
	var o emuclient.Result
	var goRet any
	var emuRet func() any
	switch k {
	case 0:
		where += " InitLoadHistory"
		o = call(t, w.emu, "_Z15InitLoadHistoryv")
		w.c.InitLoadHistory(env)
	case 1:
		where += " LagDetected"
		o = call(t, w.emu, "_Z11LagDetectedv")
		goRet, emuRet = w.c.LagDetected(env), func() any { return o.EAX&0xff != 0 }
	case 2, 3, 4:
		amount := []int32{0, 50, 1000, 30000, 200000}[r.IntN(5)] + r.Int32N(100)
		sent := r.IntN(3) == 0
		where += fmt.Sprintf(" NetLoad(%d, %v)", amount, sent)
		o = call(t, w.emu, "_Z7NetLoadib", amount, b2u(sent))
		w.c.NetLoad(amount, sent)
	case 5:
		where += " NetLoadSummary"
		o = call(t, w.emu, "_Z14NetLoadSummaryv")
		w.c.NetLoadSummary(env)
	case 6, 7, 8:
		where += " NetLoadCheck"
		o = call(t, w.emu, "_Z12NetLoadCheckv")
		w.c.NetLoadCheck(env, w.tab, env, func(c *connection.Conn) {
			for i := range w.tab.Conns {
				if &w.tab.Conns[i] == c {
					w.calls = append(w.calls, canon(map[string]any{"fn": "SendPing", "conn": cnAddr(i)}))
				}
			}
		})
	case 9:
		if r.IntN(2) == 0 {
			where += " IncrementActiveConnections"
			o = call(t, w.emu, "_Z26IncrementActiveConnectionsv")
			w.c.IncrementActiveConnections()
		} else {
			where += " DecrementActiveConnections"
			o = call(t, w.emu, "_Z26DecrementActiveConnectionsv")
			w.c.DecrementActiveConnections()
		}
	case 10, 11, 12:
		next := w.round - r.Uint32N(8)
		where += fmt.Sprintf(" InsertWaitinglistEntry(%q, %d, %v, %v)", name, next, free, newbie)
		o = call(t, w.emu, "_Z22InsertWaitinglistEntryPcmbb", w.setName(name), next, b2u(free), b2u(newbie))
		w.c.InsertWaitinglistEntry(name, next, free, newbie, env)
	case 13:
		where += fmt.Sprintf(" DeleteWaitinglistEntry(%q)", name)
		o = call(t, w.emu, "_Z22DeleteWaitinglistEntryPc", w.setName(name))
		w.c.DeleteWaitinglistEntry(name)
	case 14:
		where += fmt.Sprintf(" GetWaitinglistEntry(%q)", name)
		w.write(w.outs, 0xdeadbeef, 0x07070707)
		o = call(t, w.emu, "_Z19GetWaitinglistEntryPcRmRbS1_", w.setName(name), w.outs, w.outs+4, w.outs+5)
		next, f, n, ok := w.c.GetWaitinglistEntry(name)
		if !ok {
			next, f, n = 0xdeadbeef, true, true // as saídas ficam como estavam (7)
		}
		goRet = fmt.Sprint(ok, next, f, n)
		emuRet = func() any {
			v := w.read(w.outs, 2)
			return fmt.Sprint(o.EAX&0xff != 0, v[0], v[1]&0xff != 0, v[1]>>8&0xff != 0)
		}
	case 15, 16:
		where += fmt.Sprintf(" GetWaitinglistPosition(%q, %v, %v)", name, free, newbie)
		o = call(t, w.emu, "_Z22GetWaitinglistPositionPcbb", w.setName(name), b2u(free), b2u(newbie))
		goRet, emuRet = w.c.GetWaitinglistPosition(name, free, newbie, env), func() any { return int32(o.EAX) }
	default:
		where += fmt.Sprintf(" CheckWaitingTime(%q, %v, %v)", name, free, newbie)
		conn := cnAddr(r.IntN(cmConnsTested))
		o = call(t, w.emu, "_Z16CheckWaitingTimePcP11TConnectionbb", w.setName(name), conn, b2u(free), b2u(newbie))
		goRet = w.c.CheckWaitingTime(name, free, newbie, env, func(text string, wait int32) {
			w.calls = append(w.calls, canon(map[string]any{"fn": "SendLoginMessage", "conn": conn, "type": 0x16, "text": fromLatin1(text), "wait": wait}))
		})
		emuRet = func() any { return int32(o.EAX) }
	}
	w.compare(where, o, goRet, emuRet)
}

func (w *cmWorld) compare(where string, o emuclient.Result, goRet any, emuRet func() any) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	if len(o.Errors()) != 0 {
		t.Fatalf("%s: erros do original %q", where, o.Errors())
	}
	var calls, logs []string
	for _, x := range o.Output {
		switch {
		case x[0] == "call":
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		case strings.HasPrefix(x[0], "log:"):
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if g, e := strings.Join(w.logs, ""), strings.Join(logs, ""); g != e {
		t.Fatalf("%s: logs Go %q, original %q", where, g, e)
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls, w.logs = nil, nil
	if emuRet != nil {
		if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet()); g != e {
			t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
		}
	}
	c := w.c
	hist := w.read(cmHistory, communication.HistorySize)
	for i, v := range hist {
		if int32(v) != c.LoadHistory[i] {
			t.Fatalf("%s: histórico[%d] Go %d, original %d", where, i, c.LoadHistory[i], int32(v))
		}
	}
	g := fmt.Sprint(c.LoadHistoryPointer, c.TotalLoad, c.TotalSend, c.TotalRecv, c.LagEnd, c.EarliestFreeAccountAdmissionRound, c.LastRecv, c.ActiveConnections)
	v := w.read(cmPointer, 6)
	e := fmt.Sprint(int32(v[0]), int32(v[1]), int32(v[2]), int32(v[3]), v[4], v[5], int32(w.read(cmLastRecv, 1)[0]), int32(w.read(cmActive, 1)[0]))
	if g != e {
		t.Fatalf("%s: globais (ponteiro, carga, enviados, recebidos, lag, adiamento, último, ativas)\nGo:       %s\noriginal: %s", where, g, e)
	}
	// a fila
	var gq, eq []string
	for x := c.Waitinglist.Head; x != nil; x = x.Next {
		gq = append(gq, fmt.Sprint(x.Name, x.NextTry, x.FreeAccount, x.Newbie, x.Sleeping))
	}
	for a, n := w.read(cmHead, 1)[0], 0; a != 0; n++ {
		if n > 200 {
			t.Fatalf("%s: a fila do original não termina", where)
		}
		b, err := w.emu.Read(a, 0x2c)
		if err != nil {
			t.Fatal(err)
		}
		nm := string(bytes.SplitN(b[4:0x24], []byte{0}, 2)[0])
		eq = append(eq, fmt.Sprint(nm, binary.LittleEndian.Uint32(b[0x24:]), b[0x28] != 0, b[0x29] != 0, b[0x2a] != 0))
		a = binary.LittleEndian.Uint32(b)
	}
	if g, e := strings.Join(gq, " | "), strings.Join(eq, " | "); g != e {
		t.Fatalf("%s: fila\nGo:       %s\noriginal: %s", where, g, e)
	}
	for i := 0; i < cmConnsTested; i++ {
		if g, e := w.tab.Conns[i].TimeStamp, w.read(cnAddr(i)+cmConnStamp, 1)[0]; g != e {
			t.Fatalf("%s: conexão %d: TimeStamp Go %d, original %d", where, i, g, e)
		}
	}
}

func TestCommunicationAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 5000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 11901, 229, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z8SendPingP11TConnection", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv",
			"_Z16GetPlayersOnlinev", "_Z16GetNewbiesOnlinev", "_Z19GetOrderBufferSpacev",
			"_Z16SendLoginMessageP11TConnectioniPci"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		// o store da fila (Waitinglist): o construtor estático não roda no
		// emulador; a lista dos blocos começa vazia
		lst, err := emu.Alloc(8, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := emu.Write(cmStore, binary.LittleEndian.AppendUint32(make([]byte, 0, 8), lst)); err != nil {
			t.Fatal(err)
		}
		for k := lo; k < hi; k++ {
			w := newCmWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				op := r.IntN(20)
				if op == 0 && r.IntN(300) != 0 { // InitLoadHistory raro: o histórico dá a volta
					op = 1
				}
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i), op)
			}
			// esvazia a fila e as conexões para o próximo mundo
			for w.c.Waitinglist.Head != nil {
				n := w.c.Waitinglist.Head.Name
				call(t, emu, "_Z22DeleteWaitinglistEntryPc", w.setName(n))
				w.c.DeleteWaitinglistEntry(n)
			}
			for i := 0; i < cmConnsTested; i++ {
				w.write(cnAddr(i)+cmConnState, 0)
				w.write(cnAddr(i)+cmConnStamp, 0)
			}
		}
	})
}
