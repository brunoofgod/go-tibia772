package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As verificações do magic.c (fatia 1): Direction, CheckSpellbook,
// CheckAccount, CheckLevel, CheckRuneLevel, CheckMagicItem, CheckRing,
// CheckAffectedPlayers, CheckMana, ComputeDamage e IsAggressiveSpell, no
// mundo do ataque (com CheckMana e ComputeDamage de verdade), a SpellList
// sorteada nos dois lados, e SpellKnown e CountInventoryObjects como stubs.

const (
	mgSpellList = 0x081c11d0 // SpellList: 36 bytes por magia
	mgSpellSize = 36
)

type mgWorld struct {
	*atWorld
	magic     *spell.Magic
	known     map[string]bool  // SpellKnown: "endereço:magia"
	inventory map[string]int32 // CountInventoryObjects: "id:tipo"
	crObjs    [][2]int32       // os campos com objetos de criatura
}

func newMgWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mgWorld {
	t.Helper()
	w := &mgWorld{atWorld: newAtWorldSkip(t, emu, r, map[string]bool{"_Z9CheckManaP9TCreatureiii": true,
		"_Z13ComputeDamageP9TCreatureiii": true, "_ZN13TDamageImpactC1EP9TCreatureiib": true,
		"_Z16CircleShapeSpellP9TCreatureiiiiiiP7TImpacti": true}), known: map[string]bool{}, inventory: map[string]int32{}}
	w.magic = &spell.Magic{Store: w.st, Registry: w.reg, Log: w.log}
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		s := spell.Spell{Level: uint16(r.IntN(60)), RuneLevel: uint16(r.IntN(30)), Flags: uint16(r.IntN(16))}
		w.magic.Spells[nr] = s
		b := make([]byte, 6)
		binary.LittleEndian.PutUint16(b, s.Level)
		binary.LittleEndian.PutUint16(b[2:], s.RuneLevel)
		binary.LittleEndian.PutUint16(b[4:], s.Flags)
		w.write(mgSpellList+uint32(nr*mgSpellSize), b)
	}
	// objetos de criatura com os IDs das criaturas do hash (para CheckAffectedPlayers)
	for _, q := range w.registered {
		for k := 0; k < 2; k++ {
			x, y := 32001+r.Int32N(18), 32001+r.Int32N(18)
			if k == 0 {
				x, y = q.Position.X, q.Position.Y
			}
			con := w.st.MapContainer(x, y, 7)
			id := w.registered[r.IntN(len(w.registered))].ID
			obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
			o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
				emuclient.Bytes(le32(item.CreatureContainer)), int(id))
			w.same("SetObject", o)
			w.crObjs = append(w.crObjs, [2]int32{x, y})
			w.getCreature[fmt.Sprint(uint32(obj))] = w.addr[w.reg.Get(id)] // o stub de GetCreature(Object)
		}
	}
	for _, fn := range []string{"_ZN7TPlayer10SpellKnownEi", "_Z21CountInventoryObjectsm10ObjectTypem"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.extraQM = func() map[string]any {
		var known []string
		for k, v := range w.known {
			if v {
				known = append(known, k)
			}
		}
		inv := map[string]any{}
		for k, v := range w.inventory {
			inv[k] = v
		}
		return map[string]any{"SpellKnown": known, "CountInventory": inv}
	}
	return w
}

// O spell.Env do teste (CheckRight, IsAttackJustified, WorldType, a hora e
// o rand vêm do mundo do ataque).
func (w *mgWorld) SpellKnown(p *creature.Creature, nr int32) bool {
	w.rec(map[string]any{"fn": "SpellKnown", "cr": w.addr[p], "nr": nr})
	return w.known[fmt.Sprintf("%d:%d", w.addr[p], nr)]
}
func (w *mgWorld) CountInventoryObjects(id uint32, t item.ObjectType, value uint32) int32 {
	w.rec(map[string]any{"fn": "CountInventoryObjects", "id": id, "type": t.ID(), "value": value})
	return w.inventory[fmt.Sprintf("%d:%d", id, t.ID())]
}

// setSkill escreve Act e Max de um skill de c dos dois lados.
func (w *mgWorld) setSkill(c *creature.Creature, nr int, act, max int32) {
	s := c.Skills.Skills[nr]
	s.Act, s.Max = act, max
	w.write(w.skAddr[s]+20, append(le32(act), le32(max)...))
}

func (w *mgWorld) mgStep(r *rand.Rand, where string) {
	t := w.t
	c := w.registered[r.IntN(len(w.registered))]
	tg := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, c, tg)
	w.setSkill(c, skill.NrLevel, []int32{1, 1, 8, 20, 45, 100}[r.IntN(6)], 1000)
	w.setSkill(c, skill.NrMagicLevel, []int32{0, 3, 10, 25, 32, 33}[r.IntN(6)], 1000)
	w.setSkill(c, skill.NrMana, []int32{0, 20, 100, 500}[r.IntN(4)], 1000)
	w.setSkill(c, skill.NrSoulpoints, []int32{0, 1, 5, 100}[r.IntN(4)], 200)
	c.EarliestSpellTime = w.ms - 500 + r.Uint32N(1500)
	c.SecureMode = uint8(r.IntN(2))
	w.writeCombat(c)
	w.fields(c)
	w.worldType = []int32{0, 0, 1, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	for _, right := range []int32{0, 62, 64} {
		w.rights[fmt.Sprintf("%d:%d", c.ID, right)] = r.IntN(4) == 0
	}
	nr := int32(1 + r.IntN(spell.MaxSpell))
	if r.IntN(3) == 0 { // o nível exigido igual ao da criatura (ou um a mais)
		sp := &w.magic.Spells[nr]
		sp.Level = uint16(c.Skills.Skills[skill.NrLevel].Act + r.Int32N(2))
		sp.RuneLevel = uint16(c.Skills.Skills[skill.NrMagicLevel].Act + r.Int32N(2))
		b := make([]byte, 4)
		binary.LittleEndian.PutUint16(b, sp.Level)
		binary.LittleEndian.PutUint16(b[2:], sp.RuneLevel)
		w.write(mgSpellList+uint32(nr*mgSpellSize), b)
	}
	w.known = map[string]bool{fmt.Sprintf("%d:%d", w.addr[c], nr): r.IntN(2) == 0}
	tp := []int32{243, 244, 245}[r.IntN(3)]
	w.inventory = map[string]int32{fmt.Sprintf("%d:%d", c.ID, tp): int32(r.IntN(2))}
	w.pushAt()
	a := w.addr[c]
	var ca any = a
	var gc = c
	if r.IntN(15) == 0 { // a criatura NULL
		ca, gc = int32(0), nil
	}
	var o emuclient.Result
	res, ret, hasRet := result.NoError, uint32(0), false
	switch r.IntN(12) {
	case 0:
		dx, dy := r.Int32N(21)-10, r.Int32N(21)-10
		switch r.IntN(6) {
		case 0:
			dx, dy = r.Int32N(3)-1, r.Int32N(2001)-1000
		case 1, 2: // a tangente nos limites
			dx = []int32{256, -256}[r.IntN(2)]
			dy = []int32{-619, -618, -617, -107, -106, -105, 104, 105, 106, 616, 617, 618}[r.IntN(12)]
		}
		where += fmt.Sprintf(" Direction(%d,%d)", dx, dy)
		o = call(t, w.emu, "_Z9Directionii", dx, dy)
		ret, hasRet = uint32(spell.Direction(dx, dy)), true
	case 1:
		where += fmt.Sprintf(" CheckSpellbook(%d)", nr)
		o = call(t, w.emu, "_Z14CheckSpellbookP9TCreaturei", ca, nr)
		res = w.magic.CheckSpellbook(gc, nr, w)
	case 2:
		n := nr
		if r.IntN(5) == 0 {
			n = []int32{0, -1, 256, 300}[r.IntN(4)]
		}
		where += fmt.Sprintf(" CheckAccount(%d)", n)
		o = call(t, w.emu, "_Z12CheckAccountP9TCreaturei", ca, n)
		res = w.magic.CheckAccount(gc, n, w)
	case 3:
		where += fmt.Sprintf(" CheckLevel(%d)", nr)
		o = call(t, w.emu, "_Z10CheckLevelP9TCreaturei", ca, nr)
		res = w.magic.CheckLevel(gc, nr, w)
	case 4:
		where += fmt.Sprintf(" CheckRuneLevel(%d)", nr)
		o = call(t, w.emu, "_Z14CheckRuneLevelP9TCreaturei", ca, nr)
		res = w.magic.CheckRuneLevel(gc, nr, w)
	case 5:
		where += fmt.Sprintf(" CheckMagicItem(%d)", tp)
		o = call(t, w.emu, "_Z14CheckMagicItemP9TCreature10ObjectType", ca, emuclient.Bytes(le32(tp)))
		res = w.magic.CheckMagicItem(gc, w.cat.Type(tp), w)
	case 6:
		where += fmt.Sprintf(" CheckRing(%d)", nr)
		o = call(t, w.emu, "_Z9CheckRingP9TCreaturei", ca, nr)
		res = w.magic.CheckRing(gc, nr, w)
	case 7:
		f := w.crObjs[r.IntN(len(w.crObjs))]
		x, y := f[0], f[1]
		if r.IntN(4) == 0 {
			x, y = 32000+r.Int32N(21), 32000+r.Int32N(21)
		}
		for _, q := range w.registered {
			w.justified[fmt.Sprintf("%d:%d", a, q.ID)] = r.IntN(3) == 0
		}
		w.pushAt()
		where += fmt.Sprintf(" CheckAffectedPlayers(%d,%d,7)", x, y)
		o = call(t, w.emu, "_Z20CheckAffectedPlayersP9TCreatureiii", ca, x, y, int32(7))
		res = w.magic.CheckAffectedPlayers(gc, x, y, 7, w)
	case 8, 9:
		mana, soul, delay := []int32{-1, 0, 1, 5, 20, 100, 600}[r.IntN(7)], []int32{0, 1, 3, 150}[r.IntN(4)], r.Int32N(3000)
		if r.IntN(3) == 0 { // a próxima magia na mesma hora (ou um ms antes ou depois)
			delay = int32(c.EarliestSpellTime-w.ms) + r.Int32N(3) - 1
		}
		where += fmt.Sprintf(" CheckMana(%d,%d,%d)", mana, soul, delay)
		o = call(t, w.emu, "_Z9CheckManaP9TCreatureiii", ca, mana, soul, delay)
		res = w.magic.CheckMana(gc, mana, soul, delay, w)
	case 10:
		n := []int32{0, nr, nr, nr}[r.IntN(4)]
		damage, variation := r.Int32N(400)-50, []int32{0, 0, 5, 30}[r.IntN(4)]
		where += fmt.Sprintf(" ComputeDamage(%d,%d,%d)", n, damage, variation)
		o = call(t, w.emu, "_Z13ComputeDamageP9TCreatureiii", ca, n, damage, variation)
		ret, hasRet = uint32(w.magic.ComputeDamage(gc, n, damage, variation, w)), true
	default:
		n := nr
		if r.IntN(4) == 0 {
			n = []int32{0, -1, 256, 300}[r.IntN(4)]
		}
		where += fmt.Sprintf(" IsAggressiveSpell(%d)", n)
		o = call(t, w.emu, "_Z17IsAggressiveSpelli", n)
		ret, hasRet = uint32(b01(w.magic.IsAggressiveSpell(n))), true
		o.EAX &= 0xff
	}
	if hasRet && ret != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, int32(ret), int32(o.EAX))
	}
	w.sameAt(where, res, o, c, c)
	w.compareSkills(where, c)
}

// compareSkills confere Act e o Exp dos skills que as verificações mudam.
func (w *mgWorld) compareSkills(where string, c *creature.Creature) {
	for _, nr := range []int{skill.NrMagicLevel, skill.NrMana, skill.NrSoulpoints} {
		s := c.Skills.Skills[nr]
		b, err := w.emu.Read(w.skAddr[s], 0x60)
		if err != nil {
			w.t.Fatal(err)
		}
		u := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
		if g := [2]int32{u(20), u(24)}; g != [2]int32{s.Act, s.Max} {
			w.t.Fatalf("%s: skill %d Act/Max Go %d/%d, original %v", where, nr, s.Act, s.Max, g)
		}
	}
}

func TestMagicChecksAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 401, 402, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMgWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.mgStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
