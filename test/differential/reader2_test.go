package differential

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/readerthread"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de leitura (reader.c, fatia 2): o processamento das ordens (o
// setor do mapa original, os dados do personagem no pool), o laço, as
// respostas, o início e o fim. Os setores rodam no mundo dos patches (os
// arquivos do ORIGMAP, o léxico e os tipos de verdade); os personagens, no
// mundo do pool (os slots travados por outras threads, a do jogo, os
// arquivos .usr). Os callbacks do jogo são RefreshSector e SendMails,
// registrados no emulador.

const (
	rdThread        = 0x81283d0
	rdRefreshSector = 0x8098660 // RefreshSector(int, int, int, unsigned char*, int)
	rdSendMails     = 0x8075220 // SendMails(TPlayerData*)
	rdLoopFunc      = 0x80dfd50 // ReaderThreadLoop
	rdGamePID       = 1002
	rdHelpBuffer    = 0xeb4476c
)

type nopSem struct{}

func (nopSem) Down() {}
func (nopSem) Up()   {}

// rdReplies compara os ponteiros das filas e as respostas inseridas.
func rdSameQueues(t *testing.T, emu *emuclient.Client, where string, q *readerthread.Queues, prevR int32) {
	t.Helper()
	b, err := emu.Read(rdPtr, 16)
	if err != nil {
		t.Fatal(err)
	}
	var p [4]int32
	for i := range p {
		p[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
	}
	if g := [4]int32{q.OrderWrite, q.OrderRead, q.ReplyWrite, q.ReplyRead}; g != p {
		t.Fatalf("%s: ponteiros Go %v, original %v", where, g, p)
	}
	for i := prevR; i < q.ReplyWrite; i++ {
		rb, err := emu.Read(rdReplies+uint32(0x18*(i%200)), 0x18)
		if err != nil {
			t.Fatal(err)
		}
		v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(rb[4*k:])) }
		var data []byte
		if a, n := uint32(v(4)), v(5); a != 0 && n > 0 && v(0) == readerthread.ReplySector {
			if data, err = emu.Read(a, int(n)); err != nil {
				t.Fatal(err)
			}
		}
		e := fmt.Sprint(v(0), v(1), v(2), v(3), hex.EncodeToString(data), v(5))
		r := q.Replies[i%200]
		if g := fmt.Sprint(r.Type, r.X, r.Y, r.Z, hex.EncodeToString(r.Data), r.Size); g != e {
			t.Fatalf("%s: resposta %d Go %s, original %s", where, i, g, e)
		}
	}
}

// ------------------------------------------------------------ personagens

type rd2Pool struct {
	*poolWorld
	q  *readerthread.Queues
	rd *readerthread.Reader
	gp int32
}

func (w *rd2Pool) refreshSector(x, y, z int32, data []byte, size int32) {
	d := ""
	if data != nil && size > 0 {
		d = hex.EncodeToString(data[:size])
	}
	w.calls = append(w.calls, fmt.Sprintf(`{"fn": "RefreshSector", "x": %d, "y": %d, "z": %d, "data": "%s", "size": %d}`, x, y, z, d, size))
}

func (w *rd2Pool) sendMails(d *player.Data) {
	w.calls = append(w.calls, fmt.Sprintf(`{"fn": "SendMails", "char": %d}`, d.CharacterID))
}

// script manda o roteiro de DelayThread e o pid da thread do jogo.
func (w *rd2Pool) script(s [][]delayWrite) {
	w.poolWorld.script = s
	acts := make([]any, len(s))
	for k, step := range s {
		writes := make([]any, len(step))
		for j, a := range step {
			writes[j] = []any{slotAddr(int(a.slot)) + uint32(a.field), uint32(a.value)}
		}
		acts[k] = writes
	}
	if err := w.emu.QMData(map[string]any{"DelayThread": acts, "GameThreadPID": w.gp,
		"StartAcceptorRet": []int{[]int{0, 0x6006}[w.gp%2]}}); err != nil {
		w.t.Fatal(err)
	}
}

// lockedByOther é o slot do personagem travado por outra thread (não esta
// nem a do jogo).
func (w *rd2Pool) lockedByOther(id uint32) *player.Data {
	if id == 0 {
		return nil
	}
	if d := w.pool.Get(id); d != nil && d.Locked != 0 && d.Locked != selfPID && d.Locked != w.gp {
		return d
	}
	return nil
}

func (w *rd2Pool) loadCharacter(r *rand.Rand, id uint32) {
	// o slot travado por outra thread (não a do jogo) é solto depois de
	// algumas esperas
	if d := w.lockedByOther(id); d != nil {
		w.script(unlockAfter(r, w.slotIndex(d)))
	} else {
		w.script(nil)
	}
}

func (w *rd2Pool) step(r *rand.Rand, where string) {
	t := w.t
	w.gp = []int32{rdGamePID, otherPID}[r.IntN(2)]
	before := w.headers()
	prevR := w.q.ReplyWrite
	var o emuclient.Result
	var goErr error
	thrown := ""
	switch k := r.IntN(10); {
	case k < 4:
		id := w.pickID(r)
		where += fmt.Sprintf(" ProcessLoadCharacterOrder(%d)", id)
		w.loadCharacter(r, id)
		w.rd.ProcessLoadCharacterOrder(id)
		o = call(t, w.emu, "_Z25ProcessLoadCharacterOrderm", id)
	case k < 6:
		id := w.pickID(r)
		where += fmt.Sprintf(" ProcessCharacterReply(%d)", id)
		w.script(nil)
		w.rd.ProcessCharacterReply(w.sendMails, id)
		o = call(t, w.emu, "_Z21ProcessCharacterReplyPFvP11TPlayerDataEm", uint32(rdSendMails), id)
	case k < 8:
		where += " ProcessReaderThreadReplies"
		w.script(nil)
		for i, n := 0, r.IntN(6); i < n; i++ {
			typ := []int32{0, 1, 1, 2}[r.IntN(4)]
			x, y, z := r.Int32N(2000), r.Int32N(2000), r.Int32N(16)
			var data []byte
			p, size := uint32(0), int32(0)
			switch typ {
			case readerthread.ReplySector:
				size = []int32{0, 3, 40}[r.IntN(3)]
				data = make([]byte, size)
				for j := range data {
					data[j] = byte(r.IntN(256))
				}
				if p, goErr = w.emu.Alloc(int(size)+4, data); goErr != nil {
					t.Fatal(goErr)
				}
			case readerthread.ReplyCharacter:
				size = int32(w.pickID(r))
			}
			oi := call(t, w.emu, "_Z11InsertReply22TReaderThreadReplyTypeiiiPhi", typ, x, y, z, p, size)
			if len(oi.Errors()) > 0 {
				t.Fatalf("%s: InsertReply %v", where, oi.Errors())
			}
			w.q.InsertReply(typ, x, y, z, data, size)
		}
		prevR = w.q.ReplyWrite
		w.rd.ProcessReaderThreadReplies(w.refreshSector, w.sendMails)
		o = call(t, w.emu, "_Z26ProcessReaderThreadRepliesPFviiiPhiEPFvP11TPlayerDataE", uint32(rdRefreshSector), uint32(rdSendMails))
	case k == 8:
		where += " ReaderThreadLoop"
		var ids []uint32
		for i, n := 0, r.IntN(4); i <= n; i++ {
			typ, id := []int32{2, 2, 2, 5}[r.IntN(4)], w.pickID(r)
			if i == n {
				typ, id = readerthread.OrderTerminate, 0
			}
			if typ == readerthread.OrderLoadCharacter {
				ids = append(ids, id)
			}
			call(t, w.emu, "_Z11InsertOrder22TReaderThreadOrderTypeiiim", typ, int32(0), int32(0), int32(0), id)
			w.q.InsertOrder(typ, 0, 0, 0, id)
		}
		// sem roteiro: os slots de outras threads esperariam para sempre
		blocked := false
		for _, id := range ids {
			if w.lockedByOther(id) != nil {
				blocked = true
			}
		}
		if blocked {
			w.q.OrderRead = w.q.OrderWrite
			if err := w.emu.Write(rdPtr+4, w3le(uint32(w.q.OrderRead))); err != nil {
				t.Fatal(err)
			}
			return
		}
		w.script(nil)
		w.rd.ReaderThreadLoop()
		o = call(t, w.emu, "_Z16ReaderThreadLoopPv", uint32(0))
	default:
		w.script(nil)
		if r.IntN(2) == 0 {
			where += " InitReader"
			if err := w.emu.Write(rdThread, w3le(0)); err != nil {
				t.Fatal(err)
			}
			goErr = w.rd.InitReader()
			o = call(t, w.emu, "_Z10InitReaderv")
		} else {
			where += " ExitReader"
			th := []uint32{0, 0x7007}[r.IntN(2)]
			if err := w.emu.Write(rdThread, w3le(th)); err != nil {
				t.Fatal(err)
			}
			w.rd.Thread = th
			w.rd.ExitReader()
			o = call(t, w.emu, "_Z10ExitReaderv")
		}
		if got, err := w.emu.Read(rdThread, 4); err != nil || binary.LittleEndian.Uint32(got) != w.rd.Thread {
			t.Fatalf("%s: a thread Go %#x, original %x (%v)", where, w.rd.Thread, got, err)
		}
	}
	if goErr != nil {
		thrown = goErr.Error()
	}
	if o.ThrownText() != thrown || o.Exit != nil {
		t.Fatalf("%s: exceção Go %q, original %q (saída %v)", where, thrown, o.ThrownText(), o.Exit)
	}
	w.same(where, o, before)
	rdSameQueues(t, w.emu, where, w.q, prevR)
	// sem a thread, a ordem do fim do ExitReader fica na fila: o teste a tira
	if w.q.ReplyWrite-w.q.ReplyRead > 150 || w.q.OrderWrite != w.q.OrderRead {
		w.q.ReplyRead, w.q.OrderRead = w.q.ReplyWrite, w.q.OrderWrite
		if err := w.emu.Write(rdPtr, w3le(uint32(w.q.OrderWrite), uint32(w.q.OrderRead), uint32(w.q.ReplyWrite), uint32(w.q.ReplyRead))); err != nil {
			t.Fatal(err)
		}
	}
}

type rd2Threads struct{ w *rd2Pool }

func (s rd2Threads) StartThread() uint32 {
	s.w.calls = append(s.w.calls, fmt.Sprintf(`{"fn": "StartAcceptor", "func": %d, "arg": 0, "detach": 0}`, rdLoopFunc))
	return []uint32{0, 0x6006}[s.w.gp%2]
}

func (s rd2Threads) JoinThread(id uint32) {
	s.w.calls = append(s.w.calls, fmt.Sprintf(`{"fn": "JoinThread", "id": %d}`, id))
}

func TestReaderCharactersAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds, ops := 6, 150
	if testing.Short() {
		worlds, ops = 3, 60
	}
	inShards(t, 2, worlds, 13401, 13402, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			pw := newPoolWorld(t, emu, r)
			for _, fn := range []string{"_Z16GetGameThreadPIDv", "_Z13RefreshSectoriiiPhi", "_Z11StartThreadPFiPvES_b", "_Z10JoinThreadm"} {
				if err := emu.Stub(fn); err != nil {
					t.Fatal(err)
				}
			}
			mode := []string{"sparse", "sparse", "clean", "blocked"}[k%4]
			pw.fill(r, mode)
			if err := emu.Write(rdPtr, make([]byte, 16)); err != nil {
				t.Fatal(err)
			}
			w := &rd2Pool{poolWorld: pw}
			w.q = &readerthread.Queues{OrderEmpty: nopSem{}, OrderFull: nopSem{}, Error: pw.plog.Error, Delay: pw.pool.Delay}
			w.rd = &readerthread.Reader{Queues: w.q, Pool: pw.pool, GameThread: func() int32 { return w.gp }, System: rd2Threads{w}}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d (%s) op %d", k, mode, i))
			}
			pw.sameAll(fmt.Sprintf("mundo %d fim", k))
		}
	})
}

// ------------------------------------------------------------ setores

func TestReaderSectorsAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds, ops := 8, 60
	if testing.Short() {
		worlds, ops = 3, 30
	}
	inShards(t, 2, worlds, 13501, 13502, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPatchWorld(t, emu, r)
			for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z11DelayThreadii"} {
				if err := emu.Stub(fn); err != nil {
					t.Fatal(err)
				}
			}
			if err := emu.Write(rdPtr, make([]byte, 16)); err != nil {
				t.Fatal(err)
			}
			call(t, emu, "_ZN19TDynamicWriteBufferC1Ei", uint32(rdHelpBuffer), int32(0x10000)) // o HelpBuffer estático
			q := &readerthread.Queues{OrderEmpty: nopSem{}, OrderFull: nopSem{}, Error: w.log.Error,
				Delay: func(int32, int32) { t.Fatal("DelayThread inesperado") }}
			rd := &readerthread.Reader{Queues: q, OrigPath: "/o", Script: w.mp.Env, Types: w.cat, Help: readerthread.NewHelpBuffer(),
				FileExists: func(p string) bool { _, ok := w.m.files[p]; return ok }}
			sectors := [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1000, 1001, 7}, {1001, 1001, 7}, {999, 1000, 7}}
			for i := 0; i < ops; i++ {
				where := fmt.Sprintf("mundo %d op %d", k, i)
				if r.IntN(3) == 0 { // um setor novo, às vezes com erro
					s := sectors[r.IntN(4)]
					text := patchFields(r, r.IntN(10), r.IntN(3) == 0)
					if r.IntN(10) == 0 {
						text = "# vazio\n"
					}
					name := origName(s[0], s[1], s[2])
					w.m.files[name] = []byte(text)
					if err := emu.OS(map[string]any{"files": map[string]any{name: hex.EncodeToString([]byte(text))}}); err != nil {
						t.Fatal(err)
					}
				}
				prevR := q.ReplyWrite
				var o emuclient.Result
				if r.IntN(4) != 0 {
					s := sectors[r.IntN(len(sectors))]
					where += fmt.Sprintf(" ProcessLoadSectorOrder(%v)", s)
					rd.ProcessLoadSectorOrder(s[0], s[1], s[2])
					o = call(t, emu, "_Z22ProcessLoadSectorOrderiii", s[0], s[1], s[2])
				} else {
					where += " ReaderThreadLoop"
					for j, n := 0, r.IntN(4); j <= n; j++ {
						s, typ := sectors[r.IntN(len(sectors))], []int32{1, 1, 1, 7}[r.IntN(4)]
						if j == n {
							typ = readerthread.OrderTerminate
						}
						call(t, emu, "_Z11InsertOrder22TReaderThreadOrderTypeiiim", typ, s[0], s[1], s[2], uint32(0))
						q.InsertOrder(typ, s[0], s[1], s[2], 0)
					}
					rd.ReaderThreadLoop()
					o = call(t, emu, "_Z16ReaderThreadLoopPv", uint32(0))
				}
				if o.Thrown != nil || o.Exit != nil {
					t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
				}
				sameLog(t, where, w.log, o)
				rdSameQueues(t, emu, where, q, prevR)
				if q.ReplyWrite-q.ReplyRead > 150 {
					q.ReplyRead = q.ReplyWrite
					if err := emu.Write(rdPtr+12, w3le(uint32(q.ReplyRead))); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	})
}
