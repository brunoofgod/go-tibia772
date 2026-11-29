package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O registro das falas de operate.c (LogCommunication, LogListener,
// ProcessCommunicationControl, GetCommunicationContext), com a tabela de
// textos dinâmicos real e o CheckRight como stub, contra o original.

const (
	stStatementID = 0x08127bc0 // StatementID
	stStatements  = 0x081c3670 // fifo<TStatement> Statements
	stListeners   = 0x081c3680 // fifo<TListener> Listeners
	stMaxPlayers  = 0x08131c88 // MaxPlayers
	stSize        = 28         // sizeof(TStatement)
	stRepSize     = 276        // sizeof(TReportedStatement)
	stRepEntry    = 0x12c      // vector<TReportedStatement>: entry
)

type stWorld struct {
	*chWorld
	s   *chat.Communication
	now uint32
	// os números dados, para sortear as falas que existem
	given []uint32
}

func newStWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *stWorld {
	t.Helper()
	w := &stWorld{chWorld: newChWorld(t, emu, r), now: 1_150_000_000 + r.Uint32N(1000)}
	if id := w.u32(stStatementID); id != 0 {
		t.Fatalf("StatementID no começo: %d", id)
	}
	maxPlayers := []int32{0, 50, 200, 248, 249 + r.Int32N(200), 1000}[r.IntN(6)]
	w.write(stMaxPlayers, le32(maxPlayers))
	w.newListenRights(r)
	w.s = &chat.Communication{MaxPlayers: maxPlayers, Now: func() uint32 { return w.now }, Strings: &stringtable.Dynamic{},
		CheckRight: w.c.CheckRight, Log: chLog{w.chWorld}}
	w.setTime()
	w.compareSt("começo")
	return w
}

// newListenRights sorteia quem tem as falas ouvidas registradas (o direito 13).
func (w *stWorld) newListenRights(r *rand.Rand) {
	for _, id := range w.ids {
		k := fmt.Sprintf("%d:13", id)
		delete(w.rights, k)
		if r.IntN(3) != 0 {
			w.rights[k] = true
		}
	}
	w.qm()
}

func (w *stWorld) setTime() {
	if err := w.emu.SetTime(time.Unix(int64(w.now), 0), 0); err != nil {
		w.t.Fatal(err)
	}
}

// fifo lê uma fifo do original: os elementos de Head a Tail.
func (w *stWorld) fifo(addr uint32, size int) [][]byte {
	t := w.t
	raw, err := w.emu.Read(addr, 16)
	if err != nil {
		t.Fatal(err)
	}
	entry := binary.LittleEndian.Uint32(raw)
	capacity := int32(binary.LittleEndian.Uint32(raw[4:]))
	tail := int32(binary.LittleEndian.Uint32(raw[8:]))
	head := int32(binary.LittleEndian.Uint32(raw[12:]))
	if tail < head {
		return nil
	}
	buf, err := w.emu.Read(entry, int(capacity)*size)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for i := head; i <= tail; i++ {
		k := int(i%capacity) * size
		out = append(out, buf[k:k+size])
	}
	return out
}

// compareSt confere o último número e as duas filas.
func (w *stWorld) compareSt(where string) {
	t, s := w.t, w.s
	t.Helper()
	if id := w.u32(stStatementID); id != s.LastID {
		t.Fatalf("%s: StatementID Go %d, original %d", where, s.LastID, id)
	}
	sts := w.fifo(stStatements, stSize)
	if len(sts) != len(s.Statements) {
		t.Fatalf("%s: %d falas no Go, %d no original", where, len(s.Statements), len(sts))
	}
	for i, b := range sts {
		u := func(o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
		e := chat.Statement{ID: u(0), Time: u(4), Character: u(8), Mode: int32(u(12)), Channel: int32(u(16)), Text: u(20),
			Reported: b[24] != 0}
		if e != s.Statements[i] {
			t.Fatalf("%s: fala %d Go %+v, original %+v", where, i, s.Statements[i], e)
		}
	}
	ls := w.fifo(stListeners, 8)
	if len(ls) != len(s.Listeners) {
		t.Fatalf("%s: %d ouvintes no Go, %d no original", where, len(s.Listeners), len(ls))
	}
	for i, b := range ls {
		e := chat.Listener{Statement: binary.LittleEndian.Uint32(b), Character: binary.LittleEndian.Uint32(b[4:])}
		if e != s.Listeners[i] {
			t.Fatalf("%s: ouvinte %d Go %+v, original %+v", where, i, s.Listeners[i], e)
		}
	}
}

func (w *stWorld) done(where string, o emuclient.Result) {
	w.t.Helper()
	w.same(where, o)
	w.compareSt(where)
}

// someStatement é o número de uma fala: quase sempre uma registrada.
func (w *stWorld) someStatement(r *rand.Rand) uint32 {
	switch {
	case len(w.s.Statements) > 0 && r.IntN(3) != 0:
		return w.s.Statements[r.IntN(len(w.s.Statements))].ID
	case len(w.given) > 0 && r.IntN(3) != 0:
		return w.given[r.IntN(len(w.given))]
	case r.IntN(2) == 0:
		return 0
	}
	return w.s.LastID + 1 + r.Uint32N(3)
}

func (w *stWorld) someText(r *rand.Rand) string {
	n := []int{0, 1, 5, 20, 80, 200, 255}[r.IntN(7)]
	n = r.IntN(n + 1)
	b := make([]byte, n)
	for i := range b {
		b[i] = "abcxyz XYZ!?\xe1\xfc"[r.IntN(14)]
	}
	return string(b)
}

func (w *stWorld) someMode(r *rand.Rand) int32 {
	return []int32{5, 10, 12, 5, 1, 4, 11}[r.IntN(7)]
}

func (w *stWorld) someChannel(r *rand.Rand) int32 {
	return []int32{2, 4, 5, 6, 7, 4, 0, 1, 3, 8}[r.IntN(10)]
}

func (w *stWorld) logStatement(r *rand.Rand, where string, char uint32, mode, ch int32, text *string) {
	t := w.t
	arg := any(0)
	if text != nil {
		arg = emuclient.Str(*text)
	}
	o := call(t, w.emu, "_Z16LogCommunicationmiiPc", char, mode, ch, arg)
	g := w.s.LogStatement(char, mode, ch, text)
	if g != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, g, o.EAX)
	}
	if g != 0 {
		w.given = append(w.given, g)
	}
	w.done(where, o)
}

func (w *stWorld) logListener(where string, stmt, addr uint32, p *player.Player) {
	t := w.t
	o := call(t, w.emu, "_Z11LogListenermP7TPlayer", stmt, addr)
	if g := w.s.LogListener(stmt, p); g != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, g, o.EAX)
	}
	w.done(where, o)
}

// burst registra muitas falas no mesmo canal e no mesmo segundo, quase todas
// ouvidas pelo mesmo jogador, para encher o contexto.
func (w *stWorld) burst(r *rand.Rand, where string) {
	mode, ch := []int32{5, 10, 12}[r.IntN(3)], w.someChannel(r)
	addr, p := w.player(r)
	n := 10 + r.IntN(50)
	for i := 0; i < n; i++ {
		text := w.someText(r)
		if r.IntN(3) != 0 {
			text = strings.Repeat("x", 150+r.IntN(100))
		}
		w.logStatement(r, fmt.Sprintf("%s rajada %d", where, i), w.someID(r)|1, mode, ch, &text)
		if r.IntN(5) != 0 {
			w.logListener(fmt.Sprintf("%s rajada %d ouvinte", where, i), w.s.LastID, addr, p)
		}
		if r.IntN(8) == 0 {
			w.now += r.Uint32N(30)
			w.setTime()
		}
	}
}

func (w *stWorld) context(r *rand.Rand, where string) {
	s := w.s
	char := uint32(0)
	if r.IntN(2) == 0 {
		if len(s.Listeners) > 0 && r.IntN(3) != 0 {
			char = s.Listeners[r.IntN(len(s.Listeners))].Character
		} else {
			char = w.someID(r)
		}
	}
	stmt := w.someStatement(r)
	if char != 0 && r.IntN(2) == 0 {
		var mine []uint32
		for _, l := range s.Listeners {
			if l.Character == char {
				mine = append(mine, l.Statement)
			}
		}
		if len(mine) > 0 {
			stmt = mine[r.IntN(len(mine))]
		}
	}
	w.contextOf(where, char, stmt)
}

func (w *stWorld) contextOf(where string, char, stmt uint32) {
	t, s := w.t, w.s
	where += fmt.Sprintf(" GetCommunicationContext(%d, %d)", char, stmt)
	pCount, err := w.emu.Alloc(4, le32(0x7777))
	if err != nil {
		t.Fatal(err)
	}
	pOut, err := w.emu.Alloc(4, le32(0))
	if err != nil {
		t.Fatal(err)
	}
	o := call(t, w.emu, "_Z23GetCommunicationContextmmRiRP6vectorI18TReportedStatementE", char, stmt, pCount, pOut)
	count := int32(0x7777)
	code, ctx := s.Context(char, stmt, &count)
	if int32(o.EAX) != int32(code) {
		t.Fatalf("%s: Go %d, original %d", where, code, int32(o.EAX))
	}
	if e := int32(w.u32(pCount)); e != count {
		t.Fatalf("%s: count Go %d, original %d", where, count, e)
	}
	if code == 0 {
		if len(ctx) != int(count) {
			t.Fatalf("%s: %d falas no contexto, count %d", where, len(ctx), count)
		}
		vec := w.u32(pOut)
		start := int32(w.u32(vec + ptVecStart))
		entry := w.u32(vec + stRepEntry)
		for i, g := range ctx {
			raw, err := w.emu.Read(entry+uint32(int32(i)-start)*stRepSize, stRepSize)
			if err != nil {
				t.Fatal(err)
			}
			u := func(o int) uint32 { return binary.LittleEndian.Uint32(raw[o:]) }
			text := string(raw[20:276])
			if k := strings.IndexByte(text, 0); k >= 0 {
				text = text[:k]
			}
			e := chat.ReportedStatement{ID: u(0), Time: u(4), Character: u(8), Mode: int32(u(12)), Channel: int32(u(16)),
				Text: text}
			if e != g {
				t.Fatalf("%s: fala %d do contexto Go %+v, original %+v", where, i, g, e)
			}
		}
	}
	w.done(where, o)
}

// process roda ProcessCommunicationControl e confere que os textos das
// falas apagadas saíram da tabela dos dois lados.
func (w *stWorld) process(where string) {
	t, s := w.t, w.s
	where += " ProcessCommunicationControl()"
	var texts []uint32
	limit := w.now - 1800
	for _, e := range s.Statements {
		if e.Time >= limit {
			break
		}
		if e.Text != 0 {
			texts = append(texts, e.Text)
		}
	}
	o := call(t, w.emu, "_Z27ProcessCommunicationControlv")
	s.Process()
	w.done(where, o)
	for _, id := range texts {
		o := call(t, w.emu, "_Z16GetDynamicStringm", id)
		if _, err := s.Strings.Get(id); err != nil {
			w.errs = append(w.errs, err.Error())
		}
		w.same(fmt.Sprintf("%s GetDynamicString(%d)", where, id), o)
	}
}

// exact monta um contexto que enche o espaço até o byte: a denunciada
// primeiro, as outras no mesmo segundo, e às vezes uma fala depois. O
// excesso é 0 (a fala depois corta o fim), ±1, ou o tamanho exato da
// segunda fala (tirar o ID dela deixa o espaço em 0).
func (w *stWorld) exact(r *rand.Rand, where string) {
	s := w.s
	w.now += 4000
	w.setTime()
	w.process(where + " exato")
	free := max(66*s.MaxPlayers+2, 0x4000) - 287
	first, second := r.IntN(30), 50+r.IntN(150)
	over := []int32{0, 0, -1, 1, int32(second) + 46}[r.IntN(5)]
	total := free + over - int32(first+46) - int32(second+46)
	n := int(total/(255+46)) + 1
	lens := []int{first, second}
	for i := 0; i < n; i++ {
		l := int(total)/(n-i) - 46
		lens = append(lens, l)
		total -= int32(l + 46)
	}
	mode, ch := []int32{5, 10, 12}[r.IntN(3)], []int32{2, 4, 5, 6, 7}[r.IntN(5)]
	var reported uint32
	for i, l := range lens {
		text := strings.Repeat("y", l)
		w.logStatement(r, fmt.Sprintf("%s exato %d", where, i), 100+uint32(i), mode, ch, &text)
		if i == 0 {
			reported = s.LastID
		}
	}
	if r.IntN(2) == 0 {
		w.now++
		w.setTime()
		text := "depois"
		w.logStatement(r, where+" exato depois", 7, mode, ch, &text)
	}
	w.contextOf(where+" exato", 0, reported)
}

func (w *stWorld) stStep(r *rand.Rand, where string) {
	switch r.IntN(16) {
	case 0, 1:
		w.now += []uint32{0, 1, 5, 30, 120, 600, 1700, 2000}[r.IntN(8)]
		w.setTime()
	case 2, 3, 4, 5:
		char := w.someID(r)
		if r.IntN(10) == 0 {
			char = 0
		}
		mode, ch := w.someMode(r), w.someChannel(r)
		var text *string
		if r.IntN(12) != 0 {
			x := w.someText(r)
			text = &x
		}
		where += fmt.Sprintf(" LogCommunication(%d, %d, %d, %v)", char, mode, ch, text != nil)
		w.logStatement(r, where, char, mode, ch, text)
	case 6, 7, 8:
		stmt := w.someStatement(r)
		addr, p := w.player(r)
		if r.IntN(10) == 0 {
			addr, p = 0, nil
		}
		where += fmt.Sprintf(" LogListener(%d, %d)", stmt, addr)
		w.logListener(where, stmt, addr, p)
	case 9:
		w.process(where)
	case 10, 11, 12, 13:
		w.context(r, where)
	case 14:
		if r.IntN(2) == 0 {
			w.burst(r, where)
		} else {
			w.exact(r, where)
		}
	default:
		w.newListenRights(r)
	}
}

func TestStatementsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 331, 332, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newStWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.stStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
