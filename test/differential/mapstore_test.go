package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Tipos mínimos para o armazenamento de objetos: o container do mapa (0),
// a criatura (99) e alguns com atributos de instância.
const mapStoreObjectsSrv = `TypeID = 0
Flags = {Container}
TypeID = 99
Flags = {Container, Unpass}
TypeID = 100
Name = "a box"
Flags = {Container, Take}
TypeID = 101
Name = "a chest"
Flags = {Chest}
TypeID = 102
Name = "a coin"
Flags = {Cumulative, Take}
`

// mapLog junta error() e print() do lado Go, como o emulador os captura.
type mapLog struct {
	errors, prints []string
	to             *[]string                      // se não nil, os erros vão para lá (na ordem dos outros)
	onPrint        func(level int32, text string) // se não nil, os prints vão para lá
}

func (l *mapLog) Error(s string) {
	if l.to != nil {
		*l.to = append(*l.to, s)
		return
	}
	l.errors = append(l.errors, s)
}
func (l *mapLog) Print(level int32, text string) {
	if l.onPrint != nil {
		l.onPrint(level, text)
		return
	}
	l.prints = append(l.prints, text)
}

type mapStoreCase struct {
	cfg           world.Config
	dirNames      []string // nomes em SAVEPATH vistos por readdir
	hiddenFiles   []string // arquivos .swp que existem mas não aparecem no readdir
	missingSave   bool
	sectorsToInit int
	preInit       int // setores criados antes das operações aleatórias
	detached      int
}

func randomMapStoreCase(r *rand.Rand, sc int) mapStoreCase {
	c := mapStoreCase{cfg: world.Config{SectorXMin: 10, SectorXMax: 13, SectorYMin: 20, SectorYMax: 22,
		SectorZMin: 0, SectorZMax: 3, ObjectBlocks: 1}}
	switch sc % 3 {
	case 0: // tabela pequena: dobra várias vezes, sem troca
		c.cfg.HashTableSize = []int32{16, 64, 256, 1024}[r.IntN(4)]
		c.sectorsToInit = 3 + r.IntN(10)
	case 1: // tabela grande: mais setores do que cabem nos blocos, com troca
		c.cfg.HashTableSize = 65536
		c.sectorsToInit = 32 + r.IntN(15)
	default:
		// Troca e a tabela dobrando com setores trocados (ResizeHashTable
		// traz todos de volta): a hash conta também os objetos trocados, e a
		// dobra para 65.536 só vem depois de ~61 mil objetos criados.
		c.cfg.HashTableSize = 4096
		c.cfg.SectorZMax = 7
		c.preInit = 62 + r.IntN(8)
		c.sectorsToInit = c.preInit + r.IntN(10)
	}
	c.detached = r.IntN(400)
	c.dirNames = []string{"00000001.swp", "00000007.swp", "abc.swp", "12345678.swpx", "1234567X.swp", "notes.txt"}[:r.IntN(7)]
	if r.IntN(2) == 0 {
		c.hiddenFiles = []string{fmt.Sprintf("%08d.swp", 1+r.IntN(3))}
	}
	c.missingSave = sc%5 == 4
	return c
}

func TestMapObjectStoreAgainstOriginal(t *testing.T) {
	t.Parallel()
	scenarios, opsPer := 9, 900
	if testing.Short() {
		scenarios, opsPer = 3, 250
	}
	var ops, swaps atomic.Int64
	all := inShards(t, 3, scenarios, 61, 62, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		emu.MaxInstructions = 2_000_000_000
		for sc := lo; sc < hi; sc++ {
			c := randomMapStoreCase(r, sc)
			where := fmt.Sprintf("cenário %d (hash %d, %d setores)", sc, c.cfg.HashTableSize, c.sectorsToInit)
			n := 0
			swaps.Add(int64(runMapStoreScenario(t, r, emu, c, where, opsPer, &n)))
			ops.Add(int64(n))
		}
	})
	t.Logf("%d operações em %d cenários, %d setores trocados", ops.Load(), scenarios, swaps.Load())
	if all && !testing.Short() && swaps.Load() < 20 {
		t.Fatalf("só %d trocas de setor: o gerador não está enchendo os blocos", swaps.Load())
	}
}

func runMapStoreScenario(t *testing.T, r *rand.Rand, emu *emuclient.Client, c mapStoreCase, where string, opsPer int, ops *int) int {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")

	// Sistema de arquivos dos dois lados.
	m := newMemFS()
	files := map[string][]byte{"/d/objects.srv": []byte(mapStoreObjectsSrv)}
	for _, n := range append(append([]string{}, c.dirNames...), c.hiddenFiles...) {
		files["/sv/"+n] = []byte("velho")
	}
	m.reset(t, emu, files, nil)
	dirs := map[string]any{}
	if !c.missingSave {
		dirs["/sv"] = append([]string{}, c.dirNames...)
	}
	if err := emu.OS(map[string]any{"dirs": dirs}); err != nil {
		t.Fatal(err)
	}
	listed := map[string][]string{}
	if !c.missingSave {
		listed["/sv"] = append([]string{}, c.dirNames...)
	}

	// Tipos de objeto.
	if err := emu.WriteGlobalBytes("DATAPATH", []byte("/d\x00")); err != nil {
		t.Fatal(err)
	}
	if o := call(t, emu, "_Z11LoadObjectsv"); o.ThrownText() != "" {
		t.Fatalf("LoadObjects: %s", o.ThrownText())
	}
	log := &mapLog{}
	cat := item.NewCatalog(log)
	if err := objecttypes.LoadObjects(m.scriptEnv(), "/d", cat); err != nil {
		t.Fatal(err)
	}

	// Configuração e InitMap sem ReadMapConfig nem LoadMap.
	cfg := c.cfg
	for name, v := range map[string]int32{"SectorXMin": cfg.SectorXMin, "SectorXMax": cfg.SectorXMax,
		"SectorYMin": cfg.SectorYMin, "SectorYMax": cfg.SectorYMax, "SectorZMin": cfg.SectorZMin,
		"SectorZMax": cfg.SectorZMax, "OBCount": cfg.ObjectBlocks, "HashTableSize": cfg.HashTableSize} {
		if err := emu.WriteGlobalU32(name, uint32(v)); err != nil {
			t.Fatal(err)
		}
	}
	round := uint32(1000)
	if err := emu.WriteGlobalU32("RoundNr", round); err != nil {
		t.Fatal(err)
	}
	if err := emu.WriteGlobalBytes("SAVEPATH", []byte("/sv\x00")); err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"_Z13ReadMapConfigv", "_Z7LoadMapv"} {
		if err := emu.Noop(fn); err != nil {
			t.Fatal(err)
		}
	}
	m.logs = nil
	o := call(t, emu, "_Z7InitMapv")
	bfs := m.binaryFS()
	bfs.Log = log.Error
	dir := &swapfile.Dir{Path: "/sv", FS: bfs,
		FileExists: func(p string) bool { _, ok := m.files[p]; return ok },
		List: func(d string) ([]string, error) {
			names, ok := listed[d]
			if !ok {
				return nil, fmt.Errorf("não existe")
			}
			return names, nil
		},
		Remove: func(p string) { delete(m.files, p) },
		Log:    log.Error}
	st := world.NewStore(cfg, cat, &stringtable.Dynamic{}, dir, func() uint32 { return round }, log, nil)
	ms := &mapSide{t: t, emu: emu, m: m, log: log, st: st}
	ms.same(where+" InitMap", o)
	ms.compareState(where + " InitMap")

	// Operações.
	var created []world.Object
	inited := 0
	var live [][3]int32 // setores criados, dentro da grade
	var sectorList [][3]int32
	for x := cfg.SectorXMin; x <= cfg.SectorXMax; x++ {
		for y := cfg.SectorYMin; y <= cfg.SectorYMax; y++ {
			for z := cfg.SectorZMin; z <= cfg.SectorZMax; z++ {
				sectorList = append(sectorList, [3]int32{x, y, z})
			}
		}
	}
	r.Shuffle(len(sectorList), func(i, j int) { sectorList[i], sectorList[j] = sectorList[j], sectorList[i] })
	randObj := func() world.Object {
		switch k := r.IntN(10); {
		case k == 0:
			return world.Object(r.UintN(200000))
		case k == 1:
			return world.None
		case k < 4 && len(created) > 0:
			return created[r.IntN(len(created))]
		}
		if len(live) == 0 {
			return world.Object(1 + r.UintN(50))
		}
		s := live[r.IntN(len(live))]
		sec := st.Sector(s[0], s[1], s[2])
		return sec.MapCon[r.IntN(32)][r.IntN(32)]
	}
	for inited < c.preInit {
		s := sectorList[inited]
		inited++
		o := call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
		st.InitSector(s[0], s[1], s[2])
		live = append(live, s)
		*ops++
		ms.same(fmt.Sprintf("%s InitSector inicial %v", where, s), o)
	}
	for k := 0; k < opsPer; k++ {
		*ops++
		desc := ""
		var o emuclient.Result
		var mismatch string
		switch op := r.IntN(100); {
		case op < 6 && inited < c.sectorsToInit:
			s := sectorList[inited]
			inited++
			if r.IntN(25) == 0 { // fora da grade ou repetido
				s = [][3]int32{{99, 20, 0}, sectorList[0]}[r.IntN(2)]
			}
			desc = fmt.Sprintf("InitSector(%v)", s)
			o = call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
			st.InitSector(s[0], s[1], s[2])
			inGrid := s[0] >= cfg.SectorXMin && s[0] <= cfg.SectorXMax
			known := false
			for _, l := range live {
				known = known || l == s
			}
			if inGrid && !known && st.Sector(s[0], s[1], s[2]) != nil {
				live = append(live, s)
			}
		case op < 12 && len(created) < c.detached:
			desc = "CreateObject"
			o = call(t, emu, "_Z12CreateObjectv", emuclient.Out("u32"))
			got := st.CreateObject()
			created = append(created, got)
			if uint32(o.OutInt(0)) != uint32(got) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case op < 16:
			round += uint32(r.IntN(50))
			desc = fmt.Sprintf("RoundNr=%d", round)
			if err := emu.WriteGlobalU32("RoundNr", round); err != nil {
				t.Fatal(err)
			}
			continue
		case op < 30:
			obj := randObj()
			desc = fmt.Sprintf("exists(%d)", obj)
			o = call(t, emu, "_ZN6Object6existsEv", emuclient.Bytes(le32(int32(obj))))
			if got := st.Exists(obj); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case op < 44:
			obj := randObj()
			desc = fmt.Sprintf("AccessObject(%d)", obj)
			o = call(t, emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(obj))))
			got := st.Get(obj)
			raw, err := emu.Read(o.EAX, 32)
			if err != nil {
				t.Fatal(err)
			}
			if want := decodeRecord(raw); want != got {
				mismatch = fmt.Sprintf("Go %+v, original %+v", got, want)
			}
		case op < 56:
			obj := randObj()
			a := item.InstanceAttribute(r.IntN(int(item.NumInstanceAttributes)))
			if r.IntN(2) == 0 {
				a = item.InstanceContent
			}
			desc = fmt.Sprintf("getAttribute(%d, %d)", obj, a)
			o = call(t, emu, "_ZN6Object12getAttributeE17INSTANCEATTRIBUTE", emuclient.Bytes(le32(int32(obj))), int32(a))
			if got := st.Attribute(obj, a); got != o.EAX {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
			}
		case op < 64:
			obj := randObj()
			a := item.InstanceAttribute(r.IntN(int(item.NumInstanceAttributes)))
			if r.IntN(2) == 0 {
				a = item.InstanceContent
			}
			// 0 ou um número que não é ObjectID: Content apontando para um
			// objeto existente pode fechar um ciclo, e a troca do setor
			// entraria em recursão infinita (nos dois lados).
			// Nos cenários com troca, nem isso: durante a troca, o Exists do
			// "filho" traz de volta o setor que ocupa a mesma posição da hash,
			// que pede uma posição livre e dispara outra troca do mesmo setor,
			// sem fim (o original estoura a pilha).
			v := uint32(0)
			if r.IntN(2) == 0 && c.sectorsToInit < 32 {
				v = r.Uint32() | 1<<24
			}
			desc = fmt.Sprintf("setAttribute(%d, %d, %d)", obj, a, v)
			o = call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", emuclient.Bytes(le32(int32(obj))), int32(a), v)
			st.SetAttribute(obj, a, v)
		case op < 74:
			obj := randObj()
			desc = fmt.Sprintf("GetObjectCoordinates(%d)", obj)
			o = call(t, emu, "_Z20GetObjectCoordinates6ObjectRiS0_S0_", emuclient.Bytes(le32(int32(obj))),
				emuclient.Out("i32"), emuclient.Out("i32"), emuclient.Out("i32"))
			x, y, z := st.Coordinates(obj)
			if int64(x) != o.OutInt(1) || int64(y) != o.OutInt(2) || int64(z) != o.OutInt(3) {
				mismatch = fmt.Sprintf("Go %d/%d/%d, original %d/%d/%d", x, y, z, o.OutInt(1), o.OutInt(2), o.OutInt(3))
			}
		case op < 80:
			obj := randObj()
			desc = fmt.Sprintf("GetMapContainerFlags(%d)", obj)
			o = call(t, emu, "_Z20GetMapContainerFlags6Object", emuclient.Bytes(le32(int32(obj))))
			if got := st.MapContainerFlags(obj); got != byte(o.EAX) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
			}
		case op < 85:
			obj := randObj()
			desc = fmt.Sprintf("getCreatureID(%d)", obj)
			o = call(t, emu, "_ZN6Object13getCreatureIDEv", emuclient.Bytes(le32(int32(obj))))
			if got := st.CreatureID(obj); got != o.EAX {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
			}
		case op < 90:
			obj := randObj()
			desc = fmt.Sprintf("getNextObject(%d)", obj)
			o = call(t, emu, "_ZN6Object13getNextObjectEv", emuclient.Out("u32"), emuclient.Bytes(le32(int32(obj))))
			if got := st.Next(obj); uint32(o.OutInt(0)) != uint32(got) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case op < 95:
			obj := randObj()
			desc = fmt.Sprintf("getContainer(%d)", obj)
			o = call(t, emu, "_ZN6Object12getContainerEv", emuclient.Out("u32"), emuclient.Bytes(le32(int32(obj))))
			if got := st.Container(obj); uint32(o.OutInt(0)) != uint32(got) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		default:
			obj := randObj()
			desc = fmt.Sprintf("getObjectType(%d)", obj)
			o = call(t, emu, "_ZN6Object13getObjectTypeEv", emuclient.Out("i32"), emuclient.Bytes(le32(int32(obj))))
			if got := st.Type(obj).ID(); int64(got) != o.OutInt(0) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		}
		w := fmt.Sprintf("%s op %d %s", where, k, desc)
		if mismatch != "" {
			t.Fatalf("%s: %s", w, mismatch)
		}
		ms.same(w, o)
		if k%150 == 149 {
			ms.compareState(w)
		}
	}
	ms.compareState(where + " fim")
	ms.compareSlots(where + " fim")
	return ms.swaps
}

func decodeRecord(b []byte) world.Record {
	u := func(i int) uint32 { return binary.LittleEndian.Uint32(b[4*i:]) }
	return world.Record{ID: world.Object(u(0)), Next: world.Object(u(1)), Container: world.Object(u(2)), Type: int32(u(3)),
		Attributes: [4]uint32{u(4), u(5), u(6), u(7)}}
}

type mapSide struct {
	t     *testing.T
	emu   *emuclient.Client
	m     *memFS
	log   *mapLog
	st    *world.Store
	swaps int
}

// same compara logs, prints e os arquivos (inclusive os de troca).
func (ms *mapSide) same(where string, o emuclient.Result) {
	t := ms.t
	t.Helper()
	if strings.Join(ms.log.errors, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, ms.log.errors, o.Errors())
	}
	var out strings.Builder
	for _, x := range o.Output {
		if x[0] == "stdout" {
			out.WriteString(x[1])
		}
	}
	if strings.Join(ms.log.prints, "") != out.String() {
		t.Fatalf("%s: print Go %q, original %q", where, ms.log.prints, out.String())
	}
	for _, p := range ms.log.prints {
		if strings.Contains(p, " aus...") {
			ms.swaps++
		}
	}
	ms.log.errors, ms.log.prints = nil, nil
	ms.m.sameFS(t, ms.emu, where)
}

func (ms *mapSide) blocks() []uint32 {
	t := ms.t
	p, err := ms.emu.ReadGlobalU32("ObjectBlock")
	if err != nil {
		t.Fatal(err)
	}
	n := len(ms.st.State().Slots) / world.ObjectsPerBlock
	raw, err := ms.emu.Read(p, 4*n)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]uint32, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	return out
}

// slotOf converte um TObject* do original na posição global de slots.
func slotOf(blocks []uint32, p uint32) int64 {
	for b, base := range blocks {
		if p >= base && p < base+world.ObjectsPerBlock*32 {
			return int64(b)*world.ObjectsPerBlock + int64(p-base)/32
		}
	}
	return -1
}

func (ms *mapSide) compareState(where string) {
	t := ms.t
	t.Helper()
	g := ms.st.State()
	blocks := ms.blocks()
	u32 := func(name string) uint32 {
		v, err := ms.emu.ReadGlobalU32(name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	size := u32("HashTableSize")
	if int(size) != len(g.HashType) || u32("HashTableMask") != size-1 || int32(u32("HashTableFree")) != g.HashFree {
		t.Fatalf("%s: hash Go %d/%d, original %d/%d", where, len(g.HashType), g.HashFree, size, int32(u32("HashTableFree")))
	}
	if u32("_ZZ12CreateObjectvE8Iterator") != g.Iterator || u32("_ZZ10SwapSectorvE10FileNumber") != g.FileNumber {
		t.Fatalf("%s: Iterator/FileNumber Go %d/%d, original %d/%d", where, g.Iterator, g.FileNumber,
			u32("_ZZ12CreateObjectvE8Iterator"), u32("_ZZ10SwapSectorvE10FileNumber"))
	}
	if ff := u32("FirstFreeObject"); slotOf(blocks, ff) != int64(g.FirstFree) && !(ff == 0 && g.FirstFree == -1) {
		t.Fatalf("%s: FirstFreeObject Go %d, original %d", where, g.FirstFree, slotOf(blocks, ff))
	}
	types, err := ms.emu.Read(u32("HashTableType"), int(size))
	if err != nil {
		t.Fatal(err)
	}
	data, err := ms.emu.Read(u32("HashTableData"), 4*int(size))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < int(size); i++ {
		if types[i] != g.HashType[i] {
			t.Fatalf("%s: HashTableType[%d] Go %d, original %d", where, i, g.HashType[i], types[i])
		}
		d := binary.LittleEndian.Uint32(data[4*i:])
		switch types[i] {
		case 1, 0xff:
			if slotOf(blocks, d) != int64(g.HashData[i]) {
				t.Fatalf("%s: HashTableData[%d] Go posição %d, original %d", where, i, g.HashData[i], slotOf(blocks, d))
			}
		case 2:
			if d != g.HashData[i] {
				t.Fatalf("%s: HashTableData[%d] Go arquivo %d, original %d", where, i, g.HashData[i], d)
			}
		}
	}
	ms.compareSectors(where)
}

const (
	sectorTimeStamp = 4096
	sectorStatus    = 4100
	sectorMapFlags  = 4101
)

func (ms *mapSide) compareSectors(where string) {
	t := ms.t
	t.Helper()
	grid, err := ms.emu.ReadGlobalU32("Sector")
	if err != nil {
		t.Fatal(err)
	}
	h, err := ms.emu.Read(grid, 28)
	if err != nil {
		t.Fatal(err)
	}
	i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(h[off:])) }
	xmin, ymin, zmin, dx, dy, dz := i32(0), i32(4), i32(8), i32(12), i32(16), i32(20)
	entries, err := ms.emu.Read(uint32(i32(24)), int(4*dx*dy*dz))
	if err != nil {
		t.Fatal(err)
	}
	for k := int32(0); k < dz; k++ {
		for j := int32(0); j < dy; j++ {
			for i := int32(0); i < dx; i++ {
				p := binary.LittleEndian.Uint32(entries[4*(k*dx*dy+j*dx+i):])
				sec := ms.st.Sector(xmin+i, ymin+j, zmin+k)
				if (p == 0) != (sec == nil) {
					t.Fatalf("%s: setor %d/%d/%d existe Go %v, original %v", where, xmin+i, ymin+j, zmin+k, sec != nil, p != 0)
				}
				if p == 0 {
					continue
				}
				raw, err := ms.emu.Read(p, 4104)
				if err != nil {
					t.Fatal(err)
				}
				if ts := binary.LittleEndian.Uint32(raw[sectorTimeStamp:]); ts != sec.TimeStamp || raw[sectorStatus] != sec.Status || raw[sectorMapFlags] != sec.MapFlags {
					t.Fatalf("%s: setor %d/%d/%d Go %d/%d/%d, original %d/%d/%d", where, xmin+i, ymin+j, zmin+k,
						sec.TimeStamp, sec.Status, sec.MapFlags, ts, raw[sectorStatus], raw[sectorMapFlags])
				}
				for a := 0; a < 32; a++ {
					for b := 0; b < 32; b++ {
						if v := binary.LittleEndian.Uint32(raw[4*(a*32+b):]); world.Object(v) != sec.MapCon[a][b] {
							t.Fatalf("%s: MapCon[%d][%d] Go %d, original %d", where, a, b, sec.MapCon[a][b], v)
						}
					}
				}
			}
		}
	}
}

// compareSlots confere todas as posições: as ocupadas inteiras e, nas
// livres, o encadeamento (NextObject) e o conteúdo velho que ficou.
func (ms *mapSide) compareSlots(where string) {
	t := ms.t
	t.Helper()
	g := ms.st.State()
	blocks := ms.blocks()
	free := map[int32]int32{}
	for i := g.FirstFree; i != -1; i = g.FreeNext[i] {
		free[i] = g.FreeNext[i]
	}
	for b, base := range blocks {
		raw, err := ms.emu.Read(base, world.ObjectsPerBlock*32)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < world.ObjectsPerBlock; i++ {
			slot := int32(b*world.ObjectsPerBlock + i)
			want := decodeRecord(raw[32*i:])
			got := g.Slots[slot]
			if next, ok := free[slot]; ok {
				var nextPtr uint32
				if next != -1 {
					nextPtr = blocks[int(next)/world.ObjectsPerBlock] + uint32(int(next)%world.ObjectsPerBlock)*32
				}
				if uint32(want.Next) != nextPtr {
					t.Fatalf("%s: livre %d aponta Go %d, original %d", where, slot, next, slotOf(blocks, uint32(want.Next)))
				}
				want.Next, got.Next = 0, 0
			}
			if want != got {
				t.Fatalf("%s: posição %d Go %+v, original %+v", where, slot, got, want)
			}
		}
	}
}
