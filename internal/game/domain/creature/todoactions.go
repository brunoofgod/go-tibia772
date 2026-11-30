package creature

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As ações com objetos na fila (cract.c): mover, trocar, usar e girar.
// Cada uma acha o objeto, anda até ele se está longe, espera um pouco e
// põe a ação na fila.

// ActionEnv é o que as ações pedem, além do caminho: os objetos do
// cliente e a distância até eles (info.c).
type ActionEnv interface {
	GoEnv
	GetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object
	ObjectInRange(id uint32, obj world.Object, rng int32) bool
	ObjectCoordinates(obj world.Object) (x, y, z int32)
}

const (
	inventoryX       = 0xffff // x do cliente para o corpo e as janelas
	actionWait       = 100    // a espera antes de mover, usar e girar
	creatureMoveWait = 1000   // e antes de empurrar uma criatura
	actionRange      = 1
)

// typeCreature é o tipo 99 dos objetos de criatura.
const typeCreature = 99

// goNear anda até o objeto (com o código do cliente x/y/z) se ele está
// fora de alcance; no corpo, não. Outro andar lança UPSTAIRS/DOWNSTAIRS.
func (r *Registry) goNear(c *Creature, obj world.Object, x, y, z int32, env ActionEnv) result.Result {
	if x == inventoryX {
		return result.NoError
	}
	switch {
	case z > c.Position.Z:
		return result.Downstairs
	case z < c.Position.Z:
		return result.Upstairs
	}
	if !env.ObjectInRange(c.ID, obj, actionRange) {
		return r.ToDoGo(c, x, y, z, false, flightGoMax, env)
	}
	return result.NoError
}

// goNearObject anda até o objeto, se está fora de alcance.
func (r *Registry) goNearObject(c *Creature, obj world.Object, env ActionEnv) result.Result {
	if env.ObjectInRange(c.ID, obj, actionRange) {
		return result.NoError
	}
	x, y, z := env.ObjectCoordinates(obj)
	return r.ToDoGo(c, x, y, z, false, flightGoMax, env)
}

// ToDoMove põe a ação de mover o objeto do código do cliente para
// dx/dy/dz (count unidades). Uma criatura só vai para um chão, e se
// espera o próximo passo dela mais 1 s; os outros objetos, 100 ms.
// origin: TCreature::ToDoMove(int, int, int, ObjectType, unsigned char, int, int, int, unsigned char) @0x080c2970 (cract.c)
func (r *Registry) ToDoMove(c *Creature, x, y, z int32, t item.ObjectType, rnum uint8, dx, dy, dz int32, count uint8, env ActionEnv) result.Result {
	st := r.Store
	obj := env.GetObject(c.ID, x, y, z, int32(rnum), t)
	if !st.Exists(obj) {
		return result.NotAccessible
	}
	if res := r.goNear(c, obj, x, y, z, env); res != result.NoError {
		return res
	}
	wait := int32(actionWait)
	if st.Type(obj).ID() == typeCreature {
		ground := st.FirstObject(dx, dy, dz)
		if !st.Exists(ground) || !st.Type(ground).HasFlag(item.FlagBank) {
			return result.NotAccessible
		}
		st.Type(ground).Attribute(item.AttrWaypoints) // lido e jogado fora
		m := r.GetByObject(obj)
		if m == nil {
			r.errorf("TCreature::ToDoMove: Kreatur existiert nicht.\n")
			return result.Error
		}
		wait = creatureMoveWait
		if ms := env.Milliseconds(); m.EarliestWalkTime > ms {
			wait += int32(m.EarliestWalkTime - ms)
		}
	}
	r.ToDoWait(c, wait, env)
	r.ToDoAdd(c, ToDoEntry{Code: TDMove, Data: [5]uint32{uint32(obj), uint32(dx), uint32(dy), uint32(dz), uint32(count)}}, env)
	return result.NoError
}

// ToDoMoveObject é ToDoMove com o objeto já achado: anda até ele pelas
// coordenadas, e a espera de uma criatura é sempre 1 s.
// origin: TCreature::ToDoMove(Object, int, int, int, unsigned char) @0x080c2cb0 (cract.c)
func (r *Registry) ToDoMoveObject(c *Creature, obj world.Object, dx, dy, dz int32, count uint8, env ActionEnv) result.Result {
	st := r.Store
	if !st.Exists(obj) {
		return result.NotAccessible
	}
	if res := r.goNearObject(c, obj, env); res != result.NoError {
		return res
	}
	wait := int32(actionWait)
	if st.Type(obj).ID() == typeCreature {
		wait = creatureMoveWait
	}
	r.ToDoWait(c, wait, env)
	r.ToDoAdd(c, ToDoEntry{Code: TDMove, Data: [5]uint32{uint32(obj), uint32(dx), uint32(dy), uint32(dz), uint32(count)}}, env)
	return result.NoError
}

// ToDoTrade põe a oferta do objeto a partner: o objeto se move (sem
// UNMOVE, com TAKE, não é criatura) e o parceiro é um jogador.
// origin: TCreature::ToDoTrade @0x080c2e80 (cract.c)
func (r *Registry) ToDoTrade(c *Creature, x, y, z int32, t item.ObjectType, rnum uint8, partner uint32, env ActionEnv) result.Result {
	st := r.Store
	obj := env.GetObject(c.ID, x, y, z, int32(rnum), t)
	switch {
	case !st.Exists(obj):
		return result.NotAccessible
	case st.Type(obj).HasFlag(item.FlagUnmove):
		return result.NotMovable
	case !st.Type(obj).HasFlag(item.FlagTake):
		return result.NotTakable
	case st.Type(obj).ID() == typeCreature:
		r.errorf("TCreature::ToDoTrade: Objekt ist eine Kreatur.\n")
		return result.Error
	case partner == 0:
		r.errorf("TCreature::ToDoTrade: Handelspartner ist Null.\n")
		return result.Error
	}
	p := r.Get(partner)
	if p == nil {
		return result.PlayerNotOnline
	}
	if p.Type != TypePlayer {
		r.errorf("TCreature::ToDoTrade: Handelspartner von %s ist kein Spieler.\n", c.Name)
		return result.Error
	}
	if res := r.goNear(c, obj, x, y, z, env); res != result.NoError {
		return res
	}
	r.ToDoAdd(c, ToDoEntry{Code: TDTrade, Data: [5]uint32{uint32(obj), partner}}, env)
	return result.NoError
}

// ToDoUse põe o uso do objeto (com count 2, sobre o segundo; senão o
// segundo fica NONE). A ação guarda o byte extra do cliente.
// origin: TCreature::ToDoUse(unsigned char, int, int, int, ObjectType, unsigned char, unsigned char, int, int, int, ObjectType, unsigned char) @0x080c31a0 (cract.c)
func (r *Registry) ToDoUse(c *Creature, count uint8, x, y, z int32, t item.ObjectType, rnum, extra uint8,
	x2, y2, z2 int32, t2 item.ObjectType, rnum2 uint8, env ActionEnv) result.Result {
	st := r.Store
	obj := env.GetObject(c.ID, x, y, z, int32(rnum), t)
	if !st.Exists(obj) {
		return result.NotAccessible
	}
	obj2 := world.None
	if count > 1 {
		obj2 = env.GetObject(c.ID, x2, y2, z2, int32(rnum2), t2)
		if !st.Exists(obj2) {
			return result.NotAccessible
		}
	}
	if res := r.goNear(c, obj, x, y, z, env); res != result.NoError {
		return res
	}
	r.ToDoWait(c, actionWait, env)
	r.ToDoAdd(c, ToDoEntry{Code: TDUse, Data: [5]uint32{uint32(obj), uint32(obj2), uint32(extra)}}, env)
	return result.NoError
}

// ToDoUseObjects é ToDoUse com os objetos já achados; aqui a ação guarda
// count.
// origin: TCreature::ToDoUse(unsigned char, Object, Object) @0x080c3490 (cract.c)
func (r *Registry) ToDoUseObjects(c *Creature, count uint8, obj, obj2 world.Object, env ActionEnv) result.Result {
	st := r.Store
	if !st.Exists(obj) {
		return result.NotAccessible
	}
	if count > 1 {
		if !st.Exists(obj2) {
			return result.NotAccessible
		}
	} else {
		obj2 = world.None
	}
	if res := r.goNearObject(c, obj, env); res != result.NoError {
		return res
	}
	r.ToDoWait(c, actionWait, env)
	r.ToDoAdd(c, ToDoEntry{Code: TDUse, Data: [5]uint32{uint32(obj), uint32(obj2), uint32(count)}}, env)
	return result.NoError
}

// ToDoTurn põe o giro do objeto.
// origin: TCreature::ToDoTurn @0x080c3660 (cract.c)
func (r *Registry) ToDoTurn(c *Creature, x, y, z int32, t item.ObjectType, rnum uint8, env ActionEnv) result.Result {
	obj := env.GetObject(c.ID, x, y, z, int32(rnum), t)
	if !r.Store.Exists(obj) {
		return result.NotAccessible
	}
	if res := r.goNear(c, obj, x, y, z, env); res != result.NoError {
		return res
	}
	r.ToDoWait(c, actionWait, env)
	r.ToDoAdd(c, ToDoEntry{Code: TDTurn, Data: [5]uint32{uint32(obj)}}, env)
	return result.NoError
}
