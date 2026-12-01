package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O TCombat na memória (relativo à criatura).
const (
	cbBase   = 0xd0
	cbList   = 0x44
	cbLearn  = 0x134
	cbTypes0 = 240
)

// Os tipos do combate: armas (uma por nível, uma por vocação), escudo que
// se gasta, arco, flechas (venenosas e explosivas) e virotes, lança,
// estrela de arremesso, varinha, armaduras (sem CLOTHES, na posição
// errada, com valor que estoura 16 bits), o chão macio (UNLAY) e a
// coluna (UNTHROW), e os chãos com WAYPOINTS (estrada, pântano, estrada
// bloqueada, estrada em chamas).
var cbSrv = tlSrv + `TypeID = 240
Name = "a sword"
Flags = {Weapon, Take}
Attributes = {WeaponType=1, WeaponAttackValue=20, WeaponDefendValue=10}
TypeID = 241
Name = "a club"
Flags = {Weapon, RestrictProfession, Take}
Attributes = {WeaponType=2, WeaponAttackValue=-30, WeaponDefendValue=12, Professions=6}
TypeID = 242
Name = "a shield"
Flags = {Shield, WearOut, Take}
Attributes = {ShieldDefendValue=15, TotalUses=3, WearOutTarget=110}
TypeID = 243
Name = "a bow"
Flags = {Bow, Take}
Attributes = {BowAmmoType=1, BowRange=6}
TypeID = 244
Name = "an arrow"
Flags = {Ammo, Cumulative, Take}
Attributes = {AmmoType=1, AmmoAttackValue=30, AmmoMissile=2, AmmoSpecialEffect=1, AmmoEffectStrength=7}
TypeID = 245
Name = "a bolt"
Flags = {Ammo, Cumulative, Take}
Attributes = {AmmoType=2, AmmoAttackValue=40}
TypeID = 246
Name = "a spear"
Flags = {Throw, Take}
Attributes = {ThrowAttackValue=25, ThrowDefendValue=5, ThrowRange=5, ThrowMissile=5, ThrowFragility=40}
TypeID = 247
Name = "a wand"
Flags = {Wand, Take}
Attributes = {WandRange=4, WandManaConsumption=5, WandAttackStrength=20, WandAttackVariation=6, WandDamageType=2, WandMissile=3}
TypeID = 248
Name = "an armor"
Flags = {Clothes, Armor, Take}
Attributes = {BodyPosition=4, ArmorValue=8}
TypeID = 249
Name = "a cap"
Flags = {Armor, Take}
Attributes = {BodyPosition=1, ArmorValue=3}
TypeID = 250
Name = "heavy legs"
Flags = {Clothes, Armor, Take}
Attributes = {BodyPosition=7, ArmorValue=65000}
TypeID = 251
Name = "an axe"
Flags = {Weapon, RestrictLevel, Take}
Attributes = {WeaponType=3, WeaponAttackValue=35, WeaponDefendValue=20, MinimumLevel=20}
TypeID = 253
Name = "a ring"
Flags = {Clothes, Armor, Take}
Attributes = {BodyPosition=10, ArmorValue=2}
TypeID = 254
Name = "an amulet"
Flags = {Clothes, Take}
Attributes = {BodyPosition=2}
TypeID = 252
Name = "a shield of two hands"
Flags = {Shield, Weapon, Take}
Attributes = {ShieldDefendValue=30, WeaponType=4, WeaponAttackValue=5}
TypeID = 255
Name = "soft grass"
Flags = {Bank, Unlay}
TypeID = 256
Name = "a burst arrow"
Flags = {Ammo, Cumulative, Take}
Attributes = {AmmoType=1, AmmoAttackValue=10, AmmoMissile=7, AmmoSpecialEffect=2, AmmoEffectStrength=20}
TypeID = 257
Name = "a throwing star"
Flags = {Throw, Take}
Attributes = {ThrowAttackValue=15, ThrowRange=4, ThrowMissile=8, ThrowSpecialEffect=2, ThrowEffectStrength=12, ThrowFragility=100}
TypeID = 258
Name = "a pillar"
Flags = {Unthrow, Unpass}
TypeID = 259
Name = "a road"
Flags = {Bank}
Attributes = {Waypoints=100}
TypeID = 260
Name = "a swamp"
Flags = {Bank}
Attributes = {Waypoints=250}
TypeID = 261
Name = "a blocked road"
Flags = {Bank, Unpass}
Attributes = {Waypoints=100}
TypeID = 262
Name = "a burning road"
Flags = {Bank, Avoid}
Attributes = {Waypoints=100}
TypeID = 263
Name = "a crate"
Flags = {Height, Take}
Attributes = {Elevation=24}
TypeID = 264
Name = "a rune"
Flags = {DistUse, Take}
TypeID = 265
Name = "a bag"
Flags = {Container, Take}
Attributes = {Capacity=8}
TypeID = 266
Name = "a hooked wall"
Flags = {HookSouth, Unpass}
TypeID = 267
Name = "a hooked wall"
Flags = {HookEast, Unpass}
TypeID = 268
Name = "a picture"
Flags = {Hang, Take}
TypeID = 269
Name = "a coin"
Flags = {Cumulative, Take}
TypeID = 270
Name = "a ring of speed"
Flags = {Clothes, SkillBoost, Take}
Attributes = {BodyPosition=9, SkillNumber=4, SkillModification=10}
TypeID = 271
Name = "an amulet of illusion"
Flags = {Clothes, SkillBoost, Take}
Attributes = {BodyPosition=2, SkillNumber=16, SkillModification=1}
TypeID = 272
Name = "a cursed ring"
Flags = {Clothes, SkillBoost, Take}
Attributes = {BodyPosition=9, SkillNumber=6, SkillModification=65531}
TypeID = 273
Name = "a loose boost"
Flags = {SkillBoost, Take}
TypeID = 274
Name = "a broken boost"
Flags = {Clothes, SkillBoost, Take}
Attributes = {BodyPosition=1, SkillNumber=30, SkillModification=3}
TypeID = 275
Name = "a fire field"
Flags = {MagicField, Avoid}
Attributes = {Meaning=41}
TypeID = 276
Name = "a harmless fire field"
Flags = {MagicField}
Attributes = {Meaning=42}
TypeID = 277
Name = "a poison field"
Flags = {MagicField, Avoid}
Attributes = {Meaning=43}
TypeID = 278
Name = "a harmless poison field"
Flags = {MagicField}
Attributes = {Meaning=44}
TypeID = 279
Name = "an energy field"
Flags = {MagicField, Avoid}
Attributes = {Meaning=45}
TypeID = 280
Name = "a harmless energy field"
Flags = {MagicField}
Attributes = {Meaning=46}
TypeID = 281
Name = "a magic wall"
Flags = {MagicField, Unpass, Unthrow}
Attributes = {Meaning=47}
TypeID = 282
Name = "a rush wood"
Flags = {MagicField, Unpass}
Attributes = {Meaning=48}
TypeID = 283
Name = "a dead troll"
Flags = {Corpse, Container}
Attributes = {Capacity=5, CorpseType=1}
TypeID = 284
Name = "a slain troll"
Flags = {Corpse}
TypeID = 285
Name = "a boulder"
Flags = {Unmove}
TypeID = 286
Name = "a rope spot"
Flags = {RopeSpot}
TypeID = 287
Name = "a vial"
Flags = {LiquidContainer, Take}
TypeID = 288
Name = "a key"
Flags = {Key, Take}
TypeID = 289
Name = "a locked door"
Flags = {KeyDoor, Unpass}
TypeID = 290
Name = "a charged rune"
Flags = {Rune, Take}
TypeID = 291
Name = "a hidden trap"
Flags = {Disguise, Take}
Attributes = {DisguiseTarget=263}
TypeID = 292
Name = "a name door"
Flags = {NameDoor, Unpass}
TypeID = 293
Name = "a blank rune"
Flags = {Take}
Attributes = {Meaning=40}
TypeID = 294
Name = "a rune 294"
Flags = {Rune, Take}
TypeID = 295
Name = "a rune 295"
Flags = {Rune, Take}
TypeID = 296
Name = "a rune 296"
Flags = {Rune, Take}
TypeID = 297
Name = "a rune 297"
Flags = {Rune, Take}
TypeID = 298
Name = "a rune 298"
Flags = {Rune, Take}
TypeID = 299
Name = "a rune 299"
Flags = {Rune, Take}
TypeID = 300
Name = "a rune 300"
Flags = {Rune, Take}
TypeID = 301
Name = "a rune 301"
Flags = {Rune, Take}
`

// Os Env do combate.
func (w *tcWorld) Rand() kernel.RandomSource { return w.rnd }
func (w *tcWorld) Print(level int32, text string) {
	w.prints = append(w.prints, text)
}
func (w *tcWorld) SendClearTarget(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendClearTarget", "conn": w.conn[c]})
}
func (w *tcWorld) EffectiveProfession(p *creature.Creature) uint8 { return w.effProf[p] }
func (w *tcWorld) ActivePromotion(p *creature.Creature) bool      { return w.promoted[p] }
func (w *tcWorld) PartyLeader(p *creature.Creature, former bool) uint32 {
	w.rec(map[string]any{"fn": "GetPartyLeader", "cr": w.addr[p], "former": b01(former)})
	return w.leader[p]
}

type cbWorld struct {
	*tcWorld
	objs []world.Object // as peças no chão
}

func newCBWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cbWorld {
	t.Helper()
	return newCBWorldSkip(t, emu, r, nil)
}

// newCBWorldSkip é newCBWorld sem os stubs de skip do mundo das criaturas.
func newCBWorldSkip(t *testing.T, emu *emuclient.Client, r *rand.Rand, skip map[string]bool) *cbWorld {
	t.Helper()
	sk := map[string]bool{"_ZN7TCombat10StopAttackEi": true}
	for k, v := range skip {
		sk[k] = v
	}
	tc := newTCWorldSkip(t, emu, r, cbSrv, sk)
	w := &cbWorld{tcWorld: tc}
	w.realStop = true
	seed := r.Uint32()
	if err := emu.Seed(seed); err != nil {
		t.Fatal(err)
	}
	w.rnd = glibcrand.New(seed)
	for _, fn := range []string{"_Z13GetBodyObjectmi", "_Z15SendClearTargetP11TConnection", "_ZN7TPlayer22GetEffectiveProfessionEv",
		"_ZN7TPlayer18GetActivePromotionEv", "_ZN7TPlayer14GetPartyLeaderEb", "_Z13TextualEffect6ObjectiPcz",
		"_Z6Change6Object17INSTANCEATTRIBUTEm", "_Z6Change6Object10ObjectTypem"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.body, w.effProf, w.promoted, w.leader = map[string]world.Object{}, map[*creature.Creature]uint8{},
		map[*creature.Creature]bool{}, map[*creature.Creature]uint32{}
	// as peças no chão (e os usos dos escudos)
	for k := 0; k < 30; k++ {
		x, y := 32000+r.Int32N(10), 32000+r.Int32N(10)
		con := w.st.MapContainer(x, y, 7)
		w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
		tp := int32(cbTypes0 + r.IntN(15))
		w.putType(con, tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		if tp == 242 {
			uses := uint32(r.IntN(4))
			w.st.SetAttribute(obj, item.InstanceRemainingUses, uses)
			w.same("setAttribute", call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(obj))), int32(item.InstanceRemainingUses), uses))
		}
		w.objs = append(w.objs, obj)
	}
	// as raças: ataque, defesa e armadura
	for race := int32(0); race <= 12; race++ {
		d := &w.races.Data[race]
		d.Attack, d.Defend, d.Armor = r.Int32N(60), r.Int32N(40), []int32{0, 1, 2, 7, 70000}[r.IntN(5)]
		w.write(raceData+uint32(race)*rdSize+64, append(append(le32(d.Attack), le32(d.Defend)...), le32(d.Armor)...))
	}
	w.errs = nil
	return w
}

// pushQMCombat manda os dados dos stubs.
func (w *cbWorld) pushQMCombat() {
	var rights, promo []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	body := map[string]any{}
	for k, v := range w.body {
		body[k] = uint32(v)
	}
	eff, lead := map[string]any{}, map[string]any{}
	for c, v := range w.effProf {
		eff[fmt.Sprint(w.addr[c])] = v
	}
	for c, v := range w.leader {
		lead[fmt.Sprint(w.addr[c])] = v
	}
	for c, v := range w.promoted {
		if v {
			promo = append(promo, fmt.Sprint(w.addr[c]))
		}
	}
	seq := func(q []int32) []int32 { return append([]int32{}, q...) }
	if err := w.emu.QMData(map[string]any{"CheckRight": rights, "BodyObject": body, "EffProfession": eff,
		"PartyLeader": lead, "Promotion": promo, "ChangeSeq": seq(w.changeSeq), "ChangeTypeSeq": seq(w.changeTypeSeq)}); err != nil {
		w.t.Fatal(err)
	}
}

// writeCombat escreve o TCombat de c (menos o Master).
func (w *cbWorld) writeCombat(c *creature.Creature) {
	b := make([]byte, 0x138-4)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off-4:], v) }
	put(4, c.EarliestAttackTime)
	put(8, c.EarliestDefendTime)
	put(12, c.LastDefendTime)
	put(16, c.LatestAttackTime)
	b[20-4], b[21-4], b[22-4] = c.AttackMode, c.ChaseMode, c.SecureMode
	put(24, c.AttackDest)
	b[28-4] = byte(b01(c.Following))
	for i, o := range []world.Object{c.Shield, c.Close, c.Missile, c.Throw, c.Wand, c.Ammo} {
		put(32+4*i, uint32(o))
	}
	b[56-4] = byte(b01(c.Fist))
	put(60, c.CombatDamage)
	put(64, uint32(c.ActCombatEntry))
	for i, e := range c.CombatList {
		put(cbList+12*i, e.ID)
		put(cbList+12*i+4, e.Damage)
		put(cbList+12*i+8, uint32(e.TimeStamp))
	}
	put(cbLearn, uint32(c.LearningPoints))
	w.write(w.addr[c]+cbBase+4, b)
}

// compareCombat confere o TCombat de c.
func (w *cbWorld) compareCombat(where string, c *creature.Creature) {
	t := w.t
	t.Helper()
	b, err := w.emu.Read(w.addr[c]+cbBase, 0x138)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	g := fmt.Sprint(u(0) == w.addr[c], u(4), u(8), u(12), u(16), b[20], b[21], b[22], u(24), b[28] != 0, u(32), u(36), u(40), u(44), u(48),
		u(52), b[56] != 0, u(60), int32(u(64)), int32(u(cbLearn)))
	e := fmt.Sprint(true, c.EarliestAttackTime, c.EarliestDefendTime, c.LastDefendTime, c.LatestAttackTime, c.AttackMode, c.ChaseMode,
		c.SecureMode, c.AttackDest, c.Following, uint32(c.Shield), uint32(c.Close), uint32(c.Missile), uint32(c.Throw), uint32(c.Wand),
		uint32(c.Ammo), c.Fist, c.CombatDamage, c.ActCombatEntry, c.LearningPoints)
	if g != e {
		t.Fatalf("%s: TCombat Go %s, original %s (Master EAT EDT LDT LAT modos alvo seguindo escudo perto arco arremesso varinha munição punhos dano entrada aprendizado)",
			where, e, g)
	}
	for i, ce := range c.CombatList {
		if gi := [3]uint32{u(cbList + 12*i), u(cbList + 12*i + 4), u(cbList + 12*i + 8)}; gi != [3]uint32{ce.ID, ce.Damage, uint32(ce.TimeStamp)} {
			t.Fatalf("%s: CombatList[%d] Go %v, original %v", where, i, ce, gi)
		}
	}
}

// randomCombat sorteia o combate, o corpo e o nível de c.
func (w *cbWorld) randomCombat(r *rand.Rand, c *creature.Creature) {
	ms := w.ms
	pick := func() world.Object {
		if r.IntN(3) == 0 {
			return world.None
		}
		return w.objs[r.IntN(len(w.objs))]
	}
	c.EarliestAttackTime, c.EarliestDefendTime = ms-1000+r.Uint32N(4000), ms-1000+r.Uint32N(4000)
	c.LastDefendTime, c.LatestAttackTime = ms-r.Uint32N(5000), w.round+r.Uint32N(10)
	c.AttackMode, c.ChaseMode, c.SecureMode = uint8(r.IntN(5)), uint8(r.IntN(3)), uint8(r.IntN(3))
	c.AttackDest = []uint32{0, 0, 0x40000001}[r.IntN(3)]
	c.Following = r.IntN(2) == 0
	c.Shield, c.Close, c.Missile, c.Throw, c.Wand, c.Ammo = pick(), pick(), pick(), pick(), pick(), pick()
	c.Fist = r.IntN(2) == 0
	c.CombatDamage, c.ActCombatEntry = 0, r.Int32N(20)
	for i := range c.CombatList {
		e := &c.CombatList[i]
		*e = creature.CombatEntry{}
		if r.IntN(3) == 0 && len(w.cr) > 0 {
			e.ID = []uint32{w.cr[r.IntN(len(w.cr))].ID, 0x40000999, 0}[r.IntN(3)]
			e.Damage = []uint32{0, 1, 50, 1000}[r.IntN(4)]
			e.TimeStamp = int32(w.round) - []int32{0, 59, 60, 61, 500}[r.IntN(5)]
			c.CombatDamage += e.Damage
		}
	}
	if r.IntN(6) == 0 {
		c.CombatDamage = []uint32{0, 7}[r.IntN(2)]
	}
	c.LearningPoints = []int32{0, 0, 1, 30}[r.IntN(4)]
	w.writeCombat(c)
	for p := int32(1); p <= 10; p++ {
		k := fmt.Sprintf("%d:%d", c.ID, p)
		delete(w.body, k)
		if r.IntN(2) == 0 {
			w.body[k] = w.objs[r.IntN(len(w.objs))]
		}
	}
	if r.IntN(3) == 0 { // o objeto da criatura não existe
		c.Object = world.Object(9999999)
	} else {
		c.Object = w.objs[r.IntN(len(w.objs))]
	}
	w.write(w.addr[c]+tcObject, le32(int32(c.Object)))
	lv := c.Skills.Skills[skill.NrLevel]
	lv.Act = []int32{1, 10, 19, 20, 50, 100}[r.IntN(6)]
	w.write(w.skAddr[lv]+20, le32(lv.Act))
	w.effProf[c] = uint8(r.IntN(5))
	w.promoted[c] = r.IntN(2) == 0
	w.leader[c] = []uint32{0, 0, 7, 8}[r.IntN(4)]
	w.changeSeq, w.changeTypeSeq = someR4(r), someR4(r)
}

func someR4(r *rand.Rand) []int32 {
	out := []int32{}
	for k := 0; k < 4; k++ {
		v := int32(0)
		if r.IntN(6) == 0 {
			v = 7
		}
		out = append(out, v)
	}
	return out
}

// sameCB compara as chamadas, os erros e os print, e o combate de c.
func (w *cbWorld) sameCB(where string, o emuclient.Result, c *creature.Creature) {
	w.t.Helper()
	var out strings.Builder
	for _, x := range o.Output {
		if x[0] == "stdout" {
			out.WriteString(x[1])
		}
	}
	if strings.Join(w.prints, "") != out.String() {
		w.t.Fatalf("%s: print Go %q, original %q", where, w.prints, out.String())
	}
	w.prints = nil
	w.same(where, o)
	w.compareCombat(where, c)
	w.compareCreature(where, c)
}

func (w *cbWorld) opCombat(r *rand.Rand, where string) {
	t := w.t
	if len(w.cr) == 0 {
		return
	}
	c := w.cr[r.IntN(len(w.cr))]
	switch r.IntN(10) {
	case 0: // uma criatura nova: o construtor de TCombat
		c = w.newCreature(r, where)
		w.compareCombat(where+" TCombat", c)
	case 1: // o construtor de TCombat sobre lixo (e o Master posto de novo, como em TCreature)
		w.randomCombat(r, c)
		o := call(t, w.emu, "_ZN7TCombatC1Ev", w.addr[c]+cbBase)
		w.write(w.addr[c]+cbBase, le32(int32(w.addr[c])))
		c.InitCombat()
		w.same(where+" TCombat", o)
		w.compareCombat(where+" TCombat", c)
	}
	a := w.addr[c] + cbBase
	w.randomCombat(r, c)
	w.setMS(w.ms + r.Uint32N(3000))
	w.pushQMCombat()
	switch r.IntN(16) {
	case 0:
		m := uint8(r.IntN(5))
		where += fmt.Sprintf(" SetAttackMode(%d)", m)
		o := call(t, w.emu, "_ZN7TCombat13SetAttackModeEh", a, int(m))
		w.reg.SetAttackMode(c, m, w)
		w.sameCB(where, o, c)
	case 1:
		m := uint8(r.IntN(3))
		where += fmt.Sprintf(" SetChaseMode(%d)", m)
		o := call(t, w.emu, "_ZN7TCombat12SetChaseModeEh", a, int(m))
		w.reg.SetChaseMode(c, m)
		w.sameCB(where, o, c)
	case 2:
		m := uint8(r.IntN(3))
		where += fmt.Sprintf(" SetSecureMode(%d)", m)
		o := call(t, w.emu, "_ZN7TCombat13SetSecureModeEh", a, int(m))
		w.reg.SetSecureMode(c, m)
		w.sameCB(where, o, c)
	case 3:
		d := []int32{0, 0, 5, 60, -5}[r.IntN(5)]
		where += fmt.Sprintf(" StopAttack(%d)", d)
		o := call(t, w.emu, "_ZN7TCombat10StopAttackEi", a, d)
		w.reg.StopAttack(c, d, w)
		w.sameCB(where, o, c)
	case 4:
		d := []int32{0, 100, 2000, -5000}[r.IntN(4)]
		where += fmt.Sprintf(" DelayAttack(%d)", d)
		o := call(t, w.emu, "_ZN7TCombat11DelayAttackEi", a, d)
		w.reg.DelayAttack(c, d, w)
		w.sameCB(where, o, c)
	case 5, 6:
		if r.IntN(2) == 0 {
			o := call(t, w.emu, "_ZN7TCombat7GetAmmoEv", a)
			w.reg.GetAmmo(c, w)
			w.sameCB(where+" GetAmmo", o, c)
		}
		o := call(t, w.emu, "_ZN7TCombat11GetDistanceEv", a)
		if g := w.reg.GetDistance(c); int32(o.EAX) != g {
			t.Fatalf("%s GetDistance: Go %d, original %d", where, g, int32(o.EAX))
		}
		where += " CheckCombatValues"
		o = call(t, w.emu, "_ZN7TCombat17CheckCombatValuesEv", a)
		w.reg.CheckCombatValues(c, w)
		w.sameCB(where, o, c)
		where += " GetDistance"
		o = call(t, w.emu, "_ZN7TCombat11GetDistanceEv", a)
		if g := w.reg.GetDistance(c); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
		w.sameCB(where, o, c)
	case 7:
		for _, pt := range [][2]int32{{4, 248}, {7, 250}, {1, 249}, {10, 253}, {2, 254}} {
			if r.IntN(2) == 0 {
				for _, obj := range w.objs {
					if w.st.Type(obj).ID() == pt[1] {
						w.body[fmt.Sprintf("%d:%d", c.ID, pt[0])] = obj
					}
				}
			}
		}
		w.pushQMCombat()
		where += " GetArmorStrength"
		o := call(t, w.emu, "_ZN7TCombat16GetArmorStrengthEv", a)
		if g := w.reg.GetArmorStrength(c, w.races, w); uint16(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, uint16(o.EAX))
		}
		w.sameCB(where, o, c)
	case 8:
		id := []uint32{0x40000001, 0x40000002, uint32(r.IntN(3))}[r.IntN(3)]
		if r.IntN(2) == 0 && c.CombatList[0].ID != 0 {
			id = c.CombatList[r.IntN(20)].ID
		}
		dmg := uint16([]int{0, 1, 300, 65535}[r.IntN(4)])
		where += fmt.Sprintf(" AddDamageToCombatList(%d, %d)", id, dmg)
		o := call(t, w.emu, "_ZN7TCombat21AddDamageToCombatListEmt", a, id, int(dmg))
		w.reg.AddDamageToCombatList(c, id, dmg, w)
		w.sameCB(where, o, c)
		if r.IntN(2) == 0 {
			id = 0x40000777
		}
		o = call(t, w.emu, "_ZN7TCombat19GetDamageByCreatureEm", a, id)
		if g := w.reg.GetDamageByCreature(c, id); o.EAX != g {
			t.Fatalf("%s GetDamageByCreature: Go %d, original %d", where, g, o.EAX)
		}
		o = call(t, w.emu, "_ZN7TCombat24GetMostDangerousAttackerEv", a)
		if g := w.reg.GetMostDangerousAttacker(c, w); o.EAX != g {
			t.Fatalf("%s GetMostDangerousAttacker: Go %d, original %d", where, g, o.EAX)
		}
		w.sameCB(where, o, c)
	case 9:
		for k := int32(-1); k <= 7; k++ {
			o := call(t, w.emu, "_ZN7TCombat11TypeToSkillEi", a, k)
			if g := creature.TypeToSkill(k); uint16(o.EAX) != g {
				t.Fatalf("%s TypeToSkill(%d): Go %d, original %d", where, k, g, uint16(o.EAX))
			}
		}
	case 10:
		exp := []uint32{0, 1, 100, 5000, 1 << 20}[r.IntN(5)]
		for _, q := range w.cr {
			soul := q.Skills.Skills[22]
			if soul != nil && r.IntN(2) == 0 {
				soul.Cycle, soul.Count, soul.MaxCount = 1+r.Int32N(4), r.Int32N(120), 120
				sa := w.skAddr[soul]
				w.write(sa+52, le32(soul.Cycle))
				w.write(sa+60, append(le32(soul.Count), le32(soul.MaxCount)...))
			}
		}
		if r.IntN(3) == 0 && len(w.cr) > 1 {
			q := w.cr[r.IntN(len(w.cr))]
			c.CombatList = [creature.NumCombatEntries]creature.CombatEntry{{ID: q.ID, Damage: 10, TimeStamp: int32(w.round)}}
			c.CombatDamage = 10
			exp = uint32(q.Skills.Skills[skill.NrLevel].Get())
			w.writeCombat(c)
		}
		for _, q := range w.cr { // quem ganha: vivo ou morto, jogador ou não
			if r.IntN(3) == 0 {
				q.IsDead = !q.IsDead
				w.write(w.addr[q]+tcDead, []byte{byte(b01(q.IsDead))})
			}
		}
		where += fmt.Sprintf(" DistributeExperiencePoints(%d)", exp)
		o := call(t, w.emu, "_ZN7TCombat26DistributeExperiencePointsEm", a, exp)
		w.reg.DistributeExperiencePoints(c, exp, w)
		w.sameCB(where, o, c)
		for _, q := range w.cr {
			w.compareCreature(where, q)
		}
	case 11:
		if r.IntN(2) == 0 {
			c.Close, c.Throw, c.Wand, c.Missile, c.Shield = world.None, world.None, world.None, world.None, world.None
			w.writeCombat(c)
		}
		where += " GetAttackValue"
		o := call(t, w.emu, "_ZN7TCombat14GetAttackValueERsRt", a, emuclient.Out("i16"), emuclient.Out("u16"))
		v, nr := w.reg.GetAttackValue(c, w.races)
		if g := [2]int64{o.OutInt(0), o.OutInt(1)}; g != [2]int64{int64(v), int64(nr)} {
			t.Fatalf("%s: Go %d/%d, original %v", where, v, nr, g)
		}
		w.sameCB(where, o, c)
		where += " GetDefendValue"
		o = call(t, w.emu, "_ZN7TCombat14GetDefendValueERsRt", a, emuclient.Out("i16"), emuclient.Out("u16"))
		v, nr = w.reg.GetDefendValue(c, w.races)
		if g := [2]int64{o.OutInt(0), o.OutInt(1)}; g != [2]int64{int64(v), int64(nr)} {
			t.Fatalf("%s: Go %d/%d, original %v", where, v, nr, g)
		}
		w.sameCB(where, o, c)
	case 12, 13:
		where += " GetAttackDamage"
		o := call(t, w.emu, "_ZN7TCombat15GetAttackDamageEv", a)
		if g := w.reg.GetAttackDamage(c, w.races, w); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
		w.sameCB(where, o, c)
	case 14:
		if r.IntN(3) != 0 {
			c.EarliestDefendTime = w.ms - r.Uint32N(100)
		}
		if r.IntN(3) == 0 {
			c.EarliestAttackTime = w.ms
		}
		if r.IntN(2) == 0 {
			for _, obj := range w.objs {
				if w.st.Type(obj).ID() == 242 {
					c.Shield = obj
				}
			}
		}
		w.writeCombat(c)
		where += " GetDefendDamage"
		o := call(t, w.emu, "_ZN7TCombat15GetDefendDamageEv", a)
		g, res := w.reg.GetDefendDamage(c, w.races, w)
		if res != 0 {
			if o.Thrown == nil || o.ThrownText() != fmt.Sprint(int(res)) {
				t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
			}
			o.Thrown = nil
		} else if int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
		w.sameCB(where, o, c)
	case 15:
		where += " ActivateLearning"
		o := call(t, w.emu, "_ZN7TCombat16ActivateLearningEv", a)
		w.reg.ActivateLearning(c)
		w.sameCB(where, o, c)
	}
}

func TestCombatAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 331, 332, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCBWorld(t, emu, r)
			for n := 0; n < 150; n++ {
				where := fmt.Sprintf("mundo %d op %d", k, n)
				if r.IntN(3) == 0 {
					w.op(r, where)
				} else {
					w.opCombat(r, where)
				}
			}
		}
	})
}
