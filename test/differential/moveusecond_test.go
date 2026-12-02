package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As condições das regras (moveuse.c, fatia 2): GetEventObject, Compare e
// CheckCondition, no mundo de reagir, com o mapa, os objetos, o
// inventário, as casas, LogoutPossible, os skills (Probe) e random de
// verdade, e GetCreature(Object), IsPeaceful, a profissão, os valores de
// missão, os direitos, as zonas de proteção e IsOwner como stubs.

const cdCondSize = 0x1c

type cdWorld struct {
	*rcWorld
	objs    []world.Object // os objetos sorteados (criaturas, coisas, textos)
	fields  [][3]int32
	texts   []uint32 // os textos dos objetos de texto (as strings dinâmicas)
	words   map[uint32]string
	owners  map[string]bool // "casa:endereço"
	condMem uint32
	tempMem uint32
}

func newCdWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cdWorld {
	t.Helper()
	w := &cdWorld{rcWorld: newRcWorld(t, emu, r), words: map[uint32]string{}, owners: map[string]bool{}}
	w.info.Creature = func(id uint32) *objectinfo.Creature { // GetCreature(id) do inventário
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		return &objectinfo.Creature{Object: c.Object, Player: c.Type == creature.TypePlayer, Name: c.Name,
			X: c.Position.X, Y: c.Position.Y, Z: c.Position.Z}
	}
	for _, fn := range []string{"_Z7IsOwnertP7TPlayer", "_ZN9TCreature10IsPeacefulEv", "_ZN7TPlayer13GetQuestValueEi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_ZN9TCreature14LogoutPossibleEv", "_Z18GetInventoryObjectm10ObjectTypem",
		"_Z21GetObjectBodyPosition6Object", "_Z23CountObjectsInContainer6Object"} {
		if err := emu.Restore(fn); err != nil {
			t.Fatal(err)
		}
	}
	// os objetos de criatura do mundo
	for k := range w.getCreature {
		var v uint32
		fmt.Sscan(k, &v)
		w.objs = append(w.objs, world.Object(v))
	}
	// as coisas nos campos
	for x := int32(32000); x < 32012; x++ {
		for y := int32(32000); y < 32012; y++ {
			w.fields = append(w.fields, [3]int32{x, y, 7})
			for o := w.st.FirstObject(x, y, 7); o != world.None; o = w.st.Next(o) {
				if r.IntN(6) == 0 {
					w.objs = append(w.objs, o)
				}
			}
		}
	}
	// textos: as strings dinâmicas e os objetos de texto
	for _, s := range []string{"hello", "Lorem", "%N", "Abä"} {
		o := call(t, emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
		w.same("AddDynamicString", o)
		w.texts = append(w.texts, o.EAX)
		w.words[o.EAX] = s
	}
	var textType int32
	for id := int32(11); id < 1500 && textType == 0; id++ {
		if tp := w.cat.Type(id); tp.HasFlag(item.FlagText) && tp.HasFlag(item.FlagTake) {
			textType = id
		}
	}
	if textType != 0 {
		for k := 0; k < 3; k++ {
			con := w.st.MapContainer(32001+int32(k), 32003, 7)
			old := map[world.Object]bool{}
			for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
				old[o] = true
			}
			w.putType(con, textType)
			for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
				if !old[o] {
					h := w.texts[r.IntN(len(w.texts))]
					w.st.SetAttribute(o, item.InstanceTextString, h)
					w.same("setAttribute", call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o),
						int32(item.InstanceTextString), int32(h)))
					w.objs = append(w.objs, o)
				}
			}
		}
	}
	var err error
	if w.condMem, err = emu.Alloc(cdCondSize, nil); err != nil {
		t.Fatal(err)
	}
	if w.tempMem, err = emu.Alloc(4, nil); err != nil {
		t.Fatal(err)
	}
	rcQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := rcQM()
		var ow []string
		for k, v := range w.owners {
			if v {
				ow = append(ow, k)
			}
		}
		q["HouseOwner"] = ow
		return q
	}
	return w
}

// cdEnv é o mundo das condições.
type cdEnv struct{ w *cdWorld }

func (e cdEnv) Error(text string)                            { e.w.errs = append(e.w.errs, text) }
func (e cdEnv) Type(obj world.Object) item.ObjectType        { return e.w.st.Type(obj) }
func (e cdEnv) Coordinates(obj world.Object) (x, y, z int32) { return e.w.st.Coordinates(obj) }
func (e cdEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.w.st.Attribute(obj, a)
}
func (e cdEnv) CreatureID(obj world.Object) uint32           { return e.w.st.CreatureID(obj) }
func (e cdEnv) MapContainer(x, y, z int32) world.Object      { return e.w.st.MapContainer(x, y, z) }
func (e cdEnv) MapContainerOf(obj world.Object) world.Object { return e.w.st.MapContainerOf(obj) }
func (e cdEnv) CountInContainer(con world.Object) int32      { return e.w.info.CountInContainer(con) }
func (e cdEnv) FirstObjectOfType(x, y, z int32, t item.ObjectType) world.Object {
	return e.w.st.FirstObjectOfType(x, y, z, t)
}
func (e cdEnv) InventoryObject(id uint32, t item.ObjectType, value uint32) world.Object {
	return e.w.info.InventoryObject(id, t, value)
}
func (e cdEnv) BodyPosition(obj world.Object) int32 { return e.w.info.BodyPosition(obj) }
func (e cdEnv) Catalog() *item.Catalog              { return e.w.cat }
func (e cdEnv) DynamicString(h uint32) string       { return e.w.words[h] }
func (e cdEnv) CreatureByObject(obj world.Object) *creature.Creature {
	a, ok := e.w.getCreature[fmt.Sprint(uint32(obj))]
	if !ok {
		return nil
	}
	return e.w.byAddr[a.(uint32)]
}
func (e cdEnv) IsPeaceful(c *creature.Creature) bool { return e.w.atWorld.IsPeaceful(c) }
func (e cdEnv) LogoutPossible(c *creature.Creature) int32 {
	return c.LogoutPossible(e.w.tcWorld, e.w.st)
}
func (e cdEnv) EffectiveProfession(c *creature.Creature) uint8 {
	return rcEnv{e.w.rcWorld}.EffectiveProfession(c)
}
func (e cdEnv) QuestValue(c *creature.Creature, nr int32) int32 { return e.w.adWorld.QuestValue(c, nr) }
func (e cdEnv) CheckRight(id uint32, right int32) bool          { return e.w.CheckRight(id, right) }
func (e cdEnv) Probe(c *creature.Creature, nr, value, chance int32) bool {
	return c.Skills.Skills[nr].Probe(e.w.rnd, value, chance, true)
}
func (e cdEnv) IsProtectionZone(x, y, z int32) bool { return e.w.atWorld.IsProtectionZone(x, y, z) }
func (e cdEnv) IsHouse(x, y, z int32) bool          { return e.w.st.IsHouse(x, y, z) }
func (e cdEnv) HouseID(x, y, z int32) uint16        { return e.w.st.HouseID(x, y, z) }
func (e cdEnv) IsOwner(house uint16, c *creature.Creature) bool {
	e.w.rec(map[string]any{"fn": "IsOwner", "house": house, "player": e.w.addr[c]})
	return e.w.owners[fmt.Sprintf("%d:%d", house, e.w.addr[c])]
}
func (e cdEnv) Random(min, max int32) int32 { return rcEnv{e.w.rcWorld}.Random(min, max) }

// cdObject sorteia um objeto (às vezes nenhum).
func (w *cdWorld) cdObject(r *rand.Rand) world.Object {
	if r.IntN(15) == 0 || len(w.objs) == 0 {
		return world.None
	}
	return w.objs[r.IntN(len(w.objs))]
}

// cdCoordinate sorteia uma coordenada empacotada (às vezes a de um objeto).
func (w *cdWorld) cdCoordinate(r *rand.Rand, objs []world.Object) int32 {
	if r.IntN(2) == 0 {
		for _, o := range objs {
			if o != world.None && r.IntN(2) == 0 {
				x, y, z := w.st.Coordinates(o)
				return int32(kernel.PackAbsoluteCoordinate(x, y, z))
			}
		}
	}
	f := w.fields[r.IntN(len(w.fields))]
	return int32(kernel.PackAbsoluteCoordinate(f[0], f[1], f[2]))
}

func cdComparison(r *rand.Rand) int32 {
	if r.IntN(25) == 0 {
		return '!'
	}
	return int32([]byte("<=>GLN")[r.IntN(6)])
}

// cdCondition sorteia uma condição para os objetos.
func (w *cdWorld) cdCondition(r *rand.Rand, objs []world.Object) moveuse.Condition {
	c := moveuse.Condition{Modifier: []int32{0, 0, 0, 1, 2}[r.IntN(5)], Type: r.Int32N(26)}
	if r.IntN(40) == 0 {
		c.Modifier = 3
	}
	if r.IntN(60) == 0 {
		c.Type = 26
	}
	p := &c.Parameters
	objNr := func() int32 {
		if r.IntN(40) == 0 {
			return 7
		}
		return r.Int32N(5)
	}
	num := func() int32 { return []int32{0, 1, 2, 5, 10, 50, 100, -1}[r.IntN(8)] }
	typeID := func() int32 {
		if o := objs[r.IntN(len(objs))]; o != world.None && r.IntN(2) == 0 {
			return w.st.Type(o).ID()
		}
		return []int32{item.CreatureContainer, 110, 244, 259, 0, 300}[r.IntN(6)]
	}
	p[0] = objNr()
	switch c.Type {
	case moveuse.CondIsPosition:
		p[1] = w.cdCoordinate(r, objs)
	case moveuse.CondIsType, moveuse.CondIsObjectInInventory:
		p[1], p[2] = typeID(), []int32{0, 1, 5}[r.IntN(3)]
	case moveuse.CondHasFlag:
		p[1] = r.Int32N(61)
	case moveuse.CondHasTypeAttribute:
		p[1], p[2], p[3] = r.Int32N(60), cdComparison(r), num()
	case moveuse.CondHasInstanceAttribute:
		p[1], p[2], p[3] = []int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 14}[r.IntN(11)], cdComparison(r), num()
	case moveuse.CondHasText:
		p[1] = int32(w.texts[r.IntN(len(w.texts))])
	case moveuse.CondHasProfession:
		p[1] = r.Int32N(14)
	case moveuse.CondHasLevel, moveuse.CondCountObjects:
		p[1], p[2] = cdComparison(r), num()
	case moveuse.CondHasRight:
		p[1] = []int32{0, 55, 3}[r.IntN(3)]
	case moveuse.CondHasQuestValue:
		p[1], p[2], p[3] = r.Int32N(10), cdComparison(r), num()
	case moveuse.CondTestSkill:
		p[1], p[2], p[3] = []int32{0, 2, 6, 8, 11, 24, 25, -1}[r.IntN(8)], r.Int32N(100), r.Int32N(100)
	case moveuse.CondCountObjectsOnMap:
		p[0], p[1], p[2] = w.cdCoordinate(r, objs), cdComparison(r), num()
	case moveuse.CondIsObjectThere:
		p[0], p[1] = w.cdCoordinate(r, objs), typeID()
	case moveuse.CondIsCreatureThere, moveuse.CondIsPlayerThere:
		p[0] = w.cdCoordinate(r, objs)
	case moveuse.CondIsHouseOwner:
		p[1] = objNr()
	case moveuse.CondRandom:
		p[0] = []int32{0, 1, 50, 99, 100}[r.IntN(5)]
	}
	return c
}

func (w *cdWorld) cdStep(r *rand.Rand, where string) {
	t := w.t
	env := cdEnv{w}
	user, obj1, obj2, temp := w.cdObject(r), w.cdObject(r), w.cdObject(r), w.cdObject(r)
	objs := []world.Object{user, obj1, obj2, temp}
	c := w.cdCondition(r, objs)
	// HasText só com um objeto de texto (o texto 0 é NULL no original)
	if c.Type == moveuse.CondHasText {
		var o world.Object
		for _, x := range w.objs {
			if x != world.None && w.st.Type(x).HasFlag(item.FlagText) && w.st.Attribute(x, item.InstanceTextString) != 0 {
				o = x
			}
		}
		if o == world.None {
			return
		}
		obj1, c.Parameters[0] = o, moveuse.ObjObj1
	}
	// a casa do campo do objeto: às vezes do jogador
	w.owners = map[string]bool{}
	for _, o := range objs {
		if o == world.None {
			continue
		}
		if h := w.st.HouseID(w.st.Coordinates(o)); h != 0 && r.IntN(2) == 0 {
			for _, q := range objs {
				if cr := env.CreatureByObject(q); cr != nil && q != world.None {
					w.owners[fmt.Sprintf("%d:%d", h, w.addr[cr])] = true
				}
			}
		}
	}
	w.questSeq = []int32{r.Int32N(10), r.Int32N(10)}
	w.pushAt()
	b := make([]byte, cdCondSize)
	binary.LittleEndian.PutUint32(b[0:], uint32(c.Modifier))
	binary.LittleEndian.PutUint32(b[4:], uint32(c.Type))
	for i, v := range c.Parameters {
		binary.LittleEndian.PutUint32(b[8+4*i:], uint32(v))
	}
	w.write(w.condMem, b)
	w.write(w.tempMem, le32(int32(temp)))
	event := r.IntN(5)
	o := call(t, w.emu, "_Z14CheckCondition9EventTypeR17TMoveUseCondition6ObjectS2_S2_RS2_", event, w.condMem,
		w.objArg(user), w.objArg(obj1), w.objArg(obj2), w.tempMem)
	gtemp := temp
	g := moveuse.CheckCondition(event, &c, user, obj1, obj2, &gtemp, env)
	if (o.EAX&0xff != 0) != g {
		t.Fatalf("%s CheckCondition(%+v, user %d obj1 %d obj2 %d temp %d): Go %v, original %d", where, c, user, obj1, obj2,
			temp, g, o.EAX&0xff)
	}
	if et := world.Object(w.u32(w.tempMem)); et != gtemp {
		t.Fatalf("%s CheckCondition(%+v): temp Go %d, original %d", where, c, gtemp, et)
	}
	w.same(fmt.Sprintf("%s CheckCondition(%+v, user %d obj1 %d obj2 %d temp %d)", where, c, user, obj1, obj2, temp), o)
}

func TestMoveUseConditionsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 600
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 9101, 103, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCdWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.cdStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
