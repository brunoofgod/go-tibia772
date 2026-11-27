package differential

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/housefile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Layout de THouse (824 bytes) e dos vetores do original.
const (
	houseSize          = 824
	houseVecData       = 0x350 // vector<THouse>: ponteiro dos dados
	hvecStart          = 8     // vector<T>: primeiro índice alocado
	areaSize           = 12
	areaVecData        = 0x24
	guestSize          = 60
	guestVecData       = 0x54
	houseOffName       = 2
	houseOffDesc       = 0x34
	houseOffSize       = 0x228
	houseOffRent       = 0x22c
	houseOffDepot      = 0x230
	houseOffNoAuction  = 0x234
	houseOffGuild      = 0x235
	houseOffExit       = 0x238
	houseOffCenter     = 0x244
	houseOffOwnerID    = 0x250
	houseOffOwnerName  = 0x254
	houseOffTransition = 0x274
	houseOffPaidUntil  = 0x278
	houseOffSubVec     = 0x27c
	houseOffSubCount   = 0x2d4
	houseOffGuestVec   = 0x2d8
	houseOffGuestCount = 0x330
	// TPlayer (3.560 bytes): só o que as regras de acesso leem.
	playerSize     = 3560
	playerOffID    = 0x208
	playerOffName  = 0x214
	playerOffGuild = 0x320
	playerOffRank  = 0x33f
)

const housesMapDat = `SectorXMin = 1000
SectorXMax = 1001
SectorYMin = 1000
SectorYMax = 1001
SectorZMin = 7
SectorZMax = 7
Objects = 4096
CacheSize = 32768
NewbieStart = [32097,32219,7]
VeteranStart = [32369,32241,7]
Depot = (0,"Thais",1000)
Depot = (1,"Carlin",0)
Depot = (3,"Kazordoon",-5)
`

// houseLog junta error(), print() e Log("houses", …).
type houseLog struct {
	*mapLog
	logs []string
}

func (l *houseLog) Log(file, text string) { l.logs = append(l.logs, file+": "+text) }

// fakeDirectory é o QueryManager do lado Go: guarda o que recebeu.
type fakeDirectory struct {
	got        [][]port.HouseRecord
	fail       bool
	owners     []port.HouseOwner
	failOwners bool
}

func (d *fakeDirectory) GetHouseOwners(capacity int) ([]port.HouseOwner, error) {
	if d.failOwners {
		return nil, errors.New("falha")
	}
	return d.owners[:min(len(d.owners), max(capacity, 0))], nil
}

func (d *fakeDirectory) InsertHouses(h []port.HouseRecord) error {
	d.got = append(d.got, h)
	if d.fail {
		return errors.New("falha")
	}
	return nil
}

type houseGen struct {
	r     *rand.Rand
	clean bool // sem erros de sintaxe nem IDs inválidos
}

func (g *houseGen) word() string {
	return []string{"Thais", "Carlin", "Lake", "Ab'Dendriel", "Hut", "Tower", "", "a b"}[g.r.IntN(8)]
}

// areasFile gera houseareas.dat (às vezes com um erro de sintaxe).
func (g *houseGen) areasFile(ids []uint16) string {
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, "Area = (%d, \"%s\", %d, %d)\n", id, g.word(), g.r.IntN(120), g.r.IntN(8)-1)
	}
	switch k := g.r.IntN(12); {
	case g.clean:
	case k == 0:
		b.WriteString("7 = (1, \"x\", 1, 1)\n")
	case k == 1:
		b.WriteString("Area = (1, 2, 3, 4)\n")
	case k == 2:
		b.WriteString("Area = (1, \"x\", 3, 4\n")
	}
	return b.String()
}

func (g *houseGen) point(ok bool) string {
	if !ok {
		return fmt.Sprintf("[0,%d,7]", 32000+g.r.IntN(64))
	}
	return fmt.Sprintf("[%d,%d,7]", 32000+g.r.IntN(64), 32000+g.r.IntN(64))
}

// housesFile gera houses.dat com IDs crescentes, campos dentro e fora do
// mapa e, às vezes, um erro.
func (g *houseGen) housesFile(n int, areas []uint16) string {
	var b strings.Builder
	id := 0
	bad := -1
	if g.r.IntN(2) == 0 && !g.clean {
		bad = 1 + g.r.IntN(max(n-1, 1))
	}
	ident := func(s string) string {
		if g.r.IntN(5) == 0 {
			return []string{"x", "Foo", "NAME"}[g.r.IntN(3)]
		}
		return s
	}
	lastID := 0
	for k := 0; k < n; k++ {
		id += 1 + g.r.IntN(5)
		hid := id
		if k == bad {
			switch g.r.IntN(4) {
			case 0:
				hid = 0
			case 1: // igual ao anterior
				hid = max(1, lastID)
			case 2: // menor
				hid = max(1, lastID-1-g.r.IntN(5))
			case 3:
				b.WriteString("5 ")
			}
		}
		if hid != 0 {
			lastID = hid
		}
		area := 99
		if len(areas) > 0 && (g.clean || g.r.IntN(10) != 0) {
			area = int(areas[g.r.IntN(len(areas))])
		}
		guild := []string{"true", "false", "TRUE", "yes"}[g.r.IntN(4)]
		fmt.Fprintf(&b, "ID = %d\n%s = \"%s\"\n%s = \"%s\"\n%s = %d\n%s = %d\n%s = %s\n",
			hid, ident("Name"), g.word()+" house", ident("Description"), g.word(), ident("RentOffset"), g.r.IntN(300)-100,
			ident("Area"), area, ident("GuildHouse"), guild)
		fmt.Fprintf(&b, "%s = %s\n%s = %s\n%s = {", ident("Exit"), g.point(g.clean || g.r.IntN(8) != 0),
			ident("Center"), g.point(g.clean || g.r.IntN(8) != 0), ident("Fields"))
		fields := make([]string, g.r.IntN(12))
		for i := range fields {
			x, y := 32000+g.r.IntN(64), 32000+g.r.IntN(64)
			if g.r.IntN(10) == 0 {
				x = 31900 // fora do mapa
			}
			fields[i] = fmt.Sprintf("[%d,%d,7]", x, y)
		}
		b.WriteString(strings.Join(fields, []string{", ", ",", " "}[g.r.IntN(3)]))
		if k == bad && g.r.IntN(2) == 0 {
			b.WriteString(", 17")
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// houseWorld é o mapa (para SetHouseID) mais as casas, nos dois lados.
type houseWorld struct {
	*mapWorld
	hlog *houseLog
	reg  *house.Registry
	qm   *fakeDirectory
	fs   housefile.Files
}

func newHouseWorld(t *testing.T, emu *emuclient.Client, srv string) *houseWorld {
	t.Helper()
	return newHouseWorldMap(t, emu, housesMapDat, srv)
}

func newHouseWorldMap(t *testing.T, emu *emuclient.Client, mapDat, srv string) *houseWorld {
	t.Helper()
	w := newMapWorldFromMapDat(t, emu, mapDat, srv)
	call(t, emu, "_GLOBAL__I_HouseArea")
	for _, s := range [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1000, 1001, 7}} {
		o := call(t, emu, "_Z10InitSectoriii", s[0], s[1], s[2])
		w.st.InitSector(s[0], s[1], s[2])
		w.same(fmt.Sprintf("InitSector %v", s), o)
	}
	hl := &houseLog{mapLog: w.log}
	env := w.m.scriptEnv()
	env.Log = w.log.Error
	hw := &houseWorld{mapWorld: w, hlog: hl, reg: &house.Registry{Log: hl}, qm: &fakeDirectory{}}
	hw.fs = housefile.Files{Env: env, Log: hl, Exists: func(p string) bool { _, ok := w.m.files[p]; return ok }}
	return hw
}

// sameRun compara a exceção, os logs de casas e o resto (error, print,
// arquivos).
func (w *houseWorld) sameRun(where string, err error, o emuclient.Result) {
	t := w.t
	t.Helper()
	got := ""
	if err != nil {
		got = err.Error()
		var res result.Result
		if errors.As(err, &res) { // throw RESULT: o emulador dá o número
			got = strconv.Itoa(int(res))
		}
	}
	if got != o.ThrownText() {
		t.Fatalf("%s: exceção Go %q, original %q", where, got, o.ThrownText())
	}
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, x[0][4:]+": "+x[1])
		}
	}
	if strings.Join(logs, "|") != strings.Join(w.hlog.logs, "|") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.hlog.logs, logs)
	}
	w.hlog.logs = nil
	w.same(where, o)
}

func (w *houseWorld) u32(name string) uint32 {
	v, err := w.emu.ReadGlobalU32(name)
	if err != nil {
		w.t.Fatal(err)
	}
	return v
}

func (w *houseWorld) read(addr uint32, n int) []byte {
	b, err := w.emu.Read(addr, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// element devolve o endereço do elemento i de um vector<T> do original,
// dado o conteúdo do vetor.
func element(v []byte, dataOff, size, i int) uint32 {
	start := int32(binary.LittleEndian.Uint32(v[hvecStart:]))
	return binary.LittleEndian.Uint32(v[dataOff:]) + uint32((int32(i)-start)*int32(size))
}

func (w *houseWorld) global(name string, n int) []byte {
	b, err := w.emu.ReadGlobalBytes(name, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *houseWorld) houseAddr(i int) uint32 {
	return element(w.global("House", houseVecData+4), houseVecData, houseSize, i)
}

// compareHouses confere áreas, casas e MaxHouseX/Y.
func (w *houseWorld) compareHouses(where string) {
	t := w.t
	t.Helper()
	if n := int(w.u32("HouseAreas")); n != len(w.reg.Areas) {
		t.Fatalf("%s: HouseAreas Go %d, original %d", where, len(w.reg.Areas), n)
	}
	for i, a := range w.reg.Areas {
		b := w.read(element(w.global("HouseArea", areaVecData+4), areaVecData, areaSize, i), areaSize)
		got := house.Area{ID: binary.LittleEndian.Uint16(b), SQMPrice: int32(binary.LittleEndian.Uint32(b[4:])),
			DepotNr: int32(binary.LittleEndian.Uint32(b[8:]))}
		if got != a {
			t.Fatalf("%s: área %d Go %+v, original %+v", where, i, a, got)
		}
	}
	if n := int(w.u32("Houses")); n != len(w.reg.Houses) {
		t.Fatalf("%s: Houses Go %d, original %d", where, len(w.reg.Houses), n)
	}
	if int32(w.u32("MaxHouseX")) != w.reg.MaxHouseX || int32(w.u32("MaxHouseY")) != w.reg.MaxHouseY {
		t.Fatalf("%s: MaxHouse Go %d/%d, original %d/%d", where, w.reg.MaxHouseX, w.reg.MaxHouseY,
			int32(w.u32("MaxHouseX")), int32(w.u32("MaxHouseY")))
	}
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		b := w.read(w.houseAddr(i), houseSize)
		i32 := func(o int) int32 { return int32(binary.LittleEndian.Uint32(b[o:])) }
		pt := func(o int) world.Point { return world.Point{X: i32(o), Y: i32(o + 4), Z: i32(o + 8)} }
		got := house.House{ID: binary.LittleEndian.Uint16(b), Name: cstr(b[houseOffName:houseOffDesc]),
			Description: cstr(b[houseOffDesc:houseOffSize]), Size: i32(houseOffSize), Rent: uint32(i32(houseOffRent)),
			DepotNr: i32(houseOffDepot), NoAuction: b[houseOffNoAuction] != 0, GuildHouse: b[houseOffGuild] != 0,
			Exit: pt(houseOffExit), Center: pt(houseOffCenter), OwnerID: uint32(i32(houseOffOwnerID)),
			OwnerName: cstr(b[houseOffOwnerName : houseOffOwnerName+30]), LastTransition: i32(houseOffTransition),
			PaidUntil: i32(houseOffPaidUntil)}
		want := *h
		want.Subowners, want.Guests, want.Help = nil, nil, 0
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: casa %d Go %+v, original %+v", where, i, want, got)
		}
		if int(i32(houseOffSubCount)) != len(h.Subowners) || int(i32(houseOffGuestCount)) != len(h.Guests) {
			t.Fatalf("%s: casa %d listas Go %d/%d, original %d/%d", where, i, len(h.Subowners), len(h.Guests),
				i32(houseOffSubCount), i32(houseOffGuestCount))
		}
	}
}

// compareQM confere o que cada lado mandou ao QueryManager.
func (w *houseWorld) compareQM(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	var got [][]port.HouseRecord
	for _, x := range o.Output {
		if x[0] != "qm" {
			continue
		}
		var rec struct {
			Method string
			Houses []struct {
				ID          uint16
				Name        string
				Rent        int32
				Description string
				Size        int32
				Center      [3]int32
				Town        string
				Guild       bool
			}
		}
		if err := json.Unmarshal([]byte(x[1]), &rec); err != nil {
			t.Fatalf("%s: qm %q: %v", where, x[1], err)
		}
		if rec.Method != "insertHouses" {
			continue
		}
		hs := []port.HouseRecord{}
		for _, h := range rec.Houses {
			hs = append(hs, port.HouseRecord{ID: h.ID, Name: h.Name, Rent: h.Rent, Description: h.Description, Size: h.Size,
				Center: world.Point{X: h.Center[0], Y: h.Center[1], Z: h.Center[2]}, Town: h.Town, GuildHouse: h.Guild})
		}
		got = append(got, hs)
	}
	if fmt.Sprint(got) != fmt.Sprint(w.qm.got) {
		t.Fatalf("%s: QueryManager Go %+v, original %+v", where, w.qm.got, got)
	}
	w.qm.got = nil
}

func (w *houseWorld) load(r *rand.Rand, where string) bool {
	t := w.t
	g := &houseGen{r: r}
	areaIDs := make([]uint16, r.IntN(6))
	for i := range areaIDs {
		areaIDs[i] = uint16(1 + r.IntN(20))
	}
	files := map[string]any{}
	if r.IntN(10) != 0 {
		a := g.areasFile(areaIDs)
		w.m.files["/d/houseareas.dat"] = []byte(a)
		files["/d/houseareas.dat"] = hex.EncodeToString([]byte(a))
	}
	if r.IntN(10) != 0 {
		h := g.housesFile(r.IntN(8), areaIDs)
		w.m.files["/d/houses.dat"] = []byte(h)
		files["/d/houses.dat"] = hex.EncodeToString([]byte(h))
	}
	if err := w.emu.OS(map[string]any{"files": files}); err != nil {
		t.Fatal(err)
	}
	w.qm.fail = r.IntN(5) == 0
	res := 0
	if w.qm.fail {
		res = 1
	}
	if err := w.emu.QMSet(map[string]int{"insertHouses": res}); err != nil {
		t.Fatal(err)
	}
	err := housefile.LoadAreas(w.fs, "/d", w.reg)
	w.sameRun(where+" LoadHouseAreas", err, call(t, w.emu, "_Z14LoadHouseAreasv"))
	w.compareHouses(where + " LoadHouseAreas")
	if err != nil {
		return false
	}
	err = housefile.LoadHouses(w.fs, "/d", w.reg, w.st, w.qm)
	o := call(t, w.emu, "_Z10LoadHousesv")
	w.sameRun(where+" LoadHouses", err, o)
	w.compareQM(where+" LoadHouses", o)
	w.compareHouses(where + " LoadHouses")
	w.compareSlots(where + " LoadHouses")
	return err == nil
}

// visitor cria um jogador nos dois lados (nil às vezes).
func (w *houseWorld) visitor(r *rand.Rand) (*house.Visitor, uint32) {
	if r.IntN(12) == 0 {
		return nil, 0
	}
	v := &house.Visitor{ID: uint32(1 + r.IntN(6)), Name: []string{"Bubble", "Eternal Oblivion", "Cip", "bubble"}[r.IntN(4)],
		Guild: []string{"", "Red Rose", "Knights"}[r.IntN(3)], Rank: []string{"", "Leader", "Member"}[r.IntN(3)]}
	b := make([]byte, playerSize)
	binary.LittleEndian.PutUint32(b[playerOffID:], v.ID)
	copy(b[playerOffName:], v.Name)
	copy(b[playerOffGuild:], v.Guild)
	copy(b[playerOffRank:], v.Rank)
	addr, err := w.emu.Alloc(len(b), b)
	if err != nil {
		w.t.Fatal(err)
	}
	return v, addr
}

func houseRule(r *rand.Rand) string {
	rules := []string{"Bubble", "bubble", "Bub*", "*", "Cip", "?ip", "Eternal*", "@Red Rose", "Leader@Red Rose",
		"*@Knights", "@*", "Member@*", "", "nobody", "B*e"}
	s := rules[r.IntN(len(rules))]
	if r.IntN(4) == 0 {
		s = "!" + s
	}
	return s
}

// setLists dá dono, listas e LastTransition aleatórios a uma casa, nos
// dois lados (no original, escrevendo na memória).
func (w *houseWorld) setLists(r *rand.Rand, i int) {
	t := w.t
	h := &w.reg.Houses[i]
	addr := w.houseAddr(i)
	h.OwnerID = uint32(r.IntN(7))
	h.OwnerName = []string{"", "Bubble", "Cip"}[r.IntN(3)]
	h.LastTransition = int32(r.IntN(100))
	h.Subowners = make([]string, r.IntN(6))
	h.Guests = make([]string, r.IntN(11))
	for k := range h.Subowners {
		h.Subowners[k] = houseRule(r)
	}
	for k := range h.Guests {
		h.Guests[k] = houseRule(r)
	}
	put := func(o int, b []byte) {
		if err := w.emu.Write(addr+uint32(o), b); err != nil {
			t.Fatal(err)
		}
	}
	put(houseOffOwnerID, le32(int32(h.OwnerID)))
	name := make([]byte, 30)
	copy(name, h.OwnerName)
	put(houseOffOwnerName, name)
	put(houseOffTransition, le32(h.LastTransition))
	put(houseOffSubCount, le32(int32(len(h.Subowners))))
	put(houseOffGuestCount, le32(int32(len(h.Guests))))
	for _, l := range []struct {
		off   int
		names []string
	}{{houseOffSubVec, h.Subowners}, {houseOffGuestVec, h.Guests}} {
		for k, s := range l.names {
			b := make([]byte, guestSize)
			copy(b, s)
			if err := w.emu.Write(element(w.read(addr+uint32(l.off), guestVecData+4), guestVecData, guestSize, k), b); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (w *houseWorld) queries(r *rand.Rand, where string, n int) {
	t := w.t
	for i := range w.reg.Houses {
		w.setLists(r, i)
	}
	randID := func() uint16 {
		if len(w.reg.Houses) > 0 && r.IntN(4) != 0 {
			return w.reg.Houses[r.IntN(len(w.reg.Houses))].ID
		}
		return uint16(r.IntN(40))
	}
	for k := 0; k < n; k++ {
		id := randID()
		since := int32(r.IntN(120))
		if h := w.reg.House(id); h != nil && r.IntN(3) == 0 {
			since = h.LastTransition // o limite exato
		}
		w.log.errors = nil
		var desc, mismatch string
		var o emuclient.Result
		boolOf := func(b bool) int64 {
			if b {
				return 1
			}
			return 0
		}
		switch r.IntN(10) {
		case 0:
			desc = fmt.Sprintf("GetHouseArea(%d)", id%25)
			a := w.reg.Area(id % 25)
			o = call(t, w.emu, "_Z12GetHouseAreat", int(id%25))
			if (a == nil) != (o.EAX == 0) || (a != nil && binary.LittleEndian.Uint16(w.read(o.EAX, 2)) != a.ID) {
				mismatch = fmt.Sprintf("Go %+v, original %#x", a, o.EAX)
			}
		case 1:
			desc = fmt.Sprintf("GetHouse(%d)", id)
			h := w.reg.House(id)
			o = call(t, w.emu, "_Z8GetHouset", int(id))
			if (h == nil) != (o.EAX == 0) || (h != nil && binary.LittleEndian.Uint16(w.read(o.EAX, 2)) != h.ID) {
				mismatch = fmt.Sprintf("Go %v, original %#x", h != nil, o.EAX)
			}
		case 2:
			rule := houseRule(r)
			v, pl := w.visitor(r)
			desc = fmt.Sprintf("CheckAccessRight(%q, %+v)", rule, v)
			got := house.CheckAccessRight(rule, v, w.hlog)
			o = call(t, w.emu, "_Z16CheckAccessRightPcP7TPlayer", emuclient.Str(rule), pl)
			if int64(got) != int64(o.EAXI32) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
			}
		case 3, 4, 5, 6:
			v, pl := w.visitor(r)
			fns := []struct {
				name string
				run  func() bool
				sym  string
				args []any
			}{
				{"IsOwner", func() bool { return w.reg.IsOwner(id, v) }, "_Z7IsOwnertP7TPlayer", []any{int(id), pl}},
				{"IsSubowner", func() bool { return w.reg.IsSubowner(id, v, since) }, "_Z10IsSubownertP7TPlayeri", []any{int(id), pl, since}},
				{"IsGuest", func() bool { return w.reg.IsGuest(id, v, since) }, "_Z7IsGuesttP7TPlayeri", []any{int(id), pl, since}},
				{"IsInvited", func() bool { return w.reg.IsInvited(id, v, since) }, "_Z9IsInvitedtP7TPlayeri", []any{int(id), pl, since}},
			}
			f := fns[r.IntN(len(fns))]
			desc = fmt.Sprintf("%s(%d, %+v, %d)", f.name, id, v, since)
			got := f.run()
			o = call(t, w.emu, f.sym, f.args...)
			if boolOf(got) != int64(o.EAX&0xff) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX&0xff)
			}
		case 7, 8:
			owner := r.IntN(2) == 0
			sym, fn := "_Z12GetHouseNamet", w.reg.Name
			if owner {
				sym, fn = "_Z13GetHouseOwnert", w.reg.OwnerName
			}
			desc = fmt.Sprintf("%s(%d)", sym, id)
			s, ok := fn(id)
			var err error
			o, err = w.emu.CallString(sym, int(id))
			if err != nil {
				t.Fatal(err)
			}
			if ok != (o.RetStr != nil) || (ok && s != *o.RetStr) {
				mismatch = fmt.Sprintf("Go %q/%v, original %v", s, ok, o.RetStr)
			}
		default:
			desc = fmt.Sprintf("GetExitPosition(%d)", id)
			p, ok := w.reg.ExitPosition(id)
			o = call(t, w.emu, "_Z15GetExitPositiontRiS_S_", int(id), emuclient.OutInit("i32", 7), emuclient.OutInit("i32", 7), emuclient.OutInit("i32", 7))
			want := [3]int64{7, 7, 7}
			if ok {
				want = [3]int64{int64(p.X), int64(p.Y), int64(p.Z)}
			}
			if got := [3]int64{o.OutInt(0), o.OutInt(1), o.OutInt(2)}; got != want {
				mismatch = fmt.Sprintf("Go %v, original %v", want, got)
			}
		}
		if mismatch != "" {
			t.Fatalf("%s op %d %s: %s", where, k, desc, mismatch)
		}
		w.sameRun(fmt.Sprintf("%s op %d %s", where, k, desc), nil, o)
	}
}

func TestHousesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	emu.MaxInstructions = 2_000_000_000
	defer func() { emu.MaxInstructions = 0 }()
	r := rand.New(rand.NewPCG(91, 92))
	cases, opsPer := 60, 300
	if testing.Short() {
		cases, opsPer = 20, 80
	}
	loaded, ops := 0, 0
	for sc := 0; sc < cases; sc++ {
		w := newHouseWorld(t, emu, mapObjectsSrv)
		where := fmt.Sprintf("caso %d", sc)
		for k := 0; k < 1+r.IntN(2); k++ { // a segunda leitura acrescenta áreas
			if !w.load(r, fmt.Sprintf("%s leitura %d", where, k)) {
				break
			}
			loaded++
		}
		w.queries(r, where, opsPer)
		ops += opsPer
	}
	t.Logf("%d leituras completas, %d consultas", loaded, ops)
}
