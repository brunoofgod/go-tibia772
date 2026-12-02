package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A IA dos monstros (crnonpl.c, fatia 5): TMonster::IdleStimulus, no mundo
// de andar e empurrar, com as raças falando, lançando magias e escolhendo
// alvos pelas estratégias; o MovePossible, GetCreature, as zonas, as casas,
// CheckRight, ThrowPossible, ObjectDistance, GetDamageByCreature, as
// strings dinâmicas, rand e random de verdade, e os ToDo, Talk, a busca de
// criaturas, SearchFlightField, ComputeDamage, os construtores dos impactos
// (com a vtable de verdade), as formas de magia, o combate, StartLogout,
// Death e os ninhos como stubs.

const (
	idLifeEnd   = 0x2b8
	idLogout    = 0x298
	idLockToDo  = 0x315
	idAttack    = 0xe8 // AttackDest, Following (TCombat + 0x18)
	idSummoned  = 0x2c0
	spellSize   = 44
	idTalkCount = 0xb4
)

// os vtables dos impactos (o stub do construtor põe a mesma)
var idImpactVtable = map[string]uint32{"TDamageImpact": 0x08127b48, "TFieldImpact": 0x08127b30,
	"THealingImpact": 0x08127b18, "TSpeedImpact": 0x08127b00, "TDrunkenImpact": 0x08127ae8,
	"TStrengthImpact": 0x08127ad0, "TOutfitImpact": 0x08127ab8, "TSummonImpact": 0x08127aa0}

type idWorld struct {
	*kbWorld
	strings  map[uint32]string
	near     []uint32 // a busca de criaturas
	attack   []int32  // ToDoAttackSeq
	talkSeq  []int32
	homeBase uint32
	homes    [3][3]int32
}

// idImpact é o impacto do teste: a classe e a vtable.
type idImpact struct{ class string }

func (i idImpact) IsAggressive() bool { return i.class != "THealingImpact" }

func newIdWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *idWorld {
	t.Helper()
	w := &idWorld{kbWorld: newKbWorld(t, emu, r), strings: map[uint32]string{}}
	if err := emu.Restore("_ZN8TMonster12IdleStimulusEv"); err != nil {
		t.Fatal(err)
	}
	stubs := []string{"_ZN7TCombat13SetAttackDestEmb", "_ZN7TCombat12SetChaseModeEh", "_ZN9TCreature6ToDoGoEiiibi",
		"_ZN9TCreature10ToDoAttackEv", "_ZN9TCreature11StartLogoutEbb", "_Z4TalkmiPcS_b", "_ZN14TFindCreaturesC1Eiimi",
		"_ZN14TFindCreatures7getNextEv", "_Z17SearchFlightFieldmmRiS_S_", "_Z13ComputeDamageP9TCreatureiii",
		"_ZN6vectorI10TSpellDataEclEi", "_ZN6vectorI12TMonsterhomeEclEi", "_ZN9TCreature8ToDoWaitEi",
		"_ZN9TCreature9ToDoStartEv", "_ZN9TCreature6RotateEPS_"}
	for k := range idImpactVtable {
		stubs = append(stubs, map[string]string{"TDamageImpact": "_ZN13TDamageImpactC1EP9TCreatureiib",
			"TFieldImpact": "_ZN12TFieldImpactC1EP9TCreaturei", "THealingImpact": "_ZN14THealingImpactC1EP9TCreaturei",
			"TSpeedImpact": "_ZN12TSpeedImpactC1EP9TCreatureii", "TDrunkenImpact": "_ZN14TDrunkenImpactC1EP9TCreatureii",
			"TStrengthImpact": "_ZN15TStrengthImpactC1EP9TCreatureiii",
			"TOutfitImpact":   "_ZN13TOutfitImpactC1EP9TCreature7TOutfiti", "TSummonImpact": "_ZN13TSummonImpactC1EP9TCreatureii"}[k])
	}
	for _, fn := range []string{"_Z15ActorShapeSpellP9TCreatureP7TImpacti", "_Z16VictimShapeSpellP9TCreatureS0_iiP7TImpacti",
		"_Z16OriginShapeSpellP9TCreatureiP7TImpacti", "_Z21DestinationShapeSpellP9TCreatureS0_iiiP7TImpacti",
		"_Z15AngleShapeSpellP9TCreatureiiP7TImpacti"} {
		stubs = append(stubs, fn)
	}
	for _, fn := range stubs {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// os ninhos (o print do monstro longe de casa)
	var err error
	if w.homeBase, err = emu.Alloc(16*4, nil); err != nil {
		t.Fatal(err)
	}
	for h := 0; h < 3; h++ {
		w.homes[h] = [3]int32{32000 + r.Int32N(30), 32000 + r.Int32N(30), 7}
		w.write(w.homeBase+16*uint32(h)+4, append(append(le32(w.homes[h][0]), le32(w.homes[h][1])...), le32(7)...))
	}
	// as raças: as falas, as magias, as estratégias, a fuga e a distância
	texts := []string{"Grrr!", "#y GRAAAH!", "Leave me alone.", "#w psst"}
	for race := int32(1); race <= mnRaces; race++ {
		d := &w.races.Data[race]
		base := uint32(raceData) + uint32(race)*rdSize
		d.Talks = nil
		if r.IntN(2) == 0 {
			vec := base + 0xb8
			call(t, emu, "_ZN6vectorImEC1Eiii", vec, 1, 10, 10)
			for k := 1 + r.IntN(3); k > 0; k-- {
				s := texts[r.IntN(len(texts))]
				o := call(t, emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
				w.same("AddDynamicString", o)
				w.strings[o.EAX] = s
				d.Talks = append(d.Talks, o.EAX)
				p := call(t, emu, "_ZN6vectorImEclEi", vec, len(d.Talks)).EAX
				w.write(p, le32(int32(o.EAX)))
			}
		}
		w.write(base+idTalkCount, le32(int32(len(d.Talks))))
		d.Spells = nil
		for k := r.IntN(4); k > 0; k-- {
			sp := creature.SpellData{Shape: creature.SpellShape(r.IntN(6)), Impact: creature.SpellImpact(r.IntN(9)),
				Delay: []int32{1, 1, 2, 3}[r.IntN(4)]}
			for j := range sp.ShapeParams {
				sp.ShapeParams[j] = r.Int32N(5)
				sp.ImpactParams[j] = []int32{0, 3, 50, 300, -300, 70000}[r.IntN(6)]
			}
			d.Spells = append(d.Spells, sp)
		}
		buf := make([]byte, spellSize*len(d.Spells)+4)
		for i, sp := range d.Spells {
			vals := []int32{int32(sp.Shape), sp.ShapeParams[0], sp.ShapeParams[1], sp.ShapeParams[2], sp.ShapeParams[3],
				int32(sp.Impact), sp.ImpactParams[0], sp.ImpactParams[1], sp.ImpactParams[2], sp.ImpactParams[3], sp.Delay}
			for j, v := range vals {
				binary.LittleEndian.PutUint32(buf[spellSize*i+4*j:], uint32(v))
			}
		}
		a, err := emu.Alloc(len(buf), buf)
		if err != nil {
			t.Fatal(err)
		}
		w.write(base+0x104, le32(int32(len(d.Spells))))
		w.write(base+0x108, le32(int32(a)))
		d.FleeThreshold = []int32{0, 0, 50, 100000}[r.IntN(4)]
		d.LoseTarget = []int32{0, 0, 10, 100}[r.IntN(4)]
		left := int32(100)
		for k := 0; k < 4; k++ {
			d.Strategy[k] = r.Int32N(left + 1)
			left -= d.Strategy[k]
		}
		d.DistanceFighting = r.IntN(3) == 0
		w.write(base+0x3c, le32(d.FleeThreshold))
		w.write(base+0x54, append(append(append(append(le32(d.LoseTarget), le32(d.Strategy[0])...), le32(d.Strategy[1])...),
			le32(d.Strategy[2])...), le32(d.Strategy[3])...))
		w.write(base+0x6c, []byte{byte(b01(d.DistanceFighting))})
	}
	kbQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := kbQM()
		q["TFindCreatures"] = append([]uint32{}, w.near...)
		q["ToDoAttackSeq"] = append([]int32{}, w.attack...)
		q["TalkSeq"] = append([]int32{}, w.talkSeq...)
		q["MonsterhomeBase"] = w.homeBase
		return q
	}
	return w
}

// idEnv é o mundo do IdleStimulus.
type idEnv struct {
	kbEnv
	w *idWorld
}

func (e idEnv) RoundNr() uint32 { return e.w.round }
func (e idEnv) Rand() int32     { return e.w.rnd.Int31() }
func (e idEnv) StartLogout(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "StartLogout", "cr": e.w.addr[c], "force": 1, "stop": 1})
}
func (e idEnv) MonsterhomePosition(home int32) (x, y, z int32) {
	h := e.w.homes[home]
	return h[0], h[1], h[2]
}
func (e idEnv) DynamicString(handle uint32) string { return e.w.strings[handle] }
func (e idEnv) Talk(id uint32, mode int32, text string) result.Result {
	e.w.rec(map[string]any{"fn": "Talk", "cr": id, "mode": mode, "addressee": nil, "text": text, "check": 0})
	return result.Result(popInt(&e.w.talkSeq))
}
func (e idEnv) FindCreatures(c *creature.Creature) []uint32 {
	e.w.rec(map[string]any{"fn": "TFindCreaturesNear", "rx": 12, "ry": 12, "id": c.ID, "mask": 5})
	return e.w.near
}
func (e idEnv) GetDamageByCreature(c *creature.Creature, id uint32) int32 {
	return int32(e.w.reg.GetDamageByCreature(c, id))
}
func (e idEnv) SetAttackDest(c *creature.Creature, id uint32) {
	e.w.rec(map[string]any{"fn": "SetAttackDest", "combat": e.w.addr[c] + mnCombat, "id": id, "follow": 0})
}
func (e idEnv) SetChaseMode(c *creature.Creature, mode uint8) {
	e.w.rec(map[string]any{"fn": "SetChaseMode", "combat": e.w.addr[c] + mnCombat, "mode": mode})
}
func (e idEnv) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result {
	return e.w.atWorld.ToDoGo(c, x, y, z, dest, maxSteps)
}
func (e idEnv) ToDoAttack(c *creature.Creature) result.Result {
	e.w.rec(map[string]any{"fn": "ToDoAttack", "cr": e.w.addr[c]})
	return result.Result(popInt(&e.w.attack))
}
func (e idEnv) SearchFlightField(fleeing, pursuer uint32) (x, y, z int32, ok bool) {
	return e.w.atWorld.SearchFlightField(fleeing, pursuer)
}
func (e idEnv) ThrowPossible(x, y, z, x2, y2, z2, power int32) bool {
	return e.w.atWorld.ThrowPossible(x, y, z, x2, y2, z2, power)
}
func (e idEnv) ObjectDistance(a, b world.Object) int32 { return e.w.atWorld.ObjectDistance(a, b) }
func (e idEnv) ComputeDamage(c *creature.Creature, spell, power, variation int32) int32 {
	return e.w.atWorld.ComputeDamage(c, spell, power, variation)
}
func (e idEnv) impact(class string, args ...any) monster.Impact {
	m := map[string]any{"fn": class}
	for i := 0; i+1 < len(args); i += 2 {
		m[args[i].(string)] = args[i+1]
	}
	e.w.rec(m)
	return idImpact{class}
}
func (e idEnv) NewDamageImpact(c *creature.Creature, kind, power int32, allow bool) monster.Impact {
	return e.impact("TDamageImpact", "actor", e.w.addr[c], "type", kind, "power", power, "allow", b01(allow))
}
func (e idEnv) NewFieldImpact(c *creature.Creature, field int32) monster.Impact {
	return e.impact("TFieldImpact", "actor", e.w.addr[c], "field", field)
}
func (e idEnv) NewHealingImpact(c *creature.Creature, power int32) monster.Impact {
	return e.impact("THealingImpact", "actor", e.w.addr[c], "power", power)
}
func (e idEnv) NewSpeedImpact(c *creature.Creature, percent, duration int32) monster.Impact {
	return e.impact("TSpeedImpact", "actor", e.w.addr[c], "percent", percent, "duration", duration)
}
func (e idEnv) NewDrunkenImpact(c *creature.Creature, power, duration int32) monster.Impact {
	return e.impact("TDrunkenImpact", "actor", e.w.addr[c], "power", power, "duration", duration)
}
func (e idEnv) NewStrengthImpact(c *creature.Creature, skills, percent, duration int32) monster.Impact {
	return e.impact("TStrengthImpact", "actor", e.w.addr[c], "skills", skills, "percent", percent, "duration", duration)
}
func (e idEnv) NewOutfitImpact(c *creature.Creature, o creature.Outfit, duration int32) monster.Impact {
	return e.impact("TOutfitImpact", "actor", e.w.addr[c], "outfit", o.ID,
		"colors", int32(binary.LittleEndian.Uint32(o.Colors[:])), "duration", duration)
}
func (e idEnv) NewSummonImpact(c *creature.Creature, race, maxSummons int32) monster.Impact {
	return e.impact("TSummonImpact", "actor", e.w.addr[c], "race", race, "max", maxSummons)
}
func (e idEnv) vt(i monster.Impact) uint32 { return idImpactVtable[i.(idImpact).class] }
func (e idEnv) ActorShapeSpell(c *creature.Creature, i monster.Impact, effect int32) result.Result {
	e.w.rec(map[string]any{"fn": "ActorShapeSpell", "cr": e.w.addr[c], "impact": e.vt(i), "effect": effect})
	return result.NoError
}
func (e idEnv) VictimShapeSpell(c, v *creature.Creature, rng, missile int32, i monster.Impact, effect int32) result.Result {
	e.w.rec(map[string]any{"fn": "VictimShapeSpell", "cr": e.w.addr[c], "victim": e.w.addr[v], "range": rng,
		"missile": missile, "impact": e.vt(i), "effect": effect})
	return result.NoError
}
func (e idEnv) OriginShapeSpell(c *creature.Creature, radius int32, i monster.Impact, effect int32) result.Result {
	e.w.rec(map[string]any{"fn": "OriginShapeSpell", "cr": e.w.addr[c], "radius": radius, "impact": e.vt(i),
		"effect": effect})
	return result.NoError
}
func (e idEnv) DestinationShapeSpell(c, v *creature.Creature, rng, missile, radius int32, i monster.Impact,
	effect int32) result.Result {
	e.w.rec(map[string]any{"fn": "DestinationShapeSpell", "cr": e.w.addr[c], "victim": e.w.addr[v], "range": rng,
		"missile": missile, "radius": radius, "impact": e.vt(i), "effect": effect})
	return result.NoError
}
func (e idEnv) AngleShapeSpell(c *creature.Creature, angle, rng int32, i monster.Impact, effect int32) result.Result {
	e.w.rec(map[string]any{"fn": "AngleShapeSpell", "cr": e.w.addr[c], "angle": angle, "range": rng,
		"impact": e.vt(i), "effect": effect})
	return result.NoError
}

// randomCombat sorteia o alvo e o perseguir de c (o AttackDest do mestre).
func (w *idWorld) randomCombat(r *rand.Rand, c *creature.Creature, self *creature.Creature) {
	c.AttackDest, c.Following = 0, r.IntN(4) == 0
	switch r.IntN(4) {
	case 0:
		if o := w.someCreature(r); o != nil {
			c.AttackDest = o.ID
		}
	case 1:
		c.AttackDest = self.ID
	}
	w.write(w.addr[c]+idAttack, append(le32(int32(c.AttackDest)), byte(b01(c.Following))))
}

func (w *idWorld) idStep(r *rand.Rand, where string) {
	t := w.t
	env := idEnv{kbEnv{mnEnv{ldEnv{w.ldWorld}, w.mnWorld}, w.kbWorld}, w}
	var ms []*monster.Monster
	for _, m := range w.monsters {
		if !w.destroyed[m] && m.Creature.Object != world.None {
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		return
	}
	m := ms[r.IntN(len(ms))]
	c, a := m.Creature, w.addr[m.Creature]
	w.randomMonster(r, m)
	// o mestre: nenhum (com ninho), um jogador, um monstro sem mestre ou um ID que não existe
	switch r.IntN(6) {
	case 0, 1, 2:
		m.Master = 0
	case 3:
		m.Master = []uint32{0x7777, creature.FirstNonplayerID + 0x7777}[r.IntN(2)]
	default:
		if o := w.someCreature(r); o != nil && o != c && (o.Type != creature.TypeMonster || w.mons[o].Master == 0) {
			m.Master = o.ID
			w.randomCombat(r, o, c)
			o.SummonedCreatures = r.Int32N(2)
			w.write(w.addr[o]+idSummoned, le32(o.SummonedCreatures))
		}
	}
	if r.IntN(3) == 0 {
		m.Target = 0
	}
	w.writeMonster(m)
	c.LifeEndRound = []uint32{0, 0, 0, w.round, w.round + 5}[r.IntN(5)]
	c.LoggingOut, c.LockToDo = r.IntN(25) == 0, r.IntN(25) == 0
	w.write(a+idLifeEnd, le32(int32(c.LifeEndRound)))
	w.write(a+idLogout, []byte{byte(b01(c.LoggingOut))})
	w.write(a+idLockToDo, []byte{byte(b01(c.LockToDo))})
	w.randomCombat(r, c, c)
	for _, nr := range []int{11, skill.NrHitpoints} { // o skill 11 e a vida
		s := c.Skills.Skills[nr]
		s.Act = []int32{0, 5, 40, 200}[r.IntN(4)]
		if nr == skill.NrHitpoints {
			s.Max = 1000
		}
		w.write(w.skAddr[s]+20, append(le32(s.Act), le32(s.Max)...))
	}
	// as criaturas fora do mapa vão para qualquer lugar (às vezes longe ou
	// em outro andar) e os direitos são sorteados
	for _, o := range w.registered {
		if slices.Contains(w.placed, o) {
			continue
		}
		o.Position = world.Point{X: 31995 + r.Int32N(30), Y: 31995 + r.Int32N(30), Z: []int32{7, 7, 6, 8, 9, 10}[r.IntN(6)]}
		w.write(w.addr[o]+tcPos, append(append(le32(o.Position.X), le32(o.Position.Y)...), le32(o.Position.Z)...))
	}
	w.rights = map[string]bool{}
	for _, o := range w.registered {
		if r.IntN(4) == 0 {
			w.rights[fmt.Sprintf("%d:74", o.ID)] = true
		}
	}
	// a busca: criaturas da área e as de fora do mapa (às vezes uma que não existe)
	w.near = nil
	for _, o := range w.registered {
		if !slices.Contains(w.placed, o) && r.IntN(2) == 0 {
			w.near = append(w.near, o.ID)
		}
	}
	for _, o := range w.placed {
		if o != c && r.IntN(2) == 0 {
			w.near = append(w.near, o.ID)
		}
	}
	if r.IntN(15) == 0 {
		w.near = append(w.near, 0x6666)
	}
	w.attack, w.talkSeq, w.toDoGo, w.computeSeq, w.flight = nil, nil, nil, nil, nil
	for k := 0; k < 30; k++ {
		fail := func() int32 {
			if r.IntN(12) == 0 {
				return []int32{49, 3, 14}[r.IntN(3)]
			}
			return 0
		}
		w.attack = append(w.attack, fail())
		w.talkSeq = append(w.talkSeq, fail())
		w.toDoGo = append(w.toDoGo, fail())
		w.computeSeq = append(w.computeSeq, r.Int32N(200)-20)
		w.flight = append(w.flight, [4]int32{int32(r.IntN(2)), kbX0 + r.Int32N(kbN), kbY0 + r.Int32N(kbN), 7})
	}
	w.homeSeq = nil
	for k := 0; k < 300; k++ {
		w.homeSeq = append(w.homeSeq, []int32{1, 1, 1, 0}[r.IntN(4)])
	}
	w.moveSeq = nil
	w.pushAt()
	o := call(t, w.emu, "_ZN8TMonster12IdleStimulusEv", a)
	res := m.IdleStimulus(env)
	if res != result.NoError {
		if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
			t.Fatalf("%s IdleStimulus: Go lançou %d, original %v", where, res, o.Thrown)
		}
		o.Thrown = nil
	}
	w.ldSame(where+" IdleStimulus", o, nil)
	for _, x := range ms {
		w.compareMonster(where, x)
	}
}

func TestMonsterIdleAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 200
	if testing.Short() {
		worlds, ops = 2, 80
	}
	inShards(t, 2, worlds, 6101, 89, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newIdWorld(t, emu, r)
			if err := emu.WriteGlobalU32("RoundNr", w.round); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < ops; i++ {
				w.idStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
