package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cron e o refresh de operate.c (fatia 5a) no mundo das operações sobre
// os objetos, com o destrutor virtual do monstro e o LoadSectorOrder como
// stubs.

const (
	rfRefreshX    = 0x08127bc8 // RefreshX
	rfRefreshY    = 0x08127bcc // RefreshY
	rfCylinders   = 0x081786bc // RefreshedCylinders
	rfStart       = 0x264      // TCreature::startx (starty, startz)
	rfDeletingDtr = 0x080a0020 // TCreature::~TCreature() (deleting), o slot 1 da vtable
)

type rfWorld struct {
	*objWorld
	m        *itemaction.Refresher
	unhashed map[*creature.Creature]bool
	hidden   bool // os jogadores fora das cadeias
}

func newRfWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *rfWorld {
	t.Helper()
	w := &rfWorld{objWorld: newObjWorld(t, emu, r), unhashed: map[*creature.Creature]bool{}}
	for _, fn := range []string{"_ZN9TCreatureD0Ev", "_Z15LoadSectorOrderiii", "_Z11PatchSectoriiibR15TReadScriptFileb",
		"_Z19PrepareHouseCleanupv", "_Z18FinishHouseCleanupv", "_ZN9TCreature11StartLogoutEbb"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if g := w.u32(opVtable + 4); g != rfDeletingDtr {
		t.Fatalf("o slot 1 de TCreature é %#x", g)
	}
	w.log.onPrint = opLog{w.opWorld}.Print
	cyl := 1 + r.Int32N(5)
	w.write(rfCylinders, le32(cyl))
	if r.IntN(4) != 0 { // o cilindro da vez dentro do mundo (no começo é 0/0)
		w.write(rfRefreshX, le32(1000+r.Int32N(2)))
		w.write(rfRefreshY, le32(999+r.Int32N(3)))
	}
	cfg := w.cfg
	cfg.RefreshedCylinders = cyl
	w.m = &itemaction.Refresher{Op: w.op, Config: cfg, RefreshX: int32(w.u32(rfRefreshX)), RefreshY: int32(w.u32(rfRefreshY)),
		DeleteMonster: func(c *creature.Creature) { w.rec(map[string]any{"fn": "DeleteCreature", "cr": w.addr[c]}) },
		LoadSectorOrder: func(x, y, z int32) {
			w.rec(map[string]any{"fn": "LoadSectorOrder", "x": x, "y": y, "z": z})
		},
		Houses: rfHouses{w},
		StartLogout: func(c *creature.Creature, force, stopNow bool) {
			w.rec(map[string]any{"fn": "StartLogout", "cr": w.addr[c], "force": b01(force), "stop": b01(stopNow)})
		}}
	hide := r.IntN(2) == 0
	w.hidden = hide // metade dos mundos sem jogadores à vista (os setores podem ser renovados)
	for _, c := range w.cr {
		a := w.addr[c]
		if hide && c.Type == creature.TypePlayer {
			w.same("DeleteChainCreature", call(t, emu, "_Z19DeleteChainCreatureP9TCreature", a))
			w.reg.DeleteChain(c)
			continue
		}
		w.place(c, c.Position)
		if c.Type == creature.TypePlayer && r.IntN(4) == 0 { // um jogador abaixo do chão (só a posição)
			c.Position.Z = 8 + r.Int32N(2)
			w.writePos(c)
		}
		if c.Type == creature.TypePlayer && r.IntN(3) == 0 { // um jogador num setor vizinho (só a posição)
			p := c.Position
			if r.IntN(2) == 0 {
				p.X += 32 + r.Int32N(20)
			} else {
				p.Y += 32 + r.Int32N(20)
			}
			w.place(c, p)
		}
		if c.Type == creature.TypeNPC {
			c.Start = world.Point{X: 32000 + r.Int32N(32), Y: 32000 + r.Int32N(32), Z: []int32{7, 7, 6}[r.IntN(3)]}
			w.write(a+rfStart, append(append(le32(c.Start.X), le32(c.Start.Y)...), le32(c.Start.Z)...))
		}
	}
	w.compareRf("começo")
	return w
}

// rfHouses registra a limpeza das casas (stub no original).
type rfHouses struct{ w *rfWorld }

func (h rfHouses) PrepareCleanup() { h.w.rec(map[string]any{"fn": "PrepareHouseCleanup"}) }
func (h rfHouses) FinishCleanup() error {
	h.w.rec(map[string]any{"fn": "FinishHouseCleanup"})
	return nil
}

// block põe coisas intransponíveis nos campos de algumas criaturas e em
// volta (o que um patch faria), nos dois lados.
func (w *rfWorld) block(r *rand.Rand) {
	for _, c := range w.cr {
		p := c.Position
		if p.Z < 5 || r.IntN(2) == 0 {
			continue
		}
		for dx := int32(-1); dx <= 1; dx++ {
			for dy := int32(-1); dy <= 1; dy++ {
				if (dx == 0 && dy == 0) || r.IntN(3) == 0 {
					w.put(w.field(p.X+dx, p.Y+dy, p.Z), []int32{119, 121, 122}[r.IntN(3)], 0)
				}
			}
		}
	}
	w.rescan()
}

func (w *rfWorld) compareRf(where string) {
	t := w.t
	t.Helper()
	if g := [2]int32{int32(w.u32(rfRefreshX)), int32(w.u32(rfRefreshY))}; g != [2]int32{w.m.RefreshX, w.m.RefreshY} {
		t.Fatalf("%s: RefreshX/Y Go %d/%d, original %v", where, w.m.RefreshX, w.m.RefreshY, g)
	}
	w.compareObj(where)
}

func (w *rfWorld) done(where string, o emuclient.Result) {
	w.t.Helper()
	w.same(where, o)
	w.compareRf(where)
	w.rescan()
}

// place põe a criatura (só a posição e a cadeia) em p, nos dois lados.
func (w *rfWorld) place(c *creature.Creature, p world.Point) {
	a := w.addr[c]
	o := call(w.t, w.emu, "_Z19DeleteChainCreatureP9TCreature", a)
	w.reg.DeleteChain(c)
	w.same("DeleteChainCreature", o)
	c.Position = p
	w.writePos(c)
	o = call(w.t, w.emu, "_Z19InsertChainCreatureP9TCreatureii", a, int(p.X), int(p.Y))
	w.reg.InsertChain(c, p.X, p.Y)
	w.same("InsertChainCreature", o)
}

// probe põe por um momento um jogador das cadeias na borda da busca de
// SectorRefreshable (a 30 a 32 campos do centro) e compara.
func (w *rfWorld) probe(r *rand.Rand, where string) {
	t := w.t
	var pl []*creature.Creature
	for _, c := range w.cr {
		if c.Type == creature.TypePlayer && w.reg.Get(c.ID) != nil && !w.hidden {
			pl = append(pl, c)
		}
	}
	if len(pl) == 0 {
		return
	}
	c := pl[r.IntN(len(pl))]
	old := c.Position
	sx, sy := int32(1000+r.IntN(2)), int32(1000+r.IntN(2))
	cx, cy := sx*32+16, sy*32+16
	d := func(center int32, s int32) int32 { // para dentro do mapa
		k := 30 + r.Int32N(3)
		if s == 1001 {
			return center - k
		}
		return center + k
	}
	p := world.Point{X: cx + r.Int32N(9) - 4, Y: cy + r.Int32N(9) - 4, Z: 5 + r.Int32N(5)}
	if r.IntN(2) == 0 {
		p.X = d(cx, sx)
	} else {
		p.Y = d(cy, sy)
	}
	w.place(c, p)
	sz := 4 + r.Int32N(7)
	where += fmt.Sprintf(" borda %v SectorRefreshable(%d,%d,%d)", p, sx, sy, sz)
	o := call(t, w.emu, "_Z17SectorRefreshableiii", sx, sy, sz)
	if g := w.m.Refreshable(sx, sy, sz); g != (o.EAX&0xff != 0) {
		t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
	}
	w.same(where, o)
	w.place(c, old)
	w.compareRf(where)
}

// sector é um setor qualquer, às vezes fora do mundo.
func (w *rfWorld) sector(r *rand.Rand) (int32, int32, int32) {
	return 999 + r.Int32N(4), 999 + r.Int32N(4), 4 + r.Int32N(7)
}

// markRefresh liga a flag Refresh do setor (que existe) nos dois lados.
func (w *rfWorld) markRefresh(sx, sy, sz int32) bool {
	c := w.cfg
	if sx < c.SectorXMin || sx > c.SectorXMax || sy < c.SectorYMin || sy > c.SectorYMax || sz < c.SectorZMin || sz > c.SectorZMax {
		return false
	}
	sec := w.st.Sector(sx, sy, sz)
	if sec == nil {
		return false
	}
	grid, err := w.emu.ReadGlobalU32("Sector")
	if err != nil {
		w.t.Fatal(err)
	}
	h, err := w.emu.Read(grid, 28)
	if err != nil {
		w.t.Fatal(err)
	}
	i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(h[off:])) }
	xmin, ymin, zmin, dx, dy := i32(0), i32(4), i32(8), i32(12), i32(16)
	p := w.u32(uint32(i32(24)) + 4*uint32((sz-zmin)*dx*dy+(sy-ymin)*dx+(sx-xmin)))
	sec.MapFlags |= world.FieldRefresh
	w.write(p+sectorMapFlags, []byte{sec.MapFlags})
	return true
}

// refreshData monta os dados de um refresh: campos do setor (muitas vezes
// os das criaturas e os vizinhos) com chão, paredes e coisas.
func (w *rfWorld) refreshData(r *rand.Rand, sx, sy, sz int32) []byte {
	b := stream.NewDynamicWriteBuffer(1024)
	var fields [][2]int32
	for _, c := range w.cr {
		p := c.Position
		if p.Z == sz && p.X>>5 == sx && p.Y>>5 == sy && r.IntN(3) != 0 {
			for dx := int32(-1); dx <= 1; dx++ {
				for dy := int32(-1); dy <= 1; dy++ {
					if (dx == 0 && dy == 0) || r.IntN(2) == 0 {
						fields = append(fields, [2]int32{(p.X + dx) & 31, (p.Y + dy) & 31})
					}
				}
			}
		}
	}
	for n := r.IntN(3); n > 0; n-- {
		fields = append(fields, [2]int32{r.Int32N(32), r.Int32N(32)})
	}
	for _, f := range fields {
		_ = b.WriteByte(byte(f[0]))
		_ = b.WriteByte(byte(f[1]))
		ground := []int32{118, 118, 119, 110}[r.IntN(4)]
		_ = b.WriteWord(uint16(ground))
		_ = b.WriteByte(0xff)
		for k := r.IntN(3); k > 0; k-- {
			tp := []int32{121, 122, 102, 111, 100, 157}[r.IntN(6)]
			_ = b.WriteWord(uint16(tp))
			if tp == 100 && r.IntN(2) == 0 {
				_ = b.WriteByte(0)
				_ = b.WriteWord(102)
				_ = b.WriteByte(0xff)
				_ = b.WriteWord(0xffff)
			}
			_ = b.WriteByte(0xff)
		}
		_ = b.WriteWord(0xffff)
	}
	data := b.Bytes()
	if r.IntN(15) == 0 && len(data) > 0 {
		data = data[:r.IntN(len(data))]
	}
	return data
}

// expiring põe coisas que expiram: cadáveres (com coisas dentro), tochas,
// baús, campos de fogo.
func (w *rfWorld) expiring(r *rand.Rand) {
	for k := 1 + r.IntN(4); k > 0; k-- {
		c := w.cr[r.IntN(len(w.cr))]
		con := w.field(c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, 7)
		if r.IntN(4) == 0 && len(w.boxes) > 0 {
			con = w.boxes[r.IntN(len(w.boxes))]
		}
		tp := []int32{154, 154, 155, 156, 157, 158, 103, 109, 114}[r.IntN(9)]
		obj := w.put(con, tp, 0)
		if tp == 114 && r.IntN(2) == 0 { // a pilha que não se troca (SplitObject): é apagada
			w.setAmount(obj, 2+r.Uint32N(9))
		}
		if tp == 154 || tp == 158 {
			for j := r.IntN(5); j > 0; j-- {
				w.put(obj, []int32{102, 103, 117, 123, 157}[r.IntN(5)], 0)
			}
		}
	}
	w.rescan()
}

func (w *rfWorld) rfStep(r *rand.Rand, where string) {
	t, m := w.t, w.m
	switch r.IntN(10) {
	case 0, 1:
		if r.IntN(2) == 0 {
			w.probe(r, where)
			return
		}
		sx, sy, sz := w.sector(r)
		where += fmt.Sprintf(" SectorRefreshable(%d,%d,%d)", sx, sy, sz)
		o := call(t, w.emu, "_Z17SectorRefreshableiii", sx, sy, sz)
		if g := m.Refreshable(sx, sy, sz); g != (o.EAX&0xff != 0) {
			t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
		}
		w.done(where, o)
	case 2, 3, 4:
		sx, sy, sz := int32(1000), int32(1000), []int32{7, 7, 6, 5, 8}[r.IntN(5)]
		if r.IntN(4) == 0 {
			sx, sy, sz = w.sector(r)
		}
		if r.IntN(5) != 0 {
			w.markRefresh(sx, sy, sz)
		}
		data := w.refreshData(r, sx, sy, sz)
		addr, err := w.emu.Alloc(len(data)+1, data)
		if err != nil {
			t.Fatal(err)
		}
		where += fmt.Sprintf(" RefreshSector(%d,%d,%d, %x)", sx, sy, sz, data)
		o := call(t, w.emu, "_Z13RefreshSectoriiiPhi", sx, sy, sz, addr, len(data))
		m.RefreshSector(sx, sy, sz, data)
		w.done(where, o)
	case 5:
		where += " RefreshCylinders()"
		o := call(t, w.emu, "_Z16RefreshCylindersv")
		m.RefreshCylinders()
		w.done(where, o)
	case 6:
		w.expiring(r)
	case 7:
		if r.IntN(2) == 0 {
			w.block(r)
		}
		sx, sy, sz := int32(1000), int32(1000), []int32{7, 7, 6, 5}[r.IntN(4)]
		if r.IntN(4) == 0 {
			sx, sy, sz = w.sector(r)
		}
		full, save := r.IntN(2) == 0, r.IntN(2) == 0
		where += fmt.Sprintf(" ApplyPatch(%d,%d,%d,%v,%v)", sx, sy, sz, full, save)
		o := call(t, w.emu, "_Z10ApplyPatchiiibR15TReadScriptFileb", sx, sy, sz, b01(full), 0, b01(save))
		if err := m.ApplyPatch(sx, sy, sz, func() error {
			w.rec(map[string]any{"fn": "PatchSector", "x": sx, "y": sy, "z": sz, "full": b01(full)})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		w.done(where, o)
	case 8:
		w.setRound(w.round + uint32(r.IntN(4)))
		where += " ProcessCronSystem()"
		o := call(t, w.emu, "_Z17ProcessCronSystemv")
		w.op.ProcessCron()
		w.done(where, o)
	case 9:
		if r.IntN(6) == 0 { // alguém sai do hash e fica na cadeia
			c := w.cr[r.IntN(len(w.cr))]
			if !w.unhashed[c] {
				w.unhashed[c] = true
				w.same("DelID", call(t, w.emu, "_ZN9TCreature5DelIDEv", w.addr[c]))
				w.reg.DelID(c)
			}
			return
		}
		w.objRefresh(r)
	}
}

func TestRefreshAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 341, 342, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newRfWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.rfStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
}
