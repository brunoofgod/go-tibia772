package differential

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/mapconfig"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/sectorfile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// sectorSrv acrescenta a mapObjectsSrv três posições do corpo (tipos 1 a 3),
// que LoadObjects trata sem criar objeto.
var sectorSrv = strings.Replace(mapObjectsSrv, "TypeID = 99\n",
	"TypeID = 1\nFlags = {Container}\nTypeID = 2\nFlags = {Container}\nTypeID = 3\nFlags = {Container}\nTypeID = 99\n", 1)

// Atributos que cada tipo de mapObjectsSrv tem (o resto vai para os erros
// de "Flag nicht gesetzt").
var sectorTypeAttrs = map[int32][]string{
	102: {"Amount"}, 114: {"Amount", "RemainingExpireTime"}, 115: {"Amount"},
	103: {"RemainingExpireTime"}, 109: {"RemainingExpireTime"}, 104: {"SavedExpireTime"},
	105: {"String", "Editor"}, 106: {"Charges"}, 107: {"PoolLiquidType"}, 108: {"RemainingUses"},
	101: {"ChestQuestNumber"},
}

var sectorAttrNames = []string{"Content", "ChestQuestNumber", "Amount", "KeyNumber", "KeyholeNumber", "Level",
	"DoorQuestNumber", "DoorQuestValue", "Charges", "String", "Editor", "ContainerLiquidType", "PoolLiquidType",
	"AbsTeleportDestination", "Responsible", "RemainingExpireTime", "SavedExpireTime", "RemainingUses"}

type sectorGen struct {
	r   *rand.Rand
	bad string // erro a injetar ("" = nenhum)
}

func (g *sectorGen) randomCase(s string) string {
	if g.r.IntN(3) == 0 {
		return strings.ToUpper(s)
	}
	return s
}

func (g *sectorGen) text() string {
	words := []string{"hello", "Tibia", "a b", "x\\\"y", "line\\nbreak", "", "12", "ä"}
	return "\"" + words[g.r.IntN(len(words))] + "\""
}

func (g *sectorGen) value(name string) string {
	switch name {
	case "String", "Editor":
		return g.text()
	case "Amount":
		return fmt.Sprint(g.r.IntN(121))
	case "RemainingExpireTime", "SavedExpireTime":
		return fmt.Sprint(g.r.IntN(40))
	}
	if g.r.IntN(4) == 0 {
		return fmt.Sprint(g.r.Int32() - 1<<30)
	}
	return fmt.Sprint(g.r.IntN(1000))
}

// object gera um objeto no formato do script (tipo e atributos).
func (g *sectorGen) object(depth int) string {
	var t int32
	switch k := g.r.IntN(100); {
	case k < 22 && depth < 3:
		t = containerTypes[g.r.IntN(len(containerTypes))]
	case k < 26:
		t = int32(1 + g.r.IntN(3))
	case k < 32:
		t = 99
	default:
		t = itemTypes[g.r.IntN(len(itemTypes))]
	}
	var b strings.Builder
	fmt.Fprint(&b, t)
	if g.bad == "type" && g.r.IntN(8) == 0 {
		b.Reset()
		b.WriteString("6000")
		g.bad = ""
	}
	for n := g.r.IntN(3); n > 0; n-- {
		names := sectorTypeAttrs[t]
		var name string
		if len(names) > 0 && g.r.IntN(5) != 0 {
			name = names[g.r.IntN(len(names))]
		} else {
			name = sectorAttrNames[1+g.r.IntN(len(sectorAttrNames)-1)]
		}
		if g.bad == "attr" && g.r.IntN(5) == 0 {
			name, g.bad = "Foo", ""
		}
		if g.bad == "value" && g.r.IntN(5) == 0 {
			fmt.Fprintf(&b, " %s=\"x\"", g.randomCase(name))
			g.bad = ""
			continue
		}
		fmt.Fprintf(&b, " %s=%s", g.randomCase(name), g.value(name))
	}
	isCon := t == 100 || t == 101
	if (isCon && g.r.IntN(2) == 0) || (!isCon && depth < 3 && g.r.IntN(40) == 0) {
		fmt.Fprintf(&b, " %s=%s", g.randomCase("Content"), g.list(depth+1))
		if g.r.IntN(3) == 0 { // atributo depois do conteúdo: vai para o container
			name := []string{"ChestQuestNumber", "Responsible"}[g.r.IntN(2)]
			fmt.Fprintf(&b, " %s=%s", name, g.value(name))
		}
	}
	return b.String()
}

func (g *sectorGen) list(depth int) string {
	n := g.r.IntN(4)
	if depth == 0 {
		n = 1 + g.r.IntN(4)
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = g.object(depth)
	}
	sep := []string{", ", ",", " , "}[g.r.IntN(3)]
	return "{" + strings.Join(parts, sep) + "}"
}

// file gera um arquivo de setor com alguns campos.
func (g *sectorGen) file(fields int) string {
	var b strings.Builder
	b.WriteString("# setor de teste\n")
	if g.bad == "coord" && g.r.IntN(2) == 0 {
		b.WriteString("Refresh\n")
		g.bad = ""
	}
	for i := 0; i < fields; i++ {
		x, y := g.r.IntN(32), g.r.IntN(32)
		big := g.r.IntN(30) == 0 // campo fora do setor: só Content
		if big {
			x, y = 32+g.r.IntN(40), g.r.IntN(70)
		}
		fmt.Fprintf(&b, "%d-%d: ", x, y)
		if g.bad == "point" && g.r.IntN(6) == 0 {
			b.WriteString("7 ")
			g.bad = ""
		}
		if g.bad == "special" && g.r.IntN(6) == 0 {
			b.WriteString("; ")
			g.bad = ""
		}
		if !big {
			for _, f := range []string{"Refresh", "NoLogout", "ProtectionZone"} {
				if g.r.IntN(4) == 0 {
					fmt.Fprintf(&b, "%s, ", g.randomCase(f))
				}
			}
			if g.bad == "flag" && g.r.IntN(6) == 0 {
				b.WriteString("Bogus, ")
				g.bad = ""
			}
		}
		if big || g.r.IntN(5) != 0 {
			fmt.Fprintf(&b, "%s=%s", g.randomCase("Content"), g.list(0))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// sectorCase é um mapa: map.dat, os arquivos de setor e a ordem do diretório.
type sectorCase struct {
	mapDat string
	files  map[string][]byte
	names  []string
	cfg    [6]int32
	noDir  bool // MAPPATH não existe
}

func randomSectorCase(r *rand.Rand, swap bool) sectorCase {
	c := sectorCase{files: map[string][]byte{}, names: []string{}}
	nx, ny, nz := 1+r.IntN(3), 1+r.IntN(2), 1+r.IntN(2)
	if swap {
		nx, ny, nz = 4, 3, 3
	}
	x0, y0, z0 := int32(1000+r.IntN(5)), int32(990+r.IntN(5)), int32(r.IntN(10))
	c.cfg = [6]int32{x0, x0 + int32(nx) - 1, y0, y0 + int32(ny) - 1, z0, z0 + int32(nz) - 1}
	hash := []int{256, 1024, 65536}[r.IntN(3)]
	c.mapDat = fmt.Sprintf("SectorXMin = %d\nSectorXMax = %d\nSectorYMin = %d\nSectorYMax = %d\nSectorZMin = %d\nSectorZMax = %d\n"+
		"Objects = %d\nCacheSize = 32768\nNewbieStart = [32000,32000,7]\nVeteranStart = [32001,32000,7]\n",
		c.cfg[0], c.cfg[1], c.cfg[2], c.cfg[3], c.cfg[4], c.cfg[5], hash)
	g := &sectorGen{r: r}
	if r.IntN(3) == 0 {
		g.bad = []string{"type", "attr", "flag", "coord", "point", "value", "missing", "special", "nodir"}[r.IntN(9)]
	}
	c.noDir = g.bad == "nodir"
	add := func(name, content string) {
		c.files["/m/"+name] = []byte(content)
		c.names = append(c.names, name)
	}
	fields := 4 + r.IntN(20)
	if swap {
		fields = 2
	}
	for x := c.cfg[0]; x <= c.cfg[1]; x++ {
		for y := c.cfg[2]; y <= c.cfg[3]; y++ {
			for z := c.cfg[4]; z <= c.cfg[5]; z++ {
				if !swap && r.IntN(4) == 0 {
					continue
				}
				name := fmt.Sprintf("%04d-%04d-%02d.sec", x, y, z)
				if r.IntN(10) == 0 {
					name = fmt.Sprintf("%d-%d-%d.sec", x, y, z)
				}
				add(name, g.file(fields))
			}
		}
	}
	// Nomes que LoadMap ignora, aceita sem carregar (fora do mapa) ou lê de
	// novo (o mesmo setor com outro nome).
	extras := []string{"readme.txt", "1-1.sec", "1000-1000.sec", "abcdefgh.sec", "0999-1000-07.sec",
		fmt.Sprintf("+%d- %d-%d.sec", c.cfg[0], c.cfg[2], c.cfg[4]), fmt.Sprintf("%d-%d-%dx.sec", c.cfg[0], c.cfg[2], c.cfg[4]),
		fmt.Sprintf("%d-%d-%d.sec.sec", c.cfg[1], c.cfg[3], c.cfg[5]), "99999999999-1-1.sec", "1-1-1.sec"}
	for _, e := range extras {
		if r.IntN(4) == 0 {
			add(e, g.file(2))
		}
	}
	if g.bad == "missing" {
		c.names = append(c.names, fmt.Sprintf("%04d-%04d-%02d.sec", c.cfg[0], c.cfg[2], c.cfg[4]+1))
		delete(c.files, "/m/"+c.names[len(c.names)-1])
	}
	r.Shuffle(len(c.names), func(i, j int) { c.names[i], c.names[j] = c.names[j], c.names[i] })
	return c
}

// sectorWorld é o mapa carregado nos dois lados por InitMap (com LoadMap).
type sectorWorld struct {
	*mapWorld
	mp    *sectorfile.Map
	names []string
}

func newSectorWorld(t *testing.T, emu *emuclient.Client, c sectorCase) (*sectorWorld, error) {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	m := newMemFS()
	files := map[string][]byte{"/d/objects.srv": []byte(sectorSrv), "/d/map.dat": []byte(c.mapDat)}
	for k, v := range c.files {
		files[k] = v
	}
	m.reset(t, emu, files, nil)
	dirs := map[string]any{"/sv": []string{}, "/m": c.names}
	if c.noDir {
		delete(dirs, "/m")
	}
	if err := emu.OS(map[string]any{"dirs": dirs}); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"DATAPATH": "/d", "SAVEPATH": "/sv", "MAPPATH": "/m"} {
		if err := emu.WriteGlobalBytes(k, []byte(v+"\x00")); err != nil {
			t.Fatal(err)
		}
	}
	if o := call(t, emu, "_Z11LoadObjectsv"); o.ThrownText() != "" {
		t.Fatalf("LoadObjects: %s", o.ThrownText())
	}
	log := &mapLog{}
	cat := item.NewCatalog(log)
	if err := objecttypes.LoadObjects(m.scriptEnv(), "/d", cat); err != nil {
		t.Fatal(err)
	}
	w := &mapWorld{cat: cat, strs: &stringtable.Dynamic{}, round: 1000}
	if err := emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		t.Fatal(err)
	}
	m.logs = nil
	o := call(t, emu, "_Z7InitMapv")
	w.cfg = mapconfig.Defaults()
	if err := mapconfig.Read(m.scriptEnv(), "/d", &w.cfg); err != nil {
		t.Fatal(err)
	}
	bfs := m.binaryFS()
	bfs.Log = log.Error
	dir := &swapfile.Dir{Path: "/sv", FS: bfs,
		FileExists: func(p string) bool { _, ok := m.files[p]; return ok },
		List: func(string) ([]string, error) {
			var names []string
			for p := range m.files {
				if strings.HasPrefix(p, "/sv/") {
					names = append(names, strings.TrimPrefix(p, "/sv/"))
				}
			}
			sort.Strings(names)
			return names, nil
		},
		Remove: func(p string) { delete(m.files, p) },
		Log:    log.Error}
	st := world.NewStore(w.cfg, cat, w.strs, dir, func() uint32 { return w.round }, log, nil)
	w.mapSide = &mapSide{t: t, emu: emu, m: m, log: log, st: st}
	env := m.scriptEnv()
	env.Log = log.Error
	sw := &sectorWorld{mapWorld: w, names: append([]string{}, c.names...)}
	sw.mp = &sectorfile.Map{Path: "/m", Env: env, Log: log, Types: cat,
		List:   func(string) ([]string, bool) { return sw.names, !c.noDir },
		Remove: func(p string) { delete(m.files, p) }}
	err := sw.mp.Load(st)
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != o.ThrownText() {
		t.Fatalf("InitMap: exceção Go %q, original %q", got, o.ThrownText())
	}
	w.same("InitMap", o)
	sw.compareCounter("InitMap")
	return sw, err
}

func (w *sectorWorld) compareCounter(where string) {
	w.t.Helper()
	v, err := w.emu.ReadGlobalU32("ObjectCounter")
	if err != nil {
		w.t.Fatal(err)
	}
	if int32(v) != w.st.ObjectCount() {
		w.t.Fatalf("%s: ObjectCounter Go %d, original %d", where, w.st.ObjectCount(), int32(v))
	}
}

func (w *sectorWorld) compareAll(where string) {
	w.t.Helper()
	w.compareState(where)
	w.compareSlots(where)
	w.compareCron(where)
	w.compareCounter(where)
}

// present devolve os registros na memória (sem efeitos no Store).
func (w *sectorWorld) present() []world.Record {
	g := w.st.State()
	var out []world.Record
	for h, typ := range g.HashType {
		if typ == 1 {
			out = append(out, g.Slots[g.HashData[h]])
		}
	}
	return out
}

// creatureFields devolve os campos (setor e x/y dentro dele) que têm uma
// criatura no mapa.
func (w *sectorWorld) creatureFields() [][5]int32 {
	recs := w.present()
	byID := map[world.Object]world.Record{}
	for _, rec := range recs {
		byID[rec.ID] = rec
	}
	var out [][5]int32
	for _, rec := range recs {
		con, ok := byID[rec.Container]
		if rec.Type != 99 || !ok || con.Type != 0 {
			continue
		}
		x, y, z := int32(con.Attributes[1]), int32(con.Attributes[2]), int32(con.Attributes[3]&0xff)
		out = append(out, [5]int32{x / 32, y / 32, z, x % 32, y % 32})
	}
	return out
}

// refreshData gera os dados binários de RefreshSector: campos (x, y) com a
// lista de objetos; fields, se houver, entra primeiro.
func refreshData(r *rand.Rand, fields [][2]int32) []byte {
	b := stream.NewDynamicWriteBuffer(1024)
	var obj func(depth int)
	obj = func(depth int) {
		var t int32
		switch k := r.IntN(10); {
		case k < 2 && depth < 2:
			t = containerTypes[r.IntN(len(containerTypes))]
		case k == 2:
			t = int32(1 + r.IntN(3))
		default:
			t = itemTypes[r.IntN(len(itemTypes))]
		}
		_ = b.WriteWord(uint16(t))
		for n := r.IntN(3); n > 0; n-- {
			a := byte(1 + r.IntN(17))
			_ = b.WriteByte(a)
			if a == 9 || a == 10 {
				_ = stream.WriteString(b, []string{"abc", "", "refresh"}[r.IntN(3)])
			} else {
				_ = b.WriteQuad(uint32(r.IntN(50)))
			}
		}
		if (t == 100 || t == 101) && r.IntN(2) == 0 {
			_ = b.WriteByte(0)
			for n := r.IntN(3); n > 0; n-- {
				obj(depth + 1)
			}
			_ = b.WriteWord(0xffff)
			if r.IntN(3) == 0 { // atributo depois do conteúdo: vai para o container
				_ = b.WriteByte(14)
				_ = b.WriteQuad(uint32(r.IntN(50)))
			}
		}
		_ = b.WriteByte(0xff)
	}
	for n := 1 + r.IntN(4); n > 0; n-- {
		x, y := byte(r.IntN(32)), byte(r.IntN(32))
		if len(fields) > 0 {
			x, y, fields = byte(fields[0][0]), byte(fields[0][1]), fields[1:]
		}
		_ = b.WriteByte(x)
		_ = b.WriteByte(y)
		for k := r.IntN(3); k > 0; k-- {
			obj(0)
		}
		_ = b.WriteWord(0xffff)
	}
	data := b.Bytes()
	if r.IntN(8) == 0 {
		data = data[:r.IntN(len(data))]
	}
	return data
}

func (w *sectorWorld) refresh(r *rand.Rand, where string) {
	t := w.t
	c := w.cfg
	x := c.SectorXMin + int32(r.IntN(int(c.SectorXMax-c.SectorXMin+1)))
	y := c.SectorYMin + int32(r.IntN(int(c.SectorYMax-c.SectorYMin+1)))
	z := c.SectorZMin + int32(r.IntN(int(c.SectorZMax-c.SectorZMin+1)))
	var fields [][2]int32
	if cf := w.creatureFields(); len(cf) > 0 && r.IntN(2) == 0 {
		f := cf[r.IntN(len(cf))]
		x, y, z = f[0], f[1], f[2]
		fields = [][2]int32{{f[3], f[4]}}
	}
	if r.IntN(15) == 0 {
		x = c.SectorXMax + 1
	}
	data := refreshData(r, fields)
	addr, err := w.emu.Alloc(len(data)+1, data)
	if err != nil {
		t.Fatal(err)
	}
	rb := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", addr, len(data))
	w.st.RefreshSector(x, y, z, stream.NewReadBuffer(data))
	o := call(t, w.emu, "_Z13RefreshSectoriiiR11TReadStream", x, y, z, rb.addr)
	w.same(fmt.Sprintf("%s RefreshSector(%d,%d,%d, %x)", where, x, y, z, data), o)
}

// saveObject compara SaveObjects(obj, TWriteBuffer, single) de um objeto
// qualquer do mapa (metade das vezes um container com conteúdo), com um
// buffer às vezes pequeno demais.
func (w *sectorWorld) saveObject(r *rand.Rand, where string) {
	t := w.t
	recs := w.present()
	var any, full []world.Object
	for _, rec := range recs {
		if rec.Type == 0 {
			continue
		}
		any = append(any, rec.ID)
		if (rec.Type == 100 || rec.Type == 101) && rec.Attributes[w.cat.Type(rec.Type).AttributeOffset(item.InstanceContent)] != 0 {
			full = append(full, rec.ID)
		}
	}
	if len(any) == 0 {
		return
	}
	obj := any[r.IntN(len(any))]
	if len(full) > 0 && r.IntN(2) == 0 {
		obj = full[r.IntN(len(full))]
	}
	single := r.IntN(2) == 0
	size := []int{4096, 4096, 1 + r.IntN(120)}[r.IntN(3)]
	addr, err := w.emu.Alloc(size, nil)
	if err != nil {
		t.Fatal(err)
	}
	wb := newEmuObject(t, w.emu, "_ZN12TWriteBufferC1EPhi", addr, size)
	gb := stream.NewWriteBuffer(make([]byte, size))
	gerr := w.st.SaveObjects(obj, gb, single)
	flag := 0
	if single {
		flag = 1
	}
	o := call(t, w.emu, "_Z11SaveObjects6ObjectR12TWriteStreamb", emuclient.Bytes(le32(int32(obj))), wb.addr, flag)
	got := ""
	if gerr != nil {
		got = gerr.Error()
	}
	desc := fmt.Sprintf("%s SaveObjects(%d, %d, %v)", where, obj, size, single)
	if got != o.ThrownText() {
		t.Fatalf("%s: exceção Go %q, original %q", desc, got, o.ThrownText())
	}
	_, _, pos := wb.fields(t)
	raw, err := w.emu.Read(addr, int(pos))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, gb.Bytes()) {
		t.Fatalf("%s: Go %x, original %x", desc, gb.Bytes(), raw)
	}
	w.same(desc, o)
	w.compareCounter(desc)
}

func TestSectorFilesAgainstOriginal(t *testing.T) {
	t.Parallel()
	n := max(cases(t)/40, 20)
	var loaded, failed, ops atomic.Int64
	inShards(t, 3, n, 51, 52, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		emu.MaxInstructions = 4_000_000_000
		for sc := lo; sc < hi; sc++ {
			c := randomSectorCase(r, sc%25 == 7)
			where := fmt.Sprintf("caso %d", sc)
			w, err := newSectorWorld(t, emu, c)
			if err != nil {
				failed.Add(1)
				continue
			}
			loaded.Add(1)
			w.compareAll(where + " InitMap")
			for k := 0; k < 25; k++ {
				if r.IntN(2) == 0 {
					w.refresh(r, fmt.Sprintf("%s op %d", where, k))
				} else {
					w.saveObject(r, fmt.Sprintf("%s op %d", where, k))
				}
				ops.Add(1)
			}
			w.compareAll(where + " ops")
			if r.IntN(2) == 0 {
				f := faults{}
				switch r.IntN(6) {
				case 0:
					f.fcloseErrno = 5
				case 1:
					w.m.createFail = true
					if err := emu.OS(map[string]any{"fopen_fail_write": true}); err != nil {
						t.Fatal(err)
					}
				}
				f.apply(t, emu, w.m)
				w.mp.Save(w.st)
				w.same(where+" SaveMap", call(t, emu, "_Z7SaveMapv"))
				w.compareCounter(where + " SaveMap")
				w.m.createFail = false
				if err := emu.OS(map[string]any{"fopen_fail_write": false}); err != nil {
					t.Fatal(err)
				}
				faults{}.apply(t, emu, w.m)
			}
			save := r.IntN(2) == 0
			w.mp.Exit(w.st, save)
			flag := 0
			if save {
				flag = 1
			}
			w.same(where+" ExitMap", call(t, emu, "_Z7ExitMapb", flag))
		}
	})
	t.Logf("%d mapas carregados, %d com erro, %d operações", loaded.Load(), failed.Load(), ops.Load())
}
