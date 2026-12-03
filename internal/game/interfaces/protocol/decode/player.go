package decode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// O jogador: a roupa, os textos, as táticas, o ataque, o grupo, os amigos
// e sair do jogo (receiving.c, fatia 4).

// PlayerEnv é o mundo dos comandos do jogador.
type PlayerEnv interface {
	CheckRight(id uint32, right int32) bool
	SendMessage(c Conn, mode int32, text string)
	SendOutfit(c Conn)
	// a roupa: se a atual é a original (sem disfarce), trocar a atual e a
	// original (o tipo e os 4 bytes de cores)
	OutfitIsOriginal(p *creature.Creature) bool
	SetOutfit(p *creature.Creature, id uint16, colors [4]byte)
	SetOriginalOutfit(p *creature.Creature, id uint16, colors [4]byte)
	AnnounceChangedCreature(id uint32, kind int32)
	TypeOf(obj world.Object) item.ObjectType // Object::getObjectType
	TypeAttribute(t item.ObjectType, a item.TypeAttribute) uint32
	Attribute(obj world.Object, a item.InstanceAttribute) uint32
	EditText(id uint32, obj world.Object, text string) error
	ChangeGuests(house uint16, p *creature.Creature, text string) error
	ChangeSubowners(house uint16, p *creature.Creature, text string) error
	ChangeNameDoor(obj world.Object, p *creature.Creature, text string) error
	SetAttackMode(p *creature.Creature, mode uint8)
	SetChaseMode(p *creature.Creature, mode uint8)
	SetSecureMode(p *creature.Creature, mode uint8)
	SetAttackDest(p *creature.Creature, id uint32, follow bool)
	ToDoAttack(p *creature.Creature) error
	StopAttack(p *creature.Creature, delay int32)
	InviteToParty(id, guest uint32)
	JoinParty(id, host uint32)
	RevokeInvitation(id, guest uint32)
	PassLeadership(id, member uint32)
	LeaveParty(id uint32, forced bool)
	PartyLeader(p *creature.Creature) uint32 // TPlayer::GetPartyLeader(false)
	AddBuddy(p *creature.Creature, name string)
	RemoveBuddy(p *creature.Creature, id uint32)
	LogoutPossible(p *creature.Creature) int32
	Logout(c Conn, delay int32, flag bool) // TConnection::Logout
}

const (
	rightNoOutfitChange = 71 // os gamemasters não trocam de roupa
	rightPremium        = 0
	maleFirst           = 0x80
	maleLast            = 0x86
	malePremium         = 0x83 // a última sem premium
	femaleFirst         = 0x88
	femaleLast          = 0x8e
	femalePremium       = 0x8b
	maxColor            = 0x84
	announceOutfit      = 3
	maxEditText         = 0x1000
	cmdInviteToParty    = 0xa3
	logoutFight         = 1
	logoutHere          = 2
	resultNoRoom        = 4 // There is not enough room.
)

// CGetOutfit abre a janela da roupa (quem tem o direito 71 não troca).
//
// origin: CGetOutfit @0x080d9d20 (receiving.c)
func (m Commands) CGetOutfit(c Conn) {
	if c == nil {
		m.errorf("CGetOutfit: Connection ist NULL.\n")
		return
	}
	p := m.Env.Player(c)
	if p == nil {
		return
	}
	if m.Player.CheckRight(p.ID, rightNoOutfitChange) {
		m.Player.SendMessage(c, messageMode, "You may not change your outfit.")
		return
	}
	m.Player.SendOutfit(c)
}

// CSetOutfit troca a roupa: o tipo (2) e as 4 cores. Homens 0x80 a 0x86 e
// mulheres 0x88 a 0x8e (as 3 últimas só com PREMIUM_ACCOUNT); as cores até
// 0x84. A roupa atual só muda (e é anunciada) se não há disfarce.
// QUIRK: o jogador é procurado antes de ler; sem ele, o pacote não é lido.
//
// origin: CSetOutfit @0x080d9da0 (receiving.c)
func (m Commands) CSetOutfit(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CSetOutfit: Connection ist NULL.\n")
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	id, err := rb.ReadWord()
	if err != nil {
		return err
	}
	var colors [4]byte
	if err := rb.ReadBytes(colors[:]); err != nil {
		return err
	}
	outfit := int32(id)
	switch p.Sex {
	case 1:
		if outfit < maleFirst || outfit > maleLast ||
			(!m.Player.CheckRight(p.ID, rightPremium) && outfit > malePremium) {
			m.printf("CSetOutfit: Ung\xfcltiges Outfit %d f\xfcr M\xe4nner.\n", outfit)
			return nil
		}
	case 2:
		if outfit < femaleFirst || outfit > femaleLast ||
			(!m.Player.CheckRight(p.ID, rightPremium) && outfit > femalePremium) {
			m.printf("CSetOutfit: Ung\xfcltiges Outfit %d f\xfcr Frauen.\n", outfit)
			return nil
		}
	}
	for _, col := range colors {
		if col > maxColor {
			m.printf("CSetOutfit: Ung\xfcltige Farbe f\xfcr Outfit.\n")
			return nil
		}
	}
	if m.Player.OutfitIsOriginal(p) {
		m.Player.SetOutfit(p, id, colors)
		m.Player.AnnounceChangedCreature(p.ID, announceOutfit)
	}
	m.Player.SetOriginalOutfit(p, id, colors)
	return nil
}

// CEditText grava o texto que o jogador escreveu em obj (de WRITE, ou de
// WRITEONCE ainda sem texto), até o tamanho do tipo.
//
// origin: CEditText @0x080d9fb0 (receiving.c)
func (m Commands) CEditText(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CEditText: Connection ist NULL.\n")
		return nil
	}
	q, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	obj := world.Object(q)
	if !m.Env.ObjectExists(obj) {
		m.Env.SendResult(c, resultNotPossible)
		return nil
	}
	t := m.Player.TypeOf(obj)
	write := m.Objects.HasFlag(t, item.FlagWrite)
	if !write && (!m.Objects.HasFlag(t, item.FlagWriteOnce) || m.Player.Attribute(obj, item.InstanceTextString) != 0) {
		m.Env.SendResult(c, resultNotPossible)
		return nil
	}
	text, err := stream.ReadString(rb, maxEditText)
	if err != nil {
		return err
	}
	attr := item.AttrMaxLength
	if !write {
		attr = item.AttrMaxLengthOnce
	}
	if uint32(len(text)) >= m.Player.TypeAttribute(t, attr) {
		m.Env.SendResult(c, resultNoRoom)
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	err = m.Player.EditText(p.ID, obj, text)
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// CEditList grava a lista que o jogador editou: os convidados (1) e os
// subdonos (2) da casa, ou os nomes da porta (3, de NAMEDOOR e TEXT).
//
// origin: CEditList @0x080da1e0 (receiving.c)
func (m Commands) CEditList(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CEditList: Connection ist NULL.\n")
		return nil
	}
	kind, err := rb.ReadByte()
	if err != nil {
		return err
	}
	id, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	text, err := stream.ReadString(rb, maxEditText)
	if err != nil {
		return err
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	err = func() error {
		switch kind {
		case 1:
			return m.Player.ChangeGuests(uint16(id), p, text)
		case 2:
			return m.Player.ChangeSubowners(uint16(id), p, text)
		case 3:
			obj := world.Object(id)
			if !m.Env.ObjectExists(obj) || !m.Objects.HasFlag(m.Player.TypeOf(obj), item.FlagNameDoor) ||
				!m.Objects.HasFlag(m.Player.TypeOf(obj), item.FlagText) {
				m.Env.SendResult(c, resultNotPossible)
				return nil
			}
			return m.Player.ChangeNameDoor(obj, p, text)
		}
		m.errorf("CEditList: Unbekannter Typ %d.\n", kind)
		return nil
	}()
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// CSetTactics muda o modo de ataque (1 a 3), o de perseguir (0, 1) e o
// seguro (0, 1).
//
// origin: CSetTactics @0x080da410 (receiving.c)
func (m Commands) CSetTactics(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CSetTactics: Connection ist NULL.\n")
		return nil
	}
	var b [3]byte
	for i := range b {
		v, err := rb.ReadByte()
		if err != nil {
			return err
		}
		b[i] = v
	}
	attack, chase, secure := b[0], b[1], b[2]
	switch {
	case attack < 1 || attack > 3:
		m.printf("CSetTactics: Ung\xfcltiger Angriffsmodus %d.\n", attack)
		return nil
	case chase > 1:
		m.printf("CSetTactics: Ung\xfcltiger Verfolgungsmodus %d.\n", chase)
		return nil
	case secure > 1:
		m.printf("CSetTactics: Ung\xfcltiger Sicherheitsmodus %d.\n", secure)
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	m.Player.SetAttackMode(p, attack)
	m.Player.SetChaseMode(p, chase)
	m.Player.SetSecureMode(p, secure)
	return nil
}

// CAttack ataca (ou segue, com follow) a criatura id.
// QUIRK: o jogador é procurado antes de ler; o RESULT 0 não volta ao
// cliente.
//
// origin: CAttack @0x080da540 (receiving.c)
func (m Commands) CAttack(c Conn, rb *stream.ReadBuffer, follow bool) error {
	if c == nil {
		m.errorf("CAttack: Connection ist NULL.\n")
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	id, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	return m.action(c, p, false, true, func() error {
		m.Player.SetAttackDest(p, id, follow)
		return m.Player.ToDoAttack(p)
	})
}

// partyTarget é o começo comum dos comandos de grupo: o jogador (antes de
// ler) e o id lido.
func (m Commands) partyTarget(c Conn, rb *stream.ReadBuffer) (*creature.Creature, uint32, error) {
	p := m.Env.Player(c)
	if p == nil {
		return nil, 0, nil
	}
	id, err := rb.ReadQuad()
	return p, id, err
}

// CInviteToParty convida a criatura que se vê ao grupo.
//
// origin: CInviteToParty @0x080da630 (receiving.c)
func (m Commands) CInviteToParty(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CInviteToParty: Connection ist NULL.\n")
		return nil
	}
	p, id, err := m.partyTarget(c, rb)
	if err != nil || p == nil {
		return err
	}
	cr := m.Use.CreatureByID(id)
	if cr == nil || !m.CheckVisibility(cmdInviteToParty, c, cr.Position.X, cr.Position.Y, cr.Position.Z) {
		return nil
	}
	m.Player.InviteToParty(p.ID, id)
	return nil
}

// CJoinParty entra no grupo de host.
//
// origin: CJoinParty @0x080da770 (receiving.c)
func (m Commands) CJoinParty(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CJoinParty: Connection ist NULL.\n")
		return nil
	}
	p, id, err := m.partyTarget(c, rb)
	if err != nil || p == nil {
		return err
	}
	m.Player.JoinParty(p.ID, id)
	return nil
}

// inParty diz se o jogador está num grupo; senão registra.
func (m Commands) inParty(p *creature.Creature) bool {
	if m.Player.PartyLeader(p) != 0 {
		return true
	}
	m.printf("Spieler ist kein Mitglied einer Jagdgruppe.\n")
	return false
}

// CRevokeInvitation desfaz o convite ao grupo.
//
// origin: CRevokeInvitation @0x080da7e0 (receiving.c)
func (m Commands) CRevokeInvitation(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRevokeInvitation: Connection ist NULL.\n")
		return nil
	}
	p, id, err := m.partyTarget(c, rb)
	if err != nil || p == nil {
		return err
	}
	if m.inParty(p) {
		m.Player.RevokeInvitation(p.ID, id)
	}
	return nil
}

// CPassLeadership passa a liderança do grupo.
//
// origin: CPassLeadership @0x080da890 (receiving.c)
func (m Commands) CPassLeadership(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CPassLeadership: Connection ist NULL.\n")
		return nil
	}
	p, id, err := m.partyTarget(c, rb)
	if err != nil || p == nil {
		return err
	}
	if m.inParty(p) {
		m.Player.PassLeadership(p.ID, id)
	}
	return nil
}

// CLeaveParty sai do grupo.
//
// origin: CLeaveParty @0x080da940 (receiving.c)
func (m Commands) CLeaveParty(c Conn) {
	if c == nil {
		m.errorf("CLeaveParty: Connection ist NULL.\n")
		return
	}
	if p := m.Env.Player(c); p != nil && m.inParty(p) {
		m.Player.LeaveParty(p.ID, false)
	}
}

// CCancel para o ataque e a fila (o passo jogado fora volta ao cliente) e
// espera; o RESULT só interrompe.
//
// origin: CCancel @0x080dabf0 (receiving.c)
func (m Commands) CCancel(c Conn) error {
	if c == nil {
		m.errorf("CCancel: Connection ist NULL.\n")
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	m.Player.StopAttack(p, 0)
	pending, err := m.Env.ToDoClear(p)
	if err == nil && pending {
		m.Env.SendSnapback(c)
	}
	if _, ok := caught(err); err != nil && !ok {
		return err
	}
	m.Env.ToDoYield(p)
	return nil
}

// CAddBuddy põe o nome na lista de amigos.
//
// origin: CAddBuddy @0x080dac90 (receiving.c)
func (m Commands) CAddBuddy(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CAddBuddy: Connection ist NULL.\n")
		return nil
	}
	name, err := stream.ReadString(rb, maxName)
	if err != nil || name == "" {
		return err
	}
	if p := m.Env.Player(c); p != nil {
		m.Player.AddBuddy(p, name)
	}
	return nil
}

// CRemoveBuddy tira o personagem id da lista de amigos.
//
// origin: CRemoveBuddy @0x080dad20 (receiving.c)
func (m Commands) CRemoveBuddy(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRemoveBuddy: Connection ist NULL.\n")
		return nil
	}
	id, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	if p := m.Env.Player(c); p != nil {
		m.Player.RemoveBuddy(p, id)
	}
	return nil
}

// CQuitGame sai do jogo, se pode (não em luta, não ali).
// QUIRK: a conexão NULL não é conferida.
//
// origin: CQuitGame @0x080db170 (receiving.c)
func (m Commands) CQuitGame(c Conn) {
	p := m.Env.Player(c)
	if p != nil {
		switch r := m.Player.LogoutPossible(p); r {
		case logoutFight:
			m.Player.SendMessage(c, messageMode, "You may not logout during or immediately after a fight!")
			return
		case logoutHere:
			m.Player.SendMessage(c, messageMode, "You may not logout here!")
			return
		default:
			if r != 0 {
				m.errorf("CQuitGame: Ung\xfcltiger R\xfcckgabewert von LogoutPossible.\n")
			}
			_, _ = m.Env.ToDoClear(p)
		}
	}
	m.Player.Logout(c, 0, true)
}
