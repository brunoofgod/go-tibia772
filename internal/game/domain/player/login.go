package player

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Mais direitos do login e do logout.
const RightKeepInventory Right = 63 // KEEP_INVENTORY

// As mensagens e os efeitos do login e do logout.
const (
	messageLogin     = 0x14 // SendMessage: a mensagem de boas-vindas e a da última visita
	effectLogin      = 11   // GraphicalEffect no objeto da criatura
	effectLogout     = 3    // GraphicalEffect na posição de quem sai
	announceAppeared = 2    // AnnounceChangedCreature
	// lastVisitLayout é o strftime "%d. %b %Y %X %Z" do original (locale C).
	lastVisitLayout = "02. Jan 2006 15:04:05 MST"
)

// A alma: o máximo e o intervalo do temporizador em rodadas, de quem é
// promovido com conta premium e de quem não é.
const (
	soulMaxPromoted   = 200
	soulMaxNormal     = 100
	soulCyclePromoted = 15
	soulCycleNormal   = 120
)

// Construct é o construtor do TPlayer: a criatura (Creature.Init) e os
// campos do jogador zerados; depois trava o slot do personagem id no pool
// (sem ele, ConstructError fica ERROR) e põe o jogador no jogo: as cartas,
// o nome, o ID e o índice, os dados gravados, a conta, o IP, os direitos,
// o sexo e a guilda; a lista de jogadores e a de criaturas, a alma (o
// máximo e o temporizador refeito no intervalo), a ressurreição de quem
// saiu morto, o nível 2 de um gamemaster novo, o sono numa cama, a saída
// de uma casa sem convite, a saída da área premium sem conta premium, o
// mapa, o cliente (o jogo, o inventário, a lista VIP e a última visita) e
// a hora do login. connected diz se há conexão (o Env já a associou).
//
// QUIRK: LoseInventory volta a 1 (o construtor de TCreature põe 2).
// QUIRK: AddresseesTimes, FormerLogoutRound e PartyLeavingRound não são
// zerados.
//
// Um RESULT lançado depois de SetID (só SetOnMap lança aqui) fica em
// ConstructError e o construtor para.
//
// origin: TPlayer::TPlayer @0x080a8fb0 (crplayer.c)
func (p *Player) Construct(connected bool, id uint32) {
	p.Creature.Init(p.Owner(), p.Log)
	p.Depot, p.ConstructError = world.None, result.NoError
	p.Profession, p.Type = 0, creature.TypePlayer
	p.TradeObject, p.OldState = world.None, 0
	p.OpenContainers = [NumOpenContainers]world.Object{}
	p.SpellList, p.QuestValues = [NumSpells]bool{}, [NumQuests]int32{}
	p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster, p.TutorActivities = 0, 0, 0, 0
	p.AttackedPlayers, p.FormerAttackedPlayers, p.PartyLeader = nil, nil, 0
	p.LoseInventory = 1
	p.Guild, p.Rank, p.Title = "", "", ""
	p.Aggressor, p.FormerAggressor = false, false
	p.TalkBufferFullTime, p.MutingEndRound, p.NumberOfMutings = 0, 0, 0
	p.Addressees = [NumAddresses]uint32{}

	env := p.Env
	d := env.Pool().Attach(id, false)
	p.Data = d
	if d == nil {
		p.errorf("TPlayer::TPlayer: PlayerData-Slot nicht gefunden.\n")
		p.ConstructError = result.Error
		return
	}
	env.SendMails(d)
	p.Connected = connected
	p.Name = d.Name
	env.SetID(p, id)
	env.Index().Insert(p.Name, id)
	p.LoadData(env.Races())
	p.AccountID = d.AccountID
	p.IPAddress = env.IPAddress(p)
	p.Rights = d.Rights
	if env.CheckRight(p.ID, RightPremiumAccount) {
		p.Log.Log("game", "Spieler besitzt Premium Account.\n")
	}
	p.Sex = d.Sex
	p.Guild, p.Rank, p.Title = d.Guild, d.Rank, d.Title
	p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster = 0, 0, 0
	if d.PlayerkillerEnd < int32(env.Now()) {
		d.PlayerkillerEnd = 0
	}
	p.CheckOutfit()
	env.SetInCrList(p)
	m := env.PlayerMutex()
	m.Lock()
	l := env.PlayerList()
	*l = append(*l, p)
	m.Unlock()
	env.NotifyBuddies(p.ID, p.Name, true)
	env.IncrementPlayersOnline()
	if p.Profession == 0 {
		env.IncrementNewbiesOnline()
	}
	p.loginSkills()
	p.loginPosition()
	if r := env.SetOnMap(p); r != result.NoError {
		p.ConstructError = r
		return
	}
	p.loginClient()
}

// promoted diz se o jogador é promovido com conta premium.
func (p *Player) promoted() bool {
	return p.Env.CheckRight(p.ID, RightPremiumAccount) && p.Profession > 9
}

// loginSkills é a parte do construtor que acerta os skills: a alma, a
// ressurreição de quem saiu morto (vida e mana cheias, a posição de
// partida, sem temporizadores nem mudanças, a roupa original) e o nível 2
// de um gamemaster que entra pela primeira vez.
func (p *Player) loginSkills() {
	sk := p.Skills
	soul := sk.Skills[skill.NrSoulpoints]
	soul.Max = soulMaxNormal
	if p.promoted() {
		soul.Max = soulMaxPromoted
	}
	soul.Check()
	if tv := soul.TimerValue(); tv > 14 {
		cycle := int32(soulCycleNormal)
		if p.promoted() {
			cycle = soulCyclePromoted
		}
		sk.SetTimer(skill.NrSoulpoints, (tv-1)/cycle+1, (tv-1)%cycle+1, cycle, -1)
	}
	if hp := sk.Skills[skill.NrHitpoints]; hp.Get() <= 0 {
		hp.Set(hp.Max)
		p.Position = p.Start
		for nr := uint16(0); nr < skill.Count; nr++ {
			sk.DelTimer(nr)
			s := sk.Skills[nr]
			s.SetMDAct(0)
			s.DAct = 0
		}
		p.Outfit = p.OrgOutfit
		mana := sk.Skills[skill.NrMana]
		mana.Set(mana.Max)
	}
	if p.Data.LastLoginTime == 0 && p.Env.CheckRight(p.ID, RightGamemasterOutfit) {
		p.Log.Log("game", fmt.Sprintf("Gamemaster-Charakter %s loggt zum ersten Mal ein -> Level 2 setzen.\n", p.Name))
		lv := sk.Skills[skill.NrLevel]
		lv.Act, lv.Exp, lv.LastLevel, lv.NextLevel = 2, 100, 100, 200
	}
}

// loginPosition é a parte do construtor que acerta onde o jogador entra:
// numa cama ele dorme (Regenerate); numa casa sem convite desde que saiu
// (e sem ENTER_HOUSES), na saída dela; sem conta premium, uma cidade
// premium deixa de ser a dele (vale a de novato, ou a da vocação) e quem
// está na área premium vai para a cidade.
func (p *Player) loginPosition() {
	env, st := p.Env, p.Env.Store()
	pos := p.Position
	if st.CoordinateFlag(pos.X, pos.Y, pos.Z, item.FlagBed) {
		p.Regenerate()
	}
	pos = p.Position
	if house := st.HouseID(pos.X, pos.Y, pos.Z); house != 0 && !env.IsInvited(house, p, p.Data.LastLogoutTime) &&
		!env.CheckRight(p.ID, RightEnterHouses) {
		if exit, ok := env.ExitPosition(house); ok {
			p.Position = exit
		}
	}
	if env.CheckRight(p.ID, RightPremiumAccount) {
		return
	}
	if world.IsPremiumArea(p.Start.X, p.Start.Y, p.Start.Z) {
		p.Log.Log("game", fmt.Sprintf("Spieler %s wird aus PayArea-Stadt ausgeb\xfcrgert und erh\xe4lt neue Heimatstadt.\n", p.Name))
		prof := p.Profession
		if prof > 9 {
			prof -= 10
		}
		p.Start = env.StartPosition(prof == 0)
	}
	if world.IsPremiumArea(p.Position.X, p.Position.Y, p.Position.Z) {
		p.Log.Log("game", fmt.Sprintf("Spieler %s wird aus PayArea geworfen und in seine Heimatstadt gesetzt.\n", p.Name))
		p.Position = p.Start
	}
}

// loginClient é a parte do construtor depois do mapa: o cliente recebe o
// jogo, o efeito do login, o inventário (o inicial na primeira vez), os
// skills, o estado, a escolha da roupa (na primeira vez, sem
// GAMEMASTER_OUTFIT), a lista VIP e a última visita; e a hora do login é
// gravada.
func (p *Player) loginClient() {
	env, d := p.Env, p.Data
	env.EnterGame(p)
	env.SendInitGame(p)
	env.SendRights(p)
	env.SendFullScreen(p)
	env.GraphicalEffect(p.Object, effectLogin)
	p.LoadInventory(d.LastLoginTime == 0)
	env.NotifyChangeInventory(p)
	env.SendAmbiente(p)
	if _, found := env.FindPlayer(p.ID); found {
		env.AnnounceChanged(p.ID, announceAppeared)
	} else {
		p.errorf("TPlayer::TPlayer: Kreatur nicht korrekt angelegt.\n")
	}
	env.SendPlayerSkills(p)
	p.OldState = 0
	p.CheckState()
	if d.LastLoginTime == 0 && !env.CheckRight(p.ID, RightGamemasterOutfit) {
		p.Log.Log("game", fmt.Sprintf("Spieler %s loggt zum ersten Mal ein -> Outfitwahl.\n", p.Name))
		env.SendMessage(p, messageLogin, "Welcome to Tibia! Please choose your outfit.")
		env.SendOutfit(p)
	}
	p.SendBuddies()
	if t := d.LastLoginTime; t != 0 {
		env.SendMessage(p, messageLogin, fmt.Sprintf("Your last visit in Tibia: %s.",
			env.LocalTime(int64(t)).Format(lastVisitLayout)))
	}
	d.LastLoginTime = int32(env.Now())
}

// Destroy é o destrutor do TPlayer: o pedido de logout ao banco; de um
// jogador que entrou (sem ConstructError), a hora da saída e os dados
// gravados, a morte (o inventário gravado some, o personagem de nível 5 ou
// menos com vocação, ou sem vida máxima, volta ao começo, e quanto se perde
// do inventário) ou o logout (o efeito e o inventário gravado), os pedidos
// aos gamemasters, os canais, a party, as marcas de ataque, a lista de
// jogadores e o slot, que é solto e destravado. Um jogador que não entrou
// só sai da lista. Por fim, a criatura (Env.DestroyCreature).
//
// QUIRK: sem vida máxima, os dois motivos vão ao log ("wegen
// MaxHitpoints" e "wegen Level").
//
// Não reproduzido: a PlayerData NULL de quem entrou (o original já
// escreveu nela a hora da saída).
//
// origin: TPlayer::~TPlayer @0x080aa510 (crplayer.c)
func (p *Player) Destroy() {
	env := p.Env
	env.LogoutOrder(p)
	if p.ConstructError != result.NoError {
		p.DelInList()
		env.DestroyCreature(p)
		return
	}
	d := p.Data
	d.LastLogoutTime = int32(env.Now())
	p.SaveData()
	if p.IsDead {
		p.Log.Log("game", fmt.Sprintf("Spieler %s ist gestorben.\n", p.Name))
		d.Inventory = nil
		p.deathReset()
		if d.PlayerkillerEnd != 0 {
			p.LoseInventory = 2
		}
		if env.CheckRight(p.ID, RightKeepInventory) {
			p.LoseInventory = 0
		}
	} else {
		p.Log.Log("game", fmt.Sprintf("Spieler %s loggt aus.\n", p.Name))
		env.GraphicalEffectAt(p.Position, effectLogout)
		p.SaveInventory()
	}
	if env.CheckRight(p.ID, RightReadGamemasterChannel) {
		env.CloseProcessedRequests(p.ID)
	}
	p.finishRequest()
	env.LeaveAllChannels(p.ID)
	if p.PartyLeaderOf(false) != 0 {
		env.LeaveParty(p.ID)
	}
	p.ClearPlayerkillingMarks()
	p.DelInList()
	d.Dirty = true
	pool := env.Pool()
	pool.DecreaseSticky(d)
	pool.Release(d)
	env.DestroyCreature(p)
}

// deathReset volta ao começo o personagem morto de nível 5 ou menos (com
// vocação) ou sem vida máxima: a roupa original, sem partida, posição nem
// vocação, sem magias nem quests e os skills sem valor gravado; ele perde
// todo o inventário.
func (p *Player) deathReset() {
	sk := p.Skills.Skills
	low := p.Profession != 0 && sk[skill.NrLevel].Get() <= 5
	hp := sk[skill.NrHitpoints]
	if !low && hp.Max > 0 {
		return
	}
	if hp.Max <= 0 {
		p.Log.Log("game", fmt.Sprintf("Setze Spieler %s komplett zur\xfcck wegen MaxHitpoints.\n", p.Name))
	}
	p.Log.Log("game", fmt.Sprintf("Setze Spieler %s komplett zur\xfcck wegen Level.\n", p.Name))
	d := p.Data
	d.CurrentOutfit = d.OriginalOutfit
	d.Start, d.Position, d.Profession = world.Point{}, world.Point{}, 0
	d.SpellList, d.QuestValues = [NumSpells]bool{}, [NumQuests]int32{}
	for i := range d.Skills {
		d.Skills[i].Minimum = SkillUnset
	}
	p.LoseInventory = 2
}
