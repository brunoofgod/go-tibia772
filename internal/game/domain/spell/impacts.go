package spell

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// Os impactos das magias (magic.c): o que uma magia faz em cada campo e
// em cada criatura que atinge.

// Impact é o TImpact: o efeito num campo e numa criatura, e se ataca.
// Um erro de uma criatura (a exceção RESULT do original) volta.
//
// origin: TImpact (magic.c)
type Impact interface {
	HandleField(x, y, z int32) result.Result
	HandleCreature(c *creature.Creature) result.Result
	IsAggressive() bool
}

// ImpactEnv é o que os impactos pedem ao resto do jogo.
type ImpactEnv interface {
	creature.CombatEnv
	WorldType() int32
	CheckRight(id uint32, right int32) bool
	IsPeaceful(c *creature.Creature) bool // virtual
	Damage(c, attacker *creature.Creature, damage, kind int32) (int32, result.Result)
	// CreateField (magic.c, fatia dos campos): a exceção é engolida.
	CreateField(x, y, z, fieldType int32, owner uint32, peaceful bool) result.Result
	SearchSummonField(x, y, z *int32, maxDist int32) bool                                  // info.c
	CreateMonster(race, x, y, z, home int32, master uint32, showEffect bool) result.Result // crnonpl.c
}

const (
	worldNoPvP        = 1
	damagePhysical    = 1
	rightInvulnerable = 61 // INVULNERABLE: nada a paralisa nem a embebeda
	minStrengthFactor = -100
	paralyzeOffset    = -20 // abaixo de -100%: o skill vai a -20
	maxDrunkenPower   = 6
	maxRace           = 511
	summonSearchDist  = 2
	nrShielding       = 6
	nrDistance        = 7
	firstMelee        = 8 // espada, clava, machado, punhos
	lastMelee         = 11
	strengthMelee     = 1 // os bits de TStrengthImpact.Skills
	strengthDistance  = 2
	strengthShielding = 4
	nrIllusion        = 16
	nrDrunken         = 20
)

// baseImpact é o TImpact da base: nada nos campos e nas criaturas, e ataca.
type baseImpact struct{}

// origin: TImpact::handleField @0x0808de10 (magic.c)
func (baseImpact) HandleField(x, y, z int32) result.Result { return result.NoError }

// origin: TImpact::handleCreature @0x0808de20 (magic.c)
func (baseImpact) HandleCreature(c *creature.Creature) result.Result { return result.NoError }

// origin: TImpact::isAggressive @0x0808de30 (magic.c)
func (baseImpact) IsAggressive() bool { return true }

// bothPeaceful diz se, num mundo sem PvP, o ator e a vítima são pacíficos
// (e o impacto não vale).
func bothPeaceful(actor, c *creature.Creature, env ImpactEnv) bool {
	return env.WorldType() == worldNoPvP && env.IsPeaceful(actor) && env.IsPeaceful(c)
}

// paralyzeImmune diz se a vítima escapa de um impacto negativo: a raça
// sem paralisia, ou um jogador invulnerável.
func paralyzeImmune(c *creature.Creature, races *creature.Races, env ImpactEnv) bool {
	return races.NoParalyze(c.Race) || c.Type == creature.TypePlayer && env.CheckRight(c.ID, rightInvulnerable)
}

// strengthDelta é o MDAct de um skill com o fator pct: pct% de Act; abaixo
// de -100%, -20 - Act.
func strengthDelta(s *skill.Skill, pct int32) int32 {
	if pct < minStrengthFactor {
		return paralyzeOffset - s.Act
	}
	return pct * s.Act / 100
}

// DamageImpact é o TDamageImpact: o dano de um tipo (o físico, com
// defesa, menos a defesa da vítima).
type DamageImpact struct {
	baseImpact
	m            *Magic
	env          ImpactEnv
	races        *creature.Races
	Actor        *creature.Creature
	Type, Power  int32
	AllowDefense bool
}

// NewDamageImpact cria o impacto (sem ator, o erro).
// origin: TDamageImpact::TDamageImpact @0x0807ee80 (magic.c), @0x0807eee0 (magic.c)
func (m *Magic) NewDamageImpact(actor *creature.Creature, kind, power int32, allowDefense bool, races *creature.Races,
	env ImpactEnv) *DamageImpact {
	if actor == nil {
		m.errorf("TDamageImpact::TDamageImpact: Actor ist NULL.\n")
	}
	return &DamageImpact{m: m, env: env, races: races, Actor: actor, Type: kind, Power: power, AllowDefense: allowDefense}
}

// HandleCreature fere a vítima (não o ator; num mundo sem PvP, não entre
// pacíficos).
// origin: TDamageImpact::handleCreature @0x0807ef40 (magic.c)
func (d *DamageImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		d.m.errorf("TDamageImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	if d.Actor == nil || d.Actor == c || bothPeaceful(d.Actor, c, d.env) {
		return result.NoError
	}
	power := d.Power
	if d.Type == damagePhysical && d.AllowDefense {
		def, res := d.m.Registry.GetDefendDamage(c, d.races, d.env)
		if res != result.NoError {
			return res
		}
		power -= int32(int16(def))
	}
	_, res := d.env.Damage(c, d.Actor, power, d.Type)
	return res
}

// FieldImpact é o TFieldImpact: um campo mágico em cada campo.
type FieldImpact struct {
	baseImpact
	m         *Magic
	env       ImpactEnv
	Actor     *creature.Creature
	FieldType int32
}

// NewFieldImpact cria o impacto (sem ator, o erro).
// origin: TFieldImpact::TFieldImpact @0x0807eff0 (magic.c), @0x0807f030 (magic.c)
func (m *Magic) NewFieldImpact(actor *creature.Creature, fieldType int32, env ImpactEnv) *FieldImpact {
	if actor == nil {
		m.errorf("TFieldImpact::TFieldImpact: Actor ist NULL.\n")
	}
	return &FieldImpact{m: m, env: env, Actor: actor, FieldType: fieldType}
}

// HandleField cria o campo do ator (pacífico num mundo sem PvP); um erro é
// ignorado.
// origin: TFieldImpact::handleField @0x0807f070 (magic.c)
func (f *FieldImpact) HandleField(x, y, z int32) result.Result {
	if f.Actor == nil {
		return result.NoError
	}
	peaceful := f.env.WorldType() == worldNoPvP && f.env.IsPeaceful(f.Actor)
	f.env.CreateField(x, y, z, f.FieldType, f.Actor.ID, peaceful) // catch (...) {}
	return result.NoError
}

// HealingImpact é o THealingImpact: cura (e tira a paralisia); não ataca.
type HealingImpact struct {
	baseImpact
	m     *Magic
	Actor *creature.Creature
	Power int32
}

// NewHealingImpact cria o impacto (sem ator ou com cura negativa, os
// erros).
// origin: THealingImpact::THealingImpact @0x0807f100 (magic.c), @0x0807f170 (magic.c)
func (m *Magic) NewHealingImpact(actor *creature.Creature, power int32) *HealingImpact {
	if actor == nil {
		m.errorf("THealingImpact::THealingImpact: Actor ist NULL.\n")
	}
	if power < 0 {
		name := "(unknown)"
		if actor != nil {
			name = actor.Name
		}
		m.errorf("THealingImpact::THealingImpact: Power ist negativ (Actor: %s).\n", name)
	}
	return &HealingImpact{m: m, Actor: actor, Power: power}
}

// HandleCreature cura uma vítima viva e tira a paralisia (a velocidade
// negativa).
// origin: THealingImpact::handleCreature @0x0807f1e0 (magic.c)
func (h *HealingImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		h.m.errorf("THealingImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	hp := c.Skills.Skills[skill.NrHitpoints]
	if h.Actor == nil || h.Power < 0 || hp.Get() <= 0 {
		return result.NoError
	}
	hp.Change(h.Power)
	if c.Skills.Skills[skill.NrGoStrength].MDAct < 0 {
		c.Skills.SetTimer(skill.NrGoStrength, 0, 0, 0, -1)
	}
	return result.NoError
}

// IsAggressive: a cura não ataca.
// origin: THealingImpact::isAggressive @0x0808de40 (magic.c)
func (h *HealingImpact) IsAggressive() bool { return false }

// SpeedImpact é o TSpeedImpact: a velocidade em pct% por um tempo (negativa:
// paralisia, que não vale contra si, entre pacíficos sem PvP, contra raças
// imunes e jogadores invulneráveis).
type SpeedImpact struct {
	baseImpact
	m                 *Magic
	env               ImpactEnv
	races             *creature.Races
	Actor             *creature.Creature
	Percent, Duration int32
}

// NewSpeedImpact cria o impacto (sem ator, o erro).
// origin: TSpeedImpact::TSpeedImpact @0x0807f290 (magic.c), @0x0807f2e0 (magic.c)
func (m *Magic) NewSpeedImpact(actor *creature.Creature, percent, duration int32, races *creature.Races,
	env ImpactEnv) *SpeedImpact {
	if actor == nil {
		m.errorf("TSpeedImpact::TSpeedImpact: Actor ist NULL.\n")
	}
	return &SpeedImpact{m: m, env: env, races: races, Actor: actor, Percent: percent, Duration: duration}
}

// origin: TSpeedImpact::handleCreature @0x0807f330 (magic.c)
func (s *SpeedImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		s.m.errorf("TSpeedImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	if s.Actor == nil {
		return result.NoError
	}
	if s.Percent < 0 && (s.Actor == c || bothPeaceful(s.Actor, c, s.env) || paralyzeImmune(c, s.races, s.env)) {
		return result.NoError
	}
	g := c.Skills.Skills[skill.NrGoStrength]
	g.SetMDAct(strengthDelta(g, s.Percent))
	c.Skills.SetTimer(skill.NrGoStrength, s.Duration, 1, 1, -1)
	return result.NoError
}

// DrunkenImpact é o TDrunkenImpact: a bebedeira (força até 6) por um tempo,
// se a vítima não está mais bêbada.
type DrunkenImpact struct {
	baseImpact
	m               *Magic
	env             ImpactEnv
	races           *creature.Races
	Actor           *creature.Creature
	Power, Duration int32
}

// NewDrunkenImpact cria o impacto (sem ator, o erro; força acima de 6, o
// erro e 6).
// origin: TDrunkenImpact::TDrunkenImpact @0x0807f480 (magic.c), @0x0807f4f0 (magic.c)
func (m *Magic) NewDrunkenImpact(actor *creature.Creature, power, duration int32, races *creature.Races,
	env ImpactEnv) *DrunkenImpact {
	if actor == nil {
		m.errorf("TDrunkenImpact::TDrunkenImpact: Actor ist NULL.\n")
	}
	if power > maxDrunkenPower {
		m.errorf("TDrunkenImpact::TDrunkenImpact: Power ist zu gro\xdf (%d).\n", power)
		power = maxDrunkenPower
	}
	return &DrunkenImpact{m: m, env: env, races: races, Actor: actor, Power: power, Duration: duration}
}

// origin: TDrunkenImpact::handleCreature @0x0807f560 (magic.c)
func (d *DrunkenImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		d.m.errorf("TDrunkenImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	if d.Actor == nil || d.Actor == c || bothPeaceful(d.Actor, c, d.env) || paralyzeImmune(c, d.races, d.env) {
		return result.NoError
	}
	if c.Skills.Skills[nrDrunken].TimerValue() > d.Power {
		return result.NoError
	}
	c.Skills.SetTimer(nrDrunken, d.Power, d.Duration, d.Duration, -1)
	return result.NoError
}

// StrengthImpact é o TStrengthImpact: os skills de luta (os bits: corpo a
// corpo, distância, escudo) em pct% por um tempo; negativo, como a
// velocidade.
type StrengthImpact struct {
	baseImpact
	m                         *Magic
	env                       ImpactEnv
	races                     *creature.Races
	Actor                     *creature.Creature
	Skills, Percent, Duration int32
}

// NewStrengthImpact cria o impacto (sem ator, o erro).
// origin: TStrengthImpact::TStrengthImpact @0x0807f650 (magic.c), @0x0807f6a0 (magic.c)
func (m *Magic) NewStrengthImpact(actor *creature.Creature, skills, percent, duration int32, races *creature.Races,
	env ImpactEnv) *StrengthImpact {
	if actor == nil {
		m.errorf("TStrengthImpact::TStrengthImpact: Actor ist NULL.\n")
	}
	return &StrengthImpact{m: m, env: env, races: races, Actor: actor, Skills: skills, Percent: percent, Duration: duration}
}

// origin: TStrengthImpact::handleCreature @0x0807f6f0 (magic.c)
func (s *StrengthImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		s.m.errorf("TStrengthImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	if s.Actor == nil {
		return result.NoError
	}
	if s.Percent < 0 && (s.Actor == c || bothPeaceful(s.Actor, c, s.env) || paralyzeImmune(c, s.races, s.env)) {
		return result.NoError
	}
	for nr := int32(nrShielding); nr <= lastMelee; nr++ {
		switch {
		case s.Skills&strengthMelee == 0 && nr >= firstMelee && nr <= lastMelee,
			s.Skills&strengthDistance == 0 && nr == nrDistance,
			s.Skills&strengthShielding == 0 && nr == nrShielding:
			continue
		}
		sk := c.Skills.Skills[nr]
		sk.SetMDAct(strengthDelta(sk, s.Percent))
		c.Skills.SetTimer(uint16(nr), s.Duration, 1, 1, -1)
	}
	return result.NoError
}

// OutfitImpact é o TOutfitImpact: a roupa por um tempo (a ilusão).
type OutfitImpact struct {
	baseImpact
	m        *Magic
	Actor    *creature.Creature
	Outfit   creature.Outfit
	Duration int32
}

// NewOutfitImpact cria o impacto (sem ator, o erro).
// origin: TOutfitImpact::TOutfitImpact @0x0807f890 (magic.c), @0x0807f8f0 (magic.c)
func (m *Magic) NewOutfitImpact(actor *creature.Creature, outfit creature.Outfit, duration int32) *OutfitImpact {
	if actor == nil {
		m.errorf("TOutfitImpact::TOutfitImpact: Actor ist NULL.\n")
	}
	return &OutfitImpact{m: m, Actor: actor, Outfit: outfit, Duration: duration}
}

// HandleCreature veste a vítima.
//
// QUIRK: não confere o ator.
//
// origin: TOutfitImpact::handleCreature @0x0807f950 (magic.c)
func (o *OutfitImpact) HandleCreature(c *creature.Creature) result.Result {
	if c == nil {
		o.m.errorf("TOutfitImpact::handleCreature: Opfer existiert nicht.\n")
		return result.NoError
	}
	c.Outfit = o.Outfit
	c.Skills.SetTimer(nrIllusion, 1, o.Duration, o.Duration, -1)
	return result.NoError
}

// SummonImpact é o TSummonImpact: invoca um monstro da raça num campo livre
// perto, enquanto o ator tem menos que o máximo.
type SummonImpact struct {
	baseImpact
	m         *Magic
	env       ImpactEnv
	Actor     *creature.Creature
	Race, Max int32
}

// NewSummonImpact cria o impacto (sem ator ou com raça fora de 1 a 511, os
// erros).
// origin: TSummonImpact::TSummonImpact @0x0807f9d0 (magic.c), @0x0807fa50 (magic.c)
func (m *Magic) NewSummonImpact(actor *creature.Creature, race, maxSummons int32, env ImpactEnv) *SummonImpact {
	if actor == nil {
		m.errorf("TSummonImpact::TSummonImpact: Actor ist NULL.\n")
	}
	if race < 1 || race > maxRace {
		m.errorf("TSummonImpact::TSummonImpact: Ung\xfcltige Rassennummer %d.\n", race)
	}
	return &SummonImpact{m: m, env: env, Actor: actor, Race: race, Max: maxSummons}
}

// origin: TSummonImpact::handleField @0x0807fad0 (magic.c)
func (s *SummonImpact) HandleField(x, y, z int32) result.Result {
	if s.Actor == nil || s.Race < 1 || s.Race > maxRace || s.Actor.SummonedCreatures >= s.Max {
		return result.NoError
	}
	if !s.env.SearchSummonField(&x, &y, &z, summonSearchDist) {
		return result.NoError
	}
	return s.env.CreateMonster(s.Race, x, y, z, 0, s.Actor.ID, true)
}
