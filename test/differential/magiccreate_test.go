package differential

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As magias de criar do magic.c (fatia 5b): CreateThing, CreateMoney,
// CreateFood, CreateArrows, SummonCreature (as duas), StartMonsterraid,
// RaiseDead, MassRaiseDead e KillAllMonsters, no mundo de mover, com
// CreateAtCreature, CreateMonster, Death e LoadMonsterRaid como stubs, o
// arquivo da invasão no sistema de arquivos falso e as raças (o custo, as
// proibidas, os nomes) dos dois lados.

const (
	cvSummoned    = 0x2c0 // TCreature::SummonedCreatures
	cvMonsterPath = "mon"
	rdSummonCost  = rdInts + 24
	rdNoSummon    = rdFlags + 5
)

type cvWorld struct {
	*mvWorld
	createAtSeq, createAtRet, raidSeq []int32
}

func newCvWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cvWorld {
	t.Helper()
	w := &cvWorld{mvWorld: newMvWorld(t, emu, r)}
	for _, fn := range []string{"_Z16CreateAtCreaturem10ObjectTypem", "_ZN9TCreature5DeathEv", "_Z15LoadMonsterRaidPciPbPiS1_S1_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if err := emu.WriteGlobalBytes("MONSTERPATH", append([]byte(cvMonsterPath), 0)); err != nil {
		t.Fatal(err)
	}
	if err := emu.OS(map[string]any{"files": map[string]string{cvMonsterPath + "/orcs.evt": hex.EncodeToString([]byte("x"))}}); err != nil {
		t.Fatal(err)
	}
	// o custo e as proibidas das raças, dos dois lados
	for race := int32(1); race <= 40; race++ {
		d := &w.races.Data[race]
		d.SummonCost, d.NoSummon = []int32{0, 50, 300}[r.IntN(3)], r.IntN(3) == 0
		w.write(raceData+uint32(race)*rdSize+rdSummonCost, le32(d.SummonCost))
		w.write(raceData+uint32(race)*rdSize+rdNoSummon, []byte{byte(b01(d.NoSummon))})
	}
	mvQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := mvQM()
		m["CreateAtSeq"], m["CreateAtRet"] = append([]int32{}, w.createAtSeq...), append([]int32{}, w.createAtRet...)
		m["LoadMonsterRaidSeq"] = append([]int32{}, w.raidSeq...)
		return m
	}
	return w
}

// O CreateEnv do teste.
func (w *cvWorld) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.rec(map[string]any{"fn": "CreateAtCreature", "id": id, "type": t.ID(), "value": value})
	if r := result.Result(popInt(&w.createAtSeq)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&w.createAtRet)), result.NoError
}
func (w *cvWorld) Death(c *creature.Creature) {
	w.rec(map[string]any{"fn": "CreatureDeath", "cr": w.addr[c]})
}
func (w *cvWorld) MonsterPath() string { return cvMonsterPath }
func (w *cvWorld) FileExists(path string) bool {
	return path == cvMonsterPath+"/orcs.evt"
}

// LoadMonsterRaid: o stub só lança RESULT (o catch de texto não é exercitado).
func (w *cvWorld) LoadMonsterRaid(path string, start uint32) (result.Result, bool) {
	w.rec(map[string]any{"fn": "LoadMonsterRaid", "path": path, "start": int32(start)})
	return result.Result(popInt(&w.raidSeq)), false
}

func pick(r *rand.Rand, xs ...string) *string {
	k := r.IntN(len(xs) + 1)
	if k == len(xs) {
		return nil
	}
	return &xs[k]
}

func (w *cvWorld) cvStep(r *rand.Rand, where string) {
	t := w.t
	var onMap []*creature.Creature
	for _, c := range w.registered {
		if w.st.Exists(c.Object) {
			onMap = append(onMap, c)
		}
	}
	actor := onMap[r.IntN(len(onMap))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	if !w.st.Exists(actor.Object) {
		return
	}
	w.worldType = []int32{0, 1, 2}[r.IntN(3)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	if r.IntN(3) == 0 { // um cadáver que levanta ao lado do ator
		a := actor.Position
		w.putType(w.st.MapContainer(a.X+r.Int32N(3)-1, a.Y+r.Int32N(3)-1, 7), mfField0+8)
	}
	for _, right := range []int32{76, 77, 78} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(4) != 0
	}
	actor.SummonedCreatures = r.Int32N(4)
	w.write(w.addr[actor]+cvSummoned, le32(actor.SummonedCreatures))
	w.writeCombat(actor)
	w.fields(actor)
	w.fields(victim)
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000) // a mana
	w.setSkill(actor, 22, 100, 200)                                  // a alma
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			k := fmt.Sprintf("%d,%d,7", x, y)
			w.pz[k] = w.st.IsProtectionZone(x, y, 7) // o SearchSummonField lê as do mapa
		}
	}
	w.createAtSeq, w.createAtRet = nil, nil
	for i := 0; i < 8; i++ {
		w.createAtSeq = append(w.createAtSeq, []int32{0, 0, 0, 0, 0, 0, 0, 4}[r.IntN(8)])
	}
	w.deleteSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.raidSeq = []int32{[]int32{0, 0, -1, 4}[r.IntN(4)]}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	str := func(s *string) any {
		if s == nil {
			return int32(0)
		}
		return emuclient.Str(*s)
	}
	mana, soul := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)]
	target := w.shTarget(r, actor, victim)
	tb := emuclient.Bytes(le32(int32(target)))
	var o emuclient.Result
	var res result.Result
	switch r.IntN(10) {
	case 0:
		p1 := pick(r, "", "0", "abc", "a boulder", "rune", "coin", "a coin", "275", "285", "50", "99", "100", "99999", "264",
			"269", "263", " 266", "+265", "2147483648")
		p2 := pick(r, "1", "5", "0", "100", "101", "-3", "abc", " 7")
		where += fmt.Sprintf(" CreateThing(%q, %q)", deref(p1), deref(p2))
		o = call(t, w.emu, "_Z11CreateThingP9TCreaturePcS1_", aa, str(p1), str(p2))
		res = w.magic.CreateThing(ga, p1, p2, w)
	case 1:
		p := pick(r, "0", "1", "99", "12345", "1000000", "1000001", "-5", "abc", "2147483648", "10000", "250", "  42x")
		where += fmt.Sprintf(" CreateMoney(%q)", deref(p))
		o = call(t, w.emu, "_Z11CreateMoneyP9TCreaturePc", aa, str(p))
		res = w.magic.CreateMoney(ga, p, w)
	case 2:
		where += fmt.Sprintf(" CreateFood(%d,%d)", mana, soul)
		o = call(t, w.emu, "_Z10CreateFoodP9TCreatureii", aa, mana, soul)
		res = w.magic.CreateFood(ga, mana, soul, w)
	case 3:
		kind, count := r.Int32N(7)-1, r.Int32N(30)
		where += fmt.Sprintf(" CreateArrows(%d,%d, %d, %d)", mana, soul, kind, count)
		o = call(t, w.emu, "_Z12CreateArrowsP9TCreatureiiii", aa, mana, soul, kind, count)
		res = w.magic.CreateArrows(ga, mana, soul, kind, count, w)
	case 4:
		race := []int32{0, 1, 7, 14, 21, 512, -1, 1 + r.Int32N(40), 1 + r.Int32N(40)}[r.IntN(9)]
		god := r.IntN(3) == 0
		where += fmt.Sprintf(" SummonCreature(%d, %d, %v, %d invocações)", mana, race, god, actor.SummonedCreatures)
		o = call(t, w.emu, "_Z14SummonCreatureP9TCreatureiib", aa, mana, race, b01(god))
		res = w.magic.SummonCreature(ga, mana, race, god, w.races, w)
	case 5:
		name := pick(r, "human", "RAT", "Orc Spearman", "dragon", "", "demon ")
		god := r.IntN(3) == 0
		where += fmt.Sprintf(" SummonCreature(%d, %q, %v)", mana, deref(name), god)
		o = call(t, w.emu, "_Z14SummonCreatureP9TCreatureiPcb", aa, mana, str(name), b01(god))
		res = w.magic.SummonCreatureByName(ga, mana, name, god, w.races, w)
	case 6:
		name := pick(r, "Orcs", "orcs", "nope", "")
		where += fmt.Sprintf(" StartMonsterraid(%q)", deref(name))
		o = call(t, w.emu, "_Z16StartMonsterraidP9TCreaturePc", aa, str(name))
		res = w.magic.StartMonsterraid(ga, name, w)
	case 7:
		where += fmt.Sprintf(" RaiseDead(%v → %d, %d,%d)", actor.Position, target, mana, soul)
		o = call(t, w.emu, "_Z9RaiseDeadP9TCreature6Objectii", aa, tb, mana, soul)
		res = w.magic.RaiseDead(ga, target, mana, soul, w)
	case 8:
		radius := r.Int32N(10)
		where += fmt.Sprintf(" MassRaiseDead(%v → %d, %d,%d, %d)", actor.Position, target, mana, soul, radius)
		o = call(t, w.emu, "_Z13MassRaiseDeadP9TCreature6Objectiii", aa, tb, mana, soul, radius)
		res = w.magic.MassRaiseDead(ga, target, mana, soul, radius, w)
	default:
		effect, radius := []int32{0, 3, 13}[r.IntN(3)], r.Int32N(10)
		where += fmt.Sprintf(" KillAllMonsters(%v, %d, %d)", actor.Position, effect, radius)
		o = call(t, w.emu, "_Z15KillAllMonstersP9TCreatureii", aa, effect, radius)
		res = w.magic.KillAllMonsters(ga, effect, radius, w)
	}
	w.sameAt(where, res, o, actor, victim)
	for _, c := range w.registered {
		w.compareImpactSkills(where+" "+c.Name, c)
	}
}

func TestMagicCreatesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 451, 452, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCvWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.cvStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
