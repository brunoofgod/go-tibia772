package spell

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As formas das magias (magic.c): em quem e em que campos o impacto cai
// (o próprio ator, a vítima, os anéis em volta do ator ou de um ponto, o
// leque à frente) e os combates que as usam.

// Circle é um anel da tabela dos círculos (circles.dat): os deslocamentos
// dos campos à distância do anel.
//
// origin: Circle (magic.c)
type Circle struct {
	X, Y  [32]int32
	Count int32
}

// NumCircles é o número de anéis (o raio vai de 0 a 9).
const NumCircles = 10

// ShapeEnv é o que as formas pedem: os impactos, as verificações, o mapa
// (map.c, info.c) e os efeitos (operate.c).
type ShapeEnv interface {
	ImpactEnv
	Env
	IsProtectionZone(x, y, z int32) bool
	ThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool
	MapContainerAt(x, y, z int32) world.Object
	ObjectCoordinates(obj world.Object) (x, y, z int32)
	Missile(from, to world.Object, missile int32)
	GraphicalEffect(x, y, z, effect int32)
}

const (
	worldPvPEnforced   = 2
	combatDelay        = 2000 // a próxima magia de ataque, em ms
	combatDelayEnforce = 1000 // num mundo de PvP sem punição
	unlimitedRange     = 0x7fffffff
	angleDivisor       = 90
)

// hitField é o impacto num campo: o campo, as criaturas nele (a próxima
// é lida antes de cada uma) e o efeito; um campo protegido não sofre um
// ataque.
func (m *Magic) hitField(x, y, z int32, impact Impact, effect int32, env ShapeEnv) result.Result {
	if impact.IsAggressive() && env.IsProtectionZone(x, y, z) {
		return result.NoError
	}
	if res := impact.HandleField(x, y, z); res != result.NoError {
		return res
	}
	st := m.Store
	for obj := st.FirstObject(x, y, z); obj != world.None; {
		next := st.Next(obj)
		if st.Type(obj).IsCreature() {
			if c := m.Registry.GetByObject(obj); c != nil {
				if res := impact.HandleCreature(c); res != result.NoError {
					return res
				}
			}
		}
		obj = next
	}
	if effect != 0 {
		env.GraphicalEffect(x, y, z, effect)
	}
	return result.NoError
}

// rings é o impacto nos anéis 0 a radius em volta de x/y, nos campos à
// vista do centro.
func (m *Magic) rings(x, y, z, radius int32, impact Impact, effect int32, env ShapeEnv) result.Result {
	for ring := int32(0); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			px, py := x+c.X[i], y+c.Y[i]
			if !env.ThrowPossible(x, y, z, px, py, z, 0) {
				continue
			}
			if res := m.hitField(px, py, z, impact, effect, env); res != result.NoError {
				return res
			}
		}
	}
	return result.NoError
}

// ActorShapeSpell é o impacto no próprio ator (fora da zona de proteção,
// se ataca).
// origin: ActorShapeSpell @0x0807fb80 (magic.c)
func (m *Magic) ActorShapeSpell(actor *creature.Creature, impact Impact, effect int32, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("ActorShapeSpell: Sprecher existiert nicht.\n")
		return result.NoError
	}
	p := actor.Position
	if impact.IsAggressive() && env.IsProtectionZone(p.X, p.Y, p.Z) {
		return result.NoError
	}
	if res := impact.HandleCreature(actor); res != result.NoError {
		return res
	}
	if effect != 0 {
		env.GraphicalEffect(p.X, p.Y, p.Z, effect)
	}
	return result.NoError
}

// VictimShapeSpell é o impacto na vítima, no mesmo andar, a até rng campos
// e à vista; o projétil vai do ator à vítima (se não estão no mesmo campo).
// origin: VictimShapeSpell @0x0807fc30 (magic.c)
func (m *Magic) VictimShapeSpell(actor, victim *creature.Creature, rng, missile int32, impact Impact, effect int32,
	env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("VictimShapeSpell: Sprecher existiert nicht.\n")
		return result.NoError
	}
	if victim == nil || victim.Position.Z != actor.Position.Z {
		return result.NoError
	}
	a, v := actor.Position, victim.Position
	if max(absInt32(a.X-v.X), absInt32(a.Y-v.Y)) > rng {
		return result.NoError
	}
	if impact.IsAggressive() && env.IsProtectionZone(v.X, v.Y, v.Z) {
		return result.NoError
	}
	if !env.ThrowPossible(a.X, a.Y, a.Z, v.X, v.Y, v.Z, 0) {
		return result.NoError
	}
	if missile != 0 && (a.X != v.X || a.Y != v.Y) {
		env.Missile(actor.Object, victim.Object, missile)
	}
	if res := impact.HandleCreature(victim); res != result.NoError {
		return res
	}
	if effect != 0 {
		env.GraphicalEffect(v.X, v.Y, v.Z, effect)
	}
	return result.NoError
}

// OriginShapeSpell é o impacto nos anéis 0 a radius em volta do ator, nos
// campos à vista dele.
// origin: OriginShapeSpell @0x0807fe00 (magic.c)
func (m *Magic) OriginShapeSpell(actor *creature.Creature, radius int32, impact Impact, effect int32, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("OriginShapeSpell: \xdcbergebene Kreatur existiert nicht.\n")
		return result.NoError
	}
	p := actor.Position
	return m.rings(p.X, p.Y, p.Z, radius, impact, effect, env)
}

// DestinationShapeSpell é o círculo em volta da vítima.
// origin: DestinationShapeSpell @0x08080020 (magic.c)
func (m *Magic) DestinationShapeSpell(actor, victim *creature.Creature, rng, missile, radius int32, impact Impact,
	effect int32, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("DestinationShapeSpell: Sprecher existiert nicht.\n")
		return result.NoError
	}
	if victim == nil {
		return result.NoError
	}
	v := victim.Position
	return m.CircleShapeSpell(actor, v.X, v.Y, v.Z, rng, missile, radius, impact, effect, env)
}

// CircleShapeSpell é o impacto nos anéis 0 a radius em volta de x/y/z (no
// andar do ator, a até rng campos e à vista dele), nos campos à vista do
// centro; o projétil vai do ator ao centro.
// origin: CircleShapeSpell @0x080800c0 (magic.c)
func (m *Magic) CircleShapeSpell(actor *creature.Creature, x, y, z, rng, missile, radius int32, impact Impact,
	effect int32, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("CircleShapeSpell: Sprecher existiert nicht.\n")
		return result.NoError
	}
	a := actor.Position
	if z != a.Z || max(absInt32(a.X-x), absInt32(a.Y-y)) > rng || !env.ThrowPossible(a.X, a.Y, z, x, y, z, 0) {
		return result.NoError
	}
	if missile != 0 && (a.X != x || a.Y != y) {
		env.Missile(actor.Object, env.MapContainerAt(x, y, z), missile)
	}
	return m.rings(x, y, z, radius, impact, effect, env)
}

// AngleShapeSpell é o impacto no leque à frente do ator: em cada distância
// d de 1 a rng, os campos de -angle·d/90 a angle·d/90 para o lado, à vista
// do ator.
// origin: AngleShapeSpell @0x080803f0 (magic.c)
func (m *Magic) AngleShapeSpell(actor *creature.Creature, angle, rng int32, impact Impact, effect int32, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("AngleShapeSpell: \xdcbergebene Kreatur existiert nicht.\n")
		return result.NoError
	}
	for d := int32(1); d <= rng; d++ {
		for w := -angle * d / angleDivisor; w <= angle*d/angleDivisor; w++ {
			a := actor.Position
			px, py := a.X, a.Y
			switch actor.Direction {
			case 0:
				px, py = px+w, py-d
			case 1:
				px, py = px+d, py+w
			case 2:
				px, py = px+w, py+d
			case 3:
				px, py = px-d, py+w
			default:
				m.errorf("AngleShapeSpell: Ung\xfcltige Blickrichtung %d.\n", actor.Direction)
				return result.NoError
			}
			if !env.ThrowPossible(a.X, a.Y, a.Z, px, py, a.Z, 0) {
				continue
			}
			if res := m.hitField(px, py, a.Z, impact, effect, env); res != result.NoError {
				return res
			}
		}
	}
	return result.NoError
}

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// combatDelayFor é o atraso da próxima magia depois de um ataque.
func combatDelayFor(env ShapeEnv) int32 {
	if env.WorldType() == worldPvPEnforced {
		return combatDelayEnforce
	}
	return combatDelay
}

// damage é o TDamageImpact que os combates montam (sem defesa, e sem o
// erro do construtor).
func (m *Magic) damage(actor *creature.Creature, kind uint16, power int32, races *creature.Races, env ShapeEnv) *DamageImpact {
	return &DamageImpact{m: m, env: env, races: races, Actor: actor, Type: int32(kind), Power: power}
}

// MassCombat é a runa de área: no alvo (à vista, sem jogador protegido pelo
// modo seguro), gasta a mana e fere em volta (os anéis 0 a radius).
// origin: MassCombat @0x080806b0 (magic.c)
func (m *Magic) MassCombat(actor *creature.Creature, target world.Object, mana, soul, power, effect, radius int32,
	kind uint16, missile int32, races *creature.Races, env ShapeEnv) result.Result {
	if !m.Store.Exists(target) {
		m.errorf("MassCombat: \xdcbergebenes Ziel existiert nicht.\n")
		return result.Error
	}
	if actor == nil {
		m.errorf("MassCombat: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	return m.combatAt(actor, x, y, z, mana, soul, power, effect, radius, kind, missile, races, env)
}

// combatAt é o fim de MassCombat e Combat.
func (m *Magic) combatAt(actor *creature.Creature, x, y, z, mana, soul, power, effect, radius int32, kind uint16,
	missile int32, races *creature.Races, env ShapeEnv) result.Result {
	if res := m.CheckAffectedPlayers(actor, x, y, z, env); res != result.NoError {
		return res
	}
	a := actor.Position
	if !env.ThrowPossible(a.X, a.Y, a.Z, x, y, z, 0) {
		return result.CannotThrow
	}
	if res := m.CheckMana(actor, mana, soul, combatDelayFor(env), env); res != result.NoError {
		return res
	}
	return m.CircleShapeSpell(actor, x, y, z, unlimitedRange, missile, radius, m.damage(actor, kind, power, races, env),
		effect, env)
}

// AngleCombat é a magia de leque: gasta a mana (com atraso de 1 s num
// golpe de um campo) e fere no leque.
// origin: AngleCombat @0x08080870 (magic.c)
func (m *Magic) AngleCombat(actor *creature.Creature, mana, soul, power, effect, rng, angle int32, kind uint16,
	races *creature.Races, env ShapeEnv) result.Result {
	if actor == nil {
		m.errorf("AngleCombat: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	delay := combatDelayFor(env)
	if rng == 1 && angle == 0 {
		delay = combatDelayEnforce
	}
	if res := m.CheckMana(actor, mana, soul, delay, env); res != result.NoError {
		return res
	}
	return m.AngleShapeSpell(actor, angle, rng, m.damage(actor, kind, power, races, env), effect, env)
}

// Combat é a runa de alvo: a criatura do campo do alvo (se o alvo não é
// uma; sem ela, NOCREATURE), à vista, gasta a mana e fere só o campo.
// origin: Combat @0x08080990 (magic.c)
func (m *Magic) Combat(actor *creature.Creature, target world.Object, mana, soul, power, effect, missile int32,
	kind uint16, races *creature.Races, env ShapeEnv) result.Result {
	st := m.Store
	if !st.Exists(target) {
		m.errorf("Combat: \xdcbergebenes Ziel existiert nicht.\n")
		return result.Error
	}
	if actor == nil {
		m.errorf("Combat: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	if !st.Type(target).IsCreature() {
		target = st.FirstObjectOfType(x, y, z, env.Catalog().Type(item.CreatureContainer)) // GetFirstSpecObject
	}
	if target == world.None {
		return result.NoCreature
	}
	return m.combatAt(actor, x, y, z, mana, soul, power, effect, 0, kind, missile, races, env)
}
