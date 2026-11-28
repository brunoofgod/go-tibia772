package creature

import (
	"fmt"
	"math"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// RightNoLogoutBlock é o direito NO_LOGOUT_BLOCK (RIGHT).
const RightNoLogoutBlock = 70

// worldNoPvP é o tipo de mundo sem PvP (WorldType 1).
const worldNoPvP = 1

// Env é o que a criatura pede ao resto do jogo: globais e módulos ainda não
// portados.
type Env interface {
	Round() uint32        // RoundNr
	Milliseconds() uint32 // ServerMilliseconds
	SetMilliseconds(v uint32)
	WorldType() int32
	LagDetected() bool // communication.c
	GameEnding() bool  // main.c
	CheckRight(id uint32, right int32) bool
	// ConnectionLogout é TConnection::Logout(delay, true) da conexão.
	ConnectionLogout(c *Creature, delay int32)
	StopAttack(c *Creature, delay int32) // TCombat::StopAttack
	SendPlayerData(c *Creature)          // sending.c
	Execute(c *Creature)                 // TCreature::Execute (crmove.c)
}

// Virtuals são os métodos virtuais (e os de TPlayer que crmain.c chama
// direto) da criatura concreta.
type Virtuals interface {
	Death()                   // virtual Death
	Delete()                  // delete: o destrutor virtual
	CheckState()              // TPlayer::CheckState (só jogadores)
	ClearPlayerkillingMarks() // TPlayer::ClearPlayerkillingMarks (só jogadores)
}

// Init é o construtor de TCreature: os campos que ele zera, o raio
// máximo, a perda de inventário 2 (tudo) e os 25 skills, de master.
//
// QUIRK: o nome, as roupas, o sexo, a raça, o tipo e a vocação não são
// tocados.
//
// origin: TCreature::TCreature @0x0809f0c0 (crmain.c)
func (c *Creature) Init(master skill.Owner, log skill.Log) {
	c.Skills = &skill.Base{Log: log}
	c.Object = 0
	c.LoggingOut, c.LogoutAllowed = false, false
	c.ID, c.Connected, c.nextHash, c.NextChain = 0, false, nil, 0
	c.EarliestLogoutRound, c.EarliestProtectionZoneRound = 0, 0
	c.EarliestYellRound, c.EarliestTradeChannelRound, c.EarliestSpellTime, c.EarliestMultiuseTime = 0, 0, 0, 0
	c.EarliestWalkTime, c.LifeEndRound = 0, 0
	c.FirstKnowingConnection = nil
	c.ActToDo, c.NrToDo, c.NextWakeup = 0, 0, 0
	c.Start.X, c.Start.Y, c.Start.Z = 0, 0, 0
	c.Position.X, c.Position.Y, c.Position.Z = 0, 0, 0
	c.Direction, c.Radius = 0, math.MaxInt32
	c.Stop, c.LockToDo = false, false
	c.IsDead, c.LoseInventory = false, 2
	for nr := uint16(0); nr < skill.Count; nr++ {
		c.Skills.NewSkill(nr, master)
	}
	c.Murderer = ""
	c.SummonedCreatures, c.FireDamageOrigin, c.PoisonDamageOrigin, c.EnergyDamageOrigin = 0, 0, 0, 0
}

// StartLogout começa a saída: com force (ou com lag) ela já é permitida;
// o cliente de um jogador recebe o aviso; o ataque para (em 60 s, sem
// stopNow).
// origin: TCreature::StartLogout @0x080a0970 (crmain.c)
func (c *Creature) StartLogout(env Env, force, stopNow bool) {
	c.LoggingOut = true
	if force || env.LagDetected() {
		c.LogoutAllowed = true
	}
	if c.Type == TypePlayer && c.Connected {
		env.ConnectionLogout(c, 0)
	}
	delay := int32(60)
	if stopNow {
		delay = 0
	}
	env.StopAttack(c, delay)
}

// Os resultados de LogoutPossible.
const (
	LogoutOK       = 0
	LogoutInFight  = 1 // lutou há pouco
	LogoutNoLogout = 2 // num campo de onde não se sai
)

// LogoutPossible diz se a criatura pode sair (e marca que pode): o fim do
// jogo e a morte sempre deixam; quem lutou há pouco só com lag; um campo
// sem logout nunca.
// origin: TCreature::LogoutPossible @0x080a0a00 (crmain.c)
func (c *Creature) LogoutPossible(env Env, st Store) int32 {
	if c.LogoutAllowed || env.GameEnding() || c.IsDead {
		return LogoutOK
	}
	if c.EarliestLogoutRound > env.Round() && !env.LagDetected() {
		return LogoutInFight
	}
	if st.IsNoLogoutField(c.Position.X, c.Position.Y, c.Position.Z) {
		return LogoutNoLogout
	}
	c.LogoutAllowed = true
	return LogoutOK
}

// Store é o mapa que a criatura consulta.
type Store interface {
	IsProtectionZone(x, y, z int32) bool
	IsNoLogoutField(x, y, z int32) bool
	CoordinateFlag(x, y, z int32, f item.Flag) bool
}

// BlockLogout impede o jogador de sair por delay rodadas (e, com pz, de
// entrar numa zona de proteção), e atualiza o ícone. Num mundo sem PvP
// não há bloqueio de zona; NO_LOGOUT_BLOCK não é bloqueado; um jogador
// sem conexão só é bloqueado se já está fora da zona de proteção.
//
// QUIRK: sem pz, o bloqueio da zona só é estendido, nunca criado.
//
// origin: TCreature::BlockLogout @0x080a0a90 (crmain.c)
func (c *Creature) BlockLogout(env Env, self Virtuals, delay int32, pz bool) {
	if env.WorldType() == worldNoPvP {
		pz = false
	}
	if c.Type != TypePlayer || env.CheckRight(c.ID, RightNoLogoutBlock) {
		return
	}
	round := env.Round()
	if !pz && c.EarliestProtectionZoneRound < round && !c.Connected {
		return
	}
	end := uint32(delay) + round
	if (pz || c.EarliestProtectionZoneRound > round) && end > c.EarliestProtectionZoneRound {
		c.EarliestProtectionZoneRound = end
	}
	if end > c.EarliestLogoutRound {
		c.EarliestLogoutRound = end
	}
	self.CheckState()
}

// Health é a vida em porcentagem: 1 com pouca vida, 0 morta.
// origin: TCreature::GetHealth @0x080a0b70 (crmain.c)
func (c *Creature) Health(log Log) int32 {
	hp := c.Skills.Skills[skill.NrHitpoints]
	if hp.Max <= 0 {
		if !c.IsDead {
			log.Error(fmt.Sprintf("TCreature::GetHealth: MaxHitpoints von %s ist %d, obwohl sie nicht tot ist.\n", c.Name, hp.Max))
		}
		return 0
	}
	if pct := hp.Get() * 100 / hp.Max; pct > 0 {
		return pct
	}
	if hp.Get() != 0 {
		return 1
	}
	return 0
}

// Speed é a velocidade: 80 + 2 × GoStrength.
// origin: TCreature::GetSpeed @0x080a0bf0 (crmain.c)
func (c *Creature) Speed(log Log) int32 {
	g := c.Skills.Skills[skill.NrGoStrength]
	if g == nil {
		log.Error("TCreature::GetSpeed: Kein Skill GOSTRENGTH vorhanden.\n")
		return 0
	}
	return 2*g.Get() + 80
}

// Death marca a criatura morta e saindo.
// origin: TCreature::Death @0x080a0c20 (crmain.c)
func (c *Creature) Death() { c.IsDead, c.LoggingOut = true, true }

// JumpPossible é o JumpPossible de info.c.
type JumpPossible func(x, y, z int32, avoidPlayers bool) bool

// MovePossible diz se a criatura pode ir para x/y/z: chão sem UNPASS (num
// pulo, JumpPossible) e, sem execute, sem AVOID.
// origin: TCreature::MovePossible @0x080a2010 (crmain.c)
func (c *Creature) MovePossible(st Store, jump JumpPossible, x, y, z int32, execute, jumping bool) bool {
	var ok bool
	if jumping {
		ok = jump(x, y, z, false)
	} else {
		ok = st.CoordinateFlag(x, y, z, item.FlagBank) && !st.CoordinateFlag(x, y, z, item.FlagUnpass)
	}
	if !ok {
		return false
	}
	return execute || !st.CoordinateFlag(x, y, z, item.FlagAvoid)
}

// IsPeaceful diz se a criatura é pacífica (a base é).
// origin: TCreature::IsPeaceful @0x080a53a0 (crmain.c)
func (c *Creature) IsPeaceful() bool { return true }

// Master é o ID de quem a invocou (a base não tem).
// origin: TCreature::GetMaster @0x080a53b0 (crmain.c)
func (c *Creature) Master() uint32 { return 0 }

// Os estímulos da base não fazem nada.
// origin: TCreature::TalkStimulus @0x080a53c0 (crmain.c)
// origin: TCreature::DamageStimulus @0x080a53d0 (crmain.c)
// origin: TCreature::IdleStimulus @0x080a53e0 (crmain.c)
// origin: TCreature::AttackStimulus @0x080a53f0 (crmain.c)
func (c *Creature) TalkStimulus(id uint32, text string)          {}
func (c *Creature) DamageStimulus(id uint32, damage, kind int32) {}
func (c *Creature) IdleStimulus()                                {}
func (c *Creature) AttackStimulus(id uint32)                     {}

// QueueEntry é uma entrada da fila de tarefas: a hora (ms) e o ID.
type QueueEntry struct{ Key, Data uint32 }

// Queue é ToDoQueue: um heap binário de mínimo, de 1 a N.
//
// origin: priority_queue<unsigned long, unsigned long> (crmain.c)
type Queue struct {
	Entries []QueueEntry // Entries[0] não é usada
	N       int
}

func (q *Queue) at(i int) *QueueEntry {
	for len(q.Entries) <= i {
		q.Entries = append(q.Entries, QueueEntry{})
	}
	return &q.Entries[i]
}

// DeleteMin tira a primeira entrada.
//
// QUIRK: a descida usa a contagem de antes, que ainda inclui a última
// entrada (já copiada para o topo).
//
// origin: priority_queue<unsigned long, unsigned long>::deleteMin @0x080a55e0 (crmain.c)
func (q *Queue) DeleteMin(log Log) {
	if q.N == 0 {
		log.Error("priority_queue::deleteMin: Warteschlange ist leer.\n")
		return
	}
	if q.N > 1 {
		*q.at(1) = *q.at(q.N)
		for i := 1; ; {
			c := 2 * i
			if c > q.N {
				break
			}
			if c < q.N && q.at(c+1).Key < q.at(c).Key {
				c++
			}
			if q.at(i).Key <= q.at(c).Key {
				break
			}
			*q.at(i), *q.at(c) = *q.at(c), *q.at(i)
			i = c
		}
	}
	q.N--
}

// ProcessSkills roda os temporizadores de cada criatura que tem algum.
// origin: ProcessSkills @0x0809dfb0 (crmain.c)
func (r *Registry) ProcessSkills() {
	for i, c := range r.List {
		if c == nil {
			r.errorf("ProcessSkills: Kreatur %d existiert nicht.\n", i)
			continue
		}
		if c.Skills.NTimer != 0 {
			c.Skills.ProcessSkills()
		}
	}
}

// ProcessCreatures é a rodada de cada criatura: a regeneração (a cada
// "comida" rodadas, fora da zona de proteção, 1 de vida e 4 de mana), o
// estado e o fim do bloqueio de logout dos jogadores, a morte de quem não
// tem vida e a saída de quem pode.
// origin: ProcessCreatures @0x0809e020 (crmain.c)
func (r *Registry) ProcessCreatures(env Env, st Store, self func(*Creature) Virtuals) {
	round := env.Round()
	for i := 0; i < len(r.List); i++ {
		c := r.List[i]
		if c == nil {
			r.errorf("ProcessCreatures: Kreatur %d existiert nicht.\n", i)
			continue
		}
		sk := c.Skills.Skills
		v := self(c)
		if f := sk[skill.NrFed].Get(); f > 0 && round%uint32(f) == 0 && !c.IsDead &&
			!st.IsProtectionZone(c.Position.X, c.Position.Y, c.Position.Z) {
			sk[skill.NrHitpoints].Change(1)
			sk[skill.NrMana].Change(4)
			if c.Type == TypePlayer {
				env.SendPlayerData(c)
			}
		}
		if c.Type == TypePlayer {
			if c.Connected {
				v.CheckState()
			}
			if c.EarliestLogoutRound != 0 && c.EarliestLogoutRound <= round {
				v.ClearPlayerkillingMarks()
				c.EarliestLogoutRound = 0
			}
		}
		if !c.IsDead && sk[skill.NrHitpoints].Get() <= 0 {
			r.errorf("ProcessCreatures: Kreatur %s ist nicht tot, obwohl sie keine HP mehr hat.\n", c.Name)
			v.Death()
		}
		if !c.LoggingOut || c.LogoutPossible(env, st) != LogoutOK {
			continue
		}
		if c.IsDead && sk[skill.NrHitpoints].Get() > 0 {
			r.errorf("ProcessCreatures: Kreatur %s hat HP, obwohl sie tot ist.\n", c.Name)
			sk[skill.NrHitpoints].Set(0)
		}
		v.Delete()
		i--
	}
}

// MoveCreatures avança o relógio em delay ms e executa as tarefas que já
// venceram, na ordem da fila.
// origin: MoveCreatures @0x0809e230 (crmain.c)
func (r *Registry) MoveCreatures(env Env, delay int32) {
	env.SetMilliseconds(env.Milliseconds() + uint32(delay))
	for q := &r.ToDo; q.N != 0 && q.at(1).Key <= env.Milliseconds(); {
		id := q.at(1).Data
		q.DeleteMin(r.Log)
		if c := r.Get(id); c != nil {
			env.Execute(c)
		}
	}
}
