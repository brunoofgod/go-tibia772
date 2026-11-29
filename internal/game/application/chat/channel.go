package chat

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
)

// Channel é TChannel: o dono (Moderator, 0 = fechado), o nome dele, os
// inscritos e os convidados. Os 8 primeiros são os canais públicos (o 0 é
// o da guilda), sem dono; os outros são os canais particulares.
type Channel struct {
	Moderator     uint32
	ModeratorName string // char[30]
	Subscribers   []uint32
	Invited       []uint32
}

// PublicChannels são os canais fixos (Channels começa com eles).
const PublicChannels = 8

// ChannelSender são os envios ao cliente (sending.c); conn é a
// TConnection, opaca.
type ChannelSender interface {
	SendMessage(conn any, mode int32, text string)
	SendOpenOwnChannel(conn any, ch int32)
	SendCloseChannel(conn any, ch int32)
}

// ChannelLog recebe o error() e o print() do original.
type ChannelLog interface {
	Error(text string)
	Print(level int32, text string)
}

// Channels são os canais (Channel e Channels de operate.c) e o que eles
// usam do jogo. Channels começa com PublicChannels vagas.
type Channels struct {
	Channels []Channel
	// o estado de GetFirstSubscriber/GetNextSubscriber
	IterChannel int32
	IterIndex   int32

	Player     func(id uint32) *player.Player // GetPlayer (crplayer.c, com o erro de quem não é jogador)
	Conn       func(p *player.Player) any     // TPlayer::Connection
	CheckRight func(id uint32, right int32) bool
	// Identify é IdentifyPlayer(name, exact, ignoreGM, out) (crplayer.c):
	// 0 (achou), -1 (nenhum) ou -2 (mais de um; o jogador é o último).
	Identify      func(name *string, exact, ignoreGM bool) (int, *player.Player)
	CharacterID   func(name string) uint32 // GetCharacterID (crplayer.c)
	CharacterName func(name string) string // GetCharacterName (crplayer.c)
	Send          ChannelSender
	Log           ChannelLog
}

// NewChannels são as vagas do começo: os canais públicos.
func NewChannels() []Channel { return make([]Channel, PublicChannels) }

const (
	chanMsgMode          = 0x16 // o modo das mensagens dos canais
	maxChannels          = 0xfffe
	rightPremium         = 0  // PREMIUM_ACCOUNT
	rightReadGamemaster  = 14 // READ_GAMEMASTER_CHANNEL
	rightReadTutor       = 15 // READ_TUTOR_CHANNEL
	channelGuild         = 0
	channelGamemaster    = 1
	channelTutor         = 2
	channelRuleViolation = 3
	unknownName          = "Unknown"
)

func (m *Channels) errorf(format string, args ...any) { m.Log.Error(fmt.Sprintf(format, args...)) }

func (m *Channels) msg(p *player.Player, format string, args ...any) {
	m.Send.SendMessage(m.Conn(p), chanMsgMode, fmt.Sprintf(format, args...))
}

// Number é o número de vagas.
// origin: GetNumberOfChannels @0x080997b0 (operate.c)
func (m *Channels) Number() int32 { return int32(len(m.Channels)) }

// Active diz se o canal existe: os públicos sempre, os particulares se
// têm dono. Um número fora das vagas é erro.
// origin: ChannelActive @0x080997c0 (operate.c)
func (m *Channels) Active(ch int32) bool {
	if ch < 0 || ch >= m.Number() {
		m.errorf("ChannelActive: Ung\xfcltige Kanalnummer %d.\n", ch)
		return false
	}
	return ch < PublicChannels || m.Channels[ch].Moderator != 0
}

// Available diz se o jogador pode entrar no canal: o da guilda para quem
// tem guilda, o dos gamemasters e o das violações de regra para quem lê o
// canal dos gamemasters, o dos tutores para quem lê o dos tutores, os
// outros públicos para todos; o particular para o dono e os convidados.
// origin: ChannelAvailable @0x08099820 (operate.c)
func (m *Channels) Available(ch int32, id uint32) bool {
	if !m.Active(ch) {
		return false
	}
	p := m.Player(id)
	if p == nil {
		m.Log.Error("ChannelAvailable: Spieler existiert nicht.\n")
		return false
	}
	switch ch {
	case channelGuild:
		return p.Guild != ""
	case channelGamemaster, channelRuleViolation:
		return m.CheckRight(id, rightReadGamemaster)
	case channelTutor:
		return m.CheckRight(id, rightReadTutor)
	}
	if ch < PublicChannels {
		return true
	}
	c := &m.Channels[ch]
	if c.Moderator == id {
		return true
	}
	for _, g := range c.Invited {
		if g == id {
			return true
		}
	}
	return false
}

// publicNames são os nomes dos canais públicos 1–7 (o 0 é a guilda).
var publicNames = [PublicChannels]string{"", "Gamemaster", "Tutor", "Rule Violations", "Game-Chat", "Trade", "RL-Chat", "Help"}

// Name é o nome do canal, como o jogador o vê: a guilda dele no 0, o nome
// fixo nos outros públicos, "<dono>'s Channel" nos particulares.
// "Unknown" se o canal não existe ou o jogador não.
// origin: GetChannelName @0x08099950 (operate.c)
func (m *Channels) Name(ch int32, id uint32) string {
	if !m.Active(ch) {
		return unknownName
	}
	p := m.Player(id)
	if p == nil {
		m.Log.Error("GetChannelName: Spieler existiert nicht.\n")
		return unknownName
	}
	switch {
	case ch == channelGuild:
		return p.Guild
	case ch < PublicChannels:
		return publicNames[ch]
	}
	return m.Channels[ch].ModeratorName + "'s Channel"
}

// Subscribed diz se o jogador está inscrito no canal.
// origin: ChannelSubscribed @0x08099a80 (operate.c)
func (m *Channels) Subscribed(ch int32, id uint32) bool {
	if !m.Active(ch) {
		return false
	}
	for _, s := range m.Channels[ch].Subscribers {
		if s == id {
			return true
		}
	}
	return false
}

// FirstSubscriber começa a percorrer os inscritos do canal (0: nenhum,
// ou o canal não existe, e aí o percurso anterior continua).
// origin: GetFirstSubscriber @0x08099b30 (operate.c)
func (m *Channels) FirstSubscriber(ch int32) uint32 {
	if !m.Active(ch) {
		return 0
	}
	m.IterChannel, m.IterIndex = ch, 0
	return m.NextSubscriber()
}

// NextSubscriber é o próximo inscrito do percurso (0 no fim).
// origin: GetNextSubscriber @0x08099c40 (operate.c)
func (m *Channels) NextSubscriber() uint32 {
	if !m.Active(m.IterChannel) {
		return 0
	}
	c := &m.Channels[m.IterChannel]
	if m.IterIndex >= int32(len(c.Subscribers)) {
		return 0
	}
	m.IterIndex++
	return c.Subscribers[m.IterIndex-1]
}

// MayOpen diz se o jogador pode abrir um canal particular: há vaga, ele
// tem conta premium e ainda não tem um.
// origin: MayOpenChannel @0x08099ce0 (operate.c)
func (m *Channels) MayOpen(id uint32) bool {
	if m.Number() > maxChannels || !m.CheckRight(id, rightPremium) {
		return false
	}
	for ch := PublicChannels; ch < len(m.Channels); ch++ {
		if m.Channels[ch].Moderator == id {
			return false
		}
	}
	return true
}

// Open abre o canal particular do jogador (ou reabre o que ele já tem) e
// o manda ao cliente. O canal novo fica com ele de inscrito e sem
// convidados.
//
// QUIRK: o canal novo vai para a última vaga livre, não para a primeira.
//
// origin: OpenChannel @0x08099d60 (operate.c)
func (m *Channels) Open(id uint32) error {
	p := m.Player(id)
	if p == nil {
		m.errorf("OpenChannel: Kreatur %d existiert nicht.\n", id)
		return result.Error
	}
	if m.Number() > maxChannels {
		m.Log.Error("OpenChannel: Zu viele Kan\xe4le.\n")
		return result.Error
	}
	if !m.CheckRight(id, rightPremium) {
		return result.NoPremiumAccount
	}
	for ch := PublicChannels; ch < len(m.Channels); ch++ {
		if m.Channels[ch].Moderator == id {
			m.Send.SendOpenOwnChannel(m.Conn(p), int32(ch))
			return nil
		}
	}
	ch := len(m.Channels)
	for k := PublicChannels; k < len(m.Channels); k++ {
		if m.Channels[k].Moderator == 0 {
			ch = k
		}
	}
	if ch == len(m.Channels) {
		m.Channels = append(m.Channels, Channel{})
	}
	m.Channels[ch] = Channel{Moderator: id, ModeratorName: p.Name, Subscribers: []uint32{id}}
	m.Send.SendOpenOwnChannel(m.Conn(p), int32(ch))
	return nil
}

// Close fecha um canal particular (só tira o dono; os inscritos ficam).
// origin: CloseChannel @0x08099f10 (operate.c)
func (m *Channels) Close(ch int32) {
	if ch < PublicChannels || ch >= m.Number() {
		m.errorf("CloseChannel: Ung\xfcltige ChannelID %d.\n", ch)
		return
	}
	c := &m.Channels[ch]
	if c.Moderator == 0 {
		m.Log.Error("CloseChannel: Kanal ist schon geschlossen.\n")
		return
	}
	c.Moderator = 0
}

// own é o canal particular do jogador (o último com ele de dono; -1 se
// nenhum).
func (m *Channels) own(id uint32) int32 {
	ch := int32(-1)
	for k := PublicChannels; k < len(m.Channels); k++ {
		if m.Channels[k].Moderator == id {
			ch = int32(k)
		}
	}
	return ch
}

// identify acha o personagem pelo nome, como InviteToChannel e
// ExcludeFromChannel fazem: um jogador no jogo (o começo do nome serve, e
// quem não lê o canal dos gamemasters não acha os escondidos) ou, se não,
// o ID do personagem. Devolve o ID, o jogador (nil se não está no jogo,
// ou o último de vários) e o código de IdentifyPlayer.
func (m *Channels) identify(host *player.Player, name *string) (uint32, *player.Player, int, error) {
	code, guest := m.Identify(name, false, !m.CheckRight(host.ID, rightReadGamemaster))
	switch {
	case code == 0:
		return guest.ID, guest, code, nil
	case code == -1, code == -2:
		id := m.CharacterID(*name)
		if id != 0 {
			return id, guest, code, nil
		}
		if code == -1 {
			return 0, guest, code, result.PlayerNotExisting
		}
		return 0, guest, code, result.NameAmbiguous
	}
	return 0, guest, code, nil
}

// Invite convida alguém (pelo nome) para o canal particular do jogador e
// avisa os dois.
//
// QUIRK: com o nome ambíguo e o personagem achado no índice, o aviso vai
// para o último jogador que começa com o nome.
//
// origin: InviteToChannel @0x08099f70 (operate.c)
func (m *Channels) Invite(host uint32, name string) error {
	p := m.Player(host)
	if p == nil {
		m.errorf("InviteToChannel: Kreatur %d existiert nicht.\n", host)
		return nil
	}
	ch := m.own(host)
	if ch == -1 {
		return nil
	}
	id, guest, code, err := m.identify(p, &name)
	if err != nil {
		return err
	}
	switch {
	case code == 0:
		name = guest.Name
	case code == -1, code == -2:
		name = m.CharacterName(name)
	}
	m.Log.Print(3, fmt.Sprintf("Lade Spieler %s (%d) in Private Channel ein.\n", name, id))
	if id == host {
		return nil
	}
	c := &m.Channels[ch]
	for _, g := range c.Invited {
		if g == id {
			m.msg(p, "%s has already been invited.", name)
			return nil
		}
	}
	c.Invited = append(c.Invited, id)
	m.msg(p, "%s has been invited.", name)
	if guest != nil {
		poss := "her"
		if p.Sex == 1 {
			poss = "his"
		}
		m.msg(guest, "%s invites you to %s private chat channel.", p.Name, poss)
	}
	return nil
}

// Exclude tira o convite de alguém (pelo nome) para o canal particular
// do jogador; se ele está no canal, sai.
//
// QUIRK: o nome do aviso é o que o jogador digitou quando o personagem
// não está no jogo (sem as maiúsculas do índice).
//
// origin: ExcludeFromChannel @0x0809a240 (operate.c)
func (m *Channels) Exclude(host uint32, name string) error {
	p := m.Player(host)
	if p == nil {
		m.errorf("ExcludeFromChannel: Kreatur %d existiert nicht.\n", host)
		return nil
	}
	ch := m.own(host)
	if ch == -1 {
		return nil
	}
	id, guest, code, err := m.identify(p, &name)
	if err != nil {
		return err
	}
	if code == 0 {
		name = guest.Name
	}
	m.Log.Print(3, fmt.Sprintf("Schlie\xdfe Spieler %s (%d) aus Private Channel aus.\n", name, id))
	if id == host {
		return nil
	}
	c := &m.Channels[ch]
	k := -1
	for i, g := range c.Invited {
		if g == id {
			k = i
		}
	}
	if k == -1 {
		m.msg(p, "%s has not been invited.", name)
		return nil
	}
	last := len(c.Invited) - 1
	c.Invited[k] = c.Invited[last]
	c.Invited = c.Invited[:last]
	m.msg(p, "%s has been excluded.", name)
	if m.Subscribed(ch, id) {
		m.Leave(ch, id, false)
		// o original usa o jogador sem conferir (um inscrito está no jogo)
		var conn any
		if guest != nil {
			conn = m.Conn(guest)
		}
		m.Send.SendCloseChannel(conn, ch)
	}
	return nil
}

// Join inscreve o jogador no canal; diz se ele é o dono.
// origin: JoinChannel @0x0809a520 (operate.c)
func (m *Channels) Join(ch int32, id uint32) (bool, error) {
	if !m.Active(ch) {
		return false, result.Error
	}
	if !m.Available(ch, id) {
		return false, result.NotAccessible
	}
	if !m.Subscribed(ch, id) {
		m.Channels[ch].Subscribers = append(m.Channels[ch].Subscribers, id)
	}
	return m.Channels[ch].Moderator == id, nil
}

// Leave tira o jogador do canal. Com close, se ele é o dono, todos saem
// (e o cliente de cada um fecha o canal). O canal particular sem ninguém
// se fecha.
// origin: LeaveChannel @0x0809a650 (operate.c)
func (m *Channels) Leave(ch int32, id uint32, close bool) {
	if !m.Active(ch) {
		return
	}
	c := &m.Channels[ch]
	for i, s := range c.Subscribers {
		if s == id {
			last := len(c.Subscribers) - 1
			c.Subscribers[i] = c.Subscribers[last]
			c.Subscribers = c.Subscribers[:last]
			break
		}
	}
	if close && id == c.Moderator {
		for _, s := range c.Subscribers {
			if q := m.Player(s); q != nil {
				m.Send.SendCloseChannel(m.Conn(q), ch)
			}
		}
		c.Subscribers = nil
	}
	if ch >= PublicChannels && len(c.Subscribers) == 0 {
		m.Close(ch)
	}
}

// LeaveAll tira o jogador de todos os canais.
// origin: LeaveAllChannels @0x0809a800 (operate.c)
func (m *Channels) LeaveAll(id uint32) {
	for ch := int32(0); ch < m.Number(); ch++ {
		if m.Active(ch) {
			m.Leave(ch, id, false)
		}
	}
}
