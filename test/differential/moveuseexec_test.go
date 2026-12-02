package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Executar as regras (moveuse.c, fatia 4): ExecuteAction e HandleEvent, no
// mundo das ações simples, com o mapa, os objetos, GetInfo, CronInfo,
// GetTopObject e GetCreature(id) de verdade, e CreateMonster,
// GraphicalEffect, Change (o atributo), Damage, SetQuestValue, SaveData,
// StartLogout, DeleteAtCreature, SendMessage, as strings dinâmicas, os
// depots e SendMail como stubs.

const (
	eaRecursionDepth = 0x08127954
	eaPlayerConn     = 0x318
	eaPlayerStart    = 0x264
)

type eaWorld struct {
	*msWorld
	creatures []world.Object
	textObjs  []world.Object
	texts     []uint32
	words     map[uint32]string
	conn      map[*creature.Creature]uint32
	actMem    uint32
	tempMem   uint32
	changeSq  []int32
	damageSq  []int32
	delAtSq   []int32
	loadSq    []int32
	saveSq    []int32
	mailSq    []int32
	addSq     []int32
	db        *moveuse.Database
	logs      []string
}

func newEaWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *eaWorld {
	t.Helper()
	w := &eaWorld{msWorld: newMsWorld(t, emu, r), words: map[uint32]string{}, conn: map[*creature.Creature]uint32{},
		db: &moveuse.Database{}}
	// os objetos de texto (antes de trocar AddDynamicString pelo stub)
	var textType int32
	for id := int32(11); id < 1500 && textType == 0; id++ {
		if tp := w.cat.Type(id); tp.HasFlag(item.FlagText) && tp.HasFlag(item.FlagTake) {
			textType = id
		}
	}
	for k, s := range []string{"hello", "Lorem %N ipsum", "%N", "Ab-%", "50%off", strings.Repeat("a", 200), strings.Repeat("b", 201), "%Nx%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N%N"} {
		h := uint32(5000 + k)
		w.texts = append(w.texts, h)
		w.words[h] = s
	}
	if textType != 0 {
		for k := 0; k < 3; k++ {
			con := w.st.MapContainer(32001+int32(k), 32003, 7)
			old := map[world.Object]bool{}
			for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
				old[o] = true
			}
			w.putType(con, textType)
			for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
				if !old[o] {
					h := w.texts[r.IntN(len(w.texts))]
					w.st.SetAttribute(o, item.InstanceTextString, h)
					w.same("setAttribute", call(t, emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o),
						int32(item.InstanceTextString), int32(h)))
					w.objs = append(w.objs, o)
					w.textObjs = append(w.textObjs, o)
				}
			}
		}
	}
	for _, fn := range []string{"_Z13CreateMonsteriiiiimb", "_Z15GraphicalEffect6Objecti", "_Z6Change6Object17INSTANCEATTRIBUTEm",
		"_ZN9TCreature6DamageEPS_ii", "_ZN7TPlayer13SetQuestValueEii", "_ZN7TPlayer8SaveDataEv", "_ZN9TCreature11StartLogoutEbb",
		"_Z16DeleteAtCreaturem10ObjectTypeim", "_Z11SendMessageP11TConnectioniPcz", "_Z12LoadDepotBoxmi6Object",
		"_Z12SaveDepotBoxmi6Object", "_Z8SendMail6Object", "_Z16GetDynamicStringm", "_Z16AddDynamicStringPc",
		"_Z19DeleteDynamicStringm"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z7GetInfo6Object", "_Z8CronInfo6Objectb", "_Z12GetTopObjectiiib", "_Z11GetCreaturem",
		"_Z14GetFirstObjectiii", "_Z18GetFirstSpecObjectiii10ObjectType", "_Z23GetFirstContainerObject6Object"} {
		_ = emu.Restore(fn)
	}
	// as criaturas: os objetos e a conexão dos jogadores
	keys := make([]string, 0, len(w.getCreature))
	for k := range w.getCreature {
		keys = append(keys, k)
	}
	sort.Strings(keys) // a ordem não depende do mapa
	for _, k := range keys {
		v := w.getCreature[k]
		var o uint32
		fmt.Sscan(k, &o)
		w.creatures = append(w.creatures, world.Object(o))
		if c := w.byAddr[v.(uint32)]; c != nil && c.Type == creature.TypePlayer {
			conn := uint32(0xb000 + 16*len(w.conn))
			w.conn[c] = conn
			w.write(v.(uint32)+eaPlayerConn, le32(int32(conn)))
		}
	}
	call(t, emu, "_GLOBAL__I_MoveUseConditions") // os vetores do banco
	var err error
	if w.actMem, err = emu.Alloc(0x18, nil); err != nil {
		t.Fatal(err)
	}
	if w.tempMem, err = emu.Alloc(4, nil); err != nil {
		t.Fatal(err)
	}
	msQM := w.extraQM
	w.extraQM = func() map[string]any {
		q := msQM()
		seq := func(s []int32) []int32 { return append([]int32{}, s...) }
		q["ChangeSeq"], q["DeleteAtCreatureSeq"] = seq(w.changeSq), seq(w.delAtSq)
		q["LoadDepotBoxSeq"], q["SaveDepotBoxSeq"], q["SendMailSeq"] = seq(w.loadSq), seq(w.saveSq), seq(w.mailSq)
		q["AddDynamicStringSeq"] = seq(w.addSq)
		var dmg []any
		for _, v := range w.damageSq {
			if v != 0 {
				dmg = append(dmg, []int32{v})
			} else {
				dmg = append(dmg, 0)
			}
		}
		q["DamageSeq"] = dmg
		ds := map[string]any{}
		for h, s := range w.words {
			ds[fmt.Sprint(h)] = s
		}
		q["DynamicString"] = ds
		return q
	}
	return w
}

// eaEnv é o mundo das regras: o das ações simples e o resto.
type eaEnv struct {
	msEnv
	w *eaWorld
}

func (e eaEnv) Catalog() *item.Catalog { return e.w.cat }
func (e eaEnv) CreatureByObject(obj world.Object) *creature.Creature {
	a, ok := e.w.getCreature[fmt.Sprint(uint32(obj))]
	if !ok {
		return nil
	}
	return e.w.byAddr[a.(uint32)]
}
func (e eaEnv) CreatureByID(id uint32) *creature.Creature { return e.w.reg.Get(id) }
func (e eaEnv) CreatureID(obj world.Object) uint32        { return e.w.st.CreatureID(obj) }
func (e eaEnv) FirstObject(x, y, z int32) world.Object    { return e.w.st.FirstObject(x, y, z) }
func (e eaEnv) FirstObjectOfType(x, y, z int32, t item.ObjectType) world.Object {
	return e.w.st.FirstObjectOfType(x, y, z, t)
}
func (e eaEnv) FirstContainerObject(con world.Object) world.Object {
	return e.w.st.FirstInContainer(con)
}
func (e eaEnv) TopObject(x, y, z int32, move bool) world.Object {
	return e.w.info.TopObject(x, y, z, move)
}
func (e eaEnv) CronInfo(obj world.Object, remove bool) int32 { return e.w.st.CronInfo(obj, remove) }
func (e eaEnv) Text(h uint32) *string {
	s := e.w.words[h]
	return &s
}
func (e eaEnv) AddText(text string) uint32 {
	e.w.rec(map[string]any{"fn": "AddDynamicString", "text": text})
	return uint32(popInt(&e.w.addSq))
}
func (e eaEnv) DeleteText(h uint32) { e.w.rec(map[string]any{"fn": "DeleteDynamicString", "h": h}) }
func (e eaEnv) CreateMonster(race, x, y, z, home int32, master uint32, effect bool) {
	e.w.rec(map[string]any{"fn": "CreateMonster", "race": race, "x": x, "y": y, "z": z, "home": home, "master": master,
		"flag": b01(effect)})
}
func (e eaEnv) GraphicalEffect(obj world.Object, effect int32) {
	e.w.rec(map[string]any{"fn": "GraphicalEffect", "obj": uint32(obj), "effect": uint32(effect)})
}
func (e eaEnv) ChangeAttribute(obj world.Object, a item.InstanceAttribute, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "Change", "obj": uint32(obj), "attr": uint32(a), "value": value})
	return result.Result(popInt(&e.w.changeSq))
}
func (e eaEnv) Damage(target, attacker *creature.Creature, damage, kind int32) result.Result {
	var a uint32
	if attacker != nil {
		a = e.w.addr[attacker]
	}
	e.w.rec(map[string]any{"fn": "Damage", "cr": e.w.addr[target], "attacker": a, "amount": damage, "type": uint32(kind)})
	return result.Result(popInt(&e.w.damageSq))
}
func (e eaEnv) SetQuestValue(p *creature.Creature, nr, value int32) {
	e.w.rec(map[string]any{"fn": "SetQuestValue", "cr": e.w.addr[p], "nr": nr, "value": value})
}
func (e eaEnv) Log(file, text string) { e.w.logs = append(e.w.logs, file+": "+text) }
func (e eaEnv) SaveData(p *creature.Creature) {
	e.w.rec(map[string]any{"fn": "SaveData", "cr": e.w.addr[p]})
}
func (e eaEnv) StartLogout(c *creature.Creature, force, stop bool) {
	e.w.rec(map[string]any{"fn": "StartLogout", "cr": e.w.addr[c], "force": b01(force), "stop": b01(stop)})
}
func (e eaEnv) DeleteAtCreature(id uint32, t item.ObjectType, count int32, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "DeleteAtCreature", "id": id, "type": t.ID(), "amount": count, "value": value})
	return result.Result(popInt(&e.w.delAtSq))
}
func (e eaEnv) Info(obj world.Object) (string, bool) { return e.w.info.Description(obj) }
func (e eaEnv) SendMessage(p *creature.Creature, mode int32, text string) {
	e.w.rec(map[string]any{"fn": "SendMessage", "conn": e.w.conn[p], "mode": mode, "text": text})
}
func (e eaEnv) LoadDepotBox(id uint32, nr int32, con world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "LoadDepotBox", "id": id, "nr": nr, "con": uint32(con)})
	return result.Result(popInt(&e.w.loadSq))
}
func (e eaEnv) SaveDepotBox(id uint32, nr int32, con world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "SaveDepotBox", "id": id, "nr": nr, "con": uint32(con)})
	return result.Result(popInt(&e.w.saveSq))
}
func (e eaEnv) SendMail(obj world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "SendMail", "obj": uint32(obj)})
	return result.Result(popInt(&e.w.mailSq))
}

// As condições de HandleEvent (só as que o sorteio usa).
func (e eaEnv) CountInContainer(con world.Object) int32 { return e.w.info.CountInContainer(con) }
func (e eaEnv) InventoryObject(uint32, item.ObjectType, uint32) world.Object {
	panic("não sorteado")
}
func (e eaEnv) BodyPosition(world.Object) int32                    { panic("não sorteado") }
func (e eaEnv) DynamicString(h uint32) string                      { return e.w.words[h] }
func (e eaEnv) IsPeaceful(*creature.Creature) bool                 { panic("não sorteado") }
func (e eaEnv) LogoutPossible(*creature.Creature) int32            { panic("não sorteado") }
func (e eaEnv) EffectiveProfession(*creature.Creature) uint8       { panic("não sorteado") }
func (e eaEnv) QuestValue(*creature.Creature, int32) int32         { panic("não sorteado") }
func (e eaEnv) CheckRight(uint32, int32) bool                      { panic("não sorteado") }
func (e eaEnv) Probe(*creature.Creature, int32, int32, int32) bool { panic("não sorteado") }
func (e eaEnv) IsProtectionZone(int32, int32, int32) bool          { panic("não sorteado") }
func (e eaEnv) IsHouse(int32, int32, int32) bool                   { panic("não sorteado") }
func (e eaEnv) HouseID(int32, int32, int32) uint16                 { panic("não sorteado") }
func (e eaEnv) IsOwner(uint16, *creature.Creature) bool            { panic("não sorteado") }
func (e eaEnv) Random(min, max int32) int32                        { return rcEnv{e.w.rcWorld}.Random(min, max) }

// eaObject sorteia um objeto do evento (às vezes uma criatura, às vezes
// nenhum).
func (w *eaWorld) eaObject(r *rand.Rand) world.Object {
	if r.IntN(3) == 0 && len(w.creatures) > 0 {
		return w.creatures[r.IntN(len(w.creatures))]
	}
	if r.IntN(6) == 0 && len(w.textObjs) > 0 {
		return w.textObjs[r.IntN(len(w.textObjs))]
	}
	return w.someObj(r)
}

// eaCoordinate sorteia uma coordenada empacotada (às vezes a de um objeto).
func (w *eaWorld) eaCoordinate(r *rand.Rand, objs []world.Object) int32 {
	if r.IntN(2) == 0 {
		for _, o := range objs {
			if o != world.None && r.IntN(2) == 0 {
				x, y, z := w.st.Coordinates(o)
				return int32(kernel.PackAbsoluteCoordinate(x, y, z))
			}
		}
	}
	f := w.fields[r.IntN(len(w.fields))]
	return int32(kernel.PackAbsoluteCoordinate(f[0], f[1], f[2]))
}

// eaTypeAt sorteia um tipo, às vezes o de um objeto da coordenada.
func (w *eaWorld) eaTypeAt(r *rand.Rand, coord int32) int32 {
	if r.IntN(3) != 0 {
		x, y, z := kernel.UnpackAbsoluteCoordinate(uint32(coord))
		var all []world.Object
		for o := w.st.FirstObject(x, y, z); o != world.None; o = w.st.Next(o) {
			all = append(all, o)
		}
		if len(all) > 0 {
			return w.st.Type(all[r.IntN(len(all))]).ID()
		}
	}
	return w.someType(r).ID()
}

const (
	eaObj = iota
	eaType
	eaNumber
	eaCoord
	eaVector
	eaText
	eaAttr
	eaFlag
	eaComparison
)

// eaKinds são os parâmetros de cada ação (como na carga).
var eaKinds = [][]int{
	{eaCoord, eaType, eaNumber}, {eaObj, eaType, eaNumber}, {eaCoord, eaNumber}, {eaObj, eaNumber},
	{eaCoord, eaNumber}, {eaObj, eaNumber}, {eaCoord, eaText, eaNumber}, {eaObj, eaText, eaNumber},
	{eaCoord, eaType, eaType, eaNumber}, {eaObj, eaType, eaNumber}, {eaObj, eaVector, eaType, eaType, eaNumber},
	{eaObj, eaAttr, eaNumber}, {eaObj, eaAttr, eaNumber}, {eaObj, eaNumber, eaNumber}, {eaObj, eaObj, eaNumber, eaNumber},
	{eaObj, eaCoord}, {eaObj, eaText, eaObj}, {eaText, eaObj}, {eaObj}, {eaCoord, eaCoord}, {eaObj, eaCoord},
	{eaObj, eaVector}, {eaCoord, eaType, eaCoord}, {eaObj, eaCoord}, {eaObj, eaVector}, {eaObj, eaCoord},
	{eaObj, eaObj, eaVector}, {eaObj, eaVector, eaVector}, {eaCoord}, {eaCoord, eaType}, {eaCoord, eaType}, {eaObj},
	{eaObj, eaType, eaNumber}, {eaObj, eaObj}, {eaCoord, eaType, eaObj, eaNumber}, {eaCoord, eaType, eaObj, eaNumber},
	{eaObj}, nil,
}

// eaParams sorteia os parâmetros dos tipos.
func (w *eaWorld) eaParams(r *rand.Rand, kinds []int, objs []world.Object) [moveuse.MaxParameters]int32 {
	var p [moveuse.MaxParameters]int32
	lastCoord := int32(0)
	for i, k := range kinds {
		switch k {
		case eaObj:
			p[i] = int32(r.IntN(5))
			if r.IntN(20) == 0 {
				p[i] = 7
			}
		case eaType:
			if lastCoord != 0 {
				p[i] = w.eaTypeAt(r, lastCoord)
			} else {
				p[i] = w.someType(r).ID()
			}
		case eaNumber:
			p[i] = []int32{0, 1, 2, 3, 5, 10, -1, -5, 100}[r.IntN(9)]
		case eaCoord:
			p[i] = w.eaCoordinate(r, objs)
			lastCoord = p[i]
		case eaVector:
			p[i] = int32(kernel.PackRelativeCoordinate(r.Int32N(3)-1, r.Int32N(3)-1, 0))
		case eaText:
			p[i] = int32(w.texts[r.IntN(len(w.texts))])
		case eaAttr:
			p[i] = r.Int32N(item.NumInstanceAttributes)
		case eaFlag:
			p[i] = r.Int32N(64)
		case eaComparison:
			p[i] = int32("<=>GLN"[r.IntN(6)])
		}
	}
	return p
}

// eaAction sorteia uma ação (às vezes de tipo desconhecido).
func (w *eaWorld) eaAction(r *rand.Rand, objs []world.Object) moveuse.Action {
	a := moveuse.Action{Type: r.Int32N(int32(len(eaKinds)))}
	a.Parameters = w.eaParams(r, eaKinds[a.Type], objs)
	if r.IntN(40) == 0 {
		a.Type = []int32{38, 50, -1}[r.IntN(3)]
	}
	return a
}

// eaCondition sorteia uma das condições que HandleEvent usa no teste.
func (w *eaWorld) eaCondition(r *rand.Rand, objs []world.Object) moveuse.Condition {
	conds := []struct {
		typ   int32
		kinds []int
	}{
		{moveuse.CondIsPosition, []int{eaObj, eaCoord}}, {moveuse.CondIsType, []int{eaObj, eaType}},
		{moveuse.CondIsCreature, []int{eaObj}}, {moveuse.CondHasFlag, []int{eaObj, eaFlag}},
		{moveuse.CondHasInstanceAttribute, []int{eaObj, eaAttr, eaComparison, eaNumber}},
		{moveuse.CondCountObjects, []int{eaObj, eaComparison, eaNumber}}, {moveuse.CondIsCreatureThere, []int{eaCoord}},
		{moveuse.CondRandom, []int{eaNumber}},
	}
	c := conds[r.IntN(len(conds))]
	cond := moveuse.Condition{Type: c.typ, Parameters: w.eaParams(r, c.kinds, objs)}
	if c.typ == moveuse.CondRandom {
		cond.Parameters[0] = r.Int32N(101)
	}
	if r.IntN(4) == 0 {
		cond.Modifier = 1
	}
	return cond
}

func (w *eaWorld) writeAction(addr uint32, a moveuse.Action) {
	b := le32(a.Type)
	for _, v := range a.Parameters {
		b = append(b, le32(v)...)
	}
	w.write(addr, b)
}

func (w *eaWorld) eaStep(r *rand.Rand, where string) {
	t := w.t
	env := eaEnv{msEnv{w.msWorld}, w}
	fail := func(n int) []int32 {
		var s []int32
		for k := 0; k < n; k++ {
			v := int32(0)
			if r.IntN(5) == 0 {
				v = []int32{3, 4, 8, 10, 31, 14}[r.IntN(6)]
			}
			s = append(s, v)
		}
		return s
	}
	w.createSeq, w.createAtSeq, w.changeSeq, w.moveSq, w.delSeq = fail(40), fail(40), fail(40), fail(40), fail(40)
	w.createRet, w.createAtRet = nil, nil
	for k := 0; k < 40; k++ {
		w.createRet = append(w.createRet, int32(w.someObj(r)))
		w.createAtRet = append(w.createAtRet, int32(w.someObj(r)))
	}
	w.changeSq, w.damageSq, w.delAtSq, w.loadSq, w.saveSq, w.mailSq = fail(20), fail(20), fail(20), fail(20), fail(20), fail(20)
	w.addSq = nil
	for k := 0; k < 20; k++ {
		w.addSq = append(w.addSq, 6000+r.Int32N(100))
	}
	w.found = nil
	for id := range w.players {
		if r.IntN(2) == 0 {
			w.found = append(w.found, id)
		}
	}
	w.pushAt()
	user, obj1, obj2, temp := w.eaObject(r), w.eaObject(r), w.eaObject(r), w.eaObject(r)
	objs := []world.Object{user, obj1, obj2, temp}
	event := r.IntN(moveuse.NumEvents)

	if r.IntN(6) != 0 { // ExecuteAction
		a := w.eaAction(r, objs)
		w.writeAction(w.actMem, a)
		w.write(w.tempMem, le32(int32(temp)))
		where = fmt.Sprintf("%s ExecuteAction(%d, %+v)", where, event, a)
		o := call(t, w.emu, "_Z13ExecuteAction9EventTypeR14TMoveUseAction6ObjectS2_S2_RS2_", event, w.actMem,
			w.objArg(user), w.objArg(obj1), w.objArg(obj2), w.tempMem)
		gt := temp
		moveuse.ExecuteAction(event, &a, user, obj1, obj2, &gt, env)
		w.eaCompare(where, o, &gt)
		return
	}
	// HandleEvent: algumas regras com condições e ações
	w.db = &moveuse.Database{}
	nRules := 1 + r.IntN(4)
	for i := 0; i < nRules; i++ {
		ru := w.db.NewRule(event)
		ru.FirstCondition = int32(len(w.db.Conditions) + 1)
		for k := r.IntN(3); k > 0; k-- {
			*w.db.NewCondition() = w.eaCondition(r, objs)
		}
		ru.LastCondition = int32(len(w.db.Conditions))
		ru.FirstAction = int32(len(w.db.Actions) + 1)
		for k := 1 + r.IntN(3); k > 0; k-- {
			*w.db.NewAction() = w.eaAction(r, objs)
		}
		ru.LastAction = int32(len(w.db.Actions))
	}
	for i, c := range w.db.Conditions {
		p := call(t, w.emu, "_ZN6vectorI17TMoveUseConditionEclEi", uint32(muConditions), int32(i+1)).EAX
		b := append(le32(c.Modifier), le32(c.Type)...)
		for _, v := range c.Parameters {
			b = append(b, le32(v)...)
		}
		w.write(p, b)
	}
	for i, a := range w.db.Actions {
		p := call(t, w.emu, "_ZN6vectorI14TMoveUseActionEclEi", uint32(muActions), int32(i+1)).EAX
		w.writeAction(p, a)
	}
	vec := uint32(muDatabases + 0x30*event)
	for i, ru := range w.db.Rules[event] {
		p := call(t, w.emu, "_ZN6vectorI12TMoveUseRuleEclEi", vec, int32(i+1)).EAX
		w.write(p, append(append(append(le32(ru.FirstCondition), le32(ru.LastCondition)...), le32(ru.FirstAction)...),
			le32(ru.LastAction)...))
	}
	w.write(vec+0x2c, le32(int32(len(w.db.Rules[event]))))
	w.db.Depth = []int32{0, 0, 0, 3, 10, 11}[r.IntN(6)]
	w.write(eaRecursionDepth, le32(w.db.Depth))
	w.pushAt() // as chamadas acima não consomem as sequências, mas o mundo é reenviado
	where = fmt.Sprintf("%s HandleEvent(%d) depth %d %+v %+v %+v", where, event, w.db.Depth, w.db.Rules[event],
		w.db.Conditions, w.db.Actions)
	o := call(t, w.emu, "_Z11HandleEvent9EventType6ObjectS0_S0_", event, w.objArg(user), w.objArg(obj1), w.objArg(obj2))
	depth := w.db.Depth
	g := w.db.HandleEvent(event, user, obj1, obj2, env)
	if e := o.EAX&0xff != 0; e != g {
		t.Fatalf("%s: Go %v, original %v", where, g, e)
	}
	if d := int32(w.u32(eaRecursionDepth)); d != depth || w.db.Depth != depth {
		t.Fatalf("%s: profundidade Go %d, original %d (antes %d)", where, w.db.Depth, d, depth)
	}
	w.eaCompare(where, o, nil)
}

// eaCompare confere o temporário, as posições de partida, o Log, as
// chamadas e os erros.
func (w *eaWorld) eaCompare(where string, o emuclient.Result, temp *world.Object) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	if e := world.Object(w.u32(w.tempMem)); temp != nil && e != *temp {
		t.Fatalf("%s: temp Go %d, original %d", where, *temp, e)
	}
	var logs []string
	for _, x := range o.Output {
		if file, ok := strings.CutPrefix(x[0], "log:"); ok {
			logs = append(logs, file+": "+x[1])
		}
	}
	if fmt.Sprint(logs) != fmt.Sprint(w.logs) {
		t.Fatalf("%s: Log Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	for c, a := range w.addr {
		if c.Type != creature.TypePlayer {
			continue
		}
		b, err := w.emu.Read(a+eaPlayerStart, 12)
		if err != nil {
			t.Fatal(err)
		}
		e := world.Point{X: int32(binary.LittleEndian.Uint32(b)), Y: int32(binary.LittleEndian.Uint32(b[4:])),
			Z: int32(binary.LittleEndian.Uint32(b[8:]))}
		if e != c.Start {
			t.Fatalf("%s: início de %s Go %v, original %v", where, c.Name, c.Start, e)
		}
	}
	w.same(where, o)
}

func TestMoveUseExecuteAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 16, 500
	if testing.Short() {
		worlds, ops = 2, 250
	}
	inShards(t, 2, worlds, 9301, 109, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newEaWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.eaStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
