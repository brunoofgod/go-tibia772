package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O mapa no protocolo (sending.c, fatia 2a): SendMapObject, SendMapPoint,
// as telas, os campos e o movimento, no mapa das caixas, com o mapa,
// GetObjectRNum e GetLiquidColor de verdade, e a posição e a visão da
// conexão, as criaturas conhecidas, GetCreature, a vida, a velocidade, a
// luz e as marcas como stubs.

var sendMapSrv = depotSrv + `TypeID = 190
Name = "a disguised trap"
Flags = {Disguise}
Attributes = {DisguiseTarget=110}
TypeID = 191
Name = "a vial"
Flags = {LiquidContainer, Take}
TypeID = 192
Name = "a puddle"
Flags = {LiquidPool, Bottom}
TypeID = 193
Name = "a fake bag"
Flags = {Container, Disguise, Take}
Attributes = {DisguiseTarget=100, Capacity=8}
TypeID = 194
Name = "a letter"
Flags = {Write, Text, Take}
Attributes = {MaxLength=200}
TypeID = 195
Name = "a parchment"
Flags = {WriteOnce, Text}
Attributes = {MaxLengthOnce=1}
TypeID = 196
Name = "a spellbook"
Flags = {Information, Text, Take}
Attributes = {InformationType=4}
TypeID = 197
Name = "a sign"
Flags = {Information, Text}
Attributes = {InformationType=2}
TypeID = 198
Name = "a blackboard"
Flags = {Write, Text, Disguise}
Attributes = {MaxLength=0, DisguiseTarget=194}
TypeID = 199
Name = "a guestbook"
Flags = {WriteOnce, Text}
Attributes = {MaxLengthOnce=300}
TypeID = 200
Name = "a scroll"
Flags = {Information, Text}
Attributes = {InformationType=3}
`

const (
	smConnSize  = 0x4880
	smView      = 0x4864
	smCrSize    = 0x400
	smCrID      = 0x208
	smCrName    = 0x214
	smCrOutfit  = 0x25c
	smCrPos     = 0x270
	smCrDir     = 0x284
	smCrType    = 0x28c
	smCrObject  = 0x2d0
	smPlayerObj = 0x7700 // o TPlayer da conexão (só o endereço importa)
)

type smWorld struct {
	*depotWorld
	sd      *sdWorld
	cr      []*creature.Creature
	crAddr  map[*creature.Creature]uint32
	crByObj map[world.Object]*creature.Creature
	objs    []world.Object
	health  map[*creature.Creature]int32
	speed   map[*creature.Creature]int32
	light   map[*creature.Creature][2]int32
	pk      map[*creature.Creature]uint8
	party   map[*creature.Creature]uint8
	known   map[uint32]int32
	newSq   []int32
	pos     [3]int32
	view    [4]int32 // dx, dy, w, h
	seed    int32
}

func newSmWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *smWorld {
	t.Helper()
	w := &smWorld{depotWorld: &depotWorld{houseWorld: newHouseWorld(t, emu, sendMapSrv)},
		crAddr: map[*creature.Creature]uint32{}, crByObj: map[world.Object]*creature.Creature{}}
	w.sd = newSdWorldN(t, emu, r, 1, smConnSize)
	for _, fn := range []string{"_ZN11TConnection13KnownCreatureEmb", "_ZN11TConnection16NewKnownCreatureEm",
		"_ZN11TConnection11GetPositionERiS0_S0_", "_ZN11TConnection9IsVisibleEiii", "_ZN11TConnection9GetPlayerEv",
		"_Z11GetCreature6Object", "_Z11GetCreaturem", "_ZN9TCreature9GetHealthEv", "_ZN9TCreature8GetSpeedEv",
		"_Z16GetCreatureLightmRiS_", "_ZN7TPlayer12GetPartyMarkEPS_", "_ZN7TPlayer20GetPlayerkillingMarkEPS_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// as coisas nos campos
	for n := 0; n < 120; n++ {
		x, y := 32000+r.Int32N(24), 32000+r.Int32N(20)
		tp := []int32{boxType, coinType, 104, 108, 110, 190, 191, 192, 120}[r.IntN(9)]
		o := w.place(x, y, 7, tp)
		switch tp {
		case coinType:
			w.setAttr(o, item.InstanceAmount, uint32(1+r.IntN(100)))
		case 191:
			w.setAttr(o, item.InstanceContainerLiquidType, uint32(r.IntN(14)))
		case 192:
			w.setAttr(o, item.InstancePoolLiquidType, uint32(r.IntN(14)))
		}
		w.objs = append(w.objs, o)
	}
	// um campo cheio (mais de 10 objetos: o corte e a posição além da 9ª)
	for n := 0; n < 13; n++ {
		w.objs = append(w.objs, w.place(32003, 32003, 7, []int32{104, 108, 191}[r.IntN(3)]))
	}
	// um objeto de criatura sem criatura
	{
		con := w.st.MapContainer(32005, 32004, 7)
		obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), 0x4fffffff)
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(item.CreatureContainer)), 0x4fffffff)
		if world.Object(o.OutInt(0)) != obj {
			t.Fatalf("SetObject: Go %d, original %d", obj, o.OutInt(0))
		}
		w.same("SetObject", o)
		w.objs = append(w.objs, obj)
	}
	// as criaturas: o objeto no mapa e o TCreature no emulador
	names := []string{"a rat", "Bob", "Sir Lancelot of the Lake", "troll", "an old dragon", "Gamemaster Ana"}
	for k := 0; k < 8; k++ {
		c := &creature.Creature{ID: uint32(0x40000010 + k), Name: names[r.IntN(len(names))],
			Type: creature.Type(r.IntN(3)), Direction: r.Int32N(4)}
		c.Position = world.Point{X: 32000 + r.Int32N(24), Y: 32000 + r.Int32N(20), Z: 7}
		if k == 0 { // atrás de 11 poças: a posição no campo passa da 9ª
			c.Position = world.Point{X: 32010, Y: 32010, Z: 7}
			for n := 0; n < 11; n++ {
				w.objs = append(w.objs, w.place(32010, 32010, 7, 192))
			}
		}
		if r.IntN(3) == 0 {
			c.Outfit = creature.Outfit{ObjectType: uint16(r.IntN(3000))}
		} else {
			c.Outfit = creature.Outfit{ID: []int32{1, 1 + r.Int32N(300)}[r.IntN(2)], Colors: [4]byte{byte(r.IntN(133)), byte(r.IntN(133)), byte(r.IntN(133)), byte(r.IntN(133))}}
		}
		con := w.st.MapContainer(c.Position.X, c.Position.Y, 7)
		c.Object = w.st.Put(con, w.cat.Type(item.CreatureContainer), c.ID)
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(item.CreatureContainer)), int(c.ID))
		if world.Object(o.OutInt(0)) != c.Object {
			t.Fatalf("SetObject: Go %d, original %d", c.Object, o.OutInt(0))
		}
		w.same("SetObject", o)
		mem := make([]byte, smCrSize)
		binary.LittleEndian.PutUint32(mem[smCrID:], c.ID)
		copy(mem[smCrName:smCrName+29], c.Name)
		binary.LittleEndian.PutUint32(mem[smCrOutfit:], uint32(c.Outfit.ID))
		if c.Outfit.ID != 0 {
			copy(mem[smCrOutfit+4:], c.Outfit.Colors[:])
		} else {
			binary.LittleEndian.PutUint16(mem[smCrOutfit+4:], c.Outfit.ObjectType)
		}
		for i, v := range []int32{c.Position.X, c.Position.Y, c.Position.Z} {
			binary.LittleEndian.PutUint32(mem[smCrPos+4*i:], uint32(v))
		}
		mem[smCrDir] = byte(c.Direction)
		binary.LittleEndian.PutUint32(mem[smCrType:], uint32(c.Type))
		binary.LittleEndian.PutUint32(mem[smCrObject:], uint32(c.Object))
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.cr = append(w.cr, c)
		w.crAddr[c], w.crByObj[c.Object] = a, c
		w.objs = append(w.objs, c.Object)
	}
	return w
}

func (w *smWorld) setAttr(o world.Object, a item.InstanceAttribute, v uint32) {
	w.st.SetAttribute(o, a, v)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o), int32(a), v))
}

// smViewer é a conexão do teste.
type smViewer struct {
	connection.Sender
	w *smWorld
}

func (v smViewer) Position() (x, y, z int32)  { return v.w.pos[0], v.w.pos[1], v.w.pos[2] }
func (v smViewer) ViewOrigin() (dx, dy int32) { return v.w.view[0], v.w.view[1] }
func (v smViewer) ViewSize() (wd, ht int32)   { return v.w.view[2], v.w.view[3] }
func (v smViewer) conn() uint32               { return v.w.sd.addr[0] }
func (v smViewer) KnownCreature(id uint32, update bool) int32 {
	v.w.sd.log.calls = append(v.w.sd.log.calls, canon(map[string]any{"fn": "KnownCreature", "conn": v.conn(), "id": id,
		"flag": b01(update)}))
	return v.w.known[id]
}
func (v smViewer) NewKnownCreature(id uint32) uint32 {
	v.w.sd.log.calls = append(v.w.sd.log.calls, canon(map[string]any{"fn": "NewKnownCreature", "conn": v.conn(), "id": id}))
	return uint32(popInt(&v.w.newSq))
}
func (v smViewer) IsVisible(x, y, z int32) bool {
	v.w.sd.log.calls = append(v.w.sd.log.calls, canon(map[string]any{"fn": "IsVisible", "conn": v.conn(), "x": x, "y": y, "z": z}))
	return (int64(v.conn())+31*int64(x)+17*int64(y)+7*int64(z)+int64(v.w.seed))%4 != 0
}

// smEnv é o mundo dos pacotes do mapa.
type smEnv struct{ w *smWorld }

func (e smEnv) info() objectinfo.Info {
	return objectinfo.Info{Store: e.w.st, Catalog: e.w.cat, Log: e.w.sd.log}
}
func (e smEnv) Error(text string)                                    { e.w.sd.log.Error(text) }
func (e smEnv) Exists(obj world.Object) bool                         { return e.w.st.Exists(obj) }
func (e smEnv) Type(obj world.Object) item.ObjectType                { return e.w.st.Type(obj) }
func (e smEnv) FirstObject(x, y, z int32) world.Object               { return e.w.st.FirstObject(x, y, z) }
func (e smEnv) Next(obj world.Object) world.Object                   { return e.w.st.Next(obj) }
func (e smEnv) RNum(obj world.Object) int32                          { return e.info().RNum(obj) }
func (e smEnv) LiquidColor(l uint32) int32                           { return e.info().LiquidColor(l) }
func (e smEnv) CreatureByObject(obj world.Object) *creature.Creature { return e.w.crByObj[obj] }
func (e smEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.w.st.Attribute(obj, a)
}
func (e smEnv) CreatureByID(id uint32) *creature.Creature {
	for _, c := range e.w.cr {
		if c.ID == id {
			return c
		}
	}
	return nil
}
func (e smEnv) Health(c *creature.Creature) int32                             { return e.w.health[c] }
func (e smEnv) Speed(c *creature.Creature) int32                              { return e.w.speed[c] }
func (e smEnv) Light(c *creature.Creature) (int32, int32)                     { l := e.w.light[c]; return l[0], l[1] }
func (e smEnv) PlayerkillingMark(c *creature.Creature, _ encode.Viewer) uint8 { return e.w.pk[c] }
func (e smEnv) PartyMark(c *creature.Creature, _ encode.Viewer) uint8         { return e.w.party[c] }

func (w *smWorld) smQM() { w.smExtra(nil) }

// smExtra manda os dados de QM do mapa mais extra (que vence) e a janela.
func (w *smWorld) smExtra(extra map[string]any) {
	conn := w.sd.addr[0]
	byObj, byID, health, speed, light, pk, party, known := map[string]any{}, map[string]any{}, map[string]any{},
		map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	for _, c := range w.cr {
		a := w.crAddr[c]
		byObj[fmt.Sprint(uint32(c.Object))], byID[fmt.Sprint(c.ID)] = a, a
		health[fmt.Sprint(a)], speed[fmt.Sprint(a)] = w.health[c], w.speed[c]
		light[fmt.Sprint(c.ID)] = []int32{w.light[c][0], w.light[c][1]}
		pk[fmt.Sprintf("%d:%d", a, smPlayerObj)], party[fmt.Sprintf("%d:%d", a, smPlayerObj)] = w.pk[c], w.party[c]
		known[fmt.Sprintf("%d:%d", conn, c.ID)] = w.known[c.ID]
	}
	q := map[string]any{"GetCreature": byObj, "GetCreatureID": byID, "CreatureHealth": health,
		"CreatureSpeed": speed, "CreatureLight": light, "PKMark": pk, "PartyMark": party, "Known": known,
		"NewKnownSeq": append([]int32{}, w.newSq...), "ConnPosition": map[string]any{fmt.Sprint(conn): w.pos[:]},
		"ConnPlayer": map[string]any{fmt.Sprint(conn): smPlayerObj}, "VisibleSeed": w.seed}
	for k, v := range extra {
		q[k] = v
	}
	if err := w.emu.QMData(q); err != nil {
		w.t.Fatal(err)
	}
	view := make([]byte, 16)
	for i, v := range w.view {
		binary.LittleEndian.PutUint32(view[4*i:], uint32(v))
	}
	if err := w.emu.Write(conn+smView, view); err != nil {
		w.t.Fatal(err)
	}
}

func (w *smWorld) smStep(r *rand.Rand, where string) {
	t := w.t
	w.smPrepare(r)
	b := w.sd.bufs[0]
	v := smViewer{connection.Sender{OutBuffer: b, Queue: w.sd.queue}, w}
	env := smEnv{w}
	enc := w.sd.enc
	conn := w.sd.addr[0]
	pick := func() world.Object {
		if r.IntN(12) == 0 {
			return world.Object(12345678)
		}
		return w.objs[r.IntN(len(w.objs))]
	}
	field := func() (int32, int32, int32) {
		if r.IntN(6) == 0 {
			return 32003, 32003, 7
		}
		return 32000 + r.Int32N(24), 32000 + r.Int32N(20), 7
	}
	w.smQM()
	var o emuclient.Result
	switch k := r.IntN(10); k {
	case 0:
		obj := pick()
		where += fmt.Sprintf(" SendMapObject(%d)", obj)
		o = call(t, w.emu, "_Z13SendMapObjectP11TConnection6Object", conn, w.objArg(obj))
		enc.SendMapObject(v, obj, env)
	case 1:
		x, y, z := field()
		where += fmt.Sprintf(" SendMapPoint(%d,%d,%d)", x, y, z)
		o = call(t, w.emu, "_Z12SendMapPointP11TConnectioniii", conn, x, y, z)
		enc.SendMapPoint(v, x, y, z, env)
	case 2:
		where += fmt.Sprintf(" SendFullScreen(%v %v)", w.pos, w.view)
		o = call(t, w.emu, "_Z14SendFullScreenP11TConnection", conn)
		enc.SendFullScreen(v, env)
	case 3:
		dir := r.Int32N(6) - 1
		where += fmt.Sprintf(" SendRow(%d, %v %v)", dir, w.pos, w.view)
		o = call(t, w.emu, "_Z7SendRowP11TConnectioni", conn, dir)
		enc.SendRow(v, dir, env)
	case 4:
		up := r.IntN(2) == 0
		where += fmt.Sprintf(" SendFloors(%v, %v %v)", up, w.pos, w.view)
		o = call(t, w.emu, "_Z10SendFloorsP11TConnectionb", conn, b01(up))
		enc.SendFloors(v, up, env)
	case 5:
		x, y, z := field()
		where += " SendFieldData"
		o = call(t, w.emu, "_Z13SendFieldDataP11TConnectioniii", conn, x, y, z)
		enc.SendFieldData(v, x, y, z, env)
	case 6, 7, 8:
		x, y, z := field()
		obj := pick()
		fn := []string{"_Z12SendAddFieldP11TConnectioniii6Object", "_Z15SendDeleteFieldP11TConnectioniii6Object",
			"_Z15SendChangeFieldP11TConnectioniii6Object"}[k-6]
		where += fmt.Sprintf(" %s(%d)", fn, obj)
		o = call(t, w.emu, fn, conn, x, y, z, w.objArg(obj))
		[]func(encode.Viewer, int32, int32, int32, world.Object, encode.MapEnv){enc.SendAddField, enc.SendDeleteField,
			enc.SendChangeField}[k-6](v, x, y, z, obj, env)
	default:
		id := uint32(0x7777)
		if r.IntN(8) != 0 {
			id = w.cr[r.IntN(len(w.cr))].ID
		}
		x, y, z := field()
		where += fmt.Sprintf(" SendMoveCreature(%#x)", id)
		o = call(t, w.emu, "_Z16SendMoveCreatureP11TConnectionmiii", conn, id, x, y, z)
		enc.SendMoveCreature(v, id, x, y, z, env)
	}
	w.sd.sdCompare(where, o)
}

// smPrepare sorteia o anel, a posição, a janela e o que as criaturas mostram.
func (w *smWorld) smPrepare(r *rand.Rand) {
	if r.IntN(10) == 0 {
		w.sd.shuffle(r)
	}
	b := w.sd.bufs[0]
	if r.IntN(3) == 0 { // muito espaço: os pacotes grandes cabem
		b.Commit = b.Read + r.Int32N(64)
		w.sd.writeConn(0)
	}
	w.health, w.speed, w.light = map[*creature.Creature]int32{}, map[*creature.Creature]int32{}, map[*creature.Creature][2]int32{}
	w.pk, w.party, w.known = map[*creature.Creature]uint8{}, map[*creature.Creature]uint8{}, map[uint32]int32{}
	for _, c := range w.cr {
		w.health[c], w.speed[c] = r.Int32N(101), r.Int32N(1500)
		w.light[c] = [2]int32{r.Int32N(10), r.Int32N(256)}
		w.pk[c], w.party[c] = uint8(r.IntN(6)), uint8(r.IntN(6))
		w.known[c.ID] = []int32{0, 1, 1, 2, 2, 3, -1}[r.IntN(7)]
	}
	w.newSq = nil
	for k := 0; k < 40; k++ {
		w.newSq = append(w.newSq, r.Int32())
	}
	w.pos = [3]int32{32000 + r.Int32N(24), 32000 + r.Int32N(20), []int32{7, 7, 7, 6, 3, 8, 9, 12, 14, 15}[r.IntN(10)]}
	w.view = [4]int32{r.Int32N(9), r.Int32N(7), 1 + r.Int32N(18), 1 + r.Int32N(14)}
	w.seed = r.Int32N(4)
	if r.IntN(4) == 0 {
		skip := []int32{-1, 0, 3, 255, 300}[r.IntN(5)]
		w.sd.enc.Skip = skip
		w.sd.setGlobal("Skip", skip)
	}
}

func TestSendingMapAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 8, 300
	if testing.Short() {
		worlds, ops = 2, 100
	}
	inShards(t, 2, worlds, 10401, 149, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSmWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.smStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
