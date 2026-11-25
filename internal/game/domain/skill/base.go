package skill

import "fmt"

// Base é o TSkillBase de uma criatura: os skills por número e a lista dos
// que têm temporizador ligado.
type Base struct {
	Skills [Count]*Skill
	Timers [Count]*Skill // TimerList
	NTimer uint16        // FirstFreeTimer
	Log    Log
}

func (b *Base) errorf(format string, args ...any) { b.Log.Error(fmt.Sprintf(format, args...)) }

// newKind é a classe de cada número em NewSkill.
func newKind(nr uint16) Kind {
	switch nr {
	case 0:
		return Level
	case 1, 6, 7, 8, 9, 10, 11, 13:
		return Probe
	case 2:
		return Hitpoints
	case 3:
		return Mana
	case 4:
		return GoStrength
	case 5:
		return CarryStrength
	case 14:
		return Fed
	case 15:
		return Light
	case 16:
		return Illusion
	case 17:
		return Poison
	case 18:
		return Burning
	case 19:
		return Energy
	case 22:
		return Soulpoints
	}
	return Plain // 12, 20, 21, 23, 24
}

// NewSkill cria o skill nr (destruindo o que havia); false se nr não existe.
// origin: TSkillBase::NewSkill @0x080c7780 (crskill.c)
func (b *Base) NewSkill(nr uint16, master Owner) bool {
	if nr >= Count {
		b.errorf("TSkillBase::NewSkill: unbekannte SkillNummer %d\n", nr)
		return false
	}
	if old := b.Skills[nr]; old != nil {
		old.destroy()
		b.Skills[nr] = nil
	}
	b.Skills[nr] = New(newKind(nr), nr, master, b.Log)
	return true
}

// Destroy é o destrutor: destrói cada skill.
// origin: TSkillBase::~TSkillBase @0x080c7580 (crskill.c)
func (b *Base) Destroy() {
	for _, s := range b.Skills {
		if s != nil {
			s.destroy()
		}
	}
}

// DelTimer desliga o temporizador do skill nr e o tira da lista (o último
// vai para o lugar dele).
// origin: TSkillBase::DelTimer @0x080c75e0 (crskill.c)
func (b *Base) DelTimer(nr uint16) {
	if nr >= Count {
		b.errorf("TSkillBase::DelTimer: Ungueltige SkNr: %d\n", nr)
		return
	}
	s := b.Skills[nr]
	if s == nil {
		return
	}
	s.DelTimer()
	for i := 0; i < int(b.NTimer); i++ {
		if b.Timers[i] == s {
			b.Timers[i] = b.Timers[b.NTimer-1]
			b.NTimer--
			return
		}
	}
}

// SetTimer liga o temporizador do skill nr e o põe no fim da lista.
// origin: TSkillBase::SetTimer @0x080c7670 (crskill.c)
func (b *Base) SetTimer(nr uint16, cycle, count, maxCount, extra int32) bool {
	if nr >= Count {
		b.errorf("TSkillBase::SetTimer: Ungueltige SkNr: %d\n", nr)
		return false
	}
	s := b.Skills[nr]
	b.DelTimer(nr)
	if !s.SetTimer(cycle, count, maxCount, extra) {
		return false
	}
	b.Timers[b.NTimer] = s
	b.NTimer++
	return true
}

// ProcessSkills roda um passo de cada temporizador; os que acabam saem da
// lista (o último vai para o lugar e é processado em seguida).
// origin: TSkillBase::ProcessSkills @0x080c7700 (crskill.c)
func (b *Base) ProcessSkills() {
	for i := 0; i < int(b.NTimer); {
		s := b.Timers[i]
		if s == nil || !s.Process() {
			i++
			continue
		}
		b.NTimer--
		b.Timers[i] = b.Timers[b.NTimer]
		b.Timers[b.NTimer] = nil
	}
}

// skillNames são os nomes de GetSkillByName, na ordem dos números.
var skillNames = []string{"level", "magiclevel", "hitpoints", "mana", "gostrength", "carrystrength",
	"shielding", "distancefighting", "swordfighting", "clubfighting", "axefighting", "fistfighting",
	"magicdefense", "fishing", "eating", "shining", "illusion", "poison", "burning", "energy",
	"drunken", "manashield", "soulpoints"}

// GetSkillByName é o número do skill com esse nome (exato), ou -1.
// origin: GetSkillByName @0x080c71e0 (crskill.c)
func GetSkillByName(name string) int {
	for i, n := range skillNames {
		if n == name {
			return i
		}
	}
	return -1
}
