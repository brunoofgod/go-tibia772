package decode

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// As falas, os canais e os pedidos aos gamemasters (receiving.c, fatia 2).

// ChatEnv é o mundo das falas e dos canais.
type ChatEnv interface {
	CheckRight(id uint32, right int32) bool
	Level(p *creature.Creature) int32 // TSkill::Get de Skills[0]
	NumberOfChannels() int32
	ChannelSubscribed(channel int32, id uint32) bool
	ChannelAvailable(channel int32, id uint32) bool
	ToDoTalk(p *creature.Creature, mode int32, addressee, text string, checkSpamming bool) error
	CreatureName(id uint32) (string, bool) // GetCreature(id)->Name (false: NULL)
	AddDynamicString(text string) uint32
	Round() uint32 // RoundNr
	Connections() []Conn
	PlayerConnection(p *creature.Creature) Conn // TPlayer::Connection
	// o pedido aberto no canal dos gamemasters (TPlayer::Request,
	// RequestTimestamp, RequestProcessingGamemaster)
	Request(p *creature.Creature) (text, gamemaster uint32)
	SetRequest(p *creature.Creature, text, timestamp, gamemaster uint32)
	SetRequestGamemaster(p *creature.Creature, gamemaster uint32)
	ClearRequest(p *creature.Creature) // Request = 0 (o texto fica na tabela)
	AddTutorActivity(p *creature.Creature)
	IdentifyPlayer(name string, exact, ignoreGamemaster bool) (code int32, p *creature.Creature)
	PlayerByID(id uint32) *creature.Creature // GetPlayer(unsigned long)
	CharacterID(name string) uint32
	CharacterName(name string) string
	JoinChannel(channel int32, id uint32) (own bool, err error)
	LeaveChannel(channel int32, id uint32, close bool)
	OpenChannel(id uint32) error
	InviteToChannel(id uint32, name string) error
	ExcludeFromChannel(id uint32, name string) error
	SendMessage(c Conn, mode int32, text string)
	SendTalk(c Conn, statement uint32, sender string, mode int32, text string, data int32)
	SendCloseRequest(c Conn)
	SendChannels(c Conn)
	SendOpenChannel(c Conn, channel int32)
	SendOpenOwnChannel(c Conn, channel int32)
	SendOpenRequestQueue(c Conn)
	SendExistingRequests(c Conn)
	SendPrivateChannel(c Conn, name string)
	SendFinishRequest(c Conn, name string)
	DeleteGamemasterRequest(name string)
}

// Os modos de fala (TALK do original) e os direitos que CTalk confere.
const (
	talkSay            = 1
	talkYell           = 3
	talkPrivate        = 4
	talkChannel        = 5
	talkRequest        = 6  // o pedido aos gamemasters
	talkGamemasterPriv = 7  // a resposta a um pedido, em particular
	talkAnswer         = 8  // a fala de quem pediu, ao gamemaster que atende
	talkBroadcast      = 9  // GAMEMASTER_BROADCAST
	talkGMChannel      = 10 // em vermelho, num canal
	talkGMPrivate      = 11
	talkTutorChannel   = 12 // a fala do tutor no canal de ajuda (ponto de atividade)
	talkAnonymous      = 13 // ANONYMOUS_BROADCAST
	talkAnonChannel    = 14
	talkAnonPrivate    = 15

	rightGamemasterBroadcast = 9
	rightAnonymousBroadcast  = 10
	rightReadGMChannel       = 14
	rightHighlightHelp       = 16

	helpChannel       = 7
	requestQueue      = 3 // o canal dos pedidos aos gamemasters
	stateLoggedIn     = 3 // os estados de quem recebe o pedido: de 3 a 6
	messageMode       = 0x17
	maxName           = 0x1e
	maxText           = 0x100
	cmdLogLevelInvite = 2
	resultNoSuchName  = 0x1a // A player with this name does not exist.
)

// talkModeValid diz se o cliente pode mandar o modo (o 12 é só do servidor).
func talkModeValid(mode int32) bool {
	return mode >= talkSay && mode <= talkAnonPrivate && mode != talkTutorChannel
}

// talkRights são os modos que pedem um direito e o modo que fica sem ele.
var talkRights = [...]struct{ mode, right, fallback int32 }{
	{talkGamemasterPriv, rightReadGMChannel, talkPrivate},
	{talkBroadcast, rightGamemasterBroadcast, talkSay},
	{talkGMChannel, rightGamemasterBroadcast, talkChannel},
	{talkGMPrivate, rightGamemasterBroadcast, talkPrivate},
	{talkAnonymous, rightAnonymousBroadcast, talkSay},
	{talkAnonChannel, rightAnonymousBroadcast, talkChannel},
	{talkAnonPrivate, rightAnonymousBroadcast, talkPrivate},
}

func isChannelMode(mode int32) bool {
	return mode == talkChannel || mode == talkGMChannel || mode == talkAnonChannel
}

// CTalk é a fala do jogador: o modo, o destinatário (os privados), o canal
// (os de canal) e o texto. Os modos de gamemaster sem o direito viram os
// comuns; o nível 1 não grita nem fala em canais; o pedido aos gamemasters
// vai a todos no canal deles; o resto vai à fila de ações.
//
// origin: CTalk @0x080d7030 (receiving.c)
func (m Commands) CTalk(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CTalk: Connection ist NULL.\n")
		return nil
	}
	b, err := rb.ReadByte()
	if err != nil {
		return err
	}
	mode := int32(b)
	if !talkModeValid(mode) {
		m.printf("CTalk: Unbekannter Sprechmodus %d.\n", mode)
		return nil
	}
	addressee, channel := "", int32(0)
	switch mode {
	case talkPrivate, talkGamemasterPriv, talkGMPrivate, talkAnonPrivate:
		if addressee, err = stream.ReadString(rb, maxName); err != nil {
			return err
		}
		if addressee == "" {
			m.printf("CTalk: Adressat nicht angegeben.\n")
			return nil
		}
	case talkChannel, talkGMChannel, talkAnonChannel:
		w, err := rb.ReadWord()
		if err != nil {
			return err
		}
		channel = int32(w)
		if channel >= m.Chat.NumberOfChannels() {
			m.printf("CTalk: Ung\xfcltiger Kanal %d.\n", channel)
			return nil
		}
		addressee = fmt.Sprint(channel)
	}
	text, err := stream.ReadString(rb, maxText)
	if err != nil {
		return err
	}
	if text == "" {
		m.printf("CTalk: Kein Text.\n")
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		m.printf("CTalk: Der Verbindung ist kein Spieler zugeordnet.\n")
		return nil
	}
	if strings.IndexByte(text, '\n') >= 0 {
		m.errorf("CTalk: %s verwendet Newlines (%d,%s)\n", p.Name, mode, text)
		return nil
	}
	for _, r := range talkRights {
		if mode == r.mode && !m.Chat.CheckRight(p.ID, r.right) {
			mode = r.fallback
		}
	}
	if mode == talkYell && m.Chat.Level(p) <= 1 {
		m.Chat.SendMessage(c, messageMode, "You may not yell as long as you are on level 1.")
		return nil
	}
	if mode == talkChannel && m.Chat.Level(p) <= 1 {
		m.Chat.SendMessage(c, messageMode, "You may not speak into channels as long as you are on level 1.")
		return nil
	}
	if isChannelMode(mode) {
		if channel == requestQueue {
			m.printf("ChannelCall f\xfcr GM-Request-Queue.\n")
			return nil
		}
		if !m.Chat.ChannelSubscribed(channel, p.ID) {
			addressee, mode = "", talkSay
		}
	}
	if mode == talkChannel && channel == helpChannel && m.Chat.CheckRight(p.ID, rightHighlightHelp) {
		m.Chat.AddTutorActivity(p)
		m.printf("Aktvit\xe4tspunkt f\xfcr %s.\n", p.Name)
		mode = talkTutorChannel
	}
	if mode == talkAnswer {
		request, gm := m.Chat.Request(p)
		if request == 0 {
			return nil
		}
		if gm == 0 {
			m.Chat.SendMessage(c, messageMode, "Please wait until your request is answered.")
			return nil
		}
		name, ok := m.Chat.CreatureName(gm)
		if !ok {
			m.Chat.SendCloseRequest(c)
			m.Chat.ClearRequest(p)
			return nil
		}
		addressee = name
	}
	if mode == talkRequest {
		m.request(c, p, text)
		return nil
	}
	err = m.Chat.ToDoTalk(p, mode, addressee, text, true)
	if err == nil {
		err = m.Env.ToDoStart(p)
	}
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		m.Env.ToDoYield(p)
		return nil
	}
	return err
}

// request abre o pedido de p aos gamemasters e o mostra a todos no canal
// deles.
func (m Commands) request(c Conn, p *creature.Creature, text string) {
	if request, _ := m.Chat.Request(p); request != 0 {
		m.Chat.SendMessage(c, messageMode, "You have already submitted a request. Please wait until it is answered.")
		return
	}
	m.Chat.SetRequest(p, m.Chat.AddDynamicString(text), m.Chat.Round(), 0)
	for _, q := range m.Chat.Connections() {
		if st := m.Env.State(q); st < stateLoggedIn || st > stateDead {
			continue
		}
		if gm := m.Env.Player(q); gm != nil && m.Chat.ChannelSubscribed(requestQueue, gm.ID) {
			m.Chat.SendTalk(q, 0, p.Name, talkRequest, text, 0)
		}
	}
}

// CGetChannels manda a lista dos canais.
//
// origin: CGetChannels @0x080d7710 (receiving.c)
func (m Commands) CGetChannels(c Conn) {
	if c == nil {
		m.errorf("CGetChannels: Connection ist NULL.\n")
		return
	}
	m.Chat.SendChannels(c)
}

// readChannel lê o número do canal; o que não existe é ignorado.
func (m Commands) readChannel(c Conn, rb *stream.ReadBuffer) (int32, *creature.Creature, error) {
	w, err := rb.ReadWord()
	if err != nil {
		return 0, nil, err
	}
	ch := int32(w)
	if ch >= m.Chat.NumberOfChannels() {
		return 0, nil, nil
	}
	return ch, m.Env.Player(c), nil
}

// CJoinChannel entra no canal e o abre no cliente (o dos pedidos, com os
// pedidos abertos; o próprio, como próprio).
// QUIRK: o erro de conexão NULL perdeu o nome ("CJoinChannel:  ist NULL").
//
// origin: CJoinChannel @0x080d7730 (receiving.c)
func (m Commands) CJoinChannel(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CJoinChannel:  ist NULL.\n")
		return nil
	}
	ch, p, err := m.readChannel(c, rb)
	if err != nil || p == nil {
		return err
	}
	err = func() error {
		own, err := m.Chat.JoinChannel(ch, p.ID)
		if err != nil {
			return err
		}
		switch {
		case ch == requestQueue:
			m.Chat.SendOpenRequestQueue(c)
			m.Chat.SendExistingRequests(c)
		case own:
			m.Chat.SendOpenOwnChannel(c, ch)
		default:
			m.Chat.SendOpenChannel(c, ch)
		}
		return nil
	}()
	if _, ok := caught(err); ok {
		m.printf("Spieler darf Kanal nicht h\xf6ren.\n")
		return nil
	}
	return err
}

// CLeaveChannel sai do canal.
//
// origin: CLeaveChannel @0x080d7830 (receiving.c)
func (m Commands) CLeaveChannel(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CLeaveChannel: Connection ist NULL.\n")
		return nil
	}
	ch, p, err := m.readChannel(c, rb)
	if err != nil || p == nil {
		return err
	}
	m.Chat.LeaveChannel(ch, p.ID, true)
	return nil
}

// CPrivateChannel abre a conversa particular com o personagem.
// QUIRK: o jogador da conexão não é conferido (o original lê do NULL); aqui,
// sem jogador, nada acontece.
//
// origin: CPrivateChannel @0x080d78c0 (receiving.c)
func (m Commands) CPrivateChannel(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CPrivateChannel: Connection ist NULL.\n")
		return nil
	}
	name, err := stream.ReadString(rb, maxName)
	if err != nil || name == "" {
		return err
	}
	id := m.Chat.CharacterID(name)
	if id == 0 {
		m.Env.SendResult(c, resultNoSuchName)
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	if id == p.ID {
		m.Chat.SendMessage(c, messageMode, "You cannot set up a private message channel with yourself.")
		return nil
	}
	m.Chat.SendPrivateChannel(c, m.Chat.CharacterName(name))
	return nil
}

// gamemaster é o começo comum de CProcessRequest e CRemoveRequest: o
// gamemaster da conexão (com o canal dos pedidos), o nome lido e quem fez o
// pedido (nil: não está mais no jogo, já avisado).
func (m Commands) gamemaster(c Conn, rb *stream.ReadBuffer) (gm, q *creature.Creature, err error) {
	gm = m.Env.Player(c)
	if gm == nil || !m.Chat.ChannelAvailable(requestQueue, gm.ID) {
		return nil, nil, nil
	}
	name, err := stream.ReadString(rb, maxName)
	if err != nil || name == "" {
		return nil, nil, err
	}
	code, q := m.Chat.IdentifyPlayer(name, true, true)
	if code != 0 {
		m.finishRequest(c, "Player is not online any more.")
		return nil, nil, nil
	}
	return gm, q, nil
}

// finishRequest avisa o gamemaster e fecha o pedido na lista dele.
// QUIRK: o nome que vai a SendFinishRequest é o texto "Name", não o do
// jogador.
func (m Commands) finishRequest(c Conn, text string) {
	m.Chat.SendMessage(c, messageMode, text)
	m.Chat.SendFinishRequest(c, "Name")
}

// CProcessRequest: o gamemaster atende o pedido do jogador.
//
// origin: CProcessRequest @0x080d7990 (receiving.c)
func (m Commands) CProcessRequest(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CProcessRequest: Connection ist NULL.\n")
		return nil
	}
	gm, q, err := m.gamemaster(c, rb)
	if err != nil || gm == nil {
		return err
	}
	if request, handler := m.Chat.Request(q); request == 0 || handler != 0 {
		m.finishRequest(c, "Request has already been processed.")
		return nil
	}
	m.Chat.SetRequestGamemaster(q, gm.ID)
	m.Chat.DeleteGamemasterRequest(q.Name)
	return nil
}

// CRemoveRequest: o gamemaster fecha o pedido do jogador (o que ninguém
// atende, ou o que ele atende).
//
// origin: CRemoveRequest @0x080d7ac0 (receiving.c)
func (m Commands) CRemoveRequest(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRemoveRequest: Connection ist NULL.\n")
		return nil
	}
	gm, q, err := m.gamemaster(c, rb)
	if err != nil || gm == nil {
		return err
	}
	request, handler := m.Chat.Request(q)
	if request == 0 {
		return nil
	}
	switch {
	case handler == 0:
		m.Chat.DeleteGamemasterRequest(q.Name)
	case handler != gm.ID:
		return nil
	}
	m.Chat.SendCloseRequest(m.Chat.PlayerConnection(q))
	m.Chat.ClearRequest(q)
	return nil
}

// CCancelRequest: o jogador desiste do pedido.
//
// origin: CCancelRequest @0x080d7c00 (receiving.c)
func (m Commands) CCancelRequest(c Conn) {
	if c == nil {
		m.errorf("CCancelRequest: Connection ist NULL.\n")
		return
	}
	p := m.Env.Player(c)
	if p == nil || !m.Chat.ChannelAvailable(requestQueue, p.ID) {
		return
	}
	request, gm := m.Chat.Request(p)
	if request == 0 {
		return
	}
	if gm == 0 {
		m.Chat.DeleteGamemasterRequest(p.Name)
	} else if g := m.Chat.PlayerByID(gm); g != nil {
		m.Chat.SendFinishRequest(m.Chat.PlayerConnection(g), p.Name)
	}
	m.Chat.ClearRequest(p)
}

// COpenChannel cria o canal do próprio jogador.
//
// origin: COpenChannel @0x080da9c0 (receiving.c)
func (m Commands) COpenChannel(c Conn) error {
	if c == nil {
		m.errorf("COpenChannel: Connection ist NULL.\n")
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	err := m.Chat.OpenChannel(p.ID)
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// channelName é o corpo comum de CInviteToChannel e CExcludeFromChannel: o
// nome lido e a ação, com o RESULT ao cliente.
func (m Commands) channelName(c Conn, rb *stream.ReadBuffer, invite bool) error {
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	name, err := stream.ReadString(rb, maxName)
	if err != nil {
		return err
	}
	if invite {
		if name == "" {
			m.Env.Print(cmdLogLevelInvite, "CInviteToChannel: Kein Name angegeben.\n")
			return nil
		}
		err = m.Chat.InviteToChannel(p.ID, name)
	} else {
		err = m.Chat.ExcludeFromChannel(p.ID, name)
	}
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// CInviteToChannel convida o personagem ao canal do jogador.
//
// origin: CInviteToChannel @0x080daa50 (receiving.c)
func (m Commands) CInviteToChannel(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CInviteToChannel: Connection ist NULL.\n")
		return nil
	}
	return m.channelName(c, rb, true)
}

// CExcludeFromChannel tira o personagem do canal do jogador.
//
// origin: CExcludeFromChannel @0x080dab30 (receiving.c)
func (m Commands) CExcludeFromChannel(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CExcludeFromChannel: Connection ist NULL.\n")
		return nil
	}
	return m.channelName(c, rb, false)
}
