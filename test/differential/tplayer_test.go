package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O TPlayer na memória do emulador (os campos desta fatia).
const (
	tpSize       = 0xde8
	tpCombat     = 0xd0
	tpID         = 0x208
	tpName       = 0x214
	tpOrgOutfit  = 0x254
	tpOutfit     = 0x25c
	tpStart      = 0x264
	tpSex        = 0x27c
	tpType       = 0x28c
	tpDead       = 0x290
	tpProf       = 0x316
	tpData       = 0x3ac
	tpSpells     = 0x3d0
	tpQuests     = 0x4d0
	tpOpen       = 0xca0
	tpAttacked   = 0xce0 // vector<unsigned long>
	tpNAttacked  = 0xd00
	tpAggressor  = 0xd04
	tpFormer     = 0xd08
	tpNFormer    = 0xd28
	tpFormerAggr = 0xd2c
	tpFormerOut  = 0xd30
	tpLeader     = 0xd34
	tpLeaving    = 0xd38
	tpTalkFull   = 0xd3c
	tpMuteEnd    = 0xd40
	tpMutings    = 0xd44
	tpAddr       = 0xd48
	tpAddrTimes  = 0xd98
)

// tpLog manda os print, com o nível, para as chamadas (o stub de print
// faz o mesmo do lado do original).
type tpLog struct {
	w      *tpWorld
	errors []string
	logs   []string // Log(arquivo, texto): "arquivo: texto"
}

func (l *tpLog) Error(s string) { l.errors = append(l.errors, s) }
func (l *tpLog) Print(level int32, text string) {
	l.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (l *tpLog) Log(file, text string) { l.logs = append(l.logs, file+": "+text) }

type tpWorld struct {
	*mapWorld
	r         *rand.Rand
	plog      *tpLog
	calls     []string
	players   []*player.Player
	addr      map[*player.Player]uint32
	conn      map[*player.Player]uint32 // a conexão (0 = NULL)
	list      []*player.Player          // PlayerList
	idx       *player.Index             // PlayerIndex
	known     map[string]int32          // KnownCreature: "conn:id"
	creatures map[string]any            // o QMData de GetCreatureID
	byID      map[uint32]*player.Player
	monsters  map[uint32]bool
	rights    map[string]bool
	invited   map[string]bool
	ms        uint32
	worldType int32
	objs      []world.Object // caixas, baús, moedas e um que não existe

	// a fatia 3d (inventário e trocas)
	info      *objectinfo.Info
	createRet []world.Object  // o que cada Create devolve
	createSeq []result.Result // o resultado de cada Create, Move e CheckInventoryPlace
	moveSeq   []result.Result
	placeSeq  []result.Result
	useCode   result.Result // o de UseObjects

	// a fatia 3e (ciclo de vida)
	pool         *player.Pool
	ips          map[uint32]string // GetIPAddress de cada conexão
	houseInvited map[string]bool   // IsInvited: "casa:ID"
	attackSeq    []result.Result   // o que ToDoAttack e ToDoStart lançam
	startSeq     []result.Result

	// a fatia 3f (login e logout)
	skillRaceData skillRaces             // os skills das raças (os de tpSkillWorld)
	exits         map[uint16]world.Point // GetExitPosition
	onMapSeq      []result.Result        // o que SetOnMap lança
	qmExtra       map[string]any         // mais QMData (somado por pushQM)
}

func (w *tpWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

func (w *tpWorld) Round() uint32        { return w.round }
func (w *tpWorld) Milliseconds() uint32 { return w.ms }
func (w *tpWorld) Now() int64           { return plEmuNow }
func (w *tpWorld) WorldType() int32     { return w.worldType }
func (w *tpWorld) CheckRight(id uint32, r player.Right) bool {
	w.rec(map[string]any{"fn": "CheckRight", "char": id, "right": int(r)})
	return w.rights[fmt.Sprintf("%d:%d", id, r)]
}
func (w *tpWorld) FindPlayer(id uint32) (*player.Player, bool) {
	if p, ok := w.byID[id]; ok {
		return p, true
	}
	return nil, w.monsters[id]
}
func (w *tpWorld) IsInvitedToParty(guest, host uint32) bool {
	w.rec(map[string]any{"fn": "IsInvitedToParty", "guest": guest, "host": host})
	return w.invited[fmt.Sprintf("%d:%d", guest, host)]
}
func (w *tpWorld) IncrementNewbiesOnline() { w.rec(map[string]any{"fn": "IncrementNewbiesOnline"}) }
func (w *tpWorld) CheckCombatValues(p *player.Player) {
	w.rec(map[string]any{"fn": "CheckCombatValues", "combat": w.addr[p] + tpCombat})
}
func (w *tpWorld) BlockLogout(p *player.Player, delay int32, pz bool) {
	w.rec(map[string]any{"fn": "BlockLogout", "cr": w.addr[p], "delay": delay, "pz": b01(pz)})
}
func (w *tpWorld) StartPosition(newbie bool) world.Point { return w.st.StartPosition(newbie) }
func (w *tpWorld) DecrementNewbiesOnline()               { w.rec(map[string]any{"fn": "DecrementNewbiesOnline"}) }
func (w *tpWorld) SendPlayerState(p *player.Player, st uint8) {
	w.rec(map[string]any{"fn": "SendPlayerState", "conn": w.conn[p], "state": st})
}
func (w *tpWorld) SendPlayerData(p *player.Player) {
	w.rec(map[string]any{"fn": "SendPlayerData", "conn": w.conn[p]})
}
func (w *tpWorld) SendPlayerSkills(p *player.Player) {
	w.rec(map[string]any{"fn": "SendPlayerSkills", "conn": w.conn[p]})
}
func (w *tpWorld) SendMessage(p *player.Player, mode int, text string) {
	w.rec(map[string]any{"fn": "SendMessage", "conn": w.conn[p], "mode": mode, "text": fromLatin1(text)})
}
func (w *tpWorld) AnnounceChanged(id uint32, kind int) {
	w.rec(map[string]any{"fn": "AnnounceChangedCreature", "id": id, "kind": kind})
}
func (w *tpWorld) Damage(p *player.Player, damageType, amount int32) {
	w.t.Fatalf("Damage inesperado")
}
func (w *tpWorld) OnAvoidField(p *player.Player, damageType int32) bool {
	w.t.Fatalf("OnAvoidField inesperado")
	return false
}
func (w *tpWorld) NotifyAllCreatures(p *player.Player, kind int) {
	w.t.Fatalf("NotifyAllCreatures inesperado")
}
func (w *tpWorld) IdentifyPlayer(name string) (int, *player.Player) {
	var online []*player.Online
	for _, q := range w.list {
		if q != nil {
			online = append(online, &player.Online{ID: q.ID, Name: q.Name})
		}
	}
	l := &player.List{Players: online, Mutex: noLock{}, Log: w.plog}
	var out *player.Online
	code := l.Identify(&name, true, true, &out, w)
	if code != 0 {
		return code, nil
	}
	return code, w.byID[out.ID]
}
func (w *tpWorld) Index() *player.Index      { return w.idx }
func (w *tpWorld) Players() []*player.Player { return w.list }
func (w *tpWorld) KnownCreature(p *player.Player, id uint32) int32 {
	w.rec(map[string]any{"fn": "KnownCreature", "conn": w.conn[p], "id": id, "flag": 0})
	return w.known[fmt.Sprintf("%d:%d", w.conn[p], id)]
}
func (w *tpWorld) SendCreatureSkull(p *player.Player, id uint32) {
	w.rec(map[string]any{"fn": "SendCreatureSkull", "conn": w.conn[p], "id": id})
}
func (w *tpWorld) SendBuddyData(p *player.Player, id uint32, name string, online bool) {
	w.rec(map[string]any{"fn": "SendBuddyData", "conn": w.conn[p], "id": id, "name": fromLatin1(name), "online": b01(online)})
}
func (w *tpWorld) SendResult(p *player.Player, result int32) {
	w.rec(map[string]any{"fn": "SendResult", "conn": w.conn[p], "result": result})
}
func (w *tpWorld) SendCloseContainer(p *player.Player, window int32) {
	w.rec(map[string]any{"fn": "SendCloseContainer", "conn": w.conn[p], "window": window})
}
func (w *tpWorld) AddBuddyOrder(p *player.Player, id uint32) {
	w.rec(map[string]any{"fn": "AddBuddyOrder", "cr": w.addr[p], "id": id})
}
func (w *tpWorld) RemoveBuddyOrder(p *player.Player, id uint32) {
	w.rec(map[string]any{"fn": "RemoveBuddyOrder", "cr": w.addr[p], "id": id})
}
func (w *tpWorld) PunishmentOrder(name, ip string, reason, action int32, comment string) {
	w.rec(map[string]any{"fn": "PunishmentOrder", "gm": 0, "name": fromLatin1(name), "ip": ip, "reason": reason,
		"action": action, "comment": comment, "number": 0, "statements": 0, "statement": 0, "ipban": 0})
}
func (w *tpWorld) Store() *world.Store { return w.st }

func (w *tpWorld) u32(addr uint32) uint32 {
	b, err := w.emu.Read(addr, 4)
	if err != nil {
		w.t.Fatal(err)
	}
	return binary.LittleEndian.Uint32(b)
}

func (w *tpWorld) write(addr uint32, b []byte) {
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

// vector põe ids no vector<unsigned long> em addr (com o operator() do
// original) e o tamanho em count.
func (w *tpWorld) vector(addr, count uint32, ids []uint32) {
	for i, id := range ids {
		e := call(w.t, w.emu, "_ZN6vectorImEclEi", addr, int32(i)).EAX
		w.write(e, le32(int32(id)))
	}
	w.write(count, le32(int32(len(ids))))
}

func randIDs(r *rand.Rand, pool []uint32) []uint32 {
	var out []uint32
	for n := r.IntN(4); n > 0; n-- {
		out = append(out, pool[r.IntN(len(pool))])
	}
	return out
}

func newTPWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tpWorld {
	t.Helper()
	return newTPWorldSrv(t, emu, r, mapObjectsSrv)
}

func newTPWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *tpWorld {
	t.Helper()
	w := &tpWorld{mapWorld: newMapWorldFromMapDat(t, emu, housesMapDat, srv), r: r,
		addr: map[*player.Player]uint32{}, conn: map[*player.Player]uint32{}, byID: map[uint32]*player.Player{}, monsters: map[uint32]bool{},
		rights: map[string]bool{}, invited: map[string]bool{}}
	w.plog = &tpLog{w: w}
	o := call(t, emu, "_Z10InitSectoriii", 1000, 1000, 7)
	w.st.InitSector(1000, 1000, 7)
	w.same("InitSector", o)
	for _, fn := range []string{"_Z10CheckRightm5RIGHT", "_Z11GetCreaturem", "_ZN7TCombat17CheckCombatValuesEv",
		"_ZN9TCreature11BlockLogoutEib", "_Z16IsInvitedToPartymm", "_Z22IncrementNewbiesOnlinev", "_Z5printiPcz"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	con := w.st.MapContainer(32010, 32010, 7)
	for _, tp := range []int32{100, 100, 101, 102, 110} {
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), emuclient.Bytes(le32(int32(con))), emuclient.Bytes(le32(tp)), 0)
		obj := w.st.Put(con, w.cat.Type(tp), 0)
		if world.Object(o.OutInt(0)) != obj {
			t.Fatalf("SetObject: Go %d, original %d", obj, o.OutInt(0))
		}
		w.same("SetObject", o)
		w.objs = append(w.objs, obj)
	}
	w.objs = append(w.objs, world.Object(7777777))
	var ids []uint32
	n := 2 + r.IntN(4)
	for len(ids) < n {
		id := 0x40000000 + r.Uint32N(30)
		if w.byID[id] == nil {
			ids = append(ids, id)
			w.byID[id] = &player.Player{} // reservado
		}
	}
	for k := r.IntN(3); k > 0; k-- {
		w.monsters[0x40000100+r.Uint32N(5)] = true
	}
	pool := append(append([]uint32{}, ids...), 0x40000100, 0x40000200, 0)
	creatures := map[string]any{}
	for _, id := range ids {
		p := &player.Player{Env: w, Log: w.plog, Creature: creature.Creature{ID: id, Name: plNames[r.IntN(len(plNames))],
			Profession: []uint8{0, 1, 2, 3, 4, 9, 10, 11, 12, 13, 14}[r.IntN(11)], Sex: int32(r.IntN(2)), IsDead: r.IntN(6) == 0},
			Data: &player.Data{}}
		p.OrgOutfit = player.Outfit{ID: []int32{75, 128, 131, 134, 135, 136, 142, 143, 1, 266}[r.IntN(10)],
			Colors: [4]byte{byte(r.IntN(133)), byte(r.IntN(133)), byte(r.IntN(133)), byte(r.IntN(133))}}
		p.Outfit = player.Outfit{ID: 1 + int32(r.IntN(300)), Colors: [4]byte{1, 2, 3, 4}} // ID 0 é disfarce (outro formato)
		p.Start = world.Point{X: r.Int32N(100), Y: r.Int32N(100), Z: r.Int32N(16)}
		for i := range p.SpellList {
			p.SpellList[i] = r.IntN(4) == 0
		}
		for i := range p.QuestValues {
			if r.IntN(10) == 0 {
				p.QuestValues[i] = r.Int32N(1000) - 10
			}
		}
		for i := range p.OpenContainers {
			if r.IntN(3) == 0 {
				p.OpenContainers[i] = w.objs[r.IntN(3)]
			}
		}
		p.AttackedPlayers, p.FormerAttackedPlayers = randIDs(r, pool), randIDs(r, pool)
		p.Aggressor, p.FormerAggressor = r.IntN(4) == 0, r.IntN(3) == 0
		p.FormerLogoutRound = w.round - 10 + r.Uint32N(20)
		if r.IntN(3) != 0 {
			p.PartyLeader = pool[r.IntN(len(ids))]
			if r.IntN(3) == 0 {
				p.PartyLeavingRound = w.round - 10 + r.Uint32N(20)
			}
		}
		p.TalkBufferFullTime = []uint32{0, 100, 7000, 50000, 60000, 1 << 31}[r.IntN(6)]
		p.MutingEndRound = w.round - 50 + r.Uint32N(100)
		p.NumberOfMutings = r.Int32N(4)
		full := r.IntN(3) == 0 // a lista toda recente: a mensagem nova silencia
		for i := range p.Addressees {
			if full || r.IntN(2) == 0 {
				p.Addressees[i] = 0x40000000 + r.Uint32N(40)
				p.AddresseesTimes[i] = w.round - r.Uint32N(1200)
				if full {
					p.AddresseesTimes[i] = w.round - r.Uint32N(500)
				}
			}
		}
		if r.IntN(5) == 0 {
			p.Data.PlayerkillerEnd = int32(plEmuNow) + r.Int32N(1000)
		}
		p.Data.MurderTimestamps = randomMurders(r)
		w.byID[id] = p
		w.players = append(w.players, p)
		w.alloc(p)
		creatures[fmt.Sprint(id)] = w.addr[p]
	}
	for id := range w.monsters {
		mem := make([]byte, tpSize)
		binary.LittleEndian.PutUint32(mem[tpType:], 1)
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		creatures[fmt.Sprint(id)] = a
	}
	for _, id := range append(ids, 0x40000100) {
		for _, rt := range []player.Right{player.RightPremiumAccount, player.RightGamemasterOutfit} {
			if r.IntN(3) == 0 {
				w.rights[fmt.Sprintf("%d:%d", id, rt)] = true
			}
		}
	}
	for _, g := range ids {
		for _, h := range ids {
			if r.IntN(3) == 0 {
				w.invited[fmt.Sprintf("%d:%d", g, h)] = true
			}
		}
	}
	var rights, invited []string
	for k := range w.rights {
		rights = append(rights, k)
	}
	for k := range w.invited {
		invited = append(invited, k)
	}
	w.creatures = creatures
	if err := emu.QMData(map[string]any{"CheckRight": rights, "GetCreatureID": creatures, "Invited": invited}); err != nil {
		t.Fatal(err)
	}
	w.setMS(r.Uint32N(100000))
	w.setWorldType(int32(r.IntN(3)))
	return w
}

func (w *tpWorld) setMS(v uint32) {
	w.ms = v
	if err := w.emu.WriteGlobalU32("ServerMilliseconds", v); err != nil {
		w.t.Fatal(err)
	}
}

func (w *tpWorld) setWorldType(v int32) {
	w.worldType = v
	if err := w.emu.WriteGlobalU32("WorldType", uint32(v)); err != nil {
		w.t.Fatal(err)
	}
}

// alloc escreve o jogador na memória do emulador.
func (w *tpWorld) alloc(p *player.Player) {
	t := w.t
	mem := make([]byte, tpSize)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(mem[off:], v) }
	put(tpID, p.ID)
	copy(mem[tpName:tpName+29], p.Name)
	put(tpOrgOutfit, uint32(p.OrgOutfit.ID))
	copy(mem[tpOrgOutfit+4:], p.OrgOutfit.Colors[:])
	put(tpOutfit, uint32(p.Outfit.ID))
	copy(mem[tpOutfit+4:], p.Outfit.Colors[:])
	put(tpStart, uint32(p.Start.X))
	put(tpStart+4, uint32(p.Start.Y))
	put(tpStart+8, uint32(p.Start.Z))
	put(tpSex, uint32(p.Sex))
	if p.IsDead {
		mem[tpDead] = 1
	}
	mem[tpProf] = p.Profession
	for i, k := range p.SpellList {
		if k {
			mem[tpSpells+i] = 1
		}
	}
	for i, v := range p.QuestValues {
		put(tpQuests+4*i, uint32(v))
	}
	for i, o := range p.OpenContainers {
		put(tpOpen+4*i, uint32(o))
	}
	if p.Aggressor {
		mem[tpAggressor] = 1
	}
	if p.FormerAggressor {
		mem[tpFormerAggr] = 1
	}
	put(tpFormerOut, p.FormerLogoutRound)
	put(tpLeader, p.PartyLeader)
	put(tpLeaving, p.PartyLeavingRound)
	put(tpTalkFull, p.TalkBufferFullTime)
	put(tpMuteEnd, p.MutingEndRound)
	put(tpMutings, uint32(p.NumberOfMutings))
	for i := range p.Addressees {
		put(tpAddr+4*i, p.Addressees[i])
		put(tpAddrTimes+4*i, p.AddresseesTimes[i])
	}
	pd := make([]byte, pdSizeBytes)
	binary.LittleEndian.PutUint32(pd[pdPKEnd:], uint32(p.Data.PlayerkillerEnd))
	for i, v := range p.Data.MurderTimestamps {
		binary.LittleEndian.PutUint32(pd[pdMurders+4*i:], uint32(v))
	}
	da, err := w.emu.Alloc(len(pd), pd)
	if err != nil {
		t.Fatal(err)
	}
	put(tpData, da)
	a, err := w.emu.Alloc(len(mem), mem)
	if err != nil {
		t.Fatal(err)
	}
	w.addr[p] = a
	call(t, w.emu, "_ZN6vectorImEC1Eiii", a+tpAttacked, 0, 10, 10)
	call(t, w.emu, "_ZN6vectorImEC1Eiii", a+tpFormer, 0, 10, 10)
	w.vector(a+tpAttacked, a+tpNAttacked, p.AttackedPlayers)
	w.vector(a+tpFormer, a+tpNFormer, p.FormerAttackedPlayers)
}

// sameAll compara as chamadas, os erros, os prints e o jogador p.
func (w *tpWorld) sameAll(where string, p *player.Player, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls, logs []string
	var out strings.Builder
	for _, x := range o.Output {
		if file, ok := strings.CutPrefix(x[0], "log:"); ok {
			logs = append(logs, file+": "+x[1])
			continue
		}
		switch x[0] {
		case "call":
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		case "stdout":
			out.WriteString(x[1])
		}
	}
	if g, e := strings.Join(calls, "\n"), strings.Join(w.calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, e, g)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.plog.errors, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.plog.errors, o.Errors())
	}
	if out.String() != "" {
		t.Fatalf("%s: stdout inesperado %q", where, out.String())
	}
	if strings.Join(logs, "") != strings.Join(w.plog.logs, "") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.plog.logs, logs)
	}
	w.calls, w.plog.errors, w.plog.logs = nil, nil, nil
	b, err := w.emu.Read(w.addr[p], tpSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	outfit := func(off int) player.Outfit {
		var c [4]byte
		copy(c[:], b[off+4:off+8])
		return player.Outfit{ID: int32(u(off)), Colors: c}
	}
	check := func(what string, g, e any) {
		t.Helper()
		if fmt.Sprint(g) != fmt.Sprint(e) {
			t.Fatalf("%s: %s Go %v, original %v", where, what, e, g)
		}
	}
	check("Profession", b[tpProf], p.Profession)
	check("OrgOutfit", outfit(tpOrgOutfit), player.Outfit{ID: p.OrgOutfit.ID, Colors: p.OrgOutfit.Colors})
	check("Outfit", outfit(tpOutfit), player.Outfit{ID: p.Outfit.ID, Colors: p.Outfit.Colors})
	check("Start", [3]int32{int32(u(tpStart)), int32(u(tpStart + 4)), int32(u(tpStart + 8))}, [3]int32{p.Start.X, p.Start.Y, p.Start.Z})
	for i, k := range p.SpellList {
		if (b[tpSpells+i] != 0) != k {
			t.Fatalf("%s: SpellList[%d] Go %v, original %d", where, i, k, b[tpSpells+i])
		}
	}
	for i, v := range p.QuestValues {
		if int32(u(tpQuests+4*i)) != v {
			t.Fatalf("%s: QuestValues[%d] Go %d, original %d", where, i, v, int32(u(tpQuests+4*i)))
		}
	}
	for i, c := range p.OpenContainers {
		if world.Object(u(tpOpen+4*i)) != c {
			t.Fatalf("%s: OpenContainer[%d] Go %d, original %d", where, i, c, u(tpOpen+4*i))
		}
	}
	check("party", [2]uint32{u(tpLeader), u(tpLeaving)}, [2]uint32{p.PartyLeader, p.PartyLeavingRound})
	check("fala", [3]uint32{u(tpTalkFull), u(tpMuteEnd), u(tpMutings)}, [3]uint32{p.TalkBufferFullTime, p.MutingEndRound, uint32(p.NumberOfMutings)})
	for i := range p.Addressees {
		if u(tpAddr+4*i) != p.Addressees[i] || u(tpAddrTimes+4*i) != p.AddresseesTimes[i] {
			t.Fatalf("%s: Addressees[%d] Go %d/%d, original %d/%d", where, i, p.Addressees[i], p.AddresseesTimes[i],
				u(tpAddr+4*i), u(tpAddrTimes+4*i))
		}
	}
}

func (w *tpWorld) other(r *rand.Rand) (*player.Player, uint32) {
	if r.IntN(10) == 0 {
		return nil, 0
	}
	p := w.players[r.IntN(len(w.players))]
	return p, w.addr[p]
}

func (w *tpWorld) someID(r *rand.Rand) uint32 {
	switch r.IntN(6) {
	case 0:
		for id := range w.monsters {
			return id
		}
	case 1:
		return 0x40000300 + r.Uint32N(3)
	}
	return w.players[r.IntN(len(w.players))].ID
}

func (w *tpWorld) op(r *rand.Rand, where string) {
	t := w.t
	p := w.players[r.IntN(len(w.players))]
	a := w.addr[p]
	m := func(name string) string { return "_ZN7TPlayer" + name }
	ret := func(what string, g int64, o emuclient.Result, bits int) {
		t.Helper()
		e := int64(o.EAX)
		switch bits {
		case 8:
			e &= 0xff
		case 32:
			e = int64(int32(o.EAX))
		}
		if g != e {
			t.Fatalf("%s %s: Go %d, original %d", where, what, g, e)
		}
		w.sameAll(where+" "+what, p, o)
	}
	b := func(v bool) int64 { return int64(b01(v)) }
	op := r.IntN(27)
	switch { // os limites de rodada: o logout (5 rodadas) e a saída da party
	case (op == 20 || op == 21 || op == 22) && r.IntN(3) == 0:
		w.setRound(p.FormerLogoutRound + 4 + r.Uint32N(3))
	case (op == 16 || op == 22 || op == 23) && p.PartyLeavingRound != 0 && r.IntN(2) == 0:
		w.setRound(p.PartyLeavingRound + 4 + r.Uint32N(3))
	}
	switch op {
	case 0:
		o := call(t, w.emu, m("15ClearProfessionEv"), a)
		p.ClearProfession()
		w.sameAll(where+" ClearProfession", p, o)
	case 1:
		ret("GetRealProfession", int64(p.RealProfession()), call(t, w.emu, m("17GetRealProfessionEv"), a), 8)
	case 2:
		ret("GetEffectiveProfession", int64(p.EffectiveProfession()), call(t, w.emu, m("22GetEffectiveProfessionEv"), a), 8)
	case 3:
		o := call(t, w.emu, m("19GetActiveProfessionEv"), a)
		ret("GetActiveProfession", int64(p.ActiveProfession()), o, 8)
	case 4:
		o := call(t, w.emu, m("18GetActivePromotionEv"), a)
		ret("GetActivePromotion", b(p.ActivePromotion()), o, 8)
	case 5:
		s := int32(r.IntN(262)) - 3
		ret(fmt.Sprintf("SpellKnown(%d)", s), b(p.SpellKnown(s)), call(t, w.emu, m("10SpellKnownEi"), a, int(s)), 8)
	case 6:
		s := int32(r.IntN(262)) - 3
		o := call(t, w.emu, m("10LearnSpellEi"), a, int(s))
		p.LearnSpell(s)
		w.sameAll(fmt.Sprintf("%s LearnSpell(%d)", where, s), p, o)
	case 7:
		n := int32(r.IntN(506)) - 3
		o := call(t, w.emu, m("13GetQuestValueEi"), a, int(n))
		ret(fmt.Sprintf("GetQuestValue(%d)", n), int64(p.QuestValue(n)), o, 32)
	case 8:
		n, v := int32(r.IntN(506))-3, r.Int32N(2000)-1000
		o := call(t, w.emu, m("13SetQuestValueEii"), a, int(n), int(v))
		p.SetQuestValue(n, v)
		w.sameAll(fmt.Sprintf("%s SetQuestValue(%d,%d)", where, n, v), p, o)
	case 9:
		o := call(t, w.emu, m("11CheckOutfitEv"), a)
		p.CheckOutfit()
		w.sameAll(where+" CheckOutfit", p, o)
	case 10:
		id := w.someID(r)
		if r.IntN(2) == 0 {
			o := call(t, w.emu, m("14AttackStimulusEm"), a, id)
			p.AttackStimulus(id)
			w.sameAll(where+" AttackStimulus", p, o)
		} else {
			o := call(t, w.emu, m("14DamageStimulusEmii"), a, id, 10, 1)
			p.DamageStimulus(id, 10, 1)
			w.sameAll(where+" DamageStimulus", p, o)
		}
	case 11:
		win := int32(r.IntN(16))
		con := world.None
		if r.IntN(4) != 0 {
			con = w.objs[r.IntN(len(w.objs))]
		}
		o := call(t, w.emu, m("16SetOpenContainerEi6Object"), a, int(win), emuclient.Bytes(le32(int32(con))))
		p.SetOpenContainer(win, con)
		w.sameAll(fmt.Sprintf("%s SetOpenContainer(%d,%d)", where, win, con), p, o)
	case 12:
		win := int32(r.IntN(16))
		o := call(t, w.emu, m("16GetOpenContainerEi"), emuclient.Out("u32"), a, int(win))
		if world.Object(o.OutInt(0)) != p.OpenContainer(win) {
			t.Fatalf("%s GetOpenContainer(%d): Go %d, original %d", where, win, p.OpenContainer(win), o.OutInt(0))
		}
		w.sameAll(where+" GetOpenContainer", p, o)
	case 13:
		if p.PartyLeavingRound != 0 && r.IntN(2) == 0 { // o limite das 5 rodadas
			w.setRound(p.PartyLeavingRound + 4 + r.Uint32N(3))
		}
		f := r.IntN(2) == 0
		o := call(t, w.emu, m("14GetPartyLeaderEb"), a, int(b(f)))
		ret(fmt.Sprintf("GetPartyLeader(%v)", f), int64(p.PartyLeaderOf(f)), o, 0)
	case 14:
		l := w.someID(r)
		if r.IntN(4) == 0 {
			l = p.ID
		}
		o := call(t, w.emu, m("9JoinPartyEm"), a, l)
		p.JoinParty(l)
		w.sameAll(fmt.Sprintf("%s JoinParty(%d)", where, l), p, o)
	case 15:
		o := call(t, w.emu, m("10LeavePartyEv"), a)
		p.LeaveParty()
		w.sameAll(where+" LeaveParty", p, o)
	case 16:
		q, qa := w.other(r)
		o := call(t, w.emu, m("12GetPartyMarkEPS_"), a, qa)
		ret("GetPartyMark", int64(p.PartyMark(q)), o, 32)
	case 17:
		if r.IntN(2) == 0 { // os limites do buffer
			w.setMS(p.TalkBufferFullTime + []uint32{0, ^uint32(0), -7500 & 0xffffffff, -7501 & 0xffffffff}[r.IntN(4)])
		}
		o := call(t, w.emu, m("10RecordTalkEv"), a)
		p.RecordTalk()
		w.sameAll(where+" RecordTalk", p, o)
	case 18:
		id := 0x40000000 + r.Uint32N(40)
		if r.IntN(2) == 0 { // um destinatário de exatamente 600 (ou 601) rodadas atrás
			i := r.IntN(len(p.Addressees))
			p.AddresseesTimes[i] = w.round - 600 - r.Uint32N(2)
			w.write(a+tpAddrTimes+4*uint32(i), le32(int32(p.AddresseesTimes[i])))
		}
		o := call(t, w.emu, m("13RecordMessageEm"), a, id)
		p.RecordMessage(id)
		w.sameAll(fmt.Sprintf("%s RecordMessage(%d)", where, id), p, o)
	case 19:
		ret("CheckForMuting", int64(p.CheckForMuting()), call(t, w.emu, m("14CheckForMutingEv"), a), 0)
	case 20:
		id, f := w.someID(r), r.IntN(2) == 0
		if l := append(append([]uint32{}, p.AttackedPlayers...), p.FormerAttackedPlayers...); len(l) > 0 && r.IntN(2) == 0 {
			id = l[r.IntN(len(l))] // alguém das listas
		}
		ret(fmt.Sprintf("IsAttacker(%d,%v)", id, f), b(p.IsAttacker(id, f)), call(t, w.emu, m("10IsAttackerEmb"), a, id, int(b(f))), 8)
	case 21:
		f := r.IntN(2) == 0
		ret(fmt.Sprintf("IsAggressor(%v)", f), b(p.IsAggressor(f)), call(t, w.emu, m("11IsAggressorEb"), a, int(b(f))), 8)
	case 22:
		id := w.someID(r)
		o := call(t, w.emu, m("17IsAttackJustifiedEm"), a, id)
		ret(fmt.Sprintf("IsAttackJustified(%d)", id), b(p.IsAttackJustified(id)), o, 8)
	case 23:
		q, qa := w.other(r)
		o := call(t, w.emu, m("20GetPlayerkillingMarkEPS_"), a, qa)
		ret("GetPlayerkillingMark", int64(p.PlayerkillingMark(q)), o, 32)
	case 24:
		if r.IntN(2) == 0 { // mortes novas, perto dos limites
			p.Data.MurderTimestamps = randomMurders(r)
			for i, v := range p.Data.MurderTimestamps {
				w.write(w.u32(a+tpData)+pdMurders+4*uint32(i), le32(v))
			}
		}
		ret("CheckPlayerkilling", int64(p.CheckPlayerkilling()), call(t, w.emu, m("18CheckPlayerkillingEv"), a), 32)
	case 25:
		o := call(t, w.emu, m("16StartCoordinatesEv"), a)
		p.StartCoordinates()
		w.sameAll(where+" StartCoordinates", p, o)
	default: // o tempo anda; às vezes muda o tipo de mundo
		w.setRound(w.round + r.Uint32N(30))
		w.setMS(w.ms + []uint32{0, 100, 2500, 7600, 30000}[r.IntN(5)])
		if r.IntN(6) == 0 {
			w.setWorldType(int32(r.IntN(3)))
		}
	}
}

func TestTPlayerAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 3, worlds, 211, 212, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTPWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}

// randomMurders sorteia as mortes injustificadas perto dos limites de
// CheckPlayerkilling: tantas no último dia, na última semana e no último
// mês, algumas exatamente nas bordas, e o resto antigo ou vazio.
func randomMurders(r *rand.Rand) [player.NumMurders]int32 {
	var ts [player.NumMurders]int32
	now := int32(plEmuNow)
	const day = 86400
	i := 0
	add := func(n int, lo, hi int32) {
		for ; n > 0 && i < len(ts); n-- {
			ts[i] = now - lo - r.Int32N(hi-lo)
			i++
		}
	}
	add(r.IntN(8), 0, day)
	add(r.IntN(8), day, 7*day)
	add(r.IntN(13), 7*day, 30*day)
	for k := r.IntN(3); k > 0 && i < len(ts); k-- { // as bordas
		ts[i] = now - []int32{day, 7 * day, 30 * day, day - 1, 30*day + 1}[r.IntN(5)]
		i++
	}
	add(r.IntN(4), 30*day, 60*day)
	return ts
}
