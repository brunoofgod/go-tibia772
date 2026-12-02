package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Andar e empurrar (crnonpl.c, fatia 4b): TMonster::MovePossible,
// KickBoxes e KickCreature, no mundo dos monstros, com monstros de verdade
// (TMonster, com o objeto de criatura no mapa), caixas, paredes e campos a
// evitar; o mapa, GetCreature, CheckRight, SetSkills e o Set da vida de
// verdade, e Move, Delete, MonsterhomeInRange, os efeitos, a lista de
// combate e Death como stubs.

const (
	kbRadius = 0x288
	kbObject = 0x2d0
	kbX0     = 32002 // a área do teste: [kbX0, kbX0+kbN) × [kbY0, kbY0+kbN)
	kbY0     = 32002
	kbN      = 9
)

type kbWorld struct {
	*mnWorld
	homeSeq, moveSeq []int32
	placed           []*creature.Creature // as criaturas com o objeto no mapa
	boxes, walls     []int32              // tipos UNPASS que se movem e que não se movem
	avoid            [][2]int32           // tipos AVOID: o tipo e se é UNMOVE
}

func newKbWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *kbWorld {
	t.Helper()
	w := &kbWorld{mnWorld: newMnWorld(t, emu, r)}
	for _, fn := range []string{"_ZN8TMonster12MovePossibleEiiibb", "_ZN8TMonster9KickBoxesE6Object",
		"_ZN8TMonster12KickCreatureEP9TCreature"} {
		if err := emu.Restore(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z18MonsterhomeInRangeiiii", "_Z4Movem6ObjectS_ibS_", "_Z15GraphicalEffect6Objecti",
		"_ZN7TCombat21AddDamageToCombatListEmt", "_ZN9TCreature5DeathEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for id := int32(11); id < 1500; id++ {
		tp := w.cat.Type(id)
		if !tp.HasFlag(item.FlagBank) && tp.HasFlag(item.FlagUnpass) && !tp.HasFlag(item.FlagAvoid) {
			if tp.HasFlag(item.FlagUnmove) {
				w.walls = append(w.walls, id)
			} else {
				w.boxes = append(w.boxes, id)
			}
		}
		if !tp.HasFlag(item.FlagBank) && tp.HasFlag(item.FlagAvoid) {
			w.avoid = append(w.avoid, [2]int32{id, int32(b01(tp.HasFlag(item.FlagUnmove)))})
		}
	}
	if len(w.boxes) == 0 || len(w.avoid) == 0 {
		t.Fatalf("catálogo sem caixas (%d), paredes (%d) ou campos a evitar (%d)", len(w.boxes), len(w.walls), len(w.avoid))
	}
	// as raças: empurrar criaturas, ver invisíveis, inempurrável e as imunidades
	for race := int32(1); race <= mnRaces; race++ {
		d := &w.races.Data[race]
		d.KickCreatures, d.SeeInvisible, d.Unpushable = r.IntN(3) != 0, r.IntN(2) == 0, r.IntN(4) == 0
		d.NoBurning, d.NoPoison, d.NoEnergy = r.IntN(2) == 0, r.IntN(2) == 0, r.IntN(2) == 0
		base := uint32(raceData) + uint32(race)*rdSize
		w.write(base+0x69, []byte{byte(b01(d.KickCreatures)), byte(b01(d.SeeInvisible)), byte(b01(d.Unpushable))})
		w.write(base+0x70, []byte{byte(b01(d.NoBurning)), byte(b01(d.NoPoison)), byte(b01(d.NoEnergy))})
	}
	// a área: caixas, paredes e campos a evitar
	for k := 0; k < 25; k++ {
		x, y := int32(kbX0+r.IntN(kbN)), int32(kbY0+r.IntN(kbN))
		if !w.st.CoordinateFlag(x, y, 7, item.FlagBank) {
			continue
		}
		var tp int32
		switch r.IntN(4) {
		case 0, 1:
			tp = w.boxes[r.IntN(len(w.boxes))]
		case 2:
			if len(w.walls) == 0 {
				continue
			}
			tp = w.walls[r.IntN(len(w.walls))]
		default:
			tp = w.avoid[r.IntN(len(w.avoid))][0]
		}
		w.kbPut(w.st.MapContainer(x, y, 7), tp, 0)
	}
	// monstros na área (com o objeto de criatura)
	for k := 0; k < 8; k++ {
		x, y := int32(kbX0+r.IntN(kbN)), int32(kbY0+r.IntN(kbN))
		if !w.st.CoordinateFlag(x, y, 7, item.FlagBank) {
			continue
		}
		race := 1 + r.Int32N(mnRaces)
		a, err := emu.Alloc(mnSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.randomInventory(r)
		w.setOnMap = []int32{1}
		w.pushAt()
		o := call(t, emu, "_ZN8TMonsterC1Eiiiiim", a, race, x, y, int32(7), int32(0), int32(0))
		w.pending = a
		m := monster.New(race, x, y, 7, 0, 0, w.list, mnEnv{ldEnv{w.ldWorld}, w.mnWorld})
		w.pending = 0
		w.adoptMonster(m)
		w.ldSame(fmt.Sprintf("monstro %d", k), o, nil)
		w.placeCreature(m.Creature)
	}
	// as criaturas monstro do mundo de base não são TMonster (o MovePossible
	// virtual delas é o de TCreature): viram NPCs nos dois lados
	for _, c := range w.registered {
		if c.Type == creature.TypeMonster {
			c.Type = creature.TypeNPC
			w.write(w.addr[c]+0x28c, le32(int32(creature.TypeNPC)))
			delete(w.mons, c)
		}
	}
	// dois jogadores e um NPC a mais (o mundo pode não ter)
	for k := 0; k < 3; k++ {
		c := w.newCreature(r, fmt.Sprintf("extra %d", k))
		c.Type, c.Race = creature.TypePlayer, 0
		id := uint32(3000 + k)
		if k == 2 {
			c.Type, id = creature.TypeNPC, creature.FirstNonplayerID+uint32(900+k)
		}
		c.Outfit = creature.Outfit{ID: 128}
		w.fields(c)
		w.same("SetID", call(t, emu, "_ZN9TCreature5SetIDEm", w.addr[c], id))
		w.reg.SetID(c, id)
		w.registered = append(w.registered, c)
	}
	// jogadores e NPCs do mundo na área
	for _, c := range w.registered {
		if c.Type == creature.TypeMonster {
			continue
		}
		p := world.Point{X: int32(kbX0 + r.IntN(kbN)), Y: int32(kbY0 + r.IntN(kbN)), Z: 7}
		if !w.st.CoordinateFlag(p.X, p.Y, 7, item.FlagBank) {
			continue
		}
		c.Position = p
		w.write(w.addr[c]+tcPos, append(append(le32(c.Position.X), le32(c.Position.Y)...), le32(7)...))
		if r.IntN(3) == 0 { // invisível
			c.Outfit = creature.Outfit{}
			w.write(w.addr[c]+tcOutfit, make([]byte, 8))
		}
		w.placeCreature(c)
	}
	// zonas de proteção (o IsProtectionZone do mundo de ataque é um stub)
	for k := 0; k < 6; k++ {
		w.pz[fmt.Sprintf("%d,%d,%d", kbX0+r.IntN(kbN), kbY0+r.IntN(kbN), 7)] = true
	}
	mnQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := mnQM()
		q["MonsterhomeInRangeSeq"] = append([]int32{}, w.homeSeq...)
		q["MoveSeq"] = append([]int32{}, w.moveSeq...)
		return q
	}
	return w
}

// kbPut põe um objeto nos dois lados (SetObject).
func (w *kbWorld) kbPut(con world.Object, tp int32, value uint32) world.Object {
	o := call(w.t, w.emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)),
		int(value))
	obj := w.st.Put(con, w.cat.Type(tp), value)
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("SetObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("SetObject", o)
	return obj
}

// placeCreature põe o objeto da criatura no campo dela.
func (w *kbWorld) placeCreature(c *creature.Creature) {
	p := c.Position
	c.Object = w.kbPut(w.st.MapContainer(p.X, p.Y, p.Z), item.CreatureContainer, c.ID)
	w.getCreature[fmt.Sprint(uint32(c.Object))] = w.addr[c] // o stub de GetCreature(Object)
	w.placed = append(w.placed, c)
	w.write(w.addr[c]+kbObject, le32(int32(c.Object)))
}

// kbEnv é o mundo de andar e empurrar.
type kbEnv struct {
	mnEnv
	w *kbWorld
}

func (e kbEnv) Print(level int32, text string)      { rcEnv{e.w.rcWorld}.Print(level, text) }
func (e kbEnv) IsProtectionZone(x, y, z int32) bool { return e.w.atWorld.IsProtectionZone(x, y, z) }
func (e kbEnv) IsHouse(x, y, z int32) bool          { return e.w.st.IsHouse(x, y, z) }
func (e kbEnv) MonsterhomeInRange(home, x, y, z int32) bool {
	e.w.rec(map[string]any{"fn": "MonsterhomeInRange", "home": home, "x": x, "y": y, "z": z})
	if len(e.w.homeSeq) == 0 {
		return true
	}
	return popInt(&e.w.homeSeq) != 0
}
func (e kbEnv) CreatureByObject(obj world.Object) *creature.Creature { return e.w.reg.GetByObject(obj) }
func (e kbEnv) CheckRight(id uint32, right int32) bool               { return e.w.CheckRight(id, right) }
func (e kbEnv) FirstObject(x, y, z int32) world.Object               { return e.w.st.FirstObject(x, y, z) }
func (e kbEnv) Next(obj world.Object) world.Object                   { return e.w.st.Next(obj) }
func (e kbEnv) Exists(obj world.Object) bool                         { return e.w.st.Exists(obj) }
func (e kbEnv) ObjectCoordinates(obj world.Object) (x, y, z int32) {
	return e.w.st.Coordinates(obj)
}
func (e kbEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return e.w.st.CoordinateFlag(x, y, z, f)
}
func (e kbEnv) MapContainer(x, y, z int32) world.Object { return e.w.st.MapContainer(x, y, z) }
func (e kbEnv) Move(id uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "Move", "cr": id, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return result.Result(popInt(&e.w.moveSeq))
}
func (e kbEnv) ObjectEffect(obj world.Object, effect int32) {
	e.w.rec(map[string]any{"fn": "GraphicalEffect", "obj": uint32(obj), "effect": effect})
}
func (e kbEnv) AddDamageToCombatList(c *creature.Creature, attacker uint32, damage uint16) {
	e.w.rec(map[string]any{"fn": "AddDamageToCombatList", "combat": e.w.addr[c] + mnCombat, "attacker": attacker,
		"damage": uint32(damage)})
}
func (e kbEnv) Death(c *creature.Creature) result.Result {
	e.w.rec(map[string]any{"fn": "CreatureDeath", "cr": e.w.addr[c]})
	return result.NoError
}

// randomMonster sorteia o estado, o alvo, o mestre, o ninho, o raio, o
// início e a velocidade de m.
func (w *kbWorld) randomMonster(r *rand.Rand, m *monster.Monster) {
	c := m.Creature
	m.State = []int32{0, 1, 2, 5, 6, 6, 5}[r.IntN(7)]
	m.Target = 0
	if r.IntN(3) != 0 {
		if o := w.someCreature(r); o != nil {
			m.Target = o.ID
		} else {
			m.Target = 4321
		}
	}
	m.Master = 0
	if r.IntN(4) == 0 {
		if o := w.someCreature(r); o != nil && o != c && (o.Type != creature.TypeMonster || w.mons[o].Master == 0) {
			m.Master = o.ID
		}
	}
	m.Home = []int32{0, 1, 2}[r.IntN(3)]
	w.writeMonster(m)
	c.Start = world.Point{X: kbX0 + r.Int32N(kbN), Y: kbY0 + r.Int32N(kbN), Z: 7}
	c.Radius = []int32{0, 1, 2, 5, 1 << 30}[r.IntN(5)]
	w.write(w.addr[c]+tcStart, append(append(le32(c.Start.X), le32(c.Start.Y)...), le32(7)...))
	w.write(w.addr[c]+kbRadius, le32(c.Radius))
	g := c.Skills.Skills[skill.NrGoStrength]
	g.Act = []int32{70, 70, 70, -1, 0}[r.IntN(5)]
	w.write(w.skAddr[g]+20, le32(g.Act))
}

func (w *kbWorld) kbStep(r *rand.Rand, where string) {
	t := w.t
	env := kbEnv{mnEnv{ldEnv{w.ldWorld}, w.mnWorld}, w}
	var ms []*monster.Monster
	for _, m := range w.monsters {
		if !w.destroyed[m] && m.Creature.Object != world.None {
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		return
	}
	m := ms[r.IntN(len(ms))]
	for _, o := range ms { // os outros também (os empurrados)
		if r.IntN(2) == 0 {
			w.randomMonster(r, o)
		}
	}
	w.randomMonster(r, m)
	c, a := m.Creature, w.addr[m.Creature]
	w.homeSeq, w.moveSeq = nil, nil
	for k := 0; k < 300; k++ {
		w.homeSeq = append(w.homeSeq, []int32{1, 1, 1, 0}[r.IntN(4)])
		mv := int32(0)
		if r.IntN(12) == 0 {
			mv = []int32{1, 3, 14}[r.IntN(3)]
		}
		w.moveSeq = append(w.moveSeq, mv)
	}
	w.rights = map[string]bool{}
	for _, o := range w.registered {
		if r.IntN(3) == 0 {
			w.rights[fmt.Sprintf("%d:74", o.ID)] = true
		}
	}
	w.randomInventory(r)
	w.pushAt()
	switch r.IntN(6) {
	case 0: // KickBoxes de um objeto da área (às vezes um que não existe)
		x, y := int32(kbX0+r.IntN(kbN)), int32(kbY0+r.IntN(kbN))
		obj := w.st.FirstObject(x, y, 7)
		for obj != world.None && w.st.Next(obj) != world.None && r.IntN(2) == 0 {
			obj = w.st.Next(obj)
		}
		if obj == world.None || r.IntN(10) == 0 {
			obj = world.Object(0x7fffff)
		}
		o := call(t, w.emu, "_ZN8TMonster9KickBoxesE6Object", a, w.objArg(obj))
		m.KickBoxes(obj, env)
		w.ldSame(where+" KickBoxes", o, nil)
	case 1: // KickCreature de um monstro da área (às vezes NULL ou não monstro)
		var target *creature.Creature
		switch r.IntN(8) {
		case 0:
		case 1:
			target = w.someCreature(r)
			if target != nil && target.Type == creature.TypeMonster && w.mons[target] != nil &&
				!containsMonster(ms, w.mons[target]) {
				target = nil
			}
		default:
			target = ms[r.IntN(len(ms))].Creature
		}
		o := call(t, w.emu, "_ZN8TMonster12KickCreatureEP9TCreature", a, w.addr[target])
		ok := m.KickCreature(target, env)
		if g := o.EAX&0xff != 0; g != ok {
			t.Fatalf("%s KickCreature: Go %v, original %v", where, ok, g)
		}
		w.ldSame(where+" KickCreature", o, nil)
	default: // MovePossible num campo vizinho (às vezes longe ou em outro andar)
		x, y, z := c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1, int32(7)
		exec, jump := r.IntN(2) == 0, r.IntN(2) == 0
		switch r.IntN(10) {
		case 0:
			z = 6
		case 1:
			x, y = int32(kbX0+r.IntN(kbN)), int32(kbY0+r.IntN(kbN))
		case 2, 3: // o campo de uma criatura (com o monstro fugindo, com alvo)
			if len(w.placed) > 0 {
				o := w.placed[r.IntN(len(w.placed))]
				x, y = o.Position.X, o.Position.Y
				m.State, m.Target = []int32{5, 6}[r.IntN(2)], []uint32{4321, 4321, o.ID}[r.IntN(3)]
				w.writeMonster(m)
			}
		case 4: // ao lado do mestre
			if mc := w.reg.Get(m.Master); mc != nil && mc.Position.Z == 7 {
				x, y = mc.Position.X+r.Int32N(3)-1, mc.Position.Y+r.Int32N(3)-1
				m.State, c.Radius, exec = 1, 1<<30, true
				w.writeMonster(m)
				w.write(a+kbRadius, le32(c.Radius))
			}
		}
		o := call(t, w.emu, "_ZN8TMonster12MovePossibleEiiibb", a, x, y, z, b01(exec), b01(jump))
		ok, res := m.MovePossible(x, y, z, exec, jump, env)
		if res != result.NoError {
			if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
				t.Fatalf("%s MovePossible: Go lançou %d, original %v", where, res, o.Thrown)
			}
			o.Thrown = nil
		} else if o.Thrown != nil {
			t.Fatalf("%s MovePossible: o original lançou %v", where, o.Thrown)
		} else if g := o.EAX&0xff != 0; g != ok {
			var objs []string
			for ob := w.st.FirstObject(x, y, z); ob != world.None; ob = w.st.Next(ob) {
				tp := w.st.Type(ob)
				objs = append(objs, fmt.Sprintf("%d(bank %v unpass %v avoid %v)", tp.ID(), tp.HasFlag(item.FlagBank), tp.HasFlag(item.FlagUnpass), tp.HasFlag(item.FlagAvoid)))
			}
			t.Fatalf("%s MovePossible([%d,%d,%d], %v): Go %v, original %v; estado %d home %d raio %d início %v pos %v go %d pz %v casa %v objs %v erros %q saída %v",
				where, x, y, z, exec, ok, g, m.State, m.Home, c.Radius, c.Start, c.Position, c.Skills.Skills[skill.NrGoStrength].Act,
				w.atWorld.IsProtectionZone(x, y, z), w.st.IsHouse(x, y, z), objs, o.Errors(), o.Output)
		}
		w.ldSame(where+" MovePossible", o, nil)
	}
	for _, o := range ms {
		w.compareMonster(where, o)
	}
	_ = binary.LittleEndian
}

func containsMonster(ms []*monster.Monster, m *monster.Monster) bool {
	for _, x := range ms {
		if x == m {
			return true
		}
	}
	return false
}

func TestMonsterMoveAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 150
	if testing.Short() {
		worlds, ops = 2, 60
	}
	inShards(t, 2, worlds, 5101, 83, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newKbWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.kbStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
