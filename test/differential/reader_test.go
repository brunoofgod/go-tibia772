package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/readerthread"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de leitura (reader.c, fatia 1): as filas das ordens e das
// respostas e as ordens (o fim, o setor, o personagem), com as funções de
// verdade e os semáforos e o DelayThread registrados no emulador (a espera
// pela vaga solta respostas, como o jogo faria). O teste compara as
// chamadas, os erros, os ponteiros, as entradas inseridas e as tiradas.

const (
	rdOrders  = 0xeb42440
	rdReplies = 0xeb433e0
	rdPtr     = 0xeb446a0 // OrderW, OrderR, ReplyW, ReplyR
	rdSemE    = 0xeb446c0
	rdSemF    = 0xeb44720
)

type rd1World struct {
	t     *testing.T
	emu   *emuclient.Client
	q     *readerthread.Queues
	errs  []string
	calls []string
	data  map[int32][]byte // as respostas Go pelo índice, para ler o ponteiro do original
	buf   uint32
	drain [][]int32 // as vagas que cada DelayThread solta
}

func (w *rd1World) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *rd1World) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *rd1World) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

type rd1Sem struct {
	w    *rd1World
	addr uint32
}

func (s rd1Sem) Down() { s.w.rec(map[string]any{"fn": "Semaphore::down", "sem": s.addr}) }
func (s rd1Sem) Up()   { s.w.rec(map[string]any{"fn": "Semaphore::up", "sem": s.addr}) }

func (w *rd1World) delay(s, us int32) {
	w.rec(map[string]any{"fn": "DelayThread", "s": s, "ms": us})
	if len(w.drain) > 0 {
		w.q.ReplyRead = w.drain[0][0]
		w.drain = w.drain[1:]
	}
}

func (w *rd1World) ptrs() [4]int32 {
	b := w.get(rdPtr, 16)
	var p [4]int32
	for i := range p {
		p[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return p
}

func (w *rd1World) setPtrs(r *rand.Rand) {
	ow, rw := 300+r.Int32N(1000), 300+r.Int32N(1000) // negativos dariam índices fora do anel (UB no original)
	or, rr := ow-[]int32{0, 3, 199, 200, 201}[r.IntN(5)], rw-[]int32{0, 3, 199, 200, 203}[r.IntN(5)]
	w.q.OrderWrite, w.q.OrderRead, w.q.ReplyWrite, w.q.ReplyRead = ow, or, rw, rr
	w.put(rdPtr, w3le(uint32(ow), uint32(or), uint32(rw), uint32(rr)))
}

func (w *rd1World) emuOrder(i int32) string {
	b := w.get(rdOrders+uint32(0x14*(i%200)), 0x14)
	v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(b[4*k:])) }
	return fmt.Sprint(v(0), v(1), v(2), v(3), uint32(v(4)))
}

func goOrderR(o readerthread.Order) string { return fmt.Sprint(o.Type, o.X, o.Y, o.Z, o.CharacterID) }

func (w *rd1World) emuReply(i int32) string {
	b := w.get(rdReplies+uint32(0x18*(i%200)), 0x18)
	v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(b[4*k:])) }
	p, n := uint32(v(4)), v(5)
	var data []byte
	if p != 0 && n > 0 {
		data = w.get(p, int(n))
	}
	return fmt.Sprint(v(0), v(1), v(2), v(3), data, n)
}

func goReplyR(r readerthread.Reply) string {
	var data []byte
	if r.Data != nil && r.Size > 0 {
		data = r.Data[:r.Size]
	}
	return fmt.Sprint(r.Type, r.X, r.Y, r.Z, data, r.Size)
}

func (w *rd1World) step(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(12) == 0 {
		w.setPtrs(r)
	}
	// a espera pela vaga solta de 1 a 3 respostas por vez (às vezes nenhuma)
	var acts [][][2]uint32
	w.drain = nil
	rr := w.q.ReplyRead
	for i := 0; i < 4; i++ {
		rr += []int32{0, 1, 3}[r.IntN(3)]
		if i == 3 {
			rr = w.q.ReplyWrite
		}
		acts = append(acts, [][2]uint32{{rdPtr + 12, uint32(rr)}})
		w.drain = append(w.drain, []int32{rr})
	}
	if err := w.emu.QMData(map[string]any{"SemRecord": 1, "DelayThread": acts}); err != nil {
		t.Fatal(err)
	}
	prevO, prevR := w.q.OrderWrite, w.q.ReplyWrite
	var o emuclient.Result
	got, exp := "", ""
	x, y, z, id := r.Int32N(2000), r.Int32N(2000), r.Int32N(16), r.Uint32()
	switch k := r.IntN(12); k {
	case 0:
		where += " InitReaderBuffers"
		o = call(t, w.emu, "_Z17InitReaderBuffersv")
		w.q.InitReaderBuffers()
	case 1, 2:
		typ := r.Int32N(5) - 1
		where += " InsertOrder"
		o = call(t, w.emu, "_Z11InsertOrder22TReaderThreadOrderTypeiiim", typ, x, y, z, id)
		w.q.InsertOrder(typ, x, y, z, id)
	case 3, 4:
		where += " GetOrder"
		o = call(t, w.emu, "_Z8GetOrderR22TReaderThreadOrderTypeRiS1_S1_Rm", w.buf, w.buf+4, w.buf+8, w.buf+12, w.buf+16)
		got = goOrderR(w.q.GetOrder())
		b := w.get(w.buf, 20)
		v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(b[4*k:])) }
		exp = fmt.Sprint(v(0), v(1), v(2), v(3), uint32(v(4)))
	case 5, 6:
		typ := r.Int32N(4) - 1
		n := []int32{0, 1, 17, 300}[r.IntN(4)]
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(r.IntN(256))
		}
		p := uint32(0)
		var gd []byte
		if r.IntN(6) != 0 {
			p, gd = w.alloc(data), data
		}
		where += " InsertReply"
		o = call(t, w.emu, "_Z11InsertReply22TReaderThreadReplyTypeiiiPhi", typ, x, y, z, p, n)
		w.q.InsertReply(typ, x, y, z, gd, n)
	case 7, 8:
		where += " GetReply"
		w.put(w.buf, make([]byte, 24))
		o = call(t, w.emu, "_Z8GetReplyR22TReaderThreadReplyTypeRiS1_S1_RPhS1_", w.buf, w.buf+4, w.buf+8, w.buf+12, w.buf+16, w.buf+20)
		rp, ok := w.q.GetReply()
		got = fmt.Sprint(ok, goReplyR(rp))
		b := w.get(w.buf, 24)
		v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(b[4*k:])) }
		var data []byte
		if p, n := uint32(v(4)), v(5); p != 0 && n > 0 && o.EAX&0xff != 0 {
			data = w.get(p, int(n))
		}
		exp = fmt.Sprint(o.EAX&0xff != 0, fmt.Sprint(v(0), v(1), v(2), v(3), data, v(5)))
		if o.EAX&0xff == 0 {
			exp = fmt.Sprint(false, goReplyR(readerthread.Reply{}))
		}
	case 9:
		where += " TerminateReaderOrder"
		o = call(t, w.emu, "_Z20TerminateReaderOrderv")
		w.q.TerminateReaderOrder()
	case 10:
		where += " LoadSectorOrder"
		o = call(t, w.emu, "_Z15LoadSectorOrderiii", x, y, z)
		w.q.LoadSectorOrder(x, y, z)
	default:
		where += " LoadCharacterOrder"
		o = call(t, w.emu, "_Z18LoadCharacterOrderm", id)
		w.q.LoadCharacterOrder(id)
	}
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			calls = append(calls, canonJSON(t, []byte(x[1])))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls = nil
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.errs = nil
	if got != exp {
		t.Fatalf("%s: tirada Go %s, original %s", where, got, exp)
	}
	p := w.ptrs()
	if g := [4]int32{w.q.OrderWrite, w.q.OrderRead, w.q.ReplyWrite, w.q.ReplyRead}; g != p {
		t.Fatalf("%s: ponteiros Go %v, original %v", where, g, p)
	}
	if w.q.OrderWrite > prevO {
		i := w.q.OrderWrite - 1
		if g, e := goOrderR(w.q.Orders[i%200]), w.emuOrder(i); g != e {
			t.Fatalf("%s: ordem Go %s, original %s", where, g, e)
		}
	}
	if w.q.ReplyWrite > prevR {
		i := w.q.ReplyWrite - 1
		if g, e := goReplyR(w.q.Replies[i%200]), w.emuReply(i); g != e {
			t.Fatalf("%s: resposta Go %s, original %s", where, g, e)
		}
	}
}

func (w *rd1World) alloc(b []byte) uint32 {
	a, err := w.emu.Alloc(len(b)+4, b)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func TestReaderQueuesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 2000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13301, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &rd1World{t: t, emu: emu}
			w.buf = w.alloc(make([]byte, 32))
			w.put(rdOrders, make([]byte, 200*0x14))
			w.put(rdReplies, make([]byte, 200*0x18))
			w.put(rdPtr, make([]byte, 16))
			w.q = &readerthread.Queues{OrderEmpty: rd1Sem{w, rdSemE}, OrderFull: rd1Sem{w, rdSemF},
				Error: func(s string) { w.errs = append(w.errs, s) }, Delay: w.delay}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
