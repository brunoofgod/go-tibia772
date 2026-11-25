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
