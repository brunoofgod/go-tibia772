package moveuse

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// Executar as regras (moveuse.c): cada ação e o evento (as regras do tipo
// em ordem; a primeira cujas condições valem executa as ações).

// ActionEnv é o mundo das ações.
type ActionEnv interface {
	ObjectEnv
	Catalog() *item.Catalog
	CreatureByObject(obj world.Object) *creature.Creature // GetCreature(Object)
	CreatureByID(id uint32) *creature.Creature            // GetCreature(unsigned long)
	CreatureID(obj world.Object) uint32                   // Object::getCreatureID
	FirstObject(x, y, z int32) world.Object
	FirstObjectOfType(x, y, z int32, t item.ObjectType) world.Object // GetFirstSpecObject
	FirstContainerObject(con world.Object) world.Object
	TopObject(x, y, z int32, move bool) world.Object
	CronInfo(obj world.Object, remove bool) int32
	Text(handle uint32) *string // GetDynamicString (NULL é nil)
	AddText(text string) uint32 // AddDynamicString
	DeleteText(handle uint32)   // DeleteDynamicString
	CreateMonster(race, x, y, z, home int32, master uint32, effect bool)
	GraphicalEffect(obj world.Object, effect int32)
	ChangeAttribute(obj world.Object, a item.InstanceAttribute, value uint32) result.Result // Change(Object, INSTANCEATTRIBUTE, …)
	Damage(target, attacker *creature.Creature, damage, kind int32) result.Result
	SetQuestValue(p *creature.Creature, nr, value int32)
	Log(file, text string)
	SaveData(p *creature.Creature)
	StartLogout(c *creature.Creature, force, stopNow bool)
	DeleteAtCreature(id uint32, t item.ObjectType, count int32, value uint32) result.Result
	Info(obj world.Object) (string, bool) // GetInfo (NULL é falso)
	SendMessage(p *creature.Creature, mode int32, text string)
	LoadDepotBox(id uint32, nr int32, con world.Object) result.Result
	SaveDepotBox(id uint32, nr int32, con world.Object) result.Result
	SendMail(obj world.Object) result.Result
}

// EventEnv é o mundo de um evento: as condições e as ações.
type EventEnv interface {
	CondEnv
	ActionEnv
}

const (
	actionThrown  = result.Result(-1) // o throw -1 das ações
	creatureType  = 99
	talkInfo      = 0x16 // o modo de SendMessage da descrição
	maxNameText   = 200  // o texto de WRITENAME além disso é o erro
	maxEventDepth = 10
)

// ExecuteAction executa a ação da regra. Um RESULT das ações é o erro
// (com o tipo da ação).
//
// origin: ExecuteAction @0x080755c0 (moveuse.c)
func ExecuteAction(event int, a *Action, user, obj1, obj2 world.Object, temp *world.Object, env ActionEnv) {
	if r := executeAction(event, a, user, obj1, obj2, temp, env); r != result.NoError {
		env.Error(fmt.Sprintf("ExecuteAction: Exception %d (Aktion %d).\n", r, a.Type))
	}
}

func executeAction(event int, a *Action, user, obj1, obj2 world.Object, temp *world.Object, env ActionEnv) result.Result {
	p := &a.Parameters
	cat := env.Catalog()
	eventObj := func(nr int32) world.Object { return GetEventObject(nr, user, obj1, obj2, *temp, env) }
	abs := func(n int32) (int32, int32, int32) { return kernel.UnpackAbsoluteCoordinate(uint32(n)) }
	rel := func(obj world.Object, n int32) (int32, int32, int32) {
		x, y, z := env.Coordinates(obj)
		dx, dy, dz := kernel.UnpackRelativeCoordinate(uint32(n))
		return x + dx, y + dy, z + dz
	}
	// o objeto de uma criatura (nil: não é, ou não existe)
	creatureOf := func(obj world.Object) *creature.Creature {
		if env.Type(obj).ID() != creatureType {
			return nil
		}
		return env.CreatureByObject(obj)
	}
	playerOf := func(obj world.Object) *creature.Creature {
		if c := creatureOf(obj); c != nil && c.Type == creature.TypePlayer {
			return c
		}
		return nil
	}
	notFound := func(name string, t, x, y, z int32) {
		env.Error(fmt.Sprintf("ExecuteAction (%s): Kein Objekt %d auf [%d,%d,%d].\n", name, t, x, y, z))
	}
	// o DELETE de um uso apaga um; o de um movimento, tudo
	deleteCount := int32(-1)
	if event < EventMovement {
		deleteCount = 1
	}

	switch a.Type {
	case ActCreateOnMap:
		x, y, z := abs(p[0])
		*temp = CreateObject(env.MapContainer(x, y, z), cat.Type(p[1]), uint32(p[2]), env)
	case ActCreate:
		obj := eventObj(p[0])
		*temp = CreateObject(env.Container(obj), cat.Type(p[1]), uint32(p[2]), env)
	case ActMonsterOnMap:
		x, y, z := abs(p[0])
		env.CreateMonster(p[1], x, y, z, 0, 0, true)
	case ActMonster:
		x, y, z := env.Coordinates(eventObj(p[0]))
		env.CreateMonster(p[1], x, y, z, 0, 0, true)
	case ActEffectOnMap:
		x, y, z := abs(p[0])
		env.GraphicalEffect(env.MapContainer(x, y, z), p[1])
	case ActEffect:
		env.GraphicalEffect(env.MapContainerOf(eventObj(p[0])), p[1])
	case ActTextOnMap:
		x, y, z := abs(p[0])
		TextEffect(env.Text(uint32(p[1])), x, y, z, p[2], env)
	case ActText:
		x, y, z := env.Coordinates(eventObj(p[0]))
		TextEffect(env.Text(uint32(p[1])), x, y, z, p[2], env)
	case ActChangeOnMap:
		x, y, z := abs(p[0])
		*temp = env.FirstObjectOfType(x, y, z, cat.Type(p[1]))
		if *temp == world.None {
			notFound("CHANGEONMAP", p[1], x, y, z)
			return result.NoError
		}
		return ChangeObject(*temp, cat.Type(p[2]), uint32(p[3]), env)
	case ActChange:
		return ChangeObject(eventObj(p[0]), cat.Type(p[1]), uint32(p[2]), env)
	case ActChangeRel:
		x, y, z := rel(eventObj(p[0]), p[1])
		*temp = env.FirstObjectOfType(x, y, z, cat.Type(p[2]))
		if *temp == world.None {
			notFound("CHANGEREL", p[2], x, y, z)
			return result.NoError
		}
		return ChangeObject(*temp, cat.Type(p[3]), uint32(p[4]), env)
	case ActSetAttribute:
		return env.ChangeAttribute(eventObj(p[0]), item.InstanceAttribute(p[1]), uint32(p[2]))
	case ActChangeAttribute:
		obj := eventObj(p[0])
		at := item.InstanceAttribute(p[1])
		v := int32(env.Attribute(obj, at)) + p[2]
		if v <= 0 { // não fica negativo, mas também não some
			v = 0
			if env.Attribute(obj, at) != 0 {
				v = 1
			}
		}
		return env.ChangeAttribute(obj, at, uint32(v))
	case ActSetQuestValue:
		obj := eventObj(p[0])
		if env.Type(obj).ID() != creatureType { // o tipo é lido de novo para a mensagem
			env.Error(fmt.Sprintf("ExecuteAction (SETQUESTVALUE): Objekt ist keine Kreatur, sondern Typ %d.\n", env.Type(obj).ID()))
			return result.NoError
		}
		c := env.CreatureByObject(obj)
		if c == nil || c.Type != creature.TypePlayer {
			env.Error("ExecuteAction (SETQUESTVALUE): Kreatur existiert nicht oder ist kein Spieler.\n")
			return result.NoError
		}
		env.SetQuestValue(c, p[1], p[2])
	case ActDamage:
		var attacker *creature.Creature
		if atk := eventObj(p[0]); atk != world.None {
			if env.Type(atk).ID() == creatureType {
				attacker = env.CreatureByObject(atk)
			}
			// um campo mágico recente fere em nome de quem o criou
			if t := env.Type(atk); t.HasFlag(item.FlagMagicField) && env.Attribute(atk, item.InstanceResponsible) != 0 {
				if uint32(env.CronInfo(atk, false)+5) > env.Type(atk).Attribute(item.AttrTotalExpireTime) {
					attacker = env.CreatureByID(env.Attribute(atk, item.InstanceResponsible))
				}
			}
		}
		obj := eventObj(p[1])
		if env.Type(obj).ID() != creatureType {
			env.Error(fmt.Sprintf("ExecuteAction (DAMAGE): Objekt ist keine Kreatur, sondern Typ %d.\n", env.Type(obj).ID()))
			return result.NoError
		}
		c := env.CreatureByObject(obj)
		if c == nil {
			env.Error("ExecuteAction (DAMAGE): Kreatur existiert nicht.\n")
			return result.NoError
		}
		return env.Damage(c, attacker, p[3], p[2])
	case ActSetStart:
		c := playerOf(eventObj(p[0]))
		if c == nil {
			return actionThrown
		}
		env.Log("game", fmt.Sprintf("Setze neue Startposition f\xfcr %s.\n", c.Name))
		c.Start.X, c.Start.Y, c.Start.Z = abs(p[1])
		env.SaveData(c)
	case ActWriteName:
		c := creatureOf(eventObj(p[0]))
		if c == nil {
			return actionThrown
		}
		var text string
		if s := env.Text(uint32(p[1])); s != nil {
			text = *s
		}
		var buf []byte
		for i := 0; i < len(text); i++ {
			if text[i] == '%' && i+1 < len(text) && text[i+1] == 'N' {
				buf = append(buf, c.Name...)
				i++
			} else {
				buf = append(buf, text[i])
			}
			if len(buf) > maxNameText {
				return actionThrown
			}
		}
		return writeText(eventObj(p[2]), func() string { return string(buf) }, env)
	case ActWriteText:
		return writeText(eventObj(p[1]), func() string {
			if s := env.Text(uint32(p[0])); s != nil {
				return *s
			}
			return ""
		}, env)
	case ActLogout:
		c := creatureOf(eventObj(p[0]))
		if c == nil {
			return actionThrown
		}
		env.StartLogout(c, true, true)
	case ActMoveAllOnMap:
		x, y, z := abs(p[0])
		first := env.FirstObject(x, y, z)
		dx, dy, dz := abs(p[1])
		MoveAllObjects(first, env.MapContainer(dx, dy, dz), world.None, false, env)
	case ActMoveAll:
		first := env.FirstContainerObject(env.Container(eventObj(p[0])))
		x, y, z := abs(p[1])
		MoveAllObjects(first, env.MapContainer(x, y, z), first, false, env)
	case ActMoveAllRel:
		first := env.FirstContainerObject(env.Container(eventObj(p[0])))
		x, y, z := rel(first, p[1])
		MoveAllObjects(first, env.MapContainer(x, y, z), first, false, env)
	case ActMoveTopOnMap:
		x, y, z := abs(p[0])
		obj := env.FirstObjectOfType(x, y, z, cat.Type(p[1]))
		if obj == world.None {
			notFound("MOVETOPONMAP", p[1], x, y, z)
			return result.NoError
		}
		dx, dy, dz := abs(p[2])
		dest := env.MapContainer(dx, dy, dz)
		MoveAllObjects(env.Next(obj), dest, world.None, true, env)
	case ActMoveTop:
		obj := eventObj(p[0])
		x, y, z := abs(p[1])
		dest := env.MapContainer(x, y, z)
		MoveAllObjects(env.Next(obj), dest, world.None, true, env)
	case ActMoveTopRel:
		obj := eventObj(p[0])
		x, y, z := rel(obj, p[1])
		dest := env.MapContainer(x, y, z)
		MoveAllObjects(env.Next(obj), dest, world.None, true, env)
	case ActMove:
		obj := eventObj(p[0])
		x, y, z := abs(p[1])
		return MoveOneObject(obj, env.MapContainer(x, y, z), env)
	case ActMoveRel:
		obj := eventObj(p[0])
		x, y, z := rel(eventObj(p[1]), p[2])
		return MoveOneObject(obj, env.MapContainer(x, y, z), env)
	case ActRetrieve:
		ref := eventObj(p[0])
		x, y, z := env.Coordinates(ref)
		sx, sy, sz := kernel.UnpackRelativeCoordinate(uint32(p[1]))
		top := env.TopObject(x+sx, y+sy, z+sz, false)
		if top == world.None || env.Type(top).HasFlag(item.FlagUnmove) {
			return result.NoError
		}
		dx, dy, dz := kernel.UnpackRelativeCoordinate(uint32(p[2]))
		return MoveOneObject(top, env.MapContainer(x+dx, y+dy, z+dz), env)
	case ActDeleteAllOnMap:
		x, y, z := abs(p[0])
		first := env.FirstObject(x, y, z)
		DeleteAllObjects(first, first, false, env) // o primeiro fica
	case ActDeleteTopOnMap:
		x, y, z := abs(p[0])
		obj := env.FirstObjectOfType(x, y, z, cat.Type(p[1]))
		if obj == world.None {
			return actionThrown
		}
		DeleteAllObjects(env.Next(obj), obj, true, env)
	case ActDeleteOnMap:
		x, y, z := abs(p[0])
		obj := env.FirstObjectOfType(x, y, z, cat.Type(p[1]))
		if obj == world.None {
			notFound("DELETEONMAP", p[1], x, y, z)
			return result.NoError
		}
		return env.Delete(obj, deleteCount)
	case ActDelete:
		obj := eventObj(p[0])
		if obj == world.None {
			return actionThrown
		}
		return env.Delete(obj, deleteCount)
	case ActDeleteInInventory:
		obj := eventObj(p[0])
		if env.Type(obj).ID() != creatureType {
			return actionThrown
		}
		t := cat.Type(p[1])
		return env.DeleteAtCreature(env.CreatureID(obj), t, 1, uint32(p[2]))
	case ActDescription:
		c := playerOf(eventObj(p[1]))
		if c == nil {
			return result.NoError
		}
		info, ok := env.Info(eventObj(p[0]))
		if !ok {
			info = "(null)"
		}
		env.SendMessage(c, talkInfo, info+".")
	case ActLoadDepot, ActSaveDepot:
		obj := eventObj(p[2])
		if env.Type(obj).ID() != creatureType {
			return actionThrown
		}
		x, y, z := abs(p[0])
		box := env.FirstObjectOfType(x, y, z, cat.Type(p[1]))
		if box == world.None {
			return actionThrown
		}
		if a.Type == ActLoadDepot {
			return env.LoadDepotBox(env.CreatureID(obj), p[3], box)
		}
		return env.SaveDepotBox(env.CreatureID(obj), p[3], box)
	case ActSendMail:
		return env.SendMail(eventObj(p[0]))
	case ActNop:
	default:
		env.Error(fmt.Sprintf("ExecuteAction: Unbekannte Aktion %d.\n", a.Type))
	}
	return result.NoError
}

// writeText troca o texto de um objeto de texto (sem ser um, o throw; o
// texto novo é lido depois de apagar o velho) e apaga o autor.
func writeText(obj world.Object, text func() string, env ActionEnv) result.Result {
	if obj == world.None || !env.Type(obj).HasFlag(item.FlagText) {
		return actionThrown
	}
	env.DeleteText(env.Attribute(obj, item.InstanceTextString))
	if r := env.ChangeAttribute(obj, item.InstanceTextString, env.AddText(text())); r != result.NoError {
		return r
	}
	return env.ChangeAttribute(obj, item.InstanceEditor, 0)
}

// HandleEvent confere as regras do evento em ordem: a primeira cujas
// condições valem executa as ações (com o mesmo temporário) e dá
// verdadeiro. Um evento dentro de mais de 10 é o erro.
//
// origin: HandleEvent @0x08077e80 (moveuse.c)
func (d *Database) HandleEvent(event int, user, obj1, obj2 world.Object, env EventEnv) bool {
	if d.Depth > maxEventDepth {
		env.Error("HandleEvent: Endlosschleife im Move/Use-System vermutet.\n")
		return false
	}
	d.Depth++
	defer func() { d.Depth-- }()
	for i := range d.Rules[event] {
		rule := &d.Rules[event][i]
		temp := world.None
		ok := true
		for c := rule.FirstCondition; ok && c <= rule.LastCondition; c++ {
			ok = CheckCondition(event, &d.Conditions[c-1], user, obj1, obj2, &temp, env)
		}
		if !ok {
			continue
		}
		for n := rule.FirstAction; n <= rule.LastAction; n++ {
			ExecuteAction(event, &d.Actions[n-1], user, obj1, obj2, &temp, env)
		}
		return true
	}
	return false
}
