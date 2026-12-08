package realm

import (
	"fmt"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/application/creatures"
	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/application/players"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/sessionbridge"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/characterfile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
)

// O módulo das criaturas no boot (InitCr de crmain.c): as raças, as
// invasões, os jogadores (a lista, o pool e o índice), os NPCs e os ninhos
// (com os monstros iniciais). Os adaptadores das criaturas ficam aqui; os
// métodos que o boot ainda não chama vêm de stubs_gen.go (um panic que
// nomeia a porta).

// notWired é a mensagem do panic de uma porta ainda não ligada.
func notWired(port string) string { return "porta não ligada no runtime: " + port }

// creatureState são as globais das criaturas.
type creatureState struct {
	Registry   *creature.Registry
	Races      *creature.Races
	RaidQueue  creature.RaidQueue
	Kills      creature.KillStatistics
	Nonplayers npc.Nonplayers
	Homes      monster.Monsterhomes
	Players    *players.Module
	Cr         *creatures.Module
	Random     *glibcrand.Source
	op         *itemaction.Operator
	// WorldType é o tipo do mundo (0 normal, 1 sem PvP, 2 PvP enforced).
	WorldType int32
	// Milliseconds é o ServerMilliseconds (main.c).
	Milliseconds uint32
	// Beat é a batida do relógio em milissegundos (o .tibia).
	Beat int32
	// as casas
	Houses *house.Registry
	Rents  *housing.Rents
}

// random é o random(min, max) do original (utils.c) sobre o rand da glibc.
func (r *Realm) random(min, max int32) int32 { return kernel.RandomBetween(r.Random, min, max) }

func (r *Realm) now32() int32 { return int32(r.now().Unix()) }

// raids é o leitor das invasões (crmain.c).
func (r *Realm) raids() *monsterscript.Raids {
	return &monsterscript.Raids{Path: r.Path(r.Config.MonsterPath), Env: r.Script, List: listDir,
		Types: r.Catalog, Strings: r.Strings, Queue: &r.RaidQueue, Log: r.Log, Now: r.now32, RealTime: r.realTime,
		RebootTime: r.RebootTime, Round: func() uint32 { return r.Round }, Random: r.random}
}

// initCr é o InitCr.
//
// origin: InitCr @0x080a50f0 (crmain.c)
func (r *Realm) initCr() error {
	if r.Random == nil {
		r.Random = glibcrand.New(uint32(r.now().Unix()))
	}
	r.Races = creature.NewRaces(r.Catalog, r.Log)
	r.Players = &players.Module{
		List: &player.List{Mutex: &sync.Mutex{}, Log: gameLog{r}},
		Pool: &player.Pool{Log: gameLog{r}, Mutex: &sync.Mutex{},
			Storage: characterfile.Storage{Files: characterfile.Files{Env: r.Script, Exists: fileExists,
				Remove: removeFile, Log: r.Log.Error, Now: r.now32}, UserPath: r.Path(r.Config.UserPath), Catalog: r.Catalog},
			Thread: r.Threads.Pid, // o getpid() de quem chama
			Delay: func(s, ms int32) {
				time.Sleep(time.Duration(s)*time.Second + time.Duration(ms)*time.Millisecond)
			},
			SendMails: func(*player.Data) {}, // as cartas guardadas (R7)
			Now:       r.now32,
		},
		Index:  &player.Index{Log: r.Log},
		Dir:    sessionbridge.Players{B: r.QM},
		Rights: playerRights{r},
		Order:  r.playerlistOrder,
		Now:    func() int64 { return r.now().Unix() },
		Log:    gameLog{r},
	}
	r.PlayerPool = r.Players.Pool
	r.Cr = &creatures.Module{
		Config: r.MapConfig, Store: r.Store, Log: r.Log, Kills: &r.Kills,
		LoadRaces: (&monsterscript.Races{Path: r.Path(r.Config.MonsterPath), Env: r.Script, List: listDir,
			Types: r.Catalog, Strings: r.Strings, Races: r.Races, Log: r.Log}).LoadAll,
		LoadRaids:  r.raids().LoadAll,
		InitPlayer: r.Players.Init,
		ExitPlayer: func() { r.syncOnline(); r.Players.Exit() }, // a vista da lista em dia
		InitNonplayer: func() {
			r.Registry = r.Cr.Registry // criado no começo do InitCr
			err := monsterscript.InitNonplayer(r.Path(r.Config.NPCPath), r.Path(r.Config.DataPath), &r.Homes,
				&r.Nonplayers, npcEnv{r}, homeEnv{r})
			if err != nil {
				r.Log.Error(fmt.Sprintf("InitNonplayer: %s\n", err))
			}
		},
		ExitNonplayer: func() { r.Nonplayers.Exit(func(np *npc.Nonplayer) { r.deleteCreature(np.Creature) }) }, // o delete virtual
		WriteKills:    func() { r.Kills.Write(r.Races, r.killOrder) },
	}
	if err := r.Cr.Init(); err != nil {
		return err
	}
	r.Registry = r.Cr.Registry
	if r.Magic != nil {
		r.Magic.Registry = r.Registry // o magic.c usa a lista de criaturas global
	}
	return nil
}

// playerlistOrder é o PlayerlistOrder do writer (sem o writer, nada).
func (r *Realm) playerlistOrder(n int32, names []string, levels, professions []int32) {
	if r.Writer != nil {
		r.Writer.Queues.PlayerlistOrder(n, names, levels, professions)
	}
}

// killOrder é o KillStatisticsOrder do writer.
func (r *Realm) killOrder(names []string, killedPlayers, killedCreatures []int32) {
	if r.Writer != nil {
		r.Writer.Queues.KillStatisticsOrder(int32(len(names)), names, killedPlayers, killedCreatures)
	}
}

// gameLog são as mensagens do jogo: o print, o error() e os logs pelo
// nome (o Log do writer.c, sem o protocolo: nada).
type gameLog struct{ r *Realm }

func (l gameLog) Error(text string)              { l.r.Log.Error(text) }
func (l gameLog) Print(level int32, text string) { l.r.Log.Print(level, text) }
func (l gameLog) Log(file, text string) { // origin: Log @0x08068d70 (writer.c)
	if l.r.Protocol != nil {
		l.r.Protocol.Log(&file, text)
	}
}

// playerRights é o CheckRight dos jogadores.
type playerRights struct{ r *Realm }

// os adaptadores das criaturas no boot; os métodos vêm de stubs_gen.go e
// de creatures_wired.go.
type (
	npcEnv           struct{ r *Realm }
	homeEnv          struct{ r *Realm }
	nonplayerListEnv struct{ r *Realm }
	// skillOwner é o dono dos skills de uma criatura.
	skillOwner struct {
		r *Realm
		c *creature.Creature
	}
)
