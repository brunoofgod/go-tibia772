package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A vez das criaturas no laço (R6): o virtual IdleStimulus que o
// TCreature::Execute chama com a fila vazia.

// idleStimulus é o virtual TCreature::IdleStimulus: o do monstro, o do NPC,
// o do jogador (R7) ou o da base. A chamada no Execute fica fora do try
// (a tabela de exceções de 0x080c1af0): o RESULT que o monstro lança sobe
// até o main como a exceção.
func (r *Realm) idleStimulus(c *creature.Creature) {
	switch o := r.nonplayerOf(c).(type) {
	case *monster.Monster:
		if res := o.IdleStimulus(homeEnv{r}); res != result.NoError { // origin: TMonster::IdleStimulus (crnonpl.c)
			panic(&gameloop.Exception{Kind: 4, Value: int32(res)})
		}
	case *npc.NPC:
		o.IdleStimulus(npcVirtEnv{r}) // origin: TNPC::IdleStimulus (crnonpl.c)
	default:
		if p := r.playerOf(c); p != nil {
			// o RESULT do ToDoStart depois da espera sobe, como o do monstro
			if res := p.IdleStimulus(); res != result.NoError { // origin: TPlayer::IdleStimulus (crplayer.c)
				panic(&gameloop.Exception{Kind: 4, Value: int32(res)})
			}
			return
		}
		c.IdleStimulus() // origin: TCreature::IdleStimulus (crmain.c)
	}
}

func (e execEnv) IdleStimulus(c *creature.Creature) { e.r.idleStimulus(c) }

// homeEnv: a vez do monstro (monster.IdleEnv e monster.MoveEnv)

func (e homeEnv) RoundNr() uint32 { return e.r.Round }          // origin: RoundNr (time.c)
func (e homeEnv) Rand() int32     { return e.r.Random.Int31() } // origin: rand (glibc)
func (e homeEnv) StartLogout(c *creature.Creature) { // origin: TCreature::StartLogout (crmain.c), com (true, true)
	c.StartLogout(crEnv(e), true, true)
}

// MonsterhomePosition é o centro do ninho (vector<TMonsterhome>(home)).
func (e homeEnv) MonsterhomePosition(home int32) (x, y, z int32) {
	h := &e.r.Homes.Homes[home-1]
	return h.X, h.Y, h.Z
}

func (e homeEnv) MonsterhomeInRange(home, x, y, z int32) bool { // origin: MonsterhomeInRange (crnonpl.c)
	return e.r.Homes.InRange(home, x, y, z, e)
}

func (e homeEnv) DynamicString(n uint32) string { // origin: GetDynamicString (strings.c)
	s, _ := notifyEnv(e).DynamicString(n)
	return s
}

// FindCreatures é o TFindCreatures(12, 12, ID, jogadores e monstros).
func (e homeEnv) FindCreatures(c *creature.Creature) []uint32 { // origin: TFindCreatures::TFindCreatures (crmain.c)
	f := e.r.Registry.FindNear(12, 12, c.ID, creature.FindPlayers|creature.FindMonsters)
	var ids []uint32
	for id := f.Next(); id != 0; id = f.Next() {
		ids = append(ids, id)
	}
	return ids
}

func (e homeEnv) GetDamageByCreature(c *creature.Creature, id uint32) int32 { // origin: TCombat::GetDamageByCreature (crcombat.c)
	return int32(e.r.Registry.GetDamageByCreature(c, id))
}

// SetAttackDest é o TCombat::SetAttackDest(id, false); o RESULT não é lido.
func (e homeEnv) SetAttackDest(c *creature.Creature, id uint32) { // origin: TCombat::SetAttackDest (crcombat.c)
	e.r.Registry.SetAttackDest(c, id, false, execEnv(e))
}

func (e homeEnv) SetChaseMode(c *creature.Creature, mode uint8) { e.r.Registry.SetChaseMode(c, mode) } // origin: TCombat::SetChaseMode (crcombat.c)
func (e homeEnv) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, max int32) result.Result { // origin: TCreature::ToDoGo (cract.c)
	return e.r.Registry.ToDoGo(c, x, y, z, dest, max, execEnv(e))
}
func (e homeEnv) ToDoAttack(c *creature.Creature) result.Result { // origin: TCreature::ToDoAttack (cract.c)
	return e.r.Registry.ToDoAttack(c, execEnv(e))
}
func (e homeEnv) RotateTo(c, t *creature.Creature) { e.r.Registry.RotateTo(c, t, execEnv(e)) } // origin: TCreature::Rotate(TCreature*) (cract.c)

func (e homeEnv) SearchFlightField(fleeing, pursuer uint32) (x, y, z int32, ok bool) { // origin: SearchFlightField (info.c)
	ok = e.r.info().SearchFlightField(fleeing, pursuer, &x, &y, &z)
	return x, y, z, ok
}
func (e homeEnv) ThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool { // origin: ThrowPossible (info.c)
	return e.r.info().ThrowPossible(fx, fy, fz, tx, ty, tz, power)
}
func (e homeEnv) ObjectDistance(a, b world.Object) int32 { return e.r.info().Distance(a, b) } // origin: ObjectDistance (info.c)

func (e homeEnv) IsProtectionZone(x, y, z int32) bool { return e.r.Store.IsProtectionZone(x, y, z) } // origin: IsProtectionZone (map.c)
func (e homeEnv) IsHouse(x, y, z int32) bool          { return e.r.Store.IsHouse(x, y, z) }          // origin: IsHouse (map.c)
func (e homeEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool { // origin: CoordinateFlag (info.c)
	return e.r.Store.CoordinateFlag(x, y, z, f)
}
func (e homeEnv) MapContainer(x, y, z int32) world.Object { return e.r.Store.MapContainer(x, y, z) } // origin: GetMapContainer (map.c)
func (e homeEnv) FirstObject(x, y, z int32) world.Object  { return e.r.Store.FirstObject(x, y, z) }  // origin: GetFirstObject (map.c)
func (e homeEnv) Next(obj world.Object) world.Object      { return e.r.Store.Next(obj) }
func (e homeEnv) Exists(obj world.Object) bool            { return e.r.Store.Exists(obj) }
func (e homeEnv) ObjectCoordinates(obj world.Object) (x, y, z int32) { // origin: GetObjectCoordinates (map.c)
	return e.r.Store.Coordinates(obj)
}
func (e homeEnv) CreatureByObject(obj world.Object) *creature.Creature { // origin: GetCreature(Object) (crmain.c)
	return e.r.Registry.GetByObject(obj)
}
func (e homeEnv) Move(id uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	return e.r.operator().Move(id, obj, dest, count, noMerge, ignore) // origin: Move (operate.c)
}
func (e homeEnv) ObjectEffect(obj world.Object, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	e.r.operator().GraphicalEffect(obj, effect)
}

// skillOwner: o dono dos skills no laço (skill.Owner)

func (o skillOwner) AnnounceChanged(kind int) { // origin: AnnounceChangedCreature (operate.c)
	o.r.operator().AnnounceChangedCreature(o.c.ID, int32(kind))
}
func (o skillOwner) NotifyAllCreatures(kind int) { // origin: NotifyAllCreatures (operate.c)
	o.r.operator().NotifyAllCreatures(o.c.Object, int32(kind), world.None)
}
func (o skillOwner) InProtectionZone() bool { // origin: IsProtectionZone (map.c)
	return o.r.Store.IsProtectionZone(o.c.Position.X, o.c.Position.Y, o.c.Position.Z)
}
func (o skillOwner) CheckCombatValues() { o.r.Registry.CheckCombatValues(o.c, combatEnv{o.r}) } // origin: TCombat::CheckCombatValues (crcombat.c)
func (o skillOwner) ResetOutfit()       { o.c.Outfit = o.c.OrgOutfit }

// deleteCreature é o delete com o destrutor virtual: o do monstro, o do
// NPC, o do jogador (R7) ou o de TCreature.
func (r *Realm) deleteCreature(c *creature.Creature) {
	switch o := r.nonplayerOf(c).(type) {
	case *monster.Monster:
		o.Destroy(&r.Nonplayers, homeEnv{r}) // origin: TMonster::~TMonster (crnonpl.c)
	case *npc.NPC:
		o.Destroy(&r.Nonplayers, nonplayerListEnv{r}) // origin: TNPC::~TNPC (crnonpl.c)
	default:
		if p := r.playerOf(c); p != nil {
			r.deletePlayer(p) // origin: TPlayer::~TPlayer (crplayer.c)
			return
		}
		r.destroyCreature(c)
	}
}

// crVirtuals: os virtuais que o ProcessCreatures chama (creature.Virtuals).
// O monstro e o NPC não redefinem o Death; o jogador sim.
func (v crVirtuals) Death() {
	if p := v.r.playerOf(v.c); p != nil {
		p.Death() // origin: TPlayer::Death (crplayer.c)
		return
	}
	v.c.Death() // origin: TCreature::Death (crmain.c)
}
func (v crVirtuals) CheckState()              { v.r.playerOf(v.c).CheckState() }              // origin: TPlayer::CheckState (crplayer.c)
func (v crVirtuals) ClearPlayerkillingMarks() { v.r.playerOf(v.c).ClearPlayerkillingMarks() } // origin: TPlayer::ClearPlayerkillingMarks (crplayer.c)
func (v crVirtuals) Delete()                  { v.r.deleteCreature(v.c) }

func (e homeEnv) DistributeExperiencePoints(c *creature.Creature, exp uint32) { // origin: TCombat::DistributeExperiencePoints (crcombat.c)
	e.r.Registry.DistributeExperiencePoints(c, exp, combatEnv(e))
}

// deathEnv: o corpo e o sangue do destrutor (creature.DeathEnv)

func (e deathEnv) CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result { // origin: CreatePool (operate.c)
	return e.r.operator().CreatePool(con, t, liquid)
}
func (e deathEnv) Move(id uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	return e.r.operator().Move(id, obj, dest, count, noMerge, ignore) // origin: Move (operate.c)
}
