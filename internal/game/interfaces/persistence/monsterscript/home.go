package monsterscript

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/npcscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// HomeEnv é o mundo da carga dos ninhos.
type HomeEnv interface {
	monster.HomeEnv
	Script() script.Env
	IsOnMap(x, y, z int32) bool
}

const printLevelBasic = 1

// LoadMonsterhomes lê <dataPath>/monster.db (até a raça 0: a raça, x, y,
// z, o raio, o máximo e o tempo de regeneração; fora do mapa, só o aviso),
// cria os monstros iniciais e começa as contagens. Um erro do script volta
// como o texto da exceção (o que foi lido fica).
//
// origin: LoadMonsterhomes @0x080b5800 (crnonpl.c)
func LoadMonsterhomes(dataPath string, homes *monster.Monsterhomes, list *npc.Nonplayers, env HomeEnv) error {
	env.Print(printLevelBasic, "Initialisiere Monsterhomes ...\n")
	r := script.NewReader(env.Script())
	err := script.Catch(func() {
		r.Open(dataPath + "/monster.db")
		homes.Homes = homes.Homes[:0]
		for {
			race := r.ReadNumber()
			if race == 0 {
				break
			}
			// o elemento do vetor é reaproveitado (o que não for lido fica)
			n := len(homes.Homes)
			if n < cap(homes.Homes) {
				homes.Homes = homes.Homes[:n+1]
			} else {
				homes.Homes = append(homes.Homes, monster.Monsterhome{})
			}
			mh := &homes.Homes[n]
			mh.Race = race
			mh.X = r.ReadNumber()
			mh.Y = r.ReadNumber()
			mh.Z = r.ReadNumber()
			if !env.IsOnMap(mh.X, mh.Y, mh.Z) {
				env.Print(printLevelBasic, fmt.Sprintf("WARNUNG: Monsterhome [%d,%d,%d] befindet sich au\xdferhalb der Karte.\n",
					mh.X, mh.Y, mh.Z))
			}
			mh.Radius = r.ReadNumber()
			mh.MaxMonsters = r.ReadNumber()
			mh.ActMonsters = 0
			mh.RegenerationTime = r.ReadNumber()
			mh.Timer = 0
		}
		env.Print(printLevelBasic, fmt.Sprintf("%d Monsterhomes geladen.\n", len(homes.Homes)))
		r.Close()
		homes.SpawnAll(list, env)
	})
	r.Destroy()
	return err
}

// InitNonplayer começa os NPCs e os monstros: a lista vazia, os NPCs de
// npcDir e os ninhos. A NodeTable do banco de regras não existe aqui.
//
// origin: InitNonplayer @0x080bc660 (crnonpl.c)
func InitNonplayer(npcDir, dataPath string, homes *monster.Monsterhomes, list *npc.Nonplayers, npcEnv npcscript.Env,
	env HomeEnv) error {
	env.Print(printLevelBasic, "Initializing Nonplayers ...\n")
	list.List, list.Current = nil, 0
	if _, err := npcscript.InitNPCs(npcDir, list, npcEnv); err != nil {
		return err
	}
	return LoadMonsterhomes(dataPath, homes, list, env)
}
