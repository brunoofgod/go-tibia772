package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/players"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// noRights é o CheckRight sem nenhum direito (a lista vai vazia mesmo).
type noRights struct{}

func (noRights) CheckRight(uint32, player.Right) bool { return false }

// TestPlayerModuleAgainstOriginal confere InitPlayer e ExitPlayer: o pool
// esvaziado (e gravado na saída), a lista de jogadores vazia e mandada, e
// o índice montado.
func TestPlayerModuleAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 12
	if testing.Short() {
		worlds = 3
	}
	inShards(t, 2, worlds, 271, 272, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPoolWorld(t, emu, r)
			call(t, emu, "_GLOBAL__I_PlayerList") // as stores dos nós do índice
			if err := emu.Stub("_Z15PlayerlistOrderiPcPiS0_"); err != nil {
				t.Fatal(err)
			}
			w.fill(r, "sparse")
			where := fmt.Sprintf("mundo %d", k)
			// a lista de jogadores com alguém (InitPlayer a esvazia)
			list := &player.List{Mutex: noLock{}, Log: w.plog}
			for n := r.IntN(4); n > 0; n-- {
				list.Players = append(list.Players, &player.Online{ID: r.Uint32N(100)})
			}
			if err := emu.WriteGlobalU32("FirstFreePlayer", uint32(len(list.Players))); err != nil {
				t.Fatal(err)
			}
			// o índice: alguns personagens, às vezes sem conexão ou com falha
			dir := &playerDir{noConnect: r.IntN(6) == 0, fail: r.IntN(6) == 0}
			names := indexNames(r, []int{0, 3, 40}[r.IntN(3)])
			var rows []any
			id := uint32(0)
			for _, s := range names {
				id += 1 + r.Uint32N(3)
				dir.rows = append(dir.rows, player.IndexEntry{Name: s, CharacterID: id})
				rows = append(rows, []any{id, s})
			}
			res := map[string]int{}
			if dir.noConnect {
				res["connect"] = 1
			}
			if dir.fail {
				res["loadPlayers"] = 1
			}
			if err := emu.QMSet(res); err != nil {
				t.Fatal(err)
			}
			if err := emu.QMData(map[string]any{"loadPlayers": rows}); err != nil {
				t.Fatal(err)
			}
			idx := &player.Index{Log: w.plog}
			m := &players.Module{List: list, Pool: w.pool, Index: idx, Dir: dir, Rights: noRights{},
				Order: func(n int32, names []string, levels, profs []int32) {
					w.calls = append(w.calls, fmt.Sprintf(
						`{"fn": "PlayerlistOrder", "n": %d, "names": [], "levels": [], "professions": []}`, n))
				},
				Now: func() int64 { return usrNow }, Log: w.plog}
			before := w.headers()
			m.Init()
			w.same(where+" InitPlayer", call(t, emu, "_Z10InitPlayerv"), before)
			if n, err := emu.ReadGlobalU32("FirstFreePlayer"); err != nil || n != uint32(len(list.Players)) {
				t.Fatalf("%s: FirstFreePlayer Go %d, original %d (%v)", where, len(list.Players), n, err)
			}
			for _, s := range append(names, "Nobody") {
				if g, o := idx.CharacterID(s), call(t, emu, "_Z14GetCharacterIDPc", emuclient.Str(s)); g != o.EAX {
					t.Fatalf("%s: GetCharacterID(%q) Go %d, original %d", where, s, g, o.EAX)
				}
			}
			if err := emu.QMSet(map[string]int{}); err != nil {
				t.Fatal(err)
			}
			// a saída: os personagens de novo no pool, alguns travados e seguros
			w.fill(r, "sparse")
			before = w.headers()
			var s [][]delayWrite
			for i := range w.pool.Slots {
				d := &w.pool.Slots[i]
				if d.CharacterID == 0 {
					continue
				}
				if d.Locked != 0 {
					s = append(s, unlockAfter(r, i)...)
				}
				for n := int32(0); n < d.Sticky; n++ {
					s = append(s, nil)
				}
			}
			w.setScript(s)
			m.Exit()
			w.same(where+" ExitPlayer", call(t, emu, "_Z10ExitPlayerv"), before)
			w.sameAll(where + " fim")
		}
	})
}
