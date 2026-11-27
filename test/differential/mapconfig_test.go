package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/mapconfig"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Layout dos vector<TDepotInfo> e vector<TMark> (min, max, start, space,
// block, initialized, valor inicial, dados).
const (
	depotVecSize, depotData, depotSize = 0x34, 0x30, 24
	markVecSize, markData, markSize    = 0x3c, 0x38, 32
)

func randomMapDat(r *rand.Rand) string {
	kc := func(s string) string { // a caixa da chave não importa
		switch r.IntN(3) {
		case 0:
			return strings.ToLower(s)
		case 1:
			return strings.ToUpper(s)
		}
		return s
	}
	num := func(lo, hi int) int { return lo + r.IntN(hi-lo+1) }
	bad := r.IntN(4) == 0 // um valor inválido de vez em quando
	lines := []string{
		fmt.Sprintf("%s = %d", kc("SectorXMin"), num(990, 1010)),
		fmt.Sprintf("%s = %d", kc("SectorXMax"), num(1005, 1045)),
		fmt.Sprintf("%s = %d", kc("SectorYMin"), num(980, 1010)),
		fmt.Sprintf("%s = %d", kc("SectorYMax"), num(1005, 1040)),
		fmt.Sprintf("%s = %d", kc("SectorZMin"), num(0, 3)),
		fmt.Sprintf("%s = %d", kc("SectorZMax"), num(7, 15)),
		fmt.Sprintf("%s = %d", kc("RefreshedCylinders"), num(0, 20)),
		fmt.Sprintf("%s = %d", kc("Objects"), 1<<num(10, 22)),
		fmt.Sprintf("%s = %d", kc("CacheSize"), 32768*num(1, 30)),
		fmt.Sprintf("%s = [%d,%d,%d]", kc("NewbieStart"), num(31000, 33000), num(31000, 33000), num(0, 15)),
		fmt.Sprintf("%s = [%d,%d,%d]", kc("VeteranStart"), num(31000, 33000), num(31000, 33000), num(0, 15)),
	}
	for i := r.IntN(6); i > 0; i-- {
		lines = append(lines, fmt.Sprintf("%s = (%q,[%d,%d,%d])", kc("Mark"), randFrom(r, alphaMixed+"' ", 18)+"x",
			num(31000, 33000), num(31000, 33000), num(0, 15)))
	}
	for i := r.IntN(5); i > 0; i-- {
		lines = append(lines, fmt.Sprintf("%s = (%d,\"%s\",%d)", kc("Depot"), num(-2, 7), randFrom(r, alphaMixed+" ", 15)+"x", num(-3, 3000)))
	}
	if r.IntN(3) == 0 {
		lines = append(lines, `@"mem.dat"`) // include, como o map.dat real
	}
	if bad {
		lines = append(lines, []string{
			"SectorXMin = 0", "SectorXMax = 2047", "SectorYMin = -1", "SectorYMax = 3000", "SectorZMin = -1",
			"SectorZMax = 16", "SectorXMin = 1020\nSectorXMax = 1010", "SectorYMin = 1020\nSectorYMax = 1010",
			"SectorZMin = 9\nSectorZMax = 8", "CacheSize = 1000", "CacheSize = 0", "CacheSize = -32768",
			"Objects = 0", "Objects = 1000", "NewbieStart = [0,1,2]", "VeteranStart = [0,5,7]",
			`Depot = (1,2,3)`, `Depot = (1,"` + strings.Repeat("y", 20) + `",3)`, "Unknown = 5", "= 3",
			// Limites exatos (válidos): 2046 e nome de cidade com 19 caracteres.
			"SectorXMax = 2046", "SectorYMax = 2046", `Depot = (2,"` + strings.Repeat("z", 19) + `",9)`,
		}[r.IntN(23)])
	}
	r.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
	return strings.Join(lines, "\n") + "\n"
}

// originalMapConfig lê os globais que ReadMapConfig preenche.
func originalMapConfig(t *testing.T, emu *emuclient.Client) (world.Config, int32) {
	t.Helper()
	u := func(name string) int32 {
		v, err := emu.ReadGlobalU32(name)
		if err != nil {
			t.Fatal(err)
		}
		return int32(v)
	}
	c := world.Config{SectorXMin: u("SectorXMin"), SectorXMax: u("SectorXMax"), SectorYMin: u("SectorYMin"),
		SectorYMax: u("SectorYMax"), SectorZMin: u("SectorZMin"), SectorZMax: u("SectorZMax"),
		RefreshedCylinders: u("RefreshedCylinders"), HashTableSize: u("HashTableSize"), ObjectBlocks: u("OBCount"),
		NewbieStart:  world.Point{X: u("NewbieStartPositionX"), Y: u("NewbieStartPositionY"), Z: u("NewbieStartPositionZ")},
		VeteranStart: world.Point{X: u("VeteranStartPositionX"), Y: u("VeteranStartPositionY"), Z: u("VeteranStartPositionZ")}}
	read := func(addr uint32, n int) []byte {
		b, err := emu.Read(addr, n)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	i32 := func(b []byte, o int) int32 { return int32(binary.LittleEndian.Uint32(b[o:])) }
	marks := u("Marks")
	mv, err := emu.ReadGlobalBytes("Mark", markVecSize)
	if err != nil {
		t.Fatal(err)
	}
	if marks > 0 {
		raw := read(binary.LittleEndian.Uint32(mv[markData:])+uint32(-i32(mv, 8))*markSize, int(marks)*markSize)
		for i := 0; i < int(marks); i++ {
			e := raw[i*markSize:]
			c.Marks = append(c.Marks, world.Mark{Name: cstr(e[:20]), Point: world.Point{X: i32(e, 20), Y: i32(e, 24), Z: i32(e, 28)}})
		}
	}
	dv, err := emu.ReadGlobalBytes("DepotInfo", depotVecSize)
	if err != nil {
		t.Fatal(err)
	}
	c.Depots = world.Depots{Min: i32(dv, 0), Max: i32(dv, 4)}
	raw := read(binary.LittleEndian.Uint32(dv[depotData:])+uint32(c.Depots.Min-i32(dv, 8))*depotSize, int(c.Depots.Max-c.Depots.Min+1)*depotSize)
	for i := 0; i <= int(c.Depots.Max-c.Depots.Min); i++ {
		e := raw[i*depotSize:]
		c.Depots.List = append(c.Depots.List, world.Depot{Town: cstr(e[:20]), Size: i32(e, 20)})
	}
	return c, marks
}

func sameMapConfig(t *testing.T, where string, got, want world.Config) {
	t.Helper()
	g, w := fmt.Sprintf("%+v", got), fmt.Sprintf("%+v", want)
	if g != w {
		t.Fatalf("%s:\nGo       %s\noriginal %s", where, g, w)
	}
}

func TestReadMapConfigAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(81, 82))
	n := 400
	if testing.Short() {
		n = 40
	}
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	if err := emu.WriteGlobalBytes("DATAPATH", []byte("/d\x00")); err != nil {
		t.Fatal(err)
	}
	cfg := mapconfig.Defaults()
	errs := 0
	for i := 0; i < n; i++ {
		files := map[string]string{"/d/map.dat": randomMapDat(r), "/d/mem.dat": fmt.Sprintf("CacheSize = %d\n", 32768*(1+r.IntN(8)))}
		if r.IntN(20) == 0 {
			delete(files, "/d/map.dat")
		}
		if err := emu.OS(map[string]any{"clear": true, "files": memFiles(files).hex()}); err != nil {
			t.Fatal(err)
		}
		var logs []string
		o := call(t, emu, "_Z13ReadMapConfigv")
		gerr := mapconfig.Read(memFiles(files).scriptEnv(&logs), "/d", &cfg)
		where := fmt.Sprintf("caso %d", i)
		if errText(gerr) != o.ThrownText() {
			t.Fatalf("%s: erro Go %q, original %q\n%s", where, errText(gerr), o.ThrownText(), files["/d/map.dat"])
		}
		if strings.Join(logs, "") != strings.Join(o.Errors(), "") {
			t.Fatalf("%s: logs Go %q, original %q", where, logs, o.Errors())
		}
		if gerr != nil {
			errs++
		}
		want, _ := originalMapConfig(t, emu)
		sameMapConfig(t, where, cfg, want)
	}
	t.Logf("%d leituras de map.dat (%d com erro)", n, errs)
	if !testing.Short() && (errs < n/10 || errs > n/2) {
		t.Fatalf("distribuição ruim: %d erros em %d", errs, n)
	}
}

func TestMapQueriesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	emu.MaxInstructions = 2_000_000_000
	defer func() { emu.MaxInstructions = 0 }()
	r := rand.New(rand.NewPCG(83, 84))
	scenarios, opsPer := 4, 2000
	if testing.Short() {
		scenarios, opsPer = 1, 500
	}
	ops := 0
	for sc := 0; sc < scenarios; sc++ {
		mapDat := `SectorXMin = 1000
SectorXMax = 1003
SectorYMin = 1000
SectorYMax = 1001
SectorZMin = 7
SectorZMax = 7
Objects = 32768
CacheSize = 32768
NewbieStart = [32097,32219,7]
VeteranStart = [32369,32241,7]
Mark = ("Thais",[32369,32215,7])
Mark = ("Ab'Dendriel",[32661,31687,7])
Depot = (0,"Thais",1000)
Depot = (1,"Carlin",0)
Depot = (3,"Kazordoon",-5)
Depot = (6,"Venore",500)
`
		w := newMapWorldFromMapDat(t, emu, mapDat, mapObjectsSrv)
		// 6 dos 8 setores: os outros dois ficam sem setor.
		for _, s := range [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1002, 1000, 7}, {1000, 1001, 7}, {1001, 1001, 7}, {1003, 1001, 7}} {
			o := call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
			w.st.InitSector(s[0], s[1], s[2])
			w.same(fmt.Sprintf("InitSector %v", s), o)
		}
		ops += runMapQueries(t, r, w, sc, opsPer)
		w.compareState(fmt.Sprintf("cenário %d fim", sc))
		w.compareSlots(fmt.Sprintf("cenário %d fim", sc))
	}
	t.Logf("%d consultas", ops)
}

// newMapWorldFromMapDat é como newMapWorld, mas com o ReadMapConfig real
// lendo mapDat nos dois lados.
func newMapWorldFromMapDat(t *testing.T, emu *emuclient.Client, mapDat, srv string) *mapWorld {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	m := newMemFS()
	m.reset(t, emu, map[string][]byte{"/d/objects.srv": []byte(srv), "/d/map.dat": []byte(mapDat)}, nil)
	if err := emu.OS(map[string]any{"dirs": map[string]any{"/sv": []string{}}}); err != nil {
		t.Fatal(err)
	}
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
	cfg := mapconfig.Defaults()
	if err := mapconfig.Read(m.scriptEnv(), "/d", &cfg); err != nil {
		t.Fatal(err)
	}
	w := &mapWorld{cat: cat, strs: &stringtable.Dynamic{}, round: 1000, cfg: cfg}
	if err := emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		t.Fatal(err)
	}
	if err := emu.WriteGlobalBytes("SAVEPATH", []byte("/sv\x00")); err != nil {
		t.Fatal(err)
	}
	if err := emu.Noop("_Z7LoadMapv"); err != nil {
		t.Fatal(err)
	}
	m.logs = nil
	o := call(t, emu, "_Z7InitMapv")
	bfs := m.binaryFS()
	bfs.Log = log.Error
	dir := &swapfile.Dir{Path: "/sv", FS: bfs,
		FileExists: func(p string) bool { _, ok := m.files[p]; return ok },
		List:       func(string) ([]string, error) { return nil, nil },
		Remove:     func(p string) { delete(m.files, p) },
		Log:        log.Error}
	st := world.NewStore(cfg, cat, w.strs, dir, func() uint32 { return w.round }, log, nil)
	w.mapSide = &mapSide{t: t, emu: emu, m: m, log: log, st: st}
	w.same("InitMap", o)
	got, _ := originalMapConfig(t, emu)
	sameMapConfig(t, "InitMap", cfg, got)
	return w
}

func runMapQueries(t *testing.T, r *rand.Rand, w *mapWorld, sc, n int) int {
	t.Helper()
	emu := w.emu
	field := func() (int32, int32, int32) {
		switch r.IntN(8) {
		case 0: // fora da grade ou de setor que não existe
			return int32(31900 + r.IntN(300)), int32(31950 + r.IntN(150)), int32(5 + r.IntN(4))
		}
		return int32(32000 + r.IntN(128)), int32(32000 + r.IntN(64)), 7
	}
	towns := []string{"Thais", "THAIS", "carlin", "Kazordoon", "Venore", "", "Edron", "x"}
	marks := []string{"Thais", "thais", "Ab'Dendriel", "AB'DENDRIEL", "Carlin", ""}
	for k := 0; k < n; k++ {
		var o emuclient.Result
		desc, mismatch := "", ""
		x, y, z := field()
		switch op := r.IntN(14); op {
		case 0, 1: // objetos com flags no campo (para CoordinateFlag)
			con := w.st.MapContainer(x, y, z)
			w.log.errors = nil
			tp := []int32{110, 111, 112, 113, 102, 107}[r.IntN(6)]
			desc = fmt.Sprintf("SetObject([%d,%d,%d], %d)", x, y, z, tp)
			o = call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), emuclient.Bytes(le32(int32(con))), emuclient.Bytes(le32(tp)), 0)
			w.st.Put(con, w.cat.Type(tp), 0)
		case 2: // flags do campo, gravadas nos dois lados (LoadSector faria isso)
			con := w.st.MapContainer(x, y, z)
			if con == world.None {
				continue
			}
			flags := byte(r.IntN(8))
			acc := call(t, emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(con))))
			if err := emu.Write(acc.EAX+0x1d, []byte{flags}); err != nil {
				t.Fatal(err)
			}
			w.st.SetFieldFlags(con, flags)
			w.log.errors, w.log.prints = nil, nil
			continue
		case 3:
			desc = fmt.Sprintf("IsOnMap(%d,%d,%d)", x, y, z)
			o = call(t, emu, "_Z7IsOnMapiii", x, y, z)
			if got := w.st.IsOnMap(x, y, z); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case 4:
			f := []item.Flag{item.FlagBank, item.FlagBottom, item.FlagTop, item.FlagClip, item.FlagUnmove, item.FlagCumulative, item.FlagLiquidPool}[r.IntN(7)]
			desc = fmt.Sprintf("CoordinateFlag(%d,%d,%d, %d)", x, y, z, f)
			o = call(t, emu, "_Z14CoordinateFlagiii4FLAG", x, y, z, int32(f))
			if got := w.st.CoordinateFlag(x, y, z, f); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case 5:
			// Regiões premium: toda a faixa de setores da regra, inclusive negativos.
			px, py := int32(r.IntN(36000))-500, int32(r.IntN(36000))-500
			if r.IntN(2) == 0 {
				px, py = int32(1018+r.IntN(20))*32+int32(r.IntN(32)), int32(995+r.IntN(24))*32+int32(r.IntN(32))
			}
			desc = fmt.Sprintf("IsPremiumArea(%d,%d)", px, py)
			o = call(t, emu, "_Z13IsPremiumAreaiii", px, py, z)
			if got := world.IsPremiumArea(px, py, z); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case 6:
			desc = fmt.Sprintf("IsProtectionZone(%d,%d,%d)", x, y, z)
			o = call(t, emu, "_Z16IsProtectionZoneiii", x, y, z)
			if got := w.st.IsProtectionZone(x, y, z); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case 7:
			desc = fmt.Sprintf("IsNoLogoutField(%d,%d,%d)", x, y, z)
			o = call(t, emu, "_Z15IsNoLogoutFieldiii", x, y, z)
			if got := w.st.IsNoLogoutField(x, y, z); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		case 8:
			if r.IntN(2) == 0 {
				desc = fmt.Sprintf("IsHouse(%d,%d,%d)", x, y, z)
				o = call(t, emu, "_Z7IsHouseiii", x, y, z)
				if got := w.st.IsHouse(x, y, z); got != (o.EAX&0xff != 0) {
					mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
				}
			} else {
				desc = fmt.Sprintf("GetHouseID(%d,%d,%d)", x, y, z)
				o = call(t, emu, "_Z10GetHouseIDiii", x, y, z)
				if got := w.st.HouseID(x, y, z); got != uint16(o.EAX) {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
				}
			}
		case 9:
			id := uint16(r.IntN(300))
			desc = fmt.Sprintf("SetHouseID(%d,%d,%d, %d)", x, y, z, id)
			o = call(t, emu, "_Z10SetHouseIDiiit", x, y, z, int(id))
			w.st.SetHouseID(x, y, z, id)
		case 10:
			town := towns[r.IntN(len(towns))]
			desc = fmt.Sprintf("GetDepotNumber(%q)", town)
			o = call(t, emu, "_Z14GetDepotNumberPc", emuclient.Str(town))
			if got := w.st.DepotNumber(town); got != o.EAXI32 {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
			}
		case 11:
			d := int32(r.IntN(10)) - 2
			if r.IntN(2) == 0 {
				desc = fmt.Sprintf("GetDepotName(%d)", d)
				o = callString(t, emu, "_Z12GetDepotNamei", d)
				if got := w.st.DepotName(d); o.RetStr == nil || *o.RetStr != got {
					mismatch = fmt.Sprintf("Go %q, original %v", got, o.RetStr)
				}
			} else {
				prem := r.IntN(2) == 0
				desc = fmt.Sprintf("GetDepotSize(%d, %v)", d, prem)
				o = call(t, emu, "_Z12GetDepotSizeib", d, map[bool]int{true: 1}[prem])
				if got := w.st.DepotSize(d, prem); got != o.EAXI32 {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
				}
			}
		case 12:
			nb := r.IntN(2) == 0
			desc = fmt.Sprintf("GetStartPosition(%v)", nb)
			o = call(t, emu, "_Z16GetStartPositionRiS_S_b", emuclient.Out("i32"), emuclient.Out("i32"), emuclient.Out("i32"), map[bool]int{true: 1}[nb])
			p := w.st.StartPosition(nb)
			if int64(p.X) != o.OutInt(0) || int64(p.Y) != o.OutInt(1) || int64(p.Z) != o.OutInt(2) {
				mismatch = fmt.Sprintf("Go %+v, original %d/%d/%d", p, o.OutInt(0), o.OutInt(1), o.OutInt(2))
			}
		default:
			name := marks[r.IntN(len(marks))]
			desc = fmt.Sprintf("GetMarkPosition(%q)", name)
			o = call(t, emu, "_Z15GetMarkPositionPcRiS0_S0_", emuclient.Str(name), emuclient.Out("i32"), emuclient.Out("i32"), emuclient.Out("i32"))
			p, ok := w.st.MarkPosition(name)
			if ok != (o.EAX&0xff != 0) || (ok && (int64(p.X) != o.OutInt(0) || int64(p.Y) != o.OutInt(1) || int64(p.Z) != o.OutInt(2))) {
				mismatch = fmt.Sprintf("Go %+v/%v, original %d %d/%d/%d", p, ok, o.EAX, o.OutInt(0), o.OutInt(1), o.OutInt(2))
			}
		}
		where := fmt.Sprintf("cenário %d op %d %s", sc, k, desc)
		if mismatch != "" {
			t.Fatalf("%s: %s", where, mismatch)
		}
		w.same(where, o)
	}
	return n
}
