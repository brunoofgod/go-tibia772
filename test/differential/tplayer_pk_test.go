package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

const (
	tpIP      = 0x37d // TPlayer.IPAddress[16]
	pdBuddyN  = 0xfc4 // TPlayerData.Buddies
	pdBuddyID = 0xfc8
	pdBuddyNm = 0x1158
)

type tpPKWorld struct {
	*tpWorld
	hasNull bool
	offline []player.IndexEntry // personagens do índice que não estão no jogo
}

func newTPPKWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tpPKWorld {
	t.Helper()
	w := &tpPKWorld{tpWorld: newTPWorld(t, emu, r)}
	w.setup(r, true)
	return w
}

// setup põe a lista de jogadores (com NULL só se allowNull), o índice, o
// que cada cliente conhece e as listas VIP.
func (w *tpPKWorld) setup(r *rand.Rand, allowNull bool) {
	t, emu := w.t, w.emu
	w.known = map[string]int32{}
	for _, fn := range []string{"_ZN11TConnection13KnownCreatureEmb", "_Z17SendCreatureSkullP11TConnectionm",
		"_Z15PunishmentOrderP9TCreaturePcS1_iiS1_iP6vectorI18TReportedStatementEmb", "_Z13AddBuddyOrderP9TCreaturem",
		"_Z16RemoveBuddyOrderP9TCreaturem", "_Z10SendResultP11TConnection6RESULT", "_Z18SendCloseContainerP11TConnectioni",
		"_Z13SendBuddyDataP11TConnectionmPcb", "_Z11SendMessageP11TConnectioniPcz", "_Z23AnnounceChangedCreaturemi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	call(t, emu, "_GLOBAL__I_PlayerList") // PlayerList e as stores do índice
	// a lista de jogadores (às vezes com NULL)
	w.hasNull = r.IntN(6) == 0 && allowNull
	for _, p := range w.players {
		if w.hasNull && r.IntN(3) == 0 {
			w.list = append(w.list, nil)
		}
		w.list = append(w.list, p)
		a := w.addr[p]
		if r.IntN(6) != 0 {
			p.Connected = true
			w.conn[p] = 0x7000 + uint32(len(w.conn)+1)*16
			w.write(a+tpConn, le32(int32(w.conn[p])))
		}
		p.IPAddress = fmt.Sprintf("host-%d", r.IntN(100))
		w.write(a+tpIP, append([]byte(p.IPAddress), 0))
	}
	for i, p := range w.list {
		v := uint32(0)
		if p != nil {
			v = w.addr[p]
		}
		w.write(call(t, emu, plVectorElem, uint32(playerList), int32(i)).EAX, le32(int32(v)))
	}
	w.write(firstFree, le32(int32(len(w.list))))
	// o índice: quem está no jogo e alguns de fora
	var rows []player.IndexEntry
	for _, p := range w.players {
		rows = append(rows, player.IndexEntry{Name: p.Name, CharacterID: p.ID})
	}
	for k := 2 + r.IntN(4); k > 0; k-- {
		e := player.IndexEntry{Name: []string{"Offline Olga", "Zed", "Hagbard Celine", "Quentin", "Abe", "Nobody Home"}[r.IntN(6)],
			CharacterID: 0x40000400 + r.Uint32N(50)}
		rows = append(rows, e)
		w.offline = append(w.offline, e)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CharacterID < rows[j].CharacterID })
	w.idx = &player.Index{Log: w.plog}
	w.idx.Reset() // a raiz interna, como InitIndex
	var qmRows []any
	for _, e := range rows {
		w.idx.Insert(e.Name, e.CharacterID)
		qmRows = append(qmRows, []any{e.CharacterID, fromLatin1(e.Name)}) // o JSON leva Unicode
	}
	for _, p := range w.players { // o cliente de cada um já conhece alguns
		for _, q := range w.players {
			if r.IntN(2) == 0 {
				w.known[fmt.Sprintf("%d:%d", w.conn[p], q.ID)] = []int32{1, 1, 2}[r.IntN(3)]
			}
		}
	}
	w.pushQM(qmRows)
	if o := call(t, emu, "_Z15InitPlayerIndexv"); len(o.Errors()) != 0 { // preparação: o print não conta
		t.Fatalf("InitPlayerIndex: %q", o.Errors())
	}
	w.pushQM(nil)
	// listas VIP
	for _, p := range w.players {
		n := []int{0, 1, 3, 19, 20, 99, 100}[r.IntN(7)]
		if r.IntN(2) == 0 {
			n = r.IntN(6)
		}
		for i := 0; i < n; i++ {
			id := 0x40000000 + r.Uint32N(30)
			if r.IntN(3) == 0 && len(w.offline) > 0 {
				id = w.offline[r.IntN(len(w.offline))].CharacterID
			}
			if r.IntN(8) == 0 { // um monstro com o ID (GetPlayer dá o erro)
				for mid := range w.monsters {
					id = mid
				}
			}
			p.Data.Buddies = append(p.Data.Buddies, player.Buddy{ID: id, Name: plNames[r.IntN(len(plNames))]})
		}
		w.writeBuddies(p)
	}
}

// pushQM manda os dados dos stubs (com as linhas do banco para o índice).
func (w *tpPKWorld) pushQM(rows []any) {
	var rights, invited []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	for k := range w.invited {
		invited = append(invited, k)
	}
	known := map[string]any{}
	for k, v := range w.known {
		known[k] = v
	}
	d := map[string]any{"CheckRight": rights, "GetCreatureID": w.creatures, "Invited": invited, "Known": known}
	if rows != nil {
		d["loadPlayers"] = rows
	}
	if err := w.emu.QMData(d); err != nil {
		w.t.Fatal(err)
	}
}

func (w *tpPKWorld) writeBuddies(p *player.Player) {
	d := w.u32(w.addr[p] + tpData)
	b := make([]byte, 4+4*player.MaxBuddies)
	binary.LittleEndian.PutUint32(b, uint32(len(p.Data.Buddies)))
	names := make([]byte, 30*player.MaxBuddies)
	for i, x := range p.Data.Buddies {
		binary.LittleEndian.PutUint32(b[4+4*i:], x.ID)
		copy(names[30*i:30*i+29], x.Name)
	}
	w.write(d+pdBuddyN, b)
	w.write(d+pdBuddyNm, names)
}

// vec lê os n primeiros elementos do vector<unsigned long> em addr.
func (w *tpPKWorld) vec(addr uint32, n int) []uint32 {
	var out []uint32
	for i := 0; i < n; i++ {
		out = append(out, w.u32(call(w.t, w.emu, "_ZN6vectorImEclEi", addr, int32(i)).EAX))
	}
	return out
}

// compareAll confere os ataques, as marcas e a lista VIP de todos.
func (w *tpPKWorld) compareAll(where string) {
	t := w.t
	t.Helper()
	for _, p := range w.players {
		a := w.addr[p]
		d := w.u32(a + tpData)
		n, fn := int(int32(w.u32(a+tpNAttacked))), int(int32(w.u32(a+tpNFormer)))
		b, err := w.emu.Read(a, tpSize)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(w.vec(a+tpAttacked, n), b[tpAggressor] != 0, w.vec(a+tpFormer, fn), b[tpFormerAggr] != 0,
			binary.LittleEndian.Uint32(b[tpFormerOut:]))
		want := fmt.Sprint(p.AttackedPlayers, p.Aggressor, p.FormerAttackedPlayers, p.FormerAggressor, p.FormerLogoutRound)
		if fmt.Sprint(got) != want {
			t.Fatalf("%s: ataques de %d Go %s, original %s (atacados agressor antes agressor-antes logout)", where, p.ID, want, got)
		}
		pd, err := w.emu.Read(d, pdSize)
		if err != nil {
			t.Fatal(err)
		}
		var murders [player.NumMurders]int32
		for i := range murders {
			murders[i] = int32(binary.LittleEndian.Uint32(pd[pdMurders+4*i:]))
		}
		if pk := int32(binary.LittleEndian.Uint32(pd[pdPKEnd:])); pk != p.Data.PlayerkillerEnd || murders != p.Data.MurderTimestamps {
			t.Fatalf("%s: mortes de %d Go %d %v, original %d %v", where, p.ID, p.Data.PlayerkillerEnd, p.Data.MurderTimestamps, pk, murders)
		}
		nb := int(int32(binary.LittleEndian.Uint32(pd[pdBuddyN:])))
		var buddies []player.Buddy
		for i := 0; i < nb && i < player.MaxBuddies; i++ {
			buddies = append(buddies, player.Buddy{ID: binary.LittleEndian.Uint32(pd[pdBuddyID+4*i:]),
				Name: cstr(pd[pdBuddyNm+30*i : pdBuddyNm+30*i+30])})
		}
		if fmt.Sprint(buddies) != fmt.Sprint(p.Data.Buddies) {
			t.Fatalf("%s: VIPs de %d Go %v, original %v", where, p.ID, p.Data.Buddies, buddies)
		}
	}
}

func (w *tpPKWorld) victim(r *rand.Rand, p *player.Player) uint32 {
	if l := append(append([]uint32{}, p.AttackedPlayers...), p.FormerAttackedPlayers...); len(l) > 0 && r.IntN(3) == 0 {
		return l[r.IntN(len(l))]
	}
	return w.someID(r)
}

func (w *tpPKWorld) op(r *rand.Rand, where string) {
	t := w.t
	p := w.players[r.IntN(len(w.players))]
	a := w.addr[p]
	m := func(name string) string { return "_ZN7TPlayer" + name }
	if op := r.IntN(30); op < 3 { // sem PlayerData: as operações da lista VIP dão o erro
		da, d := w.u32(a+tpData), p.Data
		w.write(a+tpData, le32(0))
		p.Data = nil
		var o emuclient.Result
		switch op {
		case 0:
			o = call(t, w.emu, m("8AddBuddyEPc"), a, emuclient.Str("Zed"))
			p.AddBuddy("Zed", false)
		case 1:
			o = call(t, w.emu, m("11RemoveBuddyEm"), a, p.ID)
			p.RemoveBuddy(p.ID)
		default:
			o = call(t, w.emu, m("11SendBuddiesEv"), a)
			p.SendBuddies()
		}
		w.sameAll(where+" sem PlayerData", p, o)
		w.write(a+tpData, le32(int32(da)))
		p.Data = d
		return
	}
	switch r.IntN(11) {
	case 0, 1:
		if w.hasNull {
			return // IdentifyPlayer passaria pelas entradas NULL
		}
		names := []string{"Nobody Home", "Unknown Guy", "x"}
		for _, q := range w.players {
			names = append(names, q.Name)
		}
		for _, e := range w.offline {
			names = append(names, e.Name)
		}
		name := names[r.IntN(len(names))]
		switch r.IntN(4) { // outras maiúsculas: o nome guardado é o do índice
		case 0:
			name = strings.ToUpper(name)
		case 1:
			name = strings.ToLower(name)
		}
		null := r.IntN(25) == 0
		arg := any(emuclient.Str(name))
		if null {
			arg = uint32(0)
		}
		o := call(t, w.emu, m("8AddBuddyEPc"), a, arg)
		p.AddBuddy(name, null)
		w.sameAll(fmt.Sprintf("%s AddBuddy(%q)", where, name), p, o)
	case 2:
		id := w.someID(r)
		if len(p.Data.Buddies) > 0 && r.IntN(2) == 0 {
			id = p.Data.Buddies[r.IntN(len(p.Data.Buddies))].ID
		}
		o := call(t, w.emu, m("11RemoveBuddyEm"), a, id)
		p.RemoveBuddy(id)
		w.sameAll(fmt.Sprintf("%s RemoveBuddy(%d)", where, id), p, o)
	case 3:
		o := call(t, w.emu, m("11SendBuddiesEv"), a)
		p.SendBuddies()
		w.sameAll(where+" SendBuddies", p, o)
	case 4, 5:
		v := w.victim(r, p)
		if q := w.byID[v]; q != nil && q != p && p.PartyLeader != 0 && r.IntN(2) == 0 { // a mesma party
			q.PartyLeader, q.PartyLeavingRound = p.PartyLeader, 0
			w.write(w.addr[q]+tpLeader, le32(int32(q.PartyLeader)))
			w.write(w.addr[q]+tpLeaving, le32(0))
			if p.PartyLeavingRound != 0 { // o atacante saiu há pouco: o limite das 5 rodadas
				w.setRound(p.PartyLeavingRound + 4 + r.Uint32N(3))
			}
		}
		o := call(t, w.emu, m("12RecordAttackEm"), a, v)
		p.RecordAttack(v)
		w.sameAll(fmt.Sprintf("%s RecordAttack(%d)", where, v), p, o)
	case 6:
		v := w.victim(r, p)
		o := call(t, w.emu, m("12RecordMurderEm"), a, v)
		p.RecordMurder(v)
		w.sameAll(fmt.Sprintf("%s RecordMurder(%d)", where, v), p, o)
	case 7:
		v := w.victim(r, p)
		o := call(t, w.emu, m("13ClearAttackerEm"), a, v)
		p.ClearAttacker(v)
		w.sameAll(fmt.Sprintf("%s ClearAttacker(%d)", where, v), p, o)
	case 8:
		o := call(t, w.emu, m("23ClearPlayerkillingMarksEv"), a)
		p.ClearPlayerkillingMarks()
		w.sameAll(where+" ClearPlayerkillingMarks", p, o)
	case 9:
		o := call(t, w.emu, m("18CloseAllContainersEv"), a)
		p.CloseAllContainers()
		w.sameAll(where+" CloseAllContainers", p, o)
	default: // o tempo, o tipo de mundo, a vocação premium
		w.setRound(w.round + r.Uint32N(8))
		if r.IntN(5) == 0 {
			w.setWorldType([]int32{0, 0, 0, 1, 2}[r.IntN(5)])
		}
		if r.IntN(3) == 0 {
			k := fmt.Sprintf("%d:%d", p.ID, []player.Right{0, 14, 81}[r.IntN(3)])
			w.rights[k] = !w.rights[k]
			w.pushQM(nil)
		}
	}
	w.compareAll(where)
}

func TestTPlayerPKAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 3, worlds, 231, 232, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTPPKWorld(t, emu, r)
			w.compareAll(fmt.Sprintf("mundo %d início", k))
			for n := 0; n < 200; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
