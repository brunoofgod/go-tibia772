package npc

import "github.com/brunoofgod/go-tibia772/internal/kernel/script"

// O banco de comportamento de um NPC (crnonpl.c): as regras
// "condições -> ações" do bloco Behaviour = { … } do arquivo .npc,
// compiladas uma vez na carga do NPC. As expressões viram árvores de Node.
//
// No original os nós saem de um store<TNode,256> (NodeStore) e os textos da
// tabela de strings dinâmicas (AddDynamicString); aqui são ponteiros e
// strings do Go, e o coletor faz o papel de DeleteNode, TCondition::clear,
// TAction::clear e ~TBehaviour.

// NodeType é o tipo de um nó de expressão.
type NodeType int32

// Os tipos de nó: os relacionais (1 a 6, só na raiz de uma condição), os
// aritméticos, as folhas e as funções.
const (
	NodeLess         NodeType = 1  // <
	NodeGreater      NodeType = 2  // >
	NodeEqual        NodeType = 3  // =
	NodeNotEqual     NodeType = 4  // <>
	NodeLessEqual    NodeType = 5  // <=
	NodeGreaterEqual NodeType = 6  // >=
	NodeAdd          NodeType = 7  // +
	NodeSub          NodeType = 8  // -
	NodeMul          NodeType = 9  // *
	NodeParameter    NodeType = 10 // %n: o n-ésimo número da fala
	NodeNumber       NodeType = 11 // uma constante
	NodeTopic        NodeType = 12
	NodePrice        NodeType = 13
	NodeAmount       NodeType = 14
	NodeProperty     NodeType = 15 // Number: a propriedade (PropertyLevel…)
	NodeCount        NodeType = 16 // Count(tipo)
	NodeCountMoney   NodeType = 17
	NodeObjectType   NodeType = 18 // Type
	NodeData         NodeType = 19
	NodeSpellKnown   NodeType = 20 // SpellKnown(magia)
	NodeSpellLevel   NodeType = 21 // SpellLevel(magia)
	NodeRandom       NodeType = 22 // Random(de, até)
	NodeQuestValue   NodeType = 23 // QuestValue(número)
)

// As propriedades do interlocutor lidas por NodeProperty (o mesmo número
// das ações de mudar propriedade e de Burning e Poison).
const (
	PropertyLevel    = 0
	PropertyMagLevel = 1
	PropertyHP       = 2
	PropertyPoison   = 17
	PropertyBurning  = 18
)

// Node é um nó de expressão. Number é a constante (NodeNumber), o índice do
// parâmetro (NodeParameter) ou a propriedade (NodeProperty); Left e Right
// são os operandos ou os argumentos das funções.
//
// origin: TNode (crnonpl.c)
type Node struct {
	Type        NodeType
	Number      int32
	Left, Right *Node
}

// ConditionType é o tipo de uma condição.
type ConditionType int32

const (
	ConditionText       ConditionType = 1 // "texto": a fala contém o texto
	ConditionProperty   ConditionType = 2 // um identificador: address, busy, male…
	ConditionParameter  ConditionType = 3 // %n: a fala tem o n-ésimo número
	ConditionExpression ConditionType = 4 // uma comparação
	ConditionNegation   ConditionType = 5 // !
)

// As propriedades de uma ConditionProperty.
const (
	CondAddress     = 1
	CondBusy        = 2
	CondVanish      = 3
	CondMale        = 4
	CondFemale      = 5
	CondKnight      = 6
	CondPaladin     = 7
	CondSorcerer    = 8
	CondDruid       = 9
	CondPremium     = 10
	CondPromoted    = 11
	CondPZBlock     = 12
	CondNonPvP      = 13
	CondPvPEnforced = 14
)

// conditionProperties são os nomes de TCondition::set, na ordem em que são
// comparados.
var conditionProperties = []string{"address", "busy", "vanish", "male", "female", "knight", "paladin",
	"sorcerer", "druid", "premium", "promoted", "pzblock", "nonpvp", "pvpenforced"}

// Condition é uma condição de uma regra.
//
// origin: TCondition (crnonpl.c)
type Condition struct {
	Type       ConditionType
	Text       string // ConditionText
	Expression *Node  // ConditionExpression
	Property   int32  // ConditionProperty
	Number     int32  // ConditionParameter
}

// ActionType é o tipo de uma ação.
type ActionType int32

const (
	ActionText          ActionType = 1  // "texto": o NPC fala
	ActionSetVariable   ActionType = 2  // Topic=, Price=, Amount=, Type=, Data=
	ActionSetProperty   ActionType = 3  // HP=
	ActionSetQuestValue ActionType = 4  // SetQuestValue(número, valor)
	ActionFunction      ActionType = 5  // EffectMe(e), Profession(p), Summon(r)…
	ActionCommand       ActionType = 6  // CreateMoney, DeleteMoney, Queue
	ActionState         ActionType = 7  // Idle
	ActionCondition     ActionType = 8  // Burning(n, dano), Poison(n, dano)
	ActionRepeat        ActionType = 9  // *: as ações da regra anterior
	ActionTeleport      ActionType = 10 // Teleport(x, y, z), StartPosition(x, y, z)
)

// Os números das ações (o Number de cada tipo).
const (
	VarTopic  = 1
	VarPrice  = 2
	VarAmount = 3
	VarType   = 4
	VarData   = 6

	FuncEffectMe   = 1
	FuncEffectOpp  = 2
	FuncProfession = 3
	FuncTeachSpell = 4
	FuncSummon     = 5
	FuncCreate     = 6
	FuncDelete     = 7

	CmdCreateMoney = 1
	CmdDeleteMoney = 2
	CmdQueue       = 3

	StateIdle = 1

	TeleportTo            = 1
	TeleportStartPosition = 2
)

// actionNames são os identificadores de ação, com o tipo e o número
// (0 é NOP: nada).
var actionNames = []struct {
	name   string
	typ    ActionType
	number int32
}{
	{"topic", ActionSetVariable, VarTopic}, {"price", ActionSetVariable, VarPrice},
	{"amount", ActionSetVariable, VarAmount}, {"type", ActionSetVariable, VarType},
	{"data", ActionSetVariable, VarData}, {"hp", ActionSetProperty, PropertyHP},
	{"burning", ActionCondition, PropertyBurning}, {"poison", ActionCondition, PropertyPoison},
	{"setquestvalue", ActionSetQuestValue, 3}, {"effectme", ActionFunction, FuncEffectMe},
	{"effectopp", ActionFunction, FuncEffectOpp}, {"profession", ActionFunction, FuncProfession},
	{"teachspell", ActionFunction, FuncTeachSpell}, {"summon", ActionFunction, FuncSummon},
	{"create", ActionFunction, FuncCreate}, {"delete", ActionFunction, FuncDelete},
	{"createmoney", ActionCommand, CmdCreateMoney}, {"deletemoney", ActionCommand, CmdDeleteMoney},
	{"queue", ActionCommand, CmdQueue}, {"teleport", ActionTeleport, TeleportTo},
	{"startposition", ActionTeleport, TeleportStartPosition}, {"idle", ActionState, StateIdle},
	{"nop", 0, 0},
}

// Action é uma ação de uma regra: o texto, ou o número e até três
// expressões.
//
// origin: TAction (crnonpl.c)
type Action struct {
	Type                                 ActionType
	Text                                 string
	Number                               int32
	Expression, Expression2, Expression3 *Node
}

// Behaviour é uma regra: todas as condições e as ações.
//
// origin: TBehaviour (crnonpl.c)
type Behaviour struct {
	Conditions []Condition
	Actions    []Action
}

// BehaviourDatabase são as regras de um NPC, na ordem do arquivo.
//
// origin: TBehaviourDatabase (crnonpl.c)
type BehaviourDatabase struct {
	Behaviours []Behaviour
	// pending é a regra em montagem (Behaviour[Behaviours] no original,
	// que só conta depois das ações).
	pending Behaviour
}

// NewBehaviourDatabase lê o bloco { regra… } do script: cada regra é uma
// lista de condições separadas por vírgula, "->" e uma lista de ações.
// Os erros são as exceções do léxico (Reader.Fail).
//
// QUIRK: uma regra começando por "->" não tem condições; e um
// identificador de condição que não é uma propriedade é lido como o
// começo de uma comparação.
//
// origin: TBehaviourDatabase::TBehaviourDatabase @0x080b1d50 (crnonpl.c)
func NewBehaviourDatabase(r *script.Reader) *BehaviourDatabase {
	db := &BehaviourDatabase{}
	r.ReadSymbol('{')
	r.NextToken()
	for {
		if r.Token() == script.Special && r.GetSpecial() == '}' {
			return db
		}
		if !(r.Token() == script.Special && r.GetSpecial() == script.SpecialArrow) {
			db.readConditions(r)
		}
		db.readActions(r)
		db.Behaviours = append(db.Behaviours, db.pending)
		db.pending = Behaviour{}
	}
}

// readConditions lê as condições até o "->".
func (db *BehaviourDatabase) readConditions(r *script.Reader) {
	b := &db.pending
	for {
		added := false
		switch r.Token() {
		case script.String:
			b.Conditions = append(b.Conditions, Condition{Type: ConditionText, Text: r.GetString()})
			added = true
		case script.Identifier:
			added = b.addProperty(r.GetIdentifier())
		case script.Special:
			switch r.GetSpecial() {
			case '!':
				b.Conditions = append(b.Conditions, Condition{Type: ConditionNegation})
				added = true
			case '%':
				n := r.ReadNumber()
				if uint32(n-1) > 2 {
					r.Fail("illegal ordinal number")
				}
				b.Conditions = append(b.Conditions, Condition{Type: ConditionParameter, Number: n})
				added = true
			}
		}
		if added {
			r.NextToken()
		} else {
			left := db.readTerm(r)
			if r.Token() != script.Special {
				r.Fail("relational operator expected")
			}
			var op NodeType
			switch r.GetSpecial() {
			case '<':
				op = NodeLess
			case '=':
				op = NodeEqual
			case '>':
				op = NodeGreater
			case script.SpecialGreaterEqual:
				op = NodeGreaterEqual
			case script.SpecialLessEqual:
				op = NodeLessEqual
			case script.SpecialNotEqual:
				op = NodeNotEqual
			default:
				r.Fail("relational operator expected")
			}
			r.NextToken()
			right := db.readTerm(r)
			b.Conditions = append(b.Conditions, Condition{Type: ConditionExpression,
				Expression: &Node{Type: op, Left: left, Right: right}})
		}
		if r.Token() == script.Special && r.GetSpecial() == ',' {
			r.NextToken()
			continue
		}
		if r.Token() == script.Special && r.GetSpecial() == script.SpecialArrow {
			return
		}
		r.Fail("'->' expected")
	}
}

// addProperty põe a condição de uma propriedade; falso se o nome não é uma
// (TCondition::set falha sem erro).
//
// origin: TCondition::set @0x080b0090 (crnonpl.c)
func (b *Behaviour) addProperty(name string) bool {
	for i, p := range conditionProperties {
		if name == p {
			b.Conditions = append(b.Conditions, Condition{Type: ConditionProperty, Property: int32(i + 1)})
			return true
		}
	}
	return false
}

// readActions lê as ações depois do "->", separadas por vírgula.
func (db *BehaviourDatabase) readActions(r *script.Reader) {
	b := &db.pending
	for {
		r.NextToken()
		switch r.Token() {
		case script.String:
			b.Actions = append(b.Actions, Action{Type: ActionText, Text: r.GetString()})
			r.NextToken()
		case script.Identifier:
			db.readAction(r, r.GetIdentifier())
		case script.Special:
			if r.GetSpecial() != '*' {
				r.Fail("illegal action")
			}
			if len(db.Behaviours) == 0 {
				r.Fail("no previous pattern")
			}
			b.Actions = append(b.Actions, Action{Type: ActionRepeat})
			r.NextToken()
		default:
			r.Fail("illegal action")
		}
		if !(r.Token() == script.Special && r.GetSpecial() == ',') {
			return
		}
	}
}

// readAction lê a ação de um identificador e os argumentos dela.
func (db *BehaviourDatabase) readAction(r *script.Reader, name string) {
	typ, number := ActionType(-1), int32(0)
	for _, a := range actionNames {
		if name == a.name {
			typ, number = a.typ, a.number
		}
	}
	a := Action{Type: typ, Number: number}
	switch typ {
	case 0: // nop
		r.NextToken()
		return
	case ActionSetVariable, ActionSetProperty: // = valor
		r.ReadSymbol('=')
		r.NextToken()
		a.Expression = db.readTerm(r)
		db.pending.Actions = append(db.pending.Actions, a)
		return
	case ActionFunction: // (a)
		r.ReadSymbol('(')
		r.NextToken()
		a.Expression = db.readTerm(r)
		db.closeCall(r)
	case ActionCommand, ActionState: // sem argumentos
	case ActionSetQuestValue, ActionCondition: // (a, b)
		r.ReadSymbol('(')
		r.NextToken()
		a.Expression = db.readTerm(r)
		db.nextArgument(r)
		a.Expression2 = db.readTerm(r)
		db.closeCall(r)
	case ActionTeleport: // (x, y, z)
		r.ReadSymbol('(')
		r.NextToken()
		a.Expression = db.readTerm(r)
		db.nextArgument(r)
		a.Expression2 = db.readTerm(r)
		db.nextArgument(r)
		a.Expression3 = db.readTerm(r)
		db.closeCall(r)
	default:
		r.Fail("unknown identifier")
	}
	db.pending.Actions = append(db.pending.Actions, a)
	r.NextToken()
}

// nextArgument confere a vírgula entre os argumentos e passa dela.
func (db *BehaviourDatabase) nextArgument(r *script.Reader) {
	if !(r.Token() == script.Special && r.GetSpecial() == ',') {
		r.Fail(", expected")
	}
	r.NextToken()
}

// closeCall confere o ")" (sem passar dele).
func (db *BehaviourDatabase) closeCall(r *script.Reader) {
	if !(r.Token() == script.Special && r.GetSpecial() == ')') {
		r.Fail(") expected")
	}
}

// readTerm lê uma soma: fatores com + e -.
// origin: TBehaviourDatabase::readTerm @0x080b3ef0 (crnonpl.c)
func (db *BehaviourDatabase) readTerm(r *script.Reader) *Node {
	n := db.readFactor(r)
	for r.Token() == script.Special && (r.GetSpecial() == '+' || r.GetSpecial() == '-') {
		op := NodeAdd
		if r.GetSpecial() != '+' {
			op = NodeSub
		}
		r.NextToken()
		n = &Node{Type: op, Left: n, Right: db.readFactor(r)}
	}
	return n
}

// readFactor lê um produto: valores com *.
// origin: TBehaviourDatabase::readFactor @0x080b3e60 (crnonpl.c)
func (db *BehaviourDatabase) readFactor(r *script.Reader) *Node {
	n := db.readValue(r)
	for r.Token() == script.Special && r.GetSpecial() == '*' {
		r.NextToken()
		n = &Node{Type: NodeMul, Left: n, Right: db.readValue(r)}
	}
	return n
}

// readValue lê um valor: um número, %n, uma variável, uma propriedade ou
// uma função; e passa dele.
// origin: TBehaviourDatabase::readValue @0x080b32d0 (crnonpl.c)
func (db *BehaviourDatabase) readValue(r *script.Reader) *Node {
	var n *Node
	switch r.Token() {
	case script.Number:
		n = &Node{Type: NodeNumber, Number: r.GetNumber()}
	case script.Special:
		if r.GetSpecial() != '%' {
			r.Fail("illegal character")
		}
		n = &Node{Type: NodeParameter, Number: r.ReadNumber()}
	case script.Identifier:
		switch r.GetIdentifier() {
		case "topic":
			n = &Node{Type: NodeTopic}
		case "price":
			n = &Node{Type: NodePrice}
		case "amount":
			n = &Node{Type: NodeAmount}
		case "level":
			n = &Node{Type: NodeProperty, Number: PropertyLevel}
		case "maglevel":
			n = &Node{Type: NodeProperty, Number: PropertyMagLevel}
		case "hp":
			n = &Node{Type: NodeProperty, Number: PropertyHP}
		case "burning":
			n = &Node{Type: NodeProperty, Number: PropertyBurning}
		case "poison":
			n = &Node{Type: NodeProperty, Number: PropertyPoison}
		case "count":
			n = &Node{Type: NodeCount, Left: db.readArgument(r)}
		case "countmoney":
			n = &Node{Type: NodeCountMoney}
		case "type":
			n = &Node{Type: NodeObjectType}
		case "data":
			n = &Node{Type: NodeData}
		case "spellknown":
			n = &Node{Type: NodeSpellKnown, Left: db.readArgument(r)}
		case "spelllevel":
			n = &Node{Type: NodeSpellLevel, Left: db.readArgument(r)}
		case "random":
			r.ReadSymbol('(')
			r.NextToken()
			from := db.readTerm(r)
			db.nextArgument(r)
			to := db.readTerm(r)
			db.closeCall(r)
			n = &Node{Type: NodeRandom, Left: from, Right: to}
		case "questvalue":
			n = &Node{Type: NodeQuestValue, Left: db.readArgument(r)}
		default:
			r.Fail("unknown value")
		}
	default:
		r.Fail("illegal value")
	}
	r.NextToken()
	return n
}

// readArgument lê "(termo)" de uma função de um argumento (sem passar do
// ")").
func (db *BehaviourDatabase) readArgument(r *script.Reader) *Node {
	r.ReadSymbol('(')
	r.NextToken()
	n := db.readTerm(r)
	db.closeCall(r)
	return n
}
