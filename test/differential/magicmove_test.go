package differential

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As magias de mover do magic.c (fatia 5a): Teleport, TeleportToCreature,
// TeleportPlayerToMe, MagicRope e MagicClimbing (as duas), no mundo dos
// campos, com Move, IdentifyPlayer, GetMarkPosition, MovePossible, os
// efeitos e as mensagens como stubs, e o SearchFreeField, as casas e o
// mapa de verdade.

const mvRopeSpot = 286

type mvWorld struct {
	*mfWorld
	ident        [][2]any // [código, *creature.Creature]
	marks        map[string][3]int32
	movePossible map[string]bool
	climbAnswer  bool // o que o stub de TCreature::MovePossible responde
	logs         []string
}

func newMvWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mvWorld {
	t.Helper()
	w := &mvWorld{mfWorld: newMfWorld(t, emu, r), marks: map[string][3]int32{}, movePossible: map[string]bool{}}
	for _, fn := range []string{"_Z14IdentifyPlayerPcbbRP7TPlayer", "_Z15GetMarkPositionPcRiS0_S0_",
		"_ZN9TCreature12MovePossibleEiiibb", "_ZN7TPlayer12MovePossibleEiiibb", "_ZN8TMonster12MovePossibleEiiibb",
		"_ZN4TNPC12MovePossibleEiiibb", "_Z15GraphicalEffect6Objecti", "_Z23AnnounceChangedCreaturemi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for k := 0; k < 25; k++ {
		x, y := 32001+r.Int32N(19), 32001+r.Int32N(19)
		w.putType(w.st.MapContainer(x, y, 7), mvRopeSpot)
	}
	for _, c := range w.registered { // os buracos de corda onde estão as criaturas
		if w.st.Exists(c.Object) && r.IntN(2) == 0 {
			x, y, z := w.st.Coordinates(c.Object)
			w.putType(w.st.MapContainer(x, y, z), mvRopeSpot)
		}
	}
	// como no original: o objeto é de jogador se o GetCreature(Object) do
	// stub dá uma criatura do tipo jogador
	w.info.IsPlayerObject = func(o world.Object) bool {
		a, ok := w.getCreature[fmt.Sprint(uint32(o))]
		if !ok {
			return false
		}
		for _, c := range w.registered {
			if any(w.addr[c]) == a {
				return c.Type == creature.TypePlayer
			}
		}
		return false
	}
	mfQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := mfQM()
		var ident [][2]any
		for _, x := range w.ident {
			var a uint32
			if c, _ := x[1].(*creature.Creature); c != nil {
				a = w.addr[c]
			}
			ident = append(ident, [2]any{x[0], a})
		}
		marks := map[string][3]int32{}
		for k, v := range w.marks {
			marks[k] = v
		}
		var mp []string
		for k, v := range w.movePossible {
			if v {
				mp = append(mp, k)
			}
		}
		m["IdentifyPlayer"], m["Marks"], m["MovePossible"] = ident, marks, mp
		// o MovePossible de TCreature (a escalada pergunta no máximo um campo)
		m["MovePossibleSeq"] = []int32{int32(b01(w.climbAnswer))}
		return m
	}
	return w
}

// O MoveEnv do teste.
func (w *mvWorld) SearchFreeField(x, y, z *int32, maxDist int32, houseID uint16, jump bool) bool {
	return w.info.SearchFreeField(x, y, z, maxDist, houseID, jump)
}
func (w *mvWorld) IdentifyPlayer(name string, exact, ignoreGM bool) (int32, *creature.Creature) {
	w.rec(map[string]any{"fn": "IdentifyPlayer", "name": name, "exact": b01(exact), "ignoreGM": b01(ignoreGM)})
	if len(w.ident) == 0 {
		return -1, nil
	}
	x := w.ident[0]
	w.ident = w.ident[1:]
	c, _ := x[1].(*creature.Creature)
	return x[0].(int32), c
}
func (w *mvWorld) MarkPosition(name string) (int32, int32, int32, bool) {
	w.rec(map[string]any{"fn": "GetMarkPosition", "name": name})
	p, ok := w.marks[name]
	return p[0], p[1], p[2], ok
}
func (w *mvWorld) MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) bool {
	w.rec(map[string]any{"fn": "MovePossible", "cr": w.addr[c], "x": x, "y": y, "z": z, "execute": b01(execute),
		"jump": b01(jump)})
	return w.movePossible[fmt.Sprintf("%d,%d,%d", x, y, z)]
}
func (w *mvWorld) AnnounceChangedCreature(id uint32, kind int32) { w.AnnounceChanged(id, kind) }
func (w *mvWorld) ObjectEffect(obj world.Object, effect int32) {
	w.tcWorld.GraphicalEffect(obj, effect)
}
func (w *mvWorld) Log(name, text string) { w.logs = append(w.logs, name+": "+text) }

// mvParam sorteia o parâmetro do teleporte.
func (w *mvWorld) mvParam(r *rand.Rand, actor *creature.Creature) *string {
	a := actor.Position
	var s string
	switch r.IntN(14) {
	case 0:
		return nil
	case 1:
		s = []string{"up", "UP", "Down", "down", "upp"}[r.IntN(5)]
	case 2:
		s = []string{"fast", "FASTEST", "slow", "Normal", "fas"}[r.IntN(5)]
	case 3, 4:
		s = fmt.Sprintf("%d,%d,%d", r.Int32N(7)-3, r.Int32N(7)-3, []int32{0, 0, 1, -1}[r.IntN(4)])
	case 5:
		s = fmt.Sprintf("%d,%d,%d", a.X+r.Int32N(9)-4, a.Y+r.Int32N(9)-4, 7)
	case 6:
		s = fmt.Sprintf("[%d,%d,%d]", a.X+r.Int32N(9)-4, a.Y+r.Int32N(9)-4, []int32{7, 7, 6}[r.IntN(3)])
	case 7:
		s = []string{" 2, -1 ,0", "+2,+1,0", "1,2", "1,2,", "-,1,1", "99999,1,1", "1,99999999999,0", "[1,1,0", "1;1;0",
			"4294967298,0,0", "-2147483649,1,0"}[r.IntN(11)]
	case 8:
		s = fmt.Sprintf("%d,%d,%d", 30000+r.Int32N(4000), 30000+r.Int32N(4000), r.Int32N(16))
	case 9, 10:
		names := []string{"Thais", "Carlin", "Nowhere"}
		s = names[r.IntN(len(names))]
	case 11:
		s = ""
	default:
		s = []string{"abc", "Thais ", "1"}[r.IntN(3)]
	}
	return &s
}

// mvName sorteia o nome e a resposta do IdentifyPlayer.
func (w *mvWorld) mvName(r *rand.Rand, actor, victim *creature.Creature) *string {
	w.ident = nil
	switch r.IntN(8) {
	case 0:
		return nil
	case 1:
		s := ""
		return &s
	}
	switch r.IntN(6) {
	case 0:
		w.ident = [][2]any{{int32(-1), nil}}
	case 1:
		w.ident = [][2]any{{int32(-2), victim}}
	case 2:
		w.ident = [][2]any{{int32(3), nil}}
	case 3:
		w.ident = [][2]any{{int32(0), actor}}
	default:
		w.ident = [][2]any{{int32(0), victim}}
	}
	s := []string{"Someone", "a b"}[r.IntN(2)]
	return &s
}

func (w *mvWorld) mvStep(r *rand.Rand, where string) {
	t := w.t
	// o ator está no mapa (sem objeto, o original lê coordenadas que não
	// foram escritas)
	var onMap []*creature.Creature
	for _, c := range w.registered {
		if w.st.Exists(c.Object) {
			onMap = append(onMap, c)
		}
	}
	actor := onMap[r.IntN(len(onMap))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	if !w.st.Exists(actor.Object) { // o ataque à distância pode tê-lo tirado do mapa
		return
	}
	w.worldType = []int32{0, 1, 2}[r.IntN(3)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	actor.Direction = []int32{0, 1, 2, 3, 0, 1, 2, 3, 4}[r.IntN(9)]
	if r.IntN(2) == 0 {
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(9)-4, actor.Position.Y+r.Int32N(9)-4
	}
	for _, right := range []int32{14, 50, 51, 52, 53, 54, 56, 58} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(4) != 0
	}
	w.marks = map[string][3]int32{"Thais": {actor.Position.X + r.Int32N(5) - 2, actor.Position.Y + r.Int32N(5) - 2, 7}}
	if r.IntN(3) == 0 {
		w.marks["Carlin"] = [3]int32{32010, 32010, []int32{7, 6}[r.IntN(2)]}
	}
	// os MovePossible da escalada: os campos em volta, acima e abaixo
	w.movePossible = map[string]bool{}
	x, y, _ := w.st.Coordinates(actor.Object)
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for _, z := range []int32{6, 8} {
				w.movePossible[fmt.Sprintf("%d,%d,%d", x+dx, y+dy, z)] = r.IntN(3) != 0
			}
		}
	}
	w.writeCombat(actor)
	w.fields(actor)
	w.fields(victim)
	w.setSkill(actor, 3, []int32{0, 50, 500}[r.IntN(3)], 1000) // a mana
	w.setSkill(actor, 22, 100, 200)                            // a alma
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			k := fmt.Sprintf("%d,%d,7", x, y)
			w.pz[k] = w.st.IsProtectionZone(x, y, 7) || r.IntN(15) == 0
		}
	}
	w.moveSeq = []int32{[]int32{0, 0, 0, 23}[r.IntN(4)]}
	var name *string
	op := r.IntN(10)
	dir := climbDir(r)
	w.climbAnswer = false
	if dir != nil {
		dx, dy := x, y
		switch actor.Direction {
		case 0:
			dy--
		case 1:
			dx++
		case 2:
			dy++
		case 3:
			dx--
		}
		for word, z := range map[string]int32{"up": 6, "down": 8} {
			if strings.EqualFold(*dir, word) {
				w.climbAnswer = w.movePossible[fmt.Sprintf("%d,%d,%d", dx, dy, z)]
			}
		}
	}
	if op == 1 || op == 2 {
		name = w.mvName(r, actor, victim)
	}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	str := func(s *string) any {
		if s == nil {
			return int32(0)
		}
		return emuclient.Str(*s)
	}
	mana, soul := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)]
	var o emuclient.Result
	var res result.Result
	switch op {
	case 0, 7, 8, 9:
		p := w.mvParam(r, actor)
		where += fmt.Sprintf(" Teleport(%v, %q)", actor.Position, deref(p))
		o = call(t, w.emu, "_Z8TeleportP9TCreaturePc", aa, str(p))
		res = w.magic.Teleport(ga, p, w)
	case 1:
		where += fmt.Sprintf(" TeleportToCreature(%q, %v)", deref(name), w.ident)
		o = call(t, w.emu, "_Z18TeleportToCreatureP9TCreaturePc", aa, str(name))
		res = w.magic.TeleportToCreature(ga, name, w)
	case 2:
		where += fmt.Sprintf(" TeleportPlayerToMe(%q, %v)", deref(name), w.ident)
		o = call(t, w.emu, "_Z18TeleportPlayerToMeP9TCreaturePc", aa, str(name))
		res = w.magic.TeleportPlayerToMe(ga, name, w)
	case 3:
		where += fmt.Sprintf(" MagicRope(%d,%d)", mana, soul)
		o = call(t, w.emu, "_Z9MagicRopeP9TCreatureii", aa, mana, soul)
		res = w.magic.MagicRope(ga, mana, soul, w)
	case 4, 5:
		d := dir
		where += fmt.Sprintf(" MagicClimbing(dir %d, %d,%d, %q)", actor.Direction, mana, soul, deref(d))
		o = call(t, w.emu, "_Z13MagicClimbingP9TCreatureiiPc", aa, mana, soul, str(d))
		res = w.magic.MagicClimbing(ga, mana, soul, d, w)
	default:
		d := dir
		where += fmt.Sprintf(" MagicClimbing(dir %d, %q)", actor.Direction, deref(d))
		o = call(t, w.emu, "_Z13MagicClimbingP9TCreaturePc", aa, str(d))
		res = w.magic.MagicClimbingCommand(ga, d, w)
	}
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if !slices.Equal(logs, w.logs) {
		t.Fatalf("%s: logs Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	w.sameAt(where, res, o, actor, victim)
	w.compareImpactSkills(where+" ator", actor)
}

func climbDir(r *rand.Rand) *string {
	if r.IntN(10) == 0 {
		return nil
	}
	s := []string{"up", "down", "Up", "DOWN", "sideways", "", "u"}[r.IntN(7)]
	return &s
}

func deref(s *string) string {
	if s == nil {
		return "<NULL>"
	}
	return *s
}

func TestMagicMovesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 441, 442, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMvWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.mvStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
