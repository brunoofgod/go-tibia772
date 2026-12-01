package spell

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// O apoio de conjurar (magic.c): o efeito da magia que falhou, as magias
// dos direitos (dos administradores), achar a magia pelas sílabas ou pela
// runa, a fórmula, o livro de magias, gastar uma runa e beber uma poção.

// CastEnv é o que conjurar pede: as magias de administração e o jogador
// de um ID (crplayer.c).
type CastEnv interface {
	AdminEnv
	GetPlayer(id uint32) *creature.Creature // GetPlayer: o jogador, ou nil
}

// SpellSyllable são as sílabas das fórmulas (6 bytes cada no original).
//
// Não reproduzido: uma sílaba acima de 40 lê o que vem depois da tabela no
// original; aqui, o Go entra em pânico (as magias usam só estas).
//
// origin: SpellSyllable (magic.c)
var SpellSyllable = [...]string{"", "al", "ad", "ex", "ut", "om", "para", "ana", "evo", "ori", "mort", "lux", "liber",
	"vita", "flam", "pox", "hur", "moe", "ani", "ina", "eta", "amo", "hora", "gran", "cogni", "res", "mas", "vis", "som",
	"aqua", "frigo", "tera", "ura", "sio", "grav", "ito", "pan", "vid", "isa", "iva", "con"}

const (
	syllableParam   = 6 // a sílaba que é um parâmetro
	firstSpellType  = 1 // TypeOfSpell: al, ad, ex, ut, om
	lastSpellType   = 5
	maxSyllables    = 10
	maxWildcards    = 100
	maxSpellbookLvl = 60
	liquidMana      = 10
	liquidLife      = 11
	instanceLiquid  = item.InstanceContainerLiquidType
	instanceCharges = item.InstanceCharges
	spellGreatLight = 9 // o livro mostra "var" na mana
	spellUltimate   = 12
	spellMagicRope  = 80 // o livro mostra "4*Level"
	effectKillAll   = 18 // o efeito da magia 101
)

// SpellFailed é o efeito da magia que falhou no ator.
// origin: SpellFailed @0x08088520 (magic.c)
func (m *Magic) SpellFailed(id uint32, env CastEnv) {
	c := m.Registry.Get(id)
	if c == nil {
		m.errorf("SpellFailed: Kreatur existiert nicht.\n")
		return
	}
	env.ObjectEffect(c.Object, effectPoff)
}

// CharacterRightSpell são as magias dos direitos de personagem, só de
// jogadores: os parâmetros são os textos 2 a 5 da fala.
// origin: CharacterRightSpell @0x08088570 (magic.c)
func (m *Magic) CharacterRightSpell(id uint32, nr int32, params *SpellParams, races *creature.Races, env CastEnv) result.Result {
	c := m.Registry.Get(id)
	if c == nil {
		m.errorf("CharacterRightSpell: Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer {
		return result.NoError
	}
	p := func(k int) *string { return &params[k] }
	switch nr {
	case 34:
		return m.CreateThing(c, p(2), p(3), env)
	case 35:
		return m.CreateThing(c, p(2), nil, env)
	case 37:
		return m.Teleport(c, p(2), env)
	case 40:
		return m.CreateKnowledge(c, p(3), nil, env)
	case 41:
		return m.ChangeData(c, p(2), env)
	case 46:
		return m.CreateKnowledge(c, p(3), p(4), env)
	case 47:
		return m.TeleportToCreature(c, p(3), env)
	case 52:
		return m.TeleportPlayerToMe(c, p(3), env)
	case 53:
		return m.SummonCreatureByName(c, 0, p(3), true, races, env)
	case 58:
		return m.GetPosition(c, env)
	case 63:
		return m.CreateMoney(c, p(3), env)
	case 64:
		return m.ChangeProfession(c, p(3), env)
	case 71:
		return m.EditGuests(c, env)
	case 72:
		return m.EditSubowners(c, env)
	case 73:
		return m.KickGuest(c, p(3), env)
	case 74:
		return m.EditNameDoor(c, env)
	case 96:
		return m.GetQuestValue(c, p(3), env)
	case 97:
		return m.SetQuestValue(c, p(3), p(4), env)
	case 98:
		return m.CleanupFieldAhead(c, env)
	case 99:
		return m.MagicClimbingCommand(c, p(3), env)
	case 100:
		return m.ClearQuestValues(c, env)
	case 101:
		return m.KillAllMonsters(c, effectKillAll, 2, env)
	case 102:
		return m.StartMonsterraid(c, p(4), env)
	}
	return result.NoError
}

// AccountRightSpell são as magias dos direitos de conta, só de jogadores.
// origin: AccountRightSpell @0x080887f0 (magic.c)
func (m *Magic) AccountRightSpell(id uint32, nr int32, params *SpellParams, env CastEnv) result.Result {
	c := m.Registry.Get(id)
	if c == nil {
		m.errorf("AccountRightSpell: Kreatur existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer {
		return result.NoError
	}
	p := func(k int) *string { return &params[k] }
	switch nr {
	case 57:
		return m.BanishAccount(c, p(3), strtol(params[4]), p(5), env)
	case 60:
		return m.HomeTeleport(c, p(2), env)
	case 61:
		return m.DeleteAccount(c, p(4), p(5), env)
	case 62:
		return m.SetNameRule(c, p(2), env)
	case 65:
		return m.Notation(c, p(2), p(3), env)
	case 66:
		return m.NameLock(c, p(3), env)
	case 67:
		return m.KickPlayer(c, p(2), env)
	case 68:
		return m.DeleteCharacter(c, p(4), p(5), env)
	case 69:
		return m.IPBanishment(c, p(3), p(4), env)
	case 70:
		return m.BanishCharacter(c, p(3), strtol(params[4]), p(5), env)
	}
	return result.NoError
}

// TypeOfSpell é o tipo da fala pelas duas primeiras letras (al, ad, ex,
// ut, om: 1 a 5), ou 0.
// origin: TypeOfSpell @0x08089850 (magic.c)
func TypeOfSpell(s *string) int32 {
	if s == nil {
		return 0
	}
	for k := int32(firstSpellType); k <= lastSpellType; k++ {
		if text.CompareFold(*s, SpellSyllable[k], 2) == 0 {
			return k
		}
	}
	return 0
}

// FindSpell é a magia de sílabas syl: a que casa (a sílaba 6 casa com
// qualquer uma, mas não com o fim) com menos parâmetros, a primeira no
// empate; nenhuma, 0. Uma fórmula de 10 sílabas sem fim não casa.
// origin: FindSpell(unsigned char*) @0x080898a0 (magic.c)
func (m *Magic) FindSpell(syl [maxSyllables]byte) int32 {
	found, best := int32(0), int32(maxWildcards)
	for nr := int32(1); nr <= MaxSpell; nr++ {
		s := &m.Spells[nr].Syllable
		wild := int32(0)
		for i := 0; i < maxSyllables; i++ {
			c := s[i]
			if c == syllableParam {
				if syl[i] == 0 {
					break
				}
				wild++
			} else if c != syl[i] {
				break
			}
			if c == 0 {
				if wild < best {
					best, found = wild, nr
				}
				break
			}
		}
	}
	return found
}

// FindRuneSpell é a magia da runa obj (a primeira com aquele tipo); nada,
// 0 (com o erro se obj não existe ou não é runa).
// origin: FindSpell(Object) @0x08089940 (magic.c)
func (m *Magic) FindRuneSpell(obj world.Object, env CastEnv) int32 {
	st := m.Store
	if !st.Exists(obj) {
		m.errorf("FindSpell: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	t := st.Type(obj)
	if !t.HasFlag(item.FlagRune) {
		m.errorf("FindSpell: \xdcbergebenes Objekt ist nicht magisch.\n")
		return 0
	}
	cat := env.Catalog()
	for nr := int32(1); nr <= MaxSpell; nr++ {
		s := &m.Spells[nr]
		if t.ID() == cat.NewType(s.RuneGr, s.RuneNr).ID() {
			return nr
		}
	}
	return 0
}

// SpellString é a fórmula da magia nr: as duas primeiras sílabas juntas,
// as outras separadas por espaço.
// origin: GetSpellString @0x08089a20 (magic.c)
func (m *Magic) SpellString(nr int32) string {
	if nr < 1 || nr > MaxSpell {
		m.errorf("GetSpellString: Ung\xfcltige Zauberspruchnummer %d.\n", nr)
		return ""
	}
	var b strings.Builder
	for i, syl := range m.Spells[nr].Syllable {
		t := SpellSyllable[syl]
		if t == "" {
			break
		}
		b.WriteString(t)
		if i > 0 {
			b.WriteByte(' ')
		}
	}
	s := b.String()
	if s != "" {
		s = s[:len(s)-1]
	}
	return s
}

// MagicItemDescription é a fórmula e o nível mágico da runa obj (vazios se
// não é uma runa com magia, com o erro).
// origin: GetMagicItemDescription @0x08089ad0 (magic.c)
func (m *Magic) MagicItemDescription(obj world.Object, env CastEnv) (string, int32) {
	st := m.Store
	if !st.Exists(obj) {
		m.errorf("GetMagicItemDescription: \xdcbergebenes Objekt existiert nicht.\n")
		return "", 0
	}
	if !st.Type(obj).HasFlag(item.FlagRune) {
		m.errorf("GetMagicItemDescription: \xdcbergebenes Objekt ist nicht magisch.\n")
		return "", 0
	}
	nr := m.FindRuneSpell(obj, env)
	if nr == 0 {
		m.errorf("GetMagicItemDescription: Objekt %d hat keinen Zauberspruch.\n", st.Type(obj).ID())
		return "", 0
	}
	return m.SpellString(nr), int32(m.Spells[nr].RuneLevel)
}

// Spellbook é o livro de magias do jogador id: por nível (1 a 60), as que
// ele conhece, com a fórmula, o comentário e a mana.
// origin: GetSpellbook @0x08089bb0 (magic.c)
func (m *Magic) Spellbook(id uint32, env CastEnv) string {
	p := env.GetPlayer(id)
	if p == nil {
		m.errorf("GetSpellbook: Spieler existiert nicht.\n")
		return ""
	}
	var b strings.Builder
	for lvl := uint16(1); lvl <= maxSpellbookLvl; lvl++ {
		first := true
		for nr := int32(1); nr <= MaxSpell; nr++ {
			s := &m.Spells[nr]
			if s.Level != lvl || !env.SpellKnown(p, nr) {
				continue
			}
			if first {
				fmt.Fprintf(&b, "Spells for Level %d\n", lvl)
				first = false
			}
			f := m.SpellString(nr)
			if len(f) <= 1 {
				m.errorf("GetSpellbook: Zauberspruch %d hat keine Zauberformel.\n", nr)
				continue
			}
			b.WriteString("  " + f)
			if s.Comment != "" {
				b.WriteString(" - " + s.Comment)
				switch nr {
				case spellMagicRope:
					b.WriteString(" : 4*Level")
				case spellGreatLight, spellUltimate:
					b.WriteString(" : var")
				default:
					fmt.Fprintf(&b, " : %d", s.Mana)
				}
			}
			b.WriteByte('\n')
		}
		if !first {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// SpellLevel é o nível da magia nr (inválida: o erro e 1).
// origin: GetSpellLevel @0x08089e40 (magic.c)
func (m *Magic) SpellLevel(nr int32) int32 {
	if nr < 1 || nr > MaxSpell {
		m.errorf("GetSpellLevel: Ung\xfcltige Spruchnummer %d.\n", nr)
		return 1
	}
	return int32(m.Spells[nr].Level)
}

// DeleteRune gasta uma carga da runa (a última a apaga).
// origin: DeleteRune @0x0808a5f0 (magic.c)
func (m *Magic) DeleteRune(obj world.Object, env CastEnv) result.Result {
	st := m.Store
	if !st.Exists(obj) {
		m.errorf("DeleteRune: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if n := st.Attribute(obj, instanceCharges); n > 1 {
		return env.Change(obj, instanceCharges, n-1)
	}
	return env.Delete(obj, -1)
}

// DrinkPotion é beber a poção de mana (100 ± 50 de mana) ou de vida (50 ±
// 25 de cura) do recipiente obj, que fica vazio.
// origin: DrinkPotion @0x0808b330 (magic.c)
func (m *Magic) DrinkPotion(id uint32, obj world.Object, env CastEnv) result.Result {
	p := env.GetPlayer(id)
	st := m.Store
	switch {
	case p == nil:
		m.errorf("DrinkPotion: Kreatur existiert nicht.\n")
		return result.Error
	case !st.Exists(obj):
		m.errorf("DrinkPotion: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	case !st.Type(obj).HasFlag(item.FlagLiquidContainer):
		m.errorf("DrinkPotion: \xdcbergebenes Objekt ist kein Fl\xfcssigkeitscontainer.\n")
		return result.Error
	}
	var res result.Result
	switch st.Attribute(obj, instanceLiquid) {
	case liquidMana:
		res = m.RefreshMana(p, 0, 0, m.ComputeDamage(nil, 0, 100, 50, env), env)
	case liquidLife:
		res = m.Heal(p, 0, 0, m.ComputeDamage(nil, 0, 50, 25, env), env)
	default:
		m.errorf("DrinkPotion: Objekt enth\xe4lt keinen Zaubertrank.\n")
		return result.Error
	}
	if res != result.NoError {
		return res
	}
	return env.Change(obj, instanceLiquid, 0)
}
