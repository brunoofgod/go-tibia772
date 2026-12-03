package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Usar as portas, as armas e as trocas (moveuse.c, fatia 6b): UseKeyDoor,
// UseNameDoor, UseLevelDoor, UseQuestDoor, UseWeapon, UseChangeObject,
// UseObject e UseObjects, no mundo de usar, com ClearField,
// MoveAllObjects, JumpPossible e GetInfo de verdade, e GetHouseID,
// IsOwner, MayOpenDoor, Empty, random, GraphicalEffect e HandleEvent como
// stubs.

var use2Srv = useSrv + `TypeID = 141
Name = "a key"
Flags = {Key, Take}
TypeID = 142
Name = "a locked door"
Flags = {KeyDoor, Unpass, Unmove}
Attributes = {KeyDoorTarget=143}
TypeID = 143
Name = "an open door"
Flags = {KeyDoor, Unmove}
Attributes = {KeyDoorTarget=142}
TypeID = 144
Name = "a broken door"
Flags = {KeyDoor, Unpass, Unmove}
TypeID = 145
Name = "a name door"
Flags = {NameDoor, Text, Unpass, Unmove}
Attributes = {NameDoorTarget=146}
TypeID = 146
Name = "an open name door"
Flags = {NameDoor, Text, Unmove}
Attributes = {NameDoorTarget=145}
TypeID = 147
Name = "a level door"
Description = "Only the worthy may pass"
Flags = {LevelDoor, Unpass, Unmove}
Attributes = {LevelDoorTarget=148}
TypeID = 148
Name = "an open level door"
Flags = {LevelDoor, Unmove}
Attributes = {LevelDoorTarget=147}
TypeID = 149
Name = "a stuck level door"
Flags = {LevelDoor, Unpass, Unmove}
Attributes = {LevelDoorTarget=147}
TypeID = 150
Name = "a quest door"
Flags = {QuestDoor, Unpass, Unmove}
Attributes = {QuestDoorTarget=151}
TypeID = 151
Name = "an open quest door"
Description = "The door is open"
Flags = {QuestDoor, Unmove}
Attributes = {QuestDoorTarget=150}
TypeID = 152
Name = "a sword"
Flags = {Weapon, Take}
Attributes = {WeaponType=1}
TypeID = 153
Name = "a wand"
Flags = {Weapon, Take}
Attributes = {WeaponType=5}
TypeID = 154
Name = "a crate"
Flags = {Destroy, Container}
Attributes = {DestroyTarget=155}
TypeID = 155
Name = "a broken crate"
Flags = {Container}
Attributes = {Capacity=2}
TypeID = 156
Name = "a barrel"
Flags = {Destroy, Container}
TypeID = 157
Name = "a fence"
Flags = {Destroy}
Attributes = {DestroyTarget=110}
TypeID = 158
Name = "a lever"
Flags = {ChangeUse, UseEvent}
Attributes = {ChangeTarget=159}
TypeID = 159
Name = "a pulled lever"
Flags = {ChangeUse}
Attributes = {ChangeTarget=158}
TypeID = 160
Name = "a trapdoor"
Flags = {ChangeUse}
Attributes = {ChangeTarget=161}
TypeID = 161
Name = "a closed trapdoor"
Flags = {ChangeUse, Unpass}
Attributes = {ChangeTarget=160}
TypeID = 162
Name = "a hatch"
Flags = {ChangeUse}
Attributes = {ChangeTarget=163}
TypeID = 163
Name = "a closed hatch"
Flags = {ChangeUse, Unlay}
Attributes = {ChangeTarget=162}
TypeID = 164
Name = "a bell"
Flags = {UseEvent}
TypeID = 165
Name = "a blank name door"
Flags = {NameDoor, Unpass, Unmove}
Attributes = {NameDoorTarget=146}
TypeID = 166
Name = "a stone wall switch"
Flags = {ChangeUse, Unpass, Unlay}
Attributes = {ChangeTarget=163}
`

const (
	us2PlayerObj = 0x2d0
	us2Level     = 0x04
)

type us2World struct {
	*usWorld
	level   map[*usPlayer]uint32 // o skill de nível no emulador
	levels  map[*usPlayer]int32
	houseSq []int32
	owners  []string
	maySq   []int32
	emptySq []int32
	randSq  []int32
	eventSq []int32
}

func newUs2World(t *testing.T, emu *emuclient.Client, r *rand.Rand) *us2World {
	t.Helper()
	return newUs2WorldSrv(t, emu, r, use2Srv)
}

func newUs2WorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *us2World {
	t.Helper()
	w := &us2World{usWorld: newUsWorldSrv(t, emu, r, srv), level: map[*usPlayer]uint32{},
		levels: map[*usPlayer]int32{}}
	for _, fn := range []string{"_Z10GetHouseIDiii", "_Z7IsOwnertP7TPlayer", "_Z11MayOpenDoor6ObjectP7TPlayer",
		"_Z5Empty6Objecti", "_Z15GraphicalEffect6Objecti", "_Z6randomii", "_Z11HandleEvent9EventType6ObjectS0_S0_",
		"_Z11GetCreaturem", "_Z15GraphicalEffectiiii"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, up := range w.us {
		a, err := emu.Alloc(0x40, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.level[up] = a
		w.write(a, le32(usTSkillVT))
		w.write(up.addr+us2Level, le32(int32(a)))
		w.write(up.addr+us2PlayerObj, le32(int32(up.obj)))
		up.p.Object = up.obj
	}
	return w
}

// us2Env é o mundo de usar, com o que a fatia 6b pede.
type us2Env struct {
	usEnv
	w *us2World
}

func (e us2Env) MapContainer(x, y, z int32) world.Object { return e.w.st.MapContainer(x, y, z) }
func (e us2Env) JumpPossible(x, y, z int32, avoid bool) bool {
	return objectinfo.Info{Store: e.w.st, Catalog: e.w.cat}.JumpPossible(x, y, z, avoid)
}
func (e us2Env) CreatureByID(id uint32) *creature.Creature { return e.Player(id) }
func (e us2Env) GraphicalEffect(obj world.Object, effect int32) {
	e.w.rec(map[string]any{"fn": "GraphicalEffect", "obj": uint32(obj), "effect": uint32(effect)})
}
func (e us2Env) Random(lo, hi int32) int32 {
	e.w.rec(map[string]any{"fn": "random", "min": lo, "max": hi})
	v := popInt(&e.w.randSq)
	if hi < lo {
		return lo
	}
	return lo + v%(hi-lo+1)
}
func (e us2Env) Empty(obj world.Object, remaining int32) result.Result {
	e.w.rec(map[string]any{"fn": "Empty", "obj": uint32(obj), "remaining": remaining})
	return result.Result(popInt(&e.w.emptySq))
}
func (e us2Env) HouseID(x, y, z int32) uint16 {
	e.w.rec(map[string]any{"fn": "GetHouseID", "x": x, "y": y, "z": z})
	return uint16(popInt(&e.w.houseSq))
}
func (e us2Env) IsOwner(house uint16, p *creature.Creature) bool {
	a := e.w.usByC[p].addr
	e.w.rec(map[string]any{"fn": "IsOwner", "house": house, "player": a})
	for _, s := range e.w.owners {
		if s == fmt.Sprintf("%d:%d", house, a) {
			return true
		}
	}
	return false
}
func (e us2Env) MayOpenDoor(door world.Object, p *creature.Creature) bool {
	e.w.rec(map[string]any{"fn": "MayOpenDoor", "door": uint32(door), "player": e.w.usByC[p].addr})
	return popInt(&e.w.maySq) != 0
}
func (e us2Env) Info(obj world.Object) (string, bool) {
	return objectinfo.Info{Store: e.w.st, Catalog: e.w.cat, Log: e.w.log}.Description(obj)
}
func (e us2Env) HandleEvent(event int, user, obj1, obj2 world.Object) bool {
	e.w.rec(map[string]any{"fn": "HandleEvent", "event": event, "user": uint32(user), "obj1": uint32(obj1),
		"obj2": uint32(obj2)})
	return popInt(&e.w.eventSq) != 0
}
func (e us2Env) SkillGet(p *creature.Creature, nr int32) int32 {
	if nr == 0 {
		return e.w.levels[e.w.usByC[p]]
	}
	return e.usEnv.SkillGet(p, nr)
}

func (w *us2World) us2QM() {
	q := w.usQMData()
	ids := map[string]any{}
	skills := q["SkillGet"].(map[string]any)
	for _, up := range w.us {
		ids[fmt.Sprint(up.p.ID)] = up.addr
		skills[fmt.Sprint(w.level[up])] = w.levels[up]
	}
	seq := func(s []int32) []int32 { return append([]int32{}, s...) }
	q["GetCreatureID"], q["GetHouseID"], q["HouseOwner"] = ids, seq(w.houseSq), w.owners
	q["ChangeTypeSeq"] = seq(w.changeSq)
	q["MayOpenDoorSeq"], q["EmptySeq"], q["RandomSeq"], q["HandleEventSeq"] =
		seq(w.maySq), seq(w.emptySq), seq(w.randSq), seq(w.eventSq)
	if err := w.emu.QMData(q); err != nil {
		w.t.Fatal(err)
	}
}

// us2Door põe uma porta do tipo tp num campo (às vezes numa caixa).
func (w *us2World) us2Put(r *rand.Rand, tp int32, onMap bool) world.Object {
	con := w.usField(r)
	if !onMap {
		con = w.box(r, boxType)
	}
	o := w.append(con, tp)
	w.objs[tp] = append(w.objs[tp], o)
	// às vezes algo em cima (para ClearField e MoveAllObjects)
	for n := r.IntN(3); n > 0; n-- {
		w.append(con, []int32{coinType, 104, 108}[r.IntN(3)])
	}
	return o
}

func (w *us2World) us2Step(r *rand.Rand, where string) {
	t := w.t
	env := us2Env{usEnv{mlEnv{w.mlWorld}, w.usWorld}, w}
	fail := func(n, p int) []int32 {
		var s []int32
		for k := 0; k < n; k++ {
			v := int32(0)
			if r.IntN(p) == 0 {
				v = []int32{4, 8, 10, 14, -1}[r.IntN(5)]
			}
			s = append(s, v)
		}
		return s
	}
	w.moveSq, w.delSq, w.chgSq, w.emptySq = fail(25, 4), fail(25, 6), fail(1, 6), fail(1, 6)
	w.changeSq = fail(1, 6)
	w.questSq = []int32{[]int32{0, 1, 2, 5}[r.IntN(4)]}
	w.houseSq = []int32{[]int32{0, 3, 3, 3}[r.IntN(4)]}
	w.maySq = []int32{int32(r.IntN(2))}
	w.randSq = []int32{r.Int32N(6)}
	w.eventSq = []int32{int32(r.IntN(2))}
	w.owners = nil
	for _, up := range w.us {
		w.levels[up] = r.Int32N(40)
		if r.IntN(4) == 0 {
			w.owners = append(w.owners, fmt.Sprintf("3:%d", up.addr))
		}
		up.rights[60] = r.IntN(5) == 0
	}
	up := w.us[r.IntN(len(w.us))]
	cr := up.p.ID
	if r.IntN(12) == 0 {
		cr = 0x7777
	}
	var o emuclient.Result
	res := result.NoError
	switch k := r.IntN(8); k {
	case 0: // UseKeyDoor
		key := w.usPut(r, 141)
		w.setAttr(key, item.InstanceKeyNumber, []uint32{0, 5, 5, 7}[r.IntN(4)])
		door := w.us2Put(r, []int32{142, 143, 144}[r.IntN(3)], true)
		w.setAttr(door, item.InstanceKeyholeNumber, []uint32{0, 5, 5, 5}[r.IntN(4)])
		switch r.IntN(8) {
		case 0:
			key = w.usAny(r)
		case 1:
			door = w.usAny(r)
		}
		where += fmt.Sprintf(" UseKeyDoor(%#x, %d, %d)", cr, key, door)
		w.us2QM()
		o = call(t, w.emu, "_Z10UseKeyDoorm6ObjectS_", cr, w.objArg(key), w.objArg(door))
		res = moveuse.UseKeyDoor(cr, key, door, env)
	case 1: // UseNameDoor
		door := w.us2Put(r, []int32{145, 145, 146, 165}[r.IntN(4)], true)
		if r.IntN(8) == 0 {
			door = w.usAny(r)
		}
		where += fmt.Sprintf(" UseNameDoor(%#x, %d)", cr, door)
		w.us2QM()
		o = call(t, w.emu, "_Z11UseNameDoorm6Object", cr, w.objArg(door))
		res = moveuse.UseNameDoor(cr, door, env)
	case 2: // UseLevelDoor
		door := w.us2Put(r, []int32{147, 147, 148, 149}[r.IntN(4)], r.IntN(6) != 0)
		w.setAttr(door, item.InstanceDoorLevel, uint32(r.IntN(40)))
		if r.IntN(8) == 0 {
			door = w.usAny(r)
		}
		where += fmt.Sprintf(" UseLevelDoor(%#x, %d)", cr, door)
		w.us2QM()
		o = call(t, w.emu, "_Z12UseLevelDoorm6Object", cr, w.objArg(door))
		res = moveuse.UseLevelDoor(cr, door, env)
	case 3: // UseQuestDoor
		door := w.us2Put(r, []int32{150, 150, 151}[r.IntN(3)], r.IntN(6) != 0)
		w.setAttr(door, item.InstanceDoorQuestNumber, uint32(r.IntN(9)))
		w.setAttr(door, item.InstanceDoorQuestValue, []uint32{0, 1, 2, 5}[r.IntN(4)])
		if r.IntN(8) == 0 {
			door = w.usAny(r)
		}
		where += fmt.Sprintf(" UseQuestDoor(%#x, %d)", cr, door)
		w.us2QM()
		o = call(t, w.emu, "_Z12UseQuestDoorm6Object", cr, w.objArg(door))
		res = moveuse.UseQuestDoor(cr, door, env)
	case 4: // UseWeapon
		weapon := w.usPut(r, []int32{152, 152, 153}[r.IntN(3)])
		target := w.us2Put(r, []int32{154, 156, 157}[r.IntN(3)], r.IntN(6) != 0)
		if tp := w.st.Type(target); tp.HasFlag(item.FlagContainer) {
			for n := r.IntN(3); n > 0; n-- {
				w.append(target, coinType)
			}
		}
		switch r.IntN(8) {
		case 0:
			weapon = w.usAny(r)
		case 1:
			target = w.usAny(r)
		}
		where += fmt.Sprintf(" UseWeapon(%#x, %d, %d)", cr, weapon, target)
		w.us2QM()
		o = call(t, w.emu, "_Z9UseWeaponm6ObjectS_", cr, w.objArg(weapon), w.objArg(target))
		res = moveuse.UseWeapon(cr, weapon, target, env)
	case 5: // UseChangeObject
		obj := w.us2Put(r, []int32{158, 159, 160, 161, 162, 163, 166}[r.IntN(7)], true)
		if r.IntN(8) == 0 {
			obj = w.usAny(r)
		}
		where += fmt.Sprintf(" UseChangeObject(%#x, %d)", cr, obj)
		w.us2QM()
		o = call(t, w.emu, "_Z15UseChangeObjectm6Object", cr, w.objArg(obj))
		res = moveuse.UseChangeObject(cr, obj, env)
	case 6: // UseObject
		obj := w.usPut(r, []int32{164, 158, coinType}[r.IntN(3)])
		if r.IntN(8) == 0 {
			obj = w.usAny(r)
		}
		if r.IntN(6) == 0 {
			cr = 0
		}
		where += fmt.Sprintf(" UseObject(%#x, %d)", cr, obj)
		w.us2QM()
		o = call(t, w.emu, "_Z9UseObjectm6Object", cr, w.objArg(obj))
		res = moveuse.UseObject(cr, obj, env)
	default: // UseObjects
		obj1 := w.usPut(r, []int32{164, 158, coinType}[r.IntN(3)])
		obj2 := w.usAny(r)
		if r.IntN(8) == 0 {
			obj1 = w.usAny(r)
		}
		if r.IntN(6) == 0 {
			cr = 0
		}
		where += fmt.Sprintf(" UseObjects(%#x, %d, %d)", cr, obj1, obj2)
		w.us2QM()
		o = call(t, w.emu, "_Z10UseObjectsm6ObjectS_", cr, w.objArg(obj1), w.objArg(obj2))
		res = moveuse.UseObjects(cr, obj1, obj2, env)
	}
	w.mlCompare(where, o, res)
}

func TestMoveUseUse2AgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 12, 300
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 9701, 131, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newUs2World(t, emu, r)
			for i := 0; i < ops; i++ {
				w.us2Step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
