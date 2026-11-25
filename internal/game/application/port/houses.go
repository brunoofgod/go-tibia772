package port

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// HouseRecord são os dados fixos de uma casa que o banco de casas recebe
// (o site mostra as casas e os leilões a partir deles).
type HouseRecord struct {
	ID          uint16
	Name        string
	Rent        int32
	Description string
	Size        int32
	Center      world.Point // o centro da casa (não a saída)
	Town        string
	GuildHouse  bool
}

// HouseDirectory é o banco de casas no QueryManager.
//
// origin: TQueryManagerConnection (query.c), métodos de casas
type HouseDirectory interface {
	// InsertHouses grava os dados fixos de todas as casas.
	//
	// origin: TQueryManagerConnection::insertHouses @0x080e5c80 (query.c)
	InsertHouses(houses []HouseRecord) error
	// GetHouseOwners devolve as casas com dono que o banco conhece (no
	// máximo capacity).
	//
	// origin: TQueryManagerConnection::getHouseOwners @0x080e57c0 (query.c)
	GetHouseOwners(capacity int) ([]HouseOwner, error)
}

// HouseOwner é uma casa com dono no banco de casas.
type HouseOwner struct {
	HouseID   uint16
	OwnerID   uint32
	OwnerName string
	PaidUntil int32
}

// BedUser usa um objeto como um jogador usaria (aqui, para tirar quem
// dorme numa cama).
//
// origin: UseObjects @0x0807a9a0 (moveuse.c)
type BedUser interface {
	// UseBed usa a cama; o erro é o RESULT que o original lança.
	UseBed(bed world.Object) error
}

// HouseGuest é um jogador perto de uma casa: o que as regras de acesso
// olham, a criatura no mapa e onde ela está.
//
// origin: TPlayer (crplayer.c): ID, Name, Guild, Rank, CrObject, posX/Y/Z
type HouseGuest struct {
	house.Visitor
	Creature world.Object
	Position world.Point
}

// HousePlayers são as criaturas e as operações sobre elas que a expulsão
// das casas usa (módulos ainda não portados).
type HousePlayers interface {
	// PlayersAround devolve os jogadores a até rx/ry campos de (cx, cy),
	// na ordem em que o mapa os acha.
	//
	// origin: TFindCreatures(rx, ry, cx, cy, FIND_PLAYERS) e GetPlayer (crmain.c, crplayer.c)
	PlayersAround(rx, ry, cx, cy int32) []*HouseGuest
	// EnterHouses é CheckRight(id, ENTER_HOUSES): entra em qualquer casa.
	//
	// origin: CheckRight @0x08071b30 (info.c)
	EnterHouses(id uint32) bool
	// Move leva a criatura para o container dest; o erro é o RESULT.
	//
	// origin: Move(0, obj, dest, -1, false, NONE) @0x08092750 (operate.c)
	Move(creature, dest world.Object) error
	// GraphicalEffect mostra o efeito no lugar do objeto.
	//
	// origin: GraphicalEffect(Object, int) @0x080946f0 (operate.c)
	GraphicalEffect(obj world.Object, effect int32)
}

// AuctionResult é um leilão de casa que terminou: quem ganhou e o lance.
type AuctionResult struct {
	HouseID     uint16
	CharacterID uint32
	Name        string
	Price       int32
}

// HouseTransfer é uma casa que o dono deixou (NewOwner 0) ou passou a
// outro personagem por Price.
type HouseTransfer struct {
	HouseID  uint16
	NewOwner uint32
	Name     string
	Price    int32
}

// HouseEviction é uma casa e o dono dela, para os despejos.
type HouseEviction struct {
	HouseID uint16
	OwnerID uint32
}

// HouseAuctions são os leilões, as transferências e os despejos de casas
// no QueryManager. Cada método devolve erro se a consulta falhou; as
// listas trazem no máximo capacity entradas.
//
// origin: TQueryManagerConnection (query.c), métodos de leilões e aluguéis
type HouseAuctions interface {
	FinishAuctions(capacity int) ([]AuctionResult, error)
	// ExcludeFromAuctions impede o personagem de dar lances (banish: por
	// não ter pago um leilão ganho).
	ExcludeFromAuctions(character uint32, banish bool) error
	TransferHouses(capacity int) ([]HouseTransfer, error)
	CancelHouseTransfer(house uint16) error
	// EvictFreeAccounts devolve as casas de contas que deixaram de ser
	// premium, com o dono que o banco conhece.
	EvictFreeAccounts(capacity int) ([]HouseEviction, error)
	EvictDeletedCharacters(capacity int) ([]uint16, error)
	// EvictExGuildleaders devolve, das casas de guilda dadas, as dos donos
	// que não lideram mais a guilda.
	EvictExGuildleaders(houses []HouseEviction, capacity int) ([]uint16, error)
	GetAuctions(capacity int) ([]uint16, error)
	StartAuction(house uint16) error
	InsertHouseOwner(house uint16, owner uint32, paidUntil int32) error
	UpdateHouseOwner(house uint16, owner uint32, paidUntil int32) error
	DeleteHouseOwner(house uint16) error
}
