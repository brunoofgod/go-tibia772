package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As magias de curar do magic.c (fatia 6a): Heal, MassHeal, HealFriend,
// RefreshMana, MagicGoStrength, Shielding, NegatePoison, Enlight,
// Invisibility e CancelInvisibility, no mundo de criar, com
// NotifyAllCreatures como stub e as roupas (visíveis, invisíveis,
// disfarces), os skills (vida, paralisia, luz, invisibilidade) e os amuletos
// da ilusão no corpo sorteados dos dois lados.

const hlAmulet = 271 // o amuleto da ilusão (SKILLBOOST do skill 16 no pescoço)

type hlWorld struct {
	*cvWorld
	amulets []world.Object
}

func newHlWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *hlWorld {
	t.Helper()
	w := &hlWorld{cvWorld: newCvWorld(t, emu, r)}
	if err := emu.Stub("_Z18NotifyAllCreatures6ObjectiS_"); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 3; k++ { // os amuletos, no chão de um canto
		con := w.st.MapContainer(32001, 32001+int32(k), 7)
		w.putType(con, hlAmulet)
		obj := w.st.FirstObject(32001, 32001+int32(k), 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.amulets = append(w.amulets, obj)
	}
	return w
}

// hlOutfit sorteia a roupa de c: visível, invisível ou um disfarce (a
// união: o tipo nos dois primeiros bytes das cores).
func hlOutfit(r *rand.Rand, c *creature.Creature) {
	switch r.IntN(3) {
	case 0:
		c.Outfit = creature.Outfit{ID: 1 + r.Int32N(300), Colors: [4]byte{1, 2, 3, 4}}
	case 1:
		c.Outfit = creature.Outfit{}
	default:
		tp := uint16(200 + r.IntN(50))
		c.Outfit = creature.Outfit{ObjectType: tp, Colors: [4]byte{byte(tp), byte(tp >> 8)}}
	}
}

func (w *hlWorld) hlStep(r *rand.Rand, where string) {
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
	w.worldType = []int32{0, 1, 2, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	if r.IntN(2) == 0 {
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(17)-8, actor.Position.Y+r.Int32N(13)-6
	}
	victim.Position.Z = []int32{7, 7, 7, 6}[r.IntN(4)]
	w.body = map[string]world.Object{}
	for _, c := range w.registered {
		w.peaceful[c] = r.IntN(2) == 0
		hlOutfit(r, c)
		w.setTimerSkill(c, skill.NrHitpoints, 0, []int32{0, 1, 50, 300}[r.IntN(4)], 0)
		w.setTimerSkill(c, skill.NrGoStrength, []int32{0, 0, -30, 20}[r.IntN(4)], 200, r.Int32N(3))
		w.setTimerSkill(c, 15, 0, r.Int32N(3), r.Int32N(4)) // a luz
		w.setTimerSkill(c, 16, []int32{0, 0, 0, 1}[r.IntN(4)], []int32{0, 0, 1}[r.IntN(3)], r.Int32N(3))
		w.setTimerSkill(c, 17, 0, r.Int32N(5), r.Int32N(4)) // o veneno
		if r.IntN(3) == 0 {
			w.body[fmt.Sprintf("%d:%d", c.ID, []int32{2, 2, 9}[r.IntN(3)])] = w.amulets[r.IntN(len(w.amulets))]
		}
		w.fields(c)
	}
	w.writeCombat(actor)
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000) // a mana
	w.setSkill(actor, 22, 100, 200)                                  // a alma
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			k := fmt.Sprintf("%d,%d,7", x, y)
			w.pz[k] = w.st.IsProtectionZone(x, y, 7) || r.IntN(15) == 0
		}
	}
	w.deleteSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.ident = nil
	op := r.IntN(10)
	var name *string
	if op == 2 {
		s := []string{"Friend", "x"}[r.IntN(2)]
		name = &s
		if r.IntN(8) == 0 {
			name = nil
		}
		switch r.IntN(6) {
		case 0:
			w.ident = [][2]any{{int32(-1), nil}}
		case 1:
			w.ident = [][2]any{{int32(-2), victim}}
		default:
			w.ident = [][2]any{{int32(0), victim}}
		}
	}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	var va any = w.addr[victim]
	gv := victim
	if r.IntN(25) == 0 {
		va, gv = int32(0), nil
	}
	mana, soul := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)]
	amount, radius, duration := []int32{0, 30, 200, -20}[r.IntN(4)], r.Int32N(10), r.Int32N(100)
	target := w.shTarget(r, actor, victim)
	tb := emuclient.Bytes(le32(int32(target)))
	var o emuclient.Result
	var res result.Result
	switch op {
	case 0:
		where += fmt.Sprintf(" Heal(%d,%d, %d)", mana, soul, amount)
		o = call(t, w.emu, "_Z4HealP9TCreatureiii", aa, mana, soul, amount)
		res = w.magic.Heal(ga, mana, soul, amount, w)
	case 1:
		where += fmt.Sprintf(" MassHeal(%v → %d, %d,%d, %d, %d)", actor.Position, target, mana, soul, amount, radius)
		o = call(t, w.emu, "_Z8MassHealP9TCreature6Objectiiii", aa, tb, mana, soul, amount, radius)
		res = w.magic.MassHeal(ga, target, mana, soul, amount, radius, w)
	case 2:
		var nm any = int32(0)
		if name != nil {
			nm = emuclient.Str(*name)
		}
		where += fmt.Sprintf(" HealFriend(%q, %v → %v, %d,%d, %d)", deref(name), actor.Position, victim.Position, mana, soul, amount)
		o = call(t, w.emu, "_Z10HealFriendP9TCreaturePciii", aa, nm, mana, soul, amount)
		res = w.magic.HealFriend(ga, name, mana, soul, amount, w)
	case 3:
		where += fmt.Sprintf(" RefreshMana(%d,%d, %d)", mana, soul, amount)
		o = call(t, w.emu, "_Z11RefreshManaP9TCreatureiii", aa, mana, soul, amount)
		res = w.magic.RefreshMana(ga, mana, soul, amount, w)
	case 4:
		pct := []int32{-150, -100, -40, 0, 30, 70}[r.IntN(6)]
		where += fmt.Sprintf(" MagicGoStrength(%d,%d, %d, %d)", mana, soul, pct, duration)
		o = call(t, w.emu, "_Z15MagicGoStrengthP9TCreatureS0_iiii", aa, va, mana, soul, pct, duration)
		res = w.magic.MagicGoStrength(ga, gv, mana, soul, pct, duration, w.races, w)
	case 5:
		where += fmt.Sprintf(" Shielding(%d,%d, %d)", mana, soul, duration)
		o = call(t, w.emu, "_Z9ShieldingP9TCreatureiii", aa, mana, soul, duration)
		res = w.magic.Shielding(ga, mana, soul, duration, w)
	case 6:
		where += fmt.Sprintf(" NegatePoison(%d,%d)", mana, soul)
		o = call(t, w.emu, "_Z12NegatePoisonP9TCreatureiiS0_", aa, mana, soul, va)
		res = w.magic.NegatePoison(ga, mana, soul, gv, w)
	case 7:
		level := 1 + r.Int32N(4)
		where += fmt.Sprintf(" Enlight(%d,%d, %d, %d)", mana, soul, level, duration)
		o = call(t, w.emu, "_Z7EnlightP9TCreatureiiii", aa, mana, soul, level, duration)
		res = w.magic.Enlight(ga, mana, soul, level, duration, w)
	case 8:
		where += fmt.Sprintf(" Invisibility(%d,%d, %d)", mana, soul, duration)
		o = call(t, w.emu, "_Z12InvisibilityP9TCreatureiii", aa, mana, soul, duration)
		res = w.magic.Invisibility(ga, mana, soul, duration, w)
	default:
		where += fmt.Sprintf(" CancelInvisibility(%v → %d, %d,%d, %d)", actor.Position, target, mana, soul, radius)
		o = call(t, w.emu, "_Z18CancelInvisibilityP9TCreature6Objectiii", aa, tb, mana, soul, radius)
		res = w.magic.CancelInvisibility(ga, target, mana, soul, radius, w)
	}
	w.sameAt(where, res, o, actor, victim)
	for _, c := range w.registered {
		w.compareCreature(where+" "+c.Name, c)
		w.compareSkillList(where+" "+c.Name, c, skill.NrHitpoints, skill.NrMana, skill.NrGoStrength, 15, 16, 17, 21)
	}
}

func TestMagicHealsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 461, 462, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newHlWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.hlStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
