package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cliente do QueryManager (query.c, fatia 5): os recordes, o censo, as
// estatísticas das mortes, quem está online nos mundos, os mundos, a carga
// do servidor e os pagamentos (sintéticos), sobre a conexão da fatia 1. O
// teste compara o retorno, o que a consulta mandou, os erros e as saídas.

func qmAnswer5(r *rand.Rand, k int) []byte {
	q := &qmBody{r: r}
	switch r.IntN(7) {
	case 0:
		q.byte(1)
		q.byte(byte([]int{0, 1, 2, 3, 4}[r.IntN(5)]))
		return q.packet()
	case 1:
		q.byte([]byte{2, 3}[r.IntN(2)])
		return q.packet()
	}
	q.byte(0)
	switch k {
	case 3, 4: // getPlayersOnline, getWorlds
		n := r.IntN(5)
		q.byte(byte(n))
		for i := 0; i < n; i++ {
			q.str([]string{"Antica", "Secura", "A World With A Very Long Name Here"}[r.IntN(3)])
			if k == 3 {
				q.word(uint16(r.IntN(2000)))
			}
		}
	case 5: // getServerLoad
		for i := 0; i < 600; i++ {
			q.word([]uint16{0, 7, 0xffff, 0xfffe, uint16(r.IntN(0x10000))}[r.IntN(5)])
		}
	case 6, 7: // insertPaymentData
		q.quad(r.Uint32())
	case 8: // addPaymentOld
		q.byte(byte(r.IntN(6)))
	case 9: // cancelPaymentOld
		q.byte(byte(r.IntN(2)))
		q.str([]string{"ok", "", "a payment message that is longer than fifty characters in total"}[r.IntN(3)])
	case 10: // addPaymentNew
		c := []byte{0, 3, 5, 5}[r.IntN(4)]
		q.byte(c)
		if c == 5 || r.IntN(4) == 0 {
			q.str([]string{"error text", ""}[r.IntN(2)])
		}
	case 11: // cancelPaymentNew
		q.byte(byte(r.IntN(2)))
		q.byte(byte(r.IntN(2)))
		q.str([]string{"done", ""}[r.IntN(2)])
	}
	return q.packet()
}

func (w *qmWorld) step5(r *rand.Rand, where string) {
	t := w.t
	w.prepare(r)
	k := r.IntN(12)
	if k == 3 || k == 4 {
		w.stream = nil
	}
	w.stream = append(qmAnswer5(r, k), w.stream...)
	if r.IntN(6) == 0 && k != 3 && k != 4 {
		w.stream = append([]byte{1, 0, 0}, w.stream...)
	}
	w.writes, w.reads, w.polls = nil, nil, nil
	if r.IntN(8) == 0 && k != 3 && k != 4 {
		w.writes = [][2]int32{{-1, 32}}
	}
	w.push()
	q := w.conn
	a := &qmArena{w: w}
	out := w.out
	w.put(out, make([]byte, 0x1000))
	var o emuclient.Result
	var goRet, emuRet any
	mn := "_ZN23TQueryManagerConnection"
	callp := func(fn string, args ...any) emuclient.Result { return call(t, w.emu, mn+fn, args...) }
	payment := func() (querymanager.PaymentData, []any) {
		p := querymanager.PaymentData{Account: r.Uint32(), Product: r.Uint32N(10), Amount: r.Uint32N(10000), Currency: []string{"EUR", "USD"}[r.IntN(2)]}
		args := []any{p.Account, p.Product}
		for i := range p.Texts {
			p.Texts[i] = []string{"", "Synthetic", "Street 1"}[r.IntN(3)]
			args = append(args, a.str(p.Texts[i]))
		}
		return p, append(args, p.Amount, a.str(p.Currency))
	}
	switch k {
	case 0:
		where += " createHighscores"
		n := r.IntN(4)
		rows := make([]querymanager.Highscore, n)
		cols := make([][]uint32, 11)
		for i := range rows {
			rows[i].CharacterID, rows[i].Experience = r.Uint32(), r.Int32()
			cols[0], cols[1] = append(cols[0], rows[i].CharacterID), append(cols[1], uint32(rows[i].Experience))
			for j := range rows[i].Levels {
				rows[i].Levels[j] = r.Int32N(0x20000)
				cols[2+j] = append(cols[2+j], uint32(rows[i].Levels[j]))
			}
		}
		args := []any{w.obj, int32(n)}
		for _, c := range cols {
			args = append(args, a.u32s(c))
		}
		o = callp("16createHighscoresEiPmPiS1_S1_S1_S1_S1_S1_S1_S1_S1_", args...)
		goRet, emuRet = q.CreateHighscores(rows), int32(o.EAX)
	case 1:
		where += " createCensus"
		o = callp("12createCensusEv", w.obj)
		goRet, emuRet = q.CreateCensus(), int32(o.EAX)
	case 2:
		where += " createKillStatistics"
		o = callp("20createKillStatisticsEv", w.obj)
		goRet, emuRet = q.CreateKillStatistics(), int32(o.EAX)
	case 3:
		where += " getPlayersOnline"
		o = callp("16getPlayersOnlineERiPA30_cPt", w.obj, out, out+0x10, out+0x200)
		var n int32
		worlds, counts := make([]string, 8), make([]uint16, 8)
		ret := q.GetPlayersOnline(&n, worlds, counts)
		en := int32(w.u32(out))
		var g, e []string
		for i := int32(0); i < n; i++ {
			g = append(g, fmt.Sprint(worlds[i], counts[i]))
		}
		for i := int32(0); i < en; i++ {
			e = append(e, fmt.Sprint(cString(w.get(out+0x10+uint32(30*i), 30)), binary.LittleEndian.Uint16(w.get(out+0x200+uint32(2*i), 2))))
		}
		goRet, emuRet = fmt.Sprint(ret, n, g), fmt.Sprint(int32(o.EAX), en, e)
	case 4:
		where += " getWorlds"
		o = callp("9getWorldsERiPA30_c", w.obj, out, out+0x10)
		var n int32
		worlds := make([]string, 8)
		ret := q.GetWorlds(&n, worlds)
		en := int32(w.u32(out))
		var e []string
		for i := int32(0); i < en; i++ {
			e = append(e, cString(w.get(out+0x10+uint32(30*i), 30)))
		}
		goRet, emuRet = fmt.Sprint(ret, n, worlds[:n]), fmt.Sprint(int32(o.EAX), en, e)
	case 5:
		where += " getServerLoad"
		world, kind := []string{"Antica", ""}[r.IntN(2)], byte(r.IntN(3))
		o = callp("13getServerLoadEPciPi", w.obj, a.str(world), int32(kind), out)
		var load [600]int32
		ret := q.GetServerLoad(world, kind, &load)
		e := w.get(out, 2400)
		var ev [600]int32
		for i := range ev {
			ev[i] = int32(binary.LittleEndian.Uint32(e[4*i:]))
		}
		goRet, emuRet = fmt.Sprint(ret, load), fmt.Sprint(int32(o.EAX), ev)
	case 6:
		where += " insertPaymentDataOld"
		p, args := payment()
		extra := r.Uint32()
		o = callp("20insertPaymentDataOldEmmPcS0_S0_S0_S0_S0_S0_S0_S0_S0_S0_S0_mS0_mRm", append(append([]any{w.obj}, args...), extra, out)...)
		var id uint32
		ret := q.InsertPaymentDataOld(&p, extra, &id)
		goRet, emuRet = fmt.Sprint(ret, id), fmt.Sprint(int32(o.EAX), w.u32(out))
	case 7:
		where += " insertPaymentDataNew"
		p, args := payment()
		extra := []string{"", "extra"}[r.IntN(2)]
		o = callp("20insertPaymentDataNewEmmPcS0_S0_S0_S0_S0_S0_S0_S0_S0_S0_S0_mS0_S0_Rm", append(append([]any{w.obj}, args...), a.str(extra), out)...)
		var id uint32
		ret := q.InsertPaymentDataNew(&p, extra, &id)
		goRet, emuRet = fmt.Sprint(ret, id), fmt.Sprint(int32(o.EAX), w.u32(out))
	case 8:
		where += " addPaymentOld"
		acct, code, id, days := r.Uint32(), "SYNTH-CODE", r.Uint32(), r.Int32N(400)
		o = callp("13addPaymentOldEmPcmiRi", w.obj, acct, a.str(code), id, days, out)
		var res int32
		ret := q.AddPaymentOld(acct, code, id, days, &res)
		goRet, emuRet = fmt.Sprint(ret, res), fmt.Sprint(int32(o.EAX), int32(w.u32(out)))
	case 9:
		where += " cancelPaymentOld"
		x, y, z := r.Uint32(), r.Uint32(), r.Uint32()
		o = callp("16cancelPaymentOldEmmmRbPc", w.obj, x, y, z, out, out+0x10)
		var c bool
		var m string
		ret := q.CancelPaymentOld(x, y, z, &c, &m)
		goRet, emuRet = fmt.Sprint(ret, c, m), fmt.Sprint(int32(o.EAX), w.get(out, 1)[0] != 0, cString(w.get(out+0x10, 64)))
	case 10:
		where += " addPaymentNew"
		code, id := "SYNTH-CODE", r.Uint32()
		o = callp("13addPaymentNewEPcmRiS0_", w.obj, a.str(code), id, out, out+0x10)
		var res int32
		var m string
		ret := q.AddPaymentNew(code, id, &res, &m)
		goRet, emuRet = fmt.Sprint(ret, res, m), fmt.Sprint(int32(o.EAX), int32(w.u32(out)), cString(w.get(out+0x10, 128)))
	default:
		where += " cancelPaymentNew"
		x, y, code := r.Uint32(), r.Uint32(), "SYNTH-CODE"
		o = callp("16cancelPaymentNewEmmPcRbS1_S0_", w.obj, x, y, a.str(code), out, out+4, out+0x10)
		var b1, b2 bool
		var m string
		ret := q.CancelPaymentNew(x, y, code, &b1, &b2, &m)
		goRet = fmt.Sprint(ret, b1, b2, m)
		emuRet = fmt.Sprint(int32(o.EAX), w.get(out, 1)[0] != 0, w.get(out+4, 1)[0] != 0, cString(w.get(out+0x10, 64)))
	}
	w.compare(where, o, goRet, emuRet)
}

func TestQueryManagerStatsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12801, 277, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range []string{"C1Ei", "C2Ei", "D1Ev", "D2Ev"} {
			if err := emu.Restore("_ZN23TQueryManagerConnection" + fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &qmWorld{t: t, emu: emu}
			var err error
			if w.scratch, err = emu.Alloc(0x12000, nil); err != nil {
				t.Fatal(err)
			}
			if w.out, err = emu.Alloc(0x5000, nil); err != nil {
				t.Fatal(err)
			}
			w.setConfig(r)
			w.prepare(r)
			w.stream = []byte{1, 0, 0}
			w.writes, w.reads, w.polls, w.connect, w.sockFd = nil, nil, nil, nil, 30
			w.push()
			if w.obj, err = emu.Alloc(0x30, nil); err != nil {
				t.Fatal(err)
			}
			o := call(t, emu, "_ZN23TQueryManagerConnectionC1Ei", w.obj, int32(0x4000))
			w.conn = querymanager.NewConnection(0x4000, &w.cfg, w.env(), w.env())
			w.compare(fmt.Sprintf("mundo %d: a conexão", k), o, nil, nil)
			for i := 0; i < ops; i++ {
				w.step5(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
