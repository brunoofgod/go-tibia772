package creature

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// O ataque (crcombat.c): escolher o alvo, segui-lo e atacá-lo de perto ou
// à distância.

// AttackEnv é o que o ataque pede, além do combate: o mundo, os jogadores,
// o movimento (cract.c), o dano (TCreature::Damage) e os estímulos
// virtuais.
type AttackEnv interface {
	CombatEnv
	WorldType() int32 // 0 normal, 1 sem PvP, 2 PvP sem punição
	CheckRight(id uint32, right int32) bool
	ObjectDistance(a, b world.Object) int32                                // info.c
	SearchFlightField(fleeing, pursuer uint32) (x, y, z int32, ok bool)    // info.c
	ToDoGo(c *Creature, x, y, z int32, dest bool, max int32) result.Result // TCreature::ToDoGo (cract.c)
	IsProtectionZone(x, y, z int32) bool                                   // map.c
	IsAttackJustified(p *Creature, victim uint32) bool                     // TPlayer
	RealProfession(p *Creature) uint8                                      // TPlayer::GetRealProfession
	RecordAttack(p *Creature, victim uint32)                               // TPlayer
	BlockLogout(c *Creature, delay int32, pz bool)                         // TCreature::BlockLogout
	IsPeaceful(c *Creature) bool                                           // virtual
	AttackStimulus(c *Creature, attacker uint32)                           // virtual
	Damage(c, attacker *Creature, damage, kind int32) (int32, result.Result)
	SendMessage(c *Creature, mode int32, text string) // à conexão de c
	// O ataque à distância: o mapa e as coisas (map.c, info.c, operate.c)
	// e as magias (magic.c).
	ObjectCoordinates(obj world.Object) (x, y, z int32)
	MapContainer(obj world.Object) world.Object
	MapContainerAt(x, y, z int32) world.Object
	ThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool
	CoordinateFlag(x, y, z int32, f item.Flag) bool
	CheckMana(c *Creature, mana, soul, delay int32) result.Result
	ComputeDamage(c *Creature, spell, a, b int32) int32
	CircleShapeSpell(c *Creature, x, y, z, rng, animation, radius int32, impact DamageImpact, effect int32)
	Missile(from, to world.Object, missile int32)
	Delete(obj world.Object, count int32) result.Result
	Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result
	GraphicalEffect(x, y, z, effect int32)
}

// DamageImpact é o TDamageImpact (magic.c): o dano de um tipo que a magia
// causa em quem atinge.
type DamageImpact struct {
	Actor        *Creature
	Type, Power  int32
	AllowDefense bool
}

const (
	rightAttackAnyone = 67 // ataca sem vocação e em zona protegida, e na paz
	rightNoAttack     = 68 // não ataca
	maxAttackDistance = 8
	attackLogoutBlock = 60
	attackStepDelay   = 200  // ms até o próximo ataque, antes de atacar
	attackDelay       = 2000 // e depois
	damagePhysical    = 1
	damagePoison      = 0x20
	poisonMessageMode = 0x15
	attackLearnPoints = 30
	closeAttackRange  = 1
	rangeAttackRangeX = 7
	rangeAttackRangeY = 5
	followChaseMode   = 1
	keepDistanceMode  = 2
	flightGoMax       = 0x7fffffff
)

// lose perde o alvo: AttackDest volta a 0 e o jogador recebe o aviso.
func (r *Registry) lose(c *Creature, env AttackEnv, res result.Result) result.Result {
	c.AttackDest = 0
	if c.Type == TypePlayer {
		env.SendClearTarget(c)
	}
	return res
}

// invisible: a criatura sem roupa nem tipo (não se vê).
func invisible(c *Creature) bool { return c.Outfit.ID == 0 && c.Outfit.ObjectType == 0 }

// CanToDoAttack confere o alvo e anda até ele (perseguindo, ou mantendo a
// distância).
// origin: TCombat::CanToDoAttack @0x080c40c0 (crcombat.c)
func (r *Registry) CanToDoAttack(c *Creature, env AttackEnv) result.Result {
	if c.AttackDest == 0 {
		return result.NoError
	}
	t := r.Get(c.AttackDest)
	if t == nil {
		return r.lose(c, env, result.TargetLost)
	}
	if c.Type == TypePlayer && t.Type != TypePlayer && invisible(t) {
		return r.lose(c, env, result.TargetLost)
	}
	if !c.Following && c.Type == TypePlayer && t.Type == TypePlayer && c.SecureMode == 1 && env.WorldType() == 0 &&
		!env.IsAttackJustified(c, t.ID) {
		return r.lose(c, env, result.SecureMode)
	}
	if !c.Following && env.WorldType() == 1 && env.IsPeaceful(c) && env.IsPeaceful(t) &&
		!(c.Type == TypePlayer && env.CheckRight(c.ID, rightAttackAnyone)) {
		return r.lose(c, env, result.AttackNotAllowed)
	}
	dist := env.ObjectDistance(t.Object, c.Object)
	if dist > maxAttackDistance {
		return r.lose(c, env, result.TargetLost)
	}
	mode := c.ChaseMode
	if c.Following {
		mode = followChaseMode
	}
	switch mode {
	case followChaseMode:
		if dist <= 1 {
			return result.NoError
		}
		return env.ToDoGo(c, t.Position.X, t.Position.Y, t.Position.Z, false, 3)
	case keepDistanceMode:
		switch {
		case dist <= 3:
			if x, y, z, ok := env.SearchFlightField(c.ID, c.AttackDest); ok {
				return env.ToDoGo(c, x, y, z, true, flightGoMax)
			}
		case dist > 4:
			return env.ToDoGo(c, t.Position.X, t.Position.Y, t.Position.Z, false, dist-4)
		}
	}
	return result.NoError
}

// Attack ataca o alvo, se ainda pode: de perto (alcance 1) ou à distância
// (7×5), pela arma; os dois saem do logout e o jogador registra o ataque.
// origin: TCombat::Attack @0x080c44a0 (crcombat.c)
func (r *Registry) Attack(c *Creature, races *Races, env AttackEnv) result.Result {
	if c.AttackDest == 0 || c.Following {
		return result.NoError
	}
	t := r.Get(c.AttackDest)
	if t == nil {
		return r.lose(c, env, result.TargetLost)
	}
	if c.LatestAttackTime != 0 && env.Round() > c.LatestAttackTime {
		r.lose(c, env, result.NoError)
		return result.NoError
	}
	if c.Type == TypePlayer && t.Type != TypePlayer && invisible(t) {
		return r.lose(c, env, result.TargetLost)
	}
	if c.Type == TypePlayer && t.Type == TypePlayer && c.SecureMode == 1 && env.WorldType() == 0 &&
		!env.IsAttackJustified(c, t.ID) {
		return r.lose(c, env, result.SecureMode)
	}
	objDist := env.ObjectDistance(t.Object, c.Object)
	weaponDist := r.GetDistance(c)
	if objDist > maxAttackDistance {
		return r.lose(c, env, result.TargetLost)
	}
	if c.Type == TypePlayer && t.Type == TypePlayer && env.RealProfession(c) == 0 && !env.CheckRight(c.ID, rightAttackAnyone) {
		return r.lose(c, env, result.AttackNotAllowed)
	}
	if c.Type == TypePlayer && env.CheckRight(c.ID, rightNoAttack) {
		return r.lose(c, env, result.AttackNotAllowed)
	}
	if env.IsProtectionZone(c.Position.X, c.Position.Y, c.Position.Z) || env.IsProtectionZone(t.Position.X, t.Position.Y, t.Position.Z) {
		return r.lose(c, env, result.ProtectionZone)
	}
	dx, dy := absInt32(c.Position.X-t.Position.X), absInt32(c.Position.Y-t.Position.Y)
	env.BlockLogout(c, attackLogoutBlock, t.Type == TypePlayer)
	env.BlockLogout(t, attackLogoutBlock, false)
	if c.Type == TypePlayer && t.Type == TypePlayer {
		env.RecordAttack(c, t.ID)
	}
	c.EarliestAttackTime = max(c.EarliestAttackTime, env.Milliseconds()+attackStepDelay)
	var res result.Result
	switch {
	case weaponDist == 1:
		if objDist > closeAttackRange {
			return result.TargetOutOfRange
		}
		res = r.CloseAttack(c, t, races, env)
	case weaponDist > 1 && weaponDist <= 3:
		if dx > rangeAttackRangeX || dy > rangeAttackRangeY {
			return result.TargetOutOfRange
		}
		res = r.RangeAttack(c, t, races, env)
	default:
		return result.Error
	}
	if res != result.NoError {
		return res
	}
	c.EarliestAttackTime = max(c.EarliestAttackTime, env.Milliseconds()+attackDelay)
	if t.IsDead {
		r.lose(c, env, result.NoError)
	}
	return result.NoError
}

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// SetAttackDest escolhe o alvo (follow: só segui-lo). Sem alvo, ou com um
// que não pode ser atacado, o alvo fica 0 e o jogador recebe o aviso.
// origin: TCombat::SetAttackDest @0x080c4980 (crcombat.c)
func (r *Registry) SetAttackDest(c *Creature, dest uint32, follow bool, env AttackEnv) result.Result {
	if dest == c.AttackDest && follow == c.Following {
		return result.NoError
	}
	if dest == 0 || dest == c.ID {
		r.lose(c, env, result.NoError)
		return result.NoError
	}
	t := r.Get(dest)
	if t == nil {
		r.lose(c, env, result.NoError)
		return result.NoError
	}
	if !follow {
		if c.Type == TypePlayer && t.Type == TypePlayer && c.SecureMode == 1 && env.WorldType() == 0 &&
			!env.IsAttackJustified(c, t.ID) {
			return r.lose(c, env, result.SecureMode)
		}
		if c.Type == TypePlayer && !env.CheckRight(c.ID, rightAttackAnyone) &&
			(env.IsProtectionZone(t.Position.X, t.Position.Y, t.Position.Z) || env.IsProtectionZone(c.Position.X, c.Position.Y, c.Position.Z)) {
			return r.lose(c, env, result.ProtectionZone)
		}
		if c.Type == TypePlayer && env.CheckRight(c.ID, rightNoAttack) {
			return r.lose(c, env, result.AttackNotAllowed)
		}
		if c.Type == TypePlayer && t.Type == TypePlayer && env.RealProfession(c) == 0 && !env.CheckRight(c.ID, rightAttackAnyone) {
			return r.lose(c, env, result.AttackNotAllowed)
		}
		if env.WorldType() == 1 && env.IsPeaceful(c) && env.IsPeaceful(t) &&
			!(c.Type == TypePlayer && env.CheckRight(c.ID, rightAttackAnyone)) {
			return r.lose(c, env, result.AttackNotAllowed)
		}
		if t.Type == TypeNPC {
			return r.lose(c, env, result.AttackNotAllowed)
		}
	}
	if c.Type == TypePlayer && t.Type != TypePlayer && invisible(t) {
		return r.lose(c, env, result.TargetLost)
	}
	if env.ObjectDistance(t.Object, c.Object) > maxAttackDistance {
		return r.lose(c, env, result.TargetLost)
	}
	c.AttackDest, c.Following = dest, follow
	if follow {
		return result.NoError
	}
	env.AttackStimulus(t, c.ID)
	env.BlockLogout(c, attackLogoutBlock, t.Type == TypePlayer)
	if c.Type == TypePlayer && t.Type == TypePlayer {
		env.RecordAttack(c, t.ID)
	}
	c.LatestAttackTime = 0
	return result.NoError
}

// CloseAttack ataca de perto: o dano do ataque menos a defesa do alvo; o
// veneno da raça (quando acerta, ou de vez em quando quando a defesa não
// segura); e a arma se gasta.
// origin: TCombat::CloseAttack @0x080c5980 (crcombat.c)
func (r *Registry) CloseAttack(c, t *Creature, races *Races, env AttackEnv) result.Result {
	st := r.Store
	v := r.GetAttackDamage(c, races, env)
	def, res := r.GetDefendDamage(t, races, env)
	if res != result.NoError {
		return res
	}
	dealt, res := env.Damage(t, c, max(v-def, 0), damagePhysical)
	if res != result.NoError {
		return res
	}
	if dealt > 0 {
		c.LearningPoints = attackLearnPoints
	}
	if races.Poison(c.Race) != 0 && (dealt > 0 || v > def && env.Rand().Int31()%5 == 0) {
		max, half := races.Poison(c.Race), races.Poison(c.Race)/2
		if p := kernel.RandomBetween(env.Rand(), half, max); p > 0 {
			if _, res := env.Damage(t, c, p, damagePoison); res != result.NoError {
				return res
			}
			if t.Type == TypePlayer {
				env.SendMessage(t, poisonMessageMode, "You are poisoned.")
			}
		}
	}
	if c.Close == world.None || !st.Type(c.Close).HasFlag(item.FlagWearOut) {
		return result.NoError
	}
	if uses := st.Attribute(c.Close, item.InstanceRemainingUses); uses > 1 {
		return env.Change(c.Close, item.InstanceRemainingUses, uses-1)
	}
	target := env.Catalog().Type(int32(st.Type(c.Close).Attribute(item.AttrWearOutTarget)))
	if res := env.ChangeType(c.Close, target, 0); res != result.NoError {
		return res
	}
	r.CheckCombatValues(c, env)
	return result.NoError
}

// As constantes do ataque à distância.
const (
	bodyAmmoPosition = 10  // a munição, na posição do corpo
	missileEffect    = 90  // a dificuldade do teste de acerto, com arco
	throwEffect      = 75  // e arremessando
	missFactor       = 15  // por campo de distância
	missMinDistance  = 5   // perto demais conta como 5
	ammoFragility    = 100 // a munição do arco sempre se quebra
	specialPoison    = 1   // o efeito especial: veneno no alvo
	specialExplosion = 2   // ou a explosão em volta
	explosionRadius  = 2   // CircleShapeSpell
	explosionEffect  = 7   // o efeito da explosão
	missEffect       = 3   // GraphicalEffect onde a munição cai, sem acertar
	unreachableRange = 0x7fffffff
)

// RangeAttack ataca à distância: com a varinha (gastando mana), o arco
// (com a munição) ou a arma de arremesso; o teste de acerto pelo skill de
// distância; o dano (sem a defesa do alvo, que só é sorteada); a munição
// cai perto do alvo quando erra, e se quebra ou fica no chão.
// origin: TCombat::RangeAttack @0x080c5ca0 (crcombat.c)
func (r *Registry) RangeAttack(c, t *Creature, races *Races, env AttackEnv) result.Result {
	st := r.Store
	dist := max(absInt32(c.Position.X-t.Position.X), absInt32(c.Position.Y-t.Position.Y))
	var effect, kind, missile, fragility, special, strength int32
	var wand item.ObjectType
	switch {
	case c.Wand != world.None:
		c.Ammo = c.Wand
		wand = st.Type(c.Wand)
		if dist > int32(wand.Attribute(item.AttrWandRange)) {
			return result.TargetOutOfRange
		}
		kind = int32(wand.Attribute(item.AttrWandDamageType))
		missile = int32(wand.Attribute(item.AttrWandMissile))
	case c.Missile != world.None:
		effect = missileEffect
		c.Ammo = env.BodyObject(c.ID, bodyAmmoPosition)
		if c.Ammo != world.None && (!st.Type(c.Ammo).HasFlag(item.FlagAmmo) ||
			st.Type(c.Ammo).Attribute(item.AttrAmmoType) != st.Type(c.Missile).Attribute(item.AttrBowAmmoType)) {
			c.Ammo = world.None
		}
		if !st.Exists(c.Ammo) {
			return result.OutOfAmmo
		}
		if dist > int32(st.Type(c.Missile).Attribute(item.AttrBowRange)) {
			return result.TargetOutOfRange
		}
		a := st.Type(c.Ammo)
		kind, missile, fragility = damagePhysical, int32(a.Attribute(item.AttrAmmoMissile)), ammoFragility
		special, strength = int32(a.Attribute(item.AttrAmmoSpecialEffect)), int32(a.Attribute(item.AttrAmmoEffectStrength))
	case c.Throw != world.None:
		c.Ammo = c.Throw
		effect = throwEffect
		w := st.Type(c.Throw)
		if dist > int32(w.Attribute(item.AttrThrowRange)) {
			return result.TargetOutOfRange
		}
		kind, missile, fragility = damagePhysical, int32(w.Attribute(item.AttrThrowMissile)), int32(w.Attribute(item.AttrThrowFragility))
		special, strength = int32(w.Attribute(item.AttrThrowSpecialEffect)), int32(w.Attribute(item.AttrThrowEffectStrength))
	default:
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(t.Object)
	if !env.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, x, y, z, 0) {
		return result.TargetHidden
	}
	var hit bool
	if c.Wand != world.None {
		switch res := env.CheckMana(c, int32(wand.Attribute(item.AttrWandManaConsumption)), 0, 0); res {
		case result.NoError:
		case result.NotEnoughMana:
			return result.OutOfAmmo
		default:
			return res
		}
		hit = true
	} else {
		d := dist
		if d <= 1 {
			d = missMinDistance
		}
		hit = c.Skills.Skills[skill.NrDistance].Probe(env.Rand(), missFactor*d, effect, c.LearningPoints > 0)
		if c.LearningPoints > 0 {
			c.LearningPoints--
		}
	}
	var field world.Object
	switch {
	case c.Wand != world.None:
		v := int32(wand.Attribute(item.AttrWandAttackStrength))
		variation := int32(wand.Attribute(item.AttrWandAttackVariation))
		damage := kernel.RandomBetween(env.Rand(), -int32(wand.Attribute(item.AttrWandAttackVariation)), variation) + v
		dealt, res := env.Damage(t, c, damage, kind)
		if res != result.NoError {
			return res
		}
		if dealt > 0 {
			c.LearningPoints = attackLearnPoints
		}
		field = env.MapContainer(t.Object)
	case hit:
		field = env.MapContainer(t.Object)
		x, y, z = env.ObjectCoordinates(field)
		v := r.GetAttackDamage(c, races, env)
		if c.Shield != world.None {
			if _, res := r.GetDefendDamage(t, races, env); res != result.NoError {
				return res
			}
		}
		dealt, res := env.Damage(t, c, v, kind)
		if res != result.NoError {
			return res
		}
		if dealt > 0 {
			c.LearningPoints = attackLearnPoints
		}
	default:
		x, y, z = env.ObjectCoordinates(t.Object)
		if absInt32(c.Position.X-t.Position.X) > 1 || absInt32(c.Position.Y-t.Position.Y) > 1 {
			x += env.Rand().Int31()%3 - 1
			y += env.Rand().Int31()%3 - 1
		}
		ok := env.CoordinateFlag(x, y, z, item.FlagBank) && !env.CoordinateFlag(x, y, z, item.FlagUnlay)
		if !ok || !env.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, x, y, z, 0) {
			x, y, z = t.Position.X, t.Position.Y, t.Position.Z
		}
		field = env.MapContainerAt(x, y, z)
	}
	env.Missile(c.Object, field, missile)
	switch special {
	case specialPoison:
		if hit {
			if _, res := env.Damage(t, c, strength, damagePoison); res != result.NoError {
				return res
			}
		}
	case specialExplosion:
		damage := env.ComputeDamage(c, 0, strength, strength)
		impact := DamageImpact{Actor: c, Type: damagePhysical, Power: damage}
		x, y, z = env.ObjectCoordinates(field)
		env.CircleShapeSpell(c, x, y, z, unreachableRange, 0, explosionRadius, impact, explosionEffect)
	}
	if c.Wand != world.None {
		return result.NoError
	}
	var res result.Result
	if kernel.RandomBetween(env.Rand(), 0, 99) < fragility {
		res = env.Delete(c.Ammo, 1)
	} else {
		res = env.Move(0, c.Ammo, field, 1, false, world.None)
	}
	if res != result.NoError && res != result.Destroyed {
		r.errorf("TCombat::RangeAttack: Konnte Ammo nicht verschieben/l\xf6schen (Exception %d, [%d,%d,%d].\n", int32(res), x, y, z)
	}
	if !hit {
		env.GraphicalEffect(x, y, z, missEffect)
	}
	return result.NoError
}
