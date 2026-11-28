package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os tipos da fatia 3b: um campo mágico, os cadáveres (um container, um
// que não é, e um que é campo mágico) e a poça de sangue.
const (
	tdField       = 213
	tdCorpse      = 214
	tdCorpseFlat  = 215
	tdCorpseField = 216
	tdPool        = 217
	tcKnowing     = 0x2bc // FirstKnowingConnection
	rdMaleCorpse  = 0x2c
)

var tdSrv = tlSrv + `TypeID = 213
Name = "a fire field"
Flags = {MagicField, Avoid}
TypeID = 214
Name = "a dead rat"
Flags = {Container}
Attributes = {Capacity=5}
TypeID = 215
Name = "a dead human"
Flags = {Text}
TypeID = 216
Name = "a dead fire elemental"
Flags = {MagicField}
TypeID = 217
Name = "a pool"
Flags = {LiquidPool}
Attributes = {Meaning=31}
`

// Os Env da morte.
func (w *tcWorld) Catalog() *item.Catalog { return w.cat }
func (w *tcWorld) CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result {
	w.rec(map[string]any{"fn": "CreatePool", "con": uint32(con), "type": t.ID(), "liquid": liquid})
	return result.Result(popInt(&w.poolSeq))
}
func (w *tcWorld) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.rec(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	if r := result.Result(popInt(&w.createSeq)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&w.createRet)), result.NoError
}
func (w *tcWorld) Delete(obj world.Object, count int32) result.Result {
	w.rec(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&w.deleteSeq))
}
func (w *tcWorld) Change(obj world.Object, attr item.InstanceAttribute, value uint32) result.Result {
	w.rec(map[string]any{"fn": "Change", "obj": uint32(obj), "attr": int32(attr), "value": value})
	w.texts = append(w.texts, value)
	return result.Result(popInt(&w.changeSeq))
}
func (w *tcWorld) Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	w.rec(map[string]any{"fn": "Move", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return result.Result(popInt(&w.moveSeq))
}
func (w *tcWorld) BodyObject(id uint32, pos int32) world.Object {
	return w.body[fmt.Sprintf("%d:%d", id, pos)]
}
func (w *tcWorld) Random(min, max int32) int32 {
	w.rec(map[string]any{"fn": "random", "min": min, "max": max})
	return inRange(popInt(&w.randomSeq), min, max)
}
func (w *tcWorld) Log(file, text string) { w.logs = append(w.logs, file+": "+text) }
func (w *tcWorld) SaveInventory(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SaveInventory", "cr": w.addr[c]})
}
func (w *tcWorld) DelOnMap(c *creature.Creature) {
	w.rec(map[string]any{"fn": "DelOnMap", "cr": w.addr[c]})
}
func (w *tcWorld) ToDoClear(c *creature.Creature) {
	w.rec(map[string]any{"fn": "ToDoClear", "cr": w.addr[c]})
}

type tdWorld struct {
	*tcWorld
	knowing map[*creature.Creature][]uint32 // os endereços das entradas da lista de cada uma
	ground  []world.Object                  // objetos do chão (o inventário sorteado)
}

func newTDWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tdWorld {
	t.Helper()
	w := &tdWorld{tcWorld: newTCWorldSrv(t, emu, r, tdSrv), knowing: map[*creature.Creature][]uint32{}}
	for _, fn := range []string{"_Z10CreatePool6Object10ObjectTypem", "_Z6Create6Object10ObjectTypem", "_Z6Delete6Objecti",
		"_Z6Change6Object17INSTANCEATTRIBUTEm", "_Z4Movem6ObjectS_ibS_", "_Z13GetBodyObjectmi", "_Z6randomii",
		"_ZN7TPlayer13SaveInventoryEv", "_ZN9TCreature8DelOnMapEv", "_ZN9TCreature9ToDoClearEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.body = map[string]world.Object{}
	// campos mágicos e criaturas no chão dos campos
	for x := int32(32000); x < 32010; x++ {
		for y := int32(32000); y < 32010; y++ {
			if r.IntN(4) != 0 {
				continue
			}
			con := w.st.MapContainer(x, y, 7)
			w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
			for n := 1 + r.IntN(2); n > 0; n-- {
				w.putType(con, []int32{tdField, tdField, 110, tlAvoid, 3}[r.IntN(5)]) // 3: um container
			}
			w.ground = append(w.ground, w.st.FirstObject(x, y, 7)) // lido na mesma rodada que o original

		}
	}
	w.errs = nil
	// as raças: o sangue e os cadáveres
	for race := int32(1); race <= 12; race++ {
		d := &w.races.Data[race]
		d.Blood = creature.Blood(r.IntN(5))
		d.MaleCorpse = w.cat.Type([]int32{tdCorpse, tdCorpseFlat, tdCorpseField, 0}[r.IntN(4)])
		d.FemaleCorpse = w.cat.Type([]int32{tdCorpse, tdCorpseFlat, tdCorpseField}[r.IntN(3)])
		b := append(append(le32(d.MaleCorpse.ID()), le32(d.FemaleCorpse.ID())...), le32(int32(d.Blood))...)
		w.write(raceData+uint32(race)*rdSize+rdMaleCorpse, b)
	}
	return w
}

// pushQMDeath manda os resultados dos stubs da morte.
func (w *tdWorld) pushQMDeath() {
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
	seq := func(q []int32) []int32 { return append([]int32{}, q...) }
	if err := w.emu.QMData(map[string]any{"CheckRight": rights, "BodyObject": body, "CreatePoolSeq": seq(w.poolSeq),
		"CreateSeq": seq(w.createSeq), "CreateRet": seq(w.createRet), "DeleteSeq": seq(w.deleteSeq),
		"ChangeSeq": seq(w.changeSeq), "MoveSeq": seq(w.moveSeq), "RandomSeq": seq(w.randomSeq)}); err != nil {
		w.t.Fatal(err)
	}
}

// some é um resultado: quase sempre NOERROR, às vezes um RESULT (4 e 31
// são os que a poça cala).
func some(r *rand.Rand, n int) []int32 {
	var out []int32
	for ; n > 0; n-- {
		v := int32(0)
		if r.IntN(6) == 0 {
			v = []int32{4, 31, 1, 7, 26}[r.IntN(5)]
		}
		out = append(out, v)
	}
	return out
}

// prepare sorteia o que a morte de c usa.
func (w *tdWorld) prepare(r *rand.Rand, c *creature.Creature) {
	a := w.addr[c]
	c.IsDead = r.IntN(4) != 0
	c.Race = 1 + r.Int32N(12)
	if r.IntN(10) == 0 {
		c.Race = 0
	}
	c.Sex = r.Int32N(2)
	c.Type = creature.Type([]int{0, 0, 1, 2}[r.IntN(4)])
	c.LoseInventory = r.Int32N(3)
	c.Murderer = []string{"", "a dragon", "Someone Long Name"}[r.IntN(3)]
	c.Position = world.Point{X: 32000 + r.Int32N(10), Y: 32000 + r.Int32N(10), Z: 7}
	switch r.IntN(4) { // o objeto da criatura: no mapa, NONE, um que não existe
	case 0:
		c.Object = world.None
	case 1:
		c.Object = world.Object(9999999)
	default:
		objs := append(append([]world.Object{}, w.objs...), w.ground...)
		c.Object = world.None
		if len(objs) > 0 {
			c.Object = objs[r.IntN(len(objs))]
		}
	}
	c.Connected = r.IntN(2) == 0
	w.conn[c] = 0
	if c.Connected {
		w.conn[c] = 0x9000 + uint32(r.IntN(100))*16
	}
	w.fields(c)
	// o inventário: alguns objetos no corpo (do chão de outros campos)
	for p := int32(1); p <= 10; p++ {
		delete(w.body, fmt.Sprintf("%d:%d", c.ID, p))
		if r.IntN(3) == 0 && len(w.ground) > 0 {
			w.body[fmt.Sprintf("%d:%d", c.ID, p)] = w.ground[r.IntN(len(w.ground))]
		}
	}
	// as conexões que a conhecem (às vezes outra criatura no meio)
	var ents []uint32
	var first *creature.KnownCreature
	n := r.IntN(4)
	nodes := make([]*creature.KnownCreature, n)
	for i := range nodes {
		nodes[i] = &creature.KnownCreature{State: 1 + r.Int32N(3), CreatureID: c.ID}
		if r.IntN(6) == 0 {
			nodes[i].CreatureID = c.ID + 1
		}
	}
	addrs := make([]uint32, n)
	for i := n - 1; i >= 0; i-- {
		next := uint32(0)
		if i+1 < n {
			nodes[i].Next = nodes[i+1]
			next = addrs[i+1]
		}
		b := append(append(le32(nodes[i].State), le32(int32(nodes[i].CreatureID))...), le32(int32(next))...)
		ea, err := w.emu.Alloc(12, b)
		if err != nil {
			w.t.Fatal(err)
		}
		addrs[i] = ea
	}
	if n > 0 {
		first = nodes[0]
		ents = addrs
		w.write(a+tcKnowing, le32(int32(addrs[0])))
	} else {
		w.write(a+tcKnowing, le32(0))
	}
	c.FirstKnowingConnection = first
	w.knowing[c] = ents
	// os resultados
	w.poolSeq, w.createSeq, w.deleteSeq, w.changeSeq, w.moveSeq = some(r, 1), some(r, 1), some(r, 6), some(r, 1), some(r, 10)
	w.createRet = []int32{1 + r.Int32N(5000)} // o cadáver (só passa adiante)
	w.randomSeq = nil
	for k := 0; k < 10; k++ {
		w.randomSeq = append(w.randomSeq, r.Int32N(10))
	}
	w.pushQMDeath()
}

// destroy chama o destrutor dos dois lados.
func (w *tdWorld) destroy(r *rand.Rand, where string) {
	t := w.t
	var cands []*creature.Creature
	for _, c := range w.cr {
		if !w.inChain[c] && !w.dup[c] {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		return
	}
	c := cands[r.IntN(len(cands))]
	if r.IntN(6) == 0 { // uma criatura nova, sem ID nem lista
		c = w.newCreature(r, where)
	}
	a := w.addr[c]
	w.prepare(r, c)
	where += fmt.Sprintf(" ~TCreature(%#x, morta %v, raça %d, tipo %d, perde %d)", a, c.IsDead, c.Race, c.Type, c.LoseInventory)
	o := call(t, w.emu, "_ZN9TCreatureD2Ev", a)
	w.reg.Destroy(c, w, w.races)
	var logs []string
	for _, x := range o.Output {
		if file, ok := strings.CutPrefix(x[0], "log:"); ok {
			logs = append(logs, file+": "+x[1])
		}
	}
	if strings.Join(logs, "") != strings.Join(w.logs, "") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	w.same(where, o)
	for _, n := range w.texts { // o texto do cadáver
		e, _ := w.st.Text(n)
		g, err := w.emu.CallString("_Z16GetDynamicStringm", n)
		if err != nil {
			t.Fatal(err)
		}
		if g.RetStr == nil || *g.RetStr != e {
			t.Fatalf("%s: texto %d Go %q, original %v", where, n, e, g.RetStr)
		}
	}
	w.texts = nil
	for i, ea := range w.knowing[c] { // as entradas soltas
		k := c.FirstKnowingConnection
		for j := 0; j < i; j++ {
			k = k.Next
		}
		if g := int32(w.u32(ea)); g != k.State {
			t.Fatalf("%s: conexão %d Go %d, original %d", where, i, k.State, g)
		}
	}
	base, err := w.emu.Read(a+tcSkills+100, 102) // a lista de temporizadores (os skills foram apagados)
	if err != nil {
		t.Fatal(err)
	}
	if g := binary.LittleEndian.Uint16(base[100:]); g != c.Skills.NTimer {
		t.Fatalf("%s: FirstFreeTimer Go %d, original %d", where, c.Skills.NTimer, g)
	}
	w.cr = slices.DeleteFunc(w.cr, func(q *creature.Creature) bool { return q == c })
	delete(w.inHash, c)
	w.compareAll(where)
	w.compareState(where)
}

func TestCreatureDeathAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 291, 292, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTDWorld(t, emu, r)
			for n := 0; n < 120; n++ {
				where := fmt.Sprintf("mundo %d op %d", k, n)
				if r.IntN(3) == 0 {
					w.destroy(r, where)
				} else {
					w.op(r, where)
				}
			}
		}
	})
}

// inRange é o valor v do stub de random posto na faixa (min + v % (max-min+1);
// com max < min, min).
func inRange(v, min, max int32) int32 {
	if max < min {
		return min
	}
	return min + int32(int64(v)%(int64(max)-int64(min)+1))
}
