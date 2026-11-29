package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O TCreature na memória do emulador (os campos do registro).
const (
	rgSize      = 0x300
	rgID        = 0x208
	rgNextHash  = 0x20c
	rgNextChain = 0x210
	rgPos       = 0x270
	rgType      = 0x28c
	tfcSize     = 0x28 // TFindCreatures
	hashList    = 0x081c3780
	crList      = 0x081c4720 // CreatureList (vector<TCreature*>)
	crFirstFree = 0x081c4740
	crNextID    = 0x081ee760
	crChains    = 0x081ee774 // FirstChainCreature (matrix<unsigned long>*)
	killedCr    = 0x081ee780
	killedPl    = 0x081eef80
)

type crWorld struct {
	*mapWorld
	reg    *creature.Registry
	kills  creature.KillStatistics
	races  *creature.Races
	cr     []*creature.Creature
	addr   map[*creature.Creature]uint32
	byAddr map[uint32]*creature.Creature
	errs   []string
	calls  []string
	objs   []world.Object // objetos de criatura no mapa
	// o que o jogo real nunca faz (e daria ciclos nas listas): pôr de novo
	// no hash ou na cadeia, ou uma criatura de ID repetido numa cadeia
	inHash, inChain, dup map[*creature.Creature]bool
	frozen               bool // uma criatura saiu do hash dentro de uma cadeia: nada mais entra nas cadeias
	fields               [][3]int32
}

type crLog struct{ w *crWorld }

func (l crLog) Error(s string) { l.w.errs = append(l.w.errs, s) }

func newCrWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *crWorld {
	t.Helper()
	return newCrWorldSrv(t, emu, r, mapObjectsSrv)
}

func newCrWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *crWorld {
	t.Helper()
	return newCrWorldMap(t, emu, r, srv, housesMapDat)
}

// newCrWorldMap é newCrWorldSrv sobre outro map.dat.
func newCrWorldMap(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv, mapDat string) *crWorld {
	t.Helper()
	w := &crWorld{mapWorld: newMapWorldFromMapDat(t, emu, mapDat, srv), addr: map[*creature.Creature]uint32{},
		byAddr: map[uint32]*creature.Creature{}, inHash: map[*creature.Creature]bool{}, inChain: map[*creature.Creature]bool{},
		dup: map[*creature.Creature]bool{}}
	call(t, emu, "_GLOBAL__I_HashList")
	o := call(t, emu, "_Z10InitSectoriii", 1000, 1000, 7)
	w.st.InitSector(1000, 1000, 7)
	w.same("InitSector", o)
	if err := emu.Stub("_Z19KillStatisticsOrderiPcPiS0_"); err != nil {
		t.Fatal(err)
	}
	w.log.to = &w.errs
	w.reg = creature.NewRegistry(w.cfg, w.st, crLog{w})
	cfg := w.cfg
	m, err := emu.Alloc(0x14, nil)
	if err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_ZN6matrixImEC1Eiiiim", m, 2*cfg.SectorXMin, 2*cfg.SectorXMax+1, 2*cfg.SectorYMin, 2*cfg.SectorYMax+1, 0)
	w.write(crChains, le32(int32(m)))
	w.write(crNextID, le32(creature.FirstNonplayerID))
	// algumas raças com nomes, para as estatísticas
	w.races = creature.NewRaces(w.cat, crLog{w})
	for i, n := range []string{"", "human", "rat", "orc spearman", "demon", "human"} {
		if i == 0 || n == "" {
			continue
		}
		d := &w.races.Data[i*7]
		d.Name, d.Article = n, []string{"a", "an", ""}[r.IntN(3)]
		b := make([]byte, 33)
		copy(b, d.Name)
		copy(b[30:], d.Article)
		w.write(raceData+uint32(i*7)*rdSize, b)
	}
	// campos do mapa e criaturas neles
	for k := 0; k < 12; k++ {
		x, y := 32000+r.Int32N(32), 32000+r.Int32N(32)
		w.fields = append(w.fields, [3]int32{x, y, 7})
	}
	w.errs = nil
	return w
}

func (w *crWorld) write(addr uint32, b []byte) {
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *crWorld) u32(addr uint32) uint32 {
	b, err := w.emu.Read(addr, 4)
	if err != nil {
		w.t.Fatal(err)
	}
	return binary.LittleEndian.Uint32(b)
}

func (w *crWorld) objArg(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

// newCreature cria uma criatura (sem ID) nos dois lados.
func (w *crWorld) newCreature(r *rand.Rand) *creature.Creature {
	c := &creature.Creature{Type: creature.Type(r.IntN(3))}
	if r.IntN(15) == 0 {
		c.Type = 3 // um tipo que nenhuma máscara pega
	}
	c.Position = w.randPos(r)
	mem := make([]byte, rgSize)
	binary.LittleEndian.PutUint32(mem[rgType:], uint32(c.Type))
	a, err := w.emu.Alloc(len(mem), mem)
	if err != nil {
		w.t.Fatal(err)
	}
	w.addr[c], w.byAddr[a] = a, c
	w.writePos(c)
	w.cr = append(w.cr, c)
	return c
}

func (w *crWorld) randPos(r *rand.Rand) world.Point {
	switch r.IntN(10) {
	case 0: // fora dos setores (inclusive o bloco logo depois do fim da matriz, em x ou em y)
		ex, ey := 32*(w.cfg.SectorXMax+1)+r.Int32N(16), 32*(w.cfg.SectorYMax+1)+r.Int32N(16)
		switch r.IntN(3) {
		case 0:
			return world.Point{X: ex, Y: 32000 + r.Int32N(40), Z: 7}
		case 1:
			return world.Point{X: 32000 + r.Int32N(40), Y: ey, Z: 7}
		}
		return world.Point{X: []int32{5, 40000, 31000}[r.IntN(3)], Y: 32000 + r.Int32N(40), Z: 7}
	case 1:
		return world.Point{X: 0, Y: 0, Z: 7}
	}
	return world.Point{X: 31990 + r.Int32N(60), Y: 31990 + r.Int32N(60), Z: r.Int32N(16)}
}

func (w *crWorld) writePos(c *creature.Creature) {
	p := c.Position
	w.write(w.addr[c]+rgPos, append(append(le32(p.X), le32(p.Y)...), le32(p.Z)...))
}

// same compara as chamadas e os erros.
func (w *crWorld) same(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(calls, "\n"), strings.Join(w.calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, e, g)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
}

// compareAll confere HashList, CreatureList, FirstChainCreature,
// NextCreatureID, cada criatura e as estatísticas.
func (w *crWorld) compareAll(where string) {
	t := w.t
	t.Helper()
	hash, err := w.emu.Read(hashList, 4000)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		var g []uint32
		for a := binary.LittleEndian.Uint32(hash[4*i:]); a != 0; a = w.u32(a + rgNextHash) {
			g = append(g, a)
			if len(g) > 100 {
				t.Fatalf("%s: HashList[%d] em ciclo", where, i)
			}
		}
		var e []uint32
		for _, c := range w.reg.Hash(i) {
			e = append(e, w.addr[c])
		}
		if fmt.Sprint(g) != fmt.Sprint(e) {
			t.Fatalf("%s: HashList[%d] Go %x, original %x", where, i, e, g)
		}
	}
	if n := int(int32(w.u32(crFirstFree))); n != len(w.reg.List) {
		t.Fatalf("%s: FirstFreeCreature Go %d, original %d", where, len(w.reg.List), n)
	}
	for i, c := range w.reg.List {
		if g := w.u32(call(t, w.emu, "_ZN6vectorIP9TCreatureEclEi", uint32(crList), int32(i)).EAX); g != w.addr[c] {
			t.Fatalf("%s: CreatureList[%d] Go %#x, original %#x", where, i, w.addr[c], g)
		}
	}
	if g := w.u32(crNextID); g != w.reg.NextID {
		t.Fatalf("%s: NextCreatureID Go %#x, original %#x", where, w.reg.NextID, g)
	}
	m := w.u32(crChains)
	data := w.u32(m + 0x10)
	blocks := w.reg.Blocks()
	raw, err := w.emu.Read(data, 4*len(blocks))
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range blocks {
		if g := binary.LittleEndian.Uint32(raw[4*i:]); g != v {
			t.Fatalf("%s: FirstChainCreature[%d] Go %#x, original %#x", where, i, v, g)
		}
	}
	for _, c := range w.cr {
		a := w.addr[c]
		if g := [2]uint32{w.u32(a + rgID), w.u32(a + rgNextChain)}; g != [2]uint32{c.ID, c.NextChain} {
			t.Fatalf("%s: criatura %#x Go ID %d next %d, original %v", where, a, c.ID, c.NextChain, g)
		}
	}
	kc, err := w.emu.Read(killedCr, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kp, err := w.emu.Read(killedPl, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < creature.NumRaces; i++ {
		if g := [2]int32{int32(binary.LittleEndian.Uint32(kc[4*i:])), int32(binary.LittleEndian.Uint32(kp[4*i:]))}; g !=
			[2]int32{w.kills.Creatures[i], w.kills.Players[i]} {
			t.Fatalf("%s: estatística da raça %d Go %d/%d, original %v", where, i, w.kills.Creatures[i], w.kills.Players[i], g)
		}
	}
	w.compareState(where)
}

// pick é uma criatura dos dois lados (às vezes NULL) que passa em ok.
func (w *crWorld) pick(r *rand.Rand, null bool, ok func(*creature.Creature) bool) (*creature.Creature, uint32) {
	if null && r.IntN(20) == 0 {
		return nil, 0
	}
	var cs []*creature.Creature
	for _, c := range w.cr {
		if ok == nil || ok(c) {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return nil, 0
	}
	c := cs[r.IntN(len(cs))]
	return c, w.addr[c]
}

// chainable diz se a criatura pode estar numa cadeia sem criar ciclos: com
// um ID único, no hash, e as cadeias inteiras.
func (w *crWorld) chainable(c *creature.Creature) bool {
	return c.ID != 0 && w.inHash[c] && !w.dup[c] && !w.frozen
}

// setID dá o ID nos dois lados e anota se ele já existia.
func (w *crWorld) setID(where string, c *creature.Creature, id uint32) {
	for _, q := range w.cr { // o ID de quem está numa cadeia desviaria a cadeia
		if id != 0 && q.ID == id && w.inChain[q] {
			id = 0
		}
	}
	o := call(w.t, w.emu, "_ZN9TCreature5SetIDEm", w.addr[c], id)
	before := len(w.errs)
	w.reg.SetID(c, id)
	for _, e := range w.errs[before:] {
		if strings.Contains(e, "Doppelte") {
			for _, q := range w.cr { // todas as de ID repetido
				if q.ID == c.ID {
					w.dup[q] = true
				}
			}
		}
	}
	w.inHash[c] = true
	w.same(where, o)
}

// someID é um ID de criatura, de jogador, de monstro ou que não existe.
func (w *crWorld) someID(r *rand.Rand) uint32 {
	if len(w.cr) > 0 && r.IntN(3) != 0 {
		id := w.cr[r.IntN(len(w.cr))].ID
		if r.IntN(4) == 0 {
			id += 1000 // a mesma lista do hash
		}
		return id
	}
	return []uint32{0, 1, 1000, 1001, 2000, creature.FirstNonplayerID, creature.FirstNonplayerID + 1000,
		creature.FirstNonplayerID - 1, 0xffffffff, 295}[r.IntN(10)] // 295: a lista do hash de 0xffffffff
}

func (w *crWorld) find(where string, f *creature.Find, tfc uint32) {
	t := w.t
	for n := 0; ; n++ {
		o := call(t, w.emu, "_ZN14TFindCreatures7getNextEv", tfc)
		g := f.Next()
		if o.EAX != g {
			t.Fatalf("%s getNext %d: Go %d, original %d", where, n, g, o.EAX)
		}
		w.same(fmt.Sprintf("%s getNext %d", where, n), o)
		if g == 0 || n > 200 {
			return
		}
	}
}

func (w *crWorld) op(r *rand.Rand, where string) {
	t := w.t
	switch r.IntN(16) {
	case 0, 1: // uma criatura nova com ID
		if r.IntN(25) == 0 { // 18 monstros seguidos e o próximo ID de volta ao começo: 17 repetidos
			start := w.reg.NextID
			for k := 0; k < 18; k++ {
				w.setID(where+" SetID em série", w.newCreature(r), 0)
			}
			w.reg.NextID = start
			w.write(crNextID, le32(int32(start)))
			w.setID(where+" SetID repetido", w.newCreature(r), 0)
			break
		}
		c := w.newCreature(r)
		id := uint32(0)
		switch r.IntN(4) {
		case 0:
			id = 1 + r.Uint32N(2000) // de jogador (às vezes repetido)
		case 1:
			id = w.someID(r)
		}
		if r.IntN(10) == 0 { // um monstro já com o próximo ID: repete
			id = 0
			w.reg.NextID = creature.FirstNonplayerID + r.Uint32N(5)
			if r.IntN(4) == 0 { // passa de 0xffffffff: uma criatura de ID 0 entra no hash
				w.reg.NextID = 0xffffffff
			}
			w.write(crNextID, le32(int32(w.reg.NextID)))
		}
		w.setID(where+fmt.Sprintf(" SetID(%d)", id), c, id)
	case 2: // SetID de novo, fora do hash (já tem ID)
		c, _ := w.pick(r, false, func(c *creature.Creature) bool { return !w.inHash[c] && !w.inChain[c] })
		if c == nil {
			return
		}
		w.setID(where+" SetID de novo", c, w.someID(r))
	case 3: // DelID (no jogo, a criatura já saiu da cadeia; às vezes não)
		broken := r.IntN(8) == 0
		c, a := w.pick(r, false, func(c *creature.Creature) bool {
			if w.inChain[c] {
				return broken && w.inHash[c] && !w.dup[c]
			}
			if w.inHash[c] {
				return !w.dup[c]
			}
			for _, q := range w.cr { // fora do hash: só se nenhuma no hash tem o ID (tiraria a outra)
				if q.ID == c.ID && w.inHash[q] {
					return false
				}
			}
			return true
		})
		if c == nil {
			return
		}
		where += " DelID"
		o := call(t, w.emu, "_ZN9TCreature5DelIDEv", a)
		w.reg.DelID(c)
		w.same(where, o)
		if !w.dup[c] {
			w.inHash[c] = false
		}
		if w.inChain[c] {
			w.frozen = true
		}
	case 4:
		c, a := w.pick(r, false, nil)
		if c == nil {
			return
		}
		where += " SetInCrList"
		o := call(t, w.emu, "_ZN9TCreature11SetInCrListEv", a)
		w.reg.SetInCrList(c)
		w.same(where, o)
	case 5:
		c, a := w.pick(r, false, nil)
		if c == nil {
			return
		}
		where += " DelInCrList"
		o := call(t, w.emu, "_ZN9TCreature11DelInCrListEv", a)
		w.reg.DelInCrList(c)
		w.same(where, o)
	case 6, 7:
		c, a := w.pick(r, true, func(c *creature.Creature) bool { return !w.inChain[c] && w.chainable(c) })
		x, y := int32(0), int32(0)
		if r.IntN(2) == 0 {
			p := w.randPos(r)
			x, y = p.X, p.Y
		}
		where += fmt.Sprintf(" InsertChainCreature(%d,%d)", x, y)
		o := call(t, w.emu, "_Z19InsertChainCreatureP9TCreatureii", a, int(x), int(y))
		w.reg.InsertChain(c, x, y)
		w.same(where, o)
		if c != nil {
			w.inChain[c] = true
			if x != 0 || y != 0 { // a cadeia é a do bloco de x/y: a posição vai junto
				if x != 0 {
					c.Position.X = x
				}
				if y != 0 {
					c.Position.Y = y
				}
				w.writePos(c)
			}
		}
	case 8:
		c, a := w.pick(r, true, func(c *creature.Creature) bool { return !w.dup[c] }) // às vezes fora de cadeia
		where += " DeleteChainCreature"
		o := call(t, w.emu, "_Z19DeleteChainCreatureP9TCreature", a)
		w.reg.DeleteChain(c)
		w.same(where, o)
		if c != nil {
			w.inChain[c] = false
		}
	case 9: // MoveChainCreature e a posição nova
		c, a := w.pick(r, true, func(c *creature.Creature) bool { return w.inChain[c] && w.chainable(c) })
		p := w.randPos(r)
		where += fmt.Sprintf(" MoveChainCreature(%d,%d)", p.X, p.Y)
		o := call(t, w.emu, "_Z17MoveChainCreatureP9TCreatureii", a, int(p.X), int(p.Y))
		w.reg.MoveChain(c, p.X, p.Y)
		w.same(where, o)
		if c != nil { // com 0, a cadeia fica no bloco da posição de antes
			if p.X != 0 {
				c.Position.X = p.X
			}
			if p.Y != 0 {
				c.Position.Y = p.Y
			}
			w.writePos(c)
		}
	case 10: // a posição de quem não está numa cadeia muda
		c, _ := w.pick(r, false, func(c *creature.Creature) bool { return !w.inChain[c] })
		if c == nil {
			return
		}
		c.Position = w.randPos(r)
		w.writePos(c)
		return
	case 11:
		id := w.someID(r)
		o := call(t, w.emu, "_Z11GetCreaturem", id)
		g := w.reg.Get(id)
		if (g == nil) != (o.EAX == 0) || (g != nil && w.addr[g] != o.EAX) {
			t.Fatalf("%s GetCreature(%d): Go %v, original %#x", where, id, g, o.EAX)
		}
		w.same(where+" GetCreature", o)
		if r.IntN(2) == 0 {
			o := call(t, w.emu, "_Z16IsCreaturePlayerm", id)
			if (o.EAX&0xff != 0) != creature.IsPlayerID(id) {
				t.Fatalf("%s IsCreaturePlayer(%d): Go %v, original %d", where, id, creature.IsPlayerID(id), o.EAX&0xff)
			}
		}
	case 12: // GetCreature(Object) de um objeto de criatura no mapa
		f := w.fields[r.IntN(len(w.fields))]
		con := w.st.MapContainer(f[0], f[1], f[2])
		w.same("GetMapContainer", call(t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), f[0], f[1], f[2]))
		id := w.someID(r)
		obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
		o := call(t, w.emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(item.CreatureContainer)), int(id))
		w.same("SetObject", o)
		w.objs = append(w.objs, obj)
		target := w.objs[r.IntN(len(w.objs))]
		if r.IntN(5) == 0 {
			target = con // não é criatura
		}
		o = call(t, w.emu, "_Z11GetCreature6Object", w.objArg(target))
		g := w.reg.GetByObject(target)
		if (g == nil) != (o.EAX == 0) || (g != nil && w.addr[g] != o.EAX) {
			t.Fatalf("%s GetCreature(Object %d): Go %v, original %#x", where, target, g, o.EAX)
		}
		w.same(where+" GetCreature(Object)", o)
	case 13, 14: // uma busca
		mask := int32(r.IntN(8))
		rx, ry := r.Int32N(20), r.Int32N(20)
		tfc, err := w.emu.Alloc(tfcSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		var f *creature.Find
		var o emuclient.Result
		switch r.IntN(3) {
		case 0:
			p := w.randPos(r)
			where += fmt.Sprintf(" TFindCreatures(%d,%d,%d,%d,%d)", rx, ry, p.X, p.Y, mask)
			o = call(t, w.emu, "_ZN14TFindCreaturesC1Eiiiii", tfc, int(rx), int(ry), int(p.X), int(p.Y), int(mask))
			f = w.reg.FindAround(rx, ry, p.X, p.Y, mask)
		case 1:
			id := w.someID(r)
			where += fmt.Sprintf(" TFindCreatures(%d,%d,id %d,%d)", rx, ry, id, mask)
			o = call(t, w.emu, "_ZN14TFindCreaturesC1Eiimi", tfc, int(rx), int(ry), id, int(mask))
			f = w.reg.FindNear(rx, ry, id, mask)
		default:
			obj := world.Object(9999999)
			if len(w.objs) > 0 && r.IntN(5) != 0 {
				obj = w.objs[r.IntN(len(w.objs))]
			}
			where += fmt.Sprintf(" TFindCreatures(%d,%d,obj %d,%d)", rx, ry, obj, mask)
			o = call(t, w.emu, "_ZN14TFindCreaturesC1Eii6Objecti", tfc, int(rx), int(ry), w.objArg(obj), int(mask))
			f = w.reg.FindNearObject(rx, ry, obj, mask)
		}
		w.same(where, o)
		w.find(where, f, tfc)
		if r.IntN(3) == 0 { // de novo, com initSearch (às vezes em volta da que era pulada)
			p := w.randPos(r)
			if c := w.reg.Get(w.someID(r)); c != nil && r.IntN(2) == 0 {
				p = c.Position
			}
			o := call(t, w.emu, "_ZN14TFindCreatures10initSearchEiiiii", tfc, int(rx), int(ry), int(p.X), int(p.Y), int(mask))
			f.InitSearch(rx, ry, p.X, p.Y, mask)
			w.same(where+" initSearch", o)
			w.find(where+" initSearch", f, tfc)
		}
	case 15: // estatísticas de mortes
		switch r.IntN(6) {
		case 0:
			where += " InitKillStatistics"
			o := call(t, w.emu, "_Z18InitKillStatisticsv")
			w.kills.Init()
			w.same(where, o)
		case 1:
			where += " WriteKillStatistics"
			o := call(t, w.emu, []string{"_Z19WriteKillStatisticsv", "_Z18ExitKillStatisticsv"}[r.IntN(2)])
			w.kills.Write(w.races, func(names []string, players, creatures []int32) {
				var ln []string
				for _, n := range names {
					ln = append(ln, fromLatin1(n))
				}
				if ln == nil {
					ln = []string{}
				}
				if players == nil {
					players, creatures = []int32{}, []int32{}
				}
				w.calls = append(w.calls, canon(map[string]any{"fn": "KillStatisticsOrder", "names": ln, "players": players,
					"creatures": creatures}))
			})
			w.same(where, o)
		default:
			a, v := int32(7*r.IntN(6)), int32(7*r.IntN(6))
			if r.IntN(4) == 0 {
				a = 0
			}
			where += fmt.Sprintf(" AddKillStatistics(%d,%d)", a, v)
			o := call(t, w.emu, "_Z17AddKillStatisticsii", int(a), int(v))
			w.kills.Add(w.races, a, v)
			w.same(where, o)
		}
	}
	w.compareAll(where)
}

func TestCreatureRegistryAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 271, 272, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCrWorld(t, emu, r)
			for n := 0; n < 250; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
