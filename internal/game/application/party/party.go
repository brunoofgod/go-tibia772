// Package party: as parties (os grupos de caça): convidar, entrar, sair,
// passar a liderança, desfazer.
//
// Módulo game, camada application (2: use cases; importa só domain e application).
//
// Origem no binário original: operate.c (as funções de party).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package party

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
)

// Party é TParty: o líder, os membros e os convidados. Uma party
// desfeita fica com o líder 0 (a vaga volta a servir) e o resto como
// estava.
type Party struct {
	Leader  uint32
	Members []uint32
	Invited []uint32
}

// Sender são os envios ao cliente (sending.c); conn é a TConnection,
// opaca.
type Sender interface {
	SendMessage(conn any, mode int32, text string)
	SendCreatureParty(conn any, id uint32)
	SendCreatureSkull(conn any, id uint32)
	SendResult(conn any, res result.Result)
}

// Log recebe o error() do original.
type Log interface{ Error(text string) }

// Manager são as parties (Party e Parties de operate.c) e o que elas
// usam do jogo.
type Manager struct {
	Parties []*Party                       // as vagas (Parties = len)
	Player  func(id uint32) *player.Player // GetPlayer (crplayer.c, com o erro de quem não é jogador)
	Conn    func(p *player.Player) any     // TPlayer::Connection
	Round   func() uint32                  // RoundNr
	Send    Sender
	Log     Log
}

const (
	msgMode         = 0x16 // o modo das mensagens de party
	playerNotOnline = result.PlayerNotOnline
	sexMale         = 1
)

func (m *Manager) errorf(format string, args ...any) { m.Log.Error(fmt.Sprintf(format, args...)) }

func (m *Manager) msg(p *player.Player, format string, args ...any) {
	m.Send.SendMessage(m.Conn(p), msgMode, fmt.Sprintf(format, args...))
}

// possessive é "his" ou "her".
func possessive(p *player.Player) string {
	if p.Sex == sexMale {
		return "his"
	}
	return "her"
}

// Get é a party do líder (a primeira vaga com ele; com 0, uma vaga livre).
// origin: GetParty @0x0809b640 (operate.c)
func (m *Manager) Get(leader uint32) *Party {
	for _, p := range m.Parties {
		if p.Leader == leader {
			return p
		}
	}
	return nil
}

// lastIndex é o último índice de id em ids (-1 se não está).
func lastIndex(ids []uint32, id uint32) int {
	at := -1
	for i, x := range ids {
		if x == id {
			at = i
		}
	}
	return at
}

// IsInvited diz se guest foi convidado para a party de host.
// origin: IsInvitedToParty @0x0809b6a0 (operate.c)
func (m *Manager) IsInvited(guest, host uint32) bool {
	p := m.Get(host)
	if p == nil {
		return false
	}
	for _, id := range p.Invited {
		if id == guest {
			return true
		}
	}
	return false
}

// Disband desfaz a party do líder: os membros saem e são avisados, e os
// convidados deixam de ver o líder marcado.
// QUIRK: só o líder é zerado; membros e convidados ficam na vaga.
// origin: DisbandParty @0x0809b740 (operate.c)
func (m *Manager) Disband(leader uint32) {
	lp := m.Player(leader)
	party := m.Get(leader)
	if party == nil {
		m.errorf("DisbandParty: Party von Anf\xfchrer %d nicht gefunden.\n", leader)
		return
	}
	for _, id := range party.Members {
		if p := m.Player(id); p != nil {
			p.LeaveParty()
		}
	}
	party.Leader = 0
	for _, id := range party.Members {
		p := m.Player(id)
		if p == nil {
			continue
		}
		m.msg(p, "Your party has been disbanded.")
		for _, other := range party.Members {
			m.Send.SendCreatureParty(m.Conn(p), other)
			m.Send.SendCreatureSkull(m.Conn(p), other)
		}
	}
	if lp == nil {
		return
	}
	for _, id := range party.Invited {
		if q := m.Player(id); q != nil {
			m.Send.SendCreatureParty(m.Conn(q), leader)
			m.Send.SendCreatureParty(m.Conn(lp), q.ID)
		}
	}
}

// invited são as mensagens de um convite.
func (m *Manager) invited(hp, gp *player.Player) {
	m.msg(hp, "%s has been invited.", gp.Name)
	m.msg(gp, "%s invites you to %s party.", hp.Name, possessive(hp))
}

// Invite: host convida guest (e, sem party, cria a dele, numa vaga livre
// ou nova).
// origin: InviteToParty @0x0809b960 (operate.c)
func (m *Manager) Invite(host, guest uint32) {
	if host == guest {
		return
	}
	hp := m.Player(host)
	if hp == nil {
		m.errorf("InviteToParty: Einladender Spieler %d existiert nicht.\n", host)
		return
	}
	gp := m.Player(guest)
	if gp == nil {
		m.Send.SendResult(m.Conn(hp), playerNotOnline)
		return
	}
	if hp.PartyLeaderOf(true) != 0 {
		if hp.PartyLeaderOf(false) != host {
			m.msg(hp, "You may not invite players.")
			return
		}
		if gp.PartyLeaderOf(true) != 0 {
			which := "a"
			if gp.PartyLeaderOf(true) == host {
				which = "your"
			}
			m.msg(hp, "%s is already member of %s party.", gp.Name, which)
			return
		}
		party := m.Get(host)
		if party == nil {
			m.errorf("InviteToParty: Party von Anf\xfchrer %d nicht gefunden.\n", host)
			return
		}
		for _, id := range party.Invited {
			if id == guest {
				m.msg(hp, "%s has already been invited.", gp.Name)
				return
			}
		}
		party.Invited = append(party.Invited, guest)
		m.invited(hp, gp)
	} else {
		if gp.PartyLeaderOf(true) != 0 {
			m.msg(hp, "%s is already member of a party.", gp.Name)
			return
		}
		party := m.Get(0)
		if party == nil {
			party = &Party{}
			m.Parties = append(m.Parties, party)
		}
		party.Leader = host
		party.Members = []uint32{host}
		party.Invited = []uint32{guest}
		hp.JoinParty(host)
		m.invited(hp, gp)
		m.Send.SendCreatureParty(m.Conn(hp), host)
		m.Send.SendCreatureSkull(m.Conn(hp), host)
	}
	m.Send.SendCreatureParty(m.Conn(hp), guest)
	m.Send.SendCreatureParty(m.Conn(gp), host)
}

// Revoke: host retira o convite de guest (a party sem ninguém mais se
// desfaz).
// origin: RevokeInvitation @0x0809bdd0 (operate.c)
func (m *Manager) Revoke(host, guest uint32) {
	if host == guest {
		return
	}
	hp := m.Player(host)
	if hp == nil {
		m.errorf("RevokeInvitation: Einladender Spieler %d existiert nicht.\n", host)
		return
	}
	gp := m.Player(guest)
	if hp.PartyLeaderOf(false) != host {
		m.msg(hp, "You may not invite players.")
		return
	}
	party := m.Get(host)
	if party == nil {
		m.errorf("RevokeInvitation: Party von Anf\xfchrer %d nicht gefunden.\n", host)
		return
	}
	at := lastIndex(party.Invited, guest)
	if at == -1 {
		if gp != nil {
			m.msg(hp, "%s has not been invited.", gp.Name)
		} else {
			m.msg(hp, "This player has not been invited.")
		}
		return
	}
	party.Invited = append(party.Invited[:at], party.Invited[at+1:]...)
	if gp != nil {
		m.msg(hp, "Invitation for %s has been revoked.", gp.Name)
		m.msg(gp, "%s has revoked %s invitation.", hp.Name, possessive(hp))
		m.Send.SendCreatureParty(m.Conn(hp), guest)
		m.Send.SendCreatureParty(m.Conn(gp), host)
	} else {
		m.msg(hp, "Invitation has been revoked.")
	}
	if len(party.Members) == 1 && len(party.Invited) == 0 {
		m.Disband(host)
	}
}

// Join: guest aceita o convite de host.
// QUIRK: o convite sai trocado pelo último da lista.
// origin: JoinParty @0x0809c0c0 (operate.c)
func (m *Manager) Join(guest, host uint32) {
	if guest == host {
		return
	}
	gp := m.Player(guest)
	if gp == nil {
		m.errorf("JoinParty: Eingeladener Spieler %d existiert nicht.\n", guest)
		return
	}
	hp := m.Player(host)
	if hp == nil {
		m.Send.SendResult(m.Conn(gp), playerNotOnline)
		return
	}
	if gp.PartyLeaderOf(true) != 0 {
		which := "a"
		if gp.PartyLeaderOf(true) == hp.PartyLeaderOf(true) {
			which = "this"
		}
		m.msg(gp, "You are already member of %s party.", which)
		return
	}
	party := m.Get(host)
	at := -1
	if party != nil {
		at = lastIndex(party.Invited, guest)
	}
	if at == -1 {
		m.msg(gp, "%s has not invited you.", hp.Name)
		return
	}
	party.Members = append(party.Members, guest)
	last := len(party.Invited) - 1
	party.Invited[at] = party.Invited[last]
	party.Invited = party.Invited[:last]
	gp.JoinParty(host)
	m.msg(gp, "You have joined %s's party.", hp.Name)
	m.Send.SendCreatureParty(m.Conn(gp), guest)
	m.Send.SendCreatureSkull(m.Conn(gp), guest)
	for _, id := range party.Members {
		if id == guest {
			continue
		}
		m.Send.SendCreatureParty(m.Conn(gp), id)
		m.Send.SendCreatureSkull(m.Conn(gp), id)
		if mp := m.Player(id); mp != nil {
			m.msg(mp, "%s has joined the party.", gp.Name)
			m.Send.SendCreatureParty(m.Conn(mp), guest)
			m.Send.SendCreatureSkull(m.Conn(mp), guest)
		}
	}
}

// PassLeadership: o líder old passa a party para new; os convites caem.
// origin: PassLeadership @0x0809c440 (operate.c)
func (m *Manager) PassLeadership(old, new uint32) {
	if old == new {
		return
	}
	op := m.Player(old)
	if op == nil {
		m.errorf("PassLeadership: Alter Anf\xfchrer %d existiert nicht.\n", old)
		return
	}
	np := m.Player(new)
	if np == nil {
		m.Send.SendResult(m.Conn(op), playerNotOnline)
		return
	}
	if op.PartyLeaderOf(false) != old {
		m.msg(op, "You are not leader of a party.")
		return
	}
	if np.PartyLeaderOf(false) != old {
		m.msg(op, "%s is not member of your party.", np.Name)
		return
	}
	party := m.Get(old)
	if party == nil {
		m.errorf("PassLeadership: Party von Anf\xfchrer %d nicht gefunden.\n", old)
		return
	}
	party.Leader = new
	for _, id := range party.Members {
		if p := m.Player(id); p != nil {
			p.JoinParty(new)
		}
	}
	for _, id := range party.Members {
		p := m.Player(id)
		if p == nil {
			continue
		}
		if p == np {
			m.msg(p, "You are now leader of your party.")
		} else {
			m.msg(p, "%s is now leader of your party.", np.Name)
		}
		m.Send.SendCreatureParty(m.Conn(p), old)
		m.Send.SendCreatureParty(m.Conn(p), new)
	}
	invited := party.Invited
	party.Invited = nil
	for _, id := range invited {
		if q := m.Player(id); q != nil {
			m.Send.SendCreatureParty(m.Conn(q), old)
			m.Send.SendCreatureParty(m.Conn(op), q.ID)
		}
	}
}

// Leave: o jogador id sai da party (forced: sem a espera depois de uma
// luta nem a mensagem). Uma party de um, ou de dois sem convites, se
// desfaz; o líder passa a liderança antes.
// origin: LeaveParty @0x0809c740 (operate.c)
func (m *Manager) Leave(id uint32, forced bool) {
	p := m.Player(id)
	if p == nil {
		m.errorf("LeaveParty: Mitglied existiert nicht.\n")
		return
	}
	if p.PartyLeaderOf(false) == 0 {
		m.errorf("LeaveParty: Spieler ist kein Mitglied einer Jagdgruppe.\n")
		return
	}
	if !forced && p.EarliestLogoutRound > m.Round() {
		m.msg(p, "You may not leave your party during or immediately after a fight!")
		return
	}
	party := m.Get(p.PartyLeaderOf(false))
	if party == nil {
		m.errorf("LeaveParty: Party von Anf\xfchrer %d nicht gefunden.\n", p.PartyLeaderOf(false))
		return
	}
	if n := len(party.Members); n == 1 || (n == 2 && len(party.Invited) == 0) {
		m.Disband(party.Leader)
		return
	}
	if party.Leader == id {
		next := party.Members[0]
		if next == id {
			next = party.Members[1]
		}
		m.PassLeadership(id, next)
	}
	at := lastIndex(party.Members, id)
	if at == -1 {
		m.errorf("LeaveParty: Mitglied nicht gefunden.\n")
		return
	}
	party.Members = append(party.Members[:at], party.Members[at+1:]...)
	p.LeaveParty()
	if !forced {
		m.msg(p, "You have left the party.")
	}
	m.Send.SendCreatureParty(m.Conn(p), id)
	m.Send.SendCreatureSkull(m.Conn(p), id)
	for _, other := range party.Members {
		m.Send.SendCreatureParty(m.Conn(p), other)
		m.Send.SendCreatureSkull(m.Conn(p), other)
		if mp := m.Player(other); mp != nil {
			m.msg(mp, "%s has left the party.", p.Name)
			m.Send.SendCreatureParty(m.Conn(mp), id)
			m.Send.SendCreatureSkull(m.Conn(mp), id)
		}
	}
}
