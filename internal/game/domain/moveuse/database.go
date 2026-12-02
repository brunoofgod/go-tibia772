package moveuse

import "fmt"

// O banco de regras de moveuse.dat (moveuse.c): para cada evento (usar,
// usar em outro, mover, colidir, separar), as regras condições -> ações.

// Os eventos (os bancos de regras).
const (
	EventUse        = 0
	EventMultiUse   = 1
	EventMovement   = 2
	EventCollision  = 3
	EventSeparation = 4
	NumEvents       = 5
)

// Os modificadores de uma condição.
const (
	ModifierNormal = 0
	ModifierNot    = 1 // !
	ModifierTilde  = 2 // ~
)

// Os tipos de condição (TMoveUseCondition::Condition).
const (
	CondIsPosition = iota
	CondIsType
	CondIsCreature
	CondIsPlayer
	CondHasFlag
	CondHasTypeAttribute
	CondHasInstanceAttribute
	CondHasText
	CondIsPeaceful
	CondMayLogout
	CondHasProfession
	CondHasLevel
	CondHasRight
	CondHasQuestValue
	CondTestSkill
	CondCountObjects
	CondCountObjectsOnMap
	CondIsObjectThere
	CondIsCreatureThere
	CondIsPlayerThere
	CondIsObjectInInventory
	CondIsProtectionZone
	CondIsHouse
	CondIsHouseOwner
	CondIsDressed
	CondRandom
)

// Os tipos de ação (TMoveUseAction::Action).
const (
	ActCreateOnMap = iota
	ActCreate
	ActMonsterOnMap
	ActMonster
	ActEffectOnMap
	ActEffect
	ActTextOnMap
	ActText
	ActChangeOnMap
	ActChange
	ActChangeRel
	ActSetAttribute
	ActChangeAttribute
	ActSetQuestValue
	ActDamage
	ActSetStart
	ActWriteName
	ActWriteText
	ActLogout
	ActMoveAllOnMap
	ActMoveAll
	ActMoveAllRel
	ActMoveTopOnMap
	ActMoveTop
	ActMoveTopRel
	ActMove
	ActMoveRel
	ActRetrieve
	ActDeleteAllOnMap
	ActDeleteTopOnMap
	ActDeleteOnMap
	ActDelete
	ActDeleteInInventory
	ActDescription
	ActLoadDepot
	ActSaveDepot
	ActSendMail
	ActNop
)

// Os objetos de um parâmetro (null, obj1, obj2, user, temp).
const (
	ObjNull = iota
	ObjObj1
	ObjObj2
	ObjUser
	ObjTemp
)

// MaxParameters é o número de parâmetros de uma condição ou ação.
const MaxParameters = 5

// Condition é um TMoveUseCondition.
type Condition struct {
	Modifier   int32
	Type       int32
	Parameters [MaxParameters]int32
}

// Action é um TMoveUseAction.
type Action struct {
	Type       int32
	Parameters [MaxParameters]int32
}

// Rule é um TMoveUseRule: as condições e as ações (índices a partir de 1,
// inclusive).
type Rule struct {
	FirstCondition, LastCondition int32
	FirstAction, LastAction       int32
}

// DelayedMail é uma carta que espera o destinatário (TDelayedMail).
type DelayedMail struct {
	CharacterID uint32
	DepotNumber int32
	Data        []byte // a carta, no formato de world.Store.SaveObjects
}

// Database é o banco: MoveUseConditions, MoveUseActions,
// MoveUseDatabase[evento] e DelayedMail.
type Database struct {
	Conditions   []Condition // a condição n é Conditions[n-1]
	Actions      []Action
	Rules        [NumEvents][]Rule
	DelayedMails []DelayedMail
	// Depth é a profundidade de HandleEvent (um evento dentro de outro).
	Depth int32
}

// grow devolve o elemento n (a partir de 1) de v, estendendo; o que já
// estava no vetor fica (como no vector do original).
func grow[T any](v *[]T, n int) *T {
	for len(*v) < n {
		if len(*v) < cap(*v) {
			*v = (*v)[:len(*v)+1]
		} else {
			var zero T
			*v = append(*v, zero)
		}
	}
	return &(*v)[n-1]
}

// NewCondition dá a próxima condição (o vetor guarda o que havia).
func (d *Database) NewCondition() *Condition { return grow(&d.Conditions, len(d.Conditions)+1) }

// NewAction dá a próxima ação.
func (d *Database) NewAction() *Action { return grow(&d.Actions, len(d.Actions)+1) }

// NewRule dá a próxima regra do evento.
func (d *Database) NewRule(event int) *Rule {
	return grow(&d.Rules[event], len(d.Rules[event])+1)
}

// Reset zera os números de condições e de ações e as cartas (o começo de
// InitMoveUse); os vetores guardam o que havia.
//
// origin: InitMoveUse @0x0807d520 (moveuse.c) (antes e depois de LoadDataBase)
func (d *Database) Reset() {
	d.Conditions, d.Actions = d.Conditions[:0], d.Actions[:0]
}

// Exit registra as cartas que não foram entregues.
//
// origin: ExitMoveUse @0x0807d560 (moveuse.c)
func (d *Database) Exit(errorf func(string)) {
	for _, m := range d.DelayedMails {
		errorf(fmt.Sprintf("ExitMoveUse: Paket an %d wurde nicht zugestellt.\n", int32(m.CharacterID)))
	}
}
