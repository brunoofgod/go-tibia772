package spell

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// As verificações antes de uma magia (magic.c): o livro, a conta, o nível,
// o nível mágico, o objeto mágico, os jogadores atingidos e a mana; e o
// dano pelo nível.

// Spell é uma entrada de SpellList (36 bytes).
//
// origin: TSpellList (magic.c)
type Spell struct {
	Syllable       [10]byte // as sílabas da fórmula (SpellSyllable; 0 no fim, 6 um parâmetro)
	RuneGr, RuneNr byte     // o tipo da runa, no formato antigo
	Comment        string   // o que o livro mostra
	Level          uint16   // o nível para conjurar
	RuneLevel      uint16   // o nível mágico para usar a runa
	Flags          uint16   // FlagAggressive, FlagPremium, FlagCapFactor, FlagMinFactor
	Mana           int32
	SoulPoints     int32
	Amount         int32 // as cargas de uma runa nova
}

// Os bits de Spell.Flags.
const (
	FlagAggressive = 1 // ataca (a zona de proteção e o PvP a barram)
	FlagPremium    = 2 // só contas premium
	FlagCapFactor  = 4 // o fator do dano (nível) vai até 100
	FlagMinFactor  = 8 // e pelo menos 100
)

// MaxSpell é o maior número de magia.
const MaxSpell = 255

// Os direitos (RIGHT) que as verificações conferem.
const (
	rightPremium       = 0  // PREMIUM_ACCOUNT
	rightUnlimitedMana = 62 // sem gastar mana nem alma
	rightAllSpells     = 64 // conhece todas, sem nível nem objeto
)

// Log é onde vão os erros.
type Log interface{ Error(text string) }

// Env é o que as verificações pedem ao resto do jogo.
type Env interface {
	CheckRight(id uint32, right int32) bool
	SpellKnown(p *creature.Creature, nr int32) bool                         // TPlayer::SpellKnown
	IsAttackJustified(p *creature.Creature, victim uint32) bool             // TPlayer
	CountInventoryObjects(id uint32, t item.ObjectType, value uint32) int32 // info.c
	WorldType() int32
	Milliseconds() uint32
	Rand() kernel.RandomSource
}

// Magic é o estado do magic.c: a lista das magias e o mapa.
type Magic struct {
	Spells   [MaxSpell + 1]Spell // SpellList
	Circles  [NumCircles]Circle  // os anéis (circles.dat)
	Store    *world.Store
	Registry *creature.Registry
	Log      Log
}

func (m *Magic) errorf(format string, args ...any) { m.Log.Error(fmt.Sprintf(format, args...)) }

// Direction é a direção (1 a 8, 0 sem deslocamento) de dx/dy, em oitavos:
// pela tangente (dy·256/dx) contra 0,4 e 2,4.
// origin: Direction @0x0807e530 (magic.c)
func Direction(dx, dy int32) int32 {
	if dx == 0 {
		switch {
		case dy == 0:
			return 0
		case dy > 0:
			return 7
		}
		return 3
	}
	r := dy << 8 / dx
	var d int32
	switch {
	case r < -618:
		d = 3
	case r < -106:
		d = 2
	case r <= 105:
		d = 1
	case r <= 617:
		d = 8
	default:
		d = 7
	}
	if dx < 0 {
		d += 4
	}
	if d >= 9 {
		d -= 8
	}
	return d
}

// CheckSpellbook confere se o jogador conhece a magia (SPELLUNKNOWN).
// origin: CheckSpellbook @0x0807e5c0 (magic.c)
func (m *Magic) CheckSpellbook(c *creature.Creature, nr int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckSpellbook: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || env.CheckRight(c.ID, rightAllSpells) || env.SpellKnown(c, nr) {
		return result.NoError
	}
	return result.SpellUnknown
}

// CheckAccount confere se a magia premium é de uma conta premium.
// origin: CheckAccount @0x0807e670 (magic.c)
func (m *Magic) CheckAccount(c *creature.Creature, nr int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckAccount: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if nr < 1 || nr > MaxSpell {
		m.errorf("CheckAccount: Ung\xfcltige Spruchnummer %d.\n", nr)
		return result.Error
	}
	if c.Type != creature.TypePlayer || m.Spells[nr].Flags&FlagPremium == 0 || env.CheckRight(c.ID, rightPremium) {
		return result.NoError
	}
	return result.NoPremiumAccount
}

// CheckLevel confere o nível do jogador para a magia.
//
// QUIRK: o número da magia não é conferido.
//
// origin: CheckLevel @0x0807e740 (magic.c)
func (m *Magic) CheckLevel(c *creature.Creature, nr int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckLevel: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || env.CheckRight(c.ID, rightAllSpells) {
		return result.NoError
	}
	need := int32(m.Spells[nr].Level)
	s := c.Skills.Skills[skill.NrLevel]
	if s == nil {
		m.errorf("CheckLevel: Kein Skill LEVEL.\n")
		return result.Error
	}
	if need > s.Get() {
		return result.LowLevel
	}
	return result.NoError
}

// CheckRuneLevel confere o nível mágico do jogador para a runa.
//
// QUIRK: o erro sem o skill diz CheckLevel.
//
// origin: CheckRuneLevel @0x0807e820 (magic.c)
func (m *Magic) CheckRuneLevel(c *creature.Creature, nr int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckRuneLevel: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || env.CheckRight(c.ID, rightAllSpells) {
		return result.NoError
	}
	need := int32(m.Spells[nr].RuneLevel)
	s := c.Skills.Skills[skill.NrMagicLevel]
	if s == nil {
		m.errorf("CheckLevel: Kein Skill MAGLEVEL.\n")
		return result.Error
	}
	if need > s.Get() {
		return result.LowMagicLevel
	}
	return result.NoError
}

// CheckMagicItem confere se o jogador carrega um objeto do tipo t.
// origin: CheckMagicItem @0x0807e900 (magic.c)
func (m *Magic) CheckMagicItem(c *creature.Creature, t item.ObjectType, env Env) result.Result {
	if c == nil {
		m.errorf("CheckMagicObject: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || env.CheckRight(c.ID, rightAllSpells) ||
		env.CountInventoryObjects(c.ID, t, 0) != 0 {
		return result.NoError
	}
	return result.MagicItem
}

// CheckRing não confere nada: só pergunta o direito de um jogador.
// origin: CheckRing @0x0807e9e0 (magic.c)
func (m *Magic) CheckRing(c *creature.Creature, nr int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckRing: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type == creature.TypePlayer {
		env.CheckRight(c.ID, rightAllSpells) // o resultado é jogado fora
	}
	return result.NoError
}

// CheckAffectedPlayers confere, para um jogador em modo seguro num mundo
// normal, se a magia no campo x/y/z atingiria outro jogador sem
// justificativa (SECUREMODE).
// origin: CheckAffectedPlayers @0x0807ea70 (magic.c)
func (m *Magic) CheckAffectedPlayers(c *creature.Creature, x, y, z int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckAffectedPlayers: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || c.SecureMode == 0 || env.WorldType() != 0 {
		return result.NoError
	}
	st := m.Store
	for obj := st.FirstObject(x, y, z); obj != world.None; obj = st.Next(obj) {
		if !st.Type(obj).IsCreature() {
			continue
		}
		id := st.CreatureID(obj)
		if creature.IsPlayerID(id) && id != c.ID && !env.IsAttackJustified(c, id) {
			return result.SecureMode
		}
	}
	return result.NoError
}

// CheckMana gasta a mana e a alma de um jogador (sem elas, NOTENOUGHMANA e
// NOTENOUGHSOULPOINTS; com o direito, não gasta) e marca a próxima magia;
// a mana gasta vira experiência do nível mágico. Com mana negativa, ou
// fora de jogadores, nada.
// origin: CheckMana @0x0807ebd0 (magic.c)
func (m *Magic) CheckMana(c *creature.Creature, mana, soul, delay int32, env Env) result.Result {
	if c == nil {
		m.errorf("CheckMana: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer || mana < 0 {
		return result.NoError
	}
	sm, ss := c.Skills.Skills[skill.NrMana], c.Skills.Skills[skill.NrSoulpoints]
	if sm == nil {
		m.errorf("CheckMana: Kein Skill MANA!\n")
		return result.Error
	}
	if ss == nil {
		m.errorf("CheckMana: Kein Skill SOULPOINTS!\n")
		return result.Error
	}
	if !env.CheckRight(c.ID, rightUnlimitedMana) {
		if mana > sm.Get() {
			return result.NotEnoughMana
		}
		if soul > ss.Get() {
			return result.NotEnoughSoulPoints
		}
		sm.Change(-mana)
		ss.Change(-soul)
	}
	if mana > 0 {
		c.Skills.Skills[skill.NrMagicLevel].Increase(mana)
	}
	if next := env.Milliseconds() + uint32(delay); c.EarliestSpellTime < next {
		c.EarliestSpellTime = next
	}
	return result.NoError
}

// ComputeDamage é o dano da magia nr (com uma variação sorteada): para
// jogadores, multiplicado por (2·nível + 3·nível mágico)/100, com o teto e
// o piso de 100 que a magia pede.
// origin: ComputeDamage @0x0807ed50 (magic.c)
func (m *Magic) ComputeDamage(c *creature.Creature, nr, damage, variation int32, env Env) int32 {
	if variation != 0 {
		damage += kernel.RandomBetween(env.Rand(), -variation, variation)
	}
	if c == nil || c.Type != creature.TypePlayer {
		return damage
	}
	f := 2*c.Skills.Skills[skill.NrLevel].Get() + 3*c.Skills.Skills[skill.NrMagicLevel].Get()
	if nr != 0 {
		flags := m.Spells[nr].Flags
		if flags&FlagCapFactor != 0 && f > 100 {
			f = 100
		}
		if flags&FlagMinFactor != 0 && f < 100 {
			f = 100
		}
	}
	return damage * f / 100
}

// IsAggressiveSpell diz se a magia ataca.
// origin: IsAggressiveSpell @0x0807ee30 (magic.c)
func (m *Magic) IsAggressiveSpell(nr int32) bool {
	if nr < 1 || nr > MaxSpell {
		m.errorf("IsAggressiveSpell: Ung\xfcltige Spruchnummer %d.\n", nr)
		return false
	}
	return m.Spells[nr].Flags&FlagAggressive != 0
}
