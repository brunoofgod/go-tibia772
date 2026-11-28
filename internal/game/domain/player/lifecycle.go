package player

import (
	"fmt"
	"math"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// Mais direitos (RIGHT) do ciclo de vida.
const (
	RightEnterHouses  Right = 59 // ENTER_HOUSES
	RightInvulnerable Right = 61 // INVULNERABLE
)

// SetInList põe o jogador na lista dos que estão no jogo (e a criatura na
// dela), avisa quem o tem na lista VIP e conta o jogador (e o novato).
// origin: TPlayer::SetInList @0x080ab380 (crplayer.c)
func (p *Player) SetInList() {
	p.Env.SetInCrList(p)
	m := p.Env.PlayerMutex()
	m.Lock()
	l := p.Env.PlayerList()
	*l = append(*l, p)
	m.Unlock()
	p.Env.NotifyBuddies(p.ID, p.Name, true)
	p.Env.IncrementPlayersOnline()
	if p.Profession == 0 {
		p.Env.IncrementNewbiesOnline()
	}
}

// DelInList avisa quem o tem na lista VIP e tira o jogador da lista (o
// último vai para o lugar); só um jogador achado é descontado.
// origin: TPlayer::DelInList @0x080ab410 (crplayer.c)
func (p *Player) DelInList() {
	p.Env.NotifyBuddies(p.ID, p.Name, false)
	l := p.Env.PlayerList()
	for i, q := range *l {
		if q != p {
			continue
		}
		m := p.Env.PlayerMutex()
		m.Lock()
		last := len(*l) - 1
		(*l)[i] = (*l)[last]
		(*l)[last] = nil
		*l = (*l)[:last]
		m.Unlock()
		p.Env.DecrementPlayersOnline()
		if p.Profession == 0 {
			p.Env.DecrementNewbiesOnline()
		}
		return
	}
}

// finishRequest encerra o pedido aberto: o gamemaster que o atendia é
// avisado; um pedido não atendido sai da fila.
func (p *Player) finishRequest() {
	if p.Request == 0 {
		return
	}
	if gm := p.RequestProcessingGamemaster; gm != 0 {
		if q := p.findPlayer(gm); q != nil {
			p.Env.SendFinishRequest(q, p.Name)
		}
	} else {
		p.Env.DeleteGamemasterRequest(p.Name)
	}
	p.Request = 0
}

// ClearConnection solta a conexão e encerra o pedido aberto.
// origin: TPlayer::ClearConnection @0x080ab500 (crplayer.c)
func (p *Player) ClearConnection() {
	p.Connected = false
	p.finishRequest()
}

// IdleStimulus volta a atacar quem o jogador ataca. Uma falha limpa as
// tarefas, é mandada ao cliente (menos NOWAY) e o jogador espera 1 s. O
// RESULT devolvido é o do ToDoStart depois da espera, que o original não
// trata (lança para quem chamou).
//
// Não reproduzido: um RESULT 0 lançado (só limparia as tarefas); os
// módulos que lançam nunca lançam NOERROR.
//
// origin: TPlayer::IdleStimulus @0x080ac840 (crplayer.c)
func (p *Player) IdleStimulus() result.Result {
	if p.AttackDest == 0 {
		return result.NoError
	}
	r := p.Env.ToDoAttack(p)
	if r == result.NoError {
		r = p.Env.ToDoStart(p)
	}
	if r == result.NoError {
		return result.NoError
	}
	p.Env.ToDoClear(p)
	if r != result.NoWay {
		p.Env.SendResult(p, int32(r))
	}
	p.Env.ToDoWait(p, 1000)
	return p.Env.ToDoStart(p)
}

// MovePossible diz se o jogador pode ir para x/y/z: com chão e sem
// UNPASS (ou, num pulo, JumpPossible); sem execute, também sem AVOID. Com
// execute, um jogador que lutou há pouco não entra numa zona de proteção
// (vindo de fora, ENTERPROTECTIONZONE), e numa casa só entra quem é
// convidado ou tem ENTER_HOUSES (NOTINVITED).
// origin: TPlayer::MovePossible @0x080adfc0 (crplayer.c)
func (p *Player) MovePossible(x, y, z int32, execute, jump bool) (bool, result.Result) {
	st := p.Env.Store()
	var ok bool
	if jump {
		ok = p.Env.Objects().JumpPossible(x, y, z, false)
	} else {
		ok = st.CoordinateFlag(x, y, z, item.FlagBank) && !st.CoordinateFlag(x, y, z, item.FlagUnpass)
	}
	if !ok {
		return false, result.NoError
	}
	if !execute {
		return !st.CoordinateFlag(x, y, z, item.FlagAvoid), result.NoError
	}
	if p.Env.Round() < p.EarliestProtectionZoneRound && st.IsProtectionZone(x, y, z) &&
		!st.IsProtectionZone(p.Position.X, p.Position.Y, p.Position.Z) {
		return false, result.EnterProtectionZone
	}
	house := st.HouseID(x, y, z)
	if house == 0 || p.Env.IsInvited(house, p, math.MaxInt32) || p.Env.CheckRight(p.ID, RightEnterHouses) {
		return true, result.NoError
	}
	return false, result.NotInvited
}

// TakeOver passa o jogador que ainda está no jogo para a conexão nova (já
// associada pelo Env): tira um Sticky do slot, copia dele o nome (que
// entra no índice), os direitos, o sexo, a guilda e o título, fecha as janelas, o ataque, os
// canais, o pedido e a troca, e manda ao cliente o jogo inteiro.
// origin: TPlayer::TakeOver @0x080ac010 (crplayer.c)
func (p *Player) TakeOver() {
	p.Log.Log("game", fmt.Sprintf("Spieler %s \xfcbernimmt Verbindung.\n", p.Name))
	p.LoggingOut, p.LogoutAllowed = false, false
	p.Connected = true
	p.Env.EnterGame(p)
	pool := p.Env.Pool()
	d := pool.Get(p.ID)
	if d == nil {
		p.errorf("TPlayer::TakeOver: PlayerData-Slot nicht gefunden.\n")
		return
	}
	if d.Locked != pool.Thread() {
		p.errorf("TPlayer::TakeOver: PlayerData-Slot ist nicht korrekt gesperrt (%d).\n", d.Locked)
	}
	if d.Sticky <= 1 {
		p.errorf("TPlayer::TakeOver: Falscher Sticky-Wert %d.\n", d.Sticky)
	} else {
		pool.Mutex.Lock()
		d.Sticky--
		pool.Mutex.Unlock()
	}
	p.Name = d.Name
	p.Env.Index().Insert(p.Name, p.ID)
	p.IPAddress = p.Env.IPAddress(p)
	p.Rights, p.Sex = d.Rights, d.Sex
	p.Guild, p.Rank, p.Title = d.Guild, d.Rank, d.Title
	p.CheckOutfit()
	p.CloseAllContainers()
	p.Env.StopAttack(p)
	p.Env.LeaveAllChannels(p.ID)
	p.finishRequest()
	p.RequestTimestamp, p.RequestProcessingGamemaster = 0, 0
	p.RejectTrade()
	if p.Env.CheckRight(p.ID, RightReadGamemasterChannel) {
		p.Env.CloseProcessedRequests(p.ID)
	}
	p.Env.SendInitGame(p)
	p.Env.SendRights(p)
	p.Env.SendFullScreen(p)
	p.Env.SendBodyInventory(p)
	p.Env.SendAmbiente(p)
	p.Env.SendPlayerData(p)
	p.Env.SendPlayerSkills(p)
	p.OldState = 0
	p.CheckState()
	p.SendBuddies()
}

// Os skills que a morte faz perder, na ordem do original.
var deathSkills = [...]int{skill.NrSword, skill.NrAxe, skill.NrClub, skill.NrDistance, skill.NrFist, skill.NrShielding,
	skill.NrMagicLevel, skill.NrFishing, skill.NrLevel}

// As quests das bênçãos: cada uma tira 1% da perda e é gasta na morte.
const (
	firstBlessing = 101
	lastBlessing  = 105
	messageDeath  = 0x13
)

// Death é a morte do jogador: avisa o cliente, mata a criatura, divide a
// experiência (num mundo PvP sem punição, 1/20 da do nível) e perde de
// cada skill 10% da experiência (7% promovido com conta premium), menos
// 1% por bênção. Um jogador INVULNERABLE não morre: volta à vida cheia.
// origin: TPlayer::Death @0x080ac450 (crplayer.c)
func (p *Player) Death() {
	sk := p.Skills.Skills
	if p.Env.CheckRight(p.ID, RightInvulnerable) {
		p.errorf("TPlayer::Death: Aha, so geht das aber nicht!! Goetter kann man nicht toeten!!\n")
		hp := sk[skill.NrHitpoints]
		hp.Set(hp.Max)
		return
	}
	if p.Connected {
		p.Env.SendPlayerData(p)
		p.Env.SendMessage(p, messageDeath, "You are dead.\n")
		p.Env.ConnectionDie(p)
	}
	p.Env.CreatureDeath(p)
	if p.Env.WorldType() == 2 {
		p.Env.DistributeExperience(p, sk[skill.NrLevel].Exp/20)
	}
	loss := int64(10)
	if p.Env.CheckRight(p.ID, RightPremiumAccount) && p.Profession > 9 {
		loss = 7
	}
	for q := int32(firstBlessing); q <= lastBlessing; q++ {
		if p.QuestValue(q) != 0 {
			loss--
			p.SetQuestValue(q, 0)
		}
	}
	for _, nr := range deathSkills {
		s := sk[nr]
		s.Decrease(int32(int64(s.Exp) * loss / 100))
	}
}
