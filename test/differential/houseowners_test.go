package differential

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/housefile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Camas e portas com nome, com e sem texto.
var housesSrv = mapObjectsSrv + `TypeID = 116
Name = "a bed"
Flags = {Bed, Text, Unmove}
TypeID = 117
Name = "a mat"
Flags = {Bed, Unmove}
TypeID = 118
Name = "a door"
Flags = {NameDoor, Text, Unmove}
TypeID = 119
Name = "a gate"
Flags = {NameDoor, Unmove}
`

const (
	bedType, matType, doorType, gateType = 116, 117, 118, 119
	ownersNow                            = 1147953600 // relógio do emulador
)

// houseCalls guarda as chamadas do Go às portas e aos módulos não
// portados, no formato do stream "call" do emulador.
type houseCalls struct {
	calls   []string
	bedCode int32
}

func (c *houseCalls) UseBed(bed world.Object) error {
	c.calls = append(c.calls, fmt.Sprintf("UseObjects 0 %d %d", bed, bed))
	if c.bedCode != 0 {
		return result.Result(c.bedCode)
	}
	return nil
}

func emuCalls(t *testing.T, o emuclient.Result) []string {
	t.Helper()
	var out []string
	for _, x := range o.Output {
		if x[0] != "call" {
			continue
		}
		var c struct {
			Fn               string
			House, Creature  int
			Obj1, Obj2       uint32
			Obj, Attr, Value uint32
		}
		if err := json.Unmarshal([]byte(x[1]), &c); err != nil {
			t.Fatal(err)
		}
		switch c.Fn {
		case "KickGuests":
			out = append(out, fmt.Sprintf("KickGuests %d", c.House))
		case "UseObjects":
			out = append(out, fmt.Sprintf("UseObjects %d %d %d", c.Creature, c.Obj1, c.Obj2))
		case "Change":
			out = append(out, fmt.Sprintf("Change %d %d %d", c.Obj, c.Attr, c.Value))
		}
	}
	return out
}

// exceptionNumber: o %d sem argumento do erro de cama (lixo da pilha no
// original, o código no Go) não é comparado.
var exceptionNumber = regexp.MustCompile(`LoadOwners: Exception -?\d+ beim`)

type ownersWorld struct {
	*houseWorld
	calls     *houseCalls
	doors     []world.Object
	doorHouse map[world.Object]uint16
}

func (w *ownersWorld) sameCalls(where string, o emuclient.Result) {
	w.t.Helper()
	if got := emuCalls(w.t, o); strings.Join(got, "|") != strings.Join(w.calls.calls, "|") {
		w.t.Fatalf("%s: chamadas Go %q, original %q", where, w.calls.calls, got)
	}
	w.calls.calls = nil
}

// sameRunNormalized é sameRun com o número do erro de cama trocado.
func (w *ownersWorld) sameRunNormalized(where string, err error, o emuclient.Result) {
	for i := range o.Output {
		if o.Output[i][0] == "error" {
			o.Output[i][1] = exceptionNumber.ReplaceAllString(o.Output[i][1], "LoadOwners: Exception N beim")
		}
	}
	for i := range w.log.errors {
		w.log.errors[i] = exceptionNumber.ReplaceAllString(w.log.errors[i], "LoadOwners: Exception N beim")
	}
	w.sameRun(where, err, o)
}

// compareLists confere o conteúdo das listas de cada casa.
func (w *ownersWorld) compareLists(where string) {
	t := w.t
	t.Helper()
	w.compareHouses(where)
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		addr := w.houseAddr(i)
		for _, l := range []struct {
			off   int
			rules []string
		}{{houseOffSubVec, h.Subowners}, {houseOffGuestVec, h.Guests}} {
			vec := w.read(addr+uint32(l.off), guestVecData+4)
			for k, s := range l.rules {
				if got := cstr(w.read(element(vec, guestVecData, guestSize, k), guestSize)); got != s {
					t.Fatalf("%s: casa %d lista %#x[%d] Go %q, original %q", where, h.ID, l.off, k, s, got)
				}
			}
		}
		if got := cstr(w.read(addr+houseOffOwnerName, 30)); got != h.OwnerName {
			t.Fatalf("%s: casa %d dono Go %q, original %q", where, h.ID, h.OwnerName, got)
		}
	}
	if v := int32(w.u32("PaymentExtension")); v != w.reg.PaymentExtension {
		t.Fatalf("%s: PaymentExtension Go %d, original %d", where, w.reg.PaymentExtension, v)
	}
}

func newOwnersWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ownersWorld {
	t.Helper()
	return newOwnersWorldMap(t, emu, r, housesMapDat, housesSrv)
}

func newOwnersWorldMap(t *testing.T, emu *emuclient.Client, r *rand.Rand, mapDat, srv string) *ownersWorld {
	t.Helper()
	hw := newHouseWorldMap(t, emu, mapDat, srv)
	for _, fn := range []string{"_Z10KickGuestst", "_Z10CheckRightm5RIGHT", "_Z10UseObjectsm6ObjectS_",
		"_Z6Change6Object17INSTANCEATTRIBUTEm"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w := &ownersWorld{houseWorld: hw, calls: &houseCalls{}, doorHouse: map[world.Object]uint16{}}
	w.reg.KickGuests = func(id uint16) { w.calls.calls = append(w.calls.calls, fmt.Sprintf("KickGuests %d", id)) }
	w.reg.Change = func(obj world.Object, a item.InstanceAttribute, v uint32) {
		w.calls.calls = append(w.calls.calls, fmt.Sprintf("Change %d %d %d", obj, a, v))
	}
	// Áreas e casas sem erro, para haver casas.
	g := &houseGen{r: r, clean: true}
	areas := []uint16{uint16(1 + r.IntN(5)), uint16(6 + r.IntN(5))}
	files := map[string]string{"/d/houseareas.dat": g.areasFile(areas), "/d/houses.dat": g.housesFile(2+r.IntN(5), areas)}
	hexFiles := map[string]any{}
	for k, v := range files {
		w.m.files[k] = []byte(v)
		hexFiles[k] = hex.EncodeToString([]byte(v))
	}
	if err := emu.OS(map[string]any{"files": hexFiles}); err != nil {
		t.Fatal(err)
	}
	if err := emu.QMSet(map[string]int{}); err != nil {
		t.Fatal(err)
	}
	err := housefile.LoadAreas(w.fs, "/d", w.reg)
	w.sameRun("LoadHouseAreas", err, call(t, emu, "_Z14LoadHouseAreasv"))
	err = housefile.LoadHouses(w.fs, "/d", w.reg, w.st, w.qm)
	o := call(t, emu, "_Z10LoadHousesv")
	w.sameRun("LoadHouses", err, o)
	w.qm.got = nil
	if err != nil {
		t.Fatalf("LoadHouses: %v", err)
	}
	return w
}

func (w *ownersWorld) objArg(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

// place põe um objeto do tipo tp no campo x/y/z nos dois lados.
func (w *ownersWorld) place(x, y, z int32, tp int32) world.Object {
	t := w.t
	con := w.st.MapContainer(x, y, z)
	o := call(t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, z)
	w.same("GetMapContainer", o)
	if con == world.None {
		return world.None
	}
	obj := w.st.Append(con, w.cat.Type(tp))
	o = call(t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	return obj
}

// setText dá ao objeto um texto dinâmico novo (0 = sem texto).
func (w *ownersWorld) setText(obj world.Object, text string, none bool) {
	t := w.t
	var n uint32
	if !none {
		n = w.st.AddText(text)
		o := call(t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(text))
		if o.EAX != n {
			t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
		}
		w.same("AddDynamicString", o)
	}
	w.st.SetAttribute(obj, item.InstanceTextString, n)
	w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(obj), int32(item.InstanceTextString), n))
}

// houseField sorteia um campo perto de uma casa; com inside, de
// preferência um campo da própria casa (sem efeito no original: só lê o
// estado do Go).
func (w *ownersWorld) houseField(r *rand.Rand, inside bool) (int32, int32, int32) {
	for try := 0; ; try++ {
		h := w.reg.Houses[r.IntN(len(w.reg.Houses))]
		x := h.Center.X - w.reg.MaxHouseX + int32(r.IntN(int(2*w.reg.MaxHouseX+1)))
		y := h.Center.Y - w.reg.MaxHouseY + int32(r.IntN(int(2*w.reg.MaxHouseY+1)))
		if !inside || try > 50 || w.fieldHouse(x, y, 7) != 0 {
			return x, y, 7
		}
	}
}

// fieldHouse lê a casa do campo direto do estado (sem log nem TimeStamp).
func (w *ownersWorld) fieldHouse(x, y, z int32) uint16 {
	if !w.st.IsOnMap(x, y, z) {
		return 0
	}
	sec := w.st.Sector(x/32, y/32, z)
	if sec == nil {
		return 0
	}
	rec, ok := w.peek(sec.MapCon[x%32][y%32])
	if !ok {
		return 0
	}
	return uint16(rec.Attributes[3] >> 16)
}

func doorText(r *rand.Rand) string {
	var b strings.Builder
	if r.IntN(3) == 0 {
		b.WriteString("# lista\n")
	}
	for n := r.IntN(4); n > 0; n-- {
		b.WriteString(houseRule(r))
		b.WriteString([]string{"\n", "\n\n", "\n"}[r.IntN(3)])
	}
	if r.IntN(3) == 0 {
		b.WriteString(houseRule(r)) // sem \n no fim
	}
	return b.String()
}

func (w *ownersWorld) furnish(r *rand.Rand) {
	for n := 3 + r.IntN(8); n > 0; n-- {
		tp := []int32{bedType, bedType, matType, doorType, doorType, gateType, gateType, 102, 105}[r.IntN(9)]
		x, y, z := w.houseField(r, tp == doorType || tp == gateType || tp == 105 || r.IntN(2) == 0)
		obj := w.place(x, y, z, tp)
		if obj == world.None {
			continue
		}
		switch tp {
		case bedType:
			w.setText(obj, "Bubble", r.IntN(3) == 0)
		case doorType, 105:
			w.setText(obj, doorText(r), r.IntN(3) == 0)
			w.doors = append(w.doors, obj)
			w.doorHouse[obj] = w.fieldHouse(x, y, z)
		case gateType:
			w.doors = append(w.doors, obj)
			w.doorHouse[obj] = w.fieldHouse(x, y, z)
		}
	}
}

// ownersFile gera owners.dat (às vezes com um erro).
func (w *ownersWorld) ownersFile(r *rand.Rand) string {
	var b strings.Builder
	if r.IntN(2) == 0 {
		ext := ownersNow - 50 + r.IntN(100)
		if r.IntN(3) == 0 {
			ext = ownersNow // o limite exato
		}
		fmt.Fprintf(&b, "Extension = %d\n", ext)
	}
	if r.IntN(2) == 0 {
		b.WriteString("ClearBeds\n")
	}
	ident := func(s string) string {
		if r.IntN(6) == 0 {
			return "x"
		}
		return s
	}
	list := func() string {
		rules := make([]string, r.IntN(4))
		for i := range rules {
			rules[i] = fmt.Sprintf("%q", houseRule(r))
		}
		return "{" + strings.Join(rules, []string{",", ", "}[r.IntN(2)]) + "}"
	}
	for _, h := range w.reg.Houses {
		if r.IntN(4) == 0 {
			continue
		}
		if r.IntN(8) == 0 {
			b.WriteString("ClearGuests\n")
		}
		fmt.Fprintf(&b, "ID = %d\n%s = %d\n%s = %d\n%s = %d\n%s = %s\n%s = %s\n", h.ID, ident("Owner"), r.IntN(7),
			ident("LastTransition"), r.IntN(100), ident("PaidUntil"), ownersNow+r.IntN(1000), ident("Guests"), list(),
			ident("Subowners"), list())
	}
	switch r.IntN(15) {
	case 0:
		b.WriteString("ID = 999\n")
	case 1:
		b.WriteString("Bogus = 1\n")
	case 2:
		b.WriteString("7\n")
	}
	return b.String()
}

func (w *ownersWorld) loadOwners(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(10) != 0 {
		f := w.ownersFile(r)
		w.m.files["/d/owners.dat"] = []byte(f)
		if err := w.emu.OS(map[string]any{"files": map[string]any{"/d/owners.dat": hex.EncodeToString([]byte(f))}}); err != nil {
			t.Fatal(err)
		}
	}
	rows := [][]any{}
	w.qm.owners = nil
	for _, h := range w.reg.Houses {
		if r.IntN(3) != 0 {
			name := []string{"Bubble", "Cip", "Eternal Oblivion"}[r.IntN(3)]
			rows = append(rows, []any{h.ID, 1 + r.IntN(6), name, ownersNow})
			w.qm.owners = append(w.qm.owners, port.HouseOwner{HouseID: h.ID, OwnerName: name})
		}
	}
	if r.IntN(5) == 0 {
		rows = append(rows, []any{998, 1, "Ghost", 0})
		w.qm.owners = append(w.qm.owners, port.HouseOwner{HouseID: 998, OwnerName: "Ghost"})
	}
	w.qm.failOwners = r.IntN(12) == 0
	w.calls.bedCode = 0
	if r.IntN(4) == 0 {
		w.calls.bedCode = 5
	}
	res := map[string]int{"UseObjects": int(w.calls.bedCode)}
	if w.qm.failOwners {
		res["getHouseOwners"] = 1
	}
	if err := w.emu.QMSet(res); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.QMData(map[string]any{"getHouseOwners": rows}); err != nil {
		t.Fatal(err)
	}
	err := housefile.LoadOwners(w.fs, "/d", w.reg, w.st, w.qm, w.calls)
	o := call(t, w.emu, "_Z10LoadOwnersv")
	w.sameRunNormalized(where+" LoadOwners", err, o)
	w.sameCalls(where+" LoadOwners", o)
	w.compareLists(where + " LoadOwners")
	w.compareSlots(where + " LoadOwners")
}

// editText gera o texto de uma lista editada no cliente.
func editText(r *rand.Rand) string {
	var b strings.Builder
	if r.IntN(2) == 0 {
		b.WriteString("# Subowners of x\n")
	}
	for n := r.IntN(14); n > 0; n-- {
		s := houseRule(r)
		if r.IntN(8) == 0 {
			s = strings.Repeat("abcdefghij", 7) // mais de 59 bytes
		}
		b.WriteString(s)
		b.WriteString([]string{"\n", "\n\n"}[r.IntN(2)])
	}
	if r.IntN(6) == 0 {
		b.WriteString(strings.Repeat("G\n", 105)) // mais que o limite
	}
	return b.String()
}

func (w *ownersWorld) ops(r *rand.Rand, where string, n int) {
	t := w.t
	for k := 0; k < n; k++ {
		h := w.reg.Houses[r.IntN(len(w.reg.Houses))]
		door := world.Object(0)
		if len(w.doors) > 0 && r.IntN(12) != 0 {
			door = w.doors[r.IntN(len(w.doors))]
			for i := range w.reg.Houses { // o dono certo, para as operações de porta
				if w.reg.Houses[i].ID == w.doorHouse[door] {
					h = w.reg.Houses[i]
				}
			}
		}
		id := h.ID
		if r.IntN(10) == 0 {
			id = 997
		}
		v, pl := w.visitor(r)
		if v != nil && r.IntN(2) == 0 {
			v.ID = h.OwnerID // o dono
		}
		if v != nil {
			v.Premium = r.IntN(3) != 0
			b := le32(int32(v.ID))
			if err := w.emu.Write(pl+playerOffID, b); err != nil {
				t.Fatal(err)
			}
			premium := 0
			if v.Premium {
				premium = 1
			}
			if err := w.emu.QMSet(map[string]int{"CheckRight": premium}); err != nil {
				t.Fatal(err)
			}
		}
		var desc string
		var o emuclient.Result
		var err error
		var got string
		out := 0 // índice do buffer de saída (Bytes também conta)
		switch r.IntN(7) {
		case 0:
			desc = fmt.Sprintf("ShowSubownerList(%d, %+v)", id, v)
			got, err = w.reg.ShowSubownerList(id, v)
			o = call(t, w.emu, "_Z16ShowSubownerListtP7TPlayerPc", int(id), pl, emuclient.Buf(8192))
		case 1:
			desc = fmt.Sprintf("ShowGuestList(%d, %+v)", id, v)
			got, err = w.reg.ShowGuestList(id, v)
			o = call(t, w.emu, "_Z13ShowGuestListtP7TPlayerPc", int(id), pl, emuclient.Buf(8192))
		case 2, 3:
			s := editText(r)
			guests := r.IntN(2) == 0
			sym, fn := "_Z15ChangeSubownerstP7TPlayerPc", w.reg.ChangeSubowners
			if guests {
				sym, fn = "_Z12ChangeGueststP7TPlayerPc", w.reg.ChangeGuests
			}
			desc = fmt.Sprintf("%s(%d, %+v, %q)", sym, id, v, s)
			err = fn(id, v, s)
			o = call(t, w.emu, sym, int(id), pl, emuclient.Bytes([]byte(s+"\x00\x00\x00")))
		case 4:
			desc = fmt.Sprintf("MayOpenDoor(%d, %+v)", door, v)
			ok := w.reg.MayOpenDoor(w.st, door, v)
			o = call(t, w.emu, "_Z11MayOpenDoor6ObjectP7TPlayer", w.objArg(door), pl)
			if (o.EAX&0xff != 0) != ok {
				t.Fatalf("%s: Go %v, original %d", desc, ok, o.EAX&0xff)
			}
		case 5:
			desc = fmt.Sprintf("ShowNameDoor(%d, %+v)", door, v)
			got, err = w.reg.ShowNameDoor(w.st, door, v)
			o = call(t, w.emu, "_Z12ShowNameDoor6ObjectP7TPlayerPc", w.objArg(door), pl, emuclient.Buf(8192))
			out = 1
		default:
			s := doorText(r)
			desc = fmt.Sprintf("ChangeNameDoor(%d, %+v, %q)", door, v, s)
			err = w.reg.ChangeNameDoor(w.st, door, v, s)
			o = call(t, w.emu, "_Z14ChangeNameDoor6ObjectP7TPlayerPc", w.objArg(door), pl, emuclient.Str(s))
		}
		where := fmt.Sprintf("%s op %d %s", where, k, desc)
		if strings.HasPrefix(desc, "Show") && err == nil && o.Thrown == nil {
			if g := cstr(o.OutBytes(out)); g != got {
				t.Fatalf("%s: texto Go %q, original %q", where, got, g)
			}
		}
		w.sameRun(where, err, o)
		changes := w.calls.calls
		w.sameCalls(where, o)
		// O Change real grava o atributo; os stubs só registram.
		for _, c := range changes {
			var obj, a, v uint32
			if _, e := fmt.Sscanf(c, "Change %d %d %d", &obj, &a, &v); e == nil {
				w.st.SetAttribute(world.Object(obj), item.InstanceAttribute(a), v)
				w.same(where+" setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
					w.objArg(world.Object(obj)), int32(a), v))
			}
		}
		if k%20 == 19 {
			w.compareLists(where)
		}
	}
	w.compareLists(where + " fim")
}

// compareStrings limpa os textos apagados nos dois lados e confere o
// número que o próximo texto recebe.
func (w *ownersWorld) compareStrings(where string) {
	t := w.t
	for _, err := range w.strs.Cleanup() {
		w.log.Error(err.Error())
	}
	w.same(where+" CleanupDynamicStrings", call(t, w.emu, "_Z21CleanupDynamicStringsv"))
	for k := 0; k < 3; k++ {
		n := w.st.AddText("probe")
		o := call(t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str("probe"))
		if o.EAX != n {
			t.Fatalf("%s: texto novo Go %d, original %d", where, n, o.EAX)
		}
		w.same(where+" AddDynamicString", o)
	}
}

func (w *ownersWorld) save(r *rand.Rand, where string) {
	t := w.t
	fail := r.IntN(5) == 0
	w.m.createFail = fail
	if err := w.emu.OS(map[string]any{"fopen_fail_write": fail}); err != nil {
		t.Fatal(err)
	}
	if r.IntN(2) == 0 {
		err := housefile.SaveOwners(w.fs, "/d", w.reg, ownersNow)
		w.sameRun(where+" SaveOwners", err, call(t, w.emu, "_Z10SaveOwnersv"))
	} else {
		housefile.ExitHouses(w.fs, "/d", w.reg, ownersNow)
		w.sameRun(where+" ExitHouses", nil, call(t, w.emu, "_Z10ExitHousesv"))
	}
	w.m.createFail = false
	if err := w.emu.OS(map[string]any{"fopen_fail_write": false}); err != nil {
		t.Fatal(err)
	}
}

func TestHouseOwnersAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	emu.MaxInstructions = 2_000_000_000
	defer func() { emu.MaxInstructions = 0 }()
	r := rand.New(rand.NewPCG(93, 94))
	cases, opsPer := 50, 200
	if testing.Short() {
		cases, opsPer = 25, 60
	}
	ops := 0
	for sc := 0; sc < cases; sc++ {
		w := newOwnersWorld(t, emu, r)
		where := fmt.Sprintf("caso %d", sc)
		w.furnish(r)
		w.loadOwners(r, where)
		w.ops(r, where, opsPer)
		w.compareStrings(where)
		ops += opsPer
		w.save(r, where)
	}
	t.Logf("%d casos, %d operações", cases, ops)
}
