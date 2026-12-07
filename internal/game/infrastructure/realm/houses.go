package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/sessionbridge"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/housefile"
)

// As casas no boot (InitHouses de houses.c): as áreas, as casas, os donos,
// os leilões que acabaram, as transferências, os aluguéis e os leilões
// novos, com o QueryManager pela ponte.

// bedUser usa a cama como um jogador (UseObjects de moveuse.c), para o
// ClearBeds de owners.dat.
type bedUser struct{ r *Realm }

// houseFiles são os arquivos das casas.
func (r *Realm) houseFiles() housefile.Files {
	return housefile.Files{Env: r.Script, Exists: fileExists, Log: gameLog{r}}
}

// depots é o acesso aos depots dos jogadores (com o Create do operate.c).
func (r *Realm) depots() player.Depots {
	return player.Depots{Store: r.Store, Catalog: r.Catalog, Log: r.Log,
		Create: func(con world.Object, t item.ObjectType) error {
			if _, res := r.operator().Create(con, t, 0); res != result.NoError {
				return res
			}
			return nil
		}}
}

// initHouses é o InitHouses.
//
// origin: InitHouses @0x08066f30 (houses.c)
func (r *Realm) initHouses() error {
	r.Houses = &house.Registry{Log: gameLog{r},
		KickGuests: func(uint16) { panic(notWired("housing.Kicker.KickGuests")) }, // as criaturas na casa (R7)
		// o Change de operate.c; o RESULT que o original lançaria não tem
		// para onde ir nesta assinatura
		Change: func(obj world.Object, a item.InstanceAttribute, v uint32) { r.operator().Change(obj, a, v) },
	}
	qm := sessionbridge.Houses{B: r.QM}
	d := r.depots()
	r.Rents = &housing.Rents{Houses: r.Houses, Store: r.Store, Pool: r.PlayerPool, Depots: d,
		Cleanup: &housing.Cleanup{Houses: r.Houses, Store: r.Store, Catalog: r.Catalog, Pool: r.PlayerPool, Depots: d},
		Money:   housing.Money{Houses: r.Houses, Store: r.Store, Info: r.info()},
		QM:      qm, Owners: qm, World: r.Config.WorldName, Now: r.now32}
	return housefile.InitHouses(r.houseFiles(), r.Path(r.Config.DataPath), r.Houses, r.Store, qm, bedUser{r}, r.Rents)
}

// exitHouses é o ExitHouses: os donos gravados.
//
// origin: ExitHouses (houses.c)
func (r *Realm) exitHouses() {
	if r.Houses != nil {
		housefile.ExitHouses(r.houseFiles(), r.Path(r.Config.DataPath), r.Houses, r.now32())
	}
}

// refresher é o refresh e os patches do mapa (operate.c).
func (r *Realm) refresher() *itemaction.Refresher {
	return &itemaction.Refresher{Op: r.operator(), Config: r.MapConfig,
		DeleteMonster:   func(*creature.Creature) { panic(notWired("TMonster::~TMonster (refresh)")) }, // R6
		LoadSectorOrder: func(x, y, z int32) { r.Reader.Queues.LoadSectorOrder(x, y, z) },              // origin: LoadSectorOrder (reader.c)
		Houses:          r.Rents.Cleanup,
		StartLogout:     func(*creature.Creature, bool, bool) { panic(notWired("TCreature::StartLogout")) }, // R7
	}
}

// applyPatches é o ApplyPatches: os setores e as partes em SAVEPATH.
//
// origin: ApplyPatches @0x08099380 (operate.c)
func (r *Realm) applyPatches() error {
	return r.Sectors.ApplyPatches(r.Store, r.Path(r.Config.SavePath), fileExists, r.refresher().ApplyPatch,
		r.Rents.Cleanup.CleanHouseField)
}
