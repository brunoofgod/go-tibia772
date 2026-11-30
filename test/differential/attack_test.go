package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O ataque de crcombat.c (fatias 2a e 2b): CanToDoAttack, Attack,
// SetAttackDest, CloseAttack e RangeAttack, no mundo do combate, com o
// andar, a fuga, o dano, as magias, os mísseis, a munição que cai e os
// testes dos jogadores como stubs.

const raceArmorOff = 64 // TRaceData: Attack, Defend, Armor, Poison (+76)

type atWorld struct {
	*cbWorld
	pz         map[string]bool // IsProtectionZone: "x,y,z"
	peaceful   map[*creature.Creature]bool
	realProf   map[*creature.Creature]uint8
	flight     [][4]int32
	toDoGo     []int32
	damage     []any // int32 ou []int32{código}
	manaSeq    []int32
	computeSeq []int32
	deleteSeq  []int32
	moveSeq    []int32
	registered []*creature.Creature
	weapons    map[int32][]world.Object // as armas à distância e as munições no chão, por tipo
	// getCreature é o stub de GetCreature(Object) (do mundo das criaturas): objeto → endereço
	getCreature map[string]any
	fieldsAt    [][3]int32            // os campos com peças
	extraQM     func() map[string]any // os dados de mais stubs (de quem estende o mundo)
}

func newAtWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *atWorld {
	t.Helper()
	return newAtWorldSkip(t, emu, r, nil)
}

// newAtWorldSkip é newAtWorld sem os stubs de skip (as funções de verdade).
func newAtWorldSkip(t *testing.T, emu *emuclient.Client, r *rand.Rand, skip map[string]bool) *atWorld {
	t.Helper()
	w := &atWorld{cbWorld: newCBWorldSkip(t, emu, r, skip), pz: map[string]bool{}, peaceful: map[*creature.Creature]bool{},
		realProf: map[*creature.Creature]uint8{}, getCreature: map[string]any{}}
	for _, fn := range []string{"_Z17SearchFlightFieldmmRiS_S_", "_ZN9TCreature6ToDoGoEiiibi", "_ZN9TCreature14AttackStimulusEm",
		"_ZN7TPlayer17GetRealProfessionEv", "_Z16IsProtectionZoneiii", "_Z9CheckManaP9TCreatureiii",
		"_Z13ComputeDamageP9TCreatureiii", "_Z7Missile6ObjectS_i", "_ZN13TDamageImpactC1EP9TCreatureiib",
		"_Z16CircleShapeSpellP9TCreatureiiiiiiP7TImpacti", "_Z6Delete6Objecti", "_Z4Movem6ObjectS_ibS_",
		"_Z15GraphicalEffectiiii",
		"_ZN7TPlayer17IsAttackJustifiedEm", "_ZN9TCreature10IsPeacefulEv", "_ZN9TCreature11BlockLogoutEib",
		"_ZN7TPlayer12RecordAttackEm", "_ZN9TCreature6DamageEPS_ii", "_Z11SendMessageP11TConnectioniPcz"} {
		if skip[fn] {
			continue
		}
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if w.justified == nil {
		w.justified = map[string]bool{}
	}
	// o veneno das raças
	for race := int32(0); race <= 12; race++ {
		d := &w.races.Data[race]
		d.Poison = []int32{0, 0, 1, 2, 9, 40}[r.IntN(6)]
		w.write(raceData+uint32(race)*rdSize+raceArmorOff+12, le32(d.Poison))
	}
	// o chão (às vezes macio), as colunas e as armas à distância
	for x := int32(32000); x < 32010; x++ {
		for y := int32(32000); y < 32010; y++ {
			if k := r.IntN(12); k < 5 {
				w.putType(w.st.MapContainer(x, y, 7), []int32{110, 110, 255, 255, 258}[k])
			}
		}
	}
	w.weapons = map[int32][]world.Object{}
	for _, tp := range []int32{243, 243, 244, 244, 256, 245, 246, 246, 257, 247, 247, 240} {
		x, y := 32000+r.Int32N(10), 32000+r.Int32N(10)
		w.putType(w.st.MapContainer(x, y, 7), tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.weapons[tp] = append(w.weapons[tp], obj)
	}
	w.errs = nil
	// criaturas no hash (os alvos)
	for k := 0; k < 6; k++ {
		c := w.newCreature(r, fmt.Sprintf("criatura %d", k))
		id := uint32(1000 + k)
		if c.Type != creature.TypePlayer {
			id = creature.FirstNonplayerID + uint32(k)
		}
		w.same("SetID", call(t, emu, "_ZN9TCreature5SetIDEm", w.addr[c], id))
		w.reg.SetID(c, id)
		w.registered = append(w.registered, c)
	}
	return w
}

// O AttackEnv do teste (o resto vem do tcWorld).
func (w *atWorld) ObjectDistance(a, b world.Object) int32 { return w.info.Distance(a, b) }
func (w *atWorld) SearchFlightField(fleeing, pursuer uint32) (int32, int32, int32, bool) {
	w.rec(map[string]any{"fn": "SearchFlightField", "fleeing": fleeing, "pursuer": pursuer})
	x := [4]int32{}
	if len(w.flight) > 0 {
		x, w.flight = w.flight[0], w.flight[1:]
	}
	return x[1], x[2], x[3], x[0] != 0
}
func (w *atWorld) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result {
	w.rec(map[string]any{"fn": "ToDoGo", "cr": w.addr[c], "x": x, "y": y, "z": z, "dest": b01(dest), "max": maxSteps})
	return result.Result(popInt(&w.toDoGo))
}
func (w *atWorld) IsProtectionZone(x, y, z int32) bool       { return w.pz[fmt.Sprintf("%d,%d,%d", x, y, z)] }
func (w *atWorld) RealProfession(p *creature.Creature) uint8 { return w.realProf[p] }
func (w *atWorld) BlockLogout(c *creature.Creature, delay int32, pz bool) {
	w.rec(map[string]any{"fn": "BlockLogout", "cr": w.addr[c], "delay": delay, "pz": b01(pz)})
}
func (w *atWorld) IsPeaceful(c *creature.Creature) bool {
	w.rec(map[string]any{"fn": "IsPeaceful", "cr": w.addr[c]})
	return w.peaceful[c]
}
func (w *atWorld) AttackStimulus(c *creature.Creature, attacker uint32) {
	w.rec(map[string]any{"fn": "AttackStimulus", "cr": w.addr[c], "attacker": attacker})
}
func (w *atWorld) Damage(c, attacker *creature.Creature, damage, kind int32) (int32, result.Result) {
	w.rec(map[string]any{"fn": "Damage", "cr": w.addr[c], "attacker": w.addr[attacker], "amount": damage, "type": kind})
	if len(w.damage) == 0 {
		return 0, result.NoError
	}
	x := w.damage[0]
	w.damage = w.damage[1:]
	if code, ok := x.([]int32); ok {
		return 0, result.Result(code[0])
	}
	return x.(int32), result.NoError
}
func (w *atWorld) ObjectCoordinates(obj world.Object) (int32, int32, int32) {
	return w.st.Coordinates(obj)
}
func (w *atWorld) MapContainer(obj world.Object) world.Object { return w.st.MapContainerOf(obj) }
func (w *atWorld) MapContainerAt(x, y, z int32) world.Object  { return w.st.MapContainer(x, y, z) }
func (w *atWorld) ThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool {
	return w.info.ThrowPossible(fx, fy, fz, tx, ty, tz, power)
}
func (w *atWorld) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return w.st.CoordinateFlag(x, y, z, f)
}
func (w *atWorld) CheckMana(c *creature.Creature, mana, soul, delay int32) result.Result {
	w.rec(map[string]any{"fn": "CheckMana", "cr": w.addr[c], "mana": mana, "soul": soul, "delay": delay})
	return result.Result(popInt(&w.manaSeq))
}
func (w *atWorld) ComputeDamage(c *creature.Creature, spell, a, b int32) int32 {
	w.rec(map[string]any{"fn": "ComputeDamage", "cr": w.addr[c], "spell": spell, "a": a, "b": b})
	return popInt(&w.computeSeq)
}
func (w *atWorld) CircleShapeSpell(c *creature.Creature, x, y, z, rng, animation, radius int32, impact creature.DamageImpact, effect int32) {
	w.rec(map[string]any{"fn": "TDamageImpact", "actor": w.addr[impact.Actor], "type": impact.Type, "power": impact.Power,
		"allow": b01(impact.AllowDefense)})
	w.rec(map[string]any{"fn": "CircleShapeSpell", "cr": w.addr[c], "x": x, "y": y, "z": z, "range": rng,
		"animation": animation, "radius": radius, "effect": effect})
}
func (w *atWorld) Missile(from, to world.Object, missile int32) {
	w.rec(map[string]any{"fn": "Missile", "from": uint32(from), "to": uint32(to), "missile": missile})
}
func (w *atWorld) Delete(obj world.Object, count int32) result.Result {
	w.rec(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&w.deleteSeq))
}
func (w *atWorld) Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	w.rec(map[string]any{"fn": "Move", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return result.Result(popInt(&w.moveSeq))
}
func (w *atWorld) GraphicalEffect(x, y, z, effect int32) {
	w.rec(map[string]any{"fn": "GraphicalEffectAt", "x": x, "y": y, "z": z, "effect": effect})
}

// pushAt manda aos stubs os dados do combate e os do ataque.
func (w *atWorld) pushAt() {
	w.pushQMCombat() // os direitos, o corpo, as vocações...
	var pz, peaceful, just []string
	for k, v := range w.pz {
		if v {
			pz = append(pz, k)
		}
	}
	for c, v := range w.peaceful {
		if v {
			peaceful = append(peaceful, fmt.Sprint(w.addr[c]))
		}
	}
	for k, v := range w.justified {
		if v {
			just = append(just, k)
		}
	}
	prof := map[string]any{}
	for c, v := range w.realProf {
		prof[fmt.Sprint(w.addr[c])] = v
	}
	flight := make([]any, len(w.flight))
	for i, f := range w.flight {
		flight[i] = []any{f[0], f[1], f[2], f[3]}
	}
	damage := make([]any, len(w.damage))
	copy(damage, w.damage)
	var rights []string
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
	var promo []string
	for c, v := range w.promoted {
		if v {
			promo = append(promo, fmt.Sprint(w.addr[c]))
		}
	}
	seq := func(q []int32) []int32 { return append([]int32{}, q...) }
	qm := map[string]any{"CheckRight": rights, "BodyObject": body, "EffProfession": eff,
		"PartyLeader": lead, "Promotion": promo, "ChangeSeq": seq(w.changeSeq), "ChangeTypeSeq": seq(w.changeTypeSeq),
		"ProtectionZone": pz, "Peaceful": peaceful, "Justified": just, "RealProfession": prof, "FlightField": flight,
		"ToDoGoSeq": seq(w.toDoGo), "DamageSeq": damage, "CheckManaSeq": seq(w.manaSeq),
		"ComputeDamageSeq": seq(w.computeSeq), "DeleteSeq": seq(w.deleteSeq), "MoveSeq": seq(w.moveSeq),
		"GetCreature": w.getCreature}
	if w.extraQM != nil {
		for k, v := range w.extraQM() {
			qm[k] = v
		}
	}
	if err := w.emu.QMData(qm); err != nil {
		w.t.Fatal(err)
	}
}

// randomAttack sorteia o estado do ataque de c contra t.
func (w *atWorld) randomAttack(r *rand.Rand, c, t *creature.Creature) {
	w.randomCombat(r, c)
	w.randomCombat(r, t)
	switch r.IntN(8) {
	case 0:
		c.AttackDest = 0
	case 1:
		c.AttackDest = 0x40000999 // não existe
	case 2:
		c.AttackDest = c.ID
	default:
		c.AttackDest = t.ID
	}
	c.LatestAttackTime = []uint32{0, 0, w.round, w.round + 5, w.round - 1}[r.IntN(5)]
	c.ChaseMode = uint8(r.IntN(3))
	c.SecureMode = uint8(r.IntN(2))
	c.Following = r.IntN(4) == 0
	w.writeCombat(c)
	// os objetos perto, às vezes no mesmo campo, às vezes longe
	if r.IntN(5) != 0 {
		c.Object = w.objs[r.IntN(len(w.objs))]
		t.Object = w.objs[r.IntN(len(w.objs))]
	}
	t.IsDead = r.IntN(6) == 0
	if k := r.IntN(8); k == 0 { // invisível
		t.Outfit = creature.Outfit{}
	} else if k == 1 { // disfarçada de objeto (ID 0, o tipo nos dois primeiros bytes)
		t.Outfit = creature.Outfit{Colors: [4]byte{byte(100 + r.IntN(20)), 0, 0, 0}}
	} else if t.Outfit.ID == 0 {
		t.Outfit.ID = 1
	}
	t.Outfit.ObjectType = uint16(t.Outfit.Colors[0]) | uint16(t.Outfit.Colors[1])<<8
	c.Outfit.ObjectType = uint16(c.Outfit.Colors[0]) | uint16(c.Outfit.Colors[1])<<8
	w.fields(c)
	w.fields(t)
	w.write(w.addr[c]+tcObject, le32(int32(c.Object)))
	w.write(w.addr[t]+tcObject, le32(int32(t.Object)))
	// as respostas dos stubs
	w.setWorldType([]int32{0, 0, 1, 2}[r.IntN(4)])
	w.pz = map[string]bool{}
	for _, x := range []*creature.Creature{c, t} {
		if r.IntN(6) == 0 {
			w.pz[fmt.Sprintf("%d,%d,%d", x.Position.X, x.Position.Y, x.Position.Z)] = true
		}
		w.peaceful[x] = r.IntN(2) == 0
		w.realProf[x] = uint8(r.IntN(3))
	}
	w.justified[fmt.Sprintf("%d:%d", w.addr[c], t.ID)] = r.IntN(2) == 0
	for _, right := range []int32{67, 68} {
		w.rights[fmt.Sprintf("%d:%d", c.ID, right)] = r.IntN(4) == 0
	}
	w.flight = [][4]int32{{int32(r.IntN(2)), 32000 + r.Int32N(10), 32000 + r.Int32N(10), 7}}
	w.toDoGo = []int32{[]int32{0, 0, 0, 23}[r.IntN(4)]}
	w.damage = []any{int32(r.IntN(30) - 3), int32(r.IntN(10))}
	if r.IntN(10) == 0 {
		w.damage[0] = []int32{1}
	}
	if r.IntN(4) == 0 {
		w.damage[1] = []int32{1}
	}
	w.manaSeq = []int32{[]int32{0, 0, 0, 35, 23}[r.IntN(5)]}
	w.computeSeq = []int32{r.Int32N(60) - 5}
	w.deleteSeq = []int32{[]int32{0, 0, 31, 23}[r.IntN(4)]}
	w.moveSeq = []int32{[]int32{0, 0, 31, 23}[r.IntN(4)]}
	w.pushAt()
}

// sameAt confere o RESULT lançado e o resto, das duas criaturas.
func (w *atWorld) sameAt(where string, res result.Result, o emuclient.Result, c, t *creature.Creature) {
	w.t.Helper()
	thrown := result.NoError
	if o.Thrown != nil {
		if o.Thrown.Type != "_ZTI6RESULT" {
			w.t.Fatalf("%s: o original lançou %+v", where, o.Thrown)
		}
		var v int
		fmt.Sscan(o.ThrownText(), &v)
		thrown = result.Result(v)
		o.Thrown = nil
	}
	if thrown != res {
		w.t.Fatalf("%s: Go %v, original %v", where, res, thrown)
	}
	w.sameCB(where, o, c)
	w.compareCombat(where+" alvo", t)
	w.compareCreature(where+" alvo", t)
}

// randomRange arma c para o ataque à distância: a varinha, o arco (com a
// munição no corpo, certa, errada ou nenhuma) ou a arma de arremesso, e os
// dois perto um do outro, no chão.
func (w *atWorld) randomRange(r *rand.Rand, c, t *creature.Creature) {
	pick := func(tps ...int32) world.Object {
		l := w.weapons[tps[r.IntN(len(tps))]]
		return l[r.IntN(len(l))]
	}
	c.Wand, c.Missile, c.Throw = world.None, world.None, world.None
	switch r.IntN(7) {
	case 0, 1:
		c.Wand = pick(247)
	case 2, 3:
		c.Missile = pick(243)
	case 4, 5:
		c.Throw = pick(246, 257)
	}
	if r.IntN(4) == 0 { // outra arma, que a de cima esconde
		c.Throw = pick(246, 257)
	}
	k := fmt.Sprintf("%d:10", c.ID)
	delete(w.body, k)
	if n := r.IntN(6); n < 5 {
		w.body[k] = pick([][]int32{{244}, {244}, {256}, {245}, {240}}[n]...)
	}
	w.writeCombat(c)
	ds := c.Skills.Skills[skill.NrDistance] // o teste de acerto
	ds.Act = []int32{5, 30, 80, 150, 1000, 1000}[r.IntN(6)]
	w.write(w.skAddr[ds]+20, le32(ds.Act))
	near := func() int32 { return 32001 + r.Int32N(8) }
	t.Object = w.objs[r.IntN(len(w.objs))]
	if r.IntN(3) == 0 {
		t.Object = pick(243, 244, 246, 247)
	}
	t.Position.X, t.Position.Y, t.Position.Z = w.st.Coordinates(t.Object)
	if r.IntN(8) == 0 { // a criatura longe do objeto dela (às vezes em outro andar)
		t.Position.X, t.Position.Y = near(), near()
		if r.IntN(2) == 0 {
			t.Position.Z = 6
		}
	}
	c.Object = w.objs[r.IntN(len(w.objs))]
	c.Position.X, c.Position.Y, c.Position.Z = near(), near(), 7
	if r.IntN(3) == 0 { // bem perto
		c.Position.X, c.Position.Y = t.Position.X+r.Int32N(3)-1, t.Position.Y+r.Int32N(3)-1
	}
	w.fields(c)
	w.fields(t)
	w.write(w.addr[c]+tcObject, le32(int32(c.Object)))
	w.write(w.addr[t]+tcObject, le32(int32(t.Object)))
	w.pushAt()
}

func (w *atWorld) atStep(r *rand.Rand, where string) {
	t := w.t
	c := w.registered[r.IntN(len(w.registered))]
	tg := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, c, tg)
	cb := w.addr[c] + cbBase
	var o emuclient.Result
	var res result.Result
	switch r.IntN(8) {
	case 0:
		dest := []uint32{tg.ID, tg.ID, 0, c.ID, 0x40000999}[r.IntN(5)]
		follow := r.IntN(3) == 0
		where += fmt.Sprintf(" SetAttackDest(%d, %v)", dest, follow)
		o = call(t, w.emu, "_ZN7TCombat13SetAttackDestEmb", cb, dest, b01(follow))
		res = w.reg.SetAttackDest(c, dest, follow, w)
	case 1:
		where += " CanToDoAttack()"
		o = call(t, w.emu, "_ZN7TCombat13CanToDoAttackEv", cb)
		res = w.reg.CanToDoAttack(c, w)
	case 2:
		where += " Attack()"
		o = call(t, w.emu, "_ZN7TCombat6AttackEv", cb)
		res = w.reg.Attack(c, w.races, w)
	case 3:
		where += fmt.Sprintf(" CloseAttack(%d)", tg.ID)
		o = call(t, w.emu, "_ZN7TCombat11CloseAttackEP9TCreature", cb, w.addr[tg])
		res = w.reg.CloseAttack(c, tg, w.races, w)
	default:
		w.randomRange(r, c, tg)
		where += fmt.Sprintf(" RangeAttack(%d)", tg.ID)
		o = call(t, w.emu, "_ZN7TCombat11RangeAttackEP9TCreature", cb, w.addr[tg])
		res = w.reg.RangeAttack(c, tg, w.races, w)
	}
	w.sameAt(where, res, o, c, tg)
}

func TestAttackAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 381, 382, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newAtWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.atStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
