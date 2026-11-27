package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

const rgRights = 0x38d // TPlayer.Rights[12]

// rightsCreature é uma criatura dos dois lados.
type rightsCreature struct {
	player bool
	rights [objectinfo.NumRightBytes]byte
}

type rightsWorld struct {
	log       *plLog
	creatures map[uint32]*rightsCreature
	list      *player.List
}

// FindCreature é o GetCreature(id) do GetPlayer portado.
func (w *rightsWorld) FindCreature(id uint32) (*player.Online, bool) {
	c, ok := w.creatures[id]
	if !ok {
		return nil, false
	}
	if !c.player {
		return nil, true
	}
	return &player.Online{ID: id}, true
}

func newRightsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) (*rightsWorld, objectinfo.Info, []uint32) {
	t.Helper()
	w := &rightsWorld{log: &plLog{}, creatures: map[uint32]*rightsCreature{}}
	w.list = &player.List{Mutex: noLock{}, Log: w.log}
	byID := map[string]any{}
	var ids []uint32
	for n := 2 + r.IntN(8); n > 0; n-- {
		id := 0x40000000 + r.Uint32N(50)
		if r.IntN(4) == 0 { // acima de 2^31: o %ld do original imprime negativo
			id = 0x80000000 + r.Uint32N(50)
		}
		c := &rightsCreature{player: r.IntN(5) != 0}
		switch r.IntN(4) {
		case 0: // todos
			for i := range c.rights {
				c.rights[i] = 0xff
			}
		case 1: // nenhum
		default:
			for i := range c.rights {
				c.rights[i] = byte(r.Uint32())
			}
			if r.IntN(2) == 0 { // os de punição mais vezes ligados
				c.rights[0] |= byte(r.Uint32()) | 0x3e
			}
		}
		mem := make([]byte, 0x400)
		if !c.player {
			binary.LittleEndian.PutUint32(mem[icType:], 1)
		}
		copy(mem[rgRights:], c.rights[:])
		addr, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.creatures[id] = c
		byID[fmt.Sprint(id)] = addr
		ids = append(ids, id)
	}
	if err := emu.QMData(map[string]any{"GetCreatureID": byID}); err != nil {
		t.Fatal(err)
	}
	info := objectinfo.Info{Log: w.log, PlayerRights: func(id uint32) *[objectinfo.NumRightBytes]byte {
		if p := w.list.ByID(id, w); p != nil {
			return &w.creatures[id].rights
		}
		return nil
	}}
	return w, info, ids
}

func (w *rightsWorld) same(t *testing.T, where string, o emuclient.Result) {
	t.Helper()
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errors, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errors, o.Errors())
	}
	w.log.errors = nil
}

func TestRightsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	if err := emu.Stub("_Z11GetCreaturem"); err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(201, 202))
	worlds, ops := 100, 300
	if testing.Short() {
		worlds = 10
	}
	for k := 0; k < worlds; k++ {
		w, info, ids := newRightsWorld(t, emu, r)
		id := func() uint32 {
			if r.IntN(10) == 0 {
				return 0x40000000 + 100 + r.Uint32N(5) // não existe
			}
			return ids[r.IntN(len(ids))]
		}
		for n := 0; n < ops; n++ {
			where := fmt.Sprintf("mundo %d op %d", k, n)
			switch r.IntN(3) {
			case 0:
				c, right := id(), int32(r.IntN(104))-4
				o := call(t, emu, "_Z10CheckRightm5RIGHT", c, int(right))
				if g := info.CheckRight(c, right); g != (o.EAX&0xff != 0) {
					t.Fatalf("%s CheckRight(%d,%d): Go %v, original %d", where, c, right, g, o.EAX&0xff)
				}
				w.same(t, fmt.Sprintf("%s CheckRight(%d,%d)", where, c, right), o)
			case 1:
				c, reason, action := id(), int32(r.IntN(36))-2, int32(r.IntN(9))-1
				o := call(t, emu, "_Z20CheckBanishmentRightmii", c, int(reason), int(action))
				if g := info.CheckBanishmentRight(c, reason, action); g != (o.EAX&0xff != 0) {
					t.Fatalf("%s CheckBanishmentRight(%d,%d,%d): Go %v, original %d", where, c, reason, action, g, o.EAX&0xff)
				}
				w.same(t, fmt.Sprintf("%s CheckBanishmentRight(%d,%d,%d)", where, c, reason, action), o)
			default:
				reason := int32(r.IntN(36)) - 2
				if r.IntN(20) == 0 {
					reason = []int32{-1 << 31, 1<<31 - 1, 1000}[r.IntN(3)]
				}
				o, err := emu.CallString("_Z19GetBanishmentReasoni", int(reason))
				if err != nil {
					t.Fatal(err)
				}
				g := info.BanishmentReason(reason)
				if o.RetStr == nil || *o.RetStr != g {
					t.Fatalf("%s GetBanishmentReason(%d): Go %q, original %v", where, reason, g, o.RetStr)
				}
				w.same(t, fmt.Sprintf("%s GetBanishmentReason(%d)", where, reason), o)
			}
		}
	}
}
