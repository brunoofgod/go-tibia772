package differential

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os tipos da fatia 3c: o Amulet of Loss e armaduras (com desgaste por usos
// e por troca, sem CLOTHES, com redução acima de 100).
const (
	tgAmulet     = 218
	tgArmor      = 219
	tgHelmet     = 220
	tgBadArmor   = 221
	tgOddLegs    = 222
	tgWornArmor  = 223
	amuletGroup  = 77 // o Amulet of Loss no formato antigo
	amuletNumber = 12
	newTypes     = 0x081365a0 // NewType: o tipo novo de cada (grupo, número) antigo
	rdNoBurning  = 0x70       // NoBurning, NoPoison, NoEnergy, NoHit, NoLifeDrain
)

var tgSrv = tdSrv + `TypeID = 218
Name = "an amulet of loss"
Flags = {Clothes, Take}
Attributes = {BodyPosition=2}
TypeID = 219
Name = "a plate armor"
Flags = {Clothes, Protection, WearOut, Take}
Attributes = {BodyPosition=4, ProtectionDamageTypes=1, DamageReduction=30, TotalUses=3, WearOutTarget=223}
TypeID = 220
Name = "a helmet"
Flags = {Clothes, Protection, Take}
Attributes = {BodyPosition=1, ProtectionDamageTypes=13, DamageReduction=50}
TypeID = 221
Name = "a broken armor"
Flags = {Protection, Take}
Attributes = {BodyPosition=4, ProtectionDamageTypes=1, DamageReduction=10}
TypeID = 222
Name = "odd legs"
Flags = {Clothes, Protection, Take}
Attributes = {BodyPosition=7, ProtectionDamageTypes=2, DamageReduction=150}
TypeID = 223
Name = "a worn armor"
Flags = {Take}
`

// Os Env do dano.
func (w *tcWorld) SendMarkCreature(c *creature.Creature, id uint32, mark int32) {
	w.rec(map[string]any{"fn": "SendMarkCreature", "conn": w.conn[c], "id": id, "mark": mark})
}
func (w *tcWorld) Master(c *creature.Creature) uint32 {
	w.rec(map[string]any{"fn": "GetMaster", "cr": w.addr[c]})
	return w.master[c]
}
func (w *tcWorld) DamageStimulus(c *creature.Creature, attacker uint32, damage, kind int32) {
	w.rec(map[string]any{"fn": "DamageStimulus", "cr": w.addr[c], "attacker": attacker, "damage": damage, "kind": kind})
}
func (w *tcWorld) Death(c *creature.Creature) { c.Death() } // o virtual de TCreature (as criaturas do teste)
func (w *tcWorld) RecordAttack(p *creature.Creature, victim uint32) {
	w.rec(map[string]any{"fn": "RecordAttack", "cr": w.addr[p], "victim": victim})
}
func (w *tcWorld) IsAttackJustified(p *creature.Creature, victim uint32) bool {
	w.rec(map[string]any{"fn": "IsAttackJustified", "cr": w.addr[p], "victim": victim})
	return w.justified[fmt.Sprintf("%d:%d", w.addr[p], victim)]
}
func (w *tcWorld) RecordMurder(p *creature.Creature, victim uint32) {
	w.rec(map[string]any{"fn": "RecordMurder", "cr": w.addr[p], "victim": victim})
}
func (w *tcWorld) ArmorStrength(c *creature.Creature) uint16 {
	w.rec(map[string]any{"fn": "GetArmorStrength", "combat": w.addr[c] + tpCombat})
	return uint16(popInt(&w.armorSeq))
}
func (w *tcWorld) AddDamageToCombatList(c *creature.Creature, attacker uint32, damage uint16) {
	w.rec(map[string]any{"fn": "AddDamageToCombatList", "combat": w.addr[c] + tpCombat, "attacker": attacker, "damage": damage})
}
func (w *tcWorld) MostDangerousAttacker(c *creature.Creature) uint32 {
	w.rec(map[string]any{"fn": "GetMostDangerousAttacker", "combat": w.addr[c] + tpCombat})
	return uint32(popInt(&w.dangerSeq))
}
func (w *tcWorld) ChangeType(obj world.Object, t item.ObjectType, value uint32) result.Result {
	w.rec(map[string]any{"fn": "ChangeType", "obj": uint32(obj), "type": t.ID(), "value": value})
	return result.Result(popInt(&w.changeTypeSeq))
}
func (w *tcWorld) GraphicalEffect(obj world.Object, effect int32) {
	w.rec(map[string]any{"fn": "GraphicalEffect", "obj": uint32(obj), "effect": effect})
}
func (w *tcWorld) TextualEffect(obj world.Object, color int32, text string) {
	w.rec(map[string]any{"fn": "TextualEffect", "obj": uint32(obj), "color": color, "text": text})
}
func (w *tcWorld) SendMessage(c *creature.Creature, mode int32, text string) {
	w.rec(map[string]any{"fn": "SendMessage", "conn": w.conn[c], "mode": mode, "text": fromLatin1(text)})
}
func (w *tcWorld) AnnounceChanged(id uint32, kind int32) {
	w.rec(map[string]any{"fn": "AnnounceChangedCreature", "id": id, "kind": kind})
}
func (w *tcWorld) NotifyAllCreatures(obj world.Object, kind int32, ignore world.Object) {
	w.rec(map[string]any{"fn": "NotifyAllCreatures", "obj": uint32(obj), "type": kind, "old": uint32(ignore)})
}
func (w *tcWorld) CharacterDeathOrder(c *creature.Creature, level int32, killer uint32, remark string, unjustified bool) {
	w.rec(map[string]any{"fn": "CharacterDeathOrder", "cr": w.addr[c], "level": level, "killer": killer,
		"remark": fromLatin1(remark), "unjustified": b01(unjustified)})
}

type tgWorld struct {
	*tdWorld
	armor []world.Object // as peças no chão (o corpo sorteado)
}

func newTGWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tgWorld {
	t.Helper()
	td := &tdWorld{tcWorld: newTCWorldSrv(t, emu, r, tgSrv), knowing: map[*creature.Creature][]uint32{}}
	w := &tgWorld{tdWorld: td}
	for _, fn := range []string{"_Z10CreatePool6Object10ObjectTypem", "_Z6Delete6Objecti",
		"_Z6Change6Object17INSTANCEATTRIBUTEm", "_Z13GetBodyObjectmi",
		"_Z16SendMarkCreatureP11TConnectionmi", "_ZN9TCreature9GetMasterEv", "_ZN9TCreature14DamageStimulusEmii",
		"_ZN7TPlayer12RecordAttackEm", "_ZN7TPlayer17IsAttackJustifiedEm", "_ZN7TPlayer12RecordMurderEm",
		"_ZN7TCombat16GetArmorStrengthEv", "_ZN7TCombat21AddDamageToCombatListEmt", "_ZN7TCombat24GetMostDangerousAttackerEv",
		"_Z6Change6Object10ObjectTypem", "_Z13TextualEffect6ObjectiPcz", "_Z19CharacterDeathOrderP9TCreatureimPcb",
		"_Z15GraphicalEffect6Objecti", "_Z11SendMessageP11TConnectioniPcz", "_Z18NotifyAllCreatures6ObjectiS_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.body, w.master, w.justified = map[string]world.Object{}, map[*creature.Creature]uint32{}, map[string]bool{}
	w.virtualStubs = true
	// o Amulet of Loss no formato antigo
	w.cat.SetConversion(amuletGroup, amuletNumber, tgAmulet)
	w.write(newTypes+4*uint32(amuletGroup<<8|amuletNumber), le32(tgAmulet))
	// as peças no chão
	for k := 0; k < 14; k++ {
		x, y := 32000+r.Int32N(10), 32000+r.Int32N(10)
		con := w.st.MapContainer(x, y, 7)
		w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
		tp := []int32{tgAmulet, tgArmor, tgArmor, tgHelmet, tgBadArmor, tgOddLegs, 110}[r.IntN(7)]
		w.putType(con, tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		if tp == tgArmor { // os usos que restam
			uses := uint32(r.IntN(4))
			w.st.SetAttribute(obj, item.InstanceRemainingUses, uses)
			w.same("setAttribute", call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(obj))), int32(item.InstanceRemainingUses), uses))
		}
		w.armor = append(w.armor, obj)
	}
	w.errs = nil
	// criaturas com ID de jogador (quem matou vai ao banco), no hash
	for k := 0; k < 3; k++ {
		c := w.newCreature(r, "jogador")
		w.setID("SetID", c, 100+uint32(k)*7)
	}
	// as raças: o sangue e as imunidades
	for race := int32(1); race <= 12; race++ {
		d := &w.races.Data[race]
		d.Blood = creature.Blood(r.IntN(6)) // 5: inválido
		d.NoBurning, d.NoPoison, d.NoEnergy, d.NoHit, d.NoLifeDrain = r.IntN(4) == 0, r.IntN(4) == 0, r.IntN(4) == 0,
			r.IntN(5) == 0, r.IntN(4) == 0
		w.write(raceData+uint32(race)*rdSize+rdMaleCorpse+8, le32(int32(d.Blood)))
		w.write(raceData+uint32(race)*rdSize+rdNoBurning, []byte{byte(b01(d.NoBurning)), byte(b01(d.NoPoison)),
			byte(b01(d.NoEnergy)), byte(b01(d.NoHit)), byte(b01(d.NoLifeDrain))})
	}
	return w
}

// pushQMDamage manda os resultados dos stubs do dano.
func (w *tgWorld) pushQMDamage() {
	var rights, just []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	for k, v := range w.justified {
		if v {
			just = append(just, k)
		}
	}
	body := map[string]any{}
	for k, v := range w.body {
		body[k] = uint32(v)
	}
	masters := map[string]any{}
	for c, id := range w.master {
		masters[strconv.Itoa(int(w.addr[c]))] = id
	}
	seq := func(q []int32) []int32 { return append([]int32{}, q...) }
	if err := w.emu.QMData(map[string]any{"CheckRight": rights, "BodyObject": body, "Master": masters, "Justified": just,
		"CreatePoolSeq": seq(w.poolSeq), "DeleteSeq": seq(w.deleteSeq), "ChangeSeq": seq(w.changeSeq),
		"ChangeTypeSeq": seq(w.changeTypeSeq), "ArmorSeq": seq(w.armorSeq), "DangerousSeq": seq(w.dangerSeq)}); err != nil {
		w.t.Fatal(err)
	}
}

// setSkill escreve Act, Max e o temporizador de um skill dos dois lados.
func (w *tgWorld) setSkill(s *skill.Skill, act, max, cycle, count, maxCount int32) {
	s.Act, s.Max, s.Cycle, s.Count, s.MaxCount = act, max, cycle, count, maxCount
	a := w.skAddr[s]
	w.write(a+20, append(le32(act), le32(max)...))
	w.write(a+52, le32(cycle))
	w.write(a+60, append(le32(count), le32(maxCount)...))
}

// prepareDamage sorteia a vítima, o atacante e o que o dano usa.
func (w *tgWorld) prepareDamage(r *rand.Rand, c, attacker *creature.Creature) {
	c.IsDead = r.IntN(12) == 0
	c.Type = creature.Type([]int{0, 0, 0, 1, 1, 2}[r.IntN(6)])
	c.Race = 1 + r.Int32N(12)
	c.Connected = r.IntN(4) != 0
	w.conn[c] = 0
	if c.Connected {
		w.conn[c] = 0x9000 + uint32(r.IntN(100))*16
	}
	switch r.IntN(6) {
	case 0: // invisível
		c.Outfit = creature.Outfit{}
	case 1: // disfarçada de objeto (roupa 0 com o tipo)
		c.Outfit = creature.Outfit{ID: 0, ObjectType: 100, Colors: [4]byte{100, 0, 0, 0}}
	}
	c.Name = []string{"Rat", "Hagbard", "Ab\xe4"}[r.IntN(3)]
	c.Object = world.Object(1 + r.Uint32N(3000))
	if len(w.armor) > 0 && r.IntN(2) == 0 {
		c.Object = w.armor[r.IntN(len(w.armor))]
	}
	c.LoseInventory = r.Int32N(3)
	w.fields(c)
	sk := c.Skills.Skills
	hpMax := []int32{100, 1000, 30}[r.IntN(3)]
	w.setSkill(sk[skill.NrHitpoints], []int32{1, 5, 30, 100, 500}[r.IntN(5)], hpMax, 0, 0, 0)
	w.setSkill(sk[skill.NrMana], []int32{0, 3, 50, 400}[r.IntN(4)], 400, 0, 0, 0)
	w.setSkill(sk[skill.NrLevel], 1+r.Int32N(50), 1<<30, 0, 0, 0)
	if r.IntN(4) == 0 { // o escudo de mana: ligado ou só com o valor
		if r.IntN(2) == 0 {
			w.setSkill(sk[21], 0, 1, 1+r.Int32N(5), 1, 1)
		} else {
			w.setSkill(sk[21], 1, 1, 0, 0, 0)
		}
	} else {
		w.setSkill(sk[21], 0, 1, 0, 0, 0)
	}
	if r.IntN(3) == 0 { // o veneno que já está
		w.setSkill(sk[17], 0, 1, r.Int32N(40), 3, 3)
	}
	// o corpo
	for p := int32(1); p <= 10; p++ {
		delete(w.body, fmt.Sprintf("%d:%d", c.ID, p))
		if r.IntN(2) == 0 && len(w.armor) > 0 {
			w.body[fmt.Sprintf("%d:%d", c.ID, p)] = w.armor[r.IntN(len(w.armor))]
		}
	}
	if attacker != nil {
		attacker.Type = creature.Type([]int{0, 0, 1, 1, 2}[r.IntN(5)])
		attacker.Race = []int32{1, 7, 9, 0}[r.IntN(4)] // 7 é "human"
		attacker.Name = []string{"Orc", "Gamemaster X", "Eremo"}[r.IntN(3)]
		w.fields(attacker)
		delete(w.master, attacker)
		if r.IntN(3) == 0 && len(w.cr) > 0 {
			w.master[attacker] = []uint32{w.cr[r.IntN(len(w.cr))].ID, 0x40000999, attacker.ID}[r.IntN(3)]
		}
		for _, q := range w.cr {
			w.justified[fmt.Sprintf("%d:%d", w.addr[q], c.ID)] = r.IntN(2) == 0
		}
	}
	w.rights[fmt.Sprintf("%d:%d", c.ID, 61)] = r.IntN(8) == 0
	w.poolSeq, w.deleteSeq, w.changeSeq, w.changeTypeSeq = some(r, 2), some(r, 2), some(r, 10), some(r, 10)
	w.armorSeq = []int32{[]int32{0, 0, 3, 20, 1000}[r.IntN(5)]}
	w.dangerSeq = nil
	if len(w.cr) > 0 {
		w.dangerSeq = []int32{[]int32{0, int32(w.cr[r.IntN(len(w.cr))].ID), int32(c.ID), 0x40000999, 0x7fffffff}[r.IntN(5)]}
	}
	w.pushQMDamage()
}

// damage chama TCreature::Damage dos dois lados.
func (w *tgWorld) damage(r *rand.Rand, where string) {
	t := w.t
	if len(w.cr) == 0 {
		return
	}
	c := w.cr[r.IntN(len(w.cr))]
	var attacker *creature.Creature
	if r.IntN(4) != 0 {
		attacker = w.cr[r.IntN(len(w.cr))]
	}
	w.prepareDamage(r, c, attacker)
	dmg := []int32{-5, 0, 1, 2, 7, 30, 99, 250, 1000}[r.IntN(9)]
	kind := []int32{1, 1, 1, 2, 4, 8, 0x20, 0x40, 0x80, 0x100, 0x200, 3, 0x10}[r.IntN(13)]
	aa := uint32(0)
	if attacker != nil {
		aa = w.addr[attacker]
	}
	where += fmt.Sprintf(" Damage(%#x, %#x, %d, %#x)", w.addr[c], aa, dmg, kind)
	o := call(t, w.emu, "_ZN9TCreature6DamageEPS_ii", w.addr[c], aa, dmg, kind)
	got, res := w.reg.Damage(c, attacker, dmg, kind, w, w.races, &w.kills,
		func(q *creature.Creature) creature.Virtuals { return tcVirtuals{w.tcWorld, q} })
	if res != result.NoError {
		if o.Thrown == nil || o.ThrownText() != strconv.Itoa(int(res)) {
			t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
		}
		o.Thrown = nil
	} else if o.Thrown == nil && int32(o.EAX) != got {
		t.Fatalf("%s: Go %d, original %d", where, got, int32(o.EAX))
	}
	var logs []string
	for _, x := range o.Output {
		if file, ok := strings.CutPrefix(x[0], "log:"); ok {
			logs = append(logs, file+": "+x[1])
		}
	}
	if strings.Join(logs, "") != strings.Join(w.logs, "") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	w.same(where, o)
	w.compareCreature(where, c)
	if attacker != nil {
		w.compareCreature(where, attacker)
	}
	w.compareAll(where)
}

func TestCreatureDamageAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 301, 302, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTGWorld(t, emu, r)
			for n := 0; n < 150; n++ {
				where := fmt.Sprintf("mundo %d op %d", k, n)
				if r.IntN(2) == 0 {
					w.damage(r, where)
				} else {
					w.op(r, where)
				}
			}
		}
	})
}
