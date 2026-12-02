package moveuse

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Usar os objetos (moveuse.c): abrir containers, os baús de missão, beber e
// derramar líquidos, comer, ler e os objetos que informam. Cada um devolve
// o RESULT que o original lança (ERROR depois do erro registrado).

// UseEnv é o mundo de usar os objetos.
type UseEnv interface {
	ObjectEnv
	Catalog() *item.Catalog
	CreatureID(obj world.Object) uint32 // Object::getCreatureID
	FirstContainerObject(con world.Object) world.Object
	ChangeAttribute(obj world.Object, a item.InstanceAttribute, value uint32) result.Result
	Damage(target, attacker *creature.Creature, damage, kind int32) result.Result
	SetQuestValue(p *creature.Creature, nr, value int32)
	SendMessage(p *creature.Creature, mode int32, text string)
	Player(id uint32) *creature.Creature // GetPlayer (nil: não está no jogo)
	OpenContainer(p *creature.Creature, window int32) world.Object
	SetOpenContainer(p *creature.Creature, window int32, obj world.Object)
	SendContainer(p *creature.Creature, window int32)
	SendCloseContainer(p *creature.Creature, window int32)
	SendEditText(p *creature.Creature, obj world.Object)
	Print(level int32, text string)
	QuestValue(p *creature.Creature, nr int32) int32
	CheckRight(id uint32, right int32) bool
	CountInContainer(con world.Object) int32
	CompleteWeight(obj world.Object) int32
	InventoryWeight(id uint32) int32
	Name(obj world.Object) string // GetName
	Copy(con, obj world.Object) (world.Object, result.Result)
	BodyObject(id uint32, pos int32) world.Object
	BodyContainer(id uint32, pos int32) world.Object
	CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result
	DrinkPotion(id uint32, obj world.Object) result.Result
	// Talk é Talk(id, mode, NULL, text, false) (operate.c).
	Talk(id uint32, mode int32, text string) result.Result
	SkillGet(p *creature.Creature, nr int32) int32   // TSkill::Get
	SkillMax(p *creature.Creature, nr int32) int32   // TSkill::Max
	TimerValue(p *creature.Creature, nr int32) int32 // TSkill::TimerValue
	SetTimer(p *creature.Creature, nr, cycle, count, maxCount, extra int32)
	Date() (year, cycle, day int32)
	Time() (hour, minute int32)
	// fatia 6b
	CreatureByID(id uint32) *creature.Creature // GetCreature(unsigned long)
	GraphicalEffect(obj world.Object, effect int32)
	Random(min, max int32) int32
	Empty(obj world.Object, remaining int32) result.Result
	HouseID(x, y, z int32) uint16
	IsOwner(house uint16, p *creature.Creature) bool
	MayOpenDoor(door world.Object, p *creature.Creature) bool
	Info(obj world.Object) (string, bool) // GetInfo (NULL é falso)
	HandleEvent(event int, user, obj1, obj2 world.Object) bool
}

const (
	maxWindows        = 16
	maxChestQuest     = 499
	numBodyPositions  = 10
	skillLevel        = 0  // LEVEL
	skillCarry        = 5  // CARRYSTRENGTH
	skillFed          = 14 // FED
	skillDrunken      = 20 // DRUNKEN
	rightUnlimitedCap = 65 // UNLIMITED_CAPACITY
	rightZeroCap      = 66 // ZERO_CAPACITY
	nutritionCycle    = 12 // cada ponto de nutrição em ciclos do skill
	maxDrunken        = 4
	drunkenTimer      = 120
	poisonDamage      = 200
	damagePoison      = 0x20
	talkSay           = 1
	questBlessings    = 101 // as cinco bênçãos: 101 a 105
)

func useFail(env UseEnv, format string, args ...any) result.Result {
	env.Error(fmt.Sprintf(format, args...))
	return result.Error
}

// pronoun é "it" ou, para uma pilha de mais de um, many.
func pronoun(env UseEnv, obj world.Object, one, many string) string {
	if env.Type(obj).HasFlag(item.FlagCumulative) && env.Attribute(obj, item.InstanceAmount) > 1 {
		return many
	}
	return one
}

// UseContainer abre o container obj na janela window do jogador cr; se ele
// já está aberto numa janela, fecha essa janela.
//
// origin: UseContainer @0x08078010 (moveuse.c)
func UseContainer(cr uint32, obj world.Object, window uint8, env UseEnv) result.Result {
	switch {
	case !env.Exists(obj):
		return useFail(env, "UseContainer: \xdcbergebenes Objekt existiert nicht.\n")
	case !env.Type(obj).HasFlag(item.FlagContainer):
		return useFail(env, "UseContainer: \xdcbergebenes Objekt ist kein Container.\n")
	case window >= maxWindows:
		return useFail(env, "UseContainer: Ung\xfcltige Fensternummer %d.\n", window)
	case env.Type(obj).IsCreature():
		return result.NotUsable
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseContainer: Spieler %d existiert nicht.\n", int32(cr))
	}
	for i := int32(0); i < maxWindows; i++ {
		if env.OpenContainer(p, i) == obj {
			env.SetOpenContainer(p, i, world.None)
			env.SendCloseContainer(p, i)
			return result.NoError
		}
	}
	env.SetOpenContainer(p, int32(window), obj)
	env.SendContainer(p, int32(window))
	return result.NoError
}

// UseChest abre o baú de missão obj: na primeira vez, uma cópia do tesouro
// vai para o jogador (um container do corpo ou uma posição vazia) e a
// missão fica marcada; depois, o baú está vazio.
//
// QUIRK: o tesouro com o flag MOVEMENTEVENT procura primeiro os containers
// do corpo; os outros, primeiro as posições vazias. Sem lugar, a cópia é
// apagada (e a missão não fica marcada).
//
// origin: UseChest @0x080781d0 (moveuse.c)
func UseChest(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseChest: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagChest) {
		return useFail(env, "UseChest: \xdcbergebenes Objekt ist keine Schatztruhe.\n")
	}
	x, y, z := env.Coordinates(obj)
	nr := int32(env.Attribute(obj, item.InstanceChestQuestNumber))
	if nr < 1 || nr > maxChestQuest {
		return useFail(env, "UseChest: Ung\xfcltige Nummer %d auf Schatztruhe an Position [%d,%d,%d].\n", nr, x, y, z)
	}
	if env.CountInContainer(obj) != 1 {
		return useFail(env, "UseChest: Schatztruhe auf Position [%d,%d,%d] enth\xe4lt nicht genau ein Objekt.\n", x, y, z)
	}
	treasure := env.FirstContainerObject(obj)
	// QUIRK: o original não passa as coordenadas: o primeiro número é o
	// último flag conferido e os outros dois são endereços da pilha (aqui, 0).
	if t := env.Type(treasure); t.HasFlag(item.FlagUnmove) {
		return useFail(env, "UseChest: Schatz auf Position [%d,%d,%d] ist nicht nehmbar.\n", item.FlagUnmove, 0, 0)
	} else if !t.HasFlag(item.FlagTake) {
		return useFail(env, "UseChest: Schatz auf Position [%d,%d,%d] ist nicht nehmbar.\n", item.FlagTake, 0, 0)
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseChest: Spieler %d existiert nicht.\n", int32(cr))
	}
	if env.QuestValue(p, nr) != 0 {
		env.Print(3, "Schatztruhe ist schon bekannt.\n")
		name, _ := env.Type(obj).Name(-1)
		env.SendMessage(p, talkInfo, fmt.Sprintf("The %s is empty.", name))
		return result.NoError
	}
	if !env.CheckRight(cr, rightUnlimitedCap) {
		weight := env.CompleteWeight(treasure)
		if weight+env.InventoryWeight(cr) > env.SkillGet(p, skillCarry)*100 || env.CheckRight(cr, rightZeroCap) {
			them := pronoun(env, treasure, "it is", "they are")
			env.SendMessage(p, talkInfo, fmt.Sprintf("You have found %s. Weighing %d.%02d oz %s too heavy.",
				env.Name(treasure), weight/100, weight%100, them))
			return result.NoError
		}
	}
	cp, r := env.Copy(env.Container(treasure), treasure)
	if r != result.NoError {
		return r
	}
	containersFirst := env.Type(cp).HasFlag(item.FlagMovementEvent)
	first := true
	for pos := int32(1); ; pos++ {
		r := func() result.Result {
			body := env.BodyObject(cr, pos)
			if containersFirst == first { // os containers do corpo
				if body == world.None || !env.Type(body).HasFlag(item.FlagContainer) {
					return result.NoRoom
				}
				return env.Move(cr, cp, body, -1, true, world.None)
			}
			if body != world.None { // as posições vazias
				return result.NoRoom
			}
			return env.Move(cr, cp, env.BodyContainer(cr, pos), -1, true, world.None)
		}()
		if r == result.NoError {
			break
		}
		if r == result.TooHeavy {
			env.Error(fmt.Sprintf("UseChest: Schatz auf Position [%d,%d,%d] ist doch zu schwer.\n", x, y, z))
		}
		if pos < numBodyPositions {
			continue
		}
		if first {
			first, pos = false, 0
			continue
		}
		env.SendMessage(p, talkInfo, fmt.Sprintf("You have found %s, but you have no room to take %s.\n",
			env.Name(cp), pronoun(env, cp, "it", "them")))
		return env.Delete(cp, -1)
	}
	env.SendMessage(p, talkInfo, fmt.Sprintf("You have found %s.\n", env.Name(cp)))
	env.SetQuestValue(p, nr, 1)
	return result.NoError
}

// UseLiquidContainer usa o recipiente obj em dest: enche numa fonte,
// despeja num recipiente vazio, bebe (dest é o próprio jogador, ou o campo
// dele) ou derrama no chão.
//
// origin: UseLiquidContainer @0x08078960 (moveuse.c)
func UseLiquidContainer(cr uint32, obj, dest world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseLiquidContainer: \xdcbergebenes Objekt Obj existiert nicht.\n")
	}
	if !env.Exists(dest) {
		return useFail(env, "UseLiquidContainer: \xdcbergebenes Objekt Dest existiert nicht (Obj %d).\n",
			env.Type(obj).ID())
	}
	if !env.Type(obj).HasFlag(item.FlagLiquidContainer) {
		return useFail(env, "UseLiquidContainer: \xdcbergebenes Objekt ist kein Fl\xfcssigkeitscontainer.\n")
	}
	liquid := func(o world.Object) uint32 { return env.Attribute(o, item.InstanceContainerLiquidType) }
	if t := env.Type(dest); t.HasFlag(item.FlagLiquidSource) && liquid(obj) == 0 { // encher
		return env.ChangeAttribute(obj, item.InstanceContainerLiquidType, t.Attribute(item.AttrSourceLiquidType))
	}
	if env.Type(dest).HasFlag(item.FlagLiquidContainer) && liquid(obj) != 0 && liquid(dest) == 0 { // despejar
		if r := env.ChangeAttribute(dest, item.InstanceContainerLiquidType, liquid(obj)); r != result.NoError {
			return r
		}
		return env.ChangeAttribute(obj, item.InstanceContainerLiquidType, 0)
	}
	if !env.Type(dest).IsCreature() { // o jogador no mesmo lugar
		for o := env.FirstContainerObject(env.Container(dest)); o != world.None; o = env.Next(o) {
			if env.Type(o).IsCreature() && env.CreatureID(o) == cr {
				dest = o
				break
			}
		}
	}
	if env.Type(dest).IsCreature() && env.CreatureID(dest) == cr {
		return drink(cr, obj, env)
	}
	l := liquid(obj)
	if l == 0 {
		return result.NotUsable
	}
	x, y, z := env.Coordinates(dest)
	if !env.CoordinateFlag(x, y, z, item.FlagBank) || env.CoordinateFlag(x, y, z, item.FlagUnlay) {
		return result.NoRoom
	}
	if r := env.ChangeAttribute(obj, item.InstanceContainerLiquidType, 0); r != result.NoError {
		return r
	}
	return env.CreatePool(env.MapContainerOf(dest), env.Catalog().SpecialObject(item.MeaningBloodPool), l)
}

// drink bebe o líquido de obj: a cerveja e o vinho embebedam, o líquido 6
// envenena, as poções são de magic.c; o jogador fala.
func drink(cr uint32, obj world.Object, env UseEnv) result.Result {
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseLiquidContainer: Spieler %d existiert nicht.\n", int32(cr))
	}
	empty := func() result.Result { return env.ChangeAttribute(obj, item.InstanceContainerLiquidType, 0) }
	var text string
	switch env.Attribute(obj, item.InstanceContainerLiquidType) {
	case 0:
		return result.NoError
	case 2, 3:
		if r := empty(); r != result.NoError {
			return r
		}
		text = "Aah..."
		if env.TimerValue(p, skillDrunken) <= maxDrunken {
			env.SetTimer(p, skillDrunken, env.TimerValue(p, skillDrunken)+1, drunkenTimer, drunkenTimer, -1)
		}
	case 6:
		if r := empty(); r != result.NoError {
			return r
		}
		if r := env.Damage(p, nil, poisonDamage, damagePoison); r != result.NoError {
			return r
		}
		text = "Urgh!"
	case 8:
		if r := empty(); r != result.NoError {
			return r
		}
		text = "Urgh!"
	case 10, 11:
		if r := env.DrinkPotion(cr, obj); r != result.NoError {
			return r
		}
		text = "Aaaah..."
	case 12:
		if r := empty(); r != result.NoError {
			return r
		}
		text = "Mmmh."
	default:
		if r := empty(); r != result.NoError {
			return r
		}
		text = "Gulp."
	}
	return env.Talk(cr, talkSay, text)
}

// UseFood come obj: o skill FED sobe pela nutrição, se cabe.
//
// origin: UseFood @0x08078f60 (moveuse.c)
func UseFood(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseFood: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagFood) {
		return useFail(env, "UseFood: \xdcbergebenes Objekt ist kein Nahrungsmittel.\n")
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseFood: Kreatur %d existiert nicht.\n", int32(cr))
	}
	food := int32(env.Type(obj).Attribute(item.AttrNutrition)) * nutritionCycle
	if env.TimerValue(p, skillFed) > env.SkillMax(p, skillFed)-food {
		return result.FedUp
	}
	env.SetTimer(p, skillFed, env.TimerValue(p, skillFed)+food, 0, 0, -1)
	return env.Delete(obj, 1)
}

// UseTextObject abre o texto de obj para o jogador ler ou escrever.
//
// origin: UseTextObject @0x08079110 (moveuse.c)
func UseTextObject(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseTextObject: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagText) {
		return useFail(env, "UseTextObject: \xdcbergebenes Objekt ist kein Schriftst\xfcck.\n")
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseTextObject: Kreatur %d existiert nicht.\n", int32(cr))
	}
	env.SendEditText(p, obj)
	return result.NoError
}

// blessings são as bênçãos, das missões 101 a 105.
var blessings = []string{"\nWisdom of Solitude", "\nSpark of the Phoenix", "\nFire of the Suns",
	"\nSpiritual Shielding", "\nEmbrace of Tibia"}

// UseAnnouncer dá a informação de obj: a data, a hora, as bênçãos do
// jogador ou um texto.
//
// origin: UseAnnouncer @0x08079200 (moveuse.c)
func UseAnnouncer(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseAnnouncer: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagInformation) {
		return useFail(env, "UseAnnouncer: \xdcbergebenes Objekt liefert keine Informationen.\n")
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseAnnouncer: Kreatur %d existiert nicht.\n", int32(cr))
	}
	switch info := env.Type(obj).Attribute(item.AttrInformationType); info {
	case 1:
		year, cycle, day := env.Date()
		h, m := env.Time()
		env.SendMessage(p, talkInfo, fmt.Sprintf("It is the %dth day of the %dth cycle in the year %d. The time is %d:%.2d.",
			day, cycle, year, h, m))
	case 2:
		h, m := env.Time()
		env.SendMessage(p, talkInfo, fmt.Sprintf("The time is %d:%.2d.", h, m))
	case 3:
		text, n := "Received blessings:", 0
		for i, b := range blessings {
			if env.QuestValue(p, questBlessings+int32(i)) != 0 {
				text += b
				n++
			}
		}
		if n == 0 {
			text = "No blessings received."
		}
		env.SendMessage(p, talkInfo, text)
	case 4:
		env.SendEditText(p, obj)
	default:
		env.Error(fmt.Sprintf("UseAnnouncer: Ung\xfcltiger Informationstyp %d.\n", int32(info)))
	}
	return result.NoError
}
