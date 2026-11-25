package players

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
)

// Log recebe as mensagens do original: Error é o error() e Print o print().
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// InitIndex monta o índice de nomes com todos os personagens do banco, de
// PlayerPageSize em PlayerPageSize.
//
// QUIRK: uma página cheia pede a seguinte, mesmo que não haja mais nenhum
// personagem ("0 Spielernamen geladen."). Sem conexão, a conexão do
// original vaza.
//
// origin: InitPlayerIndex @0x080a8d80 (crplayer.c)
func InitIndex(idx *player.Index, dir port.PlayerDirectory, log Log) {
	idx.Reset()
	qm, ok := dir.Connect()
	if !ok {
		log.Error("InitPlayerIndex: Kann nicht zum Query-Manager verbinden.\n")
		return
	}
	defer qm.Close()
	var minID uint32
	for {
		page, err := qm.LoadPlayers(minID)
		if err != nil {
			log.Error("InitPlayerIndex: Kann Spielerdaten nicht ermitteln.\n")
			return
		}
		for _, e := range page {
			idx.Insert(e.Name, e.CharacterID)
		}
		log.Print(2, fmt.Sprintf("%d Spielernamen geladen.\n", len(page)))
		if len(page) < port.PlayerPageSize {
			return
		}
		minID = page[port.PlayerPageSize-1].CharacterID + 1
	}
}
