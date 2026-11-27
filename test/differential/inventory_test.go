package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// invSrv acrescenta ao infoSrv as paredes com gancho, um objeto que se
// pendura e dois disfarces (um com o alvo inválido).
var invSrv = infoSrv + `TypeID = 4400
Name = "a wall"
Flags = {HookSouth, Unmove}
TypeID = 4401
Name = "a wall"
Flags = {HookEast, Unmove}
TypeID = 4402
Name = "a picture"
Flags = {Hang, Take}
Attributes = {Weight=500}
TypeID = 4403
Name = "a strange key"
Flags = {Disguise, Take}
Attributes = {DisguiseTarget=135, Weight=100}
TypeID = 4404
Name = "a broken thing"
Flags = {Disguise, Take}
Attributes = {DisguiseTarget=9999}
`

// Os campos de TCreature/TPlayer que a fatia 2 lê.
const (
	icPos     = 0x270
	icType    = 0x28c
	icName    = 0x214
	icObject  = 0x2d0
	icOpen    = 0xca0 // TPlayer.OpenContainer[16]
	icSize    = 0x1000
	invRanges = 7
)

// invWorld é o mundo da fatia 1 com criaturas para GetCreature(id).
type invWorld struct {
	*infoWorld
	creatures map[uint32]*objectinfo.Creature
	ids       []uint32
	bad       map[uint32]bool // CrObject que não existe
	walls     [][3]int32      // campos com gancho
}

func newInvWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *invWorld {
	t.Helper()
	w := &invWorld{infoWorld: newInfoWorldSrv(t, emu, r, invSrv), creatures: map[uint32]*objectinfo.Creature{},
		bad: map[uint32]bool{}}
	w.info.Creature = func(id uint32) *objectinfo.Creature { return w.creatures[id] }
	if err := emu.Stub("_Z11GetCreaturem"); err != nil { // o mundo novo reinicia o emulador
		t.Fatal(err)
	}
	// paredes com gancho e quadros pendurados; disfarces no chão e nos corpos
	for _, f := range w.fields {
		con := w.st.MapContainer(f[0], f[1], f[2])
		if r.IntN(2) == 0 {
			w.add(con, []int32{4400, 4401}[r.IntN(2)])
			w.walls = append(w.walls, f)
		}
		for k := r.IntN(3); k > 0; k-- {
			w.add(con, []int32{4402, 4402, 4403, 4404}[r.IntN(4)])
		}
	}
	var containers []world.Object
	for _, o := range w.objs {
		if tp := w.st.Type(o).ID(); tp == 136 || tp == 137 {
			containers = append(containers, o)
		}
	}
	byID := map[string]any{}
	for cr, id := range w.crIDs {
		c := &objectinfo.Creature{Object: cr, Player: r.IntN(3) != 0,
			Name: []string{"Bubble", "a rat", "Hagbard"}[r.IntN(3)]}
		switch r.IntN(12) {
		case 0:
			c.Object = world.None
		case 1:
			c.Object = world.Object(8888888) // não existe
			w.bad[id] = true
		}
		x, y, z := w.st.Coordinates(cr)
		c.X, c.Y, c.Z = x+int32(r.IntN(9))-4, y+int32(r.IntN(9))-4, z
		if r.IntN(6) == 0 {
			c.Z++
		}
		for i := range c.OpenContainers {
			if len(containers) > 0 && r.IntN(3) == 0 {
				c.OpenContainers[i] = containers[r.IntN(len(containers))]
			}
		}
		mem := make([]byte, icSize)
		put := func(off int, v uint32) { binary.LittleEndian.PutUint32(mem[off:], v) }
		put(icObject, uint32(c.Object))
		if !c.Player {
			put(icType, 1)
		}
		copy(mem[icName:icName+29], c.Name)
		put(icPos, uint32(c.X))
		put(icPos+4, uint32(c.Y))
		put(icPos+8, uint32(c.Z))
		for i, o := range c.OpenContainers {
			put(icOpen+4*i, uint32(o))
		}
		addr, err := emu.Alloc(icSize, mem)
		if err != nil {
			t.Fatal(err)
		}
		w.creatures[id] = c
		byID[fmt.Sprint(id)] = addr
		w.ids = append(w.ids, id)
	}
	if err := emu.QMData(map[string]any{"GetCreature": w.crByObj, "GetCreatureID": byID}); err != nil {
		t.Fatal(err)
	}
	return w
}

// id é uma criatura posta ou uma que não existe.
func (w *invWorld) id(r *rand.Rand, safe bool) uint32 {
	if r.IntN(20) == 0 {
		return 0 // nenhuma criatura (ObjectAccessible: o que está no chão é "dele")
	}
	if len(w.ids) == 0 || r.IntN(10) == 0 {
		return 5000 + r.Uint32N(10)
	}
	for k := 0; k < 4; k++ {
		id := w.ids[r.IntN(len(w.ids))]
		if !safe || !w.bad[id] {
			return id
		}
	}
	return 5000
}

// tp é um tipo para procurar.
func (w *invWorld) tp(r *rand.Rand) item.ObjectType {
	return w.cat.Type([]int32{0, 130, 131, 133, 133, 135, 135, 136, 137, 142, 4402, 4403, 4404, 110, 99}[r.IntN(15)])
}

// pos é uma posição do corpo, uma janela ou um valor inválido.
func invPos(r *rand.Rand) int32 {
	switch r.IntN(4) {
	case 0:
		return []int32{0, 11, 63, 80, -1, -64, 100}[r.IntN(7)]
	case 1:
		return 64 + int32(r.IntN(16))
	}
	return 1 + int32(r.IntN(10))
}

// existing é um objeto posto (sem os que não existem), ou NONE.
func (w *invWorld) existing(r *rand.Rand) world.Object {
	if r.IntN(15) == 0 {
		return world.None
	}
	return w.objs[r.IntN(len(w.objs))]
}

func (w *invWorld) opInv(r *rand.Rand, where string) {
	t := w.t
	b := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}
	sameObj := func(what string, g world.Object, o emuclient.Result) {
		t.Helper()
		if world.Object(o.OutInt(0)) != g {
			t.Fatalf("%s %s: Go %d, original %d", where, what, g, o.OutInt(0))
		}
		w.same(where+" "+what, o)
	}
	switch r.IntN(11) {
	case 0:
		id, pos := w.id(r, false), invPos(r)
		sameObj(fmt.Sprintf("GetBodyContainer(%d,%d)", id, pos), w.info.BodyContainer(id, pos),
			call(t, w.emu, "_Z16GetBodyContainermi", emuclient.Out("u32"), id, int(pos)))
	case 1:
		id, pos := w.id(r, false), invPos(r)
		sameObj(fmt.Sprintf("GetBodyObject(%d,%d)", id, pos), w.info.BodyObject(id, pos),
			call(t, w.emu, "_Z13GetBodyObjectmi", emuclient.Out("u32"), id, int(pos)))
	case 2:
		id := w.id(r, false)
		x, y, z := w.field(r)
		if r.IntN(2) == 0 {
			x, y = 0xffff, invPos(r)
		}
		sameObj(fmt.Sprintf("GetContainer(%d,%d,%d,%d)", id, x, y, z), w.info.Container(id, x, y, z),
			call(t, w.emu, "_Z12GetContainermiii", emuclient.Out("u32"), id, int(x), int(y), int(z)))
	case 3:
		id := w.id(r, false)
		x, y, z := w.field(r)
		rnum := []int32{-1, 0, 1, 2, 5, -2}[r.IntN(6)]
		if r.IntN(2) == 0 {
			x, y = 0xffff, invPos(r)
			if r.IntN(8) == 0 {
				y = 0
			}
		}
		tp := w.tp(r)
		sameObj(fmt.Sprintf("GetObject(%d,%d,%d,%d,%d,%d)", id, x, y, z, rnum, tp.ID()), w.info.Object(id, x, y, z, rnum, tp),
			call(t, w.emu, "_Z9GetObjectmiiii10ObjectType", emuclient.Out("u32"), id, int(x), int(y), int(z), int(rnum),
				emuclient.Bytes(le32(tp.ID()))))
	case 4:
		obj, tp := w.existing(r), w.tp(r)
		value := uint32(r.IntN(14))
		rec := r.IntN(2) == 0
		sameObj(fmt.Sprintf("GetRowObject(%d,%d,%d,%v)", obj, tp.ID(), value, rec), w.info.RowObject(obj, tp, value, rec),
			call(t, w.emu, "_Z12GetRowObject6Object10ObjectTypemb", emuclient.Out("u32"), w.objArg(obj),
				emuclient.Bytes(le32(tp.ID())), value, b(rec)))
	case 5:
		id, tp := w.id(r, true), w.tp(r)
		value := uint32(r.IntN(14))
		sameObj(fmt.Sprintf("GetInventoryObject(%d,%d,%d)", id, tp.ID(), value), w.info.InventoryObject(id, tp, value),
			call(t, w.emu, "_Z18GetInventoryObjectm10ObjectTypem", emuclient.Out("u32"), id, emuclient.Bytes(le32(tp.ID())), value))
	case 6:
		id, tp := w.id(r, true), w.tp(r)
		value := uint32(r.IntN(14))
		w.sameInt(fmt.Sprintf("%s CountInventoryObjects(%d,%d,%d)", where, id, tp.ID(), value), int64(w.info.CountInventory(id, tp, value)),
			call(t, w.emu, "_Z21CountInventoryObjectsm10ObjectTypem", id, emuclient.Bytes(le32(tp.ID())), value))
	case 7:
		id := w.id(r, true)
		w.sameInt(fmt.Sprintf("%s CountInventoryMoney(%d)", where, id), int64(w.info.InventoryMoney(id)),
			call(t, w.emu, "_Z19CountInventoryMoneym", id))
	case 8:
		id := w.id(r, true)
		w.sameInt(fmt.Sprintf("%s GetInventoryWeight(%d)", where, id), int64(w.info.InventoryWeight(id)),
			call(t, w.emu, "_Z18GetInventoryWeightm", id))
	case 9, 10:
		id, obj := w.id(r, false), w.pick(r)
		if r.IntN(3) == 0 && len(w.walls) > 0 { // um quadro numa parede com gancho
			f := w.walls[r.IntN(len(w.walls))]
			if o := w.st.FirstObjectOfType(f[0], f[1], f[2], w.cat.Type(4402)); o != world.None {
				obj = o
			}
		}
		rng := int32(r.IntN(invRanges)) - 1
		fn, name, acc := "_Z13ObjectInRangem6Objecti", "ObjectInRange", r.IntN(3) != 0
		if acc {
			fn, name = "_Z16ObjectAccessiblem6Objecti", "ObjectAccessible"
		}
		var got bool
		if acc {
			got = w.info.Accessible(id, obj, rng)
		} else {
			got = w.info.InRange(id, obj, rng)
		}
		o := call(t, w.emu, fn, id, w.objArg(obj), int(rng))
		if (o.EAX&0xff != 0) != got {
			t.Fatalf("%s %s(%d,%d,%d): Go %v, original %d", where, name, id, obj, rng, got, o.EAX&0xff)
		}
		w.same(fmt.Sprintf("%s %s(%d,%d,%d)", where, name, id, obj, rng), o)
	}
}

func TestInventoryAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(171, 172))
	worlds := 60
	if testing.Short() {
		worlds = 8
	}
	ops := 0
	for k := 0; k < worlds; k++ {
		w := newInvWorld(t, emu, r)
		for n := 0; n < 300; n++ {
			w.opInv(r, fmt.Sprintf("mundo %d op %d", k, n))
			ops++
		}
		w.compareState(fmt.Sprintf("mundo %d fim", k))
	}
	t.Logf("%d mundos, %d consultas", worlds, ops)
}
