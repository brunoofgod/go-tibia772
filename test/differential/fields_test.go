package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// fieldsMapDat tem dois setores em três andares (5–7).
const fieldsMapDat = `SectorXMin = 1000
SectorXMax = 1001
SectorYMin = 1000
SectorYMax = 1000
SectorZMin = 5
SectorZMax = 7
Objects = 8192
CacheSize = 32768
NewbieStart = [32010,32010,7]
VeteranStart = [32010,32010,7]
`

// fieldsSrv acrescenta os tipos que as buscas de campo olham.
var fieldsSrv = mapObjectsSrv + `TypeID = 4500
Name = "a stone wall"
Flags = {Bottom, Unpass, Unmove, Unthrow}
TypeID = 4501
Name = "a boulder"
Flags = {Unpass}
TypeID = 4502
Name = "a fire field"
Flags = {Avoid}
TypeID = 4503
Name = "a poison field"
Flags = {Avoid, Unmove}
TypeID = 4504
Name = "a bed"
Flags = {Bed, Unmove}
TypeID = 4505
Name = "a table"
Flags = {Unlay}
TypeID = 4506
Name = "a wall with a hook"
Flags = {HookSouth}
TypeID = 4507
Name = "a wall with a hook"
Flags = {HookEast}
TypeID = 4508
Name = "a magic wall"
Flags = {Unthrow}
`

// A área sorteada e a das consultas (um pouco maior, com bordas).
const (
	fldX0, fldX1 = 32000, 32040
	fldY0, fldY1 = 32000, 32028
)

type fieldsWorld struct {
	*mapWorld
	info    objectinfo.Info
	players map[world.Object]bool // os objetos de criatura de jogadores
	houses  []uint16
	rects   [][4]int32 // x0, y0, x1, y1 de cada casa
	seed    uint32
	crIDs   map[world.Object]uint32 // o ID de cada criatura posta
	crByObj map[string]any          // o QMData de GetCreature(Object)
}

func (w *fieldsWorld) obj(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

// put põe um objeto no campo nos dois lados (pela prioridade, SetObject).
func (w *fieldsWorld) put(x, y, z int32, tp int32, value uint32) world.Object {
	t := w.t
	con := w.st.MapContainer(x, y, z)
	o := call(t, w.emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.obj(con), emuclient.Bytes(le32(tp)), int(value))
	obj := w.st.Put(con, w.cat.Type(tp), value)
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("SetObject(%d,%d,%d,%d): Go %d, original %d", x, y, z, tp, obj, o.OutInt(0))
	}
	w.same("SetObject", o)
	return obj
}

// flags grava as flags do campo nos dois lados.
func (w *fieldsWorld) flags(x, y, z int32, f byte) {
	con := w.st.MapContainer(x, y, z)
	acc := call(w.t, w.emu, "_Z12AccessObject6Object", w.obj(con))
	if err := w.emu.Write(acc.EAX+0x1d, []byte{f}); err != nil {
		w.t.Fatal(err)
	}
	w.st.SetFieldFlags(con, f)
	w.log.errors, w.log.prints = nil, nil
}

func newFieldsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *fieldsWorld {
	t.Helper()
	return newFieldsWorldSrv(t, emu, r, fieldsSrv)
}

func newFieldsWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *fieldsWorld {
	t.Helper()
	w := &fieldsWorld{mapWorld: newMapWorldFromMapDat(t, emu, fieldsMapDat, srv), players: map[world.Object]bool{},
		crIDs: map[world.Object]uint32{}}
	for _, s := range [][3]int32{{1000, 1000, 5}, {1001, 1000, 5}, {1000, 1000, 6}, {1001, 1000, 6}, {1000, 1000, 7}, {1001, 1000, 7}} {
		o := call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
		w.st.InitSector(s[0], s[1], s[2])
		w.same(fmt.Sprintf("InitSector %v", s), o)
	}
	if err := emu.Stub("_Z11GetCreature6Object"); err != nil {
		t.Fatal(err)
	}
	w.seed = r.Uint32()
	if err := emu.Seed(w.seed); err != nil {
		t.Fatal(err)
	}
	w.info = objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.log, Rand: glibcrand.New(w.seed),
		IsPlayerObject: func(obj world.Object) bool { return w.players[obj] }}
	w.houses = []uint16{uint16(1 + r.IntN(50)), uint16(60 + r.IntN(50))}
	creatures := map[string]any{}
	density := 70 + r.IntN(30) // % de campos com chão
	walls := 3                 // chance (em 3) de cada objeto extra
	if r.IntN(3) == 0 {
		walls = 1 // mundo com muitos obstáculos: os caminhos desviam
	}
	for x := int32(fldX0); x <= fldX1; x++ {
		for y := int32(fldY0); y <= fldY1; y++ {
			if r.IntN(100) < density {
				w.put(x, y, 7, 110, 0)
				if r.IntN(25) == 0 { // dois chãos no mesmo campo
					w.put(x, y, 7, 110, 0)
				}
			} else if r.IntN(4) == 0 {
				w.put(x, y, 7, []int32{4502, 4505, 4508}[r.IntN(3)], 0) // algo sem chão
			}
			if r.IntN(14) == 0 { // o teto e o andar de cima
				w.put(x, y, 6, 110, 0)
			}
			if r.IntN(30) == 0 {
				w.put(x, y, 5, 110, 0)
			}
			if w.st.MapContainer(x, y, 7) == world.None {
				continue
			}
			for k := r.IntN(3); k > 0; k-- {
				if r.IntN(walls) != 0 {
					continue
				}
				w.put(x, y, 7, []int32{4500, 4501, 4502, 4503, 4504, 4505, 4506, 4507, 4508, 111, 112}[r.IntN(11)], 0)
			}
			if r.IntN(18) == 0 { // uma criatura
				id := uint32(1 + r.IntN(1000))
				cr := w.put(x, y, 7, 99, id)
				w.crIDs[cr] = id
				if r.IntN(4) != 0 {
					player := r.IntN(2) == 0
					w.players[cr] = player
					mem := make([]byte, 0x300)
					if !player {
						binary.LittleEndian.PutUint32(mem[0x28c:], 1)
					}
					addr, err := emu.Alloc(len(mem), mem)
					if err != nil {
						t.Fatal(err)
					}
					creatures[fmt.Sprint(uint32(cr))] = addr
				}
			}
			if r.IntN(5) == 0 {
				w.flags(x, y, 7, byte(r.IntN(8)))
			}
		}
	}
	// duas casas em retângulos
	for _, h := range w.houses {
		x0, y0 := int32(fldX0+r.IntN(30)), int32(fldY0+r.IntN(20))
		if len(w.rects) > 0 && r.IntN(2) == 0 { // colada na outra casa
			p := w.rects[0]
			x0, y0 = p[2], p[1]
		}
		x1, y1 := x0+int32(2+r.IntN(5)), y0+int32(2+r.IntN(4))
		w.rects = append(w.rects, [4]int32{x0, y0, x1, y1})
		for x := x0; x < x1; x++ {
			for y := y0; y < y1; y++ {
				o := call(t, emu, "_Z10SetHouseIDiiit", int(x), int(y), 7, int(h))
				w.st.SetHouseID(x, y, 7, h)
				w.same(fmt.Sprintf("SetHouseID(%d,%d,7,%d)", x, y, h), o)
				if r.IntN(2) == 0 && w.st.MapContainer(x, y, 7) != world.None {
					w.flags(x, y, 7, 2) // sem logout: força a segunda busca de SearchLoginField
				}
			}
		}
	}
	if err := emu.QMData(map[string]any{"GetCreature": creatures}); err != nil {
		t.Fatal(err)
	}
	w.crByObj = creatures
	return w
}

// field é um ponto das consultas (às vezes fora da área ou do mapa).
func (w *fieldsWorld) field(r *rand.Rand) (int32, int32, int32) {
	x, y := int32(fldX0-3+r.IntN(fldX1-fldX0+7)), int32(fldY0-3+r.IntN(fldY1-fldY0+7))
	z := int32(7)
	if r.IntN(6) == 0 {
		z = int32(4 + r.IntN(5))
	}
	if r.IntN(40) == 0 {
		x = 31000
	}
	return x, y, z
}

func (w *fieldsWorld) op(r *rand.Rand, where string) {
	t := w.t
	sameB := func(what string, g bool, o emuclient.Result) {
		t.Helper()
		if (o.EAX&0xff != 0) != g {
			t.Fatalf("%s %s: Go %v, original %d", where, what, g, o.EAX&0xff)
		}
		w.same(where+" "+what, o)
	}
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	// sameRef confere o retorno e o x/y/z devolvido.
	sameRef := func(what string, g bool, gx, gy, gz int32, o emuclient.Result) {
		t.Helper()
		got := [3]int32{int32(o.OutInt(0)), int32(o.OutInt(1)), int32(o.OutInt(2))}
		if (o.EAX&0xff != 0) != g || got != [3]int32{gx, gy, gz} {
			t.Fatalf("%s %s: Go %v %v, original %d %v", where, what, g, [3]int32{gx, gy, gz}, o.EAX&0xff, got)
		}
		w.same(where+" "+what, o)
	}
	ref := func(v int32) any { return emuclient.OutInit("i32", int64(v)) }
	switch r.IntN(9) {
	case 0:
		x, y, z := w.field(r)
		avoid := r.IntN(2) == 0
		sameB(fmt.Sprintf("JumpPossible(%d,%d,%d,%v)", x, y, z, avoid), w.info.JumpPossible(x, y, z, avoid),
			call(t, w.emu, "_Z12JumpPossibleiiib", int(x), int(y), int(z), b(avoid)))
	case 1:
		x, y, z := w.field(r)
		mt := int32(r.IntN(7))
		sameB(fmt.Sprintf("FieldPossible(%d,%d,%d,%d)", x, y, z, mt), w.info.FieldPossible(x, y, z, mt),
			call(t, w.emu, "_Z13FieldPossibleiiii", int(x), int(y), int(z), int(mt)))
	case 2:
		x, y, z := w.field(r)
		d := int32(r.IntN(6)) - 1
		h := []uint16{objectinfo.NoHouse, 0, w.houses[0], w.houses[1], 999}[r.IntN(5)]
		jump := r.IntN(3) == 0
		what := fmt.Sprintf("SearchFreeField(%d,%d,%d,%d,%d,%v)", x, y, z, d, h, jump)
		o := call(t, w.emu, "_Z15SearchFreeFieldRiS_S_itb", ref(x), ref(y), ref(z), int(d), int(h), b(jump))
		gx, gy, gz := x, y, z
		g := w.info.SearchFreeField(&gx, &gy, &gz, d, h, jump)
		sameRef(what, g, gx, gy, gz, o)
	case 3:
		x, y, z := w.field(r)
		if r.IntN(2) == 0 { // dentro ou na beira de uma casa
			h := w.rects[r.IntN(len(w.rects))]
			x, y, z = h[0]-1+int32(r.IntN(int(h[2]-h[0]+2))), h[1]-1+int32(r.IntN(int(h[3]-h[1]+2))), 7
		}
		d := int32(r.IntN(6)) - 1
		player := r.IntN(2) == 0
		what := fmt.Sprintf("SearchLoginField(%d,%d,%d,%d,%v)", x, y, z, d, player)
		o := call(t, w.emu, "_Z16SearchLoginFieldRiS_S_ib", ref(x), ref(y), ref(z), int(d), b(player))
		gx, gy, gz := x, y, z
		g := w.info.SearchLoginField(&gx, &gy, &gz, d, player)
		sameRef(what, g, gx, gy, gz, o)
	case 4:
		x, y, z := w.field(r)
		d := int32(r.IntN(4))
		if r.IntN(10) == 0 {
			d = -1
		}
		what := fmt.Sprintf("SearchSummonField(%d,%d,%d,%d)", x, y, z, d)
		o := call(t, w.emu, "_Z17SearchSummonFieldRiS_S_i", ref(x), ref(y), ref(z), int(d))
		gx, gy, gz := x, y, z
		g := w.info.SearchSummonField(&gx, &gy, &gz, d)
		sameRef(what, g, gx, gy, gz, o)
	default:
		fx, fy, fz := w.field(r)
		tx, ty, tz := fx+int32(r.IntN(17))-8, fy+int32(r.IntN(17))-8, fz
		if r.IntN(2) == 0 { // perto: o objeto barrado ainda pode cair no alvo
			tx, ty = fx+int32(r.IntN(7))-3, fy+int32(r.IntN(7))-3
		}
		if r.IntN(4) == 0 {
			tz = int32(4 + r.IntN(5))
		}
		if r.IntN(10) == 0 {
			tx, ty = fx, fy
		}
		power := int32(r.IntN(4))
		switch r.IntN(10) {
		case 0: // perto do topo: o andar mínimo é 0
			fz = int32(r.IntN(3))
		case 1: // perto de 14: abaixo dele não cai mais
			fz, tz = int32(13+r.IntN(4)), int32(13+r.IntN(4))
		}
		sameB(fmt.Sprintf("ThrowPossible(%d,%d,%d,%d,%d,%d,%d)", fx, fy, fz, tx, ty, tz, power),
			w.info.ThrowPossible(fx, fy, fz, tx, ty, tz, power),
			call(t, w.emu, "_Z13ThrowPossibleiiiiiii", int(fx), int(fy), int(fz), int(tx), int(ty), int(tz), int(power)))
	}
}

func TestFieldsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(181, 182))
	worlds := 30
	if testing.Short() {
		worlds = 4
	}
	ops := 0
	for k := 0; k < worlds; k++ {
		w := newFieldsWorld(t, emu, r)
		for n := 0; n < 600; n++ {
			w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			ops++
		}
		w.compareState(fmt.Sprintf("mundo %d fim", k))
	}
	t.Logf("%d mundos, %d consultas", worlds, ops)
}
