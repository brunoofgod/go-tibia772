package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A fila de ações de cract.c (fatia 1): ToDoClear, ToDoStop, ToDoAdd,
// ToDoStart, ToDoYield, ToDoWait, ToDoTalk, ToDoChangeState, ToDoRotate,
// ToDoAttack e CalculateDelay, no mundo do ataque, com o aviso ao cliente
// e o estado dos NPCs como stubs; as strings dinâmicas são as de verdade.

const (
	tcToDoList = 0x2d4 // vector<TToDoEntry>: +8 o primeiro índice, +0xc o espaço, +0x30 os dados
	toDoSize   = 24
)

type tqWorld struct {
	*atWorld
	crFields [][2]int32 // os campos com objetos de criatura
}

func newTQWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tqWorld {
	t.Helper()
	w := &tqWorld{atWorld: newAtWorldSkip(t, emu, r, map[string]bool{"_ZN9TCreature6ToDoGoEiiibi": true})}
	// os chãos com WAYPOINTS (e alguns sem, bloqueados, em chamas, ou só
	// uma peça sem chão) em volta
	for z := int32(7); z <= 7; z++ {
		for x := int32(32000); x <= 32020; x++ {
			for y := int32(32000); y <= 32020; y++ {
				if w.st.CoordinateFlag(x, y, z, item.FlagBank) {
					continue
				}
				switch k := r.IntN(14); {
				case k < 12:
					w.putType(w.st.MapContainer(x, y, z), []int32{259, 259, 259, 259, 259, 260, 261, 262, 110}[r.IntN(9)])
				case k == 12:
					w.putType(w.st.MapContainer(x, y, z), 240)
				}
			}
		}
	}
	// objetos de criatura com os IDs das criaturas do hash (para empurrá-las)
	for k := 0; k < 4; k++ {
		x, y := 32001+r.Int32N(18), 32001+r.Int32N(18)
		if w.st.FirstObjectOfType(x, y, 7, w.cat.Type(item.CreatureContainer)) != world.None {
			continue // uma criatura só por campo (o teste não arruma a ordem delas)
		}
		con := w.st.MapContainer(x, y, 7)
		id := w.registered[r.IntN(len(w.registered))].ID
		obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
		w.getCreature[fmt.Sprint(uint32(obj))] = w.addr[w.reg.Get(id)] // o stub de GetCreature(Object)
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(item.CreatureContainer)), int(id))
		w.same("SetObject", o)
	}
	for x := int32(32000); x <= 32020; x++ {
		for y := int32(32000); y <= 32020; y++ {
			if w.st.FirstObjectOfType(x, y, 7, w.cat.Type(item.CreatureContainer)) != world.None {
				w.crFields = append(w.crFields, [2]int32{x, y})
			}
		}
	}
	w.info.Creature = func(id uint32) *objectinfo.Creature {
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		return &objectinfo.Creature{Object: c.Object, Player: c.Type == creature.TypePlayer, Name: c.Name,
			X: c.Position.X, Y: c.Position.Y, Z: c.Position.Z}
	}
	w.errs = nil
	for _, fn := range []string{"_Z12SendSnapbackP11TConnection", "_Z14ChangeNPCStateP9TCreatureib"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// O ToDoEnv do teste.
func (w *tqWorld) SendSnapback(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendSnapback", "conn": w.conn[c]})
}
func (w *tqWorld) AddDynamicString(s string) uint32 { return w.st.AddText(s) }
func (w *tqWorld) DeleteDynamicString(n uint32)     { w.st.DeleteText(n) }
func (w *tqWorld) ChangeNPCState(c *creature.Creature, state int32, stimulus bool) {
	w.rec(map[string]any{"fn": "ChangeNPCState", "cr": w.addr[c], "state": state, "stimulus": b01(stimulus)})
}

// O ToDoGo e o MovePossible de verdade (o da base, que as criaturas do
// teste têm).
func (w *tqWorld) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result {
	return w.reg.ToDoGo(c, x, y, z, dest, maxSteps, w)
}
func (w *tqWorld) MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) bool {
	return c.MovePossible(w.st, w.info.JumpPossible, x, y, z, execute, jump)
}

// Os objetos do cliente (info.c, de verdade dos dois lados).
// No corpo, GetObject usa o GetBodyObject, que no mundo do combate é stub
// (os objetos de w.body); aqui, o mesmo.
func (w *tqWorld) GetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object {
	if x == 0xffff && y >= 1 && y <= 10 {
		obj := w.body[fmt.Sprintf("%d:%d", id, y)]
		if obj == world.None || t.ID() != 0 && w.st.Type(obj).ID() != t.ID() {
			return world.None
		}
		return obj
	}
	return w.info.Object(id, x, y, z, rnum, t)
}
func (w *tqWorld) ObjectInRange(id uint32, obj world.Object, rng int32) bool {
	return w.info.InRange(id, obj, rng)
}

// clientObject sorteia o código de um objeto do cliente: um campo com algo
// (o de cima, ou o primeiro de um tipo), o corpo (que não chega a ele) ou
// nada. Devolve x, y, z, rnum e o tipo.
func (w *tqWorld) clientObject(r *rand.Rand, c *creature.Creature) (int32, int32, int32, int32, int32) {
	switch r.IntN(14) {
	case 10, 11, 12, 13: // no corpo (o que o stub de GetBodyObject dá), ou um campo com criatura
		if r.IntN(2) == 0 {
			y := 1 + r.Int32N(10)
			tp := int32(0)
			if obj := w.body[fmt.Sprintf("%d:%d", c.ID, y)]; obj != world.None && r.IntN(2) == 0 {
				tp = w.st.Type(obj).ID()
			}
			return 0xffff, y, 0, 0, tp
		}
		f := w.crFields[r.IntN(len(w.crFields))]
		if r.IntN(2) == 0 { // o primeiro objeto de criatura do campo
			return f[0], f[1], 7, 0, item.CreatureContainer
		}
		return f[0], f[1], 7, -1, []int32{0, item.CreatureContainer}[r.IntN(2)]
	case 0: // nada, um código inválido, ou uma janela de quem não é jogador (as criaturas
		// do teste não têm o TPlayer, com as janelas)
		y := []int32{0, 20, 64}[r.IntN(3)]
		if y == 64 && c.Type == creature.TypePlayer {
			y = 20
		}
		return 0xffff, y, 0, 0, 0
	case 1:
		return c.Position.X + r.Int32N(5) - 2, c.Position.Y + r.Int32N(5) - 2, 7, -1, 0
	}
	x, y := 32001+r.Int32N(18), 32001+r.Int32N(18)
	if r.IntN(2) == 0 {
		x, y = c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1
	}
	obj := w.st.FirstObject(x, y, 7)
	n := r.IntN(3)
	for ; n > 0 && obj != world.None && w.st.Next(obj) != world.None; n-- {
		obj = w.st.Next(obj)
	}
	tp := int32(0)
	if obj != world.None {
		tp = w.st.Type(obj).ID()
	}
	if r.IntN(3) == 0 {
		return x, y, []int32{7, 7, 6, 8}[r.IntN(4)], -1, []int32{0, tp}[r.IntN(2)]
	}
	return x, y, 7, int32(r.IntN(3)), tp
}

// vec devolve o primeiro índice, o espaço e os dados do vector de c (o
// header: +0 e +4 os índices já tocados, +8 o primeiro, +0xc o espaço,
// +0x10 o bloco, +0x14 se tem valor inicial, +0x18 ele, +0x30 os dados).
func (w *tqWorld) vec(c *creature.Creature) (start, space int32, data uint32) {
	h := w.addr[c] + tcToDoList
	return int32(w.u32(h + 8)), int32(w.u32(h + 0xc)), w.u32(h + 0x30)
}

func (w *tqWorld) entryAddr(c *creature.Creature, i int32) uint32 {
	start, _, data := w.vec(c)
	return data + uint32(i-start)*toDoSize
}

func toDoBytes(e creature.ToDoEntry) []byte {
	b := le32(int32(e.Code))
	for _, v := range e.Data {
		b = append(b, le32(int32(v))...)
	}
	return b
}

// addText guarda s nas duas tabelas de strings.
func (w *tqWorld) addText(s string) uint32 {
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
	if n := w.st.AddText(s); n != o.EAX {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return o.EAX
}

// randomEntry sorteia uma ação, com os campos do tipo dela.
func (w *tqWorld) randomEntry(r *rand.Rand) creature.ToDoEntry {
	e := creature.ToDoEntry{Code: creature.ToDoType(r.IntN(10))}
	for i := range e.Data {
		e.Data[i] = r.Uint32N(5)
	}
	switch e.Code {
	case creature.TDWait:
		e.Data[0] = w.ms - 100 + r.Uint32N(400)
	case creature.TDGo:
		e.Data[0], e.Data[1], e.Data[2] = 32000+r.Uint32N(10), 32000+r.Uint32N(10), 7
	case creature.TDTalk:
		e.Data[0] = w.addText(fmt.Sprintf("fala %d", r.IntN(100)))
		e.Data[2] = 0
		if r.IntN(2) == 0 {
			e.Data[2] = w.addText("Ana")
		}
		e.Data[3] = uint32(r.IntN(2))
	}
	return e
}

// randomToDo sorteia a fila de c (até o último índice tocado do vector:
// os outros o original não guarda quando cresce) e os tempos.
func (w *tqWorld) randomToDo(r *rand.Rand, c *creature.Creature) {
	space := int32(w.u32(w.addr[c]+tcToDoList+4)) + 1
	if space <= 0 {
		w.t.Fatalf("vector de %s sem espaço (%d)", c.Name, space)
	}
	c.ToDoList = make([]creature.ToDoEntry, space)
	for i := int32(0); i < space; i++ {
		c.ToDoList[i] = creature.ToDoEntry{Code: creature.ToDoType(r.IntN(10)), Data: [5]uint32{r.Uint32N(9), r.Uint32N(2)}}
	}
	c.NrToDo = r.Int32N(min(space, 6) + 1)
	if r.IntN(5) == 0 { // a fila cheia: a próxima ação faz o vector crescer
		c.NrToDo = space
	}
	for i := int32(0); i < c.NrToDo; i++ {
		c.ToDoList[i] = w.randomEntry(r)
	}
	c.ActToDo = r.Int32N(c.NrToDo + 1)
	if c.ActToDo == space { // a posição nova do vector não tem valor inicial: lixo no original
		c.ActToDo--
	}
	c.LockToDo, c.Stop = r.IntN(2) == 0, r.IntN(4) == 0
	for i := int32(0); i < space; i++ {
		w.write(w.entryAddr(c, i), toDoBytes(c.ToDoList[i]))
	}
	near := func() uint32 { return w.ms - 300 + r.Uint32N(900) }
	c.EarliestWalkTime, c.EarliestMultiuseTime, c.EarliestSpellTime = near(), near(), near()
	c.EarliestAttackTime = near()
	w.writeCombat(c)
	w.fields(c)
}

// compareToDo confere a fila de c: o que cada tipo usa das ações em uso.
func (w *tqWorld) compareToDo(where string, c *creature.Creature) {
	w.t.Helper()
	for i := int32(0); i < c.NrToDo; i++ {
		a := w.entryAddr(c, i)
		code := creature.ToDoType(w.u32(a))
		var got [5]uint32
		for k := range got {
			got[k] = w.u32(a + 4 + uint32(4*k))
		}
		e := c.ToDoList[i]
		n := map[creature.ToDoType]int{creature.TDWait: 1, creature.TDGo: 3, creature.TDRotate: 1, creature.TDTalk: 3,
			creature.TDChangeState: 1, creature.TDAttack: 0, creature.TDUse: 3, creature.TDTurn: 1, creature.TDTrade: 2,
			creature.TDMove: 5}
		k, ok := n[e.Code]
		if !ok {
			k = 5
		}
		want := e.Data
		if e.Code == creature.TDTalk && byte(got[3]) != byte(want[3]) {
			w.t.Fatalf("%s: ToDoList[%d] CheckSpamming Go %d, original %d", where, i, want[3], byte(got[3]))
		}
		if code != e.Code || fmt.Sprint(got[:k]) != fmt.Sprint(want[:k]) {
			w.t.Fatalf("%s: ToDoList[%d] Go %d %v, original %d %v", where, i, e.Code, want[:k], code, got[:k])
		}
	}
}

func (w *tqWorld) tdStep(r *rand.Rand, where string) {
	t := w.t
	c := w.registered[r.IntN(len(w.registered))]
	tg := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, c, tg)
	w.randomToDo(r, c)
	a := w.addr[c]
	var o emuclient.Result
	res, ret, hasRet := result.NoError, uint32(0), false
	after := func() {}
	switch r.IntN(22) {
	case 0:
		where += " ToDoClear()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoClearEv", a)
		ret, hasRet = uint32(b01(w.reg.ToDoClear(c, w))), true
		o.EAX &= 0xff
	case 1:
		where += " ToDoStop()"
		o = call(t, w.emu, "_ZN9TCreature8ToDoStopEv", a)
		w.reg.ToDoStop(c, w)
	case 2:
		e := w.randomEntry(r)
		where += fmt.Sprintf(" ToDoAdd(%v)", e)
		o = call(t, w.emu, "_ZN9TCreature7ToDoAddER10TToDoEntry", a, emuclient.Bytes(toDoBytes(e)))
		w.reg.ToDoAdd(c, e, w)
	case 3:
		where += " ToDoStart()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoStartEv", a)
		w.reg.ToDoStart(c, w)
	case 4:
		where += " ToDoYield()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoYieldEv", a)
		w.reg.ToDoYield(c, w)
	case 5:
		ms := r.Int32N(600) - 100
		where += fmt.Sprintf(" ToDoWait(%d)", ms)
		o = call(t, w.emu, "_ZN9TCreature8ToDoWaitEi", a, ms)
		w.reg.ToDoWait(c, ms, w)
	case 6:
		mode := r.Int32N(10)
		text := []string{"oi", "", "hi there"}[r.IntN(3)]
		var to *string
		args := []any{a, mode, int32(0), emuclient.Str(text), int32(r.IntN(2))}
		if r.IntN(2) == 0 {
			s := []string{"Bob", ""}[r.IntN(2)]
			to, args[2] = &s, emuclient.Str(s)
		}
		where += fmt.Sprintf(" ToDoTalk(%d, %v, %q)", mode, to != nil, text)
		o = call(t, w.emu, "_ZN9TCreature8ToDoTalkEiPcS0_b", args...)
		w.reg.ToDoTalk(c, mode, to, &text, args[4] == int32(1), w)
	case 7:
		s := r.Int32N(6)
		where += fmt.Sprintf(" ToDoChangeState(%d)", s)
		o = call(t, w.emu, "_ZN9TCreature15ToDoChangeStateEi", a, s)
		w.reg.ToDoChangeState(c, s, w)
	case 8:
		d := r.Int32N(7) - 1
		where += fmt.Sprintf(" ToDoRotate(%d)", d)
		o = call(t, w.emu, "_ZN9TCreature10ToDoRotateEi", a, d)
		res = w.reg.ToDoRotate(c, d, w)
	case 11, 12, 13:
		c.Position.X, c.Position.Y, c.Position.Z = 32006+r.Int32N(9), 32006+r.Int32N(9), 7
		w.fields(c)
		x, y, z := c.Position.X+r.Int32N(21)-10, c.Position.Y+r.Int32N(21)-10, c.Position.Z
		switch r.IntN(8) {
		case 0, 1: // perto
			x, y = c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1
		case 2: // na beira do quadrado
			vis := []int32{7, 10}[b01(c.Type != creature.TypePlayer)]
			x, y = c.Position.X+[]int32{-vis, vis}[r.IntN(2)], c.Position.Y+r.Int32N(2*vis+1)-vis
		case 3: // outro andar
			z = []int32{6, 7, 8}[r.IntN(3)]
		}
		if c.NrToDo > 0 && r.IntN(3) == 0 { // o destino do último passo
			if e := c.ToDoList[c.NrToDo-1]; e.Code == creature.TDGo {
				x, y, z = int32(e.Data[0]), int32(e.Data[1]), int32(e.Data[2])
			}
		}
		dest, steps := r.IntN(2) == 0, []int32{1, 3, 100, 0}[r.IntN(4)]
		where += fmt.Sprintf(" ToDoGo(%d,%d,%d,%v,%d)", x, y, z, dest, steps)
		o = call(t, w.emu, "_ZN9TCreature6ToDoGoEiiibi", a, x, y, z, b01(dest), steps)
		res = w.reg.ToDoGo(c, x, y, z, dest, steps, w)
	case 14, 15: // o TShortway direto, com o quadrado e a criatura que o ToDoGo nunca dá
		vx, vy := []int32{7, 3, 1, 0, -1, 101, 100}[r.IntN(7)], []int32{7, 2, 0, 101}[r.IntN(4)]
		var cr any = a
		var gc *creature.Creature = c
		if r.IntN(6) == 0 {
			cr, gc = int32(0), nil
		}
		c.Position.X, c.Position.Y, c.Position.Z = 32006+r.Int32N(9), 32006+r.Int32N(9), 7
		w.fields(c)
		x, y := c.Position.X+r.Int32N(9)-4, c.Position.Y+r.Int32N(9)-4
		dest, steps := r.IntN(2) == 0, []int32{1, 3, 100}[r.IntN(3)]
		where += fmt.Sprintf(" TShortway(%d,%d).Calculate(%d,%d,%v,%d)", vx, vy, x, y, dest, steps)
		buf, err := w.emu.Alloc(0x24, nil)
		if err != nil {
			t.Fatal(err)
		}
		sw := w.reg.NewShortway(gc, vx, vy, w)
		ctor, dtor := []string{"_ZN9TShortwayC1EP9TCreatureii", "_ZN9TShortwayC2EP9TCreatureii"}[r.IntN(2)], []string{"_ZN9TShortwayD1Ev", "_ZN9TShortwayD2Ev"}[r.IntN(2)]
		w.same(where+" TShortway", call(t, w.emu, ctor, buf, cr, vx, vy))
		ret, hasRet = uint32(b01(sw.Calculate(x, y, dest, steps))), true
		o = call(t, w.emu, "_ZN9TShortway9CalculateEiibi", buf, x, y, b01(dest), steps)
		o.EAX &= 0xff
		after = func() { w.same(where+" ~TShortway", call(t, w.emu, dtor, buf)) }
	case 16, 17, 18, 19, 20, 21:
		c.Position.X, c.Position.Y, c.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), []int32{7, 7, 7, 7, 6, 8}[r.IntN(6)]
		w.fields(c)
		x, y, z, rnum, tp := w.clientObject(r, c)
		ot := emuclient.Bytes(le32(tp))
		dx, dy, dz := c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, []int32{7, 7, 7, 6}[r.IntN(4)]
		count := uint8(r.IntN(3))
		obj := w.st.FirstObject(x, y, 7)
		switch r.IntN(5) {
		case 0:
			obj = world.Object(9999999)
		case 1:
			f := w.crFields[r.IntN(len(w.crFields))]
			obj = w.st.FirstObjectOfType(f[0], f[1], 7, w.cat.Type(item.CreatureContainer))
		}
		switch k := []int{0, 0, 0, 1, 2, 2, 2, 3, 4, 5}[r.IntN(10)]; k {
		case 0:
			where += fmt.Sprintf(" ToDoMove(%d,%d,%d,%d,%d → %d,%d,%d ×%d)", x, y, z, tp, rnum, dx, dy, dz, count)
			o = call(t, w.emu, "_ZN9TCreature8ToDoMoveEiii10ObjectTypehiiih", a, x, y, z, ot, rnum&0xff, dx, dy, dz, int32(count))
			res = w.reg.ToDoMove(c, x, y, z, w.cat.Type(tp), uint8(rnum), dx, dy, dz, count, w)
		case 1:
			where += fmt.Sprintf(" ToDoMove(%d → %d,%d,%d ×%d)", obj, dx, dy, dz, count)
			o = call(t, w.emu, "_ZN9TCreature8ToDoMoveE6Objectiiih", a, emuclient.Bytes(le32(int32(obj))), dx, dy, dz, int32(count))
			res = w.reg.ToDoMoveObject(c, obj, dx, dy, dz, count, w)
		case 2:
			if r.IntN(2) == 0 { // o objeto de cima, que se pega
				rnum, tp, ot = -1, 0, emuclient.Bytes(le32(0))
			}
			partner := []uint32{0, 0x40000999, w.registered[r.IntN(len(w.registered))].ID, w.registered[r.IntN(len(w.registered))].ID}[r.IntN(4)]
			where += fmt.Sprintf(" ToDoTrade(%d,%d,%d,%d,%d, %d)", x, y, z, tp, rnum, partner)
			o = call(t, w.emu, "_ZN9TCreature9ToDoTradeEiii10ObjectTypehm", a, x, y, z, ot, rnum&0xff, partner)
			res = w.reg.ToDoTrade(c, x, y, z, w.cat.Type(tp), uint8(rnum), partner, w)
		case 3:
			x2, y2, z2, rnum2, tp2 := w.clientObject(r, c)
			extra := uint8(r.IntN(4))
			where += fmt.Sprintf(" ToDoUse(%d, %d,%d,%d,%d,%d, %d, %d,%d,%d,%d,%d)", count, x, y, z, tp, rnum, extra, x2, y2, z2, tp2, rnum2)
			o = call(t, w.emu, "_ZN9TCreature7ToDoUseEhiii10ObjectTypehhiiiS0_h", a, int32(count), x, y, z, ot, rnum&0xff,
				int32(extra), x2, y2, z2, emuclient.Bytes(le32(tp2)), rnum2&0xff)
			res = w.reg.ToDoUse(c, count, x, y, z, w.cat.Type(tp), uint8(rnum), extra, x2, y2, z2, w.cat.Type(tp2), uint8(rnum2), w)
		case 4:
			obj2 := w.st.FirstObject(dx, dy, 7)
			if r.IntN(4) == 0 {
				obj2 = world.Object(9999998)
			}
			where += fmt.Sprintf(" ToDoUse(%d, %d, %d)", count, obj, obj2)
			o = call(t, w.emu, "_ZN9TCreature7ToDoUseEh6ObjectS0_", a, int32(count), emuclient.Bytes(le32(int32(obj))),
				emuclient.Bytes(le32(int32(obj2))))
			res = w.reg.ToDoUseObjects(c, count, obj, obj2, w)
		default:
			where += fmt.Sprintf(" ToDoTurn(%d,%d,%d,%d,%d)", x, y, z, tp, rnum)
			o = call(t, w.emu, "_ZN9TCreature8ToDoTurnEiii10ObjectTypeh", a, x, y, z, ot, rnum&0xff)
			res = w.reg.ToDoTurn(c, x, y, z, w.cat.Type(tp), uint8(rnum), w)
		}
	case 9:
		where += " ToDoAttack()"
		o = call(t, w.emu, "_ZN9TCreature10ToDoAttackEv", a)
		res = w.reg.ToDoAttack(c, w)
	default:
		where += " CalculateDelay()"
		o = call(t, w.emu, "_ZN9TCreature14CalculateDelayEv", a)
		ret, hasRet = uint32(w.reg.CalculateDelay(c, w)), true
	}
	if hasRet && ret != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, int32(ret), int32(o.EAX))
	}
	w.sameAt(where, res, o, c, c)
	after()
	w.compareToDo(where, c)
	w.compareQueue(where)
	if r.IntN(4) == 0 {
		w.compareStrings(where)
	}
}

// compareStrings limpa os textos apagados nos dois lados (o apagado só é
// reaproveitado depois da limpeza) e confere o número do próximo texto.
func (w *tqWorld) compareStrings(where string) {
	for _, err := range w.strs.Cleanup() {
		w.log.Error(err.Error())
	}
	w.same(where+" CleanupDynamicStrings", call(w.t, w.emu, "_Z21CleanupDynamicStringsv"))
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str("probe"))
	if n := w.st.AddText("probe"); n != o.EAX {
		w.t.Fatalf("%s: texto novo Go %d, original %d", where, n, o.EAX)
	}
	w.same(where+" AddDynamicString", o)
}

func TestToDoAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 30
	if testing.Short() {
		worlds = 3
	}
	inShards(t, 2, worlds, 391, 392, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTQWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.tdStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
