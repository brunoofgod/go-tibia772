package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Mover e trocar (cract.c): a ação de mover um objeto para o mapa ou para
// o inventário (o corpo e os containers abertos), e a oferta de troca.

const (
	moveAttackDelay   = 2000 // empurrar uma criatura atrasa o ataque
	maxStack          = 100  // a pilha mais alta de um objeto cumulativo
	firstBodyPosition = 1
	lastBodyPosition  = 10
	bodyLeftHand      = 5
	bodyRightHand     = 6
	bodyAmmo          = 10
	lastBodyCode      = 63 // os códigos 11 a 63 são inválidos
	lastContainerCode = 79 // 64 a 79: os containers abertos
	maxContainerSlot  = 253
	containerUp       = 254 // o container de cima
	maxTradeObjects   = 100
	tradeDistance     = 2
	tradeMessageMode  = 0x16
)

// Move move obj (count unidades) para x/y/z: o próprio corpo é um passo;
// uma criatura atrasa o ataque. No mapa, um objeto de pendurar num
// gancho longe põe na fila pegar, andar e pendurar. No inventário
// (x = 0xffff), y é a posição do corpo (0: a primeira que aceita) ou o
// container aberto (z: a posição nele, 254 o de cima, 255 nenhuma).
// origin: TCreature::Move @0x080bf7b0 (cract.c)
func (r *Registry) Move(c *Creature, obj world.Object, x, y, z int32, count uint8, env ExecEnv) result.Result {
	st := r.Store
	if !st.Exists(obj) {
		return result.NotAccessible
	}
	if obj == c.Object {
		return r.Go(c, x, y, z, env)
	}
	if st.Type(obj).ID() == typeCreature {
		r.DelayAttack(c, moveAttackDelay, env)
	}
	if st.Type(obj).HasFlag(item.FlagCumulative) {
		if amount := st.Attribute(obj, item.InstanceAmount); uint32(count) > amount {
			count = uint8(amount)
		}
	}
	if x != inventoryX {
		return r.moveToMap(c, obj, x, y, z, count, env)
	}
	return r.moveToInventory(c, obj, y, z, count, env)
}

// moveToMap é Move para um campo do mapa.
func (r *Registry) moveToMap(c *Creature, obj world.Object, x, y, z int32, count uint8, env ExecEnv) result.Result {
	st := r.Store
	con := env.MapContainerAt(x, y, z)
	if !st.Exists(con) {
		return result.Error
	}
	if st.Type(obj).HasFlag(item.FlagHang) &&
		(env.CoordinateFlag(x, y, z, item.FlagHookSouth) || env.CoordinateFlag(x, y, z, item.FlagHookEast)) &&
		!env.ObjectInRange(c.ID, con, actionRange) {
		if r.ToDoClear(c, env) && c.Type == TypePlayer {
			env.SendSnapback(c)
		}
		if env.ObjectCreatureID(obj) != c.ID {
			if res := r.ToDoMoveObject(c, obj, inventoryX, 0, 0, 1, env); res != result.NoError {
				return res
			}
		}
		if res := r.ToDoGo(c, x, y, z, false, flightGoMax, env); res != result.NoError {
			return res
		}
		// QUIRK: pendura uma unidade só, não count.
		if res := r.ToDoMoveObject(c, obj, x, y, z, 1, env); res != result.NoError {
			return res
		}
		r.ToDoStart(c, env)
		return result.NoError
	}
	return env.Move(c.ID, obj, con, int32(count), false, world.None)
}

// moveToInventory é Move para o corpo ou um container aberto.
func (r *Registry) moveToInventory(c *Creature, obj world.Object, pos, z int32, count uint8, env ExecEnv) result.Result {
	st := r.Store
	if pos == 0 {
		pos = r.freeBodyPosition(c, obj, env)
		if pos == 0 {
			return result.NoRoom
		}
	}
	if pos <= 0 || pos > lastBodyPosition && pos <= lastBodyCode || pos > lastContainerCode {
		r.errorf("TCreature::Move: Ung\xfcltiger Containercode %d.\n", pos)
		return result.Error
	}
	con := env.BodyContainer(c.ID, pos)
	dest := world.None
	if pos <= lastBodyCode {
		dest = env.BodyObject(c.ID, pos)
	} else {
		if z <= maxContainerSlot {
			dest = env.GetObject(c.ID, inventoryX, pos, z, z, item.ObjectType{})
		}
		if z == containerUp {
			dest = world.None
			if con == world.None {
				return result.NotAccessible
			}
			con = st.Container(con)
		}
	}
	if dest != world.None && st.Type(dest).HasFlag(item.FlagContainer) {
		con, dest = dest, world.None
	}
	if dest != world.None && st.Type(obj).HasFlag(item.FlagCumulative) && st.Type(obj).ID() == st.Type(dest).ID() {
		// junta à pilha até 100; o resto vai para o container
		n := int32(count)
		if amount := st.Attribute(dest, item.InstanceAmount); amount+uint32(n) > maxStack {
			n = maxStack - int32(amount)
		}
		if n > 0 {
			res := env.Merge(c.ID, obj, dest, n, world.None)
			switch {
			case res == result.NoError:
				count -= uint8(n)
				if count == 0 {
					return result.NoError
				}
			case res == result.TooHeavy:
				return res
			}
		}
		dest = world.None
	}
	if con == world.None {
		return result.OutOfRange
	}
	res := env.Move(c.ID, obj, con, int32(count), false, dest)
	if res == result.NoError {
		return res
	}
	// O que ocupa a posição do corpo vai para onde obj estava, e obj entra.
	if pos <= lastBodyCode && dest != world.None && (res == result.NoRoom || res == result.HandsNotFree ||
		res == result.HandBlocked || res == result.OneWeaponOnly) {
		if res := env.Move(c.ID, dest, st.Container(obj), -1, false, world.None); res != result.NoError {
			return res
		}
		return env.Move(c.ID, obj, con, int32(count), false, dest)
	}
	return res
}

// freeBodyPosition é a posição do corpo para Move sem posição: a primeira
// que aceita obj (as mãos e a munição só se nada depois aceita); senão a
// última com um container que aceita; senão 0.
func (r *Registry) freeBodyPosition(c *Creature, obj world.Object, env ExecEnv) int32 {
	pos := int32(0)
	for p := int32(firstBodyPosition); p <= lastBodyPosition; p++ {
		if env.CheckInventoryDestination(obj, env.BodyContainer(c.ID, p), false) != result.NoError {
			continue
		}
		pos = p
		if p != bodyLeftHand && p != bodyRightHand && p != bodyAmmo {
			return pos
		}
	}
	if pos != 0 {
		return pos
	}
	for p := int32(firstBodyPosition); p <= lastBodyPosition; p++ {
		b := env.BodyObject(c.ID, p)
		if b != world.None && r.Store.Type(b).HasFlag(item.FlagContainer) &&
			env.CheckContainerDestination(obj, b) == result.NoError {
			pos = p
		}
	}
	return pos
}

// Trade oferece obj ao jogador partner: só jogadores; o objeto acessível,
// até 100 objetos dentro; o parceiro a até 2 campos, à vista, e sem outra
// troca. Um objeto não pode estar dentro do outro. Sem a oferta do
// parceiro, ele recebe o convite; com ela, as duas ofertas são mostradas.
// origin: TCreature::Trade @0x080c0200 (cract.c)
func (r *Registry) Trade(c *Creature, obj world.Object, partner uint32, env ExecEnv) result.Result {
	if c.Type != TypePlayer {
		r.errorf("TCreature::Trade: Nur Spieler k\xf6nnen handeln.\n")
		return result.Error
	}
	st := r.Store
	if !st.Exists(obj) || !env.ObjectAccessible(c.ID, obj, actionRange) {
		return result.NotAccessible
	}
	if partner == c.ID {
		return result.CrossReference
	}
	p := env.GetPlayer(partner)
	if p == nil || p.Type != TypePlayer {
		return result.PlayerNotOnline
	}
	if mine, _ := env.PlayerTrade(c); mine != world.None {
		return result.AlreadyTrading
	}
	if env.CountObjects(obj) > maxTradeObjects {
		return result.TooManyObjects
	}
	if env.ObjectDistance(c.Object, p.Object) > tradeDistance {
		return result.OutOfRange
	}
	if !env.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, p.Position.X, p.Position.Y, p.Position.Z, 0) {
		return result.CannotThrow
	}
	theirs, theirPartner := env.PlayerTrade(p)
	if theirs != world.None && theirPartner != c.ID {
		return result.PartnerTrading
	}
	if theirs != world.None {
		for o := theirs; st.Type(o).ID() != 0; o = st.Container(o) {
			if o == obj {
				return result.NotAccessible
			}
		}
		for o := obj; st.Type(o).ID() != 0; o = st.Container(o) {
			if o == theirs {
				return result.NotAccessible
			}
		}
	}
	env.SetPlayerTrade(c, obj, partner)
	if theirs == world.None {
		env.SendMessage(p, tradeMessageMode, fmt.Sprintf("%s wants to trade with you.", c.Name))
		env.SendTradeOffer(c, c.Name, true, obj)
		return result.NoError
	}
	env.SendTradeOffer(p, c.Name, false, obj)
	env.SendTradeOffer(c, c.Name, true, obj)
	env.SendTradeOffer(c, p.Name, false, theirs)
	return result.NoError
}
