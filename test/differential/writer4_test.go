package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de escrita (writer.c, fatia 4): as respostas (a mensagem a
// todos, a direta, a saída forçada e o laço que processa a fila), a
// limpeza das marcas de online, o início, o cancelamento e o fim das
// threads. GetPlayer, as mensagens, o efeito, a saída, as threads, os
// semáforos e a conexão ao QueryManager são registrados no emulador. O
// teste compara as chamadas (em ordem), os erros, a exceção, os ids das
// threads, os ponteiros das filas e as entradas inseridas.

const (
	wo4ProtoThread = 0x8127948
	wo4WriterThr   = 0x812794c
	wo4SemProtoMx  = 0x81c03a0
	wo4SemProtoE   = 0x81c0400
	wo4SemProtoF   = 0x81c0460
	wo4SemOrderE   = 0x81c04c0
	wo4SemOrderF   = 0x81c0520
	wo4ThreadProto = 0x8068e10 // ProtocolThreadLoop
	wo4ThreadWr    = 0x806b300 // WriterThreadLoop
)

type wo4Player struct {
	addr, id, conn, obj uint32
	name                string
}

type wo4World struct {
	t       *testing.T
	emu     *emuclient.Client
	q       *filestore.Queues
	p       *logging.Protocol
	wr      *filestore.Writer
	errs    []string
	calls   []string
	seq     map[string][]int64
	players []wo4Player
	online  map[uint32]wo4Player
	byName  map[string]wo4Player
	byAddr  map[uint32]wo4Player
	fail    bool // a conexão ao QueryManager falha
	buf     uint32
	fmtS    uint32
}

func (w *wo4World) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wo4World) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *wo4World) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.get(a, 4)) }

func (w *wo4World) alloc(b []byte) uint32 {
	a, err := w.emu.Alloc(len(b)+4, b)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *wo4World) pop(key string) int64 {
	s := w.seq[key]
	if len(s) == 0 {
		return 0
	}
	w.seq[key] = s[1:]
	return s[0]
}

func (w *wo4World) rec(kind string, m map[string]any) {
	for k, v := range m {
		if x, ok := v.(string); ok {
			m[k] = l1runes(x)
		}
	}
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, kind+" "+canonJSON(w.t, b))
}

// wo4Env é o lado do jogo das respostas.
type wo4Env struct{ w *wo4World }

func (e wo4Env) BroadcastMessage(mode int32, format string) {
	e.w.rec("call", map[string]any{"fn": "BroadcastMessage", "mode": mode, "fmt": format})
}

func (e wo4Env) PlayerConnection(id uint32) (any, bool) {
	p, ok := e.w.online[id]
	return p.conn, ok
}

func (e wo4Env) SendMessage(conn any, mode int32, text string) {
	e.w.rec("call", map[string]any{"fn": "SendMessage", "conn": conn, "mode": mode, "text": text})
}

func (e wo4Env) PlayerByName(name string) (any, bool) {
	p, ok := e.w.byName[name]
	return p.addr, ok
}

func (e wo4Env) GraphicalEffect(cr any, effect int32) {
	e.w.rec("call", map[string]any{"fn": "GraphicalEffect", "obj": e.w.byAddr[cr.(uint32)].obj, "effect": effect})
}

func (e wo4Env) StartLogout(cr any, force, stop bool) {
	e.w.rec("call", map[string]any{"fn": "StartLogout", "cr": cr, "force": b01(force), "stop": b01(stop)})
}

// wo4Sys são a conexão e as threads.
type wo4Sys struct{ w *wo4World }

func (s wo4Sys) NewConnection(size int32) filestore.WriterConnection {
	s.w.rec("qm", map[string]any{"method": "connect", "bufsize": size})
	return wo4Conn(s)
}

func (s wo4Sys) StartThread(which int) uint32 {
	fn := map[int]uint32{filestore.ThreadProtocol: wo4ThreadProto, filestore.ThreadWriter: wo4ThreadWr}[which]
	s.w.rec("call", map[string]any{"fn": "StartAcceptor", "func": fn, "arg": 0, "detach": 0})
	return uint32(s.w.pop("StartAcceptorRet"))
}

func (s wo4Sys) JoinThread(id uint32) { s.w.rec("call", map[string]any{"fn": "JoinThread", "id": id}) }

func (s wo4Sys) CancelThread(id uint32) {
	s.w.rec("call", map[string]any{"fn": "pthread_cancel", "id": id})
}

type wo4Conn struct{ w *wo4World }

var _ filestore.WriterConnection = wo4Conn{}

func (c wo4Conn) Connected() bool { return !c.w.fail }
func (c wo4Conn) Close()          {}
func (c wo4Conn) ClearIsOnline(n *int32) int32 {
	c.w.rec("call", map[string]any{"fn": "clearIsOnline"})
	*n = int32(c.w.pop("ClearIsOnlineCount"))
	return int32(c.w.pop("clearIsOnlineRet"))
}

// as consultas da thread de escrita não são usadas aqui
func (wo4Conn) LogoutGame(uint32, int32, string, string, int32, int32) int32      { return 0 }
func (wo4Conn) CreatePlayerlist(int32, []string, []int32, []string, *bool) int32  { return 0 }
func (wo4Conn) LogKilledCreatures(int32, []string, []int32, []int32) int32        { return 0 }
func (wo4Conn) SetNotation(uint32, string, string, string, string, *uint32) int32 { return 0 }
func (wo4Conn) SetNamelock(uint32, string, string, string, string) int32          { return 0 }
func (wo4Conn) BanishAccount(uint32, string, string, string, string, *bool, *int32, *uint32) int32 {
	return 0
}
func (wo4Conn) ReportStatement(uint32, string, string, string, uint32, uint32, int32, []uint32, []uint32, []uint32, []string, []string) int32 {
	return 0
}
func (wo4Conn) BanishIPAddress(uint32, string, string, string, string) int32       { return 0 }
func (wo4Conn) LogCharacterDeath(uint32, int32, uint32, string, bool, int32) int32 { return 0 }
func (wo4Conn) AddBuddy(uint32, uint32) int32                                      { return 0 }
func (wo4Conn) RemoveBuddy(uint32, uint32) int32                                   { return 0 }
func (wo4Conn) DecrementIsOnline(uint32) int32                                     { return 0 }

// wo4Sem registra o semáforo como o stub.
type wo4Sem struct {
	w    *wo4World
	addr uint32
}

func (s wo4Sem) Down() { s.w.rec("call", map[string]any{"fn": "Semaphore::down", "sem": s.addr}) }
func (s wo4Sem) Up()   { s.w.rec("call", map[string]any{"fn": "Semaphore::up", "sem": s.addr}) }

// out junta as chamadas e os erros do original.
type wo4Out struct {
	calls, errs []string
	thrown      string
}

func (w *wo4World) collect(acc *wo4Out, o emuclient.Result) {
	if o.Exit != nil || (o.Thrown != nil && o.ThrownText() == "") {
		w.t.Fatalf("o original saiu %v / lançou %v", o.Exit, o.Thrown)
	}
	acc.thrown = o.ThrownText()
	for _, x := range o.Output {
		if x[0] != "call" && x[0] != "qm" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l1runes(x[1])), &m); err != nil {
			w.t.Fatal(err)
		}
		if m["fn"] == "BroadcastMessage" {
			delete(m, "arg") // sem argumento, o stub lê lixo da pilha
		}
		b, _ := json.Marshal(m)
		acc.calls = append(acc.calls, x[0]+" "+canonJSON(w.t, b))
	}
	acc.errs = append(acc.errs, o.Errors()...)
}

func (w *wo4World) str(s string) uint32 { return w.alloc(append([]byte(s), 0)) }

// reply sorteia uma resposta e a põe nas duas filas.
func (w *wo4World) reply(r *rand.Rand, acc *wo4Out) {
	t := w.t
	switch r.IntN(8) {
	case 0, 1:
		text := []string{"New record: 42 players are logged in.", "", "100% sure", strings.Repeat("b", 99)}[r.IntN(4)]
		w.collect(acc, call(t, w.emu, "_Z11InsertReply22TWriterThreadReplyTypePv", int32(filestore.ReplyBroadcast), w.str(text)))
		w.q.InsertReply(filestore.ReplyBroadcast, text)
	case 2, 3:
		id := w.playerID(r)
		text := []string{"Statement of Bob reported.", "", strings.Repeat("d", 120)}[r.IntN(3)]
		w.collect(acc, call(t, w.emu, "_Z11DirectReplymPcz", id, w.fmtS, w.str(text)))
		w.q.DirectReply(id, &text)
	case 4, 5:
		name := w.playerName(r)
		w.collect(acc, call(t, w.emu, "_Z11LogoutReplyPc", w.str(name)))
		w.q.LogoutReply(name)
	default:
		typ := r.Int32N(6)
		w.collect(acc, call(t, w.emu, "_Z11InsertReply22TWriterThreadReplyTypePv", typ, uint32(0)))
		w.q.InsertReply(typ, nil)
	}
}

func (w *wo4World) playerID(r *rand.Rand) uint32 {
	if r.IntN(5) == 0 {
		return []uint32{0, r.Uint32()}[r.IntN(2)]
	}
	return w.players[r.IntN(len(w.players))].id
}

func (w *wo4World) playerName(r *rand.Rand) string {
	if r.IntN(5) == 0 {
		return cut29(qmName(r))
	}
	return w.players[r.IntN(len(w.players))].name
}

// world sorteia os jogadores online e as sequências das chamadas.
func (w *wo4World) world(r *rand.Rand) {
	w.online, w.byName, w.byAddr = map[uint32]wo4Player{}, map[string]wo4Player{}, map[uint32]wo4Player{}
	gp, gn := map[string]any{}, map[string]any{}
	for _, p := range w.players {
		w.byAddr[p.addr] = p
		if r.IntN(3) != 0 {
			w.online[p.id], gp[fmt.Sprint(p.id)] = p, p.addr
		}
		if r.IntN(3) != 0 {
			w.byName[p.name], gn[p.name] = p, p.addr
		}
	}
	qd := map[string]any{"GetPlayer": gp, "GetPlayerByName": gn, "SemRecord": 1}
	w.seq = map[string][]int64{}
	for k, f := range map[string]func() int64{
		"StartAcceptorRet":   func() int64 { return []int64{0, 0x1001, 0x2002, 0x3003}[r.IntN(4)] },
		"ClearIsOnlineCount": func() int64 { return []int64{0, 0, 1, 37}[r.IntN(4)] },
		"clearIsOnlineRet":   func() int64 { return []int64{0, 0, 1}[r.IntN(3)] },
	} {
		var s []int64
		for i := 0; i < 4; i++ {
			s = append(s, f())
		}
		qd[k], w.seq[k] = append([]int64(nil), s...), s
	}
	if err := w.emu.QMData(qd); err != nil {
		w.t.Fatal(err)
	}
}

// threads sorteia as threads, a conexão e as filas (às vezes cheias).
func (w *wo4World) threads(r *rand.Rand) {
	pt, wt := []uint32{0, 0x4004}[r.IntN(2)], []uint32{0, 0x5005}[r.IntN(2)]
	qm := []uint32{0, w.buf}[r.IntN(2)]
	w.put(wo4ProtoThread, w3le(pt, wt, qm))
	w.wr.ProtocolThread, w.wr.WriterThread = pt, wt
	w.p.Thread, w.q.Running = pt != 0, wt != 0
	w.wr.QM = nil
	if qm != 0 {
		w.wr.QM = wo4Conn{w}
	}
	pw, ow := r.Int32N(3000), r.Int32N(5000)
	pr, or := pw-[]int32{0, 3, 1000}[r.IntN(3)], ow-[]int32{0, 5, 2000}[r.IntN(3)]
	w.p.Write, w.p.Read, w.q.OrderWrite, w.q.OrderRead = pw, pr, ow, or
	w.put(wrProtoW, w3le(uint32(pw), uint32(pr), uint32(ow), uint32(or)))
}

func (w *wo4World) step(r *rand.Rand, where string) {
	t := w.t
	env := wo4Env{w}
	w.world(r)
	var acc wo4Out
	var goErr error
	prevOW := w.q.OrderWrite
	switch k := r.IntN(10); {
	case k < 4:
		where += " ProcessWriterThreadReplies"
		for i, n := 0, r.IntN(7); i < n; i++ {
			w.reply(r, &acc)
		}
		w.collect(&acc, call(t, w.emu, "_Z26ProcessWriterThreadRepliesv"))
		w.q.ProcessWriterThreadReplies(env)
	case k < 6:
		var p uint32
		var data any
		var goCall func(any, filestore.ReplyEnv)
		fn := ""
		switch r.IntN(3) {
		case 0:
			fn = "_Z21ProcessBroadcastReplyPv"
			text := []string{"hello %s", "", "New record"}[r.IntN(3)]
			p, data, goCall = w.str(text), text, w.q.ProcessBroadcastReply
		case 1:
			fn = "_Z18ProcessDirectReplyPv"
			d := &filestore.DirectReplyData{CharacterID: w.playerID(r), Text: []string{"x", "", strings.Repeat("y", 99)}[r.IntN(3)]}
			p, data, goCall = w.alloc(append(w3le(d.CharacterID), fixed(d.Text, 100)...)), d, w.q.ProcessDirectReply
		default:
			fn = "_Z18ProcessLogoutReplyPv"
			name := w.playerName(r)
			p, data, goCall = w.str(name), name, w.q.ProcessLogoutReply
		}
		if r.IntN(8) == 0 {
			p, data = 0, nil
		}
		where += " " + fn
		w.collect(&acc, call(t, w.emu, fn, p))
		goCall(data, env)
	case k == 6:
		where += " ClearPlayers"
		w.put(wo3QM, w3le(w.buf))
		w.wr.QM = wo4Conn{w}
		w.collect(&acc, call(t, w.emu, "_Z12ClearPlayersv"))
		w.wr.ClearPlayers()
	case k == 7:
		where += " InitWriter"
		w.threads(r)
		w.fail = r.IntN(4) == 0
		if err := w.emu.QMSet(map[string]int{"connect": b01(w.fail)}); err != nil {
			t.Fatal(err)
		}
		mp := []int32{0, 100, 248, 249, 1000}[r.IntN(5)]
		if err := w.emu.WriteGlobalU32("MaxPlayers", uint32(mp)); err != nil {
			t.Fatal(err)
		}
		w.collect(&acc, call(t, w.emu, "_Z10InitWriterv"))
		goErr = w.wr.InitWriter(mp)
		if got := w.u32(wo3QM); (got != 0) != (w.wr.QM != nil) {
			t.Fatalf("%s: a conexão Go %v, original %#x", where, w.wr.QM != nil, got)
		}
	case k == 8:
		where += " AbortWriter"
		w.threads(r)
		w.collect(&acc, call(t, w.emu, "_Z11AbortWriterv"))
		w.wr.AbortWriter()
	default:
		where += " ExitWriter"
		w.threads(r)
		w.collect(&acc, call(t, w.emu, "_Z10ExitWriterv"))
		w.wr.ExitWriter()
	}
	w.compare(where, &acc, goErr, prevOW)
}

func (w *wo4World) compare(where string, acc *wo4Out, goErr error, prevOW int32) {
	t := w.t
	t.Helper()
	if g, e := strings.Join(w.calls, "\n"), strings.Join(acc.calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls = nil
	if strings.Join(acc.errs, "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, acc.errs)
	}
	w.errs = nil
	ge := ""
	if goErr != nil {
		ge = goErr.Error()
	}
	if ge != acc.thrown {
		t.Fatalf("%s: exceção Go %q, original %q", where, ge, acc.thrown)
	}
	th := w.get(wo4ProtoThread, 8)
	pb := w.get(wrProtoW, 24)
	var ptr [6]int32
	for i := range ptr {
		ptr[i] = int32(binary.LittleEndian.Uint32(pb[4*i:]))
	}
	g := fmt.Sprint(w.wr.ProtocolThread, w.wr.WriterThread, w.p.Write, w.p.Read, w.q.OrderWrite, w.q.OrderRead, w.q.ReplyWrite, w.q.ReplyRead)
	e := fmt.Sprint(binary.LittleEndian.Uint32(th), binary.LittleEndian.Uint32(th[4:]), ptr[0], ptr[1], ptr[2], ptr[3], ptr[4], ptr[5])
	if g != e {
		t.Fatalf("%s: estado Go %s, original %s", where, g, e)
	}
	if w.p.Thread != (w.wr.ProtocolThread != 0) || w.q.Running != (w.wr.WriterThread != 0) {
		t.Fatalf("%s: as marcas das threads não batem com os ids", where)
	}
	if strings.Contains(where, "ExitWriter") {
		i := uint32((w.p.Write + 999) % 1000)
		en := w.get(wrProtocolBuf+0x114*i, 0x114)
		ent := w.p.Entries[i]
		if cString(en[:20]) != ent.Name || cString(en[20:]) != ent.Text {
			t.Fatalf("%s: a linha do protocolo Go %q %q, original %q %q", where, ent.Name, ent.Text, cString(en[:20]), cString(en[20:]))
		}
		if w.q.OrderWrite > prevOW {
			j := uint32((w.q.OrderWrite + 1999) % 2000)
			ob := w.get(wrOrders+8*j, 8)
			o := w.q.Orders[j]
			if g, e := fmt.Sprint(o.Type, o.Data == nil), fmt.Sprint(binary.LittleEndian.Uint32(ob), binary.LittleEndian.Uint32(ob[4:]) == 0); g != e {
				t.Fatalf("%s: a ordem Go %s, original %s", where, g, e)
			}
		}
	}
}

func TestWriterRepliesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13201, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z9GetPlayerm", "_Z9GetPlayerPc",
			"_Z15GraphicalEffect6Objecti", "_ZN9TCreature11StartLogoutEbb", "_Z11SendMessageP11TConnectioniPcz",
			"_Z16BroadcastMessageiPcz", "_Z11StartThreadPFiPvES_b", "_Z10JoinThreadm",
			"_ZN23TQueryManagerConnection13clearIsOnlineERi"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &wo4World{t: t, emu: emu}
			w.buf = w.alloc(make([]byte, 0x40))
			w.fmtS = w.str("%s")
			for i := 0; i < 5; i++ {
				p := wo4Player{id: 0x40000000 + r.Uint32N(1000), conn: r.Uint32(), obj: r.Uint32(), name: cut29(qmName(r))}
				m := make([]byte, 0x400)
				binary.LittleEndian.PutUint32(m[0x2d0:], p.obj)
				binary.LittleEndian.PutUint32(m[0x318:], p.conn)
				p.addr = w.alloc(m)
				w.players = append(w.players, p)
			}
			w.put(wo4ProtoThread, make([]byte, 12))
			w.put(wrProtoW, make([]byte, 24))
			errf := func(s string) { w.errs = append(w.errs, s) }
			w.q = &filestore.Queues{OrderEmpty: wo4Sem{w, wo4SemOrderE}, OrderFull: wo4Sem{w, wo4SemOrderF}, Error: errf}
			w.p = &logging.Protocol{Mutex: wo4Sem{w, wo4SemProtoMx}, Empty: wo4Sem{w, wo4SemProtoE}, Full: wo4Sem{w, wo4SemProtoF},
				Out: &logging.Logger{ErrorFunc: errf}}
			w.wr = &filestore.Writer{Queues: w.q, Protocol: w.p, System: wo4Sys{w}}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
