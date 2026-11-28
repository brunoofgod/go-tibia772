package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As invasões no emulador.
const (
	attackWaveQueue = 0x081ee76c // AttackWaveQueue: {vector<priority_queue_entry>*, int}
	raidDir         = "/mon"
	rdClub          = 230
	rdSpear         = 231
)

var raidSrv = tlSrv + `TypeID = 230
Name = "a club"
Flags = {Weapon, Take}
Attributes = {Weight=2500}
TypeID = 231
Name = "a spear"
Flags = {Throw, Cumulative, Take}
Attributes = {Weight=2000}
`

type rdLog struct{ w *rdWorld }

func (l rdLog) Error(s string)             { l.w.errs = append(l.w.errs, s) }
func (l rdLog) Print(_ int32, text string) { l.w.prints = append(l.w.prints, text) }
func (w *rdWorld) recR(m map[string]any)   { w.calls = append(w.calls, canon(m)) }
func (w *rdWorld) Round() uint32           { return w.round }
func (w *rdWorld) Catalog() *item.Catalog  { return w.cat }
func (w *rdWorld) Print(l int32, t string) { w.prints = append(w.prints, t) }
func (w *rdWorld) BodyObject(id uint32, pos int32) world.Object {
	return w.body[fmt.Sprintf("%d:%d", id, pos)]
}
func (w *rdWorld) BodyContainer(id uint32, pos int32) world.Object {
	return w.bodyCon[fmt.Sprintf("%d:%d", id, pos)]
}
func (w *rdWorld) Random(min, max int32) int32 {
	w.recR(map[string]any{"fn": "random", "min": min, "max": max})
	return inRange(popInt(&w.randomSeq), min, max)
}
func (w *rdWorld) BroadcastMessage(mode int32, format, arg string) {
	w.recR(map[string]any{"fn": "BroadcastMessage", "mode": mode, "fmt": format, "arg": fromLatin1(arg)})
}
func (w *rdWorld) SearchFreeField(x, y, z *int32, maxDist int32, house uint16, jump bool) bool {
	return w.info.SearchFreeField(x, y, z, maxDist, house, jump)
}
func (w *rdWorld) CreateMonster(race, x, y, z, home int32, master uint32, effect bool) *creature.Creature {
	w.recR(map[string]any{"fn": "CreateMonster", "race": race, "x": x, "y": y, "z": z, "home": home, "master": master,
		"flag": b01(effect)})
	a := uint32(popInt(&w.monsterSeq))
	return w.byAddr[a]
}
func (w *rdWorld) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.recR(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	if res := result.Result(popInt(&w.createSeq)); res != result.NoError {
		return world.None, res
	}
	return world.Object(popInt(&w.createRet)), result.NoError
}
func (w *rdWorld) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.recR(map[string]any{"fn": "CreateAtCreature", "id": id, "type": t.ID(), "value": value})
	if res := result.Result(popInt(&w.createAtSeq)); res != result.NoError {
		return world.None, res
	}
	return world.Object(popInt(&w.createAtRet)), result.NoError
}
func (w *rdWorld) Delete(obj world.Object, count int32) result.Result {
	w.recR(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&w.deleteSeq))
}

type rdWorld struct {
	*crWorld
	info                                                                             objectinfo.Info
	prints                                                                           []string
	queue                                                                            creature.RaidQueue
	now                                                                              int32
	body, bodyCon                                                                    map[string]world.Object
	monsters                                                                         []*creature.Creature
	bags, items                                                                      []world.Object // mochilas (com e sem coisas) e coisas no chão e nas mochilas
	randomSeq, monsterSeq, createSeq, createRet, createAtSeq, createAtRet, deleteSeq []int32
}

func newRDWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *rdWorld {
	t.Helper()
	w := &rdWorld{crWorld: newCrWorldSrv(t, emu, r, raidSrv), body: map[string]world.Object{}, bodyCon: map[string]world.Object{}}
	for _, fn := range []string{"_Z6randomii", "_Z13CreateMonsteriiiiimb", "_Z13GetBodyObjectmi", "_Z16GetBodyContainermi",
		"_Z6Create6Object10ObjectTypem", "_Z16CreateAtCreaturem10ObjectTypem", "_Z6Delete6Objecti", "_Z16BroadcastMessageiPcz"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.info = objectinfo.Info{Store: w.st, Catalog: w.cat, Log: rdLog{w},
		IsPlayerObject: func(world.Object) bool { return false }}
	// o chão dos campos, zonas de proteção, pedras, mochilas e coisas
	for x := int32(32000); x < 32012; x++ {
		for y := int32(32000); y < 32012; y++ {
			con := w.st.MapContainer(x, y, 7)
			w.same("GetMapContainer", call(t, emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
			if r.IntN(5) != 0 {
				w.append(con, 110)
			}
			switch r.IntN(10) {
			case 0:
				w.append(con, tiStone)
			case 1:
				w.items = append(w.items, w.append(con, tiApple))
			case 2:
				bag := w.append(con, tiBackpack)
				w.bags = append(w.bags, bag)
				if r.IntN(2) == 0 {
					w.items = append(w.items, w.append(bag, tiApple))
				}
			}
			if r.IntN(5) == 0 {
				acc := call(t, emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(con))))
				w.write(acc.EAX+0x1d, []byte{world.FieldProtectionZone})
				w.st.SetFieldFlags(con, world.FieldProtectionZone)
			}
		}
	}
	// os monstros que CreateMonster devolve
	for k := 0; k < 8; k++ {
		c := &creature.Creature{ID: 0x40000100 + uint32(k), Race: 1 + r.Int32N(20), Radius: 7, LifeEndRound: 3}
		mem := make([]byte, tcSize)
		binary.LittleEndian.PutUint32(mem[rgID:], c.ID)
		binary.LittleEndian.PutUint32(mem[tcSex+4:], uint32(c.Race))
		binary.LittleEndian.PutUint32(mem[tcSex+12:], uint32(c.Radius))
		binary.LittleEndian.PutUint32(mem[tcEarliest+28:], c.LifeEndRound)
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.addr[c], w.byAddr[a] = a, c
		w.monsters = append(w.monsters, c)
	}
	w.errs = nil
	return w
}

// append põe um objeto do tipo tp no fim de con, dos dois lados.
func (w *rdWorld) append(con world.Object, tp int32) world.Object {
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(w.t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	return obj
}

func (w *rdWorld) setRound(v uint32) {
	w.round = v
	if err := w.emu.WriteGlobalU32("RoundNr", v); err != nil {
		w.t.Fatal(err)
	}
}

// pushQMRaid manda os resultados dos stubs.
func (w *rdWorld) pushQMRaid() {
	m := func(src map[string]world.Object) map[string]any {
		out := map[string]any{}
		for k, v := range src {
			out[k] = uint32(v)
		}
		return out
	}
	seq := func(q []int32) []int32 { return append([]int32{}, q...) }
	if err := w.emu.QMData(map[string]any{"RandomSeq": seq(w.randomSeq), "CreateMonsterSeq": seq(w.monsterSeq),
		"CreateSeq": seq(w.createSeq), "CreateRet": seq(w.createRet), "CreateAtSeq": seq(w.createAtSeq),
		"CreateAtRet": seq(w.createAtRet), "DeleteSeq": seq(w.deleteSeq), "BodyObject": m(w.body),
		"BodyContainer": m(w.bodyCon)}); err != nil {
		w.t.Fatal(err)
	}
}

// randomRaid escreve um arquivo .evt (às vezes com um erro).
func randomRaid(r *rand.Rand, now, left int32) string {
	var b strings.Builder
	bad := r.IntN(3) == 0
	kind := 0
	if bad {
		kind = 1 + r.IntN(9)
	}
	if r.IntN(2) == 0 {
		b.WriteString("Description = \"a raid\"\n")
	}
	if kind == 1 {
		fmt.Fprintf(&b, "%s = SmallRaid\n", []string{"Kind", "Sort"}[r.IntN(2)])
	} else {
		fmt.Fprintf(&b, "Type = %s\n", []string{"BigRaid", "SmallRaid", "bigraid", "Other"}[r.IntN(4)])
	}
	switch {
	case kind == 2:
		b.WriteString("When = 5\n")
	case r.IntN(3) == 0:
		d := now + []int32{-100, 0, 10, 3600, 20000, 90000, left, left + 1}[r.IntN(8)]
		if r.IntN(6) == 0 {
			d = -1 - r.Int32N(100) // negativa
		}
		fmt.Fprintf(&b, "Date = %d\n", d)
	default:
		fmt.Fprintf(&b, "Interval = %d\n", []int32{1, 60, 3600, 86400, 1 << 20}[r.IntN(5)])
	}
	if kind == 3 {
		b.WriteString("Wait = 5\n")
	}
	for n := 1 + r.IntN(3); n > 0; n-- {
		fmt.Fprintf(&b, "Delay = %d\n", []int32{0, 60, 300, 7200}[r.IntN(4)])
		switch {
		case kind == 4:
		case r.IntN(12) == 0: // um eixo zerado
			fmt.Fprintf(&b, "Position = %s\n", []string{"[0,32005,7]", "[32005,0,7]"}[r.IntN(2)])
		default:
			fmt.Fprintf(&b, "Position = [%d,%d,7]\n", 32001+r.IntN(10), 32001+r.IntN(10))
		}
		if r.IntN(3) == 0 {
			b.WriteString("Location = \"Thais\"\n")
		}
		fmt.Fprintf(&b, "Spread = %d\n", r.IntN(4))
		switch kind {
		case 5:
			b.WriteString("Race = 0\n")
		case 6:
		default:
			fmt.Fprintf(&b, "Race = %d\n", 1+r.IntN(30))
		}
		switch kind {
		case 7:
			b.WriteString("Count = (4,2)\n")
		case 8:
			b.WriteString([]string{"Count = (0,0)\n", "Count = (-1,3)\n"}[r.IntN(2)])
		case 9:
		default:
			lo := r.IntN(3)
			fmt.Fprintf(&b, "Count = (%d,%d)\n", lo, lo+r.IntN(4)+1)
		}
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "Radius = %d\n", r.IntN(10))
		}
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "Lifetime = %d\n", []int{0, 30, 600, 5000}[r.IntN(4)])
		}
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "Message = \"%s\"\n", []string{"Orcs are coming!", "Ra\xefd"}[r.IntN(2)])
		}
		if r.IntN(2) == 0 {
			b.WriteString("Inventory = {")
			for k := 1 + r.IntN(3); k > 0; k-- {
				fmt.Fprintf(&b, "(%d,%d,%d)", []int{tiApple, rdClub, tiSword, tiStatue, rdSpear}[r.IntN(5)], 1+r.IntN(5),
					[]int{0, 300, 999, 1000}[r.IntN(4)])
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		}
		if r.IntN(5) == 0 {
			b.WriteString("Unknown = 7\n")
		}
	}
	return b.String()
}

// load põe os arquivos e carrega as invasões dos dois lados.
func (w *rdWorld) load(r *rand.Rand, where string) {
	t := w.t
	u := time.Unix(int64(w.now), 0).UTC()
	nowMin := int32(u.Hour()*60 + u.Minute())
	reboot := r.Int32N(1440)
	if r.IntN(3) == 0 {
		reboot = (nowMin + 60) % 1440
	}
	left := (reboot - nowMin + 1440) % 1440 * 60
	files := map[string][]byte{}
	var names []string
	for k := 0; k < 1+r.IntN(6); k++ {
		name := fmt.Sprintf("r%d.evt", k)
		if r.IntN(10) == 0 {
			name = []string{".evt", fmt.Sprintf("r%d.mon", k)}[r.IntN(2)]
		}
		files[raidDir+"/"+name] = []byte(randomRaid(r, w.now, left))
		names = append(names, name)
	}
	m := newMemFS()
	m.reset(t, w.emu, files, nil)
	dir := r.IntN(20) != 0
	dirs := map[string]any{}
	if dir {
		dirs[raidDir] = names
	}
	if err := w.emu.OS(map[string]any{"dirs": dirs}); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.WriteGlobalBytes("MONSTERPATH", []byte(raidDir+"\x00")); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.WriteGlobalU32("RebootTime", uint32(reboot)); err != nil {
		t.Fatal(err)
	}
	w.randomSeq = nil
	for k := 0; k < 40; k++ {
		w.randomSeq = append(w.randomSeq, []int32{0, 1, 7, 99, 3000, 1 << 20, r.Int32N(1 << 30), left}[r.IntN(8)])
	}
	w.pushQMRaid()
	now := w.now
	x := &monsterscript.Raids{Path: raidDir, Env: m.scriptEnv(), Types: w.cat, Strings: w.strs, Queue: &w.queue,
		Log: rdLog{w}, Now: func() int32 { return now }, RebootTime: reboot, Round: func() uint32 { return w.round },
		Random: w.Random,
		RealTime: func() (int32, int32) {
			u := time.Unix(int64(now), 0).UTC()
			return int32(u.Hour()), int32(u.Minute())
		},
		List: func(d string) ([]string, bool) {
			if !dir || d != raidDir {
				return nil, false
			}
			return names, true
		}}
	o := call(t, w.emu, "_Z16LoadMonsterRaidsv")
	err := x.LoadAll()
	if errText(err) != o.ThrownText() {
		t.Fatalf("%s: erro Go %q, original %q\n%s", where, errText(err), o.ThrownText(), files)
	}
	o.Thrown = nil
	w.errs = append(append([]string{}, m.logs...), w.errs...)
	w.samePrints(where, o)
	w.same(where, o)
	w.compareQueue(where)
	w.compareTexts(where)
}

// compareTexts confere os textos dinâmicos de 1 a 40 (as mensagens das
// ondas, apagadas ou não).
func (w *rdWorld) compareTexts(where string) {
	t := w.t
	t.Helper()
	for n := uint32(1); n <= 40; n++ {
		e, ok := w.strs.Get(n)
		g, err := w.emu.CallString("_Z16GetDynamicStringm", n)
		if err != nil {
			t.Fatal(err)
		}
		if (ok != nil) != (g.RetStr == nil) || (g.RetStr != nil && *g.RetStr != e) {
			t.Fatalf("%s: texto %d Go %q (%v), original %v", where, n, e, ok, g.RetStr)
		}
	}
}

func (w *rdWorld) samePrints(where string, o emuclient.Result) {
	w.t.Helper()
	var out strings.Builder
	for _, x := range o.Output {
		if x[0] == "stdout" {
			out.WriteString(x[1])
		}
	}
	if strings.Join(w.prints, "") != out.String() {
		w.t.Fatalf("%s: print Go %q, original %q", where, w.prints, out.String())
	}
	w.prints = nil
}

// compareQueue confere AttackWaveQueue: as chaves e as ondas, na ordem do
// heap.
func (w *rdWorld) compareQueue(where string) {
	t := w.t
	t.Helper()
	q := &w.queue
	if n := int(int32(w.u32(attackWaveQueue + 4))); n != q.N {
		t.Fatalf("%s: AttackWaveQueue com %d, Go %d", where, n, q.N)
	}
	vec := w.u32(attackWaveQueue)
	for i := 1; i <= q.N; i++ {
		e := call(t, w.emu, "_ZN6vectorI20priority_queue_entryImP11TAttackWaveEEclEi", vec, int32(i)).EAX
		key, wa := w.u32(e), w.u32(e+4)
		ge := q.Entries[i]
		b, err := w.emu.Read(wa, 44)
		if err != nil {
			t.Fatal(err)
		}
		i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
		g := fmt.Sprint(key, i32(0), i32(4), i32(8), i32(12), i32(16), i32(20), i32(24), i32(28), i32(32), i32(40))
		gw := ge.Data
		e2 := fmt.Sprint(ge.Key, gw.Position.X, gw.Position.Y, gw.Position.Z, gw.Spread, gw.Race, gw.MinCount, gw.MaxCount,
			gw.Radius, gw.Lifetime, len(gw.ExtraItems))
		if g != e2 {
			t.Fatalf("%s: onda %d Go %s, original %s (chave x y z spread raça min max raio vida itens)", where, i, e2, g)
		}
		if gw.Message != 0 || i32(36) != 0 {
			gs, err := w.emu.CallString("_Z16GetDynamicStringm", uint32(i32(36)))
			if err != nil {
				t.Fatal(err)
			}
			es, _ := w.st.Text(gw.Message)
			if gs.RetStr == nil || *gs.RetStr != es {
				t.Fatalf("%s: mensagem da onda %d Go %q, original %v", where, i, es, gs.RetStr)
			}
		}
		for k, it := range gw.ExtraItems {
			ia := call(t, w.emu, "_ZN6vectorI9TItemDataEclEi", wa+44, int32(k+1)).EAX
			ib, err := w.emu.Read(ia, 12)
			if err != nil {
				t.Fatal(err)
			}
			g := [3]int32{int32(binary.LittleEndian.Uint32(ib)), int32(binary.LittleEndian.Uint32(ib[4:])), int32(binary.LittleEndian.Uint32(ib[8:]))}
			if e := [3]int32{it.Type.ID(), it.Maximum, it.Probability}; g != e {
				t.Fatalf("%s: objeto %d da onda %d Go %v, original %v", where, k, i, e, g)
			}
		}
	}
}

// process roda ProcessMonsterRaids dos dois lados, numa rodada mais
// adiante.
func (w *rdWorld) process(r *rand.Rand, where string) {
	t := w.t
	w.setRound(w.round + []uint32{0, 1, 60, 400, 8000}[r.IntN(5)])
	w.randomSeq, w.monsterSeq = nil, nil
	for k := 0; k < 60; k++ {
		w.randomSeq = append(w.randomSeq, []int32{r.Int32N(1000), 0, 300, 999}[r.IntN(4)])
		v := int32(0)
		if r.IntN(5) != 0 {
			v = int32(w.addr[w.monsters[r.IntN(len(w.monsters))]])
		}
		w.monsterSeq = append(w.monsterSeq, v)
	}
	pick := func(l []world.Object) int32 {
		if len(l) == 0 || r.IntN(6) == 0 {
			return 0
		}
		return int32(l[r.IntN(len(l))])
	}
	w.createSeq, w.createRet, w.createAtSeq, w.createAtRet, w.deleteSeq = nil, nil, nil, nil, nil
	for k := 0; k < 30; k++ {
		w.createSeq = append(w.createSeq, someR(r))
		w.createRet = append(w.createRet, pick(append(append([]world.Object{}, w.bags...), w.items...)))
		w.createAtSeq = append(w.createAtSeq, someR(r))
		w.createAtRet = append(w.createAtRet, pick(w.items))
		w.deleteSeq = append(w.deleteSeq, someR(r))
	}
	for _, m := range w.monsters {
		for _, p := range []int32{3} {
			k := fmt.Sprintf("%d:%d", m.ID, p)
			delete(w.body, k)
			if r.IntN(2) == 0 {
				w.body[k] = world.Object(pick(w.bags))
			}
			w.bodyCon[k] = world.Object(pick(w.bags))
		}
	}
	w.pushQMRaid()
	where += fmt.Sprintf(" ProcessMonsterRaids (rodada %d)", w.round)
	o := call(t, w.emu, "_Z19ProcessMonsterRaidsv")
	res := w.reg.ProcessRaids(&w.queue, w)
	if res != result.NoError {
		if o.Thrown == nil || o.ThrownText() != strconv.Itoa(int(res)) {
			t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
		}
		o.Thrown = nil
	} else if o.Thrown != nil {
		t.Fatalf("%s: o original lançou %+v", where, o.Thrown)
	}
	w.samePrints(where, o)
	w.same(where, o)
	w.compareQueue(where)
	w.compareTexts(where)
	for _, m := range w.monsters {
		a := w.addr[m]
		if g := [2]uint32{w.u32(a + tcSex + 12), w.u32(a + tcEarliest + 28)}; g != [2]uint32{uint32(m.Radius), m.LifeEndRound} {
			t.Fatalf("%s: monstro %d Go raio %d vida %d, original %v", where, m.ID, m.Radius, m.LifeEndRound, g)
		}
	}
	w.compareState(where)
}

// someR é um resultado: quase sempre NOERROR.
func someR(r *rand.Rand) int32 {
	if r.IntN(4) == 0 {
		return []int32{1, 7, 26}[r.IntN(3)]
	}
	return 0
}

func TestMonsterRaidsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 160
	if testing.Short() {
		worlds = 8
	}
	inShards(t, 2, worlds, 311, 312, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newRDWorld(t, emu, r)
			w.now = 1147953600 + r.Int32N(86400)
			if err := emu.SetTime(time.Unix(int64(w.now), 0), 0); err != nil {
				t.Fatal(err)
			}
			w.setRound(1000 + r.Uint32N(5000))
			where := fmt.Sprintf("mundo %d", k)
			w.load(r, where+" LoadMonsterRaids")
			for n := 0; n < 10; n++ {
				w.process(r, fmt.Sprintf("%s passo %d", where, n))
			}
		}
	})
}
