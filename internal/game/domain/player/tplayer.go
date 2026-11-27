package player

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Mais direitos (RIGHT) que o TPlayer confere.
const RightGamemasterOutfit Right = 71 // GAMEMASTER_OUTFIT

// NumOpenContainers são as janelas de container do jogador.
const NumOpenContainers = 16

// Env é o que o TPlayer pede ao resto do jogo: globais, módulos ainda não
// portados e a criatura por baixo dele.
type Env interface {
	Round() uint32        // RoundNr
	Milliseconds() uint32 // ServerMilliseconds
	Now() int64           // time()
	WorldType() int32     // WorldType: 0 normal, 1 sem PvP, 2 PvP sem punição
	CheckRight(id uint32, r Right) bool
	// FindPlayer é o GetPlayer(id) que o TPlayer faz por dentro: o
	// jogador, ou nil; found diz se há uma criatura com o ID.
	FindPlayer(id uint32) (p *Player, found bool)
	IsInvitedToParty(guest, host uint32) bool // operate.c
	IncrementNewbiesOnline()                  // shm.c
	CheckCombatValues(p *Player)              // TCombat::CheckCombatValues da criatura
	BlockLogout(p *Player, delay int32, pz bool)
	StartPosition(newbie bool) world.Point // GetStartPosition (map.c)
	Store() *world.Store
}

// Player é o TPlayer (a parte portada: vocação, magias, quests, roupa,
// janelas, party, fala e os ataques entre jogadores).
//
// origin: TPlayer (crplayer.c), 3.560 bytes
type Player struct {
	Env Env
	Log Log

	// de TCreature
	ID         uint32
	Name       string
	Profession uint8 // com a promoção somada de 10
	Sex        int32 // 1 = masculino
	IsDead     bool
	OrgOutfit  Outfit
	Outfit     Outfit
	Start      world.Point

	Data           *Data // PlayerData
	SpellList      [NumSpells]bool
	QuestValues    [NumQuests]int32
	OpenContainers [NumOpenContainers]world.Object

	AttackedPlayers       []uint32
	Aggressor             bool
	FormerAttackedPlayers []uint32
	FormerAggressor       bool
	FormerLogoutRound     uint32
	PartyLeader           uint32
	PartyLeavingRound     uint32

	TalkBufferFullTime uint32
	MutingEndRound     uint32
	NumberOfMutings    int32
	Addressees         [NumAddresses]uint32
	AddresseesTimes    [NumAddresses]uint32
}

func (p *Player) errorf(format string, args ...any) { p.Log.Error(fmt.Sprintf(format, args...)) }

// ClearProfession tira a vocação (o jogador volta a ser novato).
// origin: TPlayer::ClearProfession @0x080ad6c0 (crplayer.c)
func (p *Player) ClearProfession() {
	if p.Profession == 0 {
		return
	}
	p.Profession = 0
	p.Env.CheckCombatValues(p)
	p.Env.IncrementNewbiesOnline()
}

// RealProfession é a vocação com a promoção.
// origin: TPlayer::GetRealProfession @0x080adb80 (crplayer.c)
func (p *Player) RealProfession() uint8 { return p.Profession }

// EffectiveProfession é a vocação sem a promoção.
// origin: TPlayer::GetEffectiveProfession @0x080adb90 (crplayer.c)
func (p *Player) EffectiveProfession() uint8 {
	if p.Profession > 9 {
		return p.Profession - 10
	}
	return p.Profession
}

// ActiveProfession é a vocação que vale agora: a promoção só com conta
// premium.
// origin: TPlayer::GetActiveProfession @0x080adbb0 (crplayer.c)
func (p *Player) ActiveProfession() uint8 {
	if p.Env.CheckRight(p.ID, RightPremiumAccount) {
		return p.Profession
	}
	return p.EffectiveProfession()
}

// ActivePromotion diz se a promoção vale agora (conta premium e promovido).
// origin: TPlayer::GetActivePromotion @0x080adc00 (crplayer.c)
func (p *Player) ActivePromotion() bool {
	return p.Env.CheckRight(p.ID, RightPremiumAccount) && p.Profession > 9
}

// SpellKnown diz se o jogador conhece a magia.
// origin: TPlayer::SpellKnown @0x080adc50 (crplayer.c)
func (p *Player) SpellKnown(spell int32) bool {
	if uint32(spell) >= NumSpells {
		p.errorf("TPlayer::SpellKnown: Ung\xfcltige Spruchnummer %d.\n", spell)
		return false
	}
	return p.SpellList[spell]
}

// LearnSpell ensina a magia.
// origin: TPlayer::LearnSpell @0x080adc90 (crplayer.c)
func (p *Player) LearnSpell(spell int32) {
	if uint32(spell) >= NumSpells {
		p.errorf("TPlayer::LearnSpell: Ung\xfcltige Spruchnummer %d.\n", spell)
		return
	}
	if p.SpellList[spell] {
		p.errorf("TPlayer::LearnSpell: Der Spieler kennt den Spruch schon.\n")
		return
	}
	p.SpellList[spell] = true
}

// QuestValue é o valor da variável de quest n.
// origin: TPlayer::GetQuestValue @0x080adcd0 (crplayer.c)
func (p *Player) QuestValue(n int32) int32 {
	if uint32(n) >= NumQuests {
		p.errorf("TPlayer::GetQuestValue: Ung\xfcltige Nummer %d.\n", n)
		return 0
	}
	p.Log.Print(3, fmt.Sprintf("Wert der Questvariablen %d von %s: %d.\n", n, p.Name, p.QuestValues[n]))
	return p.QuestValues[n]
}

// SetQuestValue muda a variável de quest n.
// origin: TPlayer::SetQuestValue @0x080add40 (crplayer.c)
func (p *Player) SetQuestValue(n, v int32) {
	if uint32(n) >= NumQuests {
		p.errorf("TPlayer::SetQuestValue: Ung\xfcltige Nummer %d.\n", n)
		return
	}
	p.Log.Print(3, fmt.Sprintf("Neuer Wert f\xfcr Questvariable %d von %s: %d.\n", n, p.Name, v))
	p.QuestValues[n] = v
}

// As roupas de CheckOutfit: a do gamemaster e a primeira de cada sexo, com
// as cores padrão.
const (
	gamemasterOutfit = 75
	firstMaleOutfit  = 128
	lastMaleOutfit   = 134
	firstFemaleOut   = 136
	lastFemaleOut    = 142
)

var defaultOutfitColors = [4]byte{78, 69, 58, 76}

// CheckOutfit corrige a roupa original: a de gamemaster para quem tem o
// direito; senão, uma das do sexo do jogador. Quando corrige, a roupa
// atual vira a original.
// origin: TPlayer::CheckOutfit @0x080addc0 (crplayer.c)
func (p *Player) CheckOutfit() {
	if p.Env.CheckRight(p.ID, RightGamemasterOutfit) {
		if p.OrgOutfit.ID == gamemasterOutfit {
			return
		}
		p.OrgOutfit = Outfit{ID: gamemasterOutfit}
	} else {
		first, last := firstFemaleOut, lastFemaleOut
		if p.Sex == 1 {
			first, last = firstMaleOutfit, lastMaleOutfit
		}
		if p.OrgOutfit.ID >= int32(first) && p.OrgOutfit.ID <= int32(last) {
			return
		}
		p.OrgOutfit = Outfit{ID: int32(first), Colors: defaultOutfitColors}
	}
	p.Outfit = p.OrgOutfit
}

// AttackStimulus é o aviso de que alguém o atacou: não pode sair do jogo
// por 60 s.
// origin: TPlayer::AttackStimulus @0x080ac7e0 (crplayer.c)
func (p *Player) AttackStimulus(attacker uint32) {
	if !p.IsDead {
		p.Env.BlockLogout(p, 60, false)
	}
}

// DamageStimulus é o aviso de um dano: também bloqueia a saída por 60 s.
// origin: TPlayer::DamageStimulus @0x080ac810 (crplayer.c)
func (p *Player) DamageStimulus(attacker uint32, damage, damageType int32) {
	if !p.IsDead {
		p.Env.BlockLogout(p, 60, false)
	}
}

// SetOpenContainer abre (ou fecha, com NONE) a janela win.
// QUIRK: só um CONTAINER vale, não um CHEST; e o erro da janela inválida
// imprime um número que não é o da janela (o que estiver na pilha).
// origin: TPlayer::SetOpenContainer @0x080ac8e0 (crplayer.c)
func (p *Player) SetOpenContainer(win int32, con world.Object) {
	if uint32(win) >= NumOpenContainers {
		p.errorf("TPlayer::SetOpenContainer: Ung\xfcltige Fensternummer %d.\n", win)
		return
	}
	st := p.Env.Store()
	if con != world.None && (!st.Exists(con) || !st.Type(con).HasFlag(item.FlagContainer)) {
		p.errorf("TPlayer::SetOpenContainer: Container existiert nicht.\n")
		return
	}
	p.OpenContainers[win] = con
}

// OpenContainer é o container da janela win.
// QUIRK: como em SetOpenContainer, o erro imprime o que estiver na pilha.
// origin: TPlayer::GetOpenContainer @0x080ac990 (crplayer.c)
func (p *Player) OpenContainer(win int32) world.Object {
	if uint32(win) >= NumOpenContainers {
		p.errorf("TPlayer::GetOpenContainer: Ung\xfcltige Fensternummer %d.\n", win)
		return world.None
	}
	return p.OpenContainers[win]
}

// PartyLeaderOf é o líder da party; quem saiu ainda conta por 5 rodadas com
// former.
// origin: TPlayer::GetPartyLeader @0x080af550 (crplayer.c)
func (p *Player) PartyLeaderOf(former bool) uint32 {
	if p.PartyLeavingRound != 0 && (!former || p.PartyLeavingRound+5 < p.Env.Round()) {
		return 0
	}
	return p.PartyLeader
}

// JoinParty entra na party de leader.
// origin: TPlayer::JoinParty @0x080af590 (crplayer.c)
func (p *Player) JoinParty(leader uint32) {
	p.PartyLeavingRound = 0
	p.PartyLeader = leader
}

// LeaveParty sai da party (o líder fica, para as 5 rodadas seguintes).
// origin: TPlayer::LeaveParty @0x080af5b0 (crplayer.c)
func (p *Player) LeaveParty() { p.PartyLeavingRound = p.Env.Round() }

// PartyMark é o sinal de party que observer vê neste jogador: 4 é o líder
// dele, 3 da mesma party, 2 convidou observer (líder), 1 foi convidado por
// observer (líder), 0 nada.
// origin: TPlayer::GetPartyMark @0x080af5d0 (crplayer.c)
func (p *Player) PartyMark(observer *Player) int32 {
	if observer == nil {
		p.errorf("TPlayer::GetPartyMark: Beobachter existiert nicht.\n")
		return 0
	}
	obsLeader := observer.PartyLeaderOf(false)
	if p.ID == obsLeader {
		return 4
	}
	if mine := p.PartyLeaderOf(false); mine != 0 && mine == obsLeader {
		return 3
	}
	if observer.ID == obsLeader && p.Env.IsInvitedToParty(p.ID, observer.ID) {
		return 2
	}
	if p.ID == p.PartyLeaderOf(false) && p.Env.IsInvitedToParty(observer.ID, p.ID) {
		return 1
	}
	return 0
}

// mute silencia o jogador: cada vez por mais tempo (5·n² rodadas).
func (p *Player) mute() {
	p.NumberOfMutings++
	p.MutingEndRound = p.Env.Round() + uint32(5*p.NumberOfMutings*p.NumberOfMutings)
}

// RecordTalk conta uma fala: cada uma enche 2,5 s do buffer; com mais de
// 7,5 s à frente, o jogador é silenciado.
// origin: TPlayer::RecordTalk @0x080af6e0 (crplayer.c)
func (p *Player) RecordTalk() {
	now := p.Env.Milliseconds()
	switch {
	case now >= p.TalkBufferFullTime:
		p.TalkBufferFullTime = now + 2500
	case now >= p.TalkBufferFullTime-7500:
		p.TalkBufferFullTime += 2500
	default:
		p.mute()
	}
}

// RecordMessage conta uma mensagem privada para addressee: cabem 20
// destinatários nos últimos 600 s; com a lista cheia, o jogador é
// silenciado.
// origin: TPlayer::RecordMessage @0x080af740 (crplayer.c)
func (p *Player) RecordMessage(addressee uint32) {
	round := p.Env.Round()
	limit := round - 600
	free := -1
	for i, a := range p.Addressees {
		if a == addressee {
			p.AddresseesTimes[i] = round
			return
		}
		if a == 0 || p.AddresseesTimes[i] < limit {
			free = i
		}
	}
	if free < 0 {
		p.mute()
		return
	}
	p.Addressees[free] = addressee
	p.AddresseesTimes[free] = round
}

// CheckForMuting são as rodadas de silêncio que faltam.
// origin: TPlayer::CheckForMuting @0x080af7d0 (crplayer.c)
func (p *Player) CheckForMuting() uint32 {
	if round := p.Env.Round(); p.MutingEndRound > round {
		return p.MutingEndRound - round
	}
	return 0
}

// formerValid diz se os ataques de antes do último logout ainda contam (5
// rodadas).
func (p *Player) formerValid() bool { return p.Env.Round() <= p.FormerLogoutRound+5 }

// IsAttacker diz se o jogador atacou victim (com former, também antes do
// último logout).
// origin: TPlayer::IsAttacker @0x080ae990 (crplayer.c)
func (p *Player) IsAttacker(victim uint32, former bool) bool {
	for _, a := range p.AttackedPlayers {
		if a == victim {
			return true
		}
	}
	if former && p.formerValid() {
		for _, a := range p.FormerAttackedPlayers {
			if a == victim {
				return true
			}
		}
	}
	return false
}

// IsAggressor diz se o jogador começou uma briga.
// origin: TPlayer::IsAggressor @0x080aea50 (crplayer.c)
func (p *Player) IsAggressor(former bool) bool {
	return p.Aggressor || (former && p.formerValid() && p.FormerAggressor)
}

// IsAttackJustified diz se atacar victim não conta como injustificado: num
// mundo sem punição, contra um assassino ou um agressor, contra alguém da
// mesma party ou contra quem o atacou.
// origin: TPlayer::IsAttackJustified @0x080aeaa0 (crplayer.c)
func (p *Player) IsAttackJustified(victim uint32) bool {
	v, found := p.Env.FindPlayer(victim)
	if found && v == nil {
		p.errorf("GetPlayer: Kreatur ist kein Spieler.\n")
	}
	if v == nil {
		p.errorf("TPlayer::IsAttackJustified: Opfer existiert nicht.\n")
		return true
	}
	if p.Env.WorldType() == 2 || v.Data.PlayerkillerEnd != 0 || v.IsAggressor(true) {
		return true
	}
	if mine := p.PartyLeaderOf(true); mine != 0 && mine == v.PartyLeaderOf(true) {
		return true
	}
	return v.IsAttacker(p.ID, true)
}

// PlayerkillingMark é a caveira que observer vê neste jogador (num mundo
// normal): 4 assassino, 3 agressor, 2 da mesma party, 1 atacou observer,
// 0 nada.
// origin: TPlayer::GetPlayerkillingMark @0x080af470 (crplayer.c)
func (p *Player) PlayerkillingMark(observer *Player) int32 {
	if p.Env.WorldType() != 0 {
		return 0
	}
	if observer == nil {
		p.errorf("TPlayer::GetPlayerkillingMark: Beobachter existiert nicht.\n")
		return 0
	}
	if p.Data.PlayerkillerEnd != 0 {
		return 4
	}
	if p.Aggressor {
		return 3
	}
	if mine := p.PartyLeaderOf(false); mine != 0 && mine == observer.PartyLeaderOf(false) {
		return 2
	}
	if p.IsAttacker(observer.ID, false) {
		return 1
	}
	return 0
}

// CheckPlayerkilling conta as mortes injustificadas do último dia, semana
// e mês: 2 dá banimento (mais de 5, 9 ou 19), 1 a caveira vermelha (mais
// de 2, 4 ou 9), 0 nada.
// origin: TPlayer::CheckPlayerkilling @0x080af030 (crplayer.c)
func (p *Player) CheckPlayerkilling() int32 {
	now := int32(p.Env.Now())
	day, week, month := now-86400, now-7*86400, now-30*86400
	var d, w, m int32
	for _, t := range p.Data.MurderTimestamps {
		if t == 0 {
			continue
		}
		if t > day {
			d++
		}
		if t > week {
			w++
		}
		if t > month {
			m++
		}
	}
	switch {
	case d > 5 || w > 9 || m > 19:
		return 2
	case d > 2 || w > 4 || m > 9:
		return 1
	}
	return 0
}

// StartCoordinates põe o ponto de partida no de novato.
// origin: TPlayer::StartCoordinates @0x080abfd0 (crplayer.c)
func (p *Player) StartCoordinates() { p.Start = p.Env.StartPosition(true) }
