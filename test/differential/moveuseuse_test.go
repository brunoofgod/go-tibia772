package differential

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Usar os objetos (moveuse.c, fatia 6a): UseContainer, UseChest,
// UseLiquidContainer, UseFood, UseTextObject e UseAnnouncer, no mundo das
// cartas, com o mapa, os objetos, GetName, GetCompleteWeight,
// CountObjectsInContainer e CoordinateFlag de verdade, e GetPlayer, as
// janelas, as missões, os skills, Copy, Move, Delete, Change, Damage,
// DrinkPotion, Talk, CreatePool, o corpo, a data e a hora como stubs.

var useSrv = mailSrv + `TypeID = 126
Name = "a treasure chest"
Flags = {Container, Chest, Unmove}
TypeID = 127
Name = "a mug"
Flags = {LiquidContainer, Take}
TypeID = 128
Name = "a well"
Flags = {LiquidSource, Unmove}
Attributes = {SourceLiquidType=2}
TypeID = 129
Name = "a fish"
Flags = {Food, Take}
Attributes = {Nutrition=10, Weight=520}
TypeID = 130
Name = "a calendar"
Flags = {Information}
Attributes = {InformationType=1}
TypeID = 131
Name = "a clock"
Flags = {Information}
Attributes = {InformationType=2}
TypeID = 132
Name = "a shrine"
Flags = {Information}
Attributes = {InformationType=3}
TypeID = 133
Name = "a notice board"
Flags = {Information, Text}
Attributes = {InformationType=4}
TypeID = 134
Name = "a broken sign"
Flags = {Information}
Attributes = {InformationType=7}
TypeID = 135
Name = "a statue"
Flags = {Unmove, Take}
TypeID = 136
Name = "a backpack"
Flags = {Container, Take, MovementEvent}
Attributes = {Weight=1800}
TypeID = 137
Name = "a pool of blood"
Flags = {LiquidPool, Bottom}
Attributes = {Meaning=31}
TypeID = 138
Name = "a table"
Flags = {Unlay}
TypeID = 139
Name = "a plate armor"
Flags = {Take}
Attributes = {Weight=12345}
TypeID = 140
Name = "a bag"
Flags = {Container, Take}
Attributes = {Weight=850}
`

const (
	usChest    = 126
	usMug      = 127
	usWell     = 128
	usFish     = 129
	usStatue   = 135
	usBackpack = 136
	usTable    = 138
	usArmor    = 139
	usGrass    = 110

	usSkillCarry = 0x18
	usSkillFed   = 0x3c
	usSkillDrunk = 0x54
	usTSkillVT   = 0x081282c0 + 8 // o vtable de TSkill (o ponto de endereço)
)

type usPlayer struct {
	*mlPlayer
	skills  map[int32]uint32 // nr -> TSkill do emulador
	timer   map[int32]int32
	max     map[int32]int32
	carry   int32
	invW    int32
	obj     world.Object // o objeto de criatura no mapa
	open    map[int32]world.Object
	body    map[int32]world.Object
	bodyCon map[int32]world.Object
	rights  map[int32]bool
}

type usWorld struct {
	*mlWorld
	us       []*usPlayer
	usByC    map[*creature.Creature]*usPlayer
	questSq  []int32
	copySq   []int32
	copyRet  []int32
	chgSq    []int32
	dmgSq    []int32
	potionSq []int32
	talkSq   []int32
	poolSq   []int32
	date     [3]int32
	time     [2]int32
	objs     map[int32][]world.Object // tipo -> objetos postos
}

func newUsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *usWorld {
	t.Helper()
	return newUsWorldSrv(t, emu, r, useSrv)
}

func newUsWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *usWorld {
	t.Helper()
	w := &usWorld{mlWorld: newMlWorldSrv(t, emu, r, srv), usByC: map[*creature.Creature]*usPlayer{},
		objs: map[int32][]world.Object{}}
	for _, fn := range []string{"_Z9GetPlayerm", "_ZN7TPlayer13GetQuestValueEi", "_ZN7TPlayer13SetQuestValueEii",
		"_ZN7TPlayer16GetOpenContainerEi", "_ZN7TPlayer16SetOpenContainerEi6Object", "_Z13SendContainerP11TConnectioni",
		"_Z18SendCloseContainerP11TConnectioni", "_Z12SendEditTextP11TConnection6Object", "_Z4TalkmiPcS_b",
		"_Z11DrinkPotionm6Object", "_ZN6TSkill10TimerValueEv", "_ZN6TSkill3GetEv", "_ZN10TSkillBase8SetTimerEtiiii",
		"_Z4Copy6ObjectS_", "_Z18GetInventoryWeightm", "_Z13GetBodyObjectmi", "_Z16GetBodyContainermi",
		"_Z7GetDateRiS_S_", "_Z7GetTimeRiS_", "_Z10CreatePool6Object10ObjectTypem",
		"_Z6Change6Object17INSTANCEATTRIBUTEm", "_ZN9TCreature6DamageEPS_ii"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// os campos: grama (BANK) em uns, mesa (UNLAY) em outros
	for x := int32(32000); x < 32010; x++ {
		for y := int32(32000); y < 32004; y++ {
			if r.IntN(3) != 0 {
				w.place(x, y, 7, usGrass)
			}
			if r.IntN(5) == 0 {
				w.place(x, y, 7, usTable)
			}
		}
	}
	for _, mp := range w.players {
		up := &usPlayer{mlPlayer: mp, skills: map[int32]uint32{}, timer: map[int32]int32{}, max: map[int32]int32{},
			open: map[int32]world.Object{}, body: map[int32]world.Object{}, bodyCon: map[int32]world.Object{},
			rights: map[int32]bool{}}
		for nr, off := range map[int32]uint32{5: usSkillCarry, 14: usSkillFed, 20: usSkillDrunk} {
			a, err := emu.Alloc(0x40, nil)
			if err != nil {
				t.Fatal(err)
			}
			up.skills[nr] = a
			w.write(a, le32(usTSkillVT))
			w.write(mp.addr+off, le32(int32(a)))
		}
		// o objeto de criatura, num campo do mapa
		con := w.st.MapContainer(32000+r.Int32N(10), 32000+r.Int32N(4), 7)
		up.obj = w.st.Put(con, w.cat.Type(item.CreatureContainer), mp.p.ID)
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(item.CreatureContainer)), int(mp.p.ID))
		if world.Object(o.OutInt(0)) != up.obj {
			t.Fatalf("SetObject: Go %d, original %d", up.obj, o.OutInt(0))
		}
		w.same("SetObject", o)
		w.us = append(w.us, up)
		w.usByC[&mp.p.Creature] = up
	}
	return w
}

// usEnv é o mundo de usar.
type usEnv struct {
	mlEnv
	w *usWorld
}

func (e usEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return e.w.st.CoordinateFlag(x, y, z, f)
}
func (e usEnv) MapContainerOf(obj world.Object) world.Object { return e.w.st.MapContainerOf(obj) }

// O que só a fatia 6b usa (us2Env).
func (e usEnv) CreatureByID(uint32) *creature.Creature            { panic("não usado") }
func (e usEnv) GraphicalEffect(world.Object, int32)               { panic("não usado") }
func (e usEnv) Random(int32, int32) int32                         { panic("não usado") }
func (e usEnv) Empty(world.Object, int32) result.Result           { panic("não usado") }
func (e usEnv) HouseID(int32, int32, int32) uint16                { panic("não usado") }
func (e usEnv) IsOwner(uint16, *creature.Creature) bool           { panic("não usado") }
func (e usEnv) MayOpenDoor(world.Object, *creature.Creature) bool { panic("não usado") }
func (e usEnv) Info(world.Object) (string, bool)                  { panic("não usado") }
func (e usEnv) HandleEvent(int, world.Object, world.Object, world.Object) bool {
	panic("não usado")
}

func (e usEnv) info() objectinfo.Info              { return objectinfo.Info{Store: e.w.st, Catalog: e.w.cat} }
func (e usEnv) CreatureID(obj world.Object) uint32 { return e.w.st.CreatureID(obj) }
func (e usEnv) ChangeAttribute(obj world.Object, a item.InstanceAttribute, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "Change", "obj": uint32(obj), "attr": uint32(a), "value": value})
	return result.Result(popInt(&e.w.chgSq))
}
func (e usEnv) Damage(target, _ *creature.Creature, damage, kind int32) result.Result {
	e.w.rec(map[string]any{"fn": "Damage", "cr": e.w.usByC[target].addr, "attacker": 0, "amount": damage,
		"type": uint32(kind)})
	return result.Result(popInt(&e.w.dmgSq))
}
func (e usEnv) SetQuestValue(p *creature.Creature, nr, value int32) {
	e.w.rec(map[string]any{"fn": "SetQuestValue", "cr": e.w.usByC[p].addr, "nr": nr, "value": value})
}
func (e usEnv) Player(id uint32) *creature.Creature {
	for _, up := range e.w.us {
		if up.p.ID == id {
			return &up.p.Creature
		}
	}
	return nil
}
func (e usEnv) OpenContainer(p *creature.Creature, window int32) world.Object {
	if o, ok := e.w.usByC[p].open[window]; ok {
		return o
	}
	return world.None
}
func (e usEnv) SetOpenContainer(p *creature.Creature, window int32, obj world.Object) {
	e.w.rec(map[string]any{"fn": "SetOpenContainer", "cr": e.w.usByC[p].addr, "window": window, "obj": uint32(obj)})
}
func (e usEnv) SendContainer(p *creature.Creature, window int32) {
	e.w.rec(map[string]any{"fn": "SendContainer", "conn": e.w.usByC[p].conn, "window": window})
}
func (e usEnv) SendCloseContainer(p *creature.Creature, window int32) {
	e.w.rec(map[string]any{"fn": "SendCloseContainer", "conn": e.w.usByC[p].conn, "window": window})
}
func (e usEnv) SendEditText(p *creature.Creature, obj world.Object) {
	e.w.rec(map[string]any{"fn": "SendEditText", "conn": e.w.usByC[p].conn, "obj": uint32(obj)})
}
func (e usEnv) QuestValue(p *creature.Creature, nr int32) int32 {
	e.w.rec(map[string]any{"fn": "GetQuestValue", "cr": e.w.usByC[p].addr, "nr": nr})
	return popInt(&e.w.questSq)
}
func (e usEnv) CountInContainer(con world.Object) int32 { return e.info().CountInContainer(con) }
func (e usEnv) CompleteWeight(obj world.Object) int32   { return e.info().CompleteWeight(obj) }
func (e usEnv) InventoryWeight(id uint32) int32 {
	e.w.rec(map[string]any{"fn": "GetInventoryWeight", "cr": id})
	for _, up := range e.w.us {
		if up.p.ID == id {
			return up.invW
		}
	}
	return 0
}
func (e usEnv) Name(obj world.Object) string { return e.info().Name(obj) }
func (e usEnv) Copy(con, obj world.Object) (world.Object, result.Result) {
	e.w.rec(map[string]any{"fn": "Copy", "con": uint32(con), "obj": uint32(obj)})
	if r := result.Result(popInt(&e.w.copySq)); r != result.NoError {
		return world.None, r
	}
	return world.Object(popInt(&e.w.copyRet)), result.NoError
}
func (e usEnv) BodyObject(id uint32, pos int32) world.Object {
	for _, up := range e.w.us {
		if up.p.ID == id {
			return up.body[pos]
		}
	}
	return world.None
}
func (e usEnv) BodyContainer(id uint32, pos int32) world.Object {
	for _, up := range e.w.us {
		if up.p.ID == id {
			return up.bodyCon[pos]
		}
	}
	return world.None
}
func (e usEnv) CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result {
	e.w.rec(map[string]any{"fn": "CreatePool", "con": uint32(con), "type": t.ID(), "liquid": liquid})
	return result.Result(popInt(&e.w.poolSq))
}
func (e usEnv) DrinkPotion(id uint32, obj world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "DrinkPotion", "cr": id, "obj": uint32(obj)})
	return result.Result(popInt(&e.w.potionSq))
}
func (e usEnv) Talk(id uint32, mode int32, text string) result.Result {
	e.w.rec(map[string]any{"fn": "Talk", "cr": id, "mode": mode, "addressee": nil, "text": text, "check": 0})
	return result.Result(popInt(&e.w.talkSq))
}
func (e usEnv) SkillGet(p *creature.Creature, nr int32) int32 { return e.w.usByC[p].carry }
func (e usEnv) SkillMax(p *creature.Creature, nr int32) int32 { return e.w.usByC[p].max[nr] }
func (e usEnv) TimerValue(p *creature.Creature, nr int32) int32 {
	return e.w.usByC[p].timer[nr]
}
func (e usEnv) SetTimer(p *creature.Creature, nr, cycle, count, maxCount, extra int32) {
	e.w.rec(map[string]any{"fn": "SetTimer", "base": e.w.usByC[p].addr + 4, "nr": nr, "cycle": cycle, "count": count,
		"maxCount": maxCount, "extra": extra})
}
func (e usEnv) Date() (year, cycle, day int32) { return e.w.date[0], e.w.date[1], e.w.date[2] }
func (e usEnv) Time() (hour, minute int32)     { return e.w.time[0], e.w.time[1] }
func (e usEnv) CheckRight(id uint32, right int32) bool {
	e.w.rec(map[string]any{"fn": "CheckRight", "char": id, "right": right})
	for _, up := range e.w.us {
		if up.p.ID == id {
			return up.rights[right]
		}
	}
	return false
}

func (w *usWorld) usQM() {
	if err := w.emu.QMData(w.usQMData()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *usWorld) usQMData() map[string]any {
	ids, open, body, bodyCon, timers, carry, invW, rights := map[string]any{}, map[string]any{}, map[string]any{},
		map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, []string{}
	for _, up := range w.us {
		ids[fmt.Sprint(up.p.ID)] = up.addr
		for k, o := range up.open {
			open[fmt.Sprintf("%d:%d", up.addr, k)] = uint32(o)
		}
		for k, o := range up.body {
			body[fmt.Sprintf("%d:%d", up.p.ID, k)] = uint32(o)
		}
		for k, o := range up.bodyCon {
			bodyCon[fmt.Sprintf("%d:%d", up.p.ID, k)] = uint32(o)
		}
		for nr, a := range up.skills {
			timers[fmt.Sprint(a)] = up.timer[nr]
			w.write(a+0x18, le32(up.max[nr]))
		}
		carry[fmt.Sprint(up.skills[5])] = up.carry
		invW[fmt.Sprint(up.p.ID)] = up.invW
		for rt, ok := range up.rights {
			if ok {
				rights = append(rights, fmt.Sprintf("%d:%d", up.p.ID, rt))
			}
		}
	}
	seq := func(s []int32) []int32 { return append([]int32{}, s...) }
	var dmg []any // um [código] lança
	for _, v := range w.dmgSq {
		if v != 0 {
			dmg = append(dmg, []int32{v})
		} else {
			dmg = append(dmg, 0)
		}
	}
	return map[string]any{"GetPlayer": ids, "OpenContainer": open, "BodyObject": body,
		"BodyContainer": bodyCon, "TimerValue": timers, "SkillGet": carry, "InventoryWeight": invW, "CheckRight": rights,
		"GetQuestValueSeq": seq(w.questSq), "CopySeq": seq(w.copySq), "CopyRet": seq(w.copyRet),
		"ChangeSeq": seq(w.chgSq), "DamageSeq": dmg, "DrinkPotionSeq": seq(w.potionSq),
		"TalkSeq": seq(w.talkSq), "CreatePoolSeq": seq(w.poolSq), "MoveSeq": seq(w.moveSq),
		"DeleteSeq": seq(w.delSq), "GameDate": w.date[:], "GameTime": w.time[:]}
}

// usField sorteia um campo do mapa.
func (w *usWorld) usField(r *rand.Rand) world.Object {
	return w.st.MapContainer(32000+r.Int32N(10), 32000+r.Int32N(4), 7)
}

// usPut põe um objeto do tipo tp num campo (às vezes numa caixa).
func (w *usWorld) usPut(r *rand.Rand, tp int32) world.Object {
	con := w.usField(r)
	if r.IntN(4) == 0 {
		con = w.box(r, boxType)
	}
	o := w.append(con, tp)
	w.objs[tp] = append(w.objs[tp], o)
	return o
}

func (w *usWorld) setAttr(o world.Object, a item.InstanceAttribute, v uint32) {
	w.st.SetAttribute(o, a, v)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o), int32(a), v))
}

// usAny sorteia um objeto qualquer (às vezes um que não existe).
func (w *usWorld) usAny(r *rand.Rand) world.Object {
	switch r.IntN(8) {
	case 0:
		return world.Object(12345678)
	case 1:
		return w.us[r.IntN(len(w.us))].obj
	}
	var all []world.Object
	for _, os := range w.objs {
		all = append(all, os...)
	}
	if len(all) == 0 {
		return w.usPut(r, coinType)
	}
	return all[r.IntN(len(all))]
}

func (w *usWorld) usStep(r *rand.Rand, where string) {
	t := w.t
	env := usEnv{mlEnv{w.mlWorld}, w}
	fail := func(n, p int) []int32 {
		var s []int32
		for k := 0; k < n; k++ {
			v := int32(0)
			if r.IntN(p) == 0 {
				v = []int32{4, 8, 10, 14, -1}[r.IntN(5)]
			}
			s = append(s, v)
		}
		return s
	}
	w.moveSq, w.delSq, w.copySq, w.chgSq = fail(25, 2), fail(2, 6), fail(1, 8), fail(2, 8)
	w.dmgSq, w.potionSq, w.talkSq, w.poolSq = fail(1, 6), fail(1, 6), fail(1, 8), fail(1, 6)
	w.questSq = nil
	none := r.IntN(4) == 0 // às vezes nenhuma missão (nenhuma bênção)
	for k := 0; k < 5; k++ {
		v := []int32{0, 0, 1, 7}[r.IntN(4)]
		if none {
			v = 0
		}
		w.questSq = append(w.questSq, v)
	}
	if r.IntN(4) == 0 { // nenhum Move dá certo: o tesouro não cabe
		for i := range w.moveSq {
			w.moveSq[i] = []int32{4, 8, 10}[r.IntN(3)]
		}
	}
	w.date = [3]int32{r.Int32N(30), r.Int32N(7), r.Int32N(24)}
	w.time = [2]int32{r.Int32N(24), r.Int32N(60)}
	for _, up := range w.us {
		up.timer[5], up.timer[14], up.timer[20] = 0, []int32{r.Int32N(1300), 1080, 1081}[r.IntN(3)], r.Int32N(7)
		up.max[14] = 1200
		up.carry, up.invW = r.Int32N(400), r.Int32N(30000)
		up.rights[65], up.rights[66] = r.IntN(6) == 0, r.IntN(8) == 0
		up.open = map[int32]world.Object{}
		for k := 0; k < 3; k++ {
			if all := w.objs[boxType]; len(all) > 0 {
				up.open[r.Int32N(16)] = all[r.IntN(len(all))]
			}
		}
		up.body, up.bodyCon = map[int32]world.Object{}, map[int32]world.Object{}
		for pos := int32(1); pos <= 10; pos++ {
			switch r.IntN(4) {
			case 0:
				up.body[pos] = w.box(r, boxType)
			case 1:
				up.body[pos] = w.usPut(r, coinType)
			}
			up.bodyCon[pos] = w.usField(r)
		}
	}
	up := w.us[r.IntN(len(w.us))]
	cr := up.p.ID
	if r.IntN(12) == 0 {
		cr = 0x7777
	}
	var o emuclient.Result
	res := result.NoError
	switch k := r.IntN(6); k {
	case 0: // UseContainer
		var obj world.Object
		switch r.IntN(6) {
		case 0:
			obj = w.usAny(r)
		case 1:
			obj = up.obj
		default:
			if all := w.objs[boxType]; len(all) > 0 && r.IntN(2) == 0 {
				obj = all[r.IntN(len(all))]
			} else {
				obj = w.box(r, boxType)
				w.objs[boxType] = append(w.objs[boxType], obj)
			}
		}
		if r.IntN(3) == 0 && obj != world.Object(12345678) {
			up.open[r.Int32N(16)] = obj
		}
		window := uint8(r.IntN(18))
		where += fmt.Sprintf(" UseContainer(%#x, %d, %d)", cr, obj, window)
		w.usQM()
		o = call(t, w.emu, "_Z12UseContainerm6Objecth", cr, w.objArg(obj), int(window))
		res = moveuse.UseContainer(cr, obj, window, env)
	case 1: // UseChest
		var chest world.Object
		if r.IntN(8) == 0 {
			chest = w.usAny(r)
		} else {
			chest = w.usPut(r, usChest)
			w.setAttr(chest, item.InstanceChestQuestNumber, []uint32{0, 1, 50, 499, 500, 77}[r.IntN(6)])
			for n := []int{1, 1, 1, 1, 0, 2}[r.IntN(6)]; n > 0; n-- {
				tp := []int32{coinType, 104, 108, usArmor, usBackpack, usStatue, 140, usTable}[r.IntN(8)]
				tr := w.append(chest, tp)
				if tp == coinType {
					w.setAttr(tr, item.InstanceAmount, uint32(1+r.IntN(3)))
				}
			}
		}
		// a cópia: o próprio tesouro (às vezes outro objeto)
		if w.st.Exists(chest) && w.st.Type(chest).HasFlag(item.FlagContainer) {
			w.copyRet = []int32{int32(w.st.FirstInContainer(chest))}
		} else {
			w.copyRet = []int32{int32(w.usAny(r))}
		}
		where += fmt.Sprintf(" UseChest(%#x, %d)", cr, chest)
		w.usQM()
		o = call(t, w.emu, "_Z8UseChestm6Object", cr, w.objArg(chest))
		res = moveuse.UseChest(cr, chest, env)
	case 2: // UseLiquidContainer
		obj := w.usPut(r, usMug)
		w.setAttr(obj, item.InstanceContainerLiquidType, uint32(r.IntN(14)))
		if r.IntN(10) == 0 {
			obj = w.usAny(r)
		}
		var dest world.Object
		switch r.IntN(7) {
		case 0:
			dest = w.usPut(r, usWell)
		case 1:
			dest = w.usPut(r, usMug)
			if r.IntN(2) == 0 {
				w.setAttr(dest, item.InstanceContainerLiquidType, uint32(1+r.IntN(12)))
			}
		case 2:
			dest = up.obj
		case 3: // um objeto no campo do jogador
			dest = w.append(w.st.Container(up.obj), coinType)
		case 4:
			dest = w.usAny(r)
		default:
			dest = w.append(w.usField(r), coinType)
		}
		where += fmt.Sprintf(" UseLiquidContainer(%#x, %d, %d)", cr, obj, dest)
		w.usQM()
		o = call(t, w.emu, "_Z18UseLiquidContainerm6ObjectS_", cr, w.objArg(obj), w.objArg(dest))
		res = moveuse.UseLiquidContainer(cr, obj, dest, env)
	case 3: // UseFood
		obj := w.usPut(r, usFish)
		if r.IntN(6) == 0 {
			obj = w.usAny(r)
		}
		where += fmt.Sprintf(" UseFood(%#x, %d)", cr, obj)
		w.usQM()
		o = call(t, w.emu, "_Z7UseFoodm6Object", cr, w.objArg(obj))
		res = moveuse.UseFood(cr, obj, env)
	case 4: // UseTextObject
		obj := w.usPut(r, []int32{mlLetter, mlLabel, 133}[r.IntN(3)])
		if r.IntN(4) == 0 {
			obj = w.usAny(r)
		}
		where += fmt.Sprintf(" UseTextObject(%#x, %d)", cr, obj)
		w.usQM()
		o = call(t, w.emu, "_Z13UseTextObjectm6Object", cr, w.objArg(obj))
		res = moveuse.UseTextObject(cr, obj, env)
	default: // UseAnnouncer
		obj := w.usPut(r, 130+r.Int32N(5))
		if r.IntN(6) == 0 {
			obj = w.usAny(r)
		}
		where += fmt.Sprintf(" UseAnnouncer(%#x, %d)", cr, obj)
		w.usQM()
		o = call(t, w.emu, "_Z12UseAnnouncerm6Object", cr, w.objArg(obj))
		res = moveuse.UseAnnouncer(cr, obj, env)
	}
	// "nicht nehmbar" leva dois endereços da pilha do original
	for i, x := range o.Output {
		if x[0] == "error" {
			o.Output[i][1] = usStack.ReplaceAllString(x[1], "[$1,_,_] ist nicht")
		}
	}
	for i, e := range w.log.errors {
		w.log.errors[i] = usStack.ReplaceAllString(e, "[$1,_,_] ist nicht")
	}
	w.mlCompare(where, o, res)
}

var usStack = regexp.MustCompile(`\[(\d+),-?\d+,-?\d+\] ist nicht`)

func TestMoveUseUseAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 12, 300
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 9601, 127, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newUsWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.usStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
