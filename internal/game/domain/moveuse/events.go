package moveuse

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// Os eventos de movimento (moveuse.c): um objeto que se move, que sai de um
// campo ou que chega a um campo dispara as regras de MOVEMENT, SEPARATION e
// COLLISION, os teletransportes e as portas que fecham atrás de quem sai.
// Cada um devolve o RESULT que o original lança: DESTROYED se o objeto
// sumiu numa regra.

// MoveEnv é o mundo dos eventos de movimento.
type MoveEnv interface {
	ObjectEnv
	Catalog() *item.Catalog
	FirstContainerObject(con world.Object) world.Object
	HandleEvent(event int, user, obj1, obj2 world.Object) bool
	GraphicalEffectAt(x, y, z, effect int32) // GraphicalEffect(int, int, int, int)
}

func moveFail(env MoveEnv, text string) result.Result {
	env.Error(text)
	return result.Error
}

// forOthers chama f com cada objeto de con menos obj, até f devolver um
// RESULT ou acabar a lista. O próximo é lido antes de f (pulando obj), e um
// objeto que deixou de existir encerra a lista.
func forOthers(con, obj world.Object, env MoveEnv, f func(cur world.Object) (result.Result, bool)) (result.Result, bool) {
	for cur := env.FirstContainerObject(con); cur != world.None && env.Exists(cur); {
		next := env.Next(cur)
		if cur == obj {
			cur = next
			continue
		}
		if next == obj {
			next = env.Next(next)
		}
		if r, done := f(cur); done {
			return r, true
		}
		cur = next
	}
	return result.NoError, false
}

// MovementEvent dispara as regras de MOVEMENT de obj, que foi de start
// para dest.
//
// origin: MovementEvent @0x0807aaf0 (moveuse.c)
func MovementEvent(obj, start, dest world.Object, env MoveEnv) result.Result {
	holds := func(o world.Object) bool {
		t := env.Type(o)
		return t.HasFlag(item.FlagContainer) || t.HasFlag(item.FlagChest)
	}
	switch {
	case !env.Exists(obj):
		return moveFail(env, "MovementEvent: \xdcbergebenes Objekt existiert nicht.\n")
	case !env.Exists(start) || !holds(start):
		return moveFail(env, "MovementEvent: \"Start\" ist kein Container.\n")
	case !env.Exists(dest) || !holds(dest):
		return moveFail(env, "MovementEvent: \"Dest\" ist kein Container.\n")
	}
	if !env.Type(obj).HasFlag(item.FlagMovementEvent) {
		return result.NoError
	}
	env.HandleEvent(EventMovement, world.None, obj, world.None)
	if !env.Exists(obj) {
		return result.Destroyed
	}
	return result.NoError
}

// SeparationEvent dispara as regras de SEPARATION quando obj sai do campo
// start: as de obj com cada objeto do campo e as de cada objeto com obj. A
// criatura que sai de uma porta de nível ou de missão a fecha (e mais
// nada).
//
// origin: SeparationEvent @0x0807ace0 (moveuse.c)
func SeparationEvent(obj, start world.Object, env MoveEnv) result.Result {
	if !env.Exists(obj) {
		return moveFail(env, "SeparationEvent: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Exists(start) {
		return moveFail(env, "SeparationEvent: \xdcbergebener Container existiert nicht.\n")
	}
	if env.Type(start).ID() != mapContainerType {
		return result.NoError
	}
	if env.Type(obj).HasFlag(item.FlagSeparationEvent) {
		if r, done := forOthers(start, obj, env, func(cur world.Object) (result.Result, bool) {
			env.HandleEvent(EventSeparation, world.None, obj, cur)
			return result.Destroyed, !env.Exists(obj)
		}); done {
			return r
		}
	}
	r, _ := forOthers(start, obj, env, func(cur world.Object) (result.Result, bool) {
		if t := env.Type(cur); env.Type(obj).IsCreature() && (t.HasFlag(item.FlagLevelDoor) || t.HasFlag(item.FlagQuestDoor)) {
			target := item.AttrQuestDoorTarget
			if t.HasFlag(item.FlagLevelDoor) {
				target = item.AttrLevelDoorTarget
			}
			closed := env.Catalog().Type(int32(t.Attribute(target)))
			if closed.ID() == 0 || !closed.HasFlag(item.FlagUnpass) {
				env.Error(fmt.Sprintf("SeparationEvent: Zielt\xfcr f\xfcr T\xfcr %d nicht spezifiziert oder passierbar.\n", t.ID()))
				return result.Error, true
			}
			ClearField(cur, obj, env)
			return env.Change(cur, closed, 0), true
		}
		if env.Type(cur).HasFlag(item.FlagSeparationEvent) {
			env.HandleEvent(EventSeparation, world.None, cur, obj)
		}
		return result.Destroyed, !env.Exists(obj)
	})
	return r
}

// teleport é o destino e o efeito do teletransporte o.
func teleport(o world.Object, env MoveEnv) (x, y, z, effect int32) {
	t := env.Type(o)
	if t.HasFlag(item.FlagTeleportAbsolute) {
		x, y, z = kernel.UnpackAbsoluteCoordinate(env.Attribute(o, item.InstanceAbsTeleportDestination))
		return x, y, z, int32(t.Attribute(item.AttrAbsTeleportEffect))
	}
	x, y, z = env.Coordinates(o)
	dx, dy, dz := kernel.UnpackRelativeCoordinate(t.Attribute(item.AttrRelTeleportDisplacement))
	return x + dx, y + dy, z + dz, int32(t.Attribute(item.AttrRelTeleportEffect))
}

func isTeleport(t item.ObjectType) bool {
	return t.HasFlag(item.FlagTeleportAbsolute) || t.HasFlag(item.FlagTeleportRelative)
}

// CollisionEvent dispara o que acontece quando obj chega ao campo dest: um
// teletransporte posto leva o que já estava lá; senão, as regras de
// COLLISION de obj com cada objeto e de cada objeto com obj, e os
// teletransportes do campo levam obj.
//
// QUIRK: depois de um teletransporte levar obj, o laço segue pelos outros
// objetos do campo antigo.
//
// origin: CollisionEvent @0x0807b180 (moveuse.c)
func CollisionEvent(obj, dest world.Object, env MoveEnv) result.Result {
	if !env.Exists(obj) {
		return moveFail(env, "CollisionEvent: \xdcbergebenes Objekt existiert nicht.\n")
	}
	if !env.Exists(dest) {
		return moveFail(env, "CollisionEvent: \xdcbergebener Container existiert nicht.\n")
	}
	if env.Type(dest).ID() != mapContainerType {
		return result.NoError
	}
	if isTeleport(env.Type(obj)) {
		x, y, z, effect := teleport(obj, env)
		MoveAllObjects(env.Next(obj), env.MapContainer(x, y, z), world.None, true, env)
		env.GraphicalEffectAt(x, y, z, effect)
		if !env.Exists(obj) {
			return result.Destroyed
		}
		return result.NoError
	}
	if env.Type(obj).HasFlag(item.FlagCollisionEvent) {
		if r, done := forOthers(dest, obj, env, func(cur world.Object) (result.Result, bool) {
			env.HandleEvent(EventCollision, world.None, obj, cur)
			return result.Destroyed, !env.Exists(obj)
		}); done {
			return r
		}
	}
	r, _ := forOthers(dest, obj, env, func(cur world.Object) (result.Result, bool) {
		if isTeleport(env.Type(cur)) {
			x, y, z, effect := teleport(cur, env)
			if r := MoveOneObject(obj, env.MapContainer(x, y, z), env); r != result.NoError {
				return r, true
			}
			env.GraphicalEffectAt(x, y, z, effect)
		} else if env.Type(cur).HasFlag(item.FlagCollisionEvent) {
			env.HandleEvent(EventCollision, world.None, cur, obj)
		}
		return result.Destroyed, !env.Exists(obj)
	})
	return r
}
