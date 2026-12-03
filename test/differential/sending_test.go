package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O buffer de saída e os pacotes simples (sending.c, fatia 1): três
// conexões nos dois lados, com o estado, as posições do anel (perto do fim
// e cheio), o estouro e a fila sorteados; cada operação manda um pacote (ou
// SkipFlush, SendText, Begin, Finish, SendAll) e o teste compara o anel, as
// posições, os flags, a fila, o Skip, os erros, os prints e os kills.

const (
	sdConnSize = 0x4830
	sdData     = 0x806
	sdRead     = 0x4808
	sdState    = 0x4820
)

type sdLog struct {
	errs  []string
	calls []string
}

func (l *sdLog) Error(text string) { l.errs = append(l.errs, text) }
func (l *sdLog) Print(level int32, text string) {
	l.calls = append(l.calls, canon(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)}))
}

type sdWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	log   *sdLog
	enc   *encode.Encoder
	queue *connection.SendQueue
	addr  []uint32
	bufs  []*connection.OutBuffer
}

func newSdWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *sdWorld {
	t.Helper()
	return newSdWorldN(t, emu, r, 3, sdConnSize)
}

func newSdWorldN(t *testing.T, emu *emuclient.Client, r *rand.Rand, conns, size int) *sdWorld {
	t.Helper()
	if err := emu.Stub("_Z5printiPcz"); err != nil {
		t.Fatal(err)
	}
	log := &sdLog{}
	w := &sdWorld{t: t, emu: emu, log: log, enc: encode.NewEncoder(log), queue: &connection.SendQueue{Log: log}}
	for k := 0; k < conns; k++ {
		a, err := emu.Alloc(size, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.addr = append(w.addr, a)
		w.bufs = append(w.bufs, &connection.OutBuffer{Log: log, PID: int32(2000 + k), Socket: int32(10 + k)})
	}
	w.setGlobal("Skip", -1)
	w.shuffle(r)
	return w
}

func (w *sdWorld) setGlobal(name string, v int32) {
	if err := w.emu.WriteGlobalU32(name, uint32(v)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *sdWorld) index(b *connection.OutBuffer) int {
	for i, x := range w.bufs {
		if x == b {
			return i
		}
	}
	return -1
}

// shuffle sorteia o estado das conexões e da fila (nos dois lados).
func (w *sdWorld) shuffle(r *rand.Rand) {
	for i, b := range w.bufs {
		b.State = []int32{2, 3, 4, 4, 5, 6, 6, 7}[r.IntN(8)]
		b.Read = r.Int32N(0x20000)
		switch r.IntN(6) {
		case 0:
			b.Commit = b.Read + connection.OutBufferSize // cheio
		case 1:
			b.Commit = b.Read + connection.OutBufferSize - 1 - r.Int32N(40) // quase
		default:
			b.Commit = b.Read + r.Int32N(connection.OutBufferSize)
		}
		b.Write = b.Commit + r.Int32N(30)
		b.Overflow, b.Queued, b.Next = r.IntN(4) == 0, false, nil
		for j := range b.Data {
			b.Data[j] = byte(r.UintN(256))
		}
		w.writeConn(i)
	}
	// a fila: as que estão marcadas, numa ordem sorteada
	w.queue.Head = nil
	for _, i := range r.Perm(len(w.bufs)) {
		if r.IntN(2) == 0 {
			b := w.bufs[i]
			b.Queued, b.Next, w.queue.Head = true, w.queue.Head, b
		}
	}
	for i := range w.bufs {
		w.writeConn(i)
	}
	head := int32(0)
	if w.queue.Head != nil {
		head = int32(w.addr[w.index(w.queue.Head)])
	}
	w.setGlobal("FirstSendingConnection", head)
}

func (w *sdWorld) writeConn(i int) {
	b, a := w.bufs[i], w.addr[i]
	if err := w.emu.Write(a+sdData, b.Data[:]); err != nil {
		w.t.Fatal(err)
	}
	h := make([]byte, 0x24)
	binary.LittleEndian.PutUint32(h[0:], uint32(b.Read))
	binary.LittleEndian.PutUint32(h[4:], uint32(b.Commit))
	binary.LittleEndian.PutUint32(h[8:], uint32(b.Write))
	h[0xc], h[0xd] = byte(b01(b.Overflow)), byte(b01(b.Queued))
	if b.Next != nil {
		binary.LittleEndian.PutUint32(h[0x10:], w.addr[w.index(b.Next)])
	}
	binary.LittleEndian.PutUint32(h[0x18:], uint32(b.State))
	binary.LittleEndian.PutUint32(h[0x1c:], uint32(b.PID))
	binary.LittleEndian.PutUint32(h[0x20:], uint32(b.Socket))
	if err := w.emu.Write(a+sdRead, h); err != nil {
		w.t.Fatal(err)
	}
}

// sdText sorteia um texto (às vezes vazio, às vezes enorme).
func sdText(r *rand.Rand) string {
	n := []int{0, 1, 5, 20, 60, 200, 3999, 4000, 4001, 4100, 16000, 17000}[r.IntN(12)]
	if r.IntN(3) != 0 {
		n = r.IntN(40)
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = "abcdefghij KLMNOP-.,!"[r.IntN(21)]
	}
	return string(b)
}

func (w *sdWorld) sdStep(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(15) == 0 {
		w.shuffle(r)
	}
	i := r.IntN(len(w.bufs))
	conn := w.addr[i]
	s := connection.Sender{OutBuffer: w.bufs[i], Queue: w.queue}
	n := func(vals ...int32) int32 { return vals[r.IntN(len(vals))] }
	var o emuclient.Result
	switch k := r.IntN(27); k {
	case 0:
		where += " SendPing"
		o = call(t, w.emu, "_Z8SendPingP11TConnection", conn)
		encode.SendPing(s)
	case 1:
		win := n(0, 3, 15, 255, 300)
		where += fmt.Sprintf(" SendCloseContainer(%d)", win)
		o = call(t, w.emu, "_Z18SendCloseContainerP11TConnectioni", conn, win)
		encode.SendCloseContainer(s, win)
	case 2:
		pos := n(1, 5, 10, 266)
		where += " SendDeleteInventory"
		o = call(t, w.emu, "_Z19SendDeleteInventoryP11TConnectioni", conn, pos)
		encode.SendDeleteInventory(s, pos)
	case 3:
		where += " SendCloseTrade"
		o = call(t, w.emu, "_Z14SendCloseTradeP11TConnection", conn)
		encode.SendCloseTrade(s)
	case 4:
		x, y, z, e := r.Int32N(70000), r.Int32N(70000), r.Int32N(300), r.Int32N(300)
		where += " SendGraphicalEffect"
		o = call(t, w.emu, "_Z19SendGraphicalEffectP11TConnectioniiii", conn, x, y, z, e)
		encode.SendGraphicalEffect(s, x, y, z, e)
	case 5:
		x, y, z, c, text := r.Int32N(70000), r.Int32N(70000), r.Int32N(16), r.Int32N(300), sdText(r)
		where += fmt.Sprintf(" SendTextualEffect(%d)", len(text))
		o = call(t, w.emu, "_Z17SendTextualEffectP11TConnectioniiiiPc", conn, x, y, z, c, emuclient.Str(text))
		w.enc.SendTextualEffect(s, x, y, z, c, text)
	case 6:
		a := []int32{r.Int32N(70000), r.Int32N(70000), r.Int32N(16), r.Int32N(70000), r.Int32N(70000), r.Int32N(16), r.Int32N(300)}
		where += " SendMissileEffect"
		o = call(t, w.emu, "_Z17SendMissileEffectP11TConnectioniiiiiii", conn, a[0], a[1], a[2], a[3], a[4], a[5], a[6])
		encode.SendMissileEffect(s, a[0], a[1], a[2], a[3], a[4], a[5], a[6])
	case 7:
		id, c := r.Uint32(), r.Int32N(300)
		where += " SendMarkCreature"
		o = call(t, w.emu, "_Z16SendMarkCreatureP11TConnectionmi", conn, id, c)
		encode.SendMarkCreature(s, id, c)
	case 8:
		kind, id, text := uint8(r.IntN(256)), r.Uint32(), sdText(r)
		where += fmt.Sprintf(" SendEditList(%d)", len(text))
		o = call(t, w.emu, "_Z12SendEditListP11TConnectionhmPc", conn, int(kind), id, emuclient.Str(text))
		w.enc.SendEditList(s, kind, id, text)
	case 9:
		st := uint8(r.IntN(256))
		where += " SendPlayerState"
		o = call(t, w.emu, "_Z15SendPlayerStateP11TConnectionh", conn, int(st))
		encode.SendPlayerState(s, st)
	case 10:
		where += " SendClearTarget"
		o = call(t, w.emu, "_Z15SendClearTargetP11TConnection", conn)
		encode.SendClearTarget(s)
	case 11:
		mode, text := n(17, 18, 19, 20, 21, 22, 23, 24, 0), sdText(r)
		where += fmt.Sprintf(" SendMessage(%d, %d)", mode, len(text))
		o = call(t, w.emu, "_Z11SendMessageP11TConnectioniPcz", conn, mode, emuclient.Str("%s"), emuclient.Str(text))
		w.enc.SendMessage(s, mode, text)
	case 12:
		id, sender, mode, text, data := r.Uint32(), sdText(r), r.Int32N(19), sdText(r), r.Int32()
		where += fmt.Sprintf(" SendTalk(-, %d)", mode)
		o = call(t, w.emu, "_Z8SendTalkP11TConnectionmPciS1_i", conn, id, emuclient.Str(sender), mode, emuclient.Str(text), data)
		w.enc.SendTalk(s, id, sender, mode, text, data)
	case 13:
		id, sender, mode, ch, text := r.Uint32(), sdText(r), r.Int32N(19), r.Int32N(70000), sdText(r)
		where += fmt.Sprintf(" SendTalk(C, %d)", mode)
		o = call(t, w.emu, "_Z8SendTalkP11TConnectionmPciiS1_", conn, id, emuclient.Str(sender), mode, ch, emuclient.Str(text))
		w.enc.SendTalkChannel(s, id, sender, mode, ch, text)
	case 14:
		id, sender, mode, text := r.Uint32(), sdText(r), r.Int32N(19), sdText(r)
		x, y, z := r.Int32N(70000), r.Int32N(70000), r.Int32N(300)
		where += fmt.Sprintf(" SendTalk(K, %d)", mode)
		o = call(t, w.emu, "_Z8SendTalkP11TConnectionmPciiiiS1_", conn, id, emuclient.Str(sender), mode, x, y, z, emuclient.Str(text))
		w.enc.SendTalkPosition(s, id, sender, mode, x, y, z, text)
	case 15:
		name := sdText(r)
		where += " SendPrivateChannel"
		o = call(t, w.emu, "_Z18SendPrivateChannelP11TConnectionPc", conn, emuclient.Str(name))
		encode.SendPrivateChannel(s, name)
	case 16:
		where += " SendOpenRequestQueue"
		o = call(t, w.emu, "_Z20SendOpenRequestQueueP11TConnection", conn)
		encode.SendOpenRequestQueue(s)
	case 17:
		name := sdText(r)
		where += " SendDeleteRequest"
		o = call(t, w.emu, "_Z17SendDeleteRequestP11TConnectionPc", conn, emuclient.Str(name))
		encode.SendDeleteRequest(s, name)
	case 18:
		name := sdText(r)
		where += " SendFinishRequest"
		o = call(t, w.emu, "_Z17SendFinishRequestP11TConnectionPc", conn, emuclient.Str(name))
		encode.SendFinishRequest(s, name)
	case 19:
		where += " SendCloseRequest"
		o = call(t, w.emu, "_Z16SendCloseRequestP11TConnection", conn)
		encode.SendCloseRequest(s)
	case 20:
		ch := r.Int32N(70000)
		where += " SendCloseChannel"
		o = call(t, w.emu, "_Z16SendCloseChannelP11TConnectioni", conn, ch)
		encode.SendCloseChannel(s, ch)
	case 21:
		id, name, on := r.Uint32(), sdText(r), r.IntN(2) == 0
		where += " SendBuddyData"
		o = call(t, w.emu, "_Z13SendBuddyDataP11TConnectionmPcb", conn, id, emuclient.Str(name), b01(on))
		encode.SendBuddyData(s, id, name, on)
	case 22:
		id, on := r.Uint32(), r.IntN(2) == 0
		where += " SendBuddyStatus"
		o = call(t, w.emu, "_Z15SendBuddyStatusP11TConnectionmb", conn, id, b01(on))
		encode.SendBuddyStatus(s, id, on)
	case 23: // SkipFlush no meio de um pacote
		skip := n(-1, 0, 1, 254, 255, 256, 257, 511, 600, 1000, -7)
		w.enc.Skip = skip
		w.setGlobal("Skip", skip)
		where += fmt.Sprintf(" SkipFlush(%d)", skip)
		o = call(t, w.emu, "_Z9SkipFlushP11TConnection", conn)
		w.enc.SkipFlush(s)
	case 24: // SendText direto
		text := sdText(r)
		where += fmt.Sprintf(" SendText(%d)", len(text))
		o = call(t, w.emu, "_Z8SendTextP11TConnectionPKci", conn, emuclient.Str(text), len(text))
		s.Text(text)
	case 25: // Begin e Finish soltos
		where += " Begin/Finish"
		if r.IntN(2) == 0 {
			o = call(t, w.emu, "_Z13BeginSendDataP11TConnection", conn)
			if g := s.Begin(); g != (o.EAX&0xff != 0) {
				t.Fatalf("%s: Begin Go %v, original %d", where, g, o.EAX&0xff)
			}
		} else {
			o = call(t, w.emu, "_Z14FinishSendDataP11TConnection", conn)
			s.Finish()
		}
	default:
		// às vezes uma da fila perdeu a marca (só antes de SendAll: um
		// Finish nela fecharia um ciclo nos dois lados)
		if b := w.queue.Head; b != nil && r.IntN(4) == 0 {
			b.Queued = false
			w.writeConn(w.index(b))
		}
		where += " SendAll"
		o = call(t, w.emu, "_Z7SendAllv")
		w.queue.SendAll(func(pid, sig int32) {
			w.log.calls = append(w.log.calls, canon(map[string]any{"fn": "kill", "pid": pid, "sig": sig}))
		})
	}
	w.sdCompare(where, o)
}

func (w *sdWorld) sdCompare(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(w.log.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errs, o.Errors())
	}
	w.log.calls, w.log.errs = nil, nil
	for i, b := range w.bufs {
		raw, err := w.emu.Read(w.addr[i]+sdData, connection.OutBufferSize)
		if err != nil {
			t.Fatal(err)
		}
		h, err := w.emu.Read(w.addr[i]+sdRead, 0x14)
		if err != nil {
			t.Fatal(err)
		}
		next := -1
		if p := binary.LittleEndian.Uint32(h[0x10:]); p != 0 {
			for j, a := range w.addr {
				if a == p {
					next = j
				}
			}
		}
		gnext := -1
		if b.Next != nil {
			gnext = w.index(b.Next)
		}
		got := fmt.Sprint(int32(binary.LittleEndian.Uint32(h[0:])), int32(binary.LittleEndian.Uint32(h[4:])),
			int32(binary.LittleEndian.Uint32(h[8:])), h[0xc] != 0, h[0xd] != 0, next)
		want := fmt.Sprint(b.Read, b.Commit, b.Write, b.Overflow, b.Queued, gnext)
		if got != want {
			t.Fatalf("%s: conexão %d Go %s, original %s", where, i, want, got)
		}
		if !bytes.Equal(raw, b.Data[:]) {
			for j := range raw {
				if raw[j] != b.Data[j] {
					t.Fatalf("%s: conexão %d, byte %#x do anel Go %#x, original %#x", where, i, j, b.Data[j], raw[j])
				}
			}
		}
	}
	head, err := w.emu.ReadGlobalU32("FirstSendingConnection")
	if err != nil {
		t.Fatal(err)
	}
	ghead := uint32(0)
	if w.queue.Head != nil {
		ghead = w.addr[w.index(w.queue.Head)]
	}
	if head != ghead {
		t.Fatalf("%s: fila Go %#x, original %#x", where, ghead, head)
	}
	skip, err := w.emu.ReadGlobalU32("Skip")
	if err != nil {
		t.Fatal(err)
	}
	if int32(skip) != w.enc.Skip {
		t.Fatalf("%s: Skip Go %d, original %d", where, w.enc.Skip, int32(skip))
	}
}

func TestSendingBasicAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 8, 600
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 10301, 139, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSdWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.sdStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
