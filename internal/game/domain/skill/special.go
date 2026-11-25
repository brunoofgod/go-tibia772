package skill

// Os tipos de dano dos temporizadores (os mesmos de AVOIDDAMAGETYPES).
const (
	DamagePoison = 2
	DamageFire   = 4
	DamageEnergy = 8
)

// O que AnnounceChanged avisa (o kind de AnnounceChangedCreature).
const (
	AnnounceHealth  = 1
	AnnounceLight   = 2
	AnnounceOutfit  = 3
	AnnounceSpeed   = 4
	NotifyOutfitOff = 2 // o tipo de NotifyAllCreatures quando a ilusão acaba
)

// poisonReset é o Reset do veneno: o de TSkill com FactorPercent 50.
// origin: TSkillPoison::Reset @0x080c9810 (crskill.c)
func (s *Skill) poisonReset() {
	s.reset()
	s.FactorPercent = 50
}

// poisonSetTimer liga o temporizador; extra é a porcentagem que cai a cada
// passo (-1 vira 50; fica entre 10 e 1000).
// origin: TSkillPoison::SetTimer @0x080c9890 (crskill.c)
func (s *Skill) poisonSetTimer(cycle, count, maxCount, extra int32) bool {
	s.Cycle, s.Count, s.MaxCount = cycle, count, maxCount
	if s.isPlayer() {
		s.Master.CheckState()
	}
	if extra == -1 {
		extra = 50
	}
	if extra <= 9 {
		extra = 10
	}
	if extra >= 1001 {
		extra = 1000
	}
	s.FactorPercent = extra
	return true
}

// poisonProcess é o passo do veneno: o dano é FactorPercent por mil de
// Cycle (no mínimo 1), e Cycle cai do mesmo tanto.
// origin: TSkillPoison::Process @0x080c9910 (crskill.c)
func (s *Skill) poisonProcess() bool {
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
	d := s.Cycle * s.FactorPercent / 1000
	if d == 0 {
		d = -1
		if s.Cycle > 0 {
			d = 1
		}
	}
	s.Cycle -= d
	s.Event(d)
	return false
}

// fieldEvent é o Event de veneno, fogo e energia: o dano, e um campo do
// mesmo tipo no chão mantém o temporizador.
func (s *Skill) fieldEvent(where string, damageType, amount int32) {
	m := s.Master
	if m == nil {
		s.errorf("%s::Event: GetMaster liefert NULL zurueck!\n", where)
		return
	}
	m.Damage(damageType, amount)
	if m.OnAvoidField(damageType) {
		s.Cycle++
	}
}

// poisonEvent: o dano é o tamanho do passo.
// origin: TSkillPoison::Event @0x080c99b0 (crskill.c)
func (s *Skill) poisonEvent(step int32) {
	if step <= -1 {
		step = -step
	}
	s.fieldEvent("TSkillPoison", DamagePoison, step)
}

// origin: TSkillBurning::Event @0x080c9ad0 (crskill.c)
func (s *Skill) burningEvent() { s.fieldEvent("TSkillBurning", DamageFire, 10) }

// origin: TSkillEnergy::Event @0x080c9bf0 (crskill.c)
func (s *Skill) energyEvent() { s.fieldEvent("TSkillEnergy", DamageEnergy, 25) }

// fedRegen são os intervalos (vida, mana) da regeneração por profissão.
func fedRegen(prof uint8) (hp, mana int32, ok bool) {
	switch prof {
	case 0, 1:
		return 6, 6, true
	case 2:
		return 8, 4, true
	case 3, 4:
		return 12, 3, true
	case 11:
		return 4, 6, true
	case 12:
		return 6, 3, true
	case 13, 14:
		return 12, 2, true
	}
	return 12, 6, false
}

// fedEvent regenera o dono alimentado (fora da zona de proteção): 1 de
// vida e 2 de mana nos intervalos da profissão.
// origin: TSkillFed::Event @0x080c9d10 (crskill.c)
func (s *Skill) fedEvent() {
	m := s.Master
	if m == nil {
		s.errorf("TSkillFed::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	if m.Dead() || m.InProtectionZone() {
		return
	}
	var prof uint8
	if m.IsPlayer() {
		prof = m.Profession()
	}
	hpEvery, manaEvery, ok := fedRegen(prof)
	if !ok {
		s.errorf("TSkillFed::Event: Unbekannter Beruf %d.\n", prof)
	}
	if s.TimerValue()%hpEvery == 0 {
		raise(m.Skills().Skills[NrHitpoints], 1)
	}
	if s.TimerValue()%manaEvery == 0 {
		raise(m.Skills().Skills[NrMana], 2)
	}
}

// raise soma d pelo Set virtual e corta em Max.
func raise(s *Skill, d int32) {
	s.Set(s.Act + d)
	if s.Act > s.Max {
		s.Act = s.Max
	}
}

// illusionEvent devolve a roupa original quando a ilusão acaba.
// origin: TSkillIllusion::Event @0x080c9e90 (crskill.c)
func (s *Skill) illusionEvent() {
	if s.Cycle != 0 {
		return
	}
	m := s.Master
	if m == nil {
		s.errorf("TSkillIllusion::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	if s.Get() > 0 {
		return
	}
	m.ResetOutfit()
	m.AnnounceChanged(AnnounceOutfit)
	m.NotifyAllCreatures(NotifyOutfitOff)
}

// announceSetTimer é o SetTimer de ilusão e luz: avisa a mudança se o dono
// está no mundo.
func (s *Skill) announceSetTimer(where string, kind int, cycle, count, maxCount int32) bool {
	s.Cycle, s.Count, s.MaxCount = cycle, count, maxCount
	if s.isPlayer() {
		s.Master.CheckState()
	}
	m := s.Master
	if m == nil {
		s.errorf("%s::SetTimer: GetMaster liefert NULL zurueck!\n", where)
		return false
	}
	if m.InWorld() {
		m.AnnounceChanged(kind)
	}
	return true
}

// origin: TSkillIllusion::SetTimer @0x080c9f40 (crskill.c)
func (s *Skill) illusionSetTimer(cycle, count, maxCount int32) bool {
	return s.announceSetTimer("TSkillIllusion", AnnounceOutfit, cycle, count, maxCount)
}

// lightEvent avisa a mudança de luz a cada passo.
// origin: TSkillLight::Event @0x080c9fe0 (crskill.c)
func (s *Skill) lightEvent() {
	if s.Master == nil {
		s.errorf("TSkillLight::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	s.Master.AnnounceChanged(AnnounceLight)
}

// origin: TSkillLight::SetTimer @0x080ca010 (crskill.c)
func (s *Skill) lightSetTimer(cycle, count, maxCount int32) bool {
	return s.announceSetTimer("TSkillLight", AnnounceLight, cycle, count, maxCount)
}

// hitpointsSet põe a vida (não aumenta a de um morto) e avisa.
// origin: TSkillHitpoints::Set @0x080ca0b0 (crskill.c)
func (s *Skill) hitpointsSet(v int32) {
	m := s.Master
	if m != nil && m.Dead() && v > 0 {
		s.errorf("TSkillHitpoints::Set: HP von toter Kreatur sollen erh\xf6ht werden.\n")
		return
	}
	s.Act = min(v, s.Max)
	if m == nil {
		return
	}
	if m.IsPlayer() {
		m.SendPlayerData()
	}
	m.AnnounceChanged(AnnounceHealth)
}

// dataSet é o Set de mana, alma e capacidade: o valor e os dados do
// jogador.
// origin: TSkillMana::Set @0x080ca140 (crskill.c)
// origin: TSkillSoulpoints::Set @0x080ca180 (crskill.c)
// origin: TSkillCarryStrength::Set @0x080ca350 (crskill.c)
func (s *Skill) dataSet(v int32) {
	s.Act = min(v, s.Max)
	if s.isPlayer() {
		s.Master.SendPlayerData()
	}
}

// soulEvent soma 1 ponto de alma do dono vivo.
// origin: TSkillSoulpoints::Event @0x080ca1c0 (crskill.c)
func (s *Skill) soulEvent() {
	m := s.Master
	if m == nil {
		s.errorf("TSkillSoulpoints::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	if m.Dead() {
		return
	}
	raise(m.Skills().Skills[NrSoulpoints], 1)
}

// soulTimerValue são os passos que faltam até o fim.
// origin: TSkillSoulpoints::TimerValue @0x080cab50 (crskill.c)
func (s *Skill) soulTimerValue() int32 { return (s.Cycle-1)*s.MaxCount + s.Count }

// goSetTimer liga o temporizador da velocidade; com Cycle 0 tira o bônus.
// origin: TSkillGoStrength::SetTimer @0x080ca220 (crskill.c)
func (s *Skill) goSetTimer(cycle, count, maxCount int32) bool {
	s.Count, s.Cycle, s.MaxCount = count, cycle, maxCount
	if s.isPlayer() {
		s.Master.CheckState()
	}
	m := s.Master
	if cycle == 0 {
		s.MDAct = 0
		if s.Nr == NrGoStrength {
			if m == nil {
				s.errorf("TSkillGoStrength::SetTimer: GetMaster liefert NULL zurueck!\n")
				return false
			}
			if m.IsPlayer() {
				m.CheckState()
			}
		}
	}
	if m == nil {
		s.errorf("TSkillGoStrength::SetTimer: GetMaster liefert NULL zurueck!\n")
		return false
	}
	m.AnnounceChanged(AnnounceSpeed)
	return true
}

// goEvent tira o bônus de velocidade quando o temporizador acaba.
// origin: TSkillGoStrength::Event @0x080ca2d0 (crskill.c)
func (s *Skill) goEvent() {
	if s.Cycle != 0 {
		return
	}
	m := s.Master
	if m == nil {
		s.errorf("TSkillGoStrength::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	s.MDAct = 0
	if s.Nr == NrGoStrength && m.IsPlayer() {
		m.CheckState()
	}
	m.AnnounceChanged(AnnounceSpeed)
}
