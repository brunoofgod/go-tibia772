package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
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
	w := &tqWorld{newAtWorld(t, emu, r)}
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
	switch r.IntN(11) {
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
