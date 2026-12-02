package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os ninhos (crnonpl.c, fatia 6): LoadMonsterhomes, StartMonsterhomeTimer,
// ProcessMonsterhomes, NotifyMonsterhomeOfDeath, MonsterhomeInRange,
// InitNonplayer e ExitNonplayer, no mundo dos monstros, com o vetor
// Monsterhome, o construtor de TMonster, SearchSpawnField, SearchFreeField,
// IsOnMap, random e o léxico de verdade, e GetNumberOfPlayers e a busca de
// jogadores como stubs.

const (
	mhVector = 0x0907c340 // vector<TMonsterhome> Monsterhome
	mhCount  = 0x0907c380 // Monsterhomes
	mhSize   = 0x24
	mhData   = "/dat"
)

type mhWorld struct {
	*mnWorld
	homes   monster.Monsterhomes
	data    uint32 // os elementos do vetor (a partir do índice 1)
	players []int32
	found   []uint32
}

func newMhWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mhWorld {
	t.Helper()
	w := &mhWorld{mnWorld: newMnWorld(t, emu, r)}
	w.info.Rand = w.rnd // o rand de SearchSpawnField (o mesmo do emulador)
	for _, fn := range []string{"_Z16IsProtectionZoneiii", "_Z16LoadMonsterhomesv", "_Z21StartMonsterhomeTimeri", "_Z19ProcessMonsterhomesv",
		"_Z24NotifyMonsterhomeOfDeathi", "_Z18MonsterhomeInRangeiiii", "_Z13InitNonplayerv", "_Z13ExitNonplayerv",
		"_ZN6vectorI12TMonsterhomeEclEi"} {
		if err := emu.Restore(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z18GetNumberOfPlayersv", "_ZN14TFindCreaturesC1Eiiiii", "_ZN14TFindCreatures7getNextEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// o vetor (o construtor estático: vector(1, 5000, 1000), sem inicial)
	var err error
	if w.data, err = emu.Alloc(5000*mhSize, nil); err != nil {
		t.Fatal(err)
	}
	h := make([]byte, 0x40)
	for i, v := range []uint32{1, 5000, 1, 5000, 1000} {
		binary.LittleEndian.PutUint32(h[4*i:], v)
	}
	binary.LittleEndian.PutUint32(h[0x3c:], w.data)
	w.write(mhVector, h)
	w.write(mhCount, le32(0))
	if err := emu.WriteGlobalBytes("DATAPATH", []byte(mhData+"\x00")); err != nil {
		t.Fatal(err)
	}
	if err := emu.WriteGlobalBytes("NPCPATH", []byte("/npcs\x00")); err != nil {
		t.Fatal(err)
	}
	if err := emu.OS(map[string]any{"dirs": map[string]any{"/npcs": []string{}}}); err != nil {
		t.Fatal(err)
	}
	w.dirs["/npcs"] = nil
	mnQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := mnQM()
		q["GetNumberOfPlayersSeq"] = append([]int32{}, w.players...)
		q["TFindCreatures"] = append([]uint32{}, w.found...)
		return q
	}
	return w
}

// mhEnv é o mundo dos ninhos.
type mhEnv struct {
	mnEnv
	w *mhWorld
}

func (e mhEnv) Print(level int32, text string) { rcEnv{e.w.rcWorld}.Print(level, text) }
func (e mhEnv) NumberOfPlayers() int32 {
	e.w.rec(map[string]any{"fn": "GetNumberOfPlayers"})
	return popInt(&e.w.players)
}
func (e mhEnv) FindPlayers(rx, ry, x, y int32) []uint32 {
	e.w.rec(map[string]any{"fn": "TFindCreatures", "rx": rx, "ry": ry, "cx": x, "cy": y, "mask": 1})
	return e.w.found
}
func (e mhEnv) SearchSpawnField(x, y, z *int32, distance int32, player bool) bool {
	return e.w.info.SearchSpawnField(x, y, z, distance, player)
}
func (e mhEnv) Script() script.Env                  { return e.w.files.scriptEnv(&e.w.errs) }
func (e mhEnv) NotifyMonsterhomeOfDeath(home int32) { e.w.homes.NotifyDeath(home, e) }
func (e mhEnv) IsOnMap(x, y, z int32) bool          { return e.w.st.IsOnMap(x, y, z) }

// writeHomes escreve os ninhos do Go no vetor do original.
func (w *mhWorld) writeHomes() {
	for i, mh := range w.homes.Homes {
		b := make([]byte, mhSize)
		for j, v := range []int32{mh.Race, mh.X, mh.Y, mh.Z, mh.Radius, mh.MaxMonsters, mh.ActMonsters,
			mh.RegenerationTime, mh.Timer} {
			binary.LittleEndian.PutUint32(b[4*j:], uint32(v))
		}
		w.write(w.data+uint32(i)*mhSize, b)
	}
	w.write(mhCount, le32(int32(len(w.homes.Homes))))
}

// compareHomes confere o número de ninhos e cada um.
func (w *mhWorld) compareHomes(where string) {
	t := w.t
	t.Helper()
	if n := int(int32(w.u32(mhCount))); n != len(w.homes.Homes) {
		t.Fatalf("%s: Monsterhomes Go %d, original %d", where, len(w.homes.Homes), n)
	}
	if len(w.homes.Homes) == 0 {
		return
	}
	b, err := w.emu.Read(w.data, mhSize*len(w.homes.Homes))
	if err != nil {
		t.Fatal(err)
	}
	for i, mh := range w.homes.Homes {
		var g [9]int32
		for j := range g {
			g[j] = int32(binary.LittleEndian.Uint32(b[mhSize*i+4*j:]))
		}
		e := [9]int32{mh.Race, mh.X, mh.Y, mh.Z, mh.Radius, mh.MaxMonsters, mh.ActMonsters, mh.RegenerationTime, mh.Timer}
		if g != e {
			t.Fatalf("%s: ninho %d Go %v, original %v", where, i+1, e, g)
		}
	}
}

// homesFile sorteia um monster.db.
func homesFile(r *rand.Rand) string {
	var b strings.Builder
	b.WriteString("# ninhos do teste\n")
	for k := r.IntN(5); k > 0; k-- {
		race := []int32{1 + r.Int32N(mnRaces), 1 + r.Int32N(mnRaces), 600, 300}[r.IntN(4)]
		x, y, z := 32000+r.IntN(30), 32000+r.IntN(30), []int{7, 7, 7, 8, 10}[r.IntN(5)]
		if r.IntN(8) == 0 {
			x = 100
		}
		fmt.Fprintf(&b, "%d %d %d %d %d %d %d\n", race, x, y, z, []int{0, 1, 3, 12}[r.IntN(4)], r.IntN(4),
			[]int{0, 10, 60, 900}[r.IntN(4)])
	}
	switch r.IntN(10) {
	case 0: // sem o fim
	case 1:
		b.WriteString("3 32010 \"x\"\n0\n")
	default:
		b.WriteString("0\n")
	}
	return b.String()
}

// newMonsters dá os endereços dos monstros que o original pôs no fim da
// lista (os que o Go vai criar, na ordem).
func (w *mhWorld) newMonsters(before int) {
	el := w.emuList()
	if len(el) > before {
		w.pendingQ = append([]uint32{}, el[before:]...)
	}
}

func (w *mhWorld) mhStep(r *rand.Rand, where string, created map[*npc.Nonplayer]bool) {
	t := w.t
	env := mhEnv{mnEnv{ldEnv{w.ldWorld}, w.mnWorld}, w}
	w.randomInventory(r)
	w.setOnMap = nil
	for k := 0; k < 20; k++ {
		w.setOnMap = append(w.setOnMap, []int32{1, 1, 1, 0}[r.IntN(4)])
	}
	w.players = nil
	for k := 0; k < 20; k++ {
		w.players = append(w.players, []int32{0, 150, 200, 201, 500, 800, 801, 2000}[r.IntN(8)])
	}
	// as criaturas do mundo (fora do mapa) em qualquer lugar perto, às vezes em outro andar
	for _, c := range w.registered {
		c.Position = world.Point{X: 31995 + r.Int32N(40), Y: 31995 + r.Int32N(40), Z: []int32{7, 7, 6, 8, 9, 10}[r.IntN(6)]}
		w.write(w.addr[c]+tcPos, append(append(le32(c.Position.X), le32(c.Position.Y)...), le32(c.Position.Z)...))
	}
	w.found = nil
	for _, c := range w.registered {
		if r.IntN(2) == 0 {
			w.found = append(w.found, c.ID)
		}
	}
	if r.IntN(15) == 0 { // um ID que não existe, em qualquer lugar da busca
		k := r.IntN(len(w.found) + 1)
		w.found = append(w.found[:k], append([]uint32{0x6666}, w.found[k:]...)...)
	}
	// o estado dos ninhos
	for i := range w.homes.Homes {
		mh := &w.homes.Homes[i]
		if r.IntN(2) == 0 {
			mh.Timer = []int32{0, 0, 1, 1, 2, 7}[r.IntN(6)]
			mh.ActMonsters = r.Int32N(mh.MaxMonsters + 2)
		}
	}
	w.writeHomes()
	before := len(w.list.List)
	run := func(name string, o emuclient.Result, f func() error) {
		w.newMonsters(before)
		err := f()
		w.pendingQ = nil
		w.ldSame(where+" "+name, o, err)
		for _, np := range w.list.List[min(before, len(w.list.List)):] {
			if w.mons[np.Creature] == nil {
				w.adoptMonster(np.Self.(*monster.Monster))
			}
		}
	}
	var o emuclient.Result
	switch op := r.IntN(12); {
	case op < 2: // LoadMonsterhomes
		src := homesFile(r)
		w.putFile(mhData+"/monster.db", src)
		w.pushAt()
		o = call(t, w.emu, "_Z16LoadMonsterhomesv")
		run("LoadMonsterhomes", o, func() error {
			return monsterscript.LoadMonsterhomes(mhData, &w.homes, w.list, env)
		})
	case op < 5: // ProcessMonsterhomes
		w.pushAt()
		o = call(t, w.emu, "_Z19ProcessMonsterhomesv")
		run("ProcessMonsterhomes", o, func() error { w.homes.Process(w.list, env); return nil })
	case op < 7: // NotifyMonsterhomeOfDeath
		n := r.Int32N(int32(len(w.homes.Homes))+2) - []int32{0, 1}[r.IntN(2)]
		w.pushAt()
		o = call(t, w.emu, "_Z24NotifyMonsterhomeOfDeathi", n)
		run("NotifyMonsterhomeOfDeath", o, func() error { w.homes.NotifyDeath(n, env); return nil })
	case op < 9: // StartMonsterhomeTimer
		n := r.Int32N(int32(len(w.homes.Homes))+2) - []int32{0, 1}[r.IntN(2)]
		w.pushAt()
		o = call(t, w.emu, "_Z21StartMonsterhomeTimeri", n)
		run("StartMonsterhomeTimer", o, func() error { w.homes.StartTimer(n, env); return nil })
	case op < 11: // MonsterhomeInRange
		n := r.Int32N(int32(len(w.homes.Homes))+2) - []int32{0, 1}[r.IntN(2)]
		x, y, z := 32000+r.Int32N(40), 32000+r.Int32N(40), []int32{7, 7, 5, 9, 10}[r.IntN(5)]
		if n >= 1 && int(n) <= len(w.homes.Homes) && r.IntN(2) == 0 { // perto do ninho
			mh := w.homes.Homes[n-1]
			x, y, z = mh.X+r.Int32N(5)-2, mh.Y+r.Int32N(5)-2, mh.Z+r.Int32N(7)-3
		}
		o = call(t, w.emu, "_Z18MonsterhomeInRangeiiii", n, x, y, z)
		g := w.homes.InRange(n, x, y, z, env)
		if (o.EAX&0xff != 0) != g {
			t.Fatalf("%s MonsterhomeInRange(%d, %d, %d, %d): Go %v, original %d", where, n, x, y, z, g, o.EAX)
		}
		w.ldSame(where+" MonsterhomeInRange", o, nil)
	default: // InitNonplayer (a lista recomeça)
		w.putFile(mhData+"/monster.db", homesFile(r))
		w.pushAt()
		o = call(t, w.emu, "_Z13InitNonplayerv")
		before = 0
		run("InitNonplayer", o, func() error {
			return monsterscript.InitNonplayer("/npcs", mhData, &w.homes, w.list, env.ldEnv, env)
		})
	}
	w.compareHomes(where)
	w.compareList(where)
	for _, np := range w.list.List {
		if created[np] {
			continue
		}
		created[np] = true
		w.compareMonster(where+" monstro novo", w.mons[np.Creature])
	}
}

func TestMonsterhomesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 80
	if testing.Short() {
		worlds, ops = 2, 40
	}
	inShards(t, 2, worlds, 7101, 97, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMhWorld(t, emu, r)
			created := map[*npc.Nonplayer]bool{}
			for i := 0; i < ops; i++ {
				w.mhStep(r, fmt.Sprintf("mundo %d op %d", k, i), created)
			}
			// ExitNonplayer: todos os nonplayers saem
			env := mhEnv{mnEnv{ldEnv{w.ldWorld}, w.mnWorld}, w}
			w.pushAt()
			o := call(t, emu, "_Z13ExitNonplayerv")
			w.list.Exit(func(np *npc.Nonplayer) { np.Self.(*monster.Monster).Destroy(w.list, env) })
			w.ldSame(fmt.Sprintf("mundo %d ExitNonplayer", k), o, nil)
			w.compareList(fmt.Sprintf("mundo %d ExitNonplayer", k))
		}
	})
}
