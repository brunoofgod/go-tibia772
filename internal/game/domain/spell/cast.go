package spell

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Conjurar (magic.c): reconhecer a fala, as magias faladas, criar runas e
// usar uma runa.

// SpellParams são os textos da fala (char[11][512] no original): o 0 é a
// sílaba do tipo, os outros as palavras seguintes.
type SpellParams [11]string

const (
	spellLogoutBlock   = 60
	rightAttackInPZ    = 67 // ataca de dentro e para dentro de uma zona protegida
	rightNoRunes       = 69 // não usa runas
	effectRuneMade     = 14
	paramMaxLen        = 99  // uma palavra com 99 letras invalida a fala
	quotedMaxLen       = 509 // o texto entre aspas
	maxParams          = 9
	lastSyllable       = 51
	professionDruid    = 4
	paralyzeRunePct    = -101
	runeManaUnused     = -1 // a cura das runas passa mana -1 (e não gasta)
	spellTypeCharacter = 1
	spellTypeRune      = 2
	spellTypeInstant   = 3
	spellTypeInstant2  = 4
	spellTypeAccount   = 5
)

// SendEnv é o que conjurar pede além de CastEnv: o resultado ao jogador
// (sending.c).
type SendEnv interface {
	CastEnv
	SendResult(p *creature.Creature, res result.Result)
}

// checkCast são as verificações comuns de conjurar: o livro, a conta, o
// nível, o anel e a próxima magia (EXHAUSTED).
func (m *Magic) checkCast(c *creature.Creature, nr int32, env SendEnv) result.Result {
	for _, check := range []func(*creature.Creature, int32, Env) result.Result{m.CheckSpellbook, m.CheckAccount, m.CheckLevel, m.CheckRing} {
		if res := check(c, nr, env); res != result.NoError {
			return res
		}
	}
	if c.EarliestSpellTime > env.Milliseconds() {
		return result.Exhausted
	}
	return result.NoError
}

// CastSpell conjura a magia falada nr (as verificações, a zona protegida
// das que atacam, a magia com os parâmetros dela) e bloqueia a saída
// depois de uma que ataca.
// origin: CastSpell @0x08088a00 (magic.c)
func (m *Magic) CastSpell(id uint32, nr int32, params *SpellParams, races *creature.Races, env SendEnv) result.Result {
	c := m.Registry.Get(id)
	if c == nil {
		m.errorf("CastSpell: Kreatur existiert nicht.\n")
		return result.Error
	}
	if res := m.checkCast(c, nr, env); res != result.NoError {
		return res
	}
	if m.IsAggressiveSpell(nr) && c.Type == creature.TypePlayer && !env.CheckRight(c.ID, rightAttackInPZ) &&
		env.IsProtectionZone(c.Position.X, c.Position.Y, c.Position.Z) {
		return result.ProtectionZone
	}
	if res := m.castSpell(c, nr, params, races, env); res != result.NoError {
		return res
	}
	if m.IsAggressiveSpell(nr) {
		env.BlockLogout(c, spellLogoutBlock, false)
	}
	return result.NoError
}

// castSpell é o despacho de CastSpell: cada magia com os números dela.
func (m *Magic) castSpell(c *creature.Creature, nr int32, params *SpellParams, races *creature.Races, env SendEnv) result.Result {
	if nr < 0 || nr > 95 {
		return result.NoError
	}
	s := &m.Spells[nr]
	mana, soul := s.Mana, s.SoulPoints
	cd := func(a, b int32) int32 { return m.ComputeDamage(c, nr, a, b, env) }
	angle := func(a, b, effect, rng, ang int32, kind uint16) result.Result {
		return m.AngleCombat(c, mana, soul, cd(a, b), effect, rng, ang, kind, races, env)
	}
	mass := func(m2, s2, power, effect, radius int32, kind uint16, missile int32) result.Result {
		return m.MassCombat(c, c.Object, m2, s2, power, effect, radius, kind, missile, races, env)
	}
	switch nr {
	case 1:
		return m.Heal(c, mana, soul, cd(20, 10), env)
	case 2:
		return m.Heal(c, mana, soul, cd(40, 20), env)
	case 3:
		return m.Heal(c, mana, soul, cd(250, 50), env)
	case 6:
		return m.MagicGoStrength(c, c, mana, soul, 30, 3, races, env)
	case 39:
		return m.MagicGoStrength(c, c, mana, soul, 70, 2, races, env)
	case 9:
		return m.SummonCreatureByName(c, mana, &params[3], false, races, env)
	case 10:
		return m.Enlight(c, mana, soul, 6, 500, env)
	case 11:
		return m.Enlight(c, mana, soul, 8, 1000, env)
	case 75:
		return m.Enlight(c, mana, soul, 9, 2000, env)
	case 13:
		return angle(150, 50, 11, 5, 30, 8)
	case 19:
		return angle(30, 10, 7, 4, 45, 4)
	case 22:
		return angle(60, 20, 6, 5, 0, 8)
	case 23:
		return angle(120, 80, 6, 8, 0, 8)
	case 87:
		return angle(45, 10, 18, 1, 0, 1)
	case 88:
		return angle(45, 10, 11, 1, 0, 8)
	case 89:
		return angle(45, 10, 7, 1, 0, 4)
	case 20:
		return m.FindPerson(c, mana, soul, &params[2], env)
	case 24:
		return mass(mana, soul, cd(250, 50), 5, 6, 1, 4)
	case 56:
		return mass(mana, soul, cd(200, 50), 9, 8, 32, 0)
	case 80:
		power := cd(80, 20)
		lvl := c.Skills.Skills[skill.NrLevel]
		power = lvl.Get() * power / 25 // o nível × 4%
		return mass(4*lvl.Get(), 0, power, 10, 2, 1, 0)
	case 29:
		return m.NegatePoison(c, mana, soul, c, env)
	case 38:
		return m.CreatureIllusion(c, mana, soul, &params[4], 200, races, env)
	case 42:
		return m.CreateFood(c, mana, soul, env)
	case 44:
		return m.Shielding(c, mana, soul, 200, env)
	case 45:
		return m.Invisibility(c, mana, soul, 200, env)
	case 48:
		return m.CreateArrows(c, mana, soul, 1, 5, env)
	case 49:
		return m.CreateArrows(c, mana, soul, 2, 3, env)
	case 51:
		return m.CreateArrows(c, mana, soul, 0, 10, env)
	case 79:
		return m.CreateArrows(c, mana, soul, 3, 5, env)
	case 95:
		return m.CreateArrows(c, mana, soul, 4, 1, env)
	case 76:
		return m.MagicRope(c, mana, soul, env)
	case 81:
		return m.MagicClimbing(c, mana, soul, &params[3], env)
	case 82:
		return m.MassHeal(c, c.Object, mana, soul, cd(200, 40), 4, env)
	case 84:
		return m.HealFriend(c, &params[3], mana, soul, cd(120, 40), env)
	case 85:
		return m.MassRaiseDead(c, c.Object, mana, soul, 4, env)
	case 90:
		return m.CancelInvisibility(c, c.Object, mana, soul, 4, env)
	case 92:
		cat := env.Catalog()
		to := cat.NewType(0x5a, 0x39)
		from := cat.NewType(0x5a, 0x19)
		return m.EnchantObject(c, mana, soul, from, to, env)
	case 93:
		return m.Challenge(c, mana, soul, 2, env)
	case 94:
		return m.CreateFieldAhead(c, mana, soul, FieldRushwood, env)
	}
	return result.NoError
}

// RuneSpell faz runas: cada runa em branco numa das mãos (a direita
// primeiro) vira a runa da magia nr, com as cargas dela, gastando a mana de
// cada vez; nenhuma, MAGICITEM. Um erro na mão esquerda depois de a
// direita dar certo é engolido.
// origin: RuneSpell @0x08089500 (magic.c)
func (m *Magic) RuneSpell(id uint32, nr int32, env SendEnv) result.Result {
	c := m.Registry.Get(id)
	if c == nil {
		m.errorf("RuneSpell: Kreatur existiert nicht.\n")
		return result.Error
	}
	s := &m.Spells[nr]
	if s.RuneGr == 0 {
		m.errorf("RuneSpell: Spell %d ist Runenspruch, hat aber keine Rune.\n", nr)
		return result.Error
	}
	right, left := env.BodyObject(id, bodyRightHand), env.BodyObject(id, bodyLeftHand)
	if res := m.checkCast(c, nr, env); res != result.NoError {
		return res
	}
	st, cat := m.Store, env.Catalog()
	blank := func(obj world.Object) bool {
		return st.Exists(obj) && st.Type(obj).ID() == cat.SpecialObject(item.MeaningRuneBlank).ID()
	}
	make1 := func(obj world.Object) result.Result {
		if res := m.CheckMana(c, s.Mana, s.SoulPoints, fieldDelay, env); res != result.NoError {
			return res
		}
		return env.ChangeType(obj, cat.NewType(s.RuneGr, s.RuneNr), uint32(s.Amount))
	}
	made := false
	if blank(right) {
		if res := make1(right); res != result.NoError {
			return res
		}
		made = true
	}
	if blank(left) {
		if res := make1(left); res != result.NoError {
			if !made { // catch (RESULT): só se a direita deu certo
				return res
			}
		} else {
			made = true
		}
	}
	if !made {
		return result.MagicItem
	}
	env.ObjectEffect(c.Object, effectRuneMade)
	return result.NoError
}

// spellFailed é o fim de uma magia que lançou o RESULT res: o efeito 3
// (não com ERROR) e o resultado ao jogador.
func (m *Magic) spellFailed(id uint32, p *creature.Creature, res result.Result, env SendEnv) {
	if res != result.Error {
		m.SpellFailed(id, env)
	}
	if p != nil {
		env.SendResult(p, res)
	}
}

// CheckForSpell reconhece uma fala de magia: o tipo pelas duas primeiras
// letras (nenhum, 0); as palavras seguintes (até 9; entre aspas, um texto
// com espaços) viram sílabas, ou parâmetros (6) as que não são; a magia
// que casa (nenhuma, 0; uma palavra com 99 letras, 0) é conjurada pelo
// tipo. Devolve o tipo, ou −tipo se a magia lançou um RESULT (que vira o
// efeito e o resultado ao jogador).
// origin: CheckForSpell @0x08089e80 (magic.c)
func (m *Magic) CheckForSpell(id uint32, talk *string, races *creature.Races, env SendEnv) int32 {
	kind := TypeOfSpell(talk)
	if kind == 0 {
		return 0
	}
	var params SpellParams
	var syl [maxParams + 2]byte
	params[0], syl[0] = SpellSyllable[kind], byte(kind)
	in := *talk
	pos, eof := 2, false
	for i := 1; ; {
		if eof {
			break
		}
		for pos < len(in) && text.IsSpace(int32(in[pos])) {
			pos++
		}
		var word string
		if pos >= len(in) {
			eof = true // o peek no fim
		} else if in[pos] == '"' {
			pos++
			start := pos
			for pos < len(in) && in[pos] != '"' && pos-start < quotedMaxLen {
				pos++
			}
			word = in[start:pos]
			if pos >= len(in) {
				eof = true
			} else if word != "" {
				pos++ // a aspa do fim (ou a letra depois de 509)
			}
		} else {
			start := pos
			for pos < len(in) && in[pos] != ' ' && pos-start < paramMaxLen {
				pos++
			}
			word = in[start:pos]
			if pos >= len(in) {
				eof = true
			}
			if len(word) == paramMaxLen {
				return 0
			}
		}
		if word == "" {
			break
		}
		params[i] = word
		for k := 1; k <= lastSyllable && k < len(SpellSyllable); k++ {
			if text.CompareFold(word, SpellSyllable[k], -1) == 0 {
				syl[i] = byte(k)
			}
		}
		if syl[i] == 0 {
			syl[i] = syllableParam
		}
		i++
		syl[i], params[i] = 0, ""
		if i > maxParams {
			break
		}
	}
	var formula [maxSyllables]byte
	copy(formula[:], syl[:maxSyllables])
	nr := m.FindSpell(formula)
	if nr == 0 {
		return 0
	}
	var res result.Result
	switch kind {
	case spellTypeCharacter:
		res = m.CharacterRightSpell(id, nr, &params, races, env)
	case spellTypeRune:
		res = m.RuneSpell(id, nr, env)
	case spellTypeInstant, spellTypeInstant2:
		res = m.CastSpell(id, nr, &params, races, env)
	case spellTypeAccount:
		res = m.AccountRightSpell(id, nr, &params, env)
	}
	if res != result.NoError {
		m.spellFailed(id, env.GetPlayer(id), res, env)
		return -kind
	}
	return kind
}

// runeVictim escolhe a criatura da runa no campo do alvo: uma runa que
// ataca fica com a última que não é o próprio jogador (ou a primeira, se
// só há ele); as outras ficam com o próprio jogador, ou a primeira.
func (m *Magic) runeVictim(p *creature.Creature, nr int32, target *world.Object) *creature.Creature {
	st := m.Store
	var victim *creature.Creature
	if st.Type(*target).IsCreature() {
		victim = m.Registry.GetByObject(*target)
	}
	aggressive := m.IsAggressiveSpell(nr)
	for obj := st.FirstInContainer(st.Container(*target)); obj != world.None; obj = st.Next(obj) {
		if !st.Type(obj).IsCreature() {
			continue
		}
		self := st.CreatureID(obj) == p.ID
		if aggressive && (victim == nil || !self) {
			*target, victim = obj, m.Registry.GetByObject(obj)
		}
		if !m.IsAggressiveSpell(nr) && (victim == nil || self) {
			*target, victim = obj, m.Registry.GetByObject(obj)
		}
	}
	return victim
}

// UseMagicItem usa a runa rune no alvo target: a magia da runa, a criatura
// do campo, o nível mágico, a próxima magia, a zona protegida e o chão das
// que atacam, a magia com os números dela, uma carga a menos e o bloqueio
// da saída. Um RESULT da magia vira o efeito e o resultado ao jogador.
// origin: UseMagicItem @0x0808a6c0 (magic.c)
func (m *Magic) UseMagicItem(id uint32, rune, target world.Object, races *creature.Races, env SendEnv) result.Result {
	st := m.Store
	p := env.GetPlayer(id)
	switch {
	case p == nil:
		m.errorf("UseMagicItem: Kreatur existiert nicht.\n")
		return result.Error
	case !st.Exists(rune):
		m.errorf("UseMagicItem: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	case !st.Exists(target):
		m.errorf("UseMagicItem: \xdcbergebenes Ziel existiert nicht (Objekt %d).\n", st.Type(rune).ID())
		return result.Error
	}
	if env.CheckRight(p.ID, rightNoRunes) {
		return result.NotUsable
	}
	nr := m.FindRuneSpell(rune, env)
	if nr == 0 {
		m.errorf("UseMagicItem: F\xfcr Objekt %d existiert kein Spruch.\n", st.Type(rune).ID())
		return result.Error
	}
	victim := m.runeVictim(p, nr, &target)
	if res := m.CheckRuneLevel(p, nr, env); res != result.NoError {
		return res
	}
	x, y, z := env.ObjectCoordinates(target)
	if p.EarliestSpellTime > env.Milliseconds() {
		return result.Exhausted
	}
	if m.IsAggressiveSpell(nr) && !env.CheckRight(p.ID, rightAttackInPZ) &&
		(env.IsProtectionZone(p.Position.X, p.Position.Y, p.Position.Z) || env.IsProtectionZone(x, y, z)) {
		return result.ProtectionZone
	}
	if m.IsAggressiveSpell(nr) && st.Type(st.Container(target)).ID() != item.MapContainer {
		return result.NoRoom
	}
	res := m.useRune(p, nr, victim, target, races, env)
	if res == result.NoError && st.Exists(rune) {
		res = m.DeleteRune(rune, env)
	}
	if res != result.NoError { // catch (RESULT)
		m.spellFailed(id, p, res, env)
		return result.NoError
	}
	if m.IsAggressiveSpell(nr) {
		env.BlockLogout(p, spellLogoutBlock, false)
	}
	return result.NoError
}

// useRune é o despacho de UseMagicItem: cada runa com os números dela.
func (m *Magic) useRune(p *creature.Creature, nr int32, victim *creature.Creature, target world.Object, races *creature.Races,
	env SendEnv) result.Result {
	cd := func(a, b int32) int32 { return m.ComputeDamage(p, nr, a, b, env) }
	combat := func(power, effect, missile int32, kind uint16) result.Result {
		return m.Combat(p, target, 0, 0, power, effect, missile, kind, races, env)
	}
	mass := func(power, effect, radius int32, kind uint16, missile int32) result.Result {
		return m.MassCombat(p, target, 0, 0, power, effect, radius, kind, missile, races, env)
	}
	needVictim := func() bool { return victim != nil }
	switch nr {
	case 4, 5:
		if !needVictim() {
			return result.NoCreature
		}
		var power int32
		if nr == 4 {
			power = cd(70, 30)
		} else {
			power = cd(250, 0)
		}
		return m.Heal(victim, runeManaUnused, 0, power, env)
	case 7:
		return combat(cd(15, 5), 6, 4, 8)
	case 8:
		return combat(cd(30, 10), 6, 4, 8)
	case 12:
		if !needVictim() {
			return result.NoCreature
		}
		return m.Convince(p, victim, races, env)
	case 14:
		return m.ObjectIllusion(p, 0, 0, target, 200, env)
	case 15:
		return mass(cd(20, 5), 7, 3, 4, 4)
	case 16:
		return mass(cd(50, 15), 7, 4, 4, 4)
	case 17:
		return m.MassCreateField(p, target, 0, 0, FieldFire, 3, env)
	case 18:
		return mass(cd(60, 40), 5, 1, 1, 4)
	case 21:
		return combat(cd(150, 20), 18, 11, 1)
	case 25:
		return m.CreateFieldRune(p, target, 0, 0, FieldFire, env)
	case 26:
		return m.CreateFieldRune(p, target, 0, 0, FieldPoison, env)
	case 27:
		return m.CreateFieldRune(p, target, 0, 0, FieldEnergy, env)
	case 28:
		return m.CreateFieldWall(p, target, 0, 0, FieldFire, 2, env)
	case 30:
		return m.DeleteField(p, target, 0, 0, env)
	case 31:
		if !needVictim() {
			return result.NoCreature
		}
		return m.NegatePoison(p, 0, 0, victim, env)
	case 32:
		return m.CreateFieldWall(p, target, 0, 0, FieldPoison, 2, env)
	case 33:
		return m.CreateFieldWall(p, target, 0, 0, FieldEnergy, 3, env)
	case 50:
		return combat(cd(120, 20), 16, 4, 64)
	case 54:
		if !needVictim() {
			return result.NoCreature
		}
		if env.EffectiveProfession(p) != professionDruid {
			return result.NotUsable
		}
		s := &m.Spells[nr]
		return m.MagicGoStrength(p, victim, s.Mana, s.SoulPoints, paralyzeRunePct, 1, races, env)
	case 55:
		return m.MassCreateField(p, target, 0, 0, FieldEnergy, 3, env)
	case 77:
		return combat(cd(70, 20), 17, 5, 32)
	case 78:
		return m.CleanupField(p, target, 0, 0, env)
	case 83:
		return m.RaiseDead(p, target, 0, 0, env)
	case 86:
		return m.CreateFieldRune(p, target, 0, 0, FieldMagicWall, env)
	case 91:
		return m.MassCreateField(p, target, 0, 0, FieldPoison, 3, env)
	}
	m.errorf("UseMagicItem: Spell %d noch nicht implementiert.\n", nr)
	return result.Error
}
