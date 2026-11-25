package port

import "github.com/brunoofgod/go-tibia772/internal/game/domain/player"

// PlayerPageSize é quantos personagens LoadPlayers devolve no máximo.
const PlayerPageSize = 10000

// PlayerDirectory é o banco de personagens no QueryManager.
//
// origin: TQueryManagerConnection (query.c), métodos de personagens
type PlayerDirectory interface {
	// Connect abre uma conexão nova; false se não conseguiu.
	//
	// origin: TQueryManagerConnection::TQueryManagerConnection @0x080e0310 (query.c)
	Connect() (PlayerQuery, bool)
}

// PlayerQuery é uma conexão aberta com o banco de personagens.
type PlayerQuery interface {
	// LoadPlayers devolve até PlayerPageSize personagens com ID >= minID,
	// em ordem de ID.
	//
	// origin: TQueryManagerConnection::loadPlayers @0x080e6590 (query.c)
	LoadPlayers(minID uint32) ([]player.IndexEntry, error)
	// Close fecha a conexão.
	Close()
}
