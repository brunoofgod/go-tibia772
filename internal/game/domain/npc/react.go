package npc

import (
	"fmt"
	"strconv"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Reagir (crnonpl.c): escolher a regra do banco de comportamento que casa
// com a fala do interlocutor e executar as ações dela.

// Situation é o motivo da reação.
//
// origin: SITUATION (crnonpl.c)
type Situation int32

const (
	SituationTalk         Situation = 0 // uma fala
	SituationAddress      Situation = 1 // a saudação
	SituationAddressQueue Situation = 2 // a saudação de quem estava na fila
	SituationBusy         Situation = 3 // a fala de quem espera (busy)
	SituationVanish       Situation = 4 // o interlocutor sumiu
)

// NPC é a parte de TNPC que o banco de comportamento lê e escreve.
//
// origin: TNPC (crnonpl.c), os campos da conversa
type NPC struct {
	Creature     *creature.Creature
	State        int32  // o estado (Idle 1, falando 4…)
	Interlocutor uint32 // o ID de quem fala com o NPC
	Topic        int32
	Price        int32
	Amount       int32
	Type         int32
	Data         int32
	// TalkEndRound é a rodada em que as falas da última reação terminam.
	TalkEndRound uint32
	Queue        []QueueEntry       // quem espera para falar
	Behaviour    *BehaviourDatabase // as regras
}

// ReactEnv é o mundo que evaluate e react usam.
type ReactEnv interface {
	GetPlayer(id uint32) *creature.Creature // crplayer.c: nil se não é um jogador
	Error(text string)                      // error()
	Print(level int32, text string)         // print()
	Log(file, text string)                  // Log()
	Catalog() *item.Catalog
	RoundNr() uint32
	GameTime() (hour, minute int32) // GetTime
	WorldType() int32
	CheckRight(id uint32, right int32) bool
	EffectiveProfession(p *creature.Creature) uint8 // TPlayer::GetEffectiveProfession
	RealProfession(p *creature.Creature) uint8      // TPlayer::GetRealProfession
	CountInventoryObjects(id uint32, t item.ObjectType, value uint32) int32
	CountInventoryMoney(id uint32) int32
	SpellKnown(p *creature.Creature, nr int32) bool
	SpellLevel(nr int32) int32 // GetSpellLevel (magic.c)
	Random(min, max int32) int32
	QuestValue(p *creature.Creature, nr int32) int32
	SetQuestValue(p *creature.Creature, nr, value int32)
	SetProfession(p *creature.Creature, prof uint8)
	LearnSpell(p *creature.Creature, nr int32)
	Death(p *creature.Creature) // TPlayer::Death
	SaveData(p *creature.Creature)
	ToDoWait(c *creature.Creature, ms int32)
	ToDoTalk(c *creature.Creature, mode int32, text string) // sem destinatário, sem conferir o spam
	ToDoStart(c *creature.Creature)
	ToDoChangeState(c *creature.Creature, state int32)
	GraphicalEffect(obj world.Object, effect int32)
	GraphicalEffectAt(x, y, z, effect int32)
	// RaceDefined diz se a raça (1 a 511) tem os dados (o nome).
	RaceDefined(race int32) bool
	SearchFreeField(x, y, z *int32, maxDist int32, house uint16, jump bool) bool
	// NewMonster é new TMonster(raça, x, y, z, ninho, mestre).
	NewMonster(race, x, y, z, home int32, master uint32)
	GiveTo(n *NPC, t item.ObjectType, amount int32) // TNPC::GiveTo
	GetMoney(n *NPC, amount int32)                  // TNPC::GetMoney
	Enqueue(n *NPC, id uint32, text string)         // TNPC::Enqueue
	DeleteAtCreature(id uint32, t item.ObjectType, amount int32, value uint32) result.Result
	Move(id uint32, obj, dest world.Object, count int32, flag bool, ignore world.Object) result.Result
	MapContainer(x, y, z int32) world.Object
}

const (
	maxTalkText    = 256 // o texto de uma fala cabe em 256 bytes
	talkTextLog    = 20  // o pedaço do texto no erro de texto longo
	maxParameter   = 500 // o teto de um número da fala (%n)
	rightPremium   = 0   // PREMIUM_ACCOUNT
	maxRaces       = 511
	summonDistance = 2
	effectSummon   = 11
	talkSay        = 1
	talkStartDelay = 1000
	talkBaseDelay  = 3100
)

func (db *BehaviourDatabase) errorf(env ReactEnv, format string, args ...any) {
	env.Error(fmt.Sprintf(format, args...))
}

// Evaluate calcula uma expressão para o NPC, com os números da fala.
// Os erros (nó, números, NPC ou interlocutor que faltam, tipo de nó,
// parâmetro, skill) dão 0.
//
// origin: TBehaviourDatabase::evaluate @0x080b4060 (crnonpl.c)
func (db *BehaviourDatabase) Evaluate(n *NPC, node *Node, numbers *[3]int32, env ReactEnv) int32 {
	switch {
	case node == nil:
		db.errorf(env, "TBehaviourDatabase::evaluate: Knoten existiert nicht.\n")
		return 0
	case numbers == nil:
		db.errorf(env, "TBehaviourDatabase::evaluate: Zahlen existieren nicht.\n")
		return 0
	case n == nil:
		db.errorf(env, "TBehaviourDatabase::evaluate: NPC existiert nicht.\n")
		return 0
	}
	p := env.GetPlayer(n.Interlocutor)
	if p == nil {
		db.errorf(env, "TBehaviourDatabase::evaluate: Gespr\xe4chspartner existiert nicht.\n")
		return 0
	}
	ev := func(x *Node) int32 { return db.Evaluate(n, x, numbers, env) }
	b01 := func(v bool) int32 {
		if v {
			return 1
		}
		return 0
	}
	switch node.Type {
	case NodeLess, NodeGreater, NodeEqual, NodeNotEqual, NodeLessEqual, NodeGreaterEqual, NodeAdd, NodeSub, NodeMul:
		l := ev(node.Left)
		r := ev(node.Right)
		switch node.Type {
		case NodeLess:
			return b01(l < r)
		case NodeGreater:
			return b01(l > r)
		case NodeEqual:
			return b01(l == r)
		case NodeNotEqual:
			return b01(l != r)
		case NodeLessEqual:
			return b01(l <= r)
		case NodeGreaterEqual:
			return b01(l >= r)
		case NodeAdd:
			return l + r
		case NodeSub:
			return l - r
		}
		return l * r
	case NodeParameter:
		i := node.Number
		if uint32(i-1) > 2 {
			db.errorf(env, "TBehaviourDatabase::evaluate: Ung\xfcltiger Zahl-Parameter %d.\n", i)
			return 0
		}
		if v := numbers[i-1]; v >= 0 {
			return v
		}
		db.errorf(env, "TBehaviourDatabase::evaluate: Zahl-Parameter %d nicht belegt.\n", i)
		return 0
	case NodeNumber:
		return node.Number
	case NodeTopic:
		return n.Topic
	case NodePrice:
		return n.Price
	case NodeAmount:
		return n.Amount
	case NodeProperty:
		nr := node.Number
		switch {
		case nr >= 0 && nr <= PropertyHP:
			return p.Skills.Skills[nr].Get()
		case nr == PropertyPoison || nr == PropertyBurning:
			return p.Skills.Skills[nr].TimerValue()
		}
		db.errorf(env, "TBehaviourDatabase::evaluate: Ung\xfcltiger Skill %d.\n", nr)
		return 0
	case NodeCount:
		t := env.Catalog().Type(ev(node.Left))
		return env.CountInventoryObjects(n.Interlocutor, t, uint32(n.Data))
	case NodeCountMoney:
		return env.CountInventoryMoney(n.Interlocutor)
	case NodeObjectType:
		return n.Type
	case NodeData:
		return n.Data
	case NodeSpellKnown:
		return b01(env.SpellKnown(p, ev(node.Left)))
	case NodeSpellLevel:
		return env.SpellLevel(ev(node.Left))
	case NodeRandom: // QUIRK: o "até" é calculado antes do "de"
		to := ev(node.Right)
		from := ev(node.Left)
		return env.Random(from, to)
	case NodeQuestValue:
		return env.QuestValue(p, ev(node.Left))
	}
	db.errorf(env, "TBehaviourDatabase::evaluate: Ung\xfcltiger Knotentyp %d.\n", node.Type)
	return 0
}

// React escolhe a regra para a fala e executa as ações dela: entre as
// regras cujas condições todas valem, a de mais condições (a primeira, no
// empate); uma regra com "!" é escolhida na hora.
//
// origin: TBehaviourDatabase::react @0x080b4590 (crnonpl.c)
func (db *BehaviourDatabase) React(n *NPC, talk *string, sit Situation, env ReactEnv) {
	switch {
	case n == nil:
		db.errorf(env, "TBehaviourDatabase::react: NPC existiert nicht.\n")
		return
	case talk == nil:
		db.errorf(env, "TBehaviourDatabase::react: \xdcbergebener Text existiert nicht.\n")
		return
	}
	p := env.GetPlayer(n.Interlocutor)
	if p == nil {
		db.errorf(env, "TBehaviourDatabase::react: Gespr\xe4chspartner existiert nicht (Text=%s, Situation=%d).\n", *talk, sit)
		return
	}
	numbers := [3]int32{-1, -1, -1}
	best, bestCount := -1, -1
rules:
	for i := range db.Behaviours {
		b := &db.Behaviours[i]
		// pos é onde a busca continua na fala. Não reproduzido: depois de
		// "palavra$" no fim da fala, o original continua depois do fim
		// (lendo a memória que vem depois); aqui, no fim.
		pos := 0
		ok := true
		for _, c := range b.Conditions {
			switch c.Type {
			case ConditionText:
				at, err := text.SearchForWord(c.Text, (*talk)[min(pos, len(*talk)):])
				if err != nil {
					env.Error(err.Error())
				}
				if at < 0 {
					ok = false
				} else {
					pos += at + len(c.Text)
				}
			case ConditionProperty:
				ok = db.property(c.Property, p, sit, env)
			case ConditionParameter:
				at, _ := text.SearchForNumber(c.Number, (*talk)[min(pos, len(*talk)):])
				if at < 0 {
					ok = false
				} else {
					v := strtol((*talk)[pos+at:])
					numbers[c.Number-1] = min(v, maxParameter)
					pos += at + 1 // QUIRK: só um caractere depois do começo do número
				}
			case ConditionExpression:
				ok = db.Evaluate(n, c.Expression, &numbers, env) != 0
			case ConditionNegation:
				best = i
				break rules
			}
			if !ok {
				continue rules
			}
		}
		if len(b.Conditions) > bestCount {
			best, bestCount = i, len(b.Conditions)
		}
	}
	if best < 0 {
		return
	}
	if sit != SituationBusy {
		n.Topic = 0
	}
	talked := false
	delay := int32(talkStartDelay)
	for bi := best; ; {
		b := &db.Behaviours[bi]
		repeat := false
		for _, a := range b.Actions {
			if a.Type == ActionRepeat {
				if bi == 0 {
					db.errorf(env, "TBehaviourDatabase::react (9): Kein vorheriges Muster.\n")
					continue
				}
				bi--
				repeat = true
				break
			}
			db.act(n, p, a, *talk, sit, &numbers, &talked, &delay, env)
		}
		if !repeat {
			break
		}
	}
	if !talked {
		return
	}
	env.ToDoWait(n.Creature, delay)
	env.ToDoStart(n.Creature)
	if sit != SituationBusy {
		n.TalkEndRound = env.RoundNr() + uint32(delay/1000)
	}
}

// property confere uma condição de propriedade.
func (db *BehaviourDatabase) property(prop int32, p *creature.Creature, sit Situation, env ReactEnv) bool {
	switch prop {
	case CondAddress:
		return sit == SituationAddress || sit == SituationAddressQueue
	case CondBusy:
		return sit == SituationBusy
	case CondVanish:
		return sit == SituationVanish
	case CondMale:
		return p.Sex == 1
	case CondFemale:
		return p.Sex == 2
	case CondKnight, CondPaladin, CondSorcerer, CondDruid:
		return env.EffectiveProfession(p) == uint8(prop-CondKnight+1)
	case CondPremium:
		return env.CheckRight(p.ID, rightPremium)
	case CondPromoted:
		return env.RealProfession(p) > 9
	case CondPZBlock:
		return env.RoundNr() < p.EarliestProtectionZoneRound
	case CondNonPvP:
		return env.WorldType() == 1
	case CondPvPEnforced:
		return env.WorldType() == 2
	}
	return true
}

// strtol é o strtol(p, 0, 10) do número achado por SearchForNumber (só
// dígitos, sem sinal).
func strtol(s string) int32 {
	var v int64
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		if v < 1<<31 {
			v = v*10 + int64(s[i]-'0')
		}
	}
	return int32(min(v, 1<<31-1))
}

// act executa uma ação.
func (db *BehaviourDatabase) act(n *NPC, p *creature.Creature, a Action, talk string, sit Situation,
	numbers *[3]int32, talked *bool, delay *int32, env ReactEnv) {
	ev := func(x *Node) int32 { return db.Evaluate(n, x, numbers, env) }
	switch a.Type {
	case ActionText:
		buf, ok := db.talkText(n, p, a.Text, env)
		if !ok {
			db.errorf(env, "TBehaviourDatabase::react: Text von NPC %s wird zu lang (%s...).\n", n.Creature.Name, buf[:talkTextLog])
			return
		}
		env.ToDoWait(n.Creature, *delay)
		env.ToDoTalk(n.Creature, talkSay, buf)
		*delay += talkBaseDelay + 100*int32(len(buf)/2)
		*talked = true
	case ActionSetVariable:
		v := ev(a.Expression)
		switch a.Number {
		case VarTopic:
			n.Topic = v
		case VarPrice:
			n.Price = v
		case VarAmount:
			n.Amount = v
		case VarType:
			n.Type = v
		case VarData:
			n.Data = v
		default:
			db.errorf(env, "TBehaviourDatabase::react: Ung\xfcltige Variable.\n")
		}
	case ActionSetProperty:
		v := ev(a.Expression)
		if a.Number != PropertyHP {
			db.errorf(env, "TBehaviourDatabase::react: Ung\xfcltiger Skill.\n")
			return
		}
		hp := p.Skills.Skills[skill.NrHitpoints]
		hp.Set(v)
		if hp.Get() <= 0 {
			db.errorf(env, "TBehaviourDatabase::react: NPC %s t\xf6tet Spieler.\n", n.Creature.Name)
			env.Death(p)
		}
	case ActionSetQuestValue:
		nr := ev(a.Expression)
		v := ev(a.Expression2)
		if a.Number != 3 {
			db.errorf(env, "TBehaviourDatabase::react (4): Ung\xfcltige Funktionsnummer.\n")
			return
		}
		env.SetQuestValue(p, nr, v)
	case ActionFunction:
		db.function(n, p, a.Number, ev(a.Expression), env)
	case ActionCommand:
		switch a.Number {
		case CmdCreateMoney:
			cat := env.Catalog()
			env.GiveTo(n, cat.SpecialObject(3), n.Price/10000)
			env.GiveTo(n, cat.SpecialObject(2), n.Price%10000/100)
			env.GiveTo(n, cat.SpecialObject(1), n.Price%100)
		case CmdDeleteMoney:
			env.GetMoney(n, n.Price)
		case CmdQueue:
			if sit != SituationBusy {
				db.errorf(env, "TBehaviourDatabase::react (6): falsche Situation f\xfcr Aktion \"Queue\".\n")
			}
			env.Enqueue(n, n.Interlocutor, talk)
		default:
			db.errorf(env, "TBehaviourDatabase::react (6): Ung\xfcltige Funktionsnummer.\n")
		}
	case ActionState:
		if !*talked {
			// QUIRK: antes de qualquer fala o estado muda na hora, e conta
			// como fala (a não ser na saudação da fila, que é um erro)
			n.State = a.Number
			if sit == SituationAddressQueue {
				db.errorf(env, "TBehaviourDatabase::react: NPC %s reagiert nicht auf Anrede %s.\n", n.Creature.Name, talk)
				return
			}
			*talked = true
			return
		}
		if a.Number == StateIdle {
			n.State = 4
		}
		env.ToDoChangeState(n.Creature, a.Number)
	case ActionCondition:
		cycle := ev(a.Expression)
		count := ev(a.Expression2)
		nr := a.Number
		if nr != PropertyPoison && nr != PropertyBurning {
			db.errorf(env, "TBehaviourDatabase::react (8): Ung\xfcltiger Skill.\n")
			return
		}
		if cycle != 0 && cycle <= p.Skills.Skills[nr].TimerValue() {
			return
		}
		p.Skills.SetTimer(uint16(nr), cycle, count, count, -1)
		if nr == PropertyBurning {
			p.FireDamageOrigin = 0
		} else {
			p.PoisonDamageOrigin = 0
		}
	case ActionTeleport:
		x := ev(a.Expression)
		y := ev(a.Expression2)
		z := ev(a.Expression3)
		switch a.Number {
		case TeleportTo:
			env.Print(3, fmt.Sprintf("NPC teleportiert Gespr\xe4chspartner nach [%d,%d,%d].\n", x, y, z))
			if r := env.Move(0, p.Object, env.MapContainer(x, y, z), -1, false, world.None); r != result.NoError {
				db.errorf(env, "TBehaviourDatabase::react (10): Exception %d.\n", r)
			}
		case TeleportStartPosition:
			env.Print(3, fmt.Sprintf("NPC setzt Startkoordinate f\xfcr Gespr\xe4chspartner auf [%d,%d,%d].\n", x, y, z))
			if p.Type != creature.TypePlayer {
				db.errorf(env, "TBehaviourDatabase::react (10): Gespr\xe4chspartner ist kein Spieler.\n")
				return
			}
			p.Start = world.Point{X: x, Y: y, Z: z}
			env.SaveData(p)
		default:
			db.errorf(env, "TBehaviourDatabase::react (10): Ung\xfcltige Unternummer.\n")
		}
	}
}

// talkText monta o texto de uma fala: %N é o nome do interlocutor, %A a
// quantidade, %P o preço, %T a hora; outra letra depois de % some. Falso
// se o texto passa de 256 bytes.
func (db *BehaviourDatabase) talkText(n *NPC, p *creature.Creature, s string, env ReactEnv) (string, bool) {
	var buf []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			buf = append(buf, s[i])
		} else {
			i++
			var c byte
			if i < len(s) {
				c = s[i]
			}
			switch c {
			case 'N':
				buf = append(buf, p.Name...)
			case 'A':
				buf = strconv.AppendInt(buf, int64(n.Amount), 10)
			case 'P':
				buf = strconv.AppendInt(buf, int64(n.Price), 10)
			case 'T':
				h, m := env.GameTime()
				suffix := "am"
				if h > 11 {
					suffix = "pm"
				}
				buf = fmt.Appendf(buf, "%d:%.2d %s", (h+11)%12+1, m, suffix)
			}
		}
		if len(buf) > maxTalkText {
			return string(buf), false
		}
	}
	return string(buf), true
}

// function executa EffectMe, EffectOpp, Profession, TeachSpell, Summon,
// Create e Delete.
func (db *BehaviourDatabase) function(n *NPC, p *creature.Creature, nr, v int32, env ReactEnv) {
	switch nr {
	case FuncEffectMe:
		env.GraphicalEffect(n.Creature.Object, v)
	case FuncEffectOpp:
		env.GraphicalEffect(p.Object, v)
	case FuncProfession:
		env.SetProfession(p, uint8(v))
	case FuncTeachSpell:
		env.LearnSpell(p, v)
	case FuncSummon:
		x, y, z := n.Creature.Position.X, n.Creature.Position.Y, n.Creature.Position.Z
		if uint32(v-1) >= maxRaces {
			db.errorf(env, "CreateMonster: Ung\xfcltige Rassennummer %d.\n", v)
			return
		}
		if !env.RaceDefined(v) {
			db.errorf(env, "CreateMonster: Daten f\xfcr Rasse %d nicht definiert.\n", v)
			return
		}
		env.SearchFreeField(&x, &y, &z, summonDistance, 0, false) // QUIRK: o resultado é ignorado
		env.NewMonster(v, x, y, z, 0, 0)
		env.GraphicalEffectAt(x, y, z, effectSummon)
	case FuncCreate:
		env.GiveTo(n, env.Catalog().Type(v), n.Amount)
	case FuncDelete:
		t := env.Catalog().Type(v)
		amount := n.Amount
		if amount == 0 {
			return
		}
		name, ok := t.Name(1)
		if !ok {
			name = "(null)"
		}
		env.Log("npc", fmt.Sprintf("%s <- %d: %d %s\n", n.Creature.Name, n.Interlocutor, amount, name))
		if r := env.DeleteAtCreature(n.Interlocutor, t, amount, uint32(n.Data)); r != result.NoError {
			db.errorf(env, "TNPC::GetFrom: NPC %s, Exception %d, Objekt %d.\n", n.Creature.Name, r, t.ID())
		}
	default:
		db.errorf(env, "TBehaviourDatabase::react (5): Ung\xfcltige Funktionsnummer.\n")
	}
}
