// Package accounts: os casos de uso do QueryManager embutido, um por
// comando do protocolo (specs/modules/queryserver.md): o login no jogo, o
// logout, as punições, os amigos, as mortes, o mundo, a lista de online,
// as casas e os comandos de administração.
//
// Módulo session, camada application (2: casos de uso).
//
// Origem no binário original: (novo; o lado servidor do query.c, ADR-009).
package accounts

import (
	"errors"

	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
)

// Os resultados de um comando (o primeiro byte da resposta).
const (
	OK      = 0
	Refused = 1
	Failed  = 3
)

// Os direitos que o QueryManager usa por dentro, além dos que manda ao
// jogo. [escolha] os três são ignorados pelo jogo (rightIgnored no
// query.c), então podem marcar a conta sem efeito no cliente.
const (
	RightPremium     = "PREMIUM_ACCOUNT"
	RightNoBanish    = "NO_BANISHMENT"
	RightGamemaster  = "CREATECHAR_GAMEMASTER" // a conta pode usar o cliente de gamemaster
	RightInvited     = "INVITED"               // convidado para o mundo privado
	RightMulticlient = "ALLOW_MULTICLIENT"
	auctionDays      = 7
	secondsPerDay    = 86400
)

// Os motivos do LoginGame (o byte da recusa; os textos estão no
// communication.c).
const (
	ReasonNoCharacter      = 1
	ReasonDeleted          = 2
	ReasonOtherWorld       = 3
	ReasonNotInvited       = 4
	ReasonWrongPassword    = 6
	ReasonAccountBlocked   = 7
	ReasonAccountDeleted   = 8
	ReasonIPBlocked        = 9
	ReasonBanished         = 10
	ReasonNamelock         = 11
	ReasonIPBanished       = 12
	ReasonMulticlient      = 13
	ReasonGamemasterOnly   = 14
	ReasonWrongAccountData = 15
)

// Result é o resultado de um comando: o código e, na recusa, o motivo.
type Result struct {
	Code   byte
	Reason byte
}

var (
	ok     = Result{Code: OK}
	failed = Result{Code: Failed}
)

func refuse(reason byte) Result { return Result{Code: Refused, Reason: reason} }

// Service são os casos de uso sobre o banco, para um mundo.
type Service struct {
	Store port.AccountStore
	// World é o mundo deste jogo (o LoginData da autenticação).
	World string
	// Password é a senha que a aplicação manda na autenticação.
	Password string
	// Now é a hora (Unix).
	Now func() int64
}

func (s *Service) result(err error) Result {
	if err != nil {
		return failed
	}
	return ok
}

// Authenticate é o pacote 0 de cada conexão: a senha e, no jogo, o mundo.
func (s *Service) Authenticate(appType byte, password, loginData string) Result {
	if password != s.Password {
		return refuse(1)
	}
	if appType == 1 {
		if _, err := s.Store.World(loginData); err != nil {
			return refuse(2)
		}
	}
	return ok
}

// rightsOf junta os direitos da conta e do personagem, com o premium.
func rightsOf(a *account.Account, c *account.Character, now int64) []string {
	seen := map[string]bool{}
	var out []string
	add := func(r string) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	if a.Premium(now) {
		add(RightPremium)
	}
	for _, r := range a.Rights {
		add(r)
	}
	if c != nil {
		for _, r := range c.Rights {
			add(r)
		}
	}
	return out
}

// ---- o login ----

// CheckAccountPassword confere a senha da conta (das ferramentas).
func (s *Service) CheckAccountPassword(number uint32, password, ip string) Result {
	now := s.Now()
	a, err := s.Store.Account(number)
	if errors.Is(err, port.ErrNotFound) || err == nil && a.Deleted {
		return refuse(1)
	}
	if err != nil {
		return failed
	}
	if n, err := s.Store.IPFailures(ip, now-account.IPFailureWindow); err != nil {
		return failed
	} else if account.IPBlocked(n) {
		return refuse(4)
	}
	if a.Blocked(now) {
		return refuse(3)
	}
	good, err := s.Store.VerifyPassword(number, password)
	if err != nil {
		return failed
	}
	if !good {
		if s.passwordFailed(&a, ip, now) != nil {
			return failed
		}
		return refuse(2)
	}
	a.LoginSucceeded()
	return s.result(s.Store.SaveAccount(a))
}

func (s *Service) passwordFailed(a *account.Account, ip string, now int64) error {
	a.LoginFailed(now)
	if err := s.Store.SaveAccount(*a); err != nil {
		return err
	}
	return s.Store.RecordIPFailure(ip, now)
}

// GameLogin é a resposta do LoginGame.
type GameLogin struct {
	ID               uint32
	Name             string
	Sex              account.Sex
	Guild            string
	Rank             string
	Title            string
	Buddies          []account.Character
	Rights           []string
	PremiumActivated bool
}

func (s *Service) activePunishment(kind punishment.Kind, number, character uint32, ip string, now int64) (bool, error) {
	ps, err := s.Store.Punishments(kind, number, character, ip)
	if err != nil {
		return false, err
	}
	for i := range ps {
		if ps[i].Active(now) {
			return true, nil
		}
	}
	return false, nil
}

// LoginGame é a entrada do personagem, com as conferências na ordem da
// spec (seção 4); no sucesso o personagem fica online.
func (s *Service) LoginGame(number uint32, name, password, ip string, private, gamemaster bool) (GameLogin, Result) {
	now := s.Now()
	var out GameLogin
	c, err := s.Store.CharacterByName(name)
	switch {
	case errors.Is(err, port.ErrNotFound):
		return out, refuse(ReasonNoCharacter)
	case err != nil:
		return out, failed
	case c.Deleted:
		return out, refuse(ReasonDeleted)
	case !equalFold(c.World, s.World):
		return out, refuse(ReasonOtherWorld)
	case c.Account != number:
		return out, refuse(ReasonWrongAccountData)
	}
	a, err := s.Store.Account(number)
	if err != nil {
		return out, failed
	}
	if a.Deleted {
		return out, refuse(ReasonAccountDeleted)
	}
	n, err := s.Store.IPFailures(ip, now-account.IPFailureWindow)
	if err != nil {
		return out, failed
	}
	if account.IPBlocked(n) {
		return out, refuse(ReasonIPBlocked)
	}
	if a.Blocked(now) {
		return out, refuse(ReasonAccountBlocked)
	}
	good, err := s.Store.VerifyPassword(number, password)
	if err != nil {
		return out, failed
	}
	if !good {
		if s.passwordFailed(&a, ip, now) != nil {
			return out, failed
		}
		return out, refuse(ReasonWrongPassword)
	}
	a.LoginSucceeded()
	rights := rightsOf(&a, &c, now)
	if banned, err := s.activePunishment(punishment.AccountBanishment, number, 0, "", now); err != nil {
		return out, failed
	} else if banned {
		return out, s.saveAnd(a, refuse(ReasonBanished))
	}
	if c.Namelock {
		return out, s.saveAnd(a, refuse(ReasonNamelock))
	}
	if banned, err := s.activePunishment(punishment.IPBanishment, 0, 0, ip, now); err != nil {
		return out, failed
	} else if banned {
		return out, s.saveAnd(a, refuse(ReasonIPBanished))
	}
	if gamemaster && !account.HasRight(rights, RightGamemaster) {
		return out, s.saveAnd(a, refuse(ReasonGamemasterOnly))
	}
	if private && !account.HasRight(rights, RightInvited) {
		return out, s.saveAnd(a, refuse(ReasonNotInvited))
	}
	online, err := s.Store.OnlineCharacters(number)
	if err != nil {
		return out, failed
	}
	for _, o := range online {
		if o.ID != c.ID && !account.HasRight(rights, RightMulticlient) {
			return out, s.saveAnd(a, refuse(ReasonMulticlient))
		}
	}
	if err := s.Store.SaveAccount(a); err != nil {
		return out, failed
	}
	c.Online, c.LastIP, c.LastLogin = true, ip, now
	if err := s.Store.SaveCharacter(c); err != nil {
		return out, failed
	}
	buddies, err := s.Store.Buddies(number)
	if err != nil {
		return out, failed
	}
	out = GameLogin{ID: c.ID, Name: c.Name, Sex: c.Sex, Guild: c.Guild, Rank: c.Rank, Title: c.Title,
		Buddies: buddies, Rights: rights}
	return out, ok
}

// saveAnd grava a conta (as tentativas zeradas) e devolve r.
func (s *Service) saveAnd(a account.Account, r Result) Result {
	if s.Store.SaveAccount(a) != nil {
		return failed
	}
	return r
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// LogoutGame grava o fim da sessão e tira o personagem de online. Os
// pontos de tutor (o último campo do logoutGame) não são guardados
// [escolha]: o banco não tem o sistema de tutores do site.
func (s *Service) LogoutGame(id uint32, level int32, profession, residence string, lastLogin int64, _ int32) Result {
	c, err := s.Store.CharacterByID(id)
	if err != nil {
		return failed
	}
	c.Level, c.Profession, c.Residence, c.LastLogin = level, profession, residence, lastLogin
	c.Online = false
	return s.result(s.Store.SaveCharacter(c))
}

// DecrementIsOnline tira o personagem de online (o login que não
// terminou).
func (s *Service) DecrementIsOnline(id uint32) Result {
	c, err := s.Store.CharacterByID(id)
	if err != nil {
		return failed
	}
	c.Online = false
	return s.result(s.Store.SaveCharacter(c))
}

// ---- o mundo ----

// LoadWorldConfig é a configuração do mundo.
func (s *Service) LoadWorldConfig() (port.World, Result) {
	w, err := s.Store.World(s.World)
	if err != nil {
		return w, failed
	}
	return w, ok
}

// ClearIsOnline zera os online do mundo.
func (s *Service) ClearIsOnline() (int, Result) {
	n, err := s.Store.ClearOnline(s.World)
	return n, s.result(err)
}

// CreatePlayerlist guarda a lista de quem está online (nil: sem lista) e
// diz se é o recorde.
func (s *Service) CreatePlayerlist(list []port.OnlineEntry, noList bool) (bool, Result) {
	if noList {
		return false, ok
	}
	rec, err := s.Store.SetOnlineList(s.World, list, s.Now())
	return rec, s.result(err)
}

// LogKilledCreatures soma as estatísticas.
func (s *Service) LogKilledCreatures(stats []port.KillStatistic) Result {
	return s.result(s.Store.AddKillStatistics(s.World, stats))
}

// LoadPlayers são os personagens do mundo a partir do id.
func (s *Service) LoadPlayers(from uint32) ([]account.Character, Result) {
	cs, err := s.Store.LoadPlayers(s.World, from, account.PlayerPageSize)
	return cs, s.result(err)
}

// LogCharacterDeath guarda a morte.
func (s *Service) LogCharacterDeath(d port.Death) Result { return s.result(s.Store.LogDeath(d)) }

// AddBuddy põe o amigo na conta (o amigo inexistente é ignorado).
func (s *Service) AddBuddy(number, buddy uint32) Result {
	if err := s.Store.AddBuddy(number, buddy); err != nil && !errors.Is(err, port.ErrNotFound) {
		return failed
	}
	return ok
}

// RemoveBuddy tira o amigo da conta.
func (s *Service) RemoveBuddy(number, buddy uint32) Result {
	return s.result(s.Store.RemoveBuddy(number, buddy))
}

// ---- as punições ----

// Penalty é uma punição vinda do jogo (o ProcessPunishmentOrder do
// writer.c): o personagem do gamemaster que pune, o nome e o IP do punido,
// o texto do motivo e o comentário.
type Penalty struct {
	Gamemaster      uint32
	Name, IP        string
	Reason, Comment string
}

// Os motivos das recusas das punições (as mensagens do writer.c).
const (
	PunishNoPlayer   = 1 // "A player with this name does not exist."
	PunishImmune     = 2 // "You may not report a god or gamemaster."
	NamelockApproved = 2 // SetNamelock: "This name has already been approved."
	NamelockAlready  = 3 // SetNamelock: "This player has already been reported."
	BanishAlready    = 3 // BanishAccount: "has already been banished"
	ReportAlready    = 2 // ReportStatement: "Statement has already been reported."
)

// target lê o punido pelo nome e diz se ele é imune (NO_BANISHMENT na
// conta ou no personagem: os deuses e os gamemasters).
func (s *Service) target(name string) (account.Character, account.Account, bool, error) {
	c, err := s.Store.CharacterByName(name)
	if err != nil {
		return c, account.Account{}, false, err
	}
	a, err := s.Store.Account(c.Account)
	if err != nil {
		return c, a, false, err
	}
	immune := account.HasRight(rightsOf(&a, &c, s.Now()), RightNoBanish)
	return c, a, immune, nil
}

func (s *Service) punish(kind punishment.Kind, c account.Character, p Penalty, ip string, until int64, final bool) (uint32, error) {
	return s.Store.AddPunishment(punishment.Punishment{Kind: kind, Account: c.Account, Character: c.ID, IP: ip,
		Gamemaster: p.Gamemaster, Reason: p.Reason, Comment: p.Comment, Time: s.Now(), Until: until, FinalWarning: final})
}

// banish bane a conta do personagem pela escala.
func (s *Service) banish(c account.Character, p Penalty, finalRequested bool) (uint32, int, bool, error) {
	prev, err := s.Store.Punishments(punishment.AccountBanishment, c.Account, 0, "")
	if err != nil {
		return 0, 0, false, err
	}
	hadFinal := false
	for _, b := range prev {
		hadFinal = hadFinal || b.FinalWarning
	}
	days, final := punishment.NextBanishment(len(prev), hadFinal, finalRequested)
	n, err := s.punish(punishment.AccountBanishment, c, p, "", punishment.Until(days, s.Now()), final)
	return n, days, final, err
}

// SetNotation anota o personagem; a quinta anotação bane a conta.
func (s *Service) SetNotation(p Penalty) (uint32, Result) {
	c, _, immune, err := s.target(p.Name)
	switch {
	case errors.Is(err, port.ErrNotFound):
		return 0, refuse(PunishNoPlayer)
	case err != nil:
		return 0, failed
	case immune:
		return 0, refuse(PunishImmune)
	}
	n, err := s.punish(punishment.Notation, c, p, "", 0, false)
	if err != nil {
		return 0, failed
	}
	notes, err := s.Store.Punishments(punishment.Notation, 0, c.ID, "")
	if err != nil {
		return 0, failed
	}
	if len(notes)%punishment.NotationsForBanishment == 0 {
		if _, _, _, err := s.banish(c, p, false); err != nil {
			return 0, failed
		}
	}
	return n, ok
}

// SetNamelock bloqueia o nome. [escolha] o nome de um imune conta como
// "já aprovado" (2).
func (s *Service) SetNamelock(p Penalty) Result {
	c, _, immune, err := s.target(p.Name)
	switch {
	case errors.Is(err, port.ErrNotFound):
		return refuse(PunishNoPlayer)
	case err != nil:
		return failed
	case immune:
		return refuse(NamelockApproved)
	case c.Namelock:
		return refuse(NamelockAlready)
	}
	if _, err := s.punish(punishment.Namelock, c, p, "", 0, false); err != nil {
		return failed
	}
	c.Namelock = true
	return s.result(s.Store.SaveCharacter(c))
}

// Banishment é a resposta do BanishAccount.
type Banishment struct {
	Number       uint32
	Days         int
	FinalWarning bool
}

// BanishAccount bane a conta do personagem.
func (s *Service) BanishAccount(p Penalty, finalRequested bool) (Banishment, Result) {
	c, a, immune, err := s.target(p.Name)
	switch {
	case errors.Is(err, port.ErrNotFound):
		return Banishment{}, refuse(PunishNoPlayer)
	case err != nil:
		return Banishment{}, failed
	case immune:
		return Banishment{}, refuse(PunishImmune)
	}
	active, err := s.activePunishment(punishment.AccountBanishment, a.Number, 0, "", s.Now())
	switch {
	case err != nil:
		return Banishment{}, failed
	case active:
		return Banishment{}, refuse(BanishAlready)
	}
	n, days, final, err := s.banish(c, p, finalRequested)
	if err != nil {
		return Banishment{}, failed
	}
	return Banishment{Number: n, Days: days, FinalWarning: final}, ok
}

// BanishIPAddress bane o IP do personagem (o que o jogo mandou; sem ele, o
// último do banco).
func (s *Service) BanishIPAddress(p Penalty) Result {
	c, _, immune, err := s.target(p.Name)
	switch {
	case errors.Is(err, port.ErrNotFound):
		return refuse(PunishNoPlayer)
	case err != nil:
		return failed
	case immune:
		return refuse(PunishImmune)
	}
	ip := p.IP
	if ip == "" {
		ip = c.LastIP
	}
	_, err = s.punish(punishment.IPBanishment, c, p, ip, 0, false)
	return s.result(err)
}

// ReportStatement guarda a denúncia da fala.
func (s *Service) ReportStatement(gamemaster uint32, name, reason, comment string, number, statement uint32,
	lines []port.StatementLine) Result {
	c, err := s.Store.CharacterByName(name)
	if errors.Is(err, port.ErrNotFound) {
		return refuse(PunishNoPlayer)
	} else if err != nil {
		return failed
	}
	r := port.Report{Gamemaster: gamemaster, Reported: c.ID, Reason: reason, Comment: comment, Punishment: number,
		Statement: statement, Time: s.Now(), Lines: lines}
	err = s.Store.AddReport(r)
	if errors.Is(err, port.ErrExists) {
		return refuse(ReportAlready)
	}
	return s.result(err)
}

// ---- as casas ----

// FinishAuctions encerra os leilões vencidos.
func (s *Service) FinishAuctions() ([]port.Auction, Result) {
	as, err := s.Store.FinishAuctions(s.World, s.Now())
	return as, s.result(err)
}

// TransferHouses tira as transferências pendentes.
func (s *Service) TransferHouses() ([]port.Transfer, Result) {
	ts, err := s.Store.TakeTransfers(s.World)
	return ts, s.result(err)
}

// EvictFreeAccounts são as casas cujos donos não têm premium.
func (s *Service) EvictFreeAccounts() ([]port.HouseOwner, Result) {
	return s.evict(func(c account.Character, a account.Account, err error) bool {
		return err == nil && !a.Premium(s.Now())
	})
}

// EvictDeletedCharacters são as casas cujos donos foram apagados (ou não
// existem).
func (s *Service) EvictDeletedCharacters() ([]port.HouseOwner, Result) {
	return s.evict(func(c account.Character, _ account.Account, err error) bool {
		return errors.Is(err, port.ErrNotFound) || err == nil && c.Deleted
	})
}

func (s *Service) evict(test func(account.Character, account.Account, error) bool) ([]port.HouseOwner, Result) {
	owners, err := s.Store.HouseOwners(s.World)
	if err != nil {
		return nil, failed
	}
	var out []port.HouseOwner
	for _, o := range owners {
		c, err := s.Store.CharacterByID(o.Owner)
		var a account.Account
		if err == nil {
			a, err = s.Store.Account(c.Account)
		}
		if err != nil && !errors.Is(err, port.ErrNotFound) {
			return nil, failed
		}
		if test(c, a, err) {
			out = append(out, o)
		}
	}
	return out, ok
}

// GuildHouse é uma casa de guilda e o líder que o jogo conhece.
type GuildHouse struct {
	House  uint16
	Leader uint32
}

// EvictExGuildleaders são as casas de guilda cujo dono não está mais numa
// guilda. [escolha] o banco não guarda os postos das guildas: sem guilda
// (ou sem personagem) é quem não lidera mais.
func (s *Service) EvictExGuildleaders(houses []GuildHouse) ([]uint16, Result) {
	var out []uint16
	for _, h := range houses {
		c, err := s.Store.CharacterByID(h.Leader)
		if err != nil && !errors.Is(err, port.ErrNotFound) {
			return nil, failed
		}
		if err != nil || c.Deleted || c.Guild == "" {
			out = append(out, h.House)
		}
	}
	return out, ok
}

// SetHouseOwner põe ou troca o dono.
func (s *Service) SetHouseOwner(house uint16, owner uint32, paidUntil int64) Result {
	return s.result(s.Store.SetHouseOwner(s.World, house, owner, paidUntil))
}

// DeleteHouseOwner tira o dono.
func (s *Service) DeleteHouseOwner(house uint16) Result {
	return s.result(s.Store.DeleteHouseOwner(s.World, house))
}

// GetHouseOwners são os donos.
func (s *Service) GetHouseOwners() ([]port.HouseOwner, Result) {
	os, err := s.Store.HouseOwners(s.World)
	return os, s.result(err)
}

// GetAuctions são as casas em leilão.
func (s *Service) GetAuctions() ([]port.Auction, Result) {
	as, err := s.Store.Auctions(s.World)
	return as, s.result(err)
}

// StartAuction abre o leilão por 7 dias.
func (s *Service) StartAuction(house uint16) Result {
	return s.result(s.Store.StartAuction(s.World, house, s.Now()+auctionDays*secondsPerDay))
}

// InsertHouses troca as casas do mundo.
func (s *Service) InsertHouses(houses []port.House) Result {
	return s.result(s.Store.ReplaceHouses(s.World, houses))
}

// ExcludeFromAuctions tira os lances do personagem.
func (s *Service) ExcludeFromAuctions(id uint32) Result {
	return s.result(s.Store.ExcludeFromAuctions(id))
}

// CancelHouseTransfer cancela a transferência pendente.
func (s *Service) CancelHouseTransfer(house uint16) Result {
	return s.result(s.Store.CancelTransfer(s.World, house))
}
