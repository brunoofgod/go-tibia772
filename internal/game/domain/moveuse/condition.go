package moveuse

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// As condições das regras (moveuse.c): o objeto de cada parâmetro e o
// teste de cada tipo de condição.

// CondEnv é o mundo das condições.
type CondEnv interface {
	Error(text string)
	Type(obj world.Object) item.ObjectType
	Coordinates(obj world.Object) (x, y, z int32)
	Attribute(obj world.Object, a item.InstanceAttribute) uint32
	CreatureID(obj world.Object) uint32 // Object::getCreatureID
	MapContainer(x, y, z int32) world.Object
	MapContainerOf(obj world.Object) world.Object
	CountInContainer(con world.Object) int32
	FirstObjectOfType(x, y, z int32, t item.ObjectType) world.Object // GetFirstSpecObject
	InventoryObject(id uint32, t item.ObjectType, value uint32) world.Object
	BodyPosition(obj world.Object) int32
	Catalog() *item.Catalog
	DynamicString(handle uint32) string
	CreatureByObject(obj world.Object) *creature.Creature // GetCreature(Object)
	IsPeaceful(c *creature.Creature) bool                 // o virtual IsPeaceful
	LogoutPossible(c *creature.Creature) int32
	EffectiveProfession(c *creature.Creature) uint8 // TPlayer::GetEffectiveProfession
	QuestValue(c *creature.Creature, nr int32) int32
	CheckRight(id uint32, right int32) bool
	Probe(c *creature.Creature, skill, value, chance int32) bool // o virtual Probe do skill, aprendendo
	IsProtectionZone(x, y, z int32) bool
	IsHouse(x, y, z int32) bool
	HouseID(x, y, z int32) uint16
	IsOwner(house uint16, c *creature.Creature) bool
	Random(min, max int32) int32
}

const maxSkillNr = 24

// GetEventObject é o objeto do parâmetro: nenhum, obj1, obj2, o usuário ou
// o temporário (outro número é o erro e nenhum).
//
// origin: GetEventObject @0x08072450 (moveuse.c)
func GetEventObject(nr int32, user, obj1, obj2, temp world.Object, env interface{ Error(string) }) world.Object {
	switch nr {
	case ObjNull:
		return world.None
	case ObjObj1:
		return obj1
	case ObjObj2:
		return obj2
	case ObjUser:
		return user
	case ObjTemp:
		return temp
	}
	env.Error(fmt.Sprintf("GetEventObject: Unbekannte Nummer %d.\n", nr))
	return world.None
}

// Compare compara a e b pelo operador (<, =, >, G maior ou igual, L menor
// ou igual, N diferente); outro operador é o erro e falso.
//
// origin: Compare @0x080724c0 (moveuse.c)
func Compare(a, op, b int32, env CondEnv) bool {
	switch op {
	case '<':
		return a < b
	case '=':
		return a == b
	case '>':
		return a > b
	case 'G':
		return a >= b
	case 'L':
		return a <= b
	case 'N':
		return a != b
	}
	env.Error(fmt.Sprintf("Compare: Ung\xfcltiger Operator %d.\n", op))
	return false
}

// player é a criatura jogadora do objeto (de criatura), ou nil.
func player(obj world.Object, env CondEnv) *creature.Creature {
	if !env.Type(obj).IsCreature() {
		return nil
	}
	c := env.CreatureByObject(obj)
	if c == nil || c.Type != creature.TypePlayer {
		return nil
	}
	return c
}

// CheckCondition testa a condição; com o modificador !, o contrário; com ~,
// sempre verdadeiro (o teste acontece, com os efeitos). IsObjectThere,
// IsCreatureThere, IsPlayerThere e IsObjectInInventory guardam o objeto
// achado em temp.
//
// QUIRK: HasText com o texto vazio (a string dinâmica 0, NULL) faz strcmp
// com NULL no original; aqui é a string vazia.
//
// origin: CheckCondition @0x08072530 (moveuse.c)
func CheckCondition(event int, c *Condition, user, obj1, obj2 world.Object, temp *world.Object, env CondEnv) bool {
	p := c.Parameters
	obj := func(i int) world.Object { return GetEventObject(p[i], user, obj1, obj2, *temp, env) }
	result := false
	switch c.Type {
	case CondIsPosition:
		o := obj(0)
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(p[1]))
		ox, oy, oz := env.Coordinates(o)
		result = x == ox && y == oy && z == oz
	case CondIsType:
		result = env.Type(obj(0)).ID() == p[1]
	case CondIsCreature:
		result = env.Type(obj(0)).IsCreature()
	case CondIsPlayer:
		result = player(obj(0), env) != nil
	case CondHasFlag:
		result = env.Type(obj(0)).HasFlag(item.Flag(p[1]))
	case CondHasTypeAttribute:
		result = Compare(int32(env.Type(obj(0)).Attribute(item.TypeAttribute(p[1]))), p[2], p[3], env)
	case CondHasInstanceAttribute:
		result = Compare(int32(env.Attribute(obj(0), item.InstanceAttribute(p[1]))), p[2], p[3], env)
	case CondHasText:
		o := obj(0)
		want := env.DynamicString(uint32(p[1]))
		result = env.DynamicString(env.Attribute(o, item.InstanceTextString)) == want
	case CondIsPeaceful:
		o := obj(0)
		if env.Type(o).IsCreature() {
			if cr := env.CreatureByObject(o); cr != nil {
				result = env.IsPeaceful(cr)
			}
		}
	case CondMayLogout:
		if pl := player(obj(0), env); pl != nil {
			result = env.LogoutPossible(pl) == creature.LogoutOK
		}
	case CondHasProfession:
		if pl := player(obj(0), env); pl != nil {
			result = int32(env.EffectiveProfession(pl)) == p[1]
		}
	case CondHasLevel:
		o := obj(0)
		if env.Type(o).IsCreature() {
			if cr := env.CreatureByObject(o); cr != nil {
				result = Compare(cr.Skills.Skills[0].Get(), p[1], p[2], env)
			}
		}
	case CondHasRight:
		if pl := player(obj(0), env); pl != nil {
			result = env.CheckRight(pl.ID, p[1])
		}
	case CondHasQuestValue:
		if pl := player(obj(0), env); pl != nil {
			result = Compare(env.QuestValue(pl, p[1]), p[2], p[3], env)
		}
	case CondTestSkill:
		o := obj(0)
		if env.Type(o).IsCreature() {
			cr := env.CreatureByObject(o)
			if p[1] < 0 || p[1] > maxSkillNr {
				env.Error(fmt.Sprintf("CheckCondition (TestSkill): Ung\xfcltige Skillnummer %d.\n", p[1]))
			} else if cr != nil {
				result = env.Probe(cr, p[1], p[2], p[3])
			}
		}
	case CondCountObjects:
		con := env.MapContainerOf(obj(0))
		result = Compare(env.CountInContainer(con), p[1], p[2], env)
	case CondCountObjectsOnMap:
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(p[0]))
		result = Compare(env.CountInContainer(env.MapContainer(x, y, z)), p[1], p[2], env)
	case CondIsObjectThere:
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(p[0]))
		*temp = env.FirstObjectOfType(x, y, z, env.Catalog().Type(p[1]))
		result = *temp != world.None
	case CondIsCreatureThere:
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(p[0]))
		*temp = env.FirstObjectOfType(x, y, z, env.Catalog().Type(item.CreatureContainer))
		result = *temp != world.None
	case CondIsPlayerThere:
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(p[0]))
		*temp = env.FirstObjectOfType(x, y, z, env.Catalog().Type(item.CreatureContainer))
		if *temp != world.None {
			if cr := env.CreatureByObject(*temp); cr != nil {
				result = cr.Type == creature.TypePlayer
			}
		}
	case CondIsObjectInInventory:
		o := obj(0)
		if env.Type(o).IsCreature() {
			*temp = env.InventoryObject(env.CreatureID(o), env.Catalog().Type(p[1]), uint32(p[2]))
			result = *temp != world.None
		}
	case CondIsProtectionZone:
		result = env.IsProtectionZone(env.Coordinates(obj(0)))
	case CondIsHouse:
		result = env.IsHouse(env.Coordinates(obj(0)))
	case CondIsHouseOwner:
		x, y, z := env.Coordinates(obj(0))
		if pl := player(obj(1), env); pl != nil {
			result = env.IsOwner(env.HouseID(x, y, z), pl)
		}
	case CondIsDressed:
		o := obj(0)
		t := env.Type(o)
		if !t.HasFlag(item.FlagClothes) {
			env.Error("CheckCondition (IsDressed): Objekt ist kein Kleidungsst\xfcck.\n")
		} else {
			result = env.BodyPosition(o) == int32(t.Attribute(item.AttrBodyPosition))
		}
	case CondRandom:
		result = env.Random(1, 100) <= p[0]
	default:
		env.Error(fmt.Sprintf("CheckCondition: Unbekannte Bedingung %d.\n", c.Type))
		return false
	}
	switch c.Modifier {
	case ModifierNormal:
		return result
	case ModifierNot:
		return !result
	case ModifierTilde:
		return true
	}
	return false
}
