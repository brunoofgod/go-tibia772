package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As magias de mudar do magic.c (fatia 6b): CreatureIllusion,
// ObjectIllusion, ChangeData, EnchantObject, Convince e Challenge, no mundo
// de curar, com ConvinceMonster, ChallengeMonster, Change e o corpo como
// stubs, e as raças (as roupas, sem ilusão, sem convencer) e os objetos nas
// mãos (recipiente, chave, porta, pilha, runa, disfarce) dos dois lados.

const (
	chVial, chKey, chDoor, chRune, chTrap = 287, 288, 289, 290, 291
	rdNoIllusion                          = rdFlags + 6
	rdNoConvince                          = rdFlags + 7
)

type mcWorld struct {
	*hlWorld
	hands                     []world.Object
	convinceSeq, challengeSeq []int32
}

func newMcWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mcWorld {
	t.Helper()
	w := &mcWorld{hlWorld: newHlWorld(t, emu, r)}
	for _, fn := range []string{"_Z15ConvinceMonsterP9TCreatureS0_", "_Z16ChallengeMonsterP9TCreatureS0_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// os objetos que vão para as mãos, num canto, e as portas no chão
	for k, tp := range []int32{chVial, chKey, chDoor, chRune, chTrap, 269, 264, 263, 285} {
		x, y := int32(32002), 32001+int32(k)
		w.putType(w.st.MapContainer(x, y, 7), tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.hands = append(w.hands, obj)
	}
	for k := 0; k < 25; k++ {
		w.putType(w.st.MapContainer(32003+r.Int32N(15), 32003+r.Int32N(15), 7), chDoor)
	}
	// as roupas das raças e as que não aceitam ilusão nem convencer
	for race := int32(1); race <= 40; race++ {
		d := &w.races.Data[race]
		d.Outfit = creature.Outfit{ID: 1 + r.Int32N(200), Colors: [4]byte{byte(r.IntN(100)), 2, 3, 4}}
		d.NoIllusion, d.NoConvince = r.IntN(4) == 0, r.IntN(4) == 0
		b := make([]byte, 8)
		binary.LittleEndian.PutUint32(b, uint32(d.Outfit.ID))
		copy(b[4:], d.Outfit.Colors[:])
		base := raceData + uint32(race)*rdSize
		w.write(base+rdOutfit, b)
		w.write(base+rdNoIllusion, []byte{byte(b01(d.NoIllusion)), byte(b01(d.NoConvince))})
	}
	hlQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := hlQM()
		m["ConvinceMonsterSeq"], m["ChallengeMonsterSeq"] = append([]int32{}, w.convinceSeq...), append([]int32{}, w.challengeSeq...)
		return m
	}
	return w
}

// O ChangeEnv do teste.
func (w *mcWorld) ObjectName(obj world.Object) string { return w.info.Name(obj) }
func (w *mcWorld) ConvinceMonster(actor, target *creature.Creature) result.Result {
	w.rec(map[string]any{"fn": "ConvinceMonster", "cr": w.addr[actor], "target": w.addr[target]})
	return result.Result(popInt(&w.convinceSeq))
}
func (w *mcWorld) ChallengeMonster(actor, target *creature.Creature) result.Result {
	w.rec(map[string]any{"fn": "ChallengeMonster", "cr": w.addr[actor], "target": w.addr[target]})
	return result.Result(popInt(&w.challengeSeq))
}

func (w *mcWorld) mcStep(r *rand.Rand, where string) {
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
	w.rights[fmt.Sprintf("%d:%d", actor.ID, 76)] = r.IntN(4) != 0
	actor.SummonedCreatures = r.Int32N(4)
	w.write(w.addr[actor]+cvSummoned, le32(actor.SummonedCreatures))
	w.body = map[string]world.Object{}
	for _, pos := range []int32{5, 6} {
		if r.IntN(2) == 0 {
			w.body[fmt.Sprintf("%d:%d", actor.ID, pos)] = w.hands[r.IntN(len(w.hands))]
		}
	}
	for _, c := range w.registered {
		w.peaceful[c] = r.IntN(2) == 0
		hlOutfit(r, c)
		w.setTimerSkill(c, 16, []int32{0, 0, 0, 1}[r.IntN(4)], []int32{0, 0, 1}[r.IntN(3)], r.Int32N(3))
		w.fields(c)
	}
	w.writeCombat(actor)
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000) // a mana
	w.setSkill(actor, 22, 100, 200)                                  // a alma
	w.convinceSeq = []int32{[]int32{0, 0, 0, 56}[r.IntN(4)]}
	w.challengeSeq = nil
	for i := 0; i < 6; i++ {
		w.challengeSeq = append(w.challengeSeq, []int32{0, 0, 0, 0, 0, 43}[r.IntN(6)])
	}
	w.changeSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.changeTypeSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	mana, soul, duration := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)], r.Int32N(100)
	var o emuclient.Result
	var res result.Result
	switch r.IntN(7) {
	case 0:
		name := pick(r, "human", "RAT", "Orc Spearman", "dragon", "demon")
		where += fmt.Sprintf(" CreatureIllusion(%d,%d, %q, %d)", mana, soul, deref(name), duration)
		var nm any = int32(0)
		if name != nil {
			nm = emuclient.Str(*name)
		}
		o = call(t, w.emu, "_Z16CreatureIllusionP9TCreatureiiPci", aa, mana, soul, nm, duration)
		res = w.magic.CreatureIllusion(ga, mana, soul, name, duration, w.races, w)
	case 1:
		obj := w.hands[r.IntN(len(w.hands))]
		switch r.IntN(4) {
		case 0:
			obj = victim.Object
		case 1:
			obj = world.Object(9999999)
		}
		where += fmt.Sprintf(" ObjectIllusion(%d,%d, %d, %d)", mana, soul, obj, duration)
		o = call(t, w.emu, "_Z14ObjectIllusionP9TCreatureii6Objecti", aa, mana, soul, emuclient.Bytes(le32(int32(obj))), duration)
		res = w.magic.ObjectIllusion(ga, mana, soul, obj, duration, w)
	case 2:
		p := pick(r, "0", "1", "5", "99", "100", "101", "-3", "abc", "7")
		where += fmt.Sprintf(" ChangeData(%q, mãos %v)", deref(p), w.body)
		var pa any = int32(0)
		if p != nil {
			pa = emuclient.Str(*p)
		}
		o = call(t, w.emu, "_Z10ChangeDataP9TCreaturePc", aa, pa)
		res = w.magic.ChangeData(ga, p, w)
	case 3:
		from, to := []int32{264, 263, 287, 269}[r.IntN(4)], []int32{290, 288}[r.IntN(2)]
		where += fmt.Sprintf(" EnchantObject(%d,%d, %d → %d, mãos %v)", mana, soul, from, to, w.body)
		o = call(t, w.emu, "_Z13EnchantObjectP9TCreatureii10ObjectTypeS1_", aa, mana, soul, emuclient.Bytes(le32(from)),
			emuclient.Bytes(le32(to)))
		res = w.magic.EnchantObject(ga, mana, soul, w.cat.Type(from), w.cat.Type(to), w)
	case 4:
		if ga == nil {
			return // Convince não confere o ator
		}
		where += fmt.Sprintf(" Convince(%s tipo %d → %s tipo %d)", actor.Name, actor.Type, victim.Name, victim.Type)
		o = call(t, w.emu, "_Z8ConvinceP9TCreatureS0_", aa, w.addr[victim])
		res = w.magic.Convince(ga, victim, w.races, w)
	default:
		radius := r.Int32N(10)
		where += fmt.Sprintf(" Challenge(%v, %d,%d, %d)", actor.Position, mana, soul, radius)
		o = call(t, w.emu, "_Z9ChallengeP9TCreatureiii", aa, mana, soul, radius)
		res = w.magic.Challenge(ga, mana, soul, radius, w)
	}
	w.sameAt(where, res, o, actor, victim)
	for _, c := range w.registered {
		w.compareCreature(where+" "+c.Name, c)
		w.compareSkillList(where+" "+c.Name, c, skill.NrMana, 16)
	}
}

func TestMagicChangesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 471, 472, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMcWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.mcStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
