package differential

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/creatures"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// TestInitCrAgainstOriginal confere InitCr e ExitCr: a ordem dos passos (os
// dos outros módulos são stubs), as cadeias por bloco, o próximo ID, a
// lista vazia e as estatísticas zeradas; e a parada numa carga que falha.
func TestInitCrAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	inShards(t, 1, 12, 321, 322, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCrWorld(t, emu, r)
			for _, fn := range []string{"_Z9LoadRacesv", "_Z16LoadMonsterRaidsv", "_Z10InitPlayerv", "_Z10ExitPlayerv",
				"_Z13InitNonplayerv", "_Z13ExitNonplayerv", "_Z19WriteKillStatisticsv"} {
				if err := emu.Stub(fn); err != nil {
					t.Fatal(err)
				}
			}
			where := fmt.Sprintf("caso %d", k)
			// lixo no que InitCr zera
			w.write(crNextID, le32(r.Int32N(1000)))
			w.write(crFirstFree, le32(r.Int32N(5)))
			for i := 0; i < creature.NumRaces; i += 1 + r.IntN(50) {
				w.kills.Creatures[i], w.kills.Players[i] = 1+r.Int32N(9), 1+r.Int32N(9)
				w.write(killedCr+4*uint32(i), le32(w.kills.Creatures[i]))
				w.write(killedPl+4*uint32(i), le32(w.kills.Players[i]))
			}
			fail := []string{"", "", "", "LoadRaces", "LoadMonsterRaids"}[r.IntN(5)]
			if fail != "" {
				if err := emu.QMData(map[string]any{fail + "Seq": []int32{7}}); err != nil {
					t.Fatal(err)
				}
			}
			step := func(name string) func() {
				return func() { w.calls = append(w.calls, canon(map[string]any{"fn": name})) }
			}
			load := func(name string) func() error {
				return func() error {
					step(name)()
					if name == fail {
						return errors.New("7")
					}
					return nil
				}
			}
			m := &creatures.Module{Config: w.cfg, Store: w.st, Log: crLog{w}, Kills: &w.kills,
				LoadRaces: load("LoadRaces"), LoadRaids: load("LoadMonsterRaids"), InitPlayer: step("InitPlayer"),
				ExitPlayer: step("ExitPlayer"), InitNonplayer: step("InitNonplayer"), ExitNonplayer: step("ExitNonplayer"),
				WriteKills: step("WriteKillStatistics")}
			o := call(t, emu, "_Z6InitCrv")
			err := m.Init()
			if errText(err) != o.ThrownText() {
				t.Fatalf("%s: InitCr Go %q, original %q", where, errText(err), o.ThrownText())
			}
			o.Thrown = nil
			w.same(where+" InitCr", o)
			if err != nil {
				continue
			}
			// as cadeias: xmin, ymin, dx, dy e os blocos zerados
			mx := w.u32(crChains)
			cfg := w.cfg
			xmin, ymin := 2*cfg.SectorXMin, 2*cfg.SectorYMin
			dx, dy := 2*cfg.SectorXMax+1-xmin+1, 2*cfg.SectorYMax+1-ymin+1
			g := [4]int32{int32(w.u32(mx)), int32(w.u32(mx + 4)), int32(w.u32(mx + 8)), int32(w.u32(mx + 12))}
			if g != [4]int32{xmin, ymin, dx, dy} || len(m.Registry.Blocks()) != int(dx*dy) {
				t.Fatalf("%s: matrix Go %v (%d blocos), original %v", where, [4]int32{xmin, ymin, dx, dy}, len(m.Registry.Blocks()), g)
			}
			raw, rerr := emu.Read(w.u32(mx+16), 4*int(dx*dy))
			if rerr != nil {
				t.Fatal(rerr)
			}
			for i, v := range m.Registry.Blocks() {
				if gv := uint32(raw[4*i]) | uint32(raw[4*i+1])<<8 | uint32(raw[4*i+2])<<16 | uint32(raw[4*i+3])<<24; gv != v {
					t.Fatalf("%s: bloco %d Go %d, original %d", where, i, v, gv)
				}
			}
			if g := [2]uint32{w.u32(crNextID), w.u32(crFirstFree)}; g != [2]uint32{m.Registry.NextID, uint32(len(m.Registry.List))} {
				t.Fatalf("%s: NextCreatureID/FirstFreeCreature Go %d/%d, original %v", where, m.Registry.NextID, len(m.Registry.List), g)
			}
			for i := 0; i < creature.NumRaces; i++ {
				if gc, gp := int32(w.u32(killedCr+4*uint32(i))), int32(w.u32(killedPl+4*uint32(i))); gc != w.kills.Creatures[i] ||
					gp != w.kills.Players[i] {
					t.Fatalf("%s: estatística %d Go %d/%d, original %d/%d", where, i, w.kills.Creatures[i], w.kills.Players[i], gc, gp)
				}
			}
			o = call(t, emu, "_Z6ExitCrv")
			m.Exit()
			w.same(where+" ExitCr", o)
		}
	})
}
