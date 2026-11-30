package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os campos do magic.c (fatia 4): CreateField (os três), MassCreateField,
// CreateFieldWall, DeleteField e CleanupField (os dois), no mundo das
// formas, com o CreateField de baixo de verdade, os campos, os cadáveres e
// as pedras no chão, e Create, Delete e BlockLogout como stubs.

// Os tipos da fatia: os oito campos (MAGICFIELD_*), os dois cadáveres e a
// pedra.
const (
	mfField0  = 275
	mfTypes   = 11
	mfRadiusN = 11 // MassCreateField usa os anéis 0 a radius-1
)

type mfWorld struct{ *shWorld }

func newMfWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mfWorld {
	t.Helper()
	w := &mfWorld{newShWorldSkip(t, emu, r, map[string]bool{"_Z11CreateFieldiiiimb": true})}
	if err := emu.Stub("_Z6Create6Object10ObjectTypem"); err != nil {
		t.Fatal(err)
	}
	// os campos, os cadáveres e as pedras em volta de onde os atores ficam
	for k := 0; k < 60; k++ {
		x, y := 32001+r.Int32N(19), 32001+r.Int32N(19)
		w.putType(w.st.MapContainer(x, y, 7), int32(mfField0+r.IntN(mfTypes)))
	}
	ipQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := ipQM()
		m["CreateSeq"], m["CreateRet"] = append([]int32{}, w.createSeq...), append([]int32{}, w.createRet...)
		return m
	}
	return w
}

// O FieldEnv do teste: Create vem do mundo da morte, Delete e BlockLogout
// do mundo do ataque; o CreateField do impacto de campo é o de verdade.
func (w *mfWorld) FieldPossible(x, y, z, fieldType int32) bool {
	return w.info.FieldPossible(x, y, z, fieldType)
}
func (w *mfWorld) CreateField(x, y, z, fieldType int32, owner uint32, peaceful bool) result.Result {
	return w.magic.CreateField(x, y, z, fieldType, owner, peaceful, w)
}
func (w *mfWorld) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return w.tcWorld.Create(con, t, value)
}
func (w *mfWorld) Delete(obj world.Object, count int32) result.Result {
	return w.atWorld.Delete(obj, count)
}

func (w *mfWorld) mfStep(r *rand.Rand, where string) {
	t := w.t
	actor := w.registered[r.IntN(len(w.registered))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	w.worldType = []int32{0, 1, 1, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	actor.Direction = []int32{0, 1, 2, 3, 0, 1, 2, 3, 4}[r.IntN(9)]
	actor.SecureMode = uint8(r.IntN(2))
	if r.IntN(2) == 0 {
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(9)-4, actor.Position.Y+r.Int32N(9)-4
	}
	for _, q := range w.registered {
		w.peaceful[q] = r.IntN(2) == 0
	}
	for _, right := range []int32{67, 80} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(2) == 0
	}
	w.writeCombat(actor)
	w.fields(actor)
	w.fields(victim)
	w.setSkill(actor, 3, []int32{0, 50, 500}[r.IntN(3)], 1000) // a mana
	w.setSkill(actor, 22, 100, 200)                            // a alma
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			k := fmt.Sprintf("%d,%d,7", x, y)
			w.pz[k] = w.st.IsProtectionZone(x, y, 7) || r.IntN(15) == 0
		}
	}
	w.createSeq = make([]int32, 40)
	w.deleteSeq = make([]int32, 40)
	for i := range w.createSeq {
		w.createSeq[i] = []int32{0, 0, 0, 0, 0, 0, 31, 4}[r.IntN(8)]
		w.deleteSeq[i] = []int32{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}[r.IntN(12)]
	}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	mana, soul := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)]
	ft := []int32{1, 2, 3, 4, 5, 1, 2, 3, 4, 5, 0, 6}[r.IntN(12)]
	target := w.shTarget(r, actor, victim)
	tb := emuclient.Bytes(le32(int32(target)))
	var o emuclient.Result
	res := result.NoError
	switch r.IntN(8) {
	case 0:
		where += fmt.Sprintf(" CreateField(%v → %d, %d,%d, %d)", actor.Position, target, mana, soul, ft)
		o = call(t, w.emu, "_Z11CreateFieldP9TCreature6Objectiii", aa, tb, mana, soul, ft)
		res = w.magic.CreateFieldRune(ga, target, mana, soul, ft, w)
	case 1:
		where += fmt.Sprintf(" CreateField(%v dir %d, %d,%d, %d)", actor.Position, actor.Direction, mana, soul, ft)
		o = call(t, w.emu, "_Z11CreateFieldP9TCreatureiii", aa, mana, soul, ft)
		res = w.magic.CreateFieldAhead(ga, mana, soul, ft, w)
	case 2:
		radius := r.Int32N(mfRadiusN)
		where += fmt.Sprintf(" MassCreateField(%v → %d, %d,%d, %d, %d)", actor.Position, target, mana, soul, ft, radius)
		o = call(t, w.emu, "_Z15MassCreateFieldP9TCreature6Objectiiii", aa, tb, mana, soul, ft, radius)
		res = w.magic.MassCreateField(ga, target, mana, soul, ft, radius, w)
	case 3:
		width := r.Int32N(4)
		where += fmt.Sprintf(" CreateFieldWall(%v → %d, %d,%d, %d, %d)", actor.Position, target, mana, soul, ft, width)
		o = call(t, w.emu, "_Z15CreateFieldWallP9TCreature6Objectiiii", aa, tb, mana, soul, ft, width)
		res = w.magic.CreateFieldWall(ga, target, mana, soul, ft, width, w)
	case 4:
		where += fmt.Sprintf(" DeleteField(%v → %d, %d,%d)", actor.Position, target, mana, soul)
		o = call(t, w.emu, "_Z11DeleteFieldP9TCreature6Objectii", aa, tb, mana, soul)
		res = w.magic.DeleteField(ga, target, mana, soul, w)
	case 5:
		where += fmt.Sprintf(" CleanupField(%v → %d, %d,%d)", actor.Position, target, mana, soul)
		o = call(t, w.emu, "_Z12CleanupFieldP9TCreature6Objectii", aa, tb, mana, soul)
		res = w.magic.CleanupField(ga, target, mana, soul, w)
	case 6:
		where += fmt.Sprintf(" CleanupField(%v dir %d)", actor.Position, actor.Direction)
		o = call(t, w.emu, "_Z12CleanupFieldP9TCreature", aa)
		res = w.magic.CleanupFieldAhead(ga, w)
	default:
		x, y := actor.Position.X+r.Int32N(7)-3, actor.Position.Y+r.Int32N(7)-3
		peaceful := r.IntN(2) == 0
		where += fmt.Sprintf(" CreateField(%d,%d,7, %d, %v)", x, y, ft, peaceful)
		o = call(t, w.emu, "_Z11CreateFieldiiiimb", x, y, 7, ft, actor.ID, b01(peaceful))
		res = w.magic.CreateField(x, y, 7, ft, actor.ID, peaceful, w)
	}
	w.sameAt(where, res, o, actor, victim)
	w.compareImpactSkills(where+" ator", actor)
}

func TestMagicFieldsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 431, 432, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMfWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.mfStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
