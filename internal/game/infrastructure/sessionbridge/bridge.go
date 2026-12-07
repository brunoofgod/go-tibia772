// Package sessionbridge: a ponte game → session (ADR-004, ADR-008): as
// portas do jogo que falam com o QueryManager (a configuração do mundo, a
// conexão do writer, as casas e o índice dos jogadores), ligadas ao cliente
// verificado do query.c (session/interfaces/querymanager). O transporte
// (local, até o QueryManager embutido, ou TCP) é escolhido por quem monta.
//
// Módulo game, camada infrastructure (4: drivers e pontes entre módulos).
//
// Origem no binário original: as chamadas a TQueryManagerConnection em
// main.c, writer.c, houses.c e crplayer.c.
package sessionbridge

import (
	"errors"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
)

// ErrQuery é a consulta que o QueryManager não respondeu.
var ErrQuery = errors.New("consulta ao QueryManager falhou")

const (
	minBuffer    = 0x4000
	houseBytes   = 600 // o que cada casa ocupa no insertHouses (houses.c)
	playerBuffer = 0x80000
)

// Bridge abre as conexões do jogo com o QueryManager.
type Bridge struct {
	Config *querymanager.Config
	Env    querymanager.Env
	OS     querymanager.OS
}

// Connect abre uma conexão com o buffer de size bytes.
//
// origin: TQueryManagerConnection::TQueryManagerConnection @0x080e0250 (query.c)
func (b *Bridge) Connect(size int32) *Conn {
	return &Conn{c: querymanager.NewConnection(size, b.Config, b.Env, b.OS)}
}

// Conn é uma conexão: a do LoadWorldConfig e a da thread de escrita.
type Conn struct{ c *querymanager.Connection }

var (
	_ gameloop.WorldConfigConn   = (*Conn)(nil)
	_ filestore.WriterConnection = (*Conn)(nil)
)

// Connected diz se a conexão existe.
func (c *Conn) Connected() bool { return c.c.Socket >= 0 }

// Close é o destrutor.
func (c *Conn) Close() { c.c.Close() }

// LoadWorldConfig é o loadWorldConfig.
func (c *Conn) LoadWorldConfig(w *gameloop.WorldConfig) int32 {
	var q querymanager.WorldConfig
	if r := c.c.LoadWorldConfig(&q); r != 0 {
		return r
	}
	*w = gameloop.WorldConfig{WorldType: q.Type, RebootTime: q.RebootTime, IP: q.Address, Port: q.Port,
		MaxPlayers: q.MaxPlayers, PremiumPlayerBuffer: q.PremiumBuffer, MaxNewbies: q.MaxNewbies,
		PremiumNewbieBuffer: q.PremiumNewbies}
	return 0
}

// ClearIsOnline é o clearIsOnline.
func (c *Conn) ClearIsOnline(n *int32) int32 { return c.c.ClearIsOnline(n) }

// LogoutGame é o logoutGame.
func (c *Conn) LogoutGame(id uint32, level int32, profession, residence string, lastLogin, tutorPoints int32) int32 {
	return c.c.LogoutGame(id, level, profession, residence, lastLogin, tutorPoints)
}

// CreatePlayerlist é o createPlayerlist (n < 0: sem lista).
func (c *Conn) CreatePlayerlist(n int32, names []string, levels []int32, professions []string, record *bool) int32 {
	var ps []querymanager.OnlinePlayer
	for i := int32(0); i < n; i++ {
		ps = append(ps, querymanager.OnlinePlayer{Name: names[i], Level: levels[i], Profession: professions[i]})
	}
	return c.c.CreatePlayerlist(n, ps, record)
}

// LogKilledCreatures é o logKilledCreatures.
func (c *Conn) LogKilledCreatures(n int32, names []string, killed, killers []int32) int32 {
	rs := make([]querymanager.KilledCreature, max(n, 0))
	for i := range rs {
		rs[i] = querymanager.KilledCreature{Name: names[i], Killed: killed[i], Killer: killers[i]}
	}
	return c.c.LogKilledCreatures(rs)
}

func punishment(name, ip, reason, comment string) *querymanager.Punishment {
	return &querymanager.Punishment{Name: name, IP: ip, Reason: reason, Comment: comment}
}

// SetNotation é o setNotation.
func (c *Conn) SetNotation(gm uint32, name, ip, reason, comment string, number *uint32) int32 {
	return c.c.SetNotation(gm, punishment(name, ip, reason, comment), number)
}

// SetNamelock é o setNamelock.
func (c *Conn) SetNamelock(gm uint32, name, ip, reason, comment string) int32 {
	return c.c.SetNamelock(gm, punishment(name, ip, reason, comment))
}

// BanishAccount é o banishAccount.
func (c *Conn) BanishAccount(gm uint32, name, ip, reason, comment string, final *bool, days *int32, number *uint32) int32 {
	return c.c.BanishAccount(gm, punishment(name, ip, reason, comment), final, days, number)
}

// ReportStatement é o reportStatement.
func (c *Conn) ReportStatement(gm uint32, name, reason, comment string, number, statementID uint32, n int32,
	ids, times, characters []uint32, channels []string, texts []string) int32 {
	st := make([]querymanager.Statement, max(n, 0))
	for i := range st {
		st[i] = querymanager.Statement{ID: ids[i], Time: times[i], Character: characters[i], Channel: channels[i], Text: texts[i]}
	}
	return c.c.ReportStatement(gm, name, reason, comment, number, statementID, st)
}

// BanishIPAddress é o banishIPAddress.
func (c *Conn) BanishIPAddress(gm uint32, name, ip, reason, comment string) int32 {
	return c.c.BanishIPAddress(gm, punishment(name, ip, reason, comment))
}

// LogCharacterDeath é o logCharacterDeath.
func (c *Conn) LogCharacterDeath(id uint32, level int32, offender uint32, remark string, unjustified bool, time int32) int32 {
	return c.c.LogCharacterDeath(id, level, offender, remark, unjustified, time)
}

// AddBuddy é o addBuddy.
func (c *Conn) AddBuddy(account, buddy uint32) int32 { return c.c.AddBuddy(account, buddy) }

// RemoveBuddy é o removeBuddy.
func (c *Conn) RemoveBuddy(account, buddy uint32) int32 { return c.c.RemoveBuddy(account, buddy) }

// DecrementIsOnline é o decrementIsOnline.
func (c *Conn) DecrementIsOnline(id uint32) int32 { return c.c.DecrementIsOnline(id) }

// Houses é o banco de casas (houses.c abre uma conexão por consulta).
type Houses struct{ B *Bridge }

var _ port.HouseDirectory = Houses{}

// InsertHouses é o insertHouses.
func (h Houses) InsertHouses(houses []port.HouseRecord) error {
	c := h.B.Connect(max(minBuffer, int32(len(houses))*houseBytes))
	defer c.Close()
	if !c.Connected() {
		return ErrQuery
	}
	rs := make([]querymanager.HouseRecord, len(houses))
	for i, x := range houses {
		rs[i] = querymanager.HouseRecord{ID: x.ID, Name: x.Name, Rent: x.Rent, Description: x.Description, Size: x.Size,
			X: x.Center.X, Y: x.Center.Y, Z: x.Center.Z, Town: x.Town, GuildHouse: x.GuildHouse}
	}
	if c.c.InsertHouses(rs) != 0 {
		return ErrQuery
	}
	return nil
}

// GetHouseOwners é o getHouseOwners (até capacity casas).
func (h Houses) GetHouseOwners(capacity int) ([]port.HouseOwner, error) {
	c := h.B.Connect(minBuffer)
	defer c.Close()
	if !c.Connected() {
		return nil, ErrQuery
	}
	n := int32(capacity)
	deals := make([]querymanager.HouseDeal, capacity)
	if c.c.GetHouseOwners(&n, deals) != 0 {
		return nil, ErrQuery
	}
	out := make([]port.HouseOwner, n)
	for i := range out {
		out[i] = port.HouseOwner{HouseID: deals[i].House, OwnerID: deals[i].CharacterID, OwnerName: deals[i].Name,
			PaidUntil: deals[i].Price}
	}
	return out, nil
}

// Players é o banco de personagens do índice (InitPlayerIndex).
type Players struct{ B *Bridge }

var _ port.PlayerDirectory = Players{}

// Connect abre a conexão do índice.
func (p Players) Connect() (port.PlayerQuery, bool) {
	c := p.B.Connect(playerBuffer)
	if !c.Connected() {
		c.Close()
		return nil, false
	}
	return playerQuery{c}, true
}

type playerQuery struct{ c *Conn }

// LoadPlayers é o loadPlayers.
func (q playerQuery) LoadPlayers(minID uint32) ([]player.IndexEntry, error) {
	names, ids := make([]string, port.PlayerPageSize), make([]uint32, port.PlayerPageSize)
	var n int32
	if q.c.c.LoadPlayers(minID, &n, names, ids) != 0 {
		return nil, ErrQuery
	}
	out := make([]player.IndexEntry, n)
	for i := range out {
		out[i] = player.IndexEntry{Name: names[i], CharacterID: ids[i]}
	}
	return out, nil
}

func (q playerQuery) Close() { q.c.Close() }

var _ port.HouseAuctions = Houses{}

// with abre uma conexão para uma consulta das casas (houses.c abre uma
// por função) e a fecha no fim; sem conexão, ErrQuery.
func (h Houses) with(size int32, f func(c *querymanager.Connection) int32) error {
	c := h.B.Connect(max(minBuffer, size))
	defer c.Close()
	if !c.Connected() || f(c.c) != 0 {
		return ErrQuery
	}
	return nil
}

func dealSize(capacity int) int32 { return int32(capacity) * houseBytes }

// FinishAuctions é o finishAuctions.
func (h Houses) FinishAuctions(capacity int) ([]port.AuctionResult, error) {
	deals, n := make([]querymanager.HouseDeal, capacity), int32(capacity)
	err := h.with(dealSize(capacity), func(c *querymanager.Connection) int32 { return c.FinishAuctions(&n, deals) })
	if err != nil {
		return nil, err
	}
	out := make([]port.AuctionResult, n)
	for i := range out {
		out[i] = port.AuctionResult{HouseID: deals[i].House, CharacterID: deals[i].CharacterID, Name: deals[i].Name,
			Price: deals[i].Price}
	}
	return out, nil
}

// ExcludeFromAuctions é o excludeFromAuctions.
func (h Houses) ExcludeFromAuctions(character uint32, banish bool) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.ExcludeFromAuctions(character, banish) })
}

// TransferHouses é o transferHouses.
func (h Houses) TransferHouses(capacity int) ([]port.HouseTransfer, error) {
	deals, n := make([]querymanager.HouseDeal, capacity), int32(capacity)
	err := h.with(dealSize(capacity), func(c *querymanager.Connection) int32 { return c.TransferHouses(&n, deals) })
	if err != nil {
		return nil, err
	}
	out := make([]port.HouseTransfer, n)
	for i := range out {
		out[i] = port.HouseTransfer{HouseID: deals[i].House, NewOwner: deals[i].CharacterID, Name: deals[i].Name,
			Price: deals[i].Price}
	}
	return out, nil
}

// CancelHouseTransfer é o cancelHouseTransfer.
func (h Houses) CancelHouseTransfer(house uint16) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.CancelHouseTransfer(house) })
}

// EvictFreeAccounts é o evictFreeAccounts.
func (h Houses) EvictFreeAccounts(capacity int) ([]port.HouseEviction, error) {
	ev, n := make([]querymanager.HouseEviction, capacity), int32(capacity)
	err := h.with(dealSize(capacity), func(c *querymanager.Connection) int32 { return c.EvictFreeAccounts(&n, ev) })
	if err != nil {
		return nil, err
	}
	out := make([]port.HouseEviction, n)
	for i := range out {
		out[i] = port.HouseEviction{HouseID: ev[i].House, OwnerID: ev[i].Owner}
	}
	return out, nil
}

// EvictDeletedCharacters é o evictDeletedCharacters.
func (h Houses) EvictDeletedCharacters(capacity int) ([]uint16, error) {
	ids, n := make([]uint16, capacity), int32(capacity)
	err := h.with(dealSize(capacity), func(c *querymanager.Connection) int32 { return c.EvictDeletedCharacters(&n, ids) })
	if err != nil {
		return nil, err
	}
	return ids[:n], nil
}

// EvictExGuildleaders é o evictExGuildleaders.
func (h Houses) EvictExGuildleaders(houses []port.HouseEviction, capacity int) ([]uint16, error) {
	ids := make([]uint16, max(len(houses), capacity))
	leaders := make([]uint32, len(houses))
	for i, x := range houses {
		ids[i], leaders[i] = x.HouseID, x.OwnerID
	}
	var count int32
	err := h.with(dealSize(len(houses)), func(c *querymanager.Connection) int32 {
		return c.EvictExGuildleaders(int32(len(houses)), &count, ids, leaders)
	})
	if err != nil {
		return nil, err
	}
	return ids[:count], nil
}

// GetAuctions é o getAuctions.
func (h Houses) GetAuctions(capacity int) ([]uint16, error) {
	ids, n := make([]uint16, capacity), int32(capacity)
	err := h.with(dealSize(capacity), func(c *querymanager.Connection) int32 { return c.GetAuctions(&n, ids) })
	if err != nil {
		return nil, err
	}
	return ids[:n], nil
}

// StartAuction é o startAuction.
func (h Houses) StartAuction(house uint16) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.StartAuction(house) })
}

// InsertHouseOwner é o insertHouseOwner.
func (h Houses) InsertHouseOwner(house uint16, owner uint32, paidUntil int32) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.InsertHouseOwner(house, owner, paidUntil) })
}

// UpdateHouseOwner é o updateHouseOwner.
func (h Houses) UpdateHouseOwner(house uint16, owner uint32, paidUntil int32) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.UpdateHouseOwner(house, owner, paidUntil) })
}

// DeleteHouseOwner é o deleteHouseOwner.
func (h Houses) DeleteHouseOwner(house uint16) error {
	return h.with(0, func(c *querymanager.Connection) int32 { return c.DeleteHouseOwner(house) })
}
