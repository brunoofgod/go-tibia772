package skill

import "fmt"

// levelExpForLevel é a experiência do nível l: ((l-6)·l+17)·l-12, sobre 6,
// vezes Delta, em int32.
// origin: TSkillLevel::GetExpForLevel @0x080c86f0 (crskill.c)
func (s *Skill) levelExpForLevel(l int32) int32 {
	if l <= 0 {
		s.errorf("TSkillLevel::GetExpForLevel: Ung\xfcltiger Level %d.\n", l)
		return 0
	}
	if s.Delta <= 0 {
		s.errorf("TSkillLevel::GetExpForLevel: Ung\xfcltiger Delta-Wert %d.\n", s.Delta)
		return 0
	}
	if l > 500 {
		s.errorf("TSkillLevel::GetExpForLevel: Level=%d; Formel gegen \xdcberlauf sichern.\n", l)
		return -1
	}
	return (((l-6)*l+17)*l - 12) / 6 * s.Delta
}

// levelIncrease soma experiência e sobe os níveis que couberem.
// origin: TSkillLevel::Increase @0x080c8780 (crskill.c)
func (s *Skill) levelIncrease(n int32) {
	if n < 0 {
		s.errorf("TSkillLevel::Increase: Amount negativ (%d).\n", n)
		return
	}
	var cnt int32
	s.Exp += n
	for s.Exp >= s.NextLevel {
		s.Act++
		s.NextLevel = s.GetExpForLevel(s.Act + 1)
		s.LastLevel = s.GetExpForLevel(s.Act)
		if s.NextLevel < 0 {
			s.errorf("TSkillLevel::Increase: Skill vor \xdcberlauf (%s, Skill %d).\n", s.Master.Name(), s.Nr)
			s.NextLevel = s.Exp
			s.Exp -= 1000000
			break
		}
		cnt++
	}
	if cnt != 0 {
		s.Jump(cnt)
	}
	if s.Master == nil {
		s.errorf("TSkillLevel::Increase: GetMaster liefert NULL zurueck.\n")
		return
	}
	if s.Master.IsPlayer() {
		s.Master.SendPlayerData()
	}
}

// levelDecrease tira experiência e desce os níveis.
// origin: TSkillLevel::Decrease @0x080c8880 (crskill.c)
func (s *Skill) levelDecrease(n int32) {
	if n < 0 {
		s.errorf("TSkillLevel::Decrease: Amount negativ (%d).\n", n)
		return
	}
	if n > s.Exp && s.Exp > 100000 {
		s.errorf("TSkillLevel::Decrease: Amount zu gross(%d).\n", n)
		return
	}
	var cnt int32
	if s.Exp > n {
		s.Exp -= n
	} else {
		s.Exp = 0
	}
	for {
		g := s.GetExpForLevel(s.Act)
		if s.Exp >= g {
			break
		}
		s.NextLevel = g
		cnt--
		s.Act--
		s.LastLevel = s.GetExpForLevel(s.Act)
	}
	if cnt != 0 {
		s.Jump(cnt)
	}
	if s.Master == nil {
		s.errorf("TSkillLevel::Decrease: GetMaster liefert NULL zurueck.\n")
		return
	}
	if s.Master.IsPlayer() {
		s.Master.SendPlayerData()
	}
}

// levelJump aplica os níveis à vida, mana, capacidade e velocidade e avisa.
// origin: TSkillLevel::Jump @0x080c8970 (crskill.c)
func (s *Skill) levelJump(n int32) bool {
	m := s.Master
	if m == nil {
		s.errorf("TSkillLevel::Jump: GetMaster liefert NULL zurueck!\n")
		return false
	}
	b := m.Skills()
	for _, nr := range []int{NrHitpoints, NrMana, NrCarry, NrGoStrength} {
		b.Skills[nr].Advance(n)
	}
	m.AnnounceChanged(4)
	m.CheckCombatValues()
	now := s.Get()
	old := now - n
	if m.IsPlayer() {
		f := "You were downgraded from Level %d to Level %d."
		if n > 0 {
			f = "You advanced from Level %d to Level %d."
		}
		m.SendMessage(MessageAdvance, fmt.Sprintf(f, old, now))
	}
	return true
}
