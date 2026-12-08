package spell

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// As magias de informação e de administração (magic.c): achar um jogador,
// a posição, os valores de missão, o conhecimento, a vocação, as listas da
// casa, expulsar um convidado, a porta com nome, as punições (que viraram
// o diálogo do Ctrl+Y), expulsar um jogador e mandá-lo ao templo.

// AdminEnv é o que as magias de administração pedem: as de mudar, o
// jogador (crplayer.c), as casas (houses.c), a lista para editar
// (sending.c) e a saída (crmain.c).
type AdminEnv interface {
	ChangeEnv
	RealProfession(p *creature.Creature) uint8 // TPlayer::GetRealProfession
	QuestValue(p *creature.Creature, nr int32) int32
	SetQuestValue(p *creature.Creature, nr, value int32)
	ClearProfession(p *creature.Creature)
	SetProfession(p *creature.Creature, prof uint8)
	// os textos para editar (houses.c), com o RESULT que eles lançam
	// (NOTACCESSIBLE para quem não pode editar)
	ShowGuestList(house uint16, p *creature.Creature) (string, result.Result)
	ShowSubownerList(house uint16, p *creature.Creature) (string, result.Result)
	ShowNameDoor(door world.Object, p *creature.Creature) (string, result.Result)
	SendEditList(p *creature.Creature, kind uint8, id uint32, text string)
	KickGuest(house uint16, host, guest *creature.Creature) result.Result
	StartLogout(c *creature.Creature, force, stopNow bool)
}

const (
	rightKick           = 7
	rightHomeTeleport   = 8
	rightProfession     = 73
	rightPosition       = 57
	rightQuest          = 79
	messageInfo         = 22
	messagePosition     = 19
	maxQuest            = 499
	maxSkillNr          = 24
	nearDistance        = 4
	farDistance         = 99
	veryFarDistance     = 250
	editGuests          = 1
	editSubowners       = 2
	editNameDoor        = 3
	effectKick          = 15
	sexMale, sexFemale  = 1, 2
	profPromoted        = 10
	maxUnpromotedProf   = 9
	disabledSpellDialog = "Spell is not available any more. Press Ctrl+Y for the dialog."
)

// directionNames são os nomes das direções 1 a 8 de Direction.
var directionNames = [9]string{"", "east", "north-east", "north", "north-west", "west", "south-west", "south", "south-east"}

// playerOnly confere o ator das magias dos jogadores.
func (m *Magic) playerOnly(fn string, actor *creature.Creature) result.Result {
	if actor == nil {
		m.errorf("%s: Ung\xfcltige Kreatur \xfcbergeben.\n", fn)
		return result.Error
	}
	if actor.Type != creature.TypePlayer {
		m.errorf("%s: Zauberspruch kann nur von Spielern angewendet werden.\n", fn)
		return result.Error
	}
	return result.NoError
}

// identifyAny é o IdentifyPlayer dos administradores que só tratam -1 e -2.
func identifyAny(actor *creature.Creature, name string, env AdminEnv) (*creature.Creature, result.Result) {
	code, p := env.IdentifyPlayer(name, false, !env.CheckRight(actor.ID, rightIgnoreGM))
	switch code {
	case -1:
		return nil, result.PlayerNotOnline
	case -2:
		return nil, result.NameAmbiguous
	}
	return p, result.NoError
}

// FindPerson diz onde está um jogador: perto (a até 4 campos), acima, abaixo
// ou do lado; mais longe, a direção, e o andar até 99 campos; depois, longe
// ou muito longe (a partir de 251).
// origin: FindPerson @0x08086950 (magic.c)
func (m *Magic) FindPerson(actor *creature.Creature, mana, soul int32, name *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("FindPerson: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("FindPerson: Ung\xfcltiger Name \xfcbergeben.\n")
		return result.Error
	}
	if res := m.playerOnly("FindPerson", actor); res != result.NoError {
		return res
	}
	p, res := identifyAny(actor, *name, env)
	if res != result.NoError {
		return res
	}
	if p == nil {
		m.errorf("FindPerson: Opp ist NULL.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	a, f := actor.Position, p.Position
	d := max(absInt32(f.X-a.X), absInt32(f.Y-a.Y))
	var msg string
	if d <= nearDistance {
		switch {
		case f.Z < a.Z:
			msg = fmt.Sprintf("%s is above you.", p.Name)
		case f.Z > a.Z:
			msg = fmt.Sprintf("%s is below you.", p.Name)
		default:
			msg = fmt.Sprintf("%s is standing next to you.", p.Name)
		}
	} else {
		dir := Direction(f.X-a.X, f.Y-a.Y)
		if dir < 1 || dir > 8 {
			m.errorf("FindPerson: Richtung ist Null.\n")
			return result.Error
		}
		where := directionNames[dir]
		switch {
		case d > farDistance:
			very := ""
			if d > veryFarDistance {
				very = "very "
			}
			msg = fmt.Sprintf("%s is %sfar to the %s.", p.Name, very, where)
		case f.Z < a.Z:
			msg = fmt.Sprintf("%s is on a higher level to the %s.", p.Name, where)
		case f.Z > a.Z:
			msg = fmt.Sprintf("%s is on a lower level to the %s.", p.Name, where)
		default:
			msg = fmt.Sprintf("%s is to the %s.", p.Name, where)
		}
	}
	env.SendMessage(actor, messageInfo, msg)
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// GetPosition mostra ao administrador a posição dele (o direito 57).
// origin: GetPosition @0x08086cd0 (magic.c)
func (m *Magic) GetPosition(actor *creature.Creature, env AdminEnv) result.Result {
	if res := m.playerOnly("GetPosition", actor); res != result.NoError {
		return res
	}
	if env.CheckRight(actor.ID, rightPosition) {
		a := actor.Position
		env.SendMessage(actor, messagePosition, fmt.Sprintf("Your position is [%d,%d,%d].", a.X, a.Y, a.Z))
	}
	return result.NoError
}

// GetQuestValue mostra um valor de missão (0 a 499; o direito 79).
// QUIRK: o parâmetro NULL só registra o erro, sem exceção.
// origin: GetQuestValue @0x08086db0 (magic.c)
func (m *Magic) GetQuestValue(actor *creature.Creature, param *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("GetQuestValue: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if param == nil {
		m.errorf("GetQuestValue: Param ist NULL.\n")
		return result.NoError
	}
	if res := m.playerOnly("GetQuestValue", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightQuest) {
		return result.NoError
	}
	nr := strtol(*param)
	if nr < 0 || nr > maxQuest {
		env.SendMessage(actor, messageFailure, "Invalid quest number.")
		return result.NoError
	}
	v := env.QuestValue(actor, nr)
	env.SendMessage(actor, messageInfo, fmt.Sprintf("Quest value %d is %d.", nr, v))
	return result.NoError
}

// SetQuestValue muda um valor de missão (0 a 499; o direito 79).
// QUIRK: os parâmetros NULL só registram o erro, sem exceção.
// origin: SetQuestValue @0x08086f00 (magic.c)
func (m *Magic) SetQuestValue(actor *creature.Creature, param1, param2 *string, env AdminEnv) result.Result {
	switch {
	case actor == nil:
		m.errorf("SetQuestValue: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	case param1 == nil:
		m.errorf("SetQuestValue: Param1 ist NULL.\n")
		return result.NoError
	case param2 == nil:
		m.errorf("SetQuestValue: Param2 ist NULL.\n")
		return result.NoError
	}
	if res := m.playerOnly("SetQuestValue", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightQuest) {
		return result.NoError
	}
	nr, v := strtol(*param1), strtol(*param2)
	if nr < 0 || nr > maxQuest {
		env.SendMessage(actor, messageFailure, "Invalid quest number.")
		return result.NoError
	}
	env.SetQuestValue(actor, nr, v)
	env.SendMessage(actor, messageInfo, fmt.Sprintf("Quest value %d set to %d.", nr, v))
	return result.NoError
}

// ClearQuestValues zera os 500 valores de missão (o direito 79).
// origin: ClearQuestValues @0x080870a0 (magic.c)
func (m *Magic) ClearQuestValues(actor *creature.Creature, env AdminEnv) result.Result {
	if res := m.playerOnly("ClearQuestValues", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightQuest) {
		return result.NoError
	}
	for nr := int32(0); nr <= maxQuest; nr++ {
		env.SetQuestValue(actor, nr, 0)
	}
	env.SendMessage(actor, messageInfo, "All quest values deleted.")
	return result.NoError
}

// CreateKnowledge dá experiência (o direito 79): só param1, positivo, ao
// nível; senão param2 (positivo) ao skill param1 (0 a 24).
// origin: CreateKnowledge @0x08087190 (magic.c)
func (m *Magic) CreateKnowledge(actor *creature.Creature, param1, param2 *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("CreateKnowledge: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if param1 == nil {
		m.errorf("CreateKnowledge: Ung\xfcltiger Parameter 1 \xfcbergeben.\n")
		return result.Error
	}
	if res := m.playerOnly("CreateKnowledge", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightQuest) {
		return result.NoError
	}
	nr := strtol(*param1)
	amount := int32(0)
	if param2 != nil {
		amount = strtol(*param2)
	}
	if nr > 0 && param2 == nil {
		actor.Skills.Skills[0].Increase(nr)
	} else {
		if uint32(nr) > maxSkillNr || amount <= 0 {
			return result.NoError
		}
		actor.Skills.Skills[nr].Increase(amount)
	}
	env.ObjectEffect(actor.Object, effectCreate)
	return result.NoError
}

// ChangeProfession muda o sexo ou a vocação do administrador (o direito
// 73): male, female, none, knight, paladin, sorcerer, druid ou promote (só
// de uma vocação não promovida). Outro texto, nada.
// origin: ChangeProfession @0x080872f0 (magic.c)
func (m *Magic) ChangeProfession(actor *creature.Creature, param *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("ChangeProfession: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if param == nil {
		m.errorf("ChangeProfession: Ung\xfcltigen Parameter \xfcbergeben.\n")
		return result.Error
	}
	if res := m.playerOnly("ChangeProfession", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightProfession) {
		return result.NoError
	}
	is := func(w string) bool { return text.CompareFold(*param, w, -1) == 0 }
	profs := map[string]uint8{"knight": 1, "paladin": 2, "sorcerer": 3, "druid": 4}
	switch {
	case is("male"):
		actor.Sex = sexMale
	case is("female"):
		actor.Sex = sexFemale
	case is("none"):
		env.ClearProfession(actor)
	default:
		done := false
		for _, w := range []string{"knight", "paladin", "sorcerer", "druid"} {
			if is(w) {
				env.ClearProfession(actor)
				env.SetProfession(actor, profs[w])
				done = true
				break
			}
		}
		if !done {
			if !is("promote") {
				return result.NoError
			}
			if prof := env.RealProfession(actor); prof == 0 || env.RealProfession(actor) > maxUnpromotedProf {
				return result.NoError
			}
			env.SetProfession(actor, profPromoted)
		}
	}
	env.ObjectEffect(actor.Object, effectHeal)
	return result.NoError
}

// editHouseList manda ao jogador numa casa a lista kind para editar (fora
// de uma casa, NOTACCESSIBLE).
func (m *Magic) editHouseList(fn string, actor *creature.Creature, kind uint8, show func(uint16, *creature.Creature) (string, result.Result),
	env AdminEnv) result.Result {
	if res := m.playerOnly(fn, actor); res != result.NoError {
		return res
	}
	a := actor.Position
	house := m.Store.HouseID(a.X, a.Y, a.Z)
	if house == 0 {
		return result.NotAccessible
	}
	text, res := show(house, actor)
	if res != result.NoError {
		return res
	}
	env.SendEditList(actor, kind, uint32(house), text)
	return result.NoError
}

// EditGuests manda a lista de convidados da casa em que o jogador está.
// origin: EditGuests @0x08087550 (magic.c)
func (m *Magic) EditGuests(actor *creature.Creature, env AdminEnv) result.Result {
	return m.editHouseList("EditGuests", actor, editGuests, env.ShowGuestList, env)
}

// EditSubowners manda a lista de subdonos da casa em que o jogador está.
// origin: EditSubowners @0x08087660 (magic.c)
func (m *Magic) EditSubowners(actor *creature.Creature, env AdminEnv) result.Result {
	return m.editHouseList("EditSubowners", actor, editSubowners, env.ShowSubownerList, env)
}

// KickGuest expulsa da casa dele um jogador (fora de uma casa,
// NOTACCESSIBLE).
// origin: KickGuest(TCreature*, char*) @0x08087770 (magic.c)
func (m *Magic) KickGuest(actor *creature.Creature, name *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("KickGuest(magic): Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("KickGuest(magic): Ung\xfcltigen Gast \xfcbergeben.\n")
		return result.Error
	}
	if res := m.playerOnly("KickGuest(magic)", actor); res != result.NoError {
		return res
	}
	guest, res := identifyAny(actor, *name, env)
	if res != result.NoError {
		return res
	}
	g := guest.Position
	house := m.Store.HouseID(g.X, g.Y, g.Z)
	if house == 0 {
		return result.NotAccessible
	}
	return env.KickGuest(house, actor, guest)
}

// nameDoor é a primeira porta com nome do campo.
func (m *Magic) nameDoor(x, y, z int32) world.Object {
	st := m.Store
	obj := st.FirstObject(x, y, z)
	for obj != world.None && !st.Type(obj).HasFlag(item.FlagNameDoor) {
		obj = st.Next(obj)
	}
	return obj
}

// EditNameDoor manda a lista da porta com nome no campo do jogador ou no da
// frente (nenhuma, o print e NOTACCESSIBLE).
// origin: EditNameDoor @0x080878d0 (magic.c)
func (m *Magic) EditNameDoor(actor *creature.Creature, env AdminEnv) result.Result {
	if res := m.playerOnly("EditNameDoor", actor); res != result.NoError {
		return res
	}
	a := actor.Position
	door := m.nameDoor(a.X, a.Y, a.Z)
	if door == world.None {
		x, y, z, _ := ahead(actor)
		door = m.nameDoor(x, y, z)
	}
	if door == world.None {
		env.Print(printKill, "Keine NameDoor gefunden.\n")
		return result.NotAccessible
	}
	text, res := env.ShowNameDoor(door, actor)
	if res != result.NoError {
		return res
	}
	env.SendEditList(actor, editNameDoor, uint32(door), text)
	return result.NoError
}

// disabledSpell é uma punição que virou o diálogo do Ctrl+Y: confere o ator,
// o nome e o motivo, e manda a mensagem msg.
func (m *Magic) disabledSpell(fn, players, reasonText string, actor *creature.Creature, name, reason *string, msg string,
	env AdminEnv) result.Result {
	switch {
	case actor == nil:
		m.errorf("%s: Ung\xfcltige Kreatur \xfcbergeben.\n", fn)
	case name == nil:
		m.errorf("%s: Ung\xfcltiger Name \xfcbergeben.\n", fn)
	case reason == nil:
		m.errorf("%s: %s \xfcbergeben.\n", fn, reasonText)
	case actor.Type != creature.TypePlayer:
		m.errorf("%s: Zauberspruch kann nur von %s angewendet werden.\n", fn, players)
	default:
		env.SendMessage(actor, messageFailure, msg)
		return result.NoError
	}
	return result.Error
}

const reasonText = "Ung\xfcltiger Grund"

// Notation é a anotação (agora no diálogo).
// origin: Notation @0x08087b80 (magic.c)
func (m *Magic) Notation(actor *creature.Creature, name, comment *string, env AdminEnv) result.Result {
	return m.disabledSpell("Notation", "Spielern", "Ung\xfcltige Bemerkung", actor, name, comment, disabledSpellDialog, env)
}

// NameLock é o bloqueio do nome (agora no diálogo).
// origin: NameLock @0x08087c40 (magic.c)
func (m *Magic) NameLock(actor *creature.Creature, name *string, env AdminEnv) result.Result {
	return m.disabledSpell("NameLock", "Spielern", "", actor, name, name, disabledSpellDialog, env)
}

// BanishAccount é o banimento da conta (agora no diálogo).
// origin: BanishAccount @0x08087ce0 (magic.c)
func (m *Magic) BanishAccount(actor *creature.Creature, name *string, days int32, reason *string, env AdminEnv) result.Result {
	return m.disabledSpell("BanishAccount", "Spielern", reasonText, actor, name, reason, disabledSpellDialog, env)
}

// DeleteAccount é apagar a conta (agora no diálogo).
// origin: DeleteAccount @0x08087da0 (magic.c)
func (m *Magic) DeleteAccount(actor *creature.Creature, name, reason *string, env AdminEnv) result.Result {
	return m.disabledSpell("DeleteAccount", "Spielern", reasonText, actor, name, reason, disabledSpellDialog, env)
}

// BanishCharacter é o banimento do personagem (agora no diálogo).
// origin: BanishCharacter @0x08087e60 (magic.c)
func (m *Magic) BanishCharacter(actor *creature.Creature, name *string, days int32, reason *string, env AdminEnv) result.Result {
	return m.disabledSpell("BanishCharacter", "Spielern", reasonText, actor, name, reason, disabledSpellDialog, env)
}

// DeleteCharacter é apagar o personagem (agora no diálogo).
// origin: DeleteCharacter @0x08087f20 (magic.c)
func (m *Magic) DeleteCharacter(actor *creature.Creature, name, reason *string, env AdminEnv) result.Result {
	return m.disabledSpell("DeleteCharacter", "Spielern", reasonText, actor, name, reason, disabledSpellDialog, env)
}

// IPBanishment é o banimento do IP (agora no diálogo).
// origin: IPBanishment @0x08087fe0 (magic.c)
func (m *Magic) IPBanishment(actor *creature.Creature, name, reason *string, env AdminEnv) result.Result {
	return m.disabledSpell("IPBanishment", "Spielern", reasonText, actor, name, reason, disabledSpellDialog, env)
}

// SetNameRule é a regra de nomes (desligada).
// origin: SetNameRule @0x080880a0 (magic.c)
func (m *Magic) SetNameRule(actor *creature.Creature, name *string, env AdminEnv) result.Result {
	return m.disabledSpell("SetNameRule", "Spieler", "", actor, name, name, "Spell is not available any more.", env)
}

// KickPlayer expulsa um jogador do jogo (o direito 7), com o efeito, a
// mensagem ao administrador e o log.
// origin: KickPlayer @0x08088140 (magic.c)
func (m *Magic) KickPlayer(actor *creature.Creature, name *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("KickPlayer: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("KickPlayer: Ung\xfcltiger Name \xfcbergeben.\n")
		return result.Error
	}
	if res := m.playerOnly("KickPlayer", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightKick) {
		return result.NoError
	}
	p, res := identifyAny(actor, *name, env)
	if res != result.NoError {
		return res
	}
	env.ObjectEffect(p.Object, effectKick)
	env.StartLogout(p, true, true)
	env.SendMessage(actor, messageInfo, fmt.Sprintf("Player %s kicked out of the game.", p.Name))
	env.Log("banish", fmt.Sprintf("%s kickt %s.\n", actor.Name, p.Name))
	return result.NoError
}

// HomeTeleport manda um jogador ao templo dele (o direito 8), com os
// efeitos, a mensagem e o log.
// origin: HomeTeleport @0x080882f0 (magic.c)
func (m *Magic) HomeTeleport(actor *creature.Creature, name *string, env AdminEnv) result.Result {
	if actor == nil {
		m.errorf("HomeTeleport: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil || *name == "" {
		m.errorf("HomeTeleport: Name existiert nicht.\n")
		return result.Error
	}
	if res := m.playerOnly("HomeTeleport", actor); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightHomeTeleport) {
		return result.NoError
	}
	p, res := identifyAny(actor, *name, env)
	if res != result.NoError {
		return res
	}
	obj := p.Object
	env.ObjectEffect(obj, effectPoff)
	s := p.Start
	if res := env.Move(0, obj, env.MapContainerAt(s.X, s.Y, s.Z), -1, false, world.None); res != result.NoError {
		return res
	}
	env.ObjectEffect(obj, effectHeal)
	env.SendMessage(actor, messageInfo, fmt.Sprintf("Player %s has been moved to the temple.", p.Name))
	env.Log("banish", fmt.Sprintf("%s teleportiert %s zum Tempel.\n", actor.Name, p.Name))
	return result.NoError
}
