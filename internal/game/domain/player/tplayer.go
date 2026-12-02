package player

import (
	"fmt"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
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
	DecrementNewbiesOnline()                // shm.c
	SendPlayerState(p *Player, state uint8) // sending.c
	SendPlayerData(p *Player)               // sending.c
	SendPlayerSkills(p *Player)             // sending.c
	SendMessage(p *Player, mode int, text string)
	AnnounceChanged(id uint32, kind int) // AnnounceChangedCreature (crmain.c)
	// O que os skills de veneno, fogo, energia e ilusão pedem à criatura
	// (ver skill.Owner).
	Damage(p *Player, damageType, amount int32)
	OnAvoidField(p *Player, damageType int32) bool
	NotifyAllCreatures(p *Player, kind int)

	// IdentifyPlayer é o IdentifyPlayer(name, true, true) da lista de
	// jogadores: 0 e o jogador, ou outro resultado.
	IdentifyPlayer(name string) (code int, p *Player)
	Index() *Index      // PlayerIndex
	Players() []*Player // PlayerList (uma entrada pode ser nil)
	// KnownCreature é TConnection::KnownCreature(id, false) da conexão de
	// p: 1 se o cliente já conhece a criatura.
	KnownCreature(p *Player, id uint32) int32
	SendCreatureSkull(p *Player, id uint32)
	SendBuddyData(p *Player, id uint32, name string, online bool)
	SendResult(p *Player, result int32)
	SendCloseContainer(p *Player, window int32)
	AddBuddyOrder(p *Player, id uint32)    // writer.c
	RemoveBuddyOrder(p *Player, id uint32) // writer.c
	// PunishmentOrder é a punição automática (writer.c), sem gamemaster.
	PunishmentOrder(name, ip string, reason, action int32, comment string)

	// Objects responde sobre os objetos e o corpo das criaturas (info.c).
	Objects() *objectinfo.Info
	// Create cria um objeto do tipo t em con (operate.c): o objeto, ou o
	// RESULT que o original lança.
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	// Move é o Move(cr, obj, dest, count, true, ignore) de operate.c.
	Move(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result
	// CheckInventoryPlace confere se um objeto do tipo t cabe em con
	// (operate.c), sem contar ignore.
	CheckInventoryPlace(t item.ObjectType, con, ignore world.Object) result.Result
	UseObjects(cr uint32, a, b world.Object) result.Result // moveuse.c
	SendSetInventory(p *Player, pos int32, obj world.Object)
	SendCloseTrade(p *Player)

	// A lista de jogadores e as contagens (shm.c).
	PlayerList() *[]*Player // PlayerList, até FirstFreePlayer
	PlayerMutex() Locker    // PlayerMutex
	SetInCrList(p *Player)  // TCreature::SetInCrList (crmain.c)
	// NotifyBuddies é o NotifyBuddies(id, name, online) da lista.
	NotifyBuddies(id uint32, name string, online bool)
	IncrementPlayersOnline()
	DecrementPlayersOnline()
	// Os pedidos aos gamemasters (crplayer.c e communication.c).
	SendFinishRequest(gm *Player, name string)
	DeleteGamemasterRequest(name string)
	CloseProcessedRequests(gm uint32)
	// A lista de tarefas e o combate da criatura (crmain.c, crcombat.c):
	// os que lançam devolvem o RESULT.
	ToDoAttack(p *Player) result.Result
	ToDoStart(p *Player) result.Result
	ToDoClear(p *Player)
	ToDoWait(p *Player, ms int32)
	StopAttack(p *Player) // TCombat::StopAttack(0)
	DistributeExperience(p *Player, exp int32)
	CreatureDeath(p *Player) // TCreature::Death
	// IsInvited diz se p é convidado da casa desde since (houses.c).
	IsInvited(house uint16, p *Player, since int32) bool
	// A conexão nova já associada a p (TakeOver): EnterGame e o IP dela.
	EnterGame(p *Player)
	IPAddress(p *Player) string
	ConnectionDie(p *Player) // TConnection::Die
	Pool() *Pool             // PlayerDataPool
	LeaveAllChannels(id uint32)
	SendInitGame(p *Player)
	SendRights(p *Player)
	SendFullScreen(p *Player)
	SendBodyInventory(p *Player)
	SendAmbiente(p *Player)

	// O login e o logout (o construtor e o destrutor).
	Races() skill.Races                            // RaceData (crmain.c), para LoadData
	SendMails(d *Data)                             // mail.c
	SetID(p *Player, id uint32)                    // TCreature::SetID (crmain.c)
	ExitPosition(house uint16) (world.Point, bool) // GetExitPosition (houses.c)
	// SetOnMap põe a criatura no mapa (cract.c): o RESULT que o original
	// lança, ou NOERROR.
	SetOnMap(p *Player) result.Result
	GraphicalEffect(obj world.Object, effect int32)  // GraphicalEffect(Object, int)
	GraphicalEffectAt(pos world.Point, effect int32) // GraphicalEffect(x, y, z, int)
	NotifyChangeInventory(p *Player)                 // TCreature::NotifyChangeInventory (cract.c)
	SendOutfit(p *Player)                            // sending.c
	// LocalTime é o localtime() do servidor, para o strftime do original.
	LocalTime(t int64) time.Time
	LogoutOrder(p *Player)     // writer.c
	LeaveParty(id uint32)      // LeaveParty(id, true)
	DestroyCreature(p *Player) // TCreature::~TCreature (crmain.c)
}

// Player é o TPlayer (a parte portada: vocação, magias, quests, roupa,
// janelas, party, fala e os ataques entre jogadores).
//
// origin: TPlayer (crplayer.c), 3.560 bytes
type Player struct {
	creature.Creature // TCreature
	Env               Env
	Log               Log

	IPAddress string
	Guild     string
	Rank      string
	Title     string
	Rights    [NumRights]byte

	Request                     uint32 // o pedido a um gamemaster (0: nenhum)
	RequestTimestamp            uint32
	RequestProcessingGamemaster uint32

	OldState int32 // o último estado mandado ao cliente

	AccountID       uint32
	Depot           world.Object  // o depot aberto (NONE: nenhum)
	DepotNr         int32         // o número do depot aberto
	DepotSpace      int32         // o espaço livre no depot aberto
	ConstructError  result.Result // o RESULT que o construtor pegou (NOERROR: entrou)
	TutorActivities int32

	Data           *Data // PlayerData
	SpellList      [NumSpells]bool
	QuestValues    [NumQuests]int32
	OpenContainers [NumOpenContainers]world.Object

	TradeObject   world.Object // o que o jogador oferece (NONE: sem troca)
	TradePartner  uint32
	TradeAccepted bool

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

// mute silencia o jogador: cada vez por mais tempo (5·n² rodadas), que
// devolve.
func (p *Player) mute() int32 {
	p.NumberOfMutings++
	d := 5 * p.NumberOfMutings * p.NumberOfMutings
	p.MutingEndRound = p.Env.Round() + uint32(d)
	return int32(d)
}

// RecordTalk conta uma fala: cada uma enche 2,5 s do buffer; com mais de
// 7,5 s à frente, o jogador é silenciado. Devolve as rodadas do silêncio
// novo (0 sem ele).
// origin: TPlayer::RecordTalk @0x080af6e0 (crplayer.c)
func (p *Player) RecordTalk() int32 {
	now := p.Env.Milliseconds()
	switch {
	case now >= p.TalkBufferFullTime:
		p.TalkBufferFullTime = now + 2500
	case now >= p.TalkBufferFullTime-7500:
		p.TalkBufferFullTime += 2500
	default:
		return p.mute()
	}
	return 0
}

// RecordMessage conta uma mensagem privada para addressee: cabem 20
// destinatários nos últimos 600 s; com a lista cheia, o jogador é
// silenciado. Devolve as rodadas do silêncio novo (0 sem ele).
// origin: TPlayer::RecordMessage @0x080af740 (crplayer.c)
func (p *Player) RecordMessage(addressee uint32) int32 {
	round := p.Env.Round()
	limit := round - 600
	free := -1
	for i, a := range p.Addressees {
		if a == addressee {
			p.AddresseesTimes[i] = round
			return 0
		}
		if a == 0 || p.AddresseesTimes[i] < limit {
			free = i
		}
	}
	if free < 0 {
		return p.mute()
	}
	p.Addressees[free] = addressee
	p.AddresseesTimes[free] = round
	return 0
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

// Owner é o jogador como dono dos skills (o Master de TSkill).
func (p *Player) Owner() skill.Owner { return skillOwner{p} }

// skillOwner é o Player visto pelos skills (os métodos têm os nomes do
// TCreature, que colidiriam com os campos).
type skillOwner struct{ p *Player }

func (o skillOwner) Skills() *skill.Base                { return o.p.Skills }
func (o skillOwner) IsPlayer() bool                     { return true }
func (o skillOwner) Name() string                       { return o.p.Name }
func (o skillOwner) CheckState()                        { o.p.CheckState() }
func (o skillOwner) SendPlayerData()                    { o.p.Env.SendPlayerData(o.p) }
func (o skillOwner) SendPlayerSkills()                  { o.p.Env.SendPlayerSkills(o.p) }
func (o skillOwner) SendMessage(mode int, text string)  { o.p.Env.SendMessage(o.p, mode, text) }
func (o skillOwner) AnnounceChanged(kind int)           { o.p.Env.AnnounceChanged(o.p.ID, kind) }
func (o skillOwner) CheckCombatValues()                 { o.p.Env.CheckCombatValues(o.p) }
func (o skillOwner) Dead() bool                         { return o.p.IsDead }
func (o skillOwner) Profession() uint8                  { return o.p.ActiveProfession() }
func (o skillOwner) Damage(damageType, amount int32)    { o.p.Env.Damage(o.p, damageType, amount) }
func (o skillOwner) OnAvoidField(damageType int32) bool { return o.p.Env.OnAvoidField(o.p, damageType) }
func (o skillOwner) ResetOutfit()                       { o.p.Outfit = o.p.OrgOutfit }
func (o skillOwner) NotifyAllCreatures(kind int)        { o.p.Env.NotifyAllCreatures(o.p, kind) }
func (o skillOwner) InProtectionZone() bool {
	return o.p.Env.Store().IsProtectionZone(o.p.Position.X, o.p.Position.Y, o.p.Position.Z)
}
func (o skillOwner) InWorld() bool { _, found := o.p.Env.FindPlayer(o.p.ID); return found }

// Os estados de CheckState (os ícones do cliente).
const (
	StatePoisoned    = 1 << iota // envenenado
	StateBurning                 // queimando
	StateElectrified             // eletrificado
	StateDrunk                   // bêbado
	StateManaShield              // escudo de mana
	StateParalyzed               // mais lento
	StateHasted                  // mais rápido
	StateInFight                 // não pode entrar na zona de proteção
)

// CheckState manda ao cliente os ícones de estado, se mudaram.
// QUIRK: "bêbado" é o temporizador ligado com o valor 0.
// origin: TPlayer::CheckState @0x080adec0 (crplayer.c)
func (p *Player) CheckState() {
	if !p.Connected {
		return
	}
	sk := &p.Skills.Skills
	var st int32
	if sk[17].TimerValue() >= 1 {
		st |= StatePoisoned
	}
	if sk[18].TimerValue() >= 1 {
		st |= StateBurning
	}
	if sk[19].TimerValue() >= 1 {
		st |= StateElectrified
	}
	if sk[20].TimerValue() > 0 && sk[20].Get() == 0 {
		st |= StateDrunk
	}
	if sk[21].TimerValue() > 0 || sk[21].Get() > 0 {
		st |= StateManaShield
	}
	if md := sk[skill.NrGoStrength].MDAct; md <= -1 {
		st |= StateParalyzed
	} else if md >= 1 {
		st |= StateHasted
	}
	if p.EarliestLogoutRound > p.Env.Round() {
		st |= StateInFight
	}
	if st != p.OldState {
		p.Env.SendPlayerState(p, uint8(st))
		p.OldState = st
	}
}

// vocationSkills são as curvas (FactorPercent e Delta) dos skills de luta,
// da distância, do escudo e da magia, e o quanto vida, capacidade e mana
// crescem por nível, de uma vocação.
type vocationSkills struct {
	sword, club, axe, fist, distance, shielding, magic [2]int32 // FactorPercent, Delta
	hp, carry, mana                                    int32
}

var vocations = map[uint8]vocationSkills{
	1: {sword: [2]int32{1100, 50}, club: [2]int32{1100, 50}, axe: [2]int32{1100, 50}, fist: [2]int32{1100, 50},
		distance: [2]int32{1400, 30}, shielding: [2]int32{1100, 100}, magic: [2]int32{3000, 1600}, hp: 15, carry: 25, mana: 5},
	2: {sword: [2]int32{1200, 50}, club: [2]int32{1200, 50}, axe: [2]int32{1200, 50}, fist: [2]int32{1200, 50},
		distance: [2]int32{1100, 30}, shielding: [2]int32{1100, 100}, magic: [2]int32{1400, 1600}, hp: 10, carry: 20, mana: 15},
	3: {sword: [2]int32{2000, 50}, club: [2]int32{2000, 50}, axe: [2]int32{2000, 50}, fist: [2]int32{1500, 50},
		distance: [2]int32{2000, 30}, shielding: [2]int32{1500, 100}, magic: [2]int32{1100, 1600}, hp: 5, carry: 10, mana: 30},
	4: {sword: [2]int32{1800, 50}, club: [2]int32{1800, 50}, axe: [2]int32{1800, 50}, fist: [2]int32{1500, 50},
		distance: [2]int32{1800, 30}, shielding: [2]int32{1500, 100}, magic: [2]int32{1100, 1600}, hp: 5, carry: 10, mana: 30},
}

// ProfessionPromotion é o SetProfession que promove a vocação.
const ProfessionPromotion = 10

// SetProfession dá a vocação 1–4 ao novato (as curvas dos skills e o
// crescimento por nível) ou, com 10, promove a vocação: a alma passa a ir
// até 200 e o temporizador dela é refeito em ciclos de 15.
// origin: TPlayer::SetProfession @0x080ad700 (crplayer.c)
func (p *Player) SetProfession(prof uint8) {
	sk := &p.Skills.Skills
	if prof == ProfessionPromotion {
		switch {
		case p.Profession == 0:
			p.errorf("TPlayer::SetProfession: Spieler hat noch keinen Beruf f\xfcr Veredelung.\n")
			return
		case p.Profession > 9:
			p.errorf("TPlayer::SetProfession: Spieler hat seinen Beruf schon veredelt.\n")
			return
		}
		p.Profession += 10
		p.Env.CheckCombatValues(p)
		soul := sk[skill.NrSoulpoints]
		soul.Max = 200
		if tv := soul.TimerValue(); tv > 14 {
			p.Skills.SetTimer(skill.NrSoulpoints, (tv-1)/15+1, (tv-1)%15+1, 15, -1)
		}
		return
	}
	if p.Profession != 0 {
		p.errorf("TPlayer::SetProfession: Player '%s' hat bereits einen Beruf!\n", p.Name)
		return
	}
	v, ok := vocations[prof]
	if !ok {
		p.errorf("TPlayer::SetProfession: Beruf %d existiert nicht!\n", prof)
		return
	}
	sk[skill.NrSword].ChangeSkill(v.sword[0], v.sword[1])
	sk[skill.NrAxe].ChangeSkill(v.axe[0], v.axe[1])
	sk[skill.NrClub].ChangeSkill(v.club[0], v.club[1])
	sk[skill.NrFist].ChangeSkill(v.fist[0], v.fist[1])
	sk[skill.NrDistance].ChangeSkill(v.distance[0], v.distance[1])
	sk[skill.NrShielding].ChangeSkill(v.shielding[0], v.shielding[1])
	sk[skill.NrHitpoints].AddLevel = v.hp
	sk[skill.NrCarry].AddLevel = v.carry
	sk[skill.NrMana].AddLevel = v.mana
	sk[skill.NrMagicLevel].ChangeSkill(v.magic[0], v.magic[1])
	p.Profession = prof
	p.Env.CheckCombatValues(p)
	p.Env.DecrementNewbiesOnline()
}

// LoadData põe os dados do personagem no jogador: a raça (e os skills
// dela), as roupas, o ponto de partida e a posição (os de novato se não
// gravados), a vocação, as magias, as quests, os skills gravados e os
// tempos de fala.
// origin: TPlayer::LoadData @0x080ab590 (crplayer.c)
func (p *Player) LoadData(races skill.Races) {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::LoadData: PlayerData ist NULL.\n")
		return
	}
	p.Race = d.Race
	p.OrgOutfit = d.OriginalOutfit
	p.Start = p.Env.StartPosition(true)
	p.Position = p.Start
	p.Direction = 2
	p.Skills.SetSkills(p.Race, races)
	p.Outfit = d.CurrentOutfit
	if d.Start.X != 0 {
		p.Start = d.Start
	}
	if d.Position.X != 0 {
		p.Position = d.Position
	}
	p.Profession = uint8(d.Profession)
	p.SpellList = d.SpellList
	p.QuestValues = d.QuestValues
	for i := range d.Skills {
		v := &d.Skills[i]
		if v.Minimum == SkillUnset {
			continue
		}
		p.Skills.Skills[i].Load(v.Actual, v.Maximum, v.Minimum, v.DeltaAct, v.MagicDeltaAct, v.Cycle, v.MaxCycle,
			v.Count, v.MaxCount, v.AddLevel, v.Experience, v.FactorPercent, v.NextLevel, v.Delta)
	}
	p.EarliestYellRound, p.EarliestTradeChannelRound = d.EarliestYellRound, d.EarliestTradeChannelRound
	p.EarliestSpellTime, p.EarliestMultiuseTime = d.EarliestSpellTime, d.EarliestMultiuseTime
	p.TalkBufferFullTime, p.MutingEndRound, p.NumberOfMutings = d.TalkBufferFullTime, d.MutingEndRound, d.NumberOfMutings
}

// SaveData grava no personagem o que LoadData pôs (um skill que não
// existe vira SkillUnset).
// origin: TPlayer::SaveData @0x080ab840 (crplayer.c)
func (p *Player) SaveData() {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::SaveData: PlayerData ist NULL.\n")
		return
	}
	d.OriginalOutfit, d.CurrentOutfit = p.OrgOutfit, p.Outfit
	d.Start, d.Position = p.Start, p.Position
	d.Profession = int32(p.Profession)
	d.SpellList = p.SpellList
	d.QuestValues = p.QuestValues
	for i, s := range p.Skills.Skills {
		if s == nil {
			d.Skills[i].Minimum = SkillUnset
			continue
		}
		v := s.Save()
		d.Skills[i] = Skill{Actual: v[0], Maximum: v[1], Minimum: v[2], DeltaAct: v[3], MagicDeltaAct: v[4], Cycle: v[5],
			MaxCycle: v[6], Count: v[7], MaxCount: v[8], AddLevel: v[9], Experience: v[10], FactorPercent: v[11],
			NextLevel: v[12], Delta: v[13]}
	}
	d.EarliestYellRound, d.EarliestTradeChannelRound = p.EarliestYellRound, p.EarliestTradeChannelRound
	d.EarliestSpellTime, d.EarliestMultiuseTime = p.EarliestSpellTime, p.EarliestMultiuseTime
	d.TalkBufferFullTime, d.MutingEndRound, d.NumberOfMutings = p.TalkBufferFullTime, p.MutingEndRound, p.NumberOfMutings
}

// Os limites da lista VIP.
const (
	MaxBuddiesPremium = 100 // MaxBuddies, com PREMIUM_ACCOUNT
	MaxBuddiesFree    = 20
)

// As mensagens e os resultados da lista VIP (SendMessage, SendResult).
const (
	messageBuddy        = 0x17
	messageMurder       = 0x12
	resultPlayerUnknown = 0x1a // PLAYERNOTEXISTING
)

// buddyOnline diz se o personagem id aparece online para p: quem não
// aparece nas estatísticas só é visto por quem lê o canal dos gamemasters.
func (p *Player) buddyOnline(id uint32) bool {
	return !p.Env.CheckRight(id, RightNoStatistics) || p.Env.CheckRight(p.ID, RightReadGamemasterChannel)
}

// AddBuddy põe o personagem name na lista VIP (até 100 com conta premium,
// 20 sem) e avisa o cliente e o banco.
// origin: TPlayer::AddBuddy @0x080ae1b0 (crplayer.c)
func (p *Player) AddBuddy(name string, null bool) {
	if null {
		p.errorf("TPlayer::AddBuddy: Name ist NULL.\n")
		return
	}
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::AddBuddy: PlayerData ist NULL.\n")
		return
	}
	n := len(d.Buddies)
	full := n >= MaxBuddiesPremium
	if !full && !p.Env.CheckRight(p.ID, RightReadGamemasterChannel) {
		full = n >= MaxBuddiesPremium
	}
	if !full && !p.Env.CheckRight(p.ID, RightPremiumAccount) {
		full = n >= MaxBuddiesFree
	}
	if full {
		p.Env.SendMessage(p, messageBuddy, "You cannot add more buddies.")
		return
	}
	var id uint32
	var buddyName string
	online := false
	if code, q := p.Env.IdentifyPlayer(name); code == 0 {
		id, buddyName, online = q.ID, q.Name, true
	} else {
		idx := p.Env.Index()
		if id = idx.CharacterID(name); id == 0 {
			p.Env.SendResult(p, resultPlayerUnknown)
			return
		}
		buddyName = idx.CharacterName(name)
	}
	for _, b := range d.Buddies {
		if b.ID == id {
			p.Env.SendMessage(p, messageBuddy, "This player is already in your list.")
			return
		}
	}
	p.Env.SendBuddyData(p, id, buddyName, online && p.buddyOnline(id))
	p.Env.AddBuddyOrder(p, id)
	d.Buddies = append(d.Buddies, Buddy{ID: id, Name: buddyName})
}

// RemoveBuddy tira id da lista VIP (o último vai para o lugar dele).
// origin: TPlayer::RemoveBuddy @0x080ae480 (crplayer.c)
func (p *Player) RemoveBuddy(id uint32) {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::RemoveBuddy: PlayerData ist NULL.\n")
		return
	}
	for i, b := range d.Buddies {
		if b.ID == id {
			last := len(d.Buddies) - 1
			d.Buddies[i] = d.Buddies[last]
			d.Buddies = d.Buddies[:last]
			p.Env.RemoveBuddyOrder(p, id)
			return
		}
	}
}

// SendBuddies manda a lista VIP ao cliente: quem está no jogo com o nome de
// agora (e online, se ele pode ser visto), os outros com o nome guardado.
// origin: TPlayer::SendBuddies @0x080ae550 (crplayer.c)
func (p *Player) SendBuddies() {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::SendBuddies: PlayerData ist NULL.\n")
		return
	}
	gm := p.Env.CheckRight(p.ID, RightReadGamemasterChannel)
	for _, b := range d.Buddies {
		q, found := p.Env.FindPlayer(b.ID)
		if found && q == nil {
			p.errorf("GetPlayer: Kreatur ist kein Spieler.\n")
		}
		if q == nil {
			p.Env.SendBuddyData(p, b.ID, b.Name, false)
			continue
		}
		p.Env.SendBuddyData(p, b.ID, q.Name, gm || !p.Env.CheckRight(q.ID, RightNoStatistics))
	}
}

// findPlayer é o GetPlayer(id) de dentro, com o erro de uma criatura que
// não é jogador.
func (p *Player) findPlayer(id uint32) *Player {
	q, found := p.Env.FindPlayer(id)
	if found && q == nil {
		p.errorf("GetPlayer: Kreatur ist kein Spieler.\n")
	}
	return q
}

// showSkull manda ao cliente de q a caveira de p, se ele já o conhece.
func (p *Player) showSkull(q *Player) {
	if q.Connected && p.Env.KnownCreature(q, p.ID) == 1 {
		p.Env.SendCreatureSkull(q, p.ID)
	}
}

// RecordAttack registra que p atacou victim (num mundo normal): um ataque
// novo (não revide, não na mesma party) entra na lista e mostra a caveira
// à vítima; um ataque injustificado torna p agressor.
// origin: TPlayer::RecordAttack @0x080aebf0 (crplayer.c)
func (p *Player) RecordAttack(victim uint32) {
	if p.Env.WorldType() != 0 || victim == p.ID {
		return
	}
	v := p.findPlayer(victim)
	if v == nil {
		p.errorf("TPlayer::RecordAttack: Opfer existiert nicht.\n")
		return
	}
	if !v.IsAttacker(p.ID, true) && !p.IsAttacker(victim, false) {
		if mine := p.PartyLeaderOf(true); mine == 0 || mine != v.PartyLeaderOf(true) {
			p.AttackedPlayers = append(p.AttackedPlayers, victim)
			p.Log.Print(3, fmt.Sprintf("Spieler %s ist Angreifer f\xfcr Spieler %s.\n", p.Name, v.Name))
			p.showSkull(v)
		}
	}
	if p.IsAttackJustified(victim) || p.Aggressor {
		return
	}
	p.Aggressor = true
	p.Log.Print(3, fmt.Sprintf("Spieler %s ist Aggressor.\n", p.Name))
	p.Env.AnnounceChanged(p.ID, AnnouncePlayerkilling)
}

// AnnouncePlayerkilling é o AnnounceChangedCreature da caveira.
const AnnouncePlayerkilling = 5

// Os prazos e a punição de RecordMurder.
const (
	playerkillerDuration = 30 * 86400
	reasonExcessiveKills = 28 // KILLING_EXCESSIVE_UNJUSTIFIED
	actionBanishment     = 2
)

// RecordMurder registra a morte injustificada de victim: o aviso, a caveira
// vermelha por 30 dias quando passa dos limites e, com o dobro, o
// banimento.
// origin: TPlayer::RecordMurder @0x080aee30 (crplayer.c)
func (p *Player) RecordMurder(victim uint32) {
	if p.Env.WorldType() != 0 || victim == p.ID || p.IsAttackJustified(victim) {
		return
	}
	v := p.findPlayer(victim)
	if v == nil {
		p.errorf("TPlayer::RecordMurder: Opfer existiert nicht.\n")
		return
	}
	p.Log.Print(3, fmt.Sprintf("Ungerechtfertigter Mord von %s an %s.\n", p.Name, v.Name))
	ts := &p.Data.MurderTimestamps
	copy(ts[:], ts[1:])
	ts[len(ts)-1] = int32(p.Env.Now())
	p.Env.SendMessage(p, messageMurder, fmt.Sprintf("Warning! The murder of %s was not justified.", v.Name))
	r := p.CheckPlayerkilling()
	if r == 0 {
		return
	}
	was := p.Data.PlayerkillerEnd != 0
	p.Data.PlayerkillerEnd = int32(p.Env.Now()) + playerkillerDuration
	if !was {
		p.Log.Print(3, fmt.Sprintf("Spieler %s ist Playerkiller.\n", p.Name))
		p.Env.AnnounceChanged(p.ID, AnnouncePlayerkilling)
	}
	if r == 2 {
		p.Env.PunishmentOrder(p.Name, p.IPAddress, reasonExcessiveKills, actionBanishment,
			"Exceeding the limit of unjustified kills by 100%.")
	}
}

// ClearAttacker tira victim da lista dos atacados e tira a caveira do
// cliente dela.
// origin: TPlayer::ClearAttacker @0x080af0f0 (crplayer.c)
func (p *Player) ClearAttacker(victim uint32) {
	for i, a := range p.AttackedPlayers {
		if a != victim {
			continue
		}
		last := len(p.AttackedPlayers) - 1
		p.AttackedPlayers[i] = p.AttackedPlayers[last]
		p.AttackedPlayers = p.AttackedPlayers[:last]
		if v := p.findPlayer(victim); v != nil {
			p.Log.Print(3, fmt.Sprintf("Spieler %s ist kein Angreifer mehr f\xfcr Spieler %s.\n", p.Name, v.Name))
			p.showSkull(v)
		}
		return
	}
}

// ClearPlayerkillingMarks limpa as marcas de p (no logout): os ataques e a
// agressão passam para "antes do logout", e cada vítima e quem p atacou
// deixam de vê-lo como atacante.
// QUIRK: um agressor não avisa as vítimas (a lista é zerada antes).
// origin: TPlayer::ClearPlayerkillingMarks @0x080af220 (crplayer.c)
func (p *Player) ClearPlayerkillingMarks() {
	p.Log.Print(3, fmt.Sprintf("L\xf6sche Markierungen von Spieler %s.\n", p.Name))
	p.FormerLogoutRound = p.Env.Round()
	p.FormerAttackedPlayers = append(p.FormerAttackedPlayers[:0], p.AttackedPlayers...)
	p.FormerAggressor = p.Aggressor
	victims := p.AttackedPlayers
	if p.Aggressor {
		p.Aggressor = false
		p.AttackedPlayers = nil
		p.Log.Print(3, fmt.Sprintf("Spieler %s ist kein Aggressor mehr.\n", p.Name))
		p.Env.AnnounceChanged(p.ID, AnnouncePlayerkilling)
		victims = nil
	}
	if len(victims) > 0 {
		p.AttackedPlayers = nil
		for _, id := range victims {
			if v := p.findPlayer(id); v != nil {
				p.Log.Print(3, fmt.Sprintf("Spieler %s ist kein Angreifer mehr f\xfcr Spieler %s.\n", p.Name, v.Name))
				p.showSkull(v)
			}
		}
	}
	for i, q := range p.Env.Players() {
		if q == nil {
			p.errorf("TPlayer::ClearPlayerkillingMarks: Spieler %d existiert nicht.\n", i)
			continue
		}
		q.ClearAttacker(p.ID)
	}
}

// CloseAllContainers fecha as 16 janelas.
// origin: TPlayer::CloseAllContainers @0x080ac9e0 (crplayer.c)
func (p *Player) CloseAllContainers() {
	for i := range p.OpenContainers {
		if p.OpenContainers[i] != world.None {
			p.SetOpenContainer(int32(i), world.None)
			p.Env.SendCloseContainer(p, int32(i))
		}
	}
}
