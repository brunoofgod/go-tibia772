package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os campos de TCreature desta fatia.
const (
	tcSize      = 0x400
	tcName      = 0x214
	tcMurderer  = 0x233
	tcOrgOutfit = 0x254
	tcOutfit    = 0x25c
	tcStart     = 0x264
	tcPos       = 0x270
	tcSex       = 0x27c // Sex, Race, Direction, Radius, Type
	tcDead      = 0x290
	tcLoseInv   = 0x294
	tcLogout    = 0x298 // LoggingOut, LogoutAllowed
	tcEarliest  = 0x29c // Logout, PZ, Yell, Trade, Spell, Multiuse, Walk, LifeEnd
	tcSummoned  = 0x2c0 // Summoned, Fire, Poison, Energy
	tcObject    = 0x2d0
	tcActToDo   = 0x308 // ActToDo, NrToDo, NextWakeup
	tcStop      = 0x314 // Stop, LockToDo, Profession
	tcConn      = 0x318
	tcSkills    = 0x4
	toDoQueue   = 0x081ee764 // {vector<priority_queue_entry>*, int}
)

// tcOwner é o dono dos skills de uma criatura do teste.
type tcOwner struct {
	w *tcWorld
	c *creature.Creature
}

func (o tcOwner) Skills() *skill.Base { return o.c.Skills }
func (o tcOwner) IsPlayer() bool      { return o.c.Type == creature.TypePlayer }
func (o tcOwner) Name() string        { return o.c.Name }
func (o tcOwner) CheckState()         { o.w.rec(map[string]any{"fn": "CheckState", "cr": o.w.addr[o.c]}) }
func (o tcOwner) SendPlayerData()     { o.w.SendPlayerData(o.c) }
func (o tcOwner) SendPlayerSkills()   { o.w.t.Fatalf("SendPlayerSkills inesperado") }
func (o tcOwner) SendMessage(mode int, text string) {
	o.w.t.Fatalf("SendMessage inesperado")
}
func (o tcOwner) AnnounceChanged(kind int) {
	o.w.rec(map[string]any{"fn": "AnnounceChangedCreature", "id": o.c.ID, "kind": kind})
}
func (o tcOwner) CheckCombatValues() { o.w.t.Fatalf("CheckCombatValues inesperado") }
func (o tcOwner) Dead() bool         { return o.c.IsDead }
func (o tcOwner) InProtectionZone() bool {
	return o.w.st.IsProtectionZone(o.c.Position.X, o.c.Position.Y, o.c.Position.Z)
}
func (o tcOwner) Profession() uint8 { // TPlayer::GetActiveProfession
	if o.w.CheckRight(o.c.ID, 0) || o.c.Profession <= 9 { // PREMIUM_ACCOUNT
		return o.c.Profession
	}
	return o.c.Profession - 10
}
func (o tcOwner) InWorld() bool             { return o.w.reg.Get(o.c.ID) != nil }
func (o tcOwner) Damage(kind, amount int32) { o.w.t.Fatalf("Damage inesperado") }
func (o tcOwner) OnAvoidField(kind int32) bool {
	o.w.t.Fatalf("OnAvoidField inesperado")
	return false
}
func (o tcOwner) ResetOutfit()                { o.c.Outfit = o.c.OrgOutfit }
func (o tcOwner) NotifyAllCreatures(kind int) { o.w.t.Fatalf("NotifyAllCreatures inesperado") }

// tcVirtuals são os virtuais da criatura do teste (o TCreature do original).
type tcVirtuals struct {
	w *tcWorld
	c *creature.Creature
}

func (v tcVirtuals) Death() { v.c.Death() }
func (v tcVirtuals) Delete() {
	v.w.rec(map[string]any{"fn": "DeleteCreature", "cr": v.w.addr[v.c]})
	v.w.reg.DelInCrList(v.c)
}
func (v tcVirtuals) CheckState() { v.w.rec(map[string]any{"fn": "CheckState", "cr": v.w.addr[v.c]}) }
func (v tcVirtuals) ClearPlayerkillingMarks() {
	v.w.rec(map[string]any{"fn": "ClearPlayerkillingMarks", "cr": v.w.addr[v.c]})
}

type tcWorld struct {
	*crWorld
	skAddr    map[*skill.Skill]uint32
	conn      map[*creature.Creature]uint32
	rights    map[string]bool
	ms        uint32
	worldType int32
	lag, end  []int32 // os próximos LagDetected e GameEnding
	// os objetos de criatura de jogadores (GetCreature(Object) dá um TPlayer)
	crObjPlayer []string
	playerMem   uint32
	info        objectinfo.Info

	// a fatia 3b (o destrutor): os resultados dos stubs, o corpo e os Log
	poolSeq, createSeq, createRet, deleteSeq, changeSeq, moveSeq, randomSeq []int32
	body                                                                    map[string]world.Object // GetBodyObject: "id:pos"
	logs                                                                    []string
	texts                                                                   []uint32 // os valores que Change pôs

	// a fatia 3c (o dano)
	master                             map[*creature.Creature]uint32 // GetMaster
	justified                          map[string]bool               // IsAttackJustified: "endereço:vítima"
	changeTypeSeq, armorSeq, dangerSeq []int32
	virtualStubs                       bool // GetMaster e DamageStimulus são stubs

	// o combate (crcombat.c)
	rnd      *glibcrand.Source
	prints   []string
	effProf  map[*creature.Creature]uint8
	promoted map[*creature.Creature]bool
	leader   map[*creature.Creature]uint32
	realStop bool // TCombat::StopAttack real (sem o stub)
}

func (w *tcWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

// Env da criatura.
func (w *tcWorld) Round() uint32            { return w.round }
func (w *tcWorld) Milliseconds() uint32     { return w.ms }
func (w *tcWorld) SetMilliseconds(v uint32) { w.ms = v }
func (w *tcWorld) WorldType() int32         { return w.worldType }
func (w *tcWorld) LagDetected() bool {
	w.rec(map[string]any{"fn": "LagDetected"})
	return popInt(&w.lag) != 0
}
func (w *tcWorld) GameEnding() bool {
	w.rec(map[string]any{"fn": "GameEnding"})
	return popInt(&w.end) != 0
}
func (w *tcWorld) CheckRight(id uint32, right int32) bool {
	w.rec(map[string]any{"fn": "CheckRight", "char": id, "right": right})
	return w.rights[fmt.Sprintf("%d:%d", id, right)]
}
func (w *tcWorld) ConnectionLogout(c *creature.Creature, delay int32) {
	w.rec(map[string]any{"fn": "ConnectionLogout", "conn": w.conn[c], "delay": delay, "flag": 1})
}
func (w *tcWorld) StopAttack(c *creature.Creature, delay int32) {
	if w.realStop {
		w.reg.StopAttack(c, delay, w)
		return
	}
	w.rec(map[string]any{"fn": "StopAttack", "combat": w.addr[c] + 0xd0, "delay": delay})
}
func (w *tcWorld) SendPlayerData(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendPlayerData", "conn": w.conn[c]})
}
func (w *tcWorld) Execute(c *creature.Creature) {
	w.rec(map[string]any{"fn": "Execute", "cr": w.addr[c]})
}

func popInt(q *[]int32) int32 {
	if len(*q) == 0 {
		return 0
	}
	v := (*q)[0]
	*q = (*q)[1:]
	return v
}

func newTCWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tcWorld {
	t.Helper()
	return newTCWorldSrv(t, emu, r, tlSrv)
}

func newTCWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *tcWorld {
	t.Helper()
	return newTCWorldSkip(t, emu, r, srv, nil)
}

// newTCWorldSkip é newTCWorldSrv sem os stubs de skip (as funções que o
// teste quer reais).
func newTCWorldSkip(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string, skip map[string]bool) *tcWorld {
	t.Helper()
	w := &tcWorld{crWorld: newCrWorldSrv(t, emu, r, srv), skAddr: map[*skill.Skill]uint32{}, conn: map[*creature.Creature]uint32{},
		rights: map[string]bool{}}
	for _, fn := range []string{"_ZN11TConnection6LogoutEib", "_Z11LagDetectedv", "_Z10GameEndingv",
		"_ZN7TPlayer23ClearPlayerkillingMarksEv", "_ZN9TCreature7ExecuteEv", "_ZN9TCreatureD0Ev", "_ZN7TCombat10StopAttackEi",
		"_ZN7TPlayer10CheckStateEv", "_Z14SendPlayerDataP11TConnection", "_Z23AnnounceChangedCreaturemi", "_Z10CheckRightm5RIGHT"} {
		if skip[fn] {
			continue
		}
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	players := map[world.Object]bool{} // os objetos de criatura de jogadores no chão
	w.info = objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.log,
		IsPlayerObject: func(o world.Object) bool { return players[o] }}
	// os campos das criaturas: chão, pedra, fogo, zona de proteção, sem logout
	for x := int32(32000); x < 32010; x++ {
		for y := int32(32000); y < 32010; y++ {
			if r.IntN(3) == 0 {
				continue
			}
			con := w.st.MapContainer(x, y, 7)
			w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
			if r.IntN(6) != 0 {
				w.putType(con, 110)
			}
			switch r.IntN(8) {
			case 0:
				w.putType(con, 111) // UNMOVE
			case 1:
				w.putType(con, tiStone) // UNPASS
			case 2:
				w.putType(con, tlAvoid)
			case 3: // UNPASS e UNMOVE
				w.putType(con, tiStone)
				w.putType(con, 111)
			case 4: // uma criatura (às vezes de jogador)
				obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), 1+r.Uint32N(500))
				o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
					emuclient.Bytes(le32(item.CreatureContainer)), int(w.st.CreatureID(obj)))
				w.same("SetObject", o)
				if r.IntN(2) == 0 {
					players[obj] = true
					w.crObjPlayer = append(w.crObjPlayer, fmt.Sprint(uint32(obj)))
				}
			}
			acc := call(t, emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(con))))
			f := byte(0)
			if r.IntN(4) == 0 {
				f |= world.FieldProtectionZone
			}
			if r.IntN(4) == 0 {
				f |= 2 // sem logout
			}
			w.write(acc.EAX+0x1d, []byte{f})
			w.st.SetFieldFlags(con, f)
		}
	}
	w.errs = nil
	if err := emu.Stub("_Z11GetCreature6Object"); err != nil {
		t.Fatal(err)
	}
	var err error
	if w.playerMem, err = emu.Alloc(tcSize, nil); err != nil { // um TCreature de jogador (Type 0)
		t.Fatal(err)
	}
	w.setMS(r.Uint32N(100000))
	w.setWorldType(int32(r.IntN(3)))
	return w
}

func (w *tcWorld) putType(con world.Object, tp int32) {
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(w.t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
}

func (w *tcWorld) setMS(v uint32) {
	w.ms = v
	if err := w.emu.WriteGlobalU32("ServerMilliseconds", v); err != nil {
		w.t.Fatal(err)
	}
}

func (w *tcWorld) setWorldType(v int32) {
	w.worldType = v
	if err := w.emu.WriteGlobalU32("WorldType", uint32(v)); err != nil {
		w.t.Fatal(err)
	}
}

// pushQM manda os direitos e os resultados de LagDetected e GameEnding.
func (w *tcWorld) pushQM() {
	var rights []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	objs := map[string]any{}
	for _, o := range w.crObjPlayer {
		objs[o] = w.playerMem
	}
	if err := w.emu.QMData(map[string]any{"CheckRight": rights, "LagDetectedSeq": w.lag, "GameEndingSeq": w.end,
		"GetCreature": objs}); err != nil {
		w.t.Fatal(err)
	}
}

// fields escreve na memória os campos de c que o teste controla.
func (w *tcWorld) fields(c *creature.Creature) {
	a := w.addr[c]
	b := make([]byte, 0x320)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	copy(b[tcName:tcName+30], c.Name)
	copy(b[tcMurderer:tcMurderer+30], c.Murderer)
	for i, o := range []creature.Outfit{c.OrgOutfit, c.Outfit} {
		put(tcOrgOutfit+8*i, uint32(o.ID))
		copy(b[tcOrgOutfit+8*i+4:], o.Colors[:])
	}
	for i, v := range []int32{c.Start.X, c.Start.Y, c.Start.Z, c.Position.X, c.Position.Y, c.Position.Z, c.Sex, c.Race,
		c.Direction, c.Radius, int32(c.Type)} {
		put(tcStart+4*i, uint32(v))
	}
	b[tcDead] = byte(b01(c.IsDead))
	put(tcLoseInv, uint32(c.LoseInventory))
	b[tcLogout], b[tcLogout+1] = byte(b01(c.LoggingOut)), byte(b01(c.LogoutAllowed))
	for i, v := range []uint32{c.EarliestLogoutRound, c.EarliestProtectionZoneRound, c.EarliestYellRound,
		c.EarliestTradeChannelRound, c.EarliestSpellTime, c.EarliestMultiuseTime, c.EarliestWalkTime, c.LifeEndRound} {
		put(tcEarliest+4*i, v)
	}
	for i, v := range []uint32{uint32(c.SummonedCreatures), c.FireDamageOrigin, c.PoisonDamageOrigin, c.EnergyDamageOrigin,
		uint32(c.Object)} {
		put(tcSummoned+4*i, v)
	}
	for i, v := range []uint32{uint32(c.ActToDo), uint32(c.NrToDo), c.NextWakeup} {
		put(tcActToDo+4*i, v)
	}
	b[tcStop], b[tcStop+1], b[tcStop+2] = byte(b01(c.Stop)), byte(b01(c.LockToDo)), c.Profession
	put(tcConn, w.conn[c])
	old, err := w.emu.Read(a, 0x320)
	if err != nil {
		w.t.Fatal(err)
	}
	// só os campos (o resto, como os skills e o combate, fica)
	for _, rg := range [][2]int{{tcName, tcName + 31}, {tcMurderer, tcMurderer + 31}, {tcOrgOutfit, tcStart}, {tcStart, tcDead + 1},
		{tcLoseInv, tcLogout + 2}, {tcEarliest, tcEarliest + 32}, {tcSummoned, tcObject + 4}, {tcActToDo, tcStop + 3}, {tcConn, tcConn + 4}} {
		copy(old[rg[0]:rg[1]], b[rg[0]:rg[1]])
	}
	w.write(a, old)
}

// randomFields sorteia os campos que o construtor não deveria tocar (e os
// que ele zera).
func (w *tcWorld) randomFields(r *rand.Rand, c *creature.Creature) {
	c.Name = []string{"Rat", "Orc Berserker", "Ab\xe4", "", "Gamemaster Xyz"}[r.IntN(5)]
	c.Murderer = []string{"", "a dragon", "Someone"}[r.IntN(3)]
	c.OrgOutfit = creature.Outfit{ID: r.Int32N(300), Colors: [4]byte{byte(r.IntN(133)), 1, 2, 3}}
	c.Outfit = creature.Outfit{ID: 1 + r.Int32N(300), Colors: [4]byte{4, 5, 6, byte(r.IntN(133))}}
	c.Start = world.Point{X: r.Int32N(100), Y: r.Int32N(100), Z: r.Int32N(16)}
	c.Position = world.Point{X: 32000 + r.Int32N(10), Y: 32000 + r.Int32N(10), Z: 7}
	c.Sex, c.Race, c.Direction, c.Radius = r.Int32N(2), r.Int32N(100), r.Int32N(4), r.Int32N(20)
	c.Type = creature.Type(r.IntN(3))
	c.IsDead, c.LoseInventory = r.IntN(5) == 0, r.Int32N(3)
	c.LoggingOut, c.LogoutAllowed = r.IntN(3) == 0, r.IntN(3) == 0
	c.EarliestLogoutRound = []uint32{0, w.round - 1, w.round, w.round + 1, w.round + 60}[r.IntN(5)]
	c.EarliestProtectionZoneRound = []uint32{0, w.round - 1, w.round, w.round + 1, w.round + 60}[r.IntN(5)]
	c.EarliestYellRound, c.EarliestTradeChannelRound, c.EarliestSpellTime = r.Uint32(), r.Uint32(), r.Uint32()
	c.EarliestMultiuseTime, c.EarliestWalkTime, c.LifeEndRound = r.Uint32(), r.Uint32(), r.Uint32()
	c.SummonedCreatures, c.FireDamageOrigin, c.PoisonDamageOrigin, c.EnergyDamageOrigin = r.Int32N(5), r.Uint32(), r.Uint32(), r.Uint32()
	c.Object = world.Object(r.Uint32N(1000))
	c.ActToDo, c.NrToDo, c.NextWakeup = r.Int32N(10), r.Int32N(10), r.Uint32()
	c.Stop, c.LockToDo, c.Profession = r.IntN(2) == 0, r.IntN(2) == 0, uint8(r.IntN(15))
}

// newCreature cria uma criatura pelo construtor dos dois lados, sobre
// campos sorteados.
func (w *tcWorld) newCreature(r *rand.Rand, where string) *creature.Creature {
	t := w.t
	c := &creature.Creature{}
	a, err := w.emu.Alloc(tcSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.addr[c], w.byAddr[a] = a, c
	w.cr = append(w.cr, c)
	if r.IntN(2) == 0 {
		w.conn[c] = 0x9000 + uint32(len(w.cr))*16
		c.Connected = true
	}
	w.randomFields(r, c)
	w.fields(c)
	c.FirstKnowingConnection = &creature.KnownCreature{} // lixo que o construtor zera
	w.write(a+tcKnowing, le32(0x1234))
	o := call(t, w.emu, "_ZN9TCreatureC1Ev", a)
	c.Init(tcOwner{w, c}, w.log)
	w.conn[c] = 0 // o construtor zera a conexão
	w.same(where+" TCreature", o)
	for nr := uint32(0); nr < skill.Count; nr++ {
		w.skAddr[c.Skills.Skills[nr]] = w.u32(a + tcSkills + 4*nr)
	}
	w.compareCreature(where+" TCreature", c)
	// depois do construtor, o estado sorteado de novo (o jogo põe o resto)
	if r.IntN(4) != 0 {
		w.randomFields(r, c)
		if r.IntN(2) == 0 {
			w.conn[c] = 0x9000 + uint32(len(w.cr))*16
			c.Connected = true
		}
		w.fields(c)
		w.setSkills(r, c)
	}
	return c
}

// setSkills sorteia vida, mana, comida e velocidade (Act e Max).
func (w *tcWorld) setSkills(r *rand.Rand, c *creature.Creature) {
	for _, nr := range []int{skill.NrHitpoints, skill.NrMana, skill.NrFed, skill.NrGoStrength} {
		s := c.Skills.Skills[nr]
		if s == nil {
			continue
		}
		s.Max = []int32{0, 1, 100, 1000, -5}[r.IntN(5)]
		s.Act = []int32{0, 1, -3, 50, 99, 100, 1000, 7}[r.IntN(8)]
		w.write(w.skAddr[s]+20, append(le32(s.Act), le32(s.Max)...))
	}
}

// compareCreature confere os campos de c e os skills.
func (w *tcWorld) compareCreature(where string, c *creature.Creature) {
	t := w.t
	t.Helper()
	a := w.addr[c]
	b, err := w.emu.Read(a, tcSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	var g, e []any
	g = append(g, cstr(b[tcName:tcName+31]), cstr(b[tcMurderer:tcMurderer+31]))
	e = append(e, c.Name, c.Murderer)
	for i, o := range []creature.Outfit{c.OrgOutfit, c.Outfit} {
		g = append(g, int32(u(tcOrgOutfit+8*i)), fmt.Sprint(b[tcOrgOutfit+8*i+4:tcOrgOutfit+8*i+8]))
		e = append(e, o.ID, fmt.Sprint(o.Colors[:]))
	}
	for i, v := range []int32{c.Start.X, c.Start.Y, c.Start.Z, c.Position.X, c.Position.Y, c.Position.Z, c.Sex, c.Race,
		c.Direction, c.Radius, int32(c.Type)} {
		g, e = append(g, int32(u(tcStart+4*i))), append(e, v)
	}
	g = append(g, b[tcDead] != 0, int32(u(tcLoseInv)), b[tcLogout] != 0, b[tcLogout+1] != 0)
	e = append(e, c.IsDead, c.LoseInventory, c.LoggingOut, c.LogoutAllowed)
	for i, v := range []uint32{c.EarliestLogoutRound, c.EarliestProtectionZoneRound, c.EarliestYellRound,
		c.EarliestTradeChannelRound, c.EarliestSpellTime, c.EarliestMultiuseTime, c.EarliestWalkTime, c.LifeEndRound} {
		g, e = append(g, u(tcEarliest+4*i)), append(e, v)
	}
	for i, v := range []uint32{uint32(c.SummonedCreatures), c.FireDamageOrigin, c.PoisonDamageOrigin, c.EnergyDamageOrigin,
		uint32(c.Object), uint32(c.ActToDo), uint32(c.NrToDo), c.NextWakeup} {
		off := tcSummoned + 4*i
		if i >= 5 {
			off = tcActToDo + 4*(i-5)
		}
		g, e = append(g, u(off)), append(e, v)
	}
	g = append(g, b[tcStop] != 0, b[tcStop+1] != 0, b[tcStop+2], u(tcConn) != 0, u(tcKnowing) != 0)
	e = append(e, c.Stop, c.LockToDo, c.Profession, c.Connected, c.FirstKnowingConnection != nil)
	if fmt.Sprint(g) != fmt.Sprint(e) {
		t.Fatalf("%s: criatura %#x\nGo       %v\noriginal %v", where, a, e, g)
	}
	base, err := w.emu.Read(a+tcSkills, 202)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < skill.Count; i++ {
		s := c.Skills.Skills[i]
		ptr := uint32(0)
		if s != nil {
			ptr = w.skAddr[s]
		}
		if gp := binary.LittleEndian.Uint32(base[4*i:]); gp != ptr {
			t.Fatalf("%s: Skills[%d] Go %#x, original %#x", where, i, ptr, gp)
		}
		tm := c.Skills.Timers[i]
		tp := uint32(0)
		if tm != nil {
			tp = w.skAddr[tm]
		}
		if gt := binary.LittleEndian.Uint32(base[100+4*i:]); gt != tp {
			t.Fatalf("%s: TimerList[%d] Go %#x, original %#x", where, i, tp, gt)
		}
		if s == nil {
			continue
		}
		sb, err := w.emu.Read(ptr, 72)
		if err != nil {
			t.Fatal(err)
		}
		i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(sb[off:])) }
		if gs, es := [6]int32{i32(20), i32(24), i32(52), i32(60), i32(64), i32(48)}, [6]int32{s.Act, s.Max, s.Cycle, s.Count, s.MaxCount, s.Exp}; gs != es {
			t.Fatalf("%s: skill %d Go %v, original %v (Act Max Cycle Count MaxCount Exp)", where, i, es, gs)
		}
	}
	if gn := binary.LittleEndian.Uint16(base[200:]); gn != c.Skills.NTimer {
		t.Fatalf("%s: FirstFreeTimer Go %d, original %d", where, c.Skills.NTimer, gn)
	}
}

// compareQueue confere ToDoQueue e ServerMilliseconds.
func (w *tcWorld) compareQueue(where string) {
	t := w.t
	t.Helper()
	q := &w.reg.ToDo
	if n := int(int32(w.u32(toDoQueue + 4))); n != q.N {
		t.Fatalf("%s: ToDoQueue Go %d entradas, original %d", where, q.N, n)
	}
	vec := w.u32(toDoQueue)
	for i := 1; i <= q.N; i++ {
		e := call(t, w.emu, "_ZN6vectorI20priority_queue_entryImmEEclEi", vec, int32(i)).EAX
		if g := [2]uint32{w.u32(e), w.u32(e + 4)}; g != [2]uint32{q.Entries[i].Key, q.Entries[i].Data} {
			t.Fatalf("%s: ToDoQueue[%d] Go %v, original %v", where, i, q.Entries[i], g)
		}
	}
	if g := w.u32(0x0812690c); g != w.ms {
		t.Fatalf("%s: ServerMilliseconds Go %d, original %d", where, w.ms, g)
	}
}

// pushQueue põe entradas na fila nos dois lados (o insert é de cract.c).
func (w *tcWorld) pushQueue(r *rand.Rand) {
	t := w.t
	q := &w.reg.ToDo
	vec := w.u32(toDoQueue)
	for k := r.IntN(8); k > 0; k-- {
		q.N++
		var id uint32
		if len(w.cr) > 0 && r.IntN(5) != 0 {
			id = w.cr[r.IntN(len(w.cr))].ID
		} else {
			id = w.someID(r)
		}
		key := w.ms - 50 + r.Uint32N(300)
		if r.IntN(2) == 0 { // chaves repetidas: o desempate do heap
			key = w.ms - 20 + 10*r.Uint32N(5)
		}
		for len(q.Entries) <= q.N {
			q.Entries = append(q.Entries, creature.QueueEntry{})
		}
		q.Entries[q.N] = creature.QueueEntry{Key: key, Data: id}
		e := call(t, w.emu, "_ZN6vectorI20priority_queue_entryImmEEclEi", vec, int32(q.N)).EAX
		w.write(e, append(le32(int32(key)), le32(int32(id))...))
	}
	w.write(toDoQueue+4, le32(int32(q.N)))
}

func (w *tcWorld) pickC(r *rand.Rand) (*creature.Creature, uint32) {
	if len(w.cr) == 0 {
		return nil, 0
	}
	c := w.cr[r.IntN(len(w.cr))]
	return c, w.addr[c]
}

func (w *tcWorld) op(r *rand.Rand, where string) {
	t := w.t
	w.lag, w.end = nil, nil
	for k := 0; k < 4; k++ {
		w.lag = append(w.lag, int32(b01(r.IntN(3) == 0)))
		w.end = append(w.end, int32(b01(r.IntN(8) == 0)))
	}
	w.pushQM()
	switch r.IntN(16) {
	case 0, 1: // uma criatura nova, no hash e às vezes na lista
		c := w.newCreature(r, where)
		w.setID(where+" SetID", c, 0)
		if r.IntN(3) != 0 {
			w.same(where+" SetInCrList", call(t, w.emu, "_ZN9TCreature11SetInCrListEv", w.addr[c]))
			w.reg.SetInCrList(c)
		}
		w.compareCreature(where, c)
	case 2:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		force, now := r.IntN(2) == 0, r.IntN(2) == 0
		where += fmt.Sprintf(" StartLogout(%v,%v)", force, now)
		o := call(t, w.emu, "_ZN9TCreature11StartLogoutEbb", a, b01(force), b01(now))
		c.StartLogout(w, force, now)
		w.same(where, o)
		w.compareCreature(where, c)
	case 3:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		where += " LogoutPossible"
		o := call(t, w.emu, "_ZN9TCreature14LogoutPossibleEv", a)
		if g := c.LogoutPossible(w, w.st); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
		w.same(where, o)
		w.compareCreature(where, c)
	case 4:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		delay, pz := []int32{0, 1, 3, 60, 900}[r.IntN(5)], r.IntN(2) == 0
		if r.IntN(3) == 0 {
			w.rights[fmt.Sprintf("%d:%d", c.ID, creature.RightNoLogoutBlock)] = r.IntN(2) == 0
			w.pushQM()
		}
		where += fmt.Sprintf(" BlockLogout(%d,%v)", delay, pz)
		o := call(t, w.emu, "_ZN9TCreature11BlockLogoutEib", a, int(delay), b01(pz))
		c.BlockLogout(w, tcVirtuals{w, c}, delay, pz)
		w.same(where, o)
		w.compareCreature(where, c)
	case 5:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		where += " GetHealth/GetSpeed"
		o := call(t, w.emu, "_ZN9TCreature9GetHealthEv", a)
		if g := c.Health(crLog{w.crWorld}); int32(o.EAX) != g {
			t.Fatalf("%s: GetHealth Go %d, original %d", where, g, int32(o.EAX))
		}
		w.same(where, o)
		if r.IntN(6) == 0 && c.Skills.Skills[skill.NrGoStrength] != nil { // sem GOSTRENGTH
			c.Skills.Skills[skill.NrGoStrength] = nil
			w.write(a+tcSkills+4*skill.NrGoStrength, le32(0))
		}
		o = call(t, w.emu, "_ZN9TCreature8GetSpeedEv", a)
		if g := c.Speed(crLog{w.crWorld}); int32(o.EAX) != g {
			t.Fatalf("%s: GetSpeed Go %d, original %d", where, g, int32(o.EAX))
		}
		w.same(where, o)
	case 6:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		where += " Death"
		o := call(t, w.emu, "_ZN9TCreature5DeathEv", a)
		c.Death()
		w.same(where, o)
		w.compareCreature(where, c)
	case 7, 8:
		c, a := w.pickC(r)
		if c == nil {
			return
		}
		x, y := 31999+r.Int32N(12), 31999+r.Int32N(12)
		exec, jump := r.IntN(2) == 0, r.IntN(4) == 0
		where += fmt.Sprintf(" MovePossible(%d,%d,%v,%v)", x, y, exec, jump)
		o := call(t, w.emu, "_ZN9TCreature12MovePossibleEiiibb", a, int(x), int(y), 7, b01(exec), b01(jump))
		if g := c.MovePossible(w.st, w.info.JumpPossible, x, y, 7, exec, jump); (o.EAX&0xff != 0) != g {
			t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
		}
		w.same(where, o)
		if r.IntN(4) == 0 && !w.virtualStubs { // com os virtuais trocados por stubs (fatia 3c), não
			o := call(t, w.emu, "_ZN9TCreature10IsPeacefulEv", a)
			o2 := call(t, w.emu, "_ZN9TCreature9GetMasterEv", a)
			if (o.EAX&0xff != 0) != c.IsPeaceful() || o2.EAX != c.Master() {
				t.Fatalf("%s: IsPeaceful/GetMaster Go %v/%d, original %d/%d", where, c.IsPeaceful(), c.Master(), o.EAX&0xff, o2.EAX)
			}
			// os estímulos da base não fazem nada
			w.same(where+" TalkStimulus", call(t, w.emu, "_ZN9TCreature12TalkStimulusEmPc", a, c.ID, emuclient.Str("hi")))
			w.same(where+" DamageStimulus", call(t, w.emu, "_ZN9TCreature14DamageStimulusEmii", a, c.ID, 5, 1))
			w.same(where+" IdleStimulus", call(t, w.emu, "_ZN9TCreature12IdleStimulusEv", a))
			w.same(where+" AttackStimulus", call(t, w.emu, "_ZN9TCreature14AttackStimulusEm", a, c.ID))
			c.TalkStimulus(c.ID, "hi")
			c.DamageStimulus(c.ID, 5, 1)
			c.IdleStimulus()
			c.AttackStimulus(c.ID)
			w.compareCreature(where+" estímulos", c)
		}
	case 9: // os temporizadores de comida, luz e alma
		c, _ := w.pickC(r)
		if c == nil {
			return
		}
		nr := []uint16{skill.NrFed, 15, skill.NrSoulpoints}[r.IntN(3)]
		cycle, count, maxCount := r.Int32N(4), r.Int32N(3), r.Int32N(3)
		where += fmt.Sprintf(" SetTimer(%d,%d,%d,%d)", nr, cycle, count, maxCount)
		o := call(t, w.emu, "_ZN10TSkillBase8SetTimerEtiiii", w.addr[c]+tcSkills, uint32(nr), int(cycle), int(count), int(maxCount), -1)
		c.Skills.SetTimer(nr, cycle, count, maxCount, -1)
		w.same(where, o)
		w.compareCreature(where, c)
	case 10:
		where += " ProcessSkills"
		o := call(t, w.emu, "_Z13ProcessSkillsv")
		w.reg.ProcessSkills()
		w.same(where, o)
		for _, c := range w.cr {
			w.compareCreature(where, c)
		}
	case 11, 12: // a rodada das criaturas
		for _, c := range w.cr {
			if r.IntN(3) == 0 {
				w.setSkills(r, c)
			}
		}
		if r.IntN(10) == 0 { // uma entrada NULL na lista
			w.same(where+" SetInCrList(NULL)", call(t, w.emu, "_ZN9TCreature11SetInCrListEv", 0))
			w.reg.SetInCrList(nil)
		}
		w.round += uint32(r.IntN(3))
		w.setRound(w.round)
		where += " ProcessCreatures"
		o := call(t, w.emu, "_Z16ProcessCreaturesv")
		w.reg.ProcessCreatures(w, w.st, func(c *creature.Creature) creature.Virtuals { return tcVirtuals{w, c} })
		w.same(where, o)
		for _, c := range w.cr {
			w.compareCreature(where, c)
		}
	case 13: // as tarefas que venceram
		w.pushQueue(r)
		delay := r.Int32N(200)
		where += fmt.Sprintf(" MoveCreatures(%d)", delay)
		o := call(t, w.emu, "_Z13MoveCreaturesi", int(delay))
		w.reg.MoveCreatures(w, delay)
		w.same(where, o)
		w.compareQueue(where)
	case 14:
		if r.IntN(2) == 0 {
			w.pushQueue(r)
		}
		where += " deleteMin"
		o := call(t, w.emu, "_ZN14priority_queueImmE9deleteMinEv", uint32(toDoQueue))
		w.reg.ToDo.DeleteMin(crLog{w.crWorld})
		w.same(where, o)
		w.compareQueue(where)
	case 15: // o estado muda
		c, _ := w.pickC(r)
		if c != nil {
			w.randomFields(r, c)
			if r.IntN(2) == 0 {
				w.conn[c] = 0x9000 + uint32(len(w.cr))*16
				c.Connected = true
			} else {
				w.conn[c], c.Connected = 0, false
			}
			w.fields(c)
		}
		if r.IntN(4) == 0 {
			w.setWorldType(int32(r.IntN(3)))
		}
		return
	}
	w.compareAll(where)
}

func TestCreatureAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 281, 282, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTCWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
