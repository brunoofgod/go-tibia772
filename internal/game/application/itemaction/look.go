package itemaction

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Olhar um objeto ou uma criatura (operate.c): o texto que o jogador recebe.

// HouseNames são a casa de um campo (GetHouseID, map.c) e o nome e o dono
// dela (houses.c); ok = false é o NULL do original.
type HouseNames interface {
	HouseID(x, y, z int32) uint16
	Name(id uint16) (string, bool)
	OwnerName(id uint16) (string, bool)
}

// Looker monta o texto de Look: o Operator e as portas para as casas, os
// direitos (CheckRight) e a descrição de uma runa (GetMagicItemDescription,
// de magic.c: o nome da magia e o nível mágico, 0 sem nível).
type Looker struct {
	Op                   *Operator
	Houses               HouseNames
	CheckRight           func(id uint32, right int32) bool
	MagicItemDescription func(obj world.Object) (spell string, level int32)
}

const (
	lookMode        = 0x16 // o modo da mensagem
	rightShowKeys   = 75   // o direito de ver os números das portas
	lookShortBuffer = 50   // snprintf dos pedaços do texto da criatura
	lookGuildBuffer = 200
	lookLineBuffer  = 500
)

// clip é o snprintf(buf, size, ...): no máximo size-1 bytes.
func clip(s string, size int) string {
	if len(s) > size-1 {
		return s[:size-1]
	}
	return s
}

// Look manda ao jogador cr o que ele vê em obj.
// origin: Look @0x08094930 (operate.c)
func (l *Looker) Look(cr uint32, obj world.Object) result.Result {
	o := l.Op
	st := o.Store
	p := o.player(cr)
	if p == nil {
		o.errorf("Look: Kreatur existiert nicht.\n")
		return result.Error
	}
	if !st.Exists(obj) {
		o.errorf("Look: Objekt existiert nicht.\n")
		return result.Error
	}
	conn := o.Conn(&p.Creature)
	t := st.Type(obj)
	if t.IsCreature() {
		c := o.Registry.GetByObject(obj)
		if c == nil {
			o.errorf("Look: Object %d hat keine Kreatur!\n", t.ID())
			return result.NoError
		}
		if c.Type != creature.TypePlayer {
			o.Send.SendMessage(conn, lookMode, fmt.Sprintf("You see %s.", c.Name))
			return result.NoError
		}
		l.lookPlayer(cr, obj, c, conn)
		return result.NoError
	}
	l.lookObject(cr, obj, p, conn)
	return result.NoError
}

func (l *Looker) lookPlayer(cr uint32, obj world.Object, c *creature.Creature, conn any) {
	o := l.Op
	q := o.Player(c)
	self := o.Store.CreatureID(obj) == cr
	name := "yourself"
	if !self {
		level := int32(1)
		if c.Skills != nil && c.Skills.Skills[skill.NrLevel] != nil {
			level = c.Skills.Skills[skill.NrLevel].Get()
		}
		name = clip(fmt.Sprintf("%s (Level %d)", c.Name, level), lookShortBuffer)
	}
	pronoun := "He"
	if q.Sex == 2 {
		pronoun = "She"
	}
	prof := int32(q.ActiveProfession())
	var vocation string
	switch {
	case self && prof == 0:
		vocation = "You have no vocation"
	case self:
		vocation = clip("You are "+player.ProfessionName(prof, true, false, o.Log), lookShortBuffer)
	case prof == 0:
		vocation = clip(pronoun+" has no vocation", lookShortBuffer)
	default:
		vocation = clip(pronoun+" is "+player.ProfessionName(prof, true, false, o.Log), lookShortBuffer)
	}
	guild := ""
	if q.Guild != "" {
		if self {
			guild = "You are "
		} else {
			guild = clip(pronoun+" is ", lookGuildBuffer)
		}
		if q.Rank != "" {
			guild += q.Rank
		} else {
			guild += "a member"
		}
		guild += " of the " + q.Guild
		if q.Title != "" {
			guild += " (" + q.Title + ")"
		}
	}
	if guild != "" {
		o.Send.SendMessage(conn, lookMode, fmt.Sprintf("You see %s. %s. %s.", name, vocation, guild))
	} else {
		o.Send.SendMessage(conn, lookMode, fmt.Sprintf("You see %s. %s.", name, vocation))
	}
}

// professionNames são os nomes do "It can only be wielded by", do bit 1 ao
// 5 (o 5 é o bit 0: sem vocação).
var professionNames = [6]string{"", "knights", "paladins", "sorcerers", "druids", "players without vocation"}

func (l *Looker) lookObject(cr uint32, obj world.Object, p *player.Player, conn any) {
	o := l.Op
	st, info := o.Store, o.Info
	t := st.Type(obj)
	s := "You see " + info.Name(obj)
	attr := func(a item.InstanceAttribute) uint32 { return st.Attribute(obj, a) }
	if t.HasFlag(item.FlagLevelDoor) {
		s += fmt.Sprintf(" for level %d", attr(item.InstanceDoorLevel))
	}
	if t.HasFlag(item.FlagContainer) {
		s += fmt.Sprintf(" (Vol:%d)", t.Attribute(item.AttrCapacity))
	}
	if t.HasFlag(item.FlagWeapon) {
		s += fmt.Sprintf(" (Atk:%d Def:%d)", t.Attribute(item.AttrWeaponAttackValue), t.Attribute(item.AttrWeaponDefendValue))
	}
	if t.HasFlag(item.FlagThrow) {
		s += fmt.Sprintf(" (Atk:%d Def:%d)", t.Attribute(item.AttrThrowAttackValue), t.Attribute(item.AttrThrowDefendValue))
	}
	if t.HasFlag(item.FlagShield) {
		s += fmt.Sprintf(" (Def:%d)", t.Attribute(item.AttrShieldDefendValue))
	}
	if t.HasFlag(item.FlagArmor) {
		s += fmt.Sprintf(" (Arm:%d)", t.Attribute(item.AttrArmorValue))
	}
	if t.HasFlag(item.FlagKey) {
		s += fmt.Sprintf(" (Key:%04d)", int32(attr(item.InstanceKeyNumber)))
	}
	if t.HasFlag(item.FlagKeyDoor) && l.CheckRight(p.ID, rightShowKeys) {
		s += fmt.Sprintf(" (Door:%04d)", int32(attr(item.InstanceKeyholeNumber)))
	}
	if t.HasFlag(item.FlagShowDetail) {
		switch {
		case t.HasFlag(item.FlagWearOut) && t.Attribute(item.AttrTotalUses) > 1:
			plural := "s"
			if attr(item.InstanceRemainingUses) == 1 {
				plural = ""
			}
			s += fmt.Sprintf(" that has %d charge%s left", int32(attr(item.InstanceRemainingUses)), plural)
		case t.HasFlag(item.FlagExpire) || t.HasFlag(item.FlagExpireStop):
			var secs uint32
			if t.HasFlag(item.FlagExpire) {
				secs = uint32(st.CronInfo(obj, false))
			} else {
				secs = attr(item.InstanceSavedExpireTime)
			}
			if minutes := int32((secs + 59) / 60); minutes > 0 {
				plural := "s"
				if minutes == 1 {
					plural = ""
				}
				s += fmt.Sprintf(" that has energy for %d minute%s left", minutes, plural)
			} else {
				s += " that is brand-new"
			}
		default:
			o.errorf("Look: Objekt %d hat Flag SHOWDETAIL, aber weder WEAROUT noch EXPIRE.\n", t.ID())
		}
	}
	if t.HasFlag(item.FlagRestrictLevel) || t.HasFlag(item.FlagRestrictProfession) {
		s += ".\nIt can only be wielded by "
		who := "players"
		if t.HasFlag(item.FlagRestrictProfession) {
			who = ""
			mask, n := t.Attribute(item.AttrProfessions), 0
			for k := 5; k > 0; k-- {
				bit := uint32(1) << k
				if k == 5 {
					bit = 1
				}
				if mask&bit == 0 {
					continue
				}
				var rest string
				switch {
				case n == 1:
					rest = " and " + who
				case n > 1:
					rest = ", " + who
				}
				who = professionNames[k] + rest
				n++
			}
		}
		if t.HasFlag(item.FlagRestrictLevel) {
			who += fmt.Sprintf(" of level %d or higher", int32(t.Attribute(item.AttrMinimumLevel)))
		}
		s += who
	}
	if t.HasFlag(item.FlagRune) {
		spell, level := l.MagicItemDescription(obj)
		if level != 0 {
			s += fmt.Sprintf(" for magic level %d", level)
		}
		s += ". It's an \"" + spell + "\"-spell" + fmt.Sprintf(" (%dx)", int32(attr(item.InstanceCharges)))
	}
	if t.HasFlag(item.FlagBed) && attr(item.InstanceTextString) != 0 {
		name, _ := st.Text(attr(item.InstanceTextString))
		s += fmt.Sprintf(". %s is sleeping there", name)
	}
	if t.HasFlag(item.FlagNameDoor) {
		x, y, z := st.Coordinates(obj)
		if h := l.Houses.HouseID(x, y, z); h == 0 {
			o.errorf("Look: NameDoor auf [%d,%d,%d] geh\xf6rt zu keinem Haus.\n", x, y, z)
		} else {
			name, ok := l.Houses.Name(h)
			if !ok {
				name = "(null)"
			}
			s += fmt.Sprintf(". It belongs to house '%s'", name)
			if owner, ok := l.Houses.OwnerName(h); ok && owner != "" {
				s += fmt.Sprintf(". %s owns this house", owner)
			} else {
				s += ". Nobody owns this house"
			}
		}
	}
	s += "."
	switch {
	case t.HasFlag(item.FlagLiquidContainer) && attr(item.InstanceContainerLiquidType) == 0:
		s += " It is empty."
	case t.HasFlag(item.FlagLiquidPool) && attr(item.InstancePoolLiquidType) == 0:
		s += " It is empty."
	}
	if cr == 0 || info.InRange(cr, obj, 1) {
		if t.HasFlag(item.FlagTake) && info.Weight(obj, -1) > 0 {
			w := info.CompleteWeight(obj)
			format := "\nIt weighs %d.%02d oz."
			if t.HasFlag(item.FlagCumulative) && attr(item.InstanceAmount) > 1 {
				if name, _ := t.Name(1); text.IsCountable(name) {
					format = "\nThey weigh %d.%02d oz."
				}
			}
			s += fmt.Sprintf(format, w/100, w%100)
		}
		if d, ok := info.Description(obj); ok {
			s += clip(fmt.Sprintf("\n%s.", d), lookLineBuffer)
		}
	}
	if t.HasFlag(item.FlagText) {
		s += l.readText(cr, obj, t)
	}
	o.Send.SendMessage(conn, lookMode, s)
}

// readText é a linha do que está escrito, pela fonte do tipo: 0 (sempre
// lido), 1 (nada) ou mais (o alcance de leitura).
func (l *Looker) readText(cr uint32, obj world.Object, t item.ObjectType) string {
	o := l.Op
	st := o.Store
	attr := func(a item.InstanceAttribute) uint32 { return st.Attribute(obj, a) }
	str := func(n uint32) string { s, _ := st.Text(n); return s }
	switch fs := uint16(t.Attribute(item.AttrFontSize)); {
	case fs == 0:
		if attr(item.InstanceTextString) == 0 {
			return ""
		}
		return clip(fmt.Sprintf("\n%s.", str(attr(item.InstanceTextString))), lookLineBuffer)
	case fs == 1:
		return ""
	case attr(item.InstanceTextString) == 0:
		return "\nNothing is written on it."
	case cr != 0 && !o.Info.InRange(cr, obj, int32(fs)):
		return "\nYou are too far away to read it."
	case attr(item.InstanceEditor) != 0:
		text := str(attr(item.InstanceTextString))
		return clip(fmt.Sprintf("\n%s has written: %s", str(attr(item.InstanceEditor)), text), lookLineBuffer)
	default:
		return clip(fmt.Sprintf("\nYou read: %s", str(attr(item.InstanceTextString))), lookLineBuffer)
	}
}
