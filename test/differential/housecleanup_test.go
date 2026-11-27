package differential

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/characterfile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// cleanupSrv tem armário e baú de depot, objetos pendurados na parede,
// um container fixo e um móvel que não se leva.
var cleanupSrv = housesSrv + `TypeID = 120
Name = "a depot chest"
Flags = {Container}
Attributes = {Meaning=21}
TypeID = 121
Name = "a locker"
Flags = {Container, Unmove}
Attributes = {Meaning=20}
TypeID = 122
Name = "a picture"
Flags = {HookSouth, Take}
TypeID = 123
Name = "a mirror"
Flags = {HookEast, Take}
TypeID = 124
Name = "a dresser"
Flags = {Container, Unmove}
TypeID = 125
Name = "a table"
Flags = {Container}
TypeID = 126
Name = "a statue"
Flags = {Take, Unmove}
`

// cleanupMapDat põe o ponto de partida num setor carregado (o armário de
// depot fica lá).
var cleanupMapDat = strings.Replace(housesMapDat, "NewbieStart = [32097,32219,7]", "NewbieStart = [32010,32040,7]", 1)

const (
	playerOffPos      = 0x270
	playerOffCrObject = 0x2d0
	helpDepotSize     = 12
	rightEnterHouses  = 59
)

type cleanupWorld struct {
	*ownersWorld
	pool    *player.Pool
	cl      *housing.Cleanup
	kick    housing.Kicker
	players *fakePlayers
	guests  []*port.HouseGuest
	guestAt map[*port.HouseGuest]uint32 // endereço do TPlayer no emulador
	// slotsDue liga a comparação de todos os objetos (limpezas e fim do mundo).
	slotsDue bool
	hooks    []world.Point // onde há algo pendurado na parede
}

// fakePlayers são as criaturas do lado Go, iguais aos stubs do emulador.
type fakePlayers struct {
	w        *cleanupWorld
	around   []*port.HouseGuest
	rights   map[uint32]bool
	moveCode int32
}

func (f *fakePlayers) rec(format string, args ...any) {
	f.w.calls.calls = append(f.w.calls.calls, fmt.Sprintf(format, args...))
}

func (f *fakePlayers) PlayersAround(rx, ry, cx, cy int32) []*port.HouseGuest {
	f.rec("TFindCreatures %d %d %d %d 1", rx, ry, cx, cy)
	return f.around
}
func (f *fakePlayers) EnterHouses(id uint32) bool { return f.rights[id] }
func (f *fakePlayers) Move(cr, dest world.Object) error {
	f.rec("Move 0 %d %d -1", cr, dest)
	if f.moveCode != 0 {
		return result.Result(f.moveCode)
	}
	return nil
}
func (f *fakePlayers) GraphicalEffect(obj world.Object, e int32) {
	f.rec("GraphicalEffect %d %d", obj, e)
}

// cleanupCalls traduz as chamadas novas do stream "call" (as outras vêm
// de emuCalls).
func cleanupCalls(t *testing.T, o emuclient.Result) []string {
	t.Helper()
	var out []string
	for _, x := range o.Output {
		if x[0] != "call" {
			continue
		}
		var c struct {
			Fn                     string
			House, Creature        int
			Obj1, Obj2             uint32
			Obj, Attr, Value       uint32
			Con, Type, Cr, Dest    uint32
			Count                  int32
			Effect, Rx, Ry, Cx, Cy int32
			Mask                   int32
		}
		if err := json.Unmarshal([]byte(x[1]), &c); err != nil {
			t.Fatal(err)
		}
		switch c.Fn {
		case "UseObjects":
			out = append(out, fmt.Sprintf("UseObjects %d %d %d", c.Creature, c.Obj1, c.Obj2))
		case "Change":
			out = append(out, fmt.Sprintf("Change %d %d %d", c.Obj, c.Attr, c.Value))
		case "Create":
			out = append(out, fmt.Sprintf("Create %d %d", c.Con, c.Type))
		case "Move":
			out = append(out, fmt.Sprintf("Move %d %d %d %d", c.Cr, c.Obj, c.Dest, c.Count))
		case "GraphicalEffect":
			out = append(out, fmt.Sprintf("GraphicalEffect %d %d", c.Obj, c.Effect))
		case "TFindCreatures":
			out = append(out, fmt.Sprintf("TFindCreatures %d %d %d %d %d", c.Rx, c.Ry, c.Cx, c.Cy, c.Mask))
		}
	}
	return out
}

func newCleanupWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *cleanupWorld {
	t.Helper()
	return newCleanupWorldSrv(t, emu, r, cleanupSrv)
}

func newCleanupWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *cleanupWorld {
	t.Helper()
	ow := newOwnersWorldMap(t, emu, r, cleanupMapDat, srv)
	for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
		if err := emu.Noop(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z11DelayThreadii", "_Z6Create6Object10ObjectTypem", "_ZN14TFindCreaturesC1Eiiiii",
		"_ZN14TFindCreatures7getNextEv", "_Z9GetPlayerm", "_Z4Movem6ObjectS_ibS_", "_Z15GraphicalEffect6Objecti"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if err := emu.Restore("_Z10KickGuestst"); err != nil { // o mundo de donos o troca por um stub
		t.Fatal(err)
	}
	if err := emu.WriteGlobalBytes("USERPATH", []byte("/u\x00")); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_Z14InitPlayerPoolv")
	w := &cleanupWorld{ownersWorld: ow, guestAt: map[*port.HouseGuest]uint32{}}
	env := w.m.scriptEnv()
	env.Log = w.log.Error
	fs := characterfile.Files{Env: env, Log: w.log.Error, Now: func() int32 { return ownersNow },
		Exists: func(p string) bool { _, ok := w.m.files[p]; return ok },
		Remove: func(p string) { delete(w.m.files, p) }}
	w.pool = &player.Pool{Log: w.hlog, Mutex: &sync.Mutex{},
		Storage: characterfile.Storage{Files: fs, UserPath: "/u", Catalog: w.cat},
		Thread:  func() int32 { return selfPID },
		Now:     func() int32 { return ownersNow },
		Delay:   func(int32, int32) { t.Fatal("DelayThread inesperado") },
	}
	w.pool.Init()
	dep := player.Depots{Store: w.st, Catalog: w.cat, Log: w.log,
		Create: func(con world.Object, typ item.ObjectType) error {
			w.calls.calls = append(w.calls.calls, fmt.Sprintf("Create %d %d", con, typ.ID()))
			return nil
		}}
	w.cl = &housing.Cleanup{Houses: w.reg, Store: w.st, Catalog: w.cat, Pool: w.pool, Depots: dep}
	w.players = &fakePlayers{w: w, rights: map[uint32]bool{}}
	w.kick = housing.Kicker{Houses: w.reg, Store: w.st, Players: w.players, Beds: w.calls}
	return w
}

// setDepotNr dá a cada casa um depot (às vezes inválido) nos dois lados.
func (w *cleanupWorld) setDepotNr(r *rand.Rand) {
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		h.DepotNr = int32(r.IntN(3)) // poucos depots: o mesmo dono com duas casas no mesmo depot ou não
		if r.IntN(6) == 0 {
			h.DepotNr = 9
		}
		if err := w.emu.Write(w.houseAddr(i)+houseOffDepot, le32(h.DepotNr)); err != nil {
			w.t.Fatal(err)
		}
	}
}

// centerHouses põe o centro de cada casa junto de um campo dela (nos dois
// lados), para a varredura de CleanHouse, com distâncias pequenas, achar
// os campos.
func (w *cleanupWorld) centerHouses(r *rand.Rand) {
	fields := map[uint16][]world.Point{}
	for x := int32(32000); x < 32064; x++ {
		for y := int32(32000); y < 32064; y++ {
			if id := w.fieldHouse(x, y, 7); id != 0 {
				fields[id] = append(fields[id], world.Point{X: x, Y: y, Z: 7})
			}
		}
	}
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		f := fields[h.ID]
		if len(f) == 0 {
			continue
		}
		p := f[r.IntN(len(f))]
		h.Center = world.Point{X: p.X + int32(r.IntN(3)) - 1, Y: p.Y + int32(r.IntN(3)) - 1, Z: 7}
		switch r.IntN(4) { // o campo na borda da varredura (x ou y = centro - max - 1), com algo dentro
		case 0:
			h.Center.X = p.X + w.reg.MaxHouseX + 1
			w.place(p.X, p.Y, p.Z, 102)
		case 1:
			h.Center.Y = p.Y + w.reg.MaxHouseY + 1
			w.place(p.X, p.Y, p.Z, 102)
		}
		b := append(append(le32(h.Center.X), le32(h.Center.Y)...), le32(h.Center.Z)...)
		if err := w.emu.Write(w.houseAddr(i)+houseOffCenter, b); err != nil {
			w.t.Fatal(err)
		}
	}
}

// guestHouse é a casa onde o jogador está (às vezes outra qualquer).
func (w *cleanupWorld) guestHouse(r *rand.Rand, g *port.HouseGuest) uint16 {
	if g != nil && r.IntN(3) != 0 {
		if id := w.fieldHouse(g.Position.X, g.Position.Y, g.Position.Z); id != 0 {
			return id
		}
	}
	_, id := w.pickHouse(r)
	return id
}

// furnishHouses põe móveis nas casas e em volta: o que se leva, o que é
// fixo, containers com coisas dentro, portas com texto e quadros
// pendurados nas paredes vizinhas.
func (w *cleanupWorld) furnishHouses(r *rand.Rand) {
	for n := 5 + r.IntN(15); n > 0; n-- {
		tp := []int32{100, 100, 101, 102, 105, 118, 118, 119, 116, 122, 122, 123, 123, 124, 125, 126}[r.IntN(16)]
		x, y, z := w.houseField(r, r.IntN(3) != 0)
		switch { // na parede ao lado de um campo de casa
		case tp == 122 && r.IntN(4) != 0: // pendurado ao sul: o campo da casa fica abaixo
			x, y = x+int32(r.IntN(3))-1, y-1
		case tp == 123 && r.IntN(4) != 0: // pendurado a leste: o campo fica à direita
			x, y = x-1, y+int32(r.IntN(3))-1
		}
		obj := w.place(x, y, z, tp)
		if obj == world.None {
			continue
		}
		if tp == 122 || tp == 123 {
			w.hooks = append(w.hooks, world.Point{X: x, Y: y, Z: z})
		}
		switch tp {
		case 118, 105:
			w.setText(obj, doorText(r), r.IntN(3) == 0)
			if tp == 118 && r.IntN(2) == 0 {
				w.setAttr(obj, item.InstanceEditor, w.addText("Bubble"))
			}
		case 116:
			w.setText(obj, "Bubble", r.IntN(2) == 0)
		case 100, 124, 125:
			for k := r.IntN(4); k > 0; k-- {
				inner := w.appendTo(obj, []int32{102, 105, 100, 101}[r.IntN(4)])
				if inner != world.None && r.IntN(3) == 0 {
					w.appendTo(inner, 102)
				}
			}
		}
	}
}

func (w *cleanupWorld) addText(s string) uint32 {
	n := w.st.AddText(s)
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
	if o.EAX != n {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return n
}

func (w *cleanupWorld) setAttr(obj world.Object, a item.InstanceAttribute, v uint32) {
	w.st.SetAttribute(obj, a, v)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(obj), int32(a), v))
}

func (w *cleanupWorld) appendTo(con world.Object, tp int32) world.Object {
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(w.t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	return obj
}

// newGuests cria jogadores (TPlayer no emulador) perto das casas, às
// vezes numa cama ocupada.
func (w *cleanupWorld) newGuests(r *rand.Rand) {
	w.guests = nil
	for n := r.IntN(6); n > 0; n-- {
		v, _ := w.visitor(r)
		if v == nil {
			continue
		}
		x, y, z := w.houseField(r, r.IntN(4) != 0)
		if r.IntN(2) == 0 {
			if bed := w.place(x, y, z, bedType); bed != world.None {
				w.setText(bed, "Bubble", r.IntN(4) == 0)
			}
		}
		g := &port.HouseGuest{Visitor: *v, Creature: world.Object(0x70000 + len(w.guests)), Position: world.Point{X: x, Y: y, Z: z}}
		b := make([]byte, playerSize)
		binary.LittleEndian.PutUint32(b[playerOffID:], g.ID)
		copy(b[playerOffName:], g.Name)
		copy(b[playerOffGuild:], g.Guild)
		copy(b[playerOffRank:], g.Rank)
		for k, c := range []int32{x, y, z} {
			binary.LittleEndian.PutUint32(b[playerOffPos+4*k:], uint32(c))
		}
		binary.LittleEndian.PutUint32(b[playerOffCrObject:], uint32(g.Creature))
		addr, err := w.emu.Alloc(len(b), b)
		if err != nil {
			w.t.Fatal(err)
		}
		w.guests = append(w.guests, g)
		w.guestAt[g] = addr
	}
}

// setPlayers manda os jogadores, os direitos e os resultados aos stubs.
func (w *cleanupWorld) setPlayers(r *rand.Rand) {
	w.players.around = nil
	var ids []any
	byID := map[string]any{}
	w.players.rights = map[uint32]bool{}
	var rights []string
	for _, g := range w.guests {
		if _, dup := byID[fmt.Sprint(g.ID)]; dup {
			continue // GetPlayer acha um por ID
		}
		w.players.around = append(w.players.around, g)
		ids = append(ids, g.ID)
		byID[fmt.Sprint(g.ID)] = w.guestAt[g]
		if r.IntN(3) == 0 {
			w.players.rights[g.ID] = true
			rights = append(rights, fmt.Sprintf("%d:%d", g.ID, rightEnterHouses))
		}
	}
	if err := w.emu.QMData(map[string]any{"TFindCreatures": ids, "GetPlayer": byID, "CheckRight": rights}); err != nil {
		w.t.Fatal(err)
	}
	w.players.moveCode, w.calls.bedCode = 0, 0
	if r.IntN(8) == 0 {
		w.players.moveCode = int32(1 + r.IntN(60))
	}
	if r.IntN(4) == 0 {
		w.calls.bedCode = int32(1 + r.IntN(60))
	}
	if err := w.emu.QMSet(map[string]int{"Move": int(w.players.moveCode), "UseObjects": int(w.calls.bedCode)}); err != nil {
		w.t.Fatal(err)
	}
}

// sameAll compara o que a operação fez: exceção, logs, chamadas, o mapa,
// as casas, o pool e os depots auxiliares.
func (w *cleanupWorld) sameAll(where string, err error, o emuclient.Result) {
	t := w.t
	t.Helper()
	if errors.Is(err, player.ErrDepot) {
		err = result.Error // o original lança -1
	}
	if got := cleanupCalls(t, o); strings.Join(got, "|") != strings.Join(w.calls.calls, "|") {
		t.Fatalf("%s: chamadas Go %q, original %q", where, w.calls.calls, got)
	}
	w.calls.calls = nil
	w.sameRunNormalized(where, err, o)
	w.compareState(where)
	if w.slotsDue { // cada objeto: tipo, atributos, container (caro: só na limpeza)
		w.compareSlots(where)
	}
	w.compareLists(where)
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		if got := binary.LittleEndian.Uint32(w.read(w.houseAddr(i)+houseOffOwnerID, 4)); got != h.OwnerID {
			t.Fatalf("%s: casa %d dono Go %d, original %d", where, h.ID, h.OwnerID, got)
		}
	}
	// pool: os slots com personagem
	all, rerr := w.emu.Read(poolBase, 16*pdSize) // os personagens 1–6 ficam nos primeiros slots
	if rerr != nil {
		t.Fatal(rerr)
	}
	for i := 0; i < 16; i++ {
		g := &w.pool.Slots[i]
		b := all[i*pdSize : (i+1)*pdSize]
		hdr := slotHeader{binary.LittleEndian.Uint32(b), int32(binary.LittleEndian.Uint32(b[4:])),
			int32(binary.LittleEndian.Uint32(b[8:])), b[12] != 0}
		if hdr != goHeader(g) {
			t.Fatalf("%s: slot %d Go %+v, original %+v", where, i, goHeader(g), hdr)
		}
		if g.CharacterID == 0 {
			continue
		}
		want := *g
		want.Locked, want.Sticky, want.Dirty = 0, 0, false
		if d := decodePlayerDataBytes(t, w.emu, b); !reflect.DeepEqual(d, want) {
			t.Fatalf("%s: dados do slot %d\nGo       %+v\noriginal %+v", where, i, want, d)
		}
	}
	// depots auxiliares
	n := int(int32(w.u32("HelpDepots")))
	help := w.cl.HelpDepots()
	if n != len(help) {
		t.Fatalf("%s: HelpDepots Go %d, original %d", where, len(help), n)
	}
	vec := w.global("HelpDepot", areaVecData+4) // 12 bytes, como THouseArea
	for k, hd := range help {
		b := w.read(element(vec, areaVecData, helpDepotSize, k+1), helpDepotSize)
		got := [3]uint32{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:])}
		if got != [3]uint32{hd.CharacterID, uint32(hd.Box), uint32(hd.DepotNr)} {
			t.Fatalf("%s: HelpDepot[%d] Go %v, original %v", where, k+1, hd, got)
		}
	}
}

func (w *cleanupWorld) guestArg(g *port.HouseGuest) any {
	if g == nil {
		return 0
	}
	return int(w.guestAt[g])
}

func (w *cleanupWorld) pickGuest(r *rand.Rand) *port.HouseGuest {
	if len(w.guests) == 0 || r.IntN(15) == 0 {
		return nil
	}
	return w.guests[r.IntN(len(w.guests))]
}

func (w *cleanupWorld) pickHouse(r *rand.Rand) (int, uint16) {
	i := r.IntN(len(w.reg.Houses))
	id := w.reg.Houses[i].ID
	if r.IntN(15) == 0 {
		id = 999 // não existe
	}
	return i, id
}

func (w *cleanupWorld) op(r *rand.Rand, where string) {
	t := w.t
	switch r.IntN(10) {
	case 0, 1:
		g := w.pickGuest(r)
		id := w.guestHouse(r, g)
		where += fmt.Sprintf(" KickGuest(%d)", id)
		err := w.kick.KickGuest(id, g)
		w.sameAll(where, err, call(t, w.emu, "_Z9KickGuesttP7TPlayer", int(id), w.guestArg(g)))
	case 2, 3:
		host, guest := w.pickGuest(r), w.pickGuest(r)
		if r.IntN(3) == 0 {
			guest = host
		}
		id := w.guestHouse(r, guest)
		where += fmt.Sprintf(" KickGuestBy(%d)", id)
		err := w.kick.KickGuestBy(id, host, guest)
		w.sameAll(where, err, call(t, w.emu, "_Z9KickGuesttP7TPlayerS0_", int(id), w.guestArg(host), w.guestArg(guest)))
	case 4:
		id := w.guestHouse(r, w.pickGuest(r))
		where += fmt.Sprintf(" KickGuests(%d)", id)
		err := w.kick.KickGuests(id)
		w.sameAll(where, err, call(t, w.emu, "_Z10KickGuestst", int(id)))
	case 5:
		i, _ := w.pickHouse(r)
		var h *house.House
		addr := 0
		if r.IntN(15) != 0 {
			h, addr = &w.reg.Houses[i], int(w.houseAddr(i))
		}
		where += fmt.Sprintf(" CleanHouse(%d)", i)
		// às vezes com os dados do dono já no pool
		var d *player.Data
		pa := 0
		if h != nil && h.OwnerID != 0 && r.IntN(3) == 0 {
			d = w.pool.Assign(h.OwnerID, false)
			o := call(t, w.emu, "_Z20AssignPlayerPoolSlotmb", int(h.OwnerID), 0)
			if g, e := w.slotOf(d), emuSlot(uint32(o.EAX)); g != e {
				t.Fatalf("%s: Assign Go %d, original %d", where, g, e)
			}
			w.sameAll(where+" Assign", nil, o)
			pa = int(o.EAX)
		}
		err := w.cl.CleanHouse(h, d)
		w.slotsDue = true
		w.sameAll(where, err, call(t, w.emu, "_Z10CleanHouseP6THouseP11TPlayerData", addr, pa))
		w.unlockAll(where)
		if d != nil {
			w.pool.Release(d)
			w.sameAll(where+" Release", nil, call(t, w.emu, "_Z21ReleasePlayerPoolSlotP11TPlayerData", pa))
		}
	case 6:
		i, _ := w.pickHouse(r)
		w.reg.Houses[i].Clear()
		w.sameAll(where+" ClearHouse", nil, call(t, w.emu, "_Z10ClearHouseP6THouse", int(w.houseAddr(i))))
	case 7, 8:
		if r.IntN(4) == 0 {
			w.cl.PrepareCleanup()
			w.sameAll(where+" Prepare", nil, call(t, w.emu, "_Z19PrepareHouseCleanupv"))
		}
		for n := 1 + r.IntN(6); n > 0; n-- {
			x, y, z := w.houseField(r, r.IntN(4) != 0)
			x, y = x+int32(r.IntN(3))-1, y+int32(r.IntN(3))-1
			where := where + fmt.Sprintf(" CleanHouseField(%d,%d,%d)", x, y, z)
			err := w.cl.CleanHouseField(x, y, z)
			w.slotsDue = n == 1 // o último campo
			w.sameAll(where, err, call(t, w.emu, "_Z15CleanHouseFieldiii", int(x), int(y), int(z)))
			w.unlockAll(where)
		}
		if r.IntN(2) == 0 {
			err := w.cl.FinishCleanup()
			w.slotsDue = true
			w.sameAll(where+" Finish", err, call(t, w.emu, "_Z18FinishHouseCleanupv"))
			w.unlockAll(where)
		}
	default:
		w.unlockAll(where)
		w.furnishHouses(r)
		for i := range w.reg.Houses {
			if r.IntN(3) == 0 {
				w.setLists(r, i)
			}
		}
		w.newGuests(r)
		w.setPlayers(r)
	}
}

// unlockAll solta os slots que um erro de depot deixou travados (no
// jogo, a próxima espera por eles nunca acabaria).
func (w *cleanupWorld) unlockAll(where string) {
	for i := range w.pool.Slots {
		if d := &w.pool.Slots[i]; d.CharacterID != 0 && d.Locked == selfPID {
			w.pool.Release(d)
			w.sameAll(where+" Release", nil, call(w.t, w.emu, "_Z21ReleasePlayerPoolSlotP11TPlayerData", int(slotAddr(i))))
		}
	}
}

func (w *cleanupWorld) slotOf(d *player.Data) int {
	for i := range w.pool.Slots {
		if &w.pool.Slots[i] == d {
			return i
		}
	}
	return -1
}

func TestHouseCleanupAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds := max(cases(t)/200, 6)
	var ops atomic.Int64
	inShards(t, 4, worlds, 131, 132, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCleanupWorld(t, emu, r)
			for i := range w.reg.Houses {
				w.setLists(r, i)
			}
			w.setDepotNr(r)
			// distâncias pequenas: CleanHouse varre 16 andares desse retângulo
			w.reg.MaxHouseX, w.reg.MaxHouseY = int32(3+r.IntN(6)), int32(3+r.IntN(6))
			if err := emu.WriteGlobalU32("MaxHouseX", uint32(w.reg.MaxHouseX)); err != nil {
				t.Fatal(err)
			}
			if err := emu.WriteGlobalU32("MaxHouseY", uint32(w.reg.MaxHouseY)); err != nil {
				t.Fatal(err)
			}
			w.centerHouses(r)
			w.furnishHouses(r)
			w.newGuests(r)
			w.setPlayers(r)
			for n := 0; n < 40; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
				w.slotsDue = false
				ops.Add(1)
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
	t.Logf("%d mundos, %d operações", worlds, ops.Load())
}
