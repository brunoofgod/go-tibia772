package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As falas, os canais e os pedidos aos gamemasters (receiving.c, fatia 2):
// 3 conexões e 5 jogadores (o TPlayer no emulador com o nome, o nível, a
// conexão e os campos do pedido), o pacote num TReadBuffer de verdade e o
// resto como stubs que registram. O teste compara as chamadas, os erros, os
// prints, a exceção de leitura e os campos do pedido de cada jogador.

const (
	rtPlSkills  = 0x4
	rtPlConn    = 0x318
	rtPlRequest = 0x3c0 // Request, RequestTimestamp, RequestProcessingGamemaster, TutorActivities
)

type rtPlayer struct {
	c        *creature.Creature
	addr     uint32
	skill    uint32
	conn     int // a conexão dele (-1: nenhuma)
	level    int32
	request  [4]uint32
	hasRight map[int32]bool
}

type rtWorld struct {
	t       *testing.T
	emu     *emuclient.Client
	log     *sdLog
	conns   []uint32
	state   []int32
	data    uint32
	players []*rtPlayer
	// o que esta operação sorteou
	hasConn    bool
	connPlayer map[int]*rtPlayer
	order      []int
	nch        int32
	subscribed map[string]bool
	available  map[string]bool
	creature   map[uint32]*rtPlayer // GetCreature(id)
	byID       map[uint32]*rtPlayer // GetPlayer(id)
	round      uint32
	dynSeq     []int32
	identify   [][2]int32 // código, índice do jogador (-1: nenhum)
	charID     []int32
	charName   []string
	joinRet    []int32
	throws     map[string]*[]int32
}

func newRtWorld(t *testing.T, emu *emuclient.Client) *rtWorld {
	t.Helper()
	for _, fn := range []string{"_Z5printiPcz", "_ZN11TConnection9GetPlayerEv", "_Z10CheckRightm5RIGHT",
		"_ZN6TSkill3GetEv", "_Z19GetNumberOfChannelsv", "_Z17ChannelSubscribedim", "_Z16ChannelAvailableim",
		"_ZN9TCreature8ToDoTalkEiPcS0_b", "_ZN9TCreature9ToDoStartEv", "_ZN9TCreature9ToDoYieldEv",
		"_Z10SendResultP11TConnection6RESULT", "_Z11GetCreaturem", "_Z16AddDynamicStringPc",
		"_Z18GetFirstConnectionv", "_Z17GetNextConnectionv", "_Z11SendMessageP11TConnectioniPcz",
		"_Z8SendTalkP11TConnectionmPciS1_i", "_Z16SendCloseRequestP11TConnection", "_Z14IdentifyPlayerPcbbRP7TPlayer",
		"_Z9GetPlayerm", "_Z14GetCharacterIDPc", "_Z16GetCharacterNamePc", "_Z11JoinChannelim",
		"_Z12LeaveChannelimb", "_Z11OpenChannelm", "_Z15InviteToChannelmPc", "_Z18ExcludeFromChannelmPc",
		"_Z12SendChannelsP11TConnection", "_Z15SendOpenChannelP11TConnectioni",
		"_Z18SendOpenOwnChannelP11TConnectioni", "_Z20SendOpenRequestQueueP11TConnection",
		"_Z20SendExistingRequestsP11TConnection", "_Z18SendPrivateChannelP11TConnectionPc",
		"_Z17SendFinishRequestP11TConnectionPc", "_Z23DeleteGamemasterRequestPc"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w := &rtWorld{t: t, emu: emu, log: &sdLog{}}
	alloc := func(n int, mem []byte) uint32 {
		a, err := emu.Alloc(n, mem)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	for k := 0; k < 3; k++ {
		w.conns = append(w.conns, alloc(rvConnSize, nil))
		w.state = append(w.state, 0)
	}
	w.data = alloc(0x400, nil)
	names := []string{"Ana", "Bob", "Gamemaster Carl", "Dora the Tutor", "Eve"}
	for k, n := range names {
		p := &rtPlayer{c: &creature.Creature{ID: uint32(0x40000400 + k), Name: n}, conn: -1}
		p.skill = alloc(spSkillLen, nil)
		mem := make([]byte, 0x400)
		binary.LittleEndian.PutUint32(mem[smCrID:], p.c.ID)
		copy(mem[smCrName:], n)
		binary.LittleEndian.PutUint32(mem[rtPlSkills:], p.skill)
		p.addr = alloc(len(mem), mem)
		w.players = append(w.players, p)
	}
	return w
}

// rtEnv é o decode.Env e o decode.ChatEnv do lado Go.
type rtEnv struct{ w *rtWorld }

func (e rtEnv) rec(fn string, args map[string]any) {
	args["fn"] = fn
	e.w.log.calls = append(e.w.log.calls, canon(args))
}
func (e rtEnv) throw(name string) error {
	if code := popInt(e.w.throws[name]); code != 0 {
		return result.Result(code)
	}
	return nil
}
func (e rtEnv) idx(c decode.Conn) int {
	for i, a := range e.w.conns {
		if c == decode.Conn(a) {
			return i
		}
	}
	return -1
}
func (e rtEnv) pl(c *creature.Creature) *rtPlayer {
	for _, p := range e.w.players {
		if p.c == c {
			return p
		}
	}
	panic("jogador desconhecido")
}
func (e rtEnv) connAddr(c decode.Conn) uint32 {
	if c == nil {
		return 0
	}
	return c.(uint32)
}

// o decode.Env (só o que a fatia 2 usa)
func (e rtEnv) Error(text string)              { e.w.log.Error(text) }
func (e rtEnv) Print(level int32, text string) { e.w.log.Print(level, text) }
func (e rtEnv) State(c decode.Conn) int32      { return e.w.state[e.idx(c)] }
func (e rtEnv) Player(c decode.Conn) *creature.Creature {
	if p := e.w.connPlayer[e.idx(c)]; p != nil {
		return p.c
	}
	return nil
}
func (e rtEnv) Position(decode.Conn) (int32, int32, int32)           { panic("não usado") }
func (e rtEnv) IsVisible(decode.Conn, int32, int32, int32) bool      { panic("não usado") }
func (e rtEnv) IsOnMap(int32, int32, int32) bool                     { panic("não usado") }
func (e rtEnv) ObjectTypeExists(int32) bool                          { panic("não usado") }
func (e rtEnv) ToDoClear(*creature.Creature) (bool, error)           { panic("não usado") }
func (e rtEnv) ToDoAdd(*creature.Creature, creature.ToDoEntry) error { panic("não usado") }
func (e rtEnv) ToDoStop(*creature.Creature)                          { panic("não usado") }
func (e rtEnv) ToDoRotate(*creature.Creature, int32) error           { panic("não usado") }
func (e rtEnv) SendSnapback(decode.Conn)                             { panic("não usado") }
func (e rtEnv) SendFieldData(decode.Conn, int32, int32, int32)       { panic("não usado") }
func (e rtEnv) GetObject(uint32, int32, int32, int32, int32, item.ObjectType) world.Object {
	panic("não usado")
}
func (e rtEnv) ObjectExists(world.Object) bool   { panic("não usado") }
func (e rtEnv) Look(uint32, world.Object) error  { panic("não usado") }
func (e rtEnv) ObjectType(int32) item.ObjectType { panic("não usado") }
func (e rtEnv) ToDoStart(p *creature.Creature) error {
	e.rec("ToDoStart", map[string]any{"cr": e.pl(p).addr})
	return e.throw("ToDoStart")
}
func (e rtEnv) ToDoYield(p *creature.Creature) {
	e.rec("ToDoYield", map[string]any{"cr": e.pl(p).addr})
}
func (e rtEnv) SendResult(c decode.Conn, r result.Result) {
	e.rec("SendResult", map[string]any{"conn": e.connAddr(c), "result": int32(r)})
}

// o decode.ChatEnv
func (e rtEnv) CheckRight(id uint32, right int32) bool {
	e.rec("CheckRight", map[string]any{"char": id, "right": right})
	for _, p := range e.w.players {
		if p.c.ID == id {
			return p.hasRight[right]
		}
	}
	return false
}
func (e rtEnv) Level(p *creature.Creature) int32 { return e.pl(p).level }
func (e rtEnv) NumberOfChannels() int32          { return e.w.nch }
func (e rtEnv) ChannelSubscribed(ch int32, id uint32) bool {
	return e.w.subscribed[fmt.Sprintf("%d:%d", ch, id)]
}
func (e rtEnv) ChannelAvailable(ch int32, id uint32) bool {
	return e.w.available[fmt.Sprintf("%d:%d", ch, id)]
}
func (e rtEnv) ToDoTalk(p *creature.Creature, mode int32, addressee, text string, spam bool) error {
	e.rec("ToDoTalk", map[string]any{"cr": e.pl(p).addr, "mode": mode, "addressee": fromLatin1(addressee),
		"text": fromLatin1(text), "spam": b01(spam)})
	return e.throw("ToDoTalk")
}
func (e rtEnv) CreatureName(id uint32) (string, bool) {
	if p := e.w.creature[id]; p != nil {
		return p.c.Name, true
	}
	return "", false
}
func (e rtEnv) AddDynamicString(text string) uint32 {
	e.rec("AddDynamicString", map[string]any{"text": fromLatin1(text)})
	return uint32(popInt(&e.w.dynSeq))
}
func (e rtEnv) Round() uint32 { return e.w.round }
func (e rtEnv) Connections() []decode.Conn {
	var out []decode.Conn
	for _, i := range e.w.order {
		out = append(out, decode.Conn(e.w.conns[i]))
	}
	return out
}
func (e rtEnv) PlayerConnection(p *creature.Creature) decode.Conn {
	if i := e.pl(p).conn; i >= 0 {
		return decode.Conn(e.w.conns[i])
	}
	return nil
}
func (e rtEnv) Request(p *creature.Creature) (uint32, uint32) {
	r := e.pl(p).request
	return r[0], r[2]
}
func (e rtEnv) SetRequest(p *creature.Creature, text, ts, gm uint32) {
	q := e.pl(p)
	q.request[0], q.request[1], q.request[2] = text, ts, gm
}
func (e rtEnv) SetRequestGamemaster(p *creature.Creature, gm uint32) { e.pl(p).request[2] = gm }
func (e rtEnv) ClearRequest(p *creature.Creature)                    { e.pl(p).request[0] = 0 }
func (e rtEnv) AddTutorActivity(p *creature.Creature)                { e.pl(p).request[3]++ }
func (e rtEnv) IdentifyPlayer(name string, exact, ignoreGM bool) (int32, *creature.Creature) {
	e.rec("IdentifyPlayer", map[string]any{"name": fromLatin1(name), "exact": b01(exact), "ignoreGM": b01(ignoreGM)})
	r := [2]int32{-1, -1}
	if len(e.w.identify) > 0 {
		r, e.w.identify = e.w.identify[0], e.w.identify[1:]
	}
	if r[1] < 0 {
		return r[0], nil
	}
	return r[0], e.w.players[r[1]].c
}
func (e rtEnv) PlayerByID(id uint32) *creature.Creature {
	if p := e.w.byID[id]; p != nil {
		return p.c
	}
	return nil
}
func (e rtEnv) CharacterID(name string) uint32 {
	e.rec("GetCharacterID", map[string]any{"name": fromLatin1(name)})
	return uint32(popInt(&e.w.charID))
}
func (e rtEnv) CharacterName(name string) string {
	e.rec("GetCharacterName", map[string]any{"name": fromLatin1(name)})
	n := "Unknown"
	if len(e.w.charName) > 0 {
		n, e.w.charName = e.w.charName[0], e.w.charName[1:]
	}
	return n
}
func (e rtEnv) JoinChannel(ch int32, id uint32) (bool, error) {
	e.rec("JoinChannel", map[string]any{"ch": ch, "cr": id})
	if err := e.throw("JoinChannel"); err != nil {
		return false, err
	}
	return popInt(&e.w.joinRet)&1 != 0, nil
}
func (e rtEnv) LeaveChannel(ch int32, id uint32, flag bool) {
	e.rec("LeaveChannel", map[string]any{"ch": ch, "cr": id, "flag": b01(flag)})
}
func (e rtEnv) OpenChannel(id uint32) error {
	e.rec("OpenChannel", map[string]any{"cr": id})
	return e.throw("OpenChannel")
}
func (e rtEnv) InviteToChannel(id uint32, name string) error {
	e.rec("InviteToChannel", map[string]any{"cr": id, "name": fromLatin1(name)})
	return e.throw("InviteToChannel")
}
func (e rtEnv) ExcludeFromChannel(id uint32, name string) error {
	e.rec("ExcludeFromChannel", map[string]any{"cr": id, "name": fromLatin1(name)})
	return e.throw("ExcludeFromChannel")
}
func (e rtEnv) SendMessage(c decode.Conn, mode int32, text string) {
	e.rec("SendMessage", map[string]any{"conn": e.connAddr(c), "mode": mode, "text": fromLatin1(text)})
}
func (e rtEnv) SendTalk(c decode.Conn, id uint32, name string, mode int32, text string, data int32) {
	e.rec("SendTalk", map[string]any{"conn": e.connAddr(c), "id": id, "name": fromLatin1(name), "mode": mode,
		"text": fromLatin1(text), "data": data})
}
func (e rtEnv) connRec(fn string, c decode.Conn)   { e.rec(fn, map[string]any{"conn": e.connAddr(c)}) }
func (e rtEnv) SendCloseRequest(c decode.Conn)     { e.connRec("SendCloseRequest", c) }
func (e rtEnv) SendChannels(c decode.Conn)         { e.connRec("SendChannels", c) }
func (e rtEnv) SendOpenRequestQueue(c decode.Conn) { e.connRec("SendOpenRequestQueue", c) }
func (e rtEnv) SendExistingRequests(c decode.Conn) { e.connRec("SendExistingRequests", c) }
func (e rtEnv) SendOpenChannel(c decode.Conn, ch int32) {
	e.rec("SendOpenChannel", map[string]any{"conn": e.connAddr(c), "ch": ch})
}
func (e rtEnv) SendOpenOwnChannel(c decode.Conn, ch int32) {
	e.rec("SendOpenOwnChannel", map[string]any{"conn": e.connAddr(c), "ch": ch})
}
func (e rtEnv) SendPrivateChannel(c decode.Conn, name string) {
	e.rec("SendPrivateChannel", map[string]any{"conn": e.connAddr(c), "name": fromLatin1(name)})
}
func (e rtEnv) SendFinishRequest(c decode.Conn, name string) {
	e.rec("SendFinishRequest", map[string]any{"conn": e.connAddr(c), "name": fromLatin1(name)})
}
func (e rtEnv) DeleteGamemasterRequest(name string) {
	e.rec("DeleteGamemasterRequest", map[string]any{"name": fromLatin1(name)})
}

// rtPrepare sorteia as conexões, os jogadores, os direitos, os canais e o
// que os stubs devolvem, e os escreve no emulador.
func (w *rtWorld) rtPrepare(r *rand.Rand, needPlayer bool) {
	w.hasConn = r.IntN(15) != 0
	w.connPlayer = map[int]*rtPlayer{}
	connPlayer := map[string]any{}
	for i, a := range w.conns {
		w.state[i] = []int32{2, 3, 4, 4, 5, 6, 7}[r.IntN(7)]
		st := make([]byte, 4)
		binary.LittleEndian.PutUint32(st, uint32(w.state[i]))
		if err := w.emu.Write(a+rvState, st); err != nil {
			w.t.Fatal(err)
		}
		if r.IntN(6) != 0 || (i == 0 && needPlayer) {
			p := w.players[r.IntN(len(w.players))]
			w.connPlayer[i] = p
			connPlayer[fmt.Sprint(a)] = p.addr
		}
	}
	w.order = r.Perm(len(w.conns))
	w.nch = []int32{0, 4, 8, 12}[r.IntN(4)]
	w.subscribed, w.available = map[string]bool{}, map[string]bool{}
	w.creature, w.byID = map[uint32]*rtPlayer{}, map[uint32]*rtPlayer{}
	var rights, subscribed, available []string
	byCreature, byID := map[string]any{}, map[string]any{}
	get := map[string]any{}
	for _, p := range w.players {
		p.level = []int32{0, 1, 2, 50}[r.IntN(4)]
		get[fmt.Sprint(p.skill)] = uint32(p.level)
		p.hasRight = map[int32]bool{}
		for _, right := range []int32{9, 10, 14, 16} {
			if r.IntN(2) == 0 {
				p.hasRight[right] = true
				rights = append(rights, fmt.Sprintf("%d:%d", p.c.ID, right))
			}
		}
		for ch := int32(0); ch < 13; ch++ {
			k := fmt.Sprintf("%d:%d", ch, p.c.ID)
			if r.IntN(2) == 0 {
				w.subscribed[k], subscribed = true, append(subscribed, k)
			}
			if r.IntN(2) == 0 {
				w.available[k], available = true, append(available, k)
			}
		}
		if r.IntN(4) != 0 {
			w.creature[p.c.ID], byCreature[fmt.Sprint(p.c.ID)] = p, p.addr
		}
		if r.IntN(4) != 0 {
			w.byID[p.c.ID], byID[fmt.Sprint(p.c.ID)] = p, p.addr
		}
		// o pedido (às vezes atendido por um dos outros) e a conexão
		p.request = [4]uint32{0, r.Uint32N(1000), 0, r.Uint32N(5)}
		if r.IntN(2) == 0 {
			p.request[0] = 1 + r.Uint32N(50)
		}
		if r.IntN(2) == 0 {
			p.request[2] = w.players[r.IntN(len(w.players))].c.ID
		}
		p.conn = r.IntN(len(w.conns)+1) - 1
		mem := make([]byte, 16)
		for k, v := range p.request {
			binary.LittleEndian.PutUint32(mem[4*k:], v)
		}
		connA := uint32(0)
		if p.conn >= 0 {
			connA = w.conns[p.conn]
		}
		if err := w.emu.Write(p.addr+rtPlRequest, mem); err != nil {
			w.t.Fatal(err)
		}
		if err := w.emu.Write(p.addr+rtPlConn, le32(int32(connA))); err != nil {
			w.t.Fatal(err)
		}
	}
	w.round = r.Uint32()
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		w.t.Fatal(err)
	}
	w.dynSeq = []int32{1 + r.Int32N(100), 1 + r.Int32N(100)}
	w.identify = nil
	var identify [][2]uint32
	for k := 0; k < 2; k++ {
		code, i := []int32{0, 0, 0, -1, -2}[r.IntN(5)], int32(-1)
		if code == 0 {
			i = r.Int32N(int32(len(w.players)))
		}
		w.identify = append(w.identify, [2]int32{code, i})
		addr := uint32(0)
		if i >= 0 {
			addr = w.players[i].addr
		}
		identify = append(identify, [2]uint32{uint32(code), addr})
	}
	w.charID = []int32{[]int32{0, int32(w.players[r.IntN(len(w.players))].c.ID)}[r.IntN(2)]}
	w.charName = []string{[]string{"Ana", "Bob Smith"}[r.IntN(2)]}
	w.joinRet = []int32{r.Int32N(2)}
	w.throws = map[string]*[]int32{}
	q := map[string]any{"ConnPlayer": connPlayer, "CheckRight": append([]string{}, rights...),
		"SkillGet": get, "NumberOfChannels": w.nch, "ChannelSubscribed": append([]string{}, subscribed...),
		"ChannelAvailable": append([]string{}, available...), "GetCreatureID": byCreature, "GetPlayer": byID,
		"AddDynamicStringSeq": append([]int32{}, w.dynSeq...), "IdentifyPlayer": identify,
		"GetCharacterID": append([]int32{}, w.charID...), "GetCharacterName": append([]string{}, w.charName...),
		"JoinChannelRet": append([]int32{}, w.joinRet...)}
	var conns []uint32
	for _, i := range w.order {
		conns = append(conns, w.conns[i])
	}
	q["Connections"] = conns
	for _, n := range []string{"ToDoTalk", "ToDoStart", "JoinChannel", "OpenChannel", "InviteToChannel", "ExcludeFromChannel"} {
		s := []int32{0}
		if r.IntN(5) == 0 {
			s = []int32{1 + r.Int32N(61)}
		}
		w.throws[n] = &s
		q[n+"Seq"] = append([]int32{}, s...)
	}
	if err := w.emu.QMData(q); err != nil {
		w.t.Fatal(err)
	}
}

// rtString escreve um texto como o cliente (o tamanho e os bytes).
func rtString(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint16(b, uint16(len(s)))
	return append(b, s...)
}

// rtText sorteia um texto do cliente: vazio, curto, com quebra de linha,
// com NUL, maior que o buffer.
func rtText(r *rand.Rand) string {
	switch r.IntN(8) {
	case 0:
		return ""
	case 1:
		return "hi\nthere"
	case 2:
		return "a\x00b"
	case 3:
		return strings.Repeat("long text ", 30)
	case 4:
		return []string{"Ana", "Bob", "Gamemaster Carl", "Dora the Tutor", "Eve"}[r.IntN(5)]
	}
	return []string{"hello", "buy sword", "x", "hi all"}[r.IntN(4)]
}

func (w *rtWorld) rtStep(r *rand.Rand, where string) {
	t := w.t
	k := r.IntN(13)
	w.rtPrepare(r, k == 3)
	env := rtEnv{w}
	m := decode.Commands{Env: env, Chat: env}
	var c decode.Conn = w.conns[0]
	conn := w.conns[0]
	if !w.hasConn {
		c, conn = nil, 0
	}
	var pkt []byte
	switch k {
	case 0: // CTalk
		mode := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 0, 16}[r.IntN(17)]
		pkt = append(pkt, byte(mode))
		switch mode {
		case 4, 7, 11, 15:
			pkt = rtString(pkt, rtText(r))
		case 5, 10, 14:
			pkt = binary.LittleEndian.AppendUint16(pkt, uint16([]int{0, 3, 7, 7, 9, 12, 40}[r.IntN(7)]))
		}
		pkt = rtString(pkt, rtText(r))
	case 2, 4, 5: // JoinChannel, LeaveChannel
		pkt = binary.LittleEndian.AppendUint16(pkt, uint16([]int{0, 3, 3, 5, 11, 12, 60}[r.IntN(7)]))
	case 3, 6, 7, 9, 10: // os de nome
		pkt = rtString(pkt, rtText(r))
	}
	if r.IntN(10) == 0 && len(pkt) > 0 {
		pkt = pkt[:r.IntN(len(pkt))]
	}
	if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
		t.Fatal(err)
	}
	rbAddr := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
	rb := stream.NewReadBuffer(pkt)
	var o emuclient.Result
	var goErr error
	cmds := []struct {
		name, fn string
		buf      bool
		run      func() error
	}{
		{"CTalk", "_Z5CTalkP11TConnectionR11TReadBuffer", true, func() error { return m.CTalk(c, rb) }},
		{"CGetChannels", "_Z12CGetChannelsP11TConnection", false, func() error { m.CGetChannels(c); return nil }},
		{"CJoinChannel", "_Z12CJoinChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CJoinChannel(c, rb) }},
		{"CPrivateChannel", "_Z15CPrivateChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CPrivateChannel(c, rb) }},
		{"CJoinChannel", "_Z12CJoinChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CJoinChannel(c, rb) }},
		{"CLeaveChannel", "_Z13CLeaveChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CLeaveChannel(c, rb) }},
		{"CProcessRequest", "_Z15CProcessRequestP11TConnectionR11TReadBuffer", true, func() error { return m.CProcessRequest(c, rb) }},
		{"CRemoveRequest", "_Z14CRemoveRequestP11TConnectionR11TReadBuffer", true, func() error { return m.CRemoveRequest(c, rb) }},
		{"CCancelRequest", "_Z14CCancelRequestP11TConnection", false, func() error { m.CCancelRequest(c); return nil }},
		{"CInviteToChannel", "_Z16CInviteToChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CInviteToChannel(c, rb) }},
		{"CExcludeFromChannel", "_Z19CExcludeFromChannelP11TConnectionR11TReadBuffer", true, func() error { return m.CExcludeFromChannel(c, rb) }},
		{"COpenChannel", "_Z12COpenChannelP11TConnection", false, func() error { return m.COpenChannel(c) }},
		{"CTalk", "_Z5CTalkP11TConnectionR11TReadBuffer", true, func() error { return m.CTalk(c, rb) }},
	}
	cmd := cmds[k]
	if k == 12 { // CTalk com um modo de canal ou de pedido
		pkt = append(pkt[:0], byte([]int{5, 6, 8, 10, 14}[r.IntN(5)]))
		if pkt[0] != 6 && pkt[0] != 8 {
			pkt = binary.LittleEndian.AppendUint16(pkt, uint16([]int{0, 3, 7, 7, 9}[r.IntN(5)]))
		}
		pkt = rtString(pkt, rtText(r))
		if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
			t.Fatal(err)
		}
		rbAddr = newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
		rb = stream.NewReadBuffer(pkt)
	}
	where += " " + cmd.name
	if cmd.buf {
		o = call(t, w.emu, cmd.fn, conn, rbAddr)
	} else {
		o = call(t, w.emu, cmd.fn, conn)
	}
	goErr = cmd.run()
	w.rtCompare(where, o, goErr)
}

func (w *rtWorld) rtCompare(where string, o emuclient.Result, goErr error) {
	t := w.t
	t.Helper()
	rv := &rvWorld{t: t, log: w.log}
	rv.rvCompare(where, o, -1, false, goErr)
	for _, p := range w.players {
		mem, err := w.emu.Read(p.addr+rtPlRequest, 16)
		if err != nil {
			t.Fatal(err)
		}
		var got [4]uint32
		for k := range got {
			got[k] = binary.LittleEndian.Uint32(mem[4*k:])
		}
		if got != p.request {
			t.Fatalf("%s: o pedido de %s Go %v, original %v", where, p.c.Name, p.request, got)
		}
	}
}

func TestReceivingChatAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 11001, 179, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRtWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.rtStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
