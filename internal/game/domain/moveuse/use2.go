package moveuse

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Usar as portas, as armas e os objetos que se trocam (moveuse.c), e a
// escolha pelas regras de moveuse.dat (UseObject e UseObjects).

const (
	effectHit        = 3 // o efeito do golpe da arma
	rightOpenDoors   = 60
	maxWeaponType    = 3
	eventUse         = 0 // USE
	eventMultiUse    = 1 // MULTIUSE
	mapContainerType = 0 // o tipo do container de um campo
)

// openDoor troca a porta door pelo tipo t; uma porta que fecha (t UNPASS)
// limpa o campo antes.
func openDoor(fn string, door world.Object, t item.ObjectType, env UseEnv) result.Result {
	if t.ID() == 0 {
		return useFail(env, "%s: Zielt\xfcr f\xfcr T\xfcr %d nicht spezifiziert.\n", fn, env.Type(door).ID())
	}
	if t.HasFlag(item.FlagUnpass) {
		ClearField(door, world.None, env)
	}
	return env.Change(door, t, 0)
}

// UseKeyDoor abre ou fecha a porta door com a chave key (o número da chave
// é o da fechadura).
//
// origin: UseKeyDoor @0x08079620 (moveuse.c)
func UseKeyDoor(cr uint32, key, door world.Object, env UseEnv) result.Result {
	switch {
	case !env.Exists(key):
		return useFail(env, "UseKeyDoor: \xdcbergebenes Objekt Key existiert nicht.\n")
	case !env.Exists(door):
		return useFail(env, "UseKeyDoor: \xdcbergebenes Objekt Door existiert nicht.\n")
	case !env.Type(key).HasFlag(item.FlagKey):
		return useFail(env, "UseKeyDoor: \xdcbergebenes Objekt ist kein Schl\xfcssel.\n")
	case !env.Type(door).HasFlag(item.FlagKeyDoor):
		return result.NotUsable
	}
	hole := env.Attribute(door, item.InstanceKeyholeNumber)
	if hole == 0 || env.Attribute(key, item.InstanceKeyNumber) == 0 || hole != env.Attribute(key, item.InstanceKeyNumber) {
		return result.NoKeyMatch
	}
	t := env.Catalog().Type(int32(env.Type(door).Attribute(item.AttrKeyDoorTarget)))
	return openDoor("UseKeyDoor", door, t, env)
}

// UseNameDoor abre ou fecha a porta com nome de uma casa: o dono, quem tem
// o direito de abrir portas ou quem está na lista da porta.
//
// origin: UseNameDoor @0x08079870 (moveuse.c)
func UseNameDoor(cr uint32, door world.Object, env UseEnv) result.Result {
	switch {
	case !env.Exists(door):
		return useFail(env, "UseNameDoor: \xdcbergebenes Objekt Door existiert nicht.\n")
	case !env.Type(door).HasFlag(item.FlagNameDoor):
		return useFail(env, "UseNameDoor: \xdcbergebenes Objekt Door ist keine beschriftete T\xfcr.\n")
	case !env.Type(door).HasFlag(item.FlagText):
		return useFail(env, "UseNameDoor: \xdcbergebenes Objekt Door tr\xe4gt keinen Text.\n")
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "UseNameDoor: Spieler existiert nicht.\n")
	}
	x, y, z := env.Coordinates(door)
	house := env.HouseID(x, y, z)
	if house == 0 {
		return useFail(env, "UseNameDoor: Koordinate [%d,%d,%d] geh\xf6rt zu keinem Haus.\n", x, y, z)
	}
	if !env.IsOwner(house, p) && !env.CheckRight(p.ID, rightOpenDoors) && !env.MayOpenDoor(door, p) {
		return result.NotAccessible
	}
	t := env.Catalog().Type(int32(env.Type(door).Attribute(item.AttrNameDoorTarget)))
	return openDoor("UseNameDoor", door, t, env)
}

// passDoor abre a porta fechada door (num campo do mapa) e põe o jogador
// no campo dela, se may deixa; senão, ele recebe a descrição da porta.
func passDoor(fn, kind string, cr uint32, door world.Object, flag item.Flag, target item.TypeAttribute,
	may func(p *creature.Creature) bool, env UseEnv) result.Result {
	if !env.Exists(door) || !env.Type(door).HasFlag(flag) || env.Type(env.Container(door)).ID() != mapContainerType {
		return useFail(env, "%s: \xdcbergebenes Objekt Door ist keine %s.\n", fn, kind)
	}
	p := env.Player(cr)
	if p == nil {
		return useFail(env, "%s: Spieler existiert nicht.\n", fn)
	}
	if !env.Type(door).HasFlag(item.FlagUnpass) {
		return result.NotUsable
	}
	if !may(p) {
		info, ok := env.Info(door)
		if !ok {
			info = "(null)"
		}
		env.SendMessage(p, talkInfo, info+".")
		return result.NoError
	}
	open := env.Catalog().Type(int32(env.Type(door).Attribute(target)))
	if open.ID() == 0 || open.HasFlag(item.FlagUnpass) {
		return useFail(env, "%s: Zielt\xfcr f\xfcr T\xfcr %d nicht spezifiziert oder nicht passierbar.\n", fn,
			env.Type(door).ID())
	}
	if r := env.Change(door, open, 0); r != result.NoError {
		return r
	}
	return env.Move(0, p.Object, env.Container(door), -1, false, world.None)
}

// UseLevelDoor abre a porta de nível para quem tem o nível da porta.
//
// origin: UseLevelDoor @0x08079b10 (moveuse.c)
func UseLevelDoor(cr uint32, door world.Object, env UseEnv) result.Result {
	return passDoor("UseLevelDoor", "Level-T\xfcr", cr, door, item.FlagLevelDoor, item.AttrLevelDoorTarget,
		func(p *creature.Creature) bool {
			return env.SkillGet(p, skillLevel) >= int32(env.Attribute(door, item.InstanceDoorLevel))
		}, env)
}

// UseQuestDoor abre a porta de missão para quem tem o valor da missão.
//
// origin: UseQuestDoor @0x08079db0 (moveuse.c)
func UseQuestDoor(cr uint32, door world.Object, env UseEnv) result.Result {
	return passDoor("UseQuestDoor", "Quest-T\xfcr", cr, door, item.FlagQuestDoor, item.AttrQuestDoorTarget,
		func(p *creature.Creature) bool {
			v := env.QuestValue(p, int32(env.Attribute(door, item.InstanceDoorQuestNumber)))
			return v == int32(env.Attribute(door, item.InstanceDoorQuestValue))
		}, env)
}

// UseWeapon golpeia o objeto destrutível target (num campo do mapa) com a
// arma weapon: o efeito sempre, e um terço das vezes ele vira o tipo
// destruído (um container destruído esvazia antes, até a capacidade do
// novo tipo).
//
// origin: UseWeapon @0x0807a060 (moveuse.c)
func UseWeapon(cr uint32, weapon, target world.Object, env UseEnv) result.Result {
	if !env.Exists(weapon) || !env.Type(weapon).HasFlag(item.FlagWeapon) {
		return useFail(env, "UseWeapon: \xdcbergebene Waffe existiert nicht oder ist keine Waffe.\n")
	}
	if k := int32(env.Type(weapon).Attribute(item.AttrWeaponType)); k < 1 || k > maxWeaponType {
		return useFail(env, "UseWeapon: \xdcbergebene Waffe existiert nicht oder ist keine Waffe.\n")
	}
	if !env.Exists(target) || !env.Type(target).HasFlag(item.FlagDestroy) {
		return useFail(env, "UseWeapon: \xdcbergebenes Ziel existiert nicht oder ist nicht zerst\xf6rbar.\n")
	}
	if env.Player(cr) == nil {
		return useFail(env, "UseWeapon: Spieler %d existiert nicht.\n", int32(cr))
	}
	if env.Type(env.Container(target)).ID() != mapContainerType {
		return result.NotAccessible
	}
	env.GraphicalEffect(target, effectHit)
	if env.Random(1, 3) != 1 {
		return result.NoError
	}
	t := env.Catalog().Type(int32(env.Type(target).Attribute(item.AttrDestroyTarget)))
	if env.Type(target).HasFlag(item.FlagContainer) {
		remaining := int32(0)
		if t.ID() != 0 && t.HasFlag(item.FlagContainer) {
			remaining = int32(t.Attribute(item.AttrCapacity))
		}
		if r := env.Empty(target, remaining); r != result.NoError {
			return r
		}
	}
	return env.Change(target, t, 0)
}

// UseChangeObject troca obj pelo tipo de CHANGETARGET. Se o novo tipo
// bloqueia a passagem, o campo é limpo antes; se não deixa pôr coisas em
// cima (UNLAY), o que está em cima vai para o primeiro campo vizinho (leste,
// sul, oeste, norte) com chão onde se pode pôr.
//
// origin: UseChangeObject @0x0807a2f0 (moveuse.c)
func UseChangeObject(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) || !env.Type(obj).HasFlag(item.FlagChangeUse) {
		return useFail(env, "UseChangeObject: Objekt existiert nicht oder ist kein CHANGEUSE-Objekt.\n")
	}
	if env.Player(cr) == nil {
		return useFail(env, "UseChangeObject: Spieler %d existiert nicht.\n", int32(cr))
	}
	t := env.Catalog().Type(int32(env.Type(obj).Attribute(item.AttrChangeTarget)))
	becomes := func(f item.Flag) bool { return !env.Type(obj).HasFlag(f) && t.ID() != 0 && t.HasFlag(f) }
	switch {
	case becomes(item.FlagUnpass):
		ClearField(obj, obj, env)
	case becomes(item.FlagUnlay):
		x, y, z := env.Coordinates(obj)
		for _, d := range [][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if env.CoordinateFlag(nx, ny, z, item.FlagBank) && !env.CoordinateFlag(nx, ny, z, item.FlagUnlay) {
				MoveAllObjects(env.Next(obj), env.MapContainer(nx, ny, z), world.None, true, env)
				break
			}
		}
	}
	return env.Change(obj, t, 0)
}

// userObject é o objeto da criatura cr (NONE sem ela).
func userObject(cr uint32, env UseEnv) world.Object {
	if cr == 0 {
		return world.None
	}
	if c := env.CreatureByID(cr); c != nil {
		return c.Object
	}
	return world.None
}

// UseObject usa obj pelas regras de USE de moveuse.dat; sem regra que
// valha, NOTUSABLE.
//
// origin: UseObject @0x0807a870 (moveuse.c)
func UseObject(cr uint32, obj world.Object, env UseEnv) result.Result {
	if !env.Exists(obj) {
		return useFail(env, "UseObjects: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagUseEvent) {
		return useFail(env, "UseObjects: \xdcbergebenes Objekt ist nicht benutzbar.\n")
	}
	if !env.HandleEvent(eventUse, userObject(cr, env), obj, world.None) {
		return result.NotUsable
	}
	return result.NoError
}

// UseObjects usa obj1 em obj2 pelas regras de MULTIUSE de moveuse.dat.
//
// origin: UseObjects @0x0807a9a0 (moveuse.c)
func UseObjects(cr uint32, obj1, obj2 world.Object, env UseEnv) result.Result {
	switch {
	case !env.Exists(obj1):
		return useFail(env, "UseObjects: \xdcbergebenes Objekt Obj1 existiert nicht.\n")
	case !env.Exists(obj2):
		return useFail(env, "UseObjects: \xdcbergebenes Objekt Obj2 existiert nicht.\n")
	case !env.Type(obj1).HasFlag(item.FlagUseEvent):
		return useFail(env, "UseObjects: \xdcbergebenes Objekt Obj1 ist nicht benutzbar.\n")
	}
	if !env.HandleEvent(eventMultiUse, userObject(cr, env), obj1, obj2) {
		return result.NotUsable
	}
	return result.NoError
}
