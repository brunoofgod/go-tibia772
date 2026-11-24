package port

import "github.com/brunoofgod/go-tibia772/internal/game/domain/world"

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
}
