package moveusefile

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Env é o mundo da carga de moveuse.dat.
type Env interface {
	Script() script.Env
	Print(level int32, text string)
	Error(text string)
	Catalog() *item.Catalog
	AddDynamicString(text string) uint32
}

// Os tipos de parâmetro de LoadParameters.
const (
	parObject = iota
	parType
	parFlag
	parTypeAttribute
	parInstanceAttribute
	parCoordinate
	parVector
	parRight
	parSkill
	parNumber
	parText
	parComparison
)

const (
	rightPremiumAccount = 0
	rightSpecialMoveUse = 55
	comparisons         = "<L=G>N"
	printLevelBasic     = 1
)

var objectNames = map[string]int32{"null": moveuse.ObjNull, "obj1": moveuse.ObjObj1, "obj2": moveuse.ObjObj2,
	"user": moveuse.ObjUser, "temp": moveuse.ObjTemp}

// loadParameters lê "(p1, p2, …)" pelos tipos, com o token atual já no
// "(", e passa ao próximo token. Sem parâmetros, não lê nada.
//
// origin: LoadParameters @0x0807b8b0 (moveuse.c)
func loadParameters(r *script.Reader, params *[moveuse.MaxParameters]int32, env Env, types ...int) {
	n := len(types)
	if n > moveuse.MaxParameters {
		env.Error(fmt.Sprintf("LoadParameters: Zu viele Parameter (%d).\n", n))
		r.Fail("too many parameters")
	}
	if n == 0 {
		return
	}
	if r.Token() != script.Special || r.GetSpecial() != '(' {
		r.Fail("'(' expected")
	}
	for i, t := range types {
		if i > 0 {
			r.ReadSymbol(',')
		}
		p := &params[i]
		switch t {
		case parObject:
			name := r.ReadIdentifier()
			v, ok := objectNames[name]
			if !ok {
				r.Fail("Object expected")
			}
			*p = v
		case parType:
			*p = r.ReadNumber()
			if !env.Catalog().Exists(*p) {
				r.Fail("Unknown object type")
			}
		case parFlag:
			*p = int32(item.FlagByName(r.ReadIdentifier()))
			if *p == -1 {
				r.Fail("Unknown flag")
			}
		case parTypeAttribute:
			*p = int32(item.TypeAttributeByName(r.ReadIdentifier()))
			if *p == -1 {
				r.Fail("Unknown type attribute")
			}
		case parInstanceAttribute:
			*p = int32(item.InstanceAttributeByName(r.ReadIdentifier()))
			if *p == -1 {
				r.Fail("Unknown instance attribute")
			}
		case parCoordinate:
			x, y, z := r.ReadCoordinate()
			*p = int32(kernel.PackAbsoluteCoordinate(x, y, z))
		case parVector:
			x, y, z := r.ReadCoordinate()
			*p = int32(kernel.PackRelativeCoordinate(x, y, z))
		case parRight:
			switch r.ReadIdentifier() {
			case "premium_account":
				*p = rightPremiumAccount
			case "special_moveuse":
				*p = rightSpecialMoveUse
			default:
				r.Fail("Unknown right")
			}
		case parSkill:
			*p = int32(skill.GetSkillByName(r.ReadIdentifier()))
			if *p == -1 {
				r.Fail("Unknown skill")
			}
		case parNumber:
			*p = r.ReadNumber()
		case parText:
			*p = int32(env.AddDynamicString(r.ReadString()))
		case parComparison:
			c := r.ReadSpecial()
			*p = int32(int8(c))
			if c != 0 && !strings.ContainsRune(comparisons, rune(c)) {
				r.Fail("Unknown comparison operator")
			}
		}
	}
	r.ReadSymbol(')')
	r.NextToken()
}

// as condições: o nome, o tipo e os parâmetros
var conditionTable = []struct {
	name  string
	typ   int32
	types []int
}{
	{"isposition", moveuse.CondIsPosition, []int{parObject, parCoordinate}},
	{"istype", moveuse.CondIsType, []int{parObject, parType}},
	{"iscreature", moveuse.CondIsCreature, []int{parObject}},
	{"isplayer", moveuse.CondIsPlayer, []int{parObject}},
	{"hasflag", moveuse.CondHasFlag, []int{parObject, parFlag}},
	{"hastypeattribute", moveuse.CondHasTypeAttribute, []int{parObject, parTypeAttribute, parComparison, parNumber}},
	{"hasinstanceattribute", moveuse.CondHasInstanceAttribute, []int{parObject, parInstanceAttribute, parComparison, parNumber}},
	{"hastext", moveuse.CondHasText, []int{parObject, parText}},
	{"ispeaceful", moveuse.CondIsPeaceful, []int{parObject}},
	{"maylogout", moveuse.CondMayLogout, []int{parObject}},
	{"hasprofession", moveuse.CondHasProfession, []int{parObject, parNumber}},
	{"haslevel", moveuse.CondHasLevel, []int{parObject, parComparison, parNumber}},
	{"hasright", moveuse.CondHasRight, []int{parObject, parRight}},
	{"hasquestvalue", moveuse.CondHasQuestValue, []int{parObject, parNumber, parComparison, parNumber}},
	{"testskill", moveuse.CondTestSkill, []int{parObject, parSkill, parNumber, parNumber}},
	{"countobjects", moveuse.CondCountObjects, []int{parObject, parComparison, parNumber}},
	{"countobjectsonmap", moveuse.CondCountObjectsOnMap, []int{parCoordinate, parComparison, parNumber}},
	{"isobjectthere", moveuse.CondIsObjectThere, []int{parCoordinate, parType}},
	{"iscreaturethere", moveuse.CondIsCreatureThere, []int{parCoordinate}},
	{"isplayerthere", moveuse.CondIsPlayerThere, []int{parCoordinate}},
	{"isobjectininventory", moveuse.CondIsObjectInInventory, []int{parObject, parType, parNumber}},
	{"isprotectionzone", moveuse.CondIsProtectionZone, []int{parObject}},
	{"ishouse", moveuse.CondIsHouse, []int{parObject}},
	{"ishouseowner", moveuse.CondIsHouseOwner, []int{parObject, parObject}},
	{"isdressed", moveuse.CondIsDressed, []int{parObject}},
	{"random", moveuse.CondRandom, []int{parNumber}},
}

// as ações: o nome, o tipo e os parâmetros
var actionTable = []struct {
	name  string
	typ   int32
	types []int
}{
	{"createonmap", moveuse.ActCreateOnMap, []int{parCoordinate, parType, parNumber}},
	{"create", moveuse.ActCreate, []int{parObject, parType, parNumber}},
	{"monsteronmap", moveuse.ActMonsterOnMap, []int{parCoordinate, parNumber}},
	{"monster", moveuse.ActMonster, []int{parObject, parNumber}},
	{"effectonmap", moveuse.ActEffectOnMap, []int{parCoordinate, parNumber}},
	{"effect", moveuse.ActEffect, []int{parObject, parNumber}},
	{"textonmap", moveuse.ActTextOnMap, []int{parCoordinate, parText, parNumber}},
	{"text", moveuse.ActText, []int{parObject, parText, parNumber}},
	{"changeonmap", moveuse.ActChangeOnMap, []int{parCoordinate, parType, parType, parNumber}},
	{"change", moveuse.ActChange, []int{parObject, parType, parNumber}},
	{"changerel", moveuse.ActChangeRel, []int{parObject, parVector, parType, parType, parNumber}},
	{"setattribute", moveuse.ActSetAttribute, []int{parObject, parInstanceAttribute, parNumber}},
	{"changeattribute", moveuse.ActChangeAttribute, []int{parObject, parInstanceAttribute, parNumber}},
	{"setquestvalue", moveuse.ActSetQuestValue, []int{parObject, parNumber, parNumber}},
	{"damage", moveuse.ActDamage, []int{parObject, parObject, parNumber, parNumber}},
	{"setstart", moveuse.ActSetStart, []int{parObject, parCoordinate}},
	{"writename", moveuse.ActWriteName, []int{parObject, parText, parObject}},
	{"writetext", moveuse.ActWriteText, []int{parText, parObject}},
	{"logout", moveuse.ActLogout, []int{parObject}},
	{"moveallonmap", moveuse.ActMoveAllOnMap, []int{parCoordinate, parCoordinate}},
	{"moveall", moveuse.ActMoveAll, []int{parObject, parCoordinate}},
	{"moveallrel", moveuse.ActMoveAllRel, []int{parObject, parVector}},
	{"movetoponmap", moveuse.ActMoveTopOnMap, []int{parCoordinate, parType, parCoordinate}},
	{"movetop", moveuse.ActMoveTop, []int{parObject, parCoordinate}},
	{"movetoprel", moveuse.ActMoveTopRel, []int{parObject, parVector}},
	{"move", moveuse.ActMove, []int{parObject, parCoordinate}},
	{"moverel", moveuse.ActMoveRel, []int{parObject, parObject, parVector}},
	{"retrieve", moveuse.ActRetrieve, []int{parObject, parVector, parVector}},
	{"deleteallonmap", moveuse.ActDeleteAllOnMap, []int{parCoordinate}},
	{"deletetoponmap", moveuse.ActDeleteTopOnMap, []int{parCoordinate, parType}},
	{"deleteonmap", moveuse.ActDeleteOnMap, []int{parCoordinate, parType}},
	{"delete", moveuse.ActDelete, []int{parObject}},
	{"deleteininventory", moveuse.ActDeleteInInventory, []int{parObject, parType, parNumber}},
	{"description", moveuse.ActDescription, []int{parObject, parObject}},
	{"loaddepot", moveuse.ActLoadDepot, []int{parCoordinate, parType, parObject, parNumber}},
	{"savedepot", moveuse.ActSaveDepot, []int{parCoordinate, parType, parObject, parNumber}},
	{"sendmail", moveuse.ActSendMail, []int{parObject}},
	{"nop", moveuse.ActNop, nil},
}

// loadCondition lê uma condição pelo nome (um nome desconhecido não muda
// nada e não é erro).
//
// origin: LoadCondition @0x0807bcf0 (moveuse.c)
func loadCondition(r *script.Reader, c *moveuse.Condition, env Env) {
	name := r.GetIdentifier()
	r.NextToken()
	for _, e := range conditionTable {
		if e.name == name {
			c.Type = e.typ
			loadParameters(r, &c.Parameters, env, e.types...)
			return
		}
	}
}

// loadAction lê uma ação pelo nome (um nome desconhecido não muda nada).
//
// origin: LoadAction @0x0807c500 (moveuse.c)
func loadAction(r *script.Reader, a *moveuse.Action, env Env) {
	name := r.GetIdentifier()
	r.NextToken()
	for _, e := range actionTable {
		if e.name == name {
			a.Type = e.typ
			loadParameters(r, &a.Parameters, env, e.types...)
			return
		}
	}
}

var eventNames = []string{"use", "multiuse", "movement", "collision", "separation"}

// LoadDataBase lê <dataPath>/moveuse.dat: os blocos BEGIN "nome" … END e as
// regras "evento, condições -> ações" (as condições com ! ou ~). Um erro do
// script volta como o texto da exceção.
//
// QUIRK: depois das ações, um texto solto é pulado.
//
// origin: LoadDataBase @0x0807d100 (moveuse.c)
func LoadDataBase(dataPath string, db *moveuse.Database, env Env) error {
	env.Print(printLevelBasic, "Lade Move/Use-Datenbank ...\n")
	r := script.NewReader(env.Script())
	err := script.Catch(func() {
		r.Open(dataPath + "/moveuse.dat")
		for k := range db.Rules {
			db.Rules[k] = db.Rules[k][:0]
		}
		r.NextToken()
		for r.Token() != script.EndOfFile {
			word := r.GetIdentifier()
			switch word {
			case "begin":
				r.ReadString()
				r.NextToken()
				continue
			case "end":
				r.NextToken()
				continue
			}
			event := -1
			for k, n := range eventNames {
				if word == n {
					event = k
				}
			}
			if event == -1 {
				r.Fail("Unknown event type")
			}
			rule := db.NewRule(event)
			rule.FirstCondition = int32(len(db.Conditions)) + 1
			r.ReadSymbol(',')
			for {
				r.NextToken()
				c := db.NewCondition()
				c.Modifier = moveuse.ModifierNormal
				if r.Token() == script.Special {
					switch r.GetSpecial() {
					case '!':
						c.Modifier = moveuse.ModifierNot
						r.NextToken()
					case '~':
						c.Modifier = moveuse.ModifierTilde
						r.NextToken()
					}
				}
				loadCondition(r, c, env)
				if r.Token() == script.Special && r.GetSpecial() == ',' {
					continue
				}
				if r.Token() != script.Special || r.GetSpecial() != script.SpecialArrow {
					r.Fail("'->' expected")
				}
				break
			}
			rule.LastCondition = int32(len(db.Conditions))
			r.NextToken()
			rule.FirstAction = int32(len(db.Actions)) + 1
			for {
				loadAction(r, db.NewAction(), env)
				if r.Token() == script.Special && r.GetSpecial() == ',' {
					r.NextToken()
					continue
				}
				break
			}
			if r.Token() == script.String {
				r.NextToken()
			}
			rule.LastAction = int32(len(db.Actions))
		}
		r.Close()
		env.Print(printLevelBasic, fmt.Sprintf("Move/Use-Datenbank mit %d/%d/%d/%d/%d Regeln gelesen.\n",
			len(db.Rules[0]), len(db.Rules[1]), len(db.Rules[2]), len(db.Rules[3]), len(db.Rules[4])))
	})
	r.Destroy()
	return err
}

// InitMoveUse começa o banco: as condições e as ações do zero, a carga e
// as cartas.
//
// origin: InitMoveUse @0x0807d520 (moveuse.c)
func InitMoveUse(dataPath string, db *moveuse.Database, env Env) error {
	db.Reset()
	if err := LoadDataBase(dataPath, db, env); err != nil {
		return err
	}
	db.DelayedMails = db.DelayedMails[:0]
	return nil
}
