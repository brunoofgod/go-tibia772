package creature

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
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
	// RangeAttack é TCombat::RangeAttack (a fatia 2b).
	RangeAttack(c, target *Creature) result.Result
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
		res = env.RangeAttack(c, t)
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
