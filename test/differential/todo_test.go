package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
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

type tqWorld struct{ *atWorld }

func newTQWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tqWorld {
	t.Helper()
	w := &tqWorld{newAtWorldSkip(t, emu, r, map[string]bool{"_ZN9TCreature6ToDoGoEiiibi": true})}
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
			creature.TDChangeState: 1, creature.TDAttack: 0}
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
	switch r.IntN(16) {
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
