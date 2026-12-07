package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Os usos dos objetos (moveuse.c) que o Use do operate.c chama pelo tipo
// do objeto (R7b).

// useEnv é o mundo dos usos (moveuse.UseEnv).
type useEnv struct{ r *Realm }

func (e opUses) UseContainer(cr uint32, obj world.Object, window uint8) result.Result {
	return moveuse.UseContainer(cr, obj, window, useEnv(e)) // origin: UseContainer (moveuse.c)
}
func (e opUses) UseChest(cr uint32, obj world.Object) result.Result {
	return moveuse.UseChest(cr, obj, useEnv(e)) // origin: UseChest (moveuse.c)
}
func (e opUses) UseLiquidContainer(cr uint32, obj, dest world.Object) result.Result {
	return moveuse.UseLiquidContainer(cr, obj, dest, useEnv(e)) // origin: UseLiquidContainer (moveuse.c)
}
func (e opUses) UseFood(cr uint32, obj world.Object) result.Result {
	return moveuse.UseFood(cr, obj, useEnv(e)) // origin: UseFood (moveuse.c)
}
func (e opUses) UseTextObject(cr uint32, obj world.Object) result.Result {
	return moveuse.UseTextObject(cr, obj, useEnv(e)) // origin: UseTextObject (moveuse.c)
}
func (e opUses) UseAnnouncer(cr uint32, obj world.Object) result.Result {
	return moveuse.UseAnnouncer(cr, obj, useEnv(e)) // origin: UseAnnouncer (moveuse.c)
}
func (e opUses) UseMagicItem(cr uint32, obj, dest world.Object) result.Result {
	return e.r.Magic.UseMagicItem(cr, obj, dest, e.r.Races, magicEnv(e)) // origin: UseMagicItem (magic.c)
}
func (e opUses) UseKeyDoor(cr uint32, obj, dest world.Object) result.Result {
	return moveuse.UseKeyDoor(cr, obj, dest, useEnv(e)) // origin: UseKeyDoor (moveuse.c)
}
func (e opUses) UseNameDoor(cr uint32, obj world.Object) result.Result {
	return moveuse.UseNameDoor(cr, obj, useEnv(e)) // origin: UseNameDoor (moveuse.c)
}
func (e opUses) UseLevelDoor(cr uint32, obj world.Object) result.Result {
	return moveuse.UseLevelDoor(cr, obj, useEnv(e)) // origin: UseLevelDoor (moveuse.c)
}
func (e opUses) UseQuestDoor(cr uint32, obj world.Object) result.Result {
	return moveuse.UseQuestDoor(cr, obj, useEnv(e)) // origin: UseQuestDoor (moveuse.c)
}
func (e opUses) UseWeapon(cr uint32, obj, dest world.Object) result.Result {
	return moveuse.UseWeapon(cr, obj, dest, useEnv(e)) // origin: UseWeapon (moveuse.c)
}
func (e opUses) UseChangeObject(cr uint32, obj world.Object) result.Result {
	return moveuse.UseChangeObject(cr, obj, useEnv(e)) // origin: UseChangeObject (moveuse.c)
}
func (e opUses) UseObject(cr uint32, obj world.Object) result.Result {
	return moveuse.UseObject(cr, obj, useEnv(e)) // origin: UseObject (moveuse.c)
}

// cwUseObjects é o UseObjects (moveuse.c): o evento de usar um com o
// outro.
func (r *Realm) cwUseObjects(cr uint32, obj, dest world.Object) result.Result {
	return moveuse.UseObjects(cr, obj, dest, useEnv{r}) // origin: UseObjects (moveuse.c)
}

// eventEnv é o mundo das regras do moveuse.dat (moveuse.EventEnv).
type eventEnv struct{ r *Realm }

// cwHandleEvent é o HandleEvent (moveuse.c): as regras do evento.
func (r *Realm) cwHandleEvent(event int, user, obj1, obj2 world.Object) bool {
	return r.MoveUse.HandleEvent(event, user, obj1, obj2, eventEnv{r}) // origin: HandleEvent (moveuse.c)
}
