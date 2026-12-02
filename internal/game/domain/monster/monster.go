package monster

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Os monstros (crnonpl.c): o construtor (o nome, os skills e a roupa da
// raça, o inventário sorteado), o destrutor, os estímulos, o mestre (os
// invocados e os convencidos) e o alvo.

// Monster é um TMonster.
type Monster struct {
	npc.Nonplayer
	Home   int32  // o ninho (0: nenhum)
	Master uint32 // quem invocou ou convenceu (0: nenhum)
	Target uint32 // o alvo
}

// Os estados de um monstro (TNonplayer::State).
const (
	StateSleeping = 0
	StateIdle     = 1
	StateTarget   = 2 // atacado, com alvo
	StatePanic    = 6 // atacado, sem alvo
)

// Env é o mundo dos monstros.
type Env interface {
	npc.ListEnv
	GetCreature(id uint32) *creature.Creature
	MonsterOf(c *creature.Creature) *Monster // o TMonster de uma criatura do tipo monstro
	Owner(c *creature.Creature) skill.Owner
	SkillLog() skill.Log
	Races() *creature.Races
	Catalog() *item.Catalog
	SetID(c *creature.Creature, id uint32)
	SetOnMap(c *creature.Creature) bool
	BodyContainer(id uint32, pos int32) world.Object                                        // GetBodyContainer (info.c)
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) // operate.c
	CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result)
	Delete(obj world.Object, count int32) result.Result
	Container(obj world.Object) world.Object
	ObjectType(obj world.Object) item.ObjectType
	FirstInContainer(con world.Object) world.Object // GetFirstContainerObject
	Random(min, max int32) int32
	CheckCombatValues(c *creature.Creature)
	SetAttackMode(c *creature.Creature, mode uint8)
	ToDoWait(c *creature.Creature, ms int32)
	ToDoStart(c *creature.Creature)
	ToDoYield(c *creature.Creature)
	ToDoClear(c *creature.Creature)
	RotateTo(c, target *creature.Creature) // TCreature::Rotate(TCreature*)
	GraphicalEffect(x, y, z, effect int32)
	NotifyMonsterhomeOfDeath(home int32)
	DistributeExperiencePoints(c *creature.Creature, exp uint32)
	CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32) // TCreature::CreatureMoveStimulus
	SearchFreeField(x, y, z *int32, distance int32, house uint16, jump bool) bool
}

const (
	bodyContainerSlot = 3   // o lugar da mochila
	chanceMax         = 999 // random(0, 999) contra a Probability
	attackModeBalance = 2
	effectPuff        = 3  // o monstro some sem morrer
	effectTeleport    = 11 // CreateMonster com efeito
	freeFieldDistance = 2
	maxNameLen        = 29 // o snprintf com 30
	numRaceMax        = 0x1ff
	firstNonplayerID  = 0x40000000 // IsPeaceful: o mestre é um jogador
)

// os tipos que vão para a mochila (e não para o corpo)
var bagFlags = []item.Flag{item.FlagWeapon, item.FlagShield, item.FlagBow, item.FlagThrow, item.FlagWand,
	item.FlagWearOut, item.FlagExpire, item.FlagExpireStop}

// New é o construtor de TMonster: a raça, a posição (também o início), o
// ninho e o mestre. Um mestre que é um invocado passa o lugar para o mestre
// dele (com o erro); o mestre ganha um invocado e passa o fim da vida.
// Depois o nome (com o artigo), os skills, a roupa, o ID, as listas e o
// mapa. Sem mestre, o inventário da raça é sorteado; por fim os valores de
// combate, o modo de ataque e a primeira espera.
//
// Sem o mestre, o erro e o monstro fica sem ID e fora das listas; sem lugar
// no mapa, o erro e ele fica nas listas sem o resto.
//
// QUIRK: os objetos da mochila são criados com o valor 0 (a quantidade dos
// empilháveis se perde).
//
// origin: TMonster::TMonster @0x080b8c70 (crnonpl.c)
func New(race, x, y, z, home int32, master uint32, list *npc.Nonplayers, env Env) *Monster {
	c := &creature.Creature{}
	m := &Monster{Nonplayer: npc.Nonplayer{Creature: c}}
	m.Self = m
	c.Init(env.Owner(c), env.SkillLog())
	c.Type, m.State, c.Race = creature.TypeMonster, StateIdle, race
	c.Start = world.Point{X: x, Y: y, Z: z}
	c.Position = c.Start
	m.Home, m.Target, m.Master = home, 0, master
	for m.Master != 0 {
		mc := env.GetCreature(m.Master)
		if mc == nil {
			env.Error("TMonster::TMonster: Master existiert nicht.\n")
			return m
		}
		if mc.Type == creature.TypeMonster {
			if mm := env.MonsterOf(mc); mm.Master != 0 {
				env.Error("TMonster::TMonster: Kinder d\xfcrfen keine eigenen Kinder erschaffen.\n")
				m.Master = mm.Master
				continue
			}
		}
		mc.SummonedCreatures++
		c.LifeEndRound = mc.LifeEndRound
		break
	}
	rd := &env.Races().Data[race]
	if rd.Article != "" {
		c.Name = rd.Article + " " + rd.Name
		if len(c.Name) > maxNameLen {
			c.Name = c.Name[:maxNameLen]
		}
	} else {
		c.Name = rd.Name
	}
	c.Skills.SetSkills(race, env.Races())
	c.Outfit, c.OrgOutfit = rd.Outfit, rd.Outfit
	env.SetID(c, 0)
	list.SetInList(&m.Nonplayer, env)
	if !env.SetOnMap(c) {
		env.Error("TMonster::TMonster: Kann Monster nicht auf die Karte setzen.\n")
		return m
	}
	if m.Master == 0 && len(rd.Items) > 0 {
		if res := m.inventory(race, rd, env); res != result.NoError {
			env.Error(fmt.Sprintf("TMonster::TMonster: Exception %d bei Rasse %d.\n", res, race))
		}
	}
	env.CheckCombatValues(c)
	env.SetAttackMode(c, attackModeBalance)
	env.ToDoWait(c, 0)
	env.ToDoStart(c)
	return m
}

// inventory sorteia o inventário da raça: as armas e o que se gasta numa
// mochila nova, o resto no corpo (CreateAtCreature). Um objeto que cai no
// mapa é apagado (com o erro). Um RESULT ao criar na mochila só passa ao
// próximo objeto; os outros interrompem e voltam. A mochila vazia é
// apagada.
func (m *Monster) inventory(race int32, rd *creature.Race, env Env) result.Result {
	c := m.Creature
	cat := env.Catalog()
	bag, res := env.Create(env.BodyContainer(c.ID, bodyContainerSlot), cat.SpecialObject(item.MeaningInventoryContainer), 0)
	if res != result.NoError {
		return res
	}
	for i := range rd.Items {
		it := &rd.Items[i]
		if env.Random(0, chanceMax) > it.Probability {
			continue
		}
		amount := env.Random(1, it.Maximum)
		repeat := int32(1)
		if !it.Type.HasFlag(item.FlagCumulative) {
			repeat, amount = amount, 0
		}
	next:
		for j := int32(0); j < repeat; j++ {
			var obj world.Object
			inBag := false
			for _, f := range bagFlags {
				if it.Type.HasFlag(f) {
					inBag = true
					break
				}
			}
			if inBag {
				if obj, res = env.Create(bag, it.Type, 0); res != result.NoError {
					env.Error(fmt.Sprintf("TMonster::TMonster: Exception %d bei Rasse %d, ggf. CarryStrength erh\xf6hen.\n", res, race))
					break next
				}
			} else if obj, res = env.CreateAtCreature(c.ID, it.Type, uint32(amount)); res != result.NoError {
				return res
			}
			if env.ObjectType(env.Container(obj)).ID() == 0 {
				env.Error(fmt.Sprintf("TMonster::TMonster: Objekt f\xe4llt auf die Karte. CarryStrength f\xfcr Rasse %d erh\xf6hen.\n", race))
				if res = env.Delete(obj, -1); res != result.NoError {
					return res
				}
			}
		}
	}
	if env.FirstInContainer(bag) == world.None {
		return env.Delete(bag, -1)
	}
	return result.NoError
}

// Destroy é o destrutor de TMonster: o morto sem mestre divide a
// experiência da raça; o que some sem morrer deixa o efeito; o ninho fica
// sabendo; o mestre perde um invocado; e o destrutor de TNonplayer.
//
// origin: TMonster::~TMonster @0x080b9290 (crnonpl.c)
func (m *Monster) Destroy(list *npc.Nonplayers, env Env) {
	c := m.Creature
	if c.IsDead {
		if m.Master == 0 {
			env.DistributeExperiencePoints(c, uint32(env.Races().Data[c.Race].ExperiencePoints))
		}
	} else {
		env.GraphicalEffect(c.Position.X, c.Position.Y, c.Position.Z, effectPuff)
	}
	if m.Home != 0 {
		env.NotifyMonsterhomeOfDeath(m.Home)
	}
	if m.Master != 0 {
		if mc := env.GetCreature(m.Master); mc != nil && mc.SummonedCreatures > 0 {
			mc.SummonedCreatures--
		}
	}
	m.Nonplayer.Destroy(list, env)
}

// CreatureMoveStimulus: o próprio monstro que aparece acorda; dormindo, um
// jogador (ou o invocado de um jogador) que se mexe o acorda; e o aviso
// segue para o de TCreature (menos quando é ele mesmo, um NPC ou um
// monstro que não é de jogador).
//
// origin: TMonster::CreatureMoveStimulus @0x080baef0 (crnonpl.c)
func (m *Monster) CreatureMoveStimulus(id uint32, kind int32, env Env) {
	c := m.Creature
	if id == c.ID {
		if m.State == StateSleeping && kind != 0 {
			m.State = StateIdle
			env.ToDoYield(c)
		}
		return
	}
	if m.State == StateSleeping && kind != 0 {
		o := env.GetCreature(id)
		if o == nil {
			env.Error(fmt.Sprintf("TMonster::CreatureMoveStimulus: Kreatur %d existiert nicht.\n", int32(id)))
			return
		}
		switch o.Type {
		case creature.TypeNPC:
			return
		case creature.TypeMonster:
			om := env.MonsterOf(o)
			if om.Master == 0 {
				return
			}
			if mc := env.GetCreature(om.Master); mc == nil || mc.Type != creature.TypePlayer {
				return
			}
		}
		m.State = StateIdle
		env.ToDoYield(c)
	}
	env.CreatureMoveStimulus(c, id, kind)
}

// DamageStimulus: um dano de verdade acorda o monstro (sem alvo, em
// pânico) e o parado passa a lutar.
//
// origin: TMonster::DamageStimulus @0x080baff0 (crnonpl.c)
func (m *Monster) DamageStimulus(attacker uint32, damage int32, env Env) {
	if attacker == 0 || damage == 0 {
		return
	}
	switch m.State {
	case StateSleeping:
		m.State = StateTarget
		if m.Target == 0 {
			m.State = StatePanic
		}
		env.ToDoYield(m.Creature)
		return
	case StateIdle:
		m.State = StateTarget
	}
	if m.Target == 0 {
		m.State = StatePanic
	}
}

// IsPeaceful diz se o mestre é um jogador.
//
// origin: TMonster::IsPeaceful @0x080bb870 (crnonpl.c)
func (m *Monster) IsPeaceful() bool { return m.Master != 0 && m.Master < firstNonplayerID }

// GetMaster devolve o mestre.
//
// origin: TMonster::GetMaster @0x080bc810 (crnonpl.c)
func (m *Monster) GetMaster() uint32 { return m.Master }

// CanKickBoxes: a raça empurra caixas, ou o mestre (um monstro) empurra.
//
// origin: TMonster::CanKickBoxes @0x080bb890 (crnonpl.c)
func (m *Monster) CanKickBoxes(env Env) bool {
	if env.Races().Data[m.Creature.Race].KickBoxes {
		return true
	}
	if m.Master == 0 {
		return false
	}
	mc := env.GetCreature(m.Master)
	if mc == nil || mc.Type != creature.TypeMonster {
		return false
	}
	return env.MonsterOf(mc).CanKickBoxes(env)
}

// Convince passa o monstro para o mestre novo: sai do ninho, o mestre
// antigo perde um invocado, o novo ganha; e a fila de ações recomeça.
//
// origin: TMonster::Convince @0x080bc230 (crnonpl.c)
func (m *Monster) Convince(master *creature.Creature, env Env) {
	if m.Home != 0 {
		env.NotifyMonsterhomeOfDeath(m.Home)
	}
	m.Home = 0
	if m.Master != 0 {
		if old := env.GetCreature(m.Master); old != nil {
			old.SummonedCreatures--
		}
	}
	m.Master = master.ID
	master.SummonedCreatures++
	env.ToDoClear(m.Creature)
	env.ToDoWait(m.Creature, 100)
	env.ToDoStart(m.Creature)
}

// SetTarget: o monstro sem mestre vira para o alvo novo e o ataca.
//
// origin: TMonster::SetTarget @0x080bc2c0 (crnonpl.c)
func (m *Monster) SetTarget(target *creature.Creature, env Env) {
	if target == nil {
		env.Error("TMonster::SetTarget: NewTarget ist NULL.\n")
		return
	}
	if m.Master != 0 {
		return
	}
	env.RotateTo(m.Creature, target)
	m.Target = target.ID
	env.ToDoYield(m.Creature)
}

// CreateMonster cria um monstro da raça num campo livre perto (até 2),
// com o efeito se pedido; nil com a raça inválida ou sem dados.
//
// origin: CreateMonster @0x080bc330 (crnonpl.c)
func CreateMonster(race, x, y, z, home int32, master uint32, effect bool, list *npc.Nonplayers, env Env) *Monster {
	if uint32(race-1) >= numRaceMax {
		env.Error(fmt.Sprintf("CreateMonster: Ung\xfcltige Rassennummer %d.\n", race))
		return nil
	}
	if env.Races().Data[race].Name == "" {
		env.Error(fmt.Sprintf("CreateMonster: Daten f\xfcr Rasse %d nicht definiert.\n", race))
		return nil
	}
	env.SearchFreeField(&x, &y, &z, freeFieldDistance, 0, false)
	m := New(race, x, y, z, home, master, list, env)
	if effect {
		env.GraphicalEffect(x, y, z, effectTeleport)
	}
	return m
}

// ConvinceMonster: o mestre convence o monstro (com os erros de quem
// falta ou não é monstro).
//
// origin: ConvinceMonster @0x080bc450 (crnonpl.c)
func ConvinceMonster(master, slave *creature.Creature, env Env) {
	switch {
	case master == nil:
		env.Error("ConvinceMonster: Master existiert nicht.\n")
	case slave == nil:
		env.Error("ConvinceMonster: Slave existiert nicht.\n")
	case slave.Type != creature.TypeMonster:
		env.Error("ConvinceMonster: Slave ist kein Monster.\n")
	default:
		env.MonsterOf(slave).Convince(master, env)
	}
}

// ChallengeMonster: o desafiante vira o alvo do monstro (o SetTarget,
// sem o erro do alvo NULL).
//
// origin: ChallengeMonster @0x080bc4a0 (crnonpl.c)
func ChallengeMonster(challenger, mon *creature.Creature, env Env) {
	switch {
	case challenger == nil:
		env.Error("ChallengeMonster: Herausforderer existiert nicht.\n")
	case mon == nil:
		env.Error("ChallengeMonster: Monster existiert nicht.\n")
	case mon.Type != creature.TypeMonster:
		env.Error("ChallengeMonster: Monster ist kein Monster.\n")
	default:
		env.MonsterOf(mon).SetTarget(challenger, env)
	}
}
