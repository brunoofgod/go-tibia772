package chat

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Falar (operate.c): os modos de fala, a conferência do silêncio e das
// magias, e a entrega aos que ouvem (em volta, num canal, a um jogador ou a
// todos), com o registro das falas.

// Os modos de fala.
const (
	ModeSay            = 1
	ModeWhisper        = 2
	ModeYell           = 3
	ModePrivate        = 4
	ModeChannel        = 5
	ModeRuleViolation  = 6 // não é falado aqui
	ModeGamemasterPriv = 7
	ModeToGamemaster   = 8
	ModeBroadcast      = 9
	ModeChannelHigh    = 10
	ModePrivateRed     = 11
	ModeChannelOrange  = 12
	ModeAnonymous      = 13
	ModeChannelAnon    = 14
	ModePrivateNote    = 15
	ModeMonsterSay     = 16
	ModeMonsterYell    = 17
)

const (
	talkMaxLength = 255
	rightNoMuting = 11 // quem não é silenciado pelo excesso de falas
	rightListen   = 13 // as falas que ele ouve ficam registradas
	tradeChannel  = 5
	messageMode   = 0x17
	broadcastMode = 0x12
)

// TalkSender são os envios de fala (sending.c).
type TalkSender interface {
	SendMessage(conn any, mode int32, text string)
	// SendTalk é a fala sem lugar (a um jogador, a todos).
	SendTalk(conn any, statement uint32, name string, mode int32, text string, data int32)
	// SendTalkChannel é a fala num canal.
	SendTalkChannel(conn any, statement uint32, name string, mode, channel int32, text string)
	// SendTalkAt é a fala de um lugar.
	SendTalkAt(conn any, statement uint32, name string, mode, x, y, z int32, text string)
}

// Talker fala: os canais, o registro das falas, as criaturas e as portas
// para o resto (as conexões, a magia, o estímulo das criaturas).
type Talker struct {
	Channels   *Channels
	Statements *Communication
	Registry   *creature.Registry
	// Coordinates é GetObjectCoordinates (map.c).
	Coordinates func(obj world.Object) (x, y, z int32)
	// PlayerOf é o TPlayer de uma criatura que é jogador.
	PlayerOf func(c *creature.Creature) *player.Player
	Send     TalkSender
	// CheckForSpell (magic.c): 0, nenhuma; 1 e 5, a fala acabou; negativo,
	// erro; outro, a fala vira ModeSay.
	CheckForSpell func(cr uint32, text string) int32
	Round         func() uint32 // RoundNr
	// Connections são as conexões (GetFirstConnection/GetNextConnection),
	// com o estado, o jogador e a posição de cada uma.
	Connections  func() []any
	ConnState    func(conn any) int32
	ConnPlayer   func(conn any) *player.Player
	ConnPosition func(conn any) (x, y, z int32)
	// TalkStimulus é o estímulo virtual da criatura que ouve (o slot 6 da
	// vtable).
	TalkStimulus func(c *creature.Creature, speaker uint32, text string)
}

func (m *Talker) errorf(format string, args ...any) {
	m.Channels.Log.Error(fmt.Sprintf(format, args...))
}

// plural é o "s" dos segundos.
func plural(n int32) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// strtol é o strtol(s, NULL, 10) da glibc (o long de 32 bits satura).
func strtol(s string) int32 {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] >= '\t' && s[i] <= '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var v int64
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		if v <= 1<<32 {
			v = v*10 + int64(s[i]-'0')
		}
	}
	if neg {
		v = -v
	}
	return int32(max(-1<<31, min(1<<31-1, v)))
}

// Talk faz a criatura cr falar text no modo mode (addressee é o
// destinatário ou o canal; check confere o silêncio).
// origin: Talk @0x08095fe0 (operate.c)
func (m *Talker) Talk(cr uint32, mode int32, addressee, txt *string, check bool) result.Result {
	c := m.Registry.Get(cr)
	if c == nil {
		m.errorf("Talk: \xdcbergebene Kreatur %d existiert nicht.\n", cr)
		return result.Error
	}
	x, y, z := m.Coordinates(c.Object)
	name := c.Name
	if txt == nil {
		m.errorf("Talk: Text ist NULL (Sprecher: %s, Modus: %d).\n", name, mode)
		return result.Error
	}
	s := *txt
	if len(s) > talkMaxLength {
		m.errorf("Talk: Text ist zu lang (Sprecher: %s, L\xe4nge: %d).\n", name, len(s))
		return result.Error
	}
	channel := int32(0)
	if mode == ModeChannel || mode == ModeChannelHigh || mode == ModeChannelOrange || mode == ModeChannelAnon {
		if addressee != nil {
			channel = strtol(*addressee)
		}
		if channel < 0 || channel >= m.Channels.Number() {
			m.errorf("Talk: Ung\xfcltiger Kanal %d.\n", channel)
			return result.NoError
		}
	}
	m.Channels.Log.Print(2, fmt.Sprintf("%s: \"%s\"\n", name, s))
	if c.Type == creature.TypePlayer {
		p := m.PlayerOf(c)
		muted := func() bool {
			return mode >= 1 && mode <= 4 || (mode == ModeChannel || mode == ModeChannelOrange) && channel >= 1 && channel <= 7
		}
		var mutedFor int32
		if check {
			mutedFor = int32(p.CheckForMuting())
			if mutedFor > 0 && muted() {
				m.Send.SendMessage(m.Channels.Conn(p), messageMode,
					fmt.Sprintf("You are still muted for %d second%s.", mutedFor, plural(mutedFor)))
				return result.NoError
			}
		}
		spell := int32(0)
		if mutedFor == 0 {
			spell = m.CheckForSpell(cr, s)
			if spell == 1 || spell == 5 || spell < 0 {
				return result.NoError
			}
			if spell != 0 {
				mode = ModeSay
			}
		}
		if mode == ModeYell {
			round := m.Round()
			if round < c.EarliestYellRound {
				return result.Exhausted
			}
			c.EarliestYellRound = round + 30
			s = text.UpperString(s)
		}
		if mode == ModeChannel && channel == tradeChannel {
			round := m.Round()
			if round < c.EarliestTradeChannelRound {
				m.Send.SendMessage(m.Channels.Conn(p), messageMode, "You may only place one offer in two minutes.")
				return result.NoError
			}
			c.EarliestTradeChannelRound = round + 120
		}
		if check && spell == 0 && muted() {
			if !m.Channels.CheckRight(cr, rightNoMuting) {
				mutedFor = p.RecordTalk()
			}
			if mutedFor > 0 {
				m.Send.SendMessage(m.Channels.Conn(p), messageMode,
					fmt.Sprintf("You are muted for %d second%s.", mutedFor, plural(mutedFor)))
				return result.NoError
			}
		}
	}
	switch mode {
	case ModePrivate, ModeGamemasterPriv, ModeToGamemaster, ModePrivateRed, ModePrivateNote:
		return m.private(c, mode, addressee, s)
	case ModeSay, ModeWhisper, ModeYell, ModeMonsterSay, ModeMonsterYell:
		m.around(c, mode, x, y, z, s)
	case ModeBroadcast:
		m.broadcast(c, s)
	case ModeAnonymous:
		// QUIRK: o texto é o formato do SendMessage no original (um % nele
		// seria interpretado); aqui vai como está.
		for _, conn := range m.Connections() {
			if st := m.ConnState(conn); st >= 3 && st <= 6 {
				m.Send.SendMessage(conn, broadcastMode, s)
			}
		}
	case ModeChannel, ModeChannelHigh, ModeChannelOrange:
		m.channel(c, mode, channel, s, m.Statements.LogStatement(c.ID, mode, channel, &s))
	case ModeChannelAnon:
		m.channel(c, mode, channel, s, 0)
	default:
		m.errorf("Talk: Ung\xfcltiger Sprechmodus %s.\n", string([]byte{byte(mode)})) // o %c do original: o byte cru
	}
	if mode == ModeSay && c.Type == creature.TypePlayer {
		f := m.Registry.FindNear(3, 3, cr, creature.FindNPCs)
		for id := f.Next(); id != 0; id = f.Next() {
			q := m.Registry.Get(id)
			if q == nil {
				m.errorf("Talk: Kreatur existiert nicht.\n")
				continue
			}
			if q.Position.Z == z {
				m.TalkStimulus(q, cr, s)
			}
		}
	}
	return result.NoError
}

// private entrega a um jogador pelo nome.
//
// Não reproduzido: um falante que não é jogador (o original chama os
// métodos do TPlayer sobre ele); aqui ele não conta as mensagens nem é
// ouvinte.
func (m *Talker) private(c *creature.Creature, mode int32, addressee *string, s string) result.Result {
	if addressee == nil {
		m.errorf("Talk: Adressat f\xfcr Botschaft nicht angegeben.\n")
		return result.Error
	}
	name := *addressee
	code, q := m.Channels.Identify(&name, false, !m.Channels.CheckRight(c.ID, rightReadGamemaster))
	switch {
	case code == -1:
		return result.PlayerNotOnline
	case code == -2:
		return result.NameAmbiguous
	case code != 0:
		m.errorf("Talk: Ung\xfcltiger R\xfcckgabewert von IdentifyPlayer.\n")
		return result.Error
	}
	if p := m.PlayerOf(c); mode == ModePrivate && p != nil {
		if mutedFor := p.RecordMessage(q.ID); mutedFor > 0 {
			m.Send.SendMessage(m.Channels.Conn(p), messageMode,
				fmt.Sprintf("You have addressed too many players. You are muted for %d second%s.", mutedFor, plural(mutedFor)))
			return result.NoError
		}
	}
	if mode == ModePrivateNote {
		m.Send.SendMessage(m.Channels.Conn(q), broadcastMode, s)
	} else {
		stmt := m.Statements.LogStatement(c.ID, mode, 0, &s)
		if stmt != 0 {
			m.Statements.LogListener(stmt, m.PlayerOf(c))
		}
		arg := m.Statements.LogListener(stmt, q)
		sender := c.Name
		if mode == ModeGamemasterPriv {
			sender = "Gamemaster"
		}
		m.Send.SendTalk(m.Channels.Conn(q), arg, sender, mode, s, 0)
	}
	if c.Type == creature.TypePlayer {
		to := q.Name
		if mode == ModeToGamemaster {
			to = "Gamemaster"
		}
		m.Send.SendMessage(m.Channels.Conn(m.PlayerOf(c)), messageMode, fmt.Sprintf("Message sent to %s.", to))
	}
	return result.NoError
}

func absInt(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// around entrega aos jogadores em volta, pelo alcance do modo.
func (m *Talker) around(c *creature.Creature, mode, x, y, z int32, s string) {
	stmt := uint32(0)
	if c.Type == creature.TypePlayer {
		stmt = m.Statements.LogStatement(c.ID, mode, 0, &s)
	}
	r := int32(7)
	if mode == ModeYell || mode == ModeMonsterYell {
		r = 30
	}
	f := m.Registry.FindAround(r, r, x, y, creature.FindPlayers)
	for id := f.Next(); id != 0; id = f.Next() {
		p := m.Channels.Player(id)
		if p == nil {
			continue
		}
		conn := m.Channels.Conn(p)
		if conn == nil {
			continue
		}
		px, py, pz := m.ConnPosition(conn)
		dx, dy, dz := absInt(x-px), absInt(y-py), absInt(z-pz)
		switch mode {
		case ModeWhisper:
			if dz != 0 || dx > 7 || dy > 5 {
				continue
			}
			if dx > 1 || dy > 1 {
				m.Send.SendTalkAt(conn, 0, c.Name, mode, x, y, z, "pspsps")
				continue
			}
		case ModeSay, ModeMonsterSay:
			if dz != 0 || dx > 7 || dy > 5 {
				continue
			}
		case ModeYell, ModeMonsterYell:
			if dx > 30 || dy > 30 {
				continue
			}
			if dz != 0 && (z > 7 || pz > 7) {
				continue
			}
		}
		arg := m.Statements.LogListener(stmt, p)
		m.Send.SendTalkAt(conn, arg, c.Name, mode, x, y, z, s)
	}
}

// broadcast entrega a todos os que estão no jogo.
func (m *Talker) broadcast(c *creature.Creature, s string) {
	stmt := m.Statements.LogStatement(c.ID, ModeBroadcast, 0, &s)
	for _, conn := range m.Connections() {
		if st := m.ConnState(conn); st < 3 || st > 6 {
			continue
		}
		p := m.ConnPlayer(conn) // chamado sempre, como no original
		arg := uint32(0)
		if stmt != 0 && p != nil {
			arg = m.Statements.LogListener(stmt, p)
		}
		m.Send.SendTalk(conn, arg, c.Name, ModeBroadcast, s, 0)
	}
}

// channel entrega aos inscritos do canal (o da guilda, só aos da mesma
// guilda).
func (m *Talker) channel(c *creature.Creature, mode, ch int32, s string, stmt uint32) {
	ms := m.Channels
	for id := ms.FirstSubscriber(ch); id != 0; id = ms.NextSubscriber() {
		p := ms.Player(id)
		if p == nil {
			continue
		}
		if ch == channelGuild && (c.Type != creature.TypePlayer || p.Guild != m.PlayerOf(c).Guild) {
			continue
		}
		if stmt != 0 {
			m.Statements.LogListener(stmt, p)
		}
		arg := uint32(0)
		if ch >= 4 && ch <= 7 || ch == channelTutor || ms.CheckRight(p.ID, rightListen) {
			arg = stmt
		}
		m.Send.SendTalkChannel(ms.Conn(p), arg, c.Name, mode, ch, s)
	}
}
