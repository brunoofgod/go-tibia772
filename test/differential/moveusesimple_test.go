package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As ações simples das regras (moveuse.c, fatia 3): CreateObject,
// ChangeObject, MoveOneObject, MoveAllObjects, DeleteAllObjects, ClearField
// e TextEffect, no mundo de reagir, com o mapa, os objetos, CoordinateFlag,
// JumpPossible e GetObjectCreatureID de verdade, e Create,
// CreateAtCreature, Change, Move, Delete, a busca de jogadores, GetPlayer,
// a posição da conexão e SendTalk como stubs (com os RESULT sorteados).

type msWorld struct {
	*rcWorld
	objs                      []world.Object
	cons                      []world.Object // containers (do mapa, comuns e do corpo)
	fields                    [][3]int32
	createSeq, createRet      []int32
	createAtSeq, createAtRet  []int32
	changeSeq, moveSq, delSeq []int32
	players                   map[uint32]uint32 // ID -> TPlayer do teste
	conns                     map[uint32]uint32 // ID -> conexão
	connPos                   map[uint32][3]int32
	found                     []uint32
}

func newMsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *msWorld {
	t.Helper()
	w := &msWorld{rcWorld: newRcWorld(t, emu, r), players: map[uint32]uint32{}, conns: map[uint32]uint32{},
		connPos: map[uint32][3]int32{}}
	for _, fn := range []string{"_Z6Create6Object10ObjectTypem", "_Z16CreateAtCreaturem10ObjectTypem",
		"_Z6Change6Object10ObjectTypem", "_Z4Movem6ObjectS_ibS_", "_Z6Delete6Objecti", "_ZN14TFindCreaturesC1Eiiiii",
		"_ZN14TFindCreatures7getNextEv", "_Z9GetPlayerm", "_ZN11TConnection11GetPositionERiS0_S0_",
		"_Z8SendTalkP11TConnectionmPciiiiS1_"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z12JumpPossibleiiib", "_Z19GetObjectCreatureID6Object", "_Z11GetPlayerm"} {
		_ = emu.Restore(fn)
	}
	// os objetos: os dos campos e o que há nos containers
	var walk func(con world.Object, depth int)
	walk = func(con world.Object, depth int) {
		for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
			w.objs = append(w.objs, o)
			tp := w.st.Type(o)
			switch {
			case tp.IsCreature() && depth == 0: // os containers do corpo
				for b := w.st.FirstInContainer(o); b != world.None; b = w.st.Next(b) {
					w.cons = append(w.cons, b)
				}
			case tp.HasFlag(item.FlagContainer) && !tp.IsCreature() && depth < 3:
				w.cons = append(w.cons, o)
				walk(o, depth+1)
			case tp.HasFlag(item.FlagCumulative) && r.IntN(2) == 0: // uma pilha
				v := uint32(2 + r.IntN(9))
				w.st.SetAttribute(o, item.InstanceAmount, v)
				w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o), int32(item.InstanceAmount), v))
			}
		}
	}
	for x := int32(32000); x < 32012; x++ {
		for y := int32(32000); y < 32012; y++ {
			w.fields = append(w.fields, [3]int32{x, y, 7})
			con := w.st.MapContainer(x, y, 7)
			if r.IntN(4) == 0 {
				w.cons = append(w.cons, con)
			}
			walk(con, 0)
		}
	}
	// os jogadores do teste: um TPlayer com a conexão em +0x318
	for _, c := range w.registered {
		a, err := emu.Alloc(0x320, nil)
		if err != nil {
			t.Fatal(err)
		}
		conn := uint32(0x9100 + 16*len(w.players))
		if r.IntN(4) == 0 {
			conn = 0
		}
		w.write(a+0x318, le32(int32(conn)))
		w.players[c.ID], w.conns[c.ID] = a, conn
	}
	rcQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := rcQM()
		seq := func(s []int32) []int32 { return append([]int32{}, s...) }
		q["CreateSeq"], q["CreateRet"] = seq(w.createSeq), seq(w.createRet)
		q["CreateAtSeq"], q["CreateAtRet"] = seq(w.createAtSeq), seq(w.createAtRet)
		q["ChangeTypeSeq"], q["MoveSeq"], q["DeleteSeq"] = seq(w.changeSeq), seq(w.moveSq), seq(w.delSeq)
		pl, pos := map[string]any{}, map[string]any{}
		for id, a := range w.players {
			pl[fmt.Sprint(id)] = a
		}
		for c, p := range w.connPos {
			pos[fmt.Sprint(c)] = []int32{p[0], p[1], p[2]}
		}
		q["GetPlayer"], q["ConnPosition"] = pl, pos
		q["TFindCreatures"] = append([]uint32{}, w.found...)
		return q
	}
	return w
}

// msEnv é o mundo das ações simples.
type msEnv struct{ w *msWorld }

func (e msEnv) Error(text string)                            { e.w.errs = append(e.w.errs, text) }
func (e msEnv) Exists(obj world.Object) bool                 { return e.w.st.Exists(obj) }
func (e msEnv) Type(obj world.Object) item.ObjectType        { return e.w.st.Type(obj) }
func (e msEnv) Container(obj world.Object) world.Object      { return e.w.st.Container(obj) }
func (e msEnv) Next(obj world.Object) world.Object           { return e.w.st.Next(obj) }
func (e msEnv) Coordinates(obj world.Object) (x, y, z int32) { return e.w.st.Coordinates(obj) }
func (e msEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.w.st.Attribute(obj, a)
}
func (e msEnv) MapContainer(x, y, z int32) world.Object      { return e.w.st.MapContainer(x, y, z) }
func (e msEnv) MapContainerOf(obj world.Object) world.Object { return e.w.st.MapContainerOf(obj) }
func (e msEnv) ObjectCreatureID(obj world.Object) uint32     { return e.w.info.CreatureID(obj) }
func (e msEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return e.w.st.CoordinateFlag(x, y, z, f)
}
func (e msEnv) JumpPossible(x, y, z int32, avoid bool) bool {
	return e.w.info.JumpPossible(x, y, z, avoid)
}
func (e msEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	e.w.rec(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	if r := result.Result(popInt(&e.w.createSeq)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&e.w.createRet)), result.NoError
}
func (e msEnv) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	e.w.rec(map[string]any{"fn": "CreateAtCreature", "id": id, "type": t.ID(), "value": value})
	if r := result.Result(popInt(&e.w.createAtSeq)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&e.w.createAtRet)), result.NoError
}
func (e msEnv) Change(obj world.Object, t item.ObjectType, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "ChangeType", "obj": uint32(obj), "type": t.ID(), "value": value})
	return result.Result(popInt(&e.w.changeSeq))
}
func (e msEnv) Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "Move", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return result.Result(popInt(&e.w.moveSq))
}
func (e msEnv) Delete(obj world.Object, count int32) result.Result {
	e.w.rec(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&e.w.delSeq))
}
func (e msEnv) FindPlayers(rx, ry, x, y int32) []uint32 {
	e.w.rec(map[string]any{"fn": "TFindCreatures", "rx": uint32(rx), "ry": uint32(ry), "cx": x, "cy": y, "mask": 1})
	return e.w.found
}
func (e msEnv) PlayerConnection(id uint32) (any, bool) {
	if _, ok := e.w.players[id]; !ok || e.w.conns[id] == 0 {
		return nil, false
	}
	return e.w.conns[id], true
}
func (e msEnv) ConnectionPosition(conn any) (x, y, z int32) {
	p := e.w.connPos[conn.(uint32)]
	return p[0], p[1], p[2]
}
func (e msEnv) SendTalk(conn any, id uint32, name string, mode, x, y, z int32, text string) {
	e.w.rec(map[string]any{"fn": "SendTalkAt", "conn": conn.(uint32), "stmt": id, "name": name, "mode": mode,
		"x": x, "y": y, "z": z, "text": fromLatin1(text)})
}

func (w *msWorld) someObj(r *rand.Rand) world.Object {
	if r.IntN(15) == 0 {
		return world.None
	}
	return w.objs[r.IntN(len(w.objs))]
}

func (w *msWorld) someType(r *rand.Rand) item.ObjectType {
	return w.st.Type(w.objs[r.IntN(len(w.objs))])
}

func (w *msWorld) msStep(r *rand.Rand, where string) {
	t := w.t
	env := msEnv{w}
	fail := func() int32 {
		if r.IntN(5) == 0 {
			return []int32{3, 4, 8, 10, 31, 14}[r.IntN(6)]
		}
		return 0
	}
	w.createSeq, w.createRet, w.createAtSeq, w.createAtRet, w.changeSeq, w.moveSq, w.delSeq = nil, nil, nil, nil, nil, nil, nil
	for k := 0; k < 40; k++ {
		w.createSeq = append(w.createSeq, fail())
		w.createAtSeq = append(w.createAtSeq, fail())
		w.changeSeq = append(w.changeSeq, fail())
		w.moveSq = append(w.moveSq, fail())
		w.delSeq = append(w.delSeq, fail())
		w.createRet = append(w.createRet, int32(w.someObj(r)))
		w.createAtRet = append(w.createAtRet, int32(w.someObj(r)))
	}
	w.found = nil
	for id := range w.players {
		if r.IntN(2) == 0 {
			w.found = append(w.found, id)
		}
	}
	for id, c := range w.conns {
		if c != 0 {
			w.connPos[c] = [3]int32{32000 + r.Int32N(10), 32000 + r.Int32N(10), []int32{7, 7, 6, 5, 8, 9}[r.IntN(6)]}
		}
		_ = id
	}
	w.pushAt()
	var o emuclient.Result
	switch r.IntN(7) {
	case 0: // CreateObject
		con := w.cons[r.IntN(len(w.cons))]
		tp, value := w.someType(r), r.Uint32N(5)
		o = call(t, w.emu, "_Z12CreateObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(tp.ID())), int(value))
		g := moveuse.CreateObject(con, tp, value, env)
		if e := world.Object(o.OutInt(0)); e != g {
			t.Fatalf("%s CreateObject: Go %d, original %d", where, g, e)
		}
		w.same(where+" CreateObject", o)
	case 1: // ChangeObject
		obj, tp, value := w.someObj(r), w.someType(r), r.Uint32N(5)
		o = call(t, w.emu, "_Z12ChangeObject6Object10ObjectTypem", w.objArg(obj), emuclient.Bytes(le32(tp.ID())), int(value))
		res := moveuse.ChangeObject(obj, tp, value, env)
		w.sameResult(where+" ChangeObject", o, res)
	case 2: // MoveOneObject
		obj, con := w.someObj(r), w.cons[r.IntN(len(w.cons))]
		if r.IntN(6) == 0 {
			con = w.someObj(r)
		}
		o = call(t, w.emu, "_Z13MoveOneObject6ObjectS_", w.objArg(obj), w.objArg(con))
		res := moveuse.MoveOneObject(obj, con, env)
		w.sameResult(where+" MoveOneObject", o, res)
	case 3, 4: // MoveAllObjects e DeleteAllObjects a partir de um objeto de um campo
		f := w.fields[r.IntN(len(w.fields))]
		obj := w.st.FirstObject(f[0], f[1], f[2])
		if r.IntN(2) == 0 && obj != world.None {
			obj = w.st.Next(obj)
		}
		except := w.someObj(r)
		if r.IntN(2) == 0 && obj != world.None && w.st.Next(obj) != world.None {
			except = w.st.Next(obj)
		}
		flag := r.IntN(2) == 0
		if r.IntN(2) == 0 {
			g := w.fields[r.IntN(len(w.fields))]
			dest := w.st.MapContainer(g[0], g[1], g[2])
			if r.IntN(8) == 0 {
				dest = w.someObj(r)
			}
			o = call(t, w.emu, "_Z14MoveAllObjects6ObjectS_S_b", w.objArg(obj), w.objArg(dest), w.objArg(except), b01(flag))
			moveuse.MoveAllObjects(obj, dest, except, flag, env)
			w.sameResult(where+" MoveAllObjects", o, result.NoError)
		} else {
			o = call(t, w.emu, "_Z16DeleteAllObjects6ObjectS_b", w.objArg(obj), w.objArg(except), b01(flag))
			moveuse.DeleteAllObjects(obj, except, flag, env)
			w.sameResult(where+" DeleteAllObjects", o, result.NoError)
		}
	case 5: // ClearField
		f := w.fields[r.IntN(len(w.fields))]
		obj := w.st.FirstObject(f[0], f[1], f[2])
		if r.IntN(10) == 0 {
			obj = world.None
		}
		except := w.someObj(r)
		o = call(t, w.emu, "_Z10ClearField6ObjectS_", w.objArg(obj), w.objArg(except))
		moveuse.ClearField(obj, except, env)
		w.sameResult(where+" ClearField", o, result.NoError)
	default: // TextEffect
		x, y, z := 32000+r.Int32N(10), 32000+r.Int32N(10), []int32{7, 7, 6, 8}[r.IntN(4)]
		radius := []int32{1, 7, 8, 20, 30, 31, 100}[r.IntN(7)]
		text := "Hmm."
		var tp *string
		var targ any = emuclient.Str(text)
		if r.IntN(10) == 0 {
			targ = 0
		} else {
			tp = &text
		}
		o = call(t, w.emu, "_Z10TextEffectPciiii", targ, x, y, z, radius)
		moveuse.TextEffect(tp, x, y, z, radius, env)
		w.sameResult(where+" TextEffect", o, result.NoError)
	}
}

// sameResult confere o RESULT que escapou e as chamadas.
func (w *msWorld) sameResult(where string, o emuclient.Result, res result.Result) {
	t := w.t
	t.Helper()
	if res != result.NoError {
		if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
			t.Fatalf("%s: Go lançou %d, original %v", where, res, o.Thrown)
		}
		o.Thrown = nil
	}
	w.same(where, o)
}

func TestMoveUseSimpleActionsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 500
	if testing.Short() {
		worlds, ops = 2, 250
	}
	inShards(t, 2, worlds, 9201, 107, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMsWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.msStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
