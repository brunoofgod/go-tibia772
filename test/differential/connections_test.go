package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As conexões (connections.c, fatia 1a): o ciclo de vida, as consultas, a
// visibilidade, o vetor e a tabela das criaturas conhecidas, sobre o vetor
// Connections de verdade do emulador (as 8 primeiras) e 6 criaturas no
// emulador. O teste compara o retorno, as chamadas, os erros, os prints e a
// memória das conexões (os campos e a tabela) e das criaturas (a cabeça da
// lista de quem as conhece).

const (
	cnBase     = 0x907c3c0
	cnStride   = 0x51f8
	cnUsed     = 8
	cnRandom   = 0x481c
	cnIP       = 0x482c
	cnOk       = 0x4850
	cnStamp    = 0x4854
	cnTerminal = 0x485c
	cnCharID   = 0x4874
	cnName     = 0x4878
	cnKnown    = 0x4898
	cnCrHead   = 0x2bc
)

type cnWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	log    *sdLog
	tab    *connection.Table
	crAddr []uint32 // as criaturas
	crID   []uint32
	crPos  [][3]int32
	exists map[uint32]bool // GetCreature/GetPlayer
	heads  map[uint32]*connection.KnownCreature
	round  uint32
	rng    *glibcrand.Source
	peer   map[int32][4]byte
	// a fatia 2: os personagens e o jogo
	ps      []cnPlayer
	running bool
	rights  map[uint32]bool // o direito 70
	logout  int32
	newName string
	newErr  bool
	logs    []string
}

type cnPlayer struct {
	name           string
	dying, leaving bool
	conn           int // a conexão dele (-1: nenhuma)
}

func cnAddr(i int) uint32 { return cnBase + uint32(i)*cnStride }

func newCnWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cnWorld {
	t.Helper()
	for _, fn := range []string{"_Z5printiPcz", "_Z9GetPlayerm", "_Z11GetCreaturem", "_ZN7TPlayer15ClearConnectionEv",
		"_ZN9TCreature11StartLogoutEbb", "_Z8SendPingP11TConnection",
		"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w := &cnWorld{t: t, emu: emu, log: &sdLog{}, tab: &connection.Table{Queue: &connection.SendQueue{}},
		heads: map[uint32]*connection.KnownCreature{}, peer: map[int32][4]byte{}}
	for k := 0; k < 6; k++ {
		a, err := emu.Alloc(0x400, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.crAddr = append(w.crAddr, a)
		w.crID = append(w.crID, uint32(0x40000800+k))
		w.crPos = append(w.crPos, [3]int32{})
	}
	for i := 0; i < cnUsed; i++ {
		w.shuffle(r, i)
	}
	return w
}

// shuffle sorteia os campos da conexão i (a tabela começa vazia).
func (w *cnWorld) shuffle(r *rand.Rand, i int) {
	c := &w.tab.Conns[i]
	c.State = []int32{0, 1, 2, 3, 4, 4, 5, 6, 7}[r.IntN(9)]
	c.PID, c.Socket = 2000+r.Int32N(50), 10+r.Int32N(50)
	c.Random = r.Uint32()
	c.IPAddress = []string{"10.1.2.3", "192.168.0.7", ""}[r.IntN(3)]
	c.ConnectionIsOk, c.ClosingIsDelayed = r.IntN(2) == 0, r.IntN(2) == 0
	c.TimeStamp, c.TimeStampAction = r.Uint32N(1000), r.Uint32N(1000)
	c.TerminalType, c.TerminalVersion = r.Int32N(3), 760+r.Int32N(20)
	c.OffsetX, c.OffsetY, c.Width, c.Height = 8, 6, 18, 14
	if r.IntN(4) == 0 {
		c.OffsetX, c.OffsetY, c.Width, c.Height = r.Int32N(10), r.Int32N(10), r.Int32N(20), r.Int32N(20)
	}
	c.CharacterID = 0
	if r.IntN(4) != 0 {
		c.CharacterID = w.crID[r.IntN(len(w.crID))]
	}
	c.Name = []string{"Ana", "Bob Smith", ""}[r.IntN(3)]
	for j := range c.Known { // a tabela como o JoinGame a deixa (ClearKnownCreatureTable)
		c.Known[j] = connection.KnownCreature{Conn: c}
	}
	w.writeConn(i)
}

func (w *cnWorld) knownAddr(k *connection.KnownCreature) uint32 {
	if k == nil {
		return 0
	}
	for i := 0; i < cnUsed; i++ {
		for j := range w.tab.Conns[i].Known {
			if &w.tab.Conns[i].Known[j] == k {
				return cnAddr(i) + cnKnown + uint32(16*j)
			}
		}
	}
	w.t.Fatalf("entrada fora das conexões do teste")
	return 0
}

func (w *cnWorld) connAddr(c *connection.Conn) uint32 {
	if c == nil {
		return 0
	}
	for i := range w.tab.Conns {
		if &w.tab.Conns[i] == c {
			return cnAddr(i)
		}
	}
	return 0
}

// image é a memória dos campos da conexão i, como o Go a tem.
func (w *cnWorld) image(i int) (head []byte, table []byte) {
	c := &w.tab.Conns[i]
	h := make([]byte, cnKnown-cnRandom)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(h[off-cnRandom:], v) }
	put(cnRandom, c.Random)
	put(0x4820, uint32(c.State))
	put(0x4824, uint32(c.PID))
	put(0x4828, uint32(c.Socket))
	copy(h[cnIP-cnRandom:cnIP-cnRandom+16], c.IPAddress)
	h[cnOk-cnRandom], h[cnOk+1-cnRandom] = byte(b01(c.ConnectionIsOk)), byte(b01(c.ClosingIsDelayed))
	put(cnStamp, c.TimeStamp)
	put(cnStamp+4, c.TimeStampAction)
	put(cnTerminal, uint32(c.TerminalType))
	put(cnTerminal+4, uint32(c.TerminalVersion))
	put(0x4864, uint32(c.OffsetX))
	put(0x4868, uint32(c.OffsetY))
	put(0x486c, uint32(c.Width))
	put(0x4870, uint32(c.Height))
	put(cnCharID, c.CharacterID)
	copy(h[cnName-cnRandom:cnName-cnRandom+30], c.Name)
	tb := make([]byte, 16*connection.KnownCreatures)
	for j, k := range c.Known {
		binary.LittleEndian.PutUint32(tb[16*j:], uint32(k.State))
		binary.LittleEndian.PutUint32(tb[16*j+4:], k.CreatureID)
		binary.LittleEndian.PutUint32(tb[16*j+8:], w.knownAddr(k.Next))
		binary.LittleEndian.PutUint32(tb[16*j+12:], w.connAddr(connOfEntry(&k)))
	}
	return h, tb
}

func (w *cnWorld) writeConn(i int) {
	h, tb := w.image(i)
	// os bytes entre os campos (as sobras) ficam como o original os tem
	cur, err := w.emu.Read(cnAddr(i)+cnRandom, len(h))
	if err != nil {
		w.t.Fatal(err)
	}
	merged := w.mask(cur, h)
	if err := w.emu.Write(cnAddr(i)+cnRandom, merged); err != nil {
		w.t.Fatal(err)
	}
	if err := w.emu.Write(cnAddr(i)+cnKnown, tb); err != nil {
		w.t.Fatal(err)
	}
}

// fields são os intervalos (a partir de +0x481c) que o teste compara.
var cnFields = [][2]int{{0, 0x10}, {cnIP - cnRandom, cnIP - cnRandom + 16}, {cnOk - cnRandom, cnOk - cnRandom + 2},
	{cnStamp - cnRandom, cnName - cnRandom}, {cnName - cnRandom, cnName - cnRandom + 30}}

// mask copia de h para cur só os campos.
func (w *cnWorld) mask(cur, h []byte) []byte {
	out := append([]byte{}, cur...)
	for _, f := range cnFields {
		copy(out[f[0]:f[1]], h[f[0]:f[1]])
	}
	return out
}

func (w *cnWorld) writeCreatures() {
	for k, a := range w.crAddr {
		mem := make([]byte, 0x320)
		binary.LittleEndian.PutUint32(mem[smCrID:], w.crID[k])
		if w.ps != nil {
			ps := w.ps[k]
			copy(mem[smCrName:smCrName+29], ps.name)
			mem[0x290], mem[0x298] = byte(b01(ps.dying)), byte(b01(ps.leaving))
			if ps.conn >= 0 {
				binary.LittleEndian.PutUint32(mem[0x318:], cnAddr(ps.conn))
			}
		}
		for j, v := range w.crPos[k] {
			binary.LittleEndian.PutUint32(mem[smCrPos+4*j:], uint32(v))
		}
		binary.LittleEndian.PutUint32(mem[cnCrHead:], w.knownAddr(w.heads[w.crID[k]]))
		if err := w.emu.Write(a, mem); err != nil {
			w.t.Fatal(err)
		}
	}
}

// cnEnv é o connection.Env e o connection.Links do lado Go.
type cnEnv struct{ w *cnWorld }

func (e cnEnv) rec(fn string, args map[string]any) {
	args["fn"] = fn
	e.w.log.calls = append(e.w.log.calls, canon(args))
}
func (e cnEnv) Error(text string)              { e.w.log.Error(text) }
func (e cnEnv) Print(level int32, text string) { e.w.log.Print(level, text) }
func (e cnEnv) Round() uint32                  { return e.w.round }
func (e cnEnv) idx(id uint32) int {
	for k, x := range e.w.crID {
		if x == id {
			return k
		}
	}
	return -1
}
func (e cnEnv) PlayerExists(id uint32) bool { return e.w.exists[id] }
func (e cnEnv) ClearConnection(id uint32) {
	e.rec("ClearConnection", map[string]any{"cr": e.w.crAddr[e.idx(id)]})
}
func (e cnEnv) StartLogout(id uint32, force, flag bool) {
	e.rec("StartLogout", map[string]any{"cr": e.w.crAddr[e.idx(id)], "force": b01(force), "stop": b01(flag)})
}
func (e cnEnv) PlayerPosition(id uint32) (int32, int32, int32, bool) {
	if !e.w.exists[id] {
		return 0, 0, 0, false
	}
	p := e.w.crPos[e.idx(id)]
	return p[0], p[1], p[2], true
}
func (e cnEnv) GetPID() int32 { return 1000 }
func (e cnEnv) PeerAddress(s int32) string {
	a, ok := e.w.peer[s]
	if !ok {
		a = [4]byte{127, 0, 0, 1}
	}
	return fmt.Sprintf("%d.%d.%d.%d", a[0], a[1], a[2], a[3])
}
func (e cnEnv) Rand() uint32          { return uint32(e.w.rng.Int31()) }
func (e cnEnv) Kill(pid, sig int32)   { e.rec("kill", map[string]any{"pid": pid, "sig": sig}) }
func (e cnEnv) Exists(id uint32) bool { return e.idx(id) >= 0 } // as criaturas sempre existem
func (e cnEnv) Head(id uint32) *connection.KnownCreature {
	return e.w.heads[id]
}
func (e cnEnv) SetHead(id uint32, k *connection.KnownCreature) { e.w.heads[id] = k }
func (e cnEnv) Position(id uint32) (int32, int32, int32) {
	p := e.w.crPos[e.idx(id)]
	return p[0], p[1], p[2]
}

// cnPrepare sorteia as criaturas (quais existem, a posição), a rodada, o
// rand e os IPs, e os escreve no emulador.
func (w *cnWorld) cnPrepare(r *rand.Rand) {
	w.exists = map[uint32]bool{}
	players, creatures := map[string]any{}, map[string]any{}
	for k, id := range w.crID {
		creatures[fmt.Sprint(id)] = w.crAddr[k]
		w.crPos[k] = [3]int32{32000 + r.Int32N(30), 32000 + r.Int32N(30), []int32{7, 7, 6, 8, 9, 10, 12}[r.IntN(7)]}
		if r.IntN(8) != 0 {
			w.exists[id] = true
			players[fmt.Sprint(id)] = w.crAddr[k]
		}
	}
	w.writeCreatures()
	w.round = 1000 + r.Uint32N(500)
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		w.t.Fatal(err)
	}
	seed := r.Uint32()
	w.rng = glibcrand.New(seed)
	if err := w.emu.Seed(seed); err != nil {
		w.t.Fatal(err)
	}
	w.peer = map[int32][4]byte{}
	peer := map[string]any{}
	for s := int32(10); s < 60; s += 7 {
		a := [4]byte{10, byte(r.IntN(256)), byte(r.IntN(256)), byte(1 + r.IntN(254))}
		w.peer[s] = a
		peer[fmt.Sprint(s)] = []int{int(a[0]), int(a[1]), int(a[2]), int(a[3])}
	}
	if err := w.emu.QMData(map[string]any{"GetPlayer": players, "GetCreatureID": creatures, "PeerAddress": peer}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *cnWorld) cnStep(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(25) == 0 {
		i := r.IntN(cnUsed)
		// a tabela vai junto: só sem criaturas conhecidas
		empty := true
		for _, k := range w.tab.Conns[i].Known {
			if k.State != 0 {
				empty = false
			}
		}
		if empty {
			w.shuffle(r, i)
		}
	}
	w.cnPrepare(r)
	env := cnEnv{w}
	i := r.IntN(cnUsed)
	c := &w.tab.Conns[i]
	a := cnAddr(i)
	id := w.crID[r.IntN(len(w.crID))]
	if r.IntN(10) == 0 {
		id = 0x7777
	}
	var o emuclient.Result
	var goRet any
	var emuRet func() any
	ret32 := func() any { return int32(o.EAX) }
	retB := func() any { return o.EAX&0xff != 0 }
	retStr := func() any {
		s, err := w.emu.Read(o.EAX, 40)
		if err != nil {
			t.Fatal(err)
		}
		return string(bytes.SplitN(s, []byte{0}, 2)[0])
	}
	switch k := r.IntN(29); k {
	case 28: // enche a tabela de uma conexão: as criaturas e o resto com ids que não existem
		empty := true
		for _, e := range c.Known {
			if e.State != 0 {
				empty = false
			}
		}
		if !empty {
			break
		}
		for _, cid := range w.crID {
			o = call(t, w.emu, "_ZN11TConnection16NewKnownCreatureEm", a, cid)
			c.NewKnownCreature(cid, env, env)
		}
		for j := range c.Known {
			if c.Known[j].State == 0 {
				c.Known[j].State, c.Known[j].CreatureID = 1, uint32(0x50000000+j)
			}
		}
		w.writeConn(i)
		where += " (tabela cheia)"
	case 25:
		where += " AssignFreeConnection"
		o = call(t, w.emu, "_Z20AssignFreeConnectionv")
		g := w.tab.AssignFreeConnection(env)
		goRet, emuRet = w.connAddr(g), func() any { return o.EAX }
		defer func() { // a conexão além das do teste volta a ficar livre
			if g != nil && w.connAddr(g) >= cnAddr(cnUsed) {
				g.State = 0
				if err := w.emu.Write(w.connAddr(g)+0x4820, make([]byte, 4)); err != nil {
					t.Fatal(err)
				}
			}
		}()
	case 26:
		where += " GetFirstConnection/GetNextConnection"
		var gs, es []uint32
		o = call(t, w.emu, "_Z18GetFirstConnectionv")
		g := w.tab.GetFirstConnection()
		for n := 0; n < cnUsed+2; n++ {
			gs, es = append(gs, w.connAddr(g)), append(es, o.EAX)
			if g == nil && o.EAX == 0 {
				break
			}
			o = call(t, w.emu, "_Z17GetNextConnectionv")
			g = w.tab.GetNextConnection()
		}
		goRet, emuRet = gs, func() any { return es }
	case 27:
		if r.IntN(10) != 0 {
			break
		}
		where += " InitConnections"
		o = call(t, w.emu, "_Z15InitConnectionsv")
		w.tab.InitConnections()
	case 0:
		cmd := []int32{0x64, 0x69, 0xbe, 0xc9, 0xca, 0x1e, 0x96}[r.IntN(7)]
		where += fmt.Sprintf(" ResetTimer(%d)", cmd)
		o = call(t, w.emu, "_ZN11TConnection10ResetTimerEi", a, cmd)
		c.ResetTimer(cmd, env)
	case 1:
		if r.IntN(2) == 0 {
			c.TimeStamp = w.round - []uint32{0, 78, 79, 80, 81, r.Uint32N(120)}[r.IntN(6)]
			w.writeConn(i)
		}
		where += " EmergencyPing"
		o = call(t, w.emu, "_ZN11TConnection13EmergencyPingEv", a)
		c.EmergencyPing(env, func(*connection.Conn) { env.rec("SendPing", map[string]any{"conn": a}) })
	case 2:
		where += " GetPID"
		o = call(t, w.emu, "_ZN11TConnection6GetPIDEv", a)
		goRet, emuRet = c.GetPID(env), ret32
	case 3:
		where += " GetSocket"
		o = call(t, w.emu, "_ZN11TConnection9GetSocketEv", a)
		goRet, emuRet = c.GetSocket(env), ret32
	case 4:
		where += " GetIPAddress"
		o = call(t, w.emu, "_ZN11TConnection12GetIPAddressEv", a)
		goRet, emuRet = c.GetIPAddress(env), retStr
	case 5:
		where += " Free"
		o = call(t, w.emu, "_ZN11TConnection4FreeEv", a)
		c.Free()
	case 6:
		where += " Assign"
		o = call(t, w.emu, "_ZN11TConnection6AssignEv", a)
		c.Assign(env)
	case 7:
		s := int32(10 + 7*r.IntN(8))
		where += fmt.Sprintf(" Connect(%d)", s)
		o = call(t, w.emu, "_ZN11TConnection7ConnectEi", a, s)
		c.Connect(s, env)
	case 8:
		where += " Login"
		o = call(t, w.emu, "_ZN11TConnection5LoginEv", a)
		c.Login(env)
	case 9:
		where += " EnterGame"
		o = call(t, w.emu, "_ZN11TConnection9EnterGameEv", a)
		c.EnterGame(env)
	case 10:
		where += " Die"
		o = call(t, w.emu, "_ZN11TConnection3DieEv", a)
		c.Die()
	case 11:
		delay, flag := r.Int32N(20), r.IntN(2) == 0
		where += fmt.Sprintf(" Logout(%d, %v)", delay, flag)
		o = call(t, w.emu, "_ZN11TConnection6LogoutEib", a, delay, b01(flag))
		c.Logout(delay, flag, env)
	case 12:
		flag := r.IntN(2) == 0
		where += fmt.Sprintf(" Close(%v)", flag)
		o = call(t, w.emu, "_ZN11TConnection5CloseEb", a, b01(flag))
		c.Close(flag, env)
	case 13:
		where += " Disconnect"
		o = call(t, w.emu, "_ZN11TConnection10DisconnectEv", a)
		c.Disconnect(env, env)
	case 14:
		where += " GetPlayer"
		o = call(t, w.emu, "_ZN11TConnection9GetPlayerEv", a)
		g := c.GetPlayer(env)
		goRet = uint32(0)
		if g != 0 {
			goRet = w.crAddr[env.idx(g)]
		}
		emuRet = func() any { return o.EAX }
	case 15:
		where += " GetName"
		o = call(t, w.emu, "_ZN11TConnection7GetNameEv", a)
		goRet, emuRet = c.GetName(env), retStr
	case 16:
		where += " GetPosition"
		o = call(t, w.emu, "_ZN11TConnection11GetPositionERiS0_S0_", a, emuclient.Out("i32"), emuclient.Out("i32"), emuclient.Out("i32"))
		x, y, z := c.GetPosition(env)
		goRet = [3]int32{x, y, z}
		emuRet = func() any { return [3]int32{int32(o.OutInt(0)), int32(o.OutInt(1)), int32(o.OutInt(2))} }
	case 17, 18:
		x, y, z := 32000+r.Int32N(40), 32000+r.Int32N(40), r.Int32N(16)
		if px, py, pz, ok := env.PlayerPosition(c.CharacterID); ok && r.IntN(4) != 0 {
			// em volta do personagem (os cantos da janela e os andares vizinhos)
			x, y, z = px+r.Int32N(23)-11, py+r.Int32N(19)-9, pz+r.Int32N(7)-3
			if r.IntN(3) == 0 { // a borda direita da janela
				x = px - c.OffsetX + c.Width + (pz - z) - r.Int32N(2)
			}
		}
		where += fmt.Sprintf(" IsVisible(%d, %d, %d)", x, y, z)
		o = call(t, w.emu, "_ZN11TConnection9IsVisibleEiii", a, x, y, z)
		goRet, emuRet = c.IsVisible(x, y, z, env), retB
	case 19:
		upd := r.IntN(2) == 0
		if r.IntN(3) == 0 { // às vezes marca uma entrada como velha
			for j := range c.Known {
				if c.Known[j].State == 1 && r.IntN(3) == 0 {
					c.Known[j].State = 2
				}
			}
			w.writeConn(i)
		}
		where += fmt.Sprintf(" KnownCreature(%#x, %v)", id, upd)
		o = call(t, w.emu, "_ZN11TConnection13KnownCreatureEmb", a, id, b01(upd))
		goRet, emuRet = c.KnownCreature(id, upd), ret32
	case 20, 21, 22:
		// a pré-condição dos chamadores: a criatura ainda não é conhecida
		// (senão a entrada é religada e a lista vira um ciclo, como no original)
		for _, k := range c.Known {
			if k.CreatureID == id && k.State != 0 {
				id = 0x7778
			}
		}
		where += fmt.Sprintf(" NewKnownCreature(%#x)", id)
		o = call(t, w.emu, "_ZN11TConnection16NewKnownCreatureEm", a, id)
		goRet = c.NewKnownCreature(id, env, env)
		emuRet = func() any { return o.EAX }
	case 23:
		flag := r.IntN(2) == 0
		for _, k := range c.Known { // sem unchain, só a tabela que não está em nenhuma lista
			if k.State != 0 {
				flag = true
			}
		}
		where += fmt.Sprintf(" ClearKnownCreatureTable(%v)", flag)
		o = call(t, w.emu, "_ZN11TConnection23ClearKnownCreatureTableEb", a, b01(flag))
		c.ClearKnownCreatureTable(flag, env, env)
	default:
		where += fmt.Sprintf(" UnchainKnownCreature(%#x)", id)
		o = call(t, w.emu, "_ZN11TConnection20UnchainKnownCreatureEm", a, id)
		c.UnchainKnownCreature(id, env, env)
	}
	w.cnCompare(where, o, goRet, emuRet)
	for id, h := range w.heads {
		n := 0
		for e := h; e != nil; e = e.Next {
			if n++; n > 2000 {
				t.Fatalf("%s: a lista da criatura %#x virou um ciclo", where, id)
			}
		}
	}
}

func (w *cnWorld) cnCompare(where string, o emuclient.Result, goRet any, emuRet func() any) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(w.log.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errs, o.Errors())
	}
	w.log.calls, w.log.errs = nil, nil
	if emuRet != nil {
		if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet()); g != e {
			t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
		}
	}
	for i := 0; i < cnUsed; i++ {
		h, tb := w.image(i)
		cur, err := w.emu.Read(cnAddr(i)+cnRandom, len(h))
		if err != nil {
			t.Fatal(err)
		}
		cnCString(cur)
		for _, f := range cnFields {
			if !bytes.Equal(cur[f[0]:f[1]], h[f[0]:f[1]]) {
				t.Fatalf("%s: conexão %d, +%#x: Go % x, original % x", where, i, cnRandom+f[0], h[f[0]:f[1]], cur[f[0]:f[1]])
			}
		}
		etb, err := w.emu.Read(cnAddr(i)+cnKnown, len(tb))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(etb, tb) {
			for j := 0; j < len(tb); j += 16 {
				if !bytes.Equal(etb[j:j+16], tb[j:j+16]) {
					t.Fatalf("%s: conexão %d, entrada %d: Go % x, original % x", where, i, j/16, tb[j:j+16], etb[j:j+16])
				}
			}
		}
	}
	for k, a := range w.crAddr {
		b, err := w.emu.Read(a+cnCrHead, 4)
		if err != nil {
			t.Fatal(err)
		}
		if g, e := w.knownAddr(w.heads[w.crID[k]]), binary.LittleEndian.Uint32(b); g != e {
			t.Fatalf("%s: a cabeça da criatura %d Go %#x, original %#x", where, k, g, e)
		}
	}
}

func TestConnectionsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 2000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 11701, 223, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCnWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.cnStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
			// limpa as conexões do teste para o próximo mundo
			for i := 0; i < cnUsed; i++ {
				w.tab.Conns[i] = connection.Conn{}
				w.writeConn(i)
			}
		}
	})
}

// cnCString zera o que vem depois do terminador nos textos (o IP e o nome):
// o strcpy do original deixa o resto do texto anterior.
func cnCString(b []byte) {
	for _, f := range [][2]int{{cnIP - cnRandom, cnIP - cnRandom + 16}, {cnName - cnRandom, cnName - cnRandom + 30}} {
		if n := bytes.IndexByte(b[f[0]:f[1]], 0); n >= 0 {
			clear(b[f[0]+n : f[1]])
		}
	}
}

// cnGame é o connection.GameEnv do lado Go.
type cnGame struct{ cnEnv }

func (g cnGame) GameRunning() bool { return g.w.running }
func (g cnGame) CheckRight(id uint32, right int32) bool {
	g.rec("CheckRight", map[string]any{"char": id, "right": right})
	return g.w.rights[id]
}
func (g cnGame) SendPing(c *connection.Conn) {
	g.rec("SendPing", map[string]any{"conn": g.w.connAddr(c)})
}
func (g cnGame) SendMessage(c *connection.Conn, mode int32, text string) {
	g.rec("SendMessage", map[string]any{"conn": g.w.connAddr(c), "mode": mode, "text": text})
}
func (g cnGame) Log(file, text string) { g.w.logs = append(g.w.logs, file+": "+text) }
func (g cnGame) Player(id uint32) (bool, bool, bool, string, *connection.Conn) {
	k := g.idx(id)
	if k < 0 || !g.w.exists[id] {
		return false, false, false, "", nil
	}
	ps := g.w.ps[k]
	var c *connection.Conn
	if ps.conn >= 0 {
		c = &g.w.tab.Conns[ps.conn]
	}
	return true, ps.dying, ps.leaving, ps.name, c
}
func (g cnGame) LogoutPossible(id uint32) int32 {
	g.rec("LogoutPossible", map[string]any{"cr": g.w.crAddr[g.idx(id)]})
	return g.w.logout
}
func (g cnGame) DecreasePlayerPoolSlotSticky(id uint32) {
	g.rec("DecreasePlayerPoolSlotSticky", map[string]any{"char": id})
}
func (g cnGame) DecrementIsOnlineOrder(id uint32) {
	g.rec("DecrementIsOnlineOrder", map[string]any{"char": id})
}
func (g cnGame) TakeOver(id uint32, c *connection.Conn) {
	g.rec("TakeOver", map[string]any{"cr": g.w.crAddr[g.idx(id)], "conn": g.w.connAddr(c)})
}
func (g cnGame) NewPlayer(c *connection.Conn, id uint32) (string, bool) {
	g.rec("NewPlayer", map[string]any{"conn": g.w.connAddr(c), "id": id})
	if g.w.newErr {
		g.rec("DeletePlayer", map[string]any{})
		return "", false
	}
	return g.w.newName, true
}

// cn2Prepare sorteia os personagens (o nome, se estão morrendo ou saindo,
// a conexão deles), o jogo, os direitos e o que os stubs devolvem.
func (w *cnWorld) cn2Prepare(r *rand.Rand) {
	w.ps = make([]cnPlayer, len(w.crID))
	for k := range w.ps {
		w.ps[k] = cnPlayer{name: []string{"Ana", "Bob Smith", "X"}[r.IntN(3)], dying: r.IntN(6) == 0,
			leaving: r.IntN(4) == 0, conn: r.IntN(cnUsed+3) - 3}
	}
	w.cnPrepare(r) // as criaturas e os personagens no emulador
	w.running = r.IntN(6) != 0
	w.rights = map[uint32]bool{}
	var rights []string
	for _, id := range w.crID {
		if r.IntN(3) == 0 {
			w.rights[id] = true
			rights = append(rights, fmt.Sprintf("%d:70", id))
		}
	}
	w.logout = []int32{0, 0, 1, 2}[r.IntN(4)]
	w.newName, w.newErr = []string{"Newbie", "Some One"}[r.IntN(2)], r.IntN(4) == 0
	q := map[string]any{"GameRunning": b01(w.running), "CheckRight": append([]string{}, rights...),
		"LogoutPossibleRet": []int32{w.logout}, "NewPlayerName": w.newName, "NewPlayerError": b01(w.newErr)}
	players, creatures := map[string]any{}, map[string]any{}
	for k, id := range w.crID {
		creatures[fmt.Sprint(id)] = w.crAddr[k]
		if w.exists[id] {
			players[fmt.Sprint(id)] = w.crAddr[k]
		}
	}
	q["GetPlayer"], q["GetCreatureID"] = players, creatures
	if err := w.emu.QMData(q); err != nil {
		w.t.Fatal(err)
	}
}

func (w *cnWorld) cn2Step(r *rand.Rand, where string, data uint32) {
	t := w.t
	w.cn2Prepare(r)
	env := cnEnv{w}
	game := cnGame{env}
	i := r.IntN(cnUsed)
	c := &w.tab.Conns[i]
	a := cnAddr(i)
	// os relógios nas fronteiras
	if r.IntN(2) == 0 {
		c.TimeStamp = w.round - []uint32{29, 30, 31, 59, 60, 61, 88, 89, 90, 91, 200}[r.IntN(11)]
		if r.IntN(3) == 0 {
			c.TimeStamp = w.round + r.Uint32N(10) // saindo: o prazo ainda não venceu
		}
		c.TimeStampAction = w.round - []uint32{899, 900, 901, 958, 959, 960, 961, 5}[r.IntN(8)]
		c.State = []int32{3, 4, 4, 4, 5, 6, 7}[r.IntN(7)]
		c.ConnectionIsOk = r.IntN(5) != 0
		w.writeConn(i)
	}
	w.logs = nil
	var o emuclient.Result
	var goRet any
	var emuRet func() any
	empty := true
	for _, k := range c.Known {
		if k.State != 0 {
			empty = false
		}
	}
	switch k := r.IntN(6); {
	case k < 3:
		where += fmt.Sprintf(" Process(%d, estado %d)", i, c.State)
		o = call(t, w.emu, "_ZN11TConnection7ProcessEv", a)
		c.Process(env, game, env)
	case k == 3:
		where += " ProcessConnections"
		o = call(t, w.emu, "_Z18ProcessConnectionsv")
		w.tab.ProcessConnections(env, game, env)
	default:
		if !empty { // a pré-condição de ClearKnownCreatureTable(false)
			return
		}
		if r.IntN(3) != 0 {
			c.State = 3
			w.writeConn(i)
		}
		pkt := binary.LittleEndian.AppendUint16(nil, uint16([]int{0, 1, 2, 3, 0xffff}[r.IntN(5)]))
		pkt = binary.LittleEndian.AppendUint16(pkt, uint16(770))
		id := w.crID[r.IntN(len(w.crID))]
		if r.IntN(4) == 0 {
			id = 0x40000900 // um personagem que não está no jogo
		}
		pkt = binary.LittleEndian.AppendUint32(pkt, id)
		if r.IntN(8) == 0 {
			pkt = pkt[:r.IntN(len(pkt))]
		}
		if err := w.emu.Write(data, append(pkt, make([]byte, 4)...)); err != nil {
			t.Fatal(err)
		}
		rb := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", data, len(pkt)).addr
		where += fmt.Sprintf(" JoinGame(%d, estado %d, % x)", i, c.State, pkt)
		o = call(t, w.emu, "_ZN11TConnection8JoinGameER11TReadBuffer", a, rb)
		goRet = c.JoinGame(stream.NewReadBuffer(pkt), env, game, env)
		emuRet = func() any { return o.EAX&0xff != 0 }
	}
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if g, e := strings.Join(w.logs, ""), strings.Join(logs, ""); g != e {
		t.Fatalf("%s: logs Go %q, original %q", where, g, e)
	}
	w.cnCompare(where, o, goRet, emuRet)
}

func TestConnectionsProcessAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 11801, 227, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z11GameRunningv", "_Z10CheckRightm5RIGHT", "_Z11SendMessageP11TConnectioniPcz",
			"_ZN9TCreature14LogoutPossibleEv", "_Z28DecreasePlayerPoolSlotStickym", "_Z22DecrementIsOnlineOrderm",
			"_ZN7TPlayer8TakeOverEP11TConnection", "_ZN7TPlayerC1EP11TConnectionm", "_ZN7TPlayerD0Ev"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		data, err := emu.Alloc(64, nil)
		if err != nil {
			t.Fatal(err)
		}
		for k := lo; k < hi; k++ {
			w := newCnWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.cn2Step(r, fmt.Sprintf("mundo %d op %d", k, i), data)
			}
			for i := 0; i < cnUsed; i++ {
				w.tab.Conns[i] = connection.Conn{}
				w.writeConn(i)
			}
		}
	})
}

// connOfEntry é a TConnection dona da entrada (nil: nenhuma).
func connOfEntry(k *connection.KnownCreature) *connection.Conn {
	c, _ := k.Conn.(*connection.Conn)
	return c
}
