package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os impactos do magic.c (fatia 2): os construtores e o handleField,
// handleCreature e isAggressive de cada TImpact, no mundo das verificações,
// com GetDefendDamage de verdade e o dano, os campos, os monstros e as raças
// sem paralisia como stubs.

type ipWorld struct {
	*mgWorld
	fieldSeq   []int32
	monsterSeq []int32
	impactAddr uint32
}

func newIpWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ipWorld {
	t.Helper()
	return newIpWorldSkip(t, emu, r, nil)
}

// newIpWorldSkip é newIpWorld sem os stubs de skip.
func newIpWorldSkip(t *testing.T, emu *emuclient.Client, r *rand.Rand, skip map[string]bool) *ipWorld {
	t.Helper()
	w := &ipWorld{mgWorld: newMgWorld(t, emu, r)}
	for _, fn := range []string{"_Z11CreateFieldiiiimb", "_Z13CreateMonsteriiiiimb"} {
		if skip[fn] {
			continue
		}
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	a, err := emu.Alloc(0x20, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.impactAddr = a
	w.info.Rand = w.rnd // o rand() do SearchSummonField
	mgQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := mgQM()
		m["CreateFieldSeq"], m["CreateMonsterSeq"] = append([]int32{}, w.fieldSeq...),
			append([]int32{}, w.monsterSeq...)
		return m
	}
	return w
}

// O ImpactEnv do teste.
func (w *ipWorld) CreateField(x, y, z, fieldType int32, owner uint32, peaceful bool) result.Result {
	w.rec(map[string]any{"fn": "CreateField", "x": x, "y": y, "z": z, "type": fieldType, "owner": owner,
		"peaceful": b01(peaceful)})
	return result.Result(popInt(&w.fieldSeq))
}
func (w *ipWorld) SearchSummonField(x, y, z *int32, maxDist int32) bool {
	return w.info.SearchSummonField(x, y, z, maxDist)
}

// CreateMonster: o stub do original devolve o monstro (o próximo de
// CreateMonsterSeq) e não lança.
func (w *ipWorld) CreateMonster(race, x, y, z, home int32, master uint32, showEffect bool) result.Result {
	w.rec(map[string]any{"fn": "CreateMonster", "race": race, "x": x, "y": y, "z": z, "home": home, "master": master,
		"flag": b01(showEffect)})
	return result.NoError
}

// setTimerSkill escreve DAct, MDAct, Act, Max e o temporizador de um skill
// de c dos dois lados.
func (w *ipWorld) setTimerSkill(c *creature.Creature, nr int, mdact, act, cycle int32) {
	s := c.Skills.Skills[nr]
	s.MDAct, s.Act, s.Max, s.Cycle = mdact, act, 1000, cycle
	a := w.skAddr[s]
	w.write(a+8, le32(mdact))
	w.write(a+20, append(le32(act), le32(1000)...))
	w.write(a+52, le32(cycle))
}

// compareImpactSkills confere os skills que os impactos mudam.
func (w *ipWorld) compareImpactSkills(where string, c *creature.Creature) {
	w.compareSkillList(where, c, skill.NrHitpoints, skill.NrGoStrength, 6, 7, 8, 9, 10, 11, 16, 20)
}

// compareSkillList confere os skills nrs de c.
func (w *ipWorld) compareSkillList(where string, c *creature.Creature, nrs ...int) {
	for _, nr := range nrs {
		s := c.Skills.Skills[nr]
		b, err := w.emu.Read(w.skAddr[s], 0x48)
		if err != nil {
			w.t.Fatal(err)
		}
		u := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
		g := [6]int32{u(8), u(20), u(52), u(56), u(60), u(64)}
		e := [6]int32{s.MDAct, s.Act, s.Cycle, s.MaxCycle, s.Count, s.MaxCount}
		if g != e {
			w.t.Fatalf("%s: skill %d de %s Go %v, original %v (MDAct Act Cycle MaxCycle Count MaxCount)", where, nr, c.Name, e, g)
		}
	}
}

// impactWords confere os campos do impacto construído (depois do vptr).
func (w *ipWorld) impactWords(where string, want ...uint32) {
	b, err := w.emu.Read(w.impactAddr+4, 4*len(want))
	if err != nil {
		w.t.Fatal(err)
	}
	for i, v := range want {
		if g := binary.LittleEndian.Uint32(b[4*i:]); g != v {
			w.t.Fatalf("%s: campo %d do impacto Go %d, original %d", where, i, int32(v), int32(g))
		}
	}
}

func (w *ipWorld) ipStep(r *rand.Rand, where string) {
	t := w.t
	actor := w.registered[r.IntN(len(w.registered))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	w.worldType = []int32{0, 1, 1, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []*creature.Creature{actor, victim} {
		w.peaceful[q] = r.IntN(2) == 0
		w.rights[fmt.Sprintf("%d:61", q.ID)] = r.IntN(5) == 0
		if q.Race >= 0 && q.Race <= 12 { // a raça sem paralisia, na RaceData dos dois lados
			np := r.IntN(5) == 0
			w.races.Data[q.Race].NoParalyze = np
			w.write(raceData+uint32(q.Race)*rdSize+rdFlags+13, []byte{byte(b01(np))})
		}
	}
	w.setTimerSkill(victim, skill.NrHitpoints, 0, []int32{0, 1, 50, 300}[r.IntN(4)], 0)
	w.setTimerSkill(victim, skill.NrGoStrength, []int32{0, 0, -30, 20}[r.IntN(4)], []int32{0, 30, 120}[r.IntN(3)], 0)
	for nr := 6; nr <= 11; nr++ {
		w.setTimerSkill(victim, nr, 0, r.Int32N(80), 0)
	}
	w.setTimerSkill(victim, 20, 0, 0, []int32{0, 0, 2, 6}[r.IntN(4)])
	victim.SummonedCreatures = r.Int32N(4)
	victim.Outfit = creature.Outfit{ID: r.Int32N(300), Colors: [4]byte{1, 2, 3, 4}}
	w.fields(victim)
	w.fieldSeq = []int32{[]int32{0, 0, 1, 4}[r.IntN(4)]}
	w.monsterSeq = []int32{0}
	w.damageSeqFor(r)
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(10) == 0 { // sem ator
		aa, ga = int32(0), nil
	}
	if r.IntN(6) == 0 { // o ator é a vítima
		victim = actor
	}
	var va any = w.addr[victim]
	gv := victim
	if r.IntN(15) == 0 {
		va, gv = int32(0), nil
	}
	x, y := victim.Position.X+r.Int32N(3)-1, victim.Position.Y+r.Int32N(3)-1
	var o emuclient.Result
	res, ret, hasRet := result.NoError, uint32(0), false
	c12 := []string{"C1", "C2"}[r.IntN(2)]
	// build constrói o impacto no original; o resultado é conferido depois do
	// construtor do Go (os erros dos dois).
	build := func(class, sig string, args ...any) emuclient.Result {
		return call(t, w.emu, fmt.Sprintf("_ZN%d%s%sEP9TCreature%s", len(class), class, c12, sig),
			append([]any{w.impactAddr}, args...)...)
	}
	method := func(class, fn string) string { return fmt.Sprintf("_ZN%d%s%d%s", len(class), class, len(fn), fn) }
	switch k := r.IntN(10); k {
	case 0: // a base
		switch r.IntN(3) {
		case 0:
			where += " TImpact::handleField"
			o = call(t, w.emu, method("TImpact", "handleField")+"Eiii", w.impactAddr, x, y, int32(7))
			res = (&spell.OutfitImpact{}).HandleField(x, y, 7) // o da base
		case 1:
			where += " TImpact::handleCreature"
			o = call(t, w.emu, method("TImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
			res = (&spell.SummonImpact{}).HandleCreature(gv) // o da base
		default:
			where += " TImpact::isAggressive"
			o = call(t, w.emu, method("TImpact", "isAggressive")+"Ev", w.impactAddr)
			var b spell.Impact = &spell.FieldImpact{}
			ret, hasRet = uint32(b01(b.IsAggressive())), true
			o.EAX &= 0xff
		}
	case 1, 2:
		kind := []int32{1, 1, 2, 4, 0x20}[r.IntN(5)]
		power, def := r.Int32N(200)-20, r.IntN(2) == 0
		where += fmt.Sprintf(" TDamageImpact(%d,%d,%v).handleCreature", kind, power, def)
		ob := build("TDamageImpact", "iib", aa, kind, power, b01(def))
		imp := w.magic.NewDamageImpact(ga, kind, power, def, w.races, w)
		w.same(where+" ctor", ob)
		w.impactWords(where, uint32(w.addr[actor])*uint32(b01(ga != nil)), uint32(kind), uint32(power), uint32(b01(def)))
		o = call(t, w.emu, method("TDamageImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	case 3:
		ft := 1 + r.Int32N(5)
		where += fmt.Sprintf(" TFieldImpact(%d).handleField(%d,%d)", ft, x, y)
		ob := build("TFieldImpact", "i", aa, ft)
		imp := w.magic.NewFieldImpact(ga, ft, w)
		w.same(where+" ctor", ob)
		o = call(t, w.emu, method("TFieldImpact", "handleField")+"Eiii", w.impactAddr, x, y, int32(7))
		res = imp.HandleField(x, y, 7)
	case 4:
		power := r.Int32N(120) - 20
		where += fmt.Sprintf(" THealingImpact(%d)", power)
		ob := build("THealingImpact", "i", aa, power)
		imp := w.magic.NewHealingImpact(ga, power)
		w.same(where+" ctor", ob)
		if r.IntN(4) == 0 {
			where += ".isAggressive"
			o = call(t, w.emu, method("THealingImpact", "isAggressive")+"Ev", w.impactAddr)
			ret, hasRet = uint32(b01(imp.IsAggressive())), true
			o.EAX &= 0xff
			break
		}
		where += ".handleCreature"
		o = call(t, w.emu, method("THealingImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	case 5:
		pct, dur := []int32{-150, -101, -100, -40, 0, 30, 70}[r.IntN(7)], r.Int32N(100)
		where += fmt.Sprintf(" TSpeedImpact(%d,%d).handleCreature", pct, dur)
		ob := build("TSpeedImpact", "ii", aa, pct, dur)
		imp := w.magic.NewSpeedImpact(ga, pct, dur, w.races, w)
		w.same(where+" ctor", ob)
		o = call(t, w.emu, method("TSpeedImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	case 6:
		power, dur := r.Int32N(9), r.Int32N(100)
		where += fmt.Sprintf(" TDrunkenImpact(%d,%d).handleCreature", power, dur)
		ob := build("TDrunkenImpact", "ii", aa, power, dur)
		imp := w.magic.NewDrunkenImpact(ga, power, dur, w.races, w)
		w.same(where+" ctor", ob)
		w.impactWords(where, uint32(w.addr[actor])*uint32(b01(ga != nil)), uint32(imp.Power), uint32(dur))
		o = call(t, w.emu, method("TDrunkenImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	case 7:
		mask, pct, dur := r.Int32N(8), []int32{-150, -101, -100, -40, 0, 30, 70}[r.IntN(7)], r.Int32N(100)
		where += fmt.Sprintf(" TStrengthImpact(%d,%d,%d).handleCreature", mask, pct, dur)
		ob := build("TStrengthImpact", "iii", aa, mask, pct, dur)
		imp := w.magic.NewStrengthImpact(ga, mask, pct, dur, w.races, w)
		w.same(where+" ctor", ob)
		o = call(t, w.emu, method("TStrengthImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	case 8:
		of := creature.Outfit{ID: r.Int32N(300), Colors: [4]byte{byte(r.IntN(9)), 7, 8, 9}}
		dur := r.Int32N(100)
		where += fmt.Sprintf(" TOutfitImpact(%v,%d).handleCreature", of, dur)
		ob := call(t, w.emu, fmt.Sprintf("_ZN13TOutfitImpact%sEP9TCreature7TOutfiti", c12), w.impactAddr, aa,
			of.ID, int32(binary.LittleEndian.Uint32(of.Colors[:])), dur)
		imp := w.magic.NewOutfitImpact(ga, of, dur)
		w.same(where+" ctor", ob)
		o = call(t, w.emu, method("TOutfitImpact", "handleCreature")+"EP9TCreature", w.impactAddr, va)
		res = imp.HandleCreature(gv)
	default:
		race, max := []int32{0, 1, 5, 12, 511, 512}[r.IntN(6)], r.Int32N(4)
		where += fmt.Sprintf(" TSummonImpact(%d,%d).handleField(%d,%d)", race, max, x, y)
		// o IsProtectionZone do original é stub: as zonas do mapa em volta, como o Go as lê
		w.pz = map[string]bool{}
		for px := x - 2; px <= x+2; px++ {
			for py := y - 2; py <= y+2; py++ {
				w.pz[fmt.Sprintf("%d,%d,%d", px, py, 7)] = w.st.IsProtectionZone(px, py, 7)
			}
		}
		w.pushAt()
		ob := build("TSummonImpact", "ii", aa, race, max)
		imp := w.magic.NewSummonImpact(ga, race, max, w)
		w.same(where+" ctor", ob)
		o = call(t, w.emu, method("TSummonImpact", "handleField")+"Eiii", w.impactAddr, x, y, int32(7))
		res = imp.HandleField(x, y, 7)
	}
	if hasRet && ret != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, int32(ret), int32(o.EAX))
	}
	w.sameAt(where, res, o, actor, victim)
	w.compareImpactSkills(where, victim)
}

// damageSeqFor sorteia o resultado do dano (o stub de TCreature::Damage).
func (w *ipWorld) damageSeqFor(r *rand.Rand) {
	w.damage = []any{int32(r.IntN(30))}
	if r.IntN(8) == 0 {
		w.damage[0] = []int32{1}
	}
}

func TestMagicImpactsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 411, 412, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newIpWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.ipStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
