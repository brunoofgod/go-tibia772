package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os monstros (crnonpl.c, fatia 4a): o construtor e o destrutor de
// TMonster, CreatureMoveStimulus, DamageStimulus, IsPeaceful, GetMaster,
// CanKickBoxes, Convince, SetTarget, CreateMonster, ConvinceMonster e
// ChallengeMonster, no mundo da carga dos NPCs, com SetID, SetInCrList,
// SetSkills, GetCreature, SearchFreeField, random e o mapa de verdade, e
// Create, CreateAtCreature, Delete, SetOnMap, os ToDo, os efeitos, o
// combate, o ninho e o destrutor de TCreature como stubs.

const (
	mnSize   = 0x32c
	mnHome   = 0x320 // Home, Master, Target
	mnRaces  = 9     // as raças 1 a 9 têm dados
	mnCombat = 0xd0
)

type mnWorld struct {
	*ldWorld
	mons      map[*creature.Creature]*monster.Monster
	monsters  []*monster.Monster // os criados pelo teste
	destroyed map[*monster.Monster]bool
	mnCreate  []int32 // CreateSeq
	mnCreateR []int32 // CreateRet
	mnDelete  []int32 // DeleteSeq
	createAt  []int32 // CreateAtSeq
	createAtR []int32 // CreateAtRet
	bodyCon   world.Object
	objs      []world.Object // objetos devolvidos pelos stubs
	bags      []world.Object
}

func newMnWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mnWorld {
	t.Helper()
	w := &mnWorld{ldWorld: newLdWorld(t, emu, r), mons: map[*creature.Creature]*monster.Monster{},
		destroyed: map[*monster.Monster]bool{}}
	for _, fn := range []string{"_ZN8TMonsterC1Eiiiiim", "_Z15ConvinceMonsterP9TCreatureS0_",
		"_Z16ChallengeMonsterP9TCreatureS0_", "_Z13CreateMonsteriiiiimb"} {
		if err := emu.Restore(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_ZN7TCombat17CheckCombatValuesEv", "_ZN7TCombat13SetAttackModeEh",
		"_Z24NotifyMonsterhomeOfDeathi", "_ZN9TCreature6RotateEPS_", "_ZN9TCreature9ToDoClearEv",
		"_Z6Create6Object10ObjectTypem", "_Z6Delete6Objecti", "_Z16CreateAtCreaturem10ObjectTypem",
		"_Z16GetBodyContainermi", "_ZN7TCombat26DistributeExperiencePointsEm",
		"_ZN9TCreature20CreatureMoveStimulusEmi", "_Z15GraphicalEffectiiii", "_ZN6vectorI9TItemDataEclEi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// um container e um objeto comum do catálogo
	var conType, plain int32
	for id := int32(11); id < 400 && (conType == 0 || plain == 0); id++ {
		tp := w.cat.Type(id)
		if tp.HasFlag(item.FlagContainer) && conType == 0 {
			conType = id
		} else if !tp.HasFlag(item.FlagContainer) && !tp.HasFlag(item.FlagCumulative) && tp.HasFlag(item.FlagTake) &&
			!slices.ContainsFunc([]item.Flag{item.FlagWeapon, item.FlagShield, item.FlagBow, item.FlagThrow, item.FlagWand,
				item.FlagWearOut, item.FlagExpire, item.FlagExpireStop}, tp.HasFlag) && plain == 0 {
			plain = id
		}
	}
	if conType == 0 || plain == 0 {
		t.Fatalf("catálogo sem container (%d) ou objeto comum (%d)", conType, plain)
	}
	// put põe o objeto e devolve o novo (o que não estava no container)
	put := func(con world.Object, tp int32) world.Object {
		old := map[world.Object]bool{}
		for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
			old[o] = true
		}
		w.putType(con, tp)
		for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
			if !old[o] {
				return o
			}
		}
		t.Fatalf("putType: objeto novo não encontrado")
		return world.None
	}
	for k := 0; k < 3; k++ {
		con := w.st.MapContainer(32000+int32(k), 32020, 7)
		bag := put(con, conType)
		w.bags = append(w.bags, bag)
		if k > 0 { // uma mochila cheia (com um objeto dentro)
			w.objs = append(w.objs, put(bag, plain))
		}
		w.objs = append(w.objs, put(con, plain)) // um objeto no chão
	}
	w.bodyCon = w.bags[0]
	// as raças: o artigo, a roupa, a experiência, empurrar caixas e os objetos
	types := []int32{plain, plain, 244, 245}
	for id := int32(11); id < 400 && len(types) < 8; id++ {
		tp := w.cat.Type(id)
		for _, f := range []item.Flag{item.FlagWeapon, item.FlagThrow, item.FlagShield, item.FlagExpire} {
			if tp.HasFlag(f) {
				types = append(types, id)
				break
			}
		}
	}
	for race := int32(1); race <= mnRaces; race++ {
		d := &w.races.Data[race]
		d.Name = fmt.Sprintf("race%d", race)
		if race == 7 {
			d.Name = "a very long monster race name"
		}
		d.Article = []string{"", "a", "an"}[r.IntN(3)]
		if race == 7 { // o nome com o artigo passa de 29 letras
			d.Article = "an"
		}
		d.Outfit = creature.Outfit{ID: 1 + r.Int32N(300), Colors: [4]byte{byte(r.IntN(133)), 1, 2, 3}}
		d.ExperiencePoints = r.Int32N(5000)
		d.KickBoxes = r.IntN(2) == 0
		d.Items = nil
		for k := r.IntN(5); k > 0; k-- {
			d.Items = append(d.Items, creature.ItemData{Type: w.cat.Type(types[r.IntN(len(types))]),
				Maximum: 1 + r.Int32N(5), Probability: []int32{0, 500, 999, 1000}[r.IntN(4)]})
		}
		base := uint32(raceData) + uint32(race)*rdSize
		b := make([]byte, 0x40)
		copy(b, d.Name)
		copy(b[0x1e:], d.Article)
		binary.LittleEndian.PutUint32(b[0x24:], uint32(d.Outfit.ID))
		copy(b[0x28:], d.Outfit.Colors[:])
		binary.LittleEndian.PutUint32(b[0x38:], uint32(d.ExperiencePoints))
		w.write(base, b)
		w.write(base+0x68, []byte{byte(b01(d.KickBoxes))})
		items := make([]byte, 12*len(d.Items)+4)
		for i, it := range d.Items {
			for j, v := range []int32{it.Type.ID(), it.Maximum, it.Probability} {
				binary.LittleEndian.PutUint32(items[12*i+4*j:], uint32(v))
			}
		}
		a, err := emu.Alloc(len(items), items)
		if err != nil {
			t.Fatal(err)
		}
		w.write(base+0xd8, le32(int32(len(d.Items))))
		w.write(base+0xdc, le32(int32(a)))
	}
	// as criaturas monstro do mundo: o ninho, o mestre (nenhum ou um
	// jogador) e o alvo
	for _, c := range w.registered {
		if c.Type != creature.TypeMonster {
			continue
		}
		m := &monster.Monster{Nonplayer: npc.Nonplayer{Creature: c}, Home: r.Int32N(3)}
		if r.IntN(2) == 0 {
			for _, p := range w.registered {
				if p.Type == creature.TypePlayer {
					m.Master = p.ID
				}
			}
		}
		w.mons[c] = m
		w.writeMonster(m)
	}
	ldQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := ldQM()
		q["CreateSeq"], q["CreateRet"] = append([]int32{}, w.mnCreate...), append([]int32{}, w.mnCreateR...)
		q["CreateAtSeq"], q["CreateAtRet"] = append([]int32{}, w.createAt...), append([]int32{}, w.createAtR...)
		q["DeleteSeq"] = append([]int32{}, w.mnDelete...)
		con := map[string]any{}
		for _, m := range w.monsters {
			con[fmt.Sprintf("%d:3", m.Creature.ID)] = uint32(w.bodyCon)
		}
		q["BodyContainer"] = con
		return q
	}
	return w
}

// writeMonster escreve o estado, o ninho, o mestre e o alvo.
func (w *mnWorld) writeMonster(m *monster.Monster) {
	a := w.addr[m.Creature]
	w.write(a+ldState, le32(m.State))
	w.write(a+mnHome, append(append(le32(m.Home), le32(int32(m.Master))...), le32(int32(m.Target))...))
}

// compareMonster confere a criatura e os campos de TMonster.
func (w *mnWorld) compareMonster(where string, m *monster.Monster) {
	t := w.t
	t.Helper()
	w.compareCreature(where, m.Creature)
	a := w.addr[m.Creature]
	g := [4]uint32{w.u32(a + ldState), w.u32(a + mnHome), w.u32(a + mnHome + 4), w.u32(a + mnHome + 8)}
	e := [4]uint32{uint32(m.State), uint32(m.Home), m.Master, m.Target}
	if g != e {
		t.Fatalf("%s: State Home Master Target Go %v, original %v", where, e, g)
	}
}

// mnEnv é o mundo dos monstros.
type mnEnv struct {
	ldEnv
	w *mnWorld
}

func (e mnEnv) GetCreature(id uint32) *creature.Creature { return e.w.reg.Get(id) }
func (e mnEnv) MonsterOf(c *creature.Creature) *monster.Monster {
	m := e.w.mons[c]
	if m == nil {
		e.w.t.Fatalf("criatura %#x sem TMonster", e.w.addr[c])
	}
	return m
}
func (e mnEnv) Races() *creature.Races { return e.w.races }
func (e mnEnv) Catalog() *item.Catalog { return e.w.cat }
func (e mnEnv) BodyContainer(id uint32, pos int32) world.Object {
	for _, m := range e.w.monsters {
		if m.Creature.ID == id && pos == 3 {
			return e.w.bodyCon
		}
	}
	return world.None
}
func (e mnEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	e.w.rec(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	if r := result.Result(popInt(&e.w.mnCreate)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&e.w.mnCreateR)), result.NoError
}
func (e mnEnv) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	e.w.rec(map[string]any{"fn": "CreateAtCreature", "id": id, "type": t.ID(), "value": value})
	if r := result.Result(popInt(&e.w.createAt)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&e.w.createAtR)), result.NoError
}
func (e mnEnv) Delete(obj world.Object, count int32) result.Result {
	e.w.rec(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&e.w.mnDelete))
}
func (e mnEnv) Container(obj world.Object) world.Object        { return e.w.st.Container(obj) }
func (e mnEnv) ObjectType(obj world.Object) item.ObjectType    { return e.w.st.Type(obj) }
func (e mnEnv) FirstInContainer(con world.Object) world.Object { return e.w.st.FirstInContainer(con) }
func (e mnEnv) Random(min, max int32) int32                    { return rcEnv{e.w.rcWorld}.Random(min, max) }
func (e mnEnv) CheckCombatValues(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "CheckCombatValues", "combat": e.w.addr[c] + mnCombat})
}
func (e mnEnv) SetAttackMode(c *creature.Creature, mode uint8) {
	e.w.rec(map[string]any{"fn": "SetAttackMode", "combat": e.w.addr[c] + mnCombat, "mode": mode})
}
func (e mnEnv) ToDoWait(c *creature.Creature, ms int32) { rcEnv{e.w.rcWorld}.ToDoWait(c, ms) }
func (e mnEnv) ToDoStart(c *creature.Creature)          { rcEnv{e.w.rcWorld}.ToDoStart(c) }
func (e mnEnv) ToDoClear(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "ToDoClear", "cr": e.w.addr[c]})
}
func (e mnEnv) RotateTo(c, target *creature.Creature) {
	e.w.rec(map[string]any{"fn": "RotateTo", "cr": e.w.addr[c], "target": e.w.addr[target]})
}
func (e mnEnv) GraphicalEffect(x, y, z, effect int32) { e.w.atWorld.GraphicalEffect(x, y, z, effect) }
func (e mnEnv) NotifyMonsterhomeOfDeath(home int32) {
	e.w.rec(map[string]any{"fn": "NotifyMonsterhomeOfDeath", "home": home})
}
func (e mnEnv) DistributeExperiencePoints(c *creature.Creature, exp uint32) {
	e.w.rec(map[string]any{"fn": "DistributeExperiencePoints", "combat": e.w.addr[c] + mnCombat, "exp": exp})
}
func (e mnEnv) CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32) {
	e.w.rec(map[string]any{"fn": "CreatureMoveStimulus", "cr": e.w.addr[c], "id": id, "kind": kind})
}
func (e mnEnv) SearchFreeField(x, y, z *int32, distance int32, house uint16, jump bool) bool {
	return e.w.mvWorld.SearchFreeField(x, y, z, distance, house, jump)
}

// randomInventory sorteia os resultados dos stubs do inventário.
func (w *mnWorld) randomInventory(r *rand.Rand) {
	pick := func() int32 {
		if r.IntN(3) == 0 {
			return int32(w.objs[r.IntN(len(w.objs))])
		}
		return int32(w.objs[1]) // dentro de uma mochila
	}
	w.mnCreate, w.mnCreateR, w.createAt, w.createAtR, w.mnDelete = nil, nil, nil, nil, nil
	for k := 0; k < 30; k++ {
		fail := func() int32 {
			if r.IntN(15) == 0 {
				return []int32{3, 10, 14}[r.IntN(3)]
			}
			return 0
		}
		w.mnCreate = append(w.mnCreate, fail())
		w.createAt = append(w.createAt, fail())
		w.mnDelete = append(w.mnDelete, fail())
		w.createAtR = append(w.createAtR, pick())
		if k == 0 {
			w.mnCreateR = append(w.mnCreateR, int32(w.bags[r.IntN(len(w.bags))]))
		} else {
			w.mnCreateR = append(w.mnCreateR, pick())
		}
	}
	w.setOnMap = []int32{[]int32{1, 1, 1, 0}[r.IntN(4)]}
	w.bodyCon = w.bags[r.IntN(len(w.bags))]
}

// someCreature é uma criatura do mundo (às vezes NULL).
func (w *mnWorld) someCreature(r *rand.Rand) *creature.Creature {
	cs := append([]*creature.Creature{}, w.registered...)
	for _, m := range w.monsters {
		cs = append(cs, m.Creature)
	}
	if r.IntN(15) == 0 {
		return nil
	}
	return cs[r.IntN(len(cs))]
}

// someMaster é um mestre para o construtor: nenhum, um jogador, um
// monstro (com ou sem mestre) ou um ID que não existe.
func (w *mnWorld) someMaster(r *rand.Rand) uint32 {
	switch r.IntN(6) {
	case 0, 1:
		return 0
	case 2:
		return 0x7777
	}
	c := w.someCreature(r)
	if c == nil {
		return 0
	}
	return c.ID
}

func (w *mnWorld) aliveMonster(r *rand.Rand) *monster.Monster {
	var ms []*monster.Monster
	for _, m := range w.mons {
		if !w.destroyed[m] {
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		return nil
	}
	// a ordem do mapa muda; escolhe pelo endereço
	best := ms[0]
	k := r.IntN(len(ms))
	sorted := make([]*monster.Monster, 0, len(ms))
	for _, m := range ms {
		i := 0
		for i < len(sorted) && w.addr[sorted[i].Creature] < w.addr[m.Creature] {
			i++
		}
		sorted = append(sorted[:i], append([]*monster.Monster{m}, sorted[i:]...)...)
	}
	best = sorted[k]
	return best
}

func (w *mnWorld) mnStep(r *rand.Rand, where string) {
	t := w.t
	env := mnEnv{ldEnv{w.ldWorld}, w}
	w.randomInventory(r)
	race := []int32{1 + r.Int32N(mnRaces), 1 + r.Int32N(mnRaces), 1 + r.Int32N(mnRaces), 0, 600, 300}[r.IntN(6)]
	x, y := 32000+r.Int32N(25), 32000+r.Int32N(25)
	home := []int32{0, 0, 1 + r.Int32N(5)}[r.IntN(3)]
	switch op := r.IntN(14); {
	case op < 3: // o construtor direto
		if race < 1 || race > mnRaces {
			race = 1 + r.Int32N(mnRaces)
		}
		master := w.someMaster(r)
		a, err := w.emu.Alloc(mnSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.pushAt()
		o := call(t, w.emu, "_ZN8TMonsterC1Eiiiiim", a, race, x, y, int32(7), home, master)
		w.pending = a
		m := monster.New(race, x, y, 7, home, master, w.list, env)
		w.pending = 0
		w.adoptMonster(m)
		w.ldSame(where+" TMonster", o, nil)
		w.compareMonster(where+" TMonster", m)
	case op < 5: // CreateMonster
		master := w.someMaster(r)
		effect := r.IntN(2) == 0
		w.pushAt()
		o := call(t, w.emu, "_Z13CreateMonsteriiiiimb", race, x, y, int32(7), home, master, b01(effect))
		w.pending = o.EAX
		m := monster.CreateMonster(race, x, y, 7, home, master, effect, w.list, env)
		w.pending = 0
		if (m == nil) != (o.EAX == 0) {
			t.Fatalf("%s CreateMonster: Go %v, original %#x", where, m != nil, o.EAX)
		}
		if m != nil {
			w.adoptMonster(m)
		}
		w.ldSame(where+" CreateMonster", o, nil)
		if m != nil {
			w.compareMonster(where+" CreateMonster", m)
		}
	case op < 6: // o destrutor
		m := w.aliveMonster(r)
		if m == nil {
			return
		}
		m.Creature.IsDead = r.IntN(2) == 0
		w.write(w.addr[m.Creature]+tcDead, []byte{byte(b01(m.Creature.IsDead))})
		w.destroyed[m] = true
		o := call(t, w.emu, "_ZN8TMonsterD1Ev", w.addr[m.Creature])
		m.Destroy(w.list, env)
		w.ldSame(where+" ~TMonster", o, nil)
	default:
		m := w.aliveMonster(r)
		if m == nil {
			return
		}
		a := w.addr[m.Creature]
		m.State = []int32{0, 0, 1, 2, 6}[r.IntN(5)]
		if r.IntN(3) == 0 {
			m.Target = 0
		} else if r.IntN(2) == 0 {
			m.Target = 1234
		}
		w.writeMonster(m)
		switch op {
		case 6: // CreatureMoveStimulus
			id := uint32(0x6666)
			if c := w.someCreature(r); c != nil && r.IntN(8) != 0 {
				id = c.ID
			}
			if r.IntN(5) == 0 {
				id = m.Creature.ID
			}
			kind := []int32{0, 1, 2, 3}[r.IntN(4)]
			o := call(t, w.emu, "_ZN8TMonster20CreatureMoveStimulusEmi", a, id, kind)
			m.CreatureMoveStimulus(id, kind, env)
			w.ldSame(where+" CreatureMoveStimulus", o, nil)
		case 7: // DamageStimulus
			attacker := []uint32{0, 99, 1234}[r.IntN(3)]
			damage := []int32{0, 5, -3}[r.IntN(3)]
			o := call(t, w.emu, "_ZN8TMonster14DamageStimulusEmii", a, attacker, damage, int32(r.IntN(4)))
			m.DamageStimulus(attacker, damage, env)
			w.ldSame(where+" DamageStimulus", o, nil)
		case 8: // IsPeaceful, GetMaster e CanKickBoxes
			o := call(t, w.emu, "_ZN8TMonster10IsPeacefulEv", a)
			if g := o.EAX&0xff != 0; g != m.IsPeaceful() {
				t.Fatalf("%s IsPeaceful: Go %v, original %v", where, m.IsPeaceful(), g)
			}
			o = call(t, w.emu, "_ZN8TMonster9GetMasterEv", a)
			if o.EAX != m.GetMaster() {
				t.Fatalf("%s GetMaster: Go %d, original %d", where, m.GetMaster(), o.EAX)
			}
			o = call(t, w.emu, "_ZN8TMonster12CanKickBoxesEv", a)
			if g, e := o.EAX&0xff != 0, m.CanKickBoxes(env); g != e {
				t.Fatalf("%s CanKickBoxes: Go %v, original %v", where, e, g)
			}
			w.ldSame(where+" IsPeaceful", o, nil)
		case 9, 10: // ConvinceMonster (o mestre é um jogador ou um monstro sem mestre)
			var master *creature.Creature
			for k := 0; k < 10; k++ {
				c := w.someCreature(r)
				if c == nil || c == m.Creature {
					continue
				}
				if c.Type == creature.TypeMonster && w.mons[c].Master != 0 {
					continue
				}
				master = c
				break
			}
			slave := m.Creature
			if r.IntN(8) == 0 {
				slave = w.someCreature(r)
				if slave != nil && slave.Type == creature.TypeMonster {
					slave = nil
				}
			}
			if r.IntN(15) == 0 {
				master = nil
			}
			o := call(t, w.emu, "_Z15ConvinceMonsterP9TCreatureS0_", w.addr[master], w.addr[slave])
			monster.ConvinceMonster(master, slave, env)
			w.ldSame(where+" ConvinceMonster", o, nil)
			if master != nil {
				w.compareCreature(where+" ConvinceMonster mestre", master)
			}
		case 11: // SetTarget
			target := w.someCreature(r)
			o := call(t, w.emu, "_ZN8TMonster9SetTargetEP9TCreature", a, w.addr[target])
			m.SetTarget(target, env)
			w.ldSame(where+" SetTarget", o, nil)
		default: // ChallengeMonster
			ch := w.someCreature(r)
			mon := m.Creature
			if r.IntN(8) == 0 {
				mon = w.someCreature(r)
			}
			o := call(t, w.emu, "_Z16ChallengeMonsterP9TCreatureS0_", w.addr[ch], w.addr[mon])
			monster.ChallengeMonster(ch, mon, env)
			w.ldSame(where+" ChallengeMonster", o, nil)
		}
		w.compareMonster(where, m)
	}
	for c, m := range w.mons {
		if m.Master != 0 || c.SummonedCreatures != 0 {
			w.compareCreature(where+" (invocados)", c)
		}
	}
	w.compareList(where)
	w.compareAll(where)
}

// adoptMonster guarda o monstro novo do Go (o endereço já veio do Owner).
func (w *mnWorld) adoptMonster(m *monster.Monster) {
	c := m.Creature
	w.mons[c] = m
	w.monsters = append(w.monsters, m)
	w.bindSkills(c)
	if c.ID != 0 {
		w.cr = append(w.cr, c)
	}
}

func TestMonsterAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 120
	if testing.Short() {
		worlds, ops = 2, 60
	}
	inShards(t, 2, worlds, 4101, 79, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMnWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.mnStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
