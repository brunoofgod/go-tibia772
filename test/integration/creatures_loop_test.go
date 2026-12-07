package integration

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// As criaturas no laço (R6): o mundo sintético inteiro, com o NPC e os
// ratos do ninho, das 8:57:00 ao reinício das 9:00.
//
// Sem jogadores, a primeira vez de cada um (o IdleStimulus da fila vazia)
// os põe para dormir: o NPC não acha jogador a 10 campos, e o monstro não
// acha jogador nem invocado de jogador a 12 (os NPCs não contam). O
// passeio e o ataque esperam os jogadores (R7 e R8).
//
// Às 8:57:30 um rato fica sem vida: o ProcessCreatures registra o erro e
// chama o Death; o rato sai, o destrutor deixa o corpo e o ninho conta a
// morte; passado o tempo de regeneração, nasce outro rato. No fim, o
// ExitNonplayer destrói os ratos pelo destrutor virtual, e o ninho fica
// sabendo de cada um.
func TestGameLoopCreatures(t *testing.T) {
	t.Parallel()
	l := newLoop(t, copyWorld(t), time.Date(2026, 12, 7, 8, 57, 0, 0, time.Local))
	r := l.r
	var (
		victim             *creature.Creature
		vx, vy             int32
		killRound, newRat  uint32
		sleeping, corpse   bool
		ratsAfter, actHome int
	)
	rats := func() (n int, ids []uint32) {
		for _, np := range r.Nonplayers.List {
			if np.Creature.Name == "a rat" {
				n++
				ids = append(ids, np.Creature.ID)
			}
		}
		return n, ids
	}
	var before []uint32
	l.each = func() {
		switch {
		case victim == nil && l.clock.now().After(time.Date(2026, 12, 7, 8, 57, 30, 0, time.Local)):
			// todos dormem depois da primeira vez
			sleeping = true
			for _, np := range r.Nonplayers.List {
				st := int32(-1)
				switch o := np.Self.(type) {
				case *monster.Monster:
					st = int32(o.State)
				case *npc.NPC:
					st = int32(o.State)
				}
				sleeping = sleeping && st == 0 && !np.Creature.LockToDo && np.Creature.NrToDo == 0
			}
			_, before = rats()
			victim = r.Registry.Get(before[0])
			vx, vy = victim.Position.X, victim.Position.Y
			victim.Skills.Skills[skill.NrHitpoints].Set(0)
			killRound = r.Round
		case victim != nil && killRound != 0 && !corpse && r.Registry.Get(victim.ID) == nil:
			// o "dead rat" e o sangue embaixo (o CreatePool do destrutor)
			corpse = l.has(vx, vy, 131) && (l.has(vx, vy, 119) || l.has(vx, vy, 120))
			n, _ := rats()
			ratsAfter, actHome = n, int(r.Homes.Homes[0].ActMonsters)
		case corpse && newRat == 0:
			if n, ids := rats(); n == 2 {
				for _, id := range ids {
					if !slices.Contains(before, id) {
						newRat = r.Round
					}
				}
			}
		}
	}
	l.run(t)
	if !sleeping {
		t.Fatal("o NPC e os ratos não dormiram sem jogadores")
	}
	if victim == nil || !corpse || ratsAfter != 1 || actHome != 1 {
		t.Fatalf("a morte: corpo=%v ratos=%d ninho=%d", corpse, ratsAfter, actHome)
	}
	// a regeneração do ninho é de 60 s: a contagem começa na morte
	if newRat == 0 || newRat-killRound > 60 {
		t.Fatalf("o ninho não fez nascer outro rato (morte na rodada %d, nascimento na %d)", killRound, newRat)
	}
	// o ExitNonplayer passou pelo ~TMonster de cada rato
	if r.Homes.Homes[0].ActMonsters != 0 || len(r.Nonplayers.List) != 0 {
		t.Fatalf("depois do fim: ninho=%d nonplayers=%d", r.Homes.Homes[0].ActMonsters, len(r.Nonplayers.List))
	}
	// o único erro é o do rato sem vida
	want := "ProcessCreatures: Kreatur a rat ist nicht tot, obwohl sie keine HP mehr hat."
	if e := l.errorLog(t); len(e) != 1 || !strings.HasSuffix(e[0], want) || len(l.c.errors()) != 0 ||
		len(l.qenv.errs) != 0 {
		t.Fatalf("erros: %q %v %v", e, l.c.errors(), l.qenv.errs)
	}
}
