package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Os métodos ligados dos adaptadores das criaturas: cada um só delega
// (com o origin: da função portada que chama). Os que faltam estão em
// stubs_gen.go.

// as globais e os módulos que vários adaptadores usam

// info é o info.c sobre as globais.
func (r *Realm) info() objectinfo.Info {
	return objectinfo.Info{Store: r.Store, Catalog: r.Catalog, Log: r.Log, Rand: r.Random,
		CreatureName: func(obj world.Object) (string, bool) { // GetCreature(obj)->Name
			if c := r.Registry.GetByObject(obj); c != nil {
				return c.Name, true
			}
			return "", false
		},
		Creature: r.infoCreature,
		IsPlayerObject: func(obj world.Object) bool {
			c := r.Registry.GetByObject(obj)
			return c != nil && c.Type == creature.TypePlayer
		},
		PlayerRights: func(uint32) *[objectinfo.NumRightBytes]byte { return nil }, // os jogadores (R7)
	}
}

// infoCreature é a criatura vista pelo info.c (GetCreature(id)).
func (r *Realm) infoCreature(id uint32) *objectinfo.Creature {
	c := r.Registry.Get(id)
	if c == nil {
		return nil
	}
	v := &objectinfo.Creature{Object: c.Object, Player: c.Type == creature.TypePlayer, Name: c.Name,
		X: c.Position.X, Y: c.Position.Y, Z: c.Position.Z, Shining: c.Skills.Skills[skill.NrShining],
		MovePossible: func(x, y, z int32) bool { panic(notWired("TCreature::MovePossible (virtual)")) }}
	return v
}

// getCreature é o GetCreature(id).
//
// origin: GetCreature @0x0809f3b0 (crmain.c)
func (r *Realm) getCreature(id uint32) *creature.Creature { return r.Registry.Get(id) }

// nonplayerOf é o dono (*npc.NPC ou *monster.Monster) da criatura de um
// NPC ou monstro; nil para os jogadores.
func (r *Realm) nonplayerOf(c *creature.Creature) any {
	for _, np := range r.Nonplayers.List {
		if np.Creature == c {
			return np.Self
		}
	}
	return nil
}

// creatureMoveStimulus é o virtual TCreature::CreatureMoveStimulus: o do
// monstro, o do NPC ou o da criatura base.
func (r *Realm) creatureMoveStimulus(c *creature.Creature, id uint32, kind int32) {
	switch o := r.nonplayerOf(c).(type) {
	case *monster.Monster:
		o.CreatureMoveStimulus(id, kind, homeEnv{r}) // origin: TMonster::CreatureMoveStimulus (crnonpl.c)
	case *npc.NPC:
		o.CreatureMoveStimulus(id, kind, npcVirtEnv{r}) // origin: TNPC::CreatureMoveStimulus (crnonpl.c)
	default:
		r.Registry.CreatureMoveStimulus(c, id, kind, notifyEnv{r}) // origin: TCreature::CreatureMoveStimulus (cract.c)
	}
}

// monsterOf é o TMonster de uma criatura do tipo monstro (o cast do
// original): o Nonplayer da lista com essa criatura.
func (r *Realm) monsterOf(c *creature.Creature) *monster.Monster {
	for _, np := range r.Nonplayers.List {
		if np.Creature == c {
			m, _ := np.Self.(*monster.Monster)
			return m
		}
	}
	return nil
}

// findPlayers é o TFindCreatures(rx, ry, x, y, FIND_PLAYERS): os IDs.
//
// origin: TFindCreatures::TFindCreatures(int, int, int, int, int) @0x0809e650 (crmain.c)
func (r *Realm) findPlayers(rx, ry, x, y int32) []uint32 {
	f := r.Registry.FindAround(rx, ry, x, y, creature.FindPlayers)
	var ids []uint32
	for id := f.Next(); id != 0; id = f.Next() {
		ids = append(ids, id)
	}
	return ids
}

// npcEnv: a carga dos NPCs (npcscript.Env)

func (e npcEnv) Error(text string)                      { e.r.Log.Error(text) }
func (e npcEnv) Print(level int32, text string)         { e.r.Log.Print(level, text) }
func (e npcEnv) Script() script.Env                     { return e.r.Script }
func (e npcEnv) List(dir string) ([]string, bool)       { return listDir(dir) }
func (e npcEnv) Owner(c *creature.Creature) skill.Owner { return skillOwner{e.r, c} }
func (e npcEnv) SkillLog() skill.Log                    { return e.r.Log }
func (e npcEnv) Races() skill.Races                     { return e.r.Races }
func (e npcEnv) IsOnMap(x, y, z int32) bool             { return e.r.Store.IsOnMap(x, y, z) }
func (e npcEnv) SetID(c *creature.Creature, id uint32)  { e.r.Registry.SetID(c, id) }   // origin: TCreature::SetID (crmain.c)
func (e npcEnv) SetInCrList(c *creature.Creature)       { e.r.Registry.SetInCrList(c) } // origin: TCreature::SetInCrList (crmain.c)
func (e npcEnv) SetOnMap(c *creature.Creature) bool { // origin: TCreature::SetOnMap (cract.c)
	return e.r.Registry.SetOnMap(c, notifyEnv{e.r})
}
func (e npcEnv) ToDoYield(c *creature.Creature) { e.r.Registry.ToDoYield(c, todoEnv{e.r}) } // origin: TCreature::ToDoYield (cract.c)

// homeEnv: os ninhos e os monstros (monsterscript.HomeEnv)

func (e homeEnv) Error(text string)                               { e.r.Log.Error(text) }
func (e homeEnv) Print(level int32, text string)                  { e.r.Log.Print(level, text) }
func (e homeEnv) Script() script.Env                              { return e.r.Script }
func (e homeEnv) IsOnMap(x, y, z int32) bool                      { return e.r.Store.IsOnMap(x, y, z) }
func (e homeEnv) Owner(c *creature.Creature) skill.Owner          { return skillOwner{e.r, c} }
func (e homeEnv) SkillLog() skill.Log                             { return e.r.Log }
func (e homeEnv) Races() *creature.Races                          { return e.r.Races }
func (e homeEnv) Catalog() *item.Catalog                          { return e.r.Catalog }
func (e homeEnv) Random(min, max int32) int32                     { return e.r.random(min, max) }
func (e homeEnv) GetCreature(id uint32) *creature.Creature        { return e.r.getCreature(id) }
func (e homeEnv) MonsterOf(c *creature.Creature) *monster.Monster { return e.r.monsterOf(c) }
func (e homeEnv) SetID(c *creature.Creature, id uint32)           { e.r.Registry.SetID(c, id) }
func (e homeEnv) SetInCrList(c *creature.Creature)                { e.r.Registry.SetInCrList(c) }
func (e homeEnv) SetOnMap(c *creature.Creature) bool {
	return e.r.Registry.SetOnMap(c, notifyEnv{e.r})
}
func (e homeEnv) ToDoYield(c *creature.Creature) { e.r.Registry.ToDoYield(c, todoEnv{e.r}) }
func (e homeEnv) ToDoStart(c *creature.Creature) { e.r.Registry.ToDoStart(c, todoEnv{e.r}) }
func (e homeEnv) ToDoClear(c *creature.Creature) { e.r.Registry.ToDoClear(c, todoEnv{e.r}) }
func (e homeEnv) ToDoWait(c *creature.Creature, ms int32) {
	e.r.Registry.ToDoWait(c, ms, todoEnv{e.r})
}
func (e homeEnv) CheckCombatValues(c *creature.Creature) {
	e.r.Registry.CheckCombatValues(c, combatEnv{e.r})
}
func (e homeEnv) SetAttackMode(c *creature.Creature, mode uint8) {
	e.r.Registry.SetAttackMode(c, mode, combatEnv{e.r})
}

// NumberOfPlayers é o GetNumberOfPlayers.
//
// origin: GetNumberOfPlayers (crplayer.c)
func (e homeEnv) NumberOfPlayers() int32 { return int32(e.r.Players.List.Count()) }

func (e homeEnv) FindPlayers(rx, ry, x, y int32) []uint32 { return e.r.findPlayers(rx, ry, x, y) }

// SearchSpawnField é o SearchSpawnField (info.c).
func (e homeEnv) SearchSpawnField(x, y, z *int32, dist int32, player bool) bool {
	return e.r.info().SearchSpawnField(x, y, z, dist, player)
}

// SearchFreeField é o SearchFreeField (info.c).
func (e homeEnv) SearchFreeField(x, y, z *int32, dist int32, house uint16, jump bool) bool {
	return e.r.info().SearchFreeField(x, y, z, dist, house, jump)
}

// a lista dos NPCs e dos monstros (npc.ListEnv)

func (e nonplayerListEnv) Error(text string)                { e.r.Log.Error(text) }
func (e nonplayerListEnv) SetInCrList(c *creature.Creature) { e.r.Registry.SetInCrList(c) }

// os adaptadores do registro das criaturas
type (
	notifyEnv struct{ r *Realm }
	todoEnv   struct{ r *Realm }
	combatEnv struct{ r *Realm }
)

// o operate.c (itemaction.Operator), com os adaptadores dele
type (
	opSender    struct{ r *Realm }
	opConns     struct{ r *Realm }
	opCreatures struct{ r *Realm }
	opEvents    struct{ r *Realm }
	opUses      struct{ r *Realm }
)

// operator é o módulo de operações sobre os objetos (operate.c).
func (r *Realm) operator() *itemaction.Operator {
	if r.op == nil {
		info := r.info()
		r.op = &itemaction.Operator{Store: r.Store, Catalog: r.Catalog, Registry: r.Registry, Races: r.Races,
			WorldType: func() int32 { return r.WorldType }, Info: &info,
			Player: func(*creature.Creature) *player.Player { return nil }, // os jogadores (R7)
			Conn:   func(*creature.Creature) any { return nil },            // as conexões (R8)
			Send:   opSender{r}, Conns: opConns{r}, Creatures: opCreatures{r}, Events: opEvents{r}, Log: r.Log,
			Uses: opUses{r}}
	}
	return r.op
}

// notifyEnv: o registro das criaturas no mapa (creature.NotifyEnv)

func (e notifyEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e notifyEnv) Error(text string)              { e.r.Log.Error(text) }
func (e notifyEnv) Catalog() *item.Catalog         { return e.r.Catalog }

// SearchLoginField é o SearchLoginField (info.c).
func (e notifyEnv) SearchLoginField(x, y, z *int32, maxDist int32, player bool) bool {
	return e.r.info().SearchLoginField(x, y, z, maxDist, player)
}
func (e notifyEnv) IsHouse(x, y, z int32) bool                { return e.r.Store.IsHouse(x, y, z) }      // origin: IsHouse (map.c)
func (e notifyEnv) HouseID(x, y, z int32) uint16              { return e.r.Store.HouseID(x, y, z) }      // origin: GetHouseID (map.c)
func (e notifyEnv) MapContainerAt(x, y, z int32) world.Object { return e.r.Store.MapContainer(x, y, z) } // origin: GetMapContainer (map.c)

// Create é o Create (operate.c).
func (e notifyEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().Create(con, t, value)
}

// opCreatures: os avisos às criaturas no operate.c (itemaction.Creatures)

func (e opCreatures) NotifyCreate(c *creature.Creature) { e.r.Registry.NotifyCreate(c) } // origin: TCreature::NotifyCreate (cract.c)
func (e opCreatures) NotifyDelete(c *creature.Creature) { // origin: TCreature::NotifyDelete (cract.c)
	e.r.Registry.NotifyDelete(c, notifyEnv{e.r})
}
func (e opCreatures) NotifyGo(c *creature.Creature) { e.r.Registry.NotifyGo(c, notifyEnv{e.r}) } // origin: TCreature::NotifyGo (cract.c)
func (e opCreatures) NotifyTurn(c *creature.Creature, dest world.Object) { // origin: TCreature::NotifyTurn (cract.c)
	e.r.Registry.NotifyTurn(c, dest, notifyEnv{e.r})
}
func (e opCreatures) NotifyChangeInventory(c *creature.Creature) { // origin: TCreature::NotifyChangeInventory (cract.c)
	e.r.Registry.NotifyChangeInventory(c, notifyEnv{e.r})
}

// opEvents: os eventos do moveuse.c que o operate.c dispara

func (e opEvents) MovementEvent(obj, start, dest world.Object) result.Result { // origin: MovementEvent (moveuse.c)
	return moveuse.MovementEvent(obj, start, dest, moveEnv{e.r})
}
func (e opEvents) CollisionEvent(obj, dest world.Object) result.Result { // origin: CollisionEvent (moveuse.c)
	return moveuse.CollisionEvent(obj, dest, moveEnv{e.r})
}
func (e opEvents) SeparationEvent(obj, start world.Object) result.Result { // origin: SeparationEvent (moveuse.c)
	return moveuse.SeparationEvent(obj, start, moveEnv{e.r})
}

// moveEnv: os eventos de movimento do moveuse.c (moveuse.MoveEnv)
type moveEnv struct{ r *Realm }

func (e moveEnv) Catalog() *item.Catalog { return e.r.Catalog }

// as consultas do mapa da moveEnv (moveuse.ObjectEnv): o map.c e o info.c

func (e moveEnv) Error(text string)                            { e.r.Log.Error(text) }
func (e moveEnv) Exists(obj world.Object) bool                 { return e.r.Store.Exists(obj) }
func (e moveEnv) Type(obj world.Object) item.ObjectType        { return e.r.Store.Type(obj) }
func (e moveEnv) Container(obj world.Object) world.Object      { return e.r.Store.Container(obj) }
func (e moveEnv) Next(obj world.Object) world.Object           { return e.r.Store.Next(obj) }
func (e moveEnv) Coordinates(obj world.Object) (x, y, z int32) { return e.r.Store.Coordinates(obj) }
func (e moveEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.r.Store.Attribute(obj, a)
}
func (e moveEnv) MapContainer(x, y, z int32) world.Object      { return e.r.Store.MapContainer(x, y, z) }
func (e moveEnv) MapContainerOf(obj world.Object) world.Object { return e.r.Store.MapContainerOf(obj) }
func (e moveEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return e.r.Store.CoordinateFlag(x, y, z, f)
}
func (e moveEnv) JumpPossible(x, y, z int32, avoidPlayers bool) bool { // origin: JumpPossible (info.c)
	return e.r.info().JumpPossible(x, y, z, avoidPlayers)
}
func (e moveEnv) FirstContainerObject(con world.Object) world.Object {
	return e.r.Store.FirstInContainer(con)
}
func (e moveEnv) FindPlayers(rx, ry, x, y int32) []uint32 { return e.r.findPlayers(rx, ry, x, y) }
func (e moveEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().Create(con, t, value)
}

func (e opCreatures) CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32) {
	e.r.creatureMoveStimulus(c, id, kind)
}

// CreatureMoveStimulus do monstro é a versão base, que o TMonster chama no
// fim do dele.
func (e homeEnv) CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32) {
	e.r.Registry.CreatureMoveStimulus(c, id, kind, notifyEnv{e.r}) // origin: TCreature::CreatureMoveStimulus (cract.c)
}

// npcVirtEnv: os virtuais do NPC (npc.NPCEnv)
type npcVirtEnv struct{ r *Realm }

// todoEnv: a fila de ações das criaturas (creature.ToDoEnv)

func (e todoEnv) Milliseconds() uint32 { return e.r.Milliseconds } // origin: ServerMilliseconds (main.c)
func (e todoEnv) AddDynamicString(s string) uint32 { // origin: AddDynamicString (strings.c)
	return moveuseEnv{e.r}.AddDynamicString(s)
}
func (e todoEnv) DeleteDynamicString(n uint32) { // origin: DeleteDynamicString (strings.c)
	if err := e.r.Strings.Delete(n); err != nil {
		e.r.Log.Error(err.Error())
	}
}

// homeEnv: os objetos dos monstros (monster.Env)

func (e homeEnv) BodyContainer(id uint32, pos int32) world.Object { // origin: GetBodyContainer (info.c)
	return e.r.info().BodyContainer(id, pos)
}
func (e homeEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().Create(con, t, value) // origin: Create (operate.c)
}
func (e homeEnv) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().CreateAtCreature(id, t, value) // origin: CreateAtCreature (operate.c)
}
func (e homeEnv) Delete(obj world.Object, count int32) result.Result { // origin: Delete (operate.c)
	return e.r.operator().Delete(obj, count)
}
func (e homeEnv) Container(obj world.Object) world.Object     { return e.r.Store.Container(obj) }
func (e homeEnv) ObjectType(obj world.Object) item.ObjectType { return e.r.Store.Type(obj) }
func (e homeEnv) FirstInContainer(con world.Object) world.Object {
	return e.r.Store.FirstInContainer(con)
}
func (e homeEnv) GraphicalEffect(x, y, z, effect int32) { // origin: GraphicalEffect (operate.c)
	e.r.operator().GraphicalEffectAt(x, y, z, effect)
}
func (e homeEnv) NotifyMonsterhomeOfDeath(home int32) { // origin: NotifyMonsterhomeOfDeath (crnonpl.c)
	e.r.Homes.NotifyDeath(home, e)
}

// combatEnv: o combate das criaturas (creature.CombatEnv)

func (e combatEnv) Milliseconds() uint32           { return e.r.Milliseconds }
func (e combatEnv) Round() uint32                  { return e.r.Round }
func (e combatEnv) Rand() kernel.RandomSource      { return e.r.Random }
func (e combatEnv) Catalog() *item.Catalog         { return e.r.Catalog }
func (e combatEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e combatEnv) BodyObject(id uint32, pos int32) world.Object { // origin: GetBodyObject (info.c)
	return e.r.info().BodyObject(id, pos)
}
func (e combatEnv) TextualEffect(obj world.Object, color int32, text string) { // origin: TextualEffect (operate.c)
	e.r.operator().TextualEffect(obj, color, text)
}
func (e combatEnv) Change(obj world.Object, a item.InstanceAttribute, value uint32) result.Result {
	return e.r.operator().Change(obj, a, value) // origin: Change (operate.c)
}
func (e combatEnv) ChangeType(obj world.Object, t item.ObjectType, value uint32) result.Result {
	return e.r.operator().ChangeType(obj, t, value) // origin: Change (operate.c)
}

// notifyEnv: as consultas do info.c e dos textos (creature.ExecEnv)

func (e notifyEnv) BodyObject(id uint32, pos int32) world.Object { // origin: GetBodyObject (info.c)
	return e.r.info().BodyObject(id, pos)
}
func (e notifyEnv) BodyContainer(id uint32, pos int32) world.Object { // origin: GetBodyContainer (info.c)
	return e.r.info().BodyContainer(id, pos)
}
func (e notifyEnv) Height(x, y, z int32) int32 { return e.r.info().Height(x, y, z) } // origin: GetHeight (info.c)
func (e notifyEnv) ObjectCreatureID(obj world.Object) uint32 { // origin: GetObjectCreatureID (info.c)
	return e.r.info().CreatureID(obj)
}
func (e notifyEnv) CountObjects(obj world.Object) int32 { return e.r.info().CountAll(obj) } // origin: CountObjects (info.c)
func (e notifyEnv) DynamicString(n uint32) (string, bool) { // origin: GetDynamicString (strings.c)
	s, err := e.r.Strings.Get(n)
	if err != nil {
		e.r.Log.Error(err.Error())
		return "", false
	}
	return s, true
}
func (e notifyEnv) Milliseconds() uint32 { return e.r.Milliseconds }
func (e notifyEnv) Round() uint32        { return e.r.Round }
func (e notifyEnv) Beat() int32          { return e.r.Beat } // origin: Beat (main.c)
func (e notifyEnv) WorldType() int32     { return e.r.WorldType }

// destroyCreature é o destrutor de TCreature (crmain.c).
func (r *Realm) destroyCreature(c *creature.Creature) { r.Registry.Destroy(c, deathEnv{r}, r.Races) }

func (e nonplayerListEnv) DestroyCreature(c *creature.Creature) { e.r.destroyCreature(c) }
func (e npcEnv) DestroyCreature(c *creature.Creature)           { e.r.destroyCreature(c) }
func (e homeEnv) DestroyCreature(c *creature.Creature)          { e.r.destroyCreature(c) }

// deathEnv: a morte e o destrutor das criaturas (creature.DeathEnv)
type deathEnv struct{ r *Realm }

func (e deathEnv) Catalog() *item.Catalog { return e.r.Catalog }
func (e deathEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().Create(con, t, value) // origin: Create (operate.c)
}
func (e deathEnv) Delete(obj world.Object, count int32) result.Result { // origin: Delete (operate.c)
	return e.r.operator().Delete(obj, count)
}
func (e deathEnv) Change(obj world.Object, a item.InstanceAttribute, value uint32) result.Result {
	return e.r.operator().Change(obj, a, value) // origin: Change (operate.c)
}
func (e deathEnv) BodyObject(id uint32, pos int32) world.Object {
	return e.r.info().BodyObject(id, pos)
}
func (e deathEnv) Random(min, max int32) int32 { return e.r.random(min, max) }
func (e deathEnv) Log(file, text string)       { gameLog{e.r}.Log(file, text) }
func (e deathEnv) DelOnMap(c *creature.Creature) { // origin: TCreature::DelOnMap (cract.c)
	e.r.Registry.DelOnMap(c, notifyEnv{e.r})
}
func (e deathEnv) ToDoClear(c *creature.Creature) { e.r.Registry.ToDoClear(c, todoEnv{e.r}) } // origin: TCreature::ToDoClear (crmove.c)

// Delete é o Delete (operate.c), que o DelOnMap usa.
func (e notifyEnv) Delete(obj world.Object, count int32) result.Result {
	return e.r.operator().Delete(obj, count)
}

// skillOwner: a criatura dona dos skills (skill.Owner)

func (o skillOwner) Skills() *skill.Base { return o.c.Skills }
func (o skillOwner) IsPlayer() bool      { return o.c.Type == creature.TypePlayer }
func (o skillOwner) Name() string        { return o.c.Name }
func (o skillOwner) Dead() bool          { return o.c.IsDead }                      // IsDead
func (o skillOwner) InWorld() bool       { return o.r.Registry.Get(o.c.ID) != nil } // GetCreature(ID)
