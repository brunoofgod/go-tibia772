// Package skill: as habilidades das criaturas (nível, nível mágico, os
// skills de luta, vida, mana, os temporizadores de veneno, luz etc.) e a
// lista de temporizadores de cada criatura.
//
// Módulo game, camada domain (1: entidades e regras puras).
//
// Origem no binário original: crskill.c. O mapeamento função a função está
// em specs/inventory/tracking.csv. Todas as classes (TSkill, TSkillLevel,
// TSkillProbe, TSkillAdd, TSkillPoison...) viram um único Skill com um
// Kind; os métodos virtuais escolhem o comportamento pelo Kind.
package skill

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// Kind é a classe do skill no original (TSkillLevel, TSkillProbe...).
type Kind uint8

const (
	Plain         Kind = iota // TSkill
	Level                     // TSkillLevel
	Probe                     // TSkillProbe
	Hitpoints                 // TSkillHitpoints (TSkillAdd)
	Mana                      // TSkillMana (TSkillAdd)
	GoStrength                // TSkillGoStrength (TSkillAdd)
	CarryStrength             // TSkillCarryStrength (TSkillAdd)
	Soulpoints                // TSkillSoulpoints (TSkillAdd)
	Fed                       // TSkillFed
	Light                     // TSkillLight
	Illusion                  // TSkillIllusion
	Poison                    // TSkillPoison
	Burning                   // TSkillBurning
	Energy                    // TSkillEnergy
)

// add diz se a classe deriva de TSkillAdd.
func (k Kind) add() bool {
	switch k {
	case Hitpoints, Mana, GoStrength, CarryStrength, Soulpoints:
		return true
	}
	return false
}

// Os números dos skills (SKILL_* no original).
const (
	NrLevel      = 0
	NrMagicLevel = 1
	NrHitpoints  = 2
	NrMana       = 3
	NrGoStrength = 4
	NrCarry      = 5
	NrShielding  = 6
	NrDistance   = 7
	NrSword      = 8
	NrClub       = 9
	NrAxe        = 10
	NrFist       = 11
	NrFishing    = 13
	NrFed        = 14
	NrShining    = 15 // a luz (SKILL_LIGHT)
	NrSoulpoints = 22
	Count        = 25 // tamanho de TSkillBase::Skills
)

// Owner é a criatura dona do skill (TCreature, o Master). As mensagens ao
// cliente valem só para jogadores; quem chama confere IsPlayer.
type Owner interface {
	Skills() *Base
	IsPlayer() bool
	Name() string
	CheckState()                       // TPlayer::CheckState
	SendPlayerData()                   // SendPlayerData(Connection)
	SendPlayerSkills()                 // SendPlayerSkills(Connection)
	SendMessage(mode int, text string) // SendMessage(Connection, mode, ...)
	AnnounceChanged(kind int)          // AnnounceChangedCreature(ID, kind)
	CheckCombatValues()                // TCombat::CheckCombatValues
	Dead() bool                        // IsDead
	InProtectionZone() bool            // IsProtectionZone na posição
	Profession() uint8                 // TPlayer::GetActiveProfession (só jogadores)
	InWorld() bool                     // GetCreature(ID) não é NULL
	// Damage é TCreature::Damage(GetCreature(origem), amount, damageType),
	// com a origem do dano desse tipo (veneno, fogo ou energia).
	Damage(damageType, amount int32)
	// OnAvoidField diz se há no chão do dono um objeto AVOID cujo
	// AVOIDDAMAGETYPES é damageType.
	OnAvoidField(damageType int32) bool
	ResetOutfit()                // Outfit = OrgOutfit
	NotifyAllCreatures(kind int) // NotifyAllCreatures(CrObject, kind, NONE)
}

// Log recebe as mensagens do error() do original.
type Log interface{ Error(text string) }

// MessageAdvance é o modo das mensagens de avanço (SendMessage).
const MessageAdvance = 0x13

// Skill é um TSkill. Os campos têm os nomes do original.
type Skill struct {
	Kind          Kind
	Nr            uint16 // SkNr
	Master        Owner
	Log           Log
	DAct          int32
	MDAct         int32
	Act           int32
	Max           int32
	Min           int32
	FactorPercent int32
	LastLevel     int32
	NextLevel     int32
	Delta         int32
	Exp           int32
	Cycle         int32
	MaxCycle      int32
	Count         int32
	MaxCount      int32
	AddLevel      int32
}

func (s *Skill) errorf(format string, args ...any) { s.Log.Error(fmt.Sprintf(format, args...)) }

func (s *Skill) isPlayer() bool { return s.Master != nil && s.Master.IsPlayer() }

// masterName é o nome do dono nas mensagens de erro, ou alt sem dono.
func (s *Skill) masterName(alt string) string {
	if s.Master == nil {
		return alt
	}
	return s.Master.Name()
}

// New cria um skill com os valores iniciais.
// origin: TSkill::TSkill(int, TCreature*) @0x080c80b0 (crskill.c)
func New(kind Kind, nr uint16, master Owner, log Log) *Skill {
	s := &Skill{Kind: kind, Nr: nr, Master: master, Log: log}
	s.reset()
	return s
}

// Reset volta aos valores iniciais (o número e o dono ficam).
func (s *Skill) Reset() {
	if s.Kind == Poison {
		s.poisonReset()
		return
	}
	s.reset()
}

// reset é o Reset de TSkill (o construtor chama este, não o virtual).
// origin: TSkill::Reset @0x080c8200 (crskill.c)
func (s *Skill) reset() {
	s.Act, s.Max, s.Min, s.DAct, s.MDAct = 0, 0x7fffffff, 0, 0, 0
	s.FactorPercent, s.LastLevel, s.NextLevel, s.Exp, s.Delta = 1000, 0, 0x7fffffff, 0, 0x7fffffff
	s.Cycle, s.MaxCycle, s.Count, s.MaxCount, s.AddLevel = 0, 0, 0, 0, 0
}

// destroy é o destrutor: tira o skill da lista de temporizadores do dono.
// origin: TSkill::~TSkill @0x080c8140 (crskill.c)
func (s *Skill) destroy() {
	if s.Master != nil {
		s.Master.Skills().DelTimer(s.Nr)
	}
}

// Load põe os valores salvos, recalcula LastLevel e, com Cycle, liga o
// temporizador.
// origin: TSkill::Load @0x080c8280 (crskill.c)
func (s *Skill) Load(act, max, min, dact, mdact, cycle, maxCycle, count, maxCount, addLevel, exp, factorPercent, nextLevel, delta int32) {
	s.Act, s.Max, s.Min, s.DAct, s.MDAct = act, max, min, dact, mdact
	s.Cycle, s.MaxCycle, s.Count, s.MaxCount, s.AddLevel = cycle, maxCycle, count, maxCount, addLevel
	s.Exp, s.FactorPercent, s.NextLevel, s.Delta = exp, factorPercent, nextLevel, delta
	s.LastLevel = s.GetExpForLevel(act)
	if s.Master != nil && s.Cycle != 0 {
		s.Master.Skills().SetTimer(s.Nr, s.Cycle, s.Count, s.MaxCount, s.FactorPercent)
	}
}

// Save devolve os valores na ordem de Load.
// origin: TSkill::Save @0x080c8390 (crskill.c)
func (s *Skill) Save() [14]int32 {
	return [14]int32{s.Act, s.Max, s.Min, s.DAct, s.MDAct, s.Cycle, s.MaxCycle, s.Count, s.MaxCount,
		s.AddLevel, s.Exp, s.FactorPercent, s.NextLevel, s.Delta}
}

// Get é o valor efetivo: o valor (no mínimo Min) mais os bônus.
// origin: TSkill::Get @0x080c8430 (crskill.c)
func (s *Skill) Get() int32 { return max(s.Act, s.Min) + (s.DAct + s.MDAct) }

// GetProgress é a porcentagem (0–99) da experiência até o próximo nível.
// origin: TSkill::GetProgress @0x080c8450 (crskill.c)
func (s *Skill) GetProgress() int32 {
	if s.NextLevel <= s.LastLevel {
		return 0
	}
	p := int32(int64(s.Exp-s.LastLevel) * 100 / int64(s.NextLevel-s.LastLevel))
	if p < 0 || p > 99 {
		s.errorf("TSkill::GetProgress: Berechnungsfehler Exp %d, Last %d, Next %d, Prozent %d.\n",
			s.Exp, s.LastLevel, s.NextLevel, p)
		s.errorf("# Spieler %s - Skill %d\n", s.masterName("(Unknown"), s.Nr)
		return 0
	}
	return p
}

// SetMDAct muda o bônus mágico; o de velocidade muda o estado do jogador.
// origin: TSkill::SetMDAct @0x080c8540 (crskill.c)
func (s *Skill) SetMDAct(v int32) {
	s.MDAct = v
	if s.Nr == NrGoStrength && s.isPlayer() {
		s.Master.CheckState()
	}
}

// Set põe o valor, no máximo Max.
// origin: TSkill::Set @0x080c8570 (crskill.c)
func (s *Skill) Set(v int32) {
	switch s.Kind {
	case Hitpoints:
		s.hitpointsSet(v)
	case Mana, Soulpoints, CarryStrength:
		s.dataSet(v)
	default:
		s.Act = min(v, s.Max)
	}
}

// Change soma d ao valor (pelo Set virtual) e corta em Max.
// origin: TSkill::Change @0x080c8590 (crskill.c)
func (s *Skill) Change(d int32) {
	s.Set(s.Act + d)
	s.Act = min(s.Act, s.Max)
}

// Check corta o valor em Max.
// origin: TSkill::Check @0x080c85d0 (crskill.c)
func (s *Skill) Check() { s.Act = min(s.Act, s.Max) }

// Process é um passo do temporizador; true quando ele acabou (sai da lista).
// origin: TSkill::Process @0x080c85f0 (crskill.c)
func (s *Skill) Process() bool {
	if s.Kind == Poison {
		return s.poisonProcess()
	}
	if s.Cycle == 0 {
		if s.isPlayer() {
			s.Master.CheckState()
		}
		return true
	}
	if s.Count > 0 {
		s.Count--
		return false
	}
	s.Count = s.MaxCount
	step := int32(-1)
	if s.Cycle <= 0 {
		step = 1
	}
	s.Cycle += step
	s.Event(step)
	return false
}

// SetTimer liga o temporizador; false se não deve entrar na lista.
// origin: TSkill::SetTimer @0x080c8660 (crskill.c)
func (s *Skill) SetTimer(cycle, count, maxCount, extra int32) bool {
	switch s.Kind {
	case Probe:
		return s.probeSetTimer(cycle, count, maxCount)
	case Poison:
		return s.poisonSetTimer(cycle, count, maxCount, extra)
	case Illusion:
		return s.illusionSetTimer(cycle, count, maxCount)
	case Light:
		return s.lightSetTimer(cycle, count, maxCount)
	case GoStrength:
		return s.goSetTimer(cycle, count, maxCount)
	}
	s.Cycle, s.Count, s.MaxCount = cycle, count, maxCount
	if s.isPlayer() {
		s.Master.CheckState()
	}
	return true
}

// DelTimer desliga o temporizador.
// origin: TSkill::DelTimer @0x080c86a0 (crskill.c)
func (s *Skill) DelTimer() bool {
	s.Cycle, s.Count, s.MaxCount = 0, 0, 0
	if s.isPlayer() {
		s.Master.CheckState()
	}
	return true
}

// TimerValue é o valor mostrado do temporizador.
// origin: TSkill::TimerValue @0x080caac0 (crskill.c)
func (s *Skill) TimerValue() int32 {
	if s.Kind == Soulpoints {
		return s.soulTimerValue()
	}
	return s.Cycle
}

// Event é chamado a cada mudança de Cycle.
// origin: TSkill::Event @0x080c8410 (crskill.c)
func (s *Skill) Event(step int32) {
	switch s.Kind {
	case Probe:
		s.probeEvent()
	case Poison:
		s.poisonEvent(step)
	case Burning:
		s.burningEvent()
	case Energy:
		s.energyEvent()
	case Fed:
		s.fedEvent()
	case Illusion:
		s.illusionEvent()
	case Light:
		s.lightEvent()
	case Soulpoints:
		s.soulEvent()
	case GoStrength:
		s.goEvent()
	}
}

// Jump é chamado quando o nível muda n vezes.
// origin: TSkill::Jump @0x080c8420 (crskill.c)
func (s *Skill) Jump(n int32) bool {
	switch s.Kind {
	case Level:
		return s.levelJump(n)
	case Probe:
		return s.probeJump(n)
	}
	return true
}

// Increase soma experiência.
// origin: TSkill::Increase @0x080caa50 (crskill.c)
func (s *Skill) Increase(n int32) {
	switch s.Kind {
	case Level:
		s.levelIncrease(n)
	case Probe:
		s.probeIncrease(n)
	}
}

// Decrease tira experiência.
// origin: TSkill::Decrease @0x080caa60 (crskill.c)
func (s *Skill) Decrease(n int32) {
	switch s.Kind {
	case Level:
		s.levelDecrease(n)
	case Probe:
		s.probeDecrease(n)
	}
}

// GetExpForLevel é a experiência total do nível l.
// origin: TSkill::GetExpForLevel @0x080caa70 (crskill.c)
func (s *Skill) GetExpForLevel(l int32) int32 {
	switch s.Kind {
	case Level:
		return s.levelExpForLevel(l)
	case Probe:
		return s.probeExpForLevel(l)
	}
	return 0
}

// Advance é o efeito de n níveis no skill (vida, mana etc.).
// origin: TSkill::Advance @0x080caa80 (crskill.c)
func (s *Skill) Advance(n int32) {
	if s.Kind.add() {
		s.addAdvance(n)
	}
}

// ChangeSkill troca a curva de experiência mantendo o progresso.
// origin: TSkill::ChangeSkill @0x080caa90 (crskill.c)
func (s *Skill) ChangeSkill(factorPercent, delta int32) {
	if s.Kind == Probe {
		s.probeChangeSkill(factorPercent, delta)
	}
}

// ProbeValue é um valor sorteado proporcional ao skill.
// origin: TSkill::ProbeValue @0x080caaa0 (crskill.c)
func (s *Skill) ProbeValue(rnd kernel.RandomSource, v int32, increase bool) int32 {
	if s.Kind == Probe {
		return s.probeValue(rnd, v, increase)
	}
	return 0
}

// Probe é um teste sorteado contra o skill.
// origin: TSkill::Probe @0x080caab0 (crskill.c)
func (s *Skill) Probe(rnd kernel.RandomSource, a, b int32, increase bool) bool {
	if s.Kind == Probe {
		return s.probe(rnd, a, b, increase)
	}
	return false
}

// addAdvance soma AddLevel por nível ao máximo e ao valor.
// origin: TSkillAdd::Advance @0x080c97e0 (crskill.c)
func (s *Skill) addAdvance(n int32) {
	d := s.AddLevel * n
	s.Max += d
	s.Act = min(s.Act+d, s.Max)
}
