// Package creatures liga e desliga o módulo das criaturas (crmain.c).
package creatures

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Module é o que InitCr e ExitCr ligam e desligam: o registro das
// criaturas, as estatísticas de mortes e os passos dos outros módulos
// (as raças, as invasões, os jogadores, os NPCs e monstros), que podem
// falhar ao carregar.
type Module struct {
	Config   world.Config
	Store    *world.Store
	Log      creature.Log
	Registry *creature.Registry // criado por Init
	Kills    *creature.KillStatistics

	LoadRaces, LoadRaids         func() error // monsterscript
	InitPlayer, ExitPlayer       func()       // players.Module
	InitNonplayer, ExitNonplayer func()       // crnonpl.c
	WriteKills                   func()       // KillStatistics.Write
}

// Init liga o módulo: o registro (as cadeias por bloco e o próximo ID), as
// raças, as invasões, a lista vazia, os jogadores, os NPCs e monstros e as
// estatísticas zeradas. Uma falha ao carregar para tudo (o original lança
// para main).
//
// origin: InitCr @0x080a50f0 (crmain.c)
func (m *Module) Init() error {
	m.Registry = creature.NewRegistry(m.Config, m.Store, m.Log)
	if err := m.LoadRaces(); err != nil {
		return err
	}
	if err := m.LoadRaids(); err != nil {
		return err
	}
	m.Registry.List = nil
	m.InitPlayer()
	m.InitNonplayer()
	m.Kills.Init()
	return nil
}

// Exit desliga o módulo: as estatísticas gravadas, os jogadores e os NPCs
// e monstros (as cadeias são soltas pelo coletor).
//
// origin: ExitCr @0x080a51f0 (crmain.c)
func (m *Module) Exit() {
	m.WriteKills()
	m.ExitPlayer()
	m.ExitNonplayer()
}
