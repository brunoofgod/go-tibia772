package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A comunicação (communication.c, fatia 3): o login (HandleLogin e
// PerformRegistration), com a fila de espera, a mensagem ao cliente e o
// socket de verdade (o modelo da fatia 2), e o QueryManager, o pool dos
// personagens e o RSA como stubs. O teste compara o retorno, as chamadas,
// os erros, os prints, os logs, a fila, as conexões (o estado, o pacote de
// entrada, a chave e o anel) e os 2 slots do pool (o desta thread e o de
// outra).

const (
	lgSlotSize   = 0x1158 + 30*100
	lgPrivate    = 0x8131c60
	lgTermVer    = 0x81283c0
	lgPID        = 1000
	lgQM         = 0x51510000
	lgSlotLocked = 0x4
	lgSlotProf   = 0x44
	lgSlotAcct   = 0xf34
	lgSlotName   = 0xf3c
	lgSlotRights = 0xf5a
	lgSlotGuild  = 0xf66
	lgSlotRank   = 0xf85
	lgSlotTitle  = 0xfa4
	lgSlotBuddyN = 0xfc4
	lgSlotBuddy  = 0xfc8
	lgSlotBName  = 0x1158
)

var lgNames = []string{"Ana", "ANA", "Bob Smith", "Carla", "Dino the Very Long Name Here!", "J\xf6rg"}

// lgSlot é um slot do pool (o TPlayerData) dos dois lados.
type lgSlot struct {
	addr               uint32
	locked             int32
	id, account        uint32
	sex, profession    int32
	name               string
	rights             [12]byte
	guild, rank, title string
	buddyIDs           []uint32
	buddyNames         []string
}

func (s *lgSlot) Locked() int32       { return s.locked }
func (s *lgSlot) CharacterID() uint32 { return s.id }
func (s *lgSlot) AccountID() uint32   { return s.account }
func (s *lgSlot) Profession() int32   { return s.profession }
func (s *lgSlot) Rights() [12]byte    { return s.rights }
func (s *lgSlot) NumBuddies() int32   { return int32(len(s.buddyIDs)) }
func (s *lgSlot) Fill(sex int32, account uint32, name string, rights [12]byte, guild, rank, title string) {
	s.sex, s.account, s.name, s.rights, s.guild, s.rank, s.title = sex, account, name, rights, guild, rank, title
}
func (s *lgSlot) SetBuddies(ids []uint32, names []string) {
	s.buddyIDs, s.buddyNames = append([]uint32{}, ids...), append([]string{}, names...)
}

// image é a memória do slot.
func (s *lgSlot) image() []byte {
	b := make([]byte, lgSlotSize)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	str := func(off, n int, v string) { copy(b[off:off+n-1], v) }
	put(0, s.id)
	put(lgSlotLocked, uint32(s.locked))
	put(lgSlotProf, uint32(s.profession))
	put(lgSlotAcct, s.account)
	put(lgSlotAcct+4, uint32(s.sex))
	str(lgSlotName, 30, s.name)
	copy(b[lgSlotRights:], s.rights[:])
	str(lgSlotGuild, 31, s.guild)
	str(lgSlotRank, 31, s.rank)
	str(lgSlotTitle, 31, s.title)
	put(lgSlotBuddyN, uint32(len(s.buddyIDs)))
	for j, id := range s.buddyIDs {
		put(lgSlotBuddy+4*j, id)
		str(lgSlotBName+30*j, 30, s.buddyNames[j])
	}
	return b
}

// lgCString zera o que vem depois do terminador nos textos do slot (o
// strcpy do original deixa o resto do texto anterior).
func lgCString(b []byte) {
	f := [][2]int{{lgSlotName, 30}, {lgSlotGuild, 31}, {lgSlotRank, 31}, {lgSlotTitle, 31}}
	for j := 0; j < 100; j++ {
		f = append(f, [2]int{lgSlotBName + 30*j, 30})
	}
	for _, x := range f {
		if n := bytes.IndexByte(b[x[0]:x[0]+x[1]], 0); n >= 0 {
			clear(b[x[0]+n : x[0]+x[1]])
		}
	}
}

// lgQMgr é o QueryManager do lado Go (o mesmo stub do emulador).
type lgQMgr struct {
	w         *lgWorld
	connected bool
}

func (q *lgQMgr) Connected() bool { return q.connected }
func (q *lgQMgr) Close()          { q.w.rec(map[string]any{"fn": "QMClose"}) }
func (q *lgQMgr) DecrementIsOnline(id uint32) {
	q.w.rec(map[string]any{"fn": "decrementIsOnline", "this": uint32(lgQM), "id": id})
}
func (q *lgQMgr) LoginGame(account uint32, name *string, password, ip string, private, gm bool) (int32, communication.LoginData) {
	q.w.rec(map[string]any{"fn": "loginGame", "account": account, "name": fromLatin1(*name), "password": fromLatin1(password),
		"ip": ip, "private": b01(private), "zero": 0, "gm": b01(gm)})
	ret := int32(0)
	if len(q.w.loginRet) > 0 {
		ret, q.w.loginRet = q.w.loginRet[0], q.w.loginRet[1:]
	}
	return ret, q.w.loginData
}

type lgWorld struct {
	*ioWorld
	cfg       communication.LoginConfig
	slots     [2]*lgSlot
	connected bool
	connSeq   []bool
	loginRet  []int32
	loginData communication.LoginData
	assign    int // 0 nenhum, 1 o desta thread, 2 o de outra
	online    bool
	starting  bool
	ending    bool
	rsaThrow  string
	players   int32
	newbies   int32
	orders    int32
}

// lgEnv é o communication.LoginEnv do lado Go.
type lgEnv struct {
	ioEnv
	w *lgWorld
}

func (e lgEnv) PlayersOnline() int32    { return e.w.players }
func (e lgEnv) NewbiesOnline() int32    { return e.w.newbies }
func (e lgEnv) OrderBufferSpace() int32 { return e.w.orders }
func (e lgEnv) QueryManager() communication.QueryManager {
	e.w.rec(map[string]any{"fn": "QMConnect"})
	ok := e.w.connected
	if len(e.w.connSeq) > 0 {
		ok, e.w.connSeq = e.w.connSeq[0], e.w.connSeq[1:]
	}
	return &lgQMgr{w: e.w, connected: ok}
}
func (e lgEnv) AssignPlayerPoolSlot(id uint32, dontWait bool) communication.Slot {
	e.w.rec(map[string]any{"fn": "AssignPlayerPoolSlot", "id": id, "dontWait": b01(dontWait)})
	if e.w.assign == 0 {
		return nil
	}
	return e.w.slots[e.w.assign-1]
}
func (e lgEnv) slotRec(fn string, s communication.Slot) {
	e.w.rec(map[string]any{"fn": fn, "slot": s.(*lgSlot).addr})
}
func (e lgEnv) IncreasePlayerPoolSlotSticky(s communication.Slot) {
	e.slotRec("IncreasePlayerPoolSlotSticky", s)
}
func (e lgEnv) DecreasePlayerPoolSlotSticky(s communication.Slot) {
	e.slotRec("DecreasePlayerPoolSlotStickySlot", s)
}
func (e lgEnv) ReleasePlayerPoolSlot(s communication.Slot) { e.slotRec("ReleasePlayerPoolSlot", s) }
func (e lgEnv) IsPlayerOnline(name string) bool {
	e.w.rec(map[string]any{"fn": "IsPlayerOnline", "name": fromLatin1(name)})
	return e.w.online
}
func (e lgEnv) GameStarting() bool { return e.w.starting }
func (e lgEnv) GameEnding() bool {
	e.w.rec(map[string]any{"fn": "GameEnding"})
	return e.w.ending
}
func (e lgEnv) RSADecrypt(block []byte) error {
	if e.w.rsaThrow != "" {
		return fmt.Errorf("%s", e.w.rsaThrow)
	}
	return nil
}

func newLgWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *lgWorld {
	t.Helper()
	w := &lgWorld{ioWorld: newIoWorld(t, emu, r)}
	w.round = 2000 + r.Uint32N(1000)
	w.cm.Config = communication.Config{
		MaxPlayers: []int32{60, 100}[r.IntN(2)], PremiumPlayerBuffer: []int32{0, 10, 60}[r.IntN(3)],
		MaxNewbies: []int32{5, 30}[r.IntN(2)], PremiumNewbieBuffer: []int32{0, 3, 5}[r.IntN(3)],
	}
	if r.IntN(4) == 0 { // só premium
		w.cm.PremiumPlayerBuffer = w.cm.MaxPlayers
	}
	w.u32(cmMaxPlayers, uint32(w.cm.MaxPlayers))
	w.u32(cmMaxPlayers+4, uint32(w.cm.MaxNewbies))
	w.u32(cmMaxPlayers+8, uint32(w.cm.PremiumPlayerBuffer))
	w.u32(cmMaxPlayers+12, uint32(w.cm.PremiumNewbieBuffer))
	w.cfg.PrivateWorld = r.IntN(2) == 0
	w.put(lgPrivate, []byte{byte(b01(w.cfg.PrivateWorld))})
	tv := w.get(lgTermVer, 12)
	for i := range w.cfg.TerminalVersion {
		w.cfg.TerminalVersion[i] = int32(binary.LittleEndian.Uint32(tv[4*i:]))
	}
	// a fila e o estado da carga que o mundo anterior deixou
	for _, n := range lgNames {
		call(t, emu, "_Z22DeleteWaitinglistEntryPc", w.setName(n))
	}
	ef := w.get(cmPointer+20, 4)
	w.cm.EarliestFreeAccountAdmissionRound = binary.LittleEndian.Uint32(ef)
	for k := range w.slots {
		a, err := emu.Alloc(lgSlotSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.slots[k] = &lgSlot{addr: a}
	}
	return w
}

func (w *lgWorld) setName(s string) uint32 {
	w.put(w.msg, append([]byte(s), 0))
	return w.msg
}

// shuffleSlot sorteia o slot k (0 desta thread, 1 de outra).
func (w *lgWorld) shuffleSlot(r *rand.Rand, k int) {
	s := w.slots[k]
	s.locked = []int32{lgPID, 2000}[k]
	s.id = 0x40000100 + r.Uint32N(5)
	s.account = []uint32{0, 0, 777}[r.IntN(3)]
	s.sex, s.profession = r.Int32N(3), []int32{0, 0, 1, 2}[r.IntN(4)]
	s.name, s.guild, s.rank, s.title = "", "", "", ""
	s.rights = [12]byte{}
	if r.IntN(2) == 0 {
		s.rights[0] = 1
	}
	if r.IntN(3) == 0 {
		s.rights[8] = 0x40
	}
	s.buddyIDs, s.buddyNames = nil, nil
	if r.IntN(3) == 0 {
		s.buddyIDs, s.buddyNames = []uint32{77}, []string{"Old Buddy"}
	}
	w.put(s.addr, s.image())
}

// packet é o pacote do login no InData: o comando, o bloco "RSA" (aberto:
// o stub não mexe nele) e o resto.
func (w *lgWorld) packet(r *rand.Rand, c *connection.Conn) {
	b := make([]byte, connection.InDataSize)
	for i := range b {
		b[i] = byte(r.IntN(256))
	}
	b[0] = 0x0a
	if r.IntN(20) == 0 {
		b[0] = byte(r.IntN(256))
	}
	blk := b[1:129]
	p := blk[17:17]
	typ := []int{0, 1, 2, 2, 3, 0x102}[r.IntN(6)]
	ver := int(w.cfg.TerminalVersion[min(typ, 2)]) + []int{0, 0, 1, -1, 5}[r.IntN(5)]
	p = binary.LittleEndian.AppendUint16(p, uint16(typ))
	p = binary.LittleEndian.AppendUint16(p, uint16(ver))
	p = append(p, byte([]int{0, 0, 1, 7}[r.IntN(4)]))
	p = binary.LittleEndian.AppendUint32(p, []uint32{0, 123456, 123456, r.Uint32()}[r.IntN(4)])
	str := func(s string) {
		n := len(s)
		if r.IntN(25) == 0 {
			n = []int{0x7f, 200, 0xfffe}[r.IntN(3)] // o tamanho que não cabe no bloco (0xffff, o texto longo, é indefinido)
		}
		p = binary.LittleEndian.AppendUint16(p, uint16(n))
		p = append(p, s...)
	}
	name := lgNames[r.IntN(len(lgNames))]
	if r.IntN(15) == 0 {
		name = ""
	}
	str(name)
	str([]string{"secret", "", "a very long password with more than thirty bytes"}[r.IntN(3)])
	copy(blk[17:], p[:min(len(p), 128-17)])
	copy(c.InData[:], b)
}

func (w *lgWorld) lgPrepare(r *rand.Rand) {
	round := w.round
	w.ioWorld.prepare(r, nil)
	w.round = round // a rodada só avança (a fila depende dela)
	// o socket do login: a mensagem vai inteira; o poll diz se o cliente continua
	w.sock.writes, w.sock.reads = nil, nil
	w.sock.poll = [][2]int32{{0, 0}, {0, 0}, {0, 0}, {1, 1}, {-1, 0}}[r.IntN(5)]
	w.connected = r.IntN(12) != 0
	w.connSeq = nil
	if r.IntN(6) == 0 { // a segunda conexão (a de dropSlot) cai
		w.connSeq = []bool{w.connected, false}
	}
	w.sock.pollSeq = nil
	if r.IntN(6) == 0 { // o cliente cai entre as duas verificações
		w.sock.pollSeq = [][2]int32{w.sock.poll, {0, 1}}
	}
	w.loginRet = []int32{[]int32{0, 0, 0, 0, 0, -1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, -2}[r.IntN(23)]}
	nb := r.IntN(3)
	d := communication.LoginData{
		CharacterID: 0x40000100 + r.Uint32N(5), Sex: r.Int32N(3),
		Guild: []string{"", "Knights"}[r.IntN(2)], Rank: []string{"", "Leader"}[r.IntN(2)], Title: []string{"", "the Brave"}[r.IntN(2)],
		PremiumActivated: r.IntN(6) == 0,
	}
	for j := 0; j < nb; j++ {
		d.BuddyIDs = append(d.BuddyIDs, 0x40000200+uint32(j))
		d.BuddyNames = append(d.BuddyNames, fmt.Sprintf("Buddy %d", j))
	}
	for j := range d.Rights {
		if r.IntN(4) == 0 {
			d.Rights[j] = byte(r.IntN(256))
		}
	}
	w.loginData = d
	w.assign = []int{0, 1, 1, 2}[r.IntN(4)]
	if r.IntN(5) == 0 {
		w.shuffleSlot(r, r.IntN(2))
	}
	w.online, w.starting, w.ending = r.IntN(4) == 0, r.IntN(15) == 0, r.IntN(15) == 0
	w.rsaThrow = ""
	if r.IntN(25) == 0 {
		w.rsaThrow = "RSA kaputt"
	}
	w.players = []int32{0, 10, 55, 59, 60, 95, 100}[r.IntN(7)]
	w.newbies = r.Int32N(w.cm.MaxNewbies + 3)
	w.orders = []int32{1000, 1000, 60}[r.IntN(3)]
	w.round += r.Uint32N(5)
	if r.IntN(10) == 0 {
		w.round += r.Uint32N(80)
	}
	buddies := make([]any, nb)
	for j := range buddies {
		buddies[j] = []any{d.BuddyIDs[j], d.BuddyNames[j]}
	}
	assign := []uint32{0, w.slots[0].addr, w.slots[1].addr}[w.assign]
	var rsa []any
	if w.rsaThrow != "" {
		rsa = []any{w.rsaThrow}
	}
	pollSeq, connSeq := []any{}, []any{}
	for _, p := range w.sock.pollSeq {
		pollSeq = append(pollSeq, []int32{p[0], p[1]})
	}
	for _, c := range w.connSeq {
		connSeq = append(connSeq, b01(c))
	}
	if err := w.emu.QMData(map[string]any{
		"SocketWrite": []any{}, "SocketRead": []any{}, "SocketStream": "",
		"Poll": []int32{w.sock.poll[0], w.sock.poll[1]}, "PollSeq": pollSeq, "QMConnectedSeq": connSeq, "GameRunning": b01(w.game), "GameThreadPID": ioGameThread,
		"KillRet": w.kill, "QMConnected": b01(w.connected), "LoginGameRet": w.loginRet,
		"LoginData": map[string]any{"id": d.CharacterID, "sex": d.Sex, "guild": d.Guild, "rank": d.Rank, "title": d.Title,
			"buddies": buddies, "rights": hex.EncodeToString(d.Rights[:]), "premium": b01(d.PremiumActivated)},
		"AssignSlot": []uint32{assign}, "IsPlayerOnline": []int{b01(w.online)},
		"GameStarting": b01(w.starting), "GameEndingSeq": []int{b01(w.ending)}, "RSAThrow": rsa,
		"PlayersOnline": w.players, "NewbiesOnline": w.newbies, "OrderBufferSpace": w.orders,
	}); err != nil {
		w.t.Fatal(err)
	}
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		w.t.Fatal(err)
	}
}

func (w *lgWorld) lgStep(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(20) == 0 {
		w.shuffle(r, r.IntN(ioConns))
	}
	i := r.IntN(ioConns)
	c, a := w.conns[i], cnAddr(i)
	if r.IntN(5) != 0 {
		c.State = connection.StateConnected
		w.writeConn(i)
	}
	w.lgPrepare(r)
	env := lgEnv{ioEnv{w.ioWorld}, w}
	w.masked, w.maskN, w.maskK = false, 0, c.Key
	var o emuclient.Result
	var goRet, emuRet any
	switch k := r.IntN(10); {
	case k == 0: // alguém entra na fila (o nome, a vez dele, a conta e Rookgaard)
		name := lgNames[r.IntN(len(lgNames))]
		next := w.round - 70 + r.Uint32N(90)
		free, newbie := r.IntN(2) == 0, r.IntN(2) == 0
		where += fmt.Sprintf(" InsertWaitinglistEntry(%q, %d)", name, int32(next-w.round))
		o = call(t, w.emu, "_Z22InsertWaitinglistEntryPcmbb", w.setName(name), next, b01(free), b01(newbie))
		w.cm.InsertWaitinglistEntry(name, next, free, newbie, env)
	case k == 1:
		name := lgNames[r.IntN(len(lgNames))]
		if r.IntN(4) == 0 {
			name += " plus a few more characters"
		}
		acct := []uint32{0, 123456, 123456}[r.IntN(3)]
		pw := "secret"
		gm := r.IntN(4) == 0
		w.put(w.msg+0x100, append([]byte(pw), 0))
		where += fmt.Sprintf(" PerformRegistration(%q, %d)", name, acct)
		w.writeConn(i)
		o = call(t, w.emu, "_Z19PerformRegistrationP11TConnectionPcmS1_b", a, w.setName(name), acct, w.msg+0x100, b01(gm))
		s := w.cm.PerformRegistration(c, &name, acct, pw, gm, &w.cfg, env, &w.sock)
		goRet = uint32(0)
		if s != nil {
			goRet = s.(*lgSlot).addr
		}
		emuRet = o.EAX
		if g, e := name, cString(w.get(w.msg, 64)); g != e {
			t.Fatalf("%s: o nome Go %q, original %q", where, g, e)
		}
	default:
		w.packet(r, c)
		w.writeConn(i)
		where += fmt.Sprintf(" HandleLogin(estado %d)", c.State)
		o = call(t, w.emu, "_Z11HandleLoginP11TConnection", a)
		goRet, emuRet = w.cm.HandleLogin(c, &w.cfg, env, &w.sock), o.EAX&0xff != 0
	}
	w.compare(where, o, goRet, emuRet)
	w.lgCompare(where)
}

func cString(b []byte) string { return string(bytes.SplitN(b, []byte{0}, 2)[0]) }

// lgCompare compara o que o login muda além do que a fatia 2 compara: o
// estado e a chave das conexões, a fila e os slots.
func (w *lgWorld) lgCompare(where string) {
	t := w.t
	for i, c := range w.conns {
		a := cnAddr(i)
		if g, e := uint32(c.State), binary.LittleEndian.Uint32(w.get(a+ioState, 4)); g != e {
			t.Fatalf("%s: conexão %d: estado Go %d, original %d", where, i, g, e)
		}
		if g, e := c.Key[:], w.get(a+ioKey, 16); !bytes.Equal(g, e) {
			t.Fatalf("%s: conexão %d: chave Go % x, original % x", where, i, g, e)
		}
		if g, e := uint32(c.Write), binary.LittleEndian.Uint32(w.get(a+ioRead+8, 4)); g != e {
			t.Fatalf("%s: conexão %d: Write Go %d, original %d", where, i, g, e)
		}
	}
	var gq, eq []string
	for x := w.cm.Waitinglist.Head; x != nil; x = x.Next {
		gq = append(gq, fmt.Sprint(x.Name, x.NextTry, x.FreeAccount, x.Newbie, x.Sleeping))
	}
	for p, n := binary.LittleEndian.Uint32(w.get(cmHead, 4)), 0; p != 0; n++ {
		if n > 50 {
			t.Fatalf("%s: a fila do original não termina", where)
		}
		b := w.get(p, 0x2c)
		eq = append(eq, fmt.Sprint(cString(b[4:0x24]), binary.LittleEndian.Uint32(b[0x24:]), b[0x28] != 0, b[0x29] != 0, b[0x2a] != 0))
		p = binary.LittleEndian.Uint32(b)
	}
	if g, e := strings.Join(gq, " | "), strings.Join(eq, " | "); g != e {
		t.Fatalf("%s: fila\nGo:       %s\noriginal: %s", where, g, e)
	}
	for k, s := range w.slots {
		e := w.get(s.addr, lgSlotSize)
		lgCString(e)
		if g := s.image(); !bytes.Equal(g, e) {
			for j := range g {
				if g[j] != e[j] {
					t.Fatalf("%s: slot %d, +%#x: Go % x, original % x", where, k, j, g[j:min(j+16, len(g))], e[j:min(j+16, len(e))])
				}
			}
		}
	}
}

func TestCommunicationLoginAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 2000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12101, 239, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z11DelayThreadii",
			"_Z11GameRunningv", "_Z16GetGameThreadPIDv", "_Z16GetPlayersOnlinev", "_Z16GetNewbiesOnlinev", "_Z19GetOrderBufferSpacev",
			"_ZN27TQueryManagerPoolConnectionC1EP27TQueryManagerConnectionPool",
			"_ZN27TQueryManagerPoolConnectionC2EP27TQueryManagerConnectionPool",
			"_ZN27TQueryManagerPoolConnectionD1Ev", "_ZN27TQueryManagerPoolConnectionD2Ev",
			"_ZN23TQueryManagerConnection9loginGameEmPcS0_S0_bbbRmRiS0_S0_S0_S2_PmPA30_cPhRb",
			"_ZN23TQueryManagerConnection17decrementIsOnlineEm", "_Z20AssignPlayerPoolSlotmb",
			"_Z28IncreasePlayerPoolSlotStickyP11TPlayerData", "_Z28DecreasePlayerPoolSlotStickyP11TPlayerData",
			"_Z21ReleasePlayerPoolSlotP11TPlayerData", "_Z14IsPlayerOnlinePc", "_Z12GameStartingv", "_Z10GameEndingv",
			"_ZNK14TRSAPrivateKey7decryptEPh"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		lst, err := emu.Alloc(8, nil) // o store da fila (ver TestCommunicationAgainstOriginal)
		if err != nil {
			t.Fatal(err)
		}
		if err := emu.Write(cmStore, binary.LittleEndian.AppendUint32(make([]byte, 0, 8), lst)); err != nil {
			t.Fatal(err)
		}
		for k := lo; k < hi; k++ {
			w := newLgWorld(t, emu, r)
			for s := range w.slots {
				w.shuffleSlot(r, s)
			}
			for i := 0; i < ops; i++ {
				w.lgStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
