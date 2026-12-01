package npc

import (
	"fmt"
	"math"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
)

// Os NPCs (crnonpl.c): a conversa (os estímulos, a fila de quem espera,
// virar para o interlocutor, o estado), andar perto de casa e o comércio
// (dar e tomar objetos e dinheiro do interlocutor).

// Os estados de um NPC (TNonplayer::State).
const (
	StateSleeping = 0 // sem jogadores por perto
	// StateIdle (1) é o mesmo número da ação Idle.
	StateTalking = 3
	StateLeaving = 4 // a conversa terminou, falta a última fala
)

// QueueEntry é quem espera para falar com o NPC e o que disse.
type QueueEntry struct {
	ID   uint32
	Text string
}

// NPCEnv é o mundo dos estímulos e do comércio do NPC.
type NPCEnv interface {
	ReactEnv
	GetCreature(id uint32) *creature.Creature
	Rotate(c *creature.Creature, dir int32)
	ToDoClear(c *creature.Creature)
	ToDoYield(c *creature.Creature)
	ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result
	// PlayersNear diz se há jogadores a até 10 campos do NPC
	// (TFindCreatures(10, 10, ID, jogadores).getNext() != 0).
	PlayersNear(n *NPC) bool
	Rand() int32 // rand()
	CoordinateFlag(x, y, z int32, f item.Flag) bool
	IsHouse(x, y, z int32) bool
	CreateAtCreature(id uint32, t item.ObjectType, value uint32) result.Result
	// CalculateChange troca as moedas (de 1, 100 e 10000) pelas que pagam
	// amount (info.c).
	CalculateChange(amount int32, one, hundred, tenThousand *int32)
}

const (
	idleWait     = 2000 // a espera entre os passeios
	vanishRounds = 30   // as rodadas sem fala até o interlocutor contar como sumido
	walkTries    = 10
	talkRangeX   = 4 // a distância (em x e y) em que o interlocutor conta como perto
	talkRangeY   = 3
	moneyPerItem = 100 // o máximo de um objeto empilhável criado de uma vez
)

func (n *NPC) errorf(env ReactEnv, format string, args ...any) {
	env.Error(fmt.Sprintf(format, args...))
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// TurnToInterlocutor vira o NPC para o interlocutor: para o eixo em que ele
// está mais longe (no empate, para o lado em x).
//
// origin: TNPC::TurnToInterlocutor @0x080b8540 (crnonpl.c)
func (n *NPC) TurnToInterlocutor(env NPCEnv) {
	c := env.GetCreature(n.Interlocutor)
	if c == nil {
		n.errorf(env, "TNPC::TurnToInterlocutor: Gespr\xe4chspartner existiert nicht.\n")
		return
	}
	dx, dy := c.Position.X-n.Creature.Position.X, c.Position.Y-n.Creature.Position.Y
	var dir int32
	switch {
	case abs32(dx) < abs32(dy) && dy >= 0:
		dir = 2
	case abs32(dx) < abs32(dy):
		dir = 0
	case dx < 0:
		dir = 3
	default:
		dir = 1
	}
	env.Rotate(n.Creature, dir)
}

// near diz se c está perto do NPC (até 4 campos em x, 3 em y, no mesmo
// andar).
func (n *NPC) near(c *creature.Creature) bool {
	p, q := c.Position, n.Creature.Position
	return abs32(p.X-q.X) <= talkRangeX && abs32(p.Y-q.Y) <= talkRangeY && p.Z == q.Z
}

// TalkStimulus é a fala de speaker perto do NPC: quem não conversa com
// ninguém e não tem fila começa a conversa (a saudação); a fala do
// interlocutor continua a conversa; a de outro é a de quem espera (busy).
//
// origin: TNPC::TalkStimulus @0x080b7400 (crnonpl.c)
func (n *NPC) TalkStimulus(speaker uint32, text *string, env NPCEnv) {
	if speaker == n.Creature.ID {
		return
	}
	if text == nil {
		n.errorf(env, "TNPC::TalkStimulus: \xdcbergebener Text existiert nicht.\n")
		return
	}
	if n.State != StateTalking && len(n.Queue) == 0 {
		env.ToDoClear(n.Creature)
		n.State = StateTalking
		n.Interlocutor = speaker
		n.TalkEndRound = env.RoundNr()
		n.Behaviour.React(n, text, SituationAddress, env)
		if n.State == StateTalking {
			n.TurnToInterlocutor(env)
		}
		return
	}
	if speaker == n.Interlocutor {
		n.TalkEndRound = env.RoundNr()
		n.Behaviour.React(n, text, SituationTalk, env)
		return
	}
	saved := n.Interlocutor
	n.Interlocutor = speaker
	n.Behaviour.React(n, text, SituationBusy, env)
	n.Interlocutor = saved
}

// IdleStimulus é a vez do NPC: na conversa, o interlocutor calado há mais
// de 30 rodadas conta como sumido; parado, atende o primeiro da fila ou
// passeia um campo (até 10 tentativas), e dorme sem jogadores por perto.
//
// origin: TNPC::IdleStimulus @0x080b75a0 (crnonpl.c)
func (n *NPC) IdleStimulus(env NPCEnv) {
	switch n.State {
	case StateTalking:
		if env.RoundNr() <= n.TalkEndRound+vanishRounds {
			env.ToDoWait(n.Creature, idleWait)
			env.ToDoStart(n.Creature)
			return
		}
		empty := ""
		n.Behaviour.React(n, &empty, SituationVanish, env)
		n.State = StateIdle
	case StateIdle:
	default:
		return
	}
	for len(n.Queue) > 0 {
		n.State = StateTalking
		env.ToDoClear(n.Creature)
		q := n.Queue[0]
		n.Interlocutor = q.ID
		if env.GetCreature(q.ID) != nil {
			// QUIRK: a fala vazia fica na fila como a string dinâmica 0, e
			// volta como NULL (react: "Text existiert nicht")
			var text *string
			if q.Text != "" {
				text = &q.Text
			}
			n.Behaviour.React(n, text, SituationAddressQueue, env)
		} else {
			n.errorf(env, "TNPC::IdleStimulus: Gespr\xe4chspartner existiert nicht.\n")
			n.State = StateIdle
		}
		n.Queue = n.Queue[1:]
		if n.State == StateTalking {
			n.TurnToInterlocutor(env)
			n.TalkEndRound = env.RoundNr()
			return
		}
	}
	c := n.Creature
	if c.LockToDo {
		return
	}
	if !env.PlayersNear(n) {
		n.State = StateSleeping
		return
	}
	for try := 0; try < walkTries; try++ {
		x, y, z := c.Position.X, c.Position.Y, c.Position.Z
		switch env.Rand() % 4 {
		case 0:
			x--
		case 1:
			x++
		case 2:
			y--
		case 3:
			y++
		}
		if !n.MovePossible(x, y, z, true, false, env) {
			continue
		}
		if r := env.ToDoGo(c, x, y, z, true, math.MaxInt32); r != result.NoError {
			n.errorf(env, "TNPC::IdleStimulus: Exception %d!\n", r)
			return
		}
		env.ToDoWait(c, idleWait)
		env.ToDoStart(c)
		return
	}
	env.ToDoWait(c, idleWait)
	env.ToDoStart(c)
}

// CreatureMoveStimulus é o aviso de que a criatura id andou (kind != 0) ou
// sumiu (0): quem está na fila e saiu de perto perde o lugar; o
// interlocutor que saiu de perto encerra a conversa (vanish); e o NPC que
// dormia acorda.
//
// Não reproduzido: com kind != 0, alguém da fila que não existe mais é
// lido no endereço NULL no original; aqui, perde o lugar.
//
// origin: TNPC::CreatureMoveStimulus @0x080b79f0 (crnonpl.c)
func (n *NPC) CreatureMoveStimulus(id uint32, kind int32, env NPCEnv) {
	self := n.Creature.ID
	for i := 0; i < len(n.Queue); i++ {
		if n.Queue[i].ID != id && id != self {
			continue
		}
		c := env.GetCreature(n.Queue[i].ID)
		if kind != 0 && c != nil && n.near(c) {
			continue
		}
		n.Queue = append(n.Queue[:i], n.Queue[i+1:]...)
		i--
	}
	if n.State == StateTalking || n.State == StateLeaving {
		if id == n.Interlocutor || id == self {
			c := env.GetCreature(n.Interlocutor)
			if c == nil {
				n.errorf(env, "TNPC::CreatureMoveStimulus: Gespr\xe4chspartner existiert nicht.\n")
				n.State = StateIdle
				env.ToDoYield(n.Creature)
				return
			}
			if kind != 0 {
				n.TurnToInterlocutor(env)
			}
			if n.State != StateLeaving && (kind == 0 || !n.near(c)) {
				empty := ""
				n.Behaviour.React(n, &empty, SituationVanish, env)
				n.State = StateIdle
				env.ToDoYield(n.Creature)
			}
			if id == self {
				return
			}
		}
	} else if id == self {
		return
	}
	if n.State == StateSleeping && kind != 0 {
		n.State = StateIdle
		env.ToDoYield(n.Creature)
	}
}

// DamageStimulus: o NPC não reage ao dano.
// origin: TNPC::DamageStimulus @0x080b7d80 (crnonpl.c)
func (n *NPC) DamageStimulus(attacker uint32, damage, kind int32) {}

// MovePossible diz se o NPC pode andar para o campo: chão que se pisa, sem
// nada a evitar, dentro do raio da posição de início, no mesmo andar, fora
// das casas.
//
// origin: TNPC::MovePossible @0x080b7d90 (crnonpl.c)
func (n *NPC) MovePossible(x, y, z int32, execute, jump bool, env NPCEnv) bool {
	if !env.CoordinateFlag(x, y, z, item.FlagBank) || env.CoordinateFlag(x, y, z, item.FlagUnpass) {
		return false
	}
	if env.CoordinateFlag(x, y, z, item.FlagAvoid) {
		return false
	}
	s, r := n.Creature.Start, n.Creature.Radius
	if abs32(x-s.X) > r || abs32(y-s.Y) > r || z != s.Z {
		return false
	}
	return !env.IsHouse(x, y, z)
}

// typeName é o getName(1) do tipo, com "(null)" para o printf sem nome.
func typeName(t item.ObjectType) string {
	if name, ok := t.Name(1); ok {
		return name
	}
	return "(null)"
}

// GiveTo dá amount objetos do tipo ao interlocutor: os empilháveis em
// pilhas de até 100, os outros um a um (com o Data do NPC). O tipo 0 ou
// sem nome é um erro; um RESULT interrompe e vira o erro.
//
// origin: TNPC::GiveTo @0x080b7ec0 (crnonpl.c)
func (n *NPC) GiveTo(t item.ObjectType, amount int32, env NPCEnv) {
	if amount == 0 {
		return
	}
	if _, ok := t.Name(1); t.ID() == env.Catalog().Type(0).ID() || !ok {
		n.errorf(env, "TNPC::GiveTo: %s will Objekte vom Typ %d erschaffen.\n", n.Creature.Name, t.ID())
		return
	}
	env.Log("npc", fmt.Sprintf("%s -> %d: %d %s\n", n.Creature.Name, n.Interlocutor, amount, typeName(t)))
	var r result.Result
	if t.HasFlag(item.FlagCumulative) {
		for amount > 0 && r == result.NoError {
			k := min(amount, moneyPerItem)
			r = env.CreateAtCreature(n.Interlocutor, t, uint32(k))
			amount -= k
		}
	} else {
		for i := int32(0); i < amount && r == result.NoError; i++ {
			r = env.CreateAtCreature(n.Interlocutor, t, uint32(n.Data))
		}
	}
	if r != result.NoError {
		n.errorf(env, "TNPC::GiveTo: NPC %s, Exception %d, Objekt %d.\n", n.Creature.Name, r, t.ID())
	}
}

// GetFrom toma amount objetos do tipo do interlocutor (com o Data do NPC).
//
// origin: TNPC::GetFrom @0x080b80d0 (crnonpl.c)
func (n *NPC) GetFrom(t item.ObjectType, amount int32, env NPCEnv) {
	if amount == 0 {
		return
	}
	env.Log("npc", fmt.Sprintf("%s <- %d: %d %s\n", n.Creature.Name, n.Interlocutor, amount, typeName(t)))
	if r := env.DeleteAtCreature(n.Interlocutor, t, amount, uint32(n.Data)); r != result.NoError {
		n.errorf(env, "TNPC::GetFrom: NPC %s, Exception %d, Objekt %d.\n", n.Creature.Name, r, t.ID())
	}
}

// GiveMoney dá amount em moedas: as de 10000, as de 100 e as de 1.
//
// origin: TNPC::GiveMoney @0x080b81d0 (crnonpl.c)
func (n *NPC) GiveMoney(amount int32, env NPCEnv) {
	cat := env.Catalog()
	n.GiveTo(cat.SpecialObject(3), amount/10000, env)
	n.GiveTo(cat.SpecialObject(2), amount%10000/100, env)
	n.GiveTo(cat.SpecialObject(1), amount%100, env)
}

// GetMoney toma amount em moedas do interlocutor, com o troco
// (CalculateChange) nas moedas de 1 e de 100.
//
// origin: TNPC::GetMoney @0x080b82b0 (crnonpl.c)
func (n *NPC) GetMoney(amount int32, env NPCEnv) {
	cat := env.Catalog()
	count := func(m item.SpecialMeaning) int32 {
		return env.CountInventoryObjects(n.Interlocutor, cat.SpecialObject(m), 0)
	}
	ten := count(3)
	hundred := count(2)
	one := count(1)
	env.CalculateChange(amount, &one, &hundred, &ten)
	if one > 0 {
		n.GetFrom(cat.SpecialObject(1), one, env)
	}
	if hundred > 0 {
		n.GetFrom(cat.SpecialObject(2), hundred, env)
	}
	if ten > 0 {
		n.GetFrom(cat.SpecialObject(3), ten, env)
	}
	if one < 0 {
		n.GiveTo(cat.SpecialObject(1), -one, env)
	}
	if hundred < 0 {
		n.GiveTo(cat.SpecialObject(2), -hundred, env)
	}
}

// Enqueue põe id (com a fala) no fim da fila, se ainda não está nela.
//
// origin: TNPC::Enqueue @0x080b8470 (crnonpl.c)
func (n *NPC) Enqueue(id uint32, text *string, env NPCEnv) {
	switch {
	case id == 0:
		n.errorf(env, "TNPC::Enqueue: Gespr\xe4chspartner ist Null.\n")
		return
	case text == nil:
		n.errorf(env, "TNPC::Enqueue: Text ist NULL.\n")
		return
	}
	for _, q := range n.Queue {
		if q.ID == id {
			return
		}
	}
	n.Queue = append(n.Queue, QueueEntry{ID: id, Text: *text})
}

// ChangeState muda o estado; com yield, devolve a vez (ToDoYield).
//
// origin: TNPC::ChangeState @0x080b85e0 (crnonpl.c)
func (n *NPC) ChangeState(state int32, yield bool, env NPCEnv) {
	n.State = state
	if yield {
		env.ToDoYield(n.Creature)
	}
}

// ChangeNPCState muda o estado do NPC c (o ToDo TDChangeState): c nil ou
// sem ser um NPC é o erro. npcOf dá o NPC de uma criatura do tipo NPC.
//
// origin: ChangeNPCState @0x080b8600 (crnonpl.c)
func ChangeNPCState(c *creature.Creature, state int32, yield bool, npcOf func(*creature.Creature) *NPC, env NPCEnv) {
	switch {
	case c == nil:
		env.Error("ChangeNPCState: npc ist NULL.\n")
	case c.Type != creature.TypeNPC:
		env.Error("ChangeNPCState: npc ist kein NPC.\n")
	default:
		npcOf(c).ChangeState(state, yield, env)
	}
}
