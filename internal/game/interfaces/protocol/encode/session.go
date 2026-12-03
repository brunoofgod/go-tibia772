package encode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
)

// A sessão (sending.c, fatia 3a): o resultado das ações, o começo do
// jogo, os direitos de gamemaster, a luz do mundo, o recuo, a roupa e as
// mensagens a todos.

// SessionEnv é o mundo da sessão.
type SessionEnv interface {
	Player(s Sink) *creature.Creature // TConnection::GetPlayer (nil: nenhum)
	CheckRight(id uint32, right int32) bool
	CheckBanishmentRight(id uint32, reason, action int32) bool
	Ambiente() (brightness, color int32) // GetAmbiente
	Beat() int32
	ChannelSubscribed(channel int32, id uint32) bool
	Connections() []Sink // GetFirstConnection/GetNextConnection
	State(s Sink) int32  // TConnection::State
}

// Os direitos (RIGHT do original) que a sessão confere.
const (
	rightPremiumAccount = 0  // PREMIUM_ACCOUNT
	rightIPBanishment   = 6  // IP_BANISHMENT
	rightSendBugreports = 17 // SEND_BUGREPORTS
	firstReasonRight    = 18 // NAME_INSULTING: o motivo 0
	lastReasonRight     = 49 // INVALID_PAYMENT: o motivo 31
	lastBanAction       = 6  // o relatório das falas
	ipBanishmentFlag    = 0x80
)

const (
	gamemasterChannel = 3
	resultMessageMode = 0x17
	broadcastBuffer   = 0x400 - 1 // o buffer de vsnprintf de BroadcastMessage
	firstGameState    = 3         // GAME
	lastGameState     = 6         // DEAD
	maleSex           = 1
)

// resultTexts são as mensagens de SendResult por RESULT+1 (o índice: o
// RESULT -1 não manda nada, o 0 é NOERROR); as que terminam em \n são
// erros, não mensagens; as vazias não mandam nada.
var resultTexts = [...]string{
	1: "SendResult: NOERROR\n", 2: "Sorry, not possible.", 3: "You cannot move this object.",
	4: "You cannot take this object.", 5: "There is not enough room.", 6: "Destination is out of range.",
	7: "SendResult: OUTOFHOME\n", 8: "You cannot throw there.", 9: "This object is too heavy.",
	10: "This is impossible.", 11: "You cannot put more objects in this container.",
	12: "Put this object in your hand.", 13: "Put this object in both hands.",
	14: "You cannot dress this object there.", 15: "Both hands have to be free.",
	16: "Drop the double-handed object first.", 17: "You may only use one weapon.",
	18: "SendResult: NOMATCH\n", 19: "SendResult: NOTCUMULABLE\n", 20: "SendResult: TOOMANYPARTS\n",
	21: "SendResult: EMPTYCONTAINER\n", 22: "SendResult: SPLITOBJECT\n", 23: "The key does not match.",
	24: "First go upstairs.", 25: "First go downstairs.", 26: "A creature with this name does not exist.",
	27: "A player with this name does not exist.", 28: "A player with this name is not online.",
	29: "Playername is ambiguous.", 30: "You cannot use this object.", 31: "You are full.",
	33: "You must learn this spell first.", 34: "Your magic level is too low.",
	35: "A magic item is necessary to cast this spell.", 36: "You do not have enough mana.",
	37: "SendResult: NOSKILL\n", 38: "Target lost.", 40: "You can only use this rune on creatures.",
	41: "SendResult: TOOLONG\n", 44: "You may not attack this person.", 45: "There is no way.",
	46: "An error occured while logging in.", 48: "This action is not permitted in a protection zone.",
	49: "Characters who attacked other players may not enter a protection zone.",
	50: "You are exhausted.", 51: "You are not invited.", 52: "You need a premium account.",
	53: "Sorry, not possible.", 54: "You are already trading. Finish this trade first.",
	55: "This person is already trading.", 56: "You can only trade up to 100 objects at one time.",
	57: "You cannot control more creatures.", 58: "You cannot turn this object.",
	59: "Turn secure mode off if you really want to attack unmarked players.",
	60: "You do not have enough soulpoints.", 61: "Your level is too low.",
}

// snapbackResults são os índices (RESULT+1) que, além da mensagem, recuam o
// jogador (o movimento que não pôde ser feito).
var snapbackResults = map[uint32]bool{49: true, 51: true, 53: true}

// SendResult manda ao jogador a mensagem do RESULT de uma ação (alguns são
// só erros no log, outros nada); os de movimento recusado recuam o
// jogador.
//
// origin: SendResult @0x080cd2c0 (sending.c)
func (e *Encoder) SendResult(s Sink, result int32, env SessionEnv) {
	i := uint32(result + 1)
	if i >= uint32(len(resultTexts)) || resultTexts[i] == "" {
		return
	}
	text := resultTexts[i]
	if text[len(text)-1] == '\n' {
		e.errorf("%s", text)
		return
	}
	e.SendMessage(s, resultMessageMode, text)
	if snapbackResults[i] {
		SendSnapback(s, env)
	}
}

// SendInitGame começa o jogo: o id do jogador, o Beat e se ele pode
// mandar relatórios de erro.
//
// origin: SendInitGame @0x080cd7d0 (sending.c)
func SendInitGame(s Sink, id uint32, env SessionEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0x0a)
	s.Quad(id)
	s.Word(uint16(env.Beat()))
	s.Byte(b01(env.CheckRight(id, rightSendBugreports)))
	s.Finish()
}

// SendRights manda, para cada motivo de punição, as ações que o
// gamemaster pode tomar (um bit por ação, 0x80 com IP_BANISHMENT); quem
// não pode nada fica sem o pacote.
// QUIRK: sem nenhuma ação, o pacote fica começado, sem FinishSendData.
//
// origin: SendRights @0x080cd9e0 (sending.c)
func SendRights(s Sink, env SessionEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0x0b)
	p := env.Player(s)
	sent := false
	for right := int32(firstReasonRight); right <= lastReasonRight; right++ {
		bits := byte(0)
		if env.CheckRight(p.ID, right) {
			for action := int32(0); action <= lastBanAction; action++ {
				if env.CheckBanishmentRight(p.ID, right-firstReasonRight, action) {
					bits |= 1 << action
				}
			}
			if bits != 0 && env.CheckRight(p.ID, rightIPBanishment) {
				bits |= ipBanishmentFlag
			}
		}
		s.Byte(bits)
		if bits != 0 {
			sent = true
		}
	}
	if sent {
		s.Finish()
	}
}

// SendAmbiente manda a luz do mundo.
//
// origin: SendAmbiente @0x080d1fd0 (sending.c)
func SendAmbiente(s Sink, env SessionEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0x82)
	brightness, color := env.Ambiente()
	s.Byte(byte(brightness))
	s.Byte(byte(color))
	s.Finish()
}

// SendSnapback recua o jogador (manda a direção dele).
// QUIRK: sem jogador, o pacote fica começado, sem FinishSendData.
//
// origin: SendSnapback @0x080d41b0 (sending.c)
func SendSnapback(s Sink, env SessionEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0xb5)
	p := env.Player(s)
	if p == nil {
		return
	}
	s.Byte(byte(p.Direction))
	s.Finish()
}

// SendOutfit abre a janela da roupa: a roupa original e as roupas que o
// jogador pode escolher (as de homem ou de mulher; as de premium também
// com PREMIUM_ACCOUNT).
// QUIRK: sem jogador, o pacote fica começado, sem FinishSendData.
//
// origin: SendOutfit @0x080d5ea0 (sending.c)
func SendOutfit(s Sink, env SessionEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0xc8)
	p := env.Player(s)
	if p == nil {
		return
	}
	s.Word(uint16(p.OrgOutfit.ID))
	raw := p.OrgOutfit.Colors // QUIRK: os 4 bytes depois do tipo, cores ou não
	if p.OrgOutfit.ID == 0 {
		raw = [4]byte{byte(p.OrgOutfit.ObjectType), byte(p.OrgOutfit.ObjectType >> 8)}
	}
	s.Text(string(raw[:]))
	first, last := uint16(0x88), uint16(0x8b)
	if p.Sex == maleSex {
		first, last = 0x80, 0x83
	}
	s.Word(first)
	if env.CheckRight(p.ID, rightPremiumAccount) {
		last += 3
	}
	s.Word(last)
	s.Finish()
}

// BroadcastMessage manda a mensagem a todos os que estão no jogo (os
// estados de 3 a 6), cortada em 1.023 bytes.
// QUIRK: o texto é o formato do SendMessage no original (um % nele seria
// interpretado); aqui vai como está.
//
// origin: BroadcastMessage @0x080d6500 (sending.c)
func (e *Encoder) BroadcastMessage(mode int32, text string, env SessionEnv) {
	if len(text) > broadcastBuffer {
		text = text[:broadcastBuffer]
	}
	for _, s := range env.Connections() {
		if st := env.State(s); st >= firstGameState && st <= lastGameState {
			e.SendMessage(s, mode, text)
		}
	}
}

// DeleteGamemasterRequest tira o pedido de name da fila de todos os
// gamemasters no canal deles.
//
// origin: DeleteGamemasterRequest @0x080d6580 (sending.c)
func (e *Encoder) DeleteGamemasterRequest(name *string, env SessionEnv) {
	if name == nil {
		e.errorf("DeleteGamemasterRequest: Name ist NULL.\n")
		return
	}
	for _, s := range env.Connections() {
		if st := env.State(s); st < firstGameState || st > lastGameState {
			continue
		}
		if p := env.Player(s); p != nil && env.ChannelSubscribed(gamemasterChannel, p.ID) {
			SendDeleteRequest(s, *name)
		}
	}
}
