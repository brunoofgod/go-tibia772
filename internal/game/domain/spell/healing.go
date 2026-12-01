package spell

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// As magias de curar e de efeito no próprio corpo (magic.c): curar (a si,
// em volta, um amigo), a mana, a velocidade, o escudo de mana, o veneno, a
// luz e a invisibilidade, e desfazê-la em volta.

// HealEnv é o que as magias de curar pedem: as de criar e o aviso às
// criaturas (operate.c).
type HealEnv interface {
	CreateEnv
	NotifyAllCreatures(obj world.Object, kind int32, ignore world.Object)
}

const (
	nrLight            = 15
	nrPoison           = 17
	nrManaShield       = 21
	effectHeal         = 13
	effectHealFriend   = 15
	effectGoStrength   = 14
	effectCancelFailed = 4
	announceOutfit     = 3 // AnnounceChangedCreature: a roupa
	notifyOutfit       = 2 // NotifyAllCreatures: a roupa mudou
	healFriendRangeX   = 7
	healFriendRangeY   = 5
	goStrengthCycles   = 10
	goStrengthLogout   = 60
	firstBodyPosition  = 1
	lastBodyPosition   = 10
	breakIllusionOdds  = 5 // 1 em 5: o objeto da ilusão se quebra
	errHitpoints       = "Skill HITPOINTS existiert nicht.\n"
)

// unparalyze tira a paralisia (o MDAct da velocidade negativo) de c.
func unparalyze(c *creature.Creature) {
	if c.Skills.Skills[skill.NrGoStrength].MDAct < 0 {
		c.Skills.SetTimer(skill.NrGoStrength, 0, 0, 0, -1)
	}
}

// heal cura c em amount, se está viva, e tira a paralisia.
func heal(c *creature.Creature, amount int32) bool {
	hp := c.Skills.Skills[skill.NrHitpoints]
	if hp.Get() <= 0 {
		return false
	}
	hp.Change(amount)
	unparalyze(c)
	return true
}

// Heal cura o ator: num mundo sem PvP, só um pacífico (NOTACCESSIBLE); a
// mana (1 s); se está vivo, os pontos de vida, sem a paralisia, e o
// efeito.
// origin: Heal @0x08084880 (magic.c)
func (m *Magic) Heal(actor *creature.Creature, mana, soul, amount int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("Heal: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if env.WorldType() == worldNoPvP && !env.IsPeaceful(actor) {
		return result.NotAccessible
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if heal(actor, amount) {
		env.ObjectEffect(actor.Object, effectHeal)
	}
	return result.NoError
}

// MassHeal é a runa de cura em área: à vista (CANNOTTHROW), a mana (1 s),
// o projétil até o campo, e nos anéis 0 a radius à vista do centro o
// efeito e a cura de cada criatura viva (num mundo sem PvP, só as
// pacíficas).
// origin: MassHeal @0x080849d0 (magic.c)
func (m *Magic) MassHeal(actor *creature.Creature, target world.Object, mana, soul, amount, radius int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("MassHeal: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	if !st.Exists(target) {
		m.errorf("MassHeal: \xdcbergebenes Ziel existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	a := actor.Position
	if !env.ThrowPossible(a.X, a.Y, a.Z, x, y, z, 0) {
		return result.CannotThrow
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if a.X != x || a.Y != y || a.Z != z {
		env.Missile(actor.Object, env.MapContainerAt(x, y, z), fieldMissileOther)
	}
	for ring := int32(0); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			px, py := x+c.X[i], y+c.Y[i]
			if !env.ThrowPossible(x, y, z, px, py, z, 0) {
				continue
			}
			env.GraphicalEffect(px, py, z, effectHeal)
			for obj := st.FirstObject(px, py, z); obj != world.None; {
				next := st.Next(obj)
				if st.Type(obj).IsCreature() {
					q := m.Registry.GetByObject(obj)
					switch {
					case q == nil:
						m.errorf("MassHeal: Ung\xfcltige Kreatur.\n")
					case env.WorldType() != worldNoPvP || env.IsPeaceful(q):
						heal(q, amount)
					}
				}
				obj = next
			}
		}
	}
	return result.NoError
}

// HealFriend cura um jogador perto (no andar, a até 7 campos de lado e 5
// de frente; OUTOFRANGE): o nome (PLAYERNOTONLINE, NAMEAMBIGUOUS), vivo
// (senão PLAYERNOTONLINE), a mana (1 s), a cura sem a paralisia e os
// efeitos no ator e no amigo.
// QUIRK: um código do IdentifyPlayer fora de 0, -1 e -2 é tomado como 0.
// origin: HealFriend @0x08084d90 (magic.c)
func (m *Magic) HealFriend(actor *creature.Creature, name *string, mana, soul, amount int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("HealFriend: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("HealFriend: Ung\xfcltigen Namen \xfcbergeben.\n")
		return result.Error
	}
	code, p := env.IdentifyPlayer(*name, false, true)
	switch code {
	case -1:
		return result.PlayerNotOnline
	case -2:
		return result.NameAmbiguous
	}
	a, f := actor.Position, p.Position
	if f.Z != a.Z || absInt32(a.X-f.X) > healFriendRangeX || absInt32(a.Y-f.Y) > healFriendRangeY {
		return result.OutOfRange
	}
	hp := p.Skills.Skills[skill.NrHitpoints]
	if hp.Get() <= 0 {
		return result.PlayerNotOnline
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	hp.Change(amount)
	unparalyze(p)
	env.ObjectEffect(actor.Object, effectHeal)
	env.ObjectEffect(p.Object, effectHealFriend)
	return result.NoError
}

// RefreshMana dá amount de mana ao ator, depois de gastar a mana da magia.
// origin: RefreshMana @0x08084fa0 (magic.c)
func (m *Magic) RefreshMana(actor *creature.Creature, mana, soul, amount int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("RefreshMana: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	actor.Skills.Skills[skill.NrMana].Change(amount)
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// MagicGoStrength muda a velocidade de target em percent por duration
// ciclos de 10. Um percent negativo (a paralisia) não pega numa raça sem
// paralisia (NOTACCESSIBLE) nem, num mundo sem PvP, entre dois pacíficos
// (ATTACKNOTALLOWED), e bloqueia a saída do ator (com a zona, contra um
// jogador).
// origin: MagicGoStrength @0x08085070 (magic.c)
func (m *Magic) MagicGoStrength(actor, target *creature.Creature, mana, soul, percent, duration int32, races *creature.Races,
	env HealEnv) result.Result {
	if target == nil {
		m.errorf("MagicGoStrength: \xdcbergebene Ziel Kreatur existiert nicht.\n")
		return result.Error
	}
	if actor == nil {
		m.errorf("MagicGoStrength: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if percent < 0 {
		if races.NoParalyze(target.Race) {
			return result.NotAccessible
		}
		if env.WorldType() == worldNoPvP && env.IsPeaceful(actor) && env.IsPeaceful(target) {
			return result.AttackNotAllowed
		}
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	g := target.Skills.Skills[skill.NrGoStrength]
	g.SetMDAct(strengthDelta(g, percent))
	target.Skills.SetTimer(skill.NrGoStrength, duration, goStrengthCycles, goStrengthCycles, -1)
	if percent < 0 {
		env.BlockLogout(actor, goStrengthLogout, target.Type == creature.TypePlayer)
	}
	env.ObjectEffect(actor.Object, effectHealFriend)
	env.ObjectEffect(target.Object, effectGoStrength)
	return result.NoError
}

// Shielding é o escudo de mana por duration.
// origin: Shielding @0x08085270 (magic.c)
func (m *Magic) Shielding(actor *creature.Creature, mana, soul, duration int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("Shielding: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	actor.Skills.SetTimer(nrManaShield, 1, duration, duration, -1)
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// NegatePoison cura o veneno de target.
// origin: NegatePoison @0x08085350 (magic.c)
func (m *Magic) NegatePoison(actor *creature.Creature, mana, soul int32, target *creature.Creature, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("NegatePoison: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if target == nil {
		m.errorf("NegatePoison: Zielkreatur existiert nicht.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	target.Skills.SetTimer(nrPoison, 0, 0, 0, -1)
	env.ObjectEffect(target.Object, effectHeal)
	return result.NoError
}

// Enlight dá a luz level por duration (em ciclos de duration/level), se
// não é menor que a luz de agora.
// Não reproduzido: level 0 com a luz em 0 divide por zero no original
// (as magias usam level positivo); aqui, o Go entra em pânico.
// origin: Enlight @0x08085440 (magic.c)
func (m *Magic) Enlight(actor *creature.Creature, mana, soul, level, duration int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("Enlight: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if level >= actor.Skills.Skills[nrLight].TimerValue() {
		actor.Skills.SetTimer(nrLight, level, duration/level, duration/level, -1)
	}
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// Invisibility deixa o ator invisível (a roupa 0/0) por duration.
// origin: Invisibility @0x08085530 (magic.c)
func (m *Magic) Invisibility(actor *creature.Creature, mana, soul, duration int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("Invisibility: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	actor.Outfit.ID = 0
	actor.Outfit.ObjectType = 0 // os dois bytes da união: o tipo, ou as duas primeiras cores
	actor.Outfit.Colors[0], actor.Outfit.Colors[1] = 0, 0
	actor.Skills.SetTimer(nrIllusion, 1, duration, duration, -1)
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// CancelInvisibility é a runa que revela os invisíveis nos anéis 1 a
// radius em volta do alvo (à vista do centro, fora das zonas protegidas):
// num mundo sem PvP, não os pacíficos. Um invisível sem nada que o deixe
// invisível volta à roupa original; senão, o efeito 4 e, num mundo de PvP
// sem punição, 1 em 5 de quebrar o primeiro objeto do corpo que dá a
// invisibilidade. Os campos sem um desses têm o efeito 13.
// origin: CancelInvisibility @0x08085620 (magic.c)
func (m *Magic) CancelInvisibility(actor *creature.Creature, target world.Object, mana, soul, radius int32, env HealEnv) result.Result {
	if actor == nil {
		m.errorf("CancelInvisibility: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	if !st.Exists(target) {
		m.errorf("CancelInvisibility: \xdcbergebenes Ziel existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	a := actor.Position
	if !env.ThrowPossible(a.X, a.Y, a.Z, x, y, z, 0) {
		return result.CannotThrow
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if a.X != x || a.Y != y || a.Z != z {
		env.Missile(actor.Object, env.MapContainerAt(x, y, z), fieldMissileOther)
	}
	for ring := int32(1); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			px, py := x+c.X[i], y+c.Y[i]
			if !env.ThrowPossible(x, y, z, px, py, z, 0) || env.IsProtectionZone(px, py, z) {
				continue
			}
			failed := false
			for obj := st.FirstObject(px, py, z); obj != world.None; {
				next := st.Next(obj)
				if st.Type(obj).IsCreature() {
					if q := m.Registry.GetByObject(obj); q == nil {
						m.errorf("CancelInvisibility: Ung\xfcltige Kreatur.\n")
					} else if res := m.reveal(q, px, py, z, &failed, env); res != result.NoError {
						return res
					}
				}
				obj = next
			}
			if !failed {
				env.GraphicalEffect(px, py, z, effectHeal)
			}
		}
	}
	return result.NoError
}

// reveal desfaz a invisibilidade de q, se ela está invisível.
func (m *Magic) reveal(q *creature.Creature, x, y, z int32, failed *bool, env HealEnv) result.Result {
	if q.Outfit.ID != 0 || q.Outfit.ObjectType != 0 {
		return result.NoError
	}
	if env.WorldType() == worldNoPvP && env.IsPeaceful(q) {
		return result.NoError
	}
	q.Skills.SetTimer(nrIllusion, 0, 0, 0, -1)
	if q.Skills.Skills[nrIllusion].Get() == 0 {
		q.Outfit = q.OrgOutfit
		env.AnnounceChangedCreature(q.ID, announceOutfit)
		env.NotifyAllCreatures(q.Object, notifyOutfit, world.None)
		return result.NoError
	}
	env.GraphicalEffect(x, y, z, effectCancelFailed)
	*failed = true
	if env.WorldType() != worldPvPEnforced {
		return result.NoError
	}
	for pos := int32(firstBodyPosition); pos <= lastBodyPosition; pos++ {
		obj := env.BodyObject(q.ID, pos)
		if obj == world.None {
			continue
		}
		t := m.Store.Type(obj)
		if !t.HasFlag(item.FlagSkillBoost) || int32(t.Attribute(item.AttrBodyPosition)) != pos ||
			t.Attribute(item.AttrSkillNumber) != nrIllusion {
			continue
		}
		if kernel.RandomBetween(env.Rand(), 1, breakIllusionOdds) == 1 {
			return env.Delete(obj, -1)
		}
		return result.NoError
	}
	return result.NoError
}
