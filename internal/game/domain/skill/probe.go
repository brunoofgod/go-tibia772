package skill

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// probeSetTimer liga o temporizador e atualiza o jogador.
// origin: TSkillProbe::SetTimer @0x080c8aa0 (crskill.c)
func (s *Skill) probeSetTimer(cycle, count, maxCount int32) bool {
	s.Cycle, s.Count, s.MaxCount = cycle, count, maxCount
	if s.Master == nil {
		s.errorf("TSkillProbe::SetTimer: GetMaster liefert NULL zurueck!\n")
		return false
	}
	if s.Master.IsPlayer() {
		s.Master.CheckState()
		s.Master.SendPlayerData()
	}
	return true
}

// probeEvent tira o bônus mágico quando o temporizador acaba.
// origin: TSkillProbe::Event @0x080c8b20 (crskill.c)
func (s *Skill) probeEvent() {
	if s.Cycle != 0 {
		return
	}
	m := s.Master
	if m == nil {
		s.errorf("TSkillProbe::Event: GetMaster liefert NULL zurueck!\n")
		return
	}
	s.MDAct = 0
	if s.Nr == NrGoStrength && m.IsPlayer() {
		m.CheckState()
	}
	if m.IsPlayer() {
		m.SendPlayerSkills()
	}
}

// probeAdvance são os textos de avanço por skill (a tabela de saltos do
// original); o nível mágico tem o número.
var probeAdvance = map[uint16]string{
	NrShielding: "You advanced in shielding.",
	NrDistance:  "You advanced in distance fighting.",
	NrSword:     "You advanced in sword fighting.",
	NrClub:      "You advanced in club fighting.",
	NrAxe:       "You advanced in axe fighting.",
	NrFist:      "You advanced in fist fighting.",
	NrFishing:   "You advanced in fishing.",
}

// probeJump atualiza o jogador e, se subiu, manda o texto do skill.
// origin: TSkillProbe::Jump @0x080c8ba0 (crskill.c)
func (s *Skill) probeJump(n int32) bool {
	m := s.Master
	if m == nil {
		s.errorf("TSkillProbe::Jump: GetMaster liefert NULL zurueck!\n")
		return false
	}
	if !m.IsPlayer() {
		return true
	}
	s.sendProgress()
	if n < 0 {
		return true
	}
	if s.Nr == NrMagicLevel {
		m.SendMessage(MessageAdvance, fmt.Sprintf("You advanced to magic level %d.", s.Get()))
	} else if text, ok := probeAdvance[s.Nr]; ok {
		m.SendMessage(MessageAdvance, text)
	}
	return true
}

// sendProgress manda o que mudou: os dados (nível mágico) ou os skills.
func (s *Skill) sendProgress() {
	if s.Nr == NrMagicLevel {
		s.Master.SendPlayerData()
	} else {
		s.Master.SendPlayerSkills()
	}
}

// probeExpForLevel é a experiência do nível l: linear até FactorPercent
// 1049, depois geométrica, Delta·(f^(l-Min)-1)/(f-1) com f =
// FactorPercent/1000, nas contas do x87.
// origin: TSkillProbe::GetExpForLevel @0x080c8d00 (crskill.c)
func (s *Skill) probeExpForLevel(l int32) int32 {
	if l < 0 || l < s.Min {
		s.errorf("TSkillProbe::GetExpForLevel: Ung\xfcltiger Level %d.\n", l)
		return 0
	}
	if s.Delta <= 0 {
		s.errorf("TSkillProbe::GetExpForLevel: Ung\xfcltiger Delta-Wert %d.\n", s.Delta)
		return 0
	}
	fp := s.FactorPercent
	if fp <= 999 {
		s.errorf("TSkillProbe::GetExpForLevel: Ung\xfcltiger FactorPercent-Wert %d bei %s.\n", fp, s.masterName("---"))
	}
	if uint32(fp-1001) <= 0x30 {
		s.errorf("TSkillProbe::GetExpForLevel: Ung\xfcltiger FactorPercent-Wert %d. Rechne mit 1000 weiter.\n", fp)
	}
	if fp <= 1049 {
		return (l - s.Min) * s.Delta
	}
	return geometric(fp, s.Delta, l-s.Min)
}

// geometric é floor(Delta·(f^e-1)/(f-1)) com f = fp/1000, como no x87:
// f vai para double, a potência e o resto em precisão estendida, o piso
// vai para double e depois para int32.
func geometric(fp, delta, e int32) int32 {
	fd := xDouble(xQuo(xInt(int64(fp)), xFloat(1000)))
	var pw *xf
	if e >= 0 {
		pw = xPower(fd, uint32(e))
	} else {
		pw = xQuo(xInt(1), xPower(fd, uint32(-e)))
	}
	q := xQuo(xSub(pw, xInt(1)), xSub(xFloat(fd), xInt(1)))
	return xFist(xDouble(xFloor(xMul(xInt(int64(delta)), q))))
}

// probeIncrease soma experiência, sobe os níveis e atualiza o jogador se a
// porcentagem mudou.
// origin: TSkillProbe::Increase @0x080c8e70 (crskill.c)
func (s *Skill) probeIncrease(n int32) {
	if n < 0 {
		s.errorf("TSkillProbe::Increase: Amount negativ (%d).\n", n)
		return
	}
	var cnt int32
	old := s.GetProgress()
	s.Exp += n
	for s.Exp >= s.NextLevel {
		s.Act++
		s.NextLevel = s.GetExpForLevel(s.Act + 1)
		s.LastLevel = s.GetExpForLevel(s.Act)
		if s.NextLevel < 0 {
			s.errorf("TSkillProbe::Increase: Skill vor \xdcberlauf (%s, Skill %d).\n", s.Master.Name(), s.Nr)
			s.NextLevel = s.Exp
			s.Exp -= 1000
			break
		}
		cnt++
	}
	s.probeDone(cnt, old)
}

// probeDone é o fim de Increase e Decrease: o Jump, ou a porcentagem.
func (s *Skill) probeDone(cnt, old int32) {
	if cnt != 0 {
		s.Jump(cnt)
		return
	}
	if !s.isPlayer() {
		return
	}
	if s.GetProgress() != old {
		s.sendProgress()
	}
}

// probeDecrease tira experiência e desce os níveis (não abaixo de Min).
// origin: TSkillProbe::Decrease @0x080c9180 (crskill.c)
func (s *Skill) probeDecrease(n int32) {
	if n < 0 {
		s.errorf("TSkillProbe::Decrease: Amount negativ (%d).\n", n)
		return
	}
	var cnt int32
	old := s.GetProgress()
	if s.Exp > n {
		s.Exp -= n
	} else {
		s.Exp = 0
	}
	for s.Act > s.Min {
		g := s.GetExpForLevel(s.Act)
		if s.Exp >= g {
			break
		}
		s.Act--
		cnt--
		s.NextLevel = g
		s.LastLevel = s.GetExpForLevel(s.Act)
	}
	s.probeDone(cnt, old)
}

// probe: com increase, ganha 1 de experiência; depois rand()%a não pode
// passar do valor e rand()%100 tem de ficar até b.
// origin: TSkillProbe::Probe @0x080c9460 (crskill.c)
func (s *Skill) probe(rnd kernel.RandomSource, a, b int32, increase bool) bool {
	if increase {
		s.Increase(1)
	}
	if a == 0 {
		return true
	}
	if rnd.Int31()%a > s.Act {
		return false
	}
	return rnd.Int31()%100 <= b
}

// probeValue é v·(5·Get+50) vezes a média de dois sorteios de 0 a 99,
// sobre 10000.
// origin: TSkillProbe::ProbeValue @0x080c94f0 (crskill.c)
func (s *Skill) probeValue(rnd kernel.RandomSource, v int32, increase bool) int32 {
	if increase {
		s.Increase(1)
	}
	f := v * (5*s.Get() + 50)
	r1 := rnd.Int31() % 100
	r2 := rnd.Int31() % 100
	return (r1 + r2) / 2 * f / 10000
}

// probeChangeSkill troca FactorPercent e Delta, recalcula os limites do
// nível e põe a experiência na mesma proporção entre eles. Aqui a curva é
// sempre a geométrica, sem as conferências de GetExpForLevel.
// origin: TSkillProbe::ChangeSkill @0x080c95d0 (crskill.c)
func (s *Skill) probeChangeSkill(factorPercent, delta int32) {
	ratio := 0.0
	if s.NextLevel > s.LastLevel {
		ratio = xDouble(xQuo(xInt(int64(s.Exp-s.LastLevel)), xInt(int64(s.NextLevel-s.LastLevel))))
	}
	s.FactorPercent, s.Delta = factorPercent, delta
	s.NextLevel = geometric(factorPercent, delta, s.Act-s.Min+1)
	s.LastLevel = geometric(factorPercent, delta, s.Act-s.Min)
	s.Exp = xFist(xDouble(xFloor(xMul(xInt(int64(s.NextLevel-s.LastLevel)), xFloat(ratio))))) + s.LastLevel
	if s.isPlayer() {
		s.sendProgress()
	}
}
