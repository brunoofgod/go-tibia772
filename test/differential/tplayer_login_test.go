package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Mais campos do TPlayer e da TPlayerData para a fatia 3f.
const (
	tpRadius     = 0x288
	tpLoseInv    = 0x294
	tpAccount    = 0x31c
	tpDepot      = 0x39c
	tpConstruct  = 0x3a8
	tpTutor      = 0x3cc
	pdAccount    = 3892
	pdSexOff     = 3896
	tfFirstSlot  = 20 // os slots dos logins (os de tlWorld são 0–11)
	tfLoginBase  = 0x40000500
	tfConnBase   = 0xa000
	tfExitHouseX = 32005
)

// Os Env da fatia 3f.
func (w *tpWorld) Races() skill.Races { return w.skillRaceData }
func (w *tpWorld) SendMails(d *player.Data) {
	w.rec(map[string]any{"fn": "SendMails", "char": d.CharacterID})
}

// SetID é o TCreature::SetID (crmain.c, já conferido) com o GetCreature
// do stub: o ID que o teste registrou antes já conta como repetido.
func (w *tpWorld) SetID(p *player.Player, id uint32) {
	if p.ID != 0 {
		w.plog.Error("TCreature::SetID: ID ist schon gesetzt.\n")
	}
	p.ID = id
	if _, ok := w.creatures[fmt.Sprint(id)]; ok {
		w.plog.Error(fmt.Sprintf("TCreature::SetID: Doppelte Character-ID %d gefunden.\n", int32(id)))
	}
}
func (w *tpWorld) ExitPosition(house uint16) (world.Point, bool) {
	w.rec(map[string]any{"fn": "GetExitPosition", "house": house})
	e, ok := w.exits[house]
	return e, ok
}
func (w *tpWorld) SetOnMap(p *player.Player) result.Result {
	w.rec(map[string]any{"fn": "SetOnMap", "cr": w.addr[p]})
	return popResult(&w.onMapSeq)
}
func (w *tpWorld) GraphicalEffect(obj world.Object, effect int32) {
	w.rec(map[string]any{"fn": "GraphicalEffect", "obj": uint32(obj), "effect": effect})
}
func (w *tpWorld) GraphicalEffectAt(pos world.Point, effect int32) {
	w.rec(map[string]any{"fn": "GraphicalEffectAt", "x": pos.X, "y": pos.Y, "z": pos.Z, "effect": effect})
}
func (w *tpWorld) NotifyChangeInventory(p *player.Player) {
	w.rec(map[string]any{"fn": "NotifyChangeInventory", "cr": w.addr[p]})
}
func (w *tpWorld) SendOutfit(p *player.Player) {
	w.rec(map[string]any{"fn": "SendOutfit", "conn": w.conn[p]})
}
func (w *tpWorld) LocalTime(t int64) time.Time { return time.Unix(t, 0).In(time.FixedZone("UTC", 0)) }
func (w *tpWorld) LogoutOrder(p *player.Player) {
	w.rec(map[string]any{"fn": "LogoutOrder", "cr": w.addr[p]})
}
func (w *tpWorld) LeaveParty(id uint32) {
	w.rec(map[string]any{"fn": "LeaveParty", "char": id, "flag": 1})
}
func (w *tpWorld) DestroyCreature(p *player.Player) {
	w.rec(map[string]any{"fn": "DestroyCreature", "cr": w.addr[p]})
}

type tfWorld struct {
	*tlWorld
	logins []*player.Player // quem passou pelo construtor e ainda não pelo destrutor
	nextID uint32
	slots  []int // os slots livres para logins
	beds   []world.Point
	names  []string
	unlock []int // os slots que cada DelayThread solta (a outra thread)
}

func newTFWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tfWorld {
	t.Helper()
	w := &tfWorld{tlWorld: newTLWorld(t, emu, r), nextID: tfLoginBase}
	for _, fn := range []string{"_ZN9TCreature8SetOnMapEv", "_ZN9TCreature21NotifyChangeInventoryEv",
		"_Z10SendOutfitP11TConnection", "_Z11LogoutOrderP7TPlayer", "_Z10LeavePartymb", "_Z15GraphicalEffectiiii",
		"_ZN9TCreatureD2Ev", "_Z15GetExitPositiontRiS_S_", "_Z9SendMailsP11TPlayerData", "_Z15GraphicalEffect6Objecti",
		"_Z10UseObjectsm6ObjectS_", "_Z6Create6Object10ObjectTypem", "_Z16SendSetInventoryP11TConnectioni6Object",
		"_Z11DelayThreadii"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.info.Creature = func(id uint32) *objectinfo.Creature {
		if p := w.byID[id]; p != nil {
			return &objectinfo.Creature{Object: p.Object, Player: true, Name: p.Name, X: p.Position.X,
				Y: p.Position.Y, Z: p.Position.Z, OpenContainers: p.OpenContainers}
		}
		if w.monsters[id] {
			return &objectinfo.Creature{}
		}
		return nil
	}
	w.pool.Delay = func(s, ms int32) {
		w.rec(map[string]any{"fn": "DelayThread", "s": s, "ms": ms})
		if len(w.unlock) > 0 {
			if k := w.unlock[0]; k >= 0 {
				w.pool.Slots[k].Locked = 0
			}
			w.unlock = w.unlock[1:]
		}
	}
	for k := tfFirstSlot; k < tfFirstSlot+30; k++ {
		w.slots = append(w.slots, k)
	}
	w.names = []string{"Hagbard", "Eremo", "Ab\xe4", "Quentin", "Gm Uruk", "Login Long Name Of Twenty9"}
	// camas: com o nome de quem vai entrar, com outro, sem texto
	for k := 0; k < 4; k++ {
		f := w.fields[r.IntN(len(w.fields))]
		con := w.mapCon(f[0], f[1])
		tp := int32(tiBed)
		if k == 3 {
			tp = tiMat // BED sem TEXT
		}
		b := w.st.Append(con, w.cat.Type(tp))
		o := call(t, emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), emuclient.Bytes(le32(int32(con))),
			emuclient.Bytes(le32(tp)))
		if world.Object(o.OutInt(0)) != b {
			t.Fatalf("AppendObject: Go %d, original %d", b, o.OutInt(0))
		}
		w.same("AppendObject", o)
		if tp == tiBed && r.IntN(4) != 0 {
			name := w.names[r.IntN(len(w.names))]
			if r.IntN(4) == 0 {
				name = strings.ToUpper(name)
			}
			n := w.st.AddText(name)
			o := call(t, emu, "_Z16AddDynamicStringPc", emuclient.Str(name))
			if o.EAX != n {
				t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
			}
			w.same("AddDynamicString", o)
			w.st.SetAttribute(b, item.InstanceTextString, n)
			w.same("setAttribute", call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(b))), int32(item.InstanceTextString), n))
		}
		w.beds = append(w.beds, world.Point{X: f[0], Y: f[1], Z: 7})
	}
	w.exits = map[uint16]world.Point{}
	if r.IntN(4) != 0 {
		w.exits[tlHouse] = world.Point{X: tfExitHouseX, Y: 32000 + r.Int32N(16), Z: 7}
	}
	w.pushQMExtra()
	return w
}

// pushQMExtra põe no QMData o que esta fatia acrescenta.
func (w *tfWorld) pushQMExtra() {
	exits := map[string]any{}
	for h, e := range w.exits {
		exits[fmt.Sprint(h)] = []int32{e.X, e.Y, e.Z}
	}
	seq := []int32{}
	for _, v := range w.onMapSeq {
		seq = append(seq, int32(v))
	}
	acts := []any{}
	for _, k := range w.unlock {
		if k < 0 {
			acts = append(acts, []any{})
			continue
		}
		acts = append(acts, []any{[]any{poolBase + uint32(k)*pdSize + pdLocked, 0}})
	}
	w.qmExtra = map[string]any{"ExitPosition": exits, "SetOnMapSeq": seq, "DelayThread": acts}
	w.pushQM()
}

// randomPoint é uma posição gravada: nenhuma, uma cama, um campo do mapa,
// a área premium (por x e por y) ou fora do mapa.
func (w *tfWorld) randomPoint(r *rand.Rand) world.Point {
	switch r.IntN(7) {
	case 0:
		return world.Point{}
	case 1:
		return w.beds[r.IntN(len(w.beds))]
	case 2:
		return world.Point{X: 33200 + r.Int32N(10), Y: 32100, Z: 7}
	case 3:
		return world.Point{X: 32100, Y: 32520 + r.Int32N(10), Z: 7}
	case 4:
		return world.Point{X: 31000, Y: 31000, Z: 7}
	}
	f := w.fields[r.IntN(len(w.fields))]
	return world.Point{X: f[0], Y: f[1], Z: 7}
}

// slotBytes escreve a TPlayerData inteira que o construtor lê.
func (w *tfWorld) slotBytes(d *player.Data) []byte {
	b := encodePlayerData(d)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	put(pdLocked, uint32(d.Locked))
	put(pdSticky, uint32(d.Sticky))
	if d.Dirty {
		b[pdDirty] = 1
	}
	for i, v := range []int32{d.Start.X, d.Start.Y, d.Start.Z, d.Position.X, d.Position.Y, d.Position.Z} {
		put(pdStart+4*i, uint32(v))
	}
	for i, k := range d.SpellList {
		if k {
			b[pdSpells+i] = 1
		}
	}
	for i, v := range []uint32{d.EarliestYellRound, d.EarliestTradeChannelRound, d.EarliestSpellTime, d.EarliestMultiuseTime} {
		put(pdEarliest+4*i, v)
	}
	put(pdTalkFull, d.TalkBufferFullTime)
	put(pdMuteEnd, d.MutingEndRound)
	put(pdMutings, uint32(d.NumberOfMutings))
	put(pdAccount, d.AccountID)
	put(pdSexOff, uint32(d.Sex))
	copy(b[pdRights:], d.Rights[:])
	copy(b[pdGuild:pdGuild+30], d.Guild)
	copy(b[pdRank:pdRank+30], d.Rank)
	copy(b[pdTitle:pdTitle+30], d.Title)
	return b
}

// newSlot sorteia os dados de um personagem num slot livre do pool.
func (w *tfWorld) newSlot(r *rand.Rand, id uint32) int {
	k := w.slots[0]
	w.slots = w.slots[1:]
	now := int32(plEmuNow)
	d := &w.pool.Slots[k]
	*d = player.Data{CharacterID: id, Sticky: r.Int32N(3), Dirty: r.IntN(2) == 0, Race: 1 + r.Int32N(3),
		OriginalOutfit: player.Outfit{ID: 128 + r.Int32N(15), Colors: [4]byte{1, 2, 3, byte(r.IntN(100))}},
		CurrentOutfit:  player.Outfit{ID: r.Int32N(300) + 1, Colors: [4]byte{5, 6, 7, 8}},
		LastLoginTime:  []int32{0, 0, now - 100000, now - 5, 1000000000}[r.IntN(5)],
		LastLogoutTime: []int32{0, now - 10, now - 1000, now - 100000}[r.IntN(4)],
		Start:          w.randomPoint(r), Position: w.randomPoint(r),
		Profession:      []int32{0, 0, 1, 2, 3, 4, 10, 11, 12}[r.IntN(9)],
		PlayerkillerEnd: []int32{0, now - 10, now, now + 100}[r.IntN(4)],
		AccountID:       r.Uint32N(1000000), Sex: r.Int32N(2), Name: w.names[r.IntN(len(w.names))],
		Guild: []string{"", "Red Rose", "The Long Guild Name Of Thirty!"}[r.IntN(3)],
		Rank:  []string{"", "Member"}[r.IntN(2)], Title: []string{"", "the Brave"}[r.IntN(2)],
		EarliestYellRound: r.Uint32N(1000), TalkBufferFullTime: r.Uint32N(100000), MutingEndRound: w.round + r.Uint32N(100),
		NumberOfMutings: r.Int32N(5)}
	for i := range d.Rights {
		d.Rights[i] = byte(r.IntN(256))
	}
	for i := range d.SpellList {
		d.SpellList[i] = r.IntN(5) == 0
	}
	for i := range d.QuestValues {
		if r.IntN(20) == 0 {
			d.QuestValues[i] = r.Int32N(100)
		}
	}
	for i := range d.Skills {
		d.Skills[i] = randomSkillData(r)
	}
	switch r.IntN(3) {
	case 0: // a alma com um temporizador longo (o login o refaz)
		d.Skills[skill.NrSoulpoints] = player.Skill{Actual: 50, Maximum: 100, Cycle: 1 + r.Int32N(20), MaxCount: 15,
			Count: r.Int32N(16), FactorPercent: 1000, Delta: 1}
	case 1: // a alma acima do máximo
		d.Skills[skill.NrSoulpoints] = player.Skill{Actual: 150 + r.Int32N(100), Maximum: 300, FactorPercent: 1000, Delta: 1}
	}
	if r.IntN(3) == 0 { // saiu morto
		d.Skills[skill.NrHitpoints] = player.Skill{Actual: 0, Maximum: 150 + r.Int32N(50), Minimum: 0,
			DeltaAct: []int32{0, -3}[r.IntN(2)], FactorPercent: 1000, Delta: 1, AddLevel: 5}
		d.Skills[skill.NrMana] = player.Skill{Actual: r.Int32N(10), Maximum: 90, FactorPercent: 1000, Delta: 1}
	}
	if r.IntN(4) == 0 { // a comida guardada (o sono a usa)
		d.Skills[skill.NrFed] = player.Skill{Actual: 0, Maximum: 1200, Cycle: 1 + r.Int32N(500), MaxCount: 1, Count: 1,
			FactorPercent: 1000, Delta: 1}
	}
	for n := r.IntN(4); n > 0; n-- { // VIPs: quem está no jogo e quem ainda vai entrar
		bid := w.nextID + r.Uint32N(4)
		if len(w.logins) > 0 && r.IntN(2) == 0 {
			bid = w.logins[r.IntN(len(w.logins))].ID
		}
		d.Buddies = append(d.Buddies, player.Buddy{ID: bid, Name: w.names[r.IntN(len(w.names))]})
	}
	if r.IntN(5) == 0 { // travado por outra thread: o construtor espera
		d.Locked = otherPID
		for n := r.IntN(2); n > 0; n-- {
			w.unlock = append(w.unlock, -1)
		}
		w.unlock = append(w.unlock, k)
	}
	b := w.slotBytes(d)
	nb := make([]byte, 4+4*player.MaxBuddies)
	binary.LittleEndian.PutUint32(nb, uint32(len(d.Buddies)))
	names := make([]byte, 30*player.MaxBuddies)
	for i, x := range d.Buddies {
		binary.LittleEndian.PutUint32(nb[4+4*i:], x.ID)
		copy(names[30*i:30*i+29], x.Name)
	}
	copy(b[pdBuddyN:], nb)
	copy(b[pdBuddyNm:], names)
	w.write(poolBase+uint32(k)*pdSize, b)
	w.raceSkills(d.Race)
	return k
}

// login cria um jogador pelo construtor dos dois lados.
func (w *tfWorld) login(r *rand.Rand, where string) {
	t := w.t
	id := w.nextID
	w.nextID++
	k := -1 // sem slot: o construtor não acha os dados
	if r.IntN(8) != 0 && len(w.slots) > 0 {
		k = w.newSlot(r, id)
	}
	// a memória do jogador, com lixo no que o construtor deixa ou zera
	p := &player.Player{Env: w.tpWorld, Log: w.plog}
	mem := make([]byte, tpSize)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(mem[off:], v) }
	p.Name = []string{"", "Garbage"}[r.IntN(2)]
	copy(mem[tpName:], p.Name)
	p.OrgOutfit = player.Outfit{ID: 1 + r.Int32N(200), Colors: [4]byte{9, 9, 9, 9}}
	p.Outfit = player.Outfit{ID: 1 + r.Int32N(200), Colors: [4]byte{8, 8, 8, 8}}
	put(tpOrgOutfit, uint32(p.OrgOutfit.ID))
	copy(mem[tpOrgOutfit+4:], p.OrgOutfit.Colors[:])
	put(tpOutfit, uint32(p.Outfit.ID))
	copy(mem[tpOutfit+4:], p.Outfit.Colors[:])
	p.Start = world.Point{X: r.Int32N(100), Y: 5, Z: 7}
	put(tpStart, uint32(p.Start.X))
	put(tpStart+4, 5)
	put(tpStart+8, 7)
	p.Sex, p.Race = 1, 77
	put(tpSex, 1)
	put(tpRace, 77)
	p.Type, p.Profession = 1, 3
	put(tpType, 1)
	mem[tpProf] = 3
	p.IPAddress = "old-host"
	copy(mem[tpIP:], p.IPAddress)
	p.Guild, p.Rank, p.Title = "Old Guild", "Old Rank", "Old Title"
	copy(mem[tpGuild:], p.Guild)
	copy(mem[tpRank:], p.Rank)
	copy(mem[tpTitle:], p.Title)
	for i := range p.Rights {
		p.Rights[i] = byte(r.IntN(256))
	}
	copy(mem[tpRights:], p.Rights[:])
	p.AccountID = r.Uint32()
	put(tpAccount, p.AccountID)
	// o que o construtor zera, com lixo dos dois lados
	p.Depot, p.ConstructError, p.TutorActivities = world.Object(1+r.Uint32N(1000)), result.Result(1+r.IntN(50)), 1+r.Int32N(9)
	put(tpDepot, uint32(p.Depot))
	put(tpConstruct, uint32(p.ConstructError))
	put(tpTutor, uint32(p.TutorActivities))
	p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster = 1+r.Uint32N(9), 1+r.Uint32N(9), 1+r.Uint32N(9)
	put(tpRequest, p.Request)
	put(tpRequest+4, p.RequestTimestamp)
	put(tpRequest+8, p.RequestProcessingGamemaster)
	p.TradeObject, p.OldState = world.Object(1+r.Uint32N(1000)), 1+r.Int32N(9)
	put(tpTradeObject, uint32(p.TradeObject))
	put(tpOldState, uint32(p.OldState))
	for i := range player.NumSpells {
		p.SpellList[i] = r.IntN(2) == 0
		mem[tpSpells+i] = byte(b01(p.SpellList[i]))
	}
	q := r.IntN(500)
	p.QuestValues[q] = 1 + r.Int32N(99)
	put(tpQuests+4*q, uint32(p.QuestValues[q]))
	c := r.IntN(16)
	p.OpenContainers[c] = world.Object(1 + r.Uint32N(1000))
	put(tpOpen+4*c, uint32(p.OpenContainers[c]))
	p.Aggressor, p.FormerAggressor = true, true
	mem[tpAggressor], mem[tpFormerAggr] = 1, 1
	p.AttackedPlayers, p.FormerAttackedPlayers = []uint32{7}, []uint32{8}
	put(tpNAttacked, 1)
	put(tpNFormer, 1)
	p.FormerLogoutRound, p.PartyLeavingRound = r.Uint32N(1000), r.Uint32N(1000)
	put(tpFormerOut, p.FormerLogoutRound)
	put(tpLeaving, p.PartyLeavingRound)
	p.PartyLeader = 1 + r.Uint32N(9)
	put(tpLeader, p.PartyLeader)
	p.TalkBufferFullTime, p.MutingEndRound, p.NumberOfMutings = 1+r.Uint32N(9), 1+r.Uint32N(9), 1+r.Int32N(9)
	put(tpTalkFull, p.TalkBufferFullTime)
	put(tpMuteEnd, p.MutingEndRound)
	put(tpMutings, uint32(p.NumberOfMutings))
	for i := range p.Addressees {
		p.Addressees[i] = 1 + r.Uint32N(9)
		put(tpAddr+4*i, p.Addressees[i])
		p.AddresseesTimes[i] = r.Uint32N(5000)
		put(tpAddrTimes+4*i, p.AddresseesTimes[i])
	}
	put(tpData, r.Uint32())
	a, err := w.emu.Alloc(len(mem), mem)
	if err != nil {
		t.Fatal(err)
	}
	w.addr[p] = a
	w.slotOf[p] = k
	conn := uint32(0)
	if r.IntN(8) != 0 {
		conn = tfConnBase + 16*uint32(len(w.addr))
		w.ips[conn] = []string{"host-1", "", "host-15-chars-x"}[r.IntN(3)]
	}
	w.conn[p] = conn
	if r.IntN(6) != 0 { // GetCreature acha o jogador
		w.byID[id] = p
		w.creatures[fmt.Sprint(id)] = a
	}
	for _, rt := range []player.Right{player.RightPremiumAccount, player.RightGamemasterOutfit, player.RightEnterHouses,
		player.RightZeroCapacity} {
		w.rights[fmt.Sprintf("%d:%d", id, rt)] = r.IntN(3) == 0
	}
	w.houseInvited[fmt.Sprintf("%d:%d", tlHouse, id)] = r.IntN(2) == 0
	w.onMapSeq = nil
	if r.IntN(8) == 0 {
		w.onMapSeq = []result.Result{[]result.Result{result.NoRoom, result.NotAccessible}[r.IntN(2)]}
	}
	w.pushQMExtra()
	where += fmt.Sprintf(" TPlayer(%#x, %d)", conn, int32(id))
	o := call(t, w.emu, "_ZN7TPlayerC1EP11TConnectionm", a, conn, id)
	p.Construct(conn != 0, id)
	for nr := uint32(0); nr < skill.Count; nr++ {
		w.skAddr[p.Skills.Skills[nr]] = w.u32(a + tpSkillBase + 4*nr)
	}
	w.sameAll(where, p, o)
	w.compareLogin(where, p)
	w.players = append(w.players, p)
	w.logins = append(w.logins, p)
	w.compareAll(where)
}

// compareLogin confere os campos do construtor e do destrutor e o slot.
func (w *tfWorld) compareLogin(where string, p *player.Player) {
	t := w.t
	t.Helper()
	b, err := w.emu.Read(w.addr[p], tpSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	g := fmt.Sprint(u(tpID), u(tpType), b[tpDead], int32(u(tpRadius)), int32(u(tpLoseInv)), u(tpAccount), u(tpDepot),
		int32(u(tpConstruct)), u(tpTutor), u(tpNAttacked), u(tpNFormer), b[tpAggressor], b[tpFormerAggr], u(tpFormerOut),
		u(tpData) != 0)
	e := fmt.Sprint(p.ID, uint32(p.Type), b01(p.IsDead), p.Radius, p.LoseInventory, p.AccountID, uint32(p.Depot),
		int32(p.ConstructError), p.TutorActivities, len(p.AttackedPlayers), len(p.FormerAttackedPlayers), b01(p.Aggressor),
		b01(p.FormerAggressor), p.FormerLogoutRound, p.Data != nil)
	if g != e {
		t.Fatalf("%s: jogador Go %s, original %s (ID Type IsDead Radius LoseInventory AccountID Depot ConstructError "+
			"TutorActivities ataques Aggressor FormerLogoutRound PlayerData)", where, e, g)
	}
	if k := w.slotOf[p]; k >= 0 {
		w.compareSlot(where, k)
	}
}

// compareSlot confere o slot k do pool.
func (w *tfWorld) compareSlot(where string, k int) {
	t := w.t
	t.Helper()
	addr := poolBase + uint32(k)*pdSize
	g := decodePlayerData(t, w.emu, addr)
	raw, err := w.emu.Read(addr, pdSize)
	if err != nil {
		t.Fatal(err)
	}
	e := w.pool.Slots[k]
	i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(raw[off:])) }
	got := fmt.Sprint(g.CharacterID, i32(pdLocked), i32(pdSticky), raw[pdDirty], g.LastLoginTime, g.LastLogoutTime,
		g.PlayerkillerEnd, g.OriginalOutfit, g.CurrentOutfit, g.Start, g.Position, g.Profession, g.Inventory == nil)
	want := fmt.Sprint(e.CharacterID, e.Locked, e.Sticky, b01(e.Dirty), e.LastLoginTime, e.LastLogoutTime,
		e.PlayerkillerEnd, e.OriginalOutfit, e.CurrentOutfit, e.Start, e.Position, e.Profession, e.Inventory == nil)
	if got != want {
		t.Fatalf("%s: slot %d Go %s, original %s (ID Locked Sticky Dirty login logout PK roupas partida posição vocação "+
			"sem inventário)", where, k, want, got)
	}
	if g.SpellList != e.SpellList || g.QuestValues != e.QuestValues || g.Skills != e.Skills {
		t.Fatalf("%s: slot %d: magias, quests ou skills diferentes\nGo %v\noriginal %v", where, k, e.Skills, g.Skills)
	}
}

// logout chama o destrutor dos dois lados.
func (w *tfWorld) logout(r *rand.Rand, where string) {
	t := w.t
	i := r.IntN(len(w.logins))
	p := w.logins[i]
	a := w.addr[p]
	w.randomState(r, p)
	p.IsDead = r.IntN(2) == 0
	w.write(a+tpDead, []byte{byte(b01(p.IsDead))})
	sk := p.Skills.Skills
	lv, hp := sk[skill.NrLevel], sk[skill.NrHitpoints]
	lv.Act = []int32{1, 3, 5, 6, 20}[r.IntN(5)]
	w.write(w.skAddr[lv]+20, le32(lv.Act))
	if r.IntN(4) == 0 {
		hp.Max = []int32{0, -5}[r.IntN(2)]
		w.write(w.skAddr[hp]+24, le32(hp.Max))
	}
	if r.IntN(3) == 0 {
		p.Profession = []uint8{0, 1, 12}[r.IntN(3)]
		w.write(a+tpProf, []byte{p.Profession})
	}
	p.PartyLeader, p.PartyLeavingRound = 0, 0
	if r.IntN(2) == 0 {
		p.PartyLeader = w.someID(r)
		if r.IntN(3) == 0 {
			p.PartyLeavingRound = w.round - r.Uint32N(10)
		}
	}
	w.write(a+tpLeader, append(le32(int32(p.PartyLeader)), le32(int32(p.PartyLeavingRound))...))
	w.rights[fmt.Sprintf("%d:%d", p.ID, player.RightKeepInventory)] = r.IntN(4) == 0
	if k := w.slotOf[p]; k >= 0 && p.ConstructError == result.NoError {
		d := &w.pool.Slots[k]
		d.PlayerkillerEnd = []int32{0, 0, int32(plEmuNow) + 50, int32(plEmuNow) - 50}[r.IntN(4)]
		w.write(poolBase+uint32(k)*pdSize+pdPKEnd, le32(d.PlayerkillerEnd))
		if r.IntN(2) == 0 { // um inventário gravado (vivo, SaveInventory o refaz; morto, some)
			d.Inventory = []byte{0xff}
			ia, err := w.emu.Alloc(1, d.Inventory)
			if err != nil {
				t.Fatal(err)
			}
			w.write(poolBase+uint32(k)*pdSize+pdInventory, append(le32(int32(ia)), le32(1)...))
		}
		if r.IntN(5) == 0 {
			d.Locked = []int32{0, otherPID}[r.IntN(2)]
			w.write(poolBase+uint32(k)*pdSize+pdLocked, le32(d.Locked))
		}
	}
	w.pushQMExtra()
	where += fmt.Sprintf(" ~TPlayer(%d, morto %v, erro %d)", int32(p.ID), p.IsDead, p.ConstructError)
	o := call(t, w.emu, "_ZN7TPlayerD1Ev", a)
	p.Destroy()
	w.sameAll(where, p, o)
	w.compareLogin(where, p)
	w.logins = slices.Delete(w.logins, i, i+1)
	w.players = slices.DeleteFunc(w.players, func(q *player.Player) bool { return q == p })
	if w.byID[p.ID] == p {
		delete(w.byID, p.ID)
		delete(w.creatures, fmt.Sprint(p.ID))
	}
	w.pushQMExtra()
	w.compareAll(where)
}

func TestTPlayerLoginAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 261, 262, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTFWorld(t, emu, r)
			w.compareAll(fmt.Sprintf("mundo %d início", k))
			for n := 0; n < 60; n++ {
				where := fmt.Sprintf("mundo %d op %d", k, n)
				if len(w.logins) == 0 || (len(w.slots) > 0 && r.IntN(2) == 0) {
					w.login(r, where)
				} else {
					w.logout(r, where)
				}
			}
		}
	})
}
