package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As operações sobre os objetos (operate.c, fatia 3) no mundo das
// verificações, com os eventos e os avisos das criaturas como stubs.

var objTypes = []int32{148, 149, 150, 151, 152, 146, 147, 100, 101, 102, 103, 105, 106, 107, 108, 109, 110, 114, 115, opLamp, 117, 123, 131, 135, 136, 137,
	138, 139, 140, 141, 142, 143, 118, 119, 111, 112}

type objWorld struct {
	*chkWorld
	ops int
}

func newObjWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *objWorld {
	t.Helper()
	w := &objWorld{chkWorld: newChkWorld(t, emu, r)}
	for _, fn := range []string{"_Z13MovementEvent6ObjectS_S_", "_Z14CollisionEvent6ObjectS_", "_Z15SeparationEvent6ObjectS_",
		"_ZN9TCreature12NotifyCreateEv", "_ZN9TCreature12NotifyDeleteEv", "_ZN9TCreature8NotifyGoEv",
		"_ZN9TCreature10NotifyTurnE6Object"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for k := 0; k < 3; k++ { // cadáveres com coisas dentro
		c := w.cr[r.IntN(len(w.cr))]
		corpse := w.put(w.near(r, c.Position.X, c.Position.Y, c.Position.Z), 147, 0)
		for j := r.IntN(4); j > 0; j-- {
			w.put(corpse, chkItems[r.IntN(len(chkItems))], 0)
		}
	}
	w.rescan()
	for _, o := range w.all {
		if w.st.Type(o).HasFlag(item.FlagCumulative) {
			w.setAmount(o, 1+r.Uint32N(100))
		}
	}
	w.objRefresh(r)
	return w
}

// setAmount põe a quantidade de um objeto cumulativo (nos dois lados).
func (w *objWorld) setAmount(obj world.Object, n uint32) {
	o := call(w.t, w.emu, "_Z12ChangeObject6Object17INSTANCEATTRIBUTEm", w.objArg(obj), int(item.InstanceAmount), n)
	w.st.ChangeAttribute(obj, item.InstanceAmount, n)
	w.same("ChangeObject", o)
}

// mergeCase monta uma junção com o jogador c: moedas no campo dele para
// moedas no depot (sem espaço) ou no inventário (sem força).
func (w *objWorld) mergeCase(r *rand.Rand, c *creature.Creature) (cr uint32, obj, dest world.Object, count int32) {
	p := w.pl[c]
	obj = w.put(w.field(c.Position.X, c.Position.Y, c.Position.Z), 138, 0)
	w.setAmount(obj, 1+r.Uint32N(20))
	if p.Depot != world.None && w.st.Type(p.Depot).HasFlag(item.FlagContainer) && r.IntN(2) == 0 {
		dest = w.put(p.Depot, 138, 0)
		p.DepotSpace = -1
		w.write(w.addr[c]+opDepotSpace, le32(p.DepotSpace))
	} else {
		dest = w.put(w.st.ContainerObject(c.Object, 9), 138, 0)
		w.setCarry(c, 0)
	}
	w.setAmount(dest, 1+r.Uint32N(20))
	return c.ID, obj, dest, 1
}

// objRefresh sorteia de novo o mundo das verificações e o que os eventos
// lançam (quase sempre nada).
func (w *objWorld) objRefresh(r *rand.Rand) {
	for _, name := range []string{"MovementEvent", "CollisionEvent", "SeparationEvent"} {
		var q []int32
		for k := 0; k < 200; k++ {
			v := int32(0)
			if r.IntN(12) == 0 {
				v = []int32{1, 4, 31}[r.IntN(3)]
			}
			q = append(q, v)
		}
		w.eventSeq[name] = q
	}
	w.refresh(r) // também manda o QMData
}

// rescan refaz as listas de objetos a partir do mapa (os objetos mudam).
func (w *objWorld) rescan() {
	st := w.st
	w.all, w.boxes, w.items = w.all[:0], w.boxes[:0], w.items[:0]
	var walk func(con world.Object)
	walk = func(con world.Object) {
		for o := st.FirstInContainer(con); o != world.None; o = st.Next(o) {
			w.all = append(w.all, o)
			t := st.Type(o)
			if t.HasFlag(item.FlagContainer) && !t.IsCreature() {
				w.boxes = append(w.boxes, o)
			}
			if t.ID() >= 100 {
				w.items = append(w.items, o)
			}
			if t.HasFlag(item.FlagContainer) || t.HasFlag(item.FlagChest) {
				walk(o)
			}
		}
	}
	for _, g := range w.grounds {
		walk(g)
	}
	if len(w.items) == 0 {
		w.items = append(w.items, opNoObject)
	}
	if len(w.boxes) == 0 {
		w.boxes = append(w.boxes, w.grounds[0])
	}
}

// container é um destino: um campo, uma caixa, uma posição do corpo, um
// baú ou (às vezes) algo que não é container ou não existe.
func (w *objWorld) container(r *rand.Rand) world.Object {
	switch r.IntN(10) {
	case 0, 1, 2:
		c := w.cr[r.IntN(len(w.cr))]
		return w.near(r, c.Position.X, c.Position.Y, c.Position.Z)
	case 3, 4:
		if con, _ := w.bodySlot(r); con != world.None {
			return con
		}
	case 5:
		return w.thing(r)
	case 6:
		return []world.Object{opNoObject, world.None}[r.IntN(2)]
	}
	return w.boxes[r.IntN(len(w.boxes))]
}

func (w *objWorld) objType(r *rand.Rand) int32 {
	if r.IntN(15) == 0 {
		return []int32{0, item.CreatureContainer}[r.IntN(2)]
	}
	return objTypes[r.IntN(len(objTypes))]
}

// item é algo que não é um campo (as operações não tratam campos).
func (w *objWorld) item(r *rand.Rand) world.Object {
	if r.IntN(30) == 0 {
		return opNoObject
	}
	if o := w.thing(r); !w.st.Exists(o) || w.st.Type(o).ID() != item.MapContainer {
		return o
	}
	return w.items[r.IntN(len(w.items))]
}

// someCount é uma quantidade (às vezes a do objeto, às vezes inválida).
func (w *objWorld) someCount(r *rand.Rand, obj world.Object) int32 {
	if w.st.Exists(obj) && w.st.Type(obj).HasFlag(item.FlagCumulative) {
		n := int32(w.st.Attribute(obj, item.InstanceAmount))
		w.errs = nil
		switch r.IntN(6) {
		case 0:
			return n
		case 1:
			return n + 1
		case 2:
			return 0
		}
		return 1 + r.Int32N(max(n, 1))
	}
	return []int32{-1, -1, 1, 2, 0}[r.IntN(5)]
}

// compareObj confere o mapa (as posições, o hash e o cron) e o objeto de
// cada criatura.
func (w *objWorld) compareObj(where string) {
	t := w.t
	t.Helper()
	if w.ops++; w.ops%25 == 0 { // as posições todas (caro): de tempos em tempos e no fim
		w.compareSlots(where)
	}
	w.compareCron(where)
	regions := make([][2]uint32, len(w.cr))
	for i, c := range w.cr {
		regions[i] = [2]uint32{w.addr[c] + tcObject, 4}
	}
	raw, err := w.emu.ReadV(regions)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range w.cr {
		if g := world.Object(binary.LittleEndian.Uint32(raw[i])); g != c.Object {
			t.Fatalf("%s: objeto de %s Go %d, original %d", where, c.Name, c.Object, g)
		}
	}
}

// sameObj confere o objeto devolvido (só sem RESULT).
func (w *objWorld) sameObj(where string, res result.Result, got world.Object, o emuclient.Result) {
	if res == result.NoError && world.Object(o.OutInt(0)) != got {
		w.t.Fatalf("%s: objeto Go %d, original %d", where, got, o.OutInt(0))
	}
}

func (w *objWorld) objStep(r *rand.Rand, where string) {
	t, op := w.t, w.op
	var o emuclient.Result
	var res result.Result
	tp := func(v int32) any { return emuclient.Bytes(le32(v)) }
	crID := func() uint32 {
		if r.IntN(3) == 0 {
			return 0
		}
		return w.someCrID(r)
	}
	switch r.IntN(15) {
	case 0:
		con, ty := w.container(r), w.objType(r)
		value := []uint32{0, 1, 2, 5, 50, 99, 100}[r.IntN(7)]
		if r.IntN(8) == 0 { // moedas sobre a pilha de cima do campo
			if x := w.ofType(r, 102, 138, 114); w.st.Type(w.st.Container(x)).ID() == item.MapContainer {
				con, ty, value = w.st.Container(x), w.st.Type(x).ID(), []uint32{0, 1, 5}[r.IntN(3)]
			}
		}
		if r.IntN(20) == 0 { // uma criatura num chão
			ty, con = item.CreatureContainer, w.field(32000+r.Int32N(32), 32028+r.Int32N(4), 9)
			w.put(con, 118, 0)
		}
		if ty == item.CreatureContainer {
			value = []uint32{w.cr[r.IntN(len(w.cr))].ID, 4242}[r.IntN(2)]
		}
		where += fmt.Sprintf(" Create(%d, tipo %d, %d)", con, ty, value)
		o = call(t, w.emu, "_Z6Create6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), tp(ty), value)
		var got world.Object
		got, res = op.Create(con, w.cat.Type(ty), value)
		w.sameObj(where, res, got, o)
	case 1:
		con, src := w.container(r), w.item(r)
		if r.IntN(15) == 0 {
			src = opNoObject
		}
		where += fmt.Sprintf(" Copy(%d, %d)", con, src)
		o = call(t, w.emu, "_Z4Copy6ObjectS_", emuclient.Out("u32"), w.objArg(con), w.objArg(src))
		var got world.Object
		got, res = op.Copy(con, src)
		w.sameObj(where, res, got, o)
	case 2, 3:
		obj, dest := w.item(r), w.container(r)
		if r.IntN(3) == 0 { // moedas para o chão, por cima de outras
			obj = w.ofType(r, 102, 138, 114)
			if x, y, z := w.st.Coordinates(obj); r.IntN(2) == 0 {
				dest = w.field(x+r.Int32N(3)-1, y+r.Int32N(3)-1, z)
			}
			w.errs = nil
		}
		cr := crID()
		if r.IntN(10) == 0 {
			obj, cr = w.ghost, 0
		}
		if c := w.cr[r.IntN(len(w.cr))]; w.pl[c] != nil && w.pl[c].Depot != world.None && r.IntN(6) == 0 {
			dest, cr = w.pl[c].Depot, c.ID
			if w.st.Exists(c.Object) && w.st.Type(c.Object).IsCreature() {
				if x := w.info.BodyObject(c.ID, int32(1+r.IntN(10))); x != world.None {
					obj = x
				}
				w.errs = nil
			}
		}
		if obj == w.ghost && cr != 0 {
			obj = w.items[r.IntN(len(w.items))]
		}
		count, noMerge := w.someCount(r, obj), r.IntN(4) == 0
		ignore := world.None
		if r.IntN(4) == 0 {
			ignore = w.thing(r)
		}
		where += fmt.Sprintf(" Move(%d, %d, %d, %d, %v, %d)", cr, obj, dest, count, noMerge, ignore)
		o = call(t, w.emu, "_Z4Movem6ObjectS_ibS_", cr, w.objArg(obj), w.objArg(dest), int(count), b01(noMerge), w.objArg(ignore))
		res = op.Move(cr, obj, dest, count, noMerge, ignore)
	case 4:
		obj := w.ofType(r, 102, 138, 114, 115, 146)
		dest := w.ofType(r, 102, 138, 114, 115, 146)
		switch r.IntN(8) {
		case 3:
			obj, dest = w.ofType(r, 146), w.ofType(r, 146)
		case 4, 5: // a pilha maior do tipo (passa de 100)
			if w.st.Exists(obj) {
				best := uint32(0)
				for _, x := range w.all {
					if w.st.Type(x).ID() == w.st.Type(obj).ID() && x != obj {
						if a := w.st.Attribute(x, item.InstanceAmount); a >= best {
							best, dest = a, x
						}
					}
				}
			}
		case 0:
			obj, dest = w.ofType(r, 131), w.ofType(r, 131)
		case 1:
			obj = opNoObject
		case 2:
			dest = opNoObject
		}
		if r.IntN(5) == 0 {
			dest = w.item(r)
		}
		w.errs = nil
		cr, count, ignore := crID(), w.someCount(r, obj), world.None
		if c := w.cr[r.IntN(len(w.cr))]; w.pl[c] != nil && w.st.Exists(c.Object) && w.st.Type(c.Object).IsCreature() &&
			c.Position.Z == 7 && r.IntN(5) == 0 {
			cr, obj, dest, count = w.mergeCase(r, c)
		}
		where += fmt.Sprintf(" Merge(%d, %d, %d, %d)", cr, obj, dest, count)
		o = call(t, w.emu, "_Z5Mergem6ObjectS_iS_", cr, w.objArg(obj), w.objArg(dest), int(count), w.objArg(ignore))
		res = op.Merge(cr, obj, dest, count, ignore)
	case 5:
		obj, ty := w.item(r), w.objType(r)
		if obj == w.ghost || (w.st.Exists(obj) && w.st.Type(obj).IsCreature() && r.IntN(2) == 0) {
			obj = w.items[r.IntN(len(w.items))]
		}
		// o que não é container e vira um herda o conteúdo lixo dos atributos
		// (o original não limpa; o jogo nunca faz isso): não se faz
		nt := w.cat.Type(ty)
		if ot := w.st.Type(obj); w.st.Exists(obj) && (nt.HasFlag(item.FlagContainer) || nt.HasFlag(item.FlagChest)) &&
			!ot.HasFlag(item.FlagContainer) && !ot.HasFlag(item.FlagChest) {
			ty = 131
		}
		value := []uint32{0, 1, 3, 7}[r.IntN(4)]
		where += fmt.Sprintf(" Change(%d, tipo %d, %d)", obj, ty, value)
		o = call(t, w.emu, "_Z6Change6Object10ObjectTypem", w.objArg(obj), tp(ty), value)
		res = op.ChangeType(obj, w.cat.Type(ty), value)
	case 6:
		obj := w.item(r)
		a := item.InstanceAttribute(r.IntN(18))
		if r.IntN(2) == 0 {
			a = []item.InstanceAttribute{item.InstanceAmount, item.InstanceContainerLiquidType, item.InstancePoolLiquidType,
				item.InstanceCharges}[r.IntN(4)]
		}
		value := []uint32{0, 1, 2, 50, 100, 150}[r.IntN(6)]
		where += fmt.Sprintf(" Change(%d, atributo %d, %d)", obj, a, value)
		o = call(t, w.emu, "_Z6Change6Object17INSTANCEATTRIBUTEm", w.objArg(obj), int(a), value)
		res = op.Change(obj, a, value)
	case 7:
		obj := w.item(r)
		if r.IntN(10) == 0 && len(w.cobs) > 0 {
			obj = w.cobs[r.IntN(len(w.cobs))]
		}
		if obj == w.ghost && r.IntN(2) == 0 {
			obj = w.items[r.IntN(len(w.items))]
		}
		count := w.someCount(r, obj)
		where += fmt.Sprintf(" Delete(%d, %d)", obj, count)
		o = call(t, w.emu, "_Z6Delete6Objecti", w.objArg(obj), int(count))
		res = op.Delete(obj, count)
	case 8:
		con := w.boxes[r.IntN(len(w.boxes))]
		if r.IntN(5) == 0 {
			con = w.thing(r)
		}
		if r.IntN(15) == 0 {
			con = opNoObject
		}
		rem := []int32{0, 0, 1, 2, -1}[r.IntN(5)]
		where += fmt.Sprintf(" Empty(%d, %d)", con, rem)
		o = call(t, w.emu, "_Z5Empty6Objecti", w.objArg(con), int(rem))
		res = op.Empty(con, rem)
	case 9:
		c := w.cr[r.IntN(len(w.cr))]
		con := w.near(r, c.Position.X, c.Position.Y, c.Position.Z)
		if r.IntN(6) == 0 {
			con = w.thing(r)
		}
		if r.IntN(15) == 0 {
			con = opNoObject
		}
		liquid := uint32(r.IntN(8))
		where += fmt.Sprintf(" CreatePool(%d, %d)", con, liquid)
		o = call(t, w.emu, "_Z10CreatePool6Object10ObjectTypem", w.objArg(con), tp(107), liquid)
		res = op.CreatePool(con, w.cat.Type(107), liquid)
	case 10:
		id, ty := w.someCrID(r), objTypes[r.IntN(len(objTypes))]
		value := []uint32{0, 1, 3, 30}[r.IntN(4)]
		where += fmt.Sprintf(" CreateAtCreature(%d, tipo %d, %d)", id, ty, value)
		o = call(t, w.emu, "_Z16CreateAtCreaturem10ObjectTypem", emuclient.Out("u32"), id, tp(ty), value)
		var got world.Object
		got, res = op.CreateAtCreature(id, w.cat.Type(ty), value)
		w.sameObj(where, res, got, o)
	case 11:
		id := w.someCrID(r)
		ty := []int32{102, 138, 131, 136, opLamp, 117}[r.IntN(6)]
		count, value := 1+r.Int32N(4), uint32(0)
		where += fmt.Sprintf(" DeleteAtCreature(%d, tipo %d, %d)", id, ty, count)
		o = call(t, w.emu, "_Z16DeleteAtCreaturem10ObjectTypeim", id, tp(ty), int(count), value)
		res = op.DeleteAtCreature(id, w.cat.Type(ty), count, value)
	case 13, 14:
		var ok bool
		if where, o, res, ok = w.scenario(r, where); !ok {
			return
		}
	case 12:
		if r.IntN(2) == 0 {
			w.decorate(r)
		} else {
			w.objRefresh(r)
		}
		w.rescan()
		return
	}
	w.sameRes(where, res, &o)
	w.same(where, o)
	w.compareOp(where)
	w.compareObj(where)
	w.rescan()
}

func TestObjectOperationsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 3, worlds, 301, 302, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newObjWorld(t, emu, r)
			w.rescan()
			for n := 0; n < 300; n++ {
				w.objStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
}
