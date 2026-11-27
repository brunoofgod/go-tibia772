package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// spawnSrv é o fieldsSrv com as posições do corpo (1–10) e objetos de luz.
var spawnSrv = func() string {
	var body strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&body, "TypeID = %d\nFlags = {Container}\n", i)
	}
	return strings.Replace(fieldsSrv, "TypeID = 99\n", body.String()+"TypeID = 99\n", 1) + `TypeID = 4510
Name = "a torch"
Flags = {Light, Take}
Attributes = {Brightness=7, LightColor=206}
TypeID = 4511
Name = "a candle"
Flags = {Light, Take}
Attributes = {Brightness=3, LightColor=215}
TypeID = 4512
Name = "a magic lamp"
Flags = {Light, Take}
Attributes = {Brightness=9, LightColor=29}
TypeID = 4513
Name = "a dark stone"
Flags = {Light, Take}
Attributes = {Brightness=0, LightColor=180}
TypeID = 4514
Name = "a rope"
Flags = {Take}
`
}()

// Os campos de TCreature/TPlayer e a vtable falsa.
const (
	spShining    = 0x40  // TSkillBase.Skills[SKILL_SHINING]
	spRights9    = 0x396 // TPlayer.Rights[9] (bit 0: ILLUMINATE)
	spLightVptr  = 0x08127f68
	spMovePossib = 0x080adfc0 // TPlayer::MovePossible (com stub)
)

type spawnWorld struct {
	*fieldsWorld
	creatures map[uint32]*objectinfo.Creature
	addrs     map[uint32]uint32
	ids       []uint32
	allowed   map[string]bool // MovePossible
	calls     []string
}

func (w *spawnWorld) appendTo(con world.Object, tp int32) world.Object {
	t := w.t
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.obj(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	return obj
}

func newSpawnWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *spawnWorld {
	t.Helper()
	w := &spawnWorld{fieldsWorld: newFieldsWorldSrv(t, emu, r, spawnSrv), creatures: map[uint32]*objectinfo.Creature{},
		addrs: map[uint32]uint32{}, allowed: map[string]bool{}}
	w.info.Creature = func(id uint32) *objectinfo.Creature { return w.creatures[id] }
	for _, fn := range []string{"_Z11GetCreaturem", "_ZN7TPlayer12MovePossibleEiiibb"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	vt := make([]byte, 64)
	binary.LittleEndian.PutUint32(vt[12:], spMovePossib)
	vtable, err := emu.Alloc(len(vt), vt)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]any{}
	for cr, id := range w.crIDs {
		// o corpo: as 10 posições, em ordem (como no jogo), algumas com luz
		if r.IntN(5) != 0 {
			for pos := int32(1); pos <= 10; pos++ {
				body := w.appendTo(cr, pos)
				if r.IntN(3) == 0 {
					w.appendTo(body, []int32{4510, 4511, 4512, 4513, 4514}[r.IntN(5)])
				}
			}
		}
		x, y, z := w.st.Coordinates(cr)
		c := &objectinfo.Creature{Object: cr, Player: r.IntN(2) == 0, X: x, Y: y, Z: z}
		if r.IntN(8) == 0 {
			c.Z = 6
		}
		if r.IntN(10) == 0 {
			c.Object = world.None
		}
		mem := make([]byte, 0x400)
		put := func(off int, v uint32) { binary.LittleEndian.PutUint32(mem[off:], v) }
		put(0, vtable)
		put(icObject, uint32(c.Object))
		if !c.Player {
			put(icType, 1)
		}
		put(icPos, uint32(c.X))
		put(icPos+4, uint32(c.Y))
		put(icPos+8, uint32(c.Z))
		if r.IntN(3) != 0 {
			sk := skill.New(skill.Light, 15, nil, w.log)
			sk.Cycle = []int32{0, 1, 4, 7, 10, -2}[r.IntN(6)]
			sm := make([]byte, 72)
			binary.LittleEndian.PutUint32(sm, spLightVptr)
			binary.LittleEndian.PutUint32(sm[52:], uint32(sk.Cycle))
			a, err := emu.Alloc(len(sm), sm)
			if err != nil {
				t.Fatal(err)
			}
			put(spShining, a)
			c.Shining = sk
		}
		if r.IntN(3) == 0 { // num monstro o byte existe mas não é lido
			c.Illuminate = true
			mem[spRights9] = 1
		}
		if r.IntN(5) == 0 { // outros direitos no mesmo byte não contam
			mem[spRights9] |= 0x10
		}
		addr, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		cid, caddr := id, addr
		c.MovePossible = func(x, y, z int32) bool {
			w.calls = append(w.calls, canon(map[string]any{"fn": "MovePossible", "cr": caddr, "x": x, "y": y, "z": z, "execute": 0, "jump": 0}))
			return w.allowed[fmt.Sprintf("%d,%d,%d", x, y, z)]
		}
		w.creatures[cid] = c
		w.addrs[cid] = addr
		byID[fmt.Sprint(cid)] = addr
		w.ids = append(w.ids, cid)
		for dx := int32(-1); dx <= 1; dx++ {
			for dy := int32(-1); dy <= 1; dy++ {
				if r.IntN(2) == 0 {
					w.allowed[fmt.Sprintf("%d,%d,%d", c.X+dx, c.Y+dy, c.Z)] = true
				}
			}
		}
	}
	var allowed []string
	for k := range w.allowed {
		allowed = append(allowed, k)
	}
	if err := emu.QMData(map[string]any{"GetCreature": w.crByObj, "GetCreatureID": byID, "MovePossible": allowed}); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *spawnWorld) id(r *rand.Rand) uint32 {
	if len(w.ids) == 0 || r.IntN(12) == 0 {
		return 5000 + r.Uint32N(5)
	}
	return w.ids[r.IntN(len(w.ids))]
}

// sameCalls confere as chamadas a MovePossible.
func (w *spawnWorld) sameCalls(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	var got []string
	for _, x := range o.Output {
		if x[0] != "call" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
			t.Fatal(err)
		}
		got = append(got, canon(m))
	}
	if strings.Join(got, "\n") != strings.Join(w.calls, "\n") {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, strings.Join(w.calls, "\n"), strings.Join(got, "\n"))
	}
	w.calls = nil
}

func (w *spawnWorld) op(r *rand.Rand, where string) {
	t := w.t
	ref := func(v int32) any { return emuclient.OutInit("i32", int64(v)) }
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	switch r.IntN(4) {
	case 0, 1:
		x, y, z := w.fieldsWorld.field(r)
		if r.IntN(3) == 0 && len(w.rects) > 0 { // dentro ou na beira de uma casa
			h := w.rects[r.IntN(len(w.rects))]
			x, y, z = h[0]-1+int32(r.IntN(int(h[2]-h[0]+2))), h[1]-1+int32(r.IntN(int(h[3]-h[1]+2))), 7
		}
		d := int32(r.IntN(13)) - 6
		if r.IntN(40) == 0 {
			d = math.MinInt32 // |d| dá a volta: a matriz de um campo e o índice inválido
		}
		player := r.IntN(2) == 0
		what := fmt.Sprintf("SearchSpawnField(%d,%d,%d,%d,%v)", x, y, z, d, player)
		o := call(t, w.emu, "_Z16SearchSpawnFieldRiS_S_ib", ref(x), ref(y), ref(z), int(d), b(player))
		gx, gy, gz := x, y, z
		g := w.info.SearchSpawnField(&gx, &gy, &gz, d, player)
		got := [3]int32{int32(o.OutInt(0)), int32(o.OutInt(1)), int32(o.OutInt(2))}
		if (o.EAX&0xff != 0) != g || got != [3]int32{gx, gy, gz} {
			t.Fatalf("%s %s: Go %v %v, original %d %v", where, what, g, [3]int32{gx, gy, gz}, o.EAX&0xff, got)
		}
		w.same(where+" "+what, o)
	case 2:
		f, p := w.id(r), w.id(r)
		x0, y0, z0 := int32(r.IntN(100)), int32(r.IntN(100)), int32(r.IntN(16))
		what := fmt.Sprintf("SearchFlightField(%d,%d)", f, p)
		o := call(t, w.emu, "_Z17SearchFlightFieldmmRiS_S_", f, p, ref(x0), ref(y0), ref(z0))
		gx, gy, gz := x0, y0, z0
		g := w.info.SearchFlightField(f, p, &gx, &gy, &gz)
		got := [3]int32{int32(o.OutInt(0)), int32(o.OutInt(1)), int32(o.OutInt(2))}
		if (o.EAX&0xff != 0) != g || got != [3]int32{gx, gy, gz} {
			t.Fatalf("%s %s: Go %v %v, original %d %v", where, what, g, [3]int32{gx, gy, gz}, o.EAX&0xff, got)
		}
		w.sameCalls(where+" "+what, o)
		w.same(where+" "+what, o)
	default:
		id := w.id(r)
		what := fmt.Sprintf("GetCreatureLight(%d)", id)
		o := call(t, w.emu, "_Z16GetCreatureLightmRiS_", id, ref(int32(r.IntN(50))), ref(int32(r.IntN(50))))
		gb, gc := w.info.CreatureLight(id)
		if got := [2]int32{int32(o.OutInt(0)), int32(o.OutInt(1))}; got != [2]int32{gb, gc} {
			t.Fatalf("%s %s: Go %v, original %v", where, what, [2]int32{gb, gc}, got)
		}
		w.same(where+" "+what, o)
	}
}

func TestSpawnFieldsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 24
	if testing.Short() {
		worlds = 3
	}
	inShards(t, 3, worlds, 191, 192, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSpawnWorld(t, emu, r)
			for n := 0; n < 500; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
			w.compareState(fmt.Sprintf("mundo %d fim", k))
		}
	})
}
