package differential

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// infoSrv tem as posições do corpo (1–10), moedas, recipientes e poças de
// líquido, chaves, sacolas, baús, pilhas com altura e os corpos de peso
// fixo.
var infoSrv = func() string {
	var body strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&body, "TypeID = %d\nFlags = {Container}\n", i)
	}
	return strings.Replace(mapObjectsSrv, "TypeID = 99\n", body.String()+"TypeID = 99\n", 1) + `TypeID = 130
Name = "a gold coin"
Flags = {Cumulative, Take}
Attributes = {Weight=10, Meaning=1}
TypeID = 131
Name = "a platinum coin"
Flags = {Cumulative, Take}
Attributes = {Weight=10, Meaning=2}
TypeID = 132
Name = "a crystal coin"
Flags = {Cumulative, Take}
Attributes = {Weight=10, Meaning=3}
TypeID = 133
Name = "a vial"
Description = "It is a small glass vial."
Flags = {LiquidContainer, Take}
Attributes = {Weight=180}
TypeID = 134
Name = "a puddle"
Flags = {LiquidPool, Bottom}
TypeID = 135
Name = "a key"
Flags = {Key, Take}
Attributes = {Weight=100}
TypeID = 136
Name = "a bag"
Flags = {Container, Take}
Attributes = {Weight=800}
TypeID = 137
Name = "a treasure chest"
Flags = {Chest, Take}
Attributes = {Weight=1500}
TypeID = 138
Name = "a parcel box"
Flags = {Height, Take}
Attributes = {Weight=2000, Elevation=8}
TypeID = 139
Name = "a pile of stones"
Flags = {Height, Unmove}
Attributes = {Elevation=4}
TypeID = 140
Name = "a carpet"
Flags = {Clip}
TypeID = 141
Name = "an arch"
Flags = {Top}
TypeID = 142
Name = "a knife"
Flags = {Take}
Attributes = {Weight=250}
TypeID = 2904
Name = "a dead rat"
TypeID = 3458
Name = "a dead troll"
TypeID = 3510
Name = "a dead dwarf"
TypeID = 4311
Name = "a dead dragon"
`
}()

type infoWorld struct {
	*houseWorld
	info     objectinfo.Info
	objs     []world.Object // tudo o que foi posto
	creature map[world.Object]string
	fields   [][3]int32
	crIDs    map[world.Object]uint32 // o ID de cada criatura posta
	crByObj  map[string]any          // o QMData de GetCreature(Object)
}

func (w *infoWorld) objArg(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

func (w *infoWorld) add(con world.Object, tp int32) world.Object {
	t := w.t
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	w.objs = append(w.objs, obj)
	return obj
}

func (w *infoWorld) setAttr(obj world.Object, a item.InstanceAttribute, v uint32) {
	w.st.SetAttribute(obj, a, v)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(obj), int32(a), v))
}

// item põe um objeto com atributos aleatórios (e, num container, coisas
// dentro).
func (w *infoWorld) item(r *rand.Rand, con world.Object, depth int) {
	tp := []int32{130, 130, 131, 132, 133, 135, 136, 136, 137, 138, 142, 101, 105, 2904, 3458, 3510, 4311}[r.IntN(17)]
	obj := w.add(con, tp)
	switch tp {
	case 130, 131, 132:
		w.setAttr(obj, item.InstanceAmount, uint32(1+r.IntN(100)))
	case 133:
		w.setAttr(obj, item.InstanceContainerLiquidType, uint32(r.IntN(14)))
	case 135:
		w.setAttr(obj, item.InstanceKeyNumber, uint32(r.IntN(4)))
	case 136, 137:
		if depth < 3 {
			for n := r.IntN(4); n > 0; n-- {
				w.item(r, obj, depth+1)
			}
		}
	}
}

func newInfoWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *infoWorld {
	t.Helper()
	return newInfoWorldSrv(t, emu, r, infoSrv)
}

func newInfoWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *infoWorld {
	t.Helper()
	w := &infoWorld{houseWorld: newHouseWorld(t, emu, srv), creature: map[world.Object]string{},
		crIDs: map[world.Object]uint32{}}
	if err := emu.Stub("_Z11GetCreature6Object"); err != nil {
		t.Fatal(err)
	}
	w.info = objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.log,
		CreatureName: func(obj world.Object) (string, bool) { s, ok := w.creature[obj]; return s, ok }}
	creatures := map[string]any{}
	for n := 6 + r.IntN(8); n > 0; n-- {
		x, y := int32(32000+r.IntN(64)), int32(32000+r.IntN(32))
		w.fields = append(w.fields, [3]int32{x, y, 7})
		con := w.st.MapContainer(x, y, 7)
		w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
		if r.IntN(3) == 0 {
			w.objs = append(w.objs, con) // o container do campo também é consultado
		}
		for _, tp := range []int32{110, 134, 140, 107} { // chão, poça, tapete, poça de baixo
			if r.IntN(3) == 0 {
				obj := w.add(con, tp)
				if tp == 134 {
					w.setAttr(obj, item.InstancePoolLiquidType, uint32(r.IntN(14)))
				}
			}
		}
		for k := r.IntN(5); k > 0; k-- {
			w.item(r, con, 0)
		}
		for k := r.IntN(3); k > 0; k-- {
			w.add(con, []int32{138, 139, 141}[r.IntN(3)])
		}
		if r.IntN(2) == 0 { // uma criatura com coisas no corpo
			id := uint32(1 + r.IntN(1000))
			cr := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
			o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(99)), int(id))
			if world.Object(o.OutInt(0)) != cr {
				t.Fatalf("SetObject: Go %d, original %d", cr, o.OutInt(0))
			}
			w.same("SetObject", o)
			w.objs = append(w.objs, cr)
			w.crIDs[cr] = id
			for k := r.IntN(4); k > 0; k-- {
				body := w.add(cr, int32(1+r.IntN(10)))
				for j := r.IntN(3); j > 0; j-- {
					w.item(r, body, 1)
				}
			}
			if r.IntN(4) != 0 { // às vezes a criatura não existe para GetCreature
				name := []string{"Bubble", "a rat", "Eternal Oblivion", "orc spearman",
					"a creature with a name much longer than fifty bytes, cut"}[r.IntN(5)]
				w.creature[cr] = name
				b := make([]byte, 0x300)
				copy(b[0x214:], name)
				addr, err := emu.Alloc(len(b), b)
				if err != nil {
					t.Fatal(err)
				}
				creatures[fmt.Sprint(uint32(cr))] = addr
			}
		}
	}
	if err := emu.QMData(map[string]any{"GetCreature": creatures}); err != nil {
		t.Fatal(err)
	}
	w.crByObj = creatures
	return w
}

// pick escolhe um objeto posto, NONE ou um que não existe.
func (w *infoWorld) pick(r *rand.Rand) world.Object {
	switch r.IntN(20) {
	case 0:
		return world.None
	case 1:
		return world.Object(9999999)
	}
	return w.objs[r.IntN(len(w.objs))]
}

func (w *infoWorld) field(r *rand.Rand) (int32, int32, int32) {
	f := w.fields[r.IntN(len(w.fields))]
	if r.IntN(8) == 0 {
		return f[0] + 1, f[1], f[2]
	}
	return f[0], f[1], f[2]
}

func (w *infoWorld) sameInt(where string, got int64, o emuclient.Result) {
	w.t.Helper()
	if int32(o.EAX) != int32(got) {
		w.t.Fatalf("%s: Go %d, original %d", where, int32(got), int32(o.EAX))
	}
	w.same(where, o)
}

func (w *infoWorld) sameStr(where string, got string, ok bool, o emuclient.Result) {
	w.t.Helper()
	if (o.RetStr != nil) != ok || (ok && *o.RetStr != got) {
		w.t.Fatalf("%s: Go %q (%v), original %v", where, got, ok, o.RetStr)
	}
	w.same(where, o)
}

func (w *infoWorld) callStr(fn string, args ...any) emuclient.Result {
	o, err := w.emu.CallString(fn, args...)
	if err != nil {
		w.t.Fatal(err)
	}
	return o
}

func (w *infoWorld) op(r *rand.Rand, where string) {
	t := w.t
	switch k := r.IntN(18); k {
	case 0:
		obj := w.pick(r)
		if obj == 9999999 || obj == world.None {
			obj = w.objs[0] // GetName não confere se o objeto existe
		}
		w.sameStr(fmt.Sprintf("%s GetName(%d)", where, obj), w.info.Name(obj), true, w.callStr("_Z7GetName6Object", w.objArg(obj)))
	case 1:
		obj := w.pick(r)
		s, ok := w.info.Description(obj)
		w.sameStr(fmt.Sprintf("%s GetInfo(%d)", where, obj), s, ok, w.callStr("_Z7GetInfo6Object", w.objArg(obj)))
	case 2:
		obj, n := w.pick(r), int32([]int{-1, -1, -2, 0, 1, 7, 100}[r.IntN(7)])
		w.sameInt(fmt.Sprintf("%s GetWeight(%d, %d)", where, obj, n), int64(w.info.Weight(obj, n)), call(t, w.emu, "_Z9GetWeight6Objecti", w.objArg(obj), int(n)))
	case 3:
		obj := w.pick(r)
		if obj == 9999999 {
			obj = world.None
		}
		w.sameInt(fmt.Sprintf("%s GetRowWeight(%d)", where, obj), int64(w.info.RowWeight(obj)), call(t, w.emu, "_Z12GetRowWeight6Object", w.objArg(obj)))
	case 4:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s GetCompleteWeight(%d)", where, obj), int64(w.info.CompleteWeight(obj)), call(t, w.emu, "_Z17GetCompleteWeight6Object", w.objArg(obj)))
	case 5:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s GetObjectCreatureID(%d)", where, obj), int64(w.info.CreatureID(obj)), call(t, w.emu, "_Z19GetObjectCreatureID6Object", w.objArg(obj)))
	case 6:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s GetObjectBodyPosition(%d)", where, obj), int64(w.info.BodyPosition(obj)), call(t, w.emu, "_Z21GetObjectBodyPosition6Object", w.objArg(obj)))
	case 7:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s GetObjectRNum(%d)", where, obj), int64(w.info.RNum(obj)), call(t, w.emu, "_Z13GetObjectRNum6Object", w.objArg(obj)))
	case 8:
		l := uint32(int32(r.IntN(16)) - 1)
		w.sameStr(fmt.Sprintf("%s GetLiquidName(%d)", where, int32(l)), w.info.LiquidName(l), true, w.callStr("_Z13GetLiquidNamem", int(int32(l))))
		w.sameInt(fmt.Sprintf("%s GetLiquidColor(%d)", where, int32(l)), int64(w.info.LiquidColor(l)), call(t, w.emu, "_Z14GetLiquidColorm", int(int32(l))))
	case 9:
		a, b := w.pick(r), w.pick(r)
		w.sameInt(fmt.Sprintf("%s ObjectDistance(%d, %d)", where, a, b), int64(w.info.Distance(a, b)), call(t, w.emu, "_Z14ObjectDistance6ObjectS_", w.objArg(a), w.objArg(b)))
	case 10:
		x, y, z := w.field(r)
		move := r.IntN(2) == 0
		got := w.info.TopObject(x, y, z, move)
		o := call(t, w.emu, "_Z12GetTopObjectiiib", emuclient.Out("u32"), int(x), int(y), int(z), map[bool]int{true: 1, false: 0}[move])
		if world.Object(o.OutInt(0)) != got {
			t.Fatalf("%s GetTopObject(%d,%d,%d,%v): Go %d, original %d", where, x, y, z, move, got, o.OutInt(0))
		}
		w.same(where+" GetTopObject", o)
	case 11:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s CountObjectsInContainer(%d)", where, obj), int64(w.info.CountInContainer(obj)), call(t, w.emu, "_Z23CountObjectsInContainer6Object", w.objArg(obj)))
	case 12:
		obj := w.pick(r)
		w.sameInt(fmt.Sprintf("%s CountObjects(%d)", where, obj), int64(w.info.CountAll(obj)), call(t, w.emu, "_Z12CountObjects6Object", w.objArg(obj)))
	case 13, 14:
		first := w.pick(r)
		if r.IntN(2) == 0 { // a lista de um campo
			x, y, z := w.field(r)
			first = w.st.FirstObject(x, y, z)
			w.same("GetFirstObject", call(t, w.emu, "_Z14GetFirstObjectiii", emuclient.Out("u32"), int(x), int(y), int(z)))
		}
		tp := []int32{130, 131, 133, 135, 136, 142, 1}[r.IntN(7)]
		v := uint32(r.IntN(4))
		got := w.info.Count(first, w.cat.Type(tp), v)
		w.sameInt(fmt.Sprintf("%s CountObjects(%d, %d, %d)", where, first, tp, v), int64(got),
			call(t, w.emu, "_Z12CountObjects6Object10ObjectTypem", w.objArg(first), emuclient.Bytes(le32(tp)), int(v)))
	case 15:
		first := w.pick(r)
		if r.IntN(2) == 0 {
			x, y, z := w.field(r)
			first = w.st.FirstObject(x, y, z)
			w.same("GetFirstObject", call(t, w.emu, "_Z14GetFirstObjectiii", emuclient.Out("u32"), int(x), int(y), int(z)))
		}
		w.sameInt(fmt.Sprintf("%s CountMoney(%d)", where, first), int64(w.info.Money(first)), call(t, w.emu, "_Z10CountMoney6Object", w.objArg(first)))
	case 16:
		amount := int32(r.IntN(60000))
		if r.IntN(10) == 0 {
			amount = int32(r.IntN(3)) * 10000
		}
		c := [3]int32{int32(r.IntN(200)), int32(r.IntN(30)), int32(r.IntN(6))}
		exact := [3]int32{amount % 100, amount / 100 % 100, amount / 10000}
		switch r.IntN(6) { // poucas moedas grandes ou médias: as outras cobrem
		case 2: // exatamente o valor, moeda por moeda (as fronteiras do troco)
			c = exact
		case 3: // exato, com uma das moedas trocada pela de baixo ou com uma a mais
			c = exact
			switch r.IntN(4) {
			case 0:
				c[2], c[1] = c[2]-1, c[1]+100
			case 1:
				c[1], c[0] = c[1]-1, c[0]+100
			case 2:
				c[r.IntN(3)]++
			default:
				c[0] += int32(r.IntN(2))
			}
		case 0:
			c = [3]int32{int32(r.IntN(200)), int32(100 + r.IntN(600)), int32(r.IntN(2))}
		case 1:
			c = [3]int32{int32(100 + r.IntN(20000)), int32(r.IntN(3)), int32(r.IntN(8))}
		}
		g := c
		w.info.Change(amount, &g[0], &g[1], &g[2])
		o := call(t, w.emu, "_Z15CalculateChangeiRiS_S_", int(amount), emuclient.OutInit("i32", int64(c[0])),
			emuclient.OutInit("i32", int64(c[1])), emuclient.OutInit("i32", int64(c[2])))
		got := [3]int32{int32(o.OutInt(0)), int32(o.OutInt(1)), int32(o.OutInt(2))}
		if got != g {
			t.Fatalf("%s CalculateChange(%d, %v): Go %v, original %v", where, amount, c, g, got)
		}
		w.same(where+" CalculateChange", o)
	default:
		x, y, z := w.field(r)
		w.sameInt(fmt.Sprintf("%s GetHeight(%d,%d,%d)", where, x, y, z), int64(w.info.Height(x, y, z)), call(t, w.emu, "_Z9GetHeightiii", int(x), int(y), int(z)))
	}
}

func TestObjectInfoAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(151, 152))
	worlds := max(cases(t)/200, 6)
	ops := 0
	for k := 0; k < worlds; k++ {
		w := newInfoWorld(t, emu, r)
		for n := 0; n < 200; n++ {
			w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			ops++
		}
		w.compareState(fmt.Sprintf("mundo %d fim", k))
	}
	t.Logf("%d mundos, %d consultas", worlds, ops)
}
