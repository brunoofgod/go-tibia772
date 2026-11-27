package differential

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/characterfile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Layout de TPlayerData (7.628 bytes), conferido no DWARF.
const (
	pdSize          = 7628
	pdRace          = 16
	pdOrigOutfit    = 20
	pdCurOutfit     = 28
	pdLastLogin     = 36
	pdLastLogout    = 40
	pdStart         = 44
	pdPos           = 56
	pdProfession    = 68
	pdPKEnd         = 72
	pdSkills        = 76 // 14 arrays de 25 int, um a cada 100 bytes
	pdSpells        = 1476
	pdQuests        = 1732
	pdMurders       = 3732
	pdInventory     = 3812
	pdInventorySize = 3816
	pdDepot         = 3820
	pdDepotSize     = 3856
	pdName          = 3900
	usrNow          = 1147953600 // relógio do emulador
)

// decodePlayerData lê os campos do arquivo .usr de uma TPlayerData.
func decodePlayerData(t *testing.T, emu *emuclient.Client, addr uint32) player.Data {
	t.Helper()
	b, err := emu.Read(addr, pdSize)
	if err != nil {
		t.Fatal(err)
	}
	return decodePlayerDataBytes(t, emu, b)
}

// decodePlayerDataBytes é decodePlayerData sobre os bytes já lidos (o
// inventário e os depots ainda vêm do emulador).
func decodePlayerDataBytes(t *testing.T, emu *emuclient.Client, b []byte) player.Data {
	t.Helper()
	i32 := func(o int) int32 { return int32(binary.LittleEndian.Uint32(b[o:])) }
	outfit := func(o int) player.Outfit {
		out := player.Outfit{ID: i32(o)}
		if out.ID == 0 {
			out.ObjectType = binary.LittleEndian.Uint16(b[o+4:])
		} else {
			copy(out.Colors[:], b[o+4:o+8])
		}
		return out
	}
	pt := func(o int) world.Point { return world.Point{X: i32(o), Y: i32(o + 4), Z: i32(o + 8)} }
	blob := func(p uint32, n int32) []byte {
		if p == 0 {
			return nil
		}
		raw, err := emu.Read(p, int(n))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	d := player.Data{CharacterID: uint32(i32(0)), Race: i32(pdRace), OriginalOutfit: outfit(pdOrigOutfit),
		CurrentOutfit: outfit(pdCurOutfit), LastLoginTime: i32(pdLastLogin), LastLogoutTime: i32(pdLastLogout),
		Start: pt(pdStart), Position: pt(pdPos), Profession: i32(pdProfession), PlayerkillerEnd: i32(pdPKEnd),
		Name: cstr(b[pdName : pdName+30])}
	for k := range d.Skills {
		s := &d.Skills[k]
		for f, p := range []*int32{&s.Actual, &s.Maximum, &s.Minimum, &s.DeltaAct, &s.MagicDeltaAct, &s.Cycle,
			&s.MaxCycle, &s.Count, &s.MaxCount, &s.AddLevel, &s.Experience, &s.FactorPercent, &s.NextLevel, &s.Delta} {
			*p = i32(pdSkills + 100*f + 4*k)
		}
	}
	for k := range d.SpellList {
		d.SpellList[k] = b[pdSpells+k] != 0
	}
	for k := range d.QuestValues {
		d.QuestValues[k] = i32(pdQuests + 4*k)
	}
	for k := range d.MurderTimestamps {
		d.MurderTimestamps[k] = i32(pdMurders + 4*k)
	}
	d.Inventory = blob(uint32(i32(pdInventory)), i32(pdInventorySize))
	for k := range d.Depots {
		d.Depots[k] = blob(uint32(i32(pdDepot+4*k)), i32(pdDepotSize+4*k))
	}
	return d
}

// encodePlayerData escreve d numa TPlayerData nova (sem inventário).
func encodePlayerData(d *player.Data) []byte {
	b := make([]byte, pdSize)
	put := func(o int, v int32) { binary.LittleEndian.PutUint32(b[o:], uint32(v)) }
	put(0, int32(d.CharacterID))
	put(pdRace, d.Race)
	for _, o := range []struct {
		off int
		v   player.Outfit
	}{{pdOrigOutfit, d.OriginalOutfit}, {pdCurOutfit, d.CurrentOutfit}} {
		put(o.off, o.v.ID)
		if o.v.ID == 0 {
			binary.LittleEndian.PutUint16(b[o.off+4:], o.v.ObjectType)
		} else {
			copy(b[o.off+4:], o.v.Colors[:])
		}
	}
	put(pdLastLogin, d.LastLoginTime)
	put(pdLastLogout, d.LastLogoutTime)
	put(pdProfession, d.Profession)
	put(pdPKEnd, d.PlayerkillerEnd)
	copy(b[pdName:pdName+29], d.Name)
	for k := range d.Skills {
		s := &d.Skills[k]
		for f, v := range []int32{s.Actual, s.Maximum, s.Minimum, s.DeltaAct, s.MagicDeltaAct, s.Cycle,
			s.MaxCycle, s.Count, s.MaxCount, s.AddLevel, s.Experience, s.FactorPercent, s.NextLevel, s.Delta} {
			put(pdSkills+100*f+4*k, v)
		}
	}
	for k, v := range d.QuestValues {
		put(pdQuests+4*k, v)
	}
	for k, v := range d.MurderTimestamps {
		put(pdMurders+4*k, v)
	}
	return b
}

type usrGen struct {
	r   *rand.Rand
	g   *sectorGen
	bad string
}

func (u *usrGen) ident(s string) string {
	if u.r.IntN(8) == 0 {
		return []string{"X", "foo", "NAME"}[u.r.IntN(3)]
	}
	return s
}

func (u *usrGen) outfit() string {
	if u.r.IntN(3) == 0 {
		return fmt.Sprintf("(0,%d)", u.r.IntN(4000))
	}
	cols := make([]string, 4)
	for i := range cols {
		cols[i] = fmt.Sprint(u.r.IntN(133))
	}
	if u.r.IntN(8) == 0 {
		cols = cols[:2] // sequência curta
	}
	return fmt.Sprintf("(%d,%s)", 1+u.r.IntN(140), strings.Join(cols, "-"))
}

func (u *usrGen) point() string {
	return fmt.Sprintf("[%d,%d,%d]", 32000+u.r.IntN(500), 32000+u.r.IntN(500), u.r.IntN(16))
}

func (u *usrGen) num() int {
	if u.r.IntN(6) == 0 {
		return int(u.r.Int32()) - 1<<30
	}
	return u.r.IntN(5000)
}

// file gera um .usr (às vezes com um erro em algum ponto).
func (u *usrGen) file(id uint32) string {
	r := u.r
	var b strings.Builder
	w := func(key, val string) { fmt.Fprintf(&b, "%s = %s\n", u.ident(key), val) }
	w("ID", fmt.Sprint(id))
	w("Name", fmt.Sprintf("%q", []string{"Bubble", "Cip", "Eternal Oblivion", "", "a'b"}[r.IntN(5)]))
	w("Race", fmt.Sprint(r.IntN(3)))
	w("Profession", fmt.Sprint(r.IntN(13)))
	w("OriginalOutfit", u.outfit())
	w("CurrentOutfit", u.outfit())
	w("LastLogin", fmt.Sprint(usrNow-r.IntN(100000)))
	w("LastLogout", fmt.Sprint(usrNow-r.IntN(100000)))
	w("StartPosition", u.point())
	w("CurrentPosition", u.point())
	w("PlayerkillerEnd", fmt.Sprint(r.IntN(2)*(usrNow+r.IntN(1000))))
	b.WriteString("\n")
	for n := r.IntN(8); n > 0; n-- {
		k := r.IntN(25)
		if u.bad == "skill" && r.IntN(3) == 0 {
			k, u.bad = 25, ""
		}
		vals := []string{fmt.Sprint(k)}
		for i := 0; i < 14; i++ {
			vals = append(vals, fmt.Sprint(u.num()))
		}
		fmt.Fprintf(&b, "Skill = (%s)\n", strings.Join(vals, ","))
	}
	b.WriteString("\n")
	var spells []string
	for n := r.IntN(6); n > 0; n-- {
		s := r.IntN(256)
		if u.bad == "spell" && r.IntN(2) == 0 {
			s, u.bad = 256, ""
		}
		spells = append(spells, fmt.Sprint(s))
	}
	w("Spells", "{"+strings.Join(spells, ",")+"}")
	var quests []string
	for n := r.IntN(6); n > 0; n-- {
		q := fmt.Sprintf("(%d,%d)", r.IntN(500), u.num())
		switch {
		case u.bad == "quest" && r.IntN(3) == 0:
			q, u.bad = "(500,1)", ""
		case u.bad == "paren" && r.IntN(3) == 0:
			q, u.bad = "7", ""
		}
		quests = append(quests, q)
	}
	w("QuestValues", "{"+strings.Join(quests, ",")+"}")
	var murders []string
	for n := r.IntN(23); n > 0; n-- {
		t := usrNow - 30*24*3600 - 50 + r.IntN(100) + []int{0, -999999, 999}[r.IntN(3)]
		if r.IntN(4) == 0 {
			t = usrNow - 30*24*3600 // o limite exato
		}
		murders = append(murders, fmt.Sprint(t))
	}
	w("Murders", "{"+strings.Join(murders, ",")+"}")
	b.WriteString("\n")
	var inv []string
	for n := r.IntN(5); n > 0; n-- {
		inv = append(inv, fmt.Sprintf("%d %s=%s", 1+r.IntN(10), u.ident("Content"), u.g.list(0)))
	}
	w("Inventory", "{"+strings.Join(inv, ",\n               ")+"}")
	b.WriteString("\n")
	var deps []string
	for n := r.IntN(4); n > 0; n-- {
		deps = append(deps, fmt.Sprintf("%d %s=%s", r.IntN(9), u.ident("Content"), u.g.list(0)))
	}
	w("Depots", "{"+strings.Join(deps, ", \n               ")+"}")
	if u.bad == "eof" {
		b.WriteString("Extra = 1\n")
	}
	return b.String()
}

type usrWorld struct {
	t    *testing.T
	emu  *emuclient.Client
	m    *memFS
	log  *mapLog
	cat  *item.Catalog
	fs   characterfile.Files
	addr uint32
}

func newUsrWorld(t *testing.T, emu *emuclient.Client) *usrWorld {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	m := newMemFS()
	m.reset(t, emu, map[string][]byte{"/d/objects.srv": []byte(sectorSrv)}, nil)
	for k, v := range map[string]string{"DATAPATH": "/d", "USERPATH": "/u"} {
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
	env := m.scriptEnv()
	env.Log = log.Error
	w := &usrWorld{t: t, emu: emu, m: m, log: log, cat: cat}
	w.fs = characterfile.Files{Env: env, Log: log.Error, Now: func() int32 { return usrNow },
		Exists: func(p string) bool { _, ok := m.files[p]; return ok },
		Remove: func(p string) { delete(m.files, p) }}
	return w
}

func (w *usrWorld) same(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if strings.Join(w.log.errors, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, w.log.errors, o.Errors())
	}
	w.log.errors = nil
	w.m.sameFS(t, w.emu, where)
}

// randomData é o estado de uma TPlayerData antes de LoadPlayerData (para
// ver o que a carga troca e o que deixa).
func randomData(r *rand.Rand, id uint32) *player.Data {
	d := &player.Data{CharacterID: id, Name: "Old", Race: 9, Profession: 4, PlayerkillerEnd: 77,
		OriginalOutfit: player.Outfit{ID: 5, Colors: [4]byte{1, 2, 3, 4}}}
	for k := range d.Skills {
		d.Skills[k] = player.Skill{Actual: int32(r.IntN(9)), Minimum: int32(r.IntN(9)), Delta: 3}
	}
	d.QuestValues[r.IntN(500)] = 42
	d.MurderTimestamps[r.IntN(20)] = usrNow
	return d
}

func TestCharacterFilesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	w := newUsrWorld(t, emu)
	r := rand.New(rand.NewPCG(101, 102))
	n := cases(t) / 10
	loaded := 0
	for k := 0; k < n; k++ {
		id := uint32(1 + r.IntN(400))
		if r.IntN(30) == 0 {
			id = 0
		}
		u := &usrGen{r: r, g: &sectorGen{r: r}}
		if r.IntN(2) == 0 {
			u.bad = []string{"skill", "spell", "quest", "paren", "eof"}[r.IntN(5)]
			if r.IntN(3) == 0 {
				u.g.bad = []string{"type", "attr", "value"}[r.IntN(3)]
			}
		}
		path := characterfile.Path("/u", id, "usr")
		files := map[string]any{}
		if r.IntN(8) != 0 {
			f := u.file(id)
			w.m.files[path] = []byte(f)
			files[path] = hex.EncodeToString([]byte(f))
		} else {
			delete(w.m.files, path)
			if err := emu.OS(map[string]any{"clear": true}); err != nil {
				t.Fatal(err)
			}
			for p, v := range w.m.files {
				files[p] = hex.EncodeToString(v)
			}
		}
		if err := emu.OS(map[string]any{"files": files}); err != nil {
			t.Fatal(err)
		}
		where := fmt.Sprintf("caso %d (id %d)", k, id)
		d := randomData(r, id)
		addr, err := emu.Alloc(pdSize, encodePlayerData(d))
		if err != nil {
			t.Fatal(err)
		}
		ok := characterfile.Load(w.fs, "/u", d, w.cat)
		o := call(t, emu, "_Z14LoadPlayerDataP11TPlayerData", addr)
		if (o.EAX&0xff != 0) != ok {
			t.Fatalf("%s: LoadPlayerData Go %v, original %d", where, ok, o.EAX&0xff)
		}
		w.same(where+" LoadPlayerData", o)
		if got := decodePlayerData(t, emu, addr); !reflect.DeepEqual(got, *d) {
			t.Fatalf("%s: dados\nGo       %+v\noriginal %+v", where, *d, got)
		}
		if ok {
			loaded++
		}
		if len(d.Inventory) > 3 && r.IntN(12) == 0 { // inventário truncado: "buffer empty" ao gravar
			d.Inventory = d.Inventory[:1+r.IntN(len(d.Inventory)-2)]
			if err := emu.Write(addr+pdInventorySize, le32(int32(len(d.Inventory)))); err != nil {
				t.Fatal(err)
			}
		}
		// Gravação do que foi carregado, às vezes sem conseguir criar o arquivo.
		fail := r.IntN(10) == 0
		w.m.createFail = fail
		if err := emu.OS(map[string]any{"fopen_fail_write": fail}); err != nil {
			t.Fatal(err)
		}
		characterfile.Save(w.fs, "/u", d)
		w.same(where+" SavePlayerData", call(t, emu, "_Z14SavePlayerDataP11TPlayerData", addr))
		w.m.createFail = false
		if err := emu.OS(map[string]any{"fopen_fail_write": false}); err != nil {
			t.Fatal(err)
		}
		if r.IntN(4) == 0 {
			got := characterfile.Exists(w.fs, "/u", id)
			o := call(t, emu, "_Z16PlayerDataExistsm", int(id))
			if (o.EAX&0xff != 0) != got {
				t.Fatalf("%s: PlayerDataExists Go %v, original %d", where, got, o.EAX&0xff)
			}
			characterfile.Unlink(w.fs, "/u", id)
			w.same(where+" UnlinkPlayerData", call(t, emu, "_Z16UnlinkPlayerDatam", int(id)))
		}
	}
	t.Logf("%d arquivos, %d carregados", n, loaded)
}
