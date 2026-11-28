package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// CombatEntry é uma entrada da lista de quem feriu a criatura: o ID, o
// dano somado e a última rodada.
//
// origin: TCombatEntry (crcombat.c)
type CombatEntry struct {
	ID, Damage uint32
	TimeStamp  int32
}

// NumCombatEntries é o tamanho da lista de quem feriu.
const NumCombatEntries = 20

// Os modos de ataque (AttackMode).
const (
	AttackOffensive = 1
	AttackBalanced  = 2
	AttackDefensive = 3
)

// Combat é o TCombat da criatura (o Master é a própria criatura): os
// tempos de ataque e defesa, os modos, o alvo, as armas, a munição, a lista
// de quem feriu e os pontos de aprendizado.
//
// origin: TCombat (crcombat.c)
type Combat struct {
	EarliestAttackTime, EarliestDefendTime uint32 // ServerMilliseconds
	LastDefendTime                         uint32
	LatestAttackTime                       uint32 // rodada
	AttackMode, ChaseMode, SecureMode      uint8
	AttackDest                             uint32 // quem ela ataca
	Following                              bool
	Shield, Close, Missile, Throw, Wand    world.Object
	Ammo                                   world.Object
	Fist                                   bool
	CombatDamage                           uint32 // a soma da lista
	ActCombatEntry                         int32  // a próxima entrada a ocupar
	CombatList                             [NumCombatEntries]CombatEntry
	LearningPoints                         int32
}

// InitCombat é o construtor: tudo zerado, as armas NONE e os modos padrão
// (equilibrado, sem perseguir, seguro).
//
// QUIRK: Following não é tocado.
//
// origin: TCombat::TCombat @0x080c3f20 (crcombat.c)
func (b *Combat) InitCombat() {
	b.EarliestAttackTime, b.EarliestDefendTime, b.LastDefendTime, b.LatestAttackTime = 0, 0, 0, 0
	b.AttackDest = 0
	b.Shield, b.Close, b.Missile, b.Throw, b.Wand, b.Ammo = world.None, world.None, world.None, world.None, world.None, world.None
	b.Fist = false
	b.CombatDamage, b.ActCombatEntry, b.LearningPoints = 0, 0, 0
	b.CombatList = [NumCombatEntries]CombatEntry{}
	b.AttackMode, b.ChaseMode, b.SecureMode = AttackBalanced, 0, 1
}

// CombatEnv é o que o combate pede ao resto do jogo.
type CombatEnv interface {
	Milliseconds() uint32 // ServerMilliseconds
	Round() uint32        // RoundNr
	Rand() kernel.RandomSource
	Catalog() *item.Catalog
	Print(level int32, text string)
	SendClearTarget(c *Creature)                  // sending.c, à conexão de c
	BodyObject(id uint32, pos int32) world.Object // info.c
	EffectiveProfession(p *Creature) uint8        // TPlayer::GetEffectiveProfession
	ActivePromotion(p *Creature) bool             // TPlayer::GetActivePromotion
	PartyLeader(p *Creature, former bool) uint32  // TPlayer::GetPartyLeader
	TextualEffect(obj world.Object, color int32, text string)
	Change(obj world.Object, attr item.InstanceAttribute, value uint32) result.Result
	ChangeType(obj world.Object, t item.ObjectType, value uint32) result.Result
}

// As constantes do combate.
const (
	modeDelay     = 2000 // ms sem atacar depois de trocar de modo ou de arma
	defendDelay   = 2000
	dangerRounds  = 60  // quem feriu há mais tempo não conta
	learnPoints   = 30  // ActivateLearning
	expColor      = 215 // TextualEffect da experiência
	nrLevel       = 0
	soulNumber    = 22
	soulPromoted  = 15
	soulNormal    = 120
	soulRegenTime = 240
)

// delay leva EarliestAttackTime para depois de ms (se já não está).
func (b *Combat) delay(ms uint32) {
	if b.EarliestAttackTime < ms {
		b.EarliestAttackTime = ms
	}
}

// SetAttackMode troca o modo de ataque (1–3); a troca atrasa o próximo
// ataque em 2 s.
// origin: TCombat::SetAttackMode @0x080c4e70 (crcombat.c)
func (r *Registry) SetAttackMode(c *Creature, mode uint8, env CombatEnv) {
	if mode-1 > 2 {
		r.errorf("TCombat::SetAttackMode: Ung\xfcltiger Angriffsmodus %d.\n", mode)
		return
	}
	if mode != c.AttackMode {
		c.delay(env.Milliseconds() + modeDelay)
		c.AttackMode = mode
	}
}

// SetChaseMode troca o modo de perseguição (0–1).
// origin: TCombat::SetChaseMode @0x080c4ee0 (crcombat.c)
func (r *Registry) SetChaseMode(c *Creature, mode uint8) {
	if mode > 1 {
		r.errorf("TCombat::SetChaseMode: Ung\xfcltiger Verfolgungsmodus %d.\n", mode)
		return
	}
	c.ChaseMode = mode
}

// SetSecureMode troca o modo seguro (0–1).
// origin: TCombat::SetSecureMode @0x080c4f10 (crcombat.c)
func (r *Registry) SetSecureMode(c *Creature, mode uint8) {
	if mode > 1 {
		r.errorf("TCombat::SetSecureMode: Ung\xfcltiger Sicherheitsmodus %d.\n", mode)
		return
	}
	c.SecureMode = mode
}

// StopAttack para o ataque: com delay, só marca a última rodada de ataque;
// sem, solta o alvo (e um jogador recebe o aviso).
// origin: TCombat::StopAttack @0x080c4f40 (crcombat.c)
func (r *Registry) StopAttack(c *Creature, delay int32, env CombatEnv) {
	if delay != 0 {
		c.LatestAttackTime = env.Round() + uint32(delay)
		return
	}
	c.AttackDest = 0
	if c.Type == TypePlayer {
		env.SendClearTarget(c)
	}
}

// DelayAttack atrasa o próximo ataque em ms.
// origin: TCombat::DelayAttack @0x080c4f80 (crcombat.c)
func (r *Registry) DelayAttack(c *Creature, ms int32, env CombatEnv) {
	c.delay(env.Milliseconds() + uint32(ms))
}

// CheckCombatValues refaz as armas e a munição; se algo mudou, o próximo
// ataque espera 2 s.
// origin: TCombat::CheckCombatValues @0x080c4fc0 (crcombat.c)
func (r *Registry) CheckCombatValues(c *Creature, env CombatEnv) {
	old := [...]world.Object{c.Missile, c.Wand, c.Close, c.Shield, c.Throw, c.Ammo}
	fist := c.Fist
	r.GetWeapon(c, env)
	r.GetAmmo(c, env)
	if old != [...]world.Object{c.Missile, c.Wand, c.Close, c.Shield, c.Throw, c.Ammo} || fist != c.Fist {
		c.delay(env.Milliseconds() + modeDelay)
	}
}

// GetWeapon acha as armas nas mãos: as que o nível e a vocação (de um
// jogador) permitem, pelo tipo (escudo, arco, varinha, arremesso, arma
// de perto); sem nenhuma arma, punhos.
// origin: TCombat::GetWeapon @0x080c5590 (crcombat.c)
func (r *Registry) GetWeapon(c *Creature, env CombatEnv) {
	st := r.Store
	c.Missile, c.Wand, c.Close, c.Shield, c.Throw, c.Ammo = world.None, world.None, world.None, world.None, world.None, world.None
	c.Fist = true
	if !st.Exists(c.Object) {
		r.errorf("TCombat::GetWeapon: Kreatur-Objekt existiert nicht.\n")
		return
	}
	for pos := int32(5); pos <= 6; pos++ {
		obj := env.BodyObject(c.ID, pos)
		if obj == world.None {
			continue
		}
		t := st.Type(obj)
		if t.HasFlag(item.FlagRestrictLevel) && c.Skills.Skills[nrLevel].Get() < int32(t.Attribute(item.AttrMinimumLevel)) {
			continue
		}
		if t.HasFlag(item.FlagRestrictProfession) && c.Type == TypePlayer &&
			int32(t.Attribute(item.AttrProfessions))&(1<<env.EffectiveProfession(c)) == 0 {
			continue
		}
		if t.HasFlag(item.FlagShield) {
			c.Shield = obj
		}
		if t.HasFlag(item.FlagBow) {
			c.Missile, c.Fist = obj, false
		}
		if t.HasFlag(item.FlagWand) {
			c.Wand, c.Fist = obj, false
		}
		if t.HasFlag(item.FlagThrow) {
			c.Throw, c.Fist = obj, false
		}
		if t.HasFlag(item.FlagWeapon) {
			c.Close, c.Fist = obj, false
		}
	}
}

// GetAmmo acha a munição: a arma de arremesso, a varinha ou, com um arco,
// o que está na posição da munição (se é munição do tipo dele).
// origin: TCombat::GetAmmo @0x080c5840 (crcombat.c)
func (r *Registry) GetAmmo(c *Creature, env CombatEnv) {
	st := r.Store
	if c.Missile == world.None {
		if c.Throw != world.None {
			c.Ammo = c.Throw
		} else if c.Wand != world.None {
			c.Ammo = c.Wand
		}
		return
	}
	c.Ammo = env.BodyObject(c.ID, 10)
	if c.Ammo == world.None {
		return
	}
	t := st.Type(c.Ammo)
	if !t.HasFlag(item.FlagAmmo) || t.Attribute(item.AttrAmmoType) != st.Type(c.Missile).Attribute(item.AttrBowAmmoType) {
		c.Ammo = world.None
	}
}

// GetDistance é o alcance do ataque: 1 de perto (ou punhos), 2 arremessando,
// 3 com arco ou varinha, 0 sem nada.
// origin: TCombat::GetDistance @0x080c4420 (crcombat.c)
func (r *Registry) GetDistance(c *Creature) int32 {
	switch {
	case c.Close != world.None || c.Fist:
		return 1
	case c.Throw != world.None:
		return 2
	case c.Missile != world.None || c.Wand != world.None:
		return 3
	}
	return 0
}

// GetArmorStrength é a armadura: a das peças com ARMOR na posição delas
// mais a da raça; acima de 1, entre a metade e quase o todo (o rand() da
// glibc), em 16 bits.
// origin: TCombat::GetArmorStrength @0x080c50d0 (crcombat.c)
func (r *Registry) GetArmorStrength(c *Creature, races *Races, env CombatEnv) uint16 {
	st := r.Store
	var armor uint16
	for pos := int32(1); pos <= 10; pos++ {
		obj := env.BodyObject(c.ID, pos)
		if !st.Exists(obj) {
			continue
		}
		t := st.Type(obj)
		if !t.HasFlag(item.FlagClothes) || int32(t.Attribute(item.AttrBodyPosition)) != pos || !t.HasFlag(item.FlagArmor) {
			continue
		}
		armor += uint16(t.Attribute(item.AttrArmorValue))
	}
	armor += uint16(races.Data[c.Race].Armor)
	if armor > 1 {
		half := armor / 2
		armor = half + uint16(env.Rand().Int31()%int32(half))
	}
	return armor
}

// AddDamageToCombatList soma o dano de attacker à lista: na entrada dele,
// ou na próxima (que dá a volta em 20).
// origin: TCombat::AddDamageToCombatList @0x080c5220 (crcombat.c)
func (r *Registry) AddDamageToCombatList(c *Creature, attacker uint32, damage uint16, env CombatEnv) {
	c.CombatDamage += uint32(damage)
	for i := range c.CombatList {
		if e := &c.CombatList[i]; e.ID == attacker {
			e.Damage += uint32(damage)
			e.TimeStamp = int32(env.Round())
			return
		}
	}
	c.CombatList[c.ActCombatEntry] = CombatEntry{ID: attacker, Damage: uint32(damage), TimeStamp: int32(env.Round())}
	if c.ActCombatEntry++; c.ActCombatEntry == NumCombatEntries {
		c.ActCombatEntry = 0
	}
}

// GetDamageByCreature é o dano que id fez (0 se não está na lista).
// origin: TCombat::GetDamageByCreature @0x080c54d0 (crcombat.c)
func (r *Registry) GetDamageByCreature(c *Creature, id uint32) uint32 {
	for _, e := range c.CombatList {
		if e.ID == id {
			return e.Damage
		}
	}
	return 0
}

// GetMostDangerousAttacker é quem mais feriu nas últimas 60 rodadas (o
// primeiro, num empate).
// origin: TCombat::GetMostDangerousAttacker @0x080c5500 (crcombat.c)
func (r *Registry) GetMostDangerousAttacker(c *Creature, env CombatEnv) uint32 {
	var id, best uint32
	limit := int32(env.Round()) - dangerRounds
	for _, e := range c.CombatList {
		if e.TimeStamp > limit && e.Damage > best {
			id, best = e.ID, e.Damage
		}
	}
	return id
}

// TypeToSkill é o skill do tipo de arma: 1 espada, 2 clava, 3 machado, 4
// escudo, 5 e 6 distância; o resto, punhos.
// origin: TCombat::TypeToSkill @0x080c5540 (crcombat.c)
func TypeToSkill(t int32) uint16 {
	switch t {
	case 1:
		return skill.NrSword
	case 2:
		return skill.NrClub
	case 3:
		return skill.NrAxe
	case 4:
		return skill.NrShielding
	case 5, 6:
		return skill.NrDistance
	}
	return skill.NrFist
}

// DistributeExperiencePoints divide exp entre quem feriu e ainda está vivo,
// pelo dano de cada um. Um jogador morto por outro só dá experiência fora
// da mesma party, a quem tem menos de 110% do nível dele, e menos quanto
// mais perto; um jogador que ganha pelo menos o próprio nível recupera a
// alma.
// origin: TCombat::DistributeExperiencePoints @0x080c5290 (crcombat.c)
func (r *Registry) DistributeExperiencePoints(c *Creature, exp uint32, env CombatEnv) {
	env.Print(3, fmt.Sprintf("%s ist gestorben. Verteile %d EXP...\n", c.Name, int32(exp)))
	if c.CombatDamage == 0 {
		return
	}
	for _, e := range c.CombatList {
		q := r.Get(e.ID)
		if q == nil || q.IsDead {
			continue
		}
		amount := exp * e.Damage / c.CombatDamage
		if c.Type == TypePlayer && q.Type == TypePlayer {
			if env.PartyLeader(c, true) != 0 && env.PartyLeader(c, true) == env.PartyLeader(q, true) {
				continue
			}
			lv, ql := c.Skills.Skills[nrLevel].Get(), q.Skills.Skills[nrLevel].Get()
			limit := lv * 11 / 10
			if ql >= limit {
				continue
			}
			amount = uint32((limit - ql) * int32(amount) / lv)
			env.Print(3, fmt.Sprintf("%s erh\xe4lt %d EXP.\n", q.Name, int32(amount)))
		}
		if amount == 0 {
			continue
		}
		if q.Type == TypePlayer && int32(amount) >= q.Skills.Skills[nrLevel].Get() {
			cycle := int32(soulNormal)
			if env.ActivePromotion(q) {
				cycle = soulPromoted
			}
			count := q.Skills.Skills[soulNumber].TimerValue() % cycle
			if count == 0 {
				count = cycle
			}
			q.Skills.SetTimer(soulNumber, soulRegenTime/cycle, count, cycle, -1)
		}
		q.Skills.Skills[nrLevel].Increase(int32(amount))
		env.TextualEffect(q.Object, expColor, fmt.Sprint(int32(amount)))
	}
}

// GetAttackValue é o ataque e o skill: da arma de perto, da arma de
// arremesso, nada com a varinha, da munição com o arco, ou o da raça.
// origin: TCombat::GetAttackValue @0x080c6b20 (crcombat.c)
func (r *Registry) GetAttackValue(c *Creature, races *Races) (value int16, nr uint16) {
	st := r.Store
	var kind int32
	switch {
	case c.Close != world.None:
		t := st.Type(c.Close)
		kind = int32(uint16(t.Attribute(item.AttrWeaponType)))
		value = int16(t.Attribute(item.AttrWeaponAttackValue))
	case c.Throw != world.None:
		kind, value = 6, int16(st.Type(c.Throw).Attribute(item.AttrThrowAttackValue))
	case c.Wand != world.None:
	case c.Missile != world.None:
		kind, value = 5, int16(st.Type(c.Ammo).Attribute(item.AttrAmmoAttackValue))
	default:
		value = int16(uint16(races.Data[c.Race].Attack))
	}
	return value, TypeToSkill(kind)
}

// GetDefendValue é a defesa e o skill: do escudo, da arma de perto, da
// arma de arremesso, nada com o arco, ou a da raça.
// origin: TCombat::GetDefendValue @0x080c6c90 (crcombat.c)
func (r *Registry) GetDefendValue(c *Creature, races *Races) (value int16, nr uint16) {
	st := r.Store
	var kind int32
	switch {
	case c.Shield != world.None:
		kind, value = 4, int16(st.Type(c.Shield).Attribute(item.AttrShieldDefendValue))
	case c.Close != world.None:
		t := st.Type(c.Close)
		kind = int32(uint16(t.Attribute(item.AttrWeaponType)))
		value = int16(t.Attribute(item.AttrWeaponDefendValue))
	case c.Throw != world.None:
		kind, value = 6, int16(st.Type(c.Throw).Attribute(item.AttrThrowDefendValue))
	case c.Missile != world.None:
		kind = 5
	default:
		value = int16(uint16(races.Data[c.Race].Defend))
	}
	return value, TypeToSkill(kind)
}

// GetAttackDamage é o dano do ataque: o ataque com o modo (+20% ofensivo,
// −40% defensivo), sorteado pelo skill (que aprende com pontos de
// aprendizado, gastos um a um).
// origin: TCombat::GetAttackDamage @0x080c6e00 (crcombat.c)
func (r *Registry) GetAttackDamage(c *Creature, races *Races, env CombatEnv) int32 {
	v, nr := r.GetAttackValue(c, races)
	s := c.Skills.Skills[nr]
	switch c.AttackMode {
	case AttackOffensive:
		v += int16(int32(v) * 2 / 10)
	case AttackDefensive:
		v -= int16(int32(v) * 4 / 10)
	}
	v = int16(s.ProbeValue(env.Rand(), int32(v), c.LearningPoints > 0))
	if c.LearningPoints > 0 {
		c.LearningPoints--
	}
	return int32(v)
}

// GetDefendDamage é a defesa contra um ataque: nada antes de 2 s da última
// defesa; a defesa com o modo (−40% ofensivo, +80% defensivo; quem não
// ataca nem segue alguém e já pode atacar defende como defensivo),
// sorteada pelo skill; o escudo aprende (com pontos de aprendizado) e se
// gasta. Devolve o RESULT que o desgaste lança.
// origin: TCombat::GetDefendDamage @0x080c6ee0 (crcombat.c)
func (r *Registry) GetDefendDamage(c *Creature, races *Races, env CombatEnv) (int32, result.Result) {
	st := r.Store
	if env.Milliseconds() < c.EarliestDefendTime {
		return 0, result.NoError
	}
	c.EarliestDefendTime = c.LastDefendTime + defendDelay
	c.LastDefendTime = env.Milliseconds()
	v, nr := r.GetDefendValue(c, races)
	s := c.Skills.Skills[nr]
	mode := c.AttackMode
	if (c.Following || c.AttackDest == 0) && c.EarliestAttackTime <= env.Milliseconds() {
		mode = AttackDefensive
	}
	switch mode {
	case AttackOffensive:
		v -= int16(int32(v) * 4 / 10)
	case AttackDefensive:
		v += int16(int32(v) * 8 / 10)
	}
	if nr == 0 {
		return int32(v), result.NoError
	}
	learn := c.Shield != world.None && c.LearningPoints > 0
	v = int16(s.ProbeValue(env.Rand(), int32(v), learn))
	if learn {
		c.LearningPoints--
	}
	if c.Shield == world.None || !st.Type(c.Shield).HasFlag(item.FlagWearOut) {
		return int32(v), result.NoError
	}
	if uses := st.Attribute(c.Shield, item.InstanceRemainingUses); uses > 1 {
		return int32(v), env.Change(c.Shield, item.InstanceRemainingUses, uses-1)
	}
	t := st.Type(c.Shield)
	if res := env.ChangeType(c.Shield, env.Catalog().Type(int32(t.Attribute(item.AttrWearOutTarget))), 0); res != result.NoError {
		return 0, res
	}
	if !st.Exists(c.Shield) || !st.Type(c.Shield).HasFlag(item.FlagShield) {
		r.CheckCombatValues(c, env)
	}
	return int32(v), result.NoError
}

// ActivateLearning dá 30 pontos de aprendizado.
// origin: TCombat::ActivateLearning @0x080c7180 (crcombat.c)
func (r *Registry) ActivateLearning(c *Creature) { c.LearningPoints = learnPoints }
