package spell

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// As magias de mudar (magic.c): a ilusão de criatura e de objeto, mudar os
// dados de um objeto (administradores), encantar um objeto, convencer e
// desafiar monstros.

// ChangeEnv é o que as magias de mudar pedem: as de curar, o nome de um
// objeto (info.c) e os monstros (crnonpl.c).
type ChangeEnv interface {
	HealEnv
	ObjectName(obj world.Object) string // GetName
	ConvinceMonster(actor, target *creature.Creature) result.Result
	ChallengeMonster(actor, target *creature.Creature) result.Result
}

const (
	bodyRightHand    = 5
	bodyLeftHand     = 6
	maxChangeAmount  = 100
	maxChangeCharges = 99
	effectConvinced  = 10
)

// setIllusion veste c com outfit por duration (se ela não está já numa
// ilusão).
func setIllusion(c *creature.Creature, outfit creature.Outfit, duration int32) {
	c.Outfit = outfit
	c.Skills.SetTimer(nrIllusion, 1, duration, duration, -1)
}

// CreatureIllusion veste o ator com a roupa da raça de nome name (a
// primeira; nenhuma, CREATURENOTEXISTING; uma sem ilusão, NOTACCESSIBLE),
// se ele não está já numa ilusão.
// origin: CreatureIllusion @0x08085c30 (magic.c)
func (m *Magic) CreatureIllusion(actor *creature.Creature, mana, soul int32, name *string, duration int32, races *creature.Races,
	env ChangeEnv) result.Result {
	if actor == nil {
		m.errorf("CreatureIllusion: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("CreatureIllusion: Ung\xfcltiger Rassenname \xfcbergeben.\n")
		return result.Error
	}
	race := int32(0)
	for r := int32(1); r <= maxRaceNr; r++ {
		if n, _ := races.Name(r); text.CompareFold(*name, n, -1) == 0 {
			race = r
			break
		}
	}
	if race == 0 {
		return result.CreatureNotExisting
	}
	if races.NoIllusion(race) {
		return result.NotAccessible
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if actor.Skills.Skills[nrIllusion].Get() == 0 {
		setIllusion(actor, races.Outfit(race), duration)
	}
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// ObjectIllusion disfarça o ator do objeto obj (nem criatura nem fixo;
// NOTMOVABLE), ou do que o DISGUISE dele diz, se ele não está já numa
// ilusão.
// origin: ObjectIllusion @0x08085df0 (magic.c)
func (m *Magic) ObjectIllusion(actor *creature.Creature, mana, soul int32, obj world.Object, duration int32, env ChangeEnv) result.Result {
	if actor == nil {
		m.errorf("ObjectIllusion: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	if !st.Exists(obj) {
		m.errorf("ObjectIllusion: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	t := st.Type(obj)
	if t.IsCreature() || t.HasFlag(item.FlagUnmove) {
		return result.NotMovable
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if actor.Skills.Skills[nrIllusion].Get() == 0 {
		tp := uint16(t.ID())
		if t.HasFlag(item.FlagDisguise) {
			tp = uint16(t.Attribute(item.AttrDisguiseTarget))
		}
		o := actor.Outfit
		o.ID, o.ObjectType = 0, tp // a união: as duas primeiras cores são o tipo
		o.Colors[0], o.Colors[1] = byte(tp), byte(tp>>8)
		setIllusion(actor, o, duration)
	}
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// ChangeData muda um dado do objeto na mão do administrador (o direito 76;
// a direita, ou a esquerda; nas duas, "First drop one object."; nenhuma, a
// primeira chave de porta do campo): o líquido de um recipiente, o número
// de uma chave ou de uma porta, a quantidade (1 a 100) ou as cargas de uma
// runa (1 a 99). Senão, a mensagem.
// origin: ChangeData @0x08085fc0 (magic.c)
func (m *Magic) ChangeData(actor *creature.Creature, param *string, env ChangeEnv) result.Result {
	switch {
	case actor == nil:
		m.errorf("ChangeData: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	case param == nil:
		m.errorf("ChangeData: Ung\xfcltiger Parameter \xfcbergeben.\n")
		return result.Error
	case actor.Type != creature.TypePlayer:
		m.errorf("ChangeData: Zauberspruch kann nur von Spielern angewendet werden.\n")
		return result.Error
	}
	if !env.CheckRight(actor.ID, rightCreateThing) {
		return result.NoError
	}
	right, left := env.BodyObject(actor.ID, bodyRightHand), env.BodyObject(actor.ID, bodyLeftHand)
	if right != world.None && left != world.None {
		env.SendMessage(actor, messageFailure, "First drop one object.")
		return result.NoError
	}
	obj := right
	if left != world.None {
		obj = left
	}
	st := m.Store
	if obj == world.None {
		a := actor.Position
		for obj = st.FirstObject(a.X, a.Y, a.Z); obj != world.None && !st.Type(obj).HasFlag(item.FlagKeyDoor); {
			obj = st.Next(obj)
		}
	}
	if obj == world.None {
		return result.NoError
	}
	n := strtol(*param)
	t := st.Type(obj)
	var attr item.InstanceAttribute
	switch {
	case t.HasFlag(item.FlagLiquidContainer):
		attr = item.InstanceContainerLiquidType
	case t.HasFlag(item.FlagKey) && n != 0:
		attr = item.InstanceKeyNumber
	case t.HasFlag(item.FlagKeyDoor) && n != 0:
		attr = item.InstanceKeyholeNumber
	case t.HasFlag(item.FlagCumulative) && n != 0 && uint32(n) <= maxChangeAmount:
		attr = item.InstanceAmount
	case t.HasFlag(item.FlagRune) && n != 0 && uint32(n) <= maxChangeCharges:
		attr = item.InstanceCharges
	default:
		env.SendMessage(actor, messageFailure, fmt.Sprintf("You can't change %s in this way.", env.ObjectName(obj)))
		return result.NoError
	}
	if res := env.Change(obj, attr, uint32(n)); res != result.NoError {
		return res
	}
	env.ObjectEffect(actor.Object, effectCreate)
	return result.NoError
}

// EnchantObject troca o objeto from na mão do ator (a direita, senão a
// esquerda; nenhum, MAGICITEM) pelo tipo to, depois de gastar a mana.
// origin: EnchantObject @0x080863e0 (magic.c)
func (m *Magic) EnchantObject(actor *creature.Creature, mana, soul int32, from, to item.ObjectType, env ChangeEnv) result.Result {
	if actor == nil {
		m.errorf("EnchantObject: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	obj := env.BodyObject(actor.ID, bodyRightHand)
	if obj == world.None || st.Type(obj).ID() != from.ID() {
		obj = env.BodyObject(actor.ID, bodyLeftHand)
		if obj == world.None || st.Type(obj).ID() != from.ID() {
			return result.MagicItem
		}
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if res := env.ChangeType(obj, to, 0); res != result.NoError {
		return res
	}
	env.ObjectEffect(actor.Object, effectCreate)
	return result.NoError
}

// Convince convence um monstro (senão ATTACKNOTALLOWED) a servir o ator:
// um jogador com 2 invocações não (TOOMANYSLAVES), nem num mundo sem PvP
// entre dois pacíficos (ATTACKNOTALLOWED), nem uma raça que não se
// convence (NOTACCESSIBLE); a mana é o custo da raça.
// origin: Convince @0x08086620 (magic.c)
func (m *Magic) Convince(actor, target *creature.Creature, races *creature.Races, env ChangeEnv) result.Result {
	if target.Type != creature.TypeMonster {
		return result.AttackNotAllowed
	}
	if actor.Type == creature.TypePlayer && actor.SummonedCreatures > maxSummons {
		return result.TooManySlaves
	}
	if env.WorldType() == worldNoPvP && env.IsPeaceful(actor) && env.IsPeaceful(target) {
		return result.AttackNotAllowed
	}
	if races.NoConvince(target.Race) {
		return result.NotAccessible
	}
	if res := m.CheckMana(actor, races.SummonCost(target.Race), 0, combatDelayFor(env), env); res != result.NoError {
		return res
	}
	if res := env.ConvinceMonster(actor, target); res != result.NoError {
		return res
	}
	env.ObjectEffect(actor.Object, effectHeal)
	env.ObjectEffect(target.Object, effectConvinced)
	return result.NoError
}

// Challenge desafia os monstros nos anéis 0 a radius em volta do ator (à
// vista dele): só a primeira criatura de cada campo.
// origin: Challenge @0x08086790 (magic.c)
func (m *Magic) Challenge(actor *creature.Creature, mana, soul, radius int32, env ChangeEnv) result.Result {
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	st := m.Store
	for ring := int32(0); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			a := actor.Position
			px, py := a.X+c.X[i], a.Y+c.Y[i]
			if !env.ThrowPossible(a.X, a.Y, a.Z, px, py, a.Z, 0) {
				continue
			}
			env.GraphicalEffect(px, py, a.Z, effectHeal)
			obj := st.FirstObjectOfType(px, py, a.Z, env.Catalog().Type(item.CreatureContainer))
			if obj == world.None {
				continue
			}
			switch q := m.Registry.GetByObject(obj); {
			case q == nil:
				m.errorf("Challenge: Ung\xfcltige Kreatur.\n")
			case q.Type == creature.TypeMonster:
				if res := env.ChallengeMonster(actor, q); res != result.NoError {
					return res
				}
			}
		}
	}
	return result.NoError
}
