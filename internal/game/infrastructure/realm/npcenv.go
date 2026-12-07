package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// npcVirtEnv: a vez do NPC no laço (npc.NPCEnv, R6). O comércio, as
// missões, as magias e as profissões são dos jogadores (R7).

func (e npcVirtEnv) GetCreature(id uint32) *creature.Creature { return e.r.getCreature(id) }
func (e npcVirtEnv) Rotate(c *creature.Creature, dir int32) { // origin: TCreature::Rotate(unsigned char) (cract.c)
	e.r.Registry.Rotate(c, uint8(dir), execEnv(e))
}
func (e npcVirtEnv) ToDoClear(c *creature.Creature) { e.r.Registry.ToDoClear(c, todoEnv(e)) } // origin: TCreature::ToDoClear (cract.c)
func (e npcVirtEnv) ToDoYield(c *creature.Creature) { e.r.Registry.ToDoYield(c, todoEnv(e)) } // origin: TCreature::ToDoYield (cract.c)
func (e npcVirtEnv) ToDoStart(c *creature.Creature) { e.r.Registry.ToDoStart(c, todoEnv(e)) } // origin: TCreature::ToDoStart (cract.c)
func (e npcVirtEnv) ToDoWait(c *creature.Creature, ms int32) { // origin: TCreature::ToDoWait (cract.c)
	e.r.Registry.ToDoWait(c, ms, todoEnv(e))
}
func (e npcVirtEnv) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, max int32) result.Result { // origin: TCreature::ToDoGo (cract.c)
	return e.r.Registry.ToDoGo(c, x, y, z, dest, max, execEnv(e))
}
func (e npcVirtEnv) ToDoChangeState(c *creature.Creature, state int32) { // origin: TCreature::ToDoChangeState (cract.c)
	e.r.Registry.ToDoChangeState(c, state, todoEnv(e))
}

// ToDoTalk é o TCreature::ToDoTalk sem destinatário e sem conferir o spam.
func (e npcVirtEnv) ToDoTalk(c *creature.Creature, mode int32, text string) { // origin: TCreature::ToDoTalk (cract.c)
	e.r.Registry.ToDoTalk(c, mode, nil, &text, false, todoEnv(e))
}

// PlayersNear é o TFindCreatures(10, 10, ID, jogadores).getNext() != 0.
func (e npcVirtEnv) PlayersNear(n *npc.NPC) bool { // origin: TFindCreatures::TFindCreatures (crmain.c)
	return e.r.Registry.FindNear(10, 10, n.Creature.ID, creature.FindPlayers).Next() != 0
}

func (e npcVirtEnv) Rand() int32                    { return e.r.Random.Int31() } // origin: rand (glibc)
func (e npcVirtEnv) Random(min, max int32) int32    { return e.r.random(min, max) }
func (e npcVirtEnv) RoundNr() uint32                { return e.r.Round }
func (e npcVirtEnv) WorldType() int32               { return e.r.WorldType }
func (e npcVirtEnv) Catalog() *item.Catalog         { return e.r.Catalog }
func (e npcVirtEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e npcVirtEnv) Error(text string)              { e.r.Log.Error(text) }
func (e npcVirtEnv) Log(file, text string)          { gameLog(e).Log(file, text) }
func (e npcVirtEnv) GameTime() (hour, minute int32) { return e.r.gameClock().GameTime() } // origin: GetTime (time.c)
func (e npcVirtEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool { // origin: CoordinateFlag (info.c)
	return e.r.Store.CoordinateFlag(x, y, z, f)
}
func (e npcVirtEnv) IsHouse(x, y, z int32) bool { return e.r.Store.IsHouse(x, y, z) } // origin: IsHouse (map.c)
func (e npcVirtEnv) MapContainer(x, y, z int32) world.Object { // origin: GetMapContainer (map.c)
	return e.r.Store.MapContainer(x, y, z)
}
func (e npcVirtEnv) Move(id uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	return e.r.operator().Move(id, obj, dest, count, noMerge, ignore) // origin: Move (operate.c)
}
func (e npcVirtEnv) GraphicalEffect(obj world.Object, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	e.r.operator().GraphicalEffect(obj, effect)
}
func (e npcVirtEnv) GraphicalEffectAt(x, y, z, effect int32) { // origin: GraphicalEffect(int, int, int, int) (operate.c)
	e.r.operator().GraphicalEffectAt(x, y, z, effect)
}
func (e npcVirtEnv) SearchFreeField(x, y, z *int32, dist int32, house uint16, jump bool) bool { // origin: SearchFreeField (info.c)
	return homeEnv(e).SearchFreeField(x, y, z, dist, house, jump)
}
