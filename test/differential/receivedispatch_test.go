package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O despacho (receiving.c, fatia 5b): ReceiveData com o pacote na conexão
// do emulador, no mundo da fatia 4. Os comandos que o original chama (já
// verificados nas outras fatias) são stubs que registram a conexão e a
// posição no pacote; os que ele tem inline (sair, parar, aceitar e recusar
// a troca, os canais, sair do canal, entrar e sair do grupo, tirar um
// amigo) rodam de verdade dos dois lados.

const (
	rxInData = 0x2   // TConnection::InData
	rxInSize = 0x800 // TConnection::InDataSize
)

type rxWorld struct {
	*rpWorld
	joinRet int32
	logs    []string
}

func newRxWorld(t *testing.T, emu *emuclient.Client) *rxWorld {
	t.Helper()
	w := &rxWorld{rpWorld: newRpWorld(t, emu)}
	fns := []string{"_ZN11TConnection10ResetTimerEi", "_ZN11TConnection8JoinGameER11TReadBuffer",
		"_Z22DecrementIsOnlineOrderm", "_ZN11TConnection10DisconnectEv", "_ZN9TCreature8ToDoStopEv",
		"_ZN7TPlayer11AcceptTradeEv", "_ZN7TPlayer11RejectTradeEv", "_Z12SendChannelsP11TConnection",
		"_Z19GetNumberOfChannelsv", "_Z12LeaveChannelimb", "_Z12CGoDirectionP11TConnectionii",
		"_Z7CRotateP11TConnectioni", "_Z7CAttackP11TConnectionR11TReadBufferb"}
	for _, n := range []string{"CGoPath", "CMoveObject", "CTradeObject", "CInspectTrade", "CUseObject",
		"CUseTwoObjects", "CUseOnCreature", "CTurnObject", "CCloseContainer", "CUpContainer", "CEditText",
		"CEditList", "CLookAtPoint", "CTalk", "CJoinChannel", "CPrivateChannel", "CProcessRequest",
		"CRemoveRequest", "CSetTactics", "CInviteToParty", "CRevokeInvitation", "CPassLeadership",
		"CInviteToChannel", "CExcludeFromChannel", "CRefreshField", "CRefreshContainer", "CSetOutfit",
		"CAddBuddy", "CBugReport", "CRuleViolation", "CErrorFileEntry"} {
		fns = append(fns, fmt.Sprintf("_Z%d%sP11TConnectionR11TReadBuffer", len(n), n))
	}
	for _, n := range []string{"CCancelRequest", "COpenChannel", "CCancel", "CGetOutfit"} {
		fns = append(fns, fmt.Sprintf("_Z%d%sP11TConnection", len(n), n))
	}
	for _, fn := range fns {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// rxChat é o decode.ChatEnv dos comandos inline (só o que eles usam).
type rxChat struct {
	decode.ChatEnv
	e rpEnv
	n int32
}

func (c rxChat) SendChannels(decode.Conn) {
	c.e.rec("SendChannels", map[string]any{"conn": c.e.w.conn})
}
func (c rxChat) NumberOfChannels() int32 { return c.n }
func (c rxChat) LeaveChannel(ch int32, id uint32, flag bool) {
	c.e.rec("LeaveChannel", map[string]any{"ch": ch, "cr": id, "flag": b01(flag)})
}

// rxEnv é o decode.DispatchEnv e os comandos do lado Go: os que o original
// chama registram; os inline rodam de verdade.
type rxEnv struct {
	rpEnv
	d    *rxWorld
	pkt  []byte
	size int32
	real decode.Commands
}

func (e rxEnv) InData(decode.Conn) (int32, []byte) {
	return e.size, e.pkt
}
func (e rxEnv) JoinGame(_ decode.Conn, rb *stream.ReadBuffer) (bool, error) {
	e.rec("JoinGame", map[string]any{"conn": e.w.conn, "pos": rb.Position()})
	return e.d.joinRet != 0, nil
}
func (e rxEnv) ResetTimer(_ decode.Conn, cmd int32) {
	e.rec("ResetTimer", map[string]any{"conn": e.w.conn, "cmd": cmd})
}
func (e rxEnv) DecrementIsOnlineOrder(id uint32) {
	e.rec("DecrementIsOnlineOrder", map[string]any{"char": id})
}
func (e rxEnv) Disconnect(decode.Conn) { e.rec("Disconnect", map[string]any{"conn": e.w.conn}) }
func (e rxEnv) Log(file, text string)  { e.d.logs = append(e.d.logs, file+": "+text) }

func (e rxEnv) buf(fn string, rb *stream.ReadBuffer) error {
	e.rec(fn, map[string]any{"conn": e.w.conn, "pos": rb.Position()})
	return nil
}
func (e rxEnv) conn(fn string) { e.rec(fn, map[string]any{"conn": e.w.conn}) }

func (e rxEnv) CQuitGame(c decode.Conn)                            { e.real.CQuitGame(c) }
func (e rxEnv) CGoPath(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CGoPath", rb) }
func (e rxEnv) CStop(c decode.Conn)                                { e.real.CStop(c) }
func (e rxEnv) CMoveObject(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CMoveObject", rb)
}
func (e rxEnv) CTradeObject(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CTradeObject", rb)
}
func (e rxEnv) CInspectTrade(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CInspectTrade", rb)
}
func (e rxEnv) CAcceptTrade(c decode.Conn)                            { e.real.CAcceptTrade(c) }
func (e rxEnv) CRejectTrade(c decode.Conn)                            { e.real.CRejectTrade(c) }
func (e rxEnv) CUseObject(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CUseObject", rb) }
func (e rxEnv) CUseTwoObjects(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CUseTwoObjects", rb)
}
func (e rxEnv) CUseOnCreature(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CUseOnCreature", rb)
}
func (e rxEnv) CTurnObject(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CTurnObject", rb)
}
func (e rxEnv) CCloseContainer(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CCloseContainer", rb)
}
func (e rxEnv) CUpContainer(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CUpContainer", rb)
}
func (e rxEnv) CEditText(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CEditText", rb) }
func (e rxEnv) CEditList(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CEditList", rb) }
func (e rxEnv) CLookAtPoint(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CLookAtPoint", rb)
}
func (e rxEnv) CTalk(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CTalk", rb) }
func (e rxEnv) CGetChannels(c decode.Conn)                       { e.real.CGetChannels(c) }
func (e rxEnv) CJoinChannel(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CJoinChannel", rb)
}
func (e rxEnv) CLeaveChannel(c decode.Conn, rb *stream.ReadBuffer) error {
	return e.real.CLeaveChannel(c, rb)
}
func (e rxEnv) CPrivateChannel(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CPrivateChannel", rb)
}
func (e rxEnv) CProcessRequest(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CProcessRequest", rb)
}
func (e rxEnv) CRemoveRequest(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CRemoveRequest", rb)
}
func (e rxEnv) CCancelRequest(decode.Conn) { e.conn("CCancelRequest") }
func (e rxEnv) CSetTactics(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CSetTactics", rb)
}
func (e rxEnv) CAttack(_ decode.Conn, rb *stream.ReadBuffer, f bool) error {
	e.rec("CAttack", map[string]any{"conn": e.w.conn, "pos": rb.Position(), "follow": b01(f)})
	return nil
}
func (e rxEnv) CInviteToParty(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CInviteToParty", rb)
}
func (e rxEnv) CJoinParty(c decode.Conn, rb *stream.ReadBuffer) error {
	return e.real.CJoinParty(c, rb)
}
func (e rxEnv) CRevokeInvitation(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CRevokeInvitation", rb)
}
func (e rxEnv) CPassLeadership(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CPassLeadership", rb)
}
func (e rxEnv) CLeaveParty(c decode.Conn)      { e.real.CLeaveParty(c) }
func (e rxEnv) COpenChannel(decode.Conn) error { e.conn("COpenChannel"); return nil }
func (e rxEnv) CInviteToChannel(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CInviteToChannel", rb)
}
func (e rxEnv) CExcludeFromChannel(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CExcludeFromChannel", rb)
}
func (e rxEnv) CCancel(decode.Conn) error { e.conn("CCancel"); return nil }
func (e rxEnv) CRefreshField(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CRefreshField", rb)
}
func (e rxEnv) CRefreshContainer(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CRefreshContainer", rb)
}
func (e rxEnv) CGetOutfit(decode.Conn)                                { e.conn("CGetOutfit") }
func (e rxEnv) CSetOutfit(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CSetOutfit", rb) }
func (e rxEnv) CAddBuddy(_ decode.Conn, rb *stream.ReadBuffer) error  { return e.buf("CAddBuddy", rb) }
func (e rxEnv) CRemoveBuddy(c decode.Conn, rb *stream.ReadBuffer) error {
	return e.real.CRemoveBuddy(c, rb)
}
func (e rxEnv) CBugReport(_ decode.Conn, rb *stream.ReadBuffer) error { return e.buf("CBugReport", rb) }
func (e rxEnv) CRuleViolation(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CRuleViolation", rb)
}
func (e rxEnv) CErrorFileEntry(_ decode.Conn, rb *stream.ReadBuffer) error {
	return e.buf("CErrorFileEntry", rb)
}
func (e rxEnv) CGoDirection(_ decode.Conn, dx, dy int32) error {
	e.rec("CGoDirection", map[string]any{"conn": e.w.conn, "dx": dx, "dy": dy})
	return nil
}
func (e rxEnv) CRotate(_ decode.Conn, dir int32) error {
	e.rec("CRotate", map[string]any{"conn": e.w.conn, "dir": dir})
	return nil
}

func (w *rxWorld) rxStep(r *rand.Rand, where string) {
	t := w.t
	w.rpPrepare(r, -1)
	w.joinRet = r.Int32N(2)
	nch := []int32{0, 4, 12}[r.IntN(3)]
	q := map[string]any{"JoinGameRet": []int32{w.joinRet}, "NumberOfChannels": nch}
	for k, v := range w.extra {
		if _, ok := q[k]; !ok {
			q[k] = v
		}
	}
	w.extra = q
	w.rvPrepare(r)
	if r.IntN(6) == 0 { // o estado do login
		w.state = 3
	}
	if err := w.emu.Write(w.conn+rvState, le32(w.state)); err != nil {
		t.Fatal(err)
	}
	*w.rvWorld.throws["ToDoClear"] = nil
	// o pacote: um comando (os conhecidos, os desconhecidos, o login) e o resto
	cmds := []int{0x14, 0x1e, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114,
		120, 125, 126, 127, 128, 130, 131, 132, 133, 135, 136, 137, 138, 140, 150, 151, 152, 153, 154, 155,
		156, 157, 160, 161, 162, 163, 164, 165, 166, 167, 170, 171, 172, 190, 201, 202, 210, 211, 220, 221,
		230, 231, 232, 11, 10, 0, 255, 99}
	pkt := []byte{byte(cmds[r.IntN(len(cmds))])}
	for n := []int{0, 1, 2, 4, 8}[r.IntN(5)]; n > 0; n-- {
		pkt = append(pkt, byte(r.IntN(256)))
	}
	size := int32(len(pkt))
	switch r.IntN(12) {
	case 0:
		size = 0
	case 1:
		size = []int32{-1, 0x7fe, 0x7ff}[r.IntN(3)]
	}
	mem := make([]byte, rxInSize+4)
	copy(mem[rxInData:], pkt)
	binary.LittleEndian.PutUint32(mem[rxInSize:], uint32(size))
	if err := w.emu.Write(w.conn, mem); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 0x7fe)
	copy(data, pkt)
	env := rxEnv{rpEnv: rpEnv{ruEnv{roEnv{rvEnv{w.rvWorld}, w.roWorld}, w.ruWorld}, w.rpWorld}, d: w}
	chat := rxChat{e: env.rpEnv, n: nch}
	env.real = decode.Commands{Env: env, Objects: env, Use: env, Player: env, Chat: chat, Report: nil}
	env.pkt, env.size = data, size
	m := decode.Commands{Env: env, Objects: env, Use: env, Player: env, Chat: chat, Dispatch: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	where += fmt.Sprintf(" ReceiveData(cmd %d, %d bytes, estado %d)", pkt[0], size, w.state)
	o := call(t, w.emu, "_Z11ReceiveDataP11TConnection", conn)
	w.logs = nil
	goErr := m.ReceiveData(c, env)
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if g, e := strings.Join(w.logs, ""), strings.Join(logs, ""); g != e {
		t.Fatalf("%s: logs Go %q, original %q", where, g, e)
	}
	w.rvCompare(where, o, -1, false, goErr)
}

func TestReceivingDispatchAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 11501, 199, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRxWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.rxStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}

// O laço de ReceiveData() (receiving.c, fatia 5b): 3 conexões com o
// estado, o pacote pendente (+0x805) e a thread (+0x4824); ReceiveData da
// conexão é um stub que registra e às vezes muda o estado.

type raAll struct {
	t      *testing.T
	emu    *emuclient.Client
	log    *sdLog
	conns  []uint32
	state  map[uint32]int32
	flag   map[uint32]bool
	pid    map[uint32]int32
	change map[uint32]int32
}

func (a *raAll) rec(fn string, args map[string]any) {
	args["fn"] = fn
	a.log.calls = append(a.log.calls, canon(args))
}

type raEnv struct {
	decode.Env
	decode.DispatchEnv
	a *raAll
}

func (e raEnv) State(c decode.Conn) int32 { return e.a.state[c.(uint32)] }
func (e raEnv) Connections() []decode.Conn {
	var out []decode.Conn
	for _, c := range e.a.conns {
		out = append(out, decode.Conn(c))
	}
	return out
}
func (e raEnv) DataPending(c decode.Conn) bool { return e.a.flag[c.(uint32)] }
func (e raEnv) ClearDataPending(c decode.Conn) { e.a.flag[c.(uint32)] = false }
func (e raEnv) PID(c decode.Conn) int32        { return e.a.pid[c.(uint32)] }
func (e raEnv) Kill(pid, sig int32)            { e.a.rec("kill", map[string]any{"pid": pid, "sig": sig}) }

func TestReceivingAllAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	ops := 800
	if testing.Short() {
		ops = 150
	}
	inShards(t, 1, 1, 11601, 211, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, _, _ int) {
		for _, fn := range []string{"_Z11ReceiveDataP11TConnection", "_Z18GetFirstConnectionv", "_Z17GetNextConnectionv"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		a := &raAll{t: t, emu: emu, log: &sdLog{}}
		for k := 0; k < 3; k++ {
			c, err := emu.Alloc(rvConnSize, nil)
			if err != nil {
				t.Fatal(err)
			}
			a.conns = append(a.conns, c)
		}
		for i := 0; i < ops; i++ {
			a.state, a.flag, a.pid, a.change = map[uint32]int32{}, map[uint32]bool{}, map[uint32]int32{}, map[uint32]int32{}
			change := map[string]any{}
			var order []uint32
			for _, k := range r.Perm(3)[:r.IntN(4)] {
				order = append(order, a.conns[k])
			}
			for _, c := range a.conns {
				a.state[c] = []int32{2, 3, 4, 4, 5, 6, 7}[r.IntN(7)]
				a.flag[c] = r.IntN(3) != 0
				a.pid[c] = 3000 + r.Int32N(100)
				if r.IntN(3) == 0 {
					a.change[c] = []int32{0, 7, 4}[r.IntN(3)]
					change[fmt.Sprint(c)] = a.change[c]
				}
				mem := make([]byte, 4)
				binary.LittleEndian.PutUint32(mem, uint32(a.state[c]))
				if err := emu.Write(c+rvState, mem); err != nil {
					t.Fatal(err)
				}
				if err := emu.Write(c+0x805, []byte{byte(b01(a.flag[c]))}); err != nil {
					t.Fatal(err)
				}
				binary.LittleEndian.PutUint32(mem, uint32(a.pid[c]))
				if err := emu.Write(c+0x4824, mem); err != nil {
					t.Fatal(err)
				}
			}
			if err := emu.QMData(map[string]any{"Connections": order, "ReceiveDataState": change}); err != nil {
				t.Fatal(err)
			}
			a.conns, order = order, a.conns // a ordem do sorteio só nesta volta
			env := raEnv{a: a}
			m := decode.Commands{Env: env, Dispatch: env}
			o := call(t, emu, "_Z11ReceiveDatav")
			err := m.ReceiveAll(func(c decode.Conn) error {
				a.rec("ReceiveData", map[string]any{"conn": c.(uint32)})
				if st, ok := a.change[c.(uint32)]; ok {
					a.state[c.(uint32)] = st
				}
				return nil
			})
			a.conns = order
			rv := &rvWorld{t: t, log: a.log}
			rv.rvCompare(fmt.Sprintf("volta %d", i), o, -1, false, err)
			for _, c := range a.conns {
				b, err := emu.Read(c+0x805, 1)
				if err != nil {
					t.Fatal(err)
				}
				if (b[0] != 0) != a.flag[c] {
					t.Fatalf("volta %d: o pacote pendente de %#x Go %v, original %v", i, c, a.flag[c], b[0] != 0)
				}
			}
		}
	})
}

// o laço de ReceiveData() não é usado no teste do despacho
func (e rxEnv) Connections() []decode.Conn   { panic("não usado") }
func (e rxEnv) DataPending(decode.Conn) bool { panic("não usado") }
func (e rxEnv) ClearDataPending(decode.Conn) { panic("não usado") }
func (e rxEnv) PID(decode.Conn) int32        { panic("não usado") }
func (e rxEnv) Kill(int32, int32)            { panic("não usado") }
