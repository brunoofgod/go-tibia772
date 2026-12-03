package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Usar com outro (receiving.c, fatia 3b): CUseTwoObjects e CUseOnCreature,
// no mundo da fatia 3a, com 4 criaturas no emulador (o id, a posição, o
// tipo e o objeto) e a janela de visão da conexão.

const rvView = 0x4864

type ruWorld struct {
	*roWorld
	crs    []*creature.Creature
	crAddr []uint32
	known  map[uint32]int // GetCreature(id): o índice
	view   [2]int32
}

func newRuWorld(t *testing.T, emu *emuclient.Client) *ruWorld {
	t.Helper()
	w := &ruWorld{roWorld: newRoWorld(t, emu)}
	for _, fn := range []string{"_Z11GetCreaturem", "_ZN9TCreature7ToDoUseEh6ObjectS0_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for k := 0; k < 4; k++ {
		a, err := emu.Alloc(smCrSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.crs = append(w.crs, &creature.Creature{ID: uint32(0x40000500 + k)})
		w.crAddr = append(w.crAddr, a)
	}
	return w
}

type ruEnv struct {
	roEnv
	u *ruWorld
}

func (e ruEnv) CreatureByID(id uint32) *creature.Creature {
	if i, ok := e.u.known[id]; ok {
		return e.u.crs[i]
	}
	return nil
}
func (e ruEnv) ViewOrigin(decode.Conn) (int32, int32) { return e.u.view[0], e.u.view[1] }
func (e ruEnv) ToDoUseObjects(_ *creature.Creature, count uint8, obj, obj2 world.Object) error {
	e.rec("ToDoUseObjects", map[string]any{"cr": e.w.pAddr, "count": count, "obj": uint32(obj), "obj2": uint32(obj2)})
	if code := popInt(e.o.throws["ToDoUseObjects"]); code != 0 {
		return result.Result(code)
	}
	return nil
}

// ruPrepare sorteia as criaturas, a posição do jogador e a janela de visão.
func (w *ruWorld) ruPrepare(r *rand.Rand) {
	w.roPrepare(r)
	w.known = map[uint32]int{}
	byID := map[string]any{}
	for i, c := range w.crs {
		c.Position = world.Point{X: 32000 + r.Int32N(40), Y: 32000 + r.Int32N(40), Z: r.Int32N(16)}
		c.Type = creature.Type(r.IntN(3))
		c.Object = world.Object(1000 + r.IntN(20))
		mem := make([]byte, smCrSize)
		binary.LittleEndian.PutUint32(mem[smCrID:], c.ID)
		for k, v := range []int32{c.Position.X, c.Position.Y, c.Position.Z} {
			binary.LittleEndian.PutUint32(mem[smCrPos+4*k:], uint32(v))
		}
		binary.LittleEndian.PutUint32(mem[smCrType:], uint32(c.Type))
		binary.LittleEndian.PutUint32(mem[smCrObject:], uint32(c.Object))
		if err := w.emu.Write(w.crAddr[i], mem); err != nil {
			w.t.Fatal(err)
		}
		if r.IntN(5) != 0 {
			w.known[c.ID], byID[fmt.Sprint(c.ID)] = i, w.crAddr[i]
		}
	}
	w.player.Position = world.Point{X: 32000 + r.Int32N(40), Y: 32000 + r.Int32N(40), Z: r.Int32N(16)}
	pos := make([]byte, 12)
	for k, v := range []int32{w.player.Position.X, w.player.Position.Y, w.player.Position.Z} {
		binary.LittleEndian.PutUint32(pos[4*k:], uint32(v))
	}
	if err := w.emu.Write(w.pAddr+smCrPos, pos); err != nil {
		w.t.Fatal(err)
	}
	w.view = [2]int32{[]int32{1, 1, 2, 9, 30}[r.IntN(5)], []int32{1, 1, 2, 7, 30}[r.IntN(5)]}
	for _, c := range w.crs { // às vezes ao lado (a distância -1, 0, 1)
		if r.IntN(2) == 0 {
			c.Position.X, c.Position.Y = w.player.Position.X+r.Int32N(3)-1, w.player.Position.Y+r.Int32N(3)-1
			mem := make([]byte, 8)
			binary.LittleEndian.PutUint32(mem, uint32(c.Position.X))
			binary.LittleEndian.PutUint32(mem[4:], uint32(c.Position.Y))
			if err := w.emu.Write(w.crAddr[w.index(c)]+smCrPos, mem); err != nil {
				w.t.Fatal(err)
			}
		}
	}
	view := make([]byte, 8)
	binary.LittleEndian.PutUint32(view, uint32(w.view[0]))
	binary.LittleEndian.PutUint32(view[4:], uint32(w.view[1]))
	if err := w.emu.Write(w.conn+rvView, view); err != nil {
		w.t.Fatal(err)
	}
	s := []int32{0}
	if r.IntN(4) == 0 {
		s = []int32{1 + r.Int32N(61)}
	}
	w.roWorld.throws["ToDoUseObjects"] = &s
	q := map[string]any{"GetCreatureID": byID, "ToDoUseObjectsSeq": append([]int32{}, s...)}
	for k, v := range w.extra {
		q[k] = v
	}
	w.extra = q
	w.rvPrepare(r)
	*w.rvWorld.throws["ToDoClear"] = nil
}

func (w *ruWorld) index(c *creature.Creature) int {
	for i, x := range w.crs {
		if x == c {
			return i
		}
	}
	return -1
}

func (w *ruWorld) ruStep(r *rand.Rand, where string) {
	t := w.t
	w.ruPrepare(r)
	env := ruEnv{roEnv{rvEnv{w.rvWorld}, w.roWorld}, w}
	m := decode.Commands{Env: env, Objects: env, Use: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	two := r.IntN(2) == 0
	pkt := roType(r, roPoint(r, nil))
	pkt = append(pkt, byte(r.IntN(12)))
	if two {
		pkt = roType(r, roPoint(r, pkt))
		pkt = append(pkt, byte(r.IntN(12)))
	} else {
		id := w.crs[r.IntN(len(w.crs))].ID
		if r.IntN(8) == 0 {
			id = 0x7777
		}
		pkt = binary.LittleEndian.AppendUint32(pkt, id)
	}
	if r.IntN(10) == 0 {
		pkt = pkt[:r.IntN(len(pkt))]
	}
	if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
		t.Fatal(err)
	}
	rbAddr := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
	rb := stream.NewReadBuffer(pkt)
	var o emuclient.Result
	var goErr error
	if two {
		where += " CUseTwoObjects"
		o = call(t, w.emu, "_Z14CUseTwoObjectsP11TConnectionR11TReadBuffer", conn, rbAddr)
		goErr = m.CUseTwoObjects(c, rb)
	} else {
		where += " CUseOnCreature"
		o = call(t, w.emu, "_Z14CUseOnCreatureP11TConnectionR11TReadBuffer", conn, rbAddr)
		goErr = m.CUseOnCreature(c, rb)
	}
	w.rvCompare(where, o, -1, false, goErr)
}

func TestReceivingUseAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 11201, 191, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRuWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.ruStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
