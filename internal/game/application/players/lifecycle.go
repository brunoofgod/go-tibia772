package players

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
)

// Module são as partes do módulo de jogadores que o jogo liga e desliga:
// a lista dos que estão no jogo, o pool dos dados carregados e o índice
// dos nomes.
type Module struct {
	List   *player.List
	Pool   *player.Pool
	Index  *player.Index
	Dir    port.PlayerDirectory // para o índice
	Rights player.Rights
	Order  player.ListOrder // PlayerlistOrder (writer.c)
	Now    func() int64
	Log    Log
}

// Init liga o módulo: a lista vazia, o pool vazio, a lista mandada (sem
// ninguém) e o índice montado.
// origin: InitPlayer @0x080af800 (crplayer.c)
func (m *Module) Init() {
	m.List.Players = nil
	m.Pool.Init()
	m.List.CreateList(true, m.Rights, m.Order, m.Now)
	InitIndex(m.Index, m.Dir, m.Log)
}

// Exit desliga o módulo: os dados do pool gravados e a lista mandada vazia
// (com n -1).
// origin: ExitPlayer @0x080af860 (crplayer.c)
func (m *Module) Exit() {
	m.Pool.Exit()
	m.List.CreateList(false, m.Rights, m.Order, m.Now)
}
