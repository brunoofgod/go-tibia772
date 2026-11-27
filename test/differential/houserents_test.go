package differential

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/housefile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// rentSrv tem as moedas de 1, 100 e 10.000 e a carta das casas.
var rentSrv = cleanupSrv + `TypeID = 143
Name = "a gold coin"
Flags = {Cumulative, Take}
Attributes = {Meaning=1}
TypeID = 144
Name = "a platinum coin"
Flags = {Cumulative, Take}
Attributes = {Meaning=2}
TypeID = 145
Name = "a crystal coin"
Flags = {Cumulative, Take}
Attributes = {Meaning=3}
TypeID = 146
Name = "a letter"
Flags = {Text, Take}
Attributes = {Meaning=26}
`

const (
	houseOffHelp  = 0x334
	rentWorldName = "Antica's"
)

// fakeAuctions é o QueryManager de leilões do lado Go, igual a
// querymanager.py: as linhas vêm de data e cada chamada vira uma linha do
// stream "qm".
type fakeAuctions struct {
	data    map[string][]any
	results map[string]int
	got     []string
}

func (f *fakeAuctions) rec(method, args string) error {
	if args != "" {
		args = ", " + args
	}
	f.got = append(f.got, fmt.Sprintf(`{"method": "%s"%s}`, method, args))
	if f.results[method] != 0 {
		return errors.New("falha")
	}
	return nil
}

func (f *fakeAuctions) rows(method string, capacity int) []any {
	r := f.data[method]
	return r[:min(len(r), max(capacity, 0))]
}

func (f *fakeAuctions) results4(method string, capacity int) ([][4]any, error) {
	var out [][4]any
	for _, x := range f.rows(method, capacity) {
		out = append(out, x.([4]any))
	}
	return out, f.rec(method, fmt.Sprintf(`"capacity": %d`, capacity))
}

func (f *fakeAuctions) FinishAuctions(capacity int) ([]port.AuctionResult, error) {
	rows, err := f.results4("finishAuctions", capacity)
	var out []port.AuctionResult
	for _, x := range rows {
		out = append(out, port.AuctionResult{HouseID: x[0].(uint16), CharacterID: x[1].(uint32), Name: x[2].(string), Price: x[3].(int32)})
	}
	return out, err
}

func (f *fakeAuctions) TransferHouses(capacity int) ([]port.HouseTransfer, error) {
	rows, err := f.results4("transferHouses", capacity)
	var out []port.HouseTransfer
	for _, x := range rows {
		out = append(out, port.HouseTransfer{HouseID: x[0].(uint16), NewOwner: x[1].(uint32), Name: x[2].(string), Price: x[3].(int32)})
	}
	return out, err
}

func (f *fakeAuctions) EvictFreeAccounts(capacity int) ([]port.HouseEviction, error) {
	var out []port.HouseEviction
	for _, x := range f.rows("evictFreeAccounts", capacity) {
		e := x.([2]any)
		out = append(out, port.HouseEviction{HouseID: e[0].(uint16), OwnerID: e[1].(uint32)})
	}
	return out, f.rec("evictFreeAccounts", fmt.Sprintf(`"capacity": %d`, capacity))
}

func (f *fakeAuctions) ids(method string, capacity int) ([]uint16, error) {
	var out []uint16
	for _, x := range f.rows(method, capacity) {
		out = append(out, x.(uint16))
	}
	return out, f.rec(method, fmt.Sprintf(`"capacity": %d`, capacity))
}

func (f *fakeAuctions) EvictDeletedCharacters(capacity int) ([]uint16, error) {
	return f.ids("evictDeletedCharacters", capacity)
}

func (f *fakeAuctions) GetAuctions(capacity int) ([]uint16, error) {
	return f.ids("getAuctions", capacity)
}

func (f *fakeAuctions) EvictExGuildleaders(houses []port.HouseEviction, capacity int) ([]uint16, error) {
	want := map[uint16]bool{}
	for _, x := range f.data["evictExGuildleaders"] {
		want[x.(uint16)] = true
	}
	var given []string
	var out []uint16
	for _, h := range houses {
		given = append(given, fmt.Sprintf("[%d, %d]", h.HouseID, h.OwnerID))
		if want[h.HouseID] && len(out) < max(capacity, 0) {
			out = append(out, h.HouseID)
		}
	}
	err := f.rec("evictExGuildleaders", fmt.Sprintf(`"houses": [%s], "capacity": %d`, strings.Join(given, ", "), capacity))
	return out, err
}

func (f *fakeAuctions) ExcludeFromAuctions(char uint32, banish bool) error {
	b := 0
	if banish {
		b = 1
	}
	return f.rec("excludeFromAuctions", fmt.Sprintf(`"char": %d, "banish": %d`, char, b))
}

func (f *fakeAuctions) CancelHouseTransfer(h uint16) error {
	return f.rec("cancelHouseTransfer", fmt.Sprintf(`"house": %d`, h))
}
func (f *fakeAuctions) StartAuction(h uint16) error {
	return f.rec("startAuction", fmt.Sprintf(`"house": %d`, h))
}
func (f *fakeAuctions) DeleteHouseOwner(h uint16) error {
	return f.rec("deleteHouseOwner", fmt.Sprintf(`"house": %d`, h))
}
func (f *fakeAuctions) InsertHouseOwner(h uint16, owner uint32, paid int32) error {
	return f.rec("insertHouseOwner", fmt.Sprintf(`"house": %d, "owner": %d, "paidUntil": %d`, h, owner, paid))
}
func (f *fakeAuctions) UpdateHouseOwner(h uint16, owner uint32, paid int32) error {
	return f.rec("updateHouseOwner", fmt.Sprintf(`"house": %d, "owner": %d, "paidUntil": %d`, h, owner, paid))
}

// ownersDirectory é o getHouseOwners do lado Go, que também registra a
// chamada no formato do stream "qm".
type ownersDirectory struct {
	*fakeDirectory
	f *fakeAuctions
}

func (d ownersDirectory) GetHouseOwners(capacity int) ([]port.HouseOwner, error) {
	o, _ := d.fakeDirectory.GetHouseOwners(capacity)
	return o, d.f.rec("getHouseOwners", fmt.Sprintf(`"capacity": %d`, capacity))
}

type rentWorld struct {
	*cleanupWorld
	qma *fakeAuctions
	// funds é quanto ouro cada personagem recebeu em cada depot (giveMoney).
	funds map[[2]int64]int32
	rents *housing.Rents
	money housing.Money
}

func newRentWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *rentWorld {
	t.Helper()
	cw := newCleanupWorldSrv(t, emu, r, rentSrv)
	w := &rentWorld{cleanupWorld: cw, qma: &fakeAuctions{data: map[string][]any{}, results: map[string]int{}},
		funds: map[[2]int64]int32{}}
	if err := emu.WriteGlobalBytes("WorldName", []byte(rentWorldName+"\x00")); err != nil {
		t.Fatal(err)
	}
	info := objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.log}
	w.money = housing.Money{Houses: w.reg, Store: w.st, Info: info}
	w.rents = &housing.Rents{Houses: w.reg, Store: w.st, Pool: w.pool, Depots: w.cl.Depots, Cleanup: w.cl,
		Money: w.money, QM: w.qma, Owners: ownersDirectory{w.qm, w.qma}, World: rentWorldName,
		Now: func() int32 { return ownersNow }}
	return w
}

// setRents dá às casas aluguel, vencimento, guilda e leilão aleatórios, e
// sorteia o PaymentExtension.
func (w *rentWorld) setRents(r *rand.Rand) {
	for i := range w.reg.Houses {
		h := &w.reg.Houses[i]
		h.Rent = uint32([]int{0, 50, 1000, 2500, 99999, 99999}[r.IntN(6)])
		if f := w.funds[[2]int64{int64(h.OwnerID), int64(h.DepotNr)}]; f > 0 && r.IntN(3) == 0 {
			h.Rent = uint32(f + int32(r.IntN(2))) // o dinheiro exato, ou um a mais
		}
		h.PaidUntil = int32(ownersNow + []int{-30 * 86400, -7 * 86400, -7 * 86400, -6*86400 - 1000, -6*86400 - 1000,
			-6*86400 + 5000, -86400, -3601, -3599, 0, 1, 86400, 30 * 86400}[r.IntN(13)])
		if r.IntN(6) == 0 {
			h.PaidUntil = 0
		}
		h.GuildHouse, h.NoAuction = r.IntN(4) == 0, r.IntN(5) == 0
		addr := w.houseAddr(i)
		put := func(o int, b []byte) {
			if err := w.emu.Write(addr+uint32(o), b); err != nil {
				w.t.Fatal(err)
			}
		}
		put(houseOffRent, le32(int32(h.Rent)))
		put(houseOffPaidUntil, le32(h.PaidUntil))
		put(houseOffGuild, []byte{byte(map[bool]int{true: 1}[h.GuildHouse])})
		put(houseOffNoAuction, []byte{byte(map[bool]int{true: 1}[h.NoAuction])})
	}
	w.reg.PaymentExtension = int32(ownersNow + []int{0, -86400, 86400, 3 * 86400}[r.IntN(4)])
	if r.IntN(3) == 0 {
		w.reg.PaymentExtension = 0
	}
	if err := w.emu.WriteGlobalU32("PaymentExtension", uint32(w.reg.PaymentExtension)); err != nil {
		w.t.Fatal(err)
	}
}

// giveMoney põe moedas no depot nr do personagem id (nos dois lados), pelo
// pool: um baú com as moedas é gravado com SaveDepot.
func (w *rentWorld) giveMoney(r *rand.Rand, id uint32, nr int32) {
	t := w.t
	where := fmt.Sprintf("dinheiro de %d", id)
	d := w.pool.Assign(id, false)
	o := call(t, w.emu, "_Z20AssignPlayerPoolSlotmb", int(id), 0)
	w.sameAll(where+" Assign", nil, o)
	pa := int(o.EAX)
	box := w.place(32000+int32(r.IntN(64)), 32000+int32(r.IntN(32)), 7, 100)
	for n := 1 + r.IntN(4); n > 0; n-- {
		tp := []int32{143, 143, 144, 144, 145, 145, 105}[r.IntN(7)]
		obj := w.appendTo(box, tp)
		if tp != 105 {
			w.setAttr(obj, item.InstanceAmount, uint32(1+r.IntN(100)))
		}
		if r.IntN(4) == 0 { // moedas dentro de uma sacola
			bag := w.appendTo(box, 100)
			c := w.appendTo(bag, []int32{143, 144}[r.IntN(2)])
			w.setAttr(c, item.InstanceAmount, uint32(1+r.IntN(100)))
		}
	}
	w.funds[[2]int64{int64(id), int64(nr)}] = w.money.Info.Money(w.st.FirstInContainer(box))
	err := w.cl.Depots.Save(d, nr, box)
	w.sameAll(where+" SaveDepot", err, call(t, w.emu, "_Z9SaveDepotP11TPlayerDatai6Object", pa, int(nr), w.objArg(box)))
	w.st.Delete(box)
	w.same(where+" DeleteObject", call(t, w.emu, "_Z12DeleteObject6Object", w.objArg(box)))
	w.pool.Release(d)
	w.sameAll(where+" Release", nil, call(t, w.emu, "_Z21ReleasePlayerPoolSlotP11TPlayerData", pa))
}

// setQM sorteia o que o QueryManager responde, nos dois lados.
func (w *rentWorld) setQM(r *rand.Rand) {
	f := w.qma
	f.data, f.results = map[string][]any{}, map[string]int{}
	ids := func() uint16 {
		if r.IntN(10) == 0 {
			return 999
		}
		return w.reg.Houses[r.IntN(len(w.reg.Houses))].ID
	}
	names := []string{"Bubble", "Cip", "Eternal Oblivion", "Mrs O'Hara"}
	emuData := map[string]any{}
	add4 := func(method string, n int, price func() int32) {
		var rows []any
		var raw []any
		for ; n > 0; n-- {
			x := [4]any{ids(), uint32(r.IntN(9)), names[r.IntN(len(names))], price()}
			if method == "finishAuctions" && x[1].(uint32) == 0 {
				x[1] = uint32(1)
			}
			rows = append(rows, x)
			raw = append(raw, []any{x[0], x[1], x[2], x[3]})
		}
		f.data[method], emuData[method] = rows, raw
	}
	add4("finishAuctions", r.IntN(4), func() int32 { return int32([]int{0, 100, 5000, 20000}[r.IntN(4)]) })
	var trRows, trRaw []any
	for n := r.IntN(4); n > 0; n-- {
		h := w.reg.Houses[r.IntN(len(w.reg.Houses))]
		buyer := uint32(r.IntN(9))
		var rich []uint32 // quem tem dinheiro no depot da cidade da casa
		for id := uint32(1); id <= 8; id++ {
			if w.funds[[2]int64{int64(id), int64(h.DepotNr)}] > 0 {
				rich = append(rich, id)
			}
		}
		if len(rich) > 0 && r.IntN(3) != 0 {
			buyer = rich[r.IntN(len(rich))]
		}
		price := int32([]int{0, -5, 1, 99, 101, 999, 12345, 1500001}[r.IntN(8)])
		if f := w.funds[[2]int64{int64(buyer), int64(h.DepotNr)}]; f > 0 && r.IntN(2) == 0 {
			price = f + int32(r.IntN(2)) // o dinheiro exato do comprador, ou um a mais
		}
		id := h.ID
		if r.IntN(10) == 0 {
			id = 999
		}
		x := [4]any{id, buyer, names[r.IntN(len(names))], price}
		trRows, trRaw = append(trRows, x), append(trRaw, []any{x[0], x[1], x[2], x[3]})
	}
	f.data["transferHouses"], emuData["transferHouses"] = trRows, trRaw
	var free, rawFree []any
	for n := r.IntN(3); n > 0; n-- {
		id := ids()
		owner := uint32(r.IntN(7))
		if h := w.reg.House(id); h != nil && r.IntN(2) == 0 {
			owner = h.OwnerID
		}
		free, rawFree = append(free, [2]any{id, owner}), append(rawFree, []any{id, owner})
	}
	w.log.errors = nil // GetHouse de uma casa inexistente acima registra; não conta
	f.data["evictFreeAccounts"], emuData["evictFreeAccounts"] = free, rawFree
	for _, m := range []string{"evictDeletedCharacters", "getAuctions", "evictExGuildleaders"} {
		var rows []any
		for n := r.IntN(3); n > 0; n-- {
			rows = append(rows, ids())
		}
		if m == "evictExGuildleaders" { // de preferência as casas de guilda
			for _, h := range w.reg.Houses {
				if h.GuildHouse && r.IntN(2) == 0 {
					rows = append(rows, h.ID)
				}
			}
		}
		f.data[m], emuData[m] = rows, rows
	}
	var owners []any
	w.qm.owners = nil
	for _, h := range w.reg.Houses {
		if r.IntN(2) == 0 {
			continue
		}
		o := port.HouseOwner{HouseID: h.ID, OwnerID: h.OwnerID, OwnerName: h.OwnerName, PaidUntil: h.PaidUntil}
		if r.IntN(3) == 0 {
			o.OwnerID = uint32(r.IntN(7))
		}
		if r.IntN(3) == 0 {
			o.PaidUntil += 86400
		}
		w.qm.owners = append(w.qm.owners, o)
		owners = append(owners, []any{o.HouseID, o.OwnerID, o.OwnerName, o.PaidUntil})
	}
	if r.IntN(4) == 0 { // uma casa que não existe
		o := port.HouseOwner{HouseID: 999, OwnerID: 3, OwnerName: "Cip", PaidUntil: ownersNow}
		w.qm.owners = append(w.qm.owners, o)
		owners = append(owners, []any{o.HouseID, o.OwnerID, o.OwnerName, o.PaidUntil})
	}
	emuData["getHouseOwners"] = owners
	for _, m := range []string{"finishAuctions", "transferHouses", "evictFreeAccounts", "evictDeletedCharacters",
		"evictExGuildleaders", "getAuctions", "getHouseOwners", "excludeFromAuctions", "startAuction",
		"insertHouseOwner", "updateHouseOwner", "deleteHouseOwner", "cancelHouseTransfer"} {
		if r.IntN(12) == 0 {
			f.results[m] = 1
		}
	}
	w.qm.failOwners = false
	if err := w.emu.QMData(emuData); err != nil {
		w.t.Fatal(err)
	}
	res := map[string]int{}
	for k, v := range f.results {
		res[k] = v
	}
	if err := w.emu.QMSet(res); err != nil {
		w.t.Fatal(err)
	}
}

// sameRents compara tudo o que sameAll compara e mais as chamadas ao
// QueryManager, o Help das casas e os textos.
func (w *rentWorld) sameRents(where string, err error, o emuclient.Result) {
	t := w.t
	t.Helper()
	var got []string
	for _, x := range o.Output {
		if x[0] == "qm" && !strings.Contains(x[1], `"connect"`) && !strings.Contains(x[1], `"insertHouses"`) { // insertHouses: fatia 1
			got = append(got, x[1])
		}
	}
	if strings.Join(got, "\n") != strings.Join(w.qma.got, "\n") {
		t.Fatalf("%s: QueryManager\nGo       %q\noriginal %q", where, w.qma.got, got)
	}
	w.qma.got = nil
	w.slotsDue = true
	w.sameAll(where, err, o)
	w.slotsDue = false
	for i := range w.reg.Houses {
		if got := int32(binary.LittleEndian.Uint32(w.read(w.houseAddr(i)+houseOffHelp, 4))); got != w.reg.Houses[i].Help {
			t.Fatalf("%s: casa %d Help Go %d, original %d", where, w.reg.Houses[i].ID, w.reg.Houses[i].Help, got)
		}
	}
	w.compareStrings(where)
	w.unlockAll(where)
}

func TestHouseRentsAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds := max(cases(t)/100, 8)
	inShards(t, 2, worlds, 161, 162, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newRentWorld(t, emu, r)
			for i := range w.reg.Houses {
				w.setLists(r, i)
			}
			w.setDepotNr(r)
			w.reg.MaxHouseX, w.reg.MaxHouseY = int32(3+r.IntN(4)), int32(3+r.IntN(4))
			if err := emu.WriteGlobalU32("MaxHouseX", uint32(w.reg.MaxHouseX)); err != nil {
				t.Fatal(err)
			}
			if err := emu.WriteGlobalU32("MaxHouseY", uint32(w.reg.MaxHouseY)); err != nil {
				t.Fatal(err)
			}
			w.centerHouses(r)
			w.furnishHouses(r)
			for id := uint32(1); id <= 8; id++ {
				if r.IntN(3) != 0 {
					w.giveMoney(r, id, int32(r.IntN(3)))
				}
			}
			w.setRents(r)
			w.setQM(r)
			where := fmt.Sprintf("mundo %d", k)
			switch k % 4 {
			case 0:
				err := w.rents.FinishAuctions()
				w.sameRents(where+" FinishAuctions", err, call(t, emu, "_Z14FinishAuctionsv"))
			case 1:
				err := w.rents.CollectRents()
				w.sameRents(where+" CollectRents", err, call(t, emu, "_Z12CollectRentsv"))
			case 2:
				w.rents.StartAuctions()
				w.sameRents(where+" StartAuctions", nil, call(t, emu, "_Z13StartAuctionsv"))
			default: // tudo, como no início do jogo (as casas são carregadas de novo)
				w.quietQM()
				err := housefile.InitHouses(w.fs, "/d", w.reg, w.st, ownersDirectory{w.qm, w.qma}, w.calls, w.rents)
				o := call(t, emu, "_Z10InitHousesv")
				w.qm.got = nil
				w.sameRents(where+" InitHouses", err, o)
			}
			// as moedas: DeleteMoney direto num baú
			box := w.place(32010, 32040, 7, 100)
			for n := r.IntN(5); n > 0; n-- {
				c := w.appendTo(box, []int32{143, 144, 145, 100}[r.IntN(4)])
				if w.st.Type(c).HasFlag(item.FlagCumulative) {
					w.setAttr(c, item.InstanceAmount, uint32(1+r.IntN(100)))
				} else { // moedas dentro da sacola
					for j := r.IntN(3); j > 0; j-- {
						in := w.appendTo(c, []int32{143, 144, 145}[r.IntN(3)])
						w.setAttr(in, item.InstanceAmount, uint32(1+r.IntN(100)))
					}
				}
			}
			amount := int32(r.IntN(30000))
			w.money.DeleteMoney(box, amount)
			w.sameRents(fmt.Sprintf("%s DeleteMoney(%d)", where, amount), nil, call(t, emu, "_Z11DeleteMoney6Objecti", w.objArg(box), int(amount)))
			tp := []int32{143, 144, 145}[r.IntN(3)]
			n := int32(r.IntN(150))
			got := w.money.DeleteCoins(box, w.cat.Type(tp), n)
			o := call(t, emu, "_Z11DeleteCoins6Object10ObjectTypei", w.objArg(box), emuclient.Bytes(le32(tp)), int(n))
			if int32(o.EAX) != got {
				t.Fatalf("%s DeleteCoins(%d, %d): Go %d, original %d", where, tp, n, got, int32(o.EAX))
			}
			w.sameRents(where+" DeleteCoins", nil, o)
			_ = world.None
		}
	})
	t.Logf("%d mundos", worlds)
}

// quietQM tira do que o QueryManager responde os despejos e as
// transferências: o InitHouses recarrega as casas com a
// distância máxima de houses.dat, e um CleanHouse varreria demais para o
// emulador (os despejos são testados nos mundos de CollectRents).
func (w *rentWorld) quietQM() {
	f := w.qma
	for _, m := range []string{"evictFreeAccounts", "evictDeletedCharacters", "evictExGuildleaders"} {
		f.data[m] = nil
	}
	// sem transferências: a casa transferida fica com o PaidUntil 0 da
	// recarga e seria despejada logo em seguida
	f.data["transferHouses"] = nil
	emuData := map[string]any{"transferHouses": []any{}, "evictFreeAccounts": []any{}, "evictDeletedCharacters": []any{},
		"evictExGuildleaders": []any{}, "getAuctions": f.data["getAuctions"]}
	var fa, owners []any
	for _, x := range f.data["finishAuctions"] {
		row := x.([4]any)
		fa = append(fa, []any{row[0], row[1], row[2], row[3]})
	}
	for _, o := range w.qm.owners {
		owners = append(owners, []any{o.HouseID, o.OwnerID, o.OwnerName, o.PaidUntil})
	}
	emuData["finishAuctions"], emuData["getHouseOwners"] = fa, owners
	if err := w.emu.QMData(emuData); err != nil {
		w.t.Fatal(err)
	}
}
