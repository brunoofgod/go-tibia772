package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Um tipo para cada caso de ChangeObject e cada prioridade de empilhamento.
const mapObjectsSrv = `TypeID = 0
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
Name = "a gold coin"
Flags = {Cumulative, Take}
TypeID = 103
Name = "a torch"
Flags = {Expire, Take}
Attributes = {TotalExpireTime=30}
TypeID = 104
Name = "a burnt torch"
Flags = {ExpireStop, Take}
TypeID = 105
Name = "a letter"
Flags = {Text, Write, Take}
TypeID = 106
Name = "a rune"
Flags = {Rune, Take}
TypeID = 107
Name = "a pool"
Flags = {LiquidPool, Bottom}
TypeID = 108
Name = "a shovel"
Flags = {WearOut, Take}
Attributes = {TotalUses=5}
TypeID = 109
Name = "a fire field"
Flags = {MagicField, Expire}
Attributes = {TotalExpireTime=10}
TypeID = 110
Name = "grass"
Flags = {Bank}
TypeID = 111
Name = "a wall"
Flags = {Bottom, Unmove}
TypeID = 112
Name = "a border"
Flags = {Clip}
TypeID = 113
Name = "an arch"
Flags = {Top}
TypeID = 114
Name = "a pile of coins"
Flags = {Cumulative, Expire, Take}
Attributes = {TotalExpireTime=20}
TypeID = 115
Name = "a crystal coin"
Flags = {Cumulative, Take}
`

var (
	containerTypes = []int32{100, 101}
	itemTypes      = []int32{102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115}
	cumulTypes     = []int32{102, 114, 115}
)

// mapWorld é o mesmo mundo nos dois lados: InitMap no emulador (sem
// ReadMapConfig e LoadMap) e world.NewStore no Go.
type mapWorld struct {
	*mapSide
	cat   *item.Catalog
	strs  *stringtable.Dynamic
	round uint32
	cfg   world.Config
}

func newMapWorld(t *testing.T, emu *emuclient.Client, cfg world.Config, srv string) *mapWorld {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	m := newMemFS()
	m.reset(t, emu, map[string][]byte{"/d/objects.srv": []byte(srv)}, nil)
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
	for name, v := range map[string]int32{"SectorXMin": cfg.SectorXMin, "SectorXMax": cfg.SectorXMax,
		"SectorYMin": cfg.SectorYMin, "SectorYMax": cfg.SectorYMax, "SectorZMin": cfg.SectorZMin,
		"SectorZMax": cfg.SectorZMax, "OBCount": cfg.ObjectBlocks, "HashTableSize": cfg.HashTableSize} {
		if err := emu.WriteGlobalU32(name, uint32(v)); err != nil {
			t.Fatal(err)
		}
	}
	w := &mapWorld{cat: cat, strs: &stringtable.Dynamic{}, round: 1000, cfg: cfg}
	if err := emu.WriteGlobalU32("RoundNr", w.round); err != nil {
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
		List:       func(string) ([]string, error) { return nil, nil },
		Remove:     func(p string) { delete(m.files, p) },
		Log:        log.Error}
	st := world.NewStore(cfg, cat, w.strs, dir, func() uint32 { return w.round }, log, nil)
	w.mapSide = &mapSide{t: t, emu: emu, m: m, log: log, st: st}
	w.same("InitMap", o)
	return w
}

func (w *mapWorld) setRound(r uint32) {
	w.round = r
	if err := w.emu.WriteGlobalU32("RoundNr", r); err != nil {
		w.t.Fatal(err)
	}
}

// peek lê o registro de obj sem efeitos (sem log e sem trazer setor de
// volta); ok = false se não está na memória.
func (w *mapWorld) peek(obj world.Object) (world.Record, bool) {
	g := w.st.State()
	h := uint32(obj) & uint32(len(g.HashType)-1)
	if obj == world.None || g.HashType[h] != 1 || g.Slots[g.HashData[h]].ID != obj {
		return world.Record{}, false
	}
	return g.Slots[g.HashData[h]], true
}

// compareCron confere o heap, CronEntries e CronHashTable.
func (w *mapWorld) compareCron(where string) {
	t := w.t
	t.Helper()
	count, err := w.emu.ReadGlobalU32("CronEntries")
	if err != nil {
		t.Fatal(err)
	}
	g := w.st.CronState()
	if int32(count) != g.Count {
		t.Fatalf("%s: CronEntries Go %d, original %d", where, g.Count, count)
	}
	vec, err := w.emu.ReadGlobalBytes("CronEntry", 0x2c)
	if err != nil {
		t.Fatal(err)
	}
	start := int32(binary.LittleEndian.Uint32(vec[8:]))
	data := binary.LittleEndian.Uint32(vec[0x28:])
	raw, err := w.emu.Read(data+uint32(1-start)*16, int(count)*16)
	if err != nil {
		t.Fatal(err)
	}
	for i := int32(1); i <= g.Count; i++ {
		b := raw[(i-1)*16:]
		u := func(o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
		e := g.Entries[i]
		if world.Object(u(0)) != e.Obj || u(4) != e.RoundNr || int32(u(8)) != e.Previous || int32(u(12)) != e.Next {
			t.Fatalf("%s: CronEntry[%d] Go %+v, original {%d %d %d %d}", where, i, e, u(0), u(4), int32(u(8)), int32(u(12)))
		}
	}
	h, err := w.emu.ReadGlobalBytes("CronHashTable", 2047*4)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2047; i++ {
		if v := int32(binary.LittleEndian.Uint32(h[4*i:])); v != g.Hash[i] {
			t.Fatalf("%s: CronHashTable[%d] Go %d, original %d", where, i, g.Hash[i], v)
		}
	}
}

func TestMapObjectOperationsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	emu.MaxInstructions = 2_000_000_000
	defer func() { emu.MaxInstructions = 0 }()
	r := rand.New(rand.NewPCG(71, 72))
	scenarios, opsPer := 8, 2500
	if testing.Short() {
		scenarios, opsPer = 2, 600
	}
	total, kinds := 0, map[string]int{}
	for sc := 0; sc < scenarios; sc++ {
		cfg := world.Config{SectorXMin: 10, SectorXMax: 12, SectorYMin: 20, SectorYMax: 21, SectorZMin: 7, SectorZMax: 7,
			ObjectBlocks: 1, HashTableSize: 65536}
		preInit := 4
		if sc%2 == 1 { // com troca de setores: objetos dentro de containers vão para o disco
			cfg.SectorXMax, cfg.SectorYMax = 15, 25
			preInit = 33
		}
		w := newMapWorld(t, emu, cfg, mapObjectsSrv)
		var sectors [][3]int32
		for x := cfg.SectorXMin; x <= cfg.SectorXMax; x++ {
			for y := cfg.SectorYMin; y <= cfg.SectorYMax; y++ {
				sectors = append(sectors, [3]int32{x, y, 7})
			}
		}
		r.Shuffle(len(sectors), func(i, j int) { sectors[i], sectors[j] = sectors[j], sectors[i] })
		sectors = sectors[:preInit]
		for _, s := range sectors {
			o := call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
			w.st.InitSector(s[0], s[1], s[2])
			w.same(fmt.Sprintf("cenário %d InitSector %v", sc, s), o)
		}
		total += runMapObjectOps(t, r, w, sc, sectors, opsPer, kinds)
		w.compareState(fmt.Sprintf("cenário %d fim", sc))
		w.compareCron(fmt.Sprintf("cenário %d fim", sc))
		w.compareSlots(fmt.Sprintf("cenário %d fim", sc))
	}
	t.Logf("%d operações; por tipo: %v; setores trocados: o teste confere no fim", total, kinds)
}

func runMapObjectOps(t *testing.T, r *rand.Rand, w *mapWorld, sc int, sectors [][3]int32, n int, kinds map[string]int) int {
	t.Helper()
	emu := w.emu
	var objs []world.Object // objetos criados pelo teste (podem ter sido destruídos)
	texts := []uint32{}     // números de strings dinâmicas ainda não usados por objeto
	anyField := func() (int32, int32, int32) {
		s := sectors[r.IntN(len(sectors))]
		return s[0]*32 + int32(r.IntN(32)), s[1]*32 + int32(r.IntN(32)), s[2]
	}
	// Campos "quentes": com os objetos concentrados, os campos têm pilhas de
	// verdade (ordem de empilhamento, dois Bank/Bottom/Top no mesmo campo).
	var hot [][3]int32
	for i := 0; i < 30; i++ {
		x, y, z := anyField()
		hot = append(hot, [3]int32{x, y, z})
	}
	field := func() (int32, int32, int32) {
		if r.IntN(10) < 8 {
			h := hot[r.IntN(len(hot))]
			return h[0], h[1], h[2]
		}
		return anyField()
	}
	mapCon := func() world.Object {
		x, y, z := field()
		sec := w.st.Sector(x/32, y/32, z)
		return sec.MapCon[x%32][y%32]
	}
	live := func(pred func(world.Record) bool) world.Object {
		for tries := 0; tries < 30 && len(objs) > 0; tries++ {
			o := objs[r.IntN(len(objs))]
			if rec, ok := w.peek(o); ok && pred(rec) {
				return o
			}
		}
		return world.None
	}
	isCont := func(rec world.Record) bool {
		return rec.Type == 0 || rec.Type == 99 || rec.Type == 100 || rec.Type == 101
	}
	placed := func(rec world.Record) bool { return rec.Container != world.None && rec.Type != 0 }
	container := func() world.Object {
		if r.IntN(3) == 0 {
			if c := live(func(rec world.Record) bool { return placed(rec) && isCont(rec) }); c != world.None {
				return c
			}
		}
		return mapCon()
	}
	// inside informa se a pertence à árvore de obj (para não criar ciclos).
	inside := func(a, obj world.Object) bool {
		for i := 0; a != world.None && i < 1000; i++ {
			if a == obj {
				return true
			}
			rec, ok := w.peek(a)
			if !ok {
				return true // na dúvida (setor trocado), não arrisca
			}
			a = rec.Container
		}
		return false
	}
	typeArg := func(id int32) any { return emuclient.Bytes(le32(id)) }
	objArg := func(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }
	pick := func(list []int32) int32 { return list[r.IntN(len(list))] }

	for k := 0; k < n; k++ {
		var o emuclient.Result
		desc, mismatch := "", ""
		retObj := func(got world.Object) {
			if uint32(o.OutInt(0)) != uint32(got) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		}
		op := r.IntN(30)
		switch op {
		case 0, 1, 2: // SetObject (por cima)
			con, tp := container(), pick(append(append([]int32{}, itemTypes...), containerTypes...))
			id := uint32(0)
			if r.IntN(8) == 0 {
				tp, id = 99, uint32(r.IntN(1000))
				if r.IntN(4) == 0 {
					id = 0 // registra "Ungültige Kreatur-ID"
				}
			}
			desc = fmt.Sprintf("SetObject(%d, %d, %d)", con, tp, id)
			o = call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), objArg(con), typeArg(tp), id)
			got := w.st.Put(con, w.cat.Type(tp), id)
			retObj(got)
			objs = append(objs, got)
		case 3, 4: // AppendObject (no fim)
			con, tp := container(), pick(append(append([]int32{}, itemTypes...), containerTypes...))
			desc = fmt.Sprintf("AppendObject(%d, %d)", con, tp)
			o = call(t, emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), objArg(con), typeArg(tp))
			got := w.st.Append(con, w.cat.Type(tp))
			retObj(got)
			objs = append(objs, got)
		case 5, 6: // MoveObject
			obj := live(placed)
			dest := container()
			if obj == world.None || inside(dest, obj) {
				continue
			}
			desc = fmt.Sprintf("MoveObject(%d, %d)", obj, dest)
			o = call(t, emu, "_Z10MoveObject6ObjectS_", objArg(obj), objArg(dest))
			w.st.Move(obj, dest)
		case 7: // DeleteObject
			obj := live(placed)
			if obj == world.None {
				continue
			}
			desc = fmt.Sprintf("DeleteObject(%d)", obj)
			o = call(t, emu, "_Z12DeleteObject6Object", objArg(obj))
			w.st.Delete(obj)
		case 8: // SplitObject
			obj := live(func(rec world.Record) bool {
				return placed(rec) && (rec.Type == 102 || rec.Type == 114 || rec.Type == 115 || r.IntN(5) == 0)
			})
			if obj == world.None {
				continue
			}
			c := int32(r.IntN(6)) - 1
			desc = fmt.Sprintf("SplitObject(%d, %d)", obj, c)
			o = call(t, emu, "_Z11SplitObject6Objecti", emuclient.Out("u32"), objArg(obj), c)
			got := w.st.Split(obj, c)
			retObj(got)
			objs = append(objs, got)
		case 9: // MergeObjects: mesmo tipo cumulativo (ou tipos diferentes)
			obj := live(func(rec world.Record) bool {
				return placed(rec) && (rec.Type == 102 || rec.Type == 114 || rec.Type == 115)
			})
			dest := live(func(rec world.Record) bool {
				return placed(rec) && (rec.Type == 102 || rec.Type == 114 || rec.Type == 115)
			})
			if obj == world.None || dest == world.None || obj == dest {
				continue
			}
			if r.IntN(3) == 0 { // somas de exatamente 100 (o limite) e vizinhas
				a := uint32(1 + r.IntN(99))
				b := uint32(100+r.IntN(3)-1) - a
				for _, set := range [][2]uint32{{uint32(obj), a}, {uint32(dest), b}} {
					o := call(t, emu, "_Z12ChangeObject6Object17INSTANCEATTRIBUTEm", objArg(world.Object(set[0])), int32(item.InstanceAmount), set[1])
					w.st.ChangeAttribute(world.Object(set[0]), item.InstanceAmount, set[1])
					w.same(fmt.Sprintf("cenário %d op %d Amount(%d)=%d", sc, k, set[0], set[1]), o)
				}
			}
			desc = fmt.Sprintf("MergeObjects(%d, %d)", obj, dest)
			o = call(t, emu, "_Z12MergeObjects6ObjectS_", objArg(obj), objArg(dest))
			w.st.Merge(obj, dest)
		case 10, 11: // CopyObject
			src := live(func(rec world.Record) bool { return placed(rec) })
			if r.IntN(3) == 0 { // de preferência uma carta (cópia dos textos)
				if l := live(func(rec world.Record) bool { return placed(rec) && rec.Type == 105 }); l != world.None {
					src = l
				}
			}
			con := container()
			if src == world.None {
				continue
			}
			desc = fmt.Sprintf("CopyObject(%d, %d)", con, src)
			o = call(t, emu, "_Z10CopyObject6ObjectS_", emuclient.Out("u32"), objArg(con), objArg(src))
			got := w.st.Copy(con, src)
			retObj(got)
			objs = append(objs, got)
		case 12, 13: // ChangeObject(tipo): só entre tipos que não são containers
			obj := live(func(rec world.Record) bool { return placed(rec) && !isCont(rec) })
			if obj == world.None {
				continue
			}
			// A carta (Text) fica de fora: o slot do texto herda o número que
			// sobrou do tipo anterior, e o CopyObject dela faria o original ler
			// o endereço 0 (GetDynamicString devolve NULL).
			tp := pick(itemTypes)
			if tp == 105 {
				tp = 104
			}
			desc = fmt.Sprintf("ChangeObject(%d, tipo %d)", obj, tp)
			o = call(t, emu, "_Z12ChangeObject6Object10ObjectType", objArg(obj), typeArg(tp))
			w.st.ChangeType(obj, w.cat.Type(tp))
		case 14: // ChangeObject(atributo): nunca Content
			obj := live(func(rec world.Record) bool { return rec.Type != 0 })
			if obj == world.None {
				continue
			}
			attrs := []item.InstanceAttribute{item.InstanceAmount, item.InstanceCharges, item.InstancePoolLiquidType,
				item.InstanceRemainingUses, item.InstanceSavedExpireTime, item.InstanceResponsible,
				item.InstanceRemainingExpireTime, item.InstanceKeyNumber, item.InstanceTextString, item.InstanceEditor,
				item.InstanceChestQuestNumber, item.InstanceAmount}
			a := attrs[r.IntN(len(attrs))]
			v := uint32(r.IntN(5))
			if r.IntN(4) == 0 {
				v = r.Uint32()
			}
			if a == item.InstanceAmount && r.IntN(2) == 0 {
				// Pilhas grandes, e somas de exatamente 100, para o limite do Merge.
				v = []uint32{uint32(r.IntN(120)), 50, 40, 60, 99, 1, 100, 30, 70}[r.IntN(9)]
			}
			if a == item.InstanceTextString || a == item.InstanceEditor { // só textos novos: um texto compartilhado seria apagado duas vezes
				if len(texts) == 0 {
					continue
				}
				v, texts = texts[0], texts[1:]
			}
			desc = fmt.Sprintf("ChangeObject(%d, attr %d, %d)", obj, a, v)
			o = call(t, emu, "_Z12ChangeObject6Object17INSTANCEATTRIBUTEm", objArg(obj), int32(a), v)
			w.st.ChangeAttribute(obj, a, v)
		case 15: // AddDynamicString: texto para os objetos
			s := randFrom(r, alphaMixed+" ", 30) + "x"
			desc = fmt.Sprintf("AddDynamicString(%q)", s)
			o = call(t, emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
			got, err := w.strs.Add(s)
			if err != nil {
				w.log.Error(err.Error())
			}
			if got != o.EAX {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
			}
			texts = append(texts, got)
		case 16: // CronSet
			obj := live(func(world.Record) bool { return true })
			if obj == world.None {
				continue
			}
			d := uint32(r.IntN(60))
			if r.IntN(3) == 0 {
				d = 0 // expira nesta rodada: CronInfo devolve 1, não 0
			}
			desc = fmt.Sprintf("CronSet(%d, %d)", obj, d)
			o = call(t, emu, "_Z7CronSet6Objectm", objArg(obj), d)
			w.st.CronSet(obj, d)
		case 17: // CronInfo / CronStop
			obj := live(func(world.Record) bool { return true })
			if cs := w.st.CronState(); cs.Count > 0 && r.IntN(10) < 7 { // de preferência um objeto que está no cron
				obj = cs.Entries[1+r.IntN(int(cs.Count))].Obj
			}
			if r.IntN(5) == 0 {
				obj = world.Object(r.UintN(5000))
			}
			if r.IntN(2) == 0 {
				rm := r.IntN(2) == 0
				desc = fmt.Sprintf("CronInfo(%d, %v)", obj, rm)
				o = call(t, emu, "_Z8CronInfo6Objectb", objArg(obj), map[bool]int{true: 1}[rm])
				if got := w.st.CronInfo(obj, rm); got != o.EAXI32 {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
				}
			} else {
				desc = fmt.Sprintf("CronStop(%d)", obj)
				o = call(t, emu, "_Z8CronStop6Object", objArg(obj))
				if got := w.st.CronStop(obj); got != o.EAXI32 {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
				}
			}
		case 18: // CronChange / CronExpire / CronCheck
			obj := live(func(world.Record) bool { return true })
			d := int32(r.IntN(60)) - 1
			switch r.IntN(3) {
			case 0:
				desc = fmt.Sprintf("CronChange(%d, %d)", obj, d)
				o = call(t, emu, "_Z10CronChange6Objecti", objArg(obj), d)
				w.st.CronChange(obj, d)
			case 1:
				desc = fmt.Sprintf("CronExpire(%d, %d)", obj, d)
				o = call(t, emu, "_Z10CronExpire6Objecti", objArg(obj), d)
				w.st.CronExpire(obj, d)
			default:
				desc = "CronCheck"
				o = call(t, emu, "_Z9CronCheckv", emuclient.Out("u32"))
				retObj(w.st.CronCheck())
			}
		case 19: // RoundNr
			w.setRound(w.round + uint32(r.IntN(20)))
			continue
		case 20, 21: // GetObjectCoordinates / GetMapContainer(obj)
			obj := live(func(world.Record) bool { return true })
			if r.IntN(2) == 0 {
				desc = fmt.Sprintf("GetObjectCoordinates(%d)", obj)
				o = call(t, emu, "_Z20GetObjectCoordinates6ObjectRiS0_S0_", objArg(obj), emuclient.Out("i32"), emuclient.Out("i32"), emuclient.Out("i32"))
				x, y, z := w.st.Coordinates(obj)
				if int64(x) != o.OutInt(1) || int64(y) != o.OutInt(2) || int64(z) != o.OutInt(3) {
					mismatch = fmt.Sprintf("Go %d/%d/%d, original %d/%d/%d", x, y, z, o.OutInt(1), o.OutInt(2), o.OutInt(3))
				}
			} else {
				desc = fmt.Sprintf("GetMapContainer(%d)", obj)
				o = call(t, emu, "_Z15GetMapContainer6Object", emuclient.Out("u32"), objArg(obj))
				retObj(w.st.MapContainerOf(obj))
			}
		case 22, 23: // GetMapContainer(x,y,z) / GetFirstObject / GetFirstSpecObject
			x, y, z := field()
			if r.IntN(6) == 0 {
				x, y, z = int32(r.IntN(900)), int32(r.IntN(900)), int32(r.IntN(10))
			} else if r.IntN(5) == 0 { // qualquer campo da grade, inclusive de setor que não existe
				x = w.cfg.SectorXMin*32 + int32(r.IntN(int(w.cfg.SectorXMax-w.cfg.SectorXMin+1)*32))
				y = w.cfg.SectorYMin*32 + int32(r.IntN(int(w.cfg.SectorYMax-w.cfg.SectorYMin+1)*32))
			} else if r.IntN(2) == 0 { // o campo de um objeto existente
				if obj := live(placed); obj != world.None {
					for a, i := obj, 0; a != world.None && i < 100; i++ {
						rec, ok := w.peek(a)
						if !ok {
							break
						}
						if rec.Type == 0 {
							x, y, z = int32(rec.Attributes[1]), int32(rec.Attributes[2]), int32(byte(rec.Attributes[3]))
							break
						}
						a = rec.Container
					}
				}
			}
			switch r.IntN(3) {
			case 0:
				desc = fmt.Sprintf("GetMapContainer(%d,%d,%d)", x, y, z)
				o = call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, z)
				retObj(w.st.MapContainer(x, y, z))
			case 1:
				desc = fmt.Sprintf("GetFirstObject(%d,%d,%d)", x, y, z)
				o = call(t, emu, "_Z14GetFirstObjectiii", emuclient.Out("u32"), x, y, z)
				retObj(w.st.FirstObject(x, y, z))
			default:
				tp := pick(itemTypes)
				// Metade das vezes, o tipo de um objeto que está no campo.
				if sx, sy := x/32, y/32; r.IntN(2) == 0 && sx >= w.cfg.SectorXMin && sx <= w.cfg.SectorXMax &&
					sy >= w.cfg.SectorYMin && sy <= w.cfg.SectorYMax && z >= w.cfg.SectorZMin && z <= w.cfg.SectorZMax {
					if sec := w.st.Sector(sx, sy, z); sec != nil {
						var types []int32
						if mc, ok := w.peek(sec.MapCon[x%32][y%32]); ok {
							for a, i := world.Object(mc.Attributes[0]), 0; a != world.None && i < 50; i++ {
								rec, ok := w.peek(a)
								if !ok {
									break
								}
								types = append(types, rec.Type)
								a = rec.Next
							}
						}
						if len(types) > 0 {
							tp = types[r.IntN(len(types))]
						}
					}
				}
				desc = fmt.Sprintf("GetFirstSpecObject(%d,%d,%d, %d)", x, y, z, tp)
				o = call(t, emu, "_Z18GetFirstSpecObjectiii10ObjectType", emuclient.Out("u32"), x, y, z, typeArg(tp))
				retObj(w.st.FirstObjectOfType(x, y, z, w.cat.Type(tp)))
			}
		case 24, 25: // GetFirstContainerObject / GetContainerObject
			con := container()
			if r.IntN(4) == 0 {
				con = live(func(rec world.Record) bool { return !isCont(rec) })
			}
			if con == world.None {
				continue
			}
			if r.IntN(2) == 0 {
				desc = fmt.Sprintf("GetFirstContainerObject(%d)", con)
				o = call(t, emu, "_Z23GetFirstContainerObject6Object", emuclient.Out("u32"), objArg(con))
				retObj(w.st.FirstInContainer(con))
			} else {
				i := int32(r.IntN(6)) - 1
				desc = fmt.Sprintf("GetContainerObject(%d, %d)", con, i)
				o = call(t, emu, "_Z18GetContainerObject6Objecti", emuclient.Out("u32"), objArg(con), i)
				retObj(w.st.ContainerObject(con, i))
			}
		case 26: // getCreatureID / GetObjectPriority
			obj := live(func(world.Record) bool { return true })
			if r.IntN(2) == 0 {
				desc = fmt.Sprintf("getCreatureID(%d)", obj)
				o = call(t, emu, "_ZN6Object13getCreatureIDEv", objArg(obj))
				if got := w.st.CreatureID(obj); got != o.EAX {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
				}
			} else {
				desc = fmt.Sprintf("GetObjectPriority(%d)", obj)
				o = call(t, emu, "_Z17GetObjectPriority6Object", objArg(obj))
				if got := w.st.Priority(obj); got != o.EAXI32 {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
				}
			}
		default: // get/setAttribute nos objetos (os quirks de setAttribute com 0)
			obj := live(func(rec world.Record) bool { return rec.Type != 0 })
			if obj == world.None {
				continue
			}
			a := item.InstanceAttribute(r.IntN(int(item.NumInstanceAttributes)))
			if a == item.InstanceContent || a == item.InstanceTextString || a == item.InstanceEditor {
				a = item.InstanceAmount
			}
			if r.IntN(2) == 0 {
				v := uint32(0)
				if r.IntN(3) == 0 {
					v = uint32(r.IntN(9))
				}
				desc = fmt.Sprintf("setAttribute(%d, %d, %d)", obj, a, v)
				o = call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", objArg(obj), int32(a), v)
				w.st.SetAttribute(obj, a, v)
			} else {
				desc = fmt.Sprintf("getAttribute(%d, %d)", obj, a)
				o = call(t, emu, "_ZN6Object12getAttributeE17INSTANCEATTRIBUTE", objArg(obj), int32(a))
				if got := w.st.Attribute(obj, a); got != o.EAX {
					mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
				}
			}
		}
		kinds[desc[:min(len(desc), 9)]]++
		where := fmt.Sprintf("cenário %d op %d %s", sc, k, desc)
		if mismatch != "" {
			t.Fatalf("%s: %s", where, mismatch)
		}
		w.same(where, o)
		if k%250 == 249 {
			w.compareState(where)
			w.compareCron(where)
		}
	}
	return n
}
