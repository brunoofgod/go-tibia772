package monster

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A IA dos monstros (crnonpl.c): TMonster::IdleStimulus, a vez do monstro
// na fila de ações.

// Impact é o TImpact de uma magia da raça (magic.c).
type Impact interface {
	IsAggressive() bool
}

// IdleEnv é o mundo do IdleStimulus.
type IdleEnv interface {
	MoveEnv
	RoundNr() uint32
	Rand() int32 // rand()
	StartLogout(c *creature.Creature)
	MonsterhomePosition(home int32) (x, y, z int32)
	DynamicString(handle uint32) string
	Talk(id uint32, mode int32, text string) result.Result
	// FindCreatures é TFindCreatures(12, 12, ID, jogadores e monstros): os
	// IDs, na ordem de getNext.
	FindCreatures(c *creature.Creature) []uint32
	GetDamageByCreature(c *creature.Creature, id uint32) int32
	SetAttackDest(c *creature.Creature, id uint32)
	SetChaseMode(c *creature.Creature, mode uint8)
	ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result
	ToDoAttack(c *creature.Creature) result.Result
	SearchFlightField(fleeing, pursuer uint32) (x, y, z int32, ok bool)
	ThrowPossible(x, y, z, x2, y2, z2, power int32) bool
	ObjectDistance(a, b world.Object) int32
	ComputeDamage(c *creature.Creature, spell, power, variation int32) int32
	NewDamageImpact(c *creature.Creature, kind, power int32, allowDefense bool) Impact
	NewFieldImpact(c *creature.Creature, field int32) Impact
	NewHealingImpact(c *creature.Creature, power int32) Impact
	NewSpeedImpact(c *creature.Creature, percent, duration int32) Impact
	NewDrunkenImpact(c *creature.Creature, power, duration int32) Impact
	NewStrengthImpact(c *creature.Creature, skills, percent, duration int32) Impact
	NewOutfitImpact(c *creature.Creature, outfit creature.Outfit, duration int32) Impact
	NewSummonImpact(c *creature.Creature, race, maxSummons int32) Impact
	ActorShapeSpell(c *creature.Creature, impact Impact, effect int32) result.Result
	VictimShapeSpell(c, victim *creature.Creature, rng, missile int32, impact Impact, effect int32) result.Result
	OriginShapeSpell(c *creature.Creature, radius int32, impact Impact, effect int32) result.Result
	DestinationShapeSpell(c, victim *creature.Creature, rng, missile, radius int32, impact Impact, effect int32) result.Result
	AngleShapeSpell(c *creature.Creature, angle, rng int32, impact Impact, effect int32) result.Result
}

const (
	firstPlayerMaxID = 0x3fffffff // os IDs de jogadores vão até aqui
	masterRange      = 30         // o invocado a mais de 30 campos do mestre some
	targetRange      = 10
	searchRange      = 12
	idleWait         = 1000
	walkTries        = 10
	talkChance       = 50 // rand() % 50 == 0: o monstro fala
	talkSay          = 0x10
	talkYell         = 0x11
	skillAttackFlag  = 11 // o skill 11: positivo, o monstro ataca parado (estado 5)
	maxGoSteps       = 0x7fffffff
	chaseSteps       = 3
	distanceKeep     = 4 // quem luta de longe fica a 4 campos
	surfaceFloor     = 7
)

// as formas e os impactos de TSpellData
const (
	shapeActor = iota
	shapeVictim
	shapeOrigin
	shapeDestination
	shapeAngle
)

const (
	impactDamage = iota
	impactField
	impactHealing
	impactSpeed
	impactDrunken
	impactStrength
	impactOutfit
	impactSummon
)

func (m *Monster) hp() *skill.Skill { return m.Creature.Skills.Skills[skill.NrHitpoints] }

// vanish mata o invocado: a vida 0 e Death.
func (m *Monster) vanish(env IdleEnv) result.Result {
	m.hp().Set(0)
	return env.Death(m.Creature)
}

// invisible diz se a criatura está invisível (sem roupa e sem objeto).
func invisible(c *creature.Creature) bool { return c.Outfit.ID == 0 && c.Outfit.ObjectType == 0 }

// cDiv256 é a divisão por 256 do C (arredonda para zero).
func cDiv256(v int32) int32 { return v / 256 }

// IdleStimulus é a vez do monstro: o fim da vida, o mestre (longe demais,
// sumido, de volta ao jogo), o ninho, o alvo (o do mestre, ou o melhor pela
// estratégia da raça, ou perdido), as falas, as magias da raça e então
// atacar, fugir, perseguir, ficar à distância, seguir o mestre ou passear.
// Volta o RESULT que o original deixa escapar (as magias e Death).
//
// origin: TMonster::IdleStimulus @0x080b9530 (crnonpl.c)
func (m *Monster) IdleStimulus(env IdleEnv) result.Result {
	c := m.Creature
	if c.LockToDo || c.LoggingOut {
		return result.NoError
	}
	if c.LifeEndRound != 0 && env.RoundNr() >= c.LifeEndRound {
		env.Print(printLevelDebug, fmt.Sprintf("Lebenszeit f\xfcr %s abgelaufen.\n", c.Name))
		env.StartLogout(c)
		m.State = StateSleeping
		return result.NoError
	}
	rd := &env.Races().Data[c.Race]
	if m.Master == 0 {
		if !env.MonsterhomeInRange(m.Home, c.Position.X, c.Position.Y, c.Position.Z) {
			hx, hy, hz := env.MonsterhomePosition(m.Home)
			env.Print(printLevelDebug, fmt.Sprintf("%s an [%d,%d,%d] zu weit von [%d,%d,%d] entfernt.\n",
				c.Name, c.Position.X, c.Position.Y, c.Position.Z, hx, hy, hz))
			env.StartLogout(c)
			m.State = StateSleeping
			return result.NoError
		}
	} else if res, done := m.checkMaster(env); done {
		return res
	}
	m.checkTarget(env, rd)
	if m.State != StatePanic && m.State != StateTarget {
		m.State = StateIdle
	}
	if len(rd.Talks) > 0 && env.Rand()%talkChance == 0 {
		text := env.DynamicString(rd.Talks[env.Rand()%int32(len(rd.Talks))])
		mode := int32(talkSay)
		if len(text) > 0 && text[0] == '#' {
			mode, text = talkYell, text[min(3, len(text)):]
		}
		if r := env.Talk(c.ID, mode, text); r != result.NoError {
			env.Error(fmt.Sprintf("TMonster::IdleStimulus: Exception %d bei Talk.\n", r))
		}
	}
	if m.Target == 0 {
		alone := true
		if m.Master == 0 {
			alone = m.search(env, rd)
		}
		if m.Target == 0 && alone && m.State != StateTarget && m.State != StatePanic {
			if m.Master == 0 {
				m.State = StateSleeping
				return result.NoError
			}
			env.ToDoWait(c, idleWait)
			env.ToDoStart(c)
			return result.NoError
		}
		if m.Target == 0 && m.State == StatePanic {
			m.State = StateIdle
		}
		if m.State == StateTarget {
			m.State = StateIdle
		}
	}
	if len(rd.Spells) > 0 {
		if r := m.castSpells(env, rd); r != result.NoError {
			return r
		}
	}
	if m.Target != 0 {
		return m.attack(env, rd)
	}
	return m.wander(env)
}

// checkMaster confere o mestre; done diz que o estímulo acabou.
func (m *Monster) checkMaster(env IdleEnv) (result.Result, bool) {
	c := m.Creature
	mc := env.GetCreature(m.Master)
	player := m.Master <= firstPlayerMaxID
	if mc == nil {
		if player {
			env.Print(printLevelDebug, fmt.Sprintf("Kreatur %s verliert ihren Spieler-Master.\n", c.Name))
			env.StartLogout(c)
			m.State = StateSleeping
			return result.NoError, true
		}
		env.Print(printLevelDebug, fmt.Sprintf("Kreatur %s verliert ihr Mutter-Monster.\n", c.Name))
		if res := m.vanish(env); res != result.NoError {
			return res, true
		}
		m.State = StateSleeping
		return result.NoError, true
	}
	if player && mc.SummonedCreatures == 0 {
		env.Print(printLevelDebug, "Spieler-Master hat sich eben wieder neu eingeloggt.\n")
		env.StartLogout(c)
		m.State = StateSleeping
		return result.NoError, true
	}
	if absI(c.Position.Z-mc.Position.Z) > 1 || absI(c.Position.X-mc.Position.X) > masterRange ||
		absI(c.Position.Y-mc.Position.Y) > masterRange || c.Position.Z != mc.Position.Z && !player {
		if player {
			env.Print(printLevelDebug, "Spieler-Master ist zu weit entfernt.\n")
			env.StartLogout(c)
			m.State = StateSleeping
			return result.NoError, true
		}
		if res := m.vanish(env); res != result.NoError {
			return res, true
		}
		env.Print(printLevelDebug, "Mutter-Monster ist zu weit entfernt.\n")
		m.State = StateSleeping
		return result.NoError, true
	}
	m.Target = 0
	if !mc.Following {
		m.Target = mc.AttackDest
	}
	if m.Target == 0 || m.Target == c.ID {
		m.Target = m.Master
	}
	return result.NoError, false
}

// checkTarget perde o alvo longe (mais de 10 campos ou outro andar), numa
// zona de proteção, numa casa ou invisível; sem mestre, também ao acaso
// (LoseTarget).
func (m *Monster) checkTarget(env IdleEnv, rd *creature.Race) {
	c := m.Creature
	if m.Target != 0 {
		t := env.GetCreature(m.Target)
		if t == nil || absI(c.Position.X-t.Position.X) > targetRange || absI(c.Position.Y-t.Position.Y) > targetRange ||
			c.Position.Z != t.Position.Z {
			m.Target = 0
		}
		if t != nil {
			p := t.Position
			if env.IsProtectionZone(p.X, p.Y, p.Z) {
				m.Target = 0
			}
			if env.IsHouse(p.X, p.Y, p.Z) {
				m.Target = 0
			}
			if !rd.SeeInvisible && invisible(t) {
				m.Target = 0
			}
		}
		if m.Master == 0 && env.Random(0, 99) < rd.LoseTarget {
			m.Target = 0
		}
	}
}

// search escolhe o alvo entre os jogadores (e os invocados de jogadores) a
// até 12 campos, pela estratégia da raça (sorteada pelas porcentagens):
// o mais perto, o mais fraco, o que mais feriu ou qualquer um; no empate, o
// maior sorteio. Diz se não há ninguém por perto (no mesmo nível: ambos na
// superfície ou a até 2 andares no subsolo).
func (m *Monster) search(env IdleEnv, rd *creature.Race) (alone bool) {
	c := m.Creature
	best, bestRand := int32(-1<<31), int32(0)
	strategy := int32(0)
	r := env.Random(0, 99)
	for k := 0; k <= 2 && r >= rd.Strategy[k]; k++ {
		strategy++
		r -= rd.Strategy[k]
	}
	alone = true
	for _, id := range env.FindCreatures(c) {
		o := env.GetCreature(id)
		if o == nil {
			env.Error("TMonster::IdleStimulus: Kreatur existiert nicht.\n")
			return alone
		}
		if o.Type == creature.TypeMonster {
			om := env.MonsterOf(o)
			if om.Master == 0 {
				continue
			}
			if mc := env.GetCreature(om.Master); mc == nil || mc.Type != creature.TypePlayer {
				continue
			}
		}
		if o.Position.Z > surfaceFloor {
			if uint32(c.Position.Z-o.Position.Z+2) <= 4 {
				alone = false
			}
		} else if c.Position.Z <= surfaceFloor {
			alone = false
		}
		if c.Position.Z != o.Position.Z {
			continue
		}
		if o.Type == creature.TypePlayer && env.CheckRight(o.ID, rightUnpushable) {
			continue
		}
		if !rd.SeeInvisible && invisible(o) {
			continue
		}
		p := o.Position
		if env.IsProtectionZone(p.X, p.Y, p.Z) || env.IsHouse(p.X, p.Y, p.Z) {
			continue
		}
		dx, dy := absI(c.Position.X-p.X), absI(c.Position.Y-p.Y)
		if dx > targetRange || dy > targetRange {
			continue
		}
		var score int32
		switch strategy {
		case 0:
			score = -(dx + dy)
		case 1:
			score = -o.Skills.Skills[skill.NrHitpoints].Get()
		case 2:
			score = env.GetDamageByCreature(c, o.ID)
		case 3:
		default:
			env.Error(fmt.Sprintf("TMonster::IdleStimulus: Unbekannte Strategie %d.\n", strategy))
		}
		rr := env.Random(0, 99)
		if score > best || score == best && rr > bestRand {
			m.Target, best, bestRand = o.ID, score, rr
		}
	}
	return alone
}

// castSpells: cada magia da raça com a chance 1/Delay (o monstro sem mestre
// e fraco só com 1/3 disso) monta o impacto e o lança pela forma; os
// agressivos só com um alvo que não é o mestre.
func (m *Monster) castSpells(env IdleEnv, rd *creature.Race) result.Result {
	c := m.Creature
	var victim *creature.Creature
	if m.Target != 0 {
		victim = env.GetCreature(m.Target)
	}
	for i := range rd.Spells {
		sp := &rd.Spells[i]
		if env.Rand()%sp.Delay != 0 {
			continue
		}
		if m.Master == 0 && m.hp().Get() <= rd.FleeThreshold && env.Random(1, 3) != 1 {
			continue
		}
		ip := sp.ImpactParams
		dmg := func(a, b int32) int32 { return env.ComputeDamage(c, 0, a, b) }
		var impact Impact
		switch sp.Impact {
		case impactDamage:
			impact = env.NewDamageImpact(c, ip[0], dmg(ip[1], ip[2]), true)
		case impactField:
			impact = env.NewFieldImpact(c, ip[0])
		case impactHealing:
			impact = env.NewHealingImpact(c, dmg(ip[0], ip[1]))
		case impactSpeed:
			impact = env.NewSpeedImpact(c, dmg(ip[0], ip[1]), ip[2])
		case impactDrunken:
			impact = env.NewDrunkenImpact(c, dmg(ip[0], ip[1]), ip[2])
		case impactStrength:
			impact = env.NewStrengthImpact(c, ip[0], dmg(ip[1], ip[2]), ip[3])
		case impactOutfit:
			o := creature.Outfit{ID: ip[0], Colors: [4]byte{byte(ip[1]), byte(cDiv256(ip[1])), byte(ip[2]), byte(cDiv256(ip[2]))}}
			o.ObjectType = uint16(o.Colors[0]) | uint16(o.Colors[1])<<8
			impact = env.NewOutfitImpact(c, o, ip[3])
		case impactSummon:
			if m.Master == 0 {
				impact = env.NewSummonImpact(c, ip[0], ip[1])
			}
		}
		if impact == nil {
			continue
		}
		if impact.IsAggressive() && (m.Target == 0 || m.Target == m.Master) {
			continue
		}
		sh := sp.ShapeParams
		var res result.Result
		switch sp.Shape {
		case shapeActor:
			res = env.ActorShapeSpell(c, impact, sh[0])
		case shapeVictim:
			if victim != nil {
				env.RotateTo(c, victim)
				res = env.VictimShapeSpell(c, victim, sh[0], sh[1], impact, sh[2])
			}
		case shapeOrigin:
			res = env.OriginShapeSpell(c, sh[0], impact, sh[1])
		case shapeDestination:
			if victim != nil {
				env.RotateTo(c, victim)
				res = env.DestinationShapeSpell(c, victim, sh[0], sh[1], sh[2], impact, sh[3])
			}
		case shapeAngle:
			if victim != nil {
				env.RotateTo(c, victim)
			}
			res = env.AngleShapeSpell(c, sh[0], sh[1], impact, sh[2])
		}
		if res != result.NoError {
			return res
		}
	}
	return result.NoError
}

// wander tenta até 10 passos ao acaso (um passo que falha volta à posição)
// e anda; depois espera 1 s.
func (m *Monster) wander(env IdleEnv) result.Result {
	c := m.Creature
	x, y := c.Position.X, c.Position.Y
	for try := 1; try <= walkTries; try++ {
		switch env.Rand() % 4 {
		case 0:
			x--
		case 1:
			x++
		case 2:
			y--
		case 3:
			y++
		}
		ok, res := m.MovePossible(x, y, c.Position.Z, true, false, env)
		if res != result.NoError || !ok {
			x, y = c.Position.X, c.Position.Y
			continue
		}
		if r := env.ToDoGo(c, x, y, c.Position.Z, true, maxGoSteps); r != result.NoError {
			env.Error(fmt.Sprintf("TMonster::IdleStimulus: Exception %d.\n", r))
			return result.NoError
		}
		env.ToDoWait(c, idleWait)
		env.ToDoStart(c)
		return result.NoError
	}
	env.ToDoWait(c, idleWait)
	env.ToDoStart(c)
	return result.NoError
}

// attack cuida do alvo: some sem ele; o fraco sem mestre foge; o mestre é
// seguido; senão o ataque. Um RESULT perde o alvo e limpa a fila
// (EXHAUSTED espera; os outros passeiam).
func (m *Monster) attack(env IdleEnv, rd *creature.Race) result.Result {
	c := m.Creature
	t := env.GetCreature(m.Target)
	if t == nil {
		env.Error("TMonster::IdleStimulus: Kreatur existiert nicht.\n")
		m.Target = 0
		return m.wander(env)
	}
	res, walk := m.fight(env, rd, t)
	if res == result.NoError {
		if walk {
			return m.wander(env)
		}
		return result.NoError
	}
	m.Target = 0
	env.ToDoClear(c)
	if res == result.Exhausted {
		env.ToDoWait(c, idleWait)
		env.ToDoStart(c)
		return result.NoError
	}
	return m.wander(env)
}

// fight é o trecho do ataque dentro do catch do original; walk diz que o
// monstro passeia.
func (m *Monster) fight(env IdleEnv, rd *creature.Race, t *creature.Creature) (res result.Result, walk bool) {
	c := m.Creature
	if m.Master == 0 && m.hp().Get() <= rd.FleeThreshold {
		x, y, z, ok := env.SearchFlightField(c.ID, m.Target)
		if !ok {
			return result.NoError, true
		}
		if r := env.ToDoGo(c, x, y, z, true, maxGoSteps); r != result.NoError {
			return r, false
		}
		env.ToDoStart(c)
		return result.NoError, false
	}
	if m.Target == m.Master {
		return m.followMaster(env, t)
	}
	if c.Skills.Skills[skillAttackFlag].Get() > 0 && m.State != StatePanic {
		m.State = stateFlee
	}
	if m.fleeing() {
		env.SetAttackDest(c, m.Target)
		env.SetChaseMode(c, 0)
	}
	if rd.DistanceFighting && m.Target != m.Master &&
		env.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, t.Position.X, t.Position.Y, t.Position.Z, 0) {
		if r := m.keepDistance(env, t); r != result.NoError {
			return r, false
		}
		return m.strike(env)
	}
	env.SetChaseMode(c, 1)
	if uint32(c.Position.X-t.Position.X+1) <= 2 && uint32(c.Position.Y-t.Position.Y+1) <= 2 {
		x, y := c.Position.X, c.Position.Y
		switch env.Rand() % 5 {
		case 0:
			x--
		case 1:
			x++
		case 2:
			y--
		case 3:
			y++
		default:
			x = 1 << 30 // sem passo
		}
		if x != 1<<30 {
			ok, r := m.MovePossible(x, y, c.Position.Z, true, false, env)
			if r != result.NoError {
				return r, false
			}
			if ok && uint32(x-t.Position.X+1) <= 2 && uint32(y-t.Position.Y+1) <= 2 {
				if r := env.ToDoGo(c, x, y, c.Position.Z, true, maxGoSteps); r != result.NoError {
					return r, false
				}
			}
		}
		if m.State == StatePanic {
			m.State = stateFlee
		}
		return m.strike(env)
	}
	if !m.fleeing() {
		if r := env.ToDoGo(c, t.Position.X, t.Position.Y, t.Position.Z, false, chaseSteps); r != result.NoError {
			return r, false
		}
	}
	return m.strike(env)
}

// strike: em fuga (5 ou 6), vira para o alvo e ataca (o erro se o ataque é
// contra o mestre); senão espera 1 s. E a fila recomeça.
func (m *Monster) strike(env IdleEnv) (result.Result, bool) {
	c := m.Creature
	if !m.fleeing() {
		env.ToDoWait(c, idleWait)
		env.ToDoStart(c)
		return result.NoError, false
	}
	env.RotateTo(c, env.GetCreature(m.Target))
	if m.Master != 0 && c.AttackDest == m.Master {
		env.Error(fmt.Sprintf("TMonster::IdleStimulus: %s greift Master %d an (St=%d, T: %d).\n",
			c.Name, c.AttackDest, m.State, m.Target))
	} else if r := env.ToDoAttack(c); r != result.NoError {
		return r, false
	}
	env.ToDoStart(c)
	return result.NoError, false
}

// keepDistance: quem luta de longe e pode atirar fica a 4 campos (foge
// perto demais, anda até 4 longe demais, ou dá um passo ao lado mantendo
// os 4).
func (m *Monster) keepDistance(env IdleEnv, t *creature.Creature) result.Result {
	c := m.Creature
	d := env.ObjectDistance(c.Object, t.Object)
	switch {
	case d <= distanceKeep-1:
		x, y, z, ok := env.SearchFlightField(c.ID, m.Target)
		if !ok {
			env.ToDoWait(c, idleWait)
			return result.NoError
		}
		return env.ToDoGo(c, x, y, z, true, maxGoSteps)
	case d == distanceKeep:
		x, y := c.Position.X, c.Position.Y
		switch env.Rand() % 5 {
		case 0:
			x--
		case 1:
			x++
		case 2:
			y--
		case 3:
			y++
		default:
			env.ToDoWait(c, idleWait)
			return result.NoError
		}
		ok, r := m.MovePossible(x, y, c.Position.Z, true, false, env)
		if r != result.NoError {
			return r
		}
		if ok && max(absI(x-t.Position.X), absI(y-t.Position.Y)) == distanceKeep {
			if r := env.ToDoGo(c, x, y, c.Position.Z, true, maxGoSteps); r != result.NoError {
				return r
			}
		}
		env.ToDoWait(c, idleWait)
		return result.NoError
	default:
		return env.ToDoGo(c, t.Position.X, t.Position.Y, t.Position.Z, false, d-distanceKeep)
	}
}

// followMaster: ao lado do mestre, passeia; a 2 passos, espera; mais longe,
// anda até ele (a 3 passos, depois de esperar).
func (m *Monster) followMaster(env IdleEnv, t *creature.Creature) (result.Result, bool) {
	c := m.Creature
	d := absI(t.Position.X-c.Position.X) + absI(t.Position.Y-c.Position.Y)
	switch {
	case d <= 1:
		return result.NoError, true
	case d == 2:
		env.ToDoWait(c, idleWait)
	default:
		if d == 3 {
			env.ToDoWait(c, idleWait)
		}
		if r := env.ToDoGo(c, t.Position.X, t.Position.Y, t.Position.Z, false, chaseSteps); r != result.NoError {
			return r, false
		}
	}
	env.ToDoStart(c)
	return result.NoError, false
}
