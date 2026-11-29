package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/party"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As parties de operate.c, com o GetPlayer e os métodos de party do
// TPlayer reais, contra o original.

const (
	ptParties   = 0x08127bc4 // Parties
	ptParty     = 0x081c36a0 // vector<TParty> Party
	ptSize      = 76         // sizeof(TParty)
	ptVecStart  = 8          // vector: start
	ptVecEntry  = 28         // vector<unsigned long>: entry
	ptPartyVecE = 100        // vector<TParty>: entry
	ptLogout    = 0x29c      // EarliestLogoutRound
	ptRoundNr   = 0x08126908
)

type ptLog struct{ w *ptWorld }

func (l ptLog) Error(s string)                 { l.w.errs = append(l.w.errs, s) }
func (l ptLog) Print(level int32, text string) { l.w.t.Fatalf("Print inesperado: %s", text) }
func (l ptLog) Log(file, text string)          { l.w.t.Fatalf("Log inesperado: %s", text) }

// ptEnv é o Env dos jogadores: só a rodada.
type ptEnv struct {
	player.Env
	w *ptWorld
}

func (e ptEnv) Round() uint32 { return e.w.round }

type ptWorld struct {
	*crWorld
	pl    map[*creature.Creature]*player.Player
	byID  map[uint32]*player.Player
	conn  map[*player.Player]uint32
	ids   []uint32 // os jogadores, os monstros e um ID que não existe
	m     *party.Manager
	gone  map[*creature.Creature]bool // saíram do jogo
	round uint32
}

func (w *ptWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

// Sender.
func (w *ptWorld) SendMessage(conn any, mode int32, text string) {
	w.rec(map[string]any{"fn": "SendMessage", "conn": connU32(conn), "mode": mode, "text": fromLatin1(text)})
}
func (w *ptWorld) SendCreatureParty(conn any, id uint32) {
	w.rec(map[string]any{"fn": "SendCreatureParty", "conn": connU32(conn), "id": id})
}
func (w *ptWorld) SendCreatureSkull(conn any, id uint32) {
	w.rec(map[string]any{"fn": "SendCreatureSkull", "conn": connU32(conn), "id": id})
}
func (w *ptWorld) SendResult(conn any, res result.Result) {
	w.rec(map[string]any{"fn": "SendResult", "conn": connU32(conn), "result": int32(res)})
}

func (w *ptWorld) setRound(v uint32) {
	w.round = v
	w.write(ptRoundNr, le32(int32(v)))
}

func newPtWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ptWorld {
	t.Helper()
	w := &ptWorld{crWorld: newCrWorld(t, emu, r), pl: map[*creature.Creature]*player.Player{},
		byID: map[uint32]*player.Player{}, conn: map[*player.Player]uint32{},
		gone: map[*creature.Creature]bool{}}
	call(t, emu, "_GLOBAL__I_Channel")
	for _, fn := range []string{"_Z11SendMessageP11TConnectioniPcz", "_Z17SendCreaturePartyP11TConnectionm",
		"_Z17SendCreatureSkullP11TConnectionm", "_Z10SendResultP11TConnection6RESULT"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if n := w.u32(ptParties); n != 0 {
		t.Fatalf("Parties no começo: %d", n)
	}
	w.setRound(1000 + r.Uint32N(1000))
	names := []string{"Ana", "Bob", "Caio", "Dora", "Eli", "Fl\xe1vio", "Gil", "Hana"}
	n := 4 + r.IntN(5)
	for k := 0; k < n; k++ {
		p := &player.Player{Env: ptEnv{w: w}, Log: ptLog{w}, Data: &player.Data{}}
		c := &p.Creature
		c.Type, c.Name, c.Sex = creature.TypePlayer, names[k], r.Int32N(2)
		mem := make([]byte, tpSize)
		binary.LittleEndian.PutUint32(mem[rgType:], uint32(c.Type))
		copy(mem[tpName:tpName+29], c.Name)
		binary.LittleEndian.PutUint32(mem[tpSex:], uint32(c.Sex))
		conn := 0x9000 + uint32(k)*16
		binary.LittleEndian.PutUint32(mem[tcConn:], conn)
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.addr[c], w.byAddr[a] = a, c
		w.cr = append(w.cr, c)
		id := uint32(100 + k)
		w.same("SetID", call(t, emu, "_ZN9TCreature5SetIDEm", a, id))
		w.reg.SetID(c, id)
		w.pl[c], w.byID[id], w.conn[p] = p, p, conn
		w.ids = append(w.ids, id)
	}
	for k := 0; k < 2; k++ { // monstros (GetPlayer registra o erro)
		c := &creature.Creature{Type: creature.TypeMonster}
		mem := make([]byte, tpSize)
		binary.LittleEndian.PutUint32(mem[rgType:], uint32(c.Type))
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.addr[c], w.byAddr[a] = a, c
		w.cr = append(w.cr, c)
		id := creature.FirstNonplayerID + uint32(k)
		w.same("SetID", call(t, emu, "_ZN9TCreature5SetIDEm", a, id))
		w.reg.SetID(c, id)
		w.ids = append(w.ids, id)
	}
	w.ids = append(w.ids, 999) // não existe
	w.m = &party.Manager{
		Player: func(id uint32) *player.Player {
			c := w.reg.Get(id)
			if c == nil {
				return nil
			}
			if c.Type != creature.TypePlayer {
				w.errs = append(w.errs, "GetPlayer: Kreatur ist kein Spieler.\n")
				return nil
			}
			return w.pl[c]
		},
		Conn: func(p *player.Player) any {
			if a := w.conn[p]; a != 0 {
				return a
			}
			return nil
		},
		Round: func() uint32 { return w.round }, Send: w, Log: ptLog{w},
	}
	return w
}

// ptVector lê os n primeiros de um vector<unsigned long> em a.
func (w *ptWorld) ptVector(a uint32, n int) []uint32 {
	start := int32(w.u32(a + ptVecStart))
	entry := w.u32(a + ptVecEntry)
	raw, err := w.emu.Read(entry+uint32(-start)*4, 4*n)
	if err != nil {
		w.t.Fatal(err)
	}
	out := make([]uint32, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	return out
}

// comparePt confere as parties e os campos de party dos jogadores.
func (w *ptWorld) comparePt(where string) {
	t := w.t
	t.Helper()
	n := int(int32(w.u32(ptParties)))
	if n != len(w.m.Parties) {
		t.Fatalf("%s: Parties Go %d, original %d", where, len(w.m.Parties), n)
	}
	start := int32(w.u32(ptParty + ptVecStart))
	entry := w.u32(ptParty + ptPartyVecE)
	for i, p := range w.m.Parties {
		a := entry + uint32(int32(i)-start)*ptSize
		raw, err := w.emu.Read(a, ptSize)
		if err != nil {
			t.Fatal(err)
		}
		leader := binary.LittleEndian.Uint32(raw)
		members := int(int32(binary.LittleEndian.Uint32(raw[36:])))
		invited := int(int32(binary.LittleEndian.Uint32(raw[72:])))
		if leader != p.Leader || members != len(p.Members) || invited != len(p.Invited) {
			t.Fatalf("%s: party %d Go {%d %d %d}, original {%d %d %d}", where, i, p.Leader, len(p.Members), len(p.Invited),
				leader, members, invited)
		}
		if g := w.ptVector(a+4, members); fmt.Sprint(g) != fmt.Sprint(p.Members) {
			t.Fatalf("%s: membros da party %d Go %v, original %v", where, i, p.Members, g)
		}
		if g := w.ptVector(a+40, invited); fmt.Sprint(g) != fmt.Sprint(p.Invited) {
			t.Fatalf("%s: convidados da party %d Go %v, original %v", where, i, p.Invited, g)
		}
	}
	for c, p := range w.pl {
		a := w.addr[c]
		if g := [2]uint32{w.u32(a + tpLeader), w.u32(a + tpLeaving)}; g != [2]uint32{p.PartyLeader, p.PartyLeavingRound} {
			t.Fatalf("%s: party de %s Go %d/%d, original %v", where, c.Name, p.PartyLeader, p.PartyLeavingRound, g)
		}
	}
}

// someID é um jogador quase sempre (às vezes um monstro ou ninguém).
func (w *ptWorld) someID(r *rand.Rand) uint32 {
	if r.IntN(10) == 0 {
		return w.ids[len(w.ids)-1-r.IntN(3)]
	}
	return w.ids[r.IntN(len(w.ids)-3)]
}

// leader é o líder de uma party ativa (ou alguém).
func (w *ptWorld) leader(r *rand.Rand) uint32 {
	var ls []uint32
	for _, p := range w.m.Parties {
		if p.Leader != 0 {
			ls = append(ls, p.Leader)
		}
	}
	if len(ls) == 0 || r.IntN(5) == 0 {
		return w.someID(r)
	}
	return ls[r.IntN(len(ls))]
}

// of é um membro ou convidado da party de leader (ou alguém).
func (w *ptWorld) of(r *rand.Rand, leader uint32, invited bool) uint32 {
	if p := w.m.Get(leader); p != nil && r.IntN(5) != 0 {
		ids := p.Members
		if invited {
			ids = p.Invited
		}
		if len(ids) > 0 {
			return ids[r.IntN(len(ids))]
		}
	}
	return w.someID(r)
}

// do roda uma operação nos dois lados e compara.
func (w *ptWorld) do(where, fn string, goFn func(), args ...any) {
	o := call(w.t, w.emu, fn, args...)
	goFn()
	w.same(where, o)
	w.comparePt(where)
}

// free é um jogador presente sem party.
func (w *ptWorld) free(r *rand.Rand) uint32 {
	var ids []uint32
	for c, p := range w.pl {
		if !w.gone[c] && p.PartyLeaderOf(true) == 0 {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return 0
	}
	sortU32(ids)
	return ids[r.IntN(len(ids))]
}

// build monta uma party de verdade (convites e entradas) e faz uma ação
// rara com ela: o líder sai, um membro sai do jogo e a liderança passa, ou
// alguém acha que é de uma party que não o tem.
func (w *ptWorld) build(r *rand.Rand, where string) {
	m := w.m
	l := w.free(r)
	if l == 0 {
		return
	}
	var members []uint32
	for k := 2 + r.IntN(3); k > 0; k-- {
		g := w.free(r)
		if g == 0 || g == l {
			continue
		}
		w.do(where+fmt.Sprintf(" montar: InviteToParty(%d, %d)", l, g), "_Z13InviteToPartymm", func() { m.Invite(l, g) }, l, g)
		if r.IntN(4) != 0 {
			w.do(where+fmt.Sprintf(" montar: JoinParty(%d, %d)", g, l), "_Z9JoinPartymm", func() { m.Join(g, l) }, g, l)
			members = append(members, g)
		}
	}
	if len(members) == 0 {
		return
	}
	switch r.IntN(3) {
	case 0: // o líder sai (passa a liderança antes)
		w.do(where+fmt.Sprintf(" LeaveParty(%d, true)", l), "_Z10LeavePartymb", func() { m.Leave(l, true) }, l, 1)
	case 1: // um membro sai do jogo; a liderança passa para outro
		for c := range w.pl {
			if c.ID == members[0] && !w.gone[c] {
				w.gone[c] = true
				w.same("DelID", call(w.t, w.emu, "_ZN9TCreature5DelIDEv", w.addr[c]))
				w.reg.DelID(c)
			}
		}
		nw := members[len(members)-1]
		w.do(where+fmt.Sprintf(" PassLeadership(%d, %d)", l, nw), "_Z14PassLeadershipmm", func() { m.PassLeadership(l, nw) }, l, nw)
	case 2: // alguém de fora acha que está nesta party (ou é o líder de outra que não existe)
		x := w.free(r)
		if x == 0 {
			return
		}
		for c, p := range w.pl {
			if c.ID == x {
				p.PartyLeader, p.PartyLeavingRound = []uint32{l, x}[r.IntN(2)], 0
				w.write(w.addr[c]+tpLeader, append(le32(int32(p.PartyLeader)), le32(0)...))
			}
		}
		switch r.IntN(3) {
		case 0:
			w.do(where+fmt.Sprintf(" LeaveParty(%d, true)", x), "_Z10LeavePartymb", func() { m.Leave(x, true) }, x, 1)
		case 1: // dois que se acham da party de x, que não existe
			y := w.free(r)
			if y == 0 || y == x {
				return
			}
			for c, p := range w.pl {
				if c.ID == x || c.ID == y {
					p.PartyLeader, p.PartyLeavingRound = x, 0
					w.write(w.addr[c]+tpLeader, append(le32(int32(x)), le32(0)...))
				}
			}
			w.do(where+fmt.Sprintf(" PassLeadership(%d, %d)", x, y), "_Z14PassLeadershipmm", func() { m.PassLeadership(x, y) }, x, y)
		default:
			w.do(where+fmt.Sprintf(" PassLeadership(%d, %d)", x, l), "_Z14PassLeadershipmm", func() { m.PassLeadership(x, l) }, x, l)
		}
	}
}

func sortU32(a []uint32) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func (w *ptWorld) ptStep(r *rand.Rand, where string) {
	t, m := w.t, w.m
	var o emuclient.Result
	switch r.IntN(13) {
	case 0, 1:
		host, guest := w.leader(r), w.someID(r)
		if r.IntN(3) == 0 {
			host = w.someID(r)
		}
		where += fmt.Sprintf(" InviteToParty(%d, %d)", host, guest)
		o = call(t, w.emu, "_Z13InviteToPartymm", host, guest)
		m.Invite(host, guest)
	case 2:
		host := w.leader(r)
		guest := w.of(r, host, true)
		where += fmt.Sprintf(" RevokeInvitation(%d, %d)", host, guest)
		o = call(t, w.emu, "_Z16RevokeInvitationmm", host, guest)
		m.Revoke(host, guest)
	case 3, 4:
		host := w.leader(r)
		guest := w.of(r, host, true)
		where += fmt.Sprintf(" JoinParty(%d, %d)", guest, host)
		o = call(t, w.emu, "_Z9JoinPartymm", guest, host)
		m.Join(guest, host)
	case 5:
		old := w.leader(r)
		nw := w.of(r, old, false)
		where += fmt.Sprintf(" PassLeadership(%d, %d)", old, nw)
		o = call(t, w.emu, "_Z14PassLeadershipmm", old, nw)
		m.PassLeadership(old, nw)
	case 6:
		id, forced := w.of(r, w.leader(r), false), r.IntN(3) == 0
		where += fmt.Sprintf(" LeaveParty(%d, %v)", id, forced)
		o = call(t, w.emu, "_Z10LeavePartymb", id, b01(forced))
		m.Leave(id, forced)
	case 7:
		l := w.leader(r)
		where += fmt.Sprintf(" DisbandParty(%d)", l)
		o = call(t, w.emu, "_Z12DisbandPartym", l)
		m.Disband(l)
	case 8:
		guest, host := w.someID(r), w.leader(r)
		if r.IntN(8) == 0 {
			host = 0 // uma vaga livre (com o que sobrou nela)
		}
		where += fmt.Sprintf(" IsInvitedToParty(%d, %d)", guest, host)
		o = call(t, w.emu, "_Z16IsInvitedToPartymm", guest, host)
		if g := m.IsInvited(guest, host); (o.EAX&0xff != 0) != g {
			t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
		}
	case 10: // alguém sai do jogo (sai do hash; a party fica com ele)
		if r.IntN(4) != 0 {
			return
		}
		c := w.cr[r.IntN(len(w.cr))]
		if w.pl[c] == nil || w.gone[c] {
			return
		}
		w.gone[c] = true
		w.same("DelID", call(t, w.emu, "_ZN9TCreature5DelIDEv", w.addr[c]))
		w.reg.DelID(c)
		return
	case 11: // alguém se acha líder sem party (o estado que o jogo não devia ter)
		if r.IntN(3) != 0 {
			return
		}
		c := w.cr[r.IntN(len(w.cr))]
		p := w.pl[c]
		if p == nil {
			return
		}
		p.PartyLeader, p.PartyLeavingRound = []uint32{c.ID, 4242}[r.IntN(2)], 0
		w.write(w.addr[c]+tpLeader, append(le32(int32(p.PartyLeader)), le32(0)...))
		return
	case 12:
		w.build(r, where)
		return
	case 9: // o tempo passa; alguém acabou de lutar
		w.setRound(w.round + []uint32{1, 3, 5, 6, 10}[r.IntN(5)])
		c := w.cr[r.IntN(len(w.cr))]
		if p := w.pl[c]; p != nil {
			p.EarliestLogoutRound = w.round + r.Uint32N(5) - 2
			w.write(w.addr[c]+ptLogout, le32(int32(p.EarliestLogoutRound)))
		}
		return
	}
	w.same(where, o)
	w.comparePt(where)
}

func TestPartyAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 2, worlds, 311, 312, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPtWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.ptStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
