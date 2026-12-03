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
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os objetos (receiving.c, fatia 3a): mover, trocar, olhar a troca, aceitar
// e recusar, usar, virar e os containers, no mundo da fatia 1, com as ações
// da fila, a troca e as janelas como stubs que registram.

type roWorld struct {
	*rvWorld
	flags  map[int32][]item.Flag
	open   map[int32]world.Object
	up     map[world.Object]world.Object
	trade  world.Object
	throws map[string]*[]int32
}

func newRoWorld(t *testing.T, emu *emuclient.Client) *roWorld {
	t.Helper()
	w := &roWorld{rvWorld: newRvWorld(t, emu)}
	for _, fn := range []string{"_ZN10ObjectType7getFlagE4FLAG", "_ZN9TCreature8ToDoMoveEiii10ObjectTypehiiih",
		"_ZN9TCreature9ToDoTradeEiii10ObjectTypehm", "_ZN9TCreature8ToDoWaitEi",
		"_ZN9TCreature7ToDoUseEhiii10ObjectTypehhiiiS0_h", "_ZN9TCreature8ToDoTurnEiii10ObjectTypeh",
		"_ZN7TPlayer12InspectTradeEbi", "_ZN7TPlayer11AcceptTradeEv", "_ZN7TPlayer11RejectTradeEv",
		"_ZN7TPlayer16GetOpenContainerEi", "_ZN7TPlayer16SetOpenContainerEi6Object", "_ZN6Object12getContainerEv",
		"_ZN6Object13getObjectTypeEv", "_Z13SendContainerP11TConnectioni", "_Z18SendCloseContainerP11TConnectioni"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if none, err := emu.ReadGlobalU32("NONE"); err != nil || none != 0 {
		t.Fatalf("NONE do original: %d, %v (o Go usa 0)", none, err)
	}
	return w
}

type roEnv struct {
	rvEnv
	o *roWorld
}

func (e roEnv) throwO(name string) error {
	if code := popInt(e.o.throws[name]); code != 0 {
		return result.Result(code)
	}
	return nil
}
func (e roEnv) HasFlag(t item.ObjectType, f item.Flag) bool {
	for _, x := range e.o.flags[t.ID()] {
		if x == f {
			return true
		}
	}
	return false
}
func (e roEnv) ToDoMove(_ *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, dx, dy, dz int32, count uint8) error {
	e.rec("ToDoMove", map[string]any{"cr": e.w.pAddr, "x": x, "y": y, "z": z, "type": t.ID(), "rnum": rnum,
		"dx": dx, "dy": dy, "dz": dz, "count": count})
	return e.throwO("ToDoMove")
}
func (e roEnv) ToDoTrade(_ *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, partner uint32) error {
	e.rec("ToDoTrade", map[string]any{"cr": e.w.pAddr, "x": x, "y": y, "z": z, "type": t.ID(), "rnum": rnum,
		"partner": partner})
	return e.throwO("ToDoTrade")
}
func (e roEnv) ToDoWait(_ *creature.Creature, ms int32) {
	e.rec("ToDoWait", map[string]any{"cr": e.w.pAddr, "ms": ms})
}
func (e roEnv) ToDoUse(_ *creature.Creature, count uint8, x, y, z int32, t item.ObjectType, rnum, extra uint8,
	x2, y2, z2 int32, t2 item.ObjectType, rnum2 uint8) error {
	e.rec("ToDoUse", map[string]any{"cr": e.w.pAddr, "count": count, "x": x, "y": y, "z": z, "type": t.ID(),
		"rnum": rnum, "extra": extra, "x2": x2, "y2": y2, "z2": z2, "type2": t2.ID(), "rnum2": rnum2})
	return e.throwO("ToDoUse")
}
func (e roEnv) ToDoTurn(_ *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8) error {
	e.rec("ToDoTurn", map[string]any{"cr": e.w.pAddr, "x": x, "y": y, "z": z, "type": t.ID(), "rnum": rnum})
	return e.throwO("ToDoTurn")
}
func (e roEnv) InspectTrade(_ *creature.Creature, own bool, pos int32) world.Object {
	e.rec("InspectTrade", map[string]any{"cr": e.w.pAddr, "own": b01(own), "pos": pos})
	return e.o.trade
}
func (e roEnv) AcceptTrade(*creature.Creature) { e.rec("AcceptTrade", map[string]any{"cr": e.w.pAddr}) }
func (e roEnv) RejectTrade(*creature.Creature) { e.rec("RejectTrade", map[string]any{"cr": e.w.pAddr}) }
func (e roEnv) OpenContainer(_ *creature.Creature, window int32) world.Object {
	return e.o.open[window]
}
func (e roEnv) SetOpenContainer(_ *creature.Creature, window int32, obj world.Object) {
	e.rec("SetOpenContainer", map[string]any{"cr": e.w.pAddr, "window": window, "obj": uint32(obj)})
}
func (e roEnv) Container(obj world.Object) world.Object { return e.o.up[obj] }
func (e roEnv) TypeID(obj world.Object) int32           { return int32(obj) } // o tipo falso do stub é o objeto
func (e roEnv) SendContainer(_ decode.Conn, window int32) {
	e.rec("SendContainer", map[string]any{"conn": e.w.conn, "window": window})
}
func (e roEnv) SendCloseContainer(_ decode.Conn, window int32) {
	e.rec("SendCloseContainer", map[string]any{"conn": e.w.conn, "window": window})
}

// roPrepare sorteia os flags dos tipos, as janelas, os containers de fora,
// o objeto da troca e os RESULT das ações.
func (w *roWorld) roPrepare(r *rand.Rand) {
	w.flags = map[int32][]item.Flag{}
	objects := map[string]any{}
	for _, tp := range []int32{1, 2, 3, 50, 99} {
		var fl []item.Flag
		for _, f := range []item.Flag{item.FlagCumulative, item.FlagMultiUse, item.FlagContainer} {
			if r.IntN(3) == 0 {
				fl = append(fl, f)
			}
		}
		w.flags[tp] = fl
		ints := []int32{}
		for _, f := range fl {
			ints = append(ints, int32(f))
		}
		objects[fmt.Sprint(tp)] = []any{0, ints, map[string]any{}}
	}
	w.open, w.up = map[int32]world.Object{}, map[world.Object]world.Object{}
	open, up := map[string]any{}, map[string]any{}
	for win := int32(0); win < 16; win++ {
		if r.IntN(2) == 0 {
			o := world.Object(3000 + r.IntN(20))
			w.open[win] = o
			open[fmt.Sprintf("%d:%d", w.pAddr, win)] = uint32(o)
		}
	}
	for o := world.Object(3000); o < 3020; o++ {
		u := []world.Object{0, 1, 5, 10, 11, 3005, 4000}[r.IntN(7)]
		w.up[o], up[fmt.Sprint(uint32(o))] = u, uint32(u)
	}
	w.trade = world.Object(1000 + r.IntN(20))
	w.throws = map[string]*[]int32{}
	w.extra = map[string]any{"Objects": objects, "OpenContainer": open, "Container": up,
		"Trade": map[string]any{fmt.Sprint(w.pAddr): uint32(w.trade)}, "ToDoClearSeq": []int32{}}
	for _, n := range []string{"ToDoMove", "ToDoTrade", "ToDoUse", "ToDoTurn"} {
		s := []int32{0}
		if r.IntN(4) == 0 {
			s = []int32{1 + r.Int32N(61)}
		}
		w.throws[n] = &s
		w.extra[n+"Seq"] = append([]int32{}, s...)
	}
	w.rvPrepare(r)
	*w.rvWorld.throws["ToDoClear"] = nil
}

// roPoint sorteia as coordenadas e o tipo de um objeto (às vezes as
// especiais).
func roPoint(r *rand.Rand, b []byte) []byte {
	x, y := uint16(32000+r.IntN(60)), uint16(32000+r.IntN(60))
	if r.IntN(3) == 0 {
		x, y = 0xffff, []uint16{0, 1, 5, 10, 11, 64, 70, 80}[r.IntN(8)]
	}
	b = binary.LittleEndian.AppendUint16(b, x)
	b = binary.LittleEndian.AppendUint16(b, y)
	return append(b, byte([]int{0, 3, 7, 15, 16}[r.IntN(5)]))
}

func roType(r *rand.Rand, b []byte) []byte {
	return binary.LittleEndian.AppendUint16(b, uint16([]int{0, 1, 2, 3, 50, 99, 4999, 65535}[r.IntN(8)]))
}

func (w *roWorld) roStep(r *rand.Rand, where string) {
	t := w.t
	w.roPrepare(r)
	env := roEnv{rvEnv{w.rvWorld}, w}
	m := decode.Commands{Env: env, Objects: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	k := r.IntN(10)
	var pkt []byte
	switch k {
	case 0: // move
		pkt = roType(r, roPoint(r, nil))
		pkt = append(pkt, byte(r.IntN(12)))
		pkt = roPoint(r, pkt)
		pkt = append(pkt, byte([]int{0, 1, 50, 100}[r.IntN(4)]))
	case 1: // trade
		pkt = roType(r, roPoint(r, nil))
		pkt = append(pkt, byte(r.IntN(12)))
		pkt = binary.LittleEndian.AppendUint32(pkt, r.Uint32())
	case 2: // inspect
		pkt = []byte{byte(r.IntN(3)), byte(r.IntN(40))}
	case 5: // use
		pkt = roType(r, roPoint(r, nil))
		pkt = append(pkt, byte(r.IntN(12)), byte([]int{0, 3, 15, 16, 200}[r.IntN(5)]))
	case 6: // turn
		pkt = roType(r, roPoint(r, nil))
		pkt = append(pkt, byte(r.IntN(12)))
	case 7, 8, 9: // as janelas
		pkt = []byte{byte([]int{0, 3, 15, 16, 255}[r.IntN(5)])}
	}
	if r.IntN(10) == 0 && len(pkt) > 0 {
		pkt = pkt[:r.IntN(len(pkt))]
	}
	if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
		t.Fatal(err)
	}
	rbAddr := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
	rb := stream.NewReadBuffer(pkt)
	cmds := []struct {
		name, fn string
		buf      bool
		run      func() error
	}{
		{"CMoveObject", "_Z11CMoveObjectP11TConnectionR11TReadBuffer", true, func() error { return m.CMoveObject(c, rb) }},
		{"CTradeObject", "_Z12CTradeObjectP11TConnectionR11TReadBuffer", true, func() error { return m.CTradeObject(c, rb) }},
		{"CInspectTrade", "_Z13CInspectTradeP11TConnectionR11TReadBuffer", true, func() error { return m.CInspectTrade(c, rb) }},
		{"CAcceptTrade", "_Z12CAcceptTradeP11TConnection", false, func() error { m.CAcceptTrade(c); return nil }},
		{"CRejectTrade", "_Z12CRejectTradeP11TConnection", false, func() error { m.CRejectTrade(c); return nil }},
		{"CUseObject", "_Z10CUseObjectP11TConnectionR11TReadBuffer", true, func() error { return m.CUseObject(c, rb) }},
		{"CTurnObject", "_Z11CTurnObjectP11TConnectionR11TReadBuffer", true, func() error { return m.CTurnObject(c, rb) }},
		{"CCloseContainer", "_Z15CCloseContainerP11TConnectionR11TReadBuffer", true, func() error { return m.CCloseContainer(c, rb) }},
		{"CUpContainer", "_Z12CUpContainerP11TConnectionR11TReadBuffer", true, func() error { return m.CUpContainer(c, rb) }},
		{"CRefreshContainer", "_Z17CRefreshContainerP11TConnectionR11TReadBuffer", true, func() error { return m.CRefreshContainer(c, rb) }},
	}
	cmd := cmds[k]
	where += " " + cmd.name
	var o emuclient.Result
	if cmd.buf {
		o = call(t, w.emu, cmd.fn, conn, rbAddr)
	} else {
		o = call(t, w.emu, cmd.fn, conn)
	}
	w.rvCompare(where, o, -1, false, cmd.run())
}

func TestReceivingObjectsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 11101, 181, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRoWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.roStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
