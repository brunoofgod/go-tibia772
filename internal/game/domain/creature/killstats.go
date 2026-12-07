package creature

import "fmt"

// humanRace é o nome da raça dos jogadores.
const humanRace = "human"

// KillStatistics conta, por raça, as criaturas mortas por jogadores e os
// jogadores mortos por ela, até a próxima gravação.
//
// origin: KilledCreatures, KilledPlayers (crmain.c)
type KillStatistics struct {
	Creatures [NumRaces]int32 // KilledCreatures: mortas por jogadores
	Players   [NumRaces]int32 // KilledPlayers: jogadores mortos pela raça
}

// KillOrder é KillStatisticsOrder (writer.c): os nomes e, de cada um, os
// jogadores mortos e as mortes por jogadores.
type KillOrder func(names []string, killedPlayers, killedCreatures []int32)

// Init zera as contagens.
// origin: InitKillStatistics @0x0809ecb0 (crmain.c)
func (k *KillStatistics) Init() { *k = KillStatistics{} }

// Add conta a morte de victim por attacker (raças): um jogador ("human")
// que mata, ou que morre.
//
// Não reproduzido: uma raça fora de 0–511 (o original lê fora do vetor).
//
// origin: AddKillStatistics @0x0809ee50 (crmain.c)
func (k *KillStatistics) Add(races *Races, attacker, victim int32) {
	if uint32(attacker) >= NumRaces || uint32(victim) >= NumRaces {
		return
	}
	if races.Data[attacker].Name == humanRace {
		k.Creatures[victim]++
	}
	if races.Data[victim].Name == humanRace {
		k.Players[attacker]++
	}
}

// Write manda as raças com alguma contagem (a 0 é "(fire/poison/energy)";
// as outras, "artigo nome") e zera as contagens.
//
// QUIRK: o original passa o nome por Plural e Capitals, mas os dois mexem
// noutro buffer: vai o nome como "a rat" (e " rat" sem artigo).
//
// Não reproduzido: um artigo e um nome com 30 bytes ou mais juntos estouram
// a entrada do original.
//
// origin: WriteKillStatistics @0x0809ece0 (crmain.c)
func (k *KillStatistics) Write(races *Races, order KillOrder) {
	// os três vetores vêm do new[] do começo: nunca NULL, mesmo sem mortes
	// (o KillStatisticsOrder recusa o NULL)
	names, players, creatures := []string{}, []int32{}, []int32{}
	for i := range k.Creatures {
		if k.Creatures[i] == 0 && k.Players[i] == 0 {
			continue
		}
		name := "(fire/poison/energy)"
		if i > 0 {
			name = fmt.Sprintf("%s %s", races.Data[i].Article, races.Data[i].Name)
		}
		names = append(names, name)
		players = append(players, k.Players[i])
		creatures = append(creatures, k.Creatures[i])
	}
	order(names, players, creatures)
	k.Init()
}
