package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os eventos de movimento (moveuse.c, fatia 7): MovementEvent,
// SeparationEvent e CollisionEvent, no mundo de usar, com ClearField,
// MoveAllObjects, MoveOneObject e o mapa de verdade, e HandleEvent, Move,
// Delete, Change e GraphicalEffect como stubs.

var eventsSrv = use2Srv + fmt.Sprintf(`TypeID = 169
Name = "a pressure plate"
Flags = {CollisionEvent, SeparationEvent, Unmove}
TypeID = 170
Name = "a magic ball"
Flags = {MovementEvent, Take}
TypeID = 171
Name = "a teleport"
Flags = {TeleportAbsolute, Unmove}
Attributes = {AbsTeleportEffect=11}
TypeID = 172
Name = "a stair"
Flags = {TeleportRelative, Unmove}
Attributes = {RelTeleportDisplacement=%d, RelTeleportEffect=12}
TypeID = 173
Name = "a broken open level door"
Flags = {LevelDoor, Unmove}
Attributes = {LevelDoorTarget=148}
TypeID = 174
Name = "an open quest door without target"
Flags = {QuestDoor, Unmove}
TypeID = 175
Name = "a trap"
Flags = {CollisionEvent, Take}
TypeID = 176
Name = "a stone"
Flags = {SeparationEvent, Take}
`, kernel.PackRelativeCoordinate(1, 1, 0))

const (
	evPlate    = 169
	evBall     = 170
	evTeleport = 171
	evStair    = 172
	evTrap     = 175
	evStone    = 176
)

// evEnv é o mundo dos eventos.
type evEnv struct{ us2Env }

func (e evEnv) GraphicalEffectAt(x, y, z, effect int32) {
	e.w.rec(map[string]any{"fn": "GraphicalEffectAt", "x": x, "y": y, "z": z, "effect": effect})
}

// evField sorteia um campo que dá para o teletransporte relativo (+1, +1).
func (w *us2World) evField(r *rand.Rand) (x, y int32, con world.Object) {
	x, y = 32000+r.Int32N(9), 32000+r.Int32N(3)
	return x, y, w.st.MapContainer(x, y, 7)
}

// evFill põe no campo coisas que disparam (ou não) os eventos.
func (w *us2World) evFill(r *rand.Rand, con world.Object) {
	for n := r.IntN(4); n > 0; n-- {
		tp := []int32{evPlate, evTrap, evStone, coinType, 104, 148, 151, 173, 174, evTeleport, evStair, usBackpack}[r.IntN(12)]
		o := w.append(con, tp)
		if tp == evTeleport {
			x, y, _ := w.evField(r)
			w.setAttr(o, item.InstanceAbsTeleportDestination, kernel.PackAbsoluteCoordinate(x, y, 7))
		}
	}
}

func (w *us2World) evStep(r *rand.Rand, where string) {
	t := w.t
	env := evEnv{us2Env{usEnv{mlEnv{w.mlWorld}, w.usWorld}, w}}
	fail := func(n, p int) []int32 {
		var s []int32
		for k := 0; k < n; k++ {
			v := int32(0)
			if r.IntN(p) == 0 {
				v = []int32{4, 8, 10, 14, -1}[r.IntN(5)]
			}
			s = append(s, v)
		}
		return s
	}
	w.moveSq, w.delSq, w.changeSq = fail(30, 4), fail(30, 6), fail(1, 6)
	w.eventSq = nil
	for k := 0; k < 30; k++ {
		w.eventSq = append(w.eventSq, int32(r.IntN(2)))
	}
	var o emuclient.Result
	res := result.NoError
	switch k := r.IntN(3); k {
	case 0: // MovementEvent
		obj := w.usPut(r, []int32{evBall, evBall, usBackpack, coinType}[r.IntN(4)])
		if r.IntN(10) == 0 {
			obj = w.usAny(r)
		}
		pick := func() world.Object {
			switch r.IntN(6) {
			case 0:
				return w.usAny(r)
			case 1:
				return w.usPut(r, []int32{usChest, 101}[r.IntN(2)]) // 101 só tem CHEST
			case 2:
				return w.box(r, boxType)
			}
			_, _, con := w.evField(r)
			return con
		}
		start, dest := pick(), pick()
		where += fmt.Sprintf(" MovementEvent(%d, %d, %d)", obj, start, dest)
		w.us2QM()
		o = call(t, w.emu, "_Z13MovementEvent6ObjectS_S_", w.objArg(obj), w.objArg(start), w.objArg(dest))
		res = moveuse.MovementEvent(obj, start, dest, env)
	case 1: // SeparationEvent
		_, _, con := w.evField(r)
		w.evFill(r, con)
		var obj world.Object
		switch r.IntN(4) {
		case 0:
			obj = w.us[r.IntN(len(w.us))].obj
			con = w.st.Container(obj)
			w.evFill(r, con)
		case 1:
			obj = w.append(con, evStone)
		case 2:
			obj = w.append(con, evPlate)
		default:
			obj = w.append(con, coinType)
		}
		w.evFill(r, con)
		switch r.IntN(12) {
		case 0, 1:
			con = w.box(r, boxType)
		case 2:
			con = world.Object(12345678)
		}
		if r.IntN(12) == 0 {
			obj = world.Object(12345678)
		}
		where += fmt.Sprintf(" SeparationEvent(%d, %d)", obj, con)
		w.us2QM()
		o = call(t, w.emu, "_Z15SeparationEvent6ObjectS_", w.objArg(obj), w.objArg(con))
		res = moveuse.SeparationEvent(obj, con, env)
	default: // CollisionEvent
		_, _, con := w.evField(r)
		w.evFill(r, con)
		var obj world.Object
		switch r.IntN(5) {
		case 0:
			obj = w.us[r.IntN(len(w.us))].obj
			con = w.st.Container(obj)
			w.evFill(r, con)
		case 1:
			obj = w.append(con, evTeleport)
			x, y, _ := w.evField(r)
			w.setAttr(obj, item.InstanceAbsTeleportDestination, kernel.PackAbsoluteCoordinate(x, y, 7))
		case 2:
			obj = w.append(con, evStair)
		case 3:
			obj = w.append(con, evTrap)
		default:
			obj = w.append(con, []int32{coinType, 104, evStone}[r.IntN(3)])
		}
		w.evFill(r, con)
		switch r.IntN(12) {
		case 0, 1:
			con = w.box(r, boxType)
		case 2:
			con = world.Object(12345678)
		}
		if r.IntN(12) == 0 {
			obj = world.Object(12345678)
		}
		where += fmt.Sprintf(" CollisionEvent(%d, %d)", obj, con)
		w.us2QM()
		o = call(t, w.emu, "_Z14CollisionEvent6ObjectS_", w.objArg(obj), w.objArg(con))
		res = moveuse.CollisionEvent(obj, con, env)
	}
	w.mlCompare(where, o, res)
}

func TestMoveUseEventsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 12, 300
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 9801, 137, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newUs2WorldSrv(t, emu, r, eventsSrv)
			for i := 0; i < ops; i++ {
				w.evStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
