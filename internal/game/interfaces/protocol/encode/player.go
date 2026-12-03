package encode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// Os dados do jogador, as habilidades e os canais (sending.c, fatia 3b).

// SkillView é um TSkill do jogador.
type SkillView interface {
	Get() int32
	GetProgress() int32
	Max() int32 // TSkill::Max
	Exp() int32 // TSkill::Exp
}

// PlayerEnv é o mundo dos dados do jogador e dos canais.
type PlayerEnv interface {
	Player(s Sink) *creature.Creature // TConnection::GetPlayer (nil: nenhum)
	CheckRight(id uint32, right int32) bool
	InventoryWeight(id uint32) int32
	Skill(p *creature.Creature, nr int32) SkillView // nil: a habilidade não existe
	MayOpenChannel(id uint32) bool
	NumberOfChannels() int32
	ChannelAvailable(channel int32, id uint32) bool
	ChannelName(channel int32, id uint32) (string, bool) // false: NULL
}

const (
	rightZeroCapacity  = 66 // ZERO_CAPACITY
	privateChannelID   = 0xffff
	privateChannelName = "Private Chat Channel"
	requestQueue       = 3 // o canal dos pedidos aos gamemasters
)

// skillOrder são as habilidades de SendPlayerSkills, na ordem do pacote.
var skillOrder = [...]int32{skill.NrFist, skill.NrClub, skill.NrSword, skill.NrAxe, skill.NrDistance,
	skill.NrShielding, skill.NrFishing}

// skillValues lê a habilidade (a que não existe vale 0).
func skillValues(env PlayerEnv, p *creature.Creature, nr int32) (get, progress, max, exp int32) {
	s := env.Skill(p, nr)
	if s == nil {
		return 0, 0, 0, 0
	}
	return s.Get(), s.GetProgress(), s.Max(), s.Exp()
}

// SendPlayerData manda o estado do jogador: a vida, a capacidade (sem
// ZERO_CAPACITY), a experiência, o nível, a mana, o nível mágico e a alma.
// QUIRK: sem jogador, o pacote fica começado, sem FinishSendData.
//
// origin: SendPlayerData @0x080d2cd0 (sending.c)
func (e *Encoder) SendPlayerData(s Sink, env PlayerEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0xa0)
	p := env.Player(s)
	if p == nil {
		e.errorf("SendStatus: Zu dieser Verbindung geh\xf6rt kein Spieler.\n")
		return
	}
	hp, _, hpMax, _ := skillValues(env, p, skill.NrHitpoints)
	s.Word(uint16(hp))
	s.Word(uint16(hpMax))
	capacity := int32(0)
	if carry := env.Skill(p, skill.NrCarry); carry != nil {
		capacity = carry.Get()*100 - env.InventoryWeight(p.ID)
	}
	capacity = max(capacity, 0)
	if env.CheckRight(p.ID, rightZeroCapacity) {
		capacity = 0
	}
	s.Word(uint16(capacity / 100))
	level, levelProgress, _, exp := skillValues(env, p, skill.NrLevel)
	s.Quad(uint32(exp))
	s.Word(uint16(level))
	s.Byte(byte(levelProgress))
	mana, _, manaMax, _ := skillValues(env, p, skill.NrMana)
	s.Word(uint16(mana))
	s.Word(uint16(manaMax))
	magic, magicProgress, _, _ := skillValues(env, p, skill.NrMagicLevel)
	s.Byte(byte(magic))
	s.Byte(byte(magicProgress))
	soul, _, _, _ := skillValues(env, p, skill.NrSoulpoints)
	s.Byte(byte(soul))
	s.Finish()
}

// SendPlayerSkills manda as habilidades de luta e a pesca: o valor e o
// progresso de cada uma.
// QUIRK: sem jogador, o pacote fica começado, sem FinishSendData.
//
// origin: SendPlayerSkills @0x080d3630 (sending.c)
func (e *Encoder) SendPlayerSkills(s Sink, env PlayerEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0xa1)
	p := env.Player(s)
	if p == nil {
		e.errorf("SendInventory: Zu dieser Verbindung geh\xf6rt kein Spieler.\n")
		return
	}
	for _, nr := range skillOrder {
		get, progress, _, _ := skillValues(env, p, nr)
		s.Byte(byte(get))
		s.Byte(byte(progress))
	}
	s.Finish()
}

// channelName escreve o nome do canal (o NULL é o erro de SendString).
func (e *Encoder) channelName(s Sink, channel int32, id uint32, env PlayerEnv) {
	if name, ok := env.ChannelName(channel, id); ok {
		sendString(s, name)
	} else {
		e.errorf("SendString: String ist NULL.\n")
	}
}

// SendChannels manda a lista dos canais que o jogador pode abrir: o canal
// privado (com MayOpenChannel) e os disponíveis, com o número e o nome.
// QUIRK: sem jogador, o pacote fica começado, sem FinishSendData.
//
// origin: SendChannels @0x080d5000 (sending.c)
func (e *Encoder) SendChannels(s Sink, env PlayerEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0xab)
	p := env.Player(s)
	if p == nil {
		return
	}
	private := env.MayOpenChannel(p.ID)
	n := env.NumberOfChannels()
	available := make([]bool, max(n, 0))
	count := 0
	for ch := range available {
		if available[ch] = env.ChannelAvailable(int32(ch), p.ID); available[ch] {
			count++
		}
	}
	if private {
		count++
	}
	s.Byte(byte(count))
	if private {
		s.Word(privateChannelID)
		sendString(s, privateChannelName)
	}
	for ch, ok := range available {
		if ok {
			s.Word(uint16(ch))
			e.channelName(s, int32(ch), p.ID, env)
		}
	}
	s.Finish()
}

// openChannel é o corpo comum de SendOpenChannel e SendOpenOwnChannel: o
// número e o nome do canal.
func (e *Encoder) openChannel(s Sink, op byte, fn string, channel int32, env PlayerEnv) {
	s.Byte(op)
	p := env.Player(s)
	if p == nil {
		return
	}
	if channel < 0 || channel >= env.NumberOfChannels() {
		e.errorf("%s: Ung\xfcltiger Kanal %d.\n", fn, channel)
		return
	}
	s.Word(uint16(channel))
	e.channelName(s, channel, p.ID, env)
	s.Finish()
}

// SendOpenChannel abre o canal no cliente (não o dos pedidos).
// QUIRK: sem jogador, com o canal inválido ou com o dos pedidos, o pacote
// fica começado, sem FinishSendData.
//
// origin: SendOpenChannel @0x080d5410 (sending.c)
func (e *Encoder) SendOpenChannel(s Sink, channel int32, env PlayerEnv) {
	if !s.Begin() {
		return
	}
	if channel == requestQueue {
		e.errorf("SendOpenChannel: Kanal ist GM-Request-Queue.\n")
		return
	}
	e.openChannel(s, 0xac, "SendOpenChannel", channel, env)
}

// SendOpenOwnChannel abre no cliente o canal que o jogador criou.
// QUIRK: sem jogador ou com o canal inválido, o pacote fica começado, sem
// FinishSendData.
//
// origin: SendOpenOwnChannel @0x080d5b90 (sending.c)
func (e *Encoder) SendOpenOwnChannel(s Sink, channel int32, env PlayerEnv) {
	if !s.Begin() {
		return
	}
	e.openChannel(s, 0xb2, "SendOpenOwnChannel", channel, env)
}
