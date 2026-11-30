package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As formas do magic.c (fatia 3): ActorShapeSpell, VictimShapeSpell,
// OriginShapeSpell, DestinationShapeSpell, CircleShapeSpell,
// AngleShapeSpell, MassCombat, AngleCombat e Combat, no mundo dos impactos,
// com a tabela dos círculos sorteada nos dois lados e um impacto de
// verdade construído no original.

const (
	mgCircles    = 0x081c0780 // os anéis: 32 dx, 32 dy e a contagem (260 bytes cada)
	mgCircleSize = 260
)

type shWorld struct{ *ipWorld }

func newShWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *shWorld {
	t.Helper()
	return newShWorldSkip(t, emu, r, nil)
}

// newShWorldSkip é newShWorld sem os stubs de skip.
func newShWorldSkip(t *testing.T, emu *emuclient.Client, r *rand.Rand, skip map[string]bool) *shWorld {
	t.Helper()
	w := &shWorld{newIpWorldSkip(t, emu, r, skip)}
	for ring := 0; ring < spell.NumCircles; ring++ {
		c := &w.magic.Circles[ring]
		c.Count = int32(r.IntN(min(8*ring+1, 32) + 1))
		if ring == 0 {
			c.Count = 1
		}
		for i := int32(0); i < c.Count; i++ {
			c.X[i], c.Y[i] = r.Int32N(int32(2*ring+1))-int32(ring), r.Int32N(int32(2*ring+1))-int32(ring)
		}
		b := make([]byte, 0, mgCircleSize)
		for _, v := range c.X {
			b = append(b, le32(v)...)
		}
		for _, v := range c.Y {
			b = append(b, le32(v)...)
		}
		b = append(b, le32(c.Count)...)
		w.write(mgCircles+uint32(ring*mgCircleSize), b)
	}
	return w
}

// O ShapeEnv do teste: IsProtectionZone, ThrowPossible, MapContainerAt,
// ObjectCoordinates, Missile e GraphicalEffect vêm do mundo do ataque.

// impact constrói um impacto sorteado nos dois lados (dano, cura, campo ou
// velocidade).
func (w *shWorld) impact(r *rand.Rand, actor *creature.Creature, where string) (spell.Impact, string) {
	t := w.t
	var o emuclient.Result
	var imp spell.Impact
	var name string
	switch r.IntN(5) {
	case 0, 1:
		kind, power := []int32{1, 2, 4}[r.IntN(3)], r.Int32N(100)
		def := r.IntN(2) == 0
		o = call(t, w.emu, "_ZN13TDamageImpactC1EP9TCreatureiib", w.impactAddr, w.addr[actor], kind, power, b01(def))
		imp, name = w.magic.NewDamageImpact(actor, kind, power, def, w.races, w), fmt.Sprintf("dano(%d,%d,%v)", kind, power, def)
	case 2:
		power := r.Int32N(50)
		o = call(t, w.emu, "_ZN14THealingImpactC1EP9TCreaturei", w.impactAddr, w.addr[actor], power)
		imp, name = w.magic.NewHealingImpact(actor, power), fmt.Sprintf("cura(%d)", power)
	case 3:
		ft := 1 + r.Int32N(4)
		o = call(t, w.emu, "_ZN12TFieldImpactC1EP9TCreaturei", w.impactAddr, w.addr[actor], ft)
		imp, name = w.magic.NewFieldImpact(actor, ft, w), fmt.Sprintf("campo(%d)", ft)
	default:
		pct, dur := []int32{-50, 30}[r.IntN(2)], r.Int32N(60)
		o = call(t, w.emu, "_ZN12TSpeedImpactC1EP9TCreatureii", w.impactAddr, w.addr[actor], pct, dur)
		imp, name = w.magic.NewSpeedImpact(actor, pct, dur, w.races, w), fmt.Sprintf("velocidade(%d,%d)", pct, dur)
	}
	w.same(where+" impacto", o)
	return imp, name
}

func (w *shWorld) shStep(r *rand.Rand, where string) {
	t := w.t
	actor := w.registered[r.IntN(len(w.registered))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	w.worldType = []int32{0, 1, 2, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	actor.Direction = []int32{0, 1, 2, 3, 0, 1, 2, 3, 4}[r.IntN(9)]
	actor.SecureMode = uint8(r.IntN(2))
	if r.IntN(2) == 0 {
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(9)-4, actor.Position.Y+r.Int32N(9)-4
	}
	victim.Position.Z = []int32{7, 7, 7, 6}[r.IntN(4)]
	for _, q := range w.registered {
		w.peaceful[q] = r.IntN(2) == 0
	}
	w.writeCombat(actor)
	w.fields(actor)
	w.fields(victim)
	w.setSkill(actor, 3, []int32{0, 50, 500}[r.IntN(3)], 1000) // a mana
	w.setSkill(actor, 22, 100, 200)                            // a alma
	// as zonas de proteção do stub: as do mapa, e às vezes uma a mais
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			k := fmt.Sprintf("%d,%d,7", x, y)
			w.pz[k] = w.st.IsProtectionZone(x, y, 7) || r.IntN(40) == 0
		}
	}
	w.damageSeqFor(r)
	w.fieldSeq = []int32{0, 0, 0, 0}
	w.pushAt()
	imp, iname := w.impact(r, actor, where)
	effect, missile := []int32{0, 0, 3}[r.IntN(3)], []int32{0, 0, 5}[r.IntN(3)]
	rng, radius := []int32{0, 1, 3, 7, 20}[r.IntN(5)], r.Int32N(spell.NumCircles)
	var va any = w.addr[victim]
	gv := victim
	if r.IntN(10) == 0 {
		va, gv = int32(0), nil
	}
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	var o emuclient.Result
	res := result.NoError
	ia := w.impactAddr
	switch r.IntN(9) {
	case 0:
		where += fmt.Sprintf(" ActorShapeSpell(%s, %d)", iname, effect)
		o = call(t, w.emu, "_Z15ActorShapeSpellP9TCreatureP7TImpacti", aa, ia, effect)
		res = w.magic.ActorShapeSpell(ga, imp, effect, w)
	case 1:
		where += fmt.Sprintf(" VictimShapeSpell(%v → %v, %d, %d, %s, %d)", actor.Position, victim.Position, rng, missile, iname, effect)
		o = call(t, w.emu, "_Z16VictimShapeSpellP9TCreatureS0_iiP7TImpacti", aa, va, rng, missile, ia, effect)
		res = w.magic.VictimShapeSpell(ga, gv, rng, missile, imp, effect, w)
	case 2:
		where += fmt.Sprintf(" OriginShapeSpell(%v, %d, %s, %d)", actor.Position, radius, iname, effect)
		o = call(t, w.emu, "_Z16OriginShapeSpellP9TCreatureiP7TImpacti", aa, radius, ia, effect)
		res = w.magic.OriginShapeSpell(ga, radius, imp, effect, w)
	case 3:
		where += fmt.Sprintf(" DestinationShapeSpell(%v → %v, %d, %d, %d, %s)", actor.Position, victim.Position, rng, missile, radius, iname)
		o = call(t, w.emu, "_Z21DestinationShapeSpellP9TCreatureS0_iiiP7TImpacti", aa, va, rng, missile, radius, ia, effect)
		res = w.magic.DestinationShapeSpell(ga, gv, rng, missile, radius, imp, effect, w)
	case 4:
		x, y, z := actor.Position.X+r.Int32N(11)-5, actor.Position.Y+r.Int32N(11)-5, []int32{7, 7, 7, 6}[r.IntN(4)]
		where += fmt.Sprintf(" CircleShapeSpell(%v → %d,%d,%d, %d, %d, %d, %s)", actor.Position, x, y, z, rng, missile, radius, iname)
		o = call(t, w.emu, "_Z16CircleShapeSpellP9TCreatureiiiiiiP7TImpacti", aa, x, y, z, rng, missile, radius, ia, effect)
		res = w.magic.CircleShapeSpell(ga, x, y, z, rng, missile, radius, imp, effect, w)
	case 5:
		angle := []int32{0, 30, 45, 90, 135}[r.IntN(5)]
		where += fmt.Sprintf(" AngleShapeSpell(%v dir %d, %d, %d, %s)", actor.Position, actor.Direction, angle, rng, iname)
		o = call(t, w.emu, "_Z15AngleShapeSpellP9TCreatureiiP7TImpacti", aa, angle, min(rng, 7), ia, effect)
		res = w.magic.AngleShapeSpell(ga, angle, min(rng, 7), imp, effect, w)
	default:
		mana, soul, power := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)], r.Int32N(100)
		kind := uint16([]int{1, 2, 4}[r.IntN(3)])
		target := w.shTarget(r, actor, victim)
		tb := emuclient.Bytes(le32(int32(target)))
		switch r.IntN(3) {
		case 0:
			where += fmt.Sprintf(" MassCombat(%v → %d, %d,%d,%d, %d, %d, %d, %d)", actor.Position, target, mana, soul, power, effect, radius, kind, missile)
			o = call(t, w.emu, "_Z10MassCombatP9TCreature6Objectiiiiiti", aa, tb, mana, soul, power, effect, radius, int32(kind), missile)
			res = w.magic.MassCombat(ga, target, mana, soul, power, effect, radius, kind, missile, w.races, w)
		case 1:
			angle := []int32{0, 0, 45, 90}[r.IntN(4)]
			where += fmt.Sprintf(" AngleCombat(%v dir %d, %d,%d,%d, %d, %d, %d, %d)", actor.Position, actor.Direction, mana, soul, power, effect, min(rng, 7), angle, kind)
			o = call(t, w.emu, "_Z11AngleCombatP9TCreatureiiiiiit", aa, mana, soul, power, effect, min(rng, 7), angle, int32(kind))
			res = w.magic.AngleCombat(ga, mana, soul, power, effect, min(rng, 7), angle, kind, w.races, w)
		default:
			where += fmt.Sprintf(" Combat(%v → %d, %d,%d,%d, %d, %d, %d)", actor.Position, target, mana, soul, power, effect, missile, kind)
			o = call(t, w.emu, "_Z6CombatP9TCreature6Objectiiiiit", aa, tb, mana, soul, power, effect, missile, int32(kind))
			res = w.magic.Combat(ga, target, mana, soul, power, effect, missile, kind, w.races, w)
		}
	}
	w.sameAt(where, res, o, actor, victim)
	w.compareImpactSkills(where, victim)
	w.compareImpactSkills(where+" ator", actor)
}

// shTarget sorteia o alvo de uma runa: o objeto da vítima, um objeto de
// criatura, o chão perto, ou um que não existe.
func (w *shWorld) shTarget(r *rand.Rand, actor, victim *creature.Creature) world.Object {
	switch r.IntN(6) {
	case 0:
		return world.Object(9999999)
	case 1, 2:
		f := w.crObjs[r.IntN(len(w.crObjs))]
		return w.st.FirstObject(f[0], f[1], 7)
	case 3:
		return victim.Object
	}
	return w.st.FirstObject(actor.Position.X+r.Int32N(7)-3, actor.Position.Y+r.Int32N(7)-3, 7)
}

func TestMagicShapesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 421, 422, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newShWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.shStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
