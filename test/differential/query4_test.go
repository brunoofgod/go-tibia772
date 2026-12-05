package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cliente do QueryManager (query.c, fatia 4): as casas (os leilões, as
// transferências, os despejos, os donos, a lista das casas do mapa) e os
// personagens mantidos, apagados e escondidos, sobre a conexão da fatia 1.
// As funções de verdade voltam no lugar do QueryManager falso do
// emulador. O teste compara o retorno, o que a consulta mandou, os erros e
// as saídas.

const qm4Cap = 8 // o tamanho das saídas das listas

func qmAnswer4(r *rand.Rand, k int) []byte {
	q := &qmBody{r: r}
	if r.IntN(6) == 0 {
		q.byte([]byte{1, 2, 3}[r.IntN(3)])
		return q.packet()
	}
	q.byte(0)
	n := r.IntN(qm4Cap + 3) // às vezes mais do que cabe
	switch k {
	case 0, 1, 2: // as casas com o personagem, o nome e o preço
		q.word(uint16(n))
		for i := 0; i < n; i++ {
			q.word(uint16(r.IntN(1000)))
			q.quad(r.Uint32())
			q.str(qmName(r))
			q.quad(r.Uint32())
		}
	case 3: // evictFreeAccounts
		q.word(uint16(n))
		for i := 0; i < n; i++ {
			q.word(uint16(r.IntN(1000)))
			q.quad(r.Uint32())
		}
	case 4, 5: // as listas de casas
		q.word(uint16(n))
		for i := 0; i < n; i++ {
			q.word(uint16(r.IntN(1000)))
		}
	case 6: // evictExGuildleaders: até o que foi mandado
		n = min(n, qm4Cap)
		q.word(uint16(n))
		for i := 0; i < n; i++ {
			q.word(uint16(r.IntN(1000)))
		}
	case 13, 14, 15: // os personagens
		n = min(n, qm4Cap)
		q.quad(uint32(n))
		for i := 0; i < n; i++ {
			q.quad(r.Uint32())
		}
	}
	return q.packet()
}

func (w *qmWorld) step4(r *rand.Rand, where string) {
	t := w.t
	w.prepare(r)
	k := r.IntN(17)
	if k == 6 || k >= 13 { // as que não conferem o tamanho: só a resposta delas
		w.stream = nil
	}
	w.stream = append(qmAnswer4(r, k), w.stream...)
	if r.IntN(6) == 0 && k != 6 && k < 13 {
		w.stream = append([]byte{1, 0, 0}, w.stream...)
	}
	w.writes, w.reads, w.polls = nil, nil, nil
	if r.IntN(8) == 0 && k != 6 && k < 13 {
		w.writes = [][2]int32{{-1, 32}}
	}
	w.push()
	q := w.conn
	a := &qmArena{w: w}
	out := w.out
	w.put(out, make([]byte, 0x800))
	var o emuclient.Result
	var goRet, emuRet any
	mn := "_ZN23TQueryManagerConnection"
	callp := func(fn string, args ...any) emuclient.Result { return call(t, w.emu, mn+fn, args...) }
	limit := int32(r.IntN(qm4Cap + 1))
	w.put(out, binary.LittleEndian.AppendUint32(nil, uint32(limit)))
	n := limit
	// as saídas: n (out), as casas (+0x10), os personagens (+0x40), os nomes (+0x80), os preços (+0x200)
	deals := func(fn string, f func(*int32, []querymanager.HouseDeal) int32) {
		where += " " + fn
		o = callp(fn, w.obj, out, out+0x10, out+0x40, out+0x80, out+0x200)
		d := make([]querymanager.HouseDeal, qm4Cap+3)
		ret := f(&n, d)
		var g, e []string
		en := int32(w.u32(out))
		if ret == 0 {
			for i := int32(0); i < n; i++ {
				g = append(g, fmt.Sprint(d[i].House, d[i].CharacterID, d[i].Name, d[i].Price))
			}
		}
		if int32(o.EAX) == 0 {
			for i := int32(0); i < en; i++ {
				e = append(e, fmt.Sprint(binary.LittleEndian.Uint16(w.get(out+0x10+uint32(2*i), 2)), w.u32(out+0x40+uint32(4*i)),
					cString(w.get(out+0x80+uint32(30*i), 30)), int32(w.u32(out+0x200+uint32(4*i)))))
			}
		}
		goRet, emuRet = fmt.Sprint(ret, n, g), fmt.Sprint(int32(o.EAX), en, e)
	}
	list := func(fn string, f func(*int32, []uint16) int32) {
		where += " " + fn
		o = callp(fn, w.obj, out, out+0x10)
		h := make([]uint16, qm4Cap+3)
		ret := f(&n, h)
		var g, e []uint16
		en := int32(w.u32(out))
		if ret == 0 {
			g = h[:n]
		}
		if int32(o.EAX) == 0 {
			for i := int32(0); i < en; i++ {
				e = append(e, binary.LittleEndian.Uint16(w.get(out+0x10+uint32(2*i), 2)))
			}
		}
		goRet, emuRet = fmt.Sprint(ret, n, g), fmt.Sprint(int32(o.EAX), en, e)
	}
	chars := func(fn string, f func(uint32, *int32, []uint32) int32) {
		where += " " + fn
		from := r.Uint32()
		o = callp(fn, w.obj, from, out, out+0x40)
		ids := make([]uint32, qm4Cap)
		cnt := limit
		ret := f(from, &cnt, ids)
		en := int32(w.u32(out))
		var g, e []uint32
		if ret == 0 {
			g = ids[:cnt]
		}
		for i := int32(0); i < en && int32(o.EAX) == 0; i++ {
			e = append(e, w.u32(out+0x40+uint32(4*i)))
		}
		goRet, emuRet = fmt.Sprint(ret, cnt, g), fmt.Sprint(int32(o.EAX), en, e)
	}
	house := uint16(r.IntN(1000))
	switch k {
	case 0:
		deals("14finishAuctionsERiPtPmPA30_cPi", q.FinishAuctions)
	case 1:
		deals("14transferHousesERiPtPmPA30_cPi", q.TransferHouses)
	case 2:
		deals("14getHouseOwnersERiPtPmPA30_cPi", q.GetHouseOwners)
	case 3:
		where += " evictFreeAccounts"
		o = callp("17evictFreeAccountsERiPtPm", w.obj, out, out+0x10, out+0x40)
		ev := make([]querymanager.HouseEviction, qm4Cap+3)
		ret := q.EvictFreeAccounts(&n, ev)
		var g, e []string
		en := int32(w.u32(out))
		if ret == 0 {
			for i := int32(0); i < n; i++ {
				g = append(g, fmt.Sprint(ev[i].House, ev[i].Owner))
			}
		}
		if int32(o.EAX) == 0 {
			for i := int32(0); i < en; i++ {
				e = append(e, fmt.Sprint(binary.LittleEndian.Uint16(w.get(out+0x10+uint32(2*i), 2)), w.u32(out+0x40+uint32(4*i))))
			}
		}
		goRet, emuRet = fmt.Sprint(ret, n, g), fmt.Sprint(int32(o.EAX), en, e)
	case 4:
		list("22evictDeletedCharactersERiPt", q.EvictDeletedCharacters)
	case 5:
		list("11getAuctionsERiPt", q.GetAuctions)
	case 6:
		where += " evictExGuildleaders"
		m := r.Int32N(qm4Cap + 1)
		houses := make([]uint16, qm4Cap)
		leaders := make([]uint32, qm4Cap)
		hb := make([]byte, 2*qm4Cap)
		for i := range houses {
			houses[i], leaders[i] = uint16(r.IntN(1000)), r.Uint32()
			binary.LittleEndian.PutUint16(hb[2*i:], houses[i])
		}
		ha := a.alloc(len(hb))
		w.put(ha, hb)
		o = callp("19evictExGuildleadersEiRiPtPm", w.obj, m, out, ha, a.u32s(leaders))
		var cnt int32
		ret := q.EvictExGuildleaders(m, &cnt, houses, leaders)
		eb := w.get(ha, 2*qm4Cap)
		var e []uint16
		for i := 0; i < qm4Cap; i++ {
			e = append(e, binary.LittleEndian.Uint16(eb[2*i:]))
		}
		gc, ec := int32(-1), int32(-1)
		if ret == 0 {
			gc = cnt
		}
		if int32(o.EAX) == 0 {
			ec = int32(w.u32(out))
		}
		goRet, emuRet = fmt.Sprint(ret, gc, houses), fmt.Sprint(int32(o.EAX), ec, e)
	case 7:
		id, ban := r.Uint32(), r.IntN(2) == 0
		where += " excludeFromAuctions"
		o = callp("19excludeFromAuctionsEmb", w.obj, id, b01(ban))
		goRet, emuRet = q.ExcludeFromAuctions(id, ban), int32(o.EAX)
	case 8:
		where += " cancelHouseTransfer"
		o = callp("19cancelHouseTransferEt", w.obj, int32(house))
		goRet, emuRet = q.CancelHouseTransfer(house), int32(o.EAX)
	case 9:
		owner, paid := r.Uint32(), r.Int32()
		if r.IntN(2) == 0 {
			where += " insertHouseOwner"
			o = callp("16insertHouseOwnerEtmi", w.obj, int32(house), owner, paid)
			goRet = q.InsertHouseOwner(house, owner, paid)
		} else {
			where += " updateHouseOwner"
			o = callp("16updateHouseOwnerEtmi", w.obj, int32(house), owner, paid)
			goRet = q.UpdateHouseOwner(house, owner, paid)
		}
		emuRet = int32(o.EAX)
	case 10:
		where += " deleteHouseOwner"
		o = callp("16deleteHouseOwnerEt", w.obj, int32(house))
		goRet, emuRet = q.DeleteHouseOwner(house), int32(o.EAX)
	case 11:
		where += " startAuction"
		o = callp("12startAuctionEt", w.obj, int32(house))
		goRet, emuRet = q.StartAuction(house), int32(o.EAX)
	case 12:
		where += " insertHouses"
		m := r.IntN(4)
		hs := make([]querymanager.HouseRecord, m)
		var ids []byte
		var names, descs []uint32
		var rents, sizes, xs, ys, zs []uint32
		var towns []string
		var guild []byte
		for i := range hs {
			hs[i] = querymanager.HouseRecord{ID: uint16(r.IntN(1000)), Name: "Synthetic House", Rent: r.Int32N(10000),
				Description: []string{"", "a house"}[r.IntN(2)], Size: r.Int32N(0x20000), X: 32000 + r.Int32N(100), Y: 32000 + r.Int32N(100),
				Z: r.Int32N(16), Town: []string{"Thais", "Carlin"}[r.IntN(2)], GuildHouse: r.IntN(2) == 0}
			ids = binary.LittleEndian.AppendUint16(ids, hs[i].ID)
			names, descs = append(names, a.str(hs[i].Name)), append(descs, a.str(hs[i].Description))
			rents, sizes = append(rents, uint32(hs[i].Rent)), append(sizes, uint32(hs[i].Size))
			xs, ys, zs = append(xs, uint32(hs[i].X)), append(ys, uint32(hs[i].Y)), append(zs, uint32(hs[i].Z))
			towns = append(towns, hs[i].Town)
			guild = append(guild, byte(b01(hs[i].GuildHouse)))
		}
		ia := a.alloc(len(ids) + 2)
		w.put(ia, append(ids, 0, 0))
		ga := a.alloc(len(guild) + 1)
		w.put(ga, append(guild, 0))
		o = callp("12insertHousesEiPtPPcPiS2_S3_S3_S3_S3_PA30_cPb", w.obj, int32(m), ia, a.u32s(names), a.u32s(rents), a.u32s(descs),
			a.u32s(sizes), a.u32s(xs), a.u32s(ys), a.u32s(zs), a.fixed(towns, 30), ga)
		goRet, emuRet = q.InsertHouses(hs), int32(o.EAX)
	case 13:
		chars("17getKeptCharactersEmRiPm", q.GetKeptCharacters)
	case 14:
		chars("20getDeletedCharactersEmRiPm", q.GetDeletedCharacters)
	case 15:
		chars("19getHiddenCharactersEmRiPm", q.GetHiddenCharacters)
	default:
		id := r.Uint32()
		where += " deleteOldCharacter"
		o = callp("18deleteOldCharacterEm", w.obj, id)
		goRet, emuRet = q.DeleteOldCharacter(id), int32(o.EAX)
	}
	w.compare(where, o, goRet, emuRet)
}

func TestQueryManagerHousesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12701, 271, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range []string{"C1Ei", "C2Ei", "D1Ev", "D2Ev",
			"14finishAuctionsERiPtPmPA30_cPi", "14transferHousesERiPtPmPA30_cPi", "14getHouseOwnersERiPtPmPA30_cPi",
			"17evictFreeAccountsERiPtPm", "22evictDeletedCharactersERiPt", "11getAuctionsERiPt", "19evictExGuildleadersEiRiPtPm",
			"19excludeFromAuctionsEmb", "19cancelHouseTransferEt", "12startAuctionEt", "16insertHouseOwnerEtmi",
			"16updateHouseOwnerEtmi", "16deleteHouseOwnerEt", "12insertHousesEiPtPPcPiS2_S3_S3_S3_S3_PA30_cPb"} {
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
				w.step4(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
