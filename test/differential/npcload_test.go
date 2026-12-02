package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/npcscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A carga dos NPCs (crnonpl.c, fatia 3b): o construtor de TNPC (o arquivo
// .npc), InitNPCs, o construtor e o destrutor de TNonplayer, SetInList,
// DelInList e o destrutor de TNPC, no mundo de reagir, com SetID,
// SetInCrList, IsOnMap, SetSkills, TOutfit::load e o banco de regras de
// verdade, e SetOnMap, ToDoYield e o destrutor de TCreature como stubs.

const (
	ldNPCSize       = 0x384
	ldNonplayerSize = 0x320
	ldState         = 0x31c
	ldTopic         = 0x324 // Topic, Price, Amount, Type, Data, TalkEnd
	ldQueueLen      = 0x37c
	ldDB            = 0x380
	ldList          = 0x0907c300 // NonplayerList: vector<TNonplayer*>
	ldFirstFree     = 0x0907c320 // FirstFreeNonplayer
	ldDir           = "/npc"
)

// ldNP é um nonplayer dos dois lados.
type ldNP struct {
	np        *npc.Nonplayer
	n         *npc.NPC // nil num TNonplayer puro
	addr      uint32
	destroyed bool
}

type ldWorld struct {
	*rcWorld
	list     *npc.Nonplayers
	nps      []*ldNP
	setOnMap []int32
	loads    int      // os construtores de TNPC desta operação
	pending  uint32   // o endereço do construtor direto (0 em InitNPCs)
	pendingQ []uint32 // os endereços das criaturas que o original criou, na ordem
	files    memFiles
	dirs     map[string][]string
}

func newLdWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ldWorld {
	t.Helper()
	w := &ldWorld{rcWorld: newRcWorld(t, emu, r), list: &npc.Nonplayers{}, files: memFiles{},
		dirs: map[string][]string{}}
	for _, fn := range []string{"_ZN9TCreature8SetOnMapEv", "_ZN9TCreature9ToDoYieldEv", "_ZN9TCreatureD2Ev",
		"_ZN6vectorI10TSkillDataEclEi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// a NonplayerList (o construtor estático: vector(0, 10000, 1000), NULL)
	data, err := emu.Alloc(0x9c44, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 0x24)
	for i, v := range []uint32{0, 10000, 0, 10001, 1000, 1, 0, data, 0} {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	w.write(ldList, b)
	// os skills das raças 1 a 9 (SetSkills)
	for race := int32(1); race <= 9; race++ {
		var sd []skill.SkillData
		for k := r.IntN(4); k > 0; k-- {
			sd = append(sd, skill.SkillData{Nr: []int32{skill.NrGoStrength, skill.NrHitpoints, r.Int32N(skill.Count)}[r.IntN(3)],
				Actual: r.Int32N(300), Minimum: r.Int32N(5), Maximum: []int32{1 << 30, 500, 50}[r.IntN(3)],
				NextLevel: 1 + r.Int32N(5000), FactorPercent: 1000 + r.Int32N(1000), AddLevel: r.Int32N(30)})
		}
		buf := make([]byte, 28*len(sd)+4)
		for i, d := range sd {
			for j, v := range []int32{d.Nr, d.Actual, d.Minimum, d.Maximum, d.NextLevel, d.FactorPercent, d.AddLevel} {
				binary.LittleEndian.PutUint32(buf[28*i+4*j:], uint32(v))
			}
		}
		a, err := emu.Alloc(len(buf), buf)
		if err != nil {
			t.Fatal(err)
		}
		rd := uint32(raceData) + 8 + uint32(race)*rdSize
		w.write(rd+0x70, le32(int32(len(sd))))
		w.write(rd+0x74, le32(int32(a)))
		w.races.Data[race].Skills = sd
	}
	rcQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := rcQM()
		m["SetOnMapRet"] = append([]int32{}, w.setOnMap...)
		return m
	}
	return w
}

// crRef é o endereço de c, ou "new:k" para o k-ésimo NPC ainda sem
// endereço (os de InitNPCs, que o original cria com new).
func (w *ldWorld) crRef(c *creature.Creature) any {
	if a, ok := w.addr[c]; ok {
		return a
	}
	return fmt.Sprintf("new:%d", w.loads)
}

// ldEnv é o mundo da carga.
type ldEnv struct{ w *ldWorld }

func (e ldEnv) Error(text string)                { e.w.errs = append(e.w.errs, text) }
func (e ldEnv) SetInCrList(c *creature.Creature) { e.w.reg.SetInCrList(c) }
func (e ldEnv) DestroyCreature(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "DestroyCreature", "cr": e.w.crRef(c)})
}
func (e ldEnv) Script() script.Env { return e.w.files.scriptEnv(&e.w.errs) }
func (e ldEnv) List(dir string) ([]string, bool) {
	names, ok := e.w.dirs[dir]
	return names, ok
}
func (e ldEnv) Print(level int32, text string) {
	if strings.HasPrefix(text, "Lade NPC-Daten") {
		e.w.loads++
	}
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (e ldEnv) Owner(c *creature.Creature) skill.Owner {
	if e.w.pending != 0 {
		e.w.addr[c], e.w.byAddr[e.w.pending] = e.w.pending, c
	} else if len(e.w.pendingQ) > 0 {
		a := e.w.pendingQ[0]
		e.w.pendingQ = e.w.pendingQ[1:]
		e.w.addr[c], e.w.byAddr[a] = a, c
	}
	return tcOwner{e.w.tcWorld, c}
}
func (e ldEnv) SkillLog() skill.Log                   { return e.w.log }
func (e ldEnv) Races() skill.Races                    { return e.w.races }
func (e ldEnv) IsOnMap(x, y, z int32) bool            { return e.w.st.IsOnMap(x, y, z) }
func (e ldEnv) SetID(c *creature.Creature, id uint32) { e.w.reg.SetID(c, id) }
func (e ldEnv) ToDoYield(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "ToDoYield", "cr": e.w.crRef(c)})
}
func (e ldEnv) SetOnMap(c *creature.Creature) bool {
	e.w.rec(map[string]any{"fn": "SetOnMap", "cr": e.w.crRef(c)})
	return popInt(&e.w.setOnMap) != 0
}

// ldSame confere as chamadas (com os NPCs novos do original como "new:k"),
// os erros e a exceção.
func (w *ldWorld) ldSame(where string, o emuclient.Result, err error) {
	t := w.t
	t.Helper()
	if o.Exit != nil || (o.Thrown != nil && o.Thrown.Value == nil) {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	ge := ""
	if err != nil {
		ge = err.Error()
	}
	if g := fromLatin1(o.ThrownText()); g != fromLatin1(ge) {
		t.Fatalf("%s: exceção Go %q, original %q", where, ge, g)
	}
	var calls []string
	k := 0
	for _, x := range o.Output {
		if x[0] != "call" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
			t.Fatal(err)
		}
		if m["fn"] == "print" && strings.HasPrefix(fmt.Sprint(m["text"]), "Lade NPC-Daten") {
			k++
		}
		if v, ok := m["cr"].(float64); ok {
			if _, known := w.byAddr[uint32(v)]; !known && w.reg.Get(uint32(v)) == nil {
				m["cr"] = fmt.Sprintf("new:%d", k)
			}
		}
		calls = append(calls, canon(m))
	}
	if g, e := strings.Join(calls, "\n"), strings.Join(w.calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, e, g)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
}

// emuList lê a NonplayerList do original.
func (w *ldWorld) emuList() []uint32 {
	n := int(int32(w.u32(ldFirstFree)))
	if n < 0 || n > 10000 {
		w.t.Fatalf("FirstFreeNonplayer %d", n)
	}
	b, err := w.emu.Read(w.u32(ldList+0x1c), 4*n)
	if err != nil {
		w.t.Fatal(err)
	}
	out := make([]uint32, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return out
}

// adopt dá o endereço do original aos NPCs novos da lista do Go (os de
// InitNPCs), pela posição.
func (w *ldWorld) adopt(where string, known map[*npc.Nonplayer]*npc.NPC) {
	el := w.emuList()
	if len(el) != len(w.list.List) {
		w.t.Fatalf("%s: NonplayerList Go %d, original %d", where, len(w.list.List), len(el))
	}
	for i, np := range w.list.List {
		if _, ok := w.addr[np.Creature]; ok {
			continue
		}
		a := el[i]
		w.addr[np.Creature], w.byAddr[a] = a, np.Creature
		w.cr = append(w.cr, np.Creature)
		w.nps = append(w.nps, &ldNP{np: np, n: known[np], addr: a})
		w.bindSkills(np.Creature)
	}
}

func (w *ldWorld) bindSkills(c *creature.Creature) {
	a := w.addr[c]
	for nr := uint32(0); nr < skill.Count; nr++ {
		w.skAddr[c.Skills.Skills[nr]] = w.u32(a + tcSkills + 4*nr)
	}
}

// compareList confere a NonplayerList.
func (w *ldWorld) compareList(where string) {
	el := w.emuList()
	var e []uint32
	for _, np := range w.list.List {
		e = append(e, w.addr[np.Creature])
	}
	if !slices.Equal(el, e) {
		w.t.Fatalf("%s: NonplayerList Go %#x, original %#x", where, e, el)
	}
}

// compareNP confere a criatura, o estado e (num NPC) os campos de TNPC e o
// banco.
func (w *ldWorld) compareNP(where string, x *ldNP) {
	t := w.t
	t.Helper()
	// com o tipo 0, o objeto fica no lugar das cores (uma union no original)
	c := x.np.Creature
	org, out := c.OrgOutfit, c.Outfit
	for _, o := range []*creature.Outfit{&c.OrgOutfit, &c.Outfit} {
		if o.ID == 0 {
			o.Colors = [4]byte{byte(o.ObjectType), byte(o.ObjectType >> 8)}
		}
	}
	w.compareCreature(where, c)
	c.OrgOutfit, c.Outfit = org, out
	if g := int32(w.u32(x.addr + ldState)); g != x.np.State {
		t.Fatalf("%s: State Go %d, original %d", where, x.np.State, g)
	}
	if x.n == nil {
		return
	}
	n := x.n
	b, err := w.emu.Read(x.addr+ldTopic, ldDB+4-ldTopic)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off-ldTopic:]) }
	g := []any{int32(u(ldTopic)), int32(u(ldTopic + 4)), int32(u(ldTopic + 8)), int32(u(ldTopic + 12)),
		int32(u(ldTopic + 16)), u(ldTopic + 20), int32(u(ldQueueLen))}
	e := []any{n.Topic, n.Price, n.Amount, n.Type, n.Data, n.TalkEndRound, int32(len(n.Queue))}
	if fmt.Sprint(g) != fmt.Sprint(e) {
		t.Fatalf("%s: Topic Price Amount Type Data TalkEnd fila: Go %v, original %v", where, e, g)
	}
	db := u(ldDB)
	if (db != 0) != (n.Behaviour != nil) {
		t.Fatalf("%s: banco Go %v, original %#x", where, n.Behaviour != nil, db)
	}
	if db != 0 {
		bdbReader{t, w.emu}.compare(where+" banco", db, n.Behaviour)
	}
}

// ldBehaviour sorteia o bloco de regras (às vezes estragado).
func ldBehaviour(r *rand.Rand) string {
	if r.IntN(3) == 0 {
		return bdbScript(r)
	}
	return "{\n\"hi\" -> \"Hello, %N.\", Idle\n\"bye\" -> \"Bye.\", Idle\n}\n"
}

// ldScript sorteia um arquivo .npc: as chaves em qualquer ordem, às vezes
// faltando, repetidas ou estragadas.
func (w *ldWorld) ldScript(r *rand.Rand) string {
	key := func(k string) string {
		switch r.IntN(4) {
		case 0:
			return strings.ToUpper(k[:1]) + k[1:]
		case 1:
			return strings.ToUpper(k)
		}
		return k
	}
	var lines []string
	if r.IntN(15) != 0 {
		name := []string{"Sam", "Al Dee", "Bl\xe4hnd", "Captain Bluebear", "", "Oldrak the Ninth Hermit Monk"}[r.IntN(6)]
		lines = append(lines, fmt.Sprintf("%s = %q", key("name"), name))
	}
	if r.IntN(2) == 0 {
		lines = append(lines, key("sex")+" = "+[]string{"male", "female", "Female", "neuter"}[r.IntN(4)])
	}
	race := []int32{1 + r.Int32N(9), 1 + r.Int32N(9), 0, 600, 40}[r.IntN(5)]
	if r.IntN(4) != 0 {
		lines = append(lines, fmt.Sprintf("%s = %d", key("race"), race))
	}
	if r.IntN(2) == 0 {
		if r.IntN(3) == 0 {
			lines = append(lines, fmt.Sprintf("%s = (0, %d)", key("outfit"), r.IntN(3000)))
		} else {
			lines = append(lines, fmt.Sprintf("%s = (%d, %d-%d-%d-%d)", key("outfit"), 1+r.IntN(300), r.IntN(133),
				r.IntN(133), r.IntN(133), r.IntN(133)))
		}
	}
	if r.IntN(12) != 0 {
		x, y, z := 32000+r.IntN(30), 32000+r.IntN(30), 7
		if r.IntN(6) == 0 { // fora do mapa
			x, y, z = []int{100, 32010, 32010}[r.IntN(3)], []int{100, 32010, 70000}[r.IntN(3)], []int{7, 7, 15}[r.IntN(3)]
		}
		lines = append(lines, fmt.Sprintf("%s = [%d,%d,%d]", key("home"), x, y, z))
	}
	if r.IntN(2) == 0 {
		lines = append(lines, fmt.Sprintf("%s = %d", key("radius"), []int{0, 1, 2, 5, 100}[r.IntN(5)]))
	}
	if r.IntN(3) == 0 {
		lines = append(lines, fmt.Sprintf("%s = %d", key("gostrength"), []int{0, 10, 25, 70}[r.IntN(4)]))
	}
	if r.IntN(12) != 0 {
		lines = append(lines, key("behaviour")+" = "+ldBehaviour(r))
	}
	if r.IntN(25) == 0 {
		lines = append(lines, key("behaviour")+" = "+ldBehaviour(r))
	}
	if r.IntN(10) == 0 {
		lines = append(lines, []string{"Unknown = 5", "Foo = bar", "Foo = bar = 3", "name \"x\"", "7", "home = 5"}[r.IntN(6)])
	}
	r.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
	// gostrength antes de race é um erro: na maioria das vezes, race vem antes
	if r.IntN(4) != 0 {
		slices.SortStableFunc(lines, func(a, b string) int {
			ga := strings.HasPrefix(strings.ToLower(a), "gostrength")
			gb := strings.HasPrefix(strings.ToLower(b), "gostrength")
			switch {
			case ga && !gb:
				return 1
			case gb && !ga:
				return -1
			}
			return 0
		})
	}
	return "# NPC do teste\n" + strings.Join(lines, "\n") + "\n"
}

// putFile põe o arquivo nos dois lados.
func (w *ldWorld) putFile(path, src string) {
	w.files[path] = src
	if err := w.emu.OS(map[string]any{"files": memFiles{path: src}.hex()}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *ldWorld) ldStep(r *rand.Rand, where string) {
	t := w.t
	w.setOnMap = nil
	for k := 0; k < 6; k++ {
		w.setOnMap = append(w.setOnMap, []int32{1, 1, 1, 0}[r.IntN(4)])
	}
	w.loads = 0
	known := map[*npc.Nonplayer]*npc.NPC{}
	env := ldEnv{w}
	switch op := r.IntN(10); {
	case op < 3: // InitNPCs
		path := ldDir
		if r.IntN(15) == 0 {
			path = "/sem"
		}
		var names []string
		for k := r.IntN(5); k > 0; k-- {
			name := fmt.Sprintf("n%d_%d.npc", len(w.files), k)
			switch r.IntN(12) {
			case 0:
				name = ".npc"
			case 1:
				name = fmt.Sprintf("n%d.NPC", k)
			case 2:
				name = fmt.Sprintf("n%d.npc.bak", k)
			}
			w.putFile(ldDir+"/"+name, w.ldScript(r))
			names = append(names, name)
		}
		w.dirs[ldDir] = names
		if err := w.emu.OS(map[string]any{"dirs": map[string]any{ldDir: names}}); err != nil {
			t.Fatal(err)
		}
		if err := w.emu.WriteGlobalBytes("NPCPATH", []byte(path+"\x00")); err != nil {
			t.Fatal(err)
		}
		w.pushAt()
		o := call(t, w.emu, "_Z8InitNPCsv")
		before := len(w.list.List)
		loaded, err := npcscript.InitNPCs(path, w.list, env)
		for _, n := range loaded {
			known[&n.Nonplayer] = n
		}
		w.ldSame(where+" InitNPCs", o, err)
		w.adopt(where+" InitNPCs", known)
		for _, x := range w.nps {
			if slices.Contains(w.list.List[before:], x.np) {
				w.compareNP(where+" InitNPCs NPC", x)
			}
		}
	case op < 6: // o construtor direto
		path := fmt.Sprintf("%s/d%d.npc", ldDir, len(w.files))
		if r.IntN(20) != 0 {
			w.putFile(path, w.ldScript(r))
		}
		a, err := w.emu.Alloc(ldNPCSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.pushAt()
		o := call(t, w.emu, "_ZN4TNPCC1EPc", a, emuclient.Str(path))
		w.pending = a
		n, lerr := npcscript.Load(path, w.list, env)
		w.pending = 0
		w.ldSame(where+" TNPC", o, lerr)
		if n != nil {
			w.bindSkills(n.Creature)
			x := &ldNP{np: &n.Nonplayer, n: n, addr: a}
			w.nps = append(w.nps, x)
			if slices.Contains(w.list.List, x.np) {
				w.cr = append(w.cr, n.Creature)
			}
			w.compareNP(where+" TNPC", x)
		}
	case op < 7: // TNonplayer: o construtor e às vezes SetInList
		a, err := w.emu.Alloc(ldNonplayerSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := &creature.Creature{}
		w.addr[c], w.byAddr[a] = a, c
		x := &ldNP{np: &npc.Nonplayer{Creature: c, State: 9}, addr: a}
		w.write(a+ldState, le32(9))
		o := call(t, w.emu, "_ZN10TNonplayerC1Ev", a)
		x.np.Init(tcOwner{w.tcWorld, c}, w.log)
		w.ldSame(where+" TNonplayer", o, nil)
		w.bindSkills(c)
		w.nps = append(w.nps, x)
		if r.IntN(2) == 0 {
			o := call(t, w.emu, "_ZN10TNonplayer9SetInListEv", a)
			w.list.SetInList(x.np, env)
			w.cr = append(w.cr, c)
			w.ldSame(where+" SetInList", o, nil)
		}
		w.compareNP(where+" TNonplayer", x)
	case op < 8: // DelInList de alguém (às vezes fora da lista)
		if len(w.nps) == 0 {
			return
		}
		x := w.nps[r.IntN(len(w.nps))]
		o := call(t, w.emu, "_ZN10TNonplayer9DelInListEv", x.addr)
		w.list.DelInList(x.np, env)
		w.ldSame(where+" DelInList", o, nil)
	default: // os destrutores
		var alive []*ldNP
		for _, x := range w.nps {
			if !x.destroyed {
				alive = append(alive, x)
			}
		}
		if len(alive) == 0 {
			return
		}
		x := alive[r.IntN(len(alive))]
		x.destroyed = true
		if x.n != nil {
			o := call(t, w.emu, "_ZN4TNPCD1Ev", x.addr)
			x.n.Destroy(w.list, env)
			w.ldSame(where+" ~TNPC", o, nil)
		} else {
			o := call(t, w.emu, "_ZN10TNonplayerD1Ev", x.addr)
			x.np.Destroy(w.list, env)
			w.ldSame(where+" ~TNonplayer", o, nil)
		}
	}
	w.compareList(where)
	w.compareAll(where)
}

func TestNPCLoadAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 60
	if testing.Short() {
		worlds, ops = 2, 30
	}
	inShards(t, 2, worlds, 3101, 77, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newLdWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.ldStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
