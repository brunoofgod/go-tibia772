package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os containers, o inventário, a troca e as atualizações de criatura
// (sending.c, fatia 2b), no mundo do mapa, com os containers de verdade e
// as janelas abertas, o corpo e GetPlayer como stubs.

type siWorld struct {
	*smWorld
	boxes    []world.Object
	open     map[int32]world.Object
	body     map[int32]world.Object
	noPlayer bool
	big      world.Object
}

func newSiWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *siWorld {
	t.Helper()
	w := &siWorld{smWorld: newSmWorld(t, emu, r)}
	for _, fn := range []string{"_ZN7TPlayer16GetOpenContainerEi", "_Z13GetBodyObjectmi", "_Z9GetPlayerm"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; n < 12; n++ {
		b := w.box(r, []int32{boxType, boxType, 193}[r.IntN(3)])
		if r.IntN(2) == 0 {
			w.fillBox(r, b, 0)
		}
		for k := r.IntN(3); k > 0; k-- { // líquidos e disfarces dentro
			w.append(b, []int32{190, 191, 192}[r.IntN(3)])
		}
		w.boxes = append(w.boxes, b)
	}
	// uma caixa com mais de 36 objetos
	big := w.box(r, boxType)
	for n := 0; n < 40; n++ {
		w.append(big, []int32{coinType, 104, 108}[r.IntN(3)])
	}
	w.boxes = append(w.boxes, big)
	w.big = big
	// containers dentro de containers (o byte de "há um acima")
	for n := 0; n < 4; n++ {
		in := w.append(w.boxes[r.IntN(12)], []int32{boxType, 193}[r.IntN(2)])
		w.append(in, coinType)
		w.boxes = append(w.boxes, in)
	}
	return w
}

type siEnv struct {
	smEnv
	w *siWorld
}

func (e siEnv) Container(obj world.Object) world.Object { return e.w.st.Container(obj) }
func (e siEnv) FirstContainerObject(con world.Object) world.Object {
	return e.w.st.FirstInContainer(con)
}
func (e siEnv) CountInContainer(con world.Object) int32 { return e.info().CountInContainer(con) }
func (e siEnv) CountAll(obj world.Object) int32         { return e.info().CountAll(obj) }
func (e siEnv) BodyObject(id uint32, pos int32) world.Object {
	if id == e.w.cr[0].ID {
		return e.w.body[pos]
	}
	return world.None
}
func (e siEnv) ConnPlayer(encode.Viewer) *creature.Creature {
	if e.w.noPlayer {
		return nil
	}
	return e.w.cr[0]
}
func (e siEnv) OpenContainer(_ *creature.Creature, window int32) world.Object {
	return e.w.open[window]
}
func (e siEnv) PlayerByID(id uint32) *creature.Creature {
	for _, c := range e.w.cr {
		if c.ID == id && c.Type == creature.TypePlayer {
			return c
		}
	}
	return nil
}
func (e siEnv) PlayerkillingMark(c *creature.Creature, v encode.Viewer) uint8 {
	if e.w.noPlayer {
		return 0
	}
	return e.smEnv.PlayerkillingMark(c, v)
}
func (e siEnv) PartyMark(c *creature.Creature, v encode.Viewer) uint8 {
	if e.w.noPlayer {
		return 0
	}
	return e.smEnv.PartyMark(c, v)
}

func (w *siWorld) siQM() {
	conn := w.sd.addr[0]
	player := uint32(smPlayerObj)
	if w.noPlayer {
		player = 0
	}
	open, body, players := map[string]any{}, map[string]any{}, map[string]any{}
	for k, o := range w.open {
		open[fmt.Sprintf("%d:%d", smPlayerObj, k)] = uint32(o)
	}
	for k, o := range w.body {
		body[fmt.Sprintf("%d:%d", w.cr[0].ID, k)] = uint32(o)
	}
	for _, c := range w.cr {
		if c.Type == creature.TypePlayer {
			players[fmt.Sprint(c.ID)] = w.crAddr[c]
		}
	}
	// os do mapa e o que esta fatia lê
	q := map[string]any{"OpenContainer": open, "BodyObject": body, "GetPlayer": players,
		"ConnPlayer": map[string]any{fmt.Sprint(conn): player}}
	w.smExtra(q)
}

func (w *siWorld) siStep(r *rand.Rand, where string) {
	t := w.t
	b := w.sd.bufs[0]
	v := smViewer{connection.Sender{OutBuffer: b, Queue: w.sd.queue}, w.smWorld}
	env := siEnv{smEnv{w.smWorld}, w}
	enc := w.sd.enc
	conn := w.sd.addr[0]
	w.smPrepare(r)
	w.noPlayer = r.IntN(10) == 0
	w.open, w.body = map[int32]world.Object{}, map[int32]world.Object{}
	for k := 0; k < 4; k++ {
		w.open[r.Int32N(16)] = w.boxes[r.IntN(len(w.boxes))]
	}
	if r.IntN(8) == 0 {
		w.open[r.Int32N(16)] = world.Object(12345678)
	}
	for pos := int32(1); pos <= 10; pos++ {
		if r.IntN(2) == 0 {
			w.body[pos] = w.objs[r.IntN(len(w.objs))]
		}
	}
	pick := func() world.Object {
		switch r.IntN(10) {
		case 0:
			return world.Object(12345678)
		case 1, 2:
			return w.boxes[r.IntN(len(w.boxes))]
		case 3: // um dos últimos da caixa grande (além da 36ª posição)
			var in []world.Object
			for o := w.st.FirstInContainer(w.big); o != world.None; o = w.st.Next(o) {
				in = append(in, o)
			}
			return in[len(in)-1-r.IntN(6)]
		case 4, 5:
			box := w.boxes[r.IntN(len(w.boxes))]
			var in []world.Object
			for o := w.st.FirstInContainer(box); o != world.None; o = w.st.Next(o) {
				in = append(in, o)
			}
			if len(in) > 0 {
				return in[r.IntN(len(in))]
			}
		}
		return w.objs[r.IntN(len(w.objs))]
	}
	crID := func() uint32 {
		if r.IntN(10) == 0 {
			return 0x7777
		}
		return w.cr[r.IntN(len(w.cr))].ID
	}
	w.siQM()
	var o emuclient.Result
	switch k := r.IntN(12); k {
	case 0:
		win := r.Int32N(16)
		where += fmt.Sprintf(" SendContainer(%d)", win)
		o = call(t, w.emu, "_Z13SendContainerP11TConnectioni", conn, win)
		enc.SendContainer(v, win, env)
	case 1, 2, 3:
		win, obj := r.Int32N(16), pick()
		fn := []string{"_Z21SendCreateInContainerP11TConnectioni6Object", "_Z21SendChangeInContainerP11TConnectioni6Object",
			"_Z21SendDeleteInContainerP11TConnectioni6Object"}[k-1]
		where += fmt.Sprintf(" %s(%d, %d)", fn, win, obj)
		o = call(t, w.emu, fn, conn, win, w.objArg(obj))
		[]func(encode.Viewer, int32, world.Object, encode.ItemEnv){enc.SendCreateInContainer, enc.SendChangeInContainer,
			enc.SendDeleteInContainer}[k-1](v, win, obj, env)
	case 4:
		id := w.cr[0].ID
		if r.IntN(4) == 0 {
			id = crID()
		}
		where += " SendBodyInventory"
		o = call(t, w.emu, "_Z17SendBodyInventoryP11TConnectionm", conn, id)
		enc.SendBodyInventory(v, id, env)
	case 5:
		pos, obj := r.Int32N(12), pick()
		where += fmt.Sprintf(" SendSetInventory(%d, %d)", pos, obj)
		o = call(t, w.emu, "_Z16SendSetInventoryP11TConnectioni6Object", conn, pos, w.objArg(obj))
		enc.SendSetInventory(v, pos, obj, env)
	case 6:
		name, own, obj := sdText(r), r.IntN(2) == 0, pick()
		where += fmt.Sprintf(" SendTradeOffer(%d, %v, %d)", len(name), own, obj)
		o = call(t, w.emu, "_Z14SendTradeOfferP11TConnectionPcb6Object", conn, emuclient.Str(name), b01(own), w.objArg(obj))
		enc.SendTradeOffer(v, name, own, obj, env)
	default:
		id := crID()
		fns := []string{"_Z18SendCreatureHealthP11TConnectionm", "_Z17SendCreatureLightP11TConnectionm",
			"_Z18SendCreatureOutfitP11TConnectionm", "_Z17SendCreatureSpeedP11TConnectionm",
			"_Z17SendCreatureSkullP11TConnectionm", "_Z17SendCreaturePartyP11TConnectionm"}
		i := r.IntN(len(fns))
		where += fmt.Sprintf(" %s(%#x)", fns[i], id)
		o = call(t, w.emu, fns[i], conn, id)
		[]func(encode.Viewer, uint32, encode.ItemEnv){enc.SendCreatureHealth, enc.SendCreatureLight, enc.SendCreatureOutfit,
			enc.SendCreatureSpeed, enc.SendCreatureSkull, enc.SendCreatureParty}[i](v, id, env)
	}
	w.sd.sdCompare(where, o)
}

func TestSendingItemsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 8, 300
	if testing.Short() {
		worlds, ops = 2, 100
	}
	inShards(t, 2, worlds, 10501, 151, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSiWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.siStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
