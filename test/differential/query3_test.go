package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cliente do QueryManager (query.c, fatia 3): as punições (a anotação, o
// nome bloqueado, o banimento da conta e do IP, a denúncia), a morte, os
// amigos, quem está online, a lista dos jogadores, as estatísticas das
// mortes e a leitura dos personagens, sobre a conexão da fatia 1. O teste
// compara o retorno, o que a consulta mandou, os erros e as saídas.

// qmArena é a memória dos argumentos no emulador (o scratch da conexão).
type qmArena struct {
	w   *qmWorld
	pos uint32
}

func (a *qmArena) alloc(n int) uint32 {
	p := a.w.scratch + a.pos
	a.pos += uint32(n+15) &^ 15
	return p
}

func (a *qmArena) str(s string) uint32 {
	p := a.alloc(len(s) + 1)
	a.w.put(p, append([]byte(s), 0))
	return p
}

func (a *qmArena) u32s(v []uint32) uint32 {
	p := a.alloc(4*len(v) + 4)
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], x)
	}
	a.w.put(p, b)
	return p
}

// fixed grava os textos em blocos de n bytes (char[n][...]).
func (a *qmArena) fixed(v []string, n int) uint32 {
	p := a.alloc(n*len(v) + 1)
	b := make([]byte, n*len(v))
	for i, s := range v {
		copy(b[n*i:n*i+n-1], s)
	}
	a.w.put(p, b)
	return p
}

// cut29 é o texto como ele fica num char[30].
func cut29(s string) string { return s[:min(len(s), 29)] }

func qmPunishment(r *rand.Rand) querymanager.Punishment {
	return querymanager.Punishment{
		Gamemaster: []string{"GM Synthetic", ""}[r.IntN(2)], Reason: []string{"Insulting", "Spam"}[r.IntN(2)],
		Action: []string{"Notation", ""}[r.IntN(2)], Comment: []string{"a comment", ""}[r.IntN(2)],
	}
}

// qmAnswer3 é a resposta da consulta k: os campos de cada uma.
func qmAnswer3(r *rand.Rand, k int) []byte {
	q := &qmBody{r: r}
	switch r.IntN(7) {
	case 0:
		q.byte(1)
		q.byte(byte([]int{0, 1, 2, 3, 4, 5}[r.IntN(6)]))
		return q.packet()
	case 1:
		q.byte([]byte{2, 3}[r.IntN(2)])
		return q.packet()
	}
	q.byte(0)
	switch k {
	case 0: // setNotation
		q.quad(r.Uint32())
	case 2: // banishAccount
		q.quad(r.Uint32())
		q.byte([]byte{0, 3, 30, 0xff, 0xfe}[r.IntN(5)])
		q.byte(byte(r.IntN(2)))
	case 9: // clearIsOnline
		q.word(uint16(r.IntN(0x10000)))
	case 10: // createPlayerlist
		q.byte(byte(r.IntN(3)))
	case 12: // loadPlayers
		n := r.IntN(6)
		q.quad(uint32(n))
		for i := 0; i < n; i++ {
			q.str(qmName(r))
			q.quad(0x40000000 + uint32(i))
		}
	}
	return q.packet()
}

func (w *qmWorld) step3(r *rand.Rand, where string) {
	t := w.t
	w.prepare(r)
	k := r.IntN(13)
	if k == 12 { // loadPlayers: só a resposta dele (outra daria um n qualquer, e o original escreve além)
		w.stream = nil
	}
	w.stream = append(qmAnswer3(r, k), w.stream...)
	if r.IntN(6) == 0 {
		w.stream = append([]byte{1, 0, 0}, w.stream...)
	}
	w.writes, w.reads, w.polls = nil, nil, nil
	if r.IntN(8) == 0 {
		w.writes = [][2]int32{{-1, 32}}
	}
	w.push()
	q := w.conn
	a := &qmArena{w: w}
	out := w.out
	w.put(out, make([]byte, 0x100))
	var o emuclient.Result
	var goRet, emuRet any
	mn := "_ZN23TQueryManagerConnection"
	id := r.Uint32()
	p := qmPunishment(r)
	pp := func() []any {
		return []any{a.str(p.Gamemaster), a.str(p.Reason), a.str(p.Action), a.str(p.Comment)}
	}
	callp := func(fn string, args ...any) emuclient.Result {
		return call(t, w.emu, mn+fn, args...)
	}
	switch k {
	case 0:
		where += " setNotation"
		s := pp()
		o = callp("11setNotationEmPcS0_S0_S0_Rm", w.obj, id, s[0], s[1], s[2], s[3], out)
		var n uint32
		ret := q.SetNotation(id, &p, &n)
		goRet, emuRet = fmt.Sprint(ret, n), fmt.Sprint(int32(o.EAX), w.u32(out))
	case 1:
		where += " setNamelock"
		s := pp()
		o = callp("11setNamelockEmPcS0_S0_S0_", w.obj, id, s[0], s[1], s[2], s[3])
		goRet, emuRet = q.SetNamelock(id, &p), int32(o.EAX)
	case 2:
		where += " banishAccount"
		s := pp()
		fw := r.IntN(2) == 0
		w.put(out, []byte{byte(b01(fw))})
		o = callp("13banishAccountEmPcS0_S0_S0_RbRiRm", w.obj, id, s[0], s[1], s[2], s[3], out, out+4, out+8)
		var days int32
		var n uint32
		ret := q.BanishAccount(id, &p, &fw, &days, &n)
		goRet = fmt.Sprint(ret, fw, days, n)
		emuRet = fmt.Sprint(int32(o.EAX), w.get(out, 1)[0] != 0, int32(w.u32(out+4)), w.u32(out+8))
	case 3:
		where += " reportStatement"
		n := r.IntN(5)
		st := make([]querymanager.Statement, n)
		var t1, t2, t3 []uint32
		var names, texts []string
		for i := range st {
			st[i] = querymanager.Statement{Time: []uint32{0, 0, r.Uint32()}[r.IntN(3)], CharacterID: r.Uint32(), Channel: r.Uint32N(10),
				Name: cut29(qmName(r)), Text: []string{"hello", "", "a longer statement text"}[r.IntN(3)]}
			t1, t2, t3 = append(t1, st[i].Time), append(t2, st[i].CharacterID), append(t3, st[i].Channel)
			names, texts = append(names, st[i].Name), append(texts, st[i].Text)
		}
		reason, comment, gm := "Insulting", "synthetic", "GM Synthetic"
		reporter, number := r.Uint32(), r.Uint32()
		o = callp("15reportStatementEmPcS0_S0_mmiPmS1_S1_PA30_cPA256_c", w.obj, id, a.str(reason), a.str(comment), a.str(gm),
			reporter, number, int32(n), a.u32s(t1), a.u32s(t2), a.u32s(t3), a.fixed(names, 30), a.fixed(texts, 256))
		goRet, emuRet = q.ReportStatement(id, reason, comment, gm, reporter, number, st), int32(o.EAX)
	case 4:
		where += " banishIPAddress"
		s := pp()
		o = callp("15banishIPAddressEmPcS0_S0_S0_", w.obj, id, s[0], s[1], s[2], s[3])
		goRet, emuRet = q.BanishIPAddress(id, &p), int32(o.EAX)
	case 5:
		where += " logCharacterDeath"
		level, killer, name, unj, tm := r.Int32N(200), r.Uint32(), qmName(r), r.IntN(2) == 0, r.Int32()
		o = callp("17logCharacterDeathEmimPcbl", w.obj, id, level, killer, a.str(name), b01(unj), tm)
		goRet, emuRet = q.LogCharacterDeath(id, level, killer, name, unj, tm), int32(o.EAX)
	case 6:
		where += " addBuddy"
		b := r.Uint32()
		o = callp("8addBuddyEmm", w.obj, id, b)
		goRet, emuRet = q.AddBuddy(id, b), int32(o.EAX)
	case 7:
		where += " removeBuddy"
		b := r.Uint32()
		o = callp("11removeBuddyEmm", w.obj, id, b)
		goRet, emuRet = q.RemoveBuddy(id, b), int32(o.EAX)
	case 8:
		where += " decrementIsOnline"
		o = callp("17decrementIsOnlineEm", w.obj, id)
		goRet, emuRet = q.DecrementIsOnline(id), int32(o.EAX)
	case 9:
		where += " clearIsOnline"
		var n int32
		ret := q.ClearIsOnline(&n)
		o = callp("13clearIsOnlineERi", w.obj, out)
		goRet, emuRet = fmt.Sprint(ret, n), fmt.Sprint(int32(o.EAX), int32(w.u32(out)))
	case 10:
		where += " createPlayerlist"
		n := []int32{0, 2, 4, -1}[r.IntN(4)]
		players := make([]querymanager.OnlinePlayer, max(n, 0))
		var ptrs, levels []uint32
		var profs []string
		for i := range players {
			players[i] = querymanager.OnlinePlayer{Name: qmName(r), Level: r.Int32N(300), Profession: []string{"Knight", "Druid", ""}[r.IntN(3)]}
			ptrs = append(ptrs, a.str(players[i].Name))
			levels = append(levels, uint32(players[i].Level))
			profs = append(profs, players[i].Profession)
		}
		w.put(out, []byte{0x55})
		o = callp("16createPlayerlistEiPPcPiPA30_cRb", w.obj, n, a.u32s(ptrs), a.u32s(levels), a.fixed(profs, 30), out)
		rec := true
		ret := q.CreatePlayerlist(n, players, &rec)
		er := w.get(out, 1)[0]
		goRet, emuRet = fmt.Sprint(ret, rec), fmt.Sprint(int32(o.EAX), er != 0)
	case 11:
		where += " logKilledCreatures"
		n := r.IntN(4)
		races := make([]querymanager.KilledCreature, n)
		var ptrs, k1, k2 []uint32
		for i := range races {
			races[i] = querymanager.KilledCreature{Name: []string{"rat", "dragon lord"}[r.IntN(2)], Killed: r.Int32N(1000), Killer: r.Int32N(10)}
			ptrs, k1, k2 = append(ptrs, a.str(races[i].Name)), append(k1, uint32(races[i].Killed)), append(k2, uint32(races[i].Killer))
		}
		o = callp("18logKilledCreaturesEiPPcPiS2_", w.obj, int32(n), a.u32s(ptrs), a.u32s(k1), a.u32s(k2))
		goRet, emuRet = q.LogKilledCreatures(races), int32(o.EAX)
	default:
		where += " loadPlayers"
		names := make([]string, 16)
		ids := make([]uint32, 16)
		namesA, idsA := a.alloc(30*16), a.alloc(4*16)
		w.put(namesA, make([]byte, 30*16))
		w.put(idsA, make([]byte, 4*16))
		o = callp("11loadPlayersEmRiPA30_cPm", w.obj, id, out, namesA, idsA)
		n := int32(0)
		ret := q.LoadPlayers(id, &n, names, ids)
		en := int32(w.u32(out))
		var g, e []string
		for i := int32(0); i < n; i++ {
			g = append(g, fmt.Sprint(names[i], ids[i]))
		}
		for i := int32(0); i < en && i < 16; i++ {
			e = append(e, fmt.Sprint(cString(w.get(namesA+uint32(30*i), 30)), w.u32(idsA+uint32(4*i))))
		}
		goRet, emuRet = fmt.Sprint(ret, n, g), fmt.Sprint(int32(o.EAX), en, e)
	}
	w.compare(where, o, goRet, emuRet)
}

func TestQueryManagerRecordsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12601, 269, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range []string{"_ZN23TQueryManagerConnectionC1Ei", "_ZN23TQueryManagerConnectionC2Ei",
			"_ZN23TQueryManagerConnectionD1Ev", "_ZN23TQueryManagerConnectionD2Ev",
			"_ZN23TQueryManagerConnection11loadPlayersEmRiPA30_cPm"} {
			if err := emu.Restore(fn); err != nil {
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
				w.step3(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
