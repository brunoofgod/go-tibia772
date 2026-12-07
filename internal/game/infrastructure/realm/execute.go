package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// execEnv: o TCreature::Execute e as ações da fila (creature.ExecEnv).
// Os métodos da fila e do combate que já estão ligados em todoEnv e
// combatEnv são os mesmos.

func (e execEnv) Milliseconds() uint32             { return e.r.Milliseconds } // origin: ServerMilliseconds (main.c)
func (e execEnv) Round() uint32                    { return e.r.Round }
func (e execEnv) Rand() kernel.RandomSource        { return e.r.Random }
func (e execEnv) Catalog() *item.Catalog           { return e.r.Catalog }
func (e execEnv) Print(level int32, text string)   { e.r.Log.Print(level, text) }
func (e execEnv) WorldType() int32                 { return e.r.WorldType }
func (e execEnv) AddDynamicString(s string) uint32 { return todoEnv(e).AddDynamicString(s) }
func (e execEnv) DeleteDynamicString(n uint32)     { todoEnv(e).DeleteDynamicString(n) }
func (e execEnv) ChangeNPCState(c *creature.Creature, state int32, stimulus bool) {
	todoEnv(e).ChangeNPCState(c, state, stimulus)
}
