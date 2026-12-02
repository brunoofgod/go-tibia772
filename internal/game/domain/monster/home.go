package monster

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
)

// Os ninhos (crnonpl.c): os lugares de monster.db onde os monstros de uma
// raça nascem, até um máximo, com o tempo de regeneração.

// Monsterhome é um TMonsterhome.
type Monsterhome struct {
	Race             int32
	X, Y, Z          int32
	Radius           int32
	MaxMonsters      int32
	ActMonsters      int32
	RegenerationTime int32
	Timer            int32 // as voltas até o próximo nascimento (0: parado)
}

// Monsterhomes é o Monsterhome[1..Monsterhomes].
type Monsterhomes struct {
	Homes []Monsterhome // Homes[n-1] é o ninho n
}

// HomeEnv é o mundo dos ninhos.
type HomeEnv interface {
	Env
	Print(level int32, text string)
	NumberOfPlayers() int32 // GetNumberOfPlayers (crplayer.c)
	// FindPlayers é TFindCreatures(rx, ry, x, y, jogadores): os IDs.
	FindPlayers(rx, ry, x, y int32) []uint32
	SearchSpawnField(x, y, z *int32, distance int32, player bool) bool // info.c
}

const (
	playersMany    = 800
	playersSome    = 200
	viewX, viewY   = 9, 7 // o tamanho da tela: um ninho só cria fora da vista dos jogadores
	spawnMaxRadius = 10
)

func (h *Monsterhomes) valid(n int32) bool { return n > 0 && int(n) <= len(h.Homes) }

// StartTimer começa a contagem do ninho n: o tempo de regeneração, menor
// com mais de 200 jogadores (e 2/5 dele com mais de 800), sorteado entre a
// metade e o todo.
//
// origin: StartMonsterhomeTimer @0x080b56e0 (crnonpl.c)
func (h *Monsterhomes) StartTimer(n int32, env HomeEnv) {
	if !h.valid(n) {
		env.Error(fmt.Sprintf("StartMonsterhomeTimer: Ung\xfcltige Monsterhome-Nummer %d.\n", n))
		return
	}
	mh := &h.Homes[n-1]
	if mh.Timer > 0 {
		env.Error("StartMonsterhomeTimer: Z\xe4hler l\xe4uft schon.\n")
		return
	}
	if mh.ActMonsters >= mh.MaxMonsters {
		env.Error("StartMonsterhomeTimer: Maximale Monsterzahl schon erreicht.\n")
		env.Error(fmt.Sprintf("# Monsterhome mit Rasse %d an [%d,%d,%d]\n", mh.Race, mh.X, mh.Y, mh.Z))
		return
	}
	regen := mh.RegenerationTime
	switch players := env.NumberOfPlayers(); {
	case players > playersMany:
		regen = 2 * regen / 5
	case players > playersSome:
		regen = regen * 200 / (players/2 + 100)
	}
	mh.Timer = env.Random(regen/2, regen)
}

// spawn cria um monstro do ninho n (o CreateMonster sem efeito): conta
// também quando a raça não serve.
func (h *Monsterhomes) spawn(n, x, y, z int32, list *npc.Nonplayers, env HomeEnv) {
	mh := &h.Homes[n-1]
	CreateMonster(mh.Race, x, y, z, n, 0, false, list, env)
	mh.ActMonsters++
}

// SpawnAll cria os monstros iniciais de cada ninho (o primeiro no centro,
// os outros espalhados) e começa a contagem dos que não encheram (o erro se
// já corria).
//
// origin: LoadMonsterhomes @0x080b5800 (crnonpl.c) (a segunda parte)
func (h *Monsterhomes) SpawnAll(list *npc.Nonplayers, env HomeEnv) {
	for n := int32(1); int(n) <= len(h.Homes); n++ {
		mh := &h.Homes[n-1]
		for j := int32(0); j < mh.MaxMonsters; j++ {
			x, y, z := mh.X, mh.Y, mh.Z
			dist := -min(mh.Radius, spawnMaxRadius)
			if j == 0 {
				dist = min(mh.Radius, 1)
			}
			if env.SearchSpawnField(&x, &y, &z, dist, false) {
				h.spawn(n, x, y, z, list, env)
			}
		}
		if mh.Timer > 0 {
			env.Error(fmt.Sprintf("LoadMonsterhomes: Timer l\xe4uft schon (Rasse %d an [%d,%d,%d]).\n", mh.Race, mh.X, mh.Y, mh.Z))
		} else if mh.ActMonsters < mh.MaxMonsters {
			h.StartTimer(n, env)
		}
	}
}

// Process conta os ninhos: quando a contagem acaba, um monstro nasce perto
// (no centro se o ninho está vazio), fora da vista dos jogadores no mesmo
// nível, e a contagem recomeça se ainda falta monstro.
//
// origin: ProcessMonsterhomes @0x080b5c50 (crnonpl.c)
func (h *Monsterhomes) Process(list *npc.Nonplayers, env HomeEnv) {
	for n := int32(1); int(n) <= len(h.Homes); n++ {
		mh := &h.Homes[n-1]
		if mh.Timer == 0 {
			continue
		}
		mh.Timer--
		if mh.Timer > 0 {
			continue
		}
		x, y, z := mh.X, mh.Y, mh.Z
		free := min(mh.Radius, spawnMaxRadius)
		for _, id := range env.FindPlayers(free+viewX, free+viewY, x, y) {
			c := env.GetCreature(id)
			if c == nil {
				env.Error("ProcessMonsterhomes: Kreatur existiert nicht.\n")
				break
			}
			if c.Position.Z > surfaceFloor {
				if uint32(z-c.Position.Z+2) > 4 {
					continue
				}
			} else if z > surfaceFloor {
				continue
			}
			free = min(free, max(absI(c.Position.X-x)-viewX, absI(c.Position.Y-y)-viewY))
		}
		dist := -free
		if mh.ActMonsters == 0 {
			dist = min(mh.Radius, 1)
		}
		if free >= 0 && env.SearchSpawnField(&x, &y, &z, dist, false) {
			h.spawn(n, x, y, z, list, env)
			if mh.Timer > 0 {
				env.Error(fmt.Sprintf("ProcessMonsterhomes: Timer l\xe4uft schon (Rasse %d an [%d,%d,%d]).\n", mh.Race, x, y, z))
				continue
			}
		}
		if mh.ActMonsters < mh.MaxMonsters {
			h.StartTimer(n, env)
		}
	}
}

// NotifyDeath: o ninho n perde um monstro e, parado, recomeça a contagem.
//
// origin: NotifyMonsterhomeOfDeath @0x080b5f70 (crnonpl.c)
func (h *Monsterhomes) NotifyDeath(n int32, env HomeEnv) {
	if !h.valid(n) {
		env.Error(fmt.Sprintf("NotifyMonsterhomeOfDeath: Ung\xfcltige Monsterhome-Nummer %d.\n", n))
		return
	}
	mh := &h.Homes[n-1]
	if mh.ActMonsters <= 0 {
		env.Error("NotifyMonsterhomeOfDeath: Monsterhome hat keine lebenden Kreaturen.\n")
		return
	}
	mh.ActMonsters--
	if mh.ActMonsters >= mh.MaxMonsters {
		env.Error(fmt.Sprintf("NotifyMonsterhomeOfDeath: Monsterhome %d hatte zu viele Monster (%d statt %d).\n",
			n, mh.ActMonsters+1, mh.MaxMonsters))
		return
	}
	if mh.Timer == 0 {
		h.StartTimer(n, env)
	}
}

// InRange diz se [x, y, z] está no raio do ninho n (a até 2 andares); sem
// ninho (0), sempre.
//
// origin: MonsterhomeInRange @0x080b6010 (crnonpl.c)
func (h *Monsterhomes) InRange(n, x, y, z int32, env HomeEnv) bool {
	if n == 0 {
		return true
	}
	if !h.valid(n) {
		env.Error(fmt.Sprintf("MonsterhomeInRange: Ung\xfcltige Monsterhome-Nummer %d.\n", n))
		return false
	}
	mh := &h.Homes[n-1]
	return absI(z-mh.Z) <= 2 && absI(x-mh.X) <= mh.Radius && absI(y-mh.Y) <= mh.Radius
}
