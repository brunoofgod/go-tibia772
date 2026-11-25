package housefile

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// ErrCannotInitHouses é a exceção do original quando um passo do início
// das casas lança um RESULT.
var ErrCannotInitHouses = errors.New("Cannot initialize houses")

// InitHouses carrega as áreas, as casas e os donos e faz os leilões, as
// transferências, os aluguéis e os novos leilões. Um RESULT (o erro de um
// depot) é registrado e vira ErrCannotInitHouses; os erros de arquivo
// passam direto.
//
// origin: InitHouses @0x08066f30 (houses.c)
func InitHouses(f Files, dataPath string, reg *house.Registry, st *world.Store, qm port.HouseDirectory,
	beds port.BedUser, rents *housing.Rents) error {
	err := func() error {
		if err := LoadAreas(f, dataPath, reg); err != nil {
			return err
		}
		if err := LoadHouses(f, dataPath, reg, st, qm); err != nil {
			return err
		}
		if err := LoadOwners(f, dataPath, reg, st, qm, beds); err != nil {
			return err
		}
		if err := rents.FinishAuctions(); err != nil {
			return err
		}
		if err := rents.CollectRents(); err != nil {
			return err
		}
		rents.StartAuctions()
		return nil
	}()
	var res result.Result
	if errors.As(err, &res) {
		f.Log.Error(fmt.Sprintf("InitHouses: Exception %d.\n", int32(res)))
		return ErrCannotInitHouses
	}
	return err
}
